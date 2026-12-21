package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IdempotencyClaim is what claiming a key found.
type IdempotencyClaim int

const (
	// IdempotencyClaimed: this request owns the key and does the work.
	IdempotencyClaimed IdempotencyClaim = iota
	// IdempotencyReplay: the work is done; the stored response is the answer.
	IdempotencyReplay
	// IdempotencyInFlight: another request owns the key and has no outcome
	// yet. Wait and claim again.
	IdempotencyInFlight
	// IdempotencyConflict: the key was first used with a different request.
	IdempotencyConflict
)

// ClaimIdempotencyKey takes a key BEFORE the work it guards, so a second
// request with the same key cannot start that work while the first is still
// doing it.
//
// Looking a key up and saving the response afterwards, which is what
// FindIdempotentResponse and SaveIdempotentResponse do, leaves the whole send
// between the two statements: two requests in flight at once both miss, and a
// request that gives up before the save leaves nothing for its retry to find.
// On POST /v1/messages each of those was a second message and a second charge.
//
// requestHash binds the key to the request it was first used with. A key used
// with a different request is a conflict, never a replay: replaying would tell
// the caller a message it never described went out.
//
// A claim with no outcome after staleAfter is taken over. That is a process
// that died mid-send; the claim would otherwise refuse the key forever. The
// caller's work is bounded well inside staleAfter, so a live claim is never
// taken.
func ClaimIdempotencyKey(ctx context.Context, pool *pgxpool.Pool, id Identity,
	scope, key, requestHash string, staleAfter time.Duration) (IdempotencyClaim, []byte, error) {

	claim := IdempotencyInFlight
	var stored []byte
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		// Twice at most: a row released between the insert and the read is
		// gone, and the second insert then takes it.
		for range 2 {
			tag, err := tx.Exec(ctx, `
				INSERT INTO idempotency_keys (tenant_id, scope, key, request_hash, response)
				VALUES ($1, $2, $3, $4, NULL) ON CONFLICT DO NOTHING`,
				id.TenantID, scope, key, requestHash)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 1 {
				claim = IdempotencyClaimed
				return nil
			}

			var hash *string
			var stale bool
			err = tx.QueryRow(ctx, `
				SELECT request_hash, response, created_at < now() - make_interval(secs => $3)
				FROM idempotency_keys WHERE scope = $1 AND key = $2 FOR UPDATE`,
				scope, key, staleAfter.Seconds()).Scan(&hash, &stored, &stale)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			switch {
			// A row from before keys were bound to a body has no hash; it
			// replays, as it always did.
			case hash != nil && *hash != requestHash:
				claim, stored = IdempotencyConflict, nil
			case stored != nil:
				claim = IdempotencyReplay
			case stale:
				if _, err := tx.Exec(ctx, `
					UPDATE idempotency_keys SET created_at = now()
					WHERE scope = $1 AND key = $2`, scope, key); err != nil {
					return err
				}
				claim = IdempotencyClaimed
			default:
				claim = IdempotencyInFlight
			}
			return nil
		}
		return nil
	})
	if err != nil {
		return IdempotencyInFlight, nil, fmt.Errorf("store: claim idempotency key: %w", err)
	}
	return claim, stored, nil
}

// CompleteIdempotencyKey stores the outcome on a claim. Later requests with
// the key replay it.
func CompleteIdempotencyKey(ctx context.Context, pool *pgxpool.Pool, id Identity,
	scope, key string, response []byte) error {

	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE idempotency_keys SET response = $3
			WHERE scope = $1 AND key = $2 AND response IS NULL`,
			scope, key, response)
		return err
	})
	if err != nil {
		return fmt.Errorf("store: complete idempotency key: %w", err)
	}
	return nil
}

// ReleaseIdempotencyKey gives up a claim that has no outcome, so the next
// request with the key is a real attempt. For a request that stopped before
// anything happened: a refusal before the send, or the send path failing.
func ReleaseIdempotencyKey(ctx context.Context, pool *pgxpool.Pool, id Identity,
	scope, key string) error {

	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			DELETE FROM idempotency_keys
			WHERE scope = $1 AND key = $2 AND response IS NULL`, scope, key)
		return err
	})
	if err != nil {
		return fmt.Errorf("store: release idempotency key: %w", err)
	}
	return nil
}

// IdempotencyOutcome is one claim's key and the response to store on it.
type IdempotencyOutcome struct {
	Scope    string
	Key      string
	Response []byte
}

// CompleteIdempotencyKeys stores many outcomes for one tenant in one round
// trip: the send batch's write, which covers a whole batch's keyed messages.
// Like CompleteIdempotencyKey it fills only claims still without an outcome,
// so the handler and the batch storing the same answer is harmless.
func CompleteIdempotencyKeys(ctx context.Context, pool *pgxpool.Pool, id Identity,
	outcomes []IdempotencyOutcome) error {

	if len(outcomes) == 0 {
		return nil
	}
	scopes := make([]string, len(outcomes))
	keys := make([]string, len(outcomes))
	responses := make([]string, len(outcomes))
	for i, outcome := range outcomes {
		scopes[i], keys[i], responses[i] = outcome.Scope, outcome.Key, string(outcome.Response)
	}
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE idempotency_keys k SET response = v.response::jsonb
			FROM unnest($1::text[], $2::text[], $3::text[]) AS v(scope, key, response)
			WHERE k.scope = v.scope AND k.key = v.key AND k.response IS NULL`,
			scopes, keys, responses)
		return err
	})
	if err != nil {
		return fmt.Errorf("store: complete idempotency keys: %w", err)
	}
	return nil
}

// ReleaseIdempotencyKeys gives back many claims without an outcome for one
// tenant in one round trip.
func ReleaseIdempotencyKeys(ctx context.Context, pool *pgxpool.Pool, id Identity,
	scopes, keys []string) error {

	if len(keys) == 0 {
		return nil
	}
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			DELETE FROM idempotency_keys k
			USING unnest($1::text[], $2::text[]) AS v(scope, key)
			WHERE k.scope = v.scope AND k.key = v.key AND k.response IS NULL`,
			scopes, keys)
		return err
	})
	if err != nil {
		return fmt.Errorf("store: release idempotency keys: %w", err)
	}
	return nil
}

// PurgeExpiredSendKeys deletes up to limit send idempotency keys older than
// olderThan, across every tenant, and returns how many went. See migration
// 00099: the function runs as the owner and never deletes a key younger than
// an hour.
func PurgeExpiredSendKeys(ctx context.Context, pool *pgxpool.Pool, olderThan time.Duration,
	limit int) (int64, error) {

	var removed int64
	if err := pool.QueryRow(ctx,
		`SELECT purge_expired_send_keys(make_interval(secs => $1), $2)`,
		olderThan.Seconds(), limit).Scan(&removed); err != nil {
		return 0, fmt.Errorf("store: purge send idempotency keys: %w", err)
	}
	return removed, nil
}
