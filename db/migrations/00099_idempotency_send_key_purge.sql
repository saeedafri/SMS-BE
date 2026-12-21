-- Send idempotency keys expire after a day.
--
-- Nothing ever deleted from idempotency_keys. Every keyed POST /v1/messages
-- is now an INSERT plus an UPDATE that keeps ~400 B of heap and a primary-key
-- entry for good: at 100 crore keyed sends a day, hundreds of GB of Postgres a
-- day, and ever slower claims on the send path (review 2026-12-20, finding 7
-- of review-idempotency-security).
--
-- A key only has to outlive the client's retries. Stripe keeps 24 hours; so
-- do we, for the send scopes only ('messages.send', 'messages.send:test'):
-- contact-import keys are few and are left alone. A claim still in flight is
-- never this old, because taking over a stale claim refreshes created_at.
--
-- The purge runs as the owner, like purge_expired_logs, because it crosses
-- every tenant and the table has FORCE ROW LEVEL SECURITY. It deletes in
-- bounded batches so one call never holds a long transaction; the API calls
-- it until a batch comes back short. The partial index makes each batch an
-- index range scan rather than a walk of the table.
--
-- Partitioning by day and dropping partitions would be cheaper still at full
-- volume, but the primary key (tenant_id, scope, key) cannot be unique across
-- partitions of created_at, and ON CONFLICT on it is what makes a claim
-- atomic. Revisit once batched deletes stop keeping up.

-- +goose Up
CREATE INDEX IF NOT EXISTS idempotency_keys_send_age
    ON idempotency_keys (created_at) WHERE scope LIKE 'messages.send%';

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION purge_expired_send_keys(p_older_than interval, p_limit integer)
RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = public
AS $$
DECLARE
    -- Never younger than an hour, whatever the caller asks: a claim in flight
    -- must not be deleted from under the send it guards.
    v_cutoff timestamptz := now() - greatest(p_older_than, interval '1 hour');
    v_n bigint;
BEGIN
    DELETE FROM idempotency_keys k
    USING (
        SELECT tenant_id, scope, key FROM idempotency_keys
        WHERE scope LIKE 'messages.send%' AND created_at < v_cutoff
        ORDER BY created_at
        LIMIT greatest(p_limit, 1)
    ) old
    WHERE k.tenant_id = old.tenant_id AND k.scope = old.scope AND k.key = old.key;
    GET DIAGNOSTICS v_n = ROW_COUNT;
    RETURN v_n;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION purge_expired_send_keys(interval, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION purge_expired_send_keys(interval, integer) TO sms_app;

-- +goose Down
DROP FUNCTION IF EXISTS purge_expired_send_keys(interval, integer);
DROP INDEX IF EXISTS idempotency_keys_send_age;
