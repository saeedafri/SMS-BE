package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saeedafri/sms-be/internal/platform/config"
	"github.com/saeedafri/sms-be/internal/store"
)

// The primary-node lease: only one full control-api runs against one Postgres
// and ClickHouse at a time.
//
// Why (multi-node review, 22 Dec 2026): two processes with NODE_ROLE=all on
// the same databases were not refused, and the second copy
//   - dialled every SMPP bind again (the bind leases are not enforced yet),
//     doubling the bind count on each operator account;
//   - spent each RCS account's full TPS again, from its own in-process limiter;
//   - at boot treated every 'sending' campaign as orphaned and resumed it, so
//     a live campaign was sent TWICE; and its hold release refunded pages the
//     other node still had in flight (the not-live set is per process).
//
// Until the process split gives each of those one owner, there is one owner of
// all of them: whoever holds this lease. A second process waits for it (a
// deploy recreates the container while the old one drains) and then gives up.
const nodeLeaseName = "control-api"

// nodeLeases is the lease's store, as an interface so the waiting and renewing
// can be tested without a database.
type nodeLeases interface {
	Acquire(ctx context.Context) (store.NodeLease, error)
	// Renew and Reacquire answer ErrNodeLeaseLost together with the row as
	// it now stands, so the keeper can tell "ours, expired" from "another's".
	Renew(ctx context.Context, lease store.NodeLease) (store.NodeLease, error)
	Reacquire(ctx context.Context, lease store.NodeLease) (store.NodeLease, error)
	Release(ctx context.Context, lease store.NodeLease) error
}

type nodeLeaseTiming struct {
	TTL   time.Duration // how long the lease lasts unrenewed; renewed every TTL/3
	Wait  time.Duration // how long boot waits for a live holder to let go
	Retry time.Duration // how often boot asks again while it waits
}

// leaseClock is time, replaceable in tests.
type leaseClock struct {
	now   func() time.Time
	sleep func(ctx context.Context, d time.Duration) error
}

var realLeaseClock = leaseClock{now: time.Now, sleep: func(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}}

// exitProcess stops the process when the lease is lost. A variable only so
// that nothing in a test can reach os.Exit by accident.
var exitProcess = os.Exit

// holdNodeLease takes the primary-node lease before anything that sends,
// settles or resumes starts, and keeps it renewed until release is called.
// With NODE_LEASE=off it does nothing (config warns at boot).
//
// pool must be the operator pool: the table is operator-only under RLS.
func holdNodeLease(ctx context.Context, cfg config.Multinode, pool *pgxpool.Pool,
	logger *slog.Logger) (release func(), err error) {
	if !cfg.NodeLease.Enabled {
		return func() {}, nil
	}
	leases := pgNodeLeases{pool: pool, name: nodeLeaseName, holder: cfg.NodeID,
		instance: uuid.New(), ttl: cfg.NodeLease.TTL}
	timing := nodeLeaseTiming{TTL: cfg.NodeLease.TTL, Wait: cfg.NodeLease.Wait, Retry: 2 * time.Second}
	lease, err := acquireNodeLease(ctx, leases, timing, realLeaseClock, logger)
	if err != nil {
		return nil, err
	}
	logger.Info("node lease acquired; this is the only full node", "lease", lease.Name,
		"holder", lease.Holder, "fencing", lease.Fencing, "ttl", timing.TTL)

	// Not the signal context: the lease must stay renewed all through the
	// graceful shutdown, while sends and receipts are still being drained.
	keepCtx, stopKeeping := context.WithCancel(context.Background())
	kept := make(chan struct{})
	last := lease // the lease as last renewed or re-acquired; read after kept closes
	go func() {
		defer close(kept)
		var err error
		last, err = keepNodeLease(keepCtx, leases, lease, timing, realLeaseClock, logger)
		if err != nil {
			// Another process holds the lease now, or held it while this one
			// could not reach Postgres: two full nodes send live campaigns
			// twice. Stop as a crash would: the send journal and receipt log
			// are built for exactly that, and a graceful drain would keep
			// sending beside the new holder.
			logger.Error("node lease lost to another process; stopping now so two full nodes never run at once",
				"lease", last.Name, "fencing", last.Fencing, "error", err)
			exitProcess(1)
		}
	}()
	return func() {
		stopKeeping()
		<-kept
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := leases.Release(releaseCtx, last); err != nil {
			// The next process waits out the TTL instead; nothing is unsafe.
			logger.Warn("node lease not released; the next process waits for it to expire",
				"error", err, "ttl", timing.TTL)
			return
		}
		logger.Info("node lease released", "lease", last.Name, "fencing", last.Fencing)
	}, nil
}

// acquireNodeLease takes the lease, asking again every Retry while another
// process holds it or the database is unreachable, for up to Wait.
func acquireNodeLease(ctx context.Context, leases nodeLeases, timing nodeLeaseTiming,
	clock leaseClock, logger *slog.Logger) (store.NodeLease, error) {
	deadline := clock.now().Add(timing.Wait)
	for {
		current, err := leases.Acquire(ctx)
		if err == nil {
			return current, nil
		}
		held := errors.Is(err, store.ErrNodeLeaseHeld)
		if held {
			logger.Info("waiting for the node lease; another control-api holds it",
				"holder", current.Holder, "fencing", current.Fencing, "expires_at", current.ExpiresAt)
		} else {
			logger.Warn("node lease not acquired; retrying", "error", err)
		}
		if clock.now().Add(timing.Retry).After(deadline) {
			if held {
				return store.NodeLease{}, fmt.Errorf("control-api: another full node (holder %s, "+
					"fencing %d) holds the node lease and did not let go within %s; two full nodes on one "+
					"database dial every bind twice and send live campaigns twice, so this one stops "+
					"(NODE_LEASE, deploy/multinode/RUNBOOK.md): %w",
					current.Holder, current.Fencing, timing.Wait, err)
			}
			return store.NodeLease{}, fmt.Errorf("control-api: node lease not acquired within %s: %w",
				timing.Wait, err)
		}
		if err := clock.sleep(ctx, timing.Retry); err != nil {
			return store.NodeLease{}, fmt.Errorf("control-api: stopped while waiting for the node lease: %w", err)
		}
	}
}

