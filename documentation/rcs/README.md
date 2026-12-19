# RCS

Relay has one adapter per RCS carrier, all behind the same flow: carrier
accounts, tenant agents and launches, carrier template approval, the send gate,
the wallet hold, and delivery settlement by webhook.

## Is RCS working?

**In code, yes. Against a real carrier, not proven.** As of 19 Dec 2026:

- All 30 Airtel, RCS and webhook unit tests in `internal/connector` pass
  locally (19 Dec 2026). They run against stubs that copy each carrier's
  documented behaviour (`scripts/rcs-stubs/`).
- No commit, doc or test records a real message through any RCS carrier. On
  10 Sep 2026 the deployment held no RCS vendor at all. The 1 Oct plan
  (`docs/RCS_GO_LIVE_TRUSTSIGNAL.md`) was to go live first on Trustsignal.
- Whether the live server now has an `rcs_connections` row could not be
  checked from this Mac (no SSH entry for `hostinger-test`). To check:
  `ssh -t hostinger-test 'docker exec -it relay-test-api /opt/relay/operator-admin rcs-connection list'`.
- The webhook route answers on the public API
  (`/v1/carrier-webhooks/rcs/{vendor}/{token}` gives 405 to a GET), so a
  webhook token is configured there.

## Carriers

| Carrier | Send | Templates by API | Template status | Capability check | Webhooks | Needs |
|---|---|---|---|---|---|---|
| Airtel IQ | yes | text only | yes | yes | yes | base URL, customer id, sub-account id, Basic token; agent id per brand |
| Vi RBM | yes | no (Vi's portal, then paste the code) | no | yes | yes | base URL, token URL, client id and secret; bot id per brand |
| Jio JBM | yes | not needed (Jio reviews the agent) | — | yes | yes | assistant id and secret per brand |
| Trustsignal (Sigmo) | yes | text and rich card | yes | **no** | yes | API key; bot id per brand |
| Google RBM (test only) | yes | not needed | — | yes | yes | service account JSON; agent id |

Code: `internal/connector/rcs_*.go`. Accounts: `operator-admin rcs-connection`.
Agent to carrier link: `operator-admin rcs-launch`.

## What is not built (all carriers)

- Media upload, rich cards and carousels through the API (Trustsignal can do cards).
- Capability-driven fallback: a campaign's `fallback_channel` is not chosen by
  the capability answer.
- Inbound replies and suggestion taps are received and logged, not threaded
  into the inbox.
- Typing indicators, read receipts as a feature, revoke.

## Elsewhere in the repo

- `docs/rcs-carrier-integration.md`: design notes and the quirks that cost work (Airtel, Vi).
- `docs/RCS_GO_LIVE_TRUSTSIGNAL.md`: go-live steps, written for Trustsignal; the same steps apply to Airtel.
- `docs/Jio_JBM_API_reference.md`, `docs/ViRBM_RCS_APIs_Ver_9.pdf`, `docs/Airtel IQ - RCS API Documentation (1).pdf`: the carriers' own docs.
- `../airtel/`: Airtel status, test steps and error codes.
