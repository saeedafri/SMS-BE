# Operator capacity: what each figure means, what we can send, what to ask for

20 Dec 2026. Airtel figures are **Airtel's written reply to Relay (20 Dec 2026)**. Relay figures are **measured** on
the local copy of production (2 vCPU / 8 GB, branch `integration/hardening`). Other operators: §6 (from their
documents, `carrier-apis.md`). Calculations are labelled (calc) and assumptions (assumed).

## 1. The words

| Term | Plain meaning |
|---|---|
| **SMPP bind / connection / session** | One logged-in TCP connection from Relay to the operator's SMSC. Operators grant binds per account; Airtel: "no limit, approval needed for each bind". |
| **TX / RX / TRX** | Bind types. **TX (transmitter)** only sends (`submit_sm`). **RX (receiver)** only receives (delivery reports `deliver_sm`, replies). **TRX (transceiver)** does both on one connection. Relay uses TRX. A "TRX bind" is one connection that sends and receives. |
| **TPS** | *Transactions per second*: how many `submit_sm` requests one bind may send per second. **Each SMS segment is one `submit_sm`**, so a 3-part message uses 3 TPS. Above it the operator answers `0x58 ESME_RTHROTTLED` (Relay waits and retries). |
| **MPS** | Messages per second (whole messages). MPS = TPS ÷ segments per message. |
| **Window** | How many `submit_sm` may be outstanding (sent, not yet answered) on one bind. With response time *t*, one bind can carry at most **window ÷ t** per second (Relay: 100 ÷ 0.030 s ≈ 3,333/s). |
| **Account TPS** | Some operators also cap the total across all binds of an account. *To confirm with Airtel.* |
| **DLR** | Delivery report: the operator's `deliver_sm` saying delivered / failed. One per message (per segment for some operators). RCS: webhooks (delivered, read). |
| **RCS "msg/sec per connection"** | HTTPS API calls (one per recipient) accepted per second for one RCS connection/agent. |

## 2. Airtel's figure vs ours — both are right, they measure different things

| Figure | What it counts | Value |
|---|---|---|
| Airtel SMS | `submit_sm` per second **per bind** | 500–600 TPS; up to **1,000** for very high traffic |
| Airtel RCS | API sends per second **per connection** | 200–300/s; more with Google approval |
| Airtel RCS API document | sends per second **per customer id (default)** | 40 TPS — *conflicts with the reply; ask which applies (§5)* |
| Relay, one 2-vCPU server (measured) | messages/s across **all** binds together | 22,280 msg/s (10 campaigns), 14,580 (1 campaign) |
| Relay, one bind (calc) | window ÷ response time | ≈3,333/s at 30 ms — Relay can fill a 1,000 TPS bind 3× over |

**Conclusion: our application is not the limit; the operator's TPS per bind × the number of binds is.** Each Airtel bind
carries at most 500–1,000/s whatever Relay does, so throughput comes from **more binds** (and more operators).

## 3. Targets in messages per second

| Per day | Average | Busy hour (≈3×) |
|---|---|---|
| 100 crore | 11,574 msg/s | 34,722 msg/s |
| 500 crore | 57,870 msg/s | 173,611 msg/s |

## 4. How many Airtel binds / connections (calc; if ALL traffic went through Airtel)

Assumed: 1.2 SMS segments per message on average (Hindi/long texts are multi-part; measure ours) and 25% headroom
for retries and throttling. Required TPS = msg/s × 1.2 × 1.25.

**SMS**

| | Required TPS | Binds at 500 TPS | Binds at 1,000 TPS |
|---|---|---|---|
| 100 crore — average | 17,361 | 35 | 18 |
| 100 crore — busy hour | 52,083 | **105** | **53** |
| 500 crore — average | 86,806 | 174 | 87 |
| 500 crore — busy hour | 260,417 | **521** | **261** |

**RCS** (one API call per recipient, no segments; 25% headroom)

| | Required msg/s | Connections at 200/s | at 300/s |
|---|---|---|---|
| 100 crore — average | 14,468 | 73 | 49 |
| 100 crore — busy hour | 43,403 | 218 | 145 |
| 500 crore — average | 72,338 | 362 | 242 |
| 500 crore — busy hour | 217,014 | 1,086 | 724 |

In practice traffic is split across Airtel, Jio, Vi, VIDEOCON/BSNL by where it is routed; §6 gives each operator's limits and
the split.

**Relay's side for the same load (calc from measured 22,280 msg/s per 2-vCPU server, ~77 µs CPU/msg):** 100 crore busy
hour ≈ 2 servers at 100% (3 at 70%); 500 crore busy hour ≈ 8–12 servers of 2 vCPU, or fewer larger ones
(`capacity-500-crore.md`). One Relay process holds hundreds of binds (each bind is a few goroutines), so hundreds of
binds is not a problem on our side.

