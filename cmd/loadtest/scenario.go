package main

// Scenario mode: a day's shape rather than one burst. A big backlog of
// campaigns launches at t=0, and while it drains new tenants keep arriving,
// each launching one to three campaigns. The fake carrier is reached through
// several RCS accounts (rcs_connections of one vendor, as an operator holds
// several Airtel customer ids), each paced at LOADTEST_RCS_TPS, so the run
// shows whether the aggregate rate holds, whether late campaigns wait behind
// the backlog, and whether every message settles exactly once.
//
//	LOADTEST_RCS_TPS=266 loadtest --channel rcs --scenario --accounts 7 \
//	    --big-tenants 10 --big-n 1000000 --arrive-every 10m --arrive-until 80m \
//	    --arrive-n 100000 --arrive-pattern 2,1,3 --out s.json --timeline s.csv
//
// Everything is kept (as --keep): reconcile, then delete the tenants with
// the cleanup script.

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saeedafri/sms-be/internal/platform/secrets"
	"github.com/saeedafri/sms-be/internal/store"
)

var (
	scenarioMode  = flag.Bool("scenario", false, "rcs: run the arriving-campaigns scenario instead of one burst")
	accountCount  = flag.Int("accounts", 1, "scenario: fake carrier accounts (rcs_connections) the traffic spreads over; LOADTEST_RCS_TPS is each one's max_tps")
	bigTenants    = flag.Int("big-tenants", 10, "scenario: tenants launching one big campaign each at t=0")
	bigN          = flag.Int("big-n", 1000000, "scenario: recipients of each big campaign")
	arriveEvery   = flag.Duration("arrive-every", 10*time.Minute, "scenario: a new tenant arrives this often")
	arriveUntil   = flag.Duration("arrive-until", 80*time.Minute, "scenario: last arrival offset")
	arriveN       = flag.Int("arrive-n", 100000, "scenario: recipients of each arriving campaign")
	arrivePattern = flag.String("arrive-pattern", "2,1,3", "scenario: campaigns per arriving tenant, cycled")
	timelineFile  = flag.String("timeline", "", "scenario: per-10s timeline CSV")
	roundCount    = flag.Int("rounds", 0, "scenario: instead of one big campaign each, the big tenants launch a new campaign on the SAME list every round, the next round once this one settled (contacts reused, every campaign's recipients still unique)")
	roundsFile    = flag.String("rounds-file", "", "scenario: one JSON line per finished round, written as it finishes")
	stopFile      = flag.String("stop-file", "", "scenario: when this file exists no further round starts")
	sampleEvery   = flag.Int("sample-every", 1, "keep one latency sample in this many (long runs)")
	latencySample atomic.Int64
)

// scenarioCampaign is one campaign of the scenario and what happened to it.
type scenarioCampaign struct {
	Kind           string  `json:"kind"` // big or late
	Tenant         string  `json:"tenant"`
	ID             string  `json:"id"`
	Recipients     int     `json:"recipients"`
	CarrierTpl     string  `json:"carrierTemplate"`
	Round          int     `json:"round,omitempty"`
	LaunchOffset   float64 `json:"launchOffsetS"`   // POST sent, seconds after t0
	LaunchSeconds  float64 `json:"launchSeconds"`   // POST round trip
	FirstSendWait  float64 `json:"firstSendWaitS"`  // first carrier send minus POST sent
	LastSendOffset float64 `json:"lastSendOffsetS"` // last carrier send, seconds after t0
	FinishOffset   float64 `json:"finishOffsetS"`   // every recipient settled (poll), after t0
	CarrierSends   int64   `json:"carrierSends"`
	SendRate       float64 `json:"sendRate"` // carrier sends / (last - first)
	Counts         struct {
		Queued, Sent, Delivered, Failed, Rejected, Read, Cancelled int
	} `json:"counts"`
	err  error
	list string
	tpl  string
}

type scenarioTenant struct {
	tenant
	kind      string
	n         int
	campaigns []*scenarioCampaign
	at        time.Duration
	before    int64
	charged   int64
	expected  int64
}

