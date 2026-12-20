# SMS-BE throughput, storage and bottleneck study

20 Dec 2026, code at `152cd18` (production runs `41f56a0`; only docs differ).
All tests ran on the OrbStack copy of production (`scripts/local-stack.sh`): the same
images, memory limits and ClickHouse config, in a VM with **2 vCPU and 8 GB RAM**.

Files in this folder:

| File | What it is |
|---|---|
| `REPORT.md` | This report |
| `relay-data-fields.xlsx` | Every stored field (81 Postgres tables / 762 columns, 7 ClickHouse tables / 97 columns, Redis, disk, logs), bytes per message, and the 100 / 400 crore storage and cost model (inputs editable) |
| `competitors.md` | Competitor and industry research, every claim sourced |
| `runs/*.json` | Raw output of every load test |
| `experiments/throughput-fixes.patch` | The two code fixes that took one campaign from 3,400 to 12,200 msg/s (not committed) |
| `experiments/rcs_throughput_experiment_test.go.txt` | The RCS throughput experiment |

---

## 1. Short answers

| Question | Answer |
|---|---|
| Technology for SMS | SMPP 3.4 over TCP binds to operators (Go library `linxGnu/gosmpp`), with TRAI DLT TLVs |
| Technology for RCS | HTTPS REST calls to each carrier's API (Airtel IQ, Vi RBM, Jio JBM, Google RBM, Trustsignal); delivery reports come back by webhook |
| SMS throughput today | **16,500 msg/s** with 10 campaigns running at once; **3,400 msg/s** for a single campaign; **6,000/s** on the HTTP send API |
| SMS throughput with the two fixes found here | **21,100 msg/s** (10 campaigns, now CPU-bound on 2 vCPU); **12,200 msg/s** for a single campaign |
| RCS throughput | Set by the carrier, not by Relay: Airtel allows **40 TPS per customer ID** = 34.6 lakh/day. Relay's adapter does 39–154 msg/s per campaign and up to ~4,900 msg/s across 32 campaigns |
| 100 crore/day on 2 vCPU / 8 GB? | **SMS: only in theory, and only spread over 24 h.** **RCS: no.** See section 3 |
| Did we use Kafka? | **No.** No message broker at all. Durability comes from an fsync'd send journal and receipt log on disk, ClickHouse for messages, Postgres for money |
| Storage at 100 crore/day | **88 B per message measured** (100 B via API) → **~90–150 GB a day**; with today's retention, **17–33 TB held** at steady state |
| Can it be < 1 GB or < 1 MB a day? | **No.** 1 GB/day at 100 crore leaves 1 byte per message; a phone number alone needs 4.2 bytes. Only counters (no per-message record) fit in a few MB a day |
| Where are logs? | ClickHouse table `server_log` (one row per HTTP request, kept 365 days), container stdout (rotated), nginx access log; see section 6 |
| The bottleneck | For one campaign: two code issues (fixed in the patch). After that: CPU on 2 vCPU at ~21k msg/s. In real life: **operator capacity** (binds × TPS) and **webhooks** (untested) |

---

## 2. Technology and measured throughput

### 2.1 What the send path is built from

| Layer | Technology | Where |
|---|---|---|
| API | Go 1.26, chi router, oapi-codegen strict server, one binary | `cmd/control-api` |
| Batching of API sends | In-process `Coalescer` per tenant | `internal/sending/coalesce.go` |
| Campaigns | Pages of 500, 2 pages in flight, up to 32 campaigns at once (`CAMPAIGN_CONCURRENCY`) | `internal/sending/campaign.go` |
| Durability ("nothing lost") | fsync'd **send journal** and **receipt log** on disk, replayed at boot | `internal/sending/send_journal.go`, `receipt_log.go` |
| Message store | ClickHouse 24.8, `ReplacingMergeTree`, one shared writer that batches all inserts | `internal/store/message_writer.go` |
| Money, tenants, config | Postgres 16 with row-level security | `internal/store` |
| Counters, rate limits | Redis (optional; degrades open) | |
| SMS to operators | SMPP 3.4, `gosmpp`, windowed binds, per-bind TPS tokens split priority/bulk | `internal/connector/smpp.go` |
| RCS to carriers | HTTPS JSON, one request per message, 8 parallel workers per page | `internal/connector/rcs_*.go` |
| Message bus | **None** (no Kafka, RabbitMQ, NATS) | |

