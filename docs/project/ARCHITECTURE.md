# Architecture

## Binaries (`cmd/`)

| Binary | Shipped in image | What it does |
|---|---|---|
| `cmd/control-api` | yes (entrypoint) | The whole backend in one process: HTTP API (`api.NewRouter`), the send pipeline, SMPP binds, RCS gateways, settlement, and every background worker. `main.go` is the composition root: read it first. |
| `cmd/operator-admin` | yes | CLI run on the server for things that must never be HTTP endpoints: create, list, disable and re-password operators; `credit-wallet`; `rcs-launch`; `rcs-connection add/enable/disable/test/add-assistant`; `send-cap`, `send-share`, `always-send`, `withheld`; `bans` / `unban <ip>`. Secrets are read from the terminal with no echo (`golang.org/x/term`), never from arguments. |
| `cmd/seed-demo` | yes | Builds the "Acme Retail" fixture tenant the frontend's Playwright suite logs in as (`internal/demoseed`). Uses `DATABASE_ADMIN_URL` (bypasses RLS). |
| `cmd/gen-unimplemented` | no | Codegen step: parses `StrictServerInterface` in `internal/gen/api/control.gen.go` and writes `internal/api/unimplemented.go` (a 501 stub per operation) so the build passes while operations are added one at a time. |
| `cmd/sandbox-refund` | no | One-off: refunds tenants for messages the sandbox carried (decision D-A). Dry run by default; `-apply` posts compensating `refund` ledger rows and marks the messages simulated. |
| `cmd/loadtest` (+ `refbench`) | no | Load test against the local production copy (`scripts/local-stack.sh`) with a fake SMSC (`smsc.go`). It refuses non-localhost URLs. `refbench` compares stores for the receipt-ref lookup (which led to `message_refs` on EmbeddedRocksDB). |
| `cmd/smpp-uat-probe` | no | Temporary operator-UAT probe: bind and optionally send one message, wait for a receipt. Reads `SMPP_USER`, `SMPP_PASS`, `SMPP_BIND`, `SMPP_SYSTEM_TYPE`, `SMPP_CARRIER`. |

## Package layering

```mermaid
flowchart TD
    subgraph cmd
        CA[cmd/control-api]
        OA[cmd/operator-admin]
        SD[cmd/seed-demo]
        GU[cmd/gen-unimplemented]
        LT[cmd/loadtest]
    end

    subgraph transport["HTTP layer"]
        API["internal/api<br/>Server, router, middleware,<br/>handlers, background workers"]
        GEN["internal/gen/api<br/>oapi-codegen output (DO NOT EDIT)"]
    end

    subgraph plane["Data plane"]
        SEND["internal/sending<br/>Service, Coalescer, SendJournal,<br/>Settler, ReceiptLog, campaigns, legs"]
        CONN["internal/connector<br/>Connector, SMPP, RCS gateways,<br/>sandbox, fakes"]
        WH["internal/webhook<br/>signed outbound delivery"]
        MAIL["internal/mailer<br/>Resend"]
    end

    subgraph persistence
        STORE["internal/store<br/>pgx + ClickHouse + Redis access,<br/>WithTenant, HotCache, MessageWriter"]
    end

    subgraph domain["internal/domain (pure rules, no I/O)"]
        MSG[messaging: gate, state machine]
        BILL[billing: segments, postpaid, gateway]
        COMP[compliance: country regimes]
        AUD[audience: phone, fields, content]
        AUTH[auth: argon2id, tokens, TOTP]
        OTHER[failures, rcs, whatsapp, media, verify]
    end

    subgraph platform["internal/platform"]
        CFG[config]
        SEC[secrets AES-GCM]
        RES[resilience Retry/Supervise]
        TEL[telemetry slog JSON]
        MED[mediastore]
        S3[s3put]
    end

    CA --> API & SEND & CONN & STORE & CFG & RES & SEC & TEL & MED & MAIL
    OA --> API & STORE & SEC & CFG
    SD --> DEMO[internal/demoseed] --> STORE
    GU -.reads.-> GEN
    LT --> CONN
    API --> GEN & SEND & CONN & STORE & WH & MAIL & domain & MED & SEC & S3
    SEND --> CONN & STORE & domain
    STORE --> domain
    CONN --> domain
    CFG --> API
```

Rules the code follows:

