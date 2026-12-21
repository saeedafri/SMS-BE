#!/bin/sh
# Starts a Postgres streaming replica. On first start (empty data directory)
# it clones the primary with pg_basebackup -R, which writes standby.signal and
# primary_conninfo; afterwards it just starts and follows.
set -eu
: "${PRIMARY_HOST:?}" "${PRIMARY_PORT:?}" "${REPLICATOR_PASSWORD:?}" "${REPLICA_SLOT:?}"
export PGPASSWORD="$REPLICATOR_PASSWORD"
if [ ! -s "$PGDATA/PG_VERSION" ]; then
	echo "replica: cloning $PRIMARY_HOST:$PRIMARY_PORT into $PGDATA"
	mkdir -p "$PGDATA"
	chown -R postgres:postgres "$PGDATA"
	chmod 700 "$PGDATA"
	su-exec postgres pg_basebackup -h "$PRIMARY_HOST" -p "$PRIMARY_PORT" -U replicator \
		-D "$PGDATA" -R -X stream -S "$REPLICA_SLOT" --checkpoint=fast --progress
	# The application name is what synchronous_standby_names matches on.
	echo "primary_conninfo = 'host=$PRIMARY_HOST port=$PRIMARY_PORT user=replicator password=$REPLICATOR_PASSWORD application_name=$REPLICA_SLOT'" \
		>> "$PGDATA/postgresql.auto.conf"
fi
exec su-exec postgres postgres -c hot_standby=on -c shared_buffers=512MB -c max_connections=200
