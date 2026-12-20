# Relay product inventory, from the code (SMS-BE + SMS-FE, 2026-12-20)

Legend: R required, O optional, BE✓ enforced by the backend, FE-only checked only in the browser, UNVERIFIED not provable from code.

## 1. What we ask a customer for, in UI order
1. Sign up (`/signup`; `internal/api/auth.go` Signup): full name R, work email R (BE: contains "@", lower-cased, 409 if used), password R (BE ≥8, argon2id), company name R, country R (BE: only IN and US accepted; GB/AE stub → 422). Optional X-Invite-Code header when SIGNUP_INVITE_CODE is set (form has no field; prod setting UNVERIFIED). Tenant+owner created, verification email via Resend, 24 h session issued at once.
2. Email verification: gates nothing (only shown in /v1/me, banner, guide).
3. Accept compliance documents (/accept): frontend gate; backend routes not built → dormant.
4. Profile: name, company name only. No address, GSTIN, PAN, phone, website stored for the tenant (GSTIN capture = open ask 15). Security: password change, optional TOTP with recovery codes, sessions. SSO config stored only (no SAML/OIDC sign-in).
5. India DLT registrations (`internal/domain/compliance/india.go`, `internal/api/registrations.go`, owner/admin, created pending → operator approves):
   - pe_rtm_entity: legalName R, pan R (FE checks format; BE presence only), entityType R (private_ltd/public_ltd/llp/proprietorship), contactEmail R; FE also requires 19-digit PE id (BE optional).
   - tm_mapping: no fields; self-attested; UI shows Textify's TM id 1702160102377279508 and 4 steps.
   - dlt_header / dlt_template objects exist in BE but the UI files headers on Senders and templates in the template editor.
   - cta_whitelist: type R (url/apk/ott/callback), value R (no spaces, ≤253).
   - Rules enforced: header = 6 alphanumerics; 8 shortener hosts refused; promotional 10:00–21:00 IST; registered template mandatory on India sends.
   - US 10DLC: tcr_brand (legalName, website, supportEmail), tcr_campaign (useCase, description, sampleMessage). FE/BE useCase lists differ (FE "otp", "notifications" would 422).
6. Sender IDs (`senders.go` CreateSenderId, pending → operator approves): channel R (SMS/RCS/WHATSAPP/EMAIL/VOICE), country R, header R (India 6 alphanumerics), registrationId O (19 digits in FE). RCS needs a verified rcsAgentId; WhatsApp manual: wabaId, displayName, phoneNumber; Email: emailDomain, fromAddress, fromName (DNS records returned); Voice: callerIdNumber (verify call answers 501).
7. Templates (`templates.go`, pending → operator approves): name R unique, senderId R, body O ({{var}} validated), ctaUrl O (regime check), category (RCS/WA: MARKETING/UTILITY/AUTHENTICATION), dltCategory (PROMOTIONAL/SERVICE_IMPLICIT/SERVICE_EXPLICIT/TRANSACTIONAL; R in FE), DLT template id O (fill later, then locked), rcsContent, waContent/waDefinition, emailContent. RCS templates registered with carrier separately. Media limits: RCS card ≤2 MB png/jpeg/gif/mp4; logo 224×224 ≤50 KB; hero 1440×448 ≤200 KB; verification doc pdf/png/jpeg ≤10 MB.
8. Consent: per contact per channel (opted_in/opted_out/unknown), at import or POST /v1/contacts/consent; suppressions with reason. Public consent forms not built.
9. RCS agent (`rcs_agents.go`): draft {displayName ≤40, useCase OTP/TRANSACTIONAL/PROMOTIONAL, country, description}, needs an approved registration in that country; brand: logo, hero, primaryColor (contrast ≥4.5:1), phone, email, website, privacy and terms URLs; verification: contact name/email/phone + document; operator approves; launch on carrier AIRTEL/VI/JIO/GOOGLE/TRUSTSIGNAL; marked live by operator CLI `operator-admin rcs-launch`. Reach check POST /v1/rcs/capabilities.
10. WhatsApp embedded signup exists but every Meta call hits FakeWhatsApp (no Graph client).
11. Email: DKIM/MAIL FROM/SPF/DMARC records shown; provider is FakeEmail (no SES). System mail (verify, reset, invite) is real via Resend.
12. Wallet: no self top-up in practice (TopUpWallet 422 "Card top-up is not available"; Gateway never set). Payment methods are records only. Funding = operator credit (console CreditTenantWallet or CLI credit-wallet).
13. API keys (`developer.go`, owner/admin): name R, environment live/test R, scopes from exactly six: send:sms, send:rcs, read:messages, read:analytics, read:logs, webhooks:manage. Secret shown once, hash stored. Rotate, revoke, IP allowlist.
14. Webhooks: url, environment, subscribedEvents (24 types: message.*, campaign.*, sender.*, template.*, wallet.*). HMAC v1 signature. Vendor formats WebEngage/MoEngage/CleverTap.
15. Team: invite {email, role owner/admin/member/viewer}; invitee uses "Forgot password"; viewer read-only.
16. Other settings: alerts (low balance, delivery rate, spend, volume), frequency caps per channel (daily ≤ weekly ≤ monthly, 1–100000), branding, link domains, data retention, support tickets, Verify service {channels with {{code}} body, code length, TTL, attempts, fallback order, rate limit, region allowlist}.

