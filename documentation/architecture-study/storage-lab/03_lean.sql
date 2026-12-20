-- Storage lab, step 3: whole-table variants (e, f, g, i), built as real tables and
-- measured after OPTIMIZE FINAL, so the totals include marks, primary index and
-- per-part overhead, not just column data.

-- Derived values shared by every lean table.
DROP TABLE IF EXISTS lab.src2;

CREATE TABLE lab.src2 ENGINE = MergeTree ORDER BY n AS
SELECT tenant_idx + 1 AS tenant_u32, toUInt32(campaign_idx + 1) AS campaign_u32, toUInt32(template_idx + 1) AS template_u32,
       if(sent_by_id IS NULL, 0, tenant_idx + 1) AS sent_by_u32, toUInt8(carrier_idx + 1) AS carrier_u8,
       toUInt16(if(route_id IS NULL, 0, carrier_idx * 2 + n % 2 + 1)) AS route_u16,
       toUInt64(substring(msisdn, 2)) AS msisdn_u64,
       if(carrier_ref IS NULL, 0, if(carrier_idx = 1, reinterpretAsUInt64(reverse(unhex(carrier_ref))), toUInt64(carrier_ref))) AS ref_u64,
       toUInt32(ifNull(dateDiff('millisecond', created_at, sent_at), 0)) AS sent_off_ms,
       toUInt32(dateDiff('millisecond', created_at, final_at)) AS final_off_ms,
       toUInt32(ifNull(dateDiff('millisecond', final_at, dlr_received_at), 0)) AS dlr_off_ms,
       *  -- includes snow (the time-ordered id, from lab.ids, step 2b)
FROM lab.src INNER JOIN lab.ids USING n;

-- ---------------------------------------------------------------- (g1) lean
-- Answers per message: who sent it (tenant, campaign, template, api key), to whom,
-- through which carrier/route, carrier's reference, every timestamp (queued, sent,
-- settled, receipt), status and error, segments and cost, and the text (template
-- id + variables: re-render with the template version in Postgres).
DROP TABLE IF EXISTS lab.g1_messages;

CREATE TABLE lab.g1_messages
(
    tenant_id     UInt32                    CODEC(ZSTD(1)),
    id            UInt64                    CODEC(T64, ZSTD(1)),  -- time-ordered: created_at is inside it
    created_at    DateTime64(3) ALIAS fromUnixTimestamp64Milli(toInt64(bitShiftRight(id, 22)) + 1767225600000),
    campaign_id   UInt32                    CODEC(ZSTD(1)),       -- 0 = none; Postgres campaigns.seq
    template_id   UInt32                    CODEC(ZSTD(1)),       -- 0 = none; Postgres templates.seq
    sent_by_id    UInt32                    CODEC(ZSTD(1)),       -- 0 = campaign; else api key / user seq
    sender_header LowCardinality(String)    CODEC(ZSTD(1)),
    msisdn        UInt64                    CODEC(T64, ZSTD(1)),  -- 919876543210
    channel       Enum8('SMS' = 1, 'RCS' = 2, 'WHATSAPP' = 3, 'EMAIL' = 4, 'VOICE' = 5) CODEC(ZSTD(1)),
    status        Enum8('queued' = 1, 'accepted' = 2, 'delivered' = 3, 'undelivered' = 4,
                        'expired' = 5, 'rejected' = 6, 'failed' = 7, 'read' = 8) CODEC(ZSTD(1)),
    error_code    LowCardinality(String)    CODEC(ZSTD(1)),
    dlr_err       LowCardinality(String)    CODEC(ZSTD(1)),
    carrier       UInt8                     CODEC(ZSTD(1)),
    route         UInt16                    CODEC(ZSTD(1)),
    carrier_ref   UInt64                    CODEC(ZSTD(1)),       -- numeric or hex refs; else carrier_ref_s
    carrier_ref_s String DEFAULT ''         CODEC(ZSTD(1)),
    sent_ms       UInt32                    CODEC(T64, ZSTD(1)),  -- sent_at      = created_at + sent_ms
    settled_ms    UInt32                    CODEC(T64, ZSTD(1)),  -- delivered/failed/expired at = created_at + settled_ms
    dlr_ms        UInt32                    CODEC(T64, ZSTD(1)),  -- receipt received = settled + dlr_ms
    segments      UInt8                     CODEC(ZSTD(1)),
    cost_minor    UInt32                    CODEC(T64, ZSTD(1)),  -- currency is the tenant's
    flags         UInt8                     CODEC(ZSTD(1)),       -- 1 otp, 2 simulated, 4 fallback
    vars          Array(String)             CODEC(ZSTD(1)),       -- template variables (empty for otp)
    version       UInt8                     CODEC(ZSTD(1))
)
ENGINE = ReplacingMergeTree(version)
PARTITION BY intDiv(id, 362387865600000)          -- one day of ids (86,400,000 ms << 22)
ORDER BY (tenant_id, id)
TTL toDateTime(intDiv(id, 4194304000) + 1767225600) + INTERVAL 365 DAY;

