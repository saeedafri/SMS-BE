# Storage lab: how small can a message record get?

20 Dec 2026. Every number below was **measured** on the local OrbStack ClickHouse (24.8.14, 2 GB
container, 2 vCPU) in a throwaway database `lab`, after `OPTIMIZE ... FINAL`, unless it is marked
**estimate**. Databases `sms` and `sms_test` were not touched. Scripts and raw results are in
[`storage-lab/`](storage-lab/); `storage-lab/all.sh` rebuilds everything in about 5 minutes.
Bytes are decimal: 1 GB = 10^9 B, 1 MB = 10^6 B. "B/msg" means bytes per message on disk.

## 0. Short answers

1. **With realistic data, today's schema costs 239 B per message, not 88 B.** The earlier figure
   came from sequential phone numbers and one fixed text. Random numbers, personalised texts, real
   carrier refs and real receipt strings cost 148 B in `messages`, 42 B in `message_events` and
   48 B in `message_refs`. At 100 crore a day that is **239 GB written per day** and 58 TB held.
2. **Codecs alone save 31%.** ZSTD(1) on every column gives 165 B/msg. Higher ZSTD levels and
   Delta codecs add almost nothing.
3. **A lean schema keeps every per-message fact at 39–53 B/msg, a 78–84% saving** (§3.7). It uses
   64-bit time-ordered ids, numbers stored as integers, no `dlr_raw`, template variables instead of
   the rendered text, no events table and a smaller refs table. A "lean-min" schema that keeps
   only who, to whom, status, error, when (1 s) and cost needs **22.5 B/msg** (9.3 B without refs).
4. **Under 1 GB a day at 100 crore needs under 1 byte per message.** No per-message record that
   keeps the phone number can do that. The number alone carries about 4 bytes of information
   (measured: 4.26 B). Two ways get there:
   - **Store each fact once** (§6). The recipient and the text are rebuilt from a frozen campaign
     audience and a versioned template. Per message we keep only what the network told us: status
     and error cost **0.26 B**, and adding 1-minute send and receipt times costs **0.31 B**. That
     is **260–310 MB a day at 100 crore** and 10–12 MB a day at 4 crore.
   - The audience is still stored, once: 2.2 B per recipient, or 0.07 B if a list is reused 30
     times. API and OTP traffic to unique recipients still costs 7.4 B per message (§7).
5. **Megabytes per day at 4–10 crore is reachable** for campaign outcomes with almost any of the
   §6–7 designs. **At 100–400 crore it is reachable only for the outcome stream.** API traffic
   whose recipients are new each time cannot go below about 1.7 B per message without losing the
   recipient.

## 1. Method

- **Dataset**: 1,000,000 SMS messages generated inside ClickHouse (`00_generate.sql`, in full in
  §8):
  - 200 tenants, skewed so the largest sends 9% and the median about 3,300 messages.
  - 85% of messages in 2,000 campaigns, each sending within 30 minutes. 15% are API sends spread
    over the day.
  - 500 templates in 10 kinds: OTP, shipped, delivered, debit, credit, EMI due, promo and
    appointment. Each message has its own names, amounts, OTPs, order ids, account tails and short
    links. The average text is 119 characters.
  - 999,891 distinct random mobile numbers in the form `+91[6-9]xxxxxxxxx`.
  - Three upstream carriers, each with its own reference format: 19–20 digit decimal, 16 hex
    digits, and 16-digit decimal, all random.
  - Real SMPP receipts in `dlr_raw` (`id:… sub:001 dlvrd:001 submit date:YYMMDDhhmm done date:…
    stat:DELIVRD err:000 text:<first 20 chars>`), averaging 129 bytes.
  - Status: 90.0% delivered, 6% undelivered (5 error codes × 6 carrier `err` values), 2% expired,
    1% rejected and 1% failed.
  - Receipt latency is 0.8 s plus an exponential with a 4 s mean. 2.1% are Verify OTPs, whose text
    is not stored.
  - Events: 3 per sent message and 2 per rejected or failed message, 2,980,005 rows in all.
- **Baseline**: the exact production DDL, as `SHOW CREATE TABLE sms.*` prints it with migrations
  001–013 applied: the same columns, types, sort keys, partitions, TTLs, bloom index and
  EmbeddedRocksDB. `messages` holds one row per message, which is its state after
  ReplacingMergeTree merges.
- **Measurement**: `system.parts.bytes_on_disk` over active parts, which includes marks, the
  primary index and the bloom index. `system.columns` gives per-column bytes. RocksDB sizes are
  `du -sb` of the table directory after `OPTIMIZE`, with one SST file and an empty WAL.
- **Column lab** (`02b_columns.sql`): one wide-part table holds several encodings of the same
  values side by side. Each column has its own file, so the per-column bytes isolate an encoding
  exactly. Variants b–d in the table are built from those column deltas. The lean tables (g1, g2)
  were then built as real tables. The b–d column path reaches 54.0 B for `messages`. The real g1
  table also turns timestamps into offsets, derives `created_at` from the id and narrows other
  columns, and measures 39.3 B.
- **Density check** (`06_dense.sql`): the same 1,000,000 messages packed into 86.4 seconds, which
  is a 1/1000 slice of a 100-crore day, with every latency unchanged. Ids and timestamps then sit
  1,000× closer, as they would at full volume.
- **Insert cost** (`05_insert_cost.sh`): the same rows, exported once as Native files, inserted
  into empty tables in 100,000-row blocks, twice. CPU is from `system.query_log` ProfileEvents.
- Another session was load-testing and twice recreated this stack (and the `lab` volume) during
  the work. Every result here comes from one uninterrupted run (`all.sh` and steps 04, 05, 08),
  and each heavy step waited until the API container was below 30% CPU.

## 2. Baseline: where 239 B per message go

| Table | B/msg | Largest columns (B/msg) |
|---|---:|---|
| `messages` (1 row) | **148.3** | dlr_raw 34.1, rendered_text 29.4, carrier_ref 18.3, id 16.1, msisdn 10.3, 6 timestamps 5.0–5.4 each, route_id 3.3, bloom index 1.2 |
| `message_events` (2.98 rows) | **42.3** | message_id 19.5, occurred_at 14.9, campaign_id 5.3, error_code 1.1 |
| `message_refs` (EmbeddedRocksDB, 0.98 rows) | **48.3** | string key `CARRIER:ref` + 2 UUIDs + DateTime64; RocksDB's own compression barely helps |
| **Total** | **238.9** | uncompressed ~750 |

The earlier 88 B (REPORT.md §5) is what the same schema costs on sequential numbers and one fixed
text. Real traffic is 2.7× that.

## 3. Results by variant

`messages | events | refs` are B/msg. The refs column is the 50-hour lookup table. It is counted
here as written per day, and its 50-hour lifetime is applied in §5.

