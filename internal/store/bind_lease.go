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

// BindLease is one node's ownership of one operator connection
// (db/migrations/00103_bind_leases.sql). Not called by the bind loop yet; see
// config.BindLease.
type BindLease struct {
	ConnectionID uuid.UUID
	Owner        string
	// Epoch is the fencing token: it rises on every change of hands, so
	// anything stamped with an older epoch came from an owner that lost it.
	Epoch     int64
	ExpiresAt time.Time
}

// ErrLeaseHeld is a connection another node owns and has not let expire.
var ErrLeaseHeld = errors.New("store: bind lease held by another node")

// ErrLeaseLost is a renewal for a lease that expired or changed hands. The
// caller must stop using the bind at once.
var ErrLeaseLost = errors.New("store: bind lease lost")

// AcquireBindLease takes the connection for node, or confirms node already
// has it. A live lease of node's keeps its epoch; a lease that had expired,
// whoever held it, is taken with the next epoch — the old holder may still
// believe it owns the bind, and the new epoch is what fences it out.
//
// Expiry is judged by the database's clock alone, so nodes with drifting
// clocks still agree on who owns what.
func AcquireBindLease(ctx context.Context, pool *pgxpool.Pool, connectionID uuid.UUID,
	node string, ttl time.Duration) (BindLease, error) {
	lease, err := scanLease(pool.QueryRow(ctx, `
		INSERT INTO bind_leases (connection_id, owner_node, epoch, expires_at)
		VALUES ($1, $2, 1, now() + make_interval(secs => $3))
		ON CONFLICT (connection_id) DO UPDATE SET
			owner_node  = EXCLUDED.owner_node,
			epoch       = bind_leases.epoch + CASE
				WHEN bind_leases.owner_node = EXCLUDED.owner_node AND bind_leases.expires_at > now()
				THEN 0 ELSE 1 END,
			acquired_at = CASE
				WHEN bind_leases.owner_node = EXCLUDED.owner_node AND bind_leases.expires_at > now()
				THEN bind_leases.acquired_at ELSE now() END,
			renewed_at  = now(),
			expires_at  = EXCLUDED.expires_at
		WHERE bind_leases.expires_at <= now() OR bind_leases.owner_node = EXCLUDED.owner_node
		RETURNING connection_id, owner_node, epoch, expires_at`,
		connectionID, node, ttl.Seconds()))
	if errors.Is(err, pgx.ErrNoRows) {
		return BindLease{}, ErrLeaseHeld
	}
	if err != nil {
		return BindLease{}, fmt.Errorf("store: acquire bind lease: %w", err)
	}
	return lease, nil
}

// RenewBindLease extends a lease the caller still holds at its epoch.
// ErrLeaseLost means it expired first or someone took it.
func RenewBindLease(ctx context.Context, pool *pgxpool.Pool, lease BindLease, ttl time.Duration) (BindLease, error) {
	renewed, err := scanLease(pool.QueryRow(ctx, `
		UPDATE bind_leases
		   SET renewed_at = now(), expires_at = now() + make_interval(secs => $4)
		 WHERE connection_id = $1 AND owner_node = $2 AND epoch = $3 AND expires_at > now()
		RETURNING connection_id, owner_node, epoch, expires_at`,
		lease.ConnectionID, lease.Owner, lease.Epoch, ttl.Seconds()))
	if errors.Is(err, pgx.ErrNoRows) {
		return BindLease{}, ErrLeaseLost
	}
	if err != nil {
		return BindLease{}, fmt.Errorf("store: renew bind lease: %w", err)
	}
	return renewed, nil
}

// ReleaseBindLease gives a lease up on a clean unbind, so the next node need
// not wait out the TTL. Releasing one already lost is not an error.
//
// It expires the row rather than deleting it: the epoch must keep rising
// across owners, and a deleted row would restart it at 1 — below the epoch a
// stale owner may still be stamping, which would make the stale writes look
// like the newest.
func ReleaseBindLease(ctx context.Context, pool *pgxpool.Pool, lease BindLease) error {
	_, err := pool.Exec(ctx, `
		UPDATE bind_leases SET expires_at = now()
		 WHERE connection_id = $1 AND owner_node = $2 AND epoch = $3 AND expires_at > now()`,
		lease.ConnectionID, lease.Owner, lease.Epoch)
	if err != nil {
		return fmt.Errorf("store: release bind lease: %w", err)
	}
	return nil
}

func scanLease(row pgx.Row) (BindLease, error) {
	var l BindLease
	err := row.Scan(&l.ConnectionID, &l.Owner, &l.Epoch, &l.ExpiresAt)
	return l, err
}
