# Questions for Airtel: sending 6, 100 and 500 crore SMS and RCS a day

Textify Digitals (Relay platform), 21 Dec 2026. Prepared from: Airtel's written answers (Dec 2026), the *Airtel IQ –
RCS API Documentation* (v2.1), Airtel's *SMS Error Code Sheet* (sheets SKV, DLT, DLT_CTA, ABMS_Submit_Err), and our
first live Airtel IQ RCS sends on 20 Dec 2026. Each question says **why we ask**: the answer decides how many
connections we request, how we pace traffic, and how we read Airtel's responses.

---

## 0. What we plan to send, and the speed it requires

Each line is per channel: e.g. "6 crore" means 6 crore SMS **and** 6 crore RCS per day.

| Daily volume (per channel) | Average | If sent only 10:00–21:00 (promotional window) | Busy hour (≈3× average) |
|---|---|---|---|
| 6 crore | 694 msg/s | 1,515 msg/s | 2,083 msg/s |
| 100 crore | 11,574 msg/s | 25,253 msg/s | 34,722 msg/s |
| 500 crore | 57,870 msg/s | 126,263 msg/s | 173,611 msg/s |

What that means at the figures Airtel gave us (SMS 500–600 TPS per bind, 1,000 max; RCS 200–300/s per connection;
RCS document default 40 TPS per customer ID). Assumes 1.2 SMS parts per message and 25% headroom for retries:

| Volume | SMS binds needed at 500 TPS / 1,000 TPS (busy hour) | RCS connections at 200/s / 300/s (busy hour) | RCS customer IDs at 40 TPS |
|---|---|---|---|
| 6 crore | 7 / 4 | 14 / 9 | 66 |
| 100 crore | 105 / 53 | 218 / 145 | 1,086 |
| 500 crore | 521 / 261 | 1,086 / 724 | 5,426 |

**A single 6-crore campaign on one connection does not fit in one day:** one SMS bind at 500 TPS needs ~40 hours
(6 crore × 1.2 parts ÷ 500), one RCS connection at 300/s needs ~56 hours, and at 40 TPS ~17 days. So both the per-
connection limit *and* how limits combine across connections must be confirmed (sections 1 and 2).

---

## 1. Scenario questions: single campaign, multi-campaign, one connection, many connections

| # | Question | Why we ask |
|---|---|---|
| S1 | Are the quoted limits (SMS 500–600/1,000 TPS; RCS 200–300/s) **per bind / per connection**, or a **total for the account**? If we hold N binds, is our total N × TPS? | Decides whether more binds give more speed. If the cap is per account, extra binds add nothing and the math in section 0 changes completely. |
| S2 | Is there any cap per **sender header**, **PE ID**, **DLT template**, **RCS agent** or **template** that is lower than the per-bind TPS? | A single campaign uses one header, one template and one agent. A hidden per-header or per-template cap would throttle a big single campaign even across many binds. |
| S3 | Can **one campaign** be spread across **many binds / connections** at the same time (same header, same template, same agent) without Airtel treating it as abuse or duplicate traffic? | We plan to split a large campaign across all available binds to finish within the promotional window. |
| S4 | Can **many campaigns** (different headers, templates, PEs of our customers) run **concurrently over the same binds**? Is there any per-campaign, per-PE or per-customer fairness or queueing on Airtel's side? | We are an aggregator: many customers send at once over shared binds. We need to know if Airtel separates or limits them. |
| S5 | Does Airtel **queue** traffic above the TPS limit (and for how long), or **reject** it immediately (`0x58` throttle / `9020 MSG_QUEUE_FULL` / HTTP 429)? | Decides whether we pace strictly at the TPS on our side or can send slightly faster and let Airtel queue. Rejected traffic must be retried; queued traffic must not be resent. |
| S6 | Is the limit enforced **per second exactly**, or over a longer window (e.g. 10 s / 60 s) that allows **bursts**? What is the maximum burst? | Burst rules let us absorb OTP spikes and finish campaigns faster; strict per-second rules require smoother pacing. |
| S7 | For one connection: what is the **maximum window** (outstanding `submit_sm` without response) allowed per bind, and the typical `submit_sm_resp` time? | A bind can carry at most window ÷ response time. At 100 ms response, a window of 10 allows only 100/s, far below 500–1,000 TPS. We must set the window Airtel allows. |
| S8 | For many connections: how many binds can share **one system ID**, **one IP**, **one account**? Are binds spread across several Airtel SMSC hosts/IPs, and which host should each bind use? | At 100–500 crore we need tens to hundreds of binds. We need the layout (system IDs, IPs, hosts) and any per-host limit. |
| S9 | Do different **traffic types** (transactional, service-implicit, service-explicit, promotional, OTP) have **separate limits or separate binds**? Is OTP traffic prioritised? | Promotional traffic is limited to 10:00–21:00; OTPs need low latency all day. Separate binds/limits change how we route. |
| S10 | Does the **promotional window (10:00–21:00)** have a separate or reduced capacity on Airtel's side because all aggregators send then? | 100 crore promotional a day needs ~25,000 msg/s inside that window alone. |

