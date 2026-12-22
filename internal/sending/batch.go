package sending

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/audience"
	"github.com/saeedafri/sms-be/internal/domain/billing"
	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/store"
)

// batchSize is how many recipients are processed per round trip. 500 keeps the
// ClickHouse insert comfortably large while bounding how much money one wallet
// hold covers, so a crash mid-campaign strands at most this many messages'
// worth of held funds.
const batchSize = 500

// sendPlan is one recipient's resolved, priced, gate-checked state. Building
// the whole page's plans before touching the database is what makes a single
// batched write possible.
type sendPlan struct {
	messageID uuid.UUID
	msisdn    string
	// email is the recipient address for channels addressed by email rather
	// than by phone number. Recorded alongside msisdn rather than instead of
	// it: a contact has both, and the logs explorer and campaign detail show
	// whichever one the message was actually sent to.
	email    string
	body     string
	cost     int64
	segments int
	// message is this recipient's whole message, filled: the body above, the
	// rich document, and the template's declared slots resolved for them. Kept
	// so an RCS submission can fill the CARRIER's template with the same values
	// that personalised the body — without them a campaign renders "Hi Priya"
	// in the log and sends the handset "Hi ", because the carrier holds the
	// template and fills the slots from what we pass, not from the body.
	message renderedMessage
	// fields and person are kept for the link pass: the message is gated with a
	// stand-in for {{link}}, and filled again with the real one only once the
	// gate has let it through.
	fields map[string]string
	person string
	// fallbackReason is why this recipient is on the fallback leg, when the
	// timeline names it; empty otherwise.
	fallbackReason string
	// refusal is set when the gate refused this recipient. Refused messages
	// are still recorded — a tenant asking "why didn't this arrive" deserves an
	// answer — but no money is held for them.
	refusal string
}

// SendBatch runs a whole page of recipients through the pipeline with a fixed
// number of round trips instead of a fixed number PER MESSAGE.
//
// The unbatched path costs about 8 Postgres queries and 6 ClickHouse inserts
// for every single message. Measured on this machine that caps out near 68
// messages/second, which is 5.9M/day — far short of the target. Almost all of
// that work is identical for every recipient in a campaign: the same sender,
// template, rate and tenant status, resolved once here instead of N times.
//
// What is deliberately NOT batched is correctness: every recipient still goes
// through the same gate with the same rules, and the money still moves before
// anything reaches a carrier.
//
// spent is the money this page actually took from the wallet: what was held,
// less what was released for messages that never went out. The caller spends
// its running balance down by THIS rather than re-deriving it — re-deriving it
// as messages x per-segment rate under-counted every multi-segment SMS, and
// let a campaign's running balance drift further from the ledger's each page.
func (s *Service) SendBatch(ctx context.Context, identity store.Identity,
	context batchContext, contacts []store.Contact) (sent int, failed int, spent int64, err error) {
	dispatch, failed, held, err := s.prepareBatch(ctx, identity, context, contacts)
	if err != nil || dispatch == nil {
		return 0, failed, held, err
	}
	return dispatch(ctx)
}

// ErrPageHoldReleased stops a page whose hold another process resolved while
// the page was writing its rows: its money is back, so it must not be sent.
var ErrPageHoldReleased = errors.New("sending: page hold released by another process; page not sent")

// dispatchFunc hands a prepared page to its carrier and records what came
// back: sent, failed (refusals at the gate included) and the money spent.
type dispatchFunc func(ctx contextT) (sent int, failed int, spent int64, err error)

// contextT is context.Context where a parameter named context hides the package.
type contextT = context.Context

