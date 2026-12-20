# Relay multi-server runbook

How Relay goes from one server to several. Everything here is present now and **off**: with no
multinode settings, the binary runs exactly as the single node always has (`BUS_DRIVER=local`,
`NODE_ROLE=all`, no shadow publish, no bind leases).

What you can do today, and what still needs code:

| Stage | What | Status |
|---|---|---|
| 1 | 3-broker Kafka 4.x KRaft cluster, topics created | **Ready** (`kafka/`) |
| 2 | Shadow-publish settled outcomes from the existing node, verify against ClickHouse | **Ready** (`relay-node/compose.bus.yml`, `BUS_SHADOW_PUBLISH`) |
| 3 | Postgres streaming replica, ClickHouse 2 replicas + 3 Keepers | **Ready as templates** (`postgres/`, `clickhouse/`); ClickHouse needs a schema change first, see stage 3b |
| 4 | Split the process (api / edge / worker), several app nodes behind nginx | **Not built.** The binary refuses `NODE_ROLE` other than `all` and `BIND_LEASE_MODE=table` until it is. Config, overlays and nginx upstream are ready |

Design and evidence: `documentation/architecture-study/ARCHITECTURE-PLAN.md`,
`technology-comparison.md` §3 and §9, `architecture-research.md` §1, §3, §5.

## Files

| Path | What |
|---|---|
| `kafka/compose.yml` | Kafka 4.3.x, 3 nodes, combined broker+controller (KRaft), one profile per host, `rehearsal` profile for one box |
| `kafka/kafka.env.example` | Cluster id, private host addresses, racks, heap |
| `kafka/create-topics.sh` | Idempotent topic creation + config enforcement; `DRY_RUN=1` prints the commands |
| `kafka/jmx/kafka-metrics.yml` | Prometheus JMX exporter rules for the alerts below |
| `relay-node/compose.bus.yml` | Overlay on `deploy/docker-compose.yml`: Kafka settings for a Relay node |
| `relay-node/compose.app-only.yml` | Overlay for app nodes 2..n (no local datastores). Stage 4 only |
| `relay-node/node.env.example` | Per-node values for the two overlays |
| `postgres/primary-setup.sql`, `compose.primary.yml` | Replication settings, `replicator` role, slot; primary on the private address |
| `postgres/compose.replica.yml`, `replica-entrypoint.sh`, `replica.env.example` | Streaming replica on a second host |
| `clickhouse/compose.yml`, `keeper.xml`, `cluster.xml`, `clickhouse.env.example` | 2 server replicas + 3 Keepers |
| `nginx/relay-api-upstream.conf` | Upstream block for several API nodes |
| `db/migrations/00099_bind_leases.sql` | Bind ownership lease table (unused until stage 4) |

## Configuration reference (Relay process)

| Variable | Default | Meaning |
|---|---|---|
| `BUS_DRIVER` | `local` | `local` (in process; nothing published) or `kafka`. Anything else stops the process |
| `BUS_SHADOW_PUBLISH` | `false` | Copy settled outcomes to `<prefix>messages.settled`. Needs `kafka`; with `local` it is switched off with a boot warning |
| `BUS_SHADOW_BUFFER` | `100000` | Records waiting for Kafka before the shadow drops (never blocks settlement) |
| `NODE_ID` | hostname | `[A-Za-z0-9._-]{1,64}`; names the node in leases and Kafka ids |
| `NODE_ROLE` | `all` | `all` today. `api`, `edge`, `worker` are reserved and **stop the process** until the split ships |
| `KAFKA_BROKERS` | — | `host:port,...`. Required with `BUS_DRIVER=kafka` (missing = process stops) |
| `KAFKA_CLIENT_ID` | `relay-<NODE_ID>` | |
| `KAFKA_TOPIC_PREFIX` | `relay.` | Lets staging and production share a cluster |
| `KAFKA_TRANSACTIONAL_ID` | empty | Set (unique per node, e.g. `relay-<NODE_ID>`) to make each publish a transaction |
| `KAFKA_TLS`, `KAFKA_TLS_CA_FILE`, `KAFKA_TLS_CERT_FILE`, `KAFKA_TLS_KEY_FILE`, `KAFKA_TLS_SERVER_NAME` | off | TLS; cert and key go together; files without `KAFKA_TLS=true` stop the process |
| `KAFKA_SASL_MECHANISM`, `KAFKA_SASL_USERNAME`, `KAFKA_SASL_PASSWORD` | none | `plain` (only with TLS — otherwise the process stops), `scram-sha-256`, `scram-sha-512` |
| `KAFKA_PARTITIONS`, `KAFKA_REPLICATION_FACTOR`, `KAFKA_MIN_INSYNC_REPLICAS` | 24, 3, 2 | min ISR must be 1..RF; RF < 3 or min ISR < 2 warns at boot |
| `KAFKA_CREATE_TOPICS` | `false` | Create missing topics at boot. Development clusters only |
| `BIND_LEASE_MODE` | `off` | `table` is refused until the bind loop enforces it |
| `BIND_LEASE_TTL`, `BIND_LEASE_RENEW` | 15s, 5s | TTL must be ≥ 2 × renew |

