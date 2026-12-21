package sending

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/domain/audience"
	"github.com/saeedafri/sms-be/internal/domain/billing"
	"github.com/saeedafri/sms-be/internal/store"
)

// CampaignEstimate is what the wizard shows before a user commits. It is a
// range rather than a single number because per-contact personalisation can
// change the segment count: a template with a {{name}} in it costs one segment
// for "Sam" and two for a longer name that tips it past the boundary.
type CampaignEstimate struct {
	Recipients            int
	SegmentsPerMessageMin int
	SegmentsPerMessageMax int
	CostMinorMin          int64
	CostMinorMax          int64
	Currency              string
	// VariableSkipped counts the reachable contacts this template cannot be
	// personalised for, and VariableSkippedByName says which slot each was
	// missing. Recipients and both costs are already REDUCED by it: quoting for
	// somebody who is never sent to is the same defect as sending them a hole
	// in a sentence, seen from the billing side.
	//
	// Counted only when there is a list to walk. A body with no slots skips
	// nobody, which is the common case and costs nothing to answer.
	VariableSkipped       int
	VariableSkippedByName map[string]int

	// FallbackEligible is how many of the audience COULD be carried by the
	// fallback: one is configured, and they are addressable and consented on
	// its channel. A capacity, not a prediction — contrast FallbackForced.
	FallbackEligible int

	// FallbackForced is how many of Recipients will CERTAINLY be carried by the
	// fallback leg: the primary could not reach them or could not be filled for
	// them, and the fallback can. Distinct from how many COULD land there,
	// which is a capacity rather than a prediction.
	//
	// They are priced at the FALLBACK rate at both ends of the range. Once a
	// recipient is known to route through the second leg, the cheap end of the
	// primary's price is no longer reachable for them, and averaging the two
	// would quote a number no recipient will actually cost.
	FallbackForced int

	// SuppressedExcluded is how many of the list's otherwise-reachable contacts
	// have opted out of being contacted. Recipients is already reduced by it,
	// the same way it is reduced by VariableSkipped — this is the sentence that
	// explains the drop, without which a smaller number than the file the
	// customer just uploaded reads as a fault in the estimate.
	SuppressedExcluded int
}

// EstimateCampaign prices a campaign against its real audience.
//
// The estimate is stored on the campaign at creation and never recomputed,
// because the user approved a specific number: a rate change afterwards must
// not silently rewrite what they agreed to.
// ErrNoRate means this corridor has no price yet. It is a configuration gap,
// not a fault, and the API answers it with a sentence the customer can act on.
var ErrNoRate = errors.New("sending: no rate for corridor")

// ErrNoFallbackRate is ErrNoRate for the fallback leg, told apart so the
// sentence can name the leg to go and price. A fallback with no rate is caught
// here, at estimate time, rather than discovered when the campaign launches
// and the second leg cannot be resolved.
var ErrNoFallbackRate = fmt.Errorf("%w (fallback leg)", ErrNoRate)

// FallbackEstimate is a campaign's second leg as the wizard describes it,
// before any campaign row exists to read it from.
type FallbackEstimate struct {
	Channel  string
	Template store.Template
}

