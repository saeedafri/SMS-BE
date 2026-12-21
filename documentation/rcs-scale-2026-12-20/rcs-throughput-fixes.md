# RCS (and SMPP window) throughput fixes: what changed, why, how to verify

20 Dec 2026. Branch `feat/rcs-throughput` in `.worktrees/rcs-throughput`, based on `integration/hardening` 2d5ef6b.
**Not pushed.** Seven local commits, one per fix plus one follow-up. Inputs: `carrier-apis.md` §2, §5 and §6, and
`operator-capacity.md` §7. The RCS load-test measurement of the webhook path came from the main session.

```
9a050bd fix(rcs): retry carrier throttles instead of failing and refunding
eb8802b feat(rcs): pace each carrier account at its contracted TPS
1e61d7f perf(rcs): size in-flight requests to the account, not 8 per batch
22c7522 feat(rcs): several accounts per carrier, routed by agent
a650624 perf(rcs): settle delivery webhooks from the receipt log in batches
53fdc80 feat(smpp): warn at boot when a bind's window cannot carry its max_tps
3825226 fix(rcs): a burst of 429s in flight together is one throttle
```

Gate after every commit: `go build ./... && go vet ./... && go test ./... -count=1` (Go 1.26.12). Everything passes
except `internal/bus` (Kafka conformance on the in-memory kfake cluster). That package **fails the same way on the
untouched base commit**: it passed at the start of this session and began failing while the shared stack ran its load
test, so the cause is the environment and not these changes. Re-run it when the stack is quiet.

Two things were not changed:

- **The API contract.** It has no RCS connection schema, so every new setting is set through `operator-admin` only.
- **`cmd/loadtest`.** Another agent is working on it.

New migrations: **00104** (rate columns) and **00105** (several accounts per carrier). No ClickHouse migration was needed.

---

## Shape after the change

```
send path (sendOne / planMixedBatch / prepareBatch, unchanged rules)
   └─ RCSRouter.Submit ── groups by ACCOUNT (not carrier), accounts in parallel
        └─ account = gateway + rate limiter + in-flight slots + throttle pause
             attempt: slot (OTP first) → wait out pause → token → SendOne → measure RTT
             429 / Jio 9,28 → pause account (Retry-After or 250 ms → 30 s), retry
             still throttled after 5 s inline → retry queue, NO receipt (message stays queued + held)
                  └─ retry queue → same account path → LateSubmit → receipt log → ApplyLateSubmits
carrier DLR webhook → parse → receipt log (fsync) → 200 → Settler batch:
             RecentSends → message_refs (CARRIER:ref) → read by primary key → settle
```

---

## Fix 1: a throttle is retried, not failed and refunded (9a050bd, 3825226)

**What changed.**

- A carrier "slow down" is now kept as `connector.RCSThrottled` (`"carrier_throttled"`), together with the wait the
  carrier asked for. The wait is held in `Receipt.RetryAfter` (`internal/connector/connector.go:112`) and read by
  `retryAfter()` (`rcs_throttle.go:39`), which accepts seconds or an HTTP date and caps the wait at 5 min.
- Each adapter now decides which 429s are worth retrying:
  - **Airtel** (`rcs_airtel.go:184-197`): "API rate limit exceeded" is retried. A body that says
    `RESOURCE_EXHAUSTED` or quota is Google's agent quota or business-hours limit (Airtel PDF p.67). It is mapped to
    `agent_quota_exhausted` and treated as a refusal (`:502`).
  - **Vi** (`rcs_vi.go:391`): `rate_limit` is retried. `message_limit` becomes `recipient_monthly_limit` and
    `google_rate_limit` becomes `agent_quota_exhausted` (Vi PDF p.18).
  - **Jio** (`rcs_jio.go:147`): errCodes 9 and 28, or a bare 429, are retried. errCode 6 (monthly limit) stays a
    refusal.
  - **Google** (`rcs_google.go:193`) and **TrustSignal** (`rcs_trustsignal.go:209`): every 429 is retried.
