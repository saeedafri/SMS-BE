# Why 4 cores scale poorly — profiled run, 4 vCPU / 16 GB, fixed build (22 Dec 2026)

Run: `profile4c.sh`. 20 lakh API sends, RCS through the Airtel fake, 8 tenants, asked for 4,000/s, got **3,616/s**,
all strict checks passed. Client latency: p50 195 ms, p90 421 ms, p99 582 ms. Build `3eccf0c-dirty` (working tree).
Profiles were taken at 120 s and 300 s after the script started. API sends began at about +54 s, so the profiles
fall at about 66 s and 246 s into the send phase. Each capture has a 30 s CPU, mutex and block profile, a debug=2
goroutine dump, a 5 s execution trace and an in-VM `top`.

All numbers below come from the files in this folder. Tools: `go tool pprof`, `go tool trace -pprof=…` and
`go tool trace -d=parsed`, with small scripts to aggregate their output. Nothing was run against the stack.

## TL;DR

* **The resource that limits throughput is CPU on the 4-vCPU box.** During sends the box was 87.7 % busy (3.51 of
  4 vCPUs). Load average was 8–13, so there were 2–3 runnable threads per vCPU. Inside the API, an average of
  ~140 goroutines were runnable but not running. Mean scheduling latency was 1.45–1.64 ms, with p99 at 16–18 ms.
  The API's 4 Ps were "running" 87–91 % of the time, but the process got only 1.61–1.66 cores of CPU. So the API
  threads waited for a vCPU about half the time.
* **Throughput is usable CPU divided by CPU per message**, and CPU per message gets worse as cores are added:

  | run | msg/s | box cores busy | box CPU per msg | API CPU per msg | CH CPU per msg | outside the containers, per msg |
  |---|---|---|---|---|---|---|
  | 2 vCPU, unfixed | 2,487 | 1.91 | **0.77 ms** | 0.30 ms | 0.25 ms | ~0.16 ms |
  | 4 vCPU, unfixed | 2,993 | 3.48 | **1.16 ms** | 0.51 ms | 0.34 ms | ~0.26 ms |
  | 4 vCPU, fixed (this run) | 3,616 | 3.51 | **0.97 ms** | 0.47 ms | 0.19 ms | ~0.23 ms |

  Each row checks out: 1.91 / 0.77 ms ≈ 2,480/s, 3.48 / 1.16 ms ≈ 3,000/s, and 3.51 / 0.97 ms ≈ 3,620/s. Doubling the
  vCPUs gave ×1.84 busy cores but ×1.27–1.51 CPU per message, so throughput rose only ×1.2–1.45. Even at 100 % busy,
  this build tops out at about **4,100/s** on 4 vCPU.
* **The CPU shortage turns into the throughput loss at the Coalescer.** On average 695 send requests were parked in
  `Coalescer.submit`. By Little's law that is ~192 ms of the ~280 ms mean latency. Each coalescer worker is a serial
  chain of Postgres round trips. In the trace each worker spent **38–42 % of its time runnable but not running**,
  40–45 % waiting on Postgres, and only 3–7 % executing. In this run the tenant hash put **4 of the 8 tenants on one
  of the 8 shards**, so half of all sends went through one chain, and three workers sat idle. The load generator is
  a closed loop of 1,024 workers, so throughput = 1,024 / latency ≈ 3,616/s.
* The load generator is not the limit. At 300 s, ~890 of its 1,024 requests were inside the API: 634 in the send
  handler and ~250 in middleware.
* The suspects that were **not** bottlenecks: MessageWriter, Settler, send journal, receipt log, pgx pool, HotCache,
  RecentSends, the HTTP transport's idle-connection pool, RCS slots and limiter, and GC. Evidence is in §3 and §6.

---

## 1. CPU split by container (stats.csv)

`stats.csv` comes from the in-VM sampler, one sample about every 4 s (the sampler sleeps 2 s, then runs
`docker stats`). Busy % counts iowait as idle. Window: the send phase, +58 s to +599 s, 134 samples.

