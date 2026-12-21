package store

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/saeedafri/sms-be/internal/platform/telemetry"
)

// ServerLog keeps every line the process logs in ClickHouse's server_log for
// one year (db/clickhouse/013). Logging never waits for it: a line that finds
// the queue full is dropped from ClickHouse and still reaches stdout.
//
// A batch ClickHouse refuses is not dropped: with a spill directory it is
// written there and offered again every spillRetry until ClickHouse takes it,
// so an outage delays the log rather than cutting a hole in it, and the queue
// keeps draining meanwhile.
type ServerLog struct {
	rows     chan serverLogRow
	dropped  atomic.Int64
	spillDir string
	// direct logs to stdout only. A ClickHouse failure reported through the
	// tee would queue a row about failing to write rows.
	direct *slog.Logger
}

type serverLogRow struct {
	at                                   time.Time
	level, msg, requestID, method, route string
	status                               uint16
	durationMS                           float32
	auth, tenantID, userID, operator     string
	clientIP, userAgent, errorCode       string
	attrs                                string
}

const (
	serverLogQueue = 50_000
	serverLogBatch = 10_000
)

func NewServerLog() *ServerLog {
	return &ServerLog{rows: make(chan serverLogRow, serverLogQueue)}
}

// SpillTo keeps the batches ClickHouse refuses in dir until it takes them.
// Called before Run.
func (l *ServerLog) SpillTo(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("server log spill: %w", err)
	}
	l.spillDir = dir
	return nil
}

// spillRetry is how often spilled batches are offered to ClickHouse again.
const spillRetry = 30 * time.Second

// spilledRow is serverLogRow as written to a spill file.
type spilledRow struct {
	At         time.Time `json:"at"`
	Level      string    `json:"level"`
	Msg        string    `json:"msg"`
	RequestID  string    `json:"rid,omitempty"`
	Method     string    `json:"m,omitempty"`
	Route      string    `json:"r,omitempty"`
	Status     uint16    `json:"s,omitempty"`
	DurationMS float32   `json:"d,omitempty"`
	Auth       string    `json:"a,omitempty"`
	TenantID   string    `json:"t,omitempty"`
	UserID     string    `json:"u,omitempty"`
	Operator   string    `json:"o,omitempty"`
	ClientIP   string    `json:"ip,omitempty"`
	UserAgent  string    `json:"ua,omitempty"`
	ErrorCode  string    `json:"e,omitempty"`
	Attrs      string    `json:"x,omitempty"`
}

// spill writes rows to a new file in the spill directory and syncs it.
func (l *ServerLog) spill(rows []serverLogRow) error {
	path := filepath.Join(l.spillDir, fmt.Sprintf("server-log-%d.jsonl", time.Now().UnixNano()))
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	writer := bufio.NewWriter(file)
	encoder := json.NewEncoder(writer)
	for _, r := range rows {
		if err = encoder.Encode(spilledRow{r.at, r.level, r.msg, r.requestID, r.method, r.route,
			r.status, r.durationMS, r.auth, r.tenantID, r.userID, r.operator, r.clientIP,
			r.userAgent, r.errorCode, r.attrs}); err != nil {
			break
		}
	}
	if err == nil {
		err = writer.Flush()
	}
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

// unspill offers every spilled file to ClickHouse again, oldest first, and
// removes the ones it takes.
func (l *ServerLog) unspill(ctx context.Context, pool *ClickHousePool) {
	if l.spillDir == "" {
		return
	}
	paths, _ := filepath.Glob(filepath.Join(l.spillDir, "server-log-*.jsonl"))
	sort.Strings(paths)
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var rows []serverLogRow
		for _, line := range bytes.Split(raw, []byte("\n")) {
			var r spilledRow
			if len(line) == 0 || json.Unmarshal(line, &r) != nil {
				continue
			}
			rows = append(rows, serverLogRow{at: r.At, level: r.Level, msg: r.Msg,
				requestID: r.RequestID, method: r.Method, route: r.Route, status: r.Status,
				durationMS: r.DurationMS, auth: r.Auth, tenantID: r.TenantID, userID: r.UserID,
				operator: r.Operator, clientIP: r.ClientIP, userAgent: r.UserAgent,
				errorCode: r.ErrorCode, attrs: r.Attrs})
		}
		if len(rows) > 0 && l.insert(ctx, pool, rows) != nil {
			return // still refused; tried again at the next retry
		}
		_ = os.Remove(path)
	}
}

