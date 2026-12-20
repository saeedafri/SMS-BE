package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/saeedafri/sms-be/internal/connector"
)

// lateSubmitQueue holds late submit outcomes until a batch applies them. Large
// enough for several seconds of a full bind set's answers; when it is full the
// read loop waits rather than drop one, since a dropped acceptance would later
// be expired and refunded while the operator delivers it.
const lateSubmitQueue = 65_536

// Late outcomes are applied in batches of up to lateSubmitBatch, or whatever
// has gathered after lateSubmitWait. A batch costs three round trips whatever
// its size (Service.ApplyLateSubmits), so a larger one is more outcomes a
// second: 2,000 keeps one refund transaction and one writer request modest.
const (
	lateSubmitBatch = 2_000
	lateSubmitWait  = 20 * time.Millisecond
	// lateApplyTimeout bounds one attempt at one batch. Each attempt gets its
	// own: one deadline used to cover a whole batch of 500 applied 64 at a
	// time, and the items not yet started when it ran out all failed at once.
	lateApplyTimeout = 30 * time.Second
	// lateIsolateAfter is how many failed attempts an outcome has before it is
	// tried on its own: an outcome that fails every batch it is in must not
	// hold the others back.
	lateIsolateAfter = 3
	// lateParkedMax is how many failed outcomes wait for their retry before
	// new ones stop being read. The queue then fills and the binds' read loops
	// wait — slower, never lossy.
	lateParkedMax = lateSubmitQueue
	// lateDrainBackoff caps the retry delay while shutting down, which has
	// seconds, not minutes.
	lateDrainBackoff = 500 * time.Millisecond
)

// LateDrainTimeout bounds how long shutdown waits for queued late outcomes to
// be applied. Inside the container's 60 s stop grace with the other steps.
// What is left is still in the receipt log for the next process.
const LateDrainTimeout = 10 * time.Second

// lateItem is one late outcome on its way to being applied.
type lateItem struct {
	late connector.LateSubmit
	// applied marks it done in the receipt log; nil when it is not logged.
	applied   func()
	attempts  int
	notBefore time.Time
}

// lateApplier applies late submit outcomes in batches and never drops one
// while the process lives.
//
// Late outcomes used to be best effort: a failed read dropped the whole batch,
// one deadline covered 500 items, and shutdown never drained the queue — up to
// 65,536 outcomes lost per deploy (review-sendpath-money finding 2). A lost
// acceptance is a message the handset received that is expired and refunded
// 48 h later; a lost refusal only delays its refund. Now a failed batch is
// parked and retried with backoff, an outcome that keeps failing is retried on
// its own, and shutdown drains what is queued within LateDrainTimeout. With a
// receipt log an outcome is on disk before it is queued and marked done only
// once applied, so a crash or an expired drain leaves it for the next process.
type lateApplier struct {
	in     chan lateItem
	apply  func(ctx context.Context, batch []connector.LateSubmit) error
	logger *slog.Logger

	drainReq chan context.Context
	done     chan struct{}

	// parked is touched only by the run goroutine.
	parked []lateItem

	// Tunables, the constants above unless a test shortens them.
	batch        int
	wait         time.Duration
	timeout      time.Duration
	isolateAfter int
	parkedMax    int
	delay        func(attempt int) time.Duration
}

func newLateApplier(apply func(context.Context, []connector.LateSubmit) error,
	logger *slog.Logger) *lateApplier {

	return &lateApplier{
		in: make(chan lateItem, lateSubmitQueue), apply: apply, logger: logger,
		drainReq: make(chan context.Context, 1), done: make(chan struct{}),
		batch: lateSubmitBatch, wait: lateSubmitWait, timeout: lateApplyTimeout,
		isolateAfter: lateIsolateAfter, parkedMax: lateParkedMax, delay: lateRetryDelay,
	}
}

func (a *lateApplier) start() { go a.run() }

// offer queues one outcome, waiting while the queue is full. After the
// applier has stopped it is left where it is: in the receipt log for the next
// process, or — not logged — for the reconciler.
func (a *lateApplier) offer(item lateItem) {
	select {
	case <-a.done:
		a.abandon([]lateItem{item}, "late submit outcome arrived after shutdown")
		return
	default:
	}
	select {
	case a.in <- item:
	case <-a.done:
		a.abandon([]lateItem{item}, "late submit outcome arrived after shutdown")
	}
}

