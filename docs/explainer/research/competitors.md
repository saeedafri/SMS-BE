# Competitor REA: Indian business messaging (CPaaS), as of 2026-12-20

Scope: SMS over operator binds with TRAI DLT, RCS (Airtel/Vi/Jio/Google), WhatsApp, email; self-serve dashboard plus API; the product's promise is "charge only on delivery, refund otherwise".

## How to read this

- Each claim ends with a source tag `[S#]`. The full list (URL, publisher, date) is at the end.
- Confidence tags:
  - **[H]** I read the primary page myself (vendor page, filing, regulator text, or the article that reports it).
  - **[M]** Secondary source, or only a search snippet that I could not open in full.
  - **[L]** A single weak source, or sources that disagree.
- **OLD** marks a source older than 18 months (before June 2025).
- "Undated" means the page shows no publication date. I accessed all of them on 2026-12-20.
- "Contact sales" means the vendor publishes no India rate for that item.
- I made up no numbers. Where I found no figure, the text says "not found".

---

## 1. Market context (applies to every competitor)

**Regulation**
- The TCCCPR Second Amendment of February 2025 sets these rules [S1] [H]:
  - Telemarketing from 10-digit numbers is banned. Promotional calls use the 140 series; transactional and service calls use the 1600 series.
  - Header suffixes are -P, -S, -T and -G.
  - A sender that violates the rules loses outgoing service for 15 days on a first offence. Repeat offenders are disconnected for one year and blacklisted.
  - Access providers face financial disincentives of ₹2 lakh, ₹5 lakh and ₹10 lakh.
  - Consumers have 7 days to complain.
  - A sender may not ask again for consent for 90 days after an opt-out.
- A TRAI directive of November 2025 bans generic template variables. Every variable must carry a tag such as #numeric#, #url# or #cbn#. URLs, APKs, OTT links and callback numbers are delivered only if they are pre-whitelisted on DLT. Carriers reject content that does not match its tag [S2] [H].
- A third TCCCPR amendment was under consultation in April 2026. I could not confirm whether it is final [S3] [M].
- **DLT registration cost and time:**
  - Fee: ₹5,900 one-time on the first DLT platform, free on the others. The customer registers the entity, not the CPaaS [S4] [H].
  - Approval time: about 3–7 business days for an entity, and 1–3 days for headers and templates. Syncing across portals can add 3–7 business days. These figures come from Exotel's documentation [S5] [M].

**Operator economics**
- Exotel says Indian operators charge for each SMS submitted, even when it is never delivered. That is why failed SMS are billed [S6] [H, page created 2025-10-03].
- In December 2025, Jio, Airtel and Vi asked TRAI to raise the A2P SMS deterrent charge from about ₹0.07 to about ₹0.12. This is a proposal. I found no notified final rate [S7] [M].

**RCS**
- Infobip's 2026 report puts India's RCS interactions up 70%, with 550M RCS users (published 2026-05-21) [S8] [H].
- Jio's new RCS business rates took effect 2026-09-01. The previous flat rate was ₹0.08–0.10 [S9] [H]. The new rates are:
  - Marketing: ₹0.27–0.30
  - Transactional: ₹0.25
  - OTP: ₹0.11–0.16
- Airtel is using Tanla's MaaP for RCS (June 2026). One outlet reports that Tanla carries about 35B RCS messages a year, nearly 80% of India's RCS traffic [S10] [L: single outlet].

**WhatsApp**
- Meta bills per *delivered* message: "Businesses are only charged when a message is delivered." [S11] [H]
- Meta's India changes and their dates [S11] [H]:
  - Marketing rates rose on 2026-01-01.
  - Authentication-international rose on 2026-04-01.
  - Service messages became chargeable on 2026-10-01, after 1,000 free per number per month.
- Third-party sources put the India rate card at about ₹0.8631 for marketing and ₹0.115 for utility and authentication [S12] [M]. Another source gives higher figures, so treat these as provisional [L].

**Telco moving up the stack**
- Airtel Business launched IQ Gateway on 2026-10-05 [S13] [H]:
  - Channels: SMS, WhatsApp, RCS, voice and silent authentication on one control plane.
  - Built-in DLT, multi-provider failover and network-level DLRs.
  - Aimed at BFSI, government and logistics. Pricing is not published.

**Market health**
- Proximus Global, which includes Route Mobile, saw Q4 2025 revenue fall 22.2% year on year to €368M. It took a €275M goodwill impairment and cited "slowdown of the CPaaS SMS market" [S14] [M].
- Gupshup India's revenue fell 5.3% in FY25 [S20] [H].

