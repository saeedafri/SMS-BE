package sending

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saeedafri/sms-be/internal/store"
)

// describeRelease words a refund entry: one for a single message, many for a
// count of them.
func describeRelease(one, many string) func(int) string {
	return func(count int) string {
		if count == 1 {
			return one
		}
		return fmt.Sprintf(many, count)
	}
}

// UnrecordedHoldAge is how long a page's hold may stay pending before the
// sweep looks for its messages. A page writes its rows right after its hold, so
// a pending hold this old belongs to a page that failed or a process that died.
const UnrecordedHoldAge = 10 * time.Minute

// ReleaseUnrecordedHolds gives back the money of pages whose rows never
// landed: holds still pending from before olderThan, across every tenant. It
// returns how many messages it released.
//
// A page holds its money and then writes its queued rows. A crash or a failed
// write in between left money held for messages that do not exist, and the
// reconciler, which finds messages, never found it. Each such hold names its
// messages; the ones that were written settle as every message does, and the
// ones that were not are released here, each at most once.
func (s *Service) ReleaseUnrecordedHolds(ctx context.Context, operator *pgxpool.Pool,
	olderThan time.Time, limit int) (int, error) {

	holds, err := store.StalePendingHolds(ctx, operator, olderThan, limit)
	if err != nil {
		return 0, err
	}
	released, failures := 0, []error(nil)
	for _, hold := range holds {
		n, err := s.resolvePendingHold(ctx, hold)
		if err != nil {
			// One tenant's hold must not stall everyone else's.
			failures = append(failures, fmt.Errorf("hold %s (tenant %s): %w", hold.ID, hold.TenantID, err))
			continue
		}
		released += n
	}
	return released, errors.Join(failures...)
}

// releaseCampaignHolds resolves a campaign's pending holds before it resumes
// after a crash, so the page it sends again is held for once, not twice.
func (s *Service) releaseCampaignHolds(ctx context.Context, identity store.Identity,
	campaignID uuid.UUID) error {

	holds, err := store.CampaignPendingHolds(ctx, s.DB, identity, campaignID)
	if err != nil {
		return err
	}
	for _, hold := range holds {
		if _, err := s.resolvePendingHold(ctx, hold); err != nil {
			return err
		}
	}
	return nil
}

// resolvePendingHold looks for a pending hold's messages by primary key and
// releases the ones that are not there.
func (s *Service) resolvePendingHold(ctx context.Context, hold store.PendingHold) (int, error) {
	keys := make([]store.MessageKey, len(hold.MessageIDs))
	for i, id := range hold.MessageIDs {
		keys[i] = store.MessageKey{TenantID: hold.TenantID, ID: id, CreatedAt: hold.CreatedAt}
	}
	found, err := store.LoadMessageStates(ctx, s.ClickHouse, keys)
	if err != nil {
		return 0, err
	}
	missing := map[uuid.UUID]bool{}
	for _, id := range hold.MessageIDs {
		if _, ok := found[id]; !ok {
			missing[id] = true
		}
	}
	released, err := store.ResolvePendingHold(ctx, s.DB, hold, missing,
		describeRelease("Released hold for a message that was never recorded",
			"Released holds for %d messages that were never recorded"))
	if err == nil && released > 0 && s.Logger != nil {
		s.Logger.Warn("released holds for messages that were never recorded",
			"tenant", hold.TenantID, "hold", hold.ID, "messages", released)
	}
	return released, err
}
