package store

import (
	"context"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TenantsByRetention groups every tenant by the message-log retention it
// chose. A tenant that never opened the setting has no row and keeps the
// column's default, 90 days.
func TenantsByRetention(ctx context.Context, operator *pgxpool.Pool) (map[int][]uuid.UUID, error) {
	rows, err := operator.Query(ctx, `
		SELECT t.id, coalesce(s.message_log_retention_days, 90)
		FROM tenants t LEFT JOIN tenant_settings s ON s.tenant_id = t.id`)
	if err != nil {
		return nil, fmt.Errorf("store: tenants by retention: %w", err)
	}
	defer rows.Close()
	out := map[int][]uuid.UUID{}
	for rows.Next() {
		var tenantID uuid.UUID
		var days int
		if err := rows.Scan(&tenantID, &days); err != nil {
			return nil, err
		}
		out[days] = append(out[days], tenantID)
	}
	return out, rows.Err()
}

// DeleteMessagesBefore removes these tenants' messages created before cutoff,
// reporting how many there were.
//
// Counted first so a cycle with nothing to remove issues no DELETE: every
// lightweight delete is a mutation ClickHouse has to schedule, and most cycles
// find nothing.
func DeleteMessagesBefore(ctx context.Context, conn driver.Conn, tenants []uuid.UUID,
	cutoff time.Time) (uint64, error) {

	if len(tenants) == 0 {
		return 0, nil
	}
	const where = `tenant_id IN (?) AND created_at < ?`
	var expired uint64
	if err := conn.QueryRow(ctx, `SELECT count() FROM messages WHERE `+where,
		tenants, cutoff).Scan(&expired); err != nil {
		return 0, fmt.Errorf("store: count expired messages: %w", err)
	}
	if expired == 0 {
		return 0, nil
	}
	if err := conn.Exec(ctx, `DELETE FROM messages WHERE `+where, tenants, cutoff); err != nil {
		return 0, fmt.Errorf("store: delete expired messages: %w", err)
	}
	return expired, nil
}

// MessageTTLDays is the messages table's own TTL (db/clickhouse/004): the
// longest any row is kept. Whole day-parts are dropped once every row in them
// is past it (ttl_only_drop_parts, migration 016), so erasure after the legal
// minimum needs no DELETE.
const MessageTTLDays = 365

// LegalFloor is the shortest time a message's processing record may be kept,
// and the date that obligation starts.
//
// DPDP Rules 2025 r.8(3) (in force 13 May 2027): a data fiduciary, and through
// the processor contract Relay, retains "such personal data, associated
// traffic data and other logs of the processing" for at least one year from
// the processing, then erases them. That record is who was messaged, when, by
// which sender and template, and what became of it: the messages row less its
// content. See documentation/architecture-study/compliance.md §1.1 and §2.1.
// Days zero means no floor (a deployment outside India, or a test).
type LegalFloor struct {
	Days int
	From time.Time
}

// At is the floor in force at now: zero before From.
func (f LegalFloor) At(now time.Time) int {
	if f.Days <= 0 || now.Before(f.From) {
		return 0
	}
	return f.Days
}

// RetentionPlan is what one retention setting removes at a moment. A zero time
// means nothing is removed by the worker.
type RetentionPlan struct {
	// RowsBefore: whole messages created before it are deleted. Zero once the
	// floor (or the setting) reaches the table TTL, which then drops them as
	// whole parts.
	RowsBefore time.Time
	// ContentBefore: the text of messages created before it (rendered_text and
	// the receipt's echoed text:) is erased while the row stays. Zero when the
	// content lives exactly as long as the row.
	ContentBefore time.Time
}

// PlanRetention applies a tenant's message-log setting under the legal floor:
// the per-message record is kept max(setting, floor) days, the message's
// content only the setting's days.
func PlanRetention(now time.Time, tenantDays int, floor LegalFloor) RetentionPlan {
	rowDays := max(tenantDays, floor.At(now))
	var plan RetentionPlan
	if rowDays < MessageTTLDays {
		plan.RowsBefore = now.AddDate(0, 0, -rowDays)
	}
	if tenantDays < rowDays {
		plan.ContentBefore = now.AddDate(0, 0, -tenantDays)
	}
	return plan
}

// contentLeft finds rows whose text is not yet erased: a rendered text, or a
// stored receipt whose text: field still holds something.
const contentLeft = `(rendered_text IS NOT NULL OR ifNull(match(dlr_raw, '(?i)text:.'), 0))`

// EraseMessageContentBefore erases the text of these tenants' messages created
// before cutoff and keeps everything else on the row, reporting how many rows
// still had text.
//
// rendered_text becomes NULL. A receipt stored verbatim loses everything after
// its text: field, exactly as a one-time code's receipt always has
// (connector.BlankReceiptText); one stored empty is rebuilt from the row on
// read, and with rendered_text gone its text: is empty too.
//
// This is a mutation (ClickHouse 24.8 has no lightweight UPDATE), so it is
// counted first and issued only when something is left, rewrites only the two
// text columns of the parts it touches, and is waited for (mutations_sync) so
// the next hourly cycle never queues a second copy behind a running one. After
// the first run each cycle touches about one day of rows.
func EraseMessageContentBefore(ctx context.Context, conn driver.Conn, tenants []uuid.UUID,
	cutoff time.Time) (uint64, error) {

	if len(tenants) == 0 {
		return 0, nil
	}
	where := `tenant_id IN (?) AND created_at < ? AND ` + contentLeft
	var left uint64
	if err := conn.QueryRow(ctx, `SELECT count() FROM messages WHERE `+where,
		tenants, cutoff).Scan(&left); err != nil {
		return 0, fmt.Errorf("store: count message content to erase: %w", err)
	}
	if left == 0 {
		return 0, nil
	}
	ctx = clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{"mutations_sync": 1}))
	if err := conn.Exec(ctx, `ALTER TABLE messages UPDATE
		rendered_text = NULL,
		dlr_raw = if(ifNull(dlr_raw, '') = '', dlr_raw,
		             replaceRegexpOne(assumeNotNull(dlr_raw), '(?i)(text:).*$', '\\1'))
		WHERE `+where, tenants, cutoff); err != nil {
		return 0, fmt.Errorf("store: erase message content: %w", err)
	}
	return left, nil
}
