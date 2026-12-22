// Command loadtest sends one campaign per tenant end to end through the local
// production-like stack (scripts/local-stack.sh) to a fake carrier on this Mac,
// and reports throughput, container load and storage per message.
//
//	go run ./cmd/loadtest --n 100000 --operator-tps 1000 --out /tmp/run.json
//	go run ./cmd/loadtest --channel rcs --n 100000 --tenants 10 --rcs-resp-delay 50ms
//	LOADTEST_RCS_TPS=266 go run ./cmd/loadtest --channel rcs --rcs-vendor airtel --accounts 7 \
//	    --airtel-tps 266 --tenants 2 --n 5000
//
// SMS goes over SMPP to a fake operator SMSC. RCS goes to a fake Trustsignal
// HTTP API (rcs.go) or, with --rcs-vendor airtel, a fake Airtel IQ gateway
// (airtel.go), which posts a delivery webhook, and a read webhook for
// --read-pct of them, back to the API's public carrier webhook route. Every
// RCS run ends with strict checks (rcs_checks.go) and exits 1 on any FAIL.
//
// Host-side URLs come from deploy/local/test.env, and the API's own secrets
// (webhook token, connection key) from deploy/local/api.env. It refuses to run
// unless every URL is on localhost and the API, Postgres and ClickHouse ports
// are the relay-local containers'. The load-test tenant is dropped afterwards
// unless --keep is given; the operator account loadtest-ops@relay.test stays.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saeedafri/sms-be/internal/platform/secrets"
)

const apiContainer = "relay-local-api"

var containers = []string{apiContainer, "relay-local-postgres", "relay-local-clickhouse", "relay-local-redis"}

// options is one run's configuration, from the flags.
type options struct {
	channel        string // SMS or RCS
	apiURL         string
	n, tenantCount int
	dlrDelay       time.Duration
	dlrFailPct     float64
	timeout        time.Duration
	keep           bool
	apiEnv         map[string]string
	pprofURL       string
	profileDir     string
	profileAt      []time.Duration
	profileCPU     time.Duration

	// SMS
	listen, smscHost string
	operatorTPS      int
	respDelay        time.Duration
	plan             bindPlan

	// RCS
	vendor             string // trustsignal or airtel
	rcsListen, rcsHost string
	rcsRespDelay       time.Duration
	rcsFailPct         float64
	readPct            float64
	readDelay          time.Duration
	webhookWorkers     int
	webhookRate        int
}

// carrierSide is the fake carrier a run sends to: the SMSC for SMS, the
// Trustsignal API for RCS.
type carrierSide interface {
	accepts() int64             // messages it took
	failures() int64            // of those, reported undelivered
	window() (int64, int64)     // unix nanos of the first and last one taken
	drained() bool              // every receipt sent and answered
	line() string               // progress
	counters() map[string]int64 // for the report
}

func (o *operator) accepts() int64         { return o.submits.Load() }
func (o *operator) failures() int64        { return o.undelivered.Load() }
func (o *operator) window() (int64, int64) { return o.first.Load(), o.last.Load() }
func (o *operator) drained() bool          { return o.dlrAcks.Load() >= o.submits.Load() }
func (o *operator) line() string {
	return fmt.Sprintf("submits=%d throttled=%d dlrs=%d acks=%d",
		o.submits.Load(), o.throttles.Load(), o.dlrs.Load(), o.dlrAcks.Load())
}
func (o *operator) counters() map[string]int64 {
	return map[string]int64{"binds": o.binds.Load(), "submits": o.submits.Load(),
		"throttled": o.throttles.Load(), "dlrsSent": o.dlrs.Load(), "undelivered": o.undelivered.Load(),
		"dlrAcks": o.dlrAcks.Load(), "dlrsResent": o.resent.Load()}
}

