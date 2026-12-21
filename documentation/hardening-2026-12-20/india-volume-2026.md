# India business-messaging volume (late 2026), and what 100 / 200 / 230 / 400 crore a day means for Relay

Researched 2026-12-20. Every number has a URL. Labels used throughout:

- **(P)**: I read the figure in the primary document myself (TRAI, DoT, stock-exchange filing, company report).
- **(S)**: secondary source, such as trade press or a vendor blog.
- **(inferred)**: my own arithmetic or judgement.
- **(unverified)**: I could not confirm the figure in a primary source.

1 crore = 10 million, so 100 crore = 1 billion.

## Short answers

1. **"230 crore a day is all of India" is now low.** TRAI gives three figures:
   - 230 crore commercial SMS a day in its May 2026 BEREC deck (period not stated).
   - "About 250 crore commercial messages … per day" for Jan–Apr 2026.
   - 248.06 bn commercial SMS in Apr–Jun 2026, which is **273 crore a day** (inferred).

   **Plan for 250–275 crore a day as all of India in 2026, growing roughly 10–20% a year (inferred).**
2. **No single aggregator comes close to carrying all of India.** Tanla, the largest, claims about 35% of India's CPaaS market. That claim is Tanla's own "internal analysis" and covers revenue across channels, not SMS count. It implies roughly 80–95 crore SMS a day (inferred).

   Route Mobile, the number two, processes about 51 crore billable transactions a day worldwide, across all channels.

   For Relay, 100 crore a day would mean about 37–40% of India's commercial SMS, roughly Tanla's whole position. 200 crore a day would mean 73–80%, more than Tanla and Route Mobile together.
3. **Relay's application layer can handle it.** At 21,100 msg/s per 2-vCPU node (measured, CPU-bound), the most demanding case is a festival-day minute peak, planned with 30% headroom. That case needs the following numbers of 2-vCPU nodes (inferred: assumes linear scale-out):

   | Volume per day | 2-vCPU nodes |
   |---|---|
   | 100 crore | 19 |
   | 200 crore | 38 |
   | 230 crore | 44 |
   | 400 crore | 76 |

   Sustaining only the busy hour needs 3, 5, 6 and 10 nodes. The real limits are elsewhere:
   - Operator binds and throughput (out of scope, as the owner asked).
   - Ledger, database and ClickHouse write paths.
   - Kafka partitioning.

   None of those was measured at this scale.
4. **Storage per day:**

   | Per-message design | 100 crore | 400 crore |
   |---|---|---|
   | Today (239 B/msg) | 239 GB | 956 GB |
   | Lean schema (52.5 B/msg) | 52.5 GB | 210 GB |
   | Store each fact once, realistic mix (1.5 B/msg) | 1.5 GB | 6 GB |
   | Outcome stream only (0.189 B/msg) | 189 MB | 756 MB |

   Only the outcome stream reaches megabytes per day at 100–400 crore. The realistic mix includes API and OTP traffic to unique recipients, so it stays at a few GB a day.

## 1. Sources

### 1a. India total volume

