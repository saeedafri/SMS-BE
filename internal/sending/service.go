// Package sending is the data plane: it takes a send request through the gate,
// hands it to a connector, and applies the delivery report that comes back.
package sending

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/redis/go-redis/v9"
	"log/slog"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/audience"
	"github.com/saeedafri/sms-be/internal/domain/billing"
	"github.com/saeedafri/sms-be/internal/domain/compliance"
	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/platform/secrets"
	"github.com/saeedafri/sms-be/internal/store"
)

// Service owns the send path. It is deliberately not an HTTP handler: campaign
// fan-out (Stage 6) and the public send API both call the same code, so the
// rules cannot drift between the two.
type Service struct {
	// Journal, when set, lets the batched send path answer once a batch is
	// on disk instead of after ClickHouse and the operator. See SendJournal.
	Journal *SendJournal

	DB         *pgxpool.Pool
	ClickHouse driver.Conn
	Connector  connector.Connector

	// Secrets seals the unsubscribe tokens marketing email carries, so one
	// address keeps one link across emails while the table holds only hashes.
	// Nil mints a fresh token per page; every link still works.
	Secrets *secrets.Box

	// Carriers routes a channel to its own gateway. Zero value means every
	// channel goes to Connector, which is how this behaved before RCS had a
	// real carrier and is still right for a deployment with only the sandbox.
	Carriers connector.Registry
	// Logger is optional. It exists for the paths that must not fail loudly and
	// must not fail silently either — landing a campaign that fan-out abandoned
	// is the one that matters.
	Logger *slog.Logger

	// Channels says whether a channel is live, simulated or refused for a
	// tenant. Nil treats every channel as live.
	Channels ChannelCheck

	// AppBaseURL is the dashboard's public address and APIBaseURL this API's,
	// for the unsubscribe page a marketing email links to and the one-click
	// endpoint its List-Unsubscribe header names.
	AppBaseURL, APIBaseURL string

	// EmailEvents emits an email webhook (message.bounced, message.complained)
	// for a message. Nil emits nothing.
	EmailEvents func(ctx context.Context, identity store.Identity, event string,
		record store.MessageRecord, extra map[string]any)

	// ApprovedLinkCountries are the countries whose SMS may link only to hosts
	// on the tenant's approved-links list. A setting rather than a constant so
	// the rule can be switched off for a country by configuration.
	ApprovedLinkCountries map[string]bool

	// Hot is the configuration cache the send path reads through. Nil means
	// every lookup goes to Postgres, which is the behaviour before this existed
	// and what the tests that assert on freshness rely on.
	Hot *store.HotCache
	// DND is the do-not-disturb register a promotional SMS to India is checked
	// against. Nil means none is configured, which refuses that traffic.
	DND DNDRegister

	// Now is the clock the promotional window is judged by. Nil means the wall
	// clock; tests fix it.
	Now func() time.Time

	// Settled is told when a carrier's report moves a message to its final
	// state, after the new state is written. Nil tells nobody.
	Settled func(context.Context, store.Identity, store.MessageRecord)

	// Settler serialises every settlement into batches. Nil settles each one
	// where it arrives, which is what tests and one-off tools do.
	Settler *Settler

	// Sweep is the reconciler's place in its catch-up through older messages.
	// The worker keeps one for the life of the process; nil starts a fresh one
	// for each run.
	Sweep *ReconcileSweep

	// Writer gathers ClickHouse message writes into large inserts. Nil writes
	// each straight through ClickHouse, which is what tests and tools do.
	Writer *store.MessageWriter

	// Notifier is told when a campaign's status or message counts move, so a
	// screen can refresh without polling. Nil tells nobody.
	Notifier CampaignNotifier

	// Coalescer batches the transactional send path. Nil means every send pays
	// for its own round trips, which is correct and slow — see coalesce.go for
	// why the batched form is the same send rather than a deferred one.
	Coalescer *Coalescer

	// Redis holds the frequency-cap counters. Nil means no cap is enforced,
	// which is what a deployment without Redis gets and what most tests want.
	Redis *redis.Client

	// Async runs the fallback-after-failure off the delivery report's own path.
	// Nil runs it inline, which is what tests and the background workers want.
	Async func(func(context.Context))

	// Idempotency stores the answer of a keyed send on its idempotency key,
	// from the batch that sends it and from RecoverSends after a crash. Nil
	// leaves that to the API handler alone, which is what tests and tools do.
	Idempotency IdempotencyRecorder

	// LinkBaseURL is the public origin a campaign's {{link}} is built on,
	// LINK_BASE_URL. Empty means no link can be made, and a message that needs
	// one is refused rather than sent without it.
	LinkBaseURL string
}

// rcsPath is the operator an RCS message goes out through, upper-cased into
// the vocabulary the routes table and the launch rows use, and the agent id it
// goes under there. Both are empty when RCS has no gateway of its own and
// falls to the default connector.
//
// With several operators configured, the first in route priority on which the
// sender's agent has an approved launch wins: a brand can only reach a handset
// through an operator it is launched on. None found returns the first operator
// and no agent, which the gate refuses as unresolved.
func (s *Service) rcsPath(ctx context.Context, identity store.Identity,
	sender store.SenderID) (string, string) {

	if sender.Channel != "RCS" {
		return "", ""
	}
	dedicated, ok := s.Carriers.Dedicated(sender.Channel)
	if !ok {
		return "", ""
	}
	router, several := dedicated.(interface{ Carriers() []string })
	if !several {
		carrier := strings.ToUpper(dedicated.Name())
		return carrier, s.rcsAgentFor(ctx, identity, sender, carrier)
	}
	carriers := s.rcsCarrierOrder(ctx, sender.Country, router.Carriers())
	if len(carriers) == 0 {
		// The last account was disabled between the registry check and here.
		return "", ""
	}
	if sender.RcsAgentID != nil {
		for _, carrier := range carriers {
			agentID, err := store.CachedCarrierAgentID(ctx, s.DB, s.Hot, identity, *sender.RcsAgentID, carrier)
			if err == nil && agentID != "" {
				return carrier, agentID
			}
		}
	}
	return carriers[0], s.rcsAgentFor(ctx, identity, sender, carriers[0])
}

// rcsCarrierOrder is the configured operators in the corridor's route
// priority, cached with the rest of the send path's configuration reads.
func (s *Service) rcsCarrierOrder(ctx context.Context, country string, carriers []string) []string {
	key := "rcsorder:" + country + ":" + strings.Join(carriers, ",")
	if cached, found := s.Hot.Get(key); found {
		return cached.([]string)
	}
	ordered, err := store.RCSCarriersByPriority(ctx, s.DB, country, carriers)
	if err != nil {
		// The order is a preference; configured operators still send.
		return carriers
	}
	s.Hot.Put(key, ordered)
	return ordered
}

