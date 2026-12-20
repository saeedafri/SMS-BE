# Real RCS capacity on a Hostinger-identical box — measured

21 Dec 2026. Every number below was **measured** on this run, unless it is marked "calculated from the measured rate".
Raw files: `runs/` (one log + JSON + in-box resource samples per round).

## The box

| | Hostinger (read from the server) | Test box |
|---|---|---|
| OS | Debian 13 (trixie) | Debian 13 (trixie), OrbStack machine `relay-hostinger` |
| CPU | 2 vCPU, AMD EPYC 9354P | 2 vCPU, Apple M5 (arm64, native) |
| RAM | 8 GB | 8 GB |
| Docker | 29.9.3, Compose v5.7.0 | 29.10.2, Compose v5.8.1 |

Running on it — everything that will be pushed to Hostinger (branch `test/rcs-merged`, `e2f1784`): Relay API,
Postgres 16, ClickHouse 24.8, Redis 7, plus **Kafka 4.3.2 switched on** with shadow publish (every settled message is
also written to Kafka — more work than Hostinger will do, where Kafka stays off until a second server exists).
Same memory limits as production. The load generator and the fake RCS carrier (TrustSignal-style API: 50 ms per send,
then a **delivered** and a **read** webhook per message) run on the Mac, outside the 2-core box, like a real carrier.

## Results

### Bursts

| Run | Sends/s | Fully settled/s (send + delivered + read) | Result |
|---|---|---|---|
| 1 campaign × 1 lakh | 4,811 | 4,302 | all delivered + read, wallets exact, 0 errors |
| 10 campaigns × 1 lakh | 7,129 | 3,922 | 20 lakh webhooks (7,844/s), wallets exact, 0 errors |

### Sustained: 1 crore RCS messages, 10 rounds of 10 campaigns × 1 lakh, back to back

| Round | Sends/s | Settled/s | Webhooks/s | Round time incl. setup | Wallet | Errors |
|---|---|---|---|---|---|---|
| 1 | 6,326 | 2,914 | 5,828 | 421 s | exact | 0 |
| 2 | 6,234 | 2,724 | — | 447 s | exact | 0 |
| 3 | 6,329 | 3,034 | — | 420 s | exact | 0 |
| 4 | 6,549 | 2,928 | — | 445 s | exact | 0 |
| 5 | 5,679 | 2,396 | 4,792 | 489 s | exact | 0 |
| 6 | 6,034 | 2,489 | — | 476 s | exact | 0 |
| 7 | 6,132 | 2,890 | — | 414 s | exact | 0 |
| 8 | 6,123 | 2,734 | — | 442 s | exact | 0 |
| 9 | 6,427 | 2,909 | — | 456 s | exact | 0 |
| 10 | 6,258 | 2,841 | 5,708 | 419 s | exact | 0 |

- **1 crore messages: all delivered and read, 2 crore webhooks, 0 errors, every wallet exact.**
- **Whole run: 1 crore in 4,429 s (73.8 min) = 2,257 msg/s end to end**, including creating 1 crore test
  contacts and cleaning up between rounds.
- Settled rate per round: **2,396 – 3,034 msg/s** (no downward trend: round 10 = 2,841).
- Webhook latency (our API answering the carrier): p50 44–50 ms, p99 0.84–1.07 s.

### What the 2 cores were doing (sampled inside the box every ~3 s while busy, 1,080 samples)

| Component | Avg cores | p95 cores | Peak | Memory avg / peak |
|---|---|---|---|---|
| **Whole box** | **1.85 of 2** | 1.98 | 2.00 | 4.6 / 5.2 GB of 8 |
| API (Relay) | 0.52 | 0.94 | 1.11 | 758 / 1,040 MiB (limit 1.5 GiB) |
| ClickHouse | 0.57 | 0.94 | 1.29 | 1,062 / 1,447 MiB (limit 2 GiB) |
| Postgres | 0.26 | 1.54 | 1.98 | 905 / 1,228 MiB (limit 2 GiB) |
| Kafka | 0.14 | 0.67 | 0.97 | 540 / 679 MiB (limit 1.25 GiB) |
| Redis | 0.01 | 0.02 | 0.04 | 5 / 8 MiB |

**The box is CPU-bound** (1.85 of 2 cores on average). Memory is not the limit (5.2 GB peak of 8). Postgres peaks
come from the test creating 1 lakh contacts per campaign; real campaigns reuse existing contact lists.