| # | Figure | Period | Source | Mark |
|---|---|---|---|---|
| T1 | **2.30 bn commercial SMS/day**, 34.67% of **6.63 bn outgoing SMS/day**. Of these, 60 M/day (2.61%) are blocked by DLT for DND and 2.24 bn are delivered. The 6.6 bn "messages exchanged daily" figure is for 1.3 bn subscribers. | Per-day average; the deck does not state the period. Presented 21 May 2026 | TRAI (Sanjay Kumar, Jt Advisor QoS) at BEREC, slides 2 and 6: https://www.berec.europa.eu/index%2ephp/system/files/2026-05/5_Sanjay_KUMAR_TRAI.pdf | (P) |
| T2 | "based on the data for the period from Jan-2026 to April-2026, on an average, **about 250 crore commercial messages were sent per day** and about 15 Crore calls from 140 series" | Jan–Apr 2026 | TRAI, TCCCPR (Third Amendment) Regulations 2026, explanatory memorandum p.35, dated 18 Sep 2026: https://www.trai.gov.in/sites/default/files/2026-09/Regulation_18092026.pdf | (P) |
| T3 | **248.06 bn** commercial SMS originated by registered senders/telemarketers; 7.30 bn promotional SMS blocked for DND; 691.09 bn total SMS originated; 1.348 bn subscribers | Q1 FY27 (Apr–Jun 2026) | TRAI Press Release 111/2026 (4 Aug 2026): https://www.trai.gov.in/sites/default/files/2026-08/PR_No111of2026.pdf | (P) |
| T3a | That works out to 248.06 bn ÷ 91 = **2.73 bn/day (273 crore)**, which is 35.9% of all SMS originated (7.59 bn/day). This matches T1's 34.7% share. | Q1 FY27 | from T3 | (inferred) |
| T4 | **660.71 bn** "commercial SMS originated by the Registered Senders/Telemarketers"; 702.28 bn total SMS originated; 11.09 bn promotional SMS blocked for DND; 1.349 bn subscribers | Q2 FY27 (Jul–Sep 2026) | TRAI Press Release 158/2026 (13 Nov 2026): https://www.trai.gov.in/sites/default/files/2026-11/PR_No158of2026.pdf | (P), but see the note below |
| T4a | **Anomaly.** 660.71 bn ÷ 92 = 7.18 bn/day, which would be 94% of all SMS originated (7.63 bn/day). That contradicts T1–T3, where commercial SMS is about 35% of all SMS, and would be a 2.6x jump in one quarter. Most likely this is a typo (260.71?) or a change in counting, such as counting scrub attempts or including incoming SMS. **Do not use it until TRAI clarifies.** | Q2 FY27 | from T4 | (inferred) |
| T5 | 1,325.52 M wireless subscribers (incl. FWA), 1,217.30 M active (peak VLR), 1,374.69 M total telephone subscribers | 31 Oct 2026 | TRAI Press Release 166/2026: https://trai.gov.in/sites/default/files/2026-12/PR_No166of2026.pdf | (P) |
| T6 | About 1 bn "average daily commercial SMS" when DLT scrubbing phase 2 went live | Mar 2021 | Business Standard: https://business-standard.com/article/economy-policy/sms-scrubbing-faulty-implementation-wipes-out-otps-40-traffic-disrupted-121030900202_1.html | (S, search excerpt only, unverified) |
| T7 | Tanla's DLT platform Trubloq: "about 70%" of India A2P SMS, with a single-day peak above 1 bn interactions | Mar 2021 | Tanla release via Business Standard: https://www.business-standard.com/content/press-releases-ani/tanla-s-dlt-platform-trubloq-built-to-enforce-trai-regulation-121031001327_1.html | (S, company release). No newer Trubloq daily figure found; the FY26 Integrated Report says only "billions of messages". |
| T8 | The earlier background estimates of 1.3 bn/day (2020) and 1.5–1.7 bn/day (Dec 2024) | — | no primary source found | (unverified). Superseded by T2/T3. |

**Growth (inferred):**
- From about 1.0 bn/day (Mar 2021, T6, unverified) to 2.5 bn/day (Jan–Apr 2026, T2) is about **20% a year** compounded over 5 years.
- From Jan–Apr 2026 to Apr–Jun 2026 the daily rate rose 9% (2.50 to 2.73 bn/day). That jump is partly seasonal, and the two figures are TRAI's own, from different documents.
- No monthly DLT series is published. TRAI's quarterly UCC releases are the only regular series, and only from Q1 FY27 do they carry the commercial-SMS line.

### 1b. Aggregators: who carries how much