- The router wraps each account (`internal/connector/rcs_account.go`):
  - `attempt` (`:164`) sends once.
  - `throttled` (`:110`) pauses **every sender on the account**. The pause is the carrier's Retry-After, or else
    250 ms doubling to 30 s, and it resets on the next acceptance. A burst of 429s that were in flight together
    counts as one throttle (3825226).
  - `sendWithRetry` (`:214`) retries while the caller waits, for up to `rcsInlineRetry` = 5 s. After that,
    `handOff` (`:252`) moves the message to the in-memory retry queue (`later`/`runLater`/`sendLater`,
    `:299-395`) and the caller gets **no receipt** for it.
- With no receipt, all three send loops already treat the message as pending: it stays `queued` with its hold.
  `outcomeOf` is unchanged apart from a comment (`internal/sending/service.go:714`). The final outcome comes back
  through `RCSRouter.Late`. `BootRCS` wires it to `queueLateSubmit` (`internal/api/rcs_connections.go:218`), which
  takes it to the receipt log and then `ApplyLateSubmits`, the same path a late SMPP submit takes.
- `sendOne` now sets `TenantID` and `CreatedAt` on its submission (`service.go:607`), as the other two loops already
  did, so a late outcome is read by primary key.

**Why.** Every burst over Airtel's 40 TPS default used to become a customer-visible failure and a refund
(`carrier-apis.md` §6 item 1).

**Money rules.**

- **Charge only on delivery:** unchanged. A throttled message still holds its money and is settled only by a receipt,
  a late outcome or the reconciler.
- **Refund once:** unchanged. Late outcomes go through `lateChange`, which moves only queued or submitted messages
  and keeps the once-per-message release.
- **Retry window:** retries stop at the message's creation time plus the shorter of its TTL and 6 h
  (`rcsRetryHorizon`, `:43`). That is well inside the reconciler's 48 h validity, so an acceptance can never land on
  a message that was already expired and refunded.
- **Queue size:** the retry queue holds at most 200k messages (`rcsLaterMax`, `:248`). Beyond that, a throttled
  message is refused at cost 0.

**Tests.** All are in `internal/connector/rcs_throttle_test.go`:

- `TestAThrottledRCSSendIsRetriedNotRefused`
- `TestADefinitiveRefusalIsNotRetried`
- `TestAThrottlePausesTheWholeAccountForTheCarriersRetryAfter`
- `TestAMessageThrottledPastTheCallersWaitIsReportedLate`
- `TestWithoutALatePathAThrottleStandsAfterTheWait`
- `TestAThrottledMessageIsRefusedOnceItsValidityHasPassed`
- `TestRetryAfterReadsSecondsAndDates`
- `TestCarriersThrottlesAreToldApartFromQuotaRefusals` (real adapters against httptest stubs)
- `TestABurstOf429sInFlightTogetherIsOneThrottle`

**Risks.**

- **The retry queue is in memory,** like SMPP's `sendLater`. A crash loses the retries. The messages are then expired
  and refunded by the reconciler after 48 h, so no money is lost, only the send.
- **Campaign cancellation:** a message already in the queue is still sent.
- **Retries and the stop on cancel are only inside `RCSRouter`.** The old environment-configured single carrier
  (`RCS_*` env, `main.go:346-363`) still uses `submitEach` with no retry.
- **Quota 429s are refusals,** on the reading of the carrier documents above. If Airtel's quota text differs in
  production, such 429s will be retried until the validity closes instead.

## Fix 2: a rate limiter per account at the contracted TPS (eb8802b)

**What changed.**

