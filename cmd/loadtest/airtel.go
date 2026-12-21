package main

// A fake Airtel IQ RCS gateway, so a load test exercises the code Relay will
// actually run on 1 Jan: connector.AirtelRCS's send and its 429 handling, the
// router's per-account pacing and retry queue, and ParseAirtelWebhook behind
// /v1/carrier-webhooks/rcs/airtel/{token}.
//
// Wire formats are transcribed from Airtel IQ's RCS API document v2.1 (send
// p.~30, webhooks pp.56-62, error codes pp.66-67) and checked against
// scripts/rcs-stubs/airtel.py and the connector's own tests. Where the
// document is silent the fake behaves like the thing it evidently is: the
// gateway is Kong (its 404 is Kong's "no Route matched with those values",
// and its 499 is "visible in Kong logs only"), so the TPS cap is by default
// Kong's rate-limiting plugin, a fixed window per clock second per consumer.

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	rcsVendorFlag   = flag.String("rcs-vendor", "trustsignal", "rcs: the fake carrier and Relay's code path: trustsignal or airtel")
	airtelTPS       = flag.Int("airtel-tps", 0, "airtel: requests a second the fake accepts PER customer id; above it HTTP 429 (0: unlimited)")
	airtelLimiter   = flag.String("airtel-limiter", "window", "airtel: window (Kong's fixed per-second window) or bucket (token bucket of --airtel-burst)")
	airtelBurst     = flag.Int("airtel-burst", 0, "airtel: bucket capacity in requests, at most one second's worth (default: --airtel-tps)")
	airtelRetry     = flag.String("airtel-retry-after", "", "airtel: Retry-After on a 429: empty for none (the document shows none), kong (seconds to the next window, min 1), or a number of seconds")
	airtelPinAgents = flag.Bool("airtel-pin-agents", false, "airtel: link each agent to ONE customer id (round robin) and claim it on that rcs_connection, instead of linking every agent to every customer id")
)

// Airtel's gateway root as production holds it in rcs_connections.settings:
// the fake serves the same path under its own host, so the base URL the setup
// stores differs from production in the host alone.
const (
	airtelGatewayPrefix = "/gateway/airtel-xchange"
	airtelSendPath      = airtelGatewayPrefix + "/conversation-message-acceptor/v1/rcs/message/send"
	airtelCapPath       = airtelGatewayPrefix + "/rcs-content-manager/v1/rcs/capabilities"
	airtelReachPath     = airtelGatewayPrefix + "/rcs-content-manager/v1/rcs/users/reachability"
)

// The sentences Airtel answers with. Relay classifies by text
// (airtelErrorCode), so these are copied, not paraphrased.
const (
	airtelRateLimited   = `{"message":"API rate limit exceeded"}`
	airtelUnauthorized  = `{"message":"Unauthorized"}`
	airtelNoRoute       = `{"message":"no Route matched with those values"}`
	airtelBadRequest    = `{"message":"Bad request"}`
	airtelNotAllowed    = `{"message":"Method Not Allowed"}`
	msgMandatory        = "Validation Error - Mandatory Request Parameter(s) cannot be null!"
	msgNoTemplateID     = "Either message content or templateId is required for sending message!!"
	msgNotEnabled       = "RCS is not enabled for this customer!!"
	msgNotLinked        = "This agentId is not linked with this subAccountId!!"
	msgTemplateNotFound = "Template not found for provided templateId"
	msgNoVariables      = "Variable data not provided!!"
	msgFewVariables     = "Values for all the variables not provided!!"
	msgLongVariable     = "Variable length cannot be greater than 30 characters!!"
	msgInvalidPhone     = "Validation Error - Invalid Phone Number!"
	// googleBlocked is the Google NOT_FOUND Airtel passes through for a
	// handset the agent cannot reach (document p.~41, the capability sample);
	// sent on an INTERNAL_ERROR webhook for --dlr-fail-pct of sends.
	googleBlocked = "404 Not Found\nPOST https://asia-rcsbusinessmessaging.googleapis.com/v1/phones/%s/agentMessages\n" +
		`{"code" : 404, "message" : "This operation is blocked because the RBM agent has not launched on the user's carrier ` +
		`nor have they been invited to become a tester.", "status" : "NOT_FOUND"}`
)

