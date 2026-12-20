-- The rule "no plaintext TOTP secret is written" moves from a CHECK to a
-- trigger that looks only at writes of mfa_secret.
--
-- 00095 added it as CHECK ... NOT VALID. NOT VALID only skips the existing
-- rows at ALTER time; Postgres still evaluates the CHECK on every later UPDATE
-- of the row, whichever columns change. Every user or operator still holding a
-- plaintext secret could then not have their password reset or changed, their
-- email verified or their name edited, and operator-admin reset-password
-- failed — until the API's boot step sealed the row, and forever on a
-- deployment without CONNECTION_ENCRYPTION_KEY, where that step never runs
-- (review 2026-12-20, finding 5 of review-idempotency-security).
--
-- The trigger fires on INSERT, and on UPDATE only when mfa_secret itself
-- changes, so an untouched legacy value never blocks anything, and the boot
-- seal (sealed value) and disable (NULL) still pass. 00095 is applied
-- everywhere and is not edited; this replaces its constraints.

-- +goose Up
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_mfa_secret_sealed;
ALTER TABLE operator_users DROP CONSTRAINT IF EXISTS operator_users_mfa_secret_sealed;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION reject_plaintext_mfa_secret() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION USING
        ERRCODE = 'check_violation',
        CONSTRAINT = TG_TABLE_NAME || '_mfa_secret_sealed',
        MESSAGE = TG_TABLE_NAME || '_mfa_secret_sealed: a TOTP secret must be stored sealed';
END;
$$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS users_mfa_secret_sealed_insert ON users;
DROP TRIGGER IF EXISTS users_mfa_secret_sealed_update ON users;
DROP TRIGGER IF EXISTS operator_users_mfa_secret_sealed_insert ON operator_users;
DROP TRIGGER IF EXISTS operator_users_mfa_secret_sealed_update ON operator_users;

CREATE TRIGGER users_mfa_secret_sealed_insert
    BEFORE INSERT ON users FOR EACH ROW
    WHEN (NEW.mfa_secret IS NOT NULL AND NEW.mfa_secret NOT LIKE 'sealed:%')
    EXECUTE FUNCTION reject_plaintext_mfa_secret();
CREATE TRIGGER users_mfa_secret_sealed_update
    BEFORE UPDATE OF mfa_secret ON users FOR EACH ROW
    WHEN (NEW.mfa_secret IS DISTINCT FROM OLD.mfa_secret
          AND NEW.mfa_secret IS NOT NULL AND NEW.mfa_secret NOT LIKE 'sealed:%')
    EXECUTE FUNCTION reject_plaintext_mfa_secret();
CREATE TRIGGER operator_users_mfa_secret_sealed_insert
    BEFORE INSERT ON operator_users FOR EACH ROW
    WHEN (NEW.mfa_secret IS NOT NULL AND NEW.mfa_secret NOT LIKE 'sealed:%')
    EXECUTE FUNCTION reject_plaintext_mfa_secret();
CREATE TRIGGER operator_users_mfa_secret_sealed_update
    BEFORE UPDATE OF mfa_secret ON operator_users FOR EACH ROW
    WHEN (NEW.mfa_secret IS DISTINCT FROM OLD.mfa_secret
          AND NEW.mfa_secret IS NOT NULL AND NEW.mfa_secret NOT LIKE 'sealed:%')
    EXECUTE FUNCTION reject_plaintext_mfa_secret();

-- +goose Down
DROP TRIGGER IF EXISTS operator_users_mfa_secret_sealed_update ON operator_users;
DROP TRIGGER IF EXISTS operator_users_mfa_secret_sealed_insert ON operator_users;
DROP TRIGGER IF EXISTS users_mfa_secret_sealed_update ON users;
DROP TRIGGER IF EXISTS users_mfa_secret_sealed_insert ON users;
DROP FUNCTION IF EXISTS reject_plaintext_mfa_secret();
ALTER TABLE users ADD CONSTRAINT users_mfa_secret_sealed
    CHECK (mfa_secret IS NULL OR mfa_secret LIKE 'sealed:%') NOT VALID;
ALTER TABLE operator_users ADD CONSTRAINT operator_users_mfa_secret_sealed
    CHECK (mfa_secret IS NULL OR mfa_secret LIKE 'sealed:%') NOT VALID;
