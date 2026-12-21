-- TOTP secrets are sealed with CONNECTION_ENCRYPTION_KEY (secrets.Box), not
-- stored as the base32 an authenticator reads. A database dump used to be every
-- account's second factor, operators' included.
--
-- The rows already enrolled cannot be sealed here: the key lives only in the
-- API's environment, never the migrator's. The API seals them at boot
-- (store.SealLegacyMfaSecrets). What this migration adds is the rule that no
-- new plaintext is written. NOT VALID, so the check applies to every insert
-- and update from now on without refusing the plaintext rows the API has not
-- sealed yet. A later migration can VALIDATE it once every deployment has
-- booted this version.
--
-- For the seconds between this migration and the API swap, the old binary's
-- enrolment writes plaintext and is refused here. The user sees an error and
-- tries again a moment later, which is better than a secret stored in the clear.

-- +goose Up
ALTER TABLE users ADD CONSTRAINT users_mfa_secret_sealed
    CHECK (mfa_secret IS NULL OR mfa_secret LIKE 'sealed:%') NOT VALID;
ALTER TABLE operator_users ADD CONSTRAINT operator_users_mfa_secret_sealed
    CHECK (mfa_secret IS NULL OR mfa_secret LIKE 'sealed:%') NOT VALID;

-- +goose Down
ALTER TABLE operator_users DROP CONSTRAINT operator_users_mfa_secret_sealed;
ALTER TABLE users DROP CONSTRAINT users_mfa_secret_sealed;
