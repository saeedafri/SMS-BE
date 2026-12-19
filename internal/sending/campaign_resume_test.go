package sending_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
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

// failingWriter is a shared writer whose ClickHouse is away: every write it is
// given fails, after the writer's own retries.
func (f *fixture) failingWriter() *store.MessageWriter {
	f.t.Helper()
	writer := store.NewMessageWriter(func(context.Context) (driver.Conn, error) {
		return nil, errors.New("clickhouse is away")
	}, 10*time.Millisecond, 10_000)
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { writer.Run(ctx); close(done) }()
	f.t.Cleanup(func() { stop(); <-done })
	return writer
}

// launchWithRowsLost launches a campaign whose page rows never land: its hold
// is taken and its queued rows fail to write.
func (f *fixture) launchWithRowsLost(campaign store.Campaign) {
	f.t.Helper()
	broken := *f.service
	broken.Writer = f.failingWriter()
	if _, _, err := broken.LaunchCampaign(context.Background(), f.identity, campaign); err == nil {
		f.t.Fatal("a campaign whose rows cannot be written launched without an error")
	}
}

// Stranded holds. A page took its hold and then failed to write its rows: the
// money was held for messages that did not exist, and nothing — the reconciler
// finds messages, not holds — ever gave it back.
func TestAPageWhoseRowsNeverLandedGetsItsHoldBack(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	listID, _ := f.seedList("Rows never landed", 3)
	campaign := f.seedCampaign(f.templateID, listID, "scheduled", 3)
	before := f.balance()

	f.launchWithRowsLost(campaign)
	if held := before - f.balance(); held != 36 {
		t.Fatalf("held %d for the page, want 36", held)
	}

	operator, err := store.OpenOperatorPool(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatalf("open operator pool: %v", err)
	}
	t.Cleanup(operator.Close)
	for range 2 { // the second sweep finds nothing left to give back
		if _, err := f.service.ReleaseUnrecordedHolds(ctx, operator, time.Now().Add(time.Second), 1000); err != nil {
			t.Fatalf("release unrecorded holds: %v", err)
		}
	}
	if after := f.balance(); after != before {
		t.Errorf("balance %d, want %d back: the hold for messages that were never written is stranded",
			after, before)
	}
}

// The same page after a crash: the campaign is resumed from its cursor, which
// is before the page whose rows never landed. The page goes out once, and its
// first hold comes back rather than standing beside the second.
func TestAResumedPageDoesNotHoldTwice(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	listID, _ := f.seedList("Resume a stranded page", 3)
	campaign := f.seedCampaign(f.templateID, listID, "scheduled", 3)
	before := f.balance()

	f.launchWithRowsLost(campaign)
	// The process died here: the campaign is still 'sending'.
	f.exec(`UPDATE campaigns SET status = 'sending' WHERE id = $1`, campaign.ID)
	resumed, err := store.GetCampaign(ctx, f.service.DB, f.identity, campaign.ID)
	if err != nil {
		t.Fatal(err)
	}
	sent, _, err := f.service.LaunchCampaign(ctx, f.identity, resumed)
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if sent != 3 || f.campaignMessageCount(campaign.ID) != 3 {
		t.Errorf("resumed campaign sent %d with %d messages, want 3 and 3", sent, f.campaignMessageCount(campaign.ID))
	}
	if spent := before - f.balance(); spent != 36 {
		t.Errorf("spent %d, want one hold of 36 for the three messages: the stranded hold stayed out", spent)
	}
}
