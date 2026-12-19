package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/saeedafri/sms-be/internal/store"
)

// users.mfa_secret held the base32 an authenticator reads, so a database dump
// was every account's second factor. What is stored now is sealed, and the
// account still signs in with it.
func TestATOTPSecretIsStoredSealed(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	acct := h.newAccount("owner")
	secret := h.enableMfa(t, acct)

	var stored string
	if err := h.admin.QueryRow(context.Background(),
		`SELECT mfa_secret FROM users WHERE id = $1`, acct.UserID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, "sealed:") || strings.Contains(stored, secret) {
		t.Fatalf("users.mfa_secret = %q, want a sealed value that does not contain the secret", stored)
	}
	if res := h.do(http.MethodPost, "/v1/auth/mfa/disable", acct.Token,
		map[string]string{"code": currentTOTP(t, secret)}); res.Code != http.StatusNoContent {
		t.Errorf("disable with a current code = %d %s, want 204", res.Code, res.Body)
	}
}

// The database refuses a plaintext secret from any writer, and the boot step
// seals the rows written before the rule existed. Run in a transaction that
// drops the rule only for itself and rolls everything back.
func TestTheBootStepSealsPlaintextTOTPSecrets(t *testing.T) {
	h := newHarness(t)
	acct := h.newAccount("owner")
	ctx := context.Background()
	const legacy = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"

	if _, err := h.admin.Exec(ctx, `UPDATE users SET mfa_secret = $2 WHERE id = $1`,
		acct.UserID, legacy); err == nil || !strings.Contains(err.Error(), "users_mfa_secret_sealed") {
		t.Fatalf("plaintext write = %v, want the check constraint to refuse it", err)
	}

	tx, err := h.admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `ALTER TABLE users DROP CONSTRAINT users_mfa_secret_sealed`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET mfa_secret = $2 WHERE id = $1`,
		acct.UserID, legacy); err != nil {
		t.Fatal(err)
	}
	sealed, err := store.SealLegacyMfaSecrets(ctx, tx, h.server.Secrets)
	if err != nil || sealed < 1 {
		t.Fatalf("sealed %d, %v", sealed, err)
	}
	var stored string
	if err := tx.QueryRow(ctx, `SELECT mfa_secret FROM users WHERE id = $1`,
		acct.UserID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	opened, err := store.OpenMfaSecret(h.server.Secrets, stored)
	if !strings.HasPrefix(stored, "sealed:") || err != nil || opened != legacy {
		t.Fatalf("after the boot step: stored %q opens to %q (%v)", stored, opened, err)
	}
	if again, err := store.SealLegacyMfaSecrets(ctx, tx, h.server.Secrets); err != nil || again != 0 {
		t.Errorf("second run sealed %d (%v), want 0", again, err)
	}
}
