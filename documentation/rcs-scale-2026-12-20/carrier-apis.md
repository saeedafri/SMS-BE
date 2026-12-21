# What the carriers' own documents allow: RCS and SMS capacity for 100–500 crore/day

Written 20 Dec 2026, read-only. Sources are the vendor documents in this repo, Airtel's written reply of 20 Dec 2026,
and Relay's code on branch `integration/hardening` (worktree `.worktrees/rcs-scale`, commit 2d5ef6b). No external API
was called. "PDF p.N" is the PDF page index, which for some vendor PDFs differs from the printed page number.

**Targets.**

| Daily volume | Average msg/s (24 h) | Busy hour (3× average) | Promo SMS only, 10:00–21:00 (11 h) | Promo RCS only, 7:00–22:00 (15 h) |
|---|---|---|---|---|
| 100 crore (1 bn) | 11,574 | 34,722 | 25,253 | 18,519 |
| 500 crore (5 bn) | 57,870 | 173,611 | 126,263 | 92,593 |

Capacity to request = msg/s × segments per message (SMS only) × 1.25 headroom. Planning value used here: **1.3 segments per
SMS** (inferred, not measured; replace it with the real figure from `messages.segments`).

---

## 0. Verdict in five lines

1. **No document in the repo offers a bulk/batch RCS send.** Airtel, Jio, Vi and Google all take one recipient per HTTP
   request. TrustSignal has **no API document in the repo at all**, and its rate limit and bulk size are open questions.
   So the RCS ceiling is the TPS each carrier grants, multiplied by the number of accounts you hold.
2. **The documented defaults are small.** Airtel IQ gives 40 TPS per customer id by default. Jio JBM gives at least
   200 TPS per account. Vi does not publish its value. Airtel's reply says 200–300 msg/s per RCS connection,
   raised with Google's approval. 500 crore/day of RCS needs about 217,000 requests/s in the busy hour, which means
   hundreds of carrier accounts or agents at those rates, or negotiated raises.
3. **For promotional RCS the binding limit is Google's, not TPS.** In India a user can get 2, 4 or 8 promotional
   messages per agent per 28 days (LOW, MEDIUM, HIGH reputation). An agent can reach 1 M, 25 M or 300 M distinct users
   per 28 days, and sending is allowed only 7 am–10 pm. A new agent starts LOW: about 2 M promotional messages per
   28 days. 500 crore/day of promotional RCS therefore needs at least ~59 agents at HIGH tier, each at its cap.
   Transactional and OTP traffic is exempt from these caps.
4. **SMS is reachable.** Airtel says 500–600 TPS per SMPP connection (1,000 maximum) and no fixed limit on binds, with
   approval needed for each. 500 crore/day needs about 282k submit_sm/s in the busy hour at 1.3 segments, which is
   about 280–565 binds across operators. Relay's per-bind ceiling is window ÷ response time, and the default window of
   10 caps a bind at 100–333/s. Raise the window to 64–128 on every bind.
5. **Relay is the cap on RCS today, before the carriers.** One request per message, 16 in flight per campaign, at most
   one account per carrier, and a 429 becomes a failed and refunded message instead of a retry. Every delivery report
   also runs a ClickHouse lookup, and nginx allows only 30 webhooks/s per carrier IP.

---

## 1. Definitions in plain words

