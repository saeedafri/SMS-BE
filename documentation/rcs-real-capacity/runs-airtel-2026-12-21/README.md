# RCS through a faithful fake Airtel IQ, with strict checks (21 Dec 2026)

Earlier capacity runs used a fake TrustSignal-style carrier. These runs drive Relay's **real Airtel code path**:
`AirtelRCS.Submit`, Airtel's 429 handling, per-customer-ID pacing, and Airtel-format webhooks parsed by
`ParseAirtelWebhook` at `/v1/carrier-webhooks/rcs/airtel/{token}`. The fake (`cmd/loadtest/airtel.go`) checks Basic
auth, customer ID, sub-account, agent and template on every send. It answers `INITIATED` with a `messageRequestId`,
refuses with HTTP 429 above a per-customer-ID limit (a 1-second window, as Kong's limiter counts), and posts
DELIVERED, READ and Google's 404 "operation blocked" failure as Airtel's webhooks do.

Setup: the local OrbStack twin (2 vCPU, 8 GB, production's limits), API from `main` (`8c2d2af`), **production's
shape: no Kafka**, Redis on. Price 35 paise a message.

## Strict checks (every run; any failure exits non-zero)

- No message sent to the carrier twice (same template and number).
- No malformed or unauthorised request reached the carrier.
- Every request answered 429 was sent again.
- Every message settled: none left queued or sent; delivered + failed = recipients = sent to the carrier.
- Every message settled exactly once (one terminal event per message).
- Wallets charged = delivered × 35 paise; refunds = failed × 35; holds = (delivered + failed) × 35, to the paisa.
- No webhook given up; every receipt matched a message Relay sent.
- API runs: every send answered 202, each with its own message ID, and Relay holds exactly the accepted sends.

## Results so far (measured)

| Run | What | Carrier requests | 429s (all retried) | Delivered / failed | Result |
|---|---|---|---|---|---|
| `smoke` | 2 campaigns × 5,000, 2 customer IDs paced at 266/s, 0.5% refused at send, 1% failed after | 10,000 | 0 | 9,851 / 149 | **ALL PASS** |
| `smoke-429` | 2 × 10,000; Relay set to 400/s per ID, Airtel allows 266/s (Airtel grants less than configured) | 20,980 | 980 | 19,791 / 209 | **ALL PASS**: no loss, no double send, no wrong refund |
| `api-3lakh` | 3 lakh through `POST /v1/messages` at 2,500/s, 8 customer IDs × 316/s | 300,000 accepted | 27 | 298,467 / 1,533 | **ALL PASS**; 2,492/s sustained; HTTP p50 42 ms, p99 317 ms; API to carrier p50 352 ms, p99 1.24 s |

## The 10-crore run (in progress)

10 crore RCS through `POST /v1/messages`, as ten back-to-back runs of 1 crore (`10cr-api-01` … `10`). The harness
keeps a record per send in memory, so one process cannot hold 10 crore. All data is kept, so Postgres and ClickHouse
grow to the full 10 crore. 8 customer IDs, Relay paced at 316/s each, the fake allowing 316/s each; the API asked
for 2,500/s (the rate needed for 10 crore in the 10:00–21:00 window). 0.2% refused at send, 0.5% failed after,
30% read. `10cr-wall.txt` records each crore's start, end and whether every strict check passed; `10cr-stats.csv`
the box's CPU and memory every 2 s.

### Per crore (measured; updated as each finishes)

| Crore | API sends/s (asked 2,500) | HTTP p50 / p99 | Delivered / failed (refunded) | 429s, all retried | Strict checks |
|---|---|---|---|---|---|
| 1 | **2,131** (1 crore in 4,694 s) | 297 ms / 1.08 s | 99,30,324 / 69,676 | 1,801 | **ALL PASS**; wallets ₹34,75,613.40 = delivered × 35 paise |

During crore 1 the box ran at 91–98% of its 2 cores (API ~0.75 core, ClickHouse ~0.56–0.68): through the API, 2 cores
carry about 2,000–2,400 RCS a second, falling as stored data grows. Crore 2 started at about 1,870/s.

A first attempt at 19:16 mixed a campaign process and an API process on one stack and was stopped within two
minutes: each load-test process deletes every "Load test Airtel" connection at setup, so the second one removed the
first one's connections. That was the harness, not Relay; the runs above use one process at a time.

## Commands

```bash
LOADTEST_RCS_TPS=266 loadtest --channel rcs --rcs-vendor airtel --accounts 2 --airtel-tps 266 --tenants 2 --n 5000 --dlr-fail-pct 1 --rcs-fail-pct 0.5 --read-pct 30 --smsc-host host.orb.internal --out smoke.json
```

```bash
LOADTEST_RCS_TPS=400 loadtest --channel rcs --rcs-vendor airtel --accounts 2 --airtel-tps 266 --tenants 2 --n 10000 --dlr-fail-pct 1 --read-pct 30 --smsc-host host.orb.internal --out smoke-429.json
```

```bash
LOADTEST_RCS_TPS=316 loadtest --channel rcs --rcs-vendor airtel --accounts 8 --airtel-tps 316 --tenants 4 --n 1 --api-sends 300000 --api-rate 2500 --api-concurrency 1024 --read-pct 30 --dlr-fail-pct 0.5 --smsc-host host.orb.internal --out api-3lakh.json
```

The 10-crore loop is `run10cr-api.sh` in this folder.
