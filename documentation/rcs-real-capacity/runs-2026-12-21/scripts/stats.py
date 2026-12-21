import sys, collections, re
rows = [l.strip().split(',') for l in open(sys.argv[1]) if l.count(',') >= 3]
cpu = collections.defaultdict(list); mem = collections.defaultdict(list); disk = []
def mib(v):
    m = re.match(r'([\d.]+)\s*([KMG]i?B)', v)
    if not m: return 0
    x, u = float(m.group(1)), m.group(2)
    return x * {'KiB':1/1024,'KB':1/1024,'MiB':1,'MB':1,'GiB':1024,'GB':1024}.get(u,1)
for r in rows:
    name = r[1].replace('relay-local-', '')
    try: c = float(r[2].rstrip('%'))
    except ValueError: continue
    cpu[name].append(c); mem[name].append(mib(r[3].split('/')[0].strip()))
    if name == 'box' and len(r) > 4: disk.append(int(r[4]))
busy = cpu['box']; active = [i for i, c in enumerate(busy) if c > 15] or list(range(len(busy)))
def pct(v, q):
    v = sorted(v); return v[min(len(v)-1, int(q*len(v)))]
print(f"samples {len(busy)} (busy {len(active)})")
print(f"{'component':<12}{'cpu avg busy':>14}{'p95':>7}{'peak':>7}{'mem avg MiB':>13}{'mem peak MiB':>14}")
for k in ['box', 'api', 'clickhouse', 'postgres', 'kafka', 'redis']:
    if k not in cpu: continue
    div = 50 if k == 'box' else 100
    vals = cpu[k]; sel = [vals[i] for i in active if i < len(vals)] or vals
    ms = [mem[k][i] for i in active if i < len(mem[k])] or mem[k]
    print(f"{k:<12}{sum(sel)/len(sel)/div:>14.2f}{pct(sel,.95)/div:>7.2f}{max(vals)/div:>7.2f}{sum(ms)/len(ms):>13.0f}{max(mem[k]):>14.0f}")
if disk: print(f"root disk used MiB: start {disk[0]} end {disk[-1]} peak {max(disk)}")
print("(cores: 1.00 = one full core; box = whole 2-vCPU VM)")
