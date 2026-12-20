/* Chapter: Running Relay, in the isometric format.
   Text is the fact-checked chapter in ../lessons/ops.js (kept word for word; two paragraphs
   that ran past 55 words are split at a sentence, and the 'Numbers' tag is 'How it works').
   The scenes are laid out for the isometric floor described in CONTRACT.md. */

{
/* ---------------------------------------------------------------- Operator console

   Three screen rows, read left to right (blocks 4 apart, wires dip between them):
   top       lanes "approval queue", "append-only, one year" · audit [3,1] above the handlers
   console   operator [0,11] → nginx [2.5,8.5] → allow [4.5,6.5] → ophandlers [6.5,4.5] → oppool [8.5,2.5] → pg [10.5,0.5]
   server    shell [10,8] → cli [12,6] ⇢ pg */
RELAY.lesson({
  id: 'operator-console', chapter: 'ops', order: 1, title: 'The operator console', minutes: 7, level: 'Intermediate',
  summary: 'What platform staff control, how the console is separated from customers, and why some powers exist only as a command on the server.',
  learn: [
    { text: 'How the console is hidden and separated', at: 1 },
    { text: 'What operators approve and configure', at: 3 },
    { text: 'What only an admin operator may do', at: 4 },
    { text: 'Why creating staff and RCS launches are CLI only', at: 6 },
  ],
  stats: [
    { id: 'who', label: 'Signed in as', icon: 'user' },
    { id: 'pool', label: 'Database pool', icon: 'database' },
    { id: 'answer', label: 'Answer', icon: 'inbox' },
  ],

  scene: {
    label: 'Operator console and CLI',
    nodes: [
      { id: 'operator', kind: 'crowd', at: [0, 11], tone: 'slate', count: 4, label: 'Operators', sub: 'platform staff' },
      { id: 'nginx', kind: 'block', at: [2.5, 8.5], tone: 'sand', icon: 'shield', label: 'nginx', sub: 'TLS, :443' },
      { id: 'allow', kind: 'block', at: [4.5, 6.5], tone: 'blue', icon: 'filter', label: 'IP allowlist', sub: 'OPERATOR_IP_…' },
      { id: 'ophandlers', kind: 'block', at: [6.5, 4.5], tone: 'blue', icon: 'settings', label: 'Operator\nhandlers', sub: '/v1/operator/*' },
      { id: 'audit', kind: 'db', at: [3, 1], tone: 'violet', icon: 'list', label: 'Audit log', sub: 'append-only' },
      { id: 'oppool', kind: 'block', at: [8.5, 2.5], tone: 'violet', icon: 'layers', label: 'Operator pool', sub: 'app.operator=on' },
      { id: 'pg', kind: 'db', at: [10.5, 0.5], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'every tenant' },
      { id: 'shell', kind: 'server', at: [10, 8], tone: 'slate', icon: 'lock', label: 'Server\nshell', sub: 'SSH, root' },
      { id: 'cli', kind: 'block', at: [12, 6], tone: 'slate', icon: 'code', label: 'operator-admin', sub: 'server CLI' },
    ],
    wires: [
      { id: 'w-op-nginx', from: 'operator', to: 'nginx', via: [[2.5, 11]] },
      { id: 'w-nginx-allow', from: 'nginx', to: 'allow', via: [[4.5, 8.5]] },
      { id: 'w-allow-handlers', from: 'allow', to: 'ophandlers', via: [[6.5, 6.5]] },
      { id: 'w-handlers-audit', from: 'ophandlers', to: 'audit' },
      { id: 'w-handlers-pool', from: 'ophandlers', to: 'oppool', via: [[8.5, 4.5]] },
      { id: 'w-pool-pg', from: 'oppool', to: 'pg', via: [[10.5, 2.5]] },
      { id: 'w-shell-cli', from: 'shell', to: 'cli', via: [[10, 6]] },
      { id: 'w-cli-pg', from: 'cli', to: 'pg', dash: true },
    ],
    lanes: [
      { id: 'approvals', from: [-1.5, 5.5], to: [-1.5, 2.5], label: 'approval queue' },
      { id: 'kept', from: [0.5, 3.5], to: [0.5, 0.5], label: 'append-only, one year' },
    ],
  },

  steps: [
    { title: 'Someone has to run the platform', short: 'The problem', tag: 'Problem',
      show: ['operator', 'nginx', 'ophandlers', 'pg'],
      focus: ['operator', 'pg'],
      stats: { who: '?', pool: '?', answer: '?' },
      flows: [{ path: ['operator', 'nginx'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'pg', text: 'sees every customer', icon: 'users' },
        { at: 'operator', text: 'most valuable account', icon: 'key', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Staff approve, route, price, connect, suspend' },
        { sign: '+', text: 'One seat sees every customer at once' },
      ],
      body: ['Platform staff approve customers’ registrations, decide which carrier route each country uses and what it costs, connect SMPP and RCS accounts, and suspend a tenant that abuses the network.',
        'That seat sees every customer at once. It is the most valuable account an attacker could take, so it has its own accounts, its own database pool and an optional network allowlist.'] },

    { title: 'Hidden, when the allowlist is set', short: 'Allowlist', tag: 'How it works',
      show: ['operator', 'nginx', 'allow', 'ophandlers', 'pg'],
      focus: ['operator', 'nginx', 'allow'], hot: ['allow'],
      stats: { answer: '404 off the list' },
      flows: [
        { path: ['operator', 'nginx', 'allow'], kind: 'msg', n: 2 },
        { path: ['operator', 'nginx', 'allow'], kind: 'fail', n: 1, once: true, delay: 1.2, label: 'off the list' },
      ],
      pills: [
        { at: 'allow', text: 'off the list: 404', icon: 'ban', warn: true },
        { at: 'operator', text: 'empty list: everyone', icon: 'users' },
        { at: 'nginx', text: 'bad entry: no start', icon: 'x', small: true },
      ],
      changed: [
        { sign: '+', text: 'Off-list address gets 404, not 403' },
        { sign: '~', text: 'Parsed before start; malformed entry exits' },
        { sign: '~', text: 'Empty list: reachable, password and TOTP' },
      ],
      body: ['With <code>OPERATOR_IP_ALLOWLIST</code> set, every <code>/v1/operator</code> request from an address outside it gets 404, as if the console did not exist. A 403 would confirm the console is there.',
        'The list is parsed before the server starts; a malformed entry stops the process. An empty list permits everyone, and the example env file leaves it empty. Then the console is reachable from the internet behind a password, plus TOTP only for operators who enrolled it.'],
      refs: ['internal/api/operator_allowlist.go::Server.restrictOperatorNetwork', 'internal/api/operator_allowlist.go::ParseIPAllowlist'] },

    { title: 'Own accounts, own pool', short: 'Separation', tag: 'How it works',
      show: ['operator', 'nginx', 'allow', 'ophandlers', 'oppool', 'pg'],
      focus: ['allow', 'ophandlers', 'oppool', 'pg'], hot: ['oppool'],
      stats: { who: 'operator', pool: 'operator pool' },
      flows: [{ path: ['allow', 'ophandlers', 'oppool', 'pg'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'oppool', text: 'app.operator = on', icon: 'key' },
        { at: 'ophandlers', text: 'tenant token ≠ operator', icon: 'lock', warn: true },
        { at: 'pg', text: 'RLS recognises it', icon: 'shield', small: true },
      ],
      changed: [
        { sign: '+', text: 'operator_users, own sessions, optional TOTP' },
        { sign: '+', text: 'Separate pool sets app.operator = on' },
        { sign: '~', text: 'Login locks reach 4 hours' },
      ],
      body: ['Operators are not tenant users. They sign in at <code>/v1/operator/login</code> with accounts in <code>operator_users</code>, their own sessions, optional TOTP, and login locks that reach 4 hours. A tenant token resolves to no operator at all.',
        'Operator handlers read and write through a separate pool whose connections set <code>app.operator = on</code>, which the row-level security policies recognise. No tenant session is answered from it, but public endpoints, carrier webhooks and background workers use it too, scoping their own queries.'],
      refs: ['internal/api/operator.go::Server.operatorPool', 'internal/store/pool.go::OpenOperatorPool', 'internal/api/operator_mfa.go'] },

    { title: 'What operators control', short: 'Controls', tag: 'How it works',
      show: ['operator', 'nginx', 'allow', 'ophandlers', 'oppool', 'pg', 'approvals'],
      focus: ['ophandlers', 'oppool', 'pg', 'approvals'], hot: ['ophandlers'],
      flows: [{ path: ['ophandlers', 'oppool', 'pg'], kind: 'ok', n: 3 }],
      pills: [
        { at: 'ophandlers', text: 'approvals, routes, rates', icon: 'list' },
        { at: [8, -1.5, 0], text: 'connections, tenants', icon: 'plug' },
        { at: 'oppool', text: 'grey: ALLOW_GREY_ROUTES', icon: 'route', small: true },
      ],
      changed: [
        { sign: '+', text: 'Approval queue: registrations to RCS agents' },
        { sign: '+', text: 'Routes, default rates and overrides' },
        { sign: '+', text: 'SMPP connections live within a minute' },
      ],
      body: ['<b>Approvals:</b> the queue of registrations, sender ids, templates and RCS agents. <b>Routes:</b> create, reprice, enable, disable, reorder or delete the path each corridor takes; a route with a grey compliance standing needs <code>ALLOW_GREY_ROUTES</code>. <b>Rates:</b> default prices and per-tenant overrides.',
        '<b>Connections:</b> SMPP accounts, tested from the console and live within a minute. <b>Tenants:</b> suspend, reinstate, credit on account, channels and abuse flags.'],
      refs: ['internal/api/operator.go::Server.GetApprovalQueue', 'internal/api/operator.go::Server.UpdateRoute', 'internal/api/operator.go::Server.CreateRateOverride', 'internal/api/connections.go::Server.TestConnection', 'internal/api/operator.go::Server.SuspendTenant'] },

    { title: 'Operator or admin', short: 'Admin role', tag: 'Key idea',
      show: ['operator', 'nginx', 'allow', 'ophandlers', 'oppool', 'pg', 'approvals'],
      focus: ['operator', 'ophandlers'], hot: ['ophandlers'],
      stats: { who: 'admin', answer: { v: '403 for operator', tone: 'bad' } },
      flows: [{ path: ['operator', 'nginx', 'allow', 'ophandlers'], kind: 'fail', n: 1, once: true, label: 'plain operator' }],
      pills: [
        { at: 'ophandlers', text: 'requireOperatorAdmin', icon: 'shield' },
        { at: 'operator', text: 'plain operator: 403', icon: 'ban', warn: true },
        { at: [8.25, -1.75, 0], text: 'credit, impersonation', icon: 'coin', small: true },
      ],
      changed: [
        { sign: '+', text: 'Role operator or admin on every account' },
        { sign: '~', text: 'Admin only: suspend, rates, credit, impersonate' },
        { sign: '-', text: 'Role shown on /me and enforced nowhere' },
      ],
      body: ['An operator account has role <code>operator</code> or <code>admin</code>. These call <code>requireOperatorAdmin</code> and refuse a plain operator with 403: suspend, reinstate and throttle a tenant; default rates and overrides; credit on account; record or void a payment; the credit limit; and impersonation.',
        'Until that check existed the role was shown on <code>/v1/operator/me</code> and enforced nowhere, so any signed-in operator could do anything another could.'],
      refs: ['internal/api/operator.go::Server.requireOperatorAdmin', 'internal/api/postpaid.go::Server.CreditTenantWallet', 'internal/api/impersonation.go::Server.startImpersonation'] },

    { title: 'Every change is audited', short: 'Audit', tag: 'How it works',
      show: ['operator', 'nginx', 'allow', 'ophandlers', 'oppool', 'pg', 'approvals', 'audit', 'kept'],
      focus: ['ophandlers', 'audit', 'kept'], hot: ['audit'],
      flows: [{ path: ['ophandlers', 'audit'], kind: 'ok', n: 3 }],
      pills: [
        { at: 'audit', text: 'trigger rejects UPDATE', icon: 'ban', warn: true },
        { at: [-1.25, 1, 0], text: 'older: purged hourly', icon: 'clock', small: true },
        { at: 'ophandlers', text: 'names the operator', icon: 'user' },
      ],
      changed: [
        { sign: '+', text: 'operator_audit_log entry per change' },
        { sign: '~', text: 'DELETE refused under a year (00090)' },
        { sign: '+', text: 'Impersonation logged per request in access_log' },
      ],
      body: ['Every action that changes what a customer experiences writes an entry to <code>operator_audit_log</code> naming the operator. A trigger rejects any UPDATE: an audit trail an operator can quietly edit is not an audit trail.',
        'Since migration 00090 it also rejects a DELETE only for rows younger than a year; older rows are purged every hour. Impersonation is recorded separately, request by request, in <code>access_log</code>.'],
      refs: ['db/migrations/00018_operator.sql::reject_audit_mutation', 'db/migrations/00090_access_log_and_impersonation.sql::reject_audit_mutation', 'internal/store/access_log.go::RecordAccess'] },

    { title: 'Some powers have no endpoint', short: 'operator-admin', tag: 'Key idea',
      show: ['operator', 'nginx', 'allow', 'ophandlers', 'oppool', 'pg', 'approvals', 'audit', 'kept', 'shell', 'cli'],
      focus: ['shell', 'cli', 'pg'], hot: ['cli'],
      stats: { who: 'root on the server', pool: 'migration role' },
      flows: [{ path: ['shell', 'cli', 'pg'], kind: 'money', n: 2 }],
      pills: [
        { at: 'cli', text: 'no HTTP endpoint', icon: 'ban' },
        { at: 'shell', text: 'password: no echo', icon: 'lock' },
        { at: 'pg', text: 'migration role', icon: 'key', small: true },
      ],
      changed: [
        { sign: '+', text: 'Staff, send caps, RCS launches, bans' },
        { sign: '~', text: 'credit-wallet: same act as admin credit' },
        { sign: '~', text: 'Needs a shell on the box' },
      ],
      body: ['<code>operator-admin</code> runs on the server. Only it can create, disable and re-password staff, set send caps, record an RCS launch and RCS accounts, and list and lift bans. Its <code>credit-wallet</code> issues credit on account, the same act as the console’s admin-only credit. Passwords are typed with no echo, never passed as arguments.',
        '“Create an operator” is the most valuable request an attacker could make. With no endpoint, it needs a shell on the box, already the strongest boundary there is.'],
      idea: 'The project rule is explicit: never turn these commands into HTTP endpoints.',
      refs: ['cmd/operator-admin/main.go::usage', 'cmd/operator-admin/main.go::launchRCSAgent', 'cmd/operator-admin/main.go::readPassword', 'internal/store/postpaid.go::IssueCreditOnAccount'] },

    { title: 'A credit booked twice', short: 'Double credit', tag: 'Case',
      show: ['operator', 'nginx', 'allow', 'ophandlers', 'oppool', 'pg', 'approvals', 'audit', 'kept', 'shell', 'cli'],
      focus: ['shell', 'cli', 'pg'], hot: ['pg'],
      stats: { answer: { v: 'conflict', tone: 'bad' } },
      flows: [
        { path: ['shell', 'cli', 'pg'], kind: 'money', n: 1, once: true },
        { path: ['shell', 'cli', 'pg'], kind: 'fail', n: 1, once: true, delay: 1.6, label: 'same reference' },
      ],
      pills: [
        { at: 'cli', text: 'reference already used', icon: 'x', warn: true },
        { at: [8, -1.5, 0], text: 'unique invoice reference', icon: 'receipt' },
        { at: 'shell', text: 'shows tax, due date', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'Own reference, six characters or more' },
        { sign: '~', text: 'Second run, same reference: conflict' },
        { sign: '-', text: 'No amount that would round' },
      ],
      body: ['An operator runs <code>credit-wallet</code> with a reference of their own, at least six characters. The tool shows the tenant, what they will owe including tax, and the due date, and asks for confirmation. The credit raises an invoice the tenant owes; a payment actually received is recorded separately in the console.',
        'Run twice with the same reference, the unique index on the invoice reference refuses the second as a conflict, so the wallet moves once. Amounts are parsed to paise and anything that would round is rejected.'],
      refs: ['cmd/operator-admin/main.go::creditWallet', 'cmd/operator-admin/main.go::parseAmount', 'internal/store/postpaid.go::IssueCreditOnAccount', 'internal/api/postpaid.go::Server.RecordTenantPayment'] },

    { title: 'What to remember', short: 'Summary', tag: 'Insight',
      show: ['operator', 'nginx', 'allow', 'ophandlers', 'oppool', 'pg', 'approvals', 'audit', 'kept', 'shell', 'cli'],
      focus: ['operator', 'nginx', 'allow', 'ophandlers', 'audit', 'oppool', 'pg', 'shell', 'cli'], hot: ['ophandlers'],
      stats: { who: 'operator or admin', pool: 'operator pool', answer: { v: 'audited', tone: 'good' } },
      flows: [
        { path: ['operator', 'nginx', 'allow', 'ophandlers', 'oppool', 'pg'], kind: 'msg', n: 2 },
        { path: ['shell', 'cli', 'pg'], kind: 'money', n: 1 },
      ],
      pills: [
        { at: [5.75, 0.5, 0], text: 'every change audited', icon: 'list' },
        { at: 'allow', text: '404 off the list', icon: 'ban', small: true },
        { at: 'cli', text: 'server command only', icon: 'code' },
      ],
      changed: [
        { sign: '~', text: 'Own accounts, pool and allowlist' },
        { sign: '~', text: 'Admin-only: money, rates, impersonation' },
        { sign: '+', text: 'Staff, caps, launches, bans: CLI only' },
      ],
      body: ['The console uses its own accounts and database pool, answers 404 off its allowlist when one is set, and keeps an append-only record of every change for a year.',
        'Admin-only checks guard money, rates and impersonation. Staff accounts, send caps, RCS launches and bans exist only as a server command.'] },
  ],
});

/* ---------------------------------------------------------------- Boot and shutdown

   The start-up order is a zigzag between two screen rows, read left to right:
     top row     config [-1.5,9.5]  Postgres [0.5,7.5]  ClickHouse [2.5,5.5]  Settlement [4.5,3.5]
                 BootSMPP [6.5,1.5]  BootRCS+loops [8.5,-0.5]
     bottom row  Logger [2.5,11.5]  Redis [4.5,9.5]  api.Server [6.5,7.5]  Send+campaigns [8.5,5.5]
                 Recover+resume [10.5,3.5]  ListenAndServe [12.5,1.5]
   Shutdown wires (dashed): listener → sends under the bottom row; binds → settlement over the gap
   between them. Lanes sit under the bottom row and appear only in the steps about them. */
const BOOT_ALL = ['config', 'logs', 'pgb', 'redisb', 'chb', 'server', 'settle', 'workers', 'smppb', 'recover', 'loops', 'listen'];
RELAY.lesson({
  id: 'boot-shutdown', chapter: 'ops', order: 2, title: 'Boot and shutdown order', minutes: 9, level: 'Advanced',
  summary: 'The order control-api starts its parts in, why each step must come before the next, and how it stops in reverse.',
  learn: [
    { text: 'Which bad settings stop the process', at: 1 },
    { text: 'How each datastore failure is handled at boot', at: 2 },
    { text: 'Why settlement starts before the SMPP binds', at: 3 },
    { text: 'What the supervised loops do', at: 6 },
    { text: 'How a stop finishes work in flight', at: 7 },
  ],
  stats: [
    { id: 'phase', label: 'Phase', icon: 'layers' },
    { id: 'traffic', label: 'HTTP traffic', icon: 'globe' },
    { id: 'sms', label: 'SMS', icon: 'antenna' },
  ],

  scene: {
    label: 'control-api start-up, in order',
    nodes: [
      { id: 'config', kind: 'block', at: [-1.5, 9.5], size: 1.6, height: 0.9, tone: 'slate', icon: 'settings', label: 'config.Load', sub: 'bad config stops' },
      { id: 'logs', kind: 'block', at: [2.5, 11.5], size: 1.6, height: 0.9, tone: 'sand', icon: 'list', label: 'Logger', sub: 'stdout + server_log' },
      { id: 'pgb', kind: 'db', at: [0.5, 7.5], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'retry 5 × 500 ms' },
      { id: 'redisb', kind: 'db', at: [4.5, 9.5], tone: 'rose', icon: 'gauge', label: 'Redis', sub: 'warn if down' },
      { id: 'chb', kind: 'db', at: [2.5, 5.5], tone: 'orange', icon: 'layers', label: 'ClickHouse', sub: 'self-healing' },
      { id: 'server', kind: 'block', at: [6.5, 7.5], size: 1.6, height: 0.9, tone: 'blue', icon: 'cpu', label: 'api.Server', sub: 'allowlists, Box' },
      { id: 'settle', kind: 'block', at: [4.5, 3.5], size: 1.6, height: 0.9, tone: 'mint', icon: 'receipt', label: 'Settlement', sub: 'writer, settler' },
      { id: 'workers', kind: 'block', at: [8.5, 5.5], size: 1.6, height: 0.9, tone: 'blue', icon: 'send', label: 'Send+campaigns', sub: 'journal, runner' },
      { id: 'smppb', kind: 'block', at: [6.5, 1.5], size: 1.6, height: 0.9, tone: 'orange', icon: 'antenna', label: 'BootSMPP', sub: 'sync, 30 s max' },
      { id: 'recover', kind: 'block', at: [10.5, 3.5], size: 1.6, height: 0.9, tone: 'green', icon: 'refresh', label: 'Recover+resume', sub: 'sends, campaigns' },
      { id: 'loops', kind: 'block', at: [8.5, -0.5], size: 1.6, height: 0.9, tone: 'slate', icon: 'clock', label: 'BootRCS+loops', sub: 'after recovery' },
      { id: 'listen', kind: 'block', at: [12.5, 1.5], size: 1.6, height: 0.9, tone: 'blue', icon: 'globe', label: 'ListenAndServe', sub: ':8080' },
    ],
    wires: [
      { id: 'b1', from: 'config', to: 'logs' },
      { id: 'b2', from: 'logs', to: 'pgb' },
      { id: 'b3', from: 'pgb', to: 'redisb' },
      { id: 'b4', from: 'redisb', to: 'chb' },
      { id: 'b5', from: 'chb', to: 'server' },
      { id: 'b6', from: 'server', to: 'settle' },
      { id: 'b7', from: 'settle', to: 'workers' },
      { id: 'b8', from: 'workers', to: 'smppb' },
      { id: 'b9', from: 'smppb', to: 'recover' },
      { id: 'b10', from: 'recover', to: 'loops' },
      { id: 'b11', from: 'loops', to: 'listen' },
      { id: 'w-stop', from: 'listen', to: 'workers', via: [[12.5, 3.5], [10.5, 5.5]], dash: true },
      { id: 'w-drain', from: 'smppb', to: 'settle', via: [[4.5, 1.5]], dash: true },
    ],
    lanes: [
      { id: 'boot1', from: [6, 13.5], to: [9, 10.5], label: 'settings, logs, stores' },
      { id: 'boot2', from: [9.25, 10.25], to: [13, 6.5], label: 'then the pipeline' },
      { id: 'stoplane', from: [6, 13.5], to: [11.5, 8], label: 'SIGTERM: in reverse' },
    ],
  },

  steps: [
    { title: 'Order is load-bearing', short: 'The problem', tag: 'Problem',
      show: [...BOOT_ALL],
      focus: ['config', 'smppb', 'listen', 'settle'],
      stats: { phase: 'off', traffic: 'none', sms: '–' },
      flows: [{ path: ['smppb', 'settle'], kind: 'dlr', n: 1, once: true, label: 'too early' }],
      pills: [
        { at: 'settle', text: 'receipt: nowhere to go', icon: 'receipt', warn: true },
        { at: [5, -1, 0], text: 'sandbox SMS, charged', icon: 'coin', warn: true },
        { at: [-3, 6.5, 0], text: 'run: one fixed order', icon: 'list' },
      ],
      changed: [
        { sign: '+', text: 'One process, many parts that depend on each other' },
        { sign: '~', text: 'run wires them in a fixed order' },
      ],
      body: ['control-api is one process with many parts that depend on each other. Start them in the wrong order and receipts arrive with nowhere to go, or the first minute after a deploy sends SMS to the sandbox and charges for it.',
        '<code>main.go</code>’s <code>run</code> wires everything in a fixed order, and its comments say why each step sits where it does.'],
      refs: ['cmd/control-api/main.go::run'] },

    { title: 'Settings first, and fail fast', short: 'Config', tag: 'How it works',
      show: ['config', 'logs', 'boot1'],
      focus: ['config', 'logs', 'boot1'], hot: ['config'],
      stats: { phase: 'config' },
      flows: [{ path: ['config', 'logs'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'config', text: 'unsafe → exit', icon: 'x', warn: true },
        { at: 'logs', text: 'stdout + server_log', icon: 'list' },
        { at: [2.5, 8.6, 0.2], text: 'optional missing: warn', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '+', text: 'config.Load reads the environment' },
        { sign: '~', text: 'Unsafe settings stop the process' },
        { sign: '+', text: 'JSON logger teed into server_log' },
      ],
      body: ['<code>config.Load</code> reads the environment. Unsafe settings stop the process: an unknown <code>DND_MODE</code>, a <code>BFF_CLIENT_IP_TOKEN</code> under 32 bytes, malformed CIDRs, or dev endpoints with <code>APP_ENV=production</code>. Optional settings that are missing only warn.',
        'Then the JSON logger starts, teed into ClickHouse’s <code>server_log</code> with a spill folder for outages.'],
      idea: 'Optional config degrades with a boot warning; unsafe config stops the process.',
      refs: ['internal/platform/config/config.go::Load', 'internal/platform/telemetry/logger.go::NewLogger', 'internal/store/server_log.go::NewServerLog'] },

    { title: 'Datastores, each with its own stance', short: 'Datastores', tag: 'How it works',
      show: ['config', 'logs', 'pgb', 'redisb', 'chb', 'server', 'boot1'],
      focus: ['pgb', 'redisb', 'chb', 'server'], hot: ['pgb'],
      stats: { phase: 'datastores' },
      flows: [{ path: ['logs', 'pgb', 'redisb', 'chb', 'server'], kind: 'ok', n: 1, once: true }],
      pills: [
        { at: 'pgb', text: 'retry 5 × from 500 ms', icon: 'refresh' },
        { at: 'redisb', text: 'down: a warning only', icon: 'alert' },
        { at: 'chb', text: 'no dial at boot', icon: 'layers' },
      ],
      changed: [
        { sign: '+', text: 'Postgres retried: the API often starts first' },
        { sign: '~', text: 'Redis down: warning; ClickHouse: lazy handle' },
        { sign: '+', text: 'Delivery-drainer (2 s), reconciler (15 min)' },
      ],
      body: ['Postgres is retried five times from 500 ms: after a reboot the API often starts first. Redis failing is only a warning. ClickHouse gets a self-healing handle that does not dial at boot.',
        'Then the operator pool and, with ClickHouse, two loops: the delivery-drainer (2 s), which applies the in-process sandbox carrier’s reports, and the reconciler (15 min).',
        'Next, malformed IP allowlists or a bad encryption key exit; the HotCache and <code>api.Server</code> are built.'],
      refs: ['internal/platform/resilience/resilience.go::Retry', 'internal/store/redis.go::OpenRedis', 'internal/store/clickhouse_pool.go::NewClickHousePool', 'internal/platform/secrets/secrets.go::NewBox'] },

    { title: 'Settlement before the binds', short: 'Settlement', tag: 'Key idea',
      show: ['config', 'logs', 'pgb', 'redisb', 'chb', 'server', 'settle', 'workers', 'boot2'],
      focus: ['server', 'settle', 'workers', 'boot2'], hot: ['settle'],
      stats: { phase: 'pipeline' },
      flows: [{ path: ['server', 'settle', 'workers'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'settle', text: 'up before any bind', icon: 'receipt' },
        { at: 'workers', text: 'CAMPAIGN_CONCURRENCY 32', icon: 'layers', small: true },
        { at: 'server', text: 'seeded password? warn', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '+', text: 'Coalescer, then writer, settler, receipt log' },
        { sign: '~', text: 'Settlement starts before a bind is dialled' },
        { sign: '+', text: 'Journal, campaign runner, 32 webhook workers' },
      ],
      body: ['The send coalescer starts, then settlement: the shared ClickHouse writer, the settler and the receipt log. It is started before any bind is dialled, so no receipt arrives with nowhere to go.',
        'Then the send journal, the campaign runner (<code>CAMPAIGN_CONCURRENCY</code>, default 32) and 32 webhook workers. Every boot also warns if the seeded operator password is still in use.'],
      refs: ['internal/api/campaigns.go::Server.StartSendCoalescer', 'internal/api/campaigns.go::Server.StartSettlement', 'internal/api/campaign_runner.go::Server.StartCampaignRunner', 'internal/api/operator_password_check.go::WarnOnPublishedOperatorPassword'] },

    { title: 'Binds before traffic', short: 'BootSMPP', tag: 'Key idea',
      show: ['config', 'logs', 'pgb', 'redisb', 'chb', 'server', 'settle', 'workers', 'smppb', 'listen'],
      focus: ['workers', 'smppb', 'listen'], hot: ['smppb'],
      stats: { phase: 'binds', sms: { v: 'live binds', tone: 'good' } },
      flows: [{ path: ['workers', 'smppb'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'smppb', text: 'before the listener', icon: 'clock' },
        { at: 'listen', text: 'no request until then', icon: 'lock' },
        { at: 'workers', text: 'unreadable: fail closed', icon: 'ban', warn: true },
      ],
      changed: [
        { sign: '+', text: 'First bind reload, synchronous, ≤ 30 s' },
        { sign: '~', text: 'Unreadable config: SMS refused until reload' },
        { sign: '-', text: 'A minute of sandbox SMS after each deploy' },
      ],
      body: ['<code>BootSMPP</code> runs the first bind reload synchronously, for at most 30 seconds, before the server takes a request. Until it has, the router cannot tell a deployment with carriers from one without, and a minute of SMS after every deploy would go to the sandbox, be marked delivered and be charged.',
        'If the configuration cannot be read, the router fails closed: SMS is refused until a later reload succeeds.'],
      refs: ['internal/api/connections.go::Server.BootSMPP', 'internal/api/connections.go::smppBootTimeout=30 * time.Second', 'internal/connector/smpp.go::SMPPRouter.FailClosed'] },

    { title: 'Finish what the last process started', short: 'Recovery', tag: 'How it works',
      show: [...BOOT_ALL],
      focus: ['smppb', 'recover', 'loops'], hot: ['recover'],
      stats: { phase: 'recovery' },
      flows: [{ path: ['smppb', 'recover'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'recover', text: 'sends, then campaigns', icon: 'refresh' },
        { at: 'loops', text: 'BootRCS: after both', icon: 'alert', warn: true },
        { at: 'smppb', text: 'binds needed first', icon: 'antenna', small: true },
      ],
      changed: [
        { sign: '+', text: 'RecoverSends completes journalled batches' },
        { sign: '+', text: 'Half-sent campaigns resume from their cursor' },
        { sign: '~', text: 'Known gap: recovered RCS goes to the sandbox' },
      ],
      body: ['With binds up, <code>RecoverSends</code> completes journalled batches the last process answered but did not finish. Then <code>ResumeOrphanedCampaigns</code> continues each campaign left half-sent from its saved cursor, now rather than when the stuck-campaign sweep next notices. Both need the binds, which is why they come after <code>BootSMPP</code>.',
        'A known gap today: <code>BootRCS</code> runs only after both, so an RCS batch recovered here goes to the sandbox, not the RCS vendor.'],
      refs: ['internal/api/campaigns.go::Server.RecoverSends', 'internal/api/campaign_runner.go::Server.ResumeOrphanedCampaigns', 'internal/api/rcs_connections.go::Server.BootRCS'] },

    { title: 'Supervised loops, then listen', short: 'Loops', tag: 'How it works',
      show: [...BOOT_ALL],
      focus: ['recover', 'loops', 'listen'], hot: ['loops'],
      stats: { phase: 'serving', traffic: { v: 'accepted', tone: 'good' } },
      flows: [{ path: ['recover', 'loops', 'listen'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'loops', text: 'ten supervised loops', icon: 'refresh' },
        { at: [14.5, 4, 0], text: ':8080 listening', icon: 'globe', tone: 'green' },
        { at: 'recover', text: 'panic → worker_panic', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '+', text: 'SMPP reload loop, then BootRCS' },
        { sign: '+', text: 'Ten more supervised loops (12 in all)' },
        { sign: '+', text: 'Then the HTTP server listens' },
      ],
      body: ['The SMPP reload loop starts, then <code>BootRCS</code>, then the rest. Ten more loops run under <code>resilience.Supervise</code> (twelve in all, with the delivery-drainer and reconciler started earlier): SMPP bind reload and RCS connections (1 min), campaign scheduler and journeys (30 s), webhook retries (15 s), log and message retention (1 h), alerts and scheduled reports (5 min), and monthly invoicing (1 h).',
        'A panic inside one is recovered, logged with its stack and counted as a <code>worker_panic</code> incident. Then the HTTP server listens.'],
      refs: ['internal/platform/resilience/resilience.go::Supervise', 'internal/api/connections.go::Server.ReloadSMPPBinds', 'internal/api/campaign_scheduler.go::Server.LaunchDueCampaigns'] },

    { title: 'Shutdown runs in reverse', short: 'Shutdown', tag: 'How it works',
      show: [...BOOT_ALL, 'stoplane'],
      focus: ['listen', 'workers', 'smppb', 'settle', 'stoplane'], hot: ['listen'],
      stats: { phase: 'stopping', traffic: 'refused', sms: 'draining' },
      flows: [{ path: ['listen', 'workers', 'smppb', 'settle'], kind: 'ok', n: 1, once: true }],
      pills: [
        { at: [13.5, 3.25, 0], text: '15 s for requests', icon: 'clock' },
        { at: 'settle', text: 'drains last', icon: 'receipt' },
        { at: [7, 10, 0.2], text: 'docker: 60 s, not 10', icon: 'clock', small: true },
      ],
      changed: [
        { sign: '+', text: 'SIGTERM stops every supervised loop at once' },
        { sign: '~', text: 'Listener, sends, campaigns, binds, settlement' },
        { sign: '-', text: 'Webhook workers are not drained' },
      ],
      body: ['On SIGTERM every supervised loop stops at once, and the listener closes with 15 seconds for requests in flight. Then the coalescer drains, the journal finishes the sends already answered while binds are up, and campaigns stop between pages (20 s).',
        'Binds close next, so no new receipt can arrive, and settlement drains last. Webhook workers are not drained. Docker gives the container 60 seconds instead of its default 10, so the rest can finish.'],
      refs: ['internal/api/campaigns.go::Server.StopSendJournal', 'internal/api/campaign_runner.go::Server.StopCampaignRunner', 'internal/api/campaigns.go::Server.StopSettlement', 'deploy/docker-compose.yml::stop_grace_period'] },

    { title: 'Killed mid-campaign', short: 'Hard kill', tag: 'Case',
      show: [...BOOT_ALL, 'stoplane'],
      focus: ['settle', 'workers', 'smppb', 'recover'], hot: ['recover'],
      stats: { phase: { v: 'killed', tone: 'bad' }, traffic: 'none', sms: 'resumes on boot' },
      flows: [{ path: ['settle', 'workers', 'smppb', 'recover'], kind: 'fail', n: 1, once: true }],
      pills: [
        { at: 'recover', text: 'resumes from cursors', icon: 'refresh' },
        { at: 'settle', text: 'receipts replayed', icon: 'receipt' },
        { at: [9, 7.25, 0], text: 'queued webhooks lost', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '-', text: 'kill -9 skips the orderly stop' },
        { sign: '~', text: 'Receipt log, journal, cursors survive' },
        { sign: '~', text: 'Unverdicted batch: reconciler refunds' },
      ],
      body: ['A <code>kill -9</code> skips every step of the orderly stop. What survives is what was synced before each answer: SMPP receipts in the receipt log, accepted sends in the journal, and each campaign’s cursor in Postgres.',
        'On the next boot settlement replays the receipts and <code>RecoverSends</code> completes what it can; a batch caught on the wire without verdicts is left for the reconciler to expire and refund. Campaigns continue from their cursors without sending twice, if ClickHouse is up at boot. Queued webhooks are lost.'],
      refs: ['internal/sending/receipt_log.go::ReceiptLog', 'internal/sending/send_journal.go::SendJournal'] },

    { title: 'What to remember', short: 'Summary', tag: 'Insight',
      show: [...BOOT_ALL, 'stoplane'],
      focus: [...BOOT_ALL], hot: ['listen'],
      stats: { phase: { v: 'serving', tone: 'good' }, traffic: 'accepted', sms: 'live binds' },
      flows: [{ path: ['config', 'logs', 'pgb', 'redisb', 'chb', 'server', 'settle', 'workers', 'smppb', 'recover', 'loops', 'listen'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'listen', text: 'serving last', icon: 'check', tone: 'green' },
        { at: 'pgb', text: 'waited for', icon: 'clock' },
        { at: 'chb', text: 'may be missing', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '~', text: 'Each step needs the ones before it' },
        { sign: '~', text: 'Shutdown: listener first, settlement last' },
        { sign: '+', text: 'Unsafe settings stop it before serving' },
      ],
      body: ['Config, logger, datastores, server, settlement, send pipeline, binds, recovery, RCS and loops, listener: each step needs the ones before it. Shutdown closes the listener, drains sends and campaigns, closes binds and drains settlement last.',
        'Postgres is waited for, Redis and ClickHouse may be missing, and unsafe settings stop the process before it serves anything.'] },
  ],
});

/* ---------------------------------------------------------------- Shipping a change

   The pipeline is a zigzag between two screen rows, read left to right:
     top row     GitHub [-0.5,8.5]  Build [1.5,6.5]  Datastores [3.5,4.5]  Migrate [5.5,2.5]
                 Health check [7.5,0.5] ⇢ Roll back [9.5,-1.5]
     bottom row  Verify [3.5,10.5]  Upload [5.5,8.5]  pg_dump [7.5,6.5]  Swap [9.5,4.5]  Public check [11.5,2.5]
     below swap  Nightly backup [12.5,7.5]
     lanes under the bottom row: runner, server, 30 × 3 s polls, nightly */
const SHIP_ALL = ['github', 'verify', 'build', 'upload', 'stores', 'backup', 'migrate', 'swap', 'health', 'public', 'rollback', 'nightly'];
RELAY.lesson({
  id: 'shipping', chapter: 'ops', order: 3, title: 'Shipping a change', minutes: 8, level: 'Intermediate',
  summary: 'What happens between a push to main and new code serving customers, and how a bad build is rolled back.',
  learn: [
    { text: 'The gates a change must pass first', at: 1 },
    { text: 'Why migrations run before the new API starts', at: 4 },
    { text: 'How the deploy proves the new build is live', at: 5 },
    { text: 'What happens when it is not', at: 6 },
    { text: 'What the nightly backup keeps', at: 8 },
  ],
  stats: [
    { id: 'stage', label: 'Stage', icon: 'layers' },
    { id: 'serving', label: 'API serving', icon: 'server' },
    { id: 'commit', label: '/healthz commit', icon: 'code' },
  ],

  scene: {
    label: 'Deploy pipeline',
    nodes: [
      { id: 'github', kind: 'block', at: [-0.5, 8.5], size: 1.6, height: 0.9, tone: 'slate', icon: 'code', label: 'GitHub Actions', sub: 'push to main' },
      { id: 'verify', kind: 'block', at: [3.5, 10.5], size: 1.6, height: 0.9, tone: 'green', icon: 'shield', label: 'Verify', sub: 'vulns, vet, test' },
      { id: 'build', kind: 'block', at: [1.5, 6.5], size: 1.6, height: 0.9, tone: 'blue', icon: 'cpu', label: 'Build', sub: 'linux/amd64 + SHA' },
      { id: 'upload', kind: 'block', at: [5.5, 8.5], size: 1.6, height: 0.9, tone: 'sand', icon: 'send', label: 'Upload', sub: 'tar over SSH' },
      { id: 'stores', kind: 'block', at: [3.5, 4.5], size: 1.6, height: 0.9, tone: 'violet', icon: 'database', label: 'Datastores', sub: 'compose --wait' },
      { id: 'backup', kind: 'disk', at: [7.5, 6.5], tone: 'sand', icon: 'disk', label: 'pg_dump', sub: 'keep 14' },
      { id: 'migrate', kind: 'block', at: [5.5, 2.5], size: 1.6, height: 0.9, tone: 'violet', icon: 'layers', label: 'Migrate', sub: 'goose, then CH' },
      { id: 'swap', kind: 'block', at: [9.5, 4.5], size: 1.6, height: 0.9, tone: 'blue', icon: 'refresh', label: 'Swap image', sub: 'latest → prev' },
      { id: 'health', kind: 'block', at: [7.5, 0.5], size: 1.6, height: 0.9, tone: 'green', icon: 'gauge', label: 'Health check', sub: '30 × 3 s, by SHA' },
      { id: 'public', kind: 'block', at: [11.5, 2.5], size: 1.6, height: 0.9, tone: 'sand', icon: 'globe', label: 'Public check', sub: 'https, dev 403' },
      { id: 'rollback', kind: 'block', at: [9.5, -1.5], size: 1.6, height: 0.9, tone: 'rose', icon: 'refresh', label: 'Roll back', sub: 'prev → latest' },
      { id: 'nightly', kind: 'disk', at: [12.5, 7.5], tone: 'sand', icon: 'clock', label: 'Nightly backup', sub: '02:30, keep 14' },
    ],
    wires: [
      { id: 's1', from: 'github', to: 'verify' },
      { id: 's2', from: 'verify', to: 'build' },
      { id: 's3', from: 'build', to: 'upload' },
      { id: 's4', from: 'upload', to: 'stores' },
      { id: 's5', from: 'stores', to: 'backup' },
      { id: 's6', from: 'backup', to: 'migrate' },
      { id: 's7', from: 'migrate', to: 'swap' },
      { id: 's8', from: 'swap', to: 'health' },
      { id: 's9', from: 'health', to: 'public' },
      { id: 's10', from: 'health', to: 'rollback', via: [[7.5, -1.5]], dash: true },
      { id: 's11', from: 'swap', to: 'nightly', dash: true },
    ],
    lanes: [
      { id: 'runner', from: [5, 13.5], to: [8.25, 10.25], label: 'on the GitHub runner' },
      { id: 'onserver', from: [8.75, 9.75], to: [10.75, 7.75], label: 'on the server' },
      { id: 'polls', from: [12.25, 5.25], to: [13.5, 4], label: '30 × 3 s' },
      { id: 'nightlane', from: [9.25, 12.25], to: [12.5, 9], label: 'nightly 02:30, keep 14' },
    ],
  },

  steps: [
    { title: 'Every push to main goes live', short: 'The problem', tag: 'Problem',
      show: ['github', 'stores', 'swap', 'health', 'runner', 'onserver'],
      focus: ['github', 'health'],
      stats: { stage: 'push', serving: 'old build', commit: 'old SHA' },
      pills: [
        { at: 'github', text: 'push to main = deploy', icon: 'send' },
        { at: 'swap', text: 'one API container', icon: 'server' },
        { at: 'health', text: 'short window, no API', icon: 'clock', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Every push to main deploys through Actions' },
        { sign: '~', text: 'Refuse a bad change; restore the old build' },
        { sign: '-', text: 'No separate staging copy' },
      ],
      body: ['There is one server and no separate staging copy. Every push to <code>main</code> deploys to it through GitHub Actions.',
        'So the pipeline must refuse a bad change before it ships and put the old build back by itself if the new one will not come up. It does not avoid downtime: there is one API container, so each deploy has a short window with no API.'] },

    { title: 'Gates before anything leaves', short: 'Gates', tag: 'How it works',
      show: ['github', 'verify', 'stores', 'swap', 'health', 'runner', 'onserver'],
      focus: ['github', 'verify', 'runner'], hot: ['verify'],
      stats: { stage: 'verify' },
      flows: [{ path: ['github', 'verify'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'verify', text: 'any failure stops', icon: 'x', warn: true },
        { at: 'github', text: 'one deploy at a time', icon: 'clock' },
        { at: [1.5, 6, 0], text: 'drift test: refs exist', icon: 'code', small: true },
      ],
      changed: [
        { sign: '+', text: 'govulncheck, then vet, test and build' },
        { sign: '~', text: 'Queued one at a time, never cancelled' },
        { sign: '+', text: 'Drift test: course references must exist' },
      ],
      body: ['Deploys queue one at a time and are never cancelled half-way. <code>govulncheck</code> stops on a reachable known vulnerability. Then <code>go vet</code>, <code>go test ./...</code> and the build run in parallel, and nothing uploads unless all three pass.',
        'Database tests skip on the runner; running the full suite on the server with <code>make test</code> before a push is a convention, not enforced.',
        'This course’s drift test runs in <code>go test ./...</code> once committed: it fails the deploy if a code reference here stops existing or an operation is on no screen. It does not check prose, numbers or order.'],
      refs: ['.github/workflows/deploy.yml::govulncheck', 'docs/explainer/explainer_test.go::TestCodeReferencesExist'] },

    { title: 'Built on the runner, shipped as a tarball', short: 'Build, upload', tag: 'How it works',
      show: ['github', 'verify', 'build', 'upload', 'stores', 'swap', 'health', 'runner', 'onserver'],
      focus: ['verify', 'build', 'upload', 'stores'], hot: ['upload'],
      stats: { stage: 'upload' },
      flows: [{ path: ['verify', 'build', 'upload', 'stores'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'build', text: 'CGO_ENABLED=0, amd64', icon: 'cpu' },
        { at: 'upload', text: 'pinned host key', icon: 'key' },
        { at: 'stores', text: 'one tar stream, no rsync', icon: 'box', small: true },
      ],
      changed: [
        { sign: '+', text: 'Three binaries cross-compiled, SHA stamped' },
        { sign: '~', text: 'The 2-CPU server never runs a Go build' },
        { sign: '+', text: 'SSH with a pinned host key' },
      ],
      body: ['control-api, seed-demo and operator-admin are cross-compiled with <code>CGO_ENABLED=0</code> for linux/amd64, with the commit SHA stamped in. The 2-CPU server never runs a Go build. goose is built only if the server lacks that version.',
        'SSH uses a pinned host key: trusting whatever answers first would hand a root deploy key to anyone on the route. Files go as one tar stream, because the server has no rsync.'],
      refs: ['.github/workflows/deploy.yml::GOOSE_VERSION', 'deploy/Dockerfile::ENTRYPOINT'] },

    { title: 'Datastores and a backup', short: 'Backup', tag: 'How it works',
      show: ['github', 'verify', 'build', 'upload', 'stores', 'backup', 'swap', 'health', 'runner', 'onserver'],
      focus: ['upload', 'stores', 'backup'], hot: ['backup'],
      stats: { stage: 'pre-deploy backup' },
      flows: [{ path: ['upload', 'stores', 'backup'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'stores', text: 'no .env: stop', icon: 'lock', warn: true },
        { at: [6.25, 4, 0], text: 'newest 14 kept', icon: 'disk' },
        { at: 'upload', text: 'secrets never leave', icon: 'shield', small: true },
      ],
      changed: [
        { sign: '+', text: '.env and api.env must exist on the box' },
        { sign: '+', text: 'Postgres, ClickHouse, Redis up and healthy' },
        { sign: '+', text: 'Postgres dumped to backups/sms_predeploy_…' },
      ],
      body: ['On the server the deploy first checks that <code>.env</code> and <code>api.env</code> exist; secrets never leave the box, and a deploy that finds none stops rather than invent passwords. It brings Postgres, ClickHouse and Redis up and waits for them to be healthy.',
        'Then it dumps Postgres to <code>backups/sms_predeploy_…</code>, keeping the newest 14.'],
      refs: ['.github/workflows/deploy.yml::sms_predeploy_', 'deploy/docker-compose.yml::pg_isready'] },

    { title: 'Migrate before the swap', short: 'Migrate', tag: 'Key idea',
      show: ['github', 'verify', 'build', 'upload', 'stores', 'backup', 'migrate', 'swap', 'health', 'runner', 'onserver'],
      focus: ['backup', 'migrate', 'swap'], hot: ['migrate'],
      stats: { stage: 'migrate', serving: 'old build' },
      flows: [{ path: ['backup', 'migrate'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'migrate', text: 'as sms_migrator', icon: 'key' },
        { at: 'swap', text: 'old API still serving', icon: 'check' },
        { at: [7, 9, 0], text: 'fails: old API untouched', icon: 'shield', small: true },
      ],
      changed: [
        { sign: '+', text: 'goose, then clickhouse_migrate.py' },
        { sign: '~', text: 'Old API serves while they run' },
        { sign: '~', text: 'Every migration must suit the running code' },
      ],
      body: ['goose applies new Postgres migrations as <code>sms_migrator</code>, each once, by version. Then <code>clickhouse_migrate.py</code> runs every ClickHouse file, each written to be safe to re-run. Both happen while the old API is still serving.',
        'A failed migration stops the deploy with the old API untouched. It also means every migration must work with the code that is still running.'],
      idea: 'Schema first, code second: the old build must survive the new schema.',
      refs: ['.github/workflows/deploy.yml::clickhouse_migrate.py', 'scripts/clickhouse_migrate.py'] },

    { title: 'Swap and prove it', short: 'Swap', tag: 'How it works',
      show: ['github', 'verify', 'build', 'upload', 'stores', 'backup', 'migrate', 'swap', 'health', 'runner', 'onserver', 'polls'],
      focus: ['migrate', 'swap', 'health', 'polls'], hot: ['health'],
      stats: { stage: 'health check', serving: 'new build', commit: { v: 'new SHA', tone: 'good' } },
      flows: [{ path: ['migrate', 'swap', 'health'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'swap', text: 'stop, then boot: gap', icon: 'clock', warn: true },
        { at: 'health', text: 'commit = pushed SHA', icon: 'check' },
        { at: [9.5, 6.25, 0], text: 'up but old: no', icon: 'x', small: true },
      ],
      changed: [
        { sign: '+', text: 'Running image tagged prev, new one built' },
        { sign: '~', text: 'Old container stops before the new boots' },
        { sign: '+', text: 'Poll /healthz for ok and the pushed SHA' },
      ],
      body: ['The running image is tagged <code>prev</code> and the new one built. <code>up -d --no-deps api</code> stops the old container (up to 60 s grace) before the new one boots: Postgres retry, <code>BootSMPP</code> up to 30 s, recovery, then listen. That gap is downtime. The backup timer is installed.',
        'Then the deploy polls <code>127.0.0.1:8080/healthz</code> up to 30 times, 3 seconds apart, until it reports <code>"status":"ok"</code> and a <code>commit</code> equal to the pushed SHA. A process that is up but old does not count.'],
      refs: ['.github/workflows/deploy.yml::healthz', 'internal/api/server.go::Server.healthz'] },

    { title: 'The new build never gets healthy', short: 'Rollback', tag: 'Case',
      show: ['github', 'verify', 'build', 'upload', 'stores', 'backup', 'migrate', 'swap', 'health', 'rollback', 'runner', 'onserver', 'polls'],
      focus: ['swap', 'health', 'rollback', 'polls'], hot: ['rollback'],
      stats: { stage: { v: 'rolled back', tone: 'bad' }, serving: 'old build', commit: 'old SHA' },
      flows: [
        { path: ['swap', 'health'], kind: 'fail', n: 1 },
        { path: ['health', 'rollback'], kind: 'fail', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'health', text: 'no ok after 90 s', icon: 'x', warn: true },
        { at: [10, 0.25, 0], text: 'prev → latest, restart', icon: 'refresh' },
        { at: 'migrate', text: 'migrations stay applied', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '+', text: 'Last log lines printed, run fails' },
        { sign: '~', text: 'prev retagged latest, started, no build' },
        { sign: '-', text: 'No prev image: nothing rolled back' },
      ],
      body: ['If 30 checks pass without a healthy answer on the new SHA, the deploy prints the container’s last log lines, retags <code>prev</code> as <code>latest</code>, starts it again without building, and fails the run.',
        'Migrations already applied stay applied, which is why they must suit the old code. A Postgres outage, or a Redis that failed after boot, also fails the check and rolls back; a Redis already down at boot leaves <code>/healthz</code> ok. With no <code>prev</code> image, nothing is rolled back.'],
      refs: ['.github/workflows/deploy.yml::prev'] },

    { title: 'Checked from outside', short: 'Public check', tag: 'How it works',
      show: ['github', 'verify', 'build', 'upload', 'stores', 'backup', 'migrate', 'swap', 'health', 'public', 'rollback', 'runner', 'onserver', 'polls'],
      focus: ['health', 'public'], hot: ['public'],
      stats: { stage: 'public check' },
      flows: [{ path: ['health', 'public'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'public', text: 'new SHA over https', icon: 'globe' },
        { at: 'build', text: '/v1/dev/*: 403 or 404', icon: 'lock' },
        { at: 'health', text: 'fails run, no rollback', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Public /healthz must report the new SHA' },
        { sign: '+', text: 'Dev reset must answer 403 or 404' },
        { sign: '~', text: 'A failure here fails the run, no rollback' },
      ],
      body: ['The loopback check would pass even if nginx or the certificate were broken. So the runner also fetches <code>https://srv2130239.hstgr.cloud/healthz</code> and requires the new SHA there.',
        'It also posts to <code>/v1/dev/reset-mock-state</code> and requires 403 or 404. This is a separate step: it matches the commit only, and a failure fails the run without rolling back. So does a failed <code>systemctl enable</code> after the swap, which leaves the new build live.'],
      refs: ['.github/workflows/deploy.yml::srv2130239.hstgr.cloud'] },

    { title: 'Nightly backups', short: 'Backups', tag: 'How it works',
      show: [...SHIP_ALL, 'runner', 'onserver', 'polls', 'nightlane'],
      focus: ['swap', 'nightly', 'nightlane'], hot: ['nightly'],
      flows: [{ path: ['swap', 'nightly'], kind: 'ok', n: 1 }],
      pills: [
        { at: 'nightly', text: 'dumps, tables, media', icon: 'disk' },
        { at: [7, 10, 0.2], text: 'up to 10 min delay', icon: 'clock', small: true },
        { at: [13, 5, 1], text: 'off-box: needs rclone', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'systemd timer, 02:30, catches up' },
        { sign: '~', text: 'Dump kept only if complete, with the ledger' },
        { sign: '~', text: 'Off-box only with BACKUP_RCLONE_TARGET' },
      ],
      body: ['A systemd timer runs at 02:30 with up to 10 minutes of random delay, and catches up after downtime. It dumps Postgres and keeps it only if the dump is complete and contains the wallet ledger, exports every ClickHouse table, and tars <code>/var/lib/relay</code>. Each keeps 14 copies.',
        'Off-box copies happen only once <code>BACKUP_RCLONE_TARGET</code> is set; until then they protect against mistakes, not against losing the machine.'],
      refs: ['deploy/relay-backup.timer::OnCalendar', 'deploy/relay-backup.sh::BACKUP_RCLONE_TARGET'] },

    { title: 'What to remember', short: 'Summary', tag: 'Insight',
      show: [...SHIP_ALL, 'runner', 'onserver', 'polls', 'nightlane'],
      focus: [...SHIP_ALL], hot: ['health'],
      stats: { stage: { v: 'live', tone: 'good' }, serving: 'new build', commit: 'new SHA' },
      flows: [{ path: ['github', 'verify', 'build', 'upload', 'stores', 'backup', 'migrate', 'swap', 'health', 'public'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'health', text: 'proved by commit', icon: 'check', tone: 'green' },
        { at: [4.75, -3, 0], text: 'old image put back', icon: 'refresh' },
        { at: [11.75, 4.25, 0], text: 'short outage per swap', icon: 'clock', small: true },
      ],
      changed: [
        { sign: '~', text: 'Failure before the swap: old API serves' },
        { sign: '~', text: 'Failed health check: old image back' },
        { sign: '+', text: 'Nightly backups; drift test on every push' },
      ],
      body: ['Gates, build, upload, datastores, backup, migrate, swap, verify by commit, verify from outside. A failure before the swap leaves the old API serving; a failed health check puts the old image back; later failures only fail the run. Each swap has a short outage.',
        'Every night the data is backed up again. The drift test checks that this course’s code references and screens still exist.'] },
  ],
});

/* ---------------------------------------------------------------- Logs, health and incidents

   Three screen rows, read left to right:
     top       Deploy, monitor [-1.5,5.5] → /healthz [0,4] ← API;  Spill [2,2] ⇢ ClickHouse · lane "kept one year"
     request   Request [-0.5,11.5] → nginx [1.5,9.5] → API [3.5,7.5] → ServerLog [5.5,5.5] → ClickHouse [7.5,3.5]
               · lane "docker stdout, raw values"
     metrics   Postgres [4.5,13.5] ← loops [6.5,11.5] → Metrics [8.5,9.5] → Incidents [10.5,7.5] · lane "ring of 100"
               API → Metrics */
const LOG_ALL = ['customer', 'nginx', 'api', 'serverlog', 'spill', 'ch', 'healthz', 'probe', 'metrics', 'incidents', 'loops', 'pg'];
RELAY.lesson({
  id: 'logs-health', chapter: 'ops', order: 4, title: 'Logs, health and incidents', minutes: 7, level: 'Intermediate',
  summary: 'Where Relay’s logs go and what they hide, what /healthz really checks, and how incidents are counted.',
  learn: [
    { text: 'Where a log line ends up', at: 1 },
    { text: 'What is redacted or masked', at: 3 },
    { text: 'When /healthz says degraded', at: 5 },
    { text: 'What counts as an incident', at: 6 },
  ],
  stats: [
    { id: 'health', label: '/healthz', icon: 'gauge' },
    { id: 'log', label: 'Log path', icon: 'list' },
    { id: 'incidents', label: 'Incidents', icon: 'alert' },
  ],

  scene: {
    label: 'Logs, health and metrics',
    nodes: [
      { id: 'customer', kind: 'crowd', at: [-0.5, 11.5], size: [2.6, 2], count: 6, tone: 'mint', label: 'Request', sub: 'dashboard or API' },
      { id: 'nginx', kind: 'block', at: [1.5, 9.5], size: 1.6, height: 0.9, tone: 'sand', icon: 'shield', label: 'nginx', sub: 'path, no query' },
      { id: 'api', kind: 'block', at: [3.5, 7.5], tone: 'blue', icon: 'cpu', label: 'API', sub: 'JSON slog' },
      { id: 'serverlog', kind: 'block', at: [5.5, 5.5], size: 1.6, height: 0.9, tone: 'green', icon: 'list', label: 'ServerLog', sub: 'queue 50,000' },
      { id: 'spill', kind: 'disk', at: [2, 2], tone: 'sand', icon: 'disk', label: 'Spill folder', sub: 'when ClickHouse fails' },
      { id: 'ch', kind: 'db', at: [7.5, 3.5], tone: 'orange', icon: 'database', label: 'ClickHouse', sub: 'server_log, 1 year' },
      { id: 'healthz', kind: 'block', at: [0, 4], size: 1.6, height: 0.9, tone: 'mint', icon: 'gauge', label: '/healthz', sub: 'postgres, redis' },
      { id: 'probe', kind: 'server', at: [-1.5, 6], tone: 'slate', icon: 'eye', label: 'Deploy,\nmonitor', sub: 'want status ok' },
      { id: 'metrics', kind: 'block', at: [8.5, 9.5], size: 1.6, height: 0.9, tone: 'blue', icon: 'chart', label: 'Metrics', sub: 'in-process' },
      { id: 'incidents', kind: 'block', at: [10.5, 7.5], size: 1.6, height: 0.9, tone: 'rose', icon: 'alert', label: 'Incidents', sub: '5xx, slow, panic' },
      { id: 'loops', kind: 'block', at: [6.5, 11.5], size: 1.6, height: 0.9, tone: 'slate', icon: 'refresh', label: 'Supervised\nloops', sub: 'panics recovered' },
      { id: 'pg', kind: 'db', at: [4.5, 13.5], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'access logs, 1 year' },
    ],
    wires: [
      { id: 'l-cust-nginx', from: 'customer', to: 'nginx', via: [[1.5, 11.5]] },
      { id: 'l-nginx-api', from: 'nginx', to: 'api', via: [[3.5, 9.5]] },
      { id: 'l-api-log', from: 'api', to: 'serverlog', via: [[5.5, 7.5]] },
      { id: 'l-log-ch', from: 'serverlog', to: 'ch', via: [[7.5, 5.5]] },
      { id: 'l-log-spill', from: 'serverlog', to: 'spill' },
      { id: 'l-spill-ch', from: 'spill', to: 'ch', dash: true },
      { id: 'l-api-health', from: 'api', to: 'healthz' },
      { id: 'l-probe-health', from: 'probe', to: 'healthz', via: [[0, 6]] },
      { id: 'l-api-metrics', from: 'api', to: 'metrics', via: [[8.5, 7.5]] },
      { id: 'l-metrics-inc', from: 'metrics', to: 'incidents', via: [[10.5, 9.5]] },
      { id: 'l-loops-metrics', from: 'loops', to: 'metrics', via: [[8.5, 11.5]] },
      { id: 'l-loops-pg', from: 'loops', to: 'pg', via: [[6.5, 13.5]] },
    ],
    lanes: [
      { id: 'stdout', from: [8.75, 2.25], to: [11.75, -0.75], label: 'docker stdout, raw values' },
      { id: 'year', from: [3.25, 0.75], to: [5.5, -1.5], label: 'kept one year' },
      { id: 'ring', from: [11.75, 6.25], to: [13.5, 4.5], label: 'ring of 100' },
    ],
  },

  steps: [
    { title: 'When something breaks at 2 a.m.', short: 'The problem', tag: 'Problem',
      show: ['customer', 'nginx', 'api', 'healthz', 'probe'],
      focus: ['customer', 'api'],
      stats: { health: '?', log: '?', incidents: '?' },
      flows: [{ path: ['customer', 'nginx', 'api'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'customer', text: 'failed sends', icon: 'x', warn: true },
        { at: 'api', text: 'phones, emails, secrets', icon: 'lock', warn: true },
        { at: 'probe', text: 'process healthy?', icon: 'gauge', small: true },
      ],
      changed: [
        { sign: '+', text: 'Find the requests, the answer and why' },
        { sign: '~', text: 'Logs kept a year must not leak' },
      ],
      body: ['A customer reports failed sends. The on-call engineer needs to find that customer’s requests, see what the API answered and why, and know whether the process and its databases are healthy.',
        'The same logs must not become a leak: they are kept a year, and requests carry phone numbers, emails and secrets.'] },

    { title: 'One log line, two places', short: 'server_log', tag: 'How it works',
      show: ['customer', 'nginx', 'api', 'healthz', 'probe', 'serverlog', 'ch', 'stdout'],
      focus: ['api', 'serverlog', 'ch', 'stdout'], hot: ['serverlog'],
      stats: { log: 'stdout + ClickHouse' },
      flows: [{ path: ['api', 'serverlog', 'ch'], kind: 'ok', n: 3 }],
      pills: [
        { at: 'serverlog', text: 'queue 50,000 lines', icon: 'list' },
        { at: 'ch', text: 'batches of 10,000', icon: 'layers' },
        { at: [9.5, 0, 0.5], text: 'full: stdout only', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '+', text: 'slog JSON to stdout, docker keeps it' },
        { sign: '+', text: 'Each line queued for server_log' },
        { sign: '~', text: 'Queue full: dropped from ClickHouse only' },
      ],
      body: ['The API logs JSON with <code>log/slog</code> to stdout, which docker keeps. A handler wrapped around it also queues each line for ClickHouse’s <code>server_log</code>: request id, route, status, duration, tenant, user, client address and error code.',
        'The queue holds 50,000 lines and is written in batches of up to 10,000. If it is full, a line is dropped from ClickHouse but still reaches stdout.'],
      refs: ['internal/store/server_log.go::ServerLog.Handler', 'internal/store/server_log.go::serverLogQueue=50_000', 'internal/store/server_log.go::serverLogBatch=10_000', 'internal/store/server_log.go::ServerLog.Run'] },

    { title: 'Never a hole in the log', short: 'Spill', tag: 'How it works',
      show: ['customer', 'nginx', 'api', 'healthz', 'probe', 'serverlog', 'ch', 'stdout', 'spill'],
      focus: ['serverlog', 'spill', 'ch'], hot: ['spill'],
      stats: { log: 'spilled to disk' },
      flows: [
        { path: ['serverlog', 'spill'], kind: 'ok', n: 2 },
        { path: ['spill', 'ch'], kind: 'ok', n: 1, delay: 1.2 },
      ],
      pills: [
        { at: 'ch', text: 'refused a batch', icon: 'x', warn: true },
        { at: 'spill', text: 'retry every 30 s', icon: 'refresh' },
        { at: 'serverlog', text: 'queue keeps draining', icon: 'list', small: true },
      ],
      changed: [
        { sign: '+', text: 'Refused batch written to disk' },
        { sign: '+', text: 'Offered again every 30 seconds' },
        { sign: '-', text: 'No minutes erased by an outage' },
      ],
      body: ['A batch ClickHouse refuses is not dropped. It is written to <code>/var/lib/relay/server-log</code> and offered again every 30 seconds until ClickHouse takes it, while the queue keeps draining.',
        'An outage delays the log instead of erasing the very minutes you will want to read afterwards.'],
      refs: ['internal/store/server_log.go::ServerLog.SpillTo', 'internal/store/server_log.go::spillRetry=30 * time.Second'] },

    { title: 'Secrets and people stay out', short: 'Redaction', tag: 'Key idea',
      show: ['customer', 'nginx', 'api', 'healthz', 'probe', 'serverlog', 'ch', 'stdout', 'spill'],
      focus: ['nginx', 'api', 'serverlog', 'stdout'], hot: ['api'],
      flows: [
        { path: ['customer', 'nginx', 'api'], kind: 'msg', n: 1 },
        { path: ['api', 'serverlog', 'ch'], kind: 'ok', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'api', text: 'to=+******3210', icon: 'eye' },
        { at: 'serverlog', text: 'token → [redacted]', icon: 'lock' },
        { at: [-2.25, 8.75, 0], text: 'path, no query string', icon: 'shield' },
      ],
      changed: [
        { sign: '+', text: 'Named secret attributes stored [redacted]' },
        { sign: '~', text: 'Query strings masked in both copies' },
        { sign: '~', text: 'Docker stdout keeps raw values and paths' },
      ],
      body: ['In the ClickHouse copy, attributes named exactly <code>token</code>, <code>password</code>, <code>secret</code>, <code>email_hash</code>, <code>otp</code> or <code>authorization</code> are stored as <code>[redacted]</code>. Docker’s stdout log keeps the raw values and full paths. Query strings are masked in both: a phone number keeps its last four digits, an email only its domain.',
        'nginx’s access log uses a format that names the path but never the query string, because searches carry phone numbers and emails.'],
      idea: 'The year-long copy is redacted; the container’s stdout is not.',
      refs: ['internal/store/server_log.go::serverLogRow.set', 'internal/api/logging.go::maskPersonal', 'deploy/nginx/relay-api.conf::relay_no_query'] },

    { title: 'Kept for a year', short: 'Retention', tag: 'How it works',
      show: ['customer', 'nginx', 'api', 'healthz', 'probe', 'serverlog', 'ch', 'stdout', 'spill', 'loops', 'pg', 'year'],
      focus: ['ch', 'pg', 'loops', 'year'], hot: ['loops'],
      flows: [{ path: ['loops', 'pg'], kind: 'ok', n: 1 }],
      pills: [
        { at: 'ch', text: 'TTL 365 days', icon: 'clock' },
        { at: 'pg', text: 'log_retention() 365 days', icon: 'database' },
        { at: 'loops', text: 'purge every hour', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'server_log: 365-day TTL' },
        { sign: '~', text: 'Migration 00093: 90 days → a year' },
        { sign: '~', text: 'main.go comment still says 90 days' },
      ],
      body: ['<code>server_log</code> has a 365-day TTL. In Postgres, the access log and other log tables are purged every hour of rows older than <code>log_retention()</code>, which migration 00093 raised from 90 days to a year.',
        'The comment above the <code>log-retention</code> loop in <code>main.go</code> still says 90 days; the migration is the truth.'],
      refs: ['db/clickhouse/013_server_log_one_year.sql', 'db/migrations/00093_logs_kept_one_year.sql::log_retention', 'internal/store/access_log.go::PurgeExpiredLogs'] },

    { title: '/healthz and /readyz', short: 'Health', tag: 'How it works',
      show: ['customer', 'nginx', 'api', 'healthz', 'probe', 'serverlog', 'ch', 'stdout', 'spill', 'loops', 'pg', 'year'],
      focus: ['api', 'healthz', 'probe'], hot: ['healthz'],
      stats: { health: { v: 'ok', tone: 'good' } },
      flows: [
        { path: ['probe', 'healthz'], kind: 'msg', n: 2 },
        { path: ['healthz', 'probe'], kind: 'ok', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'healthz', text: '{status, checks, commit}', icon: 'check' },
        { at: [4.75, 9, 0], text: 'PG or Redis down: 503', icon: 'x', warn: true },
        { at: 'probe', text: '/readyz: Postgres, 2 s', icon: 'clock', small: true },
      ],
      changed: [
        { sign: '+', text: 'Pings Postgres, and Redis if up at boot' },
        { sign: '~', text: 'ClickHouse, carrier: reported, never fail it' },
        { sign: '+', text: 'Returns the running commit' },
      ],
      body: ['<code>/healthz</code> pings Postgres, and Redis if it was connected at boot; either down makes it 503 <code>"degraded"</code>. ClickHouse and the carrier are reported but never fail it: a node that can still serve sign-in, billing and compliance should not be pulled. It also returns the running commit, which the deploy relies on.',
        '<code>/readyz</code> asks only whether Postgres answers within 2 seconds.'],
      refs: ['internal/api/server.go::Server.healthz', 'internal/api/observability.go::Server.readiness'] },

    { title: 'Metrics and incidents', short: 'Metrics', tag: 'How it works',
      show: [...LOG_ALL, 'stdout', 'year', 'ring'],
      focus: ['api', 'metrics', 'incidents', 'loops', 'ring'], hot: ['metrics'],
      stats: { incidents: '5xx, slow, panics' },
      flows: [{ path: ['api', 'metrics', 'incidents'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'metrics', text: 'slow ≥ 250 ms', icon: 'clock' },
        { at: 'incidents', text: 'lost on restart', icon: 'alert', warn: true },
        { at: [4.75, 9, 0], text: 'nginx blocks /metrics', icon: 'lock', small: true },
      ],
      changed: [
        { sign: '+', text: 'Route timings in-process, not Prometheus' },
        { sign: '+', text: 'Incident: 5xx, ≥ 250 ms, or a loop panic' },
        { sign: '~', text: 'Ring of 100 in memory' },
      ],
      body: ['Route timings and counters live inside the process, not in Prometheus, so they keep working when the network does not. nginx blocks <code>/metrics</code>; the API also wants <code>METRICS_TOKEN</code> when one is set, and the example env leaves it empty. Read it on the server.',
        'An incident is a 5xx, a request of 250 ms or more, or a supervised-loop panic. A code comment puts p95 under 12 ms; nothing measures it continuously. Incidents sit in an in-memory ring of 100, lost on restart.'],
      refs: ['internal/api/observability.go::slowRequestThreshold=250 * time.Millisecond', 'internal/api/observability.go::Metrics.RecordIncident', 'internal/api/observability.go::Server.metrics'] },

    { title: 'A background loop panics', short: 'Panic', tag: 'Case',
      show: [...LOG_ALL, 'stdout', 'year', 'ring'],
      focus: ['loops', 'metrics', 'incidents', 'api', 'customer', 'nginx'], hot: ['loops'],
      stats: { incidents: { v: '+1 worker_panic', tone: 'bad' }, health: 'ok' },
      flows: [
        { path: ['loops', 'metrics', 'incidents'], kind: 'fail', n: 2 },
        { path: ['customer', 'nginx', 'api'], kind: 'msg', n: 2 },
      ],
      pills: [
        { at: 'loops', text: 'nil map in reconciler', icon: 'x', warn: true },
        { at: 'incidents', text: '+1 worker_panic', icon: 'alert' },
        { at: 'api', text: 'still serving', icon: 'check', tone: 'green' },
      ],
      changed: [
        { sign: '+', text: 'Supervise recovers and logs the stack' },
        { sign: '+', text: 'worker_panic recorded, retried next tick' },
        { sign: '~', text: 'Unsupervised panic: process ends, restarts' },
      ],
      body: ['A panic in a goroutine takes down the whole process, not just that goroutine. A nil map access in the reconciler would end the API for every tenant.',
        '<code>Supervise</code> recovers it, logs the panic with its stack, records a <code>worker_panic</code> incident and tries again on the next tick. Requests keep being served throughout.',
        'Only the 12 supervised loops have this net. A panic in a webhook worker, the campaign runner, the settler, the writer or the journal still ends the process, and Docker restarts it.'],
      refs: ['internal/platform/resilience/resilience.go::Supervise', 'cmd/control-api/main.go::run'] },

    { title: 'What to remember', short: 'Summary', tag: 'Insight',
      show: [...LOG_ALL, 'stdout', 'year', 'ring'],
      focus: [...LOG_ALL], hot: ['api'],
      stats: { health: 'ok', log: 'stdout + ClickHouse', incidents: 'counted' },
      flows: [
        { path: ['customer', 'nginx', 'api', 'serverlog', 'ch'], kind: 'ok', n: 2 },
        { path: ['api', 'metrics', 'incidents'], kind: 'ok', n: 1 },
      ],
      pills: [
        { at: 'ch', text: 'redacted, one year', icon: 'lock' },
        { at: 'healthz', text: 'PG or boot Redis only', icon: 'gauge' },
        { at: 'metrics', text: 'in-process', icon: 'chart', small: true },
      ],
      changed: [
        { sign: '~', text: 'stdout and ClickHouse; spill, never lose' },
        { sign: '~', text: '/healthz fails on PG or boot-time Redis' },
        { sign: '+', text: 'Incidents: 5xx, slow, recovered panics' },
      ],
      body: ['Every log line goes to stdout and to ClickHouse, and spills to disk rather than vanish. The year-long ClickHouse copy redacts secrets; both mask phone numbers and emails in queries.',
        '<code>/healthz</code> fails only on Postgres, or on a Redis it connected to at boot, and reports the commit. Metrics are in-process, and incidents are 5xx, slow requests and recovered loop panics.'] },
  ],
});
}
