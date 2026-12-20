package sending_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/saeedafri/sms-be/internal/sending"
	"github.com/saeedafri/sms-be/internal/store"
)

// The retention must outlive every window in which a second refund of a
// message is possible: the 48 h validity window and the 48 h late-submit
// window, with room for an outage.
func TestReleaseRetentionOutlivesTheDoubleRefundWindows(t *testing.T) {
	if sending.MessageReleaseRetention < sending.DefaultValidityWindow+24*time.Hour {
		t.Errorf("retention %v leaves under a day beyond the %v validity window",
			sending.MessageReleaseRetention, sending.DefaultValidityWindow)
	}
}

// review-sendpath-money finding 4: release records older than the retention
// are pruned; newer ones — still guarding against a second refund — are kept;
// and a tenant-scoped transaction cannot delete one at all.
func TestOldReleaseRecordsArePrunedAndRecentOnesKept(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	operator, err := store.OpenOperatorPool(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatalf("open operator pool: %v", err)
	}
	t.Cleanup(operator.Close)

	old, recent := uuid.New(), uuid.New()
	if _, err := store.ReleaseHolds(ctx, f.service.DB, []store.HoldRelease{
		{TenantID: f.identity.TenantID, MessageID: old, Currency: "INR", AmountMinor: 1},
		{TenantID: f.identity.TenantID, MessageID: recent, Currency: "INR", AmountMinor: 1},
	}, func(int) string { return "retention test" }); err != nil {
		t.Fatal(err)
	}
	if _, err := sendAdmin.Exec(ctx, `UPDATE message_releases SET released_at = now() - interval '5 days'
		WHERE message_id = $1`, old); err != nil {
		t.Fatal(err)
	}

	// The tenant pool sees its rows and cannot delete them.
	if err := store.WithTenant(ctx, f.service.DB, f.identity.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM message_releases WHERE message_id = $1`, recent)
		if err == nil && tag.RowsAffected() != 0 {
			t.Errorf("a tenant transaction deleted a release record")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := sending.PruneMessageReleases(ctx, operator, time.Now()); err != nil {
		t.Fatalf("prune: %v", err)
	}
	if gone, _ := store.MessageReleased(ctx, f.service.DB, f.identity.TenantID, old); gone {
		t.Error("a release record older than the retention was kept")
	}
	if kept, _ := store.MessageReleased(ctx, f.service.DB, f.identity.TenantID, recent); !kept {
		t.Error("a recent release record was pruned: its message could be refunded twice")
	}
}

// review-sendpath-money finding 11: two releases for one tenant naming its
// currencies in opposite orders, at once, many times. Locked in order of first
// appearance they deadlocked (40P01) and one failed.
func TestConcurrentReleasesInOppositeCurrencyOrderDoNotDeadlock(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	release := func(first, second string) error {
		_, err := store.ReleaseHolds(ctx, f.service.DB, []store.HoldRelease{
			{TenantID: f.identity.TenantID, MessageID: uuid.New(), Currency: first, AmountMinor: 1},
			{TenantID: f.identity.TenantID, MessageID: uuid.New(), Currency: second, AmountMinor: 1},
		}, func(int) string { return "lock order test" })
		return err
	}
	errs := make(chan error, 400)
	done := make(chan struct{})
	for _, order := range [][2]string{{"INR", "USD"}, {"USD", "INR"}} {
		go func() {
			defer func() { done <- struct{}{} }()
			for range 200 {
				if err := release(order[0], order[1]); err != nil {
					errs <- err
				}
			}
		}()
	}
	<-done
	<-done
	close(errs)
	for err := range errs {
		t.Errorf("release failed: %v", err)
	}
}
