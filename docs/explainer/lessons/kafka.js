/* ---------------------------------------------------------------- Kafka and more than one server

   Written from documentation/throughput-study/architecture-and-tests.md §1.6 and §3 (against
   b597a22, the commit production runs on 21 Dec 2026), documentation/hardening-2026-12-20/
   multinode-kafka.md (its migration 00099 is db/migrations/00103_bind_leases.sql, and its "not
   pushed" is out of date: the branch is merged), deploy/multinode/RUNBOOK.md and the code it cites.

   Kafka is built and merged, and OFF in production. This lesson keeps those two facts apart.

   back      node 2 (not built) [0.5,0.5] ─ ─ broker 1 [8,0.5] ── topic lane messages.settled
   middle    control-api [0.5,4] → Shadow [4.5,4] → broker 2 [8,4] ─ ─ consumers (not built) [12,4]
   front     operator SMSC [0.5,8.5]   bind_leases [4.5,9]   broker 3 [8,7.5] ── lane sends.accepted
   corner    Hostinger server [12,11.5]: production, where none of the orange part runs
*/
RELAY.lesson({
  id: 'kafka-and-nodes', chapter: 'scale', order: 0.3,
  title: 'Kafka and more than one server: what is built, what is on',
  minutes: 11, level: 'Intermediate',
  summary: 'Kafka from the basics, then Relay’s side of it: a bus port with a local and a Kafka adapter, a topic catalogue and a shadow publisher are built and merged. Kafka is off in production, nothing reads from it, and Relay still runs as one process on one server.',
  learn: [
    { text: 'What Kafka is: topics, partitions, keys, replicas and consumer groups', at: 0 },
    { text: 'Relay’s bus port and its two adapters, local and Kafka', at: 2 },
    { text: 'The one thing Kafka is used for: a shadow copy of settled messages', at: 5 },
    { text: 'Why Kafka is off in production, and what the test twin measured with it on', at: 7 },
    { text: 'What several servers would really need, beyond switching Kafka on', at: 11 },
  ],
  stats: [
    { id: 'built', label: 'Built', icon: 'check' },
    { id: 'prod', label: 'In production', icon: 'server' },
    { id: 'carries', label: 'Carries', icon: 'layers' },
  ],

  scene: {
    label: 'Relay’s Kafka bus: what is built, what is on',
    nodes: [
      { id: 'api', kind: 'block', at: [0.5, 4], tone: 'blue', icon: 'cpu', label: 'control-api', sub: 'one process', size: 2.2, height: 1.3 },
      { id: 'shadow', kind: 'block', at: [4.5, 4], tone: 'blue', icon: 'send', label: 'Shadow', sub: 'copies', size: 1.6, height: 0.9 },
      { id: 'k1', kind: 'block', at: [8, 0.5], tone: 'orange', icon: 'layers', label: 'Broker 1', size: 1.6, height: 1 },
      { id: 'k2', kind: 'block', at: [8, 4], tone: 'orange', icon: 'layers', label: 'Broker 2', size: 1.6, height: 1 },
      { id: 'k3', kind: 'block', at: [8, 7.5], tone: 'orange', icon: 'layers', label: 'Broker 3', size: 1.6, height: 1 },
      { id: 'consumers', kind: 'block', at: [12, 4], tone: 'slate', icon: 'inbox', label: 'Consumers', sub: 'not built', size: 1.6, height: 0.9 },
      { id: 'node2', kind: 'block', at: [0.5, 0.5], tone: 'slate', icon: 'server', label: 'Node 2', sub: 'not built', size: 1.6, height: 0.9 },
      { id: 'leases', kind: 'db', at: [4.5, 9], tone: 'violet', icon: 'lock', label: 'bind_leases', sub: 'unused' },
      { id: 'smsc', kind: 'tower', at: [0.5, 8.5], tone: 'orange', icon: 'antenna', label: 'Operator\nSMSC', sub: 'SMPP binds' },
      { id: 'prod', kind: 'block', at: [12, 11.5], tone: 'green', icon: 'server', label: 'Hostinger', sub: 'no Kafka', size: 1.6, height: 0.9 },
    ],
    wires: [
      { id: 'w-api-shadow', from: 'api', to: 'shadow', via: [] },
      { id: 'w-shadow-k2', from: 'shadow', to: 'k2', via: [] },
      { id: 'w-k1-k2', from: 'k1', to: 'k2', via: [] },
      { id: 'w-k2-k3', from: 'k2', to: 'k3', via: [] },
      { id: 'w-k2-cons', from: 'k2', to: 'consumers', via: [], dash: true },
      { id: 'w-node2-k1', from: 'node2', to: 'k1', via: [], dash: true },
      { id: 'w-api-smsc', from: 'api', to: 'smsc', via: [] },
      { id: 'w-api-leases', from: 'api', to: 'leases', via: [[2.6, 4], [2.6, 9]], dash: true },
      { id: 'w-node2-leases', from: 'node2', to: 'leases', via: [[2.6, 0.5], [2.6, 9]], dash: true },
    ],
    lanes: [
      { id: 'settled', from: [10, 0.5], to: [13.4, 0.5], label: 'messages.settled' },
      { id: 'accepted', from: [10, 7.5], to: [13.4, 7.5], label: 'sends.accepted' },
    ],
  },

  steps: [
    { title: 'Kafka is a log that many programs share', short: 'A shared log', tag: 'How it works',
      show: ['shadow', 'k1', 'k2', 'k3', 'settled', 'accepted'],
      focus: ['shadow', 'k2', 'settled', 'accepted'], hot: ['k2'],
      stats: { built: 'the idea', prod: '–', carries: 'events, in order' },
      flows: [
        { path: ['shadow', 'k2'], kind: 'msg', n: 4 },
      ],
      pills: [
        { at: 'shadow', text: 'producer: writes', icon: 'send' },
        { at: 'k2', text: 'broker: stores', icon: 'layers', small: true },
      ],
      changed: [
        { sign: '+', text: 'Producer appends events to a topic' },
        { sign: '+', text: 'A topic is split into partitions' },
        { sign: '+', text: 'Same key, same partition, same order' },
      ],
      body: ['<span class="term">Apache Kafka</span> keeps <em>events</em> in an append-only log on disk. A program that writes is a <span class="term">producer</span>; the servers that store the log are <span class="term">brokers</span>. Events are grouped by name into <span class="term">topics</span>.',
        'Each topic is split into <span class="term">partitions</span>, spread over the brokers. An event’s <span class="term">key</span> picks its partition, so events with one key stay in the order they were written.',
        'Reading an event does not delete it. Each topic keeps its events for a set time, so they can be read again.'],
      idea: 'A queue hands each item to one reader and forgets it. A log keeps it, and every reader keeps its own place.',
      refs: ['internal/bus/bus.go::Event', 'internal/bus/bus.go::Topic'],
      sources: [{ title: 'Apache Kafka documentation: introduction', url: 'https://kafka.apache.org/documentation/#introduction', date: 'accessed 2026-12-21' }] },

    { title: 'Copies on three brokers, readers in groups', short: 'Replicas, groups', tag: 'How it works',
      show: ['shadow', 'k1', 'k2', 'k3', 'consumers', 'node2'],
      focus: ['k1', 'k2', 'k3', 'consumers'], hot: ['consumers'],
      stats: { built: 'the idea', prod: '–', carries: 'shared work' },
      flows: [
        { path: ['shadow', 'k2'], kind: 'msg', n: 2 },
        { path: ['k2', 'k1'], kind: 'ok', n: 1, delay: 0.5 },
        { path: ['k2', 'k3'], kind: 'ok', n: 1, delay: 0.5 },
        { path: ['k2', 'consumers'], kind: 'msg', n: 2, delay: 1 },
      ],
      pills: [
        { at: 'k1', text: 'replica copy', icon: 'layers', small: true },
        { at: 'consumers', text: 'a group shares partitions', icon: 'users' },
      ],
      changed: [
        { sign: '+', text: 'Each partition copied to several brokers' },
        { sign: '+', text: 'Consumer group: members split partitions' },
        { sign: '+', text: 'Several servers can share one stream' },
      ],
      body: ['Each partition is <span class="term">replicated</span>: one broker leads it and others keep copies, so losing a broker loses nothing that was confirmed.',
        'Readers join a <span class="term">consumer group</span>. Its members split the partitions between them, and each remembers how far it has read (its <em>offset</em>). Another group reads the same events independently.',
        'That is why a messaging platform on several servers would want it: servers share work by partition, a stage can be replayed from an offset, and the sender never waits on the reader.'],
      idea: 'Kafka earns its place once there are several processes to share work between. With one process, it is one more thing to run.',
      refs: ['internal/bus/bus.go::ConsumeOptions', 'internal/bus/bus.go::Handler'],
      sources: [{ title: 'Apache Kafka documentation: introduction', url: 'https://kafka.apache.org/documentation/#introduction', date: 'accessed 2026-12-21' }] },

    { title: 'Relay’s bus: one port, two adapters', short: 'Bus port', tag: 'How it works',
      show: ['api', 'shadow', 'k1', 'k2', 'k3'],
      focus: ['api', 'shadow', 'k2'], hot: ['shadow'],
      stats: { built: { v: 'yes, merged', tone: 'good' }, prod: 'no bus opened', carries: 'nothing yet' },
      flows: [
        { path: ['api', 'shadow'], kind: 'msg', n: 2 },
        { path: ['shadow', 'k2'], kind: 'msg', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'api', text: 'Local: tests only', icon: 'cpu', small: true },
        { at: 'k2', text: 'Kafka: franz-go', icon: 'layers' },
      ],
      changed: [
        { sign: '+', text: 'Bus: Publish, Consume, Driver, Close' },
        { sign: '+', text: 'local, the default: no bus opened' },
        { sign: '+', text: 'Kafka adapter: BUS_DRIVER=kafka' },
      ],
      body: ['Relay talks to any message bus through one Go interface, <code>Bus</code>: publish records, consume them in a group, say which driver it is. Two adapters implement it.',
        '<code>Local</code> is an in-memory partitioned log with groups and offsets, used only by the tests today. <code>BUS_DRIVER=local</code>, the default, opens no bus at all: production never creates one. The <code>Kafka</code> adapter speaks to a real cluster through the franz-go client.',
        'Both pass the same conformance suite: order per key, at least once, commit only after the handler succeeds.'],
      idea: 'A port with two adapters lets the move to several servers be a setting and a cutover, not a rewrite.',
      refs: ['internal/bus/bus.go::Bus', 'internal/bus/local.go::Local', 'internal/bus/kafka.go::Kafka', 'internal/platform/config/multinode.go::loadMultinode'] },

    { title: 'The topic catalogue, and what each key keeps in order', short: 'Topics', tag: 'How it works',
      show: ['shadow', 'k1', 'k2', 'k3', 'settled', 'accepted'],
      focus: ['k1', 'k3', 'settled', 'accepted'], hot: ['k1'],
      stats: { built: { v: 'yes, 7 topics', tone: 'good' }, prod: 'no topics', carries: '1 of 7 used' },
      flows: [
        { path: ['shadow', 'k2', 'k1'], kind: 'msg', n: 2 },
      ],
      pills: [
        { at: 'k1', text: 'key: tenant id', icon: 'key' },
        { at: 'k3', text: 'never written', icon: 'ban', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'Five pipeline topics, each with a .dlq' },
        { sign: '+', text: 'Two compacted: binds.state, nodes.config' },
        { sign: '~', text: 'Only messages.settled is written today' },
      ],
      body: ['<code>Catalogue</code> lists every topic: <code>sends.accepted</code> and <code>messages.settled</code> keyed by tenant, <code>sends.submitted</code> by bind, <code>receipts.raw</code> by carrier and operator reference, <code>webhooks.out</code> by webhook endpoint. Each has a dead-letter topic kept 14 days.',
        'Two are compacted, keeping the latest record per key: <code>binds.state</code> and <code>nodes.config</code>.',
        'Retention is short on purpose (72 hours, 7 days for settled): the stream is a hand-off, not the archive.'],
      idea: 'Keys are chosen for the order a reader needs: a tenant’s events in sequence, a bind’s submits as they went on the wire.',
      refs: ['internal/bus/bus.go::Catalogue', 'internal/bus/bus.go::TopicSendsAccepted', 'internal/bus/bus.go::TopicReceiptsRaw', 'internal/bus/bus.go::TopicMessagesSettled', 'internal/bus/bus.go::DeadLetterRetention'] },

    { title: 'The Kafka adapter: confirmed only once copies agree', short: 'Adapter settings', tag: 'Key idea',
      show: ['shadow', 'k1', 'k2', 'k3'],
      focus: ['shadow', 'k1', 'k2', 'k3'], hot: ['k2'],
      stats: { built: { v: 'yes, tested', tone: 'good' }, prod: 'not started', carries: 'zstd batches' },
      flows: [
        { path: ['shadow', 'k2'], kind: 'msg', n: 2 },
        { path: ['k2', 'k1'], kind: 'ok', n: 1, delay: 0.5 },
        { path: ['k2', 'k3'], kind: 'ok', n: 1, delay: 0.5 },
        { path: ['k2', 'shadow'], kind: 'ok', n: 1, delay: 1.1, label: 'ack' },
      ],
      pills: [
        { at: 'k2', text: 'acks: all in-sync', icon: 'check' },
        { at: 'shadow', text: 'idempotent, zstd', icon: 'shield', small: true },
      ],
      changed: [
        { sign: '+', text: 'acks=all, idempotent producer, zstd' },
        { sign: '+', text: 'Retries for up to 30 s, then an error' },
        { sign: '~', text: '6e16bca: event time moved to a header' },
      ],
      body: ['<code>NewKafka</code> asks for acknowledgement from every in-sync replica, and topics need 2 of 3 in sync, so a confirmed publish survives losing a broker. The producer is idempotent: a retry never stores a record twice. Batches are zstd-compressed.',
        '<code>Publish</code> keeps retrying for the delivery timeout, 30 s by default.',
        'Fix <code>6e16bca</code>: the event’s own time used to be the record timestamp, from which that timeout is measured, so any event older than 30 s failed at once. It now travels in a header.'],
      refs: ['internal/bus/kafka.go::NewKafka', 'internal/bus/kafka.go::Kafka.Publish', 'internal/bus/kafka.go::DeliveryTimeout'] },

    { title: 'What is used: a shadow copy of each settled message', short: 'Shadow publish', tag: 'How it works',
      show: ['api', 'shadow', 'k1', 'k2', 'k3', 'settled'],
      focus: ['api', 'shadow', 'k2', 'settled'], hot: ['shadow'],
      stats: { built: { v: 'yes, merged', tone: 'good' }, prod: { v: 'off', tone: 'bad' }, carries: 'settled copies' },
      flows: [
        { path: ['api', 'shadow'], kind: 'ok', n: 3 },
        { path: ['shadow', 'k2', 'k1'], kind: 'msg', n: 2, delay: 0.5 },
        { path: ['shadow', 'k2'], kind: 'fail', n: 1, delay: 1.5, label: 'dropped' },
      ],
      pills: [
        { at: 'shadow', text: '500 a batch, 50 ms', icon: 'clock' },
        { at: 'api', text: 'sending unaffected', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'BUS_DRIVER=kafka + BUS_SHADOW_PUBLISH=true' },
        { sign: '+', text: 'Copy: no phone number, no text' },
        { sign: '~', text: 'Kafka down: copies dropped and counted' },
      ],
      body: ['With both settings on, each message reaching a final state is offered to the <code>Shadow</code> and copied to <code>relay.messages.settled</code>: tenant, status, cost, carrier and times, but no phone number and no text.',
        'It publishes up to 500 at a time, every 50 ms. <code>Offer</code> never waits: if the buffer is full or Kafka is down, the copy is dropped and counted.',
        'Settlement, webhooks and sending carry on exactly as before. The counts are logged every minute, to compare with ClickHouse.'],
      idea: 'A shadow must never slow down what it copies, or Kafka would become a dependency on the day it was meant only to be watched.',
      refs: ['internal/bus/shadow.go::Shadow', 'internal/bus/shadow.go::shadowBatch=500', 'internal/bus/shadow.go::shadowLinger=50 * time.Millisecond', 'cmd/control-api/multinode.go::startMultinode', 'cmd/control-api/multinode.go::settledRecord', 'internal/api/webhook_emit.go::Server.MessageSettled'] },

    { title: 'What is not built: nothing reads it, and one process owns the binds', short: 'Not built', tag: 'Problem',
      show: ['api', 'shadow', 'k1', 'k2', 'k3', 'consumers', 'node2', 'leases', 'smsc'],
      focus: ['api', 'consumers', 'node2', 'leases', 'smsc'], hot: ['consumers'],
      stats: { built: { v: 'no consumers', tone: 'bad' }, prod: '–', carries: 'no sends at all' },
      flows: [
        { path: ['api', 'smsc'], kind: 'msg', n: 3 },
        { path: ['smsc', 'api'], kind: 'dlr', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'consumers', text: 'no code reads Kafka', icon: 'ban', warn: true },
        { at: 'node2', text: 'NODE_ROLE: refused', icon: 'x', warn: true },
        { at: 'leases', text: 'table not consulted', icon: 'lock', small: true },
      ],
      changed: [
        { sign: '-', text: 'No consumer: sends, receipts, webhooks skip it' },
        { sign: '-', text: 'NODE_ROLE ≠ all and lease mode table: refused' },
        { sign: '~', text: 'bind_leases table exists, unused' },
      ],
      body: ['No code consumes from Kafka. Sends, operator receipts and customer webhooks never pass through it: they go straight from the process to the operator and back, as before.',
        'The settings that would split the process, <code>NODE_ROLE</code> other than <code>all</code> and <code>BIND_LEASE_MODE=table</code>, stop it at boot. The <code>bind_leases</code> table exists, but the bind loop never consults it.',
        'So exactly one process owns every SMPP bind and RCS account.'],
      idea: 'Refusing on purpose: a second node running the whole binary would open a second bind on the same operator account and send campaigns twice.',
      refs: ['internal/platform/config/multinode.go::loadMultinode', 'internal/platform/config/multinode.go::loadBindLease', 'db/migrations/00103_bind_leases.sql', 'internal/store/bind_lease.go::AcquireBindLease'] },

    { title: 'In production, Kafka is off', short: 'Production', tag: 'Case',
      show: ['api', 'shadow', 'k1', 'k2', 'k3', 'smsc', 'prod'],
      focus: ['api', 'smsc', 'prod'], hot: ['prod'],
      stats: { built: 'yes, merged', prod: { v: 'OFF', tone: 'bad' }, carries: 'nothing' },
      flows: [
        { path: ['api', 'smsc'], kind: 'msg', n: 3 },
      ],
      pills: [
        { at: 'prod', text: '4 containers, no Kafka', icon: 'server' },
        { at: 'k2', text: 'not running', icon: 'ban', warn: true },
        { at: 'shadow', text: 'BUS_DRIVER: local', icon: 'x', small: true },
      ],
      changed: [
        { sign: '-', text: 'No Kafka service in deploy/docker-compose.yml' },
        { sign: '-', text: 'No BUS_ or KAFKA_ variable on the server' },
        { sign: '~', text: 'Every deploy restarts the API from that file' },
      ],
      body: ['Production, the Hostinger server running <code>b597a22</code>, has four Relay containers: API, Postgres, ClickHouse and Redis. There is no Kafka.',
        'Its environment sets no <code>BUS_</code> or <code>KAFKA_</code> variable, so <code>BUS_DRIVER</code> keeps its default, <code>local</code>, and no shadow runs (checked on the server, 21 Dec 2026).',
        'The deploy workflow uses only <code>deploy/docker-compose.yml</code>, so an overlay adding Kafka settings would be dropped by the next deploy.'],
      idea: 'Built and merged is not the same as switched on. Today Kafka is code in the binary, not a part of production.',
      refs: ['deploy/docker-compose.yml', '.github/workflows/deploy.yml', 'internal/platform/config/multinode.go::loadMultinode', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'The test twin ran it on: cheap, and in the way of nothing', short: 'Twin, Kafka on', tag: 'Numbers',
      show: ['api', 'shadow', 'k2', 'settled'],
      focus: ['api', 'shadow', 'k2', 'settled'], hot: ['k2'],
      stats: { built: 'yes, e2f1784', prod: 'twin only', carries: { v: '1 crore RCS copies', tone: 'good' } },
      flows: [
        { path: ['api', 'shadow', 'k2'], kind: 'msg', n: 4 },
      ],
      pills: [
        { at: 'k2', text: '0.14 core, ~540 MiB', icon: 'cpu' },
        { at: 'api', text: '0 errors, 2,257/s', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'Kafka 0.14 of 2 cores on average (measured)' },
        { sign: '+', text: '540 MiB average, 679 peak, of 1.25 GiB' },
        { sign: '~', text: 'One broker, shadow publish on' },
      ],
      body: ['A Debian twin sized like Hostinger (2 vCPU, 8 GB, production’s limits) ran Kafka 4.3.2 as a single broker with shadow publish on. It sent, delivered and settled 1 crore RCS messages at 2,257 a second end to end, with 0 errors (measured).',
        'Kafka took 0.14 of the 2 cores on average (0.67 at p95) and about 540 MiB of memory, peaking at 679.'],
      idea: 'The copy costs little, but on two cores every bit counts: the whole box ran at 1.85 of 2.',
      refs: ['documentation/rcs-real-capacity/REPORT.md', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'The staged plan: three brokers first, several app nodes last', short: 'Runbook', tag: 'How it works',
      show: ['api', 'shadow', 'k1', 'k2', 'k3', 'consumers', 'node2', 'settled', 'accepted'],
      focus: ['k1', 'k2', 'k3', 'node2'], hot: ['node2'],
      stats: { built: 'stages 0–3 ready', prod: 'none started', carries: 'a plan' },
      flows: [
        { path: ['shadow', 'k2'], kind: 'msg', n: 2 },
        { path: ['k2', 'k1'], kind: 'ok', n: 1, delay: 0.5 },
        { path: ['k2', 'k3'], kind: 'ok', n: 1, delay: 0.5 },
      ],
      pills: [
        { at: 'k2', text: 'RF 3, min in-sync 2', icon: 'shield' },
        { at: 'node2', text: 'stage 4: not built', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: '3 KRaft brokers, 24 partitions, 72 h' },
        { sign: '+', text: 'Stages 0–3: hosts, Kafka, shadow, replicas' },
        { sign: '-', text: 'Stage 4, several app nodes: not built' },
      ],
      body: ['<code>deploy/multinode/</code> holds the cluster: three Kafka 4.3 brokers in KRaft mode (no ZooKeeper), each also a controller, with replication 3, 2 in sync required, 24 partitions and 72-hour retention.',
        'The runbook stages it: 0, private network and firewall; 1, the cluster and topics; 2, shadow publish; 3, a Postgres replica and ClickHouse replicas (ClickHouse needs a schema change first). Stage 4, several app nodes, is not built.'],
      refs: ['deploy/multinode/RUNBOOK.md', 'deploy/multinode/kafka/compose.yml::KAFKA_MIN_INSYNC_REPLICAS', 'deploy/multinode/kafka/compose.yml::KAFKA_NUM_PARTITIONS', 'internal/platform/config/multinode.go::loadKafka'] },

    { title: 'Switching it on: what you would get, and what you would not', short: 'Switch on?', tag: 'Case',
      show: ['api', 'shadow', 'k1', 'k2', 'k3', 'consumers', 'smsc', 'settled'],
      focus: ['api', 'shadow', 'k2', 'smsc'], hot: ['api'],
      stats: { built: 'stage 2 ready', prod: 'would be on', carries: 'copies only' },
      flows: [
        { path: ['api', 'smsc'], kind: 'msg', n: 3 },
        { path: ['api', 'shadow', 'k2'], kind: 'msg', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'k2', text: 'a verified stream', icon: 'check' },
        { at: 'api', text: 'not one msg/s faster', icon: 'gauge', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Would give: a settled stream to check' },
        { sign: '-', text: 'Would not give: more throughput' },
        { sign: '-', text: 'Would not give: a second server' },
      ],
      body: ['Stages 1 and 2 would give a stream of settled outcomes, checked against ClickHouse over weeks of real traffic and a failure drill: proof the cluster holds before anything depends on it.',
        'They would not send one message faster, add a server, or protect a send: the one process still does every step, and the copy is dropped when Kafka is down. Turning it off loses nothing.'],
      idea: 'On one server, Kafka only adds work. Its value arrives with the process split, which it is the first step towards.',
      refs: ['deploy/multinode/RUNBOOK.md', 'internal/bus/shadow.go::Shadow'] },

    { title: 'What several servers really need', short: 'The real list', tag: 'Insight',
      show: ['api', 'shadow', 'k1', 'k2', 'k3', 'consumers', 'node2', 'leases', 'smsc', 'prod', 'settled', 'accepted'],
      focus: ['consumers', 'node2', 'leases', 'k2'],
      stats: { built: { v: 'split: not built', tone: 'bad' }, prod: 'one server', carries: 'a copy, if on' },
      flows: [
        { path: ['api', 'shadow', 'k2'], kind: 'msg', n: 2 },
        { path: ['k2', 'consumers'], kind: 'msg', n: 1, delay: 0.6 },
        { path: ['node2', 'leases'], kind: 'ok', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'leases', text: 'leases enforced', icon: 'lock' },
        { at: 'consumers', text: 'workers as consumers', icon: 'inbox' },
        { at: 'node2', text: 'split api / edge / worker', icon: 'server', small: true },
      ],
      changed: [
        { sign: '+', text: 'Leases enforced; process split into roles' },
        { sign: '+', text: 'Outbox; settlement and webhooks consume' },
        { sign: '+', text: 'Databases replicated, on their own machines' },
      ],
      body: ['To run several nodes: the bind loop must take, renew and lose <code>bind_leases</code>, so one node owns each bind. The process splits into api, edge (binds and RCS accounts) and worker roles.',
        'Money held and the accepted event commit together through an outbox. Settlement and webhooks become consumers.',
        'And the databases move to their own machines, replicated, with <code>message_refs</code> on a replicated engine. Kafka is the easy part, and it is ready.'],
      idea: 'Kafka is ready; the work is in the process. Until bind ownership and the split exist, Relay is one process on one server.',
      refs: ['documentation/hardening-2026-12-20/multinode-kafka.md', 'deploy/multinode/RUNBOOK.md', 'internal/store/bind_lease.go::AcquireBindLease'] },
  ],
});
