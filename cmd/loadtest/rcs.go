package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// trustsignal is a fake rcsapi.trustsignal.io: it answers the one call a send
// makes, POST /api/v1/rcs/with_fallback, the way the live API does, and posts
// each message's delivery (and read) webhook to the API's public carrier
// webhook route afterwards, one HTTP request per event as the real carrier
// does. Nothing is batched on either side, so what it measures is Relay's cost
// per message and per event.
type trustsignal struct {
	apiKey string
	// apiKeys, when set, are every account's key (scenario mode, several
	// connections to the same fake carrier); sends are then counted per key.
	apiKeys        map[string]bool
	respDelay      time.Duration
	dlrDelay       time.Duration
	readDelay      time.Duration
	failPct        float64 // sends refused in the reply (success:false)
	undeliveredPct float64 // accepted sends whose webhook says failed
	readPct        float64 // delivered sends that are also read

	requests    atomic.Int64
	accepted    atomic.Int64
	refused     atomic.Int64
	undelivered atomic.Int64
	badRequests atomic.Int64 // wrong key, path or body: a broken adapter, never load
	inFlight    atomic.Int64
	peak        atomic.Int64
	first, last atomic.Int64 // unix nanos of the first and last accepted send
	nextID      atomic.Uint64

	hook *webhookPoster

	// perSecond counts send requests by the wall-clock second they arrived,
	// so a paced run can show the busiest single second, not only the average.
	secMu     sync.Mutex
	perSecond map[int64]int64
	handled   []time.Duration // time inside the fake carrier per send, its delay included
	// keySecond counts send requests per account key per second, and
	// templates the first and last send and count per carrier template id
	// (one per campaign in scenario mode).
	keySecond map[string]map[int64]int64
	templates map[string]*templateSeen

	// ledger is every (carrier template, number) the carrier was sent once,
	// accepted or refused: a second send of one is Relay sending a message
	// twice, the failure a load test exists to catch.
	ledger sendLedger
}

// templateSeen is what the carrier saw of one carrier template id.
type templateSeen struct {
	First, Last int64 // unix nanos
	Count       int64
}

func startTrustsignal(addr string, ts *trustsignal) (*http.Server, error) {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	// Ids unique across runs, as the carrier's are: a webhook must never match
	// a reference an earlier run left behind.
	ts.nextID.Store(uint64(time.Now().UnixMicro()))
	server := &http.Server{Handler: ts, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("fake trustsignal: %v", err)
		}
	}()
	return server, nil
}

type trustsignalSend struct {
	To         string `json:"to"`
	TemplateID string `json:"template_id"`
}

