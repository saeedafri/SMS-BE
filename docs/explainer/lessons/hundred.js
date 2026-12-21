/* Chapter "Volume and scale": 100 crore messages a day, SMS or RCS, every scenario.
   Sits after "The throughput we provide" (0.2) in lessons/volume.js.

   Operator figures come from documentation/throughput-study/hundred-crore.md (§0–§6 and §10);
   Relay's own rates, limits and machines from documentation/throughput-study/architecture-and-tests.md,
   written against b597a22, the commit production runs. Facts about Relay's behaviour also cite the
   code. Arithmetic no source publishes is labelled "our arithmetic"; measured runs were on 2-vCPU
   copies of production against simulated carriers, never a delivered-to-handset rate.

   Scene: the flow runs along gx (to the lower right on screen); SMS sits on the upper rows
   (small gy), RCS on the lower rows (large gy).

     sources   campaigns [-1,0.5] · API customers [-1,4.5]
     Relay     Relay server [3,3] · ghosted second server [3,-1] · RCS sender [3,8.5]
     SMS       SMS binds [7,1] → towers Airtel [11,-1] · Jio [11,2.5] · Vi [11,6]
     RCS       RCS sender → Airtel IQ [7,7] · Jio RBM [7,10] · Vi RBM [7,13]
     phones    handsets [11.5,10]; webhooks return RCS platforms → nginx [3,12.5] → Relay
     lanes     "24 h" and "11 h promo" between the SMS and RCS rows; the window by the binds */
