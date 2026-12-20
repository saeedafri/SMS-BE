-- Storage lab, step 7: designs that store each fact once (the "< 1 GB/day" floor).
--
-- j/k  Outcome log for campaign traffic. A message is (campaign_id, seq), seq being its
--      position in the campaign's frozen audience snapshot. Recipient, text, sender,
--      template, route and rate are rebuilt from the campaign row + snapshot + template
--      version + rate card. Per message only what the network told us is stored.
-- l    Audience snapshot: each campaign's recipient list stored once.
-- m    API / OTP traffic (no campaign): the minimal lossless row.
-- n    Carrier references: random vs sequential-per-bind formats.
--
-- Every table is a column lab (each column its own file), so system.columns gives the
-- cost of each encoding exactly; one table per sort order.
-- Built from lab.src2 (step 3) and, for the density check, lab.src_d/lab.ids_d (step 6).

-- ------------------------------------------------------------------ j/k outcome log
-- seq = send order inside the campaign (dispatch walks the snapshot in order), so
-- sent offsets grow with seq. Error dictionary: (our error_code, carrier err) -> UInt16.
DROP TABLE IF EXISTS lab.err_dict;

CREATE TABLE lab.err_dict ENGINE = MergeTree ORDER BY code AS
SELECT toUInt16(row_number() OVER (ORDER BY ec, de)) AS code, ec, de
FROM (SELECT DISTINCT ifNull(error_code, '') AS ec, ifNull(dlr_err, '') AS de FROM lab.src WHERE error_code IS NOT NULL);

DROP TABLE IF EXISTS lab.j_outcome;

CREATE TABLE lab.j_outcome
(
    campaign_id      UInt32 CODEC(ZSTD(3)),
    seq              UInt32 CODEC(Delta, ZSTD(3)),
    -- j: millisecond timings
    status           Enum8('queued' = 1, 'accepted' = 2, 'delivered' = 3, 'undelivered' = 4, 'expired' = 5, 'rejected' = 6, 'failed' = 7, 'read' = 8) CODEC(ZSTD(3)),
    err              UInt16 CODEC(ZSTD(3)),                 -- 0 = none, else err_dict.code
    sent_off_ms      UInt32 CODEC(Delta, ZSTD(3)),          -- sent_at - campaign start
    sent_off_ms_dd   UInt32 CODEC(DoubleDelta, ZSTD(3)),
    sent_off_ms_t64  UInt32 CODEC(T64, ZSTD(3)),
    sent_off_ms_z9   UInt32 CODEC(Delta, ZSTD(9)),
    dlr_after_ms     UInt32 CODEC(T64, ZSTD(3)),            -- carrier done (settle) - sent; 0 = none
    dlr_after_ms_z9  UInt32 CODEC(T64, ZSTD(9)),
    dlr_after_ms_z   UInt32 CODEC(ZSTD(3)),
    recv_after_ms    UInt32 CODEC(T64, ZSTD(3)),            -- receipt arrival - settle (if kept)
    carrier          UInt8 CODEC(ZSTD(3)),                  -- only if routing is per message
    segments         UInt8 CODEC(ZSTD(3)),                  -- constant here; sparse in practice
    -- k: quantised timings, packed status
    sent_off_s       UInt32 CODEC(Delta, ZSTD(3)),
    dlr_after_s      UInt32 CODEC(T64, ZSTD(3)),
    sent_off_min     UInt16 CODEC(Delta, ZSTD(3)),
    dlr_after_min    UInt16 CODEC(T64, ZSTD(3)),
    status_err       UInt16 CODEC(ZSTD(3))                  -- status << 12 | err
)
ENGINE = MergeTree
ORDER BY (campaign_id, seq)
SETTINGS min_bytes_for_wide_part = 0;

