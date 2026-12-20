# Relay architecture plan: throughput, storage, technology, roadmap

20 Dec 2026. Built from measured tests on the local copy of production, five research tracks, a reverse-engineering
study and an LLM council (sources in §9). Not legal advice; legal points are flagged for counsel.

## 1. Decisions

| Question | Decision | Why (evidence) |
|---|---|---|
| What comes first | **Correctness**: refund leak, retry double-count, RCS per-account limit, webhook pipeline | Confirmed in code; they lose or misbill money long before 100 crore (`code-fixes.md`, council) |
| Message storage model | **Store each fact once**, adopted in stages behind the `OutcomeStore` port; system of record only after the four gates in §4 | Outcome measured at 0.189 B/msg, zero duplicates (`compact-outcome-store.md`) vs 239 B today (`storage-lab.md`) |
| Megabytes per day | **Campaign traffic: yes.** Whole business: no — API/OTP to new numbers carries ≥ 7.4 B of real information per message | Shannon floor; DPDP requires the number recoverable for 1 year (`compliance.md`) |
| Message bus | **No broker on one node; Apache Kafka 4.x (KRaft, 3 nodes, franz-go, outbox) at Trigger B** | Broker adds a write and weaker default durability on one node (`architecture-research.md`) |
| Languages | **Chosen per component by benchmark, behind ports.** Go today for every tier; the SMPP edge is benchmarked Go vs Rust vs Java once it is its own process | Costs are syscalls and GC, not the language; Rust SMPP crates 0.x; Java has mature SMPP (`technology-comparison.md`, `rea-findings.md`) |
| Protocols | Customers: REST + **bulk endpoint**, batched signed webhooks, an **SMPP server** for big clients, Connect/gRPC when asked. Internal: **Kafka events + gRPC/protobuf**, no internal REST | API caps at ~6k req/s at one message per request; competitors offer bulk + SMPP (`technology-comparison.md`) |
| Pluggability | **Ports and adapters** with contract-first schemas (protobuf, AsyncAPI, OpenAPI), adapter chosen by config, and a conformance suite per port | Lets any technology replace any part without a rewrite (`technology-comparison.md` §9) |

## 2. Target architecture

```
                 customers: REST(+bulk) · SMPP server · Connect/gRPC · webhooks(batched)
                                              │
 ┌──────────────── Ingest (Go) ───────────────┴──── gate: DLT, DND, caps, balance hold ─┐
 │  identity = (send, position) · idempotency window · outbox (Postgres)                 │
 └───────────────┬──────────────────────────────────────────────────────────────────────┘
          1 node:│ fsync'd journal                3+ nodes: Kafka 4.x (KRaft, RF=3, acks=all)
                 ▼
 ┌─ Carrier port ───────────────┐   ┌─ Settlement ──────────────┐   ┌─ Notifier ──────────┐
 │ SMPP edge (binds, windows,   │──▶│ receipts → outcome         │──▶│ webhook queue,      │
 │ TPS tokens, batched writes)  │   │ (dedup by carrier ref)     │   │ per-endpoint limits │
 │ RCS adapters + per-account   │   └──────────┬─────────────────┘   └─────────────────────┘
 │ token bucket                 │              ▼
 └──────────────────────────────┘   OutcomeStore port ─▶ ClickHouse (0.19 B/msg) ─▶ Parquet on object storage
   Ledger port ─▶ Postgres (holds per page)  ·  RateLimiter port ─▶ Valkey  ·  Config/Flags  ·  Clock/IdGen
```

Phases: **1 node** (today, fix and tune) → **bigger node** (Trigger A) → **3 nodes + Kafka + separate SMPP edge**
(Trigger B) → **10+ nodes** (k8s/k3s with Strimzi, CloudNativePG, Altinity) → **cells** per tenant group at
400 crore.

Triggers (council):
- **A**: forecast peak in the 10:00–21:00 promotional window > 70% of one node's measured ceiling
  (~15k msg/s today) → scale the node up (4–8 vCPU).