// drain asks the applier to finish what it holds and stop, and waits until it
// has: everything applied, or ctx over.
func (a *lateApplier) drain(ctx context.Context) {
	select {
	case a.drainReq <- ctx:
	default: // already asked
	}
	<-a.done
}

func (a *lateApplier) run() {
	defer close(a.done)
	var draining context.Context
	for {
		batch := a.next(&draining)
		if batch == nil {
			if draining != nil && draining.Err() != nil {
				a.abandonAll()
			}
			return
		}
		a.applyBatch(batch, draining)
	}
}

// next is the next batch to apply: due retries first, then whatever new
// outcomes have gathered. Nil means stop: drained, or out of time.
func (a *lateApplier) next(draining *context.Context) []lateItem {
	for {
		if *draining != nil && (*draining).Err() != nil {
			return nil
		}
		if due := a.takeDue(time.Now()); len(due) > 0 {
			if due[0].attempts >= a.isolateAfter {
				return due
			}
			return a.topUp(due, false)
		}
		if *draining != nil && len(a.in) == 0 && len(a.parked) == 0 {
			return nil
		}
		var wake <-chan time.Time
		if len(a.parked) > 0 {
			timer := time.NewTimer(time.Until(a.earliest()))
			defer timer.Stop()
			wake = timer.C
		}
		var in <-chan lateItem
		if len(a.parked) < a.parkedMax {
			in = a.in
		}
		var ask chan context.Context
		var deadline <-chan struct{}
		if *draining == nil {
			ask = a.drainReq
		} else {
			deadline = (*draining).Done()
		}
		select {
		case item := <-in:
			return a.topUp([]lateItem{item}, true)
		case <-wake:
		case ctx := <-ask:
			*draining = ctx
		case <-deadline:
		}
	}
}

// takeDue takes the parked outcomes whose retry is due: one on its own if it
// has failed often, otherwise up to a batch of the others.
func (a *lateApplier) takeDue(now time.Time) []lateItem {
	var due []lateItem
	kept := a.parked[:0]
	for i, item := range a.parked {
		switch {
		case item.notBefore.After(now), len(due) >= a.batch:
			kept = append(kept, item)
		case item.attempts >= a.isolateAfter:
			if len(due) == 0 {
				// Alone: nothing more joins this batch. kept shares parked's
				// array but never writes past index i, so the rest is intact.
				a.parked = append(kept, a.parked[i+1:]...)
				return []lateItem{item}
			}
			kept = append(kept, item)
		default:
			due = append(due, item)
		}
	}
	a.parked = kept
	return due
}

func (a *lateApplier) earliest() time.Time {
	first := a.parked[0].notBefore
	for _, item := range a.parked[1:] {
		if item.notBefore.Before(first) {
			first = item.notBefore
		}
	}
	return first
}

// topUp adds new outcomes to batch until it is full: for up to a.wait when
// gather is set, otherwise only those already queued.
func (a *lateApplier) topUp(batch []lateItem, gather bool) []lateItem {
	var timeout <-chan time.Time
	if gather {
		timer := time.NewTimer(a.wait)
		defer timer.Stop()
		timeout = timer.C
	}
	for len(batch) < a.batch {
		if gather {
			select {
			case item := <-a.in:
				batch = append(batch, item)
				continue
			case <-timeout:
			}
			return batch
		}
		select {
		case item := <-a.in:
			batch = append(batch, item)
		default:
			return batch
		}
	}
	return batch
}

func (a *lateApplier) applyBatch(batch []lateItem, draining context.Context) {
	parent := context.Background()
	if draining != nil {
		parent = draining
	}
	ctx, cancel := context.WithTimeout(parent, a.timeout)
	lates := make([]connector.LateSubmit, len(batch))
	for i, item := range batch {
		lates[i] = item.late
	}
	err := a.apply(ctx, lates)
	cancel()
	if err == nil {
		for _, item := range batch {
			if item.applied != nil {
				item.applied()
			}
		}
		return
	}
	attempts := batch[0].attempts + 1
	if a.logger != nil {
		a.logger.Warn("late submit outcomes not applied; retrying", "outcomes", len(batch),
			"first_message", batch[0].late.MessageID, "attempt", attempts, "error", err)
	}
	now := time.Now()
	for _, item := range batch {
		item.attempts++
		wait := a.delay(item.attempts)
		if draining != nil {
			wait = min(wait, lateDrainBackoff)
		}
		item.notBefore = now.Add(wait)
		a.parked = append(a.parked, item)
	}
}

