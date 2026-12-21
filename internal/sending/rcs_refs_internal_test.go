package sending

import (
	"testing"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/store"
)

// An accepted RCS message records its carrier's reference under the same
// CARRIER:ref key an SMPP one does, which is what lets an RCS delivery webhook
// settle through the Settler (message_refs, then RecentSends) instead of a
// ClickHouse scan of messages by carrier_ref per webhook.
func TestAnAcceptedRCSMessageRecordsItsCarrierReference(t *testing.T) {
	ref := "TS-42"
	refs := refsFor([]store.MessageRecord{{ID: uuid.New(), TenantID: uuid.New(), Channel: "RCS",
		Carrier: "trustsignal", Status: string(messaging.StateAccepted), CarrierRef: &ref}})
	if len(refs) != 1 || refs[0].Key != store.RefKey("TRUSTSIGNAL", ref) || refs[0].CreatedAt != refs[0].Record.CreatedAt {
		t.Fatalf("refs = %+v, want TRUSTSIGNAL:TS-42 with the message's key", refs)
	}
}

// A lost reply (SUBMIT_TIMEOUT) from a carrier whose message id Relay chose —
// Jio, Vi, Google — still names that id, because Relay sent it. The message
// stays submitted with its hold, and its ref is recorded like an accepted
// one's, so the carrier's delivery webhook can find it. Before, the ref was
// dropped, the webhook "matched no message", and the reconciler refunded a
// message the handset had received.
func TestALostRCSReplyStillRecordsTheIDRelayChose(t *testing.T) {
	id := uuid.New()
	outcome := outcomeOf(connector.Receipt{MessageID: id.String(), ErrorCode: connector.SubmitTimeout,
		CarrierRef: id.String()}, true)
	if outcome.state != messaging.StateSubmitted || outcome.release {
		t.Fatalf("outcome = %+v, want submitted, holding", outcome)
	}
	if outcome.ref == nil || *outcome.ref != id.String() {
		t.Fatalf("ref = %v, want the id Relay sent", outcome.ref)
	}
	refs := refsFor([]store.MessageRecord{{ID: id, TenantID: uuid.New(), Channel: "RCS", Carrier: "jio",
		Status: string(messaging.StateSubmitted), CarrierRef: outcome.ref}})
	if len(refs) != 1 || refs[0].Key != store.RefKey("JIO", id.String()) {
		t.Fatalf("refs = %+v, want JIO:%s", refs, id)
	}
}

// An SMPP submit that timed out has no operator id (the operator issues it),
// and nothing is invented for it.
func TestALostReplyWithNoCarrierIDRecordsNoRef(t *testing.T) {
	outcome := outcomeOf(connector.Receipt{MessageID: "m", ErrorCode: connector.SubmitTimeout}, true)
	if outcome.state != messaging.StateSubmitted || (outcome.ref != nil && *outcome.ref != "") {
		t.Fatalf("outcome = %+v, want submitted with no ref", outcome)
	}
	if refs := refsFor([]store.MessageRecord{{ID: uuid.New(), Carrier: "AIRTEL",
		Status: string(messaging.StateSubmitted), CarrierRef: outcome.ref}}); len(refs) != 0 {
		t.Fatalf("refs = %+v, want none", refs)
	}
}

// The delivery report for a submitted message settles it in one step, with
// the money a delivery after acceptance gets: the hold is kept as the charge.
// A failure releases the hold at once rather than after the reconciler's
// 48 hours.
func TestADeliveryReportSettlesASubmittedMessage(t *testing.T) {
	ref := "r1"
	submitted := store.MessageRecord{ID: uuid.New(), TenantID: uuid.New(), Channel: "RCS", Carrier: "JIO",
		Status: string(messaging.StateSubmitted), CarrierRef: &ref, CostMinor: 12, Currency: "INR", Version: 2}

	delivered, ok := settlementFor(submitted, connector.DeliveryReport{CarrierRef: ref, Delivered: true},
		messaging.StateDelivered)
	if !ok || delivered.record.Status != "delivered" || delivered.release != 0 || delivered.record.CostMinor != 12 {
		t.Fatalf("delivered = %+v (ok %v), want delivered, charged 12, nothing released", delivered, ok)
	}
	failed, ok := settlementFor(submitted, connector.DeliveryReport{CarrierRef: ref, ErrorCode: "carrier_failed"},
		messaging.StateUndelivered)
	if !ok || failed.record.Status != "undelivered" || failed.release != 12 {
		t.Fatalf("failed = %+v (ok %v), want undelivered with 12 released", failed, ok)
	}
}
