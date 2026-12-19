-- Storage lab, step 0: a realistic one-day dataset of 1,000,000 SMS messages.
-- Runs only in database `lab`. Every draw is a hash of the message number, so
-- re-running gives the same data (except the message UUIDs, which are v4 random,
-- as in production).
--
-- Shape:
--   200 tenants, skewed (the largest sends ~9%, as real bulk traffic is).
--   85% campaign messages over 2,000 campaigns (each campaign sends in a 30-min
--   window), 15% API sends spread over the day.
--   500 templates in 10 kinds (OTP, shipped, delivered, debit, credit, EMI due,
--   promo, appointment) with per-message names, amounts, OTPs, order ids, links.
--   Random Indian mobiles: +91, first digit 6-9, then 9 random digits.
--   3 upstream carriers with different reference formats (20-digit decimal,
--   16-hex, 16-digit decimal), all random.
--   Status: 90% delivered, 6% undelivered, 2% expired, 1% rejected, 1% failed.
--   Real SMPP deliver_sm receipts in dlr_raw, with the first 20 chars of text.

CREATE DATABASE IF NOT EXISTS lab;

DROP TABLE IF EXISTS lab.src;

CREATE TABLE lab.src
(
    n UInt32, tenant_idx UInt16, campaign_idx Int32, template_idx UInt16, kind UInt8, carrier_idx UInt8,
    tenant_id UUID, id UUID, campaign_id Nullable(UUID), template_id Nullable(UUID),
    sender_header String, msisdn String, status String,
    delivered_channel Nullable(String), error_code Nullable(String), error_class Nullable(String),
    segments UInt8, cost_minor Int64, route_id Nullable(String), carrier String, carrier_ref Nullable(String),
    created_at DateTime64(3), sent_at Nullable(DateTime64(3)), delivered_at Nullable(DateTime64(3)),
    final_at DateTime64(3), updated_at DateTime64(3), version UInt64,
    sent_by_kind String, sent_by_id Nullable(UUID),
    rendered_text Nullable(String), tvars Array(String), otp Bool,
    dlr_stat Nullable(String), dlr_err Nullable(String),
    dlr_submitted_at Nullable(DateTime64(3)), dlr_done_at Nullable(DateTime64(3)),
    dlr_received_at Nullable(DateTime64(3)), dlr_raw Nullable(String)
)
ENGINE = MergeTree ORDER BY n;

INSERT INTO lab.src
SELECT
    n, tenant_idx, campaign_idx, template_idx, kind, carrier_idx,
    tenant_id, id, campaign_id, template_id,
    sender_header, msisdn, status,
    if(status = 'delivered', 'SMS', NULL) AS delivered_channel,
    err.1 AS error_code, err.2 AS error_class,
    segments, cost_minor, route_id, carrier, carrier_ref,
    created_at, sent_at, delivered_at, final_at,
    coalesce(dlr_received_at, final_at) AS updated_at,
    if(status IN ('rejected', 'failed'), 2, 3) AS version,
    sent_by_kind, sent_by_id,
    if(otp, NULL, text) AS rendered_text, tvars, otp,
    dlr_stat, dlr_err, dlr_submitted_at, dlr_done_at, dlr_received_at,
    if(dlr_stat IS NULL, NULL,
       concat('id:', carrier_ref, ' sub:001 dlvrd:', if(status = 'delivered', '001', '000'),
              ' submit date:', formatDateTime(sent_at, '%y%m%d%H%i'),
              ' done date:', formatDateTime(dlr_done_at, '%y%m%d%H%i'),
              ' stat:', dlr_stat, ' err:', dlr_err,
              ' text:', if(otp, '', substring(text, 1, 20)))) AS dlr_raw