// prepareBatch is everything a page does before its carrier sees it: the gate,
// the wallet hold and the queued rows. What it returns sends the page; nil
// when nothing passed the gate. A prepared page holds its money already, so a
// campaign prepares its pages one at a time and may send several at once.
func (s *Service) prepareBatch(ctx context.Context, identity store.Identity,
	context batchContext, contacts []store.Contact) (dispatchFunc, int, int64, error) {

	var failed int

	if len(contacts) == 0 {
		return nil, 0, 0, nil
	}

	// One suppression query for the whole page rather than one per recipient.
	identities := make([]string, 0, len(contacts))
	normalised := make([]string, len(contacts))
	for i, contact := range contacts {
		msisdn, valid := audience.NormaliseMsisdn(contact.Msisdn, context.sender.Country)
		if !valid {
			msisdn, _ = audience.NormaliseE164(contact.Msisdn)
		}
		normalised[i] = msisdn
		identities = append(identities, msisdn)
	}
	suppressed, err := store.SuppressedSet(ctx, s.DB, identity, identities)
	if err != nil {
		return nil, 0, 0, err
	}

	// To the millisecond ClickHouse keeps, so the time a late outcome echoes
	// back is the row's own sort key.
	now := time.Now().UTC().Truncate(time.Millisecond)
	paused, err := s.emailPaused(ctx, identity, context.sender.Channel)
	if err != nil {
		return nil, 0, 0, err
	}
	frequencyCap := s.frequencyCapFor(ctx, identity, context.sender.Channel)
	entityRegistered := store.CachedEntityRegistered(ctx, s.DB, s.Hot, identity, context.sender.Country)
	plans := make([]sendPlan, 0, len(contacts))
	linkVerdicts := map[string]string{}
	var holdTotal int64
	// A campaign's {{link}} is decided on, priced and gated with a stand-in of
	// the finished link's exact length. The links themselves are made after the
	// gate, for the messages it let through: a number the gate refuses gets no
	// link, because nothing is sent to it.
	makesLinks := context.link != nil && UsesLink(context.template)
	linkFill := context.linkFill(s.LinkBaseURL)

	for i, contact := range contacts {
		msisdn := normalised[i]

		// Contacts this channel cannot reach are skipped outright, not recorded
		// as failures.
		//
		// A contact with no email address is not a failed Email delivery — they
		// were never in the audience. Recording them would charge nothing but
		// would wreck the two numbers the customer reads: a campaign to 40
		// reachable contacts out of 1,000 would report a 4% delivery rate, and
		// the message list would show phone numbers in the recipient column of
		// an email campaign. This matches the estimate they approved, which
		// counts the same set — see store.ReachableOnChannel.
		if !recipientAddressable(context.sender.Channel, msisdn, contactEmail(contact)) {
			continue
		}

		// A contact the template cannot be personalised for is SKIPPED: no
		// message, no charge, counted. Third gate, after addressability and
		// before the send gate — somebody already excluded for opting out must
		// not ALSO be counted as missing a first name, which would explain one
		// person twice in two different numbers.
		//
		// One walk over the WHOLE message, not just its body: an RCS template
		// leaves body null on purpose and keeps its words in a card, so reading
		// the body alone found no slots and skipped nobody on exactly the
		// channel where the carrier renders from what we pass.
		fields := audience.WithLink(contact.Fields, linkFill)
		message := renderMessage(context.template, context.body, fields,
			context.variableMapping)
		if len(message.missing) > 0 {
			context.skipped.add(message.missing)
			continue
		}
		body := message.body
		segments := billing.SegmentCount(body)
		cost := int64(segments) * context.rate.PerSegmentMinor

		email := contactEmail(contact)
		messageID := uuid.New()
		if context.messageID != uuid.Nil && len(contacts) == 1 {
			messageID = context.messageID
		}
		plan := sendPlan{
			messageID: messageID, msisdn: msisdn, email: email, body: body,
			cost: cost, segments: segments, message: message,
			fields: fields, person: linkKey(msisdn, contact),
		}
		if context.richFallback[contact.ID] {
			plan.fallbackReason = string(reasonRichUnsupported)
		}

		dndBlocked, dndUnavailable := s.dndStatus(ctx, context.sender.Channel, msisdn, context.template)
		// Once per distinct text on the page: the tenant, channel and country
		// are the page's, so the same text gets the same verdict, and a
		// campaign without personalisation repeats one text 500 times.
		unapproved, known := linkVerdicts[body]
		if !known {
			unapproved, err = s.unapprovedLink(ctx, identity, context.sender.Channel,
				context.sender.Country, body)
			if err != nil {
				return nil, 0, 0, err
			}
			if len(linkVerdicts) < 1024 {
				linkVerdicts[body] = unapproved
			}
		}
		gateErr := messaging.Check(messaging.GateInput{
			TenantStatus: context.tenantStatus, ChannelUnavailable: context.disposition != SendLive,
			SenderStatus: emailSenderStatus(context.sender), SendingPaused: paused,
			OnboardingIncomplete: whatsAppIncomplete(context.sender, context.disposition),
			EntityNotRegistered:  !entityRegistered,
			SenderID:             context.sender.ID.String(), TemplateStatus: context.templateStatus,
			TemplateSender: context.templateSender, Suppressed: suppressed[msisdn],
			// The carrier's own approval, which is separate from ours. Checked
			// per recipient like everything else in the gate, even though it is
			// identical across the page — the gate's whole value is that no
			// message skips a rule because it looked the same as its
			// neighbour's.
			CarrierTemplateStatus: s.carrierTemplateStatusFor(
				context.sender.Channel, context.rcsCarrier, context.template),
			// A campaign's body IS the template, personalised, so this passes by
			// construction — which is the point. The same rule applies to every
			// dispatch path, and a campaign that somehow sent text unrelated to
			// its own template would be refused here too.
			RegisteredTemplateRequired: RegisteredTemplateRequired(context.sender.Country),
			OutsidePromotionalWindow:   s.outsidePromotionalWindow(context.sender.Country, context.template),
			DNDBlocked:                 dndBlocked,
			DNDCheckUnavailable:        dndUnavailable,
			UnapprovedLink:             unapproved,
			TemplateBody:               templateBody(context.template),
			Body:                       body,
			// The dispatch invariant, and the last thing standing between an
			// unfilled {{token}} and a handset. The skip above already refused
			// this recipient, so in a working system it never fires — it reads
			// the rendered strings rather than that skip's own verdict, because
			// a bug in the fill is what it is here to catch.
			UnresolvedVariables: message.unresolved(),
			// Airtel's 30-character variable limit, refused here per
			// recipient rather than by a late webhook after the hold: one bad
			// column would otherwise burn a send and a refund per contact.
			CarrierVariableTooLong: carrierVariableTooLong(context.sender.Channel,
				context.rcsCarrier, context.template, message.variables),
			// The balance check uses the running total for this batch, so a
			// wallet that runs dry mid-page refuses the rest instead of going
			// negative.
			BalanceMinor: context.balance - holdTotal, CostMinor: cost,
			// Valid means addressable ON THIS CHANNEL. An Email send to a
			// contact with no email address is not a delivery failure to be
			// retried, it is a message that was never sendable — and charging
			// for it, or counting it against the delivery rate, would be wrong
			// in both directions.
			RecipientValid: recipientAddressable(context.sender.Channel, msisdn, email),
			// The brand the handset draws. Refused here rather than at the
			// carrier so a campaign with no identity to send under costs
			// nothing instead of taking and releasing a hold per recipient.
			RCSAgentRequired: context.sender.Channel == "RCS" && context.rcsCarrier != "",
			RCSAgentResolved: context.agentID != "",
		})
		if gateErr == nil {
			gateErr = s.overFrequencyCap(ctx, identity, frequencyCap,
				context.sender.Country, msisdn)
		}
		if gateErr != nil {
			plan.refusal = messaging.GateFailureCode(gateErr)
			plans = append(plans, plan)
			continue
		}
		holdTotal += cost
		plans = append(plans, plan)
	}

	if makesLinks {
		people := make([]string, 0, len(plans))
		for _, plan := range plans {
			if plan.refusal == "" {
				people = append(people, plan.person)
			}
		}
		links, err := s.sendLinks(ctx, identity, context.sender.Country,
			context.campaignID, context.link, people)
		if err != nil {
			return nil, 0, 0, err
		}
		for i := range plans {
			plan := &plans[i]
			if plan.refusal != "" {
				continue
			}
			link, made := links[plan.person]
			if !made {
				// Never sent without the link it was meant to carry.
				plan.refusal = unresolvedLink
				holdTotal -= plan.cost
				continue
			}
			plan.message = renderMessage(context.template, context.body,
				audience.WithLink(plan.fields, link), context.variableMapping)
			plan.body = plan.message.body
		}
	}

	// ONE wallet movement for the page. The per-message path took a row lock
	// per message, which serialised the entire campaign behind a single row —
	// the dominant cost at scale.
	//
	// The hold commits before the page's rows are written, so it is recorded
	// as pending in the same transaction, naming the messages it covers. A
	// crash or a failed write in between used to leave money held for
	// messages that did not exist, where no sweep would ever find it; now the
	// resumed campaign, or the reconciler's sweep, finds the pending hold and
	// releases whichever of its messages were never written.
	var holdID uuid.UUID
	if holdTotal > 0 {
		pending := store.PendingHold{CreatedAt: now}
		for _, plan := range plans {
			if plan.refusal == "" && plan.cost > 0 {
				pending.MessageIDs = append(pending.MessageIDs, plan.messageID)
				pending.Costs = append(pending.Costs, plan.cost)
			}
		}
		hold, err := store.HoldPage(ctx, s.DB, identity, store.LedgerEntry{
			Currency: context.rate.Currency, Type: "charge", AmountMinor: holdTotal,
			Description: fmt.Sprintf("%s hold (%d messages)", context.holdKind(), len(plans)),
			CampaignID:  context.campaignID,
			JourneyID:   context.journeyID, JourneyName: context.journeyName,
		}, pending)
		if err != nil {
			return nil, 0, 0, err
		}
		holdID = hold.ID
		// Live until this returns: by then its pending row is cleared, or
		// left for the sweep because this page failed.
		livePageHolds.Store(holdID, struct{}{})
		defer livePageHolds.Delete(holdID)
	}

	// Record everything as queued in one write, then submit.
	records := make([]store.MessageRecord, 0, len(plans))
	events := make([]store.MessageEvent, 0, len(plans))
	rollups := make([]store.RollupRow, 0, len(plans))
	submissions := make([]connector.Submission, 0, len(plans))
	var emails []string
	for _, plan := range plans {
		if plan.refusal == "" && plan.email != "" {
			emails = append(emails, plan.email)
		}
	}
	unsubscribe, err := s.unsubscribeTokens(ctx, identity, context.template, emails)
	if err != nil {
		return nil, 0, holdTotal, err
	}

	// Once per batch: every message in it shares a tenant, sender and template.
	entityID, dltTemplateID := s.dltIDs(ctx, identity, context.sender.Channel,
		context.sender.Country, context.template)
	for _, plan := range plans {
		state := messaging.StateQueued
		cost := plan.cost
		var errorCode *string
		if plan.refusal != "" {
			state = messaging.StateRejected
			cost = 0
			code := plan.refusal
			errorCode = &code
			failed++
		} else {
			submissions = append(submissions, connector.Submission{
				MessageID: plan.messageID.String(), Msisdn: plan.msisdn,
				TenantID: identity.TenantID.String(), CreatedAt: now,
				Sender:  context.sender.Header,
				Body:    plan.message.text(context.sender.Channel),
				Channel: context.sender.Channel, Country: context.sender.Country,
				Carrier:           context.carrier,
				Promotional:       context.template.DltCategory != nil && *context.template.DltCategory == "PROMOTIONAL",
				DLTEntityID:       entityID,
				DLTTemplateID:     dltTemplateID,
				CarrierTemplateID: context.carrierTemplateID(),
				AgentID:           context.agentID,
				// The SAME contact fields that personalised the body above.
				// The carrier holds the template and renders it from these, so
				// a campaign that personalises its body and sends the carrier
				// nothing would put "Hi Priya" in our log and "Hi " on the
				// handset.
				TemplateVariables: TemplateVariables(context.template, plan.message.variables),
			})
			if context.sender.Channel == "EMAIL" {
				s.emailSubmission(&submissions[len(submissions)-1], identity, context.sender,
					context.template, plan.email, plan.message.content, unsubscribe)
			}
		}
		record := store.MessageRecord{
			TenantID: identity.TenantID, ID: plan.messageID,
			Channel: context.recordedChannel(), Country: context.sender.Country,
			SenderHeader: context.sender.Header, TemplateID: &context.templateID,
			Msisdn: plan.msisdn, Email: plan.emailForChannel(context.sender.Channel),
			Status: string(state), ErrorCode: errorCode,
			FraudFlag: "none", Segments: uint8(plan.segments), CostMinor: cost,
			Currency: context.rate.Currency, CampaignID: context.campaignID,
			JourneyID: context.journeyID, JourneyName: context.journeyName,
			Carrier: context.carrier, RouteID: context.routeID,
			DeliveredChannel: carriedBy(context.sender.Channel, plan.refusal != ""),
			CreatedAt:        now, UpdatedAt: now, Version: 1,
			FallbackReason: plan.fallbackReason,
		}
		// A refused recipient was sent nothing, so there is no text to show.
		if plan.refusal == "" {
			record.RenderedText = storedText(plan.message.text(context.sender.Channel), false)
		}
		records = append(records, record)
		events = append(events, store.MessageEvent{
			TenantID: identity.TenantID, MessageID: plan.messageID,
			ToState: string(state), ErrorCode: errorCode, OccurredAt: now,
		})
		rollups = append(rollups, store.RollupRow{
			TenantID: identity.TenantID, Hour: now.Truncate(time.Hour),
			Channel: context.sender.Channel, Country: context.sender.Country,
			Status: string(state), MessageCount: 1,
			SegmentCount: uint64(plan.segments), CostMinor: cost,
			Currency: context.rate.Currency,
		})
	}

	if err := s.writeBatch(ctx, records, events, rollups); err != nil {
		return nil, failed, holdTotal, err
	}
	// The rows are in: the hold is now the messages' own, settled with each of
	// them. Left pending by a failure here, the sweep finds every message
	// written and releases nothing.
	if holdID != uuid.Nil {
		cleared, err := store.ClearPendingHold(ctx, s.DB, identity.TenantID, holdID)
		switch {
		case err != nil:
			// Still pending: the sweep finds every message written and
			// releases nothing.
			if s.Logger != nil {
				s.Logger.Warn("pending hold not cleared", "hold", holdID, "error", err)
			}
		case !cleared:
			// Resolved by someone else — the sweep, or another process
			// resuming this campaign — who released the messages it did not
			// find. Submitted now, they would go out free. Their queued rows
			// are expired later and refund nothing: the release is recorded.
			return nil, failed, 0, ErrPageHoldReleased
		}
	}

	if len(submissions) == 0 {
		return nil, failed, holdTotal, nil
	}

	refusedAtGate := failed
	return func(ctx contextT) (sent int, failed int, spent int64, err error) {
		failed = refusedAtGate

		receipts, err := s.carrierFor(context.sender.Channel).Submit(ctx, submissions)
		if err != nil {
			return 0, failed, holdTotal, fmt.Errorf("sending: submit batch: %w", err)
		}

		// Apply the receipts as a second batched write.
		byID := make(map[string]connector.Receipt, len(receipts))
		for _, receipt := range receipts {
			byID[receipt.MessageID] = receipt
		}

		records = records[:0]
		events = events[:0]
		rollups = rollups[:0]
		var releaseTotal int64
		var releases []store.HoldRelease
		settled := time.Now().UTC()

		for _, plan := range plans {
			if plan.refusal != "" {
				continue
			}
			receipt, found := byID[plan.messageID.String()]
			outcome := outcomeOf(receipt, found)
			if outcome.pending {
				// Still queued with its hold; the bind reports it later.
				continue
			}
			state, cost, carrierRef := outcome.state, plan.cost, outcome.ref
			errorCode, errorClass := outcome.codes()
			if outcome.release {
				// Nothing was delivered, so nothing is owed.
				cost = 0
				releaseTotal += plan.cost
				releases = append(releases, store.HoldRelease{TenantID: identity.TenantID,
					MessageID: plan.messageID, Currency: context.rate.Currency, AmountMinor: plan.cost,
					CampaignID: context.campaignID, JourneyID: context.journeyID,
					JourneyName: context.journeyName})
				failed++
			} else {
				sent++
			}

			records = append(records, store.MessageRecord{
				TenantID: identity.TenantID, ID: plan.messageID,
				Channel: context.recordedChannel(), Country: context.sender.Country,
				SenderHeader: context.sender.Header, TemplateID: &context.templateID,
				Msisdn: plan.msisdn, Email: plan.emailForChannel(context.sender.Channel),
				Status: string(state), ErrorCode: errorCode,
				ErrorClass: errorClass, FraudFlag: "none", Segments: uint8(plan.segments),
				CostMinor: cost, Currency: context.rate.Currency,
				CampaignID: context.campaignID, CarrierRef: carrierRef,
				JourneyID: context.journeyID, JourneyName: context.journeyName,
				Carrier: context.carrier, RouteID: context.routeID,
				DeliveredChannel: carriedBy(context.sender.Channel, false),
				CreatedAt:        now, SentAt: &settled, UpdatedAt: settled, Version: 2,
				RenderedText:   storedText(plan.message.text(context.sender.Channel), false),
				FallbackReason: plan.fallbackReason,
			})
			events = append(events, store.MessageEvent{
				TenantID: identity.TenantID, MessageID: plan.messageID,
				FromState: string(messaging.StateQueued), ToState: string(state),
				ErrorCode: errorCode, OccurredAt: settled,
			})
			rollups = append(rollups, store.RollupRow{
				TenantID: identity.TenantID, Hour: settled.Truncate(time.Hour),
				Channel: context.sender.Channel, Country: context.sender.Country,
				Status: string(state), MessageCount: 1,
				SegmentCount: uint64(plan.segments), CostMinor: cost,
				Currency: context.rate.Currency,
			})
		}

		// Released by message, once each: these outcomes are written after the
		// refund and without waiting, so a crash between the two leaves the
		// messages queued for the reconciler to expire — and its release of
		// the same messages then moves nothing.
		if releaseTotal > 0 {
			if _, err := store.ReleaseHolds(ctx, s.DB, releases, describeRelease(
				"Released hold for a message that was not sent",
				"Released holds for %d messages that were not sent")); err != nil {
				// The refund did not land, so the whole hold is still out of the wallet.
				return sent, failed, holdTotal, err
			}
		}

		if s.Writer == nil {
			return sent, failed, holdTotal - releaseTotal, s.writeBatch(ctx, records, events, rollups)
		}
		// With the shared writer, the page's outcomes are written while the next
		// page is prepared. Nothing waits on them: receipts for these messages
		// wait for their refs, and a crash before they land leaves the messages
		// queued, to expire with their holds released — the same as any page in
		// flight. Waiting cost a writer flush per page, a third of a campaign's
		// time against an operator answering in 30ms.
		s.writeOutcomesLater(records, events, rollups)
		return sent, failed, holdTotal - releaseTotal, nil
	}, failed, holdTotal, nil
}

