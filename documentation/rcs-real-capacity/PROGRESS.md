# Real RCS capacity on a Hostinger-identical box — progress (started 21 Dec 2026)
User: no derived numbers. Build an OrbStack Debian instance like Hostinger (Debian 13 trixie, 2 vCPU, 8 GB), run
everything that will be pushed to Hostinger (API from test/rcs-merged, Postgres, ClickHouse, Redis, + Kafka), and
MEASURE how many RCS messages it really settles. First target 10 crore/day (= 1,157 msg/s sustained), then higher.
Hostinger (read 21 Dec): Debian 13 trixie, 2 vCPU AMD EPYC 9354P, 8 GB RAM, Docker 29.9.3, Compose v5.7.0.
Mac CPU is Apple M5 (per-core speed differs from EPYC: report as-is, flag it).
- [x] 1 stop relay-local stack on OrbStack's own engine (down, keep volumes) so it does not share the 2 vCPU
- [x] 2 OrbStack machine relay-hostinger: Debian 13 trixie + Docker CE + compose plugin
- [x] 3 deploy test/rcs-merged stack into it (compose project relay-local, same limits) + Kafka broker, BUS_DRIVER=kafka shadow publish on
- [x] 4 RCS load: warm-up 1 lakh; 10 campaigns x 1 lakh; then sustained run (multiple batches, >= 1 crore total) — fully settled (send + delivered + read webhooks), wallets exact
- [x] 5 measured msg/s sustained, CPU/RAM per container, storage per message, bottleneck -> REPORT.md; 10 crore/day yes/no by measurement

## Results so far (Debian 13 twin, 2 vCPU/8 GB, test/rcs-merged e2f1784, Kafka 4.3.2 shadow publish ON, fake TrustSignal 50 ms, delivered+read webhooks)
- warm-up 1x1L: send 4,811/s, settled 4,302/s, wallets exact, 0 errors.
- 10x1L (10 lakh): send 7,129/s, settled 3,922/s, 2M webhooks (7,844/s), box CPU avg 1.81 of 2 cores (CPU-bound), wallets exact, 0 errors; CH 105 B/msg.
- Running: sustained 10 rounds x 10x1L = 1 crore (scratchpad/twin/sustained.sh) -> runs/sustained-summary.txt
- DONE 21 Dec: 1 crore in 4,429 s = 2,257 msg/s end to end; rounds 2,396-3,034 settled/s; box 1.85/2 cores; all delivered+read, wallets exact, 0 errors. REPORT.md.
