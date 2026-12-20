# REA findings: our binary, Jasmin, competitor SDKs, Rust SMPP

Date: 2026-12-20. Tool: REA `rea@7.2.0`, run as `npx -y rea-agents@latest <cmd> --json` from
`/private/tmp/claude-501/s/226791968109/scratchpad/rea/`, which is outside the repo. Nothing downloaded was
installed, imported or executed. Python that read the downloads ran with `python3 -I`. npm packages came
through `npm pack --ignore-scripts`.

Labels used below:
- **[O] observed**: read directly from an artifact, with an Evidence ID or a file:line.
- **[I] inferred**: reasoning from observations.
- **[U] unknown**: not established.

Evidence files (complete JSON, kept in the scratchpad; they do not survive a reboot):
`/private/tmp/claude-501/s/226791968109/scratchpad/rea/ev/`

Note: the build came from the working tree. Another session has 19 uncommitted files in it, so build info shows
`vcs.modified=true` and version `v0.0.0-20261219160923-152cd1800dbc+dirty`. No repo file was changed by this work.

---

## Target 1: our own binary (`cmd/control-api`)

### Commands

| Command | Result |
|---|---|
| `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w"` (the local-stack.sh flags) | ok, 24,772,770 B |
| `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w -X main.commit=…"` (the `.github/workflows/deploy.yml:60` flags, i.e. production) | ok, 26,857,634 B |
| same with `GOAMD64=v3` | ok, 26,841,250 B |
| same with `GOAMD64=v3 -pgo=multi-fix-cpu.pprof` | ok, 27,021,474 B |
| arm64 with `-pgo=multi-fix-cpu.pprof` | ok, 24,903,842 B |
| arm64 without `-s -w` (to read symbol sizes) | ok, 34,654,590 B |
| `rea inspect-go-binary <amd64>` | ok, `ev_c9956763ee22eb3cbd0f49ef4d763c3aca3363e9cdd112cf4f91b8f7106263fc` (sha256 `2ab4461f…`) |
| `rea inspect-go-binary <amd64-v3-pgo>` | ok, `ev_f6442fb0ee3964d2ee9a808746f0a0c3cc3fe61fe536bb8110f70c13e51f706f` |
| `rea inspect-go-binary <arm64>` | ok, `ev_f51ac8bc89b706feaa6333284580be170ad2048fc7af19014029ce64d2f9195e` |
| `rea inspect-binary-hardening <amd64>` | ok, `ev_f48b7c9fa63f24a715f807fe303da8e8951e74933c195f423f5dae4f233fc672` |
| `go tool nm -size`, ELF section table, `go tool pprof` on `multi-fix-cpu.pprof` (21k msg/s run, 15 s, 14.37 s samples) | ok |
| `go list -m -u` for the key dependencies | ok |
| REA native decompilation (Ghidra/IDA) | not used. The Go build-info route needs no engine, and none is installed. |

### Observations

- [O] Go toolchain `go1.26.12`; `-compiler=gc`, `-buildmode=exe`, `-trimpath=true`, `CGO_ENABLED=0`
  (ev_c995…).
- [O] Production amd64 builds at `GOAMD64=v1`, the baseline with no AVX/AVX2. The local arm64 build is at `GOARM64=v8.0`.
- [O] No `-pgo` setting in the production build. The PGO variant records `-pgo=multi-fix-cpu.pprof` (ev_f644…).
- [O] No `-ldflags` setting is recorded, even though the build passes `-s -w -X main.commit=…`. [I] cmd/go
  leaves ldflags out of build info when `-trimpath` is set. `vcs.revision` and `vcs.modified` are recorded
  anyway, so `-X main.commit` repeats information that `debug.ReadBuildInfo()` already has.
- [O] Dependency versions (ev_c995…): gosmpp **v0.3.1** (no newer release), clickhouse-go/v2 **v2.48.0**
  (v2.53.0 available), ch-go v0.74.0 (v0.76.0), pgx/v5 **v5.10.0** (v5.13.0), go-redis/v9 **v9.22.0**
  (v9.24.1), klauspost/compress v1.20.2 (v1.21.0), x/text v0.41.0 (v0.45.0). The module graph contains no broker
  client: no Kafka, NATS, AMQP or Redpanda in build info, and no hits from a grep of `internal/` and `cmd/`.
