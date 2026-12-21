# Relay as it runs: architecture, Kafka, every machine we tested, and its throughput

Written 21 Dec 2026 against `b597a22`, the commit production runs (`/healthz` on
https://srv2130239.hstgr.cloud reported it that day). It supersedes the throughput figures in
`hundred-crore.md` where they differ. Labels: **measured** (a run in the repo), **calc** (our
arithmetic), **not built**, **off**.

## 0. Short answers

- **Kafka is built and merged, but off in production.** The production server runs four Relay
  containers (API, Postgres, ClickHouse, Redis) and no Kafka; its environment sets no `BUS_` or
  `KAFKA_` variable, so `BUS_DRIVER` keeps its default `local` (checked on the server 21 Dec 2026).
  Switched on, Kafka receives a copy of each settled message and nothing reads it yet. Kafka was
  switched on only on the test twin (§3).
- **No load test has run on the production server itself.** Every number here comes from copies of
  production on the team's Mac (Apple M5): OrbStack's VM, and a Debian 13 twin sized like Hostinger.
- **SMS:** one 2-vCPU copy carried **22,196–22,280 msg/s** for ten campaigns (8 binds) and
  **25,951–26,703 msg/s** with 32 binds, against a simulated operator answering in 30 ms, each bind
  with a window of 100 (production's default is 10). 4 vCPU did
  not raise it (26,709). Real operators' TPS per bind is far lower, so the binds set the pace.
- **RCS:** on the Hostinger-sized twin (2 vCPU / 8 GB, Kafka on), **1 crore RCS messages** sent,
  delivered and read with 0 errors: **2,257 msg/s end to end, 2,396–3,034 settled/s per round**, the box
  at 1.85 of 2 cores. At 4 vCPU / 16 GB: **4,252 settled/s** on ~2.7 cores, with 1.1% failures from a
  bug since fixed (`cdc0afc`) and the Mac's network as the limit.
- **Cost per core (measured):** ~1,500–1,600 fully settled RCS messages a second per busy core, on 2
  and 4 vCPU alike.

## 1. The architecture at `b597a22`

One Go process, `control-api`, runs everything: the HTTP API, the send pipeline, the SMPP binds, the
RCS accounts, settlement and every worker. Postgres keeps money and records, ClickHouse keeps messages,
Redis keeps counters, local disk keeps the journals. nginx is the only public door.

### 1.1 Send path
`POST /v1/messages` → idempotency key claimed first, bound to a hash of the body
(`internal/store/idempotency.go::ClaimIdempotencyKey`) → Coalescer (8 workers, batches of up to 1,000)
→ checks and gate → money held (`charge`; a page's hold recorded in `pending_holds` until its rows land)
→ ClickHouse rows `queued` → send journal fsync → **the caller is answered** → route → carrier.
Campaigns: pages of 500, 2 in flight per campaign, 32 campaigns at once.

### 1.2 SMS out
Each `connections` row is one bind with its own `max_tps` (a ticker, no saved burst) and window
(default 10; bulk gets window − 1; a boot warning when window ÷ 100 ms is below `max_tps`,
`internal/connector/smpp_window.go`). A worker pool sized to the window; PDUs written with one
`write(2)` per batch. Binds of a carrier are used in equal turns (not weighted by TPS), all at once.
Throttled (0x58) or queue full (0x14): 6 retries, 250 ms doubling to 4 s, then refunded.

### 1.3 RCS out (rebuilt in `feat/rcs-throughput`, merged)
- **Several accounts per carrier.** Each account lists the agents it serves; accounts sharing an agent
  split it in proportion to their TPS (`internal/connector/rcs_router.go::RCSRouter`; migration
  `00105_rcs_connections_per_carrier.sql`).
- **A rate limiter per account** at its contracted TPS, with burst settings (`max_tps`,
  `burst_percent`, `burst_window_seconds`, migration `00104_rcs_connection_rate.sql`). Defaults when unset: Airtel 40, Jio 200,
  others unpaced (`internal/connector/rcs_limiter.go::DefaultRCSRate`).
- **In-flight per account**, shared by all campaigns, OTP first: TPS × measured round trip × 1.5,
  between 4 and 2,048, or 512 when unpaced (`internal/connector/rcs_slots.go::inFlightFor`).
- **Throttled (429 / Retry-After) is retried, not refunded:** 250 ms doubling to 30 s (or the carrier's
  Retry-After, at most 5 min); inline for 5 s, then a retry queue (up to 200,000 messages) until 6 h
  after creation or the message's TTL (`internal/connector/rcs_account.go`).
- **A send whose reply is lost is not refunded at once** (`cdc0afc`): it stays `submitted` with its
  hold and is never sent again; `carrier_unreachable` only when the request never left Relay. **Gap at
  `b597a22`:** its delivery webhook cannot settle it (no carrier ref is kept for a `submitted` message,
  and `submitted` → `delivered` is not a legal transition), so the reconciler expires and refunds it
  after ~48 h even if it was delivered. **Fixed on branch `fix/rcs-smpp-settlement`** (in production once
  merged): Jio, Vi and Google take Relay's own id, so a lost reply keeps it as the ref and the webhook
  settles `submitted` → `delivered`/`undelivered`. Airtel and TrustSignal issue their own id in the lost
  reply and accept none of ours, so theirs still expire (`internal/connector/rcs_send_outcome.go::SubmitTimeout`).
- **Which path production uses:** the paced, multi-account router above, built from `rcs_connections`
  rows. With `RCS_VENDOR` (or one carrier's credentials in the environment) set, a single gateway sends
  unpaced, 8 at a time, and a 429 is refunded at once; production sets neither (checked 21 Dec 2026).
- **Limits are per process:** the limiter is in memory (`rcs_limiter.go`); two nodes would each send the
  full TPS. An Airtel agent belongs to one customer id, so more Airtel throughput means more agents or a
  higher grant, not more accounts for the same agent.

### 1.4 Delivery reports
- **SMS:** `deliver_sm` → receipt log on disk (fsync) → acknowledged → Settler in batches via the
  in-memory recent sends, then `message_refs`.
- **RCS:** each webhook is appended to the same receipt log and answered 200 once on disk, or 503 after
  5 s so the carrier retries (`internal/api/carrier_webhooks.go::Server.queueRCSDelivery`); then settled
  in batches like SMS. nginx gives carrier webhooks their own zone: 2,000 a second per address, burst
  4,000, no connection cap (`deploy/nginx/relay-api.conf`).
- Refunds are idempotent: one `message_releases` row per refunded message (migration `00098`).
- The reconciler walks forward from a saved position in 15-minute slices (`reconciler_watermarks`,
  migration `00101`); no message falls out of its band.

### 1.5 Storage
ZSTD on every ClickHouse column (`db/clickhouse/015_zstd_codecs.sql`); a standard SMS receipt is stored
as an empty string and rebuilt on read. Measured: ~165 bytes a message for SMS on realistic traffic,
**115–127 bytes a message for RCS** (twin). Postgres: ~0–1 byte a message for RCS, plus up to ~1 KB for
tenants with webhooks and idempotency keys (estimate).

### 1.6 Kafka and several nodes (built, off)
- `internal/bus`: one interface (`Bus`) with a local in-memory adapter and a Kafka adapter (franz-go,
  acks from all in-sync replicas, idempotent producer, zstd). Topics: `sends.accepted`,
  `sends.submitted`, `receipts.raw`, `messages.settled`, `webhooks.out`, each with a dead-letter topic,
  plus two compacted ones (`internal/bus/bus.go::Catalogue`).
- **What is used:** only shadow publish. With `BUS_DRIVER=kafka` and `BUS_SHADOW_PUBLISH=true`, each
  settled message is copied to `relay.messages.settled` (no phone number or text), batches of 500 every
  50 ms; if Kafka is down the copies are dropped and counted, and sending is unaffected
  (`internal/bus/shadow.go::Shadow`, `cmd/control-api/multinode.go`).
- **What is not built:** no code consumes from Kafka; sends, receipts and webhooks never pass through
  it. `NODE_ROLE` other than `all` and `BIND_LEASE_MODE=table` are refused at boot. So exactly one node
  may own the binds and RCS accounts: Relay is still one process on one server.
- **Production:** `deploy/docker-compose.yml` has no Kafka service, the deploy workflow uses only that
  file, and the server's environment sets no bus variable. The cluster definition (3 KRaft brokers,
  replication 3, min in-sync 2, 24 partitions, 72 h retention) and the staged plan are in
  `deploy/multinode/` (`RUNBOOK.md`: stages 0–3 ready, stage 4 "several app nodes" not built).

## 2. Production hardware and limits

| | Production (Hostinger) |
|---|---|
| CPU | 2 vCPU, AMD EPYC 9354P |
| RAM | 8 GB |
| Disk | 99 GB, 56 GB free (21 Dec 2026) |
| API container | 1,536 MB, `GOMEMLIMIT` 1200MiB, `GOGC` 200, no CPU cap |
| Postgres | 2 GB, `shared_buffers` 512 MB |
| ClickHouse | 2 GB, 1.5 CPUs |
| Redis | 192 MB, 0.5 CPU, `maxmemory` 128 MB |
| Kafka | not running |

**Disk is a real limit:** at 115–165 bytes a message, 100 crore a day writes 115–165 GB a day (calc),
more than the free disk; 10 crore a day RCS writes ~12 GB a day, about 4–5 days of free disk at the
tenants' minimum retention of 30 days. The compact outcome store design is not wired in.

## 3. Every machine we tested

All on the team's Mac (Apple M5, 10 cores, 32 GB). The simulated SMS operator answers in 30 ms,
receipts after 2 s, 5% undelivered; every SMS run used binds with a **window of 100** and `max_tps`
12,500 per bind (the window is `cmd/loadtest`'s default; the TPS was set by flag in those runs, per their JSON configs) — the window ten times production's default window of 10, which at
30 ms caps 8 binds near 2,667/s. The operator never throttled. The simulated RCS
carrier (TrustSignal-style) answers in 50 ms and sends delivered then read webhooks; 0% failures.

| Machine | Container limits | Code | Test | Result (measured) | Source |
|---|---|---|---|---|---|
| OrbStack VM, **2 vCPU / 8 GB** | production | `41f56a0` | SMS 1 campaign × 2 lakh; 10 × 1 lakh; sustained 30 lakh | 2,406–3,410; 12,044–16,498; 15,121 submit / 14,969 settle | `throughput-study/REPORT.md` §2.2, §10.1, §11.3 |
| same | production | `d0828a9` | SMS 1 × 2 lakh; 10 × 1 lakh | 10,736; 18,694 | REPORT.md §11.3 |
| same | production | `integration/hardening` final (now merged) | SMS 1 × 2 lakh; 10 × 1 lakh (8 binds); API 6,000/s | 14,580; 22,196–22,280; 0 errors, p50 39 ms, p99 235 ms | `hardening-2026-12-20/REPORT.md` §4 |
| same | production | `test/rcs-merged` | SMS 10 × 1 lakh, **32 binds** | 25,951–26,703 | `rcs-scale-2026-12-20/capacity-500-crore.md` §5 |
| same | production | `test/rcs-merged` | RCS 10 × 1 lakh | 8,143–8,185 sends/s, 9,322–9,673 webhooks/s, ~4,800 settled/s | same §5; `rcs-scale-2026-12-20/REPORT.md` §3 |
| OrbStack VM, **4 vCPU** | ×2 (ClickHouse 3 CPU / 4 GB) | `test/rcs-merged` | SMS 10 × 1 lakh; RCS 10 × 1 lakh | 26,709; 8,709 sends/s, 11,102 webhooks/s | capacity-500-crore.md §5 |
| OrbStack VM, **8 vCPU** | production | `test/rcs-merged` | SMS **30** campaigns | 13,157 (Postgres peaked at 7.7 cores paging contacts) | same §5 |
| Debian 13 twin, **2 vCPU / 8 GB**, **Kafka on** | production + Kafka 1.25 GB | `e2f1784` | RCS 1 × 1 lakh; 10 × 1 lakh | 4,811 sends / 4,302 settled; 7,129 sends / 3,922 settled, 7,844 webhooks/s | `rcs-real-capacity/REPORT.md` |
| same | same | `e2f1784` | **RCS sustained 1 crore** (10 rounds of 10 × 1 lakh) | **2,257/s end to end; 2,396–3,034 settled/s per round**; 0 errors; box 1.85 of 2 cores (API 0.52, ClickHouse 0.57, Postgres 0.26, Kafka 0.14); 5.2 of 8 GB | same |
| Debian twin, **4 vCPU / 16 GB** | ×2 (API 3 GB, ClickHouse 4 GB, Postgres 4 GB, Kafka 2.5 GB) | `e2f1784` + pacing | RCS 10 × 1 lakh, account paced at 15,000 TPS | **4,241 sends / 4,252 settled/s**, ~2.7 of 4 cores; 1.1% `carrier_unreachable` (bug fixed in `cdc0afc`); the Mac's network path was the limit | same, "Scaling to 4 vCPU" |
| Debian twin, 2 vCPU / 8 GB | production + Kafka | `b597a22` (inferred) | RCS paced: 10 × 10k at a **300 TPS** cap; 1 × 6k at a **40 TPS** cap | 299/s (one second at 304); 39/s (never over) — with no burst set the limiter refills at TPS − 1 by design; webhooks p99 15 ms / 11.5 ms | `rcs-real-capacity/runs-2026-12-21/` (in the main checkout; not yet on GitHub) |
| same | same | `b597a22` (inferred) | **second RCS sustained 1 crore**, after the paced runs | 3,185/s end to end (3,139 s); 3,353–4,676 settled/s per round, falling round by round; box 1.78–1.88 cores. **Not yet written up or on GitHub; a further crore was still running** | same folder (`sustained-summary.txt`) |

**What the bigger machines showed:** SMS stayed flat at ~26,700 msg/s from 2 to 4 vCPU (32 binds; the
jump from 22,280 on 8 binds came from the binds, not the machine); RCS webhooks rose ~15% on the Mac
and settled messages rose with cores on the twin (~1,500–1,600 per busy core on the `e2f1784` twin with
Kafka on and test contacts created each campaign; the newer `b597a22` run implies ~2,100).
The limits are the work kept in flight and the databases sharing one box; 30 campaigns made Postgres
the bottleneck. More cores in one box help little; more boxes need the process split (not built).

**Not yet tested:** a load test on the production server (EPYC vs M5); above 4 vCPU with the carrier
simulator on another machine; two or more nodes with Kafka sharing work; a day of accumulated data;
SMS and RCS together; SMS with Kafka on; real operator throttling; RCS failure injection.

## 4. What one box carries a day (calc from §3)

| Channel | Rate | 24 h | 11 h (SMS promo) | 15 h (RCS promo) |
|---|---|---|---|---|
| SMS, 2 vCPU, 8 binds | 22,280/s | 192 crore | 88 crore | — |
| SMS, 2 vCPU, 32 binds | ~26,000/s | 225 crore | 103 crore | — |
| RCS, twin 2 vCPU, end to end | 2,257/s | 19.5 crore | — | 12.2 crore |
| RCS, twin 2 vCPU, per round | 2,396–3,034/s | 20.7–26.2 crore | — | 12.9–16.4 crore |
| RCS, twin 4 vCPU | 4,252/s | 36.7 crore | — | 23.0 crore |

These are Relay's own ceilings against simulated carriers. Real throughput is the lowest of these, the
operators' grants (Airtel SMS 500–600 TPS per connection; Airtel RCS 40 per customer id by default,
200–300 quoted; Jio RCS ≥200 per account), the disk (§2) and Google's promotional caps.

**100 crore a day:** SMS fits one 2-vCPU box over 24 h by Relay's measured rate (with ≥24–31 binds at
500 TPS if Airtel's TPS is per bind); RCS needs ~4–5 boxes at the twin's measured rate (calc:
11,574 ÷ 2,400–3,000), which needs the process split, and storage beyond one 99 GB disk.

## 5. What remains true from earlier docs, and what changed

Still true: SMS window default 10 and equal round robin; SMPP throttle retries then refund; ACCEPTD and
ENROUTE receipts settled as failures; receipts for segments 2+ unmatched; Airtel BILLING_CATEGORY_UPDATE
ignored; the failure reasons' `customer_visible` flag never applied; API budget 25,000/s per tenant.
(ACCEPTD/ENROUTE and BILLING_CATEGORY_UPDATE are fixed on branch `fix/rcs-smpp-settlement`: intermediate
receipts settle nothing, and an outbound billing update settles delivered.)

Changed since `2c4ddcb`: RCS limiter, retries, several accounts, batched webhooks, the nginx zone, lost
replies kept, idempotency claimed first, refunds idempotent, the reconciler's watermark, ZSTD storage,
the merged hardening branch, and the Kafka bus (off).