func (ts *trustsignal) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/api/v1/rcs/with_fallback" {
		ts.badRequests.Add(1)
		http.NotFound(w, r)
		return
	}
	ts.requests.Add(1)
	entered := time.Now()
	defer func() {
		took := time.Since(entered)
		ts.secMu.Lock()
		if latencySample.Add(1)%int64(max(*sampleEvery, 1)) == 0 {
			ts.handled = append(ts.handled, took)
		}
		ts.secMu.Unlock()
	}()
	arrived := entered.Unix()
	ts.secMu.Lock()
	if ts.perSecond == nil {
		ts.perSecond = map[int64]int64{}
	}
	ts.perSecond[arrived]++
	ts.secMu.Unlock()
	now := ts.inFlight.Add(1)
	defer ts.inFlight.Add(-1)
	for peak := ts.peak.Load(); now > peak && !ts.peak.CompareAndSwap(peak, now); peak = ts.peak.Load() {
	}

	var send trustsignalSend
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if json.Unmarshal(raw, &send) != nil || send.To == "" || send.TemplateID == "" {
		ts.badRequests.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"success":false,"message":"Invalid request body"}`)
		return
	}
	key := r.URL.Query().Get("api_key")
	if (ts.apiKeys == nil && key != ts.apiKey) || (ts.apiKeys != nil && !ts.apiKeys[key]) {
		ts.badRequests.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"success":false,"message":"Invalid API_KEY"}`)
		return
	}
	if ts.respDelay > 0 {
		time.Sleep(ts.respDelay)
	}
	w.Header().Set("Content-Type", "application/json")
	if rand.Float64()*100 < ts.failPct {
		ts.refused.Add(1)
		_, _ = io.WriteString(w, `{"success":false,"message":"Invalid request",`+
			`"errors":[{"code":"E400","codeMsg":"INVALID_REQUEST","message":"refused by the load test"}]}`)
		return
	}
	stamp := time.Now().UnixNano()
	if ts.apiKeys != nil {
		ts.secMu.Lock()
		if ts.keySecond == nil {
			ts.keySecond, ts.templates = map[string]map[int64]int64{}, map[string]*templateSeen{}
		}
		perKey := ts.keySecond[key]
		if perKey == nil {
			perKey = map[int64]int64{}
			ts.keySecond[key] = perKey
		}
		perKey[arrived]++
		seen := ts.templates[send.TemplateID]
		if seen == nil {
			seen = &templateSeen{First: stamp}
			ts.templates[send.TemplateID] = seen
		}
		seen.Last = stamp
		seen.Count++
		ts.secMu.Unlock()
	}
	ts.ledger.mark(send.TemplateID, send.To)
	ts.first.CompareAndSwap(0, stamp)
	ts.last.Store(stamp)
	ts.accepted.Add(1)
	transaction := fmt.Sprintf("lt-%d", ts.nextID.Add(1))
	// The live API answers `result` (singular); see trustsignalReply.
	fmt.Fprintf(w, `{"success":true,"message":"Message sent","result":{"to":%q,"transaction_id":%q}}`,
		send.To, transaction)

	status := "delivered"
	if rand.Float64()*100 < ts.undeliveredPct {
		status = "failed"
		ts.undelivered.Add(1)
	}
	ts.hook.schedule(ts.dlrDelay, webhookEvent{transaction: transaction, to: send.To, status: status},
		func(event webhookEvent) {
			if event.status == "delivered" && rand.Float64()*100 < ts.readPct {
				event.status = "read"
				ts.hook.schedule(ts.readDelay, event, nil)
			}
		})
}

// pacing is the per-second shape of the send requests the carrier saw: the
// busiest single second, the busiest 30 s average, the median second, and how
// many seconds went over capTPS (when one is set). The first and last second
// of the run are partial and left out of the median.
func (ts *trustsignal) pacing(capTPS int) map[string]any {
	ts.secMu.Lock()
	defer ts.secMu.Unlock()
	if len(ts.perSecond) == 0 {
		return nil
	}
	lo, hi := int64(math.MaxInt64), int64(0)
	for sec := range ts.perSecond {
		lo, hi = min(lo, sec), max(hi, sec)
	}
	counts := make([]int64, hi-lo+1)
	for sec, n := range ts.perSecond {
		counts[sec-lo] = n
	}
	var max1s, over, maxOver int64
	for _, n := range counts {
		max1s = max(max1s, n)
		if capTPS > 0 && n > int64(capTPS) {
			over++
			maxOver = max(maxOver, n-int64(capTPS))
		}
	}
	var max30 float64
	for i := 0; i+30 <= len(counts); i++ {
		var sum int64
		for _, n := range counts[i : i+30] {
			sum += n
		}
		max30 = math.Max(max30, float64(sum)/30)
	}
	inner := counts
	if len(inner) > 2 {
		inner = slices.Clone(counts[1 : len(counts)-1])
	}
	slices.Sort(inner)
	out := map[string]any{"seconds": len(counts), "max1s": max1s, "max30sAvg": math.Round(max30*10) / 10,
		"p50Second": inner[len(inner)/2], "p99Second": inner[min(len(inner)-1, len(inner)*99/100)]}
	if capTPS > 0 {
		out["capTPS"], out["secondsOverCap"], out["maxOverCap"] = capTPS, over, maxOver
	}
	if len(ts.handled) > 0 {
		sorted := slices.Clone(ts.handled)
		slices.Sort(sorted)
		at := func(q float64) string {
			return sorted[min(int(q*float64(len(sorted))), len(sorted)-1)].Round(100 * time.Microsecond).String()
		}
		out["carrierHandlerP50"], out["carrierHandlerP99"], out["carrierHandlerMax"] =
			at(0.50), at(0.99), sorted[len(sorted)-1].Round(time.Millisecond).String()
	}
	return out
}