func main() {
	channel := flag.String("channel", "sms", "sms (SMPP to a fake SMSC) or rcs (HTTP to a fake carrier, see --rcs-vendor)")
	n := flag.Int("n", 1000, "recipients per tenant")
	tenantCount := flag.Int("tenants", 1, "tenants, each launching one campaign of n at the same moment")
	operatorTPS := flag.Int("operator-tps", 500, "sms: submits a second the fake operator accepts; above it ESME_RTHROTTLED")
	dlrDelay := flag.Duration("dlr-delay", 2*time.Second, "delay before each delivery receipt (rcs: delivery webhook)")
	respDelay := flag.Duration("resp-delay", 0, "sms: operator's delay before each submit_sm_resp (a real one takes 20-80ms)")
	dlrFailPct := flag.Float64("dlr-fail-pct", 0, "percent of receipts that are UNDELIV (rcs: webhook status failed; airtel: INTERNAL_ERROR with Google's NOT_FOUND), refunded by Relay")
	maxTPS := flag.Int("max-tps", 0, "sms: max_tps per bind on the connection (default operator-tps / binds)")
	window := flag.Int("window", 100, "sms: window size per bind")
	binds := flag.Int("binds", 1, "sms: parallel binds (one connection each)")
	listen := flag.String("listen", "0.0.0.0:2775", "sms: fake SMSC listen address")
	smscHost := flag.String("smsc-host", "host.docker.internal", "fake carrier host as the API container reaches it")
	rcsListen := flag.String("rcs-listen", "0.0.0.0:9090", "rcs: fake carrier listen address")
	rcsRespDelay := flag.Duration("rcs-resp-delay", 50*time.Millisecond, "rcs: fake carrier's delay before answering an accepted send")
	rcsFailPct := flag.Float64("rcs-fail-pct", 0, "rcs: percent of sends refused in the reply (success:false; airtel: 400 \"Invalid Phone Number\"), refunded by Relay")
	readPct := flag.Float64("read-pct", 100, "rcs: percent of delivered messages that also get a read webhook")
	readDelay := flag.Duration("read-delay", time.Second, "rcs: delay from the delivery webhook to the read webhook")
	webhookWorkers := flag.Int("webhook-concurrency", 512, "rcs: webhooks in flight to the API at once")
	webhookRate := flag.Int("webhook-rate", 0, "rcs: cap on webhooks a second (0: as fast as the workers go)")
	apiURL := flag.String("api", "http://127.0.0.1:8080", "control API")
	envFile := flag.String("env", "deploy/local/test.env", "host-side URLs of the local stack")
	apiEnvFile := flag.String("api-env", "deploy/local/api.env", "the API container's env file (webhook token, connection key)")
	pprofURL := flag.String("pprof", "http://127.0.0.1:6060", "the API's pprof listener")
	profileAt := flag.String("profile-at", "", "offsets after launch to capture the API's CPU profile and goroutines, e.g. 60s,240s")
	profileCPU := flag.Duration("profile-cpu", 30*time.Second, "length of each CPU profile")
	profileDir := flag.String("profile-dir", "", "where profiles go (default: beside --out)")
	out := flag.String("out", "", "write the report as JSON here")
	timeout := flag.Duration("timeout", 45*time.Minute, "give up waiting for the campaign to settle")
	keep := flag.Bool("keep", false, "keep the load-test tenant's rows")
	flag.Parse()
	if *maxTPS == 0 {
		*maxTPS = max(*operatorTPS / *binds, 1)
	}
	o := options{channel: strings.ToUpper(*channel), apiURL: *apiURL, n: *n, tenantCount: *tenantCount,
		dlrDelay: *dlrDelay, dlrFailPct: *dlrFailPct, timeout: *timeout, keep: *keep,
		pprofURL: *pprofURL, profileCPU: *profileCPU, profileDir: *profileDir,
		listen: *listen, smscHost: *smscHost, operatorTPS: *operatorTPS, respDelay: *respDelay,
		plan:      bindPlan{host: *smscHost, binds: *binds, tps: *maxTPS, window: *window},
		rcsListen: *rcsListen, rcsHost: *smscHost, rcsRespDelay: *rcsRespDelay, rcsFailPct: *rcsFailPct,
		readPct: *readPct, readDelay: *readDelay, webhookWorkers: max(*webhookWorkers, 1), webhookRate: *webhookRate}
	if o.channel != "SMS" && o.channel != "RCS" {
		log.Fatalf("--channel %q: want sms or rcs", *channel)
	}
	o.vendor = strings.ToLower(*rcsVendorFlag)
	if o.vendor != "trustsignal" && o.vendor != "airtel" {
		log.Fatalf("--rcs-vendor %q: want trustsignal or airtel", *rcsVendorFlag)
	}
	if *airtelLimiter != "window" && *airtelLimiter != "bucket" {
		log.Fatalf("--airtel-limiter %q: want window or bucket", *airtelLimiter)
	}
	for _, offset := range strings.Split(*profileAt, ",") {
		if offset = strings.TrimSpace(offset); offset == "" {
			continue
		}
		d, err := time.ParseDuration(offset)
		if err != nil {
			log.Fatalf("--profile-at %q: %v", offset, err)
		}
		o.profileAt = append(o.profileAt, d)
	}
	if o.profileDir == "" {
		o.profileDir = "."
		if *out != "" {
			o.profileDir = strings.TrimSuffix(*out, filepath.Ext(*out)) + "-profiles"
		}
	}
	if _, err := exec.LookPath("docker"); err != nil {
		home, _ := os.UserHomeDir()
		os.Setenv("PATH", filepath.Join(home, ".orbstack/bin")+":"+os.Getenv("PATH"))
	}

	env, err := readEnv(*envFile)
	if err != nil {
		log.Fatal(err)
	}
	if o.channel == "RCS" {
		if o.apiEnv, err = readEnv(*apiEnvFile); err != nil {
			log.Fatal(err)
		}
	}
	if err := checkLocal(*apiURL, env["DATABASE_ADMIN_URL"], env["CLICKHOUSE_URL"]); err != nil {
		log.Fatalf("refusing to run: %v", err)
	}

	ctx := context.Background()
	admin, err := pgxpool.New(ctx, env["DATABASE_ADMIN_URL"])
	if err != nil {
		log.Fatal(err)
	}
	defer admin.Close()
	ch, err := newClickHouse(env["CLICKHOUSE_URL"])
	if err != nil {
		log.Fatal(err)
	}

	r := report{N: *n, Channel: o.channel, Config: map[string]any{"dlrDelay": dlrDelay.String(),
		"dlrFailPct": *dlrFailPct, "batchSize": 500, "tenants": *tenantCount}}
	if o.channel == "SMS" {
		for k, v := range map[string]any{"operatorTps": *operatorTPS, "respDelay": respDelay.String(),
			"maxTpsPerBind": *maxTPS, "window": *window, "binds": *binds, "smsc": *smscHost + ":" + portOf(*listen)} {
			r.Config[k] = v
		}
	} else {
		for k, v := range map[string]any{"rcsRespDelay": rcsRespDelay.String(), "rcsFailPct": *rcsFailPct,
			"readPct": *readPct, "readDelay": readDelay.String(), "webhookConcurrency": o.webhookWorkers,
			"webhookRate": *webhookRate, "vendor": o.vendor, "carrier": *smscHost + ":" + portOf(*rcsListen),
			"accounts": *accountCount, "accountTPS": os.Getenv("LOADTEST_RCS_TPS")} {
			r.Config[k] = v
		}
		if o.vendor == "airtel" {
			r.Config["airtel"] = airtelConfig()
		}
	}
	if *scenarioMode {
		if o.channel != "RCS" {
			log.Fatal("--scenario is rcs only")
		}
		runScenario(ctx, admin, ch, o, *out)
		return
	}
	if err := run(ctx, &r, admin, ch, o); err != nil {
		r.Errors = append(r.Errors, err.Error())
		log.Print(err)
	}
	r.print()
	if *out != "" {
		raw, _ := json.MarshalIndent(r, "", "  ")
		if err := os.WriteFile(*out, raw, 0o644); err != nil {
			log.Fatal(err)
		}
	}
	if len(r.Errors) > 0 {
		os.Exit(1)
	}
}

