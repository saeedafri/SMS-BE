/* Chapter: Bulk and scale.
   Text is the fact-checked text of the flat course this was converted from; the scenes are laid
   out for the isometric floor described in CONTRACT.md (screen x grows with gx - gy, screen y
   with gx + gy). */

/* ------------------------------------------------------------------ */
/* 1. Campaigns                                                        */
/* ------------------------------------------------------------------ */
/* Floor layout. Three rows, each at one screen height, columns 5 tiles apart in screen x
   (gx - gy = -12.5 … 12.5), so every block has clear floor around it for its callouts.
     back  (gx+gy = 2)   sched [-0.25,2.25]   crowd [2.25,-0.25]
     main  (gx+gy = 12)  dashboard → api → runner → pages → binds → carrier [13,-1]
     front (gx+gy = 21)  boot [8,13]   pg [10.5,10.5]   ch [13,8]
   Main-row wires bow behind the blocks; the page's hold and rows leave by one trunk on its right;
   lane "2 in flight" lies in front of the binds-to-operator wire. */
RELAY.lesson({
  id: 'campaigns', chapter: 'scale', order: 1, title: 'Campaigns', minutes: 10, level: 'Intermediate',
  summary: 'How a campaign to a whole list is estimated, scheduled and sent in pages, and how it stops, crashes and resumes.',
  learn: [
    { text: 'How a campaign is created, estimated and scheduled', at: 1 },
    { text: 'Why pages of 500, and what one page does', at: 4 },
    { text: 'How pause and cancel stop a running campaign', at: 6 },
    { text: 'How a crashed campaign resumes, and what a crash can cost', at: 7 },
  ],
  stats: [
    { id: 'slots', label: 'Runner slots', icon: 'cpu' },
    { id: 'page', label: 'Page', icon: 'layers' },
    { id: 'inflight', label: 'Pages in flight', icon: 'send' },
    { id: 'status', label: 'Campaign', icon: 'list' },
  ],

  scene: {
    label: 'Campaign fan-out',
    nodes: [
      { id: 'browser', kind: 'block', at: [-0.25, 12.25], tone: 'slate', icon: 'globe', label: 'Dashboard', sub: 'customer', size: 1.4, height: 0.8 },
      { id: 'api', kind: 'block', at: [2.25, 9.75], tone: 'blue', icon: 'send', label: 'CreateCampaign', sub: 'estimate' },
      { id: 'sched', kind: 'block', at: [-0.25, 2.25], tone: 'blue', icon: 'clock', label: 'Scheduler', sub: 'every 30 s', size: 1.6, height: 0.9 },
      { id: 'runner', kind: 'block', at: [4.75, 7.25], tone: 'blue', icon: 'cpu', label: 'Runner', sub: '32 slots' },
      { id: 'boot', kind: 'block', at: [8, 13], tone: 'slate', icon: 'refresh', label: 'Resume', sub: 'boot, 15 min', size: 1.6, height: 0.8 },
      { id: 'crowd', kind: 'crowd', at: [2.25, -0.25], tone: 'mint', label: 'Audience', sub: 'lakhs of contacts', count: 12 },
      { id: 'pages', kind: 'block', at: [7.25, 4.75], tone: 'mint', icon: 'layers', label: 'Page of 500', sub: 'prepareBatch' },
      { id: 'smpp', kind: 'block', at: [9.75, 2.25], tone: 'blue', icon: 'plug', label: 'SMPP binds', sub: 'operator TPS' },
      { id: 'carrier', kind: 'tower', at: [13, -1], tone: 'orange', label: 'Operator', sub: 'SMSC' },
      { id: 'pg', kind: 'db', at: [10.5, 10.5], tone: 'violet', icon: 'wallet', label: 'Postgres', sub: 'holds, cursor' },
      { id: 'ch', kind: 'db', at: [13, 8], tone: 'orange', icon: 'database', label: 'ClickHouse', sub: 'queued rows' },
    ],
    wires: [
      { id: 'w-browser-api', from: 'browser', to: 'api', via: [[-0.25, 9.75]] },
      { id: 'w-api-runner', from: 'api', to: 'runner', via: [[2.25, 7.25]] },
      { id: 'w-sched-runner', from: 'sched', to: 'runner', via: [[-0.25, 7.25]] },
      { id: 'w-boot-runner', from: 'boot', to: 'runner', via: [[8, 7.25]], dash: true },
      { id: 'w-runner-pages', from: 'runner', to: 'pages', via: [[4.75, 4.75]] },
      { id: 'w-crowd-pages', from: 'crowd', to: 'pages', via: [[7.25, -0.25]] },
      { id: 'w-pages-smpp', from: 'pages', to: 'smpp', via: [[7.25, 2.25]] },
      { id: 'w-smpp-carrier', from: 'smpp', to: 'carrier', via: [[13, 2.25]] },
      { id: 'w-pages-pg', from: 'pages', to: 'pg', via: [[10.5, 4.75]] },
      { id: 'w-pages-ch', from: 'pages', to: 'ch', via: [[13, 4.75]] },
    ],
    lanes: [
      { id: 'inflight', from: [11, 3.05], to: [13.3, 3.05], label: '2 in flight' },
    ],
  },

  steps: [
    { title: 'A whole list in one click', short: 'The job', tag: 'Problem',
      show: ['browser', 'api', 'runner', 'crowd', 'pages', 'smpp', 'carrier'],
      focus: ['browser', 'crowd', 'carrier'],
      stats: { slots: '?', page: '?', inflight: '?', status: 'draft' },
      flows: [{ path: ['browser', 'api', 'runner', 'pages', 'smpp', 'carrier'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'crowd', text: 'a list of lakhs', icon: 'users' },
        { at: 'carrier', text: 'most of a day', icon: 'clock', warn: true },
      ],
      changed: [
        { sign: '+', text: 'One template to a list of lakhs' },
        { sign: '+', text: 'Ten tenants’ campaigns due at nine' },
      ],
      body: ['A tenant sends one template to a list of lakhs. “Three crore recipients at the rate an operator allows is most of a day”: no request lives that long, and ten tenants’ campaigns due at nine must go out side by side.',
        'Every recipient must pass the same checks as a single API send, the wallet must never be overdrawn, and nobody may get the message twice, even across a crash.'] },

    { title: 'Create, estimate, schedule', short: 'Create', tag: 'How it works',
      show: ['browser', 'api', 'sched', 'runner', 'crowd', 'pages', 'smpp', 'carrier'],
      focus: ['browser', 'api', 'sched'], hot: ['api'],
      stats: { status: 'scheduled' },
      flows: [
        { path: ['browser', 'api'], kind: 'msg', n: 1, once: true },
        { path: ['sched', 'runner'], kind: 'msg', n: 1, delay: 1.2 },
      ],
      pills: [
        { at: 'sched', text: 'every 30 s, ≤ 100', icon: 'clock' },
        { at: 'api', text: 'estimate assumes RCS', icon: 'chart', warn: true },
      ],
      changed: [
        { sign: '+', text: 'CreateCampaign stores it' },
        { sign: '+', text: 'EstimateCampaign quotes a cost range' },
        { sign: '~', text: 'Promotional sends wait for promo hours' },
      ],
      body: ['<code>CreateCampaign</code> stores it. <code>EstimateCampaign</code> quotes recipients, segments and a cost range using the same leg rule as the send, but assumes every handset can take RCS and render it. Reachability, rich content, gate refusals, the wallet and consent can all change what is actually sent.',
        'A scheduled campaign is launched by <code>LaunchDueCampaigns</code>, every 30 seconds, up to 100 per tick. A promotional one set outside its country’s promotional hours is held until they open.'],
      refs: ['internal/api/campaigns.go::Server.CreateCampaign', 'internal/sending/campaign.go::Service.EstimateCampaign', 'internal/sending/campaign.go::Service.splitAudience', 'internal/api/campaign_scheduler.go::Server.LaunchDueCampaigns', 'internal/store/campaigns.go::DueScheduledCampaigns'] },

    { title: 'Up to 32 campaigns at once', short: 'Runner', tag: 'How it works',
      show: ['browser', 'api', 'sched', 'runner', 'boot', 'crowd', 'pages', 'smpp', 'carrier'],
      focus: ['api', 'sched', 'runner'], hot: ['runner'],
      stats: { slots: '32' },
      flows: [
        { path: ['api', 'runner'], kind: 'msg', n: 2 },
        { path: ['sched', 'runner'], kind: 'msg', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'runner', text: 'the rest wait, queued', icon: 'hourglass' },
        { at: 'boot', text: 'sweep resumes it', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'One goroutine per campaign, up to 32' },
        { sign: '~', text: 'The rest wait their turn, still queued' },
        { sign: '~', text: 'A panic is recovered; the sweep resumes' },
      ],
      body: ['The runner gives each campaign its own goroutine, up to <code>CAMPAIGN_CONCURRENCY</code> (default 32) at once; the rest wait their turn, still queued. A campaign already running in this process is not started twice.',
        'A panic in one fan-out is recovered so it cannot take the process down. That campaign stays sending, and the sweep resumes it from its cursor.'],
      refs: ['internal/api/campaign_runner.go::Server.StartCampaignRunner', 'internal/api/campaign_runner.go::Server.launchInBackground', 'internal/platform/config/config.go::CampaignConcurrency'] },

    { title: 'Resolve once, spend down', short: 'Set-up', tag: 'How it works',
      show: ['browser', 'api', 'sched', 'runner', 'boot', 'crowd', 'pages', 'smpp', 'carrier', 'pg', 'ch'],
      focus: ['runner', 'pages', 'pg'], hot: ['runner'],
      stats: { status: 'sending' },
      flows: [{ path: ['runner', 'pages', 'pg'], kind: 'ok', n: 1, once: true }],
      pills: [
        { at: 'runner', text: 'resolved once per leg', icon: 'check' },
        { at: 'runner', text: 'one running balance', icon: 'wallet' },
        { at: 'api', text: 'per message: ~68/s', icon: 'gauge', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Sender, template, rate: once per leg' },
        { sign: '~', text: 'One balance per currency, both legs' },
        { sign: '+', text: 'Daily allowance spent down page by page' },
      ],
      body: ['<code>LaunchCampaign</code> resolves the sender, template, rate and tenant status once per leg. Doing it per message “cost eight Postgres round trips per recipient and capped throughput at roughly 68 messages/second.”',
        'It keeps one running wallet balance per currency, shared by both legs: when each leg had its own copy, each believed it had the whole wallet. The day’s send allowance is read once and spent down page by page too. Then the campaign is marked sending.'],
      refs: ['internal/sending/campaign.go::Service.LaunchCampaign', 'internal/sending/legs.go::Service.resolveLeg', 'internal/store/send_cap.go::ReadSendAllowance', 'internal/store/campaigns.go::MarkCampaignSending'] },

    { title: 'Pages of 500', short: 'Pages', tag: 'Key idea',
      show: ['browser', 'api', 'sched', 'runner', 'boot', 'crowd', 'pages', 'smpp', 'carrier', 'pg', 'ch'],
      focus: ['crowd', 'pages', 'pg', 'ch'], hot: ['pages'],
      stats: { page: '500' },
      flows: [
        { path: ['crowd', 'pages'], kind: 'msg', n: 1, once: true, label: '500 after the cursor' },
        { path: ['pages', 'pg'], kind: 'money', n: 1, once: true, delay: 1.0, label: 'hold first' },
        { path: ['pages', 'ch'], kind: 'ok', n: 2, delay: 1.8, label: 'then rows' },
      ],
      pills: [
        { at: 'crowd', text: '500 after the cursor', icon: 'list' },
        { at: [4.84, 2.36], text: 'same gate per recipient', icon: 'filter' },
        { at: [12.01, 11.55], text: 'hold in pending_holds', icon: 'wallet' },
      ],
      changed: [
        { sign: '+', text: 'Contacts read 500 after the cursor' },
        { sign: '+', text: 'One suppression query, one hold a page' },
        { sign: '~', text: 'Hold and pending_holds row commit together' },
      ],
      body: ['Contacts are read 500 at a time after the saved cursor. For each page, <code>prepareBatch</code> runs one suppression query, the same send gate for every recipient, then commits one wallet hold for the page, then writes the rows as queued. Send caps and legs are applied per page.',
        'A crash can catch up to three prepared pages per leg. The hold commits with a <code>pending_holds</code> row naming its messages, cleared once the rows land. If they never do, the resumed campaign or the reconciler’s 15-minute sweep, 10–25 minutes later, releases the missing messages’ money, each at most once.'],
      idea: 'Batching changes how many round trips the checks cost, never what is checked.',
      refs: ['internal/sending/batch.go::batchSize=500', 'internal/sending/batch.go::Service.prepareBatch', 'internal/store/holds.go::HoldPage', 'internal/sending/holds.go::UnrecordedHoldAge=10 * time.Minute', 'internal/sending/cap_cut.go::chooseUnderCap', 'internal/store/audience.go::ListContactsAfter'] },

    { title: 'Two pages in flight', short: 'Pipeline', tag: 'How it works',
      show: ['browser', 'api', 'sched', 'runner', 'boot', 'crowd', 'pages', 'smpp', 'carrier', 'pg', 'ch', 'inflight'],
      focus: ['pages', 'smpp', 'carrier', 'inflight', 'pg', 'ch'], hot: ['smpp'],
      stats: { inflight: '2' },
      flows: [
        { path: ['pages', 'smpp', 'carrier'], kind: 'msg', n: 4 },
        { path: ['pages', 'pg'], kind: 'ok', n: 1, delay: 1, label: 'cursor' },
      ],
      pills: [
        { at: [12.01, 11.55], text: 'cursor saved early', icon: 'clock' },
        { at: [14.51, 9.05], text: 'crash: refunded at 48 h', icon: 'coin', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Next page prepared while one is out' },
        { sign: '~', text: 'Cursor saved before the operator answers' },
        { sign: '~', text: 'Outcome rows written in the background' },
      ],
      body: ['Without a send cap or a drip, a page goes to the operator while the next is prepared, up to two at once. With a 30 ms operator (the only condition the commit records) one run went from 5,669 to 6,028 messages a second.',
        'The cursor is saved as soon as a page is prepared and queued, possibly before it reaches the operator, and outcome rows are written afterwards in the background. A crash before they land leaves sent messages queued: their receipts find no match, and they are refunded after 48 hours even if delivered.'],
      refs: ['internal/sending/campaign.go::pagesInFlight=2', 'internal/sending/campaign.go::pagePipeline', 'internal/store/campaigns.go::SaveDispatchCursor', 'internal/sending/batch.go::Service.writeOutcomesLater', 'internal/sending/reconciler.go::DefaultValidityWindow=48 * time.Hour'] },

    { title: 'Pause or cancel mid-run', short: 'Pause', tag: 'Case',
      show: ['browser', 'api', 'sched', 'runner', 'boot', 'crowd', 'pages', 'smpp', 'carrier', 'pg', 'ch', 'inflight'],
      focus: ['browser', 'runner', 'pages', 'pg', 'smpp'], hot: ['runner'],
      stats: { status: { v: 'paused', tone: 'bad' } },
      flows: [
        { path: ['pages', 'smpp'], kind: 'msg', n: 1, once: true },
        { path: ['pages', 'pg'], kind: 'ok', n: 1, once: true, delay: 1, label: 'cursor saved' },
      ],
      pills: [
        { at: 'runner', text: 'checked between pages', icon: 'filter' },
        { at: [12.01, 11.55], text: 'cursor saved', icon: 'check' },
        { at: [8.84, -1, 0.16], text: '≤ 2 pages still go', icon: 'send', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Status read before every page' },
        { sign: '~', text: 'Paused: cursor saved, the loop stops' },
        { sign: '~', text: 'Pages already handed over still go' },
      ],
      body: ['Before each page the loop reads the campaign’s status: one indexed read per 500 recipients. Paused or cancelled, it saves the cursor and stops, and the status it finds is left alone.',
        'Up to two pages already prepared may still go out after the pause, because a page handed over cannot be recalled. A shutdown stops the same way, leaving the campaign sending with its cursor for the next process.'],
      refs: ['internal/sending/campaign.go::Service.LaunchCampaign', 'internal/store/campaigns.go::SaveDispatchCursor', 'internal/api/campaign_runner.go::Server.StopCampaignRunner', 'internal/sending/campaign.go::pagesInFlight=2', 'internal/sending/batch.go::batchSize=500'] },

    { title: 'Crash, then resume', short: 'Resume', tag: 'Case',
      show: ['browser', 'api', 'sched', 'runner', 'boot', 'crowd', 'pages', 'smpp', 'carrier', 'pg', 'ch', 'inflight'],
      focus: ['boot', 'runner', 'pages', 'ch'], hot: ['boot'],
      stats: { status: 'sending (resumed)' },
      flows: [
        { path: ['boot', 'runner', 'pages'], kind: 'msg', n: 1 },
        { path: ['pages', 'ch'], kind: 'msg', n: 1, delay: 1.4, label: 'already messaged?' },
      ],
      pills: [
        { at: 'boot', text: 'up to 1,000 per query', icon: 'refresh' },
        { at: [14.51, 9.05], text: 'since SendStartedAt', icon: 'search' },
        { at: [2.84, 4.36], text: 'old hold released first', icon: 'coin' },
      ],
      changed: [
        { sign: '+', text: 'Boot restarts campaigns left sending' },
        { sign: '~', text: 'notYetMessaged drops anyone with a row' },
        { sign: '~', text: 'No ClickHouse: the 15-minute sweep' },
      ],
      body: ['At boot <code>ResumeOrphanedCampaigns</code> restarts campaigns left sending or never started, up to 1,000 per query. It needs ClickHouse; without it they wait for the 15-minute sweep, which also resumes campaigns with no progress for 15 minutes.',
        'On resume the page after the cursor is read again, and <code>notYetMessaged</code> drops anyone with a message row from this run. Nobody gets the message twice; someone may be left unsent. The crashed page’s pending hold is resolved first, so a page sent again is paid for once.'],
      refs: ['internal/api/campaign_runner.go::Server.ResumeOrphanedCampaigns', 'internal/sending/holds.go::Service.releaseCampaignHolds', 'internal/sending/campaign.go::Service.notYetMessaged', 'internal/store/message_writer.go::AlreadyMessaged', 'internal/sending/campaign_reconcile.go::ReconcileStuckCampaigns', 'internal/sending/campaign_reconcile.go::StuckCampaignWindow=15 * time.Minute'] },

    { title: 'A campaign, end to end', short: 'Summary', tag: 'Key idea',
      show: ['browser', 'api', 'sched', 'runner', 'boot', 'crowd', 'pages', 'smpp', 'carrier', 'pg', 'ch', 'inflight'],
      focus: ['api', 'sched', 'runner', 'crowd', 'pages', 'smpp', 'carrier', 'pg', 'ch', 'inflight'], hot: ['pages'],
      stats: { status: { v: 'sent', tone: 'good' } },
      flows: [
        { path: ['runner', 'pages', 'smpp', 'carrier'], kind: 'msg', n: 3 },
        { path: ['pages', 'pg'], kind: 'money', n: 1, delay: 0.6 },
      ],
      pills: [
        { at: 'runner', text: '32 side by side', icon: 'cpu' },
        { at: [4.84, 2.36], text: 'one hold, then rows', icon: 'wallet' },
        { at: 'boot', text: 'nobody gets it twice', icon: 'check', tone: 'green' },
      ],
      changed: [
        { sign: '~', text: 'Same gate per recipient, one hold a page' },
        { sign: '~', text: 'Two pages wait on the operator' },
        { sign: '~', text: 'Resume skips anyone already messaged' },
      ],
      body: ['<ul><li>Up to 32 campaigns run side by side in the background.</li><li>Each page of 500 passes the same gate and takes one hold, before its rows.</li><li>Two pages can wait on the operator at once.</li><li>A resume skips anyone already messaged, so nobody gets it twice, and releases a crashed page’s hold, so nobody pays twice.</li></ul>'],
      refs: ['internal/sending/batch.go::batchSize=500', 'internal/sending/campaign.go::pagesInFlight=2'] },
  ],
});

/* ------------------------------------------------------------------ */
/* 2. Journeys                                                         */
/* ------------------------------------------------------------------ */
/* Floor layout, the same lattice as campaigns:
     back      trigger list crowd [-0.5,4.5] · lane "send, send, wait"
     main      tick → enrol → claim → step → sendstep → carrier [13,-1]
     front     lane "5 min lease" · pg [10.5,10.5] · outcome [13,8]
   The steps of a journey are a lane: a contact runs the sends in a row and stops at a wait. */
RELAY.lesson({
  id: 'journeys', chapter: 'scale', order: 2, title: 'Journeys', minutes: 6, level: 'Intermediate',
  summary: 'How a journey enrols contacts and walks each one through wait and send steps, every 30 seconds, with leases instead of locks held open.',
  learn: [
    { text: 'What runs a journey and how often', at: 1 },
    { text: 'How a lease stops two cycles taking the same contact', at: 3 },
    { text: 'How a send step compares with a campaign page', at: 5 },
    { text: 'What each step outcome does to the contact', at: 6 },
  ],
  stats: [
    { id: 'cycle', label: 'Cycle', icon: 'refresh' },
    { id: 'lease', label: 'Lease', icon: 'lock' },
    { id: 'step', label: 'Step', icon: 'list' },
    { id: 'next', label: 'Next run', icon: 'hourglass' },
  ],

  scene: {
    label: 'The journey engine',
    nodes: [
      { id: 'tick', kind: 'block', at: [-0.25, 12.25], tone: 'blue', icon: 'clock', label: 'RunJourneys', sub: 'every 30 s' },
      { id: 'crowd', kind: 'crowd', at: [-0.5, 4.5], tone: 'mint', label: 'Trigger list', sub: 'contacts join', count: 10 },
      { id: 'enrol', kind: 'block', at: [2.25, 9.75], tone: 'blue', icon: 'users', label: 'EnrollJourney', sub: 'trigger list' },
      { id: 'pg', kind: 'db', at: [10.5, 10.5], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'enrolments' },
      { id: 'claim', kind: 'block', at: [4.75, 7.25], tone: 'mint', icon: 'lock', label: 'ClaimDue\nEnrollments', sub: '200 a page' },
      { id: 'step', kind: 'block', at: [7.25, 4.75], tone: 'mint', icon: 'route', label: 'Next step', sub: 'wait or send' },
      { id: 'sendstep', kind: 'block', at: [9.75, 2.25], tone: 'blue', icon: 'send', label: 'SendJourney\nStep', sub: 'one recipient' },
      { id: 'carrier', kind: 'tower', at: [13, -1], tone: 'orange', label: 'Operator', sub: 'SMSC' },
      { id: 'outcome', kind: 'block', at: [13, 8], tone: 'slate', icon: 'check', label: 'Outcome', sub: 'sent, held…', size: 1.6, height: 0.8 },
    ],
    wires: [
      { id: 'w-tick-enrol', from: 'tick', to: 'enrol', via: [[-0.25, 9.75]] },
      { id: 'w-tick-pg', from: 'tick', to: 'pg', via: [[10.5, 12.25]] },
      { id: 'w-crowd-enrol', from: 'crowd', to: 'enrol', via: [[2.25, 4.5]] },
      { id: 'w-enrol-claim', from: 'enrol', to: 'claim', via: [[2.25, 7.25]] },
      { id: 'w-claim-pg', from: 'claim', to: 'pg', via: [[10.5, 7.25]] },
      { id: 'w-claim-step', from: 'claim', to: 'step', via: [[4.75, 4.75]] },
      { id: 'w-step-sendstep', from: 'step', to: 'sendstep', via: [[7.25, 2.25]] },
      { id: 'w-sendstep-carrier', from: 'sendstep', to: 'carrier', via: [[13, 2.25]] },
      { id: 'w-sendstep-outcome', from: 'sendstep', to: 'outcome', via: [[13, 2.25]] },
    ],
    lanes: [
      { id: 'steps', from: [3, 0.3], to: [6.4, 0.3], label: 'send, send, wait' },
      { id: 'lease', from: [8, 8.6], to: [8, 11.4], label: '5 min lease' },
    ],
  },

  steps: [
    { title: 'Messages over days, one person at a time', short: 'The job', tag: 'Problem',
      show: ['tick', 'crowd', 'step', 'sendstep', 'carrier', 'steps'],
      focus: ['crowd', 'step', 'sendstep', 'steps'],
      stats: { cycle: '?', lease: '?', step: '?', next: '?' },
      flows: [{ path: ['step', 'sendstep', 'carrier'], kind: 'msg', n: 1, once: true }],
      pills: [
        { at: [4.84, 2.36], text: 'welcome, wait 3 days', icon: 'hourglass' },
        { at: 'crowd', text: 'contacts keep joining', icon: 'users' },
      ],
      changed: [
        { sign: '+', text: 'A welcome now, a reminder in three days' },
        { sign: '+', text: 'Each contact moves at their own pace' },
      ],
      body: ['A journey sends a welcome now, waits three days, then sends a reminder. Every contact moves at their own pace, and contacts keep joining as the trigger list grows.',
        'Nothing runs continuously per contact, so something has to wake up, find who is due, and move each of them forward to their next wait.'] },

    { title: 'A cycle every 30 seconds', short: 'Cycle', tag: 'How it works',
      show: ['tick', 'crowd', 'enrol', 'claim', 'pg', 'step', 'sendstep', 'carrier', 'steps'],
      focus: ['tick', 'pg'], hot: ['tick'],
      stats: { cycle: '30 s' },
      flows: [{ path: ['tick', 'pg'], kind: 'msg', n: 1 }],
      pills: [
        { at: [-1, 11.02, 1.41], text: 'supervised, every 30 s', icon: 'refresh' },
        { at: 'pg', text: 'active journeys only', icon: 'filter' },
      ],
      changed: [
        { sign: '+', text: 'RunJourneys: a supervised 30 s loop' },
        { sign: '~', text: 'Paused journey: nobody joins or moves' },
      ],
      body: ['<code>RunJourneys</code> is a supervised loop that runs every 30 seconds. It lists the active journeys across tenants and runs each in turn.',
        'Only active journeys move. Pausing one freezes it: nobody new joins and nobody in flight advances. On resume each contact carries on where they were, and a wait that ran out meanwhile ends on the first cycle.'],
      refs: ['internal/api/journey_engine.go::Server.RunJourneys', 'internal/store/journey_enrollments.go::ActiveJourneys', 'cmd/control-api/main.go::run'] },

    { title: 'Enrolment', short: 'Enrol', tag: 'How it works',
      show: ['tick', 'crowd', 'enrol', 'claim', 'pg', 'step', 'sendstep', 'carrier', 'steps'],
      focus: ['tick', 'crowd', 'enrol'], hot: ['enrol'],
      flows: [
        { path: ['crowd', 'enrol'], kind: 'msg', n: 2 },
        { path: ['tick', 'enrol', 'claim'], kind: 'ok', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: [-0.5, 7.7], text: 'list entry: every cycle', icon: 'refresh' },
        { at: 'crowd', text: 'added later, picked up', icon: 'users' },
        { at: [3.97, 10.63], text: 'scheduled: swept once', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'EnrollJourney enrols the trigger list' },
        { sign: '~', text: 'List entry: checked on every cycle' },
        { sign: '~', text: 'Scheduled: once, marked swept' },
      ],
      body: ['<code>EnrollJourney</code> enrols the journey’s trigger list. A list-entry journey enrols whoever is on the list and not yet enrolled, on every cycle, which is how a contact added tomorrow is picked up tomorrow.',
        'A scheduled journey enrols the list once, at its start time, and marks itself swept in the same transaction so no later cycle sweeps it again.'],
      refs: ['internal/store/journey_enrollments.go::EnrollJourney'] },

    { title: 'Claim with a lease', short: 'Lease', tag: 'Key idea',
      show: ['tick', 'crowd', 'enrol', 'claim', 'pg', 'step', 'sendstep', 'carrier', 'steps', 'lease'],
      focus: ['pg', 'claim', 'lease'], hot: ['claim'],
      stats: { lease: '5 min', next: 'now + 5 min' },
      flows: [{ path: ['claim', 'pg'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'claim', text: 'SKIP LOCKED', icon: 'lock' },
        { at: 'pg', text: 'next run: +5 min', icon: 'clock' },
        { at: 'step', text: 'until a page is short', icon: 'layers', small: true },
      ],
      changed: [
        { sign: '+', text: 'Up to 200 due enrolments claimed' },
        { sign: '~', text: 'Next run time pushed 5 minutes out' },
        { sign: '~', text: 'Process dies: due again at lease end' },
      ],
      body: ['<code>ClaimDueEnrollments</code> takes up to 200 active enrolments that are due and pushes each one’s next run time 5 minutes out. A second worker passes over them, and <code>SKIP LOCKED</code> keeps two claimers off the same rows.',
        'The lease is also the recovery: if the process dies holding a contact, the contact becomes due again when the lease runs out. The engine keeps claiming pages of 200 until a page comes back short.'],
      idea: 'No lock is held while a message is sent. The lease time does the job a lock would.',
      refs: ['internal/store/journey_enrollments.go::ClaimDueEnrollments', 'internal/api/journey_engine.go::journeyLease=5 * time.Minute', 'internal/api/journey_engine.go::journeyPage=200'] },

    { title: 'Wait steps and send steps', short: 'Steps', tag: 'How it works',
      show: ['tick', 'crowd', 'enrol', 'claim', 'pg', 'step', 'sendstep', 'carrier', 'steps', 'lease'],
      focus: ['claim', 'step', 'sendstep', 'steps'], hot: ['step'],
      stats: { step: 'send, send, wait' },
      flows: [
        { path: ['claim', 'step', 'sendstep'], kind: 'msg', n: 1 },
        { path: ['step', 'claim'], kind: 'ok', n: 1, delay: 2.4, label: 'due again' },
      ],
      pills: [
        { at: [4.84, 2.36], text: 'runs to the next wait', icon: 'route' },
        { at: [8.9, 5.7], text: 'unreadable: skipped', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Steps are JSON: a wait or a send' },
        { sign: '~', text: 'Sends run in a row until a wait' },
        { sign: '~', text: 'Position saved after every step' },
      ],
      body: ['A journey’s steps are JSON: a <b>wait</b> with a number of minutes, or a <b>send</b> with a sender and a template. <code>advanceEnrollment</code> runs every send step in a row until it reaches a wait or the end, saving the contact’s position after each step.',
        'A wait sets the next run time; when it comes due, the contact moves on. A step the engine cannot read is skipped and logged rather than holding everyone behind it. Past the last step the contact is completed.'],
      refs: ['internal/api/journey_engine.go::Server.advanceEnrollment', 'internal/store/journey_enrollments.go::SaveEnrollment'] },

    { title: 'A send step is a one-recipient page', short: 'Send', tag: 'Key idea',
      show: ['tick', 'crowd', 'enrol', 'claim', 'pg', 'step', 'sendstep', 'carrier', 'outcome', 'steps', 'lease'],
      focus: ['step', 'sendstep', 'carrier'], hot: ['sendstep'],
      stats: { step: 'send' },
      flows: [{ path: ['step', 'sendstep', 'carrier'], kind: 'msg', n: 2 }],
      pills: [
        { at: [11.25, 4.14], text: 'same gate, hold, ceiling', icon: 'filter' },
        { at: 'carrier', text: 'no fallback leg', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'The campaign pipeline, one recipient' },
        { sign: '-', text: 'No share cap and no fallback leg' },
        { sign: '-', text: 'No RCS reachability split' },
      ],
      body: ['<code>SendJourneyStep</code> goes through the campaign pipeline with one recipient: the same leg resolution, audience rule, gate, pricing, wallet hold and daily ceiling. “A journey step is not a second way to send.”',
        'Today it differs from a campaign page in three ways: the share cap is not applied, there is no fallback leg, and there is no RCS reachability split.'],
      refs: ['internal/sending/journey.go::Service.SendJourneyStep', 'internal/sending/batch.go::Service.SendBatch'] },

    { title: 'Four outcomes', short: 'Outcomes', tag: 'How it works',
      show: ['tick', 'crowd', 'enrol', 'claim', 'pg', 'step', 'sendstep', 'carrier', 'outcome', 'steps', 'lease'],
      focus: ['sendstep', 'outcome'], hot: ['outcome'],
      stats: { next: 'next step' },
      flows: [{ path: ['sendstep', 'outcome'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'outcome', text: 'held: again in 1 h', icon: 'hourglass' },
        { at: [7.93, -0.73], text: 'other failure: 5 min', icon: 'refresh', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Sent, suppressed, skipped or held' },
        { sign: '~', text: 'Held: tried again in an hour' },
        { sign: '~', text: 'Any other failure: retried in 5 minutes' },
      ],
      body: ['<ul><li><b>Sent</b>: the message passed the gate or was refused with a reason; on to the next step.</li><li><b>Suppressed</b>: the contact is suppressed on this channel and leaves the journey.</li><li><b>Skipped</b>: no opt-in or address on this channel, or a missing value; nothing charged, on to the next step.</li><li><b>Held</b>: the tenant’s daily ceiling is spent; tried again in an hour.</li></ul>',
        'Any other failure, such as a missing rate or an unreachable database, retries the contact in 5 minutes.'],
      refs: ['internal/sending/journey.go::JourneyHeld', 'internal/sending/journey.go::JourneySuppressed', 'internal/api/journey_engine.go::journeyHold=time.Hour', 'internal/api/journey_engine.go::journeyRetry=5 * time.Minute'] },

    { title: 'A crash between send and save', short: 'Crash', tag: 'Case',
      show: ['tick', 'crowd', 'enrol', 'claim', 'pg', 'step', 'sendstep', 'carrier', 'outcome', 'steps', 'lease'],
      focus: ['claim', 'sendstep', 'pg', 'lease'], hot: ['sendstep'],
      stats: { next: { v: 'lease ends: 5 min', tone: 'bad' } },
      flows: [{ path: ['step', 'sendstep', 'carrier'], kind: 'msg', n: 2, once: true }],
      pills: [
        { at: [11.43, 3.95], text: 'process dies here', icon: 'x', warn: true },
        { at: 'pg', text: 'message id saved first', icon: 'database' },
        { at: 'claim', text: 'found: not sent again', icon: 'check', tone: 'green' },
      ],
      changed: [
        { sign: '+', text: 'Message id written down before the send' },
        { sign: '+', text: 'Lease ends: look for that message first' },
        { sign: '~', text: 'Found: step done, never sent twice' },
      ],
      body: ['Before a send step, the engine saves the id its message will carry and when it began. If the process dies part-way, the lease runs out and the next cycle finds that id still written down.',
        'It looks the message up first: found, the step went out (or was refused at the gate, or was recorded but never handed over, which expires and is refunded) and the contact moves on; missing, it is sent. The same check covers an error after a send, retried in 5 minutes.'],
      refs: ['internal/api/journey_engine.go::Server.advanceEnrollment', 'internal/sending/journey.go::Service.JourneyStepSent', 'internal/store/messages.go::MessageExists', 'internal/sending/journey.go::Service.SendJourneyStep', 'internal/api/journey_engine.go::journeyLease=5 * time.Minute', 'internal/api/journey_engine.go::journeyRetry=5 * time.Minute'] },

    { title: 'The journey engine', short: 'Summary', tag: 'Key idea',
      show: ['tick', 'crowd', 'enrol', 'claim', 'pg', 'step', 'sendstep', 'carrier', 'outcome', 'steps', 'lease'],
      focus: ['tick', 'crowd', 'enrol', 'claim', 'pg', 'step', 'sendstep', 'carrier', 'outcome', 'steps', 'lease'], hot: ['claim'],
      flows: [{ path: ['tick', 'enrol', 'claim', 'step', 'sendstep', 'carrier'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'claim', text: '200 at a time', icon: 'layers' },
        { at: [11.43, 3.95], text: 'campaign pipeline', icon: 'send' },
      ],
      changed: [
        { sign: '~', text: 'Every 30 s: enrol, then claim who is due' },
        { sign: '~', text: 'A 5-minute lease instead of a lock' },
        { sign: '~', text: 'Sends reuse the campaign pipeline' },
      ],
      body: ['<ul><li>Every 30 seconds: enrol, then claim who is due, 200 at a time.</li><li>A 5-minute lease keeps contacts apart and brings them back after a crash.</li><li>A contact runs forward to their next wait; sends reuse the campaign pipeline.</li><li>Held contacts retry hourly, failures every 5 minutes; a step cut short is looked up, never sent twice.</li></ul>'],
      refs: ['internal/api/journey_engine.go::journeyPage=200', 'internal/api/journey_engine.go::journeyLease=5 * time.Minute', 'internal/api/journey_engine.go::journeyHold=time.Hour', 'internal/api/journey_engine.go::journeyRetry=5 * time.Minute'] },
  ],
});

/* ------------------------------------------------------------------ */
/* 3. Crash safety                                                     */
/* ------------------------------------------------------------------ */
/* Floor layout, the same lattice as campaigns. Sends run right along the middle row and receipts
   come back through it; settled rows go down the right into ClickHouse; money and cursors at the back.
     back      carrier [-0.25,2.25] · campaigns [3,-1] → pg [7,-1]
     middle    coalescer → journal → binds → receipts → settler [9.75,2.25]
     front     spill [8,13] ⇢ ch [10.5,10.5] ← writer [13,8]
   The three disk logs (send journal, receipt log, log spill) are the sand-coloured plates. */
RELAY.lesson({
  id: 'crash-safety', chapter: 'scale', order: 3, title: 'Crash safety', minutes: 10, level: 'Advanced',
  summary: 'What each file on disk promises, the boot and shutdown order those promises rely on, the kill tests, and the gaps that remain.',
  learn: [
    { text: 'The four entries of the send journal and how they are replayed', at: 2 },
    { text: 'What the receipt log guarantees, for SMPP and RCS', at: 3 },
    { text: 'Why the boot order matters, and the gap it closed', at: 5 },
    { text: 'What the kill tests showed, and the windows still open', at: 7 },
  ],
  stats: [
    { id: 'answered', label: 'Answered', icon: 'inbox' },
    { id: 'found', label: 'Found after', icon: 'search' },
    { id: 'twice', label: 'Sent twice', icon: 'refresh' },
  ],

  scene: {
    label: 'Disk logs and the order things start and stop',
    nodes: [
      { id: 'coalescer', kind: 'block', at: [-0.25, 12.25], tone: 'mint', icon: 'layers', label: 'Coalescer', sub: 'answers sends' },
      { id: 'journal', kind: 'disk', at: [2.25, 9.75], tone: 'sand', icon: 'disk', label: 'Send journal', sub: '4 entries, fsync' },
      { id: 'binds', kind: 'block', at: [4.75, 7.25], tone: 'blue', icon: 'plug', label: 'SMPP binds', sub: 'gosmpp' },
      { id: 'carrier', kind: 'tower', at: [-0.25, 2.25], tone: 'orange', label: 'Operator', sub: 'SMSC' },
      { id: 'receipts', kind: 'disk', at: [7.25, 4.75], tone: 'sand', icon: 'receipt', label: 'Receipt log', sub: 'fsync, then ack' },
      { id: 'settler', kind: 'block', at: [9.75, 2.25], tone: 'mint', icon: 'check', label: 'Settler', sub: 'idempotent' },
      { id: 'writer', kind: 'block', at: [13, 8], tone: 'blue', icon: 'database', label: 'MessageWriter', sub: 'group commit' },
      { id: 'ch', kind: 'db', at: [10.5, 10.5], tone: 'orange', icon: 'database', label: 'ClickHouse', sub: 'rows, server_log' },
      { id: 'spill', kind: 'disk', at: [8, 13], tone: 'sand', icon: 'disk', label: 'Log spill', sub: 'server_log on disk' },
      { id: 'pg', kind: 'db', at: [7, -1], tone: 'violet', icon: 'wallet', label: 'Postgres', sub: 'ledger, cursors' },
      { id: 'campaigns', kind: 'block', at: [3, -1], tone: 'mint', icon: 'list', label: 'Campaigns', sub: 'cursor per page' },
    ],
    wires: [
      { id: 'w-coalescer-journal', from: 'coalescer', to: 'journal', via: [[-0.25, 9.75]] },
      { id: 'w-journal-binds', from: 'journal', to: 'binds', via: [[2.25, 7.25]] },
      { id: 'w-binds-carrier', from: 'binds', to: 'carrier', via: [[4.75, 2.25]] },
      { id: 'w-binds-receipts', from: 'binds', to: 'receipts', via: [[7.25, 7.25]] },
      { id: 'w-receipts-settler', from: 'receipts', to: 'settler', via: [[7.25, 2.25]] },
      { id: 'w-settler-writer', from: 'settler', to: 'writer', via: [[13, 2.25]] },
      { id: 'w-writer-ch', from: 'writer', to: 'ch', via: [[10.5, 8]] },
      { id: 'w-spill-ch', from: 'spill', to: 'ch', via: [[10.5, 13]], dash: true },
      { id: 'w-settler-pg', from: 'settler', to: 'pg', via: [[9.75, -1]] },
      { id: 'w-campaigns-pg', from: 'campaigns', to: 'pg' },
    ],
    lanes: [
    ],
  },

  steps: [
    { title: 'Kill the process mid-flight', short: 'The job', tag: 'Problem',
      show: ['coalescer', 'journal', 'binds', 'carrier', 'receipts', 'settler', 'campaigns'],
      focus: ['coalescer', 'journal', 'binds', 'carrier', 'receipts', 'campaigns'],
      stats: { answered: '?', found: '?', twice: '?' },
      flows: [
        { path: ['coalescer', 'journal', 'binds', 'carrier'], kind: 'msg', n: 3 },
        { path: ['carrier', 'binds', 'receipts'], kind: 'dlr', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'journal', text: 'answered, not written', icon: 'inbox' },
        { at: 'receipts', text: 'acked, not settled', icon: 'receipt' },
        { at: 'campaigns', text: 'half-way down a list', icon: 'list' },
      ],
      changed: [
        { sign: '+', text: 'A crash, a deploy or kill -9 mid-flight' },
        { sign: '~', text: 'Lose none, send none twice' },
      ],
      body: ['At any instant some sends have been answered “queued” but not yet written, some receipts have been acknowledged but not yet settled, and some campaigns are half-way down their list.',
        'A crash, a deploy or <code>kill -9</code> should lose none of them and send none of them twice. This lesson shows what makes that true, and where it is not true yet.'] },

    { title: 'The send journal', short: 'Journal', tag: 'How it works',
      show: ['coalescer', 'journal', 'binds', 'carrier', 'receipts', 'settler', 'campaigns'],
      focus: ['coalescer', 'journal', 'binds'], hot: ['journal'],
      flows: [
        { path: ['coalescer', 'journal'], kind: 'ok', n: 1, once: true, label: 'accepted' },
        { path: ['journal', 'binds'], kind: 'ok', n: 1, once: true, delay: 1.3, label: 'handed' },
        { path: ['binds', 'journal'], kind: 'ok', n: 1, once: true, delay: 2.6, label: 'verdicts' },
      ],
      pills: [
        { at: 'journal', text: 'then finished', icon: 'check' },
        { at: 'coalescer', text: 'synced, then answered', icon: 'inbox' },
        { at: 'binds', text: 'rolls: 20,000 or 1 min', icon: 'layers', small: true },
      ],
      changed: [
        { sign: '+', text: 'accepted: synced before the answer' },
        { sign: '+', text: 'handed, verdicts: synced before use' },
        { sign: '~', text: 'A one-time code’s text never on disk' },
      ],
      body: ['Four entries trace a batch. <b>accepted</b> carries everything needed to finish it and is synced before callers are answered. <b>handed</b> is synced before the batch reaches a gateway. <b>verdicts</b> holds what the gateways said, synced before anything is written from it. <b>finished</b> follows once rows and refunds are written.',
        'Segment files roll at 20,000 entries or a minute and are deleted when every batch in them is finished. A one-time code’s text is never written to disk.'],
      refs: ['internal/sending/send_journal.go::SendJournal', 'internal/sending/send_journal.go::journalAccepted', 'internal/sending/send_journal.go::journalSegmentEntries=20_000', 'internal/sending/send_journal.go::journalSegmentAge=time.Minute'] },

    { title: 'Finishing sends at boot', short: 'RecoverSends', tag: 'How it works',
      show: ['coalescer', 'journal', 'binds', 'carrier', 'receipts', 'settler', 'campaigns', 'pg'],
      focus: ['journal', 'binds', 'carrier'], hot: ['journal'],
      flows: [{ path: ['journal', 'binds', 'carrier'], kind: 'msg', n: 1, once: true }],
      pills: [
        { at: 'journal', text: 'never handed: send once', icon: 'send' },
        { at: 'binds', text: 'handed: wait ~48 h', icon: 'hourglass', warn: true },
        { at: 'carrier', text: 'OTP: not sent late', icon: 'x', small: true },
      ],
      changed: [
        { sign: '+', text: 'Each unfinished batch finished at boot' },
        { sign: '~', text: 'Handed, no verdicts: left queued, ~48 h' },
        { sign: '-', text: 'Hold never taken: dropped' },
      ],
      body: ['At boot each unfinished batch is finished by what its last entry says:',
        '<ul><li>Never handed: submitted now, exactly once. A one-time code, whose text was not journaled, is not sent late: it expires and is refunded, after about 48 hours.</li><li>Has verdicts: rows and refunds completed from them.</li><li>Handed, no verdicts: it was on the wire, so its messages stay queued with their holds, about 48 hours, for the reconciler.</li><li>Hold never taken: dropped; nobody was answered.</li></ul>'],
      refs: ['internal/sending/send_journal.go::Service.RecoverSends', 'internal/sending/send_journal.go::Service.finishBatch', 'internal/sending/reconciler.go::DefaultValidityWindow=48 * time.Hour', 'internal/sending/send_journal.go::Service.paidFor', 'internal/api/campaigns.go::Server.RecoverSends'] },

    { title: 'The receipt log', short: 'Receipts', tag: 'How it works',
      show: ['coalescer', 'journal', 'binds', 'carrier', 'receipts', 'settler', 'campaigns', 'pg', 'writer', 'ch'],
      focus: ['carrier', 'binds', 'receipts', 'settler'], hot: ['receipts'],
      flows: [{ path: ['carrier', 'binds', 'receipts', 'settler'], kind: 'dlr', n: 2 }],
      pills: [
        { at: 'receipts', text: 'SMPP and RCS', icon: 'receipt' },
        { at: [10.81, 3.79], text: 'replay is idempotent', icon: 'refresh' },
        { at: 'carrier', text: 'raw text echoes OTPs', icon: 'eye', warn: true },
      ],
      changed: [
        { sign: '+', text: 'A receipt is acked only after fsync' },
        { sign: '~', text: 'Files roll at 50,000 or a minute' },
        { sign: '+', text: 'RCS delivery webhooks: 200 once on disk' },
      ],
      body: ['An SMPP receipt is answered only after it is synced to disk. Files roll at 50,000 receipts or a minute and are deleted once every receipt in them is settled. Whatever is left at boot goes to the settler again, which is safe because settling is idempotent.',
        'RCS delivery webhooks go into the same log: answered 200 once on disk, or 503 after 5 s so the carrier sends again. The log also holds each SMPP receipt’s raw text, which echoes the start of the message, one-time codes included.'],
      refs: ['internal/api/carrier_webhooks.go::Server.queueRCSDelivery', 'internal/api/carrier_webhooks.go::rcsWebhookAckWait=5 * time.Second', 'documentation/throughput-study/architecture-and-tests.md', 'internal/sending/receipt_log.go::ReceiptLog', 'internal/sending/receipt_log.go::OpenReceiptLog', 'internal/sending/receipt_log.go::ReceiptLog.replay', 'internal/sending/receipt_log.go::segmentReceipts=50_000', 'internal/sending/receipt_log.go::segmentAge=time.Minute'] },

    { title: 'Cursors and the log spill', short: 'Cursors, spill', tag: 'How it works',
      show: ['coalescer', 'journal', 'binds', 'carrier', 'receipts', 'settler', 'campaigns', 'pg', 'writer', 'ch', 'spill'],
      focus: ['campaigns', 'pg', 'spill', 'ch'], hot: ['spill'],
      flows: [
        { path: ['campaigns', 'pg'], kind: 'ok', n: 2 },
        { path: ['spill', 'ch'], kind: 'ok', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'spill', text: 'synced to disk', icon: 'disk' },
        { at: 'ch', text: 'offered every 30 s', icon: 'refresh' },
        { at: 'pg', text: 'cursor after each page', icon: 'list' },
      ],
      changed: [
        { sign: '+', text: 'Campaign cursor kept in Postgres' },
        { sign: '+', text: 'A refused log batch spills to disk' },
        { sign: '-', text: 'Full queue or a kill: lines dropped' },
      ],
      body: ['A campaign’s progress lives in Postgres as its cursor, saved after every page is prepared, so a restarted campaign continues after the last page it prepared.',
        'Server log lines go to ClickHouse in batches. A batch ClickHouse refuses is written to a spill file and offered again every 30 seconds. Lines that find the in-memory queue full are dropped from ClickHouse (they still reach stdout), as is whatever is in memory at a kill.'],
      refs: ['internal/store/campaigns.go::SaveDispatchCursor', 'internal/store/server_log.go::ServerLog.SpillTo', 'internal/store/server_log.go::spillRetry=30 * time.Second', 'internal/store/server_log.go::ServerLog.Dropped'] },

    { title: 'Boot order', short: 'Boot', tag: 'Key idea',
      show: ['coalescer', 'journal', 'binds', 'carrier', 'receipts', 'settler', 'campaigns', 'pg', 'writer', 'ch', 'spill'],
      focus: ['coalescer', 'writer', 'settler', 'receipts', 'journal', 'campaigns', 'binds'], hot: ['binds'],
      flows: [{ path: ['writer', 'settler', 'receipts', 'binds'], kind: 'ok', n: 1, once: true }],
      pills: [
        { at: [10.86, 3.74], text: '2: settlement first', icon: 'check' },
        { at: 'binds', text: '4: SMPP, then listener', icon: 'plug' },
        { at: 'journal', text: '5: recover after RCS', icon: 'refresh' },
      ],
      changed: [
        { sign: '~', text: 'Settlement before a receipt can arrive' },
        { sign: '~', text: 'SMPP, then RCS, before any recovery' },
        { sign: '+', text: 'RCS no longer boots after recovery' },
      ],
      body: ['<ol><li>Sandbox drainer and reconciler loops.</li><li>Coalescer, then settlement (writer, settler, receipt log) “so no receipt arrives with nowhere to go”.</li><li>Send journal, campaign runner, 32 webhook workers.</li><li>First SMPP reload, before the listener, then <code>BootRCS</code>.</li><li>Recover sends, resume campaigns; then the other loops and the listener.</li></ol>',
        '<code>BootRCS</code> used to run after recovery. With the RCS router still empty, a recovered RCS batch went to the sandbox, “delivered” and charged, and a resumed RCS campaign was refused. <code>bootCarriersThenResume</code> now fixes the order, and a test pins it.'],
      refs: ['cmd/control-api/main.go::bootCarriersThenResume', 'cmd/control-api/main.go::run', 'internal/api/campaigns.go::Server.StartSettlement', 'internal/api/connections.go::Server.BootSMPP', 'internal/api/rcs_connections.go::Server.BootRCS'] },

    { title: 'Shutdown runs it backwards', short: 'Shutdown', tag: 'How it works',
      show: ['coalescer', 'journal', 'binds', 'carrier', 'receipts', 'settler', 'campaigns', 'pg', 'writer', 'ch', 'spill'],
      focus: ['coalescer', 'journal', 'campaigns', 'binds', 'settler', 'writer'], hot: ['coalescer'],
      flows: [{ path: ['journal', 'binds', 'carrier'], kind: 'msg', n: 2, once: true }],
      pills: [
        { at: [-1, 11.5, 1.65], text: 'HTTP stops first, 15 s', icon: 'clock' },
        { at: 'campaigns', text: 'between pages, ≤ 20 s', icon: 'list' },
        { at: 'writer', text: 'settlement stops last', icon: 'check' },
      ],
      changed: [
        { sign: '~', text: 'Listener first: no new send is queued' },
        { sign: '~', text: 'Answered sends finish while binds are up' },
        { sign: '~', text: 'Receipt log, settler, then writer' },
      ],
      body: ['<ol><li>Stop the HTTP listener, within a 15 s deadline, so no new send is queued.</li><li>Stop the coalescer, then wait for keyed API sends to store their answers.</li><li>Finish the sends already answered, while the binds are still up.</li><li>Stop campaigns between pages, cursors saved (up to 20 s).</li><li>Close the binds, then apply the late submit outcomes they answered.</li><li>Stop settlement: receipt log, then settler, then writer.</li></ol>'],
      refs: ['cmd/control-api/main.go::run', 'internal/api/messages.go::Server.WaitKeyedSends', 'internal/api/late_submits.go::Server.DrainLateSubmits', 'internal/api/campaigns.go::Server.StopSendJournal', 'internal/api/campaign_runner.go::Server.StopCampaignRunner', 'internal/api/campaigns.go::Server.StopSettlement'] },

    { title: 'A hard kill at 1,000 sends a second', short: 'Kill test', tag: 'Case',
      show: ['coalescer', 'journal', 'binds', 'carrier', 'receipts', 'settler', 'campaigns', 'pg', 'writer', 'ch', 'spill'],
      focus: ['coalescer', 'journal', 'binds', 'receipts', 'settler', 'pg'], hot: ['journal'],
      stats: { answered: '11,689', found: '11,689', twice: { v: '0', tone: 'good' } },
      flows: [{ path: ['coalescer', 'journal', 'binds'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'journal', text: 'killed here · efbc646', icon: 'x', warn: true },
        { at: [11.14, 3.93], text: '41f56a0: 5 lakh settled', icon: 'check', tone: 'green' },
        { at: 'receipts', text: 'before it: 60,577 lost', icon: 'receipt', small: true },
      ],
      changed: [
        { sign: '+', text: 'Hard kill at 1,000 sends a second' },
        { sign: '~', text: '11,689 answered, 11,689 found' },
        { sign: '~', text: 'Wallets equal to message costs' },
      ],
      body: ['The journal’s commit (efbc646) reports a hard kill at 1,000 sends a second: 11,689 answered, 11,689 found afterwards, none sent twice, and wallets equal to message costs.',
        'Commit 41f56a0 restarted the API in the middle of a 10-tenant run: 5 lakh messages settled, 56 receipts the operator re-sent settled once, wallets exact. Before the receipt log, a hard kill at 7,000 a second lost 60,577 receipts.'],
      refs: ['internal/sending/send_journal.go::SendJournal', 'internal/sending/receipt_log.go::ReceiptLog'] },

    { title: 'Windows still open', short: 'Gaps', tag: 'Case',
      show: ['coalescer', 'journal', 'binds', 'carrier', 'receipts', 'settler', 'campaigns', 'pg', 'writer', 'ch', 'spill'],
      focus: ['settler', 'pg', 'writer', 'ch', 'campaigns'], hot: ['settler'],
      flows: [
        { path: ['settler', 'pg'], kind: 'money', n: 1, once: true, label: 'refund' },
        { path: ['settler', 'writer', 'ch'], kind: 'ok', n: 1, once: true, delay: 1.2, label: 'then rows' },
      ],
      pills: [
        { at: [10.95, 3.65], text: 'refunds once', icon: 'coin', tone: 'green' },
        { at: 'campaigns', text: 'outcomes written later', icon: 'wallet', warn: true },
        { at: 'receipts', text: 'RCS events on disk', icon: 'check' },
      ],
      changed: [
        { sign: '~', text: 'Refund before rows: refunded only once' },
        { sign: '+', text: 'A page’s hold tracked in pending_holds' },
        { sign: '-', text: 'Queued webhooks live only in memory' },
      ],
      body: ['Closed since the kill tests: each refund is recorded per message in <code>message_releases</code>, so a crash between refund and rows cannot refund twice; a page’s hold sits in <code>pending_holds</code> until its rows land, so it is never stranded; RCS delivery webhooks are on disk.',
        '<ul><li>A page’s outcome rows are written in the background: a crash can leave sent messages queued, to expire with their holds released.</li><li>Webhooks to customers wait in memory: a crash loses those queued.</li></ul>'],
      refs: ['internal/store/holds.go::ReleaseHolds', 'internal/store/holds.go::HoldPage', 'internal/sending/batch.go::Service.prepareBatch', 'internal/api/webhook_emit.go::Server.MessageSettled', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'What each file promises', short: 'Summary', tag: 'Key idea',
      show: ['coalescer', 'journal', 'binds', 'carrier', 'receipts', 'settler', 'campaigns', 'pg', 'writer', 'ch', 'spill'],
      focus: ['coalescer', 'journal', 'binds', 'carrier', 'receipts', 'settler', 'campaigns', 'pg', 'spill', 'ch'], hot: ['journal'],
      flows: [
        { path: ['coalescer', 'journal', 'binds', 'carrier'], kind: 'msg', n: 2 },
        { path: ['carrier', 'binds', 'receipts', 'settler'], kind: 'dlr', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'journal', text: 'finished at most once', icon: 'check' },
        { at: 'receipts', text: 'acked = settled', icon: 'receipt' },
        { at: 'spill', text: 'survives an outage', icon: 'disk' },
      ],
      changed: [
        { sign: '~', text: 'Journal and receipt log: fsync first' },
        { sign: '~', text: 'Cursor and spill: resume where it was' },
        { sign: '~', text: 'Boot order: every carrier before recovery' },
      ],
      body: ['<ul><li>Send journal: an answered API send is finished at most once, or left for the reconciler.</li><li>Receipt log: an acknowledged SMPP receipt or RCS delivery webhook is settled.</li><li>Cursor: a campaign continues after its last prepared page.</li><li>Log spill: refused log batches survive a ClickHouse outage.</li><li>Boot and shutdown order: work starts after the parts it hands to, RCS included.</li></ul>'] },
  ],
});

/* ------------------------------------------------------------------ */
/* 4. The numbers                                                      */
/* ------------------------------------------------------------------ */
/* Floor layout, the same lattice as campaigns. Sends run right along the middle row; receipts
   come back left along the back edge; campaigns and the wallet sit in front.
     back      ch [2,-1] ← settler [6,-1] ← carrier
     middle    apiclient → nginx → coalescer → journal → binds → carrier [13,-1]
     front     pg [10.5,10.5] ← campaigns [13,8]
   Each step's stat chips show the measured jump, and its commit id rides on a pill. */
RELAY.lesson({
  id: 'the-numbers', chapter: 'scale', order: 4, title: 'The numbers', minutes: 8, level: 'Advanced',
  summary: 'The measured throughput, from 68 messages a second to over 22,000 on two CPUs, what each jump came from, RCS at 1 crore, and what the tests did and did not measure.',
  learn: [
    { text: 'Where the first big jump came from', at: 1 },
    { text: 'Why receipts were the hidden limit', at: 2 },
    { text: 'How the send API went from 434 ms to 2.8 ms', at: 4 },
    { text: 'What the merged code carries, SMS and RCS', at: 7 },
    { text: 'What the test conditions were', at: 9 },
  ],
  stats: [
    { id: 'rate', label: 'Throughput', icon: 'gauge' },
    { id: 'p50', label: 'Send API median', icon: 'clock' },
    { id: 'setup', label: 'Setup', icon: 'cpu' },
    { id: 'commit', label: 'Commit', icon: 'code' },
  ],

  scene: {
    label: 'The hot path, as measured',
    nodes: [
      { id: 'apiclient', kind: 'server', at: [-0.25, 12.25], tone: 'slate', icon: 'key', label: 'Customer\nserver', sub: 'API key' },
      { id: 'nginx', kind: 'block', at: [2.25, 9.75], tone: 'sand', icon: 'shield', label: 'nginx', sub: 'TLS, :443' },
      { id: 'coalescer', kind: 'block', at: [4.75, 7.25], tone: 'mint', icon: 'layers', label: 'Coalescer', sub: '8 shared workers' },
      { id: 'journal', kind: 'disk', at: [7.25, 4.75], tone: 'sand', icon: 'disk', label: 'Send journal', sub: 'fsync, then answer' },
      { id: 'binds', kind: 'block', at: [9.75, 2.25], tone: 'blue', icon: 'plug', label: 'SMPP binds', sub: 'ms token tick' },
      { id: 'pg', kind: 'db', at: [10.5, 10.5], tone: 'violet', icon: 'wallet', label: 'Postgres', sub: 'holds, 32 conns' },
      { id: 'campaigns', kind: 'block', at: [13, 8], tone: 'mint', icon: 'list', label: 'Campaigns', sub: 'pages of 500' },
      { id: 'carrier', kind: 'tower', at: [13, -1], tone: 'orange', label: 'Operator', sub: '30 ms in tests' },
      { id: 'settler', kind: 'block', at: [6, -1], tone: 'mint', icon: 'receipt', label: 'Settler', sub: 'batched receipts' },
      { id: 'ch', kind: 'db', at: [2, -1], tone: 'orange', icon: 'database', label: 'ClickHouse', sub: 'one writer' },
    ],
    wires: [
      { id: 'w-client-nginx', from: 'apiclient', to: 'nginx', via: [[-0.25, 9.75]] },
      { id: 'w-nginx-coalescer', from: 'nginx', to: 'coalescer', via: [[2.25, 7.25]] },
      { id: 'w-coalescer-journal', from: 'coalescer', to: 'journal', via: [[4.75, 4.75]] },
      { id: 'w-journal-binds', from: 'journal', to: 'binds', via: [[7.25, 2.25]] },
      { id: 'w-campaigns-binds', from: 'campaigns', to: 'binds', via: [[9.75, 8]] },
      { id: 'w-binds-carrier', from: 'binds', to: 'carrier', via: [[13, 2.25]] },
      { id: 'w-carrier-settler', from: 'carrier', to: 'settler' },
      { id: 'w-settler-ch', from: 'settler', to: 'ch' },
      { id: 'w-coalescer-pg', from: 'coalescer', to: 'pg', via: [[4.75, 10.5]] },
      { id: 'w-campaigns-pg', from: 'campaigns', to: 'pg', via: [[13, 10.5]] },
    ],
    lanes: [
    ],
  },

  steps: [
    { title: '68 messages a second', short: 'The start', tag: 'Problem',
      show: ['campaigns', 'binds', 'pg', 'ch', 'carrier', 'settler'],
      focus: ['campaigns', 'pg', 'ch'], hot: ['campaigns'],
      stats: { rate: { v: '68 msg/s', tone: 'bad' }, p50: '–', setup: 'not recorded', commit: '44e0dbb' },
      flows: [{ path: ['campaigns', 'pg'], kind: 'money', n: 1 }],
      pills: [
        { at: 'pg', text: '8 queries a message', icon: 'database', warn: true },
        { at: 'ch', text: '6 single-row inserts', icon: 'database', warn: true },
        { at: 'campaigns', text: '44e0dbb', icon: 'code', tone: 'sand' },
      ],
      changed: [
        { sign: '+', text: 'First measured in August 2026' },
        { sign: '~', text: '5.9 million a day, under 30 million' },
        { sign: '~', text: 'One wallet-row lock per campaign' },
      ],
      body: ['When the send path was first measured, in August 2026, a campaign sent 68 messages a second: 5.9 million a day, below the 30 million target.',
        'Each message cost about 8 Postgres queries and 6 single-row ClickHouse inserts, and took a lock on the wallet row, so a whole campaign queued behind one row.'],
      refs: ['internal/sending/batch.go::Service.SendBatch'] },

    { title: 'Batch the campaign path', short: 'Batching', tag: 'Numbers',
      show: ['campaigns', 'binds', 'pg', 'ch', 'carrier', 'settler'],
      focus: ['campaigns', 'pg', 'ch', 'binds'], hot: ['campaigns'],
      stats: { rate: '5,000–17,900 msg/s', setup: 'not recorded', commit: '44e0dbb' },
      flows: [
        { path: ['campaigns', 'pg'], kind: 'money', n: 1 },
        { path: ['campaigns', 'binds'], kind: 'msg', n: 4, delay: 0.4 },
      ],
      pills: [
        { at: 'pg', text: 'one hold per page', icon: 'wallet' },
        { at: 'ch', text: 'one write per page', icon: 'database' },
        { at: 'campaigns', text: 'asked 500, got 50', icon: 'filter', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Resolved once, one hold per page' },
        { sign: '+', text: 'ClickHouse written once per page' },
        { sign: '~', text: 'Contact paging clamp found: 50, not 500' },
      ],
      body: ['Everything identical across recipients was resolved once, suppression checked per page, one wallet hold taken per page, and ClickHouse written once per page. “Same gate, same rules, same money — only the round-trip count changed.”',
        'The same commit found a silent clamp: contact paging asked for 500 and got 50. Afterwards it measured 5,000 to 17,900 messages a second. It records no machine, binds or window.'],
      refs: ['internal/sending/batch.go::batchSize=500', 'internal/sending/campaign.go::Service.LaunchCampaign'] },

    { title: 'Receipts were the hidden limit', short: 'Receipts', tag: 'Numbers',
      show: ['campaigns', 'binds', 'pg', 'ch', 'carrier', 'settler'],
      focus: ['binds', 'carrier', 'settler', 'ch'], hot: ['settler'],
      stats: { rate: '6,432 msg/s', setup: '2 CPU, 10 tenants', commit: '0f52df8' },
      flows: [{ path: ['carrier', 'settler', 'ch'], kind: 'dlr', n: 4 }],
      pills: [
        { at: 'settler', text: 'was ~35 a second', icon: 'gauge', warn: true },
        { at: 'ch', text: 'message_refs lookup', icon: 'search' },
        { at: 'carrier', text: '0f52df8', icon: 'code', tone: 'sand' },
      ],
      changed: [
        { sign: '+', text: 'Receipts queued off the bind’s read loop' },
        { sign: '+', text: 'Settled in batches' },
        { sign: '+', text: 'One shared ClickHouse writer' },
      ],
      body: ['On a local copy of production (2 CPU, 8 GB), ten tenants at once sent 6,432 messages a second, but receipts settled at about 35 a second and blocked the bind. A third of receipts arriving after 2 s were dropped, because the operator id was written after the whole page.',
        'The fix: receipts queued off the bind’s read loop and settled in batches, an EmbeddedRocksDB <code>message_refs</code> lookup, and one shared ClickHouse writer.'],
      refs: ['internal/sending/settler.go::Settler', 'internal/store/message_writer.go::MessageWriter'] },

    { title: 'Two pages in flight', short: 'Pipeline', tag: 'Numbers',
      show: ['campaigns', 'binds', 'pg', 'ch', 'carrier', 'settler'],
      focus: ['campaigns', 'binds', 'carrier'], hot: ['campaigns'],
      stats: { rate: '5,669 → 6,028 msg/s', setup: '30 ms operator', commit: 'cf4dac1' },
      flows: [{ path: ['campaigns', 'binds', 'carrier'], kind: 'msg', n: 5 }],
      pills: [
        { at: 'campaigns', text: 'cf4dac1', icon: 'code', tone: 'sand' },
        { at: [6.45, 1.06], text: '2 pages waiting', icon: 'layers' },
      ],
      changed: [
        { sign: '+', text: 'Next page prepared during a send' },
        { sign: '~', text: 'Up to two pages wait on the operator' },
      ],
      body: ['A campaign without a cap or a drip now sends one page while it prepares the next, with up to two pages waiting on the operator.',
        'With a simulated operator that takes 30 ms to answer, one run went from 5,669 to 6,028 messages a second. The commit records no other conditions.'],
      refs: ['internal/sending/campaign.go::pagesInFlight=2', 'internal/sending/campaign.go::pagePipeline'] },

    { title: 'Answer from the journal', short: 'Journal', tag: 'Numbers',
      show: ['campaigns', 'binds', 'pg', 'ch', 'carrier', 'settler', 'apiclient', 'nginx', 'coalescer', 'journal'],
      focus: ['apiclient', 'nginx', 'coalescer', 'journal', 'pg'], hot: ['journal'],
      stats: { rate: '–', p50: '434 ms → 2.8 ms', setup: '2 CPU, 300 sends/s', commit: 'efbc646' },
      flows: [
        { path: ['apiclient', 'nginx', 'coalescer', 'journal'], kind: 'msg', n: 1, once: true },
        { path: ['coalescer', 'pg'], kind: 'money', n: 1, once: true, delay: 1.6 },
        { path: ['coalescer', 'nginx', 'apiclient'], kind: 'ok', n: 1, once: true, delay: 2.4 },
      ],
      pills: [
        { at: [-1, 10.92, 1.49], text: '434 ms → 2.8 ms', icon: 'clock', tone: 'green' },
        { at: 'journal', text: 'efbc646', icon: 'code', tone: 'sand' },
        { at: 'nginx', text: 'no per-address brake', icon: 'shield', small: true },
      ],
      changed: [
        { sign: '~', text: 'Answer after journal sync and the charge' },
        { sign: '+', text: '8 shared workers, 32 Postgres connections' },
        { sign: '-', text: 'nginx’s per-address brake for key calls' },
      ],
      body: ['The send API used to answer after two ClickHouse writes and the operator’s verdict: 434 ms at the median at 300 sends a second. Now it answers “queued” once the batch is synced to the journal and charged, without waiting for the operator: 2.8 ms at 300 a second, 6.9 ms at 1,000, 43 ms at 2,000.',
        'The same change gave each tenant one of 8 shared coalescer workers (since 22 Dec 2026 the least busy one, kept while it has sends in flight), raised Postgres to 32 connections, read API keys through the 2-second cache, and removed nginx’s per-address brake for requests carrying a key.'],
      refs: ['internal/sending/send_journal.go::SendJournal', 'internal/sending/coalesce.go::Coalescer.bind', 'internal/sending/coalesce.go::coalesceWorkers=8', 'internal/store/pool.go::defaultMaxConns=32', 'internal/store/hotcache.go::HotCache'] },

    { title: 'Millisecond token ticks', short: 'Ticks', tag: 'Numbers',
      show: ['campaigns', 'binds', 'pg', 'ch', 'carrier', 'settler', 'apiclient', 'nginx', 'coalescer', 'journal'],
      focus: ['binds', 'carrier'], hot: ['binds'],
      stats: { rate: '4,811 → 8,057 msg/s', p50: '–', setup: '10,000 TPS bind', commit: 'efbc646' },
      flows: [{ path: ['binds', 'carrier'], kind: 'msg', n: 6 }],
      pills: [
        { at: [11.35, 3.88], text: 'a ms of tokens a tick', icon: 'clock' },
        { at: [11.88, -1, 2.98], text: '2,000 TPS: 0 throttled', icon: 'check', tone: 'green' },
        { at: 'journal', text: 'efbc646', icon: 'code', tone: 'sand' },
      ],
      changed: [
        { sign: '-', text: 'One tick per message (every 100 µs)' },
        { sign: '+', text: 'A millisecond’s share of tokens a tick' },
        { sign: '~', text: 'Still below the contracted 10,000' },
      ],
      body: ['One tick per message capped a 10,000 TPS bind at 4,811 a second: the runtime could not tick every 100 µs and dropped the ticks it missed. A millisecond’s share of tokens per tick carried 8,057, still below the contracted rate.',
        'A 2,000 TPS bind never exceeded its rate in the same test: zero throttled. The commit records no machine or window for these runs.'],
      refs: ['internal/connector/smpp.go::tokenInterval', 'internal/connector/smpp.go::SMPPBind.issueTokens'] },

    { title: 'Receipts settle from memory', short: 'Memory', tag: 'Numbers',
      show: ['campaigns', 'binds', 'pg', 'ch', 'carrier', 'settler', 'apiclient', 'nginx', 'coalescer', 'journal'],
      focus: ['carrier', 'settler', 'ch'], hot: ['settler'],
      stats: { rate: { v: '12,044–13,733/s', tone: 'good' }, p50: '–', setup: '2 CPU, 10 × 1 lakh', commit: '41f56a0' },
      flows: [{ path: ['carrier', 'settler'], kind: 'dlr', n: 5 }],
      pills: [
        { at: 'settler', text: 'last 100,000 in memory', icon: 'bolt' },
        { at: 'ch', text: 'read far less', icon: 'database' },
        { at: 'carrier', text: '41f56a0', icon: 'code', tone: 'sand' },
      ],
      changed: [
        { sign: '+', text: 'Last 100,000 accepted held in memory' },
        { sign: '~', text: 'API memory 512 → 1,536 MB' },
        { sign: '~', text: 'GOGC 80 → 200' },
      ],
      body: ['Two ClickHouse reads per receipt took 81 of ClickHouse’s 190 CPU-seconds per million messages, so the writer now keeps the last 100,000 accepted messages in memory. The collector was also taking 60% of the API’s CPU, so the API got 1,536 MB instead of 512 and <code>GOGC</code> went from 80 to 200.',
        'Ten tenants × 1 lakh, 30 ms operator, receipts after 2 s, 5% failures: two runs went from 5,446 and 4,477 to 12,044 and 13,733 messages a second.'],
      refs: ['internal/store/recent_sends.go::RecentSends', 'internal/store/message_writer.go::recentSendsHeld=100_000'] },

    { title: 'The merged code: 22,280 a second', short: 'Merged SMS', tag: 'Numbers',
      show: ['campaigns', 'binds', 'pg', 'ch', 'carrier', 'settler', 'apiclient', 'nginx', 'coalescer', 'journal'],
      focus: ['campaigns', 'binds', 'carrier', 'apiclient'], hot: ['binds'],
      stats: { rate: { v: '22,196–22,280/s', tone: 'good' }, p50: '39 ms at 6,000/s', setup: '2 CPU, 8 binds', commit: 'merged' },
      flows: [
        { path: ['campaigns', 'binds', 'carrier'], kind: 'msg', n: 5 },
        { path: ['carrier', 'settler'], kind: 'dlr', n: 3, delay: 0.6 },
      ],
      pills: [
        { at: 'binds', text: '32 binds: ~26,000/s', icon: 'plug', tone: 'green' },
        { at: 'campaigns', text: '1 campaign: 14,580/s', icon: 'list' },
        { at: 'nginx', text: 'API 6,000/s: 0 errors', icon: 'check' },
      ],
      changed: [
        { sign: '~', text: 'Earlier run (d0828a9): 10,736 and 18,694' },
        { sign: '+', text: 'Merged hardening: 14,580 and 22,280' },
        { sign: '+', text: '32 binds: 25,951–26,703; 4 CPU: flat' },
      ],
      body: ['An earlier run of <code>d0828a9</code> carried 10,736 messages a second for one campaign of 2 lakh and 18,694 for ten. The hardening branch, now merged into the live <code>b597a22</code>, measured 14,580 and 22,196–22,280, ten campaigns over 8 binds, each with a window of 100 (production’s default is 10).',
        'Its send API took 6,000 requests a second with 0 errors, 39 ms at the median. With 32 binds the merged code carried 25,951–26,703; 4 CPUs gave 26,709, no more, because work in flight and the databases sharing one box set the limit.'],
      refs: ['documentation/throughput-study/architecture-and-tests.md', 'documentation/throughput-study/REPORT.md'] },

    { title: 'RCS after the fixes: 1 crore', short: 'Merged RCS', tag: 'Numbers',
      show: ['campaigns', 'binds', 'pg', 'ch', 'carrier', 'settler', 'apiclient', 'nginx', 'coalescer', 'journal'],
      focus: ['binds', 'carrier', 'settler', 'ch'], hot: ['settler'],
      stats: { rate: { v: '2,257/s, 1 crore', tone: 'good' }, p50: '–', setup: '2 CPU twin', commit: 'e2f1784' },
      flows: [
        { path: ['binds', 'carrier'], kind: 'msg', n: 4 },
        { path: ['carrier', 'settler', 'ch'], kind: 'dlr', n: 4, delay: 0.6 },
      ],
      pills: [
        { at: 'carrier', text: '1 crore, 0 errors', icon: 'check', tone: 'green' },
        { at: 'settler', text: '2,396–3,034 settled/s', icon: 'receipt' },
        { at: 'ch', text: '4 CPU: 4,252 settled/s', icon: 'cpu', small: true },
      ],
      changed: [
        { sign: '+', text: 'Limiter, retries, batched webhooks merged' },
        { sign: '~', text: '1 crore RCS: 2,257 a second end to end' },
        { sign: '~', text: '4 CPU, 16 GB: 4,252 settled a second' },
      ],
      body: ['RCS was rebuilt and merged: a rate limiter and retries per account, several accounts per carrier, webhooks logged to disk and settled in batches. On a Debian twin sized like production (2 CPU, 8 GB, Kafka on), 1 crore RCS messages were sent, delivered and read with 0 errors.',
        'That run held 2,257 a second end to end and 2,396–3,034 settled a second per round, the box at 1.85 of 2 cores. At 4 CPU and 16 GB (with pacing) it settled 4,252 a second, with 1.1% <code>carrier_unreachable</code> from a bug since fixed (<code>cdc0afc</code>); the Mac’s network was the limit.'],
      refs: ['documentation/throughput-study/architecture-and-tests.md', 'internal/connector/rcs_limiter.go::DefaultRCSRate', 'internal/api/carrier_webhooks.go::Server.queueRCSDelivery'] },

    { title: 'What these numbers are not', short: 'Conditions', tag: 'Case',
      show: ['campaigns', 'binds', 'pg', 'ch', 'carrier', 'settler', 'apiclient', 'nginx', 'coalescer', 'journal'],
      focus: ['binds', 'carrier'], hot: ['carrier'],
      stats: { setup: 'simulated operator' },
      flows: [{ path: ['binds', 'carrier'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'carrier', text: 'simulated in tests', icon: 'antenna', warn: true },
        { at: [6.04, 1.47], text: 'TPS and window ÷ latency', icon: 'gauge' },
        { at: 'settler', text: '10 at 30 ms ≈ 333/s', icon: 'clock', small: true },
      ],
      changed: [
        { sign: '~', text: '2 CPU, 8 GB, a 30 ms simulated operator' },
        { sign: '~', text: 'Test binds: window 100, not 10' },
        { sign: '-', text: 'No load test on the production server' },
      ],
      body: ['The later figures come from copies of production on the team’s Mac, capped at 2 CPU and 8 GB unless stated, with a simulated operator answering in 30 ms (RCS: 50 ms). They measure Relay, not a carrier, and none ran on the production server.',
        'Each bind is limited twice: by its contracted <code>max_tps</code>, and by its window divided by the operator’s latency. The tests gave each bind a window of 100; production’s default of 10 at 30 ms allows about 333 a second, so 8 binds cap near 2,667. Real throughput is the lower of the binds’ limits and Relay’s own capacity.'],
      refs: ['scripts/local-stack.sh', 'internal/connector/smpp.go::SMPPBind.exchange', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'What made it fast', short: 'Summary', tag: 'Key idea',
      show: ['campaigns', 'binds', 'pg', 'ch', 'carrier', 'settler', 'apiclient', 'nginx', 'coalescer', 'journal'],
      focus: ['apiclient', 'nginx', 'coalescer', 'journal', 'binds', 'carrier', 'settler', 'ch', 'campaigns', 'pg'], hot: ['coalescer'],
      flows: [
        { path: ['apiclient', 'nginx', 'coalescer', 'journal', 'binds', 'carrier'], kind: 'msg', n: 3 },
        { path: ['carrier', 'settler', 'ch'], kind: 'dlr', n: 2, delay: 0.8 },
      ],
      pills: [
        { at: 'coalescer', text: 'no gate check removed', icon: 'filter', tone: 'green' },
        { at: 'ch', text: 'flush at once, ≤ 50,000', icon: 'database' },
        { at: 'campaigns', text: 'pages of 500', icon: 'layers' },
      ],
      changed: [
        { sign: '~', text: 'Fewer round trips: batches, one writer' },
        { sign: '~', text: 'Work moved off the answer path' },
        { sign: '~', text: 'Memory tuning for the collector' },
      ],
      body: ['<ul><li>Batches: coalesced API sends and campaign pages of 500.</li><li>One ClickHouse writer, flushing as soon as rows wait, up to 50,000 rows; records and events both count, so about 25,000 messages.</li><li>Receipts settled in batches off the bind, mostly from memory.</li><li>Answering after the journal sync, not after the operator.</li><li>A 2-second cache, two pages in flight, 32 connections, millisecond token ticks, more memory for the collector.</li></ul>'],
      idea: 'Most jumps came from fewer round trips; others from memory tuning and moving work off the answer path. No gate check was removed.',
      refs: ['internal/sending/batch.go::batchSize=500', 'internal/sending/campaign.go::pagesInFlight=2', 'internal/store/pool.go::defaultMaxConns=32'] },
  ],
});