func (ts *trustsignal) accepts() int64 { return ts.accepted.Load() }
func (ts *trustsignal) failures() int64 {
	return ts.undelivered.Load()
}
func (ts *trustsignal) window() (int64, int64) { return ts.first.Load(), ts.last.Load() }
func (ts *trustsignal) drained() bool          { return ts.hook.pending.Load() == 0 }
func (ts *trustsignal) line() string {
	return fmt.Sprintf("requests=%d accepted=%d refused=%d inflight=%d peak=%d webhooks=%d/%d err=%d",
		ts.requests.Load(), ts.accepted.Load(), ts.refused.Load(), ts.inFlight.Load(), ts.peak.Load(),
		ts.hook.posted.Load(), ts.hook.posted.Load()+ts.hook.pending.Load(), ts.hook.failed.Load())
}
func (ts *trustsignal) counters() map[string]int64 {
	return map[string]int64{"requests": ts.requests.Load(), "accepted": ts.accepted.Load(),
		"refused": ts.refused.Load(), "undelivered": ts.undelivered.Load(), "badRequests": ts.badRequests.Load(),
		"peakConcurrency": ts.peak.Load(), "webhooksPosted": ts.hook.posted.Load(),
		"webhookReads": ts.hook.reads.Load(), "webhookFailed": ts.hook.failed.Load(),
		"webhookRetries": ts.hook.retries.Load(), "webhookPeakConcurrency": ts.hook.peak.Load(),
		"sentTwice": ts.ledger.duplicates.Load()}
}

// webhookEvent is one delivery event the carrier owes the API. status is
// delivered, read or failed; each carrier's format names it its own way. The
// rest is what Airtel's events repeat from the send.
type webhookEvent struct {
	transaction, to, status string

	agent, template, customer, subAccount string
	variables                             []string
}

// webhookPoster posts events to the API's carrier webhook route from a fixed
// pool of workers, each event its own request, optionally paced to a rate. A
// refused or failed post is retried like a carrier retries (any non-200).
type webhookPoster struct {
	url    string
	client *http.Client
	queue  chan queuedEvent
	pace   *pacer
	// format is the carrier's body for an event; nil is Trustsignal's.
	format func(webhookEvent) string

	pending atomic.Int64 // scheduled and not yet answered with a 200 or given up
	posted  atomic.Int64
	reads   atomic.Int64
	failed  atomic.Int64 // given up after every retry
	retries atomic.Int64
	active  atomic.Int64
	peak    atomic.Int64
	first   atomic.Int64
	last    atomic.Int64

	mu        sync.Mutex
	latencies []time.Duration
	errors    map[string]int
}

type queuedEvent struct {
	event webhookEvent
	then  func(webhookEvent)
}

const webhookAttempts = 5

func newWebhookPoster(url string, workers, rate int) *webhookPoster {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns, transport.MaxIdleConnsPerHost = workers, workers
	p := &webhookPoster{url: url, client: &http.Client{Timeout: 60 * time.Second, Transport: transport},
		queue: make(chan queuedEvent, 1<<16), errors: map[string]int{}}
	if rate > 0 {
		p.pace = &pacer{every: time.Second / time.Duration(rate)}
	}
	for range workers {
		go p.work()
	}
	return p
}

// schedule posts event after delay; then runs once it was posted.
func (p *webhookPoster) schedule(delay time.Duration, event webhookEvent, then func(webhookEvent)) {
	p.pending.Add(1)
	time.AfterFunc(delay, func() { p.queue <- queuedEvent{event: event, then: then} })
}

func (p *webhookPoster) work() {
	for queued := range p.queue {
		if p.pace != nil {
			p.pace.wait()
		}
		event := queued.event
		var body string
		if p.format != nil {
			body = p.format(event)
		} else {
			body = fmt.Sprintf(`{"webhook_type":"rcs_message","transaction_id":%q,"status":%q,"to":%q,"dlrt":%q}`,
				event.transaction, event.status, event.to, time.Now().UTC().Format(time.RFC3339Nano))
		}
		ok := false
		for attempt := range webhookAttempts {
			if attempt > 0 {
				p.retries.Add(1)
				time.Sleep(time.Duration(attempt) * time.Second)
			}
			if ok = p.post(body); ok {
				break
			}
		}
		if ok {
			p.posted.Add(1)
			if event.status == "read" {
				p.reads.Add(1)
			}
			if queued.then != nil {
				queued.then(event) // may schedule the read before this event stops counting
			}
		} else {
			p.failed.Add(1)
		}
		p.pending.Add(-1)
	}
}

