# Workflows

Every flow below is traced from the code. File references are where to start reading.

## 1. Single message send (`POST /v1/messages`)

Entry: `SendMessage` (`internal/api/messages.go:203`). Auth is a session or an API key whose scope matches the sender's channel (`send:sms`, `send:rcs`, …; `sendScopeFor`). An `Idempotency-Key` header is honoured as a money control (`messages.go:215`). The per-tenant send rate (`SEND_RATE_PER_SECOND`) is checked in Redis (`internal/api/send_ratelimit.go`).

```mermaid
sequenceDiagram
    autonumber
    participant Client
    participant API as api.SendMessage
    participant CO as sending.Coalescer (per-tenant shard)
    participant SV as sending.Service (batch)
    participant PG as Postgres (HotCache in front)
    participant J as SendJournal (disk)
    participant GW as Connector (SMPPRouter / RCSRouter / sandbox)
    participant MW as store.MessageWriter → ClickHouse
    Client->>API: POST /v1/messages {senderId, to, body|templateId, variables}
    API->>CO: Service.Send → Coalescer.submit
    CO->>SV: sendMixedBatch(batch of concurrent sends)
    SV->>PG: sender, rate, template, tenant status (cached 2s), suppression, wallet balance
    SV->>SV: compliance.For(country) URL rules, normalise MSISDN, channel disposition (live / simulated / refused), DND, approved links, frequency cap (Redis)
    SV->>SV: messaging.Check(GateInput) — the gate
    alt refused by the gate
        SV->>MW: message row state=rejected, failure code, cost 0
        SV-->>Client: 422-style result with failure code
    else passes
        SV->>PG: wallet hold = ledger "charge" per tenant+currency (ErrInsufficientFunds → refused)
        SV->>MW: rows state=queued
        SV->>J: "accepted" entry, group fsync
        J-->>Client: answered (queued) — milliseconds
        SV->>J: "handed" entry
        SV->>GW: Submit(submissions)
        GW-->>SV: Receipt{Accepted, CarrierRef, ErrorCode}
        SV->>J: "verdicts"
        SV->>MW: state submitted/accepted (sent) or carrier_rejected + ref in message_refs
        SV->>PG: carrier rejection → ledger "refund" (release hold)
    end
```

The unbatched path `Service.sendOne` (`internal/sending/service.go:292`) applies the same numbered steps one message at a time, and its comments are the clearest spec of them:

1. resolve and approve the sender; 1a. country content rules (`compliance.For`); 2. normalise the recipient; 3. disposition and price (`billing.SegmentCount` on the *rendered* text × `PerSegmentMinor`; simulated costs 0); 4. gather gate inputs (template status, suppression, balance, tenant status, RCS agent, DND, unapproved link, email paused); 5. `messaging.Check` and then the frequency cap; 6. hold the money (`AppendLedgerEntry` type `charge`); 7. pick the route (`resolvePath` from the `routes` table), record `queued`, add the DLT ids, submit, record the outcome. A refusal or carrier rejection releases the hold right away.

Gate checks (`internal/domain/messaging/gate.go:13-111`): tenant suspended, channel unavailable, entity registration not approved, sender or template not approved, carrier template not approved, sender/template mismatch, suppressed, frequency capped, insufficient funds, invalid recipient, content not allowed, registered template required or body mismatch (DLT), outside the promotional window, DND blocked or check unavailable, URL not whitelisted, email sending paused, WhatsApp onboarding incomplete, RCS agent not resolved, unresolved variables.

Message states (`internal/domain/messaging/state.go:39-56`):

```mermaid
stateDiagram-v2
    [*] --> queued
    queued --> submitting
    queued --> rejected: gate refusal
    queued --> expired: reconciler
    submitting --> submitted
    submitting --> rejected
    submitted --> accepted: carrier took it ("sent")
    submitted --> carrier_rejected
    submitted --> expired
    accepted --> delivered: handset DLR → CHARGE
    accepted --> undelivered: DLR failure → RELEASE
    accepted --> expired: no DLR in validity window → RELEASE
```

Money effect (`EffectOf`): `delivered` keeps the hold as the charge. `undelivered`, `rejected`, `carrier_rejected` and `expired` post a `refund` ledger row. Contract statuses: queued/submitting → `queued`, submitted/accepted → `sent`, `delivered`, `rejected`, the rest → `failed` (`ContractStatus`).

Test sends (`POST /v1/messages/test`, `internal/api/test_send.go`) and test API keys on a sandbox channel are *simulated*: nothing reaches a carrier and nothing is billed.

