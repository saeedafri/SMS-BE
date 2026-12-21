package sending_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/sending"
	"github.com/saeedafri/sms-be/internal/store"
)

// seedSubmitted writes a campaign message the way the send path does — queued,
// then accepted with its operator id — events and, withRef, the ref.
func (f *fixture) seedSubmitted(campaign uuid.UUID, carrier, ref string, withRef bool) uuid.UUID {
	f.t.Helper()
	ctx := context.Background()
	id, now := uuid.New(), time.Now().UTC()
	queued := store.MessageRecord{TenantID: f.identity.TenantID, ID: id, Channel: "SMS", Country: "IN",
		SenderHeader: "SENDCO", Msisdn: "919876543210", Status: "queued", FraudFlag: "none",
		Segments: 1, CostMinor: 12, Currency: "INR", Carrier: carrier, CampaignID: &campaign,
		CreatedAt: now, UpdatedAt: now, Version: 1}
	accepted := queued
	accepted.Status, accepted.CarrierRef, accepted.Version = "accepted", &ref, 2
	write := store.MessageWrite{
		Records: []store.MessageRecord{queued, accepted},
		Events: []store.MessageEvent{
			{TenantID: f.identity.TenantID, MessageID: id, CampaignID: &campaign, ToState: "queued", OccurredAt: now},
			{TenantID: f.identity.TenantID, MessageID: id, CampaignID: &campaign, FromState: "queued",
				ToState: "accepted", OccurredAt: now},
		},
	}
	if withRef {
		write.Refs = []store.MessageRef{{Key: store.RefKey(carrier, ref), TenantID: f.identity.TenantID,
			MessageID: id, CreatedAt: now}}
	}
	if err := store.WriteMessages(ctx, nil, f.service.ClickHouse, write); err != nil {
		f.t.Fatalf("seed: %v", err)
	}
	return id
}

