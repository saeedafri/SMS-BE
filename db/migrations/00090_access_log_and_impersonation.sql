-- +goose Up

-- Who got in, who failed to, and who signed in as someone else.
--
-- operator_audit_log records what operators changed and user_activity what a
-- tenant's people did to their own account. Neither recorded a failed sign-in,
-- an address, a browser, or an operator entering a tenant as its owner. This
-- does, for customers and operators alike, and it is kept the same way as the
-- audit log: appended, never edited, and removed only by age.
--
-- No foreign keys: a record of a sign-in must outlive the tenant, user or
-- operator it names, so names and addresses are copied onto the row.
CREATE TABLE access_log (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    occurred_at   timestamptz NOT NULL DEFAULT now(),
    event         text        NOT NULL CHECK (event IN (
                      'login.succeeded', 'login.failed', 'login.blocked',
                      'mfa.failed', 'logout', 'password.changed', 'password.reset',
                      'impersonation.started', 'impersonation.stopped',
                      'impersonation.request')),
    -- 'user' is a tenant's person, 'operator' console staff.
    actor_kind    text        NOT NULL CHECK (actor_kind IN ('user', 'operator')),
    actor_id      uuid,
    actor_email   text        NOT NULL DEFAULT '',
    tenant_id     uuid,
    tenant_name   text        NOT NULL DEFAULT '',
    -- The owner an operator signed in as, on impersonation rows.
    subject_email text        NOT NULL DEFAULT '',
    client_ip     text        NOT NULL DEFAULT '',
    user_agent    text        NOT NULL DEFAULT '',
    request_id    text        NOT NULL DEFAULT '',
    detail        text        NOT NULL DEFAULT ''
);
CREATE INDEX access_log_recent ON access_log (occurred_at DESC, id DESC);
CREATE INDEX access_log_tenant ON access_log (tenant_id, occurred_at DESC);
CREATE INDEX access_log_actor  ON access_log (actor_email, occurred_at DESC);

-- How long every log is kept. One number, read by the triggers that refuse
-- early deletes and by the purge below, so the two cannot disagree.
-- +goose StatementBegin
CREATE FUNCTION log_retention() RETURNS interval
LANGUAGE sql IMMUTABLE AS $$ SELECT interval '90 days' $$;
-- +goose StatementEnd

-- The audit log's trigger refused every delete, so nothing could ever expire
-- it. It now refuses edits and any delete of a row younger than the retention.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION reject_audit_mutation() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' AND OLD.occurred_at < now() - log_retention() THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION '% is append-only (attempted %)', TG_TABLE_NAME, TG_OP;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER access_log_append_only
    BEFORE UPDATE OR DELETE ON access_log
    FOR EACH ROW EXECUTE FUNCTION reject_audit_mutation();

-- The application appends and reads; it never edits or deletes evidence.
-- 00018 granted UPDATE and DELETE on the audit log; the trigger stopped them,
-- and now the grant does too.
REVOKE UPDATE, DELETE ON operator_audit_log FROM sms_app;
GRANT SELECT ON access_log TO sms_app;

-- The one way the application writes a row. It runs as the owner so it can
-- copy the tenant's name and the person's address onto the row, which the
-- application role, scoped to one tenant or none, often cannot read.
-- +goose StatementBegin
CREATE FUNCTION record_access(p_event text, p_actor_kind text, p_actor_id uuid,
    p_actor_email text, p_tenant uuid, p_subject_email text, p_ip text, p_user_agent text,
    p_request_id text, p_detail text)
RETURNS void
LANGUAGE sql SECURITY DEFINER
SET search_path = public
AS $$
    INSERT INTO access_log (event, actor_kind, actor_id, actor_email, tenant_id, tenant_name,
                            subject_email, client_ip, user_agent, request_id, detail)
    VALUES (p_event, p_actor_kind, p_actor_id,
            CASE WHEN p_actor_email <> '' THEN p_actor_email
                 WHEN p_actor_kind = 'user' THEN coalesce((SELECT email::text FROM users WHERE id = p_actor_id), '')
                 ELSE coalesce((SELECT email::text FROM operator_users WHERE id = p_actor_id), '') END,
            p_tenant, coalesce((SELECT name FROM tenants WHERE id = p_tenant), ''),
            p_subject_email, p_ip, p_user_agent, p_request_id, p_detail)
$$;
-- +goose StatementEnd
GRANT EXECUTE ON FUNCTION record_access(text, text, uuid, text, uuid, text, text, text, text, text) TO sms_app;

