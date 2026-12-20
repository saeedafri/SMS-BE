# Relay technology comparison: every component, every serious option, and an architecture that lets each one be replaced

20 Dec 2026. Scope: the SMS-BE ("Relay") backend at 100–400+ crore (1–4+ billion) messages a day, growing
from one server to many. **No technology is assumed, Go included.** Each component is compared on the same
criteria, and each verdict is one of:

- **Use now**: the right choice today.
- **Adopt when X**: the right choice once trigger X is reached.
- **Watch**: not ready, or not needed yet; check again at the next review.
- **No**: reasons given.

Conventions:
- Every factual claim has a link.
- **(inferred)** marks my own reasoning or arithmetic.
- **(measured)** marks numbers measured on Relay, with the file they come from.
- Vendor figures are labelled **(vendor)**, and the benchmark setup is given where one is quoted.
- No benchmark number here is invented. Where no public number exists, the text says so.

Inputs not repeated here:
- `architecture-research.md`: broker, Go-vs-Rust, HA and cost research. That research stands. This file widens it to all options and components.
- `../throughput-study/REPORT.md`: measured throughput, profile and storage.
- `../throughput-study/competitors.md`: competitor stacks.
- `message-data-model.md` and `data-inventory.md`: what a message is and what must be stored.
- `storage-lab/`: measured storage variants, preliminary.

---

## 0. Answer on one page

### 0.1 The workload that decides everything

These are the facts every comparison below is judged against:

- **Volume.** 100 crore/day is 11,574 msg/s averaged over 24 h (inferred). The REPORT puts the promotional-window peak at ~25k/s for 100 crore and ~101k/s for 400 crore.
- **Measured capacity.** One Go process on 2 vCPU does **21k msg/s and is CPU-bound** (measured, REPORT). Its biggest costs are one `write()` syscall per SMPP PDU (17% of CPU) and ClickHouse row versions (14%). The GC takes ~12%.
- **Shape of the work.** It is network I/O plus small-record processing: long-lived SMPP 3.4 TCP binds (windowed, throttled, DLRs) and HTTPS JSON to RCS carriers.
- **Bytes.** A serialized event is 50–220 B (section 2.3). At 101k/s that is single-digit to tens of MB/s, well below what any bus or database in this file can carry (inferred).
- **What breaks first is not raw speed.** It is per-PDU syscalls, row rewrites, webhook fan-out, receipt matching, operator throttling and losing a node (REPORT, architecture-research §0).

### 0.2 Verdict per component

| # | Component | Use now | Adopt when … | Watch | No |
|---|---|---|---|---|---|
| 1a | SMPP edge runtime | **Go** (existing; add vectored writes) | **Rust (Tokio)** or **Java 21+ (Netty, jSMPP/Cloudhopper)** edge, *when* the edge is a separate process **and** fleet CPU on the edge is the top cost **and** someone owns that language. Prove it with the Carrier conformance suite plus a canary bind | **Elixir (smppex)** for the edge; it fits technically but the hiring pool is small | C++/Seastar and Zig for app code |
| 1b | API / ingest runtime | **Go** | Nothing better justifies a rewrite (inferred) | – | – |
| 1c | Orchestration + settlement runtime | **Go** | **Kotlin/Java** only if the team becomes JVM-first | – | – |
| 2 | Customer protocols | **REST/JSON + bulk endpoint**, **batched signed webhooks** (Standard Webhooks) | **SMPP server for customers** once one customer needs >~1k/s sustained; **Connect RPC** (gRPC + JSON from one handler) when SDKs or streaming are asked for; **SSE** for live dashboards | WebSocket | gRPC-only public API |
| 2' | Internal protocols | **In-process ports** (one binary) | **Kafka events** as the default between services; **gRPC/Connect + protobuf** only for synchronous request/response | – | REST/JSON between internal services |
| 3 | Message bus | **None on one node.** Use a fsync'd journal plus a Postgres outbox | **Apache Kafka 4.x (KRaft)** at the 3-node step: RF 3, `min.insync.replicas=2`, `franz-go` | Redpanda (license: 50-core cap; tiered storage is enterprise-only), Kafka diskless topics (KIP-1150), Kafka share groups for webhooks | Pulsar, Aeron, Chronicle Queue, Postgres-as-queue at the core path |
| 4 | Outcome storage | **ClickHouse**: roaring bitmaps per (batch, status) in `AggregatingMergeTree`, plus sparse exceptions | **Parquet (ZSTD) + portable Roaring on object storage** for the archive once retention exceeds hot disk | Iceberg v3 (deletion vectors), ClickHouse lightweight updates | Pinot upsert, Druid, Scylla/Cassandra as the outcome store |
| 5 | Money ledger | **Postgres 16+**: partitioned, holds per page of 500 | **TigerBeetle** if holds become per message or ledger writes reach ~10k+/s. **YugabyteDB** if one Postgres primary cannot hold the write load or multi-region active-active is needed | CockroachDB (license) | – |
| 6 | Hot state / limits | **Valkey** (BSD-3) for GCRA limits and short-lived refs; per-bind limits in process | Kafka **compacted topics** for routes, config and price tables pushed to every node | Dragonfly (source-available), Redis 8 (AGPL tri-license) | KeyDB (low activity) |
| 7 | Deployment | **systemd + Docker Compose** per node, Ansible | **Kubernetes (k3s → kubeadm/managed)** with operators (Strimzi, CloudNativePG, Altinity) at ~10+ nodes | Nomad (BSL) | – |
| 8 | Observability | **OpenTelemetry** SDK + **Prometheus** + Grafana + **Pyroscope** | **VictoriaMetrics** when Prometheus memory or retention hurts | Parca (eBPF) | – |
| ★ | Architecture | **Ports-and-adapters inside the monolith now.** Contracts are protobuf, AsyncAPI and OpenAPI, versioned with `buf breaking` | Extract processes along the ports (strangler fig), edge first | – | Big-bang rewrite |

**The storage target (megabytes per day) is reached by the data model, not by a database brand.** Store outcomes
as compressed bitmaps keyed by a derived message position. The storage lab measured **0.28 B per message**
for outcome bitmaps on 10 lakh messages (preliminary). That is about 283 MB/day at 100 crore and about 1.1 GB/day
at 400 crore before the "delivered = complement" saving (inferred arithmetic). Several engines can store bitmaps.
ClickHouse is the one already running.

---

## 1. Service language and runtime

### 1.1 Criteria and evidence per language

