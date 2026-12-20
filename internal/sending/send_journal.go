package sending

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/store"
)

// SendJournal keeps every accepted API send on disk from the moment its caller
// is told "queued" until its outcome is written, so the answer can come before
// ClickHouse and the operator have been heard from without anything being lost.
//
// The send API used to answer only after two ClickHouse writes and the
// operator's verdict: 434 ms at the median on the 2-CPU box, most of it the
// writer's flush interval, twice. Here a batch is gated and its money held as
// before, then written here and synced with everything else accepted in the
// same couple of milliseconds, and its callers are answered. Its rows, its
// submission and its settlement follow in the background.
//
// Four entries trace a batch. "accepted" carries everything needed to finish
// it; "handed" is synced before the batch reaches a gateway; "verdicts" holds
// what the gateways answered, synced before anything is written from it;
// "finished" follows once its rows and refunds are written. A process that
// dies leaves segments behind, and at boot each unfinished batch is finished:
// one never handed is submitted now, exactly once; one with verdicts has its
// rows and refunds completed from them; one handed without verdicts was on the
// wire, so its messages are left queued with their holds for the reconciler to
// expire, as a campaign page caught in flight is. Rows already written are not
// written again. A segment file is removed once every batch in it is finished.
//
// A one-time code's text is never written here. A code caught by a crash
// before it was handed over is expired and refunded instead of sent late.
type SendJournal struct {
	dir    string
	logger *slog.Logger
	in     chan journalWrite
	// slots bounds the batches between "accepted" and "finished". A full set
	// makes the next caller wait — the backpressure that keeps a slow operator
	// from turning into unbounded memory.
	slots chan struct{}
	// running counts the batches being finished in the background; Drain
	// waits for it.
	running sync.WaitGroup

	mu       sync.Mutex
	segments map[uint64]*journalSegment
	current  *journalSegment
	nextID   uint64
	batches  map[uuid.UUID]uint64 // unfinished batch -> its segment
}

// journalEntry is one line of a segment.
type journalEntry struct {
	Kind     string                       `json:"k"`
	Batch    uuid.UUID                    `json:"b"`
	Accepted *acceptedBatch               `json:"a,omitempty"`
	Verdicts map[string]connector.Receipt `json:"v,omitempty"`
}

const (
	journalAccepted = "accepted"
	journalHanded   = "handed"
	journalVerdicts = "verdicts"
	journalFinished = "finished"
)

// acceptedBatch is everything a batch needs once its callers have their
// answer: its first rows, queued and refused alike, and its messages as they
// go to their gateways.
type acceptedBatch struct {
	Write    store.MessageWrite `json:"w"`
	Outbound []outbound         `json:"o"`
	// Keys are the idempotency keys of the batch's keyed messages. Carried
	// on disk so the batch, or RecoverSends after a crash, stores each answer
	// on its key: a claim left without one was taken over by the client's
	// retry and the message was sent and charged twice (review 2026-12-20,
	// finding 4). Absent in batches written before this existed.
	Keys map[uuid.UUID]IdempotencyRef `json:"i,omitempty"`
}

type journalWrite struct {
	entry journalEntry
	done  chan error
}

type journalSegment struct {
	id      uint64
	path    string
	file    *os.File
	writer  *bufio.Writer
	written int
	opened  time.Time
	pending int
	sealed  bool
}

const (
	journalSegmentEntries = 20_000
	journalSegmentAge     = time.Minute
	// journalSlots is how many batches may be past their answer and not yet
	// finished: up to 200 messages each.
	journalSlots = 256
	// slowJournalSync is a sync long enough to be visible in the send API's
	// answer time.
	slowJournalSync = 100 * time.Millisecond
)

// errJournalClosed is a send that arrived after Drain.
var errJournalClosed = errors.New("sending: send journal is closed")

// OpenSendJournal opens the journal in dir. The batches a previous process
// left unfinished are returned for RecoverSends; their segments are removed
// once those batches are finished.
func OpenSendJournal(dir string, logger *slog.Logger) (*SendJournal, []RecoveredBatch, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("send journal: %w", err)
	}
	j := &SendJournal{dir: dir, logger: logger, in: make(chan journalWrite, 4096),
		slots: make(chan struct{}, journalSlots), segments: map[uint64]*journalSegment{},
		batches: map[uuid.UUID]uint64{}}
	recovered, err := j.replay()
	if err != nil {
		return nil, nil, err
	}
	return j, recovered, nil
}

