# Send hot path: CPU fixes on `perf/hot-path`

Branch `perf/hot-path` (worktree `.worktrees/perf`), based on `integration/hardening` at `c514574`.
8 local commits, not pushed. Nothing here has been load-tested yet: the main session runs that.

Starting evidence: the CPU profile of the 21k msg/s campaign run on 2 vCPU
(`multi-fix-cpu.pprof`, 15 s, 14.37 s of samples; `architecture-study/rea-findings.md`, `code-fixes.md`).

All benchmarks: Apple Silicon, `go1.26.12`, `-cpu 2`, `-count 3` to `5`. The figures are the median, or the range when runs varied.
They are microbenchmarks on a laptop. They show the direction and rough size of each change, not msg/s on the
Hostinger box.

## Commits

| Commit | Change |
|---|---|
| `b9a7855` | perf(smpp): coalesce a bind's PDU writes into one write(2) |
| `f3e85e6` | perf(smpp): build a page's PDUs once, before a window-sized worker pool (steps 2 and 3: memo per body) |
| `179f831` | fix(smpp): a late OK on a middle segment sends the rest before accepting (review-sendpath-money.md finding 10) |
| `eb12af0` | perf(smpp): table-encode plain-ASCII GSM-7 segments (step 3, personalised bodies) |
| `ec89f64` | perf(send): run link and template regexps once per distinct text |
| `a23824b` | perf(store): hold RecentSends as pointer-free encoded slots |
| `3431632` | perf(webhooks): check subscriptions before building a settled payload |
| `2c5b586` | build: profile-guided optimisation for control-api (default.pgo) |

Gate after every commit: `go build ./... && go vet ./... && go test ./... -count=1` passed (DB tests skip).
New tests: `go test -race` on connector (writer, encoder, late segments), store (codec, RecentSends) and
domain (template verdict, links).

**End to end** (`BenchmarkBindSubmit`): 500-message pages through one real bind to the loopback fake operator,
which also runs in-process and still writes once per PDU. Each message is a submit_sm, its resp, a deliver_sm
and the deliver_sm_resp.

| | base `c514574` | HEAD | change |
|---|---|---|---|
| same body | 12.8 µs/msg, 174 allocs | 8.9 µs/msg, 157 allocs | −30% |
| personalised body | 11.8 µs/msg, 174 allocs | 9.7 µs/msg, 161 allocs | −18% |

## 1. Batched SMPP socket writes (`b9a7855`)

- **Where:** `internal/connector/smpp_writer.go:40` (`coalescingConn`), wired in our dialer at
  `internal/connector/smpp.go:357,368`. gosmpp is not forked.
- **Why:** gosmpp's `WritePDU` makes one `conn.Write` per PDU (`gosmpp@v0.3.1/connection.go:44`). That was 16.6% of
  API CPU in the profile, 15.0% inside `syscall.write`.
- **How:** `Write` appends the whole PDU under a mutex and returns. One flusher goroutine per conn swaps the buffer
  out and writes all of it in one `write(2)`. The flusher yields once (`runtime.Gosched`, `:161`) before it takes the
  buffer, so the PDUs released by the same 1 ms token tick go out together. There is no timer, so an idle bind writes
  at once. A bind waiting on a full 256 KiB buffer is blocked, which is the back-pressure the blocking write used to
  give.
- **Invariants and tests (`smpp_writer_test.go`):**
  - PDUs are never split or interleaved, and each writer's order is kept: 16 goroutines × 2,000 framed PDUs, checked
    byte by byte at the reader.
  - Write errors are sticky, so gosmpp still closes the session.
  - A write deadline bounds the flush and releases a writer blocked behind it with a timeout.
  - `Close` flushes the unbind (bounded to 2 s) and is safe to call twice.
  - Writing after `Close` returns the same `*net.OpError` a closed TCP conn gives, so gosmpp's `check()` behaves as
    before.
- **Benchmarks:**

  | | write(2) per PDU | ns/PDU |
  |---|---|---|
  | `BenchmarkPDUWritesPaced`, 4 submits per 1 ms tick, CPU idle (worst case for batching) | 1.00 → 0.31 (0.95 without the yield) | n/a |
  | `BenchmarkPDUWritesDirect/Coalesced`, saturated | 1.00 → 0.011 | 3,700 → 100 |