| | mean | p10 | p90 | cores |
|---|---|---|---|---|
| **box busy** | **87.7 %** (of 4 vCPU) | 86 % | 90 % | **3.51** |
| relay-local-api | 168.7 % | 157.6 % | 182.3 % | 1.69 |
| relay-local-clickhouse | 68.0 % | 50.7 % | 85.2 % | 0.68 (limit 3.0) |
| relay-local-postgres | 18.1 % | 14.7 % | 22.0 % | 0.18 |
| relay-local-redis | 13.5 % | 12.0 % | 14.7 % | 0.135 (limit 0.5) |
| sum of containers | | | | 2.68 |
| **outside the containers** | | | | **≈0.83** (24 % of the busy box) |

`top` inside the VM (`prof/top-at*.txt`) shows where the 0.83 core outside the containers goes:

* `%Cpu(s)`: 49–67 us, 12–20 sy and **14–17 si**. That si share is 0.57–0.68 core of network softirq.
* About 30 % for `docker-+` (pid 3723). This is almost certainly `docker-proxy`, the userland forwarder for the
  published 127.0.0.1:8080 port.
* 20–40 % for `orbstac+` (pid 7), OrbStack's guest forwarder for traffic from the Mac.
* About 10 % each for `dockerd` and `containerd-shim`. These copy the API's stdout into json-file logs.
* Load average: 8.0 at 120 s and 12.9 at 300 s, on 4 vCPU.

Each message costs four HTTP exchanges through this forwarding path: the send, the carrier submit to
`host.orb.internal`, and on average 1.3 delivery or read webhooks coming back in. That is roughly 8,300 inbound and
3,600 outbound HTTP requests a second, and the forwarding chain is a large, test-specific share of the box. In
production, nginx with TLS takes this place.

## 2. CPU inside the API (cpu-at120 / cpu-at300, 30 s each)

Total: 49.6 s and 48.3 s of samples over 30 s, i.e. **1.65 and 1.61 cores**. This matches docker stats.

### 2a. By stage (samples grouped by root goroutine / route)

| stage | at 120 | at 300 |
|---|---|---|
| HTTP server, all routes (middleware, logging, Redis, read/parse, flush) | 51 % | 51 % |
|  · of which POST /v1/messages handler proper (decode, Send, encode) | 8.0 % | 8.0 % |
|  · of which carrier webhooks handler proper (`receiveRCSWebhook`, `ParseAirtelWebhook`) | 5.4 % | 4.7 % |
| HTTP client to the carrier (`RCSRouter.submitAccount`, `AirtelRCS.call`, persistConn loops) | 16.0 % | 16.3 % |
| Coalescer batches (plan, PG gate reads, hold) | 7.8 % | 7.6 % |
| Send journal (write + fsync) | 5.6 % | 5.8 % |
| Receipt log (write + fsync) | 4.0 % | 4.3 % |
| MessageWriter → ClickHouse (clickhouse-go) | 4.4 % | 4.2 % |
| Scheduler (`findRunnable`, `schedule`, `park_m`) | 3.1 % | 3.1 % |
| GC background mark + sweep | 2.9 % | 2.7 % |
| Settler | 1.7 % | 1.9 % |
| finishBatch background work | 1.0 % | 0.9 % |
| ServerLog → ClickHouse `server_log` | 0.9 % | 0.8 % |

The HTTP-server half breaks down like this (share of all API CPU, at 300 s):

| | % API CPU |
|---|---|
| request log line (`requestLoggerSampled` → `slog.JSONHandler` → stdout + `serverLogHandler`) | **8.0 %** |
| `abuseGuard` Redis: `PTTL` ban check + `countWindow` INCR/EXPIRE pipeline | **7.7 %** |
| response flush (`finishRequest` → `bufio.Flush` → write(2)) | 7.3 % |
| request read/parse (`readRequest`, textproto) | 7.0 % |
| JSON decode/encode in handlers | 4.4 % |
| `allowSend` Redis INCR | **3.0 %** |
| `authenticate` (key lookup, HotCache) | 2.8 % |

Relevant `pprof -top -cum` lines (cpu-at300):