| Term | Meaning |
|---|---|
| **TPS** (transactions per second) | The number of requests an operator accepts per second. On SMPP, one `submit_sm` is one transaction, and a long SMS split into 3 segments costs 3. On an RCS HTTP API, one HTTP request is one transaction, including capability checks if the operator counts them (ask). Operators enforce it per bind, per account, or both. |
| **MPS** (messages per second) | What a customer means by speed: whole messages. MPS = TPS ÷ segments per message on SMS, and MPS = TPS on RCS, because no carrier here has a bulk send. |
| **Bind / session / connection** | One logged-in SMPP TCP session to the operator's SMSC (system_id + password). An operator *account* can hold many binds. Each bind has its own TPS and window. "Connection" in Airtel's reply means a bind. |
| **TX / RX / TRX** | Bind types. **TX** (transmitter) only sends. **RX** (receiver) only gets delivery receipts and inbound messages. **TRX** (transceiver) does both on one session. Relay defaults to TRX (`smpp.go:45-48`). A TRX bind's delivery receipts share the session with the submits. |
| **Window** | How many `submit_sm` may be sent without an answer (`submit_sm_resp`) yet. A bind can never go faster than window ÷ response time: window 10 with 30 ms responses is 333/s, and with 100 ms responses it is 100/s, whatever TPS the operator granted. |
| **Account-level TPS** | A cap across all of an account's binds or agents. Jio RCS: "200 TPS at an account level … divided amongst the brands and assistants". Airtel RCS: "40 TPS per customer ID". Adding binds or agents under the same account does not raise it. |
| **Segment** | One SMS PDU: 160 GSM-7 characters or 70 UCS-2 (Hindi) characters, or 153/67 when concatenated. Each segment is a separate `submit_sm`, counts against TPS and is billed. Relay takes one TPS token per segment (`smpp.go:575`, `:642-668`). |
| **DLR** | Delivery receipt. For SMS it is a `deliver_sm` on an RX or TRX bind, possibly one per segment (ask). For RCS it is a webhook: 2–3 per message (sent, delivered, read). |
| **enquire_link** | An SMPP keep-alive. Relay sends one every 30 s by default (`00039_operator_connections.sql:32`); an unanswered one ends the bind. |
| **ESME_RTHROTTLED (0x58) / ESME_RMSGQFUL (0x14)** | "Too fast" and "queue full" answers to a submit. Relay retries both up to 6 times, backing off 250 ms → 4 s (`smpp.go:702-740`). Airtel's own sheet uses 88 (= 0x58, "SKV_THROTTLE_ERROR") and a private **9020 MSG_QUEUE_FULL**, which is *not* 0x14, so Relay treats it as a final refusal. |
| **DLT scrubbing** | TRAI's check of PE id, template id, header and the PE-TM chain hash on every Indian SMS. Done by the operator, inline. Failures come back as REJECTD receipts (Airtel 6xx/8xx, VIDEOCON 5xxx/6xx). It adds latency, which raises response time and so lowers window ÷ response time. |
| **Promotional window** | SMS: 10:00–21:00 IST (`compliance/india.go:168`; VIDEOCON code 651 "Block promo hours (9PM to 10AM)"). RCS promotional on Jio/Google: 7 am–10 pm (JBM onboarding 3.3, PDF p.7). |

---

## 2. Operator capacity matrix (SMS and RCS)

"Required" is for **500 crore/day, busy hour, with 25% headroom**, split by operator subscriber share. The shares are
**inferred, approximately TRAI wireless subscriber shares for 2025 (Jio ~41%, Airtel ~34%, Vi ~17%, BSNL/MTNL ~8%)**.
No TRAI figure is in the repo and none was fetched, so check them against the latest TRAI monthly report. SMS
traffic need not follow subscriber share, because an Indian operator's SMSC terminates off-net. The split is a
commercial choice. For RCS the agent must be launched on each user's carrier.