// The template is passed whole rather than as its body, because an RCS
// template has no body: its words live in a card, and an estimate reading
// template.Body alone saw an empty string, found no slots in it and reported
// that nobody would be skipped — on the one channel where the carrier renders
// from the values we pass.
//
// sendingAt is when the campaign will actually go out: its scheduled time, or
// now for one being sent immediately. It exists for the daily ceiling below —
// quoting a campaign scheduled for next week against THIS afternoon's spent
// allowance would clip it to nothing for a day it is not going to run on.
func (s *Service) EstimateCampaign(ctx context.Context, identity store.Identity,
	listID *uuid.UUID, country, channel string, template store.Template,
	fallback *FallbackEstimate, link *store.LinkSpec, sendingAt time.Time) (CampaignEstimate, error) {

	// {{link}} counted as a finished link, which has a fixed length, when the
	// campaign makes links; left unresolved, and so skipped by name, when not.
	linkFill := ""
	if link != nil {
		linkFill = linkStandIn(s.LinkBaseURL)
	}

	category := ""
	if template.Category != nil {
		category = *template.Category
	}
	rate, err := store.FindPricingRate(ctx, s.DB, identity.TenantID, country, channel, category)
	if err != nil {
		// Wrapped so the caller can tell "we have no price for this corridor"
		// — a real, explainable answer — from a database failure. It used to
		// collapse both into one opaque error that the API turned into a 500,
		// so an unpriced corridor read to the customer as "something broke".
		return CampaignEstimate{}, fmt.Errorf("%w: %s/%s", ErrNoRate, country, channel)
	}

	fallbackRate := rate
	if fallback != nil {
		fallbackCategory := ""
		if fallback.Template.Category != nil {
			fallbackCategory = *fallback.Template.Category
		}
		fallbackRate, err = store.FindPricingRate(ctx, s.DB, identity.TenantID,
			country, fallback.Channel, fallbackCategory)
		if err != nil {
			return CampaignEstimate{}, fmt.Errorf("%w: %s/%s", ErrNoFallbackRate, country, fallback.Channel)
		}
	}

	// The audience is the PRIMARY channel's. A fallback rescues people already
	// in it; it never adds anyone, so it never widens this count.
	total, err := store.ReachableOnChannel(ctx, s.DB, identity, listID, channel)
	if err != nil {
		return CampaignEstimate{}, err
	}
	// Already excluded from total above — counted here only so the screen can
	// say why. Suppression overrides consent wherever the two disagree: an
	// opt-in is usually older than the STOP that followed it.
	suppressed, err := store.SuppressedOnChannel(ctx, s.DB, identity, listID, channel)
	if err != nil {
		return CampaignEstimate{}, err
	}

	// Who each leg actually carries, by the same rule the fan-out assigns by,
	// walking the same list. A count that disagreed with the send would be
	// worse than none, because it would be believed.
	split, err := s.splitAudience(ctx, identity, listID, channel, template, fallback, linkFill, total)
	if err != nil {
		return CampaignEstimate{}, err
	}

	// The daily ceiling, applied to the QUOTE and not only to the send.
	//
	// A customer who approves a hundred thousand and is handed seventy has been
	// told one number and given another. Clipping here means the number they
	// approve IS the number that goes out, so the campaign's recipient count,
	// its delivery rate and its invoice all agree about it afterwards — and no
	// money is ever held for a recipient the ceiling was always going to keep.
	allowance, err := store.ReadSendAllowance(ctx, s.DB, identity, sendingAt)
	if err != nil {
		return CampaignEstimate{}, err
	}
	// The share of this send the tenant may have, applied before the day's
	// ceiling: a send is first cut to its percentage, and whatever survives
	// still has to fit inside what is left of the day.
	if allowance.ShareCapped() {
		total := split.primary + split.fallbackForced
		exempt, err := store.CountAlwaysSendOnChannel(ctx, s.DB, identity, listID, channel)
		if err != nil {
			return CampaignEstimate{}, err
		}
		// Rounded up, and never below the contacts no cap may withhold — a send
		// whose exempt outnumber its share is quoted at the exempt count,
		// because that is what will actually go out.
		allowed := max((total*allowance.Share()+99)/100, exempt)
		split.primary, split.fallbackForced = clipToRoom(split.primary, split.fallbackForced,
			min(allowed, total))
	}
	if allowance.Capped() {
		split.primary, split.fallbackForced = clipToRoom(split.primary, split.fallbackForced,
			allowance.Room(split.primary+split.fallbackForced))
	}

	// The range, not a guess at one. This used to add 1 to the written count
	// when the body contained "{{" — right often enough to look correct, and
	// wrong twice over: the written count charges for braces no handset ever
	// sees, and a body forty septets under the boundary with three long
	// variables tips by two segments rather than one.
	minSegments, maxSegments := billing.SegmentBounds(withLinkFilled(templateText(template), linkFill))
	costMin := int64(split.primary) * int64(minSegments) * rate.PerSegmentMinor
	costMax := int64(split.primary) * int64(maxSegments) * rate.PerSegmentMinor

	if split.fallbackForced > 0 && fallback != nil {
		// Priced at the fallback's rate at BOTH ends. These recipients are not
		// "maybe cheaper on the primary" — the primary cannot carry them, so
		// the primary's price is not reachable for them at either end of the
		// range.
		fallbackMin, fallbackMax := billing.SegmentBounds(withLinkFilled(templateText(fallback.Template), linkFill))
		costMin += int64(split.fallbackForced) * int64(fallbackMin) * fallbackRate.PerSegmentMinor
		costMax += int64(split.fallbackForced) * int64(fallbackMax) * fallbackRate.PerSegmentMinor
		// The quoted per-message range has to span both legs, or the screen
		// shows a segment range no fallback recipient falls inside.
		minSegments = min(minSegments, fallbackMin)
		maxSegments = max(maxSegments, fallbackMax)
	}

	return CampaignEstimate{
		SuppressedExcluded:    suppressed,
		VariableSkipped:       split.skipped,
		VariableSkippedByName: split.byName,
		FallbackForced:        split.fallbackForced,
		FallbackEligible:      split.fallbackEligible,
		Recipients:            split.primary + split.fallbackForced,
		SegmentsPerMessageMin: minSegments,
		SegmentsPerMessageMax: maxSegments,
		CostMinorMin:          costMin,
		CostMinorMax:          costMax,
		Currency:              rate.Currency,
	}, nil
}

