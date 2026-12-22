package sending

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/audience"
	"github.com/saeedafri/sms-be/internal/domain/billing"
	"github.com/saeedafri/sms-be/internal/domain/compliance"
	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/store"
)

// The transactional send API pays per message what a campaign pays per five
// hundred.
//
// SendBatch already proved where the throughput is: one suppression query, one
// wallet movement, one carrier call and three ClickHouse writes for a whole
// page, instead of that many round trips for every recipient. It could only do
// that for campaigns, because a campaign is one sender and one body repeated —
// so everything expensive resolves once.
//
// API sends are not that. Every caller brings its own sender, body and
// recipient, so there is no shared context to resolve. What they do share is a
// moment in time: under load there are always dozens of them in flight at once,
// and the expensive work is per ROUND TRIP, not per message. Two hundred
// messages from two hundred different callers still need only one suppression
// query, one wallet movement per tenant and one ClickHouse insert between them.
//
// So this collects the sends that are already in flight and runs them through
// the pipeline together. Nothing is deferred and nothing is acknowledged early:
// a caller still waits for its own real outcome — the message id, the cost, the
// carrier's verdict — and still gets it before the 202. The batch is an
// implementation of the same send, not a promise to do it later.
//
// WHAT THIS DELIBERATELY IS NOT: an accept-and-enqueue queue. That design
// returns 202 the moment a message is validated and settles the money later,
// which is faster still and introduces a state this product does not have — a
// message that is accepted but not yet charged. Getting that wrong means
// double-charging or sending for free, and it cannot be added behind a flag.
// Batching buys most of the throughput with none of that risk, because every
// safety property is unchanged: same gate, same order, money before carrier.
const (
	// coalesceWorkers is how many batches run at once. Each one holds a wallet
	// row lock for its tenants while it charges. A tenant's sends go to one
	// worker at a time (see Coalescer.bound), so its charges never contend
	// with each other.
	coalesceWorkers = 8

	// coalesceMaxBatch bounds how much money one wallet hold covers. With the
	// send journal a crash strands nothing; the bound keeps one batch's work
	// to a few milliseconds.
	coalesceMaxBatch = 1000

	// coalesceQueueDepth is the backlog before callers start waiting to be
	// admitted. Past this, blocking the caller IS the answer: it is the
	// backpressure that keeps a burst from becoming unbounded memory.
	coalesceQueueDepth = 4096

	// coalesceTimeout caps one batch. It is generous because the batch serves
	// many callers and abandoning it halfway would leave holds taken against
	// messages nobody was told about.
	coalesceTimeout = 30 * time.Second
)

// CoalesceTimeout is coalesceTimeout for a caller that has to outlast a batch:
// the send API, which stores a batch's outcome on an idempotency key.
const CoalesceTimeout = coalesceTimeout

// Coalescer runs the send pipeline in batches assembled from whatever is in
// flight. The zero value is not usable; call NewCoalescer and Start.
type Coalescer struct {
	// resolve builds the Service for one batch. It is a function rather than a
	// value because the ClickHouse handle behind it is a pool that drops and
	// reopens: a Service captured once would keep using a connection that had
	// already been abandoned.
	resolve func(context.Context) *Service
	// runBatch processes one assembled batch: c.process, except in tests.
	runBatch func(batch []*pendingSend)
	// place, when set, picks the worker for a tenant with nothing in flight
	// instead of the least-loaded one. Tests only: the benchmark reproduces
	// the old hash placement with it.
	place func(tenant uuid.UUID) int

	// queues holds one queue per worker, and while a tenant has sends in
	// flight they all go to the same one. Spread over every worker, one
	// tenant's sends became eight small batches at once, each charging the
	// same wallet row: they queued on its lock one commit at a time, and a
	// hundred callers waited 650 ms together. On one worker they form one
	// batch and one charge, and the next batch of theirs cannot start until
	// this one has answered — which is what keeps their order and their
	// idempotency claims straight.
	queues []chan *pendingSend

	// bound is which worker each tenant with sends in flight is on, and how
	// many it has there (queued, in a batch, or waiting to be admitted). It
	// used to be a hash of the tenant id, fixed for life, and with few
	// tenants the hash collided: the 22 Dec 2026 run put 4 of 8 tenants on
	// one worker and none on three others, so half of all sends queued
	// behind one serial chain of Postgres round trips (~192 ms of ~280 ms
	// latency, runs-profile-2026-12-22/ANALYSIS.md §4). Now a tenant with
	// nothing in flight takes the least-loaded worker, and keeps it until its
	// count falls back to zero. Only tenants with work in flight have an
	// entry, so it is bounded by the sends in flight.
	mu       sync.Mutex
	bound    map[uuid.UUID]*binding
	load     []workerLoad
	stop     chan struct{}
	stopOnce sync.Once
	workers  sync.WaitGroup
}

// binding is one tenant's place while it has sends in flight.
type binding struct {
	worker int
	sends  int
}

// workerLoad is what the least-loaded choice compares: tenants bound to the
// worker first, since each one costs the batch its own round trips, then
// sends.
type workerLoad struct {
	tenants int
	sends   int
}

// pendingSend is one caller waiting for its own message's outcome.
type pendingSend struct {
	ctx      context.Context
	identity store.Identity
	request  SendRequest
	outcome  chan sendOutcome
	// state is who owns the send: the queue, a batch that took it, or a
	// caller that gave up on it first. Exactly one of take and abandon wins.
	state atomic.Int32
}

const (
	pendingQueued int32 = iota
	pendingTaken
	pendingAbandoned
)

// take claims a queued send for a batch. False means its caller abandoned it
// first, and it must not be held, journaled or sent.
func (p *pendingSend) take() bool {
	return p.state.CompareAndSwap(pendingQueued, pendingTaken)
}

