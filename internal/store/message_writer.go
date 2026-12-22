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
	// interval is the linger: how long an idle writer holds its first rows
	// for company. Zero flushes at once.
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
	// arrived is when Run took the request in; the linger counts from the
	// oldest waiting one.
	arrived time.Time
}

// recentSendsHeld is how many accepted messages are held for their receipts:
// about 8.6 seconds at 11,600 a second, roughly 100 MB. 300k measured slower:
// the collector's scan of the held rows cost more than the reads it saved.
const recentSendsHeld = 100_000

// DefaultWriteLinger is the linger the process's shared writer uses:
// CLICKHOUSE_WRITE_LINGER, 100 ms unless set (see Run for why). Set once at
// boot, before StartSettlement builds the writer; zero is the old behaviour,
// a flush as soon as rows wait.
var DefaultWriteLinger = 100 * time.Millisecond

// lingerEnoughRows is the size (messages plus events) at which one write is a
// decent ClickHouse part by itself and skips the linger: a campaign page of
// 500 messages and their 500 events. ClickHouse's own guidance is inserts of
// at least 1,000 rows.
const lingerEnoughRows = 1_000

// NewMessageWriter writes through conn with group commit: a flush starts once
// something waits and no flush is running; whatever arrives while one runs is
// gathered and written by the next, up to maxRows rows (messages plus events)
// per flush. linger, when above zero, lets a small write wait up to that long,
// counted from when it arrived, for company before it is flushed; zero
// flushes at once. See Run.
func NewMessageWriter(conn func(context.Context) (driver.Conn, error),
	linger time.Duration, maxRows int) *MessageWriter {

	return &MessageWriter{conn: conn, requests: make(chan writeRequest, 4096),
		interval: linger, maxRows: max(maxRows, 1), recent: NewRecentSends(recentSendsHeld)}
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

func (r writeRequest) rows() int { return len(r.write.Records) + len(r.write.Events) }

// takeBatch splits off the next flush: requests in arrival order up to maxRows
// rows, and always at least one, so a request larger than the cap still goes
// (alone) rather than waiting forever.
func takeBatch(pending []writeRequest, maxRows int) (taken, rest []writeRequest) {
	rows := 0
	for i, request := range pending {
		if i > 0 && rows+request.rows() > maxRows {
			return pending[:i], pending[i:]
		}
		rows += request.rows()
	}
	return pending, nil
}

// Run writes until ctx ends, then writes what is still waiting and returns.
//
// Group commit. The writer used to flush on a 100 ms tick or once 1,000 rows
// waited, then took everything queued. Under ten campaigns every page (500
// messages plus their events) crossed 1,000 rows by itself, so each page became
// its own small insert per table and ClickHouse spent its CPU merging them:
// 17,773 msg/s on the integration build, against 21,144 for the same build
// flushing on a 10 ms timer (2 vCPU, fake SMSC at 30 ms, 20 Dec 2026). Now one
// flush runs at a time: it starts once rows wait and nothing is running, and
// every write that arrives meanwhile joins the next one, up to maxRows, which
// also stops a backlog from becoming one giant insert that holds every waiter
// for its whole duration.
//
// The linger. With nothing else, a flush started the moment any row waited,
// so the API path (small coalesced batches, small settler batches, ~3.3 row
// versions per message) made a new part per table per flush: about 4 new
// parts a second per table, every row rewritten ~15 times by merges (54 for
// server_log), merges ~10% of a 2-core box and growing through a run (22 Dec
// 2026, bottlenecks.md #3). Each part ClickHouse gets is one more it must
// merge, so fewer, larger inserts are the cheapest cut in that work. With a
// linger, a small write waits up to that long for company. The wait counts
// from when the oldest waiting row arrived, not from the last flush: rows
// that waited out a slow flush go the moment it ends, so a busy writer
// flushes back to back as before (one flush per max(flush time, linger)) and
// no row waits longer than the linger plus one flush. A write of
// lingerEnoughRows or more (a campaign page) is a decent part on its own and
// does not wait: the campaign waits for its queued rows before it submits.
//
// Waiters are still answered the moment the flush holding their rows ends,
// after RecentSends has them (see flush), so a settler or a page that reads
// back what it wrote still finds it.
//
// One flush at a time also keeps the order the callers rely on: rows written
// by one flush are in before the next flush starts, and within a flush refs go
// after the rows they point at.
func (w *MessageWriter) Run(ctx context.Context) {
	var (
		pending  []writeRequest
		rows     int
		large    bool          // a pending request is big enough not to linger
		running  chan struct{} // closed when the flush in flight ends; nil when none
		armed    bool          // the linger timer is set
		stopping bool
		landed   chan struct{} // closed once every WriteLater has returned
		allIn    bool          // landed has closed
		done     = ctx.Done()
	)
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	flushCtx := context.WithoutCancel(ctx)
	for {
		if running == nil && len(pending) > 0 && (w.interval <= 0 || stopping || large ||
			rows >= w.maxRows || time.Since(pending[0].arrived) >= w.interval) {
			var taken []writeRequest
			taken, pending = takeBatch(pending, w.maxRows)
			rows, large = 0, false
			for _, request := range pending {
				rows += request.rows()
				large = large || request.rows() >= lingerEnoughRows
			}
			running = w.startFlush(flushCtx, taken)
			if armed {
				timer.Stop()
				armed = false
			}
		}
		if stopping && allIn && running == nil && len(pending) == 0 {
			// Writes nobody waits for are all in; take any last request that
			// raced the stop, then return.
			select {
			case request := <-w.requests:
				pending = append(pending, request)
				rows += request.rows()
				continue
			default:
				return
			}
		}
		if w.interval > 0 && running == nil && len(pending) > 0 && !armed && !stopping {
			// The oldest waiting row decides: it waits out the rest of its linger.
			timer.Reset(w.interval - time.Since(pending[0].arrived))
			armed = true
		}
		select {
		case request := <-w.requests:
			request.arrived = time.Now()
			pending = append(pending, request)
			rows += request.rows()
			large = large || request.rows() >= lingerEnoughRows
		case <-running:
			running = nil
		case <-timer.C:
			armed = false
		case <-done:
			// Writes nobody waits for are still served, each flushed as it
			// comes (they may be waiting on a flush themselves), until all of
			// them are in.
			done, stopping = nil, true
			landed = make(chan struct{})
			go func() { w.later.Wait(); close(landed) }()
		case <-landed:
			landed, allIn = nil, true
		}
	}
}

// startFlush writes taken in the background and answers each of its waiters.
// A ClickHouse blip is retried before anyone is told. The batch is assembled
// once, so every attempt sends the same blocks under the same deduplication
// tokens, and a table that already took its rows is not sent them again (see
// flushBatch).
func (w *MessageWriter) startFlush(ctx context.Context, taken []writeRequest) chan struct{} {
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		batch := newFlushBatch(taken)
		err := w.flush(ctx, batch)
		for wait := time.Second; err != nil && wait <= 4*time.Second; wait *= 2 {
			time.Sleep(wait)
			err = w.flush(ctx, batch)
		}
		for _, request := range taken {
			request.done <- err
		}
	}()
	return finished
}

