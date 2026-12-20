# 500 crore messages a day: methods, sizing, hardware

20 Dec 2026. Figures marked **measured** come from the local copy of production (OrbStack, 2 vCPU / 8 GB) on branch
`integration/hardening`; everything else is derived from them and labelled. The core-scaling measurement (2 → 4 → 8
vCPU) is in §5 when it has run.

## 1. The target in messages per second

| 500 crore/day | Rate | Note |
|---|---|---|
| Average over 24 h | 57,870 msg/s | |
| Busy hour (≈3× average) | 173,611 msg/s | peak factors from `../hardening-2026-12-20/india-volume-2026.md` (inferred from analogues) |
| Minute peak (≈12×) | 694,444 msg/s | OTP bursts, festival campaigns |
| Delivery receipts | same rate again (SMS: 1 per message; RCS: 2–3 webhooks per message — delivered, read) | the receive side is as big as the send side |

For scale: all commercial SMS in India is ~273 crore/day (TRAI, Apr–Jun 2026); all business RCS ~12 crore/day.

## 2. What one message costs today (measured)

10 campaigns × 1 lakh at **22,280 msg/s** on 2 vCPU: API 0.66 core, ClickHouse 0.81, Postgres 0.24, Redis ~0.
That is **≈77 µs of CPU per message end to end**: API ≈30 µs, ClickHouse ≈36 µs, Postgres ≈11 µs.

| Rate | API cores | ClickHouse cores | Postgres cores | Total cores at 100% | At a 70% target |
|---|---|---|---|---|---|
| 57,870/s (average) | 1.7 | 2.1 | 0.6 | 4.5 | 6.4 |
| 173,611/s (busy hour) | 5.2 | 6.3 | 1.9 | 13.4 | 19 |
| 694,444/s (minute peak) | 21 | 25 | 7.6 | 54 | 77 |

(Derived; assumes cost per message stays constant as cores are added — §5 measures that.)

Design consequence: don't buy for the minute peak. Bulk campaigns are queued work and can be paced to the
busy-hour capacity; only OTP/transactional traffic needs instant capacity, so it gets its own lane (§3 item 9).
Sized for the busy hour plus an OTP lane, **≈20–30 cores of compute across several machines** covers 500 crore/day.

## 3. Techniques, and where Relay stands

The goal on every core: never wait on another core, never pay one system call / one database round trip / one
lock per message. Go schedules goroutines over all cores (GOMAXPROCS follows the container's CPU quota since Go
1.25), so "multithreading" in Relay means: enough independent work, no shared bottleneck, and batching.

| # | Technique | What it means | Relay today (branch) | Still to do for 500 crore |
|---|---|---|---|---|
| 1 | **Partition, share nothing** | Split work by key (operator bind, tenant, campaign) so each core/node owns its slice and needs no lock with others | Per-bind windows and token pacing; coalescer sharded per tenant; campaigns run independently (32 at once) | Across nodes: Kafka partitions keyed by tenant/bind + bind leases (built, off) so each node owns its binds |
| 2 | **Batching** | One round trip for many messages | Pages of 500; one ledger tx per page; group-commit ClickHouse writer (≤50k rows/insert); late outcomes 2,000 per batch; journal group fsync | Bulk customer API (many messages per request); bulk carrier calls where carriers offer them; batched webhooks |
| 3 | **Pipelining** | Prepare the next unit while the last waits on I/O | 2 pages in flight per campaign; windowed SMPP (100 in flight per bind) | Deeper RCS pipelining (today 8 HTTP requests per page) |
| 4 | **Fewer system calls** | Coalesce writes, reuse connections | SMPP writes coalesced into one `write(2)` (was 16.6% of CPU); keep-alive HTTP for RCS | HTTP/2 multiplexing to carriers; `writev` for webhook fan-out |
| 5 | **Lock-free / low-contention sync** | Atomics, channels as semaphores, per-shard locks, fixed lock order | Atomic queue ownership (coalescer), channel tokens for TPS, wallet rows locked in currency order | Avoid any process-wide mutex on the hot path as cores grow (verify with mutex profile at 8+ cores) |
| 6 | **Bounded worker pools + back-pressure** | Fixed goroutines per resource; refuse early when full | Window-sized pool per bind; bounded queues | Answer 429 when queues are full instead of blocking (review finding, open) |
| 7 | **Allocation / GC discipline** | Pointer-free caches, reuse buffers, precompute per template | Pointer-free recent-sends (GC pause 15.6 → 1.6 ms); GSM table encoding; per-template caches; PGO | GOMEMLIMIT per node size; sync.Pool for PDU buffers if profiles show it |
| 8 | **Idempotent at-least-once** | Retries without duplicates, so nodes can fail over | Deterministic dedup tokens (ClickHouse), idempotency claims (API), refund-once table, bind-lease fencing epochs | Kafka idempotent producer + consumer dedup (built, off) |
| 9 | **Separate lanes** | OTP/transactional never wait behind bulk | Priority vs bulk tokens per bind | Separate queues/partitions and node pools for OTP vs bulk |
| 10 | **Separate the databases** | API, ClickHouse and Postgres compete for the same 2 cores today | One box | Each on its own machines; ClickHouse is the largest consumer (36 µs/msg) |
| 11 | **Write less** | Storage CPU and bytes scale with what you write | 239 → ≈145 B/msg; no double writes | Outcome store: 0.189 B/msg (measured) — also removes most ClickHouse CPU |

