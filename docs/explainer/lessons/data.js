/* Isometric build, chapter "Where data lives": four lessons.
   Text is the fact-checked chapter in ../lessons/data.js; the scenes are laid out for the
   isometric floor described in CONTRACT.md (screen x grows with gx - gy, screen y with gx + gy).
   Tones follow WRITING_LESSONS.md: Postgres violet, ClickHouse orange, Redis rose, disk logs
   sand, the API and its handlers blue, customers mint or green, operators slate. */

/* ---------------------------------------------------------------- Postgres

   Slots are 3⅓ tiles apart (gx, gy in 1, 4.33, 7.67, 11), so every wire runs straight along
   one floor axis:
     gx = 1      Shop [1,0.5] → Tenant handler [1,4.33] ← Bank [1,7.67]
     gy = 4.33   handler → WithTenant [4.33,4.33] → Postgres [7.67,4.33] → wallet_ledger [11,4.33]
     gx = 7.67   sms_migrator [7.67,1] ⇢ Postgres ← Operator pool [7.67,7.67] ← Public + workers [7.67,11]
     gy = 7.67   Operators [4.33,7.67] → Operator pool */
RELAY.lesson({
  id: 'postgres-rls', chapter: 'data', order: 1, title: 'Postgres and tenant isolation', minutes: 8, level: 'Intermediate',
  summary: 'Why money and configuration live in Postgres, and how row-level security keeps every tenant inside its own rows.',
  learn: [
    { text: 'What Postgres holds, by area', at: 1 },
    { text: 'How one setting scopes every query to a tenant', at: 3 },
    { text: 'Why a forgotten scope shows nothing, not everything', at: 4 },
    { text: 'How operators see across tenants without a bypass role', at: 5 },
    { text: 'Why the ledger can only grow', at: 7 },
  ],
  stats: [
    { id: 'scope', label: 'app.tenant_id', icon: 'key' },
    { id: 'rows', label: 'Rows visible', icon: 'eye' },
    { id: 'policies', label: 'RLS policies', icon: 'shield' },
  ],

  scene: {
    label: 'Tenant and operator paths into Postgres',
    nodes: [
      { id: 'shop', kind: 'crowd', at: [0, -0.4], tone: 'green', count: 6, size: [2.2, 1.4], label: 'Shop', sub: 'tenant B' },
      { id: 'handler', kind: 'block', at: [0, 4.33], tone: 'blue', icon: 'cpu', size: 1.7, label: 'Tenant\nhandler', sub: 'internal/api' },
      { id: 'bank', kind: 'crowd', at: [0, 8.67], tone: 'mint', count: 6, size: [2.2, 1.4], label: 'Bank', sub: 'tenant A' },
      { id: 'withtenant', kind: 'block', at: [4.33, 4.33], tone: 'blue', icon: 'lock', size: 1.7, label: 'WithTenant', sub: 'one transaction' },
      { id: 'pg', kind: 'db', at: [8.67, 4.33], tone: 'violet', icon: 'database', size: 1.9, label: 'Postgres', sub: 'RLS on tenant tables' },
      { id: 'ledger', kind: 'block', at: [13, 4.33], tone: 'violet', icon: 'receipt', size: 1.5, height: 0.8, label: 'wallet_ledger', sub: 'append-only' },
      { id: 'migrator', kind: 'server', at: [8.67, 0], tone: 'slate', icon: 'key', label: 'sms_migrator', sub: 'runs goose' },
      { id: 'oppool', kind: 'block', at: [8.67, 8.67], tone: 'slate', icon: 'key', size: 1.7, label: 'Operator pool', sub: 'app.operator=on' },
      { id: 'operator', kind: 'crowd', at: [4.33, 8.67], tone: 'slate', count: 3, size: [1.8, 1.2], label: 'Operators', sub: '/v1/operator/*' },
      { id: 'public', kind: 'block', at: [8.67, 13], tone: 'sand', icon: 'globe', size: 1.6, label: 'Public +\nworkers', sub: 'links, webhooks' },
    ],
    wires: [
      { id: 'w-shop-handler', from: 'shop', to: 'handler', via: [] },
      { id: 'w-bank-handler', from: 'bank', to: 'handler', via: [] },
      { id: 'w-handler-with', from: 'handler', to: 'withtenant', via: [] },
      { id: 'w-with-pg', from: 'withtenant', to: 'pg', via: [] },
      { id: 'w-pg-ledger', from: 'pg', to: 'ledger', via: [] },
      { id: 'w-migrator-pg', from: 'migrator', to: 'pg', via: [], dash: true },
      { id: 'w-oppool-pg', from: 'oppool', to: 'pg', via: [] },
      { id: 'w-operator-oppool', from: 'operator', to: 'oppool', via: [] },
      { id: 'w-public-oppool', from: 'public', to: 'oppool', via: [] },
    ],
    lanes: [
      { id: 'txn', from: [3, -0.4], to: [6.6, -0.4], label: 'one transaction' },
    ],
  },

  steps: [
    { title: 'Many tenants, one database', short: 'The problem', tag: 'Problem',
      show: ['shop', 'bank', 'handler', 'pg'],
      focus: ['shop', 'bank', 'handler', 'pg'],
      stats: { scope: '–', rows: '–', policies: '–' },
      flows: [
        { path: ['shop', 'handler'], kind: 'msg', n: 2 },
        { path: ['bank', 'handler'], kind: 'msg', n: 2, delay: 0.4 },
      ],
      pills: [
        { at: 'pg', text: 'two tenants, one table', icon: 'database' },
        { at: 'handler', text: 'one forgotten WHERE', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'A bank and a shop share the same tables' },
        { sign: '~', text: 'Isolation cannot rest on every handler' },
      ],
      body: ['A bank and a shop both use Relay. Their contacts, templates and wallets sit in the same Postgres tables, side by side.',
        'If isolation depended on every query remembering <code>WHERE tenant_id = …</code>, one forgotten clause in one handler would show the bank’s customers to the shop. Relay does not trust handlers to remember.'],
      idea: 'Isolation is enforced by the database itself, so a bug in a handler cannot cross a tenant boundary.' },

    { title: 'Postgres is the system of record', short: 'What it holds', tag: 'How it works',
      show: ['shop', 'bank', 'handler', 'pg', 'ledger'],
      focus: ['pg', 'ledger'], hot: ['pg'],
      stats: { policies: '≈80 + 32' },
      flows: [{ path: ['pg', 'ledger'], kind: 'money', n: 2 }],
      pills: [
        { at: 'pg', text: '94 goose migrations', icon: 'layers' },
        { at: 'ledger', text: 'money lives here', icon: 'wallet' },
      ],
      changed: [
        { sign: '+', text: 'Identity, compliance, money, audience, sends' },
        { sign: '+', text: 'Developer and operator tables too' },
        { sign: '~', text: 'Pool: up to 32 connections, 8 kept open' },
      ],
      body: ['Postgres holds everything that must be exactly right: identity (tenants, users, sessions), compliance (registrations, sender ids, templates), money (wallets, ledger, rates, invoices), audience (contacts, suppressions, consent), sends (campaigns, journeys), developer (API keys, webhooks) and operator tables (routes, connections, audit).',
        'The API holds up to 32 connections and keeps 8 open. pgx’s default of four made a hundred answers wait up to 650 ms for a connection while Postgres sat at a third of a core.'],
      refs: ['internal/store/pool.go::Open', 'internal/store/pool.go::defaultMaxConns=32', 'internal/store/pool.go::defaultMinConns=8', 'db/migrations/00001_tenants.sql'] },

    { title: 'Tenant policies read one setting', short: 'RLS policies', tag: 'Key idea',
      show: ['shop', 'bank', 'handler', 'pg', 'ledger'],
      focus: ['pg'], hot: ['pg'],
      flows: [
        { path: ['shop', 'handler'], kind: 'msg', n: 1 },
        { path: ['bank', 'handler'], kind: 'msg', n: 1, delay: 0.5 },
      ],
      pills: [
        { at: 'pg', text: 'current_tenant_id()', icon: 'filter' },
        { at: 'handler', text: 'unset or empty → NULL', icon: 'check', tone: 'green' },
      ],
      changed: [
        { sign: '+', text: 'Policy: tenant_id = current_tenant_id()' },
        { sign: '+', text: '32 more policies admit operator connections' },
        { sign: '~', text: 'A function, not an inline current_setting' },
      ],
      body: ['Tenant tables have row-level security on, most of them forced, with a policy of the form <code>tenant_id = current_tenant_id()</code>. About 80 tenant policies read <code>current_tenant_id()</code>; 32 more admit operator connections. A few operator-owned tables, such as <code>rate_overrides</code> and the logs, have none.',
        '<code>current_tenant_id()</code> reads the setting <code>app.tenant_id</code>. It is a function, not an inline <code>current_setting</code>, because of a bug the isolation tests caught: a pooled connection resets the setting to an empty string, and <code>\'\'::uuid</code> threw an intermittent 500.'],
      idea: 'The function turns “never set” and “reset to empty” into NULL, and a NULL comparison matches no row.',
      refs: ['db/migrations/00002_current_tenant_id.sql::current_tenant_id', 'db/migrations/00009_wallet.sql::tenant_isolation'] },

    { title: 'WithTenant scopes one transaction', short: 'WithTenant', tag: 'How it works',
      show: ['shop', 'bank', 'handler', 'pg', 'ledger', 'withtenant', 'txn'],
      focus: ['bank', 'handler', 'withtenant', 'pg', 'txn'], hot: ['withtenant'],
      stats: { scope: 'tenant A', rows: 'A only' },
      flows: [{ path: ['bank', 'handler', 'withtenant', 'pg'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'withtenant', text: 'set_config(…, true)', icon: 'lock' },
        { at: 'pg', text: 'only the bank’s rows', icon: 'filter' },
      ],
      changed: [
        { sign: '+', text: 'Transaction opened, app.tenant_id set' },
        { sign: '~', text: 'is_local = true: gone at commit' },
        { sign: '~', text: 'Written only in package store' },
      ],
      body: ['A tenant handler never queries the pool directly. It calls <code>store.WithTenant</code>, which opens a transaction, sets <code>app.tenant_id</code> with <code>is_local = true</code>, runs the handler’s queries, and commits.',
        'Transaction-local matters: connections are pooled, so a session-wide setting would carry one tenant’s scope onto the next request that borrowed the same connection. The setting is written only in package <code>store</code>: by <code>WithTenant</code>, and by the ledger’s batch append, which scopes each entry itself.'],
      refs: ['internal/store/pool.go::WithTenant', 'internal/store/wallet.go::AppendLedgerEntries'] },

    { title: 'A handler forgets WithTenant', short: 'Forgotten scope', tag: 'Case',
      show: ['shop', 'bank', 'handler', 'pg', 'ledger', 'withtenant', 'txn'],
      focus: ['shop', 'handler', 'pg'], hot: ['pg'],
      stats: { scope: { v: 'unset', tone: 'bad' }, rows: { v: '0', tone: 'bad' } },
      flows: [
        { path: ['shop', 'handler'], kind: 'msg', n: 1, once: true },
        { path: ['handler', 'withtenant', 'pg'], kind: 'fail', n: 1, once: true, delay: 1, label: 'straight on the pool' },
      ],
      pills: [
        { at: 'withtenant', text: 'skipped', icon: 'x', warn: true },
        { at: 'pg', text: 'NULL matches no row', icon: 'filter', warn: true },
      ],
      changed: [
        { sign: '+', text: 'A query runs straight on the pool' },
        { sign: '~', text: 'current_tenant_id() returns NULL' },
        { sign: '-', text: 'Every row filtered out: an empty list' },
      ],
      body: ['Suppose a new handler runs its query straight on the pool. <code>app.tenant_id</code> was never set in that transaction, <code>current_tenant_id()</code> returns NULL, and every policy filters every row out.',
        'The handler gets an empty list, not someone else’s data. The bug is visible on the first test instead of becoming a leak in production.'],
      idea: 'Row-level security here fails closed: an unscoped query reads nothing.',
      refs: ['db/migrations/00002_current_tenant_id.sql::current_tenant_id'] },

    { title: 'Operators see across tenants', short: 'Operator pool', tag: 'How it works',
      show: ['shop', 'bank', 'handler', 'pg', 'ledger', 'withtenant', 'txn', 'oppool', 'operator', 'public'],
      focus: ['operator', 'oppool', 'pg', 'public'], hot: ['oppool'],
      stats: { scope: 'app.operator=on', rows: 'all tenants' },
      flows: [
        { path: ['operator', 'oppool', 'pg'], kind: 'msg', n: 3 },
        { path: ['public', 'oppool', 'pg'], kind: 'msg', n: 2, delay: 0.7 },
      ],
      pills: [
        { at: 'oppool', text: 'no BYPASSRLS role', icon: 'shield' },
        { at: 'public', text: 'own WHERE, not RLS', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'A second pool sets app.operator = on' },
        { sign: '~', text: 'Policies from 00019 admit its rows' },
        { sign: '+', text: 'Public endpoints and workers use it too' },
      ],
      body: ['The operator console must read every tenant, which is exactly what RLS prevents. Relay does not give operators a <code>BYPASSRLS</code> role: one leaked connection string would void every policy, everywhere, silently.',
        'Instead a second pool sets <code>app.operator = on</code> on every connection, for the whole session, and policies from migration 00019 onwards admit rows while it is on. Operator handlers reach it through <code>Server.operatorPool</code>.',
        'It never answers a tenant session. But public endpoints (short links, branding, media, unsubscribe), carrier webhooks, inbound SMS, some RCS handlers and background workers use it too, and there isolation rests on each query’s own <code>WHERE</code> clause, not on RLS.'],
      idea: 'Tenant sessions never use the operator pool; code that does must scope its own queries.',
      refs: ['internal/store/pool.go::OpenOperatorPool', 'db/migrations/00019_operator_visibility.sql::acting_as_operator', 'internal/api/operator.go::Server.operatorPool', 'internal/api/links.go::Server.followLink', 'internal/api/media.go::Server.servePublicArtwork'] },

    { title: 'Two roles, two jobs', short: 'DB roles', tag: 'Key idea',
      show: ['shop', 'bank', 'handler', 'pg', 'ledger', 'withtenant', 'txn', 'oppool', 'operator', 'public', 'migrator'],
      focus: ['withtenant', 'pg', 'migrator'], hot: ['migrator'],
      flows: [{ path: ['migrator', 'pg'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'migrator', text: 'deploys, dev hooks', icon: 'key' },
        { at: 'withtenant', text: 'sms_app: every policy', icon: 'lock' },
        { at: 'pg', text: 'admin URL in api.env', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'sms_app: grants, bound by every policy' },
        { sign: '+', text: 'sms_migrator: owns tables, runs goose' },
        { sign: '~', text: 'Migrator pool only with dev endpoints' },
      ],
      body: ['The API logs in as <code>sms_app</code>: it has grants on the tables and is bound by every policy. <code>sms_migrator</code> owns the tables, and the deploy uses it to run goose migrations before the new API starts.',
        'The process opens a migrator pool only when <code>ENABLE_DEV_ENDPOINTS</code> is on. Today the example <code>api.env</code> still puts <code>DATABASE_ADMIN_URL</code>, the <code>sms_migrator</code> connection string, in its environment, and dev endpoints are refused only with <code>APP_ENV=production</code>, which the example env leaves unset.'],
      refs: ['db/migrations/00001_tenants.sql::sms_app', 'deploy/api.env.example::DATABASE_ADMIN_URL', 'deploy/api.env.example::APP_ENV', 'cmd/control-api/main.go::run'] },

    { title: 'The ledger can only grow', short: 'Ledger', tag: 'Case',
      show: ['shop', 'bank', 'handler', 'pg', 'ledger', 'withtenant', 'txn', 'oppool', 'operator', 'public', 'migrator'],
      focus: ['pg', 'ledger'], hot: ['ledger'],
      flows: [{ path: ['pg', 'ledger'], kind: 'money', n: 3 }],
      pills: [
        { at: 'ledger', text: 'UPDATE or DELETE raises', icon: 'x', warn: true },
        { at: 'pg', text: 'fix: a compensating row', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'reject_ledger_mutation on UPDATE, DELETE' },
        { sign: '~', text: 'Audit log: expired rows purged hourly' },
        { sign: '~', text: 'Neither trigger covers TRUNCATE' },
      ],
      body: ['Every hold, charge and refund is a row in <code>wallet_ledger</code>. A trigger, <code>reject_ledger_mutation</code>, raises an error on any UPDATE or DELETE, so a mistake is corrected with a compensating row, never by editing history.',
        'The migration says why: a convention that lives only in code review stops holding the first time someone runs a “quick fix” script against the database.',
        'The operator audit log has a similar trigger, except that since migration 00090 rows older than <code>log_retention()</code> may be deleted, and <code>purge_expired_logs()</code> does so hourly. Neither trigger covers <code>TRUNCATE</code>.'],
      refs: ['db/migrations/00009_wallet.sql::reject_ledger_mutation', 'db/migrations/00018_operator.sql::reject_audit_mutation', 'db/migrations/00090_access_log_and_impersonation.sql::reject_audit_mutation'] },

    { title: 'What to remember', short: 'Summary', tag: 'Insight',
      show: ['shop', 'bank', 'handler', 'pg', 'ledger', 'withtenant', 'txn', 'oppool', 'operator', 'public', 'migrator'],
      focus: ['shop', 'bank', 'handler', 'withtenant', 'pg', 'ledger', 'oppool', 'operator', 'public', 'migrator'], hot: ['pg'],
      stats: { scope: 'per transaction', rows: 'own only' },
      flows: [
        { path: ['bank', 'handler', 'withtenant', 'pg'], kind: 'msg', n: 2 },
        { path: ['operator', 'oppool', 'pg'], kind: 'msg', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'pg', text: 'no scope, no rows', icon: 'filter' },
        { at: 'ledger', text: 'edits rejected', icon: 'x' },
      ],
      changed: [
        { sign: '~', text: 'Isolation lives in the database' },
        { sign: '~', text: 'Operators and workers: their own pool' },
        { sign: '~', text: 'The ledger rejects edits outright' },
      ],
      body: ['Postgres holds money and configuration. Tenant isolation lives in the database: about 80 policies read one transaction-local setting written only in package <code>store</code>, and a missing scope reads nothing.',
        'Operators, public endpoints and workers use a separate pool with a flag the policies recognise, so that code scopes its own queries. The migrator pool opens only for dev hooks, and the ledger rejects edits outright.'] },
  ],
});

/* ---------------------------------------------------------------- ClickHouse

   Slots 3⅓ tiles apart, wires straight along the floor axes:
     gy = 4.33   Send path [1,4.33] → MessageWriter [4.33,4.33] → message_events [7.67,4.33] → campaign_counts [11,4.33]
     gx = 4.33   messages [4.33,1] ← writer ← Settler [4.33,7.67];  lanes v1, v2, v3 run beside messages
     gy = 7.67   Carrier [1,7.67] → Settler ⇢ message_refs [7.67,7.67]   (the writer reaches refs on its own side)
     gy = 11     ServerLog [4.33,11] → server_log [7.67,11];  lane "kept 30–365 days" bottom right */
RELAY.lesson({
  id: 'clickhouse-versions', chapter: 'data', order: 2, title: 'ClickHouse: every change is a new row', minutes: 8, level: 'Intermediate',
  summary: 'Why messages live in ClickHouse, how a status change becomes a new version of the row, and how receipts find their message.',
  learn: [
    { text: 'Why messages are not in Postgres', at: 0 },
    { text: 'How versions 1, 2 and 3 describe a message’s life', at: 2 },
    { text: 'Why one writer batches every insert', at: 3 },
    { text: 'How a receipt finds its message by the carrier’s id', at: 5 },
    { text: 'How long each table keeps its rows', at: 6 },
  ],
  stats: [
    { id: 'version', label: 'Row version', icon: 'layers' },
    { id: 'status', label: 'Status', icon: 'inbox' },
    { id: 'flush', label: 'Writer flush', icon: 'clock' },
  ],

  scene: {
    label: 'MessageWriter and the ClickHouse tables',
    nodes: [
      { id: 'send', kind: 'block', at: [0, 4.33], tone: 'blue', icon: 'send', size: 1.7, label: 'Send path', sub: 'API, campaigns' },
      { id: 'carrier', kind: 'tower', at: [0, 8.67], tone: 'orange', icon: 'antenna', label: 'Carrier', sub: 'sends a receipt' },
      { id: 'settler', kind: 'block', at: [4.33, 8.67], tone: 'mint', icon: 'receipt', size: 1.7, label: 'Settler', sub: 'applies receipts' },
      { id: 'writer', kind: 'block', at: [4.33, 4.33], tone: 'blue', icon: 'layers', size: 1.7, label: 'MessageWriter', sub: 'one per process' },
      { id: 'messages', kind: 'db', at: [4.33, 0], tone: 'orange', icon: 'database', label: 'messages', sub: 'ReplacingMergeTree' },
      { id: 'events', kind: 'db', at: [8.67, 4.33], tone: 'orange', icon: 'list', label: 'message_events', sub: 'every transition' },
      { id: 'counts', kind: 'db', at: [13, 4.33], tone: 'orange', icon: 'chart', label: 'campaign_\ncounts', sub: 'SummingMergeTree' },
      { id: 'refs', kind: 'db', at: [8.67, 8.67], tone: 'orange', icon: 'key', label: 'message_refs', sub: 'EmbeddedRocksDB' },
      { id: 'logger', kind: 'block', at: [4.33, 13], tone: 'slate', icon: 'list', size: 1.6, label: 'ServerLog', sub: 'every log line' },
      { id: 'serverlog', kind: 'db', at: [8.67, 13], tone: 'orange', icon: 'database', label: 'server_log', sub: 'MergeTree, by day' },
    ],
    wires: [
      { id: 'w-send-writer', from: 'send', to: 'writer', via: [] },
      { id: 'w-settler-writer', from: 'settler', to: 'writer', via: [] },
      { id: 'w-writer-messages', from: 'writer', to: 'messages', via: [] },
      { id: 'w-writer-events', from: 'writer', to: 'events', via: [] },
      { id: 'w-writer-refs', from: 'writer', to: 'refs', via: [[5, 4.33], [5, 6.5], [8.67, 6.5]] },
      { id: 'w-events-counts', from: 'events', to: 'counts', via: [] },
      { id: 'w-carrier-settler', from: 'carrier', to: 'settler', via: [] },
      { id: 'w-settler-refs', from: 'settler', to: 'refs', via: [], dash: true },
      { id: 'w-logger-serverlog', from: 'logger', to: 'serverlog', via: [] },
    ],
    lanes: [
      { id: 'v1', from: [6.4, -1], to: [11.6, -1], label: 'v1 · queued' },
      { id: 'v2', from: [6.4, 0.1], to: [11.6, 0.1], label: 'v2 · accepted' },
      { id: 'v3', from: [6.4, 1.2], to: [11.6, 1.2], label: 'v3 · delivered' },
      { id: 'retention', from: [12.5, 7], to: [12.5, 12.6], label: 'kept 30–365 days' },
    ],
  },

  steps: [
    { title: 'Crores of rows a day', short: 'The problem', tag: 'Problem',
      show: ['send', 'writer', 'messages'],
      focus: ['send', 'messages'],
      stats: { version: '–', status: '–', flush: '–' },
      flows: [{ path: ['send', 'writer', 'messages'], kind: 'msg', n: 4 }],
      pills: [
        { at: 'send', text: 'Postgres: ~900 GB/day', icon: 'alert', warn: true },
        { at: 'messages', text: 'a year in ~11 TB', icon: 'database' },
      ],
      changed: [
        { sign: '+', text: 'Every message is a row' },
        { sign: '~', text: 'Every status change touches it again' },
        { sign: '+', text: 'A second database for the volume' },
      ],
      body: ['Every message is a row, and every status change touches it again. A design estimate in the schema’s comment: at a projected 2–3 crore messages a day, Postgres would need about 900 GB a day for these rows, while ClickHouse would hold a whole year in about 11 TB.',
        'That projected ratio is the reason for a second database. Postgres keeps the money; ClickHouse keeps the volume.'],
      refs: ['db/clickhouse/001_messages.sql::ReplacingMergeTree'] },

    { title: 'Never update, write a new version', short: 'Versions', tag: 'Key idea',
      show: ['send', 'writer', 'messages', 'v1', 'v2', 'v3'],
      focus: ['writer', 'messages', 'v1', 'v2', 'v3'], hot: ['messages'],
      flows: [{ path: ['writer', 'messages'], kind: 'ok', n: 3 }],
      pills: [
        { at: 'messages', text: 'highest version wins', icon: 'layers' },
        { at: 'writer', text: 'reads say FINAL', icon: 'search' },
      ],
      changed: [
        { sign: '+', text: 'A status change is a whole new row' },
        { sign: '~', text: 'Merges keep only the highest version' },
        { sign: '-', text: 'No mutating rows in place' },
      ],
      body: ['<code>messages</code> is a <span class="term">ReplacingMergeTree</span> keyed by tenant, time and id, with a <code>version</code> column. A status change is a whole new row with a higher version; when ClickHouse merges parts it keeps only the highest.',
        'Merges are asynchronous, so reads say <code>FINAL</code> or aggregate. The alternative, mutating rows in place, is something ClickHouse is deliberately bad at.'],
      refs: ['db/clickhouse/001_messages.sql::version'] },

    { title: 'Versions 1, 2 and 3', short: 'Lifecycle', tag: 'How it works',
      show: ['send', 'writer', 'messages', 'v1', 'v2', 'v3', 'settler'],
      focus: ['send', 'writer', 'messages', 'settler', 'v1', 'v2', 'v3'], hot: ['messages'],
      stats: { version: '1 → 2 → 3', status: 'queued → accepted → delivered' },
      flows: [
        { path: ['send', 'writer', 'messages'], kind: 'msg', n: 2 },
        { path: ['settler', 'writer', 'messages'], kind: 'dlr', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'settler', text: 'max(current + 1, 3)', icon: 'receipt' },
        { at: 'messages', text: 'accepted = “sent”', icon: 'send' },
      ],
      changed: [
        { sign: '+', text: 'v1 queued, when the message is accepted' },
        { sign: '+', text: 'v2 the carrier’s verdict (settledRows)' },
        { sign: '+', text: 'v3 or higher from the delivery receipt' },
      ],
      body: ['Version 1 is written when the message is accepted: status <code>queued</code>. Version 2 records the carrier’s verdict, stored as <code>accepted</code>, <code>submitted</code>, <code>rejected</code> or <code>carrier_rejected</code>, built by <code>settledRows</code>. The API shows <code>accepted</code> to customers as “sent”.',
        'A delivery receipt writes version 3 or higher: <code>settlementFor</code> takes the larger of the current version plus one and 3. A replayed receipt changes nothing, because the settlement is a pure decision on the current row.'],
      refs: ['internal/sending/coalesce.go::settledRows', 'internal/sending/service.go::settlementFor'] },

    { title: 'One writer for the whole process', short: 'MessageWriter', tag: 'How it works',
      show: ['send', 'writer', 'messages', 'v1', 'v2', 'v3', 'settler', 'events', 'refs'],
      focus: ['send', 'settler', 'writer', 'messages', 'events', 'refs'], hot: ['writer'],
      stats: { flush: 'group commit' },
      flows: [
        { path: ['send', 'writer'], kind: 'msg', n: 4 },
        { path: ['settler', 'writer'], kind: 'dlr', n: 3 },
        { path: ['writer', 'messages'], kind: 'ok', n: 1, delay: 0.6 },
        { path: ['writer', 'events'], kind: 'ok', n: 1, delay: 0.6 },
        { path: ['writer', 'refs'], kind: 'ok', n: 1, delay: 0.6 },
      ],
      pills: [
        { at: 'writer', text: 'flush at once, ≤ 50,000', icon: 'clock' },
        { at: 'refs', text: 'refs after their rows', icon: 'check', tone: 'green' },
        { at: 'send', text: 'was 6,568 parts', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Every insert goes through store.MessageWriter' },
        { sign: '~', text: 'Write returns once rows are durable' },
        { sign: '-', text: 'No per-page inserts' },
      ],
      body: ['Every send, campaign page and receipt hands its rows to <code>store.MessageWriter</code>, which flushes as soon as rows are waiting; whatever arrives during a flush goes in the next one, up to 50,000 rows. Each page used to insert its own rows: one measured run made 6,568 parts for 30,000 rows, and merging them cost more CPU than sending.',
        '<code>Write</code> returns only once the rows are durable, and refs are written after the rows they point at, so a receipt that finds a ref always finds its row.'],
      refs: ['internal/store/message_writer.go::MessageWriter', 'internal/store/message_writer.go::NewMessageWriter', 'internal/api/campaigns.go::Server.StartSettlement'] },

    { title: 'Events and live counts', short: 'Events', tag: 'How it works',
      show: ['send', 'writer', 'messages', 'v1', 'v2', 'v3', 'settler', 'events', 'refs', 'counts'],
      focus: ['writer', 'events', 'counts'], hot: ['counts'],
      flows: [{ path: ['writer', 'events', 'counts'], kind: 'ok', n: 3 }],
      pills: [
        { at: 'counts', text: '+1 to, −1 from', icon: 'chart' },
        { at: 'events', text: 'every transition', icon: 'list' },
      ],
      changed: [
        { sign: '+', text: 'message_events logs every transition' },
        { sign: '+', text: 'A materialised view sums campaign_counts' },
        { sign: '-', text: 'No SELECT … FROM messages FINAL per poll' },
      ],
      body: ['<code>message_events</code> is an append-only log of every transition, from state and to state, so “why did this message end up here” has an answer.',
        'The campaign page once counted with <code>SELECT … FROM messages FINAL</code>, reading every message the tenant ever sent on every poll. Now a materialised view turns each event into +1 for the new state and −1 for the old, summed in <code>campaign_counts</code>.'],
      refs: ['db/clickhouse/011_campaign_counts_and_refs.sql::campaign_counts_from_events', 'db/clickhouse/001_messages.sql::message_events'] },

    { title: 'Finding a message from a receipt', short: 'message_refs', tag: 'How it works',
      show: ['send', 'writer', 'messages', 'v1', 'v2', 'v3', 'settler', 'events', 'refs', 'counts', 'carrier'],
      focus: ['carrier', 'settler', 'refs'], hot: ['refs'],
      stats: { status: 'delivered' },
      flows: [
        { path: ['carrier', 'settler'], kind: 'dlr', n: 3 },
        { path: ['settler', 'refs'], kind: 'dlr', n: 2, delay: 0.7 },
      ],
      pills: [
        { at: 'refs', text: 'key = carrier:ref', icon: 'key' },
        { at: 'settler', text: 'last 100,000 in memory', icon: 'bolt' },
      ],
      changed: [
        { sign: '+', text: 'Memory first: last 100,000 accepted' },
        { sign: '+', text: 'Then a point lookup in message_refs' },
        { sign: '~', text: 'RocksDB table inside ClickHouse, 50 h' },
      ],
      body: ['A carrier’s receipt names only the carrier’s own id for the message. Settling first looks in memory: the writer holds the last 100,000 accepted messages, about 8.6 seconds at 11,600 a second.',
        'Older ones are a point lookup in <code>message_refs</code>, a RocksDB key-value table inside ClickHouse kept 50 hours. Against Postgres, Redis and a sorted MergeTree it was the only one that held 7,600 writes and lookups a second here without living in RAM.'],
      refs: ['internal/store/message_writer.go::recentSendsHeld=100_000', 'internal/store/message_writer.go::RefKey', 'db/clickhouse/011_campaign_counts_and_refs.sql::EmbeddedRocksDB'] },

    { title: 'How long rows live', short: 'Retention', tag: 'How it works',
      show: ['send', 'writer', 'messages', 'v1', 'v2', 'v3', 'settler', 'events', 'refs', 'counts', 'carrier', 'logger', 'serverlog', 'retention'],
      focus: ['messages', 'events', 'serverlog', 'logger', 'retention'], hot: ['messages'],
      flows: [{ path: ['logger', 'serverlog'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'messages', text: 'TTL 365 days', icon: 'clock' },
        { at: 'events', text: 'TTL 90 days', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'Hourly per-tenant DELETE by retention' },
        { sign: '~', text: 'TTL 365 days is the ceiling' },
        { sign: '~', text: 'Only server_log drops whole parts' },
      ],
      body: ['Tables are partitioned by day, but nothing drops partitions by hand: rows age out through TTL merges and hourly per-tenant deletes. Only <code>server_log</code> lets its TTL drop whole parts.',
        'The <code>messages</code> TTL of 365 days is the ceiling. Each hour <code>EnforceMessageRetention</code> runs a <code>DELETE</code> for each group of tenants older than the retention they chose: 30, 90 (the default), 180 or 365 days. Events keep 90 days, <code>server_log</code> and <code>email_events</code> a year, and hourly rollups forever.'],
      refs: ['db/clickhouse/004_messages_retention_ceiling.sql', 'db/clickhouse/013_server_log_one_year.sql', 'internal/api/retention.go::Server.EnforceMessageRetention', 'internal/store/retention.go::DeleteMessagesBefore'] },

    { title: 'ClickHouse goes away', short: 'Outage', tag: 'Case',
      show: ['send', 'writer', 'messages', 'v1', 'v2', 'v3', 'settler', 'events', 'refs', 'counts', 'carrier', 'logger', 'serverlog', 'retention'],
      focus: ['send', 'writer', 'messages'], hot: ['messages'],
      stats: { status: { v: 'logs unavailable', tone: 'bad' } },
      flows: [{ path: ['send', 'writer', 'messages'], kind: 'fail', n: 2 }],
      pills: [
        { at: 'messages', text: 'unreachable', icon: 'x', warn: true },
        { at: 'send', text: 'still submitted', icon: 'send', tone: 'green' },
        { at: 'writer', text: 'reconnects on demand', icon: 'refresh' },
      ],
      changed: [
        { sign: '~', text: 'Sends refused only with no connection' },
        { sign: '~', text: 'Message logs fail with an honest error' },
        { sign: '+', text: 'The handle reconnects by itself' },
      ],
      body: ['An API send is answered <code>queued</code> once its batch is journalled and its money held. Its rows are written beside the submission, and the message is submitted even if that write fails. Sends are refused only when the pool has no connection and cannot dial one; a cached handle is not pinged first.',
        'Message-log screens fail honestly with “message logs require ClickHouse”. Logins, billing, campaign setup and compliance keep working, and <code>/healthz</code> reports ClickHouse without failing on it.',
        'The handle is self-healing: it connects on demand and keeps trying, so a slow or restarted ClickHouse recovers without anyone restarting the API.'],
      refs: ['internal/store/clickhouse_pool.go::ClickHousePool.Conn', 'internal/sending/send_journal.go::Service.finishBatch', 'internal/api/errors.go::errClickHouseUnavailable', 'internal/api/server.go::Server.healthz'] },

    { title: 'What to remember', short: 'Summary', tag: 'Insight',
      show: ['send', 'writer', 'messages', 'v1', 'v2', 'v3', 'settler', 'events', 'refs', 'counts', 'carrier', 'logger', 'serverlog', 'retention'],
      focus: ['send', 'writer', 'messages', 'v1', 'v2', 'v3', 'settler', 'events', 'refs', 'counts', 'carrier', 'logger', 'serverlog'], hot: ['writer'],
      flows: [
        { path: ['send', 'writer', 'messages'], kind: 'msg', n: 2 },
        { path: ['carrier', 'settler', 'writer', 'messages'], kind: 'dlr', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'messages', text: 'highest version wins', icon: 'layers' },
        { at: 'refs', text: 'carrier id → message', icon: 'key' },
      ],
      changed: [
        { sign: '~', text: 'ClickHouse holds the volume' },
        { sign: '~', text: 'Each change is a new, higher version' },
        { sign: '~', text: 'One writer, MV counts, refs by carrier id' },
      ],
      body: ['ClickHouse holds the volume. A message is never updated: each change is a new row with a higher version, and the highest wins.',
        'One writer batches every insert, a materialised view keeps campaign counts, and receipts find their message in memory or in a RocksDB table keyed by the carrier’s id.'] },
  ],
});

/* ---------------------------------------------------------------- Redis

   Redis [4.33,4.33] sits in the middle of its four key families, one on each side:
     Abuse guard [1,4.33], Login limits [4.33,1], Freq. caps [7.67,4.33], Send rate [4.33,7.67]
   Customers [1,7.67] reach the guard and the send rate; Send path [7.67,7.67] sits between the
   send rate and the caps; PUBLISH and SUBSCRIBE leave Redis through the gaps between families,
   to the SSE stream [7.67,1] and the Browser [11,1]. The two outage lanes lie right of the caps. */
RELAY.lesson({
  id: 'redis-degrade-open', chapter: 'data', order: 3, title: 'Redis, and why sending never waits for it', minutes: 6, level: 'Intermediate',
  summary: 'What Relay keeps in Redis, why every use of it fails open, and how live updates ride on its pub/sub.',
  learn: [
    { text: 'The key families and what each counts', at: 1 },
    { text: 'Why frequency caps are one Lua script', at: 3 },
    { text: 'How live updates reach the browser', at: 4 },
    { text: 'What happens when Redis is down', at: 6 },
  ],
  stats: [
    { id: 'redis', label: 'Redis', icon: 'database' },
    { id: 'limits', label: 'Limits', icon: 'gauge' },
    { id: 'sends', label: 'Sends', icon: 'send' },
  ],

  scene: {
    label: 'Redis users',
    nodes: [
      { id: 'customer', kind: 'crowd', at: [0, 8.67], tone: 'mint', count: 7, size: [2.4, 1.6], label: 'Customers', sub: 'API or dashboard' },
      { id: 'guard', kind: 'block', at: [0, 4.33], tone: 'rose', icon: 'shield', size: 1.6, height: 0.8, label: 'Abuse guard', sub: 'relay:abuse:…' },
      { id: 'login', kind: 'block', at: [4.33, 0], tone: 'rose', icon: 'lock', size: 1.6, height: 0.8, label: 'Login limits', sub: 'relay:login:…' },
      { id: 'sendrate', kind: 'block', at: [4.33, 8.67], tone: 'rose', icon: 'gauge', size: 1.6, height: 0.8, label: 'Send rate', sub: 'relay:sendrate:…' },
      { id: 'fcap', kind: 'block', at: [8.67, 4.33], tone: 'rose', icon: 'filter', size: 1.6, height: 0.8, label: 'Freq. caps', sub: 'fcap:…' },
      { id: 'redis', kind: 'db', at: [4.33, 4.33], tone: 'rose', icon: 'gauge', size: 2.1, label: 'Redis', sub: '128 MB, no disk' },
      { id: 'send', kind: 'block', at: [8.67, 8.67], tone: 'blue', icon: 'send', size: 1.7, label: 'Send path', sub: 'never waits' },
      { id: 'sse', kind: 'block', at: [8.67, 0], tone: 'blue', icon: 'bolt', size: 1.7, label: 'SSE stream', sub: '25 s heartbeat' },
      { id: 'browser', kind: 'block', at: [13, 0], tone: 'slate', icon: 'eye', size: 1.4, height: 0.9, label: 'Browser', sub: 'dashboard' },
    ],
    wires: [
      { id: 'w-cust-guard', from: 'customer', to: 'guard', via: [] },
      { id: 'w-cust-sendrate', from: 'customer', to: 'sendrate', via: [] },
      { id: 'w-guard-redis', from: 'guard', to: 'redis', via: [] },
      { id: 'w-login-redis', from: 'login', to: 'redis', via: [] },
      { id: 'w-sendrate-redis', from: 'sendrate', to: 'redis', via: [] },
      { id: 'w-fcap-redis', from: 'fcap', to: 'redis', via: [] },
      { id: 'w-sendrate-send', from: 'sendrate', to: 'send', via: [] },
      { id: 'w-send-fcap', from: 'send', to: 'fcap', via: [], dash: true },
      { id: 'w-send-redis', from: 'send', to: 'redis', via: [[7.93, 8.67], [7.93, 6.37], [5.07, 6.37], [5.07, 4.33]] },
      { id: 'w-redis-sse', from: 'redis', to: 'sse', via: [[4.33, 3.64], [6.76, 3.64], [6.76, 0]] },
      { id: 'w-sse-browser', from: 'sse', to: 'browser', via: [] },
    ],
    lanes: [
      { id: 'afterboot', from: [11.57, 1.82], to: [11.57, 6.37], label: 'down after boot' },
      { id: 'atboot', from: [13, 1.82], to: [13, 6.37], label: 'down at boot' },
    ],
  },

  steps: [
    { title: 'Counters that must not become an outage', short: 'The problem', tag: 'Problem',
      show: ['customer', 'guard', 'login', 'sendrate', 'redis'],
      focus: ['customer', 'redis'],
      stats: { redis: 'up', limits: '–', sends: '–' },
      flows: [
        { path: ['customer', 'guard', 'redis'], kind: 'msg', n: 2 },
        { path: ['customer', 'sendrate', 'redis'], kind: 'msg', n: 2, delay: 0.3 },
      ],
      pills: [
        { at: 'redis', text: 'one shared counter', icon: 'gauge' },
        { at: 'guard', text: 'API down = attack won', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Rate limits, lockouts and bans share Redis' },
        { sign: '~', text: 'A counter is not the record of anything' },
      ],
      body: ['Rate limits, login lockouts and bans need a counter every API request can share, fast. Redis is that counter.',
        'But a counter is not the record of anything. The abuse guard’s comment puts it plainly: a limiter that takes the API down with it is the attack succeeding.'],
      idea: 'Redis is hot state, never the system of record. Every use of it fails open.',
      refs: ['internal/api/abuse_guard.go::Server.abuseGuard'] },

    { title: 'What lives in Redis', short: 'Key families', tag: 'How it works',
      show: ['customer', 'guard', 'login', 'sendrate', 'redis', 'fcap'],
      focus: ['guard', 'login', 'sendrate', 'fcap', 'redis'], hot: ['redis'],
      stats: { limits: 'enforced' },
      flows: [
        { path: ['guard', 'redis'], kind: 'ok', n: 1 },
        { path: ['login', 'redis'], kind: 'ok', n: 1, delay: 0.2 },
        { path: ['sendrate', 'redis'], kind: 'ok', n: 1, delay: 0.4 },
        { path: ['fcap', 'redis'], kind: 'ok', n: 1, delay: 0.6 },
      ],
      pills: [
        { at: 'guard', text: 'per minute, then bans', icon: 'ban' },
        { at: 'login', text: 'failed sign-ins, hashed', icon: 'lock' },
        { at: 'fcap', text: 'per recipient', icon: 'users' },
      ],
      changed: [
        { sign: '+', text: 'abuse, login, sendrate and fcap keys' },
        { sign: '+', text: 'Campaign progress throttle key' },
        { sign: '+', text: 'Pub/sub channels for live updates' },
      ],
      body: ['<code>relay:abuse:ip:…</code> and <code>relay:abuse:token:…</code> count requests per minute; <code>relay:abuse:strikes:…</code> and <code>relay:abuse:ban:…</code> hold bans. <code>relay:login:…</code> counts failed sign-ins, with the email hashed. <code>relay:sendrate:&lt;tenant&gt;:&lt;env&gt;</code> counts sends.',
        '<code>fcap:…</code> holds per-recipient frequency caps, and <code>relay:campaign:&lt;id&gt;:progress</code> throttles live progress. Pub/sub channels carry live updates.'],
      refs: ['internal/api/abuse_guard.go::abuseKey', 'internal/api/login_limit.go::loginKey', 'internal/api/send_ratelimit.go::Server.allowSend', 'internal/api/events.go::progressGateKey'] },

    { title: 'The send rate, per tenant', short: 'Send rate', tag: 'How it works',
      show: ['customer', 'guard', 'login', 'sendrate', 'redis', 'fcap', 'send'],
      focus: ['customer', 'sendrate', 'redis', 'send'], hot: ['sendrate'],
      stats: { sends: 'within budget' },
      flows: [
        { path: ['customer', 'sendrate', 'send'], kind: 'msg', n: 3 },
        { path: ['sendrate', 'redis'], kind: 'ok', n: 2, delay: 0.3 },
      ],
      pills: [
        { at: 'sendrate', text: '25,000 a second live', icon: 'gauge' },
        { at: 'send', text: 'per tenant, not per key', icon: 'key' },
      ],
      changed: [
        { sign: '+', text: 'SEND_RATE_PER_SECOND, 25,000 by default' },
        { sign: '~', text: 'One budget per tenant; test keys get 20' },
        { sign: '~', text: 'Window starts at the first request' },
      ],
      body: ['Live sends get <code>SEND_RATE_PER_SECOND</code>, 25,000 a second by default; test keys get 20. The counter is per tenant, not per key, so two keys share the budget the developer page reports.',
        'The one-second window starts at the tenant’s first request, not on the clock. Clock-anchored windows split a burst in two: thirty sends in half a second landed 15 and 15 either side of a boundary and none was refused.'],
      refs: ['internal/api/send_ratelimit.go::sendRateWindow=time.Second', 'internal/api/send_ratelimit.go::testBurst=20', 'internal/platform/config/config.go::Load'] },

    { title: 'Frequency caps in one script', short: 'Frequency caps', tag: 'Key idea',
      show: ['customer', 'guard', 'login', 'sendrate', 'redis', 'fcap', 'send'],
      focus: ['send', 'fcap', 'redis'], hot: ['fcap'],
      flows: [{ path: ['send', 'fcap', 'redis'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'fcap', text: 'day, week, month', icon: 'clock' },
        { at: 'redis', text: 'one Lua script', icon: 'code' },
        { at: 'send', text: 'number stored hashed', icon: 'lock' },
      ],
      changed: [
        { sign: '+', text: 'takeFrequencySlot checks and increments' },
        { sign: '~', text: 'Keys expire after 2, 8 and 32 days' },
        { sign: '~', text: 'Recipient named by truncated SHA-256' },
      ],
      body: ['A cap limits how many messages one handset gets from a tenant on a channel per day, week and month. The check and the increment are one Lua script, <code>takeFrequencySlot</code>, so two sends racing for the last slot cannot both take it.',
        'Keys expire after 2, 8 and 32 days. They name the recipient by a truncated SHA-256 of tenant, channel and number, so the number is not stored in plain text. The hash is unsalted, so it is pseudonymised rather than anonymous; login keys hash emails the same way.'],
      refs: ['internal/sending/frequency_cap.go::takeFrequencySlot', 'internal/sending/frequency_cap.go::recipientKey', 'internal/sending/frequency_cap.go::dayWindowTTL=2 * 24 * time.Hour', 'internal/sending/frequency_cap.go::weekWindowTTL=8 * 24 * time.Hour', 'internal/sending/frequency_cap.go::monthWindowTTL=32 * 24 * time.Hour'] },

    { title: 'Live updates over pub/sub', short: 'Pub/sub', tag: 'How it works',
      show: ['customer', 'guard', 'login', 'sendrate', 'redis', 'fcap', 'send', 'sse', 'browser'],
      focus: ['send', 'redis', 'sse', 'browser'], hot: ['sse'],
      flows: [{ path: ['send', 'redis', 'sse', 'browser'], kind: 'ok', n: 3 }],
      pills: [
        { at: [1.75, 1.75, 0], text: 'relay:tenant:<id>:events', icon: 'send' },
        { at: 'sse', text: '25 s heartbeat', icon: 'clock' },
        { at: 'browser', text: 're-fetches', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'PUBLISH on the tenant’s channel' },
        { sign: '+', text: 'Each SSE stream subscribes and forwards' },
        { sign: '~', text: 'Only a type and ids: the browser re-fetches' },
      ],
      body: ['When a campaign moves, the API publishes a small event on the tenant’s channel, plus <code>relay:operator:events</code> for the console. Each open SSE stream subscribes and forwards it, with a heartbeat every 25 seconds.',
        'The event carries only a type and ids. It is a nudge: the browser re-fetches through its normal authenticated path, so the stream can never show something it forgot to authorise.'],
      refs: ['internal/api/events.go::eventChannel', 'internal/api/events.go::eventHeartbeat=25 * time.Second', 'internal/api/events.go::Server.serveEventStream'] },

    { title: 'Small and forgetful on purpose', short: 'Sizing', tag: 'Key idea',
      show: ['customer', 'guard', 'login', 'sendrate', 'redis', 'fcap', 'send', 'sse', 'browser'],
      focus: ['redis'], hot: ['redis'],
      flows: [
        { path: ['guard', 'redis'], kind: 'ok', n: 1 },
        { path: ['fcap', 'redis'], kind: 'ok', n: 1, delay: 0.5 },
      ],
      pills: [
        { at: 'redis', text: 'allkeys-lru, --save ""', icon: 'database' },
        { at: 'send', text: 'no message lives there', icon: 'check', tone: 'green' },
        { at: 'guard', text: 'a ban can be evicted', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '~', text: '128 MB, LRU eviction, nothing on disk' },
        { sign: '~', text: 'Container: 192 MB, half a CPU' },
        { sign: '-', text: 'No snapshots' },
      ],
      body: ['Redis runs with <code>--maxmemory 128mb</code>, <code>allkeys-lru</code> eviction and <code>--save ""</code>: no snapshots, nothing on disk. The container is capped at 192 MB and half a CPU.',
        'Losing every key resets counters, bans, login locks and frequency caps, so for a while a recipient can get more than a tenant’s cap. Under memory pressure <code>allkeys-lru</code> can also evict a ban or a lock early. No message, charge or setting lives there.'],
      refs: ['deploy/docker-compose.yml::maxmemory'] },

    { title: 'Redis goes down', short: 'Outage', tag: 'Case',
      show: ['customer', 'guard', 'login', 'sendrate', 'redis', 'fcap', 'send', 'sse', 'browser', 'afterboot', 'atboot'],
      focus: ['customer', 'guard', 'login', 'sendrate', 'fcap', 'redis', 'send', 'afterboot', 'atboot'], hot: ['send'],
      stats: { redis: { v: 'down', tone: 'bad' }, limits: { v: 'open', tone: 'bad' }, sends: { v: 'continue', tone: 'good' } },
      flows: [
        { path: ['customer', 'sendrate', 'send'], kind: 'msg', n: 3 },
        { path: ['sendrate', 'redis'], kind: 'fail', n: 1 },
      ],
      pills: [
        { at: 'redis', text: 'unreachable', icon: 'x', warn: true },
        { at: 'send', text: 'still sending', icon: 'send', tone: 'green' },
        { at: 'guard', text: 'at boot: off to restart', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '~', text: 'After boot: guards let requests through' },
        { sign: '~', text: 'At boot: no reconnect until a restart' },
        { sign: '~', text: 'Sends carry on in both cases' },
      ],
      body: ['If Redis fails while the API runs, each guard lets the request through on error, frequency caps let the message go, live updates stop, and <code>/healthz</code> answers 503 “degraded”. Sends carry on.',
        'If Redis is down at boot, the process logs “rate limiting degraded” and never reconnects: refusing to start would take down messaging to protect a counter. Until the next restart the abuse guard, login limits, send rate and frequency caps are off, live updates answer 503, and <code>/healthz</code> leaves Redis out and answers 200 ok.'],
      refs: ['cmd/control-api/main.go::run', 'internal/sending/frequency_cap.go::Service.overFrequencyCap', 'internal/api/server.go::Server.healthz'] },

    { title: 'What to remember', short: 'Summary', tag: 'Insight',
      show: ['customer', 'guard', 'login', 'sendrate', 'redis', 'fcap', 'send', 'sse', 'browser', 'afterboot', 'atboot'],
      focus: ['customer', 'guard', 'login', 'sendrate', 'fcap', 'redis', 'send', 'sse', 'browser'], hot: ['redis'],
      stats: { redis: 'up', limits: 'enforced', sends: 'continue' },
      flows: [
        { path: ['customer', 'sendrate', 'send'], kind: 'msg', n: 2 },
        { path: ['send', 'redis', 'sse', 'browser'], kind: 'ok', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'redis', text: 'optional, fails open', icon: 'gauge' },
        { at: 'send', text: 'never waits on Redis', icon: 'send' },
      ],
      changed: [
        { sign: '~', text: 'Counters, bans, caps and pub/sub' },
        { sign: '~', text: 'Down: limits open, sends continue' },
        { sign: '~', text: 'Missing at boot: off until a restart' },
      ],
      body: ['Redis holds counters, bans, caps and the pub/sub that drives live updates. It is small, keeps nothing on disk, and every caller treats it as optional.',
        'When it is down, limits open and sends continue. A Redis missing at boot stays off until a restart, and the health check cannot see it.'] },
  ],
});

/* ---------------------------------------------------------------- Disk + HotCache

   The /var/lib/relay folders stand in one row (gx = 7.67), each fed straight or round one corner:
     receipts [7.67,1] ← Carrier [11,1];  sends [7.67,4.33];  server-log [7.67,7.67] ⇢ ClickHouse
     [11,7.67];  media [7.67,11];  lane "/var/lib/relay" beside the row
   Customers [1,4.33] → Relay API [4.33,4.33] → HotCache [4.33,7.67] → Postgres [3.8,11], one
   straight line; the API reaches the spill by a step round the HotCache. */
RELAY.lesson({
  id: 'disk-hotcache', chapter: 'data', order: 4, title: 'Disk and the HotCache', minutes: 7, level: 'Advanced',
  summary: 'What Relay writes to its own disk so a crash loses nothing, and the two-second cache that keeps the send path off Postgres.',
  learn: [
    { text: 'The folders under /var/lib/relay', at: 1 },
    { text: 'What the send journal and receipt log guarantee', at: 3 },
    { text: 'What the HotCache holds, and for how long', at: 5 },
    { text: 'Why the wallet and suppressions are never cached', at: 6 },
  ],
  stats: [
    { id: 'fsync', label: 'On disk before answer', icon: 'disk' },
    { id: 'cache', label: 'HotCache', icon: 'bolt' },
    { id: 'pgtrips', label: 'Postgres reads', icon: 'database' },
  ],

  scene: {
    label: 'Disk folders and the HotCache',
    nodes: [
      { id: 'customer', kind: 'crowd', at: [0, 4.33], tone: 'mint', count: 7, size: [2.4, 1.6], label: 'Customers', sub: 'API sends' },
      { id: 'api', kind: 'block', at: [4.33, 4.33], tone: 'blue', icon: 'cpu', size: 1.8, label: 'Relay API', sub: 'one container' },
      { id: 'receipts', kind: 'disk', at: [8.67, 0], tone: 'sand', icon: 'receipt', label: 'Receipt log', sub: '…/relay/receipts' },
      { id: 'journal', kind: 'disk', at: [8.67, 4.33], tone: 'sand', icon: 'send', label: 'Send journal', sub: '…/relay/sends' },
      { id: 'spill', kind: 'disk', at: [8.67, 8.67], tone: 'sand', icon: 'list', label: 'Log spill', sub: '…/relay/server-log' },
      { id: 'media', kind: 'disk', at: [8.67, 13], tone: 'sand', icon: 'box', label: 'Media', sub: 'MEDIA_ROOT' },
      { id: 'carrier', kind: 'tower', at: [13, 0], tone: 'orange', icon: 'antenna', label: 'Carrier', sub: 'SMPP receipts' },
      { id: 'ch', kind: 'db', at: [13, 8.67], tone: 'orange', icon: 'database', label: 'ClickHouse', sub: 'server_log' },
      { id: 'hotcache', kind: 'block', at: [4.33, 8.67], tone: 'green', icon: 'bolt', size: 1.7, label: 'HotCache', sub: '2 s in memory' },
      { id: 'pg', kind: 'db', at: [3.64, 13], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'on a miss' },
    ],
    wires: [
      { id: 'w-cust-api', from: 'customer', to: 'api', via: [] },
      { id: 'w-api-receipts', from: 'api', to: 'receipts', via: [[4.33, 0]] },
      { id: 'w-api-journal', from: 'api', to: 'journal', via: [] },
      { id: 'w-api-spill', from: 'api', to: 'spill', via: [[5.2, 4.33], [5.2, 6.76], [6.89, 6.76], [6.89, 8.67]] },
      { id: 'w-carrier-receipts', from: 'carrier', to: 'receipts', via: [] },
      { id: 'w-spill-ch', from: 'spill', to: 'ch', via: [], dash: true },
      { id: 'w-api-hotcache', from: 'api', to: 'hotcache', via: [] },
      { id: 'w-hotcache-pg', from: 'hotcache', to: 'pg', via: [[4.33, 13]] },
    ],
    lanes: [
      { id: 'volume', from: [11.4, 0.8], to: [11.4, 5.2], label: '/var/lib/relay' },
    ],
  },

  steps: [
    { title: 'Answer fast, lose nothing', short: 'The problem', tag: 'Problem',
      show: ['customer', 'api', 'journal', 'carrier', 'receipts'],
      focus: ['customer', 'api'],
      stats: { fsync: '–', cache: '–', pgtrips: '–' },
      flows: [{ path: ['customer', 'api'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'api', text: 'answers “queued” first', icon: 'inbox' },
        { at: 'receipts', text: 'ack before settling', icon: 'receipt' },
      ],
      changed: [
        { sign: '+', text: 'The send API answers before the carrier' },
        { sign: '+', text: 'Receipts are acknowledged before settling' },
        { sign: '~', text: 'Something durable must hold the work' },
      ],
      body: ['The send API answers “queued” before ClickHouse and the carrier have been heard from, and acknowledges a carrier’s receipt before settling it. Both are fast only because something durable already holds the work.',
        'The aim: if the process dies in between, nothing is lost and nothing is done twice. That durable something is a few files on the server’s own disk.'] },

    { title: 'One volume, four folders', short: 'Folders', tag: 'How it works',
      show: ['customer', 'api', 'journal', 'carrier', 'receipts', 'spill', 'media', 'volume'],
      focus: ['api', 'receipts', 'journal', 'spill', 'media', 'volume'], hot: ['api'],
      flows: [
        { path: ['api', 'receipts'], kind: 'ok', n: 1 },
        { path: ['api', 'journal'], kind: 'ok', n: 1, delay: 0.2 },
        { path: ['api', 'spill'], kind: 'ok', n: 1, delay: 0.4 },
      ],
      pills: [
        { at: 'api', text: 'runs as user relay', icon: 'user' },
        { at: 'media', text: 'MEDIA_ROOT: no default', icon: 'box' },
        { at: 'spill', text: 'backed up nightly', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'One docker volume at /var/lib/relay' },
        { sign: '+', text: 'receipts, sends, server-log, media' },
        { sign: '~', text: 'Tarred nightly with the database dumps' },
      ],
      body: ['The API container mounts one docker volume at <code>/var/lib/relay</code>, owned by the non-root user <code>relay</code>. Under it: <code>receipts</code> (<code>RECEIPT_LOG_DIR</code>), <code>sends</code> (<code>SEND_JOURNAL_DIR</code>), <code>server-log</code> (<code>SERVER_LOG_SPILL_DIR</code>) and uploaded media under <code>MEDIA_ROOT</code>, which has no default.',
        'The nightly backup tars the whole folder alongside the Postgres and ClickHouse dumps.'],
      refs: ['internal/platform/config/config.go::Load', 'deploy/Dockerfile::adduser', 'deploy/relay-backup.sh::media_nightly_'] },

    { title: 'The send journal', short: 'Send journal', tag: 'How it works',
      show: ['customer', 'api', 'journal', 'carrier', 'receipts', 'spill', 'media', 'volume'],
      focus: ['customer', 'api', 'journal'], hot: ['journal'],
      stats: { fsync: 'send batch' },
      flows: [
        { path: ['customer', 'api', 'journal'], kind: 'msg', n: 1, once: true },
        { path: ['api', 'customer'], kind: 'ok', n: 1, once: true, delay: 1.4 },
      ],
      pills: [
        { at: 'journal', text: 'accepted → … → finished', icon: 'list' },
        { at: 'api', text: 'median was 434 ms', icon: 'clock' },
        { at: 'customer', text: 'answered after sync', icon: 'check', tone: 'green' },
      ],
      changed: [
        { sign: '+', text: 'Batch synced, then money held, then answer' },
        { sign: '+', text: 'RecoverSends finishes batches at boot' },
        { sign: '~', text: 'Handed, no verdicts: expired and refunded' },
      ],
      body: ['A batch is gated, written here and synced with everything accepted in the same couple of milliseconds, then its money held, then its callers answered. The median answer used to be 434 ms, waiting on two ClickHouse writes and the operator. If the journal cannot open, sends are answered only after the operator, as before.',
        'At boot <code>RecoverSends</code> submits a batch never handed to a gateway exactly once, and completes one with verdicts from them.',
        'A batch handed without verdicts stays queued with its holds until the reconciler expires and refunds it, even if it was delivered. A one-time code caught before hand-off is expired and refunded, not sent late.'],
      refs: ['internal/sending/send_journal.go::SendJournal', 'internal/sending/send_journal.go::Service.acceptBatch', 'internal/sending/coalesce.go::Service.holdForBatch', 'internal/api/campaigns.go::Server.RecoverSends'] },

    { title: 'The receipt log', short: 'Receipt log', tag: 'How it works',
      show: ['customer', 'api', 'journal', 'carrier', 'receipts', 'spill', 'media', 'volume'],
      focus: ['carrier', 'receipts', 'api'], hot: ['receipts'],
      stats: { fsync: 'every receipt' },
      flows: [
        { path: ['carrier', 'receipts'], kind: 'dlr', n: 3 },
        { path: ['receipts', 'carrier'], kind: 'ok', n: 2, delay: 0.9 },
      ],
      pills: [
        { at: 'receipts', text: 'fsync, then ack', icon: 'disk' },
        { at: 'carrier', text: '60,577 lost', icon: 'alert', warn: true },
        { at: 'api', text: 'RCS settles inline', icon: 'bolt' },
      ],
      changed: [
        { sign: '+', text: 'Appended and synced in a group, then acked' },
        { sign: '~', text: 'Unsettled receipts settled again at boot' },
        { sign: '~', text: 'SMPP only; RCS webhooks settle inline' },
      ],
      body: ['Acknowledging a receipt tells the operator it may forget it. Acknowledged from memory, a process killed mid-campaign lost 60,577 receipts in one measured hard kill, and those delivered messages were later expired and refunded.',
        'Now a receipt is appended and synced in a group, then acknowledged. A segment is removed once all its receipts are settled; at boot the rest are settled again, which is safe because settling is idempotent.',
        'This covers SMPP receipts. RCS and other HTTP webhooks settle inline, and if the log cannot be opened, receipts are acknowledged before they are safe.'],
      refs: ['internal/sending/receipt_log.go::ReceiptLog'] },

    { title: 'The log spill', short: 'Log spill', tag: 'How it works',
      show: ['customer', 'api', 'journal', 'carrier', 'receipts', 'spill', 'media', 'volume', 'ch'],
      focus: ['api', 'spill', 'ch'], hot: ['spill'],
      flows: [
        { path: ['api', 'spill'], kind: 'ok', n: 2 },
        { path: ['spill', 'ch'], kind: 'ok', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'spill', text: 'retried every 30 s', icon: 'refresh' },
        { at: 'ch', text: 'refused a batch', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'A refused batch goes to the spill folder' },
        { sign: '~', text: 'Offered again every 30 seconds' },
        { sign: '~', text: 'An outage delays the log, no hole' },
      ],
      body: ['Every log line is also written to ClickHouse’s <code>server_log</code>. When ClickHouse refuses a batch, it is written to the spill folder and offered again every 30 seconds until accepted.',
        'An outage delays the log instead of cutting a hole in it, and the in-memory queue keeps draining meanwhile.'],
      refs: ['internal/store/server_log.go::ServerLog', 'internal/store/server_log.go::spillRetry=30 * time.Second'] },

    { title: 'HotCache: two seconds of memory', short: 'HotCache', tag: 'Key idea',
      show: ['customer', 'api', 'journal', 'carrier', 'receipts', 'spill', 'media', 'volume', 'ch', 'hotcache', 'pg'],
      focus: ['api', 'hotcache', 'pg'], hot: ['hotcache'],
      stats: { cache: '2 s TTL', pgtrips: '6 of 8 cached' },
      flows: [
        { path: ['api', 'hotcache'], kind: 'msg', n: 3 },
        { path: ['hotcache', 'pg'], kind: 'ok', n: 1, delay: 0.6 },
      ],
      pills: [
        { at: 'pg', text: 'was 8 trips per send', icon: 'database' },
        { at: 'hotcache', text: 'kept for two seconds', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'Key, sender, rate, tenant, DLT and more' },
        { sign: '~', text: 'Six of eight reads served from memory' },
        { sign: '~', text: 'At most two seconds stale' },
      ],
      body: ['A send made eight sequential Postgres round trips before doing any work, and six asked the same questions about the same tenant thousands of times a minute. Those rows change when an operator changes them, not between two messages.',
        'The HotCache keeps them for two seconds: the API key, sender, pricing rate, tenant status, DLT entity, entity registration, carrier agent id, channels, frequency cap settings, failure rules and IP allowlists.'],
      idea: 'The TTL is the blast radius: a change made outside the API is at most two seconds stale.',
      refs: ['internal/store/hotcache.go::HotCache', 'internal/store/hotcache.go::CachedAPIKey', 'internal/store/compliance.go::CachedEntityRegistered', 'internal/store/rcs_agents.go::CachedCarrierAgentID'] },

    { title: 'What it never caches', short: 'Not cached', tag: 'Key idea',
      show: ['customer', 'api', 'journal', 'carrier', 'receipts', 'spill', 'media', 'volume', 'ch', 'hotcache', 'pg'],
      focus: ['api', 'hotcache', 'pg'], hot: ['pg'],
      flows: [{ path: ['api', 'hotcache', 'pg'], kind: 'money', n: 2 }],
      pills: [
        { at: 'pg', text: 'wallet, suppressions', icon: 'wallet' },
        { at: 'hotcache', text: 'passes straight through', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '-', text: 'No cached balance or charge' },
        { sign: '-', text: 'No cached suppressions' },
        { sign: '~', text: 'Both read in a transaction per message' },
      ],
      body: ['The wallet balance and the charge are read and written in a transaction on every message. A cached balance is a double spend waiting for concurrency.',
        'Suppressions are keyed by recipient, so there is nothing to reuse between two messages, and a stale “not suppressed” would message someone who opted out. That is a regulatory failure, not a performance trade.'],
      refs: ['internal/store/hotcache.go::HotCache'] },

    { title: 'An operator suspends a tenant', short: 'Suspension', tag: 'Case',
      show: ['customer', 'api', 'journal', 'carrier', 'receipts', 'spill', 'media', 'volume', 'ch', 'hotcache', 'pg'],
      focus: ['api', 'hotcache', 'pg'], hot: ['hotcache'],
      stats: { cache: 'entry dropped' },
      flows: [{ path: ['api', 'hotcache'], kind: 'fail', n: 2 }],
      pills: [
        { at: 'pg', text: 'pricing: within 2 s', icon: 'clock' },
        { at: 'hotcache', text: 'Forget(tenant status)', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'Suspend drops the status entry at once' },
        { sign: '~', text: 'Senders, keys, caps, rules forgotten too' },
        { sign: '~', text: 'Pricing, registrations: within 2 s' },
      ],
      body: ['Suspend, reinstate and throttle drop the tenant’s status entry the moment they change it, so the next request reads the new row. Sender changes, channels, API keys, IP allowlists, frequency caps and failure-rule edits are forgotten the same way.',
        'Pricing edits, registration decisions and carrier agent ids are not forgotten early: like a hand-written SQL update, they take effect within two seconds.'],
      refs: ['internal/store/hotcache.go::HotCache.Forget', 'internal/store/hotcache.go::TenantStatusKey', 'internal/store/failures.go::ForgetFailureRules'] },

    { title: 'What to remember', short: 'Summary', tag: 'Insight',
      show: ['customer', 'api', 'journal', 'carrier', 'receipts', 'spill', 'media', 'volume', 'ch', 'hotcache', 'pg'],
      focus: ['customer', 'api', 'journal', 'carrier', 'receipts', 'spill', 'media', 'ch', 'hotcache', 'pg'], hot: ['api'],
      flows: [
        { path: ['customer', 'api', 'journal'], kind: 'msg', n: 2 },
        { path: ['carrier', 'receipts'], kind: 'dlr', n: 2, delay: 0.4 },
        { path: ['api', 'hotcache', 'pg'], kind: 'ok', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'journal', text: 'synced before answering', icon: 'disk' },
        { at: 'hotcache', text: 'never money', icon: 'wallet' },
      ],
      changed: [
        { sign: '~', text: 'Work synced to disk before answering' },
        { sign: '~', text: 'A restart picks up what was left' },
        { sign: '~', text: 'HotCache: six reads, two seconds' },
      ],
      body: ['Before answering, Relay syncs the work to disk: sends to the journal, SMPP receipts to the receipt log, and refused log batches to the spill. A restart picks up what was left; a batch caught on the wire is expired and refunded instead.',
        'The HotCache spares the send path six Postgres reads for two seconds at a time, and never holds money or suppressions.'] },
  ],
});
