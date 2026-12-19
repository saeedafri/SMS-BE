# Project rules — mandatory, before anything else

These come from the project owner and override every default below.

## 1. Pull the UI code first, on EVERY task

Before starting any task, however small, bring the frontend checkout up to date. The API contract
(`openapi/control.json`) is a symlink into it, and the frontend's briefs live in its
`docs/api-contract/`. Working from a stale copy is how asks get built against an old contract.

```bash
cd ../SMS-UI && git fetch upstream && git merge --ff-only upstream/master
```

The contract lives on the remote **`upstream`** (SAQIBJH/sms-platform-frontend), NOT `origin`.
If the working tree is dirty or the merge is not a fast-forward, STOP and say so — never reset,
stash or discard someone else's frontend work to make the pull succeed.

## 2. Test locally, then live

1. **Locally first**, against the REMOTE datastores (Postgres, ClickHouse, Redis on the Hostinger
   server, reached through `scripts/tunnel.sh` / `make tunnel-up`). Never start a database,
   container or any other service on this machine — except the OrbStack copy of production
   (`scripts/local-stack.sh up|test|down|nuke`, VM capped at 2 CPU / 8 GB) for load and smoke
   tests, which the owner approved on 11 Dec 2026. It binds the same ports as the tunnel: run
   one or the other.
   **`make test` is the full suite** — it compiles the test binaries here and runs them on the
   Hostinger server next to the databases (`scripts/remote-test.sh`, ~3 minutes; `RUN=<pattern>`
   narrows it). `make test-local` is the slow path through the tunnel.
2. **Then live**: every push to `main` deploys to the Hostinger server (`.github/workflows/deploy.yml`).
   Confirm the deploy run succeeded and that `https://srv2130239.hstgr.cloud/healthz` reports the pushed
   commit, then exercise the change against that public API. A green local suite is not a
   finished task.

## 3. Everything is on the Hostinger server

The only deployment is the Hostinger server **189.72.144.98** (`ssh hostinger-test`, root). Relay
runs there as the docker compose project `relay-test` in `/opt/relay-test` (`deploy/docker-compose.yml`):
containers `relay-test-api` (127.0.0.1:8080, public as **https://srv2130239.hstgr.cloud** through
nginx, `deploy/nginx/relay-api.conf`), `relay-test-postgres` (127.0.0.1:15432),
`relay-test-clickhouse` (127.0.0.1:8123/9000), `relay-test-redis` (127.0.0.1:16380). Its secrets
live only on the server, in `/opt/relay-test/.env` and `/opt/relay-test/api.env`.

Relay's only file in that server's nginx is `/etc/nginx/sites-available/relay-api`; the
certificate is certbot's and renews itself. The same server runs things that are NOT Relay's: the
other nginx sites on :80/:443, postgresql@17 on :5432, a
Next.js app on :3000, `smpp-v3.service` and everything under `/opt/smpp-*`. Never modify, restart
or reconfigure any of them.

# Project knowledge

Everything below the owner's rules above is reference, condensed from `docs/project/` (written 2026-12-19 at `41f56a0`). The rules above win on any conflict. Verify against the code before relying on a detail; the code changes faster than this text.

## What Relay is

- Multi-tenant business-messaging platform (CPaaS) for India first: SMS over operator SMPP binds with TRAI DLT compliance, RCS (Airtel IQ, Vi RBM, Jio JBM, Google RBM, Trustsignal/Sigmo), WhatsApp (Meta Cloud API) and Email (SES). The WhatsApp and Email providers are **fakes only** today (`FakeWhatsApp`, `FakeEmail`).
- Tenants send by dashboard (campaigns, journeys) or API key (`POST /v1/messages`). Operators (platform staff) run approvals, routes, rates, SMPP and RCS connections and tenants from `/v1/operator/*`.
- Core promise: "sent" (carrier accepted) is never "delivered" (handset confirmed), and a message is charged only on delivery; everything else is refunded.
- This repo is the backend only. The frontend repo owns the API contract (`openapi.json`).

## Stack

