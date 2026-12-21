package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/saeedafri/sms-be/internal/store"
)

// EnforceMessageRetention holds each tenant's message log to the retention it
// chose, under the legal floor (RetentionFloor, DPDP Rules r.8(3)).
//
// The setting now governs two things differently. A message's CONTENT (its
// rendered text, and the text its receipt echoes) is erased at the tenant's
// own 30, 90, 180 or 365 days. The per-message RECORD (recipient, time,
// sender, template, outcome, cost) is kept max(setting, floor) days: from the
// floor's start date (13 May 2027 by default) that is 365 days for every
// tenant, and the table's 365-day TTL then erases it by dropping whole day
// parts, with no DELETE at all. Before that date a setting below 365 still
// deletes whole rows, as it always did. The setting is read fresh every cycle,
// so a change applies to what is already stored on the next run.
//
// The hourly rollups are left alone: they hold counts, not messages, and
// deleting them would rewrite a tenant's billing history.
func (s *Server) EnforceMessageRetention(ctx context.Context) error {
	if s.OperatorDB == nil || !s.ClickHouse.Configured() {
		return nil
	}
	groups, err := store.TenantsByRetention(ctx, s.OperatorDB)
	if err != nil {
		return err
	}
	conn, err := s.clickhouse(ctx)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	var failures []error
	for days, tenants := range groups {
		plan := store.PlanRetention(now, days, s.RetentionFloor)
		if !plan.RowsBefore.IsZero() {
			removed, err := store.DeleteMessagesBefore(ctx, conn, tenants, plan.RowsBefore)
			if err != nil {
				failures = append(failures, fmt.Errorf("%d-day retention: %w", days, err))
				continue
			}
			if removed > 0 {
				s.Logger.Info("message log retention enforced", "retention_days", days,
					"tenants", len(tenants), "messages_removed", removed)
			}
		}
		if !plan.ContentBefore.IsZero() {
			erased, err := store.EraseMessageContentBefore(ctx, conn, tenants, plan.ContentBefore)
			if err != nil {
				failures = append(failures, fmt.Errorf("%d-day content retention: %w", days, err))
				continue
			}
			if erased > 0 {
				s.Logger.Info("message content retention enforced", "retention_days", days,
					"tenants", len(tenants), "messages_erased", erased)
			}
		}
	}
	return errors.Join(failures...)
}

// PurgeExpiredLogs removes every log row older than the one-year retention: the
// operator audit log, the access log, user activity, ended sessions and webhook
// deliveries. ClickHouse's own TTLs do the same for its logs.
func (s *Server) PurgeExpiredLogs(ctx context.Context) error {
	removed, err := store.PurgeExpiredLogs(ctx, s.DB)
	if err != nil {
		return err
	}
	for log, n := range removed {
		if n > 0 {
			s.Logger.Info("log retention enforced", "log", log, "rows_removed", n)
		}
	}
	return nil
}
