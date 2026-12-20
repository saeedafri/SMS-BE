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
