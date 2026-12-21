package outcomes

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// ColumnDDL creates the column-store table. Sorted by (send, seq), the send id
// and position compress to almost nothing (Delta), and the outcome column is
// long runs of "delivered" (ZSTD). ReplacingMergeTree keeps one row per key,
// and the deduplication window makes a retried batch (same token) a no-op.
// DeliveryMinute is cleared after minuteTTLDays; the outcome stays for the
// table's retention.
func ColumnDDL(table string, minuteTTLDays, retentionDays int) string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %[1]s
(
    send     UInt64 CODEC(Delta, ZSTD(3)),
    seq      UInt32 CODEC(Delta, ZSTD(3)),
    day      Date   CODEC(Delta, ZSTD(3)),
    outcome  UInt16 CODEC(ZSTD(22)),
    delivery_minute UInt16 DEFAULT 0 CODEC(ZSTD(22)) TTL day + INTERVAL %[2]d DAY
)
ENGINE = ReplacingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (send, seq)
TTL day + INTERVAL %[3]d DAY
SETTINGS non_replicated_deduplication_window = 10000`, table, minuteTTLDays, retentionDays)
}

// ColumnStore is the ClickHouse adapter over the ColumnDDL table.
type ColumnStore struct {
	Conn  driver.Conn
	Table string
}

var _ Store = (*ColumnStore)(nil)

// insertContext disables async insert (its deduplication works differently)
// and sets the batch token, so a retried batch is dropped by the server.
func insertContext(ctx context.Context, batchID string) context.Context {
	return clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{
		"async_insert":               0,
		"insert_deduplicate":         1,
		"insert_deduplication_token": batchID,
	}))
}

func (s *ColumnStore) Write(ctx context.Context, batchID string, records []Record) error {
	if len(records) == 0 {
		return nil
	}
	batch, err := s.Conn.PrepareBatch(insertContext(ctx, batchID),
		"INSERT INTO "+s.Table+" (send, seq, day, outcome, delivery_minute)")
	if err != nil {
		return fmt.Errorf("outcomes: prepare: %w", err)
	}
	sends := make([]uint64, len(records))
	seqs := make([]uint32, len(records))
	days := make([]time.Time, len(records))
	outs := make([]uint16, len(records))
	mins := make([]uint16, len(records))
	for i, r := range records {
		sends[i], seqs[i], days[i], outs[i], mins[i] = r.Send, r.Seq, dayTime(r.Day), uint16(r.Outcome), r.DeliveryMinute
	}
	// Columnar append: one call per column instead of one per row.
	for i, col := range []any{sends, seqs, days, outs, mins} {
		if err := batch.Column(i).Append(col); err != nil {
			return fmt.Errorf("outcomes: append column %d: %w", i, err)
		}
	}
	if err := batch.Send(); err != nil {
		return fmt.Errorf("outcomes: insert: %w", err)
	}
	return nil
}

func (s *ColumnStore) Lookup(ctx context.Context, keys []Key) (map[Key]Record, error) {
	out := make(map[Key]Record, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	tuples := make([]string, len(keys))
	for i, k := range keys {
		tuples[i] = fmt.Sprintf("(%d,%d)", k.Send, k.Seq)
	}
	rows, err := s.Conn.Query(ctx, "SELECT send, seq, toUInt16(day), outcome, delivery_minute FROM "+
		s.Table+" FINAL WHERE (send, seq) IN ("+strings.Join(tuples, ",")+")")
	if err != nil {
		return nil, fmt.Errorf("outcomes: lookup: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r Record
		var o uint16
		if err := rows.Scan(&r.Send, &r.Seq, &r.Day, &o, &r.DeliveryMinute); err != nil {
			return nil, fmt.Errorf("outcomes: scan: %w", err)
		}
		r.Outcome = Outcome(o)
		out[r.Key] = r
	}
	return out, rows.Err()
}

func (s *ColumnStore) Summary(ctx context.Context, send uint64) (map[Outcome]uint64, error) {
	rows, err := s.Conn.Query(ctx, "SELECT outcome, count() FROM "+s.Table+" FINAL WHERE send = ? GROUP BY outcome", send)
	if err != nil {
		return nil, fmt.Errorf("outcomes: summary: %w", err)
	}
	defer rows.Close()
	out := map[Outcome]uint64{}
	for rows.Next() {
		var o uint16
		var n uint64
		if err := rows.Scan(&o, &n); err != nil {
			return nil, err
		}
		out[Outcome(o)] = n
	}
	return out, rows.Err()
}

// BitmapDDL creates the bitmap alternative: per send and outcome, the set of
// positions as a Roaring bitmap. Inserts go to a Null table; a materialized
// view folds them into the bitmaps. OR-ing a position in twice changes
// nothing, so duplicates cannot exist by construction.
func BitmapDDL(table string) []string {
	return []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %[1]s
(
    send    UInt64,
    outcome UInt16,
    day     Date,
    seqs    AggregateFunction(groupBitmap, UInt32)
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (send, outcome)`, table),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %[1]s_in
(send UInt64, seq UInt32, day Date, outcome UInt16) ENGINE = Null`, table),
		fmt.Sprintf(`CREATE MATERIALIZED VIEW IF NOT EXISTS %[1]s_mv TO %[1]s AS
