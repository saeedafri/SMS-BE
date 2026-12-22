package telemetry

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Profiled 22 Dec 2026 (runs-profile-2026-12-22/ANALYSIS.md §3): 98 % of all
// mutex delay was slog's JSON handler holding its lock across write(2) to
// docker's stdout pipe, 64–71 waiters and ~8 ms per request before the
// response flushed. Every line must still be written (legal retention), so
// stdout is buffered behind the lock instead of sampled.

// sink is a goroutine-safe destination that records every write.
type sink struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	writes int
	gate   chan struct{} // when set, each write waits for it
}

func (s *sink) Write(p []byte) (int, error) {
	if s.gate != nil {
		<-s.gate
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writes++
	return s.buf.Write(p)
}

func (s *sink) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// Many writers, a buffer small enough that they keep running into it: every
// line arrives whole, and each writer's lines arrive in the order it wrote.
func TestAsyncWriterLosesNoLineAndKeepsEachWritersOrder(t *testing.T) {
	out := &sink{}
	w := newAsyncWriter(out, time.Millisecond, 512, 2048)
	const writers, lines = 32, 2000
	var wait sync.WaitGroup
	for id := range writers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for seq := range lines {
				fmt.Fprintf(w, "%d %d\n", id, seq)
			}
		}()
	}
	wait.Wait()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	next := make([]int, writers)
	got := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(got) != writers*lines {
		t.Fatalf("%d lines written, want %d", len(got), writers*lines)
	}
	for _, line := range got {
		id, seq, ok := strings.Cut(line, " ")
		if !ok {
			t.Fatalf("a line was torn: %q", line)
		}
		i, _ := strconv.Atoi(id)
		n, _ := strconv.Atoi(seq)
		if n != next[i] {
			t.Fatalf("writer %d: line %d arrived where %d was due", i, n, next[i])
		}
		next[i]++
	}
}

// Close writes what is still buffered, long before the timer would have.
func TestAsyncWriterFlushesOnClose(t *testing.T) {
	out := &sink{}
	w := newAsyncWriter(out, time.Hour, 64<<10, 1<<20)
	io.WriteString(w, "last words\n")
	if out.String() != "" {
		t.Fatal("a line was written synchronously; the buffer is not in use")
	}
	w.Close()
	if out.String() != "last words\n" {
		t.Fatalf("after Close stdout holds %q", out.String())
	}
	// A line logged after Close (a late deferred step) still goes out.
	io.WriteString(w, "after close\n")
	if !strings.HasSuffix(out.String(), "after close\n") {
		t.Fatalf("a line written after Close was lost: %q", out.String())
	}
}

// Nothing waits for Close or a full buffer to see a quiet line.
func TestAsyncWriterFlushesOnItsInterval(t *testing.T) {
	out := &sink{}
	w := newAsyncWriter(out, 10*time.Millisecond, 64<<10, 1<<20)
	defer w.Close()
	io.WriteString(w, "quiet\n")
	deadline := time.Now().Add(2 * time.Second)
	for out.String() == "" {
		if time.Now().After(deadline) {
			t.Fatal("a buffered line was never flushed by the interval")
		}
		time.Sleep(time.Millisecond)
	}
}

// When stdout stalls, writers block once the buffer is full: memory stays
// bounded and nothing is dropped.
func TestAsyncWriterBlocksRatherThanDrops(t *testing.T) {
	out := &sink{gate: make(chan struct{})}
	w := newAsyncWriter(out, time.Millisecond, 64, 256)
	line := strings.Repeat("x", 63) + "\n"

	wrote := make(chan int, 1)
	go func() {
		n := 0
		for range 64 { // 4 KB through a 256-byte buffer
			io.WriteString(w, line)
			n++
		}
		wrote <- n
	}()
	select {
	case n := <-wrote:
		t.Fatalf("%d lines accepted while stdout was stalled; the buffer is unbounded", n)
	case <-time.After(50 * time.Millisecond):
	}
	close(out.gate)
	if n := <-wrote; n != 64 {
		t.Fatalf("wrote %d", n)
	}
	w.Close()
	if got := strings.Count(out.String(), line); got != 64 {
		t.Fatalf("%d of 64 lines reached stdout", got)
	}
}

// An Error line is written before the call returns: the process exits right
// after several of them (bad allowlist, lost node lease), and a buffered line
// would die with it.
func TestErrorLinesAreWrittenBeforeTheCallReturns(t *testing.T) {
	out := &sink{}
	logger, closeLog := newAsyncLogger(out, "info", time.Hour)
	defer closeLog()
	logger.Info("ordinary")
	logger.Error("about to exit", "token", "tok-ZZZZ")
	got := out.String()
	if !strings.Contains(got, "ordinary") || !strings.Contains(got, "about to exit") {
		t.Fatalf("stdout after an Error line: %q", got)
	}
	if strings.Contains(got, "tok-ZZZZ") {
		t.Fatalf("the async logger lost redaction: %q", got)
	}
	// The flush survives the handler being derived, as the server log does.
	logger.With("a", 1).WithGroup("g").Error("derived")
	if !strings.Contains(out.String(), "derived") {
		t.Fatal("an Error line from a derived logger stayed buffered")
	}
}

// benchmarkParallelLogging logs a request-sized line from every P at once to
// a pipe drained by another goroutine, the shape of docker's stdout.
func benchmarkParallelLogging(b *testing.B, async bool) {
	r, pw, err := os.Pipe()
	if err != nil {
		b.Fatal(err)
	}
	drained := make(chan struct{})
	go func() { io.Copy(io.Discard, r); close(drained) }()

	var logger *slog.Logger
	closeLog := func() {}
	if async {
		logger, closeLog = newAsyncLogger(pw, "info", asyncFlushEvery)
	} else {
		logger = newLogger(pw, "info")
	}
	b.SetParallelism(16) // ~the 64–71 waiters of the profile on 4 Ps
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			logger.Info("request", "method", "POST", "path", "/v1/messages", "status", 202,
				"duration_ms", 12, "request_id", "0b6c1c4e-6c7e-4d1b-9a43-3f1f5d0d9a10",
				"tenant_id", "8f2d0f5e-3e0e-4a7c-9d8b-2c4b8d1c7e55", "bytes", 187)
		}
	})
	b.StopTimer()
	closeLog()
	pw.Close()
	<-drained
}

func BenchmarkParallelLogging(b *testing.B) {
	b.Run("sync-stdout", func(b *testing.B) { benchmarkParallelLogging(b, false) })
	b.Run("async-stdout", func(b *testing.B) { benchmarkParallelLogging(b, true) })
}