---

## 2. SMS (SMPP) — capacity, connections and limits

| # | Question | Why we ask |
|---|---|---|
| M1 | Is TPS counted **per `submit_sm` (per message part)** or **per whole message**? A 3-part Hindi message: 1 or 3 transactions? | Hindi/long messages are multi-part. If parts count, effective message speed is TPS ÷ parts; capacity planning depends on it. |
| M2 | Exact process, **lead time** and **approval criteria** to (a) add a new bind, (b) raise a bind from 500–600 to **1,000 TPS**, (c) go above 1,000. Is there a maximum number of binds you will approve for one account? | We need 4–7 binds for 6 crore, ~53–105 for 100 crore and ~261–521 for 500 crore. We must plan the request and timeline. |
| M3 | Is there an **account-level or PE-level total TPS** across all binds? | Confirms S1 for SMS specifically. |
| M4 | Can Airtel deliver to **non-Airtel numbers (off-net)** through our Airtel binds? If yes, at what TPS, price and latency; if no, how are other operators' numbers rejected (code)? | At 100–500 crore, recipients are on Jio, Vi, BSNL too. If Airtel binds only reach Airtel subscribers, we must connect every operator. |
| M5 | Recommended **bind type**: TRX (send + receive on one bind), or separate TX and RX binds? Do DLRs come back only on the bind that submitted the message, or on any RX/TRX bind of the account? | Decides how many receiver sessions we keep and whether a bind going down loses its DLRs. |
| M6 | Recommended **`enquire_link` interval**, **idle timeout**, reconnect backoff, and **maximum reconnects per minute** before an IP is blocked. | Hundreds of binds reconnecting after a network blip must not trip Airtel's protection. |
| M7 | **DLT scrubbing** at volume: is scrubbing inline on every `submit_sm`? What latency does it add at peak? Is there a separate throughput limit on the DLT platform? | Scrubbing time adds to response time, which lowers window ÷ response time per bind (see S7). |
| M8 | **PE-TM chain hash**: confirm the TLVs (0x1400 PE ID, 0x1401 template ID, 0x1402 chain hash) and the exact hash format Airtel validates. | A wrong chain hash rejects every message; we need the exact expected format before volume. |
| M9 | Long messages: do you require **UDH** concatenation or accept `message_payload` / SAR TLVs? Maximum parts? Encoding for Hindi/regional scripts (UCS-2)? | Determines how we split messages and how many TPS each costs. |
| M10 | **Throttle and queue codes:** confirm that **88 (`0x58`, SKV_THROTTLE_ERROR)** and **9020 (MSG_QUEUE_FULL)** mean "retry later", and give the **recommended retry interval** and maximum retries. Is **`RETRY_REACHED_MAX_LIMIT`** final? | We retry throttles with backoff; 9020 is not the SMPP standard queue-full code, so we need Airtel to confirm it is retryable rather than a final failure. |
| M11 | A **test / UAT bind** on production (rate-capped is fine) to measure real response time and TPS before go-live, since there is no SMS sandbox. | We need a measured response time to set the window (S7) and verify DLT TLVs (M8) without risking customer traffic. |
| M12 | Maintenance windows, planned outages, and how we are notified. Do you have geographically redundant SMSC sites, and should binds be split across them? | At 100–500 crore an outage is costly; binds split across sites keep traffic flowing. |
| M13 | Per-number limits: does Airtel cap how many messages one **recipient number** may receive per day/hour (per header or overall)? | A campaign to a list with repeated numbers, or OTP retries, could hit per-number caps. |