RELAY.lesson({
  id: 'hundred-crore', chapter: 'scale', order: 0.25, title: '100 crore a day, SMS or RCS: every scenario', minutes: 14, level: 'Intermediate',
  summary: 'What 100 crore messages a day asks of Relay and of the operators, case by case: one bind, one or ten campaigns, promotional hours, many tenants, many binds or accounts, RCS webhooks, operator accounts and Google’s caps. What fits, what fails, and what must be built.',
  learn: [
    { text: 'What 100 crore a day means per second, in each sending window', at: 0 },
    { text: 'Which SMS scenarios fit a day, and how many binds they need', at: 2 },
    { text: 'Why RCS is bounded by accounts, servers and Google’s caps', at: 9 },
    { text: 'What Relay can provide, is providing, and must build', at: 12 },
  ],
  stats: [
    { id: 'need', label: 'Needed a second', icon: 'gauge' },
    { id: 'can', label: 'Relay or route gives', icon: 'cpu' },
    { id: 'verdict', label: 'Verdict', icon: 'check' },
  ],

  scene: {
    label: '100 crore a day through Relay, SMS and RCS',
    nodes: [
      { id: 'campaigns', kind: 'block', at: [-1, 0.5], tone: 'blue', icon: 'send', label: 'Campaigns', sub: '1 or 10 at once', size: 1.6, height: 0.9 },
      { id: 'api', kind: 'server', at: [-1, 4.5], tone: 'slate', icon: 'key', label: 'API customers', sub: 'many tenants' },
      { id: 'relay2', kind: 'block', at: [3, -1], tone: 'blue', icon: 'server', label: 'Second server', sub: 'not built', size: 1.4, height: 0.8 },
      { id: 'relay', kind: 'block', at: [3, 3], tone: 'blue', icon: 'cpu', label: 'Relay server', sub: '2 vCPU tested' },
      { id: 'binds', kind: 'block', at: [7, 1], tone: 'orange', icon: 'plug', label: 'SMS binds', sub: 'SMPP sessions', size: 1.6, height: 0.9 },
      { id: 'airtel', kind: 'tower', at: [11, -1], tone: 'orange', label: 'Airtel', sub: 'SMSC' },
      { id: 'jio', kind: 'tower', at: [11, 2.5], tone: 'orange', label: 'Jio', sub: 'SMSC' },
      { id: 'vi', kind: 'tower', at: [11, 6], tone: 'orange', label: 'Vi', sub: 'SMSC' },
      { id: 'rcssend', kind: 'block', at: [3, 8.5], tone: 'blue', icon: 'message', label: 'RCS sender', sub: 'HTTPS', size: 1.6, height: 0.9 },
      { id: 'iq', kind: 'block', at: [7, 7], tone: 'orange', icon: 'message', label: 'Airtel IQ', sub: 'RCS API', size: 1.4, height: 0.8 },
      { id: 'jrbm', kind: 'block', at: [7, 10], tone: 'orange', icon: 'message', label: 'Jio RBM', sub: 'RCS API', size: 1.4, height: 0.8 },
      { id: 'vrbm', kind: 'block', at: [7, 13], tone: 'orange', icon: 'message', label: 'Vi RBM', sub: 'RCS API', size: 1.4, height: 0.8 },
      { id: 'phones', kind: 'crowd', at: [11.5, 10], size: [3, 2], count: 12, tone: 'mint', label: 'Handsets', sub: 'SMS and RCS' },
      { id: 'nginx', kind: 'block', at: [3, 12.5], tone: 'sand', icon: 'shield', label: 'nginx', sub: 'webhooks in', size: 1.4, height: 0.8 },
    ],
    wires: [
      { id: 'w-camp-relay', from: 'campaigns', to: 'relay', via: [[1, 0.5], [1, 3]] },
      { id: 'w-api-relay', from: 'api', to: 'relay', via: [[1, 4.5], [1, 3]] },
      { id: 'w-camp-relay2', from: 'campaigns', to: 'relay2', via: [[1, 0.5], [1, -1]], dash: true },
      { id: 'w-relay2-binds', from: 'relay2', to: 'binds', via: [[7, -1]], dash: true },
      { id: 'w-relay-binds', from: 'relay', to: 'binds', via: [[7, 3]] },
      { id: 'w-binds-airtel', from: 'binds', to: 'airtel', via: [[7, -1]] },
      { id: 'w-binds-jio', from: 'binds', to: 'jio', via: [[8.5, 1], [8.5, 2.5]] },
      { id: 'w-binds-vi', from: 'binds', to: 'vi', via: [[8.5, 1], [8.5, 6]] },
      { id: 'w-airtel-phones', from: 'airtel', to: 'phones', via: [[13, -1], [13, 10]] },
      { id: 'w-jio-phones', from: 'jio', to: 'phones', via: [[13, 2.5], [13, 10]] },
      { id: 'w-vi-phones', from: 'vi', to: 'phones', via: [[13, 6], [13, 10]] },
      { id: 'w-relay-rcs', from: 'relay', to: 'rcssend', via: [] },
      { id: 'w-rcs-iq', from: 'rcssend', to: 'iq', via: [[5, 8.5], [5, 7]] },
      { id: 'w-rcs-jrbm', from: 'rcssend', to: 'jrbm', via: [[5, 8.5], [5, 10]] },
      { id: 'w-rcs-vrbm', from: 'rcssend', to: 'vrbm', via: [[5, 8.5], [5, 13]] },
      { id: 'w-iq-phones', from: 'iq', to: 'phones', via: [[9, 7], [9, 10]] },
      { id: 'w-jrbm-phones', from: 'jrbm', to: 'phones', via: [] },
      { id: 'w-vrbm-phones', from: 'vrbm', to: 'phones', via: [[9, 13], [9, 10]] },
      { id: 'w-iq-nginx', from: 'iq', to: 'nginx', via: [[5, 7], [5, 12.5]], dash: true },
      { id: 'w-jrbm-nginx', from: 'jrbm', to: 'nginx', via: [[5, 10], [5, 12.5]], dash: true },
      { id: 'w-vrbm-nginx', from: 'vrbm', to: 'nginx', via: [[5, 13], [5, 12.5]], dash: true },
      { id: 'w-nginx-relay', from: 'nginx', to: 'relay', via: [[1, 12.5], [1, 3]], dash: true },
    ],
    lanes: [
      { id: 'day', from: [-1.3, 7.2], to: [-1.3, 11.2], label: '24 h: 11,574 a second' },
      { id: 'promo', from: [-0.2, 7.2], to: [-0.2, 11.2], label: '11 h promo: 25,253/s' },
      { id: 'window', from: [4.6, -0.6], to: [4.6, 1.6], label: 'window: 10' },
    ],
  },

  steps: [
    { title: 'What 100 crore a day means, per second', short: 'Per second', tag: 'Numbers',
      show: ['campaigns', 'api', 'relay', 'binds', 'airtel', 'jio', 'vi', 'rcssend', 'iq', 'jrbm', 'vrbm', 'phones', 'nginx', 'day', 'promo'],
      focus: ['campaigns', 'api', 'relay', 'phones', 'day', 'promo'], hot: ['phones'],
      stats: { need: '11,574–34,722/s', can: '?', verdict: '–' },
      flows: [
        { path: ['campaigns', 'relay', 'binds', 'airtel', 'phones'], kind: 'msg', n: 3 },
        { path: ['relay', 'rcssend', 'iq', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
        { path: ['iq', 'nginx', 'relay'], kind: 'dlr', n: 2, delay: 1.2 },
      ],
      pills: [
        { at: 'phones', text: '1,000,000,000 a day', icon: 'users' },
        { at: 'relay', text: 'busy hour: 34,722/s', icon: 'clock' },
        { at: 'nginx', text: '~23,000 webhooks/s', icon: 'inbox' },
      ],
      changed: [
        { sign: '+', text: '24 h: 11,574/s; SMS promo 25,253/s' },
        { sign: '+', text: 'RCS promo 15 h: 18,519/s' },
        { sign: '+', text: 'SMS counts parts; RCS brings webhooks' },
      ],
      body: ['100 crore is 1,000,000,000 messages. Over 24 hours, as OTPs and alerts run, that is 11,574 a second. Promotional SMS may go out only 10:00–21:00, 11 hours: 25,253 a second. Promotional RCS may start 7 am–10 pm, 15 hours: 18,519. A busy hour at an assumed 3× the average: 34,722 (our arithmetic).',
        'Operators count SMS in parts (segments): 160 GSM-7 characters, 153 when split, 70 or 67 in Unicode. TPS, transactions a second, counts parts, the industry norm (Airtel unconfirmed). At an assumed 1.3 parts a message, 24 hours needs 15,046 TPS and the promotional window 32,828.',
        'RCS has no parts: one HTTPS request is one message. But each message comes back as events called webhooks, DELIVERED and READ at least. At about 2 a message, that is roughly 23,000 webhooks a second into Relay on average.'],
      idea: 'Every scenario below is checked against four rates: 11,574, 18,519, 25,253 and 34,722 a second.',
      refs: ['documentation/throughput-study/hundred-crore.md'] },

    { title: 'What one Relay server carried', short: 'Relay measured', tag: 'Numbers',
      show: ['campaigns', 'api', 'relay', 'binds', 'airtel', 'jio', 'vi', 'phones'],
      focus: ['campaigns', 'relay', 'binds'], hot: ['relay'],
      stats: { need: '11,574/s (24 h)', can: { v: '14,580 · 22,280/s', tone: 'good' }, verdict: 'measured, simulated' },
      flows: [
        { path: ['campaigns', 'relay', 'binds', 'jio'], kind: 'msg', n: 5 },
        { path: ['api', 'relay'], kind: 'msg', n: 2, delay: 0.3 },
      ],
      pills: [
        { at: 'relay', text: 'ten: 22,196–22,280/s', icon: 'bolt' },
        { at: 'campaigns', text: 'one: 14,580/s', icon: 'send' },
        { at: 'binds', text: 'simulated operator', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '~', text: 'One campaign 14,580/s, ten 22,280/s' },
        { sign: '+', text: '32 binds: 25,951–26,703/s; window 100' },
        { sign: '-', text: 'Not a delivered-to-handset rate' },
      ],
      body: ['On a local copy of production limited to 2 vCPU and 8 GB, against a simulated operator answering in 30 ms, the code now merged into production carried 14,580 SMS a second for one campaign and 22,196–22,280 for ten on 8 binds; 25,951–26,703 on 32 binds. API sends held 6,000 a second, 0 errors.',
        'Every run gave each bind a window of 100 and <code>max_tps</code> 12,500, the load test’s settings: ten times production’s default window of 10. It is Relay’s own ceiling, not a delivered-to-handset rate. If routes kept up, ten campaigns would carry 192 crore in 24 hours, 88 in 11; 32 binds, 225 and 103 (our arithmetic).',
        'An earlier build, <code>d0828a9</code>, measured 10,736 and 18,694. Before it, one campaign stalled near 3,400 a second, a page of 500 going to one bind after another; now every bind gets its share at once. Four vCPU did not raise SMS (26,709).'],
      refs: ['documentation/throughput-study/architecture-and-tests.md', 'documentation/hardening-2026-12-20/REPORT.md', 'documentation/throughput-study/REPORT.md', 'cmd/loadtest/main.go', 'internal/connector/smpp.go::SMPPRouter.Submit'] },

    { title: 'One bind: 23 days', short: 'One bind', tag: 'Case',
      show: ['relay', 'binds', 'airtel', 'phones', 'window'],
      focus: ['binds', 'airtel', 'window'], hot: ['binds'],
      stats: { need: '11,574/s', can: { v: '500/s, one bind', tone: 'bad' }, verdict: { v: '≈23 days', tone: 'bad' } },
      flows: [
        { path: ['relay', 'binds', 'airtel', 'phones'], kind: 'msg', n: 3 },
        { path: ['airtel', 'binds'], kind: 'ok', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'binds', text: '500/s: about 23 days', icon: 'hourglass', warn: true },
        { at: 'airtel', text: '100 ms: 100/s', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'One bind at 500 TPS: about 23 days' },
        { sign: '+', text: '4.3 crore in 24 h, 2.0 crore in 11 h' },
        { sign: '~', text: 'Window 10 at 100 ms: 100/s (90 bulk)' },
      ],
      body: ['A bind is one SMPP session to an operator’s message centre (SMSC). Take Airtel’s low figure, 500 TPS. One bind sends 500 a second, so 100 crore takes 20 lakh seconds, about 23 days. A bind moves 4.3 crore in 24 hours, 2.0 crore in the 11-hour window (our arithmetic).',
        'The window can cap it lower. It is how many messages may await the operator’s answer; Relay’s default is 10. If Airtel answers in 100 ms, a bind sends 10 ÷ 0.1 = 100 a second (90 for campaigns, which use window − 1), and 100 crore takes about 116 days (129 for campaigns).'],
      idea: 'One bind is never the answer: the window, not the TPS, is often its real cap.',
      refs: ['documentation/throughput-study/hundred-crore.md', 'documentation/airtel/throughput.md', 'internal/connector/smpp.go::tokenInterval', 'internal/connector/smpp_window.go', 'db/migrations/00039_operator_connections.sql::window_size'] },

    { title: 'One campaign or ten', short: 'Campaigns', tag: 'Case',
      show: ['campaigns', 'relay', 'binds', 'airtel', 'jio', 'vi', 'phones', 'day'],
      focus: ['campaigns', 'relay', 'binds', 'day'], hot: ['campaigns'],
      stats: { need: '11,574/s', can: '14,580 · 22,280/s', verdict: { v: 'ten fit in 12.5 h', tone: 'good' } },
      flows: [
        { path: ['campaigns', 'relay', 'binds', 'airtel', 'phones'], kind: 'msg', n: 3 },
        { path: ['relay', 'binds', 'jio', 'phones'], kind: 'msg', n: 2, delay: 0.3 },
        { path: ['relay', 'binds', 'vi', 'phones'], kind: 'msg', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'campaigns', text: 'one: 19.1 h', icon: 'clock' },
        { at: 'relay', text: 'ten: 12.5 h', icon: 'bolt' },
        { at: 'binds', text: '30 or 45 binds at 500', icon: 'plug' },
      ],
      changed: [
        { sign: '~', text: 'One campaign: 19.1 h, needs 30 binds' },
        { sign: '~', text: 'Ten campaigns: 12.5 h, needs 45 binds' },
        { sign: '~', text: 'Up to 32 campaigns at once' },
      ],
      body: ['One campaign runs at the lower of Relay’s 14,580 a second (measured) and its binds × 500, if Airtel’s TPS is per bind. At 14,580, 100 crore takes 68,587 seconds, about 19.1 hours: inside a day with at least 30 binds at 500; 24 binds take about 23 hours (our arithmetic).',
        'Ten campaigns at 22,280 a second finish in about 12.5 hours, with at least 45 binds at 500. That fits transactional traffic spread over 24 hours. A campaign keeps 2 pages of 500 with the operator at once; up to 32 campaigns run at once (<code>CAMPAIGN_CONCURRENCY</code>).'],
      refs: ['documentation/throughput-study/architecture-and-tests.md', 'documentation/throughput-study/hundred-crore.md', 'internal/sending/campaign.go::pagesInFlight=2', 'internal/platform/config/config.go::CampaignConcurrency', 'internal/connector/smpp.go::SMPPRouter.Submit'] },

    { title: 'All promotional, or a busy hour: the edge of one server', short: 'Promo peak', tag: 'Case',
      show: ['campaigns', 'relay', 'relay2', 'binds', 'airtel', 'jio', 'vi', 'phones', 'promo'],
      focus: ['campaigns', 'relay', 'promo'], hot: ['relay'],
      stats: { need: { v: '25,253/s', tone: 'bad' }, can: '22,280 · 26,703/s', verdict: { v: 'busy hour: no', tone: 'bad' } },
      flows: [
        { path: ['campaigns', 'relay', 'binds', 'jio', 'phones'], kind: 'msg', n: 4 },
        { path: ['campaigns', 'relay2'], kind: 'fail', n: 1, delay: 0.6, label: 'not built' },
      ],
      pills: [
        { at: 'relay', text: 'fits only on 32 binds', icon: 'gauge', warn: true },
        { at: 'relay2', text: 'process split: not built', icon: 'ban', warn: true },
      ],
      changed: [
        { sign: '~', text: 'Promo 25,253/s: 88 crore on 8 binds' },
        { sign: '+', text: '32 binds: 25,951–26,703/s, just fits' },
        { sign: '~', text: '4 vCPU flat; process split not built' },
      ],
      body: ['If all 100 crore are promotional SMS, they must fit 10:00–21:00: 25,253 a second. One 2-vCPU server measured 22,196–22,280 on 8 binds, about 88 crore in the window, and 25,951–26,703 on 32 binds, just above the need. A busy hour at 3× needs 34,722 a second (our arithmetic).',
        'A bigger server barely helps: 4 vCPU carried 26,709, flat. A second server needs the process split, which is not built. Kafka and the multi-node settings are on <code>main</code> but off, and only one node may own the binds. The ghosted second server is what the busy hour needs.'],
      idea: 'Transactional 100 crore fits one server on paper; promotional just fits on 32 binds; a busy hour does not.',
      refs: ['documentation/throughput-study/architecture-and-tests.md', 'documentation/throughput-study/hundred-crore.md', 'cmd/control-api/multinode.go::startMultinode', 'internal/platform/config/multinode.go::loadMultinode', 'deploy/multinode/RUNBOOK.md'] },

    { title: 'Many customer accounts share the same binds', short: 'Tenants', tag: 'How it works',
      show: ['campaigns', 'api', 'relay', 'binds', 'airtel', 'jio', 'vi', 'phones'],
      focus: ['campaigns', 'api', 'relay', 'binds'], hot: ['api'],
      stats: { need: '11,574/s', can: '25,000/s a tenant', verdict: 'binds shared in turn' },
      flows: [
        { path: ['api', 'relay', 'binds', 'jio'], kind: 'msg', n: 3 },
        { path: ['campaigns', 'relay', 'binds', 'airtel'], kind: 'msg', n: 3, delay: 0.4 },
      ],
      pills: [
        { at: 'api', text: '25,000/s per tenant', icon: 'key' },
        { at: 'binds', text: 'no share per tenant', icon: 'layers' },
        { at: 'relay', text: '6,000/s API: 0 errors', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'Each tenant: 25,000/s by default' },
        { sign: '~', text: 'All its keys share it; campaigns not counted' },
        { sign: '-', text: 'No per-tenant share of a bind' },
      ],
      body: ['A customer account is a tenant. Each tenant may send 25,000 a second per environment by default (<code>SEND_RATE_PER_SECOND</code>), shared by its API keys, counted in Redis; campaign messages are not counted. Single API sends held 6,000 a second on 2 vCPU, 0 errors, median 39 ms; more was not tested.',
        'All tenants share the same binds, dealt in turn. No tenant has a reserved share of a bind, so every tenant’s messages queue for the same operator TPS. Up to 32 campaigns run at once, whoever owns them.'],
      refs: ['documentation/throughput-study/architecture-and-tests.md', 'documentation/throughput-study/hundred-crore.md', 'internal/api/send_ratelimit.go::Server.allowSend', 'internal/platform/config/config.go::CampaignConcurrency'] },

    { title: 'One operator account: TPS per bind or per account?', short: 'Per bind?', tag: 'Key idea',
      show: ['relay', 'binds', 'airtel', 'phones'],
      focus: ['binds', 'airtel'], hot: ['airtel'],
      stats: { need: '11,574/s', can: '500/s per … ?', verdict: { v: '24–70 binds or accounts', tone: 'bad' } },
      flows: [
        { path: ['relay', 'binds', 'airtel', 'phones'], kind: 'msg', n: 4 },
      ],
      pills: [
        { at: 'airtel', text: 'per bind or account?', icon: 'alert', warn: true },
        { at: 'binds', text: '24 binds for 24 h', icon: 'plug' },
      ],
      changed: [
        { sign: '+', text: 'Per bind: 24, 51 or 70 binds' },
        { sign: '+', text: 'Per account: 500/s whatever the binds' },
        { sign: '~', text: 'Ask Airtel which one it is' },
      ],
      body: ['Airtel quotes 500–600 TPS per connection, 1,000 at most, and approves each bind. It has not said whether a “connection” is one bind or the whole account, and the answer changes everything.',
        'If TPS is per bind, binds add up: 24 hours needs 24 binds at 500 (31 at 1.3 parts), the promotional window 51 (66), a 3× busy hour 70 (91). If it is per account, one account gives 500 a second whatever the binds: 23 days, so 100 crore needs 24–70 accounts (our arithmetic).'],
      idea: 'Ask Airtel first: is 500 TPS per bind or per account?',
      refs: ['documentation/throughput-study/hundred-crore.md', 'documentation/airtel/throughput.md'] },

    { title: 'Many operators, and how many binds', short: 'Bind count', tag: 'Numbers',
      show: ['relay', 'binds', 'airtel', 'jio', 'vi', 'phones'],
      focus: ['binds', 'airtel', 'jio', 'vi'], hot: ['binds'],
      stats: { need: '15,046 TPS (24 h)', can: 'Σ binds × TPS', verdict: '38 binds at 500' },
      flows: [
        { path: ['relay', 'binds', 'airtel', 'phones'], kind: 'msg', n: 2 },
        { path: ['relay', 'binds', 'jio', 'phones'], kind: 'msg', n: 2, delay: 0.3 },
        { path: ['relay', 'binds', 'vi', 'phones'], kind: 'msg', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'binds', text: '38 at 500 or 19 at 1,000', icon: 'plug' },
        { at: 'vi', text: 'Jio, Vi: no figures', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Sum of every operator’s binds' },
        { sign: '+', text: '24 h: 38 binds; 11 h: 83; busy: 113' },
        { sign: '-', text: 'Jio, Vi, BSNL SMS terms unknown' },
      ],
      body: ['Capacity across operators is the sum of each one’s binds. Jio, Vi and BSNL state no SMS TPS, bind or window figure in any document we hold. An Indian SMSC also delivers to other networks (off-net), so the split between operators is commercial, not technical.',
        'With TPS per bind, 25% headroom and 1.3 parts a message: 24 hours needs about 38 binds at 500 TPS or 19 at 1,000; the 11-hour window 83 or 42; a 3× busy hour 113 or 57 (our arithmetic).',
        'What is sustained is the lowest of three: Relay’s rate, the binds’ TPS ÷ parts per message, and each bind’s window ÷ round trip.'],
      refs: ['documentation/throughput-study/hundred-crore.md', 'internal/connector/smpp.go::SMPPRouter.Submit'] },

    { title: 'RCS: one campaign, ten campaigns', short: 'RCS sends', tag: 'Case',
      show: ['campaigns', 'relay', 'rcssend', 'iq', 'jrbm', 'vrbm', 'phones'],
      focus: ['campaigns', 'rcssend', 'iq', 'jrbm', 'vrbm'], hot: ['rcssend'],
      stats: { need: '11,574/s', can: '4,811 · 7,129/s', verdict: { v: 'paced by account', tone: 'bad' } },
      flows: [
        { path: ['campaigns', 'relay', 'rcssend', 'iq', 'phones'], kind: 'msg', n: 3 },
        { path: ['rcssend', 'jrbm', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
        { path: ['rcssend', 'vrbm', 'phones'], kind: 'msg', n: 2, delay: 0.8 },
        { path: ['iq', 'rcssend'], kind: 'fail', n: 1, delay: 1.1, label: '429: retry' },
      ],
      pills: [
        { at: 'rcssend', text: 'Airtel 40/s, Jio 200/s', icon: 'gauge' },
        { at: 'campaigns', text: 'one: 4,811/s', icon: 'send' },
        { at: 'relay', text: 'ten: 7,129/s', icon: 'bolt' },
      ],
      changed: [
        { sign: '~', text: 'A rate limiter per account, at its TPS' },
        { sign: '~', text: 'One campaign 4,811/s, ten 7,129/s' },
        { sign: '~', text: 'A 429 is retried, not refunded' },
      ],
      body: ['RCS is one HTTPS request per message. Each carrier account now has a rate limiter at its contracted TPS (defaults: Airtel 40, Jio 200, others unpaced) and a cap on requests in flight, shared by all campaigns: TPS × round trip × 1.5, between 4 and 2,048, or 512 unpaced.',
        'On a Hostinger-sized twin (2 vCPU, Kafka on, build <code>e2f1784</code>, fake carrier at 50 ms, unpaced), one campaign sent 4,811 a second and ten 7,129 (measured). Paced on <code>b597a22</code>, an account capped at 300 TPS held 299 a second; at 40, 39. The account’s TPS, not Relay, sets the send pace.',
        'A 429 (too many requests) is now retried, not refunded: 250 ms doubling to 30 s, or the carrier’s Retry-After up to 5 minutes; inline for 5 s, then a queue of up to 200,000 messages until 6 hours after creation or the TTL. Only then is it refunded.'],
      refs: ['documentation/throughput-study/architecture-and-tests.md', 'documentation/rcs-real-capacity/REPORT.md', 'internal/connector/rcs_limiter.go::DefaultRCSRate', 'internal/connector/rcs_slots.go::inFlightFor', 'internal/connector/rcs_account.go', 'db/migrations/00104_rcs_connection_rate.sql'] },

    { title: 'The webhook ceiling, and nginx at the door', short: 'Webhooks', tag: 'Case',
      show: ['relay', 'rcssend', 'iq', 'jrbm', 'vrbm', 'phones', 'nginx'],
      focus: ['relay', 'nginx', 'iq', 'jrbm', 'vrbm'], hot: ['nginx'],
      stats: { need: '≈23,000 webhooks/s', can: { v: '4,792–5,828/s', tone: 'bad' }, verdict: { v: '≈3–5 servers', tone: 'bad' } },
      flows: [
        { path: ['iq', 'nginx', 'relay'], kind: 'dlr', n: 3 },
        { path: ['jrbm', 'nginx', 'relay'], kind: 'dlr', n: 3, delay: 0.3 },
        { path: ['vrbm', 'nginx', 'relay'], kind: 'dlr', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'relay', text: '2,396–4,676 settled/s', icon: 'database', warn: true },
        { at: 'nginx', text: '2,000/s per IP', icon: 'shield' },
        { at: [8.1, 4.5, 0], text: 'Jio: 38 IPs, ≤76,000/s', icon: 'globe' },
      ],
      changed: [
        { sign: '~', text: 'Webhooks: receipt log, then batches' },
        { sign: '+', text: '2,396–4,676 settled/s a 2-vCPU box' },
        { sign: '~', text: 'nginx: 2,000/s per address, no cap' },
      ],
      body: ['Delivery events return as webhooks, about 23,000 a second for 100 crore. Each is appended to the receipt log on disk, answered 200 once written (503 after 5 s, so the carrier retries), then settled in batches like SMS receipts. nginx allows 2,000 a second per address, no connection cap: Jio’s 38 IPs, ~76,000.',
        'On the Hostinger-sized twin (2 vCPU, 8 GB, Kafka on, build <code>e2f1784</code>), 1 crore RCS messages went through with 0 errors: 2,257 a second end to end, 2,396–3,034 settled per round, and 4,792–5,828 webhooks a second in the three rounds measured.',
        'A newer run on <code>b597a22</code> (inferred), not yet written up, reached 3,185 end to end and 3,353–4,676 settled per round, falling round by round. One server settles about 20–40 crore a day; 100 crore needs about 3–5 servers (11,574 ÷ 2,400–4,676, our arithmetic). Relay is the limit, not the door.'],
      refs: ['documentation/throughput-study/architecture-and-tests.md', 'documentation/rcs-real-capacity/REPORT.md', 'documentation/throughput-study/hundred-crore.md', 'internal/api/carrier_webhooks.go::Server.queueRCSDelivery', 'deploy/nginx/relay-api.conf'] },

    { title: 'RCS accounts: how many are needed, how many Relay holds', short: 'RCS accounts', tag: 'Case',
      show: ['relay', 'rcssend', 'iq', 'jrbm', 'vrbm', 'phones'],
      focus: ['rcssend', 'iq', 'jrbm', 'vrbm'], hot: ['iq'],
      stats: { need: '11,574/s', can: '40/s an Airtel id', verdict: { v: '290 ids or 58 Jio', tone: 'bad' } },
      flows: [
        { path: ['relay', 'rcssend', 'iq', 'phones'], kind: 'msg', n: 3 },
        { path: ['iq', 'rcssend'], kind: 'fail', n: 1, delay: 0.7, label: '429: retry' },
        { path: ['rcssend', 'jrbm', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
      ],
      pills: [
        { at: 'iq', text: '40/s an id: 290 ids', icon: 'gauge' },
        { at: [8.1, 4.5, 0], text: 'Jio ≥200/s: 58 accounts', icon: 'gauge' },
        { at: 'rcssend', text: 'many accounts a carrier', icon: 'layers' },
      ],
      changed: [
        { sign: '+', text: 'Airtel IQ: 290 ids at 40, 39–58 at 200–300' },
        { sign: '+', text: 'Jio: 58 accounts, or one raised' },
        { sign: '~', text: 'Several accounts a carrier; 429 retried' },
      ],
      body: ['Airtel IQ’s document allows 40 TPS per customer id by default; Airtel’s email quotes 200–300 a second, raisable further with Google’s approval. Over 24 hours 100 crore needs 290 ids at 40, or 39–58 at 300–200; over the 15-hour promotional window, 463, or 62–93 (our arithmetic).',
        'Which Airtel figure applies to our id is unconfirmed, and an Airtel agent belongs to one customer id: more Airtel speed means more agents or a higher grant. Jio allocates at least 200 TPS per account: 58 accounts for 24 hours, 93 for 15, or one raised. Vi publishes no value.',
        'Relay now holds several accounts per carrier, each paced at its TPS (in memory, per process); accounts sharing an agent split it by TPS, and a 429 is retried. Production uses this router. With <code>RCS_VENDOR</code> set, one gateway would send unpaced and refund 429s at once; production sets neither.'],
      refs: ['documentation/throughput-study/architecture-and-tests.md', 'documentation/throughput-study/hundred-crore.md', 'documentation/airtel/throughput.md', 'internal/connector/rcs_router.go::RCSRouter', 'db/migrations/00105_rcs_connections_per_carrier.sql', 'internal/connector/rcs_account.go', 'internal/connector/rcs_limiter.go', 'internal/api/rcs_connections.go::Server.ReloadRCSConnections', 'internal/platform/config/config.go::RCSVendor'] },

    { title: 'Google’s promotional caps, and transactional RCS', short: 'Google caps', tag: 'Case',
      show: ['rcssend', 'iq', 'jrbm', 'vrbm', 'phones'],
      focus: ['iq', 'jrbm', 'vrbm', 'phones'], hot: ['phones'],
      stats: { need: '2,800 crore / 28 days', can: '240 crore a HIGH agent', verdict: { v: '≥12 HIGH agents', tone: 'bad' } },
      flows: [
        { path: ['rcssend', 'iq', 'phones'], kind: 'msg', n: 2 },
        { path: ['rcssend', 'jrbm', 'phones'], kind: 'msg', n: 2, delay: 0.3 },
        { path: ['rcssend', 'vrbm', 'phones'], kind: 'msg', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'phones', text: 'LOW: 10 lakh users', icon: 'users' },
        { at: 'iq', text: 'HIGH: 30 crore users', icon: 'chart' },
        { at: 'vrbm', text: 'OTP: outside the caps', icon: 'lock' },
      ],
      changed: [
        { sign: '+', text: 'Caps per agent, per 28 days' },
        { sign: '+', text: '12 HIGH, 280 MEDIUM or 14,000 LOW' },
        { sign: '~', text: 'Transactional: TPS and webhooks only' },
      ],
      body: ['Every Indian RCS route runs on Google’s RBM platform, which caps promotional agents (the brand identity that sends) per 28 days. A new agent starts LOW: 10 lakh distinct users, 2 first messages each. MEDIUM: 2.5 crore users, 4 each. HIGH: 30 crore, 8 each. They may start only 7 am–10 pm.',
        'One LOW agent reaches about 20 lakh messages per 28 days. 100 crore promotional a day is 2,800 crore per 28 days: at least 12 HIGH agents at both caps, 280 MEDIUM or 14,000 LOW (our arithmetic).',
        'India allows no multi-use agents. Transactional agents, OTPs included, are outside these caps: only TPS, accounts and webhooks bound them.'],
      refs: ['documentation/throughput-study/hundred-crore.md'],
      sources: [
        { title: 'Google RBM: agent use cases (India traffic limits)', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/agent-use-cases', date: 'accessed 2026-12-20' },
      ] },

    { title: 'Can provide, are providing, can use, can sustain', short: 'Four answers', tag: 'Insight',
      show: ['campaigns', 'api', 'relay', 'binds', 'airtel', 'jio', 'vi', 'rcssend', 'iq', 'jrbm', 'vrbm', 'phones', 'nginx'],
      focus: ['relay', 'binds', 'rcssend', 'nginx', 'phones'], hot: ['relay'],
      stats: { need: '11,574/s (24 h)', can: 'SMS 22,280 · RCS ≤4,676', verdict: 'the lowest limit' },
      flows: [
        { path: ['campaigns', 'relay', 'binds', 'airtel', 'phones'], kind: 'msg', n: 3 },
        { path: ['api', 'relay', 'rcssend', 'jrbm', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
        { path: ['jrbm', 'nginx', 'relay'], kind: 'dlr', n: 2, delay: 1.2 },
      ],
      pills: [
        { at: 'binds', text: 'live binds: on server', icon: 'plug' },
        { at: 'phones', text: 'RCS: 3–5 servers needed', icon: 'alert', warn: true },
        { at: 'relay', text: 'disk: 56 GB free', icon: 'database', warn: true },
      ],
      changed: [
        { sign: '~', text: 'SMS 24 h fits Relay; one disk does not' },
        { sign: '~', text: 'SMS promotional just fits on 32 binds' },
        { sign: '~', text: 'RCS: ~20–40 crore a day per server' },
      ],
      body: ['<ul><li><b>Relay can provide</b> (measured, simulated, 2 vCPU): SMS 14,580 a second for one campaign, 22,196–22,280 for ten, ~26,000 on 32 binds; RCS 2,396–3,034 settled a second (<code>e2f1784</code>), up to 4,676 in a newer run.</li><li><b>Relay is providing</b>: the binds and RCS accounts the live database holds; one server, Kafka off, never load-tested.</li></ul>',
        '<ul><li><b>Operators can use</b>: Airtel SMS 500–600 TPS per connection, × binds if per bind, 500 in all if per account (unconfirmed); Airtel IQ 40 per id by default, 200–300 by email; Jio RCS ≥200 per account; Vi RCS and Jio, Vi, BSNL SMS unpublished.</li></ul>',
        '<ul><li><b>Can be sustained</b>: the lowest of Relay, binds × TPS ÷ parts, window ÷ round trip, accounts’ TPS and Google’s caps. RCS needs ~3–5 servers (not built).</li></ul> Any 100 crore a day writes 115–165 GB; the 99 GB disk has 56 GB free (our arithmetic).'],
      idea: 'No delivered-to-handset rate is measured yet. For SMS the operators’ binds set the pace; for RCS, the accounts’ TPS and the number of servers do.',
      refs: ['documentation/throughput-study/architecture-and-tests.md', 'documentation/throughput-study/hundred-crore.md', 'documentation/rcs-real-capacity/REPORT.md', 'documentation/airtel/throughput.md'] },

    { title: 'What Relay must build before 100 crore', short: 'To build', tag: 'Key idea',
      show: ['campaigns', 'api', 'relay', 'relay2', 'binds', 'airtel', 'jio', 'vi', 'rcssend', 'iq', 'jrbm', 'vrbm', 'phones', 'nginx'],
      focus: ['relay', 'relay2', 'binds', 'rcssend', 'nginx'], hot: ['relay2'],
      stats: { need: '34,722/s busy hour', can: '≤26,703/s today', verdict: '5 things to build' },
      flows: [
        { path: ['campaigns', 'relay2', 'binds', 'vi', 'phones'], kind: 'msg', n: 2 },
        { path: ['campaigns', 'relay', 'rcssend', 'iq', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
        { path: ['iq', 'nginx', 'relay'], kind: 'dlr', n: 2, delay: 1.2 },
      ],
      pills: [
        { at: 'relay2', text: 'the process split', icon: 'server' },
        { at: 'iq', text: 'RCS limiter: done', icon: 'check' },
        { at: 'campaigns', text: '115–165 GB a day > disk', icon: 'database', warn: true },
      ],
      changed: [
        { sign: '-', text: 'Done: RCS batches, limiter, accounts, nginx' },
        { sign: '~', text: 'Still: SMS windows, weighted binds, receipts' },
        { sign: '+', text: 'Process split, storage, a bulk send API' },
      ],
      body: ['Built and now in production: RCS webhooks settled in batches through the receipt log, a per-account RCS limiter with 429 retries, several RCS accounts per carrier, and nginx’s carrier-webhook limit raised to 2,000 a second per address.',
        '<ol><li>Set each SMS bind’s window to the operator’s allowance; choose binds weighted by TPS.</li><li>Handle receipts for each part of a long SMS. Intermediate receipts (ACCEPTD, ENROUTE) and Airtel’s <code>BILLING_CATEGORY_UPDATE</code> are handled.</li><li>The process split, so several servers share the work; Kafka is built but off.</li></ol>',
        '<ol start="4"><li>Storage beyond one 99 GB disk (56 GB free): 100 crore a day writes 115–165 GB (RCS 115–127 bytes a message, SMS ~165).</li><li>A bulk send endpoint for API customers.</li></ol> Until then, quote SMS by the binds Relay holds, and RCS by its accounts’ TPS and the measured 20–26 crore a day per server.'],
      idea: 'The first question for Airtel is still open: is 500 TPS per bind or per account?',
      refs: ['documentation/throughput-study/architecture-and-tests.md', 'documentation/throughput-study/hundred-crore.md', 'internal/api/carrier_webhooks.go::Server.queueRCSDelivery', 'internal/connector/rcs_router.go::RCSRouter', 'internal/connector/smpp_window.go', 'deploy/multinode/RUNBOOK.md', 'deploy/nginx/relay-api.conf'] },
  ],
});