Go 1.26.12, chi v5, oapi-codegen v2.8.0 strict server, pgx v5 (Postgres 16, RLS), clickhouse-go v2 (ClickHouse 24.8, native protocol), go-redis v9, gosmpp, argon2id, pquerna/otp. JSON `log/slog`. goose for Postgres migrations, `scripts/clickhouse_migrate.py` for ClickHouse. Docker compose on one Hostinger server behind nginx. GitHub Actions deploys on push to `main`.

## Binaries

- `cmd/control-api`: the whole backend in one process (HTTP API, send pipeline, SMPP binds, RCS gateways, settlement, all workers). `main.go` is the composition root: read it first.
- `cmd/operator-admin`: server CLI for operators, wallet credit, RCS launches and connections, send caps, bans. Never turn these into HTTP endpoints.
- `cmd/seed-demo`: fixture tenant for the frontend's Playwright suite. `cmd/gen-unimplemented`: codegen step. `cmd/sandbox-refund`, `cmd/loadtest`, `cmd/smpp-uat-probe`: tooling.

## Package map

- `internal/api`: `Server` (all dependencies), `NewRouter` middleware chain, handlers (one file per area), background workers as `Server` methods.
- `internal/gen/api`: GENERATED by `make generate`. Never edit. Neither is `internal/api/unimplemented.go`.
- `internal/sending`: the data plane. `Service.Send`, `Coalescer` (batched API sends), `SendJournal`, `SendBatch` (campaign pages), `Settler`, `ReceiptLog`, `Reconcile`, legs and fallback, DND, frequency caps.
- `internal/connector`: carrier seam (`Connector`, `SMPPRouter`/`SMPPBind`, `RCSRouter`, the RCS vendors, `Sandbox`, provider interfaces).
- `internal/store`: all SQL and ClickHouse access; `WithTenant`, `OpenOperatorPool`, `HotCache`, `MessageWriter`, `ClickHousePool`.
- `internal/domain/*`: pure rules, no I/O. `messaging/gate.go` (send gate), `messaging/state.go` (state machine and money effect), `billing`, `compliance` (per-country), `audience`, `auth`, `failures`, `rcs`, `whatsapp`, `media`, `verify`.
- `internal/platform/*`: `config` (env), `secrets` (AES-GCM), `resilience` (`Retry`, `Supervise`), `telemetry`, `mediastore`, `s3put`. Also `internal/webhook` (signed outbound), `internal/mailer` (Resend), `internal/demoseed`.

## Message lifecycle (short)

1. `SendMessage` → `Service.Send` → `Coalescer` batches concurrent sends per tenant.
2. Resolve sender, rate, template and tenant (`HotCache`, 2 s), then suppression, balance, DND, links, channel disposition → `messaging.Check` (gate) → frequency cap.
3. Hold money (a `charge` ledger row) → rows `queued` in ClickHouse → journal fsync → **caller answered**.
4. Pick the route (`routes` table) → `Connector.Submit` → `accepted` ("sent") or `carrier_rejected` (refund).
5. DLR: SMPP `deliver_sm` → `ReceiptLog` (fsync, then ack) → `Settler` → `message_refs` lookup → new message version → `delivered` (keep the charge) or `undelivered` (refund) → webhook and SSE. RCS DLRs arrive at `/v1/carrier-webhooks/rcs/{vendor}/{token}`.
6. No DLR within the validity window → the `reconciler` (15 min) marks `expired` and refunds.

Campaigns run the same gate per recipient, in pages of 500, in the background (`CAMPAIGN_CONCURRENCY`), with a saved cursor; they resume after a crash and never send twice.

## Datastores

- Postgres = system of record and money. Every tenant table has RLS on `app.tenant_id`, set only by `store.WithTenant` (transaction-local). Operator handlers use `s.OperatorDB` (`app.operator=on`), never the tenant pool. The ledger (`wallet_ledger`) is append-only; correct it with compensating rows.
- ClickHouse = `messages` (ReplacingMergeTree: every change writes a new version), `message_events`, `campaign_counts`, `message_refs` (EmbeddedRocksDB), `email_events`, `server_log`. Without ClickHouse there is no send path, but the API stays up.
- Redis = abuse bans, login limits, send rate, frequency caps, SSE pub/sub. Optional: degrade open, never make a send depend on it.
- Disk (`/var/lib/relay`): receipt log, send journal, log spill, media.

