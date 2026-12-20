package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/google/uuid"
)

// MessageRef ties an operator's own id for a message back to the message: the
// only thing a delivery receipt names. Key is "<CARRIER>:<operator id>".
type MessageRef struct {
	Key       string
	TenantID  uuid.UUID
	MessageID uuid.UUID
	CreatedAt time.Time
	// Record, when set, is the accepted row the ref points at, held in
	// RecentSends once written. It is not stored in ClickHouse.
	Record *MessageRecord
}

// RefKey is the lookup key for an operator's id. Operators number messages
// independently, so the carrier is part of the key: Airtel and Jio can both
// issue 4471902.
func RefKey(carrier, ref string) string { return carrier + ":" + ref }

// MessageWrite is everything one sender wants written for its messages.
type MessageWrite struct {
	Records []MessageRecord
	Events  []MessageEvent
	Rollups []RollupRow
	Refs    []MessageRef
}

func (w MessageWrite) empty() bool {
	return len(w.Records)+len(w.Events)+len(w.Rollups)+len(w.Refs) == 0
}

// MessageWriter gathers the message writes of every campaign, send and receipt
// in the process into a few large ClickHouse inserts.
//
// Each page and each receipt used to insert its own three parts. At thousands
// of messages a second that is thousands of tiny parts a second, and the
// merges rewriting them used more CPU than the sends: 6,568 parts for 30,000
// rows in one measured run. Gathered here, it is one part per table per flush.
//
// Write returns once its rows are durable, so callers keep the guarantee they
// had: nothing is submitted before its queued row exists, and a receipt is not
// acknowledged as settled before its row is written. Refs are written after the
// rows they point at, so a receipt that finds its ref always finds its row.
type MessageWriter struct {
	conn     func(context.Context) (driver.Conn, error)
	requests chan writeRequest
	interval time.Duration
	maxRows  int
	// later counts writes nobody waits for; Run finishes them before it stops.
	later  sync.WaitGroup
	recent *RecentSends
}

// Recent is what the writer has written lately, for receipts to settle from.
func (w *MessageWriter) Recent() *RecentSends {
	if w == nil {
		return nil
	}
	return w.recent
}

// WriteLater writes without the caller waiting, and reports a failure to
// failed. Run does not stop until every such write has landed or failed.
func (w *MessageWriter) WriteLater(write MessageWrite, failed func(error)) {
	w.later.Add(1)
	go func() {
		defer w.later.Done()
		if err := w.Write(context.Background(), write); err != nil && failed != nil {
			failed(err)
		}
	}()
}

type writeRequest struct {
	write MessageWrite
	done  chan error
}

// recentSendsHeld is how many accepted messages are held for their receipts:
// about 8.6 seconds at 11,600 a second, roughly 100 MB. 300k measured slower:
// the collector's scan of the held rows cost more than the reads it saved.
const recentSendsHeld = 100_000

// NewMessageWriter writes through conn, flushing every interval or once
// maxRows are waiting, whichever comes first.
func NewMessageWriter(conn func(context.Context) (driver.Conn, error),
	interval time.Duration, maxRows int) *MessageWriter {

	return &MessageWriter{conn: conn, requests: make(chan writeRequest, 4096),
		interval: interval, maxRows: maxRows, recent: NewRecentSends(recentSendsHeld)}
}

// Write queues the rows and waits until they are written.
func (w *MessageWriter) Write(ctx context.Context, write MessageWrite) error {
	if write.empty() {
		return nil
	}
	request := writeRequest{write: write, done: make(chan error, 1)}
	select {
	case w.requests <- request:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-request.done:
		return err
	case <-ctx.Done():
		// The rows are still written: the caller only stopped waiting.
		return ctx.Err()
	}
}

