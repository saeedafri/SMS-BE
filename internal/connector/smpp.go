package connector

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/linxGnu/gosmpp"
	"github.com/linxGnu/gosmpp/data"
	"github.com/linxGnu/gosmpp/pdu"

	"github.com/saeedafri/sms-be/internal/domain/billing"
	"github.com/saeedafri/sms-be/internal/domain/compliance"
)

// The TLVs Indian operators read DLT identity from on every submit_sm, as the
// defaults. Public sources disagree about the order of 0x1400 and 0x1401, and a
// swapped pair is rejected by DLT scrubbing on every single message, so each
// connection can override them (SMPPProtocol) from its operator's interface
// document. 0x1402 (5122) carries the PE-TM chain hash TRAI has enforced since
// 11 December 2024.
const (
	TagDLTEntityID   pdu.Tag = 0x1400
	TagDLTTemplateID pdu.Tag = 0x1401
	TagDLTChainHash  pdu.Tag = 0x1402
)

// SMPPConfig is one operator bind, as the operator console stores it.
// Comparable on purpose: a reload keeps a live bind whose config is unchanged
// and redials only the ones that moved.
type SMPPConfig struct {
	ConnectionID string
	Carrier      string // upper case, the routes table's vocabulary
	Addr         string
	SystemID     string
	Password     string
	SystemType   string
	// BindType is transmitter, receiver or transceiver; empty means
	// transceiver. A receiver only takes delivery receipts and is never handed
	// a message to submit.
	BindType string
	MaxTPS   int
	// WindowSize is how many submit_sm may await their answer at once. It caps
	// the bind at WindowSize ÷ response time (SMPPWindowCeiling): the schema's
	// default of 10 is 100/s at 100 ms. Set it to what the operator allows,
	// at least MaxTPS × response time (SMPPWindowNeeded); nothing here caps
	// it, and the channels below are sized from it.
	WindowSize  int
	EnquireLink time.Duration
	Rebind      time.Duration
	// Protocol is the effective wire values: the connection's overrides over
	// the platform defaults.
	Protocol SMPPProtocol
}

// SMPPProtocol is what an operator's interface document fixes about the wire.
//
// Comparable, like SMPPConfig: the chain is held joined rather than as a slice,
// so a reload's equality test sees a changed chain and redials. Leaving a slice
// out of the comparison instead would keep the old bind, and the old hash, for
// good.
type SMPPProtocol struct {
	SourceTon, SourceNpi, DestTon, DestNpi byte
	RegisteredDelivery                     byte
	EntityTag, TemplateTag, ChainTag       pdu.Tag
	// Chain is the PE-to-telemarketer chain, comma separated, ending with the
	// platform's own telemarketer id.
	Chain string
}

// DefaultSMPPProtocol is what a connection with no overrides sends: the values
// the client sent before they were configurable, byte for byte.
func DefaultSMPPProtocol(chain []string) SMPPProtocol {
	return SMPPProtocol{
		SourceTon: 0x05, SourceNpi: 0x00, // alphanumeric header
		DestTon: 0x01, DestNpi: 0x01, // international, E.164
		RegisteredDelivery: 0x01, // a receipt for every message
		EntityTag:          TagDLTEntityID, TemplateTag: TagDLTTemplateID, ChainTag: TagDLTChainHash,
		Chain: strings.Join(chain, ","),
	}
}

func (p SMPPProtocol) chain() []string {
	if p.Chain == "" {
		return nil
	}
	return strings.Split(p.Chain, ",")
}

// DLTChainHash is the value TLV 5122 carries: SHA-256 over the principal
// entity id followed by every telemarketer id in the delivery chain, joined by
// commas with no spaces, ending with the telemarketer that hands the message to
// the operator — Relay. Empty when there is nothing to hash.
func DLTChainHash(entityID string, telemarketers []string) string {
	if entityID == "" || len(telemarketers) == 0 {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.Join(append([]string{entityID}, telemarketers...), ",")))
	return fmt.Sprintf("%x", sum)
}

// SMPPEvents is what a bind tells the rest of the system after Submit has
// returned: delivery receipts, and the outcome of submits it stopped waiting for.
type SMPPEvents struct {
	Report func(DeliveryReport)
	// ReportAck, when set, takes receipts instead of Report, with the answer
	// the operator is owed: ack sends it. Until then the operator keeps the
	// receipt and sends it again if the bind goes away, so a receipt is
	// answered only once it is safe to forget it.
	ReportAck  func(DeliveryReport, func())
	LateSubmit func(LateSubmit)
	// Inbound receives a handset's reply. It runs on the bind's read loop, so a
	// slow handler delays every receipt behind it.
	Inbound func(InboundSMS)
}

// SMPPBind is one live session to one operator.
type SMPPBind struct {
	config   SMPPConfig
	events   SMPPEvents
	session  *gosmpp.Session
	ticker   *time.Ticker
	stop     chan struct{}
	stopOnce sync.Once
	window   chan struct{}
	// bulkWindow holds one fewer slot than window, so non-priority traffic can
	// never occupy every in-flight slot and an OTP always has one to use.
	//
	// With windowSize 1 it is max(0, 1) = 1 as well, so no slot is reserved and
	// an OTP waits for the one message in flight. The contract allows a window
	// of one, and at that size there is nothing to reserve.
	bulkWindow chan struct{}
	// priorityTokens and bulkTokens split the operator's TPS; see issueTokens.
	priorityTokens chan struct{}
	bulkTokens     chan struct{}

	pending sync.Map // sequence number -> *pendingSubmit
	// live is session, published for the answers sent after handle returns.
	live    atomic.Pointer[gosmpp.Session]
	bound   atomic.Bool
	boundAt atomic.Value // time.Time
	lastErr atomic.Value // string
}

// pendingSubmit is one submit_sm on the wire, waiting for its submit_sm_resp.
type pendingSubmit struct {
	waiter    chan pdu.PDU
	messageID string
	tenantID  string
	createdAt time.Time
	// ref is the operator's id for segment one, when this is a later segment.
	ref string
	// rest is the message's segments after this one, and submission the
	// message, kept so a late acceptance of this segment carries on sending
	// them. Without it a 3-part message whose part 2 timed out was reported
	// accepted on part 2's late OK with part 3 never sent, and charged for
	// three segments (review-sendpath-money.md finding 10).
	rest       []*pdu.SubmitSM
	submission Submission
	// late is set once the send path stopped waiting. The response is then
	// reported through LateSubmit instead of to the waiter.
	late  atomic.Bool
	since time.Time
}