---

## 2. Competitor profiles

### 2.1 Twilio (US, global developer CPaaS)
- **Positioning:** a developer-first global API. In India it is used mostly by multinationals and startups that need one global vendor. It sold its Indian aggregator, ValueFirst, to Tanla in 2023 [S15] [M].
- **Channels:** SMS, WhatsApp, voice, email (SendGrid), Verify, and RCS (RCS volume grew about 5x quarter on quarter in Q4 2025) [S16] [M].
- **India SMS price:** $0.0832 per outbound segment, "current as of November 2026" [S17] [H]. Other charges:
  - A failed-message fee of $0.001 for messages in "Failed" status, since 2024-09-30 [S17] [H] [S18] [M].
  - Engagement Suite: $0.015 per message.
  - SMS pumping protection: $0.025 per message.
  - Committed-use and alphanumeric discounts: contact sales.
- **Billing model:** charged at send, not on delivery. Failures add a fee rather than earning a refund [S17] [H].
- **India specifics** [S19] [H]:
  - The domestic route needs DLT and takes 10 business days to pre-register.
  - Only DLT-registered alphanumeric sender IDs are supported. Promotional sending is "exploring", meaning not supported.
  - No two-way SMS.
  - The international route skips DLT and arrives from random short codes.
- **SLA:** 99.95% monthly API availability, or 99.99% on Enterprise Edition. Credits are 10%. Handset delivery is explicitly not covered (updated 2026-04-09) [S21] [H].
- **Throughput:** no India MPS figure published (not found).
- **Developer experience:** strong; SDKs, webhooks, docs (general reputation). G2 rates it about 4.1/5 from about 528 reviews. Common cons: cost at scale, slow support, billing surprises, learning curve [S22] [M].
- **Go-to-market:** self-serve plus enterprise sales, and global marketplaces.
- **Scale:** FY2025 revenue $5.07B (up 14%). Messaging is about 58% of revenue and grew 18% [S16] [M].

### 2.2 Gupshup (India/US, conversational messaging)
- **Positioning:** a conversational and WhatsApp-led platform, now repositioning around AI agents. It says AI is 25–30% of its global revenue [S23] [M].
- **Channels:** SMS, WhatsApp, RCS, voice, and bots [S24] [M].
- **Pricing:**
  - WhatsApp self-serve: reported as $0.001 per message on top of Meta's fee, plus a 6% markup on marketing sent through the Cloud API instead of MM Lite from 2026-01-01 [S24] [L: third-party].
  - India SMS: not published. Contact sales [S25] [M].
- **Onboarding:** SMS goes through a sales-assisted DLT form. The Gupshup team maps the PE ID and issues credentials [S25] [M].
- **Throughput and scale:** "10B+ messages per month" and "120B+ a year" are company claims [S26] [M]. No TPS published.
- **Reviews:** G2 4.4/5 from about 66 reviews. Cons: dashboard issues, mixed support, WhatsApp markups, slow template loading [S27] [M].
- **Scale:** the India entity's FY25 revenue was ₹1,943 cr, down 5.3% from ₹2,051 cr. Profit fell from ₹54 cr to ₹26 cr. EBITDA margin was 3.91%, and payments to solution providers were ₹1,245 cr, about 65% of costs (Entrackr, 2026-04-02) [S20] [H]. Raised $60M+ in July 2025, with unicorn status "hanging" [S28] [M].
- **Go-to-market:** enterprise sales plus self-serve WhatsApp, and listed on AWS Marketplace [S24] [M].

### 2.3 Route Mobile (Proximus Global)
- **Positioning:** a carrier-grade enterprise and wholesale A2P aggregator, part of Proximus Global with BICS and TeleSign [S14] [M].
- **Channels:** SMS, RCS, WhatsApp and other IP messaging. RCS, WhatsApp and IP messaging earned about ₹128 cr in Q2 FY27, more than 10% of revenue [S29] [M].
- **Pricing:** contact sales (not found published).
- **Throughput:** no TPS published (not found).
- **Scale:**
  - FY25 revenue ₹4,575.62 cr, PAT ₹333.93 cr (press release 2025-05-07) [S30] [H].
  - 156B billable transactions in FY25 [S31] [M].
  - Q2 FY27: revenue ₹1,179.67 cr (up 5.4% year on year) and PAT ₹82.55 cr (2026-10-29) [S32] [H]. India segment revenue grew about 33.9% year on year [S29] [M].
  - Customers: "3,000+ active monthly billable clients" (corporate deck, 2024, OLD) [S31] [M].
