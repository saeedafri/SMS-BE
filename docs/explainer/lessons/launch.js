/* ---------------------------------------------------------------- The 1 January launch

   Written 21 Dec 2026 against 8c2d2af, from documentation/airtel/ (airtel-rcs-guide-from-zero.md,
   rcs-10-crore-explained.md, throughput.md and Airtel's RCS API document in documentation/airtel/source/),
   a read-only look at production's rcs_connections, rcs agents, templates and server_log on 21 Dec, the
   capacity runs in documentation/rcs-real-capacity/, and the A/B run in runs-ab-2026-12-21/.

   lane      40/s at gx 6.9, between the ClickHouse wire and the bot
   back      Customers [-0.5,1] → control-api [3.5,1] → Airtel IQ [8.5,1] → Google [12.5,1]
   above     nginx [6,-1.5]: Airtel's webhooks come back this way (dashed)
   middle    operator-admin [-0.5,5.5] → Postgres [3.5,5.5]   bot [8.5,5.5]   handsets [12.5,5.5]
   front     ClickHouse [3.5,9.5]   templates [8.5,9.5]
*/
RELAY.lesson({
  id: 'launch-airtel', chapter: 'launch', order: 1,
  title: '10 crore Airtel RCS on 1 January, step by step',
  minutes: 18, level: 'Beginner',
  summary: 'Everything that must be true for Relay to send 10 crore RCS messages through Airtel on 1 January: the words, what Airtel and Google make, what we make, how a message travels and is paid for, the arithmetic of speed, and what is still missing on 21 December.',
  learn: [
    { text: 'The words: RCS and SMS, bot, template, TPS and TRX', at: 1 },
    { text: 'What Airtel and Google create, and what we create', at: 2 },
    { text: 'Promotional and transactional, and why they are separate', at: 4 },
    { text: 'Why the webhook decides whether we are paid', at: 7 },
    { text: 'The speed limit, the 429, and what Relay does about it', at: 9 },
    { text: 'Whether 10 crore fits, and the launch checklist', at: 11 },
  ],
  stats: [
    { id: 'step', label: 'Step', icon: 'check' },
    { id: 'who', label: 'Who does it', icon: 'users' },
    { id: 'today', label: 'On 21 Dec', icon: 'clock' },
  ],

  scene: {
    label: 'Relay, Airtel IQ and Google, from bot to handset',
    nodes: [
      { id: 'cust', kind: 'crowd', at: [-0.5, 1], tone: 'mint', count: 9, label: 'Customers', sub: 'campaigns' },
      { id: 'relay', kind: 'block', at: [3.5, 1], tone: 'blue', icon: 'cpu', label: 'control-api', sub: 'Relay', size: 2, height: 1.2 },
      { id: 'nginx', kind: 'block', at: [6, -1.5], tone: 'sand', icon: 'shield', label: 'nginx', size: 1.4, height: 0.8 },
      { id: 'iq', kind: 'block', at: [8.5, 1], tone: 'orange', icon: 'send', label: 'Airtel IQ', sub: 'RCS API', size: 1.8, height: 1 },
      { id: 'google', kind: 'block', at: [12.5, 1], tone: 'slate', icon: 'globe', label: 'Google', sub: 'RBM', size: 1.6, height: 0.9 },
      { id: 'phones', kind: 'crowd', at: [12.5, 5.5], tone: 'mint', count: 10, label: 'Handsets', sub: 'Messages app' },
      { id: 'bot', kind: 'block', at: [8.5, 5.5], tone: 'orange', icon: 'shield', label: 'Bot (agent)', sub: 'one use case', size: 1.6, height: 0.9 },
      { id: 'tpl', kind: 'block', at: [8.5, 9.5], tone: 'orange', icon: 'layers', label: 'Templates', sub: 'approved IDs', size: 1.6, height: 0.9 },
      { id: 'pg', kind: 'db', at: [3.5, 5.5], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'money, bots' },
      { id: 'ch', kind: 'db', at: [3.5, 9.5], tone: 'orange', icon: 'layers', label: 'ClickHouse', sub: 'messages' },
      { id: 'ops', kind: 'block', at: [-0.5, 5.5], tone: 'slate', icon: 'key', label: 'operator-\nadmin', sub: 'server CLI', size: 1.6, height: 0.9 },
    ],
    wires: [
      { id: 'w-cust-relay', from: 'cust', to: 'relay', via: [] },
      { id: 'w-relay-iq', from: 'relay', to: 'iq', via: [] },
      { id: 'w-iq-google', from: 'iq', to: 'google', via: [] },
      { id: 'w-google-phones', from: 'google', to: 'phones', via: [] },
      { id: 'w-iq-nginx', from: 'iq', to: 'nginx', via: [[8.5, -1.5]], dash: true },
      { id: 'w-nginx-relay', from: 'nginx', to: 'relay', via: [[3.5, -1.5]], dash: true },
      { id: 'w-relay-pg', from: 'relay', to: 'pg', via: [] },
      { id: 'w-relay-ch', from: 'relay', to: 'ch', via: [[5.7, 1], [5.7, 9.5]] },
      { id: 'w-iq-bot', from: 'iq', to: 'bot', via: [] },
      { id: 'w-bot-tpl', from: 'bot', to: 'tpl', via: [] },
      { id: 'w-ops-pg', from: 'ops', to: 'pg', via: [] },
    ],
    lanes: [
      { id: 'tps', from: [5.2, 3.2], to: [5.2, 4.6], label: '40/s' },
    ],
  },

  steps: [
    { title: 'The goal, in numbers', short: 'The goal', tag: 'Problem',
      show: ['cust', 'relay', 'iq', 'google', 'phones'],
      focus: ['cust', 'relay', 'iq', 'phones'], hot: ['relay'],
      stats: { step: 'the target', who: 'everyone', today: '10 days to go' },
      flows: [
        { path: ['cust', 'relay', 'iq', 'google', 'phones'], kind: 'msg', n: 4 },
      ],
      pills: [
        { at: 'relay', text: '10 crore = 10 crore calls', icon: 'send' },
        { at: 'phones', text: '1,157/s over 24 h', icon: 'gauge', small: true },
      ],
      changed: [
        { sign: '+', text: '10 crore = 100,000,000 messages' },
        { sign: '+', text: '24 h: 1,157/s; 7 AM–10 PM: 1,852/s' },
        { sign: '+', text: '10 AM–9 PM: 2,525/s' },
      ],
      body: ['On 1 January we want to send <strong>10 crore</strong> (100,000,000) RCS messages through Airtel, using Relay. Airtel has no bulk send: every message is its own HTTPS call to Airtel, so 10 crore messages are 10 crore calls.',
        'Spread over 24 hours that is <strong>1,157 a second</strong>. Inside Google’s 7 AM to 10 PM hours it is 1,852 a second, and inside a 10 AM to 9 PM promotional window 2,525 a second.',
        'Every step in this lesson exists to make those calls allowed, fast enough, and paid for.'],
      idea: 'Divide the messages by the seconds you are allowed to send in. That one number decides everything else on this page.',
      refs: ['internal/connector/rcs_airtel.go::AirtelRCS.Submit', 'documentation/airtel/airtel-rcs-guide-from-zero.md'] },

    { title: 'The words first: RCS, bot, template, TPS and TRX', short: 'The words', tag: 'Key idea',
      show: ['relay', 'iq', 'google', 'phones', 'bot', 'tpl', 'tps'],
      focus: ['bot', 'tpl', 'tps', 'phones'], hot: ['bot'],
      stats: { step: 'vocabulary', who: '–', today: '–' },
      flows: [
        { path: ['iq', 'bot', 'tpl'], kind: 'ok', n: 2 },
      ],
      pills: [
        { at: 'bot', text: 'bot = Google “agent”', icon: 'shield' },
        { at: 'tpl', text: 'pre-approved text', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'RCS: rich, branded, over data, in Messages' },
        { sign: '+', text: 'TPS: requests per second Airtel accepts' },
        { sign: '-', text: 'TRX is an SMS word: RCS has no binds' },
      ],
      body: ['<span class="term">RCS</span> is the rich message: logo, name, verified tick, pictures and buttons, delivered over mobile data inside Android’s Messages app. <span class="term">SMS</span> is plain text over the voice network, sent through <em>SMPP binds</em>.',
        'A <span class="term">bot</span> (Google says <em>agent</em>) is the brand’s verified sender on RCS. A <span class="term">template</span> is an approved message with blanks; each has an ID that every send names.',
        '<span class="term">TPS</span> is transactions per second: how many calls Airtel accepts each second. <span class="term">TRX</span> is an SMPP <em>transceiver</em> bind, one session that sends and receives receipts. It belongs to SMS only.'],
      idea: 'For RCS, “more capacity” means more TPS or more Airtel customer IDs, never more binds.',
      refs: ['internal/connector/smpp.go::SMPPConfig', 'internal/connector/rcs_limiter.go::DefaultRCSRate', 'documentation/airtel/airtel-rcs-guide-from-zero.md'] },

    { title: 'The account: customer ID, credentials and an allowed IP', short: 'Account', tag: 'How it works',
      show: ['relay', 'iq', 'ops', 'pg'],
      focus: ['relay', 'iq', 'ops'], hot: ['iq'],
      stats: { step: '0–2', who: 'Airtel, on contract', today: { v: 'done; rotate password', tone: 'bad' } },
      flows: [
        { path: ['ops', 'pg'], kind: 'ok', n: 1 },
        { path: ['relay', 'iq'], kind: 'msg', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'iq', text: 'customer ID + sub-account', icon: 'key' },
        { at: 'relay', text: 'Hostinger IP whitelisted', icon: 'shield', small: true },
        { at: 'ops', text: 'credentials sealed', icon: 'lock', small: true },
      ],
      changed: [
        { sign: '+', text: 'Airtel: customer ID, sub-account, login' },
        { sign: '+', text: 'Only whitelisted server IPs may call' },
        { sign: '~', text: 'The login leaked on 3 Nov: change it' },
      ],
      body: ['Before anything else, Airtel IQ gives us an account: a <span class="term">customer ID</span>, a sub-account named on every call, and an API username and password. Only server addresses we have given Airtel may call; our Hostinger server’s is on the list.',
        'An operator stores the account in Relay with <code>operator-admin rcs-connection add</code>; the secrets are sealed in Postgres. Production has one active Airtel connection.',
        'The password sat in a public file since 3 November. It must be changed, ideally to Airtel’s HMAC login, before launch.'],
      idea: 'Airtel counts its speed limit per customer ID. The account is the unit of capacity, not the server.',
      refs: ['cmd/operator-admin/rcs_connections.go::addRCSConnection', 'cmd/operator-admin/rcs_connections.go::sealRCSSecrets', 'documentation/airtel/airtel-rcs-guide-from-zero.md'] },

    { title: 'The bot: the first thing to create, and Airtel creates it for us', short: 'The bot', tag: 'How it works',
      show: ['relay', 'iq', 'google', 'bot', 'ops', 'pg'],
      focus: ['iq', 'google', 'bot', 'ops'], hot: ['bot'],
      stats: { step: '4–6: bot', who: 'us (form) → Airtel → Google', today: { v: '2 bots launched', tone: 'good' } },
      flows: [
        { path: ['bot', 'iq', 'google'], kind: 'msg', n: 1 },
        { path: ['google', 'iq', 'bot'], kind: 'ok', n: 1, delay: 0.9, label: 'verified' },
        { path: ['ops', 'pg'], kind: 'ok', n: 1, delay: 1.6 },
      ],
      pills: [
        { at: 'bot', text: 'ID: brand_xxxx_agent', icon: 'shield' },
        { at: 'google', text: 'verifies, then launches', icon: 'check', small: true },
        { at: 'ops', text: 'rcs-launch: agent ID', icon: 'key', small: true },
      ],
      changed: [
        { sign: '+', text: 'We fill Airtel’s Excel form (logo, PE ID…)' },
        { sign: '+', text: 'Airtel files it at Google: 2–3 working days' },
        { sign: '+', text: 'Relay records the agent ID per tenant' },
      ],
      body: ['After the account, the <strong>bot comes first</strong>: no template and no send exists without one. We do not create it through an API. We fill Airtel’s form (name, logo, colours, contacts, company papers and the DLT <span class="term">PE ID</span>); Airtel’s team files it with Google, which verifies the brand and launches the bot. It takes 2 to 3 working days.',
        'Our two are launched: transactional “Textify Digitals” and promotional “Textify Digitals Promotions”, each with an Airtel agent ID of the form <code>&lt;brand&gt;_&lt;random&gt;_agent</code>. <code>operator-admin rcs-launch</code> records each agent ID against the customer in Relay.'],
      idea: 'Airtel’s document lists agent-creation APIs but also says bots are made by hand today. Plan on the form: one per brand and use case.',
      refs: ['cmd/operator-admin/main.go::launchRCSAgent', 'cmd/operator-admin/rcs_connections.go::rcsLaunchCarriers', 'documentation/airtel/airtel-rcs-guide-from-zero.md'] },

    { title: 'Promotional and transactional: two bots, two sets of rules', short: 'Promo vs txn', tag: 'Key idea',
      show: ['relay', 'iq', 'google', 'phones', 'bot', 'tpl'],
      focus: ['bot', 'tpl', 'google', 'phones'], hot: ['google'],
      stats: { step: 'use case', who: 'set on the bot', today: 'one bot of each' },
      flows: [
        { path: ['iq', 'google', 'phones'], kind: 'msg', n: 2 },
        { path: ['iq', 'google'], kind: 'fail', n: 1, delay: 1, label: 'quota' },
      ],
      pills: [
        { at: 'google', text: 'new promo bot: Low', icon: 'gauge', warn: true },
        { at: 'phones', text: '10 lakh people / 28 days', icon: 'users', small: true },
      ],
      changed: [
        { sign: '+', text: 'Transactional: about something the user did' },
        { sign: '+', text: 'Promotional: offers, only in allowed hours' },
        { sign: '~', text: 'Bot and template must share a use case' },
      ],
      body: ['In TRAI’s DLT terms, <span class="term">transactional</span> messages are about something the customer did (an order, a bill, a registration); <span class="term">promotional</span> ones sell, may only go out in daytime hours and never to people on the do-not-disturb list. RCS keeps the same split: each bot has one use case, and Airtel refuses a promotional template under a transactional bot.',
        'Google also limits promotional bots by reputation. A new one starts <em>Low</em>: about 10 lakh people per 28 days, roughly 71,000 messages a day. Outside the window Relay refuses a send-now campaign whose template is DLT-promotional and holds a scheduled one until the window opens. The rule keys on the template’s DLT category, so set it on promotional RCS templates.'],
      idea: '10 crore promotional messages in one day cannot come from one new bot. They need many bots with good reputation, or mostly transactional traffic.',
      refs: ['internal/api/server.go::outsidePromotionalWindow', 'internal/sending/service.go::Service.outsidePromotionalWindow', 'internal/api/campaigns.go::Server.CreateCampaign', 'documentation/airtel/rcs-10-crore-explained.md'] },

    { title: 'Templates: made from Relay, approved by Airtel', short: 'Templates', tag: 'How it works',
      show: ['cust', 'relay', 'iq', 'bot', 'tpl', 'pg'],
      focus: ['relay', 'iq', 'tpl'], hot: ['tpl'],
      stats: { step: '7: templates', who: 'us in Relay → Airtel', today: { v: '2 approved, 1 pending', tone: 'bad' } },
      flows: [
        { path: ['relay', 'iq', 'bot', 'tpl'], kind: 'msg', n: 1 },
        { path: ['tpl', 'bot', 'iq'], kind: 'ok', n: 1, delay: 1, label: 'template ID' },
        { path: ['relay', 'pg'], kind: 'ok', n: 1, delay: 1.8 },
      ],
      pills: [
        { at: 'tpl', text: 'review: up to 24 h', icon: 'clock' },
        { at: 'relay', text: 'variables ≤ 30 chars', icon: 'filter', small: true },
      ],
      changed: [
        { sign: '+', text: 'Relay calls Airtel to create the template' },
        { sign: '+', text: 'Airtel returns its template ID at once' },
        { sign: '~', text: 'Approval arrives only by webhook today' },
      ],
      body: ['After the bot comes the <strong>template</strong>. A customer creates it in Relay, then registers it with the carrier: Relay files it under the bot through Airtel’s API and stores Airtel’s <span class="term">template ID</span> beside its own. Airtel’s team reviews it within about 24 hours.',
        'Ours: <code>Testing_RCS</code> (transactional) and <code>textify_sample_1</code> (promotional) are approved. <code>textify_registration_confirmation</code> has been pending since 20 December.',
        'Approval is announced by webhook. Relay has a status call to ask Airtel instead, but nothing calls it yet.'],
      idea: 'After the template: register the webhook, check one handset, send one test, confirm “delivered”, then raise the speed.',
      refs: ['internal/api/rcs_template_registration.go::Server.RegisterTemplateWithCarrier', 'internal/connector/rcs_airtel.go::AirtelRCS.RegisterTemplate', 'internal/connector/rcs_airtel.go::AirtelRCS.TemplateStatus'] },

    { title: 'Relay’s own setup: connection, speed and wallet', short: 'Relay setup', tag: 'How it works',
      show: ['cust', 'relay', 'iq', 'pg', 'ops', 'tps'],
      focus: ['ops', 'pg', 'relay', 'tps'], hot: ['ops'],
      stats: { step: 'in Relay', who: 'operator', today: { v: 'max_tps unset: 40', tone: 'bad' } },
      flows: [
        { path: ['ops', 'pg'], kind: 'ok', n: 2 },
        { path: ['pg', 'relay'], kind: 'ok', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'ops', text: 'rcs-connection rate', icon: 'gauge' },
        { at: 'pg', text: 'wallet credit', icon: 'wallet', small: true },
      ],
      changed: [
        { sign: '+', text: 'Connection: rate = Airtel’s written TPS' },
        { sign: '+', text: 'Tenant: bots launched, wallet credited' },
        { sign: '~', text: 'Limit the connection to the real agents' },
      ],
      body: ['Relay paces each Airtel connection to its <code>max_tps</code>. Production’s is unset, so it uses Airtel’s documented default, <strong>40 a second</strong>. When Airtel confirms a higher figure in writing, an operator sets it with <code>operator-admin rcs-connection rate</code>.',
        'The customer needs its bots launched to it and money in its wallet: Relay holds the price of every message before sending.',
        'Production’s connection also serves two demo agents with made-up IDs; limiting it to the two real agents keeps stray traffic off.'],
      refs: ['cmd/operator-admin/rcs_connections.go::setRCSConnectionRate', 'cmd/operator-admin/rcs_connections.go::setRCSConnectionAgents', 'cmd/operator-admin/main.go::creditWallet', 'internal/connector/rcs_limiter.go::DefaultRCSRate'] },

    { title: 'The webhook: not registered, and why that blocks launch', short: 'Webhook', tag: 'Problem',
      show: ['relay', 'nginx', 'iq', 'google', 'phones', 'pg', 'ch'],
      focus: ['iq', 'nginx', 'relay'], hot: ['nginx'],
      stats: { step: '3: webhook', who: 'us → Airtel support (email)', today: { v: 'not registered', tone: 'bad' } },
      flows: [
        { path: ['phones', 'google', 'iq'], kind: 'dlr', n: 2 },
        { path: ['iq', 'nginx', 'relay'], kind: 'dlr', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'nginx', text: '0 Airtel calls since 12 Dec', icon: 'ban', warn: true },
        { at: 'iq', text: 'register by email', icon: 'inbox', small: true },
      ],
      changed: [
        { sign: '+', text: 'Route ready: /v1/carrier-webhooks/rcs/airtel/…' },
        { sign: '-', text: 'Airtel has never called it' },
        { sign: '~', text: 'Without it: no “delivered”, so no charge' },
      ],
      body: ['Airtel reports what happened (sent, delivered, read, failed, a reply, a template approved, the billing category) by calling our <span class="term">webhook</span>. Relay’s route and nginx are ready. Airtel has never called it: there is no API to register it, and Airtel’s document says to ask IQ service support by email. Nobody has yet.',
        'Without it Relay only knows “accepted”. A message is charged only on delivery, so every Airtel message would expire unpaid. Our two live test sends sit at “accepted” today.',
        'To fix: email Airtel the URL with its secret token (privately), the customer ID and both agent IDs; ask for all events, their IPs and retry policy; then send one test and see it reach “delivered”.'],
      idea: 'The webhook is the launch blocker that costs nothing but an email. Send it first.',
      refs: ['internal/api/carrier_webhooks.go::Server.mountCarrierWebhookRoutes', 'internal/api/carrier_webhooks.go::Server.receiveRCSWebhook', 'internal/connector/rcs_webhook.go::ParseAirtelWebhook'] },

    { title: 'One message through Relay, from campaign to “accepted”', short: 'Sending', tag: 'How it works',
      show: ['cust', 'relay', 'iq', 'google', 'phones', 'pg', 'ch', 'tps'],
      focus: ['cust', 'relay', 'pg', 'ch', 'iq'], hot: ['relay'],
      stats: { step: 'send', who: 'Relay', today: 'works (2 live sends)' },
      flows: [
        { path: ['cust', 'relay'], kind: 'msg', n: 2 },
        { path: ['relay', 'pg'], kind: 'money', n: 1, delay: 0.5, label: 'hold' },
        { path: ['relay', 'ch'], kind: 'ok', n: 1, delay: 0.8, label: 'queued' },
        { path: ['relay', 'iq'], kind: 'msg', n: 2, delay: 1.2 },
        { path: ['iq', 'relay'], kind: 'ok', n: 1, delay: 1.8, label: 'INITIATED' },
      ],
      pills: [
        { at: 'relay', text: 'pages of 500', icon: 'layers' },
        { at: 'iq', text: 'INITIATED = accepted', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'Campaign runs in pages, gate per recipient' },
        { sign: '+', text: 'Money held in Postgres, row in ClickHouse' },
        { sign: '+', text: 'One paced HTTPS call; “INITIATED” back' },
      ],
      body: ['A campaign runs in the background in pages of 500 recipients. For each, Relay checks the send gate (registration, template, opt-out, balance, hours), <strong>holds the price</strong> in the Postgres ledger and writes the message as <code>queued</code> to ClickHouse.',
        'Then it waits its turn on the connection’s pacer and calls Airtel once with the agent ID, template ID, number and variables. Airtel answers <code>INITIATED</code>: received, not delivered. Relay marks it accepted.'],
      idea: 'Accepted is not delivered. Our promotional test was accepted by Airtel and refused by Google a moment later.',
      refs: ['internal/sending/batch.go::batchSize=500', 'internal/domain/messaging/gate.go::Check', 'internal/connector/rcs_airtel.go::AirtelRCS.Submit'] },

    { title: 'Too fast: the 429, and what Relay does with it', short: '429s', tag: 'How it works',
      show: ['relay', 'iq', 'google', 'tps'],
      focus: ['relay', 'iq', 'tps'], hot: ['tps'],
      stats: { step: 'pacing', who: 'Relay', today: { v: 'paced at 40/s', tone: 'good' } },
      flows: [
        { path: ['relay', 'iq'], kind: 'msg', n: 3 },
        { path: ['iq', 'relay'], kind: 'fail', n: 1, delay: 0.7, label: '429' },
        { path: ['relay', 'iq'], kind: 'msg', n: 1, delay: 1.6, label: 'retry' },
      ],
      pills: [
        { at: 'relay', text: '250 ms → 30 s backoff', icon: 'clock' },
        { at: 'iq', text: 'Retry-After ≤ 5 min', icon: 'refresh', small: true },
      ],
      changed: [
        { sign: '+', text: 'eb8802b: each account paced to its TPS' },
        { sign: '+', text: '9a050bd: 429 retried, not refunded' },
        { sign: '+', text: '3825226: a burst of 429s is one slowdown' },
      ],
      body: ['Above its TPS Airtel answers <span class="term">429</span>, “too fast”: only the extra calls are refused. Relay sends at the connection’s rate, so it rarely sees one.',
        'When it does, it waits what Airtel asks (up to 5 minutes), or 250 ms doubling to 30 s, retries for 5 s inline, then queues the message for up to 6 hours. A burst of 429s from calls already in flight counts as one slowdown.',
        'Google’s 429, a bot out of reach quota, is different: retrying cannot help, so it is final.'],
      idea: 'Pacing makes speed a setting. Raising Airtel’s grant changes one number in Relay, not code.',
      refs: ['internal/connector/rcs_account.go::RCSRouter.sendWithRetry', 'internal/connector/rcs_account.go::rcsThrottleBackoff=250 * time.Millisecond', 'internal/connector/rcs_account.go::rcsThrottleBackoffMax=30 * time.Second', 'internal/connector/rcs_account.go::rcsRetryHorizon=6 * time.Hour', 'internal/connector/rcs_throttle.go::maxRetryAfter=5 * time.Minute'] },

    { title: 'Back from the phone: delivered keeps the money, the rest is refunded', short: 'Receipts', tag: 'How it works',
      show: ['relay', 'nginx', 'iq', 'google', 'phones', 'pg', 'ch'],
      focus: ['nginx', 'relay', 'pg', 'ch'], hot: ['pg'],
      stats: { step: 'settle', who: 'Relay', today: { v: 'waits on the webhook', tone: 'bad' } },
      flows: [
        { path: ['iq', 'nginx', 'relay'], kind: 'dlr', n: 2 },
        { path: ['relay', 'ch'], kind: 'ok', n: 1, delay: 0.8, label: 'delivered' },
        { path: ['relay', 'pg'], kind: 'money', n: 1, delay: 1.2, label: 'keep or refund' },
      ],
      pills: [
        { at: 'pg', text: 'charged only on delivery', icon: 'wallet' },
        { at: 'ch', text: 'new version per change', icon: 'layers', small: true },
      ],
      changed: [
        { sign: '+', text: 'Delivered: the held money is kept' },
        { sign: '+', text: 'Failed or blocked: refunded' },
        { sign: '~', text: 'No report in the window: expired, refunded' },
      ],
      body: ['Each webhook is parsed, matched to the message and settled: <strong>delivered</strong> keeps the money held at send, a failure refunds it, and the customer’s own webhook and live screen are told. ClickHouse gets a new version of the row; the ledger gets its row in Postgres.',
        'If no report arrives within the validity window, the reconciler marks the message expired and refunds it. That is what will happen to every Airtel message until the webhook is registered.'],
      refs: ['internal/api/carrier_webhooks.go::Server.applyRCSEvent', 'internal/sending/settler.go::Settler.Settle', 'internal/sending/reconciler.go::Service.Reconcile'] },

    { title: 'Does 10 crore fit? Airtel’s speed decides, not Relay’s', short: 'Does it fit?', tag: 'Case',
      show: ['cust', 'relay', 'iq', 'google', 'phones', 'tps'],
      focus: ['relay', 'iq', 'tps'], hot: ['iq'],
      stats: { step: 'arithmetic', who: '–', today: { v: '40/s: 29 days', tone: 'bad' } },
      flows: [
        { path: ['relay', 'iq', 'google', 'phones'], kind: 'msg', n: 3 },
      ],
      pills: [
        { at: 'relay', text: 'Relay: 2,000–3,900/s', icon: 'cpu' },
        { at: 'iq', text: 'Airtel: 40/s per ID', icon: 'gauge', warn: true },
      ],
      changed: [
        { sign: '+', text: '40/s, one ID: 694 h = 29 days' },
        { sign: '+', text: '300/s, one ID: 93 h = 3.9 days' },
        { sign: '+', text: '24 h needs 29 IDs at 40/s, or 4 at 300/s' },
      ],
      body: ['Time = 10 crore ÷ (TPS per customer ID × customer IDs). At Airtel’s default 40/s one ID needs <strong>29 days</strong> round the clock; by 1 January it would carry about 3.6 crore. At the 200–300/s Airtel mentioned by email, one ID needs 3.9 to 5.8 days.',
        'Relay itself is not the limit. On a test machine given the Hostinger server’s limits and production’s shape (2 cores, 8 GB, no Kafka; an OrbStack VM on a Mac) it settled <strong>3,064 to 3,927 campaign messages a second</strong>, and took <strong>2,000 to 2,400 a second through the API</strong> with both cores busy: 1.7 to 3.4× the 24-hour need (measured there; not yet on the server itself).',
        'So 10 crore in a day needs about 1,160 to 2,500 a second from Airtel, in writing: a higher grant, or several customer IDs.'],
      idea: 'More Relay servers would not help: two servers on one customer ID still share its 40 a second.',
      refs: ['internal/connector/rcs_limiter.go::DefaultRCSRate', 'documentation/rcs-real-capacity/RUN-2026-12-21.md', 'documentation/airtel/throughput.md'] },

    { title: 'The launch checklist, in order', short: 'Checklist', tag: 'Insight',
      show: ['cust', 'relay', 'nginx', 'iq', 'google', 'phones', 'bot', 'tpl', 'pg', 'ch', 'ops', 'tps'],
      focus: ['nginx', 'iq', 'tps', 'tpl'],
      stats: { step: 'before 1 Jan', who: 'us, Airtel, the user', today: '10 days' },
      flows: [
        { path: ['relay', 'iq', 'google', 'phones'], kind: 'msg', n: 2 },
        { path: ['iq', 'nginx', 'relay'], kind: 'dlr', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'nginx', text: '1. register webhook', icon: 'inbox', warn: true },
        { at: 'tpl', text: '2. TPS in writing', icon: 'gauge', warn: true },
        { at: 'ops', text: '3. rotate the login', icon: 'key', small: true },
      ],
      changed: [
        { sign: '+', text: 'Airtel: webhook, TPS grant, new login, template' },
        { sign: '+', text: 'Relay: set rate, test send, watch delivered' },
        { sign: '+', text: 'Then: more IDs or bots if the grant is short' },
      ],
      body: ['<strong>With Airtel (the user):</strong> 1, register the webhook; 2, get the TPS per customer ID in writing, and ask what one “connection” means; 3, change the leaked login, ideally to HMAC; 4, chase the pending template; 5, ask the promotional bot’s reputation and why the test was refused.',
        '<strong>In Relay (us):</strong> set the connection’s rate; send one test and watch it reach delivered; limit the connection to the real agents; poll template status; keep the billing category; check 30-character variables before sending; stop a campaign whose late validation errors jump (STOP replies already opt people out).',
        '<strong>If the grant is short:</strong> more customer IDs. Relay already spreads one bot’s sends across several accounts, weighted by each one’s TPS (tested tonight across 8); what Airtel must confirm is that one bot may send on each ID.'],
      idea: 'Every item that blocks launch is on Airtel’s side or an email away. Relay’s own ceiling is several times what Airtel allows today.',
      refs: ['documentation/airtel/airtel-rcs-guide-from-zero.md', 'documentation/airtel/questions-for-airtel.md', 'cmd/operator-admin/rcs_connections.go::setRCSConnectionRate', 'internal/connector/rcs_router.go::RCSRouter.weighted'] },

    { title: 'Go or no-go on 31 December, and what to watch on the day', short: 'Go / no-go', tag: 'Insight',
      show: ['cust', 'relay', 'nginx', 'iq', 'google', 'phones', 'pg', 'ch', 'ops', 'tps'],
      focus: ['relay', 'nginx', 'ch', 'ops'], hot: ['ops'],
      stats: { step: 'launch day', who: 'operator on duty', today: { v: '5 of 8 gates open', tone: 'bad' } },
      flows: [
        { path: ['cust', 'relay', 'iq', 'google', 'phones'], kind: 'msg', n: 2 },
        { path: ['iq', 'nginx', 'relay'], kind: 'dlr', n: 2, delay: 0.8 },
        { path: ['relay', 'ch'], kind: 'ok', n: 1, delay: 1.4 },
      ],
      pills: [
        { at: 'nginx', text: 'no webhook = no go', icon: 'ban', warn: true },
        { at: 'ops', text: 'pause, never delete', icon: 'clock', small: true },
        { at: 'ch', text: 'watch disk and memory', icon: 'disk', small: true },
      ],
      changed: [
        { sign: '+', text: 'Go: webhook proven, TPS set, backups off-box' },
        { sign: '+', text: 'Watch: delivered vs accepted, 429s, errors, disk' },
        { sign: '~', text: 'Rollback: pause the campaign; refunds are automatic' },
      ],
      body: ['<strong>Go only if all hold on 31 December:</strong> a test message reached <em>delivered</em> through the registered webhook; Airtel’s TPS is in writing and set on every connection; each template is approved under the right bot; the customer’s wallet covers the whole send; backups leave the server and one restore was tried; ClickHouse has memory headroom and its query log is off; free disk covers the day; no deploy is scheduled between 07:00 and 22:00.',
        'Today the webhook, the TPS grant and the off-box backup are not in place, and at 10 crore a day the disk would fill within about four days on today’s settings.',
        '<strong>On the day, watch:</strong> delivered against accepted (a gap means reports are not arriving), 429s per customer ID, late INTERNAL_ERROR reports (a bad template or variable), free disk and ClickHouse memory.',
        '<strong>If something is wrong:</strong> pause the campaign. Nothing is lost: unsent recipients wait, held money stays held, and anything that never gets a report is refunded at expiry. Resume when fixed.'],
      idea: 'Every brand sends under its own bot. Today only Textify’s two bots exist, so a client’s 10 crore needs that client’s bot first: 2 to 3 working days, plus template approval.',
      refs: ['internal/api/campaign_halt.go::Server.PauseCampaign', 'internal/api/campaign_halt.go::Server.ResumeCampaign', 'internal/sending/reconciler.go::Service.Reconcile', 'documentation/airtel/launch-readiness-2026-12-21.md'] },
  ],
});

