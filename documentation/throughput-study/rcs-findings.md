# RCS at 100 crore/day: where the limit is (2026-12-20)

Target: 1,000,000,000 RCS messages a day = **11,574 msg/s average**, about **35,000 msg/s** at a 3x peak.
For promotional traffic squeezed into India's 7 am to 10 pm window (15 h), the average is **18,519 msg/s**.

**Verdict: no. Today the deployed setup tops out at about 2 crore RCS a day (2% of the target), and only if the code respected carrier TPS, which it does not.**
In order, the limits are:
1. Carrier TPS, with **one account per carrier**.
2. nginx's 30 req/s per-IP limit on carrier webhooks.
3. A ClickHouse query for every webhook.
4. A fixed concurrency of 16 requests per campaign.
5. The default HTTP transport, which opens a new TLS connection for most requests.
6. 2 vCPU, which cannot take in about 35k webhooks/s (3 per message).

Switching from Go to Rust would fix none of these.

---

## 1. Code path (file:line)

Campaign page (500 contacts, `internal/sending/batch.go:22`)
→ `assignLegs` (`legs.go:212`): one bulk reachability call per page, only when a fallback exists (`legs.go:301-344`). Rich content makes a **sequential** per-contact `Capability` call (`legs.go:272-283`).
→ `pagePipeline.send`, with **`pagesInFlight = 2`** (`campaign.go:649`)
→ `carrierFor("RCS").Submit` (`batch.go:396`)
→ `RCSRouter.Submit` (`rcs_router.go:77-95`) groups by carrier and calls each carrier's gateway **one after another**
→ the vendor `Submit` → `submitEach` (`connector.go:197-232`), **`const workers = 8`** (`connector.go:198`): **one HTTP POST per message**. No adapter uses a bulk send endpoint.

API `POST /v1/messages` → `Coalescer` (8 shards, batch ≤1000, `coalesce.go:54-64`)
→ `acceptBatch` journals the batch and answers the caller (`send_journal.go:464-516`)
→ a **goroutine per batch, unbounded** (`send_journal.go:513`)
→ `submitOutbound` (`coalesce.go:787-810`)
→ the same `submitEach`.

### Per adapter

