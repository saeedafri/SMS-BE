# 100 crore a day, SMS or RCS: every scenario, every limit, what to ask the operators

Written 20 Dec 2026. Checked against `main` at `2c4ddcb`, which is the live code: `/healthz` on
https://srv2130239.hstgr.cloud reported commit `2c4ddcb` that day. Sources: Relay's code, the
measured runs in this folder and its neighbours, the operators' own documents in `docs/` and
`documentation/*/source/` (page numbers checked again on 20 Dec 2026), Airtel's written answers
(`documentation/airtel/throughput.md`), Google's public RBM documentation and the SMPP v3.4
specification. Labels: **measured** (a run in the repo), **documented** (an operator's or Google's
own text), **calc** (our arithmetic), **assumed**.

Companion files: `documentation/rcs-scale-2026-12-20/carrier-apis.md` (each operator's documents
in detail; four corrections below in §3.9), `documentation/rcs-scale-2026-12-20/operator-capacity.md`,
`documentation/rcs-scale-2026-12-20/rcs-baseline.md`, `documentation/throughput-study/REPORT.md`,
`documentation/hardening-2026-12-20/REPORT.md`.

> **Updated 21 Dec 2026 — read `architecture-and-tests.md` first.** Production now runs `b597a22`.
> Since this file was written, RCS gained a rate limiter per account, retries on 429 instead of refunds,
> several accounts per carrier, and batched delivery webhooks (measured 2,396–3,034 settled RCS messages a
> second on a 2-vCPU twin, sustained over 1 crore); nginx gives carrier webhooks their own zone (2,000/s
> per address); the hardening branch, ZSTD storage and the Kafka bus (off in production) are merged.
> Statements below about "one account per carrier", "no rate limiter", "429 refunded", "30–50 webhooks a
> second", "nginx 30/s per IP", "unmerged" branches and "the live code `d0828a9`" are **superseded**.
> The operator facts (§3), the scenario arithmetic for operator grants and Google's caps, and §7 still hold.

## 0. Short answer

| | SMS | RCS |
|---|---|---|
| **What 100 crore a day needs** | 11,574 msg/s over 24 h; 25,253/s if all promotional (10:00–21:00); 34,722/s in a busy hour (3× average). Multiply by segments per message for TPS. | 11,574/s over 24 h; 18,519/s if all promotional (7:00–22:00); 34,722/s busy hour. One request per message. Plus ~2 delivery webhooks per message coming back. |
| **What Relay can process (measured, one 2-vCPU server, simulated operator)** | **10,736 msg/s** one campaign, **18,694** ten campaigns (live code `d0828a9`). Below 6,000/s through the single-message API (not clean at 6,000). | **308/s** one campaign, **2,976/s** ten campaigns sending; but only **~30–50 delivery webhooks/s** settled for the whole platform, falling as the table grows (unmerged `feat/rcs-scale` branch, same constants as live, fake carrier at 50 ms). |
| **What the operators allow (documented)** | Airtel: 500–600 TPS per connection (per bind or per account: unconfirmed), 1,000 max; binds unlimited, each approved. Jio, Vi, BSNL, VIDEOCON: **no figure in any document**. | Airtel IQ: 40 TPS per customer id by default; Airtel's email quotes 200–300/s, raisable further with Google's approval. Jio: at least 200 TPS per account. Vi: per account, value not published. TrustSignal: nothing documented. Google: promotional caps per user and per agent. |
| **What Relay is providing today** | The live database's connections (binds, `max_tps`, window) are not recorded in the repo; read them on the server. Health reports a carrier as up. No measured delivered-to-handset rate. | One account per carrier per environment; no rate limiter; a 429 is refunded, not retried. |
| **What can be sustained** | The lowest of: Relay (≈18,700/s), Σ binds × TPS ÷ segments, and each bind's window ÷ round trip. 100 crore in 24 h is within one server's measured rate **if** ~24–31 binds at 500 TPS exist, Airtel's TPS is per bind, each bind's window is at least 500 × round trip, and the traffic runs as two or more campaigns. Promotional 100 crore in 11 h is not: it needs ~25,000/s, above one server. | **Today at most about 13–21 lakh RCS messages a day fully settled** (webhook-bound, falling as the table grows). 100 crore needs the webhook fix, a rate limiter, many operator accounts or raises, and several promotional agents at HIGH reputation. |

