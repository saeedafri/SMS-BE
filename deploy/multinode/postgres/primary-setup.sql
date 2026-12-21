-- Run ONCE on the primary (relay-test-postgres) as the postgres superuser to
-- let a streaming replica attach. Idempotent: safe to run again.
--
--   REPLICATOR_PASSWORD=$(openssl rand -hex 24)   # keep it: replica.env needs it
--   docker exec -i relay-test-postgres psql -U postgres -v ON_ERROR_STOP=1 \
--     -v replicator_password="$REPLICATOR_PASSWORD" < primary-setup.sql
--   docker restart relay-test-postgres   # wal_level and slots need a restart
--
-- Then allow the replica host in pg_hba.conf (RUNBOOK.md, "Postgres replica").

-- WAL fit for a physical standby, and enough of it kept for a replica that
-- was briefly away. The slot below keeps WAL for the replica on top of this;
-- max_slot_wal_keep_size stops a replica that is gone for good from filling
-- the primary's disk (it is then rebuilt, not waited for).
ALTER SYSTEM SET wal_level = 'replica';
ALTER SYSTEM SET max_wal_senders = 10;
ALTER SYSTEM SET max_replication_slots = 10;
ALTER SYSTEM SET wal_keep_size = '2GB';
ALTER SYSTEM SET max_slot_wal_keep_size = '50GB';
ALTER SYSTEM SET hot_standby = 'on';
ALTER SYSTEM SET wal_compression = 'zstd';

-- Money lives here. With one synchronous standby a commit returns only once
-- the replica has the WAL, so a primary lost the moment after a wallet
-- debit does not lose the debit. Off until the replica is in sync and a
-- second candidate exists: with one standby, a standby outage blocks every
-- commit. RUNBOOK.md "Postgres replica" step 6.
-- ALTER SYSTEM SET synchronous_standby_names = 'ANY 1 (relay_replica_1)';

-- Continuous archiving for point-in-time recovery (pgBackRest). Template:
-- ALTER SYSTEM SET archive_mode = 'on';
-- ALTER SYSTEM SET archive_command = 'pgbackrest --stanza=relay archive-push %p';

-- \gexec runs the generated statement; psql does not substitute variables
-- inside a DO block, so the role is created this way.
SELECT format('CREATE ROLE replicator WITH REPLICATION LOGIN PASSWORD %L', :'replicator_password')
 WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'replicator') \gexec

SELECT pg_create_physical_replication_slot('relay_replica_1')
 WHERE NOT EXISTS (SELECT 1 FROM pg_replication_slots WHERE slot_name = 'relay_replica_1');
