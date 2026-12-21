/* Chapter "Volume and scale", first two lessons: every way a customer sends in bulk, and the
   throughput Relay provides, ceiling by ceiling. Both come before the chapter's existing lessons
   in lessons/scale.js (order 0.1 and 0.2).

   Facts about Relay cite the code (refs). Facts about the world cite the research notes behind
   the course (sources). Arithmetic that no source publishes is labelled "our arithmetic". */

/* Lesson 1, "Every way to send in bulk". Nodes sit on a 4.2-tile lattice {-1, 3.2, 7.4, 11.6}.
   Read left to right on screen (gx − gy grows to the right):

     sources     contacts [-1,11.6] · customer server [-1,7.4] → Coalescer [-1,3.2]
     features    import [3.2,11.6] → lists [7.4,11.6] → campaigns [7.4,7.4];  journeys [3.2,7.4];
                 Verify [3.2,-1];  competitors [-1,-1]
     pipeline    send pipeline [7.4,3.2] → operators [11.6,3.2] → chatbots [11.6,7.4] (replies)
     results     results [7.4,-1]

   The Coalescer's wire to the pipeline runs along gy = 3.2 through the empty [3.2,3.2]; journeys
   join it there. */
RELAY.lesson({
  id: 'ways-to-send', chapter: 'scale', order: 0.1, title: 'Every way to send in bulk', minutes: 10, level: 'Beginner',
  summary: 'A customer has 5 lakh numbers. Every door Relay offers for reaching them, what each does end to end, its limits, and what competitors offer that Relay does not yet.',
  learn: [
    { text: 'Why the send API takes one number per call, and how Relay batches the calls', at: 1 },
    { text: 'How a list becomes a campaign, and what paces it', at: 3 },
    { text: 'Which door fits which job: journeys, bots, inbox, Verify', at: 5 },
    { text: 'What competitors’ customers get that Relay lacks today', at: 8 },
  ],
  stats: [
    { id: 'path', label: 'Door', icon: 'route' },
    { id: 'reach', label: 'Per action', icon: 'users' },
    { id: 'built', label: 'Today', icon: 'check' },
  ],

  scene: {
    label: 'Every door into the send pipeline',
    nodes: [
      { id: 'contacts', kind: 'crowd', at: [-1, 11.6], size: [3, 2], count: 14, tone: 'mint', label: 'Contacts', sub: '5 lakh numbers' },
      { id: 'apiserver', kind: 'server', at: [-1, 7.4], tone: 'slate', icon: 'key', label: 'Customer\nserver', sub: 'API key' },
      { id: 'coalescer', kind: 'block', at: [-1, 3.2], tone: 'mint', icon: 'layers', label: 'Coalescer', sub: 'per tenant', size: 1.6, height: 0.9 },
      { id: 'import', kind: 'block', at: [3.2, 11.6], tone: 'blue', icon: 'list', label: 'Import', sub: 'CSV, XLSX', size: 1.6, height: 0.9 },
      { id: 'lists', kind: 'db', at: [7.4, 11.6], tone: 'violet', icon: 'database', label: 'Contact lists', sub: 'Postgres' },
      { id: 'campaign', kind: 'block', at: [7.4, 7.4], tone: 'blue', icon: 'send', label: 'Campaigns', sub: 'pages of 500' },
      { id: 'journeys', kind: 'block', at: [3.2, 7.4], tone: 'blue', icon: 'route', label: 'Journeys', sub: 'per contact', size: 1.6, height: 0.9 },
      { id: 'pipeline', kind: 'block', at: [7.4, 3.2], tone: 'blue', icon: 'filter', label: 'Send pipeline', sub: 'gate, hold' },
      { id: 'towers', kind: 'tower', at: [11.6, 3.2], tone: 'orange', label: 'Operators', sub: 'SMS, RCS' },
      { id: 'bots', kind: 'block', at: [11.6, 7.4], tone: 'mint', icon: 'message', label: 'Chatbots', sub: 'inbox replies', size: 1.6, height: 0.9 },
      { id: 'verify', kind: 'block', at: [3.2, -1], tone: 'mint', icon: 'lock', label: 'Verify', sub: 'OTP API', size: 1.6, height: 0.9 },
      { id: 'results', kind: 'block', at: [7.4, -1], tone: 'blue', icon: 'inbox', label: 'Results', sub: 'webhooks, SSE', size: 1.6, height: 0.9 },
      { id: 'rivals', kind: 'block', at: [-1, -1], tone: 'slate', icon: 'building', label: 'Competitors', sub: 'what they sell', size: 1.6, height: 0.9 },
    ],
    wires: [
      { id: 'w-contacts-import', from: 'contacts', to: 'import', via: [] },
      { id: 'w-api-coalescer', from: 'apiserver', to: 'coalescer', via: [] },
      { id: 'w-coalescer-pipeline', from: 'coalescer', to: 'pipeline', via: [] },
      { id: 'w-import-lists', from: 'import', to: 'lists', via: [] },
      { id: 'w-lists-campaign', from: 'lists', to: 'campaign', via: [] },
      { id: 'w-campaign-pipeline', from: 'campaign', to: 'pipeline', via: [] },
      { id: 'w-journeys-pipeline', from: 'journeys', to: 'pipeline', via: [[3.2, 3.2]] },
      { id: 'w-verify-pipeline', from: 'verify', to: 'pipeline', via: [[5.3, -1], [5.3, 3.2]] },
      { id: 'w-pipeline-towers', from: 'pipeline', to: 'towers', via: [] },
      { id: 'w-pipeline-results', from: 'pipeline', to: 'results', via: [] },
      { id: 'w-towers-bots', from: 'towers', to: 'bots', via: [], dash: true },
      { id: 'w-bots-pipeline', from: 'bots', to: 'pipeline', via: [[9.5, 7.4], [9.5, 3.2]] },
    ],
    lanes: [
      { id: 'drip', from: [9.4, 10], to: [13, 10], label: 'drip: batch, then wait' },
    ],
  },

  steps: [
    { title: '“I have 5 lakh numbers. How do I reach them?”', short: 'The question', tag: 'Problem',
      show: ['contacts', 'apiserver', 'coalescer', 'pipeline', 'towers'],
      focus: ['contacts', 'pipeline', 'towers'],
      stats: { path: '–', reach: '5 lakh numbers', built: '–' },
      flows: [{ path: ['apiserver', 'coalescer', 'pipeline', 'towers'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'contacts', text: '5,00,000 numbers', icon: 'users' },
        { at: 'pipeline', text: 'one gate for every door', icon: 'filter' },
      ],
      changed: [
        { sign: '+', text: 'A customer with 5 lakh numbers' },
        { sign: '+', text: 'Every door ends at one send pipeline' },
      ],
      body: ['A customer asks what every bulk sender asks: “I have 5 lakh (500,000) numbers. How do I reach them?” Messages a business’s software sends to people are called A2P, application-to-person. They leave through mobile operators such as Airtel, Jio and Vi.',
        'Relay has several doors: an API call per message, an uploaded list sent as a campaign, automated journeys, keyword bots, inbox replies and a one-time-code service. Every door ends at the same send pipeline: the same checks, the same wallet hold, the same operators.'],
      idea: 'Choose the door by the job. Whichever door a message takes, it passes the same checks and is paid for the same way.',
      refs: ['internal/sending/service.go::Service.Send', 'internal/sending/batch.go::Service.SendBatch'] },

    { title: 'The send API: one number per call', short: 'Send API', tag: 'How it works',
      show: ['contacts', 'apiserver', 'coalescer', 'pipeline', 'towers'],
      focus: ['apiserver', 'coalescer', 'pipeline'], hot: ['coalescer'],
      stats: { path: 'POST /v1/messages', reach: '1 number a call', built: { v: 'Built', tone: 'good' } },
      flows: [
        { path: ['apiserver', 'coalescer'], kind: 'msg', n: 5 },
        { path: ['coalescer', 'pipeline'], kind: 'msg', n: 1, delay: 0.8, label: 'one batch' },
      ],
      pills: [
        { at: 'apiserver', text: 'one number per call', icon: 'phone' },
        { at: 'coalescer', text: 'up to 1,000 per hold', icon: 'layers' },
      ],
      changed: [
        { sign: '+', text: 'One call, one number, one 202' },
        { sign: '~', text: 'Concurrent calls batched per tenant' },
        { sign: '~', text: '25,000 a second live, 20 on test keys' },
      ],
      body: ['<code>POST /v1/messages</code> sends one message to one number. The customer’s server calls it with an API key, a secret that identifies the account. A key may send only SMS and RCS, and an accepted call is answered 202 with the message id, status, segments and cost.',
        'Five lakh numbers means five lakh calls. Relay does not make each call pay its own way: the <span class="term">Coalescer</span> gathers one tenant’s concurrent calls into a batch of up to 1,000 messages under a single wallet hold.',
        'Live keys may send <code>SEND_RATE_PER_SECOND</code> messages a second, 25,000 by default; test keys get 20.'],
      refs: ['internal/api/messages.go::Server.SendMessage', 'internal/sending/coalesce.go::coalesceMaxBatch=1000', 'internal/platform/config/config.go::SendRatePerSecond', 'internal/api/send_ratelimit.go::testBurst=20', 'internal/api/key_scopes.go::apiScopeCatalogue'] },

    { title: 'Uploading a list', short: 'Import', tag: 'How it works',
      show: ['contacts', 'import', 'lists'],
      focus: ['contacts', 'import', 'lists'], hot: ['import'],
      stats: { path: 'Contact import', reach: '32 MB a request', built: { v: 'Built', tone: 'good' } },
      flows: [{ path: ['contacts', 'import', 'lists'], kind: 'msg', n: 4 }],
      pills: [
        { at: 'import', text: '32 MB per request', icon: 'box' },
        { at: 'lists', text: 'IN, US, GB, AE plans', icon: 'globe' },
      ],
      changed: [
        { sign: '+', text: 'CSV or Excel read in the browser' },
        { sign: '+', text: 'Rows land in a contact list' },
        { sign: '~', text: 'Numbers rewritten to E.164' },
      ],
      body: ['For a list, the customer uploads a CSV or Excel file in the dashboard. The browser reads it and sends the rows as JSON to <code>POST /v1/contacts/import</code>, with a default country, the consent each contact gave, and the list to fill.',
        'An import may carry up to 32 MB; every other JSON body is capped at 1 MB. Each number is rewritten to international (E.164) form using a number plan: India, the US, the UK and the UAE today. A number no plan fits is reported as invalid, not stored.'],
      refs: ['internal/api/audience.go::Server.ImportContacts', 'internal/api/body_limit.go::importBodyLimit=32 << 20', 'internal/api/body_limit.go::jsonBodyLimit=1 << 20', 'internal/domain/audience/phone.go::numberPlans', 'internal/domain/audience/phone.go::NormaliseMsisdn'] },

    { title: 'Campaigns: a list, a template, a schedule', short: 'Campaigns', tag: 'How it works',
      show: ['contacts', 'import', 'lists', 'campaign', 'pipeline', 'towers'],
      focus: ['lists', 'campaign', 'pipeline'], hot: ['campaign'],
      stats: { path: 'Campaign', reach: 'a whole list', built: { v: 'Built', tone: 'good' } },
      flows: [{ path: ['lists', 'campaign', 'pipeline', 'towers'], kind: 'msg', n: 4 }],
      pills: [
        { at: 'campaign', text: 'pages of 500', icon: 'layers' },
        { at: 'pipeline', text: '32 campaigns at once', icon: 'cpu' },
      ],
      changed: [
        { sign: '+', text: 'Estimate first; 402 if unaffordable' },
        { sign: '+', text: 'Scheduler every 30 s' },
        { sign: '~', text: 'Pages of 500, saved cursor' },
      ],
      body: ['A campaign sends one template from one sender to a whole list. The dashboard wizard asks for a name, channel, country, sender, template, list and schedule, and shows an estimate first. If the wallet cannot cover the high end of it, creating the campaign fails with 402 <code>INSUFFICIENT_BALANCE</code>.',
        'A scheduler looks for due campaigns every 30 seconds. Each runs in pages of 500 recipients, up to 32 campaigns at once (<code>CAMPAIGN_CONCURRENCY</code>), with a saved cursor so a crash resumes without sending twice. A running campaign can be paused, resumed or cancelled.'],
      refs: ['internal/api/campaigns.go::Server.CreateCampaign', 'internal/api/campaigns.go::Server.EstimateCampaign', 'internal/api/campaign_scheduler.go::Server.LaunchDueCampaigns', 'internal/sending/batch.go::batchSize=500', 'internal/platform/config/config.go::CampaignConcurrency', 'internal/api/campaign_halt.go::Server.PauseCampaign'] },

    { title: 'Pacing a campaign', short: 'Pacing', tag: 'How it works',
      show: ['lists', 'campaign', 'pipeline', 'towers', 'drip'],
      focus: ['campaign', 'drip', 'towers'], hot: ['campaign'],
      stats: { path: 'Campaign', reach: 'paced', built: { v: 'Built', tone: 'good' } },
      flows: [{ path: ['campaign', 'pipeline', 'towers'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'campaign', text: 'promo 10:00–21:00 IST', icon: 'clock' },
        { at: 'towers', text: 'RCS failed? SMS', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'Drip: a batch, then a wait' },
        { sign: '+', text: 'Quiet hours, promotional hours' },
        { sign: '+', text: 'Caps per contact; SMS fallback' },
      ],
      body: ['Four settings shape when a campaign goes. Drip sends a batch of 1 to 100,000, then waits 1 to 1,440 minutes. Quiet hours are a daily window the customer picks in which a campaign will not start or resume. Indian promotional traffic is held to 10:00–21:00 IST.',
        'Frequency caps limit how many messages one contact gets a day, week or month (1 to 100,000 each), counted in Redis. A fallback leg sends an SMS when the first channel, usually RCS, fails, but never to a suppressed number or one that did not opt in to SMS.'],
      refs: ['internal/api/campaign_drip.go::validDrip', 'internal/domain/compliance/quiet_hours.go::LaunchAt', 'internal/domain/compliance/india.go::PromotionalAllowedAt', 'internal/sending/frequency_cap.go::Service.overFrequencyCap', 'internal/sending/fallback_after_failure.go::Service.fallbackAfterFailure'] },

    { title: 'Journeys, chatbots and the inbox', short: 'Automation', tag: 'How it works',
      show: ['coalescer', 'journeys', 'pipeline', 'towers', 'bots'],
      focus: ['journeys', 'bots', 'towers'], hot: ['journeys'],
      stats: { path: 'Journeys, bots', reach: 'one contact', built: { v: 'Built', tone: 'good' } },
      flows: [
        { path: ['journeys', 'pipeline'], kind: 'msg', n: 2 },
        { path: ['towers', 'bots'], kind: 'msg', n: 1, once: true, label: 'reply' },
        { path: ['bots', 'pipeline', 'towers'], kind: 'msg', n: 1, once: true, delay: 1 },
      ],
      pills: [
        { at: 'journeys', text: 'send, wait, send', icon: 'route' },
        { at: 'bots', text: 'STOP: suppressed first', icon: 'ban' },
      ],
      changed: [
        { sign: '+', text: 'Journeys: sequences per contact' },
        { sign: '+', text: 'Chatbots answer keywords' },
        { sign: '+', text: 'People reply from the inbox' },
      ],
      body: ['A journey is a sequence that runs per contact: send, wait, send. It starts when a contact joins a list, or at a set time for a whole list. A worker moves journeys forward every 30 seconds.',
        'A chatbot answers an incoming keyword with a template reply. A STOP reply suppresses the number before anything else reads it, and gets no auto-reply. People on the team can also answer from the inbox; those replies are priced like any other message.'],
      refs: ['internal/api/journeys.go::Server.CreateJourney', 'internal/api/journey_engine.go::Server.RunJourneys', 'internal/api/chatbots.go::Server.answerKeyword', 'internal/api/inbound_sms.go::Server.receiveInboundSMS', 'internal/api/support.go::Server.ReplyToConversation'] },

    { title: 'One-time codes: Verify', short: 'Verify', tag: 'How it works',
      show: ['verify', 'pipeline', 'towers', 'results'],
      focus: ['verify', 'pipeline', 'towers'], hot: ['verify'],
      stats: { path: 'Verify', reach: 'one code', built: { v: 'Dashboard only', tone: 'bad' } },
      flows: [{ path: ['verify', 'pipeline', 'towers'], kind: 'msg', n: 1, label: 'priority' }],
      pills: [
        { at: 'verify', text: 'limit per phone', icon: 'lock' },
        { at: 'towers', text: 'codes jump the queue', icon: 'bolt' },
      ],
      changed: [
        { sign: '+', text: 'Services, verifications, checks' },
        { sign: '~', text: 'Codes go first on an operator bind' },
        { sign: '-', text: 'No API key access today' },
      ],
      body: ['One-time codes (OTPs) for logins and payments have their own service. A Verify service fixes the channels, code length, lifetime, attempts and fallback order. A verification sends a code; a check compares what the user typed.',
        'Requests are limited per phone number, not per account, so one attacker cannot lock everyone else out. Each code is marked priority, so on an operator connection it goes ahead of campaign traffic. Today an API key cannot call Verify; only a dashboard session can.'],
      refs: ['internal/api/verify.go::Server.CreateVerification', 'internal/api/verify.go::Server.CheckVerification', 'internal/api/key_scopes.go::keyRoutes', 'internal/connector/smpp.go::SMPPBind.exchange'] },

    { title: 'Results come back four ways', short: 'Results', tag: 'How it works',
      show: ['apiserver', 'coalescer', 'pipeline', 'towers', 'results'],
      focus: ['pipeline', 'towers', 'results'], hot: ['results'],
      stats: { path: 'Results', reach: 'every message', built: { v: 'Built', tone: 'good' } },
      flows: [
        { path: ['towers', 'pipeline'], kind: 'dlr', n: 2 },
        { path: ['pipeline', 'results'], kind: 'dlr', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'results', text: 'retry: 1, 5, 30 min', icon: 'refresh' },
        { at: 'apiserver', text: 'signed webhooks', icon: 'lock' },
      ],
      changed: [
        { sign: '+', text: 'Webhooks, live stream, reports, S3' },
        { sign: '~', text: 'Sent first, delivered later' },
        { sign: '-', text: 'No campaign message export yet' },
      ],
      body: ['Sent is not delivered. An operator first accepts a message, then later sends a delivery receipt (DLR) saying whether the phone got it. Relay settles each receipt and tells the customer in four ways.',
        'Webhooks: a signed call to the customer’s server per event, retried after 1, 5 and 30 minutes. A live event stream that keeps the dashboard current. Scheduled email reports. Report files written to the customer’s own S3 bucket. An export of a campaign’s messages is not built yet.'],
      refs: ['internal/api/webhook_emit.go::Server.emitWebhookEvent', 'internal/api/webhook_emit.go::defaultWebhookRetryDelays', 'internal/api/events.go::Server.streamEvents', 'internal/api/alert_engine.go::Server.SendDueReports', 'internal/api/report_s3.go::Server.mountReportS3Routes'] },

    { title: 'What competitors’ customers get that Relay lacks', short: 'Gaps', tag: 'Case',
      show: ['contacts', 'apiserver', 'coalescer', 'import', 'lists', 'campaign', 'pipeline', 'towers', 'rivals'],
      focus: ['rivals', 'apiserver', 'import'], hot: ['rivals'],
      stats: { path: 'Compared', reach: 'many per request', built: { v: 'Not built', tone: 'bad' } },
      pills: [
        { at: 'rivals', text: 'batch API, SMPP access', icon: 'building' },
        { at: 'apiserver', text: 'no multi-number call', icon: 'x', warn: true },
        { at: 'import', text: 'no chunked upload', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '-', text: 'No multi-recipient API, no API campaigns' },
        { sign: '-', text: 'No SMPP access for customers' },
        { sign: '-', text: 'No chunked import, no number lookup' },
      ],
      body: ['Infobip takes many numbers in one request under a <code>bulkId</code> and can schedule it with <code>sendAt</code>. Twilio schedules a send 15 minutes to 35 days ahead. Today Relay has no multi-recipient API, and an API key cannot create a campaign, so scheduling is dashboard-only.',
        'Twilio, Sinch and Infobip let big senders and resellers connect over SMPP, the operators’ own protocol. Relay’s SMPP only goes outward, to operators. The dashboard switches to chunked upload above 5 MB, which the backend does not support yet; and number lookup (which operator a number is on) answers 409.'],
      refs: ['internal/api/key_scopes.go::keyRoutes', 'internal/api/lookups.go::Server.LookupNumber', 'internal/connector/smpp.go::SMPPRouter.Submit'],
      sources: [
        { title: 'Infobip: Send SMS message (bulkId, sendAt)', url: 'https://infobip.com/docs/api/channels/sms/outbound-sms/send-sms-message', date: 'accessed 2026-12-20' },
        { title: 'Twilio: Message scheduling', url: 'https://twilio.com/docs/messaging/features/message-scheduling', date: 'accessed 2026-12-20' },
        { title: 'Twilio: SMPP key concepts', url: 'https://www.twilio.com/docs/smpp/key-concepts', date: 'accessed 2026-12-20' },
        { title: 'Sinch: SMPP', url: 'https://developers.sinch.com/docs/sms/smppold', date: 'accessed 2026-12-20' },
        { title: 'Infobip: SMPP specification', url: 'https://www.infobip.com/docs/essentials/api-essentials/smpp-specification', date: 'accessed 2026-12-20' },
      ] },

    { title: 'Which door for which job', short: 'Summary', tag: 'Insight',
      show: ['contacts', 'apiserver', 'coalescer', 'import', 'lists', 'campaign', 'journeys', 'pipeline', 'towers', 'bots', 'verify', 'results', 'drip'],
      focus: ['apiserver', 'import', 'campaign', 'journeys', 'bots', 'verify', 'pipeline', 'results'], hot: ['pipeline'],
      stats: { path: 'All doors', reach: 'one pipeline', built: 'Campaigns for bulk' },
      flows: [
        { path: ['contacts', 'import', 'lists', 'campaign', 'pipeline', 'towers'], kind: 'msg', n: 3 },
        { path: ['apiserver', 'coalescer', 'pipeline'], kind: 'msg', n: 2 },
      ],
      pills: [
        { at: 'towers', text: 'same gate, same hold', icon: 'filter' },
      ],
      changed: [
        { sign: '~', text: 'Bulk today: import plus campaign' },
        { sign: '~', text: 'API: one number a call, batched' },
      ],
      body: ['<ul><li>A few messages from the customer’s own system: the send API, batched behind the scenes.</li><li>A list of lakhs: import, then a campaign, paced by drip, quiet hours and caps.</li><li>Sequences per contact: journeys. Replies: chatbots and the inbox. Login codes: Verify.</li><li>Every result comes back by webhook, live stream, report or S3.</li></ul>'],
      idea: 'Relay’s bulk door today is the dashboard campaign. A customer who wants bulk by API sends one number per call, and Relay batches the calls for them.' },
  ],
});

/* Lesson 2, "The throughput we provide, layer by layer". A zigzag down four ceilings on the same
   lattice, read left to right:

     campaigns [-1,11.6] · customer [-1,7.4] → Redis [-1,3.2] (→ daily cap [-1,-1])
       → pipeline [3.2,3.2] → bind 1 [7.4,3.2] → operator A [11.6,3.2] → handsets [11.6,7.4]
                            → bind 2 [7.4,-1]  → operator B [11.6,-1]
     competitors [11.6,11.6], in front of the handsets

   Lanes: the bind's window and the OTP lane, both in front of bind 1 so its height hides neither. */
RELAY.lesson({
  id: 'throughput-we-provide', chapter: 'scale', order: 0.2, title: 'The throughput we provide, layer by layer', minutes: 10, level: 'Intermediate',
  summary: 'One message passes four ceilings on its way to a phone, and the lowest one wins: the API budget, Relay’s pipeline, each operator bind, and the operators and handsets. What Relay can honestly promise today.',
  learn: [
    { text: 'The four ceilings, and why the lowest sets the pace', at: 0 },
    { text: 'What 14,580 and 22,280 messages a second measured, and under what conditions', at: 2 },
    { text: 'Why one bind with a window of 10 tops out near 333 a second at 30 ms', at: 3 },
    { text: 'How throughput grows, and how to read competitors’ claims', at: 6 },
  ],
  stats: [
    { id: 'layer', label: 'Ceiling', icon: 'layers' },
    { id: 'rate', label: 'Limit', icon: 'gauge' },
    { id: 'lowest', label: 'Lowest so far', icon: 'filter' },
  ],

  scene: {
    label: 'Four ceilings between a customer and a phone',
    nodes: [
      { id: 'campaigns', kind: 'block', at: [-1, 11.6], tone: 'blue', icon: 'send', label: 'Campaigns', sub: 'pages of 500', size: 1.6, height: 0.9 },
      { id: 'apiclient', kind: 'server', at: [-1, 7.4], tone: 'slate', icon: 'key', label: 'Customer', sub: 'API key' },
      { id: 'rate', kind: 'db', at: [-1, 3.2], tone: 'rose', icon: 'gauge', label: 'Redis', sub: 'send rate' },
      { id: 'cap', kind: 'block', at: [-1, -1], tone: 'violet', icon: 'filter', label: 'Daily cap', sub: 'Relay staff', size: 1.6, height: 0.9 },
      { id: 'pipeline', kind: 'block', at: [3.2, 3.2], tone: 'blue', icon: 'cpu', label: 'Relay\npipeline', sub: '2 CPU tested' },
      { id: 'bind1', kind: 'block', at: [7.4, 3.2], tone: 'orange', icon: 'plug', label: 'Bind 1', sub: 'SMPP session' },
      { id: 'bind2', kind: 'block', at: [7.4, -1], tone: 'orange', icon: 'plug', label: 'Bind 2', sub: 'one more', size: 1.6, height: 0.9 },
      { id: 't1', kind: 'tower', at: [11.6, 3.2], tone: 'orange', label: 'Operator A', sub: 'SMSC' },
      { id: 't2', kind: 'tower', at: [11.6, -1], tone: 'orange', label: 'Operator B', sub: 'SMSC' },
      { id: 'phones', kind: 'crowd', at: [11.6, 7.4], size: [3, 2], count: 12, tone: 'mint', label: 'Handsets', sub: 'store and forward' },
      { id: 'rivals', kind: 'block', at: [11.6, 11.6], tone: 'slate', icon: 'building', label: 'Competitors', sub: 'self-reported', size: 1.6, height: 0.9 },
    ],
    wires: [
      { id: 'w-api-rate', from: 'apiclient', to: 'rate', via: [] },
      { id: 'w-rate-cap', from: 'rate', to: 'cap', via: [], dash: true },
      { id: 'w-rate-pipeline', from: 'rate', to: 'pipeline', via: [] },
      { id: 'w-campaigns-pipeline', from: 'campaigns', to: 'pipeline', via: [[1.1, 11.6], [1.1, 3.2]] },
      { id: 'w-pipeline-bind1', from: 'pipeline', to: 'bind1', via: [] },
      { id: 'w-pipeline-bind2', from: 'pipeline', to: 'bind2', via: [[5.3, 3.2], [5.3, -1]] },
      { id: 'w-bind1-t1', from: 'bind1', to: 't1', via: [] },
      { id: 'w-bind2-t2', from: 'bind2', to: 't2', via: [] },
      { id: 'w-t1-phones', from: 't1', to: 'phones', via: [] },
      { id: 'w-t2-phones', from: 't2', to: 'phones', via: [[13.4, -1], [13.4, 7.4]] },
    ],
    lanes: [
      { id: 'window', from: [5.4, 5.5], to: [8.6, 5.5], label: 'window: 10 in flight' },
      { id: 'otp', from: [5.4, 6.7], to: [8.6, 6.7], label: 'priority first' },
    ],
  },

  steps: [
    { title: 'How fast can Relay send?', short: 'The question', tag: 'Problem',
      show: ['apiclient', 'rate', 'pipeline', 'bind1', 't1', 'phones'],
      focus: ['apiclient', 'rate', 'pipeline', 'bind1', 't1', 'phones'],
      stats: { layer: '1 to 4', rate: '?', lowest: '–' },
      flows: [{ path: ['apiclient', 'rate', 'pipeline', 'bind1', 't1', 'phones'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'pipeline', text: 'four ceilings', icon: 'layers' },
        { at: 'phones', text: 'the lowest one wins', icon: 'filter' },
      ],
      changed: [
        { sign: '+', text: 'One message, four ceilings' },
        { sign: '+', text: 'The slowest sets the pace' },
      ],
      body: ['A customer planning a 5 lakh campaign asks how fast it will go. There is no single number. A message passes four ceilings on its way to a phone, and the lowest one sets the pace for everything behind it.',
        '<ol><li>The API budget and daily cap Relay gives each customer.</li><li>Relay’s own pipeline.</li><li>Each connection to an operator, called a bind.</li><li>The operator’s network and the handsets themselves.</li></ol>'],
      idea: 'Throughput is the lowest ceiling on the path, not the biggest number on a slide.' },

    { title: 'Ceiling 1: the budget Relay gives each customer', short: 'API budget', tag: 'How it works',
      show: ['campaigns', 'apiclient', 'rate', 'cap', 'pipeline'],
      focus: ['apiclient', 'rate', 'cap'], hot: ['rate'],
      stats: { layer: '1 · API budget', rate: '25,000/s a tenant', lowest: '25,000/s' },
      flows: [
        { path: ['apiclient', 'rate', 'pipeline'], kind: 'msg', n: 3 },
        { path: ['rate', 'cap'], kind: 'ok', n: 1, delay: 0.4 },
      ],
      pills: [
        { at: 'rate', text: '25,000/s live · 20 test', icon: 'gauge' },
        { at: 'cap', text: 'over the cap: 429', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Per-second budget per tenant, in Redis' },
        { sign: '+', text: 'Daily cap and share, set by Relay staff' },
        { sign: '~', text: 'Campaigns: cap and share, no per-second' },
      ],
      body: ['Each customer (a tenant) gets a per-second budget for API sends, counted in Redis: <code>SEND_RATE_PER_SECOND</code>, 25,000 a second by default on live keys, 20 on test keys. Past it, a call gets 429 <code>rate_limited</code>. If Redis is down, the send is allowed.',
        'Relay’s staff can also set a daily ceiling and a share of each send from the server command line. API sends check the ceiling. Campaigns and journeys apply both, and clip the estimate to fit, so the number approved is the number sent. Campaigns skip the per-second budget.'],
      refs: ['internal/platform/config/config.go::SendRatePerSecond', 'internal/api/send_ratelimit.go::Server.allowSend', 'internal/api/send_ratelimit.go::testBurst=20', 'internal/api/send_cap.go::Server.admitUnderSendCap', 'internal/sending/cap_cut.go::chooseUnderCap', 'cmd/operator-admin/main.go'] },

    { title: 'Ceiling 2: Relay’s own pipeline', short: 'Pipeline', tag: 'Numbers',
      show: ['campaigns', 'apiclient', 'rate', 'pipeline'],
      focus: ['campaigns', 'pipeline'], hot: ['pipeline'],
      stats: { layer: '2 · Pipeline', rate: '14,580–22,280/s', lowest: { v: '14,580/s', tone: 'good' } },
      flows: [{ path: ['campaigns', 'pipeline'], kind: 'msg', n: 5 }],
      pills: [
        { at: 'pipeline', text: '22,280/s: 10 campaigns', icon: 'bolt' },
        { at: 'campaigns', text: 'one campaign: 14,580', icon: 'send' },
      ],
      changed: [
        { sign: '+', text: 'Merged code: 14,580 one, 22,280 ten' },
        { sign: '~', text: '2 CPU, 8 GB, a simulated operator' },
        { sign: '-', text: 'Earlier run, d0828a9: 10,736 and 18,694' },
      ],
      body: ['The pipeline is everything Relay does per message: checks, wallet hold, writing the message, submitting it, settling its receipt. On a local copy of production limited to 2 CPUs and 8 GB, the hardening branch, now merged and live, carried 14,580 messages a second for one campaign of 2 lakh and 22,196–22,280 for ten.',
        'The conditions matter: a simulated operator answering in 30 ms over 8 binds, each with a window of 100 (production’s default is 10), receipts after 2 seconds, 5% failures. Every message settled and every wallet balanced. 32 binds carried 25,951–26,703.',
        'At production’s window of 10, those 8 binds would cap near 2,667 a second. An earlier run of <code>d0828a9</code> carried 10,736 and 18,694. The code before that carried 2,406–3,410 for one campaign, because a page went to one bind after another.'],
      refs: ['internal/store/recent_sends.go::RecentSends', 'internal/sending/settler.go::Settler', 'scripts/local-stack.sh', 'documentation/throughput-study/architecture-and-tests.md', 'documentation/throughput-study/REPORT.md', 'documentation/hardening-2026-12-20/REPORT.md'] },

    { title: 'Ceiling 3: each operator bind', short: 'One bind', tag: 'How it works',
      show: ['pipeline', 'bind1', 't1', 'window'],
      focus: ['bind1', 't1', 'window'], hot: ['bind1'],
      stats: { layer: '3 · One bind', rate: '≈333/s at 30 ms', lowest: { v: '≈333/s a bind', tone: 'bad' } },
      flows: [
        { path: ['pipeline', 'bind1', 't1'], kind: 'msg', n: 4 },
        { path: ['t1', 'bind1'], kind: 'ok', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'bind1', text: 'max_tps permissions', icon: 'gauge' },
        { at: 't1', text: '10 ÷ 30 ms ≈ 333/s', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'max_tps: the contracted rate' },
        { sign: '+', text: 'Window: answers awaited at once' },
        { sign: '+', text: 'Airtel’s 500/s needs a window of 15+' },
      ],
      body: ['SMPP is the protocol operators accept bulk SMS over. A bind is one SMPP session to an operator’s message centre (SMSC). Each Relay bind is limited twice. First by <code>max_tps</code>, the messages a second the operator contracted: a ticker hands out that many send permissions a second.',
        'Second by its window: how many messages may await the operator’s answer at once. The SMPP specification recommends no more than 10, Relay’s default. A window of 10 and answers in 30 ms allow about 10 ÷ 0.03 ≈ 333 a second; at 200 ms, 50 (our arithmetic).',
        'Airtel quotes 500–600 a second per connection. At the default window, a bind reaches 500 only if Airtel answers in under 20 ms; at 30 ms it needs a window of 15, at 100 ms one of 50.'],
      refs: ['documentation/airtel/throughput.md', 'internal/connector/smpp.go::MaxTPS', 'internal/connector/smpp.go::SMPPBind.issueTokens', 'internal/connector/smpp.go::tokenInterval', 'db/migrations/00039_operator_connections.sql::window_size'],
      sources: [
        { title: 'SMPP v3.4 specification, §2.5.2 (window of 10)', url: 'https://smpp.org/SMPP_v3_4_Issue1_2.pdf', date: '1999-10-12' },
      ] },

    { title: 'One-time codes go first', short: 'OTP lane', tag: 'Key idea',
      show: ['pipeline', 'bind1', 't1', 'window', 'otp'],
      focus: ['bind1', 'otp', 'window'], hot: ['bind1'],
      stats: { layer: '3 · One bind', rate: 'OTP first', lowest: '≈333/s a bind' },
      flows: [
        { path: ['pipeline', 'bind1', 't1'], kind: 'msg', n: 4 },
        { path: ['pipeline', 'bind1', 't1'], kind: 'ok', n: 1, delay: 0.5, label: 'OTP' },
      ],
      pills: [
        { at: 'bind1', text: 'one slot kept for OTP', icon: 'lock' },
        { at: 't1', text: 'bulk: 1 in 5 at least', icon: 'layers' },
      ],
      changed: [
        { sign: '+', text: 'Priority takes the next permission' },
        { sign: '+', text: 'One window slot reserved' },
        { sign: '~', text: 'Bulk still gets 1 in every 5' },
      ],
      body: ['A login code stuck behind a 5 lakh campaign is useless. So each bind splits its permissions: a waiting priority message, such as a Verify code, takes the next one. Bulk traffic still gets at least one permission in every 5 while codes wait, so a flood of codes cannot silence a campaign.',
        'The window is split too: bulk traffic may fill all but one slot, so a code always finds room. With a window of 1 there is nothing to reserve, and the code waits for the one message in flight.'],
      refs: ['internal/connector/smpp.go::SMPPBind.issueToken', 'internal/connector/smpp.go::bulkFloor=5', 'internal/connector/smpp.go::SMPPBind.exchange', 'internal/api/verify.go::Server.CreateVerification'] },

    { title: 'Ceiling 4: operators and handsets', short: 'Operators', tag: 'How it works',
      show: ['pipeline', 'bind1', 't1', 'phones'],
      focus: ['bind1', 't1', 'phones'], hot: ['t1'],
      stats: { layer: '4 · Operator, handset', rate: 'Airtel: 500–600/s', lowest: { v: 'per contract', tone: 'bad' } },
      flows: [
        { path: ['bind1', 't1'], kind: 'msg', n: 3 },
        { path: ['t1', 'bind1'], kind: 'fail', n: 1, delay: 0.6, label: '0x58' },
        { path: ['t1', 'phones'], kind: 'msg', n: 2, delay: 1 },
      ],
      pills: [
        { at: 't1', text: 'Airtel: 500–600/s', icon: 'gauge' },
        { at: 'phones', text: 'phone off: held', icon: 'hourglass' },
        { at: 'bind1', text: '250 ms → 4 s, 6 retries', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'Airtel: 500–600/s, 1,000 at most' },
        { sign: '~', text: 'Throttled: back off, retry 6 times' },
        { sign: '~', text: 'Into the operator is not on the phone' },
      ],
      body: ['Indian operators publish no rate; it is set in each contract. Airtel has told us in writing: 500–600 a second per connection, 1,000 for very high traffic, as many binds as it approves, and no SMS sandbox. Whether “per connection” means one bind or the whole account is still to confirm.',
        'An operator over its limit answers 0x58 (throttled) or 0x14 (queue full). Relay waits 250 ms, doubling up to 4 s, and refuses the message after 6 retries. A switched-off phone is the network’s problem: the SMSC holds the message and retries.',
        'Limits count segments, not messages: a three-part SMS uses three units. Every commercial message is also checked against DLT, India’s registry of senders and templates, and no one publishes how long that takes.'],
      refs: ['documentation/airtel/throughput.md', 'internal/connector/smpp.go::SMPPBind.exchangeThrottled', 'internal/connector/smpp.go::throttleRetries=6', 'internal/connector/smpp.go::throttleBackoff=250 * time.Millisecond', 'internal/connector/smpp.go::throttleBackoffMax=4 * time.Second'],
      sources: [
        { title: 'SMPP v3.4 specification, Table 5-2 (ESME_RTHROTTLED, ESME_RMSGQFUL)', url: 'https://smpp.org/SMPP_v3_4_Issue1_2.pdf', date: '1999-10-12' },
        { title: 'TRAI: Advice to senders', url: 'https://trai.gov.in/advice-to-senders', date: '2026-12-17' },
        { title: 'Wikipedia: SMS technical realisation (GSM), store and forward', url: 'https://en.wikipedia.org/wiki/Short_Message_Service_technical_realisation_(GSM)', date: 'accessed 2026-12-20' },
        { title: 'AWS End User Messaging: message parts per second', url: 'https://docs.aws.amazon.com/sms-voice/latest/userguide/sms-limitations-mps.html', date: 'accessed 2026-12-20' },
      ] },

    { title: 'How throughput grows', short: 'Growing', tag: 'How it works',
      show: ['campaigns', 'apiclient', 'rate', 'pipeline', 'bind1', 'bind2', 't1', 't2', 'phones', 'window', 'otp'],
      focus: ['pipeline', 'bind1', 'bind2', 't1', 't2'], hot: ['bind2'],
      stats: { layer: 'Growing', rate: 'sum of the binds', lowest: 'binds × max_tps' },
      flows: [
        { path: ['pipeline', 'bind1', 't1', 'phones'], kind: 'msg', n: 3 },
        { path: ['pipeline', 'bind2', 't2', 'phones'], kind: 'msg', n: 3 },
      ],
      pills: [
        { at: 'bind2', text: 'binds in turn', icon: 'layers' },
        { at: 'pipeline', text: '4 CPUs: SMS flat', icon: 'cpu' },
      ],
      changed: [
        { sign: '+', text: 'More binds, used in turn' },
        { sign: '~', text: 'All binds at once since d0828a9' },
        { sign: '~', text: '4 CPUs: SMS flat, RCS up' },
      ],
      body: ['Route capacity grows with binds. Operators contract parallel sessions; Relay deals an operator’s messages across its binds in turn (round robin), in equal shares whatever each bind’s <code>max_tps</code>. Since <code>d0828a9</code> it submits to all of them at once; before, a page went to one bind after another.',
        'More operators bring more binds, each with its own <code>max_tps</code> and window. More CPUs in one box help little: SMS stayed near 26,700 a second from 2 to 4 CPUs, while settled RCS rose with cores. Beyond one box needs several processes, which are not built.'],
      refs: ['internal/connector/smpp.go::SMPPRouter.Submit', 'internal/connector/smpp.go::SMPPRouter.Sync', 'documentation/throughput-study/architecture-and-tests.md'],
      sources: [
        { title: 'Sinch Support: Throughput (two binds, 10 pending)', url: 'https://support.sinch.com/hc/en-us/articles/53315665367187-Throughput', date: '2026-07-09' },
      ] },

    { title: 'What competitors claim', short: 'Competitors', tag: 'Case',
      show: ['pipeline', 'bind1', 'bind2', 't1', 't2', 'phones', 'rivals'],
      focus: ['rivals', 'bind1', 'bind2'], hot: ['rivals'],
      stats: { layer: 'Compared', rate: '10–20/s a bind', lowest: 'self-reported' },
      pills: [
        { at: 'rivals', text: 'all self-reported', icon: 'alert', warn: true },
        { at: 'bind1', text: 'Twilio: 20/s a bind', icon: 'plug' },
        { at: 'bind2', text: 'Sinch: 10/s a bind', icon: 'plug' },
      ],
      changed: [
        { sign: '+', text: 'Platform claims: Gupshup 10,000 TPS' },
        { sign: '+', text: 'Bind defaults: Twilio 20/s, Sinch 10/s' },
        { sign: '-', text: 'No one publishes India per-bind rates' },
      ],
      body: ['Gupshup says it scales to 10,000 TPS (transactions a second) for peak-season campaigns, without naming a channel. Twilio’s SMPP defaults are 20 segments a second per bind and 5 binds; Sinch’s are 10 a second per bind and 2 binds, both raised on request. Infobip allows 4 sessions and claims no other limit.',
        'These are each vendor’s own figures, and none publishes a per-bind rate for Indian operators. They sell platform capacity; route capacity is set in each operator contract. Compare Relay the same way.'],
      sources: [
        { title: 'Gupshup: Conversation Cloud, Communicate', url: 'https://www.gupshup.ai/conversation-cloud/communicate', date: 'accessed 2026-12-20' },
        { title: 'Twilio: SMPP initial setup and connection', url: 'https://www.twilio.com/docs/smpp/initial-setup-and-connection', date: 'accessed 2026-12-20' },
        { title: 'Sinch: SMPP', url: 'https://developers.sinch.com/docs/sms/smppold', date: 'accessed 2026-12-20' },
        { title: 'Infobip: SMPP specification', url: 'https://www.infobip.com/docs/essentials/api-essentials/smpp-specification', date: 'accessed 2026-12-20' },
      ] },

    { title: 'Five lakh messages through real binds', short: 'Worked case', tag: 'Case',
      show: ['campaigns', 'apiclient', 'rate', 'pipeline', 'bind1', 'bind2', 't1', 't2', 'phones'],
      focus: ['campaigns', 'pipeline', 'bind1', 'bind2'], hot: ['campaigns'],
      stats: { layer: 'Airtel bind', rate: '500/s quoted', lowest: { v: '≈17 minutes', tone: 'bad' } },
      flows: [
        { path: ['campaigns', 'pipeline'], kind: 'msg', n: 5 },
        { path: ['pipeline', 'bind1', 't1'], kind: 'msg', n: 1 },
        { path: ['pipeline', 'bind2', 't2'], kind: 'msg', n: 1, delay: 0.5 },
      ],
      pills: [
        { at: 'pipeline', text: 'one campaign: 14,580/s', icon: 'bolt' },
        { at: 'campaigns', text: '5,00,000 messages', icon: 'send' },
        { at: 't2', text: '1,000 s at 500/s', icon: 'gauge' },
      ],
      changed: [
        { sign: '~', text: 'Relay alone: 14,580/s, one campaign' },
        { sign: '+', text: 'Airtel at 500/s: about 17 minutes' },
        { sign: '~', text: 'Two segments: twice as long' },
      ],
      body: ['Take the 5 lakh campaign. Relay alone carried one campaign at 14,580 a second, so the route sets the pace. At Airtel’s quoted 500 a second, single-part messages take 1,000 seconds, about 17 minutes; on two binds at 500 each, if the limit is per bind, about 8 (our arithmetic).',
        'A two-segment message uses two units of the rate, so it takes twice as long. The honest answer to “how fast?” is the sum of the binds’ <code>max_tps</code>, divided by segments per message, capped by Relay’s own ceiling.'],
      refs: ['documentation/airtel/throughput.md', 'documentation/throughput-study/architecture-and-tests.md'],
      sources: [
        { title: 'AWS End User Messaging: message parts per second', url: 'https://docs.aws.amazon.com/sms-voice/latest/userguide/sms-limitations-mps.html', date: 'accessed 2026-12-20' },
      ] },

    { title: 'What Relay can promise today', short: 'Summary', tag: 'Insight',
      show: ['campaigns', 'apiclient', 'rate', 'cap', 'pipeline', 'bind1', 'bind2', 't1', 't2', 'phones', 'window', 'otp'],
      focus: ['rate', 'pipeline', 'bind1', 'bind2', 't1', 't2', 'phones'], hot: ['pipeline'],
      stats: { layer: 'All four', rate: 'lowest wins', lowest: 'the binds held' },
      flows: [
        { path: ['apiclient', 'rate', 'pipeline', 'bind1', 't1', 'phones'], kind: 'msg', n: 2 },
        { path: ['campaigns', 'pipeline', 'bind2', 't2', 'phones'], kind: 'msg', n: 2 },
      ],
      pills: [
        { at: 'pipeline', text: 'measured, simulated', icon: 'cpu' },
        { at: 'phones', text: 'live binds: unverified', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '~', text: 'Promise pipeline capacity' },
        { sign: '~', text: 'Quote route speed per contract' },
        { sign: '-', text: 'No measured handset rate yet' },
      ],
      body: ['<ul><li>API budget: 25,000 sends a second per customer, set by Relay.</li><li>Pipeline: 14,580 messages a second for one campaign and 22,280 for ten, the merged code on 2 CPUs against a simulated operator.</li><li>Handsets: the sum of the binds Relay holds, each at its contracted <code>max_tps</code>. Airtel quotes 500–600 a second per connection, 1,000 for very high traffic.</li></ul>',
        'Whether production holds live operator binds today is unverified, and so is any delivered-to-handset rate. Until both are measured, promise the pipeline as capacity and quote route speed per operator contract.'],
      idea: 'Sell platform capacity and route capacity separately, as the big vendors do: one is Relay’s to prove, the other is the operator’s to grant.',
      refs: ['documentation/throughput-study/architecture-and-tests.md'] },
  ],
});
