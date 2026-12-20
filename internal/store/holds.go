package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// HoldRelease is one message's hold to give back.
type HoldRelease struct {
	TenantID    uuid.UUID
	MessageID   uuid.UUID
	Currency    string
	AmountMinor int64
	CampaignID  *uuid.UUID
	JourneyID   *uuid.UUID
	JourneyName *string
}

// releaseNamespace seeds the ids of refund entries, so the same messages
// released again name the same entry.
var releaseNamespace = uuid.MustParse("6f1d3c2a-9b47-5e0c-8a61-2d4f7b9e0c13")

// ReleaseHolds gives back the holds of these messages, each at most once, in
// ONE transaction: all of them or none. It returns how many it released.
// "Once" is kept by a release record per message, pruned after
// sending.MessageReleaseRetention — longer than any window in which a second
// path can settle the same message.
//
// A message's release is recorded in message_releases in the transaction that
// moves its money, and a message already recorded there moves none. That is
// what keeps a refund single when the message's new row has not reached
// ClickHouse yet — the process died between the two, or a late submit outcome
// and the reconciler's expiry read the same queued row — and a second path
// settles the message again from what it still looks like.
//
// One ledger entry per tenant, currency, campaign and journey, for the
// messages released for the first time. Its id is derived from those
// messages, so an entry asked for twice lands once as well. describe words the
// entry for that many messages. Tenants are locked in id order, so two
// batches cannot deadlock; a tenant deleted since it sent is skipped.
func ReleaseHolds(ctx context.Context, pool *pgxpool.Pool, releases []HoldRelease,
	describe func(count int) string) (int, error) {

	if len(releases) == 0 {
		return 0, nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("store: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	released, err := releaseHoldsInTx(ctx, tx, releases, describe)
	if err != nil {
		return 0, fmt.Errorf("store: release holds: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("store: commit: %w", err)
	}
	return released, nil
}

func releaseHoldsInTx(ctx context.Context, tx pgx.Tx, releases []HoldRelease,
	describe func(count int) string) (int, error) {

	byTenant := map[uuid.UUID][]HoldRelease{}
	for _, release := range releases {
		if release.AmountMinor > 0 {
			byTenant[release.TenantID] = append(byTenant[release.TenantID], release)
		}
	}
	tenants := make([]uuid.UUID, 0, len(byTenant))
	for tenant := range byTenant {
		tenants = append(tenants, tenant)
	}
	sort.Slice(tenants, func(i, j int) bool { return tenants[i].String() < tenants[j].String() })

	released := 0
	for _, tenant := range tenants {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant.String()); err != nil {
			return 0, fmt.Errorf("set tenant scope: %w", err)
		}
		// A tenant deleted since it sent has no wallet to credit, and no row to
		// mark either: skipped rather than allowed to fail every other tenant's
		// release in the batch. ClickHouse keeps a deleted tenant's messages for
		// months, so this is a standing case, not a race.
		if _, err := tx.Exec(ctx, `SAVEPOINT tenant_release`); err != nil {
			return 0, err
		}
		n, err := releaseTenantHolds(ctx, tx, tenant, byTenant[tenant], describe)
		if err != nil {
			if !TenantGone(err) {
				return 0, err
			}
			if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT tenant_release`); err != nil {
				return 0, err
			}
			continue
		}
		released += n
	}
	return released, nil
}

func releaseTenantHolds(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, releases []HoldRelease,
	describe func(count int) string) (int, error) {

	ids := make([]uuid.UUID, len(releases))
	for i, release := range releases {
		ids[i] = release.MessageID
	}
	// Taken under the insert's unique index: two transactions releasing the
	// same message at once wait on each other, and the second marks nothing.
	rows, err := tx.Query(ctx, `
		INSERT INTO message_releases (tenant_id, message_id)
		SELECT $1, unnest($2::uuid[])
		ON CONFLICT (message_id) DO NOTHING
		RETURNING message_id`, tenant, ids)
	if err != nil {
		return 0, err
	}
	fresh := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		fresh[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	type group struct {
		entry LedgerEntry
		ids   []string
	}
	groups := map[entryKey]*group{}
	var order []entryKey
	for _, release := range releases {
		if !fresh[release.MessageID] {
			continue
		}
		delete(fresh, release.MessageID) // a message named twice in one call releases once
		key := entryKey{currency: release.Currency}
		if release.CampaignID != nil {
			key.campaign = *release.CampaignID
		}
		if release.JourneyID != nil {
			key.journey = *release.JourneyID
		}
		if release.JourneyName != nil {
			key.journeyAs = *release.JourneyName
		}
		g, ok := groups[key]
		if !ok {
			g = &group{entry: LedgerEntry{Currency: release.Currency, Type: "refund",
				CampaignID: release.CampaignID, JourneyID: release.JourneyID,
				JourneyName: release.JourneyName}}
			groups[key] = g
			order = append(order, key)
		}
		g.entry.AmountMinor += release.AmountMinor
		g.ids = append(g.ids, release.MessageID.String())
	}
	// Each entry locks its tenant's wallet row for its currency. In order of
	// first appearance, two batches for one tenant could lock [INR, USD] and
	// [USD, INR] and deadlock (40P01), failing one of them (review-sendpath-
	// money finding 11). Tenants are already locked in id order; within one,
	// currencies — and the entries of one currency — go in a fixed order too.
	sort.Slice(order, func(i, j int) bool { return entryLess(order[i], order[j]) })
	released := 0
	for _, key := range order {
		g := groups[key]
		sort.Strings(g.ids)
		g.entry.ID = uuid.NewSHA1(releaseNamespace, []byte(strings.Join(g.ids, ",")))
		g.entry.Description = describe(len(g.ids))
		if _, err := appendLedgerInTx(ctx, tx, Identity{TenantID: tenant}, g.entry); err != nil {
			return 0, err
		}
		released += len(g.ids)
	}
	return released, nil
}

// entryKey is one refund entry of a release: what it is grouped by.
type entryKey struct {
	currency  string
	campaign  uuid.UUID
	journey   uuid.UUID
	journeyAs string
}

// entryLess orders refund entries by currency first — the wallet row each
// locks — then by what else groups them, so the order never depends on the
// order messages were named in.
func entryLess(a, b entryKey) bool {
	if a.currency != b.currency {
		return a.currency < b.currency
	}
	if a.campaign != b.campaign {
		return a.campaign.String() < b.campaign.String()
	}
	if a.journey != b.journey {
		return a.journey.String() < b.journey.String()
	}
	return a.journeyAs < b.journeyAs
}

// MessageReleased reports whether a message's hold has been given back.
func MessageReleased(ctx context.Context, pool *pgxpool.Pool, tenantID, messageID uuid.UUID) (bool, error) {
	var found bool
	err := WithTenant(ctx, pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM message_releases WHERE message_id = $1)`,
			messageID).Scan(&found)
	})
	if err != nil {
		return false, fmt.Errorf("store: message released: %w", err)
	}
	return found, nil
}

// PruneMessageReleases deletes up to batch release records made before
// olderThan, across every tenant, and returns how many it deleted. operator
// must be the operator pool: only it may delete them.
//
// In batches, so one run never holds a long transaction or a lock on the
// table the settle path inserts into. The BRIN index on released_at finds the
// old blocks.
func PruneMessageReleases(ctx context.Context, operator *pgxpool.Pool, olderThan time.Time,
	batch int) (int, error) {

	tag, err := operator.Exec(ctx, `
		DELETE FROM message_releases
		WHERE ctid = ANY (ARRAY(
		    SELECT ctid FROM message_releases WHERE released_at < $1 LIMIT $2))
		  AND released_at < $1`, olderThan, batch)
	if err != nil {
		return 0, fmt.Errorf("store: prune message releases: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// PendingHold is a page's hold whose message rows are not known to have
// landed: the messages it covers, what each was held for, and when they were
// created.
type PendingHold struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Currency    string
	CampaignID  *uuid.UUID
	JourneyID   *uuid.UUID
	JourneyName *string
	MessageIDs  []uuid.UUID
	Costs       []int64
	CreatedAt   time.Time
	HeldAt      time.Time
}

// HoldPage takes a page's hold and records it as pending in ONE transaction,
// so no hold exists that nothing can find. entry.ID (a new one when unset)
// names both; the caller clears the pending row with ClearPendingHold once the
// page's rows are written. pending gives the messages, their costs and their
// created_at; its other fields come from entry and id.
func HoldPage(ctx context.Context, pool *pgxpool.Pool, id Identity, entry LedgerEntry,
	pending PendingHold) (LedgerEntry, error) {

	if entry.ID == uuid.Nil {
		entry.ID = uuid.New()
	}
	var created LedgerEntry
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var err error
		if created, err = appendLedgerInTx(ctx, tx, id, entry); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO pending_holds (id, tenant_id, currency, campaign_id, journey_id,
			    journey_name, message_ids, costs, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (id) DO NOTHING`,
			entry.ID, id.TenantID, entry.Currency, entry.CampaignID, entry.JourneyID,
			entry.JourneyName, pending.MessageIDs, pending.Costs, pending.CreatedAt)
		return err
	})
	if errors.Is(err, ErrInsufficientFunds) {
		return LedgerEntry{}, ErrInsufficientFunds
	}
	if err != nil {
		return LedgerEntry{}, fmt.Errorf("store: hold page: %w", err)
	}
	return created, nil
}

// ClearPendingHold forgets a pending hold whose page's rows are written.
// cleared is false when the row was already gone: a sweep, or another process
// resuming the campaign, resolved the hold first and released the messages it
// did not find — the page must then not be submitted, or its messages go out
// with their money given back (review-sendpath-money finding 8).
func ClearPendingHold(ctx context.Context, pool *pgxpool.Pool, tenantID, holdID uuid.UUID) (cleared bool, err error) {
	err = WithTenant(ctx, pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM pending_holds WHERE id = $1`, holdID)
		cleared = tag.RowsAffected() == 1
		return err
	})
	if err != nil {
		return false, fmt.Errorf("store: clear pending hold: %w", err)
	}
	return cleared, nil
}

const pendingHoldColumns = `id, tenant_id, currency, campaign_id, journey_id, journey_name,
	message_ids, costs, created_at, held_at`

func scanPendingHolds(rows pgx.Rows) ([]PendingHold, error) {
	defer rows.Close()
	var out []PendingHold
	for rows.Next() {
		var hold PendingHold
		if err := rows.Scan(&hold.ID, &hold.TenantID, &hold.Currency, &hold.CampaignID,
			&hold.JourneyID, &hold.JourneyName, &hold.MessageIDs, &hold.Costs,
			&hold.CreatedAt, &hold.HeldAt); err != nil {
			return nil, err
		}
		out = append(out, hold)
	}
	return out, rows.Err()
}

// StalePendingHolds lists pending holds taken before olderThan, across every
// tenant, oldest first. operator must be the operator pool.
func StalePendingHolds(ctx context.Context, operator *pgxpool.Pool, olderThan time.Time,
	limit int) ([]PendingHold, error) {

	rows, err := operator.Query(ctx, `SELECT `+pendingHoldColumns+`
		FROM pending_holds WHERE held_at < $1 ORDER BY held_at LIMIT $2`, olderThan, limit)
	if err != nil {
		return nil, fmt.Errorf("store: stale pending holds: %w", err)
	}
	holds, err := scanPendingHolds(rows)
	if err != nil {
		return nil, fmt.Errorf("store: scan pending hold: %w", err)
	}
	return holds, nil
}

// CampaignPendingHolds lists a campaign's pending holds taken before
// olderThan. A newer one may belong to a page another process is still
// writing.
func CampaignPendingHolds(ctx context.Context, pool *pgxpool.Pool, id Identity,
	campaignID uuid.UUID, olderThan time.Time) ([]PendingHold, error) {

	var holds []PendingHold
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+pendingHoldColumns+`
			FROM pending_holds WHERE campaign_id = $1 AND held_at < $2 ORDER BY held_at`,
			campaignID, olderThan)
		if err != nil {
			return err
		}
		holds, err = scanPendingHolds(rows)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("store: campaign pending holds: %w", err)
	}
	return holds, nil
}

