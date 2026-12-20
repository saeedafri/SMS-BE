package connector

import (
	"container/heap"
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// rcsSender is a gateway that sends one message per request. Every RCS
// carrier here is one: Airtel, Jio, Vi and Google all take one recipient per
// HTTP request and TrustSignal documents no bulk send (carrier-apis.md §0), so
// the batching in Connector is satisfied by the router, which can then pace
// and retry each message on its own.
type rcsSender interface {
	SendOne(ctx context.Context, submission Submission) Receipt
}

var (
	// rcsThrottleBackoff is the first pause after a carrier says "too fast";
	// it doubles per throttle in a row up to rcsThrottleBackoffMax and resets
	// on the next acceptance. The same shape SMPP uses for ESME_RTHROTTLED
	// (smpp.go throttleBackoff), longer at the top because an HTTP carrier's
	// limit is per second or per 30 s window (Vi PDF pp.64-66), not per PDU.
	rcsThrottleBackoff    = 250 * time.Millisecond
	rcsThrottleBackoffMax = 30 * time.Second

	// rcsInlineRetry is how long a send keeps retrying a throttled message
	// while its caller waits. After it the message is handed to the retry
	// queue and its caller moves on with no receipt for it: the message stays
	// queued with its hold, and its outcome arrives later as a LateSubmit,
	// exactly as an SMPP message that waited for the bind (smpp.go sendLater).
	// Short so one throttled message cannot hold a whole campaign page.
	rcsInlineRetry = 5 * time.Second

	// rcsRetryHorizon bounds how long after its creation a throttled message
	// is still retried, unless its TTL is shorter. Well inside the
	// reconciler's 48 h validity (sending.DefaultValidityWindow), so a late
	// acceptance can never land on a message the reconciler has already
	// expired and refunded: the money rule "charge only on delivery, refund
	// once" holds whichever way the race goes.
	rcsRetryHorizon = 6 * time.Hour

	// rcsLaterConcurrency bounds the retry queue's sends in flight at once,
	// across every account.
	rcsLaterConcurrency = 64
)

// rcsAccount is one carrier account behind the router: its gateway and the
// pacing state every sender on it shares. The carrier throttles per ACCOUNT
// (Airtel per customer id, Jio and Vi per account), so a throttle seen by one
// campaign pauses every campaign on the same account.
type rcsAccount struct {
	key     string // connection id, or the carrier when there is none
	carrier string
	gateway RCSGateway

	// rate is the contracted pace and limiter enforces it; nil is unpaced.
	rate    RCSRate
	limiter RateLimiter
	// inFlight bounds the account's requests on the wire, sized from rate and
	// the measured round trip (rcs_slots.go), shared by every caller.
	inFlight *slots
	rtt      latency

	// agents are the carrier agent ids it was told it serves; current is its
	// place in the weighted round robin, under RCSRouter.pick.
	agents  map[string]bool
	current int

	// pausedUntil is the unix-nano time before which no request may leave:
	// set by a throttled answer, honoured by every sender on the account.
	pausedUntil atomic.Int64
	// throttles is how many throttled answers in a row; it sets the pause.
	throttles atomic.Int32
}

func newRCSAccount(key, carrier string, gateway RCSGateway, rate RCSRate, limiter RateLimiter) *rcsAccount {
	return &rcsAccount{key: key, carrier: carrier, gateway: gateway, rate: rate, limiter: limiter,
		inFlight: newSlots(inFlightFor(rate, rcsInitialLatency))}
}

// waitTurn waits out the account's pause, or ctx. It reports whether the
// caller may send.
func (a *rcsAccount) waitTurn(ctx context.Context) bool {
	for {
		until := time.Unix(0, a.pausedUntil.Load())
		wait := time.Until(until)
		if wait <= 0 {
			return ctx.Err() == nil
		}
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return false
		}
	}
}