- [O] Hardening (ev_f48b…): PIE disabled (ET_EXEC), NX enabled, RELRO absent, stripped, no CET. These are
  normal values for a static Go binary.
- [O] What makes the binary big (ELF sections, amd64): `.text` 12.18 MB, `.gopclntab` 8.78 MB, `.rodata` 4.66 MB.
  Symbol sizes by module (unstripped arm64):
  - Relay's own code: 2.97 MB, including the generated `api.HandlerWithOptions` at 38 KB.
  - jackc/pgx: 1.20 MB.
  - ClickHouse: 0.65 MB, plus `ch-go/proto.init` at 124 KB.
  - brotli dictionaries: 0.52 MB.
  - go-redis: 0.47 MB.
  - x/text: 0.43 MB.
  - gosmpp: 0.09 MB.
- [O] `crypto/internal/fips140/drbg.memory` is a single 32 MiB zero-filled `.noptrbss` symbol. [I] It takes
  virtual address space only: it adds about 33 MB to VSZ but nothing to the file, and only touched pages count
  toward RSS. Do not read VSZ as memory use.
- [O] PGO size cost: arm64 grows by +131 KB (+0.53%); amd64 v3+PGO grows by +164 KB (+0.61%) over v1.
  The build took 16 to 19 s against 2 s cached, because PGO rebuilds every package. `GOAMD64=v3` alone saves 16 KB.
- [O] CPU profile of the 21k msg/s run (`go tool pprof -top -cum`):
  - `Syscall6` takes **19.5% flat**. 16.6% of that is `gosmpp.(*Connection).WritePDU` reaching `net.(*conn).Write`
    from `transmittable.loopWithEnquireLink`.
  - `mallocgc` cum is 17.1%; `gcBgMarkWorker` 5.7%; `scanObject` 6.4%.
  - `store.(*MessageWriter).flush` takes 13.5%, of which ClickHouse `batch.Append` is 7.2%.
  - `connector.smppParts` takes 7.3%, almost all in `golang.org/x/text/transform.Bytes` (GSM 03.38 encoding).
  - `regexp` takes 3.5%, split between `compliance.LinksIn` (`FindAllString`, 1.7%) and
    `messaging.MatchesTemplate` (`MatchString`, 1.7%).
  - `Settler.settle` takes 5.9%.
- [O] The gosmpp source (`gosmpp@v0.3.1/connection.go:44-49`) allocates a 64-byte buffer for every PDU,
  marshals into it and calls `conn.Write` once per PDU. `transmittable.write` (`transmittable.go:213`) also calls
  `SetWriteTimeout` on every PDU. The loop (`loopWithEnquireLink`) takes one PDU from `t.input` and writes it,
  with no coalescing. Reads are buffered: `bufio.NewReaderSize(conn, 128<<10)`.
- [O] `gosmpp.Dialer` is `func(addr string) (net.Conn, error)` (`connect.go:19`). This is a supported place to
  hook in our own `net.Conn` wrapper.
- [O] `deploy/docker-compose.yml:111-112` already sets `GOMEMLIMIT: 1200MiB` and `GOGC: "200"`.
  `store.RecentSends` holds 100,000 records (comment at `message_writer.go`: "roughly 100 MB").
  `MessageRecord` (`store/messages.go:14`) has about 10 pointer fields (`*uuid.UUID`, `*string`).
- [O] Incidental: `openapi/control.json` is a dangling symlink to `../../SMS-UI/openapi.json`.

### Inferences

- [I] The send path is bound by syscalls and allocation, not by compute. Gains will come from fewer `write(2)`
  calls, fewer allocations and fewer GC-scanned pointers. Using a newer instruction set (`GOAMD64=v3`) will gain
  little.
