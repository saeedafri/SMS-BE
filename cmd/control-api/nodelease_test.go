package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

// fakeClock moves only when the code under test sleeps, or a fake call says
// it took time. With cancel set, it ends the context once it reaches at.
type fakeClock struct {
	t      time.Time
	slept  []time.Duration
	cancel func()
	at     time.Time
}

func newFakeClock() *fakeClock { return &fakeClock{t: time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)} }

func (c *fakeClock) clock() leaseClock {
	return leaseClock{
		now: func() time.Time { return c.t },
		sleep: func(ctx context.Context, d time.Duration) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			c.slept = append(c.slept, d)
			c.t = c.t.Add(d)
			if c.cancel != nil && !c.t.Before(c.at) {
				c.cancel()
			}
			return ctx.Err()
		},
	}
}

// stopAfter ends the returned context once the fake clock reaches d from now.
func (c *fakeClock) stopAfter(d time.Duration) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel, c.at = cancel, c.t.Add(d)
	return ctx
}

// step is one scripted answer: an error, and the row a lost answer carries.
type step struct {
	err     error
	current store.NodeLease
}

// scriptedLeases answers each call with the next scripted step; past the end
// of a script every call succeeds.
type scriptedLeases struct {
	clock      *fakeClock
	acquires   []error
	renews     []step
	reacquires []step
	latency    time.Duration // how long each renewal takes
	acquired   int
	renewed    int
	reacquired int
	seen       []int64 // fencing tokens renewals were made with
}

var errDBDown = errors.New("dial tcp: connection refused")

var (
	us      = uuid.MustParse("00000000-0000-0000-0000-00000000000a")
	them    = uuid.MustParse("00000000-0000-0000-0000-00000000000b")
	ourOwn  = store.NodeLease{Name: "control-api", Holder: "this-node", Instance: us, Fencing: 5}
	timing  = nodeLeaseTiming{TTL: 15 * time.Second, Wait: 90 * time.Second, Retry: 2 * time.Second}
	theirs  = store.NodeLease{Name: "control-api", Holder: "other-node", Instance: them, Fencing: 6}
	expired = ourOwn // our row, run out while Postgres was unreachable
)

func (s *scriptedLeases) Acquire(context.Context) (store.NodeLease, error) {
	i := s.acquired
	s.acquired++
	if i < len(s.acquires) && s.acquires[i] != nil {
		return store.NodeLease{Name: "control-api", Holder: "old-node", Fencing: 4,
			ExpiresAt: s.clock.t.Add(10 * time.Second)}, s.acquires[i]
	}
	return ourOwn, nil
}

func (s *scriptedLeases) Renew(_ context.Context, lease store.NodeLease) (store.NodeLease, error) {
	i := s.renewed
	s.renewed++
	s.seen = append(s.seen, lease.Fencing)
	s.clock.t = s.clock.t.Add(s.latency)
	if i < len(s.renews) && s.renews[i].err != nil {
		return s.renews[i].current, s.renews[i].err
	}
	return lease, nil
}

func (s *scriptedLeases) Reacquire(_ context.Context, lease store.NodeLease) (store.NodeLease, error) {
	i := s.reacquired
	s.reacquired++
	if i < len(s.reacquires) && s.reacquires[i].err != nil {
		return s.reacquires[i].current, s.reacquires[i].err
	}
	lease.Fencing++
	return lease, nil
}

func (s *scriptedLeases) Release(context.Context, store.NodeLease) error { return nil }

func failing(n int) []step {
	steps := make([]step, n)
	for i := range steps {
		steps[i] = step{err: errDBDown}
	}
	return steps
}

// countingHandler counts log lines by level.
type countingHandler struct{ warn, err atomic.Int32 }

func (h *countingHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *countingHandler) Handle(_ context.Context, r slog.Record) error {
	switch {
	case r.Level >= slog.LevelError:
		h.err.Add(1)
	case r.Level >= slog.LevelWarn:
		h.warn.Add(1)
	}
	return nil
}
func (h *countingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *countingHandler) WithGroup(string) slog.Handler      { return h }

// --- boot ---

func TestNodeLeaseIsTakenAtOnceWhenFree(t *testing.T) {
	clock := newFakeClock()
	leases := &scriptedLeases{clock: clock}
	lease, err := acquireNodeLease(context.Background(), leases, timing, clock.clock(), quiet())
	if err != nil || lease.Fencing != 5 {
		t.Fatalf("acquire: %+v %v", lease, err)
	}
	if len(clock.slept) != 0 {
		t.Errorf("waited %v for a free lease", clock.slept)
	}
}

// A deploy recreates the container: the old process may still be draining
// when the new one boots. The new one waits for it, every Retry, and takes
// the lease once it is let go.
func TestNodeLeaseWaitsForTheOldProcessToLetGo(t *testing.T) {
	clock := newFakeClock()
	leases := &scriptedLeases{clock: clock,
		acquires: []error{store.ErrNodeLeaseHeld, store.ErrNodeLeaseHeld, errDBDown, store.ErrNodeLeaseHeld}}
	lease, err := acquireNodeLease(context.Background(), leases, timing, clock.clock(), quiet())
	if err != nil || lease.Holder != "this-node" {
		t.Fatalf("acquire: %+v %v", lease, err)
	}
	if leases.acquired != 5 {
		t.Errorf("%d attempts, want 5", leases.acquired)
	}
	for _, d := range clock.slept {
		if d != timing.Retry {
			t.Errorf("slept %s between attempts, want %s", d, timing.Retry)
		}
	}
}

