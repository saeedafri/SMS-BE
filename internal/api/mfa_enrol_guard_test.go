package api_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// A stolen session could enrol over an enabled second factor, switching it off
// and replacing it and its recovery codes with the attacker's (review
// 2026-12-20, finding 2). Enrol is refused while MFA is on, and nothing about
// the existing factor changes.
func TestEnrolOnAnEnabledUserIsRefused(t *testing.T) {
	h := newHarness(t)
	acct := h.newAccount("owner")
	h.enableMfa(t, acct)
	ctx := context.Background()
	secretBefore, codesBefore := h.userMfa(ctx, acct.UserID)

	res := h.do(http.MethodPost, "/v1/auth/mfa/enroll", acct.Token, nil)
	if res.Code != http.StatusConflict {
		t.Fatalf("enrol over an enabled factor = %d, want 409\n%s", res.Code, res.Body)
	}
	var enabled bool
	if err := h.admin.QueryRow(ctx, `SELECT mfa_enabled FROM users WHERE id = $1`,
		acct.UserID).Scan(&enabled); err != nil || !enabled {
		t.Fatalf("mfa_enabled = %v (%v): enrol switched the second factor off", enabled, err)
	}
	if secretAfter, codesAfter := h.userMfa(ctx, acct.UserID); secretAfter != secretBefore || codesAfter != codesBefore {
		t.Fatalf("enrol changed the factor: secret changed=%v, recovery codes %d -> %d",
			secretAfter != secretBefore, codesBefore, codesAfter)
	}
}

func (h *harness) userMfa(ctx context.Context, userID uuid.UUID) (string, int) {
	h.t.Helper()
	var secret string
	var codes int
	if err := h.admin.QueryRow(ctx, `
		SELECT coalesce(u.mfa_secret, ''),
		       (SELECT count(*) FROM mfa_recovery_codes WHERE user_id = u.id AND used_at IS NULL)
		FROM users u WHERE u.id = $1`, userID).Scan(&secret, &codes); err != nil {
		h.t.Fatal(err)
	}
	return secret, codes
}

func TestEnrolOnAnEnabledOperatorIsRefused(t *testing.T) {
	h := newHarness(t)
	email := "mfa-guard-" + uuid.NewString()[:8] + "@relay.test"
	operator := h.operatorTokenAs(email, "admin")
	if res := h.do(http.MethodPost, "/v1/operator/mfa/enroll", operator, nil); res.Code != http.StatusOK {
		t.Fatalf("first enrol = %d\n%s", res.Code, res.Body)
	}
	if res := h.do(http.MethodPost, "/v1/operator/mfa/confirm", operator,
		map[string]any{"code": devTOTPCode}); res.Code != http.StatusOK {
		t.Fatalf("confirm = %d\n%s", res.Code, res.Body)
	}
	ctx := context.Background()
	read := func() (bool, string, int) {
		var enabled bool
		var secret string
		var codes int
		if err := h.admin.QueryRow(ctx, `
			SELECT o.mfa_enabled, coalesce(o.mfa_secret, ''),
			       (SELECT count(*) FROM operator_recovery_codes WHERE operator_id = o.id AND used_at IS NULL)
			FROM operator_users o WHERE o.email = $1`, email).Scan(&enabled, &secret, &codes); err != nil {
			t.Fatal(err)
		}
		return enabled, secret, codes
	}
	_, secretBefore, codesBefore := read()

	res := h.do(http.MethodPost, "/v1/operator/mfa/enroll", operator, nil)
	if res.Code != http.StatusConflict {
		t.Fatalf("enrol over an enabled factor = %d, want 409\n%s", res.Code, res.Body)
	}
	enabled, secretAfter, codesAfter := read()
	if !enabled || secretAfter != secretBefore || codesAfter != codesBefore {
		t.Fatalf("enrol changed the factor: enabled=%v secret changed=%v codes %d -> %d",
			enabled, secretAfter != secretBefore, codesBefore, codesAfter)
	}
}
