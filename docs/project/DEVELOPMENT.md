# Development

The owner's mandatory rules are at the top of the repo-root `CLAUDE.md` (pull the frontend first; test locally against the remote datastores, then live; everything runs on the Hostinger server; never touch non-Relay services there). This file is the practical companion to those rules. Where they differ, follow `CLAUDE.md`.

## Prerequisites

- Go 1.26.12 (from `go.mod`).
- `oapi-codegen` v2.8.0 on `PATH` (for `make generate`), `goose` v3 (`go install github.com/pressly/goose/v3/cmd/goose@v3.22.1`), `python3` (ClickHouse migrations, API reference scripts).
- SSH host alias `hostinger-test` in `~/.ssh/config` (used by `scripts/tunnel.sh` and `scripts/remote-test.sh`).
- The frontend checkout next to this repo as `../SMS-UI` (remote `upstream` = `SAQIBJH/sms-platform-frontend`). `openapi/control.json` is a symlink to `../../SMS-UI/openapi.json`. On this machine the checkout is called `../SMS-FE`, so the symlink is broken. Either symlink `SMS-UI → SMS-FE` or check out under the expected name before `make generate`.

## Local setup

1. `cp .env.example .env` and fill it in. Datastore URLs point at the tunnel's forwarded ports. Never commit `.env` (`*.env` is gitignored).
2. `make tunnel-up` (`scripts/tunnel.sh start`) forwards the server's loopback datastores: Postgres 15432, Redis 16380, ClickHouse 8123 and 9000 (the native port must stay 9000), and the API on 18080.
3. `make migrate-test` (goose on `TEST_DATABASE_ADMIN_URL`), `make clickhouse-migrate` (applies `db/clickhouse` to `sms_test`).
4. `go run ./cmd/control-api` with the `.env` loaded, or `make build` → `bin/control-api`.
5. `make seed` creates the fixture tenant (`go run ./cmd/seed-demo`; it needs `JWT_SIGNING_KEY` and the database URLs in the environment).

Do **not** start Postgres, ClickHouse or Redis on this machine. The one exception is the approved OrbStack copy of production for load and smoke tests: `scripts/local-stack.sh up|test|down|nuke` (`deploy/docker-compose.local.yml`, `deploy/local/`). It binds the same ports as the tunnel, so run one or the other. Its env file is `deploy/local/test.env` (`ENV_FILE=deploy/local/test.env make …`).

## Makefile targets

| Target | What it does |
|---|---|
| `build` | `go build -o bin/control-api ./cmd/control-api` |
| `vet` | `go vet ./...` |
| `test` | **The full suite.** `scripts/remote-test.sh "$(RUN)"`: cross-compiles every test binary here, ships them over SSH, runs them on the server against `sms_test` (Postgres), `sms_test` (ClickHouse) and Redis db 1 at low CPU and I/O priority. About 3 minutes. `RUN=<pattern>` narrows it. It refuses to run if the server's `test.env` lacks any of the four URLs. |
| `test-local` | Same suite from this machine through the tunnel (slow, 15 min timeout) |
| `test-race` | Suite under the race detector (local, 30 min timeout; `remote-test` cannot do `-race`) |
| `check` | `vet build test` |
| `generate` | `oapi-codegen -config oapi-codegen.yaml openapi/control.json`, a perl rename of the clashing `RcsVendor` constant to `FailureSourceRcsVendor`, `gofmt`, `go run ./cmd/gen-unimplemented`, `go build ./...` |
| `migrate-up` / `migrate-test` / `migrate-status` | goose against `DATABASE_ADMIN_URL` / `TEST_DATABASE_ADMIN_URL` |
| `clickhouse-migrate` | `scripts/clickhouse_migrate.py sms_test` with credentials from `scripts/clickhouse-env.py` |
| `tunnel-up` / `tunnel-down` / `db-setup` | SSH tunnel control |
| `seed` | `go run ./cmd/seed-demo` |
| `ui-test` | `seed`, then the frontend's Playwright specs against this backend (`UI_DIR ?= ../SMS-UI`, `SPEC=`) |
| `api-reference` / `verify-api-reference` | Generate or verify `docs/RELAY_BACKEND_API.md` from the contract and `key_scopes.go`. Note: the preamble `docs/api-reference-preamble.md` and the output file are not in the repo today. |

Every target that touches a datastore sources `.env` (`ENV := set -a && . ./$(ENV_FILE) …`). Without it, DB-backed tests `t.Skip` and the run is green while covering nothing (Makefile header comment).

## Tests

