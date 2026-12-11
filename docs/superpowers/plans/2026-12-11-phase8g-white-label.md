# Phase 8G (backend): white-label, ask 95

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Branding gains an email sender name, an SMS sender name and a certificate state for its verified domain, and the public lookup also answers by the request's own host.

**Architecture:** The five branding routes are hand-mounted (`internal/api/branding.go`) and write maps, so the new fields need no regeneration. One migration adds four columns to `tenant_branding`. The certificate state is read with the link-domain checker (`connector.DomainChecker.ServesHTTPS`), which this phase hardens with the webhook dial guard.

**Tech Stack:** Go, chi, pgx, goose; tests through `newSendHarness` against the test databases (`make test`).

**Spec:** SMS-UI `docs/superpowers/plans/2026-12-07-phase8-index.md`, section "Ask 95: white-label" (UI upstream `53eba3a2`). The frontend has not yet written 8G: `openapi.json` has none of these fields. Field names follow the index text; the contract delta is reconciled when the frontend publishes 8G and we regenerate (8H).

## Measured (11 Dec 2026, before any change)

- Branding exists: migration `00078`, store `internal/store/branding.go`, handlers `internal/api/branding.go`, tests `internal/api/branding_test.go`. TXT verification exists; certificates do not.
- `PUT /v1/branding` replaces every column: an omitted field is written NULL, although `BrandingInput` says "Any subset of these fields". With two new fields, an old-shape PUT would wipe them, so T1 fixes this.
- `GET /v1/branding/public` reads `?host=` only.
- No tenant hierarchy anywhere in the backend (no `parent_id`, `kind`, reseller). The generated code predates the frontend's 8A to 8F contract.
- `sender_not_approved` exists only as a message refusal code; no HTTP 422 uses it.
- The certificate precedent is link domains: `ServesHTTPS` is a TLS handshake that verifies the name, with no dial guard.

## Global Constraints

- `emailFromName`: 1..80 characters after trimming; blank or null clears.
- `smsSenderName`: an approved SMS sender id of the same tenant, else 422 code `sender_not_approved`. It is stored with the sender's own spelling of the header.
- `certificateState`: `pending | issued | failed`. `certificateState` and `certificateCheckedAt` appear only once the domain is verified.
- Error bodies use `writeError(w, status, code, message)`. The codes are `validation_failed` and `sender_not_approved`.
- Never commit Claude attribution. Push to `main` only after `make test` passes; then verify live at https://srv2130239.hstgr.cloud.

## Left out, on purpose

- **"A reseller's brand applies to its clients, never a sibling's."** The backend has no tenant hierarchy until ask 87 (8A) is built. The public lookup already resolves one host to one tenant, so a sibling's brand is never served. Inheriting from a parent is built with the hierarchy.
- **Using the two names when sending.** The index asks only for the fields. The platform mailer has one `From`, and no tenant has a default SMS sender. Wiring either in is a later ask.
- **Issuing certificates.** Nothing here issues one; the state reports what the domain actually serves.

## Review Focus

1. A PUT carrying only `displayName` keeps the domain, its verification and both new names: tested in T1.
2. `smsSenderName` naming another tenant's approved sender, a pending one, or a WhatsApp sender with the same header gets 422 `sender_not_approved`: tested in T1.
3. A verified domain whose A record points at 127.0.0.1 or 10/8 is never dialled. `connector` refuses it, so the state stays `pending`: tested in T2.
4. Changing the domain drops the certificate state with the verification: tested in T2.
5. A request with no `?host=` on a verified custom domain's own Host gets that brand. A Host with a port still matches, and an unverified Host gets a 404: tested in T3.

---

### Task 1: emailFromName, smsSenderName, and PUT keeps what it is not sent

