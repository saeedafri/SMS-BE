/* Chapter: scale. "What each operator allows, and what to ask next": every operator's own
   document, read for one thing, how fast it lets Relay send.

   Sits after "The throughput we provide" (0.2) in lessons/volume.js. Facts come from
   documentation/throughput-study/hundred-crore.md §3, §4 and §9, and from
   documentation/airtel/throughput.md (Airtel's written answers); Relay's measured throughput and its
   RCS behaviour at b597a22 (several accounts, a limiter, 429 retried, webhooks through the receipt
   log) from documentation/throughput-study/architecture-and-tests.md. Operator documents in the repo
   are cited as file refs where their names have no spaces; the others are named in the text with
   page numbers. Relay's own behaviour cites the code. Labels in the text: documented (an
   operator's or Google's text), measured (a run in the repo), our arithmetic, unconfirmed.

   Scene, read left to right on screen (gx − gy grows to the right):

     Relay [-1,4] → SMS towers on the column gx = 4: Airtel SMSC [4,-1], VIDEOCON [4,2],
                    Jio·Vi·BSNL [4,5] → handsets [11.6,2]
     Relay → trunk gy = 7 → RCS platforms on the row gy = 9: Airtel IQ [0.5,9], Jio JBM [3.5,9],
             Vi RBM [6.5,9], TrustSignal [9.5,9] → trunk gy = 11 → Google RBM [11.6,11] → handsets
     Lane in front of Google: India's promotional sending hours. */
{
const DOC = 'documentation/throughput-study/hundred-crore.md';
const AIRTEL = 'documentation/airtel/throughput.md';
const ARCH = 'documentation/throughput-study/architecture-and-tests.md';
const RCS_NOW = ['internal/connector/rcs_router.go::RCSRouter', 'internal/connector/rcs_limiter.go::DefaultRCSRate', 'db/migrations/00104_rcs_connection_rate.sql', 'db/migrations/00105_rcs_connections_per_carrier.sql'];
const G_CASES = { title: 'Google RBM: agent use cases (India traffic limits)', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/agent-use-cases', date: 'accessed 2026-12-20' };
const G_SEND = { title: 'Google RBM: send messages', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/build/messages/send', date: 'accessed 2026-12-20' };
const G_CAPS = { title: 'Google RBM: capabilities', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/build/capabilities', date: 'accessed 2026-12-20' };
const SMS_NODES = ['relay', 'airtel', 'videocon', 'others', 'phones'];
const RCS_NODES = ['relay', 'iq', 'jbm', 'vi', 'ts', 'google', 'phones'];

RELAY.lesson({
  id: 'operator-limits', chapter: 'scale', order: 0.22, title: 'What each operator allows, and what to ask next', minutes: 12, level: 'Intermediate',
  summary: 'Each operator’s own document, read for one thing: how fast it lets Relay send. Airtel SMS and RCS, Jio JBM, Vi RBM, TrustSignal, Google RBM, VIDEOCON and the rest; then what Relay can provide, is providing, may use and can sustain, and what to ask as volume grows.',
  learn: [
    { text: 'What Airtel’s SMS answer says, and what it leaves open', at: 1 },
    { text: 'How Airtel IQ, Jio and Vi limit RCS sends, and how each says “too fast”', at: 3 },
    { text: 'What Google allows a promotional agent per user, and when', at: 8 },
    { text: 'Relay’s four numbers for SMS and for RCS today', at: 10 },
    { text: 'The questions to send each operator as volume grows', at: 12 },
  ],
  stats: [
    { id: 'op', label: 'Operator', icon: 'antenna' },
    { id: 'limit', label: 'Documented limit', icon: 'gauge' },
    { id: 'open', label: 'Open question', icon: 'alert' },
  ],

  scene: {
    label: 'Every operator’s limit around Relay',
    nodes: [
      { id: 'relay', kind: 'block', at: [-1, 4], tone: 'blue', icon: 'cpu', label: 'Relay', sub: 'control-api' },
      { id: 'airtel', kind: 'tower', at: [4, -1], tone: 'orange', label: 'Airtel SMSC', sub: 'SMPP' },
      { id: 'videocon', kind: 'tower', at: [4, 2.5], tone: 'orange', label: 'VIDEOCON', sub: 'SMPP' },
      { id: 'others', kind: 'tower', at: [4, 6], tone: 'orange', label: 'Jio, Vi, BSNL', sub: 'SMS' },
      { id: 'iq', kind: 'block', at: [-1, 10], tone: 'orange', icon: 'message', label: 'Airtel IQ', sub: 'RCS API', size: 1.5, height: 0.9 },
      { id: 'jbm', kind: 'block', at: [2.5, 10], tone: 'orange', icon: 'message', label: 'Jio JBM', sub: 'RCS API', size: 1.5, height: 0.9 },
      { id: 'vi', kind: 'block', at: [6, 10], tone: 'orange', icon: 'message', label: 'Vi RBM', sub: 'Dotgo', size: 1.5, height: 0.9 },
      { id: 'ts', kind: 'block', at: [9.5, 10], tone: 'sand', icon: 'route', label: 'TrustSignal', sub: 'aggregator', size: 1.5, height: 0.9 },
      { id: 'google', kind: 'block', at: [13, 10], tone: 'green', icon: 'cloud', label: 'Google RBM', sub: 'under all RCS', size: 1.6, height: 0.9 },
      { id: 'phones', kind: 'crowd', at: [11.6, 2.5], size: [3, 2], count: 12, tone: 'mint', label: 'Handsets', sub: 'India' },
    ],
    wires: [
      { id: 'w-relay-airtel', from: 'relay', to: 'airtel', via: [[-1, -1]] },
      { id: 'w-relay-videocon', from: 'relay', to: 'videocon', via: [[-1, 2.5]] },
      { id: 'w-relay-others', from: 'relay', to: 'others', via: [[-1, 6]] },
      { id: 'w-airtel-phones', from: 'airtel', to: 'phones', via: [[11.6, -1]] },
      { id: 'w-videocon-phones', from: 'videocon', to: 'phones', via: [] },
      { id: 'w-others-phones', from: 'others', to: 'phones', via: [[11.6, 6]] },
      { id: 'w-relay-iq', from: 'relay', to: 'iq', via: [] },
      { id: 'w-relay-jbm', from: 'relay', to: 'jbm', via: [[-1, 8], [2.5, 8]] },
      { id: 'w-relay-vi', from: 'relay', to: 'vi', via: [[-1, 8], [6, 8]] },
      { id: 'w-relay-ts', from: 'relay', to: 'ts', via: [[-1, 8], [9.5, 8]] },
      { id: 'w-iq-google', from: 'iq', to: 'google', via: [[-1, 12.5], [13, 12.5]] },
      { id: 'w-jbm-google', from: 'jbm', to: 'google', via: [[2.5, 12.5], [13, 12.5]] },
      { id: 'w-vi-google', from: 'vi', to: 'google', via: [[6, 12.5], [13, 12.5]] },
      { id: 'w-ts-google', from: 'ts', to: 'google', via: [[9.5, 12.5], [13, 12.5]] },
      { id: 'w-google-phones', from: 'google', to: 'phones', via: [[13, 2.5]] },
    ],
    lanes: [
      { id: 'hours', from: [6, 13.4], to: [11, 13.4], label: 'promo: 7 am–10 pm' },
    ],
  },

  steps: [
    { title: 'Every operator sets its own limit', short: 'The map', tag: 'Problem',
      show: [...SMS_NODES, 'iq', 'jbm', 'vi', 'ts', 'google'],
      focus: ['relay', 'airtel', 'iq', 'google'],
      stats: { op: 'SMS and RCS', limit: 'each its own unit', open: { v: 'most give no figure', tone: 'bad' } },
      flows: [
        { path: ['relay', 'airtel', 'phones'], kind: 'msg', n: 3 },
        { path: ['relay', 'jbm', 'google', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
      ],
      pills: [
        { at: 'airtel', text: 'SMS: SMPP binds', icon: 'plug' },
        { at: 'google', text: 'RCS: all via Google', icon: 'cloud' },
      ],
      changed: [
        { sign: '+', text: 'SMS: operators’ SMSCs over SMPP' },
        { sign: '+', text: 'RCS: operator platforms on Google' },
        { sign: '~', text: 'Each limit in its own unit' },
      ],
      body: ['Relay sends SMS to operators’ SMSCs (message centres) over SMPP, the bulk SMS protocol, and RCS (rich messages) through each operator’s RBM platform, which runs on Google’s. Each sets its own speed limit, in its own unit, in its own document. Some publish a figure; most do not.',
        'This lesson reads each operator’s own text, then puts four numbers side by side: what Relay can provide, what it is providing, what the operator lets us use, and what can be sustained. Last, the questions to send as throughput grows.',
        'Labels used: <b>documented</b> (an operator’s or Google’s text), <b>measured</b> (a run in the repo), <b>our arithmetic</b>, <b>unconfirmed</b>.'],
      idea: 'The lowest documented limit on a route sets its speed. A limit nobody has written down is a question, not a number.',
      refs: [DOC, AIRTEL] },

    { title: 'Airtel SMS: a written answer, not a document', short: 'Airtel SMS', tag: 'Case',
      show: ['relay', 'airtel', 'phones'],
      focus: ['relay', 'airtel', 'phones'], hot: ['airtel'],
      stats: { op: 'Airtel SMS', limit: '500–600 TPS, 1,000 max', open: { v: 'per bind or account?', tone: 'bad' } },
      flows: [{ path: ['relay', 'airtel', 'phones'], kind: 'msg', n: 4 }],
      pills: [
        { at: 'airtel', text: '500–600 TPS · 1,000 max', icon: 'gauge' },
        { at: 'relay', text: 'binds: each approved', icon: 'plug' },
        { at: 'phones', text: 'no SMS sandbox', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: '500–600 TPS a connection' },
        { sign: '+', text: 'Binds: no limit, each approved' },
        { sign: '-', text: 'No sandbox, no status code list' },
      ],
      body: ['Airtel answered our questions in writing. SMS: 500–600 TPS (transactions per second; in SMPP one transaction is one message part) per connection, 1,000 at most for very high traffic. Binds (SMPP sessions): no limit, but Airtel approves each one. No SMS sandbox, so the first speed test runs on the live route.',
        '<b>Unconfirmed</b>: whether “per connection” means per bind or per account across all its binds. <b>Not sent yet</b>: the delivery-status code list and the SMPP interface document. Only the error code sheet (<i>Airtel SMS Error Code Sheet Updated.xlsx</i>) arrived.',
        'Relay can already hold several binds for one Airtel account, told apart by label.'],
      idea: 'Airtel’s figure is per second. Whether it is per bind or per account decides how many binds 100 crore a day needs.',
      refs: [AIRTEL, DOC, 'db/migrations/00092_sessions_per_account.sql'] },

    { title: 'Airtel throttles twice: on submit and in the receipt', short: 'Throttling', tag: 'How it works',
      show: ['relay', 'airtel', 'phones'],
      focus: ['relay', 'airtel'], hot: ['airtel'],
      stats: { op: 'Airtel SMS', limit: { v: 'over TPS: error 88', tone: 'bad' }, open: { v: 'retry 9020 or not?', tone: 'bad' } },
      flows: [
        { path: ['relay', 'airtel'], kind: 'msg', n: 2 },
        { path: ['airtel', 'relay'], kind: 'fail', n: 1, delay: 0.5, label: '88' },
        { path: ['airtel', 'phones'], kind: 'msg', n: 1, delay: 0.9 },
        { path: ['airtel', 'relay'], kind: 'dlr', n: 1, delay: 1.4, label: 'REJECTD 88' },
      ],
      pills: [
        { at: 'airtel', text: '88 on submit or receipt', icon: 'alert', warn: true },
        { at: 'relay', text: '88: 6 retries, refund', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'On submit: 88, or 9020 queue full' },
        { sign: '+', text: 'In a receipt: REJECTD, err 88 or 20' },
        { sign: '~', text: 'Receipt 88: undelivered, refund' },
      ],
      body: ['Send past the limit and Airtel may refuse the <code>submit_sm</code> (the SMPP send request) with 88, <code>ESME_RTHROTTLED</code>, or 9020, message queue full. Airtel’s sheet shows a second path: it accepts the message, then sends a REJECTD delivery receipt with error 88 or 20.',
        'Airtel also retries inside its own network: codes 9029 (delivery-report retry error) and 9031 (retry profile limit reached) come from there.',
        'Relay retries only 88 (<code>0x58</code>) and queue full (<code>0x14</code>) on submit, six times, then refunds; Airtel’s 9020 is not retried. A receipt with error 88 settles the message undelivered (a code like <code>REJECTD:088</code>), refunded and not sent again; the failure rule <code>fr-airtel-r88</code> explains it as <code>route_throttled</code>.'],
      idea: '“Too fast” at Airtel can arrive seconds later, as a failed receipt, not only as a refused send.',
      refs: ['documentation/airtel/source/Airtel SMS Error Code Sheet Updated.xlsx', 'internal/connector/smpp.go::SMPPBind.exchangeThrottled', 'internal/connector/smpp.go::parseDeliveryReceipt', 'db/migrations/00094_airtel_failure_codes.sql', 'documentation/airtel/sms-error-codes.md', DOC] },

    { title: 'Airtel IQ RCS: 40 a second per customer id', short: 'Airtel IQ', tag: 'Case',
      show: ['relay', 'iq', 'google', 'phones'],
      focus: ['relay', 'iq', 'google'], hot: ['iq'],
      stats: { op: 'Airtel IQ (RCS)', limit: '40 TPS; email: 200–300', open: { v: 'which applies to us?', tone: 'bad' } },
      flows: [
        { path: ['relay', 'iq', 'google', 'phones'], kind: 'msg', n: 3 },
        { path: ['iq', 'relay'], kind: 'fail', n: 1, delay: 0.8, label: '429' },
      ],
      pills: [
        { at: 'iq', text: '40 TPS · 429 above', icon: 'gauge', warn: true },
        { at: 'relay', text: 'paced; 429 retried', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: '40 TPS per customer id' },
        { sign: '+', text: 'One number per request' },
        { sign: '~', text: '429 retried; refund after 6 h' },
      ],
      body: ['Airtel IQ’s RCS API document (v2.1, p.6) sets 40 TPS per customer id by default; above it the answer is HTTP 429, and a raise is asked for by email. Airtel’s written answer says 200–300 a second, raised with Google’s approval.',
        'Each send request carries one <code>msisdn</code> (phone number); there is no bulk send (pp.29–35). Only the capability check, which asks whether a phone can take RCS, takes 500–10,000 numbers at once (p.45). An agent is linked to one customer id and refused on any other.',
        'Relay paces each account at <code>max_tps</code> (Airtel 40 if unset). Accounts split an agent by TPS only where a carrier lets an agent sit on several; more Airtel speed means more agents or a higher grant. A 429 is retried; refunded after 6 h, a full queue, a removed account, or a restart (~48 h).'],
      idea: 'Airtel IQ’s unit is one request, one number, one message. The limit belongs to the customer id.',
      refs: ['docs/Airtel IQ - RCS API Documentation.pdf', ...RCS_NOW, 'internal/connector/rcs_account.go::rcsRetryHorizon=6 * time.Hour', 'internal/connector/rcs_account.go::rcsLaterMax=200_000', 'internal/connector/rcs_account.go::RCSRouter.sendLater', 'internal/connector/rcs_throttle.go::maxRetryAfter=5 * time.Minute', ARCH, AIRTEL, DOC] },

    { title: 'Airtel IQ webhooks: no failure event', short: 'IQ webhooks', tag: 'Key idea',
      show: ['relay', 'iq', 'google', 'phones'],
      focus: ['relay', 'iq', 'phones'], hot: ['iq'],
      stats: { op: 'Airtel IQ (RCS)', limit: 'events, not a rate', open: { v: 'how failures show', tone: 'bad' } },
      flows: [
        { path: ['relay', 'iq', 'google', 'phones'], kind: 'msg', n: 2 },
        { path: ['phones', 'google', 'iq', 'relay'], kind: 'dlr', n: 2, delay: 0.9, label: 'billing update' },
      ],
      pills: [
        { at: 'iq', text: 'no failure webhook', icon: 'x', warn: true },
        { at: 'phones', text: 'first 2: billing event', icon: 'receipt' },
      ],
      changed: [
        { sign: '+', text: 'BILLING_CATEGORY_UPDATE' },
        { sign: '-', text: 'No delivery-failure event' },
        { sign: '~', text: 'Agents by API: enabled?' },
      ],
      body: ['Airtel IQ reports back by webhook: SENT, DELIVERED, READ, TTL revoke, INTERNAL_ERROR (validation only), RECEIVED and template events. No delivery-failure event exists (pp.63–65). Every event carries <code>billingCategory</code>, <code>conversationId</code> and <code>convStartTime</code>; SENT, DELIVERED and READ echo the full message.',
        'On the first two messages of a conversation, BILLING_CATEGORY_UPDATE replaces DELIVERED and READ (p.61). Code waiting only for DELIVERED would not see those two.',
        'Brands and agents (the business’s RCS identities) can be created by API (pp.68–79), yet p.6 calls onboarding concierge and self-serve “on our product roadmap”: ask whether those APIs are enabled. Template values: 30 characters at most (p.64). Google’s quotas: 429 <code>RESOURCE_EXHAUSTED</code>; 200 testers (p.67).'],
      idea: 'With no failure event, an Airtel IQ message that never delivers is only known by its silence.',
      refs: ['docs/Airtel IQ - RCS API Documentation.pdf', DOC] },

    { title: 'Jio JBM: 200 a second, shared by every brand', short: 'Jio JBM', tag: 'Case',
      show: ['relay', 'jbm', 'google', 'phones'],
      focus: ['relay', 'jbm', 'google'], hot: ['jbm'],
      stats: { op: 'Jio JBM (RCS)', limit: '≥200 TPS an account', open: { v: 'do accounts add up?', tone: 'bad' } },
      flows: [
        { path: ['relay', 'jbm', 'google', 'phones'], kind: 'msg', n: 3 },
        { path: ['jbm', 'relay'], kind: 'fail', n: 1, delay: 0.8, label: '9 · 28' },
      ],
      pills: [
        { at: 'jbm', text: '≥200 TPS per account', icon: 'gauge' },
        { at: 'relay', text: 'errors 9, 28: over TPS', icon: 'alert', warn: true },
        { at: 'google', text: 'webhooks from 38 IPs', icon: 'globe' },
      ],
      changed: [
        { sign: '+', text: '≥200 TPS per account' },
        { sign: '~', text: 'Split across brands and agents' },
        { sign: '+', text: '38 webhook source IPs' },
      ],
      body: ['Jio’s onboarding guide (<i>JBM Account onboarding & Assistant creation 3.3</i>, p.10) allocates “a minimum of 200 TPS” per account by default, divided among its brands and assistants (Jio’s word for agents). A raise takes about 3 working days.',
        'Errors (<i>API Integration Guide v2.3</i>, pp.32–33): 9 and 28, account TPS exceeded; 6, a number’s monthly limit used; 23, prepaid balance exhausted; 24, opted out. The OAuth token lasts 3,600 s (p.5).',
        'No bulk send in the API; the portal’s Campaign module is screen-only. Capability checks take 500–10,000 numbers, 600 requests a minute (p.38). Webhooks come from 38 listed source IPs (pp.7–8).'],
      idea: 'Jio’s 200 belongs to the account. Every brand and agent on it shares the same 200.',
      refs: ['docs/JBM Account onboarding & Assistant creation_3.3.pdf', 'docs/Jio Business Messaging User and API Integration Guide v2.3.pdf', DOC] },

    { title: 'Vi RBM: a limit with no number', short: 'Vi RBM', tag: 'Case',
      show: ['relay', 'vi', 'google', 'phones'],
      focus: ['relay', 'vi', 'google'], hot: ['vi'],
      stats: { op: 'Vi RBM (RCS)', limit: { v: 'account TPS, unpublished', tone: 'bad' }, open: { v: 'the TPS value', tone: 'bad' } },
      flows: [
        { path: ['relay', 'vi', 'google', 'phones'], kind: 'msg', n: 3 },
        { path: ['vi', 'relay'], kind: 'fail', n: 1, delay: 1, label: '429' },
      ],
      pills: [
        { at: 'vi', text: 'spikes +20% over 30 s', icon: 'gauge' },
        { at: 'relay', text: 'over TPS: 429', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Account TPS, +20% spikes' },
        { sign: '-', text: 'No value published' },
        { sign: '~', text: '429 over TPS; others in body' },
      ],
      body: ['Vi’s RBM API (built by Dotgo, v9, pp.64–66) groups calls. Group 1 (send, single capability check, revoke) shares an account TPS that may spike 20% above it if the 30-second total holds. Group 2 (bulk capability) is counted per minute. Neither value is published: ask Vi’s RBM support.',
        'Over the TPS of “any given account or a given agent” (p.65), Vi answers HTTP 429 (pp.65–66) or a later FAILED webhook. Other errors come in the body or a FAILED webhook (p.18, pp.42–43): <code>rate_limit</code>, <code>message_limit</code> (monthly per user), <code>curfew_hrs</code>, <code>google_rate_limit</code> (the agent’s cap on that user), <code>opted_out</code> and more.',
        'One <code>to</code> per send, and that API “will be deprecated soon” (pp.61–64). Bulk capability takes up to 10,000 (p.35); tokens, 60 requests a minute (p.9).'],
      idea: 'Vi says how its limit behaves but not how big it is. The number has to come from Vi.',
      refs: ['docs/ViRBM_RCS_APIs_Ver_9.pdf', DOC] },

    { title: 'TrustSignal: nothing documented', short: 'TrustSignal', tag: 'Case',
      show: ['relay', 'ts', 'google', 'phones'],
      focus: ['relay', 'ts', 'google'], hot: ['ts'],
      stats: { op: 'TrustSignal (RCS)', limit: { v: 'not documented', tone: 'bad' }, open: { v: 'everything', tone: 'bad' } },
      flows: [{ path: ['relay', 'ts', 'google', 'phones'], kind: 'msg', n: 3 }],
      pills: [
        { at: 'ts', text: 'no API document', icon: 'alert', warn: true },
        { at: 'google', text: 'bounded by operators', icon: 'filter' },
      ],
      changed: [
        { sign: '-', text: 'No rate, bulk or 429 rules' },
        { sign: '~', text: 'Sends via operators’ RBM' },
      ],
      body: ['TrustSignal (Sigmo) is an aggregator: it sends through the same operators’ RBM platforms, so its delivery rate is bounded by theirs. No API document for it is in the repo.',
        'Its rate limit, bulk size (<code>bulk_with_fallback</code>), 429 behaviour and webhook retries are open questions in our own requirements list (items 34–35, pp.4, 11, 13). It also names SMS endpoints <code>/v1/sms/multi</code> and <code>/v1/sms/params</code> (p.14).'],
      idea: 'An aggregator cannot deliver faster than the operators it sends through.',
      refs: ['docs/TRUSTSIGNAL_REQUIREMENTS.pdf', DOC] },

    { title: 'Google RBM: no send rate, but promotional caps', short: 'Google RBM', tag: 'Key idea',
      show: RCS_NODES.concat('hours'),
      focus: ['google', 'phones', 'hours'], hot: ['google'],
      stats: { op: 'Google RBM', limit: 'no send rate published', open: { v: 'LOW to HIGH: how?', tone: 'bad' } },
      flows: [
        { path: ['iq', 'google', 'phones'], kind: 'msg', n: 2 },
        { path: ['jbm', 'google', 'phones'], kind: 'msg', n: 2, delay: 0.3 },
        { path: ['vi', 'google'], kind: 'msg', n: 1, delay: 0.6 },
        { path: ['google', 'ts'], kind: 'fail', n: 1, delay: 1.1, label: '503' },
      ],
      pills: [
        { at: 'google', text: '503: retry same id', icon: 'refresh', warn: true },
        { at: 'phones', text: 'LOW: 2 a user, 28 days', icon: 'users' },
      ],
      changed: [
        { sign: '+', text: 'No published send rate' },
        { sign: '+', text: 'Per user: LOW 2, MEDIUM 4, HIGH 8' },
        { sign: '~', text: 'Promotional: 7 am–10 pm only' },
      ],
      body: ['Every Indian RCS route runs on Google’s RBM (RCS Business Messaging). Google publishes no per-agent send rate. Overloaded, it answers <code>503 UNAVAILABLE</code> and does not queue: retry with the same <code>messageId</code>. Capability checks: 500–10,000 numbers, 600 calls a minute, about 75% sampled.',
        'In India a new promotional agent starts LOW. Per user per 28 days it may send 2 initial messages at LOW, 4 at MEDIUM, 8 at HIGH, to at most 10 lakh, 2.5 crore and 30 crore distinct users. Only 7 am–10 pm; replies to a user’s message are exempt.',
        'In India an agent is promotional or transactional, never both. Since 1 Apr 2026 a cross-agent cap per subscriber applies to LOW agents. Messages live up to 15 days; undelivered ones are not billed.'],
      idea: 'Google caps promotional RCS by people reached, not by messages a second.',
      refs: [DOC],
      sources: [G_CASES, G_SEND, G_CAPS] },

    { title: 'VIDEOCON, Jio, Vi and BSNL SMS: no figures', short: 'Other SMS', tag: 'Case',
      show: SMS_NODES,
      focus: ['relay', 'videocon', 'others'], hot: ['videocon'],
      stats: { op: 'VIDEOCON; Jio, Vi, BSNL', limit: { v: 'none published', tone: 'bad' }, open: { v: 'TPS, binds, window', tone: 'bad' } },
      flows: [
        { path: ['relay', 'videocon', 'phones'], kind: 'msg', n: 2 },
        { path: ['relay', 'others', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
      ],
      pills: [
        { at: 'videocon', text: 'up to 10 sessions', icon: 'plug' },
        { at: 'others', text: 'no SMS figures', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '-', text: 'No TPS, bind or window figure' },
        { sign: '+', text: 'VIDEOCON: up to 10 sessions' },
        { sign: '~', text: 'Its HTTP API batches; unused' },
      ],
      body: ['No VIDEOCON file gives a TPS, bind or window figure. Relay’s migration notes “up to 10” sessions per account. VIDEOCON’s HTTP API, which Relay does not use, batches: <code>multiSend</code> up to 100 numbers, <code>one2One</code> up to 1,000 pairs, delivery reports pushed to a callback.',
        'For Jio, Vi and BSNL SMS, no document in the repo states TPS, binds or window, and we found none published. Their numbers come only from asking.'],
      idea: 'No figure means a question to ask, not a number to assume.',
      refs: ['db/migrations/00092_sessions_per_account.sql', 'documentation/videocon/source/API_Document.docx', DOC] },

    { title: 'SMS: what we provide, and what can be sustained', short: 'SMS today', tag: 'Numbers',
      show: SMS_NODES,
      focus: SMS_NODES, hot: ['relay'],
      stats: { op: 'All SMS', limit: 'Airtel 500–600 a connection', open: { v: 'per bind or account?', tone: 'bad' } },
      flows: [
        { path: ['relay', 'airtel', 'phones'], kind: 'msg', n: 3 },
        { path: ['relay', 'videocon', 'phones'], kind: 'msg', n: 2, delay: 0.3 },
        { path: ['relay', 'others', 'phones'], kind: 'msg', n: 2, delay: 0.6 },
      ],
      pills: [
        { at: 'relay', text: '22,280/s, 10 campaigns', icon: 'bolt' },
        { at: 'airtel', text: '× binds, if per bind', icon: 'plug' },
        { at: 'others', text: 'unknown until asked', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Relay: 22,196–22,280/s, 8 binds' },
        { sign: '~', text: 'Airtel: 500–600 per connection' },
        { sign: '-', text: 'Live binds not in the repo' },
      ],
      body: ['<b>Relay can provide</b> (measured on the merged hardening code, now in production, a 2-vCPU copy, a simulated operator, binds with window 100 and <code>max_tps</code> 12,500): 14,580 a second for one campaign; 22,196–22,280 for ten on 8 binds; 25,951–26,703 on 32; the single-message API 6,000 a second, 0 errors.',
        '<b>Operators let us use</b>: Airtel 500–600 TPS (1,000 max) per connection: × approved binds if that is per bind, 500 in all if per account (unconfirmed). Jio, Vi, BSNL and VIDEOCON: unknown until asked.',
        '<b>Relay is providing</b>: whatever binds the live <code>connections</code> table holds; the repo does not record it. <b>Sustained</b>: Relay’s rate, or the sum over binds of min(TPS, window ÷ round trip) ÷ segments, whichever is lower. Production’s default window is 10: at 30 ms that is about 333 a second a bind.'],
      idea: 'For SMS, approved binds × TPS is usually the lower number: filling Relay’s 22,280/s takes about 45 binds at 500 TPS, if the TPS is per bind (our arithmetic).',
      refs: [ARCH, 'cmd/loadtest/main.go', 'internal/connector/smpp_window.go', DOC, AIRTEL] },

    { title: 'RCS: what we provide, and what can be sustained', short: 'RCS today', tag: 'Numbers',
      show: RCS_NODES,
      focus: RCS_NODES, hot: ['relay'],
      stats: { op: 'All RCS', limit: '40 · ≥200 · unpublished', open: { v: 'Vi, TrustSignal TPS', tone: 'bad' } },
      flows: [
        { path: ['relay', 'iq', 'google', 'phones'], kind: 'msg', n: 2 },
        { path: ['relay', 'jbm', 'google', 'phones'], kind: 'msg', n: 2, delay: 0.3 },
        { path: ['phones', 'google', 'vi', 'relay'], kind: 'dlr', n: 1, delay: 1, label: 'webhook' },
      ],
      pills: [
        { at: 'relay', text: '≈2,400–3,000 settled/s', icon: 'inbox' },
        { at: 'iq', text: '40 per customer id', icon: 'gauge' },
        { at: [2.5, 6.5, 0], text: '≥200 per account', icon: 'gauge' },
      ],
      changed: [
        { sign: '+', text: '≈2,400–3,000 settled/s, 2 vCPU' },
        { sign: '~', text: 'Webhooks: disk log, batched' },
        { sign: '~', text: 'Accounts per carrier, paced' },
      ],
      body: ['<b>Relay can provide</b> (measured, 2-vCPU / 8 GB twin, simulated carrier): 1 crore RCS messages, 0 errors, 2,396–3,034 settled a second per round; webhooks are logged to disk, then settled in batches. A 40 cap ran at 39/s and never went over; a 300 cap averaged 299/s, with one second at 304.',
        '<b>Relay is providing</b> the router built from <code>rcs_connections</code> rows: several accounts per carrier, each paced at its <code>max_tps</code> (Airtel 40, Jio 200 if unset), 429s retried; limits are per process. With <code>RCS_VENDOR</code> set, one gateway would send unpaced, 8 at a time, refunding 429s; production sets none.',
        '<b>Operators let us use</b>: Airtel 40 per customer id by document, 200–300 by email (unconfirmed); Jio ≥200 an account; Vi, TrustSignal unknown; all under Google’s caps. <b>Sustained</b>: the lowest of the accounts’ summed TPS and Relay’s ~2,400–3,000 settled a second per 2-vCPU box (~20–26 crore a day, our arithmetic).'],
      idea: 'For RCS the ceiling is now the operators’ grants: Airtel’s default 40 a second is about 60 times below what one Relay box settles.',
      refs: [...RCS_NOW, 'internal/connector/rcs_slots.go::inFlightFor', 'internal/api/carrier_webhooks.go::Server.queueRCSDelivery', 'cmd/control-api/main.go', 'internal/connector/connector.go::submitEach', ARCH, DOC],
      sources: [G_CASES] },

    { title: 'What to ask as throughput grows', short: 'Questions', tag: 'Insight',
      show: [...SMS_NODES, 'iq', 'jbm', 'vi', 'ts', 'google'],
      focus: ['airtel', 'others', 'google', 'ts'], hot: ['google'],
      stats: { op: 'Every operator', limit: 'ask, in writing', open: { v: '8 SMS, 7 RCS questions', tone: 'bad' } },
      flows: [
        { path: ['relay', 'airtel', 'phones'], kind: 'msg', n: 2 },
        { path: ['relay', 'ts', 'google', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
      ],
      pills: [
        { at: 'airtel', text: 'SMS: 8 questions', icon: 'list' },
        { at: 'google', text: 'RCS: 7 questions', icon: 'list' },
        { at: [11, 8, 0], text: 'TrustSignal: ask all', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'SMS: TPS, window, binds, codes' },
        { sign: '+', text: 'RCS: TPS, bulk, webhooks, tiers' },
      ],
      body: ['<b>SMS</b> (Airtel answered part of 1): <ol><li>TPS per bind; any cap per account</li><li>Do segments, and receipts on a TRX bind, count?</li><li>Window per bind</li><li>Binds per account; approval lead time; path to 1,000 TPS</li><li>Delivery-status codes; receipt per segment?</li><li>Retry 9020? Throttling as a receipt?</li><li>Failover SMSC, TLS, IP allowlist</li><li>The SMPP interface document</li></ol>',
        '<b>RCS</b>: <ol><li>TPS per account, customer id or agent; do several accounts add up?</li><li>Do capability and template calls share it?</li><li>Google’s ceiling, and how long approval takes</li><li>A bulk send, and its size</li><li>Webhooks: rate, batching, retries, signing, source IPs</li><li>LOW to HIGH; per-user and cross-agent caps</li><li>TrustSignal: everything</li></ol>'],
      idea: 'Every answer turns an unknown into a number Relay can configure: a bind’s TPS, a window, an account’s rate.',
      refs: [DOC, AIRTEL] },
  ],
});
}