- `internal/domain/*` has no I/O: no SQL, no HTTP. It holds the rules: the send gate (`messaging/gate.go:198 Check`), the message state machine and its money effect (`messaging/state.go`), segment counting (`billing/segments.go`), postpaid settlement (`billing/postpaid.go`), per-country compliance (`compliance/regime.go`, `india.go`, `us.go`), and Meta's and the carriers' template rules (`whatsapp/definition.go`, `rcs/content.go`, `media/purposes.go`).
- `internal/store` is the only package that writes `app.tenant_id` (`store.WithTenant`, `internal/store/pool.go:61`). Every tenant-scoped query goes through it.
- `internal/sending` is "the data plane". It is deliberately not HTTP, so the send API, campaigns, journeys, test sends and fallbacks all run through the same gate (`internal/sending/service.go:1-30`).
- `internal/connector` is the seam to carriers. A new aggregator or bind is one more `Connector` implementation, with no change to the gate, state machine or ledger (`internal/connector/connector.go:1-3`).
- `internal/api` is large (about 75 non-test files). `Server` (`internal/api/server.go:38`) holds every dependency. Handlers are methods on it, and so are the long-running workers (`LaunchDueCampaigns`, `RunJourneys`, `RetryDueWebhooks`, …), because they share its pools and notifiers.
- `internal/platform/config` imports `internal/api` (for `ParseIPAllowlist`). That is an inverted edge, so keep config free of anything that would make it a cycle.

## Key interfaces and abstractions

| Abstraction | File | Purpose |
|---|---|---|
| `gen.StrictServerInterface` | `internal/gen/api/control.gen.go:38411` | One method per contract operation. `*api.Server` implements it, embedding `Unimplemented` for the rest. |
| `connector.Connector` | `internal/connector/connector.go` (`Name`, `Submit([]Submission) ([]Receipt, error)`, `Health`) | Every carrier. `Receipt.Accepted` means carrier-accepted, never delivered. |
| `connector.Registry` | `internal/connector/registry.go:16` | Picks a connector by channel: `Default` (the `SMPPRouter`) plus `ByChannel["RCS"]`. |
| `connector.SMPPRouter` / `SMPPBind` | `internal/connector/smpp.go:860`, `:120` | One bind per operator session (round robin across sessions, all binds submitted at once since `d0828a9`), per-bind TPS ticker (no saved burst), window, DLT TLVs, late `submit_sm_resp` handling, receipt parsing. Falls back to `Sandbox` with no binds. |
| `connector.RCSRouter` / `RCSGateway` | `internal/connector/rcs_router.go` | Several RCS operator accounts from `rcs_connections` at once, synced every minute. |
| `connector.RCSCapabilityChecker`, `RCSTemplateRegistrar` | `rcs_capability.go`, `rcs_template.go` | Can this handset do RCS; register a template with a carrier. |
| `connector.WhatsAppProvider`, `EmailProvider`, `LineLookup`, `DomainChecker` | `whatsapp.go`, `email.go`, `lookup.go`, `domain_check.go` | Provider seams. Only fakes exist for WhatsApp and Email; Lookup is unwired. |
| `sending.Service` | `internal/sending/service.go:30` | Send path, settlement, reconcile. Built per use by `Server.rawSendingService` (`internal/api/campaigns.go:715`). |
| `sending.Coalescer` | `internal/sending/coalesce.go:74` | Batches concurrent API sends (sharded by tenant) into one gate, wallet, carrier and ClickHouse round trip per batch. |
| `sending.SendJournal` | `internal/sending/send_journal.go:49` | Append-and-fsync log of accepted sends; the API answers after the journal write; replayed at boot (`RecoverSends`). |
| `sending.Settler` / `ReceiptLog` | `settler.go:60`, `receipt_log.go:32` | Batched DLR settlement; receipts are fsynced to disk before the operator gets its `deliver_sm_resp`. |
| `sending.DNDRegister`, `CampaignNotifier`, `ChannelCheck` | `dnd.go`, `campaign_notify.go`, `channels.go` | DND policy, live-update nudges, per-tenant channel disposition (live, simulated, refused). |
| `store.MessageWriter` | `internal/store/message_writer.go` | One writer for all ClickHouse message writes, flushed every 100 ms or 50,000 rows (`internal/api/campaigns.go:753`). |
| `store.HotCache` | `internal/store/hotcache.go` | 2-second cache of senders, rates, templates and tenant status for the send path. Wallet balance and suppression are never cached. Operator edits evict entries. |
| `store.ClickHousePool` | `internal/store/clickhouse_pool.go` | Self-healing ClickHouse handle: `Conn` per tick, `Drop` on error, `Healthy` repairs it. |
| `billing.PaymentGateway` | `internal/domain/billing/gateway.go` | Card capture. Default `ManualGateway`. |
| `secrets.Box` | `internal/platform/secrets/secrets.go` | AES-256-GCM for values that must be recovered (SMPP and RCS credentials, webhook signing secrets) with `CONNECTION_ENCRYPTION_KEY`. |