// LaunchCampaign fans a campaign out to its list, one page at a time.
//
// Every recipient still passes the SAME gate with the same rules as a single
// API send — the batching changes how many round trips that costs, never what
// is checked. A campaign path that relaxed the rules is how a suppressed
// contact eventually gets messaged.
func (s *Service) LaunchCampaign(ctx context.Context, identity store.Identity,
	campaign store.Campaign) (sent int, failed int, err error) {

	// Everything identical across recipients is resolved ONCE per leg. Doing it
	// per message cost eight Postgres round trips per recipient and capped
	// throughput at roughly 68 messages/second on this machine.
	tenantStatus, err := store.TenantStatus(ctx, s.DB, identity)
	if err != nil {
		return 0, 0, err
	}
	// Resumed after the process running it died. The page it died on may have
	// taken its hold and never written its rows; that page is read again below
	// and held for again, so its first hold comes back first — before the
	// balance is read, or a tight wallet would refuse recipients it can afford.
	if campaign.Status == "sending" {
		if err := s.releaseCampaignHolds(ctx, identity, campaign.ID); err != nil {
			return 0, 0, err
		}
	}
	balances, err := store.ListWalletBalances(ctx, s.DB, identity)
	if err != nil {
		return 0, 0, err
	}
	// ONE running balance per currency, shared by both legs. Handing each leg
	// its own copy of the snapshot let a two-leg campaign pass its own guard
	// twice over — each leg believing it had the whole wallet — and the ledger
	// then refused a hold part-way, which aborted the campaign instead of
	// refusing the recipients it could not afford, one by one, at cost 0.
	wallet := map[string]int64{}
	for _, entry := range balances {
		wallet[entry.Currency] = entry.BalanceMinor
	}

	// The daily ceiling, read once and spent down page by page like the wallet
	// above it. The estimate this campaign was approved at was already clipped
	// to it, so in the ordinary case the list runs out before the ceiling does
	// and this changes nothing. It bites when the allowance moved in between —
	// a second campaign ran, or this one was scheduled days ago.
	allowance, err := store.ReadSendAllowance(ctx, s.DB, identity, s.now())
	if err != nil {
		return 0, 0, err
	}

	// The list's own columns, joined to the template's slots. Absent for a
	// campaign with no list, and an empty mapping is fine: a file whose headers
	// already match a template's slots resolves without one. Shared by both
	// legs — it is a fact about the spreadsheet, not about a channel.
	mapping := map[string]string{}
	if campaign.ListID != nil {
		loaded, err := store.ListVariableMapping(ctx, s.DB, identity, *campaign.ListID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return 0, 0, err
		}
		if loaded != nil {
			mapping = loaded
		}
	}

	// Whatever the estimate said would be skipped must ACTUALLY be skipped
	// here, not merely counted there. One tally across both legs and every
	// page: a contact is skipped once, for the whole campaign, not once per
	// leg that could not carry them.
	skipped := &skipTally{}
	campaignID := campaign.ID

	batch, err := s.resolveLeg(ctx, identity, &campaignID, campaign.SenderID,
		campaign.TemplateID, tenantStatus, mapping, skipped)
	if err != nil {
		return 0, 0, err
	}
	batch.link = campaign.Link

	// The second leg, for the recipients the primary cannot serve. Nil for a
	// campaign that has none, which is the common case and costs nothing.
	var fallback *batchContext
	if _, fallbackSender, fallbackTemplate, ok := fallbackLeg(campaign); ok {
		leg, err := s.resolveLeg(ctx, identity, &campaignID, fallbackSender,
			fallbackTemplate, tenantStatus, mapping, skipped)
		if err != nil {
			return 0, 0, err
		}
		// Filed under the campaign's own channel; what carried it is recorded
		// separately as delivered_channel.
		leg.campaignChannel = batch.sender.Channel
		leg.link = campaign.Link
		fallback = &leg
	}

	if err := store.MarkCampaignSending(ctx, s.DB, identity, campaign.ID); err != nil {
		return 0, 0, err
	}
	s.campaignStatusChanged(ctx, identity, campaign.ID)

	// From here on the campaign is 'sending', and every early return below has
	// to move it off that status. Without this, one failed page — a contact
	// query that errors, a ClickHouse blip — left the campaign sending forever
	// with nothing running to finish it, and the customer saw a send that never
	// ended. The status matches what actually left: some messages out is a send
	// that happened, none out is one that did not.
	//
	// WithoutCancel because the common cause of the early return is the request
	// context going away, and the landing write must still happen.
	// halted is set when the loop stopped because someone hit the brake. The
	// landing writes below must then leave the status alone: a campaign that
	// was paused and is overwritten with 'sent' has had its brake silently
	// undone, and one overwritten with 'failed' is reported as broken when it
	// was stopped on purpose.
	halted := false

	// What the daily ceiling took off the page in hand, carried to the usage
	// write at the end of the page and reset there.
	withheld := 0

	defer func() {
		if err == nil || halted {
			return
		}
		status := "sent"
		if sent == 0 {
			status = "failed"
		}
		if landErr := store.SetCampaignStatus(context.WithoutCancel(ctx), s.DB,
			identity, campaign.ID, status); landErr != nil && s.Logger != nil {
			s.Logger.Warn("campaign left sending", "campaign", campaign.ID, "error", landErr)
		}
		s.campaignStatusChanged(context.WithoutCancel(ctx), identity, campaign.ID)
	}()

	// Pages sent in the background. Before any exit — the landing above
	// included, which runs after this — every one of them is waited for and
	// counted.
	inflight := newPagePipeline(pagesInFlight, func() {
		s.campaignProgressed(context.WithoutCancel(ctx), identity, &campaignID)
	})
	defer func() {
		pipedSent, pipedFailed, pipedErr := inflight.drain()
		sent += pipedSent
		failed += pipedFailed
		if err == nil && !halted {
			err = pipedErr
		}
	}()

	// Paged so a million-contact list never has to fit in memory at once, and
	// resumed from where a pause stopped rather than from the top.
	cursor := campaign.DispatchCursor
	// A campaign that is already 'sending' is being resumed after the process
	// running it died. The cursor is saved after each page, so the page that
	// was in flight is read again — and some of it may already have gone out.
	// Its recipients who have a message are skipped: a crash may leave someone
	// unsent (their hold expires back), never sent twice.
	resumedAfterCrash := campaign.Status == "sending"
	// Recipients still owed to this instalment. Unused for an ordinary campaign.
	dripLeft := 0
	if campaign.Dripping() {
		dripLeft = *campaign.DripBatchSize
	}
	for {
		// The brake, checked between pages.
		//
		// Fan-out is a loop inside a request, so the only thing that can stop
		// it is another request changing the row underneath it. One indexed
		// read per five hundred recipients is what "no further recipient is
		// dispatched" costs. A page already handed to a carrier cannot be
		// recalled and is not meant to be — the invariant is that nothing NEW
		// leaves after the halt commits.
		// The process is shutting down. The campaign stays 'sending' with its
		// cursor here, and the next process resumes it.
		if stopRequested(ctx) {
			halted = true
			return sent, failed, store.SaveDispatchCursor(context.WithoutCancel(ctx), s.DB,
				identity, campaign.ID, cursor)
		}
		status, statusErr := store.CampaignStatus(ctx, s.DB, identity, campaign.ID)
		if statusErr != nil {
			return sent, failed, statusErr
		}
		if status == "paused" || status == "cancelled" {
			halted = true
			// Where to resume from. Written even on cancel: it costs nothing
			// and it is the record of how far the campaign actually got.
			if saveErr := store.SaveDispatchCursor(context.WithoutCancel(ctx), s.DB,
				identity, campaign.ID, cursor); saveErr != nil && s.Logger != nil {
				s.Logger.Warn("campaign halted without recording its cursor",
					"campaign", campaign.ID, "error", saveErr)
			}
			return sent, failed, nil
		}

		// The audience spans BOTH legs' channels. Walking only the primary's is
		// what made a fallback decorative: the people it exists to reach were
		// never paged in.
		// The audience is the PRIMARY channel's. The fallback rescues people
		// already in it and never adds anyone: paging the union of both
		// channels sent the SMS fallback to people who had consented to SMS
		// and never to this campaign's RCS.
		pageSize := batchSize
		if campaign.Dripping() && dripLeft < pageSize {
			pageSize = dripLeft
		}
		contacts, next, err := store.ListContactsAfter(ctx, s.DB, identity,
			campaign.ListID, cursor, pageSize, batch.sender.Channel)
		if err != nil {
			return sent, failed, err
		}
		// What this page took off the instalment, counted before any cap clips
		// it: the instalment is a slice of the LIST, so a recipient the cap
		// withheld still used up their place in it.
		dripLeft -= len(contacts)
		if resumedAfterCrash {
			resumedAfterCrash = false
			if contacts, err = s.notYetMessaged(ctx, identity, campaign, batch.sender.Country, contacts); err != nil {
				return sent, failed, err
			}
		}

		// The ceiling, applied before anyone is priced or held for. A withheld
		// recipient gets no message row, no wallet hold and no error code —
		// they are simply not dispatched, the same non-event as a contact this
		// channel cannot address.
		//
		// withheld counts only what was clipped off a page we had already read.
		// When the ceiling stops the loop outright the untouched tail is not
		// counted, because counting it would mean walking the rest of the list
		// to learn a number nothing depends on.
		// The share, applied per page. Exempt contacts are carried whatever the
		// cap says; the rest fill the remaining room least-recently-carried
		// first, so a repeated send reaches different people rather than
		// cutting the same tail of the list every time.
		var carried, cutFromPage []store.Contact
		if allowance.ShareCapped() {
			var cut []store.Contact
			contacts, cut = chooseUnderCap(contacts, allowance.Share())
			withheld += len(cut)
			carried = contacts
			cutFromPage = append(cutFromPage, cut...)
		}

		if allowance.Capped() {
			room := allowance.Room(len(contacts))
			if room <= 0 {
				// The day's ceiling is spent. Everyone left on this page is
				// withheld and recorded as such; the untouched tail beyond it
				// is not, which is the documented limit of this figure.
				cutFromPage = append(cutFromPage, contacts...)
				withheld += len(contacts)
				recordWithheld(ctx, s, identity, campaign.ID, cutFromPage)
				break
			}
			if room < len(contacts) {
				cutFromPage = append(cutFromPage, contacts[room:]...)
				withheld += len(contacts) - room
				contacts = contacts[:room]
				carried = contacts
			}
		}

		// WHO was withheld, not just how many. A withheld contact has no
		// message row by design, so this table is the only place the question
		// "did this particular number get it" can be answered from.
		if len(cutFromPage) > 0 {
			ids := make([]uuid.UUID, 0, len(cutFromPage))
			for _, contact := range cutFromPage {
				ids = append(ids, contact.ID)
			}
			if err := store.RecordWithheldContacts(ctx, s.DB, identity,
				campaign.ID, ids); err != nil {
				return sent, failed, err
			}
		}

		legs := s.assignLegs(ctx, batch, fallback, contacts)
		forPrimary, forFallback := legs.primary, legs.fallback
		unrenderable, err := s.recordUnrenderable(ctx, identity, batch, legs.unrenderable)
		failed += unrenderable
		if err != nil {
			return sent, failed, err
		}
		// Each leg reads the SHARED balance and spends it down by what it
		// actually took, so a wallet that runs dry refuses the rest of the
		// campaign recipient by recipient instead of overdrawing.
		// Without a send cap or a drip the page goes out while the next is
		// prepared: its money is held and its rows written before it is handed
		// over, so all that overlaps is the wait on the operator. A capped or
		// dripped send needs each page's exact count before the next is cut.
		if !allowance.ShareCapped() && !allowance.Capped() && !campaign.Dripping() {
			for currency, back := range inflight.released() {
				wallet[currency] += back
			}
			if err := inflight.failure(); err != nil {
				return sent, failed, err
			}
			batch.balance = wallet[batch.rate.Currency]
			pageFailed, held, err := inflight.send(ctx, s, identity, batch, forPrimary)
			failed += pageFailed
			wallet[batch.rate.Currency] -= held
			if err != nil {
				return sent, failed, err
			}
			if fallback != nil && len(forFallback) > 0 {
				fallback.balance = wallet[fallback.rate.Currency]
				fallback.richFallback = legs.richFallback
				legFailed, legHeld, legErr := inflight.send(ctx, s, identity, *fallback, forFallback)
				failed += legFailed
				wallet[fallback.rate.Currency] -= legHeld
				if legErr != nil {
					return sent, failed, legErr
				}
			}
			if next == "" {
				break
			}
			cursor = next
			if saveErr := store.SaveDispatchCursor(ctx, s.DB, identity,
				campaign.ID, cursor); saveErr != nil {
				return sent, failed, saveErr
			}
			continue
		}

		batch.balance = wallet[batch.rate.Currency]
		fallbackSent := 0
		pageSent, pageFailed, pageSpent, err := s.SendBatch(ctx, identity, batch, forPrimary)
		sent += pageSent
		failed += pageFailed
		wallet[batch.rate.Currency] -= pageSpent
		if err != nil {
			return sent, failed, err
		}
		if fallback != nil && len(forFallback) > 0 {
			fallback.balance = wallet[fallback.rate.Currency]
			fallback.richFallback = legs.richFallback
			legSent, legFailed, legSpent, legErr := s.SendBatch(ctx, identity, *fallback, forFallback)
			fallbackSent = legSent
			sent += legSent
			failed += legFailed
			wallet[fallback.rate.Currency] -= legSpent
			if legErr != nil {
				return sent, failed, legErr
			}
		}
		// The page's rows now exist, so the queued and sent counts moved. Coalesced
		// by the notifier: this fires once per page, not once per message.
		s.campaignProgressed(ctx, identity, &campaignID)
		// Who this capped send SELECTED, so the next one starts with them at the
		// back of the queue. Selected rather than delivered on purpose: a contact
		// the gate then refuses still had their turn, and counting it otherwise
		// would hand them the front of the queue forever.
		if allowance.ShareCapped() && len(carried) > 0 {
			ids := make([]uuid.UUID, 0, len(carried))
			for _, contact := range carried {
				ids = append(ids, contact.ID)
			}
			if err := store.MarkCarriedUnderCap(ctx, s.DB, identity, ids, s.now()); err != nil {
				return sent, failed, err
			}
		}
		if allowance.ShareCapped() && !allowance.Capped() && withheld > 0 {
			if err := store.RecordSendUsage(ctx, s.DB, identity, allowance.Day,
				pageSent+fallbackSent, withheld); err != nil {
				return sent, failed, err
			}
			withheld = 0
		}
		if allowance.Capped() {
			allowance.Spend(pageSent + fallbackSent)
			if err := store.RecordSendUsage(ctx, s.DB, identity, allowance.Day,
				pageSent+fallbackSent, withheld); err != nil {
				return sent, failed, err
			}
			withheld = 0
		}
		if next == "" {
			break
		}
		cursor = next
		// The instalment is out. Park the campaign until the next one is due; the
		// scheduler that launches any scheduled campaign picks it up, and the
		// cursor above is where it resumes. Conditional on it still sending, so a
		// pause or cancel that landed during the instalment stands.
		if campaign.Dripping() && dripLeft <= 0 {
			wait := time.Duration(*campaign.DripIntervalMinutes) * time.Minute
			parked, parkErr := store.ParkDripCampaign(ctx, s.DB, identity, campaign.ID,
				cursor, s.now().Add(wait))
			if parkErr != nil {
				return sent, failed, parkErr
			}
			halted = !parked
			if halted {
				// Paused or cancelled while the instalment was going out. The
				// cursor still has to be kept, or a resume would send it again.
				if saveErr := store.SaveDispatchCursor(context.WithoutCancel(ctx), s.DB,
					identity, campaign.ID, cursor); saveErr != nil {
					return sent, failed, saveErr
				}
			}
			s.campaignStatusChanged(ctx, identity, campaign.ID)
			return sent, failed, nil
		}
		// Persisted per page rather than only at a halt, so a campaign that
		// dies mid-fan-out — a crash, a ClickHouse blip — resumes from the last
		// page it finished instead of re-sending everyone before it.
		if saveErr := store.SaveDispatchCursor(ctx, s.DB, identity,
			campaign.ID, cursor); saveErr != nil {
			return sent, failed, saveErr
		}
	}

	pipedSent, pipedFailed, pipedErr := inflight.drain()
	sent += pipedSent
	failed += pipedFailed
	if pipedErr != nil {
		return sent, failed, pipedErr
	}
	status := "sent"
	if sent == 0 && failed > 0 {
		status = "failed"
	}
	if err := store.SetCampaignStatus(ctx, s.DB, identity, campaign.ID, status); err != nil {
		return sent, failed, err
	}
	s.campaignStatusChanged(ctx, identity, campaign.ID)
	return sent, failed, nil
}