- [I] PGO gives a moderate gain on Go code that is hot in the profile (inlining and devirtualization in
  `settle`, `smppParts` and `InsertMessages`). It does nothing for syscalls. Go's own documentation reports a
  typical 2 to 14%. **[U] We have not measured this for Relay.** A loadtest A/B is needed.

### Improvements for Relay

| # | Change | Tag | Expected effect | Evidence |
|---|---|---|---|---|
| 1.1 | Coalesce SMPP writes: wrap the bind's `net.Conn` through `gosmpp.Settings`' Dialer with a write buffer that flushes at about 16 KB or after about 200 µs idle, or vendor/fork gosmpp and drain `t.input` without blocking into one `bufio.Writer` with a single flush. This is the same start_send/poll_flush pattern rusmppc uses (Target 4). Set the write deadline once per flush, not once per PDU. | minor (wrapper) / major (fork) | Removes most of the 16.6% write-syscall CPU at high window sizes. Adds ≤ 200 µs latency per PDU. | pprof `WritePDU`→`Syscall6` 16.6%; `gosmpp connection.go:44`, `transmittable.go:213`, `connect.go:19` |
| 1.2 | Encode each distinct campaign body once. Cache GSM7/UCS2 bytes and segment split keyed by body hash, and use an ASCII-to-GSM7 lookup table as a fast path instead of `x/text/transform`. | minor | Up to about 7% CPU, since a campaign sends one body to many numbers. | pprof `smppParts` 7.3% |
| 1.3 | Take `regexp` out of the per-message path. Run `LinksIn` and `MatchesTemplate` once per (template, body), cache the verdict, and put a `strings.Contains("http")` pre-check in front of `LinksIn`. | minor | About 3% CPU | pprof regexp 3.5% |
| 1.4 | Ship `cmd/control-api/default.pgo` from a fresh production-shaped profile. Go picks up `default.pgo` in the main package automatically; refresh it every release. | minor | 2 to 14% on hot Go code (Go docs) [U: measure]; +0.5% binary size; slower CI build | ev_f644… `-pgo` setting; sizes above |
| 1.5 | Build production as `GOAMD64=v3` after checking `grep -o 'avx2\|bmi2\|fma' /proc/cpuinfo` on the VPS. If the flags are missing, the binary refuses to start. | minor | Small (≤ a few %), because the work is syscall/GC bound | ev_c995… `GOAMD64=v1` |
| 1.6 | Make `RecentSends` pointer-free: a slab of fixed-size structs (UUIDs as `[16]byte`, small enums as `uint8`, refs in a byte arena) indexed by `map[string]uint32`. The GC then does not scan 100k pointer-rich records. | major-ish (store internals) | Cuts part of the 5.7% mark work and the 6.4% `scanObject`. Lets the ring grow past 100k (its comment says 300k was slower because of GC scanning) without the GC penalty. | `recent_sends.go:23`, `messages.go:14`, compose GOGC note |
| 1.7 | Dependency upgrades: clickhouse-go 2.53, ch-go 0.76, pgx 5.13, go-redis 9.24.1, compress 1.21, x/text 0.45. Gate with govulncheck and the loadtest. | minor | [U] Changelog perf notes could not be read: GitHub is unreachable from this sandbox. The gain is uncertain; the main value is security fixes and bug fixes. | `go list -m -u` |
| 1.8 | Drop `-X main.commit` and read `vcs.revision` from `debug.ReadBuildInfo()`, or keep it knowing it is not visible in build info. | minor (hygiene) | none on perf | ev_c995… no `-ldflags` setting |
| 1.9 | Optional hardening: `-buildmode=pie` | minor | Security only; small cost | ev_f48b… |

---

## Target 2: Jasmin SMS gateway (Python/Twisted)

### Commands

