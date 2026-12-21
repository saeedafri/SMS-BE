# RCS with Airtel, explained: what it takes to send 10 crore a day

Written 21 Dec 2026 for the Textify Digitals team, in plain language. Every rule below comes from an official source,
listed at the end: Airtel's RCS API document ("Airtel IQ – RCS API Documentation", in Downloads), Google's RCS for
Business (RBM) developer pages, and TRAI. Where no official source says something, this document says so instead of guessing.

The questions to take to Airtel are in Part 7. The shorter meeting version is `meeting-brief-10-crore-rcs.md`.

---

## The five things to know first

1. **Bots and templates each need approval.** Google approves the bot (the "agent"), with Airtel handling the paperwork,
   in about 2–3 business days. Airtel then approves every template separately, within up to 24 hours.
2. **Airtel's speed limit is 40 messages per second per customer ID by default.** At 40/s, 10 crore takes 29 days.
   It must be raised in writing. Airtel's email mentioned 200–300/s, but the document says 40.
3. **Google limits each promotional bot by its reputation, and every new bot starts at "Low".** A Low bot can reach only
   **10 lakh different people in 28 days, with 2 first messages each.** 10 crore promotional messages cannot
   go out from one new bot. Transactional and OTP bots have no published cap of this kind.
4. **There is no bulk send.** One API call sends one message to one number, so 10 crore messages means 10 crore calls.
5. **Going too fast gets the extra messages refused (error 429), not the server blocked.** Neither Airtel's document nor
   Google's says an IP address is blocked for exceeding the speed limit. What does get bots suspended is **spam**:
   users reporting messages or blocking the sender.

---

## Part 1 — What RCS is and how Airtel provides it

**RCS** (Rich Communication Services) is the upgrade to SMS inside the phone's normal messaging app. On Android this is
Google Messages. A business message over RCS can show the company name, logo, green "verified" tick, pictures, cards,
carousels and buttons ("Track order", "Call us"). It travels over mobile data or Wi-Fi, not over the SMS network.

**RBM** (RCS Business Messaging, now called "RCS for Business") is Google's platform for businesses to send RCS.
These are the parties:

| Who | Role |
|---|---|
| **Brand** | The business the message comes from (e.g. Textify Digitals, or one of our clients). |
| **Agent (bot)** | The brand's RCS identity: name, logo, colour, phone, website. The user sees it as the sender. One brand can have several agents. |
| **Partner** | The company connected to Google's platform that sends on the brand's behalf. Here this is **Airtel IQ**. |
| **Aggregator (us, via Relay)** | We call Airtel IQ's API for our clients. Google's documents do not use this word. To Google we sit behind Airtel. |
| **Carrier** | The mobile network (Airtel, Jio, Vi). A bot must be **launched on a network** before it can reach that network's users. |
| **Google** | Runs the platform, verifies brands, approves launches, enforces quotas and spam rules. |

**How Airtel provides it.**

- Airtel IQ is a gateway in front of Google's platform. Our server calls Airtel's API, and Airtel passes the call to
  Google. Airtel's own error messages show this: they quote Google's address `asia-rcsbusinessmessaging.googleapis.com`.
- The API uses HTTPS and JSON. RCS has **no SMPP, no binds, no TRX and no window**; those are SMS words.
- For RCS the equivalents are:
  - API calls;
  - a **TPS limit** (messages per second);
  - **customer IDs / sub-accounts** in place of binds;
  - **webhooks**: Airtel calls our server to report "sent", "delivered", "read" and user replies.
- Login is with a fixed username and password (Basic auth) or HMAC. Only IP addresses we have given Airtel are
  allowed to call the API (IP whitelisting).

**How one message travels:**

1. Optionally, we check whether the number can receive RCS (a "capability check").
2. We call Airtel's *send* API with one phone number, the approved template ID and the variable values.
   Airtel answers at once that the message is accepted ("INITIATED"). That is not delivery.
3. Google delivers it to the phone when the phone is online. The message waits until its expiry time (TTL).
4. Airtel calls our webhook with **SENT**, then **DELIVERED**, then **READ**, or with an error. If the user taps a
   button or replies, that also arrives on the webhook.
5. If the phone cannot get RCS (error 404 "not reachable"), the business can send SMS instead. Google's rule: first
   confirm it was not delivered and **revoke the RCS message**, then send the SMS, so the user never gets both.