// Run flushes until ctx ends, then writes what is still waiting and returns.
func (w *MessageWriter) Run(ctx context.Context) {
	var pending []writeRequest
	rows := 0
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	flush := func() {
		if len(pending) == 0 {
			return
		}
		// A ClickHouse blip is retried before anyone is told: every writer
		// in the process is waiting on this flush.
		err := w.flush(context.WithoutCancel(ctx), pending)
		for wait := time.Second; err != nil && wait <= 4*time.Second; wait *= 2 {
			time.Sleep(wait)
			err = w.flush(context.WithoutCancel(ctx), pending)
		}
		for _, request := range pending {
			request.done <- err
		}
		pending, rows = nil, 0
	}
	for {
		select {
		case request := <-w.requests:
			if len(pending) == 0 {
				timer.Reset(w.interval)
			}
			pending = append(pending, request)
			rows += len(request.write.Records) + len(request.write.Events)
			if rows >= w.maxRows {
				// Take everything already waiting too. Flushing only the first
				// maxRows capped every insert at that size while the queue grew
				// behind it, and the one writer fell behind under API load.
			drain:
				for {
					select {
					case more := <-w.requests:
						pending = append(pending, more)
					default:
						break drain
					}
				}
				timer.Stop()
				flush()
			}
		case <-timer.C:
			flush()
		case <-ctx.Done():
			// Writes nobody waits for are still served, each flushed as it
			// comes — they may be waiting on a flush themselves — until all of
			// them are in.
			timer.Stop()
			flush()
			landed := make(chan struct{})
			go func() { w.later.Wait(); close(landed) }()
			for {
				select {
				case request := <-w.requests:
					pending = append(pending, request)
					flush()
				case <-landed:
					for {
						select {
						case request := <-w.requests:
							pending = append(pending, request)
						default:
							flush()
							return
						}
					}
				}
			}
		}
	}
}

func (w *MessageWriter) flush(ctx context.Context, pending []writeRequest) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	conn, err := w.conn(ctx)
	if err != nil {
		return err
	}
	var all MessageWrite
	var records, events, rollups, refs int
	for _, request := range pending {
		records += len(request.write.Records)
		events += len(request.write.Events)
		rollups += len(request.write.Rollups)
		refs += len(request.write.Refs)
	}
	all.Records = make([]MessageRecord, 0, records)
	all.Events = make([]MessageEvent, 0, events)
	all.Rollups = make([]RollupRow, 0, rollups)
	all.Refs = make([]MessageRef, 0, refs)
	for _, request := range pending {
		all.Records = append(all.Records, request.write.Records...)
		all.Events = append(all.Events, request.write.Events...)
		all.Rollups = append(all.Rollups, request.write.Rollups...)
		all.Refs = append(all.Refs, request.write.Refs...)
	}
	if err := InsertMessages(ctx, conn, all.Records); err != nil {
		return err
	}
	if err := InsertMessageEvents(ctx, conn, all.Events); err != nil {
		return err
	}
	if err := InsertRollups(ctx, conn, SumRollups(all.Rollups)); err != nil {
		return err
	}
	if err := InsertMessageRefs(ctx, conn, all.Refs); err != nil {
		return err
	}
	// Before anyone waiting is told: a settler that wrote a row reads it back
	// from here on its next batch.
	w.recent.landed(all.Records, all.Refs)
	return nil
}

// SumRollups folds rollup rows that share a key into one. The table sums them
// anyway; folding first sends one row per hour and status instead of one per
// message.
func SumRollups(rows []RollupRow) []RollupRow {
	type key struct {
		tenant                             uuid.UUID
		hour                               time.Time
		channel, country, status, currency string
	}
	index := map[key]int{}
	var out []RollupRow
	for _, row := range rows {
		k := key{row.TenantID, row.Hour, row.Channel, row.Country, row.Status, row.Currency}
		if i, ok := index[k]; ok {
			out[i].MessageCount += row.MessageCount
			out[i].SegmentCount += row.SegmentCount
			out[i].CostMinor += row.CostMinor
			continue
		}
		index[k] = len(out)
		out = append(out, row)
	}
	return out
}

// InsertMessageRefs records operators' ids for their messages.
func InsertMessageRefs(ctx context.Context, conn driver.Conn, refs []MessageRef) error {
	if len(refs) == 0 {
		return nil
	}
	batch, err := conn.PrepareBatch(ctx, `INSERT INTO message_refs (key, tenant_id, message_id, created_at)`)
	if err != nil {
		return fmt.Errorf("store: prepare ref batch: %w", err)
	}
	for _, ref := range refs {
		if err := batch.Append(ref.Key, ref.TenantID, ref.MessageID, ref.CreatedAt); err != nil {
			return fmt.Errorf("store: append ref: %w", err)
		}
	}
	if err := batch.Send(); err != nil {
		return fmt.Errorf("store: send ref batch: %w", err)
	}
	return nil
}

// FindMessageRefs resolves operators' ids in one round trip. Keys that match
// nothing are absent from the result.
func FindMessageRefs(ctx context.Context, conn driver.Conn, keys []string) (map[string]MessageRef, error) {
	found := map[string]MessageRef{}
	for start := 0; start < len(keys); start += statementKeys {
		if err := findMessageRefChunk(ctx, conn, keys[start:min(start+statementKeys, len(keys))], found); err != nil {
			return nil, err
		}
	}
	return found, nil
}

