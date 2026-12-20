-- +goose Up

-- Where the reconciler has got to, kept across restarts.
--
-- The reconciler re-read a whole 6 h band of messages through FINAL on every
-- call, up to 40 calls a tick, plus up to 8 more bands of history per call:
-- at 100 crore messages a day, 225 to 1,000 crore rows read every 15 minutes
-- on a 2-vCPU box (review-sendpath-money finding 3). It now reads each
-- message once, as its created_at passes the validity cutoff, and remembers
-- how far it got here. A restart, or a reconciler down for a day, resumes
-- from this row instead of re-reading or skipping anything.
--
-- System state, not tenant data: no tenant_id, and only the operator pool
-- (app.operator = on) can see or move it. One row per position name.
CREATE TABLE IF NOT EXISTS reconciler_watermarks (
    name       text        PRIMARY KEY,
    -- Every message created before this has been judged by the reconciler.
    position   timestamptz NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE reconciler_watermarks ENABLE ROW LEVEL SECURITY;
ALTER TABLE reconciler_watermarks FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS reconciler_watermarks_operator ON reconciler_watermarks;
CREATE POLICY reconciler_watermarks_operator ON reconciler_watermarks
    FOR ALL USING (acting_as_operator()) WITH CHECK (acting_as_operator());

-- No DELETE: a position only moves.
GRANT SELECT, INSERT, UPDATE ON reconciler_watermarks TO sms_app;

-- +goose Down
DROP TABLE IF EXISTS reconciler_watermarks;
