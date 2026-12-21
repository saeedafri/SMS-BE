# Multi-server and Kafka: pre-built, off by default

20 Dec 2026. Branch `feat/multinode-kafka` (worktree `.worktrees/multinode`, based on
`integration/hardening` at `c514574`). Commits `557d05c` (code) and `78a0a6c` (deploy). **Merged into `main`** (`06fcf0e`) and live in `b597a22`, switched **off** in production (no Kafka container, `BUS_DRIVER` unset → `local`; checked 21 Dec 2026).

## 1. What exists now

**Single-node behaviour is unchanged.** With no new settings the process runs `BUS_DRIVER=local`,
`NODE_ROLE=all`, no shadow publish and no bind leases, and nothing new is opened at boot.

| Piece | Where | What it does |
|---|---|---|
| Bus port | `internal/bus/bus.go` | `Publish(ctx, records...)`, `Consume(ctx, opts, handler)`. Contract: durable on return, order per key, at-least-once, commit only after the handler succeeds, idempotency id on every record, retry + dead-letter policy shared by all adapters |
| Local adapter | `internal/bus/local.go` | In-memory partitioned log with consumer groups and committed offsets. The default; nothing publishes to it on a single node |
| Kafka adapter | `internal/bus/kafka.go` | franz-go v1.22.4: idempotent producer, `acks=all`, zstd, optional transactions (`KAFKA_TRANSACTIONAL_ID`), consumer groups with manual commit after processing, `read_committed`, rebalances blocked while a poll is handled, dead-letter topics, topic create/check |
| Security | `internal/bus/kafka_security.go` | TLS (CA, mTLS, server name), SASL PLAIN / SCRAM-SHA-256 / SCRAM-SHA-512 |
| Conformance suite | `internal/bus/bustest` | 10 cases every adapter must pass (below) |
| Shadow publisher | `internal/bus/shadow.go` + `cmd/control-api/multinode.go` | Copies each settled outcome to `relay.messages.settled` (`message.settled.v1`, no phone number or text). `Offer` never blocks: full buffer or failing cluster = dropped and counted, settlement never waits. Counters logged each minute |
| Hook | `api.Server.ShadowSettled`, called at the top of `MessageSettled` | nil unless `BUS_SHADOW_PUBLISH=true` and `BUS_DRIVER=kafka`. The send path is not rewired |
| Config | `internal/platform/config/multinode.go` | `BUS_*`, `NODE_ID`, `NODE_ROLE`, `KAFKA_*`, `BIND_LEASE_*` (full list in the runbook) |
| Bind leases | `db/migrations/00103_bind_leases.sql` (renumbered from 00099), `internal/store/bind_lease.go` | Lease table with owner, expiry (database clock) and epoch fencing token; acquire / renew / release. Not called by the bind loop yet |
| Deploy | `deploy/multinode/` | Kafka 4.3.2 KRaft ×3 compose, `create-topics.sh`, Relay node overlays, Postgres replica, ClickHouse 2 replicas + 3 Keepers, nginx upstream, `RUNBOOK.md` |

Validation (unsafe or unknown settings stop the process; optional ones degrade with a warning):
- Stop: unknown `BUS_DRIVER` / `NODE_ROLE` / `BIND_LEASE_MODE` / SASL mechanism; `kafka` without
  `KAFKA_BROKERS`; a broker that is not `host:port`; min ISR outside 1..RF; SASL PLAIN without TLS;
  cert without key; TLS files with TLS off; credentials without a mechanism; lease TTL < 2 × renew;
  unreadable CA or certificate at boot.
- Stop on purpose until built: `NODE_ROLE=api|edge|worker`, `BIND_LEASE_MODE=table`. Accepting them
  now would let a second node run the whole binary: two binds on one operator account and campaigns
  sent twice.
- Warn: shadow publish without Kafka (turned off), brokers set with the local driver, RF < 3 or
  min ISR < 2, Kafka without TLS/SASL, Kafka unreachable or topics missing at boot.

## 2. Tests (no containers started; Kafka is `kfake`, franz-go's in-memory cluster)

`go build ./... && go vet ./... && go test ./... -count=1` passes on the branch (also `-race` for the
new packages, and the bus package 5 times in a row).

- Conformance, passed by local, Kafka, and Kafka with transactions: every field round-trips; order
  per key across 1,000 interleaved records; at-least-once with a dedup consumer (a failed batch is
  redelivered, each effect applied once); restart resumes from the committed offset; uncommitted
  records are redelivered; groups are independent; a poison record goes to the dead-letter topic while
  the rest are handled; running out of attempts stops without committing; invalid calls refused;
  closed bus refuses.
- Kafka only: produce answered `REQUEST_TIMED_OUT` after the append (3 times) → exactly 200 of 200
  records stored (the same fault without idempotence stored 800, so the test has teeth); a failed
  transaction is invisible to `read_committed` readers and the producer keeps working; a failed offset
  commit is not fatal; topic creation is idempotent and missing topics are listed; SCRAM accepts the
  right password and refuses a wrong one.
- Shadow: publishes what it is offered, never blocks against a stuck bus (10,000 offers < 1 s),
  counts failures; end to end from the server hook to a Kafka topic.
