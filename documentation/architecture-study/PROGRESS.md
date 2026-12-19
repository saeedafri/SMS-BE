# Architecture study — progress (started 2026-12-20)
Goal: technologies/architecture to (1) cut daily storage as far as possible, (2) raise throughput continuously,
long-term production grade (Rust? Kafka? others), minor + major fixes. Methods asked: REA, LLM council, parallel agents.
Also: monitor the peer session "RCS/SMS load testing and bottleneck analysis" (uncommitted SMS-BE code changes).
Resume point if the session was cut off. Tick items as done.
- [ ] A storage-lab.md  (agent: measured schema variants on local ClickHouse db `lab`)
- [x] B architecture-research.md (agent: Kafka/Redpanda/NATS, Rust vs Go, scaling, HA, sources)
- [ ] C rea-findings.md (agent: REA on control-api binary, Jasmin wheel, competitor SDK; open-source gateways)
- [ ] D code-fixes.md (agent: read-only audit of hot paths, minor vs major fixes)
- [ ] E LLM council (5 advisors -> 5 anonymous reviews -> chairman) on the architecture decision
- [ ] F ARCHITECTURE-PLAN.md (final synthesis: roadmap minor/major, storage, throughput, tech choices)
- [ ] Peer session monitored and reported