- **B**: a second node is needed for capacity or for availability → split the SMPP edge, deploy Kafka.

## 3. Throughput

| Measured on 2 vCPU | msg/s |
|---|---|
| Production code, 1 campaign / 10 campaigns / API | 3,400 / 16,500 / 6,000 |
| With parallel bind fan-out + no 100 ms flush wait (being merged by another session) | 12,200 / 21,100 (CPU-bound) |
| Needed for 100 crore: average / promo peak | 11,574 / 25,253 |
| Needed for 400 crore: average / promo peak | 46,296 / 101,010 |

Untested gains still available on the same box (`code-fixes.md`, `rea-findings.md`): batched SMPP socket writes
(16.6% of API CPU), cache GSM-encoded bodies (7.3%), regex once per template (3.5%), pointer-free recent-sends
cache (GC ~12%), PGO + `GOAMD64=v3` (2–7%), columnar ClickHouse inserts (4–5%). The real external limit is
operator capacity: ~116–250 binds at 100 TPS for 100 crore; Airtel RCS 40 TPS per customer id.

## 4. Storage: what we keep, where, how long

| Tier | Holds | Format | Kept | Size at 100 crore/day |
|---|---|---|---|---|
| In flight | operator ref → message, pending holds | RocksDB / ClickHouse refs (UInt64 keys), journal | until settled (≤ 50 h) | bounded by traffic in flight |
| Outcome record (campaigns) | (send, position) → status + reason; delivery minute 90 days | `internal/outcomes` ClickHouse table, ZSTD | 1 year (DPDP r.8(3)), then aggregates | **189 MB/day** (+391 MB/day minute, rolling 90 d) |
| Audience snapshot | recipients + variables, frozen at launch, **per-recipient encryption key** | sorted UInt64 + Delta/ZSTD, content-addressed | 1 year, then erase (destroy keys) | 2.23 B per recipient ÷ list reuse |
| API/OTP record | tenant, recipient index, template, status, times | lean row (storage-lab t/g2) | 1 year | ≥ 7.4 B/msg × API share |
| Aggregates | counts and amounts per tenant/day/status | SummingMergeTree / Parquet | 8 years (GST/Companies Act) | < 1 MB/day |
| System logs | errors + sample, no per-send line | ClickHouse, **in India** | 180 days (CERT-In) | flat |

**Never store**: OTP values, a separate rendered-text copy, raw receipt text after parsing, webhook payload copies.

Totals (`storage-lab.md`, `compact-outcome-store.md`):

| Messages/day | Campaign outcomes | Realistic mix (85% campaign, lists reused 10×; 15% API) | Today |
|---|---|---|---|
| 4 crore | 7.6 MB | ~60 MB | ~10 GB |
| 100 crore | 189 MB | ~1.5 GB | 239 GB |
| 400 crore | 757 MB | ~6 GB | 956 GB |

**Gates before the outcome store becomes the system of record** (council):
1. Deterministic identity everywhere: campaigns `(campaign_id, position)`; API sends a server-assigned
   `(tenant, day, counter)` returned to the caller, with the client's idempotency key mapped to it for 24–48 h.
2. Snapshots and template versions immutable, content-addressed, replicated, restore tested.
3. Recipients encrypted per key so DPDP erasure is crypto-shredding; snapshot keeps per-recipient variables so
   the exact text is rebuildable for disputes.
4. Two weeks of shadow-writes beside today's tables with a clean diff; counsel confirms derived records satisfy
   DPDP r.8(3).

## 5. Never lose, never duplicate

- Accept = durable before answering (journal now; Kafka `acks=all`, RF 3, `min.insync.replicas=2` later); money
  hold and "accepted" event in one Postgres transaction (outbox).
- One identity end to end: API idempotency, Kafka idempotent producer, ClickHouse `insert_deduplication_token`,
  ledger unique on (message, entry type), webhook event ids.