// A live holder that never lets go: give up once the wait is spent, and say
// who holds it and why two full nodes are refused.
func TestNodeLeaseGivesUpOnALiveHolder(t *testing.T) {
	clock := newFakeClock()
	held := make([]error, 1000)
	for i := range held {
		held[i] = store.ErrNodeLeaseHeld
	}
	leases := &scriptedLeases{clock: clock, acquires: held}
	start := clock.t
	_, err := acquireNodeLease(context.Background(), leases, timing, clock.clock(), quiet())
	if !errors.Is(err, store.ErrNodeLeaseHeld) {
		t.Fatalf("err %v, want held", err)
	}
	for _, want := range []string{"old-node", "twice"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
	if waited := clock.t.Sub(start); waited > timing.Wait || waited < timing.Wait-timing.Retry {
		t.Errorf("waited %s, want about %s", waited, timing.Wait)
	}
}

func TestNodeLeaseWaitStopsOnShutdown(t *testing.T) {
	clock := newFakeClock()
	ctx := clock.stopAfter(4 * time.Second)
	leases := &scriptedLeases{clock: clock, acquires: []error{store.ErrNodeLeaseHeld, store.ErrNodeLeaseHeld,
		store.ErrNodeLeaseHeld, store.ErrNodeLeaseHeld}}
	if _, err := acquireNodeLease(ctx, leases, timing, clock.clock(), quiet()); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v, want the shutdown", err)
	}
}

// --- keeping ---

// Renewed every TTL/3 for as long as the process runs; a stop is not a loss.
func TestNodeLeaseIsRenewedEveryThirdOfItsTTL(t *testing.T) {
	clock := newFakeClock()
	leases := &scriptedLeases{clock: clock}
	if _, err := keepNodeLease(clock.stopAfter(time.Minute), leases, ourOwn, timing, clock.clock(), quiet()); err != nil {
		t.Fatalf("keep: %v", err)
	}
	if leases.renewed < 11 || leases.renewed > 12 {
		t.Errorf("%d renewals in a minute, want one every 5 s", leases.renewed)
	}
	for _, d := range clock.slept {
		if d != timing.TTL/3 {
			t.Errorf("slept %s between renewals, want %s", d, timing.TTL/3)
		}
	}
}

// Postgres down for a minute, four times the TTL, whether it refuses at once
// or hangs: the process carries on, warns once, backs off 1 s, 2 s, 4 s, then
// every 5 s, and never stops.
func TestNodeLeaseOutageNeverStopsTheProcess(t *testing.T) {
	for name, latency := range map[string]time.Duration{"refused at once": 0, "hanging": 5 * time.Second} {
		t.Run(name, func(t *testing.T) {
			clock := newFakeClock()
			logs := &countingHandler{}
			leases := &scriptedLeases{clock: clock, renews: failing(1000), latency: latency}
			_, err := keepNodeLease(clock.stopAfter(time.Minute), leases, ourOwn, timing, clock.clock(), slog.New(logs))
			if err != nil {
				t.Fatalf("an outage stopped the process: %v", err)
			}
			if logs.warn.Load() != 1 || logs.err.Load() != 0 {
				t.Errorf("logged %d warnings and %d errors, want one warning", logs.warn.Load(), logs.err.Load())
			}
			want := []time.Duration{5 * time.Second, time.Second, 2 * time.Second, 4 * time.Second, 5 * time.Second, 5 * time.Second}
			for i, d := range want {
				if i < len(clock.slept) && clock.slept[i] != d {
					t.Errorf("wait %d was %s, want %s (all: %v)", i, clock.slept[i], d, clock.slept)
				}
			}
		})
	}
}

// Postgres back after longer than the TTL, and nobody took the lease: the row
// still shows this instance at its fencing token. It is re-acquired with a new
// token and renewals go on with that one.
func TestNodeLeaseOutageLongerThanTheTTLThenOursAgain(t *testing.T) {
	clock := newFakeClock()
	logs := &countingHandler{}
	renews := append(failing(8), step{err: store.ErrNodeLeaseLost, current: expired})
	leases := &scriptedLeases{clock: clock, renews: renews}
	last, err := keepNodeLease(clock.stopAfter(2*time.Minute), leases, ourOwn, timing, clock.clock(), slog.New(logs))
	if err != nil {
		t.Fatalf("recovery with the lease still ours stopped the process: %v", err)
	}
	if leases.reacquired != 1 || last.Fencing != 6 {
		t.Fatalf("reacquired %d times, last fencing %d; want once, at 6", leases.reacquired, last.Fencing)
	}
	if got := leases.seen[len(leases.seen)-1]; got != 6 {
		t.Errorf("renewing with fencing %d after re-acquiring, want 6", got)
	}
	if logs.err.Load() != 0 {
		t.Errorf("%d errors logged", logs.err.Load())
	}
}

