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
