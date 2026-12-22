// Package telemetry builds the process-wide structured logger. Output is JSON
// so production logs are machine-readable from the first commit rather than
// after someone regrets plain text.
package telemetry

import (
	"io"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"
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

// Scrub is what a log keeps of an attribute that is personal or carries a
// credential inside it, and whether it changed. Two kinds, judged by the
// attribute's own name:
//
//   - A URL or DSN ("url", "dsn", "*_url", "*_dsn") keeps everything but its
//     password. CLICKHOUSE_URL carries one, and the ClickHouse pool logged it
//     in full on every dial failure, to docker's logs and to server_log, which
//     is kept a year (review 2026-12-20, finding 12).
//   - An email address ("email", "*_email", "to") keeps its first character
//     and domain. Addresses were logged whole on sign-up, reset, invite and
//     alert mail, and kept a year: more than DPDP's minimisation allows for
//     a line whose purpose is "which mail failed".
func Scrub(key string, value slog.Value) (slog.Value, bool) {
	if i := strings.LastIndexByte(key, '.'); i >= 0 {
		key = key[i+1:]
	}
	key = strings.ToLower(key)
	if value.Kind() != slog.KindString {
		return value, false
	}
	text := value.String()
	switch {
	case key == "url" || key == "dsn" || strings.HasSuffix(key, "_url") || strings.HasSuffix(key, "_dsn"):
		if redacted, changed := RedactURL(text); changed {
			return slog.StringValue(redacted), true
		}
	case key == "email" || strings.HasSuffix(key, "_email") || key == "to":
		if strings.Contains(text, "@") {
			return slog.StringValue(MaskEmail(text)), true
		}
	}
	return value, false
}

// RedactURL is raw with any password in it replaced. A value that does not
// parse is withheld whole, since it cannot be shown to be safe.
func RedactURL(raw string) (string, bool) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return Redacted, true
	}
	if parsed.User == nil {
		return raw, false
	}
	if _, has := parsed.User.Password(); !has {
		return raw, false
	}
	return parsed.Redacted(), true
}

// MaskEmail keeps the first character of the local part and the domain.
func MaskEmail(email string) string {
	local, domain, found := strings.Cut(strings.TrimSpace(email), "@")
	if !found || local == "" {
		return "***"
	}
	return local[:1] + "***@" + domain
}

// redactSecrets is the stdout handler's ReplaceAttr. Until it existed only the
// ClickHouse copy was redacted, and the same credential sat in docker's own log
// files on the server, which nothing rotates for a year either.
func redactSecrets(_ []string, a slog.Attr) slog.Attr {
	if IsSecretKey(a.Key) {
		return slog.String(a.Key, Redacted)
	}
	if scrubbed, changed := Scrub(a.Key, a.Value); changed {
		return slog.Attr{Key: a.Key, Value: scrubbed}
	}
	return a
}

// NewLogger is the process logger, writing JSON lines to stdout through a
// buffer (async_writer.go), and the func that writes out what is still
// buffered. Call it last on the way out: a line logged after it is still
// written, just synchronously.
func NewLogger(level string) (*slog.Logger, func()) {
	return newAsyncLogger(os.Stdout, level, asyncFlushEvery)
}

func newAsyncLogger(out io.Writer, level string, every time.Duration) (*slog.Logger, func()) {
	w := newAsyncWriter(out, every, asyncFlushAt, asyncBufferLimit)
	return slog.New(flushOnError{Handler: newHandler(w, level), w: w}), func() { w.Close() }
}

// newLogger writes each line synchronously, for tests.
func newLogger(w io.Writer, level string) *slog.Logger {
	return slog.New(newHandler(w, level))
}

func newHandler(w io.Writer, level string) slog.Handler {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		lvl = slog.LevelInfo
	}
	return slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lvl, ReplaceAttr: redactSecrets})
}