// writeOutcomesLater writes a page's outcomes without the page waiting.
func (s *Service) writeOutcomesLater(records []store.MessageRecord,
	events []store.MessageEvent, rollups []store.RollupRow) {

	s.Writer.WriteLater(pageWrite(records, events, rollups), func(err error) {
		if s.Logger != nil {
			s.Logger.Error("page outcomes not written; those messages expire with their holds released",
				"count", len(records), "error", err)
		}
	})
}

// writeBatch performs the three ClickHouse writes for a page. Three round
// trips per 500 messages instead of six per message.
func (s *Service) writeBatch(ctx context.Context, records []store.MessageRecord,
	events []store.MessageEvent, rollups []store.RollupRow) error {

	return store.WriteMessages(ctx, s.Writer, s.ClickHouse, pageWrite(records, events, rollups))
}

// pageWrite is a page's rows as one write: every event carries its message's
// campaign — the campaign's live counts are summed from them — and every
// message an operator accepted carries its ref.
func pageWrite(records []store.MessageRecord, events []store.MessageEvent,
	rollups []store.RollupRow) store.MessageWrite {

	campaigns := make(map[uuid.UUID]*uuid.UUID, len(records))
	for _, record := range records {
		campaigns[record.ID] = record.CampaignID
	}
	for i := range events {
		if events[i].CampaignID == nil {
			events[i].CampaignID = campaigns[events[i].MessageID]
		}
	}
	return store.MessageWrite{Records: records, Events: events, Rollups: rollups, Refs: refsFor(records)}
}

