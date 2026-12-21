# Storage at 10 crore RCS messages a day: measured

Written 22 Dec 2026, from the snapshots of the 10-crore Airtel run through `POST /v1/messages`
(`runs-airtel-2026-12-21/`). That run took the snapshots on the local twin, which has 2 vCPU and 8 GB like production,
production's limits and ClickHouse config, and no Kafka. The run was still going when this was written: crores 1–5 had
finished and crore 6 had started at 02:01 IST. Every per-message figure below comes from the four whole crores between
`storage/after-crore-01.txt` and `storage/after-crore-05.txt`, exactly 4 × 10,000,000 messages. When
`after-crore-06…10.txt` or `final-10crore.txt` appear, redo the deltas the same way (method in §9).

Labels:

- **M**: measured, i.e. a difference between two snapshots divided by the messages sent between them.
- **C**: computed from M figures. The arithmetic is shown or is a plain multiplication.
- **R**: read from code or config (file and line given).
- **E**: an estimate, not measured.

At 10 crore a day, **1 byte per message = 0.1 GB a day**.

---

## 0. The answer

1. **On the API path one RCS message leaves 78 B that stay** (M). That is ClickHouse `messages` 30.5 B,
   `message_events` 26.1 B and `server_log` 16.0 B, plus Postgres `wallet_ledger` 5.2 B. It is **7.8 GB a day** at
   10 crore. On top of that comes about **12 GB of rolling data**: `message_refs` for 50 h, ClickHouse's own logs for
   3 days, merge leftovers, WAL and the journal (M/C).
2. **The 56 GB free on production lasts 5.6 days** (range 5.1–6.3) at 10 crore a day on the API path. If 10 GB is kept
   free for ClickHouse merges, trouble starts during **day 5** (after 4.3 days; range 3.9–5.0) (C). The campaign path's
   measured figures (an earlier run) give 3.2 days, or 2.6 days with the 10 GB kept free.
3. **The standing size on today's retention** is 14 GB after 1 day, 34 GB after 3, 67 GB after 7, 246 GB after 30 and
   713 GB after 90. After 365 days it is **1.3 TB**, or **2.1 TB** under the 365-day legal floor that starts on
   13 May 2027 (C).
4. **The nightly backup cannot run at this volume.** It exports every ClickHouse table uncompressed to a temp directory
   on the same disk. That is about **0.94 KB per stored message** (C from M), so **~94 GB after the first 10-crore
   day**. As deployed, the 30-second query limit (`max_execution_time=30`) kills the export first. The result is a
   failed backup every night, no working ClickHouse backup, and a partial export left on the disk each night. Without
   that limit the export would fill the disk on the first night. When a backup does succeed, it keeps 14 full copies
   on that same disk.
5. **For 1 January, provision at least a 1 TB data volume** and move backups off the box. With today's retention, 1 TB
   lasts until about 7 May 2027. With the low-risk TTL and logging changes in §5 it lasts until about 31 Aug 2027.
   Either way, the 365-day legal floor needs object-storage tiering or a leaner message store before mid-2027 (§7).

---

## 1. Bytes per message, by store

### 1.1 API path, measured (`POST /v1/messages`, Airtel, 10-crore run, crores 2–5)

Setup: one message per request. 0.2% of messages refused at send, 0.5% failed after send, 30% read. There was no
`Idempotency-Key`, no customer webhook endpoint, no `{{link}}` and no contact rows (`runs-airtel-2026-12-21/run10cr-api.sh`).

Each cell is (growth between snapshots) ÷ 10,000,000 messages.

