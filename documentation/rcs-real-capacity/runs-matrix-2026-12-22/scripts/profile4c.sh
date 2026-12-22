#!/usr/bin/env bash
# Why 4 cores scale poorly: a profiled API run on the FIXED build at 4 vCPU / 16 GB, asked 4,000/s, 20 lakh sends.
# At 120 s and 300 s: 30 s CPU profile, mutex and block profiles, a goroutine dump, a 5 s execution trace, and
# `top` per process inside the VM. Container CPU every 2 s from the in-VM sampler.
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH" DOCKER_HOST=ssh://relay-hostinger@orb
R=/Users/mohdsaeedafri/All-Codes/SMS-BE; S=$R/documentation/rcs-real-capacity/runs-matrix-2026-12-22/scripts
O=$R/documentation/rcs-real-capacity/runs-profile-2026-12-22; mkdir -p $O/prof; B=$HOME/Library/Caches/relay-loadtest; cd $R
caffeinate -dimsu -w $$ &
$S/stack.sh shape 4 16384 > $O/stack.log 2>&1; $S/stack.sh clean >> $O/stack.log 2>&1
orb -m relay-hostinger -u root bash -c "cat > /root/sampler.sh; chmod +x /root/sampler.sh" < $R/documentation/rcs-real-capacity/runs-2026-12-21/scripts/sampler.sh
orb -m relay-hostinger -u root bash -c "setsid nohup /root/sampler.sh /root/stats-prof.csv </dev/null >/dev/null 2>&1 & echo \$! > /root/sampler.pid" </dev/null
grab() { local t=$1; sleep $t
  curl -s -o $O/prof/cpu-at$t.pb.gz "http://127.0.0.1:6060/debug/pprof/profile?seconds=30" &
  curl -s -o $O/prof/mutex-at$t.pb.gz "http://127.0.0.1:6060/debug/pprof/mutex?seconds=30" &
  curl -s -o $O/prof/block-at$t.pb.gz "http://127.0.0.1:6060/debug/pprof/block?seconds=30" &
  curl -s -o $O/prof/goroutine-at$t.txt "http://127.0.0.1:6060/debug/pprof/goroutine?debug=2"
  curl -s -o $O/prof/trace-at$t.out "http://127.0.0.1:6060/debug/pprof/trace?seconds=5"
  orb -m relay-hostinger -u root bash -c 'top -b -n 1 -o %CPU | head -25' </dev/null > $O/prof/top-at$t.txt
  wait; }
( grab 120 ) & G1=$!; ( grab 300 ) & G2=$!
echo "start $(date +%s)" >> $O/wall.txt
LOADTEST_RCS_TPS=2000 $B/loadtest-airtel --channel rcs --rcs-vendor airtel --accounts 8 --airtel-tps 2000 --tenants 8 --n 1 \
  --api-sends 2000000 --api-rate 4000 --api-concurrency 1024 --read-pct 30 --dlr-fail-pct 0.5 --rcs-fail-pct 0.2 \
  --rcs-resp-delay 80ms --dlr-delay 5s --timeout 40m --smsc-host host.orb.internal --out $O/api-4000.json > $O/api-4000.log 2>&1
echo "end $(date +%s) $(grep -q '=> ALL PASS' $O/api-4000.log && echo ALLPASS || echo NOTALLPASS)" >> $O/wall.txt
wait $G1 $G2 2>/dev/null
orb -m relay-hostinger -u root bash -c 'kill $(cat /root/sampler.pid)' </dev/null; orb -m relay-hostinger -u root cat /root/stats-prof.csv > $O/stats.csv </dev/null
$S/stack.sh shape 2 8192 >> $O/restore.log 2>&1; $S/stack.sh clean >> $O/restore.log 2>&1
echo "done $(date)" >> $O/wall.txt
