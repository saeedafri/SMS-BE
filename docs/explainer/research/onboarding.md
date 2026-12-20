# Onboarding REA: what an Indian business-messaging provider must collect from customers

Rapid evidence assessment, written 2026-12-20. Scope: SMS (TRAI DLT), RCS, WhatsApp, commercial terms, and how competitors onboard.
Every item carries a source tag `[S#]` (list at the end) and a confidence tag:

- **[H]** read in a primary source (TRAI, Google, Meta, an operator's own document).
- **[M]** primary-source snippet, or several independent secondary sources that agree.
- **[L]** one secondary source (vendor blog, help page), or sources that disagree on detail.

Nothing here is invented. When a source was not reachable or did not say something, it is in the "Unknown / conflicting" list (section I), not in the checklist.

Method notes: TRAI PDFs from 2025–26 are scanned images; they were OCR'd locally (macOS Vision) and quoted from the OCR text. trai.gov.in and Meta's help center blocked or timed out on some fetches; those items are marked lower.

---

## 0. Vocabulary (who is who in the DLT chain)

| Term | Meaning | Source |
|---|---|---|
| Principal Entity (PE) / Sender | The business whose message it is. Registers on an operator DLT portal, gets a PE ID. | [S1] [H] |
| Telemarketer (TM) / Aggregator | The registered party that hands traffic to the operator. A provider like us is the TM. | [S1] [H], [S9] [H] |
| Header | Sender ID. TRAI: "alphanumeric string of maximum eleven characters"; example as shown on handset "VD-KOTAKB". The brand part customers register is commonly 6 characters. | [S1] [H]; 6-char: [S14] [M], [S21] [M] |
| Content template | Fixed text + variable slots, registered per header; gets a template ID. | [S1] [H] |
| Consent template | Text used to seek a customer's consent for promotional/explicit messages. | [S1] [H] |
| CTA whitelist | URLs, APKs, OTT links, callback numbers (and since Nov 2025, typed variable tags) the PE has registered. | [S3] [H], [S5] [H] |
| PE–TM chain | The declared path PE → TM(s) → operator. Must be bound on DLT; unbound traffic is blocked. | [S6] [M], [S7] [M] |

TRAI's own list of what any sender (OTP, transactional, service or promotional) must complete: (a) PE registration, (b) header assignment, (c) content template registration, (d) passing PE ID, header and content template ID with every message, (e) consent template registration if any, (f) consent acquisition if any. [S1] [H]

---

## A. Business KYC (account level) — what we ask, why, who, where used

| # | What we ask | Why | Who needs it | Where it is used | Source / confidence |
|---|---|---|---|---|---|
| A1 | Registered legal name exactly as on incorporation/PAN | DLT portals reject on name mismatch across documents; Meta verification matches legal name | Every customer | DLT PE registration; Meta business verification; GST invoice | [S10] [L] (Exotel: mismatch is the most common rejection), [S25] [L] |
| A2 | Entity type (pvt/public ltd, LLP, partnership, proprietorship, government, SEBI-registered, trust/society) | Document list differs by type (e.g. Tata: Govt needs LoI/agreement from Govt; SEBI entity needs SEBI certificate) | Every customer | DLT PE registration | [S11] [M] (Gupshup reproducing Tata's lists), [S12] [H] (Airtel: govt entity self-certification) |
| A3 | Business PAN (number + scan) | Mandatory identity proof on every DLT portal | Every customer | DLT PE registration; TDS; invoice | [S12] [H] (Airtel: "Pan Number (Entity)"), [S14] [M] (Infobip: PAN mandatory) |
| A4 | Proof of entity: one of GST certificate, Certificate of Incorporation (CIN), TAN, Shop & Establishment, FSSAI, IEC, Udyam | Establishes the business exists | Every customer | DLT PE registration; Meta verification | [S12] [H], [S14] [M], [S25] [L] |
| A5 | Proof of address of the organisation | Required by DLT document policy | Every customer | DLT PE registration | [S12] [H] |
| A6 | Authorised signatory: name, designation, ID proof; Aadhaar number of signatory appears on Airtel's checklist | Portal requires a named person accountable for the entity | Every customer | DLT PE registration | [S12] [H] |
| A7 | Letter of Authorisation on company letterhead, signed by director/owner, naming the person registering (board resolution or PoA as signatory proof) | Portals require proof the registrant may act for the entity | Every customer | DLT PE registration (Airtel, Jio, SmartPing) | [S12] [H], [S14] [M], [S15] [L] |
| A8 | GSTIN (or GST declaration if not registered) | Airtel accepts a GST declaration format when no GSTIN; also needed for B2B tax invoice and input tax credit | Every customer (GSTIN if registered) | DLT (Airtel); our invoices | [S12] [H]; invoicing: section F |
| A9 | Compliance contact: individual email + mobile (not a distribution list) | Portals OTP-verify mobile and email; Google requires an individual brand contact for RCS | Every customer | DLT portals; RCS brand verification | [S11] [M], [S18] [H] |
| A10 | Physical verification / biometric authentication / unique mobile linking of senders and telemarketers at registration | Introduced by TCCCPR amendment of 12 Feb 2025; performed by access providers | Every sender (done by the operator, we should expect it) | Operator DLT registration | [S4] [H] (PR 11/2025, para v(d)) |
| A11 | Whether the customer sends A2P voice calls; if so, declared CLI ranges | TCCCPR 3rd Amendment (18 Sep 2026): A2P calls without prior declaration are treated as UCC | Customers using voice/robo-calls only | Originating access provider | [S2] [H] |
| A12 | Proof of inquiry, where sending on the basis of a customer inquiry | 3rd Amendment: inquiry-based messages allowed for 7 days only, inquiry must be written/digital and kept verifiable | Senders relying on inquiries (e-commerce) | Our audit trail / customer's records | [S2] [H] |

---

## B. SMS: DLT registration checklist

### B1. Principal Entity registration on operator portals

| Portal | URL | Fee | Validity / renewal | Timeline | Source / confidence |
|---|---|---|---|---|---|
| Airtel | dltconnect.airtel.in | ₹5,000 + GST = ₹5,900 | Article says 1 year, renew at same cost | "a couple of days" | Fee: [S12] [H] (checklist: "Registration fee (Rs. 5900)"), renewal [S16] [L]; time [S15] [L] |
| Jio TrueConnect | trueconnect.jio.com | ₹5,000 + GST | Jio emailed an annual renewal in Jan 2023 | "a day or two" | [S17] [L], [S15] [L] |
| Vi (Vilpower) | vilpower.in | ~₹5,900 incl. GST | not found | not found | [S16] [L]; [S19] [L] |
| BSNL | ucc-bsnl.co.in | ₹3,540 (one source) | 1 year | not found | [S16] [L] — conflicts with ₹5,900 elsewhere |
| Tata Tele | telemarketer.tatateleservices.com:8082 | not found | not found | 3–7 working days | [S11] [M] |
| SmartPing / PingConnect | smartping.live / pingconnect.in | SmartPing ₹5,000 + GST (MSG91); PingConnect free (Gupshup) | not found | PingConnect 24–48 h | [S15] [L], [S11] [M] |

- Register once, then reuse the PE ID on other operators: Infobip says only the first platform charges; Gupshup's flow asks "already registered with another operator? enter your entity ID". [S14] [M], [S11] [M]
- What the customer gets: a PE ID (Entity ID), used on every message. [S1] [H]

### B2. Header (sender ID) registration

| What we ask | Rule | Source / confidence |
|---|---|---|
| Header text | TRAI: max 11 alphanumeric characters as displayed (e.g. "VD-KOTAKB"). Registered brand part: 6 chars; alpha for transactional/service, 6-digit numeric for promotional. | [S1] [H]; [S14] [M] |
| Header category (promotional / service / transactional / government) | Since the 12 Feb 2025 amendment, operators append -P / -S / -T / -G to the header shown to the handset, derived from the registered category. Customer does not configure the suffix. | [S4] [H] |
| Temporary or permanent | PE must classify every header at registration; temporary headers are deactivated at the end of their term. | [S3] [H] (TRAI direction Feb 2023, cited in 12 May 2023 doc, para 17(b)(iii)) |
| Keep it in use | Headers unused for 30 days are temporarily deactivated; PE reactivates online. | [S3] [H] para 17(b)(i–ii) |
| Distinct header | Look-alike headers differing only by letter case are rejected. | [S3] [H] para 17(c) |
| Re-verification | Operators run quarterly re-verification of headers and templates. | [S3] [H] para 17(e) |

### B3. Content template registration

| What we ask | Rule | Source / confidence |
|---|---|---|
| Template text with variable slots | Default: max 2 variables (3rd "in case of exigency"); variables non-contiguous and not separated only by space/comma/special characters (Feb 2023). More than 3 allowed in special cases with justification, sample message, approval by a different authority than the template approver (May 2023). | [S3] [H], [S5] [H] |
| Fixed share | At least 30% of characters must be fixed content when extra variables are allowed. | [S3] [H] para (a)(iii) |
| Long variables | Where a value cannot fit in 30 characters, more than one contiguous variable of the same type may be allowed with justification and sample. | [S3] [H] para (b) |
| **Variable tag per slot** (mandatory since 18 Nov 2025) | Each variable must be pre-tagged: `#number#`/`#numeric#` (digits only), `#url#` (validated against registered CTA: static, dynamic or short URL), `#urlott#` (CTA under OTT or APK), `#cbn#` (callback number: mobile, landline or toll-free), `#email#` (valid email), `#alphanumeric#` (≤ 40 characters). | [S5] [H] (Annexure-I) |
| Tag compliance timeline | New templates: tagged from 10 days after 18 Nov 2025. Scrubbing against whitelist within 30 days. Existing templates fixed within 60 days of scrubbing start; 60-day logger mode, then failing messages are "rejected outright and not delivered". | [S5] [H] para 8 |
| Template type/category | Promotional, service (implicit/explicit), transactional; must match header category. Mixed promotional content in a transactional template is not allowed. | Categories: [S1] [H] (definitions); mismatch rule: [S20] [L] |
| Template ID | Issued by DLT to the customer; travels with every submit. | [S1] [H] |

### B4. CTA / link whitelisting (URL, APK, OTT, callback number)

- From 1 Oct 2024, operators may not carry messages containing URLs/APKs/OTT links that are not whitelisted. [S8] [M] (TRAI direction 20 Aug 2024 via press coverage; direct fetch failed)
- Only whitelisted URLs/APKs/OTT links/callback numbers in templates; where a URL has fixed and variable parts, the fixed part must be whitelisted. [S3] [H] para (c)–(d)
- Annexure-I of the Nov 2025 direction validates `#url#` against CTAs registered as "Static or Dynamic or Short URL", i.e. a registered short URL is a valid CTA type. [S5] [H]

### B5. Consent

| What we ask | Rule | Source / confidence |
|---|---|---|
| Consent template (for promotional/explicit) | Must be registered; consent acquired through it. | [S1] [H] |
| Digital Consent Acquisition | Consent-seeking messages go from common short code 127xxx and must state purpose, scope and PE/brand name. | [S22] [M] (PIB, Nov 2023; direct fetch 403) |
| Opt-out cooling | No new consent request to a customer who opted out for 90 days after opt-out. | [S4] [H] para ii(d) |
| Transaction consent | Consent given for an ongoing transaction valid only 7 days. | [S4] [H] para ii(e) |
| Implicit consent | Valid only for the duration of the contract; after that service messages need explicit consent. | [S4] [H] para ii(f) |
| Opt-out in promotions | Operators must provide a mandatory opt-out option in promotional messages. | [S4] [H] para ii(a) |
| Legacy consents | 3rd Amendment (Sep 2026): legacy consents valid only if obtained verifiably and registered on the operators' digital platform. | [S2] [H] |
| Inquiry-based | 7 days from the inquiry, inquiry kept in verifiable form. | [S2] [H] |

### B6. PE–TM chain binding

- What the customer does: on their DLT portal, add our TM ID as a chain, we accept, then they give final approval. [S6] [M] (MSG91), [S9] [H] (AWS doc: "Once approved by the TM, the request will go back to you as the PE")
- Enforcement: logger mode from 1 Nov 2024; blocking from 11 Dec 2024. [S7] [M] (TRAI directions 28 Oct and 30 Nov 2024; vendor dates disagree, 1 Dec vs 11 Dec)
- Intermediaries between PE and TM limited "to ensure full traceability". [S4] [H] para v(c)
- Vi allows at most two TMs per chain per PE. [S19] [L]
- What we must publish: our TM name and TM ID (MSG91 and AWS publish theirs on public help pages). [S6] [M], [S9] [H]

### B7. Enforcement the customer must understand (affects onboarding terms)

- Complaint threshold: 5 complaints in 10 days (Feb 2025); from Sep 2026, 3 complaints in 10 days if the sender is also AI-flagged. [S4] [H], [S2] [H]
- First violation: outgoing services barred 15 days; repeat: all telecom resources disconnected for 1 year and blacklisted. [S4] [H]
- Misused header/template: operator suspends it within 6 hours; sender must remediate and file a police complaint; if the TM is at fault, all TM resources disconnected for a year. [S2] [H]
- TRAI may prescribe essential clauses for operator–sender/TM agreements, and may classify senders into categories with different enforcement. [S2] [H]

---

## C. Our own obligations as the Telemarketer (not asked of customers, but gates onboarding)

| Item | Detail | Source / confidence |
|---|---|---|
| TM registration on each operator | Separate from PE registration. Airtel's checklist (older) lists for TMs: security deposit ₹50,000 (refundable) and a service agreement on ₹100 stamp paper signed with Airtel's circle legal; "Not applicable for enterprise registration". | [S12] [H] (document undated; registration fee "waived off till 9th Feb 20" implies ~2020) |
| TM fee | ₹5,000 + GST, 1-year validity (one vendor). | [S16] [L] |
| TM physical/biometric verification | Feb 2025 amendment. | [S4] [H] |
| Pass DLT IDs on every submit | PE ID, header, content template ID (TRAI); SMPP TLVs carry them (our code uses 0x1400/0x1401/0x1402 for entity, template, chain hash). | [S1] [H]; code: `internal/connector/smpp.go` |

---

## D. RCS (Google RBM and Indian carriers)

| What we ask | Rule | Source / confidence |
|---|---|---|
| Agent display name, description | Shown to users; description may not contain HTML/JSON/scripts/escape sequences. (Vendors cite 40-char name and 100-char description; Google's page states no limit.) | [S18] [H]; limits [S23] [L] |
| Logo | 224 × 224 px, shown as rounded square; avoid transparent background. | [S18] [H] |
| Banner | 1440 × 448 px. | [S18] [H] |
| Brand colour | ≥ 4.5:1 contrast against white. | [S18] [H] |
| Contacts | At least one of phone (E.164), website, email; individual email; some Indian 1800 numbers need a placeholder via support. | [S18] [H] |
| Privacy policy URL, Terms of Service URL | Required for launch; checked for accuracy and public accessibility. | [S18] [H], [S24] [H] |
| Use case | OTP, transactional, promotional, or multi-use; descriptions must match. Multi-use must prove the 2nd use case within 6 months. | [S24] [H] |
| Launch questionnaire | Triggers, interactions (transcript or preview video), opt-out keywords incl. STOP and exact confirmation text; opt-in description optional. Since 7 Oct 2026 preview video optional for Google-managed launches if transcripts provided. | [S24] [H], [S26] [H] |
| Brand contact authorisation | Individual employee confirms by email (rbm-support@google.com); optional PDF documents (≤ 5 × 50 MB) since Jan/Apr 2026. Verification tokens from a Verification Authority are optional today, to be required by some carriers later. | [S27] [H], [S26] [H] |
| Indian tax IDs | Indian vendors ask PAN/GST (or 2 of: incorporation cert, Udyam, trade licence). Google's docs do not list these. | [S23] [L] |
| Timeline | Google-managed: 1–3 business days if the brand replies within 24 h; carrier-managed: varies. Google-managed launch requires a prior launch on a carrier-managed network in the same country. | [S24] [H], [S28] [H] |
| India traffic limits | From 7 Jan 2026, promotional agents in India have a 28-day unique-user cap by reputation (new agents start low); from 1 Apr 2026, a daily cross-agent cap for low-reputation promotional agents. | [S26] [H] |

---

## E. WhatsApp Business Platform (Meta)

| What we ask | Rule | Source / confidence |
|---|---|---|
| Meta business portfolio + business verification documents | India documents accepted per vendors: certificate of incorporation, GST certificate, Udyam, shop & establishment, business PAN, IEC, utility bill, bank statement; name/address must match. | [S25] [L] (Meta's own list page did not render) |
| Display name | Reviewed after registration; shows in chat list only after approval; 10 changes per 30 days; re-register within 14 days of approval. | [S29] [H] |
| Templates | Categories marketing, utility, authentication. Review up to 24 h. Mixed utility+marketing → marketing. Authentication requires library template, OTP button, no URLs/media/emoji, params ≤ 15 chars. From 1 Dec 2026, utility/marketing templates with auth content are rejected. 250 templates per account unverified, 6,000 verified. | [S30] [H], [S31] [H] |
| Messaging limits | Unique users outside the service window per rolling 24 h, per business portfolio: 250 → 2,000 → 10,000 → 100,000 → unlimited. 2,000 reached by verification, partner verification, or 2,000 delivered high-quality template messages in 30 days. | [S32] [H] |
| Pricing categories | Per-message pricing since 1 Jul 2025: marketing, utility, authentication, authentication-international, service. From 1 Oct 2026, 1,000 free service messages per number per month. India billing must move to INR by 31 Dec 2026 or messages stop 1 Jan 2027. | [S33] [H] |
| Indicative India rates | Marketing ~₹0.8631, utility/auth ~₹0.115, auth-international ~₹2.4971 (2026, plus GST). | [S34] [L] — not checked against Meta's rate card |
| Prepaid vs invoiced (India) | UPI top-up → prepaid; saved card → invoiced; cannot switch later. | [S35] [H] |

Note: our WhatsApp provider is a fake today (CLAUDE.md), so these are requirements for when it goes live.

---

## F. Commercial onboarding

| What we ask / set | Detail | Source / confidence |
|---|---|---|
| Billing model: prepaid wallet or postpaid | Market norm in India self-serve is prepaid wallet + 18% GST; enterprise on custom terms. Gupshup's wallet allows a set overdraft. MyOperator postpaid requires auto-pay with a system credit limit. | [S36] [L], [S37] [L] |
| Security deposit | Only documented deposit found is Airtel's ₹50,000 refundable TM deposit (provider-side, not customer-side). No competitor customer-deposit policy found. | [S12] [H]; customer side: unknown |
| GST on messaging | Telecommunication services SAC 9984 at 18%; place of supply under IGST s.12(11). Exact 6-digit SAC for A2P SMS aggregation not settled (998413 used by some). | [S38] [M] (GST Council telecom FAQ), [S39] [L] |
| Customer GSTIN on invoice | Needed for the customer's input tax credit (vendor statement). | [S16] [L] |
| E-invoicing | Mandatory if aggregate turnover > ₹5 crore in any year since FY 2017-18 (from 1 Aug 2023); AATO ≥ ₹10 crore must report to IRP within 30 days (from 1 Apr 2025). Applies to us as supplier once we cross the threshold. | [S40] [M] |
| TDS by customer | Income-tax Act 2025 in force from 1 Apr 2026: non-salary TDS moved to s.393 tables (old 194C → Table 6(i); 194J → 6(iii)). Whether SMS charges fall under contract (194C) or technical fees (194J) is fact-specific; one ITAT ruling applied 194C to telecom SMS charges. | [S41] [M], [S42] [L] |
| DLT fees | Pass-through or customer-paid on operator portals (₹5,000 + GST typical), non-refundable per one vendor. | [S16] [L] |

---

## G. Competitors: how they present onboarding

| Provider | Steps they show | Time to first message | What they do for the customer | Source / confidence |
|---|---|---|---|---|
| Twilio | Customer registers company + sender ID on operator DLT portal first, then pre-registers the alphanumeric sender in Twilio Console. International route needs no DLT but sender is overwritten with random 5–9 digit code. No two-way. Bans shortened URLs. | ~10 business days for domestic sender ID provisioning | Console form; picks route | [S43] [M] (page undated) |
| AWS End User Messaging | Customer creates PE (choose "Enterprise"), creates chains to 4 TMs (Route Ledger, Karix, Sinch, Infobip), approves; can start AWS registration with template IDs while chains pend. | not stated | Publishes TM IDs; uses several TMs for redundancy | [S9] [H] |
| MSG91 | Recommends SmartPing (₹5,000 + GST) with "Referred by MSG91" remark; Airtel/Jio guides; PE–TM chain to Walkover Web Solutions, TM ID published; form + 30–40 min acceptance. Prepaid packs + 18% GST. | Entity a day or two; header a day or two | Step-by-step help pages; TM acceptance | [S15] [L], [S6] [M], [S44] [L] |
| Gupshup | Portal links for all 6 DLTs; per-entity-type document lists (Tata); recommends registering on all operators; PingConnect free. Prepaid USD wallet with overdraft. | PingConnect 24–48 h; Tata 3–7 days | "Help with every step" | [S11] [M], [S36] [L] |
| Infobip | Lists entity, header, template, consent; ₹5,900 on first platform, others free; documents (PAN, LoA, signatory proof, one entity proof); recommends STPL/Airtel/Jio; regulatory support mailbox. | not stated | Regulatory support email | [S14] [M] |
| Route Mobile | 2021 deck: KYC incl. authorised-signatory proof and self-certification; account created after sales submits complete KYC internally. | 3–5 business days (via SMS-Magic) | Sales-led onboarding | [S45] [L] |
| Kaleyra | Only third-party description: sign up → "Update KYC" upload → activation email. | not found | not found | [S46] [L] |
| Exotel (reference) | KYC 1–3 business days; statuses Pending/In Review/Approved/Rejected/Additional Info; trial credits until approved; unlimited resubmissions. | 1–3 business days for KYC | Trial sandbox before KYC | [S47] [M] |

Pattern across competitors: (1) customer does DLT on the operator portal themselves; (2) provider publishes its TM ID and chain steps; (3) customer pastes PE ID / header / template IDs into the provider; (4) a trial or sandbox runs while KYC is reviewed. None found that registers DLT on the customer's behalf as a standard offering.

---

## H. Gap check against our code (`internal/domain/compliance/india.go`, `db/migrations/00038_dlt_ids_are_customer_supplied.sql`)

Read 2026-12-20. Our India registration objects: `pe_rtm_entity` (legalName, PAN, entityType, contactEmail), `tm_mapping` (self-attested), `dlt_header` (header, headerType), `dlt_template` (templateName, dltTemplateId), CTA whitelist (url/apk/ott/callback). Differences from the evidence:

1. **No variable tags.** Templates do not carry `#url#/#urlott#/#cbn#/#email#/#number#/#alphanumeric#` per slot. Since early 2026 untagged/mis-tagged traffic is rejected by operators after logger mode [S5] [H]. Our gate cannot pre-check this.
2. **No `email` CTA type**, and `#alphanumeric#` 40-char limit not enforced. [S5] [H]
3. **Entity types** offer only pvt/public ltd, LLP, proprietorship; evidence shows government, SEBI-registered, partnership and others have distinct document rules. [S11] [M], [S12] [H]
4. **Short URLs.** Our `ValidateCtaURL` rejects every shortener host. TRAI's Annexure validates `#url#` against CTAs registered as "Static or Dynamic or Short URL" [S5] [H], so a whitelisted short URL is lawful. Our rule is stricter than TRAI; Twilio also bans shorteners [S43]. Decide deliberately.
5. **Header types** include `service_explicit`. One secondary source says Service Explicit was retired with the 2025 suffix change; TRAI's press release does not say so. See I-4.
6. **Header length:** we validate exactly 6 alphanumerics. TRAI's definition is up to 11 characters as displayed (prefix + suffix added by operators) [S1] [H]; 6 is the registrable brand part per vendors [S14] [M]. Fine, but worth a comment.
7. **No fields for**: GSTIN, address proof, authorised signatory, LoA, header temporary/permanent flag, consent template ID, 127xxx DCA, A2P voice declaration. These live on the operator portal, so we may not need them, but onboarding copy should tell the customer to have them.

---

## I. Unknown / conflicting

1. **Operator fees and renewal.** ₹5,900 is common, but BSNL ₹3,540 [S16], PingConnect free [S11], "one-time" (Infobip [S14]) vs annual (Jio 2023 email [S17], Airtel per vendor [S16]). No operator's current fee page was reachable. Confirm on each portal.
2. **PE-TM blocking date.** TRAI direction says 11 Dec 2024; some vendors say 1 Dec 2024 [S7].
3. **Header suffix letter.** TRAI PR 11/2025 text reads "-F" for promotional, which the OCR and every other source treat as "-P" [S4]. Likely a typo in the release.
4. **Service Explicit retirement.** Claimed by Storyboard18 (secondary); not in TRAI PR 11/2025. Unverified.
5. **RCS and DLT.** Indian vendors (mtalkz [S20], MSG91 [S23]) say DLT registration applies to RCS; TRAI's TCCCPR text read here covers telecom resources (SMS/voice) and none of the Google docs mention DLT. Unresolved; ask carriers.
6. **Which Indian carriers accept RCS agents and under what process** (Airtel IQ MaaP launched mid-2026, Jio on iPhone Sept 2026 per MEF headlines; articles returned 403). No official Airtel IQ / Jio JBM / Vi document checklist found.
7. **WhatsApp India business verification document list**: Meta's own help page did not render; list is from vendors [S25]. Also conflict on whether unverified accounts are capped (WATI vs Exotel) — Meta's current doc says new portfolios start at 250 and verification is one path to 2,000 [S32].
8. **WhatsApp India rates**: figures from secondary sources only [S34]; Meta rate-card page 404'd.
9. **Foreign entities on DLT**: Plivo/others say domestic routes only for India-registered businesses; PingConnect shows an "overseas company" option [S11]. Unclear.
10. **SAC code for A2P SMS** (998413 vs other) and **TDS section** (194C vs 194J, now s.393 tables) — no authoritative ruling found; get a tax adviser's opinion [S38]–[S42].
11. **Customer security deposits / postpaid credit terms** at Twilio, Infobip, Route Mobile, Kaleyra: not published.
12. **TRAI "5 paisa exemption" for government entities** appears in TRAI's sender navigation; what the 5 paisa charge is and who levies it was not researched.
13. **Per-SMS DLT scrubbing charges** levied by operators on TMs: not found in a citable source.
14. **TCCCPR Fourth Amendment (4 Nov 2026)** reportedly deferred Regulation 35A; one secondary mention only.
15. **Exact effective dates** of 3rd Amendment provisions: in force 30 days after gazette except provisions notified separately [S2 coverage]; not read in the gazette itself.

---

## Sources (accessed 2026-12-20 unless noted)

- [S1] TRAI, "Advice to Senders/Telemarketers" page, trai.gov.in/advice-to-senders, page "Last Updated 17 December 2026".
- [S2] TRAI Press Release No. 119/2026, "TRAI Strengthens Framework for Curbing UCC…", 18 Sep 2026, trai.gov.in/sites/default/files/2026-09/PR_No119of2026.pdf (OCR). Secondary: AZB Partners, 27 Oct 2026, azbpartners.com/bank/the-telecom-commercial-communications-customer-preference-third-amendment-regulations-2026/.
- [S3] TRAI Direction, 12 May 2023 (with Feb 2023 direction text), F.No RG-25/(6)/2022-QoS, trai.gov.in/sites/default/files/2024-09/Direction_12052023.pdf (OCR).
- [S4] TRAI Press Release No. 11/2025, "TRAI Strengthens Consumer Protection with Amendments to TCCCPR, 2018", 12 Feb 2025, cms.trai.gov.in/sites/default/files/2025-02/PR_No.11of2025.pdf (text layer).
- [S5] TRAI Direction, 18 Nov 2025, F.No D-27/1/(2)/2024-QoS, "measures to curb misuse of Headers and Content Templates", trai.gov.in/sites/default/files/2025-11/Directions_18112025_0.PDF (OCR, incl. Annexure-I).
- [S6] MSG91 help, "PE-TM Chain Binding on DLT", msg91.com/en/help/dlt-registration-in-india/pe-tm-chain-binding-on-dlt (undated).
- [S7] TRAI Directions 28 Oct 2024 and 30 Nov 2024 (trai.gov.in/sites/default/files/Direction_28102024.pdf; cms.trai.gov.in/sites/default/files/2024-12/Direction_30112024.pdf) — known via search snippets; direct download failed.
- [S8] TRAI Direction 20 Aug 2024 / PR 53 of 2024 on URL/APK/OTT whitelisting — via search snippets and press (newsonair.gov.in; Business Standard 26 Sep 2024); direct fetch failed.
- [S9] AWS, "Register your company… and create the required Telemarketer chains" (End User Messaging SMS user guide), docs.aws.amazon.com/sms-voice/latest/userguide/registrations-sms-senderid-india-register.html (undated).
- [S10] Exotel developer docs, "DLT Entity Registration", developer.exotel.com/docs/sms-support/dlt-entity-registration (undated, via search snippet).
- [S11] Gupshup, "Entity Registration – DLT Platform", gupshup.ai/dlt/principal-entity-registration (undated).
- [S12] Airtel, "Document Check List" (commercial communication), airtel.in/business/commercial-communication/assets/documents/Document%20Checklist.pdf (undated; fee "waived off till 9th Feb 20").
- [S13] (unused)
- [S14] Infobip docs, "DLT registration", infobip.com/docs/essentials/asia-registration/dlt-registration (undated).
- [S15] MSG91 help, "Entity Registration on DLT Platform", msg91.com/help/MSG91/entity-registration-on-dlt-platform (footer © 2008-2025).
- [S16] SMSGatewayHub, "Airtel DLT Charges 2026…", crm.smsgatewayhub.com/knowledge-base/article/airtel-dlt-charges-2026-registration-fees-renewal-cost-gst-breakdown (2026, undated).
- [S17] TechnoDG news, Jio DLT annual renewal notification, 10 Jan 2023, technodg.com/news/jio-subscription-validity-and-annual-renewal-notification-for-dlt-registrations.html.
- [S18] Google, RCS for Business, "Edit agent information" / logo guidelines, developers.google.com/business-communications/rcs-business-messaging/guides/learn/logo-guidelines (undated).
- [S19] MSG91 help, "PE-TM chain limits by VI DLT", msg91.com/help/dlt-registration-in-india/pe-tm-chain-limits-by-vi-dlt (search snippet); SMSGatewayHub VIL guide (snippet).
- [S20] Mtalkz blog, "RCS compliance & approval requirements in India", 20 Jul 2026, mtalkz.com/blog/rcs-compliance-approval-requirements-india.
- [S21] Our code: internal/domain/compliance/india.go (6-char header pattern).
- [S22] PIB, Ministry of Communications release PRID=1975372 (Nov 2023) on Digital Consent Acquisition — search snippet only (403 on fetch).
- [S23] MSG91, "RCS form registration guide", msg91.com/help/rcs/rcs-form-registration-guide; SMSGatewayHub RCS onboarding document (search snippets).
- [S24] Google, RCS for Business, "Launch approval", developers.google.com/business-communications/rcs-business-messaging/guides/launch/launch-approval (undated).
- [S25] Vendor guides on Meta verification: Exotel developer docs (whatsapp-support/business-verification), 360dialog docs, Zoko, MyOperator (20 Sep 2025), WATI — search snippets.
- [S26] Google, RCS for Business "Latest releases", developers.google.com/business-communications/rcs-business-messaging/whats-new/latest-releases (entries dated 2026).
- [S27] Google, "Brand verification", developers.google.com/business-communications/rcs-business-messaging/guides/launch/brand-verification (undated).
- [S28] Google, "Verify and launch your agent", developers.google.com/business-communications/rcs-business-messaging/guides/launch (undated).
- [S29] Meta, "Display names", developers.facebook.com/docs/whatsapp/display-names (undated).
- [S30] Meta, "Message templates", developers.facebook.com/docs/whatsapp/business-management-api/message-templates (undated).
- [S31] Meta, "Template category guidelines", developers.facebook.com/docs/whatsapp/updates-to-pricing/new-template-guidelines (dates inside, latest 1 Dec 2026).
- [S32] Meta, "Messaging limits", developers.facebook.com/docs/whatsapp/messaging-limits (undated).
- [S33] Meta, "Pricing on the WhatsApp Business Platform", developers.facebook.com/docs/whatsapp/pricing (dated entries through 2027).
- [S34] Secondary India WhatsApp rate reports: MyOperator blog 2026, Monty Mobile, AiSensy (Jan 2026), Free Press Journal — search snippets.
- [S35] Meta, "Prepaid billing", developers.facebook.com/documentation/business-messaging/whatsapp/pricing/prepaid-billing/ (undated).
- [S36] Gupshup support "Basics of Gupshup Wallet and Billing for Prepaid USD Wallet" (403 on fetch; snippet) and echai.ventures comparison (snippet).
- [S37] MyOperator, "India Postpaid Process", 23 Aug 2025 (snippet).
- [S38] GST Council, telecom FAQ, gstcouncil.gov.in/sites/default/files/2024-04/telecom.pdf (snippet: SAC 9984, 18%, POS s.12(11)).
- [S39] busy.in SAC 998413 page (snippet).
- [S40] Tally Solutions / Entrepreneur India on e-invoicing thresholds (GSTN advisory 5 Nov 2024) — snippets.
- [S41] Taxmann / Taxguru on s.393 Income-tax Act 2025 (2026) — snippets.
- [S42] ITAT ruling on 194C vs 194J for telecom SMS charges, taxtmi.com article id 11379 (snippet).
- [S43] Twilio, "India: SMS guidelines", twilio.com/en-us/guidelines/in/sms (undated, © 2026).
- [S44] Third-party MSG91 pricing mirrors (freedom251.com, positioniseverything.net, echai.ventures 10 Nov 2026) — snippets.
- [S45] Route Mobile "DLT TLV Implementation" deck (2021), routemobile.com/wp-content/uploads/2021/08/DLT-TLV-Implementation.pdf; SMS-Magic onboarding guide — snippets.
- [S46] Odoo app store listing for Kaleyra SMS module — snippet.
- [S47] Exotel developer docs, "KYC Verification" and "Account Setup & KYC FAQs" — snippets.
