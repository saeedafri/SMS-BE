-- Bind ownership leases, for the day Relay runs on more than one server.
--
-- UNUSED until BIND_LEASE_MODE=table is enforced by the bind loop (today the
-- config refuses that value). Created now so that cutover is a code switch,
-- not a schema change made under pressure.
--
-- Why a lease at all: an operator account allows a fixed number of binds and a
-- contracted TPS. Two nodes that both dial the same connection double the bind
-- count, split its receipts between them and break the TPS contract twice
-- over. Exactly one node may own a connection at a time.
--
-- Why a table and not pg_advisory_lock: a session advisory lock belongs to one
-- connection and vanishes silently when that connection drops (a pooler
-- recycling it, a network blip), so ownership could end without the owner
-- knowing. A row with an expiry and an epoch is explicit:
--   * the owner renews every BIND_LEASE_RENEW and unbinds if a renewal fails
--     or the lease would expire before the next one;
--   * a new owner can take the row only once expires_at has passed (judged by
--     the database clock, so node clocks do not matter);
--   * every takeover increments epoch, the fencing token. The owner stamps it
--     on what it writes for the bind (journal entries, Kafka records), so a
--     paused old owner that wakes up is recognisable and refused.
--
-- Platform configuration like connections: no tenant_id, outside row-level
-- security, reached only through the operator pool.

-- +goose Up
CREATE TABLE bind_leases (
    connection_id uuid        PRIMARY KEY REFERENCES connections(id) ON DELETE CASCADE,
    owner_node    text        NOT NULL CHECK (owner_node ~ '^[A-Za-z0-9._-]{1,64}$'),
    epoch         bigint      NOT NULL CHECK (epoch > 0),
    acquired_at   timestamptz NOT NULL DEFAULT now(),
    renewed_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL
);

-- "What does node X own" on failover and in the runbook's checks.
CREATE INDEX bind_leases_owner ON bind_leases (owner_node);

GRANT SELECT, INSERT, UPDATE, DELETE ON bind_leases TO sms_app;

-- +goose Down
DROP TABLE bind_leases;
