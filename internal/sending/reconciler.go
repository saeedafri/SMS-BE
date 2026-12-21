package sending

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/store"
)

// DefaultValidityWindow is how long a message may sit accepted-but-unreported
// before we give up on the carrier. Real SMSC validity periods are typically
// 24-48h; anything still silent past that is never arriving.
const DefaultValidityWindow = 48 * time.Hour

// ReconcileLookback is how far behind the validity cutoff a reconciler with no
// saved position starts reading. Older messages are the catch-up's.
const ReconcileLookback = 6 * time.Hour

const (
	// reconcileSlice is the width of created_at one page of reads walks
	// through: about a tick's worth of messages, so a slice at 100 crore a day
	// is about one crore rows.
	reconcileSlice = 15 * time.Minute
	// reconcileFrontLag keeps the front this far behind the cutoff (or a tenth
	// of the window, if less). A message is accepted seconds after it is
	// created; read exactly at the cutoff, every message of the last seconds
	// would look not yet due and be deferred. Ten minutes on 48 hours is
	// nothing.
	reconcileFrontLag = 10 * time.Minute
	// reconcileFrontSlices bounds one call's front: 8 h of messages, 32 times
	// the rate they arrive, so a reconciler that was down catches up, and a
	// first run covers its whole ReconcileLookback at once.
	reconcileFrontSlices = 32
	// reconcileBudget bounds one call's wall time, inside the 15 min interval.
	reconcileBudget = 10 * time.Minute
	// reconcileCatchUpRows bounds the rows the catch-up reads per call: about
	// one tick of messages at 100 crore a day, so it costs what the front does.
	reconcileCatchUpRows = 10_000_000
	// reconcileCatchUpSlices bounds the catch-up's queries per call. With a
	// small table each slice is cheap, and the walk covers months a call.
	reconcileCatchUpSlices = 64
	// The catch-up's slice adapts between these to stay within its row budget.
	reconcileCatchUpMin = 15 * time.Minute
	reconcileCatchUpMax = 7 * 24 * time.Hour
	// reconcileHorizon is as far back as the catch-up looks: ClickHouse keeps
	// a message 365 days at most.
	reconcileHorizon = 366 * 24 * time.Hour
	// reconcileDeferredMax bounds the messages held in memory to look at again.
	// Beyond it they are left to the catch-up.
	reconcileDeferredMax = 200_000
	// frontWatermark names the front's saved position.
	frontWatermark = "reconcile_front"
)

// ErrReconcileRead marks a reconciler failure to read ClickHouse, the only
// failure that says anything about the ClickHouse handle. A Postgres failure
// while refunding used to drop the ClickHouse connection too.
var ErrReconcileRead = errors.New("reconciler: clickhouse read failed")

// WatermarkStore keeps the reconciler's position across restarts.
type WatermarkStore interface {
	LoadWatermark(ctx context.Context, name string) (time.Time, bool, error)
	SaveWatermark(ctx context.Context, name string, position time.Time) error
}

// ReconcileSweep is the reconciler's place, carried from one run to the next.
// The zero value works, keeping its position in memory only.
type ReconcileSweep struct {
	// Watermarks saves the front; nil keeps it in this process only.
	Watermarks WatermarkStore

	mu sync.Mutex
	// front: every message created before it has been judged once.
	front time.Time
	// catchUpEnd is the upper end of the catch-up's next slice; zero starts
	// at the front. It is not saved: each process starts the walk again just
	// behind the front, which is where a restart leaves anything to find.
	catchUpEnd   time.Time
	catchUpWidth time.Duration
	// deferred are messages read held but not yet due (moved after creation),
	// or whose settlement failed, to be looked at again by primary key.
	deferred map[uuid.UUID]deferredMessage
}

type deferredMessage struct {
	key store.MessageKey
	// version is the one read. The primary-key read below has no updated_at,
	// so a newer version means the message moved since, and its clock starts
	// again.
	version uint64
	due     time.Time
}

