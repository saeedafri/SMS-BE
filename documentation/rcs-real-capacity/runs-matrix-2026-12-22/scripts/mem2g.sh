#!/usr/bin/env bash
# The 2 GB profile on the twin (memory-analysis: env/compose/config only, no code change): VM 2 vCPU / 2 GB, the
# overrides in deploy/local/mem2g.yml + clickhouse-2g.xml + api-2g.env. Runs 10 lakh, then 1 crore, then many
# campaigns, through the fake Airtel, strict checks; records OOM kills, swap and memory per container.
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH" DOCKER_HOST=ssh://relay-hostinger@orb
R=/Users/mohdsaeedafri/All-Codes/SMS-BE; S=$R/documentation/rcs-real-capacity/runs-matrix-2026-12-22/scripts
O=$R/documentation/rcs-real-capacity/runs-mem2g-2026-12-22; mkdir -p $O; B=$HOME/Library/Caches/relay-loadtest; L=deploy/local; cd $R
caffeinate -dimsu -w $$ &
vm() { orb -m relay-hostinger -u root bash -c "unset DOCKER_HOST DOCKER_CONTEXT; $1" </dev/null; }
orbctl config set cpu 2 >/dev/null; orbctl config set memory_mib 2048 >/dev/null; orbctl stop >/dev/null 2>&1; sleep 5; orbctl start >/dev/null 2>&1; sleep 20
vm "docker stop relay-local-api relay-local-clickhouse relay-local-postgres relay-local-redis relay-local-kafka >/dev/null 2>&1; sleep 3; free -m; cat /proc/meminfo | head -20" > $O/baseline-no-containers.txt
docker compose --env-file "$L/.env" -f deploy/docker-compose.yml -f deploy/docker-compose.local.yml -f $L/mem2g.yml up -d --force-recreate --wait postgres clickhouse redis api > $O/stack.log 2>&1
vm "docker logs relay-local-clickhouse 2>&1 | grep -i -c BAD_ARGUMENTS; free -m" >> $O/stack.log
curl -s http://127.0.0.1:8080/healthz >> $O/stack.log; echo >> $O/stack.log
$S/stack.sh clean >> $O/stack.log 2>&1
orb -m relay-hostinger -u root bash -c "cat > /root/sampler.sh; chmod +x /root/sampler.sh" < $R/documentation/rcs-real-capacity/runs-2026-12-21/scripts/sampler.sh
orb -m relay-hostinger -u root bash -c "setsid nohup /root/sampler.sh /root/stats-mem2g.csv </dev/null >/dev/null 2>&1 & echo \$! > /root/sampler.pid" </dev/null
( while true; do echo "$(date +%s) $(vm 'free -m | awk "/Mem|Swap/ {printf \"%s used=%s \", \$1, \$3}"; for c in relay-local-api relay-local-clickhouse relay-local-postgres relay-local-redis; do printf "%s oom=%s restarts=%s " $c $(docker inspect -f "{{.State.OOMKilled}}" $c) $(docker inspect -f "{{.RestartCount}}" $c); done')" >> $O/memwatch.txt; sleep 15; done ) & MW=$!
run() { echo "$1 start $(date +%s)" >> $O/wall.txt; shift; n=$1; shift
  "$@" > $O/$n.log 2>&1; echo "$n end $(date +%s) $(grep -q '=> ALL PASS' $O/$n.log && echo ALLPASS || echo NOTALLPASS)" >> $O/wall.txt; }
run "10 lakh" api-10l env LOADTEST_RCS_TPS=400 $B/loadtest-airtel --channel rcs --rcs-vendor airtel --accounts 8 --airtel-tps 400 --tenants 8 --n 1 --api-sends 1000000 --api-rate 2500 --api-concurrency 1024 --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 --rcs-resp-delay 80ms --dlr-delay 5s --timeout 1h --smsc-host host.orb.internal --out $O/api-10l.json
run "1 crore" api-1cr env LOADTEST_RCS_TPS=400 $B/loadtest-airtel --channel rcs --rcs-vendor airtel --accounts 8 --airtel-tps 400 --tenants 8 --n 1 --api-sends 10000000 --api-rate 2500 --api-concurrency 1024 --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 --rcs-resp-delay 80ms --dlr-delay 5s --timeout 3h --smsc-host host.orb.internal --out $O/api-1cr.json
run "campaigns" campaigns env LOADTEST_RCS_TPS=2000 $B/loadtest-airtel --channel rcs --rcs-vendor airtel --scenario --accounts 8 --airtel-tps 2000 --big-tenants 10 --big-n 100000 --arrive-every 2m --arrive-until 6m --arrive-n 50000 --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 --rcs-resp-delay 80ms --dlr-delay 5s --sample-every 10 --timeout 60m --smsc-host host.orb.internal --out $O/campaigns.json
kill $MW; orb -m relay-hostinger -u root bash -c 'kill $(cat /root/sampler.pid)' </dev/null; orb -m relay-hostinger -u root cat /root/stats-mem2g.csv > $O/stats.csv </dev/null
$S/stack.sh clean >> $O/stack.log 2>&1
$S/stack.sh shape 2 8192 >> $O/restore.log 2>&1
echo "done $(date)" >> $O/wall.txt