| Command | Result |
|---|---|
| PyPI JSON API `https://pypi.org/pypi/jasmin/json` | ok. Latest is **0.11.1** (2024-03-27), published as **sdist only**. The newest wheel is **0.10.6** (2021-01-03). |
| `curl` sdist 0.11.1 and wheel 0.10.6 into `rea/jasmin/` and check sha256 against PyPI digests | ok (both match) |
| `rea inspect-python-wheel jasmin-0.10.6-py2.py3-none-any.whl --detail summary --evidence_output …` | ok, view `ev_b5069993efe95f7a30e4d72df86e514c92c57bbfe30002ecaca43274a92baf25`, parent `ev_a491b5b4fc55b544f155cae815e44aba7498b8cdd2682eee57a905d7a90f224d` |
| `tar -xzf` of the 0.11.1 sdist into `rea/jasmin-src/` (read only) | ok, 17,634 lines of Python excluding tests |

### Observations

- [O] Wheel 0.10.6 (ev_a491…): pure-Python (`root_is_purelib`), tags py2/py3-none-any, 176 members.
  RECORD check: 175 verified, 1 `no_hash` (RECORD itself), 0 mismatches. 0 entry points, 0 native extensions.
  `top_level` includes `tests`, a packaging slip.
- [O] Runtime dependencies (0.11.1 PyPI metadata): Twisted ~23.10, txAMQP3 (RabbitMQ), txredisapi plus redis
  (Redis), celery ~5.3 (REST batch workers), falcon (REST), smpp.pdu3/smpp.twisted3, prometheus-client.
- [O] **One queue per connector**: `managers/clients.py:249-257` declares a topic exchange `messaging`, and for each
  connector a queue `submit.sm.<cid>` bound to the same routing key. MO messages go to `deliver.sm.<cid>`
  (`listeners.py:670`). DLR events go to `dlr.submit_sm_resp` and `dlr.deliver_sm` (`listeners.py:394,742`),
  and from there to `dlr_thrower.http` and `dlr_thrower.smpps` (`managers/dlr.py:229,291`).
- [O] **Flow control**: `basic_qos(prefetch_count=1)` per consumer, "to get correct throttling"
  (`clients.py:244-245`). The submit callback `yield`s on `sendDataRequest` until the submit_sm_resp arrives
  (`listeners.py:236-239`).
- [O] **Throttling**: per connector `submit_sm_throughput` (default **1** msg/s, `smpp/configs.py:183`).
  This is a sleep-before-take QoS (`listeners.py:151-168`; ≥0.10.13 pauses instead of requeuing).
- [O] **Retry by error code**: `submit_error_retrial`, with defaults ESME_RSYSERR 2×30 s,
  ESME_RTHROTTLED **20×30 s**, ESME_RMSGQFUL 2×180 s, ESME_RINVSCHED 2×300 s (`managers/configs.py:51-58`).
  Retries are done by AMQP reject plus a delayed requeue (`requeue_delay` default 120 s). Messages older than
  `submit_max_age_smppc_not_ready` (1200 s) are discarded while the bind is down. Messages also carry an
  `expiration` header.
- [O] **DLR correlation in Redis with a TTL**:
  - `dlr:<msgid>` hash holding the callback info.
  - `queue-msgid:<smsc_msgid>` mapping the SMSC message id to the internal id, with `expire` = `dlr_expiry`
    (default 86400 s) (`dlr.py:250-257`). The key is deleted at a final state or for level-1 DLRs (`dlr.py:242-244`).
  - Long MO parts are held in `longDeliverSm:*` with a 300 s TTL (`listeners.py:447,710`).
  - `dlr_msg_id_bases` normalizes hex and decimal SMSC ids (`listeners.py:497-526`).
- [O] **REST "batch"** (`protocols/rest/api.py:157-260`): `POST /secure/sendbatch` takes
  `{globals, messages[], batch_config{callback_url, errback_url, schedule_at}}`. It returns
  `{batchId, messageCount}` at once and fans out **one Celery task per destination**. Each task then calls
  Jasmin's own HTTP `/send` (`rest/tasks.py:29`), with per-worker throughput QoS and `smart_qos`.

### Inferences

