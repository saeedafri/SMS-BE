# Throughput study — progress (started 2026-12-20)
Resume point if the session was cut off. Tick items as done.
- [x] competitors.md (background research agent: web + Agent Reach github)
- [x] Load tests on OrbStack 2 CPU/8 GB: SMS multi-campaign, single campaign, API; RCS path
- [x] Bottleneck profile (pprof / docker stats) of the single-campaign limit
- [x] Storage per message measured (ClickHouse + Postgres) -> 100/400 crore projection
- [x] Logs: where/what/retention
- [x] data-fields.xlsx (every Postgres + ClickHouse table/column, row growth per message)
- [x] REPORT.md (final answers)

## Findings so far
- Baseline (prod code): 1 campaign 3,395-3,410 msg/s; 10 campaigns 16,498 msg/s; API 6k/s clean.
- Root causes: SMPPRouter.Submit sends to binds one after another (smpp.go ~956) AND MessageWriter 100ms flush (campaigns.go:753). Each alone gives +0-8%; both: 1 campaign 12,197/s, 10 campaigns 21,144/s (CPU-bound, 2 vCPU).
- Local-only experiment edits (NOT committed): internal/connector/smpp.go (parallel binds), internal/api/campaigns.go (EXPERIMENT_WRITE_INTERVAL), internal/connector/zz_rcs_throughput_experiment_test.go, deploy/local/api.env line EXPERIMENT_WRITE_INTERVAL=10ms.
- RCS Airtel adapter: 8 workers per page; 1 campaign 39-154 msg/s (200-50ms latency); 32 campaigns 256 in flight -> 1,259-4,884/s, far over Airtel's 40 TPS per customer id.
- Run JSONs in runs/.
