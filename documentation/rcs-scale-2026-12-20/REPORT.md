# 400–500 crore SMS + RCS a day — report (20 Dec 2026)

All code is on local branches — **full database test suite green on `test/rcs-merged` (27 packages)** — (nothing pushed; a push to `main` deploys, and deploys have been blocked since 19 Dec).
Everything measured ran on the OrbStack copy of production on this Mac. Details: the files listed at the end.

## 1. Short answers

| Question | Answer |
|---|---|
| Airtel says 500–600 (1,000) TPS; we measured 22–26k/s — which is right? | **Both.** Airtel's figure is per SMPP bind (connection); ours is Relay's whole application on one 2-vCPU server across all binds. One Relay bind can carry ≈3,333/s (window 100 ÷ 30 ms), so **we are not the limit — the operator's TPS per bind × the binds they approve is.** |
| What do TPS and TRX mean? | **TPS** = `submit_sm` per second per bind; each SMS segment counts (MPS = TPS ÷ segments). **TRX** = a transceiver bind: one connection that sends and receives delivery reports (TX only sends, RX only receives). Other metrics: window, response time, account-level cap, DLR rate, segments per message, throttle (`0x58`) rate, DLT rejections, promo window. |
| What can operators support? | Airtel SMS 500–600 TPS/bind (1,000 max), binds unlimited with approval; Airtel RCS 200–300/s per connection (doc default 40 per customer id); Jio RCS ≥ 200/account. Jio, Vi, VIDEOCON, BSNL SMPP limits are **not documented** in anything we hold — ask. |
| What must we request for 500 crore/day? | ≈ **565 SMS binds at 500 TPS** (≈ 282,000 submits/s at the busy hour, split across operators) and **≈ 217,000 RCS requests/s** across carrier accounts — plus, for promotional RCS, **≥ ~59 top-tier Google agents** (Google's India rules cap promos per user and users per agent). |
| What can our side do now? | Per 2-vCPU application node: **SMS ≈26,000 msg/s; RCS ≈8,200 sends/s and ≈9,700 webhooks/s** (after today's RCS fixes; before: 308/s per campaign and 30–50 webhooks/s). |
| More cores or RAM? | **A bigger single box barely helps** (measured 2 → 4 vCPU: SMS flat, RCS webhooks +15%). Scale out: application nodes + databases on their own machines + Kafka. 500 crore at the busy hour ≈ 10 SMS-only or ≈ 52 RCS-only 2-vCPU nodes plus the database tier (today's code). |
| TrustSignal's "hundreds of crores in seconds"? | **No public source says it.** TrustSignal publishes "100B+ conversations a year" (≈3,170 msg/s average) and "OTP under 3 s" (a delay). "Crores in seconds" can only mean *accepted into a queue*; no carrier offers bulk RCS send (one recipient per request everywhere). "Sigma" is most likely Sigmo, TrustSignal's dashboard. |
| Storage at 500 crore/day | Today 1.2 TB/day; this work's branches ≈ 725 GB/day; the outcome store (built, not wired) **945 MB/day**. |

## 2. Operators (`operator-capacity.md`, `carrier-apis.md`)

| Operator · channel | Documented / told to us | Needed at the 500-crore busy hour | Ask |
|---|---|---|---|
| Airtel SMS | 500–600 TPS per bind, 1,000 max | ~96 binds at 1,000 | per segment or message? account cap? window? DLR status codes |
| Airtel RCS | 40/customer id default; 200–300 provisioned | ~246 connections at 300 | per what? do ids add up? Google ceiling |
| Jio SMS | not documented | ~116 binds at 1,000 | full SMPP profile |
| Jio RCS | ≥ 200 per account | ~445 accounts at 200 | raised per-account TPS |
| Vi SMS / RCS | SMS not documented; RCS account TPS (+20%/30 s), value unpublished | ~96 binds at 500 | values |
| VIDEOCON SMS | no TPS figure; "up to 10 sessions" | its share | TPS/session, window, code `0x809` |
| BSNL/MTNL | no documents; no RCS | ~46 binds at 500 | — |

Operator shares used for the split (Jio 41 / Airtel 34 / Vi 17 / BSNL 8 %) are approximate and unverified — check
TRAI's latest subscription report. Google's promotional RCS rules (07:00–22:00; 2–8 promos per user per agent per
28 days; 1 M–300 M users per agent per 28 days) bind before TPS does; transactional and OTP are exempt.

## 3. RCS on our side — measured before and after (`rcs-baseline.md`, `rcs-throughput-fixes.md`)

| 10 campaigns × 1 lakh, fake TrustSignal 50 ms, delivered + read webhooks | Before | After |
|---|---|---|
| Sends per second | 2,976 | **8,193** |
| Webhooks per second | ~30 | **9,639** |
| Time to settle 10 lakh | ~6 hours (est.) | **220 s** |
| Errors / wallet | — | 0 / exact |

(1 campaign: 308 → 7,735 sends/s; webhooks 50 → 14,152/s; settle 43 min → 26 s.)

Fixes (branch `feat/rcs-throughput`): carrier "slow down" answers are retried instead of refunded; a rate limiter per
carrier account at its contracted TPS (Airtel default 40, Jio 200 — **set the real grants**); in-flight sized per
account and shared by all campaigns, OTP first; several accounts per carrier; webhooks written to disk, answered in
milliseconds and settled in batches through the lookup table (they used to full-scan `messages` — 19 billion rows
read for 1 lakh messages); nginx zone for carrier webhooks; SMPP window warnings (the default window 10 caps a bind
at ~100/s).

## 4. Bugs found and fixed in this phase (with tests)

- **Kafka adapter rejected any event older than 30 s** (a replay, an outcome for an old message, a backlog after an
  outage): it put the event time in the record timestamp, from which franz-go measures the delivery timeout. Now a
  header (`6e16bca`; regression test fails on the old code).
- **Refund job did nothing when given a past time**: its time budget mixed the injected clock with the real one
  (`44786ee`).
- New bottleneck found, not yet fixed: **30 simultaneous campaigns make Postgres the limit** (contact paging peaks
  at 7.7 cores; throughput halves).

## 5. Security

`docs/RCS Messagin.._260913010618.pdf` — public on GitHub since 9 Oct 2026 — contains a **Jio client_id and
client_secret in plain text**. Rotate them with Jio; removing the file from git history is your decision (it rewrites
`main`).

## 6. What you need to do

1. Fix the deploy blocker (GitHub cannot reach the server since 19 Dec — `../hardening-2026-12-20/REPORT.md` §2).
2. Rotate the Jio credentials.
3. Send the operator questions (`operator-capacity.md` §5) — especially Airtel's per-segment/per-account TPS, delivery
   status codes, and the 40 vs 200–300 RCS conflict; ask Jio, Vi, VIDEOCON for their SMPP profiles.
4. Approve merging `test/rcs-merged` (= `integration/hardening` + RCS load test + RCS throughput fixes + the two fixes
   above) after review.
5. Next engineering, in order: process split with Kafka (built, off), bulk customer API, outcome store wired to
   settlement, Postgres contact paging under many campaigns, the remaining ClickHouse reads on RCS cache misses.

Files: `operator-capacity.md`, `carrier-apis.md`, `trustsignal-research.md`, `rcs-baseline.md`,
`rcs-throughput-fixes.md`, `capacity-500-crore.md`, `design-rcs-500-crore.md`, `runs/` (all raw results).
