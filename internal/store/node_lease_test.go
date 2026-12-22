package store_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saeedafri/sms-be/internal/store"
)

func nodeLeaseOperatorPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	pool, err := store.OpenOperatorPool(ctx, url)
	if err != nil {
		t.Fatalf("open operator pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// cleanupNodeLease removes the test's own row. The code never deletes one (the
// fencing token must keep rising) and sms_app has no DELETE on the table, so
// this goes through the admin URL, as an operator, when the suite has one.
func cleanupNodeLease(t *testing.T, name string) {
	t.Cleanup(func() {
		admin := os.Getenv("TEST_DATABASE_ADMIN_URL")
		if admin == "" {
			return
		}
		ctx := context.Background()
		p, err := pgxpool.New(ctx, admin)
		if err != nil {
			return
		}
		defer p.Close()
		tx, err := p.Begin(ctx)
		if err != nil {
			return
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `SELECT set_config('app.operator', 'on', true)`); err != nil {
			return
		}
		if _, err := tx.Exec(ctx, `DELETE FROM node_leases WHERE name = $1`, name); err != nil {
			return
		}
		_ = tx.Commit(ctx)
	})
}

// One holder per lease name, a rising fencing token on every change of hands,
// no way back in for a holder that lost it, and a clean release that lets the
// next process in at once. Runs against the test database (make test);
// skipped without one.
func TestNodeLeaseHasOneHolderAndFencesTheOldOne(t *testing.T) {
	ctx := context.Background()
	pool := nodeLeaseOperatorPool(t, ctx)
	name := "test-" + uuid.NewString()[:8]
	cleanupNodeLease(t, name)

	first, second := uuid.New(), uuid.New()
	a, err := store.AcquireNodeLease(ctx, pool, name, "node-a", first, time.Minute)
	if err != nil || a.Fencing != 1 || a.Holder != "node-a" || a.Instance != first {
		t.Fatalf("first acquire: %+v %v", a, err)
	}
	if !a.ExpiresAt.After(time.Now().Add(30 * time.Second)) {
		t.Errorf("expires at %s, want about a minute from now", a.ExpiresAt)
	}

	// A second process, even one claiming the same NODE_ID, is refused while
	// the lease is live, and told who holds it.
	held, err := store.AcquireNodeLease(ctx, pool, name, "node-a", second, time.Minute)
	if !errors.Is(err, store.ErrNodeLeaseHeld) {
		t.Fatalf("second process took a live lease: %+v %v", held, err)
	}
	if held.Holder != "node-a" || held.Instance != first || held.Fencing != 1 {
		t.Errorf("held error reports %+v, want the live holder", held)
	}
	// The holder itself does not re-enter either: one acquisition per process.
	if _, err := store.AcquireNodeLease(ctx, pool, name, "node-a", first, time.Minute); !errors.Is(err, store.ErrNodeLeaseHeld) {
		t.Fatalf("re-acquire of a live lease: %v", err)
	}

	renewed, err := store.RenewNodeLease(ctx, pool, a, time.Minute)
	if err != nil || renewed.Fencing != 1 || renewed.ExpiresAt.Before(a.ExpiresAt) {
		t.Fatalf("holder renewing: %+v %v", renewed, err)
	}

	// node-a stops renewing and its lease runs out (simulated).
	if _, err := pool.Exec(ctx, `UPDATE node_leases SET expires_at = now() - interval '1 second' WHERE name = $1`, name); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RenewNodeLease(ctx, pool, a, time.Minute); !errors.Is(err, store.ErrNodeLeaseLost) {
		t.Fatalf("renewal of an expired lease: %v, want lost", err)
	}
	b, err := store.AcquireNodeLease(ctx, pool, name, "node-b", second, time.Minute)
	if err != nil || b.Fencing != 2 || b.Holder != "node-b" || b.Instance != second {
		t.Fatalf("takeover after expiry: %+v %v, want node-b at fencing 2", b, err)
	}
	if _, err := store.RenewNodeLease(ctx, pool, a, time.Minute); !errors.Is(err, store.ErrNodeLeaseLost) {
		t.Fatalf("old holder renewed a lease it lost: %v", err)
	}
	// Releasing a lease already lost changes nothing.
	if err := store.ReleaseNodeLease(ctx, pool, a); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RenewNodeLease(ctx, pool, b, time.Minute); err != nil {
		t.Fatalf("new holder renewing after the old one released: %v", err)
	}

	// A clean release lets the next process in without waiting out the TTL,
	// and the fencing token keeps rising.
	if err := store.ReleaseNodeLease(ctx, pool, b); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RenewNodeLease(ctx, pool, b, time.Minute); !errors.Is(err, store.ErrNodeLeaseLost) {
		t.Fatalf("renewal after release: %v, want lost", err)
	}
	c, err := store.AcquireNodeLease(ctx, pool, name, "node-c", uuid.New(), time.Minute)
	if err != nil || c.Fencing != 3 {
		t.Fatalf("acquire after release: %+v %v, want fencing 3", c, err)
	}
}

// Two processes racing for a free lease: exactly one wins.
func TestNodeLeaseRaceHasOneWinner(t *testing.T) {
	ctx := context.Background()
	pool := nodeLeaseOperatorPool(t, ctx)
	name := "race-" + uuid.NewString()[:8]
	cleanupNodeLease(t, name)
	const racers = 8
	results := make(chan error, racers)
	for range racers {
		go func() {
			_, err := store.AcquireNodeLease(ctx, pool, name, "node", uuid.New(), time.Minute)
			results <- err
		}()
	}
	won := 0
	for range racers {
		err := <-results
		switch {
		case err == nil:
			won++
		case !errors.Is(err, store.ErrNodeLeaseHeld):
			t.Errorf("racer: %v", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d processes acquired one lease, want exactly 1", won)
	}
}

// The table is the operator pool's alone: a tenant connection sees nothing.
func TestNodeLeaseIsInvisibleToTenants(t *testing.T) {
	ctx := context.Background()
	operator := nodeLeaseOperatorPool(t, ctx)
	tenant := appPool(t, ctx)
	name := "rls-" + uuid.NewString()[:8]
	cleanupNodeLease(t, name)
	if _, err := store.AcquireNodeLease(ctx, operator, name, "node", uuid.New(), time.Minute); err != nil {
		t.Fatal(err)
	}
	var seen int
	if err := tenant.QueryRow(ctx, `SELECT count(*) FROM node_leases WHERE name = $1`, name).Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if seen != 0 {
		t.Fatalf("tenant pool saw %d node lease rows", seen)
	}
}

// A holder whose renewals could not reach Postgres for longer than the TTL:
// the lost renewal reports the row, which is still its own, and the lease is
// taken back with the next fencing token. Once another process has held the
// lease, even if it let it expire again, taking it back is refused.
func TestNodeLeaseReacquireAfterAnOutage(t *testing.T) {
	ctx := context.Background()
	pool := nodeLeaseOperatorPool(t, ctx)
	name := "reacquire-" + uuid.NewString()[:8]
	cleanupNodeLease(t, name)
	expire := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE node_leases SET expires_at = now() - interval '1 second' WHERE name = $1`, name); err != nil {
			t.Fatal(err)
		}
	}

	a, err := store.AcquireNodeLease(ctx, pool, name, "node-a", uuid.New(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	expire()
	current, err := store.RenewNodeLease(ctx, pool, a, time.Minute)
	if !errors.Is(err, store.ErrNodeLeaseLost) || current.Instance != a.Instance || current.Fencing != a.Fencing {
		t.Fatalf("renewal of its own expired lease: %+v %v, want lost with its own row", current, err)
	}
	again, err := store.ReacquireNodeLease(ctx, pool, a, time.Minute)
	if err != nil || again.Instance != a.Instance || again.Fencing != a.Fencing+1 || !again.ExpiresAt.After(time.Now()) {
		t.Fatalf("re-acquire: %+v %v, want its own lease at the next fencing token", again, err)
	}
	if _, err := store.RenewNodeLease(ctx, pool, again, time.Minute); err != nil {
		t.Fatalf("renewing the re-acquired lease: %v", err)
	}
	// The old fencing token is fenced out.
	if _, err := store.ReacquireNodeLease(ctx, pool, a, time.Minute); !errors.Is(err, store.ErrNodeLeaseLost) {
		t.Fatalf("re-acquire at a stale fencing token: %v", err)
	}

	// Another process takes it after it expires, then lets it expire too.
	expire()
	b, err := store.AcquireNodeLease(ctx, pool, name, "node-b", uuid.New(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	expire()
	current, err = store.ReacquireNodeLease(ctx, pool, again, time.Minute)
	if !errors.Is(err, store.ErrNodeLeaseLost) || current.Instance != b.Instance {
		t.Fatalf("re-acquire after another process held it: %+v %v, want lost with node-b's row", current, err)
	}
}
