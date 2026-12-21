# Airtel

Airtel reaches Relay two ways: **SMS** over an SMPP bind (a `connections` row
whose carrier is `AIRTEL`) and **RCS** through the Airtel IQ API (an
`rcs_connections` row with vendor `airtel`).

Status as of 19 Dec 2026, checked against the code at `152cd18` (live server
runs `41f56a0`, which has the same code).

| | Built | Tested against Airtel itself | Notes |
|---|---|---|---|
| RCS: "can this phone take RCS?" (single and bulk) | yes | **no** | Bulk only from 500 numbers; under that it checks one by one |
| RCS: register a text template, read its status | yes | **no** | Text only. Cards and carousels must be made in Airtel's portal |
| RCS: send (text, text with variables) | yes | 3 live sends (20–21 Dec, `live-sends.md`) | One request per message. Paced per connection at its `max_tps`, Airtel's documented 40 TPS when unset (`eb8802b`). A gateway 429 is retried, honouring Retry-After up to 5 min, else 250 ms doubling to 30 s, then queued for up to 6 h (`9a050bd`); a burst of 429s counts as one slowdown (`3825226`); Google's quota 429 is final. See `throughput.md` |
| RCS: webhooks (SENT, DELIVERED, READ, FAILED, INTERNAL_ERROR, TTL, template approved/rejected, RECEIVED) | yes | **no** | Airtel must register our URL first (see below) |
| RCS: media upload, typing indicator, brand/agent creation APIs | **no** | — | In the doc, not built |
| RCS: HMAC auth, AES-256 payload encryption | **no** | — | Optional on Airtel's side; Basic auth is the default |
| SMS: Airtel error codes (SKV, DLT, CTA, ABMS) | yes | no live traffic seen | See `sms-error-codes.md` |
| SMS throughput | per-bind `max_tps` and window | no SMS sandbox at Airtel | Airtel quotes 500–600 TPS per connection, 1,000 max. See `throughput.md` |

"Tested" here means: every Airtel path has unit tests against a stub that
copies Airtel's documented behaviour (`scripts/rcs-stubs/`,
`internal/connector/rcs_*_test.go`, all passing on 19 Dec 2026). No commit,
doc or test records a call to Airtel's real servers. On 10 Sep 2026 the
deployment held no RCS vendor at all (commit `6a9b29d`), and the go-live plan
from 1 Oct chose Trustsignal, not Airtel (`docs/RCS_GO_LIVE_TRUSTSIGNAL.md`).

## Files here

- `launch-readiness-2026-12-21.md`: for the 1 January 10-crore launch, what is built and configured, why the webhook is not registered and how to register it, and the next steps with owners.
- `throughput.md`: Airtel's answers on speed, binds and sandbox; what TPS, TRX and the window mean; how Relay applies them; settings for the first bind; questions still open.
- `sms-error-codes.md`: every code in Airtel's SMS sheet and what Relay shows.
- `rcs-error-codes.md`: Airtel IQ's 21 validation errors and HTTP statuses.
- `source/Airtel SMS Error Code Sheet Updated.xlsx`: the sheet Airtel sent on 15 Dec 2026.
- `source/Airtel IQ - RCS API Documentation.docx`: the API doc (same content
  as `docs/Airtel IQ - RCS API Documentation (1).pdf`).

## Before the first real Airtel RCS test

1. **Rotate the credentials.** `docs/Account Details.docx` holds the Airtel IQ
   portal login and the API username and password in plain text. It has been
   in git since 3 Nov 2026 and the GitHub repo is public. Ask
   IQservicesupport@Airtel.com for a credential reset and change the portal
   password, then remove the file from the repo.
2. **Make the auth token correctly.** Airtel's v1.8 doc says Basic auth is
   `base64("username:password")`, encoded by you. The `operator-admin` prompt
   asks for "the base64 blob Airtel issued". Paste the encoded string, not the
   raw password.
3. **Ask Airtel to register the webhook URL**
   `https://srv2130239.hstgr.cloud/v1/carrier-webhooks/rcs/airtel/<RCS_WEBHOOK_TOKEN>`.
   Without it no delivery report arrives: every sent message stays "sent",
   the reconciler marks it expired after the validity window, and the
   customer is refunded.
4. **If Airtel turns on IP allowlisting**, give them the server's egress IP
   (189.72.144.98). Calls from a laptop will then be refused, so run every test
   on the server.
5. **Check the two hostnames.** The doc sends capability calls to
   `iqconversation.airtel.in` and sends/templates to
   `www.iqconversation.airtel.in`. Relay uses one base URL for both
   (`https://iqconversation.airtel.in/gateway/airtel-xchange`). Confirm the
   bare host also serves `/conversation-message-acceptor/...`.

## Test procedure (run on the server, as root)

`operator-admin` lives in the API container:
`ssh -t hostinger-test 'docker exec -it relay-test-api /opt/relay/operator-admin …'`.

```bash
# 1. add the account; it starts disabled. Settings asked for: baseUrl, customerId, subAccountId
operator-admin rcs-connection add airtel "Airtel IQ" --environment live

# 2. a capability check against one real handset; records health on the row
operator-admin rcs-connection test <connection-uuid> <airtel-agent-id> +91XXXXXXXXXX

# 3. only when 2 succeeds
operator-admin rcs-connection enable <connection-uuid>
operator-admin rcs-launch <agent-uuid> AIRTEL <airtel-agent-id>
```

Step 3's launch needs an active `IN` × `RCS` route whose carrier is `AIRTEL`:
the carriers an agent can launch on are read from the routes table.

Then register a text template from the dashboard (Templates, carrier
registration), wait for `TEMPLATE_APPROVED` on the webhook, and send one
message to a test handset. Success is the message reaching `delivered` and its
charge staying, not just `accepted`.

The account file lists two agents (promotional and transactional) under one
customer id. In Relay each is a separate agent launch, so a tenant picks the
right one by use case.
