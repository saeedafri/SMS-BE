# Relay architecture research: throughput, robustness and the technology choices for 100–400 crore messages a day

20 Dec 2026. Scope: the SMS-BE ("Relay") backend. This file covers the architecture and technology choices
only. Measured numbers come from `../throughput-study/REPORT.md` and are not measured again here.
Competitor stacks come from `../throughput-study/competitors.md` and are not researched again.

Conventions:
- Every factual claim has a link.
- **(inferred)** marks my own reasoning or arithmetic, not a sourced fact.
- Vendor benchmark figures are labelled as vendor claims.
- No benchmark number in this file was invented. Where no public figure exists, the file says so.

---

## 0. Executive summary

### 0.1 The answer in five lines

1. **Do not rewrite in Rust, and do not add Kafka to a single box.** The measured profile is spread across the API's syscalls, allocation, ClickHouse and Postgres. The Go garbage collector costs about 0.18 of a core. Go 1.26 already ships the Green Tea collector. The cheap wins left are buffered SMPP writes, fewer ClickHouse row versions, PGO and GOMEMLIMIT.
2. **Run 100 crore/day on one larger primary plus a warm standby, with no broker.** Keep the fsync'd journal, replicate it, add a Postgres streaming replica and a ClickHouse replica, and move cold data to object storage. A broker on one node adds a write and weakens durability: Kafka and NATS do not fsync each write by default.
3. **A broker becomes necessary when the binds have to live on more than one machine.** At 400 crore/day (101k/s in the promotional window) that is unavoidable. Use the **Kafka protocol** through the `franz-go` client, served by Apache Kafka 4.x (KRaft only), or by Redpanda if cores can be dedicated to it. Keep the per-bind send journal at the SMPP edge even then.
4. **Use each part of the stack for what it is good at:**
   - The bind owner limits per-bind TPS locally.
   - A Redis GCRA limits per-account RCS TPS and per-tenant API rates.
   - Postgres leases with fencing tokens, or Kafka consumer-group assignment, decide which node owns each bind.
   - Delivery-receipt settlement does not depend on which node receives the receipt.
5. **Fix the next things to break first: webhooks, the API collapse at 7.5k/s, and RCS 429s.** These need queue-based workers, batching and per-endpoint backpressure, not new infrastructure.

### 0.2 Summary table

