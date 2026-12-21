package sending

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/store"
)

// SettleRequest is one report to apply. Either Identity and Report.MessageID
// name the message, or Carrier and Report.CarrierRef do — an operator's
// receipt names nothing of ours.
type SettleRequest struct {
	Identity store.Identity
	Report   connector.DeliveryReport
	To       messaging.State
	Carrier  string
	// CreatedAt, when known, lets the message be read by primary key.
	CreatedAt time.Time

	attempts int
	due      time.Time
	done     chan error
	// finish is called once the request is done with for good — settled,
	// found to change nothing, or given up on — and never for a retry.
	finish func()
	// changed is called once the request has moved its message: its new row
	// is written. Not for a report that found nothing to change.
	changed func()
}

func (r SettleRequest) finished() {
	if r.finish != nil {
		r.finish()
	}
}

// Settler applies delivery reports in batches, one batch at a time.
//
// A receipt used to be settled where it arrived — on the operator bind's own
// read loop — at two to four ClickHouse reads (one of them over the tenant's
// whole history), three single-row inserts and a ledger write each. The bind
// could not read its next submit response until that finished, so sending fell
// to the receipt rate: about 35 a second, whatever the operator allowed.
//
// Here a receipt is queued and the bind moves on. Each batch resolves every
// operator id in one lookup, reads every message by primary key in one query,
// writes every new row through the shared writer, and releases holds with one
// ledger entry per tenant, currency and campaign.
//
// One goroutine settles, so two reports for the same message — a receipt and
// the reconciler's expiry, a carrier's retry — are never applied at once: the
// second always sees what the first wrote. That is what keeps a hold from
// being released twice.
type Settler struct {
	service  func(context.Context) (*Service, error)
	logger   *slog.Logger
	requests chan SettleRequest
	// waiting holds receipts whose operator id is not known yet: the receipt
	// beat the write of its submit response. Tried again until refRetryFor.
	waiting []SettleRequest

	batchSize int
	interval  time.Duration

	Unmatched atomic.Int64
	Settled   atomic.Int64
}

const (
	refRetryEvery = time.Second
	// refRetryFor is how long a receipt waits for its message's operator id
	// before the slow lookup is tried and, failing that, it is given up on.
	refRetryFor = 2 * time.Minute
	// maxWaiting bounds the receipts held for a retry, about 100 MB of them.
	maxWaiting = 300_000
)

// NewSettler settles through the Service service returns for each batch, so a
// ClickHouse reconnect is picked up by the next batch.
func NewSettler(service func(context.Context) (*Service, error), logger *slog.Logger) *Settler {
	return &Settler{service: service, logger: logger,
		requests: make(chan SettleRequest, 20_000), batchSize: 5000, interval: 100 * time.Millisecond}
}

// Receipt queues an operator's receipt and returns at once. It blocks only
// when the queue is full, which slows the bind rather than dropping receipts.
func (t *Settler) Receipt(carrier string, report connector.DeliveryReport) {
	t.receipt(carrier, report, nil)
}

func (t *Settler) receipt(carrier string, report connector.DeliveryReport, finish func()) {
	if !report.Final() {
		// ACCEPTD or ENROUTE: not an outcome, so nothing to settle. The bind
		// drops these before the receipt log; this catches the ones a log
		// written before that fix replays, which settled as failures and
		// refunded messages that were then delivered.
		if finish != nil {
			finish()
		}
		return
	}
	to := messaging.StateUndelivered
	if report.Delivered {
		to = messaging.StateDelivered
	}
	t.requests <- SettleRequest{Carrier: strings.ToUpper(carrier), Report: report, To: to, finish: finish}
}

// Settle applies one report and waits for it.
func (t *Settler) Settle(ctx context.Context, request SettleRequest) error {
	return t.SettleMany(ctx, []SettleRequest{request})[0]
}

