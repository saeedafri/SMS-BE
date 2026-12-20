package store

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/google/uuid"
)

// fakeFlushes stands in for ClickHouse: it records how many message rows each
// flush carried and holds the first flush until released.
type fakeFlushes struct {
	mu      sync.Mutex
	sizes   []int
	entered chan struct{}
	release chan struct{}
}

func installFakeFlushes(t *testing.T) *fakeFlushes {
	f := &fakeFlushes{entered: make(chan struct{}, 100), release: make(chan struct{})}
	restore := flushInsert
	t.Cleanup(func() { flushInsert = restore })
	flushInsert = func(_ context.Context, _ driver.Conn, table int, b *flushBatch) error {
		if table != flushMessages {
			return nil
		}
		f.mu.Lock()
		f.sizes = append(f.sizes, len(b.write.Records))
		first := len(f.sizes) == 1
		f.mu.Unlock()
		f.entered <- struct{}{}
		if first {
			<-f.release
		}
		return nil
	}
	return f
}

func (f *fakeFlushes) got() []int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int(nil), f.sizes...)
}

func oneRecord() writeRequest {
	return writeRequest{done: make(chan error, 1), write: MessageWrite{
		Records: []MessageRecord{{ID: uuid.New(), Version: 1, UpdatedAt: time.Now()}}}}
}

// startWriter runs a writer with no linger and returns a stop that waits for Run.
func startWriter(t *testing.T, maxRows int) (*MessageWriter, func()) {
	w := NewMessageWriter(func(context.Context) (driver.Conn, error) { return nil, nil }, 0, maxRows)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { w.Run(ctx); close(stopped) }()
	return w, func() { cancel(); <-stopped }
}

// waitQueued waits until Run has taken every queued request into its pending set.
func waitQueued(t *testing.T, w *MessageWriter) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for len(w.requests) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("the writer stopped reading requests while a flush ran")
		}
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond) // the append after the receive
}

func waitEntered(t *testing.T, f *fakeFlushes) {
	t.Helper()
	select {
	case <-f.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("no flush started")
	}
}

// A write to an idle writer is flushed at once, with no timer to wait out;
// what arrives while that flush runs is gathered into the next flush; and no
// waiter is answered before its own rows are written.
func TestGroupCommitFlushesAtOnceAndGathersWhatArrivesMeanwhile(t *testing.T) {
	f := installFakeFlushes(t)
	w, stop := startWriter(t, 50_000)
	defer stop()

	first := oneRecord()
	w.requests <- first
	waitEntered(t, f) // started without any tick

	waiting := make([]writeRequest, 30)
	for i := range waiting {
		waiting[i] = oneRecord()
		w.requests <- waiting[i]
	}
	waitQueued(t, w)
	select {
	case <-first.done:
		t.Fatal("a waiter was answered before its flush finished")
	case <-waiting[0].done:
		t.Fatal("a waiter was answered before its rows were flushed")
	default:
	}
	close(f.release)
	waitEntered(t, f)
	for _, request := range append(waiting, first) {
		select {
		case err := <-request.done:
			if err != nil {
				t.Fatalf("write: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("a waiter was never answered")
		}
	}
	if got := f.got(); len(got) != 2 || got[0] != 1 || got[1] != 30 {
		t.Fatalf("flush sizes %v, want [1 30]: one immediate flush, then everything that waited", got)
	}
}

// A backlog is written in flushes of at most maxRows, never one giant insert.
func TestGroupCommitCapsEachFlush(t *testing.T) {
	f := installFakeFlushes(t)
	w, stop := startWriter(t, 10)
	defer stop()

	w.requests <- oneRecord()
	waitEntered(t, f)
	backlog := make([]writeRequest, 25)
	for i := range backlog {
		backlog[i] = oneRecord()
		w.requests <- backlog[i]
	}
	waitQueued(t, w)
	close(f.release)
	for _, request := range backlog {
		select {
		case <-request.done:
		case <-time.After(2 * time.Second):
			t.Fatal("a backlog write was never answered")
		}
	}
	if got := f.got(); len(got) != 4 || got[0] != 1 || got[1] != 10 || got[2] != 10 || got[3] != 5 {
		t.Fatalf("flush sizes %v, want [1 10 10 5]", got)
	}
}

func TestTakeBatchKeepsOrderAndAlwaysTakesOne(t *testing.T) {
	big := writeRequest{write: MessageWrite{Records: make([]MessageRecord, 20)}}
	small := oneRecord()
	taken, rest := takeBatch([]writeRequest{big, small}, 10)
	if len(taken) != 1 || len(taken[0].write.Records) != 20 || len(rest) != 1 {
		t.Fatalf("an oversized request must go alone and first: taken %d, rest %d", len(taken), len(rest))
	}
	taken, rest = takeBatch([]writeRequest{small, small, small}, 2)
	if len(taken) != 2 || len(rest) != 1 {
		t.Fatalf("taken %d, rest %d, want 2 and 1", len(taken), len(rest))
	}
}

// With a linger, an idle writer waits that long for company before flushing.
func TestALingerHoldsTheFirstRowsOfAnIdleWriter(t *testing.T) {
	f := installFakeFlushes(t)
	close(f.release)
	w := NewMessageWriter(func(context.Context) (driver.Conn, error) { return nil, nil },
		80*time.Millisecond, 50_000)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)
	began := time.Now()
	request := oneRecord()
	w.requests <- request
	<-request.done
	if waited := time.Since(began); waited < 60*time.Millisecond {
		t.Fatalf("flushed after %v, want the 80 ms linger", waited)
	}
}

// Stopping still writes what waits, including writes nobody waits for.
func TestAStoppedWriterWritesWhatIsStillWaiting(t *testing.T) {
	f := installFakeFlushes(t)
	close(f.release)
	w := NewMessageWriter(func(context.Context) (driver.Conn, error) { return nil, nil },
		time.Hour, 50_000)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { w.Run(ctx); close(stopped) }()
	landed := make(chan error, 1)
	w.WriteLater(MessageWrite{Records: []MessageRecord{{ID: uuid.New()}}}, func(err error) { landed <- err })
	cancel()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after the stop")
	}
	if got := f.got(); len(got) != 1 || got[0] != 1 {
		t.Fatalf("flush sizes %v, want the in-flight write flushed at the stop", got)
	}
	select {
	case err := <-landed:
		t.Fatalf("WriteLater reported a failure: %v", err)
	default:
	}
}
