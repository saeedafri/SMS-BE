package sending

import (
	"testing"

	"github.com/google/uuid"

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
