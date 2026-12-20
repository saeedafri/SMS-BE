package connector

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// scriptedSender answers each SendOne from a script, then accepts.
type scriptedSender struct {
	recordingGateway
	mu      sync.Mutex
	answers []Receipt
	calls   atomic.Int32
	times   []time.Time
}

func (g *scriptedSender) SendOne(_ context.Context, s Submission) Receipt {
	g.calls.Add(1)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.times = append(g.times, time.Now())
	if len(g.answers) > 0 {
		next := g.answers[0]
		g.answers = g.answers[1:]
		next.MessageID = s.MessageID
		return next
	}
	return Receipt{MessageID: s.MessageID, Accepted: true, CarrierRef: "ref-" + s.MessageID}
}

func throttles(n int, wait time.Duration) []Receipt {
	out := make([]Receipt, n)
	for i := range out {
		out[i] = Receipt{ErrorCode: RCSThrottled, RetryAfter: wait}
	}
	return out
}

func fastRetries(t *testing.T, inline time.Duration) {
	t.Helper()
	backoff, backoffMax, inlineWas := rcsThrottleBackoff, rcsThrottleBackoffMax, rcsInlineRetry
	rcsThrottleBackoff, rcsThrottleBackoffMax, rcsInlineRetry = time.Millisecond, 5*time.Millisecond, inline
	t.Cleanup(func() {
		rcsThrottleBackoff, rcsThrottleBackoffMax, rcsInlineRetry = backoff, backoffMax, inlineWas
	})
}

func routerWith(gateway RCSGateway) *RCSRouter {
	router := &RCSRouter{}
	router.Sync([]RCSAccount{{Carrier: "AIRTEL", Version: "1",
		Build: func() (RCSGateway, error) { return gateway, nil }}})
	return router
}

