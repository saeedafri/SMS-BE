/* ---------------------------------------------------------------- Each technology at 100 crore

   Written from documentation/throughput-study/hundred-crore.md §2, §8 and §10, then brought up
   to `b597a22` (the commit production runs, 21 Dec 2026) from
   documentation/throughput-study/architecture-and-tests.md, which wins where they differ. The
   what and why of each piece is in 'tech-stack' (lessons/platform.js); Kafka in depth is in
   'kafka-and-nodes'. This lesson is about load: where each piece sits, what it carries
   (measured, or our arithmetic, labelled as such) and where it breaks.

   left      customers [-0.5,6] and carrier webhooks [-0.5,2] → nginx [3.5,6]
   middle    control-api [8,6]; Kafka (merged, off in production) [8,1.5] behind it, shown only in its step
   right     operator SMSC [13,-0.5] over SMPP; second server (process split not built) [12.5,3]; RCS vendors [12.5,6.5]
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
    { text: 'How RCS is paced per account and settled in batches', at: 6 },
    { text: 'Kafka (merged, off), 2 vs 4 vCPU, and what is left to build', at: 9 },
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
      { id: 'kafka', kind: 'block', at: [8, 1.5], tone: 'slate', icon: 'layers', label: 'Kafka', sub: 'off in prod', size: 1.6, height: 0.9 },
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
      { id: 'inflight', from: [10.8, 8.3], to: [13.4, 8.3], label: 'in flight per account' },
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
      body: ['100 crore messages over 24 hours is 11,574 a second, every second (our arithmetic). Each one passes the door, the Go process, the disk, a bind or an HTTPS call, Postgres for money and ClickHouse for the record; each API send also passes a Redis counter (campaign messages are not counted).',
        'This lesson takes the pieces in that order. For each: where it runs, how much it carried in a measured run, and what gives way first.',
        'Every measured rate here comes from a copy of production (2, 4 or 8 vCPU) on the team’s Mac, talking to a simulated operator or carrier. None ran on the production server itself, and none is a rate of messages delivered to handsets.'],
      idea: 'A pipeline is as fast as its slowest piece. The job is to find which piece that is, per channel.',
      refs: ['documentation/throughput-study/hundred-crore.md', 'documentation/throughput-study/architecture-and-tests.md', 'documentation/throughput-study/REPORT.md'] },

    { title: 'nginx: the door does not limit API keys', short: 'nginx', tag: 'How it works',
      show: ['users', 'hooks', 'nginx', 'api'],
      focus: ['users', 'hooks', 'nginx'], hot: ['nginx'],
      stats: { where: 'host, the only door', carries: { v: 'API keys: no cap', tone: 'good' }, breaks: { v: 'webhooks: 2,000/s per IP', tone: 'bad' } },
      flows: [
        { path: ['users', 'nginx', 'api'], kind: 'msg', n: 3 },
        { path: ['hooks', 'nginx', 'api'], kind: 'dlr', n: 2, delay: 0.4 },
        { path: ['hooks', 'nginx'], kind: 'fail', n: 1, delay: 1.2, label: '429' },
      ],
      pills: [
        { at: 'users', text: 'sk_ key: no nginx limit', icon: 'key' },
        { at: 'hooks', text: '2,000/s per IP, own zone', icon: 'gauge' },
      ],
      changed: [
        { sign: '+', text: 'Bearer sk_live_ / sk_test_: no outer brake' },
        { sign: '~', text: 'Carrier webhooks: own zone, 2,000/s per address' },
        { sign: '~', text: 'Other requests with no key: 30/s per address' },
      ],
      body: ['<span class="term">nginx</span> on the host ends TLS and passes each request to the API. A request carrying an API key gets no outer limit: one customer sending crores comes from a few addresses, and the API limits keys itself.',
        'Carrier webhooks have their own zone: 2,000 a second per source address, burst 4,000, no connection cap, answered 429 above that. Other requests with no key get 30 a second per address, burst 60.',
        'Under the old 30 a second, all of Jio’s 38 listed webhook addresses together could post only about 1,140 a second (our arithmetic). The config sizes 2,000 per address to what one Relay node absorbs (a design note, not a measurement); it must rise with the nodes behind nginx.'],
      refs: ['deploy/nginx/relay-api.conf::relay_carrier_webhooks', 'deploy/nginx/relay-api.conf::relay_api_limit_key', 'deploy/nginx/relay-api.conf::relay_api_by_key', 'deploy/nginx/relay-api.conf::limit_req_status', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'control-api: one Go process, measured', short: 'Go process', tag: 'Numbers',
      show: ['users', 'nginx', 'api', 'smsc'],
      focus: ['api', 'smsc'], hot: ['api'],
      stats: { where: 'Docker, one server', carries: { v: '14,580–22,280 msg/s', tone: 'good' }, breaks: { v: '~26,700/s, 2 or 4 vCPU', tone: 'bad' } },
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
        { sign: '+', text: 'One campaign 14,580/s, ten 22,196–22,280/s' },
        { sign: '+', text: 'API at 6,000/s: 0 errors, p50 39 ms' },
        { sign: '~', text: '32 binds 25,951–26,703/s; 4 vCPU 26,709/s' },
      ],
      body: ['The hardening branch, now merged into the live <code>b597a22</code>, sent 14,580 messages a second for one campaign and 22,196–22,280 for ten over 8 binds, on a 2-vCPU copy of production with a fake operator answering in 30 ms. The earlier <code>d0828a9</code> run gave 10,736 and 18,694.',
        'With 32 binds it reached 25,951–26,703 a second, and 4 vCPU gave 26,709: no more. 22,280 a second is about 192 crore a day (our arithmetic), if the routes keep up.',
        'The single-message API is now clean at 6,000 a second: 0 errors, p50 39 ms, p99 235 ms. In the earlier run only 156,798 of 240,000 sends reached the operator.'],
      idea: 'One campaign used to be slow because a page went to each bind in turn. Now every bind gets its share at once.',
      refs: ['cmd/control-api/main.go::run', 'internal/connector/smpp.go::SMPPRouter.Submit', 'documentation/throughput-study/architecture-and-tests.md', 'documentation/hardening-2026-12-20/REPORT.md', 'documentation/rcs-scale-2026-12-20/capacity-500-crore.md', 'documentation/throughput-study/REPORT.md'] },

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
        { sign: '+', text: 'RCS webhooks: synced before the 200' },
      ],
      body: ['Each accepted API send is written to the <span class="term">send journal</span> and synced with everything accepted in the same couple of milliseconds, then the caller is answered. Each SMPP receipt and RCS webhook is appended to the receipt log and synced in a group before the carrier gets its acknowledgement or 200.',
        'Grouping is what makes this affordable: one fsync covers many messages, not one each.',
        'Every <code>submit_sm</code> asks for a receipt, so about one comes back per segment: at 100 crore single-segment SMS a day, 11,574 a second on average, more for longer messages (our arithmetic). There is no separate measurement of the disk alone.'],
      idea: 'Before the receipt log, a hard kill at 7,000 a second lost 60,577 receipts that were still only in memory.',
      refs: ['internal/sending/send_journal.go::SendJournal', 'internal/sending/receipt_log.go::ReceiptLog', 'internal/api/carrier_webhooks.go::Server.queueRCSDelivery', 'documentation/throughput-study/architecture-and-tests.md'] },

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
        'The measured runs used 8 or 32 binds with window 100 and <code>max_tps</code> 12,500: Relay’s ceiling, not a real route’s. Production’s default window is 10.'],
      idea: 'Ask an operator for its window as well as its TPS. A 500 TPS bind with window 10 carries 90 campaign segments a second at a 100 ms round trip.',
      refs: ['internal/connector/smpp.go::tokenInterval', 'internal/connector/smpp.go::bulkWindow', 'db/migrations/00039_operator_connections.sql::window_size'] },

    { title: 'RCS over HTTPS: paced per account, retried on 429', short: 'HTTPS', tag: 'How it works',
      show: ['api', 'rcs', 'inflight'],
      focus: ['api', 'rcs', 'inflight'], hot: ['rcs'],
      stats: { where: 'HTTPS, in the process', carries: { v: '~8,150 sends/s (sim)', tone: 'good' }, breaks: { v: 'the account’s TPS', tone: 'bad' } },
      flows: [
        { path: ['api', 'rcs'], kind: 'msg', n: 4 },
        { path: ['rcs', 'api'], kind: 'ok', n: 2, delay: 0.5 },
        { path: ['rcs', 'api'], kind: 'fail', n: 1, delay: 1.1, label: '429' },
        { path: ['api', 'rcs'], kind: 'msg', n: 1, delay: 1.7 },
      ],
      pills: [
        { at: 'rcs', text: 'paced at max_tps', icon: 'gauge' },
        { at: 'api', text: '429: back off, retry', icon: 'refresh', small: true },
      ],
      changed: [
        { sign: '+', text: 'Token bucket per account at its max_tps' },
        { sign: '+', text: 'In flight per account: TPS × round trip × 1.5' },
        { sign: '~', text: '429: retried with backoff, not refunded' },
      ],
      body: ['RCS goes out as one HTTPS request per message, over one shared keep-alive client. Production uses the paced router: each carrier account has a token bucket at its contracted <code>max_tps</code>; unset, Airtel gets 40, Jio 200, others go unpaced. With <code>RCS_VENDOR</code> set, a single gateway sends unpaced instead (production sets neither).',
        'In flight is counted per account, shared by all campaigns, OTP first: TPS × measured round trip × 1.5, from 4 to 2,048, or 512 unpaced. A 429 is retried, 250 ms doubling to 30 s or the carrier’s Retry-After, until 6 hours after creation or the TTL.',
        'Against a fake carrier answering in 50 ms, ten campaigns sent 8,143–8,185 a second on the 2-vCPU OrbStack VM (no Kafka). Paced at 300 TPS, a run held 299 a second; at 40, never over 39 (measured). The limiter is per process: two nodes would each send the full TPS.'],
      idea: 'The account’s own limiter is now the brake, not the carrier’s 429s. Set max_tps to what the carrier granted.',
      refs: ['internal/connector/rcs_http.go::rcsHTTP', 'internal/connector/rcs_http.go::newRCSClient', 'internal/connector/rcs_limiter.go::DefaultRCSRate', 'internal/connector/rcs_slots.go::inFlightFor', 'internal/connector/rcs_account.go::rcsRetryHorizon', 'db/migrations/00104_rcs_connection_rate.sql', 'internal/connector/rcs_router.go::RCSRouter', 'internal/platform/config/config.go::RCSVendor', 'documentation/throughput-study/architecture-and-tests.md'] },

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
        { sign: '+', text: '~11 µs a message; 0.26 cores on the RCS twin' },
        { sign: '+', text: 'Refunded once: message_releases, pending_holds' },
        { sign: '~', text: 'Growth: webhook_events, idempotency_keys' },
      ],
      body: ['<span class="term">Postgres</span> holds the money: one <code>charge</code> hold per 500-message campaign page or 1,000-message API batch, about 0.7 B a message (measured), and <code>refund</code> rows for failures. It costs about 11 µs of CPU a message; on the RCS twin it used 0.26 of 1.85 busy cores.',
        'Refunds are idempotent: each refunded message gets one <code>message_releases</code> row, so a crash and retry cannot refund twice. A page’s hold is noted in <code>pending_holds</code> until its rows land, and given back if they never do.',
        'The risk is size, not the ledger: for tenants that use them, a <code>webhook_events</code> row (~750 B) and an <code>idempotency_keys</code> row (~300 B) add about 1 KB a message (estimates), up to ~1 TB a day at 100 crore (our arithmetic, an upper bound).'],
      refs: ['internal/store/wallet.go', 'internal/store/holds.go::ReleaseHolds', 'db/migrations/00098_refund_once.sql::message_releases', 'db/migrations/00098_refund_once.sql::pending_holds', 'documentation/throughput-study/architecture-and-tests.md', 'documentation/throughput-study/STORAGE-DESIGN.md', 'documentation/rcs-scale-2026-12-20/capacity-500-crore.md'] },

    { title: 'ClickHouse: the biggest database cost per message', short: 'ClickHouse', tag: 'Numbers',
      show: ['hooks', 'nginx', 'api', 'ch'],
      focus: ['hooks', 'api', 'ch'], hot: ['ch'],
      stats: { where: 'container, one copy', carries: '36 µs, ~165 B a msg', breaks: { v: 'disk: 115–165 GB/day', tone: 'bad' } },
      flows: [
        { path: ['api', 'ch'], kind: 'ok', n: 3 },
        { path: ['hooks', 'nginx', 'api', 'ch'], kind: 'dlr', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'ch', text: 'ZSTD: ~165 B SMS', icon: 'database' },
        { at: 'hooks', text: 'settled in batches', icon: 'layers', small: true },
      ],
      changed: [
        { sign: '+', text: '~36 µs of CPU a message: most of any store' },
        { sign: '~', text: 'ZSTD merged: ~165 B SMS, 115–127 B RCS' },
        { sign: '+', text: 'RCS webhooks settled in batches, per server' },
      ],
      body: ['<span class="term">ClickHouse</span> takes about 36 µs of CPU a message, the biggest database cost (measured); on the RCS twin it used 0.57 of 1.85 busy cores. With ZSTD on every column, now merged, it stores about 165 bytes per SMS and 115–127 bytes per RCS message (measured).',
        'At 100 crore a day that is 115–165 GB a day (our arithmetic), more than the production disk’s 56 GB free. The one-at-a-time RCS settler is gone; per-server settling is now the RCS limit.',
        'Each webhook is appended to the receipt log, answered 200 once on disk, then settled in batches like SMS receipts. On the <code>e2f1784</code> twin, 1 crore settled at 2,396–3,034 a second per round, 0 errors; a newer run (likely <code>b597a22</code>), not yet written up, reached 3,353–4,676 (measured).'],
      idea: 'Before batching, one settler took RCS webhooks one at a time, at about 30 to 50 a second: only 13 to 21 lakh RCS messages a day.',
      refs: ['internal/store/message_writer.go::MessageWriter', 'db/clickhouse/015_zstd_codecs.sql', 'internal/api/carrier_webhooks.go::Server.queueRCSDelivery', 'internal/sending/receipt_log.go::ReceiptLog', 'documentation/throughput-study/architecture-and-tests.md', 'documentation/hardening-2026-12-20/storage-fixes.md', 'documentation/rcs-real-capacity/REPORT.md'] },

    { title: 'Kafka: built and merged, off in production', short: 'Kafka', tag: 'Case',
      show: ['nginx', 'api', 'kafka', 'disk'],
      focus: ['api', 'kafka', 'disk'], hot: ['kafka'],
      stats: { where: 'internal/bus, off', carries: { v: 'nothing in production', tone: 'bad' }, breaks: 'n/a' },
      flows: [
        { path: ['api', 'disk'], kind: 'ok', n: 2 },
        { path: ['api', 'kafka'], kind: 'ok', n: 1, delay: 0.9 },
      ],
      pills: [
        { at: 'kafka', text: 'off: BUS_DRIVER=local', icon: 'ban', warn: true },
        { at: 'disk', text: 'does its job today', icon: 'disk', small: true },
      ],
      changed: [
        { sign: '+', text: 'On main: one Bus, local and Kafka adapters' },
        { sign: '~', text: 'If on: a copy of each settled message, unread' },
        { sign: '-', text: 'Node roles and bind leases refused at boot' },
      ],
      body: ['Kafka support is merged: one <code>Bus</code> interface with an in-memory adapter and a Kafka adapter. Production runs no Kafka; nothing sets <code>BUS_DRIVER</code>, so it stays <code>local</code>. For one process, the send journal and the receipt log still do a broker’s job.',
        'With <code>BUS_DRIVER=kafka</code> and <code>BUS_SHADOW_PUBLISH=true</code>, Kafka gets only a shadow copy of each settled message, without number or text, and nothing reads it. Node roles are refused at boot, so one node still owns every bind and RCS account.',
        'On the RCS twin with Kafka on, it used 0.14 of 1.85 busy cores. The lesson on Kafka and nodes explains it in depth.'],
      idea: 'Kafka would not make one server faster. It matters only once there are several processes to share work between.',
      refs: ['internal/bus/bus.go::Catalogue', 'internal/bus/shadow.go::Shadow', 'cmd/control-api/multinode.go::startMultinode', 'internal/platform/config/multinode.go::loadMultinode', 'deploy/multinode/RUNBOOK.md', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'One server: measured on 2 and 4 vCPU, and its disk', short: 'One server', tag: 'Case',
      show: ['users', 'nginx', 'api', 'node2', 'pg', 'ch', 'host'],
      focus: ['api', 'node2', 'pg', 'ch', 'host'], hot: ['node2'],
      stats: { where: '2 and 4 vCPU copies', carries: { v: '1,500–2,100/s a core', tone: 'good' }, breaks: { v: 'SMS flat at ~26,700/s', tone: 'bad' } },
      flows: [
        { path: ['users', 'nginx', 'api'], kind: 'msg', n: 2 },
        { path: ['api', 'ch'], kind: 'ok', n: 2, delay: 0.6 },
        { path: ['api', 'pg'], kind: 'money', n: 1, delay: 0.9 },
      ],
      pills: [
        { at: 'node2', text: 'process split not built', icon: 'x', warn: true },
        { at: 'api', text: 'API 0.52 of 1.85 cores', icon: 'cpu', small: true },
      ],
      changed: [
        { sign: '+', text: 'SMS ~26,700/s on 2 and 4 vCPU alike' },
        { sign: '+', text: 'RCS 4 vCPU / 16 GB: 4,252 settled/s' },
        { sign: '-', text: 'Disk: 56 GB free; 100 crore writes 115–165 GB' },
      ],
      body: ['Everything shares one machine. SMS reached about 26,700 a second on 2 vCPU and 26,709 on 4: more cores did not help, because the work in flight and the databases on one box set the limit. Thirty campaigns on 8 vCPU made Postgres the bottleneck, at 13,157.',
        'RCS grew with cores. On the <code>e2f1784</code> twin with Kafka on: 2,396–3,034 settled a second on 2 vCPU (API 0.52, ClickHouse 0.57, Postgres 0.26, Kafka 0.14 of 1.85 busy cores), 4,252 on 4. That is ~1,500–1,600 a busy core, with test contacts created each campaign; a newer run (3,185/s end to end) implies ~2,100.',
        'More boxes need the process split, which is not built: 100 crore RCS needs about 3–5 two-vCPU boxes (our arithmetic). The disk limits too: 99 GB, 56 GB free, against 115–165 GB a day. No load test has run on the production server.'],
      idea: 'More cores in one box help little. More boxes need the process split, and that is when Kafka starts to matter.',
      refs: ['documentation/throughput-study/architecture-and-tests.md', 'documentation/rcs-real-capacity/REPORT.md', 'documentation/rcs-scale-2026-12-20/capacity-500-crore.md', 'documentation/throughput-study/hundred-crore.md'] },

    { title: 'What each piece must become for 100 crore', short: 'Build list', tag: 'Insight',
      show: ['users', 'hooks', 'nginx', 'api', 'smsc', 'node2', 'rcs', 'pg', 'ch', 'redis', 'disk'],
      focus: ['api', 'smsc', 'node2', 'ch', 'disk'],
      stats: { where: 'binds, server, disk', carries: '7 items still to build', breaks: { v: 'one box, one disk', tone: 'bad' } },
      flows: [
        { path: ['users', 'nginx', 'api'], kind: 'msg', n: 2 },
        { path: ['api', 'smsc'], kind: 'msg', n: 2, delay: 0.4 },
        { path: ['api', 'rcs'], kind: 'msg', n: 1, delay: 0.7 },
        { path: ['hooks', 'nginx', 'api', 'ch'], kind: 'dlr', n: 1, delay: 1.1 },
      ],
      pills: [
        { at: [4.5, 7.5, 0], text: 'RCS fixes: done', icon: 'check' },
        { at: 'node2', text: 'process split: to build', icon: 'server', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'Done: RCS batching, limiter, accounts, nginx' },
        { sign: '~', text: 'SMS: windows per operator, TPS-weighted binds' },
        { sign: '~', text: 'Platform: process split, storage, bulk API' },
      ],
      body: ['Done since the first study: RCS webhooks settled in batches; a rate limiter per RCS account, with retry on 429; several accounts per carrier; the carrier-webhook zone at nginx; and Kafka adapters, off.',
        'Still to build for SMS: windows set per operator, binds chosen by TPS, and receipts for each segment. Intermediate receipts (ACCEPTD, ENROUTE) and Airtel’s <code>BILLING_CATEGORY_UPDATE</code> are handled.',
        'For everyone: the process split, so several nodes share the work; storage beyond one 99 GB disk; and a bulk send endpoint for API customers.'],
      idea: 'What is left sits in the SMS links, the one machine and its one disk. RCS settlement and the webhook door are no longer the gaps.',
      refs: ['documentation/throughput-study/architecture-and-tests.md', 'documentation/throughput-study/hundred-crore.md', 'internal/connector/smpp_window.go', 'deploy/multinode/RUNBOOK.md'] },
  ],
});