---

## 3. RCS (Airtel IQ API) — capacity, connections and limits

| # | Question | Why we ask |
|---|---|---|
| R1 | Your document says **40 TPS per customer ID** by default; your reply says **200–300 messages/second per connection**. **Which applies to us today**, and what is "one connection" in RCS: a **customer ID**, a **sub-account**, or an **agent**? | Our first live sends worked under one customer ID with two agents. We must know which unit carries the limit before we plan 14 (6 crore) to 1,086 (500 crore) connections. |
| R2 | Do limits **add up** across several customer IDs, sub-accounts and agents? How many of each may one business hold? | Scaling RCS means adding units; we need to know which unit to add. |
| R3 | What exactly does **Google approval** for a TPS increase require (traffic history, reputation, use case), **how long** does it take, and what is the **highest TPS** Google/Airtel has approved per agent or account? | 100 crore RCS needs ~43,000 msg/s at busy hour; 500 crore ~217,000/s. We must know the realistic ceiling. |
| R4 | Google's **reputation quotas** (your doc: 429 `RESOURCE_EXHAUSTED` "including quotas associated with reputation model and business times in India"): what are the **distinct-user reach limits per agent per 28 days** and **promotional messages per user** for Airtel-launched agents, and how does an agent move up a tier? | A single 6-crore campaign to 6 crore different users exceeds lower reach tiers. Promotional volume may need many agents regardless of TPS. |
| R5 | **Business hours for RCS in India:** which hours may promotional / transactional / OTP RCS be sent, and is that enforced by Google (429) or by Airtel? | Defines the time window for RCS campaigns, which sets the rate needed. |
| R6 | Is there a **bulk send** API (one request, many recipients)? If not, is one request per recipient the only way? | Every message is one HTTPS request today; a bulk endpoint would cut overhead by orders of magnitude at 100–500 crore. |
| R7 | Do **capability checks** (single and bulk, 500–10,000 numbers) count against the send TPS? What is their own rate limit? | We check capability before sending RCS (and fall back to SMS). If checks share the TPS, they reduce send capacity. |
| R8 | **429 handling:** does the 429 response include a **Retry-After** or rate-limit headers? Is the limit a fixed one-second window or a sliding window? After a 429, is the message definitely **not** accepted? | We retry 429s; we must not duplicate an accepted message and should wait exactly as long as Airtel asks. |
| R9 | Is an agent launched on Airtel able to reach **only Airtel subscribers**? Google code 404 says "network where the agent is not launched": for Jio/Vi users, must we launch separately with each operator? | Determines whether Airtel IQ can carry national RCS volume or only Airtel's share. |
| R10 | **Templates at scale:** approval takes up to 24 h. Can templates be bulk-approved or fast-tracked for an aggregator? Any limit on templates per agent? Confirm the rules we met live: no punctuation directly after a variable (`{{1}},` rejected — "Variables should be separated by space") and template category must match the agent's use case. | Many customers means many templates; approval time and rejection rules decide go-live speed. |
| R11 | **Hostname:** your document uses `www.iqconversation.airtel.in`, whose TLS certificate does not include that name; `iqconversation.airtel.in` works. Which host is official for send, template and capability APIs, now and long-term? | Our first calls to the documented host failed TLS. We must use the supported host. |
| R12 | **Authentication at scale:** Basic auth vs the access-token ("Generate Access Token") flow vs HMAC — which is recommended for high volume? Token lifetime and any rate limit on token generation? | Hundreds of connections must authenticate without hitting a token endpoint limit or expiry mid-campaign. |
| R13 | **IP allowlist:** how many source IPs may we register (we will add servers as volume grows), and how fast are additions applied? | Moving from one server to many requires each new server's IP allowlisted before it can send. |
| R14 | **TTL:** default and maximum TTL; does TTL expiry generate a webhook for every message (`TTL_EXPIRATION_REVOKED` / `_REVOKE_FAILED`)? | We refund undelivered messages after TTL; we need a definite final event for each message. |
| R15 | Session billing: confirm how **A2P / P2A sessions** (24 h) are billed for transactional vs promotional agents, and how the **billing category** event is sent. | Pricing and invoicing per message depend on it. |