## 4. Storage at 500 crore/day

| Design | Bytes/msg | Per day | Legal year (DPDP: ≥ 1 year) |
|---|---|---|---|
| Today | 239 | 1.2 TB | 436 TB |
| Branch `integration/hardening` | ≈145 | 725 GB | 265 TB |
| Lean per-message schema (storage lab) | ≈40 | 200 GB | 73 TB |
| **Outcome per message (built, measured)** | **0.189** | **945 MB** | **345 GB** |
| Realistic mix incl. API/OTP to new numbers (≈1.5 B) | 1.5 | 7.5 GB | 2.7 TB |

Only the outcome-store design makes 500 crore/day cheap to keep; it needs the next phase (deterministic ids, frozen
audience snapshots, per-recipient keys).

## 5. Does adding cores help? (measured on this Mac: Apple M5, 10 cores, 32 GB)

Same branch (`test/rcs-merged`), fresh local stack, fake operator 30 ms (SMS, 32 binds × window 100) and fake
TrustSignal 50 ms (RCS, delivery + read webhooks). Real VM size verified afterwards (an OrbStack resize lands one
restart late, so the labels in `runs/scaling/` are shifted; the table uses the real sizes).

| VM (real) | Container limits | SMS 10 campaigns | RCS sends | RCS webhooks | Busiest |
|---|---|---|---|---|---|
| 2 vCPU / 8 GB | production | 25,951–26,703 msg/s | 8,143–8,185/s | 9,322–9,673/s | ClickHouse ~0.85 core, API ~0.6 |
| 4 vCPU | scaled ×2 (ClickHouse 3 CPU / 4 GB) | 26,709 msg/s | 8,709/s | 11,102/s | API 0.9–1.0, ClickHouse 1.0–1.3 |
| 8 vCPU | production (ClickHouse 1.5 CPU) | 13,157 msg/s with **30** campaigns | — | — | Postgres peaks 7.7 cores (contact paging), ClickHouse at its cap |

**Answer: a bigger single box barely helps** (SMS flat, RCS webhooks +15%). The limits are the work the pipeline
keeps in flight (2 pages per campaign; RCS 512 in flight per unpaced account) and the databases sharing the box —
and 30 simultaneous campaigns make Postgres the bottleneck (new finding: contact paging under many campaigns).
So 500 crore is reached by **more servers with the databases on their own machines**, not by one larger VPS.
Measured per 2-vCPU application node: **SMS ≈26,000 msg/s; RCS ≈8,200 sends/s and ≈9,700 webhooks/s (≈4,800
messages/s fully settled with delivered + read).**

## 6. Hardware options (prices checked 20 Dec 2026; verify before buying)

| Option | Size | Price/month | Fit |
|---|---|---|---|
| Hostinger KVM 8 (largest VPS) | 8 vCPU / 32 GB / 400 GB | $25.99 promo, $49.99 renewal ([plan table](https://www.hostinger.com/pricing/vps-hosting)) | cheapest; shared vCPU; several needed |
| AWS c8g.4xlarge, Mumbai | 16 vCPU / 32 GB | ≈$315 on-demand ([cloudprice](https://cloudprice.net/aws/ec2/instances/c8g.4xlarge)) | in India (CERT-In logs, data); elastic for peaks |
| Hetzner AX102 dedicated | 16 cores / 128 GB / 2×1.92 TB | ≈€259 + €129 setup ([Hetzner](https://www.hetzner.com/dedicated-rootserver/ax102)) | cheap per core; outside India |

Indicative layout for the busy hour (≈19 cores at 70%) with failover, using 16-vCPU machines: 2 app/edge nodes,
2 ClickHouse nodes (+3 small Keepers), 2 Postgres (primary + replica), 3 Kafka brokers — about 9 machines; on AWS
Mumbai on-demand that is in the low thousands of dollars a month (estimate; savings plans cut it). With the outcome
store, ClickHouse shrinks to the smallest part.
