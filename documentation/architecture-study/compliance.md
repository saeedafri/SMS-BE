# What Relay must keep, for how long, where, and what it must delete

Written 20 Dec 2026 for the storage study (`data-inventory.md`, `storage-lab.md`).
**This is not legal advice.** It is an engineering reading of primary texts so the schema can be
designed; every "must" below should be confirmed by Indian counsel before it drives a deletion job.

Markers: **(interpretation)** = my reading, not stated in the source. **(unverified)** = taken from a
secondary source or a search summary; I could not open the primary text.

How the sources were read. The DPDP Rules (MeitY PDF), CERT-In Directions (cert-in.org.in PDF),
TCCCPR 2nd Amendment 2025 and 3rd Amendment 2026 (trai.gov.in PDFs), Jio and Tata Teleservices
Codes of Practice for Entities were downloaded and read in full text. Halfway through the session
the gov.in hosts became unreachable from this machine (about 28,000 open TCP connections from the
parallel load test used up the local ports). So the DoT 2021 licence amendment, the
CERT-In FAQs, the DPDP Act and the TRAI traceability directions come from search summaries and
law-firm notes, and are marked that way.

---

## 0. What Relay is, legally

| Relationship | Relay's role | Basis |
|---|---|---|
| Recipients of a tenant's messages (phone number, variables, body) | **Data Processor** for the tenant, who is the **Data Fiduciary** | DPDP Act s.2(k): a processor processes "on behalf of a Data Fiduciary"; s.8(2): processors only "under a valid contract" (interpretation that Relay sits here. It holds only if Relay uses the data for the tenant's purpose alone) |
| Tenant staff accounts, logins, IPs, billing contacts, KYC | **Data Fiduciary** | Relay decides the purpose itself |
| Any cross-tenant use (fraud scoring, number reputation, analytics on recipients) | **Data Fiduciary** for that purpose | (interpretation) using recipients' data for Relay's own purpose makes Relay a fiduciary for that purpose and needs its own lawful basis |
| TRAI ecosystem | **Telemarketer** registered on DLT (aggregator function, and delivery function where it holds an operator bind) | TCCCPR 2018 r.2 and the operators' CoP-Entities; Relay sends the PE-TM chain hash in TLV `0x1402` (`documentation/sms/README.md`) |
| DoT licensing | **Not a licensee or authorised entity** | (interpretation) Relay holds no Unified Licence or authorisation under the Telecommunications Act 2023. It buys A2P termination from licensees |
| IT Act | **Intermediary** (receives, stores or transmits electronic records on behalf of others) and a **body corporate** | IT Act s.2(1)(w) (interpretation that Relay fits it) |

The processor role matters most. Under DPDP, the statutory duties fall on the fiduciary (the
tenant), and the fiduciary passes them down by contract. Rule 8(3) does this explicitly for
retention (see 1.1). So **what Relay must keep about recipients is mostly what tenants are obliged
to make Relay keep.** Relay's DPA should state it, so every tenant does not negotiate it separately.

---

## 1. The rules

### 1.1 Summary table

