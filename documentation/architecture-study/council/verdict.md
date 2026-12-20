# Council verdict: Relay architecture, storage and roadmap (20 Dec 2026)

Process: 5 advisors (Contrarian, First Principles, Expansionist, Outsider, Executor) answered
00-framed-question.md independently; 5 anonymous peer reviews (A=Executor, B=Contrarian,
C=Expansionist, D=Outsider, E=First Principles); chairman synthesis below.
Peer reviews unanimously ranked E strongest, A runner-up, C biggest blind spot.

## Where the Council Agrees
- Correctness before architecture: the confirmed defects (money held forever above ~55 receipt-less msg/s,
  double-count on a retried ClickHouse write, no per-account RCS limit, one Postgres row + one HTTPS call per
  webhook) come before Kafka, language or storage changes.
- Megabytes/day holds only for campaign traffic (110–310 MB/day at 100 crore). API/OTP to new numbers costs
  >= 7.4 B/msg; the realistic mix is ~1.5 GB/day. Storage costs little either way (1 year at 1.5 GB/day ~ 550 GB).
- Stay on Go for now; Kafka arrives with multiple nodes, not before.
- Five sessions edit the same code: no big-bang rewrite; each fix on its own branch with a conformance test.

## Where the Council Clashes
- Store each fact once as system of record: Expansionist yes now; Contrarian/Outsider no (compression layer,
  keep a plain 22–53 B record as legal source); First Principles yes if snapshot+template are immutable,
  content-addressed, replicated; Executor yes after two weeks of shadow-write with a clean diff.
- 400 crore: Contrarian/Outsider call it fantasy (all India ~230 crore/day); others size for it. Build for signed
  customers, but don't let the design cap growth.
- Kafka: after a measured need vs at the 3-node step; nobody named a trigger.

## Blind Spots the Council Caught
- Erasure vs frozen snapshot: crypto-shredding (per-recipient keys; destroy the key to erase).
- DR for the snapshot/template store: backup, signed copies, restore drill.
- Migration of the 239 B/msg history and a rollback plan.
- Operator edge cases: DLR before submit ack, duplicate DLRs, ambiguous submit_sm timeout ("exactly once to the
  handset" is impossible there; need a written policy).
- Expansionist arithmetic wrong (0.19 B x 230 crore x 365 ~ 160 GB, campaigns only).
- Executor misattributed the measured gains (they came from parallel bind fan-out + not waiting on the 100 ms
  flush; SMPP write batching 16.6% and GSM 7.3% are still untested).
- 100 crore does not fit one 2-vCPU box at peak: 25k/s needed vs 21.1k measured.

## The Recommendation
1. Store each fact once, in stages: identity first ((campaign_id, position); API (account_id, idempotency key)),
   dedup key everywhere; shadow-write the outcome store until the diff is clean; system of record only when
   snapshots/templates are immutable, content-addressed, replicated with a tested restore; recipients encrypted
   per key (crypto-shredding); snapshot stores per-recipient variables (exact text rebuildable); a lawyer confirms
   derived records satisfy DPDP. API traffic keeps a lean per-message record (~7–22 B).
2. Kafka/multi-server with triggers: land the untested batching + GSM fixes and re-measure. Trigger A: forecast
   promo-window peak > 70% of one node's measured ceiling (~15k msg/s today) -> scale the node up (4–8 vCPU).
   Trigger B: a second node is needed (capacity or availability) -> split SMPP into its own process; Kafka 4.x
   KRaft 3 nodes + franz-go + outbox replaces the local journal as the handoff. Nothing on Kafka before B.
3. Language per component behind ports/adapters: Go for API, campaigns, settlement, webhooks; SMPP edge Go now,
   then benchmark Rust vs Java (Cloudhopper/jSMPP) vs tuned Go once it's a separate CPU-dominant process.
   ClickHouse + Parquet; Postgres ledger (TigerBeetle if per-message holds). gRPC/protobuf internal; REST + bulk
   and an SMPP server for customers.
4. Megabytes, honestly: campaigns 110–310 MB/day at 100 crore (~757 MB at 400) meets the target; API/OTP to new
   numbers >= 7.4 B each; realistic mix ~1.5 GB/day, ~550 GB per legal year, ~160x less than today. Report
   bytes/msg separately for campaign and API; never promise megabytes for the whole mix. Logs (180 d in India)
   and billing aggregates (6–8 y) are separate stores whose size must not grow with message count.

## The One Thing to Do First
Ship deterministic message identity — (campaign_id, position) for campaigns, (account_id, idempotency_key) for
API — as the dedup key on the ClickHouse write path, on its own branch with a conformance test that replays
retried writes. It fixes the confirmed double-count and everything else depends on it.
