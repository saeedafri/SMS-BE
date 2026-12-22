# How small can a message get? Compression experiments (PARTIAL)

Written 22 Dec 2026. **Status: paused.** The coordinator stopped the work before any experiment table was
created, because a throughput test was running on the same local ClickHouse. No `exp` database exists, no copy,
no OPTIMIZE, and no query was killed (none of mine was running). Everything below is either a read-only
measurement of the live local tables, arithmetic on those measurements, or reading code. The experiments in §5
are **pending**.

Labels: **M** measured (read-only query on local ClickHouse 24.8.14, `sms.*`, 22 Dec ~04:20 IST, during a running
load test); **C** computed from M; **R** read from code; **E** estimate or theory, not measured.

At 10 crore messages a day, **1 B per message = 100 MB a day**. "Megabytes a day" therefore means well under
1 B per message.

## 1. Where the bytes of `sms.messages` go today (M)

`system.columns.data_compressed_bytes ÷ rows in active parts` (3,989,060 rows; ~4.0 M messages, almost fully merged,
one row per message). Column data only: marks, primary index and the `carrier_ref` bloom index are not included.

| Column | B/row | Note |
|---|---|---|
| `id` (UUID v4, ZSTD(1)) | **15.99** | 122 random bits: the floor is 15.25 B (E). Codecs cannot shrink it. |
| `carrier_ref` | 3.31 | Test fake: 26-char time-ordered ids (`01mady7s0w0001hwvq531s10vk`). A random vendor id would cost far more (pending, §5.2). |
| `msisdn` | 2.51 | Test numbers are nearly sequential (`+9191000000xx`). Real random numbers: ~4 B floor (32 bits, E). |
| `updated_at` | 1.58 | Equals the last of the other timestamps: derivable. |
| `delivered_at` | 1.23 | |
| `dlr_done_at` | 1.19 | Same value as `delivered_at` in the sampled rows (seen in samples; full count pending). |
| `read_at` | 0.94 | 30% of messages read. |
| `version` | 0.42 | |
| `dlr_received_at` | 0.30 | |
| `cost_minor` | 0.26 | |
| `sent_at`, `created_at` | 0.09, 0.08 | |
| 31 other columns | 0.37 together | `rendered_text` is 0.02 only because every test message has the same text. |
| **Total** | **28.1** | Matches the 31.1 B/msg (incl. marks/index) measured over the 10-crore run. |

So: **id 57%, timestamps 19% (5.4 B), carrier_ref + msisdn 21%**. Everything else is already ~0.4 B.

## 2. `message_events` (M)

12.8 M rows, **7.57 B/row**: `message_id` 4.39 (a 16-byte UUID shared by ~3.3 rows, sorted by it), `occurred_at`
2.78, everything else 0.4.

Event mix (all rows in the table, M):

| Event | Rows | Share |
|---|---|---|
| `→ queued` | 3,930,453 | 30.4% |
| `queued → accepted` | 3,922,307 | 30.3% |
| `accepted → delivered` | 3,887,677 | 30.1% |
| `delivered → delivered` (detail `read`) | 1,164,639 | 9.0% |
| `accepted → undelivered` | 19,534 | 0.15% |
| `queued → carrier_rejected` | 7,841 | 0.06% |

3.29 events per message (C). **Routine events are 90.8% of rows; failures 0.21%.**
Keeping failures only would leave ~0.007 rows/message; failures + reads ~0.30 rows/message. Without the shared-id
saving each surviving row costs more (~20–25 B, E), so roughly **0.2 B/msg (failures only)** or **~7 B/msg
(failures + reads)** against 26 B today (E; measurement pending, §5.3).

What it would break (R): the `campaign_counts_from_events` materialized view (`db/clickhouse/011`) counts campaign
progress from every transition, and the message timeline reads these rows. Dropping routine events needs campaign
counts fed another way: a code change, not config.

## 3. `server_log` (M)

358 M rows. **6.32 B/row** of column data: `duration_ms` (Float32) **3.51**, `request_id` **2.17**
(`host/random-counter`), `attrs` 0.20, the rest 0.4. About 2.3 rows per message gives the measured 16 B/msg.

Last 24 h, 331 M lines (M):

| Line | Rows | Share |
|---|---|---|
| INFO `request` | 279,978,829 | 84.5% |
| WARN `request refused or slow` (≥ 250 ms, `internal/api/observability.go:18`) | 51,223,055 | 15.5% |
| ERROR `request failed` (5xx) | 4,330 | 0.0013% |
| everything else | ~0.2 M | 0.06% |

The 15.5% "slow" share is the test box saturating: `POST /v1/messages` WARN lines have a 391 ms median. **Keeping only
errors and slow requests would keep 15.5% here (~2.5 B/msg, C), and near 0% on an unsaturated box.** The cost is
the audit trail: `db/clickhouse/012` keeps these lines as the record of who reached what, and `013` cites CERT-In and
DPDP one-year retention. That decision needs legal sign-off, not just a code change.

