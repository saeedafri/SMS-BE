# Hardening phase — progress (started 2026-12-20 ~10:00 IST)
User asks: (1) verify everything the other agents fixed works; (2) fix bugs found, test end to end;
(3) Kafka & multi-server config pre-built and switchable, not used yet; (4) ignore operator throttling, make OUR app
much faster; (5) storage: explain what happened in detail, fix it, comply with all rules; (6) re-research India's
volume (230 crore/day) and whether 100-400 (200) crore/day is achievable; begin fixing. Keep going across token resets.
Rules: never push to main without the user (push = deploy). Work on branch integration/hardening in worktree
SMS-BE/.worktrees/hardening. DB/integration tests and load tests run ONE AT A TIME on the OrbStack stack.

Facts found:
- d0828a9 (other agent: parallel binds, writer drain, late-submit batching, Redis 128, shared RCS client) is PUSHED but
  NOT DEPLOYED: deploys fail at "Upload" since 19 Dec 16:09Z (runs 50509198048, 50580131137); prod /healthz = 41f56a0.
  sshd logged no attempt from GitHub -> blocked before sshd (Hostinger panel firewall or HOSTINGER_HOST secret). User must check.
- Unmerged peer branches: claude/lucid-meitner-3bc942 (idempotency/no_rate/RCS boot), claude/nostalgic-brahmagupta-d21c21
  (holds exactly once), claude/xenodochial-fermi-3a61e9 (security).

- [x] 1 integration branch (c514574: clean merge, migrations 00095-00098 unique, build/vet/unit tests OK; local stack rebuilt from it, both DBs at 98): main + 3 peer branches merged, builds, unit tests pass
- [x] 2 code review (review-sendpath-money.md: 4 high incl. CONFIRMED nil panic in applyLateSubmits connections.go:721; review-idempotency-security.md: 2 high CONFIRMED) of d0828a9 + 3 branches (agents), bugs listed
- [x] 3 full go test suite on local stack (serial) + load tests (single, multi, API) on integration branch
- [x] 4 bug fixes from 2-3, re-tested end to end
- [x] 5 throughput: batched SMPP writes, GSM cache, regex per template, PGO -> measured
- [x] 6 storage: what happened (report) + fixes (codecs, writer dedup token, refs key, retention per DPDP, outcome store shadow-write) -> measured
- [x] 7 Kafka/multi-server config (feat/multinode-kafka 557d05c+78a0a6c; multinode-kafka.md; NOTE migration 00099_bind_leases clashes with fix-idem-sec reserved 00099 -> renumber on merge) pre-built (deploy/multinode, Bus port + franz-go adapter, flags off) + tests (kfake)
- [x] 8 research (india-volume-2026.md: TRAI 2026 = 250-273 crore/day; 1 node ~61 crore/day at 3x busy hour; 200 crore ~5 nodes busy-hour): India volume 2026 (TRAI), 200 crore/day feasibility for our app
- [x] 9 REPORT.md for the user (final full suite on 2d5ef6b: 26 packages ok, exit 0)

## Running (started ~10:05 IST)
- Full go test suite on local stack (integration/hardening), -p 1 -> scratchpad/fulltest-integration.log
- Agents: review-sendpath-money.md (d0828a9 + holds), review-idempotency-security.md, perf-hot-path.md (worktree .worktrees/perf, branch perf/hot-path),
  storage-fixes.md (.worktrees/storage, fix/storage), multinode-kafka.md (.worktrees/multinode, feat/multinode-kafka), india-volume-2026.md (research).
- Next: when branches land -> merge into integration/hardening, rerun full suite + load tests (single 2 lakh, 10x1 lakh, API 6k) serially.

## Results so far (integration/hardening + 6a720f3 test fix + loadtest MFA fix, uncommitted)
- Full DB suite: all packages pass after fixing a test-isolation bug (21 RCS agent tests depended on leftover routes) -> commit 6a720f3.
- Load: 1 campaign 10,645 msg/s (prod 3,410); 10 campaigns 17,773 (prod 16,498; my 10ms-flush patch 21,144) CPU-bound; API 6k/s 0 errors p50 62 ms.
- Required operator MFA broke cmd/loadtest -> loadtest now enrols TOTP (deploy/local/loadtest-operator.totp) [uncommitted in hardening worktree].
- Review idempotency/security: H1 coalescer timeout -> duplicate send+charge (CONFIRMED: worker never checks pending.ctx, coalesce.go:211-229);
  H2 MFA enroll overwrites enabled factor (CONFIRMED store/operator_mfa.go:59). Mediums: test/live idem key split, crash leaves key without outcome,
  00095 NOT VALID check blocks updates pre-seal, MFA needs encryption key, idempotency_keys never purged (storage!).
