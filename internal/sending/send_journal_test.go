package sending_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/sending"
	"github.com/saeedafri/sms-be/internal/store"
)

// startJournal opens a send journal in dir and runs it until the test ends.
func startJournal(t *testing.T, dir string) (*sending.SendJournal, []sending.RecoveredBatch) {
	t.Helper()
	journal, recovered, err := sending.OpenSendJournal(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { journal.Run(ctx); close(done) }()
	t.Cleanup(func() { stop(); <-done })
	return journal, recovered
}

// withJournal batches the fixture's sends through a coalescer whose service
// answers from journal, handing them to gateway and writing through ch.
func (f *fixture) withJournal(journal *sending.SendJournal, gateway connector.Connector,
	ch driver.Conn) *sending.Coalescer {

	f.t.Helper()
	coalescer := sending.NewCoalescer(func(context.Context) *sending.Service {
		return &sending.Service{DB: f.service.DB, ClickHouse: ch, Connector: gateway, Journal: journal}
	})
	coalescer.Start()
	f.t.Cleanup(coalescer.Stop)
	f.service.Coalescer = coalescer
	return coalescer
}

func (f *fixture) state(id uuid.UUID) store.MessageRecord {
	f.t.Helper()
	record, err := store.LoadMessageState(context.Background(), f.service.ClickHouse,
		f.identity.TenantID, id)
	if err != nil {
		f.t.Fatalf("message %s: %v", id, err)
	}
	return record
}

func (f *fixture) eventCount(id uuid.UUID) int {
	f.t.Helper()
	var count uint64
	if err := f.service.ClickHouse.QueryRow(context.Background(),
		`SELECT count() FROM message_events WHERE tenant_id = ? AND message_id = ?`,
		f.identity.TenantID, id).Scan(&count); err != nil {
		f.t.Fatal(err)
	}
	return int(count)
}

// The send API answers once the batch is on disk, then finishes it: the
// message reaches the carrier, its row says so, and it is charged once.
func TestAJournalledSendIsAnsweredQueuedAndFinishedInTheBackground(t *testing.T) {
	f := newFixture(t)
	journal, _ := startJournal(t, t.TempDir())
	f.withJournal(journal, f.sandbox, f.service.ClickHouse)
	before := f.balance()

	result, err := f.send("9876543210", "Hello")
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "queued" || result.CostMinor <= 0 {
		t.Fatalf("answer = %+v, want queued with its cost", result)
	}
	journal.Drain()

	if got := f.state(result.MessageID).Status; got != "accepted" {
		t.Fatalf("message is %q after its batch finished, want accepted", got)
	}
	if reports := f.sandbox.TakeReportsFor(result.MessageID.String()); len(reports) != 1 {
		t.Fatalf("the carrier got it %d times, want once", len(reports))
	}
	if spent := before - f.balance(); spent != result.CostMinor {
		t.Fatalf("charged %d, want %d", spent, result.CostMinor)
	}
	if journal.Unfinished() != 0 {
		t.Fatalf("%d batches left unfinished", journal.Unfinished())
	}
}

// stuckGateway takes a batch and never answers until released: a process
// killed while a batch is on the wire.
type stuckGateway struct{ release chan struct{} }

func (stuckGateway) Name() string { return "stuck" }

func (stuckGateway) Health(context.Context) connector.Health { return connector.Health{Healthy: true} }

func (g stuckGateway) Submit(ctx context.Context, _ []connector.Submission) ([]connector.Receipt, error) {
	select {
	case <-g.release:
	case <-ctx.Done():
	}
	return nil, errors.New("released")
}

// A batch the process died holding on the wire may have reached the operator,
// so the next process does not send it again: it stays queued with its hold
// for the reconciler, and the batch is finished.
func TestABatchCaughtOnTheWireIsNotSentTwice(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	stuck := stuckGateway{release: make(chan struct{})}
	t.Cleanup(func() { close(stuck.release) })
	old, _ := startJournal(t, dir)
	f.withJournal(old, stuck, f.service.ClickHouse)

	result, err := f.send("9876543211", "Hello")
	if err != nil || result.Status != "queued" {
		t.Fatalf("answer = %+v, %v", result, err)
	}
	waitForEntry(t, dir, `"k":"handed"`)

	// The next process.
	journal, recovered := startJournal(t, dir)
	if len(recovered) != 1 || !recovered[0].Handed {
		t.Fatalf("recovered %+v, want the one handed batch", recovered)
	}
	service := &sending.Service{DB: f.service.DB, ClickHouse: f.service.ClickHouse,
		Connector: f.sandbox, Journal: journal}
	service.RecoverSends(recovered)

	if reports := f.sandbox.TakeReportsFor(result.MessageID.String()); len(reports) != 0 {
		t.Fatal("a batch that may already have reached the operator was sent again")
	}
	if got := f.state(result.MessageID).Status; got != "queued" {
		t.Fatalf("message is %q, want queued with its hold for the reconciler", got)
	}
	if journal.Unfinished() != 0 {
		t.Fatal("the recovered batch was not finished")
	}
}

// refusingGateway answers every message with an operator refusal.
type refusingGateway struct{}

func (refusingGateway) Name() string { return "refusing" }

func (refusingGateway) Health(context.Context) connector.Health {
	return connector.Health{Healthy: true}
}

func (refusingGateway) Submit(_ context.Context, submissions []connector.Submission) ([]connector.Receipt, error) {
	receipts := make([]connector.Receipt, len(submissions))
	for i, s := range submissions {
		receipts[i] = connector.Receipt{MessageID: s.MessageID, ErrorCode: "0x00000045"}
	}
	return receipts, nil
}

// The operator refused, the verdict reached the journal, and the process died
// before writing it. The next process writes the rows and refunds the hold —
// once, however many times the batch is finished again.
func TestARefusalRecordedBeforeACrashIsRefundedExactlyOnce(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	broken, err := store.OpenClickHouse(context.Background(), os.Getenv("TEST_CLICKHOUSE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	_ = broken.Close() // every write the first process attempts fails
	old, _ := startJournal(t, dir)
	gate := gatedGateway{Connector: refusingGateway{}, release: make(chan struct{})}
	f.withJournal(old, gate, broken)
	before := f.balance()

	result, err := f.send("9876543212", "Hello")
	if err != nil || result.Status != "queued" {
		t.Fatalf("answer = %+v, %v", result, err)
	}
	if f.balance() == before {
		close(gate.release)
		t.Fatal("no hold was taken")
	}
	close(gate.release)
	waitForEntry(t, dir, `"k":"verdicts"`)
	old.Drain()
	// The reconciler expiring the still-queued message and refunding it, as it
	// does once the settled row has been missing 48 h. Through message_releases,
	// like every refund now, so this and the batch's own refund are one refund
	// (review-sendpath-money, finding 5).
	if _, err := store.ReleaseHolds(context.Background(), f.service.DB, []store.HoldRelease{{
		TenantID: f.identity.TenantID, MessageID: result.MessageID, Currency: result.Currency,
		AmountMinor: result.CostMinor}}, func(int) string { return "reconciler expiry" }); err != nil {
		t.Fatal(err)
	}

	journal, recovered := startJournal(t, dir)
	if len(recovered) != 1 {
		t.Fatalf("recovered %d batches, want 1", len(recovered))
	}
	var logs bytes.Buffer
	service := &sending.Service{DB: f.service.DB, ClickHouse: f.service.ClickHouse,
		Connector: f.sandbox, Journal: journal, Logger: slog.New(slog.NewTextHandler(&logs, nil))}
	service.RecoverSends(recovered)
	// And again, as if the process had died before recording that it finished.
	service.RecoverSends(recovered)
	if strings.Contains(logs.String(), "left for the next boot") {
		t.Fatalf("finishing again failed instead of being a no-op:\n%s", logs.String())
	}

	if got := f.state(result.MessageID).Status; got != "carrier_rejected" {
		t.Fatalf("message is %q, want carrier_rejected", got)
	}
	if after := f.balance(); after != before {
		t.Fatalf("balance %d, want %d: the refusal was refunded %s", after, before,
			map[bool]string{true: "twice", false: "not at all"}[after > before])
	}
	if events := f.eventCount(result.MessageID); events != 2 {
		t.Fatalf("%d events, want 2 (queued, carrier_rejected): a replay wrote rows twice", events)
	}
	if reports := f.sandbox.TakeReportsFor(result.MessageID.String()); len(reports) != 0 {
		t.Fatal("a refused message was submitted again on recovery")
	}
	if journal.Unfinished() != 0 {
		t.Fatalf("%d batches unfinished after recovery", journal.Unfinished())
	}
}

func waitForEntry(t *testing.T, dir, entry string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		paths, _ := filepath.Glob(filepath.Join(dir, "sends-*.log"))
		for _, path := range paths {
			if raw, err := os.ReadFile(path); err == nil && strings.Contains(string(raw), entry) {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the journal never recorded %s", entry)
}

// The process died after writing the batch and before taking its money: no
// caller was answered and nothing was paid, so the replay drops it — no row,
// no submission, no charge.
func TestABatchWhoseMoneyWasNeverTakenIsDroppedOnReplay(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	before := f.balance()
	batch, id, now := uuid.New(), uuid.New(), time.Now().UTC().Truncate(time.Millisecond)
	record := store.MessageRecord{TenantID: f.identity.TenantID, ID: id, Channel: "SMS",
		Country: "IN", SenderHeader: "SENDCO", Msisdn: "+919876543214", Status: "queued",
		FraudFlag: "none", Segments: 1, CostMinor: 12, Currency: "INR", CreatedAt: now,
		UpdatedAt: now, Version: 1}
	entry := map[string]any{"k": "accepted", "b": batch, "a": map[string]any{
		"w": store.MessageWrite{Records: []store.MessageRecord{record},
			Events:  []store.MessageEvent{{TenantID: record.TenantID, MessageID: id, ToState: "queued", OccurredAt: now}},
			Rollups: []store.RollupRow{{TenantID: record.TenantID, Hour: now.Truncate(time.Hour), Channel: "SMS", Country: "IN", Status: "queued", MessageCount: 1, SegmentCount: 1, CostMinor: 12, Currency: "INR"}}},
		"o": []map[string]any{{"g": "SMS", "s": connector.Submission{MessageID: id.String(),
			Msisdn: record.Msisdn, Body: "Hello", Channel: "SMS", Country: "IN",
			TenantID: record.TenantID.String(), CreatedAt: now}}},
	}}
	line, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sends-00000000000000000001.log"), append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	journal, recovered := startJournal(t, dir)
	if len(recovered) != 1 {
		t.Fatalf("recovered %d batches, want 1", len(recovered))
	}
	service := &sending.Service{DB: f.service.DB, ClickHouse: f.service.ClickHouse,
		Connector: f.sandbox, Journal: journal}
	service.RecoverSends(recovered)

	if reports := f.sandbox.TakeReportsFor(id.String()); len(reports) != 0 {
		t.Fatal("a message nobody paid for was sent")
	}
	if _, err := store.LoadMessageState(context.Background(), f.service.ClickHouse,
		f.identity.TenantID, id); err == nil {
		t.Fatal("a message nobody paid for was recorded")
	}
	if f.balance() != before {
		t.Fatal("the wallet moved for a batch whose hold was never taken")
	}
	if journal.Unfinished() != 0 {
		t.Fatal("the dropped batch was not finished")
	}
}

// keyRecorder is an IdempotencyRecorder that remembers what it was asked.
type keyRecorder struct {
	mu        sync.Mutex
	completed []sending.KeyedOutcome
	released  []sending.IdempotencyRef
}

func (r *keyRecorder) CompleteKeyedSends(_ context.Context, _ uuid.UUID, outcomes []sending.KeyedOutcome) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.completed = append(r.completed, outcomes...)
	return nil
}

func (r *keyRecorder) ReleaseKeyedSends(_ context.Context, _ uuid.UUID, refs []sending.IdempotencyRef) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.released = append(r.released, refs...)
	return nil
}

// A keyed send journaled and answered, then caught by a crash before its
// outcome was stored on its key: recovery stores the answer the caller got, so
// the client's retry replays it instead of taking the stale claim over and
// sending again (review-idempotency-security, finding 4).
func TestRecoveryStoresAKeyedSendsAnswerOnItsKey(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	broken, err := store.OpenClickHouse(context.Background(), os.Getenv("TEST_CLICKHOUSE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	_ = broken.Close() // the first process never finishes the batch
	old, _ := startJournal(t, dir)
	f.withJournal(old, f.sandbox, broken)

	ref := &sending.IdempotencyRef{Scope: "messages.send", Key: "order-" + uuid.NewString()}
	result, err := f.service.Send(context.Background(), f.identity, sending.SendRequest{
		SenderID: f.senderID, TemplateID: &f.templateID, Msisdn: "9876543215",
		Body: "Hello", Idempotency: ref})
	if err != nil || result.Status != "queued" {
		t.Fatalf("answer = %+v, %v", result, err)
	}
	waitForEntry(t, dir, `"k":"verdicts"`)
	old.Drain()

	journal, recovered := startJournal(t, dir)
	keys := &keyRecorder{}
	service := &sending.Service{DB: f.service.DB, ClickHouse: f.service.ClickHouse,
		Connector: f.sandbox, Journal: journal, Idempotency: keys}
	service.RecoverSends(recovered)

	if len(keys.completed) != 1 {
		t.Fatalf("recovery stored %d answers, want the one keyed send's", len(keys.completed))
	}
	got := keys.completed[0]
	if got.IdempotencyRef != *ref || got.Result != result {
		t.Fatalf("stored %+v, want %+v on %+v: a retry must replay what the caller was told",
			got, result, *ref)
	}
	if reports := f.sandbox.TakeReportsFor(result.MessageID.String()); len(reports) != 1 {
		t.Fatalf("the message reached the carrier %d times, want once", len(reports))
	}
}

// gatedGateway holds every submission until release is closed, so a test can
// look at the wallet between the hold and the carrier's verdict.
type gatedGateway struct {
	connector.Connector
	release chan struct{}
}

func (g gatedGateway) Submit(ctx context.Context, submissions []connector.Submission) ([]connector.Receipt, error) {
	<-g.release
	return g.Connector.Submit(ctx, submissions)
}