// startCarrier starts the fake carrier and points the API at it. ready waits
// until the API is using it; stop undoes the configuration.
func startCarrier(ctx context.Context, o options, operator client, admin *pgxpool.Pool) (
	side carrierSide, smsc *operator, rcs *trustsignal, ready func() error, stop func() error, err error) {

	if o.channel == "SMS" {
		smsc, listener, err := startOperator(o.listen, o.operatorTPS, o.dlrDelay, o.respDelay, o.dlrFailPct)
		if err != nil {
			return nil, nil, nil, nil, nil, err
		}
		plan := o.plan
		plan.port, _ = strconv.Atoi(portOf(o.listen))
		plan.prefix = fmt.Sprintf("loadtest-%d-", time.Now().UnixNano())
		route, connections, err := openRoute(operator, plan)
		stop = func() error { defer listener.Close(); return closeRoute(operator, route, connections) }
		ready = func() error {
			// The API binds active connections on its once-a-minute reload. A
			// bind left over from an earlier run can reconnect first, so only
			// this run's count.
			bindBy := time.Now().Add(90 * time.Second)
			for smsc.boundAs(plan.prefix) < plan.binds {
				if time.Now().After(bindBy) {
					return fmt.Errorf("the API did not bind to the fake SMSC at %s:%d within 90s", plan.host, plan.port)
				}
				time.Sleep(time.Second)
			}
			return nil
		}
		return smsc, smsc, nil, ready, stop, err
	}

	token, keyB64 := o.apiEnv["RCS_WEBHOOK_TOKEN"], o.apiEnv["CONNECTION_ENCRYPTION_KEY"]
	if token == "" || keyB64 == "" {
		return nil, nil, nil, nil, nil, errors.New("the API env file has no RCS_WEBHOOK_TOKEN or CONNECTION_ENCRYPTION_KEY")
	}
	box, err := secrets.NewBox(keyB64)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	environment := o.apiEnv["SMPP_ENVIRONMENT"]
	if environment == "" {
		environment = "live"
	}
	hook := newWebhookPoster(webhookURL(o.apiURL, o.vendor, token), o.webhookWorkers, o.webhookRate)
	var server *http.Server
	var specs []rcsConnectionSpec
	if o.vendor == "airtel" {
		fake := newAirtel(o, hook)
		side, rcs = fake, &fake.trustsignal
		if server, err = startAirtel(o.rcsListen, fake); err != nil {
			return nil, nil, nil, nil, nil, err
		}
		specs = airtelRun(fake, o.rcsHost, portOf(o.rcsListen), *accountCount, o.tenantCount, *airtelPinAgents)
	} else {
		rcs = &trustsignal{apiKey: fmt.Sprintf("lt-key-%d", time.Now().UnixNano()), respDelay: o.rcsRespDelay,
			dlrDelay: o.dlrDelay, readDelay: o.readDelay, failPct: o.rcsFailPct, undeliveredPct: o.dlrFailPct,
			readPct: o.readPct, hook: hook}
		side = rcs
		if server, err = startTrustsignal(o.rcsListen, rcs); err != nil {
			return nil, nil, nil, nil, nil, err
		}
		baseURL := "http://" + net.JoinHostPort(o.rcsHost, portOf(o.rcsListen))
		specs = []rcsConnectionSpec{{settings: map[string]string{"baseUrl": baseURL},
			secrets: map[string]string{"apiKey": rcs.apiKey}}}
	}
	accounts, err := openRCSAccounts(ctx, operator, admin, box, specs, environment)
	stop = func() error {
		defer server.Close()
		return closeRCS(ctx, operator, admin, accounts.route, accounts.connections)
	}
	ready = func() error {
		for _, connection := range accounts.connections {
			if err := waitRCS(ctx, admin, connection, 90*time.Second); err != nil {
				return err
			}
		}
		return nil
	}
	return side, nil, rcs, ready, stop, err
}