| Operator · channel | What the operator documents or claims | Source | What Relay can do today | Required for 500 cr/day (busy hour, +25%) | Gap and what to ask for |
|---|---|---|---|---|---|
| **Airtel · SMS (SMPP)** | 500–600 TPS per connection, 1,000 max "for very high traffic". No fixed limit on binds, but each needs approval. No SMS sandbox. Throttle answer: 88 (0x58) SKV_THROTTLE_ERROR, plus 9020 MSG_QUEUE_FULL | Airtel reply to Relay, 20 Dec 2026; `documentation/airtel/source/Airtel SMS Error Code Sheet Updated.xlsx`, sheet SKV rows 14 and 20 | Per bind min(max_tps, window ÷ RTT). Default window 10 → 100–333/s. Measured 22,280 msg/s per 2-vCPU node with 8 binds × window 100 against a fake 30 ms SMSC (`documentation/hardening-2026-12-20/REPORT.md:69`) | ~95,900 submit_sm/s (34% × 173,611 × 1.3 × 1.25) = **192 binds at 500 TPS or 96 at 1,000** | Ask for the TPS per bind *and* any account-level cap. Ask for the window per bind (need ≥ TPS × RTT, e.g. 600 × 0.1 s = 60). Ask whether DLRs come per segment, whether DLRs are rate-limited on TRX, whether 9020 should be retried, and for the delivery-status code list (not supplied yet) |
| **Airtel · RCS (Airtel IQ API)** | **Document:** "baseline throughput of 40 TPS per customer ID", 429 above it, raise by email. **Reply:** 200–300 msg/s per connection, "can be increased based on approval from Google". RCS test environment available | *Airtel IQ – RCS API Documentation v2.1*, PDF p.6; Airtel reply, 20 Dec 2026 | One account per carrier (`rcs_router.go:22-25`, `api/rcs_connections.go:159`). 16 requests in flight per campaign. No rate limiter; 429 is final | ~73,800 req/s = **1,845 customer ids at 40, or 246 at 300** | See §4.2 to reconcile 40 vs 200–300. Ask what the unit is (customer id, sub-account, agent), whether capability checks count, the ceiling Google will approve, and whether webhooks are rate-limited |
| **Jio · SMS** | **No Jio SMS document in the repo** | — | Same as Airtel SMS | ~115,700 submit_sm/s = **232 binds at 500, 116 at 1,000** | Ask for the whole SMPP profile: TPS per bind, binds per account, window, account cap, throttle codes, DLR per segment |
| **Jio · RCS (JBM)** | "A minimum of 200 TPS is allocated at an account level as default", divided among brands and assistants, raised in about 3 working days. Errors 9 and 28: TPS exceeded. Error 6: a number's monthly message limit is used up. Batch capability: 600 req/min, 500–10,000 numbers each. Token lasts 3,600 s. Promotional caps per reputation tier | *JBM Account onboarding & Assistant creation 3.3*, PDF p.10 (TPS), pp.7-8 (caps); *Jio BM User and API Integration Guide v2.3*, PDF p.5 (token), pp.32-33 (errors), p.38 (batch) | Same as Airtel RCS. All assistants' tokens sit behind one mutex (`rcs_jio.go:282-284`) | ~89,000 req/s = **445 accounts at 200**, or a raise | Ask for an account TPS of about 90k (or the most they give), whether TPS is per account or per assistant, whether capability batches count, and their webhook retry policy |
| **Vi · SMS** | **No Vi SMS document in the repo** | — | Same | ~48,000 submit_sm/s = **96 binds at 500, 48 at 1,000** | Same questions as Jio SMS |
| **Vi · RCS (ViRBM / Dotgo)** | Group 1 TPS per account (send, single capability, revoke), with spikes up to +20% if the 30 s average holds. Group 2 TPM for bulk capability. **The value is not published**: "contact rbm-support". Token endpoint: 60 req/min per client. Codes `rate_limit` 429, `message_limit` 429 (monthly), `curfew_hrs` 403 | *ViRBM_RCS_APIs_Ver_9.pdf* PDF pp.64-66 (printed 40-42), p.9 (token), p.18 (codes) | Same. The token mutex is taken on every call (`rcs_vi.go:199-206`) | ~36,900 req/s = **185 accounts at 200 TPS** (assumed) | Ask for the account's Group 1 and Group 2 values, the curfew hours, and the monthly per-user limit |
| **VIDEOCON · SMS** | No TPS, bind or window figure in any VIDEOCON file. Relay's migration notes "VIDEOCON: up to 10" sessions per account (source not in the repo). HTTP API (not used): `multiSend` up to 100 MSISDNs, `one2One` up to 1,000 message–recipient pairs per call; the response carries `pdu` (segments) | `documentation/videocon/source/API_Document.docx`; `db/migrations/00092_sessions_per_account.sql:3-8`; `documentation/videocon/README.md` | Live today on SMPP. Same per-bind formula | Any share you give it (an aggregator route, not a subscriber network) | Ask for TPS per session, the window, the account cap, and the `submit_sm_resp` code list (0x809 is unexplained) |
| **BSNL/MTNL** | No documents. BSNL has no RCS API (`docs/RCS_GO_LIVE_TRUSTSIGNAL.md:10`) | — | No bind configured | SMS ~22,600 submit_sm/s = 46 binds at 500. RCS: none, so these users fall back to SMS | Route through another operator's SMSC, or request binds |
| **TrustSignal / Sigmo · RCS** | **Nothing documented in the repo.** The two "TrustSignal" PDFs are something else (see §3.1). Rate limit, bulk size (`bulk_with_fallback`), webhook retries, IPs and signing are all open questions #34–40 | `docs/TRUSTSIGNAL_REQUIREMENTS.pdf` PDF p.4 (items 34–35), p.11, p.13 | Live. One `POST /api/v1/rcs/with_fallback` per message (`rcs_trustsignal.go:197`). No capability lookup | All of RCS if it carries everything: ~217,000 req/s, or less if bulk exists | Get it in writing: TPS per API key, bulk recipients per request, burst, 429 behaviour, which operators' TPS sits behind them, webhook batching and retries |
| **Google RBM (direct, test only)** | No Google document in the repo. Airtel's p.67 quotes Google's 429 RESOURCE_EXHAUSTED "including quotas associated with reputation model and business times in India" and a 200-tester limit | Airtel IQ v2.1, PDF p.67 | Test agents only (`rcs_google.go:29-37`) | Not a production route in India | — |

### Count of binds and accounts to request

SMS uses 1.3 segments per message. RCS counts one request per message. All figures are busy hour with 25% headroom.