- **Risk:** low to medium.
  - Under full CPU, the yield can delay a flush by one scheduling turn, well under the operator's round trip.
  - A PDU that `Write` accepted but that was lost in a failed flush ends as `SUBMIT_TIMEOUT`, the same as one lost
    in the kernel buffer before.
  - Kill switch: `smppCoalesceWrites`.

## 2. Build PDUs before fan-out, worker pool per call (`f3e85e6`)

- **Where:** `internal/connector/smpp.go:516` (`Submit`).
- **Why:** each message got its own goroutine, which then built its PDUs. `pdu.NewSubmitSM` GSM-encodes an empty
  message through x/text and grew every fresh stack. That was 4.2% of API CPU, 3.8% of it in `newstack`/`copystack`.
- **How:**
  - The PDUs are built in the caller's goroutine.
  - Then `min(len, WindowSize)` workers take the jobs. No more than WindowSize submits can be in flight anyway.
  - The window, the bulk reservation and the token are still taken per segment in `exchange`, unchanged.
  - Every job is drained after ctx ends, so a message still queued reaches `sendLater` exactly as a waiting one did.
  - `newSubmitSM` copies a prebuilt blank PDU (`:865`) and gives it its own TLV map.
- **Risk:** low.
  - A worker sleeping in the throttle backoff holds a worker but no window slot. This lowers concurrency only while
    the operator is already throttling.
  - The `SMPPBind` contract tests are unchanged and pass.

## 3. Cache GSM/UCS-2 segmentation and encoding (`f3e85e6`, `eb12af0`)

- **Where:**
  - `smppEncoder` (`smpp.go:759`) memoises billing's split and the encoded segment bytes once per Submit call
    (one campaign page or one coalescer batch), keyed by the exact body text.
  - It is capped at 1,024 bodies.
  - It holds no state across calls or tenants.
  - It hashes the DLT chain once per entity (`:853`).
  - Personalised bodies are different keys, so no recipient can get another's text.
  - `encodeSegment` (`:836`) encodes plain-ASCII GSM-7 through a table taken from gosmpp's own encoder at start. Any
    other text goes to the library.
- **Why:** `smppParts` was 7.3% of API CPU, almost all of it x/text.
- **Correctness:**
  - `TestTheEncoderMemoPutsTheSameBytesOnTheWire` compares the marshalled body and the TLVs against the old builder,
    kept in the test as an oracle. It covers GSM-7, extension characters, 161/307-character, UCS-2 and Hindi, emoji
    and empty bodies, both fresh and from the memo.
  - `TestTheGSM7FastPathMatchesTheLibrary` covers all 128 ASCII characters and 2,000 random strings.
- **Benchmarks:**

  | | before | after |
  |---|---|---|
  | `BenchmarkBuildPage`, 500 msgs, same body | 623 µs, 12,001 allocs | 98–105 µs, 3,516 allocs |
  | `BenchmarkBuildPage`, 500 msgs, personalised | 582 µs, 12,001 allocs | ~450 µs, 5,528 allocs |
  | `BenchmarkEncodeSegment` | 345 ns, 6 allocs | 160 ns, 1 alloc |

- **Risk:** low.
  - The encoded byte slices are shared between PDUs. gosmpp only reads `messageData` when it marshals. Only
    GSM7BITPACKED writes to it, and Relay never uses it.

## 3b. Multi-part SMS late-segment fix (`179f831`, the coordinator's extra item)

- **Where:** `pendingSubmit.rest` (`smpp.go:160`) and `handle` (`:432`).
- **Bug:** before this change, if segment k of an N-part SMS timed out, segments k+1..N were never sent. The late
  OK for k then reported the whole message accepted and charged it in full.
- **Fix:**
  - The pending entry carries the segments still to send.
  - A late acceptance hands them to `sendLater`, which reports Accepted only after the last segment.
  - If the bind closes or the operator refuses a segment, the message is refused at cost 0 instead.
- **Test:** `TestALateSegmentStillSendsTheSegmentsAfterIt`. It fails on the old code and passes now.

## 4. Regexps once per distinct text (`ec89f64`)

- **Where:**
  - `compliance.LinksIn` skips the regexp when the text has no `"://"` (`approved_links.go:48`). Every match
    contains it.
  - `UnapprovedLink` parses the approved list only when there is a link.
  - `prepareBatch` keeps the link verdict per distinct text on the page (`internal/sending/batch.go:197`). The
    tenant, channel and country are the page's.
  - `MatchesTemplate` keeps the last (template, text) verdict per template in an atomic pointer
    (`template_binding.go:37`).
  - The gate itself is untouched: every recipient is still checked, and a repeated identical input gets the
    identical answer.
