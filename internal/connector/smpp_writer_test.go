package connector

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

// tcpPair is a connected loopback socket pair: the client end the writer wraps
// and the server end a test reads from.
func tcpPair(t testing.TB) (client, server net.Conn) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, _ := listener.Accept()
		accepted <- conn
	}()
	client, err = net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	server = <-accepted
	t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
	return client, server
}

// frame is a PDU-shaped record: a 4-byte length, the writer, its sequence, and
// filler. A reader that sees a bad length or a gap knows bytes were
// interleaved, split or reordered.
func frame(writer, seq uint32, size int) []byte {
	out := make([]byte, size)
	binary.BigEndian.PutUint32(out, uint32(size))
	binary.BigEndian.PutUint32(out[4:], writer)
	binary.BigEndian.PutUint32(out[8:], seq)
	for i := 12; i < size; i++ {
		out[i] = byte(writer)
	}
	return out
}

// The invariant everything else rests on: however many goroutines write at
// once, every PDU arrives whole, never interleaved with another, and each
// writer's PDUs arrive in the order it wrote them.
func TestCoalescedPDUsArriveWholeAndInOrder(t *testing.T) {
	client, server := tcpPair(t)
	conn := newCoalescingConn(client)

	const writers, each = 16, 2_000
	next := make([]uint32, writers)
	readErr := make(chan error, 1)
	go func() {
		for got := 0; got < writers*each; got++ {
			header := make([]byte, 12)
			if _, err := io.ReadFull(server, header); err != nil {
				readErr <- err
				return
			}
			size := binary.BigEndian.Uint32(header)
			writer, seq := binary.BigEndian.Uint32(header[4:]), binary.BigEndian.Uint32(header[8:])
			if size < 12 || size > 400 || writer >= writers {
				readErr <- errors.New("a frame was split or interleaved")
				return
			}
			body := make([]byte, size-12)
			if _, err := io.ReadFull(server, body); err != nil {
				readErr <- err
				return
			}
			for _, b := range body {
				if b != byte(writer) {
					readErr <- errors.New("a frame carries another writer's bytes")
					return
				}
			}
			if seq != next[writer] {
				readErr <- errors.New("a writer's frames arrived out of order")
				return
			}
			next[writer]++
		}
		readErr <- nil
	}()

	var wg sync.WaitGroup
	for w := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for seq := range each {
				if _, err := conn.Write(frame(uint32(w), uint32(seq), 12+(seq*7+w)%300)); err != nil {
					t.Errorf("write: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	select {
	case err := <-readErr:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the reader never saw every frame")
	}
	if calls := conn.writeCalls(); calls >= writers*each {
		t.Errorf("%d PDUs took %d write calls: nothing was coalesced", writers*each, calls)
	}
	_ = conn.Close()
}

// gosmpp writes the unbind and then closes the conn straight away. The unbind
// must still reach the operator.
func TestClosingFlushesWhatWasWritten(t *testing.T) {
	client, server := tcpPair(t)
	conn := newCoalescingConn(client)
	for seq := range 50 {
		_, _ = conn.Write(frame(1, uint32(seq), 64))
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	got, err := io.ReadAll(server)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(got) != 50*64 {
		t.Fatalf("the peer got %d bytes of %d", len(got), 50*64)
	}
	if _, err := conn.Write(frame(1, 50, 64)); err == nil {
		t.Fatal("a write after close succeeded")
	} else if ne, ok := err.(net.Error); !ok || ne.Timeout() {
		t.Fatalf("a write after close returned %T %v, not the closed-conn net error", err, err)
	}
	if err := conn.Close(); err == nil {
		t.Fatal("a second close reported success, unlike net.Conn")
	}
}

// A failed write is reported, not swallowed: the next Write returns it, which
// is what makes gosmpp close and rebind the session.
func TestAFailedFlushFailsTheNextWrite(t *testing.T) {
	client, server := tcpPair(t)
	conn := newCoalescingConn(client)
	_ = server.(*net.TCPConn).SetLinger(0)
	_ = server.Close() // the peer resets the connection
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := conn.Write(frame(1, 0, 64)); err != nil {
			_ = conn.Close()
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("writes to a reset peer kept succeeding")
}

// A write deadline still bounds the write: a peer that stops reading fails the
// flush with a timeout, and the writer blocked behind the full buffer is
// released with that timeout instead of hanging the bind.
func TestAWriteDeadlineReleasesABlockedWriter(t *testing.T) {
	client, _ := tcpPair(t) // the server end never reads
	conn := newCoalescingConn(client)
	_ = conn.SetWriteDeadline(time.Now().Add(200 * time.Millisecond))

	done := make(chan error, 1)
	go func() {
		big := make([]byte, 64<<10)
		for {
			if _, err := conn.Write(big); err != nil {
				done <- err
				return
			}
		}
	}()
	select {
	case err := <-done:
		var ne net.Error
		if !errors.As(err, &ne) || !ne.Timeout() {
			t.Fatalf("the blocked writer got %v, not a timeout", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the writer is still blocked past its deadline")
	}
	closed := make(chan struct{})
	go func() { _ = conn.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("close hung on a peer that does not read")
	}
}

// Close never hangs on a peer that stopped reading: the final flush has its
// own deadline.
func TestCloseDoesNotHangOnAStalledPeer(t *testing.T) {
	client, _ := tcpPair(t)
	conn := newCoalescingConn(client)
	go func() {
		big := make([]byte, 64<<10)
		for {
			if _, err := conn.Write(big); err != nil {
				return
			}
		}
	}()
	time.Sleep(100 * time.Millisecond) // the socket buffers fill
	start := time.Now()
	_ = conn.Close()
	if took := time.Since(start); took > coalesceCloseFlush+time.Second {
		t.Fatalf("close took %s", took)
	}
}

// benchmarkPDUWrites plays gosmpp's writer: producers hand PDUs to one loop
// goroutine through a channel of one (transmittable.input), and that loop
// writes each to the conn. It reports write(2) calls per PDU.
func benchmarkPDUWrites(b *testing.B, coalesce bool) {
	client, server := tcpPair(b)
	go func() { _, _ = io.Copy(io.Discard, server) }()
	var conn net.Conn = client
	var counter *coalescingConn
	if coalesce {
		counter = newCoalescingConn(client)
		conn = counter
	}
	input := make(chan []byte, 1)
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		for p := range input {
			if _, err := conn.Write(p); err != nil {
				b.Error(err)
				return
			}
		}
	}()
	pdu := frame(1, 1, 120) // a single-segment submit_sm with DLT TLVs is ~120 B
	b.SetBytes(int64(len(pdu)))
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			input <- pdu
		}
	})
	close(input)
	<-loopDone
	b.StopTimer()
	if counter != nil {
		b.ReportMetric(float64(counter.writeCalls())/float64(b.N), "writes/PDU")
		_ = counter.Close()
	} else {
		b.ReportMetric(1, "writes/PDU")
	}
}

func BenchmarkPDUWritesDirect(b *testing.B)    { benchmarkPDUWrites(b, false) }
func BenchmarkPDUWritesCoalesced(b *testing.B) { benchmarkPDUWrites(b, true) }

// BenchmarkPDUWritesPaced is the shape a bind sees below saturation: the token
// issuer releases a millisecond's share of the TPS at once (issueTokens), here
// 4 submits a tick from 4 goroutines, i.e. 4,000 TPS on one bind. It reports
// how many write(2) calls each PDU still costs when the CPU is NOT the limit.
func BenchmarkPDUWritesPaced(b *testing.B) {
	for _, coalesce := range []bool{false, true} {
		name := map[bool]string{false: "direct", true: "coalesced"}[coalesce]
		b.Run(name, func(b *testing.B) {
			client, server := tcpPair(b)
			go func() { _, _ = io.Copy(io.Discard, server) }()
			var conn net.Conn = client
			var counter *coalescingConn
			if coalesce {
				counter = newCoalescingConn(client)
				conn = counter
			}
			input := make(chan []byte, 1)
			go func() {
				for p := range input {
					_, _ = conn.Write(p)
				}
			}()
			pdu := frame(1, 1, 120)
			const burst = 4
			tick := time.NewTicker(time.Millisecond)
			defer tick.Stop()
			b.ResetTimer()
			for range b.N {
				<-tick.C
				var wg sync.WaitGroup
				for range burst {
					wg.Add(1)
					go func() { defer wg.Done(); input <- pdu }()
				}
				wg.Wait()
			}
			b.StopTimer()
			close(input)
			if counter != nil {
				time.Sleep(10 * time.Millisecond)
				b.ReportMetric(float64(counter.writeCalls())/float64(b.N*burst), "writes/PDU")
				_ = counter.Close()
			} else {
				b.ReportMetric(1, "writes/PDU")
			}
		})
	}
}
