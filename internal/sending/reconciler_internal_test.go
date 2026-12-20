package sending

import (
	"bytes"
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

// fakeMessages stands in for ClickHouse's messages table as the reconciler
// reads it: the newest version of each message, the rows each query read, and
// the settlement path that moves them.
type fakeMessages struct {
	rows      map[uuid.UUID]*store.MessageRecord
	rowsRead  uint64
	queries   int
	readFails error
	settleErr func(store.MessageRecord) error
	// settledElsewhere: the settlement path finds these already moved.
	settledElsewhere map[uuid.UUID]bool
}

func newFakeMessages() *fakeMessages {
	return &fakeMessages{rows: map[uuid.UUID]*store.MessageRecord{}, settledElsewhere: map[uuid.UUID]bool{}}
}

func (f *fakeMessages) add(created, updated time.Time, status string) uuid.UUID {
	id := uuid.New()
	f.rows[id] = &store.MessageRecord{TenantID: uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		ID: id, Status: status, CreatedAt: created, UpdatedAt: updated, Version: 2}
	return id
}

func keyLess(a, b store.MessageRecord) bool {
	if c := bytes.Compare(a.TenantID[:], b.TenantID[:]); c != 0 {
		return c < 0
	}
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.Before(b.CreatedAt)
	}
	return bytes.Compare(a.ID[:], b.ID[:]) < 0
}

func (f *fakeMessages) read(_ context.Context, from, to time.Time, after *store.MessageKey,
	limit int) ([]store.MessageRecord, uint64, error) {

	f.queries++
	if f.readFails != nil {
		return nil, 0, f.readFails
	}
	var all []store.MessageRecord
	var read uint64
	for _, row := range f.rows {
		if row.CreatedAt.Before(from) || !row.CreatedAt.Before(to) {
			continue
		}
		read++ // FINAL reads every row of the slice, held or not
		if row.Status == "queued" || row.Status == "submitted" || row.Status == "accepted" {
			all = append(all, *row)
		}
	}
	sort.Slice(all, func(i, j int) bool { return keyLess(all[i], all[j]) })
	var out []store.MessageRecord
	for _, row := range all {
		if after != nil && !keyLess(store.MessageRecord{TenantID: after.TenantID, CreatedAt: after.CreatedAt,
			ID: after.ID}, row) {
			continue
		}
		if len(out) == limit {
			break
		}
		out = append(out, row)
	}
	f.rowsRead += read
	return out, read, nil
}

func (f *fakeMessages) load(_ context.Context, keys []store.MessageKey) (map[uuid.UUID]store.MessageRecord, error) {
	out := map[uuid.UUID]store.MessageRecord{}
	for _, key := range keys {
		if row, ok := f.rows[key.ID]; ok {
			out[key.ID] = *row
		}
	}
	return out, nil
}

func (f *fakeMessages) settle(_ context.Context, requests []SettleRequest) []error {
	errs := make([]error, len(requests))
	for i, request := range requests {
		id := uuid.MustParse(request.Report.MessageID)
		row := f.rows[id]
		if f.settleErr != nil {
			if errs[i] = f.settleErr(*row); errs[i] != nil {
				continue
			}
		}
		if f.settledElsewhere[id] {
			continue // nothing to change: no changed()
		}
		row.Status, row.Version = "expired", row.Version+1
		request.changed()
	}
	return errs
}

func (f *fakeMessages) run(sweep *ReconcileSweep, now time.Time, limit int) *reconcileRun {
	r := newReconcileRun(&Service{}, sweep, now, DefaultValidityWindow, limit)
	r.read, r.load, r.settle = f.read, f.load, f.settle
	return r
}

type memoryWatermarks map[string]time.Time

func (m memoryWatermarks) LoadWatermark(_ context.Context, name string) (time.Time, bool, error) {
	at, ok := m[name]
	return at, ok, nil
}

func (m memoryWatermarks) SaveWatermark(_ context.Context, name string, at time.Time) error {
	m[name] = at
	return nil
}