// SettleMany applies reports and waits for all of them, in one batch where
// they fit.
func (t *Settler) SettleMany(ctx context.Context, requests []SettleRequest) []error {
	errs := make([]error, len(requests))
	dones := make([]chan error, len(requests))
	for i := range requests {
		dones[i] = make(chan error, 1)
		requests[i].done = dones[i]
		select {
		case t.requests <- requests[i]:
		case <-ctx.Done():
			for j := i; j < len(requests); j++ {
				errs[j] = ctx.Err()
			}
			dones = dones[:i]
		}
	}
	for i, done := range dones {
		select {
		case errs[i] = <-done:
		case <-ctx.Done():
			errs[i] = ctx.Err()
		}
	}
	return errs
}

// Run settles until ctx ends, then settles what is already queued.
func (t *Settler) Run(ctx context.Context) {
	tick := time.NewTicker(t.interval)
	defer tick.Stop()
	for {
		batch := append(make([]SettleRequest, 0, t.batchSize), t.dueRetries(time.Now())...)
		closing := false
		// While too many receipts wait for a retry — ClickHouse is away — no new
		// ones are taken. The queue fills, Receipt blocks, and the binds slow
		// down: their operators hold the receipts instead of our memory.
		requests := t.requests
		if len(t.waiting) > maxWaiting {
			requests = nil
		}
	gather:
		for len(batch) < t.batchSize {
			select {
			case request := <-requests:
				batch = append(batch, request)
			case <-tick.C:
				break gather
			case <-ctx.Done():
				closing = true
				break gather
			}
		}
		if closing {
			for {
				select {
				case request := <-t.requests:
					batch = append(batch, request)
					continue
				default:
				}
				break
			}
		}
		if len(batch) > 0 {
			t.process(context.WithoutCancel(ctx), batch)
		}
		if closing {
			return
		}
	}
}

func (t *Settler) dueRetries(now time.Time) []SettleRequest {
	var due []SettleRequest
	kept := t.waiting[:0]
	for _, request := range t.waiting {
		if request.due.After(now) {
			kept = append(kept, request)
		} else {
			due = append(due, request)
		}
	}
	t.waiting = kept
	return due
}

func (t *Settler) process(ctx context.Context, batch []SettleRequest) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	service, err := t.service(ctx)
	if err != nil {
		t.fail(batch, err)
		return
	}
	t.settle(ctx, service, batch)
}

// fail hands err to every caller waiting on these requests, and keeps the
// receipts — no caller waits on those, and their operator has been told we
// have them — to try again.
func (t *Settler) fail(requests []SettleRequest, err error) {
	if t.logger != nil {
		t.logger.Error("settlement batch failed", "size", len(requests), "error", err)
	}
	for _, request := range requests {
		if request.done != nil {
			request.done <- err
			continue
		}
		t.retry(request, time.Now().Add(refRetryEvery))
	}
}

func (t *Settler) retry(request SettleRequest, due time.Time) {
	request.attempts++
	request.due = due
	t.waiting = append(t.waiting, request)
}