| Company | Figure | Period | Source | Mark |
|---|---|---|---|---|
| Tanla (Karix, ValueFirst, Trubloq) | "~35% market share in India". Footnote: "arrived at basis our internal analysis … merely indicative" | Q2 FY27 investor update, 27 Oct 2026 | https://nsearchives.nseindia.com/corporate/TanlaPlatforms_27102026191840_SE-Intimation_InvestorUpdate_Q2_2027Signed.pdf | (P) |
| Tanla | Revenue from operations ₹13,517 mn in the quarter (+25.3% YoY) | Q2 FY27 | same deck | (P) |
| Tanla | "processing over 850+ Bn interactions annually" across SMS, RCS, WhatsApp, voice and others; that is 2.33 bn/day (inferred), all channels and possibly DLT/platform events, so not delivered A2P SMS | FY26 | Integrated Report FY26: https://tanlanewwebsite.blob.core.windows.net/assets/files/integrated-report-fy26.pdf | (P) |
| Tanla | "India's CPaaS market is estimated ~ at INR 14,500 Cr (USD 1.7 billion), growing at 5-7% annually, with OTT channels now contributing approximately 50%" | FY26 | same report | (P) |
| Route Mobile (Proximus Global) | Billable transactions: 174.9 bn in FY26 (FY25: 155.8 bn); Q2 FY27 47.6 bn; H1 FY27 93.42 bn. All channels, worldwide | FY26 to Q2 FY27 | Q2 FY27 deck: https://routemobile.com/wp-content/uploads/2026/10/Q2-FY27-Investor-Presentation.pdf ; Q4 FY26 deck: https://routemobile.com/wp-content/uploads/2026/05/Q4-FY26-Investor-Presentation.pdf | (P) |
| Route Mobile | Q2 FY27 revenue ₹11,797 mn; India is 35% of H1 FY27 revenue by termination country (41% in FY26) | Q2 FY27 | same Q2 FY27 deck | (P) |
| Route Mobile, inferred | 174.9 bn ÷ 365 = **48 crore/day** (FY26); 47.6 bn ÷ 92 = **52 crore/day** (Q2 FY27). If India's share of transactions follows its revenue share, India ≈ 17–20 crore/day, about 7–8% of India's commercial SMS. This is a weak proxy, since India SMS is cheap and probably a larger share by count. | | | (inferred) |
| Gupshup | "upwards of 10 billion messages per month", worldwide, mostly WhatsApp | Jul 2026 | https://india.entrepreneur.com/technology/inside-gupshups-next-ai-bet-to-power-enterprise-communications | (S) |
| Sinch (ACL) | "over five billion messages per month", scope unclear | Dec 2022 | https://www.sinch.com/in/blog/sms-here-stay-heres-why | (S, old) |
| Infobip India | 4 bn A2P SMS a month, about one third of India | about 2016 | GSMA case study (returned 403) | (unverified, old) |
| Kaleyra (Tata Communications), MSG91, Airtel IQ, Jio, Vi | No platform-wide message volume disclosed. The Tata Comm Q3 FY26 call says only that SMS is "a very large chunk" of CPaaS. | FY26 | https://www.tatacommunications.com/hubfs/Quarterly%20report/q3-fy2026-earning-call-transcript.pdf | (P), no figure |

Implied Tanla SMS volume: 0.35 × 250–273 crore ≈ **88–96 crore/day** (inferred). This is an upper bound, because the 35% is a CPaaS revenue share across channels.

### 1c. RCS and WhatsApp in India

| Figure | Period | Source | Mark |
|---|---|---|---|
| Tanla delivered "over two billion RCS messages every month in FY26", about 6.6 crore/day (inferred) | FY26 | Integrated Report FY26 (URL above) | (P) |
| Tanla handles about 35 bn RCS/yr, "nearly 80% of India's RCS traffic", and could reach 100 bn in 2 years. India total ≈ 35 ÷ 0.8 ≈ 44 bn/yr ≈ **12 crore/day** (inferred), about 5% of commercial SMS | Jun 2026 | https://telecomlive.in/web/?p=1011430 ; https://www.convergence-now.com/?p=18244 | (S, unverified in a filing) |
| Airtel and Google: network-level sender, DND and spam checks on Google RCS. No volume or price given. | 1 Mar 2026 | https://www.airtel.in/press-release/03-2026/airtel-and-google-collaborate-to-advance-spam-protection-in-india-with-secure-rcs-messaging | (P) |
| Jio business-RCS tariff from 1 Sep 2026: marketing ₹0.27–0.30, transactional ₹0.25, OTP ₹0.11–0.16 per message | Sep 2026 | https://inc42.com/buzz/jio-introduces-new-rcs-business-messaging-rates-for-iphone-users-in-india/ | (S) |
| Infobip: India RCS interactions +108% from H1 2025 to H1 2026 on its own platform | Aug 2026 | https://www.infobip.com/news/indias-rcs-adoption-surges-108-percent | (vendor) |
| WhatsApp Business "~650 million users, ~4 billion monthly message volumes", about 13 crore/day (inferred). The letter does not say explicitly that this is India-only. | Apr 2025 | Tanla FY25 letter to shareholders: https://nsearchives.nseindia.com/corporate/TANLAPLATFORMS_24042025203649_SE_LetterToShareholders_dt24042025Final.pdf | (P, company; scope unverified) |
| Meta does not disclose India business-messaging volume ("We do not breakdown the India number") | 2023–26 | https://www.outlookbusiness.com/news/business-messaging-whatsapp-engines-of-growth-biz-digitisation-driving-headroom-meta-india-head | (S) |

