-- Logs are kept one year, not 90 days. CERT-In's 2022 directions require 180
-- days of logs held in India (binding now); the DPDP Rules 2025, r.6(1)(e),
-- require one year of the logs needed to investigate unauthorised access
-- (binding from May 2027). One year meets both.

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION log_retention() RETURNS interval
LANGUAGE sql IMMUTABLE AS $$ SELECT interval '365 days' $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION log_retention() RETURNS interval
LANGUAGE sql IMMUTABLE AS $$ SELECT interval '90 days' $$;
-- +goose StatementEnd
