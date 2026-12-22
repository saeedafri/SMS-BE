# Storage at 10 crore RCS messages a day: measured

Written 22 Dec 2026, from the storage snapshots of the finished 10-crore Airtel run through `POST /v1/messages`
(`runs-airtel-2026-12-21/`, 21 Dec 19:21 → 22 Dec 08:01 IST, every crore ALL PASS). The run used the local twin:
2 vCPU and 8 GB with production's limits and ClickHouse config, and no Kafka.

Every per-message figure below comes from the 9 whole crores between `storage/after-crore-01.txt` and
`storage/final-10crore.txt`, exactly 9 × 10,000,000 messages. The ranges come from the 9 one-crore intervals,
after-crore-01→02 … 09→10. An earlier version of this file used only crores 1–5; §10 lists what changed.

Labels:

- **M**: measured. A difference between two snapshots divided by the messages sent between them.
- **C**: computed from M figures. The arithmetic is shown or is a plain multiplication.
- **R**: read from code or config, with file and line.
- **E**: estimated, not measured.

At 10 crore a day, **1 byte per message = 0.1 GB a day**.

---

## 0. The answer

1. **On the API path, one RCS message leaves 79 B that stay** (M). That is ClickHouse `messages` 31.1 B,
   `message_events` 26.0 B, `server_log` 16.0 B, and Postgres `wallet_ledger` 6.2 B. At 10 crore a day that is
   **7.9 GB a day**. About **13 GB of rolling data** sits on top: `message_refs` for 50 h, ClickHouse's own logs for
   3 days, merge leftovers, WAL and the journal (M/C).
2. **The 56 GB free on production lasts 5.4 days** (range 4.8–6.3) at 10 crore a day on the API path. Keeping 10 GB
   free for ClickHouse merges, trouble starts **after 4.1 days** (3.7–5.0), during day 5 (C). The campaign path's
   measured figures, from an earlier run, give 3.2 and 2.6 days.
3. **Standing size on today's retention:** 15 GB after 1 day, 36 GB after 3, 69 GB after 7, 252 GB after 30, 727 GB
   after 90 and **1.34 TB after 365**. If the 365-day legal floor applies (from 13 May 2027), the 365-day figure is
   **2.19 TB** (C).
4. **The nightly backup does not work at this volume.** It exports every ClickHouse table uncompressed to a temp
   directory on the same disk. That is about **0.94 KB per stored message** (C from M), or ~94 GB after the first
   10-crore day.
   - As deployed, the 30-second query limit (`max_execution_time=30`) kills the export before then. Every night the
     backup fails, there is no working ClickHouse backup, and a partial export is left on the disk.
   - Without that limit, the export would fill the disk on the first night.
   - When a backup does succeed, it keeps 14 full copies on that same disk.
5. **For 1 January, provision at least a 1 TB data volume, land levers 2–4 of §5, and move backups off the box.**
   - With levers 2–4, 1 TB lasts until about 22 Aug 2027.
   - On today's settings it lasts only until about 29 Apr 2027, two weeks before the floor starts.
   - Either way, the 365-day legal floor needs object-storage tiering or a leaner message store before mid-2027 (§7).

---

## 1. Bytes per message, by store

### 1.1 API path, measured (`POST /v1/messages`, Airtel, 10-crore run)

Setup: one message per request; 0.2% refused at send, 0.5% failed after, 30% read. There was no `Idempotency-Key`,
no customer webhook endpoint, no `{{link}}` and no contact rows (`runs-airtel-2026-12-21/run10cr-api.sh`).

In each cell, (growth between snapshots) ÷ messages sent. The min/median/max columns are across the 9 one-crore
intervals.

