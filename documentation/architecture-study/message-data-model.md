# The message record: what it is, what must be kept, what repeats

20 Dec 2026. Measured sizes: `compact-outcome-store.md` and `storage-lab.md`; legal periods: `compliance.md`
(not legal advice). Current-state facts come from `data-inventory.md`.

## 1. What is this?

A **message** in Relay is one fact with five parts:

> **Business B** (tenant, acting under its DLT Principal Entity id) sent **approved template T** (version v)
> from **header H** on **channel C** through **route R**, to **recipient N**, at **time t**, and the operator
> answered **accepted / rejected**, then reported **delivered / failed (code e) at time d**, so B was
> **charged price p or refunded**.

Relay keeps that fact for four reasons, and each reason needs a different part of it, for a different time:

| Reason | Needs | For how long |
|---|---|---|
| Match the operator's receipt | operator reference → message | hours (until settled; today 50 h) |
| Bill: charge only on delivery | outcome per message, price | until invoiced; then aggregates per invoice line for 8 years (GST s.36: 72 months; Companies Act s.128: 8 years) |
| Customer report / dispute ("was it delivered to N, when, why not?") | outcome, time, reason per message | recipient complaints: 7 days, appeal to TRAI 60 days; per-message record kept 1 year anyway (next row) |
| Regulatory evidence (who sent what to whom under which PE/TM chain) | recipient (recoverable, not hashed), time, tenant + API key/user, PE, header, template + variables, outcome | **1 year, then erase** (DPDP Rules 2025 r.8(3), from 13 May 2027); TRAI: "record of all numbers aggregated" (no period); system logs 180 days in India (CERT-In 2022) |

## 2. What repeats (store once, never per message)

Almost everything in a message is shared with thousands of others. Relay's own hierarchy:

```
tenant ──< campaign / API batch ──< page (500) ──< message
   │            │                     │
   │            ├─ template + version (text with {{vars}})
   │            ├─ header / sender id, PE id, DLT template id, TM chain hash
   │            ├─ channel, country, route → operator → bind
   │            ├─ rate-card version (price per segment)
   │            └─ audience snapshot (recipient numbers + variable values, frozen at launch)
   └─ settings, retention
```

| Repeatable element | Repeats across | Stored today | Stored in the target |
|---|---|---|---|
| tenant, PE id, sender header | every message of the tenant | per message (`messages`) | once (Postgres) |
| template, DLT template id, rendered text | every message of a campaign | text per message | template version once + variables in the snapshot |
| channel, country, route, carrier, currency | every message of a campaign | per message | once per campaign |
| price per segment | every message on a rate card | per message (`cost_minor`) | rate-card version once; cost = rate × segments × delivered |
| recipient number + variables | every reuse of a contact list | per message | audience snapshot once per launch (or per list version) |
| send time | every message of a page | per message, ms | per page |
| status timeline (queued → accepted → delivered) | 3 event rows that copy the row's own times | per message ×3 | nothing extra: outcome + time are the record |
| campaign name, journey name | every message | per message | once (Postgres) |
| message id (random UUID, 16 B) | — | per message ×5 places | **derived**: (campaign, position) or (tenant, day, counter) |

## 3. What must be stored per message (the minimum)

Only what is new for each message:

| Field | Size (information) | Notes |
|---|---|---|
| position in the campaign (or recipient index for API sends) | implicit in campaign + position | becomes the id |
| outcome + failure reason | 0.89 bit of information; stored in 1.5 bits | one 16-bit value per message (status + reason id), sorted by (send, position), ZSTD: **0.189 B measured**; bitmaps were larger (0.436 B) |
| raw operator code | once per distinct code | reason dictionary; the message carries the 12-bit id |
| delivery time | operator gives it to the minute; 2.25 bits | minutes after send, 0.39 B measured; kept 90 days (column TTL), and 1 year if counsel says r.8(3) covers it |
| segments, fallback leg, fraud flag, non-standard receipt text | only when unusual | sparse exception list |
| operator reference | transient: until settled | kept longer only if disputes need it *(law/contract)* |

Measured (`compact-outcome-store.md`, 1 crore realistic messages): outcome **0.189 B/message → 7.6 MB/day at 4 crore, 189 MB at 100 crore, 379 MB at 200, 568 MB at 300, 757 MB at 400**; zero duplicates. Delivery minute (+0.39 B) kept 90 days only.

The recipient number is the other per-message fact the law requires (1 year, recoverable). It is stored once per **audience snapshot**, so its cost per message falls with list reuse; a send to numbers never seen before costs about 2 bytes per recipient (sorted, delta-coded). See `storage-lab.md` for the measured snapshot cost.

## 4. Never lose data

| Risk | Guarantee |
|---|---|
| Server dies after accepting a send | Accept = written to a replicated durable log before answering (Kafka, `acks=all`, replication factor 3, `min.insync.replicas=2`); today the fsync'd single-node journal |
| Money written but message lost (or reverse) | Transactional outbox: the hold and the "message accepted" event commit together in Postgres; Kafka is fed from the outbox |
| Storage node lost | ClickHouse replicas (Keeper), Postgres replica + WAL archive (pgBackRest) to object storage, daily backups restored in a drill |
| Receipt arrives while a node is down | Receipts go to the log first; the settler is a consumer that resumes from its offset |
| Receipt never arrives | Reconciler drains **all** stale messages (fix the current 50,000-per-run cap) |
| Rebuilt fields change later | Inputs are versioned and append-only: audience snapshot, template version, rate-card version are frozen at launch |

## 5. No duplicates

Two kinds: a message **sent twice**, and data **stored twice**.

| Where | Rule |
|---|---|
| Customer retries an API call | Idempotency key per request (exists: `idempotency_keys`); the bulk API returns the same ids |
| Same message inside Relay | The deterministic id is the key everywhere: Kafka idempotent producer + transactions, consumers dedupe by id, ClickHouse inserts carry `insert_deduplication_token`, ledger unique on (message id, entry type) |
| To the operator | Operators do not deduplicate `submit_sm`. A message whose submit outcome is unknown is never re-sent blindly: the per-bind journal records "handed to operator" before the write; recovery resolves it by the operator's answer or expires and refunds it |
| Receipts | Dedupe by (carrier, operator reference); settling an already-final message is a no-op (exists) |
| Webhooks to customers | Each event carries the message id + event id; the customer dedupes; Relay retries until acknowledged |
| Stored data | Each fact has one home (section 2). No copy of text, number, price or name per message |

## 6. Personal data (DPDP)

Recipient numbers, variable values (names, amounts) and message text are personal data. The target keeps them
**once per audience snapshot** instead of once per message, kept 1 year (DPDP r.8(3)) and then erased,
which is both smaller and easier to erase. OTP values and a separate copy of the rendered text are never
stored. An erasure request inside the year stops use of the data; the record is erased at its one-year date.

Gaps found (`compliance.md`): tenants can set message retention to 30/90/180 days, which conflicts with
r.8(3) from May 2027 (fix the per-message record at 365 days, keep content configurable); the only server
may be outside India, while CERT-In logs and the company books need an Indian copy.
