package sending_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

// A campaign left 'sending' by a process that died is resumed from its saved
// cursor, which is before the page that was in flight. Whoever on that page
// was already sent to is not sent to again: a crash may cost a recipient
// their message (its hold comes back), never send them a second one.
func TestAResumedCampaignNeverSendsTwice(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	listID, msisdns := f.seedList("Resume after crash", 3)
	campaign := f.seedCampaign(f.templateID, listID, "sending", 3)

	// The dead process got one of the three out before it died.
	now := time.Now().UTC()
	already := msisdns[0] // E.164, as the send path writes it
	if err := store.WriteMessages(ctx, nil, f.service.ClickHouse, store.MessageWrite{
		Records: []store.MessageRecord{{TenantID: f.identity.TenantID, ID: uuid.New(), Channel: "SMS",
			Country: "IN", SenderHeader: "SENDCO", Msisdn: already, Status: "accepted", FraudFlag: "none",
			Segments: 1, CostMinor: 12, Currency: "INR", CampaignID: &campaign.ID,
			CreatedAt: now, UpdatedAt: now, Version: 2}},
	}); err != nil {
		t.Fatal(err)
	}

	sent, _, err := f.service.LaunchCampaign(ctx, f.identity, campaign)
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if sent != 2 {
		t.Errorf("resumed campaign sent %d, want the 2 not yet sent to", sent)
	}
	if total := f.campaignMessageCount(campaign.ID); total != 3 {
		t.Errorf("campaign has %d messages, want 3: one each", total)
	}
}
