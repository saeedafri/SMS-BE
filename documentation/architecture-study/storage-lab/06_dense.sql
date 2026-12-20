-- Storage lab, step 6: density check.
-- The main dataset spreads 1,000,000 messages over 24 hours. At 100 crore a day the
-- same tenant sends 1,000x more often, so consecutive rows in (tenant, time) order are
-- 1,000x closer in time, and ids and timestamps compress better. This step squeezes
-- the same 1,000,000 messages into 86.4 seconds (a 1/1000 slice of a 100-crore day)
-- keeping every latency (send, receipt) unchanged, and rebuilds the baseline and the
-- lean tables from it.

DROP TABLE IF EXISTS lab.src_d;

CREATE TABLE lab.src_d ENGINE = MergeTree ORDER BY n AS
SELECT * REPLACE (
    created_at + toIntervalMillisecond(shift) AS created_at,
    sent_at + toIntervalMillisecond(shift) AS sent_at,
    delivered_at + toIntervalMillisecond(shift) AS delivered_at,
    final_at + toIntervalMillisecond(shift) AS final_at,
    updated_at + toIntervalMillisecond(shift) AS updated_at,
    toDateTime64(toStartOfMinute(sent_at + toIntervalMillisecond(shift)), 3) AS dlr_submitted_at,
    toDateTime64(toStartOfMinute(final_at + toIntervalMillisecond(shift)), 3) AS dlr_done_at,
    dlr_received_at + toIntervalMillisecond(shift) AS dlr_received_at)
FROM
(
    SELECT *, toInt64(intDiv(dateDiff('millisecond', toDateTime64('2026-12-19 00:00:00', 3), created_at), 1000))
              - dateDiff('millisecond', toDateTime64('2026-12-19 00:00:00', 3), created_at) AS shift
    FROM lab.src
);

ALTER TABLE lab.src_d DROP COLUMN shift;

DROP TABLE IF EXISTS lab.ids_d;

CREATE TABLE lab.ids_d ENGINE = MergeTree ORDER BY n AS
SELECT n, bitOr(bitOr(bitShiftLeft(toUInt64(ms - 1767225600000), 22), bitShiftLeft(node, 12)), seq) AS snow
FROM
(
    SELECT n, ms, node, toUInt64(row_number() OVER (PARTITION BY ms, node ORDER BY n) - 1) AS seq
    FROM (SELECT n, toUnixTimestamp64Milli(created_at) AS ms, toUInt64(cityHash64(93, n) % 4) AS node FROM lab.src_d)
);

-- baseline (production DDL) on the dense slice
DROP TABLE IF EXISTS lab.d_messages;

CREATE TABLE lab.d_messages AS lab.messages;

INSERT INTO lab.d_messages
SELECT tenant_id, id, campaign_id, NULL, NULL, NULL, NULL, 'SMS', 'IN', sender_header, template_id, msisdn, NULL,
       status, delivered_channel, error_code, error_class, 'none', segments, cost_minor, 'INR', route_id, carrier_ref,
       created_at, sent_at, delivered_at, updated_at, version, carrier, sent_by_kind, sent_by_id, NULL,
       rendered_text, otp, dlr_stat, dlr_err, dlr_submitted_at, dlr_done_at, dlr_received_at, dlr_raw, false, '', NULL
FROM lab.src_d;

DROP TABLE IF EXISTS lab.d_message_events;

CREATE TABLE lab.d_message_events AS lab.message_events;

INSERT INTO lab.d_message_events
SELECT tenant_id, id, e.1, e.2, e.3, '', e.4, campaign_id
FROM lab.src_d
ARRAY JOIN arrayFilter(x -> x.2 != '', [
    ('', 'queued', CAST(NULL, 'Nullable(String)'), created_at),
    ('queued', if(status IN ('rejected', 'failed'), status, 'accepted'), if(status IN ('rejected', 'failed'), error_code, NULL), coalesce(sent_at, final_at)),
    ('accepted', if(status IN ('rejected', 'failed'), '', status), if(status IN ('rejected', 'failed'), NULL, error_code), final_at)
]) AS e;

