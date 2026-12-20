#!/usr/bin/env bash
# usage: run.sh <name> <loadtest args...>   (RCS against the Debian twin; samples resources inside the box)
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH"; export DOCKER_HOST=ssh://relay-hostinger@orb
T=/private/tmp/claude-501/s/226791968109/scratchpad/twin; OUT=/Users/mohdsaeedafri/All-Codes/SMS-BE/documentation/rcs-real-capacity/runs
mkdir -p $OUT; name=$1; shift
cd /Users/mohdsaeedafri/All-Codes/SMS-BE/.worktrees/rcs-merged
[ -x $T/loadtest ] || go build -o $T/loadtest ./cmd/loadtest
orb -m relay-hostinger -u root bash -c "cat > /root/sampler.sh" < $T/sampler.sh
orb -m relay-hostinger -u root bash -c "chmod +x /root/sampler.sh; setsid nohup /root/sampler.sh /root/stats-$name.csv </dev/null >/dev/null 2>&1 & echo \$! > /root/sampler.pid"
$T/loadtest --channel rcs --smsc-host host.orb.internal --out $OUT/$name.json "$@" > $OUT/$name.log 2>&1; rc=$?
orb -m relay-hostinger -u root bash -c 'kill $(cat /root/sampler.pid)'
orb -m relay-hostinger -u root cat /root/stats-$name.csv > $OUT/$name-stats.csv
echo "exit $rc"; grep -E "^RCS N=|^carrier requests|^webhooks map|^wallet|^outcomes|^errors:|cpu avg|^clickhouse: |^postgres: " $OUT/$name.log | cut -c1-260
python3 - "$OUT/$name-stats.csv" <<'PY'
import sys, collections, re
rows = [l.strip().split(',') for l in open(sys.argv[1]) if l.count(',') >= 3]
cpu = collections.defaultdict(list); mem = collections.defaultdict(list)
def mib(v):
    m = re.match(r'([\d.]+)\s*([KMG]i?B)', v); 
    if not m: return 0
    x, u = float(m.group(1)), m.group(2)
    return x * {'KiB':1/1024,'KB':1/1024,'MiB':1,'MB':1,'GiB':1024,'GB':1024}.get(u,1)
for r in rows:
    name = r[1].replace('relay-local-', '')
    try: c = float(r[2].rstrip('%'))
    except ValueError: continue
    cpu[name].append(c); mem[name].append(mib(r[3].split('/')[0].strip()))
busy = [c for c in cpu['box']]
active = [i for i, c in enumerate(busy) if c > 15] or range(len(busy))
print(f"{'component':<12}{'cpu avg (cores, while busy)':>30}{'cpu peak':>10}{'mem peak MiB':>14}")
for k in ['box', 'api', 'clickhouse', 'postgres', 'kafka', 'redis']:
    if k not in cpu: continue
    vals = cpu[k]; sel = [vals[i] for i in active if i < len(vals)] or vals
    scale = 1 if k == 'box' else 1
    avg = sum(sel)/len(sel)/ (50 if k=='box' else 100); peak = max(vals)/(50 if k=='box' else 100)
    print(f"{k:<12}{avg:>30.2f}{peak:>10.2f}{max(mem[k]):>14.0f}")
print("(box = whole Debian VM, 2 vCPU: 1.00 = one full core; containers: docker stats, 1.00 = one core)")
PY
