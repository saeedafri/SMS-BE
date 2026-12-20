#!/bin/bash
# Re-runs the whole lab from nothing (about 5 minutes on the 2-vCPU stack) and
# snapshots sizes after every step into results/.
set -e; cd "$(dirname "$0")"
set -a; . ../../../deploy/local/test.env; set +a
python3 gen_02a_codecs.py
for f in ${STEPS:-00_generate.sql 01_baseline.sql 02a_codecs.sql 02b_columns.sql 03_lean.sql 06_dense.sql 07_floor.sql 08_megabytes.sql}; do
  ./run.py "$f"; ./measure.sh > /dev/null
done
[ -n "$NO_EXTRA" ] || { ./04_parquet.sh; ./05_insert_cost.sh; }
./measure.sh