### 2.2 SMS, measured

Fake operator on the Mac: 30 ms `submit_sm_resp`, delivery receipts after 2 s, 5% undelivered,
8 binds × window 100. Every message settled and every wallet balanced in every run.

| # | Code | Load | msg/s | CPU used (of 2 cores) |
|---|---|---|---|---|
| 1 | production | 1 campaign × 2 lakh | **3,410** | 0.5 |
| 3 | production | 10 campaigns × 1 lakh | **16,498** | 1.2 |
| 8 | fix A only (parallel binds) | 1 campaign × 2 lakh | 3,680 | 0.6 |
| 4 | fix B only (10 ms flush) | 1 campaign × 2 lakh | 3,420 | 0.6 |
| 9 | **fix A + fix B** | 1 campaign × 2 lakh | **12,197** | 1.2 |
| 10 | **fix A + fix B** | 10 campaigns × 1 lakh | **21,144** | 1.7 (CPU-bound) |
| 11 | fix A + B | API, 6,000 requests/s | **6,000** (0 errors, p50 63 ms, p99 289 ms) | — |
| 12 | fix A + B | API, 9,000 requests/s | inconclusive: the Mac running the load generator ran out of local ports | — |

### 2.3 RCS, measured

RCS is not in the campaign load tool, so the Airtel adapter was driven directly against a fake
Airtel server (`experiments/rcs_throughput_experiment_test.go.txt`):

| Airtel's response time | 1 campaign | 32 campaigns at once | Requests in flight |
|---|---|---|---|
| 50 ms | 154 msg/s | 4,884 msg/s | 256 |
| 100 ms | 78 msg/s | 2,489 msg/s | 258 |
| 200 ms | 39 msg/s | 1,259 msg/s | 256 |

**Risk found:** the code comment says sends are "capped well under the default 40 TPS". The cap
is 8 workers **per page**, not per Airtel account. At 100 ms per request one campaign already
sends ~78/s, and 32 campaigns ~2,500/s. Above 40 TPS Airtel answers 429 for the **whole customer
ID**, which stops every tenant's RCS. RCS needs a per-account token bucket like the SMS binds
have.

---

## 3. Can 2 vCPU / 8 GB do 100 crore (1 billion) a day?

| | Per day | Average per second | In the promotional window (10:00–21:00 IST, 11 h) |
|---|---|---|---|
| 100 crore | 1,000,000,000 | **11,574** | **25,253** |
| 400 crore | 4,000,000,000 | **46,296** | **101,010** |

**SMS, 100 crore.**

- **Today's code:** 16,500 msg/s, and only with 10 or more campaigns running at once. Run flat for 24 hours, that is 143 crore a day in theory, but no real day is flat.
- **With the patch:** 21,100 msg/s, or 183 crore a day in theory. That covers the 24-hour average (11,574/s) but **not** the promotional window: promotional traffic must fit into 11 hours, which needs 25,253/s.
- So **transactional and service SMS spread through the day: possible on this box. Promotional bulk: no.**

**Still untested, and each one lowers these numbers:**

1. **Webhooks.** For a tenant with a webhook, every settled message makes one outbound HTTPS call and inserts one Postgres row with the full JSON payload (`internal/api/webhook_emit.go:194`, `internal/store/developer.go:455`). At 100 crore/day that is ~11,600 Postgres inserts and ~11,600 outbound calls a second. The load tests had no webhooks. This is the most likely thing to break first.
2. **The API path.** It was proven only up to 6,000 requests/s, or 52 crore a day if everything came through the API.
3. **A full day of sustained load.** The longest run was 66 s. It has not been tested over a full day with ClickHouse merges, TTL drops and the 2 GB ClickHouse memory cap.
4. **Disk.** At 90–150 GB written a day, a VPS disk fills within days (section 5). If "2 GB" means disk, it fills in about **33 minutes** at 11,574 msg/s.
5. **The operators.** This is the real limit. 100 crore/day needs ~11,600 TPS of contracted operator capacity on average and ~25,000 in the promotional window. At 100 TPS per bind that is 116 to 250 binds. India's whole commercial SMS volume is 230 crore a day (TRAI, May 2026), so 100 crore would be ~43% of the country (`competitors.md` §4.1).