| Store | min / median / max per crore | **Mean, 9 crore (01 → final)** | Rows per message | Kept |
|---|---|---|---|---|
| CH `messages` (active parts) | 30.2 / 30.9 / 32.0 | **31.1 B** (M) | 1.0 (merged) | 90 d default per tenant today; table TTL 365 d; 365 d for every tenant from 13 May 2027 |
| CH `message_events` | 25.3 / 25.7 / 27.6 | **26.0 B** (M) | 3.3 | 90 d |
| CH `server_log` | 15.9 / 16.0 / 16.1 | **16.0 B** (M) | 2.3: the API request, the DELIVERED or failed webhook, and 30% READ | 365 d |
| CH `message_refs` (RocksDB `total_bytes`) | 7.0 / 24.4 / 28.6 | **22.5 B** (M) | 1 key | 50 h, dropped when RocksDB compacts |
| CH `campaign_counts`, `message_rollup_hourly` | 0 / 0 / 0 | **0** (M) | — | forever (tiny) |
| **CH message tables, total** | 79.7 / 97.9 / 102.1 | **95.6 B** (M) | | |
| CH `system.query_log` | 3.7 / 4.3 / 5.2 | **4.4 B** (M) | 0.025 | 3 d |
| CH `system.processors_profile_log` | 3.5 / 4.0 / 5.0 | **4.2 B** (M) | | 3 d |
| CH `system.part_log` | 2.0 / 2.2 / 2.8 | **2.3 B** (M) | | 3 d |
| CH `system.trace_log` | 1.5 / 1.8 / 2.1 | **1.8 B** (M) | | 3 d |
| **CH system logs, total** | 11.7 / 13.3 / 16.1 | **13.7 B** (M) | | 3 d |
| Postgres database (`pg_database_size`, 93 → 675 MB) | 4.8 / 6.4 / 7.9 | **6.5 B** (M) | | |
| … of which `wallet_ledger` (56 → 613 MB, 306 B per row) | 4.6 / 6.2 / 7.6 | **6.2 B** (M) | 1 row per 49 messages: a charge per ~60, a refund per ~279 | **forever** (append-only) |
| … of which `message_releases` | 0.5 / 0.5 / 0.9 | **0.6 B** (M) | 1 per refunded message | 4 d |
| Volume `chdata` (`du`; includes inactive parts and RocksDB files) | 21.2 / 113.5 / 196.2 | **114.9 B** (M), +10.34 GB | | |
| Volume `pgdata` (includes WAL) | −33.5 / 7.9 / 10.0 | −1.4 B (M). WAL fell from 864 to 160 MB in crores 1–4, then the volume grew 8–10 B a crore. | | |
| `/var/lib/relay` (receipt log, send journal, spill, media) | −17.7 / 1.2 / 9.4 | −0.5 B (M); 56–233 MB standing | | until settled |
| Whole VM, `df` used | −2.2 / 126.7 / 178.1 | **116.1 B** (M) | | |

Notes on the table:

- **Single-crore swings.** The growth of `chdata` and `df` in a single crore swings by up to 175 B/msg, depending on
  whether a large merge had just finished. Use the 9-crore mean.
- **The ledger rate rose during the run.** It was 4.6–4.9 B/msg in crores 2–4 and 7.0–7.6 B in crores 7–10. Charge
  rows went from ~122,000 a crore to ~200,000, so coalesced batches shrank from about 82 messages per charge to about
  50, while throughput stayed at 2,100–2,360/s. The cause is not established. Ledger bytes per message depend on batch
  size (§8).
- **ClickHouse's own logs grew a little faster per crore as data grew:** 12–13 B in the early crores, 15–16 B late.
- **Uncompressed size, which is what the backup exports (§4):** `messages` 377 B, `message_events` 206 B, `server_log`
  353 B per message, **936 B in total**. This comes from the change in `data_uncompressed_bytes` and was within ±3 B in
  every crore (M).

### 1.2 Campaign path, measured earlier (`RUN-2026-12-21.md`, 2 crore through campaigns)

That run differed in three ways: a TrustSignal-style fake carrier, Kafka shadow publish on, and settlement at
3,000–4,700/s.

| Store | Per message (M) | Kept |
|---|---|---|
| CH `messages` | 31 B | as above |
| CH `message_events` | 24 B | 90 d |
| CH `message_refs` | 18 B | 50 h |
| CH `server_log` | 10 B (webhooks only; no API request line) | 365 d |
| CH `system.query_log` | **86 B** (2.10 → 2.96 GB over crore 2) | 3 d |
| Postgres, excluding contacts | 0.6 B (one ledger charge per campaign page of 500) | forever |
| Kafka `relay.messages.settled` | 42 B (Kafka is off in production) | 72 h |
| Whole VM | ≈ 340 B (3.4 GB per crore, without the test contacts) | |