type scenarioReport struct {
	Config      map[string]any            `json:"config"`
	SeedSeconds float64                   `json:"seedSeconds"`
	Campaigns   []*scenarioCampaign       `json:"campaigns"`
	Tenants     []string                  `json:"tenants"`
	Pacing      map[string]any            `json:"carrierPacing"`
	PerAccount  map[string]map[string]any `json:"perAccount"`
	Saturated   map[string]any            `json:"saturated"`
	Webhooks    map[string]any            `json:"webhooks"`
	Operator    map[string]int64          `json:"operator"`
	Wallet      map[string]int64          `json:"wallet"`
	Outcomes    map[string]int            `json:"outcomes"`
	APIErrors   map[string]int            `json:"apiErrors"`
	Sizes       map[string]sizes          `json:"sizes"`
	WallSeconds float64                   `json:"wallSeconds"`
	Errors      []string                  `json:"errors"`
	StartUnix   int64                     `json:"startUnix"`
	EndUnix     int64                     `json:"endUnix"`
	Totals      map[string]int64          `json:"totals"`
	LateWaits   map[string]float64        `json:"lateFirstSendWaits"`
}

func runScenario(ctx context.Context, admin *pgxpool.Pool, ch clickhouse, o options, out string) {
	r := &scenarioReport{Config: map[string]any{"accounts": *accountCount, "accountTPS": os.Getenv("LOADTEST_RCS_TPS"),
		"bigTenants": *bigTenants, "bigN": *bigN, "arriveEvery": arriveEvery.String(), "arriveUntil": arriveUntil.String(),
		"arriveN": *arriveN, "arrivePattern": *arrivePattern, "rcsRespDelay": o.rcsRespDelay.String(),
		"dlrDelay": o.dlrDelay.String(), "readPct": o.readPct, "webhookConcurrency": o.webhookWorkers},
		Wallet: map[string]int64{}}
	err := scenario(ctx, r, admin, ch, o)
	if err != nil {
		r.Errors = append(r.Errors, err.Error())
	}
	raw, _ := json.MarshalIndent(r, "", "  ")
	if out != "" {
		if werr := os.WriteFile(out, raw, 0o644); werr != nil {
			fmt.Println("write report:", werr)
		}
	}
	printScenario(r)
	if len(r.Errors) > 0 {
		os.Exit(1)
	}
}