| Adapter | HTTP client in production | Concurrency | Rate limiter / TPS cap | Bulk send | Retries | 429 handling |
|---|---|---|---|---|---|---|
| Airtel IQ `rcs_airtel.go` | `HTTP` is nil, so `client()` builds `&http.Client{Timeout:15s}` on **http.DefaultTransport (MaxIdleConnsPerHost=2, no MaxConnsPerHost)** (`:50-55`; built at `api/rcs_connections.go:119`, `cmd/control-api/main.go:279`) | 8 per `Submit` call (`connector.go:198`) | **None.** The comment at `:367-372` says "capped well under 40 TPS", which is false: 8 workers at 100 ms is 80 TPS per page, multiplied by pages, campaigns and API batches | none (docs show no batch send); bulk is only for capability (500–10,000) | none | `carrier_throttled` (`:415`) → **terminal `carrier_rejected` + refund** (`sending/service.go:642-648`) |
| Vi RBM `rcs_vi.go` | nil → default (`:47-52`) | 8 | none. Token endpoint is 60 TPM; the token mutex is taken on **every** call (`:200`) | no | 1 retry on 401 only | 429 maps to plain `carrier_rejected` (`:389-413`) |
| Jio JBM `rcs_jio.go` | nil → default (`:63-68`) | 8 | none. One mutex for all assistants, **held across the token HTTP call** (`:282`) | no (batch only for capability, floor 500) | none | `carrier_throttled` (`:368,:389`) → terminal |
| Google RBM `rcs_google.go` | nil → default (`:65-70`) | 8 | none | no | none (messageId is idempotent, but this isn't used) | `carrier_throttled` (`:193`) → terminal |
| Trustsignal `rcs_trustsignal.go` | nil → default (`:48-53`) | 8 | none | no; one `/api/v1/rcs/with_fallback` call per message (`:197`) | none | `carrier_throttled` (`:203`) → terminal |

**One account per carrier.** `RCSRouter.gateways` is `map[carrier]RCSGateway` (`rcs_router.go:22-25`). `ReloadRCSConnections` does `active[carrier] = c` (`api/rcs_connections.go:158-159`), so a second active account for the same carrier replaces the first. You cannot add Airtel customer IDs to add TPS.

**Timeouts.** A 15 s timeout becomes `carrier_unreachable`, which is recorded as `carrier_rejected` and refunded, even though the carrier may already have accepted the message.

**Fallback.** SMS fallback runs only on `undelivered` (`fallback_after_failure.go:19-23`), never on throttling. A throttled message is lost: refunded and never sent. Each failure also runs its own one-message `SendBatch` plus a Postgres `GetCampaign` (`:29-60`).

### DLR webhook `POST /v1/carrier-webhooks/rcs/{vendor}/{token}` (`api/carrier_webhooks.go:39`)

Cost of each webhook:

1. **nginx.** The path falls under `location /`: `limit_req` = **30 r/s per source IP, burst 60**, plus `limit_conn 100` (`deploy/nginx/relay-api.conf:23-29, 94-96`). The bypass only applies to `Bearer sk_` keys, and carriers send none. Anything above that gets a 429, the carrier retries, and the message stays `accepted` until the reconciler expires and refunds it.
2. TLS at nginx, proxy to Go, allowlist and token check, then parse. Parsing costs **1.1 µs, 480 B, 11 allocs** (measured).
3. **A synchronous ClickHouse query per DELIVERED/READ/FAILED**: `store.FindMessageByCarrierRef` (`carrier_webhooks.go:163` → `store/messages.go:698-718`). It reads `messages` (ORDER BY tenant_id, created_at, id) through a bloom index only (`db/clickhouse/003`). There is no date bound and the TTL is 365 days (`004`), so every lookup probes every partition.
   - This is unnecessary. RCS refs are **already written** to `message_refs` and the `Recent` cache by `refsFor` (`sending/batch.go:530-545`), and `Settler` resolves them in batches (`settler.go:236-270`). The webhook doesn't use it.
4. `ApplyDeliveryReport` → `Settler.Settle` (`service.go:666`, `settler.go:103`), batched 5,000 at a time or every 100 ms (`settler.go:88`). The HTTP request waits for that batch.
5. **Two app log lines per webhook**: `carrier_webhooks.go:187` and `api/logging.go:126`. Both go to stdout and to ClickHouse `server_log`, kept 1 year (queue 50k, `store/server_log.go:47-50`). nginx writes a third line to its access log.
6. Airtel sends SENT, DELIVERED and sometimes READ: **about 2–3 webhooks per message**. SENT is ignored but still pays steps 1, 2 and 5.

At 100 crore/day that is **about 23–35k webhooks/s on average and up to about 100k/s at peak**.

---

## 2. Carrier-side limits (documented)

| Carrier | Limit | Source |
|---|---|---|
| Airtel IQ | "By default, all new accounts are allocated a baseline throughput of **40 TPS per customer ID**." Excess gets 429; raise it by emailing IQ support | *Airtel IQ – RCS API Documentation* v2.1, "Rate Limits & Throughput (TPS)", p.6 (p.5 in the "(1)" copy) |
| Airtel IQ | Bulk capability check: min 500, max 10,000 numbers. **No bulk send** | same, "Bulk Phone Number Check Request", PDF p.45 |
| Airtel/Google | 429 RESOURCE_EXHAUSTED on agent quota, "including quotas associated with reputation model and business times in India" | same, "Standard Google codes", PDF p.67 |
| Vi RBM | Group 1 (send, single capability, revoke) is an account-level TPS; spikes up to +20% allowed if the 30 s average holds. Group 2 (bulk capability) is in TPM. **Value not published** ("contact rbm-support@virbm.in") | *ViRBM_RCS_APIs_Ver_9.pdf* §5, §5.2 (printed pp.40-42) |
| Vi RBM | Token endpoint: 60 TPM per client | same, printed p.4 |
| Jio JBM | "a minimum of **200 TPS** is allocated at an account level as default", split across brands and assistants; increases take about 3 working days | *JBM Account onboarding & Assistant creation 3.3*, "TPS Allocation", p.10 |
| Jio JBM | Errors 9 and 28: account TPS exceeded | *Jio BM User and API Integration Guide v2.3*, pp.32-33 |
| Jio/Google, India promotional | Send only **7 am–10 pm**. **4 A2P msgs per user per assistant per 28 days** (HIGH 8, MEDIUM 4, LOW 2). Distinct users per agent per 28 days: **LOW 1 M (default for new), MEDIUM 25 M, HIGH 300 M**. Transactional and OTP are exempt | JBM onboarding 3.3, pp.7-8 |
| Trustsignal | **Unknown.** Rate limit and bulk size are open questions #34–35 | *TRUSTSIGNAL_REQUIREMENTS.pdf* pp.4, 11 |
| Google RBM direct | Not documented in the repo | — |

### Accounts needed at default TPS

| | TPS | per day | for 11,574/s | for 35k/s | for 18.5k/s (15 h window) |
|---|---|---|---|---|---|
| Airtel customer ID | 40 | 34.6 lakh | **290** | 875 | 463 |
| Jio account | 200 | 1.73 crore | **58** | 175 | 93 |

**Commercial cap (promotional).** 100 crore/day is 2,800 crore per 28 days. A HIGH-tier agent can send at most 30 cr users × 8 = 240 cr per 28 days, so the platform needs at least 12 HIGH-tier agents. New agents start at LOW (20 lakh per 28 days): you would need about 14,000 of them. Transactional and OTP traffic is exempt.

---

## 3. Experiments (in-process, Mac, GOMAXPROCS=2)

The original `zz_rcs_throughput_experiment_test.go` was already gone from the tree when Go became available ("no tests to run"). Its content, as I read it at the start, is saved at `/private/tmp/claude-501/s/999138699686/scratchpad/zz_rcs_original.go`.

I wrote the same experiment plus TLS and CPU variants as a temporary `internal/connector/zz_tmp_rcs_exp2_test.go`, ran it, and deleted it. A copy is at `/private/tmp/claude-501/s/999138699686/scratchpad/rcs_exp2_test.go.txt`; output is in `/private/tmp/claude-501/s/999138699686/scratchpad/rcs_exp_run2.txt` and `/private/tmp/claude-501/s/999138699686/scratchpad/rcs_exp_run3.txt`. Setup: a fake Airtel with fixed latency, 500-message pages, the real `AirtelRCS.Submit`.

| Case | Latency | Pages in parallel | msg/s | Peak in flight | New conns | CPU µs/msg (client + fake server) |
|---|---|---|---|---|---|---|
| plain HTTP, tuned | 50 ms | 1 / 32 | 156 / 4,985 | 8 / 256 | 8 / 256 | 81 / 48 |
| plain HTTP, tuned | 100 ms | 1 / 32 | 79 / 2,510 | 8 / 256 | 8 / 256 | 84 / 46 |
| plain HTTP, tuned | 200 ms | 1 / 32 | 40 / 1,264 | 8 / 256 | 8 / 256 | 78 / 47 |
| **TLS, production client (HTTP nil → DefaultTransport)** | 100 ms | 1 | 79 | 8 | 115 per 1,000 msgs | 358 |
| TLS, tuned | 100 ms | 1 | 79 | 8 | 8 | 99 |
| **TLS, production client** | 100 ms | 32 | **1,549 (−38%), 12 of 32,000 failed** | 256 | **23,979 / 32,000** | **1,236** |
| TLS, tuned | 100 ms | 32 | 2,480 | 256 | 271 | 59 |
| **TLS, production client** | 100 ms | 128 | **2,830; 2,086 of 128,000 failed** | 1,024 | 57,791 | 649 |
| TLS, tuned | 100 ms | 128 | 9,233 | 1,024 | 1,555 | 70 |
| TLS, tuned, MaxConnsPerHost 512 (CPU ceiling) | 5 ms | 64 | **45,691 at 1.70 cores** | 512 | 512 | **37** |

Reading the results:
- **Rate = 8 × pages ÷ latency, exactly.** Concurrency is the limit, not CPU.
- The production client keeps 2 idle connections per host. At 256 in flight, **75% of requests make a new TLS handshake**: CPU per message goes up **21×**, 2 vCPU saturate at about 1.6k/s, and some requests fail and are refunded as `carrier_unreachable`. Against a real carrier, each handshake also adds 1–2 RTTs.
- With keep-alive, outbound HTTP costs about 37 µs/msg covering both ends, so 35k/s costs about 0.7–1.3 cores.
- Some failures in the 1,024+ in-flight runs come from macOS loopback (listen backlog) and are partly a harness artifact. A run at 2,048 in flight was invalid for that reason and was discarded.
- I did not measure the webhook handler end to end: it needs ClickHouse.

---

## 4. Capacity and the binding constraint

| Path | Formula | 50 ms | 100 ms | 200 ms |
|---|---|---|---|---|
| One campaign | 2 pages × 8 / L = 16/L | 320/s | **160/s (1.4 cr/day)** | 80/s |
| 32 campaigns (`CAMPAIGN_CONCURRENCY`) | 512/L | 10,240/s | **5,120/s** | 2,560/s |
| Concurrency needed for 35k/s | 35,000 × L | 1,750 | 3,500 | 7,000 |

- One tenant sending 10 crore in one campaign takes about 7 days at 100 ms.
- Hosting matters: CLAUDE.md names 189.72.144.98 (a LACNIC range), while TRUSTSIGNAL_REQUIREMENTS says "AWS Mumbai". **Verify this.** If the host is far from India, RTT is about 300 ms and every number above drops 3×.

| Limit today | Value | Per day |
|---|---|---|
| Carrier TPS, one account each (Airtel 40 + Jio 200; Vi, Google, Trustsignal unknown) | **240 TPS** | **2.07 crore (2.1%)** |
| Code vs. TPS | 2.5k–10k req/s against 40 TPS | **about 98% of attempts get 429 → refunded, never sent** |
| nginx on webhooks | 30 req/s per carrier IP | about 9–13 lakh messages settled per carrier IP |
| ClickHouse lookup per webhook | unbounded bloom probe | estimated hundreds to about 1k/s on 2 vCPU (**not measured**); gets worse as the table grows |
| 2 vCPU | SMS pipeline measured 16.5k/s (21k/s with fixes), CPU-bound (`documentation/throughput-study/PROGRESS.md`). RCS adds TLS out plus about 3 HTTPS webhooks in per message | **estimate: about 5–8k RCS msg/s after every code fix = 43–69 cr/day. Below target, and well below the 35k/s peak** |

**Binding constraint today:** carrier TPS combined with one account per carrier, about 2 crore a day. Because there is no limiter, traffic above that is refunded rather than queued.

After that is fixed, the next walls are:
1. nginx's per-IP limit on webhooks.
2. The per-webhook ClickHouse lookup.
3. The fixed 16/L concurrency per campaign.
4. 2 vCPU against about 35k inbound webhooks/s plus 11.5k outbound requests/s.

**Rust:** no. The losses are design and config. **Kafka:** not needed for sending. For webhooks, use the existing SMPP `ReceiptLog` → ack → `Settler` pattern instead.

---

## 5. Code changes, ranked by impact

1. **A TPS limiter per carrier account, shared by all callers, and requeue on throttle.**
   - Replace the fixed workers in `submitEach` (`connector.go:197-232`) with the limiter.
   - Map 429 to pending-with-retry, not `carrier_rejected` (`sending/service.go:626-649`).
   - Fix Vi's 429 mapping (`rcs_vi.go:389-413`) and the false comment (`rcs_airtel.go:367-372`).
   - Add a `tps` setting to `rcs_connections`.
2. **Several accounts per carrier**, weighted by TPS. Key the router by account (`rcs_router.go:22-25, 77-95`), stop the overwrite at `api/rcs_connections.go:158-159`, and map agent → account.
3. **Webhook ingest.**
   - (a) Give `/v1/carrier-webhooks/` its own nginx location without limit_req/limit_conn, protected by the allowlist (`relay-api.conf:94-96`).
   - (b) Replace `FindMessageByCarrierRef` (`carrier_webhooks.go:163`) with `Settler.Receipt` (`settler.go:93`), which uses `Recent` and `message_refs` already filled by `refsFor` (`batch.go:530-545`). Write to `ReceiptLog`, then ack.
   - (c) Answer SENT immediately. Drop the per-event log (`carrier_webhooks.go:187`), and sample the 2xx access log for webhooks (`logging.go:126`). Otherwise that is about 6 billion log lines a day kept for a year.
4. **Concurrency per account = TPS × p99 latency, shared across campaigns and the API.** This replaces `pagesInFlight=2` (`campaign.go:649`) and `workers=8` (`connector.go:198`), and bounds the per-batch goroutines (`send_journal.go:513`).
5. **A shared, tuned `http.Transport` per account**: MaxIdleConnsPerHost ≥ concurrency, MaxConnsPerHost, HTTP/2, keep-alive. Set `HTTP` where gateways are built (`api/rcs_connections.go:118-136`, `main.go:279-301`). *Measured: 21× less CPU per message, +60% throughput, no dropped requests.*
6. **Rich-content capability check** (`legs.go:272-283`): one sequential call per contact, about 50 s per page at 100 ms. Make it parallel under the limiter, with a per-MSISDN cache.
7. **Token locks.** Vi locks on every call (`rcs_vi.go:200`). Jio holds a global lock across the token mint (`rcs_jio.go:282`): use a per-assistant singleflight.
8. **Timeouts** should become `submitted` (uncertain), not a refunded `carrier_rejected`.
9. **Batch fallback-after-failure** (`fallback_after_failure.go:29-60`).
10. **Infrastructure.** Run webhook ingest on its own instance(s), and confirm the host is in India. Also get the real TPS figures from Vi and Trustsignal, and plan reputation tiers for promotional agents.

---

## Note on the repo

What this agent did to the repo:
- Read files only (cat, sed, grep), plus `go test ./internal/connector`.
- Created, edited (heredoc append and a python rewrite) and finally deleted **only** `internal/connector/zz_tmp_rcs_exp2_test.go`, using `cp` to the scratchpad, then `rm` of that one exact path.

What it did not do:
- It never ran `git checkout`, `git restore`, `git stash`, `git reset` or `git clean`.
- It never touched `smpp.go`, `campaigns.go` or `zz_rcs_throughput_experiment_test.go`.

Timeline:
- The original experiment file existed when it was first `cat`'d.
- By the first successful `go test` run, the file was gone and `git status` no longer listed `smpp.go` or `campaigns.go` as modified.