// refsFor records the operator's id of every message an operator has just
// accepted, so its receipt can find it. Written in the same flush as the rows
// and after them: a receipt that finds its ref always finds the accepted row.
//
// A submitted message has a ref too when its send got no answer but Relay
// chose the id the carrier files it under (Jio, Vi, Google): the delivery
// webhook quotes that id, and without the ref it matched no message and the
// reconciler refunded a delivered message (audit of 21 Dec 2026, bug 1).
func refsFor(records []store.MessageRecord) []store.MessageRef {
	var refs []store.MessageRef
	for _, record := range records {
		status := messaging.State(record.Status)
		if (status != messaging.StateAccepted && status != messaging.StateSubmitted) || record.CarrierRef == nil ||
			*record.CarrierRef == "" || record.Carrier == "" {
			continue
		}
		refs = append(refs, store.MessageRef{
			Key:      store.RefKey(strings.ToUpper(record.Carrier), *record.CarrierRef),
			TenantID: record.TenantID, MessageID: record.ID, CreatedAt: record.CreatedAt,
			Record: &record,
		})
	}
	return refs
}

// batchContext is everything identical across a campaign's recipients,
// resolved once instead of per message.
type batchContext struct {
	sender store.SenderID
	// richFallback are the contacts on this (fallback) leg because their
	// handset could not render the primary's rich RCS content.
	richFallback map[uuid.UUID]bool
	// disposition is what the leg's channel does for this tenant; anything
	// but SendLive refuses the leg.
	disposition    Disposition
	templateID     uuid.UUID
	templateStatus string
	templateSender string
	// template carries the carrier's registration — its id and its separate
	// approval. Resolved once with everything else identical across recipients.
	template store.Template
	body     string
	// variableMapping joins a template's slots to the customer's own column
	// names. It belongs to the LIST, and the fan-out is handed a list id, which
	// is precisely why the skip has to live here: only the code that walks the
	// list can decide who it cannot personalise.
	variableMapping map[string]string
	// link is the campaign's tracked-link spec, nil when it makes no links. Set
	// on every leg of a campaign that has one, so the fallback leg makes or
	// finds the same person's link as the primary.
	link *store.LinkSpec
	// skipped accumulates who could not be personalised, across every page of
	// the fan-out. A pointer because batchContext is copied per page and the
	// campaign wants one total; nil on the single-send path, which has no list
	// to walk and refuses at the gate instead.
	skipped      *skipTally
	rate         store.PricingRate
	tenantStatus string
	balance      int64
	campaignID   *uuid.UUID
	// journeyID and journeyName tag a journey send step's messages. Nil on
	// every campaign leg: the two are never both set.
	journeyID   *uuid.UUID
	journeyName *string
	// messageID, when set, is the id a one-recipient page records its message
	// under: a journey step writes it down before sending, so a step cut short
	// can tell afterwards whether its message exists.
	messageID uuid.UUID
	// carrier and routeID are the path this campaign takes, resolved ONCE with
	// everything else that is identical across recipients. Empty when the
	// corridor has no active route, which is normal — Email and WhatsApp do not
	// go over a carrier at all.
	carrier string
	routeID *string

	// rcsCarrier is the gateway RCS has to itself, empty when there is none,
	// and agentID the brand this campaign's sender goes out under on it. Both
	// resolved once: a campaign has one sender, so every message in it carries
	// the same identity.
	rcsCarrier string
	agentID    string

	// campaignChannel is the campaign's OWN channel, which every row it writes
	// is filed under. It differs from sender.Channel only on the fallback leg:
	// a recipient carried by SMS in an RCS campaign is still that campaign's
	// message, and the row says so in `channel` while delivered_channel says
	// what actually carried it. Rollups stay on sender.Channel, because the
	// cost and segments belong to the leg that sent them.
	campaignChannel string
}