func scenario(ctx context.Context, r *scenarioReport, admin *pgxpool.Pool, ch clickhouse, o options) error {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns, transport.MaxIdleConnsPerHost = 256, 256
	api := client{base: o.apiURL, http: &http.Client{Timeout: 60 * time.Second, Transport: transport}}
	operator, err := operatorLogin(api)
	if err != nil {
		return err
	}
	r.Sizes = map[string]sizes{"start": measure(ctx, admin, ch)}

	// The carrier and its accounts.
	token, keyB64 := o.apiEnv["RCS_WEBHOOK_TOKEN"], o.apiEnv["CONNECTION_ENCRYPTION_KEY"]
	box, err := secrets.NewBox(keyB64)
	if err != nil || token == "" {
		return fmt.Errorf("api env: webhook token or connection key missing: %v", err)
	}
	hookURL := strings.TrimRight(o.apiURL, "/") + "/v1/carrier-webhooks/rcs/trustsignal/" + token
	rcs := &trustsignal{respDelay: o.rcsRespDelay, dlrDelay: o.dlrDelay, readDelay: o.readDelay,
		failPct: o.rcsFailPct, undeliveredPct: o.dlrFailPct, readPct: o.readPct, apiKeys: map[string]bool{},
		hook: newWebhookPoster(hookURL, o.webhookWorkers, o.webhookRate)}
	keys := make([]string, *accountCount)
	for i := range keys {
		keys[i] = fmt.Sprintf("lt-key-%d-%02d", time.Now().UnixNano(), i)
		rcs.apiKeys[keys[i]] = true
	}
	server, err := startTrustsignal(o.rcsListen, rcs)
	if err != nil {
		return err
	}
	defer server.Close()
	environment := o.apiEnv["SMPP_ENVIRONMENT"]
	if environment == "" {
		environment = "live"
	}
	baseURL := "http://" + net.JoinHostPort(o.rcsHost, portOf(o.rcsListen))
	accounts, err := openRCSAccounts(ctx, operator, admin, box, baseURL, keys, environment)
	defer func() {
		if cerr := closeRCS(ctx, operator, admin, rcsAccount{route: accounts.route}); cerr != nil {
			r.Errors = append(r.Errors, "close rcs: "+cerr.Error())
		}
	}()
	if err != nil {
		return err
	}

	// Tenants: the big ones, then one per arrival.
	pattern := []int{}
	for _, part := range strings.Split(*arrivePattern, ",") {
		if n, perr := strconv.Atoi(strings.TrimSpace(part)); perr == nil && n > 0 {
			pattern = append(pattern, n)
		}
	}
	var tenants []*scenarioTenant
	bigCampaigns := 1
	if *roundCount > 0 {
		bigCampaigns = 0
	}
	for range *bigTenants {
		tenants = append(tenants, &scenarioTenant{kind: "big", n: *bigN, campaigns: make([]*scenarioCampaign, bigCampaigns)})
	}
	arrivals := 0
	if *arriveEvery > 0 {
		for at := *arriveEvery; at <= *arriveUntil; at += *arriveEvery {
			c := pattern[arrivals%len(pattern)]
			tenants = append(tenants, &scenarioTenant{kind: "late", n: *arriveN, at: at, campaigns: make([]*scenarioCampaign, c)})
			arrivals++
		}
	}
	for i, t := range tenants {
		pt, perr := provision(ctx, api, admin, t.n*max(len(t.campaigns), 1)*max(*roundCount, 1), "RCS")
		t.tenant = pt
		if pt.ID != "" {
			r.Tenants = append(r.Tenants, pt.ID)
		}
		if perr != nil {
			return fmt.Errorf("provision tenant %d: %w", i, perr)
		}
		for k := range t.campaigns {
			c := &scenarioCampaign{Kind: t.kind, Tenant: pt.ID, Recipients: t.n, list: pt.List, tpl: pt.Template}
			if k > 0 {
				if c.list, c.tpl, err = extraListAndTemplate(ctx, &t.tenant, admin, k); err != nil {
					return err
				}
			}
			if err := admin.QueryRow(ctx, `SELECT carrier_template_id FROM templates WHERE id = $1`, c.tpl).Scan(&c.CarrierTpl); err != nil {
				return err
			}
			t.campaigns[k] = c
			r.Campaigns = append(r.Campaigns, c)
		}
	}
	fmt.Printf("provisioned %d tenants, %d campaigns; seeding contacts\n", len(tenants), len(r.Campaigns))
	seedStart := time.Now()
	var seed sync.WaitGroup
	seedErrs := make(chan error, len(r.Campaigns)+len(tenants))
	sem := make(chan struct{}, 6)
	for _, t := range tenants {
		for k, c := range t.campaigns {
			seed.Add(1)
			go func() {
				defer seed.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				if err := seedList(ctx, admin, t.ID, c.list, k*t.n, t.n); err != nil {
					seedErrs <- err
				}
			}()
		}
	}
	if *roundCount > 0 {
		for _, t := range tenants {
			if t.kind != "big" {
				continue
			}
			seed.Add(1)
			go func() {
				defer seed.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				if err := seedList(ctx, admin, t.ID, t.List, 0, t.n); err != nil {
					seedErrs <- err
				}
			}()
		}
	}
	seed.Wait()
	close(seedErrs)
	for e := range seedErrs {
		return e
	}
	if _, err := admin.Exec(ctx, `ANALYZE contacts; ANALYZE contact_list_members`); err != nil {
		return err
	}
	r.SeedSeconds = time.Since(seedStart).Seconds()
	fmt.Printf("seeded in %.0fs; waiting for the API to load %d accounts\n", r.SeedSeconds, len(accounts.connections))
	for _, conn := range accounts.connections {
		if err := waitRCS(ctx, admin, rcsAccount{connection: conn}, 90*time.Second); err != nil {
			return err
		}
	}
	r.Sizes["seeded"] = measure(ctx, admin, ch)
	for _, t := range tenants {
		t.before = balance(t.api)
	}

	// t0.
	start := time.Now()
	r.StartUnix = start.Unix()
	var mu sync.Mutex // guards r.Campaigns, t.campaigns and each campaign's fields
	launchOne := func(t *scenarioTenant, c *scenarioCampaign, name string) {
		long := t.api
		long.http = &http.Client{Timeout: 30 * time.Minute}
		sent := time.Now()
		var got campaign
		err := long.call("POST", "/v1/campaigns", map[string]any{
			"name":    name,
			"channel": "RCS", "country": "IN", "listId": c.list, "senderId": t.Sender, "templateId": c.tpl}, &got)
		mu.Lock()
		c.LaunchOffset = sent.Sub(start).Seconds()
		c.LaunchSeconds = time.Since(sent).Seconds()
		c.ID, c.err = got.ID, err
		mu.Unlock()
	}
	launch := func(t *scenarioTenant) {
		var wg sync.WaitGroup
		for k, c := range t.campaigns {
			wg.Add(1)
			go func() {
				defer wg.Done()
				launchOne(t, c, fmt.Sprintf("Scenario %s %d %s", t.kind, k, start.Format(time.RFC3339)))
			}()
		}
		wg.Wait()
	}
	// pollOne refreshes a campaign's counts; it reports whether it has settled.
	pollOne := func(t *scenarioTenant, c *scenarioCampaign) bool {
		mu.Lock()
		id, done := c.ID, c.FinishOffset > 0
		mu.Unlock()
		if id == "" {
			return false
		}
		if done {
			return true
		}
		var got campaign
		if err := t.api.call("GET", "/v1/campaigns/"+id, nil, &got); err != nil {
			return false
		}
		k := got.Counts
		finished := k.Queued == 0 && k.Sent == 0 && k.Delivered+k.Failed+k.Rejected+k.Read >= got.Recipients && got.Recipients > 0
		mu.Lock()
		c.Counts = got.Counts
		if finished && c.FinishOffset == 0 {
			c.FinishOffset = time.Since(start).Seconds()
		}
		mu.Unlock()
		return finished
	}
	roundsDone := make(chan struct{})
	if *roundCount > 0 {
		var bigs []*scenarioTenant
		for _, t := range tenants {
			if t.kind == "big" {
				bigs = append(bigs, t)
			}
		}
		var roundsOut *os.File
		if *roundsFile != "" {
			if roundsOut, err = os.Create(*roundsFile); err != nil {
				return err
			}
		}
		go func() {
			defer close(roundsDone)
			if roundsOut != nil {
				defer roundsOut.Close()
			}
			for rn := 1; rn <= *roundCount; rn++ {
				if *stopFile != "" {
					if _, err := os.Stat(*stopFile); err == nil {
						fmt.Printf("stop file found: no round %d\n", rn)
						return
					}
				}
				var cs []*scenarioCampaign
				for _, t := range bigs {
					tpl, terr := roundTemplate(ctx, &t.tenant, admin, rn)
					if terr != nil {
						mu.Lock()
						r.Errors = append(r.Errors, fmt.Sprintf("round %d template: %v", rn, terr))
						mu.Unlock()
						return
					}
					c := &scenarioCampaign{Kind: "big", Round: rn, Tenant: t.ID, Recipients: t.n, list: t.List, tpl: tpl}
					_ = admin.QueryRow(ctx, `SELECT carrier_template_id FROM templates WHERE id = $1`, tpl).Scan(&c.CarrierTpl)
					mu.Lock()
					t.campaigns = append(t.campaigns, c)
					r.Campaigns = append(r.Campaigns, c)
					mu.Unlock()
					cs = append(cs, c)
				}
				accepted0, began := rcs.accepted.Load(), time.Now()
				var wg sync.WaitGroup
				for i, t := range bigs {
					wg.Add(1)
					go func() {
						defer wg.Done()
						launchOne(t, cs[i], fmt.Sprintf("Scenario round %d %s", rn, start.Format(time.RFC3339)))
					}()
				}
				wg.Wait()
				launched := time.Since(began).Seconds()
				stalled := false
				for {
					time.Sleep(2 * time.Second)
					done := 0
					for i, t := range bigs {
						if pollOne(t, cs[i]) {
							done++
						}
					}
					if done == len(cs) {
						break
					}
					if time.Since(began) > 60*time.Minute {
						stalled = true
						break
					}
				}
				took := time.Since(began).Seconds()
				line := map[string]any{"round": rn, "launchUnix": began.Unix(), "finishUnix": time.Now().Unix(),
					"seconds": math.Round(took*10) / 10, "launchSeconds": math.Round(launched*10) / 10,
					"recipients": len(cs) * cs[0].Recipients, "settledPerSecond": math.Round(float64(len(cs)*cs[0].Recipients) / took),
					"carrierAcceptedInRound": rcs.accepted.Load() - accepted0, "carrierAcceptedTotal": rcs.accepted.Load(),
					"webhookFailed": rcs.hook.failed.Load(), "webhookRetries": rcs.hook.retries.Load(), "stalled": stalled}
				ids, tids := []string{}, []string{}
				mu.Lock()
				for _, c := range cs {
					ids, tids = append(ids, c.ID), append(tids, c.Tenant)
					if c.err != nil {
						r.Errors = append(r.Errors, fmt.Sprintf("round %d launch: %v", rn, c.err))
					}
				}
				mu.Unlock()
				line["campaigns"], line["tenants"] = ids, tids
				raw, _ := json.Marshal(line)
				if roundsOut != nil {
					fmt.Fprintln(roundsOut, string(raw))
					_ = roundsOut.Sync()
				}
				fmt.Printf("ROUND %d: %.0fs, %v/s settled, launch %.1fs, carrier total %d\n", rn, took, line["settledPerSecond"], launched, rcs.accepted.Load())
				if stalled {
					mu.Lock()
					r.Errors = append(r.Errors, fmt.Sprintf("round %d did not settle within 60 min", rn))
					mu.Unlock()
					return
				}
			}
		}()
	} else {
		close(roundsDone)
	}
	var launches sync.WaitGroup
	for _, t := range tenants {
		if t.kind == "big" && *roundCount > 0 {
			continue
		}
		launches.Add(1)
		go func() {
			defer launches.Done()
			if t.at > 0 {
				select {
				case <-time.After(time.Until(start.Add(t.at))):
				case <-ctx.Done():
					return
				}
			}
			launch(t)
			fmt.Printf("%6.0fs launched %s tenant %s: %d campaign(s) x %d\n", time.Since(start).Seconds(), t.kind, t.ID, len(t.campaigns), t.n)
		}()
	}
	allLaunched := make(chan struct{})
	go func() { launches.Wait(); close(allLaunched) }()

	var timeline *os.File
	if *timelineFile != "" {
		if timeline, err = os.Create(*timelineFile); err != nil {
			return err
		}
		defer timeline.Close()
		fmt.Fprintln(timeline, "t,carrier_accepted,send_rate_10s,launched_recipients,backlog_not_sent,queued,sent,settled,webhooks_pending,active_campaigns,late_active")
	}
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	deadline := time.After(o.timeout)
	launchedDone := false
	var lastAccepted int64
	lastChange := time.Now()
	lastSettled := -1
	var endAt time.Time
poll:
	for {
		select {
		case <-allLaunched:
			allLaunched = nil
			launchedDone = true
			continue
		case <-deadline:
			r.Errors = append(r.Errors, "timed out")
			break poll
		case <-tick.C:
		}
		var launchedRecipients, queued, sent, settled, active, lateActive int
		finished := 0
		mu.Lock()
		snapshot := slices.Clone(r.Campaigns)
		mu.Unlock()
		for _, c := range snapshot {
			if c.Round == 0 {
				pollOne(tenantOf(tenants, c), c) // round campaigns are polled by their round
			}
			mu.Lock()
			if c.ID != "" {
				k := c.Counts
				launchedRecipients += c.Recipients
				queued += k.Queued
				sent += k.Sent
				settled += k.Delivered + k.Failed + k.Rejected + k.Read
				if c.FinishOffset > 0 {
					finished++
				} else {
					active++
					if c.Kind == "late" {
						lateActive++
					}
				}
			}
			mu.Unlock()
		}
		roundsOver := false
		select {
		case <-roundsDone:
			roundsOver = true
		default:
		}
		accepted := rcs.accepted.Load()
		rate := float64(accepted-lastAccepted) / 10
		lastAccepted = accepted
		if timeline != nil {
			fmt.Fprintf(timeline, "%.0f,%d,%.1f,%d,%d,%d,%d,%d,%d,%d,%d\n", time.Since(start).Seconds(), accepted, rate,
				launchedRecipients, int64(launchedRecipients)-accepted, queued, sent, settled, rcs.hook.pending.Load(), active, lateActive)
		}
		fmt.Printf("%6.0fs carrier %d (%.0f/s) backlog %d settled %d active %d (late %d) webhooks pending %d\n",
			time.Since(start).Seconds(), accepted, rate, int64(launchedRecipients)-accepted, settled, active, lateActive, rcs.hook.pending.Load())
		if settled != lastSettled {
			lastSettled, lastChange = settled, time.Now()
		}
		if launchedDone && roundsOver && finished == len(snapshot) && rcs.drained() {
			endAt = time.Now()
			break
		}
		if launchedDone && roundsOver && rcs.drained() && time.Since(lastChange) > 2*time.Minute {
			r.Errors = append(r.Errors, "stalled: counts stopped moving for 2 minutes")
			break
		}
	}
	if endAt.IsZero() {
		endAt = lastChange
	}
	r.EndUnix = endAt.Unix()
	r.WallSeconds = endAt.Sub(start).Seconds()

	// Per campaign, from the carrier's view.
	rcs.secMu.Lock()
	for _, c := range r.Campaigns {
		if c.err != nil {
			r.Errors = append(r.Errors, fmt.Sprintf("launch %s: %v", c.Tenant, c.err))
		}
		if seen := rcs.templates[c.CarrierTpl]; seen != nil {
			c.CarrierSends = seen.Count
			c.FirstSendWait = time.Unix(0, seen.First).Sub(start).Seconds() - c.LaunchOffset
			c.LastSendOffset = time.Unix(0, seen.Last).Sub(start).Seconds()
			if span := time.Duration(seen.Last - seen.First).Seconds(); span > 0 {
				c.SendRate = math.Round(float64(seen.Count)/span*10) / 10
			}
		}
		if c.CarrierSends != int64(c.Recipients) {
			r.Errors = append(r.Errors, fmt.Sprintf("campaign %s: carrier saw %d sends for %d recipients", c.ID, c.CarrierSends, c.Recipients))
		}
	}
	// Per account pacing, and the aggregate while the backlog kept every account busy.
	capTPS, _ := strconv.Atoi(os.Getenv("LOADTEST_RCS_TPS"))
	r.PerAccount = map[string]map[string]any{}
	var lo, hi int64 = math.MaxInt64, 0
	for sec := range rcs.perSecond {
		lo, hi = min(lo, sec), max(hi, sec)
	}
	for i, key := range keys {
		perKey := rcs.keySecond[key]
		var total, max1, over, maxOver int64
		for _, n := range perKey {
			total += n
			max1 = max(max1, n)
			if capTPS > 0 && n > int64(capTPS) {
				over++
				maxOver = max(maxOver, n-int64(capTPS))
			}
		}
		r.PerAccount[fmt.Sprintf("account%02d", i)] = map[string]any{"sends": total, "max1s": max1,
			"secondsOverCap": over, "maxOverCap": maxOver, "seconds": len(perKey)}
	}
	rcs.secMu.Unlock()
	r.Pacing = rcs.pacing(capTPS * max(*accountCount, 1))
	// Saturated window: from the first full second until the last second the
	// backlog was still non-empty (the last carrier send of any campaign
	// minus the slowest campaign's tail is not knowable here, so the window
	// is first second + 1 to the last second with a send, minus 60 s of tail).
	rcs.secMu.Lock()
	var lastBusy float64
	for _, c := range r.Campaigns {
		lastBusy = max(lastBusy, c.LastSendOffset)
	}
	from, to := lo+1, start.Unix()+int64(lastBusy)-60
	var window []int64
	for sec := from; sec <= to; sec++ {
		window = append(window, rcs.perSecond[sec])
	}
	rcs.secMu.Unlock()
	if len(window) > 0 {
		sorted := slices.Clone(window)
		slices.Sort(sorted)
		var sum int64
		for _, n := range window {
			sum += n
		}
		r.Saturated = map[string]any{"seconds": len(window), "avg": math.Round(float64(sum)/float64(len(window))*10) / 10,
			"p1": sorted[len(sorted)/100], "p5": sorted[len(sorted)*5/100], "p50": sorted[len(sorted)/2],
			"p99": sorted[min(len(sorted)-1, len(sorted)*99/100)], "min": sorted[0], "max": sorted[len(sorted)-1],
			"target": capTPS * *accountCount, "expectedAt": (capTPS - 1) * *accountCount}
	}

	r.Webhooks = rcs.hook.summary()
	r.Operator = rcs.counters()
	r.Outcomes = map[string]int{}
	r.APIErrors = apiErrors(start)
	r.Sizes["after"] = measure(ctx, admin, ch)
	r.Totals = map[string]int64{"recipients": 0, "carrierAccepted": rcs.accepted.Load(), "carrierRequests": rcs.requests.Load()}
	for _, c := range r.Campaigns {
		r.Totals["recipients"] += int64(c.Recipients)
	}
	if r.Totals["recipients"] != r.Totals["carrierAccepted"] {
		r.Errors = append(r.Errors, fmt.Sprintf("carrier accepted %d, recipients %d", r.Totals["carrierAccepted"], r.Totals["recipients"]))
	}
	price := pricePerMessage("RCS")
	for _, t := range tenants {
		t.charged = t.before - balance(t.api)
		for _, c := range t.campaigns {
			k := c.Counts
			t.expected += int64(c.Recipients-k.Failed-k.Rejected) * price
			if k.Delivered+k.Failed+k.Rejected+k.Read != c.Recipients {
				r.Errors = append(r.Errors, fmt.Sprintf("campaign %s: counts do not add up", c.ID))
			}
		}
		r.Wallet["charged"] += t.charged
		r.Wallet["expected"] += t.expected
		if t.charged != t.expected {
			r.Errors = append(r.Errors, fmt.Sprintf("tenant %s: charged %d expected %d", t.ID, t.charged, t.expected))
		}
	}
	waits := []float64{}
	for _, c := range r.Campaigns {
		if c.Kind == "late" {
			waits = append(waits, c.FirstSendWait)
		}
	}
	if len(waits) > 0 {
		slices.Sort(waits)
		r.LateWaits = map[string]float64{"min": waits[0], "p50": waits[len(waits)/2], "max": waits[len(waits)-1]}
	}
	return nil
}

