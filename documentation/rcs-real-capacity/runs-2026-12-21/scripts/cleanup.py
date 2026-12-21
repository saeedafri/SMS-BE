# Remove every tenant the --keep sustained rounds left (ids from the round JSONs), then empty the ClickHouse message tables,
# exactly what the loadtest's own dropAll does per run, done once for all rounds.
import json, glob, subprocess, urllib.request, base64
O = '/Users/mohdsaeedafri/All-Codes/SMS-BE/documentation/rcs-real-capacity/runs-2026-12-21'
env = dict(l.strip().split('=', 1) for l in open('/Users/mohdsaeedafri/All-Codes/SMS-BE/.worktrees/rcs-merged/deploy/local/test.env') if '=' in l and not l.startswith('#'))
chpw = env['CLICKHOUSE_PASSWORD'].strip('"\'')
tenants = []
for f in glob.glob(O + '/sustained-r*.json'):
    tenants += json.load(open(f))['tenants']
print('tenants to drop', len(tenants))
ids = "'" + "','".join(tenants) + "'"
sql = f"""\\timing on
BEGIN;
CREATE TEMP TABLE lt_emails AS SELECT u.email FROM users u JOIN tenant_users m ON m.user_id = u.id WHERE m.tenant_id IN ({ids}) AND u.email LIKE 'loadtest-%@relay.test';
ALTER TABLE wallet_ledger DISABLE TRIGGER wallet_ledger_append_only;
DELETE FROM tenants WHERE id IN ({ids});
ALTER TABLE wallet_ledger ENABLE TRIGGER wallet_ledger_append_only;
DELETE FROM users WHERE email IN (SELECT email FROM lt_emails);
COMMIT;
VACUUM FULL contacts, contact_list_members;
SELECT count(*) AS tenants_left FROM tenants; SELECT count(*) AS contacts_left FROM contacts; SELECT pg_size_pretty(pg_database_size('sms'));
"""
r = subprocess.run(['orb', '-m', 'relay-hostinger', '-u', 'root', 'bash', '-c',
    'unset DOCKER_HOST DOCKER_CONTEXT; docker exec -i relay-local-postgres psql -U postgres -d sms -v ON_ERROR_STOP=1'],
    input=sql, capture_output=True, text=True)
print(r.stdout[-2000:], r.stderr[-2000:])
for t in ["messages", "message_events", "message_rollup_hourly", "campaign_counts", "message_refs"]:
    req = urllib.request.Request('http://127.0.0.1:8123/?database=sms', data=f'TRUNCATE TABLE IF EXISTS {t}'.encode())
    req.add_header('Authorization', 'Basic ' + base64.b64encode(f'relay:{chpw}'.encode()).decode())
    urllib.request.urlopen(req, timeout=600).read(); print('truncated', t)
