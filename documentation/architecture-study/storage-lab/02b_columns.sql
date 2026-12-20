-- Storage lab, step 2b: a "column lab". One table holding several encodings of the
-- same values side by side. A MergeTree stores every column in its own file (wide
-- parts), so per-column compressed bytes in system.columns isolate the cost of each
-- encoding exactly; the sort order is shared, and it is the production one
-- (tenant, then time: a time-ordered id sorts the same way as created_at).

-- Time-ordered 64-bit ids, as a sender would issue them: 41 bits of ms since
-- 2026-01-01 UTC, 10 bits of node (4 sender nodes here), 12 bits of a per-node
-- per-ms sequence. Built once here and reused by step 3.
DROP TABLE IF EXISTS lab.ids;

CREATE TABLE lab.ids ENGINE = MergeTree ORDER BY n AS
SELECT n, bitOr(bitOr(bitShiftLeft(toUInt64(ms - 1767225600000), 22), bitShiftLeft(node, 12)), seq) AS snow
FROM
(
    SELECT n, ms, node, toUInt64(row_number() OVER (PARTITION BY ms, node ORDER BY n) - 1) AS seq
    FROM (SELECT n, toUnixTimestamp64Milli(created_at) AS ms, toUInt64(cityHash64(93, n) % 4) AS node FROM lab.src)
);

DROP TABLE IF EXISTS lab.x_cols;

CREATE TABLE lab.x_cols
(
    -- sort key
    tenant_u32        UInt32 CODEC(ZSTD(1)),
    created_at        DateTime64(3) CODEC(ZSTD(1)),
    created_at_dd     DateTime64(3) CODEC(DoubleDelta, ZSTD(1)),
    created_at_s      DateTime CODEC(ZSTD(1)),

    -- (b) message id
    id_uuid4          UUID CODEC(ZSTD(1)),
    id_uuid4_lz4      UUID,
    id_uuid7          UUID CODEC(ZSTD(1)),
    id_uuid7_hi       UInt64 CODEC(Delta, ZSTD(1)),
    id_uuid7_lo       UInt64 CODEC(ZSTD(1)),
    id_snow           UInt64 CODEC(ZSTD(1)),
    id_snow_delta     UInt64 CODEC(Delta, ZSTD(1)),
    id_snow_dd        UInt64 CODEC(DoubleDelta, ZSTD(1)),
    id_snow_t64       UInt64 CODEC(T64, ZSTD(1)),

    -- (b) tenant / campaign / template / api key as dictionary ids vs UUID
    tenant_uuid       UUID CODEC(ZSTD(1)),
    campaign_uuid     Nullable(UUID) CODEC(ZSTD(1)),
    campaign_u32      UInt32 CODEC(ZSTD(1)),
    template_uuid     Nullable(UUID) CODEC(ZSTD(1)),
    template_u32      UInt32 CODEC(ZSTD(1)),
    sent_by_uuid      Nullable(UUID) CODEC(ZSTD(1)),
    sent_by_u32       UInt32 CODEC(ZSTD(1)),
    route_str         Nullable(String) CODEC(ZSTD(1)),
    route_lc          LowCardinality(Nullable(String)) CODEC(ZSTD(1)),
    route_u8          UInt8 CODEC(ZSTD(1)),
    sender_str        String CODEC(ZSTD(1)),
    sender_lc         LowCardinality(String) CODEC(ZSTD(1)),

    -- (c) phone number
    msisdn_str_lz4    String,
    msisdn_str        String CODEC(ZSTD(1)),
    msisdn_u64        UInt64 CODEC(ZSTD(1)),
    msisdn_u64_t64    UInt64 CODEC(T64, ZSTD(1)),
    msisdn_u64_z6     UInt64 CODEC(ZSTD(6)),

    -- (d) text and receipt
    text_lz4          Nullable(String),
    text_z1           Nullable(String) CODEC(ZSTD(1)),
    text_z6           Nullable(String) CODEC(ZSTD(6)),
    tvars_arr         Array(String) CODEC(ZSTD(1)),
    tvars_joined      String CODEC(ZSTD(1)),
    tvars_joined_z6   String CODEC(ZSTD(6)),
    dlr_raw_z1        Nullable(String) CODEC(ZSTD(1)),
    dlr_raw_z6        Nullable(String) CODEC(ZSTD(6)),
    carrier_ref_str   Nullable(String) CODEC(ZSTD(1)),
    carrier_ref_u64   UInt64 CODEC(ZSTD(1)),
    carrier_u8        UInt8 CODEC(ZSTD(1)),

    -- (a/g) times as offsets from created_at, statuses, money
    sent_at           Nullable(DateTime64(3)) CODEC(ZSTD(1)),
    delivered_at      Nullable(DateTime64(3)) CODEC(ZSTD(1)),
    dlr_received_at   Nullable(DateTime64(3)) CODEC(ZSTD(1)),
    updated_at        DateTime64(3) CODEC(ZSTD(1)),
    sent_off_ms       UInt32 CODEC(ZSTD(1)),
    sent_off_ms_t64   UInt32 CODEC(T64, ZSTD(1)),
    final_off_ms      UInt32 CODEC(ZSTD(1)),
    final_off_ms_t64  UInt32 CODEC(T64, ZSTD(1)),
    final_off_s       UInt32 CODEC(T64, ZSTD(1)),
    dlr_recv_off_ms   UInt32 CODEC(T64, ZSTD(1)),
    status_lc         LowCardinality(String) CODEC(ZSTD(1)),
    status_enum       Enum8('queued' = 1, 'accepted' = 2, 'delivered' = 3, 'undelivered' = 4, 'expired' = 5, 'rejected' = 6, 'failed' = 7) CODEC(ZSTD(1)),
    error_code_str    Nullable(String) CODEC(ZSTD(1)),
    error_code_lc     LowCardinality(String) CODEC(ZSTD(1)),
    dlr_err_lc        LowCardinality(String) CODEC(ZSTD(1)),
    cost_i64          Int64 CODEC(ZSTD(1)),
    cost_u16_t64      UInt16 CODEC(T64, ZSTD(1)),
    version_u64       UInt64 CODEC(ZSTD(1)),
    version_u8        UInt8 CODEC(ZSTD(1))
)
ENGINE = MergeTree
ORDER BY (tenant_u32, created_at)
SETTINGS min_bytes_for_wide_part = 0;