FROM
(
    SELECT *,
        multiIf(status = 'undelivered',
                    [('DND', 'blocked'), ('ABSENT_SUBSCRIBER', 'unreachable'), ('HANDSET_ERROR', 'unreachable'),
                     ('INVALID_NUMBER', 'invalid'), ('NETWORK_ERROR', 'carrier')][1 + cityHash64(40, n) % 5],
                status = 'expired', ('EXPIRED', 'expired'),
                status = 'rejected', [('DLT_TEMPLATE_MISMATCH', 'rejected'), ('SPAM_FILTERED', 'rejected')][1 + cityHash64(41, n) % 2],
                status = 'failed', ('SUBMIT_FAILED', 'carrier'),
                (NULL, NULL)) AS err,
        if(otp OR lengthUTF8(text) <= 160, 1, 2) AS segments,
        if(status IN ('rejected', 'failed'), 0, segments * (10 + tenant_idx % 15)) AS cost_minor,
        multiIf(status = 'delivered', 'DELIVRD', status = 'undelivered', 'UNDELIV', status = 'expired', 'EXPIRED', NULL) AS dlr_stat,
        multiIf(status = 'delivered', '000',
                status = 'undelivered', ['001', '00B', '00C', '0FE', '069', '0B1'][1 + cityHash64(42, n) % 6],
                status = 'expired', '0FE', NULL) AS dlr_err,
        if(dlr_stat IS NULL, NULL, toDateTime64(toStartOfMinute(sent_at), 3)) AS dlr_submitted_at,
        if(dlr_stat IS NULL, NULL, toDateTime64(toStartOfMinute(final_at), 3)) AS dlr_done_at,
        if(dlr_stat IS NULL, NULL, final_at + toIntervalMillisecond(200 + cityHash64(43, n) % 3000)) AS dlr_received_at,
        if(status = 'delivered', final_at, NULL) AS delivered_at
    FROM
    (
        SELECT *,
            -- the message text, rendered from its template and variables
            multiIf(
              kind < 3, concat(v_otp, [' is your OTP to log in to ', ' is the verification code for your ', ' is your one-time password for '][1 + template_idx % 3],
                               brand, '. Valid for 10 minutes. Do not share it with anyone. -', brand),
              kind = 3, concat(greet, ' ', v_name, ', your order ', v_order, ' has been shipped and will be delivered by ', v_date,
                               '. Track: https://', dom, '/t/', v_code),
              kind = 4, concat(greet, ' ', v_name, ', your order ', v_order, ' worth Rs.', v_amt,
                               ' has been delivered. Rate your experience: https://', dom, '/r/', v_code),
              kind = 5, concat('Rs.', v_amt, ' debited from A/c XX', v_acct, ' on ', v_date, ' to VPA ', lower(v_name), v_acct, '@ybl. Avl Bal Rs.', v_bal,
                               '. Not you? Call 1800', v_tail7, ' -', brand),
              kind = 6, concat('Rs.', v_amt, ' credited to your A/c XX', v_acct, ' on ', v_date, ' by NEFT ref ', v_ref12, '. Avl Bal Rs.', v_bal, ' -', brand),
              kind = 7, concat(greet, ' ', v_name, ', your EMI of Rs.', v_amt, ' for loan ', v_order, ' is due on ', v_date,
                               '. Pay now: https://', dom, '/p/', v_code, ' to avoid late charges. -', brand),
              kind = 8, concat(greet, ' ', v_name, '! Flat ', v_pct, '% off on your next order with code ', upper(v_code), '. Valid till ', v_date,
                               '. Shop now: https://', dom, '/s/', v_code, ' T&C apply. -', brand),
                        concat(greet, ' ', v_name, ', your appointment with Dr. ', v_name2, ' is confirmed for ', v_date, ' at ', v_time,
                               '. Booking ID ', v_order, '. -', brand)) AS text,
            multiIf(kind < 3, [v_otp],
                    kind IN (3, 4), [v_name, v_order, v_date, v_amt, v_code],
                    kind IN (5, 6), [v_amt, v_acct, v_date, v_bal, v_ref12, v_tail7],
                    kind IN (7, 8), [v_name, v_amt, v_order, v_date, v_code, v_pct],
                    [v_name, v_name2, v_date, v_time, v_order]) AS tvars
        FROM
        (
            SELECT *,
                ['Aarav','Aditi','Akash','Ananya','Arjun','Asha','Deepak','Divya','Farhan','Gaurav','Ishaan','Kavya','Kiran','Lakshmi','Manish',
                 'Meera','Mohit','Neha','Nikhil','Pooja','Pradeep','Priya','Rahul','Rajesh','Ravi','Riya','Rohan','Sachin','Sana','Sandeep',
                 'Sanjay','Shreya','Simran','Sneha','Suresh','Tanvi','Varun','Vikram','Vivek','Zoya','Mohammed','Fatima','Imran','Ayesha',
                 'Harpreet','Gurpreet','Venkatesh','Srinivas','Anitha','Ramesh','Sunita','Geeta','Arun','Bhavna','Chetan','Dinesh','Esha',
                 'Hemant','Jyoti','Kunal'] AS names,
                ['HDFCBK','ICICIB','FLPKRT','SWIGGY','ZOMATO','MYNTRA','PAYTMB','PHONPE','OLACAB','BIGBSK','NYKAAF','MEESHO','AJIOIN','CROMAR',
                 'TATANU','BAJAJF','AXISBK','SBICRD','KOTAKB','INDIGO','IRCTCS','MMTRIP','LNSKRT','URBNCO','BLINKT','ZEPTON','PLCYBZ','GROWWI',
                 'ZERODH','CREDCL','DREAMX','APOLLO','PRACTO','ONEMGH','PHRMSY','DCTHLN','JIOMRT','AIRTLP','VIMOBL','BSNLIN'] AS brands,
                brands[1 + tenant_idx % 40] AS brand,
                concat(lower(brand), '.in') AS dom,
                ['Dear', 'Hi', 'Hello'][1 + intDiv(template_idx, 10) % 3] AS greet,
                names[1 + cityHash64(50, n) % 60] AS v_name,
                names[1 + cityHash64(51, n) % 60] AS v_name2,
                leftPad(toString(cityHash64(52, n) % 1000000), 6, '0') AS v_otp,
                concat(['OD', 'ORD', 'LN', 'BK'][1 + template_idx % 4], toString(100000000000 + cityHash64(53, n) % 900000000000)) AS v_order,
                formatDateTime(created_at + toIntervalDay(cityHash64(54, n) % 5), '%d-%b-%y') AS v_date,
                concat(toString(1 + cityHash64(55, n) % 12), ':', ['00', '15', '30', '45'][1 + cityHash64(56, n) % 4], ' ', ['AM', 'PM'][1 + cityHash64(57, n) % 2]) AS v_time,
                toString(round((cityHash64(58, n) % 9999900 + 100) / 100, 2)) AS v_amt,
                toString(round((cityHash64(59, n) % 99999900 + 100) / 100, 2)) AS v_bal,
                leftPad(toString(cityHash64(60, n) % 10000), 4, '0') AS v_acct,
                toString(100000000000 + cityHash64(61, n) % 900000000000) AS v_ref12,
                toString(1000000 + cityHash64(62, n) % 9000000) AS v_tail7,
                toString(10 + 5 * (cityHash64(63, n) % 9)) AS v_pct,
                substring(replaceRegexpAll(base64Encode(reinterpretAsString(cityHash64(64, n))), '[^A-Za-z0-9]', ''), 1, 7) AS v_code
            FROM
            (
                SELECT *,
                    reinterpretAsUUID(concat(reinterpretAsString(cityHash64('tenant', tenant_idx)), reinterpretAsString(cityHash64('tenant2', tenant_idx)))) AS tenant_id,
                    generateUUIDv4(n) AS id,
                    if(campaign_idx < 0, NULL, reinterpretAsUUID(concat(reinterpretAsString(cityHash64('camp', campaign_idx)), reinterpretAsString(cityHash64('camp2', campaign_idx))))) AS campaign_id,
                    reinterpretAsUUID(concat(reinterpretAsString(cityHash64('tpl', template_idx)), reinterpretAsString(cityHash64('tpl2', template_idx)))) AS template_id,
                    -- one or two sender headers per tenant, 6 letters
                    arrayStringConcat(arrayMap(i -> char(65 + cityHash64('hdr', tenant_idx, cityHash64(70, n) % (1 + tenant_idx % 2), i) % 26), range(6))) AS sender_header,
                    concat('+91', toString(6 + cityHash64(71, n) % 4), leftPad(toString(cityHash64(72, n) % 1000000000), 9, '0')) AS msisdn,
                    multiIf(s < 900, 'delivered', s < 960, 'undelivered', s < 980, 'expired', s < 990, 'rejected', 'failed') AS status,
                    ['AIRTEL', 'VIDEOCON', 'JIO'][carrier_idx + 1] AS carrier,
                    if(status IN ('rejected', 'failed'), NULL,
                       toString(reinterpretAsUUID(concat(reinterpretAsString(cityHash64('route', carrier_idx, n % 2)), reinterpretAsString(cityHash64('route2', carrier_idx, n % 2)))))) AS route_id,
                    if(status IN ('rejected', 'failed'), NULL,
                       multiIf(carrier_idx = 0, toString(cityHash64(73, n)),
                               carrier_idx = 1, lower(hex(cityHash64(74, n))),
                               toString(1000000000000000 + cityHash64(75, n) % 9000000000000000))) AS carrier_ref,
                    toDateTime64('2026-12-19 00:00:00', 3) + toIntervalMillisecond(created_ms) AS created_at,
                    if(status IN ('rejected', 'failed'), NULL, created_at + toIntervalMillisecond(30 + cityHash64(76, n) % 400)) AS sent_at,
                    -- delivery receipt latency: exponential, mean ~4 s; expiry at 48 h
                    multiIf(status IN ('rejected', 'failed'), created_at + toIntervalMillisecond(5 + cityHash64(77, n) % 50),
                            status = 'expired', created_at + toIntervalHour(48),
                            sent_at + toIntervalMillisecond(800 + toUInt64(-log((cityHash64(78, n) % 1000000 + 1) / 1000001) * 4000))) AS final_at,
                    if(campaign_idx < 0, 'api_key', '') AS sent_by_kind,
                    if(campaign_idx < 0, reinterpretAsUUID(concat(reinterpretAsString(cityHash64('key', tenant_idx)), reinterpretAsString(cityHash64('key2', tenant_idx)))), NULL) AS sent_by_id,
                    campaign_idx < 0 AND kind < 3 AND cityHash64(79, n) % 2 = 0 AS otp
                FROM
                (
                    SELECT *,
                        if(cityHash64(2, n) % 100 < 85, toInt32(tenant_idx * 10 + cityHash64(3, n) % 10), -1) AS campaign_idx,
                        toUInt16(if(campaign_idx >= 0, cityHash64(5, campaign_idx) % 500, cityHash64(6, tenant_idx, cityHash64(7, n) % 3) % 500)) AS template_idx,
                        toUInt8(template_idx % 10) AS kind,
                        toUInt8(multiIf(cityHash64(4, n) % 100 < 50, 0, cityHash64(4, n) % 100 < 85, 1, 2)) AS carrier_idx,
                        cityHash64(9, n) % 1000 AS s,
                        if(campaign_idx >= 0,
                           (cityHash64(10, campaign_idx) % 86400000 + cityHash64(11, n) % 1800000) % 86400000,
                           cityHash64(12, n) % 86400000) AS created_ms
                    FROM
                    (
                        SELECT toUInt32(number) AS n,
                               toUInt16(least(199, floor(200 * pow(cityHash64(1, number) / 18446744073709551615.0, 2.2)))) AS tenant_idx
                        FROM numbers(1000000)
                    )
                )
            )
        )
    )
);

SELECT count(), uniqExact(tenant_idx), uniqExact(campaign_idx), uniqExact(template_idx), uniqExact(msisdn),
       round(avg(lengthUTF8(rendered_text)), 1) AS avg_text, round(avg(length(dlr_raw)), 1) AS avg_dlr,
       countIf(status = 'delivered') / count() AS delivered, countIf(otp) / count() AS otp_share,
       round(avg(segments), 3) AS seg
FROM lab.src FORMAT Vertical;