## 1. What 100 crore a day means

| Window | Messages a second (calc) |
|---|---|
| Spread over 24 h (transactional, OTP) | 11,574 |
| SMS promotional only, 10:00–21:00 IST (11 h) | 25,253 |
| RCS promotional only, 7:00–22:00 (15 h) | 18,519 |
| Busy hour at 3× the average (assumed peak factor) | 34,722 |

- **SMS TPS = messages × segments.** A segment is 160 GSM-7 / 153 when split; 70 / 67 Unicode.
  At 1.3 segments a message (assumed; measure `messages.segments`), 24 h needs 15,046 TPS and
  the promotional window 32,828 TPS. Counting per part is the industry norm; Airtel has not confirmed it.
- **RCS has no segments**: one request = one message. But each message brings back webhooks:
  Google lists DELIVERED and READ per message, plus taps and replies. At ~2 per message,
  100 crore a day is ~23,000 webhooks/s on average (calc).
- **India context.** TRAI's quarterly figures put commercial SMS at about 250–273 crore a day, so
  100 crore is roughly 37–40% of it (`documentation/hardening-2026-12-20/india-volume-2026.md`).
  TRAI's Jul–Sep 2026 release (Press Release 158/2026) says 660.71 billion commercial SMS in the
  quarter, about 718 crore a day; that study flags it as a likely error until TRAI clarifies.
  No official RCS volume for India is published.

## 2. What Relay can process (measured)

All runs: local copy of production (OrbStack, 2 vCPU, 8 GB), a simulated operator. SMS runs:
fake SMSC answering in 30 ms, receipts after 2 s, 5% failures, 8 binds × window 100, `max_tps`
12,500 per bind. Real operators set lower TPS, so these show Relay's own ceiling, not a route's.

| Path | Live code `d0828a9` | Older code `41f56a0` | Unmerged `integration/hardening` | Source |
|---|---|---|---|---|
| SMS, one campaign | **10,736 msg/s** | 2,406–3,410 | 14,580 | throughput-study REPORT §11.3, §2.2; hardening REPORT §4 |
| SMS, ten campaigns | **18,694 msg/s** | 12,044–16,498; 15,121 sustained over 3 M | 22,196–22,280 | same |
| SMS, API single sends | not clean at 6,000/s on 2 vCPU (156,798 of 240,000 reached the operator) | clean at 6,000/s once, collapses at 7,500/s | 0 errors at 6,000/s, p50 39 ms | REPORT §11.3, §10.2; hardening REPORT §4 |
| RCS send, one / ten campaigns (fake carrier, 50 ms) | same constants: 16 in flight per campaign | — | **308 / 2,976 msg/s** (`feat/rcs-scale`, based on it) | rcs-baseline.md |
| RCS delivery webhooks, whole platform | same lookup | — | **~30–50/s**, p50 wait 11 s | rcs-baseline.md |

Why one campaign used to be slow: a page of 500 went to each bind one after another, so 8 binds ×
30 ms held a campaign to ~3,400/s. Since `d0828a9` every bind gets its share at once
(`internal/connector/smpp.go::SMPPRouter.Submit`).

CPU per message (measured on the hardening branch): about 77 µs end to end, API ~30 µs,
ClickHouse ~36 µs, Postgres ~11 µs (`documentation/rcs-scale-2026-12-20/capacity-500-crore.md`).
At 22,000 msg/s the databases, not the API, were the limit.

Per day (calc, live code, if routes keep up): one campaign alone 10,736/s ≈ 92.8 crore in 24 h;
ten campaigns 18,694/s ≈ 161 crore in 24 h, or 74 crore inside the 11-hour promotional window.