// Finding 3: each message is read once by the front, not once a call. Ticks
// that follow read only what crossed the cutoff since, and the front's place
// survives a restart.
func TestTheReconcilerReadsEachMessageOnceAndResumesWhereItStopped(t *testing.T) {
	f := newFakeMessages()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	cutoff := now.Add(-DefaultValidityWindow)
	// Five hours of due messages behind the cutoff, one a minute.
	var due []uuid.UUID
	for at := cutoff.Add(-5 * time.Hour); at.Before(cutoff.Add(-reconcileFrontLag)); at = at.Add(time.Minute) {
		due = append(due, f.add(at, at.Add(2*time.Second), "accepted"))
	}
	// Delivered ones are read by FINAL but never touched.
	f.add(cutoff.Add(-time.Hour), cutoff.Add(-time.Hour), "delivered")

	marks := memoryWatermarks{}
	sweep := &ReconcileSweep{Watermarks: marks}
	expired, err := f.run(sweep, now, 7).do(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if expired != len(due) {
		t.Errorf("expired %d, want %d", expired, len(due))
	}
	for _, id := range due {
		if f.rows[id].Status != "expired" {
			t.Fatalf("message created %v is %s", f.rows[id].CreatedAt, f.rows[id].Status)
		}
	}
	saved := marks[frontWatermark]
	if want := cutoff.Add(-reconcileFrontLag); !saved.Equal(want) {
		t.Errorf("front saved at %v, want %v", saved, want)
	}

	// A quiet tick 15 minutes later reads only the 15 minutes that crossed.
	f.rowsRead, f.queries = 0, 0
	for at := saved; at.Before(saved.Add(15 * time.Minute)); at = at.Add(time.Minute) {
		f.add(at, at, "accepted")
	}
	later := now.Add(15 * time.Minute)
	front := f.run(sweep, later, 50_000)
	front.sweep.catchUpEnd = time.Time{}
	if err := front.advanceFront(context.Background(), later.Add(-DefaultValidityWindow-reconcileFrontLag)); err != nil {
		t.Fatal(err)
	}
	if f.rowsRead != 15 {
		t.Errorf("the front read %d rows on a quiet tick, want the 15 that crossed the cutoff", f.rowsRead)
	}

	// A new process with the same saved place starts there, not 6 h back.
	restarted := &ReconcileSweep{Watermarks: marks}
	f.rowsRead = 0
	r := f.run(restarted, later, 50_000)
	if err := r.advanceFront(context.Background(), later.Add(-DefaultValidityWindow-reconcileFrontLag)); err != nil {
		t.Fatal(err)
	}
	if f.rowsRead != 0 {
		t.Errorf("a restarted reconciler re-read %d rows behind its saved place", f.rowsRead)
	}
}

// Finding 14: the count is of messages actually moved. One another path
// settled since the read is not an expiry.
func TestTheReconcilerCountsOnlyMessagesItMoved(t *testing.T) {
	f := newFakeMessages()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	at := now.Add(-DefaultValidityWindow - time.Hour)
	moved := f.add(at, at, "accepted")
	f.settledElsewhere[f.add(at.Add(time.Second), at, "accepted")] = true
	expired, err := f.run(&ReconcileSweep{}, now, 100).do(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if expired != 1 || f.rows[moved].Status != "expired" {
		t.Errorf("counted %d, want 1: only the message that moved", expired)
	}
}

// Finding 14: a failed ClickHouse read is marked as one — the caller drops the
// handle only then — and a failed refund is not.
func TestOnlyAClickHouseReadFailureIsReportedAsOne(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	f := newFakeMessages()
	f.readFails = errors.New("clickhouse: connection reset")
	if _, err := f.run(&ReconcileSweep{}, now, 100).do(context.Background()); !errors.Is(err, ErrReconcileRead) {
		t.Errorf("err %v, want ErrReconcileRead", err)
	}

	f = newFakeMessages()
	at := now.Add(-DefaultValidityWindow - time.Hour)
	id := f.add(at, at, "accepted")
	f.settleErr = func(store.MessageRecord) error { return errors.New("store: release holds: deadlock detected") }
	sweep := &ReconcileSweep{}
	_, err := f.run(sweep, now, 100).do(context.Background())
	if err == nil || errors.Is(err, ErrReconcileRead) {
		t.Errorf("err %v, want a refund failure that is not a ClickHouse one", err)
	}
	// Kept and tried again by primary key, not left to the next full scan.
	if _, kept := sweep.deferred[id]; !kept {
		t.Error("a message whose expiry failed was not kept to retry")
	}
	f.settleErr = nil
	if expired, err := f.run(sweep, now.Add(time.Minute), 100).do(context.Background()); err != nil || expired != 1 {
		t.Errorf("retry expired %d (%v), want 1", expired, err)
	}
}

// A message read held but moved after it was created is not due yet: it is
// kept, and expired once its own window has passed — unless it moved again.
func TestAMessageThatMovedLateIsExpiredOnItsOwnClock(t *testing.T) {
	f := newFakeMessages()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	created := now.Add(-DefaultValidityWindow - time.Hour)
	id := f.add(created, now.Add(-time.Hour), "accepted") // accepted 47 h after creation
	sweep := &ReconcileSweep{}
	if expired, _ := f.run(sweep, now, 100).do(context.Background()); expired != 0 {
		t.Fatalf("expired %d messages still inside their window", expired)
	}
	if expired, _ := f.run(sweep, now.Add(30*time.Minute), 100).do(context.Background()); expired != 0 {
		t.Fatal("expired before its own window passed")
	}
	if expired, _ := f.run(sweep, now.Add(DefaultValidityWindow), 100).do(context.Background()); expired != 1 ||
		f.rows[id].Status != "expired" {
		t.Errorf("not expired once its window passed (%s)", f.rows[id].Status)
	}
}

// The catch-up finds a due message the front had already passed — its row
// landed late — within a row budget per call.
func TestTheCatchUpFindsAMessageBehindTheFront(t *testing.T) {
	f := newFakeMessages()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	sweep := &ReconcileSweep{}
	if _, err := f.run(sweep, now, 100).do(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Written three days behind the front after it passed.
	at := sweep.front.Add(-72 * time.Hour)
	id := f.add(at, at, "accepted")
	for tick := 0; tick < 4 && f.rows[id].Status != "expired"; tick++ {
		if _, err := f.run(sweep, now.Add(time.Duration(tick)*15*time.Minute), 100).do(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if f.rows[id].Status != "expired" {
		t.Error("the catch-up never found a message behind the front")
	}
}

func TestTheDeferredSetIsBounded(t *testing.T) {
	sweep := &ReconcileSweep{}
	for range reconcileDeferredMax + 10 {
		sweep.keepFor(store.MessageRecord{ID: uuid.New()}, time.Now())
	}
	if len(sweep.deferred) != reconcileDeferredMax {
		t.Errorf("deferred %d, want the cap %d", len(sweep.deferred), reconcileDeferredMax)
	}
}