| Store | Crore 2 | Crore 3 | Crore 4 | Crore 5 | min / median / max | Mean, crore 1→5 snapshots (4 crore) | Rows per message | Kept |
|---|---|---|---|---|---|---|---|---|
| CH `messages` (active parts) | 30.6 | 30.2 | 30.3 | 30.9 | 30.2 / 30.4 / 30.9 | **30.5 B** (M) | 1.0 (merged) | 90 d default per tenant today; table TTL 365 d; 365 d for every tenant from 13 May 2027 |
| CH `message_events` | 25.9 | 25.7 | 25.3 | 27.6 | 25.3 / 25.8 / 27.6 | **26.1 B** (M) | 3.3 | 90 d |
| CH `server_log` | 16.1 | 16.0 | 15.9 | 16.0 | 15.9 / 16.0 / 16.1 | **16.0 B** (M) | 2.3 (the API request, the DELIVERED/failed webhook, 30% READ) | 365 d |
| CH `message_refs` (RocksDB `total_bytes`) | 7.0 | 17.2 | 26.5 | 23.3 | 7.0 / 20.2 / 26.5 | **18.5 B** (M) | 1 key | 50 h (dropped when RocksDB compacts) |
| CH `campaign_counts`, `message_rollup_hourly` | 0 | 0 | 0 | 0 | 0 | **0** (M) | — | forever (tiny) |
| **CH message tables, total** | 79.7 | 89.2 | 97.9 | 97.8 | 79.7 / 93.5 / 97.9 | **91.1 B** (M) | | |
| CH `system.query_log` | 4.2 | 3.7 | 4.0 | 4.3 | 3.7 / 4.1 / 4.3 | **4.0 B** (M) | 0.025 | 3 d |
| CH `system.processors_profile_log` | | | | | 3.5 / 3.8 / 4.0 | **3.8 B** (M) | | 3 d |
| CH `system.part_log` | | | | | 2.0 / 2.1 / 2.2 | **2.1 B** (M) | | 3 d |
| CH `system.trace_log` | | | | | 1.5 / 1.6 / 1.8 | **1.6 B** (M) | | 3 d |
| **CH system logs, total** | 12.9 | 11.7 | 12.3 | 13.3 | 11.7 / 12.6 / 13.3 | **12.5 B** (M) | | 3 d |
| Postgres database (`pg_database_size`) | 5.1 | 4.8 | 5.2 | 6.4 | 4.8 / 5.2 / 6.4 | **5.4 B** (M) | | |
| … of which `wallet_ledger` | 4.8 | 4.6 | 4.9 | 6.2 | 4.6 / 4.9 / 6.2 | **5.2 B** (M) | 1 per 60 messages: a charge per ~75, a refund per ~290 | **forever** (append-only) |
| … of which `message_releases` | 0.5 | 0.5 | 0.5 | 0.5 | 0.5 | **0.5 B** (M) | 1 per refunded message | 4 d |
| Volume `chdata` (`du`, includes inactive parts and RocksDB files) | 196.2 | 21.2 | 97.4 | 182.1 | 21.2 / 139.7 / 196.2 | **124.2 B** (M) | | |
| Volume `pgdata` (includes WAL) | −23.2 | −33.5 | −9.7 | 8.4 | | −14.5 B (M; WAL shrank 864 → 96 MB) | | |
| `/var/lib/relay` (receipt log, send journal, spill, media) | 4.6 | 1.2 | 1.2 | −17.7 | | −2.7 B (M; 56–233 MB standing) | | until settled |
| Whole VM, `df` used | 174.3 | −2.2 | 100.6 | 178.1 | −2.2 / 137.5 / 178.1 | **112.7 B** (M) | | |

Each crore's growth in `chdata` and `df` swings by up to 175 B/msg, depending on whether a large merge had just
finished. The 4-crore mean is the number to use.

How large the rows are before compression: `messages` 378 B, `message_events` 206 B, `server_log` 356 B per message,
**940 B in total** (M: the change in `data_uncompressed_bytes`, identical in every crore). This is what the backup
exports (§4).

### 1.2 Campaign path, measured earlier (`RUN-2026-12-21.md`, 2 crore through campaigns)

That run differed: a TrustSignal-style fake carrier, Kafka shadow publish on, and settlement at 3,000–4,700/s.

