# Anonymized advisor responses

**Response A:**

EXECUTOR VIEW

Monday morning, the first job is the two fixes that are already measured, not architecture. Batching the SMPP write() calls and the GSM encoding fix take 16.5k to 21.1k msg/s and 3.4k to 12.2k msg/s. That is days of work with a benchmark that already exists. Do it first, because every later decision depends on a real CPU number.

Then fix the three confirmed defects. They can lose money or double-bill, so they come before any rewrite:
1. The reconciler leaves held money stuck above ~55 receipt-less msg/s.
2. ClickHouse retries can double-count. Add an idempotency key or dedup on (campaign, position).
3. RCS has no per-account rate limit. Add a token bucket at 40 TPS per Airtel account.

Also add the bulk endpoint now. The 6k req/s ceiling is the one-message-per-request design, and a batch endpoint removes it.

(1) Store each fact once: yes, but as an additive path. Build "campaign = (audience snapshot, template, outcome)" for campaign traffic only. The prototype exists at 0.189 B/msg with zero duplicates. Run it shadow-write beside the current 239 B schema for two weeks and diff the outputs. Do not make it the system of record until the diff is clean.

(2) Kafka: it has no first step today and the research says no broker on one node. The trigger is the second node. Start with a 3-node KRaft cluster on franz-go, and put an outbox in front of the SMPP edge. Before then, spend nothing on it.

(3) Language: stay on Go. A Rust SMPP edge has no first step until SMPP is a separate process, and the crates are 0.x. Do the process split first, then profile.

(4) Retention versus megabytes: do not promise the owner megabytes for the whole mix. The honest number is ~1.5 GB/day for the realistic mix at 100 crore. Campaign traffic can reach 110-310 MB/day. API/OTP traffic costs at least 7.4 B/msg. Cold Parquet on object storage plus 1-year retention at that size is cheap. Start the DPDP retention job and the erasure job by early 2027, since the rule applies from May 2027.

Five other sessions are editing the same codebase, so use one branch per fix and a conformance test per port. Without that, nothing here lands.

**Response B:**

CONTRARIAN VERDICT: "Store each fact once" as system of record is the most dangerous idea on the table. Do not adopt it as the primary record.

1. Derive-don't-store collides with the law you cited. DPDP r.8(3) requires the recipient to be recoverable for a year. Recovery depends on a frozen audience snapshot and a versioned template surviving intact for 12 months. If either is corrupted, edited, mis-versioned or erased early, every message built on it is unrecoverable at once. Your 0.189 B/msg is a single point of catastrophic failure, not an efficiency win.

2. "Zero duplicates" was measured on a prototype, not on the real defect. You have a confirmed ClickHouse retry double-count today. A position-addressed outcome store helps idempotency, but nobody has shown it survives retries, partial sends, resends, DLR arriving before the submit ack, or operator-side duplicates.

3. Compliance is not the same as recoverability. Deleting an erasure-requested person from a shared snapshot means rewriting it. That breaks the "frozen" premise.

4. The headline number is misleading. Your own realistic mix says 1.5 GB/day, not megabytes. The owner's megabytes target is true only for campaign traffic. OTP/API traffic dominates real storage. Say so plainly, because the owner may be planning on 189 MB.

5. Your real bottleneck is not storage. Two defects (reconciler holding money forever above ~55 receipt-less messages/s, webhooks at one Postgres row plus one HTTPS call per message) fail long before 100 crore. Operators cap you at TPS anyway: all of India's SMS is 230 crore/day, so 400 crore is fantasy sizing.

6. Five other sessions are editing the same codebase. A storage-model rewrite plus Kafka plus a language change under that is a recipe for lost money.

Recommend: fix the money and duplicate defects first. Keep a boring per-message record (22-53 B) as the legal source of truth. Treat derive-from-snapshot as a compression layer that must be provably reversible. No Kafka and no language change until a measured need appears.

**Response C:**

EXPANSIONIST VIEW

The upside is far bigger than "cheaper SMS storage". "Store each fact once" (a message is (campaign, position) plus an outcome) turns Relay's data layer into a compressed, replayable, verifiable ledger. That is a product category, not a cost fix.

1. Yes, make it the system of record. At 0.19 B/msg, 400 crore/day is about 757 MB, so a year of all Indian commercial SMS (~230 crore/day) fits in under 100 GB. Nobody in the CPaaS market can match that on cost. It supports price cuts that competitors cannot copy, and a margin they cannot see.

