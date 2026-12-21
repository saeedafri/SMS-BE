# Airtel meeting brief: 10 crore RCS a day

For the meeting with Airtel, 21 Dec 2026. Plain language first, then the questions to ask, each with why we ask it
and what a good answer looks like. Figures marked **measured** come from our own tests; Airtel's figures come from
their document and their written reply to us.

> **Read with `rcs-10-crore-explained.md`.** It adds Google's India rules found after this brief was written. A new
> promotional bot starts at "Low" reputation and can reach only 10 lakh people per 28 days (2 first messages each).
> Businesses may start conversations only from 7 AM to 10 PM. These are bigger limits on promotional volume than
> Airtel's TPS. Its Part 7 is the full question list.

---

## Part 1 — What the words mean

### RCS is an API, not SMPP

- **SMS** goes over **SMPP**: a permanent phone-line-like connection to Airtel's SMS centre. On SMPP you talk about
  **binds**, **TX/RX/TRX** and **windows**.
- **RCS** goes over Airtel IQ's **HTTPS API** (the same kind of web request a website makes). Each message is one
  request: "send this template to this number". Airtel answers "accepted" at once, and later calls **our webhook**
  (a web address on our server) to say "delivered", "read" or "failed".
- So for RCS there are **no binds, no TRX, no window**. What limits RCS is a **rate limit per account** (how many
  requests per second Airtel accepts from us). Airtel's reply used the word "connection" for RCS — we must ask what
  they mean by it (see question A1).

### The terms

| Term | What it means in plain words | RCS or SMS? |
|---|---|---|
| **API** | A web address we send requests to. Airtel IQ's RCS API: send a message, check if a phone can receive RCS, create a template | RCS |
| **Per second** | How many messages in one second | both |
| **TPS** | *Transactions per second* — how many requests Airtel accepts from us each second. For RCS, 1 request = 1 message to 1 number | both |
| **Rate limit** | Airtel's ceiling on TPS. Above it Airtel answers **HTTP 429 "too many requests"** and does not take the message; we must slow down and retry | both |
| **Throughput** | What actually flows end to end per second, counting the slowest part (us, Airtel, Google, the phones) | both |
| **Connection (RCS)** | Unclear in Airtel's reply: probably one **customer ID** or one **agent**. Each has its own rate limit | RCS |
| **Customer ID / sub-account** | Our account identity at Airtel IQ. Airtel's document: **40 TPS per customer ID** by default | RCS |
| **Agent** | The brand sender on the phone ("Textify Digitals"), approved by Google. We have two: promotional and transactional | RCS |
| **Template** | Pre-approved message text with blanks ({{1}}). Airtel only sends RCS from approved templates; approval takes up to 24 h | RCS |
| **Webhook** | Airtel calling us back with the result of each message | RCS |
| **Status / delivery report (DLR)** | The result: SENT, DELIVERED, READ, FAILED (+ reason), expired | both |
| **Capability check** | Asking Airtel "can this phone receive RCS?" before sending | RCS |
| **Bind / connection (SMS)** | One logged-in SMPP connection to Airtel's SMS centre. Airtel allows several, each approved | SMS only |
| **TX / RX / TRX** | Bind type: TX only sends, RX only receives reports, TRX does both on one connection | SMS only |
| **Window** | How many SMS can wait for Airtel's answer at once on one bind | SMS only |
| **Campaign** | One bulk send by one customer: one template to a list of numbers (e.g. 50 lakh people) | both |
| **Multi-campaign** | Many customers' campaigns running at the same time over our shared Airtel account | both |
| **Busy hour** | The hour of the day with the most traffic — usually about 3× the daily average | both |

---

## Part 2 — What 10 crore RCS a day means

| | Messages |
|---|---|
| Per day | 10,00,00,000 |
| Per hour, if spread evenly over 24 h | 41.7 lakh |
| Per second, average over 24 h | **1,157** |
| Per second, if sent only in Google's promotional RCS hours (07:00–22:00, 15 h) | **1,852** |
| Per second, if sent only 10:00–21:00 (11 h) | **2,525** |
| Per second, in a busy hour (3× average) | **3,472** |
| Per hour, busy hour | 1.25 crore |

Webhooks coming back to us: about 2–3 per message (sent, delivered, read) → **2,300–10,400 webhooks per second**.

## Part 3 — What we can handle vs what Airtel gives today

**Our side (measured, our full system on a server the size of our production server, 2 cores / 8 GB):**

| Test | Result |
|---|---|
| 1 crore RCS messages, each sent, delivered and read | finished in **73.8 minutes**; 2,257 msg/s overall, 2,396–3,034 msg/s per round |
| Same test on 4 cores | 4,252 msg/s |
| Errors / money | 0 lost, every wallet exact |