// Handler wraps the process's handler so every record also goes to ClickHouse.
func (l *ServerLog) Handler(inner slog.Handler) slog.Handler {
	l.direct = slog.New(inner)
	return &serverLogHandler{inner: inner, log: l}
}

// Dropped counts lines ClickHouse never got because the queue was full.
func (l *ServerLog) Dropped() int64 { return l.dropped.Load() }

type serverLogHandler struct {
	inner slog.Handler
	log   *ServerLog
	attrs []slog.Attr
	group string
}

func (h *serverLogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *serverLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	copied := *h
	copied.inner = h.inner.WithAttrs(attrs)
	copied.attrs = append(append([]slog.Attr{}, h.attrs...), h.prefixed(attrs)...)
	return &copied
}

func (h *serverLogHandler) WithGroup(name string) slog.Handler {
	copied := *h
	copied.inner = h.inner.WithGroup(name)
	copied.group = h.group + name + "."
	return &copied
}

func (h *serverLogHandler) prefixed(attrs []slog.Attr) []slog.Attr {
	if h.group == "" {
		return attrs
	}
	out := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		out[i] = slog.Attr{Key: h.group + a.Key, Value: a.Value}
	}
	return out
}

func (h *serverLogHandler) Handle(ctx context.Context, record slog.Record) error {
	err := h.inner.Handle(ctx, record)
	// Logging must never take the process down: a value of an unexpected kind
	// loses this line's ClickHouse copy, nothing else.
	defer func() {
		if recover() != nil {
			h.log.dropped.Add(1)
		}
	}()

	row := serverLogRow{at: record.Time, level: record.Level.String(), msg: record.Message}
	extra := map[string]any{}
	take := func(a slog.Attr) {
		flatten("", a, func(key string, v slog.Value) { row.set(key, v, extra) })
	}
	for _, a := range h.attrs {
		take(a)
	}
	record.Attrs(func(a slog.Attr) bool {
		take(slog.Attr{Key: h.group + a.Key, Value: a.Value})
		return true
	})
	// A path that carries a secret (an unsubscribe link, a carrier's webhook
	// token) is kept as its route pattern only.
	if strings.Contains(row.route, "{token}") {
		extra["path"] = row.route
	}
	if len(extra) > 0 {
		if encoded, jsonErr := json.Marshal(extra); jsonErr == nil {
			row.attrs = string(encoded)
		}
	}
	select {
	case h.log.rows <- row:
	default:
		h.log.dropped.Add(1)
	}
	return err
}

func flatten(prefix string, a slog.Attr, emit func(string, slog.Value)) {
	v := a.Value.Resolve()
	if v.Kind() == slog.KindGroup {
		for _, member := range v.Group() {
			flatten(prefix+a.Key+".", member, emit)
		}
		return
	}
	emit(prefix+a.Key, v)
}

