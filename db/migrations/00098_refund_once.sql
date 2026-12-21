-- +goose Up

-- Numbered 00098: unmerged branches hold 00095 to 00097. Written to run twice
-- harmlessly.

-- Every message whose hold was given back, by message: what makes a refund
-- happen once.
--
-- Settlement refunds in Postgres and writes the message's new row to
-- ClickHouse a writer flush later. A process that died in between left the
-- message looking unsettled, and the receipt log's replay or the next
-- reconciler sweep refunded it again: money invented, per crash, per message
-- in flight. A late submit outcome and the reconciler's expiry could do the
-- same to one message at once. Each refund now inserts its messages here in
-- the transaction that moves the money, and a message already here moves none.
CREATE TABLE IF NOT EXISTS message_releases (
    message_id  uuid        PRIMARY KEY,
    tenant_id   uuid        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    released_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE message_releases ENABLE ROW LEVEL SECURITY;
ALTER TABLE message_releases FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON message_releases;
CREATE POLICY tenant_isolation ON message_releases USING (tenant_id = current_tenant_id());
DROP POLICY IF EXISTS tenant_insert ON message_releases;
CREATE POLICY tenant_insert ON message_releases FOR INSERT WITH CHECK (tenant_id = current_tenant_id());

-- No UPDATE and no DELETE: a release happened or it did not. One row per
-- refunded message, about 60 bytes. A row is only needed while ClickHouse
-- still holds its message (365 days at most); pruning older ones is left to a
-- retention job rather than decided quietly here.
GRANT SELECT, INSERT ON message_releases TO sms_app;

-- A page's hold whose message rows are not known to have landed yet.
--
-- A campaign page (and a journey step, which is a one-recipient page) took its
-- hold, then wrote its queued rows. A crash or a failed write in between left
-- money held for messages that do not exist: the reconciler finds messages,
-- not holds, so nothing ever gave it back. The hold and this row now commit
-- together, and the row is deleted once the messages are written. One still
-- here later names exactly which messages to look for, and the ones that are
-- missing are released.
CREATE TABLE IF NOT EXISTS pending_holds (
    -- The hold's own ledger entry id.
    id           uuid        PRIMARY KEY,
    tenant_id    uuid        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    currency     text        NOT NULL,
    campaign_id  uuid,
    journey_id   uuid,
    journey_name text,
    -- The page's messages and what each was held for, in the same order.
    message_ids  uuid[]      NOT NULL,
    costs        bigint[]    NOT NULL,
    -- The rows' created_at, so they are read by primary key.
    created_at   timestamptz NOT NULL,
    held_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pending_holds_aligned CHECK (cardinality(message_ids) = cardinality(costs))
);
CREATE INDEX IF NOT EXISTS pending_holds_by_age ON pending_holds (held_at);
CREATE INDEX IF NOT EXISTS pending_holds_by_campaign ON pending_holds (campaign_id) WHERE campaign_id IS NOT NULL;

ALTER TABLE pending_holds ENABLE ROW LEVEL SECURITY;
ALTER TABLE pending_holds FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON pending_holds;
CREATE POLICY tenant_isolation ON pending_holds USING (tenant_id = current_tenant_id());
DROP POLICY IF EXISTS tenant_insert ON pending_holds;
CREATE POLICY tenant_insert ON pending_holds FOR INSERT WITH CHECK (tenant_id = current_tenant_id());
-- The sweep that finds forgotten holds reads across tenants; the release itself
-- runs tenant-scoped.
DROP POLICY IF EXISTS pending_holds_operator_read ON pending_holds;
CREATE POLICY pending_holds_operator_read ON pending_holds
    FOR SELECT USING (acting_as_operator());

GRANT SELECT, INSERT, DELETE ON pending_holds TO sms_app;

-- A journey send step is written down before it is sent: the message id it
-- will carry, and when. A process that dies after the send and before the
-- contact's step is saved left the contact on the old step, and the next cycle
-- sent it again. The next cycle now finds the id, looks for that message, and
-- moves on if it exists.
ALTER TABLE journey_enrollments
    ADD COLUMN IF NOT EXISTS sending_message_id uuid,
    ADD COLUMN IF NOT EXISTS sending_since timestamptz;

-- +goose Down
ALTER TABLE journey_enrollments DROP COLUMN IF EXISTS sending_message_id,
    DROP COLUMN IF EXISTS sending_since;
DROP TABLE IF EXISTS pending_holds;
DROP TABLE IF EXISTS message_releases;