INSERT INTO lab.j_outcome
SELECT campaign_u32, seq, status, err, so, so, so, so, da, da, da, ra, carrier_u8, segments,
       intDiv(so, 1000), intDiv(da, 1000), toUInt16(intDiv(so, 60000)), toUInt16(intDiv(da, 60000)),
       bitOr(bitShiftLeft(toUInt16(CAST(status, 'Enum8(\'queued\' = 1, \'accepted\' = 2, \'delivered\' = 3, \'undelivered\' = 4, \'expired\' = 5, \'rejected\' = 6, \'failed\' = 7, \'read\' = 8)')), 12), err)
FROM
(
    SELECT s.*, toUInt32(row_number() OVER (PARTITION BY campaign_u32 ORDER BY created_at, n) - 1) AS seq,
           toUInt32(dateDiff('millisecond', min(created_at) OVER (PARTITION BY campaign_u32), coalesce(sent_at, final_at))) AS so,
           toUInt32(if(status IN ('delivered', 'undelivered', 'expired'), dateDiff('millisecond', coalesce(sent_at, final_at), final_at), 0)) AS da,
           toUInt32(if(dlr_received_at IS NULL, 0, dateDiff('millisecond', final_at, dlr_received_at))) AS ra,
           ifNull(d.code, 0) AS err
    FROM (SELECT campaign_u32, carrier_u8, n, created_at, sent_at, final_at, dlr_received_at, status, error_code, dlr_err, segments FROM lab.src2) AS s
    LEFT JOIN lab.err_dict AS d ON d.ec = ifNull(s.error_code, '') AND d.de = ifNull(s.dlr_err, '')
    WHERE s.campaign_u32 > 0
);

OPTIMIZE TABLE lab.j_outcome FINAL;

-- Same outcome log on the dense slice (1/1000 of a 100-crore day: a campaign's
-- messages are ~4 ms apart, as a 5-lakh campaign sent over 30 minutes would be).
DROP TABLE IF EXISTS lab.jd_outcome;

CREATE TABLE lab.jd_outcome AS lab.j_outcome;

INSERT INTO lab.jd_outcome
SELECT campaign_u32, seq, status, err, so, so, so, so, da, da, da, ra, carrier_u8, segments,
       intDiv(so, 1000), intDiv(da, 1000), toUInt16(intDiv(so, 60000)), toUInt16(intDiv(da, 60000)),
       bitOr(bitShiftLeft(toUInt16(CAST(status, 'Enum8(\'queued\' = 1, \'accepted\' = 2, \'delivered\' = 3, \'undelivered\' = 4, \'expired\' = 5, \'rejected\' = 6, \'failed\' = 7, \'read\' = 8)')), 12), err)
FROM
(
    SELECT s.*, toUInt32(campaign_idx + 1) AS campaign_u32, toUInt8(carrier_idx + 1) AS carrier_u8,
           toUInt32(row_number() OVER (PARTITION BY campaign_idx ORDER BY created_at, n) - 1) AS seq,
           toUInt32(dateDiff('millisecond', min(created_at) OVER (PARTITION BY campaign_idx), coalesce(sent_at, final_at))) AS so,
           toUInt32(if(status IN ('delivered', 'undelivered', 'expired'), dateDiff('millisecond', coalesce(sent_at, final_at), final_at), 0)) AS da,
           toUInt32(if(dlr_received_at IS NULL, 0, dateDiff('millisecond', final_at, dlr_received_at))) AS ra,
           ifNull(d.code, 0) AS err
    FROM (SELECT campaign_idx, carrier_idx, n, created_at, sent_at, final_at, dlr_received_at, status, error_code, dlr_err, segments FROM lab.src_d) AS s
    LEFT JOIN lab.err_dict AS d ON d.ec = ifNull(s.error_code, '') AND d.de = ifNull(s.dlr_err, '')
    WHERE s.campaign_idx >= 0
);

OPTIMIZE TABLE lab.jd_outcome FINAL;