## 2. Delivery receipts (DLR) and settlement

```mermaid
sequenceDiagram
    autonumber
    participant OP as Operator SMSC
    participant B as SMPPBind (connector/smpp.go)
    participant RL as ReceiptLog (disk)
    participant ST as Settler
    participant SV as Service.settle
    participant CH as ClickHouse (message_refs, messages, message_events)
    participant PG as Postgres wallet_ledger
    participant WH as webhook workers
    OP->>B: deliver_sm (receipt text id/stat/err)
    B->>B: parseDeliveryReceipt
    B->>RL: Append(carrier, report, ack)
    RL->>RL: group append + fsync
    RL-->>B: ack → deliver_sm_resp sent to operator
    RL->>ST: Receipt(carrier, report)
    ST->>CH: resolve CarrierRef → (tenant, message) via message_refs (EmbeddedRocksDB)
    ST->>SV: settle batch
    SV->>SV: settlementFor(current, report), legal transition check
    SV->>CH: MessageWriter: new message version + event
    SV->>PG: undelivered → refund (release hold), delivered → keep charge
    SV->>WH: Settled → message.delivered / message.failed webhook
    SV->>SV: primary-leg failure on a campaign → fallbackAfterFailure (fallback leg)
    RL->>RL: segment deleted once every receipt in it settled
```

- Receipts are kept on disk (`RECEIPT_LOG_DIR`) until settled, and whatever remains is replayed at boot (`internal/sending/receipt_log.go:1-30`). Settling is idempotent.
- A `submit_sm_resp` that arrives after the send stopped waiting becomes a `LateSubmit` (`Service.ApplyLateSubmit`, `internal/sending/drain.go:91`).
- Inbound `deliver_sm` that is not a receipt is an inbound SMS (see section 7).
- **RCS**: carriers POST to `/v1/carrier-webhooks/rcs/{vendor}/{token}` (`internal/api/carrier_webhooks.go`). Each vendor's parser (`connector.ParseAirtelWebhook`, `ParseViWebhook`, `ParseJioWebhook`, `ParseTrustsignalWebhook`, `ParseGoogleWebhook`) produces an `RCSEvent`. Delivery events are matched by `store.FindMessageByCarrierRef`, then `Service.ApplyDeliveryReport`. Template events go to `store.ApplyCarrierTemplateStatus`.
- **Email / WhatsApp** events: `Service.ApplyEmailEvent` (`internal/sending/email.go:150`); Meta webhook in `internal/api/whatsapp.go`.
- **Sandbox**: the `delivery-drainer` loop (every 2 s) applies the sandbox's queued reports through the same code (`DrainSandboxReports`).
- **Silence**: the `reconciler` (every 15 min) expires messages with no report after `DefaultValidityWindow` and refunds them (`internal/sending/reconciler.go`). Silence is treated as failure, and failure is free.

## 3. Campaigns (bulk)

```mermaid
sequenceDiagram
    autonumber
    participant UI as Dashboard
    participant API as api.CreateCampaign (campaigns.go:224)
    participant CR as CampaignRunner (campaign_runner.go)
    participant SV as sending.LaunchCampaign (campaign.go:230)
    participant PG as Postgres
    participant GW as Connectors
    UI->>API: POST /v1/campaigns/estimate → EstimateCampaign (segment range, cost, cap clipping)
    UI->>API: POST /v1/campaigns {list, sender, template, fallback?, schedule?, quietHours?, drip?}
    alt scheduled
        API->>PG: status=scheduled
        Note over API: campaign-scheduler loop (30s) → LaunchDueCampaigns
    else now
        API->>PG: status=queued
        API->>CR: launchInBackground (up to CAMPAIGN_CONCURRENCY at once)
    end
    CR->>SV: LaunchCampaign
    SV->>PG: status=sending, resolve each leg once (sender, rate, template, DLT ids)
    loop page of 500 contacts (index-ordered chunks), next page prepared while this one sends
        SV->>SV: cap cut (always_send first, then least recently carried), withheld rows
        SV->>SV: assignLegs per recipient (RCS capability / render → primary or fallback)
        SV->>SV: gate per recipient, running wallet balance, daily ceiling
        SV->>PG: one wallet hold per page
        SV->>GW: one Submit per leg per page
        SV->>PG: cursor saved (resume point)
    end
    SV->>PG: status=sent / failed, notifier → SSE + campaign.completed webhook
```