func tenantOf(ts []*scenarioTenant, c *scenarioCampaign) *scenarioTenant {
	for _, t := range ts {
		if t.ID == c.Tenant {
			return t
		}
	}
	return ts[0]
}

// rcsAccounts are the run's connections to the fake carrier and its route.
type rcsAccounts struct {
	connections []uuid.UUID
	route       string
}

// openRCSAccounts creates one trustsignal connection per key, all claiming
// no agent (so every agent is served by all of them, weighted by TPS), each
// with max_tps LOADTEST_RCS_TPS, and the IN RCS route.
func openRCSAccounts(ctx context.Context, operator client, admin *pgxpool.Pool, box *secrets.Box,
	baseURL string, keys []string, environment string) (rcsAccounts, error) {

	var out rcsAccounts
	if err := closeRCS(ctx, operator, admin, rcsAccount{}); err != nil {
		return out, err
	}
	var other string
	if err := admin.QueryRow(ctx, `SELECT label FROM rcs_connections
		WHERE vendor = 'trustsignal' AND environment = $1 AND status = 'active'`, environment).Scan(&other); err == nil {
		return out, fmt.Errorf("trustsignal account %q is active in %s; refusing to replace it", other, environment)
	}
	tps, _ := strconv.Atoi(os.Getenv("LOADTEST_RCS_TPS"))
	for i, key := range keys {
		plain, _ := json.Marshal(map[string]string{"apiKey": key})
		sealed, err := box.Encrypt(string(plain))
		if err != nil {
			return out, err
		}
		created, err := store.CreateRCSConnection(ctx, admin, store.RCSConnection{
			Label: rcsConnectionLabel, Vendor: "trustsignal", Environment: environment,
			Settings: map[string]string{"baseUrl": baseURL}, SecretsSealed: &sealed})
		if err != nil {
			return out, fmt.Errorf("account %d: %w", i, err)
		}
		out.connections = append(out.connections, created.ID)
		if tps > 0 {
			if _, err := admin.Exec(ctx, `UPDATE rcs_connections SET max_tps = $1 WHERE id = $2`, tps, created.ID); err != nil {
				return out, err
			}
		}
		if _, err := store.SetRCSConnectionStatus(ctx, admin, created.ID, "active"); err != nil {
			return out, err
		}
	}
	var route struct {
		ID string `json:"id"`
	}
	if err := operator.call("POST", "/v1/operator/routes", map[string]any{
		"country": "IN", "channel": "RCS", "carrier": rcsCarrier, "label": rcsRouteLabel,
		"complianceStanding": "registered", "costPerSegmentMinor": 20, "currency": "INR",
	}, &route); err != nil {
		return out, err
	}
	out.route = route.ID
	return out, operator.call("POST", "/v1/operator/routes/"+route.ID+"/enable", nil, nil)
}

