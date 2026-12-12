package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// adminOperator signs in a fresh admin operator, so tests that start and stop
// impersonation never revoke each other's sessions.
func (h *harness) adminOperator() (token, email string) {
	h.t.Helper()
	email = "imp-" + uuid.NewString()[:8] + "@relay.internal"
	token = h.operatorTokenAs(email, "admin")
	h.t.Cleanup(func() {
		_, _ = h.admin.Exec(context.Background(), `DELETE FROM operator_users WHERE email = $1`, email)
	})
	return token, email
}

func (h *harness) impersonate(operatorToken string, tenantID uuid.UUID) string {
	h.t.Helper()
	res := h.doWithHeaders(http.MethodPost, "/v1/operator/tenants/"+tenantID.String()+"/impersonate",
		operatorToken, nil, map[string]string{"User-Agent": "support-browser/1.0"})
	if res.Code != http.StatusOK {
		h.t.Fatalf("impersonate = %d\n%s", res.Code, res.Body)
	}
	var body struct {
		Token      string `json:"token"`
		TenantID   string `json:"tenantId"`
		TenantName string `json:"tenantName"`
	}
	res.decode(h.t, &body)
	if body.Token == "" || body.TenantID != tenantID.String() || body.TenantName == "" {
		h.t.Fatalf("impersonation body = %s", res.Body)
	}
	return body.Token
}

// accessEvents lists one tenant's access_log rows for this operator, oldest
// first, as "event|detail".
func (h *harness) accessEvents(actorEmail string, tenantID uuid.UUID) []string {
	h.t.Helper()
	rows, err := h.admin.Query(context.Background(), `
		SELECT event || '|' || detail || '|' || client_ip || '|' || user_agent || '|' || subject_email
		FROM access_log WHERE actor_email = $1 AND tenant_id = $2
		ORDER BY occurred_at, event`, actorEmail, tenantID)
	if err != nil {
		h.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			h.t.Fatal(err)
		}
		out = append(out, line)
	}
	return out
}

// An admin signs in as a tenant's owner: the token acts as the owner, says who
// is behind it, never appears in the owner's own session list, and every step
// is recorded with the operator's name, address and browser.
func TestImpersonationActsAsTheOwnerAndIsRecorded(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	owner := h.newAccount("owner")
	opToken, opEmail := h.adminOperator()

	token := h.impersonate(opToken, owner.TenantID)

	var me struct {
		TenantID       string `json:"tenantId"`
		Email          string `json:"email"`
		Role           string `json:"role"`
		ImpersonatedBy *struct {
			OperatorName string `json:"operatorName"`
		} `json:"impersonatedBy"`
	}
	res := h.do(http.MethodGet, "/v1/me", token, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("GET /v1/me = %d\n%s", res.Code, res.Body)
	}
	res.decode(t, &me)
	if me.TenantID != owner.TenantID.String() || me.Email != owner.Email || me.Role != "owner" {
		t.Errorf("me = %s, want the owner of %s", res.Body, owner.TenantID)
	}
	if me.ImpersonatedBy == nil || me.ImpersonatedBy.OperatorName != "Harness Ops" {
		t.Errorf("impersonatedBy = %s, want operatorName Harness Ops", res.Body)
	}

	// The owner's own session carries no impersonatedBy.
	plain := h.do(http.MethodGet, "/v1/me", owner.Token, nil)
	if strings.Contains(string(plain.Body), "impersonatedBy") {
		t.Errorf("owner's own /v1/me names an impersonator: %s", plain.Body)
	}
	if res := h.do(http.MethodGet, "/v1/campaigns", token, nil); res.Code != http.StatusOK {
		t.Errorf("GET /v1/campaigns as support = %d\n%s", res.Code, res.Body)
	}

	var sessions []struct {
		ID string `json:"id"`
	}
	list := h.do(http.MethodGet, "/v1/sessions", owner.Token, nil)
	list.decode(t, &sessions)
	if len(sessions) != 1 {
		t.Errorf("owner sees %d sessions, want only their own: %s", len(sessions), list.Body)
	}

	// An impersonation token is never an operator credential.
	if res := h.do(http.MethodGet, "/v1/operator/tenants", token, nil); res.Code != http.StatusUnauthorized {
		t.Errorf("operator route with an impersonation token = %d, want 401", res.Code)
	}

	events := h.accessEvents(opEmail, owner.TenantID)
	joined := strings.Join(events, "\n")
	for _, fragment := range []string{
		"impersonation.started|session ",
		"impersonation.request|GET /v1/me 200|",
		"impersonation.request|GET /v1/campaigns 200|",
		"|support-browser/1.0|" + owner.Email,
	} {
		if !strings.Contains(joined, fragment) {
			t.Errorf("access log lacks %q:\n%s", fragment, joined)
		}
	}
}

