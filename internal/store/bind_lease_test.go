package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

// One owner per connection, a rising epoch on every change of hands, and a
// lost lease that cannot be renewed. Runs against the test database
// (make test); skipped without one.
func TestBindLeaseHasOneOwnerAndFencesTheOldOne(t *testing.T) {
	ctx := context.Background()
	pool := appPool(t, ctx)
	var connection uuid.UUID
	err := pool.QueryRow(ctx, `
		INSERT INTO connections (label, carrier, environment, host, port, system_id, bind_type, max_tps)
		VALUES ('lease test', 'TEST', 'test', 'smsc.invalid', 2775, $1, 'transceiver', 10)
		RETURNING id`, "lease-"+uuid.NewString()[:8]).Scan(&connection)
	if err != nil {
		t.Fatalf("connection: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM connections WHERE id = $1`, connection) })

	a, err := store.AcquireBindLease(ctx, pool, connection, "node-a", time.Minute)
	if err != nil || a.Epoch != 1 || a.Owner != "node-a" {
		t.Fatalf("first acquire: %+v %v", a, err)
	}
	if again, err := store.AcquireBindLease(ctx, pool, connection, "node-a", time.Minute); err != nil || again.Epoch != 1 {
		t.Fatalf("owner re-acquiring its live lease: %+v %v, want epoch 1 kept", again, err)
	}
	if _, err := store.AcquireBindLease(ctx, pool, connection, "node-b", time.Minute); !errors.Is(err, store.ErrLeaseHeld) {
		t.Fatalf("second node took a live lease: %v", err)
	}

	// node-a's lease runs out (simulated: expiry moved into the past).
	if _, err := pool.Exec(ctx, `UPDATE bind_leases SET expires_at = now() - interval '1 second' WHERE connection_id = $1`, connection); err != nil {
		t.Fatal(err)
	}
	b, err := store.AcquireBindLease(ctx, pool, connection, "node-b", time.Minute)
	if err != nil || b.Epoch != 2 || b.Owner != "node-b" {
		t.Fatalf("takeover after expiry: %+v %v, want node-b at epoch 2", b, err)
	}
	if _, err := store.RenewBindLease(ctx, pool, a, time.Minute); !errors.Is(err, store.ErrLeaseLost) {
		t.Fatalf("old owner renewed a lease it lost: %v", err)
	}
	if _, err := store.RenewBindLease(ctx, pool, b, time.Minute); err != nil {
		t.Fatalf("owner renewing: %v", err)
	}

	// A clean release lets the next node in at once, and the epoch keeps rising.
	if err := store.ReleaseBindLease(ctx, pool, b); err != nil {
		t.Fatal(err)
	}
	c, err := store.AcquireBindLease(ctx, pool, connection, "node-a", time.Minute)
	if err != nil || c.Epoch != 3 {
		t.Fatalf("acquire after release: %+v %v, want epoch 3", c, err)
	}
}