**RCS, 100 crore: no.**

- **The carrier caps it:** Airtel's default 40 TPS gives 34.6 lakh/day per customer ID, so 100 crore needs ~290 IDs or a negotiated ~11,600 TPS.
- **The market caps it:** all business RCS in India is about 12 crore a day (inferred from Tanla), so 100 crore RCS a day would be **about 8× the whole Indian market**.

**400 crore/day** (46k/s average, 101k/s in the window) is **2–5× what one 2-vCPU box can do even
after the fixes**. It needs several machines, which means a durable message bus to share work
between them (section 4).

**What "2 GB" means in the compose file:** ClickHouse and Postgres are each capped at 2 GB of
memory, the API at 1.5 GB, Redis at 128 MB (`deploy/docker-compose.yml`). In the 21k msg/s run,
ClickHouse peaked at 1.35 GB and Postgres at 0.95 GB, so memory was not the limit; CPU was.

---

## 4. Kafka, and what competitors run

Relay has **no Kafka and no broker**. On one machine that is a strength, not a gap: the fsync'd
journal gives "accepted means never lost" with no extra hop, and 21k msg/s on 2 vCPU is above
every published per-node figure found:

- Netcore's Go sender runs at about 4k TPS.
- Tanla's Kafka ingest handles 2–4k a second.
- Jasmin manages about 3k/s, and Kannel a few hundred a second.

Kafka (or Redpanda or NATS JetStream) becomes necessary when Relay has to run on more than one
machine: to share binds and campaigns between nodes, to replay delivery receipts into a new
consumer, and to survive losing a host. That is what Infobip (Kafka, "800K messages/s"), Twilio
(Kafka into DynamoDB), Tanla, Exotel, Netcore and Kaleyra use. Full table with sources:
`competitors.md` §1.

**Competitors and their stacks (condensed):**

| Company | Scale (their claim) | Queue | Datastores |
|---|---|---|---|
| Tanla (Karix, ValueFirst) | ~62–70% of India A2P SMS; ~80% of India RCS | Kafka | Redis, Azure |
| Route Mobile | 180 bn+/yr, 280+ direct operator links, own SMSC | RabbitMQ, Kafka | MySQL, Redis |
| Infobip | 1.2 bn+ transactions a day | Kafka, RabbitMQ | ClickHouse, Cassandra, Postgres, MSSQL… |
| Twilio | 450 M messages a day in its log store | Kafka | MySQL → DynamoDB |
| Netcore (closest design to Relay) | 4k TPS sender, 10k TPS receipts | Kafka, RabbitMQ, Redis | MongoDB, Vertica |
| Gupshup | 10 bn+ a month | not public | Redshift |
| MSG91 | 1.6 bn+ SMS a month | not public | MongoDB |

India prices for reference: MSG91 ₹0.25→₹0.16, Fast2SMS ₹0.25→₹0.11, Exotel from ₹0.18 per SMS.
Jio RCS: ₹0.27–0.30 marketing, ₹0.25 transactional, ₹0.11–0.16 OTP.

### Where Relay lags (from the research, checked against the code)

1. **Operator capacity:** binds, TPS grants, RCS customer IDs. Commercial work, not code.
2. **One VPS:** no failover. If the host dies, all binds and the on-disk journal go with it.
3. **No way to spread load across machines** (the Kafka question above).
4. **No storage plan** for a 2-year retention at this volume (section 5).
5. **RCS has no per-account rate limit** (section 2.3), and webhooks are not yet load-tested.
6. Observability (per-bind TPS, window use, receipt lag, 429 rate), smart routing and least-cost routing, RCS→SMS fallback driven by the capability check, WhatsApp (fake provider today), an SMS firewall, and the TRAI 2025 items.

---

## 5. Storage

### 5.1 Measured per message

After a 1 lakh-message campaign settled and ClickHouse merged (details and sources in the
workbook, sheet *Storage per message*):