- **Go-to-market:** direct enterprise sales, wholesale, and operator partnerships.

### 2.4 Tanla Platforms / Karix / ValueFirst
- **Positioning:** India's largest A2P player and the provider of operator DLT/scrubbing infrastructure (Trubloq). Karix (enterprise CPaaS) and ValueFirst (bought from Twilio for $42M, closed 2023-07-03) are subsidiaries [S15] [M].
- **Market share:**
  - Trubloq processes 63–70% of India's A2P SMS by company claims [S33] [L: figures vary].
  - About 80% of India's RCS traffic, per one outlet [S10] [L].
- **Channels:** SMS, RCS (MaaP for Vi and Airtel), WhatsApp, and Wisely.ai anti-fraud [S10] [M] [S34] [M].
- **Pricing:** contact sales (not found published).
- **Throughput:** Karix claims "sub-second delivery" for critical alerts. No TPS number published [S35] [L].
- **Scale:**
  - Q2 FY27 revenue about ₹1,352 cr (up 25.3% year on year) and PAT ₹146 cr. Enterprise communications is 92.3% of revenue (filing dated 2026-10-27) [S36] [M].
  - Q2 FY26 revenue was ₹1,078 cr [S34] [M].
  - Karix claims 2,500+ enterprise customers [S35] [L].
- **Go-to-market:** large enterprise and BFSI, plus operator platform deals with Vi and Airtel.

### 2.5 Kaleyra (Tata Communications)
- **Positioning:** Tata Communications' CPaaS since the 2023 acquisition. Sold to enterprises and BFSI alongside Tata's network and CCaaS business [S37] [H].
- **Channels:** SMS (two-way, link shortening), voice, WhatsApp, RCS, MMS, video, email and chatbots [S37] [H].
- **Pricing:** "pay-as-you-go… flexible pricing", but no rates published. Contact sales [S37] [H].
- **SLA and throughput:** claims "99.9% platform uptime" and elsewhere "99.99% availability", API response ≤5 ms. No TPS figure [S37] [H].
- **Onboarding:** a registration link exists. The page does not mention DLT help [S37] [H].
- **Scale:** Tata Communications' digital portfolio earned ₹10,621 cr in FY26 (up 16.7%), with no separate CPaaS line [S38] [M]. Juniper and Metrigy place it among the top 5 CPaaS vendors (vendor-cited) [S37] [M].

### 2.6 Infobip (Croatia, global omnichannel)
- **Positioning:** a global omnichannel CPaaS with heavy RCS marketing in India [S8] [H].
- **Channels:** SMS, RCS, WhatsApp, voice, email, and conversational AI.
- **Pricing:** India SMS and RCS rates are not published. RCS pricing "varies by destination, carrier, message type" [S39] [M]. One third-party lists RCS at ₹0.45–0.80 [L].
- **Onboarding:** the customer registers on DLT and supplies PAN and an authorisation letter. Infobip offers a regulatory email for help (undated docs) [S4] [H].
- **Throughput and SLA:** limits are set per endpoint, for example 100 requests per 10 s and 120 requests per minute on logs. No published SMS MPS [S40] [M].
- **Scale:** 2025 revenue up 17.5% and its first net profit; Americas are over 50% of revenue (Croatia Week citing Lider.hr) [S41] [M].

### 2.7 Sinch (Sweden)
- **Positioning:** a global CPaaS. Entered India by buying ACL Mobile for about $70M in 2020 (OLD), which then had 500+ enterprise customers and FY20 sales of about $65M [S42] [M, OLD].
- **Channels:** SMS, RCS and WhatsApp APIs on its India site, with offices in Noida, Mumbai and Kochi [S43] [M].
- **Pricing:** India rate not published. Use the calculator or contact sales [S44] [M].
- **Scale:** 2025 net sales SEK 27,080M, down from 28,712M (organic +1%). APAC is about 13% [S45] [M].

### 2.8 MSG91 (Walkover, Indore)
- **Positioning:** an SMB and startup-friendly Indian CPaaS (OTP, SMS, WhatsApp, RCS, email, voice).
- **SMS pricing:** about ₹0.25 at 5,000 SMS, falling to about ₹0.16 at the top slab, plus 18% GST [S46] [M].
- **RCS pricing:** plans of ₹2,000, ₹5,000 or ₹10,000 per month, each a wallet "billed per rate card" (undated) [S47] [H].
- **Billing policy:**
  - "All the failed messages are charged", except blacklisted numbers. Failures on DND numbers are charged (undated) [S48] [H].
  - Terms: "doesn't refund the credits for undeliverable messages". The service "neither claims nor guarantees the availability" (terms dated 2012-11-07, still live) [S49] [H].