// gatewayFor is the connector that will carry a channel's message over
// carrier: the operator's own gateway when the channel routes between several.
func (s *Service) gatewayFor(channel, carrier string) (connector.Connector, bool) {
	dedicated, ok := s.Carriers.Dedicated(channel)
	if !ok {
		return nil, false
	}
	if router, several := dedicated.(*connector.RCSRouter); several {
		gateway, found := router.For(carrier)
		return gateway, found
	}
	return dedicated, true
}

// rcsGatewayFor is the RCS gateway that can answer for an agent on a
// carrier: with several accounts per operator (migration 00105) only an
// account the agent is launched under can check capability for it.
func (s *Service) rcsGatewayFor(carrier, agentID string) (connector.Connector, bool) {
	dedicated, ok := s.Carriers.Dedicated("RCS")
	if !ok {
		return nil, false
	}
	if router, several := dedicated.(*connector.RCSRouter); several {
		gateway, found := router.ForAgent(carrier, agentID)
		return gateway, found
	}
	return dedicated, true
}

// rcsAgentFor is the agent identity one message goes out under.
//
// Non-RCS channels have none: no other channel reaches a carrier through an
// agent, and returning a value for them would put an agentId on an SMS.
//
// There is NO fallback. An RCS sender with no resolvable agent is refused at
// the gate, and that is the whole point of the change: the deployment-wide
// agent used to stand in silently, so a bank's message went out under whatever
// brand RCS_AIRTEL_AGENT_ID happened to name, delivered successfully, and
// looked identical to a correct send in every log and screen we have.
//
// An empty answer for an RCS message is therefore a refusal, not a default.
func (s *Service) rcsAgentFor(ctx context.Context, identity store.Identity,
	sender store.SenderID, carrier string) string {

	if sender.Channel != "RCS" || sender.RcsAgentID == nil {
		return ""
	}

	carrierAgentID, err := store.CachedCarrierAgentID(ctx, s.DB, s.Hot,
		identity, *sender.RcsAgentID, carrier)
	if err != nil && s.Logger != nil {
		// Logged rather than returned because the caller's next move is the
		// same either way — refuse this message — and because the two causes
		// read very differently to whoever is looking: a launch that never
		// completed, or an agent suspended after the sender was registered.
		s.Logger.Warn("rcs send has no agent identity on this carrier",
			"sender", sender.ID, "agent", *sender.RcsAgentID,
			"carrier", carrier, "error", err)
	}
	return carrierAgentID
}

// carrierFor picks the gateway for a channel.
//
// The registry's Default is only consulted when it is set, so a Service built
// the old way — one Connector, no registry — behaves exactly as it did.
func (s *Service) carrierFor(channel string) connector.Connector {
	if carrier := s.Carriers.For(channel); carrier != nil {
		return carrier
	}
	return s.Connector
}

// SendRequest is one message to send.
type SendRequest struct {
	SenderID   uuid.UUID
	TemplateID *uuid.UUID
	Msisdn     string
	Body       string
	CampaignID *uuid.UUID

	// Variables fill a template's named slots. Ignored on channels that carry a
	// plain body; required on RCS, where the carrier holds the template and we
	// send it nothing but the id and these values.
	Variables map[string]string

	// Priority puts the message ahead of bulk traffic on a shared operator bind.
	// Set for OTPs, which are useless if they arrive after the user gives up.
	Priority bool

	// OneTimeCode marks a Verify message whose body is a live code. Its text is
	// never stored, and the carrier receipt's text field is blanked.
	OneTimeCode bool

	// TestMode is a send made with a developer test key. It is simulated on
	// every channel: never handed to a carrier, never billed.
	TestMode bool

	// Idempotency is the key the API claimed for this send; nil for none. The
	// batch that sends it stores its answer on the key (Service.Idempotency),
	// so a send that went out is answered on retry even when the request that
	// claimed the key is gone.
	Idempotency *IdempotencyRef
}

// storedText is the text a message row keeps: nil when there is none to show, and
// always nil for a one-time code.
func storedText(text string, oneTimeCode bool) *string {
	if text == "" || oneTimeCode {
		return nil
	}
	return &text
}

// SendResult is what happened.
type SendResult struct {
	MessageID   uuid.UUID
	Status      string
	CostMinor   int64
	Currency    string
	Segments    int
	FailureCode string
}

// Send runs one message through the whole pipeline.
//
// The ordering here is the safety-critical part: everything that could refuse
// the send happens BEFORE money moves and before anything is handed to a
// carrier. A message that reached a carrier but failed to be recorded is
// unrecoverable — the recipient got it and we have no idea.
func (s *Service) Send(ctx context.Context, identity store.Identity, request SendRequest) (SendResult, error) {
	// Batched when a coalescer is running, one at a time when it is not. The
	// two paths apply the same rules in the same order and return the same
	// result; they differ only in how many round trips they spend doing it.
	// Tests that want the unbatched path leave Coalescer nil, which is also
	// what a deployment gets before Start is called.
	if s.Coalescer != nil {
		return s.Coalescer.submit(ctx, identity, request)
	}
	// A keyed send runs to its end whatever its caller's deadline, as a
	// coalesced one does once a batch has taken it. Cut off between the hold
	// and the carrier's answer, its outcome is unknown: the API must keep the
	// key claimed, and the retry that later takes the stale claim over sends
	// it a second time. Bounded like a batch, so the caller still hears back.
	if request.Idempotency != nil {
		detached, cancel := context.WithTimeout(context.WithoutCancel(ctx), coalesceTimeout)
		defer cancel()
		return s.sendOne(detached, identity, request)
	}
	return s.sendOne(ctx, identity, request)
}