### 1.3 Side by side, bytes per message (M)

| | API path | Campaign path |
|---|---|---|
| Kept long term (`messages` + `message_events` + `server_log` + Postgres) | **79.3** (31.1 + 26.0 + 16.0 + 6.2) | **65.6** (31 + 24 + 10 + 0.6) |
| Rolling: `message_refs`, 50 h | 22.5 | 18 |
| Rolling: ClickHouse system logs, 3 d | 13.7 | ≥ 86 (`query_log` alone) |
| Whole VM `df` per message while sending | 116 | ≈ 340 (Kafka on) |

Why the API path keeps more for good:

- `server_log` writes one line per API request: +6 B.
- The ledger writes one charge per coalesced batch of about 50–80 messages, instead of one per campaign page of 500:
  +5.6 B.

The campaign run's `query_log` was 20× larger per message. That is **not explained**: that run used a different
carrier fake, had Kafka on, and settled faster. Check production with:

```sql
SELECT type, query_kind, count(), sum(length(query))
FROM system.query_log
WHERE event_date >= today() - 1
GROUP BY 1, 2
```

---

## 2. What stays and what is transient

| Item | Class | Standing size at 10 crore/day | Basis |
|---|---|---|---|
| `messages` | **grows** to its window | 3.11 GB/day × 90 d = 280 GB; × 365 d = 1.14 TB | M rate. Window R: `db/clickhouse/004` (TTL 365 d), `internal/store/retention.go:19` (default 90), `internal/platform/config/config.go:347` (`MESSAGE_LOG_LEGAL_MIN_DAYS=365` from `2027-05-13`) |
| `message_events` | **grows** to 90 d | 2.60 GB/day × 90 = 234 GB | R: `db/clickhouse/012_server_log.sql:38` (90 d) and `016` (`ttl_only_drop_parts=1`) |
| `server_log` | **grows** to 365 d | 1.60 GB/day × 365 = 584 GB | R: `db/clickhouse/013_server_log_one_year.sql` |
| Postgres `wallet_ledger` | **grows for ever** | 0.62 GB/day, **226 GB a year** | M. Append-only by trigger (`db/migrations/00009_wallet.sql`) |
| `message_refs` | rolling, 50 h | 2.25 GB/day × 50/24 d = **4.7 GB** (range 1.5–6.0) | R: `EmbeddedRocksDB(180000)`, `db/clickhouse/011:50`. Keys go only when RocksDB compacts, so the real figure is ≥ this. The run lasted 12.7 h, so nothing reached the TTL. It ended at 2.27 GB. The rate settled at 23–29 B/msg from crore 3 on. |
| ClickHouse system logs | rolling, 3 d, plus up to 1 d before the TTL merge | 1.37 GB/day × 3–4 d = **4.1–5.5 GB** | R: `deploy/clickhouse-limits.xml` (`event_date + INTERVAL 3 DAY DELETE`). On the twin, 4.15 GB of `query_log` from earlier runs was still there at the end (4.55 GB in all). The run was too short to watch the TTL act. |
| Inactive (merged-away) parts | transient; removed ~8 min after a merge | **1.4–2.4 GB** at every snapshot (M), 1.8 GB at the end, mostly `messages` and `message_events` | M |
| `message_releases` | rolling, 4 d | 0.06 GB/day × 4 = 0.2 GB | M rate; retention R |
| Postgres WAL | recycled | 0.08–0.86 GB (M) | M |
| `/var/lib/relay` (receipt log, send journal, log spill) | transient; deleted once settled | 0.06–0.23 GB (M) | M |
| ClickHouse merge headroom | free space that merges need | **~10 GB**: the biggest merge (a day partition of `messages` is ~3 GB) | E |

After 4 days the flat part (refs, system logs, inactive parts, WAL, journal) is **about 13 GB**
(C: 4.7 + 5.5 + 2.1 + 0.9 + 0.2).

**Not measured: whether the 90-day tenant retention frees disk.** `store.DeleteMessagesBefore`
(`internal/store/retention.go:43`, its `DELETE` at `:58`) issues a lightweight `DELETE`. That only masks rows; the
bytes leave the disk when the part is merged again. An old, fully merged day partition may never merge again. If so,
the 90-day default frees nothing and `messages` is in effect kept 365 days already (scenario B below). Check on
production after the first 90-day cycle: compare `sum(rows)` in `system.parts` with `count()` for one day partition.