// smppResponseTimeout bounds how long one submit waits for its submit_sm_resp.
// Longer than any healthy operator takes, shorter than a caller's patience. A
// variable so a test can shorten it.
var smppResponseTimeout = 30 * time.Second

const (
	// smppDialTimeout ends a connect to a host that silently drops packets.
	// Without it the operating system decides, which is about two minutes.
	smppDialTimeout = 10 * time.Second

	// lateSubmitWindow is how long a timed-out submit keeps listening for its
	// response, and how long a message that never left the wait keeps trying.
	// The receipt window: past it the reconciler has already expired the
	// message and released its hold.
	lateSubmitWindow = 48 * time.Hour

	// bulkFloor is the share of ticks bulk traffic is guaranteed while priority
	// traffic is also waiting: one in every bulkFloor. At 5 TPS a campaign still
	// moves at 1 TPS during an OTP flood, so OTP pumping cannot silence every
	// campaign on an operator.
	bulkFloor = 5
)

// errNoSubmitResp is a submit_sm that was written and never answered. The
// operator may well have taken it.
var errNoSubmitResp = errors.New("no submit_sm_resp")

// DialSMPP binds to an operator. Receipts carry the operator's message id and
// this bind's carrier; the caller resolves them to a message.
func DialSMPP(config SMPPConfig, events SMPPEvents) (*SMPPBind, error) {
	return dialSMPP(context.Background(), config, events)
}

func dialSMPP(ctx context.Context, config SMPPConfig, events SMPPEvents) (*SMPPBind, error) {
	if config.MaxTPS <= 0 {
		config.MaxTPS = 1
	}
	if config.WindowSize <= 0 {
		config.WindowSize = 1
	}
	if events.Report == nil {
		events.Report = func(DeliveryReport) {}
	}
	if events.LateSubmit == nil {
		events.LateSubmit = func(LateSubmit) {}
	}
	if events.Inbound == nil {
		events.Inbound = func(InboundSMS) {}
	}
	b := &SMPPBind{
		config: config, events: events,
		ticker:         time.NewTicker(tokenInterval(config.MaxTPS)),
		stop:           make(chan struct{}),
		window:         make(chan struct{}, config.WindowSize),
		bulkWindow:     make(chan struct{}, max(config.WindowSize-1, 1)),
		priorityTokens: make(chan struct{}),
		bulkTokens:     make(chan struct{}),
	}
	auth := gosmpp.Auth{SMSC: config.Addr, SystemID: config.SystemID,
		Password: config.Password, SystemType: config.SystemType}
	session, err := gosmpp.NewSession(smppConnector(ctx, config.BindType, auth),
		gosmpp.Settings{
			EnquireLink:      config.EnquireLink,
			ReadTimeout:      3*config.EnquireLink + 10*time.Second,
			OnAllPDU:         b.handle,
			OnReceivingError: func(err error) { b.lastErr.Store(err.Error()) },
			OnRebindingError: func(err error) { b.lastErr.Store(err.Error()) },
			OnClosed: func(gosmpp.State) {
				b.bound.Store(false)
				b.lastErr.Store("the operator closed the session")
			},
			OnRebind: func() {
				b.bound.Store(true)
				b.boundAt.Store(time.Now().UTC())
			},
		}, config.Rebind)
	if err != nil {
		b.ticker.Stop()
		b.stopOnce.Do(func() { close(b.stop) })
		return nil, fmt.Errorf("smpp %s bind %s: %w", config.Carrier, config.Addr, err)
	}
	b.session = session
	b.live.Store(session)
	b.bound.Store(true)
	b.boundAt.Store(time.Now().UTC())
	go b.issueTokens()
	go b.forgetAbandonedSubmits()
	return b, nil
}

// tokenInterval is how often a bind hands out permissions to submit: once
// per message up to a thousand a second, and every millisecond above that.
//
// One tick per message stopped working past a few thousand a second: a
// 10,000 TPS bind needed a tick every 100 µs, the runtime could not keep that
// pace and dropped the ticks it missed, and the bind carried 4,811 a second.
func tokenInterval(maxTPS int) time.Duration {
	return max(time.Millisecond, time.Second/time.Duration(maxTPS))
}

// issueTokens turns each tick into its share of the operator's TPS: one
// permission at up to a thousand a second, MaxTPS/1000 a tick above it, the
// fraction carried to the next tick. A permission nobody is waiting for is
// not saved up, so a quiet bind never bursts past its TPS afterwards.
//
// A waiting priority submit gets each permission first, so a campaign filling
// the bind delays an OTP by at most one tick — except that when bulk traffic
// has gone bulkFloor-1 permissions without one and is waiting, it gets this one.
func (b *SMPPBind) issueTokens() {
	perTick := float64(b.config.MaxTPS) * tokenInterval(b.config.MaxTPS).Seconds()
	owed, sinceBulk := 0.0, 0
	for {
		select {
		case <-b.ticker.C:
		case <-b.stop:
			return
		}
		owed = min(owed+perTick, perTick+1)
		for first := true; owed >= 1; first = false {
			if !b.issueToken(&sinceBulk, first) {
				break
			}
			owed--
		}
		owed = min(owed, 1)
	}
}

// issueToken hands out one permission, priority first. The first of a tick
// waits for a taker, as the one-per-tick issuer always did; the rest are
// offered only to submits already waiting.
func (b *SMPPBind) issueToken(sinceBulk *int, wait bool) bool {
	if *sinceBulk >= bulkFloor-1 {
		select {
		case b.bulkTokens <- struct{}{}:
			*sinceBulk = 0
			return true
		default:
		}
	}
	select {
	case b.priorityTokens <- struct{}{}:
		*sinceBulk++
		return true
	default:
	}
	if !wait {
		select {
		case b.bulkTokens <- struct{}{}:
			*sinceBulk = 0
			return true
		default:
			return false
		}
	}
	select {
	case b.priorityTokens <- struct{}{}:
		*sinceBulk++
	case b.bulkTokens <- struct{}{}:
		*sinceBulk = 0
	case <-b.stop:
		return false
	}
	return true
}

