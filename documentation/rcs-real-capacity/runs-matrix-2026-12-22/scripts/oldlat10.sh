#!/usr/bin/env bash
# Re-run of the old-code 10/s latency test (its first run started before the API was healthy): the saved
# relay-local-api:old image, 2 vCPU / 8 GB, 3,000 sends at 10/s; then the fixed image goes back as :latest.
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH" DOCKER_HOST=ssh://relay-hostinger@orb
R=/Users/mohdsaeedafri/All-Codes/SMS-BE; S=$R/documentation/rcs-real-capacity/runs-matrix-2026-12-22/scripts
O=$R/documentation/rcs-real-capacity/runs-validate-2026-12-22; B=$HOME/Library/Caches/relay-loadtest; L=deploy/local; cd $R
vm() { orb -m relay-hostinger -u root bash -c "unset DOCKER_HOST DOCKER_CONTEXT; $1" </dev/null; }
$S/stack.sh shape 2 8192 > $O/oldlat10-stack.log 2>&1
vm "docker tag relay-local-api:latest relay-local-api:fixed && docker tag relay-local-api:old relay-local-api:latest"
docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml up -d --force-recreate --no-deps --wait api >> $O/oldlat10-stack.log 2>&1
$S/stack.sh clean >> $O/oldlat10-stack.log 2>&1
echo "old lat10b start $(date +%s)" >> $O/wall.txt
LOADTEST_RCS_TPS=2000 $B/loadtest-airtel --channel rcs --rcs-vendor airtel --accounts 8 --airtel-tps 2000 --tenants 8 --n 1 \
  --api-sends 3000 --api-rate 10 --api-concurrency 64 --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 \
  --rcs-resp-delay 80ms --dlr-delay 5s --timeout 30m --smsc-host host.orb.internal --out $O/old-lat10b.json > $O/old-lat10b.log 2>&1
echo "old lat10b end $(date +%s) $(grep -q '=> ALL PASS' $O/old-lat10b.log && echo ALLPASS || echo NOTALLPASS)" >> $O/wall.txt
vm "docker tag relay-local-api:fixed relay-local-api:latest"
docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml up -d --force-recreate --no-deps --wait api >> $O/oldlat10-stack.log 2>&1
$S/stack.sh clean >> $O/oldlat10-stack.log 2>&1
echo "oldlat10 done $(date)" >> $O/wall.txt