// pagesInFlight is how many of one campaign's pages may be with the operator
// at once. Two hides the wait on the operator behind preparing the next page;
// more would only queue behind the same binds.
const pagesInFlight = 2

// pagePipeline sends a campaign's prepared pages in the background, a few at
// a time, and keeps their counts until the campaign collects them.
type pagePipeline struct {
	slots      chan struct{}
	wg         sync.WaitGroup
	progressed func()

	mu           sync.Mutex
	sent, failed int
	back         map[string]int64 // held but not spent, by currency
	err          error
}

func newPagePipeline(depth int, progressed func()) *pagePipeline {
	return &pagePipeline{slots: make(chan struct{}, depth), progressed: progressed}
}

// send prepares a page — gate, hold, queued rows — and hands it to the
// operator in the background. It returns the page's refusals when nothing
// passed the gate, and the money it held.
func (p *pagePipeline) send(ctx context.Context, s *Service, identity store.Identity,
	batch batchContext, contacts []store.Contact) (failed int, held int64, err error) {

	dispatch, failed, held, err := s.prepareBatch(ctx, identity, batch, contacts)
	if err != nil || dispatch == nil {
		return failed, held, err
	}
	p.slots <- struct{}{}
	p.wg.Add(1)
	currency := batch.rate.Currency
	go func() {
		defer p.wg.Done()
		defer func() { <-p.slots }()
		pageSent, pageFailed, spent, pageErr := dispatch(ctx)
		p.mu.Lock()
		p.sent += pageSent
		p.failed += pageFailed
		if p.back == nil {
			p.back = map[string]int64{}
		}
		p.back[currency] += held - spent
		if pageErr != nil && p.err == nil {
			p.err = pageErr
		}
		p.mu.Unlock()
		p.progressed()
	}()
	return 0, held, nil
}