// sendOne is the unbatched pipeline: one message, its own round trips.
func (s *Service) sendOne(ctx context.Context, identity store.Identity, request SendRequest) (SendResult, error) {
	// 1. Resolve the sender and confirm it is approved for this tenant.
	sender, err := store.CachedSenderID(ctx, s.DB, s.Hot, identity, request.SenderID)
	if errors.Is(err, store.ErrNotFound) {
		return SendResult{Status: "rejected", FailureCode: "sender_not_found",
			Currency: refusalCurrency(identity, "")}, messaging.ErrSenderNotApproved
	}
	if err != nil {
		return SendResult{}, err
	}

	// 1a. Apply the country's own content rules to the body.
	//
	// India bans public URL shorteners under DLT. That rule lived in the
	// regime, was enforced when a TEMPLATE was created, and was absent from the
	// send path — so a bit.ly link went out fine as long as nobody put it in a
	// template first. The browser also checks, but a client-side rule is a hint;
	// this is the control, and it sits here rather than in the HTTP handler so
	// campaign sends and API sends cannot diverge.
	if regime, known := compliance.For(sender.Country); known {
		for _, url := range compliance.ExtractURLs(request.Body) {
			if result := regime.ValidateCtaURL(url); !result.OK {
				return SendResult{Status: "rejected", FailureCode: "content_not_allowed",
						Currency: refusalCurrency(identity, sender.Country)},
					fmt.Errorf("%w: %s", messaging.ErrContentNotAllowed, result.Reason)
			}
		}
	}

	// 2. Normalise the recipient the same way the audience import does, so a
	// number stored from a CSV matches a number sent to via the API.
	msisdn, recipientValid := audience.NormaliseMsisdn(request.Msisdn, sender.Country)
	if !recipientValid {
		// Fall back to the country-agnostic rule: an API caller may legitimately
		// send to a country other than the sender's home one.
		msisdn, recipientValid = audience.NormaliseE164(request.Msisdn)
	}

	// 3. Price it. Segment arithmetic is shared with the estimate endpoint, so
	// the quote a user saw and the charge they get cannot disagree.
	// What this channel does for this tenant: go out, be simulated, or be
	// refused. Asked before the price, so a channel that is not live says so
	// rather than "no rate". A simulated message costs nothing.
	disposition, err := s.disposition(ctx, identity.TenantID, sender.Channel, request.TestMode)
	if err != nil {
		return SendResult{}, err
	}
	rate, err := store.CachedPricingRate(ctx, s.DB, s.Hot, identity.TenantID, sender.Country, sender.Channel, "")
	// Only a corridor with no price is a refusal. A failed read is the send
	// path failing, and calling it no_rate would send the customer off to
	// price a corridor that has one.
	if err != nil && !errors.Is(err, store.ErrNotFound) && disposition != SendRefused {
		return SendResult{}, err
	}
	if err != nil && disposition != SendRefused {
		return SendResult{Status: "rejected", FailureCode: "no_rate",
				Currency: refusalCurrency(identity, sender.Country)},
			fmt.Errorf("%w: %s/%s", messaging.ErrNoRate, sender.Country, sender.Channel)
	}
	if err != nil {
		rate = store.PricingRate{Currency: refusalCurrency(identity, sender.Country)}
	}
	simulated := disposition == SendSimulated

	// 4. Gather the rest of the gate's inputs.
	templateStatus, templateSender := "", ""
	var template store.Template
	if request.TemplateID != nil {
		var err error
		template, err = store.GetTemplate(ctx, s.DB, identity, *request.TemplateID)
		if errors.Is(err, store.ErrNotFound) {
			return SendResult{Status: "rejected", FailureCode: "template_not_found",
				Currency: rate.Currency}, messaging.ErrTemplateNotApproved
		}
		if err != nil {
			return SendResult{}, err
		}
		templateStatus = SendableStatus(template)
		templateSender = template.SenderID.String()
	}

	suppressed := false
	if recipientValid {
		if suppressed, err = store.IsSuppressed(ctx, s.DB, identity, msisdn); err != nil {
			return SendResult{}, err
		}
	}

	balance := int64(0)
	balances, err := store.ListWalletBalances(ctx, s.DB, identity)
	if err != nil {
		return SendResult{}, err
	}
	for _, entry := range balances {
		if entry.Currency == rate.Currency {
			balance = entry.BalanceMinor
		}
	}

	tenantStatus, err := store.CachedTenantStatus(ctx, s.DB, s.Hot, identity)
	if err != nil {
		return SendResult{}, err
	}

	// The brand this message would go out under, resolved BEFORE the gate so a
	// sender with no identity on its carrier is refused rather than charged and
	// then rejected. It costs one cached lookup and only on RCS.
	rcsCarrier, agentID := s.rcsPath(ctx, identity, sender)

	dndBlocked, dndUnavailable := s.dndStatus(ctx, sender.Channel, msisdn, template)

	// The whole message, filled from the variables this send named. The caller
	// already speaks slot names here — there is no list and so no column
	// mapping — but it is the same walk over the same strings the fan-out uses,
	// so a single send and a campaign of one cannot fill differently.
	rendered := renderMessage(template, request.Body, requestFields(request.Variables), nil)
	// The string the carrier is handed, recorded as it goes.
	sentText := rendered.text(sender.Channel)
	// Priced on the filled-in text, as a campaign is: variables can push a
	// message past a segment boundary, and the operator charges for what it
	// receives, not for the template.
	segments := billing.SegmentCount(rendered.body)
	cost := int64(segments) * rate.PerSegmentMinor
	if simulated {
		cost = 0
	}
	unapproved, err := s.unapprovedLink(ctx, identity, sender.Channel, sender.Country, sentText)
	if err != nil {
		return SendResult{}, err
	}

	paused, err := s.emailPaused(ctx, identity, sender.Channel)
	if err != nil {
		return SendResult{}, err
	}

	// 5. The gate. Nothing has been charged and nothing has been sent yet, so
	// a refusal here costs the tenant nothing at all.
	gateErr := messaging.Check(messaging.GateInput{
		TenantStatus: tenantStatus, ChannelUnavailable: disposition == SendRefused,
		SenderStatus: emailSenderStatus(sender), SendingPaused: paused,
		OnboardingIncomplete: whatsAppIncomplete(sender, disposition),
		EntityNotRegistered:  !store.CachedEntityRegistered(ctx, s.DB, s.Hot, identity, sender.Country),
		SenderID:             sender.ID.String(), TemplateStatus: templateStatus,
		TemplateSender: templateSender, Suppressed: suppressed,
		CarrierTemplateStatus: s.carrierTemplateStatusFor(sender.Channel, rcsCarrier, template),
		BalanceMinor:          balance, CostMinor: cost, RecipientValid: recipientValid,
		RegisteredTemplateRequired: RegisteredTemplateRequired(sender.Country),
		OutsidePromotionalWindow:   s.outsidePromotionalWindow(sender.Country, template),
		DNDBlocked:                 dndBlocked,
		DNDCheckUnavailable:        dndUnavailable,
		UnapprovedLink:             unapproved,
		TemplateBody:               templateBody(template),
		// The filled-in text, as a campaign's is: a variable value is what
		// DLT holds to its 30-character limit, and the raw body shows only
		// the {{slot}}.
		Body: rendered.body,
		// Nothing leaves with a hole in it. A single send names its own
		// variables, so an unfilled slot here is the caller's omission rather
		// than a missing column — and refusing it, with a code that says which
		// it was, is better than an operator matching "Dear ," against the
		// registered template and scrubbing the traffic silently.
		UnresolvedVariables: rendered.unresolved(),
		// What the carrier will refuse after accepting it: Airtel's
		// 30-character variable limit. Same rule in all three paths.
		CarrierVariableTooLong: carrierVariableTooLong(sender.Channel, rcsCarrier,
			template, rendered.variables),
		// Required only where a real RCS gateway is configured. With none, the
		// message goes to the sandbox and no handset sees a brand at all, so
		// demanding an agent would refuse every send on a deployment that has
		// not got carrier credentials yet.
		RCSAgentRequired: sender.Channel == "RCS" && rcsCarrier != "",
		RCSAgentResolved: agentID != "",
	})

	// After the gate, so a message refused for any other reason never uses up a
	// slot, and before the money moves.
	if gateErr == nil {
		gateErr = s.overFrequencyCap(ctx, identity,
			s.frequencyCapFor(ctx, identity, sender.Channel), sender.Country, msisdn)
	}

	messageID := uuid.New()
	// To the millisecond ClickHouse keeps, so the pending hold below and the
	// row name the same created_at: the sweep finds the message by it.
	now := time.Now().UTC().Truncate(time.Millisecond)
	sentByKind, sentByID := identity.Sender()

	if gateErr != nil {
		code := messaging.GateFailureCode(gateErr)
		// A refused send is still recorded. A tenant asking "why didn't this
		// arrive" deserves an answer, and silence at the gate is exactly the
		// opaque behaviour this product exists to replace.
		if err := s.record(ctx, identity, store.MessageRecord{
			ID: messageID, Channel: sender.Channel, Country: sender.Country,
			SenderHeader: sender.Header, Msisdn: request.Msisdn,
			Status: string(messaging.StateRejected), ErrorCode: &code,
			Segments: uint8(segments), CostMinor: 0, Currency: rate.Currency,
			CampaignID: request.CampaignID, CreatedAt: now, UpdatedAt: now, Version: 1,
			SentByKind: sentByKind, SentByID: sentByID, OTP: request.OneTimeCode,
		}, "", string(messaging.StateRejected), code); err != nil {
			return SendResult{}, err
		}
		return SendResult{MessageID: messageID, Status: "rejected", FailureCode: code,
			Segments: segments, Currency: rate.Currency}, gateErr
	}

	// 6. Hold the money. The hold is taken before submission so a carrier can
	// never receive a message we have not reserved payment for. A simulated
	// message costs nothing, so it holds nothing: the ledger has no zero row.
	//
	// Recorded in pending_holds with the message, and cleared once its queued
	// row lands. A row write that failed after the hold used to keep the money
	// for good, because the reconciler finds messages and there was none
	// (review-sendpath-money, finding 7); the unrecorded-hold sweep now gives
	// it back.
	var pendingHoldID uuid.UUID
	if cost > 0 {
		held, err := store.HoldPage(ctx, s.DB, identity, store.LedgerEntry{
			Currency: rate.Currency, Type: "charge", AmountMinor: cost,
			Description: "Message hold " + messageID.String(),
		}, store.PendingHold{MessageIDs: []uuid.UUID{messageID}, Costs: []int64{cost}, CreatedAt: now})
		if err != nil {
			if errors.Is(err, store.ErrInsufficientFunds) {
				return SendResult{Status: "rejected", FailureCode: "insufficient_balance"},
					messaging.ErrInsufficientFunds
			}
			return SendResult{}, err
		}
		pendingHoldID = held.ID
	}

	// 7. Pick the path, record as queued, then submit.
	//
	// The routes table described the network and nothing read it: priorities
	// could be reordered and routes enabled or disabled without one message
	// changing, and every live message was recorded with no carrier, so the
	// deliverability-by-carrier screens worked only for seeded history.
	carrier, routeID := s.resolvePath(ctx, sender.Country, sender.Channel, rcsCarrier)

	if err := s.record(ctx, identity, store.MessageRecord{
		ID: messageID, Channel: sender.Channel, Country: sender.Country,
		SenderHeader: sender.Header, TemplateID: request.TemplateID,
		Msisdn: msisdn, Status: string(messaging.StateQueued),
		Segments: uint8(segments), CostMinor: cost, Currency: rate.Currency,
		CampaignID: request.CampaignID, Carrier: carrier, RouteID: routeID,
		DeliveredChannel: carriedBy(sender.Channel, false),
		CreatedAt:        now, UpdatedAt: now, Version: 1,
		SentByKind: sentByKind, SentByID: sentByID, OTP: request.OneTimeCode,
		RenderedText: storedText(sentText, request.OneTimeCode), Simulated: simulated,
	}, "", string(messaging.StateQueued), ""); err != nil {
		return SendResult{}, err
	}
	if pendingHoldID != uuid.Nil {
		s.clearPendingHolds(ctx, []pendingHold{{tenantID: identity.TenantID, id: pendingHoldID}})
	}

	carrierTemplateID := ""
	if template.CarrierTemplateID != nil {
		carrierTemplateID = *template.CarrierTemplateID
	}

	entityID, dltTemplateID := s.dltIDs(ctx, identity, sender.Channel, sender.Country, template)
	gateway := s.carrierFor(sender.Channel)
	if simulated {
		gateway = s.Connector
	}
	receipts, err := gateway.Submit(ctx, []connector.Submission{{
		MessageID: messageID.String(), Msisdn: msisdn, Sender: sender.Header,
		// Echoed on a LateSubmit, so a message the RCS router retried after
		// this call returned is read back by primary key, as the coalesced
		// and campaign paths already allow.
		TenantID: identity.TenantID.String(), CreatedAt: now,
		Body:    sentText,
		Channel: sender.Channel, Country: sender.Country,
		Carrier: carrier, DLTEntityID: entityID, DLTTemplateID: dltTemplateID,
		Priority:          request.Priority,
		Promotional:       template.DltCategory != nil && *template.DltCategory == "PROMOTIONAL",
		CarrierTemplateID: carrierTemplateID,
		AgentID:           agentID,
		TemplateVariables: TemplateVariables(template, rendered.variables),
	}})
	if err != nil {
		return SendResult{}, fmt.Errorf("sending: submit: %w", err)
	}

	// No receipt at all means the message never left the bind's wait: it stays
	// queued with its hold until the bind reports how it went.
	outcome := receiptOutcome{state: messaging.StateQueued, pending: true}
	if len(receipts) > 0 {
		outcome = outcomeOf(receipts[0], true)
	}
	if outcome.pending {
		return SendResult{MessageID: messageID, Status: messaging.ContractStatus(outcome.state),
			CostMinor: cost, Currency: rate.Currency, Segments: segments}, nil
	}

	// A refusal or a carrier rejection releases the hold immediately: nothing
	// was delivered, so nothing is owed.
	if outcome.release {
		if err := s.release(ctx, store.HoldRelease{TenantID: identity.TenantID, MessageID: messageID,
			Currency: rate.Currency, AmountMinor: cost, CampaignID: request.CampaignID}); err != nil {
			return SendResult{}, err
		}
	}

	sentAt := now
	update := store.MessageRecord{
		ID: messageID, Channel: sender.Channel, Country: sender.Country,
		SenderHeader: sender.Header, TemplateID: request.TemplateID, Msisdn: msisdn,
		Status: string(outcome.state), Segments: uint8(segments), Currency: rate.Currency,
		CostMinor: cost, CampaignID: request.CampaignID, CarrierRef: outcome.ref,
		Carrier: carrier, RouteID: routeID, DeliveredChannel: carriedBy(sender.Channel, false),
		CreatedAt: now, SentAt: &sentAt, UpdatedAt: time.Now().UTC(), Version: 2,
		SentByKind: sentByKind, SentByID: sentByID, OTP: request.OneTimeCode,
		RenderedText: storedText(sentText, request.OneTimeCode), Simulated: simulated,
	}
	update.ErrorCode, update.ErrorClass = outcome.codes()
	if outcome.release {
		update.CostMinor = 0
	}
	if err := s.record(ctx, identity, update,
		string(messaging.StateQueued), string(outcome.state), outcome.code); err != nil {
		return SendResult{}, err
	}

	result := SendResult{
		MessageID: messageID, Status: messaging.ContractStatus(outcome.state),
		CostMinor: update.CostMinor, Currency: rate.Currency, Segments: segments,
	}
	if outcome.state == messaging.StateRejected {
		result.FailureCode = outcome.code
	}
	return result, nil
}