| | 100 crore/day | 500 crore/day |
|---|---|---|
| **SMS submit_sm/s, all operators** | 56,424 (avg +25%: 18,808) | 282,118 (avg +25%: 94,039) |
| Binds at 500 TPS / at 1,000 TPS | 113 / 57 | 565 / 283 |
| Jio · Airtel · Vi · BSNL binds at 500 TPS | 47 · 39 · 20 · 10 | 232 · 192 · 96 · 46 |
| **RCS requests/s, all operators** | 43,403 (avg +25%: 14,468) | 217,014 (avg +25%: 72,338) |
| Airtel customer ids at 40 / at 300 | 369 / 50 | 1,845 / 246 |
| Jio accounts at 200 TPS | 89 | 445 |
| Vi accounts at 200 TPS (assumed rate) | 37 | 185 |
| Relay nodes, SMS (22,280 msg/s per 2-vCPU node, DB-bound) | ~2 for the busy hour, plus a separate DB tier | ~8 for the busy hour, plus a separate DB tier (inferred from one measurement) |
| Relay nodes, RCS today (512 in flight ÷ 0.15 s ≈ 3,400 req/s) | ~13 | ~64. After the fixes in §6, CPU sets the limit: ~59 µs a request (`rcs_http.go:11-16`), ≈17k req/s per core |

Per-bind check on Relay's side: a bind reaches its TPS only if **window ≥ TPS × response time**. 600 TPS at 50 ms needs
a window of 30, and 1,000 TPS at 100 ms needs 100. The schema default is `window_size 10` (`00039_operator_connections.sql:31`),
which caps a bind at 100/s if the operator answers in 100 ms. Set the window on every bind to what the operator allows.

---

## 3. RCS per carrier

### 3.1 TrustSignal (Sigmo)

**The repo holds no TrustSignal API document.** What the file names suggest is wrong:

- `docs/RCS Messagin.._260913010618.pdf` is a **Postman runner log against Jio JBM** from 21 Jul 2025, not TrustSignal.
  Its hosts are `tgs.businessmessaging.jio.com` and `api.businessmessaging.jio.com`. **It holds a Jio client_id and
  client_secret in plain text** (PDF p.1-2): rotate them. Useful latency evidence: token 38 ms, send 124 ms (a 401),
  account-bots 237 ms (PDF p.2-5).
- `docs/RCS Template Management API _17 (1).pdf` is **Vi/Dotgo's template API** (`{serverRoot}/directory/secure/api/v1/bots/{botId}/templates`,
  "Copyright Dotgo", version history to v16, Dec 2024). It answers `429 Too Many Requests` (e.g. PDF p.15) but states
  no rate.
- `docs/TRUSTSIGNAL_REQUIREMENTS.pdf` is **Relay's own checklist for the call**. It names the unknowns: item 34 "Max
  recipients per bulk call", item 35 "Rate limit and response above it" (PDF p.4). It mentions `bulk_with_fallback`,
  "max recipients per bulk_with_fallback call" (PDF p.13), and asks for rate limits per API, the answer above the
  limit (429? Retry-After?), webhook IPs, HMAC signing, and webhook retries and duplicates (PDF p.11).

| Item | What we know | Source |
|---|---|---|
| Single send | `POST https://rcsapi.trustsignal.io/api/v1/rcs/with_fallback?api_key=…` with `{to, template_id, rcs_variables, ttl}`. The answer is `{success, result.transaction_id}` | Relay code `rcs_trustsignal.go:177-212`, learnt from live sends |
| Bulk send | `bulk_with_fallback` exists by name only. Size and shape unknown | requirements PDF p.13 |
| Rate limit, 429, burst, raises | Unknown | requirements PDF p.4, p.11 |
| Auth | A static API key in the query string | `rcs_trustsignal.go:22-23, 130` |
| Webhooks | `rcs_message` with status `delivered`, `read`, `nonrcs`, `failed`, `click`; `rcs_fallback_status`; `rcs_template`; `rcs_user_response`; `rcs_bot`. **About 2 per message** (delivered, then read if read). Batching, retries, signing and required response time are unknown | Relay's parser and fixtures, `rcs_webhook.go:400-465`, `rcs_trustsignal_test.go:248-277` |
| Correlation | `transaction_id`. Custom `pr1`–`pr5` parameters exist, but how to send them is unknown | requirements PDF p.13 |
| Capability check | None, single or bulk | requirements PDF p.13; `rcs_trustsignal.go:61-67` |

**What TrustSignal's "hundreds of crores in seconds" can mean (inference, not from a document).** TrustSignal sends
through the same Jio, Airtel and Vi RBM platforms, so its *delivery* rate is bounded by the TPS of the carrier accounts
behind it and by Google's reputation caps. "In seconds" most likely means **accepting** a bulk job into its own queue:
one request carrying many recipients, answered at once, then drained at carrier pace. Ask them for the drain rate,
not the accept rate.

