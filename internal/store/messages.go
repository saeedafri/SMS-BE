package store

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/google/uuid"
)

// MessageRecord is one message as held in ClickHouse.
type MessageRecord struct {
	TenantID     uuid.UUID
	ID           uuid.UUID
	CampaignID   *uuid.UUID
	CampaignName *string
	// JourneyID and JourneyName are set on a message a journey send step
	// sent, and never together with CampaignID.
	JourneyID    *uuid.UUID
	JourneyName  *string
	Channel      string
	Country      string
	SenderHeader string
	TemplateID   *uuid.UUID
	Msisdn       string
	Email        *string
	Status       string
	ErrorCode    *string
	ErrorClass   *string
	FraudFlag    string
	Segments     uint8
	CostMinor    int64
	Currency     string
	RouteID      *string
	CarrierRef   *string

	// Carrier is the CarrierId the message went out on, from the contract's
	// enum. Distinct from CarrierRef, which is the carrier's own reference for
	// this one message. Empty until route selection records which carrier
	// carried it; the deliverability report excludes empty rather than guessing.
	Carrier string

	// DeliveredChannel is the channel that actually carried this message,
	// which is not always Channel. Channel is the campaign's own; a recipient
	// its primary leg could not reach or could not be personalised for goes by
	// the campaign's fallback leg instead, and the cost, the segments and every
	// receipt belong to THAT channel. Nil until dispatch and on every refusal:
	// a message that never left was carried by nothing.
	DeliveredChannel *string
	CreatedAt        time.Time
	SentAt           *time.Time
	DeliveredAt      *time.Time
	// ReadAt is when an RCS read receipt said the recipient opened it.
	ReadAt    *time.Time
	UpdatedAt time.Time
	Version   uint64

	// SentByKind and SentByID name who sent a message that no campaign or
	// journey owns: "user" and the dashboard user, or "api_key" and the key.
	// Empty on campaign and journey messages, whose author is on their own row.
	SentByKind string
	SentByID   *uuid.UUID

	// RenderedText is the string handed to the carrier, after substitution. Set
	// when the message is queued and carried forward unchanged; nil for a
	// refusal, a one-time code and every row written before it existed.
	RenderedText *string
	// OTP marks a Verify one-time-code message: its text is never stored and the
	// receipt's own text field is blanked out of DLRRaw.
	OTP bool
	// Simulated is a message accepted on a sandbox channel: recorded, never
	// handed to a carrier, never billed. Its CostMinor is always 0.
	Simulated bool
	// FallbackReason is why the fallback leg carried this message, when the
	// timeline names it: "rich_content_unsupported". Empty otherwise.
	FallbackReason string
	// ProviderBilling is the provider's pricing for this message as JSON
	// (WhatsApp's billable, model, type, category); nil until it reports one.
	ProviderBilling *string

	// The carrier's receipt that settled the message. All nil until one has.
	DLRStat        *string
	DLRErr         *string
	DLRSubmittedAt *time.Time
	DLRDoneAt      *time.Time
	DLRReceivedAt  *time.Time
	DLRRaw         *string
}

// InsertMessages writes a batch. ClickHouse is built for batched inserts and
// punished by row-at-a-time ones, so the send path always accumulates a batch
// before calling this — never one insert per message.
func InsertMessages(ctx context.Context, conn driver.Conn, records []MessageRecord) error {
	if len(records) == 0 {
		return nil
	}
	// Columns named explicitly. An unqualified INSERT binds to the table's
	// column order, so adding any column later silently turns every send into
	// an "expected N arguments, got N-1" failure — which is exactly what
	// happened when the carrier column was added.
	batch, err := conn.PrepareBatch(ctx, `INSERT INTO messages (
		tenant_id, id, campaign_id, campaign_name, journey_id, journey_name,
		conversation_id, channel, country, sender_header, template_id, msisdn,
		email, status, delivered_channel, error_code, error_class, fraud_flag,
		segments, cost_minor, currency, route_id, carrier_ref, carrier,
		created_at, sent_at, delivered_at, updated_at, version,
		sent_by_kind, sent_by_id, read_at, rendered_text, otp, dlr_stat, dlr_err,
		dlr_submitted_at, dlr_done_at, dlr_received_at, dlr_raw, simulated, fallback_reason,
		provider_billing)`)
	if err != nil {
		return fmt.Errorf("store: prepare message batch: %w", err)
	}
	for _, record := range records {
		if err := batch.Append(
			record.TenantID, record.ID, record.CampaignID, record.CampaignName,
			record.JourneyID, record.JourneyName, nil, // conversation id — Stage 11
			record.Channel, record.Country, record.SenderHeader, record.TemplateID,
			record.Msisdn, record.Email, record.Status, record.DeliveredChannel,
			record.ErrorCode, record.ErrorClass, record.FraudFlag,
			record.Segments, record.CostMinor, record.Currency,
			record.RouteID, record.CarrierRef, record.Carrier,
			record.CreatedAt, record.SentAt, record.DeliveredAt,
			record.UpdatedAt, record.Version,
			record.SentByKind, record.SentByID, record.ReadAt,
			record.RenderedText, record.OTP, record.DLRStat, record.DLRErr,
			record.DLRSubmittedAt, record.DLRDoneAt, record.DLRReceivedAt, record.DLRRaw,
			record.Simulated, record.FallbackReason, record.ProviderBilling,
		); err != nil {
			return fmt.Errorf("store: append message: %w", err)
		}
	}
	if err := batch.Send(); err != nil {
		return fmt.Errorf("store: send message batch: %w", err)
	}
	return nil
}

