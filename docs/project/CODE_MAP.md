# Code map

One line per important package and file. Paths are relative to the repo root. Test files are omitted. Each `internal/store/<x>.go` usually pairs with `internal/api/<x>.go`, and each `internal/api/<x>_test.go` sits beside its handler.

## Top level

| Path | What |
|---|---|
| `cmd/control-api/main.go` | Composition root: config, pools, connectors, workers, router, boot and shutdown order |
| `cmd/operator-admin/` | Server CLI: operators, wallet credit, RCS launches and connections, send caps, bans (`main.go`, `rcs_connections.go`) |
| `cmd/seed-demo/main.go` | Seeds the Playwright fixture tenant via `internal/demoseed` |
| `cmd/gen-unimplemented/main.go` | Writes `internal/api/unimplemented.go` from the generated interface |
| `cmd/sandbox-refund/main.go` | One-off compensating refunds for sandbox-carried messages |
| `cmd/loadtest/` | Load test plus fake SMSC (`smsc.go`), setup, API latency; `refbench/` benchmarks receipt-ref stores |
| `cmd/smpp-uat-probe/main.go` | Bind to an operator and send one message (UAT) |
| `db/migrations/` | Postgres schema (goose, 94 files) |
| `db/clickhouse/` | ClickHouse schema (13 files) |
| `deploy/` | Compose (prod and local), Dockerfile, nginx site and logrotate, backup script and timer, `api.env.example`, ClickHouse limits |
| `scripts/` | `remote-test.sh`, `tunnel.sh`, `local-stack.sh`, ClickHouse migrate, e2e/chaos/role-audit shell suites, API-reference generators, RCS stubs |
| `oapi-codegen.yaml`, `openapi/control.json` | Codegen config; symlink to the frontend contract |
| `.github/workflows/` | `deploy.yml`, Claude review and `@claude`, handoff sender and receiver |
| `STATUS.md` | Owner's status narrative (dated 2026-08-17; partly stale) |
| `videos/` | Five architecture walkthrough MP4s (tracked in git) |
| `.claude-flow/`, `.swarm/` | Agent-tool state files committed in `830c146` (not used by the build) |

## `internal/api` — HTTP layer and workers (package `api`)

