#!/usr/bin/env bash
# Capacity matrix v2 on the OrbStack twin: per shape, (1) an API step test: 10 lakh sends at 3,000, 4,000, ... a
# second until a step fails its strict checks or falls below 95% of the rate asked, and (2) many concurrent campaigns:
# 10 tenants x 2 lakh at once plus new tenants arriving every 2 minutes with 1-3 campaigns of 50,000, strict checks
# over all of them. Fake Airtel limits are set high (8 IDs x 2,000/s) so Relay, not the carrier, is the limit.
# A Mac-side sampler records the CPU of the load generator and of OrbStack, so each result says what the generator
# took from the Mac's 10 cores. Usage: matrix2.sh "2 8192" "4 8192" ...
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH" DOCKER_HOST=ssh://relay-hostinger@orb
R=/Users/mohdsaeedafri/All-Codes/SMS-BE; S=$R/documentation/rcs-real-capacity/runs-matrix-2026-12-22/scripts
O=$R/documentation/rcs-real-capacity/runs-matrix2-2026-12-22; mkdir -p $O; B=$HOME/Library/Caches/relay-loadtest; cd $R
caffeinate -dimsu -w $$ &
macsample() { # file: every 5 s, CPU% of the load generator and of OrbStack's helper processes on the Mac
  while true; do
    ts=$(date +%s); lt=$(ps -axo pcpu,comm | awk '/loadtest-airtel/ {s+=$1} END {print s+0}')
    ob=$(ps -axo pcpu,comm | awk 'tolower($0) ~ /orbstack|vmgr|com.apple.virtualization/ {s+=$1} END {print s+0}')
    echo "$ts,$lt,$ob" >> "$1"; sleep 5; done; }
vmsample_start() { orb -m relay-hostinger -u root bash -c "cat > /root/sampler.sh; chmod +x /root/sampler.sh" < $R/documentation/rcs-real-capacity/runs-2026-12-21/scripts/sampler.sh
  orb -m relay-hostinger -u root bash -c "setsid nohup /root/sampler.sh /root/stats-$1.csv </dev/null >/dev/null 2>&1 & echo \$! > /root/sampler.pid" </dev/null; }
vmsample_stop() { orb -m relay-hostinger -u root bash -c 'kill $(cat /root/sampler.pid)' </dev/null; orb -m relay-hostinger -u root cat /root/stats-$1.csv > $O/$1-vmstats.csv </dev/null; }
for shape in "$@"; do
  set -- $shape; C=$1; M=$2; n=c${C}m$M
  echo "== $n $(date)" >> $O/wall.txt
  $S/stack.sh shape $C $M >> $O/$n-stack.log 2>&1
  $S/stack.sh clean >> $O/$n-stack.log 2>&1
  vmsample_start $n; macsample $O/$n-mac.csv & MS=$!
  for rate in 3000 4000 5000 6000 7000 8000 10000; do
    sleep 15; echo "$n api $rate start $(date +%s)" >> $O/wall.txt
    LOADTEST_RCS_TPS=2000 $B/loadtest-airtel --channel rcs --rcs-vendor airtel --accounts 8 --airtel-tps 2000 --tenants 8 --n 1 \
      --api-sends 1000000 --api-rate $rate --api-concurrency 1024 --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 \
      --rcs-resp-delay 80ms --dlr-delay 5s --timeout 30m --smsc-host host.orb.internal --out $O/$n-api-$rate.json > $O/$n-api-$rate.log 2>&1
    got=$(grep -o "API sends: 1000000 in [0-9.]*s ([0-9]*/s" $O/$n-api-$rate.log | grep -o "([0-9]*" | tr -d '(')
    ok=$(grep -q '=> ALL PASS' $O/$n-api-$rate.log && echo ALLPASS || echo NOTALLPASS)
    echo "$n api $rate end $(date +%s) got ${got:-0}/s $ok" >> $O/wall.txt
    [ "$ok" = ALLPASS ] || break
    [ "${got:-0}" -ge $((rate * 95 / 100)) ] || break
  done
  sleep 15; echo "$n campaigns start $(date +%s)" >> $O/wall.txt
  LOADTEST_RCS_TPS=2000 $B/loadtest-airtel --channel rcs --rcs-vendor airtel --scenario --accounts 8 --airtel-tps 2000 \
    --big-tenants 10 --big-n 200000 --arrive-every 2m --arrive-until 10m --arrive-n 50000 --arrive-pattern 2,1,3 \
    --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 --rcs-resp-delay 80ms --dlr-delay 5s --sample-every 10 --timeout 60m \
    --smsc-host host.orb.internal --out $O/$n-campaigns.json --timeline $O/$n-campaigns-timeline.csv > $O/$n-campaigns.log 2>&1
  echo "$n campaigns end $(date +%s) $(grep -q '=> ALL PASS' $O/$n-campaigns.log && echo ALLPASS || echo NOTALLPASS)" >> $O/wall.txt
  kill $MS 2>/dev/null; vmsample_stop $n
  $S/stack.sh clean >> $O/$n-stack.log 2>&1
done
$S/stack.sh shape 2 8192 >> $O/restore.log 2>&1
echo "done $(date)" >> $O/wall.txt
