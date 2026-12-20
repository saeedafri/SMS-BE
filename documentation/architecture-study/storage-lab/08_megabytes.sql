-- Storage lab, step 8: designs for "megabytes per day" (o..t). Needs step 7 (lab.j_outcome).
--
-- Two campaign shapes are measured:
--   small: the dataset's 2,000 campaigns (~425 messages each), from lab.j_outcome;
--   big:   the same 1,000,000 outcomes as 2 campaigns of 5 lakh (seq = send order),
--          which is what a 100-crore day looks like (2,000 campaigns x 5 lakh).
-- Outcome (status, error, latency) of message n is the same in both.

-- ------------------------------------------------------------ big-campaign outcome log
DROP TABLE IF EXISTS lab.big_outcome;

CREATE TABLE lab.big_outcome
(
    campaign_id     UInt32 CODEC(ZSTD(3)),
    seq             UInt32 CODEC(Delta, ZSTD(3)),
    status_z3       UInt8  CODEC(ZSTD(3)),
    status_z19      UInt8  CODEC(ZSTD(19)),
    status_t64      UInt8  CODEC(T64, ZSTD(19)),
    err_z19         UInt16 CODEC(ZSTD(19)),
    sent_off_ms     UInt32 CODEC(Delta, ZSTD(3)),
    sent_off_s      UInt32 CODEC(Delta, ZSTD(19)),
    dlr_after_ms    UInt32 CODEC(T64, ZSTD(3)),
    dlr_after_s     UInt32 CODEC(T64, ZSTD(19)),
    dlr_after_min16 UInt16 CODEC(ZSTD(19)),
    dlr_after_min8  UInt8  CODEC(ZSTD(19))      -- capped at 255 min; 0 = none or < 1 min
)
ENGINE = MergeTree ORDER BY (campaign_id, seq) SETTINGS min_bytes_for_wide_part = 0;

-- A 5-lakh campaign sent over 30 minutes: one message every 3.6 ms per campaign.
INSERT INTO lab.big_outcome
SELECT toUInt32(intDiv(n, 500000) + 1), toUInt32(n % 500000), st, st, st, err,
       so, intDiv(so, 1000), da, intDiv(da, 1000), toUInt16(intDiv(da, 60000)), toUInt8(least(255, intDiv(da, 60000)))
FROM
(
    SELECT n, toUInt8(CAST(status, 'Enum8(\'queued\' = 1, \'accepted\' = 2, \'delivered\' = 3, \'undelivered\' = 4, \'expired\' = 5, \'rejected\' = 6, \'failed\' = 7, \'read\' = 8)')) AS st,
           ifNull(d.code, 0) AS err,
           toUInt32(intDiv((n % 500000) * 36, 10) + if(sent_at IS NULL, 0, dateDiff('millisecond', created_at, sent_at))) AS so,
           toUInt32(if(status IN ('delivered', 'undelivered', 'expired'), dateDiff('millisecond', coalesce(sent_at, final_at), final_at), 0)) AS da
    FROM (SELECT n, status, created_at, sent_at, final_at, error_code, dlr_err FROM lab.src) AS s
    LEFT JOIN lab.err_dict AS d ON d.ec = ifNull(s.error_code, '') AND d.de = ifNull(s.dlr_err, '')
);

OPTIMIZE TABLE lab.big_outcome FINAL;

-- p on small campaigns: status alone, strongest codecs
DROP TABLE IF EXISTS lab.p_small;

CREATE TABLE lab.p_small
(
    campaign_id UInt32 CODEC(ZSTD(3)), seq UInt32 CODEC(Delta, ZSTD(3)),
    status_z19 UInt8 CODEC(ZSTD(19)), status_t64 UInt8 CODEC(T64, ZSTD(19)),
    err_z19 UInt16 CODEC(ZSTD(19)), dlr_after_min16 UInt16 CODEC(ZSTD(19)), dlr_after_min8 UInt8 CODEC(ZSTD(19))
)
ENGINE = MergeTree ORDER BY (campaign_id, seq) SETTINGS min_bytes_for_wide_part = 0;

