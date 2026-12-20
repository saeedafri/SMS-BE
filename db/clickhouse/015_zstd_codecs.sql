-- ZSTD(1) on every column of the per-message tables and the server log.
--
-- Every column used ClickHouse's default LZ4. The storage lab
-- (documentation/architecture-study/storage-lab.md §2-3.1) measured 1,000,000
-- realistic messages on ClickHouse 24.8 with the exact production DDL:
--
--   messages        148.3 B/msg (LZ4)  ->  88.7 B/msg (ZSTD(1))
--   message_events   42.3 B/msg (LZ4)  ->  27.5 B/msg (ZSTD(1))
--   together        190.6              -> 116.2, and 239 -> 165 B/msg with refs (-31%)
--
-- ZSTD(1) was the best choice measured: ZSTD(3) came out larger on this data
-- (91.0 B for messages), ZSTD(6) saved only 2 B more at 1.7-2.8x the insert
-- time, and Delta/DoubleDelta on the timestamps made them BIGGER (created_at
-- 2.30 B with ZSTD against 2.76 B with DoubleDelta+ZSTD) because rows are
-- sorted by tenant first, so time is not monotonic down the column. T64 and
-- LowCardinality saved under 1 B each and are left for the lean schema.
-- Compression did not slow inserts: writing fewer bytes paid for ZSTD
-- (storage-lab.md §9).
--
-- At 100 crore messages a day that is about 239 -> 165 GB written per day.
--
-- A codec-only MODIFY COLUMN changes metadata only: it is instant, rewrites no
-- data, is allowed on sort-key and partition-key columns because no type
-- changes, and is idempotent (re-running sets the same codec). New parts are
-- written with ZSTD(1) at once; EXISTING parts keep LZ4 until a merge rewrites
-- them. server_log.attrs already has ZSTD(3) and is left as it is.
--
-- OPTIONAL, for an operator, never run by deploy: recompress old partitions
-- now instead of waiting for merges. It rewrites one day at a time, needs free
-- disk about the size of that partition, and FINAL also collapses
-- ReplacingMergeTree versions (which is what reads with FINAL already see).
-- Run off-peak, one partition at a time, oldest first:
--
--   SELECT partition, formatReadableSize(sum(bytes_on_disk))
--   FROM system.parts WHERE database = currentDatabase() AND table = 'messages' AND active
--   GROUP BY partition ORDER BY partition;
--
--   OPTIMIZE TABLE messages PARTITION '2026-12-19' FINAL;
--   OPTIMIZE TABLE message_events PARTITION '2026-12-19' FINAL;
--   OPTIMIZE TABLE server_log PARTITION '2026-12-19' FINAL;
--   OPTIMIZE TABLE email_events FINAL;      -- unpartitioned, small
--
-- Check the result with the per-column query in
-- documentation/hardening-2026-12-20/storage-fixes.md ("ClickHouse checks").