---

## Part 2 — Approvals: the bot, then each template

### 2a. The bot (agent) needs approval: yes, two levels

From Airtel's document: Airtel's team creates the brand and agent for you ("concierge onboarding"). Its self-service
API for this is only "on our product roadmap".

1. **Fill Airtel's Agent Provisioning Template (Excel).** It needs:
   - agent name (≤ 40 characters) and a description of the use case;
   - brand colour (contrast at least 4.5:1 against white);
   - logo: exactly 224×224 px, ≤ 50 KB;
   - banner: exactly 1440×448 px, ≤ 200 KB;
   - phone, email, website;
   - a company document (PAN, incorporation certificate, GST, etc.);
   - **the PE ID from DLT, which is mandatory**. Google also requires the PE ID for any agent launched in India.
2. **Verification.** Google confirms the brand is real and that its representative agrees to the agent.
   **After submitting for verification the agent can no longer be edited.** Name, logo and banner are fixed from
   then on; any later change needs approval again.
3. **Launch.** A questionnaire describes how users opt in and opt out, what triggers messages, and sample
   conversations, with screenshots or a video. Launch is per network: Airtel's example launches on
   `/v1/regions/airtel-india`. **The bot must support the keyword STOP.**
4. **Time:** "typically up to 2 to 3 business days" (Airtel). Google says 1–3 business days once the brand approves
   within 24 hours.

**Use case.** Each agent is approved for **one** use case: **Promotional, Transactional or OTP**. Google's
"Multi-use" (promotions and transactions in one bot) is **not available in India**. A client that sends both OTPs and
offers therefore needs **two bots**. No official source says whether a bot's use case can be changed after launch.

**Billing category.** Each agent is also either Conversational or Non-conversational:

- Without a reply, each message is billed alone. A **basic message** is plain text of up to 160 characters; anything
  richer or longer is a **single message**.
- On a conversational agent, if the user replies within 24 hours the exchange becomes a 24-hour **conversation**,
  billed as a session.

### 2b. Templates: approved separately, every time

- **The templates are Airtel's rule.** Google's platform itself has no templates. Airtel requires every outbound
  campaign message to use a template that **Airtel has approved**: *"all new templates must undergo a review process …
  up to 24 hours"*. The statuses are PENDING, then APPROVED or REJECTED.
- **Template types:** Text, Media, Rich card, Carousel.
- **A template's use case must match its bot's.** Promotional wording under a transactional bot is
  **rejected automatically**.