// abandon withdraws a send its caller stopped waiting for. False means a batch
// has already taken it: it may go out, and the caller must wait for its
// outcome rather than report a failure that did not happen.
func (p *pendingSend) abandon() bool {
	return p.state.CompareAndSwap(pendingQueued, pendingAbandoned)
}

// ErrSendAbandoned is a send whose caller gave up while it was still queued.
// Nothing was held, journaled or sent, so it is safe to try again.
var ErrSendAbandoned = errors.New("sending: send abandoned while queued; nothing was sent")

// ErrOutcomeUnknown is a send a batch took whose outcome never came back
// within takenSendWait. It may have gone out: an idempotency key over it must
// stay claimed rather than be released for a retry to send again.
var ErrOutcomeUnknown = errors.New("sending: send taken by a batch; outcome unknown")

// takenSendWait is how long a caller whose own deadline has passed still waits
// for a send a batch has taken. A batch runs inside coalesceTimeout, so its
// answer arrives well within this; the margin covers resolving its service.
const takenSendWait = coalesceTimeout + 15*time.Second

type sendOutcome struct {
	result SendResult
	err    error
}

// answer hands one caller its result. The channel is buffered, so a caller that
// has already given up never blocks the batch that is serving everyone else.
func (p *pendingSend) answer(result SendResult, err error) {
	p.outcome <- sendOutcome{result: result, err: err}
}

func NewCoalescer(resolve func(context.Context) *Service) *Coalescer {
	c := &Coalescer{resolve: resolve, stop: make(chan struct{}),
		bound: map[uuid.UUID]*binding{}, load: make([]workerLoad, coalesceWorkers)}
	c.runBatch = c.process
	for range coalesceWorkers {
		c.queues = append(c.queues, make(chan *pendingSend, coalesceQueueDepth))
	}
	return c
}

func (c *Coalescer) Start() {
	for _, queue := range c.queues {
		c.workers.Add(1)
		go c.work(queue)
	}
}

// bind counts one more send in flight for tenant and returns its worker. A
// tenant already in flight stays where it is, so its sends are never in two
// batches at once; one with nothing in flight takes the least-loaded worker.
func (c *Coalescer) bind(tenant uuid.UUID) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.bound[tenant]
	if !ok {
		b = &binding{worker: c.leastLoaded()}
		if c.place != nil {
			b.worker = c.place(tenant)
		}
		c.bound[tenant] = b
		c.load[b.worker].tenants++
	}
	b.sends++
	c.load[b.worker].sends++
	return b.worker
}

// leastLoaded is the worker with the fewest tenants bound, then the fewest
// sends, then the lowest index. Called with c.mu held.
func (c *Coalescer) leastLoaded() int {
	best := 0
	for i, load := range c.load[1:] {
		if load.tenants < c.load[best].tenants ||
			load.tenants == c.load[best].tenants && load.sends < c.load[best].sends {
			best = i + 1
		}
	}
	return best
}

// release counts n of tenant's sends as finished: answered by their batch,
// abandoned before one took them, or never admitted. At zero the tenant has
// nothing queued or running anywhere, so it is free to move.
func (c *Coalescer) release(tenant uuid.UUID, n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.releaseLocked(tenant, n)
}

func (c *Coalescer) releaseLocked(tenant uuid.UUID, n int) {
	b, ok := c.bound[tenant]
	if !ok {
		return
	}
	b.sends -= n
	c.load[b.worker].sends -= n
	if b.sends <= 0 {
		c.load[b.worker].sends -= b.sends // never below what was counted
		c.load[b.worker].tenants--
		delete(c.bound, tenant)
	}
}

// releaseAll releases every send in batch under one lock.
func (c *Coalescer) releaseAll(batch []*pendingSend) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, pending := range batch {
		c.releaseLocked(pending.identity.TenantID, 1)
	}
}

// Stop ends the workers and waits for the batches already in flight. Sends
// still queued when this is called are answered with an error rather than
// dropped silently — a caller that never hears back is worse than one that
// hears no.
func (c *Coalescer) Stop() {
	c.stopOnce.Do(func() { close(c.stop) })
	c.workers.Wait()
	for _, queue := range c.queues {
	drain:
		for {
			select {
			case pending := <-queue:
				// Taken first, so a caller that abandoned it is not answered
				// twice and one still waiting hears that nothing was sent.
				if pending.take() {
					pending.answer(SendResult{}, errors.New("sending: shutting down"))
				}
				c.release(pending.identity.TenantID, 1)
			default:
				break drain
			}
		}
	}
}

// work takes one send, then takes every other send already waiting, and runs
// them together.
//
// There is no timer and no batch window. Under load the batch fills on its own,
// because assembling the next one takes as long as processing the last one and
// arrivals pile up meanwhile. With one caller and nothing else in flight the
// drain finds nothing and the batch is one message with no added latency —
// which is the failure mode a fixed window has and this does not.
func (c *Coalescer) work(incoming chan *pendingSend) {
	defer c.workers.Done()
	for {
		var batch []*pendingSend
		select {
		case <-c.stop:
			return
		case first := <-incoming:
			batch = append(batch, first)
		}

	drain:
		for len(batch) < coalesceMaxBatch {
			select {
			case next := <-incoming:
				batch = append(batch, next)
			default:
				break drain
			}
		}

		// A caller that gave up while its send was queued has already been
		// told it failed. Sending it anyway was a duplicate send and a second
		// charge: the API kept the send's idempotency key with no outcome, and
		// the client's retry took the stale key over and sent again (review
		// 2026-12-20, finding 1). Whatever is taken here is owed an answer.
		//
		// An abandoned send is finished here, so it stops holding its tenant
		// on this worker. The taken ones hold it until their batch has
		// answered: released earlier, the tenant's next send could start a
		// second batch on another worker beside this one.
		taken := batch[:0]
		var abandoned []*pendingSend
		for _, pending := range batch {
			if pending.take() {
				taken = append(taken, pending)
			} else {
				abandoned = append(abandoned, pending)
			}
		}
		if len(abandoned) > 0 {
			c.releaseAll(abandoned)
		}
		if len(taken) == 0 {
			continue
		}
		c.runBatch(taken)
		c.releaseAll(taken)
	}
}