// settle applies one batch and answers every request in it: on done for a
// caller, by retrying a receipt that cannot be settled yet.
func (t *Settler) settle(ctx context.Context, service *Service, batch []SettleRequest) {
	now := time.Now()

	// 0. Receipts for messages accepted lately settle from memory: their
	// message and its newest row, with no ClickHouse read at all.
	recent := service.Writer.Recent()
	held := map[uuid.UUID]store.MessageRecord{}
	for i, request := range batch {
		if request.Report.MessageID != "" {
			continue
		}
		for _, spelling := range carrierRefSpellings(request.Report.CarrierRef) {
			if ref, record, ok := recent.Find(store.RefKey(request.Carrier, spelling)); ok {
				ref.Key = spelling
				batch[i] = resolved(request, ref)
				held[ref.MessageID] = record
				break
			}
		}
	}

	// 1. Operator ids to messages, every spelling of every id in one lookup.
	var keys []string
	for _, request := range batch {
		if request.Report.MessageID == "" {
			for _, spelling := range carrierRefSpellings(request.Report.CarrierRef) {
				keys = append(keys, store.RefKey(request.Carrier, spelling))
			}
		}
	}
	refs, err := store.FindMessageRefs(ctx, service.ClickHouse, keys)
	if err != nil {
		t.fail(batch, err)
		return
	}
	ready := make([]SettleRequest, 0, len(batch))
	var late []SettleRequest
	for _, request := range batch {
		if request.Report.MessageID != "" {
			ready = append(ready, request)
			continue
		}
		ref, found := matchRef(refs, request)
		if !found && request.attempts*int(refRetryEvery/time.Second) < int(refRetryFor/time.Second) {
			t.retry(request, now.Add(refRetryEvery))
			continue
		}
		if !found {
			late = append(late, request)
			continue
		}
		ready = append(ready, resolved(request, ref))
	}
	// Receipts whose message has no recorded operator id: sent before ids were
	// recorded, or by a process that died before writing them, or never ours.
	// One lookup of the messages table for all of them rather than one each —
	// one each, after a crash, held a batch for a minute.
	if len(late) > 0 {
		found, err := slowRefs(ctx, service, late)
		if err != nil {
			t.fail(late, err)
		}
		for _, request := range late {
			if err != nil {
				continue
			}
			if ref, ok := found[request.Carrier+":"+request.Report.CarrierRef]; ok {
				ready = append(ready, resolved(request, ref))
				continue
			}
			t.Unmatched.Add(1)
			if t.logger != nil {
				t.logger.Warn("delivery receipt matched no message",
					"carrier", request.Carrier, "carrier_ref", request.Report.CarrierRef)
			}
			request.finished()
		}
	}

	// 2. Current state: by primary key where the creation time is known.
	var keyed []store.MessageKey
	for _, request := range ready {
		id, _ := uuid.Parse(request.Report.MessageID)
		if _, ok := held[id]; ok {
			continue
		}
		if !request.CreatedAt.IsZero() {
			keyed = append(keyed, store.MessageKey{TenantID: request.Identity.TenantID, ID: id,
				CreatedAt: request.CreatedAt})
		}
	}
	current, err := store.LoadMessageStates(ctx, service.ClickHouse, keyed)
	if err != nil {
		t.fail(ready, err)
		return
	}
	for id, record := range held {
		current[id] = record
	}

	// 3. Apply in arrival order against what this batch has already decided,
	// so a carrier's DELIVERED then READ, or a replay, land as they would one
	// by one.
	type applied struct {
		identity store.Identity
		change   settlement
		request  int
	}
	changes := make([]applied, 0, len(ready))
	outcomes := make([]error, len(ready))
	for i, request := range ready {
		id, err := uuid.Parse(request.Report.MessageID)
		if err != nil {
			outcomes[i] = fmt.Errorf("sending: bad message id in report: %w", err)
			continue
		}
		state, known := current[id]
		if !known && request.CreatedAt.IsZero() {
			state, err = store.LoadMessageState(ctx, service.ClickHouse, request.Identity.TenantID, id)
			known = err == nil
		}
		if !known || state.TenantID != request.Identity.TenantID {
			continue // a report for a message we never sent is dropped rather than trusted
		}
		change, ok := settlementFor(state, request.Report, request.To)
		if !ok {
			continue
		}
		current[id] = change.record
		changes = append(changes, applied{identity: request.Identity, change: change, request: i})
	}

	// 4. Money first, in one transaction, then rows. If the refunds fail
	// nothing has happened and the whole batch is tried again. Once they have
	// landed the rows must follow, so their write is retried until it does:
	// settling stalls while ClickHouse is away.
	//
	// A process that dies between the two leaves refunded messages that still
	// look unsettled, and the receipt log's replay or the reconciler's next
	// sweep settles them again. Each release is recorded by message in the
	// transaction that moves its money, so that second settlement writes the
	// rows and moves none.
	var releases []store.HoldRelease
	write := store.MessageWrite{Records: make([]store.MessageRecord, 0, len(changes)),
		Events: make([]store.MessageEvent, 0, len(changes)), Rollups: make([]store.RollupRow, 0, len(changes))}
	for _, a := range changes {
		if a.change.release > 0 {
			record := a.change.record
			releases = append(releases, store.HoldRelease{TenantID: a.identity.TenantID,
				MessageID: record.ID, Currency: record.Currency, AmountMinor: a.change.release,
				CampaignID: record.CampaignID, JourneyID: record.JourneyID, JourneyName: record.JourneyName})
		}
		part := a.change.write(a.identity)
		write.Records = append(write.Records, part.Records...)
		write.Events = append(write.Events, part.Events...)
		write.Rollups = append(write.Rollups, part.Rollups...)
	}
	// Their own deadline: the lookups above must not spend the time the money
	// and the rows need.
	writeCtx, cancelWrite := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancelWrite()
	if _, err := store.ReleaseHolds(writeCtx, service.DB, releases,
		describeRelease("Released hold for an undelivered message",
			"Released holds for %d undelivered messages")); err != nil {
		t.fail(ready, fmt.Errorf("sending: release holds: %w", err))
		return
	}
	for wait := time.Second; ; wait = min(2*wait, 30*time.Second) {
		err := store.WriteMessages(context.WithoutCancel(ctx), service.Writer, service.ClickHouse, write)
		if err == nil {
			break
		}
		if t.logger != nil {
			t.logger.Error("settled rows not written; retrying", "rows", len(write.Records), "error", err)
		}
		time.Sleep(wait)
	}

	// 5. Listeners, once the rows are written. A campaign's fallback setting is
	// read once per campaign rather than once per failure.
	fallbacks := map[uuid.UUID]bool{}
	type campaignKey struct{ tenant, campaign uuid.UUID }
	moved := map[campaignKey]bool{}
	for _, a := range changes {
		if id := a.change.record.CampaignID; id != nil && !moved[campaignKey{a.identity.TenantID, *id}] {
			moved[campaignKey{a.identity.TenantID, *id}] = true
			service.campaignProgressed(ctx, a.identity, id)
		}
		tenant := a.identity
		service.afterSettlement(ctx, tenant, a.change, func(campaignID uuid.UUID) bool {
			has, read := fallbacks[campaignID]
			if !read {
				campaign, err := store.GetCampaign(ctx, service.DB, tenant, campaignID)
				_, _, _, has = fallbackLeg(campaign)
				has = has && err == nil
				fallbacks[campaignID] = has
			}
			return has
		})
	}
	for _, a := range changes {
		if changed := ready[a.request].changed; changed != nil {
			changed()
		}
	}
	t.Settled.Add(int64(len(changes)))
	for i, request := range ready {
		if request.done != nil {
			request.done <- outcomes[i]
		}
		request.finished()
	}
}