**Takeaway (inferred):** RCS (about 12 crore/day) and WhatsApp business (about 13 crore/day, unverified) are each about one-twentieth of commercial SMS by count. **A 100 crore/day RCS target is about 8x India's entire 2026 RCS traffic.** 100 crore a day is realistic only for SMS, or for SMS + RCS + WhatsApp combined.

### 1d. Traffic split, and the promotional time window

| Figure | Source | Mark |
|---|---|---|
| No primary OTP / transactional / service / promotional split exists. TRAI's 2024 consultation paper, its 2025 and 2026 amendment memoranda, operator comments and Tanla filings give none. | CP 28 Aug 2024: https://www.trai.gov.in/sites/default/files/2024-10/CP_28082024.pdf | (P), gap |
| A vendor claims transactional + OTP = 61% of commercial SMS in 2025, which would make promotional about 39%. Its total of 186 bn/yr conflicts with TRAI's ~912 bn/yr. | techtonetworks.com | (unverified) |
| OTP is about 50% of A2P SMS worldwide (not India-specific) | Mobilesquared 1Q 2025: https://www.mobilesquared.co.uk/wp-content/uploads/2025/06/REDACTED-VERSION_Global-A2P-SMS-report-1Q-2025-1.pdf | (S) |
| Time bands 00–06, 06–08, 08–10 and 21–24 are "default OFF" for promotional messages unless the customer opts in. "Transactional type and service type … shall not be blocked during any time band." So promotional traffic goes out **10:00–21:00 (11 h)** by default. | TCCCPR 2018 Schedule-II item 3, as consolidated by TRAI on 10 Nov 2026, p.52: https://www.trai.gov.in/sites/default/files/2026-11/CR_10112026.pdf | (P) |
| Header suffixes -P/-S/-T/-G added from 2025 (Second Amendment) | https://trai.gov.in/sites/default/files/2025-02/Regulation_12022025.pdf | (P) |

**Promotional share assumed below: 39% (unverified).** No primary source gives it, so the tables also show the conservative case, where all traffic falls in 10:00–21:00. That conservative case is the one ARCHITECTURE-PLAN.md §3 used.

### 1e. Peak-to-average

I found no published Indian A2P figure for peak TPS or hourly share from TRAI, DoT or any aggregator. The factors below rest on analogues.

| Figure | What it measures | Source | Mark |
|---|---|---|---|
| UK business SMS: 11.2% of daily traffic in 10–11am; Australia 34% | busy-hour share of A2P SMS (2.7x and 8.2x flat) | Esendex: https://ops.esendex.co.uk/?p=8900102 | (S, excerpt only, unverified) |
| Telecom busy hour ≈ 8.9% of daily traffic; traffic-engineering design hour ≈ 10% | busy-hour share (2.1–2.4x flat) | US patent 8825061; https://en.wikipedia.org/wiki/K_factor_(traffic_engineering) | (S) |
| IRCTC: 1,85,513 bookings in 10:00–11:00 (Tatkal hour) against a 13.88 lakh/day average. This is 13.4% of the day, about 3.2x flat (inferred). | Indian OTP-like burst, hourly | https://www.irctc.com/internet-ticketing.php | (P) |
| IRCTC: 30,155 tickets in one minute (10:01, 12 Mar 2025). That is about 9.8x the busy-hour per-minute rate and about 31x the flat per-minute rate (inferred). | Indian minute peak, single tenant | same | (P) |
| UPI: about 24,000 TPS peak against about 17,000 "average" (1.4x), and about 2.5x the 24-hour average of about 9,500/s in Nov 2026 (inferred) | OTP-adjacent national peak | https://analyticsindiamag.com/ai-features/upi-runs-on-a-100-open-source-stack-now-npci-is-open-sourcing-its-own-innovations ; https://www.businesstoday.in/latest/trends/photo/upi-in-november-about-9500-payments-every-second-and-a-record-824-million-a-day-570538-2026-12-01 | (S) |
| Twilio Cyber Week 2026: messaging up to 91% above a typical day (1.9x), peak 151,600 msg/s | festival-day A2P factor (US) | https://www.twilio.com/en-us/blog/insights/trends/cyber-week-2026-trusted-engagement-record-scale | (P, company) |
| Twilio Cyber Monday 2024: 1.1 bn messages, peak 68,316 msg/s; peak second = 5.4x the day's flat average (inferred) | second-level peak over the day | https://www.twilio.com/en-us/blog/insights/trends/record-breaking-cyber-week-2024 | (P, company) |
| India New Year's Eve 2007/08: over 1 bn SMS, "300 per cent increase", one operator peaked at 19,000 msg/s | festival day, person-to-person SMS era | https://www.lightreading.com/business-management/sms-growth-continues | (S, old) |