| File | What |
|---|---|
| `server.go` | `Server` struct (all dependencies), `NewRouter` (middleware chain, generated routes, hand-mounted routes), `/healthz`, error envelope |
| `errors.go`, `enums.go`, `query_enums.go`, `unknown_fields.go`, `body_limit.go` | Error codes and sentinels; contract enum enforcement on bodies and query strings; `additionalProperties:false` enforcement; body size caps |
| `identity.go`, `auth.go`, `account.go`, `mfa_challenge.go`, `login_limit.go`, `client_info.go` | `authenticate` middleware; login, signup, logout, MFA, password reset, email verification; sign-in limits; device info |
| `team.go`, `me.go`, `viewer_guard.go`, `key_scopes.go`, `developer.go` | Team and roles; `/v1/me`; viewer write block; API key scopes and `keyRoutes`; API keys, IP allowlist, webhooks, rate limit |
| `abuse_guard.go`, `send_ratelimit.go`, `send_cap.go`, `operator_allowlist.go` | Redis abuse bans; per-tenant send rate; daily send cap; operator network allowlist |
| `messages.go`, `test_send.go`, `failures.go`, `exports.go` | `SendMessage`, log explorer, message detail and timeline; test sends; failure dictionary and explanations; CSV exports |
| `campaigns.go`, `campaign_runner.go`, `campaign_scheduler.go`, `campaign_halt.go`, `campaign_drip.go`, `pricing.go` | Campaign CRUD, estimate, launch; background runner; scheduler; pause, resume, cancel; drip; cost estimate. Also `sendingService` / `rawSendingService`, `StartSettlement`, `StartSendJournal`, `RecoverSends` (campaigns.go:700-860) |
| `journeys.go`, `journey_engine.go` | Journey CRUD; `RunJourneys` worker |
| `audience.go`, `frequency_caps.go`, `lookups.go` | Lists, contacts, import, consent, suppressions; frequency caps; number lookup |
| `registrations.go`, `senders.go`, `templates.go`, `verify.go` | Compliance registrations; sender IDs (SMS, RCS, WhatsApp, email DNS); templates; Verify (OTP) |
| `rcs_agents.go`, `rcs_capabilities.go`, `rcs_template_registration.go`, `rcs_connections.go`, `carrier_webhooks.go` | RCS agents and launches; capability check; carrier template registration; RCS operator accounts (`BootRCS`, `ReloadRCSConnections`); RCS webhooks |
| `connections.go`, `connection_protocol.go` | SMPP connections CRUD, `BootSMPP`, `ReloadSMPPBinds` (wires receipts to the Settler and ReceiptLog), DLT TLV protocol overrides |
| `channels.go` | Channel truth: per-deployment mode (live, sandbox), per-tenant enablement, go-live checks, config key presence |
| `whatsapp.go`, `email.go`, `emails.go` | WhatsApp Embedded Signup and Meta webhook; email on SES (fake provider); transactional email copy |
| `inbound_sms.go`, `chatbots.go`, `support.go` | Inbound SMS → inbox, STOP, chatbot keywords; chatbots; conversations and support tickets |
| `links.go`, `link_variable.go`, `link_domains.go` | Short links and `/l/{code}`; `{{link}}`; tenant link domains |
| `wallet.go`, `billing.go`, `postpaid.go`, `invoicing.go`, `operator_wallet_credit.go` | Wallet, ledger, top-up (gateway), auto-recharge; usage and invoices; postpaid; monthly GST invoicing worker; operator credit |
| `analytics.go`, `analytics_detail.go`, `alerts.go`, `alert_engine.go`, `report_s3.go`, `retention.go` | Analytics; error and latency stats; alert rules; alert and report email worker; S3 export; retention workers |
| `branding.go`, `media.go` | White-label branding; uploads and signed reads |
| `operator.go` (2.6k lines), `operator_sends.go`, `operator_mfa.go`, `operator_tenant_senders.go`, `operator_password_check.go`, `impersonation.go` | Operator console: tenants, approvals, routes, rates, audit; cross-tenant sends view; operator MFA; boot warning if the seeded operator password is still in use; impersonation |
| `events.go`, `webhook_emit.go`, `webhook_integrations.go` | SSE via Redis pub/sub; outbound webhook workers and retries; vendor formats |
| `logging.go`, `observability.go` | Request logger (masking); in-process metrics, incidents, `/metrics`, `/readyz` |
| `dev.go` | `/v1/dev/*` test hooks (only with `ENABLE_DEV_ENDPOINTS`) |
| `unimplemented.go` | GENERATED 501 stubs; do not edit |

## `internal/sending` — data plane

| File | What |
|---|---|
| `service.go` | `Service`, `Send`/`sendOne` (the numbered pipeline), `ApplyDeliveryReport`, `settle`, `release`, `record`, route and RCS path resolution, DLT ids |
| `coalesce.go` | `Coalescer`: batches concurrent API sends per tenant shard; mixed-batch plan, hold, submit, settle |
| `send_journal.go` | On-disk journal of accepted sends; replay and `RecoverSends` |
| `batch.go` | `SendBatch` for a campaign page (500): plans, one hold, one submit, bulk writes |
| `campaign.go`, `campaign_reconcile.go`, `campaign_notify.go`, `cap_cut.go`, `legs.go`, `fallback_after_failure.go`, `journey.go` | Estimate and launch; stuck-campaign sweep; notifier; send-cap cut; per-recipient leg choice; fallback on failure; journey step |
| `settler.go`, `receipt_log.go`, `drain.go`, `reconciler.go` | Batched settlement; durable receipt log; sandbox drain, carrier report, late submit; expiry and refund of silent messages |
| `render.go`, `links.go` | Template rendering across SMS, RCS, WA and email documents; `{{link}}` and link checks |
| `dnd.go`, `frequency_cap.go`, `channels.go`, `whatsapp.go`, `email.go` | DND register policy; Redis frequency caps; channel disposition; WhatsApp readiness; email connector and events |

