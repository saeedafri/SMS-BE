/* Isometric build of chapter 06, "Trust and compliance".
   Text is the fact-checked chapter in ../lessons/trust.js, kept as it is (security corrections
   included); each scene is laid out for the isometric floor described in CONTRACT.md.
   Screen x grows with gx - gy, screen y with gx + gy. */

/* ------------------------------------------------------------ Identity
   Three ways in, one row each, running down-right along gx:

     dashboard  browser [1.2,1.5] → login [4.3,1.5] → session [7.6,1.5] → roles [10.9,1.5]
                login ↓ totp [5.5,4.8] ↑ opauth (one TOTP check, two sign-ins) · lane "tenant token, 1 hour" at gy 5.6
     operators  operator [1,8.5] → opauth [4.3,8.5] → imp [7.6,8.5] → pg [10.9,8.5]
     API keys   apiclient [3,12.6] → keyauth [6.3,12.6] → scopes [9.6,12.6]
   Rows sit 7 tiles apart and the API row is shifted right, so no node stands straight below
   another's hanging label; totp sits off the browser's column. */
RELAY.lesson({
  id: 'accounts-keys', chapter: 'trust', order: 1, title: 'Accounts, sessions and API keys', minutes: 8, level: 'Intermediate',
  summary: 'How people, servers and platform staff prove who they are, and what each credential lets them reach.',
  learn: [
    { text: 'How passwords and session tokens are stored', at: 1 },
    { text: 'What the four tenant roles can do', at: 4 },
    { text: 'What an API key looks like and what its scopes allow', at: 5 },
    { text: 'How an operator signs in as a tenant, on the record', at: 7 },
    { text: 'What a stolen database dump would and would not yield', at: 8 },
  ],
  stats: [
    { id: 'who', label: 'Caller', icon: 'user' },
    { id: 'stored', label: 'Stored as', icon: 'lock' },
    { id: 'reach', label: 'Can reach', icon: 'key' },
  ],

  scene: {
    label: 'Three ways in',
    nodes: [
      { id: 'browser', kind: 'crowd', at: [1.2, 1.5], tone: 'mint', count: 5, size: [2.2, 2], label: 'Dashboard\nuser', sub: 'email + password' },
      { id: 'login', kind: 'block', at: [4.3, 1.5], tone: 'blue', icon: 'lock', label: 'Sign-in', sub: 'argon2id' },
      { id: 'session', kind: 'block', at: [7.6, 1.5], tone: 'blue', icon: 'key', label: 'Session token', sub: 'stored as SHA-256' },
      { id: 'roles', kind: 'block', at: [10.9, 1.5], tone: 'blue', icon: 'users', label: 'Tenant roles', sub: 'owner … viewer' },
      { id: 'totp', kind: 'block', at: [5.5, 4.8], tone: 'green', icon: 'clock', label: 'TOTP', sub: '6 digits, 30 s', size: 1.6, height: 0.8 },
      { id: 'operator', kind: 'crowd', at: [1, 8.5], tone: 'slate', count: 3, size: [2, 2], label: 'Operator', sub: 'platform staff' },
      { id: 'opauth', kind: 'block', at: [4.3, 8.5], tone: 'slate', icon: 'lock', label: 'Operator\nsign-in', sub: 'own accounts' },
      { id: 'imp', kind: 'block', at: [7.6, 8.5], tone: 'slate', icon: 'eye', label: 'Impersonation', sub: 'admins, 1 hour' },
      { id: 'pg', kind: 'db', at: [10.9, 8.5], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'access_log' },
      { id: 'apiclient', kind: 'server', at: [3, 12.6], tone: 'slate', icon: 'key', label: 'Customer\nserver', sub: 'API key' },
      { id: 'keyauth', kind: 'block', at: [6.3, 12.6], tone: 'blue', icon: 'key', label: 'API key check', sub: 'SHA-256 lookup' },
      { id: 'scopes', kind: 'block', at: [9.6, 12.6], tone: 'blue', icon: 'list', label: 'Scope table', sub: 'keyRoutes' },
    ],
    wires: [
      { id: 'w-browser-login', from: 'browser', to: 'login', via: [] },
      { id: 'w-login-session', from: 'login', to: 'session', via: [] },
      { id: 'w-session-roles', from: 'session', to: 'roles', via: [] },
      { id: 'w-login-totp', from: 'login', to: 'totp', via: [], dash: true },
      { id: 'w-opauth-totp', from: 'opauth', to: 'totp', via: [], dash: true },
      { id: 'w-operator-opauth', from: 'operator', to: 'opauth', via: [] },
      { id: 'w-opauth-imp', from: 'opauth', to: 'imp', via: [] },
      { id: 'w-imp-pg', from: 'imp', to: 'pg', via: [] },
      { id: 'w-apiclient-keyauth', from: 'apiclient', to: 'keyauth', via: [] },
      { id: 'w-keyauth-scopes', from: 'keyauth', to: 'scopes', via: [] },
    ],
    lanes: [
      { id: 'imphour', from: [7.2, 5.6], to: [10.8, 5.6], label: 'tenant token, 1 hour' },
    ],
  },

  steps: [
    { title: 'Three kinds of caller', short: 'The problem', tag: 'Problem',
      show: ['browser', 'login', 'operator', 'opauth', 'apiclient', 'keyauth', 'pg'],
      focus: ['browser', 'operator', 'apiclient'],
      stats: { who: '?', stored: '?', reach: '?' },
      flows: [
        { path: ['browser', 'login'], kind: 'msg', n: 1 },
        { path: ['apiclient', 'keyauth'], kind: 'msg', n: 1, delay: 0.3 },
        { path: ['operator', 'opauth'], kind: 'msg', n: 1, delay: 0.6 },
      ],
      pills: [
        { at: 'pg', text: 'all 3 secrets end here', icon: 'database', warn: true },
      ],
      changed: [
        { sign: '+', text: 'A marketer signs in to the dashboard' },
        { sign: '+', text: 'A customer’s server calls with an API key' },
        { sign: '+', text: 'Platform staff open the operator console' },
      ],
      body: ['A marketer signs in to the dashboard. A customer’s server calls the API with a key. A member of platform staff opens the operator console. Each proves who it is in a different way and may reach different things.',
        'All three secrets end up in Postgres, so the question is also what an attacker gets if they ever read that database.'] },

    { title: 'Passwords: argon2id', short: 'Passwords', tag: 'How it works',
      show: ['browser', 'login', 'operator', 'opauth', 'apiclient', 'keyauth', 'pg'],
      focus: ['browser', 'login'], hot: ['login'],
      stats: { who: 'dashboard user', stored: 'argon2id hash' },
      flows: [{ path: ['browser', 'login'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'login', text: 'm=64 MiB, t=3, p=4', icon: 'cpu' },
        { at: 'login', text: 'unknown email: DummyHash', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'argon2id: 64 MiB, 3 passes, 4 lanes' },
        { sign: '~', text: 'Parameters travel inside the stored hash' },
        { sign: '+', text: 'Unknown email costs the same work' },
      ],
      body: ['Passwords are hashed with argon2id: 64 MiB of memory, 3 passes, 4 lanes, a 32-byte key and a 16-byte random salt. The stored string carries its own parameters, so they can be raised later without breaking old hashes.',
        'An unknown email is checked against <code>DummyHash</code>, so a missing account costs the same work as a wrong password. Otherwise response time alone would tell an attacker which addresses are registered.'],
      refs: ['internal/domain/auth/credentials.go::HashPassword', 'internal/domain/auth/credentials.go::argonMemoryKiB=64 * 1024', 'internal/domain/auth/credentials.go::argonIterations=3', 'internal/domain/auth/credentials.go::argonThreads=4', 'internal/domain/auth/credentials.go::argonKeyLength=32', 'internal/domain/auth/credentials.go::saltLength=16', 'internal/domain/auth/credentials.go::DummyHash'] },

    { title: 'Sessions: random, stored hashed', short: 'Sessions', tag: 'How it works',
      show: ['browser', 'login', 'session', 'operator', 'opauth', 'apiclient', 'keyauth', 'pg'],
      focus: ['login', 'session'], hot: ['session'],
      stats: { stored: 'SHA-256 of token' },
      flows: [{ path: ['login', 'session'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'session', text: '32 random bytes', icon: 'key' },
        { at: 'session', text: 'only SHA-256 stored', icon: 'lock' },
      ],
      changed: [
        { sign: '+', text: '32 CSPRNG bytes, sent as base64url' },
        { sign: '~', text: 'Only the token’s SHA-256 is stored' },
        { sign: '~', text: 'SHA-256, not argon2: no weak secret' },
      ],
      body: ['A session token is 32 random bytes from the system’s CSPRNG, sent to the client as base64url. Only its SHA-256 is stored, so a database dump yields nothing an attacker can present as a session.',
        'SHA-256 rather than argon2 is deliberate: the token already carries 256 bits of entropy, there is no weak secret to stretch, and the check runs on every request.'],
      refs: ['internal/domain/auth/credentials.go::NewToken', 'internal/domain/auth/credentials.go::HashToken', 'internal/domain/auth/credentials.go::tokenBytes=32'] },

    { title: 'A second factor', short: 'TOTP', tag: 'How it works',
      show: ['browser', 'login', 'session', 'totp', 'operator', 'opauth', 'apiclient', 'keyauth', 'pg'],
      focus: ['login', 'totp', 'opauth'], hot: ['totp'],
      stats: { who: 'user or operator', stored: 'secret as-is' },
      flows: [
        { path: ['login', 'totp'], kind: 'ok', n: 1 },
        { path: ['opauth', 'totp'], kind: 'ok', n: 1, delay: 0.5 },
      ],
      pills: [
        { at: 'totp', text: '6 digits, 30 s, ±1 step', icon: 'clock' },
        { at: 'opauth', text: 'operator TOTP optional', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'TOTP: issuer Relay, 30 s, 6 digits' },
        { sign: '~', text: 'Recovery codes hashed; TOTP secret as-is' },
        { sign: '~', text: 'Operators: no factor required today' },
      ],
      body: ['Two-factor sign-in uses TOTP codes from an authenticator app: issuer “Relay”, a 30-second period, one step of clock skew allowed and six digits. Recovery codes are shown once and stored hashed. The TOTP secret itself is stored as-is, because the server must read it to check each code.',
        'Operators can enrol TOTP too, but today nothing requires it: an operator with no factor enrolled gets a session straight from the password. Both sign-ins sit behind Redis login limits, covered in the next lesson.'],
      refs: ['internal/domain/auth/totp.go::VerifyTOTP', 'internal/domain/auth/totp.go::NewRecoveryCodes', 'internal/api/operator_mfa.go'] },

    { title: 'Roles inside a tenant', short: 'Roles', tag: 'Key idea',
      show: ['browser', 'login', 'session', 'roles', 'totp', 'operator', 'opauth', 'apiclient', 'keyauth', 'pg'],
      focus: ['session', 'roles'], hot: ['roles'],
      stats: { reach: 'by role' },
      flows: [{ path: ['session', 'roles'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'roles', text: 'viewer: reads only', icon: 'eye' },
        { at: 'session', text: 'own password: 403', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'owner, admin, member or viewer per tenant' },
        { sign: '~', text: 'One middleware refuses viewer writes' },
        { sign: '~', text: 'Its exception names POST, route is PATCH' },
      ],
      body: ['Each user has a role in each tenant: <code>owner</code>, <code>admin</code>, <code>member</code> or <code>viewer</code>. Owners and admins manage settings; a viewer can read everything and change almost nothing.',
        'One middleware refuses every write from a viewer by HTTP method. Reads are allowed by default and writes refused by default, so a new route is safe without anyone remembering to guard it. Its short list of exceptions names <code>POST /v1/auth/password</code>, but that route is a <code>PATCH</code>, so today a viewer gets 403 changing its own password.'],
      idea: 'The failure to guard against is the handler that forgot, so the rule lives in one place.',
      refs: ['internal/api/viewer_guard.go::Server.readOnlyViewers', 'internal/api/viewer_guard.go::viewerMayWrite', 'internal/api/identity.go::canManageSettings'] },

    { title: 'API keys', short: 'API keys', tag: 'How it works',
      show: ['browser', 'login', 'session', 'roles', 'totp', 'operator', 'opauth', 'apiclient', 'keyauth', 'pg'],
      focus: ['apiclient', 'keyauth'], hot: ['keyauth'],
      stats: { who: 'customer server', stored: 'SHA-256 of key' },
      flows: [{ path: ['apiclient', 'keyauth'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'keyauth', text: 'sk_live_… / sk_test_…', icon: 'key' },
        { at: [5.1, 15.33, 0], text: 'test key on live: billed', icon: 'coin', warn: true },
      ],
      changed: [
        { sign: '+', text: 'sk_live_ or sk_test_ + 32 random bytes' },
        { sign: '~', text: '14-character prefix shown, SHA-256 stored' },
        { sign: '~', text: 'Lookup through the HotCache' },
      ],
      body: ['A key is <code>sk_live_</code> or <code>sk_test_</code> followed by 32 random bytes in base64url. The first 14 characters are kept as a visible prefix, long enough to tell keys apart and far too short to help a guesser. Only the SHA-256 is stored.',
        'A test key’s sends are simulated on a channel still in sandbox mode. On a channel the tenant has made live, a test key sends for real and is billed; only its rate limit, 20 a second, differs. The lookup goes through the HotCache, so a key costs no Postgres read on most requests.'],
      refs: ['internal/store/developer.go::generateSecret', 'internal/api/channels.go::Server.channelDisposition', 'internal/store/hotcache.go::CachedAPIKey'] },

    { title: 'Scopes are one table', short: 'Scopes', tag: 'Key idea',
      show: ['browser', 'login', 'session', 'roles', 'totp', 'operator', 'opauth', 'apiclient', 'keyauth', 'scopes', 'pg'],
      focus: ['apiclient', 'keyauth', 'scopes'], hot: ['scopes'],
      stats: { reach: 'listed routes only' },
      flows: [{ path: ['apiclient', 'keyauth', 'scopes'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'scopes', text: 'route not listed: no key', icon: 'lock' },
        { at: 'keyauth', text: 'no scope: 403', icon: 'x', warn: true },
        { at: 'apiclient', text: 'IP allowlist per env', icon: 'globe', small: true },
      ],
      changed: [
        { sign: '+', text: 'keyRoutes maps each route to a scope' },
        { sign: '~', text: 'Team, billing, settings: session only' },
        { sign: '~', text: 'POST /v1/messages: scope in the handler' },
      ],
      body: ['<code>keyRoutes</code> maps each route a key may call to the scope it needs, such as <code>read:messages</code> or <code>webhooks:manage</code>. A route not in the table does not accept a key at all: team, billing and settings stay session-only. A real key without the scope gets 403.',
        '<code>POST /v1/messages</code> is checked in the handler, as <code>send:sms</code> or <code>send:rcs</code> from the sender’s channel. Each environment may also restrict keys to listed networks; an empty list means anywhere.'],
      refs: ['internal/api/key_scopes.go::keyRoutes', 'internal/api/messages.go::sendScopeFor', 'internal/api/operator_allowlist.go::Server.keyNetworkAllowed'] },

    { title: 'Operators and impersonation', short: 'Impersonation', tag: 'How it works',
      show: ['browser', 'login', 'session', 'roles', 'operator', 'opauth', 'imp', 'pg', 'apiclient', 'keyauth', 'scopes', 'imphour'],
      focus: ['operator', 'opauth', 'imp', 'pg', 'imphour'], hot: ['imp'],
      stats: { who: 'operator admin', reach: 'one tenant, 1 hour' },
      flows: [
        { path: ['operator', 'opauth', 'imp'], kind: 'msg', n: 2 },
        { path: ['imp', 'pg'], kind: 'ok', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: [5.58, 5.66, 0], text: 'owner writes, 1 hour', icon: 'clock' },
        { at: 'pg', text: 'every request logged', icon: 'list' },
        { at: [4.68, 4.9, 0], text: 'allowlist not applied', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'An admin signs in as a tenant’s owner' },
        { sign: '~', text: 'Can send campaigns and spend the wallet' },
        { sign: '+', text: 'Start, stop, each request → access_log' },
      ],
      body: ['Operators are separate accounts in <code>operator_users</code>, with role <code>operator</code> or <code>admin</code>. An admin can sign in as a tenant’s owner for up to one hour. The token is a tenant token with owner-level writes, except a short refused list: it can send campaigns and spend the wallet, and <code>OPERATOR_IP_ALLOWLIST</code> does not restrict it.',
        'The contract asked for no audit record; the platform owner asked for one. Every start, stop and request made with that token is written to <code>access_log</code>, on a best-effort basis.'],
      refs: ['internal/api/impersonation.go::Server.startImpersonation', 'internal/api/impersonation.go::impersonationLifetime=time.Hour', 'internal/api/impersonation.go::impersonationRefused', 'internal/api/operator.go::Server.requireOperatorAdmin', 'internal/store/access_log.go::RecordAccess'] },

    { title: 'A leaked database dump', short: 'Leaked dump', tag: 'Case',
      show: ['browser', 'login', 'session', 'roles', 'totp', 'operator', 'opauth', 'imp', 'pg', 'apiclient', 'keyauth', 'scopes', 'imphour'],
      focus: ['login', 'session', 'totp', 'keyauth', 'pg'], hot: ['pg'],
      stats: { stored: { v: 'mostly hashes', tone: 'bad' } },
      flows: [{ path: ['pg', 'imp'], kind: 'fail', n: 2 }],
      pills: [
        { at: 'pg', text: 'dump stolen', icon: 'alert', warn: true },
        { at: 'totp', text: 'TOTP secret as-is', icon: 'alert', warn: true },
        { at: 'keyauth', text: 'hash can’t be presented', icon: 'lock' },
      ],
      changed: [
        { sign: '~', text: 'Passwords: argon2id, 64 MiB per guess' },
        { sign: '~', text: 'Tokens, keys, codes hashed; creds sealed' },
        { sign: '+', text: 'TOTP secrets, unsubscribe tokens: as-is' },
      ],
      body: ['Suppose a backup leaks. Passwords are argon2id hashes, expensive to guess at 64 MiB each. Session tokens, API keys and recovery codes are hashed: none of them can be presented to the API.',
        'Carrier passwords and webhook secrets, which Relay must present in plain text, are sealed with AES-256-GCM under a key that lives outside the database.',
        'Today two kinds of secret sit in the dump as-is: TOTP secrets (<code>users.mfa_secret</code>, <code>operator_users.mfa_secret</code>), which would let a thief who also has a password pass the second factor, and email unsubscribe tokens.'],
      refs: ['internal/platform/secrets/secrets.go::Box', 'db/migrations/00003_identity.sql::mfa_secret', 'db/migrations/00036_operator_mfa.sql::mfa_secret', 'db/migrations/00085_email_on_ses.sql::email_unsubscribe_tokens'] },

    { title: 'What to remember', short: 'Summary', tag: 'Insight',
      show: ['browser', 'login', 'session', 'roles', 'totp', 'operator', 'opauth', 'imp', 'pg', 'apiclient', 'keyauth', 'scopes', 'imphour'],
      focus: ['browser', 'login', 'session', 'roles', 'totp', 'operator', 'opauth', 'imp', 'pg', 'apiclient', 'keyauth', 'scopes'],
      stats: { who: 'user, server, operator', stored: 'hashed or sealed', reach: 'role or scope' },
      flows: [
        { path: ['browser', 'login', 'session', 'roles'], kind: 'msg', n: 1 },
        { path: ['apiclient', 'keyauth', 'scopes'], kind: 'msg', n: 1, delay: 0.4 },
        { path: ['operator', 'opauth', 'imp', 'pg'], kind: 'msg', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'roles', text: 'roles limit people', icon: 'users' },
        { at: 'scopes', text: 'scopes limit keys', icon: 'key' },
        { at: 'pg', text: 'logged per request', icon: 'list' },
      ],
      changed: [
        { sign: '~', text: 'Hashed: passwords, tokens, keys, codes' },
        { sign: '~', text: 'Sealed: credentials Relay must present' },
        { sign: '+', text: 'As-is: TOTP secrets, unsubscribe tokens' },
      ],
      body: ['Passwords, session tokens, API keys and recovery codes are hashed; credentials Relay must present are sealed. TOTP secrets and unsubscribe tokens are stored as-is.',
        'Roles limit people, scopes limit keys, and test keys are real on live channels. Operators are separate accounts, MFA for them is optional, and impersonation is logged request by request.'] },
  ],
});

/* ------------------------------------------------------------ Attackers
   Traffic enters bottom-left and climbs to the API; what the API guards fans out above it.
   A lattice 4 tiles apart, so every wire runs straight along one floor axis.

     callers   attacker [-1,9] → nginx [3,9] ← customer [3,13]
     ingress   nginx → guard [7,9] → redis [11,9] · lane "ban ladder" in front of them, at gy 11.8
     API       guard ↑ api [7,5] → loginlim [11,5] ↓ redis   (a square: guard, api, loginlim, redis)
     guarded   api ← box [3,5] · api ↑ outbound [7,1] · api → media [11,1], bending at gy 2.7 */
RELAY.lesson({
  id: 'keeping-attackers-out', chapter: 'trust', order: 2, title: 'Keeping attackers out', minutes: 8, level: 'Intermediate',
  summary: 'The layers between the internet and Relay’s data: nginx brakes, the abuse guard, login limits, a hidden console and sealed secrets.',
  learn: [
    { text: 'Which limits nginx applies, and to whom', at: 1 },
    { text: 'How the ban ladder escalates', at: 3 },
    { text: 'Why the operator console answers 404', at: 5 },
    { text: 'How stored credentials and outbound calls are protected', at: 6 },
  ],
  stats: [
    { id: 'layer', label: 'Layer', icon: 'layers' },
    { id: 'answer', label: 'Answer', icon: 'inbox' },
    { id: 'ban', label: 'Ban', icon: 'ban' },
  ],

  scene: {
    label: 'Defence layers',
    nodes: [
      { id: 'attacker', kind: 'crowd', at: [-1, 9], tone: 'rose', count: 4, size: [2, 2], label: 'Attacker', sub: 'scanner or guesser' },
      { id: 'customer', kind: 'server', at: [3, 13], tone: 'mint', icon: 'key', label: 'Customer\nserver', sub: 'API key' },
      { id: 'nginx', kind: 'block', at: [3, 9], tone: 'sand', icon: 'shield', label: 'nginx', sub: 'rate zones, 403s' },
      { id: 'guard', kind: 'block', at: [7, 9], tone: 'blue', icon: 'ban', label: 'Abuse guard', sub: 'ban ladder' },
      { id: 'redis', kind: 'db', at: [11, 9], tone: 'rose', icon: 'gauge', label: 'Redis', sub: 'counters, bans' },
      { id: 'api', kind: 'block', at: [7, 5], tone: 'blue', icon: 'cpu', label: 'Relay API', sub: 'operator allowlist' },
      { id: 'loginlim', kind: 'block', at: [11, 5], tone: 'blue', icon: 'lock', label: 'Login limits', sub: 'lock, then double' },
      { id: 'box', kind: 'block', at: [3, 5], tone: 'green', icon: 'lock', label: 'secrets.Box', sub: 'AES-256-GCM', size: 1.6 },
      { id: 'outbound', kind: 'block', at: [7, 1], tone: 'mint', icon: 'globe', label: 'Webhook\nclient', sub: 'public IPs only', size: 1.6 },
      { id: 'media', kind: 'disk', at: [11, 1], tone: 'sand', icon: 'link', label: 'Media URLs', sub: 'HMAC-signed' },
    ],
    wires: [
      { id: 'w-attacker-nginx', from: 'attacker', to: 'nginx', via: [] },
      { id: 'w-customer-nginx', from: 'customer', to: 'nginx', via: [] },
      { id: 'w-nginx-guard', from: 'nginx', to: 'guard', via: [] },
      { id: 'w-guard-redis', from: 'guard', to: 'redis', via: [] },
      { id: 'w-guard-api', from: 'guard', to: 'api', via: [] },
      { id: 'w-api-loginlim', from: 'api', to: 'loginlim', via: [] },
      { id: 'w-loginlim-redis', from: 'loginlim', to: 'redis', via: [] },
      { id: 'w-api-box', from: 'api', to: 'box', via: [] },
      { id: 'w-api-outbound', from: 'api', to: 'outbound', via: [] },
      { id: 'w-api-media', from: 'api', to: 'media', via: [[7, 2.7], [11, 2.7]] },
    ],
    lanes: [
      { id: 'ladder', from: [5.8, 11.8], to: [13, 11.8], label: 'ban: 15 m, 1 h, 4 h, 24 h' },
    ],
  },

  steps: [
    { title: 'The API is on the internet', short: 'The problem', tag: 'Problem',
      show: ['attacker', 'customer', 'nginx', 'api'],
      focus: ['attacker', 'customer'],
      stats: { layer: '–', answer: '–', ban: 'none' },
      flows: [
        { path: ['attacker', 'nginx'], kind: 'fail', n: 4 },
        { path: ['customer', 'nginx'], kind: 'msg', n: 2 },
      ],
      pills: [
        { at: 'attacker', text: 'scans, guesses, floods', icon: 'alert', warn: true },
        { at: 'customer', text: 'sends crores of messages', icon: 'send' },
      ],
      changed: [
        { sign: '+', text: 'Anyone can reach https://…/v1/' },
        { sign: '+', text: 'Scanners, guessers, floods, SSRF' },
        { sign: '~', text: 'Layered: no single check must be perfect' },
      ],
      body: ['Anyone can reach <code>https://…/v1/</code>. Scanners look for admin consoles, scripts guess passwords, floods try to exhaust the server, and a webhook URL could be aimed at the server’s own network.',
        'The defence is layered so that no single check has to be perfect, and so that real customers sending crores of messages are never throttled by mistake.'] },

    { title: 'nginx: outer brakes', short: 'nginx', tag: 'How it works',
      show: ['attacker', 'customer', 'nginx', 'api'],
      focus: ['attacker', 'customer', 'nginx'], hot: ['nginx'],
      stats: { layer: 'nginx', answer: '429' },
      flows: [
        { path: ['attacker', 'nginx'], kind: 'fail', n: 3 },
        { path: ['customer', 'nginx'], kind: 'msg', n: 3 },
      ],
      pills: [
        { at: 'nginx', text: '/v1/dev/, /metrics → 403', icon: 'ban', warn: true },
        { at: 'attacker', text: 'auth: 10/s, burst 20', icon: 'gauge' },
        { at: 'customer', text: 'Bearer sk_: no limit key', icon: 'key' },
      ],
      changed: [
        { sign: '+', text: 'relay_auth: 10/s, burst 20 per address' },
        { sign: '+', text: 'Others: 30/s, burst 60, 100 connections' },
        { sign: '~', text: 'Bearer sk_ requests: empty limit key' },
      ],
      body: ['Sign-in, sign-up, password reset and MFA routes share the <code>relay_auth</code> zone: 10 requests a second per address, burst 20. Everything else gets 30 a second, burst 60, and 100 open connections per address. Over the limit is 429.',
        'A request carrying <code>Bearer sk_live_</code> or <code>sk_test_</code> gets an empty limit key, so nginx does not throttle it: a customer’s few servers sending crores a day would otherwise be throttled by us. This file is installed on the server by hand; the deploy workflow never applies it.'],
      refs: ['deploy/nginx/relay-api.conf::relay_auth', 'deploy/nginx/relay-api.conf::relay_api_by_key', 'deploy/nginx/relay-api.conf::relay_api_limit_key'] },

    { title: 'The abuse guard', short: 'Abuse guard', tag: 'How it works',
      show: ['attacker', 'customer', 'nginx', 'guard', 'redis', 'api'],
      focus: ['nginx', 'guard', 'redis', 'api'], hot: ['guard'],
      stats: { layer: 'abuse guard' },
      flows: [
        { path: ['nginx', 'guard', 'api'], kind: 'msg', n: 3 },
        { path: ['guard', 'redis'], kind: 'ok', n: 2, delay: 0.4 },
      ],
      pills: [
        { at: 'guard', text: '1,200 / IP / min', icon: 'gauge' },
        { at: 'redis', text: 'counts each minute', icon: 'clock' },
        { at: 'api', text: 'carrier webhooks exempt', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: 'Per-minute counts in Redis' },
        { sign: '~', text: 'Address over its limit: banned' },
        { sign: '~', text: 'Credential over its limit: refused only' },
      ],
      body: ['Inside the API, a middleware counts each minute in Redis: 1,200 requests per address, 6,000 per session token and 3,000,000 per API key by default. An address over its limit is banned; a credential over its limit is refused but never banned.',
        'Requests that carry a valid API key do not count against their address. <code>/healthz</code> and carrier webhooks are exempt: a burst of receipts is the system working.'],
      refs: ['internal/api/abuse_guard.go::AbuseLimits', 'internal/api/abuse_guard.go::Server.abuseGuard', 'internal/platform/config/config.go::Load'] },

    { title: 'Bans climb a ladder', short: 'Ban ladder', tag: 'Key idea',
      show: ['attacker', 'customer', 'nginx', 'guard', 'redis', 'ladder'],
      focus: ['customer', 'guard', 'redis', 'ladder'], hot: ['guard'],
      stats: { ban: '15 m → 1 h → 4 h → 24 h' },
      flows: [{ path: ['guard', 'redis'], kind: 'fail', n: 3 }],
      pills: [
        { at: 'redis', text: 'strikes kept 24 h', icon: 'clock' },
        { at: 'guard', text: 'keys are never banned', icon: 'key' },
        { at: [4.58, 11.06, 0], text: 'shared IP banned: 429', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Bans: 15 min, 1 h, 4 h, then 24 h' },
        { sign: '~', text: 'Address ban is checked before the key' },
        { sign: '+', text: 'operator-admin bans and unban' },
      ],
      body: ['Each ban within a day lasts longer than the one before: 15 minutes, then an hour, 4 hours, and 24 hours. Strikes are remembered for 24 hours from the last ban.',
        'Keys are refused, never banned, because a key is one customer. But the address ban is checked before the key, so a customer server that shares an address with banned traffic, or itself sent too many unauthenticated requests, gets 429 on its key traffic too. Staff can list and lift bans with <code>operator-admin bans</code> and <code>unban</code>.'],
      refs: ['internal/api/abuse_guard.go::banLadder=[]time.Duration{15 * time.Minute, time.Hour, 4 * time.Hour, 24 * time.Hour}', 'internal/api/abuse_guard.go::strikeMemory=24 * time.Hour', 'internal/api/abuse_guard.go::Unban'] },

    { title: 'Login limits', short: 'Login limits', tag: 'How it works',
      show: ['attacker', 'customer', 'nginx', 'guard', 'redis', 'api', 'loginlim', 'ladder'],
      focus: ['api', 'loginlim', 'redis'], hot: ['loginlim'],
      stats: { layer: 'login limits', answer: '401 too_many_attempts' },
      flows: [{ path: ['api', 'loginlim', 'redis'], kind: 'fail', n: 3 }],
      pills: [
        { at: 'loginlim', text: '3 wrong → 30 s lock', icon: 'lock' },
        { at: 'redis', text: 'doubles to 1 h (ops 4 h)', icon: 'clock' },
        { at: 'api', text: 'per IP: 20 in 15 min', icon: 'gauge' },
      ],
      changed: [
        { sign: '+', text: '3 wrong passwords: email locked 30 s' },
        { sign: '~', text: 'Each further lock that day doubles' },
        { sign: '+', text: 'Per-IP cap: 20 (tenants), 10 (operators)' },
      ],
      body: ['Three wrong passwords lock that account’s email for 30 seconds, then it gets three fresh tries. Each further lock within a day doubles, up to an hour for tenants and 4 hours for operators, whose account sees every customer.',
        'Failures from one IP across any accounts are capped too: 20 in 15 minutes for tenants, 10 for operators. A correct sign-in clears only the account’s failure count; the per-IP count and the day’s lock-doubling count remain.'],
      refs: ['internal/api/login_limit.go::DefaultLoginLimits', 'internal/api/login_limit.go::Server.loginFailed'] },

    { title: 'The console hides itself', short: 'Hidden console', tag: 'How it works',
      show: ['attacker', 'customer', 'nginx', 'guard', 'redis', 'api', 'loginlim', 'ladder'],
      focus: ['attacker', 'nginx', 'guard', 'api'], hot: ['api'],
      stats: { layer: 'operator allowlist', answer: '404' },
      flows: [{ path: ['attacker', 'nginx', 'guard', 'api'], kind: 'fail', n: 2 }],
      pills: [
        { at: 'api', text: '/v1/operator → 404', icon: 'eye' },
        { at: 'api', text: 'empty list: everyone', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Off the allowlist: 404, not 403' },
        { sign: '~', text: 'A malformed list stops the process' },
        { sign: '~', text: 'Empty list (the example) permits all' },
      ],
      body: ['With <code>OPERATOR_IP_ALLOWLIST</code> set, any <code>/v1/operator</code> request from elsewhere is answered 404, not 403. A 403 would confirm an operator console exists at this address, which is exactly the fact worth withholding from a scan. A malformed list stops the process at boot.',
        'An empty list permits everyone, and the example env file leaves it empty. Then the console is reachable from the internet behind a password, plus TOTP only for operators who enrolled it.'],
      refs: ['internal/api/operator_allowlist.go::Server.restrictOperatorNetwork', 'internal/api/operator_allowlist.go::ParseIPAllowlist'] },

    { title: 'Secrets Relay must present', short: 'Sealed secrets', tag: 'How it works',
      show: ['attacker', 'customer', 'nginx', 'guard', 'redis', 'api', 'loginlim', 'box', 'ladder'],
      focus: ['api', 'box'], hot: ['box'],
      flows: [{ path: ['api', 'box'], kind: 'ok', n: 3 }],
      pills: [
        { at: 'box', text: 'key outside the DB', icon: 'key' },
        { at: 'api', text: 'edited ciphertext fails', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'AES-256-GCM, random nonce per value' },
        { sign: '+', text: 'RCS, webhook and S3 secrets sealed too' },
        { sign: '~', text: 'A bad key stops the process at boot' },
      ],
      body: ['An SMPP bind password must be sent to the operator in plain text, so a hash is useless. <code>secrets.Box</code> seals it with AES-256-GCM and a random nonce per value, under <code>CONNECTION_ENCRYPTION_KEY</code>, which lives outside the database. RCS credentials, webhook signing secrets and S3 export secrets are sealed the same way.',
        'GCM authenticates: a ciphertext edited in the database fails to open. A bad key stops the process at boot.'],
      refs: ['internal/platform/secrets/secrets.go::NewBox', 'internal/platform/secrets/secrets.go::Box.Encrypt'] },

    { title: 'Media and outbound calls', short: 'Outbound', tag: 'How it works',
      show: ['attacker', 'customer', 'nginx', 'guard', 'redis', 'api', 'loginlim', 'box', 'outbound', 'media', 'ladder'],
      focus: ['api', 'outbound', 'media'], hot: ['outbound'],
      flows: [
        { path: ['api', 'outbound'], kind: 'msg', n: 2 },
        { path: ['api', 'media'], kind: 'ok', n: 2, delay: 0.4 },
      ],
      pills: [
        { at: 'outbound', text: 'no 10.x, no 169.254.x', icon: 'ban', warn: true },
        { at: [4.5, 2.5, 0], text: '/brand/{uuid}.png public', icon: 'eye' },
        { at: 'api', text: 'uploads ≤ 12 MiB', icon: 'inbox', small: true },
      ],
      changed: [
        { sign: '+', text: 'Address checked after DNS, before connect' },
        { sign: '~', text: 'No proxy, no redirect, 10 s at most' },
        { sign: '+', text: 'Signed, expiring media URLs' },
      ],
      body: ['Webhook URLs are customer input. The client checks the address after DNS resolution, just before connecting, and refuses anything not public, so a name pointing at the metadata service or the private network goes nowhere. It uses no proxy, follows no redirect, and gives up after 10 seconds.',
        'Uploads are capped at 12 MiB. Verification documents are served by HMAC-signed, expiring URLs, because they must not be enumerable. Brand artwork is the exception: its signature is checked without the expiry, and it is also served unsigned and permanently at <code>/brand/{uuid}.png</code>.'],
      refs: ['internal/webhook/webhook.go::RefuseInternal', 'internal/webhook/webhook.go::HTTPClient', 'internal/platform/mediastore/mediastore.go::Store.SignedURL', 'internal/platform/mediastore/mediastore.go::Store.VerifyIgnoringExpiry', 'internal/api/media.go::Server.servePublicArtwork', 'internal/api/media.go::maxUploadBytes=12 * 1024 * 1024'] },

    { title: 'A flood of made-up keys', short: 'Fake keys', tag: 'Case',
      show: ['attacker', 'customer', 'nginx', 'guard', 'redis', 'ladder'],
      focus: ['attacker', 'nginx', 'guard', 'redis', 'ladder'], hot: ['guard'],
      stats: { layer: 'abuse guard', answer: '401, then ban', ban: { v: '15 min', tone: 'bad' } },
      flows: [
        { path: ['attacker', 'nginx', 'guard'], kind: 'fail', n: 4 },
        { path: ['guard', 'redis'], kind: 'fail', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'nginx', text: 'sk_ prefix: not limited', icon: 'key' },
        { at: 'guard', text: '1,200 in a minute → ban', icon: 'ban', warn: true },
      ],
      changed: [
        { sign: '~', text: 'Fake sk_ keys pass nginx' },
        { sign: '+', text: 'Failed keys count against the address' },
        { sign: '+', text: 'Past 1,200 a minute: banned, then climbs' },
      ],
      body: ['An attacker sends thousands of <code>Bearer sk_live_…</code> guesses a minute. nginx lets them through, because the header looks like a key.',
        'Inside, each key that fails to authenticate is counted against the sender’s address exactly as an anonymous request is. Past 1,200 in a minute the address is banned, and the next offence within a day climbs the ladder.'],
      refs: ['internal/api/abuse_guard.go::Server.countRejectedKey'] },

    { title: 'What to remember', short: 'Summary', tag: 'Insight',
      show: ['attacker', 'customer', 'nginx', 'guard', 'redis', 'api', 'loginlim', 'box', 'outbound', 'media', 'ladder'],
      focus: ['attacker', 'customer', 'nginx', 'guard', 'redis', 'api', 'loginlim', 'box', 'outbound', 'media'],
      stats: { layer: 'all of them' },
      flows: [
        { path: ['attacker', 'nginx', 'guard'], kind: 'fail', n: 2 },
        { path: ['customer', 'nginx', 'guard', 'api'], kind: 'msg', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'redis', text: 'bans addresses, not keys', icon: 'ban' },
        { at: 'box', text: 'sealed outside the DB', icon: 'lock' },
        { at: [3.75, 0.25, 0], text: 'private IPs refused', icon: 'globe' },
      ],
      changed: [
        { sign: '~', text: 'nginx brakes, leaves real keys alone' },
        { sign: '~', text: 'Guard bans addresses, never keys' },
        { sign: '+', text: 'Console 404s off a set allowlist' },
      ],
      body: ['nginx brakes per address but leaves real keys alone. The abuse guard counts in Redis and bans addresses, never keys. Login limits slow guessing. The console answers 404 off its allowlist, when one is set.',
        'Secrets Relay must present are sealed with a key outside the database, and every call to a customer-supplied webhook URL refuses private addresses. RCS, mail and S3 clients do not need that check: their hosts are not customer input.'] },
  ],
});

/* ------------------------------------------------------------ Compliance
   The checks run in the gate's real order, clockwise round the floor:

     top row     customer [-1,0.5] → links [3,0.5] → entity [7,0.5] → template [11,0.5]
     right side  template ↓ window [11,4.5] ↓ suppress [11,8.5] ← handset [11,12.5] (STOP)
     bottom row  suppress → dnd [7,8.5] → approved [3,8.5] → wallet [-1,8.5] ↓ carrier [-1,12.5]
     inside      dlt records [7,4.5] ↑ entity · lane "promo 10:00–21:00 IST" just outside the window, at gx 12.9
   Nodes sit 4 tiles apart so no label reaches a neighbour, and the lane stays in front of every block. */
RELAY.lesson({
  id: 'dlt-dnd', chapter: 'trust', order: 3, title: 'DLT, DND and the law', minutes: 9, level: 'Intermediate',
  summary: 'How Indian regulation shapes every SMS: DLT registration, template matching, the promotional window, DND, suppressions and consent.',
  learn: [
    { text: 'What a tenant registers before sending in India', at: 2 },
    { text: 'Why the body must match a registered template exactly', at: 3 },
    { text: 'When promotional SMS may go out', at: 4 },
    { text: 'How suppression, consent and DND each refuse a message', at: 6 },
  ],
  stats: [
    { id: 'check', label: 'Check', icon: 'filter' },
    { id: 'code', label: 'Refusal code', icon: 'x' },
    { id: 'money', label: 'Money held', icon: 'wallet' },
  ],

  scene: {
    label: 'Compliance checks on one SMS',
    nodes: [
      { id: 'customer', kind: 'crowd', at: [-1, 0.5], tone: 'mint', count: 4, size: [2, 2], label: 'Tenant', sub: 'sends to +91' },
      { id: 'links', kind: 'block', at: [3, 0.5], tone: 'blue', icon: 'link', label: 'Shortener\ncheck', sub: 'while planning' },
      { id: 'entity', kind: 'block', at: [7, 0.5], tone: 'blue', icon: 'building', label: 'Entity check', sub: 'PE registered' },
      { id: 'template', kind: 'block', at: [11, 0.5], tone: 'blue', icon: 'message', label: 'Template\nmatch', sub: 'anchored, DLT id' },
      { id: 'window', kind: 'block', at: [11, 4.5], tone: 'blue', icon: 'clock', label: 'Promo window', sub: '10:00–21:00 IST' },
      { id: 'suppress', kind: 'block', at: [11, 8.5], tone: 'blue', icon: 'ban', label: 'Suppressions', sub: 'STOP, opt-outs' },
      { id: 'dnd', kind: 'block', at: [7, 8.5], tone: 'blue', icon: 'shield', label: 'DND check', sub: 'DND_MODE' },
      { id: 'approved', kind: 'block', at: [3, 8.5], tone: 'blue', icon: 'check', label: 'Approved\nlinks', sub: 'url_not_whitelisted' },
      { id: 'wallet', kind: 'block', at: [-1, 8.5], tone: 'violet', icon: 'wallet', label: 'Balance, hold', sub: 'then money moves' },
      { id: 'carrier', kind: 'tower', at: [-1, 12.5], tone: 'orange', icon: 'antenna', label: 'Carrier', sub: 'scrubs on DLT' },
      { id: 'handset', kind: 'phone', at: [11, 12.5], tone: 'slate', icon: 'phone', label: 'Handset', sub: 'replies STOP' },
      { id: 'dlt', kind: 'db', at: [7, 4.5], tone: 'violet', icon: 'database', label: 'DLT records', sub: 'operator-approved' },
    ],
    wires: [
      { id: 'w-customer-links', from: 'customer', to: 'links', via: [] },
      { id: 'w-links-entity', from: 'links', to: 'entity', via: [] },
      { id: 'w-entity-template', from: 'entity', to: 'template', via: [] },
      { id: 'w-template-window', from: 'template', to: 'window', via: [] },
      { id: 'w-window-suppress', from: 'window', to: 'suppress', via: [] },
      { id: 'w-suppress-dnd', from: 'suppress', to: 'dnd', via: [] },
      { id: 'w-dnd-approved', from: 'dnd', to: 'approved', via: [] },
      { id: 'w-approved-wallet', from: 'approved', to: 'wallet', via: [] },
      { id: 'w-wallet-carrier', from: 'wallet', to: 'carrier', via: [] },
      { id: 'w-handset-suppress', from: 'handset', to: 'suppress', via: [] },
      { id: 'w-dlt-entity', from: 'dlt', to: 'entity', via: [], dash: true },
    ],
    lanes: [
      { id: 'promo', from: [12.9, 2.6], to: [12.9, 6.4], label: 'promo 10:00–21:00 IST' },
    ],
  },

  steps: [
    { title: 'Indian SMS is regulated end to end', short: 'The problem', tag: 'Problem',
      show: ['customer', 'links', 'entity', 'template', 'window', 'suppress', 'dnd', 'approved', 'wallet', 'carrier'],
      focus: ['customer', 'carrier'],
      stats: { check: '–', code: '–', money: 'no' },
      flows: [{ path: ['customer', 'links', 'entity', 'template', 'window', 'suppress', 'dnd', 'approved', 'wallet', 'carrier'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'carrier', text: 'drops what doesn’t match', icon: 'x', warn: true },
        { at: 'wallet', text: 'rules first, then money', icon: 'wallet' },
      ],
      changed: [
        { sign: '+', text: 'Registered entity, header and template' },
        { sign: '~', text: 'The operator scrubs every message' },
        { sign: '+', text: 'Relay checks first, before money moves' },
      ],
      body: ['Under TRAI’s DLT rules, every business SMS in India must come from a registered entity, under a registered header, using a registered template. The operator scrubs each message against those registrations and drops anything that does not match.',
        'A message dropped after Relay charged for it is a refund at best and an angry customer at worst. So Relay applies the same rules first, before any money moves.'] },

    { title: 'One regime per country', short: 'Regimes', tag: 'How it works',
      show: ['customer', 'links', 'entity', 'template', 'window', 'suppress', 'dnd', 'approved', 'wallet', 'carrier'],
      focus: ['customer', 'links', 'entity', 'template', 'window'], hot: ['customer'],
      pills: [
        { at: 'customer', text: 'compliance.For(country)', icon: 'globe' },
        { at: [8.81, -2.1, 0], text: 'India, US: full regimes', icon: 'check' },
        { at: 'entity', text: 'UK, UAE: stubs', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '+', text: 'compliance.For(country) per destination' },
        { sign: '~', text: 'UK and UAE are stubs; sign-up refuses' },
        { sign: '+', text: 'A new country is an entry, not a branch' },
      ],
      body: ['<code>compliance.For(country)</code> returns the rules for a destination. India and the United States are full regimes; the United Kingdom and the UAE are stubs that register nothing, and sign-up refuses stub countries.',
        'A regime says which registration objects exist, what a valid header looks like, and whether a send must quote a registered template. Adding a country is an entry in that package, not a branch on the send path.'],
      refs: ['internal/domain/compliance/regime.go::For', 'internal/domain/compliance/regime.go::Regime', 'internal/api/auth.go'] },

    { title: 'What a tenant registers in India', short: 'Registrations', tag: 'How it works',
      show: ['customer', 'links', 'entity', 'template', 'window', 'suppress', 'dnd', 'approved', 'wallet', 'carrier', 'dlt'],
      focus: ['entity', 'template', 'dlt'], hot: ['entity'],
      stats: { check: 'registration' },
      flows: [{ path: ['dlt', 'entity'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'dlt', text: 'entity, tm_mapping', icon: 'database' },
        { at: [8.81, -2.1, 0], text: 'header: 6 letters/digits', icon: 'tag' },
        { at: 'entity', text: 'operator approves each', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'Entity: legal name, PAN, type, email' },
        { sign: '+', text: 'Headers: six characters, typed' },
        { sign: '+', text: 'Templates with DLT template ids' },
      ],
      body: ['The principal entity (<code>pe_rtm_entity</code>): legal name, PAN, entity type and a compliance email. The telemarketer mapping (<code>tm_mapping</code>), self-attested because Relay cannot see the DLT portal. Each header (<code>dlt_header</code>): exactly six letters or digits, typed transactional, promotional or service.',
        'Each template (<code>dlt_template</code>) with its DLT template id, and the call-to-action links. An operator approves each one.'],
      refs: ['internal/domain/compliance/india.go::india.RegistrationObjects', 'internal/domain/compliance/india.go::indiaHeaderPattern=regexp.MustCompile(`^[A-Za-z0-9]{6}$`)', 'internal/store/compliance.go::CachedEntityRegistered'] },

    { title: 'The body must match the template', short: 'Template match', tag: 'Key idea',
      show: ['customer', 'links', 'entity', 'template', 'window', 'suppress', 'dnd', 'approved', 'wallet', 'carrier', 'dlt'],
      focus: ['entity', 'template'], hot: ['template'],
      stats: { check: 'template', code: 'template_body_mismatch' },
      flows: [{ path: ['entity', 'template'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'template', text: '{{var}} ≤ 30 chars', icon: 'code' },
        { at: 'entity', text: 'anchored at both ends', icon: 'filter' },
      ],
      changed: [
        { sign: '+', text: '{{name}} is a wildcard of ≤ 30 characters' },
        { sign: '~', text: 'Fixed parts in order, anchored both ends' },
        { sign: '-', text: 'No substring match' },
      ],
      body: ['Relay takes the registered body, treats each <code>{{name}}</code> as a wildcard of at most 30 characters, and requires the submitted text to carry the fixed parts in order, anchored at both ends.',
        'Anchored is the point: a substring check would pass a message that opens with the template’s first words and then says something else, which the operator will drop. A value over 30 characters is dropped at scrubbing too.'],
      refs: ['internal/domain/messaging/template_binding.go::MatchesTemplate', 'internal/domain/messaging/template_binding.go::dltVariableMax=30'] },

    { title: 'Links and the promotional window', short: 'Links, hours', tag: 'How it works',
      show: ['customer', 'links', 'entity', 'template', 'window', 'suppress', 'dnd', 'approved', 'wallet', 'carrier', 'dlt', 'promo'],
      focus: ['customer', 'links', 'window', 'approved', 'promo'], hot: ['window'],
      stats: { check: 'links, hours', code: 'url_not_whitelisted' },
      flows: [{ path: ['customer', 'links'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'links', text: '8 shorteners refused', icon: 'link' },
        { at: [8.52, 1.98, 0], text: 'IST: fixed +5:30', icon: 'clock' },
        { at: 'approved', text: 'last check before money', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'Known shorteners: content_not_allowed' },
        { sign: '+', text: 'India: every link on the approved list' },
        { sign: '~', text: 'Promotional only 10:00–21:00 IST' },
      ],
      body: ['Since October 2024 DLT wants the full URL, so while a send is planned, links to eight known shortener hosts are refused as <code>content_not_allowed</code>. Other shorteners pass that check. In countries listed in <code>APPROVED_LINK_COUNTRIES</code> (India by default), every link must also be on the tenant’s approved list: the last check before money.',
        'Promotional traffic to India may go only between 10:00 and 21:00 IST. IST is a fixed +5:30 zone, so a server without timezone data cannot silently shift the window. Scheduled campaigns wait for the next opening and the tenant’s quiet hours.'],
      refs: ['internal/sending/service.go::Service.unapprovedLink', 'internal/domain/compliance/india.go::india.ValidateCtaURL', 'internal/domain/compliance/india.go::PromotionalAllowedAt', 'internal/domain/compliance/quiet_hours.go::LaunchAt'] },

    { title: 'Suppression and consent', short: 'Opt-outs', tag: 'How it works',
      show: ['customer', 'links', 'entity', 'template', 'window', 'suppress', 'dnd', 'approved', 'wallet', 'carrier', 'dlt', 'promo', 'handset'],
      focus: ['window', 'suppress', 'handset'], hot: ['suppress'],
      stats: { check: 'suppression', code: 'recipient_suppressed' },
      flows: [
        { path: ['handset', 'suppress'], kind: 'fail', n: 2 },
        { path: ['window', 'suppress'], kind: 'msg', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'handset', text: 'replies STOP', icon: 'message' },
        { at: 'suppress', text: 'refused before balance', icon: 'ban' },
        { at: 'suppress', text: 'API sends: no consent', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '+', text: 'Exact STOP, UNSUBSCRIBE…: suppressed' },
        { sign: '~', text: 'Reply to a shared header: dropped' },
        { sign: '+', text: 'Consent per channel, for campaigns' },
      ],
      body: ['A reply of exactly STOP, UNSUBSCRIBE, CANCEL, END, QUIT or OPTOUT is stored as an inbound message, then the number is suppressed for that tenant. “Please don’t stop the offers” is not an opt-out. A reply to a header two tenants share is dropped. The gate refuses suppressed recipients on every send, before checking the balance.',
        'Consent is per channel and applied when a campaign picks its audience: someone who opted in to RCS and not SMS does not get the SMS fallback. API sends do not check consent.'],
      refs: ['internal/store/support.go::stopKeywords', 'internal/domain/messaging/gate.go::Check', 'internal/sending/legs.go::chooseLeg'] },

    { title: 'DND: the national register', short: 'DND', tag: 'How it works',
      show: ['customer', 'links', 'entity', 'template', 'window', 'suppress', 'dnd', 'approved', 'wallet', 'carrier', 'dlt', 'handset', 'promo'],
      focus: ['suppress', 'dnd', 'wallet'], hot: ['dnd'],
      stats: { check: 'DND', code: 'dnd_check_unavailable' },
      flows: [{ path: ['suppress', 'dnd'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'dnd', text: 'promo SMS to +91 only', icon: 'filter' },
        { at: [4.57, 5.93, 0], text: 'deny: no register yet', icon: 'ban', warn: true },
        { at: 'dnd', text: 'operator: never refuses', icon: 'shield', small: true },
      ],
      changed: [
        { sign: '+', text: 'Only promotional SMS to +91 is checked' },
        { sign: '~', text: 'deny (default) and ncpr refuse' },
        { sign: '~', text: 'operator trusts the operator’s scrub' },
      ],
      body: ['Only promotional SMS to Indian numbers is checked; transactional traffic is never looked up. <code>DND_MODE=deny</code>, the default, has no register, so every Indian promotional SMS is refused until one exists. <code>ncpr</code> has no client yet and behaves the same.',
        '<code>operator</code> trusts the operator’s own scrubbing and never refuses. A cache keeps register answers for 24 hours but never caches errors, and today no mode produces an answer to cache.'],
      idea: 'Without a register Relay refuses promotional traffic rather than send it unchecked.',
      refs: ['internal/sending/dnd.go::Service.dndStatus', 'internal/sending/dnd.go::NoDNDRegister', 'internal/sending/dnd.go::dndCacheFor=24 * time.Hour', 'internal/sending/dnd.go::OperatorScrubs', 'cmd/control-api/main.go::dndRegister'] },

    { title: 'A promotional SMS at 9:30 pm', short: 'Late promo', tag: 'Case',
      show: ['customer', 'links', 'entity', 'template', 'window', 'suppress', 'dnd', 'approved', 'wallet', 'carrier', 'dlt', 'handset', 'promo'],
      focus: ['customer', 'links', 'entity', 'template', 'window', 'wallet'], hot: ['window'],
      stats: { check: 'promo window', code: { v: 'outside window', tone: 'bad' }, money: 'no' },
      flows: [{ path: ['customer', 'links', 'entity', 'template', 'window'], kind: 'fail', n: 1, once: true }],
      pills: [
        { at: 'window', text: '21:30 IST', icon: 'clock', warn: true },
        { at: 'wallet', text: 'never reached', icon: 'wallet' },
      ],
      changed: [
        { sign: '~', text: 'Entity, sender and template pass' },
        { sign: '+', text: 'The promotional window refuses it' },
        { sign: '-', text: 'No money held, not even briefly' },
      ],
      body: ['A tenant sends a promotional SMS to a +91 number at 21:30 IST. The entity, sender and template all pass; the promotional window refuses it. No money is held, because a refused promotional message must never hold funds, even briefly.',
        'The order is deliberate: compliance before money. Saying “insufficient balance” when the real problem is an unapproved sender sends the customer to fix the wrong thing.'],
      refs: ['internal/domain/messaging/gate.go::Check', 'internal/domain/compliance/india.go::NextPromotionalOpening'] },

    { title: 'What to remember', short: 'Summary', tag: 'Insight',
      show: ['customer', 'links', 'entity', 'template', 'window', 'suppress', 'dnd', 'approved', 'wallet', 'carrier', 'dlt', 'handset', 'promo'],
      focus: ['customer', 'links', 'entity', 'template', 'window', 'suppress', 'dnd', 'approved', 'wallet', 'carrier', 'dlt', 'handset'],
      stats: { check: 'all, in order', code: '–', money: 'only after' },
      flows: [{ path: ['customer', 'links', 'entity', 'template', 'window', 'suppress', 'dnd', 'approved', 'wallet', 'carrier'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'links', text: 'refused while planning', icon: 'link' },
        { at: 'wallet', text: 'money only after', icon: 'wallet' },
        { at: 'dnd', text: 'can’t check: refuse', icon: 'ban' },
      ],
      changed: [
        { sign: '~', text: 'The operator’s rules, run first' },
        { sign: '~', text: 'Balance, frequency cap, hold come last' },
        { sign: '+', text: 'Cannot check: refuse, never guess' },
      ],
      body: ['Relay runs the operator’s rules before the operator does. Shortener links are refused while planning. Then the gate checks tenant, channel and onboarding, entity, sender and template, the promotional window, suppressions, DND and approved links, and only then the balance, the frequency cap and the hold.',
        'When it cannot check something, such as DND with no register, it refuses instead of guessing in the sender’s favour.'] },
  ],
});

/* ------------------------------------------------------------ Webhooks + SSE
   Three bands, each running down-right along gx, nodes 4 tiles apart:

     webhooks  settler [-1,2.5] → emit [3,2.5] → pool [7,2.5] → endpoint [11,2.5]
               lane "in-memory queue" behind emit and pool, at gy -0.2
               emit ↓ retries [7,6.5] (parked, bending at gx 4.6) · pool ↓ retries → endpoint · lane "retry 1 m, 5 m, 30 m" at gy 8.4
     email     alerts [-1,6.5] → mailer [3,6.5]   (the free corner left of retries)
     live      campaigns [-1,11.3] → redis [3,11.3] → sse [7,11.3] → browser [11,11.3] */
RELAY.lesson({
  id: 'webhooks-live', chapter: 'trust', order: 4, title: 'Webhooks and live updates', minutes: 7, level: 'Intermediate',
  summary: 'How a settled message reaches a customer’s server as a signed webhook, and a campaign’s progress reaches the dashboard live.',
  learn: [
    { text: 'Which events fire and who delivers them', at: 1 },
    { text: 'How to verify a webhook signature', at: 3 },
    { text: 'Which retries survive a restart', at: 4 },
    { text: 'How SSE keeps the dashboard current', at: 5 },
  ],
  stats: [
    { id: 'event', label: 'Event', icon: 'bolt' },
    { id: 'queue', label: 'Worker queue', icon: 'layers' },
    { id: 'retry', label: 'Retry', icon: 'refresh' },
  ],

  scene: {
    label: 'Webhooks, live updates and email',
    nodes: [
      { id: 'settler', kind: 'block', at: [-1, 2.5], tone: 'mint', icon: 'receipt', label: 'Settler', sub: 'message settled' },
      { id: 'emit', kind: 'block', at: [3, 2.5], tone: 'blue', icon: 'bolt', label: 'MessageSettled', sub: 'delivered or failed' },
      { id: 'pool', kind: 'block', at: [7, 2.5], tone: 'blue', icon: 'cpu', label: 'Webhook\nworkers', sub: '32, queue 20,000' },
      { id: 'endpoint', kind: 'server', at: [11, 2.5], tone: 'mint', icon: 'lock', label: 'Customer\nserver', sub: 'verifies HMAC' },
      { id: 'retries', kind: 'db', at: [7, 6.5], tone: 'violet', icon: 'refresh', label: 'webhook_\nretries', sub: '1 m, 5 m, 30 m' },
      { id: 'campaigns', kind: 'block', at: [-1, 11.3], tone: 'mint', icon: 'send', label: 'Campaign\nrunner', sub: 'progress, status' },
      { id: 'redis', kind: 'db', at: [3, 11.3], tone: 'rose', icon: 'antenna', label: 'Redis', sub: 'pub/sub' },
      { id: 'sse', kind: 'block', at: [7, 11.3], tone: 'blue', icon: 'bolt', label: 'Live updates', sub: '25 s heartbeat' },
      { id: 'browser', kind: 'crowd', at: [11, 11.3], tone: 'mint', count: 4, size: [2, 2], label: 'Dashboard', sub: 'browser' },
      { id: 'alerts', kind: 'block', at: [-1, 6.5], tone: 'blue', icon: 'alert', label: 'Alerts,\nreports', sub: 'every 5 min' },
      { id: 'mailer', kind: 'block', at: [3, 6.5], tone: 'orange', icon: 'mail', label: 'Resend', sub: 'email out' },
    ],
    wires: [
      { id: 'w-settler-emit', from: 'settler', to: 'emit', via: [] },
      { id: 'w-emit-pool', from: 'emit', to: 'pool', via: [] },
      { id: 'w-pool-endpoint', from: 'pool', to: 'endpoint', via: [] },
      { id: 'w-pool-retries', from: 'pool', to: 'retries', via: [] },
      { id: 'w-emit-retries', from: 'emit', to: 'retries', via: [[4.6, 2.5], [4.6, 6.5]], dash: true },
      { id: 'w-retries-endpoint', from: 'retries', to: 'endpoint', via: [[11, 6.5]] },
      { id: 'w-campaigns-redis', from: 'campaigns', to: 'redis', via: [] },
      { id: 'w-redis-sse', from: 'redis', to: 'sse', via: [] },
      { id: 'w-sse-browser', from: 'sse', to: 'browser', via: [] },
      { id: 'w-alerts-mailer', from: 'alerts', to: 'mailer', via: [] },
    ],
    lanes: [
      { id: 'queue', from: [2.5, -0.2], to: [8, -0.2], label: 'in-memory queue, 20,000' },
      { id: 'retrylane', from: [5.5, 8.4], to: [12, 8.4], label: 'retry: 1 m, 5 m, 30 m' },
    ],
  },

  steps: [
    { title: 'Customers want to know, without polling', short: 'The problem', tag: 'Problem',
      show: ['settler', 'endpoint', 'browser'],
      focus: ['endpoint', 'browser'],
      stats: { event: '–', queue: '–', retry: '–' },
      pills: [
        { at: 'endpoint', text: 'delivered or failed?', icon: 'inbox' },
        { at: 'browser', text: 'counters that move', icon: 'chart' },
      ],
      changed: [
        { sign: '+', text: 'A server wants to hear at once' },
        { sign: '+', text: 'A marketer wants live counters' },
        { sign: '~', text: 'Push, not polling: webhooks and SSE' },
      ],
      body: ['A customer’s server wants to hear the moment a message is delivered or fails, to update an order or retry on another channel. A marketer watching a campaign wants the counters to move on their own.',
        'Polling for either would cost the customer and Relay far more than pushing. Relay pushes two ways: signed webhooks to servers, and server-sent events to browsers.'] },

    { title: 'A message settles, a webhook is due', short: 'Events', tag: 'How it works',
      show: ['settler', 'emit', 'pool', 'endpoint'],
      focus: ['settler', 'emit', 'pool'], hot: ['emit'],
      stats: { event: 'message.delivered' },
      flows: [{ path: ['settler', 'emit', 'pool'], kind: 'dlr', n: 3 }],
      pills: [
        { at: 'emit', text: 'message.delivered', icon: 'check' },
        { at: 'settler', text: 'off the settle path', icon: 'bolt' },
      ],
      changed: [
        { sign: '+', text: 'message.delivered or message.failed' },
        { sign: '~', text: 'Same failure explanation as the log' },
        { sign: '~', text: 'Never holds receipts up' },
      ],
      body: ['When a message reaches a final state, <code>MessageSettled</code> builds <code>message.delivered</code> or <code>message.failed</code> with the id, status, cost and, for a failure, the same failure explanation the message log shows.',
        'It runs off the settle path: a slow customer endpoint must never hold receipts up.'],
      refs: ['internal/api/webhook_emit.go::Server.MessageSettled'] },

    { title: '32 workers, a bounded queue', short: 'Workers', tag: 'How it works',
      show: ['settler', 'emit', 'pool', 'endpoint', 'queue'],
      focus: ['emit', 'pool', 'endpoint', 'queue'], hot: ['pool'],
      stats: { queue: 'up to 20,000' },
      flows: [{ path: ['emit', 'pool', 'endpoint'], kind: 'msg', n: 4 }],
      pills: [
        { at: 'pool', text: '32 workers', icon: 'cpu' },
        { at: 'endpoint', text: 'endpoints cached 1 min', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: '32 worker goroutines' },
        { sign: '+', text: 'A bounded queue of 20,000' },
        { sign: '~', text: 'Endpoint list cached 1 min, reset on edit' },
      ],
      body: ['Deliveries go through 32 worker goroutines fed by a queue of 20,000. Each tenant’s endpoint list is kept in memory for a minute, and every change made through the API forgets it at once.',
        'One goroutine and one Postgres query per settled message was fine at a few a second. At thousands a second, one slow endpoint meant an unbounded pile of goroutines each holding a request open for up to 30 seconds, the worker’s own deadline.'],
      refs: ['internal/api/webhook_emit.go::Server.StartWebhookWorkers', 'internal/api/webhook_emit.go::webhookEndpointsFor=time.Minute'] },

    { title: 'Signed so the receiver can trust it', short: 'Signature', tag: 'Key idea',
      show: ['settler', 'emit', 'pool', 'endpoint', 'queue'],
      focus: ['pool', 'endpoint'], hot: ['endpoint'],
      flows: [{ path: ['pool', 'endpoint'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'endpoint', text: 'X-Relay-Signature: v1=…', icon: 'lock' },
        { at: 'pool', text: 'secret sealed at rest', icon: 'key' },
      ],
      changed: [
        { sign: '+', text: 'HMAC-SHA256 of <timestamp>.<body>' },
        { sign: '~', text: 'Replays refused only with a tolerance' },
        { sign: '-', text: 'No nonce or event-id header' },
      ],
      body: ['Each POST carries <code>X-Relay-Event</code>, <code>X-Relay-Timestamp</code> and <code>X-Relay-Signature: v1=&lt;hex&gt;</code>, an HMAC-SHA256 under the endpoint’s secret of <code>&lt;timestamp&gt;.&lt;body&gt;</code>. Recompute it and compare.',
        'The timestamp is inside the signed string, so a receiver that rejects old timestamps also rejects replays, and the signature covers that decision. Replay protection exists only if the receiver enforces a tolerance; there is no nonce or event-id header. The secret is sealed at rest.'],
      refs: ['internal/webhook/webhook.go::Sign', 'internal/webhook/webhook.go::DeliverWith'] },

    { title: 'Stored retries survive restarts', short: 'Retries', tag: 'How it works',
      show: ['settler', 'emit', 'pool', 'endpoint', 'queue', 'retries', 'retrylane'],
      focus: ['pool', 'retries', 'endpoint', 'retrylane'], hot: ['retries'],
      stats: { retry: '1 m → 5 m → 30 m' },
      flows: [
        { path: ['pool', 'retries'], kind: 'fail', n: 2 },
        { path: ['retries', 'endpoint'], kind: 'msg', n: 2, delay: 1 },
      ],
      pills: [
        { at: 'retries', text: 'claimed every 15 s', icon: 'clock' },
        { at: 'endpoint', text: '10 s cut, 5 s connect', icon: 'x' },
        { at: [4.75, -1.99, 0], text: 'lost on stop or kill', icon: 'alert', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'A failed first attempt is stored' },
        { sign: '~', text: 'Claimed with a 2-minute lease' },
        { sign: '-', text: 'Queued in memory: lost on stop or kill' },
      ],
      body: ['A failed first attempt is stored in <code>webhook_retries</code> and tried again after 1, 5 and 30 minutes. A supervised loop claims due retries every 15 seconds with a 2-minute lease, so a retry already stored is made by the next process after a restart.',
        'Events still in the in-memory queue, or mid first attempt, are lost on a stop or a kill: shutdown does not drain the workers. Each attempt is cut at 10 seconds, with a 5-second connect limit, no redirects and the private-address refusal from the last lesson.'],
      refs: ['internal/api/webhook_emit.go::defaultWebhookRetryDelays=[]time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}', 'internal/api/webhook_emit.go::webhookRetryLease=2 * time.Minute', 'internal/api/webhook_emit.go::Server.RetryDueWebhooks'] },

    { title: 'Live updates over SSE', short: 'SSE', tag: 'How it works',
      show: ['settler', 'emit', 'pool', 'endpoint', 'queue', 'retries', 'retrylane', 'campaigns', 'redis', 'sse', 'browser'],
      focus: ['campaigns', 'redis', 'sse', 'browser'], hot: ['sse'],
      stats: { event: 'campaign.progress' },
      flows: [{ path: ['campaigns', 'redis', 'sse', 'browser'], kind: 'ok', n: 3 }],
      pills: [
        { at: 'redis', text: 'relay:tenant:<id>:events', icon: 'antenna' },
        { at: 'sse', text: 'comment every 25 s', icon: 'clock' },
        { at: 'browser', text: 'type and ids only', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'GET /v1/events subscribes to Redis' },
        { sign: '~', text: 'nginx: unbuffered, 1 h between reads' },
        { sign: '~', text: 'The browser re-fetches what changed' },
      ],
      body: ['The dashboard opens <code>GET /v1/events</code>; the console opens <code>/v1/operator/events</code>. Each stream subscribes to a Redis channel and writes a comment every 25 seconds to keep proxies from closing it. nginx does not buffer it and allows an hour between reads.',
        'Events carry only a type and ids. The browser re-fetches what changed through its normal authenticated calls.'],
      refs: ['internal/api/events.go::Server.mountEventRoutes', 'internal/api/events.go::eventHeartbeat=25 * time.Second', 'deploy/nginx/relay-api.conf::proxy_buffering'] },

    { title: 'Progress at most once a second', short: 'Throttle', tag: 'Key idea',
      show: ['settler', 'emit', 'pool', 'endpoint', 'queue', 'retries', 'retrylane', 'campaigns', 'redis', 'sse', 'browser'],
      focus: ['campaigns', 'redis'], hot: ['campaigns'],
      flows: [{ path: ['campaigns', 'redis'], kind: 'ok', n: 1 }],
      pills: [
        { at: 'campaigns', text: '1 event per second', icon: 'gauge' },
        { at: 'redis', text: 'status changes always go', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'One progress event a second per campaign' },
        { sign: '~', text: 'Status changes are never held' },
        { sign: '+', text: 'One trailing event when the gate clears' },
      ],
      body: ['A campaign sending thousands of messages a second would otherwise publish thousands of progress events. A Redis key, <code>relay:campaign:&lt;id&gt;:progress</code>, lets one through per campaign per second; status changes always go.',
        'A change that finds the gate held schedules one trailing event for when it clears, so a screen never settles on a stale number. The browser re-fetches the current counts, so one nudge a second is plenty.'],
      refs: ['internal/api/events.go::campaignProgressGate=time.Second', 'internal/api/events.go::Server.takeProgressGate'] },

    { title: 'Email out through Resend', short: 'Email', tag: 'How it works',
      show: ['settler', 'emit', 'pool', 'endpoint', 'queue', 'retries', 'retrylane', 'campaigns', 'redis', 'sse', 'browser', 'alerts', 'mailer'],
      focus: ['alerts', 'mailer'], hot: ['mailer'],
      flows: [{ path: ['alerts', 'mailer'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'alerts', text: 'checked every 5 min', icon: 'clock' },
        { at: [0.58, 4.07, 0], text: 'no key: logs only', icon: 'list' },
      ],
      changed: [
        { sign: '+', text: 'Codes, resets, alerts, reports: Resend' },
        { sign: '+', text: 'Reports can go to S3 with SigV4' },
        { sign: '~', text: 'No RESEND_API_KEY: log, never send' },
      ],
      body: ['Sign-up codes, password resets, alert emails and scheduled reports go through <code>mailer.Mailer</code> to Resend. Alerts and reports are checked every 5 minutes. A report can also be exported to the customer’s S3 bucket with a hand-written SigV4 PUT.',
        'With no <code>RESEND_API_KEY</code> the mailer logs instead of sending, so a laptop or test run can never put real mail in a real inbox.'],
      refs: ['internal/mailer/mailer.go::Mailer.Send', 'internal/platform/s3put/s3put.go::Client.Put', 'cmd/control-api/main.go::run'] },

    { title: 'A customer endpoint goes slow', short: 'Slow endpoint', tag: 'Case',
      show: ['settler', 'emit', 'pool', 'endpoint', 'queue', 'retries', 'retrylane'],
      focus: ['settler', 'emit', 'pool', 'retries', 'endpoint', 'queue'], hot: ['pool'],
      stats: { queue: { v: 'full', tone: 'bad' }, retry: 'parked, 1 min' },
      flows: [
        { path: ['settler', 'emit'], kind: 'dlr', n: 3 },
        { path: ['pool', 'endpoint'], kind: 'fail', n: 2 },
        { path: ['emit', 'retries'], kind: 'ok', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'endpoint', text: '10 s, then cut', icon: 'clock', warn: true },
        { at: [9.3, 4.33, 0], text: 'parked, due in 1 min', icon: 'refresh' },
        { at: [4.85, -1.62, 0], text: 'queue full', icon: 'layers', warn: true, small: true },
      ],
      changed: [
        { sign: '~', text: 'Each attempt waits the full 10 s' },
        { sign: '+', text: 'Queue full: new events parked as retries' },
        { sign: '~', text: 'Receipts keep settling for every tenant' },
      ],
      body: ['One customer’s server stops answering. Each attempt waits the full 10 seconds, workers pile up on it, and the queue of 20,000 fills.',
        'Rather than block, <code>MessageSettled</code> parks each new event as a retry due in a minute. Receipts keep settling for every tenant. A parked event is lost only if the endpoints cannot be read or the insert fails; one still in memory is lost if the process stops.'],
      refs: ['internal/api/webhook_emit.go::Server.parkWebhook'] },

    { title: 'What to remember', short: 'Summary', tag: 'Insight',
      show: ['settler', 'emit', 'pool', 'endpoint', 'queue', 'retries', 'campaigns', 'redis', 'sse', 'browser'],
      focus: ['settler', 'emit', 'pool', 'endpoint', 'retries', 'campaigns', 'redis', 'sse', 'browser'],
      stats: { event: 'pushed', queue: 'bounded', retry: 'stored' },
      flows: [
        { path: ['settler', 'emit', 'pool', 'endpoint'], kind: 'msg', n: 2 },
        { path: ['campaigns', 'redis', 'sse', 'browser'], kind: 'ok', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'endpoint', text: 'signed: timestamp + body', icon: 'lock' },
        { at: [8.28, 8.06, 0], text: 'stored retries survive', icon: 'database' },
        { at: 'campaigns', text: '1 progress event/s', icon: 'gauge' },
      ],
      changed: [
        { sign: '~', text: 'Signed, 32 workers, stored retries' },
        { sign: '-', text: 'Events still in memory lost on restart' },
        { sign: '~', text: 'SSE nudges, ≤ 1 progress event a second' },
      ],
      body: ['Webhooks are signed over timestamp and body, delivered by 32 workers, and once stored retried from Postgres after 1, 5 and 30 minutes. Events still in memory do not survive a restart.',
        'Live updates are small nudges over Redis pub/sub and SSE, throttled to one progress event a second per campaign.'] },
  ],
});
