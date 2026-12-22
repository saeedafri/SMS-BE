package telemetry

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"time"
)

// The stdout log is written behind slog's lock, not under it.
//
// slog's JSON handler formats a line outside its mutex, then holds the mutex
// across Write. Straight to os.Stdout that Write is a write(2) to docker's
// pipe: cheap on its own (~24 µs), but each unlock handed the mutex to a
// waiter that then had to be scheduled, ~1.5 ms on a saturated box. At ~8,300
// lines/s the lock ran near saturation: 98 % of all mutex delay in the
// process, 64–71 goroutines waiting, ~8 ms per request, all of it before the
// response was flushed (runs-profile-2026-12-22/ANALYSIS.md §3).
//
// Sampling the lines would have removed it, and is not allowed: every request
// line is kept for legal retention. So Write only copies the line into a
// buffer and one goroutine writes the buffer out, every asyncFlushEvery or
// once asyncFlushAt bytes are waiting. Nothing is dropped. When stdout cannot
// keep up and asyncBufferLimit bytes are waiting, Write blocks until the
// buffer has been taken — memory stays bounded and the cost of a stalled pipe
// is the same wait as before, never a lost line.
//
// What is still at risk is what was buffered when the process dies without
// running its deferred Close: up to asyncFlushEvery of lines on an
// unrecovered panic or a kill -9. Every os.Exit in this process comes right
// after an Error line, and Error lines are written before the call returns
// (flushOnError), so those are not lost.
const (
	asyncFlushEvery  = 50 * time.Millisecond
	asyncFlushAt     = 64 << 10
	asyncBufferLimit = 1 << 20
)

// asyncWriter is an io.Writer that hands its bytes to one writing goroutine.
// Each Write lands whole and in call order, so lines are never torn or
// reordered. The zero value is not usable; call newAsyncWriter.
type asyncWriter struct {
	out     io.Writer
	every   time.Duration
	flushAt int
	limit   int

	mu sync.Mutex
	// changed is broadcast whenever the flusher takes the pending buffer or
	// finishes writing it: blocked writers and Flush wait on it.
	changed  *sync.Cond
	pending  []byte
	appended int64 // bytes ever accepted
	written  int64 // bytes ever handed to out
	closed   bool

	kick chan struct{} // capacity 1: "there is work, do not wait for the tick"
	stop chan struct{}
	done chan struct{}
	// direct serialises the writes that bypass the buffer after Close.
	direct sync.Mutex
}

func newAsyncWriter(out io.Writer, every time.Duration, flushAt, limit int) *asyncWriter {
	w := &asyncWriter{out: out, every: every, flushAt: flushAt, limit: limit,
		pending: make([]byte, 0, flushAt),
		kick:    make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	w.changed = sync.NewCond(&w.mu)
	go w.run()
	return w
}

// Write accepts p whole. It blocks only while the buffer is full.
func (w *asyncWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	for !w.closed && len(w.pending) > 0 && len(w.pending)+len(p) > w.limit {
		w.wake()
		w.changed.Wait()
	}
	if w.closed {
		w.mu.Unlock()
		return w.writeDirect(p)
	}
	w.pending = append(w.pending, p...)
	w.appended += int64(len(p))
	if len(w.pending) >= w.flushAt {
		w.wake()
	}
	w.mu.Unlock()
	return len(p), nil
}

// writeDirect is a Write after Close: a late deferred step's line still goes
// out, after everything buffered before it.
func (w *asyncWriter) writeDirect(p []byte) (int, error) {
	<-w.done
	w.direct.Lock()
	defer w.direct.Unlock()
	return w.out.Write(p)
}

// wake asks the flusher to run now. Never blocks.
func (w *asyncWriter) wake() {
	select {
	case w.kick <- struct{}{}:
	default:
	}
}

// Flush returns once everything accepted before it has been handed to out.
func (w *asyncWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	target := w.appended
	for w.written < target && !w.closed {
		w.wake()
		w.changed.Wait()
	}
	if w.closed {
		w.mu.Unlock()
		<-w.done // Close writes the rest
		w.mu.Lock()
	}
}

// Close writes everything still buffered and stops the flusher. Writes after
// it go straight to out.
func (w *asyncWriter) Close() error {
	w.mu.Lock()
	already := w.closed
	w.closed = true
	w.changed.Broadcast()
	w.mu.Unlock()
	if !already {
		close(w.stop)
	}
	<-w.done
	return nil
}

func (w *asyncWriter) run() {
	defer close(w.done)
	ticker := time.NewTicker(w.every)
	defer ticker.Stop()
	spare := make([]byte, 0, w.flushAt)
	for {
		stopping := false
		select {
		case <-w.kick:
		case <-ticker.C:
		case <-w.stop:
			stopping = true
		}
		spare = w.flushOnce(spare)
		if stopping {
			// Writers that saw closed=false before Close appended before
			// closed was set, so this pass took the last of them.
			return
		}
	}
}

// flushOnce swaps the pending buffer for spare, writes it outside the lock,
// and returns it emptied as the next spare. Writers fill the other buffer
// meanwhile.
func (w *asyncWriter) flushOnce(spare []byte) []byte {
	w.mu.Lock()
	batch := w.pending
	w.pending = spare[:0]
	w.changed.Broadcast()
	w.mu.Unlock()
	if len(batch) == 0 {
		return batch
	}
	// A failed write to stdout has nowhere better to be reported; the line
	// also went to server_log through the handler above this writer.
	_, _ = w.out.Write(batch)
	w.mu.Lock()
	w.written += int64(len(batch))
	w.changed.Broadcast()
	w.mu.Unlock()
	if cap(batch) > 4*w.limit { // one huge line: do not keep its buffer
		return make([]byte, 0, w.flushAt)
	}
	return batch[:0]
}

// flushOnError writes every Error-or-worse line out before Handle returns.
// The process exits straight after several of them (a malformed allowlist, a
// lost node lease), and a line still in the buffer would die with it.
type flushOnError struct {
	slog.Handler
	w *asyncWriter
}

func (h flushOnError) Handle(ctx context.Context, record slog.Record) error {
	err := h.Handler.Handle(ctx, record)
	if record.Level >= slog.LevelError {
		h.w.Flush()
	}
	return err
}

func (h flushOnError) WithAttrs(attrs []slog.Attr) slog.Handler {
	return flushOnError{Handler: h.Handler.WithAttrs(attrs), w: h.w}
}

func (h flushOnError) WithGroup(name string) slog.Handler {
	return flushOnError{Handler: h.Handler.WithGroup(name), w: h.w}
}
