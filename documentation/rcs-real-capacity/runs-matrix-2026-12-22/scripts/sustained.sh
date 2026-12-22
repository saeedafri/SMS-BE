#!/usr/bin/env bash
# Sustained 1-crore RCS runs through POST /v1/messages at the rates a launch window needs, within what the Mac's
# load generator can drive honestly (~4,000/s). Strict checks at the end of each.
#   2 vCPU / 8 GB  : asked 3,000/s, fake Airtel 8 IDs x 400/s (an 11-hour window needs 2,525/s)
#   4 vCPU / 16 GB : asked 4,000/s, fake Airtel 8 IDs x 520/s
# Ends with the VM back at 2 vCPU / 8 GB, production's shape.
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH" DOCKER_HOST=ssh://relay-hostinger@orb
R=/Users/mohdsaeedafri/All-Codes/SMS-BE; S=$R/documentation/rcs-real-capacity/runs-matrix-2026-12-22/scripts
O=$R/documentation/rcs-real-capacity/runs-sustained-2026-12-22; mkdir -p $O; B=$HOME/Library/Caches/relay-loadtest; cd $R
caffeinate -dimsu -w $$ &
run() { # name cpus mem rate tps
  local n=$1 C=$2 M=$3 rate=$4 tps=$5
  echo "== $n shape $(date)" >> $O/wall.txt
  $S/stack.sh shape $C $M >> $O/$n-stack.log 2>&1
  $S/stack.sh clean >> $O/$n-stack.log 2>&1
  orb -m relay-hostinger -u root bash -c "cat > /root/sampler.sh; chmod +x /root/sampler.sh" < $R/documentation/rcs-real-capacity/runs-2026-12-21/scripts/sampler.sh
  orb -m relay-hostinger -u root bash -c "setsid nohup /root/sampler.sh /root/stats-$n.csv </dev/null >/dev/null 2>&1 & echo \$! > /root/sampler.pid" </dev/null
  sleep 20; echo "$n start $(date +%s)" >> $O/wall.txt
  LOADTEST_RCS_TPS=$tps $B/loadtest-airtel --channel rcs --rcs-vendor airtel --accounts 8 --airtel-tps $tps --tenants 8 --n 1 \
    --api-sends 10000000 --api-rate $rate --api-concurrency 1024 --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 \
    --rcs-resp-delay 80ms --dlr-delay 5s --timeout 3h --smsc-host host.orb.internal --out $O/$n.json > $O/$n.log 2>&1
  echo "$n end $(date +%s) exit $? $(grep -q '=> ALL PASS' $O/$n.log && echo ALLPASS || echo NOTALLPASS)" >> $O/wall.txt
  orb -m relay-hostinger -u root bash -c 'kill $(cat /root/sampler.pid)' </dev/null
  orb -m relay-hostinger -u root cat /root/stats-$n.csv > $O/$n-stats.csv </dev/null
}
run c2m8-3000 2 8192 3000 400
run c4m16-4000 4 16384 4000 520
$S/stack.sh shape 2 8192 >> $O/restore.log 2>&1; $S/stack.sh clean >> $O/restore.log 2>&1
echo "done $(date)" >> $O/wall.txt
