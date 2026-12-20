# India A2P business messaging: market and rules (rapid evidence assessment)

Compiled 2026-12-20. Scope: SMS over operator SMPP, RCS, WhatsApp, for a CPaaS/aggregator selling in India.

How to read this file:
- Each claim carries a source (URL, publisher, date) and a confidence tag: **[high]** = read in the primary document itself; **[medium]** = primary document seen only through a search excerpt, or a reputable secondary source or a company's own claim; **[low]** = vendor blog or market-research teaser with no traceable method.
- **STALE** marks a source older than 18 months (before ~June 2025). The rule may still be in force, but check for later changes.
- Many TRAI PDFs are scanned images. Where that happened I read the page images directly; those claims are still tagged [high].
- No figure here is invented. Where nothing could be sourced, the gap is listed in section 9.

---

## 1. Market: size, volumes, players

### 1.1 Total A2P SMS volume and revenue: no primary figure exists
- TRAI, DoT and the operators publish **no total commercial-SMS volume**. The TRAI consultation paper of 28 Aug 2024 and the February 2025 amendment's explanatory memorandum both lack one; I searched the full extracted text of each. [high that the number is absent] (https://www.trai.gov.in/sites/default/files/2024-10/CP_28082024.pdf, TRAI, 28 Aug 2024, STALE; https://trai.gov.in/sites/default/files/2025-02/Regulation_12022025.pdf, TRAI, 12 Feb 2025, STALE)
- Vendor claims, which you should not quote as fact:
  - "over 10 billion A2P SMS per month, ~70% transactional/OTP" (techtonetworks.com blog, 2026). **[low]**
  - "DLT processes 1.8 billion commercial messages daily" (marketresearchfuture.com teaser). **[low]**
- Market-research **revenue** estimates for "India A2P messaging, 2025" disagree by more than 2x, so none is usable:
  - Expert Market Research: USD 3.02 bn
  - Market Research Future: USD 4.69 bn
  - Straits Research: USD 6.71 bn
  - MarketsandMarkets: ~USD 8.7 bn for 2024

  Sources: https://www.expertmarketresearch.com/reports/india-a2p-messaging-market ; https://www.marketresearchfuture.com/reports/india-a2p-messaging-market-46174 ; https://straitsresearch.com/report/a2p-messaging-market ; https://www.marketsandmarkets.com/Market-Reports/geography/a2p-messaging-market/India (all accessed Dec 2026). **[low]**