INSERT INTO lab.g1_messages (tenant_id, id, campaign_id, template_id, sent_by_id, sender_header, msisdn, channel, status,
    error_code, dlr_err, carrier, route, carrier_ref, sent_ms, settled_ms, dlr_ms, segments, cost_minor, flags, vars, version)
SELECT tenant_u32, snow, campaign_u32, template_u32, sent_by_u32, sender_header, msisdn_u64, 'SMS', status,
       ifNull(error_code, ''), ifNull(dlr_err, ''), carrier_u8, route_u16, ref_u64, sent_off_ms, final_off_ms, dlr_off_ms,
       segments, toUInt32(cost_minor), toUInt8(otp), if(otp, [], tvars), toUInt8(version)
FROM lab.src2;

OPTIMIZE TABLE lab.g1_messages FINAL;

-- ---------------------------------------------------------------- (g2) lean-min
-- Same, without the text variables and the carrier reference, times in seconds:
-- "was it delivered, when, what did it cost" and nothing else.
DROP TABLE IF EXISTS lab.g2_messages;

CREATE TABLE lab.g2_messages
(
    tenant_id     UInt32                 CODEC(ZSTD(1)),
    id            UInt64                 CODEC(T64, ZSTD(1)),
    campaign_id   UInt32                 CODEC(ZSTD(1)),
    template_id   UInt32                 CODEC(ZSTD(1)),
    msisdn        UInt64                 CODEC(T64, ZSTD(1)),
    status        Enum8('queued' = 1, 'accepted' = 2, 'delivered' = 3, 'undelivered' = 4,
                        'expired' = 5, 'rejected' = 6, 'failed' = 7, 'read' = 8) CODEC(ZSTD(1)),
    error_code    LowCardinality(String) CODEC(ZSTD(1)),
    carrier       UInt8                  CODEC(ZSTD(1)),
    settled_s     UInt32                 CODEC(T64, ZSTD(1)),
    segments      UInt8                  CODEC(ZSTD(1)),
    cost_minor    UInt32                 CODEC(T64, ZSTD(1)),
    version       UInt8                  CODEC(ZSTD(1))
)
ENGINE = ReplacingMergeTree(version)
PARTITION BY intDiv(id, 362387865600000)
ORDER BY (tenant_id, id);

INSERT INTO lab.g2_messages
SELECT tenant_u32, snow, campaign_u32, template_u32, msisdn_u64, status, ifNull(error_code, ''), carrier_u8,
       intDiv(final_off_ms, 1000), segments, toUInt32(cost_minor), toUInt8(version)
FROM lab.src2;

OPTIMIZE TABLE lab.g2_messages FINAL;

-- ---------------------------------------------------------------- (e2) lean events
-- If a transition log is still wanted (instead of folding it into the row).
DROP TABLE IF EXISTS lab.e2_message_events;

CREATE TABLE lab.e2_message_events
(
    tenant_id   UInt32 CODEC(ZSTD(1)),
    message_id  UInt64 CODEC(T64, ZSTD(1)),
    from_state  Enum8('' = 0, 'queued' = 1, 'accepted' = 2, 'delivered' = 3, 'undelivered' = 4, 'expired' = 5, 'rejected' = 6, 'failed' = 7, 'read' = 8) CODEC(ZSTD(1)),
    to_state    Enum8('' = 0, 'queued' = 1, 'accepted' = 2, 'delivered' = 3, 'undelivered' = 4, 'expired' = 5, 'rejected' = 6, 'failed' = 7, 'read' = 8) CODEC(ZSTD(1)),
    error_code  LowCardinality(String) CODEC(ZSTD(1)),
    at_ms       UInt32 CODEC(T64, ZSTD(1)),   -- ms after the message's created_at (inside message_id)
    campaign_id UInt32 CODEC(ZSTD(1))
)
ENGINE = MergeTree
PARTITION BY intDiv(message_id, 362387865600000)
ORDER BY (tenant_id, message_id, at_ms);

INSERT INTO lab.e2_message_events
SELECT tenant_u32, snow, e.1, e.2, ifNull(e.3, ''), e.4, campaign_u32
FROM lab.src2
ARRAY JOIN arrayFilter(x -> x.2 != '', [
    ('', 'queued', CAST(NULL, 'Nullable(String)'), toUInt32(0)),
    ('queued', if(status IN ('rejected', 'failed'), status, 'accepted'), if(status IN ('rejected', 'failed'), error_code, NULL), if(status IN ('rejected', 'failed'), final_off_ms, sent_off_ms)),
    ('accepted', if(status IN ('rejected', 'failed'), '', status), if(status IN ('rejected', 'failed'), NULL, error_code), final_off_ms)
]) AS e
;

OPTIMIZE TABLE lab.e2_message_events FINAL;

-- ---------------------------------------------------------------- (f) message_refs
-- f2: RocksDB, same string key, leaner value (UInt32 tenant, UInt64 id; created_at is in the id).
DROP TABLE IF EXISTS lab.f2_refs_rocks_lean;

