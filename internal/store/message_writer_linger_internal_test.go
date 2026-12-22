package store

import (
	"context"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/google/uuid"
)

// startLingeringWriter runs a writer with a linger and returns a stop that
// waits for Run.
func startLingeringWriter(t *testing.T, linger time.Duration) (*MessageWriter, func()) {
	w := NewMessageWriter(func(context.Context) (driver.Conn, error) { return nil, nil }, linger, 50_000)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { w.Run(ctx); close(stopped) }()
	return w, func() { cancel(); <-stopped }
}

func waitDone(t *testing.T, requests ...writeRequest) {
	t.Helper()
	for _, request := range requests {
		select {
		case err := <-request.done:
			if err != nil {
				t.Fatalf("write: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("a waiter was never answered")
		}
	}
}

// The point of the linger: small writes that trickle in (API batches, small
// settler batches) share one flush, so ClickHouse gets one part per table for
// all of them instead of one each, and has fewer parts to merge.
func TestALingerGathersSmallWritesIntoOneFlush(t *testing.T) {
	f := installFakeFlushes(t)
	close(f.release)
	w, stop := startLingeringWriter(t, 150*time.Millisecond)
	defer stop()

	small := make([]writeRequest, 5)
	for i := range small {
		small[i] = oneRecord()
		w.requests <- small[i]
		time.Sleep(5 * time.Millisecond)
	}
	waitDone(t, small...)
	if got := f.got(); len(got) != 1 || got[0] != 5 {
		t.Fatalf("flush sizes %v, want [5]: five small writes in one flush", got)
	}
}

// A write that is a decent part on its own (a campaign page: 500 messages and
// 500 events) does not wait out the linger: holding it would only slow the
// campaign, which waits for its queued rows before it submits.
func TestALargeWriteSkipsTheLinger(t *testing.T) {
	f := installFakeFlushes(t)
	close(f.release)
	w, stop := startLingeringWriter(t, time.Hour)
	defer stop()

	page := writeRequest{done: make(chan error, 1)}
	for range lingerEnoughRows / 2 {
		id := uuid.New()
		page.write.Records = append(page.write.Records, MessageRecord{ID: id, Version: 1})
		page.write.Events = append(page.write.Events, MessageEvent{MessageID: id})
	}
	began := time.Now()
	w.requests <- page
	waitDone(t, page)
	if waited := time.Since(began); waited > time.Second {
		t.Fatalf("a page-sized write waited %v for the linger", waited)
	}
}

// The linger bounds how long a row waits for company, counted from when it
// arrived, not from when the last flush ended. Rows that waited out a slow
// flush already waited long enough: they go the moment it ends, so a busy
// writer flushes back to back exactly as with no linger, and no row is held
// for longer than the linger plus one flush.
func TestRowsThatWaitedOutAFlushDoNotLingerAgain(t *testing.T) {
	f := installFakeFlushes(t)
	linger := 150 * time.Millisecond
	w, stop := startLingeringWriter(t, linger)
	defer stop()

	first := oneRecord()
	w.requests <- first
	waitEntered(t, f) // the first flush, held

	second := oneRecord()
	w.requests <- second
	waitQueued(t, w)
	time.Sleep(linger + 50*time.Millisecond) // second has waited longer than the linger
	released := time.Now()
	close(f.release)
	waitEntered(t, f)
	if waited := time.Since(released); waited > linger/2 {
		t.Fatalf("the second flush started %v after the first ended; it should not linger again", waited)
	}
	waitDone(t, first, second)
}

// With a linger, a waiter is still answered right after the flush that wrote
// its rows, and RecentSends has the rows before the waiter hears.
func TestALingeringWriterAnswersRightAfterItsFlush(t *testing.T) {
	f := installFakeFlushes(t)
	close(f.release)
	w, stop := startLingeringWriter(t, 60*time.Millisecond)
	defer stop()

	id := uuid.New()
	record := MessageRecord{ID: id, Version: 1, Status: "accepted", UpdatedAt: time.Now()}
	request := writeRequest{done: make(chan error, 1), write: MessageWrite{
		Records: []MessageRecord{record},
		Refs:    []MessageRef{{Key: "AIRTEL:1", MessageID: id, Record: &record}}}}
	began := time.Now()
	w.requests <- request
	waitDone(t, request)
	if waited := time.Since(began); waited > 500*time.Millisecond {
		t.Fatalf("answered %v after the write, want about the 60 ms linger", waited)
	}
	if _, _, ok := w.Recent().Find("AIRTEL:1"); !ok {
		t.Fatal("the waiter was answered before RecentSends held its ref")
	}
}
