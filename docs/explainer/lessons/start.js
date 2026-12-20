/* Chapter "Start here", isometric. Text is the fact-checked chapter in ../lessons/start.js;
   the scenes are laid out for the isometric floor described in CONTRACT.md.

   Screen x grows with gx - gy, screen y with gx + gy: [0, 11] is the far left, [11, 0] the
   far right, [0, 0] the top and [11, 11] the bottom. */

/* Relay at a glance: the whole system on one floor, laid out on a 4-tile grid.

     in         customers [-0.5,6] → nginx [3.5,6] → control-api [8,6]; operators [3.5,1.5] drop into nginx
     out        control-api → carrier mast [8,2] → phone [12,2] ← RCS vendor [12,6] ← control-api
     front row  Postgres [1.5,11.5]  ClickHouse [6,11.5]  Redis [10,11.5]  Disk [13.3,11.5]

   The four stores hang off one bus that leaves control-api straight down (gx 8) and runs along
   the front (gy 13.3), so no wire passes behind a store and every callout keeps a clear spot. */
RELAY.lesson({
  id: 'at-a-glance', chapter: 'start', order: 1, title: 'Relay at a glance', minutes: 6, level: 'Beginner',
  summary: 'What Relay is for, the pieces it is made of, and which job each piece does.',
  learn: [
    { text: 'What Relay promises a customer', at: 0 },
    { text: 'Why the whole backend is one Go process', at: 2 },
    { text: 'What each of the four datastores holds', at: 4 },
    { text: 'Where carriers and receipts come in', at: 6 },
  ],
  stats: [
    { id: 'proc', label: 'Processes', icon: 'cpu' },
    { id: 'stores', label: 'Datastores', icon: 'database' },
    { id: 'ch', label: 'Channels', icon: 'message' },
  ],

  scene: {
    label: 'Relay components',
    nodes: [
      { id: 'customer', kind: 'crowd', at: [-0.5, 6], tone: 'mint', count: 12, label: 'Customers', sub: 'dashboard or API' },
      { id: 'operator', kind: 'block', at: [3.5, 1.5], tone: 'slate', icon: 'user', label: 'Operators', sub: 'platform staff', size: 1.6, height: 0.9 },
      { id: 'nginx', kind: 'block', at: [3.5, 6], tone: 'sand', icon: 'shield', label: 'nginx', sub: 'TLS, :443' },
      { id: 'api', kind: 'block', at: [8, 6], tone: 'blue', icon: 'cpu', label: 'control-api', sub: 'one Go process', size: 2.4, height: 1.4 },
      { id: 'carrier', kind: 'tower', at: [8, 2], tone: 'orange', icon: 'antenna', label: 'Carrier\nSMSC', sub: 'SMPP binds' },
      { id: 'handset', kind: 'phone', at: [12, 2], tone: 'mint', label: 'Phone', sub: 'handset' },
      { id: 'rcsvendor', kind: 'block', at: [12, 6], tone: 'orange', icon: 'cloud', label: 'RCS vendor', sub: 'vendor APIs', size: 1.8 },
      { id: 'pg', kind: 'db', at: [1.5, 11.5], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'money, config' },
      { id: 'ch', kind: 'db', at: [6, 11.5], tone: 'orange', icon: 'layers', label: 'ClickHouse', sub: 'messages' },
      { id: 'redis', kind: 'db', at: [10, 11.5], tone: 'rose', icon: 'gauge', label: 'Redis', sub: 'limits, bans' },
      { id: 'disk', kind: 'disk', at: [13.3, 11.5], tone: 'sand', icon: 'disk', label: 'Disk', sub: 'journals' },
    ],
    wires: [
      { id: 'w-customer-nginx', from: 'customer', to: 'nginx', via: [] },
      { id: 'w-operator-nginx', from: 'operator', to: 'nginx', via: [] },
      { id: 'w-nginx-api', from: 'nginx', to: 'api', via: [] },
      { id: 'w-api-carrier', from: 'api', to: 'carrier', via: [] },
      { id: 'w-api-rcs', from: 'api', to: 'rcsvendor', via: [] },
      { id: 'w-carrier-handset', from: 'carrier', to: 'handset', via: [], dash: true },
      { id: 'w-rcs-handset', from: 'rcsvendor', to: 'handset', via: [], dash: true },
      { id: 'w-api-pg', from: 'api', to: 'pg', via: [[8, 13.3], [1.5, 13.3]] },
      { id: 'w-api-ch', from: 'api', to: 'ch', via: [[8, 13.3], [6, 13.3]] },
      { id: 'w-api-redis', from: 'api', to: 'redis', via: [[8, 13.3], [10, 13.3]], dash: true },
      { id: 'w-api-disk', from: 'api', to: 'disk', via: [[8, 13.3], [13.3, 13.3]] },
    ],
    lanes: [],
  },

  steps: [
    { title: 'A business wants to reach its customers', short: 'The job', tag: 'Problem',
      show: ['customer', 'handset'],
      focus: ['customer', 'handset'],
      stats: { proc: '?', stores: '?', ch: '?' },
      pills: [
        { at: 'customer', text: 'OTP, order shipped, sale', icon: 'message' },
        { at: 'handset', text: 'kept only if delivered', icon: 'coin' },
      ],
      changed: [
        { sign: '+', text: 'A tenant needs messages to reach phones in India' },
        { sign: '+', text: 'Relay does that for many tenants at once' },
      ],
      body: ['A bank sends an OTP, a shop sends “your order shipped”, a brand runs a festive campaign. Each of them, a <span class="term">tenant</span>, needs messages to reach phones in India: fast, legally, and with proof that they arrived.',
        'Relay is the backend that does that for many tenants at once. It never charges for a message that did not arrive.'],
      idea: '“Sent” means a carrier accepted the message, or took it without answering in time. “Delivered” means the handset confirmed it. Relay only keeps the money for the second.' },

    { title: 'The front door', short: 'nginx', tag: 'How it works',
      show: ['customer', 'operator', 'nginx', 'api', 'handset'],
      focus: ['customer', 'operator', 'nginx'], hot: ['nginx'],
      flows: [
        { path: ['customer', 'nginx'], kind: 'msg', n: 2 },
        { path: ['operator', 'nginx'], kind: 'msg', n: 1, delay: 0.5 },
      ],
      pills: [
        { at: 'nginx', text: 'TLS ends, then :8080', icon: 'lock' },
        { at: 'operator', text: 'operator console', icon: 'settings' },
        { at: 'customer', text: 'dashboard or API key', icon: 'key' },
      ],
      changed: [
        { sign: '+', text: 'Customers and operators reach one public address' },
        { sign: '+', text: 'nginx ends TLS, passes to 127.0.0.1:8080' },
      ],
      body: ['Two kinds of people use Relay. <span class="term">Customers</span> use the dashboard or call the API with a key. <span class="term">Operators</span>, the platform staff, use the operator console.',
        'Both reach the same public address through nginx, which ends TLS and passes the request to the API on 127.0.0.1:8080.'],
      refs: ['deploy/nginx/relay-api.conf', 'deploy/docker-compose.yml'] },

    { title: 'One process does the work', short: 'control-api', tag: 'Key idea',
      show: ['customer', 'operator', 'nginx', 'api', 'handset'],
      focus: ['nginx', 'api'], hot: ['api'],
      stats: { proc: '1' },
      flows: [{ path: ['customer', 'nginx', 'api'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'api', text: 'cmd/control-api', icon: 'code' },
        { at: 'api', text: 'no hop: accept → hold', icon: 'bolt' },
      ],
      changed: [
        { sign: '+', text: 'API, pipeline, binds and workers: one binary' },
        { sign: '~', text: 'main.go wires it all, in an order that matters' },
      ],
      body: ['The HTTP API, the send pipeline, the SMPP binds, the RCS gateways, settlement and every background worker run inside one Go binary, <code>cmd/control-api</code>.',
        'Its <code>main.go</code> is where everything is wired together, in an order that matters. Read it first when you join.'],
      idea: 'One process means no network hop between “accept the message” and “hold the money”. Relay scales by making that process fast, not by splitting it.',
      refs: ['cmd/control-api/main.go::run', 'internal/api/server.go::Server', 'internal/api/server.go::NewRouter'] },

    { title: 'Out to the carriers', short: 'Carriers', tag: 'How it works',
      show: ['customer', 'operator', 'nginx', 'api', 'carrier', 'rcsvendor', 'handset'],
      focus: ['api', 'carrier', 'rcsvendor', 'handset'], hot: ['carrier'],
      stats: { ch: 'SMS, RCS, WhatsApp, email' },
      flows: [
        { path: ['api', 'carrier', 'handset'], kind: 'msg', n: 3 },
        { path: ['api', 'rcsvendor'], kind: 'msg', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'carrier', text: 'SMPP bind, long-lived', icon: 'antenna' },
        { at: 'rcsvendor', text: 'RCS vendor APIs', icon: 'cloud' },
        { at: 'api', text: 'WhatsApp, email: fakes', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'SMS over SMPP binds to each operator’s SMSC' },
        { sign: '+', text: 'RCS through vendor APIs' },
        { sign: '~', text: 'WhatsApp and email: fake providers today' },
      ],
      body: ['SMS leaves over <span class="term">SMPP binds</span>: long-lived TCP sessions to each mobile operator’s SMSC. RCS leaves through vendor APIs: Airtel IQ, Vi RBM, Jio JBM, Google RBM and Trustsignal.',
        'WhatsApp (Meta Cloud API) and email (SES) sit behind the same interface, but only fake providers are wired in today.'],
      refs: ['internal/connector/connector.go::Connector'] },

    { title: 'Four places data lives', short: 'Datastores', tag: 'Key idea',
      show: ['customer', 'operator', 'nginx', 'api', 'carrier', 'rcsvendor', 'handset', 'pg', 'ch', 'redis', 'disk'],
      focus: ['api', 'pg', 'ch', 'redis', 'disk'],
      stats: { stores: '4' },
      flows: [
        { path: ['api', 'pg'], kind: 'money', n: 2 },
        { path: ['api', 'ch'], kind: 'ok', n: 3 },
        { path: ['api', 'redis'], kind: 'ok', n: 2 },
        { path: ['api', 'disk'], kind: 'ok', n: 2 },
      ],
      pills: [
        { at: 'pg', text: 'system of record', icon: 'wallet' },
        { at: 'redis', text: 'optional', icon: 'gauge' },
        { at: 'disk', text: 'fsync before ack', icon: 'disk' },
      ],
      changed: [
        { sign: '+', text: 'Postgres: money and configuration, row-level security' },
        { sign: '+', text: 'ClickHouse: every message version and its events' },
        { sign: '+', text: 'Redis: limits and bans; disk: the journals' },
      ],
      body: ['<span class="term">Postgres</span> holds money and configuration. Tenant tables carry row-level security, so one tenant’s transaction cannot read another’s rows. A few operator-managed tables, such as negotiated rates, are scoped by an explicit <code>tenant_id</code> in the query instead.',
        '<span class="term">ClickHouse</span> holds the messages themselves and their events, at volume. <span class="term">Redis</span> holds limits, bans and live-update fan-out, and Relay keeps sending if it is down. <span class="term">Disk</span> holds the journals that make a crash lose nothing.'],
      refs: ['internal/store/pool.go::WithTenant', 'internal/store/hotcache.go::HotCache'] },

    { title: 'The customer is answered early', short: 'Answer', tag: 'How it works',
      show: ['customer', 'operator', 'nginx', 'api', 'carrier', 'rcsvendor', 'handset', 'pg', 'ch', 'redis', 'disk'],
      focus: ['customer', 'nginx', 'api', 'pg', 'ch', 'disk'], hot: ['disk'],
      flows: [
        { path: ['customer', 'nginx', 'api'], kind: 'msg', n: 1, once: true },
        { path: ['api', 'disk'], kind: 'ok', n: 1, once: true, delay: 1.3 },
        { path: ['api', 'pg'], kind: 'money', n: 1, once: true, delay: 1.8 },
        { path: ['api', 'nginx', 'customer'], kind: 'ok', n: 1, once: true, delay: 2.4 },
        { path: ['api', 'ch'], kind: 'ok', n: 1, once: true, delay: 3 },
      ],
      pills: [
        { at: 'customer', text: '202 queued', icon: 'check', tone: 'green' },
        { at: 'disk', text: 'send journal, fsync', icon: 'disk' },
        { at: 'ch', text: 'written after the 202', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'Checked, journaled, price held, then 202' },
        { sign: '~', text: 'ClickHouse row and carrier after the answer' },
        { sign: '~', text: 'Campaign pages: same steps, no journal' },
      ],
      body: ['When an API send arrives, Relay checks it, fsyncs it to the send journal on disk, and holds the price from the wallet in Postgres. Only then does it answer the customer: <code>202</code>, status <code>queued</code>.',
        'Writing the message row to ClickHouse and talking to the carrier both happen after the answer, side by side. If the process dies in between, the journal brings the batch back on restart. Campaign pages run the same steps synchronously, without the journal.'],
      refs: ['internal/sending/service.go::Service.Send', 'internal/sending/send_journal.go::SendJournal'] },

    { title: 'Proof comes back as a receipt', short: 'Receipts', tag: 'How it works',
      show: ['customer', 'nginx', 'api', 'carrier', 'rcsvendor', 'handset', 'pg', 'ch', 'redis', 'disk'],
      focus: ['handset', 'carrier', 'api', 'ch', 'pg', 'disk'], hot: ['api'],
      flows: [
        { path: ['handset', 'carrier', 'api'], kind: 'dlr', n: 3 },
        { path: ['api', 'disk'], kind: 'dlr', n: 2, delay: 0.8 },
        { path: ['api', 'ch'], kind: 'ok', n: 2, delay: 1.2 },
        { path: ['api', 'pg'], kind: 'money', n: 1, delay: 1.4 },
      ],
      pills: [
        { at: 'disk', text: 'receipt log, then ack', icon: 'receipt' },
        { at: 'api', text: 'settler: keep or refund', icon: 'wallet' },
        { at: 'handset', text: 'none in 48 h: expired', icon: 'hourglass', warn: true },
      ],
      changed: [
        { sign: '+', text: 'SMS receipt written to disk, then acknowledged' },
        { sign: '+', text: 'Settler: delivered keeps, undelivered refunds' },
        { sign: '+', text: 'Reconciler: no receipt in 48 h, expired' },
      ],
      body: ['When the handset gets the message, the carrier sends a <span class="term">delivery receipt</span>. An SMS receipt is written to the receipt log on disk before it is acknowledged; RCS and WhatsApp receipts arrive as webhooks and are applied directly. Then the settler marks the message <code>delivered</code> and keeps the charge, or <code>undelivered</code> and refunds it.',
        'If no receipt comes within the 48-hour validity window, the reconciler, which sweeps every 15 minutes, marks the message <code>expired</code> and refunds it.'],
      refs: ['internal/sending/receipt_log.go::ReceiptLog', 'internal/sending/settler.go::Settler', 'internal/sending/reconciler.go::DefaultValidityWindow=48*time.Hour'] },
  ],
});

/* A customer's first message: two lines of records, read like two lines of text, 4 tiles apart.

     operators' desk [6,0.5], 13 tiles long, dashed drops to the four records it decides
     line 1   customer [0,12.5] → account [0,8.5] → DLT entity [0,4.5] → sender [4,4.5] → template [8,4.5] → wallet [12,4.5]
     lane     "about ten things, in order" [2.4..9.6, 8.5], between the lines
     line 2   customer [0,12.5] → API key [4,12.5] → first send [8,12.5] → phone [12,12.5] → report [12,8.5]

   The scene builds up record by record; step 1 shows the whole map first. */
RELAY.lesson({
  id: 'first-message', chapter: 'onboarding', order: 2, title: 'A customer’s first message', minutes: 9, level: 'Beginner',
  summary: 'Everything that has to exist before one SMS can legally leave for an Indian phone, in the order a new customer builds it.',
  learn: [
    { text: 'What signing up creates, and what it does not unlock', at: 1 },
    { text: 'Why India needs a DLT entity, header and template first', at: 2 },
    { text: 'Who approves what: the customer files, the operator decides', at: 3 },
    { text: 'How the wallet and the API key complete the set', at: 5 },
    { text: 'Which refusal you get when a step is skipped', at: 9 },
  ],
  stats: [
    { id: 'stage', label: 'Stage', icon: 'list' },
    { id: 'who', label: 'Who acts', icon: 'user' },
    { id: 'can', label: 'Can send?', icon: 'send' },
  ],

  scene: {
    label: 'Onboarding: from signup to the first delivered message',
    nodes: [
      { id: 'customer', kind: 'crowd', at: [0, 12.5], tone: 'mint', count: 4, size: [2, 2], label: 'Customer', sub: 'owner, dashboard' },
      { id: 'operator', kind: 'crowd', at: [6, 0.5], tone: 'slate', count: 7, size: [13, 1.6], label: 'Operators', sub: 'approve and fund' },
      { id: 'acct', kind: 'block', at: [0, 8.5], tone: 'sand', icon: 'building', label: 'Account', sub: 'tenant + owner', size: 1.8, height: 0.9 },
      { id: 'dlt', kind: 'block', at: [0, 4.5], tone: 'violet', icon: 'shield', label: 'DLT entity', sub: 'PE, then TM', size: 1.8, height: 0.9 },
      { id: 'senderid', kind: 'block', at: [4, 4.5], tone: 'violet', icon: 'tag', label: 'Sender ID', sub: 'six-char header', size: 1.8, height: 0.9 },
      { id: 'tmpl', kind: 'block', at: [8, 4.5], tone: 'violet', icon: 'list', label: 'Template', sub: 'DLT template', size: 1.8, height: 0.9 },
      { id: 'wallet', kind: 'block', at: [12, 4.5], tone: 'green', icon: 'wallet', label: 'Wallet', sub: 'credited', size: 1.8, height: 0.9 },
      { id: 'key', kind: 'block', at: [4, 12.5], tone: 'green', icon: 'key', label: 'API key', sub: 'sk_live_, sk_test_', size: 1.8, height: 0.9 },
      { id: 'send', kind: 'block', at: [8, 12.5], tone: 'blue', icon: 'send', label: 'First send', sub: 'POST /v1/messages' },
      { id: 'handset', kind: 'phone', at: [12, 12.5], tone: 'mint', label: 'Phone', sub: 'India' },
      { id: 'report', kind: 'block', at: [12, 8.5], tone: 'slate', icon: 'receipt', label: 'Report', sub: 'log, webhook, SSE', size: 1.8, height: 0.9 },
    ],
    wires: [
      { id: 'w-customer-acct', from: 'customer', to: 'acct', via: [] },
      { id: 'w-acct-dlt', from: 'acct', to: 'dlt', via: [] },
      { id: 'w-dlt-sender', from: 'dlt', to: 'senderid', via: [] },
      { id: 'w-sender-tmpl', from: 'senderid', to: 'tmpl', via: [] },
      { id: 'w-tmpl-wallet', from: 'tmpl', to: 'wallet', via: [] },
      { id: 'w-op-dlt', from: 'operator', to: 'dlt', via: [[0, 0.5]], dash: true },
      { id: 'w-op-sender', from: 'operator', to: 'senderid', via: [[4, 0.5]], dash: true },
      { id: 'w-op-tmpl', from: 'operator', to: 'tmpl', via: [[8, 0.5]], dash: true },
      { id: 'w-op-wallet', from: 'operator', to: 'wallet', via: [[12, 0.5]], dash: true },
      { id: 'w-customer-key', from: 'customer', to: 'key', via: [] },
      { id: 'w-key-send', from: 'key', to: 'send', via: [] },
      { id: 'w-send-handset', from: 'send', to: 'handset', via: [] },
      { id: 'w-handset-report', from: 'handset', to: 'report', via: [] },
    ],
    lanes: [
      { id: 'checklist', from: [2.4, 8.5], to: [9.6, 8.5], label: 'about ten things, in order' },
    ],
  },

  steps: [
    { title: 'A new customer wants to send one OTP', short: 'The goal', tag: 'Problem',
      show: ['customer', 'operator', 'acct', 'dlt', 'senderid', 'tmpl', 'wallet', 'key', 'send', 'handset', 'report', 'checklist'],
      focus: ['customer', 'handset', 'checklist'],
      stats: { stage: 'Nothing yet', who: 'Customer', can: { v: 'No', tone: 'bad' } },
      flows: [
        { path: ['customer', 'acct', 'dlt', 'senderid', 'tmpl', 'wallet'], kind: 'msg', n: 1 },
        { path: ['customer', 'key', 'send', 'handset'], kind: 'msg', n: 1, delay: 1.6 },
      ],
      pills: [
        { at: 'customer', text: 'the customer files', icon: 'user' },
        { at: [5.25, 6.25, 0], text: 'the operator approves', icon: 'check' },
        { at: 'send', text: 'skip one: refused', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'A shop wants to text one login code' },
        { sign: '+', text: 'About ten records, built in order' },
        { sign: '~', text: 'Two parties: customer files, operator approves' },
      ],
      body: ['A shop signs up and wants to text a login code to a customer in India. It sounds like one API call. It is about ten things, built in order, and two parties take part: the <span class="term">customer</span> files, the <span class="term">operator</span> (platform staff) approves.',
        'Every box in this picture must exist before the packet can reach the handset. Skip one and the send is refused, with a code that names what is missing.'],
      idea: 'Relay refuses early and says why, rather than letting a carrier drop the message silently later.' },

    { title: 'Sign up and confirm the email', short: 'Sign up', tag: 'How it works',
      show: ['customer', 'acct', 'handset', 'checklist'],
      focus: ['customer', 'acct'], hot: ['acct'],
      stats: { stage: 'Account', who: 'Customer' },
      flows: [{ path: ['customer', 'acct'], kind: 'msg', n: 1, once: true }],
      pills: [
        { at: 'acct', text: 'tenant + owner row', icon: 'building' },
        { at: 'customer', text: 'link sent at signup', icon: 'mail' },
      ],
      changed: [
        { sign: '+', text: 'Tenant and owner created in one call' },
        { sign: '+', text: 'Verification email sent at signup' },
        { sign: '~', text: 'Confirming it does not unlock sending' },
      ],
      body: ['<code>Signup</code> takes a name, an organisation, an email, a password of at least 8 characters and a country. A country Relay does not operate in is refused: such a tenant could never get a sender approved, and there is no tenant-delete. When <code>SIGNUP_INVITE_CODE</code> is set, an <code>X-Invite-Code</code> header is required too.',
        'One call creates the tenant and its owner, emails the verification link and returns a session. The email goes out at signup because new customers once found an empty inbox and reported “your email is broken”.',
        'Confirming the email is a checklist item. It does not unlock sending.'],
      refs: ['internal/api/auth.go::Server.Signup', 'internal/api/auth.go::minPasswordLen=8', 'internal/store/auth.go::CreateTenantWithOwner', 'internal/api/account.go::Server.ConfirmVerificationEmail', 'internal/api/account.go::Server.ResendVerificationEmail'] },

    { title: 'Register the business with DLT', short: 'DLT entity', tag: 'How it works',
      show: ['customer', 'acct', 'handset', 'checklist', 'operator', 'dlt'],
      focus: ['customer', 'acct', 'dlt', 'operator'], hot: ['dlt'],
      stats: { stage: 'DLT entity', who: 'Customer, then operator' },
      flows: [
        { path: ['customer', 'acct', 'dlt'], kind: 'msg', n: 1, once: true },
        { path: ['operator', 'dlt'], kind: 'ok', n: 1, once: true, delay: 1.4 },
      ],
      pills: [
        { at: 'dlt', text: 'needs both approved', icon: 'shield' },
        { at: 'customer', text: 'files on /compliance', icon: 'list' },
        { at: 'operator', text: 'approves both', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'Principal entity: legal name, PAN, type, email' },
        { sign: '+', text: 'Telemarketer mapping, confirmed after the entity' },
        { sign: '~', text: 'The operator approves both from the queue' },
      ],
      body: ['India’s regulator, TRAI, requires every commercial SMS to trace back to a registered business on the <span class="term">DLT</span> platform. On <code>/compliance</code> the customer files the <b>principal entity</b> (legal name, PAN, entity type, contact email), then the <b>telemarketer mapping</b>. The mapping has no fields: the customer confirms that the platform’s telemarketer id is attached on their DLT portal.',
        'Order is data on each registration object. Filing the mapping first answers “Register Principal entity (PE/RTM) first.”; while the entity is pending it answers “… must be approved first — it is currently pending.” The operator approves both from the approvals queue.'],
      idea: 'At send time the gate asks one question: are all entity registrations for this country approved? If not, the code is entity_not_registered.',
      refs: ['internal/api/registrations.go::Server.CreateRegistration', 'internal/api/operator.go::Server.ApproveRegistrationItem', 'internal/store/compliance.go::CachedEntityRegistered'] },

    { title: 'Register a sender header', short: 'Sender ID', tag: 'How it works',
      show: ['customer', 'acct', 'handset', 'checklist', 'operator', 'dlt', 'senderid'],
      focus: ['customer', 'acct', 'dlt', 'senderid', 'operator'], hot: ['senderid'],
      stats: { stage: 'Sender ID' },
      flows: [
        { path: ['customer', 'acct', 'dlt', 'senderid'], kind: 'msg', n: 1, once: true },
        { path: ['operator', 'senderid'], kind: 'ok', n: 1, once: true, delay: 1.6 },
      ],
      pills: [
        { at: 'senderid', text: 'e.g. SHOPIN', icon: 'tag' },
        { at: 'operator', text: 'approves the sender', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'Six letters or digits, shape checked' },
        { sign: '~', text: 'DLT header id stored exactly as typed' },
        { sign: '+', text: 'An operator approves the sender' },
      ],
      body: ['The <span class="term">header</span> is the name a phone shows as the sender. In India it is exactly six letters or digits, issued on the customer’s DLT portal. <code>CreateSenderId</code> checks that shape because a header like “a b!@#$%” once sat in review looking like a real submission.',
        'Relay stores the DLT header id exactly as typed: it is the record, never the issuer. The header’s type (transactional, promotional, service) is declared on the DLT header registration. An operator then approves the sender.'],
      refs: ['internal/api/senders.go::Server.CreateSenderId', 'internal/domain/compliance/india.go::indiaHeaderPattern', 'internal/api/operator.go::Server.ApproveSenderItem'] },

    { title: 'Register the message template', short: 'Template', tag: 'How it works',
      show: ['customer', 'acct', 'handset', 'checklist', 'operator', 'dlt', 'senderid', 'tmpl'],
      focus: ['customer', 'senderid', 'tmpl', 'operator'], hot: ['tmpl'],
      stats: { stage: 'Template' },
      flows: [
        { path: ['customer', 'acct', 'dlt', 'senderid', 'tmpl'], kind: 'msg', n: 1, once: true },
        { path: ['operator', 'tmpl'], kind: 'ok', n: 1, once: true, delay: 1.8 },
      ],
      pills: [
        { at: 'tmpl', text: 'Your code is {#var#}', icon: 'message' },
        { at: 'senderid', text: 'channel, country from it', icon: 'link', small: true },
        { at: 'operator', text: 'approves the template', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'Template with its DLT category, id optional' },
        { sign: '~', text: 'Channel and country inherited from its sender' },
        { sign: '~', text: 'No DLT id: 202 queued, refused at the bind' },
      ],
      body: ['India also requires every SMS body to match a template registered on DLT. The customer creates it on <code>/templates/new</code> with its DLT category and, optionally, its DLT template id. It inherits channel and country from its sender, so it cannot claim a country its sender does not send to.',
        'The operator approves it. At send time the body must match the approved text and every variable must be filled. The gate does not check DLT ids: today a template without one is answered 202 queued, then refused at the bind as <code>dlt_ids_missing</code> and refunded.'],
      refs: ['internal/api/templates.go::Server.CreateTemplate', 'internal/api/operator.go::Server.ApproveTemplateItem', 'internal/sending/service.go::RegisteredTemplateRequired'] },

    { title: 'Put money in the wallet', short: 'Wallet', tag: 'How it works',
      show: ['customer', 'acct', 'handset', 'checklist', 'operator', 'dlt', 'senderid', 'tmpl', 'wallet'],
      focus: ['operator', 'wallet'], hot: ['wallet'],
      stats: { stage: 'Wallet', who: 'Operator (admin)' },
      flows: [{ path: ['operator', 'wallet'], kind: 'money', n: 2 }],
      pills: [
        { at: 'wallet', text: 'topup ledger row', icon: 'coin' },
        { at: [13.5, 6.5, 0], text: 'Issue credit + invoice', icon: 'receipt' },
        { at: 'wallet', text: 'card top-up: refused', icon: 'x', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'An operator admin credits the wallet' },
        { sign: '+', text: 'Invoice for it plus GST, due at month end' },
        { sign: '~', text: 'Self top-up by card refuses: no gateway' },
      ],
      body: ['Every message is paid for before it leaves, so the wallet needs a balance. Today an operator admin adds it as credit on account: “Issue credit” (<code>CreditTenantWallet</code>) credits the amount and raises an invoice for it plus GST, due at month end, after a credit-limit check.',
        'The reference is the operator’s own, 6 to 64 characters. <code>operator-admin credit-wallet</code> does the same from the server.',
        'Self top-up by card exists in the API but refuses without a real payment gateway. It used to accept any amount, so a stranger could fund their own wallet for nothing: a go-live blocker reported on 21 Aug 2026.'],
      refs: ['internal/api/postpaid.go::Server.CreditTenantWallet', 'cmd/operator-admin/main.go::creditWallet', 'internal/api/wallet.go::Server.TopUpWallet'] },

    { title: 'Create an API key', short: 'API key', tag: 'How it works',
      show: ['customer', 'acct', 'handset', 'checklist', 'operator', 'dlt', 'senderid', 'tmpl', 'wallet', 'key'],
      focus: ['customer', 'wallet', 'key'], hot: ['key'],
      stats: { stage: 'API key', who: 'Owner or admin' },
      flows: [{ path: ['customer', 'key'], kind: 'ok', n: 1, once: true }],
      pills: [
        { at: 'key', text: 'shown once', icon: 'eye' },
        { at: 'key', text: 'only its SHA-256 kept', icon: 'lock' },
        { at: 'customer', text: 'owner or admin only', icon: 'user' },
      ],
      changed: [
        { sign: '+', text: 'sk_live_ or sk_test_ plus 32 random bytes' },
        { sign: '~', text: 'Relay keeps only the SHA-256 hash' },
        { sign: '~', text: 'The handler checks the role itself' },
      ],
      body: ['On <code>/developer/api-keys</code> an owner or admin mints a key: <code>sk_live_</code> or <code>sk_test_</code> followed by 32 random bytes, base64url-encoded. Relay keeps only its SHA-256 hash. A member once minted a live key because only the frontend hid the button; the handler now checks the role itself.',
        'A key carries <span class="term">scopes</span> (<code>send:sms</code>, <code>read:messages</code>…) and can be pinned to an IP allowlist per environment. The operator must also switch the channel on for this tenant.'],
      refs: ['internal/api/developer.go::Server.CreateApiKey', 'internal/store/developer.go::generateSecret', 'internal/api/channels.go::Server.channelDisposition'] },

    { title: 'The first send', short: 'First send', tag: 'How it works',
      show: ['customer', 'acct', 'handset', 'checklist', 'operator', 'dlt', 'senderid', 'tmpl', 'wallet', 'key', 'send'],
      focus: ['key', 'send', 'handset'], hot: ['send'],
      stats: { stage: 'Sending', who: 'Customer’s server', can: { v: 'Yes', tone: 'good' } },
      flows: [{ path: ['customer', 'key', 'send', 'handset'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'send', text: '202 queued', icon: 'check', tone: 'green' },
        { at: 'handset', text: 'DLT entity + template id', icon: 'shield' },
        { at: 'send', text: 'missing: dlt_ids_missing', icon: 'x', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'POST /v1/messages with the key' },
        { sign: '+', text: 'Every step checked, price held, 202 queued' },
        { sign: '~', text: 'Leaves over an SMPP bind with both DLT ids' },
      ],
      body: ['The customer’s server calls <code>POST /v1/messages</code> with the key, a sender id, a template id, the number and the text. Relay checks every step above in one pass, holds the price from the wallet, and answers <code>202</code> with status <code>queued</code>.',
        'The message then leaves over an SMPP bind to the operator, carrying the DLT entity id and template id India requires. If either is missing, the bind refuses it as <code>dlt_ids_missing</code> and the hold is refunded.'],
      refs: ['internal/api/messages.go::Server.SendMessage', 'internal/sending/service.go::Service.Send', 'internal/sending/service.go::Service.dltIDs'] },

    { title: 'Delivered, and reported', short: 'Report', tag: 'How it works',
      show: ['customer', 'acct', 'handset', 'checklist', 'operator', 'dlt', 'senderid', 'tmpl', 'wallet', 'key', 'send', 'report'],
      focus: ['handset', 'report', 'send'], hot: ['report'],
      stats: { stage: 'Delivered' },
      flows: [{ path: ['handset', 'report'], kind: 'dlr', n: 2 }],
      pills: [
        { at: 'report', text: 'charge kept', icon: 'coin', tone: 'green' },
        { at: 'handset', text: 'delivery receipt', icon: 'receipt' },
      ],
      changed: [
        { sign: '+', text: 'Receipt marks it delivered; the charge is kept' },
        { sign: '~', text: 'Any other ending refunds it' },
        { sign: '+', text: 'Message log, signed webhook, live stream' },
      ],
      body: ['When the phone confirms, the operator sends a delivery receipt. Relay marks the message <code>delivered</code> and keeps the charge; any other ending refunds it.',
        'The customer sees the result three ways: the message log (<code>GET /v1/messages</code>), a signed webhook such as <code>message.delivered</code>, and the dashboard’s live stream on <code>/v1/events</code>.'],
      refs: ['internal/sending/settler.go::Settler', 'internal/api/messages.go::Server.ListMessages', 'internal/api/events.go::Server.mountEventRoutes'] },

    { title: 'When a step is skipped', short: 'Skipped step', tag: 'Case',
      show: ['customer', 'acct', 'handset', 'checklist', 'operator', 'dlt', 'senderid', 'tmpl', 'wallet', 'key', 'send', 'report'],
      focus: ['key', 'send', 'dlt', 'senderid', 'tmpl', 'wallet'], hot: ['send'],
      stats: { can: { v: 'Refused', tone: 'bad' } },
      flows: [{ path: ['key', 'send'], kind: 'fail', n: 1, once: true }],
      pills: [
        { at: 'dlt', text: 'entity_not_registered', icon: 'x', warn: true },
        { at: 'senderid', text: 'sender_not_approved', icon: 'x', warn: true },
        { at: 'wallet', text: 'insufficient_balance', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'A code names the missing step' },
        { sign: '~', text: 'Gate refusal: 202 rejected, no money held' },
        { sign: '-', text: 'No API key: 401, never reaches the gate' },
      ],
      body: ['A send that arrives before onboarding is complete gets a code naming the missing step: <code>entity_not_registered</code>, <code>sender_not_approved</code>, <code>registered_template_required</code> or <code>template_not_approved</code>, <code>channel_unavailable</code>, <code>insufficient_balance</code>. Without an API key it never gets that far: 401.',
        'A gate refusal is answered 202 <code>rejected</code>, holds no money and is recorded with its reason. Today a few are not recorded: refusals while planning (unknown sender, no rate, unknown template) and a wallet found short at the hold itself. A corridor with no rate answers 500.'],
      refs: ['internal/domain/messaging/gate.go::Check', 'internal/domain/messaging/gate.go::GateFailureCode'] },

    { title: 'The whole path, start to finish', short: 'Summary', tag: 'Insight',
      show: ['customer', 'acct', 'handset', 'checklist', 'operator', 'dlt', 'senderid', 'tmpl', 'wallet', 'key', 'send', 'report'],
      stats: { stage: 'Live', who: 'Both', can: { v: 'Yes', tone: 'good' } },
      flows: [
        { path: ['customer', 'acct', 'dlt', 'senderid', 'tmpl', 'wallet'], kind: 'msg', n: 2 },
        { path: ['customer', 'key', 'send', 'handset', 'report'], kind: 'msg', n: 2, delay: 1 },
      ],
      pills: [
        { at: 'customer', text: 'files each record', icon: 'user' },
        { at: [9, 6, 0], text: 'approves and funds', icon: 'check' },
        { at: 'send', text: 're-checked every send', icon: 'refresh' },
      ],
      changed: [
        { sign: '~', text: 'Customer files; operator approves and funds' },
        { sign: '+', text: 'The gate re-checks it all on every message' },
        { sign: '~', text: 'A later revoke takes effect within seconds' },
      ],
      body: ['Account, DLT entity, sender header, template, wallet, key, then the send. The customer files each record; the operator approves the regulated ones and funds the wallet.',
        'The send gate re-checks the account, entity, sender, template and balance on every message, so a later change, such as a suspended tenant or a revoked template, takes effect within seconds.'],
      idea: 'Onboarding is not a one-time gate. It is the same rule set the gate applies to every message.' },
  ],
});

/* How a request travels: once round the floor, clockwise, 4 tiles between stations.

     customer [0,13] → nginx [0,9] → prep [0,5] → body [0,1]                 (up the left edge)
       → abuseGuard [4,1] → operator network [8,1] → authenticate [12,1]    (down the top-right edge)
       → viewer guard [12,5.5] → handler [12,10]                            (down the right edge)
       → back to the customer along the front edge (gy 13)                  (the response)
     inside   Redis [4,5] under abuseGuard, Postgres [8,5] fed from authenticate,
              lane "bans: 15 m, 1 h, 4 h, 24 h" across the middle (gy 8.6)

   The request reads left to right over the top; the answer comes home along the bottom. */
RELAY.lesson({
  id: 'request-path', chapter: 'start', order: 3, title: 'How a request travels', minutes: 8, level: 'Intermediate',
  summary: 'From nginx through the middleware chain to a handler and back, and why each check sits where it does.',
  learn: [
    { text: 'What nginx does before Relay sees a request', at: 1 },
    { text: 'The middleware chain, in order, and why that order', at: 2 },
    { text: 'How a session, an API key and an operator are told apart', at: 5 },
    { text: 'How errors come back: one envelope, honest codes', at: 7 },
    { text: 'What a missing scope, a viewer and a flood each get', at: 8 },
  ],
  stats: [
    { id: 'layer', label: 'Layer', icon: 'layers' },
    { id: 'who', label: 'Caller', icon: 'user' },
    { id: 'code', label: 'Answer', icon: 'globe' },
  ],

  scene: {
    label: 'The request path through nginx and the router',
    nodes: [
      { id: 'customer', kind: 'crowd', at: [0, 13], tone: 'mint', count: 10, label: 'Customer', sub: 'HTTPS' },
      { id: 'nginx', kind: 'block', at: [0, 9], tone: 'sand', icon: 'shield', label: 'nginx', sub: '443 → :8080' },
      { id: 'prep', kind: 'block', at: [0, 5], tone: 'blue', icon: 'tag', label: 'Request prep', sub: 'id, real IP, recover' },
      { id: 'body', kind: 'block', at: [0, 1], tone: 'blue', icon: 'filter', label: 'Body + query', sub: 'size cap, enums, log' },
      { id: 'abuse', kind: 'block', at: [4, 1], tone: 'blue', icon: 'ban', label: 'abuseGuard', sub: 'per-minute limits' },
      { id: 'opnet', kind: 'block', at: [8, 1], tone: 'blue', icon: 'lock', label: 'Operator\nnetwork', sub: 'allowlist' },
      { id: 'auth', kind: 'block', at: [12, 1], tone: 'blue', icon: 'key', label: 'authenticate', sub: 'session or API key' },
      { id: 'viewer', kind: 'block', at: [12, 5.5], tone: 'blue', icon: 'eye', label: 'Viewer guard', sub: 'and unknown fields' },
      { id: 'handler', kind: 'block', at: [12, 10], tone: 'blue', icon: 'cpu', label: 'Handler', sub: 'generated or mounted', size: 2.2, height: 1.3 },
      { id: 'redis', kind: 'db', at: [4, 5], tone: 'rose', icon: 'gauge', label: 'Redis', sub: 'counters, bans' },
      { id: 'pg', kind: 'db', at: [8, 5], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'sessions, keys' },
    ],
    wires: [
      { id: 'w-customer-nginx', from: 'customer', to: 'nginx', via: [] },
      { id: 'w-nginx-prep', from: 'nginx', to: 'prep', via: [] },
      { id: 'w-prep-body', from: 'prep', to: 'body', via: [] },
      { id: 'w-body-abuse', from: 'body', to: 'abuse', via: [] },
      { id: 'w-abuse-opnet', from: 'abuse', to: 'opnet', via: [] },
      { id: 'w-opnet-auth', from: 'opnet', to: 'auth', via: [] },
      { id: 'w-auth-viewer', from: 'auth', to: 'viewer', via: [] },
      { id: 'w-viewer-handler', from: 'viewer', to: 'handler', via: [] },
      { id: 'w-handler-customer', from: 'handler', to: 'customer', via: [[12, 13]] },
      { id: 'w-abuse-redis', from: 'abuse', to: 'redis', via: [], dash: true },
      { id: 'w-auth-pg', from: 'auth', to: 'pg', via: [[11.3, 1], [11.3, 3], [8, 3]], dash: true },
    ],
    lanes: [
      { id: 'bans', from: [2.5, 8.6], to: [9, 8.6], label: 'bans: 15 m, 1 h, 4 h, 24 h' },
    ],
  },

  steps: [
    { title: 'Every request needs the same checks', short: 'The problem', tag: 'Problem',
      show: ['customer', 'nginx', 'prep', 'body', 'abuse', 'opnet', 'auth', 'viewer', 'handler'],
      focus: ['customer', 'handler'],
      stats: { layer: '?', who: 'Unknown', code: '–' },
      flows: [{ path: ['customer', 'nginx', 'prep', 'body', 'abuse', 'opnet', 'auth', 'viewer', 'handler', 'customer'], kind: 'msg', n: 1 }],
      pills: [
        { at: 'customer', text: 'well over 100 operations', icon: 'list' },
        { at: 'handler', text: 'the one that forgot', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Size cap, real address, abuse, auth, roles' },
        { sign: '~', text: 'Written once, in a fixed middleware chain' },
      ],
      body: ['Relay serves well over a hundred operations. Each needs a body size cap, a caller address it can trust, abuse limits, authentication and role rules. A check copied into every handler is a check someone forgets in the next one.',
        'So most rules live once, in a fixed chain of middleware that every request passes through before any handler runs.'],
      idea: 'The failure to guard against is the handler that forgot. Middleware makes forgetting impossible.' },

    { title: 'nginx: TLS and the outer brakes', short: 'nginx', tag: 'How it works',
      show: ['customer', 'nginx', 'prep', 'body', 'abuse', 'opnet', 'auth', 'viewer', 'handler'],
      focus: ['customer', 'nginx'], hot: ['nginx'],
      stats: { layer: 'nginx' },
      flows: [{ path: ['customer', 'nginx', 'prep'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'nginx', text: '25 MB max body', icon: 'box' },
        { at: 'nginx', text: 'login: 10/s, burst 20', icon: 'gauge', small: true },
        { at: 'customer', text: 'sk_ keys not throttled', icon: 'key' },
      ],
      changed: [
        { sign: '+', text: 'TLS ends on 443, proxied to 127.0.0.1:8080' },
        { sign: '+', text: '256 idle connections kept open' },
        { sign: '~', text: 'Per-address limits, except API-key requests' },
      ],
      body: ['nginx ends TLS on 443 and proxies to the API on 127.0.0.1:8080, keeping 256 idle connections open so busy traffic needs no new handshake. <code>/v1/dev/</code> and <code>/metrics</code> never leave the server: both answer 403.',
        'Login, signup and password routes are limited to 10 a second per address (burst 20). Other routes get 30 a second (burst 60), except requests carrying an <code>sk_live_</code> or <code>sk_test_</code> key: a customer’s few servers sending crores a day must not be throttled here.'],
      refs: ['deploy/nginx/relay-api.conf::relay_api_by_key', 'deploy/nginx/relay-api.conf::relay_auth', 'deploy/nginx/relay-api.conf::keepalive'] },

    { title: 'Prepare: id, real address, body cap', short: 'Prep', tag: 'How it works',
      show: ['customer', 'nginx', 'prep', 'body', 'abuse', 'opnet', 'auth', 'viewer', 'handler'],
      focus: ['nginx', 'prep', 'body'], hot: ['prep'],
      stats: { layer: 'Router' },
      flows: [{ path: ['nginx', 'prep', 'body'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'body', text: 'JSON ≤ 1 MiB', icon: 'box' },
        { at: 'prep', text: 'real IP: nginx only', icon: 'shield' },
        { at: 'prep', text: 'panic → 500', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '+', text: 'Request id, then the real caller address' },
        { sign: '+', text: 'limitBody: 1 MiB JSON, 32 MiB contact import' },
        { sign: '~', text: 'Bad query enums refused; every request logged' },
      ],
      body: ['The chain starts with a request id, then <code>trustedProxyRealIP</code>: it believes <code>X-Real-IP</code> only from nginx, and the dashboard’s forwarded address only with its secret token. Everything after that counts the real caller, never the proxy. A recoverer turns a panic into a 500.',
        '<code>limitBody</code> caps JSON at 1 MiB (contact import 32 MiB), refusing from Content-Length before reading a byte. Bad enum values in the query string are refused. Every request that gets this far is logged.'],
      refs: ['internal/api/server.go::NewRouter', 'internal/api/client_info.go::Server.trustedProxyRealIP', 'internal/api/body_limit.go::limitBody', 'internal/api/body_limit.go::jsonBodyLimit=1<<20', 'internal/api/body_limit.go::importBodyLimit=32<<20', 'internal/api/query_enums.go::rejectBadEnums', 'internal/api/logging.go::requestLogger'] },

    { title: 'abuseGuard: limits per minute', short: 'Abuse limits', tag: 'How it works',
      show: ['customer', 'nginx', 'prep', 'body', 'abuse', 'opnet', 'auth', 'viewer', 'handler', 'redis'],
      focus: ['body', 'abuse', 'redis'], hot: ['abuse'],
      stats: { layer: 'abuseGuard' },
      flows: [
        { path: ['body', 'abuse'], kind: 'msg', n: 2 },
        { path: ['abuse', 'redis'], kind: 'ok', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'abuse', text: '1,200 / min per IP', icon: 'gauge' },
        { at: 'redis', text: 'down? requests pass', icon: 'check' },
        { at: 'body', text: 'logged first', icon: 'list', small: true },
      ],
      changed: [
        { sign: '+', text: 'Per-minute counters in Redis' },
        { sign: '~', text: 'Over: an address is banned; a key never is' },
        { sign: '~', text: 'Redis down: requests let through' },
      ],
      body: ['It sits after the logger so a refused flood still shows in the logs. Counters live in Redis per clock minute: an address over 1,200 requests is banned; a session over 6,000, or an API key over 3,000,000, is refused but never banned, because a ban on one credential is an outage for one customer.',
        'A request whose API key authenticates is not counted against its address. If Redis is down the guard lets requests through: “a limiter that takes the API down with it is the attack succeeding.” Carrier webhooks and <code>/healthz</code> are exempt.'],
      refs: ['internal/api/abuse_guard.go::Server.abuseGuard', 'internal/api/abuse_guard.go::AbuseLimits', 'internal/platform/config/config.go::Load'] },

    { title: 'Fencing off the operator console', short: 'Operator network', tag: 'How it works',
      show: ['customer', 'nginx', 'prep', 'body', 'abuse', 'opnet', 'auth', 'viewer', 'handler', 'redis'],
      focus: ['abuse', 'opnet', 'auth'], hot: ['opnet'],
      stats: { layer: 'Allowlist' },
      flows: [{ path: ['abuse', 'opnet', 'auth'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'opnet', text: '404, not 403', icon: 'eye' },
        { at: 'auth', text: 'before any login', icon: 'lock' },
        { at: 'opnet', text: 'empty list: open', icon: 'alert', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'Outside OPERATOR_IP_ALLOWLIST: 404' },
        { sign: '~', text: 'Runs before authentication' },
        { sign: '~', text: 'Empty means open to every address' },
      ],
      body: ['When <code>OPERATOR_IP_ALLOWLIST</code> is set, any path under <code>/v1/operator</code> from an address outside it is answered 404, as if it did not exist. A 403 would confirm that an operator console lives at this address, which is exactly what a scan is looking for.',
        'It runs before authentication, so a caller outside the list cannot even attempt an operator login. Empty means open: the example environment file leaves it empty, and then every address can reach the operator login.'],
      refs: ['internal/api/operator_allowlist.go::Server.restrictOperatorNetwork'] },

    { title: 'authenticate: who is calling', short: 'Authenticate', tag: 'Key idea',
      show: ['customer', 'nginx', 'prep', 'body', 'abuse', 'opnet', 'auth', 'viewer', 'handler', 'redis', 'pg'],
      focus: ['opnet', 'auth', 'pg'], hot: ['auth'],
      stats: { layer: 'authenticate', who: 'Session, key or operator' },
      flows: [
        { path: ['opnet', 'auth'], kind: 'msg', n: 2 },
        { path: ['auth', 'pg'], kind: 'ok', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: [10, -0.5, 2], text: 'SHA-256 of the token', icon: 'key' },
        { at: 'pg', text: 'key via 2 s hot cache', icon: 'clock' },
        { at: 'auth', text: 'operator paths: op only', icon: 'lock', small: true },
      ],
      changed: [
        { sign: '+', text: 'Bearer token hashed, resolved three ways' },
        { sign: '~', text: 'sk_live_ or sk_test_: API key; else a session' },
        { sign: '~', text: 'Key: listed route, its scope, IP allowlist' },
      ],
      body: ['The bearer token is hashed with SHA-256 and resolved one of three ways. On <code>/v1/operator</code> paths only operator sessions count, so a tenant token can never pass for an operator. A token starting <code>sk_live_</code> or <code>sk_test_</code> is an API key; anything else is a dashboard session.',
        'A key works only on routes listed in <code>keyRoutes</code>, each with its scope. It is read through the 2-second hot cache, then checked against the tenant’s IP allowlist for that environment. No token means no identity; the handler decides, so login stays reachable.'],
      refs: ['internal/api/identity.go::Server.authenticate', 'internal/domain/auth/credentials.go::HashToken', 'internal/api/key_scopes.go::keyRoutes', 'internal/store/hotcache.go::CachedAPIKey', 'internal/store/identity.go::ResolveSession', 'internal/api/operator_allowlist.go::Server.keyNetworkAllowed'] },

    { title: 'Viewers read, and unknown fields are refused', short: 'Viewer guard', tag: 'How it works',
      show: ['customer', 'nginx', 'prep', 'body', 'abuse', 'opnet', 'auth', 'viewer', 'handler', 'redis', 'pg'],
      focus: ['auth', 'viewer', 'handler'], hot: ['viewer'],
      stats: { layer: 'Role and body rules' },
      flows: [{ path: ['auth', 'viewer', 'handler'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'viewer', text: 'viewer non-GET: 403', icon: 'eye', warn: true },
        { at: 'handler', text: 'stray field: refused', icon: 'filter' },
      ],
      changed: [
        { sign: '+', text: 'Viewers read everything, change nothing' },
        { sign: '+', text: 'Unknown fields refused on listed routes' },
        { sign: '~', text: 'A new GET is visible; a new write refused' },
      ],
      body: ['A tenant <span class="term">viewer</span> may read everything and change nothing. <code>readOnlyViewers</code> refuses every non-GET from a viewer with 403, except managing their own sign-in. Reads are allowed by method, so a new GET is visible to viewers and a new write is refused without anyone remembering to.',
        '<code>rejectUnknownFields</code> enforces <code>additionalProperties: false</code> on listed routes. Go’s JSON decoder drops unknown keys silently, so a payment body with a stray field could otherwise answer 201 having ignored exactly the field the caller cared about.'],
      refs: ['internal/api/viewer_guard.go::Server.readOnlyViewers', 'internal/api/viewer_guard.go::viewerMayWrite', 'internal/api/unknown_fields.go::rejectUnknownFields'] },

    { title: 'The handler, and one error shape', short: 'Handler', tag: 'How it works',
      show: ['customer', 'nginx', 'prep', 'body', 'abuse', 'opnet', 'auth', 'viewer', 'handler', 'redis', 'pg'],
      focus: ['viewer', 'handler', 'customer'], hot: ['handler'],
      stats: { layer: 'Handler', code: '200 / 4xx' },
      flows: [{ path: ['viewer', 'handler', 'customer'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'handler', text: 'one error envelope', icon: 'inbox' },
        { at: 'handler', text: 'bad body: 422', icon: 'x', warn: true, small: true },
        { at: 'customer', text: '500: internal_error', icon: 'alert' },
      ],
      changed: [
        { sign: '+', text: 'Generated routes first, hand-written after' },
        { sign: '~', text: 'Binder failure: 422 validation_failed' },
        { sign: '~', text: 'Unexpected: 500, the detail only in logs' },
      ],
      body: ['Generated routes from the contract are registered first, hand-written ones after: chi keeps the last handler for a pattern, so a hand-built route beats the generated 501 stub. A body the generated binder rejects is 422 <code>validation_failed</code>, the code the frontend is written against.',
        'Every error uses one envelope, <code>{"error":{"code","message"}}</code>. Unexpected failures become 500 <code>internal_error</code>: logged with the request id, never echoed, because internal detail belongs in logs, not in a body a tenant reads.'],
      refs: ['internal/api/server.go::writeError', 'internal/api/server.go::writeOperationError', 'internal/api/identity.go::identityFrom', 'internal/api/identity.go::canManageSettings', 'internal/api/operator.go::Server.requireOperator'] },

    { title: 'A key without the scope, and a viewer who writes', short: 'Refused', tag: 'Case',
      show: ['customer', 'nginx', 'prep', 'body', 'abuse', 'opnet', 'auth', 'viewer', 'handler', 'redis', 'pg'],
      focus: ['opnet', 'auth', 'viewer', 'customer'], hot: ['auth'],
      stats: { who: 'API key', code: { v: '403', tone: 'bad' } },
      flows: [
        { path: ['opnet', 'auth'], kind: 'fail', n: 1, once: true },
        { path: ['auth', 'viewer'], kind: 'fail', n: 1, once: true, delay: 1.2 },
      ],
      pills: [
        { at: 'auth', text: 'scope missing: 403', icon: 'x', warn: true },
        { at: 'viewer', text: 'viewer write: 403', icon: 'x', warn: true },
        { at: 'customer', text: 'not 401: no retry loop', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'Key without the route’s scope: 403' },
        { sign: '+', text: 'Viewer POST: 403 before any handler code' },
        { sign: '~', text: 'Key on an unlisted route: no identity, 401' },
      ],
      body: ['A real key without the route’s scope gets 403: “This API key does not carry the read:analytics scope.” Not 401, on purpose: a client that retries a 401 by re-authenticating would loop forever. A key on a route not in <code>keyRoutes</code> gets no identity, so the handler answers 401.',
        'A viewer’s <code>POST</code> stops at the viewer guard with 403 “View-only members cannot make changes.” before any handler code runs.'],
      refs: ['internal/api/key_scopes.go::forbiddenScope', 'internal/api/key_scopes.go::keyRouteScope', 'internal/api/abuse_guard.go::Server.countRejectedKey'] },

    { title: 'A flood from one address', short: 'Flood', tag: 'Case',
      show: ['customer', 'nginx', 'prep', 'body', 'abuse', 'opnet', 'auth', 'viewer', 'handler', 'redis', 'pg', 'bans'],
      focus: ['customer', 'abuse', 'redis', 'bans'], hot: ['abuse'],
      stats: { who: 'One IP', code: { v: '429', tone: 'bad' } },
      flows: [{ path: ['customer', 'nginx', 'prep', 'body', 'abuse'], kind: 'fail', n: 4 }],
      pills: [
        { at: 'abuse', text: 'banned 15 min', icon: 'ban', warn: true },
        { at: 'redis', text: 'strike 1 of 4', icon: 'clock' },
        { at: 'customer', text: '429 + Retry-After', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Over 1,200 a minute: 429 and a ban' },
        { sign: '~', text: 'Each return within a day: a longer ban' },
        { sign: '~', text: 'Made-up keys count against the address' },
      ],
      body: ['An address that goes over 1,200 requests in a minute is banned and answered 429 <code>rate_limited</code> with <code>Retry-After</code>. Each return within a day lasts longer: 15 minutes, 1 hour, 4 hours, 24 hours. Strikes are remembered for 24 hours.',
        'Made-up API keys count against the address like any unauthenticated request, so guessing keys still ends in a ban.'],
      refs: ['internal/api/abuse_guard.go::banLadder=[]time.Duration{15*time.Minute,time.Hour,4*time.Hour,24*time.Hour}', 'internal/api/abuse_guard.go::strikeMemory=24*time.Hour', 'internal/api/abuse_guard.go::refuseAbuse'] },

    { title: 'The chain, in one line', short: 'Summary', tag: 'Insight',
      show: ['customer', 'nginx', 'prep', 'body', 'abuse', 'opnet', 'auth', 'viewer', 'handler', 'redis', 'pg', 'bans'],
      stats: { layer: 'All', who: 'Known', code: '200' },
      flows: [{ path: ['customer', 'nginx', 'prep', 'body', 'abuse', 'opnet', 'auth', 'viewer', 'handler', 'customer'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'body', text: 'order is load-bearing', icon: 'layers' },
        { at: 'handler', text: 'per-operation rules', icon: 'cpu' },
      ],
      changed: [
        { sign: '~', text: 'Each step relies on the one before it' },
        { sign: '+', text: 'Shared rules live in the chain' },
        { sign: '+', text: 'Operation-specific rules stay in the handler' },
      ],
      body: ['nginx, request id, real address, recover, client info, body cap, enums, log, abuse guard, operator network, authenticate, viewer guard, unknown fields, then the handler. The order is load-bearing: each step relies on the one before it.',
        'Authorisation that depends on the operation (owner or admin, operator admin) stays in the handler, next to the code it protects.'],
      idea: 'Shared rules live in the chain; operation-specific rules live in the handler. Nothing depends on a handler remembering.' },
  ],
});
