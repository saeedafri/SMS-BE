/* Isometric review build: one lesson, "Sending one message".
   Text is the fact-checked 'send-one' lesson from ../lessons/send.js; the scene is laid out
   for the isometric floor described in CONTRACT.md.

   Floor layout (screen x grows with gx - gy, screen y with gx + gy):

     back        hotcache [0,4.6] ⇠ handler;  pg [4.4,0.2];  sendone [8.8,0.2] · lane "sends in flight"
     main row    apiclient [0,9] → nginx [4.4,9] → handler [4.4,4.6] → send [8.8,4.6] → coalescer [13.2,4.6]
     front       redis [8.8,9] · lane "1 s window";  lane "retries" in front of the customer

   Nodes sit on a 4.4-tile lattice so no block, label or callout touches a neighbour; wires run
   along the floor axes. */
RELAY.lesson({
  id: 'send-one', chapter: 'send', order: 1, title: 'Sending one message', minutes: 8, level: 'Beginner',
  summary: 'POST /v1/messages from the first byte to the 202: who is calling, retries, scopes, rate limits, and the hand-off to the send pipeline.',
  learn: [
    { text: 'What the idempotency key protects, and what it does not', at: 2 },
    { text: 'Why the sender is read before the scope check', at: 3 },
    { text: 'How the per-tenant send rate and daily ceiling work', at: 4 },
    { text: 'Why a refusal is a 202, and where that breaks today', at: 7 },
  ],
  stats: [
    { id: 'code', label: 'HTTP', icon: 'globe' },
    { id: 'status', label: 'Status', icon: 'inbox' },
    { id: 'stage', label: 'Check', icon: 'filter' },
  ],

  scene: {
    label: 'POST /v1/messages inside the API',
    nodes: [
      { id: 'apiclient', kind: 'server', at: [0, 9], tone: 'slate', icon: 'key', label: 'Customer\nserver', sub: 'API key' },
      { id: 'nginx', kind: 'block', at: [4.4, 9], tone: 'sand', icon: 'shield', label: 'nginx', sub: 'TLS, :443' },
      { id: 'handler', kind: 'block', at: [4.4, 4.6], tone: 'blue', icon: 'cpu', label: 'SendMessage', sub: 'internal/api' },
      { id: 'hotcache', kind: 'block', at: [0, 4.6], tone: 'green', icon: 'bolt', label: 'HotCache', sub: '2 s cache', size: 1.6, height: 0.8 },
      { id: 'pg', kind: 'db', at: [4.4, 0.2], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'replays, caps' },
      { id: 'redis', kind: 'db', at: [8.8, 9], tone: 'rose', icon: 'gauge', label: 'Redis', sub: 'send rate' },
      { id: 'send', kind: 'block', at: [8.8, 4.6], tone: 'blue', icon: 'send', label: 'Service.Send', sub: 'send pipeline' },
      { id: 'coalescer', kind: 'block', at: [13.2, 4.6], tone: 'mint', icon: 'layers', label: 'Coalescer', sub: 'batches sends' },
      { id: 'sendone', kind: 'block', at: [8.8, 0.2], tone: 'slate', icon: 'filter', label: 'sendOne', sub: 'no coalescer', size: 1.4, height: 0.8 },
    ],
    wires: [
      { id: 'w-client-nginx', from: 'apiclient', to: 'nginx', via: [] },
      { id: 'w-nginx-handler', from: 'nginx', to: 'handler', via: [] },
      { id: 'w-handler-hotcache', from: 'handler', to: 'hotcache', via: [], dash: true },
      { id: 'w-handler-pg', from: 'handler', to: 'pg', via: [] },
      { id: 'w-handler-redis', from: 'handler', to: 'redis', via: [[6.6, 4.6], [6.6, 9]], dash: true },
      { id: 'w-handler-send', from: 'handler', to: 'send', via: [] },
      { id: 'w-send-coalescer', from: 'send', to: 'coalescer', via: [] },
      { id: 'w-send-sendone', from: 'send', to: 'sendone', via: [], dash: true },
    ],
    lanes: [
      { id: 'retries', from: [-1, 11.6], to: [2.6, 11.6], label: 'retries after a timeout' },
      { id: 'window', from: [11.2, 7.4], to: [11.2, 10.6], label: '1 s window, first send' },
      { id: 'inflight', from: [10.8, 1.4], to: [13.4, 1.4], label: 'sends in flight' },
    ],
  },

  steps: [
    { title: 'One message, and the caller will retry', short: 'The problem', tag: 'Problem',
      show: ['apiclient', 'nginx', 'handler', 'retries'],
      focus: ['apiclient', 'handler', 'retries'],
      stats: { code: '–', status: '–', stage: 'None yet' },
      flows: [
        { path: ['apiclient', 'nginx', 'handler'], kind: 'msg', n: 1, once: true },
        { path: ['apiclient', 'nginx', 'handler'], kind: 'msg', n: 1, once: true, delay: 1.4, label: 'retry' },
      ],
      pills: [
        { at: 'apiclient', text: 'times out, retries', icon: 'refresh' },
        { at: 'handler', text: 'retry = 2nd charge?', icon: 'coin', warn: true },
      ],
      changed: [
        { sign: '+', text: 'A customer’s server calls POST /v1/messages' },
        { sign: '+', text: 'Its HTTP client retries after a timeout' },
      ],
      body: ['A customer’s server sends an order update with <code>POST /v1/messages</code>. Its HTTP client times out after a few seconds and retries. Without protection, the retry is a second message and a second charge, and nothing ties the two together.',
        'The handler has to answer fast, refuse fairly, and apply exactly the rules a campaign send applies.'],
      idea: 'The single-send API and campaigns share one gate, one outcome rule and one ledger. A send API that relaxed one check is how a suppressed contact eventually gets messaged.' },

    { title: 'Who is calling', short: 'Caller', tag: 'How it works',
      show: ['apiclient', 'nginx', 'handler', 'retries'],
      focus: ['apiclient', 'nginx', 'handler'], hot: ['handler'],
      stats: { stage: 'Identity' },
      flows: [{ path: ['apiclient', 'nginx', 'handler'], kind: 'msg', n: 1, once: true }],
      pills: [
        { at: 'handler', text: 'no identity: 401', icon: 'lock', warn: true },
        { at: 'apiclient', text: 'API key as bearer', icon: 'key' },
      ],
      changed: [
        { sign: '+', text: 'Bearer token resolved to an identity' },
        { sign: '~', text: 'Scope checked by the handler, not the router' },
      ],
      body: ['By the time <code>SendMessage</code> runs, the router has already resolved the bearer token to an identity: an API key or a dashboard session. No identity is 401 “Send an API key as a bearer token, or sign in.” No JSON body is 422.',
        'This is the one route where a key’s scope is checked by the handler rather than the router, because the scope depends on the sender’s channel.',
        'It does not mark a send as a one-time code: no bind priority, and its text is journaled and stored like any message. Login codes belong on the Verify API, which sets both.'],
      refs: ['internal/api/messages.go::Server.SendMessage', 'internal/api/identity.go::identityFrom', 'internal/api/key_scopes.go::scopeCheckedByHandler', 'internal/api/verify.go'] },

    { title: 'The idempotency key', short: 'Idempotency', tag: 'Key idea',
      show: ['apiclient', 'nginx', 'handler', 'retries', 'pg'],
      focus: ['handler', 'pg'], hot: ['handler'],
      stats: { stage: 'Idempotency' },
      flows: [{ path: ['handler', 'pg'], kind: 'ok', n: 1, once: true }],
      pills: [
        { at: 'pg', text: 'claimed before the send', icon: 'key' },
        { at: 'handler', text: 'other body: 422', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '~', text: 'Idempotency-Key claimed before anything else' },
        { sign: '+', text: 'Bound to a hash of the body' },
        { sign: '+', text: 'In flight: wait, then replay its answer' },
      ],
      body: ['If the request carries an <code>Idempotency-Key</code> header, Relay claims it before anything else observable happens: a row holding a SHA-256 of the body and no answer yet. A key that already has an answer returns the stored 202: neither the wallet nor the carrier hears about it.',
        'A key still in flight is waited on, up to 60 s (then 429 <code>idempotency_key_in_use</code>), then replayed. The same key with a different body is 422. Once claimed, the send runs detached from the client’s context, so a hang-up cannot skip saving the answer. Test and live keys live apart; keys are purged after 24 hours.'],
      refs: ['internal/store/idempotency.go::ClaimIdempotencyKey', 'internal/api/messages.go::Server.claimSendKey', 'internal/api/messages.go::idempotentSendWait=2 * sending.CoalesceTimeout', 'internal/api/messages.go::sendKeyScope', 'internal/api/idempotency_purge.go::sendKeyRetention=24*time.Hour', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'Sender first, then scope', short: 'Sender, scope', tag: 'How it works',
      show: ['apiclient', 'nginx', 'handler', 'retries', 'pg', 'hotcache'],
      focus: ['handler', 'hotcache'], hot: ['hotcache'],
      stats: { stage: 'Sender and scope' },
      flows: [{ path: ['handler', 'hotcache'], kind: 'ok', n: 1, once: true }],
      pills: [
        { at: 'hotcache', text: 'sender row, 2 s', icon: 'clock' },
        { at: 'handler', text: 'no send:sms → 403', icon: 'lock', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Sender read through the 2 s hot cache' },
        { sign: '+', text: 'send:sms or send:rcs scope, else 403' },
        { sign: '~', text: 'Sender before scope: no 403/404 leak' },
      ],
      body: ['<code>to</code> and <code>body</code> must be non-empty (422). The sender is read through the 2-second hot cache, the same read the send path makes microseconds later. An unknown sender id is 422.',
        'Then the scope: a key needs <code>send:sms</code> or <code>send:rcs</code> for the sender’s channel, or it gets 403. Those are the only send scopes today, so keys cannot send WhatsApp or email. The sender is read first because a key must not learn which sender ids exist by watching 403 turn into 404.'],
      refs: ['internal/store/hotcache.go::CachedSenderID', 'internal/api/messages.go::sendScopeFor', 'internal/api/key_scopes.go::apiScopeCatalogue'] },

    { title: 'The per-tenant send rate', short: 'Send rate', tag: 'How it works',
      show: ['apiclient', 'nginx', 'handler', 'retries', 'pg', 'hotcache', 'redis', 'window'],
      focus: ['handler', 'redis', 'window'], hot: ['redis'],
      stats: { stage: 'Rate limit' },
      flows: [{ path: ['handler', 'redis'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'redis', text: 'relay:sendrate:…', icon: 'gauge' },
        { at: [10.75, 6.75, 0], text: '25,000/s live · 20 test', icon: 'clock', small: true },
      ],
      changed: [
        { sign: '+', text: 'One Redis counter per tenant and environment' },
        { sign: '~', text: 'Window starts at the first send, not the clock' },
        { sign: '~', text: 'Redis down: the send is allowed' },
      ],
      body: ['<code>allowSend</code> counts sends in Redis per tenant and environment: a customer’s keys of one environment share a budget, and dashboard sessions count in a bucket of their own. Live keys get <code>SEND_RATE_PER_SECOND</code>, 25,000 a second by default; test keys get 20.',
        'The one-second window starts at the tenant’s first send, not on the clock. Clock-aligned windows split a burst across two counters: thirty sends in half a second once landed 15/15 either side of a boundary and none was refused. Redis down means the send is allowed.'],
      refs: ['internal/api/send_ratelimit.go::Server.allowSend', 'internal/api/send_ratelimit.go::testBurst=20', 'internal/api/send_ratelimit.go::sendRateWindow=time.Second'] },

    { title: 'The daily ceiling', short: 'Send cap', tag: 'How it works',
      show: ['apiclient', 'nginx', 'handler', 'retries', 'pg', 'hotcache', 'redis', 'window'],
      focus: ['handler', 'pg', 'hotcache'], hot: ['pg'],
      stats: { stage: 'Daily ceiling' },
      flows: [
        { path: ['handler', 'hotcache'], kind: 'ok', n: 1, once: true },
        { path: ['handler', 'pg'], kind: 'ok', n: 1, once: true, delay: 0.6 },
      ],
      pills: [
        { at: 'hotcache', text: '“uncapped” remembered', icon: 'check' },
        { at: 'pg', text: 'over ceiling: 429', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Operator-set daily ceiling, read per send' },
        { sign: '~', text: 'Same 429 as the rate limit, no number named' },
      ],
      body: ['An operator can set a daily ceiling on a tenant’s volume. Most tenants have none, and “uncapped” is remembered in the hot cache so they pay no Postgres read for it. A capped tenant is read every time, but nothing is reserved, so concurrent sends can overshoot by the number in flight.',
        'Over the ceiling is the same 429 the rate limit gives, without naming a number: the ceiling is the platform’s to set, not the customer’s to read. An unreadable ceiling lets the send through. OTP verification never checks it.'],
      refs: ['internal/api/send_cap.go::Server.admitUnderSendCap', 'internal/store/send_cap.go::ReadSendAllowance'] },

    { title: 'Into the pipeline', short: 'Service.Send', tag: 'How it works',
      show: ['apiclient', 'nginx', 'handler', 'retries', 'pg', 'hotcache', 'redis', 'window', 'send', 'coalescer', 'sendone', 'inflight'],
      focus: ['handler', 'send', 'coalescer', 'sendone', 'inflight'], hot: ['send'],
      stats: { stage: 'Service.Send' },
      flows: [{ path: ['handler', 'send', 'coalescer'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'send', text: 'sk_test_ → test mode', icon: 'key' },
        { at: 'handler', text: 'no send path: 422', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Service.Send hands it to the Coalescer' },
        { sign: '+', text: 'Batched with every other send in flight' },
        { sign: '~', text: 'No coalescer running: sendOne, same rules' },
      ],
      body: ['Without ClickHouse or a connector there is no send path, and the handler answers 422 “Sending is not available on this deployment.” Otherwise it calls <code>Service.Send</code>, marking the send as test mode when the key is <code>sk_test_</code>.',
        '<code>Service.Send</code> hands the message to the <span class="term">Coalescer</span>, which batches it with every other send in flight. With no coalescer running, <code>sendOne</code> runs the same rules on one message.'],
      refs: ['internal/api/campaigns.go::Server.sendingService', 'internal/sending/service.go::Service.Send', 'internal/sending/service.go::Service.sendOne', 'internal/api/campaigns.go::Server.StartSendCoalescer'] },

    { title: 'Usually a 202', short: '202', tag: 'Insight',
      show: ['apiclient', 'nginx', 'handler', 'retries', 'pg', 'hotcache', 'redis', 'window', 'send', 'coalescer', 'sendone', 'inflight'],
      focus: ['apiclient', 'nginx', 'handler', 'send'], hot: ['apiclient'],
      stats: { code: { v: '202', tone: 'good' }, status: 'queued' },
      flows: [{ path: ['send', 'handler', 'nginx', 'apiclient'], kind: 'ok', n: 1, once: true }],
      pills: [
        { at: 'apiclient', text: '202 queued', icon: 'check', tone: 'green' },
        { at: 'handler', text: 'some refusals: no id', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: '202 with id, status, segments, cost' },
        { sign: '~', text: 'A gate refusal is a 202 with an errorCode' },
        { sign: '~', text: 'Journal on: status says queued' },
      ],
      body: ['The answer is <code>202</code> with the message id, status, segments, cost and currency, plus an <code>errorCode</code> when refused. A gate refusal is an answer, not a failure: on the day the send API shipped, a customer sending from a pending sender got a 500 and “an unexpected error occurred”.',
        'Today not every case fits. Refusals made while planning (<code>no_rate</code> among them, a 202 since it became a refusal) or at the hold carry no message id. With the journal on, the 202 says <code>queued</code>, so a later carrier rejection shows in the log and webhooks, not here.'],
      refs: ['internal/domain/messaging/gate.go::IsRefusal', 'internal/domain/messaging/gate.go::ErrNoRate'] },

    { title: 'The retry that does not double-charge', short: 'Retry', tag: 'Case',
      show: ['apiclient', 'nginx', 'handler', 'retries', 'pg', 'hotcache', 'redis', 'window', 'send', 'coalescer', 'sendone', 'inflight'],
      focus: ['apiclient', 'handler', 'pg', 'retries'], hot: ['pg'],
      stats: { code: '202', status: 'replayed' },
      flows: [
        { path: ['apiclient', 'nginx', 'handler', 'pg'], kind: 'msg', n: 1, once: true, label: 'same key' },
        { path: ['handler', 'nginx', 'apiclient'], kind: 'ok', n: 1, once: true, delay: 1.8 },
      ],
      pills: [
        { at: 'handler', text: 'same key: stored 202', icon: 'refresh' },
        { at: 'pg', text: 'one claim, no send', icon: 'database' },
      ],
      changed: [
        { sign: '+', text: 'Same Idempotency-Key: the original 202' },
        { sign: '~', text: 'Same message id, same cost' },
        { sign: '-', text: 'No wallet hold, no carrier submit' },
      ],
      body: ['The client got its 202 but lost the response, and sends again with the same <code>Idempotency-Key</code>. The handler finds the saved answer and returns the original 202: same message id, same cost. The wallet and the carrier never hear about the retry.',
        'A retry sent while the first request is still running waits up to 60 s for its answer, then replays it; past that it gets 429 <code>idempotency_key_in_use</code>. A first request whose client hung up still saves its answer. A key reused for a different message is 422.'],
      refs: ['internal/store/idempotency.go::ClaimIdempotencyKey', 'internal/api/messages.go::Server.claimSendKey', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'A runaway loop', short: 'Rate limited', tag: 'Case',
      show: ['apiclient', 'nginx', 'handler', 'retries', 'pg', 'hotcache', 'redis', 'window', 'send', 'coalescer', 'sendone', 'inflight'],
      focus: ['apiclient', 'handler', 'redis', 'window'], hot: ['redis'],
      stats: { code: { v: '429', tone: 'bad' }, status: 'not sent' },
      flows: [{ path: ['apiclient', 'nginx', 'handler', 'redis'], kind: 'fail', n: 4 }],
      pills: [
        { at: 'redis', text: 'over budget', icon: 'gauge', warn: true },
        { at: 'apiclient', text: '429 rate_limited', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Past the budget: 429 rate_limited' },
        { sign: '-', text: 'Nothing recorded, nothing held' },
      ],
      body: ['A retry loop with no backoff, or a leaked key, would otherwise run as fast as the network allows until the wallet is empty. Past the tenant’s per-second budget, each send is answered 429 <code>rate_limited</code>, pointing at <code>GET /v1/developer/rate-limit</code>.',
        'Nothing is recorded and nothing is held: the request never reached the pipeline.'] },

    { title: 'The handler’s checks, in order', short: 'Summary', tag: 'Insight',
      show: ['apiclient', 'nginx', 'handler', 'retries', 'pg', 'hotcache', 'redis', 'window', 'send', 'coalescer', 'sendone', 'inflight'],
      focus: ['apiclient', 'nginx', 'handler', 'hotcache', 'pg', 'redis', 'send', 'coalescer', 'sendone'], hot: ['handler'],
      stats: { code: '202', status: 'queued', stage: 'All passed' },
      flows: [{ path: ['apiclient', 'nginx', 'handler', 'send', 'coalescer'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'handler', text: 'no check moves money', icon: 'wallet' },
        { at: 'coalescer', text: 'pipeline: next lessons', icon: 'send', small: true },
      ],
      changed: [
        { sign: '~', text: 'Ordered so a replay touches nothing' },
        { sign: '~', text: 'Handler: may this caller send now?' },
        { sign: '+', text: 'Pipeline: may this message go?' },
      ],
      body: ['Identity, body, idempotency key, non-empty fields, sender, scope, send rate, daily ceiling, send path available, then <code>Service.Send</code>. They are ordered so a replay touches nothing, and none of them moves money.',
        'Everything about the message itself, and the money, happens in the pipeline the next lessons follow.'],
      idea: 'The handler decides whether this caller may send now. The pipeline decides whether this message may go.' },
  ],
});

/* Lesson 2, "Batching sends". The scene is a staircase on a 4.5-tile lattice, read left to right:

     callers [-0.5,13] → Service.Send [4,13] → shard queue [4,8.5] → planMixedBatch [8.5,8.5]
       → send gate [8.5,4] → wallet hold [13,4] → Postgres [13,-0.5]

   with the other seven shards in front of Service.Send [8.5,13], the hot cache in front of the
   planner [13,8.5], tenant state behind the gate [8.5,-0.5] (read from Postgres), and the
   shard's queue as a lane leading into it from the left. */
RELAY.lesson({
  id: 'batching-sends', chapter: 'send', order: 2, title: 'Batching sends', minutes: 8, level: 'Intermediate',
  summary: 'How the Coalescer turns many unrelated API sends into one batch per tenant without adding a timer or a delay.',
  learn: [
    { text: 'Why per-round-trip work, not per-message work, was the cost', at: 0 },
    { text: 'Why one tenant always lands on one shard', at: 2 },
    { text: 'Why there is no linger timer', at: 3 },
    { text: 'What planMixedBatch resolves for each message', at: 4 },
  ],
  stats: [
    { id: 'batch', label: 'Batch size', icon: 'layers' },
    { id: 'locks', label: 'Wallet locks', icon: 'lock' },
    { id: 'queue', label: 'Waiting', icon: 'hourglass' },
  ],

  scene: {
    label: 'The Coalescer: shards, planning, gate and hold',
    nodes: [
      { id: 'callers', kind: 'crowd', at: [-0.5, 13], size: [2.6, 2], count: 10, tone: 'slate', label: 'Many callers', sub: 'concurrent sends' },
      { id: 'send', kind: 'block', at: [4, 13], tone: 'blue', icon: 'send', label: 'Service.Send', sub: 'send pipeline' },
      { id: 'shard', kind: 'block', at: [4, 8.5], tone: 'mint', icon: 'layers', label: 'Shard queue', sub: '1 of 8' },
      { id: 'shards', kind: 'block', at: [8.5, 13], tone: 'mint', icon: 'cpu', label: 'Other shards', sub: '7 more', size: 1.6, height: 0.9 },
      { id: 'plan', kind: 'block', at: [8.5, 8.5], tone: 'blue', icon: 'list', label: 'planMixedBatch', sub: 'each message' },
      { id: 'hotcache', kind: 'block', at: [13, 8.5], tone: 'green', icon: 'bolt', label: 'HotCache', sub: '2 s cache', size: 1.6, height: 0.8 },
      { id: 'gate', kind: 'block', at: [8.5, 4], tone: 'blue', icon: 'filter', label: 'Send gate', sub: 'messaging.Check' },
      { id: 'tenants', kind: 'block', at: [8.5, -0.5], tone: 'violet', icon: 'users', label: 'Tenant state', sub: 'per tenant', size: 1.6, height: 0.8 },
      { id: 'hold', kind: 'block', at: [13, 4], tone: 'mint', icon: 'wallet', label: 'Wallet hold', sub: 'one per tenant' },
      { id: 'pg', kind: 'db', at: [13, -0.5], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'wallet rows' },
    ],
    wires: [
      { id: 'w-callers-send', from: 'callers', to: 'send', via: [] },
      { id: 'w-send-shard', from: 'send', to: 'shard', via: [] },
      { id: 'w-send-shards', from: 'send', to: 'shards', via: [] },
      { id: 'w-shard-plan', from: 'shard', to: 'plan', via: [] },
      { id: 'w-plan-hotcache', from: 'plan', to: 'hotcache', via: [], dash: true },
      { id: 'w-plan-gate', from: 'plan', to: 'gate', via: [] },
      { id: 'w-tenants-gate', from: 'tenants', to: 'gate', via: [] },
      { id: 'w-pg-tenants', from: 'pg', to: 'tenants', via: [], dash: true },
      { id: 'w-gate-hold', from: 'gate', to: 'hold', via: [] },
      { id: 'w-hold-pg', from: 'hold', to: 'pg', via: [] },
    ],
    lanes: [
      { id: 'queue', from: [-0.7, 8.5], to: [1.75, 8.5], label: 'shard queue, 4,096 deep' },
    ],
  },

  steps: [
    { title: 'Every send paid for its own round trips', short: 'The problem', tag: 'Problem',
      show: ['callers', 'send', 'pg'],
      focus: ['callers', 'send', 'pg'],
      stats: { batch: '1', locks: '1 per message', queue: '–' },
      flows: [{ path: ['callers', 'send'], kind: 'msg', n: 6 }],
      pills: [
        { at: 'send', text: 'shares nothing per send', icon: 'send' },
        { at: 'pg', text: 'one lock per send', icon: 'lock', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Each API send paid for its own round trips' },
        { sign: '+', text: 'Every send queued on the same wallet row' },
      ],
      body: ['A campaign pays for one suppression query, one wallet movement and one carrier call per page of 500 recipients, because every recipient shares a sender and a body. API sends share nothing: each caller brings its own sender, body and number.',
        'So each one paid for all of that alone, and every send for a tenant queued on the same wallet row’s lock.'],
      idea: 'API sends share no context, but they share a moment. Under load dozens are in flight at once, and the cost is per round trip, not per message.',
      refs: ['internal/sending/batch.go::batchSize=500'] },

    { title: 'Collect what is already in flight', short: 'Coalescer', tag: 'Key idea',
      show: ['callers', 'send', 'pg', 'shard', 'shards', 'queue'],
      focus: ['callers', 'send', 'shard', 'shards'], hot: ['send'],
      stats: { batch: 'many' },
      flows: [{ path: ['callers', 'send', 'shard'], kind: 'msg', n: 5 }],
      pills: [
        { at: 'send', text: 'waits for its own answer', icon: 'hourglass' },
        { at: 'shard', text: 'queued sends, one batch', icon: 'layers' },
      ],
      changed: [
        { sign: '+', text: 'Service.Send queues each send and waits' },
        { sign: '+', text: 'A worker runs the queue as one batch' },
        { sign: '~', text: 'Journal on: queued once on disk and paid' },
      ],
      body: ['<code>Service.Send</code> puts each send on a queue and waits for its own answer. A worker runs the queued sends as one batch: one suppression query and one wallet movement per tenant, one carrier call per channel, two ClickHouse writes (queued, then settled).',
        'Same gate, same order, money before carrier; each caller gets its own message id and cost. With the send journal on, the default, the answer is <code>queued</code>, given once the batch is on disk and paid for.'],
      refs: ['internal/sending/coalesce.go::Coalescer', 'internal/sending/coalesce.go::Coalescer.submit', 'internal/sending/coalesce.go::NewCoalescer'] },

    { title: 'One tenant, one shard', short: 'Shards', tag: 'How it works',
      show: ['callers', 'send', 'pg', 'shard', 'shards', 'queue'],
      focus: ['send', 'shard', 'shards', 'queue'], hot: ['shard'],
      stats: { locks: '1 per tenant per batch' },
      flows: [
        { path: ['send', 'shard'], kind: 'msg', n: 3 },
        { path: ['send', 'shards'], kind: 'msg', n: 2, delay: 0.4 },
      ],
      pills: [
        { at: 'shard', text: 'same tenant, same queue', icon: 'layers' },
        { at: 'send', text: 'least-busy free worker', icon: 'key' },
        { at: 'pg', text: '8 batches: 650 ms wait', icon: 'clock', warn: true },
      ],
      changed: [
        { sign: '+', text: '8 workers, each with its own queue' },
        { sign: '~', text: 'A tenant keeps one worker while it has sends' },
        { sign: '-', text: 'Eight small batches on one wallet row' },
      ],
      body: ['There are 8 workers, each with its own queue. A tenant with sends in flight keeps one worker, so they form one batch and one charge; a tenant with none takes the least busy worker. Picking by the UUID’s last bytes put 4 of 8 test tenants on one worker while 3 sat idle (22 Dec 2026).',
        'Spread over every worker, one tenant’s sends became eight small batches charging the same wallet row. They queued on its lock one commit at a time, and a hundred callers waited 650 ms together.'],
      refs: ['internal/sending/coalesce.go::Coalescer.bind', 'internal/sending/coalesce.go::coalesceWorkers=8', 'documentation/rcs-real-capacity/runs-profile-2026-12-22/ANALYSIS.md'] },

    { title: 'No timer, no batch window', short: 'No linger', tag: 'Key idea',
      show: ['callers', 'send', 'pg', 'shard', 'shards', 'queue', 'plan'],
      focus: ['shard', 'plan', 'queue'], hot: ['shard'],
      stats: { batch: '1 to 1,000' },
      flows: [{ path: ['shard', 'plan'], kind: 'msg', n: 4 }],
      pills: [
        { at: 'shard', text: 'drains up to 1,000', icon: 'layers' },
        { at: 'plan', text: 'never waits for more', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'Take one send, drain what is already queued' },
        { sign: '-', text: 'No timer, no batch window' },
        { sign: '~', text: 'One caller alone: a batch of one' },
      ],
      body: ['A worker takes one send, then drains whatever else is already queued, up to 1,000, and processes them. It never waits for more. Under load the batch fills on its own, because arrivals pile up while the previous batch runs.',
        'With one caller and nothing else in flight, the batch is one message with no added latency. A fixed window does the opposite: one cost 40% at low concurrency when it was tried for ClickHouse inserts.'],
      refs: ['internal/sending/coalesce.go::Coalescer.work', 'internal/sending/coalesce.go::coalesceMaxBatch=1000'] },

    { title: 'Plan each message', short: 'Plan', tag: 'How it works',
      show: ['callers', 'send', 'pg', 'shard', 'shards', 'queue', 'plan', 'hotcache'],
      focus: ['plan', 'hotcache'], hot: ['plan'],
      stats: { batch: 'planning' },
      flows: [{ path: ['plan', 'hotcache'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'plan', text: 'renders, counts segments', icon: 'list' },
        { at: 'hotcache', text: 'senders and rates', icon: 'bolt' },
      ],
      changed: [
        { sign: '+', text: 'Sender, number, channel, rate, template' },
        { sign: '+', text: 'Text rendered, segments and cost worked out' },
        { sign: '~', text: 'Templates and routes read once per batch' },
      ],
      body: ['<code>planMixedBatch</code> resolves each message: its sender (<code>sender_not_found</code>), the country’s content rules on its links (<code>content_not_allowed</code>), the number in E.164, whether its channel is live, simulated or refused, its rate (<code>no_rate</code>) and its template (<code>template_not_found</code>).',
        'It renders the text, counts segments on the filled-in body, works out the cost, the RCS brand, the route and the DND answer. Templates and routes are read once per batch; senders and rates come from the hot cache.'],
      refs: ['internal/sending/coalesce.go::Service.planMixedBatch', 'internal/sending/channels.go::Service.disposition', 'internal/sending/service.go::Service.resolvePath', 'internal/sending/dnd.go::Service.dndStatus'] },

    { title: 'Read each tenant once', short: 'Tenant state', tag: 'How it works',
      show: ['callers', 'send', 'pg', 'shard', 'shards', 'queue', 'plan', 'hotcache', 'gate', 'tenants'],
      focus: ['tenants', 'gate', 'pg'], hot: ['tenants'],
      flows: [
        { path: ['pg', 'tenants'], kind: 'ok', n: 1, once: true },
        { path: ['tenants', 'gate'], kind: 'ok', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'tenants', text: 'three reads per tenant', icon: 'users' },
        { at: 'pg', text: 'money is never cached', icon: 'wallet' },
      ],
      changed: [
        { sign: '+', text: 'Three reads per tenant, not per message' },
        { sign: '~', text: 'Suppression and balances: fresh Postgres' },
        { sign: '~', text: 'Status from the 2 s hot cache' },
      ],
      body: ['<code>loadTenantStates</code> makes three reads per tenant, however many of its messages are in the batch: one suppression query for all its recipients, its wallet balances, and its status, which comes from the 2-second hot cache.',
        'Suppression and balances are fresh Postgres reads: a stale “not suppressed” messages someone who opted out, and money is never cached.'],
      refs: ['internal/sending/coalesce.go::Service.loadTenantStates', 'internal/store/hotcache.go::HotCache'] },

    { title: 'Gate each message, total each wallet', short: 'Gate', tag: 'How it works',
      show: ['callers', 'send', 'pg', 'shard', 'shards', 'queue', 'plan', 'hotcache', 'gate', 'tenants', 'hold'],
      focus: ['plan', 'gate', 'hold'], hot: ['gate'],
      flows: [
        { path: ['plan', 'gate'], kind: 'msg', n: 3 },
        { path: ['gate', 'hold'], kind: 'money', n: 1, delay: 0.9 },
      ],
      pills: [
        { at: 'gate', text: 'refused: code, no money', icon: 'x', warn: true },
        { at: 'hold', text: 'one charge per wallet', icon: 'wallet' },
      ],
      changed: [
        { sign: '+', text: 'Same messaging.Check, then the frequency cap' },
        { sign: '+', text: 'Running total per tenant and currency' },
        { sign: '~', text: 'One charge row per wallet, not per message' },
      ],
      body: ['Each message goes through the same <code>messaging.Check</code> a single send and a campaign use, then the frequency cap. A refused message is marked with its code and takes no money.',
        'Each passing message adds its cost to a running total per tenant and currency. That total becomes one <code>charge</code> row per wallet, instead of one row lock per message.'],
      refs: ['internal/sending/coalesce.go::Service.sendMixedBatch', 'internal/domain/messaging/gate.go::Check', 'internal/sending/coalesce.go::Service.holdForBatch'] },

    { title: 'Back to every caller', short: 'Answers', tag: 'How it works',
      show: ['callers', 'send', 'pg', 'shard', 'shards', 'queue', 'plan', 'hotcache', 'gate', 'tenants', 'hold'],
      focus: ['callers', 'send', 'shard', 'plan', 'gate'], hot: ['callers'],
      stats: { batch: 'done' },
      flows: [{ path: ['gate', 'plan', 'shard', 'send', 'callers'], kind: 'ok', n: 5 }],
      pills: [
        { at: 'callers', text: 'a one-slot channel each', icon: 'inbox' },
        { at: 'gate', text: '30 s cap, detached', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'Each caller gets its own result' },
        { sign: '~', text: 'A caller that gave up never blocks the batch' },
        { sign: '~', text: 'Hung up: still sent and charged' },
      ],
      body: ['Each caller waits on its own one-slot channel and gets its own result: queued with id and cost, or rejected with a code. The channel is buffered, so a caller that gave up never blocks the batch serving everyone else.',
        'The batch runs on a context detached from the first caller, capped at 30 seconds. With the journal on, that cap covers planning up to the answer; carrier and settlement run later on their own 2-minute context. A caller that hangs up gets no answer, but its message is still sent and charged.'],
      refs: ['internal/sending/coalesce.go::Coalescer.process', 'internal/sending/coalesce.go::coalesceTimeout=30*time.Second', 'internal/sending/send_journal.go::finishBatchTimeout=2*time.Minute'] },

    { title: 'A burst bigger than the queue', short: 'Backpressure', tag: 'Case',
      show: ['callers', 'send', 'pg', 'shard', 'shards', 'queue', 'plan', 'hotcache', 'gate', 'tenants', 'hold'],
      focus: ['callers', 'send', 'shard', 'queue'], hot: ['shard'],
      stats: { queue: { v: '4,096 full', tone: 'bad' } },
      flows: [{ path: ['callers', 'send', 'shard'], kind: 'msg', n: 8 }],
      pills: [
        { at: 'shard', text: 'queue full: caller waits', icon: 'hourglass', warn: true },
        { at: 'send', text: 'shutdown: error, no drop', icon: 'x' },
      ],
      changed: [
        { sign: '+', text: 'A full queue blocks the next caller' },
        { sign: '~', text: 'Until there is room, or it is cancelled' },
        { sign: '~', text: 'Shutdown answers queued sends with an error' },
      ],
      body: ['Each shard holds 4,096 waiting sends. When it is full, the next caller blocks until there is room, or until its own request is cancelled. Blocking is the answer: it is the backpressure that keeps a burst from becoming unbounded memory.',
        'On shutdown, sends still queued are answered with an error rather than dropped, because a caller that never hears back is worse than one that hears no.'],
      refs: ['internal/sending/coalesce.go::coalesceQueueDepth=4096', 'internal/sending/coalesce.go::Coalescer.Stop'] },

    { title: 'Batching without new risk', short: 'Summary', tag: 'Insight',
      show: ['callers', 'send', 'pg', 'shard', 'shards', 'queue', 'plan', 'hotcache', 'gate', 'tenants', 'hold'],
      focus: ['callers', 'send', 'shard', 'shards', 'plan', 'hotcache', 'gate', 'tenants', 'hold', 'pg'], hot: ['hold'],
      stats: { batch: 'up to 1,000', locks: '1 per tenant', queue: 'bounded' },
      flows: [{ path: ['callers', 'send', 'shard', 'plan', 'gate', 'hold', 'pg'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'hold', text: 'held before “queued”', icon: 'wallet' },
        { at: 'shard', text: 'one shard per tenant', icon: 'layers' },
      ],
      changed: [
        { sign: '~', text: 'The rules and order of a single send' },
        { sign: '+', text: 'Round trips batched, rules never' },
        { sign: '-', text: 'No accepted-but-not-charged state' },
      ],
      body: ['One shard per tenant, no timer, plan per message, read per tenant, gate per message, one hold per wallet. The rules and their order are those of a single send.',
        'Money is never settled later: the hold is taken before any caller hears <code>queued</code>, so there is no state of accepted but not yet charged. Getting that wrong would mean double-charging or sending for free.'],
      idea: 'Batch the round trips, never the rules.' },
  ],
});

/* Lesson 3, "The send gate". The checks run as a ring, clockwise, in the order the code runs them:

     back row    one message [-0.5,8.5] → pre-gate [-0.5,4] → who may send [4,4] → content [4,-0.5]
                 → carrier side [8.5,-0.5]
     turn        recipient [8.5,4] (DND register beside it [13,4])
     front row   links and money [8.5,8.5] → frequency cap [8.5,13] (Redis in front [13,13])
                 → wallet hold [4,13]

   Centres sit 4.5 tiles apart. The promotional window is a lane inside the ring. A refusal is a
   red packet that stops at the check that refused it. */
RELAY.lesson({
  id: 'send-gate', chapter: 'send', order: 3, title: 'The send gate', minutes: 9, level: 'Intermediate',
  summary: 'The twenty rules every message passes before money moves, in the order the code checks them, and the code each refusal carries.',
  learn: [
    { text: 'What is refused before the gate even runs', at: 1 },
    { text: 'Why the order of the checks matters', at: 2 },
    { text: 'Why suppression and DND come before the balance', at: 5 },
    { text: 'How a wallet that runs dry mid-batch is handled', at: 8 },
    { text: 'What happens when the DND register cannot answer', at: 9 },
  ],
  stats: [
    { id: 'check', label: 'Check', icon: 'filter' },
    { id: 'code', label: 'Refusal code', icon: 'x' },
    { id: 'money', label: 'Money held', icon: 'wallet' },
  ],

  scene: {
    label: 'The send gate, check by check',
    nodes: [
      { id: 'msg', kind: 'block', at: [-0.5, 8.5], tone: 'slate', icon: 'message', label: 'One message', sub: 'in a batch', size: 1.6, height: 0.8 },
      { id: 'pre', kind: 'block', at: [-0.5, 4], tone: 'blue', icon: 'search', label: 'Pre-gate', sub: 'sender, rate' },
      { id: 'g1', kind: 'block', at: [4, 4], tone: 'blue', icon: 'shield', label: 'Who may send', sub: 'tenant, DLT' },
      { id: 'g3', kind: 'block', at: [4, -0.5], tone: 'blue', icon: 'list', label: 'Content', sub: 'template' },
      { id: 'g4', kind: 'block', at: [8.5, -0.5], tone: 'blue', icon: 'antenna', label: 'Carrier side', sub: 'carrier, RCS' },
      { id: 'g5', kind: 'block', at: [8.5, 4], tone: 'blue', icon: 'user', label: 'Recipient', sub: 'window, DND' },
      { id: 'dnd', kind: 'block', at: [13, 4], tone: 'slate', icon: 'ban', label: 'DND register', sub: 'NCPR lookup', size: 1.6, height: 0.9 },
      { id: 'g6', kind: 'block', at: [8.5, 8.5], tone: 'blue', icon: 'link', label: 'Links, money', sub: 'URL, balance' },
      { id: 'fcap', kind: 'block', at: [8.5, 13], tone: 'mint', icon: 'clock', label: 'Frequency cap', sub: 'after the gate' },
      { id: 'redis', kind: 'db', at: [13, 13], tone: 'rose', icon: 'gauge', label: 'Redis', sub: 'handset counts' },
      { id: 'hold', kind: 'block', at: [4, 13], tone: 'mint', icon: 'wallet', label: 'Wallet hold', sub: 'next lesson' },
    ],
    wires: [
      { id: 'w-msg-pre', from: 'msg', to: 'pre', via: [] },
      { id: 'w-pre-g1', from: 'pre', to: 'g1', via: [] },
      { id: 'w-g1-g3', from: 'g1', to: 'g3', via: [] },
      { id: 'w-g3-g4', from: 'g3', to: 'g4', via: [] },
      { id: 'w-g4-g5', from: 'g4', to: 'g5', via: [] },
      { id: 'w-g5-dnd', from: 'g5', to: 'dnd', via: [], dash: true },
      { id: 'w-g5-g6', from: 'g5', to: 'g6', via: [] },
      { id: 'w-g6-fcap', from: 'g6', to: 'fcap', via: [] },
      { id: 'w-fcap-redis', from: 'fcap', to: 'redis', via: [], dash: true },
      { id: 'w-fcap-hold', from: 'fcap', to: 'hold', via: [] },
    ],
    lanes: [
      { id: 'window', from: [4, 6.5], to: [4, 10.3], label: '10:00–21:00 IST' },
    ],
  },

  steps: [
    { title: 'A refused message must never hold money', short: 'The problem', tag: 'Problem',
      show: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold'],
      focus: ['msg', 'hold'],
      stats: { check: '–', code: '–', money: 'None' },
      flows: [{ path: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold'], kind: 'msg', n: 1 }],
      pills: [
        { at: 'msg', text: 'wrong in many ways', icon: 'alert', warn: true },
        { at: 'hold', text: 'money only after all', icon: 'wallet' },
      ],
      changed: [
        { sign: '+', text: 'Every rule runs before money moves' },
        { sign: '+', text: 'Refusals in the order they would be fixed' },
      ],
      body: ['A message can be wrong in many ways: the tenant is suspended, the header is not approved, the text does not match its DLT template, the person opted out, the wallet is short. Each must be caught before money moves and before anything reaches a carrier.',
        'And when several things are wrong, the customer should hear about them in the order they would fix them.'],
      idea: 'messaging.Check is a pure function with no I/O. Everything it needs is looked up first, so the same inputs always give the same verdict.' },

    { title: 'Refused before the gate', short: 'Pre-gate', tag: 'How it works',
      show: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold'],
      focus: ['msg', 'pre'], hot: ['pre'],
      stats: { check: 'Planning' },
      flows: [
        { path: ['msg', 'pre'], kind: 'msg', n: 1, once: true },
        { path: ['pre', 'msg'], kind: 'fail', n: 1, once: true, delay: 1 },
      ],
      pills: [
        { at: 'pre', text: 'sender_not_found', icon: 'x', warn: true },
        { at: 'msg', text: 'no row, no message id', icon: 'inbox' },
      ],
      changed: [
        { sign: '+', text: 'Four refusals while the message is planned' },
        { sign: '-', text: 'No row in the message log, no message id' },
        { sign: '~', text: 'no_rate: a refusal, answered 202' },
      ],
      body: ['Four refusals happen while the message is being planned, because without the answer there is nothing to gate: <code>sender_not_found</code>, <code>content_not_allowed</code> (the country bans the content, such as a URL shortener in India), <code>no_rate</code> for the corridor, and <code>template_not_found</code>.',
        'These callers are answered at once and never join the batch. They leave no row in the message log and no message id. <code>no_rate</code> is a refusal like the rest: an API caller gets a 202 with that <code>errorCode</code>.'],
      refs: ['internal/sending/coalesce.go::Service.planMixedBatch', 'internal/domain/compliance/india.go::india.ValidateCtaURL', 'internal/domain/messaging/gate.go::ErrNoRate'] },

    { title: 'Who may send', short: 'Who', tag: 'How it works',
      show: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold'],
      focus: ['pre', 'g1'], hot: ['g1'],
      stats: { check: 'Account and DLT' },
      flows: [{ path: ['pre', 'g1'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'g1', text: 'tenant_suspended first', icon: 'ban' },
        { at: 'pre', text: 'DLT entity, then sender', icon: 'shield' },
      ],
      changed: [
        { sign: '+', text: 'Seven rules about who may send' },
        { sign: '~', text: 'DLT entity checked before the sender' },
      ],
      body: ['In order: <code>tenant_suspended</code>, <code>channel_unavailable</code> (the channel is not live for this tenant), <code>onboarding_incomplete</code> (WhatsApp), <code>invalid_recipient</code>, <code>entity_not_registered</code>, <code>sender_not_approved</code>, <code>sending_paused</code> (email).',
        'The DLT entity is checked before the sender, the order the dashboard reports it: an approved header under an entity the regulator has not finished with is still traffic the operator will scrub.'],
      refs: ['internal/domain/messaging/gate.go::Check', 'internal/domain/messaging/gate.go::GateInput'] },

    { title: 'What is being sent', short: 'Content', tag: 'How it works',
      show: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold'],
      focus: ['g1', 'g3'], hot: ['g3'],
      stats: { check: 'Content' },
      flows: [{ path: ['g1', 'g3'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'g3', text: 'variable_unresolved', icon: 'x', warn: true },
        { at: 'g1', text: 'text = approved template', icon: 'list' },
      ],
      changed: [
        { sign: '+', text: 'Template approved, sender matches it' },
        { sign: '+', text: 'India: registered template, same text' },
        { sign: '+', text: 'Nothing leaves with a hole in it' },
      ],
      body: ['<code>template_not_approved</code>, then <code>sender_template_mismatch</code>. Where the destination requires a registered template, as India does: <code>registered_template_required</code>, then <code>template_body_mismatch</code> when the text differs from the approved one.',
        'Then <code>variable_unresolved</code>: nothing leaves with a hole in it. It is the one refusal about the message itself, and the only one whose failure mode would be a delivered message rather than a refused one.'],
      refs: ['internal/sending/service.go::RegisteredTemplateRequired', 'internal/domain/messaging/gate.go::GateFailureCode'] },

    { title: 'What the carrier needs', short: 'Carrier side', tag: 'How it works',
      show: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold'],
      focus: ['g3', 'g4'], hot: ['g4'],
      stats: { check: 'Carrier side' },
      flows: [{ path: ['g3', 'g4'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'g4', text: 'our review, then theirs', icon: 'check' },
        { at: 'g3', text: 'no shared RCS agent', icon: 'ban', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Carrier template approval, after ours' },
        { sign: '+', text: 'RCS with no brand to send under: refused' },
        { sign: '-', text: 'No fallback to a shared agent' },
      ],
      body: ['<code>carrier_template_not_approved</code> comes after Relay’s own approval, in the order the customer would fix it: our review first, then the carrier’s, which cannot begin until ours has passed.',
        '<code>rcs_agent_not_resolved</code>: an RCS message with no brand to send under is refused. Falling back to a shared agent would deliver it perfectly, under someone else’s name.'],
      refs: ['internal/sending/service.go::Service.carrierTemplateStatusFor', 'internal/sending/service.go::Service.rcsPath'] },

    { title: 'To whom, and when', short: 'Recipient', tag: 'Key idea',
      show: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold', 'dnd', 'window'],
      focus: ['g4', 'g5', 'dnd', 'window'], hot: ['g5'],
      stats: { check: 'Recipient' },
      flows: [
        { path: ['g4', 'g5'], kind: 'msg', n: 2 },
        { path: ['g5', 'dnd'], kind: 'ok', n: 1, delay: 0.7 },
      ],
      pills: [
        { at: 'g5', text: 'opt-out before balance', icon: 'ban' },
        { at: 'dnd', text: 'promotional +91 SMS only', icon: 'search' },
      ],
      changed: [
        { sign: '+', text: 'Promotional DLT window, on any channel' },
        { sign: '~', text: 'Suppression checked before the balance' },
        { sign: '+', text: 'DND register for promotional SMS to India' },
      ],
      body: ['<code>outside_promotional_window</code>: a promotional DLT template from an Indian sender, on any channel, outside 10:00–21:00 IST. Then <code>recipient_suppressed</code>, before the balance, so an opted-out person is never billed for, not even for a moment.',
        'Then the do-not-disturb register: <code>dnd_blocked</code>, or <code>dnd_check_unavailable</code> when it cannot answer. Only promotional SMS to +91 numbers is looked up, so transactional traffic keeps flowing whatever the register is doing.'],
      refs: ['internal/domain/compliance/india.go::PromotionalAllowedAt', 'internal/sending/dnd.go::Service.dndStatus'] },

    { title: 'Links, then the balance', short: 'Money', tag: 'How it works',
      show: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold', 'dnd', 'window'],
      focus: ['g5', 'g6'], hot: ['g6'],
      stats: { check: 'Links and balance' },
      flows: [{ path: ['g5', 'g6'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'g6', text: 'last rule: the balance', icon: 'wallet' },
        { at: 'g5', text: 'url_not_whitelisted', icon: 'link', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Links only to the tenant’s approved hosts' },
        { sign: '~', text: 'insufficient_balance is the very last rule' },
        { sign: '~', text: 'Balance minus what the batch committed' },
      ],
      body: ['<code>url_not_whitelisted</code>: a link whose host is not on the tenant’s approved list. DLT scrubs such a message, so Relay refuses it first and says why.',
        '<code>insufficient_balance</code> is the very last rule. The balance it compares against is the wallet minus what earlier messages in the same batch have already committed.'],
      refs: ['internal/sending/service.go::Service.unapprovedLink', 'internal/sending/coalesce.go::Service.sendMixedBatch'] },

    { title: 'The frequency cap', short: 'Frequency cap', tag: 'How it works',
      show: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold', 'dnd', 'window', 'redis'],
      focus: ['g6', 'fcap', 'redis', 'hold'], hot: ['fcap'],
      stats: { check: 'Frequency cap', code: 'frequency_cap' },
      flows: [
        { path: ['g6', 'fcap'], kind: 'msg', n: 2 },
        { path: ['fcap', 'redis'], kind: 'ok', n: 2, delay: 0.6 },
        { path: ['fcap', 'hold'], kind: 'money', n: 1, delay: 1.4 },
      ],
      pills: [
        { at: 'redis', text: 'day, week, month: 1 step', icon: 'gauge' },
        { at: 'fcap', text: 'Redis down: let through', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'One Redis script checks and takes a slot' },
        { sign: '~', text: 'Slot kept even if the hold then fails' },
        { sign: '~', text: 'Redis down: the message goes through' },
      ],
      body: ['A tenant can cap how many messages one handset gets per day, week and month on a channel. A Redis script checks all three counters and takes a slot in one step, so two sends racing for the last slot cannot both win. Over the cap is <code>frequency_cap</code>.',
        'The slot is taken before the hold and is not given back if the hold or the carrier then fails; that only ever tightens the cap. If Redis is down the message goes through: a cap that stops sends when its store fails turns a Redis outage into a messaging outage.'],
      refs: ['internal/sending/frequency_cap.go::Service.overFrequencyCap', 'internal/sending/frequency_cap.go::takeFrequencySlot'] },

    { title: 'The wallet runs dry mid-batch', short: 'Dry wallet', tag: 'Case',
      show: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold', 'dnd', 'window', 'redis'],
      focus: ['g6', 'hold'], hot: ['g6'],
      stats: { code: { v: 'insufficient_balance', tone: 'bad' }, money: '₹1.20 of ₹1.30' },
      flows: [
        { path: ['g5', 'g6', 'fcap', 'hold'], kind: 'money', n: 3 },
        { path: ['g5', 'g6'], kind: 'fail', n: 2, delay: 1.2 },
      ],
      pills: [
        { at: 'g6', text: '11th message refused', icon: 'x', warn: true },
        { at: 'hold', text: '10 pass: 120 paise', icon: 'coin' },
      ],
      changed: [
        { sign: '+', text: 'Balance read once for the batch' },
        { sign: '~', text: 'Each passing message adds 12 paise' },
        { sign: '~', text: 'The wallet never goes negative' },
      ],
      body: ['Say a tenant has 130 paise and sends twelve one-segment messages at the seed’s 12 paise. The balance is read once for the batch. Each passing message adds 12 to the running total; the gate compares the balance minus that total with the next cost.',
        'Ten pass (120 paise). The eleventh sees 10 left and is refused <code>insufficient_balance</code>, as is the twelfth. The wallet never goes negative.'],
      refs: ['internal/sending/coalesce.go::Service.sendMixedBatch'] },

    { title: 'The DND register cannot answer', short: 'DND down', tag: 'Case',
      show: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold', 'dnd', 'window', 'redis'],
      focus: ['g5', 'dnd'], hot: ['dnd'],
      stats: { code: { v: 'dnd_check_unavailable', tone: 'bad' }, money: 'None' },
      flows: [{ path: ['g5', 'dnd'], kind: 'fail', n: 2 }],
      pills: [
        { at: 'dnd', text: 'no register configured', icon: 'ban', warn: true },
        { at: 'g5', text: 'dnd_check_unavailable', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '~', text: 'deny, the default: refused, never unchecked' },
        { sign: '+', text: 'operator: trusts the operator’s own scrub' },
        { sign: '~', text: 'Answers cached a day; errors never' },
      ],
      body: ['With <code>DND_MODE=deny</code>, the default, no register is configured and every lookup fails, so every promotional SMS to India is refused <code>dnd_check_unavailable</code> rather than sent unchecked. <code>ncpr</code> behaves the same today.',
        'With <code>DND_MODE=operator</code> Relay trusts the operator’s own DLT scrub and never refuses; the operator’s rejection is explained as <code>dnd_blocked</code>. Answers are cached for a day; errors never are.'],
      refs: ['internal/sending/dnd.go::NoDNDRegister', 'internal/sending/dnd.go::OperatorScrubs', 'internal/sending/dnd.go::dndCacheFor=24*time.Hour', 'cmd/control-api/main.go::dndRegister'] },

    { title: 'The order is the rule', short: 'Summary', tag: 'Insight',
      show: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold', 'dnd', 'window', 'redis'],
      focus: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold', 'dnd', 'redis'], hot: ['hold'],
      stats: { check: 'All passed', code: '–', money: 'Held next' },
      flows: [{ path: ['msg', 'pre', 'g1', 'g3', 'g4', 'g5', 'g6', 'fcap', 'hold'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'msg', text: 'a refusal costs nothing', icon: 'check' },
        { at: 'hold', text: 'every rule before this', icon: 'wallet' },
      ],
      changed: [
        { sign: '~', text: 'Who, what, carrier, whom, links, money, cap' },
        { sign: '+', text: 'Still later: the hold and the bind' },
        { sign: '~', text: 'One gate for a send, a batch, a campaign' },
      ],
      body: ['Who may send, what is sent, what the carrier needs, to whom and when, links, then money, then the frequency cap. Every gate rule runs before the hold. Two refusals can still come later: the hold itself, if another batch spent the money first, and the bind, for no operator connection or missing DLT ids.',
        'Three paths run this same gate: a single send, a batch of API sends and a campaign page. A gate that is weaker when messages arrive in company is not a gate.'],
      idea: 'A refusal is recorded with its reason and costs nothing.' },
  ],
});

/* Lesson 4, "Holding the money". Pricing along the back, the money row through the middle,
   the endings in front:

     back     segments [0,4.3] → price [5,4.3] ← rate lookup [5,0] ⇢ rate tables [10,0]
     middle   gated batch [0,8.6] → hold [5,8.6] → wallet_ledger [10,8.6] → wallet_balances [10,4.3]
     front    delivered [0,12.9] ← outcome [5,12.9] → refund [10,12.9] → wallet_ledger

   Columns are 5 tiles apart and rows 4.3, so labels and callouts never touch. Money packets
   (squares) are ledger rows; the append-only history is a lane beside the ledger. */
RELAY.lesson({
  id: 'holding-money', chapter: 'send', order: 4, title: 'Holding the money', minutes: 9, level: 'Intermediate',
  summary: 'How a message is priced, how one hold per wallet is taken, and why the ledger can never charge or refund twice.',
  learn: [
    { text: 'How segments and rates make a price', at: 1 },
    { text: 'Why money is int64 minor units and never a float', at: 3 },
    { text: 'How the ledger write stays correct under concurrency', at: 5 },
    { text: 'How deterministic ids make a replay safe', at: 6 },
    { text: 'Which endings keep the charge and which refund it', at: 8 },
  ],
  stats: [
    { id: 'seg', label: 'Segments', icon: 'message' },
    { id: 'cost', label: 'Cost', icon: 'coin' },
    { id: 'bal', label: 'Wallet', icon: 'wallet' },
  ],

  scene: {
    label: 'Pricing, the hold and the ledger',
    nodes: [
      { id: 'seg', kind: 'block', at: [0, 4.3], tone: 'blue', icon: 'message', label: 'Segments', sub: 'GSM-7 or UCS-2', size: 1.8, height: 0.9 },
      { id: 'price', kind: 'block', at: [5, 4.3], tone: 'blue', icon: 'coin', label: 'Price', sub: 'segments × rate' },
      { id: 'rate', kind: 'block', at: [5, 0], tone: 'blue', icon: 'search', label: 'Rate lookup', sub: 'override wins', size: 1.8, height: 0.9 },
      { id: 'rates', kind: 'db', at: [10, 0], tone: 'violet', icon: 'database', label: 'Rate tables', sub: 'overrides, card' },
      { id: 'batch', kind: 'block', at: [0, 8.6], tone: 'mint', icon: 'layers', label: 'Gated batch', sub: 'totals per wallet', size: 1.8, height: 0.9 },
      { id: 'hold', kind: 'block', at: [5, 8.6], tone: 'mint', icon: 'wallet', label: 'Hold', sub: 'one charge row' },
      { id: 'ledger', kind: 'db', at: [10, 8.6], tone: 'violet', icon: 'receipt', label: 'wallet_ledger', sub: 'append-only' },
      { id: 'balances', kind: 'db', at: [10, 4.3], tone: 'violet', icon: 'lock', label: 'Balances', sub: 'row locked' },
      { id: 'outcome', kind: 'block', at: [5, 12.9], tone: 'slate', icon: 'route', label: 'Outcome', sub: 'how it ended' },
      { id: 'keep', kind: 'phone', at: [0, 12.9], tone: 'mint', label: 'Delivered', sub: 'hold kept' },
      { id: 'refund', kind: 'block', at: [10, 12.9], tone: 'green', icon: 'refresh', label: 'Refund', sub: 'credit row' },
    ],
    wires: [
      { id: 'w-seg-price', from: 'seg', to: 'price', via: [] },
      { id: 'w-rate-price', from: 'rate', to: 'price', via: [] },
      { id: 'w-rate-rates', from: 'rate', to: 'rates', via: [], dash: true },
      { id: 'w-price-hold', from: 'price', to: 'hold', via: [] },
      { id: 'w-batch-hold', from: 'batch', to: 'hold', via: [] },
      { id: 'w-hold-ledger', from: 'hold', to: 'ledger', via: [] },
      { id: 'w-ledger-balances', from: 'ledger', to: 'balances', via: [] },
      { id: 'w-hold-outcome', from: 'hold', to: 'outcome', via: [], dash: true },
      { id: 'w-outcome-keep', from: 'outcome', to: 'keep', via: [] },
      { id: 'w-outcome-refund', from: 'outcome', to: 'refund', via: [] },
      { id: 'w-refund-ledger', from: 'refund', to: 'ledger', via: [] },
    ],
    lanes: [
      { id: 'history', from: [13.25, 6.67], to: [13.25, 10.54], label: 'append-only history' },
    ],
  },

  steps: [
    { title: 'Charge before you know, or know before you charge?', short: 'The problem', tag: 'Problem',
      show: ['hold', 'outcome', 'keep', 'refund'],
      focus: ['hold', 'outcome'],
      stats: { seg: '–', cost: '–', bal: '–' },
      flows: [
        { path: ['hold', 'outcome'], kind: 'money', n: 2 },
        { path: ['keep', 'outcome'], kind: 'dlr', n: 1, once: true, delay: 1.2 },
      ],
      pills: [
        { at: 'hold', text: 'held before the carrier', icon: 'wallet' },
        { at: 'keep', text: 'kept only on delivery', icon: 'check', tone: 'green' },
      ],
      changed: [
        { sign: '+', text: 'Hold the price before the carrier sees it' },
        { sign: '+', text: 'Keep it only when the handset confirms' },
      ],
      body: ['If Relay waits for delivery to charge, a tenant can send far beyond its balance and the money may never come. If it charges at send time and keeps it, the customer pays for messages that never arrived.',
        'Relay does both halves: it <b>holds</b> the price before the carrier sees the message, and <b>keeps</b> it only when the handset confirms delivery.'],
      idea: 'Hold on send, keep on delivery, refund on every other ending.' },

    { title: 'Count the segments', short: 'Segments', tag: 'How it works',
      show: ['hold', 'outcome', 'keep', 'refund', 'seg', 'price'],
      focus: ['seg', 'price'], hot: ['seg'],
      stats: { seg: '1', cost: '?' },
      flows: [{ path: ['seg', 'price'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'seg', text: 'one smart quote: UCS-2', icon: 'alert', warn: true },
        { at: 'price', text: 'GSM-7 160, then 153', icon: 'message' },
      ],
      changed: [
        { sign: '+', text: 'Billed per segment: 160/153 or 70/67' },
        { sign: '~', text: 'Counted on the rendered text' },
        { sign: '~', text: 'An empty body still costs one' },
      ],
      body: ['An SMS is billed per segment. Plain GSM-7 text fits 160 characters in one segment, 153 per segment once split. One character outside GSM-7, such as a smart quote pasted from a word processor, turns the whole message into UCS-2: 70, then 67 per segment.',
        'Segments are counted on the rendered text, with variables filled in: the operator charges for what it receives, not for the <code>{{slot}}</code>. An empty body still costs one.'],
      refs: ['internal/domain/billing/segments.go::SegmentCount', 'internal/domain/billing/segments.go::gsm7SingleLimit=160', 'internal/domain/billing/segments.go::gsm7MultiLimit=153', 'internal/domain/billing/segments.go::ucs2SingleLimit=70', 'internal/domain/billing/segments.go::ucs2MultiLimit=67'] },

    { title: 'Find the rate', short: 'Rate', tag: 'How it works',
      show: ['hold', 'outcome', 'keep', 'refund', 'seg', 'price', 'rate', 'rates'],
      focus: ['rate', 'rates', 'price'], hot: ['rate'],
      stats: { cost: '1 × 12 paise' },
      flows: [
        { path: ['rate', 'rates'], kind: 'ok', n: 1, once: true },
        { path: ['rate', 'price'], kind: 'ok', n: 1, once: true, delay: 0.9 },
      ],
      pills: [
        { at: 'rates', text: 'seed: IN SMS 12 paise', icon: 'coin' },
        { at: 'rate', text: 'rate_overrides first', icon: 'search' },
      ],
      changed: [
        { sign: '+', text: 'Negotiated override, then the rate card' },
        { sign: '~', text: 'Overrides are now read, not just shown' },
        { sign: '~', text: 'Simulated sends cost 0' },
      ],
      body: ['<code>FindPricingRate</code> checks the tenant’s negotiated <code>rate_overrides</code> first, then the default <code>pricing_rates</code> card. Overrides were once written by the console and read by nothing, so customers were quoted and billed the default while the agreed price showed on screen.',
        'The seeded card is a placeholder (India: SMS 12 paise, RCS 35, WhatsApp 80). Simulated sends cost 0.'],
      refs: ['internal/store/wallet.go::FindPricingRate', 'internal/store/hotcache.go::CachedPricingRate', 'db/migrations/00009_wallet.sql::pricing_rates'] },

    { title: 'Money is whole numbers', short: 'Minor units', tag: 'Key idea',
      show: ['hold', 'outcome', 'keep', 'refund', 'seg', 'price', 'rate', 'rates', 'ledger', 'balances'],
      focus: ['ledger', 'balances'], hot: ['ledger'],
      pills: [
        { at: 'ledger', text: 'int64 paise, no float', icon: 'coin' },
        { at: 'balances', text: 'INR, USD, GBP, AED', icon: 'globe' },
      ],
      changed: [
        { sign: '+', text: 'int64 minor units plus a currency' },
        { sign: '~', text: 'Amount always positive; entry_type signs it' },
        { sign: '+', text: 'Invoices add 18% GST on INR' },
      ],
      body: ['Every amount is an <code>int64</code> in minor units (paise, cents) with a currency: INR, USD, GBP or AED. There is no float anywhere. A ledger row’s amount is always positive; its <code>entry_type</code> gives the sign.',
        '<code>topup</code>, <code>auto_recharge</code> and <code>refund</code> add money; <code>charge</code> and <code>adjustment</code> take it. That rule lives in one place, so a new entry type cannot get the right sign on one path and the wrong one on another. Invoices add 18% GST on INR.'],
      refs: ['internal/store/wallet.go::IsCredit', 'db/migrations/00009_wallet.sql::amount_minor', 'internal/store/wallet.go::TaxRatePercentFor'] },

    { title: 'One hold per wallet', short: 'Hold', tag: 'How it works',
      show: ['hold', 'outcome', 'keep', 'refund', 'seg', 'price', 'rate', 'rates', 'ledger', 'balances', 'batch'],
      focus: ['batch', 'price', 'hold', 'ledger'], hot: ['hold'],
      stats: { seg: '1 each', cost: '1,000 × 12 = 12,000 paise' },
      flows: [
        { path: ['batch', 'hold'], kind: 'money', n: 2 },
        { path: ['hold', 'ledger'], kind: 'money', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'hold', text: 'Message hold (1000 …)', icon: 'receipt' },
        { at: 'batch', text: 'summed per wallet', icon: 'layers' },
      ],
      changed: [
        { sign: '+', text: 'Passing costs summed per tenant and currency' },
        { sign: '+', text: 'One charge row per wallet' },
        { sign: '-', text: 'One row lock per message' },
      ],
      body: ['After the gate, the costs of a batch’s passing messages are summed per tenant and currency. Each sum becomes one <code>charge</code> row, described “Message hold (N messages)”.',
        'One row per wallet, not per message: the per-message path took a row lock for every send, which serialised a tenant’s whole traffic behind one row.'],
      refs: ['internal/sending/coalesce.go::Service.holdForBatch', 'internal/sending/coalesce.go::walletKey'] },

    { title: 'Lock, check, move, record', short: 'Ledger write', tag: 'How it works',
      show: ['hold', 'outcome', 'keep', 'refund', 'seg', 'price', 'rate', 'rates', 'ledger', 'balances', 'batch'],
      focus: ['hold', 'ledger', 'balances'], hot: ['balances'],
      stats: { bal: '−12,000 paise' },
      flows: [{ path: ['hold', 'ledger', 'balances'], kind: 'money', n: 1, once: true }],
      pills: [
        { at: 'balances', text: 'SELECT … FOR UPDATE', icon: 'lock' },
        { at: 'ledger', text: 'balance_after_minor', icon: 'receipt' },
      ],
      changed: [
        { sign: '+', text: 'Lock the balance row, then check and move' },
        { sign: '+', text: 'Ledger row with the balance after it' },
        { sign: '~', text: 'Auto-recharge fires in the same transaction' },
      ],
      body: ['<code>AppendLedgerEntry</code> runs in one transaction: create the balance row if missing, lock it with <code>SELECT … FOR UPDATE</code>, refuse a debit larger than the balance, move the balance, insert the ledger row with <code>balance_after_minor</code>.',
        'The lock is the whole point. Without it two concurrent charges read the same starting balance and the second overwrites the first: money silently invented. The same transaction also fires the tenant’s auto-recharge, if one is set.'],
      refs: ['internal/store/wallet.go::AppendLedgerEntry', 'internal/store/wallet.go::ErrInsufficientFunds'] },

    { title: 'Ids that make a replay harmless', short: 'Deterministic ids', tag: 'Key idea',
      show: ['hold', 'outcome', 'keep', 'refund', 'seg', 'price', 'rate', 'rates', 'ledger', 'balances', 'batch'],
      focus: ['hold', 'ledger', 'refund'], hot: ['ledger'],
      flows: [
        { path: ['hold', 'ledger'], kind: 'money', n: 1, once: true },
        { path: ['refund', 'ledger'], kind: 'money', n: 1, once: true, delay: 1 },
      ],
      pills: [
        { at: 'hold', text: 'UUIDv5 of the batch id', icon: 'key' },
        { at: 'ledger', text: 'applied once, under lock', icon: 'lock' },
      ],
      changed: [
        { sign: '+', text: 'Journal path: ids derived from the batch' },
        { sign: '~', text: 'An entry naming its own id applies once' },
        { sign: '~', text: 'Other paths: other guards, random ids' },
      ],
      body: ['On the journal path, a hold’s id is a UUIDv5 of the batch id and <code>hold:tenant:currency</code>. An entry naming its own id is applied once, checked under the wallet lock, so a replayed batch cannot be charged twice.',
        'Refunds are kept to once per message on every path: <code>store.ReleaseHolds</code> records each released message in <code>message_releases</code> in the same transaction that moves the money, so the batch, a replay and the reconciler can all ask and only the first one pays. Holds outside the journal (<code>sendOne</code>, the batch without a journal) are recorded in <code>pending_holds</code> until their rows land, so a failed write never strands money.'],
      refs: ['internal/sending/coalesce.go::holdID', 'internal/sending/send_journal.go::Service.journalReleases', 'internal/store/holds.go::ReleaseHolds', 'internal/store/wallet.go::LedgerEntryExists'] },

    { title: 'Nothing is ever edited', short: 'Append-only', tag: 'How it works',
      show: ['hold', 'outcome', 'keep', 'refund', 'seg', 'price', 'rate', 'rates', 'ledger', 'balances', 'batch', 'history'],
      focus: ['ledger', 'history'], hot: ['ledger'],
      pills: [
        { at: 'ledger', text: 'no UPDATE, no DELETE', icon: 'ban', warn: true },
        { at: 'balances', text: 'row-level security', icon: 'shield' },
      ],
      changed: [
        { sign: '+', text: 'A trigger rejects every update and delete' },
        { sign: '~', text: 'Mistakes fixed with a compensating row' },
        { sign: '~', text: 'A tenant sees only its own rows' },
      ],
      body: ['A trigger on <code>wallet_ledger</code> rejects every update and delete. A mistake is corrected with a new, compensating row, so the history of every paisa stays readable.',
        'Both tables carry row-level security: a tenant’s transaction sees only its own rows.'],
      refs: ['db/migrations/00009_wallet.sql::reject_ledger_mutation', 'internal/store/pool.go::WithTenant'] },

    { title: 'Keep it, or give it back', short: 'Keep or refund', tag: 'How it works',
      show: ['hold', 'outcome', 'keep', 'refund', 'seg', 'price', 'rate', 'rates', 'ledger', 'balances', 'batch', 'history'],
      focus: ['outcome', 'keep', 'refund', 'ledger'], hot: ['outcome'],
      stats: { bal: 'refund on failure' },
      flows: [
        { path: ['outcome', 'keep'], kind: 'ok', n: 1 },
        { path: ['outcome', 'refund', 'ledger'], kind: 'money', n: 1, delay: 0.6 },
      ],
      pills: [
        { at: [1, 10.9, 0], text: 'delivered: no new row', icon: 'check', tone: 'green' },
        { at: 'refund', text: 'every other ending', icon: 'refresh' },
      ],
      changed: [
        { sign: '~', text: 'delivered keeps the hold' },
        { sign: '+', text: 'Four endings each refund with a row' },
        { sign: '~', text: 'Batch refunds: one row per wallet' },
      ],
      body: ['<code>delivered</code> keeps the hold: no new row. <code>undelivered</code>, <code>rejected</code>, <code>carrier_rejected</code> and <code>expired</code> each release it with a <code>refund</code> row.',
        'Gate refusals never held anything. Relay’s own submit-time refusals and carrier rejections are refunded with one row per wallet per batch: on the default journal path after the caller heard <code>queued</code>, on the synchronous path before. Receipt refunds are one row per tenant, currency and campaign per settler batch.'],
      refs: ['internal/domain/messaging/state.go::EffectOf', 'internal/sending/coalesce.go::settledRows', 'internal/sending/coalesce.go::Service.settleMixedBatch'] },

    { title: 'Another batch spent it first', short: 'Hold refused', tag: 'Case',
      show: ['hold', 'outcome', 'keep', 'refund', 'seg', 'price', 'rate', 'rates', 'ledger', 'balances', 'batch', 'history'],
      focus: ['batch', 'hold', 'balances'], hot: ['hold'],
      stats: { bal: { v: 'too low', tone: 'bad' } },
      flows: [{ path: ['batch', 'hold', 'ledger', 'balances'], kind: 'fail', n: 1, once: true }],
      pills: [
        { at: 'hold', text: 'insufficient_balance', icon: 'x', warn: true },
        { at: 'balances', text: 'ErrInsufficientFunds', icon: 'lock' },
      ],
      changed: [
        { sign: '+', text: 'Under the lock, the debit is too large' },
        { sign: '-', text: 'That wallet’s messages leave the batch' },
        { sign: '~', text: 'Other tenants in the batch carry on' },
      ],
      body: ['The gate checked the balance it read, but a batch for the same tenant on a campaign page may spend it before this hold lands. Under the lock, the debit is larger than the balance and the ledger returns <code>ErrInsufficientFunds</code>.',
        'That wallet’s messages are answered <code>insufficient_balance</code> and dropped from the batch. Nothing was charged, so nothing is recorded. Other tenants in the same batch carry on.'],
      refs: ['internal/sending/coalesce.go::Service.holdForBatch'] },

    { title: 'The money path, in one line', short: 'Summary', tag: 'Insight',
      show: ['hold', 'outcome', 'keep', 'refund', 'seg', 'price', 'rate', 'rates', 'ledger', 'balances', 'batch', 'history'],
      focus: ['seg', 'price', 'rate', 'rates', 'batch', 'hold', 'ledger', 'balances', 'outcome', 'keep', 'refund'], hot: ['ledger'],
      stats: { seg: 'counted', cost: 'held', bal: 'exact' },
      flows: [
        { path: ['seg', 'price', 'hold', 'ledger', 'balances'], kind: 'money', n: 2 },
        { path: ['outcome', 'refund', 'ledger'], kind: 'money', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'ledger', text: 'the ledger is the truth', icon: 'receipt' },
      ],
      changed: [
        { sign: '~', text: 'Segments × rate, held in one locked row' },
        { sign: '~', text: 'Delivery keeps it, every other ending refunds' },
        { sign: '+', text: 'Balance moved in the ledger’s transaction' },
      ],
      body: ['Segments × rate gives the price; one locked ledger row per wallet holds it; delivery keeps it; every other ending refunds it with a row of its own. Holds on the journal path take ids derived from the batch; refunds on every path are recorded once per message in <code>message_releases</code>.',
        'The ledger is the truth: the balance is just its running total, moved in the same transaction.'],
      idea: 'A customer is charged only for messages that arrived, and the ledger can prove it row by row.' },
  ],
});

/* Lesson 5, "Answer first, deliver after". Left: what happens before the caller hears back
   (journal on disk, hold in Postgres, answer). Right: what finishBatch does afterwards, with
   ClickHouse and the carrier side by side.

     back     routes [3,2] ⇢ connector [7,2] → carrier [11,2]
              send journal [3,6] → finishBatch [7,6] → ClickHouse [11,6] ⇠ reconciler [11,10]
     front    callers [-0.5,10] ← gated batch [3,10] → Postgres [7,10]

   A 4-tile lattice, so blocks, labels and callouts never touch.

   Lanes: the journal's entries, the 256 batches that may sit between answered and finished, and
   the 48-hour validity window the reconciler enforces. */
RELAY.lesson({
  id: 'answer-first', chapter: 'send', order: 5, title: 'Answer first, deliver after', minutes: 10, level: 'Advanced',
  summary: 'The send journal: how Relay answers in milliseconds, then writes rows, talks to carriers and settles in the background without losing or doubling a message.',
  learn: [
    { text: 'Why the journal is written before the money moves', at: 1 },
    { text: 'What happens after the caller has its answer', at: 4 },
    { text: 'How a route and a carrier verdict become a status', at: 6 },
    { text: 'How a crash is recovered without sending twice', at: 8 },
  ],
  stats: [
    { id: 'answer', label: 'Caller answered', icon: 'inbox' },
    { id: 'status', label: 'Status', icon: 'message' },
    { id: 'p50', label: 'Median answer', icon: 'clock' },
  ],

  scene: {
    label: 'The send journal and the background finish',
    nodes: [
      { id: 'routes', kind: 'db', at: [3, 2], tone: 'violet', icon: 'route', label: 'Routes', sub: 'SelectRoute' },
      { id: 'connector', kind: 'block', at: [7, 2], tone: 'blue', icon: 'plug', label: 'Connector', sub: 'Submit' },
      { id: 'carrier', kind: 'tower', at: [11, 2], tone: 'orange', icon: 'antenna', label: 'Carrier', sub: 'operator SMSC' },
      { id: 'journal', kind: 'disk', at: [3, 6], tone: 'sand', icon: 'disk', label: 'Send journal', sub: 'fsync first' },
      { id: 'finish', kind: 'block', at: [7, 6], tone: 'blue', icon: 'cpu', label: 'finishBatch', sub: 'background' },
      { id: 'ch', kind: 'db', at: [11, 6], tone: 'orange', icon: 'layers', label: 'ClickHouse', sub: 'message rows' },
      { id: 'reconciler', kind: 'block', at: [11, 10], tone: 'slate', icon: 'clock', label: 'Reconciler', sub: 'expires', size: 1.8, height: 0.9 },
      { id: 'batch', kind: 'block', at: [3, 10], tone: 'mint', icon: 'layers', label: 'Gated batch', sub: 'from Coalescer' },
      { id: 'pg', kind: 'db', at: [7, 10], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'holds, refunds' },
      { id: 'callers', kind: 'crowd', at: [-0.5, 10], size: [2.6, 2], count: 9, tone: 'slate', label: 'Callers', sub: '202 queued' },
    ],
    wires: [
      { id: 'w-batch-journal', from: 'batch', to: 'journal', via: [] },
      { id: 'w-batch-pg', from: 'batch', to: 'pg', via: [] },
      { id: 'w-batch-callers', from: 'batch', to: 'callers', via: [] },
      { id: 'w-journal-finish', from: 'journal', to: 'finish', via: [] },
      { id: 'w-finish-pg', from: 'finish', to: 'pg', via: [] },
      { id: 'w-finish-ch', from: 'finish', to: 'ch', via: [] },
      { id: 'w-finish-connector', from: 'finish', to: 'connector', via: [] },
      { id: 'w-routes-connector', from: 'routes', to: 'connector', via: [], dash: true },
      { id: 'w-connector-carrier', from: 'connector', to: 'carrier', via: [] },
      { id: 'w-reconciler-ch', from: 'reconciler', to: 'ch', via: [], dash: true },
    ],
    lanes: [
      { id: 'entries', from: [-1, 5], to: [-1, 8], label: '4 entries per batch' },
      { id: 'slots', from: [1.4, 12.4], to: [4.8, 12.4], label: '256 batch slots' },
      { id: 'window', from: [13.4, 8.2], to: [13.4, 11.8], label: '48 h validity window' },
    ],
  },

  steps: [
    { title: 'Every caller waited for the carrier', short: 'The problem', tag: 'Problem',
      show: ['batch', 'pg', 'finish', 'ch', 'connector', 'carrier', 'callers'],
      focus: ['batch', 'ch', 'carrier', 'callers'],
      stats: { answer: 'after the carrier', status: 'sent', p50: { v: '434 ms', tone: 'bad' } },
      flows: [
        { path: ['batch', 'pg', 'finish', 'ch'], kind: 'msg', n: 1, once: true },
        { path: ['finish', 'connector', 'carrier'], kind: 'msg', n: 1, once: true, delay: 1.5 },
        { path: ['batch', 'callers'], kind: 'ok', n: 1, once: true, delay: 3.2 },
      ],
      pills: [
        { at: 'callers', text: '434 ms median', icon: 'clock', warn: true },
        { at: 'ch', text: 'flush interval, twice', icon: 'layers' },
      ],
      changed: [
        { sign: '+', text: 'Answer waited on two ClickHouse writes' },
        { sign: '+', text: 'and on the operator’s verdict' },
      ],
      body: ['The send API used to answer only after two ClickHouse writes and the operator’s verdict: 434 ms at the median, at 300 sends a second on the 2-CPU server (commit efbc646). Most of it was the ClickHouse writer’s flush interval, twice.',
        'An OTP integration does not need the carrier’s verdict in the response. It needs to know the message is safe, paid for, and will be sent exactly once.'],
      idea: 'Make the message durable on local disk, then answer. Everything slow happens after.' },

    { title: 'Write it down first', short: 'Journal', tag: 'Key idea',
      show: ['batch', 'pg', 'finish', 'ch', 'connector', 'carrier', 'callers', 'journal', 'entries'],
      focus: ['batch', 'journal', 'entries'], hot: ['journal'],
      stats: { answer: 'not yet', status: 'accepted' },
      flows: [{ path: ['batch', 'journal'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'journal', text: '“accepted” entry', icon: 'disk' },
        { at: 'batch', text: 'journal before money', icon: 'wallet' },
      ],
      changed: [
        { sign: '+', text: 'acceptBatch writes the batch to disk' },
        { sign: '~', text: 'Batches milliseconds apart share an fsync' },
        { sign: '~', text: 'Journal first, then the money' },
      ],
      body: ['<code>acceptBatch</code> writes the whole batch, its first message rows and its outbound submissions, to the <span class="term">send journal</span> on disk. Batches accepted within the same couple of milliseconds share one fsync.',
        'Journal before money, on purpose. With the hold first, a process killed between the two kept a customer’s money for messages that existed nowhere: found by a hard kill at a thousand sends a second.'],
      refs: ['internal/sending/send_journal.go::Service.acceptBatch', 'internal/sending/send_journal.go::SendJournal', 'internal/sending/send_journal.go::journalAccepted'] },

    { title: 'Then take the money', short: 'Hold', tag: 'How it works',
      show: ['batch', 'pg', 'finish', 'ch', 'connector', 'carrier', 'callers', 'journal', 'entries'],
      focus: ['batch', 'pg'], hot: ['pg'],
      stats: { status: 'held' },
      flows: [{ path: ['batch', 'pg'], kind: 'money', n: 2 }],
      pills: [
        { at: 'pg', text: 'one hold per tenant', icon: 'wallet' },
        { at: 'journal', text: 'no hold? dropped, unpaid', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'One hold per tenant and currency' },
        { sign: '~', text: 'A short wallet takes nothing' },
        { sign: '-', text: 'Died before the hold: messages dropped' },
      ],
      body: ['Then one hold per tenant and currency, each with an id derived from the batch. A wallet that cannot cover its share takes nothing; its messages are answered <code>insufficient_balance</code> and removed from the batch.',
        'If the process dies before the hold, the journal names holds that were never taken. Recovery sees that and drops those messages: nobody was answered and nothing was paid.'],
      refs: ['internal/sending/coalesce.go::Service.holdForBatch', 'internal/sending/send_journal.go::onlyMessages'] },

    { title: 'Answer the callers', short: 'Answer', tag: 'Numbers',
      show: ['batch', 'pg', 'finish', 'ch', 'connector', 'carrier', 'callers', 'journal', 'entries', 'slots'],
      focus: ['batch', 'callers', 'slots'], hot: ['callers'],
      stats: { answer: 'now', status: 'queued', p50: { v: '2.8 ms', tone: 'good' } },
      flows: [{ path: ['batch', 'callers'], kind: 'ok', n: 3 }],
      pills: [
        { at: 'callers', text: '202, status queued', icon: 'check', tone: 'green' },
        { at: 'pg', text: 'all slots taken: wait', icon: 'hourglass' },
      ],
      changed: [
        { sign: '+', text: '202: queued, or rejected with a code' },
        { sign: '+', text: 'Median 2.8 ms at 300 sends a second' },
        { sign: '~', text: 'At most 256 batches answered, unfinished' },
      ],
      body: ['Each caller gets <code>202</code>: <code>queued</code> with its id, segments and cost, or <code>rejected</code> with the gate’s code. Measured in commit efbc646 on the 2-CPU copy of production with a 30 ms operator: median 2.8 ms at 300 sends a second, 6.9 ms at 1,000, 43 ms at 2,000.',
        'At most 256 batches may sit between answered and finished. When all slots are taken, the next caller waits: a slow operator cannot become unbounded memory.'],
      refs: ['internal/sending/send_journal.go::journalSlots=256', 'internal/sending/send_journal.go::slowJournalSync'] },

    { title: 'Rows and submission, side by side', short: 'Finish', tag: 'How it works',
      show: ['batch', 'pg', 'finish', 'ch', 'connector', 'carrier', 'callers', 'journal', 'entries', 'slots'],
      focus: ['journal', 'finish', 'ch', 'connector'], hot: ['finish'],
      stats: { answer: 'done', status: 'queued' },
      flows: [
        { path: ['journal', 'finish'], kind: 'ok', n: 1, once: true },
        { path: ['finish', 'ch'], kind: 'ok', n: 2, delay: 0.8 },
        { path: ['finish', 'connector'], kind: 'msg', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'journal', text: '“handed” fsynced', icon: 'disk' },
        { at: 'finish', text: '2-minute limit', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'Rows and submission at the same time' },
        { sign: '+', text: '“handed” fsynced before any gateway' },
        { sign: '-', text: 'No retry in the running process' },
      ],
      body: ['<code>finishBatch</code> runs in the background with a 2-minute limit. The queued rows go to ClickHouse at the same time as the submission, not before: the journal already holds them, and an OTP should not wait on ClickHouse to reach the operator.',
        'Before anything reaches a gateway, a <code>handed</code> entry is fsynced. The ClickHouse writer flushes as soon as rows wait, up to 50,000 rows. If any step fails, the batch is released and left for the next boot; there is no retry in the running process.'],
      refs: ['internal/sending/send_journal.go::Service.finishBatch', 'internal/sending/send_journal.go::finishBatchTimeout=2*time.Minute', 'internal/store/message_writer.go::NewMessageWriter', 'internal/api/campaigns.go::Server.StartSettlement'] },

    { title: 'Which carrier, which route', short: 'Route', tag: 'How it works',
      show: ['batch', 'pg', 'finish', 'ch', 'connector', 'carrier', 'callers', 'journal', 'entries', 'slots', 'routes'],
      focus: ['routes', 'connector', 'carrier'], hot: ['routes'],
      flows: [{ path: ['routes', 'connector', 'carrier'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'routes', text: 'priority, cost, carrier', icon: 'route' },
        { at: 'carrier', text: 'DLT entity, template id', icon: 'shield' },
      ],
      changed: [
        { sign: '+', text: 'Route chosen once per corridor' },
        { sign: '~', text: 'RCS: the gateway is the carrier' },
        { sign: '+', text: 'Indian SMS carries its DLT ids' },
      ],
      body: ['The route was chosen while the batch was planned, once per corridor. For RCS the gateway is the carrier, and its route row is looked up by name. Otherwise <code>SelectRoute</code> takes the active route for the country and channel, ordered by priority, then cost per segment, then carrier.',
        'Recording the wrong carrier blames the wrong network for every failure in the deliverability report. Indian SMS also carries the DLT entity id and template id.'],
      refs: ['internal/sending/service.go::Service.resolvePath', 'internal/store/operator.go::SelectRoute', 'internal/store/operator.go::SelectRouteForCarrier', 'internal/sending/service.go::Service.dltIDs', 'internal/sending/coalesce.go::Service.submitOutbound'] },

    { title: 'What the carrier said', short: 'Verdicts', tag: 'Key idea',
      show: ['batch', 'pg', 'finish', 'ch', 'connector', 'carrier', 'callers', 'journal', 'entries', 'slots', 'routes'],
      focus: ['connector', 'carrier', 'finish', 'journal'], hot: ['connector'],
      stats: { status: 'sent' },
      flows: [
        { path: ['carrier', 'connector', 'finish'], kind: 'ok', n: 2 },
        { path: ['finish', 'journal'], kind: 'ok', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'journal', text: '“verdicts” fsynced', icon: 'disk' },
        { at: 'carrier', text: 'accepted = sent', icon: 'check', tone: 'green' },
      ],
      changed: [
        { sign: '+', text: 'Verdicts fsynced before they are used' },
        { sign: '~', text: 'SUBMIT_TIMEOUT: submitted, hold stays' },
        { sign: '~', text: 'Refusals and rejections are refunded' },
      ],
      body: ['The verdicts are fsynced as a <code>verdicts</code> entry before anything is written from them. Then each becomes a status: accepted is <code>accepted</code>, shown as “sent”. <code>SUBMIT_TIMEOUT</code> is <code>submitted</code>: the operator may have it, so the hold stays.',
        'Relay’s own refusals (<code>NO_OPERATOR_BIND</code>, <code>DLT_IDS_MISSING</code>, <code>OUTSIDE_PROMOTIONAL_WINDOW</code>) are <code>rejected</code> and refunded. Anything else is <code>carrier_rejected</code> and refunded. If the gateway call itself errors, every message stays queued with its hold, is not retried, and is refunded when the reconciler expires it after 48 hours.'],
      refs: ['internal/sending/service.go::outcomeOf', 'internal/sending/service.go::ourRefusals', 'internal/sending/send_journal.go::journalVerdicts', 'internal/sending/reconciler.go::DefaultValidityWindow=48*time.Hour'] },

    { title: 'Settle and close the batch', short: 'Finished', tag: 'How it works',
      show: ['batch', 'pg', 'finish', 'ch', 'connector', 'carrier', 'callers', 'journal', 'entries', 'slots', 'routes'],
      focus: ['finish', 'ch', 'pg', 'journal'], hot: ['finish'],
      flows: [
        { path: ['finish', 'pg'], kind: 'money', n: 1 },
        { path: ['finish', 'ch'], kind: 'ok', n: 2, delay: 0.8 },
        { path: ['finish', 'journal'], kind: 'ok', n: 1, delay: 1.6 },
      ],
      pills: [
        { at: 'pg', text: 'refunds first, once each', icon: 'refresh' },
        { at: 'journal', text: '“finished” entry', icon: 'check' },
      ],
      changed: [
        { sign: '~', text: 'Refunds first, one per message' },
        { sign: '+', text: 'Settled rows: version 2 of each message' },
        { sign: '+', text: 'Answers stored on idempotency keys' },
      ],
      body: ['First the refunds, one per message through <code>message_releases</code>, before the settled rows, so neither a replay nor the reconciler can refund twice. Then the rows, as version 2 of each message. Then the callers’ answers on their idempotency keys.',
        'Last, a <code>finished</code> entry. A journal segment (20,000 entries or one minute) is deleted once every batch in it has finished.'],
      refs: ['internal/sending/send_journal.go::Service.finishBatch', 'internal/store/holds.go::ReleaseHolds', 'internal/sending/coalesce.go::settledRows', 'internal/sending/send_journal.go::journalFinished', 'internal/sending/send_journal.go::journalSegmentEntries=20_000', 'internal/sending/send_journal.go::journalSegmentAge=time.Minute'] },

    { title: 'The process dies mid-batch', short: 'Crash', tag: 'Case',
      show: ['batch', 'pg', 'finish', 'ch', 'connector', 'carrier', 'callers', 'journal', 'entries', 'slots', 'routes', 'reconciler', 'window'],
      focus: ['journal', 'finish', 'reconciler', 'ch', 'window'], hot: ['journal'],
      stats: { status: 'recovered' },
      flows: [
        { path: ['journal', 'finish', 'connector'], kind: 'msg', n: 1, once: true },
        { path: ['reconciler', 'ch'], kind: 'fail', n: 1, once: true, delay: 1.4 },
      ],
      pills: [
        { at: 'reconciler', text: 'handed, no verdict', icon: 'clock' },
        { at: 'journal', text: 'RecoverSends at boot', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'Never handed: submitted, exactly once' },
        { sign: '~', text: 'Has verdicts: finished from them' },
        { sign: '~', text: 'Handed, no verdict: waits for the reconciler' },
      ],
      body: ['At the next boot <code>RecoverSends</code> finishes each unfinished batch. Never handed: submitted then, exactly once, however old. Has verdicts: finished from them. Handed without verdicts: it was on the wire, so it stays queued with its hold until the reconciler expires and refunds it after 48 hours.',
        'It runs after the SMPP binds and the RCS accounts come up, so a recovered RCS message goes to its carrier, not the sandbox. Only Verify codes stay off disk; one caught before hand-off is expired and refunded. An OTP sent through <code>POST /v1/messages</code> is journaled and sent late.'],
      idea: 'A hard kill at 1,000 sends a second: 11,689 answered, 11,689 found afterwards, none sent twice, wallets equal to message costs.',
      refs: ['internal/sending/send_journal.go::Service.RecoverSends', 'internal/sending/send_journal.go::Service.paidFor', 'internal/store/wallet.go::LedgerEntryExists', 'cmd/control-api/main.go::bootCarriersThenResume', 'internal/sending/reconciler.go::DefaultValidityWindow=48*time.Hour'] },

    { title: 'No journal: the synchronous path', short: 'Journal off', tag: 'Case',
      show: ['batch', 'pg', 'finish', 'ch', 'connector', 'carrier', 'callers', 'journal', 'entries', 'slots', 'routes', 'reconciler', 'window'],
      focus: ['batch', 'pg', 'finish', 'ch', 'connector', 'callers'], hot: ['finish'],
      stats: { answer: 'after the carrier', status: 'sent', p50: { v: 'slower', tone: 'bad' } },
      flows: [
        { path: ['batch', 'pg', 'finish', 'connector', 'carrier'], kind: 'msg', n: 1, once: true },
        { path: ['batch', 'callers'], kind: 'ok', n: 1, once: true, delay: 2.6 },
      ],
      pills: [
        { at: 'journal', text: 'disk refused', icon: 'x', warn: true },
        { at: 'callers', text: 'answered after carrier', icon: 'hourglass' },
      ],
      changed: [
        { sign: '~', text: 'Hold, rows, submit, settle, then answer' },
        { sign: '+', text: 'Refunds land before any caller is told' },
        { sign: '-', text: 'No journal: slower, exactly as safe' },
      ],
      body: ['With <code>SEND_JOURNAL_DIR</code> set empty, if the journal fails to open at boot, if the disk refuses the write, or if a batch waits past its 30-second cap for a free slot, it goes the old way: hold, queued rows to ClickHouse, submit, settle, and only then answer each caller with the carrier’s verdict.',
        'Refunds land before any caller is told, so a caller reading its balance at once sees the money back. It is slower, and exactly as safe as it always was.'],
      refs: ['internal/sending/coalesce.go::Service.recordMixedQueued', 'internal/sending/coalesce.go::Service.submitMixedBatch', 'internal/sending/coalesce.go::Service.settleMixedBatch', 'internal/platform/config/config.go::Config', 'internal/sending/coalesce.go::coalesceTimeout=30*time.Second'] },

    { title: 'Four entries, no loss', short: 'Summary', tag: 'Insight',
      show: ['batch', 'pg', 'finish', 'ch', 'connector', 'carrier', 'callers', 'journal', 'entries', 'slots', 'routes', 'reconciler', 'window'],
      focus: ['batch', 'journal', 'pg', 'callers', 'finish', 'ch', 'connector', 'carrier', 'routes', 'reconciler'], hot: ['journal'],
      stats: { answer: 'after hold', status: 'queued → sent', p50: '2.8 ms' },
      flows: [
        { path: ['batch', 'journal', 'finish', 'connector', 'carrier'], kind: 'msg', n: 2 },
        { path: ['batch', 'callers'], kind: 'ok', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'journal', text: 'four entries, no loss', icon: 'disk' },
        { at: 'callers', text: 'answered after the hold', icon: 'check', tone: 'green' },
      ],
      changed: [
        { sign: '~', text: 'Durable, then answered, then slow work' },
        { sign: '~', text: 'Every step safe to repeat at the next boot' },
        { sign: '-', text: 'A batch maybe on the wire is never resent' },
      ],
      body: ['<code>accepted</code> on disk, the hold in Postgres, the answer, then <code>handed</code>, <code>verdicts</code> and <code>finished</code> while rows, submission and refunds complete in the background.',
        'Each step is safe to repeat at the next boot: rows already written are skipped, ledger ids are fixed, and a batch that may be on the wire is never sent again; it waits for the reconciler.'],
      idea: 'Durable first, answer second, slow work last, and every step safe to repeat.' },
  ],
});