// holdKind names what a wallet hold was taken for.
//
// Not decoration. The wallet screen renders this description as the entry's own
// label whenever there is no journey name to link instead, so the hardcoded
// "Campaign hold" this replaces was a journey send telling the customer it was
// a campaign — a false sentence on the screen about their money, which is a
// different class of wrong from a missing id.
//
// journeyID and campaignID are never both set, so the branch is the whole
// question. A leg with neither is the single-send path, which does not take a
// page hold at all.
func (c batchContext) holdKind() string {
	if c.journeyID != nil {
		return "Journey"
	}
	return "Campaign"
}

// recordedChannel is the channel a message row is filed under.
func (c batchContext) recordedChannel() string {
	if c.campaignChannel != "" {
		return c.campaignChannel
	}
	return c.sender.Channel
}

// carriedBy is the delivered_channel a row records: the leg's own channel once
// the message is dispatched, and nothing for a refusal that never left.
func carriedBy(channel string, refused bool) *string {
	if refused {
		return nil
	}
	return &channel
}

// emailForChannel returns the address to record as the recipient, and only for
// channels that are addressed by one.
//
// Every other channel keeps this nil so the read side falls back to the msisdn:
// an SMS row carrying an email address would be a lie about where the message
// went, even when the contact happens to have both.
func (p sendPlan) emailForChannel(channel string) *string {
	if channel != "EMAIL" || p.email == "" {
		return nil
	}
	return &p.email
}