- 239 `_test.go` files with about 1,055 `func Test…`, mostly in `internal/api` (141 files), `internal/sending` (27), `internal/store` (20), `internal/connector` (18).
- DB-backed tests read `TEST_DATABASE_URL`, `TEST_DATABASE_ADMIN_URL`, `TEST_CLICKHOUSE_URL` and `REDIS_URL`, and **skip** when they are unset (e.g. `internal/sending/service_test.go:99`). CI has no datastores, so in CI only pure logic and compilation are actually tested. `make test` on the server is the real gate.
- `internal/api/testsupport_test.go` builds a `Server` against the test databases. Pure domain packages (`internal/domain/*`) test without I/O.
- `internal/store/tenant_isolation_test.go` proves RLS isolation; keep it green.
- Shell suites against a deployed API: `scripts/e2e-check.sh` (happy path plus UI), `scripts/chaos-check.sh` (adversarial: leaks, money corruption, floods), `scripts/audit-role-access.sh` (role matrix). `scripts/enum-check.py` and `field-coverage.py` compare the contract with responses.
- RCS carrier stubs for local testing: `scripts/rcs-stubs/` (Airtel, Vi).
- Load: `go run ./cmd/loadtest --n 100000 --operator-tps 1000` against the local stack only. The latest recorded figure is 12,044–13,733 msg/s on 2 CPU (commit `41f56a0`).

## Migrations

- Postgres: add `db/migrations/000NN_<what>.sql` with `-- +goose Up` / `-- +goose Down`. Grant to `sms_app`, enable and force RLS, and add a `tenant_isolation` policy plus any `app.operator` policy the console needs. Constraint vocabularies must match the contract enums.
- ClickHouse: add `db/clickhouse/0NN_<what>.sql`. It is applied by `scripts/clickhouse_migrate.py` in deploy and by `make clickhouse-migrate`. Make it idempotent (`IF NOT EXISTS`, `MODIFY TTL … SETTINGS materialize_ttl_after_modify = 0`).
- The deploy runs both **before** swapping the API. A failed migration leaves the old API serving. Write migrations the old binary can run against.

## Deploy

Push to `main`, and `.github/workflows/deploy.yml` deploys (see WORKFLOWS.md, section 9). After it finishes, confirm the run succeeded and that `https://srv2130239.hstgr.cloud/healthz` reports the pushed commit, then exercise the change against the public API (rule 2 in `CLAUDE.md`). First-time server setup (`/opt/relay-test/.env`, `api.env`, roles, databases) is manual; `deploy/api.env.example` documents every key. nginx config (`deploy/nginx/relay-api.conf`) is installed by hand, never by the workflow.

## Environment variables (names only)

Read by `internal/platform/config/config.go` unless noted. Required: `DATABASE_URL`, `REDIS_URL`, `JWT_SIGNING_KEY`.

