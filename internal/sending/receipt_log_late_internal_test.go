package sending

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/saeedafri/sms-be/internal/connector"
)

// review-sendpath-money finding 2: a late submit outcome lived only in memory,
// so a crash or a deploy lost it. Logged here, one not yet applied when the
// process stops is handed to the next process, and its segment is removed once
// it is applied.
func TestALateOutcomeNotAppliedSurvivesInTheReceiptLog(t *testing.T) {
	dir := t.TempDir()
	got := make(chan connector.LateSubmit, 4)
	// The first process logs the outcome and dies before applying it: its
	// handler never marks it done.
	first, _, err := OpenReceiptLogWithLate(dir, nil, func(late connector.LateSubmit, _ func()) {
		got <- late
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	ran := make(chan struct{})
	go func() { first.Run(ctx); close(ran) }()
	want := connector.LateSubmit{MessageID: "m-1", TenantID: "t-1", Carrier: "airtel",
		CreatedAt: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC), Accepted: true, CarrierRef: "4471902"}
	first.AppendLate(want)
	select {
	case late := <-got:
		if late != want {
			t.Fatalf("handed %+v, want %+v", late, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("logged late outcome never handed on")
	}
	stop()
	<-ran

	// The next process gets it again, and applying it empties the log.
	var once sync.Once
	applied := make(chan struct{})
	_, replayed, err := OpenReceiptLogWithLate(dir, nil, func(late connector.LateSubmit, done func()) {
		if late != want {
			t.Errorf("replayed %+v, want %+v", late, want)
		}
		done()
		once.Do(func() { close(applied) })
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if replayed != 1 {
		t.Fatalf("replayed %d entries, want 1", replayed)
	}
	select {
	case <-applied:
	case <-time.After(5 * time.Second):
		t.Fatal("replayed late outcome never handed on")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		left, _ := filepath.Glob(filepath.Join(dir, "receipts-*.log"))
		if len(left) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("segment %v kept after its only entry was applied", left)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
