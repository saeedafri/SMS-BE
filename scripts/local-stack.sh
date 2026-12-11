#!/usr/bin/env bash
# Production's compose stack on this Mac (OrbStack), for smoke and load tests
# that must not touch the Hostinger server. Same images, limits and ClickHouse
# config as deploy/docker-compose.yml; give OrbStack's VM production's size
# (`orbctl config set cpu 2`, `memory_mib 8192`) so numbers carry over.
#
#   scripts/local-stack.sh up      secrets (first run), build, start, migrate
#   scripts/local-stack.sh test    full go test suite against the local stack
#   scripts/local-stack.sh down    stop, keep data
#   scripts/local-stack.sh nuke    stop and delete volumes, image, build cache
#
# Ports are production's (15432, 16380, 8123, 9000, 8080): stop the Hostinger
# tunnel first. deploy/local/test.env is the .env for make: ENV_FILE=deploy/local/test.env.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$HOME/.orbstack/bin:$PATH:$(go env GOPATH)/bin"
L=deploy/local
GOOSE=github.com/pressly/goose/v3/cmd/goose@v3.22.1

compose() {
  docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml "$@"
}

secrets() {
  [ -f "$L/.env" ] && return
  r() { openssl rand -hex 24; }
  local pg ch app mig
  pg=$(r) ch=$(r) app=$(r) mig=$(r)
  umask 077
  cat > "$L/.env" <<EOF
PG_SUPERUSER_PASSWORD=$pg
CLICKHOUSE_PASSWORD=$ch
SMS_APP_PASSWORD=$app
SMS_MIGRATOR_PASSWORD=$mig
EOF
  cat > "$L/api.env" <<EOF
CONTROL_API_ADDR=:8080
LOG_LEVEL=info
DATABASE_URL=postgres://sms_app:$app@postgres:5432/sms?sslmode=disable
DATABASE_ADMIN_URL=postgres://sms_migrator:$mig@postgres:5432/sms?sslmode=disable
REDIS_URL=redis://redis:6379/0
CLICKHOUSE_URL=http://relay:$ch@clickhouse:8123/sms
JWT_SIGNING_KEY=$(openssl rand -hex 32)
MEDIA_SIGNING_KEY=$(openssl rand -hex 32)
RCS_WEBHOOK_TOKEN=$(openssl rand -hex 32)
CONNECTION_ENCRYPTION_KEY=$(openssl rand -base64 32)
METRICS_TOKEN=$(openssl rand -hex 32)
RESEND_API_KEY=
APP_BASE_URL=http://localhost:3000
LINK_BASE_URL=http://127.0.0.1:8080
MEDIA_ROOT=/var/lib/relay/media
MEDIA_BASE_URL=http://127.0.0.1:8080
SMPP_ENVIRONMENT=test
ENABLE_DEV_ENDPOINTS=false
ALLOW_GREY_ROUTES=false
DND_MODE=deny
APPROVED_LINK_COUNTRIES=IN
TRUSTED_PROXY_CIDRS=127.0.0.1/32,::1/128,172.16.0.0/12,192.168.0.0/16
ABUSE_IP_PER_MINUTE=1200
ABUSE_TOKEN_PER_MINUTE=6000
EOF
  cat > "$L/test.env" <<EOF
DATABASE_URL=postgres://sms_app:$app@127.0.0.1:15432/sms?sslmode=disable
DATABASE_ADMIN_URL=postgres://sms_migrator:$mig@127.0.0.1:15432/sms?sslmode=disable
TEST_DATABASE_URL=postgres://sms_app:$app@127.0.0.1:15432/sms_test?sslmode=disable
TEST_DATABASE_ADMIN_URL=postgres://sms_migrator:$mig@127.0.0.1:15432/sms_test?sslmode=disable
REDIS_URL=redis://127.0.0.1:16380/1
CLICKHOUSE_URL=http://relay:$ch@127.0.0.1:8123/sms
TEST_CLICKHOUSE_URL=http://relay:$ch@127.0.0.1:8123/sms_test
CLICKHOUSE_PASSWORD=$ch
JWT_SIGNING_KEY=$(openssl rand -hex 32)
EOF
}

release() {
  local arch
  arch=$(docker info -f '{{.Architecture}}')
  case $arch in aarch64|arm64) arch=arm64 ;; *) arch=amd64 ;; esac
  rm -rf "$L/release" && mkdir -p "$L/release/bin"
  for c in control-api seed-demo operator-admin; do
    CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "$L/release/bin/$c" "./cmd/$c"
  done
  cp deploy/Dockerfile "$L/release/" && cp -r db "$L/release/"
}

migrate() {
  set -a && . "$L/test.env" && set +a
  for url in "$DATABASE_ADMIN_URL" "$TEST_DATABASE_ADMIN_URL"; do
    go run -tags 'no_clickhouse no_libsql no_mssql no_mysql no_sqlite3 no_vertica no_ydb' \
      "$GOOSE" -dir db/migrations postgres "$url" up | tail -1
  done
  curl -sf -u "relay:$CLICKHOUSE_PASSWORD" http://127.0.0.1:8123/ --data-binary 'CREATE DATABASE IF NOT EXISTS sms_test' >/dev/null
  for db in sms sms_test; do
    CLICKHOUSE_HTTP=http://127.0.0.1:8123 CLICKHOUSE_USER=relay python3 scripts/clickhouse_migrate.py "$db" | tail -1
  done
}

case ${1:-} in
  up)
    secrets && release
    compose up -d --build --wait postgres clickhouse redis
    migrate
    compose up -d --build --wait api
    rm -rf "$L/release"
    docker builder prune -f >/dev/null
    curl -sf http://127.0.0.1:8080/healthz && echo
    ;;
  test) set -a && . "$L/test.env" && set +a && TZ=UTC go test ./... -count=1 -timeout 20m "${@:2}" ;;
  down) compose down ;;
  nuke)
    compose down -v --rmi all
    docker builder prune -af >/dev/null
    ;;
  *) sed -n 2,14p "$0"; exit 2 ;;
esac