// airtelCustomer is one Airtel IQ customer id: its sub-account, the Basic
// token Airtel issued for it, and its own TPS allowance.
type airtelCustomer struct {
	subAccount string
	limit      *tpsLimiter // nil: unlimited
	throttled  atomic.Int64
}

// airtelTemplate is what Airtel stored for a template id: the agent it was
// registered under and how many text variables its body declares.
type airtelTemplate struct {
	agent     string
	variables int
}

// airtel is the fake gateway. It embeds the Trustsignal fake for the
// bookkeeping both share (request and per-second counters, per-account and
// per-template tallies, the duplicate ledger and the webhook poster), so the
// burst and scenario reports read the same fields whichever carrier ran; its
// own ServeHTTP replaces Trustsignal's wire format entirely.
type airtel struct {
	trustsignal

	retryAfter string

	mu         sync.RWMutex
	customers  map[string]*airtelCustomer // by customerId
	tokens     map[string]string          // Authorization header value -> customerId
	agents     map[string]map[string]bool // agentId -> customer ids it is linked to
	registered map[string]airtelTemplate  // by templateId
	invalid    map[string]int64           // refusals of a malformed request, by sentence
	arrivals   map[string]int64           // msisdn -> first acceptance, unix nanos (API mode)

	throttled    atomic.Int64 // HTTP 429s answered
	retried      atomic.Int64 // requests for a message that had been answered 429
	capabilities atomic.Int64 // capability and reachability calls (none expected for a text template)
	waiting      numberSet    // messages answered 429 and not yet asked again, under waitMu
	waitMu       sync.Mutex
	nextEvent    atomic.Uint64
}

// newAirtel is the fake for a run's options; its webhooks go out through hook
// in Airtel's format.
func newAirtel(o options, hook *webhookPoster) *airtel {
	a := &airtel{retryAfter: *airtelRetry, customers: map[string]*airtelCustomer{},
		tokens: map[string]string{}, agents: map[string]map[string]bool{},
		registered: map[string]airtelTemplate{}, invalid: map[string]int64{}}
	a.respDelay, a.dlrDelay, a.readDelay = o.rcsRespDelay, o.dlrDelay, o.readDelay
	a.failPct, a.undeliveredPct, a.readPct = o.rcsFailPct, o.dlrFailPct, o.readPct
	a.hook = hook
	hook.format = a.webhookFormat()
	// Ids unique across runs, as Airtel's are: a webhook must never match a
	// reference an earlier run left behind.
	a.nextID.Store(uint64(time.Now().UnixNano()))
	a.nextEvent.Store(uint64(time.Now().UnixNano()))
	return a
}

// addCustomer registers a customer id with its sub-account and the token
// Airtel issued for it, paced at tps (0: unlimited).
func (a *airtel) addCustomer(customerID, subAccount, token string, tps int, mode string, burst int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.customers[customerID] = &airtelCustomer{subAccount: subAccount, limit: newTPSLimiter(tps, mode, burst)}
	a.tokens["Basic "+token] = customerID
}

// linkAgent links an agent to customer ids, as Airtel's onboarding team
// does by hand; with none named, to every customer id the fake knows.
func (a *airtel) linkAgent(agent string, customerIDs ...string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	linked := a.agents[agent]
	if linked == nil {
		linked = map[string]bool{}
		a.agents[agent] = linked
	}
	if len(customerIDs) == 0 {
		for id := range a.customers {
			linked[id] = true
		}
	}
	for _, id := range customerIDs {
		linked[id] = true
	}
}

func (a *airtel) addTemplate(id, agent string, variables int) {
	a.mu.Lock()
	a.registered[id] = airtelTemplate{agent: agent, variables: variables}
	a.mu.Unlock()
}