func run(ctx context.Context, r *report, admin *pgxpool.Pool, ch clickhouse, o options) error {
	// Enough idle connections that a burst reuses them: Go's default keeps two
	// per host, and every request past those opened a new connection, which
	// measured the connection setup rather than the API.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns, transport.MaxIdleConnsPerHost = 1024, 1024
	api := client{base: o.apiURL, http: &http.Client{Timeout: 30 * time.Second, Transport: transport}}
	operator, err := operatorLogin(api)
	if err != nil {
		return err
	}
	r.Sizes = map[string]sizes{"start": measure(ctx, admin, ch)}

	// The carrier first: an RCS agent can only be created in a country with an
	// RCS route, and SMPP binds connect while the contacts load.
	side, smsc, rcs, ready, stopCarrier, err := startCarrier(ctx, o, operator, admin)
	if stopCarrier != nil {
		defer func() {
			if err := stopCarrier(); err != nil {
				r.Errors = append(r.Errors, "close route: "+err.Error())
			}
		}()
	}
	if err != nil {
		return err
	}

	// Funded for the larger of the campaign and its share of --api-sends:
	// an API send the wallet cannot cover is refused at the gate, which
	// would measure the top-up rather than the send path.
	funding := max(r.N, (*apiSends+o.tenantCount-1)/max(o.tenantCount, 1))
	ts := make([]tenant, o.tenantCount)
	for i := range ts {
		t, err := provision(ctx, api, admin, funding, o.channel)
		ts[i] = t
		if t.ID != "" {
			r.Tenants = append(r.Tenants, t.ID)
		}
		if err != nil {
			ts = ts[:i+1]
			if !o.keep {
				defer dropAll(ctx, r, admin, ch, ts)
			}
			return err
		}
	}
	if !o.keep {
		defer dropAll(ctx, r, admin, ch, ts)
	}
	seedStart := time.Now()
	var seed sync.WaitGroup
	seedErrs := make([]error, len(ts))
	for i, t := range ts {
		seed.Add(1)
		go func() { defer seed.Done(); seedErrs[i] = loadContacts(ctx, admin, t, r.N) }()
	}
	seed.Wait()
	if err := errors.Join(seedErrs...); err != nil {
		return err
	}
	r.SeedSeconds = time.Since(seedStart).Seconds()

	if err := ready(); err != nil {
		return err
	}
	r.Sizes["seeded"] = measure(ctx, admin, ch)
	before := make([]int64, len(ts))
	for i, t := range ts {
		before[i] = balance(t.api)
	}

	if *apiSends > 0 && o.channel == "RCS" {
		// Profile the API path too: it is the path customers use and the one no
		// stored profile covered (bottlenecks.md, 22 Dec 2026).
		if len(o.profileAt) > 0 {
			apiProfiling, stopAPIProfiling := context.WithCancel(ctx)
			defer stopAPIProfiling()
			go profiler(apiProfiling, o.pprofURL, o.profileDir, o.profileAt, o.profileCPU)
		}
		var v *verdict
		r.APILatency, v = measureRCSAPISends(ctx, admin, ch, ts, before, side, rcs, o)
		r.Checks = v.lines
		r.Errors = append(r.Errors, v.fails...)
		return nil
	}
	if *apiSends > 0 {
		r.APILatency = measureAPILatency(ts, smsc, *apiSends, *apiRate)
		return nil
	}

	sample := startSampling()
	start := time.Now()
	profiling, stopProfiling := context.WithCancel(ctx)
	defer stopProfiling()
	if len(o.profileAt) > 0 {
		go profiler(profiling, o.pprofURL, o.profileDir, o.profileAt, o.profileCPU)
	}
	current := make([]campaign, len(ts))
	launchErrs := make([]error, len(ts))
	var launches sync.WaitGroup
	for i, t := range ts {
		launches.Add(1)
		go func() {
			defer launches.Done()
			long := t.api
			long.http = &http.Client{Timeout: o.timeout}
			var c campaign
			launchErrs[i] = long.call("POST", "/v1/campaigns", map[string]any{"name": "Load test " + start.Format(time.RFC3339),
				"channel": o.channel, "country": "IN", "listId": t.List, "senderId": t.Sender, "templateId": t.Template}, &c)
			current[i].ID = c.ID // the poll below fills the rest
		}()
	}
	launchesDone := make(chan struct{})
	go func() { launches.Wait(); close(launchesDone) }()

	var launchedAt, settledAt time.Time
	lastChange, lastSettled := time.Now(), -1
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	deadline := time.After(o.timeout)
	ids := func() bool {
		for _, c := range current {
			if c.ID == "" {
				return false
			}
		}
		return true
	}
wait:
	for {
		select {
		case <-launchesDone:
			launchesDone = nil
			launchedAt = time.Now()
			if err := errors.Join(launchErrs...); err != nil {
				sample.stop()
				return fmt.Errorf("launch: %w", err)
			}
		case <-deadline:
			r.Errors = append(r.Errors, fmt.Sprintf("timed out after %s", o.timeout))
			break wait
		case <-tick.C:
		}
		var total campaign
		finished := 0
		for i := range current {
			if current[i].ID == "" {
				continue
			}
			if err := ts[i].api.call("GET", "/v1/campaigns/"+current[i].ID, nil, &current[i]); err != nil {
				r.Errors = append(r.Errors, err.Error())
			}
			k := current[i].Counts
			if k.Queued == 0 && k.Sent == 0 && k.Delivered+k.Failed+k.Rejected+k.Read >= current[i].Recipients &&
				current[i].Recipients > 0 {
				finished++
			}
			total.Recipients += current[i].Recipients
			total.Counts.Queued += k.Queued
			total.Counts.Sent += k.Sent
			total.Counts.Delivered += k.Delivered
			total.Counts.Failed += k.Failed
			total.Counts.Rejected += k.Rejected
			total.Counts.Read += k.Read
		}
		k := total.Counts
		settled := k.Delivered + k.Failed + k.Rejected + k.Read
		fmt.Printf("%6.0fs %s | done %d/%d queued=%d sent=%d delivered=%d failed=%d rejected=%d\n",
			time.Since(start).Seconds(), side.line(), finished, len(ts), k.Queued, k.Sent, k.Delivered, k.Failed, k.Rejected)
		if settled != lastSettled {
			lastSettled, lastChange = settled, time.Now()
		}
		// Done when every campaign has settled and the carrier owes nothing
		// more: an RCS read webhook still in flight changes no count but is
		// still load the run has to measure.
		if ids() && finished == len(ts) && side.drained() {
			settledAt = time.Now()
			break
		}
		// Every receipt was sent and acknowledged and the counts stopped moving:
		// whatever is still unsettled never will be.
		if ids() && side.drained() && time.Since(lastChange) > time.Minute {
			r.Errors = append(r.Errors, fmt.Sprintf("stalled: %d messages still 'sent' a minute after the last receipt was acknowledged", k.Sent))
			break
		}
	}
	stopProfiling()
	r.Containers, r.Postgres = sample.stop()
	r.Sizes["after"] = measure(ctx, admin, ch)

	r.Campaigns = current
	r.Operator = side.counters()
	if rcs != nil {
		r.Webhooks = rcs.hook.summary()
		capTPS, _ := strconv.Atoi(os.Getenv("LOADTEST_RCS_TPS"))
		r.Pacing = rcs.pacing(capTPS)
	}
	if !launchedAt.IsZero() {
		r.LaunchSeconds = launchedAt.Sub(start).Seconds()
	}
	if settledAt.IsZero() {
		settledAt = lastChange // stalled or timed out: up to the last settlement seen
	}
	r.WallSeconds = settledAt.Sub(start).Seconds()
	settledCount := 0
	for _, c := range current {
		settledCount += c.Counts.Delivered + c.Counts.Failed
	}
	if first, last := side.window(); last > first {
		window := time.Duration(last - first).Seconds()
		r.SubmitRate = float64(side.accepts()) / window
		r.SettleRate = float64(settledCount) / settledAt.Sub(time.Unix(0, first).Add(o.dlrDelay)).Seconds()
		if rcs != nil {
			r.CarrierRequestRate = float64(rcs.requests.Load()) / window
		}
	}
	r.Outcomes = outcomes(ch, r.Tenants)
	r.SlowClickHouse = slowClickHouse(ch, start)
	r.Merges = merges(ch, start)
	r.APIErrors = apiErrors(start)

	var delivered int64
	price := pricePerMessage(o.channel)
	r.Wallet = map[string]int64{}
	for i, c := range current {
		if c.ID == "" {
			continue // never launched: no counts to check
		}
		k := c.Counts
		charged := before[i] - balance(ts[i].api)
		expected := int64(c.Recipients-k.Failed-k.Rejected) * price
		r.Wallet["charged"] += charged
		r.Wallet["expected"] += expected
		if charged != expected {
			r.Errors = append(r.Errors, fmt.Sprintf("tenant %d: wallet charged %d, expected %d (not failed x %d)",
				i, charged, expected, price))
		}
		if k.Delivered+k.Failed+k.Rejected+k.Read != c.Recipients {
			r.Errors = append(r.Errors, fmt.Sprintf("tenant %d: counts do not add up: delivered %d + failed %d + rejected %d != recipients %d",
				i, k.Delivered, k.Failed, k.Rejected, c.Recipients))
		}
		delivered += int64(k.Delivered + k.Read)
	}
	if accepted := side.accepts() - side.failures(); delivered != accepted {
		r.Errors = append(r.Errors, fmt.Sprintf("delivered %d, but the carrier accepted %d and reported %d undelivered",
			delivered, side.accepts(), side.failures()))
	}
	if rcs != nil {
		reads := readCount(ch, r.Tenants)
		r.Outcomes["read_at set"] = reads
		if int64(reads) != rcs.hook.reads.Load() {
			r.Errors = append(r.Errors, fmt.Sprintf("%d read webhooks answered 200, but %d messages have read_at",
				rcs.hook.reads.Load(), reads))
		}
		counts := make([]campaignCounts, 0, len(current))
		for _, c := range current {
			counts = append(counts, toCounts(c.Recipients, c.Counts))
		}
		at, _ := side.(*airtel)
		v := strictRCS(ctx, admin, ch, rcs, at, campaignTotals(counts), r.Tenants, r.Wallet["charged"], r.APIErrors)
		r.Checks = v.lines
		r.Errors = append(r.Errors, v.fails...)
	}
	return nil
}

