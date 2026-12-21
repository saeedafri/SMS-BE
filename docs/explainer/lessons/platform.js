/* Two lessons that belong to existing chapters: the technology (chapter "Start here", between
   "Relay at a glance" and "How a request travels") and the team's daily work (chapter
   "Running Relay", first). Facts about Relay come from the code (refs); facts about the world
   from the research notes (sources). Layout rules are in CONTRACT.md and WRITING_LESSONS.md. */

{
/* ---------------------------------------------------------------- The technology

   outside, back    frontend contract [3.5,0.5]     GitHub Actions [8,0.5]       SMSC mast [13,-0.5]
   outside, left    operators [-0.5,2] (down gx 3.5)                             Resend [12.5,3]
                    customers [-0.5,6]                                           RCS vendors [12.5,6.5]
   the server       lane "one Hostinger server" at gy 2.8, behind control-api
                    nginx [3.5,6] → control-api [8,6] ─ bus at gx 10.2 → the outside on the right
                    Postgres [1.5,11]  ClickHouse [5.5,11]  Redis [10,11]  disk [13.3,11]
                    (the four stores hang off one trunk at gx 7.75, running in front at gy 13).
   The mast sits at the far end of its bus: anything drawn behind a mast would cross it. */
RELAY.lesson({
  id: 'tech-stack', chapter: 'start', order: 1.5, title: 'The technology, and why each piece', minutes: 12, level: 'Beginner',
  summary: 'Every technology in Relay, the job it does, why it was chosen and what it costs: from nginx at the door to the one server it all runs on.',
  learn: [
    { text: 'Why the backend is one Go process', at: 1 },
    { text: 'How the API is generated from the frontend’s contract', at: 2 },
    { text: 'What Postgres, ClickHouse and Redis each hold, and why', at: 4 },
    { text: 'How code reaches the server', at: 9 },
    { text: 'What is deliberately missing, and what one server means', at: 10 },
  ],
  stats: [
    { id: 'piece', label: 'Piece', icon: 'layers' },
    { id: 'why', label: 'Chosen for', icon: 'check' },
    { id: 'cost', label: 'Trade-off', icon: 'alert' },
  ],

  scene: {
    label: 'Relay’s technology on one server',
    nodes: [
      { id: 'users', kind: 'crowd', at: [-0.5, 6], tone: 'mint', count: 10, label: 'Customers', sub: 'dashboard, API' },
      { id: 'ops', kind: 'block', at: [-0.5, 2], tone: 'slate', icon: 'user', label: 'Operators', sub: 'console, SSH', size: 1.6, height: 0.9 },
      { id: 'contract', kind: 'block', at: [3.5, 0.5], tone: 'mint', icon: 'code', label: 'Frontend\ncontract', sub: 'OpenAPI file', size: 1.6, height: 0.9 },
      { id: 'gha', kind: 'block', at: [8, 0.5], tone: 'slate', icon: 'refresh', label: 'GitHub\nActions', sub: 'deploy on push', size: 1.6, height: 0.9 },
      { id: 'nginx', kind: 'block', at: [3.5, 6], tone: 'sand', icon: 'shield', label: 'nginx', sub: 'TLS, :443' },
      { id: 'api', kind: 'block', at: [8, 6], tone: 'blue', icon: 'cpu', label: 'control-api', sub: 'Go 1.26', size: 2.4, height: 1.4 },
      { id: 'resend', kind: 'block', at: [12.5, 3], tone: 'orange', icon: 'mail', label: 'Resend', sub: 'system email', size: 1.6, height: 0.9 },
      { id: 'smsc', kind: 'tower', at: [13, -0.5], tone: 'orange', icon: 'antenna', label: 'Operator\nSMSC', sub: 'SMPP' },
      { id: 'rcs', kind: 'block', at: [12.5, 6.5], tone: 'orange', icon: 'cloud', label: 'RCS vendors', sub: 'HTTPS', size: 1.6, height: 0.9 },
      { id: 'pg', kind: 'db', at: [1.5, 11], tone: 'violet', icon: 'database', label: 'Postgres 16', sub: 'money, config' },
      { id: 'ch', kind: 'db', at: [5.5, 11], tone: 'orange', icon: 'layers', label: 'ClickHouse', sub: 'messages' },
      { id: 'redis', kind: 'db', at: [10, 11], tone: 'rose', icon: 'gauge', label: 'Redis 7', sub: 'counters' },
      { id: 'disk', kind: 'disk', at: [13.3, 11], tone: 'sand', icon: 'disk', label: 'Disk', sub: 'journals' },
    ],
    wires: [
      { id: 'w-users-nginx', from: 'users', to: 'nginx', via: [] },
      { id: 'w-ops-nginx', from: 'ops', to: 'nginx', via: [[3.5, 2]] },
      { id: 'w-nginx-api', from: 'nginx', to: 'api', via: [] },
      { id: 'w-contract-api', from: 'contract', to: 'api', via: [[6.2, 0.5], [6.2, 5.4]], dash: true },
      { id: 'w-gha-api', from: 'gha', to: 'api', via: [] },
      { id: 'w-api-smsc', from: 'api', to: 'smsc', via: [[10.2, 6], [10.2, -0.5]] },
      { id: 'w-api-rcs', from: 'api', to: 'rcs', via: [[10.2, 6], [10.2, 6.5]] },
      { id: 'w-api-resend', from: 'api', to: 'resend', via: [[10.2, 6], [10.2, 3]] },
      { id: 'w-api-pg', from: 'api', to: 'pg', via: [[7.75, 6], [7.75, 13], [1.5, 13]] },
      { id: 'w-api-ch', from: 'api', to: 'ch', via: [[7.75, 6], [7.75, 13], [5.5, 13]] },
      { id: 'w-api-redis', from: 'api', to: 'redis', via: [[7.75, 6], [7.75, 13], [10, 13]], dash: true },
      { id: 'w-api-disk', from: 'api', to: 'disk', via: [[7.75, 6], [7.75, 13], [13.3, 13]] },
    ],
    lanes: [
      { id: 'host', from: [4.4, 2.8], to: [8.6, 2.8], label: 'one Hostinger server' },
    ],
  },

  steps: [
    { title: 'Many jobs, one small team', short: 'The problem', tag: 'Problem',
      show: ['users', 'ops', 'api', 'smsc', 'rcs', 'host'],
      focus: ['users', 'ops', 'api'],
      stats: { piece: '?', why: '?', cost: '?' },
      flows: [
        { path: ['api', 'smsc'], kind: 'msg', n: 2 },
        { path: ['api', 'rcs'], kind: 'msg', n: 1, delay: 0.6 },
      ],
      pills: [
        { at: 'users', text: 'dashboard or API key', icon: 'key' },
        { at: 'smsc', text: 'long-lived links', icon: 'antenna' },
      ],
      changed: [
        { sign: '+', text: 'Jobs: HTTPS, money, message log, carrier links, deploys' },
        { sign: '+', text: 'Each job gets one well-known tool' },
      ],
      body: ['Relay has to answer HTTPS calls quickly, keep every rupee exact, store every message and each change to it, hold open connections to mobile operators, and ship new code without losing anything in flight.',
        'A small team runs all of it, so the stack is a short list of well-known parts, each chosen for one job. This lesson walks them from the front door inward: what each does, why it was picked, and what it costs.'],
      idea: 'Every piece has a cost as well as a job. Knowing both is what lets you change one safely.' },

    { title: 'Go, and one process', short: 'Go', tag: 'Key idea',
      show: ['users', 'ops', 'nginx', 'api', 'host'],
      focus: ['api'], hot: ['api'],
      stats: { piece: 'Go 1.26, one binary', why: 'no network hops', cost: { v: 'scales up, not out', tone: 'bad' } },
      flows: [{ path: ['users', 'nginx', 'api'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'api', text: 'one static binary', icon: 'cpu' },
        { at: 'nginx', text: 'GOMEMLIMIT 1200MiB', icon: 'gauge', small: true },
      ],
      changed: [
        { sign: '+', text: 'control-api: API, pipeline, binds, workers' },
        { sign: '~', text: 'Static Linux binary in a memory-capped container' },
      ],
      body: ['The backend is written in <span class="term">Go</span> 1.26. The server is one static binary, <code>control-api</code>, with two small tools shipped beside it. It holds the HTTP API, the send pipeline, the SMPP binds, the RCS gateways, settlement and every timed worker.',
        'Go gives cheap concurrency (a lightweight goroutine per request or bind), fast compiled code, and a single file to ship. In production it runs in a container with <code>GOMEMLIMIT=1200MiB</code>.',
        'The cost: Relay grows by making this one process faster on a bigger machine, not by adding copies. If it stops, everything stops until it restarts.'],
      refs: ['go.mod::1.26.12', 'cmd/control-api/main.go::run', 'deploy/docker-compose.yml::GOMEMLIMIT', '.github/workflows/deploy.yml::CGO_ENABLED'] },

    { title: 'The API is generated from the frontend’s contract', short: 'Contract', tag: 'How it works',
      show: ['users', 'nginx', 'api', 'contract', 'host'],
      focus: ['contract', 'api'], hot: ['contract'],
      stats: { piece: 'chi + oapi-codegen', why: 'API can’t drift', cost: { v: 'regenerate first', tone: 'bad' } },
      flows: [{ path: ['contract', 'api'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'contract', text: 'owned by the frontend', icon: 'code' },
        { at: 'api', text: 'not written yet: 501', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'make generate: OpenAPI file → typed Go methods' },
        { sign: '+', text: 'chi routes and middleware around them' },
        { sign: '~', text: 'Unwritten operations answer 501' },
      ],
      body: ['The frontend team owns the API description, an <span class="term">OpenAPI</span> file. <code>make generate</code> runs <span class="term">oapi-codegen</span>, which turns it into Go: one typed method per operation, with typed requests and responses. The <span class="term">chi</span> router carries the routes and middleware.',
        'This is a “strict” server: a handler cannot return a shape the contract does not allow, or the code does not compile, except for the 26 routes mounted by hand. An operation nobody has written yet answers 501 from a generated stub.',
        'The cost: the contract moves first. The frontend’s file declared 381 operations as of 2026-12-19, about a hundred more than the 267 compiled in here, so new work starts by regenerating.'],
      refs: ['Makefile::generate', 'internal/gen/api/control.gen.go::StrictServerInterface', 'internal/api/unimplemented.go::Unimplemented', 'internal/api/server.go::NewRouter', 'docs/project/README.md'] },

    { title: 'nginx at the front door', short: 'nginx', tag: 'How it works',
      show: ['users', 'ops', 'nginx', 'api', 'host'],
      focus: ['users', 'ops', 'nginx'], hot: ['nginx'],
      stats: { piece: 'nginx + certbot', why: 'TLS, cheap limits', cost: { v: 'shared with other sites', tone: 'bad' } },
      flows: [
        { path: ['users', 'nginx', 'api'], kind: 'msg', n: 2 },
        { path: ['ops', 'nginx'], kind: 'msg', n: 1, delay: 0.5 },
      ],
      pills: [
        { at: 'nginx', text: 'TLS ends here', icon: 'lock' },
        { at: 'ops', text: '10 r/s on login', icon: 'gauge' },
        { at: 'api', text: 'only on 127.0.0.1', icon: 'shield', small: true },
      ],
      changed: [
        { sign: '+', text: 'One public door; TLS from a self-renewing certificate' },
        { sign: '+', text: 'Per-address limits; API keys exempt' },
        { sign: '~', text: '/v1/dev/ and /metrics: 403' },
      ],
      body: ['<span class="term">nginx</span> runs on the host, outside Docker, and is the only public door. It ends TLS with a certbot certificate that renews itself, then passes each request to the API on 127.0.0.1:8080.',
        'It also sheds load cheaply: 10 requests a second per address on login, signup and password routes, 2,000 for carrier webhooks, 30 elsewhere, with API-key calls exempt because the API limits keys itself. It answers 403 for <code>/v1/dev/</code> and <code>/metrics</code>.',
        'The cost: the same nginx serves other sites on this machine, so Relay may change only its own file.'],
      refs: ['deploy/nginx/relay-api.conf::relay_auth', 'deploy/nginx/relay-api.conf::relay_carrier_webhooks', 'deploy/nginx/relay-api.conf::relay_api_by_key', 'deploy/nginx/relay-api.conf::letsencrypt'] },

    { title: 'Postgres keeps the money', short: 'Postgres', tag: 'How it works',
      show: ['users', 'nginx', 'api', 'pg', 'host'],
      focus: ['api', 'pg'], hot: ['pg'],
      stats: { piece: 'Postgres 16 + RLS', why: 'transactions for money', cost: { v: 'one copy, no replica', tone: 'bad' } },
      flows: [{ path: ['api', 'pg'], kind: 'money', n: 3 }],
      pills: [
        { at: 'pg', text: 'row-level security', icon: 'shield' },
        { at: 'api', text: 'WithTenant sets the id', icon: 'key', small: true },
      ],
      changed: [
        { sign: '+', text: 'System of record: tenants, compliance, wallet ledger' },
        { sign: '+', text: 'Row-level security on every tenant table' },
        { sign: '~', text: 'goose migrations run before each swap' },
      ],
      body: ['<span class="term">Postgres</span> 16 is the system of record: tenants, users, registrations, campaigns, contacts, connections and the wallet ledger. Money needs transactions: a hold and its ledger row commit together or not at all.',
        'Every tenant table has <span class="term">row-level security</span> on <code>app.tenant_id</code>, set per transaction only in <code>WithTenant</code> and the batch ledger write, so a bug in one query cannot read another tenant’s rows. Schema changes are <span class="term">goose</span> migrations, run by each deploy.',
        'The cost: one instance, no replica. Every write lands on one disk in one machine.'],
      refs: ['internal/store/pool.go::WithTenant', 'internal/store/wallet.go', 'deploy/docker-compose.yml::shared_buffers', '.github/workflows/deploy.yml::GOOSE_VERSION'] },

    { title: 'ClickHouse keeps every message', short: 'ClickHouse', tag: 'How it works',
      show: ['users', 'nginx', 'api', 'pg', 'ch', 'host'],
      focus: ['api', 'ch'], hot: ['ch'],
      stats: { piece: 'ClickHouse 24.8', why: 'huge tables, fast counts', cost: { v: 'no send without it', tone: 'bad' } },
      flows: [{ path: ['api', 'ch'], kind: 'ok', n: 3 }],
      pills: [
        { at: [4, 8, 0], text: 'a new row per change', icon: 'layers' },
        { at: 'pg', text: 'money stays here', icon: 'wallet', small: true },
      ],
      changed: [
        { sign: '+', text: 'messages, events, campaign counts, server log' },
        { sign: '+', text: 'Each change writes a new version' },
        { sign: '~', text: 'Down: no sends, but the API answers' },
      ],
      body: ['<span class="term">ClickHouse</span> 24.8 is a column store, built for huge tables that are mostly appended to. It holds the messages, their events, campaign counts, the lookup from carrier reference to message, and every server log line.',
        'A message is never edited in place. Each change, from queued to accepted to delivered, writes a new version, and a <code>ReplacingMergeTree</code> keeps the newest. Columns compress well, and counts over millions of rows come back fast for reports.',
        'The cost: no transactions across rows, and without ClickHouse there is no send path, though the API stays up.'],
      refs: ['deploy/docker-compose.yml::24.8', 'db/clickhouse/001_messages.sql::ReplacingMergeTree', 'internal/store/message_writer.go::MessageWriter', 'internal/store/clickhouse.go::OpenClickHouse'] },

    { title: 'Redis keeps counters, never records', short: 'Redis', tag: 'How it works',
      show: ['users', 'nginx', 'api', 'pg', 'ch', 'redis', 'host'],
      focus: ['api', 'redis'], hot: ['redis'],
      stats: { piece: 'Redis 7, 128 MB', why: 'fast counters, pub/sub', cost: { v: 'limits fail open', tone: 'bad' } },
      flows: [{ path: ['api', 'redis'], kind: 'ok', n: 3 }],
      pills: [
        { at: 'redis', text: 'nothing saved to disk', icon: 'disk' },
        { at: 'api', text: 'down: sends continue', icon: 'check', tone: 'green', small: true },
      ],
      changed: [
        { sign: '+', text: 'Bans, login limits, send rate, frequency caps' },
        { sign: '+', text: 'Pub/sub for live dashboard updates' },
        { sign: '~', text: 'Lost on restart, by design' },
      ],
      body: ['<span class="term">Redis</span> 7 holds fast, short-lived state: bans on abusive addresses, login limits, each tenant’s send rate, frequency caps, and the publish/subscribe channel that pushes live updates to dashboards.',
        'It runs in 128 MB, evicts the least recently used keys when full, and saves nothing to disk. That is deliberate: nothing in it is the record.',
        'The cost of losing it is softer limits, not lost data. Rate limits fail open and frequency caps let messages through, so a Redis outage never stops a send.'],
      refs: ['internal/store/redis.go::OpenRedis', 'deploy/docker-compose.yml::allkeys', 'internal/api/abuse_guard.go::AbuseLimits', 'internal/sending/frequency_cap.go'] },

    { title: 'Talking to operators and vendors', short: 'Carriers', tag: 'How it works',
      show: ['nginx', 'api', 'smsc', 'rcs', 'resend', 'host'],
      focus: ['api', 'smsc', 'rcs', 'resend'], hot: ['smsc'],
      stats: { piece: 'gosmpp, HTTPS, Resend', why: 'standard protocols', cost: { v: 'SMS: no bind yet', tone: 'bad' } },
      flows: [
        { path: ['api', 'smsc'], kind: 'msg', n: 3 },
        { path: ['api', 'rcs'], kind: 'msg', n: 2, delay: 0.5 },
        { path: ['api', 'resend'], kind: 'ok', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'smsc', text: 'SMPP 3.4 binds', icon: 'antenna' },
        { at: 'rcs', text: 'one client per vendor', icon: 'cloud' },
        { at: 'resend', text: 'verify, reset, invites', icon: 'mail', small: true },
      ],
      changed: [
        { sign: '+', text: 'SMS: gosmpp binds; none enabled: sandbox' },
        { sign: '+', text: 'RCS: an HTTPS client per vendor' },
        { sign: '+', text: 'System email through Resend, if keyed' },
      ],
      body: ['SMS leaves over <span class="term">SMPP</span>, the telecom protocol for bulk text, through long-lived TCP binds to each operator’s <span class="term">SMSC</span> (its message centre) whose connection is enabled; with none, it goes to the built-in sandbox. The binds use <span class="term">gosmpp</span>, an open-source Go SMPP library, with Relay’s own throttling and DLT fields on top.',
        'RCS has an HTTPS client for each of five vendors: Airtel IQ, Vi RBM, Jio JBM, Google RBM and Trustsignal. In production on 21 Dec 2026, one Airtel IQ RCS account is live and no SMPP bind is configured. System email (verification, reset, invites, alerts) goes through <span class="term">Resend</span> when <code>RESEND_API_KEY</code> is set; without it, the email is only logged.',
        'The cost: WhatsApp and customer email have only fake providers today, so they never reach a real phone or inbox.'],
      refs: ['go.mod::gosmpp', 'internal/connector/smpp.go::SMPPBind', 'internal/connector/smpp.go::SMPPRouter', 'cmd/control-api/main.go::run', 'internal/connector/rcs_router.go::RCSRouter', 'internal/connector/rcs_airtel.go::AirtelRCS', 'internal/mailer/mailer.go::Mailer', 'deploy/api.env.example::RESEND_API_KEY'] },

    { title: 'Secrets: hash them or seal them', short: 'Secrets', tag: 'How it works',
      show: ['users', 'nginx', 'api', 'pg', 'smsc', 'rcs', 'host'],
      focus: ['api', 'pg'], hot: ['pg'],
      stats: { piece: 'argon2id, AES-GCM', why: 'a leak reveals little', cost: { v: 'key on the same box', tone: 'bad' } },
      flows: [{ path: ['api', 'pg'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'pg', text: 'hashes and sealed blobs', icon: 'lock' },
        { at: 'smsc', text: 'password sealed', icon: 'key', small: true },
      ],
      changed: [
        { sign: '+', text: 'Passwords: argon2id; tokens and keys: SHA-256' },
        { sign: '+', text: 'Carrier credentials: AES-GCM sealed' },
        { sign: '~', text: 'Rotating the key loses every credential' },
      ],
      body: ['Relay hashes what it only has to check. Passwords use <span class="term">argon2id</span>, a deliberately slow hash that resists guessing; session tokens and API keys are stored as SHA-256 hashes, so a database leak reveals none of them.',
        'It seals what it must later present to someone else. SMPP passwords and RCS vendor credentials are encrypted with <span class="term">AES-GCM</span> under <code>CONNECTION_ENCRYPTION_KEY</code>.',
        'The cost: that key sits in <code>api.env</code> on the same server as the database, and rotating it makes every stored credential unreadable.'],
      refs: ['internal/domain/auth/credentials.go::HashPassword', 'internal/domain/auth/credentials.go::HashToken', 'internal/store/developer.go::generateSecret', 'internal/platform/secrets/secrets.go::Box'] },

    { title: 'Shipping: GitHub Actions to one server', short: 'Deploy', tag: 'How it works',
      show: ['nginx', 'api', 'gha', 'pg', 'ch', 'redis', 'host'],
      focus: ['gha', 'api', 'pg', 'ch'], hot: ['gha'],
      stats: { piece: 'Actions + compose', why: 'gated, image rollback', cost: { v: 'restart per deploy', tone: 'bad' } },
      flows: [
        { path: ['gha', 'api'], kind: 'ok', n: 2 },
        { path: ['api', 'pg'], kind: 'ok', n: 1, delay: 0.8 },
        { path: ['api', 'ch'], kind: 'ok', n: 1, delay: 1.1 },
      ],
      pills: [
        { at: 'gha', text: 'push to main', icon: 'send' },
        { at: 'nginx', text: 'unhealthy: roll back', icon: 'refresh', warn: true },
        { at: 'redis', text: 'loopback only', icon: 'lock', small: true },
      ],
      changed: [
        { sign: '+', text: 'Scan, vet, no-database tests, build, upload' },
        { sign: '+', text: 'Dump, migrate both databases, swap the API' },
        { sign: '~', text: 'No /healthz: old image back, schema stays' },
      ],
      body: ['Every push to <code>main</code> starts a <span class="term">GitHub Actions</span> run. It checks for known vulnerabilities with <code>govulncheck</code>, vets, runs the tests that need no database, and builds static binaries, then copies them to the server over SSH. Two deploys never run at once.',
        'On the server it dumps Postgres, runs the goose migrations and the ClickHouse migrator (every statement is safe to run twice), builds the image and swaps the API container. If <code>/healthz</code> does not come up, it rolls back to the previous image.',
        'The rollback restores the old image, not the old schema: migrations run before the swap and are never reversed. All four containers run under <span class="term">Docker compose</span> and listen on loopback only.'],
      refs: ['.github/workflows/deploy.yml::govulncheck', '.github/workflows/deploy.yml::concurrency', '.github/workflows/deploy.yml::pure', 'scripts/clickhouse_migrate.py::idempotent', 'deploy/docker-compose.yml::relay', 'deploy/Dockerfile'] },

    { title: 'What is deliberately missing', short: 'Not here', tag: 'Key idea',
      show: ['users', 'nginx', 'api', 'smsc', 'disk', 'host'],
      focus: ['api', 'disk'], hot: ['disk'],
      stats: { piece: 'Kafka off, no k8s', why: 'one less system to run', cost: { v: 'safety on one disk', tone: 'bad' } },
      flows: [
        { path: ['users', 'nginx', 'api'], kind: 'msg', n: 2 },
        { path: ['api', 'disk'], kind: 'ok', n: 2, delay: 0.9 },
        { path: ['smsc', 'api'], kind: 'dlr', n: 2, delay: 1.4 },
      ],
      pills: [
        { at: 'disk', text: 'fsync, then answer', icon: 'disk' },
        { at: 'api', text: 'up to 1,000 per hold', icon: 'layers' },
        { at: 'smsc', text: 'receipt logged, then ack', icon: 'receipt', small: true },
      ],
      changed: [
        { sign: '~', text: 'Kafka built, off in production; no k8s' },
        { sign: '+', text: 'Coalescer batches sends in memory' },
        { sign: '+', text: 'Send journal and receipt log on disk' },
      ],
      body: ['Kafka support is merged (<code>internal/bus</code>) but off in production. Switched on (<code>BUS_DRIVER=kafka</code> and <code>BUS_SHADOW_PUBLISH=true</code>), it only gets a copy of each settled message, and nothing reads it yet. There is no Kubernetes, and Relay is still one process: the queue’s jobs are done in memory and on local disk.',
        'The <code>Coalescer</code> batches concurrent sends per tenant, up to 1,000 per wallet hold. The send journal is fsynced before the customer gets a 202, and the receipt log before a carrier’s receipt is acknowledged. After a crash, both are replayed on restart.',
        'The cost: that safety lives on one disk. A second process needs the split of work across nodes, which is planned in <code>deploy/multinode</code> but not built.'],
      refs: ['internal/bus/bus.go::Catalogue', 'internal/bus/shadow.go::Shadow', 'internal/platform/config/multinode.go::loadMultinode', 'deploy/multinode/RUNBOOK.md', 'documentation/throughput-study/architecture-and-tests.md', 'internal/sending/coalesce.go::Coalescer', 'internal/sending/coalesce.go::coalesceMaxBatch=1000', 'internal/sending/send_journal.go::SendJournal', 'internal/sending/receipt_log.go::ReceiptLog'] },

    { title: 'One server, no failover', short: 'One server', tag: 'Case',
      show: ['users', 'nginx', 'api', 'pg', 'ch', 'redis', 'disk', 'host'],
      focus: ['nginx', 'api', 'pg', 'ch', 'redis', 'disk'], hot: ['api'],
      stats: { piece: 'one Hostinger server', why: 'cheap, simple', cost: { v: 'no failover', tone: 'bad' } },
      flows: [{ path: ['users', 'nginx'], kind: 'fail', n: 2, label: 'host down' }],
      pills: [
        { at: 'api', text: 'one machine, one disk', icon: 'server', warn: true },
        { at: 'disk', text: 'same disk unless set', icon: 'alert', warn: true },
        { at: 'users', text: 'no published SLA', icon: 'x', small: true },
      ],
      changed: [
        { sign: '+', text: 'Host, disk or network fails: everything stops' },
        { sign: '~', text: 'Nightly backup; off-box copy only if configured' },
        { sign: '~', text: 'Competitors publish 99.9% to 99.99%' },
      ],
      body: ['Everything runs on one Hostinger server. If the machine, its disk or its network fails, the API, the binds and all four datastores stop together, and no second copy takes over. Each deploy also restarts the only API process.',
        'A backup runs nightly between 02:30 and 02:40, and every deploy keeps a Postgres dump. Until an off-box target, <code>BACKUP_RCLONE_TARGET</code>, is set, those copies sit on the same disk. Production does not set it (checked 21 Dec 2026), so today the backups share the server’s disk.',
        'Enterprise buyers ask about this first. Twilio publishes 99.95% monthly API availability, 99.99% on its Enterprise Edition; Kaleyra claims 99.9% to 99.99% uptime. Relay publishes no availability figure today.'],
      idea: '99.95% of a 30-day month is about 22 minutes of downtime (our arithmetic). On one server, every deploy, reboot and disk swap has to fit inside that.',
      refs: ['deploy/relay-backup.timer::OnCalendar', 'deploy/relay-backup.timer::RandomizedDelaySec', 'deploy/relay-backup.sh::BACKUP_RCLONE_TARGET', 'deploy/docker-compose.yml::unless'],
      sources: [
        { title: 'Twilio, Service Level Agreement for Twilio APIs', url: 'https://twilio.com/en-us/legal/service-level-agreement/twilio-apis', date: '2026-04-09' },
        { title: 'Tata Communications (Kaleyra), SMS platform page', url: 'https://www.tatacommunications.com/kaleyra/cpaas/sms-platform', date: 'undated, read 2026-12-20' },
      ] },

    { title: 'Few parts, each for one job', short: 'Summary', tag: 'Insight',
      show: ['users', 'ops', 'contract', 'gha', 'nginx', 'api', 'resend', 'smsc', 'rcs', 'pg', 'ch', 'redis', 'disk', 'host'],
      focus: ['nginx', 'api', 'pg', 'ch', 'redis', 'disk'],
      stats: { piece: 'the whole stack', why: 'one team can hold it', cost: { v: 'one machine', tone: 'bad' } },
      flows: [
        { path: ['users', 'nginx', 'api'], kind: 'msg', n: 2 },
        { path: ['api', 'smsc'], kind: 'msg', n: 2, delay: 0.6 },
        { path: ['api', 'pg'], kind: 'money', n: 1, delay: 1 },
        { path: ['api', 'ch'], kind: 'ok', n: 1, delay: 1.2 },
      ],
      changed: [
        { sign: '~', text: 'Door, one process, three stores, disk, carriers' },
        { sign: '~', text: 'Kafka built but off: no copy is read yet' },
        { sign: '+', text: 'Next gap: a second server and an off-box backup' },
      ],
      body: ['Read the stack from the outside in: nginx at the door, one Go process doing the work, Postgres for money, ClickHouse for messages, Redis for counters, local disk for the journals, and SMPP and HTTPS clients out to the carriers. Kafka is built but off.',
        'It is small enough for one team to hold in their heads, and fast on one machine. Its weak point is that one machine: the gap that matters most to enterprise buyers is a second server, a database replica and a backup confirmed to be kept somewhere else.'] },
  ],
});

/* ---------------------------------------------------------------- Daily operations

   back      approvals [3.5,1.5]    SMSC mast [8,1]          GitHub Actions [12,1.5] (wire down gx 9)
             lane "every 2 s to 30 s" at gy 3.4, between the back row and the middle
   middle    operators [-0.5,6.5] → console [3.5,6.5] → control-api [8,6.5] → tenants [12,6.5]
             lane "every 1 min to 1 h" at gy 8.8, right of the api → Postgres wire
   front     operator-admin [3.5,11] → Postgres [8,11] → backups [12,11]
             (operators reach the CLI over SSH, down the left edge at gx -0.5) */
RELAY.lesson({
  id: 'daily-operations', chapter: 'ops', order: 0.5, title: 'What the team does every day', minutes: 11, level: 'Beginner',
  summary: 'Who does what to keep Relay running: the work operators do by hand in the console and on the server, and the workers that run on a timer inside control-api.',
  learn: [
    { text: 'What waits in the approvals queue', at: 1 },
    { text: 'How money gets into a tenant’s wallet today', at: 3 },
    { text: 'Which powers live only in the server CLI', at: 6 },
    { text: 'Every timed worker and how often it runs', at: 8 },
    { text: 'What is manual today and will not scale', at: 10 },
  ],
  stats: [
    { id: 'who', label: 'Who does it', icon: 'user' },
    { id: 'how', label: 'Where', icon: 'settings' },
    { id: 'often', label: 'How often', icon: 'clock' },
  ],

  scene: {
    label: 'People and workers that run Relay',
    nodes: [
      { id: 'ops', kind: 'crowd', at: [-0.5, 6.5], tone: 'slate', count: 6, label: 'Operators', sub: 'platform staff' },
      { id: 'console', kind: 'block', at: [3.5, 6.5], tone: 'blue', icon: 'settings', label: 'Console', sub: '/v1/operator' },
      { id: 'queue', kind: 'block', at: [3.5, 1.5], tone: 'violet', icon: 'list', label: 'Approvals', sub: 'queue', size: 1.6, height: 0.9 },
      { id: 'api', kind: 'block', at: [8, 6.5], tone: 'blue', icon: 'cpu', label: 'control-api', sub: 'workers inside', size: 2.2, height: 1.2 },
      { id: 'smsc', kind: 'tower', at: [8, 1], tone: 'orange', icon: 'antenna', label: 'Operator\nSMSC', sub: 'SMPP binds' },
      { id: 'gha', kind: 'block', at: [12, 1.5], tone: 'slate', icon: 'refresh', label: 'GitHub\nActions', sub: 'deploy', size: 1.6, height: 0.9 },
      { id: 'tenants', kind: 'crowd', at: [12, 6.5], tone: 'mint', count: 8, label: 'Tenants', sub: 'customers' },
      { id: 'cli', kind: 'block', at: [3.5, 11], tone: 'slate', icon: 'code', label: 'operator-admin', sub: 'server CLI', size: 1.6, height: 0.9 },
      { id: 'pg', kind: 'db', at: [8, 11], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'ledger, config' },
      { id: 'backup', kind: 'disk', at: [12, 11], tone: 'sand', icon: 'disk', label: 'Backups', sub: 'nightly' },
    ],
    wires: [
      { id: 'w-ops-console', from: 'ops', to: 'console', via: [] },
      { id: 'w-console-queue', from: 'console', to: 'queue', via: [] },
      { id: 'w-console-api', from: 'console', to: 'api', via: [] },
      { id: 'w-api-smsc', from: 'api', to: 'smsc', via: [] },
      { id: 'w-api-tenants', from: 'api', to: 'tenants', via: [] },
      { id: 'w-api-pg', from: 'api', to: 'pg', via: [] },
      { id: 'w-ops-cli', from: 'ops', to: 'cli', via: [[-0.5, 11]] },
      { id: 'w-cli-pg', from: 'cli', to: 'pg', via: [] },
      { id: 'w-pg-backup', from: 'pg', to: 'backup', via: [] },
      { id: 'w-gha-api', from: 'gha', to: 'api', via: [[9, 1.5], [9, 5.4]] },
    ],
    lanes: [
      { id: 'fast', from: [5, 3.4], to: [10.6, 3.4], label: 'every 2 s to 30 s' },
      { id: 'slow', from: [9.8, 8.8], to: [13, 8.8], label: 'every 1 min to 1 h' },
    ],
  },

  steps: [
    { title: 'Two kinds of work keep Relay running', short: 'The problem', tag: 'Problem',
      show: ['ops', 'console', 'api', 'tenants', 'pg'],
      focus: ['ops', 'api'],
      stats: { who: '?', how: '?', often: '?' },
      flows: [
        { path: ['ops', 'console', 'api'], kind: 'msg', n: 2 },
        { path: ['api', 'tenants'], kind: 'ok', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'ops', text: 'decisions, by hand', icon: 'user' },
        { at: 'api', text: 'chores, on a timer', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'People: approve, price, fund, police' },
        { sign: '+', text: 'Workers: retry, launch, settle, clean up' },
      ],
      body: ['Customers, called <span class="term">tenants</span>, see only their dashboard and API. Behind it, two kinds of work keep Relay running.',
        '<span class="term">Operators</span>, the platform staff, make the decisions: who may send, through which carrier, at what price, with how much money. <span class="term">Workers</span>, loops inside <code>control-api</code>, do the chores on a timer: retry, launch, settle, clean up.',
        'This lesson lists both, with what each costs the team in time.'] },

    { title: 'The approvals queue', short: 'Approvals', tag: 'How it works',
      show: ['ops', 'console', 'queue', 'api'],
      focus: ['ops', 'console', 'queue'], hot: ['queue'],
      stats: { who: 'operator', how: 'console', often: 'every new item' },
      flows: [
        { path: ['ops', 'console', 'queue'], kind: 'ok', n: 3 },
      ],
      pills: [
        { at: 'queue', text: 'pending until approved', icon: 'hourglass' },
        { at: 'console', text: 'approve or reject', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'DLT registrations, sender IDs, templates' },
        { sign: '+', text: 'RCS agents' },
        { sign: '~', text: 'Nothing sends until its item is approved' },
      ],
      body: ['India’s rules say a business must register itself, its sender headers and its message templates on an operator’s <span class="term">DLT</span> (distributed ledger) portal before it may send. Relay mirrors that: each registration, sender ID and template a tenant files starts as <code>pending_review</code>; an RCS agent starts as <code>draft</code> and joins the queue at <code>verification_submitted</code>.',
        'An operator opens the approvals queue, checks the item against the tenant’s registration, and approves or rejects it. Until then the tenant cannot use it to send.'],
      refs: ['db/migrations/00008_compliance.sql::pending_review', 'internal/gen/api/control.gen.go::RcsAgentStatusVerificationSubmitted', 'internal/api/operator.go::Server.GetApprovalQueue', 'internal/api/operator.go::Server.ApproveRegistrationItem', 'internal/api/operator.go::Server.ApproveSenderItem', 'internal/api/operator.go::Server.ApproveTemplateItem', 'internal/api/rcs_agents.go::Server.ApproveRcsAgent'],
      sources: [
        { title: 'TRAI, Telecom Commercial Communications Customer Preference Regulations 2018, Schedule I', url: 'https://trai.gov.in/sites/default/files/2025-01/RegulationUcc19072018.pdf', date: '2018-07-19' },
      ] },

    { title: 'Routes, rates and carrier connections', short: 'Routes', tag: 'How it works',
      show: ['ops', 'console', 'api', 'smsc'],
      focus: ['console', 'api', 'smsc'], hot: ['smsc'],
      stats: { who: 'operator', how: 'console', often: 'when carriers change' },
      flows: [
        { path: ['ops', 'console', 'api', 'smsc'], kind: 'msg', n: 2 },
      ],
      pills: [
        { at: 'smsc', text: 'bind live within a minute', icon: 'plug' },
        { at: 'console', text: 'routes, rates, binds', icon: 'route' },
      ],
      changed: [
        { sign: '+', text: 'Routes: country, channel, carrier, priority' },
        { sign: '+', text: 'Default rates and per-tenant overrides' },
        { sign: '+', text: 'SMPP connections, tested from the console' },
      ],
      body: ['A <span class="term">route</span> says which carrier carries a country and channel, at what cost, in what order of preference. A <span class="term">rate</span> is what the tenant pays; operators set defaults and per-tenant overrides.',
        'An <span class="term">SMPP connection</span> holds a carrier account: host, port, system ID, a sealed password, a speed limit. Operators test it from the console; the binds worker picks up a new or changed connection within a minute.'],
      refs: ['internal/api/operator.go::Server.CreateRoute', 'internal/api/operator.go::Server.CreateRateOverride', 'internal/api/connections.go::Server.CreateConnection', 'internal/api/connections.go::Server.TestConnection', 'internal/api/connections.go::Server.ReloadSMPPBinds'] },

    { title: 'Money in: credit by hand', short: 'Money in', tag: 'How it works',
      show: ['ops', 'console', 'api', 'tenants', 'cli', 'pg'],
      focus: ['ops', 'console', 'cli', 'pg', 'tenants'], hot: ['pg'],
      stats: { who: 'operator (admin)', how: 'console or CLI', often: 'every top-up' },
      flows: [
        { path: ['ops', 'console', 'api', 'pg'], kind: 'money', n: 2 },
        { path: ['ops', 'cli', 'pg'], kind: 'money', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'tenants', text: 'card top-up: 422', icon: 'x', warn: true },
        { at: 'pg', text: 'credit + invoice, one tx', icon: 'receipt' },
        { at: 'cli', text: 'credit-wallet', icon: 'wallet', small: true },
      ],
      changed: [
        { sign: '+', text: 'Operator credits the wallet and raises an invoice' },
        { sign: '+', text: 'Credit limits, recorded payments, invoices' },
        { sign: '-', text: 'No self-service card top-up' },
      ],
      body: ['Today, a tenant cannot add money themselves. No payment gateway is configured, so a card top-up answers 422 and asks them to pay by bank transfer.',
        'An admin operator then credits the wallet, from the console or with <code>operator-admin credit-wallet</code>. The credit and the invoice for it are written in one transaction: credit with no invoice is money given away.',
        'Operators also set credit limits, record payments as they arrive, and list and export invoices.'],
      refs: ['internal/api/wallet.go::Server.TopUpWallet', 'internal/domain/billing/gateway.go::ManualGateway', 'internal/api/postpaid.go::Server.CreditTenantWallet', 'cmd/operator-admin/main.go::creditWallet', 'internal/api/postpaid.go::Server.SetTenantCreditLimit', 'internal/api/postpaid.go::Server.RecordTenantPayment', 'internal/api/postpaid.go::Server.ListTenantInvoices'] },

    { title: 'Tenant care', short: 'Tenants', tag: 'How it works',
      show: ['ops', 'console', 'api', 'tenants'],
      focus: ['console', 'api', 'tenants'], hot: ['tenants'],
      stats: { who: 'operator (admin for suspend, impersonate)', how: 'console', often: 'on request' },
      flows: [
        { path: ['ops', 'console', 'api', 'tenants'], kind: 'msg', n: 2 },
      ],
      pills: [
        { at: 'tenants', text: 'suspend, reinstate', icon: 'ban' },
        { at: 'console', text: 'act as tenant: 1 hour', icon: 'eye' },
        { at: 'api', text: 'channel on or off', icon: 'plug', small: true },
      ],
      changed: [
        { sign: '+', text: 'Suspend and reinstate a tenant' },
        { sign: '+', text: 'Switch a channel on or off per tenant' },
        { sign: '+', text: 'Impersonate for support: one hour, logged' },
      ],
      body: ['Operators <span class="term">suspend</span> a tenant that breaks the rules, which stops its sending, and reinstate it later. They also switch each channel on or off per tenant.',
        'For support, an admin operator can <span class="term">impersonate</span> a tenant: see the dashboard exactly as the customer does. Each session lasts at most one hour and is logged with the operator and address.',
        'A per-tenant throttle can be recorded too, but today the send path does not read it.'],
      refs: ['internal/api/operator.go::Server.SuspendTenant', 'internal/api/operator.go::Server.ReinstateTenant', 'internal/api/channels.go::Server.setTenantChannel', 'internal/api/impersonation.go::Server.startImpersonation', 'internal/api/operator.go::Server.requireOperatorAdmin', 'internal/api/impersonation.go::impersonationLifetime=time.Hour', 'internal/api/operator.go::Server.ThrottleTenant'] },

    { title: 'Abuse and support', short: 'Abuse', tag: 'How it works',
      show: ['ops', 'console', 'api', 'tenants', 'cli'],
      focus: ['api', 'tenants', 'console', 'cli'], hot: ['api'],
      stats: { who: 'Redis guard + operator', how: 'automatic + console', often: 'on every request' },
      flows: [
        { path: ['tenants', 'api'], kind: 'fail', n: 2, label: 'banned' },
        { path: ['ops', 'console', 'api'], kind: 'msg', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'api', text: 'bans: 15 min to 24 h', icon: 'ban', warn: true },
        { at: 'console', text: 'abuse flag: by hand', icon: 'alert' },
        { at: 'cli', text: 'bans, unban', icon: 'code', small: true },
      ],
      changed: [
        { sign: '+', text: 'Automatic: address bans, longer each time' },
        { sign: '+', text: 'By hand: abuse flags, dismissed or acted on' },
        { sign: '+', text: 'Support tickets resolved in the console' },
      ],
      body: ['Floods are handled automatically. An address that goes over its per-minute limit is banned for 15 minutes, then 1 hour, 4 hours and 24 hours on later strikes. Operators list and lift bans with <code>operator-admin bans</code> and <code>unban</code>.',
        'Abuse by a tenant, such as spam content, is judged by people: an operator flags the tenant for review and later dismisses the flag or suspends. Tenants raise support tickets from the dashboard; operators answer, resolve and reopen them in the console.'],
      refs: ['internal/api/abuse_guard.go::AbuseLimits', 'internal/api/abuse_guard.go::banLadder', 'internal/api/abuse_guard.go::Unban', 'internal/api/operator.go::Server.FlagTenantForAbuse', 'internal/api/operator.go::Server.DismissFlag', 'internal/api/support.go::Server.CreateSupportTicket', 'internal/api/operator.go::Server.ResolveSupportTicket'] },

    { title: 'Powers that live only on the server', short: 'Server CLI', tag: 'Key idea',
      show: ['ops', 'cli', 'pg', 'console'],
      focus: ['ops', 'cli', 'pg'], hot: ['cli'],
      stats: { who: 'operator with SSH', how: 'operator-admin', often: 'rare, deliberate' },
      flows: [
        { path: ['ops', 'cli', 'pg'], kind: 'msg', n: 2 },
      ],
      pills: [
        { at: 'cli', text: 'needs SSH to the server', icon: 'lock' },
        { at: 'pg', text: 'RCS agent marked live', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'Staff accounts: create, disable, reset' },
        { sign: '+', text: 'RCS launches and RCS vendor accounts' },
        { sign: '+', text: 'Send caps and shares; IP bans' },
      ],
      body: ['Some powers are not in the console at all. They run as <code>operator-admin</code> on the server, so using them needs SSH access, a second, stronger lock than a password.',
        'Only here: creating, disabling and resetting staff accounts; marking an RCS agent live after a carrier launches it (<code>rcs-launch</code>); adding, testing and switching RCS vendor accounts; daily send caps and shares; listing and lifting IP bans. Wallet credits can be done here too, as well as in the console. Secrets are typed without echo.'],
      refs: ['cmd/operator-admin/main.go::create', 'cmd/operator-admin/main.go::launchRCSAgent', 'cmd/operator-admin/rcs_connections.go::runRCSConnection', 'cmd/operator-admin/main.go::sendCap', 'internal/api/abuse_guard.go::Bans', 'cmd/operator-admin/main.go::creditWallet', 'internal/api/postpaid.go::Server.CreditTenantWallet', 'cmd/operator-admin/main.go::readPassword'] },

    { title: 'Deploys and nightly backups', short: 'Deploys', tag: 'How it works',
      show: ['api', 'gha', 'pg', 'backup', 'cli'],
      focus: ['gha', 'api', 'pg', 'backup'], hot: ['backup'],
      stats: { who: 'Actions, systemd', how: 'push to main; timer', often: 'each push; 02:30 nightly' },
      flows: [
        { path: ['gha', 'api'], kind: 'ok', n: 2 },
        { path: ['pg', 'backup'], kind: 'ok', n: 2, delay: 1 },
      ],
      pills: [
        { at: 'gha', text: 'unhealthy: roll back', icon: 'refresh' },
        { at: 'backup', text: 'kept: last 14', icon: 'disk' },
      ],
      changed: [
        { sign: '+', text: 'Push to main deploys; failure rolls back' },
        { sign: '+', text: 'Nightly: Postgres, message log, media' },
        { sign: '~', text: 'Off-box copy only if configured' },
      ],
      body: ['A push to <code>main</code> deploys itself: GitHub Actions tests, builds, dumps Postgres, migrates and swaps the API, and rolls back if it does not come up healthy. The person’s job is to watch it finish and check the change on the public API.',
        'A systemd timer runs the backup every night between 02:30 and 02:40: a Postgres dump, the ClickHouse message log and uploaded media, keeping the last 14 of each. Until <code>BACKUP_RCLONE_TARGET</code> is set, the copies stay on the same disk.'],
      refs: ['.github/workflows/deploy.yml::healthz', 'deploy/relay-backup.timer::OnCalendar', 'deploy/relay-backup.timer::RandomizedDelaySec', 'deploy/relay-backup.sh::pg_dump', 'deploy/relay-backup.sh::BACKUP_RCLONE_TARGET'] },

    { title: 'Workers on a short clock', short: 'Fast workers', tag: 'How it works',
      show: ['api', 'smsc', 'tenants', 'pg', 'fast'],
      focus: ['api', 'tenants', 'fast'], hot: ['fast'],
      stats: { who: 'control-api', how: 'supervised loops', often: '2 s, 15 s, 30 s' },
      flows: [
        { path: ['api', 'tenants'], kind: 'ok', n: 3 },
        { path: ['api', 'smsc'], kind: 'msg', n: 2, delay: 0.7 },
      ],
      pills: [
        { at: 'tenants', text: 'webhook retries: 15 s', icon: 'refresh' },
        { at: 'smsc', text: 'campaigns, journeys: 30 s', icon: 'send' },
        { at: 'pg', text: 'panic caught; next tick runs', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '+', text: 'delivery-drainer 2 s, webhook-retries 15 s' },
        { sign: '+', text: 'campaign-scheduler 30 s, journeys 30 s' },
      ],
      body: ['Each worker is a loop that <code>Supervise</code> runs on a fixed interval; if one panics, it is recorded and the loop carries on. Four run on a short clock.',
        '<b>delivery-drainer</b>, every 2 s, applies the sandbox carrier’s receipts (real carriers send theirs in). <b>webhook-retries</b>, every 15 s, makes owed webhook calls. <b>campaign-scheduler</b>, every 30 s, launches campaigns whose time has come. <b>journeys</b>, every 30 s, moves contacts through journey steps.'],
      refs: ['internal/platform/resilience/resilience.go::Supervise', 'cmd/control-api/main.go::run', 'internal/sending/drain.go::Service.DrainSandboxReports', 'internal/api/webhook_emit.go::Server.RetryDueWebhooks', 'internal/api/campaign_scheduler.go::Server.LaunchDueCampaigns', 'internal/api/journey_engine.go::Server.RunJourneys'] },

    { title: 'Workers on a long clock', short: 'Slow workers', tag: 'How it works',
      show: ['api', 'smsc', 'tenants', 'pg', 'fast', 'slow'],
      focus: ['api', 'pg', 'smsc', 'slow'], hot: ['slow'],
      stats: { who: 'control-api', how: 'supervised loops', often: '1 min to 1 h' },
      flows: [
        { path: ['api', 'smsc'], kind: 'msg', n: 1 },
        { path: ['api', 'pg'], kind: 'money', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'smsc', text: 'binds, RCS: each minute', icon: 'plug' },
        { at: 'pg', text: 'reconciler: 15 min', icon: 'refresh' },
        { at: 'tenants', text: 'alerts, reports: 5 min', icon: 'mail', small: true },
      ],
      changed: [
        { sign: '+', text: 'smpp-binds 1 min, rcs-connections 1 min' },
        { sign: '+', text: 'alerts 5 min, scheduled-reports 5 min' },
        { sign: '+', text: 'reconciler 15 min; retention, invoicing 1 h' },
      ],
      body: ['<b>smpp-binds</b> and <b>rcs-connections</b>, every minute, bring carrier accounts in line with the console. <b>alerts</b> and <b>scheduled-reports</b>, every 5 minutes, email tenants a breached alert or a report that is due, when <code>RESEND_API_KEY</code> is set.',
        '<b>reconciler</b>, every 15 minutes, expires messages with no receipt after 48 hours and refunds them; the same tick releases holds whose rows never landed and finishes campaigns stuck mid-send.',
        'Every hour, <b>log-retention</b>, <b>message-retention</b> and <b>send-key-retention</b> delete old rows (idempotency keys after a day), and <b>invoicing</b> issues last month’s invoices early in a new month. <b>release-retention</b>, every 10 minutes, prunes old refund records.'],
      refs: ['cmd/control-api/main.go::run', 'internal/sending/holds.go::Service.ReleaseUnrecordedHolds', 'internal/api/idempotency_purge.go::Server.PurgeExpiredSendKeys', 'internal/sending/holds.go::PruneMessageReleases', 'internal/api/connections.go::Server.ReloadSMPPBinds', 'internal/api/rcs_connections.go::Server.ReloadRCSConnections', 'internal/api/alert_engine.go::Server.EvaluateAlerts', 'internal/api/alert_engine.go::Server.SendDueReports', 'internal/sending/reconciler.go::Service.Reconcile', 'internal/sending/reconciler.go::DefaultValidityWindow=48*time.Hour', 'internal/sending/campaign_reconcile.go::ReconcileStuckCampaigns', 'internal/api/retention.go::Server.PurgeExpiredLogs', 'internal/api/retention.go::Server.EnforceMessageRetention', 'internal/api/invoicing.go::Server.IssueMonthlyInvoices'] },

    { title: 'What is manual today and will not scale', short: 'Manual work', tag: 'Case',
      show: ['ops', 'console', 'queue', 'api', 'tenants', 'cli', 'pg'],
      focus: ['ops', 'queue', 'cli', 'console'], hot: ['ops'],
      stats: { who: { v: 'a person, every time', tone: 'bad' }, how: 'console, CLI', often: { v: 'grows with tenants', tone: 'bad' } },
      flows: [
        { path: ['ops', 'console', 'queue'], kind: 'msg', n: 2 },
        { path: ['ops', 'cli', 'pg'], kind: 'money', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'queue', text: 'every item by hand', icon: 'list', warn: true },
        { at: 'cli', text: 'every rupee typed', icon: 'wallet', warn: true },
        { at: 'tenants', text: 'throttle not enforced', icon: 'gauge', small: true },
      ],
      changed: [
        { sign: '~', text: 'Wallet credits: a person per top-up' },
        { sign: '~', text: 'Approvals and abuse flags: a person per item' },
        { sign: '~', text: 'RCS launch: SSH and a command' },
      ],
      body: ['Four jobs grow with every new customer and today need a person each time. <b>Wallet credits:</b> there is no card or gateway top-up, so every rupee is typed by an operator. <b>Approvals:</b> each registration, sender, template and agent is checked by hand.',
        '<b>RCS launch:</b> marking an agent live needs SSH and a command on the server. <b>Abuse:</b> tenant flags are raised and judged by people, and the per-tenant throttle is recorded but not enforced.',
        'Each is workable while tenants are few. Wallet credits hurt first, because a late credit stops a customer from sending.'] },

    { title: 'People decide, workers repeat', short: 'Summary', tag: 'Insight',
      show: ['ops', 'console', 'queue', 'api', 'smsc', 'gha', 'tenants', 'cli', 'pg', 'backup', 'fast', 'slow'],
      focus: ['ops', 'api'],
      stats: { who: 'operators + workers', how: 'console, CLI, timers', often: '2 s to nightly' },
      flows: [
        { path: ['ops', 'console', 'api'], kind: 'msg', n: 2 },
        { path: ['api', 'tenants'], kind: 'ok', n: 2, delay: 0.6 },
        { path: ['pg', 'backup'], kind: 'ok', n: 1, delay: 1.2 },
      ],
      changed: [
        { sign: '~', text: 'By hand: approve, route, price, fund, police' },
        { sign: '~', text: 'On a timer: fourteen supervised workers' },
      ],
      body: ['Operators decide: what may be sent, through which carrier, at what price, with whose money, and who has crossed a line. The console covers most of it; the riskiest powers need SSH.',
        'Workers repeat: fourteen loops inside control-api, from every 2 seconds to every hour, plus a deploy on every push and a backup every night. To grow, move decisions that follow a rule from the first list to the second.'],
      refs: ['cmd/control-api/main.go::run', 'internal/platform/resilience/resilience.go::Supervise'] },
  ],
});
}