## Conventions observed in the code

- Errors: the contract envelope `{"error":{"code","message"}}` via `writeError`; binder failures are 422 `validation_failed`; internal errors are logged with the request id and the body says `internal_error`. Domain refusals are sentinel `messaging.Err*` mapped by `GateFailureCode`. Wrap with a package prefix: `fmt.Errorf("store: …: %w", err)`.
- Comments explain *why* and cite the incident behind a rule. Keep that style, and read the comment before simplifying the code.
- Money is int64 minor units plus a currency. Never a float.
- Secrets: hash what you only verify (argon2id, SHA-256); seal what you must present (`secrets.Box`). Never log or return a secret; CLIs read them with no echo.
- Optional config degrades with a boot warning; unsafe config stops the process.
- A new contract route: implement `func (s *Server) <OperationId>`. A non-contract route: `mount<Area>Routes` registered **after** the generated routes in `NewRouter`.
- A `PATCH` or `POST` with `additionalProperties:false` must be listed in `rejectUnknownFields` (`internal/api/server.go`).
- The send path's rules must agree in `sendOne`, `planMixedBatch` (coalescer) and `prepareBatch` (campaign pages).
- Tests sit beside the code (`*_test.go`). DB tests skip without `TEST_*` URLs, so `make test` (on the server) is the real gate; CI only compiles and runs pure logic.
- Migrations: goose files `db/migrations/000NN_*.sql` with grants, `FORCE ROW LEVEL SECURITY` and policies; ClickHouse files `db/clickhouse/0NN_*.sql`, idempotent. Both run before the API swap in deploy.
- Codegen: change the frontend contract, then `make generate` (oapi-codegen, the `RcsVendor` perl rename, gofmt, `gen-unimplemented`, build). The embedded spec must stay byte-equal to the frontend's file.

## Gotchas

- `openapi/control.json` → `../../SMS-UI/openapi.json`. If the frontend is checked out under another name (this machine has `../SMS-FE`), the link dangles and `make generate` fails.
- The frontend contract (367 operations) is ahead of the embedded one (267). Regenerate before building an ask against it.
- `JWT_SIGNING_KEY` is required by config but unused. `.env.example` has a stale `DND_REGISTER` (the variable is `DND_MODE`).
- `ENABLE_DEV_ENDPOINTS` mounts `/v1/dev/*` (unauthenticated; resets data, changes roles). It is refused with `APP_ENV=production` and blocked by nginx.
- `SMPP_ENVIRONMENT=test` for any second server sharing the database. Rotating `CONNECTION_ENCRYPTION_KEY` makes every stored credential unreadable.
- `STATUS.md` (2026-08-17) is stale on operation counts and the "send API not built" gap. See the drift table in `docs/project/README.md`.
- Boot order is load-bearing: settlement starts before the binds; `BootSMPP` runs before the listener; then `RecoverSends` and `ResumeOrphanedCampaigns`. Shutdown runs in reverse.

## Docs

`docs/project/README.md` (index plus a map of older docs), `OVERVIEW.md`, `TECH_STACK.md`, `ARCHITECTURE.md`, `WORKFLOWS.md`, `DATA_MODEL.md`, `API_REFERENCE.md` (every route with handler `file:line`), `DEVELOPMENT.md` (setup, targets, env names, pitfalls), `CODE_MAP.md` ("where to change X").

## Knowledge graph (graphify)

- If `graphify-out/graph.json` exists, read `graphify-out/GRAPH_REPORT.md` first, then answer structural questions from the graph before grepping:
  `graphify query "<question>"`, `graphify def NAME`, `graphify callers NAME`, `graphify importers FILE`.
- After code changes, refresh the graph with `/graphify . --update`.
- The graph is an index, not the truth: confirm anything you will change by reading the cited file.
