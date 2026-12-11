-- A campaign's live counts, summed from its messages' transitions.
--
-- The campaign page used to count with SELECT ... FROM messages FINAL WHERE
-- tenant_id = ? AND campaign_id = ?, which reads every message the tenant has
-- ever sent, on every poll: crores of rows a refresh once a tenant sends at
-- scale. Every transition already writes an event naming its from and to
-- state; with the campaign on the event, +1 to and -1 from is the count.
ALTER TABLE message_events ADD COLUMN IF NOT EXISTS campaign_id Nullable(UUID);

CREATE TABLE IF NOT EXISTS campaign_counts
(
    tenant_id   UUID,
    campaign_id UUID,
    status      LowCardinality(String),
    delta       Int64
)
ENGINE = SummingMergeTree(delta)
ORDER BY (tenant_id, campaign_id, status);

-- Campaigns sent before this table existed, counted once from their rows. Only
-- into an empty table: the file runs on every deploy.
INSERT INTO campaign_counts
SELECT tenant_id, assumeNotNull(campaign_id), status, toInt64(count())
FROM messages FINAL
WHERE campaign_id IS NOT NULL AND (SELECT count() FROM campaign_counts) = 0
GROUP BY tenant_id, campaign_id, status;

CREATE MATERIALIZED VIEW IF NOT EXISTS campaign_counts_from_events TO campaign_counts AS
SELECT tenant_id, assumeNotNull(campaign_id) AS campaign_id,
       change.1 AS status, change.2 AS delta
FROM message_events
ARRAY JOIN arrayFilter(c -> c.1 != '', [(to_state, toInt64(1)), (from_state, toInt64(-1))]) AS change
WHERE campaign_id IS NOT NULL AND from_state != to_state;

-- An operator's id for a message, back to the message. A delivery receipt
-- names nothing else. A key-value table (RocksDB inside ClickHouse): a receipt
-- is a point lookup, which a MergeTree sorted by time cannot answer without
-- reading the tenant's history. Kept 50 hours, just past the 48-hour receipt
-- window after which the reconciler expires the message anyway; RocksDB drops
-- older keys as it compacts. Measured against Postgres, Redis and a MergeTree
-- sorted by key (cmd/loadtest/refbench): the only one that held 7,600 writes
-- and lookups a second on this hardware without the dataset living in RAM.
CREATE TABLE IF NOT EXISTS message_refs
(
    key        String,
    tenant_id  UUID,
    message_id UUID,
    created_at DateTime64(3)
)
ENGINE = EmbeddedRocksDB(180000)
PRIMARY KEY key;
