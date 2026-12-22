package sending

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

// Review 2026-12-20, finding 1: a keyed send that outwaited its caller while
// still queued was sent and charged anyway, after the API had told the client
// it failed, and the client's retry sent it again. These pin the claim between
// a caller and the batch: exactly one of them owns a queued send.

func pendingFor(tenant uuid.UUID) *pendingSend {
	return &pendingSend{ctx: context.Background(), identity: store.Identity{TenantID: tenant},
		outcome: make(chan sendOutcome, 1)}
}

// A send its caller abandoned while queued is skipped by the batch: never
// resolved, never answered, never sent. The live one beside it still runs.
func TestAQueuedSendItsCallerAbandonedIsNeverSent(t *testing.T) {
	c := NewCoalescer(func(context.Context) *Service { return nil })
	tenant := uuid.New()
	abandoned, live := pendingFor(tenant), pendingFor(tenant)
	if !abandoned.abandon() {
		t.Fatal("a queued send could not be abandoned")
	}
	shard := c.queues[c.bind(tenant)] // one count per send, as admit does
	c.bind(tenant)
	shard <- abandoned
	shard <- live
	c.Start()
	defer c.Stop()

	select {
	case outcome := <-live.outcome:
		if outcome.err == nil || !strings.Contains(outcome.err.Error(), "not available") {
			t.Fatalf("live send answered %v, want the batch's own answer", outcome.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the live send was never processed")
	}
	if len(abandoned.outcome) != 0 {
		t.Fatal("an abandoned send was put into a batch")
	}
	if abandoned.take() {
		t.Fatal("an abandoned send could still be taken")
	}
}

// Out of time while queued, submit withdraws the send and says nothing went
// out; the worker that later finds it never starts a batch for it.
func TestSubmitWithdrawsASendStillQueuedAtItsDeadline(t *testing.T) {
	var resolved atomic.Int32
	c := NewCoalescer(func(context.Context) *Service { resolved.Add(1); return nil })

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := c.submit(ctx, store.Identity{TenantID: uuid.New()}, SendRequest{})
	if !errors.Is(err, ErrSendAbandoned) {
		t.Fatalf("submit = %v, want ErrSendAbandoned", err)
	}

	c.Start()
	time.Sleep(100 * time.Millisecond)
	c.Stop()
	if n := resolved.Load(); n != 0 {
		t.Fatalf("a batch was started %d times for a send nobody was waiting for", n)
	}
}

// Once a batch has taken a send it may be on the wire, so a caller whose
// deadline passes keeps waiting and gets the real outcome — not a timeout for
// a message that was sent.
func TestACallerWaitsForASendABatchHasTaken(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	c := NewCoalescer(func(context.Context) *Service {
		close(entered)
		<-release
		return nil // answered "not available": the batch's own outcome
	})
	c.Start()
	defer c.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := c.submit(ctx, store.Identity{TenantID: uuid.New()}, SendRequest{})
		done <- err
	}()
	<-entered
	<-ctx.Done()
	time.Sleep(20 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("submit returned %v while its batch was still running", err)
	default:
	}
	close(release)
	err := <-done
	if errors.Is(err, ErrSendAbandoned) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("submit = %v, want the batch's outcome", err)
	}
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("submit = %v, want the batch's answer", err)
	}
}

// What a retry replays is what the caller was told: the answer stored on a key
// is built from the same row the caller's answer is.
func TestTheStoredAnswerIsTheAnswerTheCallerGot(t *testing.T) {
	code := "suppressed"
	queued := store.MessageRecord{ID: uuid.New(), Status: "queued", CostMinor: 24,
		Currency: "INR", Segments: 2}
	refused := store.MessageRecord{ID: uuid.New(), Status: "rejected", ErrorCode: &code,
		Currency: "INR", Segments: 1}

	if got := answerFor(queued); got != (SendResult{MessageID: queued.ID, Status: "queued",
		CostMinor: 24, Currency: "INR", Segments: 2}) {
		t.Errorf("queued answer = %+v", got)
	}
	if got := answerFor(refused); got != (SendResult{MessageID: refused.ID, Status: "rejected",
		FailureCode: "suppressed", Currency: "INR", Segments: 1}) {
		t.Errorf("refused answer = %+v", got)
	}
}