## `internal/connector` — carriers

| File | What |
|---|---|
| `connector.go` | `Connector`, `Submission`, `Receipt`, `DeliveryReport`, `InboundSMS`, `LateSubmit`, `submitEach` |
| `registry.go` | Channel → connector |
| `smpp.go` | `SMPPBind` (gosmpp), `SMPPRouter`, DLT TLVs and chain hash, receipt parsing |
| `sandbox.go` | In-process carrier with queued DLRs |
| `rcs_airtel.go`, `rcs_vi.go`, `rcs_jio.go`, `rcs_google.go`, `rcs_trustsignal.go` | RCS gateways (send, capability, launch, template) |
| `rcs_router.go`, `rcs_capability.go`, `rcs_template.go`, `rcs_webhook.go` | Multi-account RCS routing; capability API; template registration; webhook parsers |
| `whatsapp.go`, `email.go`, `lookup.go`, `domain_check.go` | Provider interfaces with fakes; number lookup interface; DNS and HTTPS domain checker (SSRF-safe) |

## `internal/store` — persistence

`pool.go` (`Open`, `WithTenant`, `OpenOperatorPool`), `redis.go`, `clickhouse.go`, `clickhouse_pool.go`, `message_writer.go`, `messages.go`, `hotcache.go`, `server_log.go`, `recent_sends.go`, then one file per domain: `identity.go`, `auth.go`, `account.go`, `team.go`, `access_log.go`, `user_activity.go`, `compliance.go` (registrations, senders, templates), `wallet.go`, `postpaid.go`, `send_cap.go`, `audience.go`, `campaigns.go`, `journeys.go`, `journey_enrollments.go`, `frequency_cap.go`, `links.go`, `link_domains.go`, `chatbots.go`, `support.go`, `verify.go`, `developer.go`, `webhook_retries.go`, `webhook_integration.go`, `alerts.go`, `analytics.go`, `analytics_detail.go`, `report_s3.go`, `retention.go`, `branding.go`, `media.go`, `channels.go`, `failures.go`, `connections.go`, `rcs_agents.go`, `rcs_connections.go`, `whatsapp.go`, `email.go`, `operator.go`, `operator_mfa.go`, `operator_sends.go`, `operator_analytics.go`.

## `internal/domain` — pure rules

| Package | What |
|---|---|
| `messaging` | `gate.go` (send gate and failure codes), `state.go` (state machine, billing effect, contract status), `template_binding.go` (DLT template matching, 30-char variables) |
| `billing` | `segments.go` (GSM-7/UCS-2 segments), `postpaid.go` (tax, settlement, headroom), `gateway.go` (payment gateway, `ManualGateway`) |
| `compliance` | `regime.go` (per-country regime), `india.go`, `us.go`, `quiet_hours.go`, `approved_links.go`, `urls.go`, `variables.go`, `stubs.go` |
| `audience` | `phone.go` (MSISDN normalisation), `fields.go`, `content.go` (slots across rich documents) |
| `auth` | `credentials.go` (argon2id, token hashing), `totp.go` |
| `failures` | Failure-dictionary resolution |
| `rcs`, `whatsapp`, `media`, `verify` | Carrier brand and content rules; Meta template rules; upload limits per purpose (sourced from carrier documents); OTP generation |

## `internal/platform`, `internal/webhook`, `internal/mailer`, `internal/demoseed`, `internal/gen`