// Credentials, team, keys, hooks and the rest of the contract's list answer
// 403 forbidden_while_impersonating and change nothing; the refusal is
// recorded too.
func TestImpersonationRefusesTheOwnersCredentials(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	owner := h.newAccount("owner")
	opToken, opEmail := h.adminOperator()
	token := h.impersonate(opToken, owner.TenantID)

	refused := []struct{ method, path string }{
		{http.MethodPatch, "/v1/auth/password"},
		{http.MethodPost, "/v1/auth/mfa/enroll"},
		{http.MethodPost, "/v1/team/invite"},
		{http.MethodPost, "/v1/developer/api-keys"},
		{http.MethodDelete, "/v1/developer/webhooks/" + uuid.NewString()},
		{http.MethodDelete, "/v1/sessions/" + uuid.NewString()},
	}
	for _, route := range refused {
		res := h.do(route.method, route.path, token, map[string]any{
			"currentPassword": "test-password-123", "newPassword": "a-new-password-456",
			"email": "x@example.test", "role": "admin", "name": "k", "scopes": []string{"send:sms"},
		})
		if res.Code != http.StatusForbidden || res.errorCode(t) != "forbidden_while_impersonating" {
			t.Errorf("%s %s = %d %s, want 403 forbidden_while_impersonating",
				route.method, route.path, res.Code, res.Body)
		}
	}
	// Path spellings chi does not route never reach the handler either.
	for _, path := range []string{"/v1/auth/password/", "//v1/auth/password", "/v1/auth/%70assword"} {
		res := h.do(http.MethodPatch, path, token, map[string]any{
			"currentPassword": "test-password-123", "newPassword": "a-new-password-456"})
		if res.Code < 400 {
			t.Errorf("PATCH %s = %d, want a refusal", path, res.Code)
		}
	}
	// The password did not change: the owner still signs in with the old one.
	login := h.do(http.MethodPost, "/v1/auth/login", "",
		map[string]any{"email": owner.Email, "password": "test-password-123"})
	if login.Code != http.StatusOK {
		t.Errorf("owner login after refused change = %d\n%s", login.Code, login.Body)
	}
	// Money and sends are not on the list.
	if res := h.do(http.MethodGet, "/v1/wallet/balances", token, nil); res.Code != http.StatusOK {
		t.Errorf("GET /v1/wallet/balances as support = %d, want 200 (owner-level)", res.Code)
	}
	events := strings.Join(h.accessEvents(opEmail, owner.TenantID), "\n")
	if !strings.Contains(events, "impersonation.request|PATCH /v1/auth/password 403|") {
		t.Errorf("refused password change not recorded:\n%s", events)
	}
}