// Run writes entries as they arrive until ctx ends, then writes what is still
// waiting and returns.
func (j *SendJournal) Run(ctx context.Context) {
	var group []journalWrite
	for {
		select {
		case first := <-j.in:
			group = append(group[:0], first)
		case <-ctx.Done():
			group = group[:0]
			for {
				select {
				case next := <-j.in:
					group = append(group, next)
					continue
				default:
				}
				break
			}
			j.commit(group)
			j.closeCurrent()
			return
		}
		// Everything already waiting joins this sync. Nothing waits for a timer:
		// a lone send is written at once, and under load the queue fills while
		// the previous sync runs.
	gather:
		for len(group) < 1000 {
			select {
			case next := <-j.in:
				group = append(group, next)
			default:
				break gather
			}
		}
		j.commit(group)
	}
}

// commit writes a group, syncs it and tells each writer.
func (j *SendJournal) commit(group []journalWrite) {
	if len(group) == 0 {
		return
	}
	accepted := 0
	for _, w := range group {
		if w.entry.Kind == journalAccepted {
			accepted++
		}
	}
	segment, err := j.segmentFor(len(group))
	if err == nil {
		for _, w := range group {
			line, marshalErr := json.Marshal(w.entry)
			if marshalErr != nil {
				err = marshalErr
				break
			}
			if _, err = segment.writer.Write(append(line, '\n')); err != nil {
				break
			}
		}
	}
	if err == nil {
		if err = segment.writer.Flush(); err == nil {
			started := time.Now()
			err = segment.file.Sync()
			// Every accepted send waits on this sync, so a slow disk is a slow
			// API: said out loud rather than discovered from the latency.
			if took := time.Since(started); took > slowJournalSync && j.logger != nil {
				j.logger.Warn("send journal: slow disk sync", "ms", took.Milliseconds(),
					"entries", len(group))
			}
		}
	}
	if err == nil {
		j.mu.Lock()
		segment.written += len(group)
		segment.pending += accepted
		for _, w := range group {
			if w.entry.Kind == journalAccepted {
				j.batches[w.entry.Batch] = segment.id
			}
		}
		j.mu.Unlock()
	} else if j.logger != nil {
		j.logger.Error("send journal write failed", "entries", len(group), "error", err)
	}
	for _, w := range group {
		if w.done != nil {
			w.done <- err
		}
	}
}

// write queues one entry and waits until it is on disk.
func (j *SendJournal) write(ctx context.Context, entry journalEntry) error {
	w := journalWrite{entry: entry, done: make(chan error, 1)}
	select {
	case j.in <- w:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-w.done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// accept takes a slot and writes the batch. On an error the slot is given
// back and nothing is owed: the caller has not been answered.
func (j *SendJournal) accept(ctx context.Context, batch uuid.UUID, accepted acceptedBatch) error {
	select {
	case j.slots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	// The disk copy carries no one-time code: the live batch keeps it in memory.
	stored := accepted
	stored.Outbound = make([]outbound, len(accepted.Outbound))
	for i, message := range accepted.Outbound {
		if message.OneTime {
			message.Submission.Body = ""
			message.Submission.TemplateVariables = nil
		}
		stored.Outbound[i] = message
	}
	if err := j.write(ctx, journalEntry{Kind: journalAccepted, Batch: batch, Accepted: &stored}); err != nil {
		<-j.slots
		return err
	}
	return nil
}

// finished records that a batch needs nothing more, gives its slot back and
// removes its segment once nothing in it is unfinished.
func (j *SendJournal) finished(batch uuid.UUID) {
	// Not waited for: a finished entry lost to a crash only means the batch is
	// looked at again at boot, and finishing is safe to repeat.
	select {
	case j.in <- journalWrite{entry: journalEntry{Kind: journalFinished, Batch: batch}}:
	default:
	}
	j.mu.Lock()
	if id, ok := j.batches[batch]; ok {
		delete(j.batches, batch)
		if segment, ok := j.segments[id]; ok {
			segment.pending--
			j.removeIfFinishedLocked(segment)
		}
	}
	j.mu.Unlock()
	select {
	case <-j.slots:
	default:
	}
}

// release gives a batch's slot back without finishing it: its segment stays,
// and the next boot finishes it.
func (j *SendJournal) release() {
	select {
	case <-j.slots:
	default:
	}
}

// Drain waits for the batches being finished in the background. Called after
// the coalescer has stopped, so none can start behind it.
func (j *SendJournal) Drain() { j.running.Wait() }

// Unfinished is how many batches are past their answer and not yet finished.
func (j *SendJournal) Unfinished() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.batches)
}

func (j *SendJournal) segmentFor(adding int) (*journalSegment, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	current := j.current
	if current != nil && current.written+adding <= journalSegmentEntries &&
		time.Since(current.opened) < journalSegmentAge {
		return current, nil
	}
	if current != nil {
		j.sealLocked(current)
	}
	j.nextID++
	path := filepath.Join(j.dir, fmt.Sprintf("sends-%020d.log", j.nextID))
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("send journal: %w", err)
	}
	segment := &journalSegment{id: j.nextID, path: path, file: file,
		writer: bufio.NewWriterSize(file, 256<<10), opened: time.Now()}
	j.segments[segment.id] = segment
	j.current = segment
	return segment, nil
}

