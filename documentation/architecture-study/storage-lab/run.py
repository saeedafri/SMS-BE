#!/usr/bin/env python3
"""Run a .sql file statement by statement against the local ClickHouse.
Statements end with a line whose last character is ';'. The password comes from
CLICKHOUSE_PASSWORD in the environment (load deploy/local/test.env first).
Uses HTTP on 127.0.0.1:8123; if the host has run out of ephemeral ports (a load
test running alongside), falls back to clickhouse-client via `docker exec` into
the running relay-local-clickhouse container."""
import os, sys, time, urllib.request, urllib.error, base64, subprocess
SETTINGS = {"max_execution_time": "1200", "max_memory_usage": "800000000", "max_bytes_before_external_sort": "200000000", "max_bytes_before_external_group_by": "200000000", "max_threads": "2", "max_insert_threads": "1", "min_insert_block_size_bytes": "67108864", "min_insert_block_size_rows": "0"}
URL = os.environ.get("CH_URL", "http://127.0.0.1:8123/?database=default&" + "&".join(f"{k}={v}" for k, v in SETTINGS.items()))
DOCKER = os.path.expanduser("~/.orbstack/bin/docker")
AUTH = base64.b64encode(f"relay:{os.environ['CLICKHOUSE_PASSWORD']}".encode()).decode()
mode = os.environ.get("CH_MODE", "http")

def q(sql):
    global mode
    if mode == "http":
        req = urllib.request.Request(URL, data=sql.encode(), headers={"Authorization": "Basic " + AUTH})
        try:
            with urllib.request.urlopen(req, timeout=1800) as r: return r.read().decode()
        except urllib.error.HTTPError as e:
            sys.exit("ERROR: " + e.read().decode()[:2000] + "\nIN:\n" + sql[:600])
        except (urllib.error.URLError, OSError):
            mode = "exec"; print("-- (HTTP unavailable, using docker exec)", flush=True)
    p = subprocess.run([DOCKER, "exec", "-i", "-e", "CLICKHOUSE_PASSWORD", "relay-local-clickhouse", "sh", "-c",
                        'clickhouse-client --user relay --password "$CLICKHOUSE_PASSWORD" --format TabSeparated ' + " ".join(f"--{k}={v}" for k, v in SETTINGS.items())],
                       input=sql.encode(), capture_output=True)
    if p.returncode: sys.exit("ERROR: " + p.stderr.decode()[:2000] + "\nIN:\n" + sql[:600])
    return p.stdout.decode()

if __name__ == "__main__":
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