## 3. What each operator documents

### 3.1 Airtel SMS (SMPP)
- 500–600 TPS per connection; 1,000 max for very high traffic; binds: no limit, each approved;
  no SMS sandbox (Airtel's written answer). Whether "per connection" is per bind or per account:
  unconfirmed.
- Throttling: `submit_sm_resp` 88 = `ESME_RTHROTTLED` (SKV_THROTTLE_ERROR), 9020
  MSG_QUEUE_FULL; and **also as a delivery receipt**: REJECTD with err 88 or 20 (sheet
  ABMS_Submit_Err). Airtel retries internally (SKV 9029 "DLR retry JMS error", 9031 "Retry profile
  max limit reached"). Sheet: `documentation/airtel/source/Airtel SMS Error Code Sheet Updated.xlsx`.
- Not sent yet: the delivery-status code list and the SMPP interface document.

### 3.2 Airtel IQ RCS (`docs/Airtel IQ - RCS API Documentation.pdf`, v2.1)
- **40 TPS per customer id** by default, HTTP 429 above, raise by email (p.6). Airtel's email: 200–300/s,
  raised with Google's approval.
- One `msisdn` per send request; no bulk send (pp.29–35). Bulk capability check 500–10,000
  numbers (p.45).
- Webhooks SENT, DELIVERED, READ (each echoes the full message content), TTL revoke, INTERNAL_ERROR
  (validation only), RECEIVED, TEMPLATE_*, BILLING_CATEGORY_UPDATE, which **replaces** DELIVERED/READ
  on the first two messages of a conversation (p.61). **No delivery-failure event exists** (pp.63–65).
  Every event carries `billingCategory`, `conversationId`, `convStartTime`. Template variable values
  are capped at 30 characters (p.64).
- Brands and agents can be created by API (pp.68–79), so several agents per account are possible.
- Google quota: 429 RESOURCE_EXHAUSTED for reputation and business-hour limits; 200 testers (p.67).

### 3.3 Jio JBM RCS
- "A minimum of 200 TPS is allocated at an account level as default", divided among brands and
  assistants, raised in about 3 working days (Onboarding 3.3, p.10). Errors 9 and 28: account TPS
  exceeded; 6: a number's monthly limit used; 23: prepaid balance exhausted; 24: opted out (Guide
  v2.3, pp.32–33).
- No bulk send in the API (the portal's Campaign module is UI only). Batch capability: 500–10,000
  numbers per request, 600 requests a minute (p.38). OAuth token lasts 3,600 s (p.5).
- Webhooks from **38 listed source IPs** (pp.7–8; not 15).

### 3.4 Vi RBM (Dotgo) RCS (`docs/ViRBM_RCS_APIs_Ver_9.pdf`)
- Group 1 (send, single capability, revoke): account TPS, spikes up to +20% if the 30 s total holds;
  Group 2 (bulk capability): per minute. **Values not published**: ask rbm-support@virbm.in
  (pp.64–66). Token endpoint: 60 requests a minute per client (p.9).
- Most error codes come **inside the response body or a FAILED webhook, not as HTTP statuses**; going over the account TPS returns **HTTP 429** (pp.65–66) (p.18,
  pp.42–43): `rate_limit`, `message_limit` (monthly per user), `curfew_hrs`, `google_rate_limit`
  (the agent's limit **on that user**), `dnd_enabled`, `insufficient_balance`, `opted_out`,
  `rcs_disabled`, `charge_failure`. A throttled send can also come back as an async FAILED event.
- No list send: the rich_notification API takes one `to` and "will be deprecated soon" (pp.61–64).
  Bulk capability up to 10,000 (p.35). Status poll endpoint (pp.19–20).

### 3.5 TrustSignal (Sigmo) RCS
- **No API document in the repo.** Its rate limit, bulk size (`bulk_with_fallback`), 429 behaviour and
  webhook retries are open questions (`docs/TRUSTSIGNAL_REQUIREMENTS.pdf`, items 34–35, pp.4, 11, 13).
  It also names SMS endpoints `/v1/sms/multi` and `/v1/sms/params` (p.14). It sends through the same
  operators' RBM platforms, so its delivery rate is bounded by theirs.

### 3.6 Google RBM (the platform under every Indian RCS route)
- **No official per-agent send QPS is published.** Overload answer: `503 UNAVAILABLE`, not queued;
  retry with the same `messageId` (send guide). Batch capability: 500–10,000 numbers, 600 calls a
  minute, ~75% sampled (capabilities guide).
- India, promotional agents (agent use cases guide; release notes 4 Jun 2025, 7 Jan 2026,
  1 Apr 2026): new agents start LOW. Per user per 28 days: HIGH 8, MEDIUM 4, LOW 2 initial messages.
  Distinct users per 28 days: HIGH 30 crore, MEDIUM 2.5 crore, LOW 10 lakh. Initiate only 7 am–10 pm.
  Replies to user-initiated messages are exempt. No multi-use agents in India, so an agent is
  promotional or transactional. A cross-agent limit per Indian subscriber applies to LOW agents
  since 1 Apr 2026.
- TTL up to 15 days; undelivered messages are not billed.

### 3.7 VIDEOCON SMS
- No TPS, bind or window figure in any VIDEOCON file. The migration notes "up to 10" sessions per
  account (`db/migrations/00092_sessions_per_account.sql`). Its HTTP API (not used by Relay) batches:
  `multiSend` up to 100 numbers, `one2One` up to 1,000 pairs, and pushes delivery reports to a callback.

### 3.8 Jio, Vi, BSNL SMS
- **No document in the repo states their SMS TPS, binds or window.** None is published anywhere.

### 3.9 Corrections to `carrier-apis.md`
1. The Airtel .docx is v2.1, not v1.8 (only the "(1)" PDF is v1.8).
2. Jio lists 38 webhook source IPs, not 15.
3. Vi's error codes are body codes, not HTTP statuses (except HTTP 429 over TPS); `google_rate_limit` is the per-user cap.
4. Airtel's throttling also arrives as a REJECTD receipt (err 88 or 20), not only on submit.

## 4. Can provide, are providing, can use, can sustain

| | SMS | RCS |
|---|---|---|
| **Relay can provide** | 10,736 msg/s for one campaign, 18,694 for ten, on 2 vCPU (measured, simulated operator). Below 6,000/s through the single-message API. | ~3,000 sends/s for ten campaigns, but ~30–50 settled webhooks/s (measured on `feat/rcs-scale`, fake carrier). |
| **Relay is providing** | Whatever binds the live `connections` table holds (not recorded in the repo). | One account per carrier, no limiter, no 429 retry. |
| **Operators can use** | Airtel: 500–600 (1,000) per connection: × approved binds if per bind, 500 in all if per account (unconfirmed). Others: unknown until asked. | Airtel 40 per customer id by default (200–300 quoted by email); Jio ≥200 per account; Vi unpublished; Google promotional caps. |
| **Can be sustained** | min(Relay, Σ binds × TPS ÷ segments, window ÷ round trip per bind). | Today the webhook path: at most ~13–21 lakh fully settled messages a day (calc: 30–50 webhooks/s × 86,400 ÷ 2), falling as the table grows. |

## 5. SMS scenarios for 100 crore a day

Assumptions: single-part messages unless stated, 500 TPS per bind (Airtel's low figure), window
large enough (window ≥ TPS × round trip), live code on one 2-vCPU server.

| Scenario | Rate | 100 crore takes | Verdict |
|---|---|---|---|
| **One bind** at 500 TPS | 500/s | 2,000,000 s ≈ **23 days** | Impossible in a day. One bind carries 4.3 crore in 24 h, 2.0 crore in 11 h. |
| **One bind, default window 10**, Airtel answering in 100 ms | 100/s | ≈ 116 days | The window, not the TPS, is the cap. |
| **One campaign, many binds** | min(10,736, binds × 500) | at 10,736/s: 93,145 s ≈ **25.9 h** | Just over a day; needs ≥ 22 binds at 500 to reach Relay's ceiling. |
| **Ten campaigns, many binds** | min(18,694, binds × 500) | at 18,694/s: 53,494 s ≈ **14.9 h** | Fits 24 h (transactional). Needs ≥ 38 binds at 500. |
| **All promotional in 10:00–21:00** | needs 25,253/s | — | Above one server's measured 18,694/s: ~74 crore fits. Needs a second server (multi-node is not built) or a bigger one (core scaling not measured). |
| **Busy hour at 3×** | needs 34,722/s | — | Needs ~2 servers' worth; not possible on one. |
| **Many customer accounts (tenants)** | each tenant (per environment, shared by its keys) ≤ 25,000/s by default (`SEND_RATE_PER_SECOND`, Redis); campaigns not rate-limited per second | — | Tenants share the same binds in turn; no per-tenant share of a bind. 32 campaigns run at once (`CAMPAIGN_CONCURRENCY`). |
| **One operator account, many binds** | binds × TPS, if TPS is per bind | 24 h: 24 binds at 500 (31 at 1.3 segments); promotional: 51 (66); busy hour: 70 (91) | Airtel approves each bind. |
| **One operator account, TPS per account** | 500/s total whatever the binds | ≈ 23 days | If Airtel's figure is per account, 100 crore needs 24–70 accounts. **Ask Airtel.** |
| **Many operators** | Σ of each operator's binds | — | Jio, Vi, BSNL SMS terms are unknown; an Indian SMSC terminates off-net, so the split is commercial. |

Binds needed (calc, +25% headroom, 1.3 segments): 24 h ≈ 38 at 500 TPS or 19 at 1,000; promotional
11 h ≈ 83 / 42; busy hour ≈ 113 / 57.

## 6. RCS scenarios for 100 crore a day

| Scenario | Rate | Verdict |
|---|---|---|
| **One campaign** | 308/s measured (16 requests in flight ÷ 50 ms); ~160/s at 100 ms | 100 crore takes ~38 days at 308/s. |
| **Ten campaigns** | 2,976/s measured | 25.7 crore sends a day, but only ~26–43 lakh webhooks a day get settled. |
| **Webhooks** | ~30–50/s for the whole platform, falling as the table grows | The real cap: each webhook makes two ClickHouse lookups, one after another, in one settler: the carrier ref (`internal/store/messages.go::FindMessageByCarrierRef`, helped only by a bloom-filter skip index, `db/clickhouse/003_carrier_ref_index.sql`), then the message's state (`LoadMessageState`). 100 crore needs ~23,000/s on average. |
| **nginx at the door** | 30 requests/s per source IP, burst 60, and 100 open connections per IP, for carrier webhooks (no API key) | Jio's 38 IPs allow at most ~1,140/s from Jio (calc). With webhooks held ~11 s each today, 100 connections allow only ~9/s per IP. Must be exempted or raised. |
| **One Airtel customer id** | 40 TPS default; 200–300 quoted by email | 24 h: 290 ids at 40, 39–58 at 300–200; promotional 15 h: 463 ids at 40, 62–93 at 300–200. |
| **One Jio account** | ≥ 200 TPS | 24 h: 58 accounts; 15 h: 93 accounts; or one raised account. |
| **One account per carrier (Relay today)** | `ReloadRCSConnections` keeps one active account per carrier per environment | Many accounts need a multi-account router: not built. |
| **Promotional, one agent** | LOW: 10 lakh users × 2 per 28 days ≈ 20 lakh messages per 28 days | 100 crore promotional a day = 2,800 crore per 28 days: ≥ 12 HIGH agents at both caps (30 crore users × 8), 280 MEDIUM, 14,000 LOW. |
| **Transactional / OTP** | Google's caps apply to promotional agents | Bounded by TPS, accounts and webhooks only. |
| **Over the limit** | Airtel/Jio 429, Vi HTTP 429 or a FAILED webhook, Google 503 | Relay does not slow down: every request over the limit is refunded as `carrier_throttled` and never retried; needs a per-account limiter and retry with backoff. |

## 7. What goes to the operator, what comes back, what the customer sees

### 7.1 SMS
- **Out (per segment):** a `submit_sm` with the header as source (TON 5, alphanumeric), the number
  (TON 1 / NPI 1), `data_coding` GSM-7 (0) or UCS-2 (8), a UDH and `esm_class` 0x40 for long
  messages, `registered_delivery` 1, and the DLT TLVs entity id 0x1400, template id 0x1401 and chain
  hash 0x1402 when `DLT_TM_CHAIN` is configured (`internal/connector/smpp.go::smppParts`, `DefaultSMPPProtocol`). No validity period
  is sent. The bind logs in with system id, password and system type (`dialSMPP`).
- **Back:** `submit_sm_resp` with the operator's message id (kept for segment 1 as the carrier ref,
  mapped in ClickHouse `message_refs` for 50 h) or an error status; later a `deliver_sm` receipt:
  Relay reads `id`, `stat`, `err`, `submit date`, `done date` (`parseDeliveryReceipt`). Only `DELIVRD`
  is delivered; anything else is undelivered and refunded with code `STAT:err` (`Settler.receipt`).
- **Not used yet:** `sub`, `dlvrd`, the receipt's `text`, the TLVs `receipted_message_id`,
  `message_state`, `network_error_code`; receipts for segments 2 and later (logged as unmatched).
- **Risk:** an intermediate receipt (ACCEPTD, ENROUTE) would be settled as a failure and refunded.

### 7.2 RCS
- **Out:** one HTTPS request per message: Airtel `customerId, subAccountId, agentId, msisdn,
  templateId, templateVariableData, ttl`; Jio plain text with Relay's id as `messageId`; Vi a template
  code and parameters; TrustSignal `to, template_id, rcs_variables, ttl`
  (`internal/connector/rcs_*.go`). Capability checked once per page (`internal/sending/legs.go`).
- **Back:** a request id (Airtel `messageRequestId`, TrustSignal `transaction_id`) or Relay's own id;
  then webhooks at `/v1/carrier-webhooks/rcs/{vendor}/{token}`: DELIVERED or READ → delivered;
  FAILED, TTL → undelivered (`internal/connector/rcs_webhook.go`).
- **Not used yet:** Airtel SENT and BILLING_CATEGORY_UPDATE and its billing fields. Because Airtel sends BILLING_CATEGORY_UPDATE **instead of** DELIVERED/READ on the first two messages of a conversation, those messages are never marked delivered: they expire, are refunded and show as failed; Jio
  SEND_MESSAGE_SUCCESS; TrustSignal clicks and its error text; capability feature lists.

### 7.3 Stored
- ClickHouse `messages` (a new row version per change): status, segments, cost, carrier, route,
  carrier ref, error code and class, created / sent / delivered / read times, the receipt fields
  (`dlr_*`); the text is never stored for an OTP. `message_events` 90 days (`db/clickhouse/012_server_log.sql`); hourly rollups kept.
  Each tenant keeps messages 30–365 days.
- Postgres `wallet_ledger`: a hold (`charge`) per message, page or API batch; refunds batched per tenant, currency and campaign (~0.7 B a message measured).
- About 239 bytes per message in ClickHouse on realistic traffic (≈239 GB a day at 100 crore); the
  unmerged storage fixes bring it to ~145–165 (`documentation/hardening-2026-12-20/storage-fixes.md`).
  Postgres adds up to ~1 KB per message for tenants with webhooks and idempotency keys.

### 7.4 Shown to the customer
- `POST /v1/messages` answers 202 with id, status (queued, sent or rejected), segments and cost.
- `GET /v1/messages/{id}`: status queued, sent, delivered, rejected or failed; error code and class; a
  plain-language failure (title, fix, retryable, the raw provider code except for OTPs); a timeline
  that includes a "read" step when the handset reported one.
- Webhooks to the customer: only `message.delivered`, `message.failed` and `message.inbound`, signed;
  their `status` is Relay's internal state name (e.g. `carrier_rejected`), not the contract word.
- Dashboard: message logs, campaign progress (live nudges over SSE), analytics by carrier, errors and
  latency.
- Hidden from customers, shown to platform staff: carrier, route, carrier ref, the receipt fields
  (`dlr_*`), the raw receipt, the text.
- Known gaps: the `customer_visible` flag on failure reasons is never applied; `providerMessageId`
  is filled for WhatsApp only.

## 8. Each technology at 100 crore

| Technology | Where | Why | Throughput and limit |
|---|---|---|---|
| nginx + certbot | host, the only public door | TLS, cheap limits | API keys are not limited by nginx; carrier webhooks are: 30/s per IP, burst 60 (`deploy/nginx/relay-api.conf`). |
| Go `control-api`, one process | Docker on one server | no network hops inside | 10,736–18,694 msg/s on 2 vCPU (measured); ~30 µs CPU a message. No second process: multi-node is not built. |
| gosmpp binds | inside the process | the operators' protocol | each bind min(`max_tps`, window ÷ round trip); window default 10. |
| HTTPS clients | inside the process | the RCS vendors' APIs | one shared keep-alive client since `d0828a9`; 16 requests in flight per campaign. |
| Postgres 16 | container | money in transactions | ~11 µs a message; the ledger and webhook rows are the growth risk. |
| ClickHouse 24.8 | container | huge append-only tables | ~36 µs a message, the biggest database cost; ~239 B a message; each RCS webhook makes two lookups one after another. |
| Redis 7 | container | rate limits, pub/sub | per-tenant API budget 25,000/s by default; fails open; pool of 128. |
| Local disk | `/var/lib/relay` | crash safety | send journal and receipt log, fsynced before answering or acknowledging. |
| Kafka | **not used** | — | Adapters exist on the unmerged `integration/hardening` branch, off by default; node roles are refused (`documentation/hardening-2026-12-20/multinode-kafka.md`). |

## 9. What to ask the operators as throughput grows

**SMS (every operator; Airtel has answered only the first part):**
1. TPS per bind, and any cap per account across binds.
2. Does each segment count? Do delivery receipts on a TRX bind count?
3. Window (outstanding `submit_sm`) allowed per bind.
4. How many binds per account, lead time to approve each, and to move to 1,000 TPS.
5. Delivery-status codes (`stat`, `err`), and one receipt per segment or per message?
6. Should MSG_QUEUE_FULL (9020) be retried? Is throttling ever sent as a receipt (Airtel: yes)?
7. A second SMSC address for failover; TLS; source IP allowlist.
8. The SMPP interface document (TLV tags, receipt format, `system_type`).

**RCS (every operator):**
1. TPS per account / customer id / agent; can several accounts be held and do they add up?
2. Do capability checks and template calls share the send TPS?
3. The ceiling Google will approve and how long it takes.
4. A bulk send (many recipients per request), and its size.
5. Webhooks: rate, batching, retries, signing, source IPs (to raise nginx's per-IP limit).
6. Promotional tiers: how an agent moves from LOW to HIGH; per-user and cross-agent caps.
7. For TrustSignal: everything (TPS per key, bulk size, 429 and Retry-After, which operators' TPS sits behind it).

## 10. What Relay must build before 100 crore

1. Settle RCS webhooks by carrier ref through `message_refs`, in batches, not two lookups one at a time (today ~30–50/s for the platform).
2. A per-account RCS rate limiter and retry with backoff on 429/503.
3. Several RCS accounts per carrier, and a router across them.
4. nginx: exempt or raise the carrier-webhook limit.
5. Set each SMS bind's window to the operator's allowance (a per-row setting today), and build a TPS-weighted bind choice.
6. Intermediate receipts (ACCEPTD, ENROUTE) and per-segment receipts handled.
7. A second server (multi-node), or a measured bigger one, for promotional peaks.
8. A bulk send endpoint for API customers.
