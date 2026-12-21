# Airtel RCS from zero: a plain-language guide

For the Textify Digitals team. Written 21 Dec 2026.

Simple words first. Every term is explained before it is used. Examples come from our own Airtel account.
Sources are Airtel's RCS API document (in Downloads), Google's official RCS pages, and our own tests. The
deeper version, with links to every rule, is `rcs-10-crore-explained.md`.

---

## Part 1 — The words, explained simply

| Word | What it means in simple words | Our example |
|---|---|---|
| **SMS** | The old text message. Plain text, travels on the mobile network. | — |
| **RCS** | "Rich" messages. They show a company name, logo and verified tick, plus pictures, cards and buttons. They travel over mobile data or Wi-Fi, inside the normal Messages app on Android. | — |
| **RBM / RCS for Business** | Google's system that lets businesses send RCS. Airtel connects us to it. | — |
| **Airtel IQ** | Airtel's business messaging product. For RCS, it sits between us and Google: we call Airtel, Airtel passes the message to Google, and Google delivers it to the phone. | Our account is "Textify Digitals" on Airtel IQ. |
| **API** | A way for one computer program to talk to another over the internet. We don't use Airtel's website to send; our program Relay calls Airtel's API. | Relay calls `iqconversation.airtel.in`. |
| **Relay** | **Our own** sending software, running on our Hostinger server. Customers send through Relay; Relay sends to Airtel. | — |
| **Customer ID** | Our account number at Airtel. Airtel's **speed limit is counted per customer ID**. | We have one. |
| **Sub-account** | A section inside the customer ID. Every API call names it. | We have one. |
| **Username / password (credentials)** | The keys Relay uses to log in to Airtel's API. **Secret.** | Ours were in a public file on GitHub since 3 Nov, so **they must be changed.** |
| **IP whitelisting** | Airtel only accepts calls from server addresses (IPs) we have given them. Any other address is refused. | Our Hostinger server's IP is on Airtel's list. |
| **Brand** | The company the message comes from. | Textify Digitals (later, each of our clients is its own brand). |
| **Bot (agent)** | The brand's **sender identity on RCS**: name, logo, colour, phone, website. On the phone it looks like a contact with a verified tick. Each bot has **one purpose** (promotional, transactional or OTP). Google calls it an "agent"; "bot" means the same thing. | Two bots: **"Textify Digitals"** (transactional, Airtel ID `textify_kbppljb2_agent`) and **"Textify Digitals Promotions"** (promotional, `textify_i5rtogje_agent`). |
| **Agent ID** | The bot's name inside Airtel's system. Every send must name it. | `textify_i5rtogje_agent` |
| **Use case** | The purpose of a bot or template. **Transactional**: about something the user did (order, registration, bill). **Promotional**: offers and marketing. **OTP**: login and verification codes. A bot and its templates must have the **same** use case. | — |
| **Verification** | Google checks that the brand is real and allowed to use this bot. After this, the bot's name and logo **cannot be changed**. | Done for both bots. |
| **Launch** | Google (and the network) switch the bot on for real users. Before launch, it can only message test phones. | Both bots launched on Airtel. |
| **Template** | A **pre-approved message pattern** with blanks to fill in. Airtel must approve every template before we can send it. | "Dear {{name}} , Your registration has been done. …" |
| **Variable** | A blank in a template, filled for each person. At most **30 characters** each, and it must not be followed directly by a comma or full stop. | `{{name}}` becomes "Afzal". |
| **Template ID** | The **number Airtel gives a template** when it is created. Every send names it, so Airtel knows which approved message to use. Relay keeps its own ID for the template and stores Airtel's ID next to it. | `textify_sample_1` = Airtel template ID `01m6dk3kc2dn5qzf85ff0tgsbg` (promotional bot). `Testing_RCS` = `01m6e8avee6dbmdakqksxqzyma` (transactional bot). |
| **Template approval** | Airtel's team reads a new template and marks it APPROVED or REJECTED, within up to 24 hours. | `textify_registration_confirmation` has been PENDING since 20 Dec. |
| **Capability check** | Asking "can this phone receive RCS from this bot?" before sending. One number at a time, or 500 to 10,000 numbers per call. | 7408485420: yes, for both bots. |
| **TPS** | **Transactions per second**: how many messages Airtel accepts from us **each second**. Above it, Airtel refuses the extra messages with error **429**. Airtel's default is **40 TPS per customer ID**. | 40/s means 1.44 lakh per hour, or 34.5 lakh per day. |
| **Throughput** | How many messages actually go out per second or per day, end to end. | — |
| **429** | The error for "too fast, slow down". Only the extra messages are refused; nothing is blocked. | — |
| **Webhook** | Airtel **calls our server** to report what happened: sent, delivered, read, user replied, failed, template approved. Airtel must register our address first. | **Not registered yet**, so we only know "accepted", never "delivered". |
| **Delivery report (DLR)** | The "delivered", "read" or "failed" update. For RCS it arrives through the webhook. | — |
| **TTL (time to live)** | How long the network keeps trying to deliver before giving up. | A short TTL for OTPs. |
| **Fallback** | If RCS can't be delivered, send an SMS instead. First cancel the RCS so the user never gets both. | — |
| **Reputation** | Google's score for each promotional bot, based on spam reports. New bots start **Low**. Low bots can reach only **10 lakh people per 28 days**, with **2 first messages** each. | — |
| **PE ID** | The business's registration number on India's DLT system. Mandatory for an RCS bot in India. | — |
| **DLT** | India's registry for business SMS senders and templates, required by TRAI. | — |
| **TRX** | **An SMS word, not RCS.** In SMS (the SMPP protocol), a "bind" is a permanent connection to the operator. **TRX (transceiver)** is a bind that can both send and receive. Others are **TX** (send only) and **RX** (receive only). | **RCS has no binds and no TRX.** Each RCS message is a separate web call. For RCS, "more capacity" means more TPS or more customer IDs. |
| **Bind / window** | Also SMS words. A bind is one SMPP connection. The window is how many messages can be "in the air" on it at once. | Not used for RCS. |
| **Campaign** | One big send: one template, many numbers. | — |

