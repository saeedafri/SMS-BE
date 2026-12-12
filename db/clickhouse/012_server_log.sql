-- Every line the API logs, kept 90 days.
--
-- The process wrote these to stdout only, where Docker keeps 250 MB and then
-- drops the oldest: under load that is hours, not months. Each request line
-- names the caller (session, API key, operator, or an operator signed in as a
-- tenant), the address, the browser, the route and the outcome, so this is the
-- record of who reached what. Columns are what an investigation filters by;
-- everything else on the line is kept whole in attrs.
CREATE TABLE IF NOT EXISTS server_log
(
    at            DateTime64(3),
    level         LowCardinality(String),
    msg           LowCardinality(String),
    request_id    String,
    method        LowCardinality(String),
    route         LowCardinality(String),
    status        UInt16,
    duration_ms   Float32,
    auth          LowCardinality(String),
    tenant_id     String,
    user_id       String,
    operator      String,
    client_ip     String,
    user_agent    String,
    error_code    LowCardinality(String),
    attrs         String CODEC(ZSTD(3))
)
ENGINE = MergeTree
PARTITION BY toDate(at)
ORDER BY (at, tenant_id)
TTL toDateTime(at) + INTERVAL 90 DAY
SETTINGS ttl_only_drop_parts = 1;

-- A message's state history was kept 30 days while the message itself is kept
-- 90 by default. It now lasts as long as the default message log. Every deploy
-- re-runs this file, so the existing parts are not rewritten each time: they
-- pick the new TTL up as they merge.
ALTER TABLE message_events MODIFY TTL toDateTime(occurred_at) + INTERVAL 90 DAY
    SETTINGS materialize_ttl_after_modify = 0;
