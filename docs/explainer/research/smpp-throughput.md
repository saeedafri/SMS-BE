# REA: How bulk messages reach handsets, and what limits throughput

Rapid evidence assessment for a "from the basics" course chapter. Compiled 2026-12-20.

**How to read this file**
- Every claim carries a source (URL, publisher, date) and a confidence tag.
  - **[H] High:** a primary specification or the platform owner's own documentation, read directly.
  - **[M] Medium:** a vendor's documentation of its own service (true for that vendor, not universal), or a reputable secondary source.
  - **[L] Low:** marketing copy, third-party blogs, or figures nobody audits.
- "Date" is the publication or last-updated date where the page shows one. Otherwise it is "accessed 2026-12-20".
- **[Derived]** marks arithmetic I did from cited inputs. It is not a published number.
- I invented no numbers. Where nobody publishes a figure (for example, Indian operator TPS per bind), the gap is listed under "Unknown / conflicting".

**Main sources** (cited below by their short names)
- **SMPP34:** *Short Message Peer to Peer Protocol Specification v3.4*, Issue 1.2, 12-Oct-1999, SMPP Developers Forum. https://smpp.org/SMPP_v3_4_Issue1_2.pdf. Full text extracted and read. Section and page numbers below refer to it.
- **SMPPORG-DLR:** "SMPP Delivery Receipt", smpp.org. https://smpp.org/smpp-delivery-receipt.html. Accessed 2026-12-20.
- **WIKI-SMPP:** "Short Message Peer-to-Peer", Wikipedia. https://en.wikipedia.org/wiki/Short_Message_Peer-to-Peer. Accessed 2026-12-20.
- **META-TPUT:** "Throughput", WhatsApp Business Platform docs, Meta. https://developers.facebook.com/documentation/business-messaging/whatsapp/throughput. Accessed 2026-12-20; the page shows no date.
- **META-LIMITS:** "Messaging limits", Meta. https://developers.facebook.com/documentation/business-messaging/whatsapp/messaging-limits. Accessed 2026-12-20.
- **META-ERR:** "WhatsApp error codes", Meta. https://developers.facebook.com/documentation/business-messaging/whatsapp/support/error-codes. Accessed 2026-12-20.
- **G-SEND:** "Send messages", RCS for Business, Google. https://developers.google.com/business-communications/rcs-business-messaging/guides/build/messages/send. Accessed 2026-12-20.
- **G-BP:** "Best practices", RCS for Business, Google. https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/best-practices. Accessed 2026-12-20.
- **G-USECASE:** "Agent use cases and business rules", Google. https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/agent-use-cases. Accessed 2026-12-20.
- **G-HOW:** "How RCS for Business works", Google. https://developers.google.com/business-communications/rcs-business-messaging/guides/get-started/how-it-works. Accessed 2026-12-20.

---

## 1. The path of an A2P SMS, from application to handset

### 1.1 The hops, in plain words

1. **The business application** (the "principal entity" in Indian rules) calls an aggregator over HTTP, or opens an SMPP session itself.
2. **The aggregator, or ESME**, holds one or more SMPP *binds* (TCP sessions) to an operator's **SMSC** and sends each message as a `submit_sm`.
   - In SMPP terms, the ESME is the "External Short Message Entity" that talks to the SMSC. [H] SMPP34 §2.
3. **The SMSC answers at once with `submit_sm_resp`.** The answer carries a `message_id` and a status.
   - That status only says whether the message is "valid (i.e. accepted by the SMSC for onward delivery)". It is **not** delivery. [H] SMPP34 §2.5.1, p.20.
4. **The SMSC finds the handset.**
   - For GSM/3GPP networks, the network asks the recipient's **HLR** (MAP `SendRoutingInfoForSM`) where the subscriber is right now.
   - It then forwards the message (MAP `MT-ForwardSM`) to the serving MSC or SGSN, which hands it to the phone.
   - [M] Wikipedia, "Short Message Service technical realisation (GSM)", https://en.wikipedia.org/wiki/Short_Message_Service_technical_realisation_(GSM), accessed 2026-12-20. The normative text is 3GPP TS 23.040 and TS 29.002, which I did not read directly.
5. **Store and forward.**
   - If the phone is off or out of coverage, the HLR answers "absent subscriber". The SMSC keeps the message and retries.
   - When the phone comes back, the HLR alerts the waiting SMSCs (`AlertSC`, using the "message waiting data" list).
   - After a successful delivery, the message is removed and a delivery report goes to the sender if one was requested.
   - [M] Same Wikipedia page. 3GPP TS 23.040 §8 covers SC behaviour.
   - In SMPP, the default mode is "Default SMSC Mode (e.g. Store and Forward)". [H] SMPP34 §5.2.12 esm_class, p.121.
