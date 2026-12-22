#!/usr/bin/env bash
# Final validation of the complete 22 Dec fix set on the twin, one load at a time.
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH" DOCKER_HOST=ssh://relay-hostinger@orb
R=/Users/mohdsaeedafri/All-Codes/SMS-BE; S=$R/documentation/rcs-real-capacity/runs-matrix-2026-12-22/scripts
O=$R/documentation/rcs-real-capacity/runs-final-2026-12-22; mkdir -p $O; B=$HOME/Library/Caches/relay-loadtest; L=deploy/local; cd $R
caffeinate -dimsu -w $$ &
vm() { orb -m relay-hostinger -u root bash -c "unset DOCKER_HOST DOCKER_CONTEXT; $1" </dev/null; }
compose() { docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml "$@"; }
# 1-3: build from the working tree, latency, faults (validate.sh writes new2-* into runs-validate-2026-12-22)
$S/validate.sh new2
vm "docker tag relay-local-api:latest relay-local-api:fixed2"
# 4: Redis scripts against real Redis, and DB tests of the changed packages
set -a; . $L/test.env; set +a
go test -count=1 -run 'Abuse|Guard|Ban|Limiter|AllowSend|Throttled|RoundTrip' ./internal/api/ > $O/redis-tests.log 2>&1; echo "redis tests exit $?" >> $O/redis-tests.log
TZ=UTC go test -count=1 -p 2 -timeout 30m ./internal/sending/... ./internal/api/... ./internal/store/... ./internal/platform/... ./cmd/control-api/... > $O/dbtests.log 2>&1; echo "dbtests exit $?" >> $O/dbtests.log
# 5: linger on/off with even coalescer workers: 10 lakh at 3,000/s, order 100ms 0s 0s 100ms
$S/stack.sh shape 2 8192 > $O/stack.log 2>&1
i=0
for v in 100ms 0s 0s 100ms; do i=$((i+1))
  compose -f $L/linger-$v.yml up -d --force-recreate --no-deps --wait api >> $O/stack.log 2>&1
  $S/stack.sh clean >> $O/stack.log 2>&1
  n=linger-r$i-$v; echo "$n start $(date +%s)" >> $O/wall.txt
  LOADTEST_RCS_TPS=2000 $B/loadtest-airtel --channel rcs --rcs-vendor airtel --accounts 8 --airtel-tps 2000 --tenants 8 --n 1 \
    --api-sends 1000000 --api-rate 3000 --api-concurrency 1024 --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 \
    --rcs-resp-delay 80ms --dlr-delay 5s --timeout 30m --smsc-host host.orb.internal --out $O/$n.json > $O/$n.log 2>&1
  echo "$n end $(date +%s) $(grep -o 'API sends: 1000000 in [0-9.]*s ([0-9]*/s' $O/$n.log) $(grep -o 'http map\[max:[0-9.]* p50:[0-9.]* p90:[0-9.]* p99:[0-9.]*' $O/$n.log) $(grep -q '=> ALL PASS' $O/$n.log && echo ALLPASS || echo NOTALLPASS)" >> $O/wall.txt
done
compose up -d --force-recreate --no-deps --wait api >> $O/stack.log 2>&1
# 6: 4 vCPU / 16 GB: API 20 lakh asked 5,000/s, then many campaigns from many tenants at once
$S/stack.sh shape 4 16384 >> $O/stack.log 2>&1; $S/stack.sh clean >> $O/stack.log 2>&1
echo "c4 api start $(date +%s)" >> $O/wall.txt
LOADTEST_RCS_TPS=2000 $B/loadtest-airtel --channel rcs --rcs-vendor airtel --accounts 8 --airtel-tps 2000 --tenants 8 --n 1 \
  --api-sends 2000000 --api-rate 5000 --api-concurrency 1024 --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 \
  --rcs-resp-delay 80ms --dlr-delay 5s --timeout 40m --smsc-host host.orb.internal --out $O/c4-api-5000.json > $O/c4-api-5000.log 2>&1
echo "c4 api end $(date +%s) $(grep -o 'API sends: 2000000 in [0-9.]*s ([0-9]*/s' $O/c4-api-5000.log) $(grep -q '=> ALL PASS' $O/c4-api-5000.log && echo ALLPASS || echo NOTALLPASS)" >> $O/wall.txt
$S/stack.sh clean >> $O/stack.log 2>&1
echo "c4 campaigns start $(date +%s)" >> $O/wall.txt
LOADTEST_RCS_TPS=2000 $B/loadtest-airtel --channel rcs --rcs-vendor airtel --scenario --accounts 8 --airtel-tps 2000 \
  --big-tenants 10 --big-n 200000 --arrive-every 2m --arrive-until 10m --arrive-n 50000 --arrive-pattern 2,1,3 \
  --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 --rcs-resp-delay 80ms --dlr-delay 5s --sample-every 10 --timeout 60m \
  --smsc-host host.orb.internal --out $O/c4-campaigns.json --timeline $O/c4-campaigns-timeline.csv > $O/c4-campaigns.log 2>&1
echo "c4 campaigns end $(date +%s) $(grep -q '=> ALL PASS' $O/c4-campaigns.log && echo ALLPASS || echo NOTALLPASS)" >> $O/wall.txt
$S/stack.sh clean >> $O/stack.log 2>&1; $S/stack.sh shape 2 8192 >> $O/restore.log 2>&1
echo "done $(date)" >> $O/wall.txt
