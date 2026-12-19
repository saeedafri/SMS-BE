-- Storage lab, step 1: baseline = the exact production DDL (as `SHOW CREATE TABLE sms.*`
-- prints it on 20 Dec 2026, i.e. 001..013 applied), in database lab.
-- One row per message in `messages` (the state after ReplacingMergeTree merges),
-- the real event rows (3 per sent message, 2 for rejected/failed), one ref per sent message.

DROP TABLE IF EXISTS lab.messages;
DROP TABLE IF EXISTS lab.message_events;
DROP TABLE IF EXISTS lab.message_refs;

CREATE TABLE lab.messages
(
    `tenant_id` UUID, `id` UUID, `campaign_id` Nullable(UUID), `campaign_name` Nullable(String),
    `journey_id` Nullable(UUID), `journey_name` Nullable(String), `conversation_id` Nullable(UUID),
    `channel` LowCardinality(String), `country` LowCardinality(String), `sender_header` String,
    `template_id` Nullable(UUID), `msisdn` String, `email` Nullable(String), `status` LowCardinality(String),
    `delivered_channel` Nullable(String), `error_code` Nullable(String), `error_class` Nullable(String),
    `fraud_flag` LowCardinality(String) DEFAULT 'none', `segments` UInt8, `cost_minor` Int64,
    `currency` LowCardinality(String), `route_id` Nullable(String), `carrier_ref` Nullable(String),
    `created_at` DateTime64(3), `sent_at` Nullable(DateTime64(3)), `delivered_at` Nullable(DateTime64(3)),
    `updated_at` DateTime64(3), `version` UInt64, `carrier` LowCardinality(String) DEFAULT '',
    `sent_by_kind` LowCardinality(String) DEFAULT '', `sent_by_id` Nullable(UUID), `read_at` Nullable(DateTime64(3)),
    `rendered_text` Nullable(String), `otp` Bool DEFAULT false, `dlr_stat` LowCardinality(Nullable(String)),
    `dlr_err` Nullable(String), `dlr_submitted_at` Nullable(DateTime64(3)), `dlr_done_at` Nullable(DateTime64(3)),
    `dlr_received_at` Nullable(DateTime64(3)), `dlr_raw` Nullable(String), `simulated` Bool DEFAULT false,
    `fallback_reason` LowCardinality(String) DEFAULT '', `provider_billing` Nullable(String),
    INDEX messages_carrier_ref carrier_ref TYPE bloom_filter(0.01) GRANULARITY 4
)
ENGINE = ReplacingMergeTree(version)
PARTITION BY toDate(created_at)
ORDER BY (tenant_id, created_at, id)
TTL toDateTime(created_at) + toIntervalDay(365)
SETTINGS index_granularity = 8192;

CREATE TABLE lab.message_events
(
    `tenant_id` UUID, `message_id` UUID, `from_state` LowCardinality(String), `to_state` LowCardinality(String),
    `error_code` Nullable(String), `detail` String, `occurred_at` DateTime64(3), `campaign_id` Nullable(UUID)
)
ENGINE = MergeTree
PARTITION BY toDate(occurred_at)
ORDER BY (tenant_id, message_id, occurred_at)
TTL toDateTime(occurred_at) + toIntervalDay(90)
SETTINGS index_granularity = 8192;

CREATE TABLE lab.message_refs
(
    `key` String, `tenant_id` UUID, `message_id` UUID, `created_at` DateTime64(3)
)
ENGINE = EmbeddedRocksDB(180000)
PRIMARY KEY key;

INSERT INTO lab.messages
SELECT tenant_id, id, campaign_id, NULL, NULL, NULL, NULL, 'SMS', 'IN', sender_header, template_id, msisdn, NULL,
       status, delivered_channel, error_code, error_class, 'none', segments, cost_minor, 'INR', route_id, carrier_ref,
       created_at, sent_at, delivered_at, updated_at, version, carrier, sent_by_kind, sent_by_id, NULL,
       rendered_text, otp, dlr_stat, dlr_err, dlr_submitted_at, dlr_done_at, dlr_received_at, dlr_raw, false, '', NULL
FROM lab.src ORDER BY created_at;

INSERT INTO lab.message_events
SELECT tenant_id, id, e.1, e.2, e.3, '', e.4, campaign_id
FROM lab.src
ARRAY JOIN arrayFilter(x -> x.2 != '', [
    ('', 'queued', CAST(NULL, 'Nullable(String)'), created_at),
    ('queued', if(status IN ('rejected', 'failed'), status, 'accepted'), if(status IN ('rejected', 'failed'), error_code, NULL), coalesce(sent_at, final_at)),
    ('accepted', if(status IN ('rejected', 'failed'), '', status), if(status IN ('rejected', 'failed'), NULL, error_code), final_at)
]) AS e
ORDER BY e.4;

INSERT INTO lab.message_refs
SELECT concat(carrier, ':', carrier_ref), tenant_id, id, created_at
FROM lab.src WHERE carrier_ref IS NOT NULL ORDER BY created_at;

OPTIMIZE TABLE lab.messages FINAL;
OPTIMIZE TABLE lab.message_events FINAL;
OPTIMIZE TABLE lab.message_refs;