func findMessageRefChunk(ctx context.Context, conn driver.Conn, keys []string, found map[string]MessageRef) error {
	if len(keys) == 0 {
		return nil
	}
	// One placeholder per key: a bound slice is sent as a single array, which
	// IN compares against as one value and matches nothing. Keys are operator
	// data, so they are bound, never spliced in.
	args := make([]any, len(keys))
	for i, key := range keys {
		args[i] = key
	}
	rows, err := conn.Query(ctx, `SELECT key, tenant_id, message_id, created_at
		FROM message_refs WHERE key IN (`+strings.TrimSuffix(strings.Repeat("?,", len(keys)), ",")+`)`, args...)
	if err != nil {
		return fmt.Errorf("store: find refs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var ref MessageRef
		if err := rows.Scan(&ref.Key, &ref.TenantID, &ref.MessageID, &ref.CreatedAt); err != nil {
			return fmt.Errorf("store: scan ref: %w", err)
		}
		found[ref.Key] = ref
	}
	return rows.Err()
}

// errNoWriter is returned by WriteMessages's callers when neither a writer nor
// a connection is available.
var errNoWriter = errors.New("store: no ClickHouse writer")

// WriteMessages writes through w when there is one and straight to conn when
// not — tests and one-off tools write directly.
func WriteMessages(ctx context.Context, w *MessageWriter, conn driver.Conn, write MessageWrite) error {
	if w != nil {
		return w.Write(ctx, write)
	}
	if conn == nil {
		return errNoWriter
	}
	if err := InsertMessages(ctx, conn, write.Records); err != nil {
		return err
	}
	if err := InsertMessageEvents(ctx, conn, write.Events); err != nil {
		return err
	}
	if err := InsertRollups(ctx, conn, SumRollups(write.Rollups)); err != nil {
		return err
	}
	return InsertMessageRefs(ctx, conn, write.Refs)
}

// AlreadyMessaged reports which of these recipients — numbers or addresses —
// already have a message in the campaign since it started sending.
func AlreadyMessaged(ctx context.Context, conn driver.Conn, tenantID, campaignID uuid.UUID,
	since time.Time, recipients []string) (map[string]bool, error) {

	found := map[string]bool{}
	if len(recipients) == 0 {
		return found, nil
	}
	args := []any{tenantID, since, campaignID}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(recipients)), ",")
	for _, recipient := range recipients {
		args = append(args, recipient)
	}
	for _, recipient := range recipients {
		args = append(args, recipient)
	}
	rows, err := conn.Query(ctx, `
		SELECT DISTINCT msisdn, ifNull(email, '') FROM messages
		WHERE tenant_id = ? AND created_at >= ? AND campaign_id = ?
		  AND (msisdn IN (`+marks+`) OR email IN (`+marks+`))`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: already messaged: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var msisdn, email string
		if err := rows.Scan(&msisdn, &email); err != nil {
			return nil, err
		}
		found[msisdn], found[email] = true, true
	}
	delete(found, "")
	return found, rows.Err()
}

// FindMessagesByCarrierRefs finds messages by operator id across carriers, for
// receipts whose ref was never recorded on its own. Keyed "CARRIER:ref".
// Bounded to messages created since since: the carrier_ref index is a bloom
// filter over the whole table, and the receipt window is all that matters.
func FindMessagesByCarrierRefs(ctx context.Context, conn driver.Conn, refs []string,
	since time.Time) (map[string]MessageRef, error) {

	found := map[string]MessageRef{}
	for start := 0; start < len(refs); start += statementKeys {
		chunk := refs[start:min(start+statementKeys, len(refs))]
		args := []any{since}
		for _, ref := range chunk {
			args = append(args, ref)
		}
		rows, err := conn.Query(ctx, `
			SELECT carrier, assumeNotNull(carrier_ref), tenant_id, id, created_at
			FROM messages
			WHERE created_at >= ? AND carrier_ref IN (`+strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")+`)
			ORDER BY version DESC`, args...)
		if err != nil {
			return nil, fmt.Errorf("store: find messages by carrier refs: %w", err)
		}
		for rows.Next() {
			var carrier, ref string
			var hit MessageRef
			if err := rows.Scan(&carrier, &ref, &hit.TenantID, &hit.MessageID, &hit.CreatedAt); err != nil {
				rows.Close()
				return nil, err
			}
			key := strings.ToUpper(carrier) + ":" + ref
			if _, seen := found[key]; !seen {
				found[key] = hit
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return found, nil
}