6. **Validity period.** The `validity_period` parameter "indicates the SMSC expiration time, after which the message should be discarded if not delivered". [H] SMPP34 §5.2.16, p.124.
   - Defaults vary by provider:
     - Sinch: "2 days (2,880 minutes)". [M] Sinch Support, "Validity Period (VP)", https://support.sinch.com/hc/en-us/articles/53322027580051-Validity-Period-VP, 2026-07-09.
     - SMSPortal: 24 h. [M] SMSPortal "PDU Details", https://docs.smsportal.com/docs/smpp-pdu, accessed 2026-12-20.
     - One help centre says most networks use 48–72 h. [L] seven.io, https://help.seven.io/en/validity-period-how-long-will-you-try-to-deliver-my-sms, accessed 2026-12-20.
   - When the validity period runs out, "an SMSC would generally return an expired delivery report". [M] Sinch, same page.
7. **Delivery receipt (DLR).** When a registered message reaches a *final* state, the SMSC "should generate a receipt message addressed to the originator". It sends the receipt back over SMPP as a `deliver_sm` (or `data_sm`), with esm_class message type "SMSC Delivery Receipt". [H] SMPP34 §2.11, p.34; §5.2.12, p.121.
   - Receipts only flow to a bind that can receive: receiver or transceiver. [H] SMPP34 §2.2.
8. **Number portability (MNP).**
   - In India, the DoT allocates Location Routing Numbers (LRNs) to operators. Routing to ported numbers is built on them. [M] DoT, "Mobile Number Portability (MNP)", https://dot.gov.in/access-services/mobile-number-portabilitymnp, accessed 2026-12-20.
   - How an Indian A2P aggregator does the MNP lookup in practice (which database, and whether the operator does it after the bind) is **not documented in any source I found**. See Unknowns.

### 1.2 The Indian compliance layer (it sits in the path)

- **Before sending**, a principal entity must:
  - register as a PE,
  - register headers (up to 11 characters),
  - register content templates,
  - register a consent template.
- **On every message**, it must send the "PE ID, header, and content ID" to the operator. "Failing to follow any steps will not allow you to send" commercial communication. [H] TRAI, "Advice to senders", https://trai.gov.in/advice-to-senders, last updated 17 Dec 2026.
- **Basis:** TCCCPR-2018 was issued 19 July 2018 and runs on DLT (distributed ledger) platforms that the operators run. [H] TRAI documents listed via https://trai.gov.in. Date from TRAI press material.
- **Scrubbing** checks PE-ID and header, blocks unregistered headers, and checks content against templates. [M] COAI submission to TRAI, https://trai.gov.in/sites/default/files/coai_10102024.pdf, 10-Oct-2024.
- **URL / APK / OTT-link whitelisting** has been enforced since 1 Oct 2024. [H] TRAI Press Release 80/2024, https://trai.gov.in/sites/default/files/PR_No.80of2024.pdf.
- **PE → telemarketer chain binding (traceability):**
  - Logger mode started 1 Nov 2024.
  - From **1 Dec 2024**, "reject the messages … where the complete chain is not defined or does not match".
  - [H] TRAI Direction 28-Oct-2024, https://trai.gov.in/sites/default/files/Direction_28102024.pdf, as quoted in search excerpts. I could not open the PDF itself (fetch timed out); the date is corroborated by PIB/DataGuidance.
- **Variable tagging:** "each variable field … shall be pre-tagged". [M] TRAI Directions 18-Nov-2025, https://trai.gov.in/sites/default/files/2025-11/Directions_18112025_0.PDF, from a search excerpt only.
  - Twilio's India page agrees: generic `{#var#}` is "no longer permitted". [M] Twilio, "India SMS guidelines", https://www.twilio.com/en-us/guidelines/in/sms, accessed 2026-12-20.
- **Scale of the DLT system:** about 2,80,000 PEs and 3,000,000 active headers. [M] TRAI Consultation Paper 28-Aug-2024, https://trai.gov.in/sites/default/files/CP_28082024.pdf, from a search excerpt only.
- **Teaching point:** DLT scrubbing is a per-message check on the operator side. No source publishes how long it takes. See Unknowns.

### 1.3 What "delivered" really means, and its limits

- **"Accepted" is not "delivered."** `submit_sm_resp` only means "accepted by the SMSC for onward delivery". [H] SMPP34 §2.5.1.
  - Twilio draws the same line between its statuses:
    - `sent`: "The nearest upstream carrier accepted the outbound message"
    - `delivered`: "confirmation of outbound message delivery from the upstream carrier" and, "where available, the destination handset"
  - [M] Twilio, Message resource, https://www.twilio.com/docs/messaging/api/message-resource, accessed 2026-12-20.
- **A DLR reports the SMSC's view of the outcome.**
  - "DELIVERED … Message is delivered to destination".
  - It is not a read receipt. SMPP has a separate "SME Delivery Acknowledgement", which is "an indication from the recipient SME that the user has read the short message". Bulk SMS rarely uses it. [H] SMPP34 §2.11, p.34; §5.2.28.