// abandonAll is shutdown out of time: what is still held is left for the next
// process.
func (a *lateApplier) abandonAll() {
	left := a.parked
	a.parked = nil
	for {
		select {
		case item := <-a.in:
			left = append(left, item)
			continue
		default:
		}
		break
	}
	a.abandon(left, "late submit outcomes not applied before shutdown")
}

// abandon logs outcomes this process will not apply. Logged ones are replayed
// from the receipt log by the next process; the others leave their messages
// queued or submitted until the reconciler expires them and refunds the hold
// after the validity window — the money is safe, the status is wrong.
func (a *lateApplier) abandon(items []lateItem, why string) {
	if len(items) == 0 || a.logger == nil {
		return
	}
	logged, ids := 0, make([]string, 0, min(len(items), 20))
	for _, item := range items {
		if item.applied != nil {
			logged++
		}
		if len(ids) < cap(ids) {
			ids = append(ids, item.late.MessageID)
		}
	}
	a.logger.Error(why, "outcomes", len(items), "in_receipt_log", logged,
		"not_logged", len(items)-logged, "messages", ids)
}

// lateApplier is the server's applier, started on first use.
func (s *Server) lateApplier() *lateApplier {
	s.lateOnce.Do(func() {
		s.late = newLateApplier(s.applyLateBatch, s.Logger)
		s.late.start()
	})
	return s.late
}

// queueLateSubmit is the binds' LateSubmit handler. With a receipt log the
// outcome is written to disk first and reaches the applier from there.
func (s *Server) queueLateSubmit(late connector.LateSubmit) {
	if s.Receipts != nil {
		s.Receipts.AppendLate(late)
		return
	}
	s.lateApplier().offer(lateItem{late: late})
}

// applyLoggedLate is the receipt log's late handler: applied marks the
// outcome done in the log.
func (s *Server) applyLoggedLate(late connector.LateSubmit, applied func()) {
	s.lateApplier().offer(lateItem{late: late, applied: applied})
}

// DrainLateSubmits applies the late outcomes still queued, within ctx. Called
// at shutdown after the binds are closed — no new outcome can arrive from a
// bind — and before settlement stops, which takes the writer with it.
func (s *Server) DrainLateSubmits(ctx context.Context) {
	s.lateApplier().drain(ctx)
}

// errLateRetry marks a batch that could not be applied at all: no send path
// (ClickHouse unreachable) or a panic.
var errLateRetry = errors.New("late submit outcomes not applied yet")

// applyLateBatch applies one batch of late outcomes.
//
// The service is nil whenever ClickHouse cannot be dialled. This used to call
// straight through it, so the first late submit_sm_resp after a ClickHouse
// blip dereferenced nil in a goroutine with no recover and took the whole
// control-api down — API, binds and settlement — crash-looping for as long as
// ClickHouse stayed away (review-sendpath-money finding 1). A panic in the
// apply itself is recovered for the same reason: one bad outcome must not end
// the process, nor the loop that applies every later one.
func (s *Server) applyLateBatch(ctx context.Context, batch []connector.LateSubmit) error {
	return recoverLate(func() error {
		service := s.rawSendingService(ctx)
		if service == nil {
			return fmt.Errorf("%w: %w", errLateRetry, errClickHouseUnavailable)
		}
		return service.ApplyLateSubmits(ctx, batch)
	})
}

// recoverLate runs apply and turns a panic in it into errLateRetry.
func recoverLate(apply func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%w: apply panicked: %v\n%s", errLateRetry, r, debug.Stack())
		}
	}()
	return apply()
}

// lateRetryDelay backs off from 200 ms to 30 s: quick enough that a blip
// costs little, slow enough that an outage is not a dial storm.
func lateRetryDelay(attempt int) time.Duration {
	delay := 200 * time.Millisecond
	for i := 1; i < attempt && delay < 30*time.Second; i++ {
		delay *= 2
	}
	return min(delay, 30*time.Second)
}