func (p *webhookPoster) post(body string) bool {
	now := p.active.Add(1)
	defer p.active.Add(-1)
	for peak := p.peak.Load(); now > peak && !p.peak.CompareAndSwap(peak, now); peak = p.peak.Load() {
	}
	start := time.Now()
	p.first.CompareAndSwap(0, start.UnixNano())
	res, err := p.client.Post(p.url, "application/json", strings.NewReader(body))
	took := time.Since(start)
	p.last.Store(time.Now().UnixNano())
	reason := ""
	if err != nil {
		reason = err.Error()
		if len(reason) > 80 {
			reason = reason[:80]
		}
	} else {
		raw, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			reason = fmt.Sprintf("%d %s", res.StatusCode, strings.TrimSpace(string(raw[:min(len(raw), 80)])))
		}
	}
	p.mu.Lock()
	if latencySample.Add(1)%int64(max(*sampleEvery, 1)) == 0 {
		p.latencies = append(p.latencies, took)
	}
	if reason != "" {
		p.errors[reason]++
	}
	p.mu.Unlock()
	return reason == ""
}

// summary is the ingest side's numbers: rate over the posting window,
// latency percentiles and errors.
func (p *webhookPoster) summary() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]any{"posted": p.posted.Load(), "reads": p.reads.Load(), "failed": p.failed.Load(),
		"retries": p.retries.Load(), "peakConcurrency": p.peak.Load(), "errors": p.errors}
	if first, last := p.first.Load(), p.last.Load(); last > first {
		out["perSecond"] = float64(len(p.latencies)) / time.Duration(last-first).Seconds()
	}
	if len(p.latencies) > 0 {
		sorted := slices.Clone(p.latencies)
		slices.Sort(sorted)
		at := func(q float64) string {
			return sorted[min(int(q*float64(len(sorted))), len(sorted)-1)].Round(100 * time.Microsecond).String()
		}
		out["latencyP50"], out["latencyP90"], out["latencyP95"], out["latencyP99"], out["latencyMax"] =
			at(0.50), at(0.90), at(0.95), at(0.99), sorted[len(sorted)-1].Round(time.Millisecond).String()
	}
	return out
}

// pacer spaces calls evenly at a fixed rate across every worker.
type pacer struct {
	mu    sync.Mutex
	next  time.Time
	every time.Duration
}

func (p *pacer) wait() {
	p.mu.Lock()
	now := time.Now()
	if p.next.Before(now) {
		p.next = now
	}
	at := p.next
	p.next = p.next.Add(p.every)
	p.mu.Unlock()
	time.Sleep(time.Until(at))
}

// profiler captures the API's CPU profile and a goroutine dump at fixed
// offsets into the run, from the pprof listener the local stack publishes.
func profiler(ctx context.Context, base, dir string, offsets []time.Duration, cpu time.Duration) {
	start := time.Now()
	for i, offset := range offsets {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(start.Add(offset))):
		}
		stamp := fmt.Sprintf("%s/at%ds", dir, int(offset.Seconds()))
		go fetch(base+"/debug/pprof/goroutine?debug=1", stamp+"-goroutines.txt")
		go fetch(base+"/debug/pprof/goroutine?debug=2", stamp+"-goroutines-full.txt")
		go fetch(fmt.Sprintf("%s/debug/pprof/profile?seconds=%d", base, int(cpu.Seconds())), stamp+"-cpu.pprof")
		log.Printf("profile %d: capturing %s of CPU into %s-*", i+1, cpu, stamp)
	}
}

func fetch(url, path string) {
	res, err := (&http.Client{Timeout: 5 * time.Minute}).Get(url)
	if err != nil {
		log.Printf("pprof %s: %v", url, err)
		return
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if err := writeFile(path, raw); err != nil {
		log.Printf("pprof write %s: %v", path, err)
	}
}

func writeFile(path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}