| Variant | messages | events | refs | **Total** | vs baseline |
|---|---:|---:|---:|---:|---:|
| Baseline (production DDL, default LZ4) | 148.3 | 42.3 | 48.3 | **238.9** | — |
| a. ZSTD(1) on every column | 88.7 | 27.5 | 48.3 | **164.6** | −31% |
| a. ZSTD(3) on every column | 91.0 | 28.0 | 48.3 | **167.4** | −30% |
| a. ZSTD(6) on every column | 86.7 | 27.0 | 48.3 | **162.1** | −32% |
| a. tuned: DoubleDelta/Delta on times, T64 on ints, LowCardinality on codes/route/header, ZSTD(3) | 90.9 | 27.6 | 48.3 | **166.8** | −30% |
| b. a(ZSTD 1) + 64-bit time-ordered id + UInt32 tenant/campaign/template/key ids | 75.6 | 27.5 | 48.3 | **151.5** | −37% |
| c. b + msisdn as UInt64 (T64+ZSTD) | 74.7 | 27.5 | 48.3 | **150.6** | −37% |
| d. c + no `dlr_raw`, template variables instead of rendered text | 54.0 | 27.5 | 48.3 | **129.8** | −46% |
| e. d + events folded into the message row (no events table) | 54.0 | 0 | 48.3 | **102.3** | −57% |
| e′. g1 + a lean events table kept (UInt64 ids, Enum8 states, ms offsets) + refs f5 | 39.3 | 12.3 | 13.2 | **64.8** | −73% |
| **g1. lean schema** (§4) + refs f5 | 39.3 | 0 | 13.2 | **52.5** | **−78%** |
| g1. lean + operator ref derived from our id (f6, no refs table) | 39.3 | 0 | 0 | **39.3** | −84% |
| **g2. lean-min** + refs f5 | 9.3 | 0 | 13.2 | **22.5** | −91% |
| Dense slice (1/1000 of a 100-crore day): baseline | 140.5 | 39.4 | 48.3 | 228.2 | |
| Dense slice: g1 / g2 / lean events | 38.4 / 8.4 | 9.2 | | | |

### 3.1 Codecs (a)
- ZSTD(1) beat ZSTD(3) on this data, at 88.7 B against 91.0 B for `messages`. ZSTD(6) gained
  only 2 B more and costs twice the insert time.
- **Delta/DoubleDelta on timestamps were worse than plain ZSTD.** `created_at` costs 2.30 B with
  ZSTD and 2.76 B with DoubleDelta+ZSTD. The rows are ordered by tenant first, so time is not
  monotonic across the column.
- T64 helps small integers: cost_minor drops from 0.43 to 0.09 B and msisdn from 5.11 to 4.26 B.
- LowCardinality on `route_id` saves 0.9 B.
- What remains after codecs is entropy, not format: the random id (16 B), the variables in the
  text (~17 B), the carrier ref (8–9 B), the phone number (~4.3 B) and the receipt text (~20 B,
  all of it a copy of other columns).

### 3.2 Ids (b), measured in the column lab

| Encoding of the message id | B/msg |
|---|---:|
| UUID v4 (today), LZ4 / ZSTD(1) | 16.07 / 16.00 |
| UUID v7 as a UUID, ZSTD(1) | 14.84 (its 74 random bits stay random) |
| UUID v7 split into two UInt64, hi Delta+ZSTD + lo ZSTD | 3.98 + 8.00 = 11.98 |
| **64-bit time-ordered id** (41 bit ms, 10 bit node, 12 bit sequence), T64+ZSTD / Delta+ZSTD / ZSTD / DoubleDelta | **3.29** / 3.31 / 3.84 / 4.01 |
| Same id on the dense slice (T64+ZSTD) | 2.44 |

The time-ordered id also *contains* `created_at`, so the lean table derives that column (ALIAS)
instead of storing it, saving another 2.3 B.

Tenant, campaign, template and API-key UUIDs already compress well because rows are sorted by
tenant (0.01–0.35 B each). UInt32 dictionary ids save only about 0.4 B in all. Their real gain is
in the events table, where `campaign_id` costs 5.3 B because events are sorted by message id.

### 3.3 Phone numbers (c)
String LZ4 costs 10.26 B, String ZSTD(1) 5.18, UInt64 ZSTD(1) 5.11, UInt64 ZSTD(6) 4.62 and
**UInt64 T64+ZSTD(1) 4.26**. The information floor of a random `[6-9]` + 9-digit number is
log2(4×10⁹) = 31.9 bits, or 4.0 B, so T64 comes within 7% of the floor.

### 3.4 Text and receipt (d)

| Column | LZ4 | ZSTD(1) | ZSTD(6) |
|---|---:|---:|---:|
| rendered_text | 29.42 | 18.08 | 17.86 |
| template variables, Array(String) / joined String | — | 17.19 / 16.20 | — / 16.25 |
| dlr_raw | 34.10 | 19.85 | 18.74 |

- **Storing template id plus variables saves only 1–2 B over the rendered text once ZSTD is on.**
  ZSTD already removes the repeated template words. What remains is the entropy of the
  variables: names, amounts, order ids and link codes, about 17 B. Storing variables is still the
  better design, because it removes the text from logs and lets OTPs be masked, but it is not a
  space win.
- **`dlr_raw` is about 20 B of pure duplication.** Every field in it (ref, submit and done minute,
  stat, err, first 20 characters of the text) is already in other columns.

### 3.5 Events folded into the row (e)
`messages` already has created, sent, delivered and receipt-received times, the status and the
error. For a normal message the 3 event rows repeat those. Dropping them saves 27.5 B (ZSTD) or
42.3 B (today). If the transition log is wanted for non-routine paths such as retries,
fallbacks or reconciler expiries, the lean events table costs 12.3 B/msg (9.2 B dense), against
42.3 B today.

### 3.6 Carrier-reference lookup (f)

| Variant | B/msg |
|---|---:|
| f1. today: EmbeddedRocksDB, key `CARRIER:ref` string, value 2 UUIDs + DateTime64 | 48.35 |
| f2. RocksDB, same key, value UInt32 tenant + UInt64 time-ordered id | 19.04 |
| **f3. RocksDB, key = cityHash64(carrier, ref) UInt64**, same value | **15.49** |
| f4. MergeTree ORDER BY (carrier, ref) String, 50 h TTL | 17.18 |
| **f5. MergeTree ORDER BY ref_hash UInt64** (Delta+ZSTD) | **13.21** |
| f6. ref derived from our own id (the operator echoes our id in the receipt) | 0 |
| n. sequential per-bind refs in a MergeTree sorted by (bind, ref): ref 0.01 + message id 2.99 | ~3.0 |

- The value matters more than the engine: two UUIDs and a DateTime64 are 40 raw bytes, and
  RocksDB's block compression barely touches them.
- f5 is smallest. f3 keeps RocksDB's point-lookup speed, and the 2026-12 `refbench` found a
  key-sorted MergeTree too slow for 7,600 lookups a second on this hardware. **Use f3 unless f5 is
  re-benchmarked.**
- f6 works only where the operator lets us set the id. With SMPP the SMSC assigns `message_id`
  in `submit_sm_resp`, so f6 does not apply there. Some HTTP APIs take a client reference.
- Refs live only 50 hours, so in steady state they are about 2 days of volume:
  13.2 B × 2.08 ≈ 28 GB at 100 crore.

### 3.7 Lean schemas (g)
- **g1 (39.3 B, 38.4 B dense)** keeps every per-message fact except the raw receipt string. Its
  biggest columns are template variables 17.1 B, carrier_ref 8.0, msisdn 4.26, id 3.29,
  settled_ms 2.0, dlr_ms 1.5 and sent_ms 1.1.
- **g2 (9.3 B, 8.4 B dense)** keeps id, tenant, campaign, template, number, status, error,
  carrier, settle time to the second, segments and cost. Its biggest columns are msisdn 4.26,
  id 3.29 and settled_s 0.61.

### 3.8 Cold archive as Parquet (h)

