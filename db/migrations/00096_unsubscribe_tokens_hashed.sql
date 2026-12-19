-- An unsubscribe token is looked up by its SHA-256, not stored as the string in
-- the link. Anyone who could read this table could unsubscribe every address on
-- the platform from every tenant's marketing email.
--
-- The sender gives one address the same link in every email, so it has to get
-- the token back. token_sealed is that copy, sealed with CONNECTION_ENCRYPTION_KEY
-- by the API. It cannot be filled here (the migrator never sees the key), so
-- the rows that exist now keep working through their hash, and the next email
-- to each of those addresses mints a fresh token alongside.

-- +goose Up
ALTER TABLE email_unsubscribe_tokens ADD COLUMN token_hash bytea;
UPDATE email_unsubscribe_tokens SET token_hash = sha256(convert_to(token, 'UTF8'));
ALTER TABLE email_unsubscribe_tokens ALTER COLUMN token_hash SET NOT NULL;
ALTER TABLE email_unsubscribe_tokens DROP CONSTRAINT email_unsubscribe_tokens_pkey;
ALTER TABLE email_unsubscribe_tokens DROP COLUMN token;
ALTER TABLE email_unsubscribe_tokens ADD PRIMARY KEY (token_hash);
ALTER TABLE email_unsubscribe_tokens ADD COLUMN token_sealed text;
-- The sender reads a page of addresses' live tokens at a time.
CREATE INDEX email_unsubscribe_tokens_by_address
    ON email_unsubscribe_tokens (tenant_id, email, expires_at);

-- +goose Down
-- The raw tokens are gone; every link sent before the rollback stops working.
DROP INDEX email_unsubscribe_tokens_by_address;
DELETE FROM email_unsubscribe_tokens;
ALTER TABLE email_unsubscribe_tokens DROP COLUMN token_sealed;
ALTER TABLE email_unsubscribe_tokens DROP CONSTRAINT email_unsubscribe_tokens_pkey;
ALTER TABLE email_unsubscribe_tokens DROP COLUMN token_hash;
ALTER TABLE email_unsubscribe_tokens ADD COLUMN token text PRIMARY KEY;
