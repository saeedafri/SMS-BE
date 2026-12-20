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

// resumeHoldAge is how old a campaign's pending hold must be before a resume
// resolves it. A page writes its rows within a second of its hold, so a hold a
// minute old belongs to a page that died. Shorter than the sweep's
// UnrecordedHoldAge: a hold left in place holds the wallet down while the
// resumed page is held for again, and a tight wallet then refuses recipients
// it can afford. A younger hold is left to the sweep. Should a live page's
// hold be resolved anyway, the page finds its pending row gone and does not
// submit (ClearPendingHold), so the age is a second guard, not the only one.
const resumeHoldAge = time.Minute

// releaseCampaignHolds resolves a campaign's pending holds before it resumes
// after a crash, so the page it sends again is held for once, not twice.
func (s *Service) releaseCampaignHolds(ctx context.Context, identity store.Identity,
	campaignID uuid.UUID) error {

	holds, err := store.CampaignPendingHolds(ctx, s.DB, identity, campaignID,
		time.Now().Add(-resumeHoldAge))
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

// MessageReleaseRetention is how long a message's release record is kept: the
// record that stops a second refund of it.
//
// It must outlive every window in which a second path can settle the same
// message. All of them end within the validity window of the message's
// creation or send: the reconciler expires a message DefaultValidityWindow
// (48 h) after it last moved, plus its 10 min lag and 15 min tick; a late
// submit outcome arrives at most 48 h after the send (the bind's
// lateSubmitWindow); a pending hold is resolved 10 minutes after it is taken;
// and a crash between a refund and its row is repaired by the next boot's
// receipt-log and journal replay. Four days is that, plus room for the
// process or the reconciler to be down for about two days. Kept forever, the
// table grew 10-20 GB a day at 100 crore messages (review-sendpath-money
// finding 4).
const MessageReleaseRetention = 4 * 24 * time.Hour

const (
	// releasePruneBatch is one DELETE: small enough not to hold up the settle
	// path's inserts.
	releasePruneBatch = 20_000
	// releasePruneBudget bounds one run. At 100 crore a day and 20% refunded,
	// about 14 lakh rows age out every 10 minutes: 70 batches.
	releasePruneBudget = 5 * time.Minute
)

// PruneMessageReleases deletes release records older than
// MessageReleaseRetention, a batch at a time, until none are left or its
// budget is spent. operator must be the operator pool. It returns how many it
// deleted.
func PruneMessageReleases(ctx context.Context, operator *pgxpool.Pool, now time.Time) (int, error) {
	olderThan := now.Add(-MessageReleaseRetention)
	deadline := time.Now().Add(releasePruneBudget)
	deleted := 0
	for ctx.Err() == nil && time.Now().Before(deadline) {
		n, err := store.PruneMessageReleases(ctx, operator, olderThan, releasePruneBatch)
		deleted += n
		if err != nil || n < releasePruneBatch {
			return deleted, err
		}
	}
	return deleted, nil
}
