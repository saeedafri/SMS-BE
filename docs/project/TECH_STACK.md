# Tech stack

## Language and toolchain

- **Go 1.26.12** (`go.mod`). The version is pinned to a patched toolchain on purpose; CI runs `govulncheck` and a known reachable vulnerability stops the deploy (`.github/workflows/deploy.yml`, commit `515ae03`).
- Module path: `github.com/saeedafri/sms-be`.
- Release binaries are built with `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 -trimpath -ldflags="-s -w -X main.commit=$GITHUB_SHA"`. `/healthz` reports `main.commit`.
- Code generation: **oapi-codegen v2.8.0** (`oapi-codegen.yaml`: models, chi-server, strict-server, embedded-spec, skip-prune) writes `internal/gen/api/control.gen.go` (about 48k lines). Then `cmd/gen-unimplemented` writes `internal/api/unimplemented.go`. Run both with `make generate`.
- Migrations: **goose v3.22.1** for Postgres (`db/migrations`, 105 files at `b597a22`). ClickHouse migrations are plain SQL files applied by `scripts/clickhouse_migrate.py` (`db/clickhouse`, 17 files; `015_zstd_codecs.sql` puts ZSTD on every column).

## Direct Go dependencies (`go.mod`)

| Module | Version | Used for | Where |
|---|---|---|---|
| `github.com/go-chi/chi/v5` | v5.3.1 | HTTP router and middleware (`RequestID`, `Recoverer`) | `internal/api/server.go`, generated routes |
| `github.com/oapi-codegen/runtime` | v1.6.0 | Runtime helpers for generated code (param binding, `openapi_types`) | `internal/gen/api`, `internal/api/*` |
| `github.com/getkin/kin-openapi` | v0.146.0 | Reads the embedded spec to enforce closed enums on query strings | `internal/api/query_enums.go` |
| `github.com/jackc/pgx/v5` | v5.10.0 | Postgres driver and `pgxpool` (tenant pool, operator pool, admin pool) | `internal/store/*`, `internal/sending/*` |
| `github.com/ClickHouse/clickhouse-go/v2` | v2.48.0 | ClickHouse over the **native protocol** (port 9000; the URL is written as `http://…:8123/db`, see `internal/store/clickhouse.go:15`) | `internal/store/clickhouse*.go`, `message_writer.go`, `server_log.go` |
| `github.com/redis/go-redis/v9` | v9.22.0 | Abuse guard, login limits, per-tenant send rate, frequency caps, SSE pub/sub | `internal/api/abuse_guard.go`, `login_limit.go`, `send_ratelimit.go`, `events.go`, `internal/sending/frequency_cap.go` |
| `github.com/linxGnu/gosmpp` | v0.3.1 | SMPP 3.4 client for operator binds; also the fake SMSC in the load test | `internal/connector/smpp.go`, `cmd/loadtest/smsc.go`, `cmd/smpp-uat-probe` |
| `github.com/google/uuid` | v1.6.0 | IDs everywhere | everywhere |
| `github.com/pquerna/otp` | v1.5.0 | TOTP MFA (tenant users and operators) | `internal/domain/auth/totp.go` |
| `github.com/boombuler/barcode` | (pseudo-version) | QR code for TOTP enrolment | `internal/domain/auth/totp.go` |
| `golang.org/x/crypto` | v0.55.0 | `argon2` (argon2id) password hashing | `internal/domain/auth/credentials.go:34` |
| `golang.org/x/term` | v0.45.0 | Reading passwords without echo in the CLI | `cmd/operator-admin` |
| `github.com/twmb/franz-go` | v1.22.4 | Kafka client for the bus (`BUS_DRIVER=kafka`; **off in production**, shadow copy of settled messages only); `pkg/kfake` runs an in-memory cluster in tests | `internal/bus/kafka.go`, `cmd/control-api/multinode.go` |

Standard-library pieces carry a lot of weight: `log/slog` (JSON logging), `crypto/aes` GCM (`internal/platform/secrets`, bind passwords and other secrets at rest), `crypto/hmac` SHA-256 (webhook signatures, signed media URLs), a hand-written AWS SigV4 PUT (`internal/platform/s3put`, no AWS SDK), `net/http/pprof` (behind `PPROF_ADDR`).

Session tokens are opaque random strings stored as SHA-256 hashes (`auth.HashToken`, `internal/domain/auth/credentials.go:106`). There are **no JWTs**, even though `JWT_SIGNING_KEY` is a required variable (see DEVELOPMENT.md, "Pitfalls").

## Datastores

| Store | Version (deploy) | Role | Accessed by |
|---|---|---|---|
| **PostgreSQL** | `postgres:16-alpine` | System of record: tenants, users, compliance, wallet ledger, campaigns, contacts, connections, config. Row-level security per tenant. | `internal/store` only (plus raw SQL in a few `internal/api` dev and operator paths and `cmd/*`) |
| **ClickHouse** | `clickhouse/clickhouse-server:24.8-alpine`, memory 2 GB, `deploy/clickhouse-limits.xml` | Message log (`messages`, ReplacingMergeTree), `message_events`, `email_events`, `campaign_counts` (SummingMergeTree plus MV), `message_refs` (EmbeddedRocksDB, carrier ref to message), `server_log` (every log line, kept one year) | `internal/store/messages.go`, `message_writer.go`, `analytics*.go`, `server_log.go`; `internal/sending` |
| **Redis** | `redis:7-alpine`, 128 MB, `allkeys-lru`, no persistence | Hot counters and pub/sub only. Never the record: when it is down, rate limits degrade open and frequency caps let messages through. | `internal/api`, `internal/sending/frequency_cap.go` |
| **Local disk** (`/var/lib/relay` volume) | — | Receipt log (`RECEIPT_LOG_DIR`), send journal (`SEND_JOURNAL_DIR`), server-log spill (`SERVER_LOG_SPILL_DIR`), uploaded media (`MEDIA_ROOT`) | `internal/sending/receipt_log.go`, `send_journal.go`, `internal/store/server_log.go`, `internal/platform/mediastore` |

