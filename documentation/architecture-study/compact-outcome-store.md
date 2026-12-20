# Compact outcome store: megabytes per day, implemented and measured

20 Dec 2026. Code: branch `feat/compact-outcome-store` (worktree `SMS-BE/.worktrees/compact-outcomes`,
not pushed): `internal/outcomes` (port + two ClickHouse adapters, unit tests) and `cmd/outcome-bench`.
Raw output: `compact-outcome-store-bench-1cr.txt`.

## Result (1 crore realistic messages, one simulated day, local ClickHouse 24.8)

| Messages per day | **Outcome per message (default)** | Exceptions only | Lossless floor | Today's design |
|---|---|---|---|---|
| 4 crore | **7.6 MB** | 6.8 MB | 4.5 MB | 3.5–6 GB |
| 10 crore | **18.9 MB** | 17.1 MB | 11.2 MB | 9–15 GB |
| 100 crore | **189 MB** | 171 MB | 112 MB | 88–150 GB |
| 200 crore | **379 MB** | 341 MB | 224 MB | 176–300 GB |
| 300 crore | **568 MB** | 512 MB | 335 MB | 264–450 GB |
| 400 crore | **757 MB** | 683 MB | 447 MB | 352–600 GB |

0.189 bytes (1.5 bits) per message for the default; the information floor of this outcome mix is 0.891 bits
(Shannon entropy, measured on the same data): no lossless format can go below it. Per message delivery
minute adds 0.39 B (floor 0.28 B): 391 MB/day at 100 crore, so it is kept for 90 days only (column TTL)
and the permanent record is the outcome.

Data: 785 sends (log-normal sizes), 90.0% delivered, 6.0% undelivered over 30 receipt codes (Zipf),
2.5% expired, 1.0% rejected (4 submit codes), 0.5% refused at our gate; delivery 75% within a minute,
2% after an hour. Failures are random (worst case); real failures cluster and compress better.

## No duplicates, proven in the run

10,000,000 rows → same batch retried with the same token (server drops it) → same messages written again
under a new token → merge: **10,000,000 rows**. Bitmap adapter: 10,000,000 members. Lookups through both
adapters return the same outcome.

## Designs measured (bytes per message, 1 crore unless noted)

| Design | B/msg | Note |
|---|---|---|
| Column `(send, seq)`, outcome ZSTD(22) | **0.189** | default: one self-contained row per message |
| Exceptions only (failed messages; delivered = missing row of a finished send) | 0.171 | needs a "send finished, N positions" marker |
| Same column, ZSTD(9) | 0.225 | 10 lakh run |
| Ordered by `(send, outcome, seq)` | 0.299–0.433 | gaps between failures cost more than runs save |
| T64 + ZSTD(19) | 0.338 | 10 lakh run |
| Roaring bitmaps per send and outcome (`groupBitmap`) | 0.436 | duplicate-free by construction, but larger |
| Delivery minute, per message | 0.391 | floor 0.282 |

## What one row is

`send UInt64` (campaign, or a tenant's API stream for a day) · `seq UInt32` (position in the frozen
audience / API counter) · `day Date` · `outcome UInt16` = status (4 bits) + reason id (12 bits; the raw
operator code is stored once in a dictionary) · `delivery_minute UInt16` (90 days). Engine
`ReplacingMergeTree ORDER BY (send, seq)` with `insert_deduplication_token` per batch.

Everything else a message has is stored once with its send (see `message-data-model.md` §2).

## What it can answer

"Was message (send, seq) delivered?" yes · "why not?" yes (reason → raw code) · "when?" to the minute for
90 days, then no · "what text, to whom?" yes, rebuilt from the send's frozen audience snapshot and template
version · per-campaign counts yes.

## Not done yet (needed before production writes here)

1. Deterministic message identity `(send, seq)`: campaigns page a frozen audience snapshot; API sends take a
   per-tenant-day counter. Today's ids are random UUIDs.
2. Frozen inputs: audience snapshot, template version and rate-card version saved at launch.
3. Settlement writes the final outcome through `outcomes.Store` (and the reason dictionary is persisted).
4. Hot tier (in-flight, refs, minute) separate from this permanent tier.
These touch the send path (`sendOne`, `planMixedBatch`, `prepareBatch` must agree), so they follow the
architecture plan rather than land beside five sessions editing that path today.