- **Rules we have met or Airtel documents:**
  - variables are written `{{1}}`, `{{2}}`, …;
  - **each variable value can be at most 30 characters**;
  - a variable must not be followed directly by punctuation (`{{1}},` was refused with "Variables should be
    separated by space");
  - a template name is at most 60 characters;
  - a carousel has 2 to 10 cards and no buttons outside the cards;
  - a card has up to 4 buttons; a text message has up to 11, of at most 25 characters each;
  - images up to 5 MB and videos up to 10 MB (Airtel);
  - text up to 3,072 characters (Google).
- **Free-text sending.** Airtel can restrict a bot so that "only Template Messages can be sent until a conversation is
  initiated". Plan on templates for every first message.

---

## Part 3 — Every limit and threshold

| Limit | Value | Source | What it means for 10 crore |
|---|---|---|---|
| Airtel API speed | **40 TPS per customer ID** by default; "highly configurable" on request | Airtel doc, "Rate Limits & Throughput" | 10 crore at 40/s = 29 days. Must be raised. |
| Over the speed | **HTTP 429** "API rate limit exceeded"; the extra request is refused | Airtel doc, "Standard API codes" | Slow down and retry. Nothing documented about IP blocking. |
| Google quota refusal | **429 RESOURCE_EXHAUSTED**: "quotas associated with reputation model and business times in India" | Airtel doc, "Standard Google codes" | Not a speed problem. Retrying the same day will not help. |
| Google platform overload | **503**: the message is not accepted or queued; retry with growing waits, same message ID | Google, send guide | A retry with the same ID is safe: Google ignores duplicates (409 ALREADY_EXISTS = it already went). |
| Google's own messages-per-second limit | **Not published** | — | Ask Airtel what sits behind their 40 TPS. |
| **Promotional bot reach (India)**, rolling 28 days | **Low** (every new bot): 10 lakh unique users, 2 first messages each. **Medium**: 2.5 crore users, 4 each. **High**: 30 crore users, 8 each. | Google, "Agent use cases → Business rules for India" | See Part 4. The single biggest limit on promotional volume. |
| Reputation | Based on **user feedback and spam reports**; all new bots start **Low** | Same | How to move up is not published. Clean lists and opted-in users are the only lever. |
| Low-reputation shared cap | A daily cap on promotional messages one person can receive from **all low-reputation bots together** (since 1 Apr 2026) | Same + Google release notes | The number is not published. Low bots compete with each other for the same users. |
| Replies | Replies to messages the **user** started are exempt from these limits | Same | — |
| **Sending hours (India)** | Businesses can only **start** conversations **7 AM to 10 PM**, 7 days a week | Same | Relay holds promotional sends to the stricter 10:00–21:00. All 10 crore must fit in the window. |
| Bulk capability check | 500 to 10,000 numbers per call; **600 calls per minute** | Airtel doc + Google | Up to 60 lakh numbers checked per minute, so a 10 crore list takes about 17 minutes. |
| Capability result | "Reachable" only if the phone used RCS in the **last 31 days** | Google | Recheck lists regularly. |
| Message expiry (TTL) | Set per template or per send, in seconds; Google allows 6 s to 15 days; undelivered messages are deleted after 30 days | Airtel doc + Google | Use a short TTL for OTPs. Expiry triggers a "revoked" webhook. |
| Test bots | Up to 20 tester invites a day, 200 in total | Google | Only matters before launch. |
| Bulk send | **None.** One call = one number | Airtel doc + Google | 10 crore calls. Our side and Airtel's must handle that rate. |
| Webhook | Answer within **5 seconds**; failures are retried every 10 min for 7 days; **one failing webhook can block the queue for all agents of the partner** | Google, webhooks guide | Our webhook must be fast and always up. Relay answers at once and processes later. |
| Request size | Under 250 KB per API request; files up to 100 MB | Google | — |

---

## Part 4 — What 10 crore a day actually requires

**The arithmetic.**

| Spread | Speed needed |
|---|---|
| Evenly over 24 h | 1,157/s |
| 7 AM–10 PM (Google's window, 15 h) | **1,852/s** |
| 10 AM–9 PM (11 h) | 2,525/s |
| Busiest hour | about 3,500/s |

**Speed (Airtel).**

| Speed per customer ID | Customer IDs needed in the 7 AM–10 PM window |
|---|---|
| 40/s | 47 |
| 300/s | 7 |

This only works if the limits **add up** across customer IDs, which Airtel must confirm.

**Reach (Google), for promotional traffic.** A bot can send each user only a few *first* messages per 28 days, so its
daily volume has a ceiling:

| Reputation | Max first messages per 28 days | ≈ per day |
|---|---|---|
| Low (new) | 10 lakh × 2 = 20 lakh | **≈ 71,000** |
| Medium | 2.5 crore × 4 = 10 crore | **≈ 36 lakh** |
| High | 30 crore × 8 = 240 crore | **≈ 8.6 crore** |

So:

- **10 crore promotional a day** needs **many bots**: either several High-reputation bots, or about 28 Medium ones.
  A new bot needs months of clean sending before it gets there. As an aggregator this is natural: **each client brand
  has its own bot with its own reputation**, so the 10 crore is the sum over many clients. Every new client starts
  small (≈71,000 a day), though.
- **Transactional and OTP** have no published reach cap. Their limits are Airtel's TPS and the hours rule, which
  Airtel must confirm also applies to them.
- **The same person** gets at most 2, 4 or 8 promotional *first* messages per bot per 28 days. Campaigns must not keep
  re-targeting the same numbers.

**Reach (networks).** Google returns "not reachable" for users "on a network where the agent is not launched". An agent
launched on Airtel's network may reach **Airtel subscribers only**. Ask Airtel whether it reaches Jio and Vi users too,
and if not, how we launch there.

---

## Part 5 — "If we hit the rate limit, will our IP be blocked?"

**From the official documents: no blocking is described.** Here is what happens:

- **Airtel's speed limit:** messages above the limit get **429 "API rate limit exceeded"**. Those messages are refused
  and the others go through. The document says nothing about blocking an IP for this.
- **Google overload:** **503**. Retry later with the **same** message ID; Google ignores a duplicate, so the user never
  gets it twice.
- **Google quota:** **429 RESOURCE_EXHAUSTED**. The bot has used its reach for the period, or it is outside the
  sending hours. Retrying soon does not help.
- **IP whitelisting works the other way round.** Airtel accepts calls **only** from IP addresses we registered. A new
  server must be added before it sends, or every call from it fails.

**What does get senders blocked is spam, not speed:**

- Google: *"we may immediately suspend an agent"* for spam. Spam includes "unsolicited promotional content" and any
  behaviour "that results in user spam reporting". Google *"may suspend your account if you have several violations"*,
  and *"suspensions for the most severe policy violations are permanent."*
- Google's policy also says: *"Do not engage in actions intended to bypass our policies or subvert restrictions."* Many
  bots or accounts created **only to dodge the reach limits** would break this rule. Each bot must be a real brand's.
- Airtel and Google announced in March 2026 that they **throttle and block senders** that their AI spam filters flag.
- Carriers can suspend a bot on their own network.
- Users can reply STOP. Airtel's error **650 "Communication Blocked"** means the user opted out. Google: *"You are
  responsible for maintaining your own database of users who have chosen to stop receiving messages."*

**How we avoid trouble:**

- send only at or below the TPS Airtel gives us;
- slow down on 429;
- never re-send a quota refusal the same day;
- message only users who opted in;
- honour STOP immediately;
- keep spam reports low.

Still, **ask Airtel to confirm in writing** that a 429 never leads to an IP or account block.

---

## Part 6 — What we must do on our side

### Already done in Relay

| Need | Status |
|---|---|
| Pace each connection to its contracted TPS (default 40/s for Airtel) | Done: per-connection rate setting |
| Tell Airtel's throttle 429 (wait 1 s, retry) apart from Google's quota 429 (refuse, no retry) | Done |
| Never double-send: a lost answer is kept as "submitted" and settled by the report, never refunded and re-sent | Done: deployed today (21 Dec, commit b597a22) |
| Hold promotional sends to the promotional window, plus campaign quiet hours | Done: 10:00–21:00, stricter than Google's 7–22 |
| Bulk reachability check (500–10,000 numbers per call) | Done: the API call exists |
| Receive Airtel webhooks quickly (answer first, process after) | Done: the endpoint is ready; Airtel must register it |
| Measured capacity | 2,257–3,034 RCS messages/s on one 2-core server; 4,252/s on 4 cores |

### To do in Relay before real volume

1. **Spread one campaign over several Airtel customer IDs**, once Airtel gives them.
2. **Count each bot's reach**: unique users and first messages per user over 28 days. Stop *before* Google refuses,
   and show the client how much is left.
3. **Check variable lengths when the message is created**: at most 30 characters, so Airtel never refuses a message
   mid-campaign.
4. **Handle STOP and error 650**: add the number to the client's opt-out list automatically and never send to it again.
5. **SMS fallback with revoke**: when RCS is not delivered, revoke it first, then send SMS.
6. **Register more server IPs** with Airtel before adding servers.
7. **Have operator staff enrol in two-factor login** at /admin/security. Production logs a warning about this.

### Business and paperwork

1. Get Airtel's **written** TPS for our account, and how many customer IDs we can have.
2. Ask Airtel to **register our webhook URL**. Until then we only see "accepted", never "delivered".
3. **One bot per client brand per use case**, each with the client's PE ID and documents.
4. Clients need **real opt-in** from users and must keep lists clean. Spam reports lower reputation, which cuts reach
   for that client.
5. **Rotate the Airtel credentials.** They have been in a public file on GitHub (`docs/Account Details.docx`) since
   3 Nov.

---

## Part 7 — Every question to ask, and why

The "Why" column is what we lose if we don't know the answer.

### A. Speed and limits

| # | Question | Why it matters |
|---|---|---|
| A1 | What exactly is one "connection" for RCS: a customer ID, a sub-account, or an agent? | The document says 40 TPS per customer ID; the email said 200–300/s per connection. We cannot plan without knowing which. |
| A2 | What TPS is set on **our** account today? | We pace at 40/s for safety. If it is higher we can go faster today. |
| A3 | Can it be raised to 1,900/s (the 7 AM–10 PM average) and 3,500/s at peak? How long does that take? | 10 crore in the allowed hours needs about 1,900/s. |
| A4 | Do limits **add up** across several customer IDs / sub-accounts? How many can we have? | Several IDs at 300/s are the only way to 1,900/s if one ID is capped. |
| A5 | Is the TPS counted per second exactly or over a minute? Are short bursts allowed? | Decides how hard we can push at campaign start. |
| A6 | Does a 429 ever lead to an **IP or account block**, or only refused messages? Do you send a Retry-After time? | We must know the penalty for going over, and how long to wait. |
| A7 | Behind your TPS, what is Google's limit for our agents? Is there a per-agent limit lower than the account limit? | Google publishes none; a hidden per-agent cap would slow single-brand campaigns. |
| A8 | Does the **capability check** (single and bulk) count against our sending TPS? | We check numbers before campaigns; sharing the TPS would halve sending speed. |
| A9 | Is a **bulk send** API (one call, many numbers) planned? | Today 10 crore messages = 10 crore calls. |

### B. Google's India rules (reputation and hours)

| # | Question | Why it matters |
|---|---|---|
| B1 | Is our promotional agent at **Low, Medium or High** reputation? Can you see it, and can we? | A Low agent reaches only 10 lakh people per 28 days, about 71,000 messages a day. |
| B2 | How does an agent move from Low to Medium to High? How long does it usually take? | Google does not say. This decides how fast a new client can scale. |
| B3 | What is the **daily cap per user across all low-reputation agents** (live since 1 Apr 2026)? | Google lists this cap but not its number; our low-reputation clients share it. |
| B4 | Does the **7 AM–10 PM** rule apply to **transactional and OTP** too, or only promotional? | OTPs at night must work; if they are blocked, clients must know. |
| B5 | Do **transactional and OTP** agents have any reach or per-user limit in India? | Google publishes limits only for promotional. |
| B6 | What happens when a reputation drops, and do you warn us first? | A drop cuts a client's reach overnight. |
| B7 | Can an agent's **use case be changed** after launch, or is a new agent needed? | Google's documents don't say. |

### C. Bots (agents) and setup

| # | Question | Why it matters |
|---|---|---|
| C1 | Is there an API to create and submit agents for **our clients**, or is it always the Excel template? How long per agent? | As an aggregator we will onboard many brands. Manual Excel does not scale. |
| C2 | Does an agent launched on Airtel reach **Jio and Vi** users? If not, how do we launch there? | Google says "not reachable" on networks where the agent is not launched. Airtel users alone may not be 10 crore people. |
| C3 | What must change on an agent after launch (logo, name), and how long does re-approval take? | Name, logo and banner are locked after verification. |
| C4 | Which API address is official? The document's `www.iqconversation.airtel.in` fails its security certificate; `iqconversation.airtel.in` works. | We must not depend on an address that may change. |
| C5 | How many server IPs can we whitelist, and how fast are new ones added? | Every new server needs it before sending. |
| C6 | Basic auth or HMAC at high volume? Any limit on login calls? | HMAC is safer; the credentials have already leaked once. |
| C7 | Is there a test environment with real speed? | So we can measure before a real campaign. |
| C8 | Maintenance windows, and how are we told? | A campaign during an outage fails. |

### D. Templates and campaigns

| # | Question | Why it matters |
|---|---|---|
| D1 | Can template approval be faster than 24 h for us? Any limit on templates per agent? | Many clients = many templates. A 24 h wait delays campaigns. |
| D2 | Confirm the rules: variables ≤ 30 characters; no punctuation right after a variable; template use case must equal the agent's. Any others? | Each unknown rule becomes a mid-campaign refusal. |
| D3 | Is there a per-template or per-campaign speed limit? | One big campaign must be able to use the whole TPS. |
| D4 | Can one campaign run across **several customer IDs at once**? | Needed to exceed one ID's TPS. |
| D5 | When is **free-flow** (non-template) messaging allowed, and how is it billed? | Replies inside a conversation are cheaper and exempt from Google's limits. |

### E. Status reports (webhooks)

| # | Question | Why it matters |
|---|---|---|
| E1 | Please **register our webhook**. Which events will we get? | Without it we only see "accepted", not "delivered". |
| E2 | At 10 crore a day, how many webhook calls per second will you send? Do you retry if we are slow? Can events arrive twice or out of order? | Up to 3 events per message is about 30 crore calls a day to our server. |
| E3 | Do you sign webhooks (HMAC), and from which IPs do they come? | We accept only genuine Airtel calls. |
| E4 | Is there **always** a final event for each message (delivered, failed or expired)? | We refund undelivered messages; we need a final answer for each. |
| E5 | What does "INITIATED" mean exactly, and if your answer to us is lost, was the message still sent? | We keep such messages as "submitted" until the report arrives (deployed today). |
| E6 | Full list of failure codes, including 600 and 650, and which are permanent? | We show reasons to clients and decide which to retry or switch to SMS. |

### F. Money

| # | Question | Why it matters |
|---|---|---|
| F1 | Price per basic message, single message and conversation, at 10 crore a day? | Decides our margin and client pricing. |
| F2 | Are failed, expired or revoked messages charged? | We charge clients only for delivered messages. |
| F3 | Any minimum commitment, or dedicated capacity at this volume? | Dedicated capacity avoids slowdowns at peak. |

### G. Rules and compliance

| # | Question | Why it matters |
|---|---|---|
| G1 | Do TRAI/DLT rules (header, content-template registration, consent, DND) apply to RCS through Airtel, beyond the PE ID? | TRAI's 2025 and 2026 amendments do not mention RCS. We need Airtel's position in writing. |
| G2 | What opt-in proof do you or Google need from brands, and do you audit it? | Spam reports suspend agents; we must collect the right proof from clients. |
| G3 | How are STOP and opt-outs reported to us? | We must stop sending at once, or reputation falls. |

---

## Where the documents disagree or are silent

- **Speed:** Airtel's document says 40 TPS per customer ID; Airtel's email said 200–300/s per connection.
- **API address:** Airtel's examples use `www.iqconversation.airtel.in`, whose certificate fails. We use
  `iqconversation.airtel.in`.
- **How long undelivered messages are kept:** Google says 30 days on one page and 31 on another.
- **Not published anywhere:**
  - Google's messages-per-second limit;
  - the low-reputation daily cap;
  - how reputation rises;
  - whether the hours rule covers OTP;
  - whether TRAI's DLT rules cover RCS;
  - whether an agent reaches other networks' users.

## Sources

- Airtel IQ – RCS API Documentation (Downloads; copy in `source/`). Sections: Rate Limits & Throughput; Brand and
  Agent Onboarding; Agent Use Cases & Billing; Template Creation & Approval; Get Capabilities; TTL; IQ Validation
  Errors; Standard API codes; Standard Google codes; Workflow APIs.
- Google, how RBM works: https://developers.google.com/business-communications/rcs-business-messaging/guides/get-started/how-it-works
- Google, agent use cases and India rules (reputation, 7 AM–10 PM): https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/agent-use-cases
- Google, launch and approval: https://developers.google.com/business-communications/rcs-business-messaging/guides/launch and …/launch/launch-approval
- Google, sending messages (503, TTL, sizes, duplicates): https://developers.google.com/business-communications/rcs-business-messaging/guides/build/messages/send
- Google, capability checks (600 per minute, 500–10,000 numbers): https://developers.google.com/business-communications/rcs-business-messaging/guides/build/capabilities
- Google, webhooks (5 s, retries, shared queue): https://developers.google.com/business-communications/rcs-business-messaging/guides/integrate/webhooks
- Google, best practices (fallback, revoke, opt-out list): https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/best-practices
- Google, acceptable use policy (spam, suspension): https://developers.google.com/business-communications/rcs-business-messaging/terms-and-policies/aup
- Google, agent fields (PE ID required in India; locked fields): https://developers.google.com/business-communications/rcs-business-messaging/reference/business-communications/rest/v1/brands.agents
- Airtel and Google spam announcement, March 2026: https://www.airtel.in/press-release/03-2026/airtel-and-google-collaborate-to-advance-spam-protection-in-india-with-secure-rcs-messaging/
- TRAI TCCCPR Second Amendment, 12 Feb 2025: https://trai.gov.in/sites/default/files/2025-02/Regulation_12022025.pdf (no mention of RCS)