### 3.2 Airtel IQ

Document versions: the **unnumbered PDF is v2.1 (79 pages)** and reads fine with pypdf.
`docs/rcs-carrier-integration.md:9-11` calls it corrupt, which it is not. The "(1)" copy and the docx are v1.8
(54 pages). Page numbers below are v2.1.

| Item | Detail | Page |
|---|---|---|
| Single send | `POST https://www.iqconversation.airtel.in/gateway/airtel-xchange/conversation-message-acceptor/v1/rcs/message/send` with `{customerId, subAccountId, agentId, msisdn, templateId, templateVariableData{textVariables, mediaUrl, mediaId, cardTitleVariables, cardDescriptionVariables, actionUrlVariables, carouselCardVariablesMap}, ttl}`. The answer is `{messageRequestId, status:"INITIATED"}` | PDF pp.29-35, p.52 |
| Bulk send | **None.** One `msisdn` per request | PDF pp.29-35 |
| Rate limit | "By default, all new accounts are allocated a baseline throughput of **40 TPS per customer ID**." Excess gets HTTP 429 `{"message":"API rate limit exceeded"}`. Raise it by emailing IQservicesupport@Airtel.com "with your estimated traffic volumes". No burst rule | PDF p.6, p.66 |
| Google quota | 429 RESOURCE_EXHAUSTED when an agent exceeds quota, "including quotas associated with reputation model and business times in India" | PDF p.67 |
| Auth | Static Basic credentials, never expire. Optional HMAC-SHA256 with `X-Timestamp`. Optional AES-256 payload encryption. IP allowlisting both ways. The workflow APIs use a separate bearer token (`expiresIn`) | PDF p.5-6, p.68 |
| Template limits | Text 2,500 characters, at most 15 variables, at most 11 suggestions, carousel 2–10 cards | PDF p.11 |
| Webhooks | Events `SENT`, `DELIVERED`, `READ`, `TTL_EXPIRATION_REVOKED` / `_REVOKE_FAILED`, `INTERNAL_ERROR` (validation), `RECEIVED` (inbound), `BILLING_CATEGORY_UPDATE`, `TEMPLATE_APPROVED` / `_REJECTED`. **2–3 per message**, and each **echoes the full message content**: the SENT sample is ~1.2 KB of JSON without whitespace. One event per POST. No signature, retry schedule or response deadline documented. The URL is registered by email | PDF pp.53-65 |
| Capability check | Single: `GET …/rcs-content-manager/v1/rcs/capabilities` with a JSON body `{phoneNumber, agentId}`. Bulk: `GET …/rcs-content-manager/v1/rcs/users/reachability` with `{agentId, users[]}`, **min 500, max 10,000 unique**. Returns `reachableUsers` and sample counts | PDF pp.44-46 |
| Sandbox | RCS test environment: yes. SMS: no | Airtel reply, 20 Dec 2026 |

### 3.3 Jio JBM

| Item | Detail | Page |
|---|---|---|
| Single send | `POST https://api.businessmessaging.jio.com/v1/messaging/users/{E.164}/assistantMessages/async?messageId=…&assistantId=…` with `{content:{plainText | richCardDetails | contentInfo, suggestions}, messageTrafficType?, ttl | expireTime}`. `messageId` up to 150 characters, caller-chosen, idempotent. The answer is 201 `{success, messageId}`, then `SEND_MESSAGE_SUCCESS` or `_FAILURE` on the webhook | Guide v2.3 PDF p.9, p.30-31; `docs/Jio_JBM_API_reference.md:22-37` |
| Bulk send | **None in the API.** The portal has a Campaign module (UI, not API) | Guide; *JBM Product Guide 1.3* PDF p.3 |
| Rate limit | At least **200 TPS per account** by default, split across brands and assistants, raised in about 3 working days via JBM.CustomerSuccess@ril.com "subject to the shared volumes". Errors **9** "Account Level TPS limit Exceeded" and **28** "Account configured TPS exceeded / Default Account TPS exceeded" | Onboarding 3.3 PDF p.10; Guide PDF pp.32-33 |
| Promotional rules (Google) | Promotional only 7 am–10 pm, every day. **4 A2P messages per assistant per user per month** (HIGH 8, MEDIUM 4, LOW 2), and 2 more per user reply. Distinct users per 28 days: **LOW 1 M (default for new assistants), MEDIUM 25 M, HIGH 300 M**. Over the cap: 429 RESOURCE_EXHAUSTED. OTP and transactional are exempt from the reach caps | Onboarding 3.3 PDF pp.7-8 |
| Auth | OAuth client_credentials, `GET https://tgs.businessmessaging.jio.com/v1/oauth/token?…` with the secret in the query string. **Token lasts 3,600 s.** No token rate limit documented | Guide PDF p.5, p.8 |
| Webhooks | `STATUS_EVENT` (`SEND_MESSAGE_SUCCESS` / `_FAILURE`), `USER_EVENT` (`MESSAGE_DELIVERED`, `MESSAGE_READ`, `SUBSCRIBE`, `UNSUBSCRIBE`), `SERVER_EVENT` (TTL revoke), `USER_MESSAGE`. **Up to 3 per message**, ~300 B each. One per POST. Sent from 15 listed source IPs. No signature or retry documented | Guide PDF p.7 (IPs), p.31, pp.40-43 |
| Capability check | Single: `GET /v1/messaging/users/{phone}/capabilities`. Batch: `POST /v1/messaging/usersBatchGet` with `{phoneNumbers[]}`, **500–10,000 per request, 600 requests/min** ("as per Google guidelines"), so at most ~100,000 numbers/s | Guide PDF pp.36-39 |
| Testers | 20 test requests per day per assistant, 200 testers at most | Product Guide PDF p.12 |