INSERT INTO lab.p_small
SELECT campaign_id, seq, toUInt8(status), toUInt8(status), err, dlr_after_min, toUInt8(least(255, dlr_after_min)) FROM lab.j_outcome;

OPTIMIZE TABLE lab.p_small FINAL;

-- ------------------------------------------------------------ o roaring bitmaps
-- One row per (campaign, status): the set of seq positions with that final status.
-- "delivered" is the complement of the others (campaign size is on the campaign row),
-- so o_*_nodeliv keeps only the non-delivered sets.
DROP TABLE IF EXISTS lab.o_bitmap_small;
DROP TABLE IF EXISTS lab.o_bitmap_big;

CREATE TABLE lab.o_bitmap_small
(
    campaign_id UInt32, status UInt8,
    seqs AggregateFunction(groupBitmap, UInt32) CODEC(ZSTD(3))
)
ENGINE = AggregatingMergeTree ORDER BY (campaign_id, status) SETTINGS min_bytes_for_wide_part = 0;

CREATE TABLE lab.o_bitmap_big AS lab.o_bitmap_small;

INSERT INTO lab.o_bitmap_small SELECT campaign_id, toUInt8(status), groupBitmapState(seq) FROM lab.j_outcome GROUP BY campaign_id, status;

INSERT INTO lab.o_bitmap_big SELECT campaign_id, status_z3, groupBitmapState(seq) FROM lab.big_outcome GROUP BY campaign_id, status_z3;

OPTIMIZE TABLE lab.o_bitmap_small FINAL;
OPTIMIZE TABLE lab.o_bitmap_big FINAL;

SELECT 'o bitmap serialized bytes', t, status, sum(b) AS bytes, sum(c) AS members
FROM
(
    SELECT 'small' AS t, status, length(CAST(seqs, 'String')) AS b, bitmapCardinality(seqs) AS c FROM lab.o_bitmap_small
    UNION ALL
    SELECT 'big', status, length(CAST(seqs, 'String')), bitmapCardinality(seqs) FROM lab.o_bitmap_big
)
GROUP BY t, status ORDER BY t, status;

-- ------------------------------------------------------------ q sparse errors
DROP TABLE IF EXISTS lab.q_err_small;
DROP TABLE IF EXISTS lab.q_err_big;

CREATE TABLE lab.q_err_small
(
    campaign_id UInt32 CODEC(ZSTD(19)), seq UInt32 CODEC(Delta, ZSTD(19)), err UInt16 CODEC(ZSTD(19))
)
ENGINE = MergeTree ORDER BY (campaign_id, seq) SETTINGS min_bytes_for_wide_part = 0;

CREATE TABLE lab.q_err_big AS lab.q_err_small;

INSERT INTO lab.q_err_small SELECT campaign_id, seq, err FROM lab.j_outcome WHERE err > 0;

INSERT INTO lab.q_err_big SELECT campaign_id, seq, err_z19 FROM lab.big_outcome WHERE err_z19 > 0;

OPTIMIZE TABLE lab.q_err_small FINAL;
OPTIMIZE TABLE lab.q_err_big FINAL;

-- ------------------------------------------------------------ r latency histograms
-- Per campaign and final status: how many receipts arrived in each minute after send.
DROP TABLE IF EXISTS lab.r_hist_small;
DROP TABLE IF EXISTS lab.r_hist_big;

CREATE TABLE lab.r_hist_small
(
    campaign_id UInt32 CODEC(ZSTD(3)), status UInt8 CODEC(ZSTD(3)), minute UInt16 CODEC(ZSTD(3)), messages UInt32 CODEC(ZSTD(3))
)
ENGINE = SummingMergeTree(messages) ORDER BY (campaign_id, status, minute) SETTINGS min_bytes_for_wide_part = 0;

CREATE TABLE lab.r_hist_big AS lab.r_hist_small;

INSERT INTO lab.r_hist_small SELECT campaign_id, toUInt8(status), dlr_after_min, count() FROM lab.j_outcome GROUP BY ALL;

INSERT INTO lab.r_hist_big SELECT campaign_id, status_z3, dlr_after_min16, count() FROM lab.big_outcome GROUP BY ALL;

