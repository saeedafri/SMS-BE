#!/usr/bin/env bash
# Nightly backup of Relay's data on the Hostinger server, run by
# relay-backup.timer: the Postgres database (sms), the ClickHouse message log
# (every message and event) and the uploaded media (brand assets, identity
# documents). All three live in the relay-test-* containers.
#
# The deploy already dumps Postgres before every migration; this covers the
# days nobody deploys, which is when a disk dies. A dump is kept only if it is a
# complete, readable file: a truncated dump discovered during a restore is not
# a backup.
#
# Off-box copy: set BACKUP_RCLONE_TARGET in /opt/relay-test/.env (for example
# "b2:relay-backups/sms") and install rclone with that remote configured. Until
# then the copies live on this same disk, which protects against mistakes and
# not against losing the machine, and every run says so loudly.
#
# Alerting: set BACKUP_HEALTHCHECK_URL (healthchecks.io, Better Uptime, ...). It
# is pinged on success and on failure, so a job that silently stops running is
# noticed by the service, not by a customer.
set -euo pipefail

set -a; . /opt/relay-test/.env; set +a
dir=/opt/relay-test/backups
pool="$dir/clickhouse_parts"
mkdir -p "$dir" "$pool"
stamp=$(date +%Y%m%d_%H%M%S)
file="$dir/sms_nightly_$stamp.sql.gz"
chdir="$dir/clickhouse_nightly_$stamp"
notify() { [ -n "${BACKUP_HEALTHCHECK_URL:-}" ] && curl -fsS -m 10 --retry 3 "${BACKUP_HEALTHCHECK_URL}$1" >/dev/null || true; }
# On EVERY exit, success or not: remove what a cut-short run leaves behind.
# The old ERR trap removed only *.partial files, so each failed night leaked a
# whole uncompressed export in /tmp. Everything in flight is now a *.partial
# inside the backup directory, never a temp dir elsewhere.
finish() {
  local status=$?
  rm -rf "$dir"/*.partial "$pool"/*/*.partial
  [ "$status" -eq 0 ] || notify /fail
}
trap finish EXIT

if [ -z "${BACKUP_RCLONE_TARGET:-}" ]; then
  echo "WARNING: BACKUP_RCLONE_TARGET is not set. Every backup is on the SAME DISK as the" >&2
  echo "WARNING: databases; losing this machine loses the backups too." >&2
fi

docker exec relay-test-postgres pg_dump -U postgres -d sms | gzip > "$file.partial"

gzip -t "$file.partial"
# grep -c reads to the end; grep -q would exit on the first match and break
# the pipe, which pipefail then reports as a failed backup.
zcat "$file.partial" | tail -n 10 | grep -c "PostgreSQL database dump complete" >/dev/null
zcat "$file.partial" | grep -c "^COPY public.wallet_ledger " >/dev/null
mv "$file.partial" "$file"
ls -t "$dir"/sms_nightly_*.sql.gz | tail -n +15 | xargs -r rm -f

# ClickHouse: one compressed Native file per table per partition (a day for
# messages, message_events and server_log), streamed straight from ClickHouse
# through the compressor into the backup directory.
#
# Why not the old "SELECT * of every table into mktemp, then tar": Native is
# uncompressed (~940 B a message across the tables), so one day at 10 crore was
# ~90 GB of temp files in /tmp on the same disk before tar even started, the
# 30-second max_execution_time of the default profile killed the SELECT first,
# and each failed night left its temp dir behind.
#
# Incremental by partition. A partition file is named after a fingerprint of
# the partition's active parts (their names change on every insert, merge and
# mutation), so a night re-exports only the partitions that changed, mostly
# today's and yesterday's. The files live once in clickhouse_parts/; each
# night's clickhouse_nightly_<stamp>/ holds the schema and a manifest naming
# the files that make up that night. Fourteen nights cost one copy of the data
# plus each day's changes, not fourteen copies.
#
# Skipped: system tables (only database sms is read), views (they hold no rows;
# their CREATE is saved), and message_refs, the RocksDB receipt index, which
# holds only 50 hours of keys the reconciler no longer needs after a restore.
#
# Restore, into an empty database sms:
#   1. Run every schema/<table>.sql whose engine (tables.tsv) is not
#      MaterializedView.
#   2. For each manifest.tsv line (table, partition, fingerprint, file):
#        zstd -dc clickhouse_parts/<file>   (or gzip -dc for *.gz)
#        | clickhouse-client --insert_deduplicate=0 \
#            --query "INSERT INTO sms.<table> FORMAT Native"
#   3. Only then run the MaterializedView schemas. Created earlier,
#      campaign_counts_from_events would add every restored event to the
#      restored campaign_counts a second time.
ch() {
  docker exec relay-test-clickhouse clickhouse-client --user relay \
    --password "$CLICKHOUSE_PASSWORD" "$@" </dev/null
}
if command -v zstd >/dev/null; then
  compress=(zstd -q -3 -T1 -c); ext=native.zst; check=(zstd -q -t)
