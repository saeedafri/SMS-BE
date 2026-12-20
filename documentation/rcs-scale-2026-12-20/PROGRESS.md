# RCS at 400-500 crore/day — progress (started 2026-12-20)
User asks: send 100 / 400 / 500 crore RCS messages a day, hundreds of thousands msg/s, minimal storage; research and
reverse-engineer TrustSignal and "Sigma" (Sigmo, TrustSignal's RCS brand) to see how they claim hundreds of crores in
seconds; multiple servers, Kafka and other high-performance tech. Keep going across token resets.
Base: branch integration/hardening (2d5ef6b, unpushed; deploys broken since 19 Dec). Never push to main.
Reverse engineering: PUBLIC artifacts only (website JS, published SDKs/apps, docs), no logins, no credentials, no load on their servers.

- [ ] A carrier-apis.md: send/bulk endpoints, per-request recipients, rate limits, DLR webhooks (repo PDFs: TrustSignal, Airtel IQ, Jio JBM, Vi RBM, Google RBM)
- [ ] B trustsignal-research.md: TrustSignal/Sigmo claims, architecture signals, REA on public artifacts, India RCS market + carrier limits
- [ ] C RCS load test mode (cmd/loadtest --channel rcs: fake TrustSignal + DLR webhook generator) + baseline msg/s on 2 vCPU
- [ ] D design: RCS path for 100k-500k msg/s (bulk send, Kafka, DLR ingest tier, outcome store, node sizing, cost)
- [ ] E implement the first high-throughput changes + measure
- [ ] G core scaling: same load tests at OrbStack 2 / 4 / 8 vCPU (after agent C frees the stack; restore 2 vCPU after) -> capacity-500-crore.md §5
- [ ] F REPORT.md

## 2026-12-20 user: 500 crore/day (not 5): methods (multithreading, multi-core, sync), feasibility of more cores/RAM.
- capacity-500-crore.md written (measured 77 us CPU/msg -> busy hour ~19 cores at 70%); prices: Hostinger KVM8, AWS c8g.4xlarge Mumbai ~$315, Hetzner AX102 ~EUR259.