// recipientAddressable reports whether a contact carries the identity this
// channel is addressed by. Email needs an address; every other channel needs a
// number.
func recipientAddressable(channel, msisdn, email string) bool {
	if channel == "EMAIL" {
		return email != ""
	}
	return msisdn != ""
}

// contactEmail flattens the optional address to a plain string, so the
// addressability checks above read the same for both identity kinds.
func contactEmail(contact store.Contact) string {
	if contact.Email == nil {
		return ""
	}
	return *contact.Email
}

// carrierTemplateID is the id the carrier issued for this campaign's template,
// empty when it has none.
func (c batchContext) carrierTemplateID() string {
	if c.template.CarrierTemplateID == nil {
		return ""
	}
	return *c.template.CarrierTemplateID
}

// skipTally counts the contacts a campaign could not personalise, and why.
//
// "12 skipped" is a fact; "12 have no first name" is an instruction — so the
// names are kept, not just the number. A contact missing two slots counts once
// in Total and once under each name, because Total counts people and the names
// explain them.
type skipTally struct {
	Total  int
	ByName map[string]int
}

func (t *skipTally) add(missing []string) {
	if t == nil {
		return
	}
	t.Total++
	if t.ByName == nil {
		t.ByName = map[string]int{}
	}
	for _, slot := range missing {
		t.ByName[slot]++
	}
}

