package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/saeedafri/sms-be/internal/connector"
)

// fakeAirtelForTest is a fake with one customer id, one agent linked to it
// and one template of one variable, posting webhooks to hookURL.
func fakeAirtelForTest(t *testing.T, o options, hookURL string) (*airtel, *httptest.Server, *connector.AirtelRCS) {
	t.Helper()
	fake := newAirtel(o, newWebhookPoster(hookURL, 4, 0))
	fake.addCustomer("Profile_test", "sub-1", "dG9rZW4=", 0, "window", 0)
	fake.linkAgent("airtel_iq_test_agent")
	fake.addTemplate("01tpl", "airtel_iq_test_agent", 1)
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	adapter := &connector.AirtelRCS{BaseURL: server.URL + airtelGatewayPrefix, AuthToken: "dG9rZW4=",
		CustomerID: "Profile_test", SubAccountID: "sub-1"}
	return fake, server, adapter
}

func airtelSubmission(id, msisdn string) connector.Submission {
	return connector.Submission{MessageID: id, Msisdn: msisdn, AgentID: "airtel_iq_test_agent",
		CarrierTemplateID: "01tpl", TemplateVariables: []connector.TemplateVariable{{Name: "firstName", Value: "Asha"}}}
}

// webhookSink is the API's carrier webhook route as far as a test needs it:
// every body is parsed by the connector's own parser.
type webhookSink struct {
	mu     sync.Mutex
	events []connector.RCSEvent
	raw    []map[string]any
}

func newWebhookSink(t *testing.T) (*webhookSink, *httptest.Server) {
	sink := &webhookSink{}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		event, err := connector.ParseAirtelWebhook(raw)
		if err != nil {
			t.Errorf("webhook %s: %v", raw, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		sink.mu.Lock()
		sink.events, sink.raw = append(sink.events, event), append(sink.raw, body)
		sink.mu.Unlock()
	}))
	t.Cleanup(api.Close)
	return sink, api
}

func waitDrained(t *testing.T, fake *airtel) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !fake.drained() && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if !fake.drained() {
		t.Fatalf("webhooks not drained: %v", fake.counters())
	}
}

// The fake must speak Relay's Airtel adapter in both directions: the send
// AirtelRCS builds is accepted with a messageRequestId, and the DELIVERED and
// READ events it posts back parse, through ParseAirtelWebhook, as that
// message's delivery and read, carrying Airtel's billing category.
func TestTheFakeAirtelAnswersTheAdapterAndPostsParseableWebhooks(t *testing.T) {
	sink, api := newWebhookSink(t)
	fake, _, adapter := fakeAirtelForTest(t, options{dlrDelay: 10 * time.Millisecond,
		readDelay: 10 * time.Millisecond, readPct: 100}, api.URL)

	receipts, err := adapter.Submit(context.Background(), []connector.Submission{
		airtelSubmission("m1", "+919800000001"), airtelSubmission("m2", "+919800000002")})
	if err != nil {
		t.Fatal(err)
	}
	refs := map[string]bool{}
	for _, receipt := range receipts {
		if !receipt.Accepted || len(receipt.CarrierRef) != 26 {
			t.Fatalf("receipt = %+v, want accepted with a 26-character messageRequestId", receipt)
		}
		refs[receipt.CarrierRef] = true
	}
	waitDrained(t, fake)
	if fake.accepted.Load() != 2 || fake.hook.reads.Load() != 2 || fake.badRequests.Load() != 0 {
		t.Fatalf("counters = %v", fake.counters())
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	delivered, read := 0, 0
	for i, e := range sink.events {
		if !refs[e.CarrierRef] || e.Kind != connector.RCSEventDelivery || !e.Delivered || e.Vendor != "airtel" {
			t.Errorf("event %+v is not a delivery of a sent message", e)
		}
		if e.AgentID != "airtel_iq_test_agent" {
			t.Errorf("agent = %q", e.AgentID)
		}
		billing := sink.raw[i]["systemMetadata"].(map[string]any)["BillingInfo"].(map[string]any)
		if billing["billingCategory"] != "BASIC_MESSAGE" {
			t.Errorf("billing = %v", billing)
		}
		if e.Read {
			read++
		} else {
			delivered++
		}
	}
	if delivered != 2 || read != 2 {
		t.Errorf("delivered %d read %d, want 2 and 2", delivered, read)
	}
}

// A webhook failure is Airtel's INTERNAL_ERROR with Google's NOT_FOUND passed
// through: a failure Relay refunds, under the code it gives an unreachable
// handset.
func TestTheFakeAirtelFailureIsARefundableFailure(t *testing.T) {
	sink, api := newWebhookSink(t)
	fake, _, adapter := fakeAirtelForTest(t, options{dlrDelay: time.Millisecond, dlrFailPct: 100}, api.URL)
	receipts, err := adapter.Submit(context.Background(), []connector.Submission{airtelSubmission("m1", "+919800000001")})
	if err != nil || !receipts[0].Accepted {
		t.Fatalf("receipts %+v, %v", receipts, err)
	}
	waitDrained(t, fake)
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.events) != 1 {
		t.Fatalf("events = %+v", sink.events)
	}
	e := sink.events[0]
	if e.Raw != "INTERNAL_ERROR" || e.Kind != connector.RCSEventDelivery || e.Delivered || e.ErrorCode != "unreachable_handset" {
		t.Errorf("event = %+v, want an undelivered unreachable_handset", e)
	}
	if fake.undelivered.Load() != 1 {
		t.Errorf("undelivered = %d", fake.undelivered.Load())
	}
}

