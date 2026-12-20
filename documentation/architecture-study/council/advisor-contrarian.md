CONTRARIAN VERDICT: "Store each fact once" as system of record is the most dangerous idea on the table. Do not adopt it as the primary record.

1. Derive-don't-store collides with the law you cited. DPDP r.8(3) requires the recipient to be recoverable for a year. Recovery depends on a frozen audience snapshot and a versioned template surviving intact for 12 months. If either is corrupted, edited, mis-versioned or erased early, every message built on it is unrecoverable at once. Your 0.189 B/msg is a single point of catastrophic failure, not an efficiency win.

2. "Zero duplicates" was measured on a prototype, not on the real defect. You have a confirmed ClickHouse retry double-count today. A position-addressed outcome store helps idempotency, but nobody has shown it survives retries, partial sends, resends, DLR arriving before the submit ack, or operator-side duplicates.

3. Compliance is not the same as recoverability. Deleting an erasure-requested person from a shared snapshot means rewriting it. That breaks the "frozen" premise.

4. The headline number is misleading. Your own realistic mix says 1.5 GB/day, not megabytes. The owner's megabytes target is true only for campaign traffic. OTP/API traffic dominates real storage. Say so plainly, because the owner may be planning on 189 MB.

5. Your real bottleneck is not storage. Two defects (reconciler holding money forever above ~55 receipt-less messages/s, webhooks at one Postgres row plus one HTTPS call per message) fail long before 100 crore. Operators cap you at TPS anyway: all of India's SMS is 230 crore/day, so 400 crore is fantasy sizing.

6. Five other sessions are editing the same codebase. A storage-model rewrite plus Kafka plus a language change under that is a recipe for lost money.

Recommend: fix the money and duplicate defects first. Keep a boring per-message record (22-53 B) as the legal source of truth. Treat derive-from-snapshot as a compression layer that must be provably reversible. No Kafka and no language change until a measured need appears.