type recordedKeys struct {
	completed map[uuid.UUID][]KeyedOutcome
	released  map[uuid.UUID][]IdempotencyRef
}

func (r *recordedKeys) CompleteKeyedSends(_ context.Context, tenant uuid.UUID, outcomes []KeyedOutcome) error {
	r.completed[tenant] = append(r.completed[tenant], outcomes...)
	return nil
}

func (r *recordedKeys) ReleaseKeyedSends(_ context.Context, tenant uuid.UUID, refs []IdempotencyRef) error {
	r.released[tenant] = append(r.released[tenant], refs...)
	return nil
}

// A batch's keys travel through the journal, and the answers go to each key's
// own tenant; a message whose money was never taken has its claim given back
// instead of answered.
func TestAJournalledBatchKeepsItsIdempotencyKeys(t *testing.T) {
	dir := t.TempDir()
	journal, _, closeJournal := openJournal(t, dir)
	tenantA, tenantB := uuid.New(), uuid.New()
	paid, unpaid, other, unkeyed := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	batch := acceptedBatch{
		Write: store.MessageWrite{Records: []store.MessageRecord{
			{TenantID: tenantA, ID: paid, Status: "queued", CostMinor: 12, Currency: "INR", Segments: 1},
			{TenantID: tenantA, ID: unpaid, Status: "queued", CostMinor: 12, Currency: "USD", Segments: 1},
			{TenantID: tenantB, ID: other, Status: "queued", Currency: "INR", Segments: 1},
			{TenantID: tenantB, ID: unkeyed, Status: "queued", Currency: "INR", Segments: 1},
		}, Events: make([]store.MessageEvent, 4), Rollups: make([]store.RollupRow, 4)},
		Keys: map[uuid.UUID]IdempotencyRef{
			paid:   {Scope: "messages.send", Key: "a-1"},
			unpaid: {Scope: "messages.send", Key: "a-2"},
			other:  {Scope: "messages.send:test", Key: "b-1"},
		},
	}
	if err := journal.accept(context.Background(), uuid.New(), batch); err != nil {
		t.Fatal(err)
	}
	closeJournal()
	_, recovered, closeJournal := openJournal(t, dir)
	defer closeJournal()
	if len(recovered) != 1 || len(recovered[0].accepted.Keys) != 3 {
		t.Fatalf("recovered %+v, want one batch with its 3 keys", recovered)
	}

	kept := onlyMessages(recovered[0].accepted, map[uuid.UUID]bool{paid: true, other: true, unkeyed: true})
	keys := &recordedKeys{completed: map[uuid.UUID][]KeyedOutcome{}, released: map[uuid.UUID][]IdempotencyRef{}}
	s := &Service{Idempotency: keys}
	if err := s.releaseKeys(context.Background(), droppedKeys(recovered[0].accepted, kept)); err != nil {
		t.Fatal(err)
	}
	if err := s.completeKeys(context.Background(), keyedOutcomes(kept.Write.Records, kept.Keys)); err != nil {
		t.Fatal(err)
	}

	if got := keys.released[tenantA]; len(got) != 1 || got[0].Key != "a-2" {
		t.Errorf("released %+v, want only the unpaid a-2", keys.released)
	}
	if got := keys.completed[tenantA]; len(got) != 1 || got[0].Key != "a-1" ||
		got[0].Result.MessageID != paid || got[0].Result.Status != "queued" || got[0].Result.CostMinor != 12 {
		t.Errorf("tenant A completed %+v", got)
	}
	if got := keys.completed[tenantB]; len(got) != 1 || got[0].Scope != "messages.send:test" ||
		got[0].Result.MessageID != other {
		t.Errorf("tenant B completed %+v", got)
	}
}