// process runs one assembled batch.
func (c *Coalescer) process(batch []*pendingSend) {
	// One context for the batch. A caller that hangs up must not cancel the
	// work being done for everyone else — and must not cancel it halfway
	// between the wallet hold and the carrier submission in particular.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(batch[0].ctx), coalesceTimeout)
	defer cancel()

	service := c.resolve(ctx)
	if service == nil {
		failPending(batch, errors.New("sending: not available on this deployment"))
		return
	}
	service.sendMixedBatch(ctx, batch)
}

// failPending answers callers whose batch could not be started at all.
func failPending(batch []*pendingSend, err error) {
	for _, pending := range batch {
		pending.answer(SendResult{}, err)
	}
}

// admit puts one send on its tenant's worker queue. A full queue blocks the
// caller — the backpressure coalesceQueueDepth is for — until its deadline,
// and a send that never got in is not counted against its tenant.
func (c *Coalescer) admit(ctx context.Context, pending *pendingSend) error {
	tenant := pending.identity.TenantID
	select {
	case c.queues[c.bind(tenant)] <- pending:
		return nil
	case <-ctx.Done():
		c.release(tenant, 1)
		return fmt.Errorf("%w: %w", ErrSendAbandoned, ctx.Err())
	}
}

// submit queues one send and waits for its outcome.
func (c *Coalescer) submit(ctx context.Context, identity store.Identity,
	request SendRequest) (SendResult, error) {

	pending := &pendingSend{
		ctx: ctx, identity: identity, request: request,
		outcome: make(chan sendOutcome, 1),
	}
	if err := c.admit(ctx, pending); err != nil {
		return SendResult{}, err
	}
	select {
	case outcome := <-pending.outcome:
		return outcome.result, outcome.err
	case <-ctx.Done():
	}
	// Out of time. Still queued, the send is withdrawn and never goes out.
	if pending.abandon() {
		return SendResult{}, fmt.Errorf("%w: %w", ErrSendAbandoned, ctx.Err())
	}
	// A batch has it: it may already be held, journaled or on the wire. The
	// caller is owed its real outcome, not a timeout for a message that was
	// sent — reported as a failure, its retry sent and charged it again.
	timer := time.NewTimer(takenSendWait)
	defer timer.Stop()
	select {
	case outcome := <-pending.outcome:
		return outcome.result, outcome.err
	case <-timer.C:
		return SendResult{}, fmt.Errorf("%w: %w", ErrOutcomeUnknown, ctx.Err())
	}
}

// mixedPlan is one message's resolved state inside a batch of unrelated sends.
// The campaign equivalent is sendPlan; this one carries the per-message sender,
// template and rate that a campaign resolves once for the whole page.
type mixedPlan struct {
	pending   *pendingSend
	messageID uuid.UUID
	sender    store.SenderID
	template  store.Template
	rate      store.PricingRate
	msisdn    string
	// dndBlocked and dndUnavailable are the register's answer for this message,
	// asked once here rather than inside the gate, which does no I/O.
	dndBlocked     bool
	dndUnavailable bool
	valid          bool
	segments       int
	cost           int64
	carrier        string
	routeID        *string

	// message is this send's whole message, filled from the variables it named.
	// Rendered once with the plan for the same reason the brand is: the gate
	// and the submission must not disagree about what was actually sent.
	message renderedMessage

	// rcsCarrier is the gateway RCS has to itself, empty when there is none,
	// and agentID the brand this message's sender goes out under on it.
	// Resolved with the plan so the gate and the submission cannot disagree
	// about which brand this message was allowed to use.
	rcsCarrier string
	agentID    string

	// queued is the row this message was recorded with, the base its settled
	// row is built from — on the live path and when a journal is replayed.
	queued store.MessageRecord

	// createdAt is when the message was recorded as queued. The settled row
	// carries it forward: messages is a ReplacingMergeTree collapsing on
	// version, so a version-2 row with a fresh created_at does not add a
	// timestamp — it REPLACES the real one, and every message would then look
	// like it was created at the instant its carrier answered.
	createdAt time.Time

	// unapprovedLink is why a link in the message is not approved, or "".
	unapprovedLink string
	// emailPaused says the tenant's email sending is stopped.
	emailPaused bool

	// refusal is the gate's verdict. Set means recorded as rejected, no money
	// held, and the caller gets the reason.
	refusal    string
	refusalErr error

	// disposition is what this message's channel does for its tenant. A
	// simulated message costs 0 and goes to the sandbox, never a carrier.
	disposition Disposition
}

// walletKey groups the messages whose holds can move as one ledger entry.
type walletKey struct {
	tenantID uuid.UUID
	currency string
}