// receiptOutcome is what one carrier receipt means for its message. The three
// send loops — a single message, a coalesced batch and a campaign page — all
// decide through outcomeOf, so a code cannot be a refusal on one path and an
// operator's failure on another.
type receiptOutcome struct {
	state messaging.State
	// code is the refusal code for our refusals, else the operator's error code.
	code string
	// class is set only for an operator's failure. A refusal has none.
	class string
	ref   *string
	// release: the hold goes back now, and the message costs nothing.
	release bool
	// pending: nothing to write. The message stays queued, holding its money,
	// until the bind reports through LateSubmit.
	pending bool
}

// ourRefusals are the receipt codes the router decides before any operator sees
// the message. The contract calls that a refusal: rejected, a lowercase
// MessageRefusalCode, cost 0 — never the operator's failure.
var ourRefusals = map[string]string{
	"NO_OPERATOR_BIND":           "no_operator_bind",
	"DLT_IDS_MISSING":            "dlt_ids_missing",
	"OUTSIDE_PROMOTIONAL_WINDOW": "outside_promotional_window",
}

func outcomeOf(receipt connector.Receipt, found bool) receiptOutcome {
	switch {
	case !found:
		return receiptOutcome{state: messaging.StateQueued, pending: true}
	case receipt.Accepted:
		ref := receipt.CarrierRef
		return receiptOutcome{state: messaging.StateAccepted, ref: &ref}
	case receipt.ErrorCode == connector.SubmitTimeout:
		// Written and never answered. The operator may have taken it, so it is
		// in flight with its hold, not refused. A late response settles it, and
		// otherwise the reconciler expires it and releases the hold.
		//
		// Where Relay chose the carrier's id (Jio, Vi, Google), the receipt
		// still carries it, and it is kept: refsFor records it, so the
		// carrier's delivery webhook can settle the message (see
		// connector.SubmitTimeout for the carriers where it cannot).
		outcome := receiptOutcome{state: messaging.StateSubmitted}
		if receipt.CarrierRef != "" {
			ref := receipt.CarrierRef
			outcome.ref = &ref
		}
		return outcome
	}
	if code, ours := ourRefusals[receipt.ErrorCode]; ours {
		return receiptOutcome{state: messaging.StateRejected, code: code, release: true}
	}
	// An RCS carrier_throttled reaching here is final: the RCS router retried
	// it (connector/rcs_account.go) until its validity closed, or handed it to
	// its retry queue and returned no receipt, which is the pending case above.
	code := receipt.ErrorCode
	if code == "" {
		code = "SUBMIT_FAILED"
	}
	class, _ := messaging.ClassifyCarrierError(code)
	return receiptOutcome{state: messaging.StateCarrierRejected, code: code,
		class: string(class), release: true}
}