func (j *SendJournal) sealLocked(segment *journalSegment) {
	segment.sealed = true
	if segment.file != nil {
		_ = segment.file.Close()
		segment.file = nil
	}
	j.removeIfFinishedLocked(segment)
}

func (j *SendJournal) closeCurrent() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.current != nil {
		j.sealLocked(j.current)
		j.current = nil
	}
}

func (j *SendJournal) removeIfFinishedLocked(segment *journalSegment) {
	if segment.sealed && segment.pending <= 0 {
		_ = os.Remove(segment.path)
		delete(j.segments, segment.id)
	}
}

// RecoveredBatch is a batch a previous process accepted and did not finish.
type RecoveredBatch struct {
	ID       uuid.UUID
	Handed   bool
	verdicts map[string]connector.Receipt
	accepted acceptedBatch
}

// replay reads the segments a previous process left, oldest first.
func (j *SendJournal) replay() ([]RecoveredBatch, error) {
	paths, err := filepath.Glob(filepath.Join(j.dir, "sends-*.log"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	type state struct {
		batch    RecoveredBatch
		segment  uint64
		finished bool
	}
	byID := map[uuid.UUID]*state{}
	var order []uuid.UUID
	for _, path := range paths {
		id, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "sends-"), ".log"), 10, 64)
		if err != nil {
			continue
		}
		j.nextID = max(j.nextID, id)
		j.segments[id] = &journalSegment{id: id, path: path, sealed: true}
		file, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("send journal: %w", err)
		}
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 1<<20), 64<<20)
		for scanner.Scan() {
			var entry journalEntry
			// A torn last line from a crash mid-write was never synced, so its
			// writer was never told it succeeded: skipped.
			if json.Unmarshal(scanner.Bytes(), &entry) != nil {
				continue
			}
			switch entry.Kind {
			case journalAccepted:
				if entry.Accepted != nil {
					byID[entry.Batch] = &state{batch: RecoveredBatch{ID: entry.Batch,
						accepted: *entry.Accepted}, segment: id}
					order = append(order, entry.Batch)
				}
			case journalHanded:
				if st, ok := byID[entry.Batch]; ok {
					st.batch.Handed = true
				}
			case journalVerdicts:
				if st, ok := byID[entry.Batch]; ok {
					st.batch.verdicts = entry.Verdicts
				}
			case journalFinished:
				if st, ok := byID[entry.Batch]; ok {
					st.finished = true
				}
			}
		}
		scanErr := scanner.Err()
		_ = file.Close()
		if scanErr != nil {
			return nil, fmt.Errorf("send journal %s: %w", path, scanErr)
		}
	}
	var recovered []RecoveredBatch
	for _, id := range order {
		st := byID[id]
		if st.finished {
			continue
		}
		j.segments[st.segment].pending++
		j.batches[id] = st.segment
		recovered = append(recovered, st.batch)
	}
	for _, segment := range j.segments {
		j.removeIfFinishedLocked(segment)
	}
	return recovered, nil
}