→ **Our one server already carries 10 crore a day if spread through the day** (needs 1,157/s; we do 2,257–3,000/s).
For busy hours or faster campaigns we add servers.

**Airtel's side today:**

| Source | Limit | 10 crore needs (at 1,157 / 1,852 / 3,472 per second) |
|---|---|---|
| Airtel's API document | **40 TPS per customer ID** (default) | 29 / 47 / 87 customer IDs |
| Airtel's written reply | **200–300 per second per "connection"**, more with Google's approval | 4–6 / 7–10 / 12–18 connections |

**So the bottleneck is Airtel's rate limit, not our system.** At the default 40 TPS, 10 crore would take
**29 days** on one account. At 300/s it takes **3.9 days** on one connection. To do 10 crore in one day we need
**about 4–6 connections at 200–300/s** (spread over 24 h), **7–10** for Google's 15-hour promotional window, or
**12–18** to handle a busy hour.

---

## Part 4 — Questions to ask Airtel (with why, and what a good answer is)

### A. Speed and limits (the most important)

| # | Question | Why we ask | Good answer |
|---|---|---|---|
| A1 | For RCS, what exactly is one "**connection**"? A customer ID, a sub-account, or an agent? | Your document says 40 TPS per customer ID; your email says 200–300/s per connection. We need to know which unit we add to go faster. | "One connection = one customer ID (or agent), each with its own limit." |
| A2 | What **TPS is set on our account today**? | We have been sending at the safe 40/s. If it is already higher we can go faster immediately. | A number, e.g. "300/s". |
| A3 | Can you raise us to **at least 1,200/s now** and **3,500/s** for busy hours? How long does it take? | 10 crore a day needs 1,157/s on average and ~3,500/s at busy hours. | "Yes, X/s within Y days." |
| A4 | Do limits **add up** if we have several connections / customer IDs / agents? How many can we have? | If 300/s per connection adds up, 12 connections give 3,600/s. | "Yes, they add up; up to N." |
| A5 | What does **Google's approval** need, how long does it take, and what is the highest rate Google allows per agent? | Your reply says increases need Google. We need the real ceiling and timeline. | "Google needs X; takes Y days; up to Z/s." |
| A6 | Is the limit counted **per second exactly**, or over a longer time (e.g. per minute)? Are **short bursts** allowed? | Bursts let campaigns finish faster. | "Per second, bursts up to N%." |
| A7 | When we go too fast you send **HTTP 429**. Do you send a **Retry-After** time? Is a 429 message definitely **not** sent? | We retry after 429; we must not send twice or wait too long. | "Retry-After header; 429 = not accepted." |
| A8 | Are there **daily or per-number limits** (messages per user per day / month)? | 10 crore to many users may hit per-user caps. | "No caps for transactional; promotional N per user per 28 days." |
| A9 | **Google reputation quotas**: how many different people can one agent reach per 28 days, and how does an agent grow its limit? | Google limits new agents (e.g. ~1 million users). 10 crore to different people needs a high tier or several agents. | "Your agent is in tier X: Y users per 28 days." |
| A10 | **Time windows**: which hours can we send promotional and transactional RCS? | Sending only 10:00–21:00 needs 2,525/s instead of 1,157/s. | "Promotional 07:00–22:00 (or other); transactional any time." |
| A11 | Is there a **bulk send** API (one request for many numbers)? | Today every message is one request. Bulk would be much faster. | "Yes: up to N numbers per request" or "No". |
| A12 | Does the **capability check** count against our TPS? What is its own limit? | We check each number before sending; if it shares the TPS it slows sending. | "Separate limit of N/s; bulk check up to 10,000 numbers." |

### B. Connections and setup

| # | Question | Why we ask | Good answer |
|---|---|---|---|
| B1 | Which **API address** is official? Your document uses `www.iqconversation.airtel.in`, but its security certificate fails; `iqconversation.airtel.in` works. | Our first calls to the documented address failed. | "Use iqconversation.airtel.in." |
| B2 | How many **server IP addresses** can we whitelist, and how fast are new ones added? | We will add servers as volume grows. | "Up to N IPs, added within a day." |
| B3 | Can one **agent reach only Airtel users**? For Jio/Vi users do we launch the agent with them separately? | 10 crore people are on all networks. | "Airtel agent reaches Airtel users only" or otherwise. |
| B4 | Is there a **test environment** where we can test real speed before going live? | We want to measure Airtel's real response time. | "Yes, sandbox at X with N/s." |
| B5 | Which **login method** do you recommend at high volume: Basic, access token or HMAC? How long does a token last? | Hundreds of requests per second must not hit a token limit. | "Basic is fine" or "token lasts N, limit M/min". |
| B6 | Any **maintenance windows** or planned outages? How are we told? | A big campaign during an outage fails. | "Notice by email N days ahead." |

