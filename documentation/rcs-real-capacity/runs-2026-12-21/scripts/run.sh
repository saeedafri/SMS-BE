#!/usr/bin/env bash
# usage: run.sh <name> <loadtest args...>   RCS against the Debian twin; samples resources inside the box; volume sizes before/after
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH"; export DOCKER_HOST=ssh://relay-hostinger@orb
T=/private/tmp/claude-501/s/569880839256/scratchpad/twin; OUT=/Users/mohdsaeedafri/All-Codes/SMS-BE/documentation/rcs-real-capacity/runs-2026-12-21
mkdir -p $OUT; name=$1; shift
cd /Users/mohdsaeedafri/All-Codes/SMS-BE/.worktrees/rcs-merged
for f in sampler.sh volsizes.sh; do orb -m relay-hostinger -u root bash -c "cat > /root/$f; chmod +x /root/$f" < $T/$f; done
orb -m relay-hostinger -u root /root/volsizes.sh > $OUT/$name-vol-before.txt < /dev/null
orb -m relay-hostinger -u root bash -c "setsid nohup /root/sampler.sh /root/stats-$name.csv </dev/null >/dev/null 2>&1 & echo \$! > /root/sampler.pid" < /dev/null
$T/loadtest --channel rcs --smsc-host host.orb.internal --out $OUT/$name.json "$@" > $OUT/$name.log 2>&1; rc=$?
orb -m relay-hostinger -u root bash -c 'kill $(cat /root/sampler.pid)' < /dev/null
orb -m relay-hostinger -u root cat /root/stats-$name.csv > $OUT/$name-stats.csv < /dev/null
orb -m relay-hostinger -u root /root/volsizes.sh > $OUT/$name-vol-after.txt < /dev/null
echo "exit $rc"; grep -E "^RCS N=|^carrier requests|^webhooks map|^pacing|^carrier map|^wallet|^outcomes|^errors:|^api errors|^clickhouse: |^postgres: " $OUT/$name.log | cut -c1-400
python3 $T/stats.py $OUT/$name-stats.csv
