#!/usr/bin/env bash
# Deploy test/rcs-merged (b597a22) + Kafka into the OrbStack Debian 13 machine relay-hostinger at
# production's 2 vCPU / 8 GB container limits (no scale override). Binary stamped with the commit for /healthz.
set -euo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH:$(go env GOPATH)/bin"
export DOCKER_HOST=ssh://relay-hostinger@orb
cd /Users/mohdsaeedafri/All-Codes/SMS-BE/.worktrees/rcs-merged
SHA=$(git rev-parse HEAD)
L=deploy/local; T=/private/tmp/claude-501/s/569880839256/scratchpad/twin
GOOSE=github.com/pressly/goose/v3/cmd/goose@v3.22.1
compose() { docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml -f "$T/kafka.yml" "$@"; }
rm -rf "$L/release" && mkdir -p "$L/release/bin"
for c in control-api seed-demo operator-admin; do
  CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w -X main.commit=$SHA" -o "$L/release/bin/$c" "./cmd/$c"
done
cp deploy/Dockerfile "$L/release/" && cp -r db "$L/release/"
compose up -d --build --wait postgres clickhouse redis kafka
set -a && . "$L/test.env" && set +a
for url in "$DATABASE_ADMIN_URL" "$TEST_DATABASE_ADMIN_URL"; do
  go run -tags 'no_clickhouse no_libsql no_mssql no_mysql no_sqlite3 no_vertica no_ydb' "$GOOSE" -dir db/migrations postgres "$url" up 2>&1 | tail -1
  go run -tags 'no_clickhouse no_libsql no_mssql no_mysql no_sqlite3 no_vertica no_ydb' "$GOOSE" -dir db/migrations postgres "$url" version 2>&1 | tail -1
done
curl -sf -u "relay:$CLICKHOUSE_PASSWORD" http://127.0.0.1:8123/ --data-binary 'CREATE DATABASE IF NOT EXISTS sms_test' >/dev/null
for db in sms sms_test; do CLICKHOUSE_HTTP=http://127.0.0.1:8123 CLICKHOUSE_USER=relay python3 scripts/clickhouse_migrate.py "$db" | tail -1; done
compose up -d --build --force-recreate --wait api
rm -rf "$L/release"
curl -sf http://127.0.0.1:8080/healthz && echo
docker ps --format '{{.Names}}  {{.Status}}'