| Store | Per message (M) | Kept |
|---|---|---|
| CH `messages` | 31 B | as above |
| CH `message_events` | 24 B | 90 d |
| CH `message_refs` | 18 B | 50 h |
| CH `server_log` | 10 B (webhooks only, no API request line) | 365 d |
| CH `system.query_log` | **86 B** (2.10 → 2.96 GB over crore 2) | 3 d |
| Postgres (excluding contacts) | 0.6 B (one ledger charge per campaign page of 500) | forever |
| Kafka `relay.messages.settled` | 42 B (off in production) | 72 h |
| Whole VM | ≈ 340 B (3.4 GB per crore, without test contacts) | |

### 1.3 Side by side (bytes per message, M)

| | API path | Campaign path |
|---|---|---|
| Kept long term (messages + events + server_log + Postgres) | **77.8** (30.5 + 26.1 + 16.0 + 5.2) | **65.6** (31 + 24 + 10 + 0.6) |
| Rolling: `message_refs` (50 h) | 18.5 | 18 |
| Rolling: ClickHouse system logs (3 d) | 12.5 | ≥ 86 (`query_log` alone) |
| Whole VM `df`, per message, while sending | 113 | ≈ 340 (Kafka on) |

The API path keeps more for good: one `server_log` line per API request (+6 B), and one ledger charge per coalesced
batch of about 75 messages instead of one per campaign page of 500 (+4.6 B). The campaign run's `query_log` was 20×
larger. That difference is **not explained**. That run used another carrier fake, Kafka and a faster settlement rate.
Check production with `SELECT type, query_kind, count(), sum(length(query)) FROM system.query_log WHERE event_date >= today() - 1 GROUP BY 1, 2`.

---

## 2. What stays and what is transient

| Item | Class | Standing size at 10 crore/day | Basis |
|---|---|---|---|
| `messages` | **grows** to its window | 3.05 GB/day × 90 d = 275 GB; × 365 d = 1.11 TB | M rate; window R: `db/clickhouse/004` (TTL 365 d), `internal/store/retention.go:19` (default 90), `internal/platform/config/config.go:347` (`MESSAGE_LOG_LEGAL_MIN_DAYS=365`, from `2027-05-13`) |
| `message_events` | **grows** to 90 d | 2.61 GB/day × 90 = 235 GB | R: `db/clickhouse/012_server_log.sql:38` (90 d), `016` (`ttl_only_drop_parts=1`) |
| `server_log` | **grows** to 365 d | 1.60 GB/day × 365 = 584 GB | R: `db/clickhouse/013_server_log_one_year.sql` |
| Postgres `wallet_ledger` | **grows for ever** | 0.52 GB/day → 190 GB a year | M; append-only by trigger (`db/migrations/00009_wallet.sql`) |
| `message_refs` | rolling, 50 h | 1.85 GB/day × 50/24 d = **3.9 GB** (range 1.5–5.5) | R: `EmbeddedRocksDB(180000)`, `db/clickhouse/011:50`. Keys are dropped only when RocksDB compacts, so the true standing size is ≥ this. Its per-message rate rose from 7 to 26.5 B over crores 2–5 and has not settled. |
| ClickHouse system logs | rolling, 3 d (+ up to 1 d before the TTL merge) | 1.25 GB/day × 3–4 d = **3.8–5.0 GB** | R: `deploy/clickhouse-limits.xml` (`event_date + INTERVAL 3 DAY DELETE`). On the twin, 4.15 GB of `query_log` from runs before this one was still there. The run was too short to see the TTL remove it. |
| Inactive (merged-away) parts | transient, removed ~8 min after a merge | **1.4–2.4 GB** at every snapshot (M), mostly `messages` and `message_events`, 2,400–3,600 parts each | M |
| `message_releases` | rolling, 4 d | 0.05 GB/day × 4 = 0.2 GB | M rate; R retention |
| Postgres WAL | recycled | 0.08–0.86 GB (M) | M |
| `/var/lib/relay` (receipt log, send journal, log spill) | transient: deleted once settled | 0.06–0.23 GB (M) | M |
| ClickHouse merge headroom | free space a merge needs | **~10 GB** (the size of the biggest merge; a day partition of `messages` is ~3 GB) | E |