- **Throughput:** no TPS. It claims OTPs are processed in under 0.5 s internally and that failures are retried on another route [S50] [M].
- **Reviews:** G2 about 4.6/5 (200+ reviews), Capterra 4.7 (42 reviews). Cons: cluttered dashboard, delayed DLRs, slow resolution of complex issues [S51] [M].
- **Go-to-market:**
  - Self-serve, with a white-label reseller programme (claims 1,000+ resellers). Accounts above 5 lakh SMS a month qualify as resellers [S52] [M].
  - Listed on AWS Marketplace [S51] [M].

### 2.9 Exotel (Bengaluru)
- **Positioning:** voice and contact-centre-first ("AI-led CX"), with SMS and WhatsApp as add-ons for Indian mid-market and enterprise customers.
- **Pricing:**
  - Plan-based credits (₹1 = 1 credit). The Dabbler plan costs ₹9,999 for 5 months. A fair-usage policy applies [S53] [M].
  - SMS per-part rates: contact sales [S54] [H].
- **Billing policy:**
  - Its pricing docs say messages "delivered to the handset or handed to the operator are charged". DLT-scrub rejections are not charged [S54] [H].
  - Its FAQ says it has "no choice but to bill you for the SMSs that were not sent" [S6] [H].
- **Reviews:** G2 4.4/5 (90 reviews), Capterra 4.3. Cons: slow support, and SMS-specific data is thin [S55] [M].
- **Scale:** FY25 operating revenue ₹490.5 cr and profit ₹20 cr, against a ₹37 cr loss in FY24 [S56] [M].

### 2.10 Plivo (US/Bengaluru)
- **Positioning:** a developer API (voice and SMS). Its comparison pages target Gupshup, Exotel and Route Mobile customers [S57] [M].
- **India SMS** (undated page) [S58] [H]:
  - Prices: domestic DLT ₹0.20 per SMS; international (ILDO) route $0.08.
  - Not supported: inbound/two-way SMS and numeric sender IDs.
  - Sender IDs are provisioned instantly with no fee. Only Indian entities can use DLT; Plivo support whitelists headers and templates. Handset DLRs are supported.
- **Throughput:** not stated [S58] [H].
- **Scale:** revenue is unconfirmed (third-party estimates range from about $70M to $133M). Says it is profitable and has 70,000+ customers [S59] [L].

### 2.11 Textlocal (India)
- **Positioning:** SMB bulk SMS with a web UI.
- **Pricing:** 5,000 SMS for ₹1,475 (29.5 paise each) and 10 lakh for ₹2,00,000 (20 paise each), including 2.5 paise DLT scrubbing, plus GST [S60] [M].
- **Complaint:** a Capterra listing says Textlocal is "not registered as telemarketer with Airtel" (undated) [S60] [L].
- **Throughput, SLA, delivery billing:** not found.

### 2.12 Fast2SMS (India)
- **Positioning:** a self-serve prepaid bulk SMS service for micro-businesses, with WhatsApp and voice.
- **DLT SMS price slabs** [S61] [H]:

| Recharge (₹) | Per SMS (₹) | Rate validity |
|---|---|---|
| 100–3,999 | 0.25 | Unlimited |
| 4,000–7,999 | 0.21 | 6 months |
| 8,000–13,999 | 0.19 | 6 months |
| 14,000–59,999 | 0.17 | 12 months |
| 60,000–1,29,999 | 0.15 | 12 months |
| 1,30,000–5,99,999 | 0.13 | 12 months |
| 6,00,000 or more | 0.11 | 24 months |

  GST is extra. The page says "pay per SMS sent". "Quick SMS" without DLT is priced higher (₹5 by other sources [M]) [S61] [H].
- **Billing policy:** "we do not offer any refund for Failed SMS… and for wallet balance which is left and unused" (undated) [S62] [H].
- **Reviews:** G2 has 0 reviews [S63] [M].

### 2.13 ValueFirst (Tanla since 2023)
- **Positioning:** an enterprise CPaaS (SMS, RCS, WhatsApp, voice, email). Before Twilio bought it, it processed 42B+ SMS a year (OLD) [S15] [M].
- **Ownership:** Tanla completed the purchase from Twilio on 2023-07-03 for $42M [S15] [M]. Tanla closed ValueFirst's overseas business in Q2 FY27 [S36] [M].
- **Pricing and throughput:** contact sales (not found).