- **Storage.** Migration `db/migrations/00104_rcs_connection_rate.sql` adds three columns to `rcs_connections`:
  `max_tps` (NULL takes the vendor's documented default), `burst_percent` (0–100) and `burst_window_seconds`
  (1–300). The table is platform configuration with no tenant, so it has no row-level security by design (00053).
  The grants from 00053 cover the new columns.
- **Store.** `store.SetRCSConnectionRate` (`internal/store/rcs_connections.go:138`) sets the rate.
- **Defaults** (`DefaultRCSRate`, `rcs_limiter.go:36`): Airtel 40 (PDF p.6), Jio 200 (onboarding p.10). Vi, Google and
  TrustSignal publish no rate, so they stay **unpaced**, as before. `BootRCS` names them in the boot log
  (`rcs_connections.go:225`).
- **Setting it.** `operator-admin rcs-connection rate <uuid> <tps|default> [--burst-percent N] [--burst-window S]`
  (`cmd/operator-admin/rcs_connections.go:78, :347`). `list` now prints each account's rate. There is no HTTP route:
  the contract has no RCS connection schema.
- **The limiter.** `RateLimiter` is an interface (`rcs_limiter.go`). `RCSRouter.NewLimiter` is the seam for a shared
  limiter, keyed by account id, the same pattern as `bus`. A Redis GCRA running one script call per request is the
  intended multi-node replacement.
- **The local token bucket** (`newTokenBucket`, `:87`) holds the carrier's limit in **every** window, not just on
  average:
  - Its capacity C is the burst percentage of TPS, and it refills at TPS − C/W per second.
  - So any W-second window carries at most TPS × W. This is Vi's "+20% while the 30 s total holds"
    (`--burst-percent 20 --burst-window 30`).
  - With no burst, C is 1 and the refill is TPS − 1, so no single second exceeds TPS.
  - Requests wait for tokens in arrival order. A cancelled wait gives its token back.
- **Backpressure.** Waiting for the rate is the caller's to bear, for as long as its context lasts. Only messages the
  carrier actually *throttled* move to the retry queue. Pacing therefore never piles messages up in memory.

**Tests.**

- `rcs_limiter_test.go`:
  - `TestTheRCSBucketKeepsEveryWindowWithinTheContract`: simulated clock, sliding windows. Airtel never exceeds 40 in
    any second. Vi never exceeds 120 in any second or 3,000 in any 30 s, and does use the burst.
  - `TestAWaitThatIsCancelledGivesItsTokenBack`
  - `TestTheDocumentedDefaultsPaceAirtelAndJioOnly`
  - `TestTheRouterSendsAtTheAccountsContractedRate`: real time, two concurrent batches.
  - `TestASharedLimiterCanReplaceTheLocalOne`
- `internal/api/rcs_rate_test.go`: `TestAnRCSConnectionsRateIsItsOwnOrItsVendorsDefault`
- DB test: `TestAnRCSAccountsRateReachesTheRouter` (`internal/api/rcs_connections_test.go`)

**Risks.**

- **Airtel and Jio are now paced at 40 and 200** when `max_tps` is NULL. Before, they were unpaced (and got 429s
  above those rates). Any account Airtel or Jio has already raised needs `rcs-connection rate` set, or it will send
  slower than it is allowed to.
- **With more than one node,** each node's local bucket spends the whole TPS on its own. The Redis limiter must be
  plugged in before scaling out.

## Fix 3: RCS concurrency sized to the account (1e61d7f)

**What changed.**

- **Before:** `submitEach` ran 8 workers per `Submit` (`connector.go`). One campaign topped out at about 107 msg/s,
  and 32 campaigns could put 512 requests on a 40-TPS account.
- **After:** each account has one in-flight bound, shared by every caller (`internal/connector/rcs_slots.go`):
  - **Size** (`inFlightFor`, `:37`): ceil(peak TPS × average round trip × 1.5), clamped to 4–2,048.
  - **Round trip:** starts at an assumed 150 ms (the Jio log shows 38–237 ms) and becomes a moving average of the
    measured round trips (weight 0.1).
  - **Unpaced accounts** get 512, the old per-node maximum, so no deployment gets slower.
- **The semaphore** (`slots`, `:50-135`) can be resized while in use. Waiters are served in order, with OTP
  (`Submission.Priority`) first. A cancelled waiter never leaks a slot.
- **Batches.** A batch starts as many workers as the account allows (`submitAccount`, `rcs_router.go:272`). One
  campaign can therefore use the whole account, and many together cannot exceed it.
- **Accounts in one batch now run in parallel** (`Submit`, `:222`). Before, they ran one after another.
- **Visibility:** `RCSRouter.InFlight()` (`:323`) returns the bound and current use per account.

**Tests.** All in `rcs_slots_test.go`:

- `TestTheInFlightBoundIsTPSTimesTheRoundTrip`
- `TestSlotsServePriorityFirstAndNeverLeakOnCancel`
- `TestOneCampaignCanUseTheWholeAccount` (well past the old 8)
- `TestManyCampaignsShareOneAccountsBound` (6 campaigns never exceed the account's 5)

**Risks.**

- **Pages per campaign are unchanged** (2 in flight). One campaign's ceiling is now about 1,000 requests in flight
  divided by the round trip, rather than 8 per page.
- **The 1.5 headroom and the 150 ms starting guess are planning values.** Tune them from the load test.

## Fix 4: several accounts per carrier (22c7522)

**What changed.**

- **Migration** `00105_rcs_connections_per_carrier.sql`:
  - Drops `rcs_connections_one_active`.
  - Adds `agents text[] NOT NULL DEFAULT '{}'`: the carrier agent ids this account sends for.
  - Its Down migration re-creates the unique index, and fails while two accounts of one operator are active. That is
    deliberate.
- **How the router picks an account** (`rcs_router.go`):
  - It holds every active account, keyed by connection id.
  - `eligible` (`:116`) takes the accounts that claim the message's agent. An account claims an agent if it lists it,
    or, for Jio, if it holds that assistant's secret (`JioRCS.HoldsAgent`, `rcs_account.go:409`).
  - If no account claims the agent, it takes the accounts that claim none.
  - If several are eligible, `weighted` (`:149`) chooses by smooth weighted round robin on TPS. Accounts at 300 and
    100 TPS get exactly 300:100.
- **Existing deployments.** A single account that lists nothing serves every agent, so they behave exactly as before.
- **Capability checks** on the send path use an account that serves the agent: `ForAgent` (`:82`), called through
  `Service.rcsGatewayFor` (`service.go:203`, `legs.go:266, :308`).
- **Reload** (`rcs_connections.go:160-195`) records health per connection.
- **Setting it.** `operator-admin rcs-connection agents <uuid> <id,id|any>` (`:84, :317`). `rcs-launch` now prints
  the hint.

**Delivery reports with several accounts.** 00053's fear was that a report could not tell which account had sent its
message. It does not need to. A report is matched on the carrier's own reference through `message_refs`
(`CARRIER:ref`), and those references are unique across the carrier, whichever account sent:

- Airtel: `messageRequestId`.
- Jio, Vi and Google: Relay's own message id.
- TrustSignal: `transaction_id`.

**Tests.**

- `internal/connector/rcs_accounts_test.go`:
  - `TestEachRCSMessageGoesOutOnTheAccountItsAgentIsLaunchedUnder`
  - `TestAnAgentOnSeveralAccountsIsSpreadByTheirTPS`
  - `TestAnAccountListingNoAgentsServesTheUnclaimedOnes`
  - `TestAJioAccountClaimsTheAssistantsItHolds`
  - `TestAReloadKeepsUnchangedAccountsAndDropsRemovedOnes`
- DB test `TestSeveralAccountsPerOperatorCanBeActive` **replaces** `TestOnlyOneAccountPerOperatorCanBeActive`.
- The old router tests pass unchanged.

**Risks.**

- **The account list is the operator's job.** If an operator adds a second Airtel account and lists no agents on
  either, an agent's traffic is spread across both. An agent not linked to one of those customer ids is then refused
  there (`rcs_agent_not_linked`) and refunded. List agents per account (`rcs-connection agents`) when adding a second
  account.
- **Routing reads the account, not the launch row.** I chose to keep the list on the account rather than the launch
  for three reasons:
  - Launches are tenant tables under RLS, and the router would have to read them on the hot path.
  - `UNIQUE (agent_id, carrier)` would forbid one agent on several accounts.
  - Jio already models it this way: its secrets live on the account.

## Fix 5: webhook ingest off the synchronous path (a650624)

**Measured before.** The main session watched ClickHouse `query_log` for 10 minutes during the RCS load test:

- Each TrustSignal delivery webhook took about 15.2 s, at about 37 webhooks/s.
- ClickHouse ran at about 157% CPU while the API sat idle.
- The cause was two queries per webhook:
  - `FindMessageByCarrierRef`: `carrier_ref` is in no key, so 24,075 calls read 803 M rows.
  - `LoadMessageState` with `FINAL` and no `created_at`: 24,186 calls read 3.43 bn rows.

**What changed.**

- `receiveRCSWebhook` sends delivery events to `queueRCSDelivery` (`internal/api/carrier_webhooks.go:156`). It
  appends the report to the **receipt log** under `CARRIER = RCSIntegrations[vendor]` and answers **200 once the
  report is on disk**. If the report is not on disk within 5 s, it answers **503** so the carrier sends it again.
- The `Settler` then settles in batches:
  1. `RecentSends` in memory.
  2. `message_refs` by key.
  3. Messages read by primary key, with `created_at`.
  4. References still unknown are retried for 2 min, then looked up once **per batch**, not per webhook.
- With no receipt log, reports go to the Settler's in-memory queue. With neither a log nor a Settler, the old
  synchronous path stays. Template and inbound events are unchanged.
- **Refs were already written.** `message_refs` *are* written for every accepted RCS message on all three send paths
  and on late outcomes (`refsFor`, `batch.go:597`, via `pageWrite` and `messageWrite`). The gap was only that the
  webhook never read them. `TestAnAcceptedRCSMessageRecordsItsCarrierReference` pins the RCS keying.
- **nginx** (`deploy/nginx/relay-api.conf:30-44, :109-125`):
  - `/v1/carrier-webhooks/rcs/` gets its own zone, `relay_carrier_webhooks`, at **2,000 r/s per address, burst
    4,000**. Before, the general 30 r/s per-IP zone applied, which capped all of Jio at about 450 webhooks/s.
  - Access logging is off for this path: the token is in the path, and at carrier rates the log would be most of the
    disk's writes.
  - `proxy_read_timeout` is 15 s.
  - nginx is installed by hand; see the file header. `nginx -t` was not run, because nginx is not installed on this
    machine.

**Tests.**

- `internal/api/rcs_webhook_queue_test.go`:
  - `TestAnRCSDeliveryWebhookIsLoggedNotLookedUp` posts delivered and read TrustSignal webhooks through the real chi
    route. It asserts both are on disk as `TRUSTSIGNAL:TS-42`, and that **the `carrier_ref` lookup is never called**
    (the seam `findMessageByCarrierRef` fails the test if it is).
  - `TestAnRCSDeliveryWebhookNotOnDiskAsksTheCarrierToRetry`
- `internal/sending/rcs_refs_internal_test.go`: `TestAnAcceptedRCSMessageRecordsItsCarrierReference`

**Risks.**

- **Settlement is now asynchronous.** A message becomes `delivered` about 100 ms to 1 s after the webhook is
  answered, as SMPP DLRs already do.
- **The existing DB webhook tests still exercise the synchronous path.** The test harness starts no Settler or
  receipt log, so none of them run the queued path end to end; that needs the load test.
- **A report for a message whose ref was never written** (a crash between the carrier's accept and the write) waits
  2 min, then costs one batched scan. The same is true for SMS today.
- **No ClickHouse skip index was added.** It is not needed while the synchronous path is unused.

## Fix 6: the SMPP window (53fdc80)

**Finding.** Nothing below the stored row caps the window:

- The database checks only that it is greater than 0, and the contract has no maximum.
- `SMPPBind` sizes `window`, `bulkWindow` and its worker pool from it (`smpp.go:205-222, :533`).

So no change to the code path was needed. The ceiling is now documented where the window is configured, and checked
at boot.

**What changed.**

- `SMPPWindowCeiling` (window ÷ response time) and `SMPPWindowNeeded` (ceil of TPS × response time), in
  `internal/connector/smpp_window.go`.
- The planning response time, `SMPPExpectedResponse`, is 100 ms. The measured 30 ms was against a fake SMSC, and real
  operators run DLT scrubbing inline before they answer.
- Comments at `SMPPConfig.WindowSize` and at the connection-create default (`connections.go`). The contract's default
  of 10 is 100/s at 100 ms.
- `BootSMPP` warns once per active sending bind whose window cannot carry its `max_tps`, and names the window it needs
  (`smppWindowWarnings`, `connections.go:704`). Example: "window 10 carries at most 100/s at 100ms, below max_tps 500;
  set window_size to at least 50".

**Tests.**

- `TestAnSMPPBindsCeilingIsItsWindowOverTheResponseTime`
- `TestBootWarnsOfABindWhoseWindowCannotCarryItsTPS`

**Action for operators.** Set `windowSize` to 64–128 on every bind through the existing `PATCH` connection route,
within what each operator allows.

---

## Tests for the main session to run (I ran none of these)

**DB and integration tests.** They skip here without `TEST_*`. Migrations 00104 and 00105 must be applied first, and
`make test` applies them.

1. `make test`, the full suite on the server. This is the real gate.
2. If narrowing:
   - `make test RUN='RCS|Rcs|CarrierWebhook|Webhook|LateSubmit|Settle|Campaign'`
   - Must pass, new: `TestAnRCSAccountsRateReachesTheRouter`, `TestSeveralAccountsPerOperatorCanBeActive`.
   - Must still pass, existing: `TestAnEnabledJioAccountBecomesAnRCSOperatorWithinAReload`,
     `TestAnUnusableAccountIsReportedAndLeftOut`, `TestRCSSecretsAreSealedAtRest`,
     `TestTheEnvironmentsCarrierStillWins` (`internal/api/rcs_connections_test.go`).
   - The e2e files must still pass: `rcs_send_e2e_test.go`, `rcs_trustsignal_e2e_test.go`,
     `rcs_google_e2e_test.go`, `rcs_carrier_test.go`, `webhook_real_events_test.go`, `client_ip_trust_test.go`
     (`internal/api`).
   - In `internal/sending`: `rcs_operator_choice_test.go`, `campaign_rcs_test.go`, `service_test.go`,
     `coalesce_test.go`, `settler_test.go`.
3. Migration round trip on a scratch database:
   - `goose up` to 00105, then `down` to 00103, then `up` again.
   - Down past 00105 must fail while two accounts of one vendor are active. That is expected.

**Load tests,** with `cmd/loadtest --channel rcs` (fake TrustSignal plus DLR generator, in `.worktrees/rcs-scale`),
serially on the 2 vCPU stack:

1. **Webhook ingest, the priority.** Run the same DLR rate that measured 15.2 s per webhook, then step up to 2k, 5k
   and 10k/s. Expect:
   - p99 webhook answer in low milliseconds (fsync group commit).
   - No `WHERE carrier_ref = ?` and no `messages FINAL WHERE tenant_id = ? AND id = ?` without `created_at` in
     `system.query_log`.
   - `Settler.Unmatched` stays 0.
   - ClickHouse CPU falls from about 157%.
2. **Pacing.**
   - One TrustSignal account with `rcs-connection rate <id> 200`. The fake carrier counts requests per second: no
     second exceeds 200, and throughput stays near 200/s.
   - The same again with `--burst-percent 20 --burst-window 30`. No second exceeds 240, and no 30 s window exceeds
     6,000.
3. **Throttle retry.**
   - The fake answers 429 (with and without `Retry-After`) for about 20% of requests. Expect zero
     `carrier_throttled` refunds and every message eventually accepted.
   - Watch `RCSRouter.Retrying()` drain, then hand-check one late acceptance in ClickHouse: `queued`, then
     `accepted`, then `delivered`, charged once.
4. **Concurrency.**
   - A single campaign on an unpaced account, compared with the base commit (about 107 msg/s per campaign at a
     150 ms fake round trip). Expect several times higher.
   - 10 campaigns on one paced account. The account's rate holds.
5. **Several accounts.** Two TrustSignal accounts at TPS 300 and 100 with the same agent listed. Expect a 3:1 split
   at the fake.
6. **SMPP window.** Fake SMSC at 100 ms. Window 10 compared with 64 on a 500 TPS bind: expect about 100/s against
   about 500/s, and the boot warning for the first.

## Not done, or left as found

- **Pre-existing `-race` failure** (left as found): SMPP tests run together under `-race` fail on the base commit,
  because `TestAThrottledSubmitIsRetriedNotRefused` changes package variables while a `sendLater` goroutine from
  another test is still running.
- **Shared limiter not built:** the Redis/GCRA limiter for several nodes. Only the interface and the seam exist.
- **Airtel code 9020** (MSG_QUEUE_FULL) is still treated as final; Airtel to confirm.
- **Batch capability checks** were not added. Neither were Jio/Vi token refresh off the global mutex, nor TrustSignal
  bulk sending (`carrier-apis.md` §6, items 5, 7 and 8).
- **Webhook acknowledgement:** with no receipt log configured, webhooks are acknowledged from memory, the same as SMPP
  receipts without a log. Production should set `RECEIPT_LOG_DIR`.
