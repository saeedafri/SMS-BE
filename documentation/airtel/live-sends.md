# Airtel RCS: live sends

First real messages through Airtel IQ (no secrets in this file; credentials stay sealed on the server).

## Setup done on 20 Dec 2026 (production server 189.72.144.98, allowlisted by Airtel)

- `rcs_connections` row `73237238-8ee1-459d-81b9-34d17aa8208e` (airtel, live), **disabled** in Relay for now; token
  sealed (`base64(username:password)`), entered through `operator-admin rcs-connection add` without echo.
- **Base URL must be `https://iqconversation.airtel.in/gateway/airtel-xchange`.** Airtel's API document uses
  `www.iqconversation.airtel.in`, but Airtel's TLS certificate does not cover the `www` name, so every call to it fails
  (`SSL: no alternative certificate subject name matches`). The bare host serves capability, template and send.
- Credentials, customer id, sub-account and both agents verified (template lookups answered per agent).
- Approved templates (Airtel IQ portal), each mapped to ONE agent:

| Template | Id | Agent | Text |
|---|---|---|---|
| Testing_RCS | 01m6e8avee6dbmdakqksxqzyma | transactional | testing TRANSACTIONAL RCS message |
| textify_sample_1 | 01m6dk3kc2dn5qzf85ff0tgsbg | promotional | Hello from Textify Digitals! This is a sample RCS message. |

## Sends

| Time (IST) | Number | Agent | Template | Airtel answer |
|---|---|---|---|---|
| 20 Dec 2026 21:02 | +917408485420 | transactional | Testing_RCS | HTTP 200, `INITIATED`, messageRequestId `01maa1a55fxew1dxkb1nw9yckh` |
| 20 Dec 2026 21:20 | +917408485420 | transactional | Testing_RCS | **Through Relay** (`POST /v1/messages`, Textify Digitals account): message `d250250d-688d-4132-ba5d-eda5cd3894dc`, carrier AIRTEL, status accepted, Airtel ref `01maa2bkhn0x1zh9n58xkh8jqn`, 35 paise |
| 21 Dec 2026 10:06 IST | +917408485420 | promotional | textify_sample_1 | **Through Relay** (`POST /v1/messages`, Textify Digitals account, sender TXTPRM, promotional agent): message `9478ddf0-4802-4af3-90b6-ba9b74a5db37`, carrier AIRTEL, status accepted, Airtel ref `01mabe63dcrgde3wcwgn36659g`, 35 paise |
| scheduled 21 Dec 10:05 | +917408485420 | promotional | textify_sample_1 | through Relay; held until the 10:00-21:00 promotional window |
| when Airtel approves | +917408485420 | transactional | textify_registration_confirmation (name=Afzal) | through Relay; template submitted by Relay, Airtel review PENDING |

Capability check for +917408485420: RCS-capable on both agents (rich card, carousel, dial, open URL, calendar,
location, copy, PDF in rich cards, webview).

## Relay setup on production (20 Dec 2026, owner decision "option B": onboarding checks waived for the house account)

| Object | Id | How |
|---|---|---|
| Account "Textify Digitals" (owner afzal@textifydigitals.in) | tenant `fd2049f1-1d11-442c-b88e-383640ce90bd` | `POST /v1/auth/signup`; email marked verified (no mail sender on the server) |
| India registrations `pe_rtm_entity`, `tm_mapping` | `a4fe8591-…` + tm row | written approved directly (waived); PAN not recorded |
| RCS agent "Textify Digitals" (transactional) | `550870d1-a1ee-4547-835d-71f447577467` | `POST /v1/rcs/agents`; verification waived; `operator-admin rcs-launch … AIRTEL <transactional agent id>` |
| RCS agent "Textify Digitals Promotions" | `f19a6fd7-9d2d-4da1-94d4-a996bea86886` | same, promotional agent id |
| Senders TXTIFY (transactional), TXTPRM (promotional) | `e121baa7-…`, `db8678e4-…` | `POST /v1/sender-ids`; approved (waived) |
| Template textify_registration_confirmation (`Dear {{name}} , …`) | `3e82c35a-3d39-449f-8bae-2963a658ae13` → Airtel `01maa270nydsfw9gnzkge6emk9` | `POST /v1/templates`, then **`POST /v1/templates/{id}/carrier-registration` (Relay → Airtel API)**; Airtel review pending |
| Templates Testing_RCS, textify_sample_1 | `73ae9ebe-…`, `9005ab5f-…` | created in Relay, Airtel's approved ids attached |
| Airtel IQ connection | `73237238-8ee1-459d-81b9-34d17aa8208e` | environment must be `test` on this server (`SMPP_ENVIRONMENT=test`), else the API ignores it |
| Wallet | INR 10 | `operator-admin credit-wallet`, invoice INV-2026-12-001 (INR 11.80) |

Login for the account: saved privately on the operator's machine (not in the repo).

Lessons: Airtel rejects a variable followed by punctuation ("Variables should be separated by space"), so
`Dear {{name}},` must be `Dear {{name}} ,`. Production (41f56a0) learns template approval only from Airtel's webhook,
so until Airtel registers it the approval is checked with Airtel and then attached in Relay.

## Not yet

- Delivery reports: Airtel must register `https://srv2130239.hstgr.cloud/v1/carrier-webhooks/rcs/airtel/<RCS_WEBHOOK_TOKEN>`.
  Until then only "accepted" (INITIATED) is known; "delivered" is seen on the handset.
- Done 20–21 Dec: transactional and promotional sends now go through Relay (rows above). The two earliest sends went straight to Airtel's API.
- Rotate the credentials: they have been in the public repo (`docs/Account Details.docx`) since 3 Nov 2026.