---

## 4. Responses: formats, delivery confirmations, failures and rate-limit signals

| # | Question | Why we ask |
|---|---|---|
| F1 | **SMS `submit_sm_resp`:** format of the `message_id` (decimal, hex, length)? Is it the same ID that appears in the DLR? | We match each DLR to its message by this ID; a format mismatch loses delivery reports. |
| F2 | **SMS DLR format:** exact DLR text (`id: sub: dlvrd: submit date: done date: stat: err: text:`), date resolution (minutes or seconds), time zone, and whether TLVs (`receipted_message_id`, `message_state`, `network_error_code`) are also sent. | We parse every DLR; the date resolution decides how precisely we record delivery time. |
| F3 | **One DLR per message or per part?** For a 3-part SMS, do we receive 1 or 3 DLRs, and how do we tell which part? | Billing and status per message depend on it. |
| F4 | **The full list of delivery status codes** (`stat` values and `err` codes in DLRs) with meanings, final vs temporary, and charge vs no charge. (Your reply said this would be shared; we have the error-code sheet, not the delivery-status list.) | We show each failure reason to customers and refund only undelivered messages; we need the complete mapping. |
| F5 | **DLR timing:** maximum time after submit that a DLR can arrive (validity period); does Airtel send an `EXPIRED` DLR for every message never delivered? | We hold the customer's charge until a final status; without a guaranteed final DLR we must expire messages ourselves. |
| F6 | **DLR rate and retries:** at 100–500 crore we receive the same number of DLRs. Are DLRs rate-limited per bind? If our `deliver_sm_resp` is slow, how many times and how fast do you retry, and can DLRs be lost? | Our receivers must keep up; we need to size them and know whether duplicates or losses can happen. |
| F7 | **RCS send response:** confirm the synchronous response (`success`, `code`, `messageRequestId`, `status: INITIATED`) and the full list of synchronous error responses with HTTP codes. | Tells us what "accepted" means and which failures are final at send time. |
| F8 | **RCS webhooks:** complete list of **event types** (SENT, DELIVERED, READ, FAILED, INTERNAL_ERROR, TTL_EXPIRATION_*, template approved/rejected, billing category, inbound CTA) with a **sample payload for each**, and how each event identifies the message (`messageRequestId` vs `messageId`). | Our webhook receiver settles every message from these events; any unknown event or ID field breaks settlement. |
| F9 | **RCS webhook delivery at volume:** events per second you will push to us, whether you batch events, retry policy and timeout if our endpoint is slow, ordering guarantees (can DELIVERED arrive before SENT?), duplicate events, and source IPs to allowlist. Can events be **signed (HMAC)** so we can verify them? | At 100 crore RCS we receive several crore webhook calls a day; the receiver must be sized and secured. |
| F10 | **RCS failure reasons:** full list of `error.errorType` / `errorMessage` values in failure and INTERNAL_ERROR webhooks, plus the meaning of codes **600** (timeout) and **650** (user opted out), and which failures are permanent (do not retry) vs temporary. | We show failure reasons to customers and decide automatic retries and SMS fallback from them. |
| F11 | **Rate-limit signals in responses:** for SMS, which codes mean "too fast" (88, 9020, others?); for RCS, the exact 429 body/headers and whether Google's `RESOURCE_EXHAUSTED` is passed through differently from Airtel's own limit. | We must tell "slow down and retry" apart from "rejected", per channel. |
| F12 | Please register our **RCS webhook URL** for delivery reports and template status (we will send the URL separately), and confirm which events will be enabled. | Without it we receive no delivery confirmations; today we only know Airtel accepted the message. |

---

## 5. Questions specific to each volume

### 6 crore SMS + 6 crore RCS per day

