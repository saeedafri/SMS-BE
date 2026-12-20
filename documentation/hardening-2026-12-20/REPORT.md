# SMS-BE hardening report — 20 Dec 2026

Everything below is on the local branch **`integration/hardening`** (worktree `SMS-BE/.worktrees/hardening`,
last commit `2d5ef6b`). **Nothing is pushed**: a push to `main` deploys to production. All tests ran on the
OrbStack copy of production (2 vCPU / 8 GB, same images and limits), one test at a time.

## 1. Short answers

| You asked | Answer |
|---|---|
| Does what the other agent fixed work? | **Mostly yes, and it is not in production.** Its pushed commit `d0828a9` has never deployed: every deploy since 19 Dec fails at "Upload" (GitHub cannot reach the server; sshd sees no attempt). Production still runs `41f56a0` (15 Dec). The code itself passed the full suite, but two reviews found **6 high-severity bugs** in it and the 3 unmerged branches — one of them a process crash. All are fixed and tested. |
| Fix bugs, test end to end | **30 review findings triaged; every high and medium fixed** (§3). Full database suite + 29 new tests + load tests pass on the final branch. |
| Much faster app (ignore operator throttling) | **1 campaign: 3,410 → 14,580 msg/s (4.3×). 10 campaigns: 16,498 → 22,280 msg/s. API: p50 62 → 39 ms.** The API process now uses ~0.65 of a core at 22k msg/s; ClickHouse is the busiest component (§4). |
| Storage: what happened, fix it, comply | Real traffic costs **239 B/message** today (not the 88 B first measured). Fixed now: **≈145 B** (−39%), no double counts, the DPDP 1-year floor. **Megabytes/day needs the next phase** (§5). |
| Kafka / multi-server ready to switch on | **Built and off by default** (§7): Kafka 4.x adapter, config, 3-broker cluster files, replica templates, runbook. |
| India's real volume; can we do 100–400 (200) crore/day? | TRAI 2026: **250–273 crore commercial SMS/day** (230 was an older figure). One 2-vCPU node carries ~61 crore/day with realistic peaks; **200 crore/day ≈ 5–6 such nodes for the busy hour, ~19 for minute bursts** (§6). |

## 2. What the other agents shipped, and its state