// codes is the error code and class as the message record stores them.
func (o receiptOutcome) codes() (code, class *string) {
	if o.code != "" {
		value := o.code
		code = &value
	}
	if o.class != "" {
		value := o.class
		class = &value
	}
	return code, class
}

// ApplyDeliveryReport settles a message against what the carrier eventually
// said. This is where "no charge for undelivered" is actually enforced.
func (s *Service) ApplyDeliveryReport(ctx context.Context, identity store.Identity,
	report connector.DeliveryReport) error {

	to := messaging.StateUndelivered
	if report.Delivered {
		to = messaging.StateDelivered
	}
	return s.settle(ctx, identity, report, to)
}

// settle applies a terminal outcome to a message. The target state is a
// parameter because the reconciler lands messages in `expired` rather than
// `undelivered` — "the carrier said it failed" and "the carrier never said
// anything" are different facts, and a tenant debugging a route needs to tell
// them apart. Both release the hold; only the label differs.
//
// With a Settler, the report joins the batch every other settlement goes
// through, so no two paths ever settle (and refund) the same message at once.
func (s *Service) settle(ctx context.Context, identity store.Identity,
	report connector.DeliveryReport, to messaging.State) error {

	if s.Settler != nil {
		if _, err := uuid.Parse(report.MessageID); err != nil {
			return fmt.Errorf("sending: bad message id in report: %w", err)
		}
		return s.Settler.Settle(ctx, SettleRequest{Identity: identity, Report: report, To: to})
	}
	_, err := s.settleDirect(ctx, identity, report, to)
	return err
}

// settleDirect settles one report without a Settler. changed reports whether
// the message moved.
func (s *Service) settleDirect(ctx context.Context, identity store.Identity,
	report connector.DeliveryReport, to messaging.State) (changed bool, err error) {

	messageID, err := uuid.Parse(report.MessageID)
	if err != nil {
		return false, fmt.Errorf("sending: bad message id in report: %w", err)
	}
	current, err := store.LoadMessageState(ctx, s.ClickHouse, identity.TenantID, messageID)
	if errors.Is(err, store.ErrNotFound) {
		// A report for a message we never sent is dropped rather than trusted.
		return false, nil
	}
	if err != nil {
		return false, err
	}
	change, ok := settlementFor(current, report, to)
	if !ok {
		return false, nil
	}
	if change.release > 0 {
		release := recordRelease(current, change.release)
		release.TenantID, release.MessageID = identity.TenantID, messageID
		if err := s.release(ctx, release); err != nil {
			return false, err
		}
	}
	if err := store.WriteMessages(ctx, s.Writer, s.ClickHouse, change.write(identity)); err != nil {
		return false, err
	}
	s.afterSettlement(ctx, identity, change, nil)
	s.campaignProgressed(ctx, identity, change.record.CampaignID)
	return true, nil
}

// settlement is what one report does to one message: the row that replaces
// the current one, the transition it records, and the money it releases.
type settlement struct {
	record    store.MessageRecord
	from, to  string
	errorCode string
	release   int64
	// read is a read receipt on a message already delivered: the row gains
	// read_at, nothing else moves.
	read bool
	// billingOnly is the carrier re-categorising a message whose status does
	// not move (Airtel's BILLING_CATEGORY_UPDATE on a delivered message): the
	// row gains the new provider_billing, nothing else moves, no event.
	billingOnly bool
}

