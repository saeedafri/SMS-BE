-- Server logs are kept one year (CERT-In 2022: 180 days in India; DPDP Rules
-- 2025 r.6(1)(e): one year). Re-run on every deploy; existing parts pick the
-- new TTL up as they merge.
ALTER TABLE server_log MODIFY TTL toDateTime(at) + INTERVAL 365 DAY
    SETTINGS materialize_ttl_after_modify = 0;
