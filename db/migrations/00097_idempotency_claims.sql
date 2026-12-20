-- An idempotency key is CLAIMED before the send it guards, not only saved after.
--
-- POST /v1/messages looked the key up, sent, then saved the response. Two
-- requests with one key in flight at once both missed the lookup and both sent;
-- a request whose caller timed out returned before the save, so the retry
-- missed too. Each was a second message and a second charge on the endpoint
-- whose contract says a timeout is safe to retry.
--
-- A claim is a row with no response yet. request_hash binds the key to the
-- body it was first used with, so the same key with a different body is
-- refused rather than answered with a message it never described. Rows written
-- before this (contact imports, old sends) have no hash and keep replaying.
--
-- UPDATE stores the outcome on the claim; DELETE releases a claim whose send
-- failed before it had one, so the retry is a real attempt. Both are scoped by
-- the existing tenant_isolation policy, which covers every command.
--
-- Written to run twice harmlessly (IF NOT EXISTS; the rest is idempotent),
-- because sms_test was brought up to it by hand while 00095 and 00096 were
-- still unmerged in other branches.

-- +goose Up
ALTER TABLE idempotency_keys ALTER COLUMN response DROP NOT NULL;
ALTER TABLE idempotency_keys ADD COLUMN IF NOT EXISTS request_hash text;
GRANT UPDATE, DELETE ON idempotency_keys TO sms_app;

-- +goose Down
DELETE FROM idempotency_keys WHERE response IS NULL;
REVOKE UPDATE, DELETE ON idempotency_keys FROM sms_app;
ALTER TABLE idempotency_keys DROP COLUMN request_hash;
ALTER TABLE idempotency_keys ALTER COLUMN response SET NOT NULL;
