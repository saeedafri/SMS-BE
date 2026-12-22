-- +goose Up

-- Singleton leases: one row per role that exactly one process may play at a
-- time. Today there is one, "control-api": the one full node.
--
-- Why (multi-node review, 22 Dec 2026): two control-api processes with
-- NODE_ROLE=all on the same Postgres and ClickHouse were not refused. The
-- second copy dialled every SMPP bind again (bind_leases, 00103, are not
-- enforced yet), spent each RCS account's whole TPS again from its own
-- in-process limiter, and at boot resumed every 'sending' campaign as orphaned
-- — a live campaign sent TWICE — while releasing holds of pages the first node
-- still had in flight. cmd/control-api now takes this lease before settlement,
-- binds, campaign resume or any worker starts, renews it every TTL/3, stops if
-- it is lost and releases it last on a clean shutdown.
--
-- A row with an expiry and a fencing token, not pg_advisory_lock, for the
-- reasons given in 00103: an advisory lock dies silently with its connection;
-- this row says who holds it until when, judged by the database's clock, and
-- the fencing token rises on every change of hands so a paused old holder is
-- recognisable. instance is the process (random per boot), so two processes
-- given the same NODE_ID still cannot both hold it.
--
-- System state, not tenant data: no tenant_id, and only the operator pool
-- (app.operator = on) can see or move it, as with reconciler_watermarks (00101).

CREATE TABLE IF NOT EXISTS node_leases (
    name        text        PRIMARY KEY CHECK (name ~ '^[A-Za-z0-9._-]{1,64}$'),
    holder      text        NOT NULL CHECK (holder ~ '^[A-Za-z0-9._-]{1,64}$'),
    instance    uuid        NOT NULL,
    fencing     bigint      NOT NULL CHECK (fencing > 0),
    acquired_at timestamptz NOT NULL DEFAULT now(),
    renewed_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL
);

ALTER TABLE node_leases ENABLE ROW LEVEL SECURITY;
ALTER TABLE node_leases FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS node_leases_operator ON node_leases;
CREATE POLICY node_leases_operator ON node_leases
    FOR ALL USING (acting_as_operator()) WITH CHECK (acting_as_operator());

-- No DELETE: a release expires the row, so the fencing token keeps rising.
GRANT SELECT, INSERT, UPDATE ON node_leases TO sms_app;

-- +goose Down
DROP TABLE IF EXISTS node_leases;
