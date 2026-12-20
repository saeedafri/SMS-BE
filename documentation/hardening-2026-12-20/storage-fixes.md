# Storage fixes: what happened to storage, and what branch `fix/storage` changes

20 Dec 2026. Branch `fix/storage` (worktree `SMS-BE/.worktrees/storage`, based on
`integration/hardening`, not pushed). Every byte figure comes from
`documentation/architecture-study/storage-lab.md` ("the lab"). The lab used 1,000,000 realistic
messages on ClickHouse 24.8 with the exact production DDL. A figure marked **estimate** was
derived from the lab's numbers and not measured. Bytes are decimal: 1 GB = 10^9 B. "B/msg" means
bytes per message on disk.

## 1. What happened to storage

The first figure, 88 B/msg (throughput-study REPORT §5), was measured on sequential phone numbers
and one fixed text. Realistic traffic costs **239 B/msg**, 2.7 times more. The realistic traffic
had random numbers, personalised texts, real carrier refs and real SMPP receipts.

| Table | B/msg | Where it goes (LZ4, B/msg) |
|---|---:|---|
| `messages` (1 row after merges) | 148.3 | dlr_raw 34.1, rendered_text 29.4, carrier_ref 18.3, id 16.1, msisdn 10.3, 6 timestamps 5.0–5.4 each, route_id 3.3, bloom index 1.2 |
| `message_events` (2.98 rows) | 42.3 | message_id 19.5, occurred_at 14.9, campaign_id 5.3, error_code 1.1 |
| `message_refs` (EmbeddedRocksDB, 50 h) | 48.3 | string key `CARRIER:ref`, 2 UUIDs, DateTime64 |
| **Total** | **238.9** | about 750 B uncompressed |

At 100 crore a day that is 239 GB written per day and 58 TB held over a year. At 230 crore (India's
volume) it is about 550 GB a day, and at 400 crore 956 GB.

**Why it is that large:**

1. **Random UUIDs in five places.** `messages.id`, `message_events.message_id`,
   `message_events.campaign_id`, `message_refs.message_id` and `message_refs.tenant_id`. A random
   UUID v4 is 16 bytes of entropy, and no codec can shrink it (16.07 B with LZ4, 16.00 B with
   ZSTD). A 64-bit time-ordered id costs 3.3 B (lab §3.2).
2. **Three row versions and three event rows per message.** `messages` is a ReplacingMergeTree.
   The queued, accepted and settled versions are all written, and they stay on disk until a merge
   collapses them. Each transition also writes an event row, so `message_events` holds 2.98 rows
   per message. Most of those rows repeat times and states the `messages` row already has (lab
   §3.5).
3. **Duplicated text.** `dlr_raw` is the carrier's receipt string. Every field in a standard
   receipt (ref, submit and done minute, stat, err, the first 20 characters of the text) already
   sits in another column: 34.1 B with LZ4, 19.9 B with ZSTD (lab §3.4). `rendered_text` is the
   template plus its variables, 29.4 B with LZ4.
4. **RocksDB string keys.** The receipt lookup key is the text `CARRIER:ref`. Its value is two
   UUIDs and a DateTime64, 40 raw bytes that RocksDB's block compression barely shrinks, so it
   costs 48 B (lab §3.6).
5. **LZ4 everywhere.** No column had a codec. ZSTD(1) alone saves 31% (lab §3.1).

Two correctness bugs also cost storage and accuracy:

- A **retried flush wrote rows twice.** Events and rollups were double-counted, and the extra
  message versions waited for a merge (code-fixes.md item 2).
- **Retention used row DELETE mutations.** These were hourly lightweight deletes across the
  table. From 13 May 2027 they would also delete per-message records the law requires keeping
  for a year (compliance.md §1.1).

## 2. The fixes (one commit each)

