#!/usr/bin/env bash
# A/B on the local OrbStack twin: same 10 x 1 lakh RCS burst, API from main, with Kafka shadow publish on/off and Redis on/off.
# usage: ab.sh build | clean | run <variant: full|nokafka|noredis> <label>
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH:$(go env GOPATH 2>/dev/null)/bin"
export DOCKER_HOST=ssh://relay-hostinger@orb
R=/Users/mohdsaeedafri/All-Codes/SMS-BE; A=/private/tmp/claude-501/s/297818534648/scratchpad/ab
OUT=$R/documentation/rcs-real-capacity/runs-ab-2026-12-21; mkdir -p $OUT
cd $R; L=deploy/local
base() { docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml "$@"; }
withk() { docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml -f "$A/kafka.yml" "$@"; }
vm() { orb -m relay-hostinger -u root bash -c "unset DOCKER_HOST DOCKER_CONTEXT; $1" < /dev/null; }
case $1 in
build)
  SHA=$(git rev-parse HEAD)
  rm -rf "$L/release" && mkdir -p "$L/release/bin"
  for c in control-api seed-demo operator-admin; do
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w -X main.commit=$SHA" -o "$L/release/bin/$c" "./cmd/$c" || exit 1
  done
  cp deploy/Dockerfile "$L/release/" && cp -r db "$L/release/"
  go build -o $A/loadtest ./cmd/loadtest || exit 1
  withk build api && echo built $SHA ;;
clean)
  withk stop api
  orb -m relay-hostinger -u root bash -c "unset DOCKER_HOST DOCKER_CONTEXT; docker exec -i relay-local-postgres psql -U postgres -d sms -v ON_ERROR_STOP=1" < $A/clean.sql; : <<'SQL'
BEGIN;
CREATE TEMP TABLE lt AS SELECT DISTINCT m.tenant_id FROM tenant_users m JOIN users u ON u.id = m.user_id WHERE u.email LIKE 'loadtest-%@relay.test';
CREATE TEMP TABLE lt_emails AS SELECT u.email FROM users u JOIN tenant_users m ON m.user_id = u.id WHERE m.tenant_id IN (SELECT tenant_id FROM lt) AND u.email LIKE 'loadtest-%@relay.test';
ALTER TABLE wallet_ledger DISABLE TRIGGER wallet_ledger_append_only;
DELETE FROM tenants WHERE id IN (SELECT tenant_id FROM lt);
ALTER TABLE wallet_ledger ENABLE TRIGGER wallet_ledger_append_only;
DELETE FROM users WHERE email IN (SELECT email FROM lt_emails);
COMMIT;
VACUUM FULL contacts, contact_list_members;
SELECT count(*) AS tenants_left FROM tenants; SELECT count(*) AS contacts_left FROM contacts; SELECT pg_size_pretty(pg_database_size('sms'));
SQL
  CHPW=$(grep ^CLICKHOUSE_PASSWORD $L/test.env | cut -d= -f2)
  for t in messages message_events message_rollup_hourly campaign_counts message_refs; do
    curl -sf -u "relay:$CHPW" "http://127.0.0.1:8123/?database=sms" --data-binary "TRUNCATE TABLE IF EXISTS $t" && echo truncated $t
  done ;;
run)
  v=$2; label=$3
  case $v in
    full)    vm "docker start relay-local-redis relay-local-kafka >/dev/null"; sleep 5; withk up -d --no-deps --force-recreate --wait api ;;
    nokafka) vm "docker start relay-local-redis >/dev/null; docker stop relay-local-kafka >/dev/null"; sleep 5; base up -d --no-deps --force-recreate --wait api ;;
    noredis) vm "docker stop relay-local-kafka relay-local-redis >/dev/null"; sleep 5; base up -d --no-deps --force-recreate --wait api ;;
  esac
  curl -sf http://127.0.0.1:8080/healthz; echo
  vm "docker ps --format '{{.Names}} {{.Status}}'"
  sleep 20
  echo "start $(date +%s) $v $label" >> $OUT/wall.txt
  $A/loadtest --channel rcs --tenants 10 --n 100000 --smsc-host host.orb.internal --out $OUT/$label.json > $OUT/$label.log 2>&1; rc=$?
  echo "end $(date +%s) $v $label exit $rc" >> $OUT/wall.txt
  tail -30 $OUT/$label.log ;;
esac