// Only an admin may start; the tenant must exist; a second start revokes the
// first; stop revokes, records, and is a 204 even with nothing to stop.
func TestImpersonationLifecycle(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	owner := h.newAccount("owner")
	other := h.newAccount("owner")
	opToken, opEmail := h.adminOperator()

	path := "/v1/operator/tenants/" + owner.TenantID.String() + "/impersonate"
	if res := h.do(http.MethodPost, path, "", nil); res.Code != http.StatusUnauthorized {
		t.Errorf("no bearer = %d, want 401", res.Code)
	}
	if res := h.do(http.MethodPost, path, owner.Token, nil); res.Code != http.StatusUnauthorized {
		t.Errorf("customer bearer = %d, want 401", res.Code)
	}
	plainEmail := "imp-plain-" + uuid.NewString()[:8] + "@relay.internal"
	plain := h.operatorTokenAs(plainEmail, "operator")
	t.Cleanup(func() {
		_, _ = h.admin.Exec(context.Background(), `DELETE FROM operator_users WHERE email = $1`, plainEmail)
	})
	if res := h.do(http.MethodPost, path, plain, nil); res.Code != http.StatusForbidden || res.errorCode(t) != "forbidden" {
		t.Errorf("plain operator = %d %s, want 403 forbidden", res.Code, res.Body)
	}
	for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
		if res := h.do(http.MethodPost, "/v1/operator/tenants/"+id+"/impersonate", opToken, nil); res.Code != http.StatusNotFound {
			t.Errorf("tenant %s = %d, want 404", id, res.Code)
		}
	}

	first := h.impersonate(opToken, owner.TenantID)
	second := h.impersonate(opToken, other.TenantID)
	if res := h.do(http.MethodGet, "/v1/me", first, nil); res.Code != http.StatusUnauthorized {
		t.Errorf("first token after a second start = %d, want 401", res.Code)
	}
	if res := h.do(http.MethodGet, "/v1/me", second, nil); res.Code != http.StatusOK {
		t.Errorf("second token = %d, want 200", res.Code)
	}

	// Any operator may stop, admin or not.
	if res := h.do(http.MethodDelete, "/v1/operator/impersonation", opToken, nil); res.Code != http.StatusNoContent {
		t.Fatalf("stop = %d\n%s", res.Code, res.Body)
	}
	if res := h.do(http.MethodGet, "/v1/me", second, nil); res.Code != http.StatusUnauthorized {
		t.Errorf("token after stop = %d, want 401", res.Code)
	}
	if res := h.do(http.MethodDelete, "/v1/operator/impersonation", plain, nil); res.Code != http.StatusNoContent {
		t.Errorf("stop with nothing active = %d, want 204", res.Code)
	}
	if res := h.do(http.MethodDelete, "/v1/operator/impersonation", "", nil); res.Code != http.StatusUnauthorized {
		t.Errorf("stop without a bearer = %d, want 401", res.Code)
	}

	firstEvents := strings.Join(h.accessEvents(opEmail, owner.TenantID), "\n")
	if !strings.Contains(firstEvents, "impersonation.stopped|session ") ||
		!strings.Contains(firstEvents, "replaced by a new session") {
		t.Errorf("first session's end not recorded:\n%s", firstEvents)
	}
	secondEvents := strings.Join(h.accessEvents(opEmail, other.TenantID), "\n")
	if !strings.Contains(secondEvents, "stopped by the operator") {
		t.Errorf("stop not recorded:\n%s", secondEvents)
	}

	// An operator demoted mid-session loses the token at once.
	third := h.impersonate(opToken, owner.TenantID)
	if _, err := h.admin.Exec(context.Background(),
		`UPDATE operator_users SET role = 'operator' WHERE email = $1`, opEmail); err != nil {
		t.Fatal(err)
	}
	if res := h.do(http.MethodGet, "/v1/me", third, nil); res.Code != http.StatusUnauthorized {
		t.Errorf("token of a demoted operator = %d, want 401", res.Code)
	}
}

// Signing out with an impersonation token ends that support session, records
// it as stopped, and leaves the owner's own session alone.
func TestSigningOutOfAnImpersonationStopsIt(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	owner := h.newAccount("owner")
	opToken, opEmail := h.adminOperator()
	token := h.impersonate(opToken, owner.TenantID)

	if res := h.do(http.MethodPost, "/v1/auth/logout", token, nil); res.Code != http.StatusNoContent {
		t.Fatalf("logout = %d\n%s", res.Code, res.Body)
	}
	if res := h.do(http.MethodGet, "/v1/me", token, nil); res.Code != http.StatusUnauthorized {
		t.Errorf("support token after logout = %d, want 401", res.Code)
	}
	if res := h.do(http.MethodGet, "/v1/me", owner.Token, nil); res.Code != http.StatusOK {
		t.Errorf("owner's own session after support logout = %d, want 200", res.Code)
	}
	if res := h.do(http.MethodGet, "/v1/operator/me", opToken, nil); res.Code != http.StatusOK {
		t.Errorf("operator's own session after support logout = %d, want 200", res.Code)
	}
	events := strings.Join(h.accessEvents(opEmail, owner.TenantID), "\n")
	if !strings.Contains(events, "signed out of the tenant") {
		t.Errorf("logout not recorded as a stop:\n%s", events)
	}
}
