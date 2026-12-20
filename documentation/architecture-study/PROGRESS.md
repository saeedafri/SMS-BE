# Architecture study — progress (started 2026-12-20)
Goal: technologies/architecture to (1) cut daily storage as far as possible, (2) raise throughput continuously,
long-term production grade (Rust? Kafka? others), minor + major fixes. Methods asked: REA, LLM council, parallel agents.
Also: monitor the peer session "RCS/SMS load testing and bottleneck analysis" (uncommitted SMS-BE code changes).
Resume point if the session was cut off. Tick items as done.
- [x] A0 data-inventory.md (what/how/format per field; only ~1.1 B of ~60 B/msg is unique information)
- [x] A storage-lab.md (+ user goal 2026-12-20: < 1 GB/day lossless at 100-400 crore; lab asked to measure derive-dont-store variants j-n)  (agent: measured schema variants on local ClickHouse db `lab`)
- [x] B architecture-research.md (agent: Kafka/Redpanda/NATS, Rust vs Go, scaling, HA, sources)
- [x] C rea-findings.md (agent: REA on control-api binary, Jasmin wheel, competitor SDK; open-source gateways)
- [x] D code-fixes.md (agent: read-only audit of hot paths, minor vs major fixes)
- [x] A2 compliance.md (agent: DPDP Act+Rules 2025, TRAI TCCCPR, DoT, CERT-In 180d, IT Act, GST; competitors retention)
- [x] A3 message-data-model.md: filled (lab)/(law) placeholders (draft written: what is a message, what to store, repeatables, no-loss, no-dup)
- [x] A4 technology-comparison.md (agent: ALL options per component — Go/Rust/JVM/BEAM/C++, REST/gRPC/SMPP-server, Kafka/Redpanda/Pulsar/NATS, ClickHouse/Pinot/Scylla/Iceberg; pluggable ports-and-adapters)
- [x] G Compact outcome store IMPLEMENTED in worktree SMS-BE/.worktrees/compact-outcomes (branch feat/compact-outcome-store, not pushed): internal/outcomes (port + ClickHouse column & bitmap adapters, tests pass), cmd/outcome-bench; measure 1 crore day -> MB/day at 4-400 crore MEASURED 1 crore: 0.189 B/msg = 189 MB/day @100cr, 757 MB @400cr; exceptions-only 171/683; floor 112/447; zero duplicates. compact-outcome-store.md
- [x] E LLM council (5 advisors -> 5 anonymous reviews -> chairman) on the architecture decision
- [x] F ARCHITECTURE-PLAN.md (final synthesis: roadmap minor/major, storage, throughput, tech choices)
- [x] Peer session monitored and reported

## Verified by the main session (2026-12-20)
- Reconciler money bug CONFIRMED: one FindStaleMessages query, limit 50,000 per 15 min, 6 h lookback, no loop
  (cmd/control-api/main.go:220, sending/reconciler.go:35, store/messages.go:540-551) -> >55/s receipt-less messages leak holds.
- ClickHouse max_server_memory_usage 900 MB inside a 2 GB container (deploy/clickhouse-limits.xml:10) CONFIRMED.
- MessageWriter retry has no insert dedup token (store/message_writer.go) CONFIRMED by absence.

## User directives 2026-12-20 (second message)
- Multi-server, Kafka when appropriate, gRPC internally ("Go instead of REST" read as gRPC), no "we will never use X".
- Storage for 4-100 crore/day must be MEGABYTES per day; lossless for what must be kept; no duplicates; DPDP + govt compliance; compare competitors.
- Answer: what is this? what details must we store? what are the repeatable elements?

## User directive 2026-12-20 (third message)
- Do NOT assume Go: compare all options, adopt the appropriate one; system fully customizable/pluggable.
- Storage in MEGABYTES/day at 100, 200, 300, 400 crore and beyond - and make sure it is IMPLEMENTED.