```
17.27s 35.75%  api.(*Server).trustedProxyRealIP...           (all HTTP handling below the conn)
11.87s 24.57%  api.(*Server).abuseGuard...func1
 5.22s 10.81%  go-redis/v9.(*baseClient).withConn
 3.85s  7.97%  log/slog.(*Logger).log
 3.59s  7.43%  store.(*serverLogHandler).Handle
 3.39s  7.02%  log/slog.(*Logger).Info   <- requestLoggerSampled
 2.01s  4.16%  go-redis/v9.cmdable.PTTL  <- abuseGuard
 1.86s  3.85%  api.(*Server).allowSend   (Incr)
 1.73s  3.58%  api.(*Server).countWindow (Pipeline.Exec)
 3.39s  7.02%  os.(*File).Sync           (journal 1.92s, receipt log 1.47s)
```

### 2b. By kind of work

| kind | % API CPU (at 300 s) |
|---|---|
| write(2): sockets plus files | 16.8 % (`linux.Syscall6` is 28 % flat: write 8.1 s, fsync 3.4 s, read 2.4 s) |
| net/http framing (header parse/serialise, bufio, conn bookkeeping) | 15.4 % |
| allocation/sweep (`mallocgc` is 12.4 % cumulative) | 9.4 % |
| encoding/json | 9.3 % |
| fsync | 7.0 % |
| slog request logging (excluding its write syscall) | 5.9 % |
| read(2) | 5.6 % |
| **profiling overhead**: `blockevent`/`saveblockevent` 2.2 %, `fpTracebackPartialExpand` 1.3 %, `cputicks` → `nanotime` 2.1 % | **~5.5 %** |
| scheduler, channels, sync | 5.1 % |
| go-redis client (excluding syscalls) | 3.9 % |
| GC mark | 3.2 % |
| clickhouse-go (excluding syscalls) | 2.6 % |
| pgx (excluding syscalls) | 1.8 % |

The trace counts **~96,000 syscalls a second** in the API (482,900 in 5 s, mean 27 µs). That is about 27 per
message.

The ~5.5 % profiling overhead comes from `cmd/control-api/main.go:102-103`. Those lines set
`SetMutexProfileFraction(10)` and `SetBlockProfileRate(50µs)` whenever `PPROF_ADDR` is set, and the local stack
always sets it. So every local run pays this, profiled or not.

## 3. Mutex and block profiles

### Mutex (30 s, fraction 10; delay is in goroutine-seconds)

Totals: 1,969 s at 120 s and 1,958 s at 300 s. That means **~65 goroutines waiting on a lock at all times**.

| lock (Unlock site) | 120 s | 300 s |
|---|---|---|
| **`log/slog.(*commonHandler).handle`**, the JSONHandler's mutex around `os.Stdout` write(2) | **1,935 s (98.4 %)** | **1,909 s (97.6 %)** |
|   · reached from `Logger.Info` (request line) | 1,316 s | 1,340 s |
|   · reached from `Logger.Warn` ("request refused or slow", ≥ 250 ms) | 620 s | 569 s |
| `net/http.(*Transport).queueForIdleConn` (carrier client pool) | 8.3 s | 14.2 s (0.5 waiter avg) |
| `runtime.deferreturn` (mostly the same slog unlock) | 10.6 s | 11.7 s |
| `api.(*Metrics).Record` | 6.2 s | 9.8 s (0.3 waiter) |
| `context.propagateCancel` | 1.8 s | 8.6 s |
| go-redis `ConnPool.putConn`/`getConn` | 1.7 s | 1.1 s |
| puddle (pgxpool) acquire | 0.06 s | ≈0 |
| `store.(*RecentSends).Find` | 18 µs | 6 ms |
| `store.(*HotCache)` RWMutex (`keyNetworkAllowed`, `CachedAPIKey`) | — | ~1 ms |
| `connector.(*slots).acquire` / `setLimit` | 0.6 ms | — |
| `connector.(*tokenBucket).reserve` | — | 0.3 ms |
| `SendJournal.finished`, `ReceiptLog.settledIn` | — | 5 ms, 19 ms |

