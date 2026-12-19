# Overview: what Relay (SMS-BE) is

SMS-BE is the Go backend of **Relay**, a multi-tenant business-messaging platform (CPaaS). Its main market is India. Businesses ("tenants") send transactional, OTP and promotional messages over **SMS** (operator SMPP binds), **RCS** (Airtel IQ, Vi RBM, Jio JBM, Google RBM, Trustsignal/Sigmo), **WhatsApp** (Meta Cloud API) and **Email** (SES). They pay from a prepaid wallet, or postpaid on credit, and are charged only for messages a handset confirms. Platform staff ("operators") run the network side from an operator console.

The frontend (Next.js dashboard plus operator console) lives in a separate repo (`SAQIBJH/sms-platform-frontend`, checked out as `../SMS-UI` per `CLAUDE.md`, as `../SMS-FE` on this machine). It owns the API contract, `openapi.json`. This repo implements that contract.

## Who uses it

| Actor | How they reach the backend | Identity |
|---|---|---|
| Tenant users (owner, admin, member, viewer) | Dashboard calls `/v1/*` with a bearer session token | `sessions`, `users`, `tenant_users` (role check in `db/migrations/00071_viewer_role.sql`) |
| Tenant integrations | `POST /v1/messages` and some reads with an API key (`sk_live_…` / test keys) | `api_keys`, scopes in `internal/api/key_scopes.go` |
| Operators (platform staff, role `operator` or `admin`) | Operator console calls `/v1/operator/*` | `operator_users`, `operator_sessions`; created only by `cmd/operator-admin` |
| Carriers and providers | Callbacks: SMPP `deliver_sm` on the bind, RCS webhooks, Meta webhook | Token in path or signature; see `internal/api/carrier_webhooks.go`, `internal/api/whatsapp.go` |
| Recipients | Click tracked short links (`/l/{code}`), reply by SMS or RCS (inbound) | none |

## Domain in brief

- **A2P SMS in India** is regulated by TRAI's DLT regime. Every SMS carries the customer's principal-entity (PE) id, a registered content-template id, and since 11 Dec 2024 a PE-TM chain hash (TLV 0x1402). See `internal/connector/smpp.go:1-110` and `DLT_TM_CHAIN`. Promotional SMS must respect DND (the NCPR register) and a promotional time window. Public URL shorteners are banned. All of this is enforced in `internal/domain/compliance/india.go` and the send gate `internal/domain/messaging/gate.go`.
- **Delivery honesty** is the product's core claim. "Accepted by carrier" (`sent`) is kept separate from "delivered to handset" (`delivered`), and money is charged only on delivery. Undelivered, rejected and expired messages are refunded (`internal/domain/messaging/state.go:84-97`).
- **RCS** needs a branded *agent* that each carrier verifies and launches, and on Indian gateways a carrier-approved template for each message outside a conversation (`internal/connector/rcs_template.go`).
- **Failures explained**: every failed message resolves to a plain-language reason (who owns the fault, what to do, whether a retry helps) from the `failure_reasons` dictionary (`internal/domain/failures/failures.go`). Operator-specific codes for Airtel and VIDEOCON are seeded by migrations 00091 and 00094.

## Capabilities (what the code implements)

