package connector

import (
	"context"
	"math"
	"sync"
	"time"
)

// An account's requests in flight are bounded by what its contract can use:
// TPS x round-trip time, with headroom. Fewer and the account cannot reach its
// TPS; many more only queue at the carrier or earn 429s.
//
// This replaces the fixed 8 workers per Submit (connector.go submitEach),
// which capped one campaign at ~107 msg/s whatever the carrier granted and let
// 32 campaigns put 512 requests on an account that allows 40 a second
// (carrier-apis.md §5). The bound is now the ACCOUNT's, shared by every
// campaign and API send on it: one campaign alone can use all of it, and any
// number together cannot exceed it.
var (
	// rcsInitialLatency is the round trip assumed before any is measured:
	// the Jio Postman log shows 38-237 ms (carrier-apis.md §3.1).
	rcsInitialLatency = 150 * time.Millisecond
	// rcsInFlightHeadroom covers latency spread around the average.
	rcsInFlightHeadroom = 1.5
	rcsMinInFlight      = 4
	rcsMaxInFlight      = 2048
	// rcsUnpacedInFlight is the bound for an account with no TPS: what a node
	// had at most before (32 campaigns x 16), so no unpaced deployment gets
	// slower.
	rcsUnpacedInFlight = 512
	// rcsLatencyWeight is the weight of each new round trip in the average.
	rcsLatencyWeight = 0.1
)

// inFlightFor is the in-flight bound for a rate at a measured round trip.
func inFlightFor(rate RCSRate, latency time.Duration) int {
	if rate.TPS <= 0 {
		return rcsUnpacedInFlight
	}
	peak := float64(rate.TPS) * (1 + float64(rate.BurstPercent)/100)
	n := int(math.Ceil(peak * latency.Seconds() * rcsInFlightHeadroom))
	return min(max(n, rcsMinInFlight), rcsMaxInFlight)
}

// slots is a semaphore whose size can change while it is held, served in
// arrival order with priority (OTP) waiters first, as SMPP serves priority
// tokens before bulk (smpp.go exchange).
type slots struct {
	mu       sync.Mutex
	limit    int
	inFlight int
	priority []chan struct{}
	bulk     []chan struct{}
}

func newSlots(limit int) *slots { return &slots{limit: max(limit, 1)} }

func (s *slots) acquire(ctx context.Context, priority bool) error {
	s.mu.Lock()
	if s.inFlight < s.limit && len(s.priority) == 0 && (priority || len(s.bulk) == 0) {
		s.inFlight++
		s.mu.Unlock()
		return nil
	}
	granted := make(chan struct{})
	if priority {
		s.priority = append(s.priority, granted)
	} else {
		s.bulk = append(s.bulk, granted)
	}
	s.mu.Unlock()
	select {
	case <-granted:
		return nil
	case <-ctx.Done():
		s.mu.Lock()
		removed := removeWaiter(&s.priority, granted) || removeWaiter(&s.bulk, granted)
		s.mu.Unlock()
		if !removed {
			// Granted while giving up: the slot is ours, so hand it back.
			s.release()
		}
		return ctx.Err()
	}
}

func removeWaiter(queue *[]chan struct{}, waiter chan struct{}) bool {
	for i, w := range *queue {
		if w == waiter {
			*queue = append((*queue)[:i], (*queue)[i+1:]...)
			return true
		}
	}
	return false
}

func (s *slots) release() {
	s.mu.Lock()
	s.inFlight--
	s.grantLocked()
	s.mu.Unlock()
}

func (s *slots) setLimit(limit int) {
	s.mu.Lock()
	s.limit = max(limit, 1)
	s.grantLocked()
	s.mu.Unlock()
}

func (s *slots) grantLocked() {
	for s.inFlight < s.limit {
		var next chan struct{}
		switch {
		case len(s.priority) > 0:
			next, s.priority = s.priority[0], s.priority[1:]
		case len(s.bulk) > 0:
			next, s.bulk = s.bulk[0], s.bulk[1:]
		default:
			return
		}
		s.inFlight++
		close(next)
	}
}

// snapshot is the bound and the requests in flight now.
func (s *slots) snapshot() (limit, inFlight int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.limit, s.inFlight
}

// latency is an account's average round trip, which sizes its slots.
type latency struct {
	mu      sync.Mutex
	average time.Duration
}

func (l *latency) observe(d time.Duration) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.average == 0 {
		l.average = rcsInitialLatency
	}
	l.average = time.Duration(float64(l.average)*(1-rcsLatencyWeight) + float64(d)*rcsLatencyWeight)
	return l.average
}
