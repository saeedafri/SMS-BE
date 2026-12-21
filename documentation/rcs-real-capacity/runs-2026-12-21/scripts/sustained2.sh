#!/usr/bin/env bash
# 10 rounds x (10 campaigns x 1 lakh) = 1 crore RCS messages, back to back, each fully settled.
# --keep: every round's tenants, contacts, messages and Kafka records STAY, so the warehouse grows to 1 crore
# (unlike the 21 Dec run, which emptied ClickHouse after each round).
T=/private/tmp/claude-501/s/569880839256/scratchpad/twin; O=/Users/mohdsaeedafri/All-Codes/SMS-BE/documentation/rcs-real-capacity/runs-2026-12-21
export PATH="$HOME/.orbstack/bin:$PATH"
orb -m relay-hostinger -u root /root/volsizes.sh > $O/sustained-vol-start-${1:-1}.txt < /dev/null
start=$(date +%s); echo "start $(date) epoch $start" > $O/${3:-sustained-summary.txt}
for r in $(seq ${1:-1} ${2:-10}); do
  s=$(date +%s)
  $T/run.sh sustained-r$r --keep --n 100000 --tenants 10 --rcs-resp-delay 50ms --dlr-delay 2s --read-pct 100 --webhook-concurrency 512 --timeout 60m > $O/sustained-r$r.summary 2>&1
  e=$(date +%s)
  echo "round $r: $(grep -E '^RCS N=' $O/sustained-r$r.log | sed 's/.*launch/launch/') | round wall incl. setup $((e-s))s | $(grep -E '^wallet' $O/sustained-r$r.log) | $(grep -E '^outcomes' $O/sustained-r$r.log) | carrier $(grep -oE 'requests:[0-9]+' $O/sustained-r$r.log | head -1) | errors $(grep -E '^errors:' $O/sustained-r$r.log)" >> $O/${3:-sustained-summary.txt}
  if [ -f $T/STOP ]; then echo "stopped after round $r by STOP file" >> $O/${3:-sustained-summary.txt}; break; fi
done
end=$(date +%s); echo "end $(date) epoch $end; TOTAL $((end-start))s wall clock incl. all setup = $(( (r - ${1:-1} + 1) * 1000000 / (end-start) )) msg/s end-to-end over $r rounds" >> $O/${3:-sustained-summary.txt}
orb -m relay-hostinger -u root /root/volsizes.sh > $O/sustained-vol-end-${2:-10}.txt < /dev/null
