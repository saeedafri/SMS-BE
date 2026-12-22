#!/usr/bin/env bash
# Is the fixed build slower because of the 100 ms ClickHouse write linger? 2 vCPU / 8 GB, 10 lakh API sends asked
# 3,000/s, order: old, fixed linger 0, fixed linger 100 ms, fixed 100 ms, fixed 0, old. Strict checks each.
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH" DOCKER_HOST=ssh://relay-hostinger@orb
R=/Users/mohdsaeedafri/All-Codes/SMS-BE; S=$R/documentation/rcs-real-capacity/runs-matrix-2026-12-22/scripts
O=$R/documentation/rcs-real-capacity/runs-linger-ab-2026-12-22; mkdir -p $O; B=$HOME/Library/Caches/relay-loadtest; L=deploy/local; cd $R
caffeinate -dimsu -w $$ &
vm() { orb -m relay-hostinger -u root bash -c "unset DOCKER_HOST DOCKER_CONTEXT; $1" </dev/null; }
$S/stack.sh shape 2 8192 > $O/stack.log 2>&1
i=0
for v in old 0s 100ms 100ms 0s old; do i=$((i+1))
  if [ $v = old ]; then vm "docker tag relay-local-api:old relay-local-api:latest"; over=""; else vm "docker tag relay-local-api:fixed relay-local-api:latest"; over="-f $L/linger-$v.yml"; fi
  docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml $over up -d --force-recreate --no-deps --wait api >> $O/stack.log 2>&1
  $S/stack.sh clean >> $O/stack.log 2>&1
  n=r$i-$v; echo "$n start $(date +%s)" >> $O/wall.txt
  LOADTEST_RCS_TPS=2000 $B/loadtest-airtel --channel rcs --rcs-vendor airtel --accounts 8 --airtel-tps 2000 --tenants 8 --n 1 \
    --api-sends 1000000 --api-rate 3000 --api-concurrency 1024 --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 \
    --rcs-resp-delay 80ms --dlr-delay 5s --timeout 30m --smsc-host host.orb.internal --out $O/$n.json > $O/$n.log 2>&1
  echo "$n end $(date +%s) $(grep -o 'API sends: 1000000 in [0-9.]*s ([0-9]*/s' $O/$n.log) $(grep -o 'http map\[max:[0-9.]* p50:[0-9.]* p90:[0-9.]* p99:[0-9.]*' $O/$n.log) $(grep -q '=> ALL PASS' $O/$n.log && echo ALLPASS || echo NOTALLPASS)" >> $O/wall.txt
done
vm "docker tag relay-local-api:fixed relay-local-api:latest"
docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml up -d --force-recreate --no-deps --wait api >> $O/stack.log 2>&1
echo "done $(date)" >> $O/wall.txt
