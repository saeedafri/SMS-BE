# Airtel RCS launch readiness, 21 Dec 2026

The target is 10 crore RCS messages through Airtel IQ on 1 January, sent by Relay. This page records what is built and
configured, and what is still missing. It was checked against the code at `8c2d2af` and, read-only, against
production's database and request log on 21 Dec. Page numbers refer to Airtel's RCS API document
(`source/Airtel IQ - RCS API Documentation.docx`, v2.1, 79 pages; `docs/Airtel IQ - RCS API Documentation (1).pdf` is the older v1.8).
Secrets and production row IDs are left out on purpose: this repository is public.

**Short answer.** Relay can send Airtel RCS text templates today, but nothing comes back. Airtel's webhook has never
been registered, so no delivery report, template approval or reply has ever reached us. The connection also runs at
Airtel's default of 40 TPS. At that speed one customer ID needs 29 days for 10 crore.

## What is built against Airtel's API

| Airtel API (doc page) | In Relay | Where |
|---|---|---|
| Basic auth (p.5) | yes | `internal/connector/rcs_airtel.go` `AirtelRCS.call` |
| HMAC auth, AES payload encryption (p.5) | no (both optional) | — |
| Text template create (p.10-23) | yes | `AirtelRCS.RegisterTemplate`; API `POST /v1/templates/{id}/carrier-registration` |
| Media, card and carousel templates; template edit; media upload; typing indicator; session messages | no | Cards can be built in Airtel's portal and their code attached in Relay |
| Template status fetch (p.35) | written, **never called** | `AirtelRCS.TemplateStatus`. Approval reaches Relay only by webhook |
| Template send with variables and TTL (p.29) | yes | `AirtelRCS.Submit` |
| Capability check, single and bulk (p.44-45) | yes | `AirtelRCS.Capability`, `AirtelRCS.Reachable` (bulk from 500 numbers) |
| Webhooks: delivered, read, TTL revoke, internal error, inbound reply, template approved/rejected, billing-category update (p.53-65) | parsed, **never received live** | `internal/connector/rcs_webhook.go` `ParseAirtelWebhook`; route `/v1/carrier-webhooks/rcs/{vendor}/{token}` |
| Billing category in each webhook (p.8) | **not stored** | Airtel's invoice (basic vs single vs conversation) cannot be reconciled yet |
| Rate limit, 40 TPS per customer ID, 429 above (p.6) | yes | Pacing `eb8802b`, 429 retry `9a050bd`, burst of 429s `3825226` |
| Brand and agent (bot) creation (p.6-7 Excel form; p.68-78 "Workflow APIs") | manual, outside Relay | Relay records the agent ID: `operator-admin rcs-launch` |

Mismatches with the doc: its examples use `www.iqconversation.airtel.in`, whose certificate does not cover `www`, so
Relay uses `iqconversation.airtel.in`. Delivery reports are matched assuming the webhook's `messageId` equals the send's
`messageRequestId`; the doc implies this (p.59) but no webhook has arrived to prove it.

## What is configured in production (21 Dec)

- **One Airtel connection**, active, environment test (the server runs `SMPP_ENVIRONMENT=test`), health ok. `max_tps`
  is unset, so Relay paces it at **40/s**. Its agent list is empty, so it serves every Airtel agent, including two demo
  agents with made-up IDs.
- **Two bots, both launched:** transactional "Textify Digitals" `textify_kbppljb2_agent` and promotional "Textify
  Digitals Promotions" `textify_i5rtogje_agent`.
- **Templates:** `Testing_RCS` (`01m6e8avee6dbmdakqksxqzyma`, transactional) and `textify_sample_1`
  (`01m6dk3kc2dn5qzf85ff0tgsbg`, promotional) approved; `textify_registration_confirmation`
  (`01maa270nydsfw9gnzkge6emk9`) **pending since 20 Dec 15:48 UTC**.
- **Live sends:** two real Airtel sends are still `accepted`, with no delivery report. Without a webhook they will
  expire and be refunded.
- **Webhooks:** the API's request log (kept since 12 Dec) shows **zero POSTs** to the RCS carrier-webhook route; the only
  hit is our own GET probe on 19 Dec.

## Why the webhook is not registered, and how to register it

There is no API for it. Airtel's document (IP Whitelisting §2, p.6) says webhook URLs are registered by asking IQ
service support by email, and that Airtel pushes only to pre-approved URLs. Nobody has sent that email yet.

1. Relay is ready: the route, nginx and `RCS_WEBHOOK_TOKEN` exist, and both bots carry their Airtel agent IDs.
2. The user emails IQservicesupport@Airtel.com, copying the account contacts, with the customer ID, sub-account and both
   agent IDs. Ask them to register
   `https://srv2130239.hstgr.cloud/v1/carrier-webhooks/rcs/airtel/<RCS_WEBHOOK_TOKEN>` for every event: sent,
   delivered, read, received, template approved and rejected, billing-category update, both TTL events and internal
   error. The URL contains the secret token: send it privately, never in a shared document. Also ask for their source
   IPs, retry policy, whether events can repeat, and the expected rate at 10 crore a day.
3. When Airtel confirms: look for POSTs answered 200 in `server_log`, send one `Testing_RCS` message, and check that it
   reaches `delivered` and matches its reference.
4. Optional: set `RCS_WEBHOOK_IP_ALLOWLIST` to Airtel's IPs (unset today).

## Speed

| Airtel speed | One customer ID, 10 crore, round the clock | Customer IDs for 10 crore in 24 h |
|---|---|---|
| 40/s (documented default, what Relay uses today) | 694 h = 29 days | 29 |
| 300/s (Airtel's email; not in writing) | 93 h = 3.9 days | 4 |

Relay itself settled 2,966 to 4,676 RCS messages a second on a 2-core copy of the server
(`../rcs-real-capacity/RUN-2026-12-21.md`), so Airtel's grant, not Relay, sets the launch speed. A new promotional bot
is also capped by Google at about 10 lakh people per 28 days.

## Next steps, in order

| # | Step | Owner |
|---|---|---|
| 1 | Change the leaked Airtel API password (public since 3 Nov); ask for HMAC login | User, with Airtel |
| 2 | Register the webhook (above) | User, with Airtel |
| 3 | Get the TPS per customer ID in writing, and what one "connection" means; then `operator-admin rcs-connection rate` | User, then us |
| 4 | Chase approval of the pending registration template | User |
| 5 | Poll template status, so an approval lands even if a webhook is missed | Us |
| 6 | On the first delivery report, confirm the `messageId` match | Us |
| 7 | Store the billing category from each webhook | Us |
| 8 | Check the 30-character variable limit before sending; stop a campaign whose INTERNAL_ERROR rate jumps (validation errors arrive late, as webhooks). STOP replies already opt people out (`internal/store/support.go`) | Us |
| 9 | Limit the Airtel connection to the two real agents (`operator-admin rcs-connection agents`) | Us |
| 10 | Ask Airtel about the promotional bot's reputation, the 404 "blocked" on the promotional test, and Jio/Vi reach | User |
| 11 | If the grant is short: several customer IDs. Relay already spreads one agent's sends across accounts by TPS (`RCSRouter.weighted`, `22c7522`); Airtel must confirm one agent may send on each ID | Both |