- [I] Jasmin's SMPP client keeps **one message in flight per connector queue**: prefetch 1 plus waiting for
  `submit_sm_resp`. Its throughput per bind is bounded by round-trip time (about 1/RTT). It scales by adding
  connectors, not windows. Relay's windowed `SMPPBind` is already ahead on this point, so do not copy this.
- [I] Its batch API is only a façade: the batch is exploded at the edge into per-message HTTP calls. Customers
  get the convenience of one request per batch; the internal hops stay per message.
- [I] Relay already does two things Jasmin does: it retries `ESME_RTHROTTLED`/`ESME_RMSGQFUL`
  (`connector/smpp.go:650-685`; 6 tries, 250 ms to 4 s, inline), and it handles both hex and decimal carrier
  ids (`sending/drain.go:218-226`).
- [I] Where they differ: Relay's throttle retry holds the window slot while it sleeps. Jasmin's
  requeue-with-delay frees the connector for other traffic.

### Design ideas Relay lacks

| # | Idea | Tag | Effect | Evidence |
|---|---|---|---|---|
| 2.1 | **Durable per-route queue** (`submit.sm.<route>`) between campaign expansion and binds, so a bind outage or a throttle storm parks messages instead of blocking producers. With Kafka/Redpanda/NATS JetStream this is one topic or subject per route. | major | A crash or restart loses nothing; producer and consumer rates are decoupled; you can add consumer processes | `clients.py:249-257` |
| 2.2 | **Error-code retry table** in config: count, delay and max age per SMPP status, delayed off the window, plus a per-message `expiration` and max age while the bind is down | minor | Long throttle storms (Jasmin allows 20×30 s) stop showing up as failures; window slots are freed during backoff | `configs.py:51-63`, `listeners.py:180-216` |
| 2.3 | **TTL-bounded DLR correlation** separate from the message store (Jasmin: Redis keys with `dlr_expiry`). At 100 crore/day, 24 h of keys is about 10⁹ entries, too many for Redis on 8 GB. Keep Relay's batched ClickHouse lookup (`FindMessagesByCarrierRefs`, `message_writer.go:394`) and make the in-process ring compact (see 1.6). Jasmin's pattern only helps at lower volume. | minor | Explicit TTL and cleanup semantics | `dlr.py:250-257` |
| 2.4 | **Per-connector stats** (`throttling_error_count`, `other_submit_error_count`, `last_sent_pdu_at`) exported to Prometheus | minor | Operators can see bind health | `smpp/protocol.py:83-100` |

---

## Target 3: competitor SDKs (bulk-send API design)

### Commands

| Command | Result |
|---|---|
| `npm pack @infobip-api/sdk --ignore-scripts` into `rea/npm-_infobip-api_sdk/` | ok: v0.3.2, 58 files, integrity `sha512-Jj/FSBWLvt7…` |
| `npm pack twilio --ignore-scripts` into `rea/npm-twilio/` | ok: v6.4.1, 1,553 files, 17.1 MB unpacked |
| `rea analyze-javascript-application <infobip> --detail summary --evidence_output …` | ok, view `ev_d648a0fcbd0677814281eec50240935cef8e129c97a800f5eb5af1ff82fd627f`, parent `ev_b9dd6d9200d3f71b591a0794a2c0e48957b00ae4fb8d023952a9fe86468eb514` (36 JS files parsed, 0 failures) |
| `rea analyze-javascript-application <twilio> --source-path lib/rest/api/v2010/account/message.js --source-path lib/rest/notify/v1/service/notification.js --source-path lib/base/RequestClient.js --source-path lib/rest/bulkexports/v1/export/day.js --detail summary …` | ok, view `ev_860b0f049ccb0379344113708e5bd3bf55ac5073bacf0e7be22ca49bf7b12e0d`, parent `ev_aa054a4853622fd2ea5d74622caa6b4aa2629474c1740895b076e2dbf9e7c501` |
| `infobip-api-client-ts` | not fetched. The Infobip SDK above was enough. |