### 3.4 Vi RBM (Dotgo)

| Item | Detail | Page |
|---|---|---|
| Single send | GSMA style: `POST https://api.virbm.in/rcs/bot/v1/{botId}/messages/async` with `{RCSMessage, messageContact:{userContact}}` → 202 `{msgId, status:"pending"}`. Google style: `POST {serverRoot}/v1/phones/{msisdn}/agentMessages/async?botId=…&messageId=…`, caller-chosen id. Templates go through either with the template code | PDF p.10-12, p.37 |
| Bulk / template send | **None for lists.** The Rich Notification API `POST https://api.virbm.in/rcsmessage/api/rich_notification` takes **one `to`** ("will be deprecated soon"), though its 200 text says "audience list has been accepted" | PDF pp.61-64 |
| Rate limit | **Group 1** (send, single capability, revoke): account TPS; spikes up to +20% allowed if the 30 s total stays ≤ TPS × 30. **Group 2** (bulk capability): requests/min. "Configured and enforced at account level". **The value is not in the document** (ask rbm-support@virbm.in). 429 body: "Number of API requests allowed per second exceeded" | PDF pp.64-66 |
| Other limits | `message_limit` 429 (monthly per-user limit), `curfew_hrs` 403, `google_rate_limit` (agent's reach cap), `dnd_enabled` 423 | PDF p.18, p.42-43 |
| Auth | OAuth client_credentials at `https://auth.virbm.in/auth/oauth/token`. **The token endpoint is limited to 60 requests/min per client** (one client ≈ one bot). Lifetime not stated | PDF p.9 |
| Webhooks | GSMA `messageStatus` (`sent`, `delivered`, `displayed`, `failed`, …), or a Google Pub/Sub-shaped envelope with base64 `data`. "The Chatbot shall always return a 200 OK". **~2–3 per message**, one per POST. No signature or retry documented. A status poll exists: `GET /bot/v1/{botId}/messages/{msgId}/status` | PDF p.20, p.32-33, p.54-56 |
| Capability check | Single: `/rcs/v1/phones/{msisdn}/capabilities?botId=` (§3.5) or `/bot/v1/{botId}/contactCapabilities` (§2.3). Bulk: `POST /bot/v1/{botId}/rcsEnabledContacts` **up to 10,000, no minimum**, Group 2 TPM | PDF p.34-35, p.50 |

### 3.5 Google RBM

No Google document is in the repo. Relay uses it only for test agents: `POST {asia-rcsbusinessmessaging}/v1/phones/{msisdn}/agentMessages?messageId=&agentId=`
(`rcs_google.go:150-200`), with a service-account JWT token and signed webhooks (`carrier_webhooks.go:74-95`).
What the repo has second-hand: the Indian promotional caps (§3.3), batch capability at 600 req/min (Jio guide PDF
p.38), 429 RESOURCE_EXHAUSTED for reputation quotas, and 200 testers (Airtel PDF p.67).

---

## 4. SMS per operator

### 4.1 What Relay's SMPP engine does

| Behaviour | Code |
|---|---|
| One `connections` row = one bind. Several rows per account allowed (migration 00092, "VIDEOCON: up to 10"). Each row has `max_tps` (required), `window_size` (**default 10**), `enquire_link_seconds` (default 30) and `bind_type` TX/RX/TRX | `db/migrations/00039_operator_connections.sql:18-33`, `00092_sessions_per_account.sql` |
| TPS is a per-bind token ticker. Priority (OTP) tokens are served before bulk, and one window slot is kept for priority | `smpp.go:202-224, 264-330, 642-668` |
| **Every segment takes its own token and window slot** | `smpp.go:575, 612` → `exchange` |
| Round-robin across an operator's binds, with all binds sent to in parallel | `smpp.go:1171-1214` |
| 0x58 and 0x14 retried 6 times, 250 ms → 4 s. Any other non-zero status is final and refunded | `smpp.go:702-740`; `sending/service.go:679-701` |
| submit_sm_resp timeout 30 s, then a late response is still accepted for 48 h | `smpp.go:171, 178-182` |
| Promotional window checked again at the bind (10:00–21:00 IST) | `smpp.go:554-566`; `compliance/india.go:168-175` |
| Per-bind ceiling = **min(max_tps, window ÷ response time)** | follows from the above |

**Measured:** 22,280 msg/s per 2-vCPU node with 8 binds × window 100 against a fake SMSC answering in 30 ms. At
that rate the co-located databases were the limit, not SMPP (`documentation/hardening-2026-12-20/REPORT.md:13, 69`).
One bind at window 100 and 30 ms tops out at 3,333/s.

### 4.2 Airtel: the document says one number, the reply another. Which is right?

| Claim | Figure | What it most likely measures |
|---|---|---|
| RCS API document v2.1 p.6 | **40 TPS per customer ID**, "baseline" for "all new accounts" | The default HTTP request rate per Airtel IQ account before any raise |
| Airtel reply, 20 Dec 2026, RCS | **200–300 msg/s per connection**, more with Google's approval | What they will provision on request. "Connection" probably means an account or agent, since RCS has no SMPP-style connection |
| Airtel reply, SMS | **500–600 TPS per connection, 1,000 max**; binds unlimited, each approved | Per-bind submit_sm rate. Each segment is a transaction |

They do not contradict each other: 40 is the default for a new account, and 200–300 is the provisioned rate. Neither
says whether the figure is per customer id, per sub-account or per agent, or whether capability checks and template
calls share it. **Ask Airtel to confirm in writing:**

1. RCS: is 200–300 per `customerId`, per `subAccountId` or per `agentId`? Can we hold several customer ids, and do
   their TPS add up? Does the 40 default apply until the raise is approved? Do capability-check calls count against
   it? What ceiling will Google approve, and how long does approval take?
2. SMS: is 500–600 per bind with any **account-level** cap across binds? What is the window per bind? Are TX + RX
   pairs or TRX preferred? Is the DLR rate limited separately? One DLR per segment or per message?
3. Should **9020 MSG_QUEUE_FULL** be retried like 0x58? Today Relay treats it as final.
4. The **delivery-status code list** and SMPP response formats, which were promised but not yet received.

### 4.3 Jio, Vi, VIDEOCON, BSNL/MTNL

- **Jio and Vi SMS:** no document in the repo. Ask each for the same profile as in 4.2(2).
- **VIDEOCON:** live on SMPP. Its files are error sheets and an HTTP API that Relay does not use
  (`documentation/videocon/README.md`). The HTTP API batches — `multiSend` up to 100 MSISDNs, `one2One` up to 1,000
  pairs (`API_Document.docx`) — but gives no TPS. Ask for TPS per session, the number of sessions (the migration says
  up to 10), the window, and the submit_sm_resp code list (0x809 is unexplained).
- **BSNL/MTNL:** nothing in the repo, and no RCS.

---

## 5. Relay today vs best documented, per RCS carrier

RTT is the HTTP round trip. Evidence from the Jio Postman log is 38–237 ms; 150 ms is assumed below. Relay concurrency
is 8 workers per `Submit` (`connector.go:198`) × 2 pages in flight (`campaign.go:658`) = **16 in flight per campaign**,
× 32 campaigns per node (`config.go:310`) = 512.

| Carrier | Bulk send? | Documented TPS | Callbacks per message | Relay today | Max msg/s, current code (carrier grants enough) | Max msg/s, best documented endpoint | Who caps it |
|---|---|---|---|---|---|---|---|
| TrustSignal | Unknown (`bulk_with_fallback` named only) | Unknown | ~2 (delivered, read) | 1 request per message, `with_fallback` | 1 campaign ≈ 107; 1 node ≈ 3,400 | Unknown until the bulk spec arrives | Unknown |
| Airtel IQ | No | **40 per customer id** default; 200–300 claimed | 2–3, ~1.2 KB each | 1 request per message | 1 campaign ≈ 107 → **already over 40 TPS**, so ~60% of a single campaign's sends get 429 and are refunded as failures | **40 per customer id** (or the granted rate) × number of customer ids. Relay holds 1 | **The carrier** |
| Jio JBM | No | **≥200 per account** | Up to 3 | 1 request per message | 1 campaign ≈ 107; 2 campaigns hit 200 | 200 × accounts. Relay holds 1 | **The carrier** above 2 campaigns |
| Vi RBM | No | Not published | ~2–3 | 1 request per message | ~107 per campaign | Granted TPS × 1.2 for bursts under 30 s | **The carrier** (value unknown) |
| Google RBM | No | Not in repo | ~2–3 | 1 request per message, test only | ~107 per campaign | n/a | Test-only |

Documented default sum, one account each: Airtel 40 + Jio 200 = **240 msg/s ≈ 2.1 crore/day** (Vi and TrustSignal unknown).

Webhook load at 500 crore/day: ~2.5 callbacks × 173,611 = **~430,000 webhooks/s in the busy hour**. Today every one
passes nginx at **30 r/s per source IP, burst 60** (`deploy/nginx/relay-api.conf:23-28, 94-96`; Jio has 15 source IPs
→ 450/s in total). Each runs a synchronous ClickHouse lookup by `carrier_ref` through a bloom index with no date bound
(`api/carrier_webhooks.go:163`, `store/messages.go:789-811`), then waits for the settler.

---

## 6. Adapter changes for throughput, ranked

1. **Retry 429 instead of failing (all RCS adapters).** `carrier_throttled` today is a final refund
   (`sending/service.go:679-701`). Treat it like SMPP's 0x58: keep the hold, back off and requeue. For Jio, treat
   errCodes 9 and 28 the same way. Without this, every burst over a carrier's TPS turns into customer-visible failures.
2. **A token bucket per carrier account, set from the contracted TPS.** Store `max_tps` (and Vi's 30 s burst) on
   `rcs_connections`, as SMPP does. Replace the fixed 8 workers (`connector.go:198`) with concurrency = TPS × RTT
   behind the bucket.
3. **Several accounts per carrier.** `RCSRouter.gateways` is a map keyed by carrier (`rcs_router.go:22-25`) and
   `api/rcs_connections.go:159` keeps the last active one. Hold a list and round-robin it, as SMPP migration 00092
   did, so 246 Airtel customer ids or 445 Jio accounts add up. Run the gateways of one page in parallel; they are
   serial today (`rcs_router.go:88-94`).
4. **Take webhooks off the database path.** Exempt `/v1/carrier-webhooks/` from the 30 r/s nginx limit (keep the
   token and IP allowlist), answer 200 at once, publish to Kafka, and resolve `carrier_ref` from `message_refs` / the
   Recent cache in batches, as the settler already can. Drop Airtel `SENT` before any work. Log one line, not two.
5. **TrustSignal bulk.** Once they document `bulk_with_fallback`, add a `BulkSubmitter` path: a page of up to N
   recipients per request with per-recipient `pr1` = Relay message id. Fall back to `submitEach` otherwise.
6. **Raise in-flight concurrency per campaign** (pages in flight and workers) once items 1–3 hold the carrier rate.
   Otherwise one campaign cannot pass ~107 msg/s.
7. **Token caching without a global lock.** Jio uses one mutex for every assistant across the token HTTP call
   (`rcs_jio.go:282-284`), and Vi takes its mutex on every call (`rcs_vi.go:199-206`). Use a per-assistant
   single-flight with a read lock on the hot path.
8. **Capability checks in bulk only.** Rich-content legs call `Capability` per contact, sequentially
   (`sending/legs.go:268-284`). Use the batch endpoints (Jio 10,000 per request at 600/min, Vi 10,000, Airtel
   500–10,000) and cache the answers. For TrustSignal, build the capability cache from `nonrcs` DLRs.
9. **SMPP: set `window_size` per bind to what each operator allows** (≥ TPS × RTT). Retry Airtel's 9020 if Airtel
   confirms it is transient. Buffer PDU writes: one `write()` per PDU is 17% of CPU (`documentation/throughput-study/REPORT.md:324`).

---

## 7. Housekeeping found on the way

- `docs/RCS Messagin.._260913010618.pdf` holds a Jio client_id and client_secret in plain text. Rotate them and remove
  the file.
- `docs/Account Details.docx` holds Airtel credentials (`documentation/airtel/README.md`, "Before the first real
  Airtel RCS test", item 1). Not opened for this study.
- `docs/rcs-carrier-integration.md` calls the v2.1 Airtel PDF corrupt. It is readable and is the newest version.
