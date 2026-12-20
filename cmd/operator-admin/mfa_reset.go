package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// mfaReset clears an operator's second factor so they can enrol a new one.
//
// Operator MFA is required, and there was no way back for an operator who
// lost their authenticator and recovery codes, or whose secret no longer
// opens after CONNECTION_ENCRYPTION_KEY changed: disabling needs a current
// code, so the only recovery was raw SQL (review 2026-12-20, finding 6).
// A shell on the box is already the strongest boundary in the deployment, so
// the reset lives here, behind a typed confirmation, and is written to the
// operator audit log.
func mfaReset(ctx context.Context, pool *pgxpool.Pool, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	var enabled bool
	err := pool.QueryRow(ctx, `SELECT mfa_enabled FROM operator_users WHERE email = $1`,
		email).Scan(&enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("no operator with email %s", email)
	}
	if err != nil {
		return err
	}
	state := "has no second factor enrolled"
	if enabled {
		state = "has a second factor enabled"
	}
	if !confirm(fmt.Sprintf("%s %s. Remove it, its recovery codes and every session, "+
		"so they must enrol again at next sign-in?", email, state)) {
		return errors.New("not confirmed; nothing changed")
	}
	if err := resetOperatorMfa(ctx, pool, email, cliActor()); err != nil {
		return err
	}
	fmt.Printf("second factor removed for %s; sessions revoked; they enrol again at next sign-in\n", email)
	return nil
}

// resetOperatorMfa does the reset in one transaction, audit row included, so
// a reset that happened is always on record.
func resetOperatorMfa(ctx context.Context, pool *pgxpool.Pool, email, actor string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var operatorID string
	err = tx.QueryRow(ctx, `
		UPDATE operator_users SET mfa_enabled = false, mfa_secret = NULL
		WHERE email = $1 RETURNING id::text`, email).Scan(&operatorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("no operator with email %s", email)
	}
	if err != nil {
		return fmt.Errorf("reset mfa: %w", err)
	}
	for _, stmt := range []string{
		`DELETE FROM operator_recovery_codes WHERE operator_id = $1`,
		// Whoever held a session may be who took the factor; they sign in again.
		`DELETE FROM operator_sessions WHERE operator_id = $1`,
	} {
		if _, err := tx.Exec(ctx, stmt, operatorID); err != nil {
			return fmt.Errorf("reset mfa: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO operator_audit_log (actor, action, target_label, detail)
		VALUES ($1, 'operator.mfa_reset', $2, 'second factor, recovery codes and sessions removed by operator-admin')`,
		actor, email); err != nil {
		return fmt.Errorf("reset mfa: audit: %w", err)
	}
	return tx.Commit(ctx)
}

// cliActor names who ran the CLI in the audit log: the login behind sudo,
// else the shell user.
func cliActor() string {
	for _, name := range []string{"SUDO_USER", "USER", "LOGNAME"} {
		if user := strings.TrimSpace(os.Getenv(name)); user != "" {
			return "operator-admin (" + user + ")"
		}
	}
	return "operator-admin"
}