The flat part (refs, system logs, inactive parts, WAL, journal) comes to **about 12 GB once 4 days have passed**
(C: 3.9 + 5.0 + 2.1 + 0.9 + 0.25).

**Not measured: whether the 90-day tenant retention frees disk.** `store.DeleteMessagesBefore`
(`internal/store/retention.go:43`, the `DELETE` at `:58`) issues a lightweight `DELETE`. That only masks rows, and the bytes leave when the
part merges again. An old, fully merged day partition may never merge again. If so, the 90-day default frees nothing
and `messages` is in effect kept 365 days already (scenario B below). Check on production after the first 90-day cycle:
compare `sum(rows)` in `system.parts` with `count()` for one day partition.

---

## 3. Growth and standing size at 10 crore a day (API path)

### 3.1 Per store, today's retention (C, mean rates, day 1 = first day at 10 crore)

| Store (GB) | Day 1 | Day 3 | Day 7 | Day 30 | Day 90 | Day 365 (A: 90-d delete frees disk) | Day 365 (B: it does not, or the legal floor) |
|---|---|---|---|---|---|---|---|
| `messages` | 3.1 | 9.2 | 21.4 | 91.5 | 274.5 | 274.5 | **1,113** |
| `message_events` | 2.6 | 7.8 | 18.3 | 78.3 | 234.9 | 234.9 | 234.9 |
| `server_log` | 1.6 | 4.8 | 11.2 | 48.0 | 144.0 | 584.0 | 584.0 |
| Postgres ledger | 0.5 | 1.6 | 3.6 | 15.6 | 46.8 | 189.8 | 189.8 |
| `message_refs` | 1.9 | 3.9 | 3.9 | 3.9 | 3.9 | 3.9 | 3.9 |
| System logs | 1.2 | 3.8 | 5.0 | 5.0 | 5.0 | 5.0 | 5.0 |
| Releases, inactive parts, WAL, journal | 3.4 | 3.5 | 3.5 | 3.5 | 3.5 | 3.5 | 3.5 |
| **Total** | **14.2** | **34.3** | **66.8** | **245.7** | **712.5** | **1,296** | **2,134** |
| Range (per-crore min–max rates) | 11.1–15.7 | 29.5–37.5 | 61.2–71.3 | 237–258 | 694–744 | 1,263–1,362 | 2,094–2,212 |

Daily growth of what stays: **7.8 GB/day** (range 7.6–8.1) (C).

### 3.2 When the 56 GB free runs out (C)

| Path and rates | Disk full | Trouble starts (10 GB kept for merges) |
|---|---|---|
| API path, mean rates | **after 5.6 days (during day 6)** | **after 4.3 days (during day 5)** |
| API path, per-crore min … max | 6.3 … 5.1 days | 5.0 … 3.9 days |
| Campaign path, as measured (`query_log` 86 B) | 3.2 days | 2.6 days |
| Campaign path, if its system logs were the API path's 12.5 B | 6.7 days | 5.2 days |
| Either path with the nightly backup as written | As deployed, the 30 s limit kills the export: a failed backup and a partial export leaked every night (§4), shortening the days above. Without the limit: **first night**. | first night if unlimited |

When the disk fills, ClickHouse refuses inserts, so nothing can be queued or sent. Receipts get 503 once the receipt
log cannot fsync, and Postgres stops on WAL writes. Nothing in the code watches free disk.

### 3.3 On the calendar, starting 1 Jan 2027 at 10 crore/day (C)

Until 13 May 2027 the 90-day default applies (assuming the delete frees disk). From that date nothing is deleted before
365 days, so rows from 12 Feb 2027 on are kept a year.