- Pause, resume, cancel and halt: `internal/api/campaigns.go`, `campaign_halt.go`. Drip settings: `campaign_drip.go`. Quiet hours: `internal/domain/compliance/quiet_hours.go`.
- Crash safety: shutdown stops between pages with the cursor saved; `ResumeOrphanedCampaigns` at boot continues them; `ReconcileStuckCampaigns` lands campaigns stuck at `sending` longer than `StuckCampaignWindow` (15 min). A resumed campaign never sends twice (`notYetMessaged`, commit `975ff6e`).
- Per-campaign counters come from ClickHouse `campaign_counts` (a SummingMergeTree fed by a materialized view).
- Journeys reuse the same path one contact at a time: `RunJourneys` (every 30 s) → `Service.SendJourneyStep` (`internal/sending/journey.go:39`).

## 4. Compliance and sender/template onboarding (SMS, India DLT)

```mermaid
sequenceDiagram
    participant T as Tenant
    participant API
    participant OPS as Operator console
    T->>API: POST /v1/registrations (entity / DLT PE id per country)
    OPS->>API: POST /v1/operator/registrations/{id}/approve|reject
    T->>API: POST /v1/sender-ids (SMS header + registration)
    OPS->>API: POST /v1/operator/senders/{id}/approve|reject
    T->>API: POST /v1/templates (body, DLT template id, category)
    Note over API: compliance regime validates (india.go: no public shorteners. messaging/template_binding.go: each DLT variable ≤ 30 chars except link slots)
    OPS->>API: POST /v1/operator/templates/{id}/approve|reject
    Note over API: Sends are refused (EntityNotRegistered, SenderNotApproved, TemplateNotApproved) until all three are approved
```

The operator queue is `GET /v1/operator/approvals`. Decisions are audited and pushed to the tenant over SSE (`/v1/events`) and as `sender.*` / `template.*` webhooks.

## 5. RCS agent and template onboarding

```mermaid
sequenceDiagram
    autonumber
    participant T as Tenant
    participant API as api (rcs_agents.go, rcs_template_registration.go)
    participant OPS as Operator
    participant CLI as operator-admin
    participant CAR as Carrier (Airtel / Vi / Jio / Google / Trustsignal)
    T->>API: POST /v1/media (logo, banner — MEDIA_* must be set)
    T->>API: POST /v1/rcs/agents (draft: name, use case, brand) — brand rules in domain/rcs/brand.go
    T->>API: POST /v1/rcs/agents/{id}/verification (brand documents)
    OPS->>API: POST /v1/operator/rcs-agents/{id}/approve (approves VERIFICATION only)
    T->>API: POST /v1/rcs/agents/{id}/launch {carrier}
    API->>CAR: launch request (rcs_agent_carrier_launches row: not_submitted → pending)
    Note over CLI,CAR: or recorded by hand: operator-admin rcs-launch AGENT_UUID CARRIER CARRIER_AGENT_ID
    CAR-->>API: approved (launch status) → agent live on that carrier
    T->>API: POST /v1/templates (rcsContent: rich card / carousel / suggestions)
    T->>API: POST /v1/templates/{id}/carrier-registration {vendor}
    API->>CAR: register template (RCSTemplateRegistrar)
    CAR-->>API: webhook template decision → store.ApplyCarrierTemplateStatus
    T->>API: POST /v1/rcs/capabilities (which handsets can receive RCS)
```

Agent statuses: `draft → verification_submitted → verification_approved | verification_rejected → launch_pending → live`, plus `suspended` and `archived`. Each launch is per carrier (`db/migrations/00045_rcs_agents.sql:55-110`). RCS operator accounts (credentials) are created with `operator-admin rcs-connection add …` and load into `RCSRouter` within a minute. See `docs/rcs-carrier-integration.md` and `docs/RCS_GO_LIVE_TRUSTSIGNAL.md`.

## 6. Wallet and billing

```mermaid
flowchart LR
    TOP["Top-up<br/>POST /v1/wallet/topup<br/>(gateway, ManualGateway refuses card)"] --> L[(wallet_ledger<br/>append-only)]
    CREDIT["operator credit<br/>POST /v1/operator/tenants/{id}/wallet/credit<br/>or operator-admin credit-wallet"] --> L
    AR["auto-recharge<br/>(refused when no gateway)"] --> L
    SEND["send: hold = charge row"] --> L
    DLR["undelivered / expired / rejected:<br/>refund row"] --> L
    L --> BAL[(wallet_balances<br/>per currency)]
    L --> INV["invoicing loop (hourly):<br/>last month's GST invoices"]
    POST["postpaid: account_invoices,<br/>tenant_payments, credit limit"] --> HEAD["credit headroom<br/>(billing.CreditHeadroom)"]
```