// Reconcile expires messages a carrier accepted but never reported on, and
// releases the money held against them. It returns how many messages it
// actually moved.
//
// This exists because delivery reports are best-effort: carriers drop them,
// networks partition, and our own ingest can be down during a deploy. Without
// this, a lost report means a tenant is charged forever for a message nobody
// can prove arrived — which is exactly the billing behaviour this product is
// built to replace. Silence is treated as failure, and failure is free.
//
// It reads each message once, not once a call. It used to re-read a whole
// 6 h band through FINAL on every call, up to 40 calls a tick, plus up to 8
// bands of history per call: at 100 crore a day 225 to 1,000 crore rows every
// 15 minutes (review-sendpath-money finding 3). Now:
//
//   - The front walks created_at forward to the cutoff in 15 min slices, a
//     page of limit at a time in primary-key order, and saves its position
//     after each slice. Everything due is drained, a tick at a time: a slice
//     left unfinished is read again, never passed.
//   - A message read held but moved after creation (not due yet), or whose
//     settlement failed, is kept and looked at again by primary key.
//   - The catch-up walks history behind the front within a row budget, for
//     what the front cannot see: rows written after it passed, and what was
//     deferred by a process that has since restarted.
func (s *Service) Reconcile(ctx context.Context, window time.Duration, limit int) (int, error) {
	if window <= 0 {
		window = DefaultValidityWindow
	}
	if limit <= 0 {
		limit = 1000
	}
	sweep := s.Sweep
	if sweep == nil {
		sweep = &ReconcileSweep{}
	}
	sweep.mu.Lock()
	defer sweep.mu.Unlock()

	run := newReconcileRun(s, sweep, time.Now().UTC(), window, limit)
	return run.do(ctx)
}

// reconcileRun is one call's work. read, load and settle are ClickHouse and
// the settlement path, as functions so the walk is tested without either.
type reconcileRun struct {
	sweep    *ReconcileSweep
	now      time.Time
	cutoff   time.Time
	window   time.Duration
	limit    int
	deadline time.Time
	expired  atomic.Int64
	failures []error

	read   func(ctx context.Context, from, to time.Time, after *store.MessageKey, limit int) ([]store.MessageRecord, uint64, error)
	load   func(ctx context.Context, keys []store.MessageKey) (map[uuid.UUID]store.MessageRecord, error)
	settle func(ctx context.Context, requests []SettleRequest) []error
}

func newReconcileRun(s *Service, sweep *ReconcileSweep, now time.Time, window time.Duration,
	limit int) *reconcileRun {

	// The budget is how long this run may take, so it is measured on the real
	// clock it is checked against (stopped), not from now: with an injected or
	// past now every run believed it was already out of time and did nothing
	// (TestTheCatchUpFindsAMessageBehindTheFront failed once the wall clock
	// passed its fixed now).
	run := &reconcileRun{sweep: sweep, now: now, cutoff: now.Add(-window), window: window,
		limit: limit, deadline: time.Now().Add(reconcileBudget)}
	run.read = func(ctx context.Context, from, to time.Time, after *store.MessageKey,
		limit int) ([]store.MessageRecord, uint64, error) {
		return store.HeldMessages(ctx, s.ClickHouse, from, to, after, limit)
	}
	run.load = func(ctx context.Context, keys []store.MessageKey) (map[uuid.UUID]store.MessageRecord, error) {
		return store.LoadMessageStates(ctx, s.ClickHouse, keys)
	}
	run.settle = func(ctx context.Context, requests []SettleRequest) []error {
		if s.Settler != nil {
			return s.Settler.SettleMany(ctx, requests)
		}
		errs := make([]error, len(requests))
		for i, request := range requests {
			var changed bool
			changed, errs[i] = s.settleDirect(ctx, request.Identity, request.Report, request.To)
			if changed && request.changed != nil {
				request.changed()
			}
		}
		return errs
	}
	return run
}

func (r *reconcileRun) do(ctx context.Context) (int, error) {
	frontErr := r.advanceFront(ctx, r.cutoff.Add(-min(reconcileFrontLag, r.window/10)))
	deferredErr := r.recheckDeferred(ctx, r.now)
	catchUpErr := r.catchUp(ctx)
	return int(r.expired.Load()), errors.Join(frontErr, deferredErr, catchUpErr, errors.Join(r.failures...))
}