---

## 3. Comparison table

"n/p" means not published.

| Vendor | Main India segment | Channels (S/R/W/V/E/OTP) | Public India SMS price | Billing on failure | Self-serve SMS | DLT help | Published TPS | Scale signal |
|---|---|---|---|---|---|---|---|---|
| Twilio | MNCs, startups | S R W V E OTP | $0.0832/seg [H] | Charged + $0.001 failed fee [H] | Yes (10-day domestic pre-reg) [H] | Customer registers first [H] | n/p | $5.07B FY25 [M] |
| Gupshup | Enterprise, conversational | S R W V – bots | n/p, sales [M] | n/p | WA yes; SMS via sales form [M] | Onboarding team maps PE ID [M] | n/p | India ₹1,943 cr FY25 [H] |
| Route Mobile | Enterprise, wholesale | S R W V E OTP | n/p | n/p | No (sales) | n/p | n/p | ₹4,576 cr FY25 [H] |
| Tanla / Karix / ValueFirst | Large enterprise, BFSI, operators | S R W V E | n/p | n/p | No (sales) | Runs Trubloq DLT [M] | n/p | ₹1,352 cr per quarter (Q2 FY27) [M] |
| Kaleyra (Tata) | Enterprise, BFSI | S R W V E | n/p ("PAYG") [H] | n/p | Signup link [H] | Not mentioned [H] | n/p (99.9/99.99% uptime) [H] | Not broken out |
| Infobip | Enterprise | S R W V E | n/p [M] | n/p | Yes (global) | Customer registers; email help [H] | Per-endpoint limits [M] | +17.5% 2025 [M] |
| Sinch | Enterprise (ex-ACL) | S R W V E | n/p [M] | n/p | Calculator | n/p | n/p | SEK 27.1B 2025 [M] |
| MSG91 | SMB, startups | S R W V E OTP | ~₹0.16–0.25 [M] | **Charged, no refund** [H] | Yes | Help articles [M] | n/p (OTP processed <0.5 s) [M] | n/p |
| Exotel | Mid-market, CX | S W V (+RCS) | n/p for SMS [H] | **Charged** [H] | Plans [M] | Docs [M] | n/p | ₹490.5 cr FY25 [M] |
| Plivo | Developers | S V (+WA) | ₹0.20 DLT [H] | n/p | Yes | Support whitelists [H] | n/p | Est. $70–133M [L] |
| Textlocal | SMB | S (+WA) | 20–29.5 paise [M] | n/p | Yes | n/p | n/p | n/p |
| Fast2SMS | Micro-SMB | S W V | ₹0.11–0.25 [H] | **No refund** [H] | Yes | Free DLT help [M] | n/p | n/p |
| Airtel IQ Gateway (telco) | BFSI, government, logistics | S R W V + silent auth | n/p [H] | n/p | No | Native DLT [H] | n/p | Airtel has 650M+ subscribers [H] |

---

## 4. Where a new entrant can win (evidence-backed only)

1. **Billing only on delivery is rare in Indian SMS.**
   - *Evidence:*
     - MSG91 charges all failed messages and its terms refuse refunds [S48] [S49] [H].
     - Fast2SMS offers "no refund for Failed SMS" [S62] [H].
     - Exotel charges anything "handed to the operator" [S54] [H].
     - Twilio adds a fee to failures rather than refunding [S17] [H].
   - *Precedent that buyers accept the model:* Meta bills WhatsApp only on delivery [S11] [H].
   - *Not unique:* SMSGatewayHub sells a "Delivery SMS" add-on that refunds undelivered credits *monthly* [S64] [H]. The open space is per-message, real-time refunds shown in the ledger, not the idea itself.
   - *Risk:* operators charge on submission [S6] [H], and the telcos want the deterrent charge raised to about ₹0.12 [S7] [M]. A delivery-only price has to absorb the cost of non-delivery.

2. **Enterprise-grade platforms do not publish India rates.**
   - *Evidence:* no published India SMS price from Gupshup [S25], Route Mobile, Tanla/Karix, Kaleyra [S37], Infobip [S39], Sinch [S44] or Exotel [S54].
   - The vendors that do publish (MSG91, Fast2SMS, Textlocal, Plivo) are SMB or developer tools, with weak SLAs or refund terms [S49] [S62].
   - *The gap:* a published INR rate card together with an enterprise SLA.

