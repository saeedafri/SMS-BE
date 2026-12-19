#!/usr/bin/env python3
"""Run a .sql file statement by statement against local ClickHouse over HTTP.
Statements end with a line whose last character is ';'. Password comes from
CLICKHOUSE_PASSWORD in the environment (load deploy/local/test.env first)."""
import os, sys, time, urllib.request, base64
url = os.environ.get("CH_URL", "http://127.0.0.1:8123/")
auth = base64.b64encode(f"relay:{os.environ['CLICKHOUSE_PASSWORD']}".encode()).decode()
def q(sql):
    req = urllib.request.Request(url + "?database=default", data=sql.encode(), headers={"Authorization": "Basic " + auth})
    try:
        with urllib.request.urlopen(req, timeout=1800) as r: return r.read().decode()
    except urllib.error.HTTPError as e:
        sys.exit("ERROR: " + e.read().decode()[:2000] + "\nIN:\n" + sql[:600])
for path in sys.argv[1:]:
    buf = []
    for line in open(path):
        buf.append(line)
        if line.rstrip().endswith(";"):
            sql = "".join(buf).strip().rstrip(";"); buf = []
            body = "\n".join(l for l in sql.splitlines() if not l.strip().startswith("--")).strip()
            if not body: continue
            t = time.time(); out = q(sql)
            print(f"-- {time.time()-t:6.2f}s  {body.splitlines()[0][:90]}", flush=True)
            if out.strip(): print(out.rstrip(), flush=True)