// keepNodeLease renews the lease every TTL/3 until ctx ends, returning the
// lease as last held. It returns an error only when another process holds the
// lease or held it in the meantime; the caller then stops the process.
//
// A renewal that fails without an answer from Postgres (refused, reset,
// timeout, no pool connection) never stops the process. A Postgres restart or
// a few seconds of network loss used to os.Exit the only production sender
// mid-campaign (review, 22 Dec 2026). While Postgres is unreachable no other
// process can take the lease either, and sends stall by themselves because
// every hold needs Postgres. So it retries, backing off from 1 s to TTL/3,
// logs once when renewals start failing and once when they recover, and
// carries on.
//
// When Postgres answers again and the renewal finds the lease no longer live
// and ours, the row decides:
//   - still this instance at the same fencing token (it expired during the
//     outage, nobody else took it), or no row at all: re-acquire it with a
//     new fencing token and carry on;
//   - any other instance, or a fencing token that moved: another process held
//     the lease, now or while this one was cut off, and may have resumed this
//     node's campaigns as orphaned. Only this is a loss.
func keepNodeLease(ctx context.Context, leases nodeLeases, lease store.NodeLease,
	timing nodeLeaseTiming, clock leaseClock, logger *slog.Logger) (store.NodeLease, error) {
	every := timing.TTL / 3
	wait := every
	var failingSince time.Time
	failures := 0
	for {
		if err := clock.sleep(ctx, wait); err != nil {
			return lease, nil
		}
		renewCtx, cancel := context.WithTimeout(ctx, every)
		renewed, err := leases.Renew(renewCtx, lease)
		if errors.Is(err, store.ErrNodeLeaseLost) {
			if !ownLease(renewed, lease) {
				cancel()
				return lease, lostLeaseError(renewed, lease, err)
			}
			renewed, err = leases.Reacquire(renewCtx, lease)
			if errors.Is(err, store.ErrNodeLeaseLost) {
				cancel()
				return lease, lostLeaseError(renewed, lease, err)
			}
			if err == nil {
				logger.Warn("node lease had expired while Postgres was unreachable and nobody took it; "+
					"re-acquired", "lease", renewed.Name, "old_fencing", lease.Fencing, "fencing", renewed.Fencing)
			}
		}
		cancel()
		if err == nil {
			if failures > 0 {
				logger.Info("node lease renewals recovered", "failed_attempts", failures,
					"outage", clock.now().Sub(failingSince), "fencing", renewed.Fencing)
			}
			lease, wait, failures = renewed, every, 0
			continue
		}
		if ctx.Err() != nil {
			return lease, nil
		}
		if failures == 0 {
			failingSince = clock.now()
			logger.Warn("node lease renewal failing; retrying and carrying on (no other process can "+
				"take it while Postgres is unreachable)", "error", err, "fencing", lease.Fencing)
		}
		failures++
		wait = renewBackoff(failures, every)
	}
}

// ownLease says whether the row a lost renewal found is still this process's
// lease: same instance and fencing token (it only expired), or no row at all.
func ownLease(current, lease store.NodeLease) bool {
	if current.Name == "" {
		return true
	}
	return current.Instance == lease.Instance && current.Fencing == lease.Fencing
}

func lostLeaseError(current, lease store.NodeLease, err error) error {
	return fmt.Errorf("control-api: node lease taken by holder %s (fencing %d, expires %s); "+
		"this process held fencing %d: %w", current.Holder, current.Fencing,
		current.ExpiresAt.Format(time.RFC3339), lease.Fencing, err)
}

// renewBackoff is the wait after the n-th failure in a row: 1 s, 2 s, 4 s, then
// the renewal interval (TTL/3, 5 s by default); never more than it.
func renewBackoff(failures int, every time.Duration) time.Duration {
	d := time.Second
	for i := 1; i < failures && d < every; i++ {
		d *= 2
	}
	return min(d, every)
}

// pgNodeLeases is the lease in Postgres for one process: its NODE_ID, for
// people, and a random instance id, so that two processes given the same
// NODE_ID by mistake still cannot both hold it.
type pgNodeLeases struct {
	pool     *pgxpool.Pool
	name     string
	holder   string
	instance uuid.UUID
	ttl      time.Duration
}

func (l pgNodeLeases) Acquire(ctx context.Context) (store.NodeLease, error) {
	return store.AcquireNodeLease(ctx, l.pool, l.name, l.holder, l.instance, l.ttl)
}

func (l pgNodeLeases) Renew(ctx context.Context, lease store.NodeLease) (store.NodeLease, error) {
	return store.RenewNodeLease(ctx, l.pool, lease, l.ttl)
}

func (l pgNodeLeases) Reacquire(ctx context.Context, lease store.NodeLease) (store.NodeLease, error) {
	return store.ReacquireNodeLease(ctx, l.pool, lease, l.ttl)
}

func (l pgNodeLeases) Release(ctx context.Context, lease store.NodeLease) error {
	return store.ReleaseNodeLease(ctx, l.pool, lease)
}