// sendMixedBatch runs a batch of unrelated sends through the same pipeline
// Send runs one through, with the per-round-trip work done once for all of
// them.
//
// The order is the order of Send and of SendBatch, and it is the safety
// property: everything that can refuse happens before money moves, and money
// moves before anything reaches a carrier.
func (s *Service) sendMixedBatch(ctx context.Context, batch []*pendingSend) {
	if len(batch) == 0 {
		return
	}

	plans, recipients := s.planMixedBatch(ctx, batch)
	if len(plans) == 0 {
		return
	}

	// Everything the gate needs that is per tenant rather than per message:
	// one suppression query, one balance read and one status read each, however
	// many messages that tenant has in this batch.
	tenants, err := s.loadTenantStates(ctx, plans, recipients)
	if err != nil {
		failAll(plans, err)
		return
	}

	holds := map[walletKey]int64{}
	for _, plan := range plans {
		state := tenants[plan.pending.identity.TenantID]
		gateErr := messaging.Check(messaging.GateInput{
			TenantStatus: state.status, ChannelUnavailable: plan.disposition == SendRefused,
			SenderStatus: emailSenderStatus(plan.sender), SendingPaused: plan.emailPaused,
			OnboardingIncomplete: whatsAppIncomplete(plan.sender, plan.disposition),
			EntityNotRegistered: !store.CachedEntityRegistered(ctx, s.DB, s.Hot,
				plan.pending.identity, plan.sender.Country),
			SenderID:       plan.sender.ID.String(),
			TemplateStatus: plan.templateStatus(), TemplateSender: plan.templateSender(),
			Suppressed:            state.suppressed[plan.msisdn],
			CarrierTemplateStatus: s.carrierTemplateStatusFor(plan.sender.Channel, plan.rcsCarrier, plan.template),
			// The destination regime's template binding, applied identically to
			// the batched path. A gate that is weaker when messages arrive in
			// company is not a gate.
			RegisteredTemplateRequired: RegisteredTemplateRequired(plan.sender.Country),
			OutsidePromotionalWindow:   s.outsidePromotionalWindow(plan.sender.Country, plan.template),
			DNDBlocked:                 plan.dndBlocked,
			DNDCheckUnavailable:        plan.dndUnavailable,
			UnapprovedLink:             plan.unapprovedLink,
			TemplateBody:               templateBody(plan.template),
			Body:                       plan.message.body,
			// The dispatch invariant, applied identically to the batched path
			// for the same reason the template binding is: a gate that is
			// weaker when messages arrive in company is not a gate.
			UnresolvedVariables: plan.message.unresolved(),
			// The carrier's own variable limit, applied identically to the
			// batched path (carrierVariableTooLong).
			CarrierVariableTooLong: carrierVariableTooLong(plan.sender.Channel,
				plan.rcsCarrier, plan.template, plan.message.variables),
			// The balance already committed to earlier messages in this batch is
			// subtracted, so a wallet that runs dry mid-batch refuses the rest
			// instead of going negative — the same running total SendBatch keeps.
			BalanceMinor: state.balance(plan.rate.Currency) - holds[plan.walletKey()],
			CostMinor:    plan.cost, RecipientValid: plan.valid,
			// The brand the handset draws, applied identically to the batched
			// path for the same reason the template binding is.
			RCSAgentRequired: plan.sender.Channel == "RCS" && plan.rcsCarrier != "",
			RCSAgentResolved: plan.agentID != "",
		})
		if gateErr == nil {
			identity := plan.pending.identity
			gateErr = s.overFrequencyCap(ctx, identity,
				s.frequencyCapFor(ctx, identity, plan.sender.Channel),
				plan.sender.Country, plan.msisdn)
		}
		if gateErr != nil {
			plan.refusal = messaging.GateFailureCode(gateErr)
			plan.refusalErr = gateErr
			continue
		}
		holds[plan.walletKey()] += plan.cost
	}

	// With a journal the batch is on disk before its money moves, and its
	// callers are answered once both have; the rows, the carriers and the
	// settlement follow in the background.
	if s.Journal != nil {
		s.acceptBatch(ctx, plans, holds)
		return
	}

	s.sendUnjournalled(ctx, plans, holds)
}

// sendUnjournalled is the batch without a journal: no SEND_JOURNAL_DIR, or the
// journal's disk refused the write. Held, recorded, submitted and settled
// before anyone is answered.
//
// The holds are recorded in pending_holds, as a campaign page's are, and
// cleared once the queued rows land. A row write that failed after the hold
// used to keep the money for good: no row, so the reconciler (which finds
// messages) never found it (review-sendpath-money, finding 7). Now the
// unrecorded-hold sweep gives it back.
func (s *Service) sendUnjournalled(ctx context.Context, plans []*mixedPlan, holds map[walletKey]int64) {
	stampCreatedAt(plans)
	// One ledger entry per tenant and currency. The per-message path took a row
	// lock per message, which serialised every send for a tenant behind one row.
	plans, pending := s.holdForBatch(ctx, plans, holds, uuid.Nil)
	if len(plans) == 0 {
		return
	}

	if err := s.recordMixedQueued(ctx, plans); err != nil {
		failAll(plans, err)
		return
	}
	if released := s.clearPendingHolds(ctx, pending); len(released) > 0 {
		// A sweep resolved these tenants' holds before the rows landed and gave
		// the money back; submitted now, their messages would go out free. Same
		// rule as a campaign page (batch.go, ErrPageHoldReleased).
		var keep []*mixedPlan
		for _, plan := range plans {
			if released[plan.pending.identity.TenantID] {
				plan.pending.answer(SendResult{}, ErrPageHoldReleased)
				continue
			}
			keep = append(keep, plan)
		}
		if plans = keep; len(plans) == 0 {
			return
		}
	}

	receipts, err := s.submitMixedBatch(ctx, plans)
	if err != nil {
		failAll(plans, err)
		return
	}

	s.settleMixedBatch(ctx, plans, receipts)
}

// pendingHold names one wallet's hold recorded in pending_holds.
type pendingHold struct {
	tenantID, id uuid.UUID
}

// clearPendingHolds forgets holds whose messages' rows are written. Left
// pending by a failure here, the sweep finds every message and releases
// nothing. It returns the tenants whose hold was already gone: resolved by the
// sweep, which released the messages it did not find, so those messages must
// not be submitted.
func (s *Service) clearPendingHolds(ctx context.Context, holds []pendingHold) map[uuid.UUID]bool {
	var released map[uuid.UUID]bool
	for _, hold := range holds {
		cleared, err := store.ClearPendingHold(ctx, s.DB, hold.tenantID, hold.id)
		switch {
		case err != nil:
			if s.Logger != nil {
				s.Logger.Warn("pending hold not cleared", "hold", hold.id, "error", err)
			}
		case !cleared:
			if released == nil {
				released = map[uuid.UUID]bool{}
			}
			released[hold.tenantID] = true
		}
	}
	return released
}