func (r *reconcileRun) outOfTime(ctx context.Context) bool {
	return ctx.Err() != nil || time.Now().After(r.deadline)
}

// advanceFront reads from the front to end, a slice at a time.
func (r *reconcileRun) advanceFront(ctx context.Context, end time.Time) error {
	sweep := r.sweep
	if sweep.front.IsZero() {
		sweep.front = end.Add(-ReconcileLookback)
		if sweep.Watermarks != nil {
			saved, found, err := sweep.Watermarks.LoadWatermark(ctx, frontWatermark)
			if err != nil {
				// Not read yet: start nowhere rather than from a guess that
				// could skip messages past the saved place.
				sweep.front = time.Time{}
				return err
			}
			if found {
				sweep.front = saved
			}
		}
	}
	for slice := 0; slice < reconcileFrontSlices && sweep.front.Before(end) && !r.outOfTime(ctx); slice++ {
		to := earlier(sweep.front.Add(reconcileSlice), end)
		done, _, err := r.readSlice(ctx, sweep.front, to)
		if err != nil || !done {
			return err // read again from the same place next time
		}
		sweep.front = to
		if sweep.Watermarks != nil {
			if err := sweep.Watermarks.SaveWatermark(ctx, frontWatermark, to); err != nil {
				// Carried on in memory; a restart re-reads from the saved place.
				r.failures = append(r.failures, err)
			}
		}
	}
	return nil
}

// readSlice reads every held message created in [from, to), a page at a time,
// expiring the due ones and deferring the rest. done is false when it ran out
// of time or failed part way.
func (r *reconcileRun) readSlice(ctx context.Context, from, to time.Time) (done bool, read uint64, err error) {
	var after *store.MessageKey
	for {
		if r.outOfTime(ctx) {
			return false, read, nil
		}
		page, n, err := r.read(ctx, from, to, after, r.limit)
		read += n
		if err != nil {
			return false, read, fmt.Errorf("%w: %w", ErrReconcileRead, err)
		}
		var due []store.MessageRecord
		for _, message := range page {
			if message.UpdatedAt.Before(r.cutoff) {
				due = append(due, message)
			} else {
				r.sweep.keepFor(message, message.UpdatedAt.Add(r.window))
			}
		}
		if err := r.expire(ctx, due); err != nil {
			return false, read, err
		}
		if len(page) < r.limit {
			return true, read, nil
		}
		last := page[len(page)-1]
		after = &store.MessageKey{TenantID: last.TenantID, ID: last.ID, CreatedAt: last.CreatedAt}
	}
}

// expire settles messages as expired through the normal settlement path, so
// the transition legality check and the refund rules stay identical to a real
// carrier report arriving late. A message whose settlement fails is deferred
// and tried again by primary key: one tenant must never stall the sweep for
// everybody else — ClickHouse keeps a deleted tenant's messages long after its
// row is gone. Only when every one of them fails is it an outage, and the
// caller stops where it is.
func (r *reconcileRun) expire(ctx context.Context, messages []store.MessageRecord) error {
	if len(messages) == 0 {
		return nil
	}
	requests := make([]SettleRequest, len(messages))
	for i, message := range messages {
		requests[i] = SettleRequest{
			Identity: store.Identity{TenantID: message.TenantID}, To: messaging.StateExpired,
			CreatedAt: message.CreatedAt,
			Report: connector.DeliveryReport{
				MessageID: message.ID.String(), Delivered: false,
				ErrorCode: "EXPIRED", Stat: "EXPIRED", OccurredAt: r.now,
			},
			// Counted only when the message actually moved: one that a
			// receipt or another path settled since the read moves nothing.
			changed: func() { r.expired.Add(1) },
		}
	}
	errs := r.settle(ctx, requests)
	failed := 0
	for i, err := range errs {
		if err == nil {
			continue
		}
		failed++
		r.failures = append(r.failures, fmt.Errorf("message %s (tenant %s): %w",
			messages[i].ID, messages[i].TenantID, err))
		r.sweep.keepFor(messages[i], r.now)
	}
	if failed == len(messages) {
		return fmt.Errorf("reconciler: every expiry in a page failed: %w", errs[0])
	}
	return nil
}

