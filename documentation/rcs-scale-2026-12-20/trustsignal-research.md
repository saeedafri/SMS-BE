# TrustSignal / Sigmo research: how "hundreds of crores in seconds" could work, and what it means for Relay

20 Dec 2026. Task B of `PROGRESS.md`. Every factual line has a source; **(inferred)** marks my reasoning,
**(unverified)** marks claims I could not confirm. Reverse engineering used public artifacts only: the public
marketing site, the public Sigmo login page and its two public scripts, and one npm package anyone can download.
There were no logins, no credentials, no API calls to TrustSignal and no probing; about 6 HTTP requests to their hosts in total.

---

## 0. Summary

- **Names.** The company is **TrustSignal** (Trustsignal Ventures Pvt Ltd, New Delhi; TrustSignal Technologies LLC in Dubai).
  **Sigmo** (sigmo.ai) is TrustSignal's *own* unified messaging dashboard (SMS/RCS/WhatsApp/email), not a separate
  reseller. I found **no RCS product called "Sigma"**. It is almost certainly a slip for Sigmo **(inferred)**.
  Relay's code comment in `internal/connector/rcs_trustsignal.go:15` says "Sigmo resells" TrustSignal's API, but TrustSignal presents Sigmo as its own product.
- **No public source contains the claim "hundreds of crores of messages within seconds".** TrustSignal's published
  numbers are "100B+ conversations per year" across all channels (about 27 crore/day, about 3,200/s on average, **(inferred)**),
  "OTPs globally in under 3 seconds" (latency for one message, not bulk throughput), 99.9% uptime and 99.9% SMS delivery.
  The "crores in seconds" line is most likely a sales description of **campaign acceptance** (file uploaded and
  queued), not handset delivery **(inferred)**.
- **The real ceiling is the carriers, not servers.** All business RCS in India is about **12 crore/day** (derived
  from Tanla: 35 bn/yr = 80% of India). Carrier accounts default to **40 TPS (Airtel IQ, per customer ID)** and
  **200 TPS (Jio JBM, per account)**. Google's India rules cap promotional agents at **8 / 4 / 2 initial messages
  per user per 28 days** and **300 M / 25 M / 1 M unique users per agent per 28 days** (high/medium/low reputation),
  with sending allowed only between **7 am and 10 pm**. Under those rules 500 crore/day of RCS is about 40× today's whole Indian market.
  Delivering it end to end within seconds is not possible today. Accepting it within seconds (API ingest) is an engineering problem that can be solved.
- **What Relay controls:** (1) acceptance throughput, meaning a bulk API that takes 10k recipients per request and
  answers 202 in the Twilio style; (2) fan-out pacing over **many carrier accounts and agents**, each with its own token bucket;
  (3) delivery-receipt (DLR) and read-webhook ingest, which is 2–3× the send rate; (4) compact storage. Section 7 lists concrete changes.
- **Operator per-second figures (section 4a).** No Indian operator publishes an SMS or RCS TPS. Airtel's public pages give a
  batch size ("25,000 messages in one go"), a latency ("15 secs") and WhatsApp "250 transactions per second". The figures
  that apply are **per bind / per account** grants (Airtel SMS 500–600 TPS per bind, Jio RCS 200 TPS per account). Relay's
  ~22k msg/s is a whole-server number across all binds, so the two do not conflict. India sends ~230 crore commercial SMS a day in total (TRAI),
  so 500 crore/day is about 2× the national commercial SMS volume.

---

## 1. Sources