-- ------------------------------------------------------------------ l audience snapshot
-- l1: each campaign's own list (the dataset's campaigns: ~425 recipients each), sorted.
-- l2: one large list (all 1,000,000 numbers as one audience), sorted.
-- The *_vars columns are the per-recipient personalisation the template needs (name,
-- amount, order id ...): text is only rebuildable if these are in the snapshot.
DROP TABLE IF EXISTS lab.l1_snapshot;

CREATE TABLE lab.l1_snapshot
(
    campaign_id UInt32 CODEC(ZSTD(3)),
    msisdn      UInt64 CODEC(Delta, ZSTD(3)),
    msisdn_t64  UInt64 CODEC(T64, ZSTD(3)),
    msisdn_dd   UInt64 CODEC(DoubleDelta, ZSTD(3)),
    vars        Array(String) CODEC(ZSTD(3))
)
ENGINE = MergeTree ORDER BY (campaign_id, msisdn) SETTINGS min_bytes_for_wide_part = 0;

INSERT INTO lab.l1_snapshot SELECT campaign_u32, msisdn_u64, msisdn_u64, msisdn_u64, if(otp, [], tvars) FROM lab.src2 WHERE campaign_u32 > 0;

OPTIMIZE TABLE lab.l1_snapshot FINAL;

DROP TABLE IF EXISTS lab.l2_snapshot_big;

CREATE TABLE lab.l2_snapshot_big
(
    list_id    UInt32 CODEC(ZSTD(3)),
    msisdn     UInt64 CODEC(Delta, ZSTD(3)),
    msisdn_t64 UInt64 CODEC(T64, ZSTD(3)),
    msisdn_dd  UInt64 CODEC(DoubleDelta, ZSTD(3))
)
ENGINE = MergeTree ORDER BY (list_id, msisdn) SETTINGS min_bytes_for_wide_part = 0;

INSERT INTO lab.l2_snapshot_big SELECT 1, msisdn_u64, msisdn_u64, msisdn_u64 FROM lab.src2;

OPTIMIZE TABLE lab.l2_snapshot_big FINAL;