3. **DLT onboarding and the 2025 variable-tagging rules create friction.**
   - *Evidence:*
     - The customer must register on DLT themselves [S4] [H]: 3–7 business days, plus more for cross-portal sync [S5] [M].
     - Twilio's domestic route takes 10 business days and has no promotional sending and no two-way [S19] [H].
     - Since November 2025, untagged or mismatched variables and non-whitelisted URLs are rejected by carriers [S2] [H].
   - *The gap:* guided DLT setup plus pre-send template and variable validation, so customers do not pay for, or lose, messages to scrubbing rejections. (Exotel already declines to charge for DLT-scrub rejections [S54].)

4. **Global developer APIs are weak on Indian domestic routes.**
   - *Evidence:*
     - Twilio India costs about $0.0832 per segment, roughly 3–4x Plivo's ₹0.20 domestic rate at current exchange rates, and offers no two-way or promotional sending [S17] [S19] [S58] [H].
     - Plivo has no two-way either [S58] [H].
     - Vonage reportedly stopped domestic India SMS in March 2025 [S65] [L].
   - *The gap:* a developer-quality API on direct domestic binds.

5. **Delivery transparency and support are common complaints.**
   - *Evidence:*
     - MSG91: delayed DLRs [S51].
     - Gupshup: dashboard and support issues [S27].
     - Twilio: billing surprises and slow support [S22].
     - Exotel: slow support [S55].
     - All of these are [M].
   - *The gap:* real-time "sent vs delivered" states, with each one tied to a ledger entry.

6. **RCS is growing, but its supply is concentrated.**
   - *Evidence:*
     - India RCS interactions are up 70% and there are 550M users [S8] [H].
     - RCS, WhatsApp and IP messaging are now more than 10% of Route Mobile's revenue [S29] [M].
     - Jio's RCS rates rose 3x on 2026-09-01 [S9] [H].
     - Tanla runs the MaaP for Vi and Airtel and reportedly carries about 80% of RCS traffic [S10] [L].
   - *The gap:* aggregating several RCS vendors with automatic SMS fallback. *Risk:* dependence on Tanla and Google for supply.

**Threats to weigh**
- Airtel is selling its own multi-channel gateway directly to BFSI and government [S13] [H].
- Incumbents run thin margins: Gupshup India's EBITDA margin is 3.91% [S20] [H], and Route Mobile's gross margin is 22.4% [S29] [M]. That limits room to undercut on price.
- Proximus cites an SMS market slowdown [S14] [M], and Meta's WhatsApp authentication rate of about ₹0.115 is close to SMS prices [S12] [M].
- Internal caveat, from the repo's CLAUDE.md, not external research: the product's WhatsApp and Email providers are fakes today. Any claim to be "omnichannel" against these competitors needs real providers first.

---

## 5. Sources