// recordUnrenderable records the recipients whose handset cannot render the
// primary's rich RCS content and whom no fallback carries: failed with
// rich_content_unsupported, never dispatched, never charged.
func (s *Service) recordUnrenderable(ctx context.Context, identity store.Identity,
	context batchContext, contacts []store.Contact) (int, error) {

	if len(contacts) == 0 {
		return 0, nil
	}
	now := time.Now().UTC()
	code, class := string(reasonRichUnsupported), string(messaging.ErrorUnreachable)
	state := string(messaging.StateUndelivered)
	records := make([]store.MessageRecord, 0, len(contacts))
	events := make([]store.MessageEvent, 0, len(contacts))
	rollups := make([]store.RollupRow, 0, len(contacts))
	for _, contact := range contacts {
		msisdn, valid := audience.NormaliseMsisdn(contact.Msisdn, context.sender.Country)
		if !valid {
			msisdn, _ = audience.NormaliseE164(contact.Msisdn)
		}
		id := uuid.New()
		records = append(records, store.MessageRecord{
			TenantID: identity.TenantID, ID: id, Channel: context.recordedChannel(),
			Country: context.sender.Country, SenderHeader: context.sender.Header,
			TemplateID: &context.templateID, Msisdn: msisdn, Status: state,
			ErrorCode: &code, ErrorClass: &class, FraudFlag: "none",
			Currency: context.rate.Currency, CampaignID: context.campaignID,
			JourneyID: context.journeyID, JourneyName: context.journeyName,
			Carrier: context.carrier, RouteID: context.routeID,
			CreatedAt: now, UpdatedAt: now, Version: 1,
		})
		events = append(events, store.MessageEvent{TenantID: identity.TenantID, MessageID: id,
			ToState: state, ErrorCode: &code, OccurredAt: now})
		rollups = append(rollups, store.RollupRow{TenantID: identity.TenantID,
			Hour: now.Truncate(time.Hour), Channel: context.sender.Channel,
			Country: context.sender.Country, Status: state, MessageCount: 1,
			Currency: context.rate.Currency})
	}
	return len(contacts), s.writeBatch(ctx, records, events, rollups)
}
