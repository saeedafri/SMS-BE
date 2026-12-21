/* ---------------------------------------------------------------- The words, operator by operator, and who we are

   Written 21 Dec 2026 against f7db630, from the operator research of 21 Dec (each fact tagged document, code, web
   or unknown), documentation/airtel/ (launch-readiness-2026-12-21.md, throughput.md, rcs-10-crore-explained.md),
   documentation/videocon/README.md, the vendors' own documents in docs/, and the connector code
   (internal/connector/rcs_*.go, smpp.go, internal/api/carrier_webhooks.go, cmd/operator-admin/rcs_connections.go).
   Where no document says something, the lesson says it is not known.

   back      Client brands [-0.5,1] → Relay [3.5,1] → Airtel IQ [8.5,1] → Google [12.5,1]
   above     Jio · Vi · Trustsignal [5,-1.5]: the other RCS vendors, wired round to Google
   middle    operator-admin [-0.5,5.5] → Postgres [3.5,5.5]   agent [8.5,5.5]   handsets [12.5,5.5]
   front     SMSC [3.5,9.5] (an SMPP bind, SMS only)   templates [8.5,9.5]
   lanes     40/s at gx 5.2 (RCS speed), TRX bind at gx 5.2 further forward (SMS session)
*/
RELAY.lesson({
  id: 'launch-words', chapter: 'launch', order: 0.5,
  title: 'The words, operator by operator, and who we are',
  minutes: 12, level: 'Beginner',
  summary: 'Every word the launch uses, in plain terms: who Textify Digitals, Relay, Airtel IQ and Google are; the SMS words (bind, TX, RX, TRX, window) and why RCS has none; the RCS words (brand, agent or bot, agent ID, customer ID, connection, TPS, template, PE ID); and how many of each we hold.',
  learn: [
    { text: 'Who we are, and who everyone else is', at: 0 },
    { text: 'Bind, TX, RX and TRX: SMS words, and why RCS has none', at: 2 },
    { text: 'Agent, bot, assistant: one thing, five names', at: 5 },
    { text: 'Customer ID and connection, vendor by vendor', at: 7 },
    { text: 'How many bots, agents and customer IDs', at: 9 },
    { text: 'VIDEOCON and BSNL: SMS only', at: 11 },
  ],
  stats: [
    { id: 'word', label: 'Word', icon: 'tag' },
    { id: 'area', label: 'Applies to', icon: 'route' },
    { id: 'today', label: 'Relay today', icon: 'clock' },
  ],

  scene: {
    label: 'Who is who, from a client brand to the handset',
    nodes: [
      { id: 'brands', kind: 'crowd', at: [-0.5, 1], tone: 'mint', count: 9, label: 'Client brands', sub: 'banks, shops' },
      { id: 'relay', kind: 'block', at: [3.5, 1], tone: 'blue', icon: 'cpu', label: 'Relay', sub: 'Textify’s platform', size: 2, height: 1.2 },
      { id: 'others', kind: 'block', at: [5, -1.5], tone: 'orange', icon: 'antenna', label: 'Jio · Vi', sub: 'Trustsignal', size: 1.4, height: 0.8 },
      { id: 'iq', kind: 'block', at: [8.5, 1], tone: 'orange', icon: 'send', label: 'Airtel IQ', sub: 'RCS platform', size: 1.8, height: 1 },
      { id: 'google', kind: 'block', at: [12.5, 1], tone: 'slate', icon: 'globe', label: 'Google', sub: 'RBM', size: 1.6, height: 0.9 },
      { id: 'phones', kind: 'crowd', at: [12.5, 5.5], tone: 'mint', count: 10, label: 'Handsets', sub: 'Messages app' },
      { id: 'bot', kind: 'block', at: [8.5, 5.5], tone: 'orange', icon: 'shield', label: 'Agent (bot)', sub: 'one agent ID', size: 1.6, height: 0.9 },
      { id: 'tpl', kind: 'block', at: [8.5, 9.5], tone: 'orange', icon: 'layers', label: 'Templates', sub: 'approved text', size: 1.6, height: 0.9 },
      { id: 'pg', kind: 'db', at: [3.5, 5.5], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'connections' },
      { id: 'smsc', kind: 'tower', at: [3.5, 9.5], tone: 'orange', label: 'SMSC', sub: 'SMS operator' },
      { id: 'ops', kind: 'block', at: [-0.5, 5.5], tone: 'slate', icon: 'key', label: 'operator-\nadmin', sub: 'server CLI', size: 1.6, height: 0.9 },
    ],
    wires: [
      { id: 'w-brands-relay', from: 'brands', to: 'relay', via: [] },
      { id: 'w-relay-iq', from: 'relay', to: 'iq', via: [] },
      { id: 'w-iq-google', from: 'iq', to: 'google', via: [] },
      { id: 'w-google-phones', from: 'google', to: 'phones', via: [] },
      { id: 'w-relay-others', from: 'relay', to: 'others', via: [[3.5, -1.5]] },
      { id: 'w-others-google', from: 'others', to: 'google', via: [[12.5, -1.5]] },
      { id: 'w-relay-pg', from: 'relay', to: 'pg', via: [] },
      { id: 'w-ops-pg', from: 'ops', to: 'pg', via: [] },
      { id: 'w-iq-bot', from: 'iq', to: 'bot', via: [] },
      { id: 'w-bot-tpl', from: 'bot', to: 'tpl', via: [] },
      { id: 'w-relay-smsc', from: 'relay', to: 'smsc', via: [[5.7, 1], [5.7, 9.5]] },
    ],
    lanes: [
      { id: 'tps', from: [5.2, 3.2], to: [5.2, 4.6], label: '40/s' },
      { id: 'bind', from: [6.4, 6.6], to: [6.4, 8.4], label: 'TRX bind' },
    ],
  },

  steps: [
    { title: 'Who we are: Textify Digitals, and Relay', short: 'Who we are', tag: 'Key idea',
      show: ['brands', 'relay', 'iq', 'google', 'phones'],
      focus: ['brands', 'relay'], hot: ['relay'],
      stats: { word: 'us', area: 'everything', today: '2 Textify bots' },
      flows: [
        { path: ['brands', 'relay', 'iq', 'google', 'phones'], kind: 'msg', n: 3 },
      ],
      pills: [
        { at: 'relay', text: 'aggregator, not operator', icon: 'building' },
        { at: 'brands', text: 'each needs its own bot', icon: 'shield', small: true },
      ],
      changed: [
        { sign: '+', text: 'Textify Digitals: the company, an aggregator' },
        { sign: '+', text: 'Relay: Textify’s own sending software' },
        { sign: '+', text: 'Client brands: who the messages are for' },
      ],
      body: ['<strong>Textify Digitals</strong> is the business. It sells messaging to client brands (a bank, a shop), so in the trade it is an <span class="term">aggregator</span>: it owns no network, it buys access from operators. Under TRAI’s SMS rules it is the <em>telemarketer</em> (TM).',
        '<strong>Relay</strong> is Textify’s own software: it takes a brand’s send, checks the rules, calls the operator, hears back, and charges only on delivery.',
        'A <strong>client brand</strong> needs its own bot and its own DLT registration (PE ID). Textify’s two Airtel bots speak for Textify only.'],
      idea: 'We are not an operator. Every speed limit and every approval on the RCS side belongs to someone else: our job is to ask for them and use them well.',
      refs: ['documentation/airtel/launch-readiness-2026-12-21.md', 'documentation/airtel/rcs-10-crore-explained.md', 'docs/explainer/research/onboarding.md'] },

    { title: 'Who everyone else is: operators, Google and the regulator', short: 'Everyone else', tag: 'How it works',
      show: ['relay', 'others', 'iq', 'google', 'phones'],
      focus: ['iq', 'others', 'google'], hot: ['iq'],
      stats: { word: 'operator, partner', area: 'RCS', today: 'Airtel live, test env' },
      flows: [
        { path: ['relay', 'iq', 'google', 'phones'], kind: 'msg', n: 2 },
        { path: ['relay', 'others', 'google'], kind: 'msg', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'iq', text: 'Google’s partner for us', icon: 'link' },
        { at: 'google', text: 'verifies, sets reputation', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'Airtel IQ, Jio JBM, Vi RBM: operators’ RCS' },
        { sign: '+', text: 'Trustsignal: an aggregator reaching all three' },
        { sign: '+', text: 'Google: runs RBM; TRAI: SMS rules' },
      ],
      body: ['Each operator runs an RCS business platform we call over the internet: <strong>Airtel IQ</strong>, <strong>Jio Business Messaging</strong> (JBM) and <strong>Vi RBM</strong> (built for Vi by Dotgo). <strong>Trustsignal</strong> (sold as Sigmo) is another aggregator whose one account reaches every Indian RCS network.',
        '<strong>Google</strong> runs the RCS Business Messaging platform underneath: it verifies brands, approves launches with the carriers and sets each promotional bot’s reputation. For our Airtel traffic, Google’s <em>partner</em> is Airtel IQ, not us.',
        '<strong>TRAI</strong> regulates SMS through DLT; no TRAI text names RCS.'],
      idea: 'Three layers: Google’s platform, the operator’s gateway in front of it, and us calling the gateway.',
      refs: ['internal/connector/registry.go::RCSIntegrations', 'internal/connector/rcs_trustsignal.go::TrustsignalRCS', 'documentation/airtel/rcs-10-crore-explained.md'],
      sources: [{ title: 'Google RBM: launch an agent', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/launch', date: '2026-12-21' }, { title: 'Google RBM: agents and use cases', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/agent-use-cases', date: '2026-12-21' }, { title: 'TRAI: consolidated TCCCPR, 2026 (no mention of RCS)', url: 'https://www.trai.gov.in/sites/default/files/2026-11/CR_10112026.pdf', date: '2026-12-21' }] },

    { title: 'SMS words: SMPP, the SMSC and a bind', short: 'Bind', tag: 'How it works',
      show: ['relay', 'smsc', 'bind', 'pg'],
      focus: ['relay', 'smsc', 'bind'], hot: ['smsc'],
      stats: { word: 'bind / binding', area: 'SMS only', today: 'SMPP binds built' },
      flows: [
        { path: ['relay', 'smsc'], kind: 'msg', n: 3 },
        { path: ['smsc', 'relay'], kind: 'dlr', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'smsc', text: 'login: system_id + password', icon: 'key' },
        { at: 'relay', text: 'one long-lived session', icon: 'plug', small: true },
      ],
      changed: [
        { sign: '+', text: 'SMPP: the protocol operators use for SMS' },
        { sign: '+', text: 'Bind: log in once, keep the session open' },
        { sign: '+', text: 'SMS “connection” = one bind' },
      ],
      body: ['SMS travels over <span class="term">SMPP</span>, a protocol between us and the operator’s message centre (<span class="term">SMSC</span>). To <span class="term">bind</span> is to log in with a system ID and password, which opens one long-lived connection. An account may hold several binds.',
        'When an operator says “connection” about SMS, it means one bind. Airtel’s email gives 500 to 600 SMS a second per connection, 1,000 at most for very high traffic.'],
      idea: 'A bind is a phone line held open. Capacity on SMS grows by holding more lines.',
      refs: ['internal/connector/smpp.go::SMPPConfig', 'db/migrations/00039_operator_connections.sql', 'documentation/airtel/throughput.md'],
      sources: [{ title: 'SMPP v3.4 specification, §2.1 and §4.1', url: 'https://smpp.org/SMPP_v3_4_Issue1_2.pdf', date: '2026-12-21' }] },

    { title: 'TX, RX and TRX: what “TXX” and “TRS” mean', short: 'TX RX TRX', tag: 'Key idea',
      show: ['relay', 'smsc', 'bind'],
      focus: ['relay', 'smsc', 'bind'], hot: ['bind'],
      stats: { word: 'TX, RX, TRX', area: 'SMS only', today: 'default: TRX' },
      flows: [
        { path: ['relay', 'smsc'], kind: 'msg', n: 2, label: 'submit_sm' },
        { path: ['smsc', 'relay'], kind: 'dlr', n: 2, delay: 0.8, label: 'deliver_sm' },
      ],
      pills: [
        { at: 'bind', text: 'window 10 ≈ 100/s', icon: 'gauge' },
        { at: 'smsc', text: 'ping every 30 s', icon: 'clock', small: true },
      ],
      changed: [
        { sign: '+', text: 'TX: send only. RX: receive only' },
        { sign: '+', text: 'TRX: both on one bind (Relay’s default)' },
        { sign: '+', text: 'Window: replies awaited at once (10)' },
      ],
      body: ['“TXX” and “TRS” are almost certainly <span class="term">TX</span> and <span class="term">TRX</span>, the SMPP bind types. A <strong>TX</strong> (transmitter) bind only sends. An <strong>RX</strong> (receiver) bind only receives delivery receipts and incoming SMS. A <strong>TRX</strong> (transceiver) bind does both on one session. The operator picks the type when adding a bind; TRX is only the code’s fallback when none is set.',
        'The <span class="term">window</span> is how many messages may await the operator’s answer at once; Relay’s default is 10, which caps a bind near 100 a second at a 100 ms reply. A keep-alive ping goes every 30 seconds.'],
      idea: 'TRX is a kind of session, not a speed. A faster SMS route means a bigger window or more binds.',
      refs: ['internal/connector/smpp.go::SMPPConfig', 'internal/connector/smpp_window.go::SMPPWindowCeiling', 'db/migrations/00039_operator_connections.sql'],
      sources: [{ title: 'SMPP v3.4 specification, §4.1 bind operations', url: 'https://smpp.org/SMPP_v3_4_Issue1_2.pdf', date: '2026-12-21' }] },

    { title: 'Why RCS has no binds, no TRX and no window', short: 'RCS: no binds', tag: 'Insight',
      show: ['relay', 'iq', 'google', 'phones', 'tps', 'smsc', 'bind'],
      focus: ['relay', 'iq', 'tps'], hot: ['tps'],
      stats: { word: 'TPS', area: 'RCS', today: { v: 'Airtel paced 40/s', tone: 'bad' } },
      flows: [
        { path: ['relay', 'iq', 'google', 'phones'], kind: 'msg', n: 4 },
        { path: ['iq', 'relay'], kind: 'ok', n: 1, delay: 1, label: 'INITIATED' },
      ],
      pills: [
        { at: 'iq', text: 'one HTTPS call a message', icon: 'send' },
        { at: 'tps', text: 'speed = TPS per account', icon: 'gauge', small: true },
      ],
      changed: [
        { sign: '-', text: 'RCS: no bind, no TX/RX/TRX, no window' },
        { sign: '+', text: 'Each message: one web request, one number' },
        { sign: '+', text: 'Receipts come back by webhook' },
      ],
      body: ['RCS is sent over the web. Every message is one HTTPS request to the operator’s API naming one phone number. Airtel, Jio, Vi and Google offer no bulk send; Trustsignal lists a <code>bulk_with_fallback</code> endpoint of unknown size. There is no session to hold open, so there is nothing to bind, and no TX, RX, TRX or window.',
        'Results come back as <span class="term">webhooks</span>: the operator calls our server. Speed is <span class="term">TPS</span>, requests a second the operator accepts per account; above it the answer is 429, “too fast”.'],
      idea: 'For RCS, more capacity means a higher TPS grant or more accounts, never more binds.',
      refs: ['internal/connector/rcs_airtel.go::AirtelRCS.Submit', 'internal/connector/rcs_limiter.go::DefaultRCSRate', 'internal/connector/rcs_account.go::RCSRouter.sendWithRetry'] },

    { title: 'The agent, also called the bot or the assistant', short: 'Agent = bot', tag: 'Key idea',
      show: ['brands', 'relay', 'iq', 'google', 'phones', 'bot'],
      focus: ['bot', 'phones', 'brands'], hot: ['bot'],
      stats: { word: 'agent / bot', area: 'RCS', today: { v: '2 bots launched', tone: 'good' } },
      flows: [
        { path: ['iq', 'bot'], kind: 'ok', n: 1 },
        { path: ['relay', 'iq', 'google', 'phones'], kind: 'msg', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'bot', text: 'name, logo, verified tick', icon: 'shield' },
        { at: 'phones', text: 'what the user sees', icon: 'eye', small: true },
      ],
      changed: [
        { sign: '+', text: 'Google, Airtel: “agent”; Jio: “Assistant”' },
        { sign: '+', text: 'Vi: “bot”/“Chatbot”; Trustsignal: “bot”' },
        { sign: '+', text: 'One use case each: OTP, transactional, promo' },
      ],
      body: ['The <span class="term">agent</span> is the sender a phone user sees: the brand’s name, logo, colour and verified tick. Everyone means the same thing by different words: Google and Airtel say <em>agent</em>, Jio says <em>Assistant</em> (its webhooks still say <code>botId</code>), Vi and Trustsignal say <em>bot</em>.',
        'Each agent belongs to a <span class="term">brand</span> and has exactly one use case: OTP, transactional or promotional. Google does not offer “multi-use” agents in India.'],
      idea: 'One bot = one agent = one agent ID. The rest of this lesson uses “agent” and “bot” as the same word.',
      refs: ['internal/connector/rcs_jio.go::ParseJioWebhook', 'cmd/operator-admin/rcs_connections.go::rcsLaunchCarriers', 'documentation/airtel/launch-readiness-2026-12-21.md'],
      sources: [{ title: 'Google RBM: agents and use cases', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/agent-use-cases', date: '2026-12-21' }] },

    { title: 'The agent ID, vendor by vendor', short: 'Agent ID', tag: 'How it works',
      show: ['relay', 'others', 'iq', 'google', 'bot', 'pg', 'ops'],
      focus: ['bot', 'iq', 'others', 'ops'], hot: ['bot'],
      stats: { word: 'agent ID', area: 'every RCS send', today: '2 Airtel agent IDs' },
      flows: [
        { path: ['ops', 'pg'], kind: 'ok', n: 1, label: 'rcs-launch' },
        { path: ['relay', 'iq', 'bot'], kind: 'msg', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'bot', text: '<brand>_<random>_agent', icon: 'tag' },
        { at: 'google', text: '…@rbm.goog', icon: 'globe', small: true },
      ],
      changed: [
        { sign: '+', text: 'Airtel: agentId on every send' },
        { sign: '+', text: 'Jio: Assistant ID, also its login ID' },
        { sign: '+', text: 'Vi: botId; Trustsignal: none on a send' },
      ],
      body: ['The <span class="term">agent ID</span> names the bot on every message. <strong>Airtel:</strong> <code>agentId</code>, shaped like <code>&lt;brand&gt;_&lt;random&gt;_agent</code>; we hold one transactional and one promotional. <strong>Google:</strong> ends in <code>@rbm.goog</code>. <strong>Jio:</strong> the Assistant ID, which is also the login ID, so Jio’s credentials are per assistant. <strong>Vi:</strong> <code>botId</code> in the address. <strong>Trustsignal:</strong> the bot is fixed on the template, so a send names only the template.',
        'An operator records each ID against its brand in Relay with <code>operator-admin rcs-launch</code>.'],
      idea: 'Relay never invents an agent ID. The vendor issues it; we copy it in exactly.',
      refs: ['internal/connector/rcs_jio.go::JioRCS', 'internal/connector/rcs_vi.go::ViRCS', 'internal/connector/rcs_trustsignal.go::TrustsignalRCS', 'cmd/operator-admin/main.go::launchRCSAgent'] },

    { title: 'The customer ID, and what other vendors call it', short: 'Customer ID', tag: 'How it works',
      show: ['relay', 'others', 'iq', 'bot', 'pg', 'ops', 'tps'],
      focus: ['iq', 'relay', 'tps'], hot: ['iq'],
      stats: { word: 'customer ID', area: 'Airtel IQ', today: 'one customer ID' },
      flows: [
        { path: ['relay', 'iq'], kind: 'msg', n: 3 },
        { path: ['iq', 'bot'], kind: 'ok', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'iq', text: 'customerId + subAccountId', icon: 'key' },
        { at: 'tps', text: '40/s per customer ID', icon: 'gauge', small: true },
      ],
      changed: [
        { sign: '+', text: 'Airtel: customer ID + sub-account, every call' },
        { sign: '+', text: 'Jio: Account; Vi: aggregator account' },
        { sign: '+', text: 'Google: Partner; Trustsignal: an API key' },
      ],
      body: ['A <span class="term">customer ID</span> is Airtel IQ’s word for our account; a <em>sub-account</em> sits inside it. Both travel on every send and template call, and Airtel states its speed <strong>per customer ID</strong>: 40 a second by default.',
        'The same idea elsewhere: Jio has an <em>Account</em> with isolated sub-accounts; Vi an <em>aggregator account</em> with a client ID and secret; Google a <em>Partner</em>; Trustsignal a single API key.'],
      idea: 'The account, not the server or the bot, is the unit a vendor counts speed against.',
      refs: ['internal/api/rcs_connections.go::RCSSettingKeys', 'internal/connector/rcs_limiter.go::DefaultRCSRate', 'docs/Airtel IQ - RCS API Documentation.pdf'] },

    { title: '“Connection” means two different things', short: 'Connection', tag: 'Problem',
      show: ['relay', 'iq', 'pg', 'ops', 'tps'],
      focus: ['ops', 'pg', 'iq'], hot: ['pg'],
      stats: { word: 'connection', area: 'Relay vs Airtel', today: { v: 'unit undefined', tone: 'bad' } },
      flows: [
        { path: ['ops', 'pg'], kind: 'ok', n: 1, label: 'rcs-connection add' },
        { path: ['pg', 'relay'], kind: 'ok', n: 1, delay: 0.7 },
        { path: ['relay', 'iq'], kind: 'msg', n: 2, delay: 1.2 },
      ],
      pills: [
        { at: 'pg', text: 'one rcs_connections row', icon: 'database' },
        { at: 'iq', text: '“200–300/s per connection”', icon: 'alert', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'In Relay: one vendor account + its secrets' },
        { sign: '~', text: 'Airtel’s email: unit not defined' },
        { sign: '~', text: 'Airtel’s document: 40/s per customer ID' },
      ],
      body: ['<strong>In Relay</strong> a connection is one row of <code>rcs_connections</code>: one vendor account. Its secrets are sealed (Airtel’s auth token, Vi’s client secret, Jio’s per-assistant secrets, Google’s service-account key, Trustsignal’s API key); the rest are plain settings (Airtel’s customer ID and sub-account, Vi’s client ID, base addresses). <code>operator-admin rcs-connection add</code> creates it.',
        '<strong>In Airtel’s email of 20 December</strong>, “200–300 a second per connection” does not say what a connection is: a customer ID, an agent or something else. Its document says 40 per customer ID. That word must be settled with Airtel in writing.'],
      idea: 'Never plan capacity on a word two sides read differently. Ask: “per customer ID, or per agent?”',
      refs: ['cmd/operator-admin/rcs_connections.go::addRCSConnection', 'internal/api/rcs_connections.go::RCSSecrets', 'internal/api/rcs_connections.go::RCSSettingKeys', 'documentation/airtel/throughput.md'] },

    { title: 'How many: bots per agent ID, agents per account, customer IDs', short: 'How many', tag: 'Case',
      show: ['brands', 'relay', 'iq', 'bot', 'tpl', 'pg', 'tps'],
      focus: ['iq', 'bot', 'tps'], hot: ['tps'],
      stats: { word: 'counts', area: 'RCS', today: '1 ID, 40/s, 2 bots' },
      flows: [
        { path: ['relay', 'iq', 'bot'], kind: 'msg', n: 3 },
      ],
      pills: [
        { at: 'bot', text: '1 agent ID = 1 bot', icon: 'shield' },
        { at: 'tps', text: 'all agents share 40/s', icon: 'gauge', warn: true, small: true },
      ],
      changed: [
        { sign: '~', text: 'Bots under one agent ID: always one' },
        { sign: '+', text: 'Agents per brand or account: many' },
        { sign: '+', text: 'Max customer IDs per aggregator: unknown' },
      ],
      body: ['“How many bots under one agent ID?” has a simple answer: <strong>one</strong>. The agent ID <em>is</em> the bot. The useful questions are the next ones.',
        'A brand may have many agents (Jio’s example is a bank with one per product), and one account may hold many. But every agent on one Airtel customer ID <strong>shares that ID’s speed</strong>: more bots do not add TPS. Jio’s 200 a second is likewise per account, divided among its assistants.',
        'Relay holds <strong>one</strong> Airtel customer ID today, paced at 40/s. It can hold several and share one agent’s sends between them by TPS, which helps only if Airtel lets that agent send on each ID. How many IDs Airtel allows us is unknown: ask.'],
      idea: 'Speed comes from accounts. Reach (who may be messaged) comes from bots. Do not confuse the two.',
      refs: ['internal/connector/rcs_router.go::RCSRouter.weighted', 'internal/connector/rcs_router.go::RCSRouter.eligible', 'docs/JBM Account onboarding & Assistant creation_3.3.pdf', 'docs/JBM Product Guide_1.3.pdf', 'documentation/airtel/launch-readiness-2026-12-21.md'] },

    { title: 'Template, TPS, PE ID and DLT', short: 'Template, PE ID', tag: 'How it works',
      show: ['relay', 'iq', 'bot', 'tpl', 'tps'],
      focus: ['bot', 'tpl', 'tps'], hot: ['tpl'],
      stats: { word: 'template, PE ID', area: 'RCS and SMS', today: '2 approved, 1 pending' },
      flows: [
        { path: ['relay', 'iq', 'bot', 'tpl'], kind: 'msg', n: 1 },
        { path: ['tpl', 'bot', 'iq'], kind: 'ok', n: 1, delay: 1, label: 'template ID' },
      ],
      pills: [
        { at: 'tpl', text: 'use case must match bot', icon: 'check' },
        { at: 'bot', text: 'PE ID on the bot', icon: 'tag', small: true },
      ],
      changed: [
        { sign: '+', text: 'Template: approved text with blanks' },
        { sign: '+', text: 'Airtel, Vi, Trustsignal: templates needed' },
        { sign: '+', text: 'PE ID: the brand’s DLT number' },
      ],
      body: ['A <span class="term">template</span> is pre-approved text with blanks, filed under one bot; its use case must match the bot’s. Airtel, Vi and Trustsignal need one to start a conversation; Jio and Google review the bot instead and send the text given.',
        'The <span class="term">PE ID</span> (Principal Entity ID) is the brand’s registration in TRAI’s <span class="term">DLT</span> registry, which operators check every SMS against. Airtel asks for it when a bot is created; no TRAI text puts RCS messages under DLT.',
        'Relay still holds promotional sends to 10:00–21:00 IST, the SMS band, stricter than Google’s 7 AM–10 PM.'],
      idea: 'On RCS, DLT touches the bot once (its PE ID). On SMS, it touches every message.',
      refs: ['internal/connector/rcs_google.go::GoogleRBM.TemplatesReviewed', 'internal/connector/rcs_template.go', 'internal/domain/compliance/india.go::PromotionalAllowedAt', 'docs/Airtel IQ - RCS API Documentation.pdf'],
      sources: [{ title: 'TRAI: consolidated TCCCPR, 2026 (no mention of RCS)', url: 'https://www.trai.gov.in/sites/default/files/2026-11/CR_10112026.pdf', date: '2026-12-21' }, { title: 'Google RBM: agents and use cases', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/agent-use-cases', date: '2026-12-21' }] },

    { title: 'VIDEOCON and BSNL: SMS only, no RCS', short: 'VIDEOCON, BSNL', tag: 'Insight',
      show: ['relay', 'smsc', 'bind', 'iq', 'others', 'google', 'phones'],
      focus: ['smsc', 'bind', 'relay'], hot: ['smsc'],
      stats: { word: 'VIDEOCON', area: 'SMS only', today: '173 error rules' },
      flows: [
        { path: ['relay', 'smsc'], kind: 'msg', n: 2 },
        { path: ['relay', 'iq', 'google', 'phones'], kind: 'msg', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'smsc', text: 'VIDEOCON: SMPP, DLT TLVs', icon: 'antenna' },
        { at: 'others', text: 'RCS: Airtel, Jio, Vi', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'VIDEOCON: an SMS route over an SMPP bind' },
        { sign: '-', text: 'No RCS in any VIDEOCON document' },
        { sign: '-', text: 'BSNL: no RCS business messaging API' },
      ],
      body: ['In Relay, <strong>VIDEOCON</strong> is an <strong>SMS-only</strong> route: an SMPP bind carrying the India DLT fields, with 173 of its error codes mapped. None of its documents mentions RCS. Videocon’s own mobile network closed in 2015–16, so this is most likely an aggregator or DLT-chain SMS route (an inference: ask the account manager what legal entity and networks sit behind it).',
        '<strong>BSNL</strong> has no RCS business-messaging API; its users get SMS. India’s RCS networks are Airtel, Jio and Vi.'],
      idea: 'For RCS, only three networks matter. Everyone else on the list is an SMS conversation.',
      refs: ['internal/connector/smpp.go::TagDLTEntityID', 'documentation/videocon/README.md', 'docs/RCS_GO_LIVE_TRUSTSIGNAL.md'],
      sources: [{ title: 'Videocon Telecom (third-party summary)', url: 'https://en.wikipedia.org/wiki/Videocon_Telecom', date: '2026-12-21' }] },
  ],
});

/* ---------------------------------------------------------------- Five RCS vendors, five ways of working

   From the vendors' own documents in docs/ (Airtel IQ RCS API, JBM onboarding 3.3 and API guide 2.3, ViRBM APIs v9 and
   the Dotgo template API v17, our Trustsignal requirements list), Google's RBM pages read on 21 Dec 2026, and the
   connectors in internal/connector/. What no document states is called unknown.

   left      control-api [0.5,5.5] · Postgres [0.5,10] · operator-admin [0.5,13.3], one line along gx 0.5
   column    Airtel IQ [6,-0.5] · Jio JBM [6,2.5] · Vi RBM [6,5.5] · Google RBM [6,8.5] · Trustsignal [6,11.5]
   right     Handsets [11,5.5]; every vendor's wire runs along gx 3 from Relay and gx 9 to the handsets
*/
RELAY.lesson({
  id: 'launch-operators', chapter: 'launch', order: 0.6,
  title: 'Five RCS vendors, five ways of working',
  minutes: 12, level: 'Intermediate',
  summary: 'Airtel IQ, Jio JBM, Vi RBM, Google RBM and Trustsignal side by side: who creates the bot and how long it takes, how we log in, whose message ID it is, how fast we may send and how Relay paces it, who registers the webhook and whether it is signed, plus Google’s India limits on promotional bots and the gaps still open in Relay.',
  learn: [
    { text: 'What all five share, and what differs', at: 0 },
    { text: 'Each vendor, one step each', at: 1 },
    { text: 'Google’s India limits on promotional bots', at: 6 },
    { text: 'The five side by side', at: 7 },
    { text: 'Gaps in Relay, and what to ask each vendor', at: 8 },
  ],
  stats: [
    { id: 'vendor', label: 'Vendor', icon: 'antenna' },
    { id: 'pace', label: 'Relay’s pace', icon: 'gauge' },
    { id: 'hook', label: 'Webhook', icon: 'inbox' },
  ],

  scene: {
    label: 'Relay and its five RCS vendors',
    nodes: [
      { id: 'ops', kind: 'block', at: [0.5, 13.3], tone: 'slate', icon: 'key', label: 'operator-\nadmin', sub: 'server CLI', size: 1.4, height: 0.8 },
      { id: 'relay', kind: 'block', at: [0.5, 5.5], tone: 'blue', icon: 'cpu', label: 'control-api', sub: 'Relay', size: 2, height: 1.2 },
      { id: 'pg', kind: 'db', at: [0.5, 10], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'connections' },
      { id: 'airtel', kind: 'block', at: [6, -0.5], tone: 'orange', icon: 'send', label: 'Airtel IQ', size: 1.4, height: 0.8 },
      { id: 'jio', kind: 'block', at: [6, 2.5], tone: 'orange', icon: 'antenna', label: 'Jio JBM', size: 1.4, height: 0.8 },
      { id: 'vi', kind: 'block', at: [6, 5.5], tone: 'orange', icon: 'antenna', label: 'Vi RBM', size: 1.4, height: 0.8 },
      { id: 'google', kind: 'block', at: [6, 8.5], tone: 'slate', icon: 'globe', label: 'Google RBM', size: 1.4, height: 0.8 },
      { id: 'ts', kind: 'block', at: [6, 11.5], tone: 'orange', icon: 'route', label: 'Trustsignal', size: 1.4, height: 0.8 },
      { id: 'phones', kind: 'crowd', at: [11, 5.5], tone: 'mint', count: 10, label: 'Handsets', sub: 'Messages app' },
    ],
    wires: [
      { id: 'w-ops-pg', from: 'ops', to: 'pg', via: [] },
      { id: 'w-relay-pg', from: 'relay', to: 'pg', via: [] },
      { id: 'w-relay-airtel', from: 'relay', to: 'airtel', via: [[3, 5.5], [3, -0.5]] },
      { id: 'w-relay-jio', from: 'relay', to: 'jio', via: [[3, 5.5], [3, 2.5]] },
      { id: 'w-relay-vi', from: 'relay', to: 'vi', via: [] },
      { id: 'w-relay-google', from: 'relay', to: 'google', via: [[3, 5.5], [3, 8.5]] },
      { id: 'w-relay-ts', from: 'relay', to: 'ts', via: [[3, 5.5], [3, 11.5]] },
      { id: 'w-airtel-phones', from: 'airtel', to: 'phones', via: [[9, -0.5], [9, 5.5]] },
      { id: 'w-jio-phones', from: 'jio', to: 'phones', via: [[9, 2.5], [9, 5.5]] },
      { id: 'w-vi-phones', from: 'vi', to: 'phones', via: [] },
      { id: 'w-google-phones', from: 'google', to: 'phones', via: [[9, 8.5], [9, 5.5]] },
      { id: 'w-ts-phones', from: 'ts', to: 'phones', via: [[9, 11.5], [9, 5.5]] },
    ],
    lanes: [],
  },

  steps: [
    { title: 'One job, five vendors, five ways of doing it', short: 'Overview', tag: 'Problem',
      show: ['relay', 'airtel', 'jio', 'vi', 'google', 'ts', 'phones'],
      focus: ['relay', 'airtel', 'jio', 'vi', 'google', 'ts'], hot: ['relay'],
      stats: { vendor: 'all five', pace: 'per account', hook: 'differs per vendor' },
      flows: [
        { path: ['relay', 'airtel', 'phones'], kind: 'msg', n: 1 },
        { path: ['relay', 'jio', 'phones'], kind: 'msg', n: 1, delay: 0.3 },
        { path: ['relay', 'vi', 'phones'], kind: 'msg', n: 1, delay: 0.6 },
        { path: ['relay', 'ts', 'phones'], kind: 'msg', n: 1, delay: 0.9 },
      ],
      pills: [
        { at: 'relay', text: 'one connector each', icon: 'plug' },
      ],
      changed: [
        { sign: '+', text: 'Same: one number per request' },
        { sign: '~', text: 'Differs: bot, login, message ID, speed' },
        { sign: '~', text: 'Differs: who registers the webhook' },
      ],
      body: ['Relay can send RCS through five vendors: <strong>Airtel IQ</strong>, <strong>Jio JBM</strong>, <strong>Vi RBM</strong>, <strong>Google RBM</strong> directly, and <strong>Trustsignal</strong>. All five agree on one thing: each web request carries one message to one number. Only Trustsignal lists a bulk endpoint (<code>bulk_with_fallback</code>, size unknown); the others have none.',
        'Nearly everything else differs: who makes the bot and how long it takes, how we log in, whose message ID it is, how fast we may go, and who registers the webhook. Relay keeps one connector per vendor, so a campaign looks the same to a customer whichever vendor carries it.'],
      idea: 'The vendor decides the rules; Relay’s job is to follow each set exactly and show the customer one product.',
      refs: ['internal/connector/registry.go::RCSIntegrations', 'internal/connector/rcs_router.go::RCSRouter'] },

    { title: 'Airtel IQ: Airtel builds the bot, we email for the webhook', short: 'Airtel IQ', tag: 'How it works',
      show: ['relay', 'airtel', 'phones', 'pg'],
      focus: ['relay', 'airtel'], hot: ['airtel'],
      stats: { vendor: 'Airtel IQ', pace: '40/s by default', hook: { v: 'by email: not yet', tone: 'bad' } },
      flows: [
        { path: ['relay', 'airtel', 'phones'], kind: 'msg', n: 2 },
        { path: ['airtel', 'relay'], kind: 'ok', n: 1, delay: 0.8, label: 'INITIATED' },
      ],
      pills: [
        { at: 'airtel', text: '40/s per customer ID', icon: 'gauge' },
        { at: 'relay', text: 'Airtel’s message ID', icon: 'tag', small: true },
      ],
      changed: [
        { sign: '+', text: 'Bot: Airtel files our form with Google' },
        { sign: '+', text: 'Login: fixed key; template-only sends' },
        { sign: '+', text: 'Webhook: Airtel registers it on our email' },
      ],
      body: ['<strong>Bot:</strong> Airtel makes it. We fill its Excel form (logo, colours, company papers, PE ID); its team files it with Google, in 2 to 3 business days. Its document also lists self-serve “Workflow APIs”; whether they are open to us is unknown. <strong>Login:</strong> a fixed credential that never expires (an HMAC login is optional and unused).',
        '<strong>Send:</strong> one number a call, approved templates only. Airtel issues the message ID and answers INITIATED. <strong>Speed:</strong> 40 a second per customer ID; Relay paces at 40 until an operator sets the written figure. <strong>Webhook:</strong> registered by Airtel when we email its support; whether it is signed is not documented. <strong>Templates:</strong> reviewed within about 24 hours.',
        '<strong>Reach, unknown:</strong> no document says an Airtel-launched bot reaches Jio or Vi users. Our promotional test got Google’s 404, “not launched on the user’s carrier”, so reach may be Airtel subscribers only. Ask Airtel which launch type we have (INTERCONNECT or SINGULAR).'],
      idea: 'Airtel is the most hands-on vendor: bot, webhook and speed all go through its people, not an API.',
      refs: ['internal/connector/rcs_airtel.go::AirtelRCS.Submit', 'internal/connector/rcs_airtel.go::AirtelRCS.RegisterTemplate', 'internal/connector/rcs_limiter.go::DefaultRCSRate', 'docs/Airtel IQ - RCS API Documentation.pdf', 'documentation/airtel/launch-readiness-2026-12-21.md'] },

    { title: 'Jio JBM: we build the assistant, Jio signs its webhooks', short: 'Jio JBM', tag: 'How it works',
      show: ['relay', 'jio', 'phones', 'pg'],
      focus: ['relay', 'jio'], hot: ['jio'],
      stats: { vendor: 'Jio JBM', pace: '200/s by default', hook: 'we set it; signed' },
      flows: [
        { path: ['relay', 'jio', 'phones'], kind: 'msg', n: 2 },
        { path: ['jio', 'relay'], kind: 'dlr', n: 1, delay: 0.9 },
      ],
      pills: [
        { at: 'jio', text: '≥ 200/s per account', icon: 'gauge' },
        { at: 'relay', text: 'login per assistant', icon: 'key', small: true },
      ],
      changed: [
        { sign: '+', text: 'Bot: we build it in the portal; Jio approves' },
        { sign: '+', text: 'Login per assistant; our message ID' },
        { sign: '+', text: 'No templates: Jio reviews the assistant' },
      ],
      body: ['<strong>Account:</strong> JBM creates it from our company papers. <strong>Bot</strong> (an <em>Assistant</em>): we build it in the JBM portal; a Letter of Authorization goes to the brand to confirm, then JBM approves. How long is not documented. Before launch: 20 test messages a day, 200 testers.',
        '<strong>Login:</strong> per assistant; its ID and secret buy a one-hour token. <strong>Send:</strong> one number a call, any text, no templates. We choose the message ID; a repeat is refused. <strong>Speed:</strong> at least 200 a second per account, shared by its assistants; Relay paces at 200. <strong>Webhook:</strong> we enter it per assistant in the portal, prove it with a token handshake, and Jio signs every call.'],
      idea: 'On Jio the login belongs to the bot, not the account: every new brand adds a secret to the connection.',
      refs: ['internal/connector/rcs_jio.go::JioRCS', 'internal/connector/rcs_limiter.go::DefaultRCSRate', 'cmd/operator-admin/rcs_connections.go::changeJioAssistant', 'docs/JBM Account onboarding & Assistant creation_3.3.pdf', 'docs/JBM Product Guide_1.3.pdf', 'docs/Jio Business Messaging User and API Integration Guide v2.3.pdf'] },

    { title: 'Vi RBM: Vi builds the bot from a form, speed not published', short: 'Vi RBM', tag: 'How it works',
      show: ['relay', 'vi', 'phones', 'pg'],
      focus: ['relay', 'vi'], hot: ['vi'],
      stats: { vendor: 'Vi RBM', pace: { v: 'unpaced until set', tone: 'bad' }, hook: 'Vi, from our form' },
      flows: [
        { path: ['relay', 'vi', 'phones'], kind: 'msg', n: 2 },
        { path: ['vi', 'relay'], kind: 'fail', n: 1, delay: 0.9, label: '429' },
      ],
      pills: [
        { at: 'vi', text: '+20% burst over 30 s', icon: 'gauge' },
        { at: 'relay', text: 'token cached: 60/min', icon: 'clock', small: true },
      ],
      changed: [
        { sign: '+', text: 'Bot: Vi builds it from our agent form' },
        { sign: '+', text: 'Login: token; our message ID; templates' },
        { sign: '~', text: 'Speed per account, figure not published' },
      ],
      body: ['<strong>Bot:</strong> Vi builds it from an agent form it sends us, which carries our webhook address, then emails the client ID, secret and bot ID. How long is not documented. <strong>Login:</strong> client ID and secret buy a token; the token service allows 60 requests a minute, so Relay caches it. Its lifetime is not stated.',
        '<strong>Send:</strong> one number a call; outside a conversation, approved templates only. We choose the message ID. <strong>Speed:</strong> set per account but not published; one second may run 20% over if each 30 seconds averages out. Relay sends unpaced until an operator sets the figure. <strong>Webhook:</strong> Vi registers it from the form; template decisions go to a second address set when the account is made.'],
      idea: 'Before the first Vi send, get the account’s TPS in writing and set it, burst included.',
      refs: ['internal/connector/rcs_vi.go::ViRCS', 'internal/connector/rcs_vi.go::viThrottled', 'internal/connector/rcs_limiter.go::RCSRate', 'docs/ViRBM_RCS_APIs_Ver_9.pdf', 'docs/RCS Template Management API _17 (1).pdf'] },

    { title: 'Google RBM directly: our console, signed webhooks, testers only', short: 'Google RBM', tag: 'How it works',
      show: ['relay', 'google', 'phones', 'pg'],
      focus: ['relay', 'google'], hot: ['google'],
      stats: { vendor: 'Google RBM', pace: 'unpaced', hook: 'we set it; signed' },
      flows: [
        { path: ['relay', 'google', 'phones'], kind: 'msg', n: 2 },
        { path: ['google', 'relay'], kind: 'dlr', n: 1, delay: 0.9 },
      ],
      pills: [
        { at: 'google', text: 'signature verified', icon: 'shield' },
        { at: 'phones', text: 'invited testers only', icon: 'users', small: true },
      ],
      changed: [
        { sign: '+', text: 'Bot: we build it; launch per carrier' },
        { sign: '+', text: 'Login: service key, 1-hour token' },
        { sign: '~', text: 'In Relay: a test route, not for customers' },
      ],
      body: ['<strong>Bot:</strong> we create the agent in Google’s console; Google verifies the brand, and launch is approved per carrier network by Google, the carrier or both. <strong>Login:</strong> a service-account key buys a one-hour token. <strong>Send:</strong> one number a call, any text; we choose the message ID and a repeat is refused. <strong>Speed:</strong> no per-agent rate is published; Relay sends unpaced.',
        '<strong>Webhook:</strong> we set it in the console. Google first checks we can echo a secret, then signs every call; Relay verifies both. Google retries a failing webhook for days, and one failing webhook delays every agent of the partner.',
        'In Relay this route is for <strong>testing</strong>: it reaches invited testers before launch, not customers in India.'],
      idea: 'Google direct is the cleanest API of the five, and the one we cannot use for customers in India.',
      refs: ['internal/connector/rcs_google.go::GoogleRBM', 'internal/connector/rcs_google.go::VerifyGoogleWebhookSignature', 'internal/connector/rcs_google.go::ParseGoogleWebhookVerification'],
      sources: [
        { title: 'Google RBM: configure webhooks', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/integrate/webhooks', date: '2026-12-21' },
        { title: 'Google RBM: launch an agent', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/launch', date: '2026-12-21' },
      ] },

    { title: 'Trustsignal (Sigmo): one account for every operator, most facts unknown', short: 'Trustsignal', tag: 'How it works',
      show: ['relay', 'ts', 'phones', 'pg'],
      focus: ['relay', 'ts'], hot: ['ts'],
      stats: { vendor: 'Trustsignal', pace: 'unpaced', hook: 'Sigmo portal' },
      flows: [
        { path: ['relay', 'ts', 'phones'], kind: 'msg', n: 2 },
        { path: ['ts', 'relay'], kind: 'ok', n: 1, delay: 0.8, label: 'transaction_id' },
      ],
      pills: [
        { at: 'ts', text: 'reaches every operator', icon: 'route' },
        { at: 'relay', text: 'rate limit: unknown', icon: 'alert', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'An aggregator: one account, all networks' },
        { sign: '+', text: 'Send names a template; their message ID' },
        { sign: '~', text: 'No API document: our question list is open' },
      ],
      body: ['Trustsignal is an aggregator: one account reaches every Indian operator, so Relay files its launches under TRUSTSIGNAL. Sigmo is its own product name. We hold no API document from them; our 49-question checklist is still open. <strong>Bot:</strong> made in Sigmo; whether by API, and how long, is unknown.',
        '<strong>Login:</strong> a fixed API key, sent in the address. <strong>Send:</strong> one number a call, naming only the template (the bot is fixed on it); Trustsignal issues the message ID. <strong>Speed:</strong> unknown; Relay sends unpaced and retries a 429. <strong>Webhook:</strong> set in the Sigmo portal (RCS, then Webhooks), by us or by them; signing and source addresses unknown. There is no reachability check.'],
      idea: 'An aggregator is a shortcut to every network, and a second company between us and the handset.',
      refs: ['internal/connector/rcs_trustsignal.go::TrustsignalRCS', 'internal/connector/rcs_webhook.go::ParseTrustsignalWebhook', 'docs/TRUSTSIGNAL_REQUIREMENTS.pdf'] },

    { title: 'Google’s India limits on promotional bots', short: 'Promo limits', tag: 'Key idea',
      show: ['relay', 'airtel', 'jio', 'vi', 'google', 'phones'],
      focus: ['google', 'phones'], hot: ['google'],
      stats: { vendor: 'Google, all networks', pace: 'quota: not retried', hook: '–' },
      flows: [
        { path: ['relay', 'airtel', 'phones'], kind: 'msg', n: 2 },
        { path: ['airtel', 'relay'], kind: 'fail', n: 1, delay: 0.9, label: 'quota' },
      ],
      pills: [
        { at: 'google', text: 'new promo bot: Low', icon: 'gauge', warn: true },
        { at: 'phones', text: 'Low: 10 lakh / 28 days', icon: 'users', small: true },
      ],
      changed: [
        { sign: '+', text: 'Start conversations 7 AM–10 PM only' },
        { sign: '+', text: 'Low 10 lakh, Medium 2.5 cr, High 30 cr' },
        { sign: '~', text: 'OTP and transactional: no reach cap' },
      ],
      body: ['Promotional bots in India obey Google’s limits on top of any TPS. A business may start a conversation only from 7 AM to 10 PM. Each bot has a reputation: <strong>Low</strong> reaches 10 lakh different people per 28 days, at most 2 messages each; <strong>Medium</strong> 2.5 crore and 4; <strong>High</strong> 30 crore and 8. New bots start Low.',
        'OTP and transactional bots are outside these reach caps. Breaking one returns 429 “resource exhausted”, which waiting does not fix, so Relay refuses that message at once (Airtel’s and Vi’s quota answers, Jio’s per-person monthly limit) instead of retrying it.'],
      idea: 'For promotional traffic the bot’s reputation, not the TPS, sets the ceiling. One new bot cannot carry crores.',
      refs: ['internal/connector/rcs_airtel.go::AirtelRCS.call', 'internal/connector/rcs_vi.go::viThrottled', 'internal/connector/rcs_jio.go::JioErrorCode', 'docs/JBM Account onboarding & Assistant creation_3.3.pdf'],
      sources: [{ title: 'Google RBM: agent use cases and India limits', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/agent-use-cases', date: '2026-12-21' }] },

    { title: 'The five side by side', short: 'Compared', tag: 'Numbers',
      show: ['ops', 'relay', 'pg', 'airtel', 'jio', 'vi', 'google', 'ts', 'phones'],
      focus: ['airtel', 'jio', 'vi', 'google', 'ts'], hot: ['relay'],
      stats: { vendor: 'all five', pace: '40 · 200 · unset', hook: 'signing: 2 documented' },
      flows: [
        { path: ['ops', 'pg'], kind: 'ok', n: 1, label: 'rate' },
        { path: ['pg', 'relay'], kind: 'ok', n: 1, delay: 0.5 },
        { path: ['relay', 'airtel'], kind: 'msg', n: 1, delay: 0.9 },
        { path: ['relay', 'jio'], kind: 'msg', n: 1, delay: 1.1 },
      ],
      pills: [
        { at: 'relay', text: 'ours: Jio, Vi, Google', icon: 'tag' },
        { at: 'pg', text: 'rcs-connection rate', icon: 'gauge', small: true },
      ],
      changed: [
        { sign: '+', text: 'Templates: Airtel, Vi, Trustsignal' },
        { sign: '+', text: 'Signing documented: Jio, Google' },
        { sign: '+', text: 'Default pace: 40, 200, else unpaced' },
      ],
      body: ['<strong>Who makes the bot:</strong> Airtel and Vi build it from our form; on Jio and Google we build it and they approve; who builds a Sigmo bot is unknown. <strong>Whose message ID:</strong> Airtel and Trustsignal issue theirs; Jio, Vi and Google take ours, which makes a retried send safe from duplicates.',
        '<strong>Templates:</strong> Airtel, Vi and Trustsignal; none on Jio or Google. <strong>Login:</strong> fixed keys at Airtel and Trustsignal; short-lived tokens at Jio and Google; Vi issues tokens too, lifetime unpublished. <strong>Relay’s default pace:</strong> Airtel 40 a second, Jio 200, the rest unpaced until an operator sets the vendor’s written figure.',
        '<strong>Webhook:</strong> Airtel registers it on email and Vi from the form; we register it on Jio and Google; on Trustsignal it is set in the Sigmo portal, by us or by them (unknown which). Jio and Google are documented to sign theirs; Airtel, Vi and Trustsignal document nothing either way.'],
      idea: 'Every “unpaced” vendor is a 429 waiting to happen. Get the figure in writing and set it before the first campaign.',
      refs: ['internal/connector/rcs_limiter.go::DefaultRCSRate', 'internal/connector/rcs_router.go::RCSRouter.Unpaced', 'cmd/operator-admin/rcs_connections.go::setRCSConnectionRate'] },

    { title: 'What Relay still lacks, vendor by vendor', short: 'Gaps', tag: 'Problem',
      show: ['relay', 'pg', 'airtel', 'jio', 'vi', 'google', 'ts'],
      focus: ['relay', 'airtel', 'jio', 'vi'], hot: ['jio'],
      stats: { vendor: 'Relay’s side', pace: '–', hook: { v: 'unsubscribe ignored', tone: 'bad' } },
      flows: [
        { path: ['jio', 'relay'], kind: 'dlr', n: 1 },
        { path: ['airtel', 'relay'], kind: 'dlr', n: 1, delay: 0.5 },
        { path: ['relay', 'pg'], kind: 'money', n: 1, delay: 1, label: 'refund?' },
      ],
      pills: [
        { at: 'jio', text: 'unsubscribe ignored', icon: 'ban', warn: true },
        { at: 'airtel', text: 'billing category dropped', icon: 'receipt', small: true },
      ],
      changed: [
        { sign: '-', text: 'Jio: unsubscribe events ignored' },
        { sign: '-', text: 'Airtel: billing category not stored' },
        { sign: '-', text: 'No revoke call on any vendor' },
      ],
      body: ['<strong>Jio:</strong> its SUBSCRIBE and UNSUBSCRIBE events are ignored, so an unsubscribe there does not suppress the person (a typed STOP reply does). <strong>All vendors:</strong> Relay never calls a revoke; an undelivered message simply runs out its time-to-live.',
        '<strong>Airtel:</strong> the billing category in each webhook is not stored, so its invoice cannot be checked message by message. On Airtel, Jio and Vi a failed revoke at expiry is refunded as undelivered, though the message may have arrived. <strong>Vi:</strong> Relay holds one client per connection; if Vi issues one per bot, each bot needs its own connection.',
        '<strong>Trustsignal:</strong> Relay leaves out the SMS-fallback block their papers call required, to avoid a double SMS; untested live. <strong>Google:</strong> a test route only.'],
      idea: 'None of these stops a send. Each one costs money or compliance at volume, so each belongs on the list before the vendor goes live.',
      refs: ['internal/connector/rcs_jio.go::ParseJioWebhook', 'internal/connector/rcs_webhook.go::ParseAirtelWebhook', 'internal/connector/rcs_webhook.go::ParseViWebhook', 'internal/store/support.go::IsStopKeyword', 'internal/connector/rcs_vi.go::ViRCS', 'internal/connector/rcs_trustsignal.go::TrustsignalRCS'] },

    { title: 'What to ask each vendor, in writing', short: 'Questions', tag: 'Insight',
      show: ['ops', 'relay', 'pg', 'airtel', 'jio', 'vi', 'google', 'ts', 'phones'],
      focus: ['airtel', 'jio', 'vi', 'google', 'ts'], hot: ['airtel'],
      stats: { vendor: 'all five', pace: 'ask: TPS in writing', hook: 'ask: retries, IPs' },
      flows: [
        { path: ['relay', 'airtel', 'phones'], kind: 'msg', n: 1 },
        { path: ['relay', 'vi', 'phones'], kind: 'msg', n: 1, delay: 0.5 },
      ],
      pills: [
        { at: 'airtel', text: '“connection” = what?', icon: 'alert', warn: true },
        { at: 'ts', text: 'rate limit? signing?', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '+', text: 'Airtel: TPS, IDs, reach into Jio and Vi' },
        { sign: '+', text: 'Jio, Vi: approval times, TPS, client per bot' },
        { sign: '+', text: 'Google, Trustsignal: rate limits, signing' },
      ],
      body: ['<strong>Airtel:</strong> what one “connection” is; our TPS and its ceiling, in writing; whether several customer IDs add up and one agent may send on each; whether an Airtel-launched bot reaches Jio and Vi users; webhook retries and source addresses; our promotional bot’s reputation.',
        '<strong>Jio:</strong> approval time; reach beyond Jio; webhook retries. <strong>Vi:</strong> our TPS figures; token lifetime; one client per bot or per account; template approval time. <strong>Google:</strong> which Indian carriers it manages; any per-agent rate. <strong>Trustsignal:</strong> rate limit, bulk size, webhook signing and addresses, API key or bearer token.'],
      idea: 'Every “unknown” in this lesson is one sentence in an email. Ask them all at once, and keep the answers with the contract.',
      refs: ['documentation/airtel/questions-for-airtel.md', 'docs/TRUSTSIGNAL_REQUIREMENTS.pdf'] },
  ],
});

/* ---------------------------------------------------------------- Webhooks: what they are, and who registers each one

   From internal/api/carrier_webhooks.go (the route, token, allowlist and the receipt-log answer), the vendor parsers in
   internal/connector/, internal/webhook/ (Relay's own outbound webhooks), deploy/nginx/relay-api.conf, and the read-only
   check of production's request log on 21 Dec 2026 (documentation/airtel/launch-readiness-2026-12-21.md).

   back      Customer server [-1,1] ← control-api [3,1] → carrier [11,1]; nginx [7,-1.5] above, webhooks dashed through it
   middle    receipt log [3,5] → Postgres [7,5]        owner / ops [11,5] (dashed: an email or a portal form)
   front     developer / on duty [-1,9] → ClickHouse [3,9] (messages and server_log)
*/
RELAY.lesson({
  id: 'launch-webhooks', chapter: 'launch', order: 1.5,
  title: 'Webhooks: what they are, and who registers each one',
  minutes: 10, level: 'Beginner',
  summary: 'A webhook is the carrier calling our server to say what happened to a message. This lesson covers what it carries, why Relay cannot charge without it, the address and its secret token, how each vendor registers it and who does which part, Airtel’s status today, and how to prove one works.',
  learn: [
    { text: 'What a webhook is, and how it differs from Relay’s own', at: 0 },
    { text: 'Why the money depends on it', at: 3 },
    { text: 'Our address and its secret token', at: 5 },
    { text: 'Who registers it, vendor by vendor, and who does what', at: 6 },
    { text: 'Airtel today, and the checklist that proves it works', at: 8 },
  ],
  stats: [
    { id: 'step', label: 'Step', icon: 'check' },
    { id: 'who', label: 'Who', icon: 'users' },
    { id: 'airtel', label: 'Airtel today', icon: 'clock' },
  ],

  scene: {
    label: 'A carrier’s webhook, from Airtel to the wallet',
    nodes: [
      { id: 'cust', kind: 'server', at: [-1, 1], tone: 'mint', label: 'Customer’s\nserver' },
      { id: 'relay', kind: 'block', at: [3, 1], tone: 'blue', icon: 'cpu', label: 'control-api', sub: 'Relay', size: 2, height: 1.2 },
      { id: 'nginx', kind: 'block', at: [7, -1.5], tone: 'sand', icon: 'shield', label: 'nginx', size: 1.4, height: 0.8 },
      { id: 'carrier', kind: 'block', at: [11, 1], tone: 'orange', icon: 'send', label: 'Airtel IQ', sub: 'or Jio, Vi…', size: 1.8, height: 1 },
      { id: 'owner', kind: 'block', at: [11, 5], tone: 'slate', icon: 'mail', label: 'Owner, ops', sub: 'asks vendor', size: 1.6, height: 0.9 },
      { id: 'disk', kind: 'disk', at: [3, 5], tone: 'sand', icon: 'disk', label: 'Receipt log', sub: 'on disk' },
      { id: 'pg', kind: 'db', at: [7, 5], tone: 'violet', icon: 'wallet', label: 'Postgres', sub: 'wallet' },
      { id: 'ch', kind: 'db', at: [3, 9], tone: 'orange', icon: 'layers', label: 'ClickHouse', sub: 'server_log' },
      { id: 'dev', kind: 'block', at: [-1, 9], tone: 'slate', icon: 'code', label: 'Developer', sub: 'on duty', size: 1.6, height: 0.9 },
    ],
    wires: [
      { id: 'w-relay-cust', from: 'relay', to: 'cust', via: [] },
      { id: 'w-relay-carrier', from: 'relay', to: 'carrier', via: [] },
      { id: 'w-carrier-nginx', from: 'carrier', to: 'nginx', via: [[11, -1.5]], dash: true },
      { id: 'w-nginx-relay', from: 'nginx', to: 'relay', via: [[3, -1.5]], dash: true },
      { id: 'w-owner-carrier', from: 'owner', to: 'carrier', via: [], dash: true },
      { id: 'w-relay-disk', from: 'relay', to: 'disk', via: [] },
      { id: 'w-disk-pg', from: 'disk', to: 'pg', via: [] },
      { id: 'w-disk-ch', from: 'disk', to: 'ch', via: [] },
      { id: 'w-dev-ch', from: 'dev', to: 'ch', via: [] },
    ],
    lanes: [],
  },

  steps: [
    { title: 'A webhook is the carrier calling us', short: 'What it is', tag: 'Key idea',
      show: ['relay', 'nginx', 'carrier'],
      focus: ['relay', 'nginx', 'carrier'], hot: ['nginx'],
      stats: { step: 'the idea', who: 'the carrier', airtel: { v: 'never called', tone: 'bad' } },
      flows: [
        { path: ['relay', 'carrier'], kind: 'msg', n: 2 },
        { path: ['carrier', 'nginx', 'relay'], kind: 'dlr', n: 2, delay: 0.9 },
      ],
      pills: [
        { at: 'nginx', text: 'they call our address', icon: 'inbox' },
        { at: 'carrier', text: 'we do not ask', icon: 'x', small: true },
      ],
      changed: [
        { sign: '+', text: 'Our server publishes a web address' },
        { sign: '+', text: 'The carrier POSTs to it when news arrives' },
        { sign: '-', text: 'We never poll for delivery' },
      ],
      body: ['When we send, the carrier only says “received”. What happens next (the phone got it, the person read it, it failed) is news that arrives later. A <span class="term">webhook</span> is how it reaches us: a web address on <strong>our</strong> server that the carrier calls, with an HTTPS POST, each time something happens.',
        'We do not ask; the carrier tells. So the carrier must know the address, and our server must be up to hear it.'],
      idea: 'Sending is us calling them. A webhook is them calling us back.',
      refs: ['internal/api/carrier_webhooks.go::Server.mountCarrierWebhookRoutes', 'internal/connector/rcs_airtel.go::AirtelRCS.Submit'] },

    { title: 'Two directions: carrier webhooks in, Relay’s webhooks out', short: 'In and out', tag: 'How it works',
      show: ['cust', 'relay', 'nginx', 'carrier'],
      focus: ['cust', 'relay', 'carrier'], hot: ['cust'],
      stats: { step: 'in vs out', who: 'carrier; then us', airtel: { v: 'never called', tone: 'bad' } },
      flows: [
        { path: ['carrier', 'nginx', 'relay'], kind: 'dlr', n: 1 },
        { path: ['relay', 'cust'], kind: 'ok', n: 1, delay: 0.9, label: 'signed' },
      ],
      pills: [
        { at: 'cust', text: 'X-Relay-Signature', icon: 'lock' },
        { at: 'carrier', text: 'inbound: from carrier', icon: 'inbox', small: true },
      ],
      changed: [
        { sign: '+', text: 'In: carrier → Relay (this lesson)' },
        { sign: '+', text: 'Out: Relay → customer, signed by Relay' },
        { sign: '~', text: 'The second depends on the first' },
      ],
      body: ['The word is used twice in Relay. A <strong>carrier webhook</strong> comes <em>in</em>: Airtel, Jio or Vi calling us. A <strong>Relay webhook</strong> goes <em>out</em>: Relay calling a customer’s own server to pass the news on, signed with a secret the customer holds.',
        'They are separate addresses, owned by different people. The outbound one can only say “delivered” after the inbound one has told us.'],
      idea: 'If the carrier never calls us, our customers’ webhooks go quiet too.',
      refs: ['internal/webhook/webhook.go::Sign', 'internal/webhook/webhook.go::Deliver', 'internal/api/carrier_webhooks.go::Server.receiveRCSWebhook'] },

    { title: 'What a webhook carries', short: 'What it says', tag: 'How it works',
      show: ['relay', 'nginx', 'carrier', 'disk', 'ch'],
      focus: ['carrier', 'nginx', 'relay'], hot: ['carrier'],
      stats: { step: 'events', who: 'the carrier', airtel: '10 event types' },
      flows: [
        { path: ['carrier', 'nginx', 'relay'], kind: 'dlr', n: 3 },
      ],
      pills: [
        { at: 'carrier', text: 'delivered, read, failed', icon: 'receipt' },
        { at: 'relay', text: 'replies, template decisions', icon: 'message', small: true },
      ],
      changed: [
        { sign: '+', text: 'Delivery: delivered, read, failed, expired' },
        { sign: '+', text: 'Replies and button taps from the person' },
        { sign: '+', text: 'Template approved or rejected; billing' },
      ],
      body: ['A webhook says one of a few things about a message: <strong>delivered</strong>, <strong>read</strong>, <strong>failed</strong> or <strong>expired</strong>. It also brings the person’s <strong>replies</strong> and button taps, the carrier’s <strong>template decisions</strong> (approved or rejected), and on Airtel the <strong>billing category</strong>; on Jio, subscribe and unsubscribe.',
        'Relay reads each vendor’s own format. Airtel’s “sent” is ignored, because the send’s answer already said so.'],
      idea: 'Delivery, replies and template approval all ride the same address. No webhook means none of the three.',
      refs: ['internal/connector/rcs_webhook.go::ParseAirtelWebhook', 'internal/connector/rcs_jio.go::ParseJioWebhook', 'internal/connector/rcs_webhook.go::ParseViWebhook', 'internal/api/carrier_webhooks.go::Server.applyRCSEvent'] },

    { title: 'Why the money depends on it', short: 'The money', tag: 'Problem',
      show: ['relay', 'nginx', 'carrier', 'disk', 'pg', 'ch'],
      focus: ['carrier', 'relay', 'pg'], hot: ['pg'],
      stats: { step: 'settle', who: 'Relay', airtel: { v: '2 sends stuck', tone: 'bad' } },
      flows: [
        { path: ['carrier', 'nginx', 'relay'], kind: 'dlr', n: 1 },
        { path: ['relay', 'disk', 'pg'], kind: 'money', n: 1, delay: 0.8, label: 'keep' },
      ],
      pills: [
        { at: 'pg', text: 'charged only on delivery', icon: 'wallet' },
        { at: 'relay', text: 'no report in 48 h: refund', icon: 'clock', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'Delivered: the held money is kept' },
        { sign: '+', text: 'Failed or expired: refunded' },
        { sign: '~', text: 'No webhook: every message refunded' },
      ],
      body: ['Relay holds a message’s price when it sends and <strong>charges only on delivery</strong>. “Delivered” can only come from the webhook. A failure refunds the hold.',
        'If no report arrives within the 48-hour validity window, the reconciler marks the message expired and refunds it. Without a working webhook, every message is sent and then refunded to the customer, whatever Airtel bills us for it.',
        'Our two live Airtel test sends sit at “accepted” today for exactly this reason.'],
      idea: 'The webhook is not a report. It is the cash register.',
      refs: ['internal/sending/settler.go::Settler.Settle', 'internal/sending/reconciler.go::Service.Reconcile', 'internal/sending/reconciler.go::DefaultValidityWindow=48 * time.Hour', 'documentation/airtel/launch-readiness-2026-12-21.md'] },

    { title: 'What happens when one arrives', short: 'Arrival', tag: 'How it works',
      show: ['relay', 'nginx', 'carrier', 'disk', 'pg', 'ch'],
      focus: ['nginx', 'relay', 'disk'], hot: ['disk'],
      stats: { step: 'intake', who: 'Relay', airtel: 'route ready' },
      flows: [
        { path: ['carrier', 'nginx', 'relay'], kind: 'dlr', n: 2 },
        { path: ['relay', 'disk'], kind: 'ok', n: 1, delay: 0.8, label: 'on disk' },
        { path: ['disk', 'ch'], kind: 'ok', n: 1, delay: 1.2, label: 'delivered' },
        { path: ['disk', 'pg'], kind: 'money', n: 1, delay: 1.4 },
      ],
      pills: [
        { at: 'nginx', text: '2,000/s per sending IP', icon: 'gauge' },
        { at: 'disk', text: '200 only once on disk', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'nginx passes it; wrong token answers 404' },
        { sign: '+', text: 'Delivery written to disk, then 200' },
        { sign: '+', text: 'Settled in batches: ClickHouse, Postgres' },
      ],
      body: ['nginx lets each sending IP post up to 2,000 a second (bursts of 4,000) to the webhook path. Relay checks the token in the address; a wrong one gets 404, so nobody learns the address exists. It reads at most 1 MB of a body.',
        'A delivery report is written to the receipt log on disk before Relay answers 200. If the disk has not confirmed within 5 seconds, it answers 503 so a carrier that retries sends it again. The Settler then matches reports to messages in batches: a new version of the row in ClickHouse, the keep or refund in Postgres.'],
      idea: 'Answer fast, write first, settle later: a webhook is never lost to a slow database.',
      refs: ['internal/api/carrier_webhooks.go::Server.queueRCSDelivery', 'internal/api/carrier_webhooks.go::rcsWebhookAckWait=5 * time.Second', 'internal/api/carrier_webhooks.go::maxCarrierWebhookBody=1 << 20', 'deploy/nginx/relay-api.conf'] },

    { title: 'Our address, and the secret token inside it', short: 'Address', tag: 'How it works',
      show: ['relay', 'nginx', 'carrier', 'owner'],
      focus: ['relay', 'nginx'], hot: ['relay'],
      stats: { step: 'the address', who: 'developer', airtel: 'token set' },
      flows: [
        { path: ['carrier', 'nginx', 'relay'], kind: 'dlr', n: 2 },
      ],
      pills: [
        { at: 'nginx', text: '/rcs/{vendor}/{token}', icon: 'link' },
        { at: 'relay', text: 'token: server env only', icon: 'lock', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: '…/v1/carrier-webhooks/rcs/airtel/<token>' },
        { sign: '+', text: 'Token: RCS_WEBHOOK_TOKEN, server only' },
        { sign: '~', text: 'IP allowlist: an optional extra layer' },
      ],
      body: ['Every vendor gets the same shape of address on our server: <code>/v1/carrier-webhooks/rcs/{vendor}/{token}</code>, where vendor is <code>airtel</code>, <code>jio</code>, <code>vi</code>, <code>google</code> or <code>trustsignal</code>.',
        'The token is the secret <code>RCS_WEBHOOK_TOKEN</code>, kept only in the server’s environment. Send the full address privately, never in a shared document; changing the token later breaks every registered address. <code>RCS_WEBHOOK_IP_ALLOWLIST</code> is an optional extra layer that limits callers to the vendor’s own addresses. Google needs one more secret, its client token.'],
      idea: 'Whoever holds the full address can post fake receipts. Treat it like a password.',
      refs: ['internal/api/carrier_webhooks.go::Server.receiveRCSWebhook', 'internal/platform/config/config.go::Load', 'internal/connector/registry.go::RCSIntegrations'] },

    { title: 'Who registers it, vendor by vendor', short: 'Registration', tag: 'How it works',
      show: ['relay', 'nginx', 'carrier', 'owner'],
      focus: ['owner', 'carrier'], hot: ['owner'],
      stats: { step: 'register', who: 'owner / ops', airtel: { v: 'email not sent', tone: 'bad' } },
      flows: [
        { path: ['owner', 'carrier'], kind: 'msg', n: 1, label: 'request' },
        { path: ['carrier', 'nginx', 'relay'], kind: 'dlr', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'owner', text: 'Airtel: email support', icon: 'mail' },
        { at: 'carrier', text: 'Jio, Google: portal', icon: 'settings', small: true },
      ],
      changed: [
        { sign: '+', text: 'Airtel: email; Airtel registers it' },
        { sign: '+', text: 'Jio: we enter it per assistant, handshake' },
        { sign: '+', text: 'Vi: agent form; Google: us; Sigmo: ?' },
      ],
      body: ['<strong>Airtel:</strong> no API; we email IQ service support and Airtel registers it, pushing only to approved addresses. <strong>Jio:</strong> we enter it in the JBM portal for each assistant with a token we choose; Jio proves it with a handshake. <strong>Vi:</strong> it goes on the agent form and Vi registers it; template decisions use a second address set when the account is made.',
        '<strong>Google:</strong> we set it in the console, for the partner or per agent, and Google checks we can echo a secret. <strong>Trustsignal:</strong> it is set in the Sigmo portal under RCS, Webhooks, by us or by them: which is unknown.'],
      idea: 'Two vendors register it for us (Airtel, Vi), two let us do it (Jio, Google), and Trustsignal is still to confirm. Either way a person must start it.',
      refs: ['internal/connector/rcs_google.go::ParseGoogleWebhookVerification', 'docs/Airtel IQ - RCS API Documentation.pdf', 'docs/JBM Account onboarding & Assistant creation_3.3.pdf', 'docs/ViRBM_RCS_APIs_Ver_9.pdf', 'docs/TRUSTSIGNAL_REQUIREMENTS.pdf'],
      sources: [{ title: 'Google RBM: configure webhooks', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/integrate/webhooks', date: '2026-12-21' }] },

    { title: 'Who does what', short: 'Who does what', tag: 'How it works',
      show: ['relay', 'nginx', 'carrier', 'owner', 'disk', 'ch', 'dev'],
      focus: ['owner', 'dev', 'ch'], hot: ['dev'],
      stats: { step: 'roles', who: 'owner, dev, on duty', airtel: '–' },
      flows: [
        { path: ['owner', 'carrier'], kind: 'msg', n: 1 },
        { path: ['carrier', 'nginx', 'relay'], kind: 'dlr', n: 1, delay: 0.7 },
        { path: ['dev', 'ch'], kind: 'ok', n: 1, delay: 1.3, label: 'server_log' },
      ],
      pills: [
        { at: 'dev', text: 'first POST: 200?', icon: 'search' },
        { at: 'owner', text: 'sends the request', icon: 'mail', small: true },
      ],
      changed: [
        { sign: '+', text: 'Owner or ops: email, form or portal' },
        { sign: '+', text: 'Developer: the address; checks first POST' },
        { sign: '+', text: 'On duty: delivered against accepted' },
      ],
      body: ['<strong>The owner or ops</strong> sends Airtel’s email, fills Vi’s form, enters it in the Jio or Google portal, or arranges it in Sigmo: it is a request from the business, made by a person.',
        '<strong>The developer</strong> supplies the address, passes the token privately, and confirms the first POST arrived and was answered 200 in ClickHouse’s <code>server_log</code>, then that a test message reached “delivered”.',
        '<strong>The operator on duty</strong> watches delivered against accepted on launch day: a widening gap means reports have stopped arriving.'],
      idea: 'Registering is one email. Proving it is the developer’s job, and it is not done until a real message reads “delivered”.',
      refs: ['documentation/airtel/launch-readiness-2026-12-21.md', 'internal/api/carrier_webhooks.go::Server.applyRCSEvent'] },

    { title: 'Airtel today: never registered, never called', short: 'Airtel today', tag: 'Problem',
      show: ['relay', 'nginx', 'carrier', 'owner', 'disk', 'ch', 'dev'],
      focus: ['carrier', 'nginx', 'ch'], hot: ['carrier'],
      stats: { step: 'status', who: 'owner → Airtel', airtel: { v: '0 POSTs since 12 Dec', tone: 'bad' } },
      flows: [
        { path: ['relay', 'carrier'], kind: 'msg', n: 2 },
        { path: ['carrier', 'nginx'], kind: 'fail', n: 1, delay: 0.9, label: 'nothing' },
      ],
      pills: [
        { at: 'nginx', text: '0 Airtel calls', icon: 'ban', warn: true },
        { at: 'owner', text: 'email: not sent', icon: 'mail', warn: true, small: true },
      ],
      changed: [
        { sign: '-', text: 'Zero POSTs in the log since 12 Dec' },
        { sign: '~', text: 'Only hit: our own GET probe, 19 Dec' },
        { sign: '+', text: 'Relay’s side is ready: route, nginx, token' },
      ],
      body: ['Relay’s request log, kept since 12 December, shows <strong>zero POSTs</strong> to the RCS webhook path; the one hit is our own test on 19 December. Airtel has never called us, because nobody has asked it to: its document says webhooks are registered by emailing IQ service support, and that email has not been sent.',
        'Relay’s side is ready: the route, nginx and the token exist, and both bots carry their Airtel agent IDs. Our two live test sends remain “accepted” and will expire and be refunded.'],
      idea: 'The biggest launch blocker costs one email. Send it first.',
      refs: ['documentation/airtel/launch-readiness-2026-12-21.md', 'internal/api/carrier_webhooks.go::Server.mountCarrierWebhookRoutes', 'deploy/nginx/relay-api.conf'] },

    { title: 'The checklist that proves a webhook works', short: 'Checklist', tag: 'Insight',
      show: ['cust', 'relay', 'nginx', 'carrier', 'owner', 'disk', 'pg', 'ch', 'dev'],
      focus: ['owner', 'nginx', 'dev'], hot: ['nginx'],
      stats: { step: 'prove it', who: 'owner, then dev', airtel: { v: 'step 1 open', tone: 'bad' } },
      flows: [
        { path: ['owner', 'carrier'], kind: 'msg', n: 1 },
        { path: ['carrier', 'nginx', 'relay'], kind: 'dlr', n: 1, delay: 0.8 },
        { path: ['relay', 'disk', 'pg'], kind: 'money', n: 1, delay: 1.4 },
        { path: ['dev', 'ch'], kind: 'ok', n: 1, delay: 1.8 },
      ],
      pills: [
        { at: 'owner', text: '1. request, privately', icon: 'mail' },
        { at: 'dev', text: '3. POST answered 200', icon: 'check', small: true },
        { at: 'pg', text: '4. test reaches delivered', icon: 'wallet', small: true },
      ],
      changed: [
        { sign: '+', text: 'Ask: all events, source IPs, retry policy' },
        { sign: '+', text: 'Prove: POST 200, then one test delivered' },
        { sign: '+', text: 'Then: IP allowlist; watch on launch day' },
      ],
      body: ['<strong>1.</strong> Send the request privately: the full address, the customer ID, the sub-account and both agent IDs; ask for every event (sent, delivered, read, replies, template decisions, billing category, both expiry events, internal error). <strong>2.</strong> Ask for their source addresses, retry policy, whether events repeat, and the rate at 10 crore a day.',
        '<strong>3.</strong> When they confirm, find POSTs answered 200 in <code>server_log</code>. <strong>4.</strong> Send one transactional test to the test handset; it must reach “delivered”, with the webhook’s message ID matching the send’s. <strong>5.</strong> Set the IP allowlist. <strong>6.</strong> On the day, watch delivered against accepted.'],
      idea: 'A webhook is proven by one real message turning “delivered”, not by a reply saying “done”.',
      refs: ['documentation/airtel/launch-readiness-2026-12-21.md', 'internal/connector/rcs_webhook.go::ParseAirtelWebhook', 'internal/api/carrier_webhooks.go::Server.queueRCSDelivery'] },
  ],
});