At boot with `BUS_DRIVER=kafka` the process pings the cluster and lists missing topics. Both are
warnings: nothing reads from the bus yet, so Kafka being down must not stop sending.

## Topics

Created by `kafka/create-topics.sh` (the same list as `internal/bus` `Catalogue`; a test keeps them equal).

| Topic (`relay.` +) | Key (order kept per key) | Cleanup | Retention | Future producer → consumer |
|---|---|---|---|---|
| `sends.accepted` | tenant id | delete | 72 h | API / campaign pages → edge |
| `sends.submitted` | connection (bind) id | delete | 72 h | edge → settlement, ClickHouse |
| `receipts.raw` | carrier + operator ref | delete | 72 h | any node receiving a DLR → settlement |
| `messages.settled` | tenant id | delete | 7 d | settlement → webhooks, analytics (**shadow publish today**) |
| `webhooks.out` | webhook endpoint id | delete | 72 h | settlement → webhook workers |
| `binds.state` | connection id | compact | latest | edge → dashboards, takeover |
| `nodes.config` | flag name | compact | latest | operators → every node |
| `<each delete topic>.dlq` | as source | delete | 14 d | consumers park poison records here |

Every record carries headers `relay-id` (idempotency id: consumers dedupe on it) and `relay-type`
(schema, e.g. `message.settled.v1`). `message.settled.v1` holds tenant, message, campaign, channel,
country, status, error code, segments, cost, carrier and times — **no recipient number and no text**
(DPDP data minimisation: the stream does not need them).

## Sizing

The bus volume is records × bytes × replication × retention. It is a rolling window, deleted after
retention; it does not add to the long-term message store, whose megabytes-per-day target is met by
the outcome store, not by Kafka.

Working numbers (JSON payloads today; protobuf, planned, is ~4× smaller):

| | 100 crore/day | 400 crore/day |
|---|---|---|
| Average / 10:00–21:00 peak messages/s | 11.6k / 25k | 46k / 101k |
| Shadow stage only (1 record per message, ~400 B raw, ~80 B zstd) | ~80 GB/day compressed, ×3 RF = 240 GB/day cluster; 7 d = ~1.7 TB cluster | ×4 |
| Full pipeline (≈5 records per message) at 72 h, RF 3, 3 brokers | ~3.6 TB per broker (JSON), ~1.4 TB (protobuf) | ×4: add brokers or cut retention to 24 h |
| Peak write into the cluster (5 records, compressed, before RF) | ~10 MB/s | ~40 MB/s |

Throughput is never the limit at these rates (Kafka is benchmarked at hundreds of MB/s per broker);
**retention decides disk**. Recommended per broker at 100 crore: 4–8 vCPU, 16 GB RAM (heap 2–4 GB,
rest page cache), 2–4 TB local NVMe, 1 Gbit+ private network. During stage 2, cut
`messages.settled` to 24 h if disk is tight:

