package sending

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/store"
)

// ReportSource is a connector that queues its own delivery reports rather than
// posting them to us. Only the sandbox does this: a real carrier calls our
// ingest endpoint, so there is nothing to drain.
type ReportSource interface {
	DrainReports() []connector.DeliveryReport
}

// DrainSandboxReports applies whatever the sandbox has queued.
//
// This exists so the whole lifecycle is observable locally: without it a
// message stops at "sent" forever, no wallet ever settles, and the delivered /
// undelivered distinction the product is built on cannot be seen in the UI at
// all. In production the same settlement runs from the carrier's DLR webhook
// instead — this is the identical code path, driven by a different trigger.
func (s *Service) DrainSandboxReports(ctx context.Context) (int, error) {
	source, ok := s.Connector.(ReportSource)
	if !ok {
		return 0, nil
	}

	applied := 0
	for _, report := range source.DrainReports() {
		messageID, err := uuid.Parse(report.MessageID)
		if err != nil {
			continue
		}
		// The report carries no tenant — carriers have no concept of one — so
		// it is resolved from the message before anything is scoped.
		tenantID, err := store.FindMessageTenant(ctx, s.ClickHouse, messageID)
		if err != nil {
			continue
		}
		if err := s.ApplyDeliveryReport(ctx, store.Identity{TenantID: tenantID}, report); err != nil {
			return applied, err
		}
		applied++
	}
	return applied, nil
}

// SettleCarrierReport applies a delivery receipt a real operator sent over an
// SMPP bind. The receipt names only the operator's own message id, so the
// message — and the tenant it belongs to — is found from the reference stored
// when the operator accepted the submit.
//
// The same id arrives in two spellings from some operators: hexadecimal in the
// submit_sm_resp and decimal in the receipt, or the reverse. A receipt that
// matches nothing is tried in the other base before it is given up on, because
// an unmatched receipt leaves a delivered message looking unsent and its hold
// never settles.
func (s *Service) SettleCarrierReport(ctx context.Context, report connector.DeliveryReport) error {
	for _, ref := range carrierRefSpellings(report.CarrierRef) {
		// Scoped to the bind's operator, so the other-base spelling cannot
		// collide with a different operator's id either.
		tenantID, messageID, err := store.FindMessageByCarrierRef(ctx, s.ClickHouse, report.Carrier, ref)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		report.CarrierRef, report.MessageID = ref, messageID.String()
		return s.ApplyDeliveryReport(ctx, store.Identity{TenantID: tenantID}, report)
	}
	return nil // a receipt for a message this deployment never sent
}

// ApplyLateSubmit settles a message the send path left pending: a submit that
// was written and never answered in time, or a message that waited for the bind
// and was sent after its caller had moved on.
//
// Only a message still queued or submitted moves. One the reconciler has
// already expired stays expired — its hold is back — and anything further on
// has been settled by a receipt already.
func (s *Service) ApplyLateSubmit(ctx context.Context, late connector.LateSubmit) error {
	return s.ApplyLateSubmits(ctx, []connector.LateSubmit{late})
}

// ApplyLateSubmits applies a batch of late outcomes as one unit of work: one
// ClickHouse read for their messages, one refund transaction for the ones
// refused, one writer call for every new row, ref and event.
//
// One query each emptied the ClickHouse pool under load, which made more
// submits late — the API path collapsed at 7,500 msg/s (throughput study,
// 20 Dec 2026). After that, each outcome was still its own refund transaction
// and its own writer round trip, 64 at a time: about 600-1,200 outcomes a
// second, while a bind hiccup at 10 k msg/s produces 3,000 a second and the
// full queue then stops the binds' read loops (review-sendpath-money finding
// 6). Now a batch costs three round trips whatever its size.
//
// It is all or nothing for the caller: an error means retry the batch, which
// is safe — a message already moved is skipped by its state, and a refund is
// once per message — so nothing is dropped on a failed read any more.
func (s *Service) ApplyLateSubmits(ctx context.Context, lates []connector.LateSubmit) error {
	var keys []store.MessageKey
	for _, late := range lates {
		messageID, err := uuid.Parse(late.MessageID)
		tenantID, terr := uuid.Parse(late.TenantID)
		if err == nil && terr == nil && !late.CreatedAt.IsZero() {
			keys = append(keys, store.MessageKey{TenantID: tenantID, ID: messageID, CreatedAt: late.CreatedAt})
		}
	}
	loaded := map[uuid.UUID]store.MessageRecord{}
	if len(keys) > 0 {
		var err error
		if loaded, err = store.LoadMessageStates(ctx, s.ClickHouse, keys); err != nil {
			return err
		}
	}

	var (
		releases []store.HoldRelease
		write    store.MessageWrite
		moved    []store.MessageRecord
		seen     = make(map[uuid.UUID]bool, len(lates))
		now      = time.Now().UTC()
	)
	for _, late := range lates {
		messageID, err := uuid.Parse(late.MessageID)
		if err != nil || seen[messageID] {
			// The same message twice in one batch (a replayed log entry next
			// to the live one): the first decides; the second would be judged
			// against the row the first is about to replace.
			continue
		}
		seen[messageID] = true
		current, err := s.lateSubmitted(ctx, late, messageID, loaded)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		change, ok := lateChange(current, late, now)
		if !ok {
			continue
		}
		if change.release > 0 {
			releases = append(releases, change.holdRelease(current))
		}
		write = appendWrite(write, messageWrite(store.Identity{TenantID: current.TenantID},
			change.record, change.from, change.to, change.errorCode))
		moved = append(moved, change.record)
	}

	// Refunds first, then the rows: a crash between the two leaves rows that
	// still look pending, and the retry or the reconciler finds the refund
	// already made (message_releases) and moves no money again.
	if len(releases) > 0 {
		if _, err := store.ReleaseHolds(ctx, s.DB, releases, describeRelease(
			"Released hold for a message the operator refused",
			"Released holds for %d messages the operator refused")); err != nil {
			return err
		}
	}
	if len(moved) == 0 {
		return nil
	}
	if err := store.WriteMessages(ctx, s.Writer, s.ClickHouse, write); err != nil {
		return err
	}
	notified := map[[2]uuid.UUID]bool{}
	for _, record := range moved {
		if record.CampaignID == nil || notified[[2]uuid.UUID{record.TenantID, *record.CampaignID}] {
			continue
		}
		notified[[2]uuid.UUID{record.TenantID, *record.CampaignID}] = true
		s.campaignProgressed(ctx, store.Identity{TenantID: record.TenantID}, record.CampaignID)
	}
	return nil
}