| Group | Variables |
|---|---|
| Datastores | `DATABASE_URL`, `DATABASE_ADMIN_URL`, `CLICKHOUSE_URL` (credentials in the URL userinfo; native port derived as host:9000), `REDIS_URL` |
| Process | `CONTROL_API_ADDR` (default `:8080`), `LOG_LEVEL`, `APP_ENV`, `PPROF_ADDR` (main.go), `SERVER_LOG_SPILL_DIR` (main.go), `RECEIPT_LOG_DIR`, `SEND_JOURNAL_DIR` (set-but-empty disables), `CAMPAIGN_CONCURRENCY` |
| Auth & safety | `JWT_SIGNING_KEY`, `SIGNUP_INVITE_CODE`, `ENABLE_DEV_ENDPOINTS`, `OPERATOR_IP_ALLOWLIST`, `TRUSTED_PROXY_CIDRS`, `BFF_CLIENT_IP_TOKEN` (≥ 32 bytes), `METRICS_TOKEN` (main.go), `ABUSE_IP_PER_MINUTE`, `ABUSE_TOKEN_PER_MINUTE`, `ABUSE_KEY_PER_MINUTE`, `ABUSE_IGNORE_CIDRS`, `SEND_RATE_PER_SECOND` |
| SMS / SMPP | `CONNECTION_ENCRYPTION_KEY` (base64 32 bytes; also seals RCS and webhook secrets), `SMPP_ENVIRONMENT` (`live`/`test`), `DLT_TM_CHAIN`, `DND_MODE` (`deny`/`operator`/`ncpr`), `ALLOW_GREY_ROUTES`, `APPROVED_LINK_COUNTRIES` |
| RCS | `RCS_VENDOR`, `RCS_AIRTEL_BASE_URL`, `RCS_AIRTEL_AUTH_TOKEN`, `RCS_AIRTEL_CUSTOMER_ID`, `RCS_AIRTEL_SUBACCOUNT_ID`, `RCS_VI_BASE_URL`, `RCS_VI_TOKEN_URL`, `RCS_VI_CLIENT_ID`, `RCS_VI_CLIENT_SECRET`, `RCS_GOOGLE_BASE_URL`, `RCS_GOOGLE_SERVICE_ACCOUNT_FILE`, `RCS_GOOGLE_WEBHOOK_CLIENT_TOKEN`, `RCS_WEBHOOK_TOKEN`, `RCS_WEBHOOK_IP_ALLOWLIST` |
| WhatsApp (main.go) | `META_APP_ID`, `META_APP_SECRET`, `META_EMBEDDED_SIGNUP_CONFIG_ID`, `META_GRAPH_API_VERSION` (default `v21.0`), `META_WEBHOOK_VERIFY_TOKEN`, `WHATSAPP_ONBOARDING_CAP` |
| Email | `SES_REGION` (main.go); `SES_CREDENTIALS`, `SES_EVENT_DESTINATION`, `SES_CONFIGURATION_SET_PREFIX`, `EMAIL_WEBHOOK_SIGNING_SECRET` are reported by name and presence only (`internal/api/channels.go:49`); `RESEND_API_KEY`, `MAIL_FROM`, `APP_BASE_URL` (the frontend's origin) |
| Links & media | `LINK_BASE_URL`, `LINK_DOMAIN_TARGET`, `MEDIA_ROOT`, `MEDIA_SIGNING_KEY`, `MEDIA_BASE_URL` (all three media keys or uploads are off) |
| Tests | `TEST_DATABASE_URL`, `TEST_DATABASE_ADMIN_URL`, `TEST_CLICKHOUSE_URL`, `LINK_SCALE` (`internal/store/campaign_links_scale_test.go`) |
| UAT probe | `SMPP_USER`, `SMPP_PASS`, `SMPP_BIND`, `SMPP_SYSTEM_TYPE`, `SMPP_CARRIER` (`cmd/smpp-uat-probe`) |
| Server `.env` (compose) | `PG_SUPERUSER_PASSWORD`, `CLICKHOUSE_PASSWORD`, `SMS_APP_PASSWORD`, `SMS_MIGRATOR_PASSWORD` |

## Pitfalls

- **Generated code**: never edit `internal/gen/api/control.gen.go` or `internal/api/unimplemented.go`. Change the frontend contract and run `make generate`. The embedded spec must stay byte-equal to the frontend's `openapi.json`. That is why the `RcsVendor` clash is fixed by perl after generation, not in the contract.
- **Route order**: hand-mounted routes are registered *after* the generated ones in `NewRouter` (`internal/api/server.go:460`), so they win. Registering them before would silently bring back 501 stubs.
- **Unknown JSON fields**: `encoding/json` drops them silently. If a route's schema says `additionalProperties: false`, add it to the `rejectUnknownFields` map in `internal/api/server.go:379`. Keys there use `{id}` for *every* UUID segment (`…/payments/{id}/void`).
- **Silent skips**: a DB test with no URLs passes. Use `make test`, which refuses to run without them.
- **Booleans**: `ENABLE_DEV_ENDPOINTS` and `ALLOW_GREY_ROUTES` accept true/1/yes/on and false/0/no/off. Anything else stops startup.
- **`JWT_SIGNING_KEY` is required but nothing reads it**: sessions are opaque hashed tokens. Leave it set, or config fails.
- **`.env.example` drift**: it sets `DND_REGISTER=none`, which the code does not read (the variable is `DND_MODE`), and leaves out most RCS, media, link and abuse keys. `deploy/api.env.example` is the fuller reference.
- **Encryption key rotation**: changing `CONNECTION_ENCRYPTION_KEY` makes every stored bind, RCS and webhook secret unreadable. Re-enter them afterwards.
- **`SMPP_ENVIRONMENT`**: a second server sharing the database must use `test`, or two processes bind the same operator account.
- **RCS agent identity is per customer**: `RCS_AIRTEL_AGENT_ID` and `RCS_VI_BOT_ID` are deliberately ignored if present (`cmd/control-api/main.go:286`).
- **Redis is optional**: the API boots without it and rate limits and frequency caps degrade open. Do not make a send depend on Redis.
- **ClickHouse is required for sending**: with no ClickHouse there is no send path (`rawSendingService` returns nil), but the API stays up and `/healthz` stays 200.
- **Money**: never update or delete `wallet_ledger` rows. Post a compensating entry. A hold is a `charge` row and its release is a `refund` row.
- **Comments are specifications**: most functions carry a comment explaining the incident that shaped them. Read it before simplifying the code.