| # | Rule | Applies to Relay? | Data it requires | Retention | Location | Source |
|---|---|---|---|---|---|---|
| 1 | **DPDP Rules 2025 r.8(3)**: retain processing logs | **Yes, from 13 May 2027**: tenants as fiduciaries; Relay through the processor contract (the Rules' own "Case 2" illustration says a fiduciary "is required to ensure that" its processor "also retains the data and associated logs for at least one year") | "such personal data, associated traffic data and other logs of the processing", for the Seventh Schedule purposes (State use for sovereignty and security, or for functions and disclosures under any law, and SDF assessment) | **Minimum 1 year from the date of processing**, then **erase** "unless further retention is required" by another law | Not set by the rule | [MeitY, G.S.R. 846(E), 13 Nov 2025](https://www.meity.gov.in/static/uploads/2025/11/53450e6e5dc0bfa85ebd78686cadad39.pdf), r.8(3), Seventh Schedule |
| 2 | **DPDP Rules r.6(1)(c),(e)**: security logs | **Yes, from 13 May 2027** (fiduciary duty, "including ... processing undertaken ... by a Data Processor"; r.6(1)(f) requires it in the processor contract) | Logs that give "visibility on the accessing of such personal data", plus the personal data needed for detection, investigation and continued processing | **1 year** "unless compliance with any law ... requires otherwise" | Not set | same PDF, r.6(1)(c),(e),(f) |
| 3 | **DPDP Act s.8(7)** with Rules r.8(1)–(2): erase when the purpose is served | **Yes**: tenants must "cause its Data Processor to erase" (s.8(7)(b)) | Personal data whose purpose is served or whose consent is withdrawn | Erase as soon as the purpose is served, but not before the r.8(3) one-year floor (interpretation of how the two fit). Fixed periods (r.8(1), Third Schedule: 3 years of inactivity) apply **only** to e-commerce entities with ≥2 crore users, online gaming intermediaries with ≥50 lakh users, and social media intermediaries with ≥2 crore users. **Not Relay** | n/a | Rules r.8(1), Third Schedule; Act s.8(7) per [Taxmann](https://www.taxmann.com/post/blog/data-retention-erasure-dpdp-act) and [DSCI FAQ](https://www.dsci.in/files/content/documents/2025/faq-on-data-retention-and-data-erasure-v2.pdf) (Act text not opened: unverified wording) |
| 4 | **DPDP r.7**: breach notice | Tenants notify the Board and each data principal; Relay must tell the tenant fast enough for that (contract) | Description, nature, extent, timing; detailed report | Board: "without delay", detailed report **within 72 hours** | n/a | Rules r.7(1),(2) |
| 5 | **DPDP s.16 and r.15**: transfer abroad | Yes | Any personal data | n/a | Allowed except to countries the government notifies (none notified as far as I could find: unverified). r.15 adds conditions on making data available to foreign States. s.16(2) keeps stricter sector laws (see rows 8 and 13) | Rules r.15; s.16 per [Taxmann](https://www.taxmann.com/post/blog/cross-border-data-transfers-under-the-dpdp-act/) |
| 6 | **DPDP s.9**: children | Tenants' duty; Relay must not do the forbidden part | No "tracking or behavioural monitoring of children or targeted advertising directed at children" | n/a | n/a | Act s.9(3) (unverified wording); Rules r.10, Fourth Schedule |
| 7 | **DPDP phase-in** | | Rules 1, 2, 17–21 in force **13 Nov 2025**; r.4 (consent managers) **13 Nov 2026**; r.3, 5–16, 22, 23 (notice, security, breach, retention, children, transfer) **13 May 2027** | | | Rules r.1(2)–(4). A MeitY proposal to bring forward dates for Significant Data Fiduciaries was reported in 2026 ([Mondaq](https://www.mondaq.com/india/data-protection/1773554/meity-plans-to-cut-short-dpdp-compliance-timeline-and-notify-cross-border-restrictions-for-sdfs)) (unverified that it was notified; Relay is unlikely to be an SDF) |
| 8 | **CERT-In Directions, 28 Apr 2022, dir. (iv)**: ICT logs | **Yes**: "All service providers, intermediaries, data centres, body corporate" | "logs of all their ICT systems" (API gateway, auth, app, DB access, SMPP bind, firewall) | **Rolling 180 days** | "maintained within the Indian jurisdiction". The May 2022 FAQs reportedly accept logs stored abroad if CERT-In can get them on request ([Khaitan](https://khaitanco.com/sites/default/files/2022-05/Ergo_20052022_2_1.pdf)) (unverified; FAQs are not law) | [cert-in.org.in PDF No. 20(3)/2022-CERT-In](https://www.cert-in.org.in/PDF/CERT-In_Directions_70B_28.04.2022.pdf) |
| 9 | CERT-In dir. (ii), (i), (iii) | Yes | Report listed incidents; sync clocks to NIC or NPL NTP; name a Point of Contact | Report **within 6 hours** of noticing | n/a | same PDF |
| 10 | CERT-In dir. (v): registration records of **cloud / VPS / data-centre / VPN** providers | **Possible.** Relay is SaaS, and whether CPaaS counts as a "Cloud Service provider" is unclear (interpretation; ask counsel) | Validated customer names, period of hire, IPs allotted, email plus IP plus timestamp at onboarding, purpose, validated address, ownership pattern | **5 years** after the registration is cancelled | n/a | same PDF |
| 11 | **TCCCPR 2018** and the CoP-Entities: aggregator (TM-AF) duties | **Yes** (Relay is a registered telemarketer) | "keep record of all numbers aggregated for complaints resolution and traceability"; "authenticate source of the messages ... and ensure their identity is part of content of message for traceability"; keep details "for carrying out pre and post checks for regulatory compliance" | **No period written** in the CoP | n/a | [Jio CoP-Entities, Sep 2024](https://myjiostatic.cdn.jio.com/jio/regulatory/RJIL_CoP_Entities_Sep24.pdf) §C; [TTL CoP-Entities, 18 Nov 2024](https://s3-ttbs-cms-stage.s3.ap-south-1.amazonaws.com/TTL_Co_P_Entities_dated_l_8_11_2024_7c05bf80e8.pdf) ("keep record of all numbers scrubbed for complaints resolution") |
| 12 | **TCCCPR 2nd Amendment 2025** (12 Feb 2025): traceability | **Yes** | Access providers must "maintain proper traceability of Messages from Senders to the Recipients"; at most **two** telemarketers in the chain (one aggregator, one delivery); RTMs "mandated to use digital platforms that record the trace when the messages pass through them" (by agreement with the access provider) | Not stated | n/a | [TRAI Regulation 1 of 2025](https://trai.gov.in/sites/default/files/2025-02/Regulation_12022025.pdf), r.22 amendment (e) |
| 13 | TCCCPR: complaint windows (sets **how long evidence is needed**) | Indirectly | Complaint fields: sender number or header, complainant number, date, brief of the message | Recipient complains **within 7 days** of receipt (later complaints are kept as "reports"); OAP examines CDRs within **2 business days** (2026); a Sender or TM may appeal to TRAI **within 60 days** of action; a TM found misusing headers is disconnected and blacklisted for **1 year** | n/a | 2025 Amendment r.23(2) proviso; [TRAI Regulation 05 of 2026, 18 Sep 2026](https://www.trai.gov.in/sites/default/files/2026-09/Regulation_18092026.pdf), r.25 and r.29 |
| 14 | TCCCPR 3rd Amendment 2026: complaint records | **No** (operators' duty) | Access providers keep complainant-wise complaint, appeal and report history; TRAI may call for **CDRs** "of the relevant period" (new r.26(4A)) | **2 years**, aligned to the UL and the 2026 authorisation rules | operators | Regulation 05 of 2026, r.24(3),(4), r.26(2A),(4A), Explanatory Memo. ¶12 |
| 15 | TCCCPR Schedule IV(4) (2025): UCC_Detect logs | **No** (operators) | Activity logs and system trails of AI/ML spam detection | **2 years online** | operators | 2025 Amendment, Schedule IV item 4(iii) |
| 16 | **DoT UL amendment, 21 Dec 2021**: commercial records, CDR, EDR, IPDR | **No**: licensees only. Can reach Relay only through operator contract pass-down (open question) | Commercial records, CDR/EDR/IPDR | **2 years** (was 1) | India (licence condition) | [dot.gov.in PDF](https://dot.gov.in/sites/default/files/21122021%20UL%20CDR%20two%20years.pdf?download=1) (not opened: host unreachable; wording confirmed by TRAI's 2026 Explanatory Memo. ¶12) |
| 17 | **Telecommunications (Authorisation for Provision of Principal Telecommunication Services) Rules 2026, r.45(2)** | **No** (authorised entities) | "all commercial records, subscriber data record, call data record ... and any other similar records" | **2 years** | (unverified) | Quoted in TRAI Regulation 05 of 2026, Explanatory Memo. ¶12 |
| 18 | **Telecom Cyber Security Amendment Rules 2025** (22 Oct 2025): "Telecommunication Identifier User Entity" (TIUE) | **Likely** (a non-licensee that uses phone numbers to deliver its service) | Use the Mobile Number Validation platform when required; obey suspension directions; give identifier data on direction | No retention period found (unverified) | n/a | [Mondaq summary](https://www.mondaq.com/india/telecoms-mobile-cable-communications/1703448/telecommunications-telecom-cyber-security-amendment-rules-2025-notified); [Business Standard on G.S.R. 863(E)](https://www.business-standard.com/industry/news/dot-withdraws-duplicate-notice-confirms-amended-cyber-security-rules-stand-125112700954_1.html) |
| 19 | **IT Act s.67C** and **Intermediary Rules 2021 r.3(1)(g),(h)** | **Likely** (intermediary) | (g) content removed on an order, with associated records; (h) a user's registration information after the account is cancelled | **180 days** each (a 2026 draft amendment makes 180 a minimum: unverified status) | n/a | [PRS summary](https://prsindia.org/billtrack/the-information-technology-intermediary-guidelines-and-digital-media-ethics-code-rules-2021); [JSA Apr 2026](https://www.jsalaw.com/wp-content/uploads/2026/04/JSA-Prism-Infotech-April-2026-IT-Rules.pdf) |
| 20 | **CGST Act s.35, s.36**; CGST Rules r.56–58 | **Yes** | Accounts of supplies, invoices, tax | Until **72 months from the due date of the annual return** for the year; longer while an appeal or proceeding is pending | Principal place of business; electronic allowed | [CBIC r.56](https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter7/rule56_v1.00.html); [CGST Act, India Code](https://www.indiacode.nic.in/indiacode/bitstream/123456789/15689/1/A2017-12.pdf) |
| 21 | **Companies Act s.128(5)**; Companies (Accounts) Rules r.3(5) as amended 2022 | **Yes** (if Relay is a company) | Books of account and the vouchers behind them | **8 financial years** | Electronic books need a **daily backup on servers physically located in India** | [Grant Thornton](https://www.grantthornton.in/insights/blogs/recent-amendments-by-mca-in-keeping-of-books-of-accounts) (unverified against MCA text) |
| 22 | WhatsApp (Meta) and RCS (Google RBM) platform terms | Yes, as a contract | Meta Cloud API keeps message content at most **30 days** and deletes routing identifiers within 30 days of the last status; Google RBM keeps A2P messages ≤30 days undelivered and **14 days** after delivery, with billing reports for 30 days | | | [Meta](https://developers.facebook.com/documentation/business-messaging/whatsapp/data-privacy-and-security); [Google RBM](https://developers.google.com/business-communications/rcs-business-messaging/terms-and-policies/data-security) |

### 1.2 Notes that change the design

**DPDP r.8(3) is a floor, not a licence.** It covers "personal data, associated traffic data and other
logs of the processing" for **the Seventh Schedule purposes only**, which are State access under law
and SDF assessment. It does not let Relay or a tenant keep data for their own use, and after a year the
fiduciary "shall cause such personal data and logs to be erased". The MeitY text has two illustrations. In
Case 1 an e-book platform keeps "order confirmation, payment, and delivery events" for a year after the
purchase, even if the user deletes the account. In Case 2 a fiduciary using a cloud provider "is required
to ensure that the C also retains the data and associated logs for at least one year". The SMS equivalent
(interpretation): **the delivery record of every message, with the recipient, kept 1 year, then erased.**
Commentators disagree on how wide "personal data" is here ([Bar & Bench](https://www.barandbench.com/view-point/meity-notifies-final-digital-personal-data-protection-rules-2025),
[NALSAR TLF](https://techlawforum.nalsar.ac.in/privacy-with-a-footnote-data-retention-under-the-dpdp-framework/)).
The safe engineering reading is to keep whatever lets the record be produced on a lawful demand under
r.23, and nothing more.

**Erasure requests inside the first year (interpretation).** When a recipient asks the tenant to
erase, and the tenant instructs Relay, s.8(7) yields to "compliance with any law", and r.8(3) is such a
law. Relay should therefore **stop using** the data at once (suppress it from search, exports, analytics
and audiences) but **keep the r.8(3) log until its one-year date**, then erase. Contact lists and
audiences (purpose data) are deleted at once. Message logs (processing logs) are not.

**TRAI does not make Relay keep CDRs for a set period.** The 2-year CDR and complaint-record duties
fall on access providers (rows 14–17). Relay's own TRAI duty is to keep "record of all numbers
aggregated" for complaints and traceability, **with no period written** (row 11). The complaint
lifecycle runs 7 days to complain, 2 business days to examine CDRs, 60 days to appeal and 1 year of
blacklisting. So a TRAI-only floor would be about 90 days (interpretation). DPDP's 1 year is the binding
number. Operators can still add a longer period to the telemarketer agreement: TRAI 2026 lets the
Authority "specify the essential conditions of the agreement between the Access Provider and the Sender
or the Telemarketer" (new r.22 proviso). **Read the Airtel and VIDEOCON agreements for a records clause.**

**DLT does not replace Relay's own log.** Operators record scrubbing, consent, preference and complaint
events on DLT (Jio CoP: "keep records of registered templates in immutable and non-repudiable manner").
DLT sees what the operator receives from Relay's bind. It does not see which tenant, API key or
campaign inside Relay submitted it. The CoP puts traceability of the source on the aggregator:
"authenticate source of the messages ... and ensure their identity is part of content of message for
traceability". The 2026 Explanatory Memo describes how leaked PE, header and template ids are abused
"at TM's portal", and makes a TM that is an accomplice liable to 1-year disconnection. Relay therefore
needs its own record linking **message → tenant → credential (API key or user) → PE/header/template**.
That is how Relay shows it was not the leak (interpretation).

**PE-TM chain binding.** Since 11 Dec 2024, operators reject SMS whose PE→TM chain is undeclared or
mismatched. TRAI directions of 20 Aug 2024, 28 Oct 2024 and 30 Nov 2024 cover it, and
[PR 92/2024](https://cms.trai.gov.in/sites/default/files/2024-12/PR_No.92of2024.pdf) and
[ThePrint](https://theprint.in/india/indias-new-sms-traceability-framework-goes-live/2410921) report it
(directions not opened: unverified wording). Relay sends the chain as the SHA-256 hash in TLV `0x1402`.
The hash formula is from a vendor guide ([Tanla/Karix](https://tanla.freshdesk.com/support/solutions/articles/82000917129-dlt-chain-hashing)).
The chain is **per tenant and route, not per message**. Keep it as a **versioned configuration row**
(valid-from, valid-to), not as a column on every message.

**Localisation.** No law found here forces SMS message logs to be stored in India as such. Three things
pull them there anyway:
1. CERT-In wants ICT logs "within the Indian jurisdiction" (the FAQs soften this to "produce on request").
2. Books of account need a daily backup on servers in India (Companies Rules r.3(5)).
3. Operators and DLT are in India.

**Action (verify):** the only deployment is a Hostinger VPS at an address in `189.0.0.0/8`. That
block is normally allocated by the Latin-American registry (LACNIC) (interpretation from public IP
allocation, not checked). If the VPS is outside India, the ledger backup and the CERT-In logs need an
India copy.

---

## 2. Minimum record per message

Three tiers. The fields are those in `data-inventory.md`.

### 2.1 Kept per message, 1 year (365 days from the send), then erased

These are the r.8(3) "logs of the processing". The law needs the **information**, not a wide row. A
field that can be rebuilt exactly from a frozen campaign or audience snapshot counts as retained, as long
as the snapshot lives as long as the record (interpretation).

| Information | Why the law needs it | Cheapest lossless form |
|---|---|---|
| Recipient number | DPDP r.8(3) (personal data of the processing); TCCCPR CoP "record of all numbers aggregated"; complaints are filed by complainant number | Campaign: position in the frozen audience snapshot. API/OTP: the number itself, or a **reversible** token (encrypted). A one-way hash cannot be "furnished" under r.23 (interpretation) |
| Time submitted to the operator | Complaints are matched on date; CDR matching | Page or batch time plus a small offset |
| Tenant, and the credential that submitted it (API key id or user id) | Source traceability (CoP); leak investigations (TCCCPR 2026 r.22) | Constant per campaign or page. API sends: key id per request batch |
| PE id, header, DLT template id, PE-TM chain version | Traceability chain; a complaint names the header | Constant per campaign; versioned config |
| Variables (what made the body) | DPDP r.8(3) if read to cover content (disputed); answering "what did the user receive" | Template version plus variable values from the audience snapshot. **Do not store `rendered_text`**: it is template plus variables |
| Outcome: accepted or rejected, delivered, undelivered or expired, error code, operator done-time | Billing disputes; complaints ("CDR mismatch" closures); r.8(3) "delivery events" (Case 1) | Status about 1 bit, error code sparse, done-time in minutes after send |
| Operator message id | Matching the operator's CDR in a dispute | Only until settlement plus the dispute window, **unless** an operator contract asks for longer (open question 3). The complaint fields do not need it: (number, header, date) finds the message |

### 2.2 Kept only in aggregate (8 financial years)

Per tenant, day, channel, route or operator, template and status, keep: message count, segments,
amount charged, amount refunded, tax. That supports GST s.36 (72 months after the annual return) and
Companies Act s.128 (8 FY). Neither asks for per-message rows. They ask for accounts and the vouchers
behind them, which are invoices, ledger entries and the usage summary per invoice line (interpretation;
confirm with the auditor). Size: a few kilobytes per tenant per day, so megabytes per year whatever the
volume. Daily backup in India.

### 2.3 Deleted (or never stored)

| Data | When | Why |
|---|---|---|
| Rendered message body as text | Never store it apart from template plus variables; if stored, erase with the record at 1 year | Duplicates the template; extra personal data (minimisation, s.8(7)) |
| **OTP values** | Do not store them; mask in logs at once | Security safeguard (r.6(1)(a)). An OTP is useless after expiry, so it has no purpose to serve (interpretation) |
| Phone numbers, variables and per-message rows | At **1 year** (or the tenant's shorter choice for non-log data such as contact lists) | r.8(3) "shall cause ... to be erased"; s.8(7) |
| Raw DLR text (`dlr_raw`) | When the receipt is settled, unless it is non-standard | Derivable; operator-side record |
| Operator reference map (`message_refs`) | After settlement (today 50 h) | Transient |
| Webhook payload copies (`webhook_events`) | After delivery plus the retry window (days) | Copies of personal data with no separate purpose |
| Tenant account registration data | **180 days** after cancellation (r.3(1)(h)), **5 years** if CERT-In dir. (v) applies (row 10) | Intermediary Rules; CERT-In |
| Server and access logs (`server_log`: `client_ip`, `user_agent`, `user_id`) | **1 year** (already set in `db/clickhouse/013_server_log_one_year.sql`) | CERT-In 180 days, DPDP r.6(1)(e) 1 year |

**Gap in the current product.** The tenant setting `MessageLogRetentionDays` lets a tenant pick
**30, 90, 180 or 365** days (`internal/gen/api/control.gen.go:790`). From 13 May 2027, anything below
365 for the per-message **log** conflicts with r.8(3), whether the tenant asks for it or not
(interpretation). Recommended fix: split the setting in two.
- **Message log** (the 2.1 record): fixed at 365 days, not configurable downward.
- **Content detail** (variables, rendered body, contact lists): configurable 0–365 days.

The variables are the only content that might fall under r.8(3). Get counsel's reading before letting
tenants set them below 365.

---

## 3. Personal data in Relay, and how to keep less of it

| Field | Personal data under DPDP? | Minimisation that still meets the duties |
|---|---|---|
| `msisdn` (recipient number) | **Yes**: a mobile number is an "identifier" (Rules r.14(5) lists "mobile number") | Campaigns: store once in the frozen audience snapshot and refer to it by position (also the storage win in `data-inventory.md`). API sends: keep, encrypted at rest (r.6(1)(a) names "encryption, obfuscation, masking or the use of virtual tokens"). Show masked (`98XXXXX123`) in UI and exports by default. Erase at 1 year |
| Variables and `rendered_text` (names, amounts, account endings, addresses) | **Yes**, when they identify a person | Keep variables, not the rendered text. Encrypt per tenant so that one tenant key deletion is a crypto-erase. Never index the text |
| OTP codes | Security secret (and personal data while live) | Do not persist; mask in every log line |
| `email` | Yes | Same as the number |
| `client_ip`, `user_agent`, `user_id` in `server_log` | Yes (IP plus account identifies a person) | Keep 1 year (CERT-In plus r.6). Do not copy into per-message rows |
| Tenant staff names, emails, phones, KYC documents | Yes (Relay is fiduciary) | Relationship plus 180 days (r.3(1)(h)), or 5 years if CERT-In (v) applies |
| `carrier_ref`, status, error code, times | Traffic data. Personal only when linked to a number | Linked to the number, so kept and erased with it |
| Aggregates (counts per tenant, day and status) | **No** (no individual) | Keep 8 years |

Hashing note: a one-way hash of a phone number is **still personal data** if Relay can re-hash a known
number to find it. Hashing is not erasure. India's 10-digit numbers are easily brute-forced
(interpretation). Use hashing for **join keys and dedup**, and use encryption or deletion for retention
and erasure.

Children (s.9): Relay must not build click-tracking or behavioural profiles over recipients. This
matters for the URL shortener and any "engagement score", because the recipients of school or
ed-tech tenants are children (interpretation).

---

## 4. What competitors publish

| Provider | Message content | Metadata / logs / CDRs | Source |
|---|---|---|---|
| Twilio | Body redaction option: Twilio "never retains message bodies"; numbers masked to last 4 (`XXXX`); data "accessible to production for up to 24 hours" then compliance storage | Message logs **400 days** by default, configurable **7–400** days | [Redaction guide](https://www.twilio.com/docs/messaging/guides/privacy-message-redaction); [changelog](https://www.twilio.com/en-us/changelog/messaging-data-availability-updated-to-13-months) |
| Infobip | **3 months** for CPaaS (6 months for Conversations) | Personal data in traffic data or CDRs "deleted or anonymized after **12 months** unless applicable laws require longer"; API logs 48 h, UI 3 months | [Data retention notice](https://www.infobip.com/policies/data-retention-notice); [message logs](https://www.infobip.com/docs/reporting/message-logs) |
| Vonage | Advanced auto-redact: body and IP "not stored in any of the logs or the CDRs" | Server logs ≤1 month; CDRs **13 months** (numbers encrypted) | [Message privacy](https://developer.vonage.com/en/messaging/sms/message-privacy) |
| Exotel (India) | Not stated | SMS delivery logs **1 year**, not configurable, "Required for DLT compliance"; India region AWS Mumbai | [Data privacy FAQ](https://developer.exotel.com/docs/faqs/data-privacy) |
| Tata Tele Business (Smartflo) | Not stated | CDR and MDR **12 months** online plus **1 year** archive (2 years); service logs 14 days | [Retention policy](https://docs.smartflo.tatatelebusiness.com/docs/data-retention-policy) |
| Gupshup | Not stated | Partner terms: message-log support for **7 days**; apps inactive 90 days may be deleted | [Partner terms](https://www.gupshup.ai/partner-terms-of-use) |
| MSG91 | Not published | Not published; GDPR page mentions a Singapore data centre | [Privacy](https://msg91.com/privacy-policy), [GDPR](https://msg91.com/gdpr) |
| Route Mobile | Not published | "for as long as necessary"; logs hold timestamps, numbers, status, error codes | [Privacy policy](https://routemobile.com/privacy-policy/) |
| Kaleyra (Tata Communications) | Calls itself a "passive conduit"; acts as controller and processor | "internal record retention policy and/or as required by applicable law"; no number | [Kaleyra privacy](https://www.tatacommunications.com/policies/kaleyra-privacy-policy) |

Pattern: **content is short-lived (0 to 3 months) or redacted, and metadata or CDRs about 12–13
months** (Infobip, Vonage, Twilio, Exotel). Indian telecom-side players go to 2 years. That matches the
DPDP 1-year floor plus a margin. Relay's plan in section 2 (1-year record, content as template plus
variables, aggregates for 8 years) is in line with or tighter than every published policy.

---

## 5. Proposed retention schedule

| Store | Keep | Location |
|---|---|---|
| Per-message record (2.1, minimal columns) | 365 days, then TTL drop | India copy required (interpretation; see the localisation note) |
| Frozen audience snapshot and template version per campaign | As long as the newest message that refers to it (365 days) | same |
| Variables (encrypted per tenant) | ≤365 days (tenant may shorten pending counsel) | same |
| Operator ref map, raw DLR, webhook payloads | Until settled plus the retry or dispute window (days) | any |
| `server_log`, auth logs, SMPP bind logs | 365 days | India copy (CERT-In) |
| Usage aggregates, ledger, invoices | 8 financial years | Daily backup in India (Companies Rules) |
| Tenant KYC and registration | Relationship plus 180 days (5 years if CERT-In (v)) | India |
| PE-TM chain, header and template config history | Life of the tenant plus 1 year (interpretation) | any |

---

## 6. Questions for counsel and the operators

**Counsel**
1. Does r.8(3) "personal data ... of the processing" cover the message **content** (variables), or
   only the number and the delivery metadata? This alone decides whether tenants may set content
   retention below a year.
2. Is a reversibly encrypted or tokenised number "retained" under r.8(3)? Is crypto-erasure (destroying
   a per-tenant key) "erasure" under s.8(7)?
3. Is Relay a "Cloud Service provider" under CERT-In direction (v) (5-year customer records)?
4. Is Relay an "intermediary" (Intermediary Rules 180 days) and a TIUE (Telecom Cyber Security Rules)?
   What does a TIUE have to keep?
5. Does the per-invoice usage summary satisfy GST s.35/36 and Companies Act s.128 as the "voucher", or
   must per-message rows be kept for 8 years? (The answer here assumes aggregates suffice.)
6. If the VPS is outside India: which stores need an India copy now (books of account certainly;
   CERT-In logs per the FAQ reading)?
7. The processor DPA template: r.6(1)(f) security clause, r.8(3) one-year retention, s.8(7)(b) erasure
   on instruction, breach notice in hours (to meet the fiduciary's 72 h Board report and CERT-In's 6 h).

**Operators (Airtel, VIDEOCON, and the RCS aggregator Trustsignal)**
1. Does our telemarketer or enterprise agreement set a **records-retention period** or "produce on
   request" duty (the 2-year UL period passed down)? How fast must we answer a complaint or CDR query?
2. During complaint handling, do they ask the TM for per-message proof (operator message id, submit
   time, PE, template), and for how long after the message?
3. Do they need our operator message id kept after settlement, or is (number, header, date) enough?
4. Any rule on where TM data may be hosted?
5. After the 3rd Amendment (18 Sep 2026): has TRAI specified "essential conditions" for TM agreements
   that include records or logs (a stakeholder asked for "delivery entity chain logs for CPaaS
   aggregators")?

---

## Sources (primary first)

- MeitY, DPDP Rules 2025, G.S.R. 846(E), 13 Nov 2025 (English text from p.24):
  https://www.meity.gov.in/static/uploads/2025/11/53450e6e5dc0bfa85ebd78686cadad39.pdf
- PIB backgrounder on the Rules, 17 Nov 2025: https://static.pib.gov.in/WriteReadData/specificdocs/documents/2025/nov/doc20251117695301.pdf
- CERT-In Directions No. 20(3)/2022-CERT-In, 28 Apr 2022: https://www.cert-in.org.in/PDF/CERT-In_Directions_70B_28.04.2022.pdf
- TRAI TCCCPR (Second Amendment) Regulations 2025, 12 Feb 2025: https://trai.gov.in/sites/default/files/2025-02/Regulation_12022025.pdf
- TRAI TCCCPR (Third Amendment) Regulations 2026 (05 of 2026), 18 Sep 2026, with Explanatory Memorandum: https://www.trai.gov.in/sites/default/files/2026-09/Regulation_18092026.pdf
- Jio Code of Practice for Entities, Sep 2024: https://myjiostatic.cdn.jio.com/jio/regulatory/RJIL_CoP_Entities_Sep24.pdf
- Tata Teleservices CoP-Entities, 18 Nov 2024: https://s3-ttbs-cms-stage.s3.ap-south-1.amazonaws.com/TTL_Co_P_Entities_dated_l_8_11_2024_7c05bf80e8.pdf
- DoT UL amendment, CDR/IPDR two years, 21 Dec 2021 (not opened): https://dot.gov.in/sites/default/files/21122021%20UL%20CDR%20two%20years.pdf?download=1
- TRAI PR 92/2024 (traceability live 11 Dec 2024): https://cms.trai.gov.in/sites/default/files/2024-12/PR_No.92of2024.pdf
- CBIC CGST Rule 56: https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter7/rule56_v1.00.html
- Secondary: Taxmann on s.8(7); DSCI FAQ on retention and erasure; Khaitan on the CERT-In FAQs; Grant Thornton on Companies Rules r.3(5); PRS and JSA on the Intermediary Rules; Mondaq on TCS Rules 2025 (links inline above).
- Competitor pages: inline in section 4.
