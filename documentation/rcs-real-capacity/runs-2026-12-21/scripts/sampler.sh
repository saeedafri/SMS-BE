#!/bin/bash
# runs INSIDE the Debian twin: every 2 s, box CPU busy % (/proc/stat), used RAM, root-disk used MiB, plus per-container docker stats
unset DOCKER_HOST DOCKER_CONTEXT
out=$1; : > "$out"
read -r _ u n s i w x y z _ < /proc/stat; prev_total=$((u+n+s+i+w+x+y+z)); prev_idle=$((i+w))
while true; do
  sleep 2
  read -r _ u n s i w x y z _ < /proc/stat; total=$((u+n+s+i+w+x+y+z)); idle=$((i+w))
  busy=$(( 100 * ( (total-prev_total) - (idle-prev_idle) ) / (total-prev_total) )); prev_total=$total; prev_idle=$idle
  ts=$(date +%s)
  echo "$ts,box,${busy}%,$(free -m | awk '/Mem/{print $3"MiB"}'),$(df -m / | awk 'NR==2{print $3}')" >> "$out"
  docker stats --no-stream --format "$ts,{{.Name}},{{.CPUPerc}},{{.MemUsage}}" < /dev/null 2>/dev/null | grep -v ",--," >> "$out"
done