// dropAll deletes the run's tenants and empties the message tables.
func dropAll(ctx context.Context, r *report, admin *pgxpool.Pool, ch clickhouse, ts []tenant) {
	for _, t := range ts {
		if t.ID == "" {
			continue
		}
		if err := dropTenant(ctx, admin, t); err != nil {
			r.Errors = append(r.Errors, "drop tenant: "+err.Error())
			return
		}
	}
	if err := truncateClickHouse(ch); err != nil {
		r.Errors = append(r.Errors, "truncate clickhouse: "+err.Error())
		return
	}
	r.Dropped = true
}

// tenantFilter scopes a warehouse query to this run's tenants, so rows an
// earlier --keep run left behind are not counted as this run's.
func tenantFilter(tenants []string) string {
	if len(tenants) == 0 {
		return ""
	}
	return " WHERE tenant_id IN ('" + strings.Join(tenants, "','") + "')"
}

func readCount(ch clickhouse, tenants []string) int {
	out, _ := ch.query(`SELECT countIf(read_at IS NOT NULL) FROM messages FINAL` + tenantFilter(tenants) + ` FORMAT TSV`)
	n, _ := strconv.Atoi(strings.TrimSpace(out))
	return n
}

type campaign struct {
	ID         string     `json:"id"`
	Status     string     `json:"status"`
	Recipients int        `json:"recipients"`
	Counts     countsJSON `json:"counts"`
}

