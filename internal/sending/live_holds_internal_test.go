package sending

import (
	"testing"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/store"
)

// review-sendpath-money finding 8: a hold whose page this process is still
// preparing is never resolved by a resume or the sweep here.
func TestAHoldOfALivePageIsNotResolved(t *testing.T) {
	live, dead := uuid.New(), uuid.New()
	livePageHolds.Store(live, struct{}{})
	defer livePageHolds.Delete(live)
	got := notLive([]store.PendingHold{{ID: live}, {ID: dead}})
	if len(got) != 1 || got[0].ID != dead {
		t.Errorf("resolvable %v, want only the dead page's hold %s", got, dead)
	}
}