**Factors used below (inferred, judgement from the evidence above):**
- **Busy hour = 3x the 24-hour average.** The evidence gives 2.1–3.2x. India's OTP-heavy, daytime-weighted traffic argues for the top of that range.
- **Minute peak = 4x the busy hour, so 12x the daily average.** No source gives this for aggregated multi-tenant traffic. Single event-driven tenants (Tatkal) reach 10–12x over their busy hour. Across hundreds of tenants, bursts partly average out.
- **Festival day = 2x a normal day**, so the festival minute peak is **24x the daily average**. Keep 3–4x as a stress test.

## 2. Calculations

Formulas (all inferred):
- avg = V ÷ 86,400 s.
- 10–21 window with 39% promotional = avg × (0.39 × 24/11 + 0.61) = avg × 1.461. This assumes non-promotional traffic is flat over 24 h.
- 10–21 window, all traffic = avg × 24/11 = avg × 2.182, the conservative case and ARCHITECTURE-PLAN §3's "promo peak".
- Busy hour = 3 × avg. Minute peak = 12 × avg. Festival minute peak = 24 × avg.

The 250 and 273 crore rows are TRAI's measured all-India levels (T2, T3a).

### 2a. Message rates (msg/s)

| Volume/day | Avg | 10–21 window, 39% promo | 10–21 window, all traffic | Busy hour (3x) | Minute peak (12x) | Festival minute peak (24x) |
|---|---|---|---|---|---|---|
| 100 crore | 11,574 | 16,909 | 25,253 | 34,722 | 138,889 | 277,778 |
| 200 crore | 23,148 | 33,817 | 50,505 | 69,444 | 277,778 | 555,556 |
| 230 crore (TRAI BEREC deck) | 26,620 | 38,890 | 58,081 | 79,861 | 319,444 | 638,889 |
| 250 crore (TRAI, Jan–Apr 2026) | 28,935 | 42,272 | 63,131 | 86,806 | 347,222 | 694,444 |
| 273 crore (TRAI, Q1 FY27) | 31,550 | 46,092 | 68,837 | 94,650 | 378,602 | 757,204 |
| 400 crore | 46,296 | 67,635 | 101,010 | 138,889 | 555,556 | 1,111,111 |

Example, 100 crore: 1,000,000,000 ÷ 86,400 = 11,574/s; × 1.461 = 16,909/s; × 2.182 = 25,253/s; × 3 = 34,722/s; × 12 = 138,889/s; × 24 = 277,778/s.

### 2b. Relay application nodes

Assumptions:
- 21,100 msg/s per 2-vCPU node, measured and CPU-bound, with parallel bind fan-out and no 100 ms flush wait (ARCHITECTURE-PLAN.md §3).
- Node count = ceil(rate ÷ 21,100) at 100% CPU, and ceil(rate ÷ 14,770) at 70% target utilisation. 70% is the council's scale-up trigger A.
- Linear scaling per node or per vCPU is **(inferred)** and untested beyond one node.
- Operator throttling is out of scope.

