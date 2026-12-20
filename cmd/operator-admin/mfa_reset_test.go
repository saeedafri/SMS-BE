package main

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// An operator who lost their authenticator had no way back but raw SQL
// (review 2026-12-20, finding 6). The reset clears the factor, the recovery
// codes and the sessions, and leaves an audit row.
func TestMfaResetClearsTheFactorAndIsAudited(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_ADMIN_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_ADMIN_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	email := "mfa-reset-" + uuid.NewString()[:8] + "@relay.test"
	var id uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO operator_users (email, name, password_hash, role, mfa_enabled, mfa_secret)
		VALUES ($1, 'Reset Me', 'x', 'operator', true, 'sealed:abc') RETURNING id`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO operator_recovery_codes (code_hash, operator_id)
		VALUES ($1, $2)`, []byte(uuid.NewString()), id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO operator_sessions (operator_id, token_hash, expires_at)
		VALUES ($1, $2, now() + interval '1 hour')`, id, []byte(uuid.NewString())); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	if err := resetOperatorMfa(ctx, pool, email, "operator-admin (test)"); err != nil {
		t.Fatal(err)
	}
	var enabled bool
	var secret *string
	var codes, sessions, audits int
	if err := pool.QueryRow(ctx, `
		SELECT o.mfa_enabled, o.mfa_secret,
		       (SELECT count(*) FROM operator_recovery_codes WHERE operator_id = o.id),
		       (SELECT count(*) FROM operator_sessions WHERE operator_id = o.id),
		       (SELECT count(*) FROM operator_audit_log
		         WHERE action = 'operator.mfa_reset' AND target_label = o.email)
		FROM operator_users o WHERE o.id = $1`, id).Scan(&enabled, &secret, &codes, &sessions, &audits); err != nil {
		t.Fatal(err)
	}
	if enabled || secret != nil || codes != 0 || sessions != 0 || audits != 1 {
		t.Fatalf("after reset: enabled=%v secret=%v codes=%d sessions=%d audit rows=%d",
			enabled, secret, codes, sessions, audits)
	}
	if err := resetOperatorMfa(ctx, pool, "nobody-"+email, "test"); err == nil {
		t.Fatal("resetting an operator that does not exist succeeded")
	}
}
