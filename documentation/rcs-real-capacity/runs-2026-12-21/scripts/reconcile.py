# Reconcile every message the sustained run kept: ClickHouse rows, carrier refs, wallets, ledgers, holds.
import json, glob, subprocess, urllib.request, base64, os, sys
O = '/Users/mohdsaeedafri/All-Codes/SMS-BE/documentation/rcs-real-capacity/runs-2026-12-21'
env = dict(l.strip().split('=', 1) for l in open('/Users/mohdsaeedafri/All-Codes/SMS-BE/.worktrees/rcs-merged/deploy/local/test.env') if '=' in l and not l.startswith('#'))
chpw = env['CLICKHOUSE_PASSWORD'].strip('"\'')
tenants, campaigns = [], []
for f in sorted(glob.glob(O + '/sustained-r*.json')):
    r = json.load(open(f)); tenants += r['tenants']; campaigns += [c['id'] for c in r['campaigns']]
print(f"rounds {len(glob.glob(O + '/sustained-r*.json'))}, tenants {len(tenants)} (distinct {len(set(tenants))}), campaigns {len(campaigns)}")
tl = "('" + "','".join(tenants) + "')"
def ch(q):
    req = urllib.request.Request('http://127.0.0.1:8123/?database=sms', data=q.encode())
    req.add_header('Authorization', 'Basic ' + base64.b64encode(f'relay:{chpw}'.encode()).decode())
    return urllib.request.urlopen(req, timeout=600).read().decode().strip()
def pg(q):
    return subprocess.run(['orb', '-m', 'relay-hostinger', '-u', 'root', 'bash', '-c',
        f'unset DOCKER_HOST DOCKER_CONTEXT; docker exec -i relay-local-postgres psql -U postgres -d sms -At -F "|"'],
        input=q, capture_output=True, text=True).stdout.strip()
print("== ClickHouse messages (FINAL), checked one round (10 lakh) at a time: a single 2-crore query OOM-killed ClickHouse")
print("round | rows FINAL | distinct ids | distinct carrier_ref | null carrier_ref | delivered | read_at set | sum cost_minor")
tot = [0]*7
for f in sorted(glob.glob(O + '/sustained-r*.json'), key=lambda f: int(f.rsplit('-r', 1)[1].split('.')[0])):
    rt = json.load(open(f))['tenants']; rl = "('" + "','".join(rt) + "')"
    row = ch(f"""SELECT count(), uniqExact(id), uniqExact(carrier_ref), countIf(carrier_ref IS NULL), countIf(status='delivered'),
      countIf(read_at IS NOT NULL), sum(cost_minor) FROM messages FINAL WHERE tenant_id IN {rl} FORMAT TSV""")
    print(f.split('sustained-')[1].split('.')[0], row)
    tot = [a + int(b) for a, b in zip(tot, row.split())]
print("TOTAL", *tot)
print("carrier refs unique across rounds (fake carrier ids are a global counter, so per-round uniqueness + disjoint ranges = global):")
print(ch(f"SELECT count(), uniqExact(key) FROM message_refs FORMAT TSV"))
print("raw rows (before FINAL collapses versions):", ch(f"SELECT count() FROM messages WHERE tenant_id IN {tl} FORMAT TSV"))
print("== per campaign: min/max rows, min/max distinct msisdn, campaigns with a duplicate recipient")
print(ch(f"""SELECT min(n), max(n), min(u), max(u), countIf(n != u), count() FROM
  (SELECT campaign_id, count() n, uniqExact(msisdn) u FROM messages FINAL WHERE tenant_id IN {tl} GROUP BY campaign_id) FORMAT TSV"""))
print("== statuses / error codes"); print(ch(f"SELECT status, ifNull(error_code,''), count() FROM messages FINAL WHERE tenant_id IN {tl} GROUP BY 1,2 FORMAT TSV"))
print("== message_events by to_state"); print(ch(f"SELECT to_state, count() FROM message_events WHERE tenant_id IN {tl} GROUP BY 1 ORDER BY 1 FORMAT TSV"))
print("== Postgres wallets")
q = f"""
WITH t AS (SELECT unnest(ARRAY{json.dumps(tenants).replace('"', "'")}::uuid[]) id),
l AS (SELECT tenant_id,
   sum(amount_minor) FILTER (WHERE entry_type IN ('topup','auto_recharge')) credit,
   sum(amount_minor) FILTER (WHERE entry_type='charge') charge,
   coalesce(sum(amount_minor) FILTER (WHERE entry_type='refund'),0) refund,
   coalesce(sum(amount_minor) FILTER (WHERE entry_type='adjustment'),0) adj,
   count(*) FILTER (WHERE entry_type='charge') charges, count(*) entries
  FROM wallet_ledger WHERE tenant_id IN (SELECT id FROM t) GROUP BY 1)
SELECT count(*) tenants,
  sum(l.charge - l.refund) net_charged, min(l.charge - l.refund), max(l.charge - l.refund),
  sum(l.refund) refunds, sum(l.adj) adjustments,
  count(*) FILTER (WHERE b.balance_minor <> l.credit - l.charge + l.refund) balance_mismatch,
  sum(l.entries) ledger_entries, sum(l.charges) charge_entries,
  (SELECT count(*) FROM pending_holds WHERE tenant_id IN (SELECT id FROM t)) pending_holds
FROM l JOIN wallet_balances b ON b.tenant_id = l.tenant_id AND b.currency = 'INR';"""
print("tenants|net charged|min per tenant|max per tenant|refunds|adjustments|balance!=ledger|ledger entries|charge entries|pending holds")
print(pg(q))
print("ledger entry types:", pg(f"SELECT entry_type, count(*), sum(amount_minor) FROM wallet_ledger WHERE tenant_id IN {tl} GROUP BY 1 ORDER BY 1;").replace('\n', '; '))
print("expected net charge: 1 crore x 35 paise =", 10_000_000 * 35)
