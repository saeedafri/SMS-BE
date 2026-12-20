# What we store per message, in what format, and how much of it is new information

20 Dec 2026. Measured on 1 lakh settled SMS (local copy of production, after ClickHouse merged).
Byte figures per column are from `system.columns` (see `../throughput-study/relay-data-fields.xlsx`).
The test data used one template and sequential numbers, so real traffic costs more per column; the
*classification* does not change. The storage lab (`storage-lab.md`) re-measures with realistic data.

## 1. How a message is stored today

| Store | Format | Rows per message | Bytes per message | Kept |
|---|---|---|---|---|
| ClickHouse `messages` | `ReplacingMergeTree(version)`, 47 columns, LZ4, one **full row written per state change** (queued, accepted, delivered → 3 versions, merged to 1 later) | 3 written, 1 kept | 35.6 | 365 d |
| ClickHouse `message_events` | `MergeTree`, 8 columns: from/to state + time | 3 | 24.1 | 90 d |
| ClickHouse `message_refs` | `EmbeddedRocksDB` key `CARRIER:operator-ref` → message | 1 | 28.1 | 50 h |
| ClickHouse `server_log` | one JSON-ish row per HTTP request | 1 per API send | 12.2 | 365 d |
| Postgres | ledger rows per page of 500, campaign counters | ~0 | 0.3 | forever |
| Postgres `webhook_events` | full JSON payload per settled message, per webhook endpoint | 0 or 1 | hundreds (not measured) | tenant retention |
| Disk journal / receipt log | append-only segments | 1 line each | transient | until settled |

## 2. Where each column's information really comes from

Classes: **U** unique to this message (must be stored) · **T** transient (needed only until the receipt
is matched) · **D** derivable: rebuilt exactly from data already stored elsewhere · **C** the same for
every message of a campaign/page · **R** redundant: a copy of another column or table.

| Table | Column | Type today | Bytes/msg today | Class | Where the information really lives |
|---|---|---|---|---|---|
| message_events | `message_id` | UUID | 18.33 | R | timeline = the messages row timestamps/status; keep only unusual transitions |
| messages | `id` | UUID | 16.07 | D | (campaign_id, seq) or (tenant, day, counter) — make the id deterministic |
| messages | `dlr_raw` | Nullable(String) | 5.67 | D | rebuildable from ref/stat/err/dates when the operator uses the standard format; store only exceptions |
| messages | `msisdn` | String | 5.37 | D | frozen audience snapshot (campaign) — UNIQUE for API sends |
| message_events | `occurred_at` | DateTime64(3) | 4.54 | R | timeline = the messages row timestamps/status; keep only unusual transitions |
| messages | `carrier_ref` | Nullable(String) | 4.16 | T | operator id: needed to match the receipt (hours); unique if kept for disputes |
| messages | `delivered_at` | Nullable(DateTime64(3)) | 0.64 | R | = dlr_done_at |
| message_events | `error_code` | Nullable(String) | 0.53 | R | timeline = the messages row timestamps/status; keep only unusual transitions |
| messages | `error_code` | Nullable(String) | 0.45 | U | sparse: ~6% of messages |
| messages | `error_class` | Nullable(String) | 0.45 | D | failure_reasons table from error_code |
| messages | `cost_minor` | Int64 | 0.44 | D | rate card x segments; 0 when refunded (status) |
| messages | `dlr_err` | Nullable(String) | 0.33 | R | = error_code |
| messages | `dlr_received_at` | Nullable(DateTime64(3)) | 0.32 | U | our receipt time (ms) |
| message_events | `to_state` | LowCardinality(String) | 0.29 | R | timeline = the messages row timestamps/status; keep only unusual transitions |
| messages | `rendered_text` | Nullable(String) | 0.23 | D | template + audience variables |
| message_events | `campaign_id` | Nullable(UUID) | 0.22 | C | timeline = the messages row timestamps/status; keep only unusual transitions |
| message_events | `tenant_id` | UUID | 0.21 | C | timeline = the messages row timestamps/status; keep only unusual transitions |
| messages | `status` | LowCardinality(String) | 0.20 | U | the outcome: ~0.6 bit at 90% delivered |
| messages | `dlr_stat` | LowCardinality(Nullable(String)) | 0.20 | R | = status |
| messages | `route_id` | Nullable(String) | 0.16 | C | campaign route |
| messages | `tenant_id` | UUID | 0.07 | C | campaign row |
| messages | `campaign_id` | Nullable(UUID) | 0.07 | C | per page |
| messages | `journey_id` | Nullable(UUID) | 0.07 | C | journey row |
| messages | `conversation_id` | Nullable(UUID) | 0.07 | C | conversation row |
| messages | `template_id` | Nullable(UUID) | 0.07 | C | campaign |
| messages | `sent_by_id` | Nullable(UUID) | 0.07 | C | campaign |
| messages | `sent_at` | Nullable(DateTime64(3)) | 0.06 | U | small offset from page time |
| messages | `created_at` | DateTime64(3) | 0.05 | C | page time + small offset |
| messages | `updated_at` | DateTime64(3) | 0.04 | R | write mechanics (= last event time) |
| messages | `version` | UInt64 | 0.04 | R | write mechanics |
| messages | `read_at` | Nullable(DateTime64(3)) | 0.04 | U | RCS/WhatsApp only |
| messages | `dlr_submitted_at` | Nullable(DateTime64(3)) | 0.04 | R | ≈ sent_at at the operator's 1-minute resolution |
| messages | `dlr_done_at` | Nullable(DateTime64(3)) | 0.04 | U | operator delivery time, 1-minute resolution in the SMPP receipt |
| messages | `sender_header` | String | 0.03 | C | sender_ids |
| message_events | `from_state` | LowCardinality(String) | 0.02 | R | timeline = the messages row timestamps/status; keep only unusual transitions |
| messages | `delivered_channel` | Nullable(String) | 0.02 | C | = channel unless fallback (sparse) |
| messages | `campaign_name` | Nullable(String) | 0.01 | R | campaigns.name in Postgres |
| messages | `journey_name` | Nullable(String) | 0.01 | R | journeys.name in Postgres |
| messages | `channel` | LowCardinality(String) | 0.01 | C | campaign/sender |
| messages | `country` | LowCardinality(String) | 0.01 | C | sender |
| messages | `email` | Nullable(String) | 0.01 | D | audience snapshot |
| messages | `fraud_flag` | LowCardinality(String) | 0.01 | C | "none" unless flagged (sparse) |
| messages | `currency` | LowCardinality(String) | 0.01 | C | rate card |
| messages | `carrier` | LowCardinality(String) | 0.01 | C | route |
| messages | `sent_by_kind` | LowCardinality(String) | 0.01 | C | campaign |
| messages | `fallback_reason` | LowCardinality(String) | 0.01 | C | sparse |
| messages | `provider_billing` | Nullable(String) | 0.01 | C | sparse |
| message_events | `detail` | String | 0.00 | R | timeline = the messages row timestamps/status; keep only unusual transitions |
| messages | `segments` | UInt8 | 0.00 | D | billing.Segments(rendered text) |
| messages | `otp` | Bool | 0.00 | C | template |
| messages | `simulated` | Bool | 0.00 | C | campaign |