| Date | Standing, today's settings | With levers 2–4 of §5 | Also with the ledger batched (lever 6) |
|---|---|---|---|
| 30 Jan (day 30) | 246 GB | 137 GB | 123 GB |
| 31 Mar (day 90) | 713 GB | 357 GB | 316 GB |
| 12 May (day 132, the floor starts next day) | 802 GB | 383 GB | 322 GB |
| 29 Jun (day 180) | 1,050 GB | 559 GB | 477 GB |
| 31 Dec 2027 (day 365) | **2,006 GB** | **1,238 GB** | **1,070 GB** |

---

## 4. The backup's effect (`deploy/relay-backup.sh`, nightly at 02:30, `relay-backup.timer`)

What it does (R):

- `pg_dump | gzip` of the whole `sms` database, the last 14 kept. The deploy adds a `sms_predeploy_*` dump on every
  push to `main`, the last 14 kept (`.github/workflows/deploy.yml:162`). That is up to 28 dumps.
- For every table in `sms`: `SELECT * … FORMAT Native` into `mktemp -d`, which is host `/tmp` (the root disk unless
  `/tmp` is tmpfs; not checked). Then `tar -czf` into `/opt/relay-test/backups`, the last 14 kept.
- `tar -czf` of `/var/lib/relay`, the last 14 kept.
- Everything stays on the same disk. `BACKUP_RCLONE_TARGET` is unset on production, so nothing goes off the box.

What it costs at 10 crore/day:

| Part | Size | Basis |
|---|---|---|
| ClickHouse temp export (Native is uncompressed) | **940 B per stored message**: ~94 GB after day 1, ~660 GB at day 7 | C from M (`data_uncompressed_bytes`: 378 + 206 + 356) |
| ClickHouse archives, 14 kept | each ≈ 1–2× the tables' on-disk size (E: gzip of columnar data vs ZSTD(1)). 14 copies is **14–28× the ClickHouse data**: day 7 is 51 GB of tables, so 0.7–1.4 TB | E |
| Postgres dumps | each holds the whole ledger: 1.68 M rows/day (M) × 60–100 B gzipped per row (E) = 0.10–0.17 GB per dump per day of history. **28 dumps after 30 days: 85–140 GB**; after 90 days: 250–420 GB | M rows, E bytes |
| `/var/lib/relay` archives | ≤ 0.23 GB × 14 = ≤ 3.3 GB | M |

How it fails (R):

- The script runs as `relay` (`CLICKHOUSE_USER: relay`, `deploy/docker-compose.yml:51`), which has the `default`
  profile. That profile sets `max_execution_time=30` (`deploy/clickhouse-limits.xml`). Once a table takes more than
  30 s to stream, the export is killed and `set -e` stops the script. Without that limit the temp export fills the disk
  on the first night.
- The `ERR` trap removes only `"$dir"/*.partial`. The `mktemp -d` directory, holding whatever was exported before the
  kill, **is never removed**, so each failed night leaves its partial export on the root disk.
- In effect: at this volume there is no working ClickHouse backup, there is a nightly leak, and the Postgres dumps
  alone outgrow the disk within weeks.

---

## 5. Levers, ranked by impact ÷ risk

Savings are at 10 crore/day on the API path (C).