| # | Question | Why we ask |
|---|---|---|
| V6-1 | Can you provision **4–7 SMS binds** (at 1,000 / 500 TPS) and **9–14 RCS connections** (at 300 / 200 per second) now, and in what lead time? | This is the minimum to send 6 crore per channel within a day with a busy hour. |
| V6-2 | Can **one campaign of 6 crore** be sent within the 10:00–21:00 window across those binds/connections (needs ~1,515 msg/s sustained)? | Confirms that S1–S3 hold in practice for our first large campaign. |
| V6-3 | For RCS at this volume: which **Google reputation tier** do our agents start in, and how many distinct users can one agent reach in 28 days? | 6 crore distinct recipients may exceed a new agent's reach regardless of TPS. |

### 100 crore SMS + 100 crore RCS per day

| # | Question | Why we ask |
|---|---|---|
| V100-1 | Can Airtel provision **~53–105 SMS binds** and **~145–218 RCS connections** (or an equivalent account-level TPS of ~52,000 SMS / ~43,000 RCS per second)? Over what timeline? | Required at the busy hour (section 0). |
| V100-2 | Does Airtel's SMSC and DLT platform have **capacity for ~25,000–35,000 msg/s from one aggregator** in the promotional window, alongside other aggregators? | 100 crore is roughly 40% of India's daily commercial SMS; Airtel's own infrastructure becomes the limit. |
| V100-3 | Do you offer a **dedicated SMSC/route or priority queue** for an aggregator at this scale, and what commercial terms apply (per-message price tiers, minimum commitments)? | Shared infrastructure at this volume risks throttling; pricing decides viability. |
| V100-4 | For RCS at this scale: what is Google's maximum per-agent TPS and reach that Airtel can obtain for us, and how many agents would we need? | RCS at ~43,000/s depends on Google's limits more than Airtel's. |

### 500 crore SMS + 500 crore RCS per day

| # | Question | Why we ask |
|---|---|---|
| V500-1 | Is **500 crore a day through Airtel** technically possible at all (≈261–521 SMS binds, ≈724–1,086 RCS connections, ~170,000 msg/s at the busy hour per channel)? If not, what is the **maximum** Airtel can carry for us? | 500 crore exceeds India's total daily commercial SMS today; we need Airtel's honest ceiling to plan multi-operator routing. |
| V500-2 | What would it take: **dedicated infrastructure, direct interconnect, multiple sites, or a different integration** (e.g. a high-throughput API instead of per-bind SMPP)? | At this scale per-bind SMPP may not be the right interface. |
| V500-3 | For RCS: is there any path (multiple agents, Google enterprise quotas, bulk API) to **~217,000 RCS requests/s**? | One request per recipient at this rate is ~2 crore requests per busy-hour minute. |
| V500-4 | Recommended **architecture on our side** (number of source IPs, distribution of binds per IP/host, DLR receivers) that Airtel's network supports at this scale. | Our system scales horizontally; Airtel's limits per IP and per host decide how we spread servers. |

---

## 6. Already answered by Airtel (for reference)

| Topic | Airtel's answer |
|---|---|
| Test environment | RCS: test details in the RCS API document. SMS: no sandbox. |
| Throughput per connection | RCS: 200–300/s (increase with Google approval). SMS: 500–600 TPS, 1,000 max for very high traffic. |
| SMPP binds per account | No fixed limit; each bind needs approval. |
| Error codes | SMS error code sheet shared (SKV, DLT, DLT_CTA, ABMS). |
| Delivery status codes | **Pending** (see F4). |
| API / SMPP documentation | RCS API document shared. **SMPP document pending** (see F1–F3, M8–M9). |

## 7. What we observed in our first live Airtel IQ RCS sends (20 Dec 2026)

- Credentials, customer ID, sub-account and both agents (promotional, transactional) verified; capability check works
  (`iqconversation.airtel.in`); transactional template sent and accepted (`INITIATED`, `messageRequestId` returned).
- The documented host `www.iqconversation.airtel.in` fails TLS (certificate name mismatch) — see R11.
- A template with `{{1}},` was rejected: "Variables should be separated by space!!" — see R10.
- Templates are tied to one agent; looking a template up through the other agent returns "not found" — expected.
- Delivery webhooks are not yet registered for our URL — see F12.