### Totals (measured, `messages` + `message_events`, bytes per message)

| Class | Bytes today | Share | Needed per message? |
|---|---|---|---|
| D derivable | 28.2 | 47% | No — rebuild from campaign, audience snapshot, template, rate card |
| R redundant | 25.0 | 42% | No — the 3 event rows repeat the row's own times and status |
| T transient | 4.2 | 7% | Only for hours (receipt matching), plus `message_refs` 28.1 B for 50 h |
| C constant | 1.2 | 2% | Once per campaign / page |
| **U unique** | **1.1** | **2%** | **Yes** — status, error code, send and delivery times |

**Only about 2% of what we store per message is new information.** Everything else is a copy.

## 3. The floor: how small "lossless" can get

Information that must exist per campaign message (estimates of entropy, verified by the lab):

| Field | Information | Why |
|---|---|---|
| Outcome (delivered / undelivered / expired …) | ~0.6 bit | 90% delivered |
| Error code | ~0.5 bit average | present on ~6% |
| Operator delivery time | 2–4 bits | the SMPP receipt carries it to the **minute**; store minutes after send |
| Our send time | ~0–6 bits | per page timestamp + small offset; per-page is enough for the operator's resolution |
| Operator reference | 0 bits if dropped after settlement; ~2–4 bits if sequential per bind; 64 bits if random | depends on the operator; only needed for disputes after settlement |

**≈ 4–10 bits ≈ 0.5–1.3 bytes per campaign message**, so:

| Volume | Floor (campaign traffic) | Today |
|---|---|---|
| 100 crore/day | **~0.5–1.3 GB/day** | 88–150 GB/day |
| 400 crore/day | **~2–5 GB/day** | 350–600 GB/day |

API / OTP sends to arbitrary numbers are different: the phone number itself is new information
(~33 bits if random, ~20–27 bits as an index into a per-tenant number dictionary), so their floor is
**~3–5 bytes per message** → 3–5 GB/day per 100 crore of API traffic.

**"Under 1 MB a day" is possible only for counters** (hourly totals per tenant/status/channel), not for a
per-message record: at 100 crore it allows 0.001 byte per message.

## 4. Conditions for this to be lossless

1. **Freeze the inputs a message is rebuilt from.** Audience snapshot (the numbers and variables at
   launch), template version, rate card version, route: append-only / versioned once a campaign starts.
   Editing a contact later must not change what a past message "was".
2. **Deterministic ids**: message id = (campaign id, position) or (tenant, day, counter); the API returns
   the same id.
3. **Exceptions stored explicitly**: fallback leg, fraud flag, non-standard receipt text (`dlr_raw` kept
   only when it differs from the rebuilt one), errors.
4. **Operator references**: decide whether disputes need them after settlement. If yes and the operator's
   refs are random 64-bit, they alone cost 8 B/message (8 GB/day at 100 crore).
5. **Logs are not message data**: keep `server_log` for errors and a sample, not one line per send.

Measured confirmation of each design: `storage-lab.md`.