// stampCreatedAt fixes the batch's created_at before its money moves, so the
// pending hold and the rows name the same instant: the sweep finds a hold's
// messages by (tenant, id, created_at).
func stampCreatedAt(plans []*mixedPlan) {
	// To the millisecond ClickHouse keeps: see SendBatch.
	now := time.Now().UTC().Truncate(time.Millisecond)
	for _, plan := range plans {
		if plan.createdAt.IsZero() {
			plan.createdAt = now
		}
	}
}

// planMixedBatch resolves each message far enough to be gated, answering the
// callers whose send cannot proceed at all. It returns the plans that survived
// and the recipients each tenant needs checked against its suppression list.
func (s *Service) planMixedBatch(ctx context.Context, batch []*pendingSend) (
	[]*mixedPlan, map[uuid.UUID][]string) {

	plans := make([]*mixedPlan, 0, len(batch))
	recipients := map[uuid.UUID][]string{}

	// Templates and routes repeat heavily inside one batch even when senders do
	// not, so each distinct one is read once.
	templates := map[uuid.UUID]store.Template{}
	routes := map[string]routePath{}

	for _, pending := range batch {
		identity := pending.identity
		request := pending.request

		sender, err := store.CachedSenderID(ctx, s.DB, s.Hot, identity, request.SenderID)
		if errors.Is(err, store.ErrNotFound) {
			pending.answer(SendResult{Status: "rejected", FailureCode: "sender_not_found",
				Currency: refusalCurrency(identity, "")}, messaging.ErrSenderNotApproved)
			continue
		}
		if err != nil {
			pending.answer(SendResult{}, err)
			continue
		}

		// The country's own content rules, applied to the body before anything
		// else looks at it — same rule, same place in the order, as Send.
		if regime, known := compliance.For(sender.Country); known {
			refused := false
			for _, url := range compliance.ExtractURLs(request.Body) {
				if result := regime.ValidateCtaURL(url); !result.OK {
					pending.answer(
						SendResult{Status: "rejected", FailureCode: "content_not_allowed",
							Currency: refusalCurrency(identity, sender.Country)},
						fmt.Errorf("%w: %s", messaging.ErrContentNotAllowed, result.Reason))
					refused = true
					break
				}
			}
			if refused {
				continue
			}
		}

		msisdn, valid := audience.NormaliseMsisdn(request.Msisdn, sender.Country)
		if !valid {
			// An API caller may legitimately send outside the sender's home
			// country, so fall back to the country-agnostic rule.
			msisdn, valid = audience.NormaliseE164(request.Msisdn)
		}

		// Asked before the price, as on the single-send path, so a channel
		// that is not live says so rather than "no rate".
		disposition, err := s.disposition(ctx, identity.TenantID, sender.Channel, request.TestMode)
		if err != nil {
			pending.answer(SendResult{}, err)
			continue
		}
		segments := billing.SegmentCount(request.Body)
		rate, err := store.CachedPricingRate(ctx, s.DB, s.Hot, identity.TenantID,
			sender.Country, sender.Channel, "")
		// Only a missing price is no_rate, as on the single-send path.
		if err != nil && !errors.Is(err, store.ErrNotFound) && disposition != SendRefused {
			pending.answer(SendResult{}, err)
			continue
		}
		if err != nil && disposition != SendRefused {
			pending.answer(SendResult{Status: "rejected", FailureCode: "no_rate",
				Currency: refusalCurrency(identity, sender.Country)},
				fmt.Errorf("%w: %s/%s", messaging.ErrNoRate, sender.Country, sender.Channel))
			continue
		}
		if err != nil {
			rate = store.PricingRate{Currency: refusalCurrency(identity, sender.Country)}
		}

		plan := &mixedPlan{
			pending: pending, messageID: uuid.New(), sender: sender, rate: rate,
			msisdn: msisdn, valid: valid, segments: segments,
			cost: int64(segments) * rate.PerSegmentMinor, disposition: disposition,
		}
		if plan.disposition == SendSimulated {
			plan.cost = 0
		}

		if request.TemplateID != nil {
			template, cached := templates[*request.TemplateID]
			if !cached {
				template, err = store.GetTemplate(ctx, s.DB, identity, *request.TemplateID)
				if errors.Is(err, store.ErrNotFound) {
					pending.answer(
						SendResult{Status: "rejected", FailureCode: "template_not_found",
							Currency: refusalCurrency(identity, sender.Country)},
						messaging.ErrTemplateNotApproved)
					continue
				}
				if err != nil {
					pending.answer(SendResult{}, err)
					continue
				}
				templates[*request.TemplateID] = template
			}
			plan.template = template
		}

		// One walk over the whole message, the same one the fan-out and the
		// single send use. A caller here names its own variables, so there is
		// no column mapping to join them through.
		plan.message = renderMessage(plan.template, request.Body, requestFields(request.Variables), nil)
		// Priced on the filled-in text, as the single send and a campaign are:
		// a variable can push a message past a segment boundary, and the
		// operator charges for what it receives, not for the {{slot}}.
		plan.segments = billing.SegmentCount(plan.message.body)
		plan.cost = int64(plan.segments) * plan.rate.PerSegmentMinor
		if plan.disposition == SendSimulated {
			plan.cost = 0
		}
		plan.unapprovedLink, err = s.unapprovedLink(ctx, identity, sender.Channel, sender.Country,
			plan.message.text(sender.Channel))
		if err == nil {
			plan.emailPaused, err = s.emailPaused(ctx, identity, sender.Channel)
		}
		if err != nil {
			pending.answer(SendResult{}, err)
			continue
		}

		plan.rcsCarrier, plan.agentID = s.rcsPath(ctx, identity, sender)
		// Keyed by operator too: two RCS senders in one corridor can go out
		// through different operators.
		corridor := sender.Country + "/" + sender.Channel + "/" + plan.rcsCarrier
		path, cached := routes[corridor]
		if !cached {
			path.carrier, path.routeID = s.resolvePath(ctx, sender.Country, sender.Channel, plan.rcsCarrier)
			routes[corridor] = path
		}
		plan.carrier, plan.routeID = path.carrier, path.routeID

		plan.dndBlocked, plan.dndUnavailable = s.dndStatus(ctx, sender.Channel, msisdn, plan.template)

		if valid {
			recipients[identity.TenantID] = append(recipients[identity.TenantID], msisdn)
		}
		plans = append(plans, plan)
	}
	return plans, recipients
}

