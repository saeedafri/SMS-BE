package api

import (
	"context"
	"time"

	"github.com/saeedafri/sms-be/internal/store"
)

const (
	// sendKeyRetention is how long a send's idempotency key answers retries.
	// Stripe's 24 hours: far past any client's retry loop, and the table no
	// longer grows by every keyed send ever made (migration 00099).
	sendKeyRetention = 24 * time.Hour
	// sendKeyPurgeBatch bounds one delete, so the purge never holds a long
	// transaction or a burst of WAL against the send path's claims.
	sendKeyPurgeBatch = 10_000
	// sendKeyPurgeMaxBatches bounds one run. At 100 crore keyed sends a day the
	// hourly run has ~4 crore keys to drop, so a run that cannot finish stops
	// here and the next one carries on.
	sendKeyPurgeMaxBatches = 5_000
)

// PurgeExpiredSendKeys deletes send idempotency keys older than a day, in
// bounded batches until a batch comes back short or the run's budget is spent.
func (s *Server) PurgeExpiredSendKeys(ctx context.Context) error {
	var total int64
	for range sendKeyPurgeMaxBatches {
		removed, err := store.PurgeExpiredSendKeys(ctx, s.DB, sendKeyRetention, sendKeyPurgeBatch)
		total += removed
		if err != nil {
			return err
		}
		if removed < sendKeyPurgeBatch || ctx.Err() != nil {
			break
		}
	}
	if total > 0 {
		s.Logger.Info("expired send idempotency keys purged", "rows_removed", total)
	}
	return nil
}