// MessageEvent is one entry in the append-only transition log.
type MessageEvent struct {
	TenantID  uuid.UUID
	MessageID uuid.UUID
	// CampaignID is set on a campaign's messages; the campaign's live counts
	// are summed from these events (campaign_counts).
	CampaignID *uuid.UUID
	FromState  string
	ToState    string
	ErrorCode  *string
	Detail     string
	OccurredAt time.Time
}

func InsertMessageEvents(ctx context.Context, conn driver.Conn, events []MessageEvent) error {
	if len(events) == 0 {
		return nil
	}
	batch, err := conn.PrepareBatch(ctx, `INSERT INTO message_events
		(tenant_id, message_id, from_state, to_state, error_code, detail, occurred_at, campaign_id)`)
	if err != nil {
		return fmt.Errorf("store: prepare event batch: %w", err)
	}
	for _, event := range events {
		if err := batch.Append(event.TenantID, event.MessageID, event.FromState,
			event.ToState, event.ErrorCode, event.Detail, event.OccurredAt, event.CampaignID); err != nil {
			return fmt.Errorf("store: append event: %w", err)
		}
	}
	if err := batch.Send(); err != nil {
		return fmt.Errorf("store: send event batch: %w", err)
	}
	return nil
}

// MessageFilter is the logs explorer's query.
type MessageFilter struct {
	// Statuses is every INTERNAL state the requested wire status covers. See
	// contractStatusToStates: the wire vocabulary is coarser than the state
	// machine, so this is a set rather than a value.
	Statuses   []string
	Channel    string
	ErrorClass string
	CampaignID *uuid.UUID
	JourneyID  *uuid.UUID
	// Failures narrows the page to messages asking one of these dictionary
	// questions. Nil means no such filter; empty means none match.
	Failures *[]FailedCode
	Page     int
	Limit    int
}