| Area | What it does | Main code |
|---|---|---|
| Identity & access | Signup (optional invite code), email verification, login, TOTP MFA and recovery codes, password reset, sessions per device, team invites, roles, read-only viewer role, API keys with scopes and per-environment IP allowlists | `internal/api/auth.go`, `account.go`, `team.go`, `developer.go`, `identity.go`, `internal/domain/auth/` |
| Multi-tenancy | Postgres row-level security keyed on `app.tenant_id`; a separate operator pool with `app.operator` for cross-tenant reads | `internal/store/pool.go`, migrations 00001, 00002, 00019 |
| Compliance | Entity registrations (DLT PE per country), sender IDs (SMS headers, RCS, WhatsApp numbers, email domains with DNS checks), templates (SMS, RCS rich cards and carousels, WhatsApp component model, email), operator approval queue | `internal/api/registrations.go`, `senders.go`, `templates.go`, `operator.go`, `internal/domain/compliance/` |
| Sending | Single send API with idempotency, test keys and sandbox mode; batched "coalescer"; on-disk send journal; the 19-plus-rule send gate; pricing per segment; wallet hold; route selection; carrier submit | `internal/api/messages.go`, `internal/sending/service.go`, `coalesce.go`, `send_journal.go` |
| Campaigns | Estimate, launch now or scheduled, drip, quiet hours, send caps (percent and daily ceiling), fallback leg (e.g. RCS→SMS) chosen per recipient, fallback after a definite failure, halt, cancel, resume after crash | `internal/api/campaigns.go`, `campaign_*.go`, `internal/sending/campaign.go`, `legs.go`, `batch.go` |
| Journeys | Trigger-list enrolment, send and wait steps, run every 30 s | `internal/api/journeys.go`, `journey_engine.go`, `internal/sending/journey.go` |
| Audience | Contact lists, CSV-style import with column mapping, custom fields, consent records, suppressions, always-send contacts, frequency caps (Redis) | `internal/api/audience.go`, `internal/store/audience.go`, `internal/sending/frequency_cap.go` |
| Delivery receipts | SMPP DLRs kept on disk until settled, then batch-settled; RCS, WhatsApp and email events; a reconciler expires silent messages and refunds them | `internal/sending/receipt_log.go`, `settler.go`, `reconciler.go`, `internal/connector/rcs_webhook.go` |
| Billing | Multi-currency wallets (INR, USD, GBP, AED) on an append-only ledger, top-ups (manual gateway; card capture off unless a gateway is set), auto-recharge, tenant rate overrides, GST invoices issued monthly, postpaid credit on account with payments and credit limit | `internal/store/wallet.go`, `postpaid.go`, `internal/domain/billing/`, `internal/api/wallet.go`, `billing.go`, `postpaid.go`, `invoicing.go` |
| Analytics & logs | Message log, timelines, failure layers, deliverability by carrier, error breakdown, latency percentiles, scheduled email reports, alert rules, exports, export to the tenant's own S3 bucket | `internal/api/analytics*.go`, `messages.go`, `failures.go`, `alert_engine.go`, `report_s3.go`, `internal/store/analytics.go` |
| Developer platform | API keys and scopes, outbound webhooks (HMAC-signed, SSRF-guarded, retried from `webhook_retries`), native WebEngage/MoEngage/CleverTap formats, rate-limit endpoint | `internal/api/developer.go`, `webhook_emit.go`, `webhook_integrations.go`, `internal/webhook/` |
| Engagement | Tracked short links and `{{link}}` per recipient, custom link domains, keyword chatbots, two-way inbox (conversations), support tickets, Verify (OTP) service, number lookup (no vendor wired) | `internal/api/links.go`, `link_*.go`, `chatbots.go`, `support.go`, `verify.go`, `lookups.go` |
| White-label | Tenant branding, sender names, verified custom domain with certificate state, public lookup by request host | `internal/api/branding.go`, migrations 00078, 00088 |
| Operator console | Tenants (suspend, throttle, send cap, channels, wallet credit, impersonation), approvals, SMPP connections and sessions, RCS connections, routes and costs, pricing, failure dictionary, abuse queue, audit log, cross-tenant message and campaign views, MFA | `internal/api/operator*.go`, `connections.go`, `rcs_connections.go`, `channels.go`, `impersonation.go` |
| Audit & retention | Operator audit log, access log (sign-ins, impersonation), user activity; logs kept one year (migration 00093), per-tenant message retention | `internal/store/access_log.go`, `internal/api/retention.go` |

## Channel status as the code stands (2026-12-19)

| Channel | Live path in code | Notes |
|---|---|---|
| SMS | Operator SMPP binds from the `connections` table (`internal/connector/smpp.go`, `gosmpp`); sandbox fallback when no bind exists | `SMPP_ENVIRONMENT` picks `live` or `test` binds |
| RCS | Env-configured single carrier (`RCS_VENDOR` = airtel, vi, google) **or** several operator accounts from `rcs_connections` through `RCSRouter` (airtel, vi, jio, google, trustsignal) | Agent identity is per customer, never per deployment (`cmd/control-api/main.go:286-327`) |
| WhatsApp | `connector.WhatsAppProvider` interface; only `FakeWhatsApp` is wired (`internal/api/whatsapp.go:42`) | No Meta Graph client in the repo; channel mode is always `sandbox` (`internal/api/channels.go:88`) |
| Email | `connector.EmailProvider` interface; only `FakeEmail` is wired (`internal/api/email.go:35`) | No SES client in the repo. Transactional system mail (verification, reset, invites) goes through Resend (`internal/mailer`) |
| Voice | In the channel enum only | Voice code was removed (commit `fffd42a`) |

## Where to read next

- [ARCHITECTURE.md](ARCHITECTURE.md) for binaries, layering and concurrency.
- [WORKFLOWS.md](WORKFLOWS.md) for the message lifecycle, receipts, onboarding, billing, campaigns and deploy.
- [../../STATUS.md](../../STATUS.md) is the owner's "what is true" narrative. It was last measured 2026-08-17 and is partly out of date (see README.md, "Doc drift").