// countsJSON is a campaign's counts as GET /v1/campaigns/{id} answers them.
type countsJSON = struct {
	Queued, Sent, Delivered, Failed, Rejected, Read, Cancelled int
}

func toCounts(recipients int, k countsJSON) campaignCounts {
	return campaignCounts{Recipients: recipients, Queued: k.Queued, Sent: k.Sent, Delivered: k.Delivered,
		Failed: k.Failed, Rejected: k.Rejected, Read: k.Read}
}

type report struct {
	N             int            `json:"n"`
	Channel       string         `json:"channel"`
	Config        map[string]any `json:"config"`
	Tenants       []string       `json:"tenants"`
	SeedSeconds   float64        `json:"seedSeconds"`
	APILatency    map[string]any `json:"apiLatency,omitempty"`
	LaunchSeconds float64        `json:"launchSeconds"`
	WallSeconds   float64        `json:"wallSeconds"`
	SubmitRate    float64        `json:"submitPerSecond"`
	SettleRate    float64        `json:"settlePerSecond"`
	// CarrierRequestRate is every send request the fake carrier saw a second,
	// refused ones included (RCS).
	CarrierRequestRate float64           `json:"carrierRequestsPerSecond,omitempty"`
	Webhooks           map[string]any    `json:"webhooks,omitempty"`
	Pacing             map[string]any    `json:"carrierPacing,omitempty"`
	Campaigns          []campaign        `json:"campaigns"`
	Operator           map[string]int64  `json:"operator"`
	Wallet             map[string]int64  `json:"wallet"`
	Outcomes           map[string]int    `json:"outcomes"`
	Containers         map[string]*usage `json:"containers"`
	Postgres           map[string]int    `json:"postgresActive"`
	SlowClickHouse     []map[string]any  `json:"slowClickHouse"`
	Merges             []map[string]any  `json:"clickhouseMerges"`
	Sizes              map[string]sizes  `json:"sizes"`
	APIErrors          map[string]int    `json:"apiErrors"`
	Checks             []string          `json:"checks,omitempty"`
	Errors             []string          `json:"errors"`
	Dropped            bool              `json:"dropped"`
}

func (r report) print() {
	fmt.Printf("\n%s N=%d x %d tenants  launch %.1fs  wall %.1fs  submit %.0f/s  settle %.0f/s\n",
		r.Channel, r.N, len(r.Tenants), r.LaunchSeconds, r.WallSeconds, r.SubmitRate, r.SettleRate)
	if r.Webhooks != nil {
		fmt.Printf("carrier requests %.0f/s  peak concurrency %d\nwebhooks %v\n",
			r.CarrierRequestRate, r.Operator["peakConcurrency"], r.Webhooks)
		fmt.Printf("pacing %v\n", r.Pacing)
	}
	for _, c := range r.Campaigns {
		k := c.Counts
		fmt.Printf("campaign %s %s: delivered %d failed %d rejected %d sent %d queued %d\n",
			c.ID, c.Status, k.Delivered, k.Failed, k.Rejected, k.Sent, k.Queued)
	}
	fmt.Printf("carrier %v\nwallet %v\noutcomes %v\n", r.Operator, r.Wallet, r.Outcomes)
	for _, name := range containers {
		if u := r.Containers[name]; u != nil {
			fmt.Printf("%-24s cpu avg %5.1f%% peak %5.1f%%  mem avg %6.0fMiB peak %6.0fMiB\n",
				name, u.CPUAvg, u.CPUPeak, u.MemAvg, u.MemPeak)
		}
	}
	if seeded, ok := r.Sizes["seeded"]; ok {
		after, start := r.Sizes["after"], r.Sizes["start"]
		fmt.Printf("postgres: contacts %+d bytes (%.0f/contact), campaign %+d bytes (%.0f/msg)\n",
			seeded.Postgres-start.Postgres, float64(seeded.Postgres-start.Postgres)/float64(r.N*max(len(r.Tenants), 1)),
			after.Postgres-seeded.Postgres, float64(after.Postgres-seeded.Postgres)/float64(r.N*max(len(r.Tenants), 1)))
		var grown int64
		for table, size := range after.ClickHouse {
			grown += size - seeded.ClickHouse[table]
		}
		fmt.Printf("clickhouse: %+d bytes (%.0f/msg) %v\n", grown, float64(grown)/float64(r.N*max(len(r.Tenants), 1)), after.ClickHouse)
	}
	fmt.Printf("postgres active (samples): %v\n", top(r.Postgres, 6))
	for _, q := range r.SlowClickHouse {
		fmt.Printf("clickhouse %v\n", q)
	}
	for _, m := range r.Merges {
		fmt.Printf("clickhouse parts %v\n", m)
	}
	fmt.Printf("api errors: %v\nerrors: %v\n", r.APIErrors, r.Errors)
	printChecks(r.Checks)
}