- **There is no standard DLR text format.**
  - "The format for this Delivery Receipt message is SMSC vendor specific but following is a typical example": `id:IIIIIIIIII sub:SSS dlvrd:DDD submit date:YYMMDDhhmm done date:YYMMDDhhmm stat:DDDDDDD err:E Text:…`. [H] SMPP34 Appendix B, p.167.
  - Error codes inside it "are Network or SMSC specific". [H] SMPP34 App. B.
  - smpp.org repeats that it is "SMS gateway and SMSC platform specific". [H] SMPPORG-DLR.
- **Final stat values** (App. B, Table B-2): `DELIVRD`, `EXPIRED`, `DELETED`, `UNDELIV`, `ACCEPTD`, `UNKNOWN`, `REJECTD`. [H] SMPP34.
  - Watch out: `ACCEPTED` in SMPP means "manually read on behalf of the subscriber by customer service". It does **not** mean accepted by the network. [H] SMPP34 §5.2.28.
  - Vendors use it differently. Twilio describes ACCEPTD as "accepted by the SMSC". [M] Twilio SMPP DLR doc, https://twilio.com/docs/smpp/messaging-handling-and-delivery-receipts, accessed 2026-12-20.
- **`message_state` numeric values:** ENROUTE 1, DELIVERED 2, EXPIRED 3, DELETED 4, UNDELIVERABLE 5, ACCEPTED 6, UNKNOWN 7, REJECTED 8. [H] SMPP34 §5.2.28, Table 5-6.
  - Better than parsing the text: SMPP 3.4 provides `receipted_message_id` and `message_state` TLVs. [H] SMPPORG-DLR; [M] WIKI-SMPP.
- **Intermediate statuses (ENROUTE / intermediate notification)** are optional.
  - One use is "to report the outcome of the first delivery attempt that has failed but the message is still held in the SMSC".
  - Support "is specific to the SMSC implementation … and is beyond the scope of this specification". [H] SMPP34 §2.11, p.34.
  - Twilio: "Twilio supports only final delivery receipts." [M] Twilio SMPP DLR doc.
- **Receipts can be missing or late.**
  - Receipts are only produced if `registered_delivery` asked for them.
  - Value `0x02` asks for failure-only receipts. [H] SMPP34 §5.2.17.
  - The ID format (hex or decimal) differs between implementations, which breaks matching. [M] WIKI-SMPP.
  - Twilio retries DLR delivery to its own clients "every 10 minutes for up to 5 days". [M] Twilio SMPP DLR doc.
- **Fake DLRs.** Some suppliers (often grey routes) report "delivered" for messages that never reached a handset. Vendors recommend testing with real handsets. [L] TelQ, https://telqtele.com/sms-testing-guides/fake-dlr, accessed 2026-12-20; [L] CM.com blog, https://www.cm.com/blog/how-fake-dlr-devaluate-a-well-functioning-sms-market/. Both are vendor sources with a commercial interest.
- **Teaching point for the course** [Derived from the above]: "delivered" = the terminating SMSC says the handset network accepted the message. It does not mean read. It is only as honest as the route. And it may never arrive, so the platform needs its own expiry timer. That timer is Relay's reconciler, as described in the repo's CLAUDE.md.

---

## 2. SMPP essentials

### 2.1 Versions

- **3.3** is GSM-only.
- **3.4** added TLVs, transceiver binds and non-GSM support. Issue 1.2 is dated 12-Oct-1999. [H] SMPP34 title page; [M] WIKI-SMPP.
- **5.0** added cell broadcast and "smart flow control", but it is not widely used. [M] WIKI-SMPP. Spec: https://smpp.org/smppv50.pdf.
- Infobip supports only 3.4 ("versions 3.3 and 5.0 are not supported"). [M] Infobip, SMPP specification, https://www.infobip.com/docs/essentials/api-essentials/smpp-specification, accessed 2026-12-20.

### 2.2 Bind types

- **Transmitter:** submit only.
- **Receiver:** receive MO messages and DLRs.
- **Transceiver:** both on one session. A transceiver "supports the complete set of operations supported by a Transmitter ESME and a Receiver ESME", including receiving "an SMSC delivery receipt". [H] SMPP34 §2.2, p.14–15.

### 2.3 Core PDUs

- **`submit_sm` / `submit_sm_resp`:** send one message, then get back a message_id and a status. [H] SMPP34 §4.4, §2.5.1.
- **`deliver_sm` / `deliver_sm_resp`:** the SMSC pushes an MO message or a DLR to the ESME, and the ESME acknowledges it. [H] SMPP34 §2.6, §2.11.
- **`enquire_link`:** "a confidence-check of the communication path". Either side may send it, and the other must answer `enquire_link_resp`. [H] SMPP34 §4.11, p.105.
  - The spec sets **no interval**. Vendors choose their own:
    - Twilio: every 60 s when idle. [M] https://www.twilio.com/docs/smpp/key-concepts
    - Sinch: 60 s. [M] Sinch "SMPP" doc, https://developers.sinch.com/docs/sms/smppold, accessed 2026-12-20.
    - SMSPortal: recommends every 30 s, and requires at least one per 2 min. [M] SMSPortal.

