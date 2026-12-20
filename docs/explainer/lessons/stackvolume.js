/* ---------------------------------------------------------------- Each technology at 100 crore

   Written from documentation/throughput-study/hundred-crore.md §2, §8 and §10 (checked against
   `main` at 2c4ddcb, 20 Dec 2026). The what and why of each piece is in 'tech-stack'
   (lessons/platform.js); this lesson is about load: where each piece sits, what it carries
   (measured, or our arithmetic, labelled as such) and where it breaks.

   left      customers [-0.5,6] and carrier webhooks [-0.5,2] → nginx [3.5,6]
   middle    control-api [8,6]; Kafka (not used) [8,1.5] behind it, shown only in its step
   right     operator SMSC [13,-0.5] over SMPP; second server (not built) [12.5,3]; RCS vendors [12.5,6.5]
   front     Postgres [1.5,11]  ClickHouse [5.5,11]  Redis [10,11]  disk [13.3,11], fed along gx 7.75
*/
RELAY.lesson({
  id: 'stack-at-volume', chapter: 'scale', order: 0.28,
  title: 'Each technology at 100 crore: where it sits, why, and how much it carries',
  minutes: 12, level: 'Intermediate',
  summary: 'The same stack as “The technology, and why each piece”, read under load: for each technology a message meets, where it runs, how much it carried in measured runs, and what breaks first at 100 crore a day.',
  learn: [
    { text: 'What 100 crore a day asks of every piece, every second', at: 0 },
    { text: 'How much the one Go process carried, measured on 2 vCPU', at: 2 },
    { text: 'Why an SMPP bind’s window can matter more than its TPS', at: 5 },
    { text: 'Why RCS webhooks, not RCS sends, are the ceiling today', at: 8 },
    { text: 'What is not built (Kafka, a second server) and the build list', at: 9 },
  ],
  stats: [
    { id: 'where', label: 'Where', icon: 'server' },
    { id: 'carries', label: 'Carries', icon: 'gauge' },
    { id: 'breaks', label: 'Breaks at', icon: 'alert' },
  ],

  scene: {
    label: 'Relay’s technology under 100 crore a day',
    nodes: [
      { id: 'users', kind: 'crowd', at: [-0.5, 6], tone: 'mint', count: 10, label: 'Customers', sub: 'API, campaigns' },
      { id: 'hooks', kind: 'block', at: [-0.5, 2], tone: 'orange', icon: 'inbox', label: 'Carrier\nwebhooks', sub: 'RCS receipts', size: 1.6, height: 0.9 },
      { id: 'nginx', kind: 'block', at: [3.5, 6], tone: 'sand', icon: 'shield', label: 'nginx', sub: 'TLS, limits' },
      { id: 'api', kind: 'block', at: [8, 6], tone: 'blue', icon: 'cpu', label: 'control-api', sub: 'one Go process', size: 2.4, height: 1.4 },
      { id: 'kafka', kind: 'block', at: [8, 1.5], tone: 'slate', icon: 'layers', label: 'Kafka', sub: 'not used', size: 1.6, height: 0.9 },
      { id: 'smsc', kind: 'tower', at: [13, -0.5], tone: 'orange', icon: 'antenna', label: 'Operator\nSMSC', sub: 'SMPP binds' },
      { id: 'node2', kind: 'block', at: [12.5, 3], tone: 'slate', icon: 'server', label: 'Second\nserver', sub: 'not built', size: 1.6, height: 0.9 },
      { id: 'rcs', kind: 'block', at: [12.5, 6.5], tone: 'orange', icon: 'cloud', label: 'RCS vendors', sub: 'HTTPS', size: 1.6, height: 0.9 },
      { id: 'pg', kind: 'db', at: [1.5, 11], tone: 'violet', icon: 'database', label: 'Postgres 16', sub: 'money' },
      { id: 'ch', kind: 'db', at: [5.5, 11], tone: 'orange', icon: 'layers', label: 'ClickHouse', sub: 'messages' },
      { id: 'redis', kind: 'db', at: [10, 11], tone: 'rose', icon: 'gauge', label: 'Redis 7', sub: 'send budget' },
      { id: 'disk', kind: 'disk', at: [13.3, 11], tone: 'sand', icon: 'disk', label: 'Disk', sub: 'journals' },
    ],
    wires: [
      { id: 'w-users-nginx', from: 'users', to: 'nginx', via: [] },
      { id: 'w-hooks-nginx', from: 'hooks', to: 'nginx', via: [[3.5, 2]] },
      { id: 'w-nginx-api', from: 'nginx', to: 'api', via: [] },
      { id: 'w-api-kafka', from: 'api', to: 'kafka', via: [], dash: true },
      { id: 'w-api-smsc', from: 'api', to: 'smsc', via: [[10.2, 6], [10.2, -0.5]] },
      { id: 'w-api-node2', from: 'api', to: 'node2', via: [[10.2, 6], [10.2, 3]], dash: true },
      { id: 'w-api-rcs', from: 'api', to: 'rcs', via: [[10.2, 6], [10.2, 6.5]] },
      { id: 'w-api-pg', from: 'api', to: 'pg', via: [[7.75, 6], [7.75, 13], [1.5, 13]] },
      { id: 'w-api-ch', from: 'api', to: 'ch', via: [[7.75, 6], [7.75, 13], [5.5, 13]] },
      { id: 'w-api-redis', from: 'api', to: 'redis', via: [[7.75, 6], [7.75, 13], [10, 13]], dash: true },
      { id: 'w-api-disk', from: 'api', to: 'disk', via: [[7.75, 6], [7.75, 13], [13.3, 13]] },
    ],
    lanes: [
      { id: 'window', from: [11.2, -0.2], to: [11.2, 4.2], label: 'window: 10 in flight' },
      { id: 'inflight', from: [10.8, 8.3], to: [13.4, 8.3], label: '16 in flight' },
      { id: 'host', from: [4.4, 2.8], to: [8.6, 2.8], label: 'one 2-vCPU box' },
    ],
  },

  steps: [
    { title: '100 crore a day is 11,574 every second', short: 'The load', tag: 'Problem',
      show: ['users', 'hooks', 'nginx', 'api', 'smsc', 'rcs', 'pg', 'ch', 'redis', 'disk'],
      focus: ['users', 'api'],
      stats: { where: 'every piece', carries: '11,574/s needed (calc)', breaks: '?' },
      flows: [
        { path: ['users', 'nginx', 'api'], kind: 'msg', n: 3 },
        { path: ['api', 'smsc'], kind: 'msg', n: 2, delay: 0.6 },
        { path: ['api', 'rcs'], kind: 'msg', n: 1, delay: 0.8 },
        { path: ['api', 'ch'], kind: 'ok', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'users', text: '100 crore a day', icon: 'users' },
        { at: 'api', text: 'one process', icon: 'cpu', small: true },
      ],
      changed: [
        { sign: '+', text: '100 crore ÷ 86,400 s = 11,574 a second (calc)' },
        { sign: '+', text: 'Each message meets nearly every piece' },
      ],
      body: ['100 crore messages over 24 hours is 11,574 a second, every second (our arithmetic). Each one passes the door, the Go process, a Redis counter, the disk, a bind or an HTTPS call, Postgres for money and ClickHouse for the record.',
        'This lesson takes the pieces in that order. For each: where it runs, how much it carried in a measured run, and what gives way first.',
        'Every measured rate here comes from a 2-vCPU copy of production talking to a simulated operator. None is a rate of messages delivered to handsets.'],
      idea: 'A pipeline is as fast as its slowest piece. The job is to find which piece that is, per channel.',
      refs: ['documentation/throughput-study/hundred-crore.md', 'documentation/throughput-study/REPORT.md'] },

    { title: 'nginx: the door does not limit API keys', short: 'nginx', tag: 'How it works',
      show: ['users', 'hooks', 'nginx', 'api'],
      focus: ['users', 'hooks', 'nginx'], hot: ['nginx'],
      stats: { where: 'host, the only door', carries: { v: 'API keys: no cap', tone: 'good' }, breaks: { v: 'webhooks: 30/s per IP', tone: 'bad' } },
      flows: [
        { path: ['users', 'nginx', 'api'], kind: 'msg', n: 3 },
        { path: ['hooks', 'nginx'], kind: 'dlr', n: 2, delay: 0.4 },
        { path: ['hooks', 'nginx'], kind: 'fail', n: 1, delay: 1.2, label: '429' },
      ],
      pills: [
        { at: 'users', text: 'sk_ key: no nginx limit', icon: 'key' },
        { at: 'hooks', text: '30/s per IP, burst 60', icon: 'gauge', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Bearer sk_live_ / sk_test_: no outer brake' },
        { sign: '~', text: 'No key (carrier webhooks): 30/s per address' },
      ],
      body: ['<span class="term">nginx</span> on the host ends TLS and passes each request to the API. A request carrying an API key gets no outer limit: one customer sending crores comes from a few addresses, and the API limits keys itself.',
        'A request with no key is limited to 30 a second per source address, burst 60, and answered 429 above that. Carrier webhooks have no key, so each carrier address gets 30 a second.',
        'At 100 crore RCS a day, delivery webhooks would far exceed that. Exempting or raising this limit is on the build list.'],
      refs: ['deploy/nginx/relay-api.conf::relay_api_limit_key', 'deploy/nginx/relay-api.conf::relay_api_by_key', 'deploy/nginx/relay-api.conf::limit_req_status'] },

    { title: 'control-api: one Go process, measured', short: 'Go process', tag: 'Numbers',
      show: ['users', 'nginx', 'api', 'smsc'],
      focus: ['api', 'smsc'], hot: ['api'],
      stats: { where: 'Docker, one server', carries: { v: '10,736–18,694 msg/s', tone: 'good' }, breaks: { v: '~6,000/s single API', tone: 'bad' } },
      flows: [
        { path: ['users', 'nginx', 'api'], kind: 'msg', n: 2 },
        { path: ['api', 'smsc'], kind: 'msg', n: 4, delay: 0.4 },
        { path: ['smsc', 'api'], kind: 'dlr', n: 2, delay: 1.4 },
      ],
      pills: [
        { at: 'api', text: '2 vCPU, fake operator', icon: 'cpu' },
        { at: 'smsc', text: 'simulated, 30 ms', icon: 'antenna', small: true },
      ],
      changed: [
        { sign: '+', text: 'One campaign 10,736/s, ten 18,694/s (measured)' },
        { sign: '~', text: 'Single-message API: not clean at 6,000/s' },
        { sign: '~', text: 'Since d0828a9 every bind gets its share at once' },
      ],
      body: ['On live code <code>d0828a9</code>, a 2-vCPU copy of production sent 10,736 messages a second for one campaign and 18,694 for ten, to a fake operator answering in 30 ms. On the unmerged hardening branch at 22,280 a second, the API’s own share was about 30 µs of CPU a message.',
        'Per day that is about 93 crore for one campaign and 161 crore for ten (our arithmetic), if the routes keep up.',
        'The single-message API is weaker: at 6,000 a second, only 156,798 of 240,000 sends reached the operator.'],
      idea: 'One campaign used to be slow because a page went to each bind in turn. Now every bind gets its share at once.',
      refs: ['cmd/control-api/main.go::run', 'internal/connector/smpp.go::SMPPRouter.Submit', 'documentation/throughput-study/REPORT.md'] },

    { title: 'Redis: a per-tenant budget that fails open', short: 'Redis', tag: 'How it works',
      show: ['users', 'nginx', 'api', 'redis'],
      focus: ['api', 'redis'], hot: ['redis'],
      stats: { where: 'container, loopback', carries: { v: '25,000/s per tenant', tone: 'good' }, breaks: { v: 'down: no limit at all', tone: 'bad' } },
      flows: [
        { path: ['users', 'nginx', 'api'], kind: 'msg', n: 2 },
        { path: ['api', 'redis'], kind: 'ok', n: 3, delay: 0.5 },
      ],
      pills: [
        { at: 'redis', text: 'pool of 128', icon: 'gauge' },
        { at: 'users', text: 'keys share one budget', icon: 'key', small: true },
      ],
      changed: [
        { sign: '+', text: 'SEND_RATE_PER_SECOND: 25,000 by default' },
        { sign: '~', text: 'API sends only; campaigns not counted' },
        { sign: '~', text: 'Redis down: every send is allowed' },
      ],
      body: ['Each API send (<code>POST /v1/messages</code> and test sends) is counted by <code>allowSend</code> against the tenant’s budget in <span class="term">Redis</span>: 25,000 a second by default, shared by all of a tenant’s keys. Test keys get 20. Campaign messages are not counted.',
        'One tenant sending all 100 crore evenly through the API needs 11,574 a second (our arithmetic), under the budget, so Redis is not what limits a big sender.',
        'It fails open: if Redis is unreachable, every send passes. A degraded counter never becomes an outage. The client keeps a pool of 128 connections.'],
      refs: ['internal/api/send_ratelimit.go::Server.allowSend', 'internal/platform/config/config.go::SendRatePerSecond', 'internal/store/redis.go::OpenRedis'] },

    { title: 'Disk: fsync before answering, fsync before acknowledging', short: 'Disk', tag: 'How it works',
      show: ['users', 'nginx', 'api', 'smsc', 'disk'],
      focus: ['api', 'smsc', 'disk'], hot: ['disk'],
      stats: { where: '/var/lib/relay', carries: { v: 'grouped fsyncs', tone: 'good' }, breaks: { v: 'one disk', tone: 'bad' } },
      flows: [
        { path: ['users', 'nginx', 'api'], kind: 'msg', n: 2 },
        { path: ['api', 'disk'], kind: 'ok', n: 2, delay: 0.7 },
        { path: ['smsc', 'api', 'disk'], kind: 'dlr', n: 2, delay: 1.3 },
      ],
      pills: [
        { at: 'disk', text: 'synced, then answered', icon: 'disk' },
        { at: 'smsc', text: 'receipt synced, then ack', icon: 'receipt', small: true },
      ],
      changed: [
        { sign: '+', text: 'Send journal: synced before the 202' },
        { sign: '+', text: 'Receipt log: synced before deliver_sm_resp' },
        { sign: '~', text: 'Each sync covers a few milliseconds of work' },
      ],
      body: ['Each accepted API send is written to the <span class="term">send journal</span> and synced with everything accepted in the same couple of milliseconds, then the caller is answered. Each operator receipt is appended to the receipt log and synced in a group before the operator gets its acknowledgement.',
        'Grouping is what makes this affordable: one fsync covers many messages, not one each.',
        'Every <code>submit_sm</code> asks for a receipt, so about one comes back per segment: at 100 crore single-segment SMS a day, 11,574 a second on average, more for longer messages (our arithmetic). There is no separate measurement of the disk alone.'],
      idea: 'Before the receipt log, a hard kill at 7,000 a second lost 60,577 receipts that were still only in memory.',
      refs: ['internal/sending/send_journal.go::SendJournal', 'internal/sending/receipt_log.go::ReceiptLog'] },

    { title: 'SMPP binds: the window can cap a bind before its TPS', short: 'SMPP binds', tag: 'Key idea',
      show: ['api', 'smsc', 'window'],
      focus: ['api', 'smsc', 'window'], hot: ['smsc'],
      stats: { where: 'gosmpp, in-process', carries: 'TPS or window ÷ RTT', breaks: { v: '90/s bulk, window 10', tone: 'bad' } },
      flows: [
        { path: ['api', 'smsc'], kind: 'msg', n: 4 },
        { path: ['smsc', 'api'], kind: 'ok', n: 3, delay: 0.5 },
      ],
      pills: [
        { at: 'smsc', text: 'max_tps set per bind', icon: 'gauge' },
        { at: 'api', text: 'window default 10', icon: 'clock', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Bind ceiling = min(max_tps, window ÷ round trip)' },
        { sign: '~', text: 'Bulk gets window − 1: 90/s at 100 ms (calc)' },
        { sign: '~', text: 'Measured runs used window 100, max_tps 12,500' },
      ],
      body: ['Each SMS bind is a <span class="term">gosmpp</span> connection inside the process. It sends at most the TPS the operator set, <code>max_tps</code>, and never has more than its window of unanswered submits out: 10 by default.',
        'So a bind’s ceiling is the lower of <code>max_tps</code> and window ÷ round trip. Campaign traffic gets one slot fewer, keeping one for priority sends: at window 10 and 100 ms, 90 segments a second, whatever the TPS (our arithmetic). Divide by segments a message.',
        'The measured runs used 8 binds with window 100 and <code>max_tps</code> 12,500: Relay’s ceiling, not a real route’s.'],
      idea: 'Ask an operator for its window as well as its TPS. A 500 TPS bind with window 10 carries 90 campaign segments a second at a 100 ms round trip.',
      refs: ['internal/connector/smpp.go::tokenInterval', 'internal/connector/smpp.go::bulkWindow', 'db/migrations/00039_operator_connections.sql::window_size'] },

    { title: 'RCS over HTTPS: one shared client, 16 requests in flight', short: 'HTTPS', tag: 'How it works',
      show: ['api', 'rcs', 'inflight'],
      focus: ['api', 'rcs', 'inflight'], hot: ['rcs'],
      stats: { where: 'HTTPS, in the process', carries: { v: '308/s one campaign', tone: 'good' }, breaks: { v: 'carrier TPS, 429s', tone: 'bad' } },
      flows: [
        { path: ['api', 'rcs'], kind: 'msg', n: 4 },
        { path: ['rcs', 'api'], kind: 'ok', n: 3, delay: 0.5 },
      ],
      pills: [
        { at: 'rcs', text: 'one request a message', icon: 'send' },
        { at: 'api', text: 'kept-alive connections', icon: 'link', small: true },
      ],
      changed: [
        { sign: '+', text: 'Since d0828a9: one shared keep-alive client' },
        { sign: '+', text: '16 ÷ 50 ms = 320/s ceiling a campaign (calc)' },
        { sign: '~', text: '308/s one campaign, 2,976/s ten (measured)' },
      ],
      body: ['RCS goes out as one HTTPS request per message, with 16 requests in flight per campaign. Since <code>d0828a9</code> every vendor shares one client that keeps up to 1,024 idle connections per host, so a finished request hands its connection to the next.',
        'Before that, most requests paid a fresh TLS handshake: 1,236 µs of CPU a message against 59 µs.',
        'Against a fake carrier answering in 50 ms, the unmerged <code>feat/rcs-scale</code> branch (<code>9537bed</code>, which already had this shared client) sent 308 a second for one campaign and 2,976 for ten. There is no rate limiter per carrier account, and a 429 is refunded, not retried.'],
      refs: ['internal/connector/rcs_http.go::rcsHTTP', 'internal/connector/rcs_http.go::newRCSClient', 'internal/connector/connector.go::submitEach', 'documentation/rcs-scale-2026-12-20/rcs-baseline.md'] },

    { title: 'Postgres: small per message, but its rows pile up', short: 'Postgres', tag: 'Numbers',
      show: ['nginx', 'api', 'pg'],
      focus: ['api', 'pg'], hot: ['pg'],
      stats: { where: 'container, one copy', carries: { v: '~11 µs a message', tone: 'good' }, breaks: { v: 'up to ~1 KB a message', tone: 'bad' } },
      flows: [
        { path: ['api', 'pg'], kind: 'money', n: 3 },
        { path: ['api', 'pg'], kind: 'ok', n: 1, delay: 1.2 },
      ],
      pills: [
        { at: 'pg', text: 'ledger ~0.7 B a message', icon: 'wallet' },
        { at: 'api', text: 'webhook rows add up', icon: 'alert', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: '~11 µs of CPU a message (measured)' },
        { sign: '~', text: 'Growth: webhook_events, idempotency_keys' },
      ],
      body: ['<span class="term">Postgres</span> holds the money: one <code>charge</code> hold per 500-message campaign page or 1,000-message API batch, about 0.7 B a message (measured), and <code>refund</code> rows for failures. Measured on the hardening branch, it costs about 11 µs of CPU a message.',
        'The risk is size, and not from the ledger. For tenants that use them, a <code>webhook_events</code> row (~750 B) and an <code>idempotency_keys</code> row (~300 B) add about 1 KB a message (estimates).',
        'If every one of 100 crore messages carried that, it would be about 1 TB a day (our arithmetic, an upper bound).'],
      refs: ['internal/store/wallet.go', 'documentation/throughput-study/STORAGE-DESIGN.md', 'documentation/rcs-scale-2026-12-20/capacity-500-crore.md'] },

    { title: 'ClickHouse: the biggest database cost, and the RCS bottleneck', short: 'ClickHouse', tag: 'Numbers',
      show: ['hooks', 'nginx', 'api', 'ch'],
      focus: ['hooks', 'api', 'ch'], hot: ['ch'],
      stats: { where: 'container, one copy', carries: '36 µs, 239 B a msg', breaks: { v: 'RCS webhooks ~30–50/s', tone: 'bad' } },
      flows: [
        { path: ['api', 'ch'], kind: 'ok', n: 3 },
        { path: ['hooks', 'nginx', 'api', 'ch'], kind: 'dlr', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'ch', text: '≈239 GB a day (calc)', icon: 'database' },
        { at: 'hooks', text: 'one at a time, 2 reads', icon: 'search', warn: true },
      ],
      changed: [
        { sign: '+', text: '~36 µs of CPU a message: most of any store' },
        { sign: '~', text: '239 B a message; ZSTD fix 165 B (unmerged)' },
        { sign: '-', text: 'RCS webhooks settled singly: ~30–50/s' },
      ],
      body: ['<span class="term">ClickHouse</span> takes about 36 µs of CPU a message, the biggest database cost (measured). Realistic traffic stores about 239 bytes a message: at 100 crore, about 239 GB a day (our arithmetic). Unmerged storage fixes measured 165 B, and estimate about 145 B with a further fix.',
        'RCS delivery webhooks are the real cap. One settler handles them one at a time, each with two ClickHouse reads: a scan by carrier reference, narrowed by a bloom-filter index, then the message without its date key. The platform settled about 30 to 50 a second, 11-second median wait (measured).'],
      idea: 'At ~2 webhooks per message, 30 to 50 a second settles only 13 to 21 lakh RCS messages a day (our arithmetic).',
      refs: ['internal/store/message_writer.go::MessageWriter', 'internal/store/messages.go::FindMessageByCarrierRef', 'internal/store/messages.go::LoadMessageState', 'db/clickhouse/003_carrier_ref_index.sql::carrier_ref', 'internal/api/carrier_webhooks.go', 'documentation/hardening-2026-12-20/storage-fixes.md', 'documentation/rcs-scale-2026-12-20/rcs-baseline.md'] },

    { title: 'Kafka: not used', short: 'Kafka', tag: 'Case',
      show: ['nginx', 'api', 'kafka', 'disk'],
      focus: ['api', 'kafka', 'disk'], hot: ['kafka'],
      stats: { where: 'not on main', carries: { v: 'nothing today', tone: 'bad' }, breaks: 'n/a' },
      flows: [
        { path: ['api', 'disk'], kind: 'ok', n: 2 },
      ],
      pills: [
        { at: 'kafka', text: 'off by default', icon: 'ban', warn: true },
        { at: 'disk', text: 'does its job today', icon: 'disk', small: true },
      ],
      changed: [
        { sign: '-', text: 'No broker on main' },
        { sign: '~', text: 'Adapters on an unmerged branch, off by default' },
        { sign: '~', text: 'Branch refuses node roles; main has none' },
      ],
      body: ['Relay on <code>main</code> runs no message broker. With one process, a broker’s jobs are done by the in-memory batching, the send journal and the receipt log.',
        'A Kafka adapter, an in-memory bus and a shadow publisher exist on the unmerged <code>feat/multinode-kafka</code> branch, all off by default. There, settings that would split the process into roles are refused on purpose, so a second node cannot open a second bind on the same account. <code>main</code> has no such setting.'],
      idea: 'Kafka would not make one server faster. It matters only once there are several processes to share work between.',
      refs: ['documentation/hardening-2026-12-20/multinode-kafka.md'] },

    { title: 'One server: at 22,000 a second, the databases were the limit', short: 'One server', tag: 'Case',
      show: ['users', 'nginx', 'api', 'node2', 'pg', 'ch', 'host'],
      focus: ['api', 'node2', 'pg', 'ch', 'host'], hot: ['node2'],
      stats: { where: '2-vCPU measurements', carries: { v: '~77 µs CPU a message', tone: 'good' }, breaks: { v: 'databases at 22,000/s', tone: 'bad' } },
      flows: [
        { path: ['users', 'nginx', 'api'], kind: 'msg', n: 2 },
        { path: ['api', 'ch'], kind: 'ok', n: 2, delay: 0.6 },
        { path: ['api', 'pg'], kind: 'money', n: 1, delay: 0.9 },
      ],
      pills: [
        { at: 'node2', text: 'multi-node not built', icon: 'x', warn: true },
        { at: 'api', text: 'API ~30 µs of 77', icon: 'cpu', small: true },
      ],
      changed: [
        { sign: '+', text: '~77 µs a message: API 30, ClickHouse 36, PG 11' },
        { sign: '~', text: 'Unmerged branch: 22,196–22,280/s, ten campaigns' },
        { sign: '-', text: 'No second server; a bigger one not measured' },
      ],
      body: ['Everything shares one machine. On the hardening branch a message costs about 77 µs of CPU end to end, and 2 vCPU ÷ 77 µs is about 26,000 a second in theory (our arithmetic). The best measured run reached about 22,200, and there the databases, not the API, were the limit.',
        'Promotional SMS may go out only 10:00–21:00: 100 crore in 11 hours needs 25,253 a second (our arithmetic), above one server. A second server is not built, and a bigger one has not been measured.'],
      refs: ['documentation/rcs-scale-2026-12-20/capacity-500-crore.md', 'documentation/throughput-study/hundred-crore.md'] },

    { title: 'What each piece must become for 100 crore', short: 'Build list', tag: 'Insight',
      show: ['users', 'hooks', 'nginx', 'api', 'smsc', 'node2', 'rcs', 'pg', 'ch', 'redis', 'disk'],
      focus: ['nginx', 'api', 'smsc', 'node2', 'rcs', 'ch'],
      stats: { where: 'nginx to ClickHouse', carries: '8 items to build', breaks: { v: 'RCS webhooks first', tone: 'bad' } },
      flows: [
        { path: ['users', 'nginx', 'api'], kind: 'msg', n: 2 },
        { path: ['api', 'smsc'], kind: 'msg', n: 2, delay: 0.4 },
        { path: ['api', 'rcs'], kind: 'msg', n: 1, delay: 0.7 },
        { path: ['hooks', 'nginx', 'api', 'ch'], kind: 'dlr', n: 1, delay: 1.1 },
      ],
      pills: [
        { at: [4.5, 7.5, 0], text: 'batch RCS settlement', icon: 'search', warn: true },
        { at: 'node2', text: 'or a measured bigger box', icon: 'server', small: true },
      ],
      changed: [
        { sign: '+', text: 'RCS: batched webhooks, limiter, accounts' },
        { sign: '+', text: 'SMS: bigger windows, smarter receipts' },
        { sign: '+', text: 'Platform: second server, bulk send API' },
      ],
      body: ['RCS first: settle webhooks by carrier and ref, batched through <code>message_refs</code>, as SMPP receipts already are; add a per-account rate limiter with retry and backoff on 429 and 503; hold several accounts per carrier behind a router. At nginx, exempt or raise the carrier-webhook limit.',
        'SMS: a bigger window per bind and a bind choice weighted by TPS; handle intermediate receipts (ACCEPTD, ENROUTE) and receipts for each segment.',
        'For everyone: a second server, or a measured bigger one, for promotional peaks, and a bulk send endpoint for API customers.'],
      idea: 'None of the eight items is in Redis or the disk. The gaps sit at the edges: nginx, the carrier links, RCS settlement and the one machine.',
      refs: ['documentation/throughput-study/hundred-crore.md', 'internal/store/messages.go::FindMessageByCarrierRef'] },
  ],
});