// Above a customer id's TPS the fake answers 429 with Airtel's gateway body,
// which the connector's own classifier must read as a throttle to retry (not
// as Google's RESOURCE_EXHAUSTED quota, a refusal), honouring Retry-After when
// the gateway sends one. The retry is counted, and leaves nothing waiting.
func TestTheFakeAirtelThrottlesPerCustomerIDAndRelayReadsItAsAThrottle(t *testing.T) {
	fake, server, adapter := fakeAirtelForTest(t, options{dlrDelay: time.Hour}, "http://127.0.0.1:1")
	fake.addCustomer("Profile_test", "sub-1", "dG9rZW4=", 1, "bucket", 1)
	fake.addCustomer("Profile_other", "sub-2", "b3RoZXI=", 1, "bucket", 1)
	fake.linkAgent("airtel_iq_test_agent", "Profile_other")
	fake.retryAfter = "kong"

	first, _ := adapter.Submit(context.Background(), []connector.Submission{airtelSubmission("m1", "+919800000001")})
	second, _ := adapter.Submit(context.Background(), []connector.Submission{airtelSubmission("m2", "+919800000002")})
	if !first[0].Accepted {
		t.Fatalf("first = %+v", first[0])
	}
	if second[0].Accepted || second[0].ErrorCode != connector.RCSThrottled || second[0].RetryAfter < time.Second {
		t.Fatalf("second = %+v, want throttled with a Retry-After", second[0])
	}
	// Another customer id has its own allowance.
	other := &connector.AirtelRCS{BaseURL: server.URL + airtelGatewayPrefix, AuthToken: "b3RoZXI=",
		CustomerID: "Profile_other", SubAccountID: "sub-2"}
	if got, _ := other.Submit(context.Background(), []connector.Submission{airtelSubmission("m3", "+919800000003")}); !got[0].Accepted {
		t.Fatalf("other customer = %+v", got[0])
	}
	if fake.throttled.Load() != 1 || fake.counters()["throttledNeverRetried"] != 1 {
		t.Fatalf("counters = %v", fake.counters())
	}
	time.Sleep(1100 * time.Millisecond)
	retried, _ := adapter.Submit(context.Background(), []connector.Submission{airtelSubmission("m2", "+919800000002")})
	if !retried[0].Accepted {
		t.Fatalf("retry = %+v", retried[0])
	}
	counters := fake.counters()
	if counters["retriedAfter429"] != 1 || counters["throttledNeverRetried"] != 0 || counters["sentTwice"] != 0 {
		t.Fatalf("counters = %v", counters)
	}

	// The body matters, not the status: Google's quota exhaustion is also a
	// 429, and must NOT be retried as a throttle.
	quota := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"success":false,"code":429,"message":"RESOURCE_EXHAUSTED: quota exceeded"}`)
	}))
	defer quota.Close()
	quotaAdapter := *adapter
	quotaAdapter.BaseURL = quota.URL
	got, _ := quotaAdapter.Submit(context.Background(), []connector.Submission{airtelSubmission("m4", "+919800000004")})
	if got[0].ErrorCode != "agent_quota_exhausted" {
		t.Errorf("quota 429 = %+v, want agent_quota_exhausted", got[0])
	}
}

// What Airtel validates, the fake refuses in Airtel's words, counted apart
// from load: each is a setup or adapter bug in a load test.
func TestTheFakeAirtelRefusesWhatAirtelRefuses(t *testing.T) {
	fake, server, adapter := fakeAirtelForTest(t, options{dlrDelay: time.Hour}, "http://127.0.0.1:1")
	fake.addCustomer("Profile_other", "sub-2", "b3RoZXI=", 0, "window", 0)
	fake.addTemplate("01other", "airtel_iq_other_agent", 1)
	fake.linkAgent("airtel_iq_other_agent", "Profile_other")

	wrongKey := *adapter
	wrongKey.AuthToken = "d3Jvbmc="
	unlinked := airtelSubmission("m", "+919800000001")
	unlinked.AgentID = "airtel_iq_other_agent"
	otherTemplate := airtelSubmission("m", "+919800000001")
	otherTemplate.CarrierTemplateID = "01other"
	noVariables := airtelSubmission("m", "+919800000001")
	noVariables.TemplateVariables = nil
	longVariable := airtelSubmission("m", "+919800000001")
	longVariable.TemplateVariables[0].Value = strings.Repeat("x", 31)
	for _, tc := range []struct {
		name       string
		adapter    *connector.AirtelRCS
		submission connector.Submission
		want       string
	}{
		{"wrong token", &wrongKey, airtelSubmission("m", "+919800000001"), "carrier_unauthorized"},
		{"agent not linked", adapter, unlinked, "rcs_agent_not_linked"},
		{"another agent's template", adapter, otherTemplate, "template_not_registered"},
		{"no variables", adapter, noVariables, "template_variables_invalid"},
		{"variable over 30", adapter, longVariable, "template_variable_too_long"},
		{"not an Indian number", adapter, airtelSubmission("m", "+4479000000"), "invalid_recipient"},
	} {
		got, err := tc.adapter.Submit(context.Background(), []connector.Submission{tc.submission})
		if err != nil || got[0].Accepted || got[0].ErrorCode != tc.want {
			t.Errorf("%s: %+v %v, want %s", tc.name, got, err, tc.want)
		}
	}
	if fake.badRequests.Load() != 6 || fake.accepted.Load() != 0 {
		t.Errorf("counters %v", fake.counters())
	}
	if res, _ := http.Get(server.URL + "/nowhere"); res.StatusCode != http.StatusNotFound {
		t.Errorf("unknown path = %d", res.StatusCode)
	}
}

// A message sent twice is caught however many campaigns share the numbers.
func TestTheFakeAirtelCountsAMessageSentTwice(t *testing.T) {
	fake, _, adapter := fakeAirtelForTest(t, options{dlrDelay: time.Hour}, "http://127.0.0.1:1")
	for range 2 {
		if got, _ := adapter.Submit(context.Background(), []connector.Submission{airtelSubmission("m1", "+919800000001")}); !got[0].Accepted {
			t.Fatalf("send = %+v", got[0])
		}
	}
	if fake.ledger.duplicates.Load() != 1 {
		t.Errorf("duplicates = %d, want 1", fake.ledger.duplicates.Load())
	}
}

func TestTPSLimiterWindowIsPerClockSecond(t *testing.T) {
	l := newTPSLimiter(3, "window", 0)
	at := time.Unix(100, 100_000_000)
	for i := range 3 {
		if ok, _ := l.allow(at.Add(time.Duration(i) * time.Millisecond)); !ok {
			t.Fatalf("request %d refused", i)
		}
	}
	ok, reset := l.allow(at.Add(5 * time.Millisecond))
	if ok || reset < 850*time.Millisecond || reset > 900*time.Millisecond {
		t.Fatalf("4th = %v reset %s, want refused until the next second", ok, reset)
	}
	if ok, _ := l.allow(time.Unix(101, 0)); !ok {
		t.Fatal("the next second refused")
	}
	if l := newTPSLimiter(0, "window", 0); l != nil {
		t.Fatal("tps 0 is unlimited")
	}
	var unlimited *tpsLimiter
	if ok, _ := unlimited.allow(at); !ok {
		t.Fatal("nil limiter refused")
	}
}

func TestTPSLimiterBucketBurstsAtMostOneSecond(t *testing.T) {
	l := newTPSLimiter(2, "bucket", 50) // a burst above tps is one second's worth
	at := time.Unix(100, 0)
	for i := range 2 {
		if ok, _ := l.allow(at); !ok {
			t.Fatalf("request %d refused", i)
		}
	}
	if ok, reset := l.allow(at); ok || reset != 500*time.Millisecond {
		t.Fatalf("3rd = %v reset %s", ok, reset)
	}
	if ok, _ := l.allow(at.Add(500 * time.Millisecond)); !ok {
		t.Fatal("refilled token refused")
	}
	// A long idle refills to the capacity, not beyond.
	later := at.Add(time.Hour)
	allowed := 0
	for range 10 {
		if ok, _ := l.allow(later); ok {
			allowed++
		}
	}
	if allowed != 2 {
		t.Errorf("after idling, %d allowed at once, want 2", allowed)
	}
}

func TestNumberSetAndLedger(t *testing.T) {
	var s numberSet
	if s.swap("t", "+919800000001", true) || !s.swap("t", "+919800000001", true) {
		t.Fatal("set membership wrong")
	}
	s.swap("t", "+919800000002", true)
	s.swap("u", "+919800000001", true)
	s.swap("t", "not-a-number", true)
	if got := s.count(); got != 4 {
		t.Fatalf("count = %d, want 4", got)
	}
	if !s.swap("t", "+919800000002", false) || s.swap("t", "+919800000002", false) || s.count() != 3 {
		t.Fatal("clearing wrong")
	}
	var l sendLedger
	l.mark("t", "+919800000001")
	l.mark("u", "+919800000001")
	if !l.mark("t", "+919800000002") || l.mark("t", "+919800000001") || l.duplicates.Load() != 1 {
		t.Fatalf("ledger duplicates %d", l.duplicates.Load())
	}
}

func TestAirtelIDsLookLikeAirtelsAndNeverRepeat(t *testing.T) {
	at := time.Now()
	seen := map[string]bool{}
	for seq := range uint64(1000) {
		id := airtelID(at, seq)
		if len(id) != 26 || strings.Trim(id, "0123456789abcdefghjkmnpqrstvwxyz") != "" || seen[id] {
			t.Fatalf("id %q", id)
		}
		seen[id] = true
	}
	if airtelID(at, 1)[:10] >= airtelID(at.Add(time.Second), 1)[:10] {
		t.Error("ids do not sort by time")
	}
}

// Every event shape the fake posts parses as the event it means.
func TestAirtelWebhookBodiesRoundTrip(t *testing.T) {
	base := webhookEvent{transaction: "01kns4smzq7zewfbqy6t7zjd0k", to: "+919800000001", agent: "a",
		template: "01tpl", customer: "Profile_x", subAccount: "sub"}
	for status, want := range map[string]connector.RCSEvent{
		"delivered": {Kind: connector.RCSEventDelivery, Delivered: true, Raw: "DELIVERED"},
		"read":      {Kind: connector.RCSEventDelivery, Delivered: true, Read: true, Raw: "READ"},
		"failed":    {Kind: connector.RCSEventDelivery, ErrorCode: "unreachable_handset", Raw: "INTERNAL_ERROR"},
	} {
		event := base
		event.status = status
		got, err := connector.ParseAirtelWebhook([]byte(airtelWebhookBody(event, "e1", time.Now())))
		if err != nil {
			t.Fatalf("%s: %v", status, err)
		}
		if got.Kind != want.Kind || got.Delivered != want.Delivered || got.Read != want.Read ||
			got.ErrorCode != want.ErrorCode || got.Raw != want.Raw || got.CarrierRef != base.transaction ||
			got.Msisdn != base.to || got.OccurredAt.IsZero() {
			t.Errorf("%s: got %+v", status, got)
		}
	}
}