| Where | Bytes per message | Kept for |
|---|---|---|
| ClickHouse `messages` (1 row) | **35.6** | 365 days |
| ClickHouse `message_events` (3 rows) | **24.1** | 90 days |
| ClickHouse `message_refs` (RocksDB) | **28.1** | 50 hours |
| Counters, Postgres ledger | 0.3 | forever |
| **Total, campaign message** | **88** | |
| `server_log` line (API sends only) | 12.2 | 365 days |
| **Total, API message** | **100** | |
| Uncompressed, for comparison | ~660–825 | |

The single biggest cost is the random 16-byte message UUID: 16 B in `messages` plus ~18 B across
the 3 event rows, and nothing compresses it. The test sends one template to sequential numbers, so
real traffic will cost more. The workbook uses a "realistic" ~150 B a message alongside the
measured 88 B.

### 5.2 100 crore and 400 crore a day, current retention

From the workbook's *Projection* sheet. All figures are formulas, so change the yellow inputs and
they update.

| | 100 crore/day | 400 crore/day |
|---|---|---|
| Written per day (measured / realistic) | 94 / 150 GB | 377 / 598 GB |
| Held at steady state (measured / realistic) | 17.5 / 32.9 TB | 70 / 132 TB |
| Monthly cost, block disk (EBS gp3 $0.08/GB) | ~$2,600 | ~$10,500 |
| Monthly cost, Cloudflare R2 ($0.015/GB) | ~$490 | ~$1,970 |
| Monthly cost, S3 Standard ($0.023/GB) | ~$760 | ~$3,030 |