// settlementFor decides what report does to current. ok is false when it does
// nothing: a replayed receipt, a READ already recorded, an illegal transition.
// Pure, so the single-message path and the batched Settler cannot disagree.
func settlementFor(current store.MessageRecord, report connector.DeliveryReport,
	to messaging.State) (settlement, bool) {

	from := messaging.State(current.Status)

	// A read receipt for a message already delivered is not a transition — the
	// message stays delivered — but it is the strongest proof of receipt there
	// is, from the handset itself, so it is written onto the row. Only once:
	// a replayed READ must not move read_at.
	if report.Read && from == messaging.StateDelivered {
		if current.ReadAt != nil {
			return billingOnly(current, report)
		}
		at := report.OccurredAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		record := current
		record.ReadAt = &at
		if report.ProviderBilling != "" {
			billing := report.ProviderBilling
			record.ProviderBilling = &billing
		}
		record.UpdatedAt = time.Now().UTC()
		record.Version = current.Version + 1
		if record.FraudFlag == "" {
			record.FraudFlag = "none"
		}
		return settlement{record: record, from: current.Status, to: current.Status, read: true}, true
	}

	// Replayed receipts are common: carriers retry, and a terminal message must
	// not move again. Refusing the transition here is what makes the ingest
	// path idempotent.
	if !messaging.CanTransition(from, to) {
		return billingOnly(current, report)
	}

	change := settlement{from: string(from), to: string(to), errorCode: report.ErrorCode}
	if messaging.EffectOf(to) == messaging.EffectRelease {
		// The hold already debited the wallet at send time, so a delivery needs
		// no further ledger movement — the money simply stays spent.
		change.release = current.CostMinor
	}

	occurred := report.OccurredAt
	if occurred.IsZero() {
		occurred = time.Now().UTC()
	}
	// Carried forward, not dropped: this row REPLACES the previous version, so
	// anything not set here is erased rather than left alone.
	//
	// The carrier fields are the ones that used to go missing. Losing `carrier`
	// emptied the deliverability-by-carrier report of everything that had
	// actually been delivered, and losing `carrier_ref` broke the SECOND
	// webhook for a message: Airtel sends SENT, then DELIVERED, then sometimes
	// READ, and its payload carries no id of ours — the reference is the only
	// way back. After the first settle there was nothing left to match on.
	record := store.MessageRecord{
		TenantID: current.TenantID,
		ID:       current.ID, Channel: current.Channel, Country: current.Country,
		SenderHeader: current.SenderHeader, Msisdn: current.Msisdn,
		Email:      current.Email,
		TemplateID: current.TemplateID,
		Carrier:    current.Carrier, RouteID: current.RouteID,
		CarrierRef: current.CarrierRef, SentAt: current.SentAt,
		CampaignName: current.CampaignName, DeliveredChannel: current.DeliveredChannel,
		Status: string(to), Segments: current.Segments, Currency: current.Currency,
		CostMinor: current.CostMinor, CampaignID: current.CampaignID,
		JourneyID: current.JourneyID, JourneyName: current.JourneyName,
		SentByKind: current.SentByKind, SentByID: current.SentByID,
		CreatedAt: current.CreatedAt, UpdatedAt: occurred,
		// At least 3: above the send path's own version 2 for the same
		// message, so a settlement that read the queued row is never replaced
		// by the send path's later "submitted" write.
		Version:      max(current.Version+1, 3),
		RenderedText: current.RenderedText, OTP: current.OTP, Simulated: current.Simulated,
		FallbackReason: current.FallbackReason, ProviderBilling: current.ProviderBilling,
		FraudFlag: "none",
	}
	if report.ProviderBilling != "" {
		billing := report.ProviderBilling
		record.ProviderBilling = &billing
	}
	applyReceipt(&record, report)
	if report.Delivered {
		record.DeliveredAt = &occurred
		// A READ that arrives with no DELIVERED before it (carriers do skip
		// it) settles the message and records the read in the same write.
		if report.Read {
			record.ReadAt = &occurred
		}
	} else {
		record.CostMinor = 0
		if report.ErrorCode != "" {
			code := report.ErrorCode
			class, _ := messaging.ClassifyCarrierError(code)
			classValue := string(class)
			record.ErrorCode, record.ErrorClass = &code, &classValue
		}
	}
	change.record = record
	return change, true
}

// billingOnly is a report that moves nothing but says something new about how
// the carrier bills the message: a new version of the row with that billing.
// ok is false when it says nothing new, so a replay writes nothing.
//
// Airtel moves a delivered message from BASIC_MESSAGE to A2P_CONVERSATION once
// the user replies and the agent answers (RCS API v2.1, p.61); without this the
// row kept the first category and Airtel's invoice could not be reconciled.
func billingOnly(current store.MessageRecord, report connector.DeliveryReport) (settlement, bool) {
	if report.ProviderBilling == "" ||
		(current.ProviderBilling != nil && *current.ProviderBilling == report.ProviderBilling) {
		return settlement{}, false
	}
	billing := report.ProviderBilling
	record := current
	record.ProviderBilling = &billing
	record.UpdatedAt = time.Now().UTC()
	record.Version = current.Version + 1
	if record.FraudFlag == "" {
		record.FraudFlag = "none"
	}
	return settlement{record: record, from: current.Status, to: current.Status, billingOnly: true}, true
}

// write is the row, the transition event and the rollup a settlement records.
// A read writes the row and its event only: it moves no count and no money.
func (c settlement) write(identity store.Identity) store.MessageWrite {
	record := c.record
	record.TenantID = identity.TenantID
	var code *string
	if c.errorCode != "" {
		value := c.errorCode
		code = &value
	}
	event := store.MessageEvent{TenantID: identity.TenantID, MessageID: record.ID,
		CampaignID: record.CampaignID, FromState: c.from, ToState: c.to,
		ErrorCode: code, OccurredAt: record.UpdatedAt}
	if c.billingOnly {
		return store.MessageWrite{Records: []store.MessageRecord{record}}
	}
	if c.read {
		event.ErrorCode, event.Detail, event.OccurredAt = nil, "read", *record.ReadAt
		return store.MessageWrite{Records: []store.MessageRecord{record}, Events: []store.MessageEvent{event}}
	}
	// Rollups are permanent while raw rows age out, so they are written on the
	// same path rather than derived later from data that may be gone.
	return store.MessageWrite{
		Records: []store.MessageRecord{record},
		Events:  []store.MessageEvent{event},
		Rollups: []store.RollupRow{{
			TenantID: identity.TenantID, Hour: record.UpdatedAt.Truncate(time.Hour),
			Channel: record.Channel, Country: record.Country, Status: c.to,
			MessageCount: 1, SegmentCount: uint64(record.Segments),
			CostMinor: record.CostMinor, Currency: record.Currency,
		}},
	}
}

// afterSettlement tells whoever listens that a message settled: the webhook
// fan-out and, for a failure on a campaign's first leg, its fallback. The
// campaign's live counts are the caller's to announce, once per campaign. hasFallback, when given, says whether the campaign has a
// fallback leg at all, so a batch need not read each campaign once per failure.
func (s *Service) afterSettlement(ctx context.Context, identity store.Identity,
	change settlement, hasFallback func(uuid.UUID) bool) {

	record := change.record
	record.TenantID = identity.TenantID
	if !change.read && !change.billingOnly && s.Settled != nil {
		s.Settled(ctx, identity, record)
	}
	// A definite failure on a campaign's first leg is its fallback's cue.
	// Not on a billing-only change: the message failed earlier and its
	// fallback was cued then.
	if !change.billingOnly && change.to == string(messaging.StateUndelivered) &&
		(hasFallback == nil || (record.CampaignID != nil && hasFallback(*record.CampaignID))) {
		s.fallbackAfterFailure(ctx, identity, record)
	}
}

