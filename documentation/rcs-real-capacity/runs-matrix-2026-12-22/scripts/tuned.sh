#!/usr/bin/env bash
# Config-only bottleneck fix on 2 vCPU / 8 GB: ClickHouse's own logging and query profiler off
# (deploy/local/clickhouse-tuned.xml). Same API step test as matrix2 (10 lakh at 3,000, 4,000, ... /s), so the gain is
# the difference from matrix2's c2m8192 steps. The 4,000/s step captures API CPU profiles (none existed for the API path).
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH" DOCKER_HOST=ssh://relay-hostinger@orb
R=/Users/mohdsaeedafri/All-Codes/SMS-BE; S=$R/documentation/rcs-real-capacity/runs-matrix-2026-12-22/scripts
O=$R/documentation/rcs-real-capacity/runs-tuned-2026-12-22; mkdir -p $O; B=$HOME/Library/Caches/relay-loadtest; L=deploy/local; cd $R
caffeinate -dimsu -w $$ &
$S/stack.sh shape 2 8192 > $O/stack.log 2>&1
docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml -f $L/tuned.yml up -d --force-recreate --wait clickhouse api >> $O/stack.log 2>&1
$S/stack.sh clean >> $O/stack.log 2>&1
orb -m relay-hostinger -u root bash -c "cat > /root/sampler.sh; chmod +x /root/sampler.sh" < $R/documentation/rcs-real-capacity/runs-2026-12-21/scripts/sampler.sh
orb -m relay-hostinger -u root bash -c "setsid nohup /root/sampler.sh /root/stats-tuned.csv </dev/null >/dev/null 2>&1 & echo \$! > /root/sampler.pid" </dev/null
for rate in 3000 4000 5000 6000 7000 8000; do
  sleep 15; echo "api $rate start $(date +%s)" >> $O/wall.txt
  prof=""; [ $rate = 4000 ] && prof="--profile-at 60s,180s --profile-cpu 30s --profile-dir $O/profiles"
  LOADTEST_RCS_TPS=2000 $B/loadtest-airtel --channel rcs --rcs-vendor airtel --accounts 8 --airtel-tps 2000 --tenants 8 --n 1 \
    --api-sends 1000000 --api-rate $rate --api-concurrency 1024 --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 \
    --rcs-resp-delay 80ms --dlr-delay 5s --timeout 30m --smsc-host host.orb.internal $prof --out $O/api-$rate.json > $O/api-$rate.log 2>&1
  got=$(grep -o "API sends: 1000000 in [0-9.]*s ([0-9]*/s" $O/api-$rate.log | grep -o "([0-9]*" | tr -d '(')
  ok=$(grep -q '=> ALL PASS' $O/api-$rate.log && echo ALLPASS || echo NOTALLPASS)
  echo "api $rate end $(date +%s) got ${got:-0}/s $ok" >> $O/wall.txt
  [ "$ok" = ALLPASS ] || break; [ "${got:-0}" -ge $((rate * 95 / 100)) ] || break
done
orb -m relay-hostinger -u root bash -c 'kill $(cat /root/sampler.pid)' </dev/null; orb -m relay-hostinger -u root cat /root/stats-tuned.csv > $O/stats.csv </dev/null
$S/stack.sh shape 2 8192 >> $O/restore.log 2>&1; $S/stack.sh clean >> $O/restore.log 2>&1
echo "done $(date)" >> $O/wall.txt