// acceptBatch writes a gated batch to the journal, takes its money and
// answers its callers: queued, refused by the gate, or refused for funds. The
// rest happens in the background.
//
// The journal comes first. Held first, a process killed between the hold and
// the write kept a customer's money for messages that existed nowhere — found
// by a hard kill at a thousand sends a second. Written first, a process killed
// before the hold leaves a batch that names holds which were never taken, and
// the replay drops it: nobody was answered and nothing was paid.
//
// Without the journal — the disk refused the write — the batch goes the
// synchronous way, which is slower and exactly as safe as it always was.
func (s *Service) acceptBatch(ctx context.Context, plans []*mixedPlan, holds map[walletKey]int64) {
	accepted := acceptedBatch{Write: queuedWrite(plans), Outbound: s.outboundFor(ctx, plans)}
	for _, plan := range plans {
		if ref := plan.pending.request.Idempotency; ref != nil {
			if accepted.Keys == nil {
				accepted.Keys = map[uuid.UUID]IdempotencyRef{}
			}
			accepted.Keys[plan.messageID] = *ref
		}
	}
	batch := uuid.New()
	if err := s.Journal.accept(ctx, batch, accepted); err != nil {
		if s.Logger != nil {
			s.Logger.Error("send journal unavailable; batch sent synchronously", "error", err)
		}
		plans = s.holdForBatch(ctx, plans, holds, uuid.Nil)
		if len(plans) == 0 {
			return
		}
		if err := s.recordMixedQueued(ctx, plans); err != nil {
			failAll(plans, err)
			return
		}
		receipts, err := s.submitMixedBatch(ctx, plans)
		if err != nil {
			failAll(plans, err)
			return
		}
		s.settleMixedBatch(ctx, plans, receipts)
		return
	}

	plans = s.holdForBatch(ctx, plans, holds, batch)
	kept := make(map[uuid.UUID]bool, len(plans))
	for _, plan := range plans {
		kept[plan.messageID] = true
	}
	// A wallet that could not cover its share took nothing, and its callers
	// already heard so: those messages are not this batch's any more.
	accepted = onlyMessages(accepted, kept)

	// Counted before any caller hears back, so a Drain that follows an answer
	// always waits for this batch.
	s.Journal.running.Add(1)
	for _, plan := range plans {
		// From the recorded row, as RecoverSends stores it on the key: what a
		// retry replays is exactly what this caller was told.
		plan.pending.answer(answerFor(plan.queued), plan.refusalErr)
	}
	go func() {
		defer s.Journal.running.Done()
		s.finishBatch(batch, accepted, nil, false, false)
	}()
}

// onlyMessages is accepted without the messages keep does not name.
func onlyMessages(accepted acceptedBatch, keep map[uuid.UUID]bool) acceptedBatch {
	var out acceptedBatch
	for i, record := range accepted.Write.Records {
		if !keep[record.ID] {
			continue
		}
		out.Write.Records = append(out.Write.Records, record)
		out.Write.Events = append(out.Write.Events, accepted.Write.Events[i])
		out.Write.Rollups = append(out.Write.Rollups, accepted.Write.Rollups[i])
	}
	for _, message := range accepted.Outbound {
		if id, err := uuid.Parse(message.Submission.MessageID); err == nil && keep[id] {
			out.Outbound = append(out.Outbound, message)
		}
	}
	for id, ref := range accepted.Keys {
		if keep[id] {
			if out.Keys == nil {
				out.Keys = map[uuid.UUID]IdempotencyRef{}
			}
			out.Keys[id] = ref
		}
	}
	return out
}

// droppedKeys are the claims of keyed messages in all that kept no longer
// holds: sends that were never paid for, so never sent and never answered.
func droppedKeys(all, kept acceptedBatch) map[uuid.UUID][]IdempotencyRef {
	tenants := map[uuid.UUID]uuid.UUID{}
	for _, record := range all.Write.Records {
		tenants[record.ID] = record.TenantID
	}
	out := map[uuid.UUID][]IdempotencyRef{}
	for id, ref := range all.Keys {
		if _, still := kept.Keys[id]; !still {
			out[tenants[id]] = append(out[tenants[id]], ref)
		}
	}
	return out
}

// paidFor is accepted without the queued messages whose wallet's hold was
// never taken: the process died between writing the batch and charging it.
// Refusals stay; they took no money and are recorded all the same.
func (s *Service) paidFor(ctx context.Context, batch uuid.UUID, accepted acceptedBatch) (
	acceptedBatch, error) {

	owed := map[walletKey]int64{}
	for _, record := range accepted.Write.Records {
		if record.Status == string(messaging.StateQueued) {
			owed[walletKey{tenantID: record.TenantID, currency: record.Currency}] += record.CostMinor
		}
	}
	held := map[walletKey]bool{}
	for key, amount := range owed {
		if amount <= 0 {
			held[key] = true // nothing to hold: simulated, or free
			continue
		}
		found, err := store.LedgerEntryExists(ctx, s.DB, key.tenantID, holdID(batch, key))
		if err != nil {
			return acceptedBatch{}, err
		}
		held[key] = found
	}
	keep := map[uuid.UUID]bool{}
	for _, record := range accepted.Write.Records {
		key := walletKey{tenantID: record.TenantID, currency: record.Currency}
		if record.Status != string(messaging.StateQueued) || held[key] {
			keep[record.ID] = true
		}
	}
	return onlyMessages(accepted, keep), nil
}