// QueryMessages reads the logs explorer page.
//
// FINAL is required because ReplacingMergeTree merges asynchronously: without
// it a message that changed state twice can appear twice, once per version.
// FINAL costs read performance, which is the accepted trade for never showing
// a user two copies of their own message.
func QueryMessages(ctx context.Context, conn driver.Conn, tenantID uuid.UUID,
	filter MessageFilter) ([]MessageRecord, uint64, error) {

	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := pageOffset(filter.Page, limit)

	where := "tenant_id = ?"
	args := []any{tenantID}
	// nil means no status filter. Non-nil and empty means the wire value covers
	// no internal state, and the honest answer is an empty page — never the
	// whole collection, which is what a dropped clause used to give.
	if filter.Statuses != nil {
		if len(filter.Statuses) == 0 {
			return nil, 0, nil
		}
		where += " AND status IN (?)"
		args = append(args, filter.Statuses)
	}
	if filter.Channel != "" {
		where += " AND channel = ?"
		args = append(args, filter.Channel)
	}
	if filter.ErrorClass != "" {
		where += " AND error_class = ?"
		args = append(args, filter.ErrorClass)
	}
	if filter.CampaignID != nil {
		where += " AND campaign_id = ?"
		args = append(args, *filter.CampaignID)
	}
	if filter.JourneyID != nil {
		where += " AND journey_id = ?"
		args = append(args, *filter.JourneyID)
	}
	if filter.Failures != nil {
		if len(*filter.Failures) == 0 {
			return nil, 0, nil
		}
		var asked []string
		for _, code := range *filter.Failures {
			asked = append(asked, "(coalesce(delivered_channel, channel) = ? AND status = ? AND "+
				"error_code = ? AND ifNull(route_id, '') = ? AND carrier = ?)")
			args = append(args, code.Channel, code.Status, code.ErrorCode, code.RouteID, code.Carrier)
		}
		where += " AND (" + strings.Join(asked, " OR ") + ")"
	}

	var total uint64
	if err := conn.QueryRow(ctx,
		`SELECT count() FROM messages FINAL WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("store: count messages: %w", err)
	}

	// OFFSET rather than a keyset comparison, and that fixes a defect as well
	// as changing the API. The keyset form bound created_at through the
	// ClickHouse driver at second precision, so every row sharing a second with
	// the cursor row was skipped — 10,198 of 45,822 on the demo tenant, while
	// `total` reported all of them. An integer offset has no such edge.
	pageArgs := append(append([]any{}, args...), limit, offset)

	rows, err := conn.Query(ctx, `
		SELECT id, campaign_id, campaign_name, journey_id, journey_name, channel,
		       msisdn, email, status,
		       error_code, error_class, fraud_flag, segments, cost_minor, currency,
		       `+deliveredChannelColumn+`,
		       created_at, sent_at, delivered_at, updated_at, simulated,
		       route_id, carrier, carrier_ref, read_at, dlr_received_at, otp, rendered_text,
		       fallback_reason, provider_billing
		FROM messages FINAL
		WHERE `+where+`
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?`, pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("store: query messages: %w", err)
	}
	defer rows.Close()

	var out []MessageRecord
	for rows.Next() {
		var record MessageRecord
		if err := rows.Scan(&record.ID, &record.CampaignID, &record.CampaignName,
			&record.JourneyID, &record.JourneyName,
			&record.Channel, &record.Msisdn, &record.Email, &record.Status,
			&record.ErrorCode, &record.ErrorClass, &record.FraudFlag, &record.Segments,
			&record.CostMinor, &record.Currency, &record.DeliveredChannel,
			&record.CreatedAt, &record.SentAt, &record.DeliveredAt,
			&record.UpdatedAt, &record.Simulated, &record.RouteID, &record.Carrier,
			&record.CarrierRef, &record.ReadAt, &record.DLRReceivedAt, &record.OTP,
			&record.RenderedText, &record.FallbackReason, &record.ProviderBilling); err != nil {
			return nil, 0, fmt.Errorf("store: scan message: %w", err)
		}
		out = append(out, record)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("store: iterate messages: %w", err)
	}

	return out, total, nil
}

// LoadMessageState reads the fields a delivery report needs in order to write
// the next version of a row.
//
// Every column read here is a column the settle path re-writes. The table is a
// ReplacingMergeTree, so the new version REPLACES the old one wholesale — a
// field that is loaded but not carried forward is not merely stale, it is
// erased. `email` was missing from this list, so the moment a delivery report
// landed, an Email message lost the address it was sent to and the campaign
// showed the contact's phone number instead.
//
// Anything added to the insert belongs here too.
// LoadMessageState reads one message's current state, for applying a receipt.
func LoadMessageState(ctx context.Context, conn driver.Conn, tenantID, messageID uuid.UUID) (MessageRecord, error) {
	var record MessageRecord
	// Every column a later version has to carry forward.
	//
	// A settled message REPLACES its previous row, so whatever this does not
	// read is erased the moment a delivery report lands. That is how carrier,
	// route_id and carrier_ref used to vanish from every delivered message:
	// the deliverability-by-carrier report only ever saw messages that never
	// settled, and — worse — a second webhook for the same message could no
	// longer find it, because carrier_ref is the only key an Airtel callback
	// carries.
	err := scanMessageState(conn.QueryRow(ctx, `
		SELECT `+messageStateColumns+`
		FROM messages FINAL WHERE tenant_id = ? AND id = ?`,
		tenantID, messageID), &record)
	if err != nil {
		return MessageRecord{}, ErrNotFound
	}
	record.TenantID = tenantID
	return record, nil
}

const messageStateColumns = `id, status, segments, cost_minor, currency, campaign_id,
		       campaign_name, journey_id, journey_name, channel, country, sender_header, template_id,
		       msisdn, email, route_id, carrier_ref, carrier, delivered_channel,
		       created_at, sent_at, delivered_at, read_at, sent_by_kind, sent_by_id,
		       error_code, error_class, version, rendered_text, otp, dlr_stat, dlr_err,
		       dlr_submitted_at, dlr_done_at, dlr_received_at, dlr_raw, simulated, fallback_reason,
		       provider_billing, tenant_id`

func scanMessageState(row interface{ Scan(...any) error }, record *MessageRecord) error {
	return row.Scan(&record.ID, &record.Status, &record.Segments, &record.CostMinor,
		&record.Currency, &record.CampaignID, &record.CampaignName,
		&record.JourneyID, &record.JourneyName,
		&record.Channel, &record.Country, &record.SenderHeader, &record.TemplateID,
		&record.Msisdn, &record.Email, &record.RouteID, &record.CarrierRef,
		&record.Carrier, &record.DeliveredChannel, &record.CreatedAt, &record.SentAt,
		&record.DeliveredAt, &record.ReadAt, &record.SentByKind, &record.SentByID,
		&record.ErrorCode, &record.ErrorClass, &record.Version, &record.RenderedText,
		&record.OTP, &record.DLRStat, &record.DLRErr, &record.DLRSubmittedAt,
		&record.DLRDoneAt, &record.DLRReceivedAt, &record.DLRRaw, &record.Simulated,
		&record.FallbackReason, &record.ProviderBilling, &record.TenantID)
}

// MessageKey is a message's full sort key: enough to read it by primary key
// rather than by scanning its tenant's history.
type MessageKey struct {
	TenantID  uuid.UUID
	ID        uuid.UUID
	CreatedAt time.Time
}

// LoadMessageStates reads many messages' current versions in one query, by
// primary key. LoadMessageState names only tenant and id, and with the table
// sorted by (tenant_id, created_at, id) that reads every row the tenant has:
// about 28,000 rows per receipt in a measured run, growing with the tenant.
func LoadMessageStates(ctx context.Context, conn driver.Conn, keys []MessageKey) (map[uuid.UUID]MessageRecord, error) {
	out := map[uuid.UUID]MessageRecord{}
	for start := 0; start < len(keys); start += statementKeys {
		if err := loadMessageStateChunk(ctx, conn, keys[start:min(start+statementKeys, len(keys))], out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// statementKeys is how many keys one statement names. ClickHouse refuses a
// statement over max_query_size (256 KiB); a key here is about 130 bytes.
const statementKeys = 1500

func loadMessageStateChunk(ctx context.Context, conn driver.Conn, keys []MessageKey, out map[uuid.UUID]MessageRecord) error {
	if len(keys) == 0 {
		return nil
	}
	tuples := make([]string, len(keys))
	earliest, latest := keys[0].CreatedAt, keys[0].CreatedAt
	for i, key := range keys {
		// Only uuids and formatted times go into the statement.
		tuples[i] = fmt.Sprintf("('%s', %s, '%s')", key.TenantID, clickhouseMillis(key.CreatedAt), key.ID)
		earliest, latest = minTime(earliest, key.CreatedAt), maxTime(latest, key.CreatedAt)
	}
	// The bounds are written out to the millisecond: a bound time.Time is sent
	// to the second, which cut off every row in the batch's last second.
	//
	// Without FINAL: every version of these few rows comes back and the newest
	// wins below. FINAL merged every part the keys touched before filtering —
	// 40% of ClickHouse's time in a million-message run.
	rows, err := conn.Query(ctx, `
		SELECT `+messageStateColumns+`
		FROM messages
		WHERE created_at BETWEEN `+clickhouseMillis(earliest)+` AND `+clickhouseMillis(latest)+`
		  AND (tenant_id, created_at, id) IN (`+strings.Join(tuples, ",")+`)`)
	if err != nil {
		return fmt.Errorf("store: load message states: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var record MessageRecord
		if err := scanMessageState(rows, &record); err != nil {
			return fmt.Errorf("store: scan message state: %w", err)
		}
		// The newest version, as ReplacingMergeTree(version) keeps; on a tie
		// the later row, which is what it keeps too.
		if held, ok := out[record.ID]; !ok || record.Version >= held.Version {
			out[record.ID] = record
		}
	}
	return rows.Err()
}

// clickhouseMillis is a DateTime64(3) literal for t.
func clickhouseMillis(t time.Time) string {
	return "toDateTime64('" + t.UTC().Format("2006-01-02 15:04:05.000") + "', 3, 'UTC')"
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// deliveredChannelColumn is delivered_channel for display, with rows written
// before it was recorded filled in.
//
// Every message dispatched before the fallback leg existed was carried by its
// own channel — there was no second leg to carry it — so for those rows the
// fill is exact rather than a guess. A gate refusal ('rejected') never left and
// stays null, which is what the contract says null means. Display reads only:
// LoadMessageState carries the stored value as it is, so this never writes an
// inferred channel back into a row.
const deliveredChannelColumn = `coalesce(delivered_channel,
		       if(status = 'rejected', NULL, channel))`

// GetMessage reads one message for display.
//
// Deliberately NOT LoadMessageState. That function feeds the settle path, where
// its column list is a safety property — a column it fails to read is erased
// when a delivery report replaces the row — so coupling a display read to it
// would mean every field the UI wants becomes a field settlement has to carry.
// This one reads what MessageLogEntry needs and nothing has to carry it
// anywhere.
func GetMessage(ctx context.Context, conn driver.Conn, tenantID, messageID uuid.UUID) (
	MessageRecord, error) {

	var record MessageRecord
	err := conn.QueryRow(ctx, `
		SELECT id, campaign_id, campaign_name, journey_id, journey_name, channel,
		       country, sender_header,
		       msisdn, email, status, error_code, error_class, fraud_flag,
		       segments, cost_minor, currency, carrier, carrier_ref,
		       `+deliveredChannelColumn+`,
		       created_at, sent_at, delivered_at, updated_at, simulated,
		       route_id, read_at, dlr_received_at, otp, rendered_text, fallback_reason,
		       provider_billing
		FROM messages FINAL WHERE tenant_id = ? AND id = ?`,
		tenantID, messageID,
	).Scan(&record.ID, &record.CampaignID, &record.CampaignName,
		&record.JourneyID, &record.JourneyName, &record.Channel,
		&record.Country, &record.SenderHeader, &record.Msisdn, &record.Email,
		&record.Status, &record.ErrorCode, &record.ErrorClass, &record.FraudFlag,
		&record.Segments, &record.CostMinor, &record.Currency, &record.Carrier,
		&record.CarrierRef, &record.DeliveredChannel, &record.CreatedAt, &record.SentAt,
		&record.DeliveredAt, &record.UpdatedAt, &record.Simulated, &record.RouteID,
		&record.ReadAt, &record.DLRReceivedAt, &record.OTP, &record.RenderedText,
		&record.FallbackReason, &record.ProviderBilling)
	if err != nil {
		return MessageRecord{}, ErrNotFound
	}
	record.TenantID = tenantID
	return record, nil
}

// RollupRow is one hourly aggregate. Rollups are permanent while raw rows age
// out, so every analytics read comes from here.
type RollupRow struct {
	TenantID     uuid.UUID
	Hour         time.Time
	Channel      string
	Country      string
	Status       string
	MessageCount uint64
	SegmentCount uint64
	CostMinor    int64
	Currency     string
}

func InsertRollups(ctx context.Context, conn driver.Conn, rows []RollupRow) error {
	if len(rows) == 0 {
		return nil
	}
	batch, err := conn.PrepareBatch(ctx, `INSERT INTO message_rollup_hourly`)
	if err != nil {
		return fmt.Errorf("store: prepare rollup batch: %w", err)
	}
	for _, row := range rows {
		if err := batch.Append(row.TenantID, row.Hour, row.Channel, row.Country,
			row.Status, row.MessageCount, row.SegmentCount, row.CostMinor,
			row.Currency); err != nil {
			return fmt.Errorf("store: append rollup: %w", err)
		}
	}
	if err := batch.Send(); err != nil {
		return fmt.Errorf("store: send rollup batch: %w", err)
	}
	return nil
}

// FindStaleMessages returns messages that a carrier accepted but never reported
// on, older than the validity window. It deliberately runs unscoped across every
// tenant: the reconciler is a system process, not a request, and a tenant whose
// carrier went silent is precisely the tenant who cannot ask for their money
// back themselves.
//
// Only messages created within lookback of the cutoff are read. Unbounded, this
// read every row of every tenant through FINAL every fifteen minutes; at
// crores of messages a day that is the whole table, every time. Older ones are
// the reconciler's catch-up, which walks the rest of the table a band at a
// time with FindStaleMessagesBetween.
func FindStaleMessages(ctx context.Context, conn driver.Conn,
	olderThan time.Time, lookback time.Duration, limit int) ([]MessageRecord, error) {

	return FindStaleMessagesBetween(ctx, conn, olderThan.Add(-lookback), olderThan, olderThan, limit)
}

// FindStaleMessagesBetween returns messages created in [from, to) that are
// still held — queued, submitted or accepted — and last moved before olderThan,
// least recently moved first.
func FindStaleMessagesBetween(ctx context.Context, conn driver.Conn,
	from, to, olderThan time.Time, limit int) ([]MessageRecord, error) {

	if limit <= 0 {
		return nil, nil
	}
	rows, err := conn.Query(ctx, `
		SELECT tenant_id, id, status, segments, cost_minor, currency, campaign_id,
		       channel, country, sender_header, msisdn, created_at, version
		FROM messages FINAL
		WHERE created_at >= ? AND created_at < ?
		  AND status IN ('queued', 'submitted', 'accepted') AND updated_at < ?
		ORDER BY updated_at ASC
		LIMIT ?`, from, to, olderThan, limit)
	if err != nil {
		return nil, fmt.Errorf("store: find stale messages: %w", err)
	}
	defer rows.Close()

	var out []MessageRecord
	for rows.Next() {
		var record MessageRecord
		if err := rows.Scan(&record.TenantID, &record.ID, &record.Status,
			&record.Segments, &record.CostMinor, &record.Currency, &record.CampaignID,
			&record.Channel, &record.Country, &record.SenderHeader, &record.Msisdn,
			&record.CreatedAt, &record.Version); err != nil {
			return nil, fmt.Errorf("store: scan stale message: %w", err)
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

// HeldMessages returns messages created in [from, to) whose newest version is
// still held — queued, submitted or accepted — in primary-key order, after
// the key after (nil to start at the beginning), at most limit of them. read
// is how many rows ClickHouse read to answer, which is what the query cost.
//
// This is the reconciler's incremental read: it walks a slice once, a page at
// a time, rather than re-reading a 6 h band per call (review-sendpath-money
// finding 3). FINAL stays: within a slice it streams in key order with bounded
// memory, where a GROUP BY id with argMax(status, version) would hold every
// message of the slice in a hash table. Partitions are by day and a message
// never spans two, so FINAL need not merge across them.
func HeldMessages(ctx context.Context, conn driver.Conn, from, to time.Time, after *MessageKey,
	limit int) ([]MessageRecord, uint64, error) {

	var out []MessageRecord
	// Progress arrives on the driver's reading goroutine.
	var read atomic.Uint64
	if limit <= 0 || !from.Before(to) {
		return nil, 0, nil
	}
	// Times are written out to the millisecond: a bound time.Time is sent to
	// the second (see loadMessageStateChunk).
	cursor := ""
	if after != nil {
		// ClickHouse's own UUID order on both sides (it is not the text's),
		// so the cursor and the ORDER BY always agree.
		cursor = fmt.Sprintf(`AND (tenant_id > toUUID('%[1]s') OR (tenant_id = toUUID('%[1]s') AND
		       (created_at > %[2]s OR (created_at = %[2]s AND id > toUUID('%[3]s')))))`,
			after.TenantID, clickhouseMillis(after.CreatedAt), after.ID)
	}
	progress := clickhouse.Context(ctx, clickhouse.WithProgress(func(p *clickhouse.Progress) {
		read.Add(p.Rows)
	}))
	rows, err := conn.Query(progress, `
		SELECT tenant_id, id, status, segments, cost_minor, currency, campaign_id,
		       channel, country, sender_header, msisdn, created_at, updated_at, version
		FROM messages FINAL
		WHERE created_at >= `+clickhouseMillis(from)+` AND created_at < `+clickhouseMillis(to)+`
		  `+cursor+`
		  AND status IN ('queued', 'submitted', 'accepted')
		ORDER BY tenant_id, created_at, id
		LIMIT ?
		SETTINGS do_not_merge_across_partitions_select_final = 1`, limit)
	if err != nil {
		return nil, read.Load(), fmt.Errorf("store: held messages: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var record MessageRecord
		if err := rows.Scan(&record.TenantID, &record.ID, &record.Status,
			&record.Segments, &record.CostMinor, &record.Currency, &record.CampaignID,
			&record.Channel, &record.Country, &record.SenderHeader, &record.Msisdn,
			&record.CreatedAt, &record.UpdatedAt, &record.Version); err != nil {
			return nil, read.Load(), fmt.Errorf("store: scan held message: %w", err)
		}
		out = append(out, record)
	}
	if err := rows.Err(); err != nil {
		return nil, read.Load(), fmt.Errorf("store: held messages: %w", err)
	}
	return out, read.Load(), nil
}

// MessageExists reports whether a message has a row, looking only at messages
// created since since (a minute's slack is allowed for the bound's rounding).
func MessageExists(ctx context.Context, conn driver.Conn, tenantID, messageID uuid.UUID,
	since time.Time) (bool, error) {

	var n uint64
	if err := conn.QueryRow(ctx, `
		SELECT count() FROM messages
		WHERE tenant_id = ? AND created_at >= ? AND id = ?`,
		tenantID, since.Add(-time.Minute), messageID).Scan(&n); err != nil {
		return false, fmt.Errorf("store: message exists: %w", err)
	}
	return n > 0, nil
}

// CampaignCounts is the delivery breakdown shown on a campaign's detail page.
type CampaignCounts struct {
	Queued    int
	Sent      int
	Delivered int
	Failed    int
	Rejected  int
	Read      int
}

// CountCampaignMessages groups a campaign's messages by contract status.
//
// Read from campaign_counts, which sums every transition's +1 and -1 as its
// event is written. Counting the message rows themselves (FINAL, one row per
// message) read the tenant's whole history on every poll, because messages are
// sorted by tenant and time, not by campaign.
func CountCampaignMessages(ctx context.Context, conn driver.Conn, tenantID,
	campaignID uuid.UUID) (CampaignCounts, error) {

	counts, err := CountCampaignMessagesForPage(ctx, conn, tenantID, []uuid.UUID{campaignID})
	if err != nil {
		return CampaignCounts{}, err
	}
	return counts[campaignID], nil
}

// addTo folds one internal state into its contract bucket.
//
// The same collapse the message log uses, in one place, so the campaign page
// and the message list can never disagree about one message.
func (c *CampaignCounts) addTo(status string, total int) {
	switch status {
	case "queued", "submitting":
		c.Queued += total
	case "submitted", "accepted":
		c.Sent += total
	case "delivered":
		c.Delivered += total
	case "undelivered", "carrier_rejected", "expired":
		c.Failed += total
	// Refusals are their own bucket. Folded into failed, a campaign stopped by
	// one unregistered template read as a delivery problem — which sends
	// someone to look at carrier health for something they could fix in their
	// own template settings.
	case "rejected":
		c.Rejected += total
	}
}

// CountCampaignMessagesForPage groups the messages of SEVERAL campaigns by
// contract status, in one query.
//
// One query rather than one per campaign, and the difference is not marginal.
// The campaigns list rendered a page of twenty by asking ClickHouse twenty
// separate times; with a pool of sixteen connections, 128 concurrent readers
// put 2,560 queries in flight and the endpoint fell from 565 requests a second
// to 2.2. The N+1 was invisible at one reader and total at a hundred.
//
// Same status collapse as the single-campaign form, sharing addTo, so the list
// and the detail page can never disagree about one message.
func CountCampaignMessagesForPage(ctx context.Context, conn driver.Conn,
	tenantID uuid.UUID, campaignIDs []uuid.UUID) (map[uuid.UUID]CampaignCounts, error) {

	out := map[uuid.UUID]CampaignCounts{}
	if len(campaignIDs) == 0 {
		return out, nil
	}
	rows, err := conn.Query(ctx, `
		SELECT campaign_id, status, sum(delta) FROM campaign_counts
		WHERE tenant_id = ? AND campaign_id IN (?)
		GROUP BY campaign_id, status`, tenantID, campaignIDs)
	if err != nil {
		return nil, fmt.Errorf("store: count campaign messages for page: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var campaignID uuid.UUID
		var status string
		var total int64
		if err := rows.Scan(&campaignID, &status, &total); err != nil {
			return nil, fmt.Errorf("store: scan campaign page count: %w", err)
		}
		counts := out[campaignID]
		counts.addTo(status, int(total))
		out[campaignID] = counts
	}
	return out, rows.Err()
}

// FindMessageTenant resolves which tenant owns a message.
//
// Delivery reports arrive carrying a carrier reference and our message id, but
// no tenant — the carrier has no concept of one. Every settlement path needs
// the tenant before it can scope anything, so this lookup deliberately runs
// unscoped, and it returns ONLY the tenant id so a caller cannot use it to read
// another tenant's message content.
func FindMessageTenant(ctx context.Context, conn driver.Conn, messageID uuid.UUID) (uuid.UUID, error) {
	var tenantID uuid.UUID
	err := conn.QueryRow(ctx,
		`SELECT tenant_id FROM messages WHERE id = ? LIMIT 1`, messageID).Scan(&tenantID)
	if err != nil {
		return uuid.Nil, ErrNotFound
	}
	return tenantID, nil
}

// FindMessageByCarrierRef resolves a message from the carrier's OWN id.
//
// This exists because Airtel's webhooks carry no field we control. Their
// delivery events quote the messageRequestId they issued at submit time and
// nothing else, so the only way back to a Relay message — and therefore to the
// tenant whose wallet is holding money against it — is the carrier reference we
// stored alongside it.
//
// Vi needs none of this: it lets the sender supply the message id, so Relay
// sends its own uuid and gets it back. Both paths end in the same settlement
// code; only the lookup differs.
//
// An empty carrier reference matches nothing on purpose. Every message that has
// not reached a carrier has a null one, and a blank lookup would otherwise pick
// an arbitrary unsent message and settle it.
//
// carrier scopes the match to one operator, and an SMPP receipt must always
// give it: operators number messages independently, so Airtel and Jio can both
// issue 4471902, and an unscoped match settles whichever row was written last —
// possibly another tenant's, moving money on the wrong account. Empty matches
// any carrier, for the RCS webhooks, whose references are ids their vendor
// issues and are unique across it.
func FindMessageByCarrierRef(ctx context.Context, conn driver.Conn,
	carrier, carrierRef string) (tenantID uuid.UUID, messageID uuid.UUID, err error) {

	if carrierRef == "" {
		return uuid.Nil, uuid.Nil, ErrNotFound
	}
	// ReplacingMergeTree keeps every version until a merge runs, so an
	// un-merged message has several rows and an unqualified read could return
	// the pre-submit one, whose carrier_ref is null. Ordering by version picks
	// the newest.
	err = conn.QueryRow(ctx, `
		SELECT tenant_id, id FROM messages
		 WHERE carrier_ref = ? AND (? = '' OR carrier = ?)
		 ORDER BY version DESC
		 LIMIT 1`, carrierRef, carrier, carrier).Scan(&tenantID, &messageID)
	if err != nil {
		return uuid.Nil, uuid.Nil, ErrNotFound
	}
	return tenantID, messageID, nil
}

// DispatchedRecipients reads one page of the recipients a campaign actually
// reached, newest first, with the message each became.
//
// READ, NOT DERIVED, and that is the whole difference between this and
// ListCancelledRecipients. A message row for this campaign IS the record that
// this address was reached; there is no better evidence and nothing to
// reconstruct it from. The audience list is mutable, consent is mutable, and
// the dispatch cursor is a position in a list that may since have changed —
// none of which can revise what was sent. Deriving this half from the audience
// meant a contact who opted out AFTER receiving a message disappeared from the
// campaign's own account of what it did, permanently, and a campaign that ran
// before the consent rule existed reported 0 recipients against 2,500 rows.
//
// total counts the whole campaign rather than the page, so a caller paging
// through knows how many rows are behind the twenty it was given.
func DispatchedRecipients(ctx context.Context, conn driver.Conn,
	tenantID, campaignID uuid.UUID, offset, limit int) ([]DispatchedRecipient, int, error) {

	if limit <= 0 || limit > 200 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	var total uint64
	if err := conn.QueryRow(ctx, `
		SELECT count() FROM messages FINAL
		WHERE tenant_id = ? AND campaign_id = ?`,
		tenantID, campaignID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("store: count dispatched recipients: %w", err)
	}

	rows, err := conn.Query(ctx, `
		SELECT id, msisdn, coalesce(email, '')
		FROM messages FINAL
		WHERE tenant_id = ? AND campaign_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?`, tenantID, campaignID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("store: dispatched recipients: %w", err)
	}
	defer rows.Close()

	out := []DispatchedRecipient{}
	for rows.Next() {
		var recipient DispatchedRecipient
		var msisdn, email string
		if err := rows.Scan(&recipient.MessageID, &msisdn, &email); err != nil {
			return nil, 0, fmt.Errorf("store: scan dispatched recipient: %w", err)
		}
		// An email campaign addresses the mailbox; everything else the number.
		recipient.Identity = msisdn
		if email != "" {
			recipient.Identity = email
		}
		out = append(out, recipient)
	}
	return out, int(total), rows.Err()
}

// DispatchedRecipient is one address a campaign reached and the message it
// became. The contact id is filled in separately, from Postgres, because the
// message log stores the address rather than a foreign key.
type DispatchedRecipient struct {
	Identity  string
	MessageID uuid.UUID
}