| # | Lever | Exact place | Config only or code | Saves | Risk |
|---|---|---|---|---|---|
| 1 | **Backups off the box, and incremental for ClickHouse.** Use ClickHouse `BACKUP … TO S3(…)`/`Disk(…)` with `base_backup`, which copies compressed parts, about the on-disk size, about 7 GB a day incremental. Run it as a user without the 30 s limit. Keep 2–3 local Postgres dumps. Remove `$work` in the trap. Set `BACKUP_RCLONE_TARGET`. | `deploy/relay-backup.sh` (export loop, `ls … tail -n +15`, `trap`); `BACKUP_RCLONE_TARGET` in `/opt/relay-test/.env`; `.github/workflows/deploy.yml:163` (predeploy dumps) | **Script change + config**. Setting `BACKUP_RCLONE_TARGET` alone still keeps 14 local copies and the temp export. | Gives a working ClickHouse backup again, stops the nightly leak of partial exports, and avoids up to 1+ TB of local copies | Low. Needs a bucket (owner's choice: provider, India region). |
| 2 | **`message_events` TTL 90 → 7 days** | New `db/clickhouse/018_message_events_7_days.sql`: `ALTER TABLE message_events MODIFY TTL toDateTime(occurred_at) + INTERVAL 7 DAY SETTINGS materialize_ttl_after_modify = 0;` (the same form as `012:38`) | **Migration only** (no Go) | 235 → 18 GB at steady state: **−217 GB** | Low. The only reader is the operator timeline (`internal/store/operator_sends.go:486`). `campaign_counts` is filled by the view at insert time, so it is unaffected. |
| 3 | **ClickHouse system logs: 1 day, and fewer of them.** Change the `<ttl>` of each `*_log` to `INTERVAL 1 DAY`. Add `<log_queries_min_type>EXCEPTION_BEFORE_START</log_queries_min_type>` and `<log_processors_profiles>0</log_processors_profiles>` to `<profiles><default>`. | `deploy/clickhouse-limits.xml` | **Config only.** After a TTL change in config, ClickHouse renames the old table to `system.query_log_N` on restart. Drop that copy by hand. | API path: 5.0 → 1.3 GB (−3.7 GB). Campaign path, if its 86 B holds: −26 to −34 GB. | Low. Per-query history is lost; failures are still logged. |
| 4 | **`server_log`: stop keeping every successful request.** Skip 2xx lines for `/v1/carrier-webhooks/*` and `POST /v1/messages`, or keep a 1% sample. Keep 4xx, 5xx and slow requests. | `internal/api/logging.go:134` (`logger.Info("request", attrs...)` in the `default` branch) | **Code change** (small) | ~15 of 16 B/msg: 1.5 GB/day, **−548 GB at 365 d**. The fallback is TTL 365 → 180 d (one migration like `013`): −296 GB. | Medium. Legal: confirm with counsel what CERT-In (180 d) and DPDP require of machine-to-machine success lines. Access and security events stay. |
| 5 | **Make the 90-day tenant retention free disk.** `DROP PARTITION` for a day once every tenant is past it, or `OPTIMIZE … PARTITION … FINAL` after the delete. | `internal/store/retention.go:43` `DeleteMessagesBefore` (`DELETE` at `:58`) | **Code change** (small) | The gap between scenarios A and B before 13 May 2027: up to 128 GB at day 132 (930 vs 802 GB) | Low–medium. No effect after 13 May 2027, when everything is kept 365 days. |
| 6 | **Fewer ledger rows on the API path.** Today there is one `charge` per coalesced batch, ~75 messages at 2,100/s with 4 tenants (M). Batches shrink, and rows per message grow, at lower rates or with more tenants. Aggregate holds per tenant per second, like a campaign page. | `internal/sending/coalesce.go:60` (`coalesceMaxBatch = 1000`) and the batch hold | **Code change**, money path | ~4.6 of 5.2 B/msg: **−168 GB a year** of Postgres, and the same multiple in every dump | Medium–high: wallets and holds must stay exact to the paisa |
| 7 | **Tier old parts to object storage.** Add an S3 disk and a `hot`/`cold` policy, then `TTL … + INTERVAL 7 DAY TO VOLUME 'cold'` on `messages`, `message_events`, `server_log`. | `deploy/clickhouse-limits.xml` (`<storage_configuration>`) + one migration | **Config + migration** | ClickHouse's local disk stays flat at ~50–65 GB. Postgres is not tiered: its ledger still grows 0.52 GB/day, 190 GB by day 365. The bucket grows 7.3 GB/day on today's TTLs. This is **the only way to hold the 365-day floor on today's schema** without TBs of local disk. | Medium: slower old queries, bucket credentials, residency, egress |
| 8 | Compact outcome store (`internal/outcomes`, on `main`, not wired in) | send and settle path | Large code change | 0.2–0.6 B/msg on campaigns (M, `architecture-study/compact-outcome-store-bench-1cr.txt`) | High |
| 9 | Free-disk alert at 70% and 85%; refuse new campaigns below ~10 GB free | ops, plus a small check in the API | Ops + small code | Turns an outage into a warning | Low |
| — | Keep Kafka off on one box (already off) | `BUS_DRIVER` | Config | Avoids 42 B × 3 d = 12.6 GB | none |

Recommended order: **1, 2, 3 and 9 before any volume** (script, migration, config). Then 4 and 5. Decide between 7 and 8
before the floor starts on 13 May 2027. Lever 6 can wait until Postgres size matters.

### 5.1 Disk each scenario needs (C, API path, mean rates)

Standing size; "provision" = standing ÷ 0.8 (keeps 20% free) + 10 GB of merge headroom. Backups are assumed off the box.

| Scenario | Day 30 | Day 90 | Day 132 (12 May) | Day 365 | Provision for a year |
|---|---|---|---|---|---|
| Today (`messages` 90 d, `message_events` 90 d, `server_log` 365 d), the delete frees disk | 246 | 713 | 802 | 1,296 | **1.6 TB** |
| Today, the delete frees nothing, or the 365-day legal floor | 246 | 713 | 930 | 2,134 | **2.7 TB** |
| 30 days for `messages`, `message_events`, `server_log` (legal only before 13 May 2027, or with `MESSAGE_LOG_LEGAL_MIN_DAYS=0`) | 246 | 277 | 299 | 420 | 0.54 TB |
| 90 days for all three | 246 | 713 | 734 | 856 | 1.1 TB |
| Legal floor 365 d + `message_events` 7 d + `server_log` 180 d | 186 | 496 | 713 | 1,622 | 2.0 TB |
| `messages` 90 d + levers 2–4 | 137 | 357 | 383 | 528 | 0.67 TB |
| Legal floor 365 d + levers 2–4 | 137 | 357 | 511 | 1,366 | 1.7 TB |
| Legal floor 365 d + levers 2–4 + tiering (lever 7) | local ≈ 49 GB ClickHouse + ledger: ~65 | ~96 | ~118 | ~240 | **~310 GB local** + bucket (1.2 TB/yr) |

The Postgres ledger alone is 190 GB a year in every row above, unless lever 6 is done.

---

## 6. Where the earlier estimate was wrong

The earlier analysis, the side-session `storage-analysis.md` of 21 Dec, worked mostly from the campaign run and from
the schema.

| Point | Earlier (estimate) | Measured now (API path) | Consequence |
|---|---|---|---|
| ClickHouse `query_log` | 86 B/msg, 26–34 GB standing, "the biggest single item" | **4.0 B/msg**; all system logs together 12.5 B, so **3.8–5.0 GB** standing | Not the main problem on the API path. The 86 B is real on the campaign run but unexplained (§1.3). |
| `server_log`, API sends | 10 + 12.2 = 22 B/msg | **16.0 B/msg** (2.3 lines per message, ~7 B each) | 0.6 GB/day less |
| Postgres per message | 0.6 B/msg, ~22 GB a year | **5.4 B/msg** on the API path (ledger 5.2: one charge per ~75 messages, not per 500); **~190 GB a year**, kept for ever | Postgres is a real long-term item, and every dump carries it |
| `message_events` | 24 B, 4 rows | **26.1 B, 3.3 rows** (30% read, not 100%) | ≈ same |
| `messages` | 31 B | **30.5 B** | confirmed |
| `message_refs` | 18 B | **18.5 B** mean, rising 7 → 26.5 B per crore as RocksDB grows | confirmed on average; not stable |
| Raw disk written while sending | ≈ 300 B/msg | **113 B/msg** whole VM without Kafka (`chdata` 124 B) | Bursts are smaller than feared |
| Disk full | during day 4; trouble day 3 | API path: **5.6 days; trouble after 4.3** | ~1.5 days more, still under a week |
| Backup temp export | ≈ 1.3 KB/msg | **940 B/msg** | As deployed, the 30 s limit kills the export first: a failed backup and a partial export leaked each night. Without that limit, it would fill the disk on night 1. |
| Standing at day 30 | 230–240 GB | **246 GB** | close |

---

## 7. Recommendation for 1 January

1. **Do not run 10 crore a day on the present 99 GB disk.** 56 GB free lasts under 6 days, about 4 with merge headroom.
2. **Provision a dedicated data volume of at least 1 TB (NVMe)** for `chdata` and `pgdata`, separate from the root disk
   that also holds the other services. On today's settings it holds until about **7 May 2027**. With levers 2–4 (one
   migration, one config file, one small code change) it holds until about **31 Aug 2027** (C, §3.3, keeping 20% free
   plus 10 GB).