---

## 3. Growth and standing size at 10 crore a day (API path)

### 3.1 Per store, today's retention (C, mean rates; day 1 is the first day at 10 crore)

Scenario A assumes the 90-day delete frees disk. Scenario B assumes it does not, which is also what the legal floor
gives.

| Store (GB) | Day 1 | Day 3 | Day 7 | Day 30 | Day 90 | Day 365, A | Day 365, B |
|---|---|---|---|---|---|---|---|
| `messages` | 3.1 | 9.3 | 21.8 | 93.3 | 279.9 | 279.9 | **1,135** |
| `message_events` | 2.6 | 7.8 | 18.2 | 78.0 | 234.0 | 234.0 | 234.0 |
| `server_log` | 1.6 | 4.8 | 11.2 | 48.0 | 144.0 | 584.0 | 584.0 |
| Postgres ledger | 0.6 | 1.9 | 4.3 | 18.6 | 55.8 | 226.3 | 226.3 |
| `message_refs` | 2.2 | 4.7 | 4.7 | 4.7 | 4.7 | 4.7 | 4.7 |
| System logs | 1.4 | 4.1 | 5.5 | 5.5 | 5.5 | 5.5 | 5.5 |
| Releases, inactive parts, WAL, journal | 3.3 | 3.4 | 3.4 | 3.4 | 3.4 | 3.4 | 3.4 |
| **Total** | **14.8** | **36.0** | **69.1** | **251.5** | **727.3** | **1,338** | **2,193** |
| Range (per-crore min–max rates) | 11.1–16.4 | 29.5–39.6 | 61.1–74.6 | 236–266 | 692–766 | 1,256–1,418 | 2,086–2,298 |

What stays grows by **7.9 GB a day** (range 7.6–8.3) (C).

### 3.2 When the 56 GB free runs out (C)

| Path and rates | Disk full | Trouble starts (10 GB kept for merges) |
|---|---|---|
| API path, mean rates | **after 5.4 days, during day 6** | **after 4.1 days, during day 5** |
| API path, per-crore max … min | 4.8 … 6.3 days | 3.7 … 5.0 days |
| Campaign path as measured (`query_log` 86 B) | 3.2 days | 2.6 days |
| Campaign path, if its system logs matched the API path's | 6.7 days | 5.2 days |

The nightly backup as written (§4) does not fill the disk on the first night, because the 30-second limit kills the
export. What it does instead:

- Each night the backup fails and leaks a partial export, which brings the dates above forward.
- Without that limit it would fill the disk on the first night.

When the disk fills, ClickHouse refuses inserts, so nothing can be queued or sent. Receipts get 503 once the receipt
log cannot fsync, and Postgres stops on WAL writes. Nothing in the code watches free disk.

### 3.3 On the calendar, starting 1 Jan 2027 at 10 crore/day (C)

Until 13 May 2027 the 90-day default applies, assuming the delete frees disk. From that date nothing is deleted before
365 days, so rows from 12 Feb 2027 onwards are kept a year.

| Date | Standing, today's settings | With levers 2–4 of §5 | Plus ledger batched (lever 6) |
|---|---|---|---|
| 30 Jan (day 30) | 252 GB | 143 GB | 126 GB |
| 31 Mar (day 90) | 727 GB | 372 GB | 322 GB |
| 12 May (day 132; the floor starts the next day) | 821 GB | 403 GB | 329 GB |
| 29 Jun (day 180) | 1,076 GB | 586 GB | 486 GB |
| 31 Dec 2027 (day 365) | **2,062 GB** | **1,295 GB** | **1,091 GB** |

---

## 4. The backup's effect (`deploy/relay-backup.sh`, nightly at 02:30, `relay-backup.timer`)

What it does (R):

- `pg_dump | gzip` of the whole `sms` database, keeping the last 14. The deploy adds a `sms_predeploy_*` dump on every
  push to `main`, also keeping 14 (`.github/workflows/deploy.yml:162`). That is up to 28 dumps.