-- ------------------------------------------------------------------ m API / OTP traffic
-- Unique recipients, no campaign. Lossless for the message (the text is template
-- version + vars; a Verify OTP's code is never stored, so its vars are empty).
DROP TABLE IF EXISTS lab.m_api;

CREATE TABLE lab.m_api
(
    tenant_id    UInt16 CODEC(ZSTD(3)),
    created_ms   UInt64 CODEC(Delta, ZSTD(3)),     -- or the 64-bit time-ordered id
    msisdn       UInt64 CODEC(T64, ZSTD(3)),
    template_id  UInt32 CODEC(ZSTD(3)),
    vars         Array(String) CODEC(ZSTD(3)),
    vars_z9      Array(String) CODEC(ZSTD(9)),
    status_err   UInt16 CODEC(ZSTD(3)),
    sent_after_ms UInt32 CODEC(T64, ZSTD(3)),
    dlr_after_ms UInt32 CODEC(T64, ZSTD(3)),
    dlr_after_s  UInt32 CODEC(T64, ZSTD(3)),
    is_otp       UInt8 CODEC(ZSTD(3))
)
ENGINE = MergeTree ORDER BY (tenant_id, created_ms) SETTINGS min_bytes_for_wide_part = 0;

INSERT INTO lab.m_api
SELECT tenant_u32, toUInt64(toUnixTimestamp64Milli(created_at)), msisdn_u64, template_u32, if(otp, [], tvars), if(otp, [], tvars),
       bitOr(bitShiftLeft(toUInt16(CAST(status, 'Enum8(\'queued\' = 1, \'accepted\' = 2, \'delivered\' = 3, \'undelivered\' = 4, \'expired\' = 5, \'rejected\' = 6, \'failed\' = 7, \'read\' = 8)')), 12), ifNull(d.code, 0)),
       sent_off_ms, if(status IN ('delivered', 'undelivered', 'expired'), final_off_ms - sent_off_ms, 0),
       intDiv(if(status IN ('delivered', 'undelivered', 'expired'), final_off_ms - sent_off_ms, 0), 1000), otp
FROM lab.src2 AS s
LEFT JOIN lab.err_dict AS d ON d.ec = ifNull(s.error_code, '') AND d.de = ifNull(s.dlr_err, '')
WHERE s.campaign_u32 = 0;

OPTIMIZE TABLE lab.m_api FINAL;

-- ------------------------------------------------------------------ n carrier references
-- (i) random 16-hex refs; (ii) sequential per bind: 8 binds round-robin, each with its
-- own counter (what many SMSCs issue), stored in outcome-log order and in time order.
DROP TABLE IF EXISTS lab.n_refs;

CREATE TABLE lab.n_refs
(
    campaign_id    UInt32 CODEC(ZSTD(3)),
    seq            UInt32 CODEC(Delta, ZSTD(3)),
    rand_hex_str   String CODEC(ZSTD(3)),
    rand_u64       UInt64 CODEC(ZSTD(3)),
    seqbind_str    String CODEC(ZSTD(3)),
    seqbind_u64    UInt64 CODEC(ZSTD(3)),
    seqbind_delta  UInt64 CODEC(Delta, ZSTD(3)),
    seqbind_dd     UInt64 CODEC(DoubleDelta, ZSTD(3)),
    seqbind_t64    UInt64 CODEC(T64, ZSTD(3))
)
ENGINE = MergeTree ORDER BY (campaign_id, seq) SETTINGS min_bytes_for_wide_part = 0;

INSERT INTO lab.n_refs
SELECT campaign_id, seq, lower(hex(r)), r, toString(sb), sb, sb, sb, sb
FROM
(
    SELECT campaign_u32 AS campaign_id,
           toUInt32(row_number() OVER (PARTITION BY campaign_u32 ORDER BY created_at, n) - 1) AS seq,
           cityHash64(74, n) AS r,
           -- bind b issues base_b + k for its k-th message of the day
           toUInt64(bind) * 1000000000000 + 4200000000 + toUInt64(row_number() OVER (PARTITION BY bind ORDER BY sent_at, n)) AS sb
    FROM (SELECT n, campaign_u32, created_at, sent_at, n % 8 AS bind FROM lab.src2 WHERE carrier_ref IS NOT NULL)
);

OPTIMIZE TABLE lab.n_refs FINAL;

-- the same sequential refs in plain time order (one bind's stream, as a refs lookup table would hold them)
DROP TABLE IF EXISTS lab.n_refs_time;

CREATE TABLE lab.n_refs_time
(
    bind          UInt8 CODEC(ZSTD(3)),
    seqbind_u64   UInt64 CODEC(ZSTD(3)),
    seqbind_delta UInt64 CODEC(Delta, ZSTD(3)),
    message_id    UInt64 CODEC(Delta, ZSTD(3))
)
ENGINE = MergeTree ORDER BY (bind, seqbind_u64) SETTINGS min_bytes_for_wide_part = 0;

INSERT INTO lab.n_refs_time
SELECT bind, sb, sb, snow
FROM
(
    SELECT toUInt8(n % 8) AS bind, snow,
           toUInt64(n % 8) * 1000000000000 + 4200000000 + toUInt64(row_number() OVER (PARTITION BY n % 8 ORDER BY sent_at, n)) AS sb
    FROM lab.src2 WHERE carrier_ref IS NOT NULL
);

OPTIMIZE TABLE lab.n_refs_time FINAL;

SELECT table, name, compression_codec, round(data_compressed_bytes / 1e6, 3) AS B_per_1M
FROM system.columns
WHERE database = 'lab' AND table IN ('j_outcome', 'jd_outcome', 'l1_snapshot', 'l2_snapshot_big', 'm_api', 'n_refs', 'n_refs_time')
ORDER BY table, position;