- **Why:** `regexp` was 3.5% of API CPU (`LinksIn` 1.7%, `MatchesTemplate` 1.7%).
- **Benchmarks:**

  | | before | after |
  |---|---|---|
  | `UnapprovedLink`, no link | 988 ns, 6 allocs | 5 ns, 0 allocs |
  | `UnapprovedLink`, with link | ~1.5 µs | ~1.5 µs (per page this is now once per distinct text) |
  | `MatchesTemplate`, repeated text | 565 ns | 9 ns |

- **Risk:** very low. `TestTheLinkShortcutMissesNoLink` and a concurrent match/mismatch verdict test cover it.
  A personalised text still runs the regexp, plus one 32 B allocation.

## 5. GC: RecentSends pointer-free, `failures.Resolve` skipped (`a23824b`, `3431632`)

- **RecentSends** (`internal/store/recent_sends.go:36`, codec `record_codec.go:24`):
  - Each held message is now one byte slice: the key, then the record encoded field by field.
  - The indexes are `map[uint64]int32` (maphash of the key, with the slot's own key re-checked) and
    `map[uuid.UUID]int32`.
  - Slot buffers are reused when the ring wraps.
  - `Find` decodes in 3 allocations: one string for all text fields, plus one block for all pointer targets.
  - A hash collision only makes a miss, which falls back to ClickHouse as before.
  - `TestTheRecordCodecKeepsEveryField` fills every `MessageRecord` field by reflection and fails if a future field
    is not encoded. Without it, that field would silently vanish from the settled row.

  | | before | after |
  |---|---|---|
  | `BenchmarkRecentSendsGC`, 100k held, one full GC | 15.6 ms | 1.64 ms (−90%) |
  | heap | 88 MiB | 64 MiB |
  | `BenchmarkRecentSendsCycle`, hold + find | ~560 ns, 2 allocs | ~700 ns, 3 allocs |

  This may let `recentSendsHeld` grow past 100k: 300k was slower only because of GC scanning. Re-measure first.
  Risk: medium. Store internals changed, but the existing invariant test (`TestRecentSendsNeverHoldsAnOlderRow…`)
  passes unchanged. Times decode as UTC: the same instant.
- **Webhooks** (`internal/api/webhook_emit.go:229`):
  - `MessageSettled` used to build the data map and run `failures.Resolve` for every settled message.
  - Its worker now reads the subscribed endpoints first (cached for 1 minute, as before) and builds nothing when
    there are none.
  - `BenchmarkMessageSettledNoWebhook`: 625 ns/17 allocs → 260–480 ns/3 allocs.
  - `TestASettledMessageWithNoWebhookDoesNoWebhookWork` panics on the old code (it reaches the dictionary) and
    passes now.
  - Risk: very low. The payload is identical when there is an endpoint.

## 6. PGO (`2c5b586`)

- `cmd/control-api/default.pgo` is the 21k msg/s profile (57 KB).
- `-pgo=auto` applies it per main package, so `Makefile:16`, `scripts/local-stack.sh:81` and the deploy workflow's
  three-binary build (`.github/workflows/deploy.yml:60`) all use it with no change. `deploy/Dockerfile` only copies
  the built binaries.
- Verified: `go version -m` shows `-pgo=default.pgo` on control-api and nothing on seed-demo.
- linux/amd64 `-s -w`: 26,988,706 → 27,156,642 B (+0.62%). Cold build about 10 s on 8 cores.
- The runtime gain is unmeasured (Go reports 2–14%) and needs the load-test A/B.
- The profile predates this branch's changes. Refresh it from the next load test. `-pgo=off` disables it.

## Pre-existing issues seen, not changed

- `TestABindHandsOutItsWholeTPSAndNoMore` fails intermittently on this Mac at 20,000 TPS (14,344–15,964 permits
  where it needs 16,000). It fails the same way on the base commit. The cause is darwin timer resolution.
- `go test -race ./internal/connector` reports a race in `TestAThrottledSubmitIsRetriedNotRefused` on the base
  commit too. The test writes `throttleBackoff` while an earlier test's goroutine still reads it.

## What the load test should check

- msg/s and API CPU against `c514574` on the same campaign shape.
- `write(2)` per PDU in production, e.g. `strace -c -e write` on the API for 10 s.
- p99 submit latency, to confirm the flusher's yield adds nothing visible.
- GC share in a fresh profile. Use it as the new `default.pgo`.