### 2.4 Windowing (asynchronous submits)

- "An ESME may, if desired, send multiple requests to the SMSC, without synchronously waiting for the associated response PDUs." [H] SMPP34 §2.5.2, p.21.
- Responses "should" come back in order, but that is "not mandatory", so the ESME must match them by `sequence_number`. [H] SMPP34 §2.5.2.
- **Window size:** "The maximum number of outstanding (i.e. unacknowledged) SMPP operations … is not specified explicitly … However, as a guideline it is recommended that no more than 10 (ten) SMPP messages are outstanding at any time." [H] SMPP34 §2.5.2 note, p.22.
  - Sinch recommends a window of 10. [M] Sinch SMPP doc; [M] Sinch Support "Throughput", https://support.sinch.com/hc/en-us/articles/53315665367187-Throughput, 2026-07-09.

### 2.5 Throttling errors

These are `command_status` values, returned in `submit_sm_resp`. [H] SMPP34 §5.1.3, Table 5-2, p.112–113.
- `ESME_RMSGQFUL` = `0x00000014`, "Message Queue Full".
- `ESME_RTHROTTLED` = `0x00000058`, "Throttling error (ESME has exceeded allowed message limits)".
- The right response to both is to back off and resubmit. They are transient.
  - One SMSC vendor's implementation statement treats `ESME_RMSGQFUL` as a transient failure. It sends `ESME_RTHROTTLED` for throttled messages and `ESME_RMSGQFUL` when its "maxConcurrentTransactions" is exceeded. [M] Oracle, Convergent Charging Controller SMPP PICS (SMPP 5.0 numbering), https://docs.oracle.com/en/industries/communications/convergent-charging-controller/15.2/smpp-pics/compliance-statements-smpp-pdu-definitions-4.html, accessed 2026-12-20.

### 2.6 TLVs (optional parameters, new in 3.4)

- **`message_payload`** carries user data larger than 254 octets ("Up to 64K octets"). `short_message` is limited to 254 octets. [H] SMPP34 §3.2.3, §5.2.22.
- **`sar_msg_ref_num` / `sar_total_segments` / `sar_segment_seqnum`** carry concatenation info without a UDH. [H] SMPP34 §5.3.2.22–24.
- **`receipted_message_id`** and **`message_state`** are used in DLRs. [H] SMPP34 §2.11, §5.3.2.
- Vendors define their own TLVs in 0x1400–0x3FFF.
  - Example: Sinch's 0x1403 carries the destination MCC/MNC. [H] SMPP34 §5.3.1 (reserved vendor range); [M] Sinch SMPP doc.
- Unknown TLVs should be ignored. [M] WIKI-SMPP.

### 2.7 Data coding

- `0x00` = "SMSC Default Alphabet". `0x08` = "UCS2 (ISO/IEC-10646)". "There is no default setting for the data_coding parameter." [H] SMPP34 §5.2.19, p.126.
- `0x00` means whatever the SMSC's default is. That can be GSM-7, Latin-1, ASCII and so on. This is a known interoperability trap. [M] WIKI-SMPP.
- Vendors usually map `0` to GSM-7 and `8` to UCS-2 (UTF-16BE). [M] Sinch SMPP doc; [M] Infobip SMPP spec; [M] Twilio SMPP DLR doc.
- **GSM-7** (3GPP TS 23.038) is the 7-bit alphabet that every GSM handset must support. Characters from the extension table cost two septets each. [M] Wikipedia "GSM 03.38", https://en.wikipedia.org/wiki/GSM_03.38, accessed 2026-12-20.

### 2.8 Concatenation (long messages)

- **One SMS** carries 140 octets of user data. That is 160 GSM-7 characters (140×8/7) or 70 UCS-2 characters (140/2). [M] Wikipedia "GSM 03.40", https://en.wikipedia.org/wiki/GSM_03.40; [M] AWS "MPS limits", https://docs.aws.amazon.com/sms-voice/latest/userguide/sms-limitations-mps.html ("140-byte sections known as message parts"), accessed 2026-12-20.
- **A concatenated part** carries a User Data Header. With the common 6-octet UDH (IEI 0x00, 8-bit reference), 134 octets remain. That gives **153 GSM-7** or **67 UCS-2** characters per part. [M] Plivo, https://plivo.com/docs/messaging/concepts/encoding-and-concatenation; [M] Telnyx, https://developers.telnyx.com/docs/messaging/messages/message-encoding; both accessed 2026-12-20.
- **With a 16-bit reference** (IEI 0x08, 7-octet UDH), it drops to 152 / 66. [Derived] (140 − 7 = 133 octets → ⌊133×8/7⌋ = 152 septets; ⌊133/2⌋ = 66 UCS-2). This matches Twilio's US toll-free note ("152 GSM-7 and 66 UCS-2") and Exotel's "7-byte UDH". [M] Twilio glossary, https://www.twilio.com/docs/glossary/what-sms-character-limit; [M] Exotel, https://developer.exotel.com/docs/sms-support/long-sms.
- **In SMPP,** set esm_class bit 6 (`0x40`, UDHI) whenever `short_message` starts with a UDH. "If an ESME encodes GSM User Data Header information in the short message user data, it must set the UDHI flag." [H] SMPP34 §5.2.12, p.121–122.
  - The alternatives are SAR TLVs or `message_payload`. Support varies: Twilio accepts **only UDH** and recommends no more than 10 segments. [M] Twilio SMPP DLR doc.