// forgetAbandonedSubmits drops timed-out submits whose response never came
// within the receipt window, so the pending map cannot grow without bound.
func (b *SMPPBind) forgetAbandonedSubmits() {
	sweep := time.NewTicker(time.Hour)
	defer sweep.Stop()
	for {
		select {
		case <-sweep.C:
		case <-b.stop:
			return
		}
		cutoff := time.Now().Add(-lateSubmitWindow)
		b.pending.Range(func(key, value any) bool {
			if entry := value.(*pendingSubmit); entry.late.Load() && entry.since.Before(cutoff) {
				b.pending.Delete(key)
			}
			return true
		})
	}
}

// smppCoalesceWrites batches a bind's PDU writes (coalescingConn). A variable
// so a test or benchmark can compare against one write(2) per PDU.
var smppCoalesceWrites = true

// smppConnector opens the session the connection is configured for. Some
// operators issue a transmitter and a receiver as separate binds rather than
// one transceiver, and a bind of the wrong kind is refused at login.
func smppConnector(ctx context.Context, bindType string, auth gosmpp.Auth) gosmpp.Connector {
	dialer := func(addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{Timeout: smppDialTimeout}).DialContext(ctx, "tcp", addr)
		if err != nil || !smppCoalesceWrites {
			return conn, err
		}
		return newCoalescingConn(conn), nil
	}
	switch bindType {
	case "transmitter":
		return gosmpp.TXConnector(dialer, auth)
	case "receiver":
		return gosmpp.RXConnector(dialer, auth)
	default:
		return gosmpp.TRXConnector(dialer, auth)
	}
}