// throttled records a carrier's "too fast" and returns the pause it set: the
// carrier's own Retry-After when it gave one, else the doubling backoff.
//
// Only a throttle after the current pause has ended escalates it. The
// requests already in flight when the carrier started refusing all come back
// 429 together, and counting each would turn one burst of 50 into a 30 s
// stop of the whole account.
func (a *rcsAccount) throttled(asked time.Duration) time.Duration {
	n := a.throttles.Load()
	if time.Now().UnixNano() >= a.pausedUntil.Load() {
		n = a.throttles.Add(1)
	}
	n = max(n, 1)
	wait := rcsThrottleBackoff << min(n-1, 16)
	wait = min(wait, rcsThrottleBackoffMax)
	if asked > 0 {
		wait = asked
	}
	until := time.Now().Add(wait).UnixNano()
	for {
		current := a.pausedUntil.Load()
		if current >= until || a.pausedUntil.CompareAndSwap(current, until) {
			break
		}
	}
	return wait
}

func (a *rcsAccount) accepted() { a.throttles.Store(0) }

// agentHolder is a gateway that knows which agents it can send for: Jio holds
// one secret per assistant, so an account claims exactly those.
type agentHolder interface {
	HoldsAgent(agent string) bool
}

// claims reports whether the account serves this agent by name.
func (a *rcsAccount) claims(agent string) bool {
	if agent == "" {
		return false
	}
	if a.agents[agent] {
		return true
	}
	holder, ok := a.gateway.(agentHolder)
	return ok && holder.HoldsAgent(agent)
}

// weight is the account's share when several serve one agent: its TPS, or
// a nominal 100 when unpaced.
func (a *rcsAccount) weight() int {
	if a.rate.TPS > 0 {
		return a.rate.TPS
	}
	return 100
}

// attempt sends one message once, after the account's pause and at its
// contracted rate. wait bounds only the waiting; the request itself runs
// under send, so a slow carrier answer is never cut short into a transport
// refusal. ok is false when wait ended before the request could leave.
func (a *rcsAccount) attempt(wait, send context.Context, sender rcsSender, s Submission) (Receipt, bool) {
	if a.inFlight.acquire(wait, s.Priority) != nil {
		return Receipt{}, false
	}
	defer a.inFlight.release()
	if !a.waitTurn(wait) {
		return Receipt{}, false
	}
	if a.limiter != nil && a.limiter.Wait(wait) != nil {
		return Receipt{}, false
	}
	started := time.Now()
	receipt := sender.SendOne(send, s)
	a.inFlight.setLimit(inFlightFor(a.rate, a.rtt.observe(time.Since(started))))
	receipt.MessageID = s.MessageID
	if receipt.ErrorCode == RCSThrottled {
		a.throttled(receipt.RetryAfter)
	} else {
		a.accepted()
	}
	return receipt, true
}

// retryDeadline is the last moment a throttled message may still be sent:
// its creation plus rcsRetryHorizon, or plus its TTL when that is shorter.
// A message past its TTL would be revoked by the carrier anyway.
func retryDeadline(s Submission, now time.Time) time.Time {
	created := s.CreatedAt
	if created.IsZero() {
		created = now
	}
	horizon := rcsRetryHorizon
	if ttl := time.Duration(s.TTLSeconds) * time.Second; ttl > 0 && ttl < horizon {
		horizon = ttl
	}
	return created.Add(horizon)
}

