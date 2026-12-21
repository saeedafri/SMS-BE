-- +goose Up

-- The pace each RCS carrier account is contracted to, so Relay sends at it
-- instead of finding it with 429s (connector.RCSRate, carrier-apis.md §2):
--   Airtel IQ  40 TPS per customer id by default, 200-300 on request
--              (RCS API document v2.1 PDF p.6; Airtel's reply of 20 Dec 2026)
--   Jio JBM    at least 200 TPS per account (onboarding 3.3 PDF p.10)
--   Vi RBM     account TPS, bursts of +20% while the 30 s total holds
--              (ViRBM APIs v9 PDF pp.64-66): burst_percent 20,
--              burst_window_seconds 30
--
-- max_tps NULL takes the vendor's documented default (connector.DefaultRCSRate):
-- 40 for Airtel, 200 for Jio, unpaced for the rest, which publish no figure.
-- Existing rows keep working unchanged on that default.
--
-- rcs_connections is platform configuration with no tenant (00053): no
-- row-level security by design, like connections; sms_app's grants from 00053
-- cover the new columns. Set through `operator-admin rcs-connection rate`.
ALTER TABLE rcs_connections
    ADD COLUMN max_tps              integer CHECK (max_tps > 0),
    ADD COLUMN burst_percent        integer NOT NULL DEFAULT 0
                                    CHECK (burst_percent BETWEEN 0 AND 100),
    ADD COLUMN burst_window_seconds integer NOT NULL DEFAULT 1
                                    CHECK (burst_window_seconds BETWEEN 1 AND 300);

-- +goose Down
ALTER TABLE rcs_connections
    DROP COLUMN burst_window_seconds,
    DROP COLUMN burst_percent,
    DROP COLUMN max_tps;