// ProbeSMPP proves a bind is accepted — credentials included — and unbinds.
// It is what the console's connection test means by "bound". It ends when the
// request does, whatever the operator's host is doing.
func ProbeSMPP(ctx context.Context, config SMPPConfig) error {
	config.Rebind = time.Hour // never rebinds: closed straight away
	if config.EnquireLink <= 0 {
		config.EnquireLink = 30 * time.Second
	}
	done := make(chan error, 1)
	go func() {
		b, err := dialSMPP(ctx, config, SMPPEvents{})
		if err == nil {
			err = b.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return fmt.Errorf("smpp %s bind %s: %w", config.Carrier, config.Addr, ctx.Err())
	}
}

func (b *SMPPBind) Close() error {
	b.ticker.Stop()
	b.stopOnce.Do(func() { close(b.stop) })
	b.bound.Store(false)
	return b.session.Close()
}

// handle answers every PDU the operator sends. Responses are matched to the
// submit waiting for them by sequence number; requests the operator initiates
// are acknowledged here, because an unanswered deliver_sm is resent forever and
// an unanswered enquire_link ends the bind.
func (b *SMPPBind) handle(p pdu.PDU) (pdu.PDU, bool) {
	switch v := p.(type) {
	case *pdu.SubmitSMResp, *pdu.GenericNack:
		value, ok := b.pending.LoadAndDelete(v.GetSequenceNumber())
		if !ok {
			return nil, false
		}
		entry := value.(*pendingSubmit)
		if !entry.late.Load() {
			entry.waiter <- v
			return nil, false
		}
		outcome := b.lateOutcome(entry, v)
		if outcome.Accepted && len(entry.rest) > 0 {
			// Accepted only once EVERY segment is: send the rest, and let
			// sendLater report the whole message. Off the read loop, which
			// must keep reading the responses those segments wait for.
			go b.sendLater(entry.submission, entry.rest, outcome.CarrierRef)
			return nil, false
		}
		b.events.LateSubmit(outcome)
		return nil, false
	case *pdu.DeliverSM:
		if intermediateNotification(v) {
			// Where the message is, not how it ended: answered at once (an
			// unanswered deliver_sm is resent forever) and settled never. It
			// carries no receipt bit, so it used to reach the inbox below as a
			// person's reply.
			return v.GetResponse(), false
		}
		if report, ok := parseDeliveryReceipt(v); ok {
			if !report.Final() {
				// ACCEPTD, ENROUTE: answered, not logged or settled. The
				// final receipt follows and settles the message.
				return v.GetResponse(), false
			}
			report.Carrier = b.config.Carrier
			if b.events.ReportAck != nil {
				answer := v.GetResponse()
				b.events.ReportAck(report, func() {
					if session := b.live.Load(); session != nil {
						_ = session.Transceiver().Submit(answer)
					}
				})
				return nil, false
			}
			b.events.Report(report)
		} else if v.EsmClass&0x04 == 0 {
			// Not a receipt: a person replying. Acknowledged either way, because
			// an unanswered deliver_sm is resent forever.
			if text, err := v.Message.GetMessage(); err == nil {
				b.events.Inbound(InboundSMS{Carrier: b.config.Carrier,
					From: v.SourceAddr.Address(), To: v.DestAddr.Address(), Text: text})
			}
		}
		return v.GetResponse(), false
	case *pdu.EnquireLink:
		return v.GetResponse(), false
	case *pdu.Unbind:
		b.bound.Store(false)
		return v.GetResponse(), true
	}
	return nil, false
}

// lateOutcome turns a response nobody was waiting for into the message's outcome.
func (b *SMPPBind) lateOutcome(entry *pendingSubmit, resp pdu.PDU) LateSubmit {
	outcome := LateSubmit{MessageID: entry.messageID, TenantID: entry.tenantID,
		CreatedAt: entry.createdAt, Carrier: b.config.Carrier}
	ok, isResp := resp.(*pdu.SubmitSMResp)
	if !isResp || ok.CommandStatus != data.ESME_ROK {
		outcome.ErrorCode = fmt.Sprintf("0x%08X", uint32(resp.GetHeader().CommandStatus))
		return outcome
	}
	outcome.Accepted, outcome.CarrierRef = true, entry.ref
	if outcome.CarrierRef == "" {
		outcome.CarrierRef = ok.MessageID
	}
	return outcome
}

func (b *SMPPBind) Name() string { return strings.ToLower(b.config.Carrier) }

func (b *SMPPBind) Health(context.Context) Health {
	if b.bound.Load() {
		return Health{Healthy: true, Detail: b.config.Carrier + " bound"}
	}
	detail := b.config.Carrier + " not bound"
	if last, ok := b.lastErr.Load().(string); ok && last != "" {
		detail += ": " + last
	}
	return Health{Healthy: false, Detail: detail}
}

// Submit sends each message as one submit_sm per segment, in parallel up to the
// operator's window and never faster than its TPS.
//
// A message counts as accepted only if EVERY segment was: a handset that gets
// half a message has not been sent the message. The first segment's id is the
// carrier reference, because it is the one a delivery receipt names first.
//
// A message that never left the wait for a window slot or a token gets no
// receipt at all: nothing reached the operator, so there is nothing to say yet.
// It is sent when the bind has room, and its outcome arrives through LateSubmit.
//
// The PDUs are built here, before the fan-out, and the fan-out is a pool of
// window-size workers rather than a goroutine per message. In the 21k msg/s
// profile (code-fixes.md #4) building inside a fresh goroutine per message cost
// 4.2% of API CPU, almost all of it runtime.newstack/copystack: gosmpp's GSM
// encoder grew every new 8 KB stack. No more than WindowSize submits can be on
// the wire at once anyway, so WindowSize workers keep the window as full as a
// goroutine per message did; window, bulk reservation and TPS are still taken
// per segment in exchange, unchanged.
func (b *SMPPBind) Submit(ctx context.Context, submissions []Submission) ([]Receipt, error) {
	receipts := make([]*Receipt, len(submissions))
	parts := make([][]*pdu.SubmitSM, len(submissions))
	encoder := newSMPPEncoder(b.config.Protocol)
	for i := range submissions {
		var err error
		if parts[i], err = encoder.parts(submissions[i]); err != nil {
			parts[i] = nil
		}
	}

	jobs := make(chan int, len(submissions))
	for i := range submissions {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	for range min(len(submissions), max(b.config.WindowSize, 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Every job is taken even after ctx ends: a message still queued
			// here must reach sendLater exactly as a waiting one does.
			for i := range jobs {
				receipts[i] = b.submitOne(ctx, submissions[i], parts[i])
			}
		}()
	}
	wg.Wait()
	out := make([]Receipt, 0, len(submissions))
	for _, receipt := range receipts {
		if receipt != nil {
			out = append(out, *receipt)
		}
	}
	return out, nil
}

// smppClock is the time the promotional window is judged at submit. A variable
// so a test can fix it.
var smppClock = time.Now

// submitOne returns nil when the message never reached the operator and has
// been handed to sendLater. parts is nil when the body could not be encoded.
func (b *SMPPBind) submitOne(ctx context.Context, s Submission, parts []*pdu.SubmitSM) *Receipt {
	receipt := &Receipt{MessageID: s.MessageID}
	// The gate ran at fan-out, while the window was open. A message reaching
	// the operator after it closed is dropped by DLT scrubbing after we charged
	// for it, so the window is checked again where the message leaves.
	if s.Promotional && !compliance.PromotionalAllowedAt(s.Country, smppClock()) {
		receipt.ErrorCode = "OUTSIDE_PROMOTIONAL_WINDOW"
		return receipt
	}
	if parts == nil {
		receipt.ErrorCode = "ENCODING"
		return receipt
	}
	ref := ""
	for i, part := range parts {
		resp, sent, err := b.exchangeThrottled(ctx, part, s, ref, parts[i+1:])
		switch {
		case err != nil && !sent:
			go b.sendLater(s, parts[i:], ref)
			return nil
		case err != nil:
			// Written and unanswered: unknown, not refused. The response is
			// still listened for and reported through LateSubmit.
			receipt.ErrorCode = "SUBMIT_TIMEOUT"
			return receipt
		}
		ok, isResp := resp.(*pdu.SubmitSMResp)
		if !isResp || ok.CommandStatus != data.ESME_ROK {
			receipt.ErrorCode = fmt.Sprintf("0x%08X", uint32(resp.GetHeader().CommandStatus))
			return receipt
		}
		if i == 0 {
			ref = ok.MessageID
		}
	}
	receipt.Accepted, receipt.CarrierRef = true, ref
	return receipt
}

// sendLater finishes a message whose caller stopped waiting before it could be
// sent, and reports what the operator said.
func (b *SMPPBind) sendLater(s Submission, parts []*pdu.SubmitSM, ref string) {
	ctx, cancel := context.WithTimeout(context.Background(), lateSubmitWindow)
	defer cancel()
	go func() {
		select {
		case <-b.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	for i, part := range parts {
		resp, sent, err := b.exchangeThrottled(ctx, part, s, ref, parts[i+1:])
		if err != nil && sent {
			// Sent and unanswered: handle reports the late response, and on
			// an acceptance sends the segments after this one.
			return
		}
		if err != nil {
			// Never sent, and now never will be on this bind: it closed, or the
			// window passed. Refused at cost 0, so the hold does not wait forever
			// for a receipt that cannot come.
			b.events.LateSubmit(LateSubmit{MessageID: s.MessageID, TenantID: s.TenantID, CreatedAt: s.CreatedAt, Carrier: b.config.Carrier,
				ErrorCode: "NO_OPERATOR_BIND"})
			return
		}
		ok, isResp := resp.(*pdu.SubmitSMResp)
		if !isResp || ok.CommandStatus != data.ESME_ROK {
			b.events.LateSubmit(LateSubmit{MessageID: s.MessageID, TenantID: s.TenantID, CreatedAt: s.CreatedAt, Carrier: b.config.Carrier,
				ErrorCode: fmt.Sprintf("0x%08X", uint32(resp.GetHeader().CommandStatus))})
			return
		}
		if ref == "" {
			ref = ok.MessageID
		}
	}
	b.events.LateSubmit(LateSubmit{MessageID: s.MessageID, TenantID: s.TenantID, CreatedAt: s.CreatedAt, Carrier: b.config.Carrier,
		Accepted: true, CarrierRef: ref})
}

// exchange waits for room, writes one submit_sm and waits for its response.
// sent reports whether the submit reached the socket: a wait that ends first is
// not a submit, and a timeout after writing is not a refusal.
//
// rest is the message's segments after part, which a late acceptance of part
// still has to send.
func (b *SMPPBind) exchange(ctx context.Context, part *pdu.SubmitSM, s Submission,
	ref string, rest []*pdu.SubmitSM) (resp pdu.PDU, sent bool, err error) {

	tokens := b.priorityTokens
	if !s.Priority {
		tokens = b.bulkTokens
		select {
		case b.bulkWindow <- struct{}{}:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
		defer func() { <-b.bulkWindow }()
	}
	select {
	case b.window <- struct{}{}:
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}
	defer func() { <-b.window }()
	select {
	case <-tokens:
	case <-ctx.Done():
		return nil, false, ctx.Err()
	}

	entry := &pendingSubmit{waiter: make(chan pdu.PDU, 1), messageID: s.MessageID,
		tenantID: s.TenantID, createdAt: s.CreatedAt, ref: ref, since: time.Now()}
	if len(rest) > 0 {
		entry.rest, entry.submission = rest, s
	}
	part.AssignSequenceNumber()
	seq := part.GetSequenceNumber()
	b.pending.Store(seq, entry)
	if err := b.session.Transceiver().Submit(part); err != nil {
		b.pending.Delete(seq)
		return nil, false, err
	}
	timer := time.NewTimer(smppResponseTimeout)
	defer timer.Stop()
	select {
	case resp := <-entry.waiter:
		return resp, true, nil
	case <-timer.C:
	case <-ctx.Done():
	}
	entry.late.Store(true)
	// A response that raced the timer is already in the waiter; take it now
	// rather than lose it.
	select {
	case resp := <-entry.waiter:
		return resp, true, nil
	default:
	}
	return nil, true, errNoSubmitResp
}

// throttleBackoff is the first wait after an operator says it is throttled or
// its queue is full; it doubles per attempt up to throttleBackoffMax, and the
// message is refused after throttleRetries. Variables so a test can shorten them.
var (
	throttleBackoff    = 250 * time.Millisecond
	throttleBackoffMax = 4 * time.Second
	throttleRetries    = 6
)

// exchangeThrottled is exchange, retried while the operator answers
// ESME_RTHROTTLED or ESME_RMSGQFUL.
//
// Both mean "not now", not "no": the operator took nothing, so sending again is
// not a duplicate. They used to be recorded as a carrier refusal — the message
// failed and its hold was released — which turned every burst over an
// operator's rate into failures the customer saw.
func (b *SMPPBind) exchangeThrottled(ctx context.Context, part *pdu.SubmitSM, s Submission,
	ref string, rest []*pdu.SubmitSM) (pdu.PDU, bool, error) {

	wait := throttleBackoff
	for attempt := 0; ; attempt++ {
		resp, sent, err := b.exchange(ctx, part, s, ref, rest)
		if err != nil || attempt == throttleRetries {
			return resp, sent, err
		}
		status := resp.GetHeader().CommandStatus
		if status != data.ESME_RTHROTTLED && status != data.ESME_RMSGQFUL {
			return resp, sent, err
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return resp, sent, err
		}
		wait = min(2*wait, throttleBackoffMax)
	}
}

// smppParts builds the submit_sm PDUs for one message: GSM 03.38 when every
// character has a GSM encoding, UCS-2 otherwise (Hindi, most emoji), split into
// concatenated segments with a UDH when it does not fit in one.
//
// The split is billing's, not the library's: what an operator receives must be
// what the customer was charged for.
func smppParts(s Submission, protocol SMPPProtocol) ([]*pdu.SubmitSM, error) {
	return newSMPPEncoder(protocol).parts(s)
}

// smppEncoder builds the PDUs of one Submit call and remembers, per distinct
// body, billing's split and the encoded bytes of each segment.
//
// A campaign page sends one body to up to 500 numbers. Splitting and encoding
// it again for each was 7.3% of API CPU in the 21k msg/s profile
// (rea-findings.md: smppParts, almost all in x/text transform). A personalised
// body is simply a different key, so it is encoded on its own and can never
// borrow another recipient's text. The memo lives for one call only: no
// cross-tenant state, nothing to evict, bounded by the batch.
type smppEncoder struct {
	protocol SMPPProtocol
	chain    []string
	bodies   map[string]*encodedBody
	hashes   map[string]string // DLT chain hash by entity id
}

// encodedBody is one body's segments as they go on the wire. The byte slices
// are shared by every PDU of that body: gosmpp only reads messageData when it
// marshals (ShortMessage.Marshal), and only GSM7BITPACKED, which Relay never
// uses, ever writes to it.
type encodedBody struct {
	segments [][]byte
	encoding data.Encoding
	err      error
}

// smppEncoderMaxBodies caps the memo, so a batch of distinct bodies costs a
// bounded map. Above it a body is encoded without being remembered.
const smppEncoderMaxBodies = 1024

func newSMPPEncoder(protocol SMPPProtocol) *smppEncoder {
	return &smppEncoder{protocol: protocol, chain: protocol.chain(),
		bodies: map[string]*encodedBody{}, hashes: map[string]string{}}
}

func (e *smppEncoder) body(text string) *encodedBody {
	if got, ok := e.bodies[text]; ok {
		return got
	}
	texts, gsm7 := billing.Segments(text)
	body := &encodedBody{encoding: data.Encoding(data.UCS2), segments: make([][]byte, 0, len(texts))}
	if gsm7 {
		body.encoding = data.GSM7BIT
	}
	for _, segment := range texts {
		encoded, err := encodeSegment(body.encoding, segment)
		if err == nil && len(encoded) > data.SM_MSG_LEN {
			// What pdu.ShortMessage refuses; checked here because the
			// message is now set from bytes.
			err = errShortMessageTooLong
		}
		if err != nil {
			body.err = err
			break
		}
		body.segments = append(body.segments, encoded)
	}
	if len(e.bodies) < smppEncoderMaxBodies {
		e.bodies[text] = body
	}
	return body
}

var errShortMessageTooLong = errors.New("smpp: segment longer than short_message allows")

// gsm7ASCII is gosmpp's own GSM7BIT encoding of each ASCII character, taken
// from the library once at start, so the fast path below cannot disagree with
// it; nil where the library has none.
var gsm7ASCII = func() (table [128][]byte) {
	for c := range 128 {
		if encoded, err := data.GSM7BIT.Encode(string(rune(c))); err == nil && len(encoded) > 0 {
			table[c] = encoded
		}
	}
	return table
}()

// encodeSegment is encoding.Encode with a table lookup for plain-ASCII GSM-7
// text, the usual Indian transactional SMS.
//
// gosmpp encodes through x/text's transform, which costs about a microsecond
// and several allocations per message. A memo cannot help a personalised body
// ({{name}}, {{amount}}), which is new for every recipient. Unpacked GSM-7 maps
// each character on its own, so per-character lookups give the same bytes;
// TestTheGSM7FastPathMatchesTheLibrary holds that for every ASCII character
// and random strings. Anything else goes to the library.
func encodeSegment(encoding data.Encoding, text string) ([]byte, error) {
	if encoding != data.GSM7BIT {
		return encoding.Encode(text)
	}
	out := make([]byte, 0, len(text)+8)
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= 0x80 || gsm7ASCII[c] == nil {
			return encoding.Encode(text)
		}
		out = append(out, gsm7ASCII[c]...)
	}
	return out, nil
}

// chainHash is DLTChainHash, once per entity per call rather than once per
// segment (a SHA-256 and a hex format each).
func (e *smppEncoder) chainHash(entityID string) string {
	hash, ok := e.hashes[entityID]
	if !ok {
		hash = DLTChainHash(entityID, e.chain)
		e.hashes[entityID] = hash
	}
	return hash
}

// blankSubmitSM is pdu.NewSubmitSM's defaults, built once. NewSubmitSM
// GSM-encodes an empty message through x/text on every call, only for us to
// replace it (4.2% of API CPU with the stack growth it caused).
var blankSubmitSM = *pdu.NewSubmitSM().(*pdu.SubmitSM)

// newSubmitSM is a copy of blankSubmitSM with its own TLV map: the copy would
// otherwise share the blank's, and every message would write into it.
func newSubmitSM() *pdu.SubmitSM {
	part := blankSubmitSM
	part.OptionalParameters = make(map[pdu.Tag]pdu.Field, 3)
	part.Message = pdu.ShortMessage{}
	return &part
}

func (e *smppEncoder) parts(s Submission) ([]*pdu.SubmitSM, error) {
	body := e.body(s.Body)
	if body.err != nil {
		return nil, body.err
	}
	protocol := e.protocol
	source, err := pdu.NewAddressWithTonNpiAddr(protocol.SourceTon, protocol.SourceNpi, s.Sender)
	if err != nil {
		return nil, err
	}
	dest, err := pdu.NewAddressWithTonNpiAddr(protocol.DestTon, protocol.DestNpi,
		strings.TrimPrefix(s.Msisdn, "+"))
	if err != nil {
		return nil, err
	}
	hash := e.chainHash(s.DLTEntityID)

	count := len(body.segments)
	reference := byte(time.Now().UnixNano())
	parts := make([]*pdu.SubmitSM, 0, count)
	for i, encoded := range body.segments {
		part := newSubmitSM()
		part.SourceAddr = source
		part.DestAddr = dest
		if err := part.Message.SetMessageDataWithEncoding(encoded, body.encoding); err != nil {
			return nil, err
		}
		if count > 1 {
			part.Message.SetUDH(pdu.UDH{pdu.NewIEConcatMessage(byte(count), byte(i+1), reference)})
			part.EsmClass = 0x40 // UDH present
		}
		part.RegisteredDelivery = protocol.RegisteredDelivery
		if s.DLTEntityID != "" {
			part.RegisterOptionalParam(pdu.Field{Tag: protocol.EntityTag, Data: []byte(s.DLTEntityID)})
		}
		if s.DLTTemplateID != "" {
			part.RegisterOptionalParam(pdu.Field{Tag: protocol.TemplateTag, Data: []byte(s.DLTTemplateID)})
		}
		if hash != "" {
			part.RegisterOptionalParam(pdu.Field{Tag: protocol.ChainTag, Data: []byte(hash)})
		}
		parts = append(parts, part)
	}
	return parts, nil
}

// receiptFields reads the receipt's named fields, case-insensitively, from
// before its text: field.
//
// The text field echoes the start of the message, which can say anything —
// "Your order id:4471902 has shipped" — and a pattern matched across the whole
// line took the LAST id it found, settling some other message. It was also a
// case-insensitive regular expression run on every receipt, the largest single
// cost in the process at thousands a second.
func receiptFields(text string) map[string]string {
	lower := strings.ToLower(text)
	if cut := strings.Index(lower, "text:"); cut >= 0 {
		text, lower = text[:cut], lower[:cut]
	}
	fields := map[string]string{}
	for _, key := range []string{"id", "stat", "err", "submit date", "done date"} {
		at := fieldStart(lower, key+":")
		if at < 0 {
			continue
		}
		value := text[at+len(key)+1:]
		if end := strings.IndexByte(value, ' '); end >= 0 {
			value = value[:end]
		}
		fields[key] = value
	}
	return fields
}

// fieldStart is where label begins as a field of its own: at the start or
// after a space, so "id:" is never found inside "submit id:" or "sid:".
func fieldStart(line, label string) int {
	for from := 0; ; {
		at := strings.Index(line[from:], label)
		if at < 0 {
			return -1
		}
		at += from
		if at == 0 || line[at-1] == ' ' {
			return at
		}
		from = at + 1
	}
}

// receiptText is the receipt's trailing `text:` field: the first characters of
// the message itself, which for a one-time code is the code.
var receiptText = regexp.MustCompile(`(?i)(text:).*$`)

// BlankReceiptText empties a receipt's text field and leaves the rest of the
// line as it was.
func BlankReceiptText(raw string) string {
	return receiptText.ReplaceAllString(raw, "${1}")
}

// ReceiptLine is the SMPP 3.4 Appendix B receipt that a message's own row can
// rebuild: "id:<ref> sub:001 dlvrd:<001|000> submit date:<d> done date:<d>
// stat:<STAT> err:<err> text:<first 20 characters>". Dates are written in IST,
// as receipts are, to the minute, or to the second when either date has
// seconds (an operator that writes 12-digit dates).
func ReceiptLine(ref, stat, receiptErr string, submitted, done time.Time, text string) string {
	layout := "0601021504"
	if submitted.Second() != 0 || done.Second() != 0 {
		layout = "060102150405"
	}
	delivered := "000"
	if stat == "DELIVRD" {
		delivered = "001"
	}
	if runes := []rune(text); len(runes) > 20 {
		text = string(runes[:20])
	}
	return "id:" + ref + " sub:001 dlvrd:" + delivered +
		" submit date:" + submitted.In(receiptTime).Format(layout) +
		" done date:" + done.In(receiptTime).Format(layout) +
		" stat:" + stat + " err:" + receiptErr + " text:" + text
}

// CompactReceipt is what to store for a receipt: "" when ReceiptLine rebuilds
// it byte for byte from the fields the row already keeps (carrier ref, stat,
// err, both dates and the message text), and the receipt verbatim otherwise.
//
// The raw receipt was stored whole on every settled SMS, and every field in a
// standard one is a copy of another column: 34.1 B/msg with LZ4 and 19.9 B with
// ZSTD, the largest column of messages (storage-lab.md §2, §3.4). Nothing is
// lost either way: a receipt in any other shape (another date layout, a
// lower-case stat, an extra field, a text the carrier re-encoded) does not
// match and is kept exactly as it came. ExpandReceipt is the inverse.
func CompactReceipt(raw, ref, stat, receiptErr string, submitted, done time.Time, text string) string {
	if raw == "" || ref == "" || submitted.IsZero() || done.IsZero() {
		return raw
	}
	if raw == ReceiptLine(ref, stat, receiptErr, submitted, done, text) {
		return ""
	}
	return raw
}

// ExpandReceipt returns the receipt as the carrier sent it from what
// CompactReceipt stored.
func ExpandReceipt(stored, ref, stat, receiptErr string, submitted, done time.Time, text string) string {
	if stored != "" {
		return stored
	}
	return ReceiptLine(ref, stat, receiptErr, submitted, done, text)
}

// parseReceiptTime reads a receipt date, which carries no zone.
func parseReceiptTime(text string) (time.Time, bool) {
	for _, layout := range []string{"0601021504", "060102150405"} {
		if at, err := time.ParseInLocation(layout, text, receiptTime); err == nil {
			return at.UTC(), true
		}
	}
	return time.Time{}, false
}

// receiptTime is the zone an operator's receipt dates are written in. SMPP 3.4
// receipt dates carry no zone; every operator this client binds to is Indian
// and writes IST.
var receiptTime = time.FixedZone("IST", 5*3600+1800)

// intermediateStats are the receipt states that say where a message is, not
// how it ended (SMPP 3.4 Table 5-6): ENROUTE, on its way; ACCEPTD, which
// Indian operators send when their SMSC has taken the message, before the
// handset has. The final states are DELIVRD, EXPIRED, DELETED, UNDELIV,
// REJECTD and UNKNOWN. Settled as failures, these two refunded a message whose
// DELIVRD was still to come, and the DELIVRD could not move it back (audit of
// 21 Dec 2026, bug 3). An operator that ever sent ACCEPTD as its last word
// would leave the message to the reconciler, which refunds it: the money an
// undelivered receipt gave, a validity window later.
var intermediateStats = map[string]bool{"ENROUTE": true, "ACCEPTD": true}

// Final reports whether a report ends its message's life. Every webhook
// report is final; an SMPP receipt is unless its stat is intermediate.
func (r DeliveryReport) Final() bool {
	return !intermediateStats[strings.ToUpper(r.Stat)]
}

// intermediateNotification reports a deliver_sm whose esm_class message type
// (bits 5-2) is 1000, an intermediate delivery notification (SMPP 3.4
// §5.2.12). Unlike a delivery receipt (0001) it has no bit 2.
func intermediateNotification(d *pdu.DeliverSM) bool {
	return d.EsmClass&0x3C == 0x20
}

// parseDeliveryReceipt reads the SMPP 3.4 Appendix B receipt text,
// "id:… sub:… dlvrd:… submit date:… done date:… stat:DELIVRD err:000", which
// every Indian operator sends in short_message. Not every deliver_sm is a
// receipt: esm_class bit 2 set is what makes it one, and anything else is a
// handset replying.
func parseDeliveryReceipt(d *pdu.DeliverSM) (DeliveryReport, bool) {
	if d.EsmClass&0x04 == 0 {
		return DeliveryReport{}, false
	}
	text, err := d.Message.GetMessage()
	if err != nil {
		return DeliveryReport{}, false
	}
	fields := receiptFields(text)
	if fields["id"] == "" {
		return DeliveryReport{}, false
	}
	stat := strings.ToUpper(fields["stat"])
	// The done date is when the handset got it, which can be hours before the
	// receipt reaches us. Receipt time is only the fallback.
	occurred := time.Now().UTC()
	done, hasDone := parseReceiptTime(fields["done date"])
	if hasDone {
		occurred = done
	}
	report := DeliveryReport{CarrierRef: fields["id"], Delivered: stat == "DELIVRD",
		OccurredAt: occurred, Stat: stat, ReceiptErr: fields["err"], Raw: text}
	if hasDone {
		report.DoneAt = done
	}
	if submitted, ok := parseReceiptTime(fields["submit date"]); ok {
		report.SubmittedAt = submitted
	}
	if !report.Delivered {
		report.ErrorCode = stat + ":" + fields["err"]
	}
	return report, true
}

// SMPPRouter sends each SMS over a bind for the operator its route chose, and
// passes everything else to Fallback — the sandbox, on this codebase.
//
// The sandbox serves SMS only while this deployment's environment has no
// connection rows at all. Once one exists, in any status, an SMS with no bind
// that can submit it is refused NO_OPERATOR_BIND: whether the connection is
// disabled, failed to dial, or has not been dialled yet. On a deployment with
// real operators a sandbox "delivered" is a lie a customer pays for.
type SMPPRouter struct {
	Fallback Connector

	mu         sync.RWMutex
	binds      map[string][]*SMPPBind // submitting binds, by carrier
	byID       map[string]*SMPPBind   // every bind, by connection id
	configured bool
	turn       atomic.Uint64
}

func (r *SMPPRouter) Name() string { return r.Fallback.Name() }

func (r *SMPPRouter) Health(ctx context.Context) Health {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.byID) == 0 {
		return r.Fallback.Health(ctx)
	}
	health := Health{Healthy: true}
	details := make([]string, 0, len(r.byID))
	for _, b := range r.byID {
		h := b.Health(ctx)
		health.Healthy = health.Healthy && h.Healthy
		details = append(details, h.Detail)
	}
	health.Detail = strings.Join(details, "; ")
	return health
}

// BindHealth is the live state of one connection's bind, and when it last
// bound. ok is false when the router holds no bind for it.
func (r *SMPPRouter) BindHealth(connectionID string) (health Health, boundAt time.Time, ok bool) {
	r.mu.RLock()
	bind, ok := r.byID[connectionID]
	r.mu.RUnlock()
	if !ok {
		return Health{}, time.Time{}, false
	}
	boundAt, _ = bind.boundAt.Load().(time.Time)
	return bind.Health(context.Background()), boundAt, true
}

// BoundIDs lists the connections the router currently holds a bind for.
func (r *SMPPRouter) BoundIDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ids := make([]string, 0, len(r.byID))
	for id := range r.byID {
		ids = append(ids, id)
	}
	return ids
}

// Configured reports whether the last reload found any connection rows.
func (r *SMPPRouter) Configured() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.configured
}

// FailClosed marks the deployment configured without knowing its binds: SMS is
// refused until a reload says otherwise. For a boot that could not read its own
// configuration, which must never conclude that it has none.
func (r *SMPPRouter) FailClosed() {
	r.mu.Lock()
	r.configured = true
	r.mu.Unlock()
}

func (r *SMPPRouter) Submit(ctx context.Context, submissions []Submission) ([]Receipt, error) {
	r.mu.RLock()
	binds, configured := r.binds, r.configured
	r.mu.RUnlock()

	grouped := map[Connector][]Submission{}
	var refused []Receipt
	for _, s := range submissions {
		if s.Channel != "SMS" || !configured {
			grouped[r.Fallback] = append(grouped[r.Fallback], s)
			continue
		}
		carrierBinds := binds[strings.ToUpper(s.Carrier)]
		switch {
		case len(carrierBinds) == 0:
			refused = append(refused, Receipt{MessageID: s.MessageID, ErrorCode: "NO_OPERATOR_BIND"})
		case s.Country == "IN" && (s.DLTEntityID == "" || s.DLTTemplateID == ""):
			// Operators reject these at DLT scrubbing anyway; refusing here
			// names the cause instead of an operator error code.
			refused = append(refused, Receipt{MessageID: s.MessageID, ErrorCode: "DLT_IDS_MISSING"})
		default:
			// Round robin across the operator's sessions: operators contract
			// parallel binds, and each honours its own TPS and window.
			bind := carrierBinds[int(r.turn.Add(1)%uint64(len(carrierBinds)))]
			grouped[bind] = append(grouped[bind], s)
		}
	}

	// Every bind at once. One after another, a campaign page paid one operator
	// round trip per bind: 8 binds x 30 ms = 240 ms a page, which held a single
	// campaign to ~3,400 msg/s whatever the binds or window (throughput study,
	// 20 Dec 2026). Each bind already honours its own TPS and window.
	type outcome struct {
		got []Receipt
		err error
	}
	outcomes := make(chan outcome, len(grouped))
	for carrier, batch := range grouped {
		go func() {
			got, err := carrier.Submit(ctx, batch)
			outcomes <- outcome{got, err}
		}()
	}
	receipts := refused
	var firstErr error
	for range grouped {
		o := <-outcomes
		if o.err != nil && firstErr == nil {
			firstErr = o.err
		}
		receipts = append(receipts, o.got...)
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return receipts, nil
}

// Sync makes the live binds match wanted, keyed by connection id: unchanged
// binds stay up, removed or changed ones are closed, new ones are dialled — all
// at once, so one dead host does not delay every other connection. configured
// says whether the environment has any connection rows at all.
//
// The returned map holds the dial outcome of every connection it tried to bind,
// nil for success.
func (r *SMPPRouter) Sync(wanted map[string]SMPPConfig,
	events SMPPEvents, configured bool) map[string]error {

	r.mu.RLock()
	current := r.byID
	r.mu.RUnlock()

	next := map[string]*SMPPBind{}
	outcomes := map[string]error{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for id, config := range wanted {
		// config is comparable, protocol and chain included, so any changed
		// value redials.
		if live, ok := current[id]; ok && live.config == config {
			mu.Lock()
			next[id] = live
			mu.Unlock()
			continue
		}
		wg.Add(1)
		go func(id string, config SMPPConfig) {
			defer wg.Done()
			bind, err := DialSMPP(config, events)
			mu.Lock()
			defer mu.Unlock()
			outcomes[id] = err
			if err == nil {
				next[id] = bind
			}
		}(id, config)
	}
	wg.Wait()
	for id, live := range current {
		if next[id] != live {
			_ = live.Close()
		}
	}

	byCarrier := map[string][]*SMPPBind{}
	for _, bind := range next {
		// A receiver delivers receipts through its session and cannot submit.
		if bind.config.BindType == "receiver" {
			continue
		}
		byCarrier[bind.config.Carrier] = append(byCarrier[bind.config.Carrier], bind)
	}
	r.mu.Lock()
	r.byID, r.binds, r.configured = next, byCarrier, configured
	r.mu.Unlock()
	return outcomes
}

// SMPPAddr is the address a bind dials.
func SMPPAddr(host string, port int) string { return net.JoinHostPort(host, fmt.Sprint(port)) }