- Operators do not deduplicate `submit_sm`: a submit with an unknown outcome is never re-sent blindly. Written
  policy for ambiguous timeouts: wait for a receipt, then expire and refund — never resubmit.
- Receipts: dedup by (carrier, ref); a receipt before the submit answer is parked until the ref is known; a
  duplicate receipt is a no-op.
- Reconciler drains all stale messages (today capped at 50,000 per 15 min — a confirmed refund leak).
- Backups: pgBackRest WAL archive, ClickHouse backups to object storage, restore drill monthly.

## 6. Roadmap

| Phase | Work | Size |
|---|---|---|
| **P0 correctness** | Deterministic message identity as the dedup key on the ClickHouse path, with a replay conformance test (**first**); reconciler drains fully + alert; per-account RCS token bucket and 429 retry; webhook queue with per-endpoint limits, failures-only in Postgres; nginx carrier-webhook rate limit above 40 TPS; ClickHouse memory cap 900 MB → fit the 2 GB container | days–2 weeks |
| **P1 throughput on one node** | Batched SMPP writes; cached GSM encoding; regex per template; PGO; bulk send API; early 429 when queues are full; re-measure; soak test ≥ 1 h with realistic receipt delays and a throttling SMSC simulator | 1–3 weeks |
| **P2 storage** | Frozen snapshots + template versions + crypto-shredding; outcome store shadow-write (code ready on branch `feat/compact-outcome-store`); fixed 365-day per-message retention (tenants choose content only); per-send log line removed; aggregates; archive to object storage; migration of the 239 B history | 3–6 weeks |
| **P3 scale up** | At Trigger A: 4–8 vCPU node; Pyroscope + per-bind RED metrics; India-hosted copy of logs and books | days |
| **P4 multi-node** | At Trigger B: ports carved inside the monolith → contracts → shadow-publish to Kafka → SMPP edge process → settlement and webhook workers; Postgres replica + ClickHouse replication | 2–3 months |
| **P5 edge language** | Benchmark Go vs Rust vs Java SMPP edge against the Carrier conformance suite; adopt the winner through one canary bind | when edge CPU dominates |

## 7. Technology register (adopt when the trigger is met; nothing is ruled out for good)

| Use now | Adopt at trigger | Watch |
|---|---|---|
| Go, Postgres, ClickHouse, Valkey, REST+bulk, systemd/compose, OpenTelemetry/Prometheus/Grafana/Pyroscope | Kafka 4.x (Trigger B), gRPC/Connect, customer SMPP server, k3s→Kubernetes, Rust or Java SMPP edge (benchmark), TigerBeetle (per-message holds), YugabyteDB (Postgres write limit), Parquet/Iceberg archive | Redpanda (licence limits), NATS JetStream, Elixir/BEAM, Kafka diskless topics, CockroachDB |

## 8. Open questions (for counsel, operators, owner)

1. Does DPDP r.8(3) (from 13 May 2027) cover message content (variables), and do derived records satisfy it?
2. Do the Airtel / VIDEOCON contracts pass down the operators' 2-year retention?
3. Where is the server (189.72.144.98)? CERT-In logs and the company books need an Indian copy.
4. Must operator references be kept after settlement for disputes (random refs cost 8 B/msg)?
5. Which share of traffic is API/OTP to new numbers? It decides the real GB/day.

## 9. Sources in this folder

`data-inventory.md` (what is stored and why), `storage-lab.md` (measured variants), `compact-outcome-store.md`
(implemented store, 1-crore benchmark), `message-data-model.md` (what a message is, what repeats),
`compliance.md` (DPDP, TRAI, CERT-In, GST), `architecture-research.md` (Kafka, Rust, HA, webhooks),
`technology-comparison.md` (every option per component, pluggable design), `rea-findings.md` (reverse
engineering), `code-fixes.md` (23 minor, 10 major fixes), `council/` (LLM council transcript and verdict),
`../throughput-study/` (load tests and root causes).