// applyReceipt records the carrier's report on the row that settles the message.
// Only a terminal transition reaches it, and settle refuses to move a terminal
// message again, so a replay leaves the first receipt as it was.
//
// A one-time code's receipt has its text field blanked before it is stored: the
// receipt echoes the first characters of the message.
func applyReceipt(record *store.MessageRecord, report connector.DeliveryReport) {
	if report.Stat == "" {
		return
	}
	received := time.Now().UTC()
	stat, receiptErr := report.Stat, report.ReceiptErr
	record.DLRStat, record.DLRErr, record.DLRReceivedAt = &stat, &receiptErr, &received
	if !report.SubmittedAt.IsZero() {
		submitted := report.SubmittedAt
		record.DLRSubmittedAt = &submitted
	}
	if !report.DoneAt.IsZero() {
		done := report.DoneAt
		record.DLRDoneAt = &done
	}
	if report.Raw != "" {
		raw := report.Raw
		if record.OTP {
			raw = connector.BlankReceiptText(raw)
		}
		// Stored empty when the row's own fields rebuild it exactly, which a
		// standard receipt always does; kept verbatim otherwise. NULL still
		// means "no raw receipt" (a webhook channel). Readers go through
		// connector.ExpandReceipt.
		var ref, text string
		if record.CarrierRef != nil {
			ref = *record.CarrierRef
		}
		if record.RenderedText != nil {
			text = *record.RenderedText
		}
		raw = connector.CompactReceipt(raw, ref, stat, receiptErr, report.SubmittedAt, report.DoneAt, text)
		record.DLRRaw = &raw
	}
}

// release returns held money to the wallet, once per message whatever path
// asks: a second release of the same message moves nothing. A deleted tenant
// has no wallet left to credit, and is skipped rather than failed — its
// messages outlive it in ClickHouse, and failing here would fail them on every
// sweep, forever.
//
// The release names the message's campaign or journey, so a spend view that
// nets charges against refunds by campaign_id does not overstate a campaign
// by every refund made here (review-sendpath-money finding 13).
func (s *Service) release(ctx context.Context, release store.HoldRelease) error {
	if release.AmountMinor <= 0 {
		return nil
	}
	_, err := store.ReleaseHolds(ctx, s.DB, []store.HoldRelease{release},
		func(int) string { return "Released hold for undelivered message " + release.MessageID.String() })
	return err
}

// recordRelease is the release of amount held for record's message.
func recordRelease(record store.MessageRecord, amount int64) store.HoldRelease {
	return store.HoldRelease{TenantID: record.TenantID, MessageID: record.ID,
		Currency: record.Currency, AmountMinor: amount, CampaignID: record.CampaignID,
		JourneyID: record.JourneyID, JourneyName: record.JourneyName}
}

// record writes the message row, its transition event, and the rollup in one
// place, so the three can never disagree about what happened.
func (s *Service) record(ctx context.Context, identity store.Identity,
	record store.MessageRecord, from, to, errorCode string) error {

	return store.WriteMessages(ctx, s.Writer, s.ClickHouse,
		messageWrite(identity, record, from, to, errorCode))
}

// messageWrite is one message's row, its transition event and its rollup, as
// record writes them.
func messageWrite(identity store.Identity, record store.MessageRecord,
	from, to, errorCode string) store.MessageWrite {

	record.TenantID = identity.TenantID
	if record.FraudFlag == "" {
		record.FraudFlag = "none"
	}
	var code *string
	if errorCode != "" {
		code = &errorCode
	}
	// Rollups are permanent while raw rows age out, so they are written on the
	// same path rather than derived later from data that may be gone.
	return store.MessageWrite{
		Records: []store.MessageRecord{record},
		Refs:    refsFor([]store.MessageRecord{record}),
		Events: []store.MessageEvent{{
			TenantID: identity.TenantID, MessageID: record.ID, CampaignID: record.CampaignID,
			FromState: from, ToState: to, ErrorCode: code, OccurredAt: record.UpdatedAt,
		}},
		Rollups: []store.RollupRow{{
			TenantID: identity.TenantID, Hour: record.UpdatedAt.Truncate(time.Hour),
			Channel: record.Channel, Country: record.Country, Status: to,
			MessageCount: 1, SegmentCount: uint64(record.Segments),
			CostMinor: record.CostMinor, Currency: record.Currency,
		}},
	}
}

// appendWrite adds b's rows to a's, so many messages go to the writer as one
// request.
func appendWrite(a, b store.MessageWrite) store.MessageWrite {
	a.Records = append(a.Records, b.Records...)
	a.Events = append(a.Events, b.Events...)
	a.Rollups = append(a.Rollups, b.Rollups...)
	a.Refs = append(a.Refs, b.Refs...)
	return a
}

// carrierTemplateStatusFor returns the carrier's verdict on a template, and
// only where that verdict is a real precondition for the send.
//
// Two conditions, and both matter. Returning it for every channel would refuse
// every WhatsApp and Email send the moment the column defaulted to
// 'not_submitted', which is what it defaults to for every existing row. And
// returning it when no real gateway is configured would refuse every RCS send
// on a sandbox-only deployment — where there is no carrier to have approved
// anything, and the send is going nowhere near one.
//
// So: the carrier's approval is required exactly when a carrier will receive
// the message.
func (s *Service) carrierTemplateStatusFor(channel, operator string, template store.Template) string {
	if template.ID == uuid.Nil {
		return ""
	}
	carrier, dedicated := s.gatewayFor(channel, operator)
	if !dedicated {
		return ""
	}
	// A gateway that reviews agents rather than messages (Google RBM) has no
	// template approval to wait for.
	if reviewer, ok := carrier.(interface{ TemplatesReviewed() bool }); ok && !reviewer.TemplatesReviewed() {
		return ""
	}
	// A registration with one carrier is no registration with another. The
	// vendor used to be guessed from this same gateway, so the two always
	// matched and this check had nothing to catch. It is stated by the customer
	// now, and a code pasted from Vi's portal on a deployment that sends through
	// Airtel would quote Vi's template id to Airtel on every message — refused
	// at the gateway as "Template not found", after the hold, with nothing
	// connecting the two events. Reported as not submitted, because as far as
	// the carrier carrying this message is concerned, that is exactly true.
	if template.CarrierVendor == nil || *template.CarrierVendor != carrier.Name() {
		return "not_submitted"
	}
	return template.CarrierStatus
}

