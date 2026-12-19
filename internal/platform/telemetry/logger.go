// Package telemetry builds the process-wide structured logger. Output is JSON
// so production logs are machine-readable from the first commit rather than
// after someone regrets plain text.
package telemetry

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

// Redacted is what a secret's value becomes in every log.
const Redacted = "[redacted]"

// MailFallbackTokenKey carries a verification or password-reset token to
// stdout, and only while no mail provider is configured: then the log is the
// one way the link reaches anyone. It is not in secretKeys, so stdout keeps it;
// ClickHouse, kept a year and readable by anyone who can query it, never does.
// A named key rather than "token" so the exception is visible at the call site.
const MailFallbackTokenKey = "mail_fallback_token"

// secretKeys are attributes no log keeps: credentials, and hashes of what may
// be a password typed into the email box. Matched on the attribute's own name,
// whatever group it is nested in.
var secretKeys = map[string]bool{
	"token": true, "password": true, "secret": true, "otp": true,
	"authorization": true, "email_hash": true,
}

// IsSecretKey says whether an attribute's value must never be written. key may
// be a dotted path ("request.token"); only its last part is judged.
func IsSecretKey(key string) bool {
	if i := strings.LastIndexByte(key, '.'); i >= 0 {
		key = key[i+1:]
	}
	return secretKeys[strings.ToLower(key)]
}

// redactSecrets is the stdout handler's ReplaceAttr. Until it existed only the
// ClickHouse copy was redacted, and the same credential sat in docker's own log
// files on the server, which nothing rotates for a year either.
func redactSecrets(_ []string, a slog.Attr) slog.Attr {
	if IsSecretKey(a.Key) {
		return slog.String(a.Key, Redacted)
	}
	return a
}

func NewLogger(level string) *slog.Logger {
	return newLogger(os.Stdout, level)
}

func newLogger(w io.Writer, level string) *slog.Logger {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lvl, ReplaceAttr: redactSecrets}))
}