ALTER TABLE messages
    MODIFY COLUMN tenant_id CODEC(ZSTD(1)),
    MODIFY COLUMN id CODEC(ZSTD(1)),
    MODIFY COLUMN campaign_id CODEC(ZSTD(1)),
    MODIFY COLUMN campaign_name CODEC(ZSTD(1)),
    MODIFY COLUMN journey_id CODEC(ZSTD(1)),
    MODIFY COLUMN journey_name CODEC(ZSTD(1)),
    MODIFY COLUMN conversation_id CODEC(ZSTD(1)),
    MODIFY COLUMN channel CODEC(ZSTD(1)),
    MODIFY COLUMN country CODEC(ZSTD(1)),
    MODIFY COLUMN sender_header CODEC(ZSTD(1)),
    MODIFY COLUMN template_id CODEC(ZSTD(1)),
    MODIFY COLUMN msisdn CODEC(ZSTD(1)),
    MODIFY COLUMN email CODEC(ZSTD(1)),
    MODIFY COLUMN status CODEC(ZSTD(1)),
    MODIFY COLUMN delivered_channel CODEC(ZSTD(1)),
    MODIFY COLUMN error_code CODEC(ZSTD(1)),
    MODIFY COLUMN error_class CODEC(ZSTD(1)),
    MODIFY COLUMN fraud_flag CODEC(ZSTD(1)),
    MODIFY COLUMN segments CODEC(ZSTD(1)),
    MODIFY COLUMN cost_minor CODEC(ZSTD(1)),
    MODIFY COLUMN currency CODEC(ZSTD(1)),
    MODIFY COLUMN route_id CODEC(ZSTD(1)),
    MODIFY COLUMN carrier_ref CODEC(ZSTD(1)),
    MODIFY COLUMN carrier CODEC(ZSTD(1)),
    MODIFY COLUMN created_at CODEC(ZSTD(1)),
    MODIFY COLUMN sent_at CODEC(ZSTD(1)),
    MODIFY COLUMN delivered_at CODEC(ZSTD(1)),
    MODIFY COLUMN updated_at CODEC(ZSTD(1)),
    MODIFY COLUMN version CODEC(ZSTD(1)),
    MODIFY COLUMN sent_by_kind CODEC(ZSTD(1)),
    MODIFY COLUMN sent_by_id CODEC(ZSTD(1)),
    MODIFY COLUMN read_at CODEC(ZSTD(1)),
    MODIFY COLUMN rendered_text CODEC(ZSTD(1)),
    MODIFY COLUMN otp CODEC(ZSTD(1)),
    MODIFY COLUMN dlr_stat CODEC(ZSTD(1)),
    MODIFY COLUMN dlr_err CODEC(ZSTD(1)),
    MODIFY COLUMN dlr_submitted_at CODEC(ZSTD(1)),
    MODIFY COLUMN dlr_done_at CODEC(ZSTD(1)),
    MODIFY COLUMN dlr_received_at CODEC(ZSTD(1)),
    MODIFY COLUMN dlr_raw CODEC(ZSTD(1)),
    MODIFY COLUMN simulated CODEC(ZSTD(1)),
    MODIFY COLUMN fallback_reason CODEC(ZSTD(1)),
    MODIFY COLUMN provider_billing CODEC(ZSTD(1));

ALTER TABLE message_events
    MODIFY COLUMN tenant_id CODEC(ZSTD(1)),
    MODIFY COLUMN message_id CODEC(ZSTD(1)),
    MODIFY COLUMN campaign_id CODEC(ZSTD(1)),
    MODIFY COLUMN from_state CODEC(ZSTD(1)),
    MODIFY COLUMN to_state CODEC(ZSTD(1)),
    MODIFY COLUMN error_code CODEC(ZSTD(1)),
    MODIFY COLUMN detail CODEC(ZSTD(1)),
    MODIFY COLUMN occurred_at CODEC(ZSTD(1));

ALTER TABLE server_log
    MODIFY COLUMN at CODEC(ZSTD(1)),
    MODIFY COLUMN level CODEC(ZSTD(1)),
    MODIFY COLUMN msg CODEC(ZSTD(1)),
    MODIFY COLUMN request_id CODEC(ZSTD(1)),
    MODIFY COLUMN method CODEC(ZSTD(1)),
    MODIFY COLUMN route CODEC(ZSTD(1)),
    MODIFY COLUMN status CODEC(ZSTD(1)),
    MODIFY COLUMN duration_ms CODEC(ZSTD(1)),
    MODIFY COLUMN auth CODEC(ZSTD(1)),
    MODIFY COLUMN tenant_id CODEC(ZSTD(1)),
    MODIFY COLUMN user_id CODEC(ZSTD(1)),
    MODIFY COLUMN operator CODEC(ZSTD(1)),
    MODIFY COLUMN client_ip CODEC(ZSTD(1)),
    MODIFY COLUMN user_agent CODEC(ZSTD(1)),
    MODIFY COLUMN error_code CODEC(ZSTD(1));

ALTER TABLE email_events
    MODIFY COLUMN tenant_id CODEC(ZSTD(1)),
    MODIFY COLUMN message_id CODEC(ZSTD(1)),
    MODIFY COLUMN event_id CODEC(ZSTD(1)),
    MODIFY COLUMN type CODEC(ZSTD(1)),
    MODIFY COLUMN at CODEC(ZSTD(1)),
    MODIFY COLUMN detail CODEC(ZSTD(1)),
    MODIFY COLUMN bounce_type CODEC(ZSTD(1)),
    MODIFY COLUMN bounce_sub_type CODEC(ZSTD(1)),
    MODIFY COLUMN bot_likely CODEC(ZSTD(1));
