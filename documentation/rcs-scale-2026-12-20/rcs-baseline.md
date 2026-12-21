# RCS baseline: Relay's own RCS throughput, end to end (2026-12-20)

What this measures: Relay alone, on the local OrbStack copy of production (2 vCPU, 8 GB VM; API 1.5 GB,
ClickHouse 1.5 CPU / 2 GB, Postgres 2 GB, same images and limits as `deploy/docker-compose.yml`). The carrier
is a fake Trustsignal on the Mac that answers every send after 50 ms and posts delivery and read webhooks back,
so carrier rate limits play no part. Branch `feat/rcs-scale` at `9537bed` (base `integration/hardening` 2d5ef6b).

**Verdict:** RCS is limited by two code constants and one webhook design flaw, not by CPU.

- **Send:** 308 msg/s per campaign and 2,976 msg/s for 10 campaigns. That is exactly 16 requests in flight per
  campaign ÷ 50 ms. The API used about 15% of one core at 3k msg/s, roughly **50 µs of CPU per message**.
- **Delivery webhooks:** **50/s with 1 lakh messages in the table, ~30/s with 10 lakh**, for the whole platform.
  Each webhook waits 11 s (p50; p99 18.5 s), and ClickHouse runs at 150% CPU doing two unindexed lookups per
  webhook. A 1-lakh campaign took 43 minutes to settle its deliveries. At ~30/s, 10 lakh would take over 9 hours.
- At today's code a day of RCS is about **25 crore sends (2,976/s with 10 campaigns running all day) but only
  ~43 lakh webhooks**, i.e. ~21 lakh messages settled with DLR + READ. 500 crore/day needs ~1.16 lakh
  webhooks/s: 2,300× today's ingest.

---

## 1. How to run

```bash
cd ~/All-Codes/SMS-BE/.worktrees/rcs-scale        # or any checkout with cmd/loadtest --channel rcs
export PATH=$HOME/sdk/go1.26.12/bin:$HOME/.orbstack/bin:$PATH
scripts/local-stack.sh up                          # stack from THIS checkout; stop the Hostinger tunnel first
go build -o /tmp/loadtest ./cmd/loadtest

# 1 campaign x 1 lakh, 50 ms carrier, delivery + read webhooks, CPU profile 120 s in
/tmp/loadtest --channel rcs --n 100000 --tenants 1 --rcs-resp-delay 50ms --dlr-delay 10s \
  --profile-at 120s --out runs/rcs-1x1L.json

# 10 campaigns x 1 lakh, launched together
/tmp/loadtest --channel rcs --n 100000 --tenants 10 --rcs-resp-delay 50ms --dlr-delay 10s \
  --profile-at 90s,420s --timeout 25m --out runs/rcs-10x1L.json
```

Run it from the repository root: it reads `deploy/local/test.env` (host URLs) and `deploy/local/api.env`
(`RCS_WEBHOOK_TOKEN`, `CONNECTION_ENCRYPTION_KEY`). It refuses to run against anything but the `relay-local-*`
containers on 127.0.0.1.

What the tool does (`cmd/loadtest/rcs.go`, `rcs_setup.go`):

