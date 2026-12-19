# Airtel IQ RCS errors: what each one means in Relay

Source: the Airtel IQ RCS API doc, section "IQ Validation Errors" (1–21), and
its HTTP status list. Code: `airtelErrorCode` and `airtelSendErrorCode` in
`internal/connector/rcs_airtel.go`; tests in
`internal/connector/rcs_airtel_errors_test.go`.

Airtel answers in sentences, not codes, both in the send answer and in an
`INTERNAL_ERROR` webhook. Relay matches the sentence and stores a code. The
sentence itself is never shown to a tenant, because it can quote the agent id.

| Airtel # | Airtel's message (contains) | Relay code | Whose problem |
|---|---|---|---|
| 1–2 | "Mandatory Request Parameter(s) cannot be null", "Either message content or templateId" | `platform_request_invalid` | ours |
| 3–4 | "Invalid phone number", "Phone number parse error" | `invalid_recipient` | recipient |
| 5 | "RCS is not enabled for this customer" | `rcs_account_not_enabled` | **our Airtel account**, not the phone |
| 6 | "not linked with this subAccountId" | `rcs_agent_not_linked` | ours (agent setup) |
| 7 | "Agent is not launched" | `agent_not_launched` | ours (agent setup) |
| 8 | "Free flow messages have been limited" | `conversation_required` | tenant: needs a template |
| 9 | "Template not found" | `template_not_registered` | tenant |
| 10 | "Template is not active" | `template_not_approved` | tenant |
| 11 | "Invalid template category" | `template_category_invalid` | tenant |
| 12–14, 19 | "Variable data not provided", "values for all the variables" | `template_variables_invalid` | tenant |
| 15 | "cannot be greater than 30" | `template_variable_too_long` | tenant |
| 16–18 | "mediaId or mediaUrl", "Invalid URL provided for media" | `template_media_invalid` | tenant |
| 20–21 | "suggested action variables", "action URL variables" | `template_action_url_invalid` | tenant |
| Google 650 | "communication blocked", "opted out" | `recipient_opted_out` | recipient |
| Google 404 | "404 Not Found", "NOT_FOUND", "has not launched on the user's carrier" | `unreachable_handset` | recipient's phone has no RCS |

When the sentence is unknown, the HTTP status decides:

| HTTP | Relay code |
|---|---|
| 429 | `carrier_throttled` (Airtel's default limit is 40 TPS per customer id) |
| 401, 403 | `carrier_unauthorized` |
| 404, 405, 415 | `platform_request_invalid` |
| 408, 499, 504, or no answer at all | `carrier_unreachable` |
| 500, 502, 503 | `carrier_unavailable` |
| anything else | `carrier_rejected` |

Refused before any call to Airtel:

| Case | Relay code |
|---|---|
| The template has no Airtel template id | `template_not_registered` |
| The sender has no Airtel agent | `agent_not_resolved` |
| Account settings incomplete (base URL, token, customer id, sub-account id) | `ErrRCSNotConfigured` |

Note on capability checks: Airtel answers "this phone cannot take RCS" with a
failure envelope (code 400, "Validation Error") wrapping Google's 404. Relay
reads that as "not reachable", not as an outage, so one non-RCS number does not
fail a whole audience check.