```bash
docker exec relay-kafka-1 /opt/kafka/bin/kafka-configs.sh --bootstrap-server $KAFKA_1_HOST:9092 \
  --alter --entity-type topics --entity-name relay.messages.settled --add-config retention.ms=86400000
```

Move to dedicated controllers (three small hosts with `process.roles=controller`) beyond ~5 brokers.

## Stage 0 — prerequisites

1. Three hosts for Kafka (can be shared with the app/datastore hosts at 100 crore, separate at 400),
   ideally in three failure domains (`KAFKA_n_RACK`). Docker + compose v2.24+ (`!reset` in overlays).
2. A **private network** between every host (provider VPC or WireGuard). Kafka, Keeper, ClickHouse
   interserver and Postgres replication ports listen on private addresses only.
3. Firewall on each host (example: ufw, private subnet `10.10.0.0/24`):
   ```bash
   ufw allow from 10.10.0.0/24 to any port 9092:9293 proto tcp   # Kafka brokers/controllers
   ufw allow from 10.10.0.0/24 to any port 9101:9103 proto tcp   # JMX (monitoring host only, ideally)
   ufw allow from 10.10.0.0/24 to any port 15432 proto tcp       # Postgres replication
   ufw allow from 10.10.0.0/24 to any port 9000,9009,9181,9234 proto tcp  # ClickHouse + Keeper
   ```
4. NTP (chrony) on every host. Leases use the database clock, but logs and Kafka timestamps should agree.
5. Copy `deploy/multinode/` next to the compose project on each host (`/opt/relay-test/multinode`).

## Stage 1 — Kafka cluster

On each Kafka host:

```bash
cd /opt/relay-test/multinode/kafka
cp kafka.env.example kafka.env && chmod 600 kafka.env
# once, on ONE host, then copy the same value into all three kafka.env files:
docker run --rm apache/kafka:4.3.2 /opt/kafka/bin/kafka-storage.sh random-uuid
$EDITOR kafka.env                         # KAFKA_CLUSTER_ID, KAFKA_1/2/3_HOST, racks
docker compose --env-file kafka.env --profile kafka-1 up -d    # kafka-2 / kafka-3 on the others
```

Verify the quorum and brokers:

```bash
docker exec relay-kafka-1 /opt/kafka/bin/kafka-metadata-quorum.sh \
  --bootstrap-server $KAFKA_1_HOST:9092 describe --status      # LeaderId set, 3 voters, lag 0
docker exec relay-kafka-1 /opt/kafka/bin/kafka-broker-api-versions.sh \
  --bootstrap-server $KAFKA_1_HOST:9092 | grep -c 'id:'        # 3
```

Create the topics (idempotent; rerun any time):

```bash
docker exec -i relay-kafka-1 env BOOTSTRAP=$KAFKA_1_HOST:9092 sh -s < create-topics.sh
docker exec relay-kafka-1 /opt/kafka/bin/kafka-topics.sh --bootstrap-server $KAFKA_1_HOST:9092 \
  --describe --topic relay.messages.settled        # 24 partitions, RF 3, Isr has 3, min.insync=2
```

Rollback: `docker compose --profile kafka-N down` on each host. Nothing in Relay depends on it yet.

## Stage 2 — shadow publish from the existing node

The single production node keeps doing everything exactly as before, and also copies every settled
outcome to Kafka. The copy is fire-and-forget: a full buffer or a failing cluster drops copies and
counts them; settlement never waits.

```bash
cd /opt/relay-test
cp multinode/relay-node/node.env.example multinode/relay-node/node.env && chmod 600 multinode/relay-node/node.env
$EDITOR multinode/relay-node/node.env    # NODE_ID=relay-1, KAFKA_BROKERS, BUS_SHADOW_PUBLISH=true
docker compose -f docker-compose.yml -f multinode/relay-node/compose.bus.yml \
  --env-file .env --env-file multinode/relay-node/node.env up -d api
```

