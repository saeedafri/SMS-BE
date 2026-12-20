#!/bin/bash
# Snapshot every lab table's size into results/ (TSV with header). Run after OPTIMIZE.
cd "$(dirname "$0")"; mkdir -p results
Q=/private/tmp/claude-501/s/226791968109/scratchpad/chq
export DB=lab
$Q "SELECT table, sum(rows) AS rows, count() AS parts, sum(bytes_on_disk) AS bytes_on_disk, sum(data_compressed_bytes) AS data_compressed, sum(data_uncompressed_bytes) AS data_uncompressed, sum(marks_bytes) AS marks, sum(primary_key_size) AS pk, sum(secondary_indices_compressed_bytes) AS skip_idx FROM system.parts WHERE database='lab' AND active GROUP BY table ORDER BY table FORMAT TSVWithNames" > results/parts.tsv
$Q "SELECT table, name, type, compression_codec, data_compressed_bytes, data_uncompressed_bytes FROM system.columns WHERE database='lab' AND table NOT LIKE 'src%' ORDER BY table, position FORMAT TSVWithNames" > results/columns.tsv
printf 'table\trows\tdir_bytes\n' > results/rocksdb.tsv
for t in $($Q "SELECT name FROM system.tables WHERE database='lab' AND engine='EmbeddedRocksDB'"); do
  p=$($Q "SELECT arrayJoin(data_paths) FROM system.tables WHERE database='lab' AND name='$t'")
  r=$($Q "SELECT count() FROM lab.$t")
  b=$(~/.orbstack/bin/docker exec relay-local-clickhouse du -sb "$p" | cut -f1)
  printf '%s\t%s\t%s\n' "$t" "$r" "$b" >> results/rocksdb.tsv
done
column -t -s $'\t' results/parts.tsv; column -t -s $'\t' results/rocksdb.tsv