2. The same primitive covers RCS, WhatsApp, email, push and voice. The abstraction is (audience snapshot, versioned template, outcome stream), and it is channel-agnostic. Build it once and Relay becomes an omnichannel engine rather than an SMS gateway.

3. Compliance becomes a feature. Frozen snapshots and versioned templates give DPDP-grade audit trails that can be sold: "prove what was sent to whom, when, at 1/1000th the storage". Sell it to banks, insurers and government, who pay a premium for provable delivery.

4. The same stack could resell capacity. Once you hold operator connections, a DLT-aware compliance layer and cheap storage, you can offer white-label bulk capacity to smaller CPaaS firms that cannot afford to run it themselves.

5. Kafka and multi-server should be designed for data products. The outcome streams are valuable: delivery analytics, operator quality scoring, fraud and spam signals, and smart routing across operators.

6. Open-source the storage format (a columnar "message ledger" spec) and gain ecosystem pull.

Do not let the 21k msg/s CPU fix distract from the real prize. Ship the derive-don't-store ledger as the system of record now. Treat the broker, the language question and the SMPP edge as swappable adapters behind it.

**Response D:**

OUTSIDER VIEW

1. Your central claim looks too good, and the brief hides the catch. "0.189 B per message" is not storage of messages. It stores outcomes, and recipient and text are rebuilt from a snapshot and a template. A fresh reader would say you moved the bytes, not removed them. The brief's own realistic mix is ~1.5 GB/day. That is a thousand times your "megabytes" goal. The owner's requirement is only met for pure campaigns. Say plainly that megabytes/day is not achievable for the whole business, or redefine the metric. Do not let the goal drive the architecture.

2. "Derive, don't store" as system of record is a risk, not just an optimisation. If a template version or audience snapshot is corrupted, edited or deleted, you lose every message built from it, and no one can prove what was sent. A regulator, a disputing customer or a court needs the actual sent text. The brief never says whether derived records count as the "processing logs" DPDP requires, and it says "not legal advice". Get a lawyer's answer before committing years of direction.

3. Some terms are never explained: DLT, SMPP edge, KRaft, TigerBeetle, "holds". I cannot judge decisions that rest on them.

4. The targets look unreal. All of India sends ~230 crore SMS/day, yet you plan for 400 crore from one company. Capacity should follow signed customers and operator limits, not a number above the whole market. Airtel RCS allows 40 TPS per account, so 101k/s peak is far out of reach there.

5. Confirmed money defects (money held forever, double-counting, per-message webhook rows) matter more than the language or broker choices. Fix them first. Five sessions are editing the same codebase, which is a coordination risk for any architecture change.

Verdict: commit to Kafka at 3 nodes and keep Go. Treat derive-don't-store as an experiment behind an adapter, with raw outcomes kept as the legal record.

**Response E:**

You're asking four questions, but there is really one problem. The question is "how do we store the least while never losing or duplicating anything?" Storage is the symptom. The real problem is that the system has no single source of truth for message identity and outcome.

1. "Derive, don't store" is the right principle, but it should not be the system of record. A message is (campaign, position, outcome). If the audience snapshot or template version is lost or corrupted, 100 crore messages lose their recipients at once, and that breaks "never lose data". Make the frozen snapshot and template version immutable, content-addressed and replicated. They are the record. The outcome stream is derived from them. This is also the only way DPDP's "recipient recoverable for 1 year" holds up.

2. The megabytes target is a vanity metric. It describes only the campaign path (0.19 B per message). The realistic mix is ~1.5 GB/day, and API traffic to new numbers has a floor of ~7.4 B per message. The honest target is "cost per message and bytes per outcome", reported separately for campaign and API traffic. Promising megabytes for all traffic is a promise you can't keep. Compare that with the legal retention minimum: 1 year at 1.5 GB/day is ~550 GB, which costs almost nothing. Storage is not your constraint.

3. The real constraints are correctness and money. Fix these first:
- The reconciler leaves money held forever above ~55 receipt-less messages/s.
- A retried ClickHouse write can double-count.
- There is no per-account RCS rate limit.
These matter more than Kafka, a language change, or 21k vs 25k msg/s. Idempotency keys (message identity) are the prerequisite for everything else, because you can't have "no duplicates" without a stable message ID.

4. Introduce Kafka when you need a second node or a replayable log, not before. Don't change language. CPU profiling already shows cheap wins (batched write() calls, GC tuning).

Roadmap order: identity and idempotency, then fix the defects, then the immutable snapshot, then batching, then Kafka at the 3-node step.