// ResolvePendingHold releases the messages of a pending hold that were never
// written — missing — and forgets the hold, in ONE transaction. Each message
// releases at most once, as ReleaseHolds does, so resolving the same hold
// twice, or releasing a message here and settling it elsewhere, refunds once.
//
// The pending row is deleted FIRST, and nothing is released when it is
// already gone. missing was read from ClickHouse before this transaction: the
// page may have written its rows and cleared the hold since, and then
// submitted — releasing now would give back the money of messages that went
// out. Whichever deletes the row first wins: the page (it submits, nothing is
// released here) or this (it releases, and the page, finding its row gone,
// does not submit).
func ResolvePendingHold(ctx context.Context, pool *pgxpool.Pool, hold PendingHold,
	missing map[uuid.UUID]bool, describe func(count int) string) (int, error) {

	var releases []HoldRelease
	for i, id := range hold.MessageIDs {
		if missing[id] && i < len(hold.Costs) {
			releases = append(releases, HoldRelease{TenantID: hold.TenantID, MessageID: id,
				Currency: hold.Currency, AmountMinor: hold.Costs[i], CampaignID: hold.CampaignID,
				JourneyID: hold.JourneyID, JourneyName: hold.JourneyName})
		}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("store: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, hold.TenantID.String()); err != nil {
		return 0, fmt.Errorf("store: set tenant scope: %w", err)
	}
	tag, err := tx.Exec(ctx, `DELETE FROM pending_holds WHERE id = $1`, hold.ID)
	if err != nil {
		return 0, fmt.Errorf("store: forget pending hold: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return 0, nil // cleared by its page, or resolved by someone else
	}
	released, err := releaseHoldsInTx(ctx, tx, releases, describe)
	if err != nil {
		return 0, fmt.Errorf("store: resolve pending hold: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("store: commit: %w", err)
	}
	return released, nil
}