- **One non-GSM character** (an emoji, curly quotes) switches the whole message to UCS-2. [M] Twilio glossary; Telnyx.
- **Throughput and billing count parts, not messages.** AWS measures throughput in "Message Parts per Second". A 481-character GSM message is 4 parts. [M] AWS MPS page.

### 2.9 registered_delivery (requesting DLRs)

From [H] SMPP34 §5.2.17, p.124:
- **Bits 1–0** control the SMSC delivery receipt:
  - `00` none (the default)
  - `01` receipt on success or failure
  - `10` receipt on failure only
  - `11` reserved
- **Bits 3–2** request SME acknowledgements.
- **The intermediate notification bit** is labelled "(bit 5)" in the heading, but the bit pattern shown is `x x x 1 x x x x`, which is bit 4 counting from 0, value `0x10`. It is SMSC-specific.
  - This is an inconsistency inside the spec. Libraries use `0x10`. [M] Inetlab API docs, https://docs.inetlab.com/smpp/v2/api/Inetlab.SMPP.Common.IntermediateNotification.html.
- Twilio documents `0x03` as "success only". That is a vendor extension, since the spec marks it reserved. [M] Twilio SMPP DLR doc.

---

## 3. Throughput in practice

### 3.1 What a provider grants per bind (published vendor figures)

| Provider | Per-bind / per-account figure | Confidence | Source |
|---|---|---|---|
| Twilio SMPP | Default **20 segments/s per bind**, **5 binds per system_id** (shown as defaults in an example credentials block). The actual limit is "customized to your account". | M | https://www.twilio.com/docs/smpp/initial-setup-and-connection ; https://www.twilio.com/docs/smpp/key-concepts (accessed 2026-12-20) |
| Sinch SMPP | Default **10 MT/s per bind**, **2 binds per account**, window 10. Can be raised; "operator capacity can restrict throughput". | M | https://developers.sinch.com/docs/sms/smppold (accessed 2026-12-20) |
| Infobip SMPP | Up to **4 sessions** by default. "There are no other throughput (TPS) limitations besides internet speed." | M (vendor claim) | https://www.infobip.com/docs/essentials/api-essentials/smpp-specification (accessed 2026-12-20) |
| AWS End User Messaging | Sender ID **10 MPS**. Long code outside US/CA **10 MPS**. Shared routes **20 MPS**. US short code **100 MPS**. | M | https://docs.aws.amazon.com/sms-voice/latest/userguide/sms-limitations-mps.html (accessed 2026-12-20) |
| Twilio (API) | Short code **100 MPS** per sender. Throughput is "per sender, per second". Market throughput limits apply per destination carrier. | M | https://www.twilio.com/docs/messaging/guides/market-throughput-overview (accessed 2026-12-20) |

**Indian operators (Jio, Airtel, Vi, BSNL)** publish **no** per-bind TPS that I could find.
- **Airtel, in writing to Relay (Dec 2026, private, not published):** SMS **500–600 TPS per connection, 1,000 max** for very high traffic; SMPP binds per account not limited, but **each bind needs Airtel's approval**; **no SMS sandbox**; RCS **200–300/s**, raised with Google's approval. Airtel IQ's RCS API document v1.8 sets the default at **40 TPS per customer id** with HTTP 429 above it. Whether "per connection" means one bind or the whole account is unconfirmed. [H for what Airtel said; terms and open questions in `documentation/airtel/throughput.md`]
- Indian reseller pages claim "up to 3,000" to "5,000 TPS per bind". [L] SpringEdge, https://www.springedge.com/smpp-sms-gateway-india; [L] onlinesmsservice.com/smpp-connectivity; both accessed 2026-12-20. These are unverified marketing claims, so **do not cite them as fact**.
- Airtel IQ publishes volume figures, not TPS:
  - "25,000 messages in one go"
  - 10 Bn+ enterprise messages/month
  - delivery "within 15 seconds"
  - [L] Airtel Business pages, https://www.airtel.in/b2b/sms-api and https://www.airtel.in/b2b/iq-gateway, accessed 2026-12-20.

### 3.2 Published scale claims from major providers (all vendor-reported)

