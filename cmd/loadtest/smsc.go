package main

import (
	"bufio"
	"fmt"
	"log"
	"math/rand/v2"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/linxGnu/gosmpp/pdu"
)

// operator is the fake SMSC: it binds anyone, accepts submit_sm up to tps a
// second across every bind and answers ESME_RTHROTTLED above it, and sends a
// delivery receipt for each accepted message after dlrDelay — on the bind that
// submitted it while that bind lives, else on any live bind, else once one
// binds again, as an operator queues receipts for a system id.
type operator struct {
	tps       int
	dlrDelay  time.Duration
	respDelay time.Duration
	failPct   float64

	binds       atomic.Int64
	submits     atomic.Int64
	throttles   atomic.Int64
	dlrs        atomic.Int64
	dlrAcks     atomic.Int64
	resent      atomic.Int64 // receipts sent again after their bind closed unanswered
	undelivered atomic.Int64
	nextID      atomic.Uint64
	first       atomic.Int64 // unix nanos of the first accepted submit
	last        atomic.Int64

	// arrivals is when each destination's submit_sm arrived, for -api-sends.
	arrivals sync.Map

	mu       sync.Mutex
	second   int64
	used     int
	sessions map[*session]string // live binds, by system id
}

// session is one bind. Its writer drains a queue so reading never waits on
// writing: a burst of receipts must not stop this side reading the client's
// responses while the client waits for us to read before it reads again.
type session struct {
	queue  chan pdu.PDU
	mu     sync.Mutex
	closed bool
	// unacked are the receipts sent on this bind and not yet answered. A real
	// operator sends them again on another bind when this one goes away.
	unacked map[int32]pdu.PDU
}

func (s *session) send(p pdu.PDU) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.queue <- p
	return true
}

const throttled = 0x58 // ESME_RTHROTTLED

func startOperator(addr string, tps int, dlrDelay, respDelay time.Duration, failPct float64) (*operator, net.Listener, error) {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	o := &operator{tps: tps, dlrDelay: dlrDelay, respDelay: respDelay, failPct: failPct,
		sessions: map[*session]string{}}
	// Ids unique across runs, as an operator's are: a receipt must never match
	// a reference an earlier run left behind.
	o.nextID.Store(uint64(time.Now().UnixMicro()))
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go o.serve(conn)
		}
	}()
	return o, listener, nil
}

// admit is a fixed one-second window, which is how operators count TPS.
func (o *operator) admit() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now().Unix()
	if now != o.second {
		o.second, o.used = now, 0
	}
	if o.used >= o.tps {
		return false
	}
	o.used++
	return true
}

