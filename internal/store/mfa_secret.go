package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/saeedafri/sms-be/internal/platform/secrets"
)

// TOTP secrets are sealed, not hashed. A verifier has to present the secret
// to compute the expected code, so a one-way hash would make the factor
// uncheckable; the secret is exactly what secrets.Box is for. Until this was
// added users.mfa_secret and operator_users.mfa_secret held the base32 secret
// as typed into the authenticator, so a database dump or a read-only SQL
// injection was every account's second factor, operators' included.
//
// The prefix tells a sealed value from one written before sealing existed.
// Box output is plain base64, and a 32-character base32 secret is also valid
// base64, so without a marker the two are told apart only by trying to
// decrypt, which says "wrong key" and "never sealed" with the same error.
const sealedMfaPrefix = "sealed:"

// SealMfaSecret is what enrolment stores. A nil box refuses rather than falling
// back to plaintext, the same rule the SMPP bind passwords follow.
func SealMfaSecret(box *secrets.Box, secret string) (string, error) {
	sealed, err := box.Encrypt(secret)
	if err != nil {
		return "", fmt.Errorf("store: seal mfa secret: %w", err)
	}
	return sealedMfaPrefix + sealed, nil
}

// OpenMfaSecret returns the secret a verifier needs. Empty stays empty (not
// enrolled). A value without the prefix predates sealing and is returned as it
// is, so the accounts enrolled before the boot step ran keep signing in; the
// boot step seals them (SealLegacyMfaSecrets).
func OpenMfaSecret(box *secrets.Box, stored string) (string, error) {
	sealed, ok := strings.CutPrefix(stored, sealedMfaPrefix)
	if !ok {
		return stored, nil
	}
	secret, err := box.Decrypt(sealed)
	if err != nil {
		return "", fmt.Errorf("store: open mfa secret: %w", err)
	}
	return secret, nil
}

// queryExecer is a pool or a transaction: the boot step runs on the pool, and
// its test runs in a transaction it can roll back.
type queryExecer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// SealLegacyMfaSecrets seals every TOTP secret still stored in plaintext, in
// both identity tables, and reports how many it sealed.
//
// It runs from the API at boot rather than as a goose migration because the
// key lives only in api.env: the migrator role never sees it, and handing it
// the key would put the one value that opens every bind password, RCS
// credential and second factor in a second process's environment.
//
// Each row is a compare-and-set on the plaintext it read, so an enrolment that
// lands between the read and the write keeps its new, already-sealed secret
// instead of having it overwritten with a sealed copy of the old one.
func SealLegacyMfaSecrets(ctx context.Context, pool queryExecer, box *secrets.Box) (int, error) {
	sealed := 0
	var failures []error
	for _, table := range []string{"users", "operator_users"} {
		rows, err := pool.Query(ctx, `SELECT id, mfa_secret FROM `+table+
			` WHERE mfa_secret IS NOT NULL AND mfa_secret NOT LIKE '`+sealedMfaPrefix+`%'`)
		if err != nil {
			return sealed, fmt.Errorf("store: find plaintext mfa secrets in %s: %w", table, err)
		}
		type legacy struct {
			id     uuid.UUID
			secret string
		}
		var pending []legacy
		for rows.Next() {
			var row legacy
			if err := rows.Scan(&row.id, &row.secret); err != nil {
				rows.Close()
				return sealed, fmt.Errorf("store: read plaintext mfa secret: %w", err)
			}
			pending = append(pending, row)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return sealed, fmt.Errorf("store: read plaintext mfa secrets: %w", err)
		}
		// One row that cannot be sealed no longer stops the rest: it returned
		// early and left every later row plaintext until the next boot
		// (review 2026-12-20, finding 5). Its error is reported with the others.
		for _, row := range pending {
			value, err := SealMfaSecret(box, row.secret)
			if err != nil {
				failures = append(failures, fmt.Errorf("%s %s: %w", table, row.id, err))
				continue
			}
			tag, err := pool.Exec(ctx, `UPDATE `+table+
				` SET mfa_secret = $1 WHERE id = $2 AND mfa_secret = $3`,
				value, row.id, row.secret)
			if err != nil {
				failures = append(failures, fmt.Errorf("store: seal mfa secret in %s %s: %w", table, row.id, err))
				continue
			}
			sealed += int(tag.RowsAffected())
		}
	}
	return sealed, errors.Join(failures...)
}
