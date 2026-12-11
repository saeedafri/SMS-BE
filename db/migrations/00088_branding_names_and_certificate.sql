-- +goose Up

-- Ask 95: the name on a tenant's emails, the SMS sender its brand uses, and
-- what its verified sign-in domain actually serves. The certificate columns
-- are read from the domain itself (a TLS handshake that checks the name);
-- nothing here issues a certificate.
ALTER TABLE tenant_branding
    ADD COLUMN email_from_name        text CHECK (email_from_name IS NULL OR length(email_from_name) BETWEEN 1 AND 80),
    ADD COLUMN sms_sender_name        text,
    ADD COLUMN certificate_state      text CHECK (certificate_state IS NULL OR certificate_state IN ('pending', 'issued', 'failed')),
    ADD COLUMN certificate_checked_at timestamptz;

-- +goose Down
ALTER TABLE tenant_branding
    DROP COLUMN email_from_name,
    DROP COLUMN sms_sender_name,
    DROP COLUMN certificate_state,
    DROP COLUMN certificate_checked_at;