| Piece | Behaviour |
|---|---|
| Fake Trustsignal (`--rcs-listen 0.0.0.0:9090`, reached as `host.docker.internal`) | `POST /api/v1/rcs/with_fallback?api_key=…` checked like the live API (key, `to`, `template_id`), answers `{"success":true,"result":{"transaction_id":…}}` after `--rcs-resp-delay`; `--rcs-fail-pct` answers `success:false`. Counts requests, accepted, refused, in-flight and peak concurrency |
| Webhooks | One `POST /v1/carrier-webhooks/rcs/trustsignal/<RCS_WEBHOOK_TOKEN>` per event, `{"webhook_type":"rcs_message","transaction_id","status","to","dlrt"}`: `delivered` (or `failed` for `--dlr-fail-pct`) after `--dlr-delay`, then `read` for `--read-pct` after `--read-delay`. `--webhook-concurrency` workers (default 512), optional `--webhook-rate` cap, retries non-200 up to 5 times like a carrier |
| Provisioning | `trustsignal` row in `rcs_connections` (test environment) sealed with the API's key, pointed at the fake, enabled; waits for the API's one-minute reload to mark it healthy. RCS route IN/TRUSTSIGNAL via the operator API (operator MFA login reused). Per tenant: signup, entity registration, RCS agent via `POST /v1/rcs/agents`, approved TRUSTSIGNAL launch, RCS sender with the agent, RCS template approved at the carrier (`carrier_vendor=trustsignal`, carrier template id), n opted-in contacts, wallet funded at ₹0.35/msg ×2 |
| Report | submit and settle msg/s, carrier requests/s and peak concurrency, webhook rate, p50/p90/p99 latency and errors, container CPU/memory (docker stats every 2 s), Postgres and ClickHouse bytes/msg, ClickHouse top queries and part churn, outcomes incl. `read_at`, wallet charged vs expected, API WARN/ERROR lines |
| Profiles | `--profile-at 90s,420s` saves `<out>-profiles/atNs-cpu.pprof` (30 s, `--profile-cpu`) and goroutine dumps (`debug=1` and `debug=2`) from the API's pprof on 127.0.0.1:6060 |
| Cleanup | tenants dropped, ClickHouse message tables truncated, route and RCS connection deleted (`--keep` keeps them) |

---

## 2. Results

Both runs: `--rcs-resp-delay 50ms --dlr-delay 10s --read-pct 100 --read-delay 1s --webhook-concurrency 512`, no failures injected.

| | 1 campaign × 1 lakh | 10 campaigns × 1 lakh |
|---|---|---|
| Messages | 100,000 | 1,000,000 |
| Send window (first to last carrier request) | 325 s | 336 s |
| **Send rate (carrier requests/s)** | **308** | **2,976** |
| Peak carrier concurrency | 16 | 160 |
| **Webhook ingest rate** | **50.5/s** | ****~30/s** (6.7k at 100 s → 40.7k at 1,200 s)** |
| Webhook latency p50 / p90 / p99 / max | 11.4 s / 14.5 s / 18.5 s / 26.3 s | ~17 s each (512 in flight ÷ ~30/s; not captured directly) |
| Webhook errors / retries | 0 / 0 | 0 / 0 |
| Webhooks posted / owed | 135,989 / 200,000 (timed out at 45 min) | 41,777 / 2,000,000 when stopped |
| Settle rate (delivered/s) | 42 | ~30 |
| Time to settle every delivery | ~2,560 s (43 min) | not reached: 39,807 of 1,000,000 delivered when the 25 min timeout hit |
| API CPU avg / peak (% of one core) | 1.8% / 11.6% | 11.6% (docker stats at 274 s, sending at ~3k/s) |
| API memory avg / peak | 398 / 460 MiB | 618 MiB (same sample) |
| ClickHouse CPU avg / peak | **153% / 280%** | **156%** (same sample) |
| ClickHouse memory avg / peak | 855 / 1,160 MiB | 1,215 MiB (same sample) |
| Postgres CPU avg | 0.3% | 0.5% (same sample) |
| ClickHouse bytes on disk / msg | 100 (messages 36, message_events 23, server_log 116 incl. 1-year request logs) | not captured (run stopped) |
| Postgres bytes / msg (campaign) | 2 (contacts 793 B each) | not captured (run stopped) |
| Outcomes | 100,000 delivered, 35,989 read | not captured (run stopped) |
| Wallet | charged 3,500,000 = expected 3,500,000 paise | not captured (run stopped) |
| API log lines | 135,923 × `WARN request refused or slow` (one per webhook) | not captured (run stopped) |