| Provider | Claim | Confidence | Source |
|---|---|---|---|
| Gupshup | "Scalable upto 10,000 TPS for peak season campaigns". "120 Bn+ messages annually". "11M+ messages for a single brand in a day". No channel stated. | L | https://www.gupshup.ai/conversation-cloud/communicate (accessed 2026-12-20) |
| Route Mobile | **174.9 bn billable transactions FY26** (year to Mar-2026), "20+ data centers and 6 SMSCs". ~126 bn in FY24 and ~107 bn in FY23 (earnings call). No TPS published. | M (investor disclosures via secondary summaries; I did not read the annual report) | https://www.investywise.com/?p=81788 ; https://www.alphaspread.com/security/nse/route/earnings-calls/q4-2024 (accessed 2026-12-20) |
| Infobip | **628 bn interactions in 2025**, all channels. 800+ direct operator connections. No public SMS TPS. An S&P report gives "over 614 bn" (a different count). | M | https://www.infobip.com/news/infobips-20-year-analysis-of-3.8-trillion-messages (Mar-2026); https://cdn-web.infobip.com/uploads/2026/08/infobip-research-reprint-infobip-aug.pdf (Aug-2026) |
| Infobip (API) | Token-bucket rate limits per endpoint. The example given is illustrative only. | M | https://www.infobip.com/docs/developer-resources/api-fundamentals/rate-limits-and-throttling (accessed 2026-12-20) |
| Kaleyra (Tata Communications) | "1600+" service-provider relationships, 99.9% (hero) and 99.99% (feature list) uptime, API response ≤5 ms. **No TPS.** The CleverTap integration guidance caps at 50,000 messages per 5 min (≈167/s [Derived]). | L | https://www.tatacommunications.com/kaleyra/cpaas/sms-platform ; https://kaleyra.freshdesk.com/support/solutions/articles/3000110657 (accessed 2026-12-20) |
| MSG91 | **No official TPS found.** Its SMS page says failed messages are retried on another route "within a fraction of a second". | L | msg91.com (accessed 2026-12-20) |
| Sinch (REST) | Rate limit per service plan. A batch of 10 recipients counts as 10. No number published. The standalone SMS REST API reached end of sale on 15 Apr 2026. | M | https://developers.sinch.com/docs/sms/resources/message-info/rate-limits (accessed 2026-12-20) |
| Twilio | No India-specific MPS published. Domestic India routes need DLT. The international route needs no DLT, but the sender ID is replaced with a random short number. | M | https://www.twilio.com/en-us/guidelines/in/sms (accessed 2026-12-20) |

**Teaching point** [Derived]: competitors advertise *aggregate* platform capacity (billions per year, "10K TPS" peaks). They do not advertise per-operator bind limits, because those are set in each operator contract. Relay should present the same split: platform capacity versus route capacity.

### 3.3 What actually limits throughput (the chain; the slowest link wins)

1. **The operator's TPS grant per bind, and the number of binds.** These are contractual. See §3.1.
   - Sinch: "throughput is limited by account service or by bind". [M] Sinch Support "Throughput".
2. **Window × latency.**
   - A bind with window W and round-trip time R (from `submit_sm` to `submit_sm_resp`) cannot exceed **W ÷ R submits per second**.
   - Example: W = 10 and R = 50 ms gives at most 200/s. W = 10 and R = 200 ms gives at most 50/s. [Derived; the window guideline of 10 comes from SMPP34 §2.5.2.]
   - Sinch suggests raising throughput by allowing "up to 10 pending operations" and "using two separate BINDs". [M] Sinch Support "Throughput".
3. **Segments.** A 3-part message uses 3 units of a per-second limit. [M] AWS MPS page; Twilio counts "segments per second per bind". [M] Twilio setup page.
4. **Operator-side throttling** shows up as `ESME_RTHROTTLED` or `ESME_RMSGQFUL`. The client must back off. [H] SMPP34 Table 5-2.
5. **DLT scrubbing.** Every Indian commercial message is checked against the PE, header and template, and against the telemarketer chain since Dec 2024. Rejections happen at the operator. No latency figure is published. [H] TRAI advice page; [H] TRAI Direction 28-Oct-2024.
6. **Handset delivery.** This is store and forward. An absent handset waits until the validity period ends. Throughput into the SMSC is not throughput to handsets. [M] Wikipedia SMS realisation; [H] SMPP34 §5.2.16.
7. **Your own pipeline:** API rate limit, queueing, and DLR ingestion. Meta tells WhatsApp senders to size webhooks for 3× the outbound rate plus 1× the inbound rate. The same logic holds for DLR receivers. [H] META-TPUT.

### 3.4 How providers scale

All points below are [Derived] from the sources above unless a source is given.
- **More binds.** Run multiple binds per operator and spread across operators. Twilio defaults to 5 binds per system_id; Sinch defaults to 2.
- **Route by destination operator.** Use MCC/MNC or MNP data. Twilio's "Market Throughput" sets limits "by destination MCC and MNC". [M] Twilio market throughput page.
- **Several SMSCs and data centres.** Route Mobile states "6 SMSCs" and "20+ data centers". [M]
- **Pace sends to stay under each route's TPS.** Queue the rest rather than reject it.
  - Infobip's toll-free docs: excess messages "are queued in order rather than rejected". [M] https://www.infobip.com/docs/usa-sender-registration/toll-free/toll-free-throughput-reference.
  - Infobip's bulk API can "limit the send speed". [M] Infobip Send SMS API.