- Config: defaults equal the single node; full Kafka config parsed; 25 refusal cases; 4 warning cases.
- `create-topics.sh` equals the Go catalogue (names, cleanup, retention, DLQs), and its dry run
  creates every topic with RF 3 and min ISR 2.
- Compose files checked with `docker compose config` (parse only): Kafka (all profiles), both node
  overlays on the base file, Postgres replica, ClickHouse (3 profiles). XML checked with `xmllint`.
- **Not run here:** `TestBindLeaseHasOneOwnerAndFencesTheOldOne` needs the test database
  (`make test` on the server). Migration 00103 (was 00099) is applied with the normal deploy: an empty, unused table.

## 3. How to switch it on

Stage 1 and 2 are usable today; follow `deploy/multinode/RUNBOOK.md` for the checks between steps.

```bash
# Stage 1, on each of the 3 Kafka hosts (private network, firewall first)
cd /opt/relay-test/multinode/kafka && cp kafka.env.example kafka.env && chmod 600 kafka.env
docker run --rm apache/kafka:4.3.2 /opt/kafka/bin/kafka-storage.sh random-uuid   # once; same id on all hosts
$EDITOR kafka.env
docker compose --env-file kafka.env --profile kafka-1 up -d      # kafka-2 / kafka-3 on the others
docker exec -i relay-kafka-1 env BOOTSTRAP=$KAFKA_1_HOST:9092 sh -s < create-topics.sh

# Stage 2, on the existing Relay server: shadow publish
cd /opt/relay-test
cp multinode/relay-node/node.env.example multinode/relay-node/node.env && chmod 600 multinode/relay-node/node.env
$EDITOR multinode/relay-node/node.env      # NODE_ID=relay-1, KAFKA_BROKERS=..., BUS_SHADOW_PUBLISH=true
docker compose -f docker-compose.yml -f multinode/relay-node/compose.bus.yml \
  --env-file .env --env-file multinode/relay-node/node.env up -d api
docker logs relay-test-api 2>&1 | grep -E '"bus: kafka"|SHADOW PUBLISH|"bus shadow"'

# Rollback of stage 2: BUS_SHADOW_PUBLISH=false (or BUS_DRIVER=local) and restart api.
```

Equivalent without the overlay: put the same variables in `/opt/relay-test/api.env`. The deploy
workflow restarts `api` from the base compose file, so with the overlay approach every deploy turns
the bus off until it is re-applied.

Stage 3 (Postgres replica, ClickHouse replication) is independent of Kafka; templates and steps are in
the runbook. The migration (00103, was 00099) runs with the normal deploy (goose) and is harmless: an empty table.

## 4. Still needed before a production cutover to several app nodes

1. **Bind lease enforcement** in the SMPP router: acquire before dialling, renew, unbind on loss,
   stamp the epoch on journal entries; then accept `BIND_LEASE_MODE=table`.
2. **Edge split** (`NODE_ROLE=edge`): binds and RCS adapters consume `sends.accepted`, produce
   `sends.submitted` and `receipts.raw`; the per-bind fsync'd journal stays (operators never dedupe
   `submit_sm`; commit offsets only after the response is journaled).
3. **Transactional outbox**: money hold + accepted event in one Postgres transaction, relayed to Kafka.
4. **Workers as consumers**: settlement from `receipts.raw` (dedupe by carrier + ref), webhook
   delivery from `webhooks.out` (per-endpoint limits, DLQ), campaign runner and reconciler with a single
   owner each.
5. **`message_refs` replicated**: it is `EmbeddedRocksDB`, local to one ClickHouse server, so a second
   replica cannot settle receipts. Move to a replicated engine (or KeeperMap) and re-measure.
6. Then accept `NODE_ROLE=api|edge|worker`, use `relay-node/compose.app-only.yml` and
   `nginx/relay-api-upstream.conf`.
7. Later: protobuf payloads with a schema registry (≈4× less broker disk than JSON), SASL_SSL
   (runbook "Security"), Prometheus scraping of the JMX exporter.

## 5. Sizing in one line

Kafka disk = messages/day × records per message × compressed bytes × RF × retention days. Shadow stage
at 100 crore/day ≈ 240 GB/day across the cluster (7 days ≈ 1.7 TB, or 24 h retention ≈ 240 GB); full
pipeline ≈ 1.4–3.6 TB per broker at 72 h. It is a rolling window, deleted after retention, and does not
change the megabytes-per-day target of the outcome store. Throughput is not the constraint
(~10 MB/s compressed at the 100-crore peak).

## 6. Notes for whoever merges

- `go.mod`: adds `github.com/twmb/franz-go v1.22.4`, `pkg/kmsg v1.15.2`, `pkg/kfake` (tests only, pseudo
  version); bumps `klauspost/compress` 1.20.2 → 1.20.5 and `pierrec/lz4` 4.1.27 → 4.1.34 (indirect).
- Migration number **00099** may collide with other branches (storage, perf) that add migrations;
  renumber on merge if so.
- `internal/api/server.go` and `webhook_emit.go` gain only the `ShadowSettled` field and its nil-checked call.