-- An impersonation session is an ordinary tenant session for the owner, plus
-- the operator who holds it. Revoked with the operator.
ALTER TABLE sessions ADD COLUMN impersonator_id uuid REFERENCES operator_users(id) ON DELETE CASCADE;
CREATE INDEX sessions_impersonator ON sessions (impersonator_id) WHERE impersonator_id IS NOT NULL;

-- resolve_session now names the operator behind an impersonation session, and
-- refuses one whose operator is no longer an admin.
DROP FUNCTION resolve_session(bytea);
-- +goose StatementBegin
CREATE FUNCTION resolve_session(p_token_hash bytea)
RETURNS TABLE (session_id uuid, tenant_id uuid, user_id uuid,
               impersonator_id uuid, impersonator_name text, impersonator_email text)
LANGUAGE sql SECURITY DEFINER STABLE
SET search_path = public
AS $$
    SELECT s.id, s.tenant_id, s.user_id, o.id, o.name, o.email::text
    FROM sessions s
    LEFT JOIN operator_users o ON o.id = s.impersonator_id
    WHERE s.token_hash = p_token_hash
      AND s.revoked_at IS NULL
      AND s.expires_at > now()
      AND (s.impersonator_id IS NULL OR o.role = 'admin')
$$;
-- +goose StatementEnd
GRANT EXECUTE ON FUNCTION resolve_session(bytea) TO sms_app;

-- Starting one revokes the operator's previous one, opens the new session as
-- the tenant's first owner, and records it, in one transaction. No row comes
-- back when the tenant does not exist or has no owner.
-- +goose StatementBegin
CREATE FUNCTION start_impersonation(p_operator uuid, p_tenant uuid, p_token_hash bytea,
    p_expires_at timestamptz, p_device text, p_browser text, p_ip text, p_user_agent text,
    p_request_id text)
RETURNS TABLE (session_id uuid, tenant_name text, owner_email text)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = public
AS $$
DECLARE
    v_operator operator_users%ROWTYPE;
    v_tenant   text;
    v_owner    uuid;
    v_email    text;
    v_session  uuid;