**Files:**
- Create: `db/migrations/00088_branding_names_and_certificate.sql` (all four columns, incl. T2's)
- Modify: `internal/store/branding.go`, `internal/store/compliance.go` (one lookup), `internal/api/branding.go`
- Test: `internal/api/branding_test.go`

**Interfaces:**
- Produces: `store.Branding` gains `EmailFromName, SMSSenderName *string`, `CertificateState *string`, `CertificateCheckedAt *time.Time`.
- Produces: `store.ApprovedSMSHeader(ctx, pool, id Identity, header string) (string, bool, error)` returns the stored header that matches case-insensitively, with channel `sms` and status `approved`, under `WithTenant`.

- [ ] **Step 1: Write the failing tests**
  - `TestBrandingNamesAreStoredAndChecked`:
    - PUT `emailFromName: "  Acme Alerts "` returns `"Acme Alerts"`.
    - 81 characters gets 422 `validation_failed`, with a message naming `emailFromName`.
    - With an approved SMS sender `ACMEOT` seeded (`seedNamedSender`), `smsSenderName: "acmeot"` returns `"ACMEOT"`.
    - Each of these gets 422 with code `sender_not_approved`: a `pending_review` SMS `ACMEPD`, an approved `whatsapp` `ACMEWA`, another tenant's approved SMS `OTHRAP`, and an unknown `NOSUCH`.
    - GET returns both names.
  - `TestBrandingPutKeepsFieldsItIsNotSent`:
    - Full PUT plus both names, then verify the domain (TXT stub).
    - Then PUT `{"displayName":"New"}`. GET: displayName `New`; customDomain, `domainVerified: true`, emailFromName and smsSenderName unchanged.
    - Then PUT `{"emailFromName":null}` clears only that one.
- [ ] **Step 2: Run** `make migrate-test` then `make test RUN='TestBranding'` and make sure both new tests FAIL for the right reason (fields absent; the subset PUT wipes the domain).
- [ ] **Step 3: Migration 00088:**
  - `email_from_name text CHECK (NULL or length 1..80)`
  - `sms_sender_name text`
  - `certificate_state text CHECK (NULL or IN ('pending','issued','failed'))`
  - `certificate_checked_at timestamptz`
  - Down drops them.
- [ ] **Step 4: Store and handler.**
  - Add the columns to `brandingColumns`, `scanBranding` and `SaveBranding`.
  - `putBranding` reads the body once. It runs the strict decode on it (unknown keys still 422) and also decodes it into `map[string]json.RawMessage` to see which keys are present. It starts from the stored branding and replaces only the keys present; an explicit null or blank clears.
  - `checkBranding` adds the `emailFromName` bound.
  - The sender check uses `ApprovedSMSHeader` and runs after the 422 field checks.
  - `brandingOut` adds `emailFromName` and `smsSenderName`.
- [ ] **Step 5: Run** `make test RUN='TestBranding|TestACustomDomain|TestOneDomain'` and expect PASS (old branding tests too).
- [ ] **Step 6: Commit** `feat(branding): email and SMS sender names; a PUT keeps the fields it is not sent (ask 95)`

### Task 2: certificate state of the verified domain

**Files:**
- Modify: `internal/webhook/webhook.go` (export `RefuseInternal`), `internal/connector/domain_check.go` (dial through it), `internal/store/branding.go`, `internal/api/branding.go`
- Test: `internal/api/branding_test.go`, `internal/connector/domain_check_test.go` (create)

**Interfaces:**
- Consumes: T1 columns. `Server.Domains` (`connector.DomainChecker`, nil = `NetDomainChecker`) via `s.domainChecker()`.
- Produces: `store.SaveCertificateCheck(ctx, pool, id Identity, state string, checkedAt time.Time) error`.

- [ ] **Step 1: Write the failing tests**
  - `TestCertificateStateFollowsWhatTheDomainServes` (fake `fakeDomains{https:false}`):
    - Before verification, GET has no `certificateState` key.
    - verify-domain answers `certificateState: "pending"` and a `certificateCheckedAt`.
    - With `https:true`, verify-domain answers `"issued"`.
    - When the stored `domain_verified_at` and `certificate_checked_at` are moved back 73 h (admin pool) and `https:false`, GET answers `"failed"`.
    - Changing `customDomain` removes both keys.
  - `TestDomainDialerRefusesInternalAddresses` (internal test in `connector`): the package dialer `domainDialer` used by `ServesHTTPS` has a `Control` that returns an error for `127.0.0.1:443` and `10.0.0.1:443`, and nil for `93.184.216.34:443`.
- [ ] **Step 2: Run** them and make sure they FAIL.
- [ ] **Step 3: Implement.**
  - `func (s *Server) checkCertificate(ctx, identity, b *store.Branding)` is called by verify-domain after a pass, and by GET when the domain is verified and the check is stale.
  - Stale means `certificate_checked_at` is NULL, or older than 10 min while not `issued`, or older than 24 h while `issued`.
  - State: `issued` if `ServesHTTPS`; else `failed` once `domain_verified_at` is more than 72 h old; else `pending`. The dial has a 5 s timeout.
  - `SaveBranding` and `MarkDomainVerified` clear both certificate columns when the domain changes or is re-verified.
  - `brandingOut` adds `certificateState` and `certificateCheckedAt` only when verified; a verified domain not yet checked shows `pending`.
  - The `ServesHTTPS` dialer gets `Control: webhook.RefuseInternal`.
  - `// ponytail:` the check runs inline on GET at most every 10 min per tenant; a worker if GET latency matters.
- [ ] **Step 4: Run** `make test RUN='TestCertificate|TestBranding|TestALinkDomain|TestDomainDialer'` and expect PASS.
- [ ] **Step 5: Commit** `feat(branding): certificate state of a verified domain; domain checks never dial internal addresses (ask 95)`

### Task 3: public branding by the request host

**Files:** Modify `internal/api/branding.go`; Test `internal/api/branding_test.go`

- [ ] **Step 1: Write the failing test** `TestPublicBrandingResolvesByRequestHost`:
  - A verified domain D, with the request `GET /v1/branding/public` (no query) and `req.Host = D+":443"`, gets 200 and the brand.
  - The same with an unverified domain gets 404.
  - With no query and Host `srv2130239.hstgr.cloud`, the answer is 404.
  - `?host=` still wins over Host.
  - The answer carries `Vary: Host`.
- [ ] **Step 2: Run** it and make sure it FAILS (404 for the first case).
- [ ] **Step 3: Implement:** when `host` is empty, use `r.Host` without its port (`net.SplitHostPort`, falling back to the raw value).
- [ ] **Step 4: Run** `make test RUN='TestPublicBranding|TestACustomDomain'` and expect PASS.
- [ ] **Step 5: Commit** `feat(branding): the public lookup answers by the request host (ask 95)`

### Task 4: reviews, full suite, push, live

- [ ] Code review and security review of `git diff 830c146..HEAD`, run in parallel. Fix every Critical and Important finding test-first; record the rest in this file under "Review".
- [ ] `go vet ./...`; `make test` (full suite) passes.
- [ ] Push `main`; confirm the deploy run is green and `/healthz` reports the commit.
- [ ] Live: as an Acme owner, PUT the two names, try a non-approved sender (422 `sender_not_approved`), then a subset PUT keeps the rest. Public lookup by `?host=` still 404s for an unverified domain.

## Review (11 Dec 2026, code + security, on 7a045a9..ab2fc03)

No critical. Fixed test-first (each new test mutation-checked):
- Body keys in another case (`DISPLAYNAME`) decoded but were not counted as sent: presence is now case-insensitive.
- Two partial PUTs at once could lose one: `EditBranding` locks the row and merges inside one transaction.
- `emailFromName` refuses control characters, U+2028/2029 and `< > " @`: it becomes the name in a From header.
- Concurrent reads all dialled, and verify-domain skipped the throttle: `ClaimCertificateCheck` lets one caller dial, never twice within 30 s per tenant (a new domain keeps the check time), every 10 min while pending or failed.
- One failed handshake could downgrade `issued`: `issued` is now final for that domain; a cancelled request saves nothing.
- The dial guard also refuses 192.0.0.0/24, 198.18.0.0/15, 240.0.0.0/4, NAT64, 6to4 and Teredo.
- `ApprovedSMSHeader` adds `tenant_id =` beside RLS and a stable order.

Recorded, not changed:
- Re-verifying restarts the 72 h window (intended: the proof is new).
- A sender revoked after it was saved stays in `smsSenderName`; nothing re-checks it.
- Deleting branding and starting over resets the 30 s floor (each round needs a TXT proof; nginx 30 r/s per IP bounds it).
- When `emailFromName` is first used to send, build the header with `mail.Address{Name: ...}`.
- A certificate lapsing after `issued` is not reported here; that is monitoring, not set-up state.
- No dedicated rate limit on `/v1/branding/public`; the nginx limit applies.