/* ---------------------------------------------------------------- Which parts of the stack the launch needs

   From the code at 8c2d2af and the measurements in documentation/rcs-real-capacity/ (RUN-2026-12-21.md, REPORT.md,
   runs-10crore/, and the A/B of 21 Dec in runs-ab-2026-12-21/). Kafka and Redis verdicts follow what the code does
   when each is absent; ClickHouse's follows rawSendingService.

   back      Kafka [5,0.5] (dashed: off in production)     disk [9,1]
   middle    Customers [0.5,5] → control-api [5,5] → Airtel IQ [10,5]
   front     Postgres [1,9.5]   ClickHouse [5,9.5]   Redis [9,9.5]
*/
RELAY.lesson({
  id: 'launch-stack', chapter: 'launch', order: 2,
  title: 'Postgres, ClickHouse, Redis and Kafka: what the launch needs',
  minutes: 12, level: 'Intermediate',
  summary: 'What each data service does for a send, what happens without it, what it costs on the one 2-core server, and the verdict for 1 January: Postgres and ClickHouse are essential, Redis is cheap and worth keeping, Kafka stays off.',
  learn: [
    { text: 'The budget: one 2-core, 8 GB server shared with other services', at: 0 },
    { text: 'Why ClickHouse is in the stack, and why sending stops without it', at: 2 },
    { text: 'What replacing ClickHouse with Postgres would cost', at: 4 },
    { text: 'What Redis and Kafka do, and what each costs', at: 5 },
    { text: 'The A/B measurement and the verdict', at: 7 },
  ],
  stats: [
    { id: 'role', label: 'Does', icon: 'layers' },
    { id: 'without', label: 'Without it', icon: 'x' },
    { id: 'verdict', label: 'Verdict', icon: 'check' },
  ],

  scene: {
    label: 'The data services around control-api on the one server',
    nodes: [
      { id: 'cust', kind: 'crowd', at: [0.5, 5], tone: 'mint', count: 9, label: 'Customers', sub: 'campaigns, API' },
      { id: 'api', kind: 'block', at: [5, 5], tone: 'blue', icon: 'cpu', label: 'control-api', sub: 'one Go process', size: 2.2, height: 1.3 },
      { id: 'airtel', kind: 'block', at: [10, 5], tone: 'orange', icon: 'send', label: 'Airtel IQ', sub: 'RCS API', size: 1.6, height: 0.9 },
      { id: 'kafka', kind: 'block', at: [5, 0.5], tone: 'slate', icon: 'layers', label: 'Kafka', sub: 'off in prod', size: 1.6, height: 0.9 },
      { id: 'disk', kind: 'disk', at: [9, 1], tone: 'sand', icon: 'disk', label: 'Disk', sub: 'journals' },
      { id: 'pg', kind: 'db', at: [1, 9.5], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'money' },
      { id: 'ch', kind: 'db', at: [5, 9.5], tone: 'orange', icon: 'layers', label: 'ClickHouse', sub: 'messages' },
      { id: 'redis', kind: 'db', at: [9, 9.5], tone: 'rose', icon: 'gauge', label: 'Redis', sub: 'limits' },
    ],
    wires: [
      { id: 'w-cust-api', from: 'cust', to: 'api', via: [] },
      { id: 'w-api-airtel', from: 'api', to: 'airtel', via: [] },
      { id: 'w-api-kafka', from: 'api', to: 'kafka', via: [], dash: true },
      { id: 'w-api-ch', from: 'api', to: 'ch', via: [] },
      { id: 'w-api-pg', from: 'api', to: 'pg', via: [[3, 5], [3, 9.5]] },
      { id: 'w-api-redis', from: 'api', to: 'redis', via: [[7, 5], [7, 9.5]] },
      { id: 'w-api-disk', from: 'api', to: 'disk', via: [[7, 5], [7, 1]] },
    ],
    lanes: [],
  },

  steps: [
    { title: 'One server, four services, a small budget', short: 'The budget', tag: 'Problem',
      show: ['cust', 'api', 'airtel', 'kafka', 'disk', 'pg', 'ch', 'redis'],
      focus: ['api', 'pg', 'ch', 'redis'], hot: ['api'],
      stats: { role: 'all of Relay', without: '–', verdict: 'keep it lean' },
      flows: [
        { path: ['cust', 'api', 'airtel'], kind: 'msg', n: 3 },
      ],
      pills: [
        { at: 'api', text: '2 vCPU, 7.9 GB, shared', icon: 'server' },
        { at: 'kafka', text: 'not running', icon: 'ban', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'Production: API, Postgres, ClickHouse, Redis' },
        { sign: '+', text: 'About 4.8 GB of memory available' },
        { sign: '~', text: 'Other, non-Relay services share the box' },
      ],
      body: ['All of Relay runs on one Hostinger server: 2 virtual cores and 7.9 GB of memory, about 4.8 GB of it available, shared with services that are not Relay’s (checked on the server, 21 Dec 2026). Four Relay containers run there: the API, Postgres, ClickHouse and Redis. Kafka is built into the code but not deployed.',
        'Every service on the box takes memory and CPU from the others, so each must earn its place.'],
      idea: 'For a single server the question is not “is it useful?” but “does a send need it, and what does it cost?”',
      refs: ['deploy/docker-compose.yml', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'Postgres holds the money, so it is not optional', short: 'Postgres', tag: 'How it works',
      show: ['cust', 'api', 'pg', 'ch', 'redis'],
      focus: ['api', 'pg'], hot: ['pg'],
      stats: { role: 'money, tenants, bots', without: { v: 'nothing works', tone: 'bad' }, verdict: { v: 'essential', tone: 'good' } },
      flows: [
        { path: ['cust', 'api', 'pg'], kind: 'money', n: 2, label: 'hold' },
      ],
      pills: [
        { at: 'pg', text: 'ledger, append-only', icon: 'wallet' },
        { at: 'api', text: 'contacts: ~800 B each', icon: 'users', small: true },
      ],
      changed: [
        { sign: '+', text: 'Tenants, users, keys, bots, templates' },
        { sign: '+', text: 'Wallet ledger: every hold, charge, refund' },
        { sign: '~', text: '10 crore new contacts ≈ 80 GB: watch disk' },
      ],
      body: ['Postgres is the system of record: tenants, users, API keys, bots, templates, routes, campaigns and contacts, and the append-only wallet ledger where every message’s money is held, kept or refunded. Every tenant table is fenced by row-level security.',
        'The launch risk here is disk, not speed: a contact row is about 800 bytes, so uploading 10 crore new contacts would be about 80 GB (extrapolated from test contacts), more than the server’s free 56 GB (measured).'],
      idea: 'Reuse lists across campaigns, and check free disk before loading a 10-crore audience.',
      refs: ['internal/store/pool.go::WithTenant', 'documentation/rcs-real-capacity/RUN-2026-12-21.md'] },

    { title: 'ClickHouse holds every message, version by version', short: 'ClickHouse', tag: 'How it works',
      show: ['cust', 'api', 'airtel', 'ch', 'pg'],
      focus: ['api', 'ch', 'airtel'], hot: ['ch'],
      stats: { role: 'messages, events, refs', without: '–', verdict: '–' },
      flows: [
        { path: ['api', 'ch'], kind: 'ok', n: 2, label: 'queued' },
        { path: ['api', 'airtel'], kind: 'msg', n: 2, delay: 0.6 },
        { path: ['api', 'ch'], kind: 'ok', n: 2, delay: 1.3, label: 'accepted' },
      ],
      pills: [
        { at: 'ch', text: '~82 B a message', icon: 'disk' },
        { at: 'api', text: '4 versions + 4 events', icon: 'layers', small: true },
      ],
      changed: [
        { sign: '+', text: 'messages: queued, accepted, delivered, read' },
        { sign: '+', text: 'message_refs: Airtel’s ID → our message' },
        { sign: '+', text: 'campaign_counts: live campaign progress' },
      ],
      body: ['A delivered and read RCS message writes four versions of its row to <code>messages</code> (queued, accepted, delivered, read), four <code>message_events</code>, and one key in <code>message_refs</code>, which turns the carrier’s ID in a receipt back into our message. <code>campaign_counts</code> keeps each campaign’s progress, and <code>server_log</code> keeps warnings and requests.',
        'Rows go in batches, and ClickHouse compresses them hard: about <strong>82 bytes a message</strong> across those tables (measured over 2 crore), roughly 8 GB for 10 crore (extrapolated).'],
      idea: 'A column store is built for “billions of small rows, appended, then counted”. That is what a message log is.',
      refs: ['internal/store/message_writer.go::MessageWriter', 'internal/store/message_writer.go::InsertMessageRefs', 'db/clickhouse/001_messages.sql'] },

    { title: 'Without ClickHouse there is no send path', short: 'No CH, no send', tag: 'Key idea',
      show: ['cust', 'api', 'airtel', 'ch', 'pg'],
      focus: ['cust', 'api', 'ch'], hot: ['api'],
      stats: { role: 'messages, events, refs', without: { v: '422: sending unavailable', tone: 'bad' }, verdict: { v: 'essential', tone: 'good' } },
      flows: [
        { path: ['cust', 'api'], kind: 'msg', n: 2 },
        { path: ['api', 'ch'], kind: 'fail', n: 1, delay: 0.5, label: 'down' },
        { path: ['api', 'cust'], kind: 'fail', n: 1, delay: 1, label: '422' },
      ],
      pills: [
        { at: 'api', text: 'no send, API stays up', icon: 'x', warn: true },
        { at: 'ch', text: 'settlement reads it', icon: 'receipt', small: true },
      ],
      changed: [
        { sign: '-', text: 'No ClickHouse: no sending service at all' },
        { sign: '+', text: 'Settlement, expiry, resume and invoices read it' },
        { sign: '~', text: 'No setting to run without it' },
      ],
      body: ['When ClickHouse is unreachable, Relay builds no sending service: <code>POST /v1/messages</code> answers 422 “Sending is not available”, and campaigns refuse to launch. The rest of the API stays up.',
        'It is not only a log. Settlement looks receipts up in <code>message_refs</code>; the reconciler, the hold sweep and crash recovery read message states; a resumed campaign asks it who was already messaged, so nobody gets two; invoices are summed from it.'],
      idea: 'ClickHouse is on the money path. Dropping it would mean rebuilding settlement, not deleting a log.',
      refs: ['internal/api/campaigns.go::Server.rawSendingService', 'internal/api/messages.go::Server.SendMessage', 'internal/store/message_writer.go::FindMessageRefs', 'internal/store/message_writer.go::AlreadyMessaged', 'internal/store/analytics.go::BilledUsageBetween'] },

    { title: 'Could Postgres do it instead? Not by 1 January', short: 'Replace it?', tag: 'Case',
      show: ['api', 'pg', 'ch'],
      focus: ['pg', 'ch'], hot: ['ch'],
      stats: { role: 'the alternative', without: 'weeks of work', verdict: { v: 'keep ClickHouse', tone: 'good' } },
      flows: [
        { path: ['api', 'ch'], kind: 'ok', n: 2 },
        { path: ['api', 'pg'], kind: 'ok', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'ch', text: '~8 GB per 10 crore', icon: 'check' },
        { at: 'pg', text: 'est. 45–100 GB', icon: 'disk', warn: true },
      ],
      changed: [
        { sign: '-', text: '~56 queries in 13 store files to rewrite' },
        { sign: '-', text: 'Est. 6–12× the disk on Postgres' },
        { sign: '~', text: 'Est. 2–4 weeks, on the money path' },
      ],
      body: ['Partitioned Postgres tables could hold the same rows, but the estimate is poor: about 56 ClickHouse queries across 13 store files to rewrite, the sending service rewired, and the same data taking roughly 45 to 100 GB instead of 8 (estimated, not measured), on a disk that also holds the contacts.',
        'It would also land on the busiest database: the one holding every wallet. Two to four weeks of work on settlement, ten days before launch, is the larger risk.',
        'What helps instead: keep ClickHouse’s memory cap, and stop its own query log, which adds about 86 bytes a message.'],
      idea: 'Running fewer services is a good goal. Moving the busiest data onto the database that holds the money is not the way to get there.',
      refs: ['internal/store/message_writer.go::MessageWriter', 'internal/outcomes/clickhouse.go::ColumnStore', 'documentation/rcs-real-capacity/RUN-2026-12-21.md'] },

    { title: 'Redis: limits and live updates, never in a send’s way', short: 'Redis', tag: 'How it works',
      show: ['cust', 'api', 'airtel', 'redis'],
      focus: ['cust', 'api', 'redis'], hot: ['redis'],
      stats: { role: 'bans, limits, live events', without: 'limits fail open', verdict: { v: 'keep: nearly free', tone: 'good' } },
      flows: [
        { path: ['cust', 'api'], kind: 'msg', n: 2 },
        { path: ['api', 'redis'], kind: 'ok', n: 1, delay: 0.5 },
        { path: ['api', 'airtel'], kind: 'msg', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'redis', text: '0.01 core, < 10 MiB', icon: 'gauge' },
        { at: 'api', text: 'down: limits fail open', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'Abuse bans, login lockout, API send rate' },
        { sign: '+', text: 'Frequency caps, live campaign updates' },
        { sign: '~', text: 'Absent at boot: runs without, limits off' },
      ],
      body: ['Redis keeps short-lived counters: abuse bans and login lockouts, each customer’s API send rate, frequency caps, and the pub/sub behind live campaign screens. If it is missing at boot, every limiter fails <em>open</em>: sends go through, unprotected. The live screens and keyword chatbots stop.',
        'Carrier webhooks skip the abuse guard, and the RCS pacer is in-process, so a campaign touches Redis almost not at all: 0.00 to 0.01 of a core and under 10 MiB (measured).',
        'Keep it: it protects the server for almost nothing. Do not set a frequency cap on a 10-crore audience: its counters would not fit in Redis’s 128 MB.'],
      refs: ['internal/store/redis.go::OpenRedis', 'internal/api/abuse_guard.go::Server.abuseGuard', 'internal/api/send_ratelimit.go::Server.allowSend', 'internal/api/events.go::Server.CampaignProgressed'] },

    { title: 'Kafka: a copy nobody reads yet', short: 'Kafka', tag: 'How it works',
      show: ['api', 'airtel', 'kafka', 'ch'],
      focus: ['api', 'kafka'], hot: ['kafka'],
      stats: { role: 'copy of settled messages', without: 'nothing changes', verdict: { v: 'leave it off', tone: 'good' } },
      flows: [
        { path: ['api', 'airtel'], kind: 'msg', n: 2 },
        { path: ['api', 'kafka'], kind: 'ok', n: 2, delay: 0.6, label: 'copy' },
      ],
      pills: [
        { at: 'kafka', text: '~0.1 core, ~520 MiB', icon: 'cpu', warn: true },
        { at: 'api', text: 'no consumer exists', icon: 'ban', small: true },
      ],
      changed: [
        { sign: '+', text: 'Only use: shadow copy of settled messages' },
        { sign: '-', text: 'Nothing consumes it; never blocks a send' },
        { sign: '-', text: 'Costs ~4.2 GB of disk a day at 10 crore' },
      ],
      body: ['With <code>BUS_DRIVER=kafka</code> and <code>BUS_SHADOW_PUBLISH=true</code>, each settled message is copied to a Kafka topic, without the phone number or text. No code reads it; it exists to prove the stream before Relay is split across several servers, which is not built.',
        'On the test copy of the server it cost 0.10 to 0.14 of a core on average, about 520 MiB on average (679 at peak) and about 42 bytes a message of disk (measured). On a box with under 5 GB available, that memory is better left to ClickHouse and Postgres.'],
      idea: 'Kafka earns its place when several servers share work. With one server and Airtel’s TPS as the limit, it adds cost and no speed.',
      refs: ['internal/bus/shadow.go::Shadow', 'internal/bus/shadow.go::Shadow.Offer', 'internal/platform/config/multinode.go::loadMultinode', 'deploy/multinode/RUNBOOK.md'] },

    { title: 'Measured: the same load with Kafka and Redis switched off', short: 'A/B test', tag: 'Numbers',
      show: ['cust', 'api', 'airtel', 'kafka', 'pg', 'ch', 'redis'],
      focus: ['api', 'kafka', 'redis', 'ch'], hot: ['api'],
      stats: { role: '10 lakh RCS × 6 runs', without: 'no faster', verdict: { v: 'Kafka off, Redis on', tone: 'good' } },
      flows: [
        { path: ['cust', 'api', 'airtel'], kind: 'msg', n: 3 },
        { path: ['api', 'ch'], kind: 'ok', n: 2, delay: 0.5 },
        { path: ['api', 'kafka'], kind: 'ok', n: 1, delay: 0.9, label: 'copy' },
      ],
      pills: [
        { at: 'api', text: '3,816 / 3,496 / 3,073 /s', icon: 'gauge' },
        { at: 'kafka', text: '+~500 MiB, no speed', icon: 'cpu', warn: true, small: true },
        { at: 'redis', text: '≤ 0.01 core', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'All: Kafka + Redis 3,816/s settled (avg)' },
        { sign: '+', text: 'No Kafka 3,496/s; no Kafka, no Redis 3,073/s' },
        { sign: '~', text: 'Same-variant runs differ up to 25%: noise' },
      ],
      body: ['On the twin of the server (2 cores, 8 GB, production’s limits), the same load ran six times, in the order A B C C B A: ten campaigns of 1 lakh RCS each, every message sent, delivered and read, against a fake carrier.',
        'Average settled a second: <strong>3,816</strong> with Kafka and Redis, <strong>3,496</strong> without Kafka, <strong>3,073</strong> without either. Two runs of the same variant differed by up to 25%, more than the gap between variants, so switching them off made nothing faster. The API and ClickHouse used about 0.6 and 0.75 of the 2 cores in every variant.',
        'Kafka cost 0.10 to 0.15 of a core and about 500 MiB of the box’s memory; Redis under 0.01 of a core. Every run delivered all 10 lakh and every wallet matched to the paisa (measured, 21 Dec 2026).'],
      idea: 'The optional parts neither speed Relay up nor slow it down. Kafka costs memory the box is short of; Redis costs nothing and protects it.',
      refs: ['documentation/rcs-real-capacity/runs-ab-2026-12-21/README.md', 'cmd/loadtest/main.go::dropAll'] },

    { title: 'The verdict for 1 January', short: 'Verdict', tag: 'Insight',
      show: ['cust', 'api', 'airtel', 'kafka', 'disk', 'pg', 'ch', 'redis'],
      focus: ['api', 'pg', 'ch', 'redis', 'disk'],
      stats: { role: 'API, Postgres, ClickHouse, Redis', without: 'Kafka', verdict: { v: 'as production runs', tone: 'good' } },
      flows: [
        { path: ['cust', 'api', 'airtel'], kind: 'msg', n: 3 },
        { path: ['api', 'ch'], kind: 'ok', n: 2, delay: 0.5 },
        { path: ['api', 'pg'], kind: 'money', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'kafka', text: 'off', icon: 'x', small: true },
        { at: 'airtel', text: 'the real limit', icon: 'gauge', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Essential: API, Postgres, ClickHouse, disk' },
        { sign: '+', text: 'Keep: Redis (protection, nearly free)' },
        { sign: '-', text: 'Leave off: Kafka, until several servers' },
      ],
      body: ['<strong>Essential:</strong> the API, Postgres (money and records), ClickHouse (messages and settlement) and the disk journals. <strong>Keep:</strong> Redis, which protects the server for almost nothing. <strong>Leave off:</strong> Kafka.',
        'That is exactly how production runs today, so the launch needs no infrastructure change. What it needs is in the other lesson: Airtel’s webhook and a higher TPS. At 300 a second Relay would use roughly a fifth of one core (estimated from about 1,500 settled a second per busy core).'],
      idea: 'The stack is not what limits 1 January. Disk for contacts and Airtel’s speed are.',
      refs: ['internal/api/campaigns.go::Server.rawSendingService', 'internal/bus/shadow.go::Shadow', 'internal/store/redis.go::OpenRedis'] },
  ],
});