Prices: [AWS EBS](https://aws.amazon.com/ebs/pricing), [Cloudflare R2](https://developers.cloudflare.com/r2/pricing),
[AWS S3](https://aws.amazon.com/s3/pricing/), [Hetzner volumes](https://docs.hetzner.com/cloud/volumes/overview).
The block-storage row is the cost of keeping everything on live ClickHouse disk, which is the most
expensive option.

### 5.3 Why "< 1 GB" or "< 1 MB" a day cannot hold per-message records

- 1 GB a day ÷ 100 crore = **1 byte per message**. At 400 crore it is 0.25 B.
- 1 MB a day ÷ 100 crore = **0.001 byte per message**.
- A 10-digit phone number alone carries 33 bits of information (log2 of 10^10) = **4.2 bytes**, even perfectly compressed. Add the status and a timestamp and no format gets below a few bytes.

Only counters fit: hourly totals per tenant × status × channel. Those cost a few MB a day at any
volume, but then nobody can answer "was this message delivered?" or check a refund. India's
operators must also keep records for 2 years (DoT licence amendment 2021, TRAI TCCCPR 2025;
`competitors.md` §4.4), and those duties usually pass down to aggregators by contract.

### 5.4 What brings it down (estimates, not measured)

| Change | Effect |
|---|---|
| Keep message rows hot for 30–90 days, then move them to object storage (ClickHouse TTL `TO DISK`/S3), then counters only | Live disk ~3–14 TB at 100 crore, instead of 33 TB |
| Cut `message_events` to 7–30 days (the `messages` row already has sent/delivered/receipt times) | −24 B per message for most of its life |
| Replace UUIDs with 64-bit time-ordered ids (with a Delta codec) | ~−25 B per message across `messages`, `events` and `refs` |
| Drop `dlr_raw` once parsed; keep the text only for disputes (template id + variables instead) | −6 to −30 B per message |
| ZSTD on the remaining string columns | typically 20–30% more |

Together these could reach roughly **25–35 B per message, or 25–35 GB a day at 100 crore**. That is
the realistic floor for keeping a record of every message. Measure it before relying on it.

---

## 6. Logs and stored data

| Log | Stored in | Kept | Notes |
|---|---|---|---|
| Application log (JSON) | ClickHouse `sms.server_log`, also container stdout | 365 days | **One row per HTTP request**: every `POST /v1/messages` adds a line. Phone numbers and emails masked. 990,780 lines from these tests = 12.1 MB |
| Refused log lines | `/var/lib/relay/server-log` | until ClickHouse takes them | |
| Container stdout | Docker json-file | rotated (API 5 × 50 MB) | |
| nginx access log | host `/var/log/nginx` | host logrotate | query strings removed |
| Message timeline | ClickHouse `message_events` | 90 days | 3 rows a message |
| Sign-ins, operator actions | Postgres `access_log` (1 year), `operator_audit_log` (forever) | | |
| Webhook deliveries | Postgres `webhook_events` | deleted by the tenant retention job | one row a message per webhook endpoint, includes the phone number |

**Personal data:** ClickHouse `messages` stores the **full phone number** and the rendered text
(OTP text is masked). The logs mask them.

The workbook lists every column with its type and whether it holds personal data or a secret,
plus one real message traced through every table (sheet *Sample message*).

---

## 7. Bottlenecks, in the order they bite

1. **Fixed in the patch: binds were used one after another.** `SMPPRouter.Submit` (`internal/connector/smpp.go:956`) handed each page to its 8 binds in sequence, so a page cost 8 operator round trips (8 × 30 ms). Proof: one campaign gave the same ~3,400 msg/s with 1 bind or with 8 binds × window 400, and went to 12,800 with a 0 ms operator.
2. **Fixed in the patch: the ClickHouse writer waited 100 ms.** `MessageWriter` (`internal/api/campaigns.go:753`) flushes every 100 ms, and each page waits for its rows to be written before it is sent. This only shows once (1) is fixed: (1) alone gave +8%, (1) and (2) together gave 3.6×. The flush interval was cut to 10 ms; that made 530 ClickHouse parts instead of 439 for 6 lakh rows, which is harmless.
3. **CPU on 2 vCPU** at ~21,000 msg/s: the API used 0.87 of a core, ClickHouse 0.63, Postgres 0.22.
4. **HTTP API**: one request per message, about 6,000/s proven.
5. **Untested: webhooks.** One Postgres row and one outbound call per message.
6. **RCS: no per-account rate limit.** It can exceed Airtel's 40 TPS and get the whole account throttled.
7. **Operator capacity and disk**, the real limits at 100 crore (sections 3 and 5).

**The patch** (`experiments/throughput-fixes.patch`) is a test version, not ready to merge:

- **Fix 1:** submit to all binds of a page at once (a small change, and the connector tests pass).
- **Fix 2:** today the interval is an `EXPERIMENT_WRITE_INTERVAL` environment override. A production version should make it a proper setting, or flush immediately when the writer is idle.

Neither fix is committed: a push to `main` deploys to production.

---

## 8. Agent Reach

| Channel | Used for | Result |
|---|---|---|
| GitHub | 12 searches and 4 repository reads: SMPP gateways (Jasmin, Kannel, ksmppd), RBM, competitor orgs | 17 calls worked, then GitHub's 60-per-hour unauthenticated limit stopped it |
| Web | Reading pages that the normal fetch could not | worked (Twilio article) |
| Reddit, LinkedIn, Twitter/X, YouTube | not installed | `agent-reach add reddit` / `linkedin` would allow reading engineering threads and job ads (which reveal competitors' stacks); LinkedIn and Twitter need you to log in yourself |

Log of every command: `competitors.md` §6.

---

## 9. Recommended next steps, in order

1. Turn the patch into a proper change (bind fan-out, configurable or idle-triggered flush), with tests. Then `make test` on the server, then deploy.
2. Add a per-account token bucket for RCS, like the SMPP bind tokens.
3. Load-test with webhooks on, with a real-latency SMSC simulator that also throttles, and for at least an hour.
4. Decide retention: hot days in ClickHouse, archive to object storage, and the 2-year question with the operators' contracts.
5. Get operator capacity in writing: binds and TPS per operator, and RCS customer IDs and TPS.
6. Before 400 crore: a second node and a shared message bus (Kafka, Redpanda or NATS JetStream).

---

## 10. Addendum (second pass, same day): sustained run, API collapse, RCS in depth

A second session repeated and extended this study. Its workbook is
`message-storage-and-capacity.xlsx` in this folder: a Verdict sheet with editable inputs
(daily target, promotional share, TPS per bind), every run, storage per message with
formulas, every location and column on the message path, logs, files on disk, ranked
bottlenecks, storage savings, and an RCS sheet. `relay-data-fields.xlsx` stays the full list of
all 81 Postgres tables.

### 10.1 Sustained SMS: 3,000,000 messages on committed code

`runs/sustained-3M-10campaigns.json`. This is the committed code: the API was rebuilt from the
reverted tree at 01:00:34, before the run's binds came up at 01:01:37. 10 campaigns × 300,000,
8 binds, 30 ms operator answer, 5% undelivered.

| | Value |
|---|---|
| Submit / settle | **15,121 / 14,969 msg/s** over 208 s, steady from start to end |
| Lost or double-sent | none (3,000,000 submits, 3,000,000 receipts acked) |
| CPU (avg, % of one core) | API 74%, ClickHouse 46%, Postgres 20% (peak 190% at campaign launch on `SELECT count(*) FROM contacts`), Redis 0.5% |
| Per day if flat out | 130.6 crore: **1.31x the 11,574/s average, 0.82x a peak where half the traffic is promotional (10:00–21:00)** |

The 21,144 msg/s in section 2.2 was a 1,000,000-message burst with the patch. Over 3 million
messages the committed code holds 15,000/s with 10 campaigns at once, so plan with 15,000/s per
2 vCPU, not 21,000/s.

CPU profile of the API during the run (`go tool pprof`, 30 s, 0.73 of a core used):
- **17%: one `write()` system call per SMPP PDU** (`gosmpp` `(*Connection).WritePDU`). No buffering. Buffering per bind would remove most of it.
- About 25%: Go allocation and garbage collection.
- About 14%: the ClickHouse writer (`MessageWriter.flush`). 9,000,000 `messages` rows were inserted for 3,000,000 messages (3 versions each), then merges rewrote 23.5 million rows.

### 10.2 The API path collapses just above 6,000/s

`runs/api-7500.json`: 240,000 sends at 7,500/s. **Only 38,658 reached the operator.**

This is a feedback loop, not a gentle slowdown:
1. Submits time out under load.
2. Each late `submit_sm_resp` runs its own ClickHouse query (`ApplyLateSubmit`, `internal/api/connections.go:598` → `internal/store/messages.go:406`).
3. That query uses the 16-connection ClickHouse pool (`internal/store/clickhouse.go:93`), which runs dry: 7,885 `acquire conn timeout` errors in the API log.
4. More submits time out, and the loop continues.

Fix: batch late submits through the settler queue the way receipts already go, and refuse load
early (429 when the send queue is deep). The load generator also ran out of client ports
(`can't assign requested address`), but that came after the server had stopped answering.

### 10.3 RCS, in depth

The full research, with file:line and carrier quotes, is on the workbook's RCS sheet and in `rcs-findings.md`.
- **Ceiling today: about 2 crore/day.** Airtel allows 40 TPS per customer ID and Jio 200 per account, and the router holds one account per carrier (`rcs_router.go:22`, `api/rcs_connections.go:158`).
- **A 429 is final.** It becomes `carrier_rejected` and a refund, with no retry (`sending/service.go:642`). There is no TPS limiter, so with 32 campaigns about 98% of attempts against a 40 TPS account would be refunded and never sent.
- **The production HTTP client** keeps 2 idle connections per host. At 256 requests in flight, 75% of requests opened a new TLS connection. That costs 1,236 µs of CPU per message, against 59 µs with a tuned transport (measured).
- **nginx** limits carrier webhooks to 30 requests/s per source IP (`relay-api.conf:95`). **Every webhook** then runs its own ClickHouse lookup (`carrier_webhooks.go:163`), even though `message_refs` already holds the RCS reference.

### 10.4 Storage risks not covered in section 5

- **`webhook_events`**: 1 Postgres row per subscribed endpoint per settled message, about 750 B estimated, kept 365 days. That is about 0.75 TB/day at 100 crore if every message has an endpoint.
- **`idempotency_keys`**: never purged (about 300 B per keyed API send).

Move the first to ClickHouse or keep only failures. Purge the second after 24–72 h.

### 10.5 Rust and Kafka, measured against this profile

- **Rust: no.** The Go process used 0.73 of 2 cores at 15,000/s. Removing every GC cycle frees about 0.18 of a core, roughly 10%, and ClickHouse, Postgres and the kernel do not change. The RCS adapter reached 45,691 msg/s on 1.7 cores in Go. Buffered SMPP writes and fewer ClickHouse rows give more for days of work instead of a 71,000-line rewrite.
- **Kafka: not on one box.** It takes CPU and RAM from the same 2 vCPU and adds one more write per message. It is the right tool at step 6 of section 9, when API and sender nodes are split.

---

## 11. Second round (20 Dec 2026): why channels fail, fixes made, A/B results

### 11.1 Why only SMS reaches anyone

- **The live server has no carrier accounts.** `connections` (SMPP) and `rcs_connections` both hold 0 rows. Every RCS, WhatsApp and Email row in the live ClickHouse is demo seed data, with identical millisecond timestamps.
- **WhatsApp and Email are wired to in-memory fakes** (`internal/api/whatsapp.go:42`, `internal/api/email.go:35`). No Meta or SES provider exists in code. They cannot reach a user until those providers are written.
- **RCS has five code gaps:**
  1. One account per carrier.
  2. No per-account TPS limiter.
  3. A carrier 429 becomes a refund.
  4. nginx limits carrier webhooks to 30 req/s.
  5. Every webhook makes its own ClickHouse lookup.

  See `rcs-findings.md`.
- **"One large campaign failed":** it did not fail in any test. Every message settled. It ran 4–5× slower than ten campaigns together, because a campaign page waited on each operator bind in turn and on a 100 ms writer tick. Ten campaigns overlapped those waits.

### 11.2 Fixes made (uncommitted)

| Change | Files |
|---|---|
| A page goes to every bind at once | `internal/connector/smpp.go`, test in `smpp_test.go` (fails on old code at 913 ms, passes at 310 ms) |
| The writer flushes once a page is waiting (1,000 rows) and takes everything already queued | `internal/api/campaigns.go`, `internal/store/message_writer.go` |
| Late SMPP answers are queued off the bind's read loop and looked up in batches (one ClickHouse query per 500) | `internal/api/connections.go`, `internal/api/server.go`, `internal/sending/drain.go` |
| Redis pool 128 instead of 20 (3,900 requests stood waiting for a connection) | `internal/store/redis.go` |
| RCS gateways share one keep-alive HTTPS client | `internal/connector/rcs_http.go`, test (old default: 62 of 64 requests opened a new connection) |
| The reconciler keeps expiring until a batch comes back short (it was capped at ~55 msg/s, so holds stayed forever) | `cmd/control-api/main.go` |

`make test` on the server passes for every code package. The `docs/explainer` tests fail there
only because the run uploads binaries without the lesson files; they pass locally.

### 11.3 A/B on a fresh stack each time (`runs/ab/`)

| Test | Committed code | With the fixes |
|---|---|---|
| One campaign, 200k | 2,406 msg/s | **10,736 msg/s** |
| Ten campaigns, 1M | 12,917 msg/s | **18,694 msg/s** |
| API at 6,000/s, reached the operator | 44,375 / 240,000 | **156,798 / 240,000** |
| API at 7,500/s, reached the operator | 68,664 / 240,000 | 77,712 / 240,000 |

The API numbers move with machine load: committed code was clean at 6,000/s an hour earlier, on
the same machine, while another session was busy. The direction is consistent, and the
`acquire conn timeout` errors went from 7,885 to 0. The API is still not clean at 6,000–7,500/s
on 2 vCPU. Each request costs an HTTP round trip, 3–4 Redis calls and a journal entry. What fixes
that is a bulk endpoint (many recipients per request, as Infobip does) and answering 429 when
the queue is deep.

### 11.4 Decisions

- **Rust: no.** **Kafka: not on one box; yes when the binds move to more than one machine.**
  Both the advisor council and the architecture study (`../architecture-study/`) agree.
- **Storage:** see `STORAGE-DESIGN.md`. Writing under 1 GB a day is impossible. Permanent growth
  under 1 GB a day is possible with a hot window followed by counts only.

### 11.5 Next, in order

1. **RCS per-account TPS limiter**, and a 429 or throttle requeued with backoff instead of refunded. The retry must re-check the send window, DND and validity.
2. **Bulk send endpoint**, plus load shedding (429) on the API.
3. **Storage changes 1–3** (`STORAGE-DESIGN.md` §4): purge `idempotency_keys`, keep only failed `webhook_events`, stop logging successful sends.
4. **Webhook pipeline**: queue, batch, per-endpoint concurrency.
5. **Real WhatsApp (Meta) and Email (SES) providers**, and at least one real SMPP and one RCS account on the live server.