- [O] REA limitation: its request family found 0 request relations in both packages. Both SDKs use axios, and
  REA's request extraction covers only fetch, WebSocket and node http/https (stated in the Evidence limitations).
  The endpoint facts below therefore come from reading the shipped `src/` and `lib/` files directly.

### Observations

- [O] **Infobip** `src/apis/sms.ts:8-19`: send goes to `POST /sms/2/text/advanced` (and `/sms/2/binary/advanced`).
  Scheduled bulks use `/sms/1/bulks` (GET/PUT by `bulkId`) and `/sms/1/bulks/status` (pause, resume, cancel).
  Reports are pulled from `/sms/1/reports`, logs from `/sms/1/logs`.
- [O] Fields the Infobip validator accepts (`src/utils/validators/sms.ts`):
  - `messages[]`, each with `destinations[]` (`to` ≤ 50 chars).
  - `sendingSpeedLimit.amount` (with a time unit).
  - `deliveryTimeWindow{days, from, to}`.
  - `regional.indiaDlt` (principal entity id and content template id).
  - `binary.hex`.
  So **one HTTP request carries many messages × many destinations**, and the batch has a `bulkId`.
- [O] **Twilio** `lib/rest/api/v2010/account/message.js:315-374`: `POST /Accounts/{sid}/Messages.json` takes a
  **single `To`** per request. Options include:
  - `StatusCallback`, `SendAt` and `ScheduleType`, `ValidityPeriod`, `MessagingServiceSid`.
  - **`ContentRetention: retain|discard`** and **`AddressRetention: retain|obfuscate`**
    (`message.d.ts:11-15,64-66`).
  Bulk send goes through Notify `ToBinding[]` (`notify/v1/service/notification.js:67-68,125-126`).
  Logs are exported per day as files: `/Exports/{resourceType}/Days/{day}` (`bulkexports/v1/export/day.js:36`).
- [O] Twilio client (`lib/base/RequestClient.js:56-102`): keep-alive on by default; `maxSockets`; opt-in
  `autoRetry` with exponential backoff **on HTTP 429 only** (`maxRetries` 3, `maxRetryDelay` 3000 ms).

### Inferences

- [I] Relay's public send API is `POST /v1/messages`, one message per request (generated routes in
  `internal/gen/api`). Its webhooks deliver one event per POST (`webhook/webhook.go:80`). At a cap of about
  6k req/s, a per-request API cannot reach 11.6k msg/s (100 crore/day), however fast the SMPP side is.
  Infobip's `messages[] × destinations[]` shape makes HTTP cost scale with batches, not messages.
- [I] Twilio's retention flags show a storage lever in the API itself: a tenant can ask for message bodies to be
  dropped and numbers obfuscated after sending. That directly cuts bytes per stored message.
- [I] Twilio's daily file exports suggest a storage tier: hot rows stay a few days in the database, and older
  history moves to compressed daily files.

### Improvements for Relay

| # | Change | Tag | Effect | Evidence |
|---|---|---|---|---|
| 3.1 | **Bulk send endpoint** `POST /v1/messages:batch` (Infobip shape): `{bulkId?, globals{sender, template, dlt}, messages[{to[] or destinations[{to, ref}], vars}]}` with up to 10k destinations. Return `202 {bulkId, accepted, rejected[]}` and feed it into the existing campaign/page pipeline. | major | HTTP cost drops by up to ×1000 per message; removes the ~6k req/s API ceiling as a factor | infobip `sms.ts:8`, validator fields |
| 3.2 | **Bulk control**: `GET/PUT /v1/bulks/{bulkId}` (status, reschedule, pause, resume, cancel), and `sendingSpeedLimit` and `deliveryTimeWindow` per bulk. These match `regional.indiaDlt` needs. | minor (campaign features largely exist) | Parity with Infobip | infobip `sms.ts:18-19,110-180` |
| 3.3 | **Batched webhooks**: deliver `{results:[…up to N events]}` per POST, flushed every X ms. Customers opt in. | minor | Cuts webhook HTTP calls by N× at DLR rates of 11.6k/s | Relay `webhook.go:80`; Infobip reports are result lists (`sms.ts:184-196`) [I] |
| 3.4 | **Retention flags per tenant or request**: `content_retention=discard` (store template id and variables hash, not the body) and `address_retention=obfuscate` (store a hash or last 4 digits after N days) | minor | Storage per message falls by the body share; also helps DPDP compliance | twilio `message.d.ts:11-15` |
| 3.5 | **Daily cold export**: after N days, move ClickHouse partitions to compressed Parquet/Native files in object storage, with an API like `/Exports/Messages/Days/{day}` | major | Hot storage stays bounded; old data costs object-storage prices | twilio `day.js:36` |
| 3.6 | **SDK and server guidance on 429**: send `Retry-After` and document client backoff | minor | Smoother behavior under limits | twilio `RequestClient.js:56-95` |

