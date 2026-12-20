# RCS at 400-500 crore/day — progress (started 2026-12-20)
User asks: send 100 / 400 / 500 crore RCS messages a day, hundreds of thousands msg/s, minimal storage; research and
reverse-engineer TrustSignal and "Sigma" (Sigmo, TrustSignal's RCS brand) to see how they claim hundreds of crores in
seconds; multiple servers, Kafka and other high-performance tech. Keep going across token resets.
Base: branch integration/hardening (2d5ef6b, unpushed; deploys broken since 19 Dec). Never push to main.
Reverse engineering: PUBLIC artifacts only (website JS, published SDKs/apps, docs), no logins, no credentials, no load on their servers.

- [x] A carrier-apis.md (NO bulk send anywhere; defaults Airtel 40 + Jio 200 TPS = 240 msg/s = 2.1 crore/day; Jio per-agent user caps -> >=58 agents for 500 crore promo; Relay: 429 = final failure+refund, 1 account per carrier, nginx 30/s webhooks): send/bulk endpoints, per-request recipients, rate limits, DLR webhooks (repo PDFs: TrustSignal, Airtel IQ, Jio JBM, Vi RBM, Google RBM)
- [x] B trustsignal-research.md: TrustSignal/Sigmo claims, architecture signals, REA on public artifacts, India RCS market + carrier limits
- [x] C RCS load test mode (cmd/loadtest --channel rcs: fake TrustSignal + DLR webhook generator) + baseline msg/s on 2 vCPU
- [x] D design: RCS path for 100k-500k msg/s (bulk send, Kafka, DLR ingest tier, outcome store, node sizing, cost)
- [x] E implement the first high-throughput changes + measure (feat/rcs-throughput 7 commits; after-fix RCS measured, see 17:20 note)
- [x] G core scaling: same load tests at OrbStack 2 / 4 / 8 vCPU (after agent C frees the stack; restore 2 vCPU after) -> capacity-500-crore.md §5
- [x] F REPORT.md (full DB suite on test/rcs-merged 64cbb0e+44786ee merge: 27 packages ok, exit 0)

## 2026-12-20 user: 500 crore/day (not 5): methods (multithreading, multi-core, sync), feasibility of more cores/RAM.
- capacity-500-crore.md written (measured 77 us CPU/msg -> busy hour ~19 cores at 70%); prices: Hostinger KVM8, AWS c8g.4xlarge Mumbai ~$315, Hetzner AX102 ~EUR259.
- 15:00 B done (no public "crores in seconds" claim; Sigmo = TrustSignal dashboard; REA on public SDK: bot+template endpoints only, no bulk send; Google RBM 1 number/request).
- E started: agent on branch feat/rcs-throughput (.worktrees/rcs-throughput): per-account token bucket + 429 retry, account pool per carrier,
  shared per-account dispatcher sized TPS x RTT, webhook intake (skip lookup when id echoed, batch lookups, ack after durable queue, nginx exemption), Jio token refresh off hot path.
- C (RCS load test mode) still running in .worktrees/rcs-scale.

## 2026-12-20 15:20 user: per-operator SMS+RCS capacity (TPS, TRX, what operators report vs we measure, what to request for 500 crore/day)
- Airtel written reply received: SMS 500-600 TPS/connection (1,000 max), binds unlimited with approval, no SMS sandbox; RCS 200-300 msg/s/connection (Google approval to raise), RCS sandbox doc. Delivery status codes NOT provided.
- operator-capacity.md written (definitions, Airtel vs our numbers, bind counts for 100/500 crore, follow-up questions). §6 other operators pending carrier-apis agent (resumed + extended to SMS).
- [x] H operator-capacity.md §6 filled (Jio, Vi, VIDEOCON, BSNL; RCS carriers) from carrier-apis.md
- 15:45 trustsignal-research.md done (no public "crores in seconds"; TrustSignal 100B+/yr ~3,170 msg/s avg; no bulk send endpoint found; Airtel public: 25k per batch, 15 s delivery).
- E started: agent on branch feat/rcs-throughput (.worktrees/rcs-throughput): 429 retry, per-account limiter, multi-account per carrier, async webhooks + nginx zone, RCS concurrency, SMS window config.
- 15:55 parent session measured RCS webhooks at ~15.2 s each (~37/s): full scans on messages.carrier_ref + FINAL lookup without created_at
  (store/messages.go ~708-712). Forwarded to the rcs-throughput agent (fix 5: refs + created_at + batching). integration/hardening has 9bcefab (totp gitignored) -> merge before shipping.
- 16:20 baseline (rcs-baseline.md): send 308 msg/s/campaign, 2,976 for 10 (16 in flight ÷ 50 ms); webhooks 42-50/s total, 11 s each; ~50 us CPU/msg.
  Asked agent C to stop the long settle and finish. rcs-throughput fixes done (7 commits). Merged test branch test/rcs-merged (.worktrees/rcs-merged) =
  integration/hardening 9bcefab + feat/rcs-scale + feat/rcs-throughput: clean, build/vet OK; internal/bus Kafka conformance FAILS on base too
  (timing-sensitive under machine load) -> fix after load tests. NEXT: after-fix RCS load tests on test/rcs-merged (webhook ingest rate, per-account cap, 429 retry, 1/10 campaigns), then core scaling G.
- 16:52 stopped agent C's stuck settle (pid 87789). Stack rebuilt from test/rcs-merged (PG 105). Running after-fix RCS tests -> runs/after-rcs-1x1L.json, after-rcs-10x1L.json.
- 17:00 agent C done: baseline 1x1L 308 msg/s send, 50.5 webhooks/s, settle 43 min, CH reads 19 bn rows; 10x 2,976 msg/s, ~30 webhooks/s. Leftover ~10 lakh sent messages + 10 tenants on local stack (after-fix numbers conservative).
- 17:20 AFTER-FIX RCS (test/rcs-merged, 2 vCPU, 50 ms fake TrustSignal, DLR+READ): 1x1L send 7,735/s (was 308), webhooks 14,152/s (was 50.5), settle 1L in 26 s (was 43 min);
  10x1L send 8,193/s (was 2,976), webhooks 9,639/s (was ~30), 10L settled in 220 s, wallets exact, 0 errors. Send now at the 512 in-flight cap (512/50ms).
  Remaining: messages FINAL reads 1,081 calls x ~291k rows (cache misses) -> next optimisation. 1x run: read_at 101,375 vs 100,000 (leftover baseline rows; 10x exact).
- NEXT G: core scaling with a local-only compose override scaling container CPU/mem limits, fresh stack (nuke+up), SMS+RCS at 2/4/8 vCPU.
- 17:35 G running: scratchpad/scale/run.sh (nuke -> 2 vCPU, then 4 and 8 with LOCAL-ONLY limit override; SMS 32 binds, RCS webhook-concurrency 2048; RCS sends capped by unpaced 512 in-flight); restores 2 vCPU/8 GB. Log: scratchpad/scale/run.log, results runs/scaling/.
- 18:40 G done: vertical scaling barely helps (SMS flat ~26k, RCS webhooks +15% at 4 vCPU; 30 campaigns -> Postgres contention 13k). Fixed 2 clock bugs: Kafka record timestamp (6e16bca), reconciler deadline (44786ee) on integration/hardening, merged into test/rcs-merged; unit tests all pass. Full DB suite on test/rcs-merged running. D design written. NEXT: REPORT.md.
