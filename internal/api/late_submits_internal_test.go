package api

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/saeedafri/sms-be/internal/connector"
)

// review-sendpath-money finding 1: with ClickHouse unreachable the sending
// service is nil, and applying a late outcome through it dereferenced nil in a
// goroutine with no recover — the whole control-api died. It must come back
// as an error the loop retries, not a panic.
func TestALateOutcomeWithoutClickHouseIsRetriedNotACrash(t *testing.T) {
	s := &Server{Connector: connector.NewSandbox(0)} // no ClickHouse configured
	err := s.applyLateBatch(context.Background(), []connector.LateSubmit{{MessageID: "m1", Accepted: true}})
	if !errors.Is(err, errLateRetry) {
		t.Fatalf("err = %v, want errLateRetry", err)
	}
	if !errors.Is(err, errClickHouseUnavailable) {
		t.Errorf("err = %v, want it to name ClickHouse", err)
	}
}

func TestLateRetryDelayBacksOffToACap(t *testing.T) {
	if got := lateRetryDelay(1); got != 200*time.Millisecond {
		t.Errorf("first delay %v, want 200ms", got)
	}
	if got := lateRetryDelay(3); got != 800*time.Millisecond {
		t.Errorf("third delay %v, want 800ms", got)
	}
	if got := lateRetryDelay(100); got != 30*time.Second {
		t.Errorf("delay after many attempts %v, want the 30s cap", got)
	}
}

// fakeLateApply records what was applied and fails as told.
type fakeLateApply struct {
	mu      sync.Mutex
	applied map[string]int
	calls   int
	fail    func(call int, batch []connector.LateSubmit) error
}

func (f *fakeLateApply) apply(ctx context.Context, batch []connector.LateSubmit) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.fail != nil {
		if err := f.fail(f.calls, batch); err != nil {
			return err
		}
	}
	if f.applied == nil {
		f.applied = map[string]int{}
	}
	for _, late := range batch {
		f.applied[late.MessageID]++
	}
	return nil
}

func (f *fakeLateApply) count(id string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.applied[id]
}

func testApplier(f *fakeLateApply) *lateApplier {
	a := newLateApplier(f.apply, nil)
	a.wait, a.batch = time.Millisecond, 10
	a.delay = func(int) time.Duration { return time.Millisecond }
	a.start()
	return a
}

func lateIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("m%03d", i)
	}
	return ids
}

// Finding 2: a batch that fails — ClickHouse read, Postgres, the writer — was
// dropped after one log line. It is retried until it lands, and each outcome is
// marked done in the receipt log once, only after it is applied.
func TestAFailedLateBatchIsRetriedNotDropped(t *testing.T) {
	f := &fakeLateApply{fail: func(call int, _ []connector.LateSubmit) error {
		if call <= 4 {
			return errors.New("clickhouse: read timeout")
		}
		return nil
	}}
	a := testApplier(f)
	var marked sync.Map
	ids := lateIDs(25)
	for _, id := range ids {
		a.offer(lateItem{late: connector.LateSubmit{MessageID: id, Accepted: true},
			applied: func() {
				n, _ := marked.LoadOrStore(id, new(int))
				*(n.(*int))++
			}})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a.drain(ctx)
	for _, id := range ids {
		if got := f.count(id); got != 1 {
			t.Errorf("%s applied %d times, want 1", id, got)
		}
		n, ok := marked.Load(id)
		if !ok || *(n.(*int)) != 1 {
			t.Errorf("%s not marked done exactly once in the log", id)
		}
	}
}

// One outcome that fails every batch it is in must not hold the others back:
// after a few failures it is retried on its own.
func TestALateOutcomeThatKeepsFailingIsIsolated(t *testing.T) {
	f := &fakeLateApply{fail: func(_ int, batch []connector.LateSubmit) error {
		for _, late := range batch {
			if late.MessageID == "poison" {
				return errors.New("store: release holds: something only this tenant hits")
			}
		}
		return nil
	}}
	a := testApplier(f)
	a.offer(lateItem{late: connector.LateSubmit{MessageID: "poison"}})
	ids := lateIDs(30)
	for _, id := range ids {
		a.offer(lateItem{late: connector.LateSubmit{MessageID: id}})
	}
	deadline := time.Now().Add(5 * time.Second)
	for _, id := range ids {
		for f.count(id) == 0 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if f.count(id) != 1 {
			t.Fatalf("%s applied %d times behind a failing outcome, want 1", id, f.count(id))
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	a.drain(ctx) // the poison one is still failing: drain gives up at the deadline
}

// Shutdown drains what is queued, and gives up at its deadline without marking
// an unapplied outcome done — the receipt log keeps it for the next process.
func TestShutdownDrainIsBoundedAndKeepsWhatItCannotApply(t *testing.T) {
	f := &fakeLateApply{fail: func(int, []connector.LateSubmit) error {
		return errLateRetry // ClickHouse never comes back
	}}
	a := testApplier(f)
	marked := 0
	var mu sync.Mutex
	for _, id := range lateIDs(5) {
		a.offer(lateItem{late: connector.LateSubmit{MessageID: id},
			applied: func() { mu.Lock(); marked++; mu.Unlock() }})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	a.drain(ctx)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("drain took %v past a 100ms deadline", took)
	}
	mu.Lock()
	defer mu.Unlock()
	if marked != 0 {
		t.Errorf("%d unapplied outcomes marked done; they would never be replayed", marked)
	}
	// An outcome arriving after shutdown neither blocks nor panics.
	done := make(chan struct{})
	go func() { a.offer(lateItem{late: connector.LateSubmit{MessageID: "after"}}); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("offer after shutdown blocked")
	}
}

// A panic while applying is recovered into a retry, not a crash.
func TestAPanickingLateApplyIsRecovered(t *testing.T) {
	calls := 0
	a := newLateApplier(func(ctx context.Context, batch []connector.LateSubmit) error {
		return recoverLate(func() error {
			calls++
			if calls == 1 {
				var service *Server
				_ = service.Logger // nil dereference, as finding 1 did
			}
			return nil
		})
	}, nil)
	a.delay = func(int) time.Duration { return time.Millisecond }
	a.start()
	a.offer(lateItem{late: connector.LateSubmit{MessageID: "m"}})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	a.drain(ctx)
	if calls != 2 {
		t.Errorf("apply called %d times, want a panic then a retry", calls)
	}
}