Raw data in `runs/`: `baseline-rcs-1x1L.json` and `.log`, `baseline-rcs-10x1L.log`, and `baseline-profiles/`
(CPU profiles and goroutine summaries). The 10-campaign run was stopped after its submit phase and ~1,300 s of
webhooks, when the numbers were clear, so it has no end-of-run report: its CPU and memory figures are one
`docker stats` sample at 274 s, its webhook rate comes from the progress log, and storage, outcomes and the wallet
check exist only for the 1-campaign run (where the wallet matched to the paisa). The Mac went to sleep for part of
the 10-campaign run. The rates above come from the tool's monotonic progress clock, which was checked against the
profile timestamps during the submit phase.

### Where ClickHouse spent its time (1 × 1 lakh, from `system.query_log`)

| Query | Calls | Total s | Avg ms | Rows read |
|---|---|---|---|---|
| `SELECT <40 columns> FROM messages FINAL WHERE tenant_id = ? AND id = ?` (`store.LoadMessageState`, from the Settler) | 136,028 | **2,435** | 17.9 | **15.0 billion** (110k per call) |
| `SELECT tenant_id, id FROM messages WHERE carrier_ref = ? … ORDER BY version DESC LIMIT 1` (`store.FindMessageByCarrierRef`, in the webhook handler) | 136,501 | **1,646** | 12.1 | **4.2 billion** (31k per call) |
| `INSERT INTO server_log` | 1,680 | 5.6 | 3.3 | – |
| `INSERT INTO message_events` | 1,091 | 3.5 | 3.2 | – |
| `INSERT INTO messages` | 1,091 | 3.1 | 2.8 | – |

Two point lookups per webhook read 19 billion rows to settle 1 lakh messages; all the run's writes together took 12 s.



---

## 3. Profile findings (10 × 1 lakh)

### CPU, 30 s at 90 s in (sending at ~3,000 msg/s; webhooks trickling)

4.5 s of CPU in 30 s = **15% of one core for ~3,000 msg/s, about 50 µs per message**. Cumulative:

| Function | CPU share |
|---|---|
| `connector.submitEach.func1` → `TrustsignalRCS.submitOne` → `call` (`connector/connector.go:208`, `rcs_trustsignal.go:197`) | 23% (HTTP write loop 18%, read loop 11%, JSON encode/decode of one tiny body per message) |
| `sending.(*Service).LaunchCampaign` → `pagePipeline.send` → `prepareBatch` (`sending/campaign.go:687`) | 20% (render 6%, `audience.FillDocument` 6%, `ListContactsAfter` 4%) |
| `store.(*MessageWriter).flush` → `InsertMessages` | 8% |
| `store.WithTenant` (Postgres) | 7% |
| `encoding/json` overall | ~15% |
| GC | ~4% |

At 420 s (sending finished, only webhooks): **400 ms of CPU in 30 s (1.3% of a core)**. The API is idle while
ClickHouse runs at 150%+.

### Goroutines

| Sample | Total | Where they wait |
|---|---|---|
| 90 s | 1,632 | **512 in `Settler.SettleMany` (`sending/settler.go:131`)**, i.e. every webhook in flight, waiting on the one Settler goroutine; 136 in `persistConn.roundTrip` + 160 read/write loops = the 160 carrier requests (10 campaigns × 2 pages × 8 workers); 24+20+20 in `submitEach` (`connector.go:208/217/224`); 10 `pagePipeline.send` (`campaign.go:687`) |
| 420 s | 1,420 | **512 in `Settler.SettleMany`**; the Settler goroutine itself is inside `store.LoadMessageState` (`settler.go:353` → `store/messages.go:326`) waiting for ClickHouse |

---

## 4. Bottlenecks, ranked