// finishBatchTimeout bounds one batch's background work. A message the
// operator has not taken by then is handed to its bind's late path, as on the
// synchronous route.
const finishBatchTimeout = 2 * time.Minute

// finishBatch writes a batch's first rows, hands it to its gateways, writes
// what they said and releases the holds of what they refused. verdicts, from
// a replayed journal, stand in for the gateways; handed says the batch may
// already have reached one, so it is not handed again.
func (s *Service) finishBatch(batch uuid.UUID, accepted acceptedBatch,
	verdicts map[string]connector.Receipt, handed, recovering bool) {

	ctx, cancel := context.WithTimeout(context.Background(), finishBatchTimeout)
	defer cancel()
	fail := func(step string, err error) {
		if s.Logger != nil {
			s.Logger.Error("send batch left for the next boot", "batch", batch, "step", step, "error", err)
		}
		s.Journal.release()
	}

	// Only a replayed batch can have rows already written, or messages whose
	// money was never taken; a live one checking would cost queries per batch
	// for nothing.
	current := map[uuid.UUID]store.MessageRecord{}
	if recovering {
		all := accepted
		var err error
		if accepted, err = s.paidFor(ctx, batch, accepted); err != nil {
			fail("holds", err)
			return
		}
		// Never paid for, so never sent and never answered: the claim goes
		// back, and the retry is the real attempt rather than a 429 until the
		// claim goes stale.
		if err := s.releaseKeys(ctx, droppedKeys(all, accepted)); err != nil {
			fail("idempotency keys", err)
			return
		}
		if current, err = s.currentRows(ctx, accepted.Write.Records); err != nil {
			fail("read", err)
			return
		}
	}

	// The first rows, unless a previous process already wrote them. Written
	// beside the submission rather than before it: the journal already holds
	// them, and an OTP should not wait on ClickHouse to reach the operator.
	first := rowsNotIn(accepted.Write, current, 1)
	firstWritten := make(chan error, 1)
	go func() { firstWritten <- s.writeBatch(ctx, first.Records, first.Events, first.Rollups) }()

	var queued []store.MessageRecord
	for _, record := range accepted.Write.Records {
		if record.Status == string(messaging.StateQueued) {
			queued = append(queued, record)
		}
	}
	if verdicts == nil && !handed {
		var sendable []outbound
		for _, message := range accepted.Outbound {
			// A replayed one-time code has no text: it stays queued, and the
			// reconciler expires and refunds it.
			if message.OneTime && message.Submission.Body == "" &&
				len(message.Submission.TemplateVariables) == 0 {
				continue
			}
			sendable = append(sendable, message)
		}
		if len(sendable) > 0 {
			if err := s.Journal.write(ctx, journalEntry{Kind: journalHanded, Batch: batch}); err != nil {
				fail("handed", err)
				return
			}
			var err error
			verdicts, err = s.submitOutbound(ctx, sendable)
			if err != nil {
				// The gateway call itself failed: nothing is known, so every
				// message stays queued with its hold for the reconciler.
				if s.Logger != nil {
					s.Logger.Error("send batch submit failed; left queued", "batch", batch, "error", err)
				}
				verdicts = map[string]connector.Receipt{}
			}
			if err := s.Journal.write(ctx, journalEntry{Kind: journalVerdicts, Batch: batch,
				Verdicts: verdicts}); err != nil {
				fail("verdicts", err)
				return
			}
		}
	}

	write, _ := settledRows(queued, verdicts, time.Now().UTC())
	// Refunds per message through message_releases, each at most once ever,
	// whoever gets there first. They were one ledger row per batch and wallet
	// keyed by the batch id, which a replay could not repeat but the
	// reconciler could: a settled-row write that failed left the refused
	// messages queued, the reconciler expired and refunded them after 48 h,
	// and the next boot's replay refunded them again (review-sendpath-money,
	// finding 5). Before the rows now, as on the unjournalled path: a refusal's
	// money comes back even while ClickHouse is down.
	releases, err := s.journalReleases(ctx, batch, queued, write, recovering)
	if err != nil {
		fail("refunds", err)
		return
	}
	if _, err := store.ReleaseHolds(ctx, s.DB, releases, describeRelease(
		"Released hold for a message that was not sent",
		"Released holds for %d messages that were not sent")); err != nil {
		fail("refunds", err)
		return
	}
	write = rowsNotIn(write, current, 2)
	if err := s.writeBatch(ctx, write.Records, write.Events, write.Rollups); err != nil {
		fail("settled rows", err)
		return
	}
	if err := <-firstWritten; err != nil {
		fail("first rows", err)
		return
	}
	// The answers its callers were given go on their idempotency keys before
	// the batch counts as finished, so a crash before this leaves the batch
	// for the next boot, which stores them then. Last, because a failure here
	// must not keep a message from its carrier; finishing again is a no-op
	// for every step above.
	if err := s.completeKeys(ctx, keyedOutcomes(accepted.Write.Records, accepted.Keys)); err != nil {
		fail("idempotency keys", err)
		return
	}
	s.Journal.finished(batch)
}