// airtelSend is the send body connector.AirtelRCS.submitOne builds.
type airtelSend struct {
	CustomerID           string `json:"customerId"`
	SubAccountID         string `json:"subAccountId"`
	AgentID              string `json:"agentId"`
	Msisdn               string `json:"msisdn"`
	TemplateID           string `json:"templateId"`
	TTL                  int    `json:"ttl"`
	TemplateVariableData *struct {
		TextVariables []string `json:"textVariables"`
	} `json:"templateVariableData"`
}

func (a *airtel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case airtelSendPath:
		if r.Method != http.MethodPost {
			a.badRequests.Add(1)
			a.answer(w, http.StatusMethodNotAllowed, airtelNotAllowed)
			return
		}
		a.send(w, r)
	case airtelCapPath, airtelReachPath:
		a.capability(w, r)
	default:
		a.badRequests.Add(1)
		a.answer(w, http.StatusNotFound, airtelNoRoute)
	}
}

func (a *airtel) answer(w http.ResponseWriter, status int, body string) {
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// refuse answers in Airtel's error envelope. Its HTTP status is 400 for every
// validation sentence; Relay reads success, not the status (rcs_airtel.go call).
func (a *airtel) refuse(w http.ResponseWriter, message string) {
	raw, _ := json.Marshal(map[string]any{"success": false, "code": 400, "message": message})
	a.answer(w, http.StatusBadRequest, string(raw))
}

// customerFor is the customer id the request's Basic token belongs to.
func (a *airtel) customerFor(r *http.Request) (string, *airtelCustomer) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	id, ok := a.tokens[r.Header.Get("Authorization")]
	if !ok {
		return "", nil
	}
	return id, a.customers[id]
}

func (a *airtel) send(w http.ResponseWriter, r *http.Request) {
	a.requests.Add(1)
	entered := time.Now()
	defer func() {
		took := time.Since(entered)
		a.secMu.Lock()
		if latencySample.Add(1)%int64(max(*sampleEvery, 1)) == 0 {
			a.handled = append(a.handled, took)
		}
		a.secMu.Unlock()
	}()
	arrived := entered.Unix()
	a.secMu.Lock()
	if a.perSecond == nil {
		a.perSecond = map[int64]int64{}
	}
	a.perSecond[arrived]++
	a.secMu.Unlock()
	now := a.inFlight.Add(1)
	defer a.inFlight.Add(-1)
	for peak := a.peak.Load(); now > peak && !a.peak.CompareAndSwap(peak, now); peak = a.peak.Load() {
	}

	// Kong authenticates the consumer before anything else runs.
	customerID, customer := a.customerFor(r)
	if customer == nil {
		a.badRequests.Add(1)
		a.answer(w, http.StatusUnauthorized, airtelUnauthorized)
		return
	}
	var body airtelSend
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if json.Unmarshal(raw, &body) != nil {
		a.badRequests.Add(1)
		a.answer(w, http.StatusBadRequest, airtelBadRequest)
		return
	}

	// A request for a message this gateway last answered 429 is Relay's
	// retry of it: counted, and the message no longer waits.
	a.waitMu.Lock()
	if a.waiting.swap(body.TemplateID, body.Msisdn, false) {
		a.retried.Add(1)
	}
	a.waitMu.Unlock()

	// Then the consumer's rate limit, before the upstream sees the body: a
	// throttled request is never validated, so it never fails for content.
	if ok, reset := customer.limit.allow(entered); !ok {
		a.throttled.Add(1)
		customer.throttled.Add(1)
		a.waitMu.Lock()
		a.waiting.swap(body.TemplateID, body.Msisdn, true)
		a.waitMu.Unlock()
		if after := retryAfterHeader(a.retryAfter, reset); after != "" {
			w.Header().Set("Retry-After", after)
		}
		a.answer(w, http.StatusTooManyRequests, airtelRateLimited)
		return
	}

	if problem := a.validate(customerID, customer, body); problem != "" {
		a.badRequests.Add(1)
		a.mu.Lock()
		a.invalid[problem]++
		a.mu.Unlock()
		a.refuse(w, problem)
		return
	}
	if a.respDelay > 0 {
		time.Sleep(a.respDelay)
	}

	// Sent once, whatever the answer: a second request for the same message
	// after an acceptance or a definitive refusal is Relay sending it twice.
	a.ledger.mark(body.TemplateID, body.Msisdn)

	if rand.Float64()*100 < a.failPct {
		a.refused.Add(1)
		a.refuse(w, msgInvalidPhone)
		return
	}
	stamp := time.Now().UnixNano()
	a.secMu.Lock()
	if a.keySecond == nil {
		a.keySecond, a.trustsignal.templates = map[string]map[int64]int64{}, map[string]*templateSeen{}
	}
	perKey := a.keySecond[customerID]
	if perKey == nil {
		perKey = map[int64]int64{}
		a.keySecond[customerID] = perKey
	}
	perKey[arrived]++
	seen := a.trustsignal.templates[body.TemplateID]
	if seen == nil {
		seen = &templateSeen{First: stamp}
		a.trustsignal.templates[body.TemplateID] = seen
	}
	seen.Last = stamp
	seen.Count++
	if a.arrivals != nil {
		if _, ok := a.arrivals[body.Msisdn]; !ok {
			a.arrivals[body.Msisdn] = entered.UnixNano()
		}
	}
	a.secMu.Unlock()
	a.first.CompareAndSwap(0, stamp)
	a.last.Store(stamp)
	a.accepted.Add(1)

	id := airtelID(time.Now(), a.nextID.Add(1))
	fmt.Fprintf(w, `{"messageRequestId":%q,"status":"INITIATED","code":200,"success":true}`, id)

	event := webhookEvent{transaction: id, to: body.Msisdn, status: "delivered", agent: body.AgentID,
		template: body.TemplateID, customer: customerID, subAccount: body.SubAccountID}
	if body.TemplateVariableData != nil {
		event.variables = body.TemplateVariableData.TextVariables
	}
	if rand.Float64()*100 < a.undeliveredPct {
		event.status = "failed"
		a.undelivered.Add(1)
	}
	a.hook.schedule(a.dlrDelay, event, func(event webhookEvent) {
		if event.status == "delivered" && rand.Float64()*100 < a.readPct {
			event.status = "read"
			a.hook.schedule(a.readDelay, event, nil)
		}
	})
}