func top(counts map[string]int, n int) []string {
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return counts[keys[i]] > counts[keys[j]] })
	var out []string
	for _, k := range keys[:min(n, len(keys))] {
		out = append(out, fmt.Sprintf("%d× %s", counts[k], k))
	}
	return out
}

func balance(api client) int64 {
	var balances []struct {
		Currency     string `json:"currency"`
		BalanceMinor int64  `json:"balanceMinor"`
	}
	_ = api.call("GET", "/v1/wallet/balances", nil, &balances)
	for _, b := range balances {
		if b.Currency == "INR" {
			return b.BalanceMinor
		}
	}
	return 0
}

// checkLocal is the guard: every URL on this machine, the database the local
// `sms` one, and each port published by the relay-local container that owns
// it. Docker holding the port means no SSH tunnel to the server can.
func checkLocal(apiURL, postgresURL, clickhouseURL string) error {
	owners := map[string]string{apiURL: apiContainer + " 8080/tcp",
		postgresURL: "relay-local-postgres 5432/tcp", clickhouseURL: "relay-local-clickhouse 8123/tcp"}
	for raw, owner := range owners {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return fmt.Errorf("unreadable URL %q", redact(raw))
		}
		switch u.Hostname() {
		case "127.0.0.1", "localhost", "::1":
		default:
			return fmt.Errorf("%s is not on this machine", redact(raw))
		}
		if strings.HasPrefix(u.Scheme, "postgres") && strings.TrimPrefix(u.Path, "/") != "sms" {
			return fmt.Errorf("database is %q, want sms", u.Path)
		}
		parts := strings.Fields(owner)
		published, err := exec.Command("docker", "port", parts[0], parts[1]).Output()
		if err != nil {
			return fmt.Errorf("container %s is not running", parts[0])
		}
		if !strings.Contains(string(published), "127.0.0.1:"+u.Port()) {
			return fmt.Errorf("port %s is not %s's (it publishes %s)", u.Port(), parts[0], strings.TrimSpace(string(published)))
		}
	}
	return nil
}

func redact(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Redacted()
	}
	return "?"
}

func readEnv(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	env := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if key, value, ok := strings.Cut(strings.TrimSpace(scanner.Text()), "="); ok && !strings.HasPrefix(key, "#") {
			env[key] = value
		}
	}
	return env, scanner.Err()
}

func portOf(addr string) string {
	_, port, _ := net.SplitHostPort(addr)
	return port
}

// clickhouse talks to the HTTP interface with the URL's credentials.
type clickhouse struct {
	base     string
	user     string
	password string
	database string
}

func newClickHouse(raw string) (clickhouse, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return clickhouse{}, err
	}
	password, _ := u.User.Password()
	return clickhouse{base: u.Scheme + "://" + u.Host + "/", user: u.User.Username(), password: password,
		database: strings.TrimPrefix(u.Path, "/")}, nil
}

func (c clickhouse) query(q string) (string, error) {
	req, err := http.NewRequest("POST", c.base+"?database="+url.QueryEscape(c.database), strings.NewReader(q))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(c.user, c.password)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		return "", errors.New(strings.TrimSpace(string(raw)))
	}
	return string(raw), nil
}

type sizes struct {
	Postgres   int64            `json:"postgresBytes"`
	ClickHouse map[string]int64 `json:"clickhouseBytes"`
}

func measure(ctx context.Context, admin *pgxpool.Pool, ch clickhouse) sizes {
	s := sizes{ClickHouse: map[string]int64{}}
	_ = admin.QueryRow(ctx, `SELECT pg_database_size('sms')`).Scan(&s.Postgres)
	out, _ := ch.query(`SELECT table, sum(bytes_on_disk) FROM system.parts
		WHERE database = currentDatabase() AND active GROUP BY table FORMAT TSV`)
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if table, size, ok := strings.Cut(line, "\t"); ok {
			s.ClickHouse[table], _ = strconv.ParseInt(size, 10, 64)
		}
	}
	return s
}

func outcomes(ch clickhouse, tenants []string) map[string]int {
	out, err := ch.query(`SELECT status, ifNull(error_code, ''), count() FROM messages FINAL` + tenantFilter(tenants) + ` GROUP BY 1, 2 FORMAT TSV`)
	result := map[string]int{}
	if err != nil {
		result["error: "+err.Error()] = 0
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) == 3 {
			result[strings.Trim(fields[0]+" "+fields[1], " ")], _ = strconv.Atoi(fields[2])
		}
	}
	return result
}

// slowClickHouse is where the warehouse spent its time during the run.
func slowClickHouse(ch clickhouse, since time.Time) []map[string]any {
	_, _ = ch.query("SYSTEM FLUSH LOGS")
	out, err := ch.query(fmt.Sprintf(`SELECT count() AS calls, round(sum(query_duration_ms) / 1000, 1) AS seconds,
		round(avg(query_duration_ms), 1) AS avgMs, sum(read_rows) AS readRows, sum(written_rows) AS writtenRows,
		substring(replaceRegexpAll(any(query), '\\s+', ' '), 1, 120) AS sample
		FROM system.query_log
		WHERE type = 'QueryFinish' AND event_time >= toDateTime(%d) AND query NOT ILIKE '%%system.%%'
		GROUP BY normalized_query_hash ORDER BY seconds DESC LIMIT 6 FORMAT JSONEachRow`, since.Unix()))
	if err != nil {
		return []map[string]any{{"error": err.Error()}}
	}
	var rows []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var row map[string]any
		if json.Unmarshal([]byte(line), &row) == nil {
			rows = append(rows, row)
		}
	}
	return rows
}