| Volume/day | Busy hour (100% / 70%) | Minute peak 12x (100% / 70%) | Festival minute peak 24x (100% / 70%) | vCPUs at 70%, minute peak |
|---|---|---|---|---|
| 100 crore | 2 / 3 | 7 / 10 | 14 / 19 | 20 |
| 200 crore | 4 / 5 | 14 / 19 | 27 / 38 | 38 |
| 230 crore | 4 / 6 | 16 / 22 | 31 / 44 | 44 |
| 250 crore | 5 / 6 | 17 / 24 | 33 / 48 | 48 |
| 273 crore | 5 / 7 | 18 / 26 | 36 / 52 | 52 |
| 400 crore | 7 / 10 | 27 / 38 | 53 / 76 | 76 |

Example, 100 crore minute peak: 138,889 ÷ 21,100 = 6.58, so 7 nodes. At 70%: 138,889 ÷ 14,770 = 9.4, so 10 nodes (20 vCPU). Add N+1 for availability.

How to read this table (inferred):
- **The busy-hour column is the sustained load.** At 100 crore it is 3 nodes, or one 8-vCPU box at about 41% CPU (34,722 ÷ 84,400, scaled linearly).
- **The minute-peak columns apply only if minute bursts must be processed with no queueing.** With a durable queue in front (the journal now, Kafka later), sending can lag the peak by seconds to minutes. Then the busy-hour column, plus headroom for draining the backlog, is enough for promotional and bulk traffic.
- **OTP traffic cannot wait.** Size the OTP and transactional lane for its own minute peak and the bulk lane for the busy hour. OTP is about 50% of traffic globally (Mobilesquared); the India share is unknown.
- **A mixed design at 100 crore (inferred):** an OTP lane at 0.5 × 138,889 ≈ 69k/s needs 5 nodes at 70%, and a bulk lane at the busy hour needs 3. That is **about 8 × 2-vCPU nodes (16 vCPU)**. At 400 crore it is about 29 (19 for OTP at 277,778/s and 10 for bulk at 138,889/s).
- **One 2-vCPU node (21,100/s at 100%) covers about 182 crore/day at a flat rate**, or about 61 crore/day at a 3x busy hour (inferred). The 2-core / 8 GB box therefore does not carry 100 crore/day with realistic peaks. It carries about 40–60 crore/day.

### 2c. Storage

Per-message sizes come from storage-lab.md §0 and ARCHITECTURE-PLAN.md §4:
- 239 B/msg: today's schema with realistic data.
- 52.5 B/msg: lean per-message schema, top of the 39–53 B range.
- 1.5 B/msg: realistic mix with the store-each-fact-once design (85% campaign with lists reused 10x, 15% API/OTP at about 7.4 B).
- 0.189 B/msg: campaign outcome stream only, measured.

All sizes are compressed bytes on disk before replication, in decimal units (1 GB = 10⁹ B). Per-message records are kept 365 days under DPDP r.8(3).

| Volume/day | Outcome only 0.189 B | Realistic mix 1.5 B | Lean 52.5 B | Today 239 B | 1.5 B × 365 d | 52.5 B × 365 d | 239 B × 365 d |
|---|---|---|---|---|---|---|---|
| 100 crore | 189 MB | 1.5 GB | 52.5 GB | 239 GB | 548 GB | 19.2 TB | 87.2 TB |
| 200 crore | 378 MB | 3.0 GB | 105 GB | 478 GB | 1.1 TB | 38.3 TB | 174.5 TB |
| 230 crore | 435 MB | 3.5 GB | 121 GB | 550 GB | 1.3 TB | 44.1 TB | 200.6 TB |
| 250 crore | 473 MB | 3.8 GB | 131 GB | 598 GB | 1.4 TB | 47.9 TB | 218.1 TB |
| 273 crore | 515 MB | 4.1 GB | 143 GB | 652 GB | 1.5 TB | 52.2 TB | 237.8 TB |
| 400 crore | 756 MB | 6.0 GB | 210 GB | 956 GB | 2.2 TB | 76.7 TB | 348.9 TB |

Example: 100 crore × 1.5 B = 1.5 × 10⁹ B = 1.5 GB/day; × 365 = 547.5 GB a year.