-- lean (g1) and lean-min (g2) on the dense slice
DROP TABLE IF EXISTS lab.d_g1_messages;

CREATE TABLE lab.d_g1_messages AS lab.g1_messages;

INSERT INTO lab.d_g1_messages (tenant_id, id, campaign_id, template_id, sent_by_id, sender_header, msisdn, channel, status,
    error_code, dlr_err, carrier, route, carrier_ref, sent_ms, settled_ms, dlr_ms, segments, cost_minor, flags, vars, version)
SELECT tenant_idx + 1, snow, toUInt32(campaign_idx + 1), toUInt32(template_idx + 1), if(sent_by_id IS NULL, 0, tenant_idx + 1),
       sender_header, toUInt64(substring(msisdn, 2)), 'SMS', status, ifNull(error_code, ''), ifNull(dlr_err, ''),
       carrier_idx + 1, if(route_id IS NULL, 0, carrier_idx * 2 + n % 2 + 1),
       if(carrier_ref IS NULL, 0, if(carrier_idx = 1, reinterpretAsUInt64(reverse(unhex(carrier_ref))), toUInt64(carrier_ref))),
       toUInt32(ifNull(dateDiff('millisecond', created_at, sent_at), 0)), toUInt32(dateDiff('millisecond', created_at, final_at)),
       toUInt32(ifNull(dateDiff('millisecond', final_at, dlr_received_at), 0)),
       segments, toUInt32(cost_minor), toUInt8(otp), if(otp, [], tvars), toUInt8(version)
FROM lab.src_d INNER JOIN lab.ids_d USING n;

DROP TABLE IF EXISTS lab.d_g2_messages;

CREATE TABLE lab.d_g2_messages AS lab.g2_messages;

INSERT INTO lab.d_g2_messages
SELECT tenant_idx + 1, snow, toUInt32(campaign_idx + 1), toUInt32(template_idx + 1), toUInt64(substring(msisdn, 2)), status,
       ifNull(error_code, ''), carrier_idx + 1, toUInt32(intDiv(dateDiff('millisecond', created_at, final_at), 1000)),
       segments, toUInt32(cost_minor), toUInt8(version)
FROM lab.src_d INNER JOIN lab.ids_d USING n;

DROP TABLE IF EXISTS lab.d_e2_message_events;

CREATE TABLE lab.d_e2_message_events AS lab.e2_message_events;

INSERT INTO lab.d_e2_message_events
SELECT tenant_idx + 1, snow, e.1, e.2, ifNull(e.3, ''), e.4, toUInt32(campaign_idx + 1)
FROM (SELECT *, toUInt32(ifNull(dateDiff('millisecond', created_at, sent_at), 0)) AS so,
             toUInt32(dateDiff('millisecond', created_at, final_at)) AS fo
      FROM lab.src_d INNER JOIN lab.ids_d USING n)
ARRAY JOIN arrayFilter(x -> x.2 != '', [
    ('', 'queued', CAST(NULL, 'Nullable(String)'), toUInt32(0)),
    ('queued', if(status IN ('rejected', 'failed'), status, 'accepted'), if(status IN ('rejected', 'failed'), error_code, NULL), if(status IN ('rejected', 'failed'), fo, so)),
    ('accepted', if(status IN ('rejected', 'failed'), '', status), if(status IN ('rejected', 'failed'), NULL, error_code), fo)
]) AS e;

OPTIMIZE TABLE lab.d_messages FINAL;
OPTIMIZE TABLE lab.d_message_events FINAL;
OPTIMIZE TABLE lab.d_g1_messages FINAL;
OPTIMIZE TABLE lab.d_g2_messages FINAL;
OPTIMIZE TABLE lab.d_e2_message_events FINAL;

SELECT 'g1 rows (must be 1,000,000: ids unique)', count() FROM lab.d_g1_messages;
