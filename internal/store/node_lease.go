package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NodeLease is one process's hold on a singleton role, today the one full
// control-api node (db/migrations/00106_node_leases.sql,
// cmd/control-api/nodelease.go).
type NodeLease struct {
	Name string
	// Holder is the NODE_ID, for people reading the row. Instance is the
	// process: a random id per boot, so two processes given the same NODE_ID
	// by mistake cannot both hold the lease.
	Holder   string
	Instance uuid.UUID
	// Fencing rises on every change of hands, so anything stamped with an
	// older value came from a holder that lost it.
	Fencing   int64
	ExpiresAt time.Time
}

// ErrNodeLeaseHeld is a lease another process holds and has not let expire.
// AcquireNodeLease returns the live holder's row alongside it.
var ErrNodeLeaseHeld = errors.New("store: node lease held by another process")

// ErrNodeLeaseLost is a renewal for a lease that expired or changed hands. The
// caller must stop acting as the holder at once.
var ErrNodeLeaseLost = errors.New("store: node lease lost")

// AcquireNodeLease takes the named lease for this process if nobody holds it
// or the last holder let it expire; the fencing token rises on every take.
// Unlike a bind lease, a live lease is never re-entered, not even by the same
// holder and instance: one acquisition per process, kept by renewal.
//
// Expiry is judged by the database's clock alone, so nodes with drifting
// clocks still agree on who holds it. Two processes racing on a free lease
// meet on the row lock: the loser re-checks the row the winner wrote, finds it
// live and gets ErrNodeLeaseHeld.
//
// pool must be the operator pool (the table is operator-only under RLS).
func AcquireNodeLease(ctx context.Context, pool *pgxpool.Pool, name, holder string,
	instance uuid.UUID, ttl time.Duration) (NodeLease, error) {
	lease, err := scanNodeLease(pool.QueryRow(ctx, `
		INSERT INTO node_leases (name, holder, instance, fencing, expires_at)
		VALUES ($1, $2, $3, 1, now() + make_interval(secs => $4))
		ON CONFLICT (name) DO UPDATE SET
			holder      = EXCLUDED.holder,
			instance    = EXCLUDED.instance,
			fencing     = node_leases.fencing + 1,
			acquired_at = now(),
			renewed_at  = now(),
			expires_at  = EXCLUDED.expires_at
		WHERE node_leases.expires_at <= now()
		RETURNING name, holder, instance, fencing, expires_at`,
		name, holder, instance, ttl.Seconds()))
	if errors.Is(err, pgx.ErrNoRows) {
		// Who holds it, for the waiting process's log. A failed read here
		// changes nothing: the lease is held either way.
		current, _ := scanNodeLease(pool.QueryRow(ctx, `
			SELECT name, holder, instance, fencing, expires_at FROM node_leases WHERE name = $1`, name))
		return current, ErrNodeLeaseHeld
	}
	if err != nil {
		return NodeLease{}, fmt.Errorf("store: acquire node lease: %w", err)
	}
	return lease, nil
}

// RenewNodeLease extends a lease this process still holds at its fencing
// token, judged live by the database's clock. ErrNodeLeaseLost means it
// expired first or another process took it; the row as it now stands comes
// with it (zero if there is none).
func RenewNodeLease(ctx context.Context, pool *pgxpool.Pool, lease NodeLease, ttl time.Duration) (NodeLease, error) {
	renewed, err := scanNodeLease(pool.QueryRow(ctx, `
		UPDATE node_leases
		   SET renewed_at = now(), expires_at = now() + make_interval(secs => $4)
		 WHERE name = $1 AND instance = $2 AND fencing = $3 AND expires_at > now()
		RETURNING name, holder, instance, fencing, expires_at`,
		lease.Name, lease.Instance, lease.Fencing, ttl.Seconds()))
	if errors.Is(err, pgx.ErrNoRows) {
		return currentNodeLease(ctx, pool, lease.Name)
	}
	if err != nil {
		return NodeLease{}, fmt.Errorf("store: renew node lease: %w", err)
	}
	return renewed, nil
}

// ReacquireNodeLease takes the lease back after it expired unrenewed, but
// only if nobody took it meanwhile: the row still names this instance at the
// same fencing token (or there is no row). It gets the next fencing token. A
// row anyone else has held since is ErrNodeLeaseLost, with that row.
//
// For a holder whose renewals could not reach Postgres for longer than the
// TTL: the lease ran out, but no other process could take it either.
func ReacquireNodeLease(ctx context.Context, pool *pgxpool.Pool, lease NodeLease, ttl time.Duration) (NodeLease, error) {
	again, err := scanNodeLease(pool.QueryRow(ctx, `
		INSERT INTO node_leases (name, holder, instance, fencing, expires_at)
		VALUES ($1, $2, $3, $4 + 1, now() + make_interval(secs => $5))
		ON CONFLICT (name) DO UPDATE SET
			fencing     = node_leases.fencing + 1,
			acquired_at = now(),
			renewed_at  = now(),
			expires_at  = EXCLUDED.expires_at
		WHERE node_leases.instance = EXCLUDED.instance AND node_leases.fencing = $4
		RETURNING name, holder, instance, fencing, expires_at`,
		lease.Name, lease.Holder, lease.Instance, lease.Fencing, ttl.Seconds()))
	if errors.Is(err, pgx.ErrNoRows) {
		return currentNodeLease(ctx, pool, lease.Name)
	}
	if err != nil {
		return NodeLease{}, fmt.Errorf("store: reacquire node lease: %w", err)
	}
	return again, nil
}

// currentNodeLease answers a lost renewal or re-acquire with the row as it now
// stands (zero if there is none), so the caller can tell its own expired lease
// from another process's. A failed read is not a loss: it is returned as the
// error it is, and the caller retries.
func currentNodeLease(ctx context.Context, pool *pgxpool.Pool, name string) (NodeLease, error) {
	current, err := scanNodeLease(pool.QueryRow(ctx, `
		SELECT name, holder, instance, fencing, expires_at FROM node_leases WHERE name = $1`, name))
	if errors.Is(err, pgx.ErrNoRows) {
		return NodeLease{}, ErrNodeLeaseLost
	}
	if err != nil {
		return NodeLease{}, fmt.Errorf("store: read node lease: %w", err)
	}
	return current, ErrNodeLeaseLost
}

// ReleaseNodeLease gives the lease up on a clean shutdown, so the next process
// need not wait out the TTL. Releasing one already lost is not an error.
//
// It expires the row rather than deleting it, as ReleaseBindLease does: the
// fencing token must keep rising across holders, and a deleted row would
// restart it at 1.
func ReleaseNodeLease(ctx context.Context, pool *pgxpool.Pool, lease NodeLease) error {
	_, err := pool.Exec(ctx, `
		UPDATE node_leases SET expires_at = now()
		 WHERE name = $1 AND instance = $2 AND fencing = $3 AND expires_at > now()`,
		lease.Name, lease.Instance, lease.Fencing)
	if err != nil {
		return fmt.Errorf("store: release node lease: %w", err)
	}
	return nil
}

func scanNodeLease(row pgx.Row) (NodeLease, error) {
	var l NodeLease
	err := row.Scan(&l.Name, &l.Holder, &l.Instance, &l.Fencing, &l.ExpiresAt)
	return l, err
}