OPTIMIZE TABLE lab.r_hist_small FINAL;
OPTIMIZE TABLE lab.r_hist_big FINAL;

-- ------------------------------------------------------------ t API number dictionary
-- 1,000,000 API sends to at most 1,00,000 distinct numbers (1 crore distinct per 10 crore sends),
-- skewed (some numbers get many OTPs), 50 tenants. Each tenant's distinct numbers are
-- stored once, sorted; a message carries a UInt32 index into its tenant's dictionary.
DROP TABLE IF EXISTS lab.t_sends;

CREATE TABLE lab.t_sends ENGINE = MergeTree ORDER BY n AS
SELECT n, toUInt16(1 + cityHash64(200, n) % 50) AS tenant_id,
       toUInt64(toUnixTimestamp64Milli(created_at)) AS created_ms,
       -- number index: each tenant has its own 2,000-number base (100,000 in all),
       -- drawn power-law (some numbers get many OTPs)
       toUInt32(tenant_id * 2000 + floor(2000 * pow(cityHash64(201, n) / 18446744073709551615.0, 2))) AS num,
       toUInt64(910000000000 + (6 + cityHash64(202, num) % 4) * 1000000000 + cityHash64(203, num) % 1000000000) AS msisdn
FROM lab.src;

DROP TABLE IF EXISTS lab.t_dict;

CREATE TABLE lab.t_dict
(
    tenant_id UInt16 CODEC(ZSTD(3)), msisdn UInt64 CODEC(Delta, ZSTD(3)), idx UInt32 CODEC(Delta, ZSTD(3))
)
ENGINE = MergeTree ORDER BY (tenant_id, msisdn) SETTINGS min_bytes_for_wide_part = 0;

INSERT INTO lab.t_dict
SELECT tenant_id, msisdn, toUInt32(row_number() OVER (PARTITION BY tenant_id ORDER BY msisdn)) FROM (SELECT DISTINCT tenant_id, msisdn FROM lab.t_sends);

OPTIMIZE TABLE lab.t_dict FINAL;

DROP TABLE IF EXISTS lab.t_msg;

CREATE TABLE lab.t_msg
(
    tenant_id   UInt16 CODEC(ZSTD(3)),
    created_ms  UInt64 CODEC(Delta, ZSTD(3)),
    num_idx     UInt32 CODEC(ZSTD(3)),          -- index into t_dict
    num_idx_t64 UInt32 CODEC(T64, ZSTD(3)),
    msisdn_t64  UInt64 CODEC(T64, ZSTD(3))      -- for comparison: the number itself
)
ENGINE = MergeTree ORDER BY (tenant_id, created_ms) SETTINGS min_bytes_for_wide_part = 0;

INSERT INTO lab.t_msg
SELECT s.tenant_id, s.created_ms, d.idx, d.idx, s.msisdn
FROM lab.t_sends AS s INNER JOIN lab.t_dict AS d ON d.tenant_id = s.tenant_id AND d.msisdn = s.msisdn;

OPTIMIZE TABLE lab.t_msg FINAL;

SELECT 't distinct numbers', count() FROM lab.t_dict;

-- r at 1-second resolution (the dataset's receipts mostly arrive within a minute,
-- so minute buckets collapse to one or two rows per campaign).
DROP TABLE IF EXISTS lab.r_hist_sec_small;
DROP TABLE IF EXISTS lab.r_hist_sec_big;

CREATE TABLE lab.r_hist_sec_small AS lab.r_hist_small;

CREATE TABLE lab.r_hist_sec_big AS lab.r_hist_small;

INSERT INTO lab.r_hist_sec_small SELECT campaign_id, toUInt8(status), toUInt16(least(65535, dlr_after_s)), count() FROM lab.j_outcome GROUP BY ALL;

INSERT INTO lab.r_hist_sec_big SELECT campaign_id, status_z3, toUInt16(least(65535, dlr_after_s)), count() FROM lab.big_outcome GROUP BY ALL;

OPTIMIZE TABLE lab.r_hist_sec_small FINAL;
OPTIMIZE TABLE lab.r_hist_sec_big FINAL;