// validate is Airtel's upstream check of a send, in the order its document
// lists the IQ validation errors. "" when the request is good.
func (a *airtel) validate(customerID string, customer *airtelCustomer, body airtelSend) string {
	if body.CustomerID == "" || body.SubAccountID == "" || body.AgentID == "" || body.Msisdn == "" {
		return msgMandatory
	}
	if body.TemplateID == "" {
		return msgNoTemplateID
	}
	if body.CustomerID != customerID {
		// A token of one customer id quoting another's: the account named is
		// not this consumer's to send on.
		return msgNotEnabled
	}
	a.mu.RLock()
	linked := a.agents[body.AgentID][customerID]
	template, known := a.registered[body.TemplateID]
	a.mu.RUnlock()
	if body.SubAccountID != customer.subAccount || !linked {
		return msgNotLinked
	}
	if !known || template.agent != body.AgentID {
		return msgTemplateNotFound
	}
	if template.variables > 0 {
		if body.TemplateVariableData == nil || body.TemplateVariableData.TextVariables == nil {
			return msgNoVariables
		}
		if len(body.TemplateVariableData.TextVariables) < template.variables {
			return msgFewVariables
		}
		for _, value := range body.TemplateVariableData.TextVariables {
			if len([]rune(value)) > 30 {
				return msgLongVariable
			}
		}
	}
	if !validIndianMsisdn(body.Msisdn) {
		return msgInvalidPhone
	}
	return ""
}

