package sending

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

// Profiled 22 Dec 2026 (runs-profile-2026-12-22/ANALYSIS.md §4): the tenant
// hash put 4 of 8 tenants on one of 8 workers and left three idle, so half of
// all sends queued behind one serial chain (~192 ms of ~280 ms latency). These
// pin the replacement: a tenant is bound to one worker while it has sends in
// flight, and a tenant with none in flight takes the least-loaded worker.

// fakeCoalescer is a Coalescer whose batches go to run instead of the send
// pipeline. Nothing in it touches a database.
func fakeCoalescer(run func(batch []*pendingSend)) *Coalescer {
	c := NewCoalescer(func(context.Context) *Service { return nil })
	c.runBatch = func(batch []*pendingSend) {
		run(batch)
		for _, pending := range batch {
			pending.answer(SendResult{}, nil)
		}
	}
	return c
}

func tenants(n int) []uuid.UUID {
	out := make([]uuid.UUID, n)
	for i := range out {
		out[i] = uuid.New()
	}
	return out
}

// As many busy tenants as workers: each has a worker to itself, whatever
// their ids hash to.
func TestBusyTenantsNeverShareAWorkerWhileOneIsFree(t *testing.T) {
	c := NewCoalescer(func(context.Context) *Service { return nil })
	seen := map[int]uuid.UUID{}
	for _, tenant := range tenants(coalesceWorkers) {
		worker := c.bind(tenant)
		if other, taken := seen[worker]; taken {
			t.Fatalf("tenants %s and %s share worker %d while others are free", other, tenant, worker)
		}
		seen[worker] = tenant
	}
	// A tenant that is already bound stays where it is, however loaded.
	for worker, tenant := range seen {
		if again := c.bind(tenant); again != worker {
			t.Fatalf("a bound tenant moved from worker %d to %d", worker, again)
		}
	}
	// Once one tenant's work is done its worker is the free one again.
	for worker, tenant := range seen {
		c.release(tenant, 2)
		if got := c.bind(uuid.New()); got != worker {
			t.Fatalf("a new tenant took worker %d, want the freed worker %d", got, worker)
		}
		break
	}
}

// End to end with up to coalesceWorkers tenants: no batch ever holds two
// tenants, because no worker is ever shared, and the bindings are all gone
// once the work is.
func TestFewTenantsAreNeverBatchedTogether(t *testing.T) {
	var mixed atomic.Int32
	c := fakeCoalescer(func(batch []*pendingSend) {
		for _, pending := range batch[1:] {
			if pending.identity.TenantID != batch[0].identity.TenantID {
				mixed.Add(1)
			}
		}
		time.Sleep(200 * time.Microsecond)
	})
	c.Start()
	defer c.Stop()

	var wait sync.WaitGroup
	for _, tenant := range tenants(coalesceWorkers) {
		for range 16 {
			wait.Add(1)
			go func() {
				defer wait.Done()
				for range 50 {
					if _, err := c.submit(context.Background(), store.Identity{TenantID: tenant}, SendRequest{}); err != nil {
						t.Error(err)
						return
					}
				}
			}()
		}
	}
	wait.Wait()
	if n := mixed.Load(); n != 0 {
		t.Fatalf("%d sends were batched with another tenant's while workers were free", n)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.bound) != 0 {
		t.Fatalf("%d tenants still bound with nothing in flight", len(c.bound))
	}
}

// One tenant's sends are never in two batches at once, and they are processed
// in the order they were admitted, even while their tenant is unbound and
// rebound to other workers between bursts.
func TestATenantsSendsAreSerialAndInOrder(t *testing.T) {
	type tenantState struct {
		active atomic.Int32
		mu     sync.Mutex
		seen   []int
	}
	all := tenants(3 * coalesceWorkers) // more tenants than workers: some share
	states := map[uuid.UUID]*tenantState{}
	for _, tenant := range all {
		states[tenant] = &tenantState{}
	}
	var overlapped atomic.Int32
	c := fakeCoalescer(func(batch []*pendingSend) {
		inBatch := map[uuid.UUID]bool{}
		for _, pending := range batch {
			inBatch[pending.identity.TenantID] = true
		}
		for tenant := range inBatch {
			if states[tenant].active.Add(1) > 1 {
				overlapped.Add(1)
			}
		}
		for _, pending := range batch {
			state := states[pending.identity.TenantID]
			seq, _ := strconv.Atoi(pending.request.Body)
			state.mu.Lock()
			state.seen = append(state.seen, seq)
			state.mu.Unlock()
		}
		time.Sleep(100 * time.Microsecond)
		for tenant := range inBatch {
			states[tenant].active.Add(-1)
		}
	})
	c.Start()
	defer c.Stop()

	const perTenant = 400
	var wait sync.WaitGroup
	for _, tenant := range all {
		wait.Add(1)
		go func() {
			defer wait.Done()
			// Admitted in order from one goroutine, answered in the
			// background, with pauses so the tenant drains and rebinds.
			var answers sync.WaitGroup
			for seq := range perTenant {
				pending := &pendingSend{ctx: context.Background(),
					identity: store.Identity{TenantID: tenant},
					request:  SendRequest{Body: strconv.Itoa(seq)},
					outcome:  make(chan sendOutcome, 1)}
				if err := c.admit(context.Background(), pending); err != nil {
					t.Error(err)
					return
				}
				answers.Add(1)
				go func() { defer answers.Done(); <-pending.outcome }()
				if seq%50 == 49 {
					answers.Wait()
				}
			}
			answers.Wait()
		}()
	}
	wait.Wait()

	if n := overlapped.Load(); n != 0 {
		t.Fatalf("a tenant's sends were in %d concurrent batches", n)
	}
	for tenant, state := range states {
		if len(state.seen) != perTenant {
			t.Fatalf("tenant %s: %d sends processed, want %d", tenant, len(state.seen), perTenant)
		}
		for i, seq := range state.seen {
			if seq != i {
				t.Fatalf("tenant %s: send %d processed in position %d", tenant, seq, i)
			}
		}
	}
}