| Option | Throughput per core / tail latency | Runtime / GC | Memory safety | Sources |
|---|---|---|---|---|
| **Go 1.26** | Relay: 21k msg/s on 2 vCPU, CPU-bound. GC ~12%, `write()` 17% (measured, REPORT §10.1). Green Tea GC is the default in 1.26, with 10–40% less GC overhead expected | Concurrent GC; `GOMEMLIMIT` soft limit; PGO gives 2–14% | Safe (bounds-checked, GC) | [Go 1.26](https://go.dev/doc/go1.26), [Green Tea](https://go.dev/blog/greenteagc), [PGO](https://go.dev/doc/pgo), [GC guide](https://go.dev/doc/gc-guide) |
| **Rust (Tokio)** | No GC. Grab: ~20 → ~4.5 cores on one service, P99 the same or slightly worse. Tokio added cooperative yielding because a task that never yields causes "large latency variance"; tail latency depends on discipline, not just the language | Async runtime, no GC; one blocking call stalls a worker (Grab, Fly.io) | Safe (borrow checker) | [Grab via ByteByteGo](https://blog.bytebytego.com/p/how-grabs-migration-from-go-to-rust), [Tokio preemption](https://tokio.rs/blog/2020-04-preemption), [Fly proxy](https://community.fly.io/t/multi-tenant-tokio-in-fly-proxy-please-dont-starve-together/26620), [Linkerd2-proxy](https://linkerd.io/2020/07/23/under-the-hood-of-linkerds-state-of-the-art-rust-proxy-linkerd2-proxy/) |
| **Java 21+ / Kotlin (Netty, virtual threads)** | Virtual threads are final in JDK 21. JDK 24 removed pinning inside `synchronized`. Generational ZGC targets pauses under 1 ms regardless of heap size and is the default ZGC mode since JDK 23 | JIT warm-up; larger resident memory than Go or Rust (inferred) | Safe | [JEP 444](https://openjdk.org/jeps/444), [JEP 491](https://openjdk.org/jeps/491), [JEP 439](https://openjdk.org/jeps/439), [ZGC guide](https://docs.oracle.com/en/java/javase/21/gctuning/z-garbage-collector.html) |
| **Erlang / Elixir (BEAM)** | Built for telecom switches. Ericsson's AXD301 has a reported "nine nines" availability. WhatsApp ran over 2 million TCP connections per FreeBSD server (2012). Raw per-core compute is not its strength (inferred) | Per-process heaps and GC: no global pause; supervision trees | Safe | [Erlang history](https://en.wikipedia.org/wiki/Erlang_(programming_language)), [WhatsApp](https://blog.whatsapp.com/1-million-is-so-2011), [HighScalability](https://highscalability.com/the-whatsapp-architecture-facebook-bought-for-19-billion/) |
| **C++ (Seastar)** | Thread-per-core, shared-nothing, pinned threads. It is the basis of ScyllaDB and Redpanda | No GC; explicit message passing between cores | **Unsafe** (manual memory) | [ScyllaDB on Seastar](https://www.scylladb.com/2024/10/21/why-scylladbs-shard-per-core-architecture-matters/), [Redpanda thread-per-core](https://www.cncf.io/blog/2021/01/21/thread-per-core-buffer-management-for-a-modern-kafka-api-storage-system/) |
| **Zig** | No 1.0 release yet. The creator: 1.0 "is simply a promise" not to break code; no date set (June 2026) | No GC | Partially safe (safety-checked builds) | [JetBrains interview, Jun 2026](https://blog.jetbrains.com/blog/2026/06/05/why-zig-isn-t-1-0-yet/) |

**Comparing benchmarks.** TechEmpower Round 23 (March 2025) ranks web frameworks in all these languages
([TechEmpower R23](https://www.techempower.com/blog/tag/round-23/)). Its plaintext test is heavily pipelined and
CPU-bound on HTTP encoding, so it says little about application logic
([loom-dev comment](https://mail.openjdk.org/pipermail/loom-dev/attachments/20231101/b5d5bbfc/attachment.htm)).
No rank is quoted here. No public benchmark compares SMPP throughput across languages (inferred: none found).
**The only number that counts for Relay is a run of the Carrier conformance and load suite (section 9.6) against each candidate edge.**

### 1.2 Ecosystem and people

| Option | SMPP libraries | Kafka client | ClickHouse / Postgres clients | Global usage (SO 2025, all respondents) | India evidence (job ads, competitors.md) |
|---|---|---|---|---|---|
| **Go** | `gosmpp` v0.3.1 (Nov 2024), used today ([pkg.go.dev](https://pkg.go.dev/github.com/linxGnu/gosmpp)) | `franz-go`: pure Go, idempotent and transactional producers, KIP-848 ([franz-go](https://github.com/twmb/franz-go)) | `clickhouse-go` (official), `pgx` | 16.4% | Netcore send services in Go ([Netcore](https://tech.netcorecloud.com/behind-the-scenes-at-netcore-designing-a-system-for-435-million-messages-and-10000-tps-events/)); Exotel "Principal Engineer – Messaging (Go)" ([Exotel](https://exotel.hire.trakstar.com/jobs/fk0zp3v)) |
| **Rust** | `rusmpp` / `rusmppc` 0.4.0: SMPP **v5**, Tokio codec, 0.x API ([docs.rs](https://docs.rs/crate/rusmpp/latest), [rusmppc](https://docs.rs/crate/rusmppc/latest)) | `rust-rdkafka` (wraps C librdkafka; EOS supported); pure-Rust clients are 0.x/alpha ([rdkafka](https://docs.rs/crate/rdkafka/latest), [kafkit](https://docs.rs/crate/kafkit-client/latest/source/docs/transactions.md)) | Official ClickHouse Rust client ([CH clients](https://clickhouse.com/docs/integrations/language-clients)); `tokio-postgres`/`sqlx` | 14.8% | No SMPP/CPaaS Rust job ad found (inferred) |
| **Java / Kotlin** | **Cloudhopper** (Netty; ran Twitter's SMS; forks by Fizzed, Restcomm, cytechmobile) ([fizzed](https://github.com/fizzed/cloudhopper-smpp), [Restcomm](https://central.sonatype.com/artifact/org.restcomm.smpp/ch-smpp)); **jSMPP** (community, SMPP 3.4, release Apr 2026) ([mvnrepository](https://mvnrepository.com/artifact/org.jsmpp/jsmpp-pom)) | First-party Apache Kafka client | Official ClickHouse Java client + JDBC/R2DBC ([CH clients](https://clickhouse.com/docs/integrations/language-clients)); JDBC | Java 29.4%, Kotlin 10.8% | Tanla (Java, C), Route Mobile (Java + SMPP), Kaleyra (Java/Spring), Gupshup (Java) ([Tanla](https://tanla.com/blog-posts/developer-diaries-crafting-scalable-solutions-for-enterprises), [Route Mobile ad](https://www.foundit.in/job/senior-software-developer-java-route-mobile-route-mobile-rml-bengaluru-bangalore-35735518), [Gupshup ad](https://wellfound.com/jobs/740200-software-engineer-java-2-5-years)) |
| **Elixir / Erlang** | **smppex** 3.3.0 (Jul 2026): SMPP 3.4, MIT ([hex.pm](https://hex.pm/packages/smppex), [GitHub](https://github.com/funbox/smppex)); Erlang `oserl`, `smpp34`, `esmpplib` are older or small ([oserl](https://oserl.sourceforge.net/), [esmpplib](https://github.com/silviucpp/esmpplib)) | `brod` (Klarna / kafka4beam); idempotent and transactional support not confirmed ([brod](https://github.com/klarna/brod)) | ClickHouse: community libraries only ([CH clients](https://clickhouse.com/docs/integrations/language-clients)); Postgrex | Elixir 2.7%, Erlang 1.5% | None found among Indian CPaaS (inferred) |
| **C++ / Seastar** | None found for Seastar (inferred) | librdkafka | clickhouse-cpp | C++ 23.5% | Tanla lists C ([Tanla](https://tanla.com/blog-posts/developer-diaries-crafting-scalable-solutions-for-enterprises)) |
| **Zig** | None found (inferred) | – | – | 2.1% | – |

Usage numbers: [Stack Overflow Developer Survey 2025, technology](https://survey.stackoverflow.co/2025/technology/).
This is a global sample. No India-only language survey was found, so the job ads stand in for India.

### 1.3 Verdict per tier

**(a) SMPP edge** (long-lived binds, windowing, throttling, DLRs)

- **Use now: Go.**
  - The library works today.
  - The measured bottleneck, one `write()` per PDU, is fixed without changing language. Go's `net.Buffers` is "optimized into an OS-specific batch write operation (such as writev)" ([net.Buffers](https://pkg.go.dev/net#Buffers)). `bufio` with a flush on window-full or a timer also works.
- **Adopt when: Rust or JVM.** Re-evaluate both once the edge runs as its own process (Phase 3) and edge CPU is the largest line in the fleet bill.
  - **Rust**: lowest CPU and memory per bind, but `rusmpp` is SMPP v5 and 0.x. India operators speak 3.4, so 3.4 interface-version handling and DLT TLVs need hardening (inferred).
  - **Java (Netty + Cloudhopper/jSMPP)**: the most production history in SMPP and the largest hiring pool among Indian CPaaS. Costs: JVM memory and warm-up (inferred).
- **Watch: Elixir.** `smppex` is maintained and BEAM suits many supervised connections. It drops to "watch" only because of hiring: 2.7% usage, and no Indian CPaaS job ad was found.
- **No: C++/Seastar or Zig** for Relay's own code. Their memory-safety and maturity risk is not justified at network-I/O load. Consume them indirectly only, for example if Redpanda, ScyllaDB or TigerBeetle is ever chosen (inferred).

**(b) API / ingest**

- **Use now: Go.** The work is HTTP decoding, auth, idempotency and an append to the journal or bus. `encoding/json/v2` decodes "up to 10x" faster ([Go blog](https://go.dev/blog/jsonv2)).
- No candidate's per-core gain outweighs rewriting a working, measured tier (inferred).

**(c) Campaign orchestration + settlement**

- **Use now: Go.** This tier is bound by Postgres and ClickHouse round trips, not by the CPU of the language (REPORT §10.5).
- **Adopt when:** Kotlin/Java only if the team becomes JVM-first for hiring reasons.

**What makes any of these swappable** is section 9: one contract per port, a conformance suite per port, and language-neutral wire formats.

---

## 2. Protocols: what to offer customers, what to use inside

### 2.1 Customer-facing

| Option | Strengths | Weaknesses | Fit for Relay | Sources |
|---|---|---|---|---|
| **REST/JSON + bulk endpoint** | Universal. A bulk call carries many messages to many destinations under one `bulkId`, as Infobip's `POST /sms/2/text/advanced` does (v3 now exists, and v2 is marked legacy) | Per-message JSON parse cost; no push | **Use now.** One endpoint taking up to N messages (e.g. 1,000) per request, plus an idempotency key per request (exists) | [Infobip send SMS](https://infobip.com/docs/api/channels/sms/outbound-sms/send-sms-message), [Infobip SMS API](https://www.infobip.com/docs/sms/api), [Infobip delivery (v3)](https://www.infobip.com/docs/sms/message-delivery) |
| **SMPP server for customers** | What high-volume aggregators and banks expect. Kaleyra offers SMPP 3.4 with multiple binds. Infobip allows "up to 4 sessions … no other throughput limitations". Sinch defaults to 10 TPS per bind with a window of 10. Twilio offers SMPP | A stateful TCP server to run. Customer binds must be owned by a node, like operator binds | **Adopt when** a customer needs sustained >~1k/s or brings an SMPP-only stack (inferred threshold). It reuses the edge's SMPP code in the server role | [Kaleyra SMPP](https://kaleyra.freshdesk.com/support/solutions/articles/3000091795-introduction-to-smpp-interface), [Infobip SMPP](https://www.infobip.com/docs/essentials/api-essentials/smpp-specification), [Sinch SMPP](https://developers.sinch.com/docs/sms/smpp/connectivity), [Twilio SMPP](https://twilio.com/docs/smpp/key-concepts) |
| **gRPC (+ streaming)** | Protobuf, typed SDKs, bidirectional streaming | HTTP/2-only. Browsers need a proxy. One long-lived connection defeats per-connection L4 balancing (Kubernetes blog) | **No as the only public API.** Acceptable as an option through Connect | [K8s gRPC LB](https://v1-33.docs.kubernetes.io/blog/2018/11/07/grpc-load-balancing-on-kubernetes-without-tears) |
| **Connect RPC** | One handler serves the Connect protocol (HTTP/1.1, 2 or 3; JSON or protobuf; plain `curl`), gRPC and gRPC-Web. Unary calls use real HTTP status codes | Smaller ecosystem than plain gRPC. Bidirectional streaming needs HTTP/2 | **Adopt when** SDKs or streaming submits are requested. Contracts stay in protobuf (section 9.3) | [Connect protocol](https://connectrpc.com/docs/protocol), [multi-protocol](https://connectrpc.com/docs/multi-protocol/), [Buf blog](https://buf.build/blog/connect-a-better-grpc) |
| **Webhooks (batched, signed)** | What every CPaaS does. The Standard Webhooks spec fixes `webhook-id`, `webhook-timestamp` and an HMAC `webhook-signature`, and keeps the same id on retries so receivers can dedupe. OWASP recommends such a signed scheme | One HTTP call per event is the cost at 100 crore (REPORT §10.4) | **Use now.** Up to 100 events per POST by opt-in; per-endpoint queue and caps (architecture-research §6) | [Standard Webhooks spec](https://github.com/standard-webhooks/standard-webhooks), [OWASP cheat sheet](https://cheatsheetseries.owasp.org/cheatsheets/Webhook_Security_Cheat_Sheet.html) |
| **SSE (Server-Sent Events)** | One-way push over plain HTTP; the browser reconnects automatically | One direction only | **Adopt when** the dashboard needs live campaign counters | [WHATWG SSE](https://html.spec.whatwg.org/multipage/server-sent-events.html) |
| **WebSocket** | Two-way | Stateful, and nothing in Relay needs two-way push (inferred) | **Watch** | – |

### 2.2 Internal service-to-service

| Option | Use for | Why | Sources |
|---|---|---|---|
| **In-process calls behind port interfaces** | Everything, while Relay is one binary | Zero network cost. The port interfaces are what later become wire contracts | section 9 |
| **Kafka events** (protobuf payloads) | The default between services once split: submit → route → edge → receipt → settle → outcome/webhook | Decouples speed; replayable; one write feeds many consumers. This is LinkedIn's "log as the unifying abstraction" | [Kreps, The Log](https://engineering.linkedin.com/distributed-systems/log-what-every-software-engineer-should-know-about-real-time-datas-unifying) |
| **gRPC / Connect + protobuf** | Synchronous queries only: balance check, price lookup, "where is bind X owned" | Typed, compact. Needs client-side or L7 balancing in Kubernetes | [K8s gRPC LB](https://v1-33.docs.kubernetes.io/blog/2018/11/07/grpc-load-balancing-on-kubernetes-without-tears), [Linkerd](https://linkerd.io/2018/11/14/grpc-load-balancing-on-kubernetes-without-tears/) |
| **REST/JSON internally** | No | Untyped contracts drift, and JSON costs more CPU to parse (inferred; see 2.3) | – |

### 2.3 Payload efficiency: protobuf vs JSON, measured on a Relay-shaped event

Measured here (inferred setup, reproducible script at
`/private/tmp/claude-501/s/226791968109/scratchpad/techcmp/size.py`):
- One delivery-outcome event with 10 fields: id, tenant, campaign, seq, status, error, submit ms, delivery offset, operator ref, segments.
- Hand-encoded protobuf wire format vs compact JSON, over 10,000 events, 90% delivered.

| Encoding | Per event | Batch of 500, zlib level 6 |
|---|---|---|
| Protobuf | **50.2 B** | **21.6 B/event** |
| JSON (compact, field names) | 217.7 B | 24.9 B/event |

What this shows:
- Uncompressed, protobuf is **~4.3× smaller**.
- Once batches are compressed, as Kafka does with zstd/lz4 batches, the gap shrinks to ~15%. The random 16-character operator ref dominates.
- This matches published tests: protobuf is "almost 4 times" smaller raw ([Ruby test](https://sia.hackernoon.com/protobuf-vs-json-in-the-ruby-world)), and gzip narrows the gap as payloads grow ([Go test](https://nilsmagnus.github.io/post/proto-json-sizes)).

**Conclusion (inferred):** choose protobuf internally for **CPU and typed, versioned contracts**, not for bytes on the wire. Keep JSON for customers.

---

## 3. Message bus

Throughput is not the deciding criterion. At 101k msg/s × ~50–220 B the bus carries ~5–22 MB/s (inferred).
That is far below every candidate's published figures. The criteria are:
- durability per accepted message;
- replication;
- replay;
- operational burden;
- license;
- exactly-once support;
- an archive path.

| Option | Strengths | Weaknesses | Fit for Relay | Sources |
|---|---|---|---|---|
| **Apache Kafka 4.x (KRaft)** | ZooKeeper removed in 4.0. Idempotent producer and transactions (KIP-98). Tiered storage production-ready since 3.9. **Share groups (queues) production-ready in 4.2** (Feb 2026). Infobip runs "800K messages/s"; Twilio and Tanla run Kafka | JVM, page-cache heavy. Does not fsync per message by default and relies on replication. Share groups give no ordering and have no DLQ yet (KIP-1191) | **Adopt at the 3-node step**: RF 3, `min.insync.replicas=2`, `acks=all`. Use share groups later for webhook workers | [Kafka 4.0](https://kafka.apache.org/blog/2025/03/18/apache-kafka-4.0.0-release-announcement/), [KIP-98](https://cwiki.apache.org/confluence/display/KAFKA/KIP-98+-+Exactly+Once+Delivery+and+Transactional+Messaging), [3.9 tiered GA](https://kafka.apache.org/blog/2024/11/06/apache-kafka-3.9.0-release-announcement/), [4.2 release](https://kafka.apache.org/blog/2026/02/17/apache-kafka-4.2.0-release-announcement/), [Thoughtworks on share groups](https://thoughtworks.com/radar/platforms/kafka-share-groups), [topic config](https://kafka.apache.org/41/generated/topic_config.html), [Infobip](https://infobip.com/infrastructure) |
| **Redpanda** | Kafka API, so clients do not change. C++/Seastar, thread-per-core. fsync per batch (vendor) | **License**: "free to use, including in production, on up to 50 cores across your organization"; from 26.3 a cluster above 50 cores without a license counts as enterprise. **Tiered Storage, Continuous Data Balancing, RBAC and Audit Logging are enterprise features.** Independent re-tests did not reproduce all vendor speed claims | **Watch.** The 50-core cap and paid tiered storage matter at 10+ nodes. Kafka-API compatibility keeps it a one-config swap (inferred) | [Redpanda licensing](https://docs.redpanda.com/current/get-started/licensing/overview), [Vanlightly](https://jack-vanlightly.com/blog/2023/5/15/kafka-vs-redpanda-performance-do-the-claims-add-up) |
| **NATS JetStream** | One small Go binary; simplest to run | fsync every 2 min by default. Jepsen 2.12.1 findings | **Watch** (already the second choice in architecture-research) | [sync_interval](https://docs.nats.io/reference/config/jetstream/sync_interval), [Jepsen](https://jepsen.io/blog/2025-12-08-nats-2.12.1) |
| **Apache Pulsar** | Separate storage tier (BookKeeper); multi-tenant | Three tiers to run | **No** | [Conduktor](https://conduktor.io/glossary/kafka-vs-pulsar) |
| **RabbitMQ Streams** | Fast in vendor tests: ~1.1M msg/s on one stream with 12 B payloads on c2-standard-16 | Smaller Go and Kafka-style ecosystem; skills point elsewhere | **No** for the core bus | [RabbitMQ](https://www.rabbitmq.com/blog/2025/09/26/stream-delivery-optimization) |
| **Aeron (+ Cluster)** | UDP/IPC transport and a Raft cluster; built for trading. Apache 2.0 | Kernel bypass only in the paid edition. Trading-oriented, not a durable multi-consumer log for business events | **No.** Microsecond latency is not Relay's need (operators answer in ms) (inferred) | [Aeron GitHub](https://github.com/real-logic/Aeron), [AWS on Aeron](https://aws.amazon.com/blogs/industries/aeron-performance-enables-capital-markets-to-move-to-the-cloud-on-aws) |
| **Chronicle Queue** | Memory-mapped persisted queue in Java | "To make the data accessible to multiple hosts, the only supported way is Chronicle Queue Replication (Enterprise feature)" | **No** (single host unless paid; JVM-only) | [Chronicle FAQ](https://www.github.com/OpenHFT/Chronicle-Queue/blob/ea/docs/FAQ.adoc) |
| **Postgres as queue** (`SKIP LOCKED`, pgmq) | Transactional with the ledger; nothing new to run | Every claim and completion is an UPDATE, which creates dead tuples, VACUUM pressure and index bloat. CPU pegged at high connection counts (pgsql-performance thread) | **Use now only as the transactional outbox** (hold + "accepted" event in one commit). **No** as the main message path | [PlanetScale](https://planetscale.com/blog/keeping-a-postgres-queue-healthy), [Microsoft](https://techcommunity.microsoft.com/blog/adforpostgresql/potential-consequences-of-using-postgres-as-a-job-queue/4514332), [pgsql thread](https://www.postgresql.org/message-id/c192f8bf-a747-6ad9-c54d-1bd6febafc4f%40talentstack.to), [outbox](https://microservices.io/patterns/data/transactional-outbox) |

### 3.1 Exactly-once, and where it stops

- **Producer side.** The Kafka idempotent producer and transactions give exactly-once **inside Kafka** ([KIP-98](https://cwiki.apache.org/confluence/display/KAFKA/KIP-98+-+Exactly+Once+Delivery+and+Transactional+Messaging)).
- **Sinks** must be idempotent on the deterministic message id:
  - ClickHouse `insert_deduplication_token` drops retried inserts within `replicated_deduplication_window` ([CH dedup](https://clickhouse.com/docs/guides/developer/deduplicating-inserts-on-retries)).
  - The ledger is unique on (hold id, entry type).
  - Bitmap OR is idempotent by definition: adding seq *n* twice leaves the set unchanged (inferred).
- **The operator edge cannot be exactly-once.** An SMSC does not deduplicate `submit_sm`. The per-bind journal ("handed to operator" before the write) stays, whatever bus is chosen (architecture-research §1.5).

### 3.2 Tiered storage as an archive?

- **Kafka tiered storage (KIP-405)** moves closed log segments to S3/HDFS. It is production-ready since 3.9 ([3.9 docs](https://kafka.apache.org/39/operations/tiered-storage/)).
- **Do not use it as the archive (inferred).** It keeps the **raw event stream**: ~50–220 B/event plus replicas. The storage target is megabytes/day of **outcomes**, and the archive belongs in the outcome store and Parquet (section 4). Use tiered storage only to lengthen replay retention (e.g. 7–30 days) cheaply.
- **Diskless topics (KIP-1150)** were accepted in March 2026. Implementation KIPs 1163/1164 were still under discussion in August 2026 and are not GA ([Aiven](https://aiven.io/blog/kip-1150-accepted-and-the-road-ahead), [SoftwareMill](https://softwaremill.com/diskless-kafka-object-storage-kip-1150-and-kafkas-future/)). **Watch.**

---

## 4. Message-outcome storage (target: megabytes per day)

### 4.1 What the store must do (from message-data-model.md)

1. **Smallest bytes.** Keep only what is new per message: an outcome (<1 bit of information at 90% delivered), a sparse error code, and coarse delivery time.
2. **Fast point lookup.** Answer "was message X delivered, when, why not" where X = (batch, position).
3. **Idempotent, duplicate-free writes.**
4. **Fast aggregates** per campaign, tenant and day.
5. **Erasure and retention** per DPDP and the customer's setting, by dropping whole partitions.

### 4.2 Options

| Option | Strengths | Weaknesses | Fit | Sources |
|---|---|---|---|---|
| **ClickHouse: `AggregatingMergeTree` + `groupBitmap` (roaring) + ZSTD/Delta/T64 columns** | Bitmaps are built with `groupBitmapState` and tested with `bitmapContains`; AND/OR/XOR and cardinality are built in. Already deployed. TTL moves to S3 and partition drops work. **Lab: 0.28 B/msg for outcome bitmaps** (10 lakh messages in two 5-lakh campaigns, all statuses; `o_bitmap_big` = 282,740 B). A plain columnar outcome row measured 0.45 B/msg (`p_small`) (measured, preliminary, `storage-lab/results/parts.tsv`) | Merges (not row updates) are the update path. The serialized bitmap format is ClickHouse's own, so use the portable spec for export (inferred) | **Use now** | [bitmap functions](https://clickhouse.com/docs/reference/functions/regular-functions/bitmap-functions), [groupBitmap](https://clickhouse.com/docs/reference/functions/aggregate-functions/groupBitmap.md), [codecs](https://clickhouse.com/docs/reference/statements/create/table/codec), [MergeTree TTL](https://clickhouse.com/docs/engines/table-engines/mergetree-family/mergetree) |
| **Parquet (ZSTD) on object storage, ± Iceberg** | Open format readable by every engine. Lab: lean per-message rows at **9.74 B/msg** (`g2_leanmin_zstd.parquet`, measured). Iceberg adds merge-on-read deletes; v3 deletion vectors suit frequent changes | Not for point lookups at low latency. Streaming writes make small files, so compaction is needed | **Adopt when** retention exceeds hot disk: daily export of bitmaps (portable Roaring) and exceptions | [storage-lab results](storage-lab/results/parquet.tsv), [Iceberg v3 (AWS)](https://aws.amazon.com/blogs/big-data/accelerate-data-lake-operations-with-apache-iceberg-v3-deletion-vectors-and-row-lineage), [Cloudera row-level ops](https://docs.cloudera.com/cdw-runtime/cloud/iceberg-how-to/topics/iceberg-row-level-ops.html) |
| **Roaring libraries** (CRoaring, Java RoaringBitmap, Go `roaring`, `roaring-rs`) | One **portable serialization spec** shared by C, Java, Go and Rust. Used by Lucene, Druid, Spark, Pinot and others. Run containers (2016) compress sorted runs | A library, not a database: durability and indexing are yours | **Use now** as the in-process format for building per-batch outcome sets and for the archive file format | [RoaringFormatSpec](https://github.com/roaringbitmap/roaringformatspec), [Roaring paper 2014](https://arxiv.org/abs/1402.6407), [run containers 2016](https://arxiv.org/pdf/1603.06549v4.pdf) |
| **Postgres + pg_roaringbitmap** | `rb_build`, `rb_contains`, `@>`; keeps outcomes next to the ledger | Each update to a large bitmap value rewrites the whole TOASTed value under MVCC: write amplification at 10k+ updates/s (inferred). Regression-tested on PG 13+ | **No** at 100 crore. Fine for small deployments | [pg_roaringbitmap](https://pgxn.org/dist/pg_roaringbitmap/README.html) |
| **Apache Pinot (upsert)** | Real-time OLAP; roaring indexes | The upsert primary-key map lives **in heap** per key. Uber ran 376 GiB hosts at ~80% memory. A billion new keys a day is the wrong shape | **No** | [Pinot upsert](https://docs.pinot.apache.org/build-with-pinot/ingestion/upsert-dedup/upsert), [Uber](https://www.uber.com/blog/enabling-infinite-retention-for-upsert-tables) |
| **Apache Druid** | Ingest-time rollup; roaring bitmap indexes; immutable time-partitioned segments | Rollup loses per-message answers. Changes mean re-ingesting intervals. Several process types to run | **No** (ClickHouse already covers aggregates) | [rollup](https://druid.apache.org/docs/latest/ingestion/rollup), [segments](https://druid.apache.org/docs/latest/design/segments), [architecture](https://druid.apache.org/docs//0.20.0/design/architecture.html) |
| **ScyllaDB / Cassandra** | Proven per-key store at trillions of messages (Discord: 177 Cassandra → 72 Scylla nodes) | One row per message carries a key, a timestamp and SSTable overhead: tens of bytes, not fractions of a byte (inferred). Compaction space amplification | **No** for outcomes. **Watch** for operator-ref → message lookups if ClickHouse EmbeddedRocksDB stops scaling | [Discord](https://discord.com/blog/how-discord-stores-trillions-of-messages), [Scylla compaction](https://docs.scylladb.com/manual/stable/kb/compaction.html) |
| **RocksDB / LMDB (embedded)** | Fastest local key-value; RocksDB tunes write, read and space amplification | Replication and backup are yours | **Use now only inside ClickHouse** (`EmbeddedRocksDB` for transient refs) or as an edge-local cache | [RocksDB tuning](https://www.github.com/facebook/rocksdb/wiki/RocksDB-Tuning-Guide), [space amplification (CIDR'17)](https://cidrdb.org/cidr2017/papers/p82-dong-cidr17.pdf) |

### 4.3 Verdict

**Use now: ClickHouse**, with this layout:
- one `AggregatingMergeTree` row per (batch, status) holding a roaring bitmap of positions;
- a sparse `(batch, position, error)` table;
- per-batch minute histograms of delivery time;
- each insert carrying `insert_deduplication_token = batch:attempt`.

**Adopt when:** export a portable Roaring + Parquet archive to object storage daily, once retention passes hot disk.

At the lab's 0.28 B/msg the outcome part is ~283 MB/day at 100 crore and ~1.13 GB/day at 400 crore (inferred
arithmetic). Storing "delivered" as the complement of the other sets lowers that further (method in
`storage-lab/08_megabytes.sql`; final numbers in `storage-lab.md`).

---

## 5. System of record: money

| Option | Strengths | Weaknesses | Fit | Sources |
|---|---|---|---|---|
| **Postgres 16+ (partitioned ledger)** | Already in place. 0.3 B/msg and 0.2 of a core today (REPORT §5.1, §10.1). Dropping time partitions avoids VACUUM. Streaming replicas, pgBackRest | One write primary. Sharding means Citus or app-level sharding | **Use now.** Keep holds per page of 500 | [PG partitioning](https://www.postgresql.org/docs/18/ddl-partitioning.html), [pgBackRest](https://pgbackrest.org/), [Patroni](https://github.com/zalando/Patroni) |
| **TigerBeetle** | Debit/credit as the data model. Two-phase transfers map exactly to hold → capture/void. Apache 2.0. Jepsen: strong serializability (0.16.x) | "Uses a single core by design", so more nodes add reliability, not throughput. Linux ≥5.6 only. A new datastore to back up | **Adopt when** holds become per message or ledger writes reach ~10k+/s (inferred trigger) | [two-phase transfers](https://docs.tigerbeetle.com/coding/two-phase-transfers/), [performance](https://docs.tigerbeetle.com/concepts/performance/), [Jepsen](https://jepsen.io/analyses/tigerbeetle-0.16.11), [site](https://www.tigerbeetle.com/) |
| **YugabyteDB** | Apache 2.0. YSQL reuses Postgres' query layer over a Raft-replicated store (DocDB, from RocksDB), with automatic sharding | Not every Postgres feature works distributed. Consensus adds latency per write (inferred) | **Adopt when** one Postgres primary cannot carry the write load, or multi-region active-active is required | [YugabyteDB FAQ](https://docs.yugabyte.com/latest/faq), [license blog](https://www.yugabyte.com/blog/why-we-changed-yugabyte-db-licensing-to-100-open-source/) |
| **CockroachDB** | Postgres wire-compatible, multi-region | **Core was retired on 18 Nov 2024** (v24.3). The free Enterprise tier is for businesses under $10M revenue and **requires telemetry**; above that it is paid | **Watch** (license risk as Relay grows) | [Cockroach license](https://www.cockroachlabs.com/enterprise-license-update/), [InfoQ](https://www.infoq.com/news/2024/09/cockroachdb-license-concerns) |

The **Ledger port** (section 9.4) is shaped as reserve/capture/release with idempotency keys, so Postgres and
TigerBeetle are interchangeable adapters (inferred).

---

## 6. Hot state and rate limits

| Option | Strengths | Weaknesses | Fit | Sources |
|---|---|---|---|---|
| **Valkey** | Linux Foundation fork of Redis 7.2.4 under **BSD-3**; backed by AWS, Google, Ericsson, Oracle and others. 8.0 added multi-threaded I/O: ~1.19M RPS vs 360K on 7.2 (vendor; 8 I/O threads, 512 B SETs, 650 clients, c7g.16xlarge) | Command execution is still single-threaded | **Use now** for GCRA (per-account RCS TPS, tenant API quotas) and short-lived keys | [Valkey 8 benchmark](https://valkey.io/blog/unlock-one-million-rps/), [LF announcement](https://www.linuxfoundation.org/press/valkey-8-0), [InfoQ](https://www.infoq.com/news/2025/05/redis-agpl-license) |
| **Redis 8** | Original project; AGPLv3 since May 2025, alongside RSALv2/SSPLv1 | Copyleft or source-available terms: a legal review is needed (inferred) | **Watch** | [Redis licensing](https://redis.io/compare/open-source), [The Register](https://www.theregister.com/2025/05/01/redis_returns_to_open_source/) |
| **Dragonfly** | Multi-threaded, Redis-compatible | Source-available (DSAL from v2.1; BSL before). Gaps with Redis modules and Lua edge cases reported | **Watch** | [Dragonfly license](https://www.dragonflydb.io/docs/about/license), [comparison](https://singhajit.com/redis-vs-dragonflydb-vs-keydb/) |
| **KeyDB** | Multi-threaded Redis fork (BSD) | Little development since the Snap acquisition (reported) | **No** | [comparison](https://singhajit.com/redis-vs-dragonflydb-vs-keydb/) |
| **In-process state + Kafka compacted topics** | Routes, price cards, template approvals and bind ownership tables are pushed to every node and read with no network hop; replayable on restart | Eventually consistent; not for counters shared across nodes | **Adopt** with Kafka (Phase 2) for config-like data; per-bind TPS stays in process (architecture-research §3.2) | [Kafka topic config (cleanup.policy)](https://kafka.apache.org/41/generated/topic_config.html) |

The fail-closed rule for RCS limits (architecture-research §3.2) is part of the RateLimiter contract, not of any one adapter.

---

## 7. Deployment and orchestration

| Option | Strengths | Weaknesses | Fit | Sources |
|---|---|---|---|---|
| **systemd + Docker Compose per node, Ansible** | What runs today; nothing new to learn | Manual placement, failover and rollout across many nodes | **Use now** (Phases 1–2) | [Compose](https://docs.docker.com/compose/) |
| **k3s** | Single binary under 100 MB; CNCF sandbox; server node minimum 2 cores / 2 GB (HA small profile: 2 vCPU / 4 GB) | Still Kubernetes concepts | **Adopt when** ~6–10 nodes (inferred) | [k3s requirements](https://docs.k3s.io/installation/requirements), [SUSE docs](https://documentation.suse.com/cloudnative/k3s/latest/en/installation/requirements.html) |
| **Kubernetes (kubeadm or managed)** + operators | Strimzi for Kafka (CNCF incubating since Feb 2024); CloudNativePG for Postgres; Altinity operator for ClickHouse. 28.5% usage (SO 2025) | gRPC and long-lived TCP need L7 or client-side balancing. SMPP binds must be pinned by leases, not by Services (inferred) | **Adopt when** 10+ nodes or several cells | [Strimzi CNCF](https://www.cncf.io/blog/2024/02/08/strimzi-joins-the-cncf-incubator/), [CloudNativePG](https://github.com/cloudnative-pg/cloudnative-pg), [Altinity operator](https://github.com/Altinity/clickhouse-operator), [SO 2025](https://survey.stackoverflow.co/2025/technology/) |
| **Nomad** | Simpler than Kubernetes; also runs non-container work | **BSL since Aug 2023** (not open source); needs Consul for service discovery in production; smaller ecosystem | **Watch** | [HashiCorp BSL (InfoQ)](https://www.infoq.com/news/2023/08/hashicorp-adopts-bsl), [Nomad vs K8s](https://developer.hashicorp.com/nomad/intro/vs) |

Configuration and service discovery:
- **Now:** static config files with Ansible, and the Postgres lease table for bind ownership.
- **From Phase 2:** compacted Kafka topics for dynamic tables.
- **From Phase 3:** Kubernetes Services and DNS for stateless tiers.
- Feature flags go through OpenFeature (section 9.5).

---

## 8. Observability

| Option | Strengths | Weaknesses | Fit | Sources |
|---|---|---|---|---|
| **OpenTelemetry SDK + Collector** | Vendor-neutral. Go traces and metrics are stable; the Go Logs API/SDK reached RC (v1.47.0-rc.1) in 2026 | Go logs not yet v1 | **Use now** for traces and metrics; keep `slog` for logs until Go logs reach v1 | [OTel Go](https://opentelemetry.io/docs/languages/go/), [Go logs RC](https://opentelemetry.io/blog/2026/go-logs-api-sdk-rc/), [spec status](https://opentelemetry.io/docs/specs/status/) |
| **Prometheus + Grafana** | The standard; RED per bind and per carrier (architecture-research §7) | Single-node TSDB; memory grows with series count | **Use now** | [RED method](https://grafana.com/blog/the-red-method-how-to-instrument-your-services/) |
| **VictoriaMetrics** | Prometheus-compatible. Vendor figures: 1.7×–7× less RAM than Prometheus, depending on the benchmark | Vendor-measured; high cardinality still costs index memory | **Adopt when** Prometheus memory or retention is a problem | [VM cost post](https://victoriametrics.com/blog/reducing-costs-p1/), [elest.io](https://blog.elest.io/inside-victoriametrics-why-it-needs-less-ram-than-prometheus/) |
| **Pyroscope** (push, `runtime/pprof`) | ~2–5% overhead (vendor); its profiles feed Go PGO | Per-language agents | **Use now** | [Pyroscope Go](https://grafana.com/docs/pyroscope/latest/configure-client/language-sdks/go_push/) |
| **Parca** (eBPF) | Profiles any language, useful if a Rust or Java edge arrives | Needs root / CAP_SYS_ADMIN | **Watch** | [parca-agent](https://github.com/parca-dev/parca-agent) |

Rule: label by bind, carrier, tenant and port adapter, **never by message** (cardinality, inferred). Every adapter
emits the same port-level metrics (section 9.4), so two implementations of one port can be compared side by side.

---

## 9. A "fully customizable" architecture: ports, contracts, adapters

### 9.1 Principles

1. **Hexagonal: ports and adapters.**
   - The core (campaign logic, routing decisions, settlement rules, pricing) depends only on **port interfaces**.
   - Every technology sits behind an adapter: SMPP library, bus, database, cache, carrier API.
   - Cockburn's original pattern: [Hexagonal architecture](https://alistair.cockburn.us/hexagonal-architecture/).
   - Netflix used it to "swap data sources without impacting business logic" while moving from monolith data to microservices ([Netflix TechBlog](https://netflixtechblog.com/ready-for-changes-with-hexagonal-architecture-b315ec967749)). AWS documents the same approach ([AWS prescriptive guidance](https://docs.aws.amazon.com/prescriptive-guidance/latest/hexagonal-architectures/adapt-to-change.html)).
2. **A modular monolith first.** Shopify kept one codebase "with strictly enforced boundaries between different domains" and enforced them with a tool (Packwerk) ([Shopify](https://shopify.engineering/deconstructing-monolith-designing-software-maximizes-developer-productivity), [Packwerk](https://shopify.engineering/enforcing-modularity-rails-apps-packwerk)). For Relay: one Go module, one package per port and adapter, and an import-boundary lint in CI (inferred).
3. **Domains with gateways.** Uber's DOMA groups services into domains, each with a single **gateway** and defined **extension points** ([Uber DOMA](https://www.uber.com/blog/microservice-architecture/)). Relay's domains: Ingest, Campaign, Routing, Carrier, Settlement/Ledger, Outcomes, Notify.
4. **Contracts are the stable boundary, not code.** Write the contracts first, in language-neutral IDLs. Then a port can be served by a process in another language (for example a Rust or Java edge) without touching the core.
5. **The log between services.** Kafka topics are the integration surface once processes split ([Kreps](https://engineering.linkedin.com/distributed-systems/log-what-every-software-engineer-should-know-about-real-time-datas-unifying)).
6. **Cells for scale-out.** Deploy whole copies of the stack per group of tenants and binds. Slack moved to cells to "limit the blast radius" and drain an AZ in 5 minutes ([Slack](https://slack.engineering/slacks-migration-to-a-cellular-architecture/), [AWS cells](https://docs.aws.amazon.com/wellarchitected/latest/reducing-scope-of-impact-with-cell-based-architecture/reducing-scope-of-impact-with-cell-based-architecture.html)).

### 9.2 Diagram

```
                       customers
   REST/JSON+bulk   Connect/gRPC (opt)   SMPP server (opt)   webhooks/SSE out
          \               |                 /                      ^
           v              v                v                       |
   +-------------------- INGEST port (contract: relay.v1.SubmitBatch, OpenAPI) -------------+
   |                                                                                        |
   |                CORE (pure domain code; no I/O imports)                                 |
   |   Campaign/Audience snapshot -> Routing -> Pricing -> Settlement rules -> Outcomes     |
   |                                                                                        |
   +---+-----------+-----------+------------+-------------+------------+---------------+----+
       |           |           |            |             |            |               |
   Bus port   Carrier port  Ledger port  OutcomeStore  RateLimiter  Notifier port  Config/Flags port
       |           |           |          port          port           |               |
  +----+----+ +----+-----+ +---+------+ +---+-------+ +---+-----+ +----+------+ +------+------+
  | journal | | SMPP-go  | | postgres | | clickhouse| | inproc  | | webhook   | | file+env    |
  | outbox  | | SMPP-rust| | tiger-   | |  bitmaps  | | valkey  | |  batched  | | OpenFeature |
  | kafka   | | SMPP-java| |  beetle  | | parquet-  | |  GCRA   | | sse       | | kafka-      |
  | (nats)  | | RCS-https| | yugabyte | |  archive  | |         | | smpp      | |  compacted  |
  +---------+ | WA-cloud | +----------+ +-----------+ +---------+ | deliver_sm| +-------------+
              +----------+                                        +-----------+
  Adapter selection = config key per port (+ OpenFeature % rollout per tenant/bind).
  Every adapter passes that port's conformance suite before it can be selected.
  Out-of-process adapters speak the same contract over gRPC/Connect (sync) or Kafka (async).
```

### 9.3 Contracts and schema governance

| Boundary | IDL | Tooling | Compatibility rule | Sources |
|---|---|---|---|---|
| Internal events and RPCs | **protobuf** (one `proto/relay/v1/` tree) | `buf lint`; **`buf breaking`** in CI with the strictest category, `FILE`, or `WIRE_JSON` where Connect JSON is served | No field renumbering or type changes; new fields optional | [buf breaking rules](https://buf.build/docs/breaking/rules/) |
| Kafka topics | **AsyncAPI 3.0** document per topic set (channels, keys, protobuf payload refs, Kafka bindings) | Generated docs and stubs | Same as protobuf | [AsyncAPI 3.0](https://www.asyncapi.com/blog/release-notes-3.0.0), [Kafka bindings](https://www.asyncapi.com/docs/reference/bindings/kafka) |
| Schema registry (from Phase 2) | A Confluent-compatible registry | Serializers check the schema id on produce | **`BACKWARD_TRANSITIVE`** for protobuf, as Confluent recommends ("adding new message types is not forward compatible") | [Confluent schema evolution](https://docs.confluent.io/platform/current/schema-registry/fundamentals/schema-evolution.html) |
| Public REST | **OpenAPI 3.1** (exists: generated `api.HandlerWithOptions`, rea-findings) | Contract tests on examples | Additive only within `/v1` | rea-findings.md |
| Customer webhooks | Standard Webhooks headers + JSON schema per event type | Signature test vectors | Additive only | [Standard Webhooks](https://github.com/standard-webhooks/standard-webhooks) |

### 9.4 Ports and their contracts

Each contract below is the language-neutral behaviour that any adapter must implement. Go signatures are shown
because the core is Go today. The same operations exist as protobuf RPCs and topics so that out-of-process
adapters can implement them (inferred design).

| Port | Operations (Go shape) | Semantics every adapter must guarantee | Adapters (now → later) |
|---|---|---|---|
| **Ingest** | `SubmitBatch(ctx, tenant, idemKey, []Submit) ([]MsgRef, error)` | Idempotent per `idemKey`. "Accepted" only after a durable append (journal fsync now, Kafka `acks=all` later). Returns deterministic ids (batch, position) | REST bulk, Connect, SMPP-server |
| **Carrier** | `Submit(ctx, bind, []Outbound) ([]SubmitResult, error)`; `Receipts() <-chan Receipt`; `Capacity(bind) (tps, window)` | **At most once to the operator.** Journal "handed to operator" before the write; never blind-resend an unknown outcome. Report `ESME_RTHROTTLED`/429 as typed back-pressure. Receipts carry (carrier, operator ref) | SMPP-go → SMPP-rust / SMPP-java; RCS-HTTPS per carrier; WhatsApp Cloud API |
| **Bus** | `Publish(ctx, topic, key, []Event) error`; `Consume(ctx, group, topic, func([]Event) error)` | Per-key order; at-least-once delivery; consumers must be idempotent by event id; commit only after the handler succeeds | journal + outbox → Kafka (franz-go) → (Redpanda/NATS) |
| **OutcomeStore** | `Record(ctx, batch, attempt, []Outcome) error`; `Lookup(ctx, MsgRef) (Outcome, bool)`; `Summary(ctx, batch)`; `Export(ctx, day) (uri)`; `Erase(ctx, tenant, before)` | `Record` is a set union, so it is idempotent and order-independent. Final states never regress. `Erase` drops whole partitions | ClickHouse bitmaps → + Parquet/Roaring archive |
| **Ledger** | `Reserve(ctx, holdID, acct, amt)`; `Capture(ctx, holdID, amt)`; `Release(ctx, holdID)`; `Balance(ctx, acct)` | Idempotent per `holdID`; capture ≤ reserve; holds expire to release; double-entry invariant | Postgres → TigerBeetle (pending/post/void) / YugabyteDB |
| **RateLimiter** | `Allow(ctx, key, n) (ok bool, retryAfter time.Duration)` | GCRA semantics; declared **failure mode per key class** (RCS: fail closed; API quota: fail open) | in-process (per bind) / Valkey GCRA |
| **Notifier** | `Notify(ctx, endpoint, []CustomerEvent) error` | At-least-once; stable `webhook-id`; per-endpoint concurrency and DLQ; batching opt-in | webhook-batched, SSE, SMPP `deliver_sm` to customer binds |
| **Config / Flags** | `Get(key)`; `Watch(prefix)`; flag evaluation via OpenFeature | Versioned values; every adapter choice is a flag | file+env → Kafka compacted topic; OpenFeature provider |
| **Clock / IdGen** | `Now()`; `NextBatch()` | Monotonic; ids derived from (batch, position) | in-process |

Every adapter also exports the **same port metrics**:
- `relay_port_calls_total{port,adapter,result}`;
- `relay_port_latency_seconds{port,adapter}`;
- back-pressure events.

With these, a canary of adapter B can be compared against adapter A on one dashboard (inferred).

### 9.5 Selecting adapters without a rewrite

- **Static selection** in config, for example `carrier.smpp.adapter: go | rust-edge` and `outcome.adapter: clickhouse`. The process wires adapters at start-up (dependency injection by hand; no framework needed) (inferred).
- **Gradual selection** with feature flags through **OpenFeature**, a CNCF vendor-neutral flag API with a Go SDK and swappable providers ([OpenFeature Go SDK](https://openfeature.dev/docs/reference/sdks/server/go)). Typical flags:
  - "route 5% of bind group X through `rust-edge`";
  - "tenant T reads outcomes from the new store".
- **Out-of-process adapters.** The in-process adapter is a thin client that forwards to the external process over the port's gRPC contract or Kafka topics. The core cannot tell the difference.

### 9.6 Conformance suites: prove a new adapter before switching

One reusable test suite per port, run against every adapter:
- **The pattern.** Go's standard library does this: `fstest.TestFS` checks any `fs.FS` implementation, and `nettest.TestConn` checks any `net.Conn` ([fstest](https://pkg.go.dev/testing/fstest), [nettest conntest](https://go.googlesource.com/net/+/master/nettest/conntest.go)).
- **In-process Go adapters** get `porttest.Carrier(t, factory)`, `porttest.OutcomeStore(t, factory)` and so on (inferred design).
- **Adapters in other languages** are tested black-box over their wire contract by the same suite. Async contracts are also checked with Pact message pacts, which are independent of the broker ([Pact messages](https://docs.pact.io/implementation_guides/go/docs/messages)).

What each suite must cover (inferred):

| Port | Must-pass cases |
|---|---|
| Carrier | Bind / rebind / enquire_link; window full; `ESME_RTHROTTLED` back-off; `submit_sm_resp` timeout leaves the message "unknown", never resent; DLR before resp; DLR for unknown ref; UCS-2 and multipart (UDH) segments; DLT TLVs present; journal replay after `kill -9`; sustained-rate soak against the throttling SMSC simulator (architecture-research §7) |
| OutcomeStore | Duplicate `Record` is a no-op; out-of-order outcomes; final state never regresses; `Lookup` after a crash; `Erase` removes all traces; byte budget per 10 lakh messages ≤ target |
| Ledger | Double reserve with the same id; capture > reserve rejected; expiry releases; concurrent capture/release; sum invariant |
| Bus | Redelivery after a consumer crash; per-key ordering; poison message goes to the DLQ |
| RateLimiter | Burst and steady rate within ±x%; failure-mode behaviour when the backend is down |

### 9.7 Switch procedure (per port)

1. **Branch by abstraction.** Put the port interface in front of the existing code ([Fowler](https://www.martinfowler.com/bliki/BranchByAbstraction.html), [AWS](https://docs.aws.amazon.com/prescriptive-guidance/latest/modernization-decomposing-monoliths/branch-by-abstraction.html)).
2. **Conformance green** for the new adapter.
3. **Parallel run or shadow.** Stores: dual-write and compare reads. Bus: shadow-publish. The Carrier port cannot shadow, because operators would get double sends: use **one canary bind** instead ([parallel run](https://herrera-ignacio.github.io/architect-handbook/legacy/architectures/microservices/splitting-monolith/parallel-run)).
4. **Flag ramp:** 1% → 10% → 50% → 100%, watching the port metrics.
5. **Remove the old adapter** after one full retention or settlement cycle.

### 9.8 Strangler-fig path from today's monolith

[Fowler, Strangler Fig](https://martinfowler.com/bliki/StranglerFigApplication.html): grow the new system around the
old one and redirect calls piece by piece; the main benefit is reduced risk.

| Step | Change | Code boundary | Process boundary |
|---|---|---|---|
| S0 | Name the ports as Go interfaces; move SMPP, RCS, ClickHouse, Postgres and Redis calls behind adapters; add the import-boundary lint | Yes | One binary |
| S1 | `proto/relay/v1` contracts + `buf breaking` in CI; AsyncAPI for the future topics | Contracts | One binary |
| S2 | Postgres outbox → Kafka **shadow** publish of `msg.events`; build the outcome bitmaps from it | Bus port | + Kafka (3 nodes) |
| S3 | **SMPP edge as its own process** (Go first), owning binds by lease or partition; core ↔ edge over Kafka (`mt.route.*`, `dlr.raw`) | Carrier port | edge pool |
| S4 | Settlement and webhook workers as Kafka consumers | Ledger, Notifier | worker pools |
| S5 | Optional: alternative-language edge (Rust or Java) behind the same topics, canary bind, flag ramp | Carrier adapter | mixed languages |

---

## 10. Phased adoption path

Triggers are (inferred) from REPORT measurements and architecture-research §8. The load-test numbers for each tier must be re-measured.

| Phase | Shape | Triggers to enter | What is adopted | What stays |
|---|---|---|---|---|
| **1 — one server** (now; up to ~100 crore/day spread over the day) | One binary + Postgres + ClickHouse + Valkey on one host; warm standby recommended | Today | Go fixes (vectored SMPP writes, PGO, GOMEMLIMIT); ports S0–S1; ClickHouse outcome bitmaps; Postgres outbox; batched signed webhooks; OTel + Prometheus + Pyroscope; Valkey GCRA | systemd/Compose; no broker |
| **2 — three servers** (HA; 100 crore including the 25k/s window) | 3 nodes: Kafka KRaft ×3 (RF 3), Postgres primary + sync replica (Patroni + etcd ×3), ClickHouse 2 replicas + Keeper ×3, app on 2 nodes | Need to survive losing a host; window peak > one node; more than one consumer of events | Kafka + schema registry; S2–S3 (edge process, bind leases); compacted config topics; Parquet archive export; SMPP server for large customers | Compose + Ansible |
| **3 — ten+ servers** (400 crore; ~101k/s window) | Separate pools: API, edge (~1,000 binds at 100 TPS), settlement, webhook; Kafka 5+ brokers; ClickHouse shards | Window > ~3 nodes; edge CPU becomes the top cost; per-tier scaling needed | Kubernetes (k3s → full) with Strimzi, CloudNativePG, Altinity; S4; optional S5 (Rust or Java edge canary); VictoriaMetrics; TigerBeetle if per-message holds | Same contracts |
| **4 — cells** (beyond 400 crore, or for isolation by tenant class) | N copies of the Phase 3 stack, each with its own binds, Kafka, Postgres and ClickHouse; a thin global router for tenant → cell; global billing roll-up | A failure in one tenant group must not affect others; a regulatory or contractual need for separation; one Kafka/ClickHouse cluster too big to run | Cell router; per-cell canary deploys; YugabyteDB only if a global ledger must be active-active | Same contracts, so a cell can run a different adapter (e.g. a Rust edge in cell 2 only) |

---

## 11. Open items (to measure, not to assume)

1. **Carrier conformance + load suite** against `gosmpp` with vectored writes. This is the baseline any Rust or Java edge must beat (msg/s per core, p99 `submit_sm_resp` latency, RSS per 100 binds).
2. **`franz-go` support for share groups (KIP-932):** not verified here. Check before planning webhook workers on share groups.
3. **ClickHouse bitmap export format** compared with the portable Roaring spec: verify whether a direct export is possible, or whether the archive job must convert.
4. **India hiring data** for Rust, Elixir and Java versus Go beyond job ads: no source was found. A recruiter or Naukri count would make 1.2 firmer.
5. **Final bytes per message** (outcome + errors + timing + refs) from `storage-lab.md` at 4 / 10 / 100 / 400 crore.
