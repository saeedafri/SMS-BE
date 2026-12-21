#!/usr/bin/env bash
# 10 crore RCS through POST /v1/messages and the fake Airtel IQ, on the local twin in production's shape (no Kafka):
# 10 back-to-back runs of 1 crore (the harness keeps per-send records in memory), all data kept so the stores grow
# to 10 crore. 8 Airtel customer IDs, Relay paced at 316/s each, the fake refusing above 316/s per ID (Kong-style
# 1-second window), API asked for 2,500/s. Stop after the current crore: touch $A/STOP10CR
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$PATH" DOCKER_HOST=ssh://relay-hostinger@orb
A=/private/tmp/claude-501/s/297818534648/scratchpad/ab; R=/Users/mohdsaeedafri/All-Codes/SMS-BE
O=$R/documentation/rcs-real-capacity/runs-airtel-2026-12-21; cd $R
caffeinate -dimsu -w $$ &
orb -m relay-hostinger -u root bash -c "cat > /root/sampler-airtel.sh; chmod +x /root/sampler-airtel.sh" < /private/tmp/claude-501/s/569880839256/scratchpad/twin/sampler.sh
orb -m relay-hostinger -u root bash -c "setsid nohup /root/sampler-airtel.sh /root/stats-airtel10cr.csv </dev/null >/dev/null 2>&1 & echo \$! > /root/sampler-airtel.pid" < /dev/null
echo "start $(date) epoch $(date +%s)" > $O/10cr-wall.txt
for i in $(seq -w 1 10); do
  [ -e $A/STOP10CR ] && { echo "stopped before crore $i $(date)" >> $O/10cr-wall.txt; break; }
  echo "crore $i start $(date +%s)" >> $O/10cr-wall.txt
  LOADTEST_RCS_TPS=316 $A/loadtest-airtel --channel rcs --rcs-vendor airtel --accounts 8 --airtel-tps 316 \
    --tenants 4 --n 1 --api-sends 10000000 --api-rate 2500 --api-concurrency 1024 --read-pct 30 --dlr-fail-pct 0.5 \
    --rcs-fail-pct 0.2 --rcs-resp-delay 80ms --dlr-delay 5s --keep --timeout 3h --smsc-host host.orb.internal \
    --out $O/10cr-api-$i.json > $O/10cr-api-$i.log 2>&1
  rc=$?; echo "crore $i end $(date +%s) exit $rc" >> $O/10cr-wall.txt
  grep -q "=> ALL PASS" $O/10cr-api-$i.log || echo "crore $i STRICT CHECKS DID NOT ALL PASS" >> $O/10cr-wall.txt
done
orb -m relay-hostinger -u root bash -c 'kill $(cat /root/sampler-airtel.pid)' < /dev/null
orb -m relay-hostinger -u root cat /root/stats-airtel10cr.csv > $O/10cr-stats.csv < /dev/null
echo "end $(date) epoch $(date +%s)" >> $O/10cr-wall.txt