func (row *serverLogRow) set(key string, v slog.Value, extra map[string]any) {
	text := func() string { return v.String() }
	switch key {
	case "request_id":
		row.requestID = text()
	case "method":
		row.method = text()
	case "route":
		row.route = text()
	case "status":
		if v.Kind() == slog.KindInt64 {
			row.status = uint16(v.Int64())
		} else {
			extra[key] = v.String()
		}
	case "duration_ms":
		if v.Kind() == slog.KindFloat64 {
			row.durationMS = float32(v.Float64())
		} else {
			extra[key] = v.String()
		}
	case "auth":
		row.auth = text()
	case "tenant_id", "tenant":
		row.tenantID = text()
	case "user_id":
		row.userID = text()
	case "operator":
		row.operator = text()
	case "client_ip":
		row.clientIP = text()
	case "user_agent":
		row.userAgent = text()
	case "error_code":
		row.errorCode = text()
	default:
		// Kept a year and readable by anyone who can query ClickHouse:
		// credentials, hashes of what may be a password typed into the email
		// box, and the no-mail fallback token stdout alone is allowed to carry.
		if telemetry.IsSecretKey(key) || key == telemetry.MailFallbackTokenKey {
			extra[key] = telemetry.Redacted
			return
		}
		// Passwords inside URLs and whole email addresses, the same as stdout.
		if scrubbed, changed := telemetry.Scrub(key, v); changed {
			extra[key] = scrubbed.String()
			return
		}
		switch v.Kind() {
		case slog.KindAny:
			if err, ok := v.Any().(error); ok {
				extra[key] = err.Error()
			} else {
				extra[key] = fmt.Sprint(v.Any())
			}
		case slog.KindInt64:
			extra[key] = v.Int64()
		case slog.KindFloat64:
			extra[key] = v.Float64()
		case slog.KindBool:
			extra[key] = v.Bool()
		default:
			extra[key] = v.String()
		}
	}
}

// Run writes queued lines to ClickHouse once a second, or as soon as a batch
// fills, until ctx ends; then it writes what is left.
func (l *ServerLog) Run(ctx context.Context, pool *ClickHousePool) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	retry := time.NewTicker(spillRetry)
	defer retry.Stop()
	l.unspill(ctx, pool)
	batch := make([]serverLogRow, 0, serverLogBatch)
	for {
		select {
		case row := <-l.rows:
			batch = append(batch, row)
			if len(batch) < serverLogBatch {
				continue
			}
		case <-retry.C:
			l.unspill(ctx, pool)
			continue
		case <-ticker.C:
		case <-ctx.Done():
			for drained := false; !drained; {
				select {
				case row := <-l.rows:
					batch = append(batch, row)
				default:
					drained = true
				}
			}
			final, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			l.flush(final, pool, batch)
			cancel()
			return
		}
		l.flush(ctx, pool, batch)
		batch = batch[:0]
	}
}

func (l *ServerLog) flush(ctx context.Context, pool *ClickHousePool, rows []serverLogRow) {
	if len(rows) == 0 {
		return
	}
	err := l.insert(ctx, pool, rows)
	if err == nil {
		return
	}
	if l.spillDir != "" {
		spillErr := l.spill(rows)
		if spillErr == nil {
			if l.direct != nil {
				l.direct.Warn("server log kept on disk until ClickHouse takes it",
					"lines", len(rows), "error", err)
			}
			return
		}
		err = fmt.Errorf("%w; spill: %v", err, spillErr)
	}
	if l.direct != nil {
		l.direct.Warn("server log not written to ClickHouse", "lines", len(rows), "error", err)
	}
}

func (l *ServerLog) insert(ctx context.Context, pool *ClickHousePool, rows []serverLogRow) error {
	conn, err := pool.Conn(ctx)
	if err != nil {
		return err
	}
	batch, err := conn.PrepareBatch(ctx, `INSERT INTO server_log (at, level, msg, request_id,
		method, route, status, duration_ms, auth, tenant_id, user_id, operator, client_ip,
		user_agent, error_code, attrs)`)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := batch.Append(r.at, r.level, r.msg, r.requestID, r.method,
			r.route, r.status, r.durationMS, r.auth, r.tenantID, r.userID, r.operator,
			r.clientIP, r.userAgent, r.errorCode, r.attrs); err != nil {
			return err
		}
	}
	return batch.Send()
}
