# Data model

Three stores with clear jobs: **Postgres** is the system of record (and the money), **ClickHouse** holds every message and log line, and **Redis** holds hot counters only. Source of truth for schemas: `db/migrations/*.sql` (goose, 94 files, 00001–00094) and `db/clickhouse/*.sql` (13 files). The migration comments explain each design decision; read them before changing a table.

"Used by" lists the non-test Go files that query each table by name (`internal/` prefix dropped). `demoseed` and test files are left out.

## Postgres

### Conventions

- Every tenant-owned table has `tenant_id` and row-level security. The policy reads `current_tenant_id()` (migration 00002), i.e. `app.tenant_id`, which only `store.WithTenant` sets, transaction-locally. Most tables also `FORCE ROW LEVEL SECURITY`. Operator access goes through extra policies gated on `app.operator` (migration 00019 and the `*_operator_read` / `*_operator_write` migrations).
- Roles: `sms_app` (the API, subject to RLS) and `sms_migrator` (goose, seed and dev reset). Grants are written in each migration.
- Money is `bigint` minor units with a `currency` of INR, USD, GBP or AED. Ledger amounts are always positive; the type gives the sign.
- Credentials are stored hashed (sessions, API keys, OTPs, recovery codes, email-verification and reset tokens: SHA-256; passwords: argon2id) or sealed with AES-GCM (`secrets.Box`: SMPP and RCS passwords, webhook signing secrets, S3 secret keys).
- Closed vocabularies are `CHECK` constraints that follow the contract enums. Several migrations exist only to widen one (e.g. 00071 adds the `viewer` role).

### Tenancy and identity

| Table | Migration | Purpose | Used by |
|---|---|---|---|
| `tenants` | 00001 (altered by 00003, 00018, 00020, 00040, 00056, 00058, 00064, 00085) | A customer organisation: name, status (active, suspended, pending), throttle, send cap | `store/identity`, `store/operator`, `store/send_cap`, `store/postpaid`, many more |
| `users` | 00003 | Global person (email unique platform-wide) | `store/auth`, `store/account`, `store/team`, `store/identity` |
| `tenant_users` | 00003, 00071 | Membership and role (`owner`, `admin`, `member`, `viewer`) | `store/team`, `store/identity`, `store/operator` |
| `sessions` | 00003, 00090, 00092 (sessions per account) | Opaque session tokens stored as SHA-256 hashes | `store/auth`, `store/identity`, `store/team` |
| `email_verifications`, `password_resets` | 00003 | Single-use hashed tokens | `store/account` |
| `mfa_challenges`, `mfa_recovery_codes` | 00005 | TOTP challenge state and hashed recovery codes | `store/auth`, `store/account` |
| `user_activity` | 00028 | Security-relevant account events | `store/user_activity` |
| `access_log` | 00090 (retention 00093) | Sign-ins, failed sign-ins, sign-outs, impersonation (kept one year) | `store/access_log` |
| `tenant_settings` | 00013 | Single-row settings per tenant (retention, time zone, …) | `store/retention`, `store/analytics` |
| `tenant_branding` | 00078, 00088 | White-label name, logo, colours, custom domain and certificate state | `store/branding` |

### Compliance (senders, templates, registrations)