CREATE TABLE lab.f2_refs_rocks_lean (key String, tenant_id UInt32, message_id UInt64)
ENGINE = EmbeddedRocksDB(180000) PRIMARY KEY key;

INSERT INTO lab.f2_refs_rocks_lean SELECT concat(carrier, ':', carrier_ref), tenant_u32, snow FROM lab.src2 WHERE carrier_ref IS NOT NULL;

OPTIMIZE TABLE lab.f2_refs_rocks_lean;

-- f3: RocksDB, 8-byte binary key = hash(carrier, ref).
DROP TABLE IF EXISTS lab.f3_refs_rocks_hash;

CREATE TABLE lab.f3_refs_rocks_hash (key UInt64, tenant_id UInt32, message_id UInt64)
ENGINE = EmbeddedRocksDB(180000) PRIMARY KEY key;

INSERT INTO lab.f3_refs_rocks_hash SELECT cityHash64(carrier, carrier_ref), tenant_u32, snow FROM lab.src2 WHERE carrier_ref IS NOT NULL;

OPTIMIZE TABLE lab.f3_refs_rocks_hash;

-- f4: MergeTree keyed by (carrier, ref) with a 50 h TTL, string ref.
DROP TABLE IF EXISTS lab.f4_refs_mt;

CREATE TABLE lab.f4_refs_mt
(
    carrier LowCardinality(String) CODEC(ZSTD(1)), ref String CODEC(ZSTD(1)),
    tenant_id UInt32 CODEC(ZSTD(1)), message_id UInt64 CODEC(ZSTD(1)), created_at DateTime CODEC(ZSTD(1))
)
ENGINE = MergeTree ORDER BY (carrier, ref)
TTL created_at + INTERVAL 50 HOUR SETTINGS ttl_only_drop_parts = 1;

INSERT INTO lab.f4_refs_mt SELECT carrier, carrier_ref, tenant_u32, snow, toDateTime(created_at) FROM lab.src2 WHERE carrier_ref IS NOT NULL;

OPTIMIZE TABLE lab.f4_refs_mt FINAL;

-- f5: MergeTree keyed by a 64-bit hash of (carrier, ref).
DROP TABLE IF EXISTS lab.f5_refs_mt_hash;

CREATE TABLE lab.f5_refs_mt_hash
(
    ref_hash UInt64 CODEC(Delta, ZSTD(1)), tenant_id UInt32 CODEC(ZSTD(1)), message_id UInt64 CODEC(ZSTD(1))
)
ENGINE = MergeTree ORDER BY ref_hash;

INSERT INTO lab.f5_refs_mt_hash SELECT cityHash64(carrier, carrier_ref), tenant_u32, snow FROM lab.src2 WHERE carrier_ref IS NOT NULL;

OPTIMIZE TABLE lab.f5_refs_mt_hash FINAL;

-- ---------------------------------------------------------------- (i) counters only
-- The production rollup DDL, fed with the same day.
DROP TABLE IF EXISTS lab.i_rollup_hourly;

CREATE TABLE lab.i_rollup_hourly
(
    tenant_id UUID, hour DateTime, channel LowCardinality(String), country LowCardinality(String),
    status LowCardinality(String), message_count UInt64, segment_count UInt64, cost_minor Int64,
    currency LowCardinality(String)
)
ENGINE = SummingMergeTree((message_count, segment_count, cost_minor))
PARTITION BY toYYYYMM(hour)
ORDER BY (tenant_id, hour, channel, country, status, currency);

INSERT INTO lab.i_rollup_hourly
SELECT tenant_id, toStartOfHour(created_at), 'SMS', 'IN', status, count(), sum(segments), sum(cost_minor), 'INR'
FROM lab.src GROUP BY tenant_id, toStartOfHour(created_at), status;

OPTIMIZE TABLE lab.i_rollup_hourly FINAL;

-- With campaign and carrier as extra dimensions (what a deliverability report needs).
DROP TABLE IF EXISTS lab.i2_rollup_hourly_campaign;

CREATE TABLE lab.i2_rollup_hourly_campaign
(
    tenant_id UInt32, hour DateTime, campaign_id UInt32, carrier UInt8, status LowCardinality(String),
    error_code LowCardinality(String), message_count UInt64, segment_count UInt64, cost_minor Int64
)
ENGINE = SummingMergeTree((message_count, segment_count, cost_minor))
PARTITION BY toYYYYMM(hour)
ORDER BY (tenant_id, hour, campaign_id, carrier, status, error_code);

INSERT INTO lab.i2_rollup_hourly_campaign
SELECT tenant_u32, toStartOfHour(created_at), campaign_u32, carrier_u8, status, ifNull(error_code, ''), count(), sum(segments), sum(cost_minor)
FROM lab.src2 GROUP BY ALL;

OPTIMIZE TABLE lab.i2_rollup_hourly_campaign FINAL;

SELECT 'g1 rows (must be 1,000,000: ids unique)', count() FROM lab.g1_messages;
