#!/usr/bin/env bash
# Validation of the 22 Dec fixes on the twin (2 vCPU / 8 GB). Usage: validate.sh old|new
#   old: the image built from 8c2d2af (tagged relay-local-api:old): API latency at 10/s and 3,000/s.
#   new: build from the working tree, recreate ClickHouse (new limits file) and the API, same latency runs, then
#        fault tests during a 2,500/s send: kill -9 of the API, a Postgres restart, and a deploy-style recreate.
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH" DOCKER_HOST=ssh://relay-hostinger@orb
R=/Users/mohdsaeedafri/All-Codes/SMS-BE; S=$R/documentation/rcs-real-capacity/runs-matrix-2026-12-22/scripts
O=$R/documentation/rcs-real-capacity/runs-validate-2026-12-22; mkdir -p $O; B=$HOME/Library/Caches/relay-loadtest; L=deploy/local; cd $R
caffeinate -dimsu -w $$ &
compose() { docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml "$@"; }
vm() { orb -m relay-hostinger -u root bash -c "unset DOCKER_HOST DOCKER_CONTEXT; $1" </dev/null; }
lt() { # name rate sends [extra flags]
  local n=$1 rate=$2 sends=$3; shift 3
  echo "$PHASE $n start $(date +%s)" >> $O/wall.txt
  LOADTEST_RCS_TPS=2000 $B/loadtest-airtel --channel rcs --rcs-vendor airtel --accounts 8 --airtel-tps 2000 --tenants 8 --n 1 \
    --api-sends $sends --api-rate $rate --api-concurrency 1024 --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 \
    --rcs-resp-delay 80ms --dlr-delay 5s --timeout 40m --smsc-host host.orb.internal "$@" --out $O/$PHASE-$n.json > $O/$PHASE-$n.log 2>&1
  echo "$PHASE $n end $(date +%s) $(grep -q '=> ALL PASS' $O/$PHASE-$n.log && echo ALLPASS || echo NOTALLPASS)" >> $O/wall.txt; }
PHASE=$1
$S/stack.sh shape 2 8192 > $O/$PHASE-stack.log 2>&1
if [ "$PHASE" = old ]; then
  vm "docker tag relay-local-api:latest relay-local-api:old"
  $S/stack.sh clean >> $O/$PHASE-stack.log 2>&1
  lt lat10 10 3000; lt lat3000 3000 1000000
  exit 0
fi
# new: build the release from the working tree (same as scripts/local-stack.sh release step)
SHA=$(git rev-parse --short HEAD)-dirty; rm -rf "$L/release" && mkdir -p "$L/release/bin"
for c in control-api seed-demo operator-admin; do CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w -X main.commit=$SHA" -o "$L/release/bin/$c" "./cmd/$c" || exit 1; done
cp deploy/Dockerfile "$L/release/" && cp -r db "$L/release/"
compose build api >> $O/$PHASE-stack.log 2>&1
set -a; . $L/test.env; set +a
GOOSE=github.com/pressly/goose/v3/cmd/goose@v3.22.1
for url in "$DATABASE_ADMIN_URL" "$TEST_DATABASE_ADMIN_URL"; do go run -tags 'no_clickhouse no_libsql no_mssql no_mysql no_sqlite3 no_vertica no_ydb' "$GOOSE" -dir db/migrations postgres "$url" up >> $O/$PHASE-stack.log 2>&1; done
for db in sms sms_test; do CLICKHOUSE_HTTP=http://127.0.0.1:8123 CLICKHOUSE_USER=relay python3 scripts/clickhouse_migrate.py "$db" >> $O/$PHASE-stack.log 2>&1; done
compose up -d --force-recreate --wait clickhouse >> $O/$PHASE-stack.log 2>&1
compose up -d --force-recreate --no-deps --wait api >> $O/$PHASE-stack.log 2>&1
curl -s http://127.0.0.1:8080/healthz >> $O/$PHASE-stack.log; echo >> $O/$PHASE-stack.log
vm "docker logs relay-local-api 2>&1 | grep -i -E 'lease|node' | tail -5" >> $O/$PHASE-stack.log
$S/stack.sh clean >> $O/$PHASE-stack.log 2>&1
lt lat10 10 3000; lt lat3000 3000 1000000
# Fault 1: kill -9 the API 60 s into a 2,500/s send of 10 lakh, start it again 5 s later.
( sleep 75; echo "kill $(date +%s)" >> $O/wall.txt; vm "docker kill -s KILL relay-local-api"; sleep 5; vm "docker start relay-local-api"; echo "started $(date +%s)" >> $O/wall.txt ) &
lt killapi 2500 1000000 --api-hold 120s
# Fault 2: restart Postgres 60 s into a send.
( sleep 75; echo "pgrestart $(date +%s)" >> $O/wall.txt; vm "docker restart relay-local-postgres"; echo "pgback $(date +%s)" >> $O/wall.txt ) &
lt pgrestart 2500 1000000 --api-hold 120s
# Fault 3: deploy-style recreate of the API 60 s into a send (old stops, new starts, lease hands over).
( sleep 75; echo "recreate $(date +%s)" >> $O/wall.txt; compose up -d --force-recreate --no-deps api >> $O/$PHASE-recreate.log 2>&1; echo "recreated $(date +%s)" >> $O/wall.txt ) &
lt recreate 2500 1000000 --api-hold 120s
vm "docker logs relay-local-api 2>&1 | grep -i -E 'lease' | tail -20" > $O/$PHASE-lease-log.txt
echo "done $(date)" >> $O/wall.txt
