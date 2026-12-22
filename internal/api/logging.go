package api

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// requestLogger emits one structured line per request and folds it into the
// live metrics.
//
// It is deliberately not chi's built-in Logger, which writes coloured plain
// text — this pairs with the JSON slog handler so logs stay machine-readable
// and carry the request ID that middleware.RequestID assigned, which is the
// only way to correlate a user's report with a line in the log.
//
// Log LEVEL carries meaning, so that filtering by level is a useful triage
// step rather than noise reduction:
//
//	ERROR  the server failed (5xx) — always someone's problem
//	WARN   the request was refused (4xx) or was abnormally slow
//	INFO   normal traffic
//
// Successful requests on the two hot routes can be sampled; see
// RequestLogSuccessSample.
func requestLogger(logger *slog.Logger, metrics *Metrics) func(http.Handler) http.Handler {
	return requestLoggerSampled(logger, metrics, RequestLogSuccessSample)
}

// RequestLogSuccessSample is REQUEST_LOG_SUCCESS_SAMPLE: keep 1 line in this
// many successful (2xx, not slow) requests on the hot routes, POST
// /v1/messages and POST /v1/carrier-webhooks/... Set once at boot, before
// NewRouter. 1, the default, logs every request, as before.
//
// Why it exists: every RCS message costs ~2.3 request lines (its send and
// about 1.3 carrier webhooks). Each line is built here, written to stdout
// (and from there through Docker's json-file driver, in dockerd), and written
// to ClickHouse's server_log, whose parts are rewritten ~54 times by merges
// and kept 365 days. Together that was 5–8% of a 2-core box at ~2,200 msg/s
// (22 Dec 2026, bottlenecks.md #4), for lines that say only "202".
//
// Why the default is still 1: these lines may be the "logs of the
// processing" that CERT-In's directions (180 days) and DPDP Rules 2025
// r.8(3) (one year) expect kept. Sampling them needs legal sign-off first;
// the message rows in ClickHouse keep every message either way.
//
// Never sampled: refusals and failures (4xx, 5xx), slow requests, and every
// other route. Metrics count every request whatever is logged. stdout and
// server_log are one slog chain (cmd/control-api), so both keep the same
// lines; a kept line carries sampled_1_in so counts can be scaled back up.
var RequestLogSuccessSample = 1

// requestLoggerSampled is requestLogger keeping 1 in sample successful lines
// on the hot routes.
func requestLoggerSampled(logger *slog.Logger, metrics *Metrics, sample int) func(http.Handler) http.Handler {
	var seen [2]atomic.Uint64 // per hot route, so neither starves the other
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			wrapped := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			// The first bytes of a refusal are kept so its own error code and
			// message land on its log line: "422" alone says a request failed,
			// not why. Only a refusal's: the status is written before the
			// body, and buffering every 202 cost an allocation per send.
			body := &cappedBuffer{limit: 2048, status: wrapped.Status}
			wrapped.Tee(body)
			started := time.Now()

			// Authentication runs after this middleware on a derived context,
			// so it reports the caller back through this holder.
			fields := &callerFields{clientIP: clientIP(r)}
			r = r.WithContext(context.WithValue(r.Context(), callerKey{}, fields))

			next.ServeHTTP(wrapped, r)

			duration := time.Since(started)
			status := wrapped.Status()
			requestID := middleware.GetReqID(r.Context())

			// The route pattern, not the raw path: /v1/campaigns/{id} rather
			// than a thousand distinct paths, one per campaign id. Without
			// this, per-route metrics are unusable and the log is unfilterable.
			//
			// A path that matched no route has no pattern. It goes to the log
			// as typed, but to the metrics as one "unmatched" key: /metrics is
			// public and its route table is never pruned, so keying it by raw
			// path let anyone grow server memory without limit and have any
			// text they chose echoed back.
			route := r.URL.Path
			metricsRoute := "unmatched"
			if pattern := chiRoutePattern(r); pattern != "" {
				route, metricsRoute = pattern, pattern
			}

			metrics.Record(r.Method, metricsRoute, status, duration, requestID, "")

			if logger == nil {
				return
			}
			slow := duration >= slowRequestThreshold
			hot := hotRoute(r.Method, route)
			sampled := sample > 1 && status < 400 && !slow && hot >= 0 && fields.internalError == ""
			if sampled && seen[hot].Add(1)%uint64(sample) != 1 {
				// Not this one: nothing more is built for it.
				return
			}
			// A path that carries a secret (an unsubscribe link, a carrier's
			// webhook token) is logged as its route pattern only. Before, only
			// the ClickHouse copy did this, and stdout kept the token.
			path := r.URL.Path
			if strings.Contains(route, "{token}") {
				path = route
			}
			attrs := []any{
				"method", r.Method,
				"path", path,
				"route", route,
				"status", status,
				"bytes", wrapped.BytesWritten(),
				"duration_ms", float64(duration.Microseconds()) / 1000,
				"request_id", requestID,
				"client_ip", clientIP(r),
				"user_agent", truncate(r.UserAgent(), 200),
			}
			if r.URL.RawQuery != "" {
				attrs = append(attrs, "query", truncate(maskPersonal(r.URL.RawQuery), 500))
			}
			// Tenant on every line. During an incident the first question is
			// almost always "is this one customer or everyone", and without
			// this it cannot be answered from the logs at all.
			if fields.auth != "" {
				attrs = append(attrs, "auth", fields.auth)
			}
			if fields.tenantID != "" {
				attrs = append(attrs, "tenant_id", fields.tenantID)
			}
			if fields.userID != "" {
				attrs = append(attrs, "user_id", fields.userID)
			}
			if fields.operator != "" {
				attrs = append(attrs, "operator", fields.operator)
			}
			if status >= 400 {
				var envelope struct {
					Error struct {
						Code    string `json:"code"`
						Message string `json:"message"`
					} `json:"error"`
				}
				if json.Unmarshal(body.Bytes(), &envelope) == nil && envelope.Error.Code != "" {
					attrs = append(attrs, "error_code", envelope.Error.Code,
						"error_message", truncate(envelope.Error.Message, 500))
				}
			}
			if fields.internalError != "" {
				attrs = append(attrs, "internal_error", truncate(fields.internalError, 1000))
			}
			if slow {
				attrs = append(attrs, "slow", true)
			}
			if sampled {
				attrs = append(attrs, "sampled_1_in", sample)
			}

			switch {
			case status >= 500:
				logger.Error("request failed", attrs...)
			case status >= 400, slow:
				logger.Warn("request refused or slow", attrs...)
			default:
				logger.Info("request", attrs...)
			}
		})
	}
}

