# Design: RCS (and SMS) at 100–500 crore messages a day

20 Dec 2026. Built on measurements (`rcs-baseline.md`, after-fix runs in `runs/`, `capacity-500-crore.md`, scaling §4)
and the operators' own limits (`carrier-apis.md`, `operator-capacity.md`).

## 1. Where the limits are

| Layer | Limit | Owner |
|---|---|---|
| Carrier send rate | Airtel RCS 40/customer id default, 200–300 provisioned; Jio ≥ 200/account; Vi account TPS; Airtel SMS 500–1,000 TPS/bind | operators — **commercial**: more accounts, binds, TPS grants |
| Google's promotional RCS rules (India) | 07:00–22:00; 2–8 promos per user per agent per 28 days; 1 M–300 M users per agent per 28 days | Google — **more agents** for promotional volume; transactional/OTP exempt |
| Relay sends | measured per 2-vCPU node: RCS 8,193/s (at the 512 in-flight cap), SMS 22,280/s | **us** — engineering |
| Relay webhook/receipt ingest | measured: RCS 9,639–14,152 webhooks/s per node after the fix (was 30–50) | **us** |
| Storage | 239 → ≈145 B/msg (branch); 0.189 B/msg outcome store (built, not wired) | **us** |

No carrier offers a bulk RCS *send*: one recipient = one HTTPS request everywhere. "Crores in seconds" claims are
queue acceptance, not delivery (`trustsignal-research.md`). So RCS throughput = Σ over carrier accounts of their TPS,
and Relay's job is to (a) accept and fan out faster than that, (b) absorb 2–3 webhooks per message, (c) store little.

## 2. Target architecture

```
customers ─ REST + bulk (many recipients/request), SMPP server, Connect/gRPC
    │
 ingest nodes (stateless, N)  ── idempotency, gate, money hold per page ──►  Kafka (KRaft, 3+ brokers)
                                                                              topics: sends.<channel>, partitioned by
                                                                              carrier account (RCS) / bind group (SMS)
    ┌─────────────────────────────────────────────────────────────────────────┘
    ▼
 edge nodes (own carrier accounts/binds via leases; one dispatcher per account at its contracted TPS,
             in-flight = TPS × latency × 1.5, OTP lane first; SMPP binds with coalesced writes)
    │                                         ▲
    ▼                                         │ webhooks / deliver_sm
 carriers (Airtel, Jio, Vi, Google, TrustSignal; SMSCs) ─────────┘
    │
 webhook/receipt ingest nodes (stateless, behind LB; append to receipt log or Kafka, answer 200 in ms)
    ▼
 settlement workers (batch: RecentSends → message_refs → messages by primary key with created_at;
                     one refund tx per batch; outcome store write)
    ▼
 ClickHouse (outcome store 0.189 B/msg + lean records; replicated) · Postgres (ledger per page; replica)
```

Every box above already exists as code on a branch except: the bulk customer API, the edge/ingest process split,
the outbox → Kafka wiring, settlement reading Kafka, and the outcome store wired to settlement (see §5).

## 3. What one node does today (2 vCPU, measured)

| Path | Per node | Bound by |
|---|---|---|
| SMS send + receipts | 22,280 msg/s | CPU (API 0.66, ClickHouse 0.81, Postgres 0.24 cores) |
| RCS send | 8,193 msg/s | unpaced account cap 512 in flight ÷ 50 ms carrier latency |
| RCS webhooks | 9,639/s (10 campaigns) – 14,152/s (1 campaign) | CPU (API 0.62, ClickHouse 0.86) |
| RCS fully settled (send + delivered + read) | ≈4,800 msg/s | webhooks (2 per message) |

## 4. Sizing (from measured per-node figures; vertical scaling barely helps — `capacity-500-crore.md` §5)

Per 2-vCPU application node, databases elsewhere: SMS ≈26,000 msg/s; RCS ≈4,800 messages/s fully settled
(≈8,200 sends + ≈9,700 webhooks). At a 70% target:

| | Busy hour | SMS-only nodes | RCS-only nodes |
|---|---|---|---|
| 100 crore/day | 34,722 msg/s | 2 | 11 |
| 500 crore/day | 173,611 msg/s | 10 | 52 |

Plus the database tier (ClickHouse replicas, Postgres primary + replica) and 3 Kafka brokers. RCS needs far more
nodes than SMS because each message brings two webhooks; the next RCS optimisations (remaining `messages FINAL`
reads on cache misses, ~291k rows each; webhook batching; HTTP/2 to carriers; bulk customer API) cut that count,
and so does the outcome store (it removes most ClickHouse work). Carrier grants, not nodes, stay the binding limit.

## 5. Build order (each step measured before the next)

1. **Merge and deploy the hardening + RCS branches** (deploys are blocked since 19 Dec — fix first).
2. **Contracted capacity**: get the per-account/per-bind grants from each operator (questions in `operator-capacity.md` §5)
   and set them (`operator-admin rcs-connection rate`, SMPP `max_tps`/window per bind).
3. **Bulk customer API** (many recipients per request, 202 + job id) so ingest is not one HTTP request per message.
4. **Outcome store wired to settlement** + deterministic ids + frozen audience snapshots → MB/day storage.
5. **Process split** (ingest / edge / webhook / settlement) with Kafka between them (bus port is built, off), bind and
   account leases enforced, shared rate limiter (Redis GCRA) so several edge nodes respect one account's TPS.
6. **Scale out**: add edge nodes per carrier account group, webhook nodes behind the load balancer, ClickHouse and
   Postgres replicas — sized by §4.