else
  compress=(gzip -1 -c); ext=native.gz; check=(gzip -t)
fi
mkdir -p "$chdir.partial/schema"
ch --format TSV --query "
  SELECT name, engine FROM system.tables
  WHERE database = 'sms' AND NOT is_temporary ORDER BY name" > "$chdir.partial/tables.tsv"
: > "$chdir.partial/manifest.tsv"
while IFS=$'\t' read -r table engine; do
  [[ "$table" =~ ^[A-Za-z0-9_]+$ ]] || { echo "unexpected table name: $table" >&2; exit 1; }
  ch --format TSVRaw --query "SHOW CREATE TABLE sms.\`$table\`" > "$chdir.partial/schema/$table.sql"
  [[ "$engine" == *MergeTree ]] && [ "$table" != message_refs ] || continue
  mkdir -p "$pool/$table"
  ch --format TSV --query "
    SELECT partition_id, lower(hex(cityHash64(arraySort(groupArray(name))))), sum(rows)
    FROM system.parts
    WHERE database = 'sms' AND table = '$table' AND active
    GROUP BY partition_id ORDER BY partition_id" |
  while IFS=$'\t' read -r partition fingerprint rows; do
    [[ "$partition" =~ ^[A-Za-z0-9_-]+$ ]] || { echo "unexpected partition id: $partition" >&2; exit 1; }
    name="$table/$partition.$fingerprint.$ext"
    if [ ! -s "$pool/$name" ]; then
      # max_execution_time=0 for this query only: a day of messages takes
      # minutes, and the profile's 30 s exists for the API's queries.
      # max_threads=1 keeps the export to one core of the two.
      ch --max_execution_time=0 --max_threads=1 --format Native --query "
        SELECT * FROM sms.\`$table\` WHERE _partition_id = '$partition'" |
        "${compress[@]}" > "$pool/$name.partial"
      "${check[@]}" "$pool/$name.partial"
      mv "$pool/$name.partial" "$pool/$name"
    fi
    printf '%s\t%s\t%s\t%s\t%s\n' "$table" "$partition" "$fingerprint" "$name" "$rows" \
      >> "$chdir.partial/manifest.tsv"
  done
done < "$chdir.partial/tables.tsv"
[ -s "$chdir.partial/schema/messages.sql" ]
mv "$chdir.partial" "$chdir"
ls -td "$dir"/clickhouse_nightly_*/ | tail -n +15 | xargs -r rm -rf
# Old single-archive backups from before this format.
{ ls -t "$dir"/clickhouse_nightly_*.tar.gz 2>/dev/null || true; } | tail -n +3 | xargs -r rm -f
# A partition file no kept night names any more is garbage.
cut -f4 "$dir"/clickhouse_nightly_*/manifest.tsv | LC_ALL=C sort -u > "$dir/referenced.partial"
(cd "$pool" && find . -type f -name '*.native.*' ! -name '*.partial' | sed 's|^\./||' | LC_ALL=C sort |
  comm -23 - "$dir/referenced.partial" | xargs -r rm -f)
rm -f "$dir/referenced.partial"

# Uploaded media, from the API container's volume.
mediafile="$dir/media_nightly_$stamp.tar.gz"
docker exec relay-test-api tar -czf - -C /var/lib/relay . > "$mediafile.partial"
gzip -t "$mediafile.partial"
mv "$mediafile.partial" "$mediafile"
ls -t "$dir"/media_nightly_*.tar.gz | tail -n +15 | xargs -r rm -f

if [ -n "${BACKUP_RCLONE_TARGET:-}" ]; then
  rclone copy "$file" "$BACKUP_RCLONE_TARGET/"
  rclone copy "$mediafile" "$BACKUP_RCLONE_TARGET/"
  # Partition files never change under one name, so only new ones travel.
  rclone copy --ignore-existing "$pool" "$BACKUP_RCLONE_TARGET/clickhouse_parts/"
  rclone copy "$chdir" "$BACKUP_RCLONE_TARGET/$(basename "$chdir")/"
fi
for done_file in "$file" "$chdir" "$mediafile"; do
  echo "backup ok: $done_file ($(du -sh "$done_file" | cut -f1))"
done
echo "clickhouse partition files: $pool ($(du -sh "$pool" | cut -f1))"
notify ""