| File | B/msg |
|---|---:|
| baseline `messages` → Parquet zstd / lz4 (UUIDs as FixedString(16); CH 24.8 cannot write UUID to Parquet) | 99.0 / 148.8 |
| g1 lean → Parquet zstd / snappy | **41.4** / 57.4 |
| g2 lean-min → Parquet zstd | **9.7** |

**Parquet zstd is not smaller than ClickHouse ZSTD(1) for the lean schema** (41.4 B against
39.3 B). An archive saves money through the cheaper storage tier, at $0.015 against $0.08 per
GB-month, not through better compression. Exported files are in
`/private/tmp/claude-501/s/226791968109/scratchpad/parquet/` and are not kept.

### 3.9 Counters only (i)
- The production `message_rollup_hourly` for this day (tenant × hour × status) is **17,146 rows,
  179,600 B**.
- With campaign, carrier and error code added it is **73,737 rows, 721,012 B**.
- Rollups grow with tenants × campaigns × hours, not with messages. At 100 crore and 2,000
  campaigns a day they stay **under 1 MB a day (estimate: ~0.2–1 MB)**. They cannot answer
  anything about a single message.

## 4. Proposed lean DDL

### 4.1 `messages` (g1): per-message record, every fact kept

```sql
CREATE TABLE messages_v2
(
    tenant_id     UInt32                    CODEC(ZSTD(1)),       -- Postgres tenants.seq
    id            UInt64                    CODEC(T64, ZSTD(1)),  -- ms since 2026-01-01 << 22 | node << 12 | seq
    created_at    DateTime64(3) ALIAS fromUnixTimestamp64Milli(toInt64(bitShiftRight(id, 22)) + 1767225600000),
    campaign_id   UInt32                    CODEC(ZSTD(1)),       -- 0 = none; campaigns.seq (journey ids in the same space)
    template_id   UInt32                    CODEC(ZSTD(1)),       -- 0 = none; template *version* seq
    sent_by_id    UInt32                    CODEC(ZSTD(1)),       -- 0 = campaign; else api key / user seq
    sender_header LowCardinality(String)    CODEC(ZSTD(1)),
    msisdn        UInt64                    CODEC(T64, ZSTD(1)),  -- 919876543210 (email/RCS ids go to their own tables)
    channel       Enum8('SMS' = 1, 'RCS' = 2, 'WHATSAPP' = 3, 'EMAIL' = 4, 'VOICE' = 5) CODEC(ZSTD(1)),
    status        Enum8('queued' = 1, 'accepted' = 2, 'delivered' = 3, 'undelivered' = 4,
                        'expired' = 5, 'rejected' = 6, 'failed' = 7, 'read' = 8) CODEC(ZSTD(1)),
    error_code    LowCardinality(String)    CODEC(ZSTD(1)),
    dlr_err       LowCardinality(String)    CODEC(ZSTD(1)),       -- the carrier's own err:
    carrier       UInt8                     CODEC(ZSTD(1)),
    route         UInt16                    CODEC(ZSTD(1)),
    carrier_ref   UInt64                    CODEC(ZSTD(1)),       -- decimal or hex refs that fit 64 bits
    carrier_ref_s String DEFAULT ''         CODEC(ZSTD(1)),       -- any other ref format
    sent_ms       UInt32                    CODEC(T64, ZSTD(1)),  -- sent_at = created_at + sent_ms
    settled_ms    UInt32                    CODEC(T64, ZSTD(1)),  -- delivered/failed/expired at = created_at + settled_ms
    dlr_ms        UInt32                    CODEC(T64, ZSTD(1)),  -- receipt received = settled + dlr_ms
    segments      UInt8                     CODEC(ZSTD(1)),
    cost_minor    UInt32                    CODEC(T64, ZSTD(1)),  -- currency is the tenant's
    flags         UInt8                     CODEC(ZSTD(1)),       -- 1 otp, 2 simulated, 4 fallback, 8 read
    vars          Array(String)             CODEC(ZSTD(1)),       -- template variables; [] for a Verify OTP
    version       UInt8                     CODEC(ZSTD(1))        -- state ordinal for ReplacingMergeTree
)
ENGINE = ReplacingMergeTree(version)
PARTITION BY intDiv(id, 362387865600000)          -- one UTC day of ids (86,400,000 ms << 22)
ORDER BY (tenant_id, id)
TTL toDateTime(intDiv(id, 4194304000) + 1767225600) + INTERVAL 365 DAY;
```

### 4.2 `messages` (g2): lean-min

```sql
CREATE TABLE messages_min
(
    tenant_id   UInt32                 CODEC(ZSTD(1)),
    id          UInt64                 CODEC(T64, ZSTD(1)),
    campaign_id UInt32                 CODEC(ZSTD(1)),
    template_id UInt32                 CODEC(ZSTD(1)),
    msisdn      UInt64                 CODEC(T64, ZSTD(1)),
    status      Enum8('queued' = 1, 'accepted' = 2, 'delivered' = 3, 'undelivered' = 4,
                      'expired' = 5, 'rejected' = 6, 'failed' = 7, 'read' = 8) CODEC(ZSTD(1)),
    error_code  LowCardinality(String) CODEC(ZSTD(1)),
    carrier     UInt8                  CODEC(ZSTD(1)),
    settled_s   UInt32                 CODEC(T64, ZSTD(1)),   -- seconds after created_at
    segments    UInt8                  CODEC(ZSTD(1)),
    cost_minor  UInt32                 CODEC(T64, ZSTD(1)),
    version     UInt8                  CODEC(ZSTD(1))
)
ENGINE = ReplacingMergeTree(version)
PARTITION BY intDiv(id, 362387865600000)
ORDER BY (tenant_id, id);
```

### 4.3 Receipt lookup (f3 recommended, f5 if it benchmarks fast enough)

```sql
-- f3: point lookups at RocksDB speed, 15.5 B/msg
CREATE TABLE message_refs_v2 (key UInt64, tenant_id UInt32, message_id UInt64)
ENGINE = EmbeddedRocksDB(180000) PRIMARY KEY key;   -- key = cityHash64(carrier, ref)

-- f5: 13.2 B/msg; whole partitions drop after 50 h
CREATE TABLE message_refs_mt
(
    ref_hash   UInt64 CODEC(Delta, ZSTD(1)),         -- cityHash64(carrier, ref)
    tenant_id  UInt32 CODEC(ZSTD(1)),
    message_id UInt64 CODEC(ZSTD(1))
)
ENGINE = MergeTree
PARTITION BY intDiv(message_id, 90596966400000)      -- 6 hours of ids
ORDER BY ref_hash
TTL toDateTime(intDiv(message_id, 4194304000) + 1767225600) + INTERVAL 50 HOUR
SETTINGS ttl_only_drop_parts = 1;
```

The lab measured f5 unpartitioned. Partitions add one granule read per partition to each lookup,
about 9 for 50 hours. A 64-bit hash collides about 0.1 times per 50-hour window at 100 crore
(§8). Where refs fit 64 bits, key on `(carrier UInt8, ref UInt64)` instead, which is lossless and
the same size.

### 4.4 Optional lean transition log (e′), only if one is wanted