One lock accounts for all real mutex contention: the process-wide `slog.JSONHandler` mutex, held across an unbuffered
write(2) to Docker's stdout pipe (`internal/platform/telemetry/logger.go:114-122`). The write itself is cheap: the
trace measures 1.0 s of stdout-write syscall per 5 s, ~24 µs per line. But each unlock hands the mutex to a waiter
that must then be scheduled, which takes **~1.5 ms** on this box. The lock therefore runs near saturation at
~8,300 lines/s. 64–71 goroutines wait on it, about 8 ms per request, and this happens **before the response is
flushed**: the middleware logs after `next.ServeHTTP` returns, and net/http flushes the 202 only in `finishRequest`.

### Block (30 s, rate 50 µs)

Excluding idle waits (transport writeLoops, idle selects):

| blocking site | 120 s | 300 s | avg goroutines |
|---|---|---|---|
| **`selectgo` ← `sending.(*Coalescer).submit` ← `Service.Send` ← `SendMessage`** | 21,456 s | 20,844 s | **~695–715** |
| `selectgo` ← `persistConn.roundTrip` (waiting for the carrier's 80 ms answer) | 9,432 s | 9,504 s | ~315 (expected: 3,616/s × 80 ms ≈ 290) |
| `sync.Mutex.Lock` ← `slog.commonHandler.handle` | 2,402 s | 2,126 s | ~71–80 |
| `selectgo` ← `api.queueRCSDelivery` (webhook waits for the receipt-log fsync) | 1,923 s | 1,927 s | ~64, i.e. ~14 ms per webhook |
| `WaitGroup.Wait` ← `RCSRouter.submitAccount` | 1,678 s | 1,783 s | ~57 (background, after the answer) |
| `selectgo` ← `connector.(*tokenBucket).Wait` (RCS limiter, bursts) | 741 s | 741 s | ~25 (background; 0 × 429) |
| `selectgo` ← `store.(*MessageWriter).Write` ← `writeBatch` (finishBatch) | 694 s | 733 s | ~24 (background; waiting for its flush) |
| `chanrecv1` ← `RCSRouter.Submit` | 234 s | 247 s | ~8 |
| go-redis `FastSemaphore.Acquire` (pool of 128 full) | 68 s | 25 s | ~1–2 on average |
| `SendJournal.write` (finishBatch + accept) | 54 s | 57 s | ~2 |
| `Transport.queueForIdleConn` / `tryPutIdleConn` | 37 s | 23 s | ~1 |
| `MessageWriter.Run`, `Settler.Run`, `ReceiptLog.Run`, `SendJournal.Run` (idle selects) | ≤ 30 s each | | idle |

How the suspects fared:

* **Coalescer** (8 shards, queue 4,096): it is **the** queue, with ~700 goroutines waiting for their batch's
  outcome. They are not waiting to get into the queue: shard queues never came near 4,096 (largest observed ~530).
* **MessageWriter** (single flush goroutine plus channel): not limiting. `MessageWriter.Run` (G132) was **99 %
  waiting** in the trace. ~24 background finishBatch goroutines wait for their flush (linger plus insert),
  off the response path.
* **Send journal** (256 slots, group-commit fsync): G135 was 52 % in syscall (fsync), 30 % waiting, 13 % runnable,
  5 % running. 294 syscalls/s, about 150 fsync/s; slow fsyncs (> 0.5 ms) averaged 3.3 ms, p99 11.6 ms. About 70 %
  utilised. Group commit works, but the fsync sits on the critical path of every batch (`Journal.accept` before
  `holdForBatch`).
* **Receipt log**: G134 was 44 % in syscall, 35 % waiting and 17 % runnable. Slow fsyncs (> 0.5 ms) averaged
  3.8 ms. Webhooks wait ~14 ms for it, off the send path.
* **Settler** (single goroutine): G133 was **81 % waiting**. It has headroom.
* **RecentSends, HotCache, pgx pool acquire**: negligible (milliseconds of delay per 30 s).
* **HTTP transport idle-connection pool**: about one goroutine on average. Minor.
* **RCS slots/limiter** (`rcs_slots.go`, `rcs_limiter.go`): the token bucket holds ~25 goroutines through batch
  bursts, behind the 202. No 429s. Not limiting.
* **Logging**: see the mutex table. This is the only contended lock.
* **Redis pool** (128): transiently exhausted. The 300 s dump shows 124 goroutines waiting for a connection and
  ~122 using one, but the 30 s block profile averages only ~1–2 waiters. Its cost is CPU (11 %), not lock waits.

## 4. Goroutine dumps (debug=2)

A debug=2 dump stops the world for its whole duration, so goroutines readied during the stop show up as
"runnable". Treat these as snapshots. The 30 s profiles above are the steady evidence.

| | 120 s | 300 s |
|---|---|---|
| total goroutines | 4,429 | 4,760 |
| runnable | 1,778 | 596 |
| select / IO wait | 1,708 / 837 | 2,170 / 1,852 |
| **send handlers in `Coalescer.submit`** | **342** (≈43 per tenant, even) | **628**, split 134, 132, 131, 131 (**4 tenants**) and 41, 25, 23, 11 |
| conns with a request arrived but not yet read (`connReader.Read`, runnable) | **1,104** | 360 |
| carrier submits waiting for the 80 ms answer (`persistConn.roundTrip`) | 433 | 92 |
| carrier webhooks waiting for receipt fsync (`queueRCSDelivery`) | 24 | 235 |
| requests in Redis: waiting for a pool connection / reading a reply | 0 / 64 | **124 / 127** |
| on the slog mutex | 0 | 45 |
| `RCSRouter.submitAccount` WaitGroup / `tokenBucket.Wait` | 58 / 162 (runnable) | 39 / 0 |
| `MessageWriter.Write` waiters | 22 | 37 |
| **Coalescer workers** | 5 busy (all in Postgres), 3 idle for 2 min | 5 busy (all in Postgres), 3 idle for 5 min |

**Coalescer shard skew.** `shardFor` (`internal/sending/coalesce.go:167-168`) takes the last 4 bytes of the tenant
UUID mod 8. This run's tenants land on shards {1:1, 3:1, **5:4**, 6:1, 7:1}, and shards 0, 2 and 4 get none. The
dumps match exactly: the workers on channels …b60, …c40 and …d20 (shards 0, 2, 4) sat idle in `select` for the whole
run. The 300 s snapshot holds 528 of its 628 queued sends on the four shard-5 tenants.

The busy workers are in these places:

* `store.AppendLedgerEntry` ← `holdForBatch` (`coalesce.go:791`)
* `store.GetTemplate` ← `planMixedBatch` (`coalesce.go:638`)
* `store.SuppressedSet` (`:729`) and `store.ListWalletBalances` (`:735`) ← `loadTenantStates`
* `dbTx.Commit`

Each of these is a separate `store.WithTenant` transaction with its own BEGIN, `set_config`, query and COMMIT
round trips (`internal/store/pool.go:59-79`).

The skew changes from run to run, because the load test creates new random tenants each time:

* 2-vCPU run: biggest shard holds 2 of 8 tenants
* 4-vCPU unfixed run: 3 of 8
* this run: 4 of 8

That confounds the 2-vs-4-core comparison.

At 120 s the coalescer queue was even across tenants, but 1,104 arrived requests were waiting for CPU just to be
read. That is the same CPU shortage, showing at the front door instead of in the coalescer.

## 5. Execution traces (5 s each)

| | 120 s | 300 s |
|---|---|---|
| GOMAXPROCS | 4 | 4 |
| P "running" fraction (P0–P3) | 0.875 / 0.888 / 0.867 / 0.872 → **3.50 Ps** | 0.900 / 0.906 / 0.906 / 0.896 → **3.61 Ps** |
| actual API CPU (CPU profile / docker stats) | 1.65 cores | 1.61 cores |
| **scheduler latency** (runnable → running), n | 472,778 | 475,113 |
| mean / p50 / p90 / p99 / p99.9 / max | **1.64 ms** / 9.5 µs / 5.6 ms / **18.0 ms** / 30.4 ms / 57 ms | **1.45 ms** / 9.4 µs / 5.0 ms / **15.7 ms** / 25.3 ms / 58 ms |
| wakeups waiting > 1 ms / > 5 ms / > 10 ms | 27.5 % / 11.6 % / 4.1 % | 26.5 % / 9.9 % / 3.3 % |
| runnable goroutines, sampled every 1 ms: mean / p90 / max | **158** / 337 / 716 | **139** / 307 / 659 |
| syscalls: count, total time, mean, p99 | 475,017, 12.2 s, 26 µs, 347 µs | 482,900, 13.0 s, 27 µs, 390 µs |
| syscall time by kind (trace syscall profile) | write 6.6 s, fsync 4.6 s, read 1.5 s (at 300 s) | |
| GC cycles | 4 (one every ~1.25 s) | 3 (one every ~1.7 s) |
| concurrent mark phase: total / max | 359 ms / 114 ms | 188 ms / 75 ms |
| STW sweep termination / mark termination, max | 6.3 ms / 2.3 ms | 2.3 ms / 3.4 ms |
| mark-assist ranges (goroutine time, mostly waiting) | 2,084, 3.76 s | 1,507, 1.57 s |

The Ps are held 87–91 % of wall time, but the process gets only 1.6 cores. So **about half of the time a P is
held, its thread is waiting for a vCPU**. The VM is oversubscribed: ClickHouse, Postgres, Redis, docker-proxy, the
OrbStack forwarder, dockerd and softirq all compete for the same 4 vCPUs. The ~140 runnable goroutines and 1.5 ms
mean scheduling latency are the in-process view of that shortage.

GC is not the problem. Background mark costs ~3 % of CPU, assist CPU is 0.1 %, and STW pauses are at most 6 ms.

**Coalescer workers in the trace** (share of wall time per goroutine, 300 s):

| goroutine | waiting (network = Postgres) | **runnable (waiting for CPU)** | running | syscall |
|---|---|---|---|---|
| G129, shard 5 (4 tenants) | 52 % (net 44 %, select 8 %) | **38 %** | 7 % | 3 % |
| G77, shard 1 | 54 % (net 39 %) | **40 %** | 3 % | 3 % |
| G79, shard 3 | 57 % (net 45 %) | **37 %** | 3 % | 3 % |
| G130, shard 6 | 56 % (net 40 %) | **38 %** | 3 % | 3 % |
| G131, shard 7 | 57 % (net 42 %) | **37 %** | 3 % | 3 % |
| G107, `ServerLog.Run` | 40 % | **57 %** | 3 % | 0 |
| G132, `MessageWriter.Run` | 99 % | 1 % | 0 | — |
| G133, `Settler.Run` | 81 % | 11 % | 6 % | 1 % |
| G134, `ReceiptLog.Run` | 35 % | 17 % | 4 % | 44 % |
| G135, `SendJournal.Run` | 30 % | 13 % | 5 % | 52 % |

The 120 s trace gives the same picture: the coalescer workers are runnable 39–42 % of the time.

A coalescer batch for one tenant takes about 16–20 serial round trips: template, suppression, balances and the
ledger hold, each in its own `WithTenant` transaction, plus waiting for the journal fsync. Every round trip pays the
Go scheduling delay, and the Postgres backend's own scheduling delay, on top of the query. Shard 5 does four
tenants' worth of round trips per batch, so its cycle is roughly 4× longer: about 150–190 ms against about 30–40 ms.
That gives its tenants ~290 ms of queueing (131 waiting ÷ 452/s), against ~55–90 ms for the other tenants.

## 6. Is the load generator the limit?

Mostly no. Its fixed concurrency is what turns server latency into the shortfall below 4,000/s:

* It is a **closed loop**: 1,024 workers (`cmd/loadtest/api_rcs.go:39,86-105`), and a pacer that drops missed slots
  instead of catching up (`cmd/loadtest/rcs.go:435-445`). Achieved rate = 1,024 / mean latency, so 3,616/s implies a
  mean cycle of ~283 ms. Reaching 4,000/s needs ≤ 256 ms.
* Most of that latency is **inside the server**. At 300 s, the API held 634 send handlers plus ~250 sends in
  middleware (Redis and the log lock), about **890 of the 1,024** client slots. The block profile puts
  ~695 goroutines in `Coalescer.submit` over 30 s, which alone is ~192 ms per request. The client and the network
  account for ≲ 13 % of the latency.
* The carrier sees each message about 9 ms after the client gets its 202 (to-carrier p50 204 ms against http p50
  195 ms). The submit path is not what holds things up.
* Caveats: the generator, the fake carrier (80 ms answers, ~4,700 webhooks/s at 512 concurrency) and OrbStack's
  host-side forwarder all run on the same Mac. That Mac is an Apple M5 with 4 performance cores and 6 efficiency
  cores (`sysctl`). A 2-vCPU VM can stay on performance cores. A 4-vCPU VM plus this host load cannot, so some vCPU
  time lands on efficiency cores or gets time-sliced. That would explain why CPU per message rose **uniformly**
  across unrelated processes from 2 to 4 vCPU (API +55–70 %, ClickHouse +38 %, outside the containers +60 %, unfixed
  build), with no change in the code path. This is a **hypothesis**: nothing inside the VM can see host scheduling.
  The test that settles it: run the generator and fake carrier on another machine, or watch per-core use on the Mac
  (`powermetrics`) during a run.

## 7. Bottlenecks, ranked

1. **Box CPU (the limiting resource)**: 87.7 % busy, load 8–13, ~140 runnable goroutines in the API, 1.5 ms mean
   and 16–18 ms p99 scheduling latency. At 0.97 ms of box CPU per message the ceiling is ~4,100/s at 100 % busy.
   CPU per message rises with core count (0.77 → 1.16 ms unfixed), which is the main reason 2× cores gave only ×1.2–1.45.
2. **Coalescer serial chains and shard skew**: this is where the CPU shortage becomes throughput loss. ~700 requests
   wait in `Coalescer.submit` (~68 % of latency). Workers are runnable 37–42 % of the time and waiting on Postgres
   40–45 %. Only 5 of 8 workers are used, and one carries 50 % of the traffic.
3. **Request logging**: 98 % of mutex contention, 64–71 waiters, about 8 ms per request before the response flush.
   It costs 8 % of API CPU, plus ~0.2 core of dockerd and containerd-shim copying stdout, plus ClickHouse
   `server_log` inserts and merges. Together that is about 10–12 % of the busy box.
4. **Redis, 3 round trips per send**: `abuseGuard` PTTL (`internal/api/abuse_guard.go:70`), `countWindow` INCR+EXPIRE
   pipeline (`:94`, `:123-131`) and `allowSend` INCR (`internal/api/send_ratelimit.go:62`). Together 10.7–11.5 % of
   API CPU, plus 0.135 core of Redis, and the pool of 128 is transiently exhausted.
5. **Port forwarding and network plumbing (lab-specific)**: ~0.83 core outside the containers (docker-proxy ~0.3,
   OrbStack forwarder 0.2–0.4, dockerd and shim ~0.2), plus 14–17 % softirq. About a quarter of the busy box.
6. **Per-request HTTP cost**: write(2) 17 %, framing 15 %, malloc 12 % cumulative, JSON 9 %. This is inherent to
   ~12k HTTP exchanges a second: sends, webhooks and carrier submits.
7. **Profiling knobs**: ~5.5 % of API CPU in every local run, from `main.go:102-103`.
8. Not bottlenecks: fsync group commit (7 % CPU, healthy), ClickHouse (0.68 core of its 3-core limit), Postgres
   CPU (0.18 core; its *latency* matters, its CPU does not), GC, and the remaining suspects in §3.

## 8. Fixes (gains are estimates from the numbers above)

### Increase CPU headroom (raises the ceiling)

| fix | type | where | expected |
|---|---|---|---|
| Sample successful hot-route request lines, e.g. `REQUEST_LOG_SUCCESS_SAMPLE=100` | config, needs the legal sign-off the code comment describes | `internal/api/logging.go:44-62`, `internal/platform/config/config.go:332` | −~7 % API CPU, −~0.2 core dockerd/shim, less ClickHouse `server_log` work, and the 64-waiter lock gone from the response path. **About +8–12 % msg/s**, and −8 ms latency |
| If every line must be kept: write stdout through a buffered, asynchronous writer (channel plus one goroutine doing `bufio` writes, flushing every few ms), so the slog mutex never covers a syscall or a scheduling handoff; and/or run the container with Docker's `local` log driver | code / deploy | `internal/platform/telemetry/logger.go:113-122`, `deploy/docker-compose.yml` logging block | removes the lock wait (~8 ms per request) and part of the shim and dockerd CPU; about +3–5 % |
| One Redis round trip per send: a single pipeline or Lua script for the ban PTTL, the key window INCR+EXPIRE and the tenant send-rate INCR. Or skip the per-IP ban lookup for requests that authenticated with an API key (already exempt from IP counting) | code | `internal/api/abuse_guard.go:68-99`, `internal/api/send_ratelimit.go:48-70` | −6–8 % API CPU, −~0.08 core Redis, ends the pool exhaustion; about +4–6 % |
| Turn mutex and block profiling on only when asked (e.g. `PPROF_CONTENTION=1`) | code | `cmd/control-api/main.go:102-103` | −~5 % API CPU in local runs, and cleaner measurements |
| Load-test topology: run the generator and fake carrier off the Mac that hosts the VM, or inside the VM on the compose network; skip the userland proxy (`network_mode: host` for the API in the local overlay, or Docker `userland-proxy: false`). Put nginx in front if production cost is the question | test setup | `deploy/docker-compose.local.yml`, `profile4c.sh` | frees ~0.3–0.6 core in the lab, and settles the efficiency-core hypothesis. Needed before any cores-scaling claim |
| JSON on the two hot routes: a faster decoder for `ParseAirtelWebhook` and the send body, and fewer allocations in the 202 encoder | code | `internal/connector/*airtel*`, `internal/gen/api` response path | −3–5 % API CPU |

### Cut critical-path latency (lets the closed loop reach the asked rate, and keeps the box busy)

| fix | type | where | expected |
|---|---|---|---|
| **Spread tenants across Coalescer workers**: assign each newly active tenant to the least-loaded worker (a sticky map, so one tenant still has one batch at a time), or raise `coalesceWorkers` to 32–64 with a full-UUID hash. One-worker-per-tenant is the property that matters, and both options keep it | code | `internal/sending/coalesce.go:55` (`coalesceWorkers`), `:167-168` (`shardFor`) | hot-shard queueing 290 → ~60–90 ms; mean latency ~283 → ~170–190 ms; the generator reaches its 4,000/s pace (+10 %) if CPU allows (box → ~97 %) |
| **Fewer serial Postgres round trips per tenant per batch**: one `WithTenant` per tenant per batch with `pgx.Batch` pipelining the template, suppression and balance reads (one round trip instead of ~12), the ledger hold in the same or one more transaction, and the batch's tenants processed concurrently (different wallets, so no lock conflict) | code | `coalesce.go:638` (`GetTemplate`), `:729` (`SuppressedSet`), `:735` (`ListWalletBalances`), `:791` (`AppendLedgerEntry`), `internal/store/pool.go:59-79` | batch cycle ~150 ms → ~30–40 ms for a 4-tenant batch; each round trip removed also saves ~1.5 ms of scheduling delay while the box is saturated |
| Cache approved templates in HotCache (with invalidation on status change) | code | `coalesce.go:636-650`, `internal/store/compliance.go` | one transaction fewer per batch per template |
| Optional stopgap: `REDIS_URL ?pool_size=256` | config | `internal/store/redis.go:24-26` | treats the symptom only; the 1-round-trip change is the fix |
| Load-test reproducibility: create tenants whose UUIDs land on distinct shards (or fix the assignment), and report the server-side `duration_ms` beside the client latency | test | `cmd/loadtest` setup | removes the 2/8 vs 3/8 vs 4/8 skew that confounds comparisons between runs |

### What 4 vCPU could do

With the latency fixes alone, the run should reach about **3,900–4,000/s** at ~97 % box CPU. Adding the CPU cuts,
mainly logging, Redis, profiling and the lab's forwarding chain, saves roughly 0.2–0.3 ms per message out of
0.97 ms. That would put the 4-vCPU ceiling at about **4,500–5,000/s**. Whether 4 cores scale further than that
depends on the host-topology question in §6, so test it with the generator off the box first.
