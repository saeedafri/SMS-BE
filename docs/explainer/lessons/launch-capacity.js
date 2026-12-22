/* ---------------------------------------------------------------- Our own capacity: cores, memory and disk

   Written 22 Dec 2026 from the measurements in documentation/rcs-real-capacity/: the 10-crore API run through a
   faithful fake Airtel (runs-airtel-2026-12-21/: README.md, 10cr-api-NN.log/.json, 10cr-wall.txt, storage/
   after-crore-NN.txt), its in-box monitor (runs-10crore/PROGRESS.log), the campaign runs (RUN-2026-12-21.md,
   REPORT.md) and the Kafka/Redis A/B (runs-ab-2026-12-21/README.md); limits and retention read from
   deploy/docker-compose.yml, deploy/clickhouse-limits.xml, deploy/relay-backup.sh, db/clickhouse/*.sql and
   internal/store/retention.go. Storage per message is the after-crore-01 → after-crore-05 delta (4 crore).
   Numbers are marked measured or calculated in the text.

   The hardware matrix (2c/8GB, 4c/8GB, 4c/16GB, 6c/8GB, 8c/16GB) runs on 22 Dec; its numbers are the token
   MATRIX_TBD until documentation/rcs-real-capacity/runs-matrix-2026-12-22/ lands.

   back      2 cores [0.5,1]   RAM [4.5,1]   disk [8.5,1] → off-box backup [12.5,1] (dashed)
   middle    Customers [-0.5,5.5] → control-api [4,5.5] → fake Airtel [12,5.5]; api → disk along gx 6.5
   front     Postgres [1.5,10]   ClickHouse [5,10]   Redis [8.5,10]   standby [12.5,10], all fed along gy 7.75
*/
RELAY.lesson({
  id: 'launch-capacity', chapter: 'launch', order: 4,
  title: 'Our own capacity: cores, memory and disk',
  minutes: 14, level: 'Intermediate',
  summary: 'Not Airtel’s limit: ours. What the 2-core, 8 GB server carries through the API and through campaigns (measured over 10 crore), where its cores go and why it slows, what 4, 6 and 8 cores buy (the hardware matrix), what each message stores and for how long, how long the disk lasts, and which setup is best and which is most reliable.',
  learn: [
    { text: 'What “capacity” means: API sends vs campaign settled a second', at: 0 },
    { text: 'What 2 cores carry, measured, and where the cores go', at: 1 },
    { text: 'What 4, 6 and 8 cores buy, and what the Mac cannot measure', at: 5 },
    { text: 'Memory: what each part uses, and 8 or 16 GB', at: 7 },
    { text: 'Bytes per message, retention, and how long the disk lasts', at: 8 },
    { text: 'Best vs most reliable, and what to buy', at: 10 },
  ],
  stats: [
    { id: 'path', label: 'Path', icon: 'route' },
    { id: 'rate', label: 'Measured', icon: 'gauge' },
    { id: 'limit', label: 'Limit', icon: 'alert' },
  ],

  scene: {
    label: 'One server: its cores, memory and disk',
    nodes: [
      { id: 'cust', kind: 'crowd', at: [-0.5, 5.5], tone: 'mint', count: 8, label: 'Customers', sub: 'API, campaigns' },
      { id: 'api', kind: 'block', at: [4, 5.5], tone: 'blue', icon: 'cpu', label: 'control-api', sub: 'one Go process', size: 2, height: 1.2 },
      { id: 'carrier', kind: 'block', at: [12, 5.5], tone: 'orange', icon: 'send', label: 'Fake Airtel', sub: '8 customer IDs', size: 1.6, height: 0.9 },
      { id: 'cpu', kind: 'block', at: [0.5, 1], tone: 'slate', icon: 'cpu', label: '2 cores', sub: 'the whole box', size: 1.6, height: 0.9 },
      { id: 'ram', kind: 'block', at: [4.5, 1], tone: 'slate', icon: 'layers', label: '8 GB RAM', sub: '~4.8 GB free', size: 1.6, height: 0.9 },
      { id: 'disk', kind: 'disk', at: [8.5, 1], tone: 'sand', icon: 'disk', label: 'Disk', sub: '56 GB free' },
      { id: 'backup', kind: 'block', at: [12.5, 1], tone: 'slate', icon: 'cloud', label: 'Off-box\nbackup', sub: 'not set', size: 1.6, height: 0.9 },
      { id: 'pg', kind: 'db', at: [1.5, 10], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'money' },
      { id: 'ch', kind: 'db', at: [5, 10], tone: 'orange', icon: 'layers', label: 'ClickHouse', sub: 'messages' },
      { id: 'redis', kind: 'db', at: [8.5, 10], tone: 'rose', icon: 'gauge', label: 'Redis', sub: 'limits' },
      { id: 'standby', kind: 'block', at: [12.5, 10], tone: 'slate', icon: 'server', label: 'Standby', sub: 'none yet', size: 1.6, height: 0.9 },
    ],
    wires: [
      { id: 'w-cust-api', from: 'cust', to: 'api', via: [] },
      { id: 'w-api-carrier', from: 'api', to: 'carrier', via: [] },
      { id: 'w-api-disk', from: 'api', to: 'disk', via: [[6.5, 5.5], [6.5, 1]] },
      { id: 'w-disk-backup', from: 'disk', to: 'backup', via: [], dash: true },
      { id: 'w-api-pg', from: 'api', to: 'pg', via: [[4, 7.75], [1.5, 7.75]] },
      { id: 'w-api-ch', from: 'api', to: 'ch', via: [[4, 7.75], [5, 7.75]] },
      { id: 'w-api-redis', from: 'api', to: 'redis', via: [[4, 7.75], [8.5, 7.75]] },
      { id: 'w-api-standby', from: 'api', to: 'standby', via: [[4, 7.75], [12.5, 7.75]], dash: true },
    ],
    lanes: [],
  },

  steps: [
    { title: 'What “capacity” means here: ours, not Airtel’s', short: 'Capacity', tag: 'Problem',
      show: ['cust', 'api', 'carrier', 'pg', 'ch', 'redis'],
      focus: ['cust', 'api', 'carrier'], hot: ['api'],
      stats: { path: 'API and campaign', rate: 'settled a second', limit: { v: 'Airtel: 40/s per ID', tone: 'bad' } },
      flows: [
        { path: ['cust', 'api', 'carrier'], kind: 'msg', n: 3 },
        { path: ['carrier', 'api'], kind: 'dlr', n: 1, delay: 1 },
        { path: ['api', 'ch'], kind: 'ok', n: 1, delay: 1.4, label: 'settled' },
      ],
      pills: [
        { at: 'carrier', text: 'theirs: 40/s per ID', icon: 'gauge', warn: true },
        { at: 'api', text: 'ours: this lesson', icon: 'cpu', small: true },
      ],
      changed: [
        { sign: '+', text: 'API path: sends a second, each answered 202' },
        { sign: '+', text: 'Campaign path: settled a second' },
        { sign: '~', text: 'Measured on a 2-core twin, M5 not EPYC' },
      ],
      body: ['Airtel’s limit is <strong>40 calls a second per customer ID</strong> by default: that is the pipe, and it is theirs. This lesson is about <strong>ours</strong>: how many messages Relay itself can take in, send and settle on the hardware we pay for. Every rate here was measured against a fake carrier, so only our side is measured.',
        'Two doors, two numbers. The <span class="term">API path</span>: a customer calls <code>POST /v1/messages</code> once per message; we count <strong>API sends a second</strong>, each answered 202. The <span class="term">campaign path</span>: one launch, then Relay works through the list 500 at a time; we count <strong>settled a second</strong>: sent <em>and</em> its delivery receipt applied, the moment the money is final.',
        'Both ran on the <span class="term">twin</span>: a copy of production on the team’s Mac (OrbStack, 2 vCPU, 8 GB, production’s container limits). Its cores are Apple M5; Hostinger’s are AMD EPYC 9354P. Every number is a strong hint, not a promise, until it is repeated on a rented EPYC server.'],
      idea: 'Capacity is messages a second on our own box, per door. Airtel’s grant is a separate ceiling, and at 40 a second per ID it sits far below ours.',
      refs: ['internal/api/messages.go::Server.SendMessage', 'internal/sending/batch.go::batchSize=500', 'internal/connector/rcs_limiter.go::DefaultRCSRate', 'scripts/local-stack.sh', 'documentation/rcs-real-capacity/runs-airtel-2026-12-21/README.md', 'documentation/rcs-real-capacity/REPORT.md'] },

    { title: '2 cores through the API: about 2,000 a second, over 10 crore', short: '2 cores, API', tag: 'Numbers',
      show: ['cust', 'api', 'carrier', 'cpu', 'pg', 'ch', 'redis'],
      focus: ['cust', 'api', 'carrier', 'cpu'], hot: ['api'],
      stats: { path: 'POST /v1/messages', rate: { v: '1,965–2,389/s', tone: 'good' }, limit: { v: 'CPU: 91–98%', tone: 'bad' } },
      flows: [
        { path: ['cust', 'api', 'carrier'], kind: 'msg', n: 4 },
        { path: ['api', 'pg'], kind: 'money', n: 1, delay: 0.5, label: 'hold' },
        { path: ['carrier', 'api'], kind: 'dlr', n: 2, delay: 1.1 },
      ],
      pills: [
        { at: 'api', text: 'asked 2,500, got ~2,200', icon: 'gauge' },
        { at: 'carrier', text: 'every check passed', icon: 'check', small: true },
      ],
      changed: [
        { sign: '+', text: '10 crore in 12 h 39 min: 2,219/s on average' },
        { sign: '+', text: 'Every strict check passed; wallets exact' },
        { sign: '~', text: '10 crore fits 15 h with no room; not 11 h' },
      ],
      body: ['The big test: <strong>10 crore RCS</strong> through <code>POST /v1/messages</code>, as ten back-to-back crores, every message kept, 8 customer IDs paced at 316 a second each, the load asking for 2,500 a second, no Kafka, as in production.',
        'It finished in 12 hours 39 minutes: <strong>2,219 sends a second on average</strong>, 1,965 to 2,389 per crore (measured). Speed did not fall as data piled up: crores 7 to 10 ran at about 2,380 with up to 9 crore already stored.',
        'All ten crores passed every strict check: 9,93,00,600 delivered and charged, 6,99,400 failed and refunded, none sent twice, none settled twice, all 28,301 of Airtel’s 429s sent again, wallets equal to delivered × 35 paise to the paisa. HTTP latency: p50 190–358 ms, p99 0.74–1.32 s.',
        'Per day at the slowest crore, 1,965 a second (calculated): <strong>17 crore</strong> in 24 hours, 10.6 crore in Google’s 15-hour window, 7.8 crore in 10:00–21:00. So 10 crore a day through the API fits in 15 hours with almost no room, and does not fit in 11.'],
      idea: 'Two cores carry about 2,000 API sends a second and use all of themselves to do it. That is a measured ceiling, with nothing left for a busy hour.',
      refs: ['documentation/rcs-real-capacity/runs-airtel-2026-12-21/README.md', 'documentation/rcs-real-capacity/runs-airtel-2026-12-21/10cr-api-10.log', 'documentation/rcs-real-capacity/runs-airtel-2026-12-21/10cr-api-10.json', 'documentation/rcs-real-capacity/runs-airtel-2026-12-21/10cr-wall.txt', 'documentation/rcs-real-capacity/runs-airtel-2026-12-21/run10cr-api.sh'] },

    { title: 'The campaign path: about 3,000 to 4,700 settled a second', short: 'Campaigns', tag: 'Numbers',
      show: ['cust', 'api', 'carrier', 'cpu', 'pg', 'ch'],
      focus: ['api', 'carrier', 'ch'], hot: ['api'],
      stats: { path: 'campaign, pages of 500', rate: { v: '2,966–4,676/s', tone: 'good' }, limit: { v: 'runs vary ±25%', tone: 'bad' } },
      flows: [
        { path: ['cust', 'api'], kind: 'msg', n: 1, label: 'launch' },
        { path: ['api', 'pg'], kind: 'money', n: 1, delay: 0.4, label: 'one hold a page' },
        { path: ['api', 'carrier'], kind: 'msg', n: 4, delay: 0.6 },
        { path: ['carrier', 'api', 'ch'], kind: 'dlr', n: 2, delay: 1.2 },
      ],
      pills: [
        { at: 'api', text: 'gate once per 500', icon: 'layers' },
        { at: 'ch', text: 'median 3,992 settled/s', icon: 'gauge', small: true },
      ],
      changed: [
        { sign: '+', text: '1.9 crore in rounds: 2,966–4,676 settled/s' },
        { sign: '+', text: 'A/B averages: 3,073–3,816 settled/s' },
        { sign: '~', text: 'Cautious figure: 2,257/s end to end' },
      ],
      body: ['A campaign skips the HTTP call per message: one launch, then Relay reads the list in pages of 500, runs the gate once a page and holds money once a page. So the same 2 cores settle more. On the twin with Kafka on, 1.9 crore in rounds of 10 lakh settled <strong>2,966 to 4,676</strong> a second, median 3,992 (measured, 21 Dec, commit <code>b597a22</code>).',
        'The A/B run (Kafka on, Kafka off, Redis off, in the order A B C C B A) averaged 3,073 to 3,816 settled a second, and two runs of the same setup differed by up to 25%. An earlier run settled 2,396–3,034 a round and 2,257 a second end to end, setup included: the cautious figure to plan with.',
        'Those runs used a fake TrustSignal-style carrier answering in 50 ms; the API run used the faithful fake Airtel. Both measure our side only.'],
      idea: 'On 2 cores a campaign settles roughly 1.5 to 2 times what the API path sends, because it does once per page what the API does once per message.',
      refs: ['internal/sending/batch.go::batchSize=500', 'internal/sending/batch.go::Service.SendBatch', 'documentation/rcs-real-capacity/RUN-2026-12-21.md', 'documentation/rcs-real-capacity/runs-ab-2026-12-21/README.md', 'documentation/rcs-real-capacity/REPORT.md'] },

    { title: 'Where the two cores go', short: 'Cores', tag: 'Numbers',
      show: ['cust', 'api', 'carrier', 'cpu', 'pg', 'ch', 'redis'],
      focus: ['cpu', 'api', 'ch'], hot: ['cpu'],
      stats: { path: 'API run, 10 crore', rate: '1.88–1.94 of 2', limit: { v: 'API + ClickHouse', tone: 'bad' } },
      flows: [
        { path: ['cust', 'api', 'carrier'], kind: 'msg', n: 3 },
        { path: ['api', 'ch'], kind: 'ok', n: 2, delay: 0.5 },
        { path: ['api', 'redis'], kind: 'ok', n: 1, delay: 0.9 },
      ],
      pills: [
        { at: 'api', text: 'API 0.69–0.79 core', icon: 'cpu' },
        { at: 'ch', text: 'ClickHouse 0.55–0.77', icon: 'cpu', small: true },
        { at: 'pg', text: 'Postgres ~0.05', icon: 'database', small: true },
      ],
      changed: [
        { sign: '+', text: 'API ~0.75 and ClickHouse ~0.65 of a core' },
        { sign: '+', text: '~0.4 kernel, Docker networking, background' },
        { sign: '~', text: '~1,010–1,200 API sends a busy core (calc.)' },
      ],
      body: ['Sampled every 2 s inside the box during the 10-crore API run, in half-hour averages after the first half hour (measured): the box <strong>1.88–1.94 of 2 cores</strong>; the API 0.69–0.79; ClickHouse 0.55–0.77; Postgres 0.05–0.06; Redis 0.05–0.07. The remaining ~0.4 is the kernel, Docker’s networking and background work; the idle box alone used 0.36 of a core in an earlier run, with Kafka. The first half hour, still ramping up, averaged 1.58 (API 0.55, ClickHouse 0.51).',
        'Per busy core that is about <strong>1,010–1,200 API sends a second</strong> (slowest crore 1,965 ÷ 1.94), and on the campaign path about 1,500–2,550 settled, depending on the run (calculated: rate ÷ busy cores). The API’s share is parsing requests, the gate, the journal and the carrier calls; ClickHouse’s is writing each message’s versions and merging them.',
        'Postgres barely registers: the coalescer charges a whole batch with one wallet hold, so 5 crore messages made 6.8 lakh charge rows, not 5 crore (measured).'],
      idea: 'The box is CPU-bound and two programs split it: our Go process and ClickHouse. Memory and Postgres are not what limits 2 cores.',
      refs: ['documentation/rcs-real-capacity/runs-10crore/PROGRESS.log', 'documentation/rcs-real-capacity/RUN-2026-12-21.md', 'internal/sending/coalesce.go::coalesceMaxBatch=1000', 'documentation/rcs-real-capacity/runs-airtel-2026-12-21/storage/final-10crore.txt'] },

    { title: 'Why it slows: full cores, and ClickHouse merging behind', short: 'Slowing', tag: 'Key idea',
      show: ['cust', 'api', 'carrier', 'cpu', 'ch'],
      focus: ['api', 'ch', 'cpu'], hot: ['ch'],
      stats: { path: 'both paths', rate: 'p50 ~300 ms', limit: { v: 'CPU, then merges', tone: 'bad' } },
      flows: [
        { path: ['cust', 'api'], kind: 'msg', n: 4 },
        { path: ['api', 'carrier'], kind: 'msg', n: 2, delay: 0.5 },
        { path: ['api', 'ch'], kind: 'ok', n: 3, delay: 0.8, label: 'versions' },
      ],
      pills: [
        { at: 'ch', text: '~7,100 parts to clean', icon: 'layers', warn: true },
        { at: 'api', text: 'slower, never refused', icon: 'clock', small: true },
      ],
      changed: [
        { sign: '+', text: 'Asked 2,500/s, got ~2,100: sends wait a turn' },
        { sign: '+', text: 'Merges share the same two cores' },
        { sign: '~', text: 'Campaigns: 4,676 → 2,966/s, back after a pause' },
      ],
      body: ['The load asked for 2,500 a second and got about 2,100. Nothing failed: with both cores busy, each send waits longer for its turn, so HTTP p50 sat near 300 ms for work that takes milliseconds. The coalescer’s queues (4,096 per worker) slow callers down rather than drop them. That is what a CPU-bound box looks like: slower, not broken.',
        '<span class="term">Merges</span> are the second cost. ClickHouse writes each status change as a new row version in small parts, then merges them in the background, on the same cores. After crore 5, 3,546 old parts of <code>messages</code> and 3,578 of <code>message_events</code> were waiting to be cleaned up (measured).',
        'In the campaign runs the settled rate fell from 4,676 to 2,966 under non-stop load while ClickHouse’s settlement lookup slowed from 118 to 161 ms, and came back to 4,549 after a pause. Merges falling behind is the likely cause (an inference, not proven). Here, crore 5 ran faster than crore 4; that is not attributed.'],
      idea: 'More cores shorten the wait for a turn and give the merges room of their own. Whether they do, and by how much, is what the hardware matrix measures.',
      refs: ['internal/sending/coalesce.go::coalesceQueueDepth=4096', 'internal/store/message_writer.go::MessageWriter', 'documentation/rcs-real-capacity/runs-airtel-2026-12-21/storage/final-10crore.txt', 'documentation/rcs-real-capacity/RUN-2026-12-21.md'] },

    { title: 'The hardware matrix: 2, 4, 6 and 8 cores, 8 or 16 GB', short: 'Matrix', tag: 'Numbers',
      show: ['cust', 'api', 'carrier', 'cpu', 'ram', 'pg', 'ch'],
      focus: ['cpu', 'ram', 'api'], hot: ['cpu'],
      stats: { path: '5 sizes, both paths', rate: 'MATRIX_TBD', limit: 'MATRIX_TBD' },
      flows: [
        { path: ['cust', 'api', 'carrier'], kind: 'msg', n: 4 },
        { path: ['carrier', 'api', 'ch'], kind: 'dlr', n: 2, delay: 0.9 },
      ],
      pills: [
        { at: 'cpu', text: '2 → 4 → 6 → 8 cores', icon: 'cpu' },
        { at: 'ram', text: '4 c: 8 vs 16 GB', icon: 'layers', small: true },
      ],
      changed: [
        { sign: '+', text: 'Each size: max API sends/s, max settled/s' },
        { sign: '+', text: '4 c at 8 vs 16 GB isolates memory' },
        { sign: '~', text: 'Earlier: 4 c / 16 GB settled 4,252/s' },
      ],
      body: ['The same twin, code and fake carrier, resized and re-run with the container limits scaled to match. Each size measures the most API sends a second and the most campaign messages settled a second (measured 22 Dec):',
        '<ul><li><b>2 cores, 8 GB</b> (production’s size): API MATRIX_TBD/s; campaign MATRIX_TBD settled/s</li><li><b>4 cores, 8 GB</b>: API MATRIX_TBD/s; campaign MATRIX_TBD settled/s</li><li><b>4 cores, 16 GB</b>: API MATRIX_TBD/s; campaign MATRIX_TBD settled/s</li><li><b>6 cores, 8 GB</b>: API MATRIX_TBD/s; campaign MATRIX_TBD settled/s</li><li><b>8 cores, 16 GB</b>: API MATRIX_TBD/s; campaign MATRIX_TBD settled/s</li></ul>',
        'How to read it: 4 cores at 8 GB against 4 at 16 GB isolates memory; 2 → 4 → 6 → 8 isolates cores. Divide each rate by the busy cores: if the cost per core holds, 4 cores carry about twice 2 (calculated, not measured). A rate that stops rising while cores sit idle means the limit is outside the box.',
        'The one earlier point: 4 cores and 16 GB settled <strong>4,252 a second on about 2.7 of 4 cores</strong> (measured, 21 Dec), with a third of the box idle.'],
      idea: 'Read the matrix per busy core. Where the rate stops rising but cores are idle, the test rig has become the limit, not Relay.',
      refs: ['documentation/rcs-real-capacity/REPORT.md', 'documentation/rcs-real-capacity/RUN-2026-12-21.md', 'deploy/docker-compose.yml', 'scripts/local-stack.sh'] },

    { title: 'Above 4 cores, the Mac cannot measure honestly', short: 'Mac limit', tag: 'Case',
      show: ['cust', 'api', 'carrier', 'cpu', 'ch'],
      focus: ['carrier', 'cpu'], hot: ['carrier'],
      stats: { path: 'the test rig', rate: '~480 ms a send', limit: { v: 'Mac: 4–7k RCS/s', tone: 'bad' } },
      flows: [
        { path: ['cust', 'api', 'carrier'], kind: 'msg', n: 3 },
        { path: ['carrier', 'api'], kind: 'dlr', n: 3, delay: 0.7 },
      ],
      pills: [
        { at: 'carrier', text: 'same Mac, same network', icon: 'alert', warn: true },
        { at: 'cpu', text: 'a third idle at 4 cores', icon: 'cpu', small: true },
      ],
      changed: [
        { sign: '+', text: 'Fake carrier shares the Mac’s 10 cores' },
        { sign: '-', text: '6- and 8-core rows are lower bounds' },
        { sign: '~', text: 'Definitive: a rented EPYC server' },
      ],
      body: ['The fake carrier and the webhook generator run on the same Mac as the twin: 10 cores shared, through OrbStack’s host networking. That path saturates near 4,000–7,000 RCS a second. At 4 vCPU a send took about 480 ms against a carrier that answers in 50 ms, with a third of the box idle (measured, 21 Dec).',
        'So the 6- and 8-core rows are <strong>lower bounds</strong>: the box was at least that fast, not exactly that fast. Earlier, SMS stayed flat at about 26,700 a second from 2 to 4 vCPU; a separate 8-vCPU test of 30 campaigns ran at 13,157, with Postgres busy paging contacts. Cores were not the limit in either.',
        'The definitive check is a rented server: an EPYC VPS of the size we would buy, the carrier simulator on a second machine, the same 10-crore script. It also settles the M5-versus-EPYC question no Mac run can (a few hours of rent; our judgement).'],
      idea: 'Trust the 2- and 4-core rows; treat 6 and 8 cores as floors until a rented server repeats them.',
      refs: ['documentation/rcs-real-capacity/REPORT.md', 'documentation/throughput-study/architecture-and-tests.md', 'documentation/rcs-real-capacity/runs-airtel-2026-12-21/run10cr-api.sh'] },

    { title: 'Memory: what each part uses, and 8 or 16 GB', short: 'Memory', tag: 'How it works',
      show: ['api', 'carrier', 'ram', 'pg', 'ch', 'redis'],
      focus: ['ram', 'api', 'pg', 'ch', 'redis'], hot: ['ram'],
      stats: { path: 'all four containers', rate: '3.7–4.4 GiB used', limit: { v: '~4.8 GB free on prod', tone: 'bad' } },
      flows: [
        { path: ['api', 'ch'], kind: 'ok', n: 2 },
        { path: ['api', 'pg'], kind: 'money', n: 1, delay: 0.5 },
        { path: ['api', 'redis'], kind: 'ok', n: 1, delay: 0.9 },
      ],
      pills: [
        { at: 'ram', text: 'limits add to 5.7 GB', icon: 'alert', warn: true },
        { at: 'ch', text: '1.04–1.44 GiB of 2', icon: 'layers', small: true },
        { at: 'api', text: '735–834 MiB of 1.5 GB', icon: 'cpu', small: true },
      ],
      changed: [
        { sign: '+', text: 'Used: API ~0.8, Postgres ~0.67, CH ~1.2 GiB' },
        { sign: '-', text: 'Limits 5.7 GB vs ~4.8 GB free on production' },
        { sign: '~', text: '16 GB buys room, not (yet) speed' },
      ],
      body: ['Production’s limits: API 1.5 GB (Go told to stay under 1,200 MiB), Postgres 2 GB (512 MB of shared buffers), ClickHouse 2 GB and 1.5 cores (its own server capped lower, at 900,000,000 bytes, about 858 MiB), Redis 192 MB (128 MB of data). Measured in the 10-crore run: API 735–834 MiB, Postgres 663–676 MiB, ClickHouse 1.04–1.44 GiB, Redis about 7 MiB; the whole box 3.7–4.4 GiB of 8.',
        'So memory does not limit speed at 2 cores. The risk is elsewhere: production has 7.9 GB, of which only <strong>about 4.8 GB is free</strong>, because the server also runs services that are not Relay’s. Relay’s limits add up to 5.7 GB, so under a peak the kernel, not Docker, picks what dies.',
        '16 GB buys room: page cache, so ClickHouse reads stay in memory as data grows; headroom for merges and one large query (a check query once killed ClickHouse at its 2 GB limit); space for more work in flight with more cores. Does 16 GB speed up 4 cores? 4 c / 8 GB against 4 c / 16 GB: MATRIX_TBD.'],
      idea: 'Memory is about not crashing, not about speed: size it so Relay’s limits fit with room to spare, on a box nothing else draws from.',
      refs: ['deploy/docker-compose.yml::GOMEMLIMIT', 'deploy/docker-compose.yml::shared_buffers', 'deploy/docker-compose.yml::maxmemory', 'deploy/clickhouse-limits.xml::max_server_memory_usage', 'documentation/rcs-real-capacity/runs-10crore/PROGRESS.log', 'documentation/rcs-real-capacity/RUN-2026-12-21.md'] },

    { title: 'Storage: what one message leaves on disk, and why', short: 'Bytes', tag: 'Numbers',
      show: ['api', 'carrier', 'disk', 'pg', 'ch'],
      focus: ['ch', 'disk', 'pg'], hot: ['ch'],
      stats: { path: 'crores 1 → 10', rate: '115 B a message', limit: { v: '~79 B stay for months', tone: 'bad' } },
      flows: [
        { path: ['api', 'ch'], kind: 'ok', n: 3, label: 'rows' },
        { path: ['carrier', 'api'], kind: 'dlr', n: 1, delay: 0.7 },
        { path: ['api', 'disk'], kind: 'ok', n: 1, delay: 1.1 },
      ],
      pills: [
        { at: 'ch', text: '+4.97 GB over 4 crore', icon: 'disk' },
        { at: 'pg', text: '~5 B: ledger, for good', icon: 'wallet', small: true },
      ],
      changed: [
        { sign: '+', text: 'messages 31, events 26, refs 18, log 16 B' },
        { sign: '+', text: 'ClickHouse’s own logs ~12 B, kept 3 days' },
        { sign: '~', text: '124 B replaces 82 B and 196 B figures' },
      ],
      body: ['Measured over four crores through the API (snapshots after crore 1 and after crore 5): ClickHouse’s volume grew <strong>4.97 GB, 124 bytes a message</strong>, every column compressed with ZSTD. What each part is, why it exists, how long it stays:',
        '<ul><li><code>messages</code> <b>31 B</b>: the message and its status, what customers and reports read. Kept 30–365 days by the tenant’s setting, 90 by default; from 13 May 2027 at least a year (DPDP)</li><li><code>message_events</code> <b>26 B</b>: every status change, behind timelines and campaign counts; 90 days</li></ul>',
        '<ul><li><code>message_refs</code> <b>23 B</b>: carrier ID → our message, so a receipt finds its message; 50 hours</li><li><code>server_log</code> <b>16 B</b>: one line per request, for support and audit; 365 days</li><li>ClickHouse’s own logs <b>~14 B</b>; 3 days</li></ul>',
        'The last ~6 B are parts waiting to merge; they come and go. Postgres adds about 6.2 B, the append-only wallet ledger, kept for good. Earlier figures were 82 B (message tables only), 196 B (one crore, unmerged parts included) and 124 B (four crores); 115 B over nine crores is the steadiest.'],
      idea: 'About 79 bytes a message stay for months: 73 in ClickHouse (the record of what was sent, its history, the request log) and 6 in the Postgres ledger. The rest leaves within hours or days.',
      refs: ['db/clickhouse/004_messages_retention_ceiling.sql', 'internal/store/retention.go::MessageTTLDays=365', 'internal/store/retention.go::LegalFloor', 'db/clickhouse/012_server_log.sql', 'db/clickhouse/013_server_log_one_year.sql', 'db/clickhouse/011_campaign_counts_and_refs.sql::EmbeddedRocksDB', 'deploy/clickhouse-limits.xml::query_log', 'db/clickhouse/015_zstd_codecs.sql', 'documentation/rcs-real-capacity/runs-airtel-2026-12-21/storage/after-crore-01.txt', 'documentation/rcs-real-capacity/runs-airtel-2026-12-21/storage/final-10crore.txt', 'documentation/rcs-real-capacity/storage-at-10-crore.md'] },

    { title: 'How long the disk lasts', short: 'Disk', tag: 'Case',
      show: ['api', 'disk', 'backup', 'pg', 'ch'],
      focus: ['disk', 'ch'], hot: ['disk'],
      stats: { path: 'production, 99 GB', rate: '56 GB free', limit: { v: '~5.4 days at 10 cr/day', tone: 'bad' } },
      flows: [
        { path: ['api', 'ch'], kind: 'ok', n: 3 },
        { path: ['api', 'disk'], kind: 'ok', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'disk', text: '+7.9 GB a day at 10 cr', icon: 'disk', warn: true },
        { at: 'ch', text: '~134 GB per crore/day', icon: 'layers', small: true },
        { at: 'backup', text: 'dumps on the same disk', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '+', text: '10 crore a day: 56 GB lasts ~5.4 days' },
        { sign: '+', text: 'Steady: ~134 GB per crore a day; ~213 from May 2027' },
        { sign: '~', text: 'The year of server log is half of it' },
      ],
      body: ['Production’s disk: 99 GB, <strong>56 GB free</strong> (read 21 Dec), shared with services that are not Relay’s. At 10 crore a day the bytes that stay add about <strong>7.9 GB a day</strong> (ClickHouse 7.3, the wallet ledger 0.6), and rolling data holds about 12 GB more: receipt keys, ClickHouse’s own logs, parts waiting to merge, the WAL and journals.',
        'The free 56 GB lasts <strong>about 5.4 days</strong>, 4.1 if 10 GB is kept free for merges (calculated).',
        'Kept to the end of their retention, each <strong>crore a day</strong> needs about <strong>134 GB</strong> after a year: 28 GB of messages and 23 GB of events at 90 days, 58 GB of server log at 365 days, 23 GB of ledger that never shrinks. From 13 May 2027 messages stay a year: about <strong>219 GB</strong> per crore a day (calculated).',
        'So 56 GB holds about 0.4 crore a day for good; a 200 GB disk about 1.5 now and 0.9 after May 2027; 10 crore a day needs 1.3 TB, 2.2 TB under the floor. The biggest lever is the server log: stop keeping successful request lines, or shorten its TTL by migration. The compact outcome store (built, not wired in) shrinks message rows, not the log.'],
      idea: 'On production, disk runs out before CPU does: in under a week at 10 crore a day, in about ten weeks at 1 crore a day.',
      refs: ['documentation/rcs-real-capacity/storage-at-10-crore.md', 'internal/api/logging.go::requestLogger', 'db/clickhouse/013_server_log_one_year.sql', 'internal/store/retention.go::PlanRetention', 'deploy/relay-backup.sh::BACKUP_RCLONE_TARGET', 'documentation/rcs-real-capacity/runs-airtel-2026-12-21/storage/final-10crore.txt', 'documentation/rcs-real-capacity/runs-airtel-2026-12-21/README.md'] },

    { title: 'Reliability: more cores do not make one box safe', short: 'Reliability', tag: 'Key idea',
      show: ['cust', 'api', 'carrier', 'disk', 'backup', 'pg', 'ch', 'standby'],
      focus: ['disk', 'backup', 'standby'], hot: ['standby'],
      stats: { path: 'one shared VPS', rate: '0 standby, 0 off-box', limit: { v: 'one of everything', tone: 'bad' } },
      flows: [
        { path: ['cust', 'api', 'carrier'], kind: 'msg', n: 2 },
        { path: ['api', 'disk'], kind: 'ok', n: 1, delay: 0.5, label: 'dumps' },
        { path: ['disk', 'backup'], kind: 'fail', n: 1, delay: 1, label: 'not set' },
        { path: ['api', 'standby'], kind: 'fail', n: 1, delay: 1.3 },
      ],
      pills: [
        { at: 'backup', text: 'RCLONE target unset', icon: 'x', warn: true },
        { at: 'standby', text: 'no second box', icon: 'server', small: true },
      ],
      changed: [
        { sign: '-', text: 'Shared host: other sites, apps, SMPP' },
        { sign: '-', text: 'Backups on the same disk; 14 nightly each' },
        { sign: '~', text: 'Each deploy restarts the only API' },
      ],
      body: ['Everything runs on one Hostinger VPS, and it is shared: other nginx sites, a second Postgres, a Next.js app and an SMPP service draw on the same 2 cores, memory and disk. A busy neighbour slows Relay; a full disk stops it.',
        'Backups exist but sit on the same disk: Postgres, ClickHouse and media dumps every night, 14 of each, in <code>/opt/relay-test/backups</code>. <code>BACKUP_RCLONE_TARGET</code>, which copies them off the box, was unset on 21 Dec. Lose the disk and the data and its backups go together.',
        'Every push to <code>main</code> deploys by restarting the only API, so webhooks see errors for a moment and binds drop. There is no second box: a host failure is an outage until a new one is built and restored.',
        'None of this changes with cores. The most reliable setup is about copies: backups off the box with a tested restore, a warm standby that can take over, and Relay on a host of its own.'],
      idea: '“Best” is about throughput; “most reliable” is about having a second copy of everything. A bigger box is still one box.',
      refs: ['deploy/relay-backup.sh::BACKUP_RCLONE_TARGET', 'deploy/relay-backup.timer', '.github/workflows/deploy.yml', 'deploy/docker-compose.yml::stop_grace_period'] },

    { title: 'Which setup is best, and which is most reliable', short: 'What to buy', tag: 'Insight',
      show: ['cust', 'api', 'carrier', 'cpu', 'ram', 'disk', 'backup', 'pg', 'ch', 'redis', 'standby'],
      focus: ['cpu', 'ram', 'disk', 'backup', 'standby'], hot: ['cpu'],
      stats: { path: '4 c / 16 GB / 1 TB', rate: 'MATRIX_TBD', limit: { v: '+ standby, off-box', tone: 'good' } },
      flows: [
        { path: ['cust', 'api', 'carrier'], kind: 'msg', n: 3 },
        { path: ['api', 'disk', 'backup'], kind: 'ok', n: 1, delay: 0.6, label: 'off-box' },
        { path: ['api', 'standby'], kind: 'ok', n: 1, delay: 1, label: 'warm copy' },
      ],
      pills: [
        { at: 'cpu', text: '4 cores: headroom', icon: 'cpu' },
        { at: 'standby', text: 'same size, warm', icon: 'server', small: true },
        { at: 'disk', text: '≥ 1 TB data disk', icon: 'disk', small: true },
      ],
      changed: [
        { sign: '+', text: 'Best value: 4 cores, 16 GB, ≥ 1 TB, dedicated' },
        { sign: '+', text: 'Most reliable: plus off-box backups and a standby' },
        { sign: '~', text: '6–8 cores: wait for the matrix (MATRIX_TBD)' },
      ],
      body: ['<strong>Recommendation: 4 cores, 16 GB and a separate data disk of at least 1 TB, dedicated to Relay</strong>, plus off-box backups and a warm standby.',
        'Measured reasons: 2 cores run at 91–98% to carry about 2,000 API sends a second, leaving nothing for a busy hour; the 4-core twin settled 4,252 a second with a third idle; 8 GB shared leaves about 4.8 GB free; 56 GB of disk lasts about 5.4 days at 10 crore a day, and 90-day retention at that volume stands near 727 GB (computed from measured bytes).',
        'What the matrix decides: how much 4 cores add (4 c / 16 GB: MATRIX_TBD API sends/s, MATRIX_TBD settled/s); whether 16 GB adds speed or only safety (4 c / 8 GB: MATRIX_TBD); whether 6 or 8 cores add anything the Mac can measure (MATRIX_TBD). If they add little, a second box beats a bigger one (our judgement).',
        '<strong>Most reliable</strong> is not the biggest box but two: a standby the same size, backups copied off the box every night with a restore tested, deploys frozen in sending hours. Against Airtel’s 40 a second per ID, even 2 cores carry about 50 times the pipe: cores buy headroom, copies buy survival.'],
      idea: 'Buy 4 cores and 16 GB for headroom, disk for retention, and a second box for reliability. Cores beyond 4 wait for the matrix and a rented server.',
      refs: ['documentation/rcs-real-capacity/runs-airtel-2026-12-21/README.md', 'documentation/rcs-real-capacity/storage-at-10-crore.md', 'documentation/rcs-real-capacity/REPORT.md', 'deploy/relay-backup.sh::BACKUP_RCLONE_TARGET', 'deploy/docker-compose.yml', 'internal/connector/rcs_limiter.go::DefaultRCSRate'] },
  ],
});
