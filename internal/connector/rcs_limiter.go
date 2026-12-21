package connector

import (
	"context"
	"math"
	"sync"
	"time"
)

// RCSRate is what an RCS carrier account is contracted to: the requests per
// second it may send, and how far above that it may burst.
//
// The carriers state it per ACCOUNT, not per bind or per campaign:
//   - Airtel IQ: "a baseline throughput of 40 TPS per customer ID", 429 above
//     it (RCS API document v2.1, PDF p.6); Airtel's written reply of 20 Dec
//     2026 offers 200-300 per connection on request.
//   - Jio JBM: "a minimum of 200 TPS is allocated at an account level",
//     shared by its brands and assistants (onboarding 3.3, PDF p.10).
//   - Vi RBM: an account TPS with spikes up to +20% "if the total over 30
//     seconds stays within TPS x 30" (ViRBM APIs v9, PDF pp.64-66). That is
//     BurstPercent 20 over a BurstWindow of 30 s.
type RCSRate struct {
	// TPS is the contracted requests per second. Zero means unpaced.
	TPS int
	// BurstPercent is how far above TPS one second may go, 0-100.
	BurstPercent int
	// BurstWindow is the window over which the average must still hold.
	// Zero or a second means no burst beyond TPS in any second.
	BurstWindow time.Duration
}

// DefaultRCSRate is each vendor's documented default, used when an account's
// max_tps is not set. Vi, Google and TrustSignal publish no figure
// (carrier-apis.md §2), so they are unpaced until an operator sets one, as
// they were before Dec 2026; the boot log names them.
func DefaultRCSRate(vendor string) RCSRate {
	switch vendor {
	case "airtel":
		return RCSRate{TPS: 40}
	case "jio":
		return RCSRate{TPS: 200}
	}
	return RCSRate{}
}

// RateLimiter paces one carrier account's requests.
//
// An interface because the contract is per account, not per node. Today one
// process sends on an account and the local token bucket is exact. Once
// several nodes share an account (deploy/multinode/RUNBOOK.md) each would
// otherwise spend the whole TPS on its own, so a shared limiter replaces this
// one through RCSRouter.NewLimiter — a Redis GCRA (one script call per
// request, keyed by the account id) is the intended one, the same way the bus
// package lets Kafka replace the in-process handover without touching callers.
type RateLimiter interface {
	// Wait blocks until one request may leave, or returns ctx's error.
	Wait(ctx context.Context) error
}

// NewLocalRateLimiter is the in-process limiter for a rate, nil when the rate
// is unpaced.
func NewLocalRateLimiter(rate RCSRate) RateLimiter {
	if rate.TPS <= 0 {
		return nil
	}
	return newTokenBucket(rate, time.Now)
}

// tokenBucket is a token bucket sized so the carrier's own rule holds over
// every window, not just on average.
//
// A bucket of capacity C filled at r per second lets through at most C + r*t
// in any t seconds. With C = BurstPercent of TPS and r = TPS - C/W, a window
// of W seconds carries at most C + (TPS - C/W)*W = TPS*W — exactly Vi's "the
// total over 30 s stays within TPS x 30" — while one second carries at most
// C + r < TPS*(1+BurstPercent/100), within its +20%. With no burst, C is one
// request and r = TPS - 1, so no second ever exceeds TPS.
type tokenBucket struct {
	mu       sync.Mutex
	rate     float64 // tokens per second
	capacity float64
	tokens   float64
	last     time.Time
	now      func() time.Time
}

func newTokenBucket(rate RCSRate, now func() time.Time) *tokenBucket {
	tps := float64(rate.TPS)
	window := math.Max(rate.BurstWindow.Seconds(), 1)
	capacity := math.Max(1, tps*float64(rate.BurstPercent)/100)
	refill := tps - capacity/window
	// A bucket refilling at under half its rate would be one whose burst was
	// configured larger than its window can repay (100% over 1 s); half the
	// rate keeps it sending.
	refill = math.Max(refill, tps/2)
	return &tokenBucket{rate: refill, capacity: capacity, tokens: capacity, last: now(), now: now}
}

// reserve takes a token, possibly one not yet minted, and returns how long
// until it is. Reservations queue in arrival order, which is what makes the
// window bound hold under contention.
func (b *tokenBucket) reserve() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens = math.Min(b.capacity, b.tokens+elapsed*b.rate)
		b.last = now
	}
	b.tokens--
	if b.tokens >= 0 {
		return 0
	}
	return time.Duration(-b.tokens / b.rate * float64(time.Second))
}

// unreserve gives back a token whose request never left.
func (b *tokenBucket) unreserve() {
	b.mu.Lock()
	b.tokens = math.Min(b.capacity, b.tokens+1)
	b.mu.Unlock()
}

func (b *tokenBucket) Wait(ctx context.Context) error {
	wait := b.reserve()
	if wait <= 0 {
		if err := ctx.Err(); err != nil {
			b.unreserve()
			return err
		}
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		b.unreserve()
		return ctx.Err()
	}
}
