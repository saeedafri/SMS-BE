# A/B: does Relay need Kafka and Redis? (21 Dec 2026, commit 8c2d2af)

Question: Relay on one 2-core server runs the API, Postgres, ClickHouse and Redis, and Kafka could be added. Which ones
does a send need, and what does each cost? This run answers that for Kafka and Redis by measuring the same RCS load
with each switched off. ClickHouse cannot be switched off: without it Relay builds no sending service
(`internal/api/campaigns.go` `rawSendingService`), so there is nothing to measure.

## Setup

- The local OrbStack twin of production (`scripts/local-stack.sh`): Debian VM with 2 vCPU and 8 GB, production's
  container limits and ClickHouse config. It runs on a Mac (Apple M5), not on Hostinger's EPYC host.
- The API built from `main` at `8c2d2af`.
- Load: `loadtest --channel rcs --tenants 10 --n 100000`. Ten campaigns of 1 lakh launch at once (10 lakh messages);
  a fake TrustSignal-style carrier answers each send in 50 ms, posts "delivered" 2 s later and "read" 1 s after that.
  Unpaced. The loadtest deletes its tenants and empties the ClickHouse message tables after each run, so every run
  starts from the same state.
- Variants, interleaved A B C C B A to cancel drift:
  - **full**: Kafka broker running, `BUS_DRIVER=kafka`, `BUS_SHADOW_PUBLISH=true` (`scripts/kafka.yml`), Redis up.
  - **nokafka**: Kafka container stopped, API without the bus settings (default `BUS_DRIVER=local`), Redis up.
  - **noredis**: Kafka and Redis containers both stopped. The API's boot ping fails and it runs with no Redis
    client: abuse guard, login limits, API send rate and frequency caps are off (they fail open), live updates off.
- Per-container CPU and memory for API, ClickHouse, Postgres and Redis come from the loadtest's own `docker stats`
  sampling. Kafka's and the whole box's come from an in-VM sampler (`/proc/stat`, `free`, `docker stats` every 2 s)
  over each run's window.

## Results (measured)

| Run | Variant | Wall s | Sends/s | Settled/s | Webhooks/s | API cores | CH cores | PG cores | Redis cores | Kafka cores | Box busy % | Box RAM MiB | API MiB | CH MiB | Kafka MiB |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| r1-full | full | 252 | 7,359 | 4,041 | 8,107 | 0.62 | 0.70 | 0.06 | 0.00 | 0.10 | 92 | 4,420 | 736 | 1152 | 334 |
| r2-nokafka | nokafka | 330 | 6,325 | 3,064 | 6,128 | 0.64 | 0.75 | 0.07 | 0.01 | 0.00 | 91 | 4,003 | 636 | 1159 | 0 |
| r3-noredis | noredis | 370 | 6,002 | 2,734 | 5,477 | 0.65 | 0.77 | 0.07 | 0.00 | 0.00 | 93 | 3,904 | 615 | 1144 | 0 |
| r4-noredis | noredis | 296 | 6,729 | 3,411 | 6,821 | 0.64 | 0.76 | 0.06 | 0.00 | 0.00 | 91 | 3,988 | 648 | 1104 | 0 |
| r5-nokafka | nokafka | 258 | 7,050 | 3,927 | 7,856 | 0.64 | 0.75 | 0.07 | 0.00 | 0.00 | 92 | 4,057 | 661 | 1104 | 0 |
| r6-full | full | 282 | 7,080 | 3,591 | 7,194 | 0.61 | 0.72 | 0.06 | 0.01 | 0.15 | 93 | 4,582 | 711 | 1121 | 505 |

Every run: 10 lakh accepted by the carrier, 10 lakh delivered and read, **wallets exact** (₹3,50,000.00 charged =
expected), 0 webhook failures, 0 errors. Run r6 had 56 webhook retries, all of which succeeded.

Averages per variant (two runs each):

| Variant | Settled/s | Sends/s | Kafka cores | Box RAM used |
|---|---|---|---|---|
| full (Kafka + Redis) | 3,816 | 7,220 | 0.10–0.15 | 4,420–4,582 MiB |
| nokafka | 3,496 | 6,688 | – | 4,003–4,057 MiB |
| noredis (and no Kafka) | 3,073 | 6,366 | – | 3,904–3,988 MiB |

## What it means

- **Switching Kafka or Redis off does not make Relay faster.** Runs of the *same* variant differ by up to 25%
  (nokafka 3,064 vs 3,927; noredis 2,734 vs 3,411), more than the gap between variants, and the variants without
  Kafka and Redis came out no faster. Throughput is set by the API and ClickHouse (about 0.62 and 0.74 of the 2 cores
  in every variant), not by the optional parts.
- **Kafka costs memory and a little CPU:** 0.10–0.15 of a core on average and about 450–550 MiB of box RAM (the
  container itself held 334–505 MiB). Nothing consumes what it carries. On a 2-core box with under 5 GB available, it
  should stay off until Relay runs on several servers.
- **Redis costs nothing measurable:** 0.00–0.01 of a core and under 4 MiB in these runs. It protects the API
  (abuse bans, login lockout, per-tenant send rate) and drives the live campaign screens. Keep it.
- **ClickHouse and Postgres are essential**, Redis is kept, Kafka stays off. That is how production already runs.

## Files

- `r<N>-<variant>.json`, `.log`: each run's report and progress log.
- `wall.txt`: start and end of each run (Unix seconds).
- `scripts/`: `ab.sh` (build, clean, run one variant), `seq.sh` (the A B C C B A order), `kafka.yml` (the Kafka
  overlay), `clean.sql` (removes earlier load-test tenants), `analyze.py` (the table above).
