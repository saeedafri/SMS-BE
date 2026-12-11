package sending

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saeedafri/sms-be/internal/store"
)

// StuckCampaignWindow is how long a campaign may sit at 'sending' before the
// sweep decides nothing is still working on it.
//
// Generous on purpose: a large list legitimately takes a while to fan out, and
// landing a campaign that is still running would report it finished while
// messages were still leaving. Fifteen minutes is far longer than any fan-out
// this platform does today and far shorter than the days a genuinely stuck one
// would otherwise sit there.
const StuckCampaignWindow = 15 * time.Minute

// ReconcileStuckCampaigns lands campaigns whose fan-out never finished.
//
// Fan-out marks 'sending', sends, then marks a terminal status. Anything that
// stops it in between — a ClickHouse error mid-page, a deploy, a panic — leaves
// the row at 'sending' with no process left to move it, and the customer's
// campaign shows as sending forever.
//
// The verdict comes from the messages actually recorded, not from a guess: a
// campaign that got some of its messages out really did send, and one that got
// none out really did fail. Same rule fan-out itself applies when it completes
// normally, so a reconciled campaign is indistinguishable from one that landed
// on its own.
//
// notifier is optional; when set it hears about each campaign landed.
//
// tenants is the operator pool, used ONLY to enumerate tenant ids — campaigns
// carry no operator policy, so every campaign read and write below still goes
// through the ordinary tenant-scoped pool.
func ReconcileStuckCampaigns(ctx context.Context, tenants, db *pgxpool.Pool,
	clickhouse driver.Conn, window time.Duration, limit int,
	notifier ...CampaignNotifier) (int, error) {

	if window <= 0 {
		window = StuckCampaignWindow
	}
	if limit <= 0 {
		limit = 100
	}
	cutoff := time.Now().UTC().Add(-window)

	// ponytail: one query per tenant per tick. Fine at this scale; if the
	// tenant count ever makes this hurt, give campaigns an operator read policy
	// and do it in a single cross-tenant query.
	rows, err := store.AllTenantIDs(ctx, tenants)
	if err != nil {
		return 0, err
	}

	landed, failures := 0, []error(nil)
	for _, tenantID := range rows {
		identity := store.Identity{TenantID: tenantID}
		stuck, err := store.FindStuckCampaigns(ctx, db, identity, cutoff, limit)
		if err != nil {
			// One tenant must never stall the sweep for everybody else.
			failures = append(failures, fmt.Errorf("tenant %s: %w", tenantID, err))
			continue
		}
		for _, campaign := range stuck {
			// A process that can fan campaigns out in the background resumes a
			// stuck one from its cursor instead: landing it would call a
			// campaign "sent" with most of its list never reached.
			if resumer := resumerOf(notifier); resumer != nil {
				if resumer.ContinueCampaign(ctx, tenantID, campaign.ID) {
					landed++
				}
				continue
			}
			counts, err := store.CountCampaignMessages(ctx, clickhouse, tenantID, campaign.ID)
			if err != nil {
				failures = append(failures, fmt.Errorf("campaign %s: %w", campaign.ID, err))
				continue
			}
			status := "sent"
			if counts.Queued+counts.Sent+counts.Delivered == 0 {
				status = "failed"
			}
			if err := store.SetCampaignStatus(ctx, db, identity, campaign.ID, status); err != nil {
				failures = append(failures, fmt.Errorf("campaign %s: %w", campaign.ID, err))
				continue
			}
			landed++
			for _, n := range notifier {
				n.CampaignStatusChanged(ctx, tenantID, campaign.ID)
			}
		}
	}
	return landed, errors.Join(failures...)
}

// CampaignResumer continues a campaign another process left 'sending'.
type CampaignResumer interface {
	ContinueCampaign(ctx context.Context, tenantID, campaignID uuid.UUID) bool
}

func resumerOf(notifiers []CampaignNotifier) CampaignResumer {
	for _, n := range notifiers {
		if resumer, ok := n.(CampaignResumer); ok {
			return resumer
		}
	}
	return nil
}