- For every table in `sms`, `SELECT * … FORMAT Native` into `mktemp -d`. That is host `/tmp`, on the root disk unless
  `/tmp` is tmpfs (not checked). Then `tar -czf` into `/opt/relay-test/backups`, keeping 14.
- `tar -czf` of `/var/lib/relay`, keeping 14.
- Everything stays on the same disk. `BACKUP_RCLONE_TARGET` is unset on production.

What it would take at 10 crore/day:

| Part | Size | Basis |
|---|---|---|
| ClickHouse temp export (Native is uncompressed) | **936 B per stored message**: ~94 GB after day 1, ~655 GB at day 7 | C from M (`data_uncompressed_bytes`) |
| ClickHouse archives, 14 kept | Each ≈ 1–2× the tables' on-disk size (E: gzip of columnar data vs ZSTD(1)). 14 copies is **14–28× the ClickHouse data**. At day 7 the tables are 51 GB, so 0.7–1.4 TB. | E |
| Postgres dumps | Each holds the whole ledger: 2.03 M rows/day (M) × 60–100 B gzipped per row (E) = 0.12–0.20 GB per dump per day of history. **28 dumps after 30 days: 100–170 GB.** After 90 days: 305–510 GB. | M rows, E bytes |
| `/var/lib/relay` archives | ≤ 0.23 GB × 14 = ≤ 3.3 GB | M |

How it fails (R):

- **The export is killed.** The script runs as `relay` (`CLICKHOUSE_USER: relay`, `deploy/docker-compose.yml:51`),
  whose profile is `default`. That profile sets `max_execution_time=30` (`deploy/clickhouse-limits.xml`). Once a table
  takes more than 30 s to stream, the export is killed and `set -e` stops the script. Without that limit, the temp
  export would fill the disk on the first night.
- **The partial export is never cleaned up.** The `ERR` trap removes only `"$dir"/*.partial`. The `mktemp -d`
  directory, holding whatever was exported before the kill, **is never removed**. Each failed night leaves its partial
  export on the root disk.
- **The result:** at this volume there is no working ClickHouse backup, a nightly leak, and Postgres dumps that alone
  outgrow the disk within weeks.

---

## 5. Levers, ranked by impact ÷ risk

Savings are for 10 crore/day on the API path (C).