- The ledger is append-only. `amount_minor` is always positive and the type gives the sign: `topup`, `auto_recharge`, `refund` are credits; `charge`, `adjustment` are debits (`internal/store/wallet.go:42`, `db/migrations/00009_wallet.sql:14-23`). Currencies are INR, USD, GBP, AED.
- Prices come from `pricing_rates` plus tenant `rate_overrides`, per country, channel and category (`store.FindPricingRate`). Cost = segments × per-segment rate (`internal/domain/billing/segments.go`: GSM-7 vs UCS-2).
- Postpaid tenants: `IssueCreditOnAccount`, `RecordPayment`, `VoidPayment`, `SetCreditLimit` (`internal/store/postpaid.go`), with settlement rules in `internal/domain/billing/postpaid.go`. Money routes need an admin operator.
- Corrections never rewrite rows. They post compensating entries (`cmd/sandbox-refund`).

## 7. Inbound messages, chatbots and the inbox

SMPP inbound `deliver_sm` → `receiveInboundSMS` (`internal/api/inbound_sms.go:18`) → find the tenant holding that header (`store.HoldersOfSMSHeader`; a header two tenants hold is dropped) → `FileReply`: ensure a contact, store the inbound message in the conversation, suppress the number on a STOP keyword, emit the `message.inbound` webhook, and answer chatbot keywords (`answerKeyword`, `internal/api/chatbots.go`). RCS inbound arrives through the carrier webhook.

## 8. Outbound customer webhooks

`Server.MessageSettled` and the other emitters (`internal/api/webhook_emit.go`) queue events to 32 workers. Each POSTs to every active endpoint subscribed to the event type, signed with HMAC-SHA256 (`internal/webhook/webhook.go:73`). Redirects are refused and the dialled IP is checked against private ranges (SSRF guard). Each attempt is written to `webhook_events`; failures are scheduled in `webhook_retries` and retried by the 15 s loop. Event types: `message.*`, `campaign.*`, `sender.*`, `template.*`, `wallet.low_balance`, `wallet.depleted` (contract enum `WebhookEventType`). Native vendor formats: `internal/webhook/integrations.go`.

## 9. CI/CD and deploy

```mermaid
sequenceDiagram
    autonumber
    participant Dev
    participant GH as GitHub Actions (deploy.yml)
    participant SRV as Hostinger /opt/relay-test
    Dev->>Dev: make test (compiles test binaries locally, runs them on the server vs sms_test)
    Dev->>GH: push to main
    GH->>GH: govulncheck ./...
    GH->>GH: go vet ‖ go test ./... (DB tests skip: no datastores) ‖ build control-api, seed-demo, operator-admin
    GH->>GH: build goose v3.22.1 only if the server lacks it
    GH->>SRV: tar over ssh (host key pinned) → incoming/
    SRV->>SRV: require .env + api.env, docker compose up -d --wait postgres clickhouse redis
    SRV->>SRV: pg_dump → backups/sms_predeploy_*.sql.gz (keep 14)
    SRV->>SRV: goose up (sms_migrator) + clickhouse_migrate.py sms — BEFORE the swap
    SRV->>SRV: tag latest→prev, compose build api, up -d --no-deps api, enable relay-backup.timer
    SRV->>SRV: poll 127.0.0.1:8080/healthz for status ok + commit == SHA (30 × 3s)
    alt unhealthy
        SRV->>SRV: retag prev → latest, restart: ROLLBACK, job fails
    end
    GH->>GH: public https://…/healthz reports the SHA, POST /v1/dev/reset-mock-state must be 403/404
```

Other workflows:

- `claude-code-review.yml`: Claude code review on every PR.
- `claude.yml`: `@claude` mentions on issues and PRs.
- `handoff-sender.yml`: pushing `docs/HANDOFF_TO_UI_*.md` to `main` sends a `repository_dispatch` to `SAQIBJH/sms-platform-frontend`.
- `handoff.yml`: receives `docs/HANDOFF_TO_BACKEND_*.md` dispatches from the frontend repo and runs Claude on them (it checks out the frontend as `../SMS-UI`).

The cross-team loop is: the frontend changes `openapi.json` and sends a `HANDOFF_TO_BACKEND_*` brief. The backend runs `make generate` against it, implements, deploys, and writes `BACKEND_REPLY_*` / `HANDOFF_TO_UI_*` documents in `docs/`.
