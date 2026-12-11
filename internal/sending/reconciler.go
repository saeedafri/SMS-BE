package sending

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/saeedafri/sms-be/internal/connector"
	"github.com/saeedafri/sms-be/internal/domain/messaging"
	"github.com/saeedafri/sms-be/internal/store"
)

// DefaultValidityWindow is how long a message may sit accepted-but-unreported
// before we give up on the carrier. Real SMSC validity periods are typically
// 24-48h; anything still silent past that is never arriving.
const DefaultValidityWindow = 48 * time.Hour

// Reconcile expires messages a carrier accepted but never reported on, and
// releases the money held against them.
//
// This exists because delivery reports are best-effort: carriers drop them,
// networks partition, and our own ingest can be down during a deploy. Without
// this, a lost report means a tenant is charged forever for a message nobody
// can prove arrived — which is exactly the billing behaviour this product is
// built to replace. Silence is treated as failure, and failure is free.
func (s *Service) Reconcile(ctx context.Context, window time.Duration, limit int) (int, error) {
	if window <= 0 {
		window = DefaultValidityWindow
	}
	if limit <= 0 {
		limit = 1000
	}

	stale, err := store.FindStaleMessages(ctx, s.ClickHouse, time.Now().UTC().Add(-window),
		ReconcileLookback, limit)
	if err != nil {
		return 0, err
	}

	// Routed through the normal settlement path rather than a bespoke one, so
	// the transition legality check and the refund rules stay identical to a
	// real carrier report arriving late.
	requests := make([]SettleRequest, len(stale))
	for i, message := range stale {
		requests[i] = SettleRequest{
			Identity: store.Identity{TenantID: message.TenantID}, To: messaging.StateExpired,
			CreatedAt: message.CreatedAt,
			Report: connector.DeliveryReport{
				MessageID: message.ID.String(), Delivered: false,
				ErrorCode: "EXPIRED", Stat: "EXPIRED", OccurredAt: time.Now().UTC(),
			},
		}
	}
	var errs []error
	if s.Settler != nil {
		errs = s.Settler.SettleMany(ctx, requests)
	} else {
		for _, request := range requests {
			errs = append(errs, s.settle(ctx, request.Identity, request.Report, request.To))
		}
	}

	expired, failures := 0, []error(nil)
	for i, err := range errs {
		if err != nil {
			// One tenant must never stall the sweep for everybody else. This is
			// not hypothetical: ClickHouse retains messages for 90 days while a
			// tenant row can be deleted long before that, so a closed account's
			// stale messages will fail to settle forever. Abandoning the whole
			// run there would leave every other tenant's held money stuck.
			failures = append(failures, fmt.Errorf("message %s (tenant %s): %w",
				stale[i].ID, stale[i].TenantID, err))
			continue
		}
		expired++
	}
	return expired, errors.Join(failures...)
}

// ReconcileLookback is how far before the validity cutoff the reconciler
// looks. Longer than its fifteen-minute interval by a wide margin, and short
// enough that a run reads hours of messages, not the whole table.
const ReconcileLookback = 6 * time.Hour