// resolved is request with its message found through ref.
func resolved(request SettleRequest, ref store.MessageRef) SettleRequest {
	request.Identity = store.Identity{TenantID: ref.TenantID}
	request.Report.MessageID = ref.MessageID.String()
	request.Report.CarrierRef = ref.Key // the spelling that matched
	request.CreatedAt = ref.CreatedAt
	return request
}

// matchRef finds a receipt's message under any spelling of its operator id.
func matchRef(refs map[string]store.MessageRef, request SettleRequest) (store.MessageRef, bool) {
	for _, spelling := range carrierRefSpellings(request.Report.CarrierRef) {
		if ref, ok := refs[store.RefKey(request.Carrier, spelling)]; ok {
			ref.Key = spelling
			return ref, true
		}
	}
	return store.MessageRef{}, false
}

// slowRefs reads the messages table for operator ids in one query: every
// spelling of every id, within the receipt window. Keys are "CARRIER:ref" as
// the receipt named it, so a match in another base is found under the
// spelling the receipt used.
func slowRefs(ctx context.Context, service *Service, requests []SettleRequest) (map[string]store.MessageRef, error) {
	asked := map[string]string{} // CARRIER:spelling -> CARRIER:as received
	var refs []string
	for _, request := range requests {
		for _, spelling := range carrierRefSpellings(request.Report.CarrierRef) {
			asked[request.Carrier+":"+spelling] = request.Carrier + ":" + request.Report.CarrierRef
			refs = append(refs, spelling)
		}
	}
	found, err := store.FindMessagesByCarrierRefs(ctx, service.ClickHouse, refs,
		time.Now().Add(-DefaultValidityWindow-ReconcileLookback))
	if err != nil {
		return nil, err
	}
	out := map[string]store.MessageRef{}
	for key, ref := range found {
		if received, ok := asked[key]; ok {
			ref.Key = strings.TrimPrefix(key, key[:strings.Index(key, ":")+1])
			out[received] = ref
		}
	}
	return out, nil
}