// extraListAndTemplate gives a tenant its k-th campaign: a list of its own
// and an approved template with its own carrier template id, so the carrier
// can tell the campaigns apart.
func extraListAndTemplate(ctx context.Context, t *tenant, admin *pgxpool.Pool, k int) (list, tpl string, err error) {
	var created struct {
		ID string `json:"id"`
	}
	if err := t.api.call("POST", "/v1/contact-lists", map[string]any{"name": fmt.Sprintf("Load test %d", k)}, &created); err != nil {
		return "", "", err
	}
	content, _ := json.Marshal(map[string]any{"kind": "text",
		"text": "Hi {{firstName}}, your order has shipped and arrives tomorrow.", "suggestions": []any{}})
	suffix := strings.ReplaceAll(uuid.NewString()[:13], "-", "")
	err = admin.QueryRow(ctx, `
		INSERT INTO templates (tenant_id, sender_id, name, channel, country, variables, status, category,
		    rcs_content, carrier_vendor, carrier_template_id, carrier_status, carrier_submitted_at)
		VALUES ($1, $2, $3, 'RCS', 'IN', $4, 'approved', 'UTILITY',
		    $5, 'trustsignal', $6, 'approved', now()) RETURNING id`,
		t.ID, t.Sender, fmt.Sprintf("Load test RCS order update %d", k), []string{"firstName"}, content,
		"lt-tpl-"+suffix).Scan(&tpl)
	return created.ID, tpl, err
}

