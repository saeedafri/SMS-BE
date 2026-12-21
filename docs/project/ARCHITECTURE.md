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

Boot order matters (`cmd/control-api/main.go`): the bus starts first (`startMultinode`; `local` by default, so nothing is opened). The settlement pipeline starts before the binds can deliver receipts. Then `BootSMPP` runs synchronously before the listener serves (otherwise the first minute of SMS would go to the sandbox), then `BootRCS` (RCS accounts must be up before anything below sends), then `RecoverSends`, then `ResumeOrphanedCampaigns`.

Shutdown order (`cmd/control-api/main.go:525-544`): HTTP server, coalescer, send journal (finish answered sends), campaign runner (stop between pages, cursor saved), SMPP binds closed, then settlement drained.

## Throughput limits

A message passes four ceilings, and the lowest one sets the pace. **Current reference (production
`b597a22`): `documentation/throughput-study/architecture-and-tests.md`** — every machine tested (2, 4
and 8 vCPU; 8 and 16 GB), its throughput, and what one box carries a day. Airtel's figures and the
meaning of TPS, TRX and the window: `documentation/airtel/throughput.md`. Operators' documented limits
and the 100-crore arithmetic: `documentation/throughput-study/hundred-crore.md`.

```mermaid
flowchart LR
    API[API sends<br/>SEND_RATE_PER_SECOND 25,000/s per tenant<br/>idempotency key claimed first] --> PIPE
    CAMP[Campaigns<br/>pages of 500, 2 in flight<br/>CAMPAIGN_CONCURRENCY 32] --> PIPE
    PIPE[Relay pipeline, one process<br/>SMS 22,196-22,280 msg/s, 10 campaigns, 8 binds<br/>2 vCPU copy, simulated operator] --> ROUTER
    ROUTER[SMPPRouter<br/>equal round robin, all binds at once] --> B1
    ROUTER --> B2
    B1[Bind = one connections row<br/>max_tps ticker, window 10 default<br/>at most window / round trip] --> SMSC
    B2[More binds<br/>each approved by the operator] --> SMSC
    SMSC[Operator SMSC<br/>Airtel: 500-600 TPS per connection, 1,000 max<br/>0x58 throttled: 6 retries then refund] --> PHONE[Handsets]
    PIPE --> RCS[RCS accounts, several per carrier<br/>limiter at max_tps: Airtel 40, Jio 200 by default<br/>429 retried up to 6 h]
    RCS -. delivery webhooks .-> NGX[nginx carrier zone<br/>2,000/s per address, burst 4,000]
    NGX -.-> HOOK[receipt log on disk, then batched settlement<br/>2,396-3,034 settled RCS/s on a 2 vCPU twin]
    PIPE -. shadow copy, off in production .-> KAFKA[Kafka: relay.messages.settled<br/>no consumers yet]
```

| Ceiling | Limit today | Where |
|---|---|---|
| Per-tenant API rate | 25,000/s live, 20/s test keys; fixed 1 s window in Redis, fails open | `internal/api/send_ratelimit.go::Server.allowSend` |
| Daily cap and share | set per tenant by `operator-admin send-cap` / `send-share` | `internal/api/send_cap.go::Server.admitUnderSendCap` |
| Pipeline | coalescer 8 workers, batches of 1,000; campaign pages of 500, 2 in flight; 32 campaigns at once | `internal/sending/coalesce.go`, `batch.go`, `campaign.go::pagesInFlight` |
| One SMPP bind | `max_tps` (required, no maximum) and `window_size` (default 10; boot warning when window ÷ 100 ms is below `max_tps`); bulk gets window − 1; every segment takes one permission and one slot | `db/migrations/00039_operator_connections.sql`, `internal/connector/smpp.go::tokenInterval`, `smpp_window.go` |
| Several binds | one row each, unique by carrier, environment, host, system id, label; used in equal turns | `db/migrations/00092_sessions_per_account.sql` |
| SMPP throttling | `0x58`/`0x14`: that message waits 250 ms doubling to 4 s, 6 retries, then refunded | `internal/connector/smpp.go::SMPPBind.exchangeThrottled` |
| RCS accounts | several per carrier, each listing its agents; split by TPS | `internal/connector/rcs_router.go::RCSRouter`, `00105_rcs_connections_per_carrier.sql` |
| RCS rate | token bucket per account at `max_tps` (+ burst); defaults Airtel 40, Jio 200; in flight = TPS × round trip × 1.5 (4–2,048; 512 unpaced) | `rcs_limiter.go::DefaultRCSRate`, `rcs_slots.go::inFlightFor`, `00104_rcs_connection_rate.sql` |
| RCS throttling | 429 / Retry-After retried: inline 5 s, then a queue (≤ 200,000) until 6 h; a lost reply keeps its hold | `internal/connector/rcs_account.go`, `rcs_send_outcome.go` |
| RCS delivery webhooks | appended to the receipt log, 200 once on disk (503 after 5 s), settled in batches | `internal/api/carrier_webhooks.go::Server.queueRCSDelivery` |
| Carrier webhooks at nginx | own zone: 2,000/s per address, burst 4,000 | `deploy/nginx/relay-api.conf` |
| Disk | production 99 GB (56 GB free on 21 Dec 2026); ~115–165 B per message stored | `db/clickhouse/015_zstd_codecs.sql` |

Not built: a TPS-weighted bind choice, lowering a bind's rate after throttling, a maximum on
`max_tps`, intermediate (ACCEPTD/ENROUTE) and per-segment receipts, a bulk send endpoint, and the
process split that would let more than one node share the work.

## Kafka and several nodes (built, off in production)

- `internal/bus` defines one `Bus` interface with a local in-memory adapter and a Kafka adapter
  (franz-go: acks from all in-sync replicas, idempotent producer, zstd). Topics (`bus.go::Catalogue`):
  `sends.accepted`, `sends.submitted`, `receipts.raw`, `messages.settled`, `webhooks.out`, each with a
  dead-letter topic, plus compacted `binds.state` and `nodes.config`.
- **Used today only as a shadow copy:** with `BUS_DRIVER=kafka` and `BUS_SHADOW_PUBLISH=true`, each
  settled message is copied to `relay.messages.settled` (no phone number or text), batches of 500
  every 50 ms; if Kafka is down the copies are dropped and counted (`internal/bus/shadow.go::Shadow`,
  `cmd/control-api/multinode.go::startMultinode`). Nothing consumes it; sends, receipts and webhooks
  never pass through Kafka.
- `NODE_ROLE` other than `all` and `BIND_LEASE_MODE=table` are refused at boot
  (`internal/platform/config/multinode.go`); `bind_leases` (`00103_bind_leases.sql`) is unused. One
  process owns every bind and RCS account.
- **Production does not run Kafka:** `deploy/docker-compose.yml` has no Kafka service, the deploy uses
  only that file, and the server's environment sets no bus variable (`BUS_DRIVER` stays `local`).
  The cluster (3 KRaft brokers, replication 3, min in-sync 2, 24 partitions, 72 h) and the staged
  plan are in `deploy/multinode/RUNBOOK.md`; stage 4 (several app nodes) is not built.
- Measured with Kafka on (test twin, 2 vCPU / 8 GB): Kafka used 0.14 of 1.85 busy cores and ~540 MiB
  while Relay settled 1 crore RCS messages (`documentation/rcs-real-capacity/REPORT.md`).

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