## 2. Ways to send at volume
- Single send API POST /v1/messages: {senderId, to (one number), body, templateId (India in practice), variables}; Idempotency-Key; key can send only SMS and RCS; always 202 {id, status, segments, costMinor, currency, errorCode}. Concurrent single sends are batched per tenant by the Coalescer (up to 1000 per wallet hold).
- No multi-recipient batch API. Campaigns cannot be created with an API key.
- Contact import POST /v1/contacts/import: CSV/XLSX parsed in browser → JSON rows, defaultCountry, consentBasis, target list; 32 MB body; number plans IN/US/GB/AE. Chunked upload (>5 MB / 1M+ rows) not built.
- Contact lists; number lookup (HLR/MNP) not wired (409).
- Campaigns (6-step wizard): name, channel, country, sender, template, list, schedule, drip (batch 1–100000, interval 1–1440 min), quiet hours (HH:MM + zone), fallback leg, link tracking. Pages of 500, CAMPAIGN_CONCURRENCY 32, saved cursor, scheduler every 30 s, frequency caps in Redis, estimate first (402 insufficient balance), pause/resume/cancel, retry failed. Campaign currency hard-coded INR.
- Journeys: trigger list_entry or scheduled; steps send / wait; worker every 30 s.
- Chatbots: inbound keyword → template reply; STOP words suppressed first.
- Inbox replies (priced).
- Verify/OTP API: services, verifications, check; fallback order, TTL, attempts, per-phone limits; not callable with an API key today.
- SMPP access for customers/resellers: does not exist (only client binds to operators + a fake SMSC for load tests).
- Results: webhooks (retries every 15 s), SSE live events for the dashboard, scheduled email reports, S3 export, invoice export. Campaign message export not built.

Throughput as built: API budget SEND_RATE_PER_SECOND default 25,000/s per tenant on live (test keys burst 20); daily ceiling per tenant via CLI send-cap/send-share; internal pipeline measured 12,044–13,733 msg/s on 2 CPU (commit 41f56a0); handset throughput capped by operator binds (maxTps, window default 10, OTP priority lane). Live binds in prod UNVERIFIED. Operator throttle errors 0x58/0x14 are retried 6 times then rejected (open ask 77 for more). Tenant throttle stored, not enforced.

## 3. Pricing and billing
Per-segment rates by country/channel/category; per-tenant overrides; GSM-7 160/153, UCS-2 70/67; estimates give min–max. Hold at send, keep on delivered, refund on undelivered/carrier_rejected/expired; gate refusals cost 0; simulated messages never billed. Ledger types topup/auto_recharge/charge/refund/adjustment. Funding by operator credit (credit on account: invoice with tax on top: IN 18, US 0, GB 20, AE 5, due month end); payments recorded by operators; credit limit per tenant. Monthly statements of delivered traffic (second tax table INR 18% only). Real GST tax invoice (GSTIN, CGST/SGST/IGST, SAC) not built. WhatsApp Meta rates not built.

## 4. What the platform team performs and manages
Console (/admin, audited): tenants (suspend/reinstate enforced; throttle recorded only; abuse flags manual; channel on/off; email pause; wallet credit; payments; credit limit; invoices; usage and margin; support; impersonation 1 h, logged). Approvals queue (senders, templates, registrations, RCS agents). Routes (country+channel+carrier+cost+standing, priority). SMPP connections (host, port, systemId, sealed password, bind type, maxTps, window, enquire link, backoff; DLT TLVs 0x1400/0x1401/0x1402; test/enable/disable; reload every minute). Rates (defaults, overrides). Failure reason dictionary (Airtel, VIDEOCON codes). Channel modes, go-live checks, RCS launches. Monitoring: live campaigns, cross-tenant message search/export, usage and margin. Audit logs, user activity, support queue, operator MFA. Not built: tenant create/edit/delete, block list, route sets, tenant prices, operator management, platform brand, queue/health dashboards.
Server CLI only (operator-admin): staff create/list/set-password/disable/enable; credit-wallet, send-cap, send-share, always-send, withheld; rcs-launch, rcs-connection list/add/add-assistant/drop-assistant/enable/disable/test; bans/unban.
Automatic workers: delivery-drainer 2 s, webhook-retries 15 s, campaign-scheduler 30 s, journeys 30 s, smpp-binds reload 1 min, rcs-connections 1 min, alerts 5 min, scheduled-reports 5 min, reconciler 15 min, log-retention 1 h, message-retention 1 h, invoicing 1 h. DND_MODE deny by default (ncpr has no client).

## 5. Reseller / white-label
Built: tenant branding (display name, logo URL, colours, support email, custom domain with DNS TXT + certificate check, email from-name, SMS sender name), public branding on sign-in by host, link domains. Not built: reseller client accounts (/v1/reseller/* all 404), platform branding, grants, route sets, SMPP for reseller clients.

## 6. Channels, real status
SMS: live once an SMPP bind is configured, else sandbox; real gosmpp client with DLT TLVs and DLRs. Live binds in prod UNVERIFIED.
RCS: live if a vendor is configured (env RCS_VENDOR or rcs_connections: airtel/vi/jio/google/trustsignal); real HTTP adapters; DLR webhooks. Live credentials UNVERIFIED.
WhatsApp: always sandbox (FakeWhatsApp; no send:whatsapp scope).
Email: always sandbox (FakeEmail; no SES client); system mail real via Resend.
Voice: disabled (501).
HLR/MNP lookup: no provider. DND register: no client.

## 7. Mismatches
US useCase lists differ FE/BE; India PE id required in FE only, PAN format FE only; BE dlt_header/dlt_template objects unused by UI; API keys send only SMS/RCS (no verify, no campaigns); tenant throttle not enforced; chunked import, reseller and accept-documents are UI-only; two tax tables; 367 frontend ops vs 267 embedded.