// journalReleases is the hold to give back for each message the gateways
// refused, built from the row it was queued with.
//
// A batch a process before this one already refunded the old way — one ledger
// row per wallet, its id derived from the batch — is not refunded again: those
// refunds are not in message_releases, so only that ledger row says they
// happened. Looked up only when replaying, where such a batch can exist.
func (s *Service) journalReleases(ctx context.Context, batch uuid.UUID,
	queued []store.MessageRecord, settled store.MessageWrite, recovering bool) ([]store.HoldRelease, error) {

	held := make(map[uuid.UUID]store.MessageRecord, len(queued))
	for _, row := range queued {
		held[row.ID] = row
	}
	refundedTheOldWay := map[walletKey]bool{}
	var releases []store.HoldRelease
	for _, record := range settled.Records {
		if messaging.EffectOf(messaging.State(record.Status)) != messaging.EffectRelease {
			continue
		}
		row := held[record.ID]
		key := walletKey{tenantID: row.TenantID, currency: row.Currency}
		if recovering {
			done, checked := refundedTheOldWay[key]
			if !checked {
				var err error
				if done, err = store.LedgerEntryExists(ctx, s.DB, key.tenantID,
					legacyRefundID(batch, key)); err != nil {
					return nil, err
				}
				refundedTheOldWay[key] = done
			}
			if done {
				continue
			}
		}
		releases = append(releases, store.HoldRelease{TenantID: row.TenantID, MessageID: row.ID,
			Currency: row.Currency, AmountMinor: row.CostMinor, CampaignID: row.CampaignID})
	}
	return releases, nil
}

// legacyRefundID is the id the journal path gave a batch's refund on one
// wallet before refunds went through message_releases.
func legacyRefundID(batch uuid.UUID, key walletKey) uuid.UUID {
	return uuid.NewSHA1(batch, []byte(key.tenantID.String()+":"+key.currency))
}

// currentRows reads what ClickHouse already holds for the batch's messages.
func (s *Service) currentRows(ctx context.Context, records []store.MessageRecord) (
	map[uuid.UUID]store.MessageRecord, error) {

	if s.ClickHouse == nil || len(records) == 0 {
		return map[uuid.UUID]store.MessageRecord{}, nil
	}
	keys := make([]store.MessageKey, len(records))
	for i, record := range records {
		keys[i] = store.MessageKey{TenantID: record.TenantID, ID: record.ID, CreatedAt: record.CreatedAt}
	}
	return store.LoadMessageStates(ctx, s.ClickHouse, keys)
}

// rowsNotIn drops the rows of write whose message ClickHouse already holds at
// version or later, with their events and rollups, so nothing is counted twice.
func rowsNotIn(write store.MessageWrite, current map[uuid.UUID]store.MessageRecord,
	version uint64) store.MessageWrite {

	var out store.MessageWrite
	skip := map[uuid.UUID]bool{}
	for i, record := range write.Records {
		if held, ok := current[record.ID]; ok && held.Version >= version {
			skip[record.ID] = true
			continue
		}
		out.Records = append(out.Records, record)
		out.Events = append(out.Events, write.Events[i])
		out.Rollups = append(out.Rollups, write.Rollups[i])
	}
	return out
}

// RecoverSends finishes the batches a previous process accepted and did not
// finish. Called at boot once the binds are up, before sends are taken.
func (s *Service) RecoverSends(batches []RecoveredBatch) {
	for _, batch := range batches {
		s.Journal.slots <- struct{}{}
		s.finishBatch(batch.ID, batch.accepted, batch.verdicts, batch.Handed, true)
	}
}