// hotRoute is 0 for the send API and 1 for the carrier webhooks, the two
// routes with a line per message and the only ones that may be sampled; -1
// for any other.
func hotRoute(method, route string) int {
	switch {
	case method != http.MethodPost:
		return -1
	case route == "/v1/messages":
		return 0
	case strings.HasPrefix(route, "/v1/carrier-webhooks/"):
		return 1
	}
	return -1
}

// chiRoutePattern returns the matched route template once routing has run.
func chiRoutePattern(r *http.Request) string {
	if rctx := chi.RouteContext(r.Context()); rctx != nil {
		return rctx.RoutePattern()
	}
	return ""
}

// callerFields is what authentication and error handling learn about a request
// after the logger has already started it.
type callerFields struct {
	auth, tenantID, userID, operator, internalError, clientIP string
}

type callerKey struct{}

func noteCaller(ctx context.Context, auth, tenantID, userID, operator string) {
	if fields, ok := ctx.Value(callerKey{}).(*callerFields); ok {
		fields.auth, fields.tenantID, fields.userID, fields.operator = auth, tenantID, userID, operator
	}
}

func noteInternalError(ctx context.Context, err error) {
	if fields, ok := ctx.Value(callerKey{}).(*callerFields); ok && err != nil {
		fields.internalError = err.Error()
	}
}

// cappedBuffer keeps the first limit bytes written to it and discards the
// rest. With status set, it keeps nothing of a response below 400.
type cappedBuffer struct {
	bytes.Buffer
	limit  int
	status func() int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.status != nil && b.status() < 400 {
		return len(p), nil
	}
	if room := b.limit - b.Len(); room > 0 {
		if len(p) > room {
			b.Buffer.Write(p[:room])
		} else {
			b.Buffer.Write(p)
		}
	}
	return len(p), nil
}

// Searches put phone numbers and email addresses in query strings
// (?recipient=, ?to=, ?q=). Logs keep the last four digits and the email's
// domain: enough to follow an incident, not enough to identify a person.
var (
	phoneDigits = regexp.MustCompile(`(=|,|\+|%2[BbCc])\d{6,}(\d{4})`)
	emailLocal  = regexp.MustCompile(`[^&=?]+(@|%40)`)
)

func maskPersonal(query string) string {
	return emailLocal.ReplaceAllString(phoneDigits.ReplaceAllString(query, "$1******$2"), "***$1")
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "…"
}