| Commit | Fix | Expected effect |
|---|---|---|
| `ebba974` | **No duplicates on retry** | correctness; no duplicate rows |
| `273b46a` | **ZSTD(1) on every column** | 239 → 165 B/msg (−31%, measured) |
| `dfa12be` | **Group-commit flushes** (coordinator's item) | fewer, larger inserts; throughput |
| `25aaf05` | **A standard receipt is stored as `''`** | −19.9 B/msg (ZSTD) on SMS whose receipts match |
| `8e2b51d` | **Retention per law** | record kept ≥ 365 days; no row DELETE once the floor is in force |
| `5f45d1a` | env example for the new variables | — |

### 2.1 No duplicates on retry (`ebba974`, migration 014)

- `internal/store/message_writer.go` builds the flush **once** (`flushBatch`). Every retry sends
  the same blocks. A table that already took its rows is **skipped** on the retry, so only what
  failed is resent.
- `internal/store/dedup.go` gives each table's insert an `insert_deduplication_token` derived from
  its rows:
  - **Messages:** id, version, status, times, ref, error, cost.
  - **Events:** message, transition, time, code, detail.
  - **Rollups:** the flush's message and event tokens plus the rollup rows. The rollup token cannot
    be built from its sums alone: two flushes in the same hour can carry identical rollup rows,
    and the second one is genuine.
- These inserts run with `async_insert=0`. An asynchronous insert into a non-replicated MergeTree
  is never deduplicated, because `async_insert_deduplicate` applies to Replicated tables only.
  Without this setting, the connection-wide `async_insert=1` from `store.OpenClickHouse` would
  silently cancel the token. The writer already sends one large insert per table, so it gives up
  nothing, and it no longer waits out the 10 ms `async_insert_busy_timeout_ms`.
- **Migration 014** sets `non_replicated_deduplication_window = 10000` on `messages`,
  `message_events` and `message_rollup_hourly`. At about 40 flushes a second that covers about
  250 s, longer than the worst retry sequence (about 247 s).
- **`campaign_counts` gets no window on purpose.** The default
  `deduplicate_blocks_in_dependent_materialized_views = 0` means the materialised view is not fed
  again when its source block is dropped as a duplicate. A window on `campaign_counts` itself would
  deduplicate by content and drop genuine identical deltas.
- **Caveat.** If the events insert commits and the view's insert then fails, the retry drops the
  source block and the view never receives it. That case is rare (a local view on the same
  server). It undercounts rather than double-counts. Section 4 has a check for it.
- **Caveat for hand-written inserts.** With a window set, a *synchronous* insert without a token
  into these three tables is deduplicated by a hash of its data. The comment in migration 014 says
  so.

### 2.2 ZSTD(1) on every column (`273b46a`, migration 015)

- **What changes.** A codec-only `MODIFY COLUMN ... CODEC(ZSTD(1))` covers every column of
  `messages`, `message_events`, `server_log` (except `attrs`, which is already ZSTD(3)) and
  `email_events`. A codec-only ALTER changes metadata only: it is instant, idempotent, and allowed
  on sort-key columns because no type changes.
- **Measured** (lab §3): `messages` drops from 148.3 to 88.7 B and `message_events` from 42.3 to
  27.5 B. Total: **239 → 165 B/msg**.
  - ZSTD(3) came out larger (91.0 B).
  - ZSTD(6) saved 2 B more at 1.7–2.8× the insert time.
  - Delta and DoubleDelta made the timestamps larger.
  - Insert CPU did not rise (lab §9).
- **Existing parts** keep LZ4 until a merge rewrites them. The migration's header documents an
  optional per-partition `OPTIMIZE TABLE ... PARTITION '<day>' FINAL` for operators to run
  off-peak, one day at a time. Deploy never runs it.
- **Guard test.** `internal/store/clickhouse_migrations_test.go` fails when a later migration adds
  a column to these tables without the codec. It also checks that every ClickHouse statement can
  be re-run (IF NOT EXISTS / IF EXISTS).

### 2.3 Group-commit flushes (`dfa12be`, coordinator request)

- **Measured before the change** on the integration build (2 vCPU, fake SMSC at 30 ms): 10
  campaigns × 1 lakh reached 17,773 msg/s. With a 10 ms timer, the same build reached 21,144
  msg/s. With `maxRows = 1,000`, every campaign page (500 messages plus events) triggered its own
  small insert.
- **New policy.** One flush runs at a time. It starts the moment rows are waiting and no flush is
  running. Everything that arrives meanwhile joins the next flush, capped at **50,000 rows**
  (messages plus events), so a backlog never becomes one giant insert.
- **Unchanged guarantees:**
  - `Write` returns only after its rows are written.
  - Flushes stay in order, and refs land after their rows.
  - Tokens stay per table per flush.
  - At shutdown, the writer still writes what is waiting, including `WriteLater` rows.
- An optional linger is kept (`NewMessageWriter(conn, linger, maxRows)`). Production passes 0.
- **Tests without a DB:** `internal/store/message_writer_policy_internal_test.go` checks the
  immediate first flush, gathering during a flush, the cap, that no waiter is answered early, the
  linger, and the stop.
- **Not yet measured.** The main session should re-run the 10 × 1 lakh load test.

### 2.4 A standard receipt is stored as `''` (`25aaf05`)

- **Storage rule.** `connector.CompactReceipt` stores `''` when `connector.ReceiptLine` rebuilds
  the receipt **byte for byte** from columns the row already has: `id:<carrier_ref> sub:001
  dlvrd:<001|000> submit date:<IST> done date:<IST> stat:<dlr_stat> err:<dlr_err> text:<first 20
  characters of rendered_text>`.
  - Dates are written to the minute. They are written to the second when either date has seconds.
  - Any other shape is stored **verbatim**: a lower-case stat, an extra vendor field, a
    re-encoded text, `sub:002`, or 12-digit dates that happen to land on :00.
  - `NULL` still means there was no receipt (a webhook channel).
  - So nothing is lost. This is stricter than "drop it when it parsed": a test checks that the
    round trip returns the exact bytes for 12 shapes.
- **Reader.** The operator console's `dlr.raw` (`internal/api/operator_sends.go`, `receiptRaw`)
  expands the stored value, so its JSON shape and content are unchanged. The failures view uses
  `rendered_text`, not `dlr_raw`, and is unaffected. One-time-code receipts are blanked before the
  comparison, as before.
- **Expected saving:** about 19.9 B/msg with ZSTD (34.1 B with LZ4) on settled SMS whose carrier
  sends the standard format. That is the lab's figure. The real share depends on each carrier's
  format, so measure it with check 4 in section 4.
  - With ZSTD and this fix together: **messages ≈ 68.8 B, total ≈ 145 B/msg** (**estimate**:
    165 − 19.9).
  - At 100 crore that is about 145 GB a day instead of 239, about 333 GB at 230 crore, and about
    578 GB at 400 crore (**estimates**).

### 2.5 Retention per law (`8e2b51d`, migration 016)

- **Before.** `EnforceMessageRetention` deleted every tenant's whole rows at 30, 90, 180 or 365
  days. It used hourly lightweight `DELETE` mutations over the table.
- **Now.** `store.PlanRetention(now, tenantDays, floor)` splits the work in two.
  - **The per-message record** (recipient, time, sender, template, outcome, cost: the whole row
    less its text) is kept `max(tenant setting, legal floor)` days.
  - **The content** (`rendered_text`, and the text a receipt echoes after `text:`) is erased at
    the tenant's own setting.
- **The legal floor** comes from `MESSAGE_LOG_LEGAL_MIN_DAYS` (default **365**, 0 for none, at
  most 365) from `MESSAGE_LOG_LEGAL_MIN_FROM` (default **2027-05-13**). A value above 365 stops the
  process, because the table's 365-day TTL would erase rows before the floor promises.
- **From the floor date, no row DELETE runs.** Every row lives 365 days. Migration 016 sets
  `ttl_only_drop_parts = 1` on `messages` and `message_events`, so the TTL drops whole day-parts at
  most a day after the 365th instead of rewriting them (code-fixes.md item 15). That is the erasure
  after the minimum.
- **Before the floor date,** a setting below 365 still deletes whole rows, as before. The existing
  test `TestEachTenantsMessageLogIsHeldToTheRetentionItChose` is unchanged.
- **Content erasure** (`store.EraseMessageContentBefore`) is a two-column `ALTER TABLE messages
  UPDATE`: ClickHouse 24.8 has no lightweight UPDATE. It is:
  - counted first and issued only when text is left;
  - waited for (`mutations_sync = 1`), so an hourly cycle never queues a copy behind a running one;
  - after the first run, a touch on about one day of rows per cycle.
  - It sets `rendered_text` to NULL and blanks the verbatim receipt's text the way
    `BlankReceiptText` does. A `''` receipt then rebuilds with an empty `text:`.
  - Section 5 describes how crypto-shredding removes even this mutation.
- **Storage effect.** For a 30- or 90-day tenant, the floor *raises* what is held, because the
  record stays a year. The erased text takes back about 18 B/msg (rendered_text with ZSTD, lab
  §3.4) once a row passes the tenant's setting. This is a legal requirement, not a choice.
  `message_events` keeps its 90-day TTL: the outcome the law asks for is on the `messages` row.

## 3. Compliance mapping

| Rule | Requirement | Where it is met now |
|---|---|---|
| DPDP Rules 2025 r.8(3) (from 13 May 2027) | Personal data, traffic data and processing logs kept ≥ 1 year from processing, then erased | Legal floor: rows kept `max(setting, 365)` days. TTL 365 with `ttl_only_drop_parts` erases them (migration 016). Configurable date and days. |
| DPDP Act s.8(7), r.8(1)–(2) | Erase once the purpose is served; minimise | Content erased at the tenant's setting. `dlr_raw` no longer stores a second copy of the text and number-linked ref. Erasure blanks the receipt text too. |
| DPDP r.6(1)(a) | Safeguards | OTPs never stored: `rendered_text` is NULL for Verify codes, receipt `text:` is blanked, and the rebuilt receipt for an OTP has an empty text. |
| DPDP r.6(1)(c),(e) and CERT-In Directions 2022 dir. (iv) | Access logs for 1 year; ICT logs for 180 days, kept in India | `server_log` 365 days (013, unchanged), now ZSTD. **Open:** confirm the Hostinger server is in India, or keep an India copy (compliance.md §1.3). |
| CGST Act s.35/36, Rules 56–58 | Invoices and accounts for 72 months after the annual return | Invoices and the ledger live in Postgres (`wallet_ledger`, `invoices`) and are untouched. The permanent `message_rollup_hourly` is never deleted, and the dedup fix stops it over-counting usage and cost after a ClickHouse blip. |
| TRAI / DoT records (operators) | 2-year records bind operators; reach to aggregators is contractual | Not changed. A lawyer should read the operator agreements (compliance.md §6). |

## 4. What the main session should run (one at a time, on `fix/storage`)

**Migrations first:** `make clickhouse-migrate` (applies 014–016 to `sms_test`), then the same for
`sms` on the server as part of deploy. All three are idempotent.

**Integration tests.** These skip without `TEST_*` URLs:

```bash
make test RUN='TestARetriedFlushIsStoredOnceAndADifferentOneIsNot|TestAWriterFinishesWritesNobodyWaitsForBeforeStopping|TestARowIsQueryableAsSoonAsTheInsertReturns|TestTheLegalFloorKeepsEveryRecordAYearAndErasesOnlyTheContent|TestEachTenantsMessageLogIsHeldToTheRetentionItChose|TestOperatorSeesTheTextSentAndTheCarriersReceipt'
make test            # then the full suite
```

- `TestARetriedFlushIsStoredOnceAndADifferentOneIsNot` (`internal/store`) flushes, resends the
  same flush as if the reply was lost, then checks `messages` (no FINAL), `message_events`,
  `message_rollup_hourly` and `campaign_counts` each count 1. A second flush with identical rollup
  rows must count 2.
- `TestTheLegalFloorKeepsEveryRecordAYearAndErasesOnlyTheContent` (`internal/api`) uses a 30-day
  tenant with the floor in force. Rows aged 10 and 40 days all survive. The 40-day rows lose
  `rendered_text`; their verbatim receipt ends `text:`, and a `''` receipt stays `''`. A second
  cycle issues no mutation.
- **Load test.** Re-run 10 campaigns × 1 lakh against the 17,773 msg/s (current) and 21,144 msg/s
  (10 ms timer) figures for group commit.

**ClickHouse checks** (database `sms` or `sms_test`):

```sql
-- 1. Settings from 014 and 016 are on.
SELECT name, extract(engine_full, 'SETTINGS .*') FROM system.tables
WHERE database = currentDatabase() AND name IN ('messages','message_events','message_rollup_hourly');

-- 2. No column left on LZ4 (expect no rows; server_log.attrs shows ZSTD(3)).
SELECT table, name, compression_codec FROM system.columns
WHERE database = currentDatabase()
  AND table IN ('messages','message_events','server_log','email_events')
  AND compression_codec NOT LIKE '%ZSTD%';

-- 3. Bytes per message by column (compare with the lab's §2 and §3.1 tables).
SELECT name, round(data_compressed_bytes / (SELECT sum(rows) FROM system.parts
         WHERE database = currentDatabase() AND table = 'messages' AND active), 2) AS b_per_row
FROM system.columns WHERE database = currentDatabase() AND table = 'messages'
ORDER BY data_compressed_bytes DESC LIMIT 15;

-- 4. How many receipts are rebuilt rather than stored (fix 2.4's real saving).
SELECT carrier, countIf(dlr_raw = '') AS rebuilt, countIf(dlr_raw != '') AS verbatim
FROM messages FINAL WHERE created_at > now() - INTERVAL 1 DAY AND dlr_stat IS NOT NULL
GROUP BY carrier;
-- A carrier with many verbatim rows: SELECT dlr_raw ... LIMIT 5 to see its format.

-- 5. Retries actually deduplicated.
SELECT sum(ProfileEvents['DuplicatedInsertedBlocks']) FROM system.query_log
WHERE event_date = today() AND query_kind = 'Insert';

-- 6. Content-erasure mutations finish and do not pile up.
SELECT create_time, is_done, parts_to_do, latest_fail_reason, substring(command, 1, 60)
FROM system.mutations WHERE database = currentDatabase() AND table = 'messages'
ORDER BY create_time DESC LIMIT 10;

-- 7. Campaign counts agree with the messages (catches the MV caveat in 2.1).
SELECT c.campaign_id, c.status, c.n, m.n FROM
  (SELECT campaign_id, status, sum(delta) AS n FROM campaign_counts GROUP BY campaign_id, status) c
  FULL JOIN
  (SELECT assumeNotNull(campaign_id) AS campaign_id, status, toInt64(count()) AS n FROM messages FINAL
   WHERE campaign_id IS NOT NULL GROUP BY campaign_id, status) m USING (campaign_id, status)
WHERE c.n != m.n LIMIT 20;
```

## 5. What remains: the derive-don't-store phase

These fixes bring the row from 239 to about 145 B/msg (**estimate**). They do not reach megabytes
a day. Two things decide that: how many bytes of information each message carries, and how many
copies of it are stored. The next phase is in `ARCHITECTURE-PLAN.md`,
`compact-outcome-store.md` and storage-lab §4–7.

1. **Deterministic identity.**
   - A message becomes `(send, seq)`: a campaign plus its position in the frozen audience, or a
     tenant's API stream plus a daily counter. Where an id must stand alone, use a 64-bit
     time-ordered id instead of UUID v4.
   - This removes about 12–16 B per UUID column.
   - It also makes every write naturally idempotent: the dedup tokens above become row keys.
2. **Frozen snapshots.** Freeze the audience snapshot (numbers and variables), the template
   *version*, the sender, the rate card and the route plan at launch. Then:
   - Recipient, text and cost are rebuilt rather than stored per message.
   - The per-message outcome costs **0.189 B/msg**, measured: **189 MB/day at 100 crore, 435 MB at
     230 crore, 757 MB at 400 crore** (compact-outcome-store.md).
   - API and OTP traffic to new numbers still costs about 7.4 B/msg, because the number exists
     nowhere else (lab §7).
3. **Receipt lookup.**
   - Key `message_refs` on `(carrier UInt8, ref UInt64)` with a `UInt64` message id: 13–15 B
     against 48 B (lab §3.6, f3/f5).
   - A 64-bit hash key collides about 0.1 times per 50 h window at 100 crore, so prefer the
     lossless pair.
4. **Events folded or lean.** Drop the routine three events per message (−27.5 B with ZSTD), or
   keep a lean transition log at 12.3 B for non-routine paths (lab §3.5).
5. **Crypto-shredding.**
   - Encrypt content (variables, and any rendered text still kept) under a per-tenant key, and a
     per-period key within it.
   - Erasing at the tenant's setting is then a key deletion, with no ClickHouse mutation at all.
     That replaces the two-column UPDATE in 2.5.
   - Open question for counsel: is a reversibly encrypted number "retained" under r.8(3)
     (compliance.md §6)?
6. **Hot/cold tiers.** Keep 30 days hot and the rest of the year on an S3 disk via TTL moves. Hot
   disk goes from about 58 TB to 3–14 TB at 100 crore (REPORT §5.4, **estimate**).
7. **MV deduplication.** Once `TestARetriedFlushIsStoredOnceAndADifferentOneIsNot` passes on 24.8,
   test `deduplicate_blocks_in_dependent_materialized_views = 1`. Then the rare "source committed,
   view failed" retry also reaches `campaign_counts`. Adopt it only if a second, different flush
   with identical deltas still counts twice.

## Files

- Code: `internal/store/{dedup.go,message_writer.go,retention.go}`,
  `internal/connector/smpp.go` (`ReceiptLine`, `CompactReceipt`, `ExpandReceipt`),
  `internal/sending/service.go` (`applyReceipt`), `internal/api/{retention.go,operator_sends.go,server.go,campaigns.go}`,
  `internal/platform/config/config.go`, `cmd/control-api/main.go`, `deploy/api.env.example`.
- Migrations: `db/clickhouse/014_insert_deduplication.sql`, `015_zstd_codecs.sql`,
  `016_retention_drops_whole_parts.sql`.
- Tests without a DB: `internal/store/{dedup_internal_test.go,message_writer_policy_internal_test.go,clickhouse_migrations_test.go,retention_plan_test.go}`,
  `internal/connector/receipt_compact_test.go`, `internal/sending/receipt_store_internal_test.go`,
  `internal/api/receipt_raw_internal_test.go`, `internal/platform/config/retention_floor_test.go`.
- DB tests (main session): `internal/store/message_writer_dedup_internal_test.go`,
  `internal/api/retention_floor_test.go`.
