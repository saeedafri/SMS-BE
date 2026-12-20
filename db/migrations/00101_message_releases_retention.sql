-- +goose Up

-- message_releases kept one row for every refunded message, forever: at 100
-- crore messages a day and 10-20% refunded, 10-20 GB a day of heap, index and
-- WAL (review-sendpath-money finding 4). A row is only needed while a second
-- refund of its message is possible, and that window is bounded: every path
-- that refunds acts on a message within the validity window (48 h), a late
-- submit outcome arrives within 48 h of the send, and a crash between a refund
-- and its row is repaired by the next boot's receipt-log replay. The retention
-- job (sending.MessageReleaseRetention, 4 days) deletes older rows in batches;
-- the margin over 48 h is a process or reconciler outage of up to ~2 days.
--
-- What the table holds is a message id, a tenant id and a time — no personal
-- data — and pruning it removes nothing the ledger does not already record.

-- BRIN, not B-tree: rows arrive in released_at order, so a block-range summary
-- of a few kilobytes finds the old ones, where a B-tree would add ~30 bytes a
-- row to a table this job exists to keep small. Built in one pass; at today's
-- size it takes milliseconds.
CREATE INDEX IF NOT EXISTS message_releases_by_age ON message_releases USING brin (released_at);

-- Tenants read and insert their own rows and nothing more: the tenant policy
-- was FOR ALL, which would have let a tenant-scoped transaction delete a
-- release — the one row that stops a second refund — once DELETE is granted.
DROP POLICY IF EXISTS tenant_isolation ON message_releases;
CREATE POLICY tenant_isolation ON message_releases FOR SELECT USING (tenant_id = current_tenant_id());

-- Only the operator pool (app.operator = on), which runs the retention job,
-- may see across tenants and delete, and only what it can see.
DROP POLICY IF EXISTS message_releases_operator_read ON message_releases;
CREATE POLICY message_releases_operator_read ON message_releases
    FOR SELECT USING (acting_as_operator());
DROP POLICY IF EXISTS message_releases_operator_prune ON message_releases;
CREATE POLICY message_releases_operator_prune ON message_releases
    FOR DELETE USING (acting_as_operator());

GRANT DELETE ON message_releases TO sms_app;

-- +goose Down
REVOKE DELETE ON message_releases FROM sms_app;
DROP POLICY IF EXISTS message_releases_operator_prune ON message_releases;
DROP POLICY IF EXISTS message_releases_operator_read ON message_releases;
DROP POLICY IF EXISTS tenant_isolation ON message_releases;
CREATE POLICY tenant_isolation ON message_releases USING (tenant_id = current_tenant_id());
DROP INDEX IF EXISTS message_releases_by_age;
