import json, subprocess, sys, collections
O='/Users/mohdsaeedafri/All-Codes/SMS-BE/documentation/rcs-real-capacity/runs-ab-2026-12-21'
wall=[l.split() for l in open(O+'/wall.txt')]
runs={}
for w in wall:
    if w[0]=='start': runs[w[3]]={'v':w[2],'start':int(w[1])}
    elif w[0]=='end': runs[w[3]]['end']=int(w[1])
csv=subprocess.run(['orb','-m','relay-hostinger','-u','root','cat','/root/stats-tencrore.csv'],capture_output=True,text=True).stdout.splitlines()
def mib(s):
    s=s.split('/')[0].strip()
    for u,f in (('GiB',1024),('MiB',1),('KiB',1/1024),('B',1/1048576)):
        if s.endswith(u): return float(s[:-len(u)])*f
    return 0
rows=[]
print('| Run | Variant | Wall s | Sends/s | Settled/s | Webhooks/s | API cores | CH cores | PG cores | Redis cores | Kafka cores | Box busy % | Box RAM MiB | API MiB | CH MiB | Kafka MiB |')
print('|'+'---|'*16)
for label,r in runs.items():
    if 'end' not in r: continue
    d=json.load(open(f'{O}/{label}.json'))
    c=d.get('containers',{})
    g=lambda n,k: c.get('relay-local-'+n,{}).get(k,0)
    box=[];boxram=[];k=[];kmem=[]
    for l in csv:
        p=l.split(',')
        try: ts=int(p[0])
        except: continue
        if not (r['start']+30<=ts<=r['end']): continue
        if p[1]=='box': box.append(float(p[2].rstrip('%'))); boxram.append(float(p[3].rstrip('MiB')))
        elif p[1]=='relay-local-kafka': k.append(float(p[2].rstrip('%'))); kmem.append(mib(p[3]))
    av=lambda v: sum(v)/len(v) if v else 0
    print(f"| {label} | {r['v']} | {d['wallSeconds']:.0f} | {d['submitPerSecond']:,.0f} | {d['settlePerSecond']:,.0f} | {d['webhooks']['perSecond']:,.0f} | {g('api','cpuAvgPct')/100:.2f} | {g('clickhouse','cpuAvgPct')/100:.2f} | {g('postgres','cpuAvgPct')/100:.2f} | {g('redis','cpuAvgPct')/100:.2f} | {av(k)/100:.2f} | {av(box):.0f} | {av(boxram):,.0f} | {g('api','memAvgMiB'):.0f} | {g('clickhouse','memAvgMiB'):.0f} | {av(kmem):.0f} |")
