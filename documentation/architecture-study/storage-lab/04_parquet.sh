#!/bin/bash
# Step 4 (h): cold archive. Export tables as Parquet (zstd) to the scratchpad and
# measure bytes per message. Rows are written in the table's sort order (one thread).
# Parquet has no UUID type in ClickHouse 24.8, so UUIDs go out as FixedString(16).
cd "$(dirname "$0")"; mkdir -p results
set -a; . ../../../deploy/local/test.env; set +a
OUT=/private/tmp/claude-501/s/226791968109/scratchpad/parquet; mkdir -p $OUT
D=~/.orbstack/bin/docker
printf 'file\trows\tbytes\tB_per_msg\n' > results/parquet.tsv
exp() { # name, select, compression
  $D exec -i -e CLICKHOUSE_PASSWORD relay-local-clickhouse sh -c "clickhouse-client --user relay --password \"\$CLICKHOUSE_PASSWORD\" --max_threads=1 --max_execution_time=1200 --max_memory_usage=800000000 --output_format_parquet_compression_method=$3 --output_format_parquet_row_group_size=${RG:-1000000} --query \"$2 FORMAT Parquet\"" > $OUT/$1.parquet
  b=$(stat -f %z $OUT/$1.parquet); [ "$b" -gt 0 ] || { echo "export $1 failed" >&2; exit 1; }
  printf '%s\t%s\t%s\t%s\n' "$1.parquet" 1000000 "$b" "$(echo "scale=2; $b/1000000" | bc)" >> results/parquet.tsv
}
RG=100000 exp baseline_messages_zstd "SELECT * REPLACE (UUIDStringToNum(toString(tenant_id)) AS tenant_id, UUIDStringToNum(toString(id)) AS id, UUIDStringToNum(toString(campaign_id)) AS campaign_id, UUIDStringToNum(toString(journey_id)) AS journey_id, UUIDStringToNum(toString(conversation_id)) AS conversation_id, UUIDStringToNum(toString(template_id)) AS template_id, UUIDStringToNum(toString(sent_by_id)) AS sent_by_id) FROM lab.messages" zstd
RG=100000 exp baseline_messages_lz4  "SELECT * REPLACE (UUIDStringToNum(toString(tenant_id)) AS tenant_id, UUIDStringToNum(toString(id)) AS id, UUIDStringToNum(toString(campaign_id)) AS campaign_id, UUIDStringToNum(toString(journey_id)) AS journey_id, UUIDStringToNum(toString(conversation_id)) AS conversation_id, UUIDStringToNum(toString(template_id)) AS template_id, UUIDStringToNum(toString(sent_by_id)) AS sent_by_id) FROM lab.messages" lz4
exp g1_lean_zstd           "SELECT * FROM lab.g1_messages" zstd
exp g1_lean_snappy         "SELECT * FROM lab.g1_messages" snappy
exp g2_leanmin_zstd        "SELECT * FROM lab.g2_messages" zstd
column -t -s $'\t' results/parquet.tsv
