# Airtel throughput: what TPS, TRX and the window mean, and what Relay does with them

Written 20 Dec 2026, checked against `main` at `793bff9`; the live server ran
`2c4ddcb` (same send path) later that day. Sources: Airtel's written answers (quoted in
full below), Airtel IQ's RCS API document v1.8 (`source/Airtel IQ - RCS API
Documentation.docx`, section "Rate Limits & Throughput (TPS)"), Airtel's SMS error
sheet (`source/Airtel SMS Error Code Sheet Updated.xlsx`) and the SMPP v3.4
specification.

## Short answer

- **Every number Airtel quoted is per second, not per batch.** SMPP has no batches:
  each message part goes to the operator as its own `submit_sm`, and the RCS API
  takes one phone number per request.
- **TPS = transactions per second.** For SMS one transaction is one `submit_sm`
  = **one segment to one number**. A 2-part message uses 2. For RCS one
  transaction is one API request = **one message to one number**.
- **TRX is not a speed.** It is a *bind type*: a **transceiver** session that sends
  messages and receives delivery receipts over one connection. TX (transmitter)
  only sends, RX (receiver) only receives.
- **The window is not a batch either.** It is how many `submit_sm` may wait for
  Airtel's answer at once. It caps a bind at window ÷ round-trip time.
- **Airtel SMS: 500–600 TPS per connection, 1,000 for very high traffic.** At 500
  TPS a single-part campaign of 5,00,000 takes 1,000 s, about 17 minutes; a
  2-part one about 33 minutes (our arithmetic).
- **Airtel RCS: 200–300 messages a second, raised with Google's approval.** The
  API document's default is lower: **40 TPS per customer id**, and anything over
  the limit gets HTTP 429.

## What Airtel told us

Airtel's answers to our questions, as received (Dec 2026):

| Question | Airtel's answer |
|---|---|
| Sandbox or test environment to check real throughput before going live? | **RCS:** the RCS API document. **SMS: no.** |
| Maximum speed (TPS, messages per second) per connection? | **RCS:** 200–300/sec (can be increased based on approval from Google). **SMS:** 500–600, 1,000 max limit for very high traffic. |
| SMPP binds per account? | No limit as such, but approval is required while creating each bind. |
| Full list of error codes | Attached: `source/Airtel SMS Error Code Sheet Updated.xlsx` (see `sms-error-codes.md`). |
| Full list of delivery status codes | **Not sent yet.** |
| API/SMPP documentation with response formats | RCS API document attached. **No SMPP document sent.** |

## The words, one by one

| Term | What it counts | Per second or per batch? |
|---|---|---|
| **TPS** (transactions per second) | SMS: `submit_sm` PDUs, i.e. message **segments**. RCS: API requests, one number each. | Per second. |
| **MPS** (messages per second) | Some vendors use it for whole messages. Airtel's answer says "TPS, messages per second", so ask whether a long SMS counts once or once per part (the industry norm is per part). | Per second. |
| **Bind** | One SMPP session (one TCP connection, logged in with a system id). | — |
| **TX / RX / TRX** | Bind type: transmitter sends only, receiver takes receipts only, transceiver does both on one session. | — |
| **Window** | `submit_sm` sent and not yet answered by `submit_sm_resp`. | In flight at one moment, not a batch. |
| **Segment** | One part of a long SMS: 160 GSM-7 characters alone or 153 in a multi-part message; 70 / 67 for Unicode (Hindi and other scripts). | — |
| **Throttling** | Airtel refusing a `submit_sm` because the bind is over its TPS: `0x58` `ESME_RTHROTTLED` (sheet: SKV_THROTTLE_ERROR, ABMS 88). | — |

### Per second vs per batch, with numbers

- **SMS at 500 TPS per connection:** 500 single-part messages a second, or 250
  two-part ones, or about 167 three-part ones. Per minute: 30,000 segments; per
  hour: 18 lakh segments (our arithmetic).
- **Campaign of 5,00,000** single-part messages: 1,000 s ≈ 16.7 minutes on one
  connection at 500 TPS; ≈ 8.3 minutes at 1,000 TPS or on two connections if the
  limit is per bind (see open question 1).
- **RCS at 40 TPS** (the document's default): 5,00,000 messages take 12,500 s, about
  3.5 hours. At 250 a second: 2,000 s, about 33 minutes.
- **The only "batch" in Airtel's documents is not a send:** the bulk RCS capability
  check takes 500–10,000 numbers in one request. How Airtel counts that request
  against TPS is not documented.
- **Relay's own batches are internal:** campaign pages of 500 and the API
  coalescer's batches of up to 1,000 are split back into single `submit_sm`s (SMS)
  or single requests (RCS) before they reach Airtel.

## The window decides whether a bind can reach its TPS

A bind can carry at most **window ÷ round-trip time**. Relay's default window is 10
(the SMPP v3.4 recommendation), which allows:

| Airtel answers in | Window 10 allows | Window needed for 500 TPS | for 1,000 TPS |
|---|---|---|---|
| 30 ms | ≈333/s | 15 | 30 |
| 50 ms | 200/s | 25 | 50 |
| 100 ms | 100/s | 50 | 100 |
| 200 ms | 50/s | 100 | 200 |

So **an Airtel bind left at the default window of 10 cannot reach 500 TPS** unless
Airtel answers in under 20 ms. Set the window Airtel allows (open question 3) and
measure the real round trip on the first live bind.

## How Relay applies these limits today (`main` at `793bff9`)

### SMS over SMPP

- **One `connections` row is one bind.** `max_tps` is required and is **per bind,
  never global** (`db/migrations/00039_operator_connections.sql`); the window
  defaults to 10 (`window_size`). The API refuses `maxTps <= 0` but sets no
  maximum, and never checks `windowSize` beyond the database's `> 0`
  (`internal/api/connections.go::Server.CreateConnection`).
- **Several binds per Airtel account are supported**: rows are unique by carrier,
  environment, host, system id and label (`db/migrations/00092_sessions_per_account.sql`).
- **The rate:** each bind runs a ticker, one permission every
  `max(1 ms, 1 s ÷ max_tps)` (500 TPS → every 2 ms). Unused permissions are not
  saved, so a quiet bind never bursts above its TPS
  (`internal/connector/smpp.go::tokenInterval`, `SMPPBind.issueTokens`).
  `docs/project/ARCHITECTURE.md` used to call this a token bucket; it stores no tokens.
- **Every segment takes one permission and one window slot**
  (`SMPPBind.submitOne`, `SMPPBind.exchange`), so Relay counts the way Airtel does
  if Airtel counts parts.
- **OTPs first:** a waiting priority message takes the next permission; bulk still
  gets at least 1 in 5 (`bulkFloor = 5`), and bulk may use all but one window slot.
- **Bind type:** transmitter, receiver or transceiver; empty means **transceiver
  (TRX)**. Receivers never carry sends (`SMPPRouter.Sync`). Receipts arriving on a
  TRX take no permission: Relay limits only `submit_sm`.
- **Spreading:** `SMPPRouter.Submit` deals an Airtel route's messages across its
  sending binds in turn, one atomic counter, and since `d0828a9` submits to all
  binds at once. The turn is **not weighted by TPS**: a 500 TPS bind and a 1,000
  TPS bind get equal shares, so the faster one idles. Give every bind of one
  account the same `max_tps`.
- **Throttled (`0x58`) or queue full (`0x14`):** that message alone waits 250 ms,
  doubling to 4 s, for 6 retries (about 11.75 s), each retry taking a new permission
  and slot (`SMPPBind.exchangeThrottled`). The bind's rate is **not** lowered. After
  the last retry the message is carrier-rejected and refunded
  (`internal/sending/service.go::outcomeOf`). Airtel's receipt error 88 maps to
  `route_throttled` and is not retried (`db/migrations/00094_airtel_failure_codes.sql`).
- **No SMS sandbox at Airtel** means the first speed test is on the live route,
  with real money and DLT scrubbing. Start a new bind at a low `max_tps`, check
  throttle codes and receipt latency, then raise it.

### RCS over the Airtel IQ API (updated 21 Dec 2026, production `b597a22`)

- **A rate limiter per account** at its contracted TPS: `max_tps` on the `rcs_connections` row, with
  burst settings (`db/migrations/00104_rcs_connection_rate.sql`). Unset, Airtel defaults to **40**,
  the document's figure (`internal/connector/rcs_limiter.go::DefaultRCSRate`). Set it to what Airtel
  grants for our customer id (200–300 quoted by email).
- **In flight per account**, shared by every campaign, OTP first: TPS × measured round trip × 1.5,
  between 4 and 2,048 (`internal/connector/rcs_slots.go::inFlightFor`).
- **A 429 is retried, not refunded:** 250 ms doubling to 30 s, or Airtel's Retry-After (at most 5
  min); inline for 5 s, then a retry queue until 6 h after the message was created
  (`internal/connector/rcs_account.go`). A send whose reply is lost is not refunded at once, but its
  webhook cannot settle it today, so it is refunded after ~48 h even if delivered (a known gap).
- **Several accounts per carrier:** each account lists the agents it serves, and accounts sharing an
  agent split it by TPS (`internal/connector/rcs_router.go::RCSRouter`,
  `db/migrations/00105_rcs_connections_per_carrier.sql`). Airtel's limit is per customer id, so more
  customer ids add speed.
- **Paced runs held the cap** on a Hostinger-sized test copy (21 Dec 2026): a 40 TPS cap ran at 39 a
  second and never went over; a 300 TPS cap averaged 299, with one second at 304. With no burst set the
  limiter refills at TPS − 1 by design (`documentation/throughput-study/architecture-and-tests.md` §3).
- **An Airtel agent belongs to one customer id**, so more Airtel speed means a higher grant or more
  agents, not more accounts for the same agent.

### Live

Parallel submission across binds (`d0828a9`) is live: on 20 Dec 2026 `/healthz`
reported commit `2c4ddcb`. Before `d0828a9` a page went to an operator's binds one
after another.

## Settings for the first Airtel SMS bind

| Setting | Value | Why |
|---|---|---|
| Bind type | transceiver | Sends and receipts on one approved session. |
| `max_tps` | what Airtel approves for that bind; start at 50–100 for the first test | No sandbox; throttling refunds messages. |
| `window_size` | what Airtel allows, at least `max_tps × round trip` | The default 10 caps a bind near 333/s at 30 ms. |
| Binds | one per approved Airtel bind, same `max_tps` each | The round robin is not weighted. |
| `enquire_link_seconds` | 30 (default) unless Airtel asks otherwise | Keeps the session alive. |

Then send a few hundred messages, read `submit_sm_resp` latency and any `0x58`/88,
and raise `max_tps` and the window step by step.

## Questions to send Airtel

1. **Is 500–600 TPS per bind (SMPP session) or per account (system id) across all
   binds?** Relay applies `max_tps` per bind; if Airtel means the account, the
   binds' `max_tps` must add up to it.
2. **Does a multi-part SMS count once per part?**
3. **What window size (outstanding `submit_sm`) do you allow per bind?**
4. **TRX or separate TX/RX binds?** Do `deliver_sm` receipts on a TRX count against TPS?
5. **What is the process and lead time to approve each bind and to move to 1,000 TPS?**
6. **The delivery status codes:** the `stat:` values and `err:` codes in `deliver_sm`,
   with meanings. Only the error sheet was sent.
7. **The SMPP interface document:** host, ports, TLS, `system_type`, DLT TLV tags
   and receipt format. Only the RCS document was sent.
8. **RCS:** is our customer id at 40 TPS (the document's default) or at 200–300
   already? How does the bulk capability check (500–10,000 numbers) count against TPS?