// keepFor keeps a message to look at again by primary key once due.
func (sweep *ReconcileSweep) keepFor(message store.MessageRecord, due time.Time) {
	if sweep.deferred == nil {
		sweep.deferred = map[uuid.UUID]deferredMessage{}
	}
	if len(sweep.deferred) >= reconcileDeferredMax {
		return // the catch-up finds it
	}
	sweep.deferred[message.ID] = deferredMessage{
		key:     store.MessageKey{TenantID: message.TenantID, ID: message.ID, CreatedAt: message.CreatedAt},
		version: message.Version, due: due}
}

// recheckDeferred reads the deferred messages that are due, by primary key —
// no FINAL, the newest version wins — and expires the ones still held.
func (r *reconcileRun) recheckDeferred(ctx context.Context, now time.Time) error {
	var keys []store.MessageKey
	versions := map[uuid.UUID]uint64{}
	for id, d := range r.sweep.deferred {
		if !d.due.After(now) {
			keys = append(keys, d.key)
			versions[id] = d.version
			delete(r.sweep.deferred, id)
		}
	}
	for start := 0; start < len(keys) && !r.outOfTime(ctx); start += r.limit {
		chunk := keys[start:min(start+r.limit, len(keys))]
		found, err := r.load(ctx, chunk)
		if err != nil {
			for _, key := range keys[start:] {
				r.sweep.deferred[key.ID] = deferredMessage{key: key, version: versions[key.ID], due: now}
			}
			return fmt.Errorf("%w: %w", ErrReconcileRead, err)
		}
		var due []store.MessageRecord
		for _, key := range chunk {
			message, ok := found[key.ID]
			if !ok {
				continue
			}
			switch message.Status {
			case "queued", "submitted", "accepted":
			default:
				continue // settled since
			}
			if message.Version != versions[key.ID] {
				// Moved since it was read: due a whole window from now at
				// the earliest.
				r.sweep.keepFor(message, now.Add(r.window))
				continue
			}
			due = append(due, message)
		}
		if err := r.expire(ctx, due); err != nil {
			for _, key := range keys[start+len(chunk):] {
				r.sweep.deferred[key.ID] = deferredMessage{key: key, version: versions[key.ID], due: now}
			}
			return err
		}
	}
	return nil
}

// catchUp walks history behind the front, newest first, within a row budget
// per call, and wraps at the horizon. Its slice widens while slices are cheap
// and narrows when one reads more than half the budget.
func (r *reconcileRun) catchUp(ctx context.Context) error {
	sweep := r.sweep
	if sweep.front.IsZero() {
		return nil // the front could not be placed: nothing is known yet
	}
	newest, oldest := sweep.front, sweep.front.Add(-reconcileHorizon)
	end := sweep.catchUpEnd
	if end.IsZero() || end.After(newest) || !end.After(oldest) {
		end = newest
	}
	width := sweep.catchUpWidth
	if width == 0 {
		width = time.Hour
	}
	var read uint64
	for slice := 0; slice < reconcileCatchUpSlices && read < reconcileCatchUpRows && !r.outOfTime(ctx); slice++ {
		from := later(end.Add(-width), oldest)
		done, n, err := r.readSlice(ctx, from, end)
		read += n
		if err != nil || !done {
			sweep.catchUpEnd, sweep.catchUpWidth = end, width
			return err
		}
		switch {
		case n > reconcileCatchUpRows/2:
			width = max(width/2, reconcileCatchUpMin)
		case n < reconcileCatchUpRows/8:
			width = min(width*2, reconcileCatchUpMax)
		}
		end = from
		if !end.After(oldest) {
			end = time.Time{} // the whole horizon is walked: start again behind the front
			break
		}
	}
	sweep.catchUpEnd, sweep.catchUpWidth = end, width
	return nil
}

func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