---

## Target 4: Rust SMPP crates, and Kannel

### Commands

| Command | Result |
|---|---|
| crates.io API `crates/rusmpp`, search `q=smpp` | ok |
| `curl static.crates.io/crates/{rusmpp,rusmpp-core,rusmppc}/…-0.4.0.crate` into `rea/rusmpp/`, then `tar -x` (read only, nothing built) | ok. sha256: rusmpp `f064611c…`, rusmpp-core `39d9bb60…`, rusmppc `cd862610…` |
| `git clone --depth 1 https://github.com/kneodev/ksmppd` and `git ls-remote` of a Kannel mirror | **failed**: GitHub port 443 is blocked from the sandbox |
| `curl https://www.kannel.org/download/1.4.5/gateway-1.4.5.tar.gz` | **failed**: connection refused from the sandbox |

### Observations

- [O] rusmpp 0.4.0 (2025-12-16), first released 2024-03-02. It has 12 versions, 23,643 total downloads and 7,023
  recent. License MIT/Apache-2.0, MSRV 1.85.
- [O] It is split into three crates:
  - `rusmpp` (594 lines, a façade).
  - `rusmpp-core` (26,719 lines, 176 files: the PDU codec, with `tokio-codec`, `serde` and `tracing` features).
  - `rusmppc` (5,086 lines: an async tokio client with enquire_link interval, 5 s response timeout and rustls TLS
    by default).
- [O] rusmppc writes through a tokio `Framed` sink: `start_send` and then `poll_flush` (`connection.rs:49,388`).
  It has no window or throttle settings in `builder.rs`.
- [O] Other crates: `smpp34` 1.5.3 (updated 2026-12-07, 4,777 downloads). The rest have under 20k downloads or
  are stale (`smpp-pdu` last released 2021).

### Inferences

- [I] Rust SMPP is usable but young. It has a single maintainer group, is pre-1.0 (0.x with alphas in 2025) and
  has small adoption. A Rust rewrite would need us to build windowing, throttling, rebind and DLR handling
  ourselves; gosmpp plus Relay already provide these. The profile shows syscalls and GC, not language overhead,
  as the cost. Points 1.1, 1.2 and 1.6 recover most of what Rust would bring, at a fraction of the risk.
- [I] rusmppc's coalesced sink writes are the pattern to copy into Go (1.1).
- [U] Kannel and ksmppd store-file and queue design could not be checked against source here. From general
  knowledge only, not verified: Kannel bearerbox keeps an append-only "store" file (or spool directory) of
  in-flight messages, rewritten periodically for crash recovery, with sqlbox as an SQL-backed alternative. Treat
  this as background, not evidence.

---

## Finding ledger

