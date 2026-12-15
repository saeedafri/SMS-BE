package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AccessEvent is one row of access_log: a sign-in, a refused one, a sign-out,
// a password change, or an operator signed in as a tenant. See migration 00090.
type AccessEvent struct {
	Event        string
	ActorKind    string // user or operator
	ActorID      *uuid.UUID
	ActorEmail   string
	TenantID     *uuid.UUID
	SubjectEmail string
	ClientIP     string
	UserAgent    string
	RequestID    string
	Detail       string
}

// RecordAccess appends one access_log row. The tenant's name, and the
// person's address when only their id is given, are filled in by the database.
func RecordAccess(ctx context.Context, pool *pgxpool.Pool, e AccessEvent) error {
	_, err := pool.Exec(ctx, `SELECT record_access($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		e.Event, e.ActorKind, e.ActorID, e.ActorEmail, e.TenantID,
		e.SubjectEmail, e.ClientIP, e.UserAgent, e.RequestID, e.Detail)
	if err != nil {
		return fmt.Errorf("store: record access: %w", err)
	}
	return nil
}

// Impersonation is what POST /v1/operator/tenants/{id}/impersonate answers.
type Impersonation struct {
	SessionID  uuid.UUID
	TenantName string
	OwnerEmail string
}

// ImpersonationRequest carries the new session and who asked for it.
type ImpersonationRequest struct {
	OperatorID, TenantID uuid.UUID
	TokenHash            []byte
	ExpiresAt            time.Time
	Device, Browser, IP  string
	UserAgent, RequestID string
}

// StartImpersonation revokes the operator's earlier impersonation, opens a
// session as the tenant's owner and records both, in one transaction.
// ErrNotFound when the tenant does not exist or has no owner.
func StartImpersonation(ctx context.Context, pool *pgxpool.Pool, req ImpersonationRequest) (Impersonation, error) {
	var out Impersonation
	err := pool.QueryRow(ctx,
		`SELECT session_id, tenant_name, owner_email
		 FROM start_impersonation($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		req.OperatorID, req.TenantID, req.TokenHash, req.ExpiresAt,
		req.Device, req.Browser, req.IP, req.UserAgent, req.RequestID,
	).Scan(&out.SessionID, &out.TenantName, &out.OwnerEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		return Impersonation{}, ErrNotFound
	}
	if err != nil {
		return Impersonation{}, fmt.Errorf("store: start impersonation: %w", err)
	}
	return out, nil
}

// StopImpersonation revokes every live impersonation session of the operator,
// recording each, and says how many there were.
func StopImpersonation(ctx context.Context, pool *pgxpool.Pool, operatorID uuid.UUID,
	ip, userAgent, requestID, reason string) (int, error) {

	var ended int
	err := pool.QueryRow(ctx, `SELECT stop_impersonation($1, $2, $3, $4, $5)`,
		operatorID, ip, userAgent, requestID, reason).Scan(&ended)
	if err != nil {
		return 0, fmt.Errorf("store: stop impersonation: %w", err)
	}
	return ended, nil
}

// PurgeExpiredLogs removes every log row older than the retention (one year),
// returning how many each log lost.
func PurgeExpiredLogs(ctx context.Context, pool *pgxpool.Pool) (map[string]int64, error) {
	rows, err := pool.Query(ctx, `SELECT log, removed FROM purge_expired_logs()`)
	if err != nil {
		return nil, fmt.Errorf("store: purge logs: %w", err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var log string
		var n int64
		if err := rows.Scan(&log, &n); err != nil {
			return nil, fmt.Errorf("store: purge logs: %w", err)
		}
		out[log] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: purge logs: %w", err)
	}
	return out, nil
}