| Technology / change | Verdict for Relay | When | Effort | Expected gain | Key sources |
|---|---|---|---|---|---|
| Buffered SMPP writes (one `write()` per batch, not per PDU) | **Do now** | 0–2 weeks | Minor (days) | Most of the 17% of API CPU spent in `write()` (measured profile) | REPORT §10.1; [Go net/http transport source (pattern)](https://go.googlesource.com/go/+/HEAD/src/net/http/transport.go) (inferred for SMPP) |
| Fewer ClickHouse row versions (narrow status table, or write the final row once) | **Do now** | 0–4 weeks | Minor → medium | Removes most of the 9M rows written and 23.5M rewritten per 3M messages, and about 14% of API CPU | [RMT/FINAL guidance](https://clickhouse.com/docs/resources/support-center/knowledge-base/performance-optimization/replacingmergetree-final-query-performance), [lightweight updates](https://clickhouse.com/blog/updates-in-clickhouse-3-benchmarks) |
| Go tuning: PGO, GOMEMLIMIT, `sync.Pool` for PDUs, json v2 decode, tuned `http.Transport` | **Do now** | 0–2 weeks | Minor | PGO 2–14% (Go team); json v2 Unmarshal "up to 10x"; RCS TLS reuse measured at 1,236 → 59 µs per message | [PGO](https://go.dev/doc/pgo), [GC guide](https://go.dev/doc/gc-guide), [json v2](https://go.dev/blog/jsonv2), [MaxIdleConnsPerHost=2](https://golang.org/issue/13801) |
| Rust rewrite (all or part) | **No.** Re-evaluate only for a standalone SMPP edge, after the Go fixes, if CPU cost per node dominates | Not before 400 crore | Major (months) | At most ~0.18–0.3 of a core of GC/alloc per 2 vCPU (measured); Grab saw ~5× less CPU on a different workload | [Discord](https://discord.com/blog/why-discord-is-switching-from-go-to-rust), [Grab via ByteByteGo](https://blog.bytebytego.com/p/how-grabs-migration-from-go-to-rust), [Green Tea GC](https://go.dev/doc/go1.26), [rusmpp](https://docs.rs/crate/rusmpp/latest) |
| Message broker on one node | **No** | – | – | Negative: an extra write per message, on the same 2 vCPU | [Kafka flush defaults](https://kafka.apache.org/41/generated/topic_config.html), [NATS sync_interval](https://docs.nats.io/reference/config/jetstream/sync_interval) |
| Kafka API (Apache Kafka 4.x KRaft, or Redpanda) with `franz-go` | **Yes, at the multi-node step** | Before 400 crore; optional at 100 crore | Major (6–10 weeks) | Sharing binds across nodes, replaying receipts, surviving the loss of a node. Throughput is not the constraint: per-node broker limits are far above 101k small msg/s (vendor and independent benchmarks) | [Kafka 4.0](https://kafka.apache.org/blog/2025/03/18/apache-kafka-4.0.0-release-announcement/), [franz-go](https://github.com/twmb/franz-go), [Vanlightly](https://jack-vanlightly.com/blog/2023/5/15/kafka-vs-redpanda-performance-do-the-claims-add-up) |
| NATS JetStream | **Second choice.** Lightest to run, but the default fsync is lazy and Jepsen found problems in 2.12.1 | Alternative at the multi-node step | Major | Same role as Kafka | [sync_interval](https://docs.nats.io/reference/config/jetstream/sync_interval), [Jepsen NATS 2.12.1](https://jepsen.io/blog/2025-12-08-nats-2.12.1) |
| Apache Pulsar | **No.** Three tiers to run (brokers, bookies, metadata) | – | – | – | [Conduktor](https://conduktor.io/glossary/kafka-vs-pulsar), [AutoMQ](https://www.automq.com/blog/apache-pulsar-vs-kafka-production-operations-compared) |
| RabbitMQ Streams | **No** for the core bus; the Go stream client and the team's skills point elsewhere | – | – | Fast in vendor tests (1M+ msg/s on 16 cores, small payloads) | [RabbitMQ stream perf](https://www.rabbitmq.com/blog/2025/09/26/stream-delivery-optimization), [VMware validation](https://core.vmware.com/resource/rabbitmq-stream-performance-validation) |
| Per-account RCS limiter (GCRA in Redis, `go-redis/redis_rate`) | **Do now** | 0–2 weeks | Minor | Stops the 429s that today refund ~98% of attempts against a 40 TPS account | [redis_rate](https://github.com/go-redis/redis_rate), [Brandur GCRA](https://brandur.org/rate-limiting) |
| Webhook pipeline: queue, batch, per-endpoint concurrency, DLQ; Postgres keeps failures only | **Do now** | 2–4 weeks | Medium | Removes ~11.6k Postgres inserts/s and ~0.75 TB/day at 100 crore (estimated in REPORT §10.4) | [Svix](https://www.svix.com/resources/guides/webhook-scalability/), [Hookdeck](https://hookdeck.com/docs/use-cases/receive-webhooks/control-throughput-queue-events), [outbox](https://microservices.io/patterns/data/transactional-outbox) |
| ClickHouse TTL `RECOMPRESS` + `TO VOLUME` S3 + Delta/ZSTD codecs + 64-bit time-ordered ids | **Do now** (part of the retention plan) | 2–6 weeks | Medium | Live disk ~3–14 TB instead of 17–33 TB at 100 crore (REPORT §5.4 estimate) | [MergeTree TTL](https://clickhouse.com/docs/engines/table-engines/mergetree-family/mergetree), [codecs](https://clickhouse.com/docs/reference/statements/create/table/codec), [RFC 9562](https://rfc-editor.org/rfc/rfc9562.html) |
| ClickHouse `async_insert` | **Only for small per-request writers** (late submits, webhook logs). Keep the client batching in `MessageWriter` | 0–4 weeks | Minor | Removes the per-message ClickHouse pool use that caused the 7.5k/s collapse | [async inserts](https://clickhouse.com/docs/optimize/asynchronous-inserts) |
| TigerBeetle for the ledger | **Not now.** The model fits (pending/post/void = hold/charge/refund), but Postgres uses only 0.2 of a core | Re-evaluate if holds move to one per message | Major | – | [two-phase transfers](https://docs.tigerbeetle.com/coding/two-phase-transfers/), [Jepsen](https://jepsen.io/analyses/tigerbeetle-0.16.11), [Go client](https://docs.tigerbeetle.com/coding/clients/go/) |
| Postgres HA: streaming replica + WAL archive to S3 (pgBackRest/WAL-G); Patroni later | **Do soon** | 2–4 weeks | Medium | RPO near 0 (sync replica) or seconds (async); recovery time is minutes, with manual promotion | [Patroni](https://github.com/zalando/Patroni), [pgBackRest](https://pgbackrest.org/) |
| ClickHouse replication (ReplicatedMergeTree + 3 Keeper) | **Do at the HA step** | 4–8 weeks | Medium | The message store survives losing a host | [ClickHouse replication](https://clickhouse.com/docs/architecture/replication) |
| Journal replication (DRBD protocol C, or a broker) | **Do at the HA step** | 2–4 weeks | Medium | Accepted messages survive the loss of a host | [DRBD in SUSE HA](https://documentation.suse.com/sle-ha/15-SP7/html/SLE-HA-all/cha-ha-drbd.html) |
| Cell-based architecture (tenants pinned to cells) | **Yes, as the long-term shape at 400 crore** | Months | Major | Limits how much one failure affects | [AWS cells](https://docs.aws.amazon.com/wellarchitected/latest/reducing-scope-of-impact-with-cell-based-architecture/reducing-scope-of-impact-with-cell-based-architecture.html) |
| Continuous profiling (Pyroscope), per-bind RED metrics, throttling SMSC simulator, 1 h+ soak tests | **Do now** | 1–3 weeks | Minor → medium | Catches throughput regressions before production; 2–5% CPU overhead (vendor) | [Pyroscope](https://grafana.com/docs/pyroscope/latest/configure-client/language-sdks/go_push/), [RED](https://grafana.com/blog/the-red-method-how-to-instrument-your-services/), [BulkSMS throttling](https://www.bulksms.com/developer/smpp/) |

---

## 1. Message bus: Kafka, Redpanda, NATS JetStream, Pulsar, RabbitMQ Streams, or none

### 1.1 What the workload needs from a bus (inferred)

- **Volume in bytes is small.** At 101k msg/s and ~300–500 B per serialized message, the bus carries 30–50 MB/s before compression (inferred). That is an order of magnitude below the 500–1,000 MB/s that Kafka and Redpanda were benchmarked at on i3en.6xlarge ([Vanlightly](https://jack-vanlightly.com/blog/2023/5/15/kafka-vs-redpanda-performance-do-the-claims-add-up)). **No candidate is throughput-limited at Relay's scale.** The choice comes down to durability, operations, client quality and replay.
- **Durability per accepted message.** Relay promises "accepted means never lost". Today a single-node fsync'd journal delivers that (REPORT §2.1).
- **Partitioning by bind group / operator account.** Each SMPP bind has a TPS and window. The consumer that owns a partition should own the binds behind it (inferred).
- **Receipt replay.** Delivery receipts must be re-readable by a new or recovering settlement consumer.

### 1.2 Candidates, with sources

| | Apache Kafka 4.x (KRaft) | Redpanda | NATS JetStream | Apache Pulsar | RabbitMQ Streams |
|---|---|---|---|---|---|
| Processes to run | One per node. ZooKeeper was removed in 4.0 ([Kafka 4.0 announcement](https://kafka.apache.org/blog/2025/03/18/apache-kafka-4.0.0-release-announcement/)) | One C++ binary per node | One Go binary per node | Brokers + bookies + metadata store (3 tiers) ([Conduktor](https://conduktor.io/glossary/kafka-vs-pulsar)) | Erlang node(s) |
| Small hardware | Confluent lists 4 GB RAM / 4 cores for a KRaft controller, and heap needs at most ~6 GB, with the rest going to page cache ([Confluent deployment](https://docs.confluent.io/platform/8.4/kafka/deployment.html), [KRaft config](https://docs.confluent.io/platform/7.4/kafka-metadata/config-kraft.html)) | **≥2 physical cores per node (4 recommended), ≥2 GB per core**, thread-per-core with pinned threads ([requirements](https://docs.redpanda.com/current/deploy/redpanda/manual/production/requirements/), [rpk mode](https://docs.redpanda.com/current/reference/rpk/rpk-redpanda/rpk-redpanda-mode/)) | No fixed minimum. A few hundred connections fit in a few hundred MB; GOMEMLIMIT is honoured ([NATS sizing](https://docs.nats.io/learn/deployment/sizing-and-resources)) | Heaviest of the five (three tiers) | Moderate |
| Durability default | **Does not fsync per message.** `flush.messages` and `flush.ms` default to Long.MAX; Kafka relies on replication ([topic config](https://kafka.apache.org/41/generated/topic_config.html)) | **fsyncs after every batch with acks=all** (vendor statement) ([Redpanda](https://redpanda.com/blog/redpanda-vs-kafka-faster-safer)) | **fsync every 2 minutes by default.** `always` drops throughput to "a few hundred msg/s" ([sync_interval](https://docs.nats.io/reference/config/jetstream/sync_interval)) | BookKeeper journal | Replicated log |
| Independent correctness testing | Long production record | Vanlightly reran the vendor's 1 GB/s benchmark: performance dropped with 50 producers, with record keys and on runs over 12 h ([Vanlightly series](https://jack-vanlightly.com/analyses/2023/5/15/kafka-vs-redpanda-performance-part-1-4-vs-50-producers)) | Jepsen tested 2.12.1 and NATS documented its lazy-fsync default ([Jepsen blog](https://jepsen.io/blog/2025-12-08-nats-2.12.1)). A third-party summary of the report mentions loss even with `always` under membership changes; not verified against the PDF here ([HN thread](https://hn.svelte.dev/item/46196105)) | – | – |
| Throughput figures found | Infobip: "800K messages/s through Kafka" (competitors.md) | Vendor claims up to 10× Kafka ([Redpanda](https://www.redpanda.com/blog/kafka-kraft-vs-redpanda-performance-2023)); disputed above | NATS 2.14 RC blog: ~32k msg/s sync publish, ~360–370k msg/s batched async, file storage, 256 B (third-party reading of an RC chart, [qaze](https://qaze.pages.dev/blog/nats-fast-ingest-batch-publish)) | – | ~1.1M msg/s single stream, 12 B payloads, c2-standard-16; 218k msg/s with 1 KB ([RabbitMQ](https://www.rabbitmq.com/blog/2025/09/26/stream-delivery-optimization), [VMware](https://core.vmware.com/resource/rabbitmq-stream-performance-validation)) |
| Go client | **`franz-go`**: pure Go, idempotent and transactional producers, full EOS (KIP-98/447/890), cooperative-sticky and KIP-848 groups, used by Redpanda Data, Hilton, Mux ([franz-go](https://github.com/twmb/franz-go)). Its author claims 2.5× faster production than sarama and 4× faster than confluent-kafka-go ([fork README](https://github.com/LSparkzwz/franz-go)), self-reported | Same (Kafka API) | `nats.go` (first-party) | Go client exists | Go stream client exists |
| Idempotency | Idempotent producer per partition; transactions for multi-partition atomic writes ([KIP-98](https://cwiki-test.apache.org/confluence/display/KAFKA/KIP-98+-+Exactly+Once+Delivery+and+Transactional+Messaging)) | Same API ([Redpanda idempotent producers](https://docs.redpanda.com/current/develop/produce-data/idempotent-producers/)) | `Nats-Msg-Id` dedup inside a window; ~130–150 B of memory per ID ([headers](https://docs.nats.io/reference/jetstream/api/headers), [Synadia](https://www.synadia.com/insights/checks/nats-large-deduplication-window)) | Yes | Publisher dedup |

### 1.3 What SMS gateways actually do

- **Jasmin** uses RabbitMQ (AMQP) for store and forward and Redis for DLR id mapping. It has round-robin and failover MT routes ([Jasmin architecture](https://docs.jasminsms.com/en/latest/architecture/), [router](https://docs.jasminsms.com/en/latest/routing/index.html)). By default its queues are not durable, according to a user on the mailing list ([thread](https://groups.google.com/g/jasmin-sms-gateway/c/VKng9hnp0vQ)). Throughput reported by users is around 3k/s (competitors.md §3).
- **Kannel** keeps a local `store-type = file | spool` in bearerbox. Spool was recommended for stores above 100k messages, and Redis was later added as a message and DLR store ([devel list](https://www.mail-archive.com/devel@kannel.org/msg09312.html), [Kannel news](https://www.kannel.org/news.shtml)). In other words, Kannel is the "journal + DB, no broker" design that Relay has today.
- **The large CPaaS vendors** (Infobip, Twilio, Tanla, Netcore, Exotel) all run Kafka, often next to RabbitMQ (competitors.md §1). Netcore, the closest design to Relay, runs Go senders feeding **local in-memory queues**, with Kafka and RabbitMQ between services.

### 1.4 When a broker pays off for a single-region CPaaS (inferred)

A broker pays for itself only when at least one of these is true:

1. **Binds or campaigns must run on more than one machine.** One node can no longer hold the window peak, or one node failing must not stop sending. At 400 crore (101k/s window) this is certain. At 100 crore (25k/s) a single 8 vCPU node probably holds the load, but then HA becomes the reason.
2. **Several consumers must read the same stream at their own pace**: settlement, ClickHouse, webhooks, billing, analytics. They should also be replayable after a bug.
3. **Work must be absorbed faster than the operators drain it**: promotional bursts, or queues held for the 10:00 window.

None of these holds on one 2 vCPU node. There a broker costs CPU and RAM from the same box. With default settings (Kafka page-cache flush, NATS 2-minute fsync) it is also **less durable** than Relay's fsync'd journal, unless it is replicated across nodes.

### 1.5 Exactly-once and partitioning design (inferred, built on sourced primitives)

- **Producer side.** Use the idempotent producer (on by default in `franz-go`, KIP-185), keyed by `message_id`.
- **Sink side.** Every sink must be idempotent on `message_id`:
  - ClickHouse deduplicates retried inserts on Replicated tables ([async inserts](https://clickhouse.com/docs/optimize/asynchronous-inserts)) and collapses duplicate rows by sort key in ReplacingMergeTree.
  - Postgres ledger writes use idempotency keys.
- **The operator edge cannot be exactly-once.** An SMSC does not deduplicate `submit_sm`. If a node crashes after a submit but before its Kafka offset is committed, a replay double-sends. **Keep a per-bind fsync'd in-flight journal at the SMPP edge even after Kafka is added.** Commit offsets only after the `submit_sm_resp` is journaled. On restart, reconcile the journal before consuming. This reuses today's `send_journal.go` design.
- **Topics:**
  - `mt.route.<operator>`, partitioned by bind group.
  - `dlr.raw`, partitioned by hash(operator message id), so the receiving node does not matter.
  - `msg.events` (to ClickHouse).
  - `webhook.out`, partitioned by endpoint id.
- **Retention and size.** Keep retention short (24–72 h) and compress with zstd. At 400 crore/day × ~300 B × RF3, the raw size is ~3.6 TB a day before compression (inferred). Retention therefore drives broker disk size, not throughput.

### 1.6 Verdict

- **Now and at 100 crore on one primary: no broker.** Keep the journal and replicate it (section 5).
- **At the multi-node step: the Kafka protocol with `franz-go`.**
  - Choose **Apache Kafka 4.x KRaft, 3 nodes, RF=3, min.insync.replicas=2** when you want the most widely run option and can give each node ≥4 GB RAM.
  - Choose **Redpanda** when you can dedicate ≥2 physical cores per node and want per-batch fsync.
  - Since the API is the same, the choice can be revisited later without touching Relay's code (inferred).
- **NATS JetStream** is the light alternative. Use it only with R3 streams and read the Jepsen report first. **Pulsar** and **RabbitMQ Streams**: no.

---

## 2. Rust vs Go

### 2.1 The evidence people cite

| Case | What happened | Does it apply to Relay? |
|---|---|---|
| **Discord Read States (2020)** | Go **1.9.2**. Latency spikes about every 2 minutes, because Go forced a GC at least every 2 min and **had to scan a huge LRU cache**. Tuning GC percent did nothing. Rust removed the spikes and later beat Go on latency, CPU and memory ([Discord](https://discord.com/blog/why-discord-is-switching-from-go-to-rust)) | **Weakly.** Relay does not hold a multi-GB long-lived heap cache on its hot path; refs live in ClickHouse RocksDB. Go's GC has changed a great deal since 1.9, including the Green Tea collector, **on by default in Go 1.26**, with an expected 10–40% less GC overhead ([Go 1.26 notes](https://go.dev/doc/go1.26), [Green Tea blog](https://go.dev/blog/greenteagc)). Relay already runs Go 1.26 (inferred: the measured 25% alloc+GC already includes Green Tea). |
| **Cloudflare Pingora** | Replaced NGINX (C, not Go). "About 70% less CPU and 67% less memory", mostly from **sharing connections across threads** for better reuse ([Cloudflare](https://blog.cloudflare.com/how-we-built-pingora-the-proxy-that-connects-cloudflare-to-the-internet/)) | **The lesson is connection reuse, not the language.** Relay's RCS client has the same problem: Go's default `MaxIdleConnsPerHost` is 2 ([issue 13801](https://golang.org/issue/13801)). A tuned transport cut it from 1,236 to 59 µs/message (measured, REPORT §10.3). |
| **Grab Counter Service** | Go → Rust: ~20 cores → ~4.5 cores at 1,000 QPS, ~70% lower infra cost, **P99 the same or slightly worse**. Problems: borrow checker, a blocking Redis call inside async code, missing internal libraries ([ByteByteGo](https://blog.bytebytego.com/p/how-grabs-migration-from-go-to-rust)) | It shows the possible CPU gain for some workloads, but that service was aggregation-heavy, not syscall-bound. |
| **Google** | A Google speaker said Go → Rust rewrites took about the same team size and time ([The Register](https://www.theregister.com/2024/03/31/rust_google_c)) | An anecdote, not a survey. Relay's 71,000 lines of Go plus its tests are the real cost (REPORT §10.5). |

### 2.2 Rust SMPP ecosystem

- `rusmpp` 0.4.0 is a low-level SMPP **v5** PDU library with an optional tokio codec ([docs.rs](https://docs.rs/crate/rusmpp/latest)).
- `rusmppc` is a tokio client on top of it ([docs.rs](https://docs.rs/rusmppc)).
- Both are 0.x with APIs that change between versions ([lib.rs](https://lib.rs/crates/rusmpp)).
- (inferred) Neither has the production history of Java's Cloudhopper, which ran Twitter's SMS ([fizzed/cloudhopper-smpp](https://github.com/fizzed/cloudhopper-smpp)), or of Go's `gosmpp` (v0.3.1, Nov 2024, [pkg.go.dev](https://pkg.go.dev/github.com/linxGnu/gosmpp)).
- An India-specific SMPP edge (DLT TLVs, operator quirks) in Rust would need its own hardening.

### 2.3 What Go tuning still offers (sourced levers, Relay-specific gain inferred)

| Lever | Source | Expected effect on Relay |
|---|---|---|
| Buffer SMPP writes per bind: coalesce PDUs, flush on window or timer | REPORT §10.1 (17% of API CPU in `write()`) | The largest single CPU item (inferred: most of the 17%) |
| Narrow ClickHouse status writes (section 4) | REPORT §10.1 (14% in `MessageWriter.flush`) | Fewer rows to encode and merge |
| **PGO**: commit a production `default.pgo` | "around 2–14%" on Go's representative set ([go.dev/doc/pgo](https://go.dev/doc/pgo)) | A few % of the API's CPU, for almost no work |
| **GOMEMLIMIT** set to about 80–90% of the 1.5 GB container limit, GOGC raised | Soft memory limit; GC runs less often while there is headroom ([GC guide](https://go.dev/doc/gc-guide), [proposal 48409](https://go.googlesource.com/proposal/+/HEAD/design/48409-soft-memory-limit.md)) | Fewer GC cycles at the same memory cap (inferred: part of the ~25% alloc/GC) |
| `sync.Pool` for PDU and row buffers | Standard library | Fewer allocations |
| **encoding/json/v2** (GA in Go 1.27) for webhook and RCS payloads | Unmarshal "up to 10x" faster; Marshal "roughly at parity" ([Go blog](https://go.dev/blog/jsonv2)) | Helps RCS webhooks and API decoding. Sonic is faster still by its own claim, but needs JIT/SIMD and lags Go releases ([sonic](https://pkg.go.dev/github.com/bytedance/sonic@v1.15.2)) |
| 64-bit time-ordered ids (UUIDv7 or Snowflake-style) | Random UUIDs have poor index locality ([RFC 9562](https://rfc-editor.org/rfc/rfc9562.html)) | Less storage (REPORT §5.4: about −25 B/message) and less CPU to compare and merge |
| Shared, tuned `http.Transport` per carrier | [issue 13801](https://golang.org/issue/13801) | Measured 20× less CPU per RCS message (REPORT §10.3) |

### 2.4 Recommendation

**Stay on Go.**

- The measured ceiling of the Go process is about 0.18–0.3 of a core of GC and allocation per 2 vCPU. The rest is syscalls, ClickHouse and Postgres, and the language does not change those (REPORT §10.5).
- After the Go fixes, Rust would only pay off as a **separate SMPP edge process**, and only if all of these hold (inferred):
  - Relay is at the multi-node stage.
  - The edge is a large share of the fleet's CPU.
  - There is someone to own a Rust service long term.
- **Do not put Rust on the DLR ingest path either.** That path is bound by I/O and lookups, and the fix there is batching (section 4).

---

## 3. Horizontal scaling for SMPP

### 3.1 The constraints

- **Delivery receipts follow the system_id or system_type, not the TCP connection.**
  - With several instances on one system_id, "the receipt could be delivered to either system" ([NowSMS](https://support.nowsms.com/discus/messages/1/71001.html)).
  - Vonage routes DLRs to any bind with the same `system_type` ([Vonage](https://api.support.vonage.com/hc/en-us/articles/204015643-How-to-Handle-DLRs-in-a-Multiple-Server-Environment)).
  - Infobip treats binds that share a system type as a "bind group" ([Infobip SMPP](https://www.infobip.com/docs/developer-resources/telecom-protocols/smpp)).
  - Kannel lost DLRs when the transmitter and receiver binds had different smsc-ids ([report](https://windows-hexerror.linestarve.com/q/so7937676-dlr-routing-failure-in-kannel-in-a-situation-where-there-is-a-separate-receiver-and-transceiver-bind)).
- **Operators throttle per bind or account and answer `ESME_RTHROTTLED` (0x58).** For example, BulkSMS: 40 PDUs/s, at most 20 outstanding, pause after a throttle ([BulkSMS SMPP](https://www.bulksms.com/developer/smpp/)).

### 3.2 Design (inferred, assembled from the sourced primitives)

1. **Settlement must not depend on which node receives a receipt.** Any node receiving a `deliver_sm` acknowledges it, journals it, and publishes it to `dlr.raw`. Settlement consumers look up the operator message id in a shared store; ClickHouse `message_refs` (EmbeddedRocksDB) works today. This removes the need for sticky DLR routing. Alternatively, ask each operator for a separate system_id per node, as NowSMS advises, if a sticky return path is needed.
2. **Bind ownership.** Exactly one node owns each (operator account, bind slot). Two ways:
   - **(a) Postgres lease table.** Rows hold `owner, epoch, expires_at`, renewed every few seconds. On renewal failure, unbind before expiry. Each epoch is a fencing token stamped into the journal. Session advisory locks also work, but they are tied to one connection and are released when that session ends, so a dropped connection silently ends ownership ([advisory lock variants](https://www.netguru.com/codestories/advisory-locks), [example implementation that steps down when the connection dies](https://docs.rs/crate/dwctl/8.44.2/source/src/leader_election.rs)). They also cannot sit behind a transaction-mode pooler (inferred from the per-session semantics). Prefer an explicit lease with an epoch.
   - **(b) Once Kafka exists, let consumer-group partition assignment be the lease.** Partition *p* of `mt.route.airtel` maps to bind slot *p*. Static membership and the cooperative-sticky assignor reduce churn ([franz-go balancers](https://github.com/twmb/franz-go)). The owner keeps the binds as long as it holds the partition.
3. **Rate limiting.**
   - **Per-bind TPS stays local** to the owning node, as today's per-bind token split does. A local limit needs no coordination.
   - **Per-account limits shared across nodes** (Airtel RCS 40 TPS per customer id, tenant API quotas) use **GCRA in Redis**: one key per account, atomic Lua ([go-redis/redis_rate](https://github.com/go-redis/redis_rate); algorithm: [Brandur](https://brandur.org/rate-limiting)). `redis-cell` is in best-effort maintenance only ([redis-cell](https://github.com/brandur/redis-cell)), so prefer the Lua-based library.
   - If Redis is unavailable, **fail closed for RCS**, because a 429 throttles the whole customer id. Today Redis "degrades open" (REPORT §2.1).
4. **Cell-based architecture at 400 crore.** A cell is a full copy of Relay (API + edge + settlement + its own Postgres/ClickHouse shard). Each serves a fixed set of tenants and binds, behind a thin routing layer. AWS: cells "provide containment for many common failure scenarios", deploy to a canary cell first, and are "not … failover domains" ([AWS whitepaper](https://docs.aws.amazon.com/wellarchitected/latest/reducing-scope-of-impact-with-cell-based-architecture/reducing-scope-of-impact-with-cell-based-architecture.html), [cell design](https://docs.aws.amazon.com/wellarchitected/latest/reducing-scope-of-impact-with-cell-based-architecture/cell-design.html)). (inferred) Two or three cells of ~40–50k/s each can be easier to run than one large shared cluster. Operator binds are a per-account resource anyway, so they split naturally by cell.

---

## 4. Storage and ingest

### 4.1 ClickHouse writes

- **Keep client-side batching in `MessageWriter`.** ClickHouse's docs present async inserts as "a powerful alternative when client-side batching isn't feasible" and advise against "many small batches in synchronous mode" ([async inserts](https://clickhouse.com/docs/optimize/asynchronous-inserts)).
- **Use `async_insert=1, wait_for_async_insert=1`** for the paths that write one row per request today: late `submit_sm_resp` updates and the webhook log.
  - Flush happens at 10 MiB, 200 ms (adaptive from 24.2) or 450 queries, whichever comes first.
  - Dedup works per query on Replicated tables. A plain MergeTree needs `non_replicated_deduplication_window` (same page).
  - (inferred) This removes the per-message use of the 16-connection pool, the trigger of the 7.5k/s collapse (REPORT §10.2). Pair it with batching late submits through the settler, as the REPORT proposes.
- **Row versions.** Each message is written 3 times (one row version per state change), and merges rewrote 23.5M rows for 3M messages (REPORT §10.1).
  - ReplacingMergeTree needs `FINAL` or `GROUP BY` at read time, and FINAL is cheapest when queries filter on the key ([CH knowledge base](https://clickhouse.com/docs/resources/support-center/knowledge-base/performance-optimization/replacingmergetree-final-query-performance), [RMT guide](https://clickhouse.com/docs/guides/replacing-merge-tree)).
  - Options, by effort (inferred ranking):
    1. **Write the wide row once at submit, and write later states to a narrow `message_status` table** (id, status, timestamps, error code; ReplacingMergeTree, ~20–30 B). Read the two together by key, or through a dictionary.
    2. **Lightweight `UPDATE` (patch parts).** Vendor-benchmarked "up to 1,000×" faster than mutations, with a temporary ~12% read cost until merged, but **beta**, and it needs an upgrade from 24.8 ([CH blog](https://clickhouse.com/blog/updates-in-clickhouse-3-benchmarks), [UPDATE docs](https://clickhouse.com/docs/reference/statements/update.md)).
    3. Append-only `message_events` as the only truth plus a materialized view for the latest state. Clean, but the most query rewriting.
- **Kafka table engine vs ClickPipes vs own consumer** (multi-node stage only).
  - The table engine is at-least-once, runs consumers inside ClickHouse, and has limited scaling and error handling. ClickPipes is ClickHouse Cloud only ([CH Kafka integration](https://clickhouse.com/docs/integrations/kafka)).
  - (inferred) For Relay, a small `franz-go` consumer that batches into ClickHouse keeps error handling and back-pressure in Go code you own.

### 4.2 Reducing bytes kept (complements REPORT §5.4)

- **Codecs.** Use DoubleDelta or Delta + ZSTD on timestamps and monotonic ids, `LowCardinality(String)` for status, operator and template, and ZSTD on text. Self-managed ClickHouse defaults to LZ4 ([codec docs](https://clickhouse.com/docs/reference/statements/create/table/codec)).
- **Tiered TTL:** `TTL d + INTERVAL 7 DAY RECOMPRESS CODEC(ZSTD(17)), d + INTERVAL 60 DAY TO VOLUME 's3', d + INTERVAL 730 DAY DELETE`.
  - S3 disks work in storage policies, and `move_factor` defaults to 0.1.
  - A part only moves when *all* its rows match, so partition by day ([MergeTree TTL](https://clickhouse.com/docs/engines/table-engines/mergetree-family/mergetree)).
  - Do not use bucket lifecycle rules on ClickHouse-managed objects ([CH data lifecycle](https://clickhouse.com/docs/cloud/clickhouse-private/how-to/manage-data-lifecycle.md)).
- **Projections.** Useful for a second access pattern (by tenant + phone). Note that patch parts disable projections until they are merged ([UPDATE docs](https://clickhouse.com/docs/reference/statements/update.md)).

### 4.3 Postgres ledger at scale

- **Today** the ledger costs 0.3 B/message and Postgres uses 0.2 of a core (REPORT §5.1, §10.1). (inferred) Holds are already per page or campaign, not per message. Keep it that way: **one hold per page of 500, settled in bulk.**
- **Partition the append-heavy tables by time** (`webhook_events`, `access_log`, `idempotency_keys`) and drop old partitions. Postgres docs: dropping or detaching a partition "is far faster than a bulk operation" and avoids VACUUM overhead ([PG partitioning](https://access.crunchydata.com/documentation/postgresql17/17.1/ddl-partitioning.html), [current docs](https://www.postgresql.org/docs/18/ddl-partitioning.html)).
- **TigerBeetle.**
  - Semantically it is a near-perfect fit: a pending transfer reserves funds, then `post_pending_transfer` (full or partial) or `void` resolves it, with timeouts ([two-phase transfers](https://docs.tigerbeetle.com/coding/two-phase-transfers/)).
  - Go client: batches up to 8,189 events, auto-batches concurrent calls, requires Go ≥1.26, and supports only **Linux ≥5.6** in production ([Go client](https://docs.tigerbeetle.com/coding/clients/go/)).
  - Jepsen found it met strong serializability as of 0.16.30, with all issues except indefinite retries fixed by 0.16.45. It is "firmly scale-up, not scale-out" and funnels writes through one core of the primary ([Jepsen](https://jepsen.io/analyses/tigerbeetle-0.16.11)).
  - **Verdict:** not needed while holds are batched. Consider it if the product moves to per-message prepaid holds at 46k+/s, where a replicated 3-node TigerBeetle cluster would take that load off Postgres. That is a new datastore to run and back up (inferred).

---

## 5. HA/DR on a modest budget

| Component | Minimum viable | Next step | Sources |
|---|---|---|---|
| Postgres | Async streaming replica on the standby host, plus continuous WAL archiving and base backups to object storage (pgBackRest 2.60.1, Nov 2026, or WAL-G), with manual promotion. For ledger writes, consider `synchronous_commit=on` with one sync standby. Commits block if the standby stops answering, so list a second candidate | **Patroni** with a 3-member etcd. A leader-key TTL drives automatic failover, `maximum_lag_on_failover` guards against lag, and the docs advise ≥3 data nodes for sync availability | [pgbackrest.org](https://pgbackrest.org/), [WAL-G vs pgBackRest](https://www.kunalganglani.com/blog/postgresql-backup-tools-compared.md), [EDB sync replication](https://www.enterprisedb.com/blog/cheat-sheet-configuring-streaming-synchronous-replication-postgresql), [Patroni](https://github.com/zalando/Patroni), [AWS Patroni guide](https://docs.aws.amazon.com/prescriptive-guidance/latest/migration-databases-postgresql-ec2/ha-patroni-etcd-considerations.html) |
| ClickHouse | `ReplicatedMergeTree` on 2 replicas plus **3 Keeper nodes**. A Keeper quorum of 3 tolerates 1 failure, and Keeper can sit on the server nodes. Third-party guides suggest dedicated Keeper nodes in large production | Shards when one replica pair is not enough | [CH replication](https://clickhouse.com/docs/architecture/replication), [Keeper guide](https://clickhouse.com/docs/guides/oss/deployment-and-scaling/keeper), [Altinity KB](https://kb.altinity.com/altinity-kb-setup-and-maintenance/altinity-kb-zookeeper/clickhouse-keeper/) |
| Send journal + receipt log | **DRBD protocol C** under the journal directory: a write completes only when it is on both disks. Pacemaker with fencing (`resource-and-stonith`) stops a stale node from starting | Replace with the broker (section 1) at the multi-node step | [SUSE DRBD](https://documentation.suse.com/sle-ha/15-SP7/html/SLE-HA-all/cha-ha-drbd.html), [LINBIT guide](https://linbit.com/drbd-user-guide/users-guide-drbd-8-4/) |
| SMPP binds | On failover, the standby binds with the same credentials once the primary's lease has expired. A per-operator route list (primary bind group, then a failover bind group), as Jasmin's `FailoverMTRoute` does | Least-cost routing across operators | [Jasmin router](https://docs.jasminsms.com/en/latest/routing/index.html) |

(inferred) Three small hosts are the minimum shape for automatic HA. Two big nodes plus a tiny witness (etcd/Keeper member, e.g. KVM 1) give quorum. Two nodes alone cannot decide safely who is primary. DR (another region) can wait: object-storage backups of Postgres WAL and ClickHouse parts provide a restore path for losing the whole site.

---

## 6. Webhook delivery at scale

**Today:** one Postgres row (full JSON, ~750 B, kept 365 days) plus one HTTPS call per settled message per endpoint (REPORT §3, §10.4). At 100 crore that is ~11.6k inserts/s and ~0.75 TB/day if every message has an endpoint.

**Target design** (sourced patterns, Relay mapping inferred):

1. **Enqueue, don't call inline.** Settlement appends a compact event to a queue: today a journal segment or the ClickHouse `webhook_out` table, later Kafka `webhook.out` keyed by endpoint. This is the transactional-outbox idea: write the event in the same durable step as the state change, and publish it afterwards ([microservices.io](https://microservices.io/patterns/data/transactional-outbox)).
2. **Per-endpoint isolation.** "If every delivery shares one queue, a single slow endpoint delays everyone" ([Svix scalability](https://www.svix.com/resources/guides/webhook-scalability/)). Give each endpoint a concurrency cap and a rate (Hookdeck: per-destination max delivery rate by concurrency or per second/minute/hour; backpressure measured as the age of the oldest queued event, [Hookdeck](https://hookdeck.com/docs/use-cases/receive-webhooks/control-throughput-queue-events)). Use fair scheduling across tenants ([Hookdeck delivery groups](https://hookdeck.com/docs/delivery-groups)).
3. **Batching.** Offer `POST` with up to N events (e.g. 100) per request as an opt-in per endpoint. (inferred) At 11.6k events/s this means ~116 requests/s instead of 11.6k.
4. **Retries.** Exponential backoff with jitter, a dead-letter queue and replay. Svix's default is 8 attempts over ~27 h with a 30 s timeout, and it disables an endpoint after 5 days of failures ([Svix retries](https://www.svix.com/resources/webhook-university/reliability/webhook-retry-strategies/), [Hookdeck comparison](https://hookdeck.com/webhooks/platforms/webhook-delivery-guarantees-comparison)).
5. **Storage.** Keep delivery attempts in ClickHouse (cheap, TTL 30–90 days). Keep **only failures and DLQ entries** in Postgres.
6. **Benchmark target.** Netcore runs ~10k TPS delivery webhooks with a separate pub/sub topic per event type, and stress-tested at 20k TPS with k6 (competitors.md §2, [Netcore blog](https://tech.netcorecloud.com/behind-the-scenes-at-netcore-designing-a-system-for-435-million-messages-and-10000-tps-events/)).

---

## 7. Observability that catches throughput regressions

- **RED per bind and per carrier account** ([RED method](https://grafana.com/blog/the-red-method-how-to-instrument-your-services/); the Golden Signals add saturation):
  - submit rate
  - `submit_sm_resp` status counts: 0x58 throttled, 0x14 queue full, and others
  - window occupancy (saturation)
  - `submit_sm_resp` latency histogram
  - submit→DLR lag
  - unmatched DLRs
  - RCS 429 rate per customer id
- **Pipeline saturation:**
  - journal fsync latency
  - MessageWriter queue depth and flush latency
  - ClickHouse active parts and merges
  - Postgres pool waits
  - webhook backlog age, per endpoint
- **Continuous profiling.** The Pyroscope Go SDK pushes `runtime/pprof` profiles every 15 s, with "~2–5%" overhead (vendor) and under 50 MB of memory ([Pyroscope Go push](https://grafana.com/docs/pyroscope/latest/configure-client/language-sdks/go_push/), [memory overhead](https://grafana.com/docs/pyroscope/latest/configure-client/memory-overhead/)). Parca uses eBPF at 19 Hz and needs root or CAP_SYS_ADMIN ([parca-agent](https://github.com/parca-dev/parca-agent)). (inferred) Use Pyroscope on a VPS: no kernel privileges, and the same profiles feed PGO (`default.pgo`).
- **Load-test harness:**
  - Extend the existing fake operator to emit `ESME_RTHROTTLED`, model a bounded queue (the BulkSMS behaviour above), use latency distributions instead of a fixed 30 ms, and send DLRs from minutes to hours later.
  - Go starting points: `mdouchement/smsc3` and `blorticus/smppth` ([smsc3](https://www.github.com/mdouchement/smsc3), [smppth](https://beta.pkg.go.dev/github.com/blorticus/smppth@v0.4.0)). Melrose Labs' hosted simulator claims up to 10,000 SMS/s (competitors.md §3).
  - Use k6 for the HTTP API and webhooks.
  - Gate releases on a **≥1 h soak** at the window rate. The longest run so far was 208 s.

---

## 8. Capacity and cost by tier

Hostinger list prices, the provider Relay runs on today ([Hostinger pricing](https://www.hostinger.com/pricing/vps-hosting)):

| Plan | vCPU / RAM / NVMe | Promo (24-month term) | Renewal |
|---|---|---|---|
| KVM 2 | 2 / 8 GB / 100 GB | $8.99/mo | $14.99/mo |
| KVM 4 | 4 / 16 GB / 200 GB | $12.99/mo | $28.99/mo |
| KVM 8 | 8 / 32 GB / 400 GB | $25.99/mo | $49.99/mo |

Throughput per tier. Only the 2 vCPU row is measured; the rest is **(inferred)**: linear CPU scaling, which must be checked by load test.

| Tier | SMS msg/s (sustained) | Fits | Binding constraint |
|---|---|---|---|
| 2 vCPU (measured) | 15k committed code; ~21k with the patch (burst) | 100 crore only if spread over 24 h; not the promo window | CPU |
| 4 vCPU (inferred) | ~30–40k after the minor fixes | 100 crore including a 25k/s window | **Disk:** 200 GB holds ~1.5–2 days at 94–150 GB/day, so the S3 tier is mandatory |
| 8 vCPU (inferred) | ~60–80k | 100 crore with headroom; **not** 400 crore's 101k/s window | Disk (400 GB ≈ 3–4 days) and the single node |
| 3× KVM 8 + broker (inferred) | 100k+ | 400 crore | Operator capacity (~1,000 binds at 100 TPS) |

Storage on object storage, from REPORT §5.2: R2 ~$490/month and S3 ~$760/month at 100 crore with today's retention. The REPORT §5.4 changes cut this by 2–3× (inferred). **At these volumes, storage costs more than compute** (inferred: $490+/month vs a $26–50 KVM 8).

---

## 9. Target architectures

### 9.1 100 crore/day: one primary + warm standby, no broker (inferred)

```
                   Internet / tenants (HTTP API, SMPP-server later)
                                   |
                         nginx (2 hosts, VIP/DNS failover)
                                   |
   +------------------- PRIMARY (KVM 8: 8 vCPU / 32 GB) -------------------+
   |  relay (Go 1.27, PGO)                                                 |
   |   API -> Coalescer -> campaign engine -> SMPP edge (owned binds,      |
   |   buffered writes, per-bind TPS) -> operators                         |
   |   RCS adapters -> GCRA per customer id (Redis) -> carriers            |
   |   DLR ingest (any bind) -> receipt log -> settler (batched)           |
   |   webhook workers (per-endpoint queues, batching, DLQ)                |
   |  send journal + receipt log on DRBD (protocol C) ------------------+  |
   |  Postgres 16 primary --(streaming, sync for ledger)------------+   |  |
   |  ClickHouse replica 1 (ReplicatedMergeTree) --(Keeper x3)--+   |   |  |
   +------------------------------------------------------------|---|---|--+
                                                                |   |   |
   +------------------- STANDBY (KVM 4 or 8) --------------------v---v---v--+
   |  relay (stopped; starts on failover after lease expiry, re-binds)      |
   |  Postgres replica | ClickHouse replica 2 | DRBD secondary              |
   +------------------------------------------------------------------------+
   WITNESS (KVM 1): Keeper #3, etcd/lease witness
   Object storage (R2/S3): CH cold volume (TTL TO VOLUME), PG WAL + base backups
```

### 9.2 400 crore/day: broker-based, cell-ready (inferred)

```
        tenants --> L4/L7 LB --> API nodes (stateless, N x 4-8 vCPU)
                                   | produce (franz-go, idempotent, key=message_id)
                                   v
   +---------------- Kafka 4.x KRaft (or Redpanda), 3 nodes, RF=3, min.insync=2 ----------------+
   | mt.route.<operator>  (partition = bind slot)   dlr.raw (key = operator msg id)              |
   | msg.events (-> ClickHouse)                     webhook.out (key = endpoint id)              |
   +-------|------------------------------|---------------------|--------------------|-----------+
           v                              v                     v                    v
   SMPP edge nodes                 settlement consumers   CH ingest consumer   webhook workers
   (partition owner = bind owner;  (ledger batch per page  (batch insert,       (per-endpoint caps,
    per-bind fsync in-flight        -> Postgres; refs via   async_insert for     GCRA, retries, DLQ)
    journal; local TPS tokens)      shared store)           small writers)
           |                              |                     |
     operators (SMPP)          Postgres (Patroni, 3 nodes)   ClickHouse 2 replicas x S shards + Keeper x3
     carriers (RCS via GCRA)                                  TTL RECOMPRESS -> TO VOLUME s3 -> DELETE
   Redis (GCRA limits) | Pyroscope + Prometheus/Grafana | object storage (backups, cold data)
   Later: split tenants into 2-3 cells, each a copy of the above with its own binds.
```

---

## 10. Ranked roadmap

| # | Item | Size | Gain | Risk | First step |
|---|---|---|---|---|---|
| 1 | Merge the throughput patch properly: parallel binds, idle-triggered flush (REPORT §9) | Minor | 1 campaign 3.4k → 12k/s (measured) | Low | Write tests and replace the env override with a setting |
| 2 | Per-account RCS GCRA limiter (Redis, fails closed) + shared `http.Transport` | Minor | Ends 429 refund storms; 20× less CPU per RCS message (measured) | Low | `redis_rate` keyed by carrier + customer id |
| 3 | Batch late `submit_sm_resp` updates through the settler; 429 from the API when the queue is deep | Minor | Removes the 7.5k/s collapse loop (REPORT §10.2) | Low | Reproduce `api-7500` and check that the error count drops to 0 |
| 4 | Buffered SMPP writes per bind | Minor | Most of the 17% of API CPU (inferred) | Medium (gosmpp internals; may need a fork or wrapper) | pprof before and after on the 3M-message run |
| 5 | PGO + GOMEMLIMIT + Pyroscope | Minor | 2–14% (Go docs) + profiles for regressions | Low | Commit `default.pgo` from a production profile |
| 6 | Webhook pipeline (queue, batching, per-endpoint caps, failures-only in PG) | Medium (2–4 weeks) | Removes the most likely first break at 100 crore | Medium | Load test with webhooks on (never done so far) |
| 7 | ClickHouse: narrow status table, codecs, 64-bit ids, TTL RECOMPRESS + S3 tier, retention decision | Medium (3–6 weeks) | 88 → ~25–35 B/message (REPORT estimate); live disk from 17–33 TB to ~3–14 TB | Medium (migration) | Measure the schema variants on a lab database |
| 8 | Realistic SMSC simulator (throttle, queue full, delayed DLRs) + 1 h soak in CI-like runs | Medium | Trustworthy capacity numbers | Low | Extend the existing fake operator |
| 9 | HA: PG replica + WAL to S3, CH ReplicatedMergeTree + Keeper ×3, DRBD journal, witness node | Medium (4–8 weeks) | Survives losing a host; meets "never lost" across hosts | Medium | Do backups and a restore drill first |
| 10 | Bind ownership leases with fencing epochs; settlement independent of the receiving node | Medium | Enables a second sender node | Medium | Lease table + epoch in the journal |
| 11 | Kafka 4.x (or Redpanda) + `franz-go`; topics as in §1.5; keep the edge journal | Major (6–10 weeks) | Multi-node binds, replay, 400 crore | High | Shadow-publish `msg.events` first; move sending last |
| 12 | Cells (2–3) | Major (months) | Limits the blast radius; scales by adding cells | High | Only after #11 runs in production |
| – | Rust SMPP edge | Major | Possibly lower CPU per node | High (new language, young crates) | Re-evaluate after #4 and #11 with fleet-level CPU data |
| – | TigerBeetle | Major | Only if holds become one per message | Medium–high | None now |

Operator capacity (binds, TPS, RCS customer ids) stays the external limit on all of this. At 400 crore it means roughly 1,000 binds at 100 TPS in the window (REPORT §3, inferred there). Commercial work on that should start in parallel with item 1.