| # | Source | What it supports |
|---|---|---|
| S1 | https://trustsignal.io/ (downloaded 20 Dec 2026, 596 KB HTML) | Products (Sigmo, Otify, Xleo, TrustCircle), "3000+ brands", "since 2019", WordPress/Elementor site |
| S2 | https://trustsignal.io/about-us/ | Founders Mohammad Imran Shaikh and Shaikh Saarah Fatima; HQ Okhla Phase III, New Delhi; offices in Delaware, Dubai, Riyadh, Bengaluru; "100B+" conversations/yr; "3500+" customers; 99.9% uptime |
| S3 | https://trustsignal.io/sigmo-ai/ | Sigmo = unified CPaaS, "automated failover", ISO 27001 badge; no volume/TPS figures |
| S4 | https://trustsignal.io/rcs/ | RCS page; engagement claims only, no throughput/operators |
| S5 | https://trustsignal.io/otify/ | "Deliver OTPs globally in under 3 seconds" |
| S6 | https://trustsignal.io/api-integration/ | Public SMS API sample: `POST https://api.trustsignal.io/v1/sms?api_key=…`, body `sender_id`, `to` (array), `route`, `message`, `template_id` |
| S7 | https://rcsforbusiness.google/find-a-partner/trustsignal/ | Listed Google RCS for Business partner, regions IN, US |
| S8 | https://www.moengage.com/docs/partner-guide/rcs-providers/trustsignal/configure-trustsignal.md | Bearer token from the TrustSignal team; Sender ID = "RCS agent/bot ID RBM uses"; delivery callback URL set by emailing TrustSignal |
| S9 | https://techitupme.com/trustsignal-revolutionizing-enterprise-messaging-globally/ | "globally distributed data centres", "region-based data centers", "API-driven architecture", "partner for Google's Vsms" |
| S10 | https://uaetimes.ae/meet-mohammad-imran-shaikh/ | "cloud-based", "in-house tech team" |
| S11 | https://sigmo.ai/ → 302 to https://sigmo.ai/auth/login (downloaded) + `/static/assets/js/login.js`, `/static/assets/js/config.js` | Dashboard stack signals (section 3.1) |
| S12 | https://registry.npmjs.org/@resulticks/trustsignal-rcs (v0.30.0, published 2026-10-21, maintainer `resulticks`) | TrustSignal RCS API endpoints used by a third-party integrator (section 3.2) |
| S13 | https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/agent-use-cases | India promotional traffic limits (section 4) |
| S14 | https://developers.google.com/business-communications/rcs-business-messaging/guides/release-notes | 7 Jan 2026 unique-user limit; 1 Apr 2026 cross-agent limit for low-reputation agents; 22 May 2026 regional endpoint for `users.batchGet` |
| S15 | https://developers.google.com/business-communications/rcs-business-messaging/guides/build/messages/send | Send = `POST https://REGION-rcsbusinessmessaging.googleapis.com/v1/phones/PHONE_NUMBER/agentMessages` (one phone per call); TTL 6 s–15 days; 503 = not accepted, not queued |
| S16 | https://tele.net.in/tanla-platforms-partners-airtel-to-expand-rcs-messaging-footprint/ (2 Jun 2026) | Tanla "approximately 35 billion RCS messages annually … nearly 80 per cent of India's total RCS traffic"; target 100 bn in two years |
| S17 | https://www.communicationstoday.co.in/tanla-airtel-join-forces-to-scale-rcs-for-businesses/ (2 Jun 2026) | Same 35 bn; "majority of India's RCS traffic" |
| S18 | https://www.infobip.com/news/infobip-messaging-trends-report-2026-india (21 May 2026) | India RCS interactions +70%, user base 550 million |
| S19 | https://prnewswire.com/in/news-releases/rcs-is-back-messages-cross-50-million-a-month-on-gupshups-platform-in-india-302007109.html (6 Dec 2023) | Gupshup >50 M RCS/month; MaaP via Dotgo acquisition |
| S20 | https://www.twilio.com/docs/bulk-messaging/overview | Bulk API: up to 10,000 recipients per request, async `202 Accepted` + `operationId`, existing MPS limits still apply, RCS supported |
| S21 | https://www.twilio.com/en-us/blog/archive/2018/introducing-centrifuge | Segment Centrifuge: 400k outbound HTTP req/s, separate queues per customer+endpoint, DB-backed queue, ~1 M msg/s through Kafka |
| S22 | Repo: `documentation/throughput-study/rcs-findings.md` §"Carrier limits" (quotes the carriers' own PDFs in `docs/`) | Airtel IQ 40 TPS per customer ID, bulk capability check 500–10,000, no bulk send; Jio JBM ≥200 TPS per account; Vi TPS unpublished; TrustSignal rate limit and bulk size open (*TRUSTSIGNAL_REQUIREMENTS.pdf* pp.4, 11) |
| S23 | Repo: `internal/connector/rcs_trustsignal.go` | Relay sends one `POST /api/v1/rcs/with_fallback` per recipient (`:197`) |
| S24 | https://airtel.in/business/b2b/airtel-iq | "WhatsApp Business API supports 250 transactions per second"; "50M+ messages delivered for a large bank" |
| S25 | https://www.airtel.in/b2b/sms | "capability of sending 25,000 messages in one go"; "15 secs delivery time for transactional messages"; "250 Mn messages capacity by a leading bank"; 99.99% uptime |
| S26 | https://www.airtel.in/press-release/10-2026/airtel-business-launches-iq-gateway-indias-first-business-communications-platform-with-telco-grade-network-intelligence-for-safe-enterprise-messaging/ | IQ Gateway (Oct 2026): SMS + WhatsApp + RCS + voice, fallback to backup providers; **no TPS or volume figure** (first 100k chars read) |
| S27 | https://www.jio.com/business/services/cpaas/products/jiocx-rcs | JioCX RCS marketing page; **no TPS or volume figure** |
| S28 | https://telecomtalk.info/bsnl-introduces-bulk-sms-service/173949/ | BSNL bulk SMS via web portal/API; **no TPS figure** |
| S29 | https://www.berec.europa.eu/index%2ephp/system/files/2026-05/5_Sanjay_KUMAR_TRAI.pdf (TRAI, Sanjay Kumar, "Combating Fraud", 21 May 2026) | Per-day averages: total outgoing SMS 6.63 bn; commercial SMS 2.30 bn (34.67%); commercial SMS blocked by DLT due to DND 60 mn (2.61%) |
| S30 | https://developers.sinch.com/docs/sms/smpp/connectivity | SMPP definitions: throughput = "maximum number of MT messages per second … via the SMPP account"; default 10 MT/s per bind; window 10; 2 parallel connections per host/system_id |
| S31 | https://indiacsr.in/?p=192838 | VeUp OmniChannel: "5,000 transactions per second at peak load" (unit undefined; promotional article) |
| S32 | https://developers.google.com/business-communications/rcs-business-messaging/reference/rest/v1/users/batchGet | Capability batch check: "Maximum 600 queries per minute (QPM)", regional endpoint, one region per request |
| S33 | Repo: `documentation/rcs-scale-2026-12-20/operator-capacity.md` §2 | Airtel's written reply to Relay (20 Dec 2026): SMS 500–600 TPS per bind (1,000 max); RCS 200–300 msg/s per connection |

---

## 2. Who they are and what they claim

**Company.** TrustSignal, founded by Mohammad Imran Shaikh (CEO; leads technology and platform engineering) and Shaikh
Saarah Fatima (marketing). HQ in Okhla Phase III, New Delhi, with offices in Delaware, Dubai, Riyadh and Bengaluru [S2].
Other profiles add Tushar Mitra as co-founder/CBO [S9]. Products: **Sigmo** (omnichannel dashboard), **Otify** (OTP),
**Xleo** (AI chatbot), **TrustCircle** (forum) [S1]. Google lists them as an RCS for Business partner for IN/US [S7].

**Operators.** None of TrustSignal's public pages names Jio, Airtel, Vi or a MaaP [S3, S4]. They mention "alliances with
top international operators" and "our telecom relationships" in general terms [S9]. The MoEngage guide says sends go out on "the RCS agent/bot ID
RBM uses" [S8], i.e. TrustSignal sends through Google RBM agents **(inferred: possibly also operator MaaPs; unverified)**.

**Published volume and speed claims, verbatim, and what they measure:**

| Claim (exact) | Where | What it measures **(inferred)** |
|---|---|---|
| "100B+" (conversations per year) | S2 | All channels, a whole year. 10¹¹ / 365 = **27.4 crore/day = ~3,170 msg/s average**. Unaudited marketing. |
| "Deliver OTPs globally in under 3 seconds" | S5 | Latency of one OTP from API to handset, not throughput |
| "Global text messaging with 99.9% delivery rates" | S1, S6 | SMS delivery ratio; method not stated |
| "99.9 %" API uptime | S2 | Availability |
| "3000+ brands" / "3500+ Costumers" | S1 / S2 | Customer count (the two pages disagree) |
| "10+ Billion Annual Messages … 600+ Operators" | Search snippet only; no page found | **(unverified)**: "600+ operators" matches Sinch's own claim, so the snippet may be mis-attributed |
| "hundreds of crores … within seconds" | **Not found in any public source** (site, news, interviews, LinkedIn search) | Most likely acceptance of a campaign upload into a queue, not delivery **(inferred)** |

**Scale check (inferred).** Tanla carries about 80% of India's RCS at 35 bn/yr, about 9.6 crore/day [S16]. So all Indian
business RCS is about **12 crore/day** (35 bn ÷ 0.8 ÷ 365 = 11.99 crore/day). That confirms the "~12 crore/day" estimate.
Even taken at face value, TrustSignal's all-channel 27 crore/day *average* is far below "hundreds of crores", and its RCS share has to sit inside
the roughly 20% of the market that Tanla does not carry, i.e. **≤ ~2.4 crore/day of RCS** **(inferred)**.

---

## 3. Architecture signals and REA evidence

### 3.1 Sigmo dashboard (public login page only)

Downloaded: `https://sigmo.ai/` (302 → `/auth/login`), `login.js`, `config.js` into
`/private/tmp/claude-501/s/371999867930/scratchpad/ts/{site,sigmo-js}/`.

| Observation | Evidence | Reading |
|---|---|---|
| `csrfmiddlewaretoken` form field and an `X-CSRFToken` header on POST `/auth/login` | login page HTML, `login.js` | **Django** server-rendered app **(inferred from Django's CSRF field name)** |
| `/static/assets/vendor/...`, `TemplateCustomizer`, `window.config.colors` | login HTML, `config.js` | A commercial Bootstrap admin template (Vuexy-style) with jQuery, SweetAlert2 and toastr. Server-rendered pages, not a SPA |
| `Server: nginx` | response headers of both JS files | nginx in front |
| 2FA flow: login reply `{twofa, totp, phone, email, redirect_url}`; TOTP modal | `login.js` and inline script | Account security only; nothing about sending |
| `const zoneinfo ="Asia/Calcutta"` | inline script | India timezone hard-coded |

REA run: `npx -y rea-agents@latest analyze-javascript-application <dir>/sigmo-js --detail complete --json`
(rea 7.2.0). Evidence `ev_e61fc7698816d33434e7e43eb0b826e32369da28991d683682ba52dda2e1b749`: 2 files parsed completely,
**0 routes**, 0 findings of interest. The campaign/upload screens sit behind the login and were **not examined, by design**.
The marketing site is WordPress + Elementor and still references `testwp.trustsignal.io` [S1]. It tells us nothing about the sending stack.

### 3.2 Published npm package `@resulticks/trustsignal-rcs` 0.30.0 [S12]

A React template builder that an integrator (maintainer `resulticks`, presumably the Resulticks martech platform
**(inferred)**) published for TrustSignal RCS. Tarball sha256 `5220ff2876e4a5dd40176026efb26bd841a4ea82a2dae3aec0d1fbb76add4ff3`,
downloaded with curl (not installed or executed) to `/private/tmp/claude-501/s/371999867930/scratchpad/ts/npm-rcs/`.

REA run: `npx -y rea-agents@latest analyze-javascript-application <dir>/npm-rcs/x/package --detail complete --json`.
Evidence `ev_8bd8d2678bafdfeae393d9682506d4e30a46a36daaea0a955bae5ab987cdaee0`. **The semantic pass was partial**: REA hit a
resource limit ("member-mutation analysis scheduled more than 524288 alias states") on the 2.5 MB bundle, so it
recorded 0 routes. I recovered the endpoints with a literal scan of the same file (`python3 -I`). Observed:

| Call in the bundle | Shape |
|---|---|
| `GET https://rcsapi.trustsignal.io/api/v1/bot?api_key=…&limit=50&page=1` | returns `bots[]` with `id, name, bot_id, status`; the UI keeps `status === "active"` |
| `POST https://rcsapi.trustsignal.io/api/v1/template?api_key=…&s=…` | JSON template; reply has `template.id`; template types `TEXT`, `RICH_CARD`, `CAROUSEL`, `MEDIA` |
| `/CommunicationSetting/GetRCSSettings`, `/Communication/UpsertRCSTemplate`, `/Communication/UploadDocuments` on a host-supplied `baseUrl` with `Bearer` | the **integrator's** own backend, not TrustSignal |

What this shows **(inferred)**: (a) one TrustSignal account lists **several bots** (the list is paginated, 50 per page), which
fits the industry practice of spreading traffic across many agents; (b) the API key travels in the query string,
the same as Relay's connector; (c) the package contains **no send, bulk or campaign endpoint**, so it gives no evidence about bulk acceptance.

### 3.3 Not found

No TrustSignal GitHub org, engineering blog, conference talk, status page, Postman collection, PyPI package or job
posting naming a stack (searched GitHub/npm/PyPI and the web; the GitHub CLI was not installed, so GitHub was searched
through the web only). The npm package `trustsignal-setup` (maintainer `chrismaz11`) appears to be an unrelated product with the same name **(unverified)**.
TrustSignal's only public SMS sample takes `to` as an **array** [S6], so their SMS API accepts several recipients per request. The repo
docs leave the RCS rate limit and bulk size as open questions [S22]. Ask TrustSignal directly.

---

## 4. How RCS is delivered in India and where the limits are

**Path.** Brand → aggregator (TrustSignal, Tanla, Gupshup, Relay…) → Google RBM or an operator MaaP → handset.
Google's send call targets **one phone number per request** (`/v1/phones/PHONE_NUMBER/agentMessages`) [S15]. There is no
broadcast send in RBM. Batch exists only for capability checks (`users.batchGet`, regional endpoint required since 4 May 2026)
[S14]. Airtel IQ also has a bulk capability check (500–10,000 numbers) and **no bulk send** [S22]. Operator MaaPs: Gupshup
got MaaP through Dotgo [S19]; Tanla runs Airtel's RCS platform [S16, S17]. The claim that Jio runs its own MaaP and Vi uses Dotgo comes from a
search summary only **(unverified)**.

**Per-account throughput (the carriers' own docs, in the repo) [S22]:**

| Carrier | Default | Raise |
|---|---|---|
| Airtel IQ | **40 TPS per customer ID**; excess gets 429 | email IQ support |
| Jio JBM | **≥200 TPS per account**, split across brands and assistants | ~3 working days |
| Vi RBM | account-level TPS, value not published | rbm-support |
| Google RBM direct | no per-agent QPS published in Google's docs (searched) **(unverified)** | — |

**Google's India promotional rules** [S13, S14] (transactional/OTP and replies to user messages are exempt):

| Reputation | Initial msgs per user per agent / 28 days | Unique users per agent / 28 days |
|---|---|---|
| High | 8 | 300 M |
| Medium | 4 | 25 M |
| Low (all new agents) | 2 | 1 M |

Further rules: a cross-agent daily cap per user across *all* low-reputation agents (since 1 Apr 2026), and businesses may initiate
only between **7 AM and 10 PM**.

**What that means for 500 crore/day (inferred arithmetic):**

| Quantity | Value |
|---|---|
| 500 crore/day over 24 h | 57,870 msg/s |
| 500 crore/day inside the 7–22 window (54,000 s) for promotional | **92,593 msg/s** |
| Jio accounts at 200 TPS for 92,593/s | **463** |
| Airtel customer IDs at 40 TPS for 92,593/s | **2,315** |
| Max promotional sends by one high-reputation agent | 300 M × 8 = 240 crore / 28 days = **8.6 crore/day** |
| High-reputation agents needed for 500 crore/day promotional | 500 ÷ 8.6 = **≥ 59** (more in practice) |
| Messages per RCS user per day, 500 crore ÷ 55 crore users [S18] | **≈ 9 per user per day**, versus Google's 8 per agent per *28 days* |
| Ratio to all Indian business RCS today (12 crore/day) | **≈ 42×** |

---

## 4a. Published per-second figures for Indian operators and aggregators (SMS and RCS)

Added 20 Dec 2026 after the owner asked why Airtel's number and Relay's measured number differ. **Each figure counts a
different stage.** The table says which one.

**Three stages a "per second" figure can count (definitions):**

| Stage | What is counted | Example |
|---|---|---|
| **A. API acceptance** | Requests (or rows) a platform accepts and queues per second. Says nothing about sending. | Twilio bulk: 10,000 recipients per request, `202 Accepted` [S20]; Relay's own API measurement |
| **B. Carrier submit** | Messages the operator accepts per second on one bind / connection / account: SMPP `submit_sm` (one per **segment**) or one RCS API call per recipient. Above it: `ESME_RTHROTTLED` (SMPP) or HTTP 429. | Airtel SMS 500–600 TPS **per bind** [S33]; Jio JBM 200 TPS **per account**; Airtel IQ RCS 40 TPS **per customer ID** [S22] |
| **C. Handset delivery** | Messages that reached phones (DLR `DELIVERED`). Depends on phones being on, RCS reach, DND, TTL. Comes back seconds to hours later. | Airtel "15 secs delivery time for transactional messages" [S25] is a **latency**, not a rate |

**Public figures found (exact wording):**

| Who | Channel | Figure, verbatim | Stage / unit **(inferred where not stated)** | Source |
|---|---|---|---|---|
| Airtel IQ | WhatsApp | "WhatsApp Business API supports 250 transactions per second" | B, scope (per account? per number?) not stated | S24 |
| Airtel | SMS | "capability of sending 25,000 messages in one go" | A: batch size per upload/request, **not a per-second rate** | S25 |
| Airtel | SMS | "15 secs delivery time for transactional messages" | C: latency of one message, method not stated | S25 |
| Airtel | SMS | "250 Mn messages capacity by a leading bank" | volume with **no time period** | S25 |
| Airtel IQ | — | "50M+ messages delivered for a large bank" | cumulative volume, no period | S24 |
| Airtel IQ Gateway | SMS/RCS/WhatsApp/voice | no TPS or volume published | — | S26 |
| Airtel (written reply to Relay, not public) | SMS / RCS | SMS 500–600 TPS per bind, up to 1,000; RCS 200–300/s per connection | B, per bind / per connection | S33 |
| Airtel IQ RCS API doc (in repo) | RCS | 40 TPS per customer ID default, then 429 | B, per customer ID | S22 |
| Jio | RCS | public JioCX page: no TPS; JBM doc (in repo): "minimum of 200 TPS … at an account level" | B, per account | S27, S22 |
| Vi | RCS | Vi RBM doc: TPS per account, value "configured for your account", not published | B, per account | S22 |
| Vi / BSNL | SMS | **no public TPS found** (searched) | — | S28 |
| VIDEOCON | SMS | not searched publicly; see `documentation/videocon/` | — | — |
| Google RBM | RCS | send = 1 phone per request, no published send QPS; capability batch check "Maximum 600 queries per minute (QPM)" | B (send QPS **unverified**); check QPM = 10/s | S15, S32 |
| Sinch (global, for definitions) | SMS SMPP | default 10 MT/s **per bind**, window 10, 2 connections per host/system_id | B, per bind | S30 |
| VeUp (Indian aggregator) | SMS+WA+RCS | "5,000 transactions per second at peak load" | undefined "transaction"; self-reported **(unverified)** | S31 |
| Tanla | RCS | "approximately 35 billion RCS messages annually" | volume per year = 9.6 crore/day = ~1,110/s average **(calc)** | S16 |
| TrustSignal | all | "100B+" conversations/yr; "OTPs … under 3 seconds" | volume/yr (~3,170/s avg **(calc)**); C latency | S2, S5 |

**The whole country, for scale (TRAI, per-day averages, 21 May 2026) [S29]:** total outgoing SMS **6.63 bn/day**
(≈76,700/s average **(calc)**); commercial SMS **2.30 bn/day = 230 crore/day** (≈26,600/s average **(calc)**), of which 60 mn
(2.61%) were blocked by DLT for DND. Other 2026 TRAI releases give somewhat different commercial totals (the repo's
capacity notes use 250–273 crore/day; not re-checked here). **500 crore/day is about twice all commercial SMS sent in India
today, and about 40× all business RCS (~12 crore/day) (calc).** 100 crore/day is about 43% of national commercial SMS.

**Why Airtel's figure and Relay's measured figure both hold (inferred):**
- Airtel's 500–600 (max 1,000) TPS is stage B **for one bind**. Relay's ~22,000 msg/s (one 2-vCPU server, fake SMSC,
  `operator-capacity.md` §2) is stage A+B **across all binds together**, against a simulator that does not throttle. They
  are not comparable numbers.
- Real throughput to Airtel = binds granted × TPS per bind (÷ segments per message). Relay can fill one bind ~3× over (window
  100 ÷ 30 ms), so **the operator grant is the ceiling, not Relay**.
- Required SMS binds for 500 crore/day at the busy hour: ~261 at 1,000 TPS or ~521 at 500 TPS if all traffic went to Airtel
  (`operator-capacity.md` §4). RCS: hundreds of Jio accounts or thousands of Airtel customer IDs at default TPS (section 4).
- **No operator publishes a public TPS for SMS or RCS** (Airtel, Jio, Vi, BSNL searched). The figures that matter are the ones in
  each operator's contract or onboarding document, so **ask each operator in writing** for TPS per bind and per account,
  whether TPS counts segments or messages, the maximum binds per account/IP, the DLR return rate, and separate
  promotional and transactional limits (the full list is in `operator-capacity.md` §5).

---

## 5. How comparable platforms do it (sourced only)

- **Twilio Bulk Messaging API** [S20]: one request carries **up to 10,000 recipients**; returns **202 Accepted** with an
  `operationId` and processes asynchronously; campaigns up to 1 M recipients via stored recipient groups; **"Your existing
  messages per second (MPS) limits still apply."** Acceptance is decoupled from carrier pacing. This is the pattern behind
  "crores accepted in seconds".
- **Segment Centrifuge (Twilio)** [S21]: 400,000 outbound HTTP requests/s in production, 2 M/s in load tests, ~1 M msg/s
  through Kafka; **separate queues per customer + endpoint** so that "a single failing API will only affect messages bound for a single
  endpoint"; execution order stored in a relational DB to allow reprioritisation. This is the right model for per-carrier-account pacing.
- **Gupshup** [S19]: >50 M RCS/month in India (Dec 2023), single API across 30 channels, MaaP via Dotgo. No throughput details were published.
- **Tanla** [S16]: 35 bn RCS/yr, ~80% share, and runs Airtel's platform. No public architecture details.
- Infobip, Netcore and Karix: no public engineering details on bulk/Kafka found in this pass.

---

## 6. Assessment: is "hundreds of crores within seconds" plausible?

- **As handset delivery: no.** 100 crore in 10 s is 10 crore msg/s. Google RBM takes one phone per call [S15]. Carrier
  accounts give 40–200 TPS each [S22]. Google caps promotional reach per agent per 28 days [S13]. The whole country does ~12
  crore business RCS a day [S16]. Delivery receipts also arrive over minutes to hours (TTL up to 15 days) [S15].
- **As API acceptance: yes, and that is probably what is meant (inferred).** A campaign of 100 crore rows can be uploaded,
  validated and acknowledged in seconds when the platform stores the *campaign* (template + recipient file) and not 100
  crore message rows, then fans out at whatever the carrier accounts allow. Twilio's bulk API documents exactly this
  split [S20].
- **The ceiling for Relay** = Σ over carrier accounts (TPS each) within the allowed hours, further capped by per-agent and per-user
  rules for promotional traffic. With one TrustSignal account, Relay inherits TrustSignal's (unknown) rate limit and
  pool. TrustSignal itself must spread traffic over many bots/agents and operator accounts [S12, S8] **(inferred)**.
- **What Relay's own engineering decides:** acceptance throughput (bulk ingest), queueing and pacing across many accounts
  without head-of-line blocking, webhook ingest for delivered/read (2–3 events per message), storage per message, and
  avoiding retry storms on 429 (today ~98% of attempts above carrier TPS get 429, per `rcs-findings.md`).

---

## 7. Concrete lessons for Relay

1. **Separate "accepted" from "sent" in the product and the API.** Add a bulk/campaign ingest that takes a template plus
   up to 10k recipients per request (or a CSV/Parquet upload) and returns 202 + a job id [S20]. Store the campaign once and
   recipients columnar/compressed, not one row per message, until the message is actually sent. This is how "crores in seconds" can be offered honestly.
2. **Many carrier accounts per carrier.** `RCSRouter.gateways` is `map[carrier]RCSGateway` today, one account per carrier
   (`rcs-findings.md`). Make it a pool of accounts/agents, each with its own token bucket set to its contracted TPS. At 500 crore/day that
   means hundreds of Jio accounts or thousands of Airtel customer IDs at default TPS (section 4), so **negotiate TPS raises**.
3. **One queue partition per account/agent** (Kafka topic partitioned by account, or the Centrifuge-style DB queue) so one
   throttled or failing account never blocks the others [S21]. Rate-limit *before* calling the carrier and treat 429 as back-pressure, not a terminal error.
4. **Ask TrustSignal in writing:** RCS TPS per API key, whether a multi-recipient/bulk RCS endpoint exists (their SMS API
   takes a `to` array [S6]), how many bots/agents per account, their reputation tier per agent, webhook source IPs and webhook
   rate. Without this, TrustSignal is a black-box cap on Relay's RCS throughput.
5. **Plan for Google's reputation rules**: track per-user, per-agent 28-day counts and the 7–22 window *before* sending, so
   capped messages fall back to SMS instead of costing a 429 [S13]. Transactional/OTP traffic gets its own lane (exempt from the caps).
6. **Size the DLR side like the send side**: delivered plus read webhooks at 2–3× the send rate, on separate ingest instances,
   appended in batches to the outcome store (see `capacity-500-crore.md`).
7. **Realistic targets**: build the ingest for hundreds of thousands of rows/s (achievable on a few nodes per
   `capacity-500-crore.md`). Report **sent/s per carrier account** as the real throughput, and expect RCS delivered volume
   to be bounded by accounts × TPS × allowed hours, not by Relay's servers.

---

## 8. Open items

- TrustSignal RCS rate limit, bulk endpoint, bots per account: **ask TrustSignal** (needs the owner's account manager).
- Sigmo's campaign upload flow sits behind the login: not examined, by design.
- Google RBM per-agent QPS: not published in docs. Ask the RBM partner manager or check the Cloud console quota.
- The source for "hundreds of crores in seconds": ask whoever heard it for the deck or recording. No public source exists.
- Public operator TPS (section 4a): none published by Airtel, Jio, Vi or BSNL for SMS or RCS. Not read: Airtel's IPPB case
  study PDF (text not extractable here) and SBI's 2024 bulk SMS/WhatsApp/RCS RFP (server timed out). Both may state
  TPS requirements that large Indian buyers ask for.