### C. Templates and campaigns

| # | Question | Why we ask | Good answer |
|---|---|---|---|
| C1 | Template approval takes up to 24 h. Can it be **faster** for us, and is there a **limit on templates** per agent? | Many customers = many templates. | "Fast-track within N hours; no limit." |
| C2 | Confirm the rules we hit: **no punctuation right after a variable** (`{{1}},` refused) and the **template type must match the agent** (promotional vs transactional). | Saves rejected templates. | "Yes, those are the rules" + any others. |
| C3 | For **one big campaign** (e.g. 1 crore numbers, one template, one agent): can it be spread across all our connections at once? | A single campaign at 300/s on one connection takes 9 hours for 1 crore. | "Yes, spread across connections." |
| C4 | For **many campaigns at once** from different customers: any per-campaign or per-template limit? Any fairness or queueing on your side? | We are an aggregator with many customers sending together. | "No per-campaign limit; only the account TPS." |
| C5 | Is there a limit per **template** or per **agent** that is lower than the account limit? | A hidden per-agent limit would slow big campaigns. | "No" or the number. |

### D. Status and results (how we know what happened)

| # | Question | Why we ask | Good answer |
|---|---|---|---|
| D1 | Please **register our webhook** for delivery reports and template approvals. | Without it we only know "accepted", not "delivered". | "Done; these events will be sent." |
| D2 | List of **all status events** (SENT, DELIVERED, READ, FAILED, TTL expired, …) with a **sample** of each. | We settle billing from these. | A list with samples. |
| D3 | Full list of **failure reasons** and which are permanent vs temporary (incl. codes 600 and 650). | We show reasons to customers and decide retries. | A table of codes and meanings. |
| D4 | How many **webhooks per second** will you send us at 10 crore/day? Do you retry if our server is slow? Can events arrive out of order or twice? | We will receive 2–3 webhooks per message (up to ~10,000/s). | "Up to N/s; retry X times; may repeat." |
| D5 | Do you **sign webhooks** (HMAC) so we can verify they come from you? From which IPs? | Security: only accept Airtel's calls. | "Yes, HMAC + IP list." |
| D6 | **Message expiry (TTL)**: default and maximum? Do we always get a final event for every message? | We refund undelivered messages; we need a final answer for each. | "Default N h; TTL_EXPIRATION event always sent." |
| D7 | What does the send answer **"INITIATED"** mean exactly, and what if the answer is **lost or late**: is the message still sent? | When a reply is lost we keep the money held and wait for your report instead of refunding. | "INITIATED = accepted; a lost reply can still be delivered." |

### E. Money and commercial

| # | Question | Why we ask | Good answer |
|---|---|---|---|
| E1 | **Price per RCS message** at 10 crore/day (transactional vs promotional; per message or per 24-h session)? | Pricing decides our margin. | A rate card with volume tiers. |
| E2 | Are failed / expired messages **charged**? | We only charge customers for delivered messages. | "Only delivered are charged." |
| E3 | Any **minimum commitment** or dedicated capacity for this volume? | 10 crore/day is large; dedicated capacity avoids slowdowns. | Terms. |

### F. SMS (if they ask, or for the same meeting)

| # | Question | Why we ask |
|---|---|---|
| F1 | SMS TPS 500–600 (1,000 max) — is it **per bind** or total for the account? Per message part or per message? | Decides how many binds we need. |
| F2 | How many **binds (TRX)** can we have, and how fast are new ones approved? | 10 crore SMS/day needs ~4–7 binds at 500–1,000 TPS. |
| F3 | **Window** size allowed per bind? | A small window caps a bind far below its TPS. |
| F4 | The **delivery status code list** for SMS (still not received). | We need it to show results and bill correctly. |

---

## Part 5 — What we tell Airtel about us

- We already send RCS through Airtel IQ's API: credentials, both agents and templates are verified, and our first
  messages were accepted (20 Dec 2026).
- Our system has been **tested at 1 crore RCS messages in 73.8 minutes** on a single 2-core server (2,257–3,000
  per second), and scales by adding servers. **Our side can carry 10 crore a day today.**
- What we need from Airtel: **a rate of ~1,200/s now and ~3,500/s at busy hours** (through raised TPS and/or several
  connections), the webhook registered, and the status/failure code lists.