- **Only the outcome stream stays in megabytes per day at 100–400 crore.** The realistic mix is 1.5–6 GB a day, because API and OTP traffic to new recipients needs about 7.4 B/msg to keep the recipient (storage-lab §0 point 5).
- The 1.5 B figure assumes 85% campaign traffic. If India is about 50% OTP (unverified), the mix moves towards about 0.5 × 7.4 + 0.5 × 0.3 ≈ **3.9 B/msg**, roughly 3.9 GB/day at 100 crore (inferred). **Measure Relay's real campaign/API split before promising a figure.**

## 3. What 100 / 200 crore a day means in market terms

| Relay at | Share of India commercial SMS at 230 / 250 / 273 crore | Comparison |
|---|---|---|
| 100 crore/day | 43% / 40% / 37% | About Tanla's entire India position (~35% claimed, about 88–96 crore/day, inferred). About 2x Route Mobile's worldwide all-channel volume (48–52 crore/day). |
| 200 crore/day | 87% / 80% / 73% | More than Tanla and Route Mobile's India business together (about 42–50%, inferred). It would mean being the de facto national SMS channel. |
| 230 crore/day | 100% / 92% / 84% | All of India's 2026 commercial SMS, more than any single aggregator has ever claimed. |
| 400 crore/day | 174% / 160% / 147% | Larger than India today. Reached only if the market keeps growing about 15–20% a year for about 3 years (2.73 × 1.2³ ≈ 4.7 bn, inferred), and Relay then takes about 85% of it. |
| RCS 100 crore/day | about 8x all India RCS (about 12 crore/day, from unverified press) | Not a 2026–27 target. Plan RCS at 5–15 crore/day. |

What this means commercially (all inferred, from the figures above):
- **Revenue at stake.** India's CPaaS market is about ₹14,500 Cr a year, about half of it OTT (Tanla IR FY26), so SMS and voice are worth about ₹7,250 Cr a year. Spread over about 912–1,000 bn commercial SMS a year (T2/T3), that is **at most about ₹0.07–0.08 per SMS** gross. Most of it passes to operators as termination.
  - At ₹0.07–0.08, 100 crore/day is about 365 bn a year, or **₹2,600–2,900 Cr gross revenue a year**. That is about half of Tanla's run-rate (₹13,517 mn × 4 ≈ ₹5,400 Cr) and about 60% of Route Mobile's FY26 revenue (₹44,082 mn, worldwide).
  - Route's blended gross margin of 22.4% (Q2 FY27) suggests about ₹600 Cr of gross profit at that scale, if India SMS margins were similar (unverified).
  - Route's own realised price is ₹11,797 mn ÷ 47.6 bn = **₹0.25 per billable transaction**, a worldwide blend.
- **100 crore/day is a #1-or-#2 national aggregator target, not a startup's first-year target.** Reaching it means winning the top banks, UPI apps, e-commerce and government OTP flows that Tanla says it already holds (8 of the top 10 banks). The software sizing above is the easy part. Operator binds and DLT relationships, sender trust, and pricing at about ₹0.07–0.08 are the hard parts.
- **Engineering target.** Build for 100 crore/day sustained with 2x festival headroom, configured so it scales out linearly. Because of the Kafka and multi-node design, 200–400 crore becomes a matter of adding nodes, not a rewrite. In the sizing above:
  - About 8–10 × 2-vCPU nodes at 100 crore.
  - About 19 at a festival peak.
  - About 38–76 at 400 crore.

## 4. Open items and caveats

- TRAI Q2 FY27's 660.71 bn (T4) needs clarification from TRAI (advqos@trai.gov.in, per the release). If it is real, India is at 7 bn/day and every share above falls by about 2.6x.
- No primary source gives the category split or the hour-of-day distribution of Indian commercial SMS. The 39% promotional share and the 3x / 12x / 24x peak factors are judgement calls. Measure them from Relay's own traffic as soon as there is any.
- The 21,100 msg/s per node was measured on one node, with ClickHouse, Postgres and Redis on the same host. Scale-out past one node (ledger contention, Kafka partitions, ClickHouse insert rate at 100k+/s) is untested.
- Storage sizes come from the storage lab, not production. The 1.5 B/msg mix depends on list reuse and the campaign/API split.