// released hands back what finished pages held and did not spend.
func (p *pagePipeline) released() map[string]int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	back := p.back
	p.back = nil
	return back
}

func (p *pagePipeline) failure() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

// drain waits for every page and returns what they sent and failed since the
// last drain.
func (p *pagePipeline) drain() (sent, failed int, err error) {
	p.wg.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	sent, failed, err = p.sent, p.failed, p.err
	p.sent, p.failed, p.err = 0, 0, nil
	return sent, failed, err
}

// notYetMessaged drops the contacts the campaign has already sent to.
func (s *Service) notYetMessaged(ctx context.Context, identity store.Identity,
	campaign store.Campaign, country string, contacts []store.Contact) ([]store.Contact, error) {

	since := time.Time{}
	if campaign.SendStartedAt != nil {
		since = *campaign.SendStartedAt
	}
	recipients := make([]string, 0, 2*len(contacts))
	for _, contact := range contacts {
		recipients = append(recipients, recipientOf(contact, country)...)
	}
	messaged, err := store.AlreadyMessaged(ctx, s.ClickHouse, identity.TenantID, campaign.ID, since, recipients)
	if err != nil {
		return nil, err
	}
	kept := contacts[:0:0]
	for _, contact := range contacts {
		sent := false
		for _, recipient := range recipientOf(contact, country) {
			sent = sent || messaged[recipient]
		}
		if !sent {
			kept = append(kept, contact)
		}
	}
	return kept, nil
}