| Package | What |
|---|---|
| `platform/config` | Env loading and validation (`Load`) |
| `platform/secrets` | AES-256-GCM `Box` |
| `platform/resilience` | `Retry`, `Supervise` |
| `platform/telemetry` | JSON slog logger |
| `platform/mediastore` | Filesystem media with HMAC-signed, expiring URLs |
| `platform/s3put` | Single SigV4 PUT |
| `webhook` | Signing, SSRF-safe HTTP client, vendor integrations |
| `mailer` | Resend client (logs instead of sending with no key) |
| `demoseed` | The Acme Retail fixture (2.1k lines; IDs copied from the frontend mocks) |
| `gen/api` | GENERATED by oapi-codegen; do not edit |

## Where to change X

| I want to… | Change | Then |
|---|---|---|
| Add or change a contract endpoint | Frontend `openapi.json` first (their repo), then `make generate`, then implement `func (s *Server) <OperationId>` in the matching `internal/api/<area>.go` and the store function in `internal/store/<area>.go` | Add `internal/api/<area>_test.go`; add to `rejectUnknownFields` if `additionalProperties:false`; add to `keyRoutes` if API keys may call it |
| Add an endpoint the contract does not have yet | `mount<Area>Routes(r)` in the area file, called from `NewRouter` **after** the generated routes (`internal/api/server.go:504-566`) | Tell the frontend through a `docs/HANDOFF_TO_UI_*.md` |
| Add a send-gate rule | `GateInput`, sentinel error and `Check` in `internal/domain/messaging/gate.go`; map it in `GateFailureCode`; feed the input in `sending/service.go` (`sendOne`), `coalesce.go` (`planMixedBatch`) and `batch.go` (`prepareBatch`) | All three paths must agree; add a `failure_reasons` row (migration) so it explains itself |
| Add a carrier or aggregator | New `Connector` (and `RCSGateway` for RCS) in `internal/connector/`; register it in `RCSRouter.Sync` / `ReloadRCSConnections` or `SMPPRouter`; webhook parser in `rcs_webhook.go` plus a `case` in `internal/api/carrier_webhooks.go`; vendor constraint in a migration | Seed failure codes for its error vocabulary (see 00091, 00094) |
| Change pricing or charging | `internal/domain/billing/segments.go` (segments), `store.FindPricingRate` (`internal/store/wallet.go:594`), hold/release in `sending/service.go` and `coalesce.go` | Never edit ledger rows; check `EffectOf` in `messaging/state.go` |
| Add a message state or status | `internal/domain/messaging/state.go` (`legalTransitions`, `EffectOf`, `ContractStatus`) | ClickHouse readers that switch on state in `internal/store/messages.go` and `analytics.go` |
| Add a background job | A `func (s *Server) X(ctx) error` and a `resilience.Supervise(ctx, "name", interval, …)` line in `cmd/control-api/main.go` | Make it idempotent; it restarts after a panic |
| Add a table | `db/migrations/000NN_*.sql` with grants, RLS (`FORCE`) and policies; the store functions use `store.WithTenant` | `make migrate-test`; extend `tenant_isolation_test.go` if it is tenant data |
| Add a ClickHouse column | `db/clickhouse/0NN_*.sql` (`ADD COLUMN IF NOT EXISTS`); carry it through `store.MessageRecord`, `MessageWriter` and `settlementFor` (every settle writes a full new version) | `make clickhouse-migrate` |
| Add an env setting | `internal/platform/config/config.go` (`Config`, `Load`, validation), wire it in `cmd/control-api/main.go`, document it in `deploy/api.env.example` | If a channel needs it, add it to `channelConfigKeys` (`internal/api/channels.go:49`) |
| Add a webhook event type | Contract enum `WebhookEventType`, then `emitWebhookEvent` call sites (`internal/api/webhook_emit.go`) and integrations (`internal/webhook/integrations.go`) | — |
| Add an operator CLI command | `cmd/operator-admin/main.go` switch | Secrets through `term.ReadPassword`, never arguments |
| Change the deploy | `.github/workflows/deploy.yml`, `deploy/docker-compose.yml`, `deploy/Dockerfile` | Never touch non-Relay services on the server (CLAUDE.md rule 3) |