3. **Before the first high-volume night**: replace the backup (lever 1) with an off-box bucket. Budget about 7–8 GB a day
   of incremental ClickHouse backup plus the Postgres dumps. Add the free-disk alert (lever 9).
4. **Before 13 May 2027** (legal floor, 365 days): on today's schema the floor means **2.0–2.1 TB a year** at
   10 crore/day (1.2–1.4 TB with levers 2–4). Choose between object-storage tiering (lever 7, config + migration) and
   the compact outcome store (lever 8) by about June. Otherwise the 1 TB volume must grow to ~2.5 TB by the end of 2027 (2,006 GB ÷ 0.8 + 10).
5. If only 500 GB can be had on 1 Jan, it lasts until about **18 Feb 2027** on today's settings, or about
   **14 May 2027** with levers 2–4.

---

## 8. Not covered by these measurements

These add-ons were not exercised by the run, so the earlier estimates (E) still stand. Each of them, at full volume,
fills the disk within about a day:

- customer webhook endpoints, about 700–750 B per message per endpoint in Postgres, kept 365 days;
- `Idempotency-Key` on API sends, about 550–700 B, kept 24 h;
- `{{link}}` short links, about 350 B, kept for ever;
- new contacts per send, 735–800 B, measured in the campaign run.

Also:

- **Ledger rows depend on batching.** The run sent at about 2,100/s for 4 tenants. A lower rate or more tenants means
  smaller coalesced batches and more `wallet_ledger` bytes per message.
- **The RocksDB size had not settled.** Its rate rose over crores 2–5, and nothing reached the 50-h TTL during the run.
- **The 3-day TTL on system logs was not seen to act** within the 6.7-hour run.

---

## 9. Method

Each `storage/after-crore-NN.txt` holds the following, taken when crore NN ended:

- ClickHouse active parts by table (`sum(bytes_on_disk)`, rows, uncompressed);
- inactive parts;
- `system.tables.total_bytes` for `message_refs`;
- Postgres table sizes, `pg_database_size` and WAL;
- ledger rows by type;
- `du -sb` of the docker volumes `relay-local_chdata`, `_pgdata` and `_media`;
- `df` of the VM.

For every pair of consecutive snapshots, (newer − older) ÷ 10,000,000 gives bytes per message. min, median and max are
taken across those pairs. The "mean" is (after-crore-05 − after-crore-01) ÷ 40,000,000.

`storage/at-87lakh.txt` is cumulative over earlier runs and is not used for rates (see `runs-airtel-2026-12-21/README.md`).

Projections: standing(N days) = Σ over stores of rate × 10⁸ × min(N, the store's retention), plus the measured flat
items (inactive parts 2.1 GB, WAL 0.9 GB, journal 0.25 GB). System logs are counted at 4 days, to allow for the TTL
merge.