```sql
CREATE TABLE message_events_v2
(
    tenant_id   UInt32 CODEC(ZSTD(1)),
    message_id  UInt64 CODEC(T64, ZSTD(1)),
    from_state  Enum8('' = 0, 'queued' = 1, 'accepted' = 2, 'delivered' = 3, 'undelivered' = 4, 'expired' = 5, 'rejected' = 6, 'failed' = 7, 'read' = 8) CODEC(ZSTD(1)),
    to_state    Enum8('' = 0, 'queued' = 1, 'accepted' = 2, 'delivered' = 3, 'undelivered' = 4, 'expired' = 5, 'rejected' = 6, 'failed' = 7, 'read' = 8) CODEC(ZSTD(1)),
    error_code  LowCardinality(String) CODEC(ZSTD(1)),
    at_ms       UInt32 CODEC(T64, ZSTD(1)),          -- ms after the message's created_at
    campaign_id UInt32 CODEC(ZSTD(1))
)
ENGINE = MergeTree
PARTITION BY intDiv(message_id, 362387865600000)
ORDER BY (tenant_id, message_id, at_ms);
```

The campaign-count materialised view reads `from_state` and `to_state` the same way it does now.

## 5. Projection to 100 and 400 crore a day

- "Held" uses (i) today's retention: messages 365 days, events 90 days, refs 50 hours. Scenario
  (ii) keeps 30 days hot (messages and events) on EBS plus 2 years of Parquet (zstd) on R2, with
  refs at 50 hours.
- EBS gp3 costs $0.08 per GB-month and Cloudflare R2 $0.015 per GB-month.
- One copy only. Double it for a replica, and keep 20–30% free disk for merges.
- `server_log` adds 12.2 B for each API send (REPORT.md §5) and is the same in every variant.

| Variant | Volume/day | Written GB/day | (i) held TB | (i) $/mo all on EBS | (i) $/mo all on R2 | (ii) hot TB | (ii) archive TB | (ii) $/mo (EBS + R2) |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| Baseline | 100 crore | 239 | 58.0 | 4,642 | 870 | 5.8 | 72.3 | 1,550 |
| Baseline | 400 crore | 956 | 232.1 | 18,567 | 3,481 | 23.3 | 289.1 | 6,198 |
| a. ZSTD(1) only | 100 crore | 165 | 35.0 | 2,797 | 524 | 3.6 | 72.3 | 1,371 |
| a. ZSTD(1) only | 400 crore | 658 | 139.9 | 11,188 | 2,098 | 14.3 | 289.1 | 5,484 |
| **g1. lean** | 100 crore | **53** | 14.4 | 1,149 | 216 | 1.2 | 30.2 | 550 |
| **g1. lean** | 400 crore | **210** | 57.5 | 4,598 | 862 | 4.8 | 120.9 | 2,199 |
| **g2. lean-min** | 100 crore | **23** | 3.4 | 274 | 51 | 0.3 | 7.1 | 131 |
| **g2. lean-min** | 400 crore | **90** | 13.7 | 1,094 | 205 | 1.2 | 28.5 | 525 |
| Outcome log k2 + audience (§6, N = 10) | 100 crore | ~0.53 | ~0.19 | ~15 | ~3 | | | |
| Outcome log k2 + audience (§6, N = 10) | 400 crore | ~2.1 | ~0.77 | ~62 | ~12 | | | |

The dense-slice rows (not shown) differ by under 5%. Scenario (ii) costs more than (i)-on-R2 for
g1 and g2, because it keeps 2 years of archive against 1 year of retention. Its point is to keep
only 30 days on fast disk.

## 6. Floor for < 1 GB/day: store each fact once (j, k, l, n)

**Idea.** For campaign traffic, a message is **(campaign_id, seq)**, where seq is its position in
the campaign's frozen audience snapshot. The recipient, text, sender, template, route, rate and
currency are **rebuilt** from the campaign row, the audience snapshot, the template version and
the rate card. Per message we store only what the network told us.

**Losslessness condition.** This loses nothing **only if** all of the following hold. Otherwise
the rebuilt record can silently differ from what was sent.

1. Once a campaign starts, its audience snapshot (numbers and per-recipient variables), template
   version, sender header, rate card version and route plan are immutable and versioned.
2. Dispatch is deterministic: seq *k* always means the *k*-th row of the snapshot.
3. Every per-message deviation is written as a sparse exception row: a re-route to another
   carrier, a fallback channel, a segment count or price that differs from the campaign default,
   or a retry.

Measured on two shapes. In the "5-lakh" shape the 1,000,000 outcomes form 2 campaigns, one
message every 3.6 ms, which is how 2,000 campaigns × 5 lakh make up a 100-crore day. In the
"425-msg" shape they come from the dataset's own 2,000 small campaigns.

| Per-message column (outcome log, ORDER BY (campaign_id, seq)) | 5-lakh | 425-msg (dense) |
|---|---:|---:|
| campaign_id + seq (Delta) | 0.007 | 0.028 |
| status, UInt8 ZSTD(19) | 0.102 | 0.102 |
| error code (dictionary of (our code, carrier err) → UInt16), dense column ZSTD(19) | 0.175 | 0.174 |
| status and error packed into one UInt16 | — | 0.242 |
| send offset after campaign start: ms / 1 s / 1 min | 1.640 / 0.091 / ~0.002 | 1.352 / 0.140 / 0.001 |
| receipt (carrier done) after send: ms / 1 s / 1 min | 2.006 / 0.568 / 0.019 | 1.978 / 0.642 / 0.019 |
| receipt arrival after carrier done, ms (only if kept) | 1.505 | 1.505 |
| carrier, only if routing is per message | 0.249 | 0.249 |
| carrier ref (n): random 64-bit / sequential per bind, in outcome order | 8.00 / 2.34 | |

- **j** (ms times) costs **3.9 B**, **k1** (1 s) **0.94 B** and **k2** (1 min) **0.31 B**.
- Most SMSCs send a receipt's `done date` at minute resolution (`YYMMDDhhmm`), as in this
  dataset. **For those carriers k2 is lossless relative to what the carrier tells us about
  delivery time.** Only our own send and arrival clocks are rounded.
- **l. Audience snapshot**, stored once per campaign (sorted UInt64, T64+ZSTD(3)):
  - 2.23 B per recipient for a 10-lakh list. The floor is log2(C(4·10⁹, 10⁶))/10⁶ ≈ 1.7 B.
  - 3.69 B per recipient for ~425-number lists.
  - The per-recipient personalisation variables cost **16.7 B per recipient**. If templates have
    variables, the text is rebuildable only if those are in the snapshot.
- Reusing a list N times divides its cost by N: numbers cost 2.23 B at N = 1, 0.22 B at N = 10
  and 0.07 B at N = 30.
- **The snapshot is the recipient's personal data** (DPDP Act 2023). §7 covers what that means.

**GB per day by design** (5-lakh shape, campaign traffic only):

| Design | B/msg | 4 crore | 10 crore | 100 crore | 400 crore |
|---|---:|---:|---:|---:|---:|
| j. ms timings, status, error | 3.93 | 157 MB | 393 MB | 3.9 GB | 15.7 GB |
| k1. 1-s timings | 0.94 | 38 MB | 94 MB | 944 MB | 3.8 GB |
| k2. 1-min timings | 0.31 | 12 MB | 31 MB | 306 MB | 1.2 GB |
| + snapshot numbers, list used once / 10× / 30× | 2.23 / 0.22 / 0.07 | 89 / 8.9 / 3.0 MB | 223 / 22 / 7.4 MB | 2.2 GB / 223 / 74 MB | 8.9 GB / 892 / 297 MB |
| + snapshot variables, used once | 16.7 | 669 MB | 1.7 GB | 16.7 GB | 67 GB |
| + carrier ref, sequential / random | 2.34 / 8.0 | 94 / 320 MB | 234 / 800 MB | 2.3 / 8.0 GB | 9.4 / 32 GB |

