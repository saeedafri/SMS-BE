/* Chapter "Volume and scale": 100 crore messages a day, SMS or RCS, every scenario.
   Sits after "The throughput we provide" (0.2) in lessons/volume.js.

   Every number comes from documentation/throughput-study/hundred-crore.md (§0–§6 and §10),
   where each one is computed or sourced. Facts about Relay's behaviour also cite the code.
   Arithmetic no source publishes is labelled "our arithmetic"; measured runs were on a 2-vCPU
   copy of production against a simulated operator, never a delivered-to-handset rate.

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
    { text: 'Why RCS is bounded by webhooks, accounts and Google’s caps', at: 9 },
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
      stats: { need: '11,574/s (24 h)', can: { v: '10,736 · 18,694/s', tone: 'good' }, verdict: 'measured, simulated' },
      flows: [
        { path: ['campaigns', 'relay', 'binds', 'jio'], kind: 'msg', n: 5 },
        { path: ['api', 'relay'], kind: 'msg', n: 2, delay: 0.3 },
      ],
      pills: [
        { at: 'relay', text: 'ten campaigns: 18,694/s', icon: 'bolt' },
        { at: 'campaigns', text: 'one: 10,736/s', icon: 'send' },
        { at: 'binds', text: 'simulated operator', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'One campaign 10,736/s, ten 18,694/s' },
        { sign: '~', text: '2 vCPU, 8 GB, a simulated operator' },
        { sign: '-', text: 'Not a delivered-to-handset rate' },
      ],
      body: ['On a local copy of production limited to 2 vCPU and 8 GB, against a simulated operator (answers in 30 ms, 8 binds, window 100), the live code <code>d0828a9</code> carried 10,736 SMS a second for one campaign and 18,694 for ten. Single API sends were not clean at 6,000 a second.',
        'That is Relay’s own ceiling, not a delivered-to-handset rate: real operators set lower TPS. If routes kept up, one campaign would carry about 92.8 crore in 24 hours, ten campaigns 161 crore, or 74 crore inside the 11-hour promotional window (our arithmetic).',
        'One campaign used to stall near 3,400 a second, because a page of 500 went to one bind after another. Since <code>d0828a9</code> every bind gets its share at once.'],
      refs: ['documentation/throughput-study/hundred-crore.md', 'documentation/throughput-study/REPORT.md', 'internal/connector/smpp.go::SMPPRouter.Submit'] },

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
        { sign: '~', text: 'Window 10 at 100 ms: 100/s, 116 days' },
      ],
      body: ['A bind is one SMPP session to an operator’s message centre (SMSC). Take Airtel’s low figure, 500 TPS. One bind sends 500 a second, so 100 crore takes 20 lakh seconds, about 23 days. A bind moves 4.3 crore in 24 hours, 2.0 crore in the 11-hour window (our arithmetic).',
        'The window can cap it lower. It is how many messages may await the operator’s answer at once; Relay’s default is 10. If Airtel answers in 100 ms, a bind sends 10 ÷ 0.1 = 100 a second, and 100 crore takes about 116 days.'],
      idea: 'One bind is never the answer: the window, not the TPS, is often its real cap.',
      refs: ['documentation/throughput-study/hundred-crore.md', 'documentation/airtel/throughput.md', 'internal/connector/smpp.go::tokenInterval', 'db/migrations/00039_operator_connections.sql::window_size'] },

    { title: 'One campaign or ten', short: 'Campaigns', tag: 'Case',
      show: ['campaigns', 'relay', 'binds', 'airtel', 'jio', 'vi', 'phones', 'day'],
      focus: ['campaigns', 'relay', 'binds', 'day'], hot: ['campaigns'],
      stats: { need: '11,574/s', can: '10,736 · 18,694/s', verdict: { v: 'ten fit in 14.9 h', tone: 'good' } },
      flows: [
        { path: ['campaigns', 'relay', 'binds', 'airtel', 'phones'], kind: 'msg', n: 3 },
        { path: ['relay', 'binds', 'jio', 'phones'], kind: 'msg', n: 2, delay: 0.3 },
        { path: ['relay', 'binds', 'vi', 'phones'], kind: 'msg', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'campaigns', text: 'one: 25.9 h', icon: 'clock', warn: true },
        { at: 'relay', text: 'ten: 14.9 h', icon: 'bolt' },
        { at: 'binds', text: '22 or 38 binds at 500', icon: 'plug' },
      ],
      changed: [
        { sign: '+', text: 'One campaign: 25.9 h, needs 22 binds' },
        { sign: '+', text: 'Ten campaigns: 14.9 h, needs 38 binds' },
        { sign: '~', text: 'Up to 32 campaigns at once' },
      ],
      body: ['One campaign runs at the lower of Relay’s 10,736 a second and its binds × 500, if Airtel’s TPS is per bind. At 10,736, 100 crore takes 93,145 seconds, about 25.9 hours: just over a day, and only with at least 22 binds at 500 (our arithmetic).',
        'Ten campaigns at 18,694 a second finish in about 14.9 hours, inside a day, with at least 38 binds at 500. That fits transactional traffic spread over 24 hours. A campaign keeps 2 pages of 500 with the operator at once; up to 32 campaigns run at once (<code>CAMPAIGN_CONCURRENCY</code>).'],
      refs: ['documentation/throughput-study/hundred-crore.md', 'internal/sending/campaign.go::pagesInFlight=2', 'internal/platform/config/config.go::CampaignConcurrency', 'internal/connector/smpp.go::SMPPRouter.Submit'] },

    { title: 'All promotional, or a busy hour: one server is not enough', short: 'Promo peak', tag: 'Case',
      show: ['campaigns', 'relay', 'relay2', 'binds', 'airtel', 'jio', 'vi', 'phones', 'promo'],
      focus: ['campaigns', 'relay', 'promo'], hot: ['relay'],
      stats: { need: { v: '25,253/s', tone: 'bad' }, can: '18,694/s', verdict: { v: '≈74 crore fits', tone: 'bad' } },
      flows: [
        { path: ['campaigns', 'relay', 'binds', 'jio', 'phones'], kind: 'msg', n: 4 },
        { path: ['campaigns', 'relay2'], kind: 'fail', n: 1, delay: 0.6, label: 'not built' },
      ],
      pills: [
        { at: 'relay', text: '18,694 < 25,253', icon: 'gauge', warn: true },
        { at: 'relay2', text: 'multi-node: not built', icon: 'ban', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Promo SMS 11 h: 25,253/s needed' },
        { sign: '+', text: 'Busy hour 3×: 34,722/s, two servers' },
        { sign: '-', text: 'No second server; bigger one unmeasured' },
      ],
      body: ['If all 100 crore are promotional SMS, they must fit 10:00–21:00: 25,253 a second. One server measured 18,694, so about 74 crore fits and the rest does not. A busy hour at 3× needs 34,722 a second, about two servers’ worth (our arithmetic).',
        'Relay runs as one process on one server today. A second server sharing the work (multi-node) is not built, and how much a bigger server gains from more cores has not been measured. The ghosted second server is what this case needs.'],
      idea: 'Transactional 100 crore fits one server on paper; promotional 100 crore does not.',
      refs: ['documentation/throughput-study/hundred-crore.md', 'documentation/throughput-study/REPORT.md'] },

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
        { at: 'relay', text: '6,000/s API: not clean', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Each tenant: 25,000/s by default' },
        { sign: '~', text: 'All its keys share it; campaigns not counted' },
        { sign: '-', text: 'No per-tenant share of a bind' },
      ],
      body: ['A customer account is a tenant. Each tenant may send 25,000 a second per environment by default (<code>SEND_RATE_PER_SECOND</code>), shared by its API keys, counted in Redis; campaign messages are not counted. Single API sends were not clean at 6,000 a second on 2 vCPU, so Relay’s ceiling comes first.',
        'All tenants share the same binds, dealt in turn. No tenant has a reserved share of a bind, so every tenant’s messages queue for the same operator TPS. Up to 32 campaigns run at once, whoever owns them.'],
      refs: ['documentation/throughput-study/hundred-crore.md', 'internal/api/send_ratelimit.go::Server.allowSend', 'internal/platform/config/config.go::CampaignConcurrency'] },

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
      stats: { need: '11,574/s', can: { v: '308 · 2,976/s', tone: 'bad' }, verdict: { v: 'one: ≈38 days', tone: 'bad' } },
      flows: [
        { path: ['campaigns', 'relay', 'rcssend', 'iq', 'phones'], kind: 'msg', n: 3 },
        { path: ['rcssend', 'jrbm', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
        { path: ['rcssend', 'vrbm', 'phones'], kind: 'msg', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'rcssend', text: '16 requests in flight', icon: 'layers' },
        { at: 'campaigns', text: 'one: 308/s', icon: 'send' },
        { at: 'relay', text: 'ten: 2,976/s', icon: 'bolt' },
      ],
      changed: [
        { sign: '+', text: 'One HTTPS request per message' },
        { sign: '+', text: 'One campaign 308/s, ten 2,976/s' },
        { sign: '~', text: 'Measured with a fake carrier at 50 ms' },
      ],
      body: ['RCS is one HTTPS request per message. A campaign keeps 2 pages in flight, each sent by 8 workers: 16 requests at once. Against a fake carrier answering in 50 ms, that measured 308 a second; at 100 ms it would be about 160. At 308 a second, 100 crore takes about 38 days.',
        'Ten campaigns measured 2,976 a second, about 25.7 crore sends a day (our arithmetic). Both were measured on the unmerged <code>feat/rcs-scale</code> branch (same constants as live) on a 2-vCPU copy. Relay does not slow down for a carrier: above an account’s TPS the carrier answers 429, and Relay refunds those messages, never retrying.'],
      refs: ['documentation/throughput-study/hundred-crore.md', 'documentation/rcs-scale-2026-12-20/rcs-baseline.md', 'internal/connector/connector.go::submitEach', 'internal/sending/campaign.go::pagesInFlight=2'] },

    { title: 'The webhook ceiling, and nginx at the door', short: 'Webhooks', tag: 'Case',
      show: ['relay', 'rcssend', 'iq', 'jrbm', 'vrbm', 'phones', 'nginx'],
      focus: ['relay', 'nginx', 'iq', 'jrbm', 'vrbm'], hot: ['nginx'],
      stats: { need: '≈23,000 webhooks/s', can: { v: '30–50/s', tone: 'bad' }, verdict: { v: '≤13–21 lakh a day', tone: 'bad' } },
      flows: [
        { path: ['iq', 'nginx', 'relay'], kind: 'dlr', n: 3 },
        { path: ['jrbm', 'nginx', 'relay'], kind: 'dlr', n: 3, delay: 0.3 },
        { path: ['vrbm', 'nginx'], kind: 'fail', n: 1, delay: 0.9, label: '429' },
      ],
      pills: [
        { at: 'relay', text: '30–50 webhooks/s', icon: 'database', warn: true },
        { at: 'nginx', text: '30/s per source IP', icon: 'shield' },
        { at: [8.1, 4.5, 0], text: 'Jio: 38 IPs, ≤1,140/s', icon: 'globe' },
      ],
      changed: [
        { sign: '+', text: 'Webhooks: 30–50/s for the platform' },
        { sign: '+', text: 'nginx: 30/s and 100 connections per IP' },
        { sign: '-', text: 'Two lookups in a row, one settler' },
      ],
      body: ['Delivery events come back as webhooks. One settler handles them, two ClickHouse lookups each, one after another: the message by the carrier’s id, then its state. The platform settles only about 30–50 a second, falling as the table grows; the median wait is 11 seconds. 100 crore needs about 23,000.',
        'So Relay fully settles at most about 13–21 lakh RCS messages a day (30–50 × 86,400 ÷ 2), falling as the table grows. Ten campaigns send 25.7 crore a day, but only 26–43 lakh webhooks get settled (our arithmetic; measured on <code>feat/rcs-scale</code>, fake carrier at 50 ms).',
        'nginx, the public door, lets each source IP without an API key make 30 requests a second (burst 60) and hold 100 open connections. Jio’s 38 IPs allow at most about 1,140 a second; with webhooks held ~11 s today, 100 connections allow only ~9 a second per IP.'],
      refs: ['documentation/throughput-study/hundred-crore.md', 'documentation/rcs-scale-2026-12-20/rcs-baseline.md', 'internal/store/messages.go::FindMessageByCarrierRef', 'internal/store/messages.go::LoadMessageState', 'db/clickhouse/003_carrier_ref_index.sql', 'deploy/nginx/relay-api.conf'] },

    { title: 'RCS accounts: how many are needed, how many Relay holds', short: 'RCS accounts', tag: 'Case',
      show: ['relay', 'rcssend', 'iq', 'jrbm', 'vrbm', 'phones'],
      focus: ['rcssend', 'iq', 'jrbm', 'vrbm'], hot: ['iq'],
      stats: { need: '11,574/s', can: '40/s an Airtel id', verdict: { v: '290 ids or 58 Jio', tone: 'bad' } },
      flows: [
        { path: ['relay', 'rcssend', 'iq', 'phones'], kind: 'msg', n: 3 },
        { path: ['iq', 'rcssend'], kind: 'fail', n: 1, delay: 0.7, label: '429' },
        { path: ['rcssend', 'jrbm', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
      ],
      pills: [
        { at: 'iq', text: '40/s an id: 290 ids', icon: 'gauge' },
        { at: [8.1, 4.5, 0], text: 'Jio ≥200/s: 58 accounts', icon: 'gauge' },
        { at: 'rcssend', text: 'one account a carrier', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Airtel IQ: 290 ids at 40, 39–58 at 200–300' },
        { sign: '+', text: 'Jio: 58 accounts, or one raised' },
        { sign: '-', text: 'One account per carrier; 429 not retried' },
      ],
      body: ['Airtel IQ’s document allows 40 TPS per customer id by default; Airtel’s email quotes 200–300 a second, raisable further with Google’s approval. Over 24 hours 100 crore needs 290 ids at 40, or 39–58 at 300–200; over the 15-hour promotional window, 463, or 62–93 (our arithmetic).',
        'Which Airtel figure applies to our id is unconfirmed. Jio allocates at least 200 TPS per account: 58 accounts for 24 hours, 93 for 15, or one raised account. Vi limits each account but publishes no value.',
        'Relay holds one active account per carrier per environment. It has no RCS rate limiter, and a 429 (too many requests) is refunded, never retried.'],
      refs: ['documentation/throughput-study/hundred-crore.md', 'documentation/airtel/throughput.md', 'internal/api/rcs_connections.go::Server.ReloadRCSConnections'] },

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
      stats: { need: '11,574/s (24 h)', can: 'SMS 18,694 · RCS 30–50', verdict: 'the lowest limit' },
      flows: [
        { path: ['campaigns', 'relay', 'binds', 'airtel', 'phones'], kind: 'msg', n: 3 },
        { path: ['api', 'relay', 'rcssend', 'jrbm', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
        { path: ['jrbm', 'nginx', 'relay'], kind: 'dlr', n: 2, delay: 1.2 },
      ],
      pills: [
        { at: 'binds', text: 'live binds: on server', icon: 'plug' },
        { at: 'phones', text: 'RCS: ≤13–21 lakh a day', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '~', text: 'SMS 24 h fits, on four conditions' },
        { sign: '-', text: 'SMS promotional does not fit one server' },
        { sign: '-', text: 'RCS bound by webhooks today' },
      ],
      body: ['<ul><li><b>Relay can provide</b>: SMS 10,736 a second for one campaign, 18,694 for ten; RCS about 3,000 sends a second but only 30–50 settled webhooks (on <code>feat/rcs-scale</code>, fake carrier).</li><li><b>Relay is providing</b>: whatever binds the live database holds, not recorded in the repo; one RCS account per carrier.</li></ul>',
        '<ul><li><b>Operators can use</b>: Airtel SMS 500–600 TPS per connection, × binds if per bind, 500 in all if per account (unconfirmed); Airtel IQ 40 per id by default, 200–300 by email; Jio RCS ≥200 per account; Vi RCS and Jio, Vi, BSNL SMS unpublished.</li></ul>',
        '<ul><li><b>Can be sustained</b>: SMS, the lowest of Relay, binds × TPS ÷ parts and window ÷ round trip; RCS, at most 13–21 lakh a day, and falling.</li></ul> 100 crore SMS a day fits one server only if 24–31 binds at 500 exist, TPS is per bind, windows ≥ 500 × round trip, and 2+ campaigns run.'],
      idea: 'No delivered-to-handset rate is measured yet. For SMS the operators’ binds set the pace; for RCS, Relay’s own webhook path does.',
      refs: ['documentation/throughput-study/hundred-crore.md', 'documentation/rcs-scale-2026-12-20/rcs-baseline.md', 'documentation/airtel/throughput.md'] },

    { title: 'What Relay must build before 100 crore', short: 'To build', tag: 'Key idea',
      show: ['campaigns', 'api', 'relay', 'relay2', 'binds', 'airtel', 'jio', 'vi', 'rcssend', 'iq', 'jrbm', 'vrbm', 'phones', 'nginx'],
      focus: ['relay', 'relay2', 'binds', 'rcssend', 'nginx'], hot: ['relay2'],
      stats: { need: '34,722/s busy hour', can: '18,694/s today', verdict: '8 things to build' },
      flows: [
        { path: ['campaigns', 'relay2', 'binds', 'vi', 'phones'], kind: 'msg', n: 2 },
        { path: ['campaigns', 'relay', 'rcssend', 'iq', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
        { path: ['iq', 'nginx', 'relay'], kind: 'dlr', n: 2, delay: 1.2 },
      ],
      pills: [
        { at: 'relay2', text: 'a second server', icon: 'server' },
        { at: 'nginx', text: 'nginx: raise limit', icon: 'shield' },
        { at: 'iq', text: 'limiter, many accounts', icon: 'gauge' },
      ],
      changed: [
        { sign: '+', text: 'RCS: batched webhooks, limiter, accounts' },
        { sign: '+', text: 'SMS: windows set, weighted binds' },
        { sign: '+', text: 'A second server, a bulk send API' },
      ],
      body: ['<ol><li>Settle RCS webhooks by carrier ref through <code>message_refs</code>, in batches.</li><li>A per-account RCS rate limiter, with retry and backoff on 429 and 503.</li><li>Several RCS accounts per carrier, and a router across them.</li><li>nginx: exempt or raise the carrier-webhook limit.</li></ol>',
        '<ol start="5"><li>Set each SMS bind’s window to the operator’s allowance, and build a TPS-weighted bind choice.</li><li>Intermediate receipts (ACCEPTD, ENROUTE) and per-part receipts handled.</li><li>A second server (multi-node), or a measured bigger one, for promotional peaks.</li><li>A bulk send endpoint for API customers.</li></ol>',
        'Until then, quote SMS by the binds Relay holds, and RCS by what its webhooks can settle.'],
      idea: 'The first question for Airtel is still open: is 500 TPS per bind or per account?',
      refs: ['documentation/throughput-study/hundred-crore.md', 'internal/store/messages.go::FindMessageByCarrierRef', 'internal/api/rcs_connections.go::Server.ReloadRCSConnections', 'deploy/nginx/relay-api.conf'] },
  ],
});