// Until Dec 2026 a 429 became carrier_throttled, a final refusal and a refund
// (carrier-apis.md §6 item 1): every burst over Airtel's 40 TPS turned into
// customer-visible failures. Now it is sent again.
func TestAThrottledRCSSendIsRetriedNotRefused(t *testing.T) {
	fastRetries(t, 5*time.Second)
	gateway := &scriptedSender{recordingGateway: recordingGateway{name: "airtel"},
		answers: throttles(3, 0)}
	receipts, err := routerWith(gateway).Submit(context.Background(),
		[]Submission{{MessageID: "m1", Carrier: "AIRTEL"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(receipts) != 1 || !receipts[0].Accepted || receipts[0].ErrorCode != "" {
		t.Fatalf("receipts = %+v, want the message accepted after the throttles", receipts)
	}
	if got := gateway.calls.Load(); got != 4 {
		t.Errorf("carrier called %d times, want 3 throttled + 1 accepted", got)
	}
}

func TestADefinitiveRefusalIsNotRetried(t *testing.T) {
	fastRetries(t, 5*time.Second)
	gateway := &scriptedSender{recordingGateway: recordingGateway{name: "airtel"},
		answers: []Receipt{{ErrorCode: "template_not_registered"}}}
	receipts, _ := routerWith(gateway).Submit(context.Background(),
		[]Submission{{MessageID: "m1", Carrier: "AIRTEL"}})
	if len(receipts) != 1 || receipts[0].ErrorCode != "template_not_registered" || gateway.calls.Load() != 1 {
		t.Fatalf("receipts = %+v after %d calls, want one refusal and no retry", receipts, gateway.calls.Load())
	}
}

// The carrier's Retry-After is honoured, and it pauses the whole account: the
// limit is per customer id, so every other message waits as well.
func TestAThrottlePausesTheWholeAccountForTheCarriersRetryAfter(t *testing.T) {
	fastRetries(t, 5*time.Second)
	gateway := &scriptedSender{recordingGateway: recordingGateway{name: "airtel"},
		answers: throttles(1, 80*time.Millisecond)}
	router := routerWith(gateway)
	start := time.Now()
	if _, err := router.Submit(context.Background(), []Submission{{MessageID: "m1", Carrier: "AIRTEL"}}); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 80*time.Millisecond {
		t.Errorf("retried after %v, want at least the carrier's 80ms", elapsed)
	}
	account, _ := router.accountFor(Submission{Carrier: "AIRTEL"})
	account.throttled(60 * time.Millisecond)
	before := time.Now()
	if _, err := router.Submit(context.Background(), []Submission{{MessageID: "m2", Carrier: "AIRTEL"}}); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(before); waited < 50*time.Millisecond {
		t.Errorf("another message went after %v, want it held by the account's pause", waited)
	}
}

// Past the caller's wait the message is left pending (no receipt: queued with
// its hold) and settled later through Late, as a late SMPP submit is.
func TestAMessageThrottledPastTheCallersWaitIsReportedLate(t *testing.T) {
	fastRetries(t, 20*time.Millisecond)
	gateway := &scriptedSender{recordingGateway: recordingGateway{name: "airtel"},
		answers: throttles(40, 0)}
	lates := make(chan LateSubmit, 1)
	router := routerWith(gateway)
	router.Late = func(l LateSubmit) { lates <- l }
	created := time.Now()
	receipts, err := router.Submit(context.Background(), []Submission{{MessageID: "m1", Carrier: "AIRTEL",
		TenantID: "t1", CreatedAt: created}})
	if err != nil {
		t.Fatal(err)
	}
	if len(receipts) != 0 {
		t.Fatalf("receipts = %+v, want none: the message is still being retried", receipts)
	}
	select {
	case late := <-lates:
		if !late.Accepted || late.CarrierRef != "ref-m1" || late.TenantID != "t1" ||
			!late.CreatedAt.Equal(created) || late.Carrier != "AIRTEL" {
			t.Errorf("late = %+v, want the acceptance with the message's key", late)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the retried message was never reported")
	}
	if router.Retrying() != 0 {
		t.Errorf("retry queue holds %d, want 0", router.Retrying())
	}
}

// Without a late path nobody can be told later, so the throttle stands.
func TestWithoutALatePathAThrottleStandsAfterTheWait(t *testing.T) {
	fastRetries(t, 20*time.Millisecond)
	gateway := &scriptedSender{recordingGateway: recordingGateway{name: "airtel"},
		answers: throttles(1000, 0)}
	receipts, err := routerWith(gateway).Submit(context.Background(),
		[]Submission{{MessageID: "m1", Carrier: "AIRTEL"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(receipts) != 1 || receipts[0].ErrorCode != RCSThrottled {
		t.Fatalf("receipts = %+v, want the throttle as the answer", receipts)
	}
}

// A message is never retried past its TTL (or rcsRetryHorizon): the carrier
// would revoke it, and a retry that outlived the reconciler's validity could
// land an acceptance on a message already refunded.
func TestAThrottledMessageIsRefusedOnceItsValidityHasPassed(t *testing.T) {
	fastRetries(t, 20*time.Millisecond)
	gateway := &scriptedSender{recordingGateway: recordingGateway{name: "airtel"},
		answers: throttles(1000, 0)}
	router := routerWith(gateway)
	late := false
	router.Late = func(LateSubmit) { late = true }
	receipts, _ := router.Submit(context.Background(), []Submission{{MessageID: "m1", Carrier: "AIRTEL",
		TTLSeconds: 1, CreatedAt: time.Now().Add(-2 * time.Second)}})
	if len(receipts) != 1 || receipts[0].ErrorCode != RCSThrottled || late {
		t.Fatalf("receipts = %+v (late %t), want an immediate refusal past the TTL", receipts, late)
	}
	if deadline := retryDeadline(Submission{}, time.Unix(0, 0)); deadline != time.Unix(0, 0).Add(rcsRetryHorizon) {
		t.Errorf("default deadline = %v, want the retry horizon", deadline)
	}
}

func TestRetryAfterReadsSecondsAndDates(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	for value, want := range map[string]time.Duration{
		"":                              0,
		"3":                             3 * time.Second,
		"-1":                            0,
		"nonsense":                      0,
		"86400":                         maxRetryAfter,
		"Sun, 20 Dec 2026 10:00:07 GMT": 7 * time.Second,
	} {
		header := http.Header{}
		if value != "" {
			header.Set("Retry-After", value)
		}
		if got := retryAfter(header, now); got != want {
			t.Errorf("Retry-After %q = %v, want %v", value, got, want)
		}
	}
}

// Each carrier's "too fast" is told apart from its quota refusals, which share
// the status code but clear in days, not seconds.
func TestCarriersThrottlesAreToldApartFromQuotaRefusals(t *testing.T) {
	send := Submission{MessageID: "m1", Msisdn: "+919820000002", Channel: "RCS",
		CarrierTemplateID: "t1", AgentID: "agent-1"}
	answer := func(status int, retry, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if retry != "" {
				w.Header().Set("Retry-After", retry)
			}
			w.WriteHeader(status)
			fmt.Fprint(w, body)
		}
	}
	check := func(name string, got Receipt, code string, wait time.Duration) {
		t.Helper()
		if got.ErrorCode != code || got.RetryAfter != wait {
			t.Errorf("%s: %q after %v, want %q after %v", name, got.ErrorCode, got.RetryAfter, code, wait)
		}
	}

	airtel := airtelSendStub(t, answer(429, "2", `{"message":"API rate limit exceeded"}`))
	check("airtel gateway limit", airtel.SendOne(context.Background(), send), RCSThrottled, 2*time.Second)
	airtel = airtelSendStub(t, answer(429, "", `{"message":"RESOURCE_EXHAUSTED: quota exceeded for agent"}`))
	check("airtel google quota", airtel.SendOne(context.Background(), send), "agent_quota_exhausted", 0)

	var tokens int32
	vi := viStub(t, &tokens, answer(429, "1", `{"reason":"rate_limit"}`))
	check("vi tps", vi.SendOne(context.Background(), send), RCSThrottled, time.Second)
	vi = viStub(t, &tokens, answer(429, "", `{"reason":"message_limit"}`))
	check("vi monthly", vi.SendOne(context.Background(), send), "recipient_monthly_limit", 0)
	vi = viStub(t, &tokens, answer(429, "", `{"reason":"google_rate_limit"}`))
	check("vi agent cap", vi.SendOne(context.Background(), send), "agent_quota_exhausted", 0)

	jio := jioStub(t, &fakeJio{send: answer(400, "", `{"error":{"errCode":9}}`)})
	check("jio errCode 9", jio.SendOne(context.Background(), jioSubmission()), RCSThrottled, 0)
	jio = jioStub(t, &fakeJio{send: answer(429, "4", `{"error":{"errCode":6}}`)})
	check("jio monthly", jio.SendOne(context.Background(), jioSubmission()), "recipient_monthly_limit", 0)
}

// The requests in flight when a carrier starts refusing all come back 429
// together; that is one throttle, not fifty, and must not stop the account
// for the 30 s maximum.
func TestABurstOf429sInFlightTogetherIsOneThrottle(t *testing.T) {
	fastRetries(t, 5*time.Second)
	rcsThrottleBackoff, rcsThrottleBackoffMax = 10*time.Millisecond, 10*time.Second
	account := newRCSAccount("a", "AIRTEL", &scriptedSender{}, RCSRate{}, nil)
	var longest time.Duration
	for range 50 {
		longest = max(longest, account.throttled(0))
	}
	if longest > 10*time.Millisecond || account.throttles.Load() != 1 {
		t.Errorf("50 simultaneous 429s paused %v after %d steps, want one 10ms step",
			longest, account.throttles.Load())
	}
}