### 3.5 How bulk reaches the platform (customer-facing entry points)

- **HTTP API, single or batch.**
  - Infobip: one request can carry many destinations under a `bulkId`, scheduled with `sendAt`, reschedulable up to 180 days out, and pausable or cancellable. [M] https://infobip.com/docs/api/channels/sms/outbound-sms/send-sms-message ; Infobip Go SDK scheduling blog, accessed 2026-12-20.
  - Sinch counts each recipient in a batch against the rate limit. [M]
- **Scheduled sends.** Twilio `ScheduleType=fixed` plus `SendAt`, between 15 minutes and 35 days ahead. A Messaging Service is required. Opt-outs do not cancel scheduled messages. [M] https://twilio.com/docs/messaging/features/message-scheduling, accessed 2026-12-20.
- **CSV / Excel upload in a dashboard campaign.** MSG91: "Create an Excel Sheet with the first row reserved for the heading … save the file in CSV format". Campaigns take CSV custom fields and a schedule. [M] https://msg91.com/help/MSG91/how-to-send-sms-using-an-excel-file-from-the-send-sms-option ; https://msg91.com/help/campaign/campaign-features. Gupshup has a "Bulk Upload" doc. [M] https://docs.gupshup.io/docs/bulk-upload.
- **SMPP access for resellers and high-volume senders.** Twilio, Sinch and Infobip all expose an SMPP server to customers (see §3.1). Infobip, for example, allows 4 sessions with TX, RX or TRX. [M]

---

## 4. RCS and WhatsApp: delivery paths and rate limits

### 4.1 RCS for Business (formerly RBM; renamed late 2025)

- **Path:**
  - The agent calls Google's RBM API (`POST https://REGION-rcsbusinessmessaging.googleapis.com/v1/phones/{PHONE}/agentMessages?messageId=…&agentId=…`).
  - Google's platform delivers to the device over the carrier's RCS service.
  - Replies and events come back to the agent's webhook (Pub/Sub, which is "at least once", so dedupe by messageId).
  - Agents live in one of three regions (NA, EU, APAC).
  - Users can't start a conversation; the agent must start it.
  - [H] G-SEND; [H] G-HOW; [H] G-BP.
- **Capability:** a 404 NOT_FOUND means the device or network can't take RCS, or the agent isn't launched on that carrier. The caller should then use a fallback channel. [H] G-SEND.
- **Offline users:** the message is accepted (200 OK) and retried for 30 days. You can set a TTL or `expireTime` from 6 seconds to 15 days. Suggested minimums are 15 s for OTP and 60 s for transactional and promotional. [H] G-SEND.
  - "Revocation only stops future delivery attempts." Revoke before you fall back. On `TTL_EXPIRATION_REVOKED`, treat the message as undelivered. [H] G-SEND.
  - "Fallback isn't billed if the RCS message wasn't delivered." [H] G-SEND.
- **Statuses:** `DELIVERED` webhook events, plus postback and reply events. [H] G-SEND.
- **Sizes:** text up to 3,072 characters. A Basic Message is up to 160 characters. Media up to 100 MiB. A request must be under 250 KiB. [H] G-SEND.
- **Rate limits:**
  - Google documents **no numeric QPS**.
  - It lists "503 UNAVAILABLE" and "QPS limits" as retryable. Retry with exponential backoff using the same messageId. A `409 ALREADY_EXISTS` on retry means the message already succeeded, so don't fall back. [H] G-BP; [H] G-SEND.
  - Third-party per-tier QPS figures exist but cite nothing. [L] nxccontrols blog. Excluded.
- **India-specific traffic limits** (promotional agents, rolling 28 days):
  - High reputation: 8 initial messages per user, reach 300 million users
  - Medium: 4, 25 million
  - Low: 2, 1 million
  - New agents start Low. Business-initiated messages only 7 AM–10 PM. Multi-use agents are not available in India. Replies to user-initiated messages are exempt.
  - [H] G-USECASE. Google's release notes say these limits took effect 7 Jan 2026. [M] search excerpt of https://developers.google.com/business-communications/rcs-business-messaging/guides/release-notes.
- **GSMA spec:** RCS Universal Profile RCC.71 (v4.x) defines the Network Fallback Support Capability and chatbot features. [M] https://www.gsma.com/solutions-and-impact/technologies/networks/wp-content/uploads/2012/10/RCC.71-v4.1.pdf, table of contents only.
- **Indian operator RCS (Jio, Airtel, Vi) APIs:** I found no public throughput figures.

### 4.2 WhatsApp Business Platform (Cloud API)

- **Path:** the business calls the Cloud API, WhatsApp servers deliver to the app, and statuses (`sent`, `delivered`, `read`, `failed`) arrive by webhook.
  - Meta holds messages for offline users for **30 days**.
  - `read` may arrive without `delivered`.
  - A message can get both delivered and failed events.
  - [M] summary of Meta status webhook reference, https://developers.facebook.com/documentation/business-messaging/whatsapp/webhooks/reference/messages/status, accessed 2026-12-20. Read via search excerpt; confirm wording.
