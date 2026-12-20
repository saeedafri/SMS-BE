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