## 7. Megabytes per day (o, p, q, r, s, t)

| Design | Kept per message | B/msg (5-lakh / 425-msg campaigns) | MB/day 4 cr | 10 cr | 100 cr | 400 cr | Not kept per message |
|---|---|---:|---:|---:|---:|---:|---|
| **p.** status column, UInt8 ZSTD(19) | final status | **0.110** / 0.130 | 4.4 | 11 | 110 | 439 | error, every time, carrier ref, receipt text |
| p′. status column, T64+ZSTD(19) | final status | 0.193 / 0.213 | 7.7 | 19 | 193 | 774 | same as p |
| o. roaring bitmaps per (campaign, status), groupBitmap | final status | 0.283 / 0.390 | 11 | 28 | 283 | 1,131 | same as p |
| o′. bitmaps without the delivered set (delivered = complement; **estimate** from serialized sizes) | final status | 0.171 / 0.185 | 6.8 | 17 | 171 | 684 | same as p |
| **q.** p + sparse errors table (campaign, seq, code), failed only | status, error code (ours + carrier err) | **0.261** / 0.291 | 10 | 26 | 261 | 1,042 | times, carrier ref |
| r1. q + per-campaign latency histogram, 1 s buckets | status, error; time only as a campaign distribution | 0.262 / 0.391 | 10 | 26 | 262 | 1,047 | when this message was sent or delivered |
| **r2.** q + receipt minute after send, UInt8 | status, error, delivery minute | **0.280** / 0.310 | 11 | 28 | 280 | 1,119 | send time beyond the campaign start, seconds |
| **k2.** outcome log, 1-min send and receipt, status+err | status, error, send minute, delivery minute | **0.306** / 0.290 | 12 | 31 | 306 | 1,222 | seconds, ms, receipt arrival, carrier ref |
| k1. outcome log, 1-s times | + seconds | 0.944 / 1.051 | 38 | 94 | 944 | 3,774 | ms, receipt arrival, carrier ref |
| s. audience snapshot numbers (per recipient, ÷ reuse N) | recipient, once per list | 2.23 ÷ N | 89 / N | 223 / N | 2,231 / N | 8,924 / N | (it *is* the recipient) |
| t. API/OTP row, number as UInt32 index into a per-tenant number dictionary (10 sends per distinct number) | tenant, time (ms), recipient, template, status+error, send and receipt delay (1 s) | **7.41** | 297 | 741 | 7,413 | 29,654 | text variables (a Verify OTP's code is never stored) |
| m. same API row with the number as UInt64 | same | 9.95 | 398 | 995 | 9,948 | 39,793 | same |
| m. API row + template variables | + text | 27.8 | 1,111 | 2,778 | 27,782 | 111,129 | — |

**Notes on t.** The number dictionary costs 3.46 B per distinct number, which is 0.35 B per send at
10 sends per number. A message's index costs 1.38 B (T64), against 4.26 B for the number itself.
The dataset had 99,834 distinct numbers across 1,000,000 sends and 50 tenants.

**Notes on p, o and r.** A plain status column with ZSTD(19) is smaller than roaring bitmaps,
0.110 against 0.283 B, because ZSTD already run-length codes a 90%-one-value column. The bitmaps
pay for random access to a set. In the 5-lakh shape the latency histograms cost almost nothing
(1,241 B per day at 1 s resolution, 754 B per minute). The dataset's receipts nearly all arrive
within a minute, so real long-tail receipts would add rows, still bounded by campaigns × statuses
× buckets.

**What each design can answer:**

| Question | p / o | q | r1 | r2 | k2 | k1 | j | t / m | g1 | g2 |
|---|---|---|---|---|---|---|---|---|---|---|
| Was message X delivered? | yes | yes | yes | yes | yes | yes | yes | yes | yes | yes |
| Why did it fail (our code + carrier err)? | no (class only) | yes | yes | yes | yes | yes | yes | yes | yes | ours only |
| When was it sent? | campaign start only | no | no | no | ±1 min | ±1 s | ms | ms | ms | ms (in the id) |
| When was it delivered? | no | no | distribution only | ±1 min after send | ±1 min | ±1 s | ms | ±1 s | ms | ±1 s |
| What text did it carry? | from snapshot + template | same | same | same | same | same | same | template only (+vars in m) | yes (vars) | template only |
| Who received it? | from snapshot | same | same | same | same | same | same | yes | yes | yes |
| What did it cost? | from rate card | same | same | same | same | same | same | from rate card | yes | yes |
| Carrier ref for an operator dispute | no | no | no | no | no | no | no (+2.3–8 B) | no | yes | no |

**Megabytes or gigabytes for a realistic mix.** Take 85% campaign traffic on **r2** (0.28 B), lists
reused 10× (0.22 B), and 15% API traffic on **t** (7.41 B):

0.85 × 0.50 + 0.15 × 7.41 ≈ **1.5 B/msg**

That is **60 MB/day at 4 crore, 150 MB at 10 crore, 1.5 GB at 100 crore and 6 GB at 400 crore**.
At 100 crore and above, API traffic to unique recipients is what keeps the total in gigabytes,
because its recipient numbers are information that exists nowhere else. "Megabytes at 100 crore"
is therefore true only for the campaign outcome stream, with audiences counted separately.

**DPDP and retention.**
- The phone number, the variables (names, amounts, account tails) and the text are personal
  data. DPDP Act 2023 s. 8(7) requires erasing them once their purpose is served, unless a law
  requires keeping them.
- The derive-don't-store designs *reduce* how many copies of personal data exist. Today the
  number is in `messages`, `message_refs` keys and `dlr_raw`, the text is in `rendered_text` and
  `dlr_raw`, and both may appear in logs. These designs keep one snapshot per campaign and
  nothing else.
- Erasing a recipient then means deleting one snapshot row (or the whole snapshot when its
  retention ends). The outcome rows can stay, because without the snapshot they identify no one.
- The 2-year record-keeping rules found so far bind operators (DoT and TRAI; see
  `../throughput-study/competitors.md` §4.4). Whether they reach an aggregator by contract is for
  a lawyer reading the Airtel and VIDEOCON agreements. If they do, the snapshot and outcome log
  together are the 2-year record, at about 0.5–2.5 B per message instead of 239.

## 8. Trade-offs: what each variant gives up

| Variant | Loses | Mitigation |
|---|---|---|
| a. ZSTD | Nothing. Higher levels insert more slowly: ZSTD(6) took about 1.7–2.8× the insert time of ZSTD(1) or ZSTD(3) in the copy steps. | Use ZSTD(1) |
| b. 64-bit time-ordered id | The global uniqueness of a UUID without coordination. Each sender node needs a unique 10-bit node id. Ids are guessable, which matters if they are exposed in the API. | Lease node ids from Postgres or Redis. Keep the public id opaque (encode or sign it) |
| b. UInt32 dictionary ids | Self-describing rows: every read joins Postgres or a ClickHouse dictionary. | A ClickHouse `DICTIONARY` over the Postgres tables |
| c. msisdn UInt64 | Leading `+`, formatting, and non-numeric addresses (email, RCS bot ids). | Store E.164 digits only. Other channels get their own column or table |
| d. no `dlr_raw` | The carrier's exact receipt bytes for a dispute. Anything not parsed is lost. | Parse every field we use (stat, err, done date). Keep raw receipts only for failures or a 7-day window, or in the cold archive |
| d. vars instead of text | The text is no longer readable without the template *version*. A changed template rewrites history. | Make template versions immutable, and point messages at a version id |
| e. no events table | Intermediate transitions (retries, reconciler expiry, fallback hops) and their individual times. | Write events only for non-routine transitions, or keep e′ (12 B) for 7–30 days |
| f3/f5 hashed ref key | The ref string in the lookup. With ~2×10⁹ live keys (50 h at 100 crore), a 64-bit hash gives n²/2⁶⁵ ≈ **0.1 colliding pairs per window** at 100 crore and ~1.9 at 400 crore. In RocksDB the second write overwrites the first, so that receipt is lost. | Where the ref fits 64 bits (all three formats here), key on (carrier, ref) itself: MergeTree `ORDER BY (carrier UInt8, ref UInt64)` is lossless and costs about the same as the hash (both are random 64-bit values, Delta-coded once sorted: ~6.6 B). In RocksDB use a UInt128 key, carrier << 64 \| ref (**estimate**: +1–2 B). Otherwise use a 128-bit hash |
| f6 derived ref | Works only on operators that echo our id. | Use it per carrier where available |
| g2 lean-min | Carrier ref, text, sender header, route, ms times, receipt arrival time, the carrier's err code. | g1 when disputes need them |
| h. Parquet archive | Query speed: the archive is scanned, not indexed. | ClickHouse `s3()` / `TO DISK 's3'` TTL moves, so queries still work |
| j–k outcome log | Everything that is not an outcome lives elsewhere and must be immutable. A mutable contact list breaks the rebuild. | Versioned snapshots and templates (§6 conditions) |
| o–r summaries | Per-message times (and errors, for p and o). | Pick the coarsest design whose questions still matter (§7) |
| t. number dictionary | One extra lookup per send, plus a per-tenant dictionary to manage and erase. | Keep the dictionary in the same ClickHouse, keyed (tenant, number) |

## 9. Insert and merge cost (baseline vs lean)

The same 1,000,000 messages were inserted from Native files in 100,000-row blocks. CPU is user
plus system time from `system.query_log`, over two runs.

| Table | Insert wall ms | Insert CPU s | Insert peak memory | OPTIMIZE FINAL CPU s | Written bytes |
|---|---:|---:|---:|---:|---:|
| baseline `messages` | 3,171 / 3,582 | 2.06 / 2.06 | 505 MiB | 1.17 / 1.18 | 148.5 MB |
| baseline `message_events` (2.98 M rows) | 2,958 / 1,379 | 0.51 / 0.54 | 43 MiB | 0.28 / 0.26 | 42.5 MB |
| **g1 lean `messages`** | 912 / 982 | **0.73 / 0.61** | 164 MiB | **0.54 / 0.47** | 39.4 MB |

**The lean schema is about 3.8× cheaper to insert** (0.67 against 2.57 CPU-s per 1,000,000
messages, counting the events it no longer writes) **and about 2.8× cheaper to merge**.
Compression does not slow inserts. Writing 4× fewer bytes more than pays for ZSTD.

## 10. Surprises

1. **Realistic data is 2.7× the earlier measurement** (239 against 88 B). Any capacity plan built
   on 88 B is off by that factor.
2. **ZSTD(1) beat ZSTD(3)**, and **Delta/DoubleDelta made timestamps bigger** under the
   (tenant, time) sort.
3. **Template + variables saves only 1–2 B over rendered text** with ZSTD on. The cost is in the
   variables, not the template.
4. **UUIDv7 does not fix the id cost while stored as a UUID** (14.8 B). Its random tail stays
   random. A 64-bit id with a sequence is needed (3.3 B).
5. **The 50-hour RocksDB ref table (48 B) costs more per message than the whole lean messages row
   with refs derived** (39 B). Its value of two UUIDs plus a DateTime64 barely compresses.
6. **Parquet zstd is not smaller than ClickHouse ZSTD(1)** for the lean schema (41.4 against
   39.3 B). An archive is cheaper because of the storage tier, not the format.
7. **A 1,000× denser day barely changes per-message size** (baseline −5%, lean −2%). What costs
   is per-message information: the number, variables and carrier ref. Timestamps and ids matter
   less.
8. **A plain UInt8 status column (ZSTD 19) is smaller than roaring bitmaps** (0.11 against
   0.28 B per message).
9. **The phone number is already within 7% of its information floor** as UInt64 T64 (4.26 against
   4.0 B). No codec will make a per-message record that keeps the number smaller than about
   4 B. Only storing it once, in an audience or dictionary, does.
10. The other session's load tests exhausted the Mac's ephemeral ports: about 30,000 sockets, so
    `127.0.0.1:8123` refused connections. They also recreated the ClickHouse volume twice. The lab
    runner falls back to `clickhouse-client` through `docker exec` into the running container.

## 11. Dataset generator (00_generate.sql)

```sql
-- Storage lab, step 0: a realistic one-day dataset of 1,000,000 SMS messages.
-- Runs only in database `lab`. Every draw is a hash of the message number, so
-- re-running gives the same data (except the message UUIDs, which are v4 random,
-- as in production).
--
-- Shape:
--   200 tenants, skewed (the largest sends ~9%, as real bulk traffic is).
--   85% campaign messages over 2,000 campaigns (each campaign sends in a 30-min
--   window), 15% API sends spread over the day.
--   500 templates in 10 kinds (OTP, shipped, delivered, debit, credit, EMI due,
--   promo, appointment) with per-message names, amounts, OTPs, order ids, links.
--   Random Indian mobiles: +91, first digit 6-9, then 9 random digits.
--   3 upstream carriers with different reference formats (20-digit decimal,
--   16-hex, 16-digit decimal), all random.
--   Status: 90% delivered, 6% undelivered, 2% expired, 1% rejected, 1% failed.
--   Real SMPP deliver_sm receipts in dlr_raw, with the first 20 chars of text.

CREATE DATABASE IF NOT EXISTS lab;

DROP TABLE IF EXISTS lab.src;

CREATE TABLE lab.src
(
    n UInt32, tenant_idx UInt16, campaign_idx Int32, template_idx UInt16, kind UInt8, carrier_idx UInt8,
    tenant_id UUID, id UUID, campaign_id Nullable(UUID), template_id Nullable(UUID),
    sender_header String, msisdn String, status String,
    delivered_channel Nullable(String), error_code Nullable(String), error_class Nullable(String),
    segments UInt8, cost_minor Int64, route_id Nullable(String), carrier String, carrier_ref Nullable(String),
    created_at DateTime64(3), sent_at Nullable(DateTime64(3)), delivered_at Nullable(DateTime64(3)),
    final_at DateTime64(3), updated_at DateTime64(3), version UInt64,
    sent_by_kind String, sent_by_id Nullable(UUID),
    rendered_text Nullable(String), tvars Array(String), otp Bool,
    dlr_stat Nullable(String), dlr_err Nullable(String),
    dlr_submitted_at Nullable(DateTime64(3)), dlr_done_at Nullable(DateTime64(3)),
    dlr_received_at Nullable(DateTime64(3)), dlr_raw Nullable(String)
)
ENGINE = MergeTree ORDER BY n;

INSERT INTO lab.src
SELECT
    n, tenant_idx, campaign_idx, template_idx, kind, carrier_idx,
    tenant_id, id, campaign_id, template_id,
    sender_header, msisdn, status,
    if(status = 'delivered', 'SMS', NULL) AS delivered_channel,
    err.1 AS error_code, err.2 AS error_class,
    segments, cost_minor, route_id, carrier, carrier_ref,
    created_at, sent_at, delivered_at, final_at,
    coalesce(dlr_received_at, final_at) AS updated_at,
    if(status IN ('rejected', 'failed'), 2, 3) AS version,
    sent_by_kind, sent_by_id,
    if(otp, NULL, text) AS rendered_text, tvars, otp,
    dlr_stat, dlr_err, dlr_submitted_at, dlr_done_at, dlr_received_at,
    if(dlr_stat IS NULL, NULL,
       concat('id:', carrier_ref, ' sub:001 dlvrd:', if(status = 'delivered', '001', '000'),
              ' submit date:', formatDateTime(sent_at, '%y%m%d%H%i'),
              ' done date:', formatDateTime(dlr_done_at, '%y%m%d%H%i'),
              ' stat:', dlr_stat, ' err:', dlr_err,
              ' text:', if(otp, '', substring(text, 1, 20)))) AS dlr_raw
FROM
(
    SELECT *,
        multiIf(status = 'undelivered',
                    [('DND', 'blocked'), ('ABSENT_SUBSCRIBER', 'unreachable'), ('HANDSET_ERROR', 'unreachable'),
                     ('INVALID_NUMBER', 'invalid'), ('NETWORK_ERROR', 'carrier')][1 + cityHash64(40, n) % 5],
                status = 'expired', ('EXPIRED', 'expired'),
                status = 'rejected', [('DLT_TEMPLATE_MISMATCH', 'rejected'), ('SPAM_FILTERED', 'rejected')][1 + cityHash64(41, n) % 2],
                status = 'failed', ('SUBMIT_FAILED', 'carrier'),
                (NULL, NULL)) AS err,
        if(otp OR lengthUTF8(text) <= 160, 1, 2) AS segments,
        if(status IN ('rejected', 'failed'), 0, segments * (10 + tenant_idx % 15)) AS cost_minor,
        multiIf(status = 'delivered', 'DELIVRD', status = 'undelivered', 'UNDELIV', status = 'expired', 'EXPIRED', NULL) AS dlr_stat,
        multiIf(status = 'delivered', '000',
                status = 'undelivered', ['001', '00B', '00C', '0FE', '069', '0B1'][1 + cityHash64(42, n) % 6],
                status = 'expired', '0FE', NULL) AS dlr_err,
        if(dlr_stat IS NULL, NULL, toDateTime64(toStartOfMinute(sent_at), 3)) AS dlr_submitted_at,
        if(dlr_stat IS NULL, NULL, toDateTime64(toStartOfMinute(final_at), 3)) AS dlr_done_at,
        if(dlr_stat IS NULL, NULL, final_at + toIntervalMillisecond(200 + cityHash64(43, n) % 3000)) AS dlr_received_at,
        if(status = 'delivered', final_at, NULL) AS delivered_at
    FROM
    (
        SELECT *,
            -- the message text, rendered from its template and variables
            multiIf(
              kind < 3, concat(v_otp, [' is your OTP to log in to ', ' is the verification code for your ', ' is your one-time password for '][1 + template_idx % 3],
                               brand, '. Valid for 10 minutes. Do not share it with anyone. -', brand),
              kind = 3, concat(greet, ' ', v_name, ', your order ', v_order, ' has been shipped and will be delivered by ', v_date,
                               '. Track: https://', dom, '/t/', v_code),
              kind = 4, concat(greet, ' ', v_name, ', your order ', v_order, ' worth Rs.', v_amt,
                               ' has been delivered. Rate your experience: https://', dom, '/r/', v_code),
              kind = 5, concat('Rs.', v_amt, ' debited from A/c XX', v_acct, ' on ', v_date, ' to VPA ', lower(v_name), v_acct, '@ybl. Avl Bal Rs.', v_bal,
                               '. Not you? Call 1800', v_tail7, ' -', brand),
              kind = 6, concat('Rs.', v_amt, ' credited to your A/c XX', v_acct, ' on ', v_date, ' by NEFT ref ', v_ref12, '. Avl Bal Rs.', v_bal, ' -', brand),
              kind = 7, concat(greet, ' ', v_name, ', your EMI of Rs.', v_amt, ' for loan ', v_order, ' is due on ', v_date,
                               '. Pay now: https://', dom, '/p/', v_code, ' to avoid late charges. -', brand),
              kind = 8, concat(greet, ' ', v_name, '! Flat ', v_pct, '% off on your next order with code ', upper(v_code), '. Valid till ', v_date,
                               '. Shop now: https://', dom, '/s/', v_code, ' T&C apply. -', brand),
                        concat(greet, ' ', v_name, ', your appointment with Dr. ', v_name2, ' is confirmed for ', v_date, ' at ', v_time,
                               '. Booking ID ', v_order, '. -', brand)) AS text,
            multiIf(kind < 3, [v_otp],
                    kind IN (3, 4), [v_name, v_order, v_date, v_amt, v_code],
                    kind IN (5, 6), [v_amt, v_acct, v_date, v_bal, v_ref12, v_tail7],
                    kind IN (7, 8), [v_name, v_amt, v_order, v_date, v_code, v_pct],
                    [v_name, v_name2, v_date, v_time, v_order]) AS tvars
        FROM
        (
            SELECT *,
                ['Aarav','Aditi','Akash','Ananya','Arjun','Asha','Deepak','Divya','Farhan','Gaurav','Ishaan','Kavya','Kiran','Lakshmi','Manish',
                 'Meera','Mohit','Neha','Nikhil','Pooja','Pradeep','Priya','Rahul','Rajesh','Ravi','Riya','Rohan','Sachin','Sana','Sandeep',
                 'Sanjay','Shreya','Simran','Sneha','Suresh','Tanvi','Varun','Vikram','Vivek','Zoya','Mohammed','Fatima','Imran','Ayesha',
                 'Harpreet','Gurpreet','Venkatesh','Srinivas','Anitha','Ramesh','Sunita','Geeta','Arun','Bhavna','Chetan','Dinesh','Esha',
                 'Hemant','Jyoti','Kunal'] AS names,
                ['HDFCBK','ICICIB','FLPKRT','SWIGGY','ZOMATO','MYNTRA','PAYTMB','PHONPE','OLACAB','BIGBSK','NYKAAF','MEESHO','AJIOIN','CROMAR',
                 'TATANU','BAJAJF','AXISBK','SBICRD','KOTAKB','INDIGO','IRCTCS','MMTRIP','LNSKRT','URBNCO','BLINKT','ZEPTON','PLCYBZ','GROWWI',
                 'ZERODH','CREDCL','DREAMX','APOLLO','PRACTO','ONEMGH','PHRMSY','DCTHLN','JIOMRT','AIRTLP','VIMOBL','BSNLIN'] AS brands,
                brands[1 + tenant_idx % 40] AS brand,
                concat(lower(brand), '.in') AS dom,
                ['Dear', 'Hi', 'Hello'][1 + intDiv(template_idx, 10) % 3] AS greet,
                names[1 + cityHash64(50, n) % 60] AS v_name,
                names[1 + cityHash64(51, n) % 60] AS v_name2,
                leftPad(toString(cityHash64(52, n) % 1000000), 6, '0') AS v_otp,
                concat(['OD', 'ORD', 'LN', 'BK'][1 + template_idx % 4], toString(100000000000 + cityHash64(53, n) % 900000000000)) AS v_order,
                formatDateTime(created_at + toIntervalDay(cityHash64(54, n) % 5), '%d-%b-%y') AS v_date,
                concat(toString(1 + cityHash64(55, n) % 12), ':', ['00', '15', '30', '45'][1 + cityHash64(56, n) % 4], ' ', ['AM', 'PM'][1 + cityHash64(57, n) % 2]) AS v_time,
                toString(round((cityHash64(58, n) % 9999900 + 100) / 100, 2)) AS v_amt,
                toString(round((cityHash64(59, n) % 99999900 + 100) / 100, 2)) AS v_bal,
                leftPad(toString(cityHash64(60, n) % 10000), 4, '0') AS v_acct,
                toString(100000000000 + cityHash64(61, n) % 900000000000) AS v_ref12,
                toString(1000000 + cityHash64(62, n) % 9000000) AS v_tail7,
                toString(10 + 5 * (cityHash64(63, n) % 9)) AS v_pct,
                substring(replaceRegexpAll(base64Encode(reinterpretAsString(cityHash64(64, n))), '[^A-Za-z0-9]', ''), 1, 7) AS v_code
            FROM
            (
                SELECT *,
                    reinterpretAsUUID(concat(reinterpretAsString(cityHash64('tenant', tenant_idx)), reinterpretAsString(cityHash64('tenant2', tenant_idx)))) AS tenant_id,
                    generateUUIDv4(n) AS id,
                    if(campaign_idx < 0, NULL, reinterpretAsUUID(concat(reinterpretAsString(cityHash64('camp', campaign_idx)), reinterpretAsString(cityHash64('camp2', campaign_idx))))) AS campaign_id,
                    reinterpretAsUUID(concat(reinterpretAsString(cityHash64('tpl', template_idx)), reinterpretAsString(cityHash64('tpl2', template_idx)))) AS template_id,
                    -- one or two sender headers per tenant, 6 letters
                    arrayStringConcat(arrayMap(i -> char(65 + cityHash64('hdr', tenant_idx, cityHash64(70, n) % (1 + tenant_idx % 2), i) % 26), range(6))) AS sender_header,
                    concat('+91', toString(6 + cityHash64(71, n) % 4), leftPad(toString(cityHash64(72, n) % 1000000000), 9, '0')) AS msisdn,
                    multiIf(s < 900, 'delivered', s < 960, 'undelivered', s < 980, 'expired', s < 990, 'rejected', 'failed') AS status,
                    ['AIRTEL', 'VIDEOCON', 'JIO'][carrier_idx + 1] AS carrier,
                    if(status IN ('rejected', 'failed'), NULL,
                       toString(reinterpretAsUUID(concat(reinterpretAsString(cityHash64('route', carrier_idx, n % 2)), reinterpretAsString(cityHash64('route2', carrier_idx, n % 2)))))) AS route_id,
                    if(status IN ('rejected', 'failed'), NULL,
                       multiIf(carrier_idx = 0, toString(cityHash64(73, n)),
                               carrier_idx = 1, lower(hex(cityHash64(74, n))),
                               toString(1000000000000000 + cityHash64(75, n) % 9000000000000000))) AS carrier_ref,
                    toDateTime64('2026-12-19 00:00:00', 3) + toIntervalMillisecond(created_ms) AS created_at,
                    if(status IN ('rejected', 'failed'), NULL, created_at + toIntervalMillisecond(30 + cityHash64(76, n) % 400)) AS sent_at,
                    -- delivery receipt latency: exponential, mean ~4 s; expiry at 48 h
                    multiIf(status IN ('rejected', 'failed'), created_at + toIntervalMillisecond(5 + cityHash64(77, n) % 50),
                            status = 'expired', created_at + toIntervalHour(48),
                            sent_at + toIntervalMillisecond(800 + toUInt64(-log((cityHash64(78, n) % 1000000 + 1) / 1000001) * 4000))) AS final_at,
                    if(campaign_idx < 0, 'api_key', '') AS sent_by_kind,
                    if(campaign_idx < 0, reinterpretAsUUID(concat(reinterpretAsString(cityHash64('key', tenant_idx)), reinterpretAsString(cityHash64('key2', tenant_idx)))), NULL) AS sent_by_id,
                    campaign_idx < 0 AND kind < 3 AND cityHash64(79, n) % 2 = 0 AS otp
                FROM
                (
                    SELECT *,
                        if(cityHash64(2, n) % 100 < 85, toInt32(tenant_idx * 10 + cityHash64(3, n) % 10), -1) AS campaign_idx,
                        toUInt16(if(campaign_idx >= 0, cityHash64(5, campaign_idx) % 500, cityHash64(6, tenant_idx, cityHash64(7, n) % 3) % 500)) AS template_idx,
                        toUInt8(template_idx % 10) AS kind,
                        toUInt8(multiIf(cityHash64(4, n) % 100 < 50, 0, cityHash64(4, n) % 100 < 85, 1, 2)) AS carrier_idx,
                        cityHash64(9, n) % 1000 AS s,
                        if(campaign_idx >= 0,
                           (cityHash64(10, campaign_idx) % 86400000 + cityHash64(11, n) % 1800000) % 86400000,
                           cityHash64(12, n) % 86400000) AS created_ms
                    FROM
                    (
                        SELECT toUInt32(number) AS n,
                               toUInt16(least(199, floor(200 * pow(cityHash64(1, number) / 18446744073709551615.0, 2.2)))) AS tenant_idx
                        FROM numbers(1000000)
                    )
                )
            )
        )
    )
);

SELECT count(), uniqExact(tenant_idx), uniqExact(campaign_idx), uniqExact(template_idx), uniqExact(msisdn),
       round(avg(lengthUTF8(rendered_text)), 1) AS avg_text, round(avg(length(dlr_raw)), 1) AS avg_dlr,
       countIf(status = 'delivered') / count() AS delivered, countIf(otp) / count() AS otp_share,
       round(avg(segments), 3) AS seg
FROM lab.src FORMAT Vertical;
```

## 12. Files

All under `documentation/architecture-study/storage-lab/`:

| File | What |
|---|---|
| `00_generate.sql` | the 1,000,000-message dataset |
| `01_baseline.sql` | the production DDL, loaded |
| `gen_02a_codecs.py`, `02a_codecs.sql` | variant a: generator and the SQL it writes |
| `02b_columns.sql` | column lab (b, c, d) and the 64-bit ids |
| `03_lean.sql` | e′, f2–f5, g1, g2, i |
| `04_parquet.sh` | h |
| `05_insert_cost.sh` | insert and merge cost |
| `06_dense.sql` | density check |
| `07_floor.sql` | j, k, l, m, n |
| `08_megabytes.sql` | o, p, q, r, t |
| `run.py` | statement runner (HTTP, falling back to docker exec) |
| `measure.sh` | snapshots `system.parts`, `system.columns` and RocksDB sizes |
| `all.sh` | runs everything in order |
| `project.py`, `megabytes.py` | turn `results/*.tsv` into the tables above |
| `results/` | raw measurements: `parts.tsv`, `columns.tsv`, `rocksdb.tsv`, `parquet.tsv`, `insert_cost.tsv` |