// validIndianMsisdn is +91 (or 91) and ten digits, which is what Airtel's
// samples send and every number the load test seeds.
func validIndianMsisdn(msisdn string) bool {
	digits := strings.TrimPrefix(msisdn, "+")
	if len(digits) != 12 || !strings.HasPrefix(digits, "91") {
		return false
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// capability answers the two capability endpoints: every handset reachable.
// Relay only asks for rich templates or a campaign with a fallback, neither of
// which the load test sends, so any call here is counted for the report.
func (a *airtel) capability(w http.ResponseWriter, r *http.Request) {
	a.capabilities.Add(1)
	if _, customer := a.customerFor(r); customer == nil {
		a.answer(w, http.StatusUnauthorized, airtelUnauthorized)
		return
	}
	var body struct {
		Users []string `json:"users"`
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	_ = json.Unmarshal(raw, &body)
	if r.URL.Path == airtelReachPath {
		users, _ := json.Marshal(body.Users)
		fmt.Fprintf(w, `{"success":true,"code":200,"message":"success","reachableUsers":%s}`, users)
		return
	}
	_, _ = io.WriteString(w, `{"success":true,"code":200,"message":"success",`+
		`"features":["RICHCARD_STANDALONE","RICHCARD_CAROUSEL","ACTION_DIAL","ACTION_OPEN_URL"]}`)
}

// retryAfterHeader is the Retry-After a 429 carries under --airtel-retry-after.
func retryAfterHeader(mode string, reset time.Duration) string {
	switch mode {
	case "":
		return ""
	case "kong":
		// Kong's rate-limiting plugin: whole seconds until the window resets,
		// never zero.
		return strconv.Itoa(max(1, int(math.Ceil(reset.Seconds()))))
	}
	return mode
}

// airtelWebhookBody is one event in the shape Airtel posts (document
// pp.56-62): DELIVERED and READ with the message content and a billing
// category, a failure as INTERNAL_ERROR with Google's NOT_FOUND passed
// through. messageId is the messageRequestId the send answered with, which is
// the only key Airtel's events quote (rcs_webhook.go).
func airtelWebhookBody(event webhookEvent, eventID string, now time.Time) string {
	payload := map[string]any{
		"messageId": event.transaction, "agentId": event.agent, "customerId": event.customer,
		"subAccountId": event.subAccount, "msisdn": event.to, "messageType": "RCS_MESSAGE",
		"msgStream": "OUTBOUND", "templateId": event.template, "eventId": eventID,
		"sendTime": now.UTC().Format(time.RFC3339Nano),
	}
	switch event.status {
	case "failed":
		payload["eventType"] = "INTERNAL_ERROR"
		payload["messageContent"], payload["rcsMessageName"] = nil, nil
		payload["systemMetadata"] = map[string]any{"BillingInfo": map[string]any{"billingCategory": "NO_CATEGORY"}}
		payload["error"] = map[string]any{"errorMessage": fmt.Sprintf(googleBlocked, event.to)}
	default:
		payload["eventType"] = strings.ToUpper(event.status) // DELIVERED or READ
		name := "Asha"
		if len(event.variables) > 0 {
			name = event.variables[0]
		}
		payload["messageContent"] = map[string]any{"text": "Hi " + name + ", your order has shipped and arrives tomorrow."}
		payload["rcsMessageName"] = "phones/" + event.to + "/agentMessages/" + event.transaction
		payload["systemMetadata"] = map[string]any{"BillingInfo": map[string]any{
			"convStartTime": now.UTC().Format(time.RFC3339Nano), "billingCategory": "BASIC_MESSAGE"}}
	}
	raw, _ := json.Marshal(payload)
	return string(raw)
}

// airtelID is an id shaped like Airtel's (26 lower-case Crockford base32
// characters, a ULID: 48 bits of milliseconds, then 80 bits here a counter),
// e.g. 01kf0vy2s2ap1bb3an5z7vpva0. Unique for every seq within a run, and
// across runs because the counter starts at the clock.
func airtelID(at time.Time, seq uint64) string {
	const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"
	var out [26]byte
	ms := uint64(at.UnixMilli())
	for i := 9; i >= 0; i-- {
		out[i] = alphabet[ms&31]
		ms >>= 5
	}
	for i := 25; i >= 10; i-- {
		out[i] = alphabet[seq&31]
		seq >>= 5
	}
	return string(out[:])
}

func (a *airtel) line() string {
	return fmt.Sprintf("requests=%d accepted=%d refused=%d 429=%d retried=%d bad=%d inflight=%d peak=%d webhooks=%d/%d err=%d",
		a.requests.Load(), a.accepted.Load(), a.refused.Load(), a.throttled.Load(), a.retried.Load(),
		a.badRequests.Load(), a.inFlight.Load(), a.peak.Load(), a.hook.posted.Load(),
		a.hook.posted.Load()+a.hook.pending.Load(), a.hook.failed.Load())
}

func (a *airtel) counters() map[string]int64 {
	out := a.trustsignal.counters()
	out["throttled429"], out["retriedAfter429"] = a.throttled.Load(), a.retried.Load()
	out["capabilityCalls"] = a.capabilities.Load()
	a.waitMu.Lock()
	out["throttledNeverRetried"] = a.waiting.count()
	a.waitMu.Unlock()
	return out
}

// invalidReasons is every malformed-request sentence the fake answered.
func (a *airtel) invalidReasons() map[string]int64 {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make(map[string]int64, len(a.invalid))
	for k, v := range a.invalid {
		out[k] = v
	}
	return out
}

// throttledByCustomer is the 429s each customer id was answered.
func (a *airtel) throttledByCustomer() map[string]int64 {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := map[string]int64{}
	for id, c := range a.customers {
		out[id] = c.throttled.Load()
	}
	return out
}

func startAirtel(addr string, a *airtel) (*http.Server, error) {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	server := &http.Server{Handler: a, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("fake airtel: %v", err)
		}
	}()
	return server, nil
}

// airtelToken is a Basic token as Airtel issues one: an opaque base64 blob,
// which Relay sends verbatim after "Basic ".
func airtelToken(customerID string) string {
	return base64.StdEncoding.EncodeToString(
		[]byte(fmt.Sprintf("%s:lt-%016x", customerID, rand.Uint64())))
}

// tpsLimiter is one customer id's allowance at the gateway.
//
// window is Kong's rate-limiting plugin, the default: at most tps requests in
// each clock second, so a sender pacing at exactly tps is refused whenever
// network jitter carries a request over a second boundary, as the real
// gateway would. bucket is a token bucket of capacity burst (one second's
// worth at most) refilled at tps, the more forgiving reading.
type tpsLimiter struct {
	mu       sync.Mutex
	tps      float64
	bucket   bool
	capacity float64
	tokens   float64
	last     time.Time
	second   int64
	used     float64
}

// newTPSLimiter is nil (unlimited) for tps <= 0. burst <= 0 or above tps is a
// full second's worth.
func newTPSLimiter(tps int, mode string, burst int) *tpsLimiter {
	if tps <= 0 {
		return nil
	}
	l := &tpsLimiter{tps: float64(tps), bucket: mode == "bucket"}
	if burst <= 0 || burst > tps {
		burst = tps
	}
	l.capacity, l.tokens = float64(burst), float64(burst)
	return l
}

// allow takes one request at now; when refused, reset is how long until one
// would be allowed.
func (l *tpsLimiter) allow(now time.Time) (ok bool, reset time.Duration) {
	if l == nil {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.bucket {
		if second := now.Unix(); second != l.second {
			l.second, l.used = second, 0
		}
		if l.used < l.tps {
			l.used++
			return true, 0
		}
		return false, time.Unix(l.second+1, 0).Sub(now)
	}
	if !l.last.IsZero() {
		if elapsed := now.Sub(l.last).Seconds(); elapsed > 0 {
			l.tokens = math.Min(l.capacity, l.tokens+elapsed*l.tps)
		}
	}
	l.last = now
	if l.tokens >= 1 {
		l.tokens--
		return true, 0
	}
	return false, time.Duration((1 - l.tokens) / l.tps * float64(time.Second))
}

// airtelConfig is the fake's settings, for the report.
func airtelConfig() map[string]any {
	return map[string]any{"tpsPerCustomerId": *airtelTPS, "limiter": *airtelLimiter, "burst": *airtelBurst,
		"retryAfter": *airtelRetry, "pinAgents": *airtelPinAgents}
}

// sortedKeys is a map's keys in order, for stable reports.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
