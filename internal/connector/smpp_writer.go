package connector

import (
	"net"
	"runtime"
	"sync"
	"time"
)

// coalescingConn gathers the PDUs gosmpp writes to one bind and hands them to
// the socket in as few write(2) calls as the traffic allows.
//
// Why: gosmpp writes every PDU with its own conn.Write (gosmpp v0.3.1
// connection.go:44, WritePDU). In the CPU profile of a 21k msg/s campaign run on
// 2 vCPU (documentation/architecture-study/rea-findings.md) that one syscall per
// submit_sm and per deliver_sm_resp was 16.6% of the API's CPU, the largest
// single cost in the process. Wrapping the conn our own dialer returns fixes it
// without forking the library.
//
// How: Write copies the PDU into a pending buffer and returns; one flusher
// goroutine per conn swaps the buffer out and writes all of it at once. It runs
// as soon as it is woken (after one scheduler yield), so an idle bind adds no
// timer latency: the first PDU after a quiet spell goes out alone. Under load the flusher is still busy with the last
// write (or waiting for a CPU) while the next PDUs arrive, so they leave
// together. Batching grows exactly when CPU is scarce, which is when the
// syscalls cost the most.
//
// Invariants:
//   - A PDU is never split or interleaved: gosmpp hands Write a whole PDU per
//     call, and Write appends it under the lock in one piece. Bytes leave in
//     the order the Writes returned.
//   - A write error is sticky. The stream is corrupt after a partial write, so
//     every later Write returns the error and gosmpp closes the session (its
//     check() closes on any error), as it did when the write failed in place.
//   - Write returning nil means "handed to the transport", as it already did:
//     a successful write(2) only reached the kernel's buffer, and a PDU lost
//     with the connection was already answered by the submit_sm_resp timeout.
//   - Memory is bounded: Write blocks while coalesceMaxPending bytes wait,
//     which is the back-pressure the blocking write(2) used to give.
type coalescingConn struct {
	net.Conn

	mu   sync.Mutex
	cond sync.Cond // signalled whenever the pending buffer drains or the conn fails
	// pending is what Write has accepted and the flusher has not taken yet.
	pending []byte
	// spare is the buffer the flusher last wrote from, reused so steady traffic
	// allocates nothing.
	spare  []byte
	err    error // sticky: the first failed write
	closed bool
	// deadline is the write deadline last asked for; applied is the one on the
	// socket. Applied once per flush that needs it, never once per PDU.
	deadline, applied time.Time

	wake chan struct{} // cap 1: there is something to flush
	quit chan struct{} // closed by Close: flush what is left, then stop
	done chan struct{} // closed when the flusher has stopped
	// flushes counts write(2) calls, for tests and the benchmark.
	flushes int64
}

const (
	// coalesceMaxPending bounds the bytes waiting for the flusher. 256 KiB is
	// about 2,000 submit_sm of a typical single-segment Indian SMS: far more
	// than any operator window, so it bounds memory without ever being the
	// limit in practice.
	coalesceMaxPending = 256 << 10
	// coalesceKeepBuffer is the largest buffer kept for reuse. A burst that
	// grew one past this gives it back to the GC instead of pinning it.
	coalesceKeepBuffer = 1 << 20
	// coalesceCloseFlush bounds the final flush on Close (the unbind gosmpp
	// writes on the way out), so a peer that stopped reading cannot hold a
	// rebind or a shutdown.
	coalesceCloseFlush = 2 * time.Second
)

func newCoalescingConn(conn net.Conn) *coalescingConn {
	c := &coalescingConn{Conn: conn, wake: make(chan struct{}, 1),
		quit: make(chan struct{}), done: make(chan struct{})}
	c.cond.L = &c.mu
	go c.flushLoop()
	return c
}

// Write queues one PDU. It blocks only while the pending buffer is full.
func (c *coalescingConn) Write(b []byte) (int, error) {
	c.mu.Lock()
	for c.err == nil && !c.closed && len(c.pending) >= coalesceMaxPending {
		c.cond.Wait()
	}
	if c.err != nil {
		err := c.err
		c.mu.Unlock()
		return 0, err
	}
	if c.closed {
		c.mu.Unlock()
		// The error a closed *net.TCPConn gives, so gosmpp's check() treats it
		// the same way (a non-timeout net.Error with nothing written).
		return 0, &net.OpError{Op: "write", Net: "tcp", Source: c.LocalAddr(),
			Addr: c.RemoteAddr(), Err: net.ErrClosed}
	}
	first := len(c.pending) == 0
	c.pending = append(c.pending, b...)
	c.mu.Unlock()
	if first {
		select {
		case c.wake <- struct{}{}:
		default: // already woken; the flusher takes this with the rest
		}
	}
	return len(b), nil
}

// SetWriteDeadline takes effect on the flusher's next write. A Write never
// blocks on the socket itself, so the deadline bounds the flush, and a flush
// that misses it fails every later Write with the timeout.
func (c *coalescingConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	c.deadline = t
	c.mu.Unlock()
	return nil
}

func (c *coalescingConn) SetDeadline(t time.Time) error {
	_ = c.SetWriteDeadline(t)
	return c.Conn.SetReadDeadline(t)
}

// Close writes what is pending (gosmpp's unbind is written just before it
// closes), waits up to coalesceCloseFlush for it, then closes the socket. Safe
// to call more than once, as gosmpp does from both its halves.
func (c *coalescingConn) Close() error {
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		c.deadline = time.Now().Add(coalesceCloseFlush)
		// Directly as well: a flush already blocked in write(2) must give up too.
		_ = c.Conn.SetWriteDeadline(c.deadline)
		c.applied = c.deadline
		close(c.quit)
	}
	c.cond.Broadcast()
	c.mu.Unlock()
	<-c.done
	return c.Conn.Close()
}

func (c *coalescingConn) flushLoop() {
	defer close(c.done)
	for {
		select {
		case <-c.wake:
			// One yield before taking the buffer lets the PDUs released by
			// the same token tick (issueTokens hands out a millisecond's
			// share at once) reach it first. Measured with 4 submits a tick
			// on 2 CPUs (BenchmarkPDUWritesPaced): 0.95 write(2) per PDU
			// without the yield, 0.31 with it. No timer, so an idle bind
			// still writes at once.
			runtime.Gosched()
		case <-c.quit:
			c.flush() // the last PDUs, the unbind among them
			return
		}
		for c.flush() {
		}
	}
}

// flush writes everything pending in one write(2). It reports whether more
// arrived meanwhile and the conn is still healthy.
func (c *coalescingConn) flush() bool {
	c.mu.Lock()
	out := c.pending
	if len(out) == 0 || c.err != nil {
		c.mu.Unlock()
		return false
	}
	c.pending = c.spare[:0]
	if !c.deadline.Equal(c.applied) {
		// Under the lock so Close's shorter deadline can never be overwritten
		// by an older one read here.
		_ = c.Conn.SetWriteDeadline(c.deadline)
		c.applied = c.deadline
	}
	c.flushes++
	c.mu.Unlock()

	// net.Conn.Write writes everything or returns an error.
	_, err := c.Conn.Write(out)

	c.mu.Lock()
	defer c.mu.Unlock()
	if cap(out) <= coalesceKeepBuffer {
		c.spare = out[:0]
	} else {
		c.spare = nil
	}
	if err != nil {
		c.err = err
		c.pending = nil
	}
	c.cond.Broadcast()
	return err == nil && len(c.pending) > 0
}

// writeCalls is how many write(2) calls the conn has made.
func (c *coalescingConn) writeCalls() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.flushes
}