- **S1** https://www.fonearena.com/blog/446114/trai-tcccpr-2025-tougher-rules-spam-calls-sms.html (FoneArena, 2025-02-13)
- **S2** https://www.twilio.com/en-us/guidelines/in/sms (Twilio, undated; cites TRAI directive of November 2025)
- **S3** https://www.trai.gov.in/sites/default/files/2026-04/VIL%20comments%20to%20the%20TRAI%20draft%20TCCCPR%203rd%20amendment%20_%2019Apr2026.pdf (TRAI / Vodafone Idea, 2026-04-19; read from search snippet only)
- **S4** https://www.infobip.com/docs/essentials/asia-registration/dlt-registration (Infobip docs, undated)
- **S5** https://developer.exotel.com/docs/sms-support/dlt-entity-registration (Exotel docs, undated; read from snippet)
- **S6** https://docs.exotel.com/messaging-apis/why-do-you-charge-for-failed-smss (Exotel, created 2025-10-03)
- **S7** https://telecomlive.in/web/?p=981593 (TelecomLive, about December 2025; read from snippet)
- **S8** https://www.infobip.com/news/infobip-messaging-trends-report-2026-india (Infobip, 2026-05-21)
- **S9** https://inc42.com/buzz/jio-introduces-new-rcs-business-messaging-rates-for-iphone-users-in-india/ (Inc42, 2026-09-09)
- **S10** https://telecomtalk.info/tanla-partners-airtel-to-enable-rcs-businesses/1008097/ and https://mobileecosystemforum.com/2026/06/25/rcs-in-india-bharti-airtel-adds-a-maap/ (TelecomTalk / MEF, June 2026; both returned 403, content from search snippets)
- **S11** https://developers.facebook.com/docs/whatsapp/pricing (Meta, current)
- **S12** https://myoperator.com/blog/whatsapp-business-api-pricing-india-2026 (MyOperator, 2026; read from snippet)
- **S13** https://www.airtel.in/press-release/10-2026/airtel-business-launches-iq-gateway-indias-first-business-communications-platform-with-telco-grade-network-intelligence-for-safe-enterprise-messaging/ (Airtel, 2026-10-05)
- **S14** https://www.proximus.com/news/2026/202602-financial-results-q4-2025 (Proximus, February 2026; read from snippet)
- **S15** https://www.twilio.com/en-us/blog/tanla-to-buy-twilios-valuefirst-business (Twilio, 2023, OLD, updated with the closing) and https://app.mergerlinks.com/transactions/2023-07-20-valuefirst (MergerLinks)
- **S16** https://investors.twilio.com/news-releases/news-release-details/twilio-announces-fourth-quarter-and-full-year-2025-results (Twilio, 2026-02-12; read from snippet)
- **S17** https://www.twilio.com/en-us/sms/pricing/in (Twilio, "as of November 2026")
- **S18** https://support.twilio.com/hc/en-us/articles/27502337507483-Failed-Message-Processing-Fees (Twilio, 2024; read from snippet)
- **S19** = S2 (Twilio India guidelines)
- **S20** https://entrackr.com/fintrackr/gupshup-indias-profit-falls-52-amid-flat-scale-in-fy25-11446181 (Entrackr, 2026-04-02)
- **S21** https://twilio.com/en-us/legal/service-level-agreement/twilio-apis (Twilio, updated 2026-04-09)
- **S22** https://www.g2.com/products/twilio/reviews (G2, 2026 snapshot; read from snippet)
- **S23** https://inc42.com/features/gupshup-ai-rebuild-can-it-stay-ahead-of-the-platforms-it-runs-on/ (Inc42, 2026; read from snippet)
- **S24** https://m.aisensy.com/blog/gupshup-pricing/ and https://echai.ventures/d2c/r/gupshup-pricing--t5-d2c-r054 (third-party, 2026; read from snippets)
- **S25** https://crmsupport.freshworks.com/support/solutions/articles/50000005512-setting-up-sms-with-gupshup (Freshworks) and https://richautomate.in/blog/gupshup-pricing-india-2026 (RichAutomate, 2026; read from snippets)
- **S26** https://techcrunch.com/2025/07/22/gupshup-raises-60m-in-equity-and-debt-leaves-unicorn-status-hanging (TechCrunch, 2025-07-22) and https://india.entrepreneur.com/technology/inside-gupshups-next-ai-bet-to-power-enterprise-communications (Entrepreneur India, 2026); read from snippets
- **S27** https://www.g2.com/compare/gupshup-vs-infobip (G2, 2026 snapshot; read from snippet)
- **S28** = S26 (TechCrunch)
- **S29** https://www.investywise.com/route-mobile-q2-fy27-earnings-conference-call-transcript/ (Investywise, November 2026; read from snippet)
- **S30** https://routemobile.com/press-release/fy25-revenue-from-operations-stands-at-rs-4575-62-crore-pat-stands-at-rs-333-93-crore/ (Route Mobile, 2025-05-07)
- **S31** https://routemobile.com/compliance/2025/Route-Mobile-Ltd-Q4-FY25-Earnings-Call-Transcript.pdf (Route Mobile, May 2025) and https://routemobile.com/wp-content/uploads/2024/02/Corporate_Deck_2024.pdf (2024, OLD); read from snippets
- **S32** https://cxotoday.com/media-coverage/route-mobile-limited-announces-q2fy27-results/ (CXOToday, 2026-10-29)
- **S33** https://www.tanla.com/udayreddy/the-tanla-journey-how-this-indian-company-became-a-leader-in-cloud-based-communication-solutions (Tanla, undated) and https://hdfcsec.com/hsl.docs//Tanla%20-%20Update%20-%20Jul23%20-%20HSIE-202307191442519944993.pdf (HDFC Securities, July 2023, OLD); read from snippets
- **S34** https://tanlanewwebsite.blob.core.windows.net/assets/files/Q2_FY26_Financial_Factsheet.pdf (Tanla, October 2025; read from snippet)
- **S35** https://partners.optimove.com/integrations/karix (Optimove partner page, undated; read from snippet)
- **S36** https://www.angelone.in/news/stocks/tanla-platforms-share-price-in-focus-reports-25-3-revenue-growth-in-q2fy27 (Angel One, about 2026-10-28; read from snippet)
- **S37** https://www.tatacommunications.com/kaleyra/cpaas/sms-platform (Tata Communications, undated)
- **S38** https://www.angelone.in/news/stocks/tata-communications-reports-revenue-growth-in-fy26-results-declared-dividend (Angel One, about April 2026; read from snippet)
- **S39** https://www.infobip.com/pricing/rcs (Infobip, undated; read from snippet)
- **S40** https://www.infobip.com/docs/developer-resources/api-fundamentals/rate-limits-and-throttling (Infobip docs; read from snippet)
- **S41** https://www.croatiaweek.com/croatia-infobip-20-years-ai-global-growth/ (Croatia Week, 2026; read from snippet)
- **S42** https://techcrunch.com/2020/06/15/sinch-to-buy-indias-acl-mobile-for-70-million (TechCrunch, 2020, OLD) and https://inc42.com/buzz/swedish-firm-sinch-to-acquire-india-acl-mobile-in-70-mn-deal/ (Inc42, 2020, OLD)
- **S43** https://sinch.com/in/phone-numbers/features/ (Sinch India, undated; read from snippet)
- **S44** https://dev.to/apilover/how-much-does-the-sinch-sms-api-cost-n7p (dev.to, 2026; read from snippet)
- **S45** https://www.group.sinch.com/media/press-releases-and-news/2026/sinch-reports-fourth-quarter-and-full-year-2025-results--strengthened-financial-performance-and-continued-market-leadership/ (Sinch, 2026-02-17; read from snippet)
- **S46** https://echai.ventures/d2c/r/msg91-sms-pricing--t5-d2c-r063 and https://www.capterra.com/p/181053/Walkover-Web-Solutions/pricing/ (third-party, 2026; read from snippets)
- **S47** https://msg91.com/in/pricing/rcs (MSG91, undated)
- **S48** https://msg91.com/help/MSG91/what-is-the-charge-per-sms-are-failed-sms-also-charged (MSG91, undated)
- **S49** https://msg91.com/terms (MSG91, effective 2012-11-07 and still live)
- **S50** https://msg91.com/help/text-sms (MSG91, undated; read from snippet)
- **S51** https://www.g2.com/products/msg91/reviews and https://www.capterra.com/p/181053/Walkover-Web-Solutions/reviews/ (G2 and Capterra, 2026; read from snippets)
- **S52** https://msg91.com/help/resellers/how-can-i-get-reseller-account-on-msg91 (MSG91, undated; read from snippet)
- **S53** https://exotel.com/pricing/ and https://www.cloudtalk.io/blog/exotel-pricing/ (Exotel, and CloudTalk 2026-06-23; read from snippets)
- **S54** https://developer.exotel.com/docs/sms-support/sms-pricing (Exotel docs, undated)
- **S55** https://www.g2.com/products/exotel-customer-communication-platform/reviews_and_filters (G2, 2026; read from snippet)
- **S56** https://entrackr.com/fintrackr/exotel-turns-profitable-in-fy25-total-income-crosses-rs-500-cr-11017649 (Entrackr, 2025; read from snippet)
- **S57** https://www.plivo.com/gupshup-alternative/ (Plivo, undated; read from snippet)
- **S58** https://www.plivo.com/sms/coverage/in/ (Plivo, undated, © 2026)
- **S59** https://www.webpronews.com/plivos-bootstrapped-sprint-from-github-sparks-to-86m-revenue-empire and https://wellfound.com/company/plivo/jobs (third-party; read from snippets)
- **S60** https://textlocal.in/?p=678 (Textlocal, undated; fetch timed out, content from snippet) and https://www.capterra.com/p/152845/Textlocal/ (Capterra, undated)
- **S61** https://fast2sms.com/pricing (Fast2SMS, undated, © 2026)
- **S62** https://www.fast2sms.com/help/?p=11669 (Fast2SMS help, undated, © 2026)
- **S63** https://www.g2.com/products/fast2sms/reviews (G2; read from snippet)
- **S64** https://crm.smsgatewayhub.com/knowledge-base/article/why-to-pay-undelivered-or-expired-on-bulk-sms (SMSGatewayHub, undated, © 2026)
- **S65** https://api.support.vonage.com/hc/en-us/articles/206383927-SMS-Messages-to-India-Not-Delivered (Vonage; returned 403, content from search snippet only)

**Gaps I could not close:**
- No competitor publishes an India SMPP TPS or MPS figure.
- No primary source gives the India A2P SMS volume per year.
- TRAI's 2025 and 2026 press-release PDFs are scanned images. Their regulatory content comes from law-firm and press summaries, plus Twilio's guideline page.