// routePath is the carrier and route a corridor resolves to, cached for the
// life of one batch.
type routePath struct {
	carrier string
	routeID *string
}

// tenantState is the per-tenant half of the gate's input, read once per batch.
type tenantState struct {
	identity   store.Identity
	status     string
	suppressed map[string]bool
	balances   map[string]int64
}

func (t *tenantState) balance(currency string) int64 { return t.balances[currency] }

func (s *Service) loadTenantStates(ctx context.Context, plans []*mixedPlan,
	recipients map[uuid.UUID][]string) (map[uuid.UUID]*tenantState, error) {

	states := map[uuid.UUID]*tenantState{}
	for _, plan := range plans {
		identity := plan.pending.identity
		if _, done := states[identity.TenantID]; done {
			continue
		}
		state := &tenantState{identity: identity, balances: map[string]int64{}}

		// One query for every recipient this tenant is sending to, rather than
		// one per message. Suppression is never cached — a stale "not
		// suppressed" messages someone who opted out.
		suppressed, err := store.SuppressedSet(ctx, s.DB, identity, recipients[identity.TenantID])
		if err != nil {
			return nil, err
		}
		state.suppressed = suppressed

		balances, err := store.ListWalletBalances(ctx, s.DB, identity)
		if err != nil {
			return nil, err
		}
		for _, entry := range balances {
			state.balances[entry.Currency] = entry.BalanceMinor
		}

		status, err := store.CachedTenantStatus(ctx, s.DB, s.Hot, identity)
		if err != nil {
			return nil, err
		}
		state.status = status

		states[identity.TenantID] = state
	}
	return states, nil
}

// holdForBatch takes one wallet movement per tenant and currency and returns
// the plans still in play. A group whose hold fails is answered and dropped:
// nothing was charged, so — exactly as on the single-send path — nothing is
// recorded either.
//
// Under a batch id each hold has its own id (holdID), which is how a journal
// replayed after a crash tells a batch whose money was taken from one whose
// process died first. Without one there is no journal to replay, so each hold
// is recorded in pending_holds with its messages (store.HoldPage) and returned
// for the caller to clear once their rows are written.
func (s *Service) holdForBatch(ctx context.Context, plans []*mixedPlan,
	holds map[walletKey]int64, batch uuid.UUID) ([]*mixedPlan, []pendingHold) {

	var pending []pendingHold
	failed := map[walletKey]error{}
	for key, total := range holds {
		if total <= 0 {
			continue
		}
		var identity store.Identity
		count := 0
		var messages store.PendingHold
		for _, plan := range plans {
			if plan.refusal == "" && plan.walletKey() == key {
				identity = plan.pending.identity
				count++
				messages.MessageIDs = append(messages.MessageIDs, plan.messageID)
				messages.Costs = append(messages.Costs, plan.cost)
				messages.CreatedAt = plan.createdAt
			}
		}
		entry := store.LedgerEntry{
			Currency: key.currency, Type: "charge", AmountMinor: total,
			Description: fmt.Sprintf("Message hold (%d messages)", count),
		}
		if batch != uuid.Nil {
			entry.ID = holdID(batch, key)
			if _, err := store.AppendLedgerEntry(ctx, s.DB, identity, entry); err != nil {
				failed[key] = err
			}
			continue
		}
		held, err := store.HoldPage(ctx, s.DB, identity, entry, messages)
		if err != nil {
			failed[key] = err
			continue
		}
		pending = append(pending, pendingHold{tenantID: identity.TenantID, id: held.ID})
	}
	if len(failed) == 0 {
		return plans, pending
	}

	kept := plans[:0]
	for _, plan := range plans {
		err, groupFailed := failed[plan.walletKey()]
		if !groupFailed || plan.refusal != "" {
			kept = append(kept, plan)
			continue
		}
		if errors.Is(err, store.ErrInsufficientFunds) {
			plan.pending.answer(
				SendResult{Status: "rejected", FailureCode: "insufficient_balance"},
				messaging.ErrInsufficientFunds)
			continue
		}
		plan.pending.answer(SendResult{}, err)
	}
	return kept, pending
}

// recordMixedQueued writes every message in the batch — queued and refused
// alike — in one ClickHouse round trip per table.
func (s *Service) recordMixedQueued(ctx context.Context, plans []*mixedPlan) error {
	write := queuedWrite(plans)
	return s.writeBatch(ctx, write.Records, write.Events, write.Rollups)
}