BEGIN
    -- Locked, so two starts at once by one operator cannot both survive.
    SELECT * INTO v_operator FROM operator_users WHERE id = p_operator FOR UPDATE;
    SELECT t.name INTO v_tenant FROM tenants t WHERE t.id = p_tenant;
    SELECT tu.user_id, u.email::text INTO v_owner, v_email
    FROM tenant_users tu JOIN users u ON u.id = tu.user_id
    WHERE tu.tenant_id = p_tenant AND tu.role = 'owner'
    ORDER BY tu.created_at, tu.user_id LIMIT 1;
    IF v_operator.id IS NULL OR v_operator.role <> 'admin' OR v_tenant IS NULL OR v_owner IS NULL THEN
        RETURN;
    END IF;

    PERFORM stop_impersonation(p_operator, p_ip, p_user_agent, p_request_id, 'replaced by a new session');

    INSERT INTO sessions (tenant_id, user_id, token_hash, device, browser, ip_address,
                          expires_at, impersonator_id)
    VALUES (p_tenant, v_owner, p_token_hash, p_device, p_browser, p_ip, p_expires_at, p_operator)
    RETURNING id INTO v_session;

    INSERT INTO access_log (event, actor_kind, actor_id, actor_email, tenant_id, tenant_name,
                            subject_email, client_ip, user_agent, request_id, detail)
    VALUES ('impersonation.started', 'operator', p_operator, v_operator.email, p_tenant, v_tenant,
            v_email, p_ip, p_user_agent, p_request_id,
            'session ' || v_session || ' until ' || to_char(p_expires_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'));

    RETURN QUERY SELECT v_session, v_tenant, v_email;
END;
$$;
-- +goose StatementEnd

-- Revokes every live impersonation session the operator holds, one stop row
-- each, and says how many there were.
-- +goose StatementBegin
CREATE FUNCTION stop_impersonation(p_operator uuid, p_ip text, p_user_agent text,
    p_request_id text, p_reason text)
RETURNS integer
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = public
AS $$
DECLARE
    v_count integer;
BEGIN
    WITH ended AS (
        UPDATE sessions SET revoked_at = now()
        WHERE impersonator_id = p_operator AND revoked_at IS NULL AND expires_at > now()
        RETURNING id, tenant_id, user_id
    )
    INSERT INTO access_log (event, actor_kind, actor_id, actor_email, tenant_id, tenant_name,
                            subject_email, client_ip, user_agent, request_id, detail)
    SELECT 'impersonation.stopped', 'operator', o.id, o.email, e.tenant_id, coalesce(t.name, ''),
           coalesce(u.email::text, ''), p_ip, p_user_agent, p_request_id,
           'session ' || e.id || ': ' || p_reason
    FROM ended e
    JOIN operator_users o ON o.id = p_operator
    LEFT JOIN tenants t ON t.id = e.tenant_id
    LEFT JOIN users u ON u.id = e.user_id;
    GET DIAGNOSTICS v_count = ROW_COUNT;
    RETURN v_count;
END;
$$;
-- +goose StatementEnd

-- Functions are executable by PUBLIC unless revoked; these are for the API alone.
REVOKE ALL ON FUNCTION start_impersonation(uuid, uuid, bytea, timestamptz, text, text, text, text, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION stop_impersonation(uuid, text, text, text, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION record_access(text, text, uuid, text, uuid, text, text, text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION start_impersonation(uuid, uuid, bytea, timestamptz, text, text, text, text, text) TO sms_app;
GRANT EXECUTE ON FUNCTION stop_impersonation(uuid, text, text, text, text) TO sms_app;

-- Every log loses what is older than the retention. Run hourly by the API;
-- returns what each table lost.
-- +goose StatementBegin
CREATE FUNCTION purge_expired_logs()
RETURNS TABLE (log text, removed bigint)
LANGUAGE plpgsql SECURITY DEFINER
SET search_path = public
AS $$
DECLARE
    v_cutoff timestamptz := now() - log_retention();
    v_n bigint;
BEGIN
    DELETE FROM operator_audit_log WHERE occurred_at < v_cutoff;
    GET DIAGNOSTICS v_n = ROW_COUNT; log := 'operator_audit_log'; removed := v_n; RETURN NEXT;
    DELETE FROM access_log WHERE occurred_at < v_cutoff;
    GET DIAGNOSTICS v_n = ROW_COUNT; log := 'access_log'; removed := v_n; RETURN NEXT;
    DELETE FROM user_activity WHERE occurred_at < v_cutoff;
    GET DIAGNOSTICS v_n = ROW_COUNT; log := 'user_activity'; removed := v_n; RETURN NEXT;
    DELETE FROM sessions WHERE coalesce(revoked_at, expires_at) < v_cutoff;
    GET DIAGNOSTICS v_n = ROW_COUNT; log := 'sessions'; removed := v_n; RETURN NEXT;
    DELETE FROM operator_sessions WHERE expires_at < v_cutoff;
    GET DIAGNOSTICS v_n = ROW_COUNT; log := 'operator_sessions'; removed := v_n; RETURN NEXT;
    DELETE FROM webhook_events WHERE occurred_at < v_cutoff;
    GET DIAGNOSTICS v_n = ROW_COUNT; log := 'webhook_events'; removed := v_n; RETURN NEXT;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION purge_expired_logs() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION purge_expired_logs() TO sms_app;

-- +goose Down
DROP FUNCTION record_access(text, text, uuid, text, uuid, text, text, text, text, text);
DROP FUNCTION purge_expired_logs();
DROP FUNCTION start_impersonation(uuid, uuid, bytea, timestamptz, text, text, text, text, text);
DROP FUNCTION stop_impersonation(uuid, text, text, text, text);
DROP FUNCTION resolve_session(bytea);
-- +goose StatementBegin
CREATE FUNCTION resolve_session(p_token_hash bytea)
RETURNS TABLE (session_id uuid, tenant_id uuid, user_id uuid)
LANGUAGE sql SECURITY DEFINER STABLE
SET search_path = public
AS $$
    SELECT id, tenant_id, user_id
    FROM sessions
    WHERE token_hash = p_token_hash
      AND revoked_at IS NULL
      AND expires_at > now()
$$;
-- +goose StatementEnd
GRANT EXECUTE ON FUNCTION resolve_session(bytea) TO sms_app;
DELETE FROM sessions WHERE impersonator_id IS NOT NULL;
ALTER TABLE sessions DROP COLUMN impersonator_id;
GRANT UPDATE, DELETE ON operator_audit_log TO sms_app;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION reject_audit_mutation() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'operator_audit_log is append-only (attempted %)', TG_OP;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
DROP TABLE access_log;
DROP FUNCTION log_retention();
