# Storage design: what is essential, and how to keep growth under 1 GB a day

20 Dec 2026. Figures marked **measured** come from the 3,000,000-message run on the OrbStack
copy of production (`runs/sustained-3M-10campaigns.json`, ClickHouse `system.parts` after
merges). Figures marked **estimate** are worked out from column widths and are not measured.

## The answer in one paragraph

We cannot **write** less than 1 GB a day at 100 crore messages: that leaves 1 byte per
message, and the phone number alone takes 4–6 bytes compressed. We can make **permanent
growth** less than 1 GB a day. Each message's full record is needed only while it can still
change, be billed or be asked about: about 3 days for delivery reports, and a support or
dispute window we choose. After that, only counts are kept, and counts are tiny. Storage then
stops growing with message volume. A 7-day window holds about 240 GB at a steady level that
never grows. Permanent growth is about 0.1–0.2 GB a day (**estimate**).

One condition can break this. If an operator contract or a regulator requires us to keep each
message for 2 years, that copy has to exist somewhere. It would go to compressed object storage
at about 10–15 bytes per message, which is 10–15 GB a day outside the database. The DoT and
TRAI 2-year rules bind operators, and no rule was found that binds aggregators directly
(`competitors.md` §4.4). **Have a lawyer read the Airtel and VIDEOCON agreements before
deciding.**

## 1. What one message stores today

At 100 crore messages a day. "Bytes" is on disk, compressed.

| Store | What | Bytes/message | Kept | Essential? |
|---|---|---|---|---|
| ClickHouse `messages` | ~45 columns, written as **3 full versions** (queued, accepted, delivered) and merged later | 42.9 measured | 90 days (tenant default), ceiling 365 | **Partly.** See section 2 |
| ClickHouse `message_events` | 3 rows: queued→accepted→delivered | 27.7 measured | 90 days | **No.** Every routine transition is already a timestamp on the message |
| ClickHouse `message_refs` | operator id → message id, for receipts | 21.0 measured | 50 hours | **Yes**, until the receipt arrives |
| ClickHouse `server_log` | one row per API request (none for campaigns) | 12.2 measured | 365 days | **No** for successful sends. Keep errors only |
| Postgres `webhook_events` | one row per endpoint per settled message | ~750 estimate | 365 days | **No.** Keep failed deliveries only, 30 days |
| Postgres `idempotency_keys` | one row per keyed API send | ~300 estimate | **never deleted** | Only for 24–72 hours |
| Postgres `wallet_ledger` | one charge per 500-message page or 1,000-message API batch | ~0.7 measured | forever | **Yes** (money). Already batched |
| Postgres `contacts` | one row per uploaded recipient | 735 measured per contact | forever | Only for real address books. Not for one-off bulk uploads |
| nginx access log | one line per API request | ~40 estimate | 365 days | **No** for successful sends |
| Disk: send journal, receipt log | crash safety | 2.5–3 KB / 400 B | deleted when settled | **Yes**, and already temporary |

Total today: about **104 B/message in ClickHouse** (104 GB/day). Postgres adds up to about
**1 KB/message** for tenants with a webhook endpoint and idempotency keys. **Postgres is the
bigger risk**, not ClickHouse.

Inside the `messages` row (**measured**, bytes per message on disk):

| Column | Bytes | Why it is large | Essential? |
|---|---|---|---|
| `id` (UUID) | 16.9 | random 16 bytes, cannot be compressed | Yes, but a time-ordered 64-bit id compresses to ~3–4 B |
| `dlr_raw` | 6.6 (test); 30–50 with real receipts | full receipt text, which repeats the parsed fields | **No**, except for failures in the hot window |
| `msisdn` | 6.4 | the phone number | Yes |
| `carrier_ref` | 5.0 | the operator's message id | Only until the receipt arrives, which `message_refs` already covers |
| `rendered_text` | 0.2 (test: same text every time); 20–50 real | full message body | **No.** Keep template id plus variables. **Never keep OTP bodies** |
| `route_id` | 0.2 (118 MB uncompressed) | a 36-character string | as a LowCardinality or 4-byte id |
| `campaign_name`, `journey_name`, `conversation_id` | small | copied into every row, or always empty | **No.** Read them from Postgres |
| timestamps, status, cost, error | ~12 | | Yes |

## 2. The essential record

These are the fields that billing, delivery reports, customer support and compliance actually
need for each message:

| Field | Why | Lean encoding |
|---|---|---|
| message id | API answers, webhooks, support | UInt64, time-ordered |
| tenant | billing, isolation | LowCardinality / UInt32 |
| phone number | delivery, DND and disputes | UInt64 |
| channel, operator, route | routing and cost | UInt8 / UInt16 |
| campaign or API key | reporting | UInt32 |
| DLT template id + variables | DLT proof, support | id + short variable string (no OTPs) |
| status, error code | billing on delivery | UInt8, LowCardinality |
| created, sent, delivered times | delivery reports, SLA | DateTime with Delta+ZSTD |
| price | billing | UInt32 in minor units, or from the rate id |

**Estimate: about 25–30 bytes per message**, written **once**, at the final status, instead of
3 versions plus 3 event rows. Messages still in flight are already safe in the fsync'd send
journal and `message_refs`.

## 3. The design: a short hot window, then counts

```
            in flight (minutes-hours)       hot window (7-30 days)          forever
API/campaign ──> send journal (disk) ──> lean messages row (ClickHouse) ──> hourly counts
                 message_refs (50 h)       failures keep dlr_raw             (ClickHouse rollup
                                            TTL deletes whole partitions      + Postgres ledger
                                                                              rolled up per hour)
                                                                      optional: cold archive
                                                                      in object storage
                                                                      (only if a contract needs it)
```

| Tier | What | Size at 100 crore/day | Grows? |
|---|---|---|---|
| In flight | journal, receipt log, `message_refs` | ~45 GB (refs over 50 h) | no |
| Hot, 7 days | lean row ~28 B | ~200 GB | no (TTL drops each day's partition) |
| Hot, 30 days | same | ~840 GB | no |
| Forever: counts | per tenant × campaign × hour × operator × status × error | ~0.1 GB/day (estimate: ~3.6M rows/day × 30 B) | **yes, ~0.1 GB/day** |
| Forever: money | ledger rolled up per tenant per hour | ~0.01 GB/day | yes |
| Optional cold archive | ~10–15 B/msg, Parquet/ZSTD on object storage | 10–15 GB/day | yes, outside the database |

**Permanent growth: about 0.1–0.2 GB a day.** Over 100 days that is 10–20 GB, against about
10 TB today (104 GB × 100 days) or 100 TB with Postgres webhooks.

What we give up after the window: searching a single old message, and proving one message's
delivery in a late dispute. Counts, invoices and ledger totals stay. The window is a business
choice. Seven days is enough for delivery reports, since an SMS validity is at most 72 hours,
and for most support questions. Thirty days matches typical contract dispute windows.

## 4. The changes, in order

| # | Change | Saves | Risk | Effort |
|---|---|---|---|---|
| 1 | Purge `idempotency_keys` after 72 h | ~300 B/keyed send, unbounded today | none | hours |
| 2 | `webhook_events`: keep failed deliveries only, 30 days | ~750 B per endpoint per message | lose the success history in Postgres (the status is still in `messages`) | 1 day |
| 3 | Stop writing successful API sends and carrier webhooks into `server_log` and nginx (sample 1%, keep errors) | 12 B + ~40 B per API message | less request-level debugging | 1 day |
| 4 | Drop routine `message_events`; drive `campaign_counts` from `messages` | 27.7 B | campaign counters must be rebuilt from a new view | 2–3 days |
| 5 | Write `messages` once at the final status, not 3 versions | ~2/3 of insert and merge work; CPU too | the journal must cover every in-flight message (it does on the API path; check campaigns) | 1 week |
| 6 | Lean columns: 64-bit id, drop `dlr_raw` except failures, LowCardinality route, drop copied names, template id + variables, no OTP bodies | ~25–30 B | id change touches the API contract (ids are UUID strings today) | 1–2 weeks |
| 7 | Hot window as a TTL that drops partitions (no per-tenant DELETE), plus permanent hourly counts | turns growth from per-message into per-hour | per-message history is gone after the window | 1 week |
| 8 | Contacts: one-off bulk uploads go to a campaign audience file, not `contacts` | 735 B per uploaded number | product decision | 1 week |

Changes 1–3 remove the Postgres risk and are safe to do now. Changes 4–7 are the redesign that
gets to "under 1 GB a day of growth". Change 6 needs the frontend contract changed first.

## 5. How competitors compare (public figures, `competitors.md`)

| | Stored per message | Total |
|---|---|---|
| Twilio | < 1 KB per record; ~2.6 KB including overhead | 260 TB, 100 bn records (MySQL → DynamoDB) |
| Infobip | not published | 600+ TB working data, 660 database servers |
| Relay today | ~104 B (ClickHouse) + up to ~1 KB (Postgres webhooks) | |
| Relay with this design | ~28 B for 7–30 days, then counts only | ~0.1–0.2 GB/day permanent growth |

No competitor publishes keeping less than a few hundred bytes per message. The design above
would be well below all of them. Its cost is that old single messages can no longer be looked
up. That is a choice they have not made.