func (f *fixture) startSettler() *sending.Settler {
	f.t.Helper()
	settler := sending.NewSettler(func(context.Context) (*sending.Service, error) {
		return f.service, nil
	}, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { settler.Run(ctx); close(done) }()
	f.t.Cleanup(func() { stop(); <-done })
	return settler
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Receipts are settled in a batch off the bind's read loop. A failed one
// releases its hold once, however many times the operator repeats it, and the
// campaign's counts follow every transition.
func TestTheSettlerSettlesABatchAndReleasesEachHoldOnce(t *testing.T) {
	f := newFixture(t)
	// Operator ids are unique, and so are these: a fixed one would find the
	// reference an earlier run of this test left behind.
	campaign, one, two := uuid.New(), uuid.NewString(), uuid.NewString()
	delivered := f.seedSubmitted(campaign, "AIRTEL", one, true)
	failed := f.seedSubmitted(campaign, "AIRTEL", two, true)
	before := f.balance()

	settler := f.startSettler()
	settler.Receipt("airtel", connector.DeliveryReport{CarrierRef: one, Delivered: true, Stat: "DELIVRD"})
	for range 3 { // the operator repeats itself
		settler.Receipt("AIRTEL", connector.DeliveryReport{CarrierRef: two, ErrorCode: "UNDELIV:001", Stat: "UNDELIV"})
	}
	waitFor(t, "both receipts settled", func() bool { return settler.Settled.Load() >= 2 })
	time.Sleep(300 * time.Millisecond) // any repeat that would wrongly settle again has had its batch

	if got := f.message(delivered).Status; got != "delivered" {
		t.Errorf("delivered message is %s", got)
	}
	if got := f.message(failed); got.Status != "undelivered" || got.CostMinor != 0 {
		t.Errorf("failed message is %s at %d, want undelivered at 0", got.Status, got.CostMinor)
	}
	if released := f.balance() - before; released != 12 {
		t.Errorf("released %d, want one hold of 12", released)
	}
	if settled := settler.Settled.Load(); settled != 2 {
		t.Errorf("settled %d transitions, want 2", settled)
	}
	counts, err := store.CountCampaignMessages(context.Background(), f.service.ClickHouse, f.identity.TenantID, campaign)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Delivered != 1 || counts.Failed != 1 || counts.Queued != 0 || counts.Sent != 0 {
		t.Errorf("counts %+v, want 1 delivered, 1 failed and nothing queued or sent", counts)
	}
}

// The lost-receipt bug: an operator that answers faster than the send path
// writes its submit response used to have its receipt dropped without a word,
// leaving a delivered message to be expired and refunded. The receipt now
// waits for its message.
func TestAReceiptThatBeatsItsMessageWaitsForIt(t *testing.T) {
	f := newFixture(t)
	settler, ref := f.startSettler(), uuid.NewString()
	settler.Receipt("JIO", connector.DeliveryReport{CarrierRef: ref, Delivered: true, Stat: "DELIVRD"})
	time.Sleep(1500 * time.Millisecond) // the receipt has missed at least once
	id := f.seedSubmitted(uuid.New(), "JIO", ref, true)
	waitFor(t, "the early receipt to settle", func() bool { return f.message(id).Status == "delivered" })
	if unmatched := settler.Unmatched.Load(); unmatched != 0 {
		t.Errorf("%d receipts given up on", unmatched)
	}
}

// A full batch: thousands of receipts in one go. Two receipts passed while a
// batch of thousands built a statement over ClickHouse's size limit and
// failed, forever, on every retry.
func TestTheSettlerSettlesAFullBatch(t *testing.T) {
	f := newFixture(t)
	const n = 3000
	campaign, now := uuid.New(), time.Now().UTC().Truncate(time.Millisecond)
	var write store.MessageWrite
	refs := make([]string, n)
	for i := range refs {
		refs[i] = uuid.NewString()
		record := store.MessageRecord{TenantID: f.identity.TenantID, ID: uuid.New(), Channel: "SMS",
			Country: "IN", SenderHeader: "SENDCO", Msisdn: "919876543210", Status: "accepted",
			FraudFlag: "none", Segments: 1, CostMinor: 12, Currency: "INR", Carrier: "JIO",
			CarrierRef: &refs[i], CampaignID: &campaign, CreatedAt: now, UpdatedAt: now, Version: 2}
		write.Records = append(write.Records, record)
		write.Events = append(write.Events, store.MessageEvent{TenantID: f.identity.TenantID,
			MessageID: record.ID, CampaignID: &campaign, ToState: "accepted", OccurredAt: now})
		write.Refs = append(write.Refs, store.MessageRef{Key: store.RefKey("JIO", refs[i]),
			TenantID: f.identity.TenantID, MessageID: record.ID, CreatedAt: now})
	}
	if err := store.WriteMessages(context.Background(), nil, f.service.ClickHouse, write); err != nil {
		t.Fatal(err)
	}
	settler := f.startSettler()
	for _, ref := range refs {
		settler.Receipt("JIO", connector.DeliveryReport{CarrierRef: ref, Delivered: true, Stat: "DELIVRD"})
	}
	waitFor(t, "every receipt settled", func() bool { return settler.Settled.Load() == n })
	counts, err := store.CountCampaignMessages(context.Background(), f.service.ClickHouse, f.identity.TenantID, campaign)
	if err != nil || counts.Delivered != n || counts.Sent != 0 {
		t.Fatalf("counts %+v (%v), want %d delivered", counts, err, n)
	}
}

// A receipt is answered only once it is on disk, and a process killed before
// settling it leaves it in the log, where the next process settles it.
func TestReceiptsSurviveAProcessKilledBeforeSettlingThem(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	const n = 50
	campaign, refs := uuid.New(), make([]string, n)
	ids := make([]uuid.UUID, n)
	for i := range refs {
		refs[i] = uuid.NewString()
		ids[i] = f.seedSubmitted(campaign, "AIRTEL", refs[i], true)
	}

	// The first process logs and answers every receipt, and dies before its
	// settler gets to any of them: its settler is never run.
	stalled := sending.NewSettler(func(context.Context) (*sending.Service, error) { return f.service, nil }, nil)
	first, _, err := sending.OpenReceiptLog(dir, stalled, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, kill := context.WithCancel(context.Background())
	go first.Run(ctx)
	answered := make(chan struct{}, n)
	for _, ref := range refs {
		first.Append("AIRTEL", connector.DeliveryReport{CarrierRef: ref, Delivered: true, Stat: "DELIVRD"},
			func() { answered <- struct{}{} })
	}
	for range n {
		select {
		case <-answered:
		case <-time.After(5 * time.Second):
			t.Fatal("receipts were not answered once logged")
		}
	}
	kill() // nothing settled; the operator has forgotten them

	// The next process finds them in the log and settles them.
	settler := f.startSettler()
	_, replayed, err := sending.OpenReceiptLog(dir, settler, nil)
	if err != nil {
		t.Fatal(err)
	}
	if replayed != n {
		t.Fatalf("replayed %d receipts, want %d", replayed, n)
	}
	waitFor(t, "replayed receipts settled", func() bool { return settler.Settled.Load() == n })
	for _, id := range ids {
		if got := f.message(id).Status; got != "delivered" {
			t.Fatalf("message %s is %s after replay", id, got)
		}
	}
	waitFor(t, "settled segments removed", func() bool {
		left, _ := filepath.Glob(filepath.Join(dir, "receipts-*.log"))
		return len(left) == 0
	})
}

// resurrect writes a message back as it was, above every version since: what
// ClickHouse shows for a message whose settled row never landed — the process
// died between the refund and the row, or a second path read the message
// before the first path's row was written.
func (f *fixture) resurrect(id uuid.UUID, status string) {
	f.t.Helper()
	record, err := store.LoadMessageState(context.Background(), f.service.ClickHouse, f.identity.TenantID, id)
	if err != nil {
		f.t.Fatalf("read message %s: %v", id, err)
	}
	record.Status, record.CostMinor, record.Version = status, 12, record.Version+100
	record.ErrorCode, record.ErrorClass = nil, nil
	if err := store.InsertMessages(context.Background(), f.service.ClickHouse,
		[]store.MessageRecord{record}); err != nil {
		f.t.Fatalf("resurrect: %v", err)
	}
}

// The double refund on a crash. Settlement refunds in Postgres and writes the
// message's settled row a writer flush later; a process that died in between
// left the message looking accepted, and the receipt log's replay — then the
// reconciler's expiry — each refunded it again.
func TestASettlementReplayedAfterACrashRefundsOnce(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	ref := uuid.NewString()
	id := f.seedSubmitted(uuid.New(), "AIRTEL", ref, true)
	before := f.balance()
	settler := f.startSettler()

	receipt := sending.SettleRequest{Carrier: "AIRTEL", To: messaging.StateUndelivered,
		Report: connector.DeliveryReport{CarrierRef: ref, ErrorCode: "UNDELIV:001", Stat: "UNDELIV"}}
	if err := settler.Settle(ctx, receipt); err != nil {
		t.Fatalf("settle: %v", err)
	}
	createdAt := f.message(id).CreatedAt
	if released := f.balance() - before; released != 12 {
		t.Fatalf("released %d by the receipt, want 12", released)
	}

	// The crash: the refund committed, the undelivered row did not land.
	f.resurrect(id, "accepted")
	// After the restart the receipt log replays the receipt, and the reconciler
	// expires the message it still finds accepted.
	if err := settler.Settle(ctx, receipt); err != nil {
		t.Fatalf("replay: %v", err)
	}
	f.resurrect(id, "accepted")
	if err := settler.Settle(ctx, sending.SettleRequest{Identity: f.identity, To: messaging.StateExpired,
		CreatedAt: createdAt, Report: connector.DeliveryReport{MessageID: id.String(),
			ErrorCode: "EXPIRED", Stat: "EXPIRED"}}); err != nil {
		t.Fatalf("expire: %v", err)
	}
	if got := f.message(id).Status; got != "expired" {
		t.Errorf("message is %s after the expiry, want expired: the expiry never settled", got)
	}
	if released := f.balance() - before; released != 12 {
		t.Errorf("released %d in all, want the one hold of 12: a replay refunded it again", released)
	}
}

// seedLostReply writes an RCS message whose send got no answer, as the send
// path does when the carrier took Relay's own id (Jio, Vi, Google): submitted,
// holding its money, with that id as its ref.
func (f *fixture) seedLostReply(carrier string) uuid.UUID {
	f.t.Helper()
	id, now := uuid.New(), time.Now().UTC()
	ref := id.String()
	queued := store.MessageRecord{TenantID: f.identity.TenantID, ID: id, Channel: "RCS", Country: "IN",
		SenderHeader: "SENDCO", Msisdn: "919876543210", Status: "queued", FraudFlag: "none",
		Segments: 1, CostMinor: 12, Currency: "INR", Carrier: carrier, CreatedAt: now, UpdatedAt: now, Version: 1}
	submitted := queued
	submitted.Status, submitted.CarrierRef, submitted.Version = "submitted", &ref, 2
	write := store.MessageWrite{Records: []store.MessageRecord{queued, submitted},
		Refs: sending.RefsFor([]store.MessageRecord{submitted})}
	if err := store.WriteMessages(context.Background(), nil, f.service.ClickHouse, write); err != nil {
		f.t.Fatalf("seed: %v", err)
	}
	return id
}

// Bug 1 of the 21 Dec 2026 audit: a delivered message whose send reply was
// lost was refunded. Its delivery webhook now finds it and charges it.
func TestADeliveryReportSettlesASendWhoseReplyWasLost(t *testing.T) {
	f := newFixture(t)
	id := f.seedLostReply("JIO")
	before := f.balance()

	settler := f.startSettler()
	settler.Receipt("jio", connector.DeliveryReport{CarrierRef: id.String(), Delivered: true, Stat: "DELIVERED"})
	waitFor(t, "the lost reply's delivery to settle", func() bool { return f.message(id).Status == "delivered" })

	if got := f.message(id); got.CostMinor != 12 {
		t.Errorf("cost = %d, want the hold of 12 kept as the charge", got.CostMinor)
	}
	if moved := f.balance() - before; moved != 0 {
		t.Errorf("balance moved by %d, want 0: a delivery spends the hold already taken", moved)
	}
	if unmatched := settler.Unmatched.Load(); unmatched != 0 {
		t.Errorf("%d receipts matched no message", unmatched)
	}
}

// Bug 3: an intermediate receipt (ACCEPTD, ENROUTE) is not an outcome. It
// used to settle the message undelivered and refund it, and the real DELIVRD
// that followed could not move it back. It now settles nothing.
func TestAnIntermediateReceiptSettlesNothing(t *testing.T) {
	f := newFixture(t)
	ref := uuid.NewString()
	id := f.seedSubmitted(uuid.New(), "AIRTEL", ref, true)
	before := f.balance()

	settler := f.startSettler()
	settler.Receipt("AIRTEL", connector.DeliveryReport{CarrierRef: ref, Stat: "ACCEPTD", ErrorCode: "ACCEPTD:000"})
	settler.Receipt("AIRTEL", connector.DeliveryReport{CarrierRef: ref, Stat: "ENROUTE", ErrorCode: "ENROUTE:000"})
	time.Sleep(time.Second) // both have had their batch
	if got := f.message(id).Status; got != "accepted" {
		t.Fatalf("after intermediate receipts the message is %s, want still accepted", got)
	}

	settler.Receipt("AIRTEL", connector.DeliveryReport{CarrierRef: ref, Delivered: true, Stat: "DELIVRD"})
	waitFor(t, "the final receipt to settle", func() bool { return f.message(id).Status == "delivered" })
	if moved := f.balance() - before; moved != 0 {
		t.Errorf("balance moved by %d, want 0", moved)
	}
}
