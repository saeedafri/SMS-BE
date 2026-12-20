#!/bin/bash
# Step 5: insert and merge CPU, baseline vs lean. The same 1,000,000 messages are
# exported once as Native files, then inserted into empty copies of each table in
# 100,000-row blocks, twice. CPU comes from system.query_log ProfileEvents.
cd "$(dirname "$0")"; mkdir -p results
set -a; . ../../../deploy/local/test.env; set +a
OUT=/private/tmp/claude-501/s/226791968109/scratchpad/native; mkdir -p $OUT
D=~/.orbstack/bin/docker
cli() { $D exec -i -e CLICKHOUSE_PASSWORD relay-local-clickhouse sh -c "clickhouse-client --user relay --password \"\$CLICKHOUSE_PASSWORD\" --max_threads=2 --max_execution_time=1200 --max_memory_usage=800000000 $1"; }
for t in messages message_events g1_messages; do
  [ -s $OUT/$t.native ] || cli "--query 'SELECT * FROM lab.$t FORMAT Native'" > $OUT/$t.native
done
for run in 1 2; do
  for t in messages message_events g1_messages; do
    cli "--query 'DROP TABLE IF EXISTS lab.ins_$t'"
    cli "--query 'CREATE TABLE lab.ins_$t AS lab.$t'"
    cli "--query_id=lab_ins_${t}_$run --max_insert_block_size=100000 --min_insert_block_size_rows=100000 --min_insert_block_size_bytes=0 --query 'INSERT INTO lab.ins_$t FORMAT Native'" < $OUT/$t.native
    cli "--query_id=lab_opt_${t}_$run --query 'OPTIMIZE TABLE lab.ins_$t FINAL'"
  done
done
cli "--query 'SYSTEM FLUSH LOGS'"
cli "--format TSVWithNames --query \"SELECT query_id, query_duration_ms AS ms, written_rows, round(ProfileEvents['UserTimeMicroseconds']/1e6, 2) AS user_s, round(ProfileEvents['SystemTimeMicroseconds']/1e6, 2) AS sys_s, round((ProfileEvents['UserTimeMicroseconds'] + ProfileEvents['SystemTimeMicroseconds'])/1e6, 2) AS cpu_s, formatReadableSize(memory_usage) AS mem, ProfileEvents['CompressedReadBufferBytes'] AS comp_read, ProfileEvents['WriteBufferFromFileDescriptorWriteBytes'] AS file_write_bytes FROM system.query_log WHERE type = 'QueryFinish' AND query_id LIKE 'lab_%' ORDER BY event_time_microseconds\"" > results/insert_cost.tsv
column -t -s $'\t' results/insert_cost.tsv
