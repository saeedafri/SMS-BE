package api_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// Send idempotency keys go after a day; fresh ones and other scopes' keys stay
// (migration 00099, review 2026-12-20 finding 7).
func TestExpiredSendKeysArePurgedAndNothingElse(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	tenant := h.newAccount("owner")
	ctx := context.Background()
	rows := []struct {
		scope, key, age string
		kept            bool
	}{
		{"messages.send", "old-live-" + uuid.NewString(), "25 hours", false},
		{"messages.send:test", "old-test-" + uuid.NewString(), "25 hours", false},
		{"messages.send", "fresh-" + uuid.NewString(), "1 minute", true},
		{"contacts.import", "old-import-" + uuid.NewString(), "25 hours", true},
	}
	for _, row := range rows {
		if _, err := h.admin.Exec(ctx, `
			INSERT INTO idempotency_keys (tenant_id, scope, key, response, created_at)
			VALUES ($1, $2, $3, '{}'::jsonb, now() - $4::interval)`,
			tenant.TenantID, row.scope, row.key, row.age); err != nil {
			t.Fatalf("seed %s: %v", row.key, err)
		}
	}

	if err := h.server.PurgeExpiredSendKeys(ctx); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		var present bool
		if err := h.admin.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM idempotency_keys
			               WHERE tenant_id = $1 AND scope = $2 AND key = $3)`,
			tenant.TenantID, row.scope, row.key).Scan(&present); err != nil {
			t.Fatal(err)
		}
		if present != row.kept {
			t.Errorf("%s (%s, %s old): present=%v, want %v", row.key, row.scope, row.age, present, row.kept)
		}
	}
}