// carrierVariableTooLong names the first of the template's variables whose
// value is longer than the carrier routing this message accepts, or returns
// "". The one rule sendOne, planMixedBatch and prepareBatch all ask, so the
// three paths cannot disagree.
//
// Only the template's declared variables are read: they are exactly what
// TemplateVariables hands the carrier. On RCS only, and only when a real
// carrier will receive the message (operator non-empty): the sandbox takes
// anything, and SMS has DLT's own 30-character rule in the template binding.
//
// A link slot is exempt, by the rule DLT's check uses (messaging.IsLinkSlot).
// Relay's tracked link, https://<host>/l/<code>, is ~35-45 characters, so
// measuring it refused every Airtel campaign with a link button. Airtel's #15
// covers text, card-title and card-description variables; a link belongs in
// actionUrlVariables, which Airtel checks only for being a URL (#19-21).
// ponytail: the Airtel send still puts every value, a link included, in
// textVariables (actionUrlVariables is not built), so a {{link}} placed in an
// Airtel template's TEXT can still fail late; fix it with actionUrlVariables.
func carrierVariableTooLong(channel, operator string, template store.Template,
	values map[string]string) string {

	if channel != "RCS" || operator == "" || template.ID == uuid.Nil {
		return ""
	}
	limit := connector.RCSVariableMaxLength(operator)
	if limit == 0 {
		return ""
	}
	for _, name := range template.Variables {
		if messaging.IsLinkSlot(name) {
			continue
		}
		if connector.VariableLength(values[name]) > limit {
			return name
		}
	}
	return ""
}

// TemplateVariables puts a caller's named values into the order the template
// declares them.
//
// The order is the template's, not the caller's map iteration, because Airtel's
// placeholders are positional: {{1}} is whichever variable the template listed
// first, and filling them in Go's randomised map order would put the discount
// code in the customer's name — differently on every send.
//
// A variable the caller did not supply becomes an empty string rather than
// being skipped, so positions never shift. Airtel refuses a send with fewer
// values than the template declares, and a silently shortened list would move
// every later variable one slot to the left.
func TemplateVariables(template store.Template, values map[string]string) []connector.TemplateVariable {
	if len(template.Variables) == 0 {
		return nil
	}
	filled := make([]connector.TemplateVariable, 0, len(template.Variables))
	for _, name := range template.Variables {
		filled = append(filled, connector.TemplateVariable{
			Name: name, Value: values[name],
		})
	}
	return filled
}

// dltIDs is India's DLT identity for one SMS: the tenant's principal-entity id
// and the template's registered content-template id. Empty for every other
// channel and country, where no operator asks for them.
func (s *Service) dltIDs(ctx context.Context, identity store.Identity, channel, country string,
	template store.Template) (string, string) {

	if channel != "SMS" || country != "IN" {
		return "", ""
	}
	templateID := ""
	if template.ExternalID != nil {
		templateID = *template.ExternalID
	}
	return store.CachedDLTEntityID(ctx, s.DB, s.Hot, identity, country), templateID
}

// resolvePath records which carrier is about to carry this message, and over
// which route row.
//
// Two sources, and they are not equal. When a channel has its own gateway —
// RCS goes to whichever of Airtel or Vi this deployment holds credentials for —
// that gateway IS the carrier, whatever the routes table would have picked. The
// routes table is consulted second, only to find the row describing that same
// carrier so the corridor's commercial terms stay attached.
//
// Recording the routes table's highest-priority carrier instead was wrong in a
// way that hides: the message goes to Airtel and the log says Jio, so the
// deliverability-by-carrier report blames the wrong network for every failure.
//
// Absence is normal, not an error. Email and WhatsApp do not go over a carrier
// at all, and a corridor with no active route sends exactly as before.
//
// rcsCarrier is the operator rcsPath chose, empty for every other channel.
func (s *Service) resolvePath(ctx context.Context, country, channel, rcsCarrier string) (string, *string) {
	if carrier := rcsCarrier; carrier != "" {
		route, err := store.SelectRouteForCarrier(ctx, s.DB, country, channel, carrier)
		if err != nil {
			// No route row for this carrier is worth recording as-is rather
			// than falling back to another carrier's row: the message really
			// did go through this gateway, and a route id pointing at a
			// different carrier would be worse than none.
			return carrier, nil
		}
		id := route.ID.String()
		return carrier, &id
	}

	route, err := store.SelectRoute(ctx, s.DB, country, channel)
	if err != nil {
		return "", nil
	}
	id := route.ID.String()
	return route.Carrier, &id
}

// refusalCurrency is the currency to report on a refusal that never got as far
// as looking up a rate.
//
// An empty string is not a currency code, and it is what a caller saw on every
// early refusal: no such sender, no rate for the corridor, content the country
// bans. The contract makes currency a required non-null string, so the answer
// is the regime's currency for whichever country we do know — the sender's when
// there is one, the tenant's otherwise.
func refusalCurrency(identity store.Identity, country string) string {
	for _, candidate := range []string{country, identity.Country} {
		if candidate == "" {
			continue
		}
		if regime, known := compliance.For(candidate); known {
			return regime.Currency()
		}
	}
	return ""
}

// RegisteredTemplateRequired asks the DESTINATION's regime whether a send must
// carry a template the regulator registered.
//
// Resolved from the sender's country, in one function, so the three dispatch
// paths cannot disagree about it. An unknown country requires nothing: we do
// not operate there, and inventing a rule for it would refuse sends we have no
// basis to refuse.
func RegisteredTemplateRequired(country string) bool {
	regime, known := compliance.For(country)
	return known && regime.RequiresRegisteredTemplate()
}

// outsidePromotionalWindow is a template DLT registered as promotional, sent to
// a country at an hour its regulator forbids promotional traffic. Transactional,
// service and OTP traffic are exempt, so only the template's DLT category counts.
func (s *Service) outsidePromotionalWindow(country string, template store.Template) bool {
	return template.DltCategory != nil && *template.DltCategory == "PROMOTIONAL" &&
		!compliance.PromotionalAllowedAt(country, s.now())
}

// now is the clock every time-of-day rule reads.
func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// templateBody is the registered text a submitted body must instantiate.
//
// It is not simply Template.Body. An SMS template keeps its text there, but an
// RCS one keeps it inside rcs_content — the channel-specific union the contract
// defines — and reading only Body meant every RCS send compared its text
// against an empty string and was refused. Found by the RCS end-to-end tests
// the moment template binding was switched on, which is what they are for.
func templateBody(template store.Template) string {
	if template.Body != nil && *template.Body != "" {
		return *template.Body
	}
	if len(template.RCSContent) > 0 {
		var content struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(template.RCSContent, &content); err == nil {
			return content.Text
		}
	}
	return ""
}

// unapprovedLink says why a link in an SMS is not on the tenant's approved
// links, in a country that keeps such a list; "" when it may go.
func (s *Service) unapprovedLink(ctx context.Context, identity store.Identity,
	channel, country, text string) (string, error) {

	if channel != "SMS" || !s.ApprovedLinkCountries[country] {
		return "", nil
	}
	hosts, err := store.ApprovedLinkHosts(ctx, s.DB, s.Hot, identity, country)
	if err != nil {
		return "", err
	}
	_, reason := compliance.UnapprovedLink(text, hosts)
	return reason, nil
}