| Work | Where | State |
|---|---|---|
| Parallel bind fan-out, writer flush at 1,000 rows, batched late submits, Redis pool 128, shared RCS client | `d0828a9`, **pushed to main** | **Not deployed** (deploy failing). Contained a crash bug (§3 #1) |
| Idempotency claims, `no_rate` refusal, RCS boot order | branch `claude/lucid-meitner-3bc942` | Merged here; 1 high bug fixed |
| "Every hold comes back exactly once" | branch `claude/nostalgic-brahmagupta-d21c21` | Merged here; reconciler cost and table growth fixed |
| Sealed TOTP, hashed tokens, required operator MFA, test keys, redacted stdout | branch `claude/xenodochial-fermi-3a61e9` | Merged here; MFA takeover fixed |

**Deploy blocker (you must look):** runs 50509198048 and 50580131137 fail at "Upload". The server is up (disk 36%),
the pinned host key matches, but sshd logged no connection from GitHub at those times, so it is stopped before the
server — most likely Hostinger's panel firewall or a changed `HOSTINGER_HOST` secret. The run log needs a GitHub login:
https://github.com/saeedafri/SMS-BE/actions/runs/50580131137. I did not change anything on the server.

## 3. Bugs found and fixed (reviews: `review-sendpath-money.md`, `review-idempotency-security.md`)

| # | Severity | Bug | Fix (commit) | Proven by |
|---|---|---|---|---|
| 1 | **High** | ClickHouse blip + a late `submit_sm_resp` = nil-pointer panic, **control-api dies** (`d0828a9`) | retry with backoff + recover (`22be74b`) | unit test |
| 2 | **High** | Late operator answers dropped on any error and on every deploy → delivered messages later refunded | retried, isolated, written to the receipt log, drained at shutdown (`3cab368`) | `TestABigLateBatchIsAppliedOnceAsOneUnit` (2,000 in 122 ms) |
| 3 | **High** | Reconciler rescanned the 6 h band with FINAL up to 40×/tick: 225–1,000 crore rows per 15 min at 100 crore/day | reads each message once from a saved position (`1531a07`…) | 3 reconciler DB tests |
| 4 | **High** | `message_releases` grew forever (~10–20 GB/day at 100 crore) | pruned after 4 days (`7bc9650`) | DB test |
| 5 | **High** | Keyed API send timed out in the queue was **sent and charged twice** | atomic queue ownership; outcome stored on the key (`d1486d5`) | `TestAKeyedSendQueuedPastTheWaitIsNotSentTwice` |
| 6 | **High** | **MFA takeover**: enrol overwrote an enabled factor (operators and users) | enrol refused (409) while MFA is on (`422e9c1`) | 2 DB tests |
| 7 | Medium | Test key's answer replayed to a live send | key scope by environment (`dc27a7a`) | DB test |
| 8 | Medium | `idempotency_keys` never purged (hundreds of GB/day at scale) | hourly purge of keys > 24 h (`dc27a7a`) | DB test |
| 9 | Medium | Crash after journaling left the key without an answer | recovery stores answers; shutdown waits (`ae826c5`) | DB test |
| 10 | Medium | Migration 00095 blocked password resets etc. until secrets sealed | triggers instead of CHECK (`e5c3ca3`) | DB test |
| 11 | Medium | Required MFA + no encryption key = operators locked out; no reset | `operator-admin mfa-reset`, boot error (`bd3fee8`) | DB test |
| 12 | Medium | Journal refunds bypassed "refund once" → possible double refund | via `ReleaseHolds` (`0cf013e`) | updated DB test |
| 13 | Medium | Holds without a journal / `sendOne` could stay held forever | `pending_holds` on every path (`612f2c2`) | DB test |
| 14 | Medium | Full late queue blocked the bind read loop | one read, one refund tx, one write per batch (`9e26ff6`) | DB test |
| 15 | Medium | Multi-part SMS: a timed-out middle segment stopped the rest but charged the whole message | rest sent on late OK, else refunded (`179f831`) | `TestALateSegmentStillSendsTheSegmentsAfterIt` |
| 16 | Medium | Holds unsafe with 2 nodes (resume/sweep race) | delete-first + live-page tracking (`95c052a`, `6b7040d`) | 4 DB tests |
| 17 | Medium | **Retried ClickHouse flush double-counted** events, rollups and live campaign counts | dedup tokens + dependent-view dedup + CH migrations 014/017 (`ebba974`, **`8573dd5`** — found by our test run) | `TestARetriedFlushIsStoredOnceAndADifferentOneIsNot` |
| 18 | Low | Wallet deadlock order, late refunds without campaign id, reconciler miscounts, DB password and emails in logs | `a580eaf`, `aad971a`, `22a97af`, `05f7d22` | tests |
| — | Merge | Unjournalled batch could send messages whose hold a sweep had released (two fix branches meeting) | `da4087f` (coalesce.go) | build + suite |
| — | Tests | 21 RCS tests depended on leftover data; 1 test raced parallel cleanups; load tool broke on required MFA | `6a720f3`, `2d5ef6b`, `c3d3156` | suite green |

Still open (lower risk, listed in the review files): a key-rotation keyring for sealed secrets; page outcomes are
written asynchronously (not journaled); the idempotency claim runs before the rate limiter; test-key sends count
against the live daily cap; a ~2 ms crash window for late answers (the reconciler still refunds after 48 h).
**Frontend contract change needed:** add a 409 response to `enrollMfa` and `operatorEnrollMfa`.

## 4. Speed (fake SMSC: 30 ms submit answer, 2 s receipts, 5% undelivered, 8 binds × window 100)

| Build | 1 campaign (2 lakh) | 10 campaigns (10 lakh) | API 6,000 req/s |
|---|---|---|---|
| Production `41f56a0` | 3,410 msg/s | 16,498 msg/s | 0 errors, p50 92 ms (earlier run) |
| Other agents merged | 10,645 | 17,773 | p50 62 ms |
| + storage fixes | — | 18,261 | — |
| **Final branch** | **14,580** | **22,196 / 22,280** | **0 errors, p50 39 ms, p99 235 ms** |

What made it faster (`perf-hot-path.md`): SMPP writes coalesced into one `write(2)` (16.6% of CPU before), PDUs built
once per page with a bounded worker pool, GSM-7 table encoding, link/template checks cached, pointer-free recent-sends
cache (GC pause 15.6 → 1.6 ms), webhook work skipped when nobody subscribed, profile-guided build (`default.pgo`), and a
group-commit ClickHouse writer. Every message settled and every wallet balanced in every run. One 10-campaign run
right after the full test suite gave 9,077 msg/s; three clean runs gave 21,022–22,280.

At 22k msg/s the API uses ~0.65 core, ClickHouse ~0.8, Postgres ~0.25: the 2-vCPU box is now limited by the databases
sharing it, so more speed on one node means a bigger node or moving ClickHouse/Postgres to their own machines.

## 5. Storage (`storage-fixes.md`, `../architecture-study/storage-lab.md`)

**What happened:** on realistic data (random numbers, personalised texts, real receipts) a message costs **239 bytes**:
`messages` 148 (each state change writes a full new row version; random 16-byte UUIDs; the raw receipt and rendered text
duplicate parsed fields; LZ4), `message_events` 42 (3 rows repeating the row's own times), `message_refs` 48 (RocksDB
string keys, 50 h). The first figure of 88 B came from sequential numbers and one text.

| Fix (on this branch) | Bytes/message |
|---|---|
| Today | 239 |
| ZSTD(1) on every column (CH migration 015) | ≈165 (−31%, lab-measured) |
| Standard receipts stored as `''`, rebuilt exactly on read | ≈145 (estimate) |
| No duplicates on retry; refund/idempotency tables pruned | prevents growth that would have been 10–20+ GB/day |

On the load test's synthetic data the same fixes took ClickHouse from 74 to 56–57 B/message (−23%).

| Messages/day | Today (239 B) | This branch (≈145 B) | Next phase: outcome per message (0.189 B, measured) |
|---|---|---|---|
| 100 crore | 239 GB | ≈145 GB | **189 MB** |
| 200 crore | 478 GB | ≈290 GB | **378 MB** |
| 273 crore (all India, Q2 2026) | 652 GB | ≈396 GB | **516 MB** |
| 400 crore | 956 GB | ≈580 GB | **757 MB** |

**Megabytes per day is reachable only with the next phase** — store each fact once: deterministic message ids,
frozen audience snapshots and template versions, per-recipient keys for erasure. The outcome store is built and
benchmarked on branch `feat/compact-outcome-store`; it is not yet wired to the send path. API/OTP sends to numbers
never seen before still cost ≥ ~7.4 B each (the number is new information), so the business-wide figure depends on
your campaign/API mix (≈1.5 GB/day at 100 crore for 85/15).

**Compliance on this branch:** DPDP Rules r.8(3) — from 13 May 2027 every message record is kept ≥ 365 days whatever the
tenant chose, and the tenant's 30/90/180 days erases only the text (`MESSAGE_LOG_LEGAL_MIN_DAYS`,
`MESSAGE_LOG_LEGAL_MIN_FROM`); whole day-parts are dropped instead of row deletes. Logs mask phone numbers and emails and
no longer show the ClickHouse password. OTP values are never stored. Open: whether the server is in India (CERT-In
logs 180 days and the company books need an Indian copy), and counsel on r.8(3) (`../architecture-study/compliance.md`).

