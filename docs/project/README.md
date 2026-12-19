# SMS-BE (Relay backend): project documentation

Written 2026-12-19 from the code at commit `41f56a0` (branch `main`). These files describe what the code does. Where an older document disagrees, the code wins and the disagreement is listed under "Doc drift" below.

## Files in this folder

| File | Read it for |
|---|---|
| [OVERVIEW.md](OVERVIEW.md) | What Relay is, who uses it, the Indian A2P/DLT domain, every capability, channel status |
| [TECH_STACK.md](TECH_STACK.md) | Go version, every module and what uses it, datastores, carriers and external APIs, infrastructure |
| [ARCHITECTURE.md](ARCHITECTURE.md) | Binaries, package layering (mermaid), key interfaces, concurrency and workers, auth and tenancy, observability, error handling |
| [WORKFLOWS.md](WORKFLOWS.md) | Message send lifecycle, DLR settlement, campaigns, DLT onboarding, RCS agent and template onboarding, wallet and billing, inbound, webhooks, CI/CD and deploy (sequence diagrams) |
| [DATA_MODEL.md](DATA_MODEL.md) | Every Postgres table by domain with the files that use it, ClickHouse tables, Redis keys, on-disk state |
| [API_REFERENCE.md](API_REFERENCE.md) | All 267 contract operations plus 26 hand-mounted routes: method, path, handler `file:line`, purpose |
| [DEVELOPMENT.md](DEVELOPMENT.md) | Setup, Makefile targets, tests, migrations, deploy, env var names, pitfalls |
| [CODE_MAP.md](CODE_MAP.md) | Package and file map, and a "where to change X" table |

The repo-root `CLAUDE.md` holds the owner's mandatory rules at the top and a condensed "Project knowledge" section below them.

## Pre-existing documentation worth reading

| Path | What it is |
|---|---|
| `STATUS.md` | Owner's "what is true, what is not" report: test results, deployment, defects found, open gaps. Measured 2026-08-17. |
| `docs/rcs-carrier-integration.md` | Airtel IQ and Vi RBM integration design (auth, capability, templates, webhooks) |
| `docs/RCS_GO_LIVE_TRUSTSIGNAL.md` | Steps to send the first RCS message through Trustsignal (Sigmo) |
| `docs/Jio_JBM_API_reference.md` | Jio JBM API extracted from the supplied Postman collection |
| `docs/BACKEND_REPLY_2026-11-23_*.md` | Backend replies to the frontend's work packages: intake, status, WP-S (security), WP1 channel truth, WP2 failure reasons, WP3 email on SES, WP4 WhatsApp Cloud API, WP5 RCS carousels, WP6 SMS (approved links, quiet hours, link domains, lookup, DND) |
| `docs/HANDOFF_TO_UI_2026-11-24_backend-handoff-batches.md` | Handoff to the UI team: WP-S and WP1–WP6 built |
| `docs/HANDOFF_TO_UI_2026-11-27_api-on-hostinger.md`, `…_api-https-address.md` | API moved to Hostinger; its HTTPS address |
| `docs/frontend-handoff/CONTRACT_DELTA.md` | What the frontend's `openapi.json` had that the backend build did not (at the time written) |
| `docs/market-research/00-README.md` … `09-build-plan.md` | Relay as built (16 Oct 2026), global and regional competitors, channel and compliance requirements, REA API and web teardowns, gap analysis, build plan |
| `docs/superpowers/plans/2026-08-13-stage-0…3-*.md` | Original implementation plans: foundation, identity and tenancy, compliance spine, money |
| `docs/superpowers/plans/2026-12-11-phase8g-white-label.md` | White-label (branding) backend plan, ask 95 |
| `scripts/rcs-stubs/README.md` | Local Airtel and Vi RCS stubs |
| Carrier PDFs in `docs/` | Airtel IQ RCS API, Vi RBM APIs v9, RCS Template Management API, Jio Business Messaging guide v2.3, JBM onboarding and product guides, Trustsignal requirements |
| `docs/UBM - Messaging -v3.0.postman_collection` | Zipped Postman collection (Jio/UBM); credentials are `{{variables}}` |
| `docs/videocon-submit-0x809.pcap` | Packet capture of a VIDEOCON SMPP submit (TLV debugging) |
| `videos/DEEP_0[1-5]_*.mp4` | Recorded deep dives: architecture, auth, multi-tenancy and RLS, send gate and state machine, wallet and ledger |

## Doc drift (older docs vs code, 2026-12-19)

| Document says | Code shows |
|---|---|
| `STATUS.md`: "implements all 151 operations"; `cmd/control-api/main.go` and `internal/api/server.go` comments say 151 | The embedded contract has **267** operations, all with handlers (`RequestVoiceCall` answers 501 on purpose) |
| `STATUS.md` "Backend gaps": the public send API and DLR ingest are "Not built" | `POST /v1/messages` with API keys, the coalescer, send journal, SMPP receipt settlement and RCS webhooks all exist |
| `STATUS.md`: ClickHouse 26.8, "12 packages" | `deploy/docker-compose.yml` runs `clickhouse-server:24.8-alpine`; about 30 Go packages |
| `CLAUDE.md` rule 1 and `oapi-codegen.yaml`: the frontend is at `../SMS-UI` | This machine has `../SMS-FE`; `openapi/control.json` is a dangling symlink here |
| The frontend's `openapi.json` (in `../SMS-FE`) | Declares 367 operations; the backend's embedded copy has 267, so about 100 newer operations (reseller, consent forms, canned replies, import uploads, operator labels, route pins, …) are not generated here yet |
| `docs/BACKEND_REPLY_*_WP3.md` / `WP4.md`: Email on SES, WhatsApp on Meta Cloud API | Only `FakeEmail` and `FakeWhatsApp` providers exist; both channels report `sandbox` mode |
| `.env.example`: `DND_REGISTER=none` | The code reads `DND_MODE` |
| `Makefile` `api-reference` target | Its preamble `docs/api-reference-preamble.md` and output `docs/RELAY_BACKEND_API.md` are not in the repo |
| `JWT_SIGNING_KEY` is required by config | Nothing reads it; sessions are opaque hashed tokens |