// recipientOf is what a contact's message row records them as: the number as
// the send path normalises it, and the address.
func recipientOf(contact store.Contact, country string) []string {
	msisdn, valid := audience.NormaliseMsisdn(contact.Msisdn, country)
	if !valid {
		msisdn, _ = audience.NormaliseE164(contact.Msisdn)
	}
	out := []string{msisdn}
	if contact.Email != nil && *contact.Email != "" {
		out = append(out, *contact.Email)
	}
	return out
}

// recordWithheld writes down a page's withheld contacts on the path that
// breaks out of the loop, where the ordinary write below is not reached. A
// failure to record is logged rather than returned: the send itself is correct,
// and losing the audit line must not turn a finished campaign into an error.
func recordWithheld(ctx context.Context, s *Service, identity store.Identity,
	campaignID uuid.UUID, cut []store.Contact) {

	if len(cut) == 0 {
		return
	}
	ids := make([]uuid.UUID, 0, len(cut))
	for _, contact := range cut {
		ids = append(ids, contact.ID)
	}
	if err := store.RecordWithheldContacts(ctx, s.DB, identity, campaignID, ids); err != nil &&
		s.Logger != nil {
		s.Logger.Warn("withheld contacts not recorded",
			"campaign", campaignID, "count", len(ids), "error", err)
	}
}