### 1.2 Proxy volumes the government does publish
These count **blocked** traffic, not delivered traffic.
- **Dec 2025:** DLT blocked >7.5 crore SMS + voice calls per day on average, based on customer preferences. **>3 lakh senders and 21,000 telemarketers** are registered on DLT. (PIB PRID 2223950, Ministry of Communications, Feb 2026, https://pib.gov.in/PressReleasePage.aspx?PRID=2223950; the page returned 403, so this comes from the search excerpt) **[medium]**
- **May 2026:** DLT blocked >27.7 crore promotional calls + SMS per day. >26.4 crore calls/SMS per day were flagged as suspected spam. **24.53 crore** consumers have registered DND preferences. UCC complaints were 31.09 lakh in 2025 and 17.22 lakh in Jan–May 2026. (Rajya Sabha written reply by MoS Pemmasani Chandra Sekhar, via PTI/Outlook Business, 24 Jul 2026, https://www.outlookbusiness.com/news/consumers-complain-about-1722-lakh-pesky-calls-sms-till-may-this-year-mos-telecom) **[medium]**
- **Dec 2024:** about **1.13 lakh active Principal Entities** had to declare PE–TM chains. (TRAI PR 92/2024, https://cms.trai.gov.in/sites/default/files/2024-12/PR_No.92of2024.pdf, Dec 2024, from the search excerpt; the host timed out) **[medium] STALE**
- **Mar 2026, Airtel:** its anti-spam systems blocked 2.9 billion spam SMS (and 71 bn spam calls) over 1.5 years. (Airtel press release, 1 Mar 2026, https://www.airtel.in/press-release/03-2026/airtel-and-google-collaborate-to-advance-spam-protection-in-india-with-secure-rcs-messaging) **[medium, company claim]**

### 1.3 Share of OTP/transactional versus promotional
- **Unknown.** No primary source found. The only figure is a vendor's "~70% transactional/OTP" (above). **[low]**

### 1.4 Operators: the networks where enterprise SMS terminates
- **End Aug 2026:** wireless (mobile + FWA) subscribers were **1,312.25 million**. Private operators held **92.75%** of wireless; BSNL + MTNL held **7.25%**. (TRAI PR 125/2026, 28 Sep 2026, https://trai.gov.in/sites/default/files/2026-09/PR_No125of2026.pdf) **[high]**
- Per-operator wireless shares, Oct 2026: Jio ~39.3%, Airtel ~38.1%, Vi ~15.4%, BSNL ~7.3%. (TelecomTalk summary of TRAI data, https://telecomtalk.info/india-adds-6million-wireless-subscribers-july2026-trai/1011300/ and related, Nov 2026) **[medium]** TRAI shows the per-operator split only as a chart image, which I did not read.

### 1.5 Aggregators and enterprise platforms
- **Tanla Platforms** (Karix, ValueFirst, Trubloq DLT, Wisely):
  - FY25 revenue **₹40,277 mn** (+2.5% YoY); PAT ₹5,073 mn.
  - Claims "~35% CPaaS market share in India" and "~32% share in SMS NLD market". Tanla itself calls these internal, "merely indicative" estimates.
  - OTT (WhatsApp, RCS, etc.) was **29.2%** of revenue in Q4 FY25, up from 18.2% a year earlier. Read this as SMS stagnating and growth moving to OTT channels; that reading is mine, not Tanla's.
  - Source: Tanla Investor Update Q4 FY25, Apr 2025, https://tanlanewwebsite.blob.core.windows.net/assets/files/investor_update_q4fy25.pdf. **[high that Tanla says it; medium as market truth] STALE**
- A 2024 Tanla filing reportedly says ~63% of India's A2P SMS traffic runs through its Trubloq DLT. (https://nsearchives.nseindia.com/corporate/TANLA_18072024200335_SESLQ1final.pdf, Jul 2024, from the search excerpt) **[medium] STALE**
- Other named players are Route Mobile (now Proximus Opal), Gupshup, Infobip, Sinch, Kaleyra, MSG91 and others. **I found no primary share data for them.**

### 1.6 How enterprise traffic reaches the handset (the regulated chain)
1. **Principal Entity (PE / Sender).** The business registers on an operator DLT portal: entity, headers, content templates, consent templates. (TCCCPR 2018 Sch. I, as amended 12 Feb 2025) **[high]**
2. **Telemarketers (TMs).**
   - The 2025 amendment allows **at most two** in the chain: one with Aggregator Function (TM-A) and one with Delivery Function (TM-D). TRAI may change this by direction.
   - Registered TMs (RTMs) must use digital platforms that record the trace.
   - The TM-D connects to the operator. In practice this is the SMPP bind; the regulation does not name the protocol.
   - Source: reg 22(1)(e), TCCCPR (Second Amendment) 2025, https://trai.gov.in/sites/default/files/2025-02/Regulation_12022025.pdf, 12 Feb 2025. **[high] STALE**, but this is the text in force as far as I could confirm.
   - TM-D must insert its own identity and a processing reference and authenticate the source. (TCCCPR 2018 Sch. I, https://trai.gov.in/sites/default/files/2025-01/RegulationUcc19072018.pdf, 19 Jul 2018) **[high] STALE**
3. **Originating Access Provider (OAP)** runs DLT scrubbing before delivery: header, template, consent, preference, time band, URL/APK/OTT/callback whitelist, PE–TM chain. (TCCCPR 2018 Sch. I; Directions of 20 Aug 2024 and 18 Nov 2025) **[high]**
4. **Terminating Access Provider (TAP).** If the recipient is on another network, the TAP charges the OAP:
   - SMS termination **₹0.02**, and
   - a commercial-communication charge of **up to ₹0.05 per SMS**. Under the Feb 2025 amendment this covers **transactional, service and promotional SMS**; before it, transactional was exempt.
   - Sources: reg 35(3) and memorandum paras 121–129, https://trai.gov.in/sites/default/files/2025-02/Regulation_12022025.pdf, 12 Feb 2025 **[high]**; the ₹0.02 figure is from Satzilio Telecom's counter-comments filed with TRAI, 22 Dec 2025, https://www.trai.gov.in/sites/default/files/2025-12/STPL_30122025.pdf **[medium]**
5. **NLD carriers** carry inter-circle (inter-LSA) SMS and receive a carriage charge. (Same stakeholder filings; Tanla's own "SMS NLD market" share metric) **[medium]**
6. **International A2P:**
   - No access provider or ILDO may deliver an **international incoming SMS with an alphanumeric header or a +91 origin**. (TCCCPR 2018 reg 37) **[high]**
   - International SMS termination into India is **under forbearance**, meaning commercially negotiated, and a stakeholder says ILD SMS is priced "**60x** the domestic price". (Satzilio counter-comments to the TRAI CP of 10 Nov 2025, 22 Dec 2025) **[medium, stakeholder claim]**
   - **Example list price:** Twilio charges **USD 0.0832 per segment** for SMS to India from international numbers or alphanumeric IDs, with "domestic" pricing available on request. (https://www.twilio.com/en-us/sms/pricing/in, page current Nov 2026) **[high for Twilio's list price]**

### 1.7 Per-SMS prices
- **Regulated floor components:** termination ₹0.02 + commercial charge ≤ ₹0.05 = **~₹0.07 effective inter-operator charge**.
  - Jio, Airtel and COAI have asked to raise it to **₹0.11–0.12** (for example ₹0.02 + ₹0.10). TRAI's interconnection CP of 10 Nov 2025 says at para 2.139 that A2P SMS charges are **out of scope**, because they sit under TCCCPR.
  - Outcome: **I found no decision.** (Satzilio counter-comments quoting Airtel/Jio/COAI, 22 Dec 2025) **[medium]**
- **Wholesale price an operator charges a TM-D per SMS:** **unknown.** No operator publishes it. **[gap]**
- **Retail domestic example:** MSG91 lists **₹0.25 (5k SMS) down to ₹0.16 (9.6 lakh SMS)**, "up to ₹0.13" on negotiation, **+18% GST**. (https://msg91.com/in/pricing/sms, accessed Dec 2026) **[high for that vendor]**
- Vendor blogs put the market range at ₹0.10–0.18 for DLT routes. **[low]**

### 1.8 RCS business messaging in India
- **Operators:**
  - Airtel and Google announced carrier-backed RCS business messaging with telco identity checks, DND enforcement and spam filtering. (Airtel press release, 1 Mar 2026) **[high that it was announced]**
  - Airtel's IQ RCS page claims it "already delivers >10Bn enterprise messages a month". It is unclear whether that counts RCS only or all IQ messages. (https://www.airtel.in/b2b/iq-rcs, accessed Dec 2026) **[medium, company claim]**
- **Price signals:**
  - Airtel: **₹0.11 per RCS message**, 80:20 split Airtel:Google. (Economic Times report via secondaries, Dec 2025) **[medium-low]**
  - Jio, from 1 Sep 2026: marketing ₹0.27–0.30, transactional ₹0.25, OTP ₹0.11–0.16, replacing a flat ₹0.08–0.10. Jio's RBM now reaches iPhones. (ET via Inc42, 9 Sep 2026, https://inc42.com/buzz/jio-introduces-new-rcs-business-messaging-rates-for-iphone-users-in-india/) **[medium]**
- **Growth:** India RCS interactions rose **108%** from H1 2025 to H1 2026; finance and fintech were >75% of the traffic. (Infobip press release, 18 Aug 2026, https://www.infobip.com/news/indias-rcs-adoption-surges-108-percent) **[medium, vendor data]**
- **DLT for RCS:** I found no TRAI or operator document that puts RCS under DLT. The Airtel release says DND categories are enforced, but it does not mention DLT. **[gap]**

### 1.9 WhatsApp Business Platform in India
- **Pricing model** (Meta, https://developers.facebook.com/docs/whatsapp/pricing, accessed Dec 2026) **[high]**:
  - Per-message pricing since **1 Jul 2025**, charged per delivered template by category (marketing / utility / authentication) and recipient country.
  - India is its own rate-card market.
  - INR billing launched **1 Jan 2026**. All India accounts must move to INR by **31 Dec 2026**, or delivery stops from 1 Jan 2027.
  - India's marketing rate rose on 1 Jan 2026 and its authentication-international rate on 1 Apr 2026.
  - Service messages become billable from **1 Oct 2026**, with 1,000 free per number per month.
- **India rates** as reported by providers: marketing **~₹0.8631**, utility and authentication **~₹0.115** per message, ex-GST. (montymobile.com and whautomate.com blogs, 2026) **[medium]** Meta's own INR CSV was not read.
- **Indian WhatsApp business message volume:** **unknown.** No source found. **[gap]**

---

## 2. Regulation from the basics

### 2.1 Legal frame
- **TCCCPR 2018** (6 of 2018) is the TRAI regulation behind all of this. It is made under the TRAI Act 1997 and replaced the 2010 NCPR-era rules. It runs on **Distributed Ledger Technology (DLT)** registers: Entity, Header, Content Template, Consent, Consent Template, Preference, Complaints. (https://trai.gov.in/sites/default/files/2025-01/RegulationUcc19072018.pdf, 19 Jul 2018) **[high] STALE**, because it was amended in 2025 and 2026; see below.
- **Amendments:**
  - Second Amendment 2025: notified **12 Feb 2025**, in force 30 days after publication, with some clauses at 60 days. **[high]**
  - Third Amendment 2026: introduced **18 Sep 2026** (TRAI PR 119/2026). **[high]**
- **TRAI Directions** set the operational deadlines: 20 Aug 2024, 30 Aug 2024, 28 Oct 2024, 30 Nov 2024, 18 Nov 2025. Details below.

### 2.2 Who is who
| Term | Meaning | Source |
|---|---|---|
| Sender / Principal Entity (PE) | Business on whose behalf messages go; owns headers and templates | TCCCPR 2018; Dir. 20 Aug 2024 [high] |
| Header | Sender ID of up to **11 alphanumeric characters**. Since 2025 it carries a suffix **-P / -S / -T / -G** (Promotional / Service / Transactional / Government) | 2025 amdt Sch. I item 2(1) [high] |
| Content Template | Registered message text with variable slots | TCCCPR Sch. I [high] |
| Consent Template | Registered text used to collect explicit consent | TCCCPR [high] |
| RTM / UTM | Registered / Unregistered Telemarketer | TCCCPR [high] |
| TM-A / TM-D | TM with Aggregator / Delivery Function | 2018 Sch. I; 2025 reg 22(1)(e) [high] |
| OAP / TAP | Originating / Terminating Access Provider | TCCCPR [high] |
| "Bulk" | More than 20 messages in 24 h, 100 in 7 days, or 300 in 30 days on the same subject | TCCCPR 2018 reg 2 [high] |

### 2.3 Message categories (definitions as amended 12 Feb 2025) [high]
- **Transactional:** sent to the sender's own customer **in response to a customer-initiated transaction, within 30 minutes**. Examples: bank or e-commerce OTP, app-login OTP, transaction alerts, refunds. No explicit consent needed.
- **Service:** two kinds.
  - (i) Information to an existing customer, such as warranty, recall, balance or delivery updates. This uses **inferred consent**, and the industry calls it "service-implicit".
  - (ii) Messages that facilitate a transaction, sent after **explicit consent**, which is valid **7 days** or as TRAI directs ("service-explicit").
  - A transactional message carrying service content counts as Service.
- **Promotional:** must carry an **opt-out in the same message**. If any promotional content is mixed into a transactional or service message, the whole message is promotional. It is delivered only where the recipient has not blocked the category, or has given explicit digital consent, which overrides the preference.
- **Government:** sent on the direction of central or state government or TRAI. No consent needed and it cannot be blocked.
- Source: https://trai.gov.in/sites/default/files/2025-02/Regulation_12022025.pdf, reg 2, clauses (au), (bh), (bt), (za).
- The names "Service Implicit" and "Service Explicit" come from operator DLT portals and CoPs, not the regulation text. **[medium]**
- **Inquiry-based messages** (Third Amendment 2026): commercial messages may go to a customer who made an inquiry, **for 7 days**, if the inquiry was in writing or digital and is kept verifiable. **Legacy consents** count only if verifiable and registered on the operator's digital platform. (TRAI PR 119/2026, 18 Sep 2026, https://www.trai.gov.in/sites/default/files/2026-09/PR_No119of2026.pdf) **[high]**

### 2.4 Consent and opt-out [high]
- Consent-seeking messages go only through short code **127xxx**.
- The consent message must name the PE or brand and the scope; the confirmation must explain how to revoke.
- Customers can register that they never want consent-seeking messages.
- After a revocation or opt-out, the sender may seek consent again only after **90 days**.
- Source: 2025 amdt, Sch. I item 4(2)(g)–(k).

### 2.5 DND / preferences (the former NCPR, now DL-Preference) [high]
- Customers set preferences free of charge by SMS or call to **1909**, USSD (*1909*…#), app or web.
- Preference codes:
  - **0 = FULLY BLOCK**: blocks all promotional and explicit-consent service messages, but not transactional, inferred-consent service or government.
  - **50 = BLOCK PROMO**.
  - **1–8** = per-category blocks: banking/insurance/financial, real estate, education, health, consumer goods/autos, communication/broadcasting/entertainment/IT, tourism, food and beverages.
  - Source: 2025 amdt, Sch. II item 1(1).
- When a number is surrendered, its preferences reset and its consents are revoked. (2025 amdt, Sch. II items 6, 8)
- **Promotional time window:**
  - Time bands **00–06, 06–08, 08–10 and 21–24 h are OFF by default** for every customer unless they switch them on. In effect, promotions are delivered **10:00–21:00** by default. (TCCCPR 2018, Sch. II time-band table, Note-1) **[high] STALE text**, with no later change found.
  - Vendors often say "9 am–9 pm", which is the 2010 rule. See the conflicts list.

### 2.6 Headers and templates [high]
- **One content template per header.** A template may not be linked to more than one header. (Dir. 20 Aug 2024 para 10(f); 2025 amdt Sch. I 4(3)(l))
- **Wrong category:**
  - A template registered in the wrong category is **blacklisted** by the OAP.
  - When **5 templates** are blacklisted, the sender is **suspended for 1 month** or until all templates are re-verified, whichever is later.
  - Source: Dir. 20 Aug 2024 para 10(e), https://www.trai.gov.in/sites/default/files/2024-09/Direction_20082024.pdf.
- **Variables:**
  - **Default maximum 3 variables per template.** More are allowed only with recorded justification by a separate competent authority.
  - At least **30% of the template must be fixed text**.
  - Each variable holds **30 characters**; contiguous variables of the same type are allowed with justification.
  - Source: 2025 amdt Sch. I 4(3)(j)–(k), and memorandum para 25.
- **Pre-tagging of every variable** (Direction of 18 Nov 2025; TRAI PR 133/2025):
  - Tags: `#number#`/`#numeric#` (digits only); `#url#` (validated against registered CTA as static, dynamic or short URL); `#urlott#` (OTT/APK CTA); `#cbn#` (call-back number: mobile, landline or toll-free CTA); `#email#` (regex); `#alphanumeric#` (≤ 40 chars).
  - Timeline:
    - scrubbing within **30 days** of the direction;
    - new templates registered **10 days** after the direction must be tagged;
    - existing templates must be fixed within **60 days of tag-scrubbing start**;
    - logger mode for those 60 days, then non-compliant messages are **rejected**.
  - Sources: https://trai.gov.in/sites/default/files/2025-11/Directions_18112025_0.PDF and https://trai.gov.in/sites/default/files/2025-11/PR_No.133_of_2025.PDF, 18 Nov 2025. **[high]**
- **Unused headers and templates** are auto-deactivated after **90 days** and reactivated on request. (2025 amdt Sch. I 4(1)(h), 4(3)(i))
- **Annual self-certification:** registered senders and RTMs must self-certify their registration, headers and templates every year. Otherwise they are **auto-suspended**. (2025 amdt reg 22(1)(c))
- **Misuse of headers or templates:**
  - Third Amendment 2026: the OAP suspends the misused header or template **within 6 hours**; the sender must file a law-enforcement complaint; a TM found responsible is **disconnected for 1 year and blacklisted**. (TRAI PR 119/2026) **[high]**
  - Since the 20 Aug 2024 direction, all the sender's traffic is suspended until it files an FIR and reviews its templates. (Dir. 20 Aug 2024 para 10(d))

### 2.7 2024–2025 hardening: URLs and traceability [high unless noted]
- **URL/APK/OTT/call-back whitelisting:**
  - Ordered from 1 Sep 2024 (Dir. 20 Aug 2024 para 10(b)).
  - Moved to **1 Oct 2024** for URL/APK/OTT. Call-back numbers were deferred for "further deliberation". (Dir. 30 Aug 2024, https://trai.gov.in/sites/default/files/2024-09/Direction_30082024_0.pdf, from the search excerpt) **[medium]**
  - Call-back numbers were brought into scrubbing by the `#cbn#` tag in Nov 2025.
  - Senders give an **undertaking that whitelisted links are not malicious**. (2025 amdt Sch. I 4(4)(f))
- **PE–TM chain binding (traceability):**
  - Ordered from 1 Nov 2024 (Dir. 20 Aug 2024 para 10(c)).
  - Moved to 1 Dec 2024 (Dir. 28 Oct 2024).
  - Final: **reject from 11 Dec 2024** any message whose chain is undefined or does not match the declared chain. (Dir. 30 Nov 2024, https://trai.gov.in/sites/default/files/2024-12/Direction_30112024.pdf)
  - **STALE** but still the operating rule.
- **140xxx promotional voice on DLT** by 30 Sep 2024. (Dir. 20 Aug 2024 para 10(a))
- **Number series:**
  - 140xx for promotional calls; 1600xx and 1601xx for service and transactional calls.
  - Call-management apps (e.g., caller-ID apps) may not blanket-block or spam-tag these series.
  - A2P voice calls must be pre-declared, with a **₹0.05/min** TAP charge.
  - Sources: 2025 amdt reg 34A; TRAI PR 119/2026.

### 2.8 Enforcement and penalties [high]
- **Complaints:**
  - The customer must complain within **7 days** (it was 3).
  - The OAP checks CDRs within 1 business day and acts within 2 business days.
  - Source: 2025 amdt regs 23, 25.
- **UTMs and unregistered senders:**
  - Trigger: complaints from **≥5 unique recipients in 10 days**; the Third Amendment lowers this to **≥3** where AI/ML has also flagged the sender's CLI.
  - Result: outgoing service barred on **all** the sender's resources.
  - 1st violation: **barred for 15 days** across all operators.
  - 2nd violation: **disconnected for 1 year, blacklisted, devices blocked**.
  - Sources: 2025 amdt reg 25(4)(f), 25(5)–(6); PR 119/2026.
- **Registration checks:** senders and TMs registering with operators face **physical verification, biometric authentication of the authorised person, and a linked mobile number**. (2025 amdt Sch. I item 1(4))
- **Financial disincentives on operators, not senders:**
  - ₹1,000 per valid complaint wrongly closed.
  - ₹5,000 per non-compliant header or template registration.
  - ₹2 lakh / ₹5 lakh / ₹10 lakh for consecutive misreporting.
  - ₹5,000 per failure to act on a UTM.
  - Cap **₹50 lakh per LSA per month**.
  - Source: 2025 amdt regs 27, 28, 28A.
- **Operators' powers over senders and TMs:** they may set registration fees, **security deposits**, and financial disincentives, and may suspend or blacklist. TRAI may now prescribe the **mandatory agreement terms**. (2025 amdt reg 22(1)(f)–(i); PR 119/2026)
- **Restoration after a wrongful blacklist:** ₹5,000 per resource, capped at ₹5 lakh. (2025 amdt reg 29)

### 2.9 What an aggregator (TM) must do to stay compliant
This list is synthesised from the items above; each item cites its rule.
1. Register as a TM with **each operator** you bind to, as TM-A and/or TM-D. Pass physical and biometric KYC, sign the operator agreement, and pay any fee or deposit the operator sets. (reg 22; Sch. I 1(4)) [high]
2. For every PE, declare and keep the **PE→TM chain** (at most 2 TMs), or traffic is rejected. (Dir. 30 Nov 2024; reg 22(1)(e)) [high]
3. Send only on **registered headers and templates**, check that the variables match their **pre-tags**, and use only whitelisted URL/APK/OTT/CBN values. (Dir. 18 Nov 2025) [high]
4. Add the TM's own identity and reference to each message for traceability (TM-D), and keep trace records. (2018 Sch. I) [high]
5. Respect category, consent and preference rules. In the industry, DLT scrubbing is done by the OAP's platform, but promotional timing and content-type discipline are the sender's and TM's responsibility. [medium]
6. **Self-certify every year**, and tell PEs about the 90-day inactivity deactivation. [high]
7. Handle misuse: suspension within hours, a law-enforcement complaint, and a 1-year blacklist if the TM is complicit. [high]

---

## 3. Other things a new team must know

- **Licence:** under TCCCPR, a telemarketer **registers with access providers**; there is **no separate DoT licence for SMS aggregation** in the regulation text. Whether the Telecommunications Act 2023 authorisation rules now require one: **not determined**. **[gap]** One stakeholder asked TRAI that TM-Ds be registered with DoT. (2025 amdt memorandum para 131) [high that it was asked]
- **Operator fees and deposits:**
  - Vendors cite **₹5,900 (₹5,000 + GST)** for PE registration per operator.
  - They also cite a **₹50,000** security deposit for telemarketers.
  - They disagree on whether renewal is annual.
  - Sources: https://www.fast2sms.com/dlt-registration ; https://crm.smsgatewayhub.com/knowledge-base/article/dlt-registration-charges-cost-breakdown-in-india (2026). **[low]** Check each operator's DLT portal.
- **GST:** telecommunication services, **SAC 9984**, are taxed at **18%**. (GST Council, "telecom" note, https://www.gstcouncil.gov.in/sites/default/files/2024-04/telecom.pdf, Apr 2024) **[high] STALE**
  - Several 2025–26 secondaries say the Sep 2025 rate rationalisation left telecom at 18%. **[medium]**
  - Whether bulk SMS resale sits in 9984 or another heading (e.g., 9983): **not confirmed**. Vendors such as MSG91 add 18%. **[medium]**
- **Operator credit:** no public source for prepaid-versus-credit terms or deposits between a TM and Jio, Airtel or Vi. **[gap]**
- **Header display:** the -P/-S/-T/-G suffix is in force by regulation (60 days after 12 Feb 2025). The **date operators started showing it** was not verified. **[gap]**

---

## 4. Conflicts and unknowns (the explicit list)

**Unknown (no source found):**
1. Total Indian A2P SMS volume per month or year, and its trend.
2. Split of OTP/transactional versus service versus promotional traffic.
3. Wholesale per-SMS price operators charge TM-Ds (₹), for domestic and for international A2P termination.
4. Market revenue for India A2P SMS, RCS or WhatsApp business messaging.
5. Indian WhatsApp business message volume and Meta's official INR rate figures. I read the vendor-reported figures only.
6. Whether RCS business messaging is under DLT, and what consent regime applies to it.
7. Whether DoT authorisation under the Telecommunications Act 2023 is required for aggregators.
8. Operator-specific security deposits, credit terms and renewal fees.
9. The full gazette text of the Third Amendment 2026 and its commencement date. I read only TRAI's press note.
10. The outcome of the 2025–26 proposals to raise the commercial SMS charge to ₹0.11–0.12.

**Conflicting:**
1. **Promotional hours:** the TCCCPR 2018 default time bands give **10:00–21:00** [high]. Many vendor guides say 9:00–21:00, which is the 2010 rule. [low]
2. **Market revenue 2025:** USD 3.0 bn to 8.7 bn across research firms. [low]
3. **Tanla's share:**
   - 35% CPaaS and 32% SMS NLD (Tanla's indicative figure, Apr 2025);
   - 40–45% revenue share (blogs citing management);
   - ~63% of A2P traffic via Trubloq (a 2024 filing; this measures DLT processing, not delivery).
4. **Chain-binding enforcement date:** vendors say 1 Dec 2024; the TRAI direction of 30 Nov 2024 says **11 Dec 2024**.
5. **Airtel RCS:** ">10 bn enterprise messages/month" (Airtel page) versus the per-message RCS price (₹0.11, press). The scope of the 10 bn claim is unclear.
6. **WhatsApp India rates:** most 2026 sources give ₹0.8631 marketing / ₹0.115 utility; one gives ₹1.09 marketing / ₹0.145 authentication.
7. **DLT registration fee:** one-time versus annual, depending on the vendor.
8. **Volume claims:** "10 bn/month" (vendor) versus "1.8 bn/day" (market-research teaser). They are an order of magnitude apart and neither is sourced.
