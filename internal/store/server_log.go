package store

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"
)

// ServerLog keeps every line the process logs in ClickHouse's server_log for
// 90 days (db/clickhouse/012). Logging never waits for it: a line that finds
// the queue full is dropped from ClickHouse and still reaches stdout.
type ServerLog struct {
	rows    chan serverLogRow
	dropped atomic.Int64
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
	case "token", "password", "secret", "email_hash", "otp", "authorization":
		// Kept 90 days and readable by anyone who can query ClickHouse:
		// credentials, and hashes of what may be a password typed into the
		// email box, stay in stdout only.
		extra[key] = "[redacted]"
	default:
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
	batch := make([]serverLogRow, 0, serverLogBatch)
	for {
		select {
		case row := <-l.rows:
			batch = append(batch, row)
			if len(batch) < serverLogBatch {
				continue
			}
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
	if err != nil && l.direct != nil {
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