---

## Part 2 — Airtel, from step zero to a delivered message

Each step: **what it is**, **who does it**, **how long it takes**, and **where we are today**.

| Step | What happens | Who | Time | Our status |
|---|---|---|---|---|
| **0. Agreement** | Contract and price with Airtel IQ. | Business team ↔ Airtel sales | Days to weeks | Done |
| **1. Account** | Airtel creates our **customer ID**, **sub-account** and **API username/password**. | Airtel | — | Done. **Password must be changed** (it leaked). |
| **2. IP whitelisting** | We give Airtel our server's IP; only that IP may call the API. | Us → Airtel support | Unknown (ask) | Done for Hostinger. Each **new** server must be added before use. |
| **3. Webhook registration** | We give Airtel our report address. Airtel then sends sent, delivered, read and failed reports to Relay. | Us → Airtel support | Unknown (ask) | **Not done.** Our address: `https://srv2130239.hstgr.cloud/v1/carrier-webhooks/rcs/airtel/<token>` |
| **4. Brand + bot creation** | We fill Airtel's **Excel form**: bot name (≤40 characters), description, colour, logo (224×224, ≤50 KB), banner (1440×448, ≤200 KB), phone, email, website, company document (PAN/GST/…), **PE ID**. Airtel's team enters it at Google. One bot per use case. | Us (form) → Airtel → Google | 2–3 business days | Done: 2 bots |
| **5. Verification** | Google confirms the brand is real. After this the bot's name and logo are **locked**. | Google | Part of step 4 | Done |
| **6. Launch** | Google and the network switch the bot on for real users. The bot must support the reply **STOP**. | Airtel + Google | Part of step 4 | Both launched |
| **7. Templates** | Create each message template under the right bot (from Relay, through Airtel's API). Airtel reviews it. | Us (in Relay) → Airtel | Up to 24 h each | 2 approved; 1 pending since 20 Dec |
| **8. Speed (TPS)** | Default 40/s per customer ID. To go faster, ask Airtel in writing with our volumes. | Us → Airtel support | Unknown (ask) | Not yet asked in writing |
| **9. Check numbers** (optional) | Capability check: which numbers can receive RCS from this bot. | Relay → Airtel → Google | Seconds | Works |
| **10. Send** | Relay calls Airtel once **per number**: bot, template ID, variables. Airtel answers "accepted" (INITIATED) at once. | Relay → Airtel | Milliseconds | Works |
| **11. Delivery** | Google delivers to the phone (immediately if online, or until the TTL runs out). | Google | Seconds to hours | Promotional test was refused by Google (404 "operation blocked"); see Part 5 |
| **12. Reports** | Airtel calls our webhook: SENT → DELIVERED → READ, or an error. Relay updates the message and refunds failures. | Airtel → Relay | Seconds | Waiting for step 3 |
| **13. Billing** | Airtel bills per message (basic ≤160 characters of text, or single = rich/longer), or per 24-hour conversation if the user replies. | Airtel | Monthly | Price at volume not yet agreed |

### What one message looks like, from start to finish

```
Customer → Relay: "send template X to 98xxxxxx, name = Afzal"
Relay:   checks wallet, template, bot, number, time of day → reserves the money
Relay  → Airtel: one HTTPS call (agent ID + template ID + number + variables)
Airtel → Relay: "INITIATED"  (= accepted, NOT yet delivered)
Airtel → Google → the phone (Google Messages)
Phone shows: logo + "Textify Digitals" + ✔ verified + the message + buttons
Airtel → Relay (webhook): SENT … DELIVERED … READ   (or FAILED with a reason)
Relay: marks the message, charges or refunds the customer, shows it in reports
```

---

## Part 3 — What we must do to use it properly

**At Airtel (business team):**

1. **Get the webhook registered** (step 3). Without it we are blind: no "delivered", no "failed", no refunds for failures.
2. **Get our TPS in writing** and ask for more (see Part 6, questions A1–A5).
3. **Change the Airtel password** and move to HMAC login.
4. **Register every new server's IP** before switching it on.

**For each client brand:**

1. **One bot per brand per use case**, with the client's own PE ID and documents. Google's "multi-use" bot is not available in India.
2. **Templates match their bot**: promotional wording goes under the promotional bot only.
3. **Real opt-in only.** Spam reports lower the bot's reputation, which cuts its reach, and can get it suspended.
4. **New promotional bots start small**: about 71,000 messages a day until reputation grows.

**In Relay (technical team):**

| Item | Status |
|---|---|
| Pace each Airtel connection to its TPS; tell "too fast" apart from "quota used" | Done |
| Never send twice, never lose a message; refund only true failures | Done (deployed 21 Dec) |
| Promotional time window (10:00–21:00) | Done |
| Capability check, including bulk | Done |
| Spread one campaign across several customer IDs | **To do** |
| Count each bot's 28-day reach and stop before Google refuses | **To do** |
| Check the 30-character variable limit before sending | **To do** |
| Add STOP replies to the opt-out list automatically | **To do** |
| SMS fallback that cancels the RCS first | **To do** |

---

## Part 4 — How long 10 crore takes (the timeline)

### The rules of the arithmetic

- 10 crore = 100,000,000 messages.
- Time = 10 crore ÷ (TPS per customer ID × number of customer IDs).
- **Servers don't change Airtel's limit.** Two servers on one customer ID are still capped at 40/s.

### Time for 10 crore by Airtel speed

| Customer IDs | at 40/s (Airtel default) | at 300/s (Airtel's email) |
|---|---|---|
| 1 | **29 days** | **3.9 days** |
| 7 | 4.1 days | **13.2 hours** |
| 47 | **14.8 hours** | 2 hours |

### Customer IDs needed to finish in a window

| Window | Needed speed | IDs at 40/s | IDs at 300/s |
|---|---|---|---|
| 24 hours | 1,157/s | 29 | 4 |
| 7 AM–10 PM (Google's India hours) | 1,852/s | 47 | 7 |
| 10 AM–9 PM | 2,525/s | 64 | 9 |
| 8 hours | 3,472/s | 87 | 12 |

### Our own server (Relay)

Measured 21 Dec on a 2-core / 8 GB copy of our Hostinger server: **2,966 to 4,676 messages per second**, and 1 crore in **52 minutes**. That is enough for 10 crore in 24 hours or in 7 AM–10 PM on **one** server.

**A full 10 crore test is running now** on that copy, with new campaigns arriving in the middle. It will give the real end-to-end time for all 10 crore, the server load with 10 crore stored, and a check that not one message is lost or doubled.

### Timeline to go live at 10 crore a day (calendar)

| Step | Time |
|---|---|
| Webhook registered + TPS increase requested | Ask in the meeting; Airtel to give dates |
| New client bot (each brand) | 2–3 business days |
| New template | Up to 24 h |
| Promotional bot reputation Low → Medium/High | **Unknown**: Google doesn't publish it. Weeks to months of clean sending. Ask Airtel. |

---

## Part 5 — Things that are easy to misunderstand

1. **"Accepted" is not "delivered".** Airtel's "INITIATED" only means "we received your request". Our promotional test was accepted, and Google refused it afterwards.
2. **More servers ≠ faster with Airtel.** Airtel's limit is per customer ID. Servers help only when Airtel's total speed is above what one server can do (about 3,000/s).
3. **429 is not a ban.** It means "too fast"; only the extra messages are refused. No document says the IP gets blocked. Spam, not speed, gets bots suspended.
4. **RCS has no TRX, binds or window.** Those are SMS words. For RCS, ask about TPS and customer IDs.
5. **Two kinds of 429.**
   - Airtel's "API rate limit exceeded": wait a second and retry.
   - Google's "RESOURCE_EXHAUSTED": the bot used up its reach, or it's outside 7 AM–10 PM. Retrying doesn't help.
6. **Every new promotional bot starts at Low**: 10 lakh people per 28 days, 2 first messages each. 10 crore promotional a day only works across many bots with good reputation.
7. **Promotional and transactional are separate worlds**: separate bots, separate templates, separate rules. A promotional template on the transactional bot is rejected.
8. **A user can block a bot.** Then Google refuses every message from that bot to that phone ("This operation is blocked", 404). Blocks are per bot.
9. **Template approval is per template**, not per bot. A new bot needs new templates.
10. **No bulk send.** One call per number, so 10 crore messages is 10 crore calls. Our server handles that; Airtel's TPS decides the speed.

---

## Part 6 — Questions for the Airtel representatives

How to use this: ask in order, write the answer and date in the last column, and ask Airtel to **confirm by email**.

### A. Speed (TPS)

| # | Question | Why we ask | Answer |
|---|---|---|---|
| A1 | What is one "connection" for RCS: a customer ID, a sub-account, or a bot? | The document says 40 TPS per customer ID; your email said 200–300/s per connection. | |
| A2 | What TPS is set on our account today? | We send at 40/s to be safe; if it's higher we can go faster now. | |
| A3 | Can you raise it to about 1,900/s (10 crore in 7 AM–10 PM), with 3,500/s at peak? How many days does that take? | 10 crore in the allowed hours needs this speed. | |
| A4 | Can we have several customer IDs, and do their limits add up? How many can we have? | With 300/s each we need 7; with 40/s each, 47. | |
| A5 | Is TPS counted per second exactly, or per minute? Are short bursts allowed? | Decides how fast big campaigns can start. | |
| A6 | If we go over the TPS and get 429, can our IP or account ever be blocked? Do you send a "retry after" time? | We need to know the penalty. | |
| A7 | Is there a separate limit per bot or per template below the account limit? | A hidden limit would slow one client's big campaign. | |
| A8 | Does the capability check use up our sending TPS? | We check numbers before big campaigns. | |
| A9 | Do you plan a bulk send (many numbers in one call)? | Today 10 crore messages = 10 crore calls. | |

### B. Bots (agents)

| # | Question | Why we ask | Answer |
|---|---|---|---|
| B1 | We are an aggregator with many clients. Is there an API to create client bots, or is it always the Excel form? How many days per bot? | Manual forms don't scale to many clients. | |
| B2 | Does a bot launched with you reach **Jio and Vi** users too? If not, how do we launch there? | Airtel users alone may not reach 10 crore people. | |
| B3 | What is the reputation (Low/Medium/High) of our promotional bot? Can we see it? | Low = only 10 lakh people per 28 days. | |
| B4 | How does a bot move up from Low? How long does it usually take? | Decides how fast a new client can grow. | |
| B5 | Does the 7 AM–10 PM rule apply to transactional and OTP too? | OTPs at night must work. | |
| B6 | Can a bot's use case be changed after launch, or is a new bot needed? | Clients' needs change. | |
| B7 | Please check our promotional bot `textify_i5rtogje_agent` at Google: is it fully launched on Airtel with RCS traffic on? Our test to 7408485420 got 404 "This operation is blocked". | Our first promotional test failed after you accepted it. | |

### C. Templates

| # | Question | Why we ask | Answer |
|---|---|---|---|
| C1 | Template `01maa270nydsfw9gnzkge6emk9` (registration) has been pending since 20 Dec. When will it be reviewed? | Over the 24 h you state. | |
| C2 | Can approvals be faster than 24 h for us? Is there a limit on templates per bot? | Many clients means many templates. | |
| C3 | Please confirm all template rules: variables ≤30 characters; no punctuation right after a variable; template use case = bot use case. Any others? | Unknown rules become refused messages. | |
| C4 | Can one campaign use several customer IDs at once? | Needed to go above one ID's speed. | |

### D. Reports (webhook)

| # | Question | Why we ask | Answer |
|---|---|---|---|
| D1 | Please register our webhook address today. Which events will you send? | Without it we can't see delivered or failed. | |
| D2 | At 10 crore a day, how many reports per second will you send? Do you retry if our server is slow? Can a report come twice? | Up to 30 crore reports a day reach our server. | |
| D3 | Do you sign reports (HMAC), and from which IPs do they come? | Only genuine Airtel reports should be accepted. | |
| D4 | Is there always a final report for every message: delivered, failed or expired? | We refund failures; we need a final answer for each. | |
| D5 | Please send the full list of error codes and which are permanent. | To show clients the reason and decide retries or SMS fallback. | |

### E. Account and security

| # | Question | Why we ask | Answer |
|---|---|---|---|
| E1 | Please reset our API password and enable HMAC login. | The old password leaked. | |
| E2 | Which API address is official? `www.iqconversation.airtel.in` (in your document) fails its security check; `iqconversation.airtel.in` works. | We must use a stable address. | |
| E3 | How many server IPs can we whitelist, and how fast are new ones added? | Each new server needs this. | |
| E4 | Is there a test environment with real speed? Maintenance windows, and how are we told? | Avoid failed campaigns. | |

### F. Money

| # | Question | Why we ask | Answer |
|---|---|---|---|
| F1 | Price per basic message, single message and conversation at 10 crore a day? | Our margin. | |
| F2 | Are failed, expired or blocked messages charged? (Our test to 7408485420 was refused by Google.) | We charge clients only for delivered messages. | |
| F3 | Minimum commitment? Dedicated capacity at this volume? | Avoid slowdowns at peak. | |

### G. Rules

| # | Question | Why we ask | Answer |
|---|---|---|---|
| G1 | Beyond the PE ID, do DLT, consent or DND rules apply to RCS? | TRAI's rules don't mention RCS; we need your position in writing. | |
| G2 | What opt-in proof must our clients keep? | Spam reports suspend bots. | |
| G3 | How do STOP and opt-outs reach us? | We must stop sending at once. | |

### SMS only (if SMS comes up)

| # | Question | Why we ask | Answer |
|---|---|---|---|
| S1 | Your SMS speed is 500–600 per second (max 1,000). Is that per bind or for the whole account? | Decides how many binds we need. | |
| S2 | How many binds (TRX) can we have, and how fast are new ones approved? | 10 crore SMS a day needs about 4–7 binds. | |
| S3 | What window size per bind? | A small window caps a bind below its TPS. | |
| S4 | Please send the SMS delivery status code list. | To bill correctly. | |