## 6. India's volume and 200 crore/day (`india-volume-2026.md`)

TRAI: ~250 crore/day commercial SMS (Jan–Apr 2026), 273 crore/day (Apr–Jun 2026); a Jul–Sep release gives an
inconsistent figure (likely a typo). RCS is ~12 crore/day and WhatsApp business ~13 crore/day nationally.

| Per day | Average | Busy hour (3×) | Minute peak (12×) | 2-vCPU nodes: busy hour / minute peak |
|---|---|---|---|---|
| 100 crore | 11,574/s | 34,722/s | 138,889/s | 3 / 10 |
| 200 crore | 23,148/s | 69,444/s | 277,778/s | 5 / 19 |
| 273 crore | 31,597/s | 94,792/s | 379,167/s | 7 / 26 |
| 400 crore | 46,296/s | 138,889/s | 555,556/s | 10 / 38 |

Node counts assume the measured ~22k msg/s per 2-vCPU node at 70% target and linear scaling, which is not yet tested.
100 crore/day is ~40% of India's commercial SMS (Tanla-scale); 200 crore is ~75–85%.

## 7. Multi-server, pre-built (`multinode-kafka.md`, `deploy/multinode/RUNBOOK.md`)

- `internal/bus`: port with a local adapter (today's behaviour) and a Kafka adapter (franz-go: idempotent producer,
  acks=all, transactions, consumer groups, TLS/SASL); one conformance suite passes on both (Kafka via in-memory kfake).
- Config `BUS_DRIVER`, `KAFKA_*`, `NODE_ID`, `NODE_ROLE`, `BIND_LEASE_*` with 25 refusal tests; split roles are refused
  until their safeguards exist, so two nodes can never bind the same operator accounts.
- Optional shadow publish of settled outcomes (no numbers, no text). Bind-lease table (migration 00103, tested).
- `deploy/multinode/`: 3-broker Kafka 4.3 KRaft compose + idempotent topic script, app-node overlays, Postgres
  replica and ClickHouse 2-replica/3-Keeper templates, nginx upstream, and the step-by-step runbook.
- Before a second node can serve traffic: lease enforcement in the bind loop, the SMPP edge as its own process, an
  outbox, settlement/webhook workers reading Kafka, and a replicated `message_refs` (RocksDB does not replicate).

## 8. What you need to decide or do

1. **Fix the deploy blocker** (§2) — nothing reaches production until then.
2. **Approve shipping `integration/hardening`**: review, then merge to `main` (which deploys). Migrations 00099–00103
   (Postgres) and 014–017 (ClickHouse) run automatically in the deploy.
3. Frontend contract: 409 on the two MFA-enrol operations.
4. Counsel: DPDP r.8(3) scope; server location for CERT-In.
5. Next phase for megabytes/day: deterministic ids + frozen snapshots + wiring the outcome store.

Branches (local only): `integration/hardening` (everything), and its parts `fix/storage`, `perf/hot-path`,
`feat/multinode-kafka`, `fix/review-idem-sec`, `fix/review-money`; `feat/compact-outcome-store` (next phase).