| # | Lever | Exact place | Config only or code | Saves | Risk |
|---|---|---|---|---|---|
| 1 | **Back up off the box, and incrementally for ClickHouse.** Use ClickHouse `BACKUP … TO S3(…)`/`Disk(…)` with `base_backup`; it copies compressed parts, ≈ the on-disk size, ≈ 7 GB a day incremental. Run it as a user without the 30 s limit. Keep 2–3 local Postgres dumps. Remove `$work` in the trap. Set `BACKUP_RCLONE_TARGET`. | `deploy/relay-backup.sh` (export loop, `ls … tail -n +15`, `trap`); `BACKUP_RCLONE_TARGET` in `/opt/relay-test/.env`; `.github/workflows/deploy.yml:163` (predeploy dumps) | **Script change + config.** Setting `BACKUP_RCLONE_TARGET` alone still keeps 14 local copies and the temp export. | Restores a working ClickHouse backup, stops the nightly leak of partial exports, and avoids 1+ TB of local copies | Low. Needs a bucket (owner's choice: provider, India region). |
| 2 | **`message_events` TTL 90 → 7 days** | New `db/clickhouse/018_message_events_7_days.sql`: `ALTER TABLE message_events MODIFY TTL toDateTime(occurred_at) + INTERVAL 7 DAY SETTINGS materialize_ttl_after_modify = 0;` (same form as `012:38`) | **Migration only** (no Go) | 234 → 18 GB at steady state: **−216 GB** | Low. The only reader is the operator timeline (`internal/store/operator_sends.go:486`). `campaign_counts` is fed by the view at insert time and is unaffected. |
| 3 | **ClickHouse system logs: 1 day, and fewer of them.** Set each `*_log` `<ttl>` to `INTERVAL 1 DAY`. In `<profiles><default>`, add `<log_queries_min_type>EXCEPTION_BEFORE_START</log_queries_min_type>` and `<log_processors_profiles>0</log_processors_profiles>`. | `deploy/clickhouse-limits.xml` | **Config only.** After a TTL change in config, ClickHouse renames the old table to `system.query_log_N` on restart; drop that copy by hand. | API path: 5.5 → 1.4 GB (−4.1 GB). Campaign path, if its 86 B holds: −26 to −34 GB. | Low. Per-query history is lost; failures are still logged. |
| 4 | **`server_log`: stop keeping every successful request.** Skip 2xx lines for `/v1/carrier-webhooks/*` and `POST /v1/messages`, or keep a 1% sample. Keep 4xx, 5xx and slow requests. | `internal/api/logging.go:134` (`logger.Info("request", attrs...)` in the `default` branch) | **Code change** (small) | ~15 of 16 B/msg, 1.5 GB/day: **−548 GB at 365 d**. Fallback: TTL 365 → 180 d, one migration like `013`: −296 GB. | Medium. Legal: confirm with counsel what CERT-In (180 d) and DPDP require of machine-to-machine success lines. Access and security events stay. |
| 5 | **Make the 90-day tenant retention free disk.** `DROP PARTITION` a day once every tenant is past it, or `OPTIMIZE … PARTITION … FINAL` after the delete. | `internal/store/retention.go:43` `DeleteMessagesBefore` (`DELETE` at `:58`) | **Code change** (small) | The A/B gap before 13 May 2027: up to 131 GB at day 132 (951 vs 821 GB) | Low–medium. No effect after 13 May 2027, when everything is kept 365 days. |
| 6 | **Fewer ledger rows on the API path.** Today it writes one `charge` per coalesced batch: ~60 messages on average in this run, ~50 in the last 4 crores (M). Aggregate holds per tenant per second, as a campaign page does. | `internal/sending/coalesce.go:60` (`coalesceMaxBatch = 1000`) and the batch hold | **Code change** on the money path | ~5.6 of 6.2 B/msg: **−204 GB a year** of Postgres, multiplied again in every dump | Medium–high. Wallets and holds must stay exact to the paisa. |
| 7 | **Tier old parts to object storage.** Add an S3 disk and a `hot`/`cold` policy, then `TTL … + INTERVAL 7 DAY TO VOLUME 'cold'` on `messages`, `message_events`, `server_log`. | `deploy/clickhouse-limits.xml` (`<storage_configuration>`) + one migration | **Config + migration** | ClickHouse's local disk stays flat at ~50–65 GB. Postgres is not tiered: the ledger still grows 0.62 GB/day, 226 GB by day 365. The bucket grows 7.3 GB/day on today's TTLs. This is **the only way to hold the 365-day floor on today's schema** without TBs of local disk. | Medium: slower old queries, bucket credentials, residency, egress |
| 8 | Compact outcome store (`internal/outcomes`, on `main`, not wired in) | send and settle path | Large code change | 0.2–0.6 B/msg on campaigns (M, `architecture-study/compact-outcome-store-bench-1cr.txt`) | High |
| 9 | Free-disk alert at 70% and 85%; refuse new campaigns below ~10 GB free | ops, plus a small check in the API | Ops + small code | Turns an outage into a warning | Low |
| — | Keep Kafka off on one box (already off) | `BUS_DRIVER` | Config | Avoids 42 B × 3 d = 12.6 GB | none |

Recommended order:

1. Before any volume: levers **1, 2, 3 and 9** (script, migration, config).
2. Then levers **4 and 5**.
3. Before the floor starts on 13 May 2027: decide between **7 and 8**.
4. Lever **6** once Postgres size matters, which at 226 GB a year is within 2027.

### 5.1 Disk each scenario needs (C, API path, mean rates)

The table shows standing size. "Provision" = standing ÷ 0.8 (keeps 20% free) + 10 GB of merge headroom. Backups are
assumed to be off the box.

| Scenario | Day 30 | Day 90 | Day 132 (12 May) | Day 365 | Provision for a year |
|---|---|---|---|---|---|
| Today (`messages` 90 d, `message_events` 90 d, `server_log` 365 d), delete frees disk | 252 | 727 | 821 | 1,338 | **1.7 TB** |
| Today, delete frees nothing, or the 365-day legal floor | 252 | 727 | 951 | 2,193 | **2.75 TB** |
| 30 days for `messages`, `message_events` and `server_log` (lawful only before 13 May 2027, or with `MESSAGE_LOG_LEGAL_MIN_DAYS=0`) | 252 | 289 | 315 | 459 | 0.58 TB |
| 90 days for all three | 252 | 727 | 753 | 898 | 1.1 TB |
| Legal floor 365 d + `message_events` 7 d + `server_log` 180 d | 192 | 512 | 735 | 1,681 | 2.1 TB |
| `messages` 90 d + levers 2–4 | 143 | 372 | 403 | 570 | 0.72 TB |
| Legal floor 365 d + levers 2–4 | 143 | 372 | 533 | 1,426 | 1.8 TB |
| Legal floor 365 d + levers 2–4 + tiering (lever 7); local = ~50 GB of ClickHouse + the ledger | ~69 | ~106 | ~132 | ~276 | **~355 GB local**, plus a bucket growing 1.2 TB a year |

In every row the Postgres ledger alone is 226 GB a year, unless lever 6 is done.

---

## 6. Where the earlier estimate was wrong

The earlier estimate is the side-session `storage-analysis.md` of 21 Dec. It worked mostly from the campaign run and
the schema.

| Point | Earlier (estimate) | Measured now (API path, 9 crore) | Consequence |
|---|---|---|---|
| ClickHouse `query_log` | 86 B/msg, 26–34 GB standing; "the biggest single item" | **4.4 B/msg**. All system logs together: 13.7 B, **4.1–5.5 GB** standing. | Not the main problem on the API path. The 86 B on the campaign run is real but unexplained (§1.3). |
| `server_log`, API sends | 10 + 12.2 = 22 B/msg | **16.0 B/msg** (2.3 lines per message, ~7 B each) | 0.6 GB/day less |
| Postgres per message | 0.6 B/msg, ~22 GB a year | **6.5 B/msg** on the API path. The ledger is 6.2 B: one charge per ~60 messages, not per 500. **~226 GB a year**, kept for ever. | Postgres is a real long-term item, and every dump carries it |
| `message_events` | 24 B, 4 rows | **26.0 B, 3.3 rows** (30% read, not 100%) | ≈ same |
| `messages` | 31 B | **31.1 B** | confirmed |
| `message_refs` | 18 B | **22.5 B** mean; 23–29 B a crore once settled | 25% more: 4.7 GB standing, not 3.75 GB |
| Raw disk written while sending | ≈ 300 B/msg | **116 B/msg** for the whole VM without Kafka (`chdata` 115 B) | Bursts are smaller than feared |
| Disk full | during day 4; trouble on day 3 | API path: **after 5.4 days; trouble after 4.1** | ~1 day more, still under a week |
| Backup temp export | ≈ 1.3 KB/msg | **936 B/msg** | As deployed, the 30 s limit kills the export first: the backup fails and leaks a partial export each night. Without that limit it would fill the disk on night 1. |
| Standing at day 30 | 230–240 GB | **252 GB** | close |

---

## 7. Recommendation for 1 January

1. **Do not run 10 crore a day on the present 99 GB disk.** The 56 GB free lasts 5.4 days, about 4 with merge headroom.
2. **Provision a dedicated data volume of at least 1 TB (NVMe)** for `chdata` and `pgdata`. Keep it separate from the
   root disk, which also holds the other services.
   - With levers 2–4 (one migration, one config file, one small code change), 1 TB lasts until about **22 Aug 2027**
     (C, §3.3, keeping 20% free plus 10 GB).
   - On today's settings it lasts only until about **29 Apr 2027**, before the floor even starts. Without the levers,
     take ~1.1 TB to reach 13 May.
3. **Before the first high-volume night**, replace the backup with an off-box one (lever 1) and add the free-disk alert
   (lever 9). Budget about 7–8 GB a day of incremental ClickHouse backup, plus the Postgres dumps.
4. **Before 13 May 2027**, when the 365-day legal floor starts:
   - On today's schema the floor means **2.1–2.2 TB a year** at 10 crore/day (1.3–1.4 TB with levers 2–4).
   - Choose between object-storage tiering (lever 7: config + migration, ~355 GB local) and the compact outcome store
     (lever 8) by about June.
   - Otherwise the volume must grow to about **2.6 TB by the end of 2027** (2,062 GB ÷ 0.8 + 10).
5. **If only 500 GB can be had on 1 Jan**, it lasts until about **17 Feb 2027** on today's settings, or about
   **25 Apr 2027** with levers 2–4.

---

## 8. Not covered by these measurements

- **Add-ons the run did not use.** The earlier estimates (E) stand, and each fills the disk within about a day at full
  volume:
  - customer webhook endpoints, about 700–750 B per message per endpoint in Postgres, kept 365 days;
  - an `Idempotency-Key` on API sends, about 550–700 B, kept 24 h;
  - `{{link}}` short links, about 350 B, kept for ever;
  - new contacts per send, 735–800 B, measured in the campaign run.
- **Ledger rows depend on batching.** Rows per message rose from 1 per ~82 to 1 per ~50 during this run, for a reason
  not established. More tenants or a lower rate per tenant would make batches smaller still, and the ledger larger per
  message.
- **RocksDB never reached its 50-h TTL** within the 12.7-hour run, so its steady state is inferred from the rate.
- **The 3-day TTL on system logs was not seen to act** within the run.

---

## 9. Method

Each `storage/after-crore-NN.txt` and `final-10crore.txt` holds:

- ClickHouse active parts by table: `sum(bytes_on_disk)`, rows, uncompressed;
- inactive parts;
- `system.tables.total_bytes` for `message_refs`;
- Postgres table sizes, `pg_database_size`, WAL, and ledger rows by type;
- `du -sb` of the docker volumes `relay-local_chdata`, `_pgdata` and `_media`;
- `df` of the VM.

`final-10crore.txt` was taken 55 s after `after-crore-10.txt` and differs from it only by background log rows.

Per-crore rates: (newer − older) ÷ 10,000,000 for the 9 intervals 01→02 … 09→10, giving min, median and max. Mean:
(final − after-crore-01) ÷ 90,000,000. `storage/at-87lakh.txt` is cumulative over earlier runs and is not used for
rates (`runs-airtel-2026-12-21/README.md`).

Projections: standing(N days) = Σ over stores of rate × 10⁸ × min(N, the store's retention), plus the measured flat
items: inactive parts 2.1 GB, WAL 0.9 GB, journal 0.2 GB. System logs are counted at 4 days to allow for the TTL merge.

---

## 10. What changed from the 4-crore version (crores 2–5 only)

| Figure | 4 crore | 9 crore |
|---|---|---|
| `messages` | 30.5 B | 31.1 B |
| `message_events` | 26.1 B | 26.0 B |
| `server_log` | 16.0 B | 16.0 B |
| `message_refs` | 18.5 B (3.9 GB standing) | 22.5 B (4.7 GB) |
| ClickHouse system logs | 12.5 B | 13.7 B |
| Postgres ledger | 5.2 B (190 GB/yr) | 6.2 B (226 GB/yr) |
| Postgres database | 5.4 B | 6.5 B |
| `chdata` volume | 124.2 B | 114.9 B |
| Whole VM `df` | 112.7 B | 116.1 B |
| Kept long term | 77.8 B, 7.8 GB/day | 79.3 B, 7.9 GB/day |
| Flat rolling part | ~12 GB | ~13 GB |
| Disk full (56 GB) | 5.6 days | 5.4 days |
| Trouble with 10 GB headroom | 4.3 days | 4.1 days |
| Standing at day 30 / 90 / 365 | 246 / 713 / 1,296 GB | 252 / 727 / 1,338 GB |
| Standing at day 365, legal floor | 2,134 GB | 2,193 GB |
| 1 TB lasts until, today's settings | 7 May 2027 | 29 Apr 2027 |
| 1 TB lasts until, levers 2–4 | 31 Aug 2027 | 22 Aug 2027 |
| End-of-2027 volume | 2.5 TB | 2.6 TB |
| Tiering, local disk | ~310 GB | ~355 GB |

Unchanged: the uncompressed size (936 vs 940 B), merged-away parts (1.4–2.4 GB), the WAL and journal ranges, every
lever's place and kind, and the recommendation of at least 1 TB plus levers 1–4 and 9 before volume.