// lateChange decides what a late outcome does to the message it is for. ok is
// false when it does nothing.
//
// Only a message still queued or submitted moves. One the reconciler has
// already expired stays expired — its hold is back — and anything further on
// has been settled by a receipt already. Pure, so it is tested without a
// database.
func lateChange(current store.MessageRecord, late connector.LateSubmit, now time.Time) (settlement, bool) {
	from := messaging.State(current.Status)
	if from != messaging.StateQueued && from != messaging.StateSubmitted {
		return settlement{}, false
	}
	outcome := outcomeOf(connector.Receipt{MessageID: late.MessageID, Accepted: late.Accepted,
		CarrierRef: late.CarrierRef, ErrorCode: late.ErrorCode}, true)
	// The lifecycle's own rule, as every settlement applies it. And the
	// message may still have been settled elsewhere — the reconciler expired
	// it, and its row had not landed when this one was read — so the release
	// is once per message: a second one moves no money.
	if !messaging.CanReach(from, outcome.state) {
		return settlement{}, false
	}
	record := current
	record.Status, record.CarrierRef, record.UpdatedAt = string(outcome.state), outcome.ref, now
	record.ErrorCode, record.ErrorClass = outcome.codes()
	if record.SentAt == nil {
		record.SentAt = &now
	}
	var release int64
	if outcome.release {
		release = current.CostMinor
		record.CostMinor = 0
	}
	// Two versions ahead of a queued row, not one. The send path writes its own
	// version 2 for a message it is still answering, and a late outcome that
	// races it must not be replaced by that write.
	record.Version = current.Version + 1
	if from == messaging.StateQueued {
		record.Version = current.Version + 2
	}
	return settlement{record: record, from: string(from), to: string(outcome.state),
		errorCode: outcome.code, release: release}, true
}

// holdRelease is the refund of a settlement's release.
func (c settlement) holdRelease(current store.MessageRecord) store.HoldRelease {
	return store.HoldRelease{TenantID: current.TenantID, MessageID: current.ID,
		Currency: current.Currency, AmountMinor: c.release}
}

// lateSubmitted reads the message a late outcome is for: by primary key from
// what the bind echoed back, or — for a submit that carried no key — by
// searching every tenant's messages for its id, which reads the whole table.
func (s *Service) lateSubmitted(ctx context.Context, late connector.LateSubmit,
	messageID uuid.UUID, loaded map[uuid.UUID]store.MessageRecord) (store.MessageRecord, error) {

	if _, err := uuid.Parse(late.TenantID); err == nil && !late.CreatedAt.IsZero() {
		if record, ok := loaded[messageID]; ok {
			return record, nil
		}
		return store.MessageRecord{}, store.ErrNotFound
	}
	tenantID, err := store.FindMessageTenant(ctx, s.ClickHouse, messageID)
	if err != nil {
		return store.MessageRecord{}, store.ErrNotFound
	}
	return store.LoadMessageState(ctx, s.ClickHouse, tenantID, messageID)
}

func carrierRefSpellings(ref string) []string {
	spellings := []string{ref}
	if n, err := strconv.ParseUint(ref, 10, 64); err == nil {
		spellings = append(spellings, strconv.FormatUint(n, 16), strings.ToUpper(strconv.FormatUint(n, 16)))
	} else if n, err := strconv.ParseUint(ref, 16, 64); err == nil {
		spellings = append(spellings, strconv.FormatUint(n, 10))
	}
	return spellings
}