## Concurrency model

Everything runs in one `control-api` process (`cmd/control-api/main.go`).

```mermaid
flowchart LR
    HTTP[net/http server<br/>goroutine per request] --> COAL[Coalescer<br/>per-tenant shards]
    COAL --> JOUR[SendJournal.Run<br/>group fsync]
    COAL --> CARR[Carrier Submit]
    CARR --> BINDS[SMPP binds<br/>TPS ticker + window per bind]
    BINDS -- deliver_sm --> RLOG[ReceiptLog.Run<br/>group fsync then ack]
    RLOG --> SETT[Settler.Run<br/>batched settle + retries]
    SETT --> MW[MessageWriter.Run<br/>100ms / 50k rows]
    COAL --> MW
    CR[CampaignRunner<br/>CAMPAIGN_CONCURRENCY slots] --> PAGES[page pipeline<br/>prepare next page while sending this one]
    PAGES --> CARR
    SETT --> WHW[32 webhook workers]
    SUP[resilience.Supervise loops] --> CR
```

Supervised loops (`resilience.Supervise`, which restarts the function after a panic and records a `worker_panic` incident), started in `cmd/control-api/main.go`:

| Name | Interval | Method |
|---|---|---|
| `delivery-drainer` | 2 s | `sending.Service.DrainSandboxReports`: applies the sandbox carrier's in-process DLRs |
| `reconciler` | 15 min | `Service.Reconcile` (expire messages silent past `DefaultValidityWindow`, refund their holds) plus `ReconcileStuckCampaigns` |
| `smpp-binds` | 1 min | `Server.ReloadSMPPBinds`: sync binds with the `connections` table |
| `rcs-connections` | 1 min | `Server.ReloadRCSConnections` |
| `campaign-scheduler` | 30 s | `Server.LaunchDueCampaigns` |
| `journeys` | 30 s | `Server.RunJourneys` |
| `webhook-retries` | 15 s | `Server.RetryDueWebhooks` (from `webhook_retries`) |
| `log-retention` | 1 h | `Server.PurgeExpiredLogs` |
| `message-retention` | 1 h | `Server.EnforceMessageRetention` (per-tenant retention) |
| `alerts` | 5 min | `Server.EvaluateAlerts` (emails on rule breach) |
| `scheduled-reports` | 5 min | `Server.SendDueReports` |
| `invoicing` | 1 h | `Server.IssueMonthlyInvoices` (last month's GST invoices) |

Long-lived components started explicitly: `StartSendCoalescer`, `StartSettlement` (MessageWriter, Settler, ReceiptLog), `StartSendJournal`, `StartCampaignRunner(CAMPAIGN_CONCURRENCY)` (default 32), `StartWebhookWorkers(32)`.

Boot order matters (`cmd/control-api/main.go:419-462`): the settlement pipeline starts before the binds can deliver receipts. Then `BootSMPP` runs synchronously before the listener serves (otherwise the first minute of SMS would go to the sandbox). Then `RecoverSends`, then `ResumeOrphanedCampaigns`.

Shutdown order (`cmd/control-api/main.go:525-544`): HTTP server, coalescer, send journal (finish answered sends), campaign runner (stop between pages, cursor saved), SMPP binds closed, then settlement drained.

## Throughput limits

A message passes four ceilings, and the lowest one sets the pace. Detail, Airtel's
figures and the meaning of TPS, TRX and the window: `documentation/airtel/throughput.md`.
Measurements: `documentation/throughput-study/REPORT.md`, `documentation/hardening-2026-12-20/REPORT.md`.
Every 100-crore scenario (SMS and RCS; one or many campaigns, binds and accounts), each operator's
documented limits and what to ask them: `documentation/throughput-study/hundred-crore.md`.

```mermaid
flowchart LR
    API[API sends<br/>SEND_RATE_PER_SECOND 25,000/s per tenant<br/>daily cap + share, operator-admin] --> PIPE
    CAMP[Campaigns<br/>pages of 500, 2 in flight<br/>CAMPAIGN_CONCURRENCY 32] --> PIPE
    PIPE[Relay pipeline, 2 vCPU tested, simulated operator<br/>10 campaigns 18,694 msg/s, 1 campaign 10,736 msg/s<br/>live code d0828a9; ~6,000/s single-message API] --> ROUTER
    ROUTER[SMPPRouter<br/>equal round robin, not weighted by TPS] --> B1
    ROUTER --> B2
    B1[Bind = one connections row<br/>max_tps per bind, tick max 1ms, 1s/max_tps<br/>window 10 default: at most window / RTT] --> SMSC
    B2[More binds<br/>each approved by the operator] --> SMSC
    SMSC[Operator SMSC<br/>Airtel: 500-600 TPS per connection, 1,000 max<br/>0x58 throttled: 6 retries then refund] --> PHONE[Handsets]
    PIPE --> RCS[RCS gateways<br/>8 requests in flight per call, no rate limiter<br/>Airtel IQ: 40 TPS per customer id default, 429 refunded]
    RCS -. delivery webhooks .-> NGX[nginx: 30/s per carrier IP, burst 60]
    NGX -.-> HOOK[two ClickHouse lookups per webhook, one at a time<br/>~30-50/s for the platform]
```

| Ceiling | Limit today | Where |
|---|---|---|
| Per-tenant API rate | 25,000/s live, 20/s test keys; fixed 1 s window in Redis, fails open | `internal/api/send_ratelimit.go::Server.allowSend` |
| Daily cap and share | set per tenant by `operator-admin send-cap` / `send-share` | `internal/api/send_cap.go::Server.admitUnderSendCap` |
| Pipeline | coalescer 8 workers, batches of 1,000; campaign pages of 500, 2 in flight; 32 campaigns at once | `internal/sending/coalesce.go`, `batch.go`, `campaign.go::pagesInFlight` |
| One SMPP bind | `max_tps` (required, no maximum) and `window_size` (default 10); every segment takes one permission and one slot | `db/migrations/00039_operator_connections.sql`, `internal/connector/smpp.go::tokenInterval` |
| Several binds | one row each, unique by carrier, environment, host, system id, label | `db/migrations/00092_sessions_per_account.sql` |
| Throttling | `0x58`/`0x14`: that message waits 250 ms doubling to 4 s, 6 retries, then refunded; bind rate unchanged | `internal/connector/smpp.go::SMPPBind.exchangeThrottled` |
| RCS | `submitEach` 8 in flight per call; one account per carrier; HTTP 429 → `carrier_throttled`, refunded, not retried | `internal/connector/connector.go::submitEach`, `rcs_airtel.go::airtelSendErrorCode` |
| RCS delivery webhooks | settled one at a time, two ClickHouse lookups each (carrier ref through a bloom-filter skip index, then the message state); ~30–50/s for the whole platform measured on `feat/rcs-scale` (`documentation/rcs-scale-2026-12-20/rcs-baseline.md`) | `internal/store/messages.go::FindMessageByCarrierRef`, `db/clickhouse/003_carrier_ref_index.sql` |
| Carrier webhooks at nginx | no API key, so limited per source IP: 30/s, burst 60, 100 open connections | `deploy/nginx/relay-api.conf` |

Not built: a per-account RCS rate limiter and 429 retry, a TPS-weighted bind choice,
lowering a bind's rate after throttling, and a maximum on `max_tps`. `ThrottleTenant`
stores `throttled_rate_per_second`, but nothing in the send path reads it.

## Authentication, authorization and tenancy

```mermaid
sequenceDiagram
    participant C as Client
    participant MW as Middleware chain (server.go:353)
    participant ID as authenticate (identity.go:51)
    participant PG as Postgres
    participant H as Handler
    C->>MW: Authorization: Bearer TOKEN
    MW->>MW: RequestID, trusted-proxy real IP, client info, body limit, enum check, request log, abuse guard, operator IP allowlist
    MW->>ID: next handler
    alt path starts /v1/operator
        ID->>PG: ResolveOperatorSession(sha256(token))
    else token is an API key (sk_…)
        ID->>ID: keyRouteScope(route) must be in keyRoutes
        ID->>PG: CachedAPIKey, check scope, tenant IP allowlist per environment
    else
        ID->>PG: ResolveSession + LoadIdentityDetail (impersonation = owner role)
    end
    ID->>MW: identity in context
    MW->>MW: readOnlyViewers (viewer writes refused), rejectUnknownFields
    MW->>H: call handler
    H->>H: identityFrom(ctx) / requireOperator, canManageSettings(role)
    H->>PG: store.WithTenant(tenantID) sets app.tenant_id (tx-local) and RLS filters every row
```

- **Tenant isolation is enforced by Postgres RLS**: 116 `CREATE POLICY` statements across the migrations. A connection with no `app.tenant_id` sees zero rows (fails closed); tables use `FORCE ROW LEVEL SECURITY` (e.g. `db/migrations/00009_wallet.sql:128`). The app connects as `sms_app`, migrations as `sms_migrator` (`deploy/api.env.example`).
- **Operators** use a separate pool (`store.OpenOperatorPool`) whose connections set `app.operator=on`; the policies from migration 00019 onwards open read (or write) for it. Only operator handlers get `s.OperatorDB`. Admin-only routes (money, suspend, throttle, rates) check the operator's role (commit `fffd42a`).
- **Migrator role** (`DATABASE_ADMIN_URL`) bypasses RLS. Only goose, `seed-demo` and the dev reset hook use it; `control-api` opens it only when `ENABLE_DEV_ENDPOINTS` is on.
- **Roles**: tenant `owner`, `admin`, `member`, `viewer`; operator `operator`, `admin`. `canManageSettings(role)` gates settings-type writes; `readOnlyViewers` refuses every viewer write.
- **API keys** authenticate only on `keyRoutes` (`internal/api/key_scopes.go`). The send route checks the channel scope in the handler (`send:sms`, `send:rcs`, …).
- **Impersonation**: an admin operator signs in as a tenant owner (`internal/api/impersonation.go`); every request is written to `access_log`.
- **Abuse limits** (Redis): per-IP ban with escalation, per-session and per-key per-minute caps (`internal/api/abuse_guard.go`); login limits (`login_limit.go`); per-tenant send rate (`send_ratelimit.go`).
- **Secrets at rest**: passwords use argon2id; session and API tokens are stored as SHA-256 hashes; carrier credentials use AES-GCM via `secrets.Box`.

## Observability

- **Logging**: `log/slog` JSON to stdout (`internal/platform/telemetry/logger.go`), wrapped by `store.ServerLog.Handler` so every line is also written to ClickHouse `server_log` (kept 365 days, migration `db/clickhouse/013`). Lines ClickHouse refuses spill to `SERVER_LOG_SPILL_DIR`. `requestLogger` (`internal/api/logging.go`) writes one line per request with the request id and masks phone numbers and emails.
- **Metrics**: an in-process, lock-light `Metrics` (`internal/api/observability.go`). Counters, timings and an incident ring buffer (5xx responses, requests over 250 ms, worker panics) are served at `GET /metrics` (`METRICS_TOKEN`; nginx blocks it publicly). There is no Prometheus client.
- **Health**: `/healthz` (Postgres, Redis, ClickHouse, carrier, plus the commit) and `/readyz`.
- **Profiling**: `PPROF_ADDR` starts pprof on a separate listener.
- **Audit**: `operator_audit_log` (every operator action must be a declared `AuditAction`, commit `9c892d6`), `access_log`, `user_activity`.

## Error handling conventions

- Every response error uses the contract envelope `{"error":{"code","message"}}` (`writeError`, `internal/api/server.go`). Internal errors return `internal_error` with no detail; the cause is logged with the request id (`writeOperationError`).
- Binding and validation failures are **422 `validation_failed`**, not 400 (`server.go:466-492`), because the contract declares 422 almost everywhere.
- Handlers return sentinel errors (`errUnauthenticated`, `errForbidden`, `errInvalidFilter`, `notImplementedError`, `dependencyUnmetError` → 409) and the strict-handler error hook maps them.
- Domain refusals are distinct sentinel errors (`messaging.Err*`, `internal/domain/messaging/gate.go:13-111`). `GateFailureCode(err)` turns one into the stable failure code stored on the message.
- Lower layers wrap with a package prefix: `fmt.Errorf("store: begin: %w", err)`, `"sending: no rate for %s/%s"`.
- Optional dependencies degrade instead of crashing: Redis missing means rate limits are off; ClickHouse missing means no send path and logs are "degraded" (health stays 200); no carrier means the sandbox. Misconfiguration that could be unsafe stops the process: a bad `CONNECTION_ENCRYPTION_KEY`, an unreadable Google key, a malformed allowlist, or `ENABLE_DEV_ENDPOINTS` with `APP_ENV=production`.
- Comments explain *why*, often with the incident behind the rule. Read them before changing behaviour.