| ID | Conclusion | Type | Confidence | Evidence | Search boundary / unknowns |
|---|---|---|---|---|---|
| F1 | Production binary: go1.26.12, CGO off, trimpath, GOAMD64=v1, no PGO | O | high | ev_c9956763…, ev_f51ac8bc… | Working-tree build (+dirty); CI may differ only in commit |
| F2 | ldflags not visible in build info because of -trimpath; vcs.revision is present | O + I | high | ev_c9956763… | none |
| F3 | Deps: gosmpp 0.3.1 (latest), clickhouse-go 2.48 (2.53 out), pgx 5.10 (5.13), go-redis 9.22 (9.24.1); no broker in the module graph | O | high | ev_c9956763…, `go list -m -u` | Changelog perf notes unread (GitHub blocked) |
| F4 | Binary is 26.9 MB: .text 12.2, .gopclntab 8.8, .rodata 4.7; 32 MiB FIPS DRBG BSS is virtual only | O | high | ELF sections, `go tool nm` | Size has no effect on throughput |
| F5 | PGO adds +0.5 to 0.6% size; runtime gain not measured | O / U | high / — | ev_f6442fb0…, bin sizes | Needs a loadtest A/B |
| F6 | One write(2) per SMPP PDU = 16.6% CPU at 21k msg/s; fixable through a Dialer wrapper or a fork | O + I | high | pprof, gosmpp `connection.go:44`, `connect.go:19` | Latency effect of the flush timer not measured |
| F7 | GSM7 encoding through x/text = 7.3% CPU; regexp = 3.5% | O | high | pprof | Assumes campaign bodies repeat |
| F8 | RecentSends records are pointer-heavy, which adds GC scanning (5.7% mark + 6.4% scanObject overall) | O + I | medium | `messages.go:14`, pprof, compose comment | The share of GC due to RecentSends is not isolated |
| F9 | Hardening: no PIE/RELRO (normal for static Go) | O | high | ev_f48b7c9f… | Security only |
| F10 | Jasmin: queue per connector on a RabbitMQ topic exchange; prefetch 1 means one message in flight per connector | O + I | high | `clients.py:244-257`, `listeners.py:236` | Twisted smpp window not traced |
| F11 | Jasmin: per-error retry table, requeue with delay, max age, expiration header | O | high | `configs.py:51-63`, `listeners.py:92-216` | none |
| F12 | Jasmin: DLR correlation in Redis with 24 h TTL; does not scale to 10⁹/day on 8 GB | O + I | high | `dlr.py:250-257` | Memory per key estimated, not measured |
| F13 | Jasmin REST batch is a façade that fans out to per-message HTTP calls through Celery | O | high | `rest/api.py:188-256`, `tasks.py:29` | none |
| F14 | Jasmin wheel 0.10.6: 175/176 members verified, pure Python, ships `tests` as top-level; 0.11.1 is sdist only | O | high | ev_a491b5b4… | Wheel is 3 years older than the sdist that was read |
| F15 | Infobip: one request carries messages[] × destinations[], with bulkId, speed limit, time window and India DLT | O | high | ev_b9dd6d92…; `sms.ts`, validator | REA request family is empty (axios); facts come from source |
| F16 | Twilio: one To per request; bulk through Notify ToBinding; content/address retention flags; daily exports; 429 backoff | O | high | ev_aa054a48…; `message.js:315-374`, `RequestClient.js:56-102` | Notify's product status [U] |
| F17 | Relay: POST /v1/messages takes one message; webhooks send one event per POST | O | high | `internal/gen/api` routes, `webhook.go:80` | openapi symlink is dangling, so the spec was not read |
| F18 | rusmpp is young (0.4.0, about 24k downloads), pure codec plus tokio client with no window or throttle; Rust rewrite not justified on this evidence | O + I | medium | crates.io API, crate sources | No benchmark run |
| F19 | Kannel/ksmppd source not inspected | U | — | clone and download failed (network) | Needs network access to GitHub or kannel.org |

### Status of each question

| Question | Status |
|---|---|
| Our binary: Go version, build settings, dependencies, size | **answered** |
| PGO build and size | **answered** (runtime gain unmeasured) |
| Jasmin architecture | **answered**: SMPP client queues, RabbitMQ, Redis DLR, throttling, retry, REST batch |
| Jasmin routing | **partially answered**: router/filters exist (`routing/router.py`, `Routes.py`, `Filters.py`), but were not traced |
| Competitor bulk API design | **answered** (Infobip, Twilio) |
| rusmpp maturity | **answered** |
| Kannel/ksmppd | **unresolved** (network blocked) |
