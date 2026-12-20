package sending_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

func (f *fixture) holdPage(campaign uuid.UUID, messages int) store.PendingHold {
	f.t.Helper()
	ctx := context.Background()
	pending := store.PendingHold{CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}
	for range messages {
		pending.MessageIDs = append(pending.MessageIDs, uuid.New())
		pending.Costs = append(pending.Costs, 12)
	}
	entry, err := store.HoldPage(ctx, f.service.DB, f.identity, store.LedgerEntry{Currency: "INR",
		Type: "charge", AmountMinor: int64(12 * messages), Description: "race test hold",
		CampaignID: &campaign}, pending)
	if err != nil {
		f.t.Fatalf("hold page: %v", err)
	}
	pending.ID, pending.TenantID, pending.Currency, pending.CampaignID = entry.ID, f.identity.TenantID, "INR", &campaign
	return pending
}

// review-sendpath-money finding 8. A page whose hold another process resolved
// first must not be submitted, and a hold its page has cleared must not be
// released: either way the messages would go out free.
func TestAPendingHoldIsEitherClearedByItsPageOrReleasedNeverBoth(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	all := func(hold store.PendingHold) map[uuid.UUID]bool {
		missing := map[uuid.UUID]bool{}
		for _, id := range hold.MessageIDs {
			missing[id] = true
		}
		return missing
	}
	describe := func(int) string { return "race test release" }

	// The page clears first: a resolve that read "missing" before the page's
	// rows landed releases nothing.
	before := f.balance()
	first := f.holdPage(uuid.New(), 3)
	if cleared, err := store.ClearPendingHold(ctx, f.service.DB, f.identity.TenantID, first.ID); err != nil || !cleared {
		t.Fatalf("clear: %v %v", cleared, err)
	}
	if released, err := store.ResolvePendingHold(ctx, f.service.DB, first, all(first), describe); err != nil || released != 0 {
		t.Errorf("resolve after the page cleared released %d (%v), want 0", released, err)
	}
	if spent := before - f.balance(); spent != 36 {
		t.Errorf("spent %d, want the page's 36 held", spent)
	}

	// The resolve wins: the page finds its row gone and must not submit.
	before = f.balance()
	second := f.holdPage(uuid.New(), 2)
	if released, err := store.ResolvePendingHold(ctx, f.service.DB, second, all(second), describe); err != nil || released != 2 {
		t.Fatalf("resolve released %d (%v), want 2", released, err)
	}
	if cleared, err := store.ClearPendingHold(ctx, f.service.DB, f.identity.TenantID, second.ID); err != nil || cleared {
		t.Errorf("clear after the hold was resolved = %v (%v), want false: the page must not submit", cleared, err)
	}
	if spent := before - f.balance(); spent != 0 {
		t.Errorf("spent %d after the hold was resolved, want 0", spent)
	}
}

// A campaign's pending holds are listed by age: only those taken before the
// time asked for.
func TestCampaignPendingHoldsAreListedByAge(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	campaign := uuid.New()
	hold := f.holdPage(campaign, 1)
	young, err := store.CampaignPendingHolds(ctx, f.service.DB, f.identity, campaign, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(young) != 0 {
		t.Errorf("a hold taken just now was listed as older than a minute: %v", young)
	}
	old, err := store.CampaignPendingHolds(ctx, f.service.DB, f.identity, campaign, time.Now().Add(time.Second))
	if err != nil || len(old) != 1 || old[0].ID != hold.ID {
		t.Errorf("listed %v (%v), want the one hold", old, err)
	}
}