The deploy workflow restarts `api` with the base file only, which turns the bus off again. While stage 2
runs, either deploy by hand with the overlay or put the same variables in `/opt/relay-test/api.env`
(they are read from the environment either way) and skip the overlay.

Boot log must show `bus: kafka` and `bus: SHADOW PUBLISH is on`, and no `kafka topics missing`.

Verify (run for at least two weeks of normal traffic, including a promotional peak):

1. Relay's counters, logged every minute: `published` grows, `dropped` and `failed` stay 0.
   ```bash
   docker logs relay-test-api 2>&1 | grep '"msg":"bus shadow"' | tail -3
   ```
2. Records arrive with the right shape:
   ```bash
   docker exec relay-kafka-1 /opt/kafka/bin/kafka-console-consumer.sh --bootstrap-server $KAFKA_1_HOST:9092 \
     --topic relay.messages.settled --from-beginning --max-messages 3 \
     --property print.key=true --property print.headers=true
   ```
3. Counts agree with ClickHouse over a closed hour (both count each final transition once; expect
   equality, allow a handful at the hour edges):
   ```bash
   # Kafka: records in the hour (start/end offsets by timestamp, ms)
   for t in 1797760800000 1797764400000; do   # 2026-12-20 10:00 and 11:00 UTC
     docker exec relay-kafka-1 /opt/kafka/bin/kafka-get-offsets.sh --bootstrap-server $KAFKA_1_HOST:9092 \
       --topic relay.messages.settled --time $t | awk -F: '{s+=$3} END {print s}'
   done    # difference = records published in the hour
   # ClickHouse: final transitions in the same hour
   docker exec relay-test-clickhouse clickhouse-client -q "
     SELECT count() FROM sms.message_events
     WHERE to_state IN ('delivered','undelivered','expired')
       AND occurred_at >= '2026-12-20 10:00:00' AND occurred_at < '2026-12-20 11:00:00'"   # ClickHouse server time zone: UTC
   ```
4. Failure drill (below, "Kafka loses a broker" and "Kafka unavailable"): sending latency and
   throughput unchanged while the cluster is degraded.

Rollback: `BUS_SHADOW_PUBLISH=false` (or `BUS_DRIVER=local`) and restart `api`. Nothing reads the
copies, so turning it off loses nothing.

## Stage 3a — Postgres streaming replica

1. On the primary host: generate the password, apply settings, restart.
   ```bash
   REPLICATOR_PASSWORD=$(openssl rand -hex 24); echo "$REPLICATOR_PASSWORD"   # keep for replica.env
   docker exec -i relay-test-postgres psql -U postgres -v ON_ERROR_STOP=1 \
     -v replicator_password="$REPLICATOR_PASSWORD" < multinode/postgres/primary-setup.sql
   ```
2. Allow the replica in `pg_hba.conf` (inside the data volume) and reload:
   ```bash
   docker exec relay-test-postgres sh -c \
     "echo 'host replication replicator 10.10.0.22/32 scram-sha-256' >> \$PGDATA/pg_hba.conf"
   ```
3. Publish the primary on its private address and restart it (a short maintenance window: the API
   retries Postgres at boot, and sends in flight are in the send journal):
   ```bash
   PRIMARY_PRIVATE_IP=10.10.0.21 docker compose -f docker-compose.yml \
     -f multinode/postgres/compose.primary.yml up -d postgres
   ```
4. On the replica host: `cp replica.env.example replica.env`, fill it, then
   `docker compose -f compose.replica.yml --env-file replica.env up -d`.
5. Check on the primary: `SELECT application_name, state, sync_state, replay_lag FROM pg_stat_replication;`
   → `streaming`, lag in milliseconds.
6. Optional, once lag is steadily low **and** a second standby exists: synchronous commit for the
   ledger (`synchronous_standby_names` in `primary-setup.sql`). With a single standby, a standby
   outage blocks every commit.
