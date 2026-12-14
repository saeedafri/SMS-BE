-- +goose Up

-- An operator account can hold many sessions at once (VIDEOCON: up to 10), and
-- each connection row is one session. The old key allowed one row per account,
-- so an account could only ever be bound once and its throughput was one
-- session's. Rows for the same account now differ by label ("Videocon 1",
-- "Videocon 2", ...); the same account under the same label is still a mistake
-- worth refusing. Each row keeps its own max_tps and window: there is no
-- platform-wide ceiling.
ALTER TABLE connections DROP CONSTRAINT connections_carrier_environment_host_system_id_key;
ALTER TABLE connections ADD CONSTRAINT connections_one_label_per_account
    UNIQUE (carrier, environment, host, system_id, label);

-- +goose Down
ALTER TABLE connections DROP CONSTRAINT connections_one_label_per_account;
ALTER TABLE connections ADD CONSTRAINT connections_carrier_environment_host_system_id_key
    UNIQUE (carrier, environment, host, system_id);