- Storage agent asked to replace 1,000-row flush with group-commit flush + cap.
- Fix agents: fix/review-idem-sec (.worktrees/fix-idem-sec: H1 coalescer timeout dup, H2 MFA takeover, idem env split+purge, crash outcome, 00095 check, mfa-reset, log redaction; + review-money #5 journal refunds via ReleaseHolds, #7 pending_holds on no-journal/sendOne)
  fix/review-money (.worktrees/fix-money: nil panic+recover, late outcomes retried/drained, batch apply, incremental reconciler, message_releases retention, holds lease, wallet lock order, late refund ids, reconciler counts)
  perf agent also got review-money #10 (multipart partial segments).
- Merge order planned: perf, storage, multinode, fix-idem-sec, fix-money -> integration/hardening; resolve conflicts; full suite; load tests; REPORT.md.
- 10:30 IST: usage limit stopped all 5 agents; resumed via SendMessage. Saved so far: perf 4 commits (b9a7855 coalesced PDU writes,
  f3e85e6 PDUs before worker pool, 179f831 multipart middle-segment fix, eb12af0 GSM-7 table encode); storage 4 commits (ebba974 dedup,
  273b46a ZSTD(1), dfa12be group-commit flush cap 50k, 25aaf05 standard receipt stored empty); multinode 557d05c bus port+config;
  fix-idem-sec 6 uncommitted files; fix-money nothing yet. Cron re-created (7c4f14ac).
- 10:37 storage agent done (fix/storage: ebba974 dedup, 273b46a ZSTD(1), dfa12be group commit cap 50k, 25aaf05 dlr_raw '' when rebuildable,
  8e2b51d legal retention floor 365d from 2027-05-13 (content-only erase), 5f45d1a env example). Merged into integration/hardening;
  local stack rebuilt: CH migrations 014-016 applied (dedup window 10000 on 3 tables; all cols ZSTD(1) except server_log.attrs ZSTD(3)).
  Running: storage DB tests + full suite (scratchpad/fulltest-storage.log). Then: 10x1lakh load test vs 17,773; CH checks.
- Kafka agent done (feat/multinode-kafka 557d05c, 78a0a6c) - not merged yet (migration 00099 renumber needed).
- 10:55 storage merged + my fix 8573dd5 (campaign_counts double count on retry: deduplicate_blocks_in_dependent_materialized_views + CH migration 017; test now passes).
  Storage load: 10x1lakh 18,261 msg/s (was 17,773), CH 59 B/msg (was 74 on same synthetic data, -20%), CH mem peak 1.63 GB (was 1.88).
- perf agent done (8 commits; perf-hot-path.md); merged into integration cleanly; unit tests OK.
  Running: full suite + single/multi/API load tests on integration (storage+perf) -> scratchpad/fulltest-perf.log, runs/perf-*.json
- 11:05 fix-idem-sec done: 9 commits (d1486d5 H1, dc27a7a key scope+purge mig 00099, ae826c5 crash outcome, 422e9c1 H2 MFA 409 (frontend contract needs 409),
  e5c3ca3 mig 00100 triggers, bd3fee8 mfa-reset cmd, 05f7d22 log redaction, 0cf013e journal refunds via ReleaseHolds, 612f2c2 pending_holds no-journal/sendOne).
  MIGRATION PLAN: idem-sec keeps 00099,00100; fix-money's -> renumber after 00100; multinode 00099_bind_leases -> renumber last.
- 11:20 perf+storage verified: full suite PASS; 1 campaign 12,846 msg/s; 10 campaigns 9,077 (outlier, right after suite) then 21,022 and 21,877; API 6k/s 0 errors p50 54 ms.
- All branches merged into integration/hardening: fix/review-idem-sec (clean), fix/review-money (migrations renumbered 00101/00102, cb43ffe),
  semantic conflict fixed (unjournalled batch refuses tenants whose hold a sweep released), feat/multinode-kafka (bind leases -> 00103, b64d579),
  go.mod tidy 56bd895. Build/vet/unit OK. Running FINAL: migrations, 29 new DB tests, full suite, load tests (scratchpad/fulltest-final.log, runs/final-*).
- 11:30 FINAL on integration/hardening (2d5ef6b): migrations PG 103 / CH 017 applied; 29 new DB tests PASS; full suite: 1 flaky test
  (TestOperatorsSeeLaunchStatesPerCarrier, parallel-cleanup race, passes alone x3 + package x2) -> made sequential (2d5ef6b).
  Load: 1 campaign 14,580 msg/s (prod 3,410); 10 campaigns 22,196 / 22,280 (prod 16,498); API 6k/s 0 errors p50 39 ms p99 235; CH 56-57 B/msg (was 74).
  Re-running full suite for clean record -> scratchpad/fulltest-final2.log. Next: REPORT.md.
- 15:30 IST wrap-up: 793bff9 on origin/main is docs-only (pushed from the user's account; integration code NOT in main).
  9bcefab: .gitignore now covers deploy/local/*.totp (load-test operator TOTP secret was unignored).
  Found while checking the stack: RCS DLR webhooks take ~15 s each under the fork's RCS load test - 2 ClickHouse full
  scans per receipt (carrier_ref lookup, FINAL by (tenant,id) without created_at); measured 3.43 bn rows/10 min.
  Handed to fork [1ca41a] (RCS scaling, item E). Full-suite re-run deferred: stack in use by that fork's load test.
  Cron e49530c0 deleted. Hardening phase complete.