// sendWithRetry sends one message, retrying while the carrier throttles.
//
// The answer is one of three: a receipt (accepted, or a definitive refusal,
// or still throttled when the retry window closed); or handed=true, meaning
// the message went to the retry queue and will be reported through
// LateSubmit, so the caller must write nothing for it.
//
// Waiting for the account's rate is the caller's to bear, for as long as its
// context lasts: that is the backpressure that stops a campaign offering more
// than the contract allows from piling messages up anywhere. Only a message
// the carrier THROTTLED is moved off the caller after rcsInlineRetry, because
// a throttle is the carrier's state, not the caller's.
func (r *RCSRouter) sendWithRetry(ctx context.Context, a *rcsAccount, sender rcsSender,
	s Submission) (receipt Receipt, handed bool) {

	deadline := retryDeadline(s, time.Now())
	got, sent := a.attempt(ctx, ctx, sender, s)
	if sent && got.ErrorCode != RCSThrottled {
		return got, false
	}
	if !sent {
		// The caller stopped waiting before the message could leave. As an
		// SMPP message waiting for its bind does, it is sent later and
		// reported (smpp.go sendLater); with no one to report to, refused.
		return r.handOff(s, deadline)
	}
	inline, cancel := context.WithTimeout(ctx, rcsInlineRetry)
	defer cancel()
	for {
		if !time.Now().Before(deadline) {
			// Still throttled when its window closed: refused, cost 0.
			return throttledReceipt(s.MessageID, 0), false
		}
		got, sent = a.attempt(inline, ctx, sender, s)
		if sent && got.ErrorCode != RCSThrottled {
			return got, false
		}
		if inline.Err() != nil {
			return r.handOff(s, deadline)
		}
	}
}

// rcsLaterMax bounds the retry queue. A carrier that throttles everything for
// hours (an account suspended for TPS, not for content) would otherwise grow
// it without limit; past this a throttled message is refused at cost 0.
var rcsLaterMax int64 = 200_000

// handOff queues a message for the retry queue, or refuses it when there is
// no late path to report through or the queue is full.
func (r *RCSRouter) handOff(s Submission, deadline time.Time) (Receipt, bool) {
	if r.Late == nil || r.retry.size.Load() >= rcsLaterMax || !time.Now().Before(deadline) {
		return throttledReceipt(s.MessageID, 0), false
	}
	r.later(s, deadline)
	return Receipt{}, true
}

// laterItem is a throttled message waiting in the retry queue.
type laterItem struct {
	submission Submission
	due        time.Time
	deadline   time.Time
}

type laterHeap []laterItem

func (h laterHeap) Len() int           { return len(h) }
func (h laterHeap) Less(i, j int) bool { return h[i].due.Before(h[j].due) }
func (h laterHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *laterHeap) Push(x any)        { *h = append(*h, x.(laterItem)) }
func (h *laterHeap) Pop() any {
	old := *h
	item := old[len(old)-1]
	*h = old[:len(old)-1]
	return item
}

// laterQueue holds throttled messages until they are due. One per router,
// not per account: an account rebuilt by a reload (a new TPS, a rotated
// secret) must not take its queued messages with it, so a due message is sent
// through whichever account serves it at that moment.
//
// In memory, as SMPP's sendLater is. A crash loses the queue; its messages
// stay queued with their holds and the reconciler expires and refunds them,
// so no money is lost, only the send.
type laterQueue struct {
	mu      sync.Mutex
	items   laterHeap
	wake    chan struct{}
	started sync.Once
	slots   chan struct{}
	size    atomic.Int64
}

// later queues a throttled message to be tried again once the account's
// pause has passed.
func (r *RCSRouter) later(s Submission, deadline time.Time) {
	q := &r.retry
	q.started.Do(func() {
		q.wake = make(chan struct{}, 1)
		q.slots = make(chan struct{}, rcsLaterConcurrency)
		go r.runLater()
	})
	due := time.Now().Add(rcsThrottleBackoff)
	if a, ok := r.accountFor(s); ok {
		if paused := time.Unix(0, a.pausedUntil.Load()); paused.After(due) {
			due = paused
		}
	}
	q.mu.Lock()
	heap.Push(&q.items, laterItem{submission: s, due: due, deadline: deadline})
	q.mu.Unlock()
	q.size.Add(1)
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// Retrying is how many throttled messages wait in the retry queue.
func (r *RCSRouter) Retrying() int64 { return r.retry.size.Load() }

func (r *RCSRouter) runLater() {
	q := &r.retry
	for {
		q.mu.Lock()
		var wait time.Duration = time.Hour
		var due []laterItem
		now := time.Now()
		for q.items.Len() > 0 {
			if next := q.items[0].due; next.After(now) {
				wait = next.Sub(now)
				break
			}
			due = append(due, heap.Pop(&q.items).(laterItem))
		}
		q.mu.Unlock()
		for _, item := range due {
			q.slots <- struct{}{}
			go func(item laterItem) {
				defer func() { <-q.slots }()
				r.sendLater(item)
			}(item)
		}
		if len(due) > 0 {
			continue
		}
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-q.wake:
			timer.Stop()
		}
	}
}

