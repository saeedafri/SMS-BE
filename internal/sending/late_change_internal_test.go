package sending

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/store"
)

func lateRecord(status string, version uint64) store.MessageRecord {
	campaign := uuid.New()
	return store.MessageRecord{TenantID: uuid.New(), ID: uuid.New(), Status: status,
		CostMinor: 12, Currency: "INR", Carrier: "AIRTEL", Version: version, CampaignID: &campaign}
}

func TestALateAcceptanceRecordsTheRefTwoVersionsAheadOfAQueuedRow(t *testing.T) {
	now := time.Now().UTC()
	current := lateRecord("queued", 1)
	change, ok := lateChange(current, connector.LateSubmit{Accepted: true, CarrierRef: "4471902"}, now)
	if !ok {
		t.Fatal("a late acceptance of a queued message did nothing")
	}
	if change.record.Status != "accepted" || change.record.CarrierRef == nil || *change.record.CarrierRef != "4471902" {
		t.Errorf("record %+v, want accepted with the operator's ref", change.record)
	}
	if change.record.Version != 3 {
		t.Errorf("version %d, want 3 (two ahead of the queued row)", change.record.Version)
	}
	if change.release != 0 || change.record.CostMinor != 12 {
		t.Errorf("an acceptance released %d and left cost %d, want no release", change.release, change.record.CostMinor)
	}
	// The ref is what the receipt finds the message by.
	if refs := messageWrite(store.Identity{TenantID: current.TenantID}, change.record,
		change.from, change.to, change.errorCode).Refs; len(refs) != 1 || refs[0].Key != "AIRTEL:4471902" {
		t.Errorf("refs %+v, want one AIRTEL:4471902", refs)
	}
}

func TestALateRefusalReleasesTheHoldOnce(t *testing.T) {
	current := lateRecord("submitted", 2)
	change, ok := lateChange(current, connector.LateSubmit{ErrorCode: "0x00000045"}, time.Now())
	if !ok {
		t.Fatal("a late refusal of a submitted message did nothing")
	}
	if change.to != "carrier_rejected" || change.release != 12 || change.record.CostMinor != 0 {
		t.Errorf("to %s release %d cost %d, want carrier_rejected, 12 released, cost 0",
			change.to, change.release, change.record.CostMinor)
	}
	if change.record.Version != 3 {
		t.Errorf("version %d, want 3", change.record.Version)
	}
	if r := change.holdRelease(current); r.MessageID != current.ID || r.AmountMinor != 12 || r.Currency != "INR" {
		t.Errorf("hold release %+v", r)
	}
}

// review-sendpath-money finding 13: a late refusal's refund names the
// message's campaign or journey, or campaign spend nets charges against
// nothing and overstates the campaign by its late refusals.
func TestALateRefundNamesItsCampaignAndJourney(t *testing.T) {
	campaign := lateRecord("submitted", 2)
	change, _ := lateChange(campaign, connector.LateSubmit{ErrorCode: "0x00000045"}, time.Now())
	if r := change.holdRelease(campaign); r.CampaignID == nil || *r.CampaignID != *campaign.CampaignID {
		t.Errorf("refund campaign %v, want %v", r.CampaignID, campaign.CampaignID)
	}
	journeyID, name := uuid.New(), "Welcome"
	journey := lateRecord("queued", 1)
	journey.CampaignID, journey.JourneyID, journey.JourneyName = nil, &journeyID, &name
	change, _ = lateChange(journey, connector.LateSubmit{ErrorCode: "NO_OPERATOR_BIND"}, time.Now())
	if r := change.holdRelease(journey); r.JourneyID == nil || *r.JourneyID != journeyID ||
		r.JourneyName == nil || *r.JourneyName != name {
		t.Errorf("refund journey %v %v, want %v %s", r.JourneyID, r.JourneyName, journeyID, name)
	}
}

func TestALateOutcomeLeavesASettledMessageAlone(t *testing.T) {
	for _, status := range []string{"accepted", "delivered", "expired", "carrier_rejected", "undelivered"} {
		if _, ok := lateChange(lateRecord(status, 4), connector.LateSubmit{Accepted: true, CarrierRef: "1"},
			time.Now()); ok {
			t.Errorf("a late acceptance moved a %s message", status)
		}
	}
}

func TestAppendWriteKeepsEveryMessagesRows(t *testing.T) {
	a := messageWrite(store.Identity{TenantID: uuid.New()}, lateRecord("accepted", 3), "queued", "accepted", "")
	b := messageWrite(store.Identity{TenantID: uuid.New()}, lateRecord("carrier_rejected", 3), "queued", "carrier_rejected", "X")
	got := appendWrite(appendWrite(store.MessageWrite{}, a), b)
	if len(got.Records) != 2 || len(got.Events) != 2 || len(got.Rollups) != 2 {
		t.Errorf("merged write %d records %d events %d rollups, want 2 each",
			len(got.Records), len(got.Events), len(got.Rollups))
	}
}