// A full worker queue still holds its callers back: the send past the bound
// waits and gives up at its deadline with nothing sent. A different tenant is
// not held behind it.
func TestAFullQueueStillPushesBack(t *testing.T) {
	entered, unblock := make(chan struct{}), make(chan struct{})
	var once sync.Once
	c := fakeCoalescer(func([]*pendingSend) {
		once.Do(func() { close(entered) })
		<-unblock
	})
	c.Start()
	defer c.Stop()
	defer close(unblock)

	busy := uuid.New()
	newPending := func(tenant uuid.UUID) *pendingSend {
		return &pendingSend{ctx: context.Background(), identity: store.Identity{TenantID: tenant},
			outcome: make(chan sendOutcome, 1)}
	}
	if err := c.admit(context.Background(), newPending(busy)); err != nil {
		t.Fatal(err)
	}
	<-entered // the worker holds the first send; the queue behind it is empty
	for range coalesceQueueDepth {
		if err := c.admit(context.Background(), newPending(busy)); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	started := time.Now()
	err := c.admit(ctx, newPending(busy))
	if !errors.Is(err, ErrSendAbandoned) {
		t.Fatalf("admit past the bound = %v, want ErrSendAbandoned", err)
	}
	if waited := time.Since(started); waited < 40*time.Millisecond {
		t.Fatalf("admit past the bound returned after %v without waiting", waited)
	}

	other, cancelOther := context.WithTimeout(context.Background(), time.Second)
	defer cancelOther()
	if err := c.admit(other, newPending(uuid.New())); err != nil {
		t.Fatalf("another tenant was held behind the full queue: %v", err)
	}

	c.mu.Lock()
	sends := c.bound[busy].sends
	c.mu.Unlock()
	if want := 1 + coalesceQueueDepth; sends != want {
		t.Fatalf("the refused send is still counted: %d in flight, want %d", sends, want)
	}
}

// benchmarkCoalescer drives 8 tenants as a closed loop of callers, like the
// load test, through a fake pipeline whose batch costs a fixed delay per
// tenant in it: each tenant is its own serial Postgres round trips (template,
// suppression, balances, ledger hold).
func benchmarkCoalescer(b *testing.B, place func(uuid.UUID) int, ids []uuid.UUID) {
	const perTenantCost = 500 * time.Microsecond
	c := fakeCoalescer(func(batch []*pendingSend) {
		seen := map[uuid.UUID]bool{}
		for _, pending := range batch {
			seen[pending.identity.TenantID] = true
		}
		time.Sleep(time.Duration(len(seen)) * perTenantCost)
	})
	c.place = place
	c.Start()
	defer c.Stop()

	const callersPerTenant = 32
	var next atomic.Int64
	var wait sync.WaitGroup
	b.ResetTimer()
	started := time.Now()
	for _, tenant := range ids {
		for range callersPerTenant {
			wait.Add(1)
			go func() {
				defer wait.Done()
				for next.Add(1) <= int64(b.N) {
					if _, err := c.submit(context.Background(), store.Identity{TenantID: tenant}, SendRequest{}); err != nil {
						b.Error(err)
						return
					}
				}
			}()
		}
	}
	wait.Wait()
	b.ReportMetric(float64(b.N)/time.Since(started).Seconds(), "sends/s")
}

// BenchmarkCoalescerEightTenants compares the old placement, reproduced as
// the 22 Dec run's skew (shards {1:1, 3:1, 5:4, 6:1, 7:1}), with the
// least-loaded binding.
//
//	go test ./internal/sending -run '^$' -bench CoalescerEightTenants -benchtime 20000x
func BenchmarkCoalescerEightTenants(b *testing.B) {
	ids := tenants(8)
	skew := map[uuid.UUID]int{ids[0]: 1, ids[1]: 3, ids[2]: 5, ids[3]: 5, ids[4]: 5, ids[5]: 5,
		ids[6]: 6, ids[7]: 7}
	b.Run("hash-skew-4-of-8", func(b *testing.B) {
		benchmarkCoalescer(b, func(tenant uuid.UUID) int { return skew[tenant] }, ids)
	})
	b.Run("least-loaded", func(b *testing.B) {
		benchmarkCoalescer(b, nil, ids)
	})
}