## Carriers and external APIs

| Integration | Protocol / auth | Code | Reference docs in repo |
|---|---|---|---|
| Indian operators over **SMPP** (Airtel, VIDEOCON and others configured as `connections`) | SMPP 3.4 binds (transmitter, receiver or transceiver), DLT TLVs 0x1400/0x1401/0x1402, per-bind TPS and window | `internal/connector/smpp.go`, `internal/api/connections.go`, `connection_protocol.go` | `docs/videocon-submit-0x809.pcap` (a captured submit) |
| **Airtel IQ RCS** | Static Basic credential; customer and sub-account ids | `internal/connector/rcs_airtel.go` | `docs/Airtel IQ - RCS API Documentation.pdf`, `docs/rcs-carrier-integration.md` |
| **Vi RBM** | OAuth client credentials, token cached (the token endpoint allows 60 per minute) | `internal/connector/rcs_vi.go` | `docs/ViRBM_RCS_APIs_Ver_9.pdf` |
| **Jio JBM** | Client id and secret per assistant (per brand), tokens cached per assistant | `internal/connector/rcs_jio.go` | `docs/Jio_JBM_API_reference.md`, `docs/Jio Business Messaging … v2.3.pdf`, JBM PDFs |
| **Google RBM** | Service-account JSON (`RCS_GOOGLE_SERVICE_ACCOUNT_FILE`); for testing on invited handsets | `internal/connector/rcs_google.go` | — |
| **Trustsignal (resold as Sigmo)** | Aggregator reaching every Indian operator | `internal/connector/rcs_trustsignal.go` | `docs/RCS_GO_LIVE_TRUSTSIGNAL.md`, `docs/TRUSTSIGNAL_REQUIREMENTS.pdf` |
| RCS webhooks (all vendors) | Token in URL path plus optional IP allowlist; Google signs with a client token | `internal/connector/rcs_webhook.go`, `internal/api/carrier_webhooks.go` | — |
| **Meta WhatsApp Cloud API** | Embedded Signup; app secret signs the webhook | Interface `connector.WhatsAppProvider`; only `FakeWhatsApp` exists | `docs/BACKEND_REPLY_2026-11-23_WP4.md` |
| **Amazon SES** (tenant email) | — | Interface `connector.EmailProvider`; only `FakeEmail` exists | `docs/BACKEND_REPLY_2026-11-23_WP3.md` |
| **Resend** (system email: verification, reset, invites, alerts, reports) | HTTPS API key `RESEND_API_KEY`; logs instead of sending when empty | `internal/mailer/mailer.go` | — |
| Tenant **S3** bucket (report export) | SigV4 PUT with the tenant's credentials | `internal/platform/s3put`, `internal/api/report_s3.go` | — |
| Customer webhooks; WebEngage, MoEngage, CleverTap formats | HMAC-SHA256 signature; SSRF guard at dial time | `internal/webhook`, `internal/api/webhook_emit.go`, `webhook_integrations.go` | — |
| Payment gateway | `billing.PaymentGateway`; default `ManualGateway` (bank transfer, operator credits the wallet) | `internal/domain/billing/gateway.go`, `internal/api/wallet.go:19` | — |
| HLR/MNP number lookup | `connector.LineLookup`; vendor not chosen, `Server.Lookup` is nil | `internal/connector/lookup.go`, `internal/api/lookups.go` | — |
| DND (NCPR) register | `sending.DNDRegister`; `DND_MODE` = deny, operator or ncpr (ncpr has no client and refuses like deny) | `internal/sending/dnd.go`, `cmd/control-api/main.go:547` | — |

## Infrastructure

- **One server**: Hostinger VPS (details in the repo-root `CLAUDE.md`). Docker compose project `relay-test` in `/opt/relay-test` (`deploy/docker-compose.yml`) with four containers: `relay-test-api`, `relay-test-postgres`, `relay-test-clickhouse`, `relay-test-redis`. All bind to loopback only.
- **nginx** on the host terminates TLS (certbot) and proxies to `127.0.0.1:8080` (`deploy/nginx/relay-api.conf`). It has rate zones `relay_auth` (10 r/s per IP on login, signup and reset routes) and `relay_api_by_key` / `relay_conn_by_key` (30 r/s per IP for everything else; requests carrying an `sk_live_`/`sk_test_` key are exempt, because the API limits keys itself), returns 403 for `/v1/dev/` and `/metrics`, and has its own logrotate (`deploy/nginx/relay-api.logrotate`).
- **API image**: `alpine:3.20`, non-root user `relay`, contains `control-api`, `seed-demo`, `operator-admin` and `db/` (`deploy/Dockerfile`). `GOMEMLIMIT=1200MiB`, `GOGC=200`, `stop_grace_period: 60s`.
- **Backups**: `relay-backup.timer` and `relay-backup.service` run `deploy/relay-backup.sh` nightly (Postgres dump, ClickHouse message log, media). Each deploy also takes a `pg_dump` before migrating and keeps the last 14.
- **CI/CD**: GitHub Actions. See WORKFLOWS.md, "CI/CD and deploy".
- **Local production copy**: `scripts/local-stack.sh` plus `deploy/docker-compose.local.yml` on OrbStack (2 CPU / 8 GB), for load tests only (`cmd/loadtest`).
- Frontend (separate repo) is deployed on Vercel. `BFF_CLIENT_IP_TOKEN` lets its server forward the real user IP (`deploy/api.env.example`).