// queuedWrite is the batch's rows as first recorded: queued, or rejected by
// the gate.
func queuedWrite(plans []*mixedPlan) store.MessageWrite {
	// Stamped once per batch, before any hold, and kept if already set: the
	// unjournalled path's pending holds were recorded with it.
	stampCreatedAt(plans)
	records := make([]store.MessageRecord, 0, len(plans))
	events := make([]store.MessageEvent, 0, len(plans))
	rollups := make([]store.RollupRow, 0, len(plans))

	for _, plan := range plans {
		state := messaging.StateQueued
		cost := plan.cost
		msisdn := plan.msisdn
		var errorCode *string
		if plan.refusal != "" {
			state = messaging.StateRejected
			cost = 0
			code := plan.refusal
			errorCode = &code
			// A refused message is recorded against what the caller actually
			// asked for, not against a normalised form of a number we would not
			// send to — the same choice the single-send path makes.
			msisdn = plan.pending.request.Msisdn
		}
		now := plan.createdAt
		sentByKind, sentByID := plan.pending.identity.Sender()
		// A refused message was sent nothing, so there is no text to show.
		var text *string
		if plan.refusal == "" {
			text = storedText(plan.message.text(plan.sender.Channel), plan.pending.request.OneTimeCode)
		}
		plan.queued = store.MessageRecord{
			RenderedText: text, OTP: plan.pending.request.OneTimeCode,
			TenantID: plan.pending.identity.TenantID, ID: plan.messageID,
			Channel: plan.sender.Channel, Country: plan.sender.Country,
			SenderHeader: plan.sender.Header, TemplateID: plan.pending.request.TemplateID,
			Msisdn: msisdn, Status: string(state), ErrorCode: errorCode,
			FraudFlag: "none", Segments: uint8(plan.segments), CostMinor: cost,
			Currency: plan.rate.Currency, CampaignID: plan.pending.request.CampaignID,
			Carrier: plan.carrier, RouteID: plan.routeID,
			DeliveredChannel: carriedBy(plan.sender.Channel, plan.refusal != ""),
			CreatedAt:        now, UpdatedAt: now, Version: 1,
			SentByKind: sentByKind, SentByID: sentByID,
			Simulated: plan.refusal == "" && plan.disposition == SendSimulated,
		}
		records = append(records, plan.queued)
		events = append(events, store.MessageEvent{
			TenantID: plan.pending.identity.TenantID, MessageID: plan.messageID,
			ToState: string(state), ErrorCode: errorCode, OccurredAt: now,
		})
		rollups = append(rollups, store.RollupRow{
			TenantID: plan.pending.identity.TenantID, Hour: now.Truncate(time.Hour),
			Channel: plan.sender.Channel, Country: plan.sender.Country,
			Status: string(state), MessageCount: 1,
			SegmentCount: uint64(plan.segments), CostMinor: cost,
			Currency: plan.rate.Currency,
		})
	}
	return store.MessageWrite{Records: records, Events: events, Rollups: rollups}
}

// simulatedGroup keys the simulated messages of a batch, which no channel name
// can collide with.
const simulatedGroup = "simulated"

// outbound is one accepted message as it is handed to a gateway. Group is its
// channel, or simulatedGroup for a message the sandbox takes whatever gateway
// the channel has.
type outbound struct {
	Group      string               `json:"g"`
	OneTime    bool                 `json:"o,omitempty"`
	Submission connector.Submission `json:"s"`
}

// submitMixedBatch hands the accepted messages to their carriers, one call per
// channel rather than one per message.
func (s *Service) submitMixedBatch(ctx context.Context, plans []*mixedPlan) (
	map[string]connector.Receipt, error) {

	return s.submitOutbound(ctx, s.outboundFor(ctx, plans))
}

// outboundFor is every message of the batch the gate let through, ready for
// its gateway.
func (s *Service) outboundFor(ctx context.Context, plans []*mixedPlan) []outbound {
	var out []outbound
	for _, plan := range plans {
		if plan.refusal != "" {
			continue
		}
		carrierTemplateID := ""
		if plan.template.CarrierTemplateID != nil {
			carrierTemplateID = *plan.template.CarrierTemplateID
		}
		entityID, dltTemplateID := s.dltIDs(ctx, plan.pending.identity,
			plan.sender.Channel, plan.sender.Country, plan.template)
		// Simulated messages are grouped apart: they go to the sandbox whatever
		// gateway their channel has.
		group := plan.sender.Channel
		if plan.disposition == SendSimulated {
			group = simulatedGroup
		}
		out = append(out, outbound{Group: group, OneTime: plan.pending.request.OneTimeCode,
			Submission: connector.Submission{
				MessageID: plan.messageID.String(), Msisdn: plan.msisdn,
				TenantID: plan.pending.identity.TenantID.String(), CreatedAt: plan.createdAt,
				Sender:  plan.sender.Header,
				Body:    plan.message.text(plan.sender.Channel),
				Channel: plan.sender.Channel, Country: plan.sender.Country,
				Carrier:           plan.carrier,
				DLTEntityID:       entityID,
				DLTTemplateID:     dltTemplateID,
				Priority:          plan.pending.request.Priority,
				Promotional:       plan.template.DltCategory != nil && *plan.template.DltCategory == "PROMOTIONAL",
				CarrierTemplateID: carrierTemplateID,
				AgentID:           plan.agentID,
				TemplateVariables: TemplateVariables(plan.template, plan.message.variables),
			}})
	}
	return out
}

// submitOutbound makes one gateway call per group.
func (s *Service) submitOutbound(ctx context.Context, messages []outbound) (
	map[string]connector.Receipt, error) {

	byGroup := map[string][]connector.Submission{}
	for _, message := range messages {
		byGroup[message.Group] = append(byGroup[message.Group], message.Submission)
	}
	receipts := map[string]connector.Receipt{}
	for group, submissions := range byGroup {
		gateway := s.carrierFor(group)
		if group == simulatedGroup {
			gateway = s.Connector
		}
		batch, err := gateway.Submit(ctx, submissions)
		if err != nil {
			return nil, fmt.Errorf("sending: submit batch: %w", err)
		}
		for _, receipt := range batch {
			receipts[receipt.MessageID] = receipt
		}
	}
	return receipts, nil
}

