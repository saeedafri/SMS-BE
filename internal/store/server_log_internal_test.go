package store

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

// A request line lands in its columns, everything else in attrs, and stdout
// still gets the whole line.
func TestServerLogKeepsEveryLineInColumns(t *testing.T) {
	var stdout bytes.Buffer
	sink := NewServerLog()
	logger := slog.New(sink.Handler(slog.NewJSONHandler(&stdout, nil))).With("component", "api")

	logger.Warn("request refused or slow", "method", "PATCH", "route", "/v1/auth/password",
		"status", 403, "duration_ms", 1.5, "request_id", "req-1", "client_ip", "192.0.2.1",
		"user_agent", "ua/1", "auth", "impersonation", "tenant_id", "t-1", "user_id", "u-1",
		"operator", "ops@relay.internal", "error_code", "forbidden_while_impersonating",
		"path", "/v1/auth/password", "error", errors.New("boom"))

	row := <-sink.rows
	got := []any{row.level, row.msg, row.method, row.route, row.status, row.durationMS,
		row.requestID, row.clientIP, row.userAgent, row.auth, row.tenantID, row.userID,
		row.operator, row.errorCode}
	want := []any{"WARN", "request refused or slow", "PATCH", "/v1/auth/password", uint16(403),
		float32(1.5), "req-1", "192.0.2.1", "ua/1", "impersonation", "t-1", "u-1",
		"ops@relay.internal", "forbidden_while_impersonating"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("column %d = %v, want %v", i, got[i], want[i])
		}
	}
	for _, fragment := range []string{`"component":"api"`, `"path":"/v1/auth/password"`, `"error":"boom"`} {
		if !strings.Contains(row.attrs, fragment) {
			t.Errorf("attrs %s lacks %s", row.attrs, fragment)
		}
	}
	if !strings.Contains(stdout.String(), `"route":"/v1/auth/password"`) {
		t.Errorf("stdout lost the line: %s", stdout.String())
	}
}

// Credentials stay out of ClickHouse, a token in a path is kept as its route,
// and a value of an unexpected kind never panics.
func TestServerLogKeepsSecretsOut(t *testing.T) {
	sink := NewServerLog()
	logger := slog.New(sink.Handler(slog.NewJSONHandler(&bytes.Buffer{}, nil)))
	logger.Info("request", "route", "/v1/public/unsubscribe/{token}",
		"path", "/v1/public/unsubscribe/abc123secret", "token", "reset-token-1",
		"email_hash", "deadbeef", "status", "sent", "duration_ms", "slow")
	row := <-sink.rows
	for _, secret := range []string{"abc123secret", "reset-token-1", "deadbeef"} {
		if strings.Contains(row.attrs, secret) {
			t.Errorf("attrs keep %q: %s", secret, row.attrs)
		}
	}
	if row.status != 0 || !strings.Contains(row.attrs, `"status":"sent"`) {
		t.Errorf("string status = %d, attrs %s", row.status, row.attrs)
	}
}

// A full queue drops lines from ClickHouse rather than blocking the caller.
func TestServerLogNeverBlocksTheCaller(t *testing.T) {
	sink := &ServerLog{rows: make(chan serverLogRow, 1)}
	logger := slog.New(sink.Handler(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	logger.Info("one")
	logger.Info("two")
	logger.Info("three")
	if sink.Dropped() != 2 {
		t.Errorf("dropped = %d, want 2", sink.Dropped())
	}
}
