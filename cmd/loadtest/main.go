// Command loadtest sends one campaign end to end through the local
// production-like stack (scripts/local-stack.sh) to a fake operator SMSC on this
// Mac, and reports throughput, container load and storage per message.
//
//	go run ./cmd/loadtest --n 100000 --operator-tps 1000 --out /tmp/run.json
//
// Host-side URLs come from deploy/local/test.env. It refuses to run unless every
// URL is on localhost and the API, Postgres and ClickHouse ports are the
// relay-local containers'. The load-test tenant is dropped afterwards unless
// --keep is given; the operator account loadtest-ops@relay.test stays.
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
)

const apiContainer = "relay-local-api"

var containers = []string{apiContainer, "relay-local-postgres", "relay-local-clickhouse", "relay-local-redis"}

func main() {
	n := flag.Int("n", 1000, "recipients")
	operatorTPS := flag.Int("operator-tps", 500, "submits a second the fake operator accepts; above it ESME_RTHROTTLED")
	dlrDelay := flag.Duration("dlr-delay", 2*time.Second, "delay before each delivery receipt")
	dlrFailPct := flag.Float64("dlr-fail-pct", 0, "percent of receipts that are UNDELIV")
	maxTPS := flag.Int("max-tps", 0, "max_tps per bind on the connection (default operator-tps / binds)")
	window := flag.Int("window", 100, "window size per bind")
	binds := flag.Int("binds", 1, "parallel binds (one connection each)")
	listen := flag.String("listen", "0.0.0.0:2775", "fake SMSC listen address")
	smscHost := flag.String("smsc-host", "host.docker.internal", "fake SMSC host as the API container reaches it")
	apiURL := flag.String("api", "http://127.0.0.1:8080", "control API")
	envFile := flag.String("env", "deploy/local/test.env", "host-side URLs of the local stack")
	out := flag.String("out", "", "write the report as JSON here")
	timeout := flag.Duration("timeout", 45*time.Minute, "give up waiting for the campaign to settle")
	keep := flag.Bool("keep", false, "keep the load-test tenant's rows")
	flag.Parse()
	if *maxTPS == 0 {
		*maxTPS = max(*operatorTPS / *binds, 1)
	}
	if _, err := exec.LookPath("docker"); err != nil {
		home, _ := os.UserHomeDir()
		os.Setenv("PATH", filepath.Join(home, ".orbstack/bin")+":"+os.Getenv("PATH"))
	}

	env, err := readEnv(*envFile)
	if err != nil {
		log.Fatal(err)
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

	r := report{N: *n, Config: map[string]any{"operatorTps": *operatorTPS, "dlrDelay": dlrDelay.String(),
		"dlrFailPct": *dlrFailPct, "maxTpsPerBind": *maxTPS, "window": *window, "binds": *binds,
		"batchSize": 500, "smsc": *smscHost + ":" + portOf(*listen)}}
	if err := run(ctx, &r, admin, ch, *apiURL, *listen, *smscHost, *operatorTPS, *dlrDelay, *dlrFailPct,
		bindPlan{host: *smscHost, binds: *binds, tps: *maxTPS, window: *window}, *timeout, *keep); err != nil {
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

func run(ctx context.Context, r *report, admin *pgxpool.Pool, ch clickhouse, apiURL, listen, smscHost string,
	operatorTPS int, dlrDelay time.Duration, dlrFailPct float64, plan bindPlan, timeout time.Duration, keep bool) error {

	smsc, listener, err := startOperator(listen, operatorTPS, dlrDelay, dlrFailPct)
	if err != nil {
		return err
	}
	defer listener.Close()
	plan.port, _ = strconv.Atoi(portOf(listen))

	api := client{base: apiURL, http: &http.Client{Timeout: 30 * time.Second}}
	operator, err := operatorLogin(api)
	if err != nil {
		return err
	}
	r.Sizes = map[string]sizes{"start": measure(ctx, admin, ch)}

	t, err := provision(ctx, api, admin, r.N)
	if err != nil {
		return err
	}
	r.Tenant = t.ID
	if !keep {
		defer func() {
			if err := dropTenant(ctx, admin, ch, t); err != nil {
				r.Errors = append(r.Errors, "drop tenant: "+err.Error())
			} else {
				r.Dropped = true
			}
		}()
	}
	seedStart := time.Now()
	if err := loadContacts(ctx, admin, t, r.N); err != nil {
		return err
	}
	r.SeedSeconds = time.Since(seedStart).Seconds()

	plan.prefix = fmt.Sprintf("loadtest-%d-", time.Now().UnixNano())
	route, connections, err := openRoute(operator, plan)
	defer func() {
		if err := closeRoute(operator, route, connections); err != nil {
			r.Errors = append(r.Errors, "close route: "+err.Error())
		}
	}()
	if err != nil {
		return err
	}
	// The API binds active connections on its once-a-minute reload. A bind left
	// over from an earlier run can reconnect first, so only this run's count.
	bindBy := time.Now().Add(90 * time.Second)
	for smsc.boundAs(plan.prefix) < plan.binds {
		if time.Now().After(bindBy) {
			return fmt.Errorf("the API did not bind to the fake SMSC at %s:%d within 90s", smscHost, plan.port)
		}
		time.Sleep(time.Second)
	}
	r.Sizes["seeded"] = measure(ctx, admin, ch)
	before := balance(t.api)

	sample := startSampling()
	start := time.Now()
	type launched struct {
		campaign campaign
		err      error
	}
	done := make(chan launched, 1)
	go func() {
		long := t.api
		long.http = &http.Client{Timeout: timeout}
		var c campaign
		err := long.call("POST", "/v1/campaigns", map[string]any{"name": "Load test " + start.Format(time.RFC3339),
			"channel": "SMS", "country": "IN", "listId": t.List, "senderId": t.Sender, "templateId": t.Template}, &c)
		done <- launched{c, err}
	}()

	var current campaign
	var launchedAt, settledAt time.Time
	lastChange, lastSettled := time.Now(), -1
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	deadline := time.After(timeout)
wait:
	for {
		select {
		case l := <-done:
			if l.err != nil {
				sample.stop()
				return fmt.Errorf("launch: %w", l.err)
			}
			current, launchedAt = l.campaign, time.Now()
		case <-deadline:
			r.Errors = append(r.Errors, fmt.Sprintf("timed out after %s", timeout))
			break wait
		case <-tick.C:
		}
		if current.ID != "" {
			if err := t.api.call("GET", "/v1/campaigns/"+current.ID, nil, &current); err != nil {
				r.Errors = append(r.Errors, err.Error())
			}
		}
		k := current.Counts
		settled := k.Delivered + k.Failed + k.Rejected + k.Read
		fmt.Printf("%6.0fs submits=%d throttled=%d dlrs=%d acks=%d | %s queued=%d sent=%d delivered=%d failed=%d rejected=%d\n",
			time.Since(start).Seconds(), smsc.submits.Load(), smsc.throttles.Load(), smsc.dlrs.Load(),
			smsc.dlrAcks.Load(), current.Status, k.Queued, k.Sent, k.Delivered, k.Failed, k.Rejected)
		if settled != lastSettled {
			lastSettled, lastChange = settled, time.Now()
		}
		if current.ID != "" && k.Queued == 0 && k.Sent == 0 && settled >= current.Recipients {
			settledAt = time.Now()
			break
		}
		// Every receipt was sent and acknowledged and the counts stopped moving:
		// whatever is still unsettled never will be.
		if current.ID != "" && smsc.dlrAcks.Load() >= smsc.submits.Load() && time.Since(lastChange) > time.Minute {
			r.Errors = append(r.Errors, fmt.Sprintf("stalled: %d messages still 'sent' a minute after the last receipt was acknowledged", k.Sent))
			break
		}
	}
	r.Containers, r.Postgres = sample.stop()
	r.Sizes["after"] = measure(ctx, admin, ch)

	r.Campaign = current
	r.Operator = map[string]int64{"binds": smsc.binds.Load(), "submits": smsc.submits.Load(),
		"throttled": smsc.throttles.Load(), "dlrsSent": smsc.dlrs.Load(), "undelivered": smsc.undelivered.Load(),
		"dlrAcks": smsc.dlrAcks.Load()}
	if !launchedAt.IsZero() {
		r.LaunchSeconds = launchedAt.Sub(start).Seconds()
	}
	if settledAt.IsZero() {
		settledAt = lastChange // stalled or timed out: up to the last settlement seen
	}
	r.WallSeconds = settledAt.Sub(start).Seconds()
	if first, last := smsc.first.Load(), smsc.last.Load(); last > first {
		window := time.Duration(last - first).Seconds()
		r.SubmitRate = float64(smsc.submits.Load()) / window
		r.SettleRate = float64(current.Counts.Delivered+current.Counts.Failed) /
			settledAt.Sub(time.Unix(0, first).Add(dlrDelay)).Seconds()
	}
	r.Outcomes = outcomes(ch, t.ID)
	r.SlowClickHouse = slowClickHouse(ch, start)
	r.Merges = merges(ch, start)
	r.APIErrors = apiErrors(start)

	if current.ID == "" {
		return nil // never launched or still launching: no counts to check
	}
	after := balance(t.api)
	r.Wallet = map[string]int64{"funded": t.funded, "before": before, "after": after, "charged": before - after,
		"expected": int64(current.Recipients-current.Counts.Failed-current.Counts.Rejected) * perSegmentMinor}
	if r.Wallet["charged"] != r.Wallet["expected"] {
		r.Errors = append(r.Errors, fmt.Sprintf("wallet charged %d, expected %d (not failed x %d)",
			r.Wallet["charged"], r.Wallet["expected"], perSegmentMinor))
	}
	k := current.Counts
	if k.Delivered+k.Failed+k.Rejected+k.Read != current.Recipients {
		r.Errors = append(r.Errors, fmt.Sprintf("counts do not add up: delivered %d + failed %d + rejected %d != recipients %d",
			k.Delivered, k.Failed, k.Rejected, current.Recipients))
	}
	if accepted := smsc.submits.Load() - smsc.undelivered.Load(); int64(k.Delivered+k.Read) != accepted {
		r.Errors = append(r.Errors, fmt.Sprintf("delivered %d, but the operator accepted %d and reported %d undelivered",
			k.Delivered+k.Read, smsc.submits.Load(), smsc.undelivered.Load()))
	}
	return nil
}

type campaign struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	Recipients int    `json:"recipients"`
	Counts     struct {
		Queued, Sent, Delivered, Failed, Rejected, Read, Cancelled int
	} `json:"counts"`
}

type report struct {
	N              int               `json:"n"`
	Config         map[string]any    `json:"config"`
	Tenant         string            `json:"tenant"`
	SeedSeconds    float64           `json:"seedSeconds"`
	LaunchSeconds  float64           `json:"launchSeconds"`
	WallSeconds    float64           `json:"wallSeconds"`
	SubmitRate     float64           `json:"submitPerSecond"`
	SettleRate     float64           `json:"settlePerSecond"`
	Campaign       campaign          `json:"campaign"`
	Operator       map[string]int64  `json:"operator"`
	Wallet         map[string]int64  `json:"wallet"`
	Outcomes       map[string]int    `json:"outcomes"`
	Containers     map[string]*usage `json:"containers"`
	Postgres       map[string]int    `json:"postgresActive"`
	SlowClickHouse []map[string]any  `json:"slowClickHouse"`
	Merges         []map[string]any  `json:"clickhouseMerges"`
	Sizes          map[string]sizes  `json:"sizes"`
	APIErrors      map[string]int    `json:"apiErrors"`
	Errors         []string          `json:"errors"`
	Dropped        bool              `json:"dropped"`
}

func (r report) print() {
	k := r.Campaign.Counts
	fmt.Printf("\nN=%d  launch %.1fs  wall %.1fs  submit %.0f/s  settle %.0f/s\n",
		r.N, r.LaunchSeconds, r.WallSeconds, r.SubmitRate, r.SettleRate)
	fmt.Printf("campaign %s %s: delivered %d failed %d rejected %d sent %d queued %d\n",
		r.Campaign.ID, r.Campaign.Status, k.Delivered, k.Failed, k.Rejected, k.Sent, k.Queued)
	fmt.Printf("operator %v\nwallet %v\noutcomes %v\n", r.Operator, r.Wallet, r.Outcomes)
	for _, name := range containers {
		if u := r.Containers[name]; u != nil {
			fmt.Printf("%-24s cpu avg %5.1f%% peak %5.1f%%  mem avg %6.0fMiB peak %6.0fMiB\n",
				name, u.CPUAvg, u.CPUPeak, u.MemAvg, u.MemPeak)
		}
	}
	if seeded, ok := r.Sizes["seeded"]; ok {
		after, start := r.Sizes["after"], r.Sizes["start"]
		fmt.Printf("postgres: contacts %+d bytes (%.0f/contact), campaign %+d bytes (%.0f/msg)\n",
			seeded.Postgres-start.Postgres, float64(seeded.Postgres-start.Postgres)/float64(r.N),
			after.Postgres-seeded.Postgres, float64(after.Postgres-seeded.Postgres)/float64(r.N))
		var grown int64
		for table, size := range after.ClickHouse {
			grown += size - seeded.ClickHouse[table]
		}
		fmt.Printf("clickhouse: %+d bytes (%.0f/msg) %v\n", grown, float64(grown)/float64(r.N), after.ClickHouse)
	}
	fmt.Printf("postgres active (samples): %v\n", top(r.Postgres, 6))
	for _, q := range r.SlowClickHouse {
		fmt.Printf("clickhouse %v\n", q)
	}
	for _, m := range r.Merges {
		fmt.Printf("clickhouse parts %v\n", m)
	}
	fmt.Printf("api errors: %v\nerrors: %v\n", r.APIErrors, r.Errors)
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

func outcomes(ch clickhouse, tenantID string) map[string]int {
	out, err := ch.query(fmt.Sprintf(`SELECT status, ifNull(error_code, ''), count() FROM messages FINAL
		WHERE tenant_id = '%s' GROUP BY 1, 2 FORMAT TSV`, tenantID))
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
		if json.Unmarshal([]byte(line), &entry) != nil || (entry.Level != "ERROR" && entry.Level != "WARN") {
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
