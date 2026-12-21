/* Chapter 03: Carriers and receipts, in the isometric format.
   Text is the fact-checked chapter from ../lessons/carrier.js (smpp-binds, rcs-fallback,
   receipts-settlement, message-states, no-receipt); the scenes are laid out for the isometric
   floor described in CONTRACT.md. Screen x grows with gx - gy, screen y with gx + gy. */

/* ------------------------------------------------------------------ */
/* 1. Routes and SMPP binds                                            */
/*                                                                     */
/*   back    console [-1,7] → connections [-0.5,4] → Reload [1.75,2.25] (dashed, to the router)    */
/*   main    send [1.5,11.5] → SMPPRouter [4.5,8.5] → binds stacked on one column: A1 [5.75,2.75], */
/*           A2 [8.5,5.5], Jio [11.25,8.25] → Airtel SMSC [8.5,1.5], Jio SMSC [13,6]              */
/*   right   lanes "tokens" and "backoff", clear of the towers;  front   routes [6.5,13]           */
/*   Steps 5-10 hide the console row (console, connections, Reload) to keep callouts clear.    */
/* ------------------------------------------------------------------ */
RELAY.lesson({
  id: 'smpp-binds', chapter: 'carrier', order: 1, title: 'Routes and SMPP binds', minutes: 10, level: 'Intermediate',
  summary: 'How an SMS picks its operator, which live session carries it, and how that session keeps to the speed the operator allows.',
  learn: [
    { text: 'How the routes table picks one carrier, and what it ignores', at: 1 },
    { text: 'How rows in the console become live binds', at: 3 },
    { text: 'How a bind keeps to its TPS and lets Verify codes through first', at: 5 },
    { text: 'What is refused before the wire, and what a throttle ends in', at: 8 },
  ],
  stats: [
    { id: 'reload', label: 'Bind reload', icon: 'refresh' },
    { id: 'tick', label: 'Token tick', icon: 'clock' },
    { id: 'wait', label: 'Throttle wait', icon: 'hourglass' },
    { id: 'result', label: 'Result', icon: 'check' },
  ],

  scene: {
    label: 'Routes, connections and SMPP binds',
    nodes: [
      { id: 'console', kind: 'block', at: [-1, 7], tone: 'slate', icon: 'user', label: 'Operator', sub: 'console', size: 1.6, height: 0.8 },
      { id: 'conns', kind: 'db', at: [-0.5, 4], tone: 'violet', icon: 'database', label: 'connections', sub: 'one row per bind' },
      { id: 'reload', kind: 'block', at: [1.75, 2.25], tone: 'blue', icon: 'refresh', label: 'ReloadSMPP\nBinds', sub: 'every minute' },
      { id: 'send', kind: 'block', at: [1.5, 11.5], tone: 'blue', icon: 'send', label: 'Send\npipeline', sub: 'resolvePath' },
      { id: 'routes', kind: 'db', at: [6.5, 13], tone: 'violet', icon: 'route', label: 'routes', sub: 'SelectRoute' },
      { id: 'router', kind: 'block', at: [4.5, 8.5], tone: 'mint', icon: 'layers', label: 'SMPPRouter', sub: 'connector' },
      { id: 'bindA1', kind: 'block', at: [5.75, 2.75], tone: 'mint', icon: 'plug', label: 'Airtel bind 1', sub: 'tokens + window', size: 1.6, height: 0.9 },
      { id: 'bindA2', kind: 'block', at: [8.5, 5.5], tone: 'mint', icon: 'plug', label: 'Airtel bind 2', sub: 'tokens + window', size: 1.6, height: 0.9 },
      { id: 'jio', kind: 'block', at: [11.25, 8.25], tone: 'mint', icon: 'plug', label: 'Jio bind', sub: 'its own TPS', size: 1.6, height: 0.9 },
      { id: 'airtel', kind: 'tower', at: [8.5, 1.5], tone: 'orange', icon: 'antenna', label: 'Airtel SMSC', sub: 'operator' },
      { id: 'jiosmsc', kind: 'tower', at: [13, 6], tone: 'orange', icon: 'antenna', label: 'Jio SMSC', sub: 'operator' },
    ],
    wires: [
      { id: 'w-console-conns', from: 'console', to: 'conns', via: [[-1, 4]] },
      { id: 'w-conns-reload', from: 'conns', to: 'reload', via: [[1.75, 4]] },
      { id: 'w-reload-router', from: 'reload', to: 'router', via: [[3.5, 2.25], [3.5, 6], [4.5, 6]], dash: true },
      { id: 'w-send-routes', from: 'send', to: 'routes', via: [[1.5, 13]] },
      { id: 'w-send-router', from: 'send', to: 'router', via: [[1.5, 8.5]] },
      { id: 'w-router-a1', from: 'router', to: 'bindA1', via: [[4.5, 2.75]] },
      { id: 'w-router-a2', from: 'router', to: 'bindA2', via: [[4.5, 8.9], [8.5, 8.9]] },
      { id: 'w-router-jio', from: 'router', to: 'jio', via: [[4.5, 9.3], [11.25, 9.3]] },
      { id: 'w-a1-airtel', from: 'bindA1', to: 'airtel', via: [[8.5, 2.75]] },
      { id: 'w-a2-airtel', from: 'bindA2', to: 'airtel', via: [] },
      { id: 'w-jio-jiosmsc', from: 'jio', to: 'jiosmsc', via: [[11.25, 6]] },
    ],
    lanes: [
      { id: 'tokens', from: [9.5, 1], to: [11.25, -0.75], label: 'tokens: 1 s ÷ max_tps' },
      { id: 'retries', from: [11.25, 2.75], to: [13, 1], label: 'backoff 250 ms → 4 s' },
    ],
  },

  steps: [
    { title: 'One SMS, several operators', short: 'The job', tag: 'Problem',
      show: ['send', 'router', 'bindA1', 'bindA2', 'jio', 'airtel', 'jiosmsc'],
      focus: ['send', 'airtel', 'jiosmsc'],
      stats: { reload: '–', tick: '–', wait: '–', result: '–' },
      flows: [{ path: ['send', 'router'], kind: 'msg', n: 2 }],
      pills: [
        { at: [-0.73, 8.92, 0], text: 'checked and paid for', icon: 'check' },
        { at: 'airtel', text: 'too fast: bind dropped', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'A paid message must leave over a live bind' },
        { sign: '+', text: 'The right operator, its speed, its DLT ids' },
      ],
      body: ['A message for an Indian number has been checked and paid for. Now it has to leave over a live session to one mobile operator: the right one, no faster than that operator allows, and carrying the DLT ids the regulator demands.',
        'Get any of those wrong and the operator drops the bind, or drops the message at DLT scrubbing after the customer has paid.'],
      idea: 'SMS leaves Relay over long-lived SMPP sessions called <span class="term">binds</span>. This lesson is about choosing one and keeping it healthy.' },

    { title: 'The routes table picks the carrier', short: 'Routes', tag: 'How it works',
      show: ['send', 'router', 'bindA1', 'bindA2', 'jio', 'airtel', 'jiosmsc', 'routes'],
      focus: ['send', 'routes'], hot: ['routes'],
      flows: [
        { path: ['send', 'routes'], kind: 'msg', n: 1, once: true },
        { path: ['routes', 'send'], kind: 'ok', n: 1, once: true, delay: 1.2 },
      ],
      pills: [
        { at: 'routes', text: 'priority, then cost', icon: 'route' },
        { at: 'router', text: 'no fall-through today', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'One routes row per corridor' },
        { sign: '~', text: 'Ordered by priority, cost, then carrier name' },
        { sign: '-', text: 'Connections are not consulted' },
      ],
      body: ['Each <code>routes</code> row is a corridor: country, channel, carrier, label, priority, cost per segment, compliance standing and status. <code>store.SelectRoute</code> takes the active rows for the country and channel, orders them by priority, then cost, then carrier name, and keeps the first.',
        'It does not look at connections. Disabling a carrier’s only bind does not move its traffic to the next route: those messages are refused <code>NO_OPERATOR_BIND</code>. (The console’s audit line for a disable says corridors “fall through to the next priority”; today they do not.)',
        'A <span class="term">grey</span> route, one not registered with the operator, can only be switched on when the deployment sets <code>ALLOW_GREY_ROUTES</code>.'],
      refs: ['internal/store/operator.go::SelectRoute', 'internal/sending/service.go::Service.resolvePath', 'internal/api/connections.go::Server.DisableConnection', 'db/migrations/00039_operator_connections.sql::routes_country_channel_priority_key', 'internal/platform/config/config.go::AllowGreyRoutes'] },

    { title: 'A connection row describes one bind', short: 'Connections', tag: 'How it works',
      show: ['send', 'router', 'bindA1', 'bindA2', 'jio', 'airtel', 'jiosmsc', 'routes', 'console', 'conns'],
      focus: ['console', 'conns'], hot: ['conns'],
      flows: [{ path: ['console', 'conns'], kind: 'msg', n: 1, once: true }],
      pills: [
        { at: 'conns', text: 'created disabled', icon: 'lock' },
        { at: 'console', text: 'host, TPS, window', icon: 'settings' },
      ],
      changed: [
        { sign: '+', text: 'One connection row per bind' },
        { sign: '~', text: 'Every row starts disabled' },
        { sign: '+', text: 'Password sealed with secrets.Box, not hashed' },
      ],
      body: ['An operator enters the host, system id, password, bind type (transmitter, receiver or transceiver), <code>max_tps</code> and window size. Defaults: a window of 10, an enquire_link every 30 s, a reconnect after 5 s.',
        'Every row is created <b>disabled</b>: “a bind that went live the moment it was typed would put customer traffic on an untested path.” The password is encrypted with <code>secrets.Box</code>, not hashed, because it must be presented to the operator on every bind.',
        'Rows carry an environment, <code>live</code> or <code>test</code>. A server binds only the rows of its own <code>SMPP_ENVIRONMENT</code>.'],
      refs: ['db/migrations/00039_operator_connections.sql::max_tps', 'internal/api/connections.go::Server.CreateConnection', 'internal/platform/secrets/secrets.go::Box'] },

    { title: 'Every minute the binds follow the table', short: 'Reload', tag: 'How it works',
      show: ['send', 'router', 'bindA1', 'bindA2', 'jio', 'airtel', 'jiosmsc', 'routes', 'console', 'conns', 'reload'],
      focus: ['conns', 'reload', 'router', 'bindA1', 'bindA2', 'jio'], hot: ['reload'],
      stats: { reload: 'every 1 min' },
      flows: [
        { path: ['conns', 'reload', 'router'], kind: 'ok', n: 2 },
        { path: ['router', 'bindA1'], kind: 'ok', n: 1, delay: 1.4 },
        { path: ['router', 'bindA2'], kind: 'ok', n: 1, delay: 1.4 },
        { path: ['router', 'jio'], kind: 'ok', n: 1, delay: 1.4 },
      ],
      pills: [
        { at: 'reload', text: 'at boot, then every min', icon: 'clock' },
        { at: 'router', text: 'dial gives up after 10 s', icon: 'plug', small: true },
        { at: [-3.05, 5.2, 0], text: 'bound, unbound or error', icon: 'eye' },
      ],
      changed: [
        { sign: '+', text: 'ReloadSMPPBinds hands the set to SMPPRouter.Sync' },
        { sign: '~', text: 'Unchanged binds stay up, changed ones redial' },
        { sign: '+', text: 'Each connection’s health goes back to the console' },
      ],
      body: ['<code>ReloadSMPPBinds</code> reads every active connection for this environment, turns each into an <code>SMPPConfig</code> and hands the set to <code>SMPPRouter.Sync</code>. It runs at boot and then every minute, so an enabled connection carries traffic within a minute and a failed dial is retried.',
        'An unchanged bind stays up, a changed one redials, and new ones dial in parallel “so one dead host does not delay every other connection”. A dial gives up after 10 s. Each connection’s health goes back to the console as bound, unbound or error.'],
      refs: ['internal/api/connections.go::Server.ReloadSMPPBinds', 'internal/connector/smpp.go::SMPPRouter.Sync', 'internal/connector/smpp.go::SMPPConfig', 'internal/connector/smpp.go::smppDialTimeout=10 * time.Second', 'internal/store/connections.go::RecordConnectionHealth'] },

    { title: 'Round robin across a carrier’s binds', short: 'Round robin', tag: 'How it works',
      show: ['send', 'router', 'bindA1', 'bindA2', 'jio', 'airtel', 'jiosmsc', 'routes'],
      focus: ['send', 'router', 'bindA1', 'bindA2', 'airtel'], hot: ['router'],
      flows: [
        { path: ['send', 'router', 'bindA1', 'airtel'], kind: 'msg', n: 2 },
        { path: ['send', 'router', 'bindA2', 'airtel'], kind: 'msg', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'router', text: 'next bind in turn', icon: 'refresh' },
        { at: [6.09, 6.31, 0], text: 'no health check', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'One atomic counter picks the next bind' },
        { sign: '~', text: 'Receiver binds are never on the list' },
        { sign: '-', text: 'No health check on the turn' },
      ],
      body: ['The route said AIRTEL. <code>SMPPRouter.Submit</code> hands each message to the next of that carrier’s binds in turn, using one atomic counter, then submits every bind’s share at once. Each bind honours its own TPS and window, but shares are equal, not weighted by TPS. A <span class="term">receiver</span> bind is never on the list.',
        'Today the turn has no health check. A bind that is down or rebinding keeps its share: those messages wait for tokens, or fail to write and go to the late path, which refuses them <code>NO_OPERATOR_BIND</code> if the bind closes.'],
      refs: ['internal/connector/smpp.go::SMPPRouter.Submit', 'internal/connector/smpp.go::SMPPRouter', 'internal/connector/smpp.go::SMPPBind.sendLater'] },

    { title: 'A token bucket inside every bind', short: 'Speed limit', tag: 'Key idea',
      show: ['send', 'router', 'bindA1', 'bindA2', 'jio', 'airtel', 'jiosmsc', 'routes', 'tokens'],
      focus: ['bindA1', 'airtel', 'tokens'], hot: ['bindA1'],
      stats: { tick: '1 s ÷ TPS' },
      flows: [{ path: ['bindA1', 'airtel'], kind: 'msg', n: 4 }],
      pills: [
        { at: 'bindA1', text: 'window: 10 in flight', icon: 'layers' },
        { at: [9.65, -0.6, 0], text: '4,811 → 8,057 a second', icon: 'gauge', small: true },
      ],
      changed: [
        { sign: '+', text: 'A token for every submit_sm' },
        { sign: '~', text: 'Above 1,000 TPS: a tick every millisecond' },
        { sign: '-', text: 'Unused tokens are not saved' },
      ],
      body: ['A bind may only write a <code>submit_sm</code> when it holds a token. Up to 1,000 TPS it issues one per tick at <code>1 s ÷ max_tps</code>; above that it ticks every millisecond and hands out <code>max_tps ÷ 1000</code> per tick, carrying the fraction. Unused tokens are not saved, so a quiet bind never bursts.',
        'One tick per message capped a 10,000 TPS bind at 4,811 a second; the millisecond tick carried 8,057, still below the contracted 10,000. The commit records no other test conditions. The window is a second limit: at most <code>window_size</code> submits waiting for an answer.',
        'So a bind sends at most window ÷ answer time: a window of 10 at the 100 ms answer Relay plans for is 100 a second, a fifth of Airtel’s 500–600 TPS. Boot logs a warning for each bind whose window cannot reach its <code>max_tps</code>. A worker pool sized to the window keeps it full.'],
      idea: 'Exceeding an operator’s contracted TPS is how a bind gets dropped, so the limit lives in the bind itself, not in any caller.',
      refs: ['internal/connector/smpp.go::tokenInterval', 'internal/connector/smpp.go::SMPPBind.issueTokens', 'internal/connector/smpp.go::SMPPBind.exchange', 'internal/connector/smpp_window.go::SMPPWindowCeiling', 'internal/connector/smpp_window.go::SMPPExpectedResponse=100 * time.Millisecond', 'internal/api/connections.go::smppWindowWarnings', 'internal/connector/smpp.go::SMPPBind.Submit', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'Verify codes first, bulk still moves', short: 'Priority', tag: 'How it works',
      show: ['send', 'router', 'bindA1', 'bindA2', 'jio', 'airtel', 'jiosmsc', 'routes', 'tokens'],
      focus: ['router', 'bindA1', 'airtel', 'tokens'], hot: ['bindA1'],
      flows: [
        { path: ['router', 'bindA1', 'airtel'], kind: 'msg', n: 4, label: 'priority' },
        { path: ['router', 'bindA1', 'airtel'], kind: 'msg', n: 1, delay: 0.9, label: 'bulk' },
      ],
      pills: [
        { at: 'bindA1', text: 'bulk ≥ 1 token in 5', icon: 'gauge' },
        { at: 'router', text: 'Verify codes: priority', icon: 'bolt' },
        { at: 'airtel', text: 'OTP via API: bulk', icon: 'send', small: true },
      ],
      changed: [
        { sign: '+', text: 'A priority submit gets each token first' },
        { sign: '~', text: 'Bulk is still guaranteed 1 token in 5' },
        { sign: '~', text: 'One window slot kept free for priority' },
      ],
      body: ['A priority submit gets each token first, so bulk filling the bind delays it by at most one tick. Today only codes sent by the Verify API are priority. A one-time code sent through <code>POST /v1/messages</code> or a campaign travels as bulk.',
        'While priority traffic waits, bulk is still guaranteed one token in every five (<code>bulkFloor</code>). Bulk also gets one window slot fewer than the bind has, so a priority submit always has one free. With a window of 1 nothing can be reserved.'],
      refs: ['internal/connector/smpp.go::SMPPBind.issueToken', 'internal/connector/smpp.go::bulkFloor=5', 'internal/connector/smpp.go::SMPPBind', 'internal/api/verify.go::Server.CreateVerification'] },

    { title: 'DLT ids ride on every submit_sm', short: 'DLT', tag: 'How it works',
      show: ['send', 'router', 'bindA1', 'bindA2', 'jio', 'airtel', 'jiosmsc', 'routes', 'tokens'],
      focus: ['bindA1', 'airtel'], hot: ['airtel'],
      flows: [{ path: ['bindA1', 'airtel'], kind: 'msg', n: 2, label: '0x1400 0x1401' }],
      pills: [
        { at: 'bindA1', text: 'GSM-7 or UCS-2 parts', icon: 'layers' },
        { at: 'airtel', text: 'TLV 0x1400 + 0x1401', icon: 'tag' },
        { at: [11.38, 1.22, 0], text: '0x1402 only with a chain', icon: 'alert', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'smppParts splits exactly as billing counted' },
        { sign: '+', text: 'Entity and template id TLVs on every part' },
        { sign: '~', text: 'Chain hash 0x1402 only when configured' },
      ],
      body: ['<code>smppParts</code> builds the PDUs: GSM-7 when every character fits, UCS-2 otherwise (Hindi, most emoji), split into segments with a UDH where needed. The split is billing’s: “what an operator receives must be what the customer was charged for.”',
        'Each part carries TLV 0x1400 (DLT entity id) and 0x1401 (template id). TLV 0x1402, the chain hash TRAI has enforced since 11 December 2024, is added only when a telemarketer chain is configured (<code>DLT_TM_CHAIN</code> or a connection override); otherwise none is sent and nothing refuses the message.',
        'Public sources disagree about the order of 0x1400 and 0x1401, so each connection can override the tags.'],
      refs: ['internal/connector/smpp.go::smppParts', 'internal/connector/smpp.go::TagDLTEntityID=0x1400', 'internal/connector/smpp.go::TagDLTTemplateID=0x1401', 'internal/connector/smpp.go::TagDLTChainHash=0x1402', 'internal/connector/smpp.go::DefaultSMPPProtocol', 'internal/connector/smpp.go::DLTChainHash', 'internal/platform/config/config.go::DLTTelemarketerChain'] },

    { title: 'The operator says “not now”', short: 'Throttled', tag: 'Case',
      show: ['send', 'router', 'bindA1', 'bindA2', 'jio', 'airtel', 'jiosmsc', 'routes', 'tokens', 'retries'],
      focus: ['bindA1', 'airtel', 'retries'], hot: ['airtel'],
      stats: { wait: { v: '250 ms → 4 s', tone: 'bad' }, result: 'retry, up to 6 times' },
      flows: [
        { path: ['bindA1', 'airtel'], kind: 'msg', n: 1, once: true },
        { path: ['airtel', 'bindA1'], kind: 'fail', n: 1, once: true, delay: 1.3 },
        { path: ['bindA1', 'airtel'], kind: 'msg', n: 1, once: true, delay: 2.6 },
      ],
      pills: [
        { at: 'airtel', text: 'ESME_RTHROTTLED', icon: 'x', warn: true },
        { at: 'bindA1', text: 'SUBMIT_TIMEOUT: held', icon: 'hourglass' },
      ],
      changed: [
        { sign: '+', text: 'Throttled: wait 250 ms, doubling to 4 s' },
        { sign: '~', text: 'After 6 retries: carrier_rejected, refunded' },
        { sign: '~', text: 'No answer in 30 s: stays submitted, held' },
      ],
      body: ['<code>ESME_RTHROTTLED</code> and <code>ESME_RMSGQFUL</code> mean “not now”: the operator took nothing, so sending again is not a duplicate. The bind waits 250 ms, doubling up to 4 s, for up to 6 retries, about 12 s in all. Still throttled after that, the message is recorded <code>carrier_rejected</code> with the operator’s code and refunded.',
        'A submit written but unanswered within 30 s is <code>SUBMIT_TIMEOUT</code>: it stays submitted with its money held, because the operator may well have taken it.'],
      refs: ['internal/connector/smpp.go::SMPPBind.exchangeThrottled', 'internal/connector/smpp.go::throttleBackoff=250 * time.Millisecond', 'internal/connector/smpp.go::throttleBackoffMax=4 * time.Second', 'internal/connector/smpp.go::throttleRetries=6', 'internal/connector/smpp.go::smppResponseTimeout=30 * time.Second'] },

    { title: 'Refused before the wire', short: 'Refusals', tag: 'Case',
      show: ['send', 'router', 'bindA1', 'bindA2', 'jio', 'airtel', 'jiosmsc', 'routes', 'tokens', 'retries'],
      focus: ['send', 'router', 'jio'], hot: ['router'],
      stats: { result: { v: 'NO_OPERATOR_BIND', tone: 'bad' } },
      flows: [{ path: ['send', 'router'], kind: 'fail', n: 2 }],
      pills: [
        { at: 'router', text: 'refused before the wire', icon: 'ban', warn: true },
        { at: [-0.73, 8.92, 0], text: 'rejected at cost 0', icon: 'coin' },
        { at: 'jio', text: 'test key: sandbox only', icon: 'key', small: true },
      ],
      changed: [
        { sign: '+', text: 'NO_OPERATOR_BIND, DLT_IDS_MISSING' },
        { sign: '+', text: 'OUTSIDE_PROMOTIONAL_WINDOW, at hand-over only' },
        { sign: '~', text: 'All three recorded rejected at cost 0' },
      ],
      body: ['A carrier with no bind that can submit gets <code>NO_OPERATOR_BIND</code>. An Indian message missing its entity or template id gets <code>DLT_IDS_MISSING</code>. A promotional message handed to the bind after the window closed gets <code>OUTSIDE_PROMOTIONAL_WINDOW</code>; that is checked once, at hand-over, not again on the late path. All three are recorded <code>rejected</code> at cost 0.',
        'With no connection rows at all, live SMS is refused at the gate as channel unavailable. Only sends made with a test key go to the sandbox, simulated at cost 0.'],
      refs: ['internal/connector/smpp.go::SMPPRouter.Submit', 'internal/sending/service.go::ourRefusals', 'internal/connector/smpp.go::SMPPBind.submitOne', 'internal/api/channels.go::Server.channelDisposition'] },

    { title: 'What a bind guarantees', short: 'Summary', tag: 'Insight',
      show: ['send', 'router', 'bindA1', 'bindA2', 'jio', 'airtel', 'jiosmsc', 'routes', 'console', 'conns', 'reload', 'tokens', 'retries'],
      focus: ['conns', 'reload', 'router', 'bindA1', 'bindA2', 'jio', 'airtel', 'jiosmsc'], hot: ['router'],
      flows: [
        { path: ['send', 'router', 'bindA1', 'airtel'], kind: 'msg', n: 2 },
        { path: ['send', 'router', 'jio', 'jiosmsc'], kind: 'msg', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'router', text: 'one route, no failover', icon: 'route' },
        { at: 'airtel', text: 'accepted ≠ delivered', icon: 'receipt', small: true },
      ],
      changed: [
        { sign: '~', text: 'One route per country and channel' },
        { sign: '~', text: 'Each bind keeps its own TPS and window' },
        { sign: '+', text: 'Next: whether it arrived, by receipt' },
      ],
      body: ['<ul><li>One route per country and channel picks the carrier, with no failover.</li><li>The console’s rows become binds within a minute, for this environment only.</li><li>Each bind keeps its own TPS and window; Verify codes go first without starving bulk.</li><li>Throttling is retried for about 12 s, then refunded; missing binds and DLT ids are refused up front, free.</li></ul>'],
      idea: 'An accepted <code>submit_sm</code> only means the operator took the message. Whether it arrived comes back later as a receipt.',
      refs: ['internal/connector/smpp.go::DialSMPP'] },
  ],
});

/* ------------------------------------------------------------------ */
/* 2. RCS and falling back to SMS                                      */
/*                                                                     */
/*   left     Postgres [-1,8] → ReloadRCS [-1,4] → RCSRouter [3,4]; Postgres → send [3,8]       */
/*   back     five vendor towers in a staircase along gy = 0: Airtel [3,0], Vi [5.5,0],           */
/*            Jio [8,0], Trustsignal [10.5,0], Google [13,0], fed by one trunk at gy = 2          */
/*   front    send → SMS binds [8,8] ← carrier webhook [13,8] ← Google;  fakes [3,12]             */
/* ------------------------------------------------------------------ */
RELAY.lesson({
  id: 'rcs-fallback', chapter: 'carrier', order: 2, title: 'RCS and falling back to SMS', minutes: 8, level: 'Intermediate',
  summary: 'How an RCS message finds a vendor and a brand agent, when a recipient goes to SMS instead, and what WhatsApp and email are today.',
  learn: [
    { text: 'The five RCS vendors and how Relay holds their accounts', at: 1 },
    { text: 'How a vendor is chosen for one message', at: 3 },
    { text: 'The three reasons a recipient moves to the fallback leg', at: 4 },
    { text: 'Why a fallback follows “undelivered” and never “expired”', at: 6 },
  ],
  stats: [
    { id: 'vendor', label: 'Vendor', icon: 'antenna' },
    { id: 'leg', label: 'Leg', icon: 'route' },
    { id: 'reason', label: 'Reason', icon: 'alert' },
  ],

  scene: {
    label: 'RCS vendors, the RCS router and the SMS fallback',
    nodes: [
      { id: 'pg', kind: 'db', at: [-1, 8], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'accounts, launches' },
      { id: 'reload', kind: 'block', at: [-1, 4], tone: 'blue', icon: 'refresh', label: 'ReloadRCS\nConnections', sub: 'every minute' },
      { id: 'send', kind: 'block', at: [3, 8], tone: 'blue', icon: 'send', label: 'Send\npipeline', sub: 'rcsPath, chooseLeg' },
      { id: 'rcsrouter', kind: 'block', at: [3, 4], tone: 'mint', icon: 'layers', label: 'RCSRouter', sub: 'paced accounts' },
      { id: 'airtel', kind: 'tower', at: [3, 0], tone: 'orange', icon: 'antenna', label: 'Airtel IQ', sub: 'Basic login' },
      { id: 'vi', kind: 'tower', at: [5.5, 0], tone: 'orange', icon: 'antenna', label: 'Vi RBM', sub: 'OAuth, cached' },
      { id: 'jio', kind: 'tower', at: [8, 0], tone: 'orange', icon: 'antenna', label: 'Jio JBM', sub: 'per assistant' },
      { id: 'ts', kind: 'tower', at: [10.5, 0], tone: 'orange', icon: 'antenna', label: 'Trustsignal', sub: 'via Sigmo' },
      { id: 'google', kind: 'tower', at: [13, 0], tone: 'orange', icon: 'antenna', label: 'Google RBM', sub: 'service acct' },
      { id: 'hook', kind: 'block', at: [13, 8], tone: 'blue', icon: 'inbox', label: 'Carrier\nwebhook', sub: 'receipt → Settler' },
      { id: 'smpp', kind: 'block', at: [8, 8], tone: 'mint', icon: 'plug', label: 'SMPP binds', sub: 'SMS fallback leg' },
      { id: 'fakes', kind: 'block', at: [3, 12], tone: 'slate', icon: 'mail', label: 'WhatsApp,\nemail', sub: 'onboarding fakes', size: 1.6, height: 0.9 },
    ],
    wires: [
      { id: 'w-pg-reload', from: 'pg', to: 'reload', via: [] },
      { id: 'w-reload-router', from: 'reload', to: 'rcsrouter', via: [], dash: true },
      { id: 'w-pg-send', from: 'pg', to: 'send', via: [] },
      { id: 'w-send-router', from: 'send', to: 'rcsrouter', via: [] },
      { id: 'w-router-airtel', from: 'rcsrouter', to: 'airtel', via: [] },
      { id: 'w-router-vi', from: 'rcsrouter', to: 'vi', via: [[3, 2], [5.5, 2]] },
      { id: 'w-router-jio', from: 'rcsrouter', to: 'jio', via: [[3, 2], [8, 2]] },
      { id: 'w-router-ts', from: 'rcsrouter', to: 'ts', via: [[3, 2], [10.5, 2]] },
      { id: 'w-router-google', from: 'rcsrouter', to: 'google', via: [[3, 2], [13, 2]] },
      { id: 'w-google-hook', from: 'google', to: 'hook', via: [] },
      { id: 'w-hook-smpp', from: 'hook', to: 'smpp', via: [] },
      { id: 'w-send-smpp', from: 'send', to: 'smpp', via: [] },
      { id: 'w-send-fakes', from: 'send', to: 'fakes', via: [], dash: true },
    ],
    lanes: [],
  },

  steps: [
    { title: 'Rich messages, uncertain handsets', short: 'The job', tag: 'Problem',
      show: ['send', 'rcsrouter', 'airtel', 'vi', 'jio', 'google', 'ts', 'smpp'],
      focus: ['send', 'airtel', 'vi', 'jio', 'google', 'ts'],
      stats: { vendor: '–', leg: '–', reason: '–' },
      flows: [{ path: ['send', 'rcsrouter', 'jio'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'send', text: 'brand, cards, buttons', icon: 'sparkle' },
        { at: 'smpp', text: 'SMS instead, never both', icon: 'message' },
      ],
      changed: [
        { sign: '+', text: 'RCS reaches only RCS handsets' },
        { sign: '+', text: 'Only through a launched vendor and its account' },
        { sign: '+', text: 'SMS as a fallback, without sending both' },
      ],
      body: ['RCS shows a verified brand, cards and buttons. But it only reaches handsets that have RCS, only through a vendor the brand is launched on, and only through accounts the platform holds.',
        'When RCS cannot reach someone, a customer may want them to get an SMS instead, without anyone receiving both.'] },

    { title: 'Five vendors behind one interface', short: 'Vendors', tag: 'How it works',
      show: ['send', 'rcsrouter', 'airtel', 'vi', 'jio', 'google', 'ts', 'smpp'],
      focus: ['rcsrouter', 'airtel', 'vi', 'jio', 'google', 'ts'], hot: ['rcsrouter'],
      flows: [
        { path: ['rcsrouter', 'airtel'], kind: 'msg', n: 1 },
        { path: ['rcsrouter', 'vi'], kind: 'msg', n: 1, delay: 0.2 },
        { path: ['rcsrouter', 'jio'], kind: 'msg', n: 1, delay: 0.4 },
        { path: ['rcsrouter', 'google'], kind: 'msg', n: 1, delay: 0.6 },
        { path: ['rcsrouter', 'ts'], kind: 'msg', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'vi', text: '60 token calls a minute', icon: 'key' },
        { at: 'google', text: 'invited handsets only', icon: 'phone', small: true },
        { at: 'ts', text: 'every Indian network', icon: 'globe', small: true },
      ],
      changed: [
        { sign: '+', text: 'RCSIntegrations lists the five vendors' },
        { sign: '~', text: 'Each vendor authenticates its own way' },
        { sign: '~', text: 'Vi’s and Jio’s tokens are cached' },
      ],
      body: ['<code>RCSIntegrations</code> lists the five the code can talk to: Airtel IQ, Vi RBM, Jio JBM, Google RBM and Trustsignal. Each authenticates its own way. Airtel takes a static Basic login (username and password, base64-encoded) that never expires until Airtel resets it; HMAC signing is optional. Vi issues a short-lived OAuth token from an endpoint limited to 60 requests a minute per client, so the token is cached.',
        'Jio issues a token per assistant, refreshed a minute before it expires. Google uses a service account and is for testing on invited handsets. Trustsignal (sold as Sigmo) reaches every Indian network through one account.'],
      refs: ['internal/connector/registry.go::RCSIntegrations', 'internal/connector/rcs_airtel.go::AirtelRCS', 'internal/connector/rcs_vi.go::ViRCS', 'internal/connector/rcs_jio.go::JioRCS', 'internal/connector/rcs_google.go::GoogleRBM', 'internal/connector/rcs_trustsignal.go::TrustsignalRCS'] },

    { title: 'Accounts come from the database', short: 'Accounts', tag: 'How it works',
      show: ['send', 'rcsrouter', 'airtel', 'vi', 'jio', 'google', 'ts', 'smpp', 'pg', 'reload'],
      focus: ['pg', 'reload', 'rcsrouter'], hot: ['reload'],
      flows: [{ path: ['pg', 'reload', 'rcsrouter'], kind: 'ok', n: 2 }],
      pills: [
        { at: [0.74, 1.48, 0], text: 'unchanged version kept', icon: 'check' },
        { at: 'reload', text: 'every minute', icon: 'clock' },
        { at: [-3.3, 5.75, 0], text: 'rcs_connections rows', icon: 'database', small: true },
      ],
      changed: [
        { sign: '+', text: 'One paced account per rcs_connections row' },
        { sign: '~', text: 'An Airtel agent sits on one account' },
        { sign: '~', text: 'RCS_VENDOR: one unpaced gateway instead' },
      ],
      body: ['Production uses the <code>RCSRouter</code>: one account per active row of <code>rcs_connections</code>, several per carrier if need be, refreshed by <code>ReloadRCSConnections</code> every minute. <code>RCSRouter.Sync</code> keeps an unchanged account with its cached tokens and pacing, and rebuilds the rest. An empty router leaves RCS in sandbox mode.',
        'Each account lists the agents it serves and is paced at its <code>max_tps</code> by an in-process limiter. Accounts sharing an agent split it by TPS, where the carrier lets one agent sit on several accounts. An Airtel agent belongs to one customer id, so more Airtel throughput means more agents or a higher grant.',
        'Instead, when <code>RCS_VENDOR</code> names one vendor (airtel, vi or google), or only Airtel’s or only Vi’s credentials are in the environment, that single gateway carries all RCS: unpaced, 8 at a time, and a 429 is refunded at once. Production sets neither.'],
      refs: ['internal/platform/config/config.go::Config.RCSCarrierName', 'internal/api/rcs_connections.go::Server.ReloadRCSConnections', 'internal/connector/rcs_router.go::RCSRouter.Sync', 'internal/connector/rcs_router.go::RCSRouter', 'internal/connector/rcs_limiter.go::RateLimiter', 'internal/connector/connector.go::submitEach', 'db/migrations/00105_rcs_connections_per_carrier.sql', 'db/migrations/00104_rcs_connection_rate.sql', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'Which vendor carries this message', short: 'Vendor pick', tag: 'Key idea',
      show: ['send', 'rcsrouter', 'airtel', 'vi', 'jio', 'google', 'ts', 'smpp', 'pg', 'reload'],
      focus: ['pg', 'send', 'rcsrouter', 'jio'], hot: ['send'],
      stats: { vendor: 'JIO' },
      flows: [
        { path: ['pg', 'send'], kind: 'ok', n: 1 },
        { path: ['send', 'rcsrouter', 'jio'], kind: 'msg', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'send', text: 'first launched vendor', icon: 'check' },
        { at: [-3.3, 5.75, 0], text: 'route priority, launches', icon: 'list', small: true },
        { at: 'rcsrouter', text: 'NO_RCS_CONNECTION', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Vendors ordered by route priority' },
        { sign: '~', text: 'Vendors with no RCS route stay eligible' },
        { sign: '+', text: 'First vendor with an approved launch wins' },
      ],
      body: ['<code>Service.rcsPath</code> orders the configured vendors by route priority for the country, then adds configured vendors with no active RCS route at the end; they stay eligible. The first vendor where the sender’s agent has an approved launch wins.',
        'If none has a launch, the gate refuses the send as <code>rcs_agent_not_resolved</code>. A message naming a vendor with no account for its agent gets <code>NO_RCS_CONNECTION</code>. Today that is recorded <code>carrier_rejected</code> (shown “failed”) and refunded, although no operator saw it.'],
      refs: ['internal/sending/service.go::Service.rcsPath', 'internal/store/rcs_connections.go::RCSCarriersByPriority', 'internal/store/rcs_agents.go::CachedCarrierAgentID', 'internal/domain/messaging/gate.go::ErrRCSAgentNotResolved', 'internal/connector/rcs_router.go::RCSRouter.Submit', 'internal/sending/service.go::outcomeOf'] },

    { title: 'Choosing a leg before sending', short: 'Legs', tag: 'How it works',
      show: ['send', 'rcsrouter', 'airtel', 'vi', 'jio', 'google', 'ts', 'smpp', 'pg', 'reload'],
      focus: ['send', 'rcsrouter', 'vi', 'smpp'], hot: ['send'],
      stats: { vendor: 'VI', leg: 'SMS', reason: 'not_reachable' },
      flows: [
        { path: ['send', 'rcsrouter', 'vi'], kind: 'msg', n: 1, once: true, label: 'capable?' },
        { path: ['vi', 'rcsrouter', 'send'], kind: 'ok', n: 1, once: true, delay: 2 },
        { path: ['send', 'smpp'], kind: 'msg', n: 2, delay: 3.4 },
      ],
      pills: [
        { at: 'vi', text: 'once per page of 500', icon: 'search' },
        { at: 'smpp', text: 'not_reachable → SMS', icon: 'route' },
        { at: 'send', text: 'failed lookup: reachable', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'assignLegs asks the vendor once per page' },
        { sign: '+', text: 'chooseLeg: a leg and a reason per recipient' },
        { sign: '~', text: 'The estimate assumes every handset takes RCS' },
      ],
      body: ['A campaign can name a fallback leg, usually SMS. At send time, for each page of 500, <code>assignLegs</code> asks the vendor once which handsets take RCS, only when there is a fallback to go to. <code>chooseLeg</code> then decides per recipient, with one of three reasons:',
        '<ul><li><code>not_reachable</code>: the handset has no RCS.</li><li><code>unfillable</code>: the template needs a value the contact lacks.</li><li><code>rich_content_unsupported</code>: RCS works but cannot show this carousel or button.</li></ul>',
        'A failed lookup means “reachable”. The estimate uses <code>chooseLeg</code> too, but assumes every handset takes RCS, so the reachability split is only known at send time.'],
      refs: ['internal/sending/legs.go::chooseLeg', 'internal/sending/legs.go::Service.assignLegs', 'internal/sending/legs.go::Service.handsetsReachable', 'internal/sending/legs.go::Service.handsetsRender', 'internal/sending/campaign.go::Service.splitAudience', 'internal/sending/batch.go::batchSize=500'] },

    { title: 'Unreachable, and no fallback', short: 'No fallback', tag: 'Case',
      show: ['send', 'rcsrouter', 'airtel', 'vi', 'jio', 'google', 'ts', 'smpp', 'pg', 'reload'],
      focus: ['send', 'rcsrouter', 'vi'], hot: ['vi'],
      stats: { leg: 'RCS anyway', reason: 'not_reachable' },
      flows: [{ path: ['send', 'rcsrouter', 'vi'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'vi', text: 'says: no RCS', icon: 'phone' },
        { at: 'smpp', text: 'no usable fallback', icon: 'x', warn: true },
        { at: 'send', text: 'unfillable: skipped', icon: 'ban', small: true },
      ],
      changed: [
        { sign: '~', text: 'No fallback: the RCS is sent anyway' },
        { sign: '-', text: 'Only an unfillable message is skipped' },
        { sign: '~', text: 'Unrenderable, no fallback: failed, charged 0' },
      ],
      body: ['If the vendor says a handset has no RCS, the message is complete, and no fallback can carry it, the RCS is sent anyway. A capability answer can be stale, and the carrier’s own verdict, recorded against the message, is the truth.',
        'Only a message that cannot be filled is skipped, because “sending that one would put a hole in a sentence.” Rich content a handset cannot render, with no fallback, is recorded failed as <code>rich_content_unsupported</code> and charged nothing.'],
      refs: ['internal/sending/legs.go::chooseLeg', 'internal/sending/legs.go::legAssignment'] },

    { title: 'Falling back after a failure', short: 'After failure', tag: 'Key idea',
      show: ['send', 'rcsrouter', 'airtel', 'vi', 'jio', 'google', 'ts', 'smpp', 'pg', 'reload', 'hook'],
      focus: ['google', 'hook', 'smpp'], hot: ['smpp'],
      stats: { vendor: 'GOOGLE', leg: 'SMS', reason: 'undelivered' },
      flows: [
        { path: ['google', 'hook'], kind: 'dlr', n: 1, once: true, label: 'undelivered' },
        { path: ['hook', 'smpp'], kind: 'msg', n: 1, once: true, delay: 1.6 },
      ],
      pills: [
        { at: 'hook', text: 'receipt by webhook', icon: 'receipt' },
        { at: 'smpp', text: 'sent once: ClaimFallback', icon: 'lock' },
        { at: 'google', text: 'expired: no fallback', icon: 'clock', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'undelivered on the primary leg: fallback' },
        { sign: '~', text: 'Same gate, consent, hold and recording' },
        { sign: '-', text: 'Never on expired; a failed fallback ends' },
      ],
      body: ['RCS receipts come back by webhook, through the receipt log to the settler. On an <code>undelivered</code> for a campaign’s primary leg, <code>afterSettlement</code> runs <code>fallbackAfterFailure</code>, which sends the same recipient on the fallback leg through <code>SendBatch</code>: same gate, consent, hold and recording. A claim in <code>fallback_sends</code> makes a repeated receipt send once.',
        'Never on <code>expired</code>: “acting on silence is how a platform sends a delivered message a second time.” A failure on the fallback ends there.'],
      refs: ['internal/api/carrier_webhooks.go::Server.receiveRCSWebhook', 'internal/api/carrier_webhooks.go::Server.queueRCSDelivery', 'internal/sending/fallback_after_failure.go::Service.fallbackAfterFailure', 'internal/sending/fallback_after_failure.go::Service.sendFallback', 'internal/sending/service.go::Service.afterSettlement', 'internal/store/campaigns.go::ClaimFallback'] },

    { title: 'WhatsApp and email: not live yet', short: 'Fakes', tag: 'How it works',
      show: ['send', 'rcsrouter', 'airtel', 'vi', 'jio', 'google', 'ts', 'smpp', 'pg', 'reload', 'hook', 'fakes'],
      focus: ['send', 'fakes'], hot: ['fakes'],
      flows: [{ path: ['send', 'fakes'], kind: 'fail', n: 2, label: 'channel_unavailable' }],
      pills: [
        { at: 'fakes', text: 'sandbox mode only', icon: 'box', warn: true },
        { at: 'send', text: 'test key: cost 0', icon: 'key' },
      ],
      changed: [
        { sign: '~', text: 'Live sends refused: channel unavailable' },
        { sign: '+', text: 'Test-key sends simulated by the sandbox' },
        { sign: '-', text: 'No message reaches FakeWhatsApp or FakeEmail' },
      ],
      body: ['Both channels are always in sandbox mode today. A live send or campaign on them is refused at the gate as channel unavailable; a send made with a test key is simulated by the generic sandbox at cost 0. No message reaches <code>FakeWhatsApp</code> or <code>FakeEmail</code>.',
        'The fakes stand in for Meta and the mail provider only for onboarding and incoming events, such as <code>Service.ApplyEmailEvent</code>.'],
      refs: ['internal/api/channels.go::Server.channelMode', 'internal/connector/whatsapp.go::FakeWhatsApp', 'internal/connector/email.go::FakeEmail', 'internal/sending/email.go::Service.ApplyEmailEvent'] },

    { title: 'How RCS gets there, or SMS instead', short: 'Summary', tag: 'Insight',
      show: ['send', 'rcsrouter', 'airtel', 'vi', 'jio', 'google', 'ts', 'smpp', 'pg', 'reload', 'hook', 'fakes'],
      focus: ['pg', 'send', 'rcsrouter', 'airtel', 'vi', 'jio', 'google', 'ts', 'hook', 'smpp'], hot: ['rcsrouter'],
      flows: [
        { path: ['send', 'rcsrouter', 'jio'], kind: 'msg', n: 2 },
        { path: ['google', 'hook', 'smpp'], kind: 'dlr', n: 1, delay: 0.7 },
      ],
      pills: [
        { at: [0.67, 1.54, 0], text: 'first launched vendor', icon: 'antenna' },
        { at: 'hook', text: 'undelivered → SMS, once', icon: 'route' },
      ],
      changed: [
        { sign: '~', text: 'Accounts refreshed every minute' },
        { sign: '~', text: 'A leg and a reason for every recipient' },
        { sign: '~', text: 'Only a definite undelivered falls back' },
      ],
      body: ['<ul><li>Vendor accounts come from the environment or the database, refreshed every minute.</li><li>The vendor is the first in route priority where the brand is launched.</li><li>At send time each recipient gets a leg and a reason.</li><li>Only a definite <code>undelivered</code>, arriving by webhook, triggers the fallback, once.</li></ul>'],
      idea: 'Unknown is never treated as no: a failed capability lookup keeps people on RCS, and silence never triggers a second message.' },
  ],
});

/* ------------------------------------------------------------------ */
/* 3. Delivery receipts and settlement                                 */
/*                                                                     */
/*   back    inbound SMS [3,-1]; RecentSends [7.5,-1]; lane "webhook queue" above Webhook + SSE  */
/*   main    operator tower [-1,8] → SMPPBind [-1,3.5] → receipt log [3,3.5] → Settler [7.5,3.5]  */
/*           → webhooks + SSE [12,3.5]                                                           */
/*   front   RCS vendor [-1,12] → carrier webhook [3,8] → receipt log; ClickHouse [7.5,8],        */
/*           Postgres [12,8]; lane "waiting" in front of ClickHouse                              */
/* ------------------------------------------------------------------ */
RELAY.lesson({
  id: 'receipts-settlement', chapter: 'carrier', order: 3, title: 'Delivery receipts and settlement', minutes: 11, level: 'Advanced',
  summary: 'How a carrier’s receipt is kept, matched to its message and turned into a charge or a refund, at thousands a second, and where the gaps are today.',
  learn: [
    { text: 'What makes a deliver_sm a receipt', at: 1 },
    { text: 'Why a receipt is on disk before Relay answers it', at: 2 },
    { text: 'The settler’s steps: find, check, money, rows, tell', at: 4 },
    { text: 'What happens to early, unknown and backed-up receipts', at: 8 },
  ],
  stats: [
    { id: 'commit', label: 'Group commit', icon: 'disk' },
    { id: 'batch', label: 'Settle batch', icon: 'layers' },
    { id: 'state', label: 'New state', icon: 'receipt' },
    { id: 'waiting', label: 'Waiting', icon: 'hourglass' },
  ],

  scene: {
    label: 'Receipts from the bind and the RCS webhook through the settler',
    nodes: [
      { id: 'carrier', kind: 'tower', at: [-1, 8], tone: 'orange', icon: 'antenna', label: 'Operator SMSC', sub: 'sends deliver_sm' },
      { id: 'bind', kind: 'block', at: [-1, 3.5], tone: 'mint', icon: 'plug', label: 'SMPPBind', sub: 'parses receipts' },
      { id: 'inbound', kind: 'block', at: [3, -1], tone: 'slate', icon: 'message', label: 'Inbound SMS', sub: 'a person replying', size: 1.6, height: 0.8 },
      { id: 'rlog', kind: 'disk', at: [3, 3.5], tone: 'sand', icon: 'disk', label: 'Receipt log', sub: 'fsync, then ack' },
      { id: 'settler', kind: 'block', at: [7.5, 3.5], tone: 'blue', icon: 'cpu', label: 'Settler', sub: 'one goroutine' },
      { id: 'recent', kind: 'block', at: [7.5, -1], tone: 'green', icon: 'bolt', label: 'RecentSends', sub: 'last 100,000 sends', size: 1.6, height: 0.8 },
      { id: 'out', kind: 'block', at: [12, 3.5], tone: 'blue', icon: 'send', label: 'Webhook + SSE', sub: 'in-memory queue' },
      { id: 'ch', kind: 'db', at: [7.5, 8], tone: 'orange', icon: 'database', label: 'ClickHouse', sub: 'message_refs, rows' },
      { id: 'pg', kind: 'db', at: [12, 8], tone: 'violet', icon: 'wallet', label: 'Postgres', sub: 'refund rows' },
      { id: 'rcshook', kind: 'block', at: [3, 8], tone: 'blue', icon: 'inbox', label: 'Carrier\nwebhook', sub: 'to the receipt log' },
      { id: 'rcsv', kind: 'tower', at: [-1, 12], tone: 'orange', icon: 'antenna', label: 'RCS vendor', sub: 'POSTs events' },
    ],
    wires: [
      { id: 'w-carrier-bind', from: 'carrier', to: 'bind', via: [] },
      { id: 'w-bind-inbound', from: 'bind', to: 'inbound', via: [[-1, -1]], dash: true },
      { id: 'w-bind-rlog', from: 'bind', to: 'rlog', via: [] },
      { id: 'w-rlog-settler', from: 'rlog', to: 'settler', via: [] },
      { id: 'w-settler-recent', from: 'settler', to: 'recent', via: [] },
      { id: 'w-settler-out', from: 'settler', to: 'out', via: [] },
      { id: 'w-settler-ch', from: 'settler', to: 'ch', via: [] },
      { id: 'w-settler-pg', from: 'settler', to: 'pg', via: [[9.75, 3.5], [9.75, 5.75], [12, 5.75]] },
      { id: 'w-rcsv-rcshook', from: 'rcsv', to: 'rcshook', via: [[3, 12]] },
      { id: 'w-rcshook-rlog', from: 'rcshook', to: 'rlog', via: [] },
    ],
    lanes: [
      { id: 'webhooks', from: [8.6, 1.6], to: [10.6, -0.4], label: 'webhook queue' },
      { id: 'waiting', from: [4.5, 11.5], to: [9, 11.5], label: 'waiting: up to 300,000' },
    ],
  },

  steps: [
    { title: 'Sent is not delivered', short: 'The job', tag: 'Problem',
      show: ['carrier', 'bind', 'settler', 'pg', 'ch', 'rcsv', 'rcshook'],
      focus: ['carrier', 'rcsv', 'pg'],
      stats: { commit: '–', batch: '–', state: 'accepted', waiting: '0' },
      flows: [
        { path: ['carrier', 'bind'], kind: 'dlr', n: 3 },
        { path: ['rcsv', 'rcshook'], kind: 'dlr', n: 2, delay: 0.4 },
      ],
      pills: [
        { at: 'pg', text: 'money still held', icon: 'wallet' },
        { at: 'carrier', text: 'thousands a second', icon: 'receipt' },
        { at: 'settler', text: 'settle exactly once', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'Only a delivery receipt keeps or returns money' },
        { sign: '~', text: 'Receipts come twice, early, or never' },
      ],
      body: ['The operator accepted the message and the money is held. Only a <span class="term">delivery receipt</span> from the network says whether to keep it or give it back.',
        'Receipts arrive by the thousand each second. Some come twice, some before Relay has recorded the operator’s id, some never. Each should settle exactly once, or a wallet is charged or refunded twice.'] },

    { title: 'A deliver_sm arrives', short: 'deliver_sm', tag: 'How it works',
      show: ['carrier', 'bind', 'settler', 'pg', 'ch', 'rcsv', 'rcshook', 'inbound', 'rlog'],
      focus: ['carrier', 'bind', 'inbound'], hot: ['bind'],
      flows: [
        { path: ['carrier', 'bind'], kind: 'dlr', n: 2 },
        { path: ['bind', 'inbound'], kind: 'msg', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'bind', text: 'esm_class & 0x04', icon: 'filter' },
        { at: 'inbound', text: 'no bit: a reply', icon: 'message' },
        { at: 'carrier', text: 'stat DELIVRD: delivered', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'esm_class bit 2 marks a receipt' },
        { sign: '~', text: 'Fields read only before text:' },
        { sign: '+', text: 'ACCEPTD, ENROUTE, 0x20: acked, not settled' },
      ],
      body: ['<code>SMPPBind.handle</code> answers every PDU the operator sends. A <code>deliver_sm</code> is a receipt when bit 2 of its <code>esm_class</code> is set; an intermediate notice (type 0x20) is acknowledged and dropped; anything else is a person replying, handed to <code>receiveInboundSMS</code> off the read loop. A receipt with no <code>id:</code> is acknowledged and dropped.',
        '<code>parseDeliveryReceipt</code> reads <code>id</code>, <code>stat</code>, <code>err</code> and the dates, in IST, from the text before <code>text:</code>: a message saying “Your order id:4471902” once settled some other message. <code>stat</code> DELIVRD means delivered; ACCEPTD and ENROUTE are not final, so they settle nothing; anything else becomes a code such as <code>UNDELIV:001</code>.'],
      refs: ['internal/connector/smpp.go::SMPPBind.handle', 'internal/connector/smpp.go::parseDeliveryReceipt', 'internal/connector/smpp.go::DeliveryReport.Final', 'internal/connector/smpp.go::receiptFields', 'internal/connector/smpp.go::receiptTime', 'internal/api/inbound_sms.go::Server.receiveInboundSMS'] },

    { title: 'On disk before the answer', short: 'Receipt log', tag: 'Key idea',
      show: ['carrier', 'bind', 'settler', 'pg', 'ch', 'rcsv', 'rcshook', 'inbound', 'rlog'],
      focus: ['carrier', 'bind', 'rlog'], hot: ['rlog'],
      stats: { commit: '2 ms, ≤ 5,000' },
      flows: [
        { path: ['carrier', 'bind', 'rlog'], kind: 'dlr', n: 1, once: true },
        { path: ['rlog', 'bind', 'carrier'], kind: 'ok', n: 1, once: true, delay: 2.4, label: 'deliver_sm_resp' },
      ],
      pills: [
        { at: [1.26, 1.55, 0], text: 'fsync first, then ack', icon: 'disk' },
        { at: 'carrier', text: '60,577 receipts lost', icon: 'x', warn: true },
        { at: 'bind', text: 'raw text kept on disk', icon: 'eye', small: true },
      ],
      changed: [
        { sign: '+', text: 'ReceiptLog.Append: group commit every 2 ms' },
        { sign: '~', text: 'Answered only after the file is synced' },
        { sign: '~', text: 'Only the ClickHouse row blanks text:' },
      ],
      body: ['Answering a receipt tells the operator it may forget it. Answered from memory, a hard kill at 7,000 a second lost 60,577 queued receipts, and those delivered messages were later expired and refunded.',
        'Now <code>ReceiptLog.Append</code> writes each receipt with everything that arrived in the same 2 ms, up to 5,000, syncs the file, and only then answers. If <code>RECEIPT_LOG_DIR</code> cannot be opened at boot, receipts are answered before they are safe, as before the log.',
        'The log keeps the raw receipt, whose <code>text:</code> field echoes the start of the message, a one-time code included. Only the ClickHouse row has it blanked.'],
      idea: 'Acknowledge only what you can no longer lose.',
      refs: ['internal/sending/receipt_log.go::ReceiptLog', 'internal/sending/receipt_log.go::ReceiptLog.Append', 'internal/sending/receipt_log.go::groupCommit=2 * time.Millisecond', 'internal/api/campaigns.go::Server.StartSettlement', 'internal/connector/smpp.go::BlankReceiptText'] },

    { title: 'One settler, in batches', short: 'Settler', tag: 'How it works',
      show: ['carrier', 'bind', 'settler', 'pg', 'ch', 'rcsv', 'rcshook', 'inbound', 'rlog', 'recent'],
      focus: ['rlog', 'rcshook', 'settler'], hot: ['settler'],
      stats: { batch: '≤ 5,000 / 100 ms' },
      flows: [
        { path: ['rlog', 'settler'], kind: 'dlr', n: 5 },
        { path: ['rcshook', 'rlog', 'settler'], kind: 'dlr', n: 1, delay: 0.5 },
      ],
      pills: [
        { at: 'settler', text: 'queue of 20,000', icon: 'layers' },
        { at: 'rlog', text: 'once ~35 a second', icon: 'gauge', warn: true, small: true },
        { at: 'rcshook', text: 'same goroutine', icon: 'cpu', small: true },
      ],
      changed: [
        { sign: '+', text: 'Up to 5,000 receipts, or 100 ms, per batch' },
        { sign: '~', text: 'Receipts, webhooks, expiries: one goroutine' },
        { sign: '-', text: 'Late submit answers settle outside it' },
      ],
      body: ['Receipts queue for the <code>Settler</code> (room for 20,000), which takes up to 5,000 at a time or whatever arrived in 100 ms. A receipt used to be settled on the bind’s read loop, and sending fell to about 35 a second.',
        'Every receipt, RCS delivery event and reconciler expiry goes through this one goroutine, so two of them never settle the same message at once. Late <code>submit_sm_resp</code> answers are applied outside it, in batches of their own; a late refusal and an expiry still refund a message once, because <code>message_releases</code> records each refund.'],
      refs: ['internal/sending/settler.go::Settler', 'internal/sending/settler.go::NewSettler', 'internal/sending/settler.go::Settler.Run', 'internal/sending/drain.go::Service.ApplyLateSubmits', 'internal/store/holds.go::ReleaseHolds', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'Finding the message', short: 'Lookup', tag: 'How it works',
      show: ['carrier', 'bind', 'settler', 'pg', 'ch', 'rcsv', 'rcshook', 'inbound', 'rlog', 'recent'],
      focus: ['settler', 'recent', 'ch'], hot: ['recent'],
      flows: [
        { path: ['settler', 'recent'], kind: 'msg', n: 2 },
        { path: ['settler', 'ch'], kind: 'msg', n: 1, delay: 0.9, label: 'only on a miss' },
      ],
      pills: [
        { at: 'recent', text: '≈ 8.6 s at 11,600/s', icon: 'bolt' },
        { at: 'ch', text: 'only on a miss', icon: 'search' },
        { at: 'settler', text: 'CARRIER:ref, hex or dec', icon: 'tag', small: true },
      ],
      changed: [
        { sign: '+', text: 'RecentSends: the last 100,000 in memory' },
        { sign: '~', text: 'message_refs keyed CARRIER:ref on a miss' },
        { sign: '~', text: 'Every spelling of the id is tried' },
      ],
      body: ['A receipt names only the operator’s id. First the settler checks <code>RecentSends</code>: the newest row of the last 100,000 accepted messages, held in memory, about 8.6 s of sending at 11,600 a second. Two ClickHouse reads per receipt had been 81 of ClickHouse’s 190 CPU-seconds per million messages.',
        'Older receipts, or any after a restart, look up <code>message_refs</code> keyed <code>CARRIER:ref</code>, trying every spelling of the id (hex or decimal), then load the rows by primary key.'],
      refs: ['internal/sending/settler.go::Settler.settle', 'internal/store/recent_sends.go::RecentSends', 'internal/store/message_writer.go::recentSendsHeld=100_000', 'internal/store/message_writer.go::FindMessageRefs', 'internal/sending/drain.go::carrierRefSpellings'] },

    { title: 'Money first, then rows', short: 'Settle', tag: 'Key idea',
      show: ['carrier', 'bind', 'settler', 'pg', 'ch', 'rcsv', 'rcshook', 'inbound', 'rlog', 'recent'],
      focus: ['settler', 'pg', 'ch'], hot: ['pg'],
      stats: { state: 'undelivered' },
      flows: [
        { path: ['settler', 'pg'], kind: 'money', n: 1, once: true },
        { path: ['settler', 'ch'], kind: 'ok', n: 2, once: true, delay: 1.6 },
      ],
      pills: [
        { at: 'pg', text: 'one refund row per group', icon: 'wallet' },
        { at: 'ch', text: 'rows retried 1 s → 30 s', icon: 'refresh' },
        { at: 'settler', text: 'crash between: 1 refund', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'settlementFor: an illegal move changes nothing' },
        { sign: '+', text: 'Refunds first, recorded per message' },
        { sign: '~', text: 'A second settle writes rows, moves no money' },
      ],
      body: ['<code>settlementFor</code> checks the transition is legal, so a replayed receipt changes nothing. Delivered keeps the held money as the charge; undelivered releases it. Refunds go first, in one transaction: one ledger row per tenant, currency, campaign and journey, “Released holds for N undelivered messages”.',
        'Then the rows are written, retried from 1 s up to 30 s. A crash between the two leaves the message looking unsettled, and a replay or the reconciler settles it again. Each refund is recorded per message in <code>message_releases</code>, in the same transaction, so that second pass writes the rows and moves no money.'],
      refs: ['internal/sending/service.go::settlementFor', 'internal/store/holds.go::ReleaseHolds', 'internal/store/holds.go::entryKey', 'db/migrations/00098_refund_once.sql', 'internal/store/message_writer.go::WriteMessages', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'Telling the customer', short: 'Webhooks', tag: 'How it works',
      show: ['carrier', 'bind', 'settler', 'pg', 'ch', 'rcsv', 'rcshook', 'inbound', 'rlog', 'recent', 'out', 'webhooks'],
      focus: ['settler', 'out', 'webhooks'], hot: ['out'],
      stats: { state: 'delivered' },
      flows: [{ path: ['settler', 'out'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'out', text: 'queue of 20,000', icon: 'layers' },
        { at: 'settler', text: 'crash: queued ones lost', icon: 'x', warn: true },
        { at: 'recent', text: 'READ: read_at, no hook', icon: 'eye', small: true },
      ],
      changed: [
        { sign: '+', text: 'Campaign counts over SSE, signed webhook queued' },
        { sign: '~', text: 'Only overflow parked in webhook_retries' },
        { sign: '-', text: 'A replay does not re-emit a lost webhook' },
      ],
      body: ['Once rows are written, live campaign counts move over SSE and <code>Server.MessageSettled</code> queues the signed webhook. On <code>undelivered</code> for a campaign with a fallback, the fallback send starts.',
        'Webhooks wait in an in-memory queue of 20,000; only overflow is parked in <code>webhook_retries</code>. A crash loses what is queued, and a replay does not re-emit it, because the message is already terminal. A READ receipt sets <code>read_at</code> once and fires no webhook. Customers who must not miss one should also poll.'],
      refs: ['internal/sending/service.go::Service.afterSettlement', 'internal/api/webhook_emit.go::Server.MessageSettled', 'internal/sending/campaign_notify.go::Service.campaignProgressed'] },

    { title: 'RCS receipts come by webhook', short: 'RCS DLRs', tag: 'Case',
      show: ['carrier', 'bind', 'settler', 'pg', 'ch', 'rcsv', 'rcshook', 'inbound', 'rlog', 'recent', 'out', 'webhooks'],
      focus: ['rcsv', 'rcshook', 'settler'], hot: ['rcshook'],
      flows: [{ path: ['rcsv', 'rcshook', 'rlog', 'settler'], kind: 'dlr', n: 2 }],
      pills: [
        { at: 'rcshook', text: 'wrong token → 404', icon: 'lock', warn: true },
        { at: 'rcsv', text: 'Google: signature check', icon: 'shield', small: true },
        { at: 'ch', text: 'not on disk in 5 s: 503', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'Allowlist and constant-time token check' },
        { sign: '+', text: 'Written to the receipt log, then 200' },
        { sign: '~', text: 'Settled in batches, like SMPP receipts' },
      ],
      body: ['RCS vendors POST to <code>/v1/carrier-webhooks/rcs/{vendor}/{token}</code>. An address outside the allowlist or a wrong token, compared in constant time, gets a 404. An empty allowlist lets every address through. Google’s signature is checked too. A delivery event is appended to the same receipt log as SMPP receipts and answered 200 once it is on disk.',
        'Not on disk within 5 s, it gets a 503 and the carrier sends it again. The settler matches events in batches by carrier reference, like SMPP receipts. One at a time, two ClickHouse reads each, webhooks managed about 37 a second; batched, a 2-vCPU copy settled 2,396 to 3,034 RCS messages a second.'],
      refs: ['internal/api/carrier_webhooks.go::Server.mountCarrierWebhookRoutes', 'internal/api/carrier_webhooks.go::Server.receiveRCSWebhook', 'internal/api/carrier_webhooks.go::Server.queueRCSDelivery', 'internal/api/carrier_webhooks.go::rcsWebhookAckWait=5 * time.Second', 'internal/connector/rcs_webhook.go::ParseAirtelWebhook', 'internal/connector/rcs_google.go::VerifyGoogleWebhookSignature', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'The receipt beats its message', short: 'Early receipt', tag: 'Case',
      show: ['carrier', 'bind', 'settler', 'pg', 'ch', 'rcsv', 'rcshook', 'inbound', 'rlog', 'recent', 'out', 'webhooks', 'waiting'],
      focus: ['settler', 'ch', 'recent', 'waiting'], hot: ['settler'],
      stats: { waiting: { v: 'retry 1 s, 2 min', tone: 'bad' } },
      flows: [
        { path: ['settler', 'ch'], kind: 'fail', n: 1, once: true, label: 'no ref yet' },
        { path: ['settler', 'ch'], kind: 'msg', n: 1, once: true, delay: 2.2, label: 'try again' },
      ],
      pills: [
        { at: 'settler', text: 'held, not dropped', icon: 'hourglass' },
        { at: 'ch', text: 'no ref yet', icon: 'search', warn: true },
        { at: [5.94, 9.63, 0], text: '33% once lost this way', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '+', text: 'No match: tried every second for 2 minutes' },
        { sign: '~', text: 'Then one slow search of the messages table' },
        { sign: '-', text: 'Another tenant’s message: dropped' },
      ],
      body: ['An SMPP receipt can arrive before Relay has recorded the operator’s id. In a December test with receipts after 2 s, 33% were dropped this way. Now a receipt with no match is tried again every second for up to 2 minutes.',
        'Then one slow search of the messages table covers the receipt window. Still nothing, and it is counted as unmatched and logged. A receipt naming another tenant’s message, or one Relay never sent, is dropped rather than trusted.'],
      refs: ['internal/sending/settler.go::refRetryEvery=time.Second', 'internal/sending/settler.go::refRetryFor=2 * time.Minute', 'internal/sending/settler.go::slowRefs'] },

    { title: 'The settler falls behind', short: 'Backpressure', tag: 'Case',
      show: ['carrier', 'bind', 'settler', 'pg', 'ch', 'rcsv', 'rcshook', 'inbound', 'rlog', 'recent', 'out', 'webhooks', 'waiting'],
      focus: ['carrier', 'bind', 'rlog', 'settler', 'ch', 'waiting'], hot: ['ch'],
      stats: { waiting: { v: '> 300,000', tone: 'bad' } },
      flows: [{ path: ['carrier', 'bind'], kind: 'dlr', n: 1 }],
      pills: [
        { at: 'ch', text: 'unreachable', icon: 'x', warn: true },
        { at: 'settler', text: 'stops taking receipts', icon: 'ban' },
        { at: 'carrier', text: 'holds them for us', icon: 'antenna' },
      ],
      changed: [
        { sign: '+', text: 'Past 300,000 waiting, about 100 MB: no new ones' },
        { sign: '~', text: 'Append blocks the bind’s read loop' },
        { sign: '-', text: 'Submits stall too: SUBMIT_TIMEOUT' },
      ],
      body: ['If ClickHouse is away, receipts pile up waiting for a retry. Past 300,000 waiting, about 100 MB, the settler takes no new ones. Its queue fills, then the receipt log’s queue of 20,000, and <code>Append</code> blocks the bind’s read loop: “their operators hold the receipts instead of our memory.”',
        'A blocked read loop also stops reading <code>submit_sm_resp</code> and enquire_link, so sending on that bind stalls too: submits time out as <code>SUBMIT_TIMEOUT</code>, and the operator may drop the bind.'],
      refs: ['internal/sending/settler.go::maxWaiting=300_000', 'internal/sending/settler.go::Settler.Run', 'internal/sending/receipt_log.go::ReceiptLog.Append'] },

    { title: 'One receipt, settled once', short: 'Summary', tag: 'Insight',
      show: ['carrier', 'bind', 'settler', 'pg', 'ch', 'rcsv', 'rcshook', 'inbound', 'rlog', 'recent', 'out', 'webhooks', 'waiting'],
      focus: ['carrier', 'bind', 'rlog', 'settler', 'recent', 'pg', 'ch', 'out'], hot: ['settler'],
      flows: [
        { path: ['carrier', 'bind', 'rlog', 'settler'], kind: 'dlr', n: 2 },
        { path: ['settler', 'pg'], kind: 'money', n: 1, delay: 1.5 },
        { path: ['settler', 'out'], kind: 'ok', n: 1, delay: 1.9 },
      ],
      pills: [
        { at: [1.26, 1.55, 0], text: 'on disk before the ack', icon: 'disk' },
        { at: 'settler', text: 'replays are harmless', icon: 'check' },
        { at: 'pg', text: 'refunds before rows', icon: 'wallet', small: true },
      ],
      changed: [
        { sign: '~', text: 'SMPP receipts and RCS events on disk first' },
        { sign: '~', text: 'One goroutine, batches, mostly from memory' },
        { sign: '~', text: 'Each message refunded at most once' },
      ],
      body: ['<ul><li>An SMPP receipt or RCS delivery event is on disk before the carrier hears back.</li><li>One goroutine settles receipts and expiries, in batches, mostly from memory.</li><li>Illegal transitions are ignored, so replays are harmless.</li><li>Refunds land before rows, once per message, so a crash between the two refunds nothing twice.</li></ul>'],
      idea: 'Delivered keeps the charge and everything else gets the money back. The known gaps sit at crash boundaries, not in the normal path.' },
  ],
});

/* ------------------------------------------------------------------ */
/* 4. Message states                                                   */
/*                                                                     */
/*   back    rejected [-1,1] (ours, before submission), carrier_rejected [6,1]                    */
/*   main    queued [-1,5] → submitting [2.5,5] → submitted [6,5] → accepted [9.5,5] → delivered  */
/*           [13,5], one straight row along gx                                                    */
/*   front   expired [6,9], undelivered [9.5,9] → wallet [9.5,12.5]; lane "validity window"      */
/*   Every wire is one move legalTransitions allows; the two into the wallet are refunds.          */
/* ------------------------------------------------------------------ */
RELAY.lesson({
  id: 'message-states', chapter: 'carrier', order: 4, title: 'Message states', minutes: 7, level: 'Beginner',
  summary: 'The nine states a message can be in, which moves are legal, what each one does to money and what the customer is shown.',
  learn: [
    { text: 'The nine states and the legal moves between them', at: 1 },
    { text: 'Our refusal versus a refusal after the gateway', at: 3 },
    { text: 'What each state does to the money held', at: 5 },
    { text: 'Why “accepted” is shown as “sent”, never “delivered”', at: 6 },
  ],
  stats: [
    { id: 'state', label: 'State', icon: 'tag' },
    { id: 'shown', label: 'Customer sees', icon: 'eye' },
    { id: 'money', label: 'Money', icon: 'wallet' },
  ],

  scene: {
    label: 'The message state machine',
    nodes: [
      { id: 'queued', kind: 'block', at: [-1, 5], tone: 'blue', icon: 'inbox', label: 'queued', sub: 'held, recorded', size: 1.8 },
      { id: 'submitting', kind: 'block', at: [2.5, 5], tone: 'slate', icon: 'hourglass', label: 'submitting', sub: 'never written today', size: 1.8 },
      { id: 'submitted', kind: 'block', at: [6, 5], tone: 'blue', icon: 'send', label: 'submitted', sub: 'on the wire', size: 1.8 },
      { id: 'accepted', kind: 'block', at: [9.5, 5], tone: 'mint', icon: 'antenna', label: 'accepted', sub: 'operator took it', size: 1.8 },
      { id: 'delivered', kind: 'block', at: [13, 5], tone: 'green', icon: 'check', label: 'delivered', sub: 'handset confirmed', size: 1.8 },
      { id: 'rejected', kind: 'block', at: [-1, 1], tone: 'sand', icon: 'ban', label: 'rejected', sub: 'we said no', size: 1.8 },
      { id: 'carrier_rejected', kind: 'block', at: [6, 1], tone: 'orange', icon: 'x', label: 'carrier_\nrejected', sub: 'refused at gateway', size: 1.8 },
      { id: 'expired', kind: 'block', at: [6, 9], tone: 'slate', icon: 'clock', label: 'expired', sub: 'no receipt in time', size: 1.8 },
      { id: 'undelivered', kind: 'block', at: [9.5, 9], tone: 'rose', icon: 'alert', label: 'undelivered', sub: 'receipt: failed', size: 1.8 },
      { id: 'wallet', kind: 'db', at: [9.5, 12.5], tone: 'violet', icon: 'wallet', label: 'Wallet', sub: 'holds, charges, refunds' },
    ],
    wires: [
      { id: 'w-q-sg', from: 'queued', to: 'submitting', via: [] },
      { id: 'w-sg-sd', from: 'submitting', to: 'submitted', via: [] },
      { id: 'w-sd-a', from: 'submitted', to: 'accepted', via: [] },
      { id: 'w-a-d', from: 'accepted', to: 'delivered', via: [] },
      { id: 'w-q-r', from: 'queued', to: 'rejected', via: [] },
      { id: 'w-sg-r', from: 'submitting', to: 'rejected', via: [[2.5, 1]] },
      { id: 'w-sd-cr', from: 'submitted', to: 'carrier_rejected', via: [] },
      { id: 'w-q-e', from: 'queued', to: 'expired', via: [[-1, 9]] },
      { id: 'w-sd-e', from: 'submitted', to: 'expired', via: [] },
      { id: 'w-a-e', from: 'accepted', to: 'expired', via: [[9.5, 6.5], [6, 6.5]] },
      { id: 'w-a-u', from: 'accepted', to: 'undelivered', via: [] },
      { id: 'w-u-w', from: 'undelivered', to: 'wallet', via: [], dash: true },
      { id: 'w-e-w', from: 'expired', to: 'wallet', via: [[6, 12.5]], dash: true },
    ],
    lanes: [
      { id: 'validity', from: [0, 10.5], to: [4, 10.5], label: 'validity window' },
    ],
  },

  steps: [
    { title: 'Taken is not received', short: 'The job', tag: 'Problem',
      show: ['queued', 'submitting', 'submitted', 'accepted', 'delivered'],
      focus: ['accepted', 'delivered'], hot: ['delivered'],
      stats: { state: '–', shown: '–', money: '–' },
      flows: [{ path: ['queued', 'submitting', 'submitted', 'accepted', 'delivered'], kind: 'msg', n: 1 }],
      pills: [
        { at: 'accepted', text: 'carrier took it', icon: 'antenna' },
        { at: 'delivered', text: 'phone got it: charged', icon: 'coin' },
      ],
      changed: [
        { sign: '+', text: 'accepted and delivered are separate states' },
        { sign: '~', text: 'Only delivered costs the customer money' },
      ],
      body: ['A carrier taking a message is not a phone receiving it. Relay keeps the two apart as separate states, and only the second one costs the customer money.',
        'The code says why: merging them “is the dishonesty this product exists to compete against, so they are separate states and the type system keeps them apart.”'],
      refs: ['internal/domain/messaging/state.go::State'] },

    { title: 'Nine states, one table of moves', short: 'States', tag: 'How it works',
      show: ['queued', 'submitting', 'submitted', 'accepted', 'delivered', 'rejected', 'carrier_rejected', 'expired', 'undelivered'],
      focus: [],
      stats: { state: '9 states' },
      pills: [
        { at: [3.2, 6.76, 0], text: 'every wire: a legal move', icon: 'route' },
        { at: 'queued', text: 'late submit: off-table', icon: 'alert', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'legalTransitions: the whole machine' },
        { sign: '~', text: 'Settlement asks CanTransition first' },
        { sign: '-', text: 'Send path and ApplyLateSubmit do not ask' },
      ],
      body: ['<code>legalTransitions</code> is the whole machine in one place: queued, submitting, submitted, accepted, delivered, undelivered, rejected, carrier_rejected and expired. “A transition absent from this map is a bug, not an edge case.”',
        'Settlement asks <code>CanTransition</code> before applying any receipt or expiry. A receipt may also settle a submitted message straight to delivered or undelivered: an RCS send whose reply was lost (no wire drawn). Two writers do not ask: the send path, and <code>ApplyLateSubmit</code>, which writes queued → accepted or queued → carrier_rejected.'],
      refs: ['internal/domain/messaging/state.go::legalTransitions', 'internal/domain/messaging/state.go::CanTransition', 'internal/sending/drain.go::Service.ApplyLateSubmit'] },

    { title: 'The happy path', short: 'Happy path', tag: 'How it works',
      show: ['queued', 'submitting', 'submitted', 'accepted', 'delivered', 'rejected', 'carrier_rejected', 'expired', 'undelivered'],
      focus: ['queued', 'submitted', 'accepted', 'delivered'], hot: ['accepted'],
      stats: { state: 'delivered', shown: 'delivered', money: 'charged' },
      flows: [{ path: ['queued', 'submitting', 'submitted', 'accepted', 'delivered'], kind: 'msg', n: 1, once: true }],
      pills: [
        { at: 'submitting', text: 'skipped in practice', icon: 'x', warn: true },
        { at: 'submitted', text: 'only on a timeout', icon: 'hourglass', small: true },
        { at: 'undelivered', text: 'unrenderable: no receipt', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '~', text: 'The verdict is written onto the queued row' },
        { sign: '-', text: 'No path writes submitting today' },
        { sign: '~', text: 'submitted only when a submit went unanswered' },
      ],
      body: ['<b>queued</b>: checked, money held, row written, customer answered. <b>accepted</b>: the operator returned a message id. <b>delivered</b>: a receipt said the handset has it. <b>submitted</b> is written only when a submit went out and got no answer in time.',
        'The send path writes the operator’s verdict straight onto the queued row. No path writes <b>submitting</b> today. One more shortcut: rich content a handset cannot render is written <b>undelivered</b> (<code>rich_content_unsupported</code>) with no receipt at all.'],
      refs: ['internal/sending/coalesce.go::settledRows', 'internal/sending/service.go::outcomeOf', 'internal/sending/batch.go::Service.recordUnrenderable'] },

    { title: 'Our refusal, or one at the gateway', short: 'Refusals', tag: 'How it works',
      show: ['queued', 'submitting', 'submitted', 'accepted', 'delivered', 'rejected', 'carrier_rejected', 'expired', 'undelivered'],
      focus: ['queued', 'submitting', 'submitted', 'rejected', 'carrier_rejected'], hot: ['carrier_rejected'],
      stats: { state: 'rejected / carrier_rejected', shown: 'rejected / failed', money: 'refunded' },
      flows: [
        { path: ['queued', 'rejected'], kind: 'fail', n: 2 },
        { path: ['submitted', 'carrier_rejected'], kind: 'fail', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'rejected', text: 'before submission only', icon: 'ban' },
        { at: 'carrier_rejected', text: 'NO_RCS_CONNECTION too', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'rejected: our gate or the router’s three' },
        { sign: '+', text: 'carrier_rejected: at or after the gateway' },
        { sign: '~', text: 'Both release the money' },
      ],
      body: ['<b>rejected</b> happens only before submission: our gate, or one of the router’s three refusals (<code>no_operator_bind</code>, <code>dlt_ids_missing</code>, <code>outside_promotional_window</code>).',
        '<b>carrier_rejected</b> is anything else refused at or after the gateway call. Usually that is the operator, but it also covers <code>NO_RCS_CONNECTION</code>, <code>ENCODING</code> and <code>SUBMIT_FAILED</code>, which no operator saw. Both release the money.'],
      refs: ['internal/domain/messaging/state.go::StateCarrierRejected', 'internal/sending/service.go::ourRefusals', 'internal/sending/service.go::outcomeOf'] },

    { title: 'Terminal means terminal', short: 'Terminal', tag: 'Key idea',
      show: ['queued', 'submitting', 'submitted', 'accepted', 'delivered', 'rejected', 'carrier_rejected', 'expired', 'undelivered'],
      focus: ['delivered', 'undelivered', 'rejected', 'carrier_rejected', 'expired'], hot: ['delivered'],
      pills: [
        { at: 'delivered', text: 'READ sets read_at once', icon: 'eye' },
        { at: 'undelivered', text: 'replay: no change', icon: 'refresh' },
        { at: 'expired', text: 'leads nowhere', icon: 'ban', small: true },
      ],
      changed: [
        { sign: '+', text: 'Five terminal states lead nowhere' },
        { sign: '~', text: 'A replayed receipt is refused, unchanged' },
        { sign: '-', text: 'No dedupe table needed' },
      ],
      body: ['Delivered, undelivered, rejected, carrier_rejected and expired lead nowhere (<code>IsTerminal</code>). Carriers retry receipts, so a replay of a terminal message is refused by <code>settlementFor</code> and changes nothing. That is what makes receipt ingest idempotent without a dedupe table.',
        'One exception: a READ report on a delivered message records <code>read_at</code>, once, without changing the state.'],
      idea: 'A replayed receipt must never walk a message backwards or release its money twice.',
      refs: ['internal/domain/messaging/state.go::IsTerminal', 'internal/sending/service.go::settlementFor'] },

    { title: 'What each state does to money', short: 'Money', tag: 'Key idea',
      show: ['queued', 'submitting', 'submitted', 'accepted', 'delivered', 'rejected', 'carrier_rejected', 'expired', 'undelivered', 'wallet'],
      focus: ['delivered', 'undelivered', 'rejected', 'carrier_rejected', 'expired', 'wallet'], hot: ['wallet'],
      stats: { state: 'undelivered', money: 'refunded' },
      flows: [
        { path: ['undelivered', 'wallet'], kind: 'money', n: 2 },
        { path: ['expired', 'wallet'], kind: 'money', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'delivered', text: 'charge: hold stays spent', icon: 'coin', tone: 'green' },
        { at: 'carrier_rejected', text: 'release', icon: 'wallet', small: true },
        { at: 'rejected', text: 'release', icon: 'wallet', small: true },
      ],
      changed: [
        { sign: '+', text: 'delivered: charge, no new ledger row' },
        { sign: '+', text: 'Four other endings: release the hold' },
        { sign: '~', text: 'In flight: none, the hold stays' },
      ],
      body: ['<code>EffectOf</code> maps each state to a money effect. <b>delivered</b> is <code>charge</code>: the hold taken at send time stays spent, with no new ledger row. <b>undelivered</b>, <b>rejected</b>, <b>carrier_rejected</b> and <b>expired</b> are <code>release</code>: the hold comes back.',
        'Every other state is <code>none</code>: the message is in flight and its hold stays in place.'],
      refs: ['internal/domain/messaging/state.go::EffectOf', 'internal/domain/messaging/state.go::BillingEffect'] },

    { title: 'What the customer is shown', short: 'Shown as', tag: 'How it works',
      show: ['queued', 'submitting', 'submitted', 'accepted', 'delivered', 'rejected', 'carrier_rejected', 'expired', 'undelivered', 'wallet'],
      focus: ['queued', 'submitted', 'accepted', 'delivered', 'undelivered'], hot: ['accepted'],
      stats: { state: 'accepted', shown: 'sent', money: 'held' },
      pills: [
        { at: 'accepted', text: 'shown: sent', icon: 'eye', warn: true },
        { at: 'delivered', text: 'shown: delivered', icon: 'check', tone: 'green' },
        { at: 'undelivered', text: 'shown: failed', icon: 'x', small: true },
      ],
      changed: [
        { sign: '+', text: 'ContractStatus: nine states into five' },
        { sign: '~', text: 'accepted is sent, never delivered' },
      ],
      body: ['<code>ContractStatus</code> turns nine states into the five the dashboard and API show: queued, sent, delivered, rejected and failed.',
        '“Accepted maps to ‘sent’, NOT ‘delivered’. That single line is where the honesty claim is kept or broken.”'],
      refs: ['internal/domain/messaging/state.go::ContractStatus'] },

    { title: 'Why even queued can expire', short: 'Expiry', tag: 'Case',
      show: ['queued', 'submitting', 'submitted', 'accepted', 'delivered', 'rejected', 'carrier_rejected', 'expired', 'undelivered', 'wallet', 'validity'],
      focus: ['queued', 'submitted', 'accepted', 'expired', 'validity'], hot: ['expired'],
      stats: { state: 'expired', shown: 'failed', money: 'refunded' },
      flows: [
        { path: ['queued', 'expired'], kind: 'fail', n: 1 },
        { path: ['accepted', 'expired'], kind: 'fail', n: 1, delay: 0.7 },
      ],
      pills: [
        { at: 'queued', text: 'process died here', icon: 'alert', warn: true },
        { at: [3.59, 6.61, 0], text: 'never said anything', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'The reconciler expires a stranded queued row' },
        { sign: '~', text: 'No receipt in the window: expired' },
        { sign: '~', text: 'Expired kept apart from undelivered' },
      ],
      body: ['A process that dies between recording a message and handing it to an operator leaves it queued with its money held. The reconciler moves it to expired and gives the money back.',
        'Submitted and accepted messages expire the same way when no receipt comes within the validity window. Expired is kept apart from undelivered: “the carrier said it failed” and “the carrier never said anything” are different facts.'],
      refs: ['internal/domain/messaging/state.go::StateExpired', 'internal/sending/reconciler.go::Service.Reconcile'] },

    { title: 'Error codes people can read', short: 'Error classes', tag: 'How it works',
      show: ['queued', 'submitting', 'submitted', 'accepted', 'delivered', 'rejected', 'carrier_rejected', 'expired', 'undelivered', 'wallet', 'validity'],
      focus: ['undelivered', 'carrier_rejected', 'rejected', 'expired'], hot: ['undelivered'],
      pills: [
        { at: [11.29, 9.53, 0], text: 'UNDELIV:001: unreachable', icon: 'phone' },
        { at: 'carrier_rejected', text: 'INVALID_SENDER: rejected', icon: 'x' },
        { at: 'expired', text: 'DND_BLOCKED: blocked', icon: 'ban', small: true },
      ],
      changed: [
        { sign: '+', text: 'Four classes: blocked, unreachable, rejected, expired' },
        { sign: '~', text: 'The stat decides; the operator’s err is kept' },
        { sign: '~', text: 'An unknown code is rejected' },
      ],
      body: ['“DELIVRD/UNDELIV/107 tells a developer nothing on its own.” <code>ClassifyCarrierError</code> sorts every failure into one of four classes, blocked, unreachable, rejected or expired, with a sentence that explains it.',
        'For an SMPP receipt the <code>stat</code> decides the class and the operator’s <code>err</code> is kept beside it. <code>DND_BLOCKED</code> is blocked; <code>ABSENT_SUBSCRIBER</code> is unreachable; an unknown code is rejected.'],
      refs: ['internal/domain/messaging/state.go::ClassifyCarrierError', 'internal/domain/messaging/state.go::ErrorClass'] },

    { title: 'The whole machine', short: 'Summary', tag: 'Insight',
      show: ['queued', 'submitting', 'submitted', 'accepted', 'delivered', 'rejected', 'carrier_rejected', 'expired', 'undelivered', 'wallet', 'validity'],
      focus: [],
      flows: [
        { path: ['queued', 'submitting', 'submitted', 'accepted', 'delivered'], kind: 'msg', n: 1 },
        { path: ['undelivered', 'wallet'], kind: 'money', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'delivered', text: 'the only charge', icon: 'coin', tone: 'green' },
        { at: 'wallet', text: 'every other end: refund', icon: 'wallet' },
      ],
      changed: [
        { sign: '~', text: 'One table of legal moves' },
        { sign: '~', text: 'Five terminal states, replays cannot move them' },
        { sign: '~', text: 'accepted is shown as sent' },
      ],
      body: ['<ul><li>Nine states, one table of legal moves, enforced where receipts and expiries land.</li><li>Five terminal states; replays cannot move them.</li><li>Only delivered keeps the money; every other ending gives it back.</li><li>Customers see sent for accepted, never delivered.</li></ul>'],
      refs: ['internal/domain/messaging/state.go::legalTransitions'] },
  ],
});

/* ------------------------------------------------------------------ */
/* 5. When no receipt comes                                            */
/*                                                                     */
/*   back    Reconciler [-0.5,3] → ClickHouse [3.5,3] → Settler [7.5,3]; lane "15-min slices"     */
/*           sandbox [3.5,-1] → drainer [7.5,-1] → Settler                                       */
/*   front   operator tower [-0.5,11] → SMPP bind [3.5,11] → ApplyLateSubmit [3.5,7] → Postgres   */
/*           [7.5,7] ← Settler; lane "listens 48 h" in front of the bind                          */
/* ------------------------------------------------------------------ */
RELAY.lesson({
  id: 'no-receipt', chapter: 'carrier', order: 5, title: 'When no receipt comes', minutes: 7, level: 'Intermediate',
  summary: 'How silence becomes a refund, how late operator answers are applied, and what the sandbox does and does not simulate.',
  learn: [
    { text: 'What the reconciler looks for, and when', at: 1 },
    { text: 'Why silence is refunded as expired', at: 2 },
    { text: 'How a late submit_sm_resp is applied', at: 3 },
    { text: 'Which test numbers give which outcome, and where', at: 6 },
  ],
  stats: [
    { id: 'window', label: 'Expires after', icon: 'clock' },
    { id: 'sweep', label: 'Per sweep', icon: 'search' },
    { id: 'outcome', label: 'Outcome', icon: 'receipt' },
  ],

  scene: {
    label: 'Reconciler, late submits and the sandbox',
    nodes: [
      { id: 'reconciler', kind: 'block', at: [-0.5, 3], tone: 'blue', icon: 'refresh', label: 'Reconciler', sub: 'every 15 min' },
      { id: 'ch', kind: 'db', at: [3.5, 3], tone: 'orange', icon: 'database', label: 'ClickHouse', sub: 'HeldMessages' },
      { id: 'bind', kind: 'block', at: [3.5, 11], tone: 'mint', icon: 'plug', label: 'SMPP bind', sub: 'pending, in memory' },
      { id: 'carrier', kind: 'tower', at: [-0.5, 11], tone: 'orange', icon: 'antenna', label: 'Operator SMSC', sub: 'answers late' },
      { id: 'drainer', kind: 'block', at: [7.5, -1], tone: 'slate', icon: 'refresh', label: 'Sandbox\ndrainer', sub: 'every 2 s', size: 1.6, height: 0.9 },
      { id: 'settle', kind: 'block', at: [7.5, 3], tone: 'blue', icon: 'cpu', label: 'Settler', sub: 'refund + new row' },
      { id: 'late', kind: 'block', at: [3.5, 7], tone: 'blue', icon: 'hourglass', label: 'ApplyLate\nSubmit', sub: 'writes its own rows' },
      { id: 'sandbox', kind: 'block', at: [3.5, -1], tone: 'slate', icon: 'box', label: 'Sandbox', sub: 'test-key sends' },
      { id: 'pg', kind: 'db', at: [7.5, 7], tone: 'violet', icon: 'wallet', label: 'Postgres', sub: 'wallet_ledger' },
    ],
    wires: [
      { id: 'w-reconciler-ch', from: 'reconciler', to: 'ch', via: [] },
      { id: 'w-ch-settle', from: 'ch', to: 'settle', via: [] },
      { id: 'w-settle-pg', from: 'settle', to: 'pg', via: [] },
      { id: 'w-carrier-bind', from: 'carrier', to: 'bind', via: [] },
      { id: 'w-bind-late', from: 'bind', to: 'late', via: [] },
      { id: 'w-late-pg', from: 'late', to: 'pg', via: [] },
      { id: 'w-sandbox-drainer', from: 'sandbox', to: 'drainer', via: [] },
      { id: 'w-drainer-settle', from: 'drainer', to: 'settle', via: [] },
    ],
    lanes: [
      { id: 'band', from: [-0.1, 1.3], to: [1.75, -0.55], label: '15-min slices' },
      { id: 'pending', from: [2, 13], to: [6, 13], label: 'listens 48 h' },
    ],
  },

  steps: [
    { title: 'Silence', short: 'The job', tag: 'Problem',
      show: ['carrier', 'bind', 'settle', 'pg', 'reconciler', 'ch'],
      focus: ['carrier', 'pg'],
      stats: { window: '–', sweep: '–', outcome: 'accepted, waiting' },
      pills: [
        { at: 'carrier', text: 'no receipt', icon: 'x', warn: true },
        { at: 'pg', text: 'money still held', icon: 'wallet' },
      ],
      changed: [
        { sign: '+', text: 'Receipts are best effort' },
        { sign: '~', text: 'A silent message would stay held forever' },
      ],
      body: ['Receipts are best effort. Carriers drop them, networks partition, and Relay’s own ingest can be down during a deploy. A message that never hears back would keep its money held.',
        'In the code’s words, that means “a tenant is charged forever for a message nobody can prove arrived — which is exactly the billing behaviour this product is built to replace.”'] },

    { title: 'Every 15 minutes, look for silence', short: 'Reconciler', tag: 'How it works',
      show: ['carrier', 'bind', 'settle', 'pg', 'reconciler', 'ch', 'band'],
      focus: ['reconciler', 'ch', 'band'], hot: ['reconciler'],
      stats: { window: '≈ 48 h', sweep: '50,000 a page' },
      flows: [{ path: ['reconciler', 'ch'], kind: 'msg', n: 1 }],
      pills: [
        { at: 'ch', text: 'unchanged ≥ 48 h', icon: 'clock' },
        { at: 'reconciler', text: 'from a saved position', icon: 'list' },
        { at: [-0.07, -0.52, 0], text: 'nothing falls behind', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'Walks forward from a saved position' },
        { sign: '~', text: '15-min slices, 50,000 a page, 10-min budget' },
        { sign: '+', text: 'A history sweep reaches back 366 days' },
      ],
      body: ['The reconciler runs every 15 minutes. It walks <code>created_at</code> forward from a position saved in <code>reconciler_watermarks</code>, in 15-minute slices and pages of 50,000, up to 48 hours ago, and picks messages still queued, submitted or accepted. A slice left unfinished is read again, never passed.',
        'Each run has a 10-minute budget. Behind that front, a history sweep walks back up to 366 days for rows written late or messages a restart forgot. Nothing falls out: a silent message expires about 48 hours after its last change (for most, about when it was sent), later only while the reconciler is behind.'],
      refs: ['internal/sending/reconciler.go::Service.Reconcile', 'internal/sending/reconciler.go::DefaultValidityWindow=48 * time.Hour', 'internal/sending/reconciler.go::reconcileSlice=15 * time.Minute', 'internal/sending/reconciler.go::reconcileBudget=10 * time.Minute', 'internal/sending/reconciler.go::reconcileHorizon=366 * 24 * time.Hour', 'internal/store/messages.go::HeldMessages', 'db/migrations/00101_reconciler_watermark.sql', 'cmd/control-api/main.go::run', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'Expired, and refunded', short: 'Expire', tag: 'Key idea',
      show: ['carrier', 'bind', 'settle', 'pg', 'reconciler', 'ch', 'band'],
      focus: ['ch', 'settle', 'pg'], hot: ['settle'],
      stats: { outcome: { v: 'expired, refunded', tone: 'bad' } },
      flows: [
        { path: ['reconciler', 'ch', 'settle'], kind: 'fail', n: 2 },
        { path: ['settle', 'pg'], kind: 'money', n: 1, delay: 1.4 },
      ],
      pills: [
        { at: 'settle', text: 'same rules as a receipt', icon: 'check' },
        { at: 'pg', text: 'hold released', icon: 'wallet' },
        { at: 'reconciler', text: 'one tenant never stalls', icon: 'users', small: true },
      ],
      changed: [
        { sign: '+', text: 'Each stale message: expired, code EXPIRED' },
        { sign: '~', text: 'Through the same settler as a receipt' },
        { sign: '-', text: 'Expired never triggers a fallback' },
      ],
      body: ['Each stale message becomes a request to move it to <code>expired</code> with code <code>EXPIRED</code>, through the same settler a real receipt uses, “so the transition legality check and the refund rules stay identical to a real carrier report arriving late.”',
        'One tenant that cannot settle, for example a deleted account, never stalls the sweep for everyone else.'],
      idea: 'Silence is treated as failure, and failure is free. Expired never triggers a fallback send, because the message may well have arrived.',
      refs: ['internal/sending/reconciler.go::Service.Reconcile', 'internal/sending/settler.go::Settler.SettleMany'] },

    { title: 'A submit answered late', short: 'Late answer', tag: 'How it works',
      show: ['carrier', 'bind', 'settle', 'pg', 'reconciler', 'ch', 'band', 'late', 'pending'],
      focus: ['carrier', 'bind', 'late', 'pg', 'pending'], hot: ['late'],
      stats: { window: 'listens 48 h', outcome: 'accepted late' },
      flows: [
        { path: ['carrier', 'bind', 'late'], kind: 'ok', n: 1, once: true },
        { path: ['late', 'pg'], kind: 'money', n: 1, once: true, delay: 2, label: 'if refused' },
      ],
      pills: [
        { at: 'late', text: 'not through the settler', icon: 'alert', warn: true },
        { at: 'bind', text: 'redial forgets the list', icon: 'refresh', small: true },
        { at: 'pg', text: 'refused: refund', icon: 'wallet' },
      ],
      changed: [
        { sign: '+', text: 'No answer in 30 s: submitted, hold kept' },
        { sign: '+', text: 'ApplyLateSubmit writes the row itself' },
        { sign: '-', text: 'Restart or redial: the reconciler settles it' },
      ],
      body: ['A submit with no <code>submit_sm_resp</code> within 30 s stays submitted with its hold, and the bind keeps listening for 48 hours. When the answer comes, <code>ApplyLateSubmit</code> writes the row itself, accepted with its id or refused with a refund. It does not go through the settler.',
        'The waiting list lives in memory on that bind’s session: a restart, redial or rebind forgets it, and the reconciler settles those messages instead.'],
      refs: ['internal/sending/drain.go::Service.ApplyLateSubmit', 'internal/connector/smpp.go::lateSubmitWindow=48 * time.Hour', 'internal/connector/smpp.go::smppResponseTimeout=30 * time.Second', 'internal/connector/smpp.go::SMPPBind.sendLater', 'internal/connector/smpp.go::SMPPBind.forgetAbandonedSubmits'] },

    { title: 'An answer after expiry', short: 'Too late', tag: 'Case',
      show: ['carrier', 'bind', 'settle', 'pg', 'reconciler', 'ch', 'band', 'late', 'pending'],
      focus: ['bind', 'late', 'settle'], hot: ['late'],
      stats: { outcome: 'stays expired' },
      flows: [{ path: ['carrier', 'bind', 'late'], kind: 'ok', n: 1, once: true }],
      pills: [
        { at: 'late', text: 'already expired: ignored', icon: 'ban', warn: true },
        { at: 'settle', text: 'refunded once either way', icon: 'check', small: true },
        { at: 'bind', text: 'version two ahead', icon: 'layers', small: true },
      ],
      changed: [
        { sign: '~', text: 'Only queued or submitted messages move' },
        { sign: '~', text: 'From queued: a version two ahead' },
        { sign: '~', text: 'Outside the settler, still refunded once' },
      ],
      body: ['<code>ApplyLateSubmit</code> only moves a message still queued or submitted. One the reconciler already expired stays expired, because its hold is already back. From queued it writes a version two ahead, not one, so the send path’s own version 2 cannot replace it.',
        'It runs outside the settler, so a late refusal and an expiry can reach the same message at the same moment. Each refund is recorded per message in <code>message_releases</code>, so only the first moves money.'],
      refs: ['internal/sending/drain.go::Service.ApplyLateSubmit', 'internal/sending/drain.go::Service.lateSubmitted', 'internal/store/holds.go::ReleaseHolds', 'db/migrations/00098_refund_once.sql', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'The sandbox: simulated sends', short: 'Sandbox', tag: 'How it works',
      show: ['carrier', 'bind', 'settle', 'pg', 'reconciler', 'ch', 'band', 'late', 'pending', 'sandbox', 'drainer'],
      focus: ['sandbox', 'drainer', 'settle'], hot: ['sandbox'],
      flows: [{ path: ['sandbox', 'drainer', 'settle'], kind: 'dlr', n: 2 }],
      pills: [
        { at: 'sandbox', text: 'cost 0, no money moves', icon: 'coin' },
        { at: 'drainer', text: 'every 2 seconds', icon: 'clock' },
        { at: 'carrier', text: 'real binds: SMS is live', icon: 'antenna', small: true },
      ],
      changed: [
        { sign: '+', text: 'No live carrier: test-key sends only' },
        { sign: '+', text: 'The sandbox queues its own receipts' },
        { sign: '~', text: 'Real binds: test-key sends go live too' },
      ],
      body: ['A channel with no live carrier is in sandbox mode. There, only sends made with a test key are accepted; they are simulated at cost 0, so no money moves. The sandbox queues its own receipts, and a drainer applies them every 2 seconds through the same settler.',
        'It exists so “the whole lifecycle is observable locally”. On a deployment with real binds, SMS is live, and even test-key sends go to the real operator.'],
      refs: ['internal/sending/drain.go::Service.DrainSandboxReports', 'internal/connector/sandbox.go::Sandbox', 'internal/api/channels.go::Server.channelDisposition'] },

    { title: 'Pick the outcome with the last digits', short: 'Test numbers', tag: 'Case',
      show: ['carrier', 'bind', 'settle', 'pg', 'reconciler', 'ch', 'band', 'late', 'pending', 'sandbox', 'drainer'],
      focus: ['sandbox', 'drainer', 'settle'], hot: ['sandbox'],
      stats: { outcome: '…001 → undelivered' },
      flows: [{ path: ['sandbox', 'drainer', 'settle'], kind: 'dlr', n: 1 }],
      pills: [
        { at: 'sandbox', text: 'sandbox mode only', icon: 'box' },
        { at: 'drainer', text: '…003: never reports', icon: 'clock', small: true },
        { at: [9.22, 3.98, 0], text: '…001: ABSENT_SUBSCRIBER', icon: 'x' },
      ],
      changed: [
        { sign: '+', text: 'The last three digits pick the outcome' },
        { sign: '~', text: '…003 is accepted, then the reconciler expires it' },
        { sign: '-', text: 'Where SMS is live: a real message' },
      ],
      body: ['In sandbox mode the outcome follows the number’s last three digits:',
        '<ul><li><code>…000</code>: refused at submit, <code>INVALID_SENDER</code>.</li><li><code>…001</code>: undelivered, <code>ABSENT_SUBSCRIBER</code>.</li><li><code>…002</code>: undelivered, <code>DND_BLOCKED</code>.</li><li><code>…003</code>: accepted, never reports; the reconciler expires it.</li><li>Anything else: delivered.</li></ul>',
        'Where SMS is live, these numbers go to the real operator like any other.'],
      refs: ['internal/connector/sandbox.go::outcomeFor', 'internal/connector/sandbox.go::Sandbox.Submit'] },

    { title: 'How a silent message ends', short: 'Summary', tag: 'Insight',
      show: ['carrier', 'bind', 'settle', 'pg', 'reconciler', 'ch', 'band', 'late', 'pending', 'sandbox', 'drainer'],
      focus: ['reconciler', 'ch', 'settle', 'pg', 'carrier', 'bind', 'late'], hot: ['reconciler'],
      flows: [
        { path: ['reconciler', 'ch', 'settle', 'pg'], kind: 'fail', n: 1 },
        { path: ['carrier', 'bind', 'late'], kind: 'ok', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'reconciler', text: 'resumes where it stopped', icon: 'refresh' },
        { at: 'late', text: 'writes on its own', icon: 'hourglass', small: true },
        { at: 'sandbox', text: 'test keys, no cost', icon: 'key', small: true },
      ],
      changed: [
        { sign: '~', text: 'No receipt: expired and refunded at ~48 h' },
        { sign: '~', text: 'Late answers applied for 48 hours' },
        { sign: '~', text: 'Receipts and expiries share the settler' },
      ],
      body: ['<ul><li>No receipt: expired and refunded about 48 hours after its last change; none is skipped.</li><li>A late operator answer applies for 48 hours, unless the message ended or the bind redialled.</li><li>Receipts and expiries share the settler; late answers write alone; each refund happens once.</li><li>The sandbox simulates test-key sends free where a channel is not live.</li></ul>'],
      idea: 'Silence is refunded on a schedule. The reconciler remembers where it got to, so a message expires late only while the reconciler is down.',
      refs: ['internal/sending/reconciler.go::DefaultValidityWindow=48 * time.Hour', 'internal/sending/reconciler.go::Service.Reconcile', 'db/migrations/00101_reconciler_watermark.sql', 'internal/connector/smpp.go::lateSubmitWindow=48 * time.Hour'] },
  ],
});