// The same with no row at all (someone cleared the table): taken back.
func TestNodeLeaseOutageThenNoRowIsTakenBack(t *testing.T) {
	clock := newFakeClock()
	leases := &scriptedLeases{clock: clock, renews: append(failing(5), step{err: store.ErrNodeLeaseLost})}
	if _, err := keepNodeLease(clock.stopAfter(time.Minute), leases, ourOwn, timing, clock.clock(), quiet()); err != nil {
		t.Fatalf("free lease after an outage stopped the process: %v", err)
	}
	if leases.reacquired != 1 {
		t.Errorf("reacquired %d times, want 1", leases.reacquired)
	}
}

// The re-acquire itself can fail without an answer: still not a loss, and it
// is tried again on the next renewal.
func TestNodeLeaseReacquireRetriesThroughAnOutage(t *testing.T) {
	clock := newFakeClock()
	lost := step{err: store.ErrNodeLeaseLost, current: expired}
	leases := &scriptedLeases{clock: clock, renews: []step{lost, lost}, reacquires: failing(1)}
	last, err := keepNodeLease(clock.stopAfter(time.Minute), leases, ourOwn, timing, clock.clock(), quiet())
	if err != nil || leases.reacquired != 2 || last.Fencing != 6 {
		t.Fatalf("keep: %v, reacquired %d, fencing %d", err, leases.reacquired, last.Fencing)
	}
}

// The true loss: Postgres answers and another instance holds the lease, or
// held it while this one was cut off (the fencing token moved). Stop.
func TestNodeLeaseTakenByAnotherProcessStops(t *testing.T) {
	cases := map[string]struct {
		renews     []step
		reacquires []step
	}{
		"another holder, no outage": {renews: []step{{}, {err: store.ErrNodeLeaseLost, current: theirs}}},
		"another holder after an outage": {
			renews: append(failing(10), step{err: store.ErrNodeLeaseLost, current: theirs})},
		"another held it and let it expire": {renews: []step{{err: store.ErrNodeLeaseLost,
			current: store.NodeLease{Name: "control-api", Holder: "other-node", Instance: them, Fencing: 6}}}},
		"same instance, fencing moved": {renews: []step{{err: store.ErrNodeLeaseLost,
			current: store.NodeLease{Name: "control-api", Holder: "this-node", Instance: us, Fencing: 7}}}},
		"taken between renew and re-acquire": {
			renews:     []step{{err: store.ErrNodeLeaseLost, current: expired}},
			reacquires: []step{{err: store.ErrNodeLeaseLost, current: theirs}}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			clock := newFakeClock()
			leases := &scriptedLeases{clock: clock, renews: c.renews, reacquires: c.reacquires}
			_, err := keepNodeLease(clock.stopAfter(time.Hour), leases, ourOwn, timing, clock.clock(), quiet())
			if !errors.Is(err, store.ErrNodeLeaseLost) {
				t.Fatalf("err %v, want lost", err)
			}
		})
	}
}

// Errors and successes alternating for ten minutes: the process carries on,
// the backoff starts again from 1 s after each recovery, and there is one
// warning per outage, not one per failure.
func TestNodeLeaseFlappingErrorsAreRiddenOut(t *testing.T) {
	clock := newFakeClock()
	logs := &countingHandler{}
	var renews []step
	for range 40 {
		renews = append(renews, step{err: errDBDown}, step{err: errDBDown}, step{})
	}
	leases := &scriptedLeases{clock: clock, renews: renews}
	if _, err := keepNodeLease(clock.stopAfter(10*time.Minute), leases, ourOwn, timing, clock.clock(), slog.New(logs)); err != nil {
		t.Fatalf("flapping stopped the process: %v", err)
	}
	if logs.err.Load() != 0 {
		t.Errorf("%d errors logged", logs.err.Load())
	}
	// Each outage-and-recovery takes 8 s, so all 40 fit in the ten minutes.
	if leases.renewed < len(renews) {
		t.Fatalf("only %d of %d scripted renewals ran", leases.renewed, len(renews))
	}
	if w := logs.warn.Load(); w != 40 {
		t.Errorf("%d warnings for 40 outages, want one each", w)
	}
	if clock.slept[1] != time.Second || clock.slept[2] != 2*time.Second || clock.slept[3] != 5*time.Second ||
		clock.slept[4] != time.Second {
		t.Errorf("waits %v, want 5s 1s 2s 5s 1s ...", clock.slept[:6])
	}
}

func TestNodeLeaseBackoff(t *testing.T) {
	every := 5 * time.Second
	for n, want := range map[int]time.Duration{1: time.Second, 2: 2 * time.Second, 3: 4 * time.Second,
		4: 5 * time.Second, 50: 5 * time.Second} {
		if got := renewBackoff(n, every); got != want {
			t.Errorf("after %d failures: %s, want %s", n, got, want)
		}
	}
	if got := renewBackoff(3, 2*time.Second); got != 2*time.Second {
		t.Errorf("backoff above the renewal interval: %s", got)
	}
}