- **Throughput (per business phone number):**
  - **80 mps by default.** **Up to 1,000 mps** by automatic upgrade.
  - The limit counts inbound and outbound messages of all types.
  - Coexistence numbers (Business app plus Cloud API) are fixed at **20 mps**.
  - Exceeding the limit returns error **130429**.
  - The upgrade needs all three: unlimited messaging limit, 100K+ unique users messaged outside the service window in 24 h, and quality Medium or above. During the upgrade the number is unusable for about 1 minute (error 131057).
  - [H] META-TPUT.
- **Messaging limits** (unique users per moving 24 h for business-initiated sends outside the service window):
  - Tiers: **250 → 2,000 → 10,000 → 100,000 → Unlimited**.
  - Set **per business portfolio**, shared by all its numbers.
  - To reach 2,000: verify the business, or send 2,000 delivered messages outside the window within 30 days.
  - [H] META-LIMITS.
- **Pair rate limit:** error **131056**, "Too many messages sent from the sender phone number to the same recipient phone number in a short period of time". [H] META-ERR.
  - Meta publishes **no number** for it. "1 message per 6 s" is a third-party estimate. [L] WATI blog. Not cited as fact.
- **24-hour customer service window:** free-form messages are allowed only within 24 h of the user's last message; after that, only approved templates. [M] Meta "send messages" doc, search excerpt, https://developers.facebook.com/documentation/business-messaging/whatsapp/messages/send-messages.
- **Webhook capacity:** plan for 3× outbound plus 1× inbound. Median latency ≤250 ms, under 1% of requests over 1 s. Meta retries for up to 7 days. [H] META-TPUT.
- **Note:** in Relay itself, the WhatsApp and Email providers are fakes today (repo CLAUDE.md). The course should present these as platform limits Relay will face, not as built features.

---

## 5. Unknown / conflicting

1. **Indian operator per-bind TPS (Jio, Airtel, Vi, BSNL):** not published.
   - Reseller claims of 3,000–5,000 TPS per bind are unverified marketing [L].
   - Treat route TPS as a per-contract configuration value.
2. **DLT scrubbing latency:** no official figure. Vendor latency claims conflict:
   - "2–6 s"
   - "1.2 s Jio / 1.4 s Airtel / 1.7 s Vi"
   - "direct <2 s vs aggregator 8–25 s"
   - All [L], none with a method stated.
3. **MNP lookup for Indian A2P:** I found no primary document saying whether the aggregator or the operator resolves ported numbers, or which database is used. DoT LRN allocation exists. The operational practice is unknown.
4. **Promotional / Service-Explicit time windows in India:** conflicting.
   - Secondary sources say Service Explicit messages are limited to 10 AM–9 PM from late Oct 2025 (one says 28 Oct, another 30 Oct).
   - A vendor says Service Explicit templates migrate to Promotional from 10 Mar 2026.
   - I could not open the TRAI primary documents (PR 11/2025 fetch timed out).
   - Check before the course states any hours.
5. **TRAI Feb-2025 TCCCPR amendment details** (header suffixes -P/-S/-T/-G, mandatory opt-out): only secondary sources (fonearena, Message Central, which looks unreliable). Not verified.
6. **The intermediate-notification bit in registered_delivery:** the SMPP 3.4 text labels it "bit 5", but its bit pattern is bit 4 (0x10). smpp.org's DLR page also says "bit 4" for registered_delivery and "bit 5" for esm_class. Use `0x10`.
7. **`ACCEPTD` meaning:** the spec says "manually read on behalf of the subscriber by customer service". Twilio uses it for "accepted by the SMSC". Map it per supplier.
8. **Twilio's SMPP `data_coding`:** its table lists 0, 1, 3 and 8, yet the same page says other values "will be rejected". This is an internal inconsistency in the vendor doc.
9. **Gupshup's 10K TPS, Infobip's 628 bn, Route Mobile's 174.9 bn:** self-reported. Gupshup's figure has no channel attached. Route Mobile's figures came via secondary summaries of investor material, not the annual report.
10. **Google RBM numeric QPS:** not published by Google. Third-party per-tier figures are uncited.
11. **WhatsApp pair rate number:** not published by Meta. The "1 per 6 s" figure is community-sourced.
12. **Infobip bulkId:** one Infobip table says it is "Not customizable" in SMS API v3. Other docs show custom values. Unresolved.
13. **Validity-period defaults:** they vary (24 h SMSPortal, 48 h Sinch and Tyntec, "48–72 h most networks" per seven.io). There is no single industry default.
14. **3GPP TS 23.040 / 29.002 primary text:** not read directly (fetch failures). The store-and-forward, HLR and AlertSC description rests on Wikipedia and secondary pages [M].
15. **Twilio message-queue duration** (the oft-quoted "4 hours"): the support article returned 403. Not verified, not used.