### Storage (measured growth per round)

ClickHouse: **115–127 bytes per RCS message** (messages, events, server log). Postgres: ~0–1 byte per message
(plus 800 bytes per *new contact*, a test artifact).

## Does 10 crore RCS a day fit on one Hostinger-sized box?

10 crore/day needs **1,157 msg/s** on average.

| Case | Needed | Measured capacity | Fits? |
|---|---|---|---|
| Spread over 24 h | 1,157/s | 2,257/s end to end (incl. setup); 2,396–3,034/s per round | **Yes** — 1.95× headroom on the end-to-end rate |
| Inside Google's promotional RCS hours only (07:00–22:00, 15 h) | 1,852/s | same | **Yes** (1.2× on the end-to-end rate) |
| Inside 10:00–21:00 only (11 h) | 2,525/s | 2,396–3,034/s per round | **Borderline** — fits only at the better rounds' rate |
| Busy hour at 3× the average | 3,472/s | max 3,034/s sustained | **No** — busy-hour peaks queue and finish later |

Calculated from the measured rate: at 2,257 msg/s, 10 crore takes **12.3 hours**. Storage at the measured
~120 B/message is ~12 GB a day (the outcome-store design that cuts this to megabytes is built but not yet wired in).

**Answer: yes — one 2-core / 8 GB box running everything (including Kafka) carries 10 crore RCS a day if the traffic
is spread through the day; it cannot absorb a 3× busy hour.** For busy hours and for higher volumes, more boxes are
needed — that is the next test (two or more twins with Kafka actually distributing the work).

## What this test does not prove

1. **CPU type:** Apple M5 cores here vs AMD EPYC 9354P on Hostinger — per-core speed may differ. Running the same
   test on the Hostinger server itself is the only way to remove this.
2. **The real carrier:** the fake carrier answers in 50 ms. Airtel's real latency and its TPS limit (40–300/s per
   account) are separate; this test measures **our** system only.
3. **24 hours of accumulation:** each round's data was removed afterwards; a full day of ClickHouse data and merges
   was not held on the box.
4. **SMS at the same time:** RCS only. SMS and RCS together share the same 2 cores.

## Reproduce

`runs/scripts/`: `deploy.sh` (build `test/rcs-merged` for linux/arm64,
start the stack + Kafka on the Debian machine via `DOCKER_HOST=ssh://relay-hostinger@orb`), `kafka.yml` (single broker,
shadow publish on), `run.sh` (one load test + in-box sampler) and `sustained.sh` (10 rounds). Outputs are in `runs/`.

## Scaling to 4 vCPU (21 Dec, same twin resized to 4 vCPU / 16 GB, limits scaled ×2, carrier account paced at 15,000 TPS)

| Run | Sends/s | Settled/s | Box CPU busy | Problems |
|---|---|---|---|---|
| 2 vCPU, 10 × 1 lakh (sustained rounds) | 5,679–6,549 | 2,396–3,034 | 1.85 of 2 cores | none |
| 4 vCPU, 10 × 1 lakh, 1,024 webhooks in flight | 4,241 | **4,252** | ~2.7 of 4 cores | 10,700 (1.1%) `carrier_unreachable` |
| 4 vCPU, 2,048 webhooks in flight | 2,444 | 2,754 | — | 15,733 `carrier_unreachable`, 6,784 webhook errors |

Measured CPU cost is the same at both sizes: **~1,500–1,600 settled RCS messages per second per busy core**
(2 vCPU: 2,786/s on 1.85 cores; 4 vCPU: 4,252/s on ~2.7 cores).

At 4 vCPU the box was **not** the limit (one third of its CPU idle): 2,035 sends in flight at 4,241/s means each send
took ~480 ms against a carrier that answers in 50 ms. The fake carrier and webhook generator run on the same Mac
(10 cores shared with the VM) through OrbStack's host networking; that path saturates near 4,000–7,000 RCS/s. **Higher
core counts cannot be measured honestly on this Mac**: the next measurement needs the carrier simulator on a separate
machine.

Bug found under load: a send whose reply is lost or late after the carrier accepted it is refunded as
`carrier_unreachable` (`internal/connector/rcs_trustsignal.go:206`, `rcs_airtel.go:438`), while the carrier delivers it
(6,209 "delivery receipt matched no message"). Fix: treat "sent, reply lost" as unknown — keep the hold, wait for the
carrier's webhook, refund only at expiry.