// merges is the warehouse's part churn during the run: parts inserted, and
// rows rewritten by merges.
func merges(ch clickhouse, since time.Time) []map[string]any {
	out, err := ch.query(fmt.Sprintf(`SELECT table, countIf(event_type = 'NewPart') AS newParts,
		sumIf(rows, event_type = 'NewPart') AS rowsInserted, countIf(event_type = 'MergeParts') AS merges,
		sumIf(rows, event_type = 'MergeParts') AS rowsMerged,
		round(sumIf(duration_ms, event_type = 'MergeParts') / 1000) AS mergeSeconds
		FROM system.part_log WHERE database = currentDatabase() AND event_time >= toDateTime(%d)
		GROUP BY table FORMAT JSONEachRow`, since.Unix()))
	if err != nil {
		return []map[string]any{{"error": err.Error()}}
	}
	var rows []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var row map[string]any
		if json.Unmarshal([]byte(line), &row) == nil {
			rows = append(rows, row)
		}
	}
	return rows
}

// apiErrors counts the API's error log lines since the run began, by message.
func apiErrors(since time.Time) map[string]int {
	out, _ := exec.Command("docker", "logs", "--since", since.Format(time.RFC3339), apiContainer).CombinedOutput()
	counts := map[string]int{}
	for _, line := range strings.Split(string(out), "\n") {
		var entry struct {
			Level string `json:"level"`
			Msg   string `json:"msg"`
			Error string `json:"error"`
		}
		if json.Unmarshal([]byte(line), &entry) != nil {
			continue
		}
		// A webhook for a reference the API cannot find is logged at INFO,
		// and in a load test it means a receipt was lost.
		unmatched := entry.Level == "INFO" && strings.Contains(entry.Msg, "message we did not send")
		if entry.Level != "ERROR" && entry.Level != "WARN" && !unmatched {
			continue
		}
		key := entry.Level + " " + entry.Msg
		if entry.Error != "" {
			key += ": " + entry.Error[:min(len(entry.Error), 100)]
		}
		counts[key]++
	}
	return counts
}

type usage struct {
	Samples int     `json:"samples"`
	CPUSum  float64 `json:"-"`
	CPUPeak float64 `json:"cpuPeakPct"`
	CPUAvg  float64 `json:"cpuAvgPct"`
	MemSum  float64 `json:"-"`
	MemPeak float64 `json:"memPeakMiB"`
	MemAvg  float64 `json:"memAvgMiB"`
}

type sampler struct {
	quit       chan struct{}
	wg         sync.WaitGroup
	mu         sync.Mutex
	containers map[string]*usage
	postgres   map[string]int
}

// startSampling records docker stats for the four containers and what Postgres
// is busy with, every two seconds. pg_stat_statements is not loaded in the
// production image, so active queries are sampled from pg_stat_activity.
func startSampling() *sampler {
	s := &sampler{quit: make(chan struct{}), containers: map[string]*usage{}, postgres: map[string]int{}}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			s.sample()
			select {
			case <-s.quit:
				return
			case <-tick.C:
			}
		}
	}()
	return s
}

func (s *sampler) sample() {
	var wg sync.WaitGroup
	var stats, active []byte
	wg.Add(2)
	go func() {
		defer wg.Done()
		args := append([]string{"stats", "--no-stream", "--format", "{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}"}, containers...)
		stats, _ = exec.Command("docker", args...).Output()
	}()
	go func() {
		defer wg.Done()
		active, _ = exec.Command("docker", "exec", "relay-local-postgres", "psql", "-U", "postgres", "-d", "sms", "-AtF", "\t", "-c",
			`SELECT coalesce(wait_event_type || ':' || wait_event, 'CPU'),
			        left(regexp_replace(query, '\s+', ' ', 'g'), 100)
			   FROM pg_stat_activity
			  WHERE state = 'active' AND datname = 'sms' AND pid <> pg_backend_pid()`).Output()
	}()
	wg.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, line := range strings.Split(strings.TrimSpace(string(stats)), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			continue
		}
		cpu, _ := strconv.ParseFloat(strings.TrimSuffix(fields[1], "%"), 64)
		mem := mebibytes(strings.TrimSpace(strings.Split(fields[2], "/")[0]))
		u := s.containers[fields[0]]
		if u == nil {
			u = &usage{}
			s.containers[fields[0]] = u
		}
		u.Samples++
		u.CPUSum += cpu
		u.MemSum += mem
		u.CPUPeak = max(u.CPUPeak, cpu)
		u.MemPeak = max(u.MemPeak, mem)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(active)), "\n") {
		if line != "" {
			s.postgres[line]++
		}
	}
}

func (s *sampler) stop() (map[string]*usage, map[string]int) {
	close(s.quit)
	s.wg.Wait()
	for _, u := range s.containers {
		u.CPUAvg = u.CPUSum / float64(u.Samples)
		u.MemAvg = u.MemSum / float64(u.Samples)
	}
	return s.containers, s.postgres
}

func mebibytes(text string) float64 {
	for _, unit := range []struct {
		suffix string
		scale  float64
	}{{"GiB", 1024}, {"MiB", 1}, {"KiB", 1.0 / 1024}, {"B", 1.0 / (1024 * 1024)}} {
		if number, ok := strings.CutSuffix(text, unit.suffix); ok {
			value, _ := strconv.ParseFloat(number, 64)
			return value * unit.scale
		}
	}
	return 0
}