// roundTemplate is a big tenant's template for one round, with its own
// carrier template id, so the carrier counts each round's campaign apart.
func roundTemplate(ctx context.Context, t *tenant, admin *pgxpool.Pool, round int) (string, error) {
	content, _ := json.Marshal(map[string]any{"kind": "text",
		"text": "Hi {{firstName}}, your order has shipped and arrives tomorrow.", "suggestions": []any{}})
	suffix := strings.ReplaceAll(uuid.NewString()[:13], "-", "")
	var tpl string
	err := admin.QueryRow(ctx, `
		INSERT INTO templates (tenant_id, sender_id, name, channel, country, variables, status, category,
		    rcs_content, carrier_vendor, carrier_template_id, carrier_status, carrier_submitted_at)
		VALUES ($1, $2, $3, 'RCS', 'IN', $4, 'approved', 'UTILITY',
		    $5, 'trustsignal', $6, 'approved', now()) RETURNING id`,
		t.ID, t.Sender, fmt.Sprintf("Load test RCS round %d", round), []string{"firstName"}, content,
		"lt-tpl-"+suffix).Scan(&tpl)
	return tpl, err
}

// seedList copies n opted-in numbers, starting at offset, into a list.
func seedList(ctx context.Context, admin *pgxpool.Pool, tenantID, listID string, offset, n int) error {
	tid, lid := uuid.MustParse(tenantID), uuid.MustParse(listID)
	ids := make([]uuid.UUID, n)
	fields := []byte(`{"firstName":"Asha"}`)
	consent := []byte(`{"SMS":"opted_in","RCS":"opted_in"}`)
	now := time.Now().UTC().Format(time.RFC3339)
	consentedAt := []byte(fmt.Sprintf(`{"SMS":%q,"RCS":%q}`, now, now))
	i := 0
	if _, err := admin.CopyFrom(ctx, pgx.Identifier{"contacts"},
		[]string{"id", "tenant_id", "msisdn", "country", "fields", "consent", "consented_at"},
		pgx.CopyFromFunc(func() ([]any, error) {
			if i == n {
				return nil, nil
			}
			ids[i] = uuid.New()
			row := []any{ids[i], tid, fmt.Sprintf("+9198%08d", offset+i), "IN", fields, consent, consentedAt}
			i++
			return row, nil
		})); err != nil {
		return fmt.Errorf("copy contacts: %w", err)
	}
	j := 0
	_, err := admin.CopyFrom(ctx, pgx.Identifier{"contact_list_members"},
		[]string{"list_id", "contact_id", "tenant_id"},
		pgx.CopyFromFunc(func() ([]any, error) {
			if j == n {
				return nil, nil
			}
			j++
			return []any{lid, ids[j-1], tid}, nil
		}))
	return err
}

