package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Branding is a tenant's white-label settings.
type Branding struct {
	DisplayName, LogoURL, PrimaryColor, SecondaryColor, SupportEmail, CustomDomain *string
	EmailFromName, SMSSenderName, CertificateState                                 *string
	DomainToken                                                                    string
	DomainVerifiedAt, CertificateCheckedAt                                         *time.Time
}

// ErrDomainTaken: another tenant already claims this domain.
var ErrDomainTaken = errors.New("store: domain already claimed")

const brandingColumns = `display_name, logo_url, primary_color, secondary_color, support_email,
	custom_domain, domain_token, domain_verified_at, email_from_name, sms_sender_name,
	certificate_state, certificate_checked_at`

func scanBranding(row pgx.Row) (Branding, error) {
	var b Branding
	err := row.Scan(&b.DisplayName, &b.LogoURL, &b.PrimaryColor, &b.SecondaryColor, &b.SupportEmail,
		&b.CustomDomain, &b.DomainToken, &b.DomainVerifiedAt, &b.EmailFromName, &b.SMSSenderName,
		&b.CertificateState, &b.CertificateCheckedAt)
	return b, err
}

// GetBranding returns a tenant's settings; the zero value, with a fresh token
// on first save, when it has none.
func GetBranding(ctx context.Context, pool *pgxpool.Pool, id Identity) (Branding, bool, error) {
	var b Branding
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		var err error
		b, err = scanBranding(tx.QueryRow(ctx, `SELECT `+brandingColumns+` FROM tenant_branding`))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Branding{}, false, nil
	}
	if err != nil {
		return Branding{}, false, fmt.Errorf("store: get branding: %w", err)
	}
	return b, true, nil
}

// EditBranding reads the settings under a row lock, lets edit change them and
// saves them in the same transaction, so two partial saves at once both land.
// Changing the domain drops its verification and certificate state, since both
// were for the old name. An error from edit aborts the save and is returned.
func EditBranding(ctx context.Context, pool *pgxpool.Pool, id Identity, edit func(*Branding) error) (Branding, error) {
	var saved Branding
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO tenant_branding (tenant_id) VALUES ($1)
			ON CONFLICT (tenant_id) DO NOTHING`, id.TenantID); err != nil {
			return err
		}
		b, err := scanBranding(tx.QueryRow(ctx, `SELECT `+brandingColumns+` FROM tenant_branding FOR UPDATE`))
		if err != nil {
			return err
		}
		if err := edit(&b); err != nil {
			return err
		}
		saved, err = scanBranding(tx.QueryRow(ctx, `
			UPDATE tenant_branding SET display_name=$1, logo_url=$2, primary_color=$3,
			    secondary_color=$4, support_email=$5, email_from_name=$7, sms_sender_name=$8,
			    domain_verified_at = CASE WHEN custom_domain IS NOT DISTINCT FROM $6
			        THEN domain_verified_at ELSE NULL END,
			    certificate_state = CASE WHEN custom_domain IS NOT DISTINCT FROM $6
			        THEN certificate_state ELSE NULL END,
			    custom_domain=$6, updated_at=now()
			RETURNING `+brandingColumns,
			b.DisplayName, b.LogoURL, b.PrimaryColor, b.SecondaryColor, b.SupportEmail,
			b.CustomDomain, b.EmailFromName, b.SMSSenderName))
		return err
	})
	if isUniqueViolation(err) {
		return Branding{}, ErrDomainTaken
	}
	if err != nil {
		return Branding{}, fmt.Errorf("store: edit branding: %w", err)
	}
	return saved, nil
}

func MarkDomainVerified(ctx context.Context, pool *pgxpool.Pool, id Identity) error {
	return WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE tenant_branding SET domain_verified_at = now(), certificate_state = NULL
			WHERE custom_domain IS NOT NULL`)
		return err
	})
}

// ClaimCertificateCheck reserves the next look at domain's certificate. Only
// one caller wins it: never twice within 30 seconds (whatever the tenant
// changes, since a new domain keeps the check time), every 10 minutes while
// pending or failed, never again once issued.
func ClaimCertificateCheck(ctx context.Context, pool *pgxpool.Pool, id Identity, domain string) (bool, error) {
	claimed := false
	err := WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE tenant_branding SET certificate_checked_at = now()
			WHERE custom_domain = $1 AND domain_verified_at IS NOT NULL
			  AND certificate_state IS DISTINCT FROM 'issued'
			  AND (certificate_checked_at IS NULL OR certificate_checked_at < now() -
			       CASE WHEN certificate_state IS NULL THEN interval '30 seconds' ELSE interval '10 minutes' END)`,
			domain)
		claimed = tag.RowsAffected() == 1
		return err
	})
	if err != nil {
		return false, fmt.Errorf("store: claim certificate check: %w", err)
	}
	return claimed, nil
}

// SaveCertificateCheck records what domain served, unless the tenant has
// since moved to another domain or lost its verification.
func SaveCertificateCheck(ctx context.Context, pool *pgxpool.Pool, id Identity, domain, state string,
	checkedAt time.Time) error {
	return WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE tenant_branding SET certificate_state = $2, certificate_checked_at = $3
			WHERE custom_domain = $1 AND domain_verified_at IS NOT NULL`, domain, state, checkedAt)
		return err
	})
}

func DeleteBranding(ctx context.Context, pool *pgxpool.Pool, id Identity) error {
	return WithTenant(ctx, pool, id.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM tenant_branding`)
		return err
	})
}

// BrandingForHost is the public lookup: a VERIFIED custom domain only.
func BrandingForHost(ctx context.Context, operator *pgxpool.Pool, host string) (Branding, bool, error) {
	b, err := scanBranding(operator.QueryRow(ctx, `SELECT `+brandingColumns+` FROM tenant_branding
		WHERE custom_domain = $1 AND domain_verified_at IS NOT NULL`, host))
	if errors.Is(err, pgx.ErrNoRows) {
		return Branding{}, false, nil
	}
	if err != nil {
		return Branding{}, false, fmt.Errorf("store: branding for host: %w", err)
	}
	return b, true, nil
}
