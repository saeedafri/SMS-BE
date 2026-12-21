#!/usr/bin/env bash
# 10 rounds x (10 campaigns x 1 lakh) = 1 crore RCS messages, back to back, each fully settled.
T=/private/tmp/claude-501/s/226791968109/scratchpad/twin; O=/Users/mohdsaeedafri/All-Codes/SMS-BE/documentation/rcs-real-capacity/runs
start=$(date +%s); echo "start $(date)" > $O/sustained-summary.txt
for r in $(seq 1 10); do
  s=$(date +%s)
  $T/run.sh sustained-r$r --n 100000 --tenants 10 --rcs-resp-delay 50ms --dlr-delay 2s --read-pct 100 --webhook-concurrency 512 --timeout 60m > $O/sustained-r$r.summary 2>&1
  e=$(date +%s)
  echo "round $r: $(grep -E '^RCS N=' $O/sustained-r$r.log | sed 's/.*launch/launch/') | round wall incl. setup $((e-s))s | $(grep -E '^wallet' $O/sustained-r$r.log) | $(grep -E '^outcomes' $O/sustained-r$r.log) | errors $(grep -E '^errors:' $O/sustained-r$r.log)" >> $O/sustained-summary.txt
done
end=$(date +%s); echo "TOTAL 1 crore in $((end-start))s wall clock incl. all setup = $(( 10000000 / (end-start) )) msg/s end-to-end" >> $O/sustained-summary.txt