SELECT send, outcome, min(day) AS day, groupBitmapState(seq) AS seqs
FROM %[1]s_in GROUP BY send, outcome`, table),
	}
}

// BitmapStore is the bitmap adapter. It keeps the outcome only (no delivery
// minute): a message is in exactly one outcome's bitmap.
type BitmapStore struct {
	Conn  driver.Conn
	Table string
}

var _ Store = (*BitmapStore)(nil)

func (s *BitmapStore) Write(ctx context.Context, batchID string, records []Record) error {
	if len(records) == 0 {
		return nil
	}
	batch, err := s.Conn.PrepareBatch(insertContext(ctx, batchID),
		"INSERT INTO "+s.Table+"_in (send, seq, day, outcome)")
	if err != nil {
		return fmt.Errorf("outcomes: prepare: %w", err)
	}
	for _, r := range records {
		if err := batch.Append(r.Send, r.Seq, dayTime(r.Day), uint16(r.Outcome)); err != nil {
			return fmt.Errorf("outcomes: append: %w", err)
		}
	}
	return batch.Send()
}

func (s *BitmapStore) Lookup(ctx context.Context, keys []Key) (map[Key]Record, error) {
	out := make(map[Key]Record, len(keys))
	for _, k := range keys {
		rows, err := s.Conn.Query(ctx, "SELECT outcome FROM "+s.Table+
			" WHERE send = ? GROUP BY outcome HAVING bitmapContains(groupBitmapMergeState(seqs), toUInt32(?))", k.Send, k.Seq)
		if err != nil {
			return nil, fmt.Errorf("outcomes: lookup: %w", err)
		}
		for rows.Next() {
			var o uint16
			if err := rows.Scan(&o); err != nil {
				rows.Close()
				return nil, err
			}
			// Highest status wins if a message was recorded twice (e.g.
			// expired, then a late delivery receipt).
			if prev, ok := out[k]; !ok || Outcome(o).Status() == Delivered || prev.Outcome < Outcome(o) {
				out[k] = Record{Key: k, Outcome: Outcome(o)}
			}
		}
		rows.Close()
	}
	return out, nil
}

func (s *BitmapStore) Summary(ctx context.Context, send uint64) (map[Outcome]uint64, error) {
	rows, err := s.Conn.Query(ctx, "SELECT outcome, groupBitmapMerge(seqs) FROM "+s.Table+" WHERE send = ? GROUP BY outcome", send)
	if err != nil {
		return nil, fmt.Errorf("outcomes: summary: %w", err)
	}
	defer rows.Close()
	out := map[Outcome]uint64{}
	for rows.Next() {
		var o uint16
		var n uint64
		if err := rows.Scan(&o, &n); err != nil {
			return nil, err
		}
		out[Outcome(o)] = n
	}
	return out, rows.Err()
}

// dayTime converts days since the epoch to the time the Date column expects.
func dayTime(day uint16) time.Time { return time.Unix(int64(day)*86400, 0).UTC() }