func printScenario(r *scenarioReport) {
	fmt.Printf("\nSCENARIO wall %.0fs  seed %.0fs  totals %v\n", r.WallSeconds, r.SeedSeconds, r.Totals)
	fmt.Printf("saturated %v\npacing %v\n", r.Saturated, r.Pacing)
	for k, v := range r.PerAccount {
		fmt.Printf("%s %v\n", k, v)
	}
	fmt.Printf("late first-send waits %v\n", r.LateWaits)
	for _, c := range r.Campaigns {
		fmt.Printf("%s %s n=%d launch@%.0fs (%.1fs) firstSendWait %.2fs lastSend@%.0fs finish@%.0fs sends %d rate %.1f/s counts %+v\n",
			c.Kind, c.ID, c.Recipients, c.LaunchOffset, c.LaunchSeconds, c.FirstSendWait, c.LastSendOffset, c.FinishOffset,
			c.CarrierSends, c.SendRate, c.Counts)
	}
	fmt.Printf("webhooks %v\ncarrier %v\nwallet %v\napi errors %v\n", r.Webhooks, r.Operator, r.Wallet, r.APIErrors)
	if len(r.Errors) > 0 {
		fmt.Printf("errors: %v\n", r.Errors)
	} else {
		fmt.Println("errors: none")
	}
}
