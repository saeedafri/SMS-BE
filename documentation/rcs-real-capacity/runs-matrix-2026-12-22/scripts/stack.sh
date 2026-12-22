#!/usr/bin/env bash
# Local twin control. Usage: stack.sh shape <cpus> <mem_mib> | clean
# shape: resize OrbStack's VM, scale container limits as a bigger production box would be set (ClickHouse 3/4 of
# the cores; memory limits grow with RAM above 8 GB), start the stack without Kafka (production's shape).
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH" DOCKER_HOST=ssh://relay-hostinger@orb
R=/Users/mohdsaeedafri/All-Codes/SMS-BE; L=deploy/local; S=$R/documentation/rcs-real-capacity/runs-matrix-2026-12-22/scripts; cd $R
case $1 in
shape)
  C=$2; M=$3; f=$(python3 -c "print(max(1.0, $M/8192))")
  orbctl config set cpu $C >/dev/null; orbctl config set memory_mib $M >/dev/null
  orbctl stop >/dev/null 2>&1; sleep 5; orbctl start >/dev/null 2>&1; sleep 20
  cat > /tmp/relay-scale.yml <<YML
services:
  clickhouse:
    deploy: {resources: {limits: {memory: $(python3 -c "print(int(2048*$f))")M, cpus: "$(python3 -c "print($C*0.75)")"}}}
  postgres:
    deploy: {resources: {limits: {memory: $(python3 -c "print(int(2048*$f))")M}}}
  api:
    environment: {GOMEMLIMIT: $(python3 -c "print(int(1200*$f))")MiB}
    deploy: {resources: {limits: {memory: $(python3 -c "print(int(1536*$f))")M}}}
YML
  orb -m relay-hostinger -u root bash -c "unset DOCKER_HOST DOCKER_CONTEXT; docker stop relay-local-kafka >/dev/null 2>&1; true" </dev/null
  docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml -f /tmp/relay-scale.yml up -d --force-recreate --wait postgres clickhouse redis api 2>&1 | tail -1
  orb -m relay-hostinger -u root bash -c 'nproc; free -m | head -2' </dev/null; curl -s http://127.0.0.1:8080/healthz; echo ;;
clean)
  docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml stop api 2>&1 | tail -1
  orb -m relay-hostinger -u root bash -c "unset DOCKER_HOST DOCKER_CONTEXT; docker exec -i relay-local-postgres psql -U postgres -d sms -v ON_ERROR_STOP=1" < $S/clean.sql
  CHPW=$(grep ^CLICKHOUSE_PASSWORD $L/test.env | cut -d= -f2)
  for t in messages message_events message_rollup_hourly campaign_counts message_refs; do curl -sf -u "relay:$CHPW" "http://127.0.0.1:8123/?database=sms" --data-binary "TRUNCATE TABLE IF EXISTS $t" && echo truncated $t; done
  docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml start api 2>&1 | tail -1
  # Wait until the API answers healthy: a load test started earlier fails its operator login (seen 22 Dec).
  for i in $(seq 1 60); do curl -sf --max-time 3 http://127.0.0.1:8080/healthz | grep -q '"status":"ok"' && break; sleep 2; done
  sleep 5 ;;
esac