1. **Webhook settlement is serial and unindexed: ~50 webhooks/s total** (`api/carrier_webhooks.go:163,182` →
   `sending/settler.go:353` → `store/messages.go:326`).
   The handler resolves the carrier ref to a message id itself, so the request reaches the Settler with
   `MessageID` set and no `CreatedAt`. That skips the Settler's in-memory `Recent` match (step 0,
   `settler.go:238-253`) and its batched `message_refs` lookup (step 1, `:256-268`), and lands in step 3's
   one-at-a-time `LoadMessageState`: `messages FINAL WHERE tenant_id AND id`, without the `created_at` key
   column, so it scans the tenant's rows (110k rows a call at 1 lakh). It runs inside the **single** Settler
   goroutine, so the whole platform settles one RCS event per ClickHouse round trip, and it gets slower as the
   table grows. Fix: hand the Settler the carrier and ref the way SMPP receipts do (`Settler.receipt`/`SettleMany`
   with `Carrier:"TRUSTSIGNAL"`, `CarrierRef`), so a batch of 5,000 resolves from memory or one `message_refs`
   read; drop the handler's lookup. Expected: thousands/s on the same box (SMPP receipts settle that way today).
2. **`FindMessageByCarrierRef` per webhook** (`carrier_webhooks.go:163` → `store/messages.go:789-808`): a scan of
   `messages` by a bloom-filtered `carrier_ref`, with no date bound, 12 ms and 31k rows each at 1 lakh. Fixed by
   the same change as #1 (`message_refs` is already written for RCS by `refsFor`, `sending/batch.go`).
3. **16 carrier requests in flight per campaign** (`connector/connector.go:198` `const workers = 8` ×
   `sending/campaign.go:658` `pagesInFlight = 2`). Send rate = 16 ÷ carrier latency: 308/s at 50 ms, measured
   exactly. 10 campaigns gave 160 in flight and 2,976/s. One big campaign can never pass ~320/s at 50 ms. Fix:
   a per-carrier concurrency budget (e.g. 512–2,048 in flight per gateway) shared by all campaigns and API sends,
   capped by the carrier's contracted TPS, instead of a per-page constant.
4. **One HTTP request per message** to the carrier (`rcs_trustsignal.go:197`). Fine for CPU here (~50 µs/msg in
   total), but every message costs a round trip; at 100k msg/s and 50 ms that is 5,000 requests in flight.
   Needs keep-alive pools sized to it (already 1,024 idle per host, `rcs_http.go`) or a bulk endpoint if
   Trustsignal has one (open question).
5. **Per-webhook overhead**: every webhook logs `WARN request refused or slow` (`api/logging.go:131`, because
   each takes > the slow threshold) plus `carrier delivery report applied` (`carrier_webhooks.go:187`), both
   also shipped to ClickHouse `server_log` for a year: 116 B/msg, more than the message row itself. Drop to a
   sampled counter once #1 makes webhooks fast.
6. **Webhook waits for settlement** (`Settler.Settle` blocks the HTTP response). With #1 fixed it is bounded by
   the 100 ms batch interval, so a carrier needs ~concurrency × 10/s; at 100k webhooks/s that is 10k
   connections. Journal-then-ack (as `ReceiptLog` does for SMPP) would answer in microseconds.

Not bottlenecks at this scale: the API's CPU (15% of a core at 3k msg/s), Postgres (<1% CPU; money moves in
batched transactions), Redis, memory (API peak ~620 MiB).

## 5. What the numbers mean for 100–500 crore/day

| Daily volume | Average msg/s | Webhooks/s (DLR + READ) | Today's ceiling | Gap |
|---|---|---|---|---|
| 100 crore | 11,574 | 23,148 | send ~3k/s with 10+ campaigns; webhooks ~50/s | send ×4, webhooks ×460 |
| 400 crore | 46,296 | 92,593 | same | send ×16, webhooks ×1,850 |
| 500 crore | 57,870 | 115,741 | same | send ×20, webhooks ×2,300 |

CPU is not the constraint yet: at ~50 µs/msg the send path would need ~3 cores for 58k msg/s before
ClickHouse writes are counted. The first two fixes (Settler by carrier ref; a shared per-carrier in-flight
budget) are small code changes and should be measured with this tool before any infrastructure work.