// sendLater makes one more attempt at a queued message and reports the
// outcome, or queues it again if the carrier is still throttling.
func (r *RCSRouter) sendLater(item laterItem) {
	s := item.submission
	report := func(receipt Receipt) {
		r.retry.size.Add(-1)
		r.Late(LateSubmit{MessageID: s.MessageID, TenantID: s.TenantID, CreatedAt: s.CreatedAt,
			Carrier: s.Carrier, Accepted: receipt.Accepted, CarrierRef: receipt.CarrierRef,
			ErrorCode: receipt.ErrorCode})
	}
	a, ok := r.accountFor(s)
	if !ok {
		// The account was removed while the message waited.
		report(Receipt{ErrorCode: "NO_RCS_CONNECTION"})
		return
	}
	sender, ok := a.gateway.(rcsSender)
	if !ok {
		report(Receipt{ErrorCode: "NO_RCS_CONNECTION"})
		return
	}
	ctx, cancel := context.WithDeadline(context.Background(), item.deadline)
	defer cancel()
	receipt, sent := a.attempt(ctx, ctx, sender, s)
	if sent && receipt.ErrorCode != RCSThrottled {
		report(receipt)
		return
	}
	if !time.Now().Before(item.deadline) {
		report(throttledReceipt(s.MessageID, 0))
		return
	}
	r.retry.size.Add(-1)
	r.later(s, item.deadline)
}

// SendOne is each gateway's one-message send, the path the router paces and
// retries. An account the router holds always passed RCSConnectionProblem, so
// the configured checks below are a guard, not a path.

func (a *AirtelRCS) SendOne(ctx context.Context, s Submission) Receipt {
	if !a.sendConfigured() {
		return Receipt{MessageID: s.MessageID, ErrorCode: "carrier_unavailable"}
	}
	return a.submitOne(ctx, s)
}

// HoldsAgent is true for an assistant this account holds a secret for: Jio
// issues one per assistant, and a send under any other is refused before it
// leaves (errJioNoAssistant).
func (j *JioRCS) HoldsAgent(agent string) bool {
	_, ok := j.Assistants[agent]
	return ok
}

func (j *JioRCS) SendOne(ctx context.Context, s Submission) Receipt {
	if !j.configured() {
		return Receipt{MessageID: s.MessageID, ErrorCode: "carrier_unavailable"}
	}
	return j.submitOne(ctx, s)
}

func (v *ViRCS) SendOne(ctx context.Context, s Submission) Receipt {
	if !v.configured() {
		return Receipt{MessageID: s.MessageID, ErrorCode: "carrier_unavailable"}
	}
	return v.submitOne(ctx, s)
}

func (g *GoogleRBM) SendOne(ctx context.Context, s Submission) Receipt {
	if !g.configured() {
		return Receipt{MessageID: s.MessageID, ErrorCode: "carrier_unavailable"}
	}
	return g.submitOne(ctx, s)
}

func (t *TrustsignalRCS) SendOne(ctx context.Context, s Submission) Receipt {
	if !t.configured() {
		return Receipt{MessageID: s.MessageID, ErrorCode: "carrier_unavailable"}
	}
	return t.submitOne(ctx, s)
}

var (
	_ rcsSender = (*AirtelRCS)(nil)
	_ rcsSender = (*JioRCS)(nil)
	_ rcsSender = (*ViRCS)(nil)
	_ rcsSender = (*GoogleRBM)(nil)
	_ rcsSender = (*TrustsignalRCS)(nil)
)