// settleMixedBatch applies the carriers' verdicts, releases the holds for the
// messages they refused, and answers every caller.
func (s *Service) settleMixedBatch(ctx context.Context, plans []*mixedPlan,
	receipts map[string]connector.Receipt) {

	var accepted []store.MessageRecord
	for _, plan := range plans {
		if plan.refusal == "" {
			accepted = append(accepted, plan.queued)
		}
	}
	write, results := settledRows(accepted, receipts, time.Now().UTC())

	// Refunds before the callers are told anything, so a caller that reads its
	// balance the instant it gets a rejection sees the money back. By message,
	// once each: a crash before the rows below land leaves the messages queued,
	// and the reconciler's expiry of them must not refund them again.
	held := make(map[uuid.UUID]store.MessageRecord, len(accepted))
	for _, row := range accepted {
		held[row.ID] = row
	}
	var releases []store.HoldRelease
	for _, record := range write.Records {
		if messaging.EffectOf(messaging.State(record.Status)) == messaging.EffectRelease {
			row := held[record.ID]
			releases = append(releases, store.HoldRelease{TenantID: row.TenantID, MessageID: row.ID,
				Currency: row.Currency, AmountMinor: row.CostMinor})
		}
	}
	if _, err := store.ReleaseHolds(ctx, s.DB, releases, describeRelease(
		"Released hold for a message that was not sent",
		"Released holds for %d messages that were not sent")); err != nil {
		failAll(plans, err)
		return
	}
	if err := s.writeBatch(ctx, write.Records, write.Events, write.Rollups); err != nil {
		failAll(plans, err)
		return
	}

	answers := make(map[*mixedPlan]SendResult, len(plans))
	keyed := map[uuid.UUID][]KeyedOutcome{}
	for _, plan := range plans {
		answer := results[plan.messageID]
		if plan.refusal != "" {
			answer = answerFor(plan.queued)
		}
		answers[plan] = answer
		if ref := plan.pending.request.Idempotency; ref != nil {
			tenant := plan.pending.identity.TenantID
			keyed[tenant] = append(keyed[tenant], KeyedOutcome{IdempotencyRef: *ref, Result: answer})
		}
	}
	// On the keys before the callers hear, as the journal path does once its
	// batch is finished. Not fatal: the messages are sent and recorded, and
	// the handler stores the same answer as it replies.
	if err := s.completeKeys(ctx, keyed); err != nil && s.Logger != nil {
		s.Logger.Warn("idempotency outcomes not stored by the batch", "error", err)
	}
	for _, plan := range plans {
		plan.pending.answer(answers[plan], plan.refusalErr)
	}
}

// settledRows is what the carriers' verdicts make of a batch's queued rows:
// the rows to write and each message's result. The holds to release are read
// off the rows, per message (store.ReleaseHolds). A message no verdict names is still queued with its hold; the bind
// reports it later, and it gets no row here.
func settledRows(queued []store.MessageRecord, receipts map[string]connector.Receipt,
	settled time.Time) (store.MessageWrite, map[uuid.UUID]SendResult) {

	var write store.MessageWrite
	results := make(map[uuid.UUID]SendResult, len(queued))
	for _, row := range queued {
		receipt, found := receipts[row.ID.String()]
		outcome := outcomeOf(receipt, found)
		if outcome.pending {
			results[row.ID] = SendResult{MessageID: row.ID,
				Status:    messaging.ContractStatus(outcome.state),
				CostMinor: row.CostMinor, Currency: row.Currency, Segments: int(row.Segments)}
			continue
		}
		state, cost := outcome.state, row.CostMinor
		errorCode, errorClass := outcome.codes()
		if outcome.release {
			cost = 0
		}
		record := row
		record.Status, record.ErrorCode, record.ErrorClass = string(state), errorCode, errorClass
		record.CostMinor, record.CarrierRef = cost, outcome.ref
		record.SentAt, record.UpdatedAt, record.Version = &settled, settled, 2
		write.Records = append(write.Records, record)
		write.Events = append(write.Events, store.MessageEvent{
			TenantID: row.TenantID, MessageID: row.ID,
			FromState: string(messaging.StateQueued), ToState: string(state),
			ErrorCode: errorCode, OccurredAt: settled,
		})
		write.Rollups = append(write.Rollups, store.RollupRow{
			TenantID: row.TenantID, Hour: settled.Truncate(time.Hour),
			Channel: row.Channel, Country: row.Country,
			Status: string(state), MessageCount: 1,
			SegmentCount: uint64(row.Segments), CostMinor: cost,
			Currency: row.Currency,
		})
		result := SendResult{MessageID: row.ID, Status: messaging.ContractStatus(state),
			CostMinor: cost, Currency: row.Currency, Segments: int(row.Segments)}
		if state == messaging.StateRejected {
			result.FailureCode = outcome.code
		}
		results[row.ID] = result
	}
	return write, results
}

// holdID is the ledger id of a batch's hold on one wallet.
func holdID(batch uuid.UUID, key walletKey) uuid.UUID {
	return uuid.NewSHA1(batch, []byte("hold:"+key.tenantID.String()+":"+key.currency))
}

func (p *mixedPlan) walletKey() walletKey {
	return walletKey{tenantID: p.pending.identity.TenantID, currency: p.rate.Currency}
}

func (p *mixedPlan) templateStatus() string {
	if p.pending.request.TemplateID == nil {
		return ""
	}
	return SendableStatus(p.template)
}

func (p *mixedPlan) templateSender() string {
	if p.pending.request.TemplateID == nil {
		return ""
	}
	return p.template.SenderID.String()
}

// failAll hands the same failure to every caller still waiting on a batch. A
// batch that dies partway leaves the same trace a single send that dies partway
// leaves: the messages already written stay written, and nobody is told their
// message succeeded.
func failAll(plans []*mixedPlan, err error) {
	for _, plan := range plans {
		plan.pending.answer(SendResult{}, err)
	}
}