func (o *operator) serve(conn net.Conn) {
	s := &session{queue: make(chan pdu.PDU, 1<<18), unacked: map[int32]pdu.PDU{}}
	defer func() {
		o.mu.Lock()
		delete(o.sessions, s)
		o.mu.Unlock()
		s.mu.Lock()
		s.closed = true
		close(s.queue)
		orphaned := s.unacked
		s.unacked = nil
		s.mu.Unlock()
		conn.Close()
		for _, receipt := range orphaned {
			o.resent.Add(1)
			time.AfterFunc(time.Second, func() { o.redeliver(receipt) })
		}
	}()
	go func() {
		writer := bufio.NewWriterSize(conn, 64<<10)
		for p := range s.queue {
			buf := pdu.NewBuffer(make([]byte, 0, 256))
			p.Marshal(buf)
			_, _ = writer.Write(buf.Bytes())
			if len(s.queue) == 0 {
				_ = writer.Flush()
			}
		}
	}()
	reader := bufio.NewReaderSize(conn, 64<<10)
	for {
		p, err := pdu.Parse(reader)
		if err != nil {
			log.Printf("fake SMSC: bind from %s closed: %v", conn.RemoteAddr(), err)
			return
		}
		switch v := p.(type) {
		case *pdu.BindRequest:
			o.binds.Add(1)
			// The bind is answered before it can be handed a receipt: a client
			// discards anything that arrives before its bind_resp.
			s.send(v.GetResponse())
			o.mu.Lock()
			o.sessions[s] = v.SystemID
			o.mu.Unlock()
			log.Printf("fake SMSC: bound %s as %s", conn.RemoteAddr(), v.SystemID)
		case *pdu.EnquireLink:
			s.send(v.GetResponse())
		case *pdu.Unbind:
			s.send(v.GetResponse())
			o.binds.Add(-1)
			log.Printf("fake SMSC: %s unbound", conn.RemoteAddr())
			return
		case *pdu.DeliverSMResp:
			s.mu.Lock()
			_, owed := s.unacked[v.GetSequenceNumber()]
			delete(s.unacked, v.GetSequenceNumber())
			s.mu.Unlock()
			if owed {
				o.dlrAcks.Add(1)
			}
		case *pdu.SubmitSM:
			resp := v.GetResponse().(*pdu.SubmitSMResp)
			if !o.admit() {
				o.throttles.Add(1)
				resp.CommandStatus = throttled
				s.send(resp)
				continue
			}
			arrived := time.Now()
			o.arrivals.LoadOrStore(strings.TrimPrefix(v.DestAddr.Address(), "+"), arrived)
			now := arrived.UnixNano()
			o.first.CompareAndSwap(0, now)
			o.last.Store(now)
			o.submits.Add(1)
			id := o.nextID.Add(1)
			resp.MessageID = fmt.Sprint(id)
			if o.respDelay > 0 {
				time.AfterFunc(o.respDelay, func() { s.send(resp) })
			} else {
				s.send(resp)
			}
			receipt, delivered := o.receipt(id, v.DestAddr, v.SourceAddr)
			if !delivered {
				o.undelivered.Add(1)
			}
			time.AfterFunc(o.dlrDelay, func() { o.deliver(receipt, s) })
		}
	}
}

// boundAs counts the live binds whose system id starts with prefix.
func (o *operator) boundAs(prefix string) int {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := 0
	for _, id := range o.sessions {
		if strings.HasPrefix(id, prefix) {
			n++
		}
	}
	return n
}

func (o *operator) deliver(receipt pdu.PDU, preferred *session) {
	if preferred.sendReceipt(receipt) {
		o.dlrs.Add(1)
		return
	}
	o.redeliver(receipt)
	o.dlrs.Add(1)
}

// redeliver sends a receipt over any live bind, waiting for one if need be.
func (o *operator) redeliver(receipt pdu.PDU) {
	o.mu.Lock()
	var live *session
	for s := range o.sessions {
		live = s
		break
	}
	o.mu.Unlock()
	if live != nil && live.sendReceipt(receipt) {
		return
	}
	time.AfterFunc(time.Second, func() { o.redeliver(receipt) })
}

// sendReceipt sends a receipt and keeps it until it is answered.
func (s *session) sendReceipt(receipt pdu.PDU) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.unacked[receipt.GetSequenceNumber()] = receipt
	s.queue <- receipt
	return true
}

func (o *operator) receipt(id uint64, source, dest pdu.Address) (pdu.PDU, bool) {
	stat, err, delivered := "DELIVRD", "000", "001"
	if rand.Float64()*100 < o.failPct {
		stat, err, delivered = "UNDELIV", "001", "000"
	}
	stamp := time.Now().In(ist).Format("0601021504")
	receipt := pdu.NewDeliverSM().(*pdu.DeliverSM)
	receipt.AssignSequenceNumber() // the client's answer names it; unanswered ones are sent again
	receipt.EsmClass = 0x04
	receipt.SourceAddr, receipt.DestAddr = source, dest
	receipt.Message, _ = pdu.NewShortMessage(fmt.Sprintf(
		"id:%d sub:001 dlvrd:%s submit date:%s done date:%s stat:%s err:%s text:x",
		id, delivered, stamp, stamp, stat, err))
	return receipt, stat == "DELIVRD"
}

var ist = time.FixedZone("IST", 5*3600+1800)

func (o *operator) arrival(destination string) (time.Time, bool) {
	at, ok := o.arrivals.Load(destination)
	if !ok {
		return time.Time{}, false
	}
	return at.(time.Time), true
}

func (o *operator) arrivalCount() int {
	n := 0
	o.arrivals.Range(func(any, any) bool { n++; return true })
	return n
}
