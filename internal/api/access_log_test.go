package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// accessRows lists access_log rows written by requests carrying this browser
// string, as "event|actor_kind|actor_email|tenant|client_ip|detail".
func (h *harness) accessRows(userAgent string) []string {
	h.t.Helper()
	rows, err := h.admin.Query(context.Background(), `
		SELECT concat_ws('|', event, actor_kind, actor_email, coalesce(tenant_id::text, ''),
		                 client_ip, detail)
		FROM access_log WHERE user_agent = $1 ORDER BY occurred_at, event`, userAgent)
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

// Every way in, and every refusal, leaves a row naming who, from where, with
// what browser. A wrong password names the account; an unknown address is kept
// only as a hash.
func TestSignInsAndRefusalsAreRecorded(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	acct := h.newAccount("owner")
	browser := map[string]string{"User-Agent": "access-test/" + uuid.NewString()}

	h.doWithHeaders(http.MethodPost, "/v1/auth/login", "",
		map[string]any{"email": acct.Email, "password": "wrong-password-1"}, browser)
	unknown := "nobody-" + uuid.NewString() + "@example.test"
	h.doWithHeaders(http.MethodPost, "/v1/auth/login", "",
		map[string]any{"email": unknown, "password": "whatever-123"}, browser)
	login := h.doWithHeaders(http.MethodPost, "/v1/auth/login", "",
		map[string]any{"email": acct.Email, "password": "test-password-123"}, browser)
	var session struct {
		Session struct {
			Token string `json:"token"`
		} `json:"session"`
	}
	login.decode(t, &session)
	if session.Session.Token == "" {
		t.Fatalf("login = %d %s", login.Code, login.Body)
	}
	h.doWithHeaders(http.MethodPost, "/v1/auth/logout", session.Session.Token, nil, browser)
	h.doWithHeaders(http.MethodPost, "/v1/operator/login", "",
		map[string]any{"email": unknown, "password": "whatever-123"}, browser)

	rows := h.accessRows(browser["User-Agent"])
	tenant := acct.TenantID.String()
	want := []string{
		"login.failed|user|" + acct.Email + "||192.0.2.1|wrong_password",
		"login.failed|user|||192.0.2.1|unknown_address",
		"login.succeeded|user|" + acct.Email + "|" + tenant + "|192.0.2.1|",
		"logout|user|" + acct.Email + "|" + tenant + "|192.0.2.1|",
		"login.failed|operator|||192.0.2.1|unknown_address",
	}
	if len(rows) != len(want) {
		t.Fatalf("access rows:\n%s\nwant %d rows", strings.Join(rows, "\n"), len(want))
	}
	for i := range want {
		if !strings.HasPrefix(rows[i], want[i]) {
			t.Errorf("row %d = %q, want prefix %q", i, rows[i], want[i])
		}
	}
	if strings.Contains(strings.Join(rows, "\n"), unknown) {
		t.Errorf("an unknown address was stored in the clear:\n%s", strings.Join(rows, "\n"))
	}
}

// Rows older than 90 days go, younger ones stay, and nothing younger can be
// deleted or edited by anyone, the application role least of all.
func TestLogsAreKeptNinetyDaysAndNoLonger(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	acct := h.newAccount("owner")
	ctx := context.Background()
	marker := "retention-" + uuid.NewString()

	for _, age := range []string{"91 days", "89 days"} {
		if _, err := h.admin.Exec(ctx, `
			INSERT INTO access_log (occurred_at, event, actor_kind, detail)
			VALUES (now() - $1::interval, 'logout', 'user', $2)`, age, marker); err != nil {
			t.Fatal(err)
		}
		if _, err := h.admin.Exec(ctx, `
			INSERT INTO operator_audit_log (occurred_at, actor, action, detail)
			VALUES (now() - $1::interval, 'retention-test', 'tenant.suspend', $2)`, age, marker); err != nil {
			t.Fatal(err)
		}
		if _, err := h.admin.Exec(ctx, `
			INSERT INTO user_activity (occurred_at, tenant_id, user_name, user_email, event_type, detail)
			VALUES (now() - $1::interval, $2, 'n', 'n@example.test', 'login', $3)`,
			age, acct.TenantID, marker); err != nil {
			t.Fatal(err)
		}
	}

	// The application role runs the purge; it holds no DELETE of its own.
	if _, err := h.pool.Exec(ctx, `SELECT * FROM purge_expired_logs()`); err != nil {
		t.Fatalf("purge as the application role: %v", err)
	}
	for _, table := range []string{"access_log", "operator_audit_log", "user_activity"} {
		var old, young int
		if err := h.admin.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE occurred_at < now() - interval '90 days'),
			       count(*) FILTER (WHERE occurred_at >= now() - interval '90 days')
			FROM `+table+` WHERE detail = $1`, marker).Scan(&old, &young); err != nil {
			t.Fatal(err)
		}
		if old != 0 || young != 1 {
			t.Errorf("%s after purge: %d old, %d young; want 0 and 1", table, old, young)
		}
	}

	for _, table := range []string{"access_log", "operator_audit_log"} {
		if _, err := h.admin.Exec(ctx, `DELETE FROM `+table+` WHERE detail = $1`, marker); err == nil ||
			!strings.Contains(err.Error(), "append-only") {
			t.Errorf("deleting a young %s row = %v, want append-only refusal", table, err)
		}
		if _, err := h.admin.Exec(ctx, `UPDATE `+table+` SET detail = 'x' WHERE detail = $1`, marker); err == nil {
			t.Errorf("editing a %s row succeeded", table)
		}
		if _, err := h.pool.Exec(ctx, `DELETE FROM `+table+` WHERE detail = $1`, marker); err == nil ||
			!strings.Contains(err.Error(), "permission denied") {
			t.Errorf("application role deleting %s = %v, want permission denied", table, err)
		}
	}
}
