package telemetry

import (
	"bytes"
	"strings"
	"testing"
)

// The stdout log redacted nothing: [redacted] was applied only to the
// ClickHouse copy, so a credential logged by mistake sat in docker's log files.
func TestStdoutRedactsCredentialsWhereverTheyAreNested(t *testing.T) {
	var out bytes.Buffer
	logger := newLogger(&out, "debug")
	logger.With("authorization", "Bearer sk_live_AAAA").
		WithGroup("request").
		Info("x", "token", "tok-BBBB", "password", "pw-CCCC", "Secret", "sec-DDDD",
			"otp", "123456", "email_hash", "relay:login:id:tenant:EEEE", "kind", "password_reset")
	line := out.String()
	for _, leaked := range []string{"sk_live_AAAA", "tok-BBBB", "pw-CCCC", "sec-DDDD", "123456", "EEEE"} {
		if strings.Contains(line, leaked) {
			t.Errorf("%q reached stdout: %s", leaked, line)
		}
	}
	if !strings.Contains(line, `"kind":"password_reset"`) {
		t.Errorf("an ordinary attribute was lost: %s", line)
	}
}

// With no mail provider the log is how a reset link reaches anyone, so the
// named fallback key survives stdout.
func TestTheNoMailFallbackTokenStillReachesStdout(t *testing.T) {
	var out bytes.Buffer
	newLogger(&out, "info").Info("account token issued", MailFallbackTokenKey, "tok-FFFF")
	if !strings.Contains(out.String(), "tok-FFFF") {
		t.Fatalf("fallback token missing from stdout: %s", out.String())
	}
	if IsSecretKey(MailFallbackTokenKey) {
		t.Fatal("the fallback key is redacted, so no reset link can be delivered without mail")
	}
}

// CLICKHOUSE_URL carries its password, and the pool logged it whole; email
// addresses were logged whole and kept a year (review 2026-12-20, finding 12).
func TestStdoutDropsURLPasswordsAndMasksEmails(t *testing.T) {
	var out bytes.Buffer
	newLogger(&out, "info").WithGroup("g").Info("x",
		"url", "http://relay:PASS-GGGG@clickhouse:8123/sms",
		"clickhouse_url", "clickhouse://u:PASS-HHHH@h:9000/db",
		"email", "priya.sharma@example.in", "actor_email", "ops.lead@relay.test",
		"to", "alerts.team@customer.in", "carrier_to", "+919876543210",
		"plain_url", "https://example.in/path")
	line := out.String()
	for _, leaked := range []string{"PASS-GGGG", "PASS-HHHH", "priya.sharma", "ops.lead", "alerts.team"} {
		if strings.Contains(line, leaked) {
			t.Errorf("%q reached stdout: %s", leaked, line)
		}
	}
	for _, kept := range []string{"clickhouse:8123/sms", "p***@example.in", "o***@relay.test",
		"https://example.in/path", "+919876543210"} {
		if !strings.Contains(line, kept) {
			t.Errorf("%q was lost: %s", kept, line)
		}
	}
}

func TestRedactURL(t *testing.T) {
	if got, changed := RedactURL("http://relay:secret@ch:8123/sms"); !changed ||
		strings.Contains(got, "secret") || !strings.Contains(got, "relay") {
		t.Errorf("RedactURL = %q, %v", got, changed)
	}
	if got, changed := RedactURL("http://ch:8123/sms"); changed || got != "http://ch:8123/sms" {
		t.Errorf("a URL without a password changed: %q", got)
	}
	if got, _ := RedactURL("http://%zz:pw@x"); got != Redacted {
		t.Errorf("an unparseable URL was kept: %q", got)
	}
}