7. Backups: pgBackRest with WAL archiving to object storage (`archive_command` template in
   `primary-setup.sql`); restore drill monthly.

Promotion (manual failover): stop the API, `docker exec relay-pg-replica su-exec postgres pg_ctl promote -D /var/lib/postgresql/data`,
point `DATABASE_URL`/`DATABASE_ADMIN_URL` at it, start the API. Rebuild the old primary as a replica
(empty its volume; the entrypoint clones). Patroni + etcd ×3 automates this later.

## Stage 3b — ClickHouse replication

**Schema work first** (not in this change):
- `message_refs` is `EmbeddedRocksDB`: local to one server and **not replicated**. Settlement finds
  every receipt's message through it, so a replica would answer "unknown ref". Move it to a
  replicated engine (`ReplicatedReplacingMergeTree` keyed by `key`, or `KeeperMap` for the hot window)
  and re-measure the 7,600 lookups/s it was chosen for.
- Every other table becomes `Replicated*MergeTree`. On ClickHouse 24.8 with Atomic databases the
  documented path is the `convert_to_replicated` flag: create an empty file named
  `convert_to_replicated` in the table's `flags/` directory and restart the server; it attaches as
  `Replicated` with `default_replica_path`/`default_replica_name` from `cluster.xml`. Verify on a
  copy first; the alternative is `CREATE TABLE … ENGINE = Replicated…` + `INSERT SELECT` per partition.
- New migrations (`db/clickhouse/*.sql`) must then be applied on every replica (or use a
  `Replicated` database engine so DDL replicates).

Then: Keepers on three hosts (`--profile ch-1/ch-2/ch-3`), server 2 on host 2, convert host 1's
tables, and check `SELECT * FROM system.replicas` (`is_readonly = 0`, `absolute_delay` small) on
both. `insert_deduplication_token` (planned, storage branch) makes retried inserts safe across
replicas.

## Stage 4 — several app nodes (NOT BUILT)

What must exist before any second node runs Relay against the same data:

1. **Bind lease enforcement.** The SMPP router acquires `bind_leases` (store `AcquireBindLease`)
   before dialling a connection, renews every `BIND_LEASE_RENEW`, unbinds on `ErrLeaseLost` or if
   expiry would pass before the next renewal, and stamps the epoch on its journal entries. Then
   `BIND_LEASE_MODE=table` is accepted.
2. **Edge split.** `NODE_ROLE=edge` runs binds + RCS adapters, consuming `sends.accepted` and
   producing `sends.submitted` / `receipts.raw`; keeps the per-bind fsync'd journal (an operator never
   dedups `submit_sm`; offsets commit only after the response is journaled).
3. **Outbox.** Money hold and "accepted" event in one Postgres transaction, relayed to
   `sends.accepted` — the API answers once the outbox row commits.
4. **Workers.** Settlement consuming `receipts.raw` (dedupe by carrier+ref), webhook workers consuming
   `webhooks.out` (per-endpoint limits, DLQ), campaign runner and reconciler as single-owner workers
   (lease or partition ownership).
5. `message_refs` replicated (stage 3b).

Then the switch, one role at a time, each with a canary: edge on one bind (`binds.state` shows the
owner), then workers, then API nodes behind `nginx/relay-api-upstream.conf`, using
`relay-node/compose.app-only.yml` with `APP_NODE_ROLE=api|edge|worker`.

## Security (SASL_SSL)

PLAINTEXT on a private network is the starting point. For encryption and authentication:

1. Internal CA; one keystore per broker (CN/SAN = its private address), truststore with the CA.
2. Listener map `BROKER:SASL_SSL,CONTROLLER:SSL` (controllers on mTLS), `KAFKA_SASL_ENABLED_MECHANISMS=SCRAM-SHA-512`,
   `KAFKA_SASL_MECHANISM_INTER_BROKER_PROTOCOL=SCRAM-SHA-512`, keystore/truststore env vars of the
   `apache/kafka` image, and a JAAS entry for the inter-broker user.