INSERT INTO lab.x_cols
SELECT
    tenant_idx + 1, created_at, created_at, created_at,
    id, id, id7, u7hi, u7lo,
    snow, snow, snow, snow,
    tenant_id, campaign_id, toUInt32(campaign_idx + 1), template_id, toUInt32(template_idx + 1),
    sent_by_id, if(sent_by_id IS NULL, 0, tenant_idx + 1),
    route_id, route_id, if(route_id IS NULL, 0, carrier_idx * 2 + n % 2 + 1),
    sender_header, sender_header,
    msisdn, msisdn, toUInt64(substring(msisdn, 2)), toUInt64(substring(msisdn, 2)), toUInt64(substring(msisdn, 2)),
    rendered_text, rendered_text, rendered_text, tvars, arrayStringConcat(tvars, '\x1f'), arrayStringConcat(tvars, '\x1f'),
    dlr_raw, dlr_raw,
    carrier_ref, if(carrier_ref IS NULL, 0, if(carrier_idx = 1, reinterpretAsUInt64(reverse(unhex(carrier_ref))), toUInt64(carrier_ref))),
    carrier_idx + 1,
    sent_at, delivered_at, dlr_received_at, updated_at,
    toUInt32(ifNull(dateDiff('millisecond', created_at, sent_at), 0)), toUInt32(ifNull(dateDiff('millisecond', created_at, sent_at), 0)),
    toUInt32(dateDiff('millisecond', created_at, final_at)), toUInt32(dateDiff('millisecond', created_at, final_at)),
    toUInt32(dateDiff('second', created_at, final_at)),
    toUInt32(ifNull(dateDiff('millisecond', final_at, dlr_received_at), 0)),
    status, status, error_code, ifNull(error_code, ''), ifNull(dlr_err, ''),
    cost_minor, cost_minor, version, version
FROM
(
    SELECT *,
        -- UUIDv7: 48-bit ms, version 7, 74 random bits (hi = ms<<16 | 0x7000 | 12 random bits)
        toUUID(concat(substring(H, 1, 8), '-', substring(H, 9, 4), '-', substring(H, 13, 4), '-',
                      substring(L, 1, 4), '-', substring(L, 5, 12))) AS id7
    FROM
    (
        SELECT *,
            bitOr(bitShiftLeft(toUInt64(toUnixTimestamp64Milli(created_at)), 16), toUInt64(28672 + cityHash64(90, n) % 4096)) AS u7hi,
            bitOr(toUInt64(9223372036854775808), cityHash64(91, n) % 4611686018427387904) AS u7lo,
            leftPad(lower(hex(u7hi)), 16, '0') AS H, leftPad(lower(hex(u7lo)), 16, '0') AS L
        FROM lab.src INNER JOIN lab.ids USING n
    )
)
;

OPTIMIZE TABLE lab.x_cols FINAL;

SELECT name, type, compression_codec AS codec,
       round(data_compressed_bytes / 1e6, 2) AS B_per_msg, round(data_uncompressed_bytes / 1e6, 2) AS raw_B_per_msg
FROM system.columns WHERE database = 'lab' AND table = 'x_cols' ORDER BY position
FORMAT PrettyCompactMonoBlock;