// flushBatch is one flush: every waiting request's rows gathered into one
// write, the deduplication token of each table's insert, and which tables have
// already taken their rows.
//
// The whole flush used to be rebuilt and re-inserted on every retry. If events
// had landed and rollups then failed, or if Send timed out after the server had
// committed, the retry inserted the events and rollups a second time:
// message_events is a plain MergeTree and message_rollup_hourly a
// SummingMergeTree, so campaign_counts (summed from events by a materialised
// view) and the hourly usage and cost rollups counted those messages twice
// (documentation/architecture-study/code-fixes.md item 2). Two things now stop
// that:
//
//   - a table whose insert succeeded is skipped on the retry;
//   - each insert carries an insert_deduplication_token derived from its rows,
//     so when the client cannot tell whether the server committed (a timeout
//     after the data was sent), the server drops the repeat itself. Migration
//     014 gives these tables the deduplication window that makes the token
//     count on a non-replicated MergeTree.
type flushBatch struct {
	write  MessageWrite // Rollups already folded by SumRollups
	tokens flushTokens
	landed [flushTables]bool
}

// The tables a flush writes, in the order they must land: refs last, so a
// receipt that finds its ref always finds its row.
const (
	flushMessages = iota
	flushEvents
	flushRollups
	flushRefs
	flushTables
)

func newFlushBatch(pending []writeRequest) *flushBatch {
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
	all.Rollups = SumRollups(all.Rollups)
	return &flushBatch{write: all, tokens: dedupTokens(all)}
}

// flushInsert writes one table's share of a flush. A variable so a test can
// fail one table and watch the retry skip the others.
var flushInsert = func(ctx context.Context, conn driver.Conn, table int, b *flushBatch) error {
	switch table {
	case flushMessages:
		return InsertMessages(dedupContext(ctx, b.tokens.Messages), conn, b.write.Records)
	case flushEvents:
		return InsertMessageEvents(dedupContext(ctx, b.tokens.Events), conn, b.write.Events)
	case flushRollups:
		return InsertRollups(dedupContext(ctx, b.tokens.Rollups), conn, b.write.Rollups)
	case flushRefs:
		// EmbeddedRocksDB has no block deduplication and needs none: a key
		// written twice holds the same value once.
		return InsertMessageRefs(ctx, conn, b.write.Refs)
	}
	return fmt.Errorf("store: unknown flush table %d", table)
}

func (w *MessageWriter) flush(ctx context.Context, b *flushBatch) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	conn, err := w.conn(ctx)
	if err != nil {
		return err
	}
	for table := range flushTables {
		if b.landed[table] {
			continue
		}
		if err := flushInsert(ctx, conn, table, b); err != nil {
			return err
		}
		b.landed[table] = true
	}
	// Before anyone waiting is told: a settler that wrote a row reads it back
	// from here on its next batch.
	w.recent.landed(b.write.Records, b.write.Refs)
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