| Table | Migration | Purpose | Used by |
|---|---|---|---|
| `registrations` | 00008, 00023, 00082 | Entity registration per country (India DLT principal entity id, supplied by the customer) | `store/compliance`, `store/operator`, `store/rcs_agents` |
| `sender_ids` | 00008, 00022, 00031, 00045, 00085, 00087 | SMS headers, RCS senders, WhatsApp numbers, email domains, with status and channel | `store/compliance`, `store/operator`, `store/whatsapp`, `store/email`, `store/operator_sends` |
| `templates` | 00008, 00024, 00025, 00037, 00038, 00087 | Message templates: body, rich content (RCS / WhatsApp / email jsonb), DLT template id, category, carrier registration (vendor, carrier template id, status) | `store/compliance`, `store/whatsapp`, `store/operator` |
| `sender_dns_records` | 00017 | SPF, DKIM and DMARC records an email sender must publish | `store/compliance`, `store/email`, `api/operator` |
| `rcs_agents` | 00045, 00047 | Customer-owned RBM agent (brand, use case, verification status) | `store/rcs_agents`, `cmd/operator-admin` |
| `rcs_agent_carrier_launches` | 00045 (Trustsignal vendor 00068) | One carrier's launch of one agent (`not_submitted`, `pending`, `approved`, `rejected`, carrier agent id) | `store/rcs_agents`, `cmd/operator-admin` |
| `media_assets` | 00044 | Uploaded brand artwork and verification documents (bytes on disk under `MEDIA_ROOT`) | `store/media` |
| `failure_reasons` | 00081 (rows added by 00086, 00091 VIDEOCON, 00094 Airtel) | Failure dictionary: raw code → owner, meaning, fix, retryable; resolved at read time | `store/failures` |
| `wa_onboardings` | 00087 | Every WhatsApp number onboarded (Meta's rolling 7-day cap) | `store/whatsapp` |
| `email_unsubscribe_tokens` | 00085 | Unsubscribe-link tokens (read without a session) | `store/email` |
| `provider_event_receipts` | 00085 | Provider events already applied (dedup for SES and WhatsApp) | `store/email` |

### Money

| Table | Migration | Purpose | Used by |
|---|---|---|---|
| `wallet_ledger` | 00009 (unique transfer reference 00055) | **Append-only** ledger: `topup`, `auto_recharge`, `refund` (credit), `charge`, `adjustment` (debit), with `balance_after_minor` | `store/wallet`, `store/postpaid` |
| `wallet_balances` | 00009 | Current balance per tenant and currency | `store/wallet`, `store/postpaid`, `api/dev` |
| `payment_methods`, `auto_recharge_configs` | 00009 | Cards (brand and last4 only) and auto-recharge threshold/amount | `store/wallet` |
| `invoices`, `invoice_line_items` | 00009, 00049 | Prepaid GST invoices issued monthly | `store/wallet` |
| `pricing_rates` | 00009, 00026 (operator write 00034) | Platform rate card per country, channel and category (no RLS) | `store/wallet`, `store/operator` |
| `rate_overrides` | 00018 | A tenant's own price | `store/operator`, `store/wallet` |
| `account_invoices`, `tenant_payments` | 00056 | Postpaid credit on account: what was issued and what arrived; status is derived | `store/postpaid` |
| `tenant_send_usage` | 00058 | Daily accepted/withheld counts against the tenant send cap | `store/send_cap` |
| `withheld_contacts` | 00065 | Which contacts a cap withheld | `store/send_cap`, `store/operator_sends` |
| `sandbox_refunds` | 00080 | Messages refunded by `cmd/sandbox-refund` (primary key prevents a double refund) | `store/channels` |
| `message_releases` | 00098 (retention 00102) | One row per refunded message, so a hold is released at most once (crash, late refusal and expiry cannot all refund); pruned after 4 days | `store/holds` (`ReleaseHolds`) |
| `pending_holds` | 00098 | A page's or API batch's hold until its message rows land; given back if they never do | `store/holds` (`HoldPage`, `ResolvePendingHold`) |
| `reconciler_watermarks` | 00101 | The reconciler's saved position, so it walks forward in 15-minute slices and no message falls out of its band | `store/reconciler_watermarks`, `sending/reconciler` |

### Audience

| Table | Migration | Purpose | Used by |
|---|---|---|---|
| `contact_lists` | 00010, 00057 (column mapping) | Lists with their variable mapping | `store/audience`, `store/operator_sends` |
| `contacts` | 00010, 00064 (always_send), indexes 00089 | Contacts (msisdn, email, custom fields) | `store/audience`, `store/campaigns`, `store/send_cap`, `store/support`, `store/email` |
| `contact_list_members` | 00010 | List membership | `store/audience`, `store/campaigns`, `store/send_cap`, `store/journey_enrollments` |
| `contact_consent_records` | 00057 | Who declared consent for whom, and when | `store/audience` |
| `suppressions` | 00010 | Tenant-wide do-not-message (STOP, bounces, manual) | `store/audience`, `store/support` |
| `idempotency_keys` | 00010 | Import (and send) idempotency | `store/audience` |
| `frequency_caps` | 00069 | Per-channel day/week/month caps (counters live in Redis) | `store/frequency_cap` |
| `number_lookups` | 00084 | Last line-type lookup per number | `store/link_domains` |

### Campaigns, journeys and engagement

| Table | Migration | Purpose | Used by |
|---|---|---|---|
| `campaigns` | 00011, altered by 00041, 00043, 00050, 00059, 00066, 00072, 00079, 00083, 00085 | The batch send: list, sender, template, fallback leg, schedule, status, cursor, halt, drip, quiet hours, who sent it | `store/campaigns`, `store/compliance`, `store/operator_sends` |
| `fallback_sends` | 00074 | Recipients re-sent on the fallback leg after a definite failure | `store/campaigns` |
| `journeys` | 00016, 00059, 00063, 00066 | Trigger plus ordered steps (jsonb) | `store/journeys`, `store/journey_enrollments` |
| `journey_enrollments` | 00063 | One contact's progress through one journey | `store/journey_enrollments`, `store/operator_sends` |
| `short_links`, `link_clicks` | 00070, 00079, 00084 (operator pool 00076) | Tracked links (`{{link}}` per recipient) and click log | `store/links` |
| `link_domains` | 00084 | Tenant short-link domains (DNS and HTTPS verified) | `store/link_domains`, `store/links` |
| `chatbot_flows`, `chatbot_keywords` | 00075 | Keyword auto-replies | `store/chatbots` |
| `conversations`, `conversation_messages` | 00014 | Two-way inbox | `store/support` |
| `support_tickets`, `support_messages` | 00014 | Tenant to platform support | `store/support`, `store/operator` |
| `verify_services`, `verifications` | 00015 | OTP (Verify) configuration and hashed challenges | `store/verify`, `store/compliance` |

### Developer platform, alerts, reports

| Table | Migration | Purpose | Used by |
|---|---|---|---|
| `api_keys` | 00012 | Hashed API keys, scopes, environment (live or test) | `store/developer`, `store/operator_sends` |
| `ip_allowlist` | 00012 | Per-environment IP allowlist for keys | `store/developer` |
| `webhook_endpoints` | 00012, 00052 (secret sealed) | Customer webhook URLs, subscribed events, signing secret | `store/developer` |
| `webhook_events` | 00012 | Delivery attempts (append-only by convention) | `store/developer` |
| `webhook_retries` | 00060 | Pending retries that survive restarts | `store/webhook_retries` |
| `webhook_integrations` | 00073 | WebEngage, MoEngage or CleverTap format per endpoint | `store/webhook_integration` |
| `alert_rules`, `alert_state` | 00027, 00062 | Alert configuration and breach state (email once per breach) | `store/alerts` |
| `scheduled_reports`, `report_sends` | 00013, 00062 | Emailed analytics reports and what was sent | `store/analytics` |
| `report_s3_destinations` | 00077 | Tenant's own S3 bucket for reports (secret sealed) | `store/report_s3` |

### Operator side and network

| Table | Migration | Purpose | Used by |
|---|---|---|---|
| `operator_users`, `operator_sessions` | 00018 | Platform staff (role `operator` or `admin`) and hashed sessions. Rows are created only by `cmd/operator-admin` | `store/operator`, `store/operator_mfa`, `cmd/operator-admin` |
| `operator_mfa_challenges`, `operator_recovery_codes` | 00036 | Operator TOTP | `store/operator_mfa` |
| `operator_audit_log` | 00018 | Every operator action on a customer, never edited | `store/operator` |
| `routes` | 00018, 00021, 00029, 00030, 00039 (label unique 00054) | Carrier routes per country and channel: priority, status, compliance standing (grey routes need `ALLOW_GREY_ROUTES`), cost per segment | `store/operator`, `store/connections`, `store/rcs_connections`, `store/rcs_agents` |
| `connections` | 00039, 00051 (protocol), 00092 (sessions per account) | SMPP operator accounts: host, system id, sealed password, bind type, TPS, window, DLT TLV protocol, environment, sessions, health | `store/connections` |
| `rcs_connections` | 00053, 00104 (rate: `max_tps`, `burst_percent`, `burst_window_seconds`), 00105 (several per carrier; `agents` each account serves) | RCS operator accounts (vendor, sealed credentials, Jio assistants), each paced at its contracted TPS | `store/rcs_connections`, `connector/rcs_router` |
| `bind_leases` | 00103 | Which node owns each bind (fencing epoch). **Unused**: `BIND_LEASE_MODE=table` is refused at boot until several nodes are built | `store/bind_lease` (no callers) |
| `tenant_channels` | 00080 | Per-tenant channel enablement (no row: SMS and RCS on, others off) | `store/channels` |
| `channel_checks` | 00080 | Last go-live check per channel (platform-wide) | `store/channels` |

## ClickHouse (`db/clickhouse/`)

Applied by `scripts/clickhouse_migrate.py <database>` (`sms` in production, `sms_test` for tests). The Go side connects over the native protocol (`internal/store/clickhouse.go`).

| Table | Engine / key | Purpose | Written by | Read by |
|---|---|---|---|---|
| `messages` | `ReplacingMergeTree(version)`, `PARTITION BY toDate(created_at)`, `ORDER BY (tenant_id, created_at, id)`, TTL 365 days ceiling (004) | One row per message; each state change writes a new version. Columns grew over 002–011: carrier, route, sender, text, DLR fields, simulated, fallback reason, provider billing. Read with `FINAL` or aggregate (recent work avoids `FINAL` on hot paths, commit `fb374df`). Per-tenant retention is enforced by `EnforceMessageRetention`. | `store/message_writer.go` (via `MessageWriter`), `sending` | `store/messages`, `store/analytics`, `store/analytics_detail`, `store/failures`, `store/operator_sends`, `store/channels`, `store/retention`, `store/whatsapp` |
| `message_events` | event log per message, TTL 90 days (012) | Timeline (queued, submitted, accepted, delivered, …) | `store/message_writer` | `store/messages`, `store/operator_sends` |
| `campaign_counts` + MV `campaign_counts_from_events` | `SummingMergeTree(delta)`, `ORDER BY (tenant_id, campaign_id, status)` | Live per-campaign status counts | materialized view | `store/messages` |
| `message_refs` | `EmbeddedRocksDB(180000)` (180,000 s TTL) | Key `<CARRIER>:<operator message id>` → tenant and message, for DLR lookup | `store/message_writer` | `sending/settler` |
| `email_events` | `ReplacingMergeTree`, `ORDER BY (tenant_id, message_id, event_id)`, TTL 365 days | SES-style email events | `store/email` | `store/email` |
| `server_log` | `MergeTree`, partition by day, TTL 365 days (013) | Every application log line (masked) | `store/server_log` | operator tooling (unverified) |

## Redis

No persistence (`--save ""`), 128 MB, `allkeys-lru`. Losing it loses counters only.

| Key / channel | Type | Written by | Purpose |
|---|---|---|---|
| `relay:abuse:ip:<ip>:<minute>` | counter with expiry | `internal/api/abuse_guard.go` | Per-IP requests per minute (`ABUSE_IP_PER_MINUTE`) |
| `relay:abuse:token:<sha256 prefix>:<minute>` | counter | `abuse_guard.go` | Per-session or per-key per minute (`ABUSE_TOKEN_PER_MINUTE`, `ABUSE_KEY_PER_MINUTE`) |
| `relay:abuse:strikes:<ip>`, `relay:abuse:ban:<ip>` | counter (24 h), key with TTL | `abuse_guard.go` | Ban ladder 15 min → 1 h → 4 h → 24 h; listed and lifted by `operator-admin bans` / `unban` |
| `relay:login:<kind>:<scope>:<hash>` | counter | `internal/api/login_limit.go:68` | Sign-in attempt limits |
| `relay:sendrate:<tenant>:<environment>` | counter | `internal/api/send_ratelimit.go:61` | Live sends per second per tenant (`SEND_RATE_PER_SECOND`) |
| `fcap:<sha256(tenant\|channel\|msisdn)[:12]>:d:<YYYYMMDD>` / `:w:<YYYY-WW>` / `:m:<YYYYMM>` | counter via Lua (check and increment in one step) | `internal/sending/frequency_cap.go:81` | Per-recipient frequency caps (the number is hashed, never stored) |
| `relay:tenant:<tenant id>:events` | pub/sub channel | `internal/api/events.go:35` | SSE nudges to a tenant's open dashboards |
| `relay:operator:events` | pub/sub channel | `internal/api/events.go:39` | SSE nudges to operator consoles |

When Redis is unreachable at boot the API still starts. Rate limiting degrades and frequency caps let messages through (`cmd/control-api/main.go:118`, `internal/sending/frequency_cap.go:1-15`).

## On-disk state (`/var/lib/relay`, docker volume `media`)

| Path (default) | Env var | Contents |
|---|---|---|
| `/var/lib/relay/receipts` | `RECEIPT_LOG_DIR` | Segment files of operator receipts not yet settled; replayed at boot |
| `/var/lib/relay/sends` | `SEND_JOURNAL_DIR` | Send journal (accepted → handed → verdicts → finished); replayed by `RecoverSends` |
| `/var/lib/relay/server-log` | `SERVER_LOG_SPILL_DIR` | Log lines ClickHouse refused |
| `MEDIA_ROOT` | `MEDIA_ROOT` | Uploaded files, served through signed URLs |