Cheaper, no loss (E, pending §5.4): store `duration_ms` as UInt32 microseconds or UInt16 milliseconds (Float32
mantissa noise is what costs 3.5 B), and split `request_id` into host + counter.

## 4. The compact outcome store already in the repo (R)

`internal/outcomes` (only `cmd/outcome-bench` uses it; it is **not** wired into the send path). Per message it keeps
just `(send UInt64, seq UInt32, day, outcome UInt16, delivery_minute UInt16)`, sorted by `(send, seq)`.
`outcome` packs status (4 bits) and a failure-reason dictionary id (12 bits). Anything a message repeats from its send
(tenant, sender, template, route, price, recipient from the frozen audience) is stored once per send.

Bench (`documentation/architecture-study/compact-outcome-store-bench-1cr.txt`, synthetic 1 crore, 785 sends, 90%
delivered; M on synthetic data): **0.19 B/msg outcome only (18.9 MB at 10 crore)** and **0.58 B/msg with the delivery
minute (58.1 MB)**.

What it loses compared with `sms.messages`:

- **The message UUID.** `POST /v1/messages` returns an id and `GET /v1/messages/{id}` looks it up. The id would have
  to become `(send, seq)`, which is an API contract change.
- **The recipient on the API path.** Campaigns have a frozen audience, but an API message has no snapshot, so its
  msisdn must be stored somewhere (~4 B, E).
- **`carrier_ref`.** Receipt matching still needs `message_refs` for 50 h (22.5 B/msg rolling). After that, support
  can no longer search by the operator's id.
- **Timestamps.** Only the delivery minute remains. Sent, read and DLR receive times at ms precision are gone.
- **Text, DLR raw/err detail beyond the reason id, per-message cost, read vs delivered nuance, history.** It keeps
  one status per message and no events.

It is a different product promise: an outcome ledger, not a per-message log. Adopting it means a large code change
across send, settle, the API and the dashboard.

## 5. Pending experiments (not run)

All are planned on a copy of ~20 lakh rows in a scratch `exp` database, with `max_threads=1`, OPTIMIZE on `exp` tables
only, then `DROP DATABASE exp`.

1. **Codecs on a realistic copy** (random Indian msisdn `+91[6-9]xxxxxxxxx`, random-UUID carrier_ref): all-column
   ZSTD(3/6/9), LZ4HC. Timestamps with Delta/DoubleDelta+ZSTD. T64 on version and cost. Sort orders
   `(tenant_id, created_at, id)` vs `(tenant_id, campaign_id, msisdn)`. Note: the storage lab already measured
   ZSTD(3) larger than ZSTD(1), and DoubleDelta larger, on the current sort (`db/clickhouse/015`).
2. **IDs**: UUIDv4 vs UUIDv7 (48-bit ms + random; split into hi/lo UInt64 with Delta) vs `campaign/stream + UInt32
   seq`. Theory (E): v7 still has 74 random bits, a floor of about 9.3 B. A seq under Delta should cost ~0 B.
3. **Events**: failures-only and failures+reads copies; `occurred_at` as an offset from created_at.
4. **Timestamps as offsets**: Int32 ms or UInt32 s from `created_at` for `sent/delivered/read/dlr_*`. Drop
   `updated_at` (derivable) and the `dlr_done_at` duplicate.
5. **server_log**: `duration_ms` UInt32 µs and UInt16 ms; `request_id` split.

## 6. Scenario table (what is known now)

| Scenario | B/msg | At 10 crore/day | What is lost | Change |
|---|---|---|---|---|
| Today, kept long term (messages + events + server_log + ledger) | 79 (M, 10-cr run) | 7.9 GB | — | — |
| `messages` alone today | 28.1 col data / 31.1 total (M) | 2.8–3.1 GB | — | — |
| …of which the random UUID id | 16.0 (M) | 1.6 GB | — | — |
| Events: failures only | ~0.2 instead of 26 (E) | ~20 MB instead of 2.6 GB | Timeline; campaign counts need a new feed | code, medium risk |
| Events: failures + reads | ~7 (E) | ~0.7 GB | Same | code, medium |
| server_log: errors + slow only | ~2.5 here, ~0 unsaturated (C) | 0.25 GB → ~0 | Per-request audit trail (legal question) | code, small; legal sign-off |
| UUIDv7 / seq ids, offsets, codecs | pending §5 | pending | — | — |
| Outcome store only | 0.19–0.58 (M, synthetic bench) | 19–58 MB | id, msisdn (API), carrier_ref, timestamps, text, history | large code + API contract |

Bottom line so far: **megabytes per day at 10 crore is only reachable by the outcome-store model**, which drops the
per-message record. Any design that keeps a random 128-bit id per message has a floor of about 1.5 GB/day for that
column alone (E: 15.25 B × 10⁸).