3. SCRAM users: at format time `kafka-storage.sh format … --add-scram 'SCRAM-SHA-512=[name=admin,password=…]'`,
   later `kafka-configs.sh --alter --entity-type users --entity-name relay-1 --add-config 'SCRAM-SHA-512=[password=…]'`.
4. ACLs: each `relay-<node>` may write/read `relay.*` and its consumer groups; deny the rest.
5. Relay: `KAFKA_TLS=true`, `KAFKA_TLS_CA_FILE`, `KAFKA_SASL_MECHANISM=scram-sha-512`, user/password
   (the config refuses `plain` without TLS). `create-topics.sh` takes `COMMAND_CONFIG=client.properties`.

Rehearse on the `rehearsal` profile before production.

## Monitoring

- **Kafka** (JMX exporter: download `jmx_prometheus_javaagent-<version>.jar` into `kafka/jmx/`, verify
  its checksum, set `KAFKA_OPTS` as in `kafka.env.example`, scrape `:7071/7072/7073`). Alerts:
  - `UnderMinIsrPartitionCount > 0` — acks=all writes are failing: **page**.
  - `OfflinePartitionsCount > 0`, `ActiveControllerCount` summed ≠ 1: **page**.
  - `UnderReplicatedPartitions > 0` for 5 min; ISR shrinks rising; disk > 70%.
  - Produce p99 > 100 ms sustained.
- **Consumer lag** (once anything consumes):
  `kafka-consumer-groups.sh --bootstrap-server … --describe --all-groups`.
- **Relay**: `bus shadow` log line (`dropped`, `failed` must stay 0); `kafka unreachable` / `kafka topics missing` at boot.
- **Postgres**: `pg_stat_replication.replay_lag`, slot retained WAL (`pg_replication_slots`).
- **ClickHouse**: `system.replicas` (`is_readonly`, `absolute_delay`, `queue_size`), Keeper `mntr`
  (`echo mntr | nc <host> 9181`).

## Failure drills

Run each on the rehearsal cluster first, then in production during low traffic, with stage 2 on.

| Drill | Do | Expect |
|---|---|---|
| Kafka loses a broker | `docker stop relay-kafka-2` | Leaders move in seconds; `UnderReplicatedPartitions` > 0; shadow `failed` stays 0 (2 of 3 in sync ≥ min ISR); start it again → ISR back to 3 |
| Kafka unavailable | stop two brokers | Publishes fail (`NOT_ENOUGH_REPLICAS`); shadow `failed`/`dropped` grow; **API send latency and settlement unchanged**; restart → `failed` stops growing |
| Controller loss | stop the active controller (`kafka-metadata-quorum … describe --status` names it) | New leader elected in seconds; no client impact |
| Broker disk full | fill a rehearsal broker's volume | That broker stops; partitions under-replicated; fix disk, restart |
| Relay restart with shadow on | `docker restart relay-test-api` | Shutdown flushes the shadow (log has no `closed with records unpublished`), boot reconnects |
| Postgres replica lost | stop the replica | Primary unaffected (async); slot retains WAL up to `max_slot_wal_keep_size` |
| Postgres primary lost | stop the primary | Manual promotion as above; RPO = replay lag at the time (async) |
| Keeper loses one | stop `relay-keeper-3` | Replication continues (2 of 3) |
| Keeper loses two | stop two | Replicated tables read-only; inserts fail; restore quorum |

## Rollback summary

| Stage | Rollback | Data at risk |
|---|---|---|
| 1 | `docker compose down` on Kafka hosts | none (nothing reads it) |
| 2 | `BUS_SHADOW_PUBLISH=false` or `BUS_DRIVER=local`, restart api | none |
| 3a | Point nothing at the replica; drop the slot (`SELECT pg_drop_replication_slot('relay_replica_1')`) so WAL is not retained | none |
| 3b | Keep the original single server; replicated copies can be dropped | none if conversion was verified on a copy |
| 4 | Per role, return traffic to the `all` node (nginx `down`, stop edge, release leases) | designed per step when built |