## 5. What to ask Airtel (follow-up)

1. **Is the 500–600 (1,000) TPS counted per `submit_sm` (segment) or per message?** Per bind or per account?
2. **Is there an account-level TPS cap** across all binds? How many binds can one account / one IP / one system_id hold?
3. **Window size** allowed per bind; recommended `enquire_link` interval; bind type (TRX, or separate TX + RX)?
4. **RCS**: is 200–300/s per agent (bot), per customer id, or per account? How does it relate to the document's *40 TPS
   per customer id default*? What does Google need to approve an increase, and up to what?
5. **Delivery status codes list** (not sent yet) and the **SMPP response format** (`submit_sm_resp` message id format;
   DLR text format and date resolution).
6. Peak capacity on Airtel's side for the 10:00–21:00 promotional window; separate limits for promotional vs
   transactional/OTP; DLR delivery rate (DLRs per second back to us).
7. SMS test/UAT bind for throughput testing (they say no sandbox — ask for a capped UAT bind on production).
8. Approval lead time per new bind, and the process to go from 500 → 1,000 TPS.

## 6. All operators, SMS and RCS (from their documents; details and page citations in `carrier-apis.md`)

Split of 500 crore/day by operator uses approximate subscriber shares (Jio 41%, Airtel 34%, Vi 17%, BSNL/MTNL 8% —
**unverified, recalled figures; confirm with TRAI's latest subscription report**), busy hour 3×, 25% headroom, SMS at
1.3 segments/message (assumed).

| Operator · channel | Documented / claimed | Needed at the 500-crore busy hour | Ask for |
|---|---|---|---|
| Airtel SMS | 500–600 TPS per bind, 1,000 max (reply) | 95,920 TPS: 192 binds at 500 or 96 at 1,000 | account cap, window, DLR rules, status codes |
| Airtel RCS | 40 per customer id default (doc p.6); 200–300 provisioned (reply) | 73,785/s: 246 connections at 300 | per what (customer id / sub-account / agent), do ids add up, Google ceiling |
| Jio SMS | no SMPP document in the repo | 115,668 TPS: 116 binds at 1,000 | full SMPP profile (TPS/bind, binds, window) |
| Jio RCS | ≥ 200 TPS per account default (onboarding §3.3) | 88,976/s: 445 accounts at 200 | a raised per-account TPS |
| Vi SMS | no document | 47,960 TPS: 96 binds at 500 | full SMPP profile |
| Vi RCS | account TPS with +20% bursts per 30 s; value not published | 36,892/s | Group 1/2 values, curfew hours |
| VIDEOCON SMS | no TPS figure; "up to 10 sessions" in our migration | its share | TPS per session, window, meaning of `0x809` |
| BSNL/MTNL SMS | no documents; no RCS | 22,569 TPS: 46 binds at 500 | — |
| TrustSignal RCS | nothing documented in the repo | up to 217,014/s if it carried all RCS | TPS, bulk size, how fast their queue delivers |

Totals: **SMS ≈282,000 `submit_sm`/s (≈565 binds at 500 TPS) for 500 crore; ≈56,000/s (≈113 binds) for 100 crore.
RCS ≈217,000 requests/s for 500 crore; ≈43,000/s for 100 crore.**

**What binds before TPS for RCS (Google's rules, JBM onboarding PDF p.7–8):** promotional RCS only 07:00–22:00; 2, 4 or 8
promotional messages per user per agent per 28 days by reputation; each agent reaches 1 M (new), 25 M or 300 M distinct
users per 28 days. 500 crore/day of *promotional* RCS needs ≥ ~59 top-tier agents at their caps; transactional and OTP
RCS are exempt. No carrier documents a bulk RCS **send** (one recipient per request everywhere; bulk exists only for
capability checks).

## 7. What Relay must fix to use that capacity (ranked, from `carrier-apis.md`)

1. RCS: retry HTTP 429 instead of failing and refunding the message (`internal/sending/service.go` ~679–701).
2. RCS: a rate limiter per carrier account at the contracted TPS (today 16 requests in flight per campaign, no account limit).
3. RCS: several accounts per carrier (today one per carrier: `internal/connector/rcs_router.go` ~22–25).
4. RCS webhooks off the synchronous ClickHouse lookup and out of nginx's 30 requests/s per-IP limit.
5. SMS: raise each bind's window (schema default 10 caps a bind at ~100/s at 100 ms) to what the operator allows.
6. Airtel code 9020 MSG_QUEUE_FULL treated as final today; make it retryable if Airtel confirms.
7. TrustSignal bulk send once they document it.

**Security:** `docs/RCS Messagin.._260913010618.pdf` (public on GitHub since 9 Oct 2026) contains a Jio client_id and
client_secret in plain text — rotate them with Jio; removing the file from history is the owner's decision.
