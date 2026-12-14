package sending

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/store"
)

func openJournal(t *testing.T, dir string) (*SendJournal, []RecoveredBatch, func()) {
	t.Helper()
	journal, recovered, err := OpenSendJournal(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { journal.Run(ctx); close(done) }()
	return journal, recovered, func() { stop(); <-done }
}

func journalBatch(body string, oneTime bool) acceptedBatch {
	id := uuid.New()
	return acceptedBatch{
		Write: store.MessageWrite{Records: []store.MessageRecord{{ID: id, Status: "queued"}}},
		Outbound: []outbound{{Group: "SMS", OneTime: oneTime,
			Submission: connector.Submission{MessageID: id.String(), Body: body}}},
	}
}

// A process that dies leaves its unfinished batches behind, and only those:
// each with how far it got.
func TestTheJournalReplaysOnlyUnfinishedBatches(t *testing.T) {
	dir := t.TempDir()
	journal, _, closeJournal := openJournal(t, dir)
	ctx := context.Background()
	notHanded, handed, finished := uuid.New(), uuid.New(), uuid.New()
	for _, batch := range []uuid.UUID{notHanded, handed, finished} {
		if err := journal.accept(ctx, batch, journalBatch("Hello", false)); err != nil {
			t.Fatal(err)
		}
	}
	verdicts := map[string]connector.Receipt{"m": {MessageID: "m", Accepted: true, CarrierRef: "r1"}}
	if err := journal.write(ctx, journalEntry{Kind: journalHanded, Batch: handed}); err != nil {
		t.Fatal(err)
	}
	if err := journal.write(ctx, journalEntry{Kind: journalVerdicts, Batch: handed, Verdicts: verdicts}); err != nil {
		t.Fatal(err)
	}
	journal.finished(finished)
	closeJournal()

	journal, recovered, closeJournal := openJournal(t, dir)
	got := map[uuid.UUID]RecoveredBatch{}
	for _, batch := range recovered {
		got[batch.ID] = batch
	}
	if len(got) != 2 {
		t.Fatalf("recovered %d batches, want the 2 unfinished", len(got))
	}
	if batch := got[notHanded]; batch.Handed || batch.verdicts != nil {
		t.Errorf("a batch never handed came back handed %v, verdicts %v", batch.Handed, batch.verdicts)
	}
	if batch := got[handed]; !batch.Handed || batch.verdicts["m"].CarrierRef != "r1" {
		t.Errorf("the handed batch lost its verdicts: %+v", batch)
	}
	if _, back := got[finished]; back {
		t.Error("a finished batch was replayed")
	}

	// Once both are finished, nothing of the old process is left on disk. (The
	// new process's own segment, holding these "finished" lines, stays open
	// until it is sealed.)
	oldSegments, _ := filepath.Glob(filepath.Join(dir, "sends-*.log"))
	journal.finished(notHanded)
	journal.finished(handed)
	for _, path := range oldSegments {
		if _, err := os.Stat(path); err == nil {
			t.Fatalf("the old process's segment %s is still there after every batch finished", path)
		}
	}
	closeJournal()
	if left, _ := filepath.Glob(filepath.Join(dir, "sends-*.log")); len(left) != 0 {
		t.Fatalf("segments left once sealed with nothing unfinished: %v", left)
	}
}

// A one-time code is never at rest: the disk copy of an accepted batch has no
// text for it, while an ordinary message keeps its text for a replay.
func TestTheJournalNeverStoresAOneTimeCode(t *testing.T) {
	dir := t.TempDir()
	journal, _, closeJournal := openJournal(t, dir)
	ctx := context.Background()
	if err := journal.accept(ctx, uuid.New(), journalBatch("Your login code is 482913", true)); err != nil {
		t.Fatal(err)
	}
	if err := journal.accept(ctx, uuid.New(), journalBatch("Your order 771 has shipped", false)); err != nil {
		t.Fatal(err)
	}
	closeJournal()
	var all strings.Builder
	paths, _ := filepath.Glob(filepath.Join(dir, "sends-*.log"))
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(raw)
	}
	if strings.Contains(all.String(), "482913") {
		t.Fatal("a one-time code was written to the send journal")
	}
	if !strings.Contains(all.String(), "Your order 771 has shipped") {
		t.Fatal("an ordinary message lost its text, so a replay could not send it")
	}
}

// A batch waits for a slot, so a stuck operator turns into callers waiting
// rather than into unbounded memory.
func TestTheJournalBoundsTheBatchesInFlight(t *testing.T) {
	journal, _, closeJournal := openJournal(t, t.TempDir())
	defer closeJournal()
	ctx := context.Background()
	for range journalSlots {
		if err := journal.accept(ctx, uuid.New(), journalBatch("Hi", false)); err != nil {
			t.Fatal(err)
		}
	}
	full, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if err := journal.accept(full, uuid.New(), journalBatch("Hi", false)); err == nil {
		t.Fatal("a batch was accepted past the in-flight bound")
	}
}