// clipToRoom reduces both legs of a campaign to what the daily ceiling admits.
//
// In proportion, because the fan-out stops at a page boundary and a page
// carries both legs — they shrink together. Emptying one leg first would quote
// a campaign whose shape nobody is ever going to send.
func clipToRoom(primary, fallbackForced, room int) (int, int) {
	total := primary + fallbackForced
	if total == 0 || room >= total {
		return primary, fallbackForced
	}
	if room <= 0 {
		return 0, 0
	}
	clipped := fallbackForced * room / total
	return room - clipped, clipped
}

// audienceSplit is who each leg carries, and who neither can.
type audienceSplit struct {
	primary          int
	fallbackForced   int
	fallbackEligible int
	skipped          int
	byName           map[string]int
}

// splitAudience walks a list and puts every contact through chooseLeg — the
// function the fan-out uses — so the quote and the send cannot disagree.
//
// Handset reachability is NOT asked here: the estimate would otherwise query a
// carrier for every number on a list before anyone has decided to send. It
// reports what is CERTAIN (fallbackForced: the primary cannot be filled for
// them) and what is POSSIBLE (fallbackEligible), and leaves the reachability
// share to the send, where the lookup is one call per page.
//
// The fast path matters: a single-leg campaign whose message has no slots
// anywhere carries everyone, and answering that must not cost a walk.
func (s *Service) splitAudience(ctx context.Context, identity store.Identity,
	listID *uuid.UUID, channel string, template store.Template,
	fallback *FallbackEstimate, linkFill string, total int) (audienceSplit, error) {

	if listID == nil ||
		(fallback == nil && len(templateSlots(template, templateText(template))) == 0) {
		return audienceSplit{primary: total}, nil
	}
	mapping, err := store.ListVariableMapping(ctx, s.DB, identity, *listID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return audienceSplit{}, err
	}

	primary := legSpec{channel: channel, template: template, mapping: mapping, link: linkFill}
	var fallbackSpec *legSpec
	if fallback != nil {
		fallbackSpec = &legSpec{channel: fallback.Channel, template: fallback.Template,
			mapping: mapping, link: linkFill}
	}

	// The leg choice reads only which of the template's fields a contact has,
	// whether they have a number and an address, their consent and their
	// suppressions. So the list is grouped on exactly that, in one query, and
	// each group is put through chooseLeg once as a stand-in contact: the same
	// answer as walking every contact, without reading a list of crores page by
	// page inside the request for a quote.
	legs := []legSpec{primary}
	channels := []string{channel}
	if fallbackSpec != nil {
		legs = append(legs, *fallbackSpec)
		channels = append(channels, fallbackSpec.channel)
	}
	var fields []string
	seen := map[string]bool{}
	for _, leg := range legs {
		for _, slot := range templateSlots(leg.template, templateText(leg.template)) {
			key := slot
			if mapped, named := leg.mapping[slot]; named {
				key = mapped
			}
			if slot != audience.LinkSlot && !seen[key] {
				seen[key] = true
				fields = append(fields, key)
			}
		}
	}
	signatures, err := store.AudienceSignatures(ctx, s.DB, identity, listID, channel, fields, channels)
	if err != nil {
		return audienceSplit{}, err
	}

	tally := &skipTally{}
	split := audienceSplit{}
	for _, signature := range signatures {
		contact := standInContact(signature)
		if fallback != nil && reachableOn(contact, fallback.Channel) {
			split.fallbackEligible += signature.Count
		}
		choice := chooseLeg(primary, fallbackSpec, contact, true)
		switch {
		case choice.excluded:
		case choice.skipped:
			for range signature.Count {
				tally.add(choice.missing)
			}
		case choice.onFallback:
			split.fallbackForced += signature.Count
		default:
			split.primary += signature.Count
		}
	}
	split.skipped, split.byName = tally.Total, tally.ByName
	return split, nil
}

// standInContact is a contact with exactly signature's facts: its present
// fields hold a placeholder, its absent ones are missing.
func standInContact(signature store.AudienceSignature) store.Contact {
	contact := store.Contact{Fields: map[string]string{}, Consent: signature.Consent,
		PhoneSuppressed: signature.PhoneSuppressed, EmailSuppressed: signature.EmailSuppressed}
	for field := range signature.Fields {
		contact.Fields[field] = "x"
	}
	if signature.HasMsisdn {
		contact.Msisdn = "x"
	}
	if signature.HasEmail {
		email := "x"
		contact.Email = &email
	}
	return contact
}
