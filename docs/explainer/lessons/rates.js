/* Chapter: scale. "Reading an operator's numbers": TPS, TRX, segments and the window, from Airtel's answers.

   Sits between "Every way to send in bulk" (0.1) and "The throughput we provide" (0.2) in
   lessons/volume.js. Facts about Airtel come from documentation/airtel/throughput.md (Airtel's
   written answers and its RCS API document, checked against the code). Facts about Relay cite
   the code (refs); Relay's RCS pacing and retries at b597a22 also cite
   documentation/throughput-study/architecture-and-tests.md. Arithmetic no source publishes is
   labelled "our arithmetic".

   Scene, read left to right on screen (gx − gy grows to the right), on a 4.2-tile lattice:

     Relay pipeline [-1,3.2] → TX bind [3.2,-1] · TRX bind [3.2,3.2] · RX bind [3.2,7.4]
                            → Airtel SMSC tower [7.4,3.2] → handsets [11.6,3.2]
     RCS row: pipeline → Airtel IQ [7.4,11.6] → handsets
     Lanes between the TRX and RX rows: the window, and one second of permissions. */
RELAY.lesson({
  id: 'operator-rates', chapter: 'scale', order: 0.15, title: 'Reading an operator’s numbers: TPS, TRX and the window', minutes: 9, level: 'Beginner',
  summary: 'Airtel quoted 500–600 TPS for SMS, 200–300 a second for RCS (its document’s default is 40 per customer ID), and binds approved one by one. What each unit counts, why every one is per second and not per batch, and what Relay does with them today.',
  learn: [
    { text: 'What TPS counts, and why it is per second, not per batch', at: 1 },
    { text: 'Why a two-part SMS uses two transactions', at: 2 },
    { text: 'What TRX means, and what “per connection” may mean', at: 3 },
    { text: 'Why the window, not TPS, can cap an Airtel bind', at: 5 },
    { text: 'What happens over the limit, on SMS and on RCS', at: 6 },
  ],
  stats: [
    { id: 'unit', label: 'One transaction', icon: 'send' },
    { id: 'rate', label: 'Limit', icon: 'gauge' },
    { id: 'time', label: '5 lakh take', icon: 'clock' },
  ],

  scene: {
    label: 'Airtel’s numbers on Relay’s binds',
    nodes: [
      { id: 'pipeline', kind: 'block', at: [-1, 3.2], tone: 'blue', icon: 'cpu', label: 'Relay\npipeline', sub: 'pages of 500' },
      { id: 'tx', kind: 'block', at: [3.2, -1], tone: 'orange', icon: 'send', label: 'TX bind', sub: 'sends only', size: 1.6, height: 0.9 },
      { id: 'trx', kind: 'block', at: [3.2, 3.2], tone: 'orange', icon: 'plug', label: 'TRX bind', sub: 'both ways' },
      { id: 'rx', kind: 'block', at: [3.2, 7.4], tone: 'orange', icon: 'inbox', label: 'RX bind', sub: 'receipts only', size: 1.6, height: 0.9 },
      { id: 'smsc', kind: 'tower', at: [7.4, 3.2], tone: 'orange', label: 'Airtel SMSC', sub: 'SMPP' },
      { id: 'phones', kind: 'crowd', at: [11.6, 3.2], size: [3, 2], count: 12, tone: 'mint', label: 'Handsets', sub: '5 lakh numbers' },
      { id: 'iq', kind: 'block', at: [7.4, 11.6], tone: 'orange', icon: 'message', label: 'Airtel IQ', sub: 'RCS API', size: 1.6, height: 0.9 },
    ],
    wires: [
      { id: 'w-pipeline-trx', from: 'pipeline', to: 'trx', via: [] },
      { id: 'w-pipeline-tx', from: 'pipeline', to: 'tx', via: [[1.1, 3.2], [1.1, -1]] },
      { id: 'w-pipeline-rx', from: 'pipeline', to: 'rx', via: [[1.1, 3.2], [1.1, 7.4]], dash: true },
      { id: 'w-trx-smsc', from: 'trx', to: 'smsc', via: [] },
      { id: 'w-tx-smsc', from: 'tx', to: 'smsc', via: [[7.4, -1]] },
      { id: 'w-rx-smsc', from: 'rx', to: 'smsc', via: [[7.4, 7.4]], dash: true },
      { id: 'w-smsc-phones', from: 'smsc', to: 'phones', via: [] },
      { id: 'w-pipeline-iq', from: 'pipeline', to: 'iq', via: [[-1, 11.6]] },
      { id: 'w-iq-phones', from: 'iq', to: 'phones', via: [[11.6, 11.6]] },
    ],
    lanes: [
      { id: 'window', from: [5.0, 5.1], to: [7.0, 5.1], label: 'window: 10 in flight' },
      { id: 'ticks', from: [5.0, 6.3], to: [7.0, 6.3], label: '1 s: 500 permissions' },
    ],
  },

  steps: [
    { title: 'Three numbers from Airtel', short: 'The email', tag: 'Problem',
      show: ['pipeline', 'trx', 'smsc', 'phones', 'iq'],
      focus: ['smsc', 'iq'],
      stats: { unit: '?', rate: 'SMS 500–600, RCS 200–300', time: '?' },
      flows: [
        { path: ['pipeline', 'trx', 'smsc', 'phones'], kind: 'msg', n: 3 },
        { path: ['pipeline', 'iq', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
      ],
      pills: [
        { at: 'smsc', text: '500–600 TPS, 1,000 max', icon: 'gauge' },
        { at: 'iq', text: '200–300 a second', icon: 'gauge' },
        { at: 'trx', text: 'binds: each approved', icon: 'plug' },
      ],
      changed: [
        { sign: '+', text: 'SMS: 500–600 TPS a connection' },
        { sign: '+', text: 'RCS: 200–300 a second' },
        { sign: '-', text: 'No SMS sandbox' },
      ],
      body: ['Airtel answered with three numbers. SMS: 500–600 TPS per connection, 1,000 at most for very high traffic. RCS: 200–300 a second, raised with Google’s approval. SMPP binds: no limit, but Airtel approves each one. And there is no SMS sandbox, so the first speed test is live.',
        'Before those become a campaign estimate, two things need settling. What does one “transaction” count: a message, a part of one, an API request? And is each number per second, or per batch of messages?'],
      idea: 'Every number Airtel quoted is per second. The rest of this lesson is about what one unit of it is.',
      refs: ['documentation/airtel/throughput.md'] },

    { title: 'TPS counts submit_sm, every second', short: 'TPS', tag: 'Key idea',
      show: ['pipeline', 'trx', 'smsc', 'phones', 'ticks'],
      focus: ['pipeline', 'trx', 'ticks'], hot: ['trx'],
      stats: { unit: '1 submit_sm', rate: '500/s: 1 every 2 ms', time: '–' },
      flows: [{ path: ['pipeline', 'trx', 'smsc', 'phones'], kind: 'msg', n: 5 }],
      pills: [
        { at: 'pipeline', text: 'page of 500 → 500 PDUs', icon: 'layers' },
        { at: 'trx', text: 'one every 2 ms', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'TPS: transactions per second' },
        { sign: '+', text: 'SMS: one submit_sm is one' },
        { sign: '~', text: 'Relay’s batches split before the wire' },
      ],
      body: ['TPS means transactions per second. SMPP, the protocol operators take bulk SMS over, sends each message part as its own request, a <code>submit_sm</code>. For SMS one transaction is one <code>submit_sm</code>: one part to one number.',
        'It is per second, not per batch: SMPP has no batches. Relay’s own batches, campaign pages of 500 and API batches of up to 1,000, are split back into single <code>submit_sm</code>s before they reach Airtel.',
        'Each bind runs a ticker: one permission every max(1 ms, 1 s ÷ <code>max_tps</code>), so every 2 ms at 500 TPS. A permission nobody takes is not saved, so a quiet bind never bursts above its rate.'],
      refs: ['internal/connector/smpp.go::tokenInterval', 'internal/connector/smpp.go::SMPPBind.issueTokens', 'internal/sending/batch.go::batchSize=500', 'internal/sending/coalesce.go::coalesceMaxBatch=1000', 'internal/connector/smpp.go::SMPPBind.submitOne', 'documentation/airtel/throughput.md'],
      sources: [
        { title: 'SMPP v3.4 specification', url: 'https://smpp.org/SMPP_v3_4_Issue1_2.pdf', date: '1999-10-12' },
      ] },

    { title: 'A long SMS uses one transaction per part', short: 'Segments', tag: 'How it works',
      show: ['pipeline', 'trx', 'smsc', 'phones', 'ticks'],
      focus: ['trx', 'smsc', 'ticks'], hot: ['trx'],
      stats: { unit: '1 segment', rate: '250 two-part/s', time: '–' },
      flows: [
        { path: ['pipeline', 'trx', 'smsc', 'phones'], kind: 'msg', n: 2, label: 'part 1' },
        { path: ['pipeline', 'trx', 'smsc', 'phones'], kind: 'msg', n: 2, delay: 0.25, label: 'part 2' },
      ],
      pills: [
        { at: 'trx', text: '2 parts = 2 permissions', icon: 'layers' },
        { at: 'phones', text: '500 TPS = 250 two-part', icon: 'gauge' },
      ],
      changed: [
        { sign: '+', text: 'Segment: one part of a long SMS' },
        { sign: '~', text: 'Two parts, two transactions' },
        { sign: '~', text: 'Relay counts per part too' },
      ],
      body: ['A long SMS travels as parts called segments. One part holds 160 GSM-7 characters (the basic Latin alphabet), or 153 once a message is split. Unicode, which Hindi and other scripts need, holds 70, or 67 a part.',
        'Each part is its own <code>submit_sm</code>, so a two-part message uses two transactions: 500 TPS carries 500 single-part messages a second, or 250 two-part ones. Relay counts the same way: every part takes one permission and one window slot.',
        'Airtel wrote “TPS, messages per second”. The industry norm is per part, so ask Airtel to confirm.'],
      refs: ['internal/domain/billing/segments.go::gsm7MultiLimit=153', 'internal/domain/billing/segments.go::ucs2MultiLimit=67', 'internal/connector/smpp.go::SMPPBind.submitOne', 'internal/connector/smpp.go::SMPPBind.exchange', 'documentation/airtel/throughput.md'] },

    { title: 'TX, RX and TRX are bind types, not speeds', short: 'TRX', tag: 'How it works',
      show: ['pipeline', 'tx', 'trx', 'rx', 'smsc'],
      focus: ['tx', 'trx', 'rx'], hot: ['trx'],
      stats: { unit: '1 submit_sm', rate: 'receipts: not limited', time: '–' },
      flows: [
        { path: ['pipeline', 'tx', 'smsc'], kind: 'msg', n: 2 },
        { path: ['pipeline', 'trx', 'smsc'], kind: 'msg', n: 2, delay: 0.3 },
        { path: ['smsc', 'trx', 'pipeline'], kind: 'dlr', n: 1, delay: 1 },
        { path: ['smsc', 'rx', 'pipeline'], kind: 'dlr', n: 1, delay: 1.2 },
      ],
      pills: [
        { at: 'tx', text: 'sends only', icon: 'send' },
        { at: 'trx', text: 'receipts: no permission', icon: 'receipt' },
        { at: 'rx', text: 'never carries sends', icon: 'x' },
      ],
      changed: [
        { sign: '+', text: 'Bind: one SMPP session' },
        { sign: '+', text: 'TX sends, RX receives, TRX both' },
        { sign: '~', text: 'Relay’s default: transceiver' },
      ],
      body: ['A bind is one SMPP session: one TCP connection, logged in with a system id. Its type says which way it works. A transmitter (TX) only sends. A receiver (RX) only takes delivery receipts. A transceiver (TRX) does both over one session.',
        'TRX is Relay’s default: an empty bind type means transceiver. Relay never sends over a receiver. Receipts arriving on a TRX take no permission, because Relay limits only <code>submit_sm</code>. Whether Airtel counts receipts against TPS is a question for Airtel.'],
      idea: 'TRX names a direction, not a rate. The rate is TPS.',
      refs: ['internal/connector/smpp.go::BindType', 'internal/connector/smpp.go::SMPPRouter.Sync', 'db/migrations/00039_operator_connections.sql::bind_type', 'documentation/airtel/throughput.md'] },

    { title: '“Per connection”: per bind, or per account?', short: 'Per connection', tag: 'Key idea',
      show: ['pipeline', 'tx', 'trx', 'smsc', 'phones'],
      focus: ['tx', 'trx', 'smsc'], hot: ['smsc'],
      stats: { unit: '1 submit_sm', rate: { v: '500 a bind?', tone: 'bad' }, time: '–' },
      flows: [
        { path: ['pipeline', 'trx', 'smsc', 'phones'], kind: 'msg', n: 2 },
        { path: ['pipeline', 'tx', 'smsc', 'phones'], kind: 'msg', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'smsc', text: 'per bind or account?', icon: 'alert', warn: true },
        { at: 'pipeline', text: 'in turn, not by TPS', icon: 'refresh' },
        { at: 'tx', text: 'same max_tps each', icon: 'gauge' },
      ],
      changed: [
        { sign: '+', text: 'One connections row is one bind' },
        { sign: '~', text: 'max_tps is per bind, never a total' },
        { sign: '-', text: 'Round robin not weighted by TPS' },
      ],
      body: ['In Relay one row in the <code>connections</code> table is one bind, and its <code>max_tps</code> is per bind, never a total. One Airtel account can hold several rows, told apart by label, so several binds. Airtel allows that, approving each bind.',
        'Airtel has not said whether 500–600 TPS is per bind or per account across all its binds. If it is per account, the binds’ <code>max_tps</code> must add up to it. Ask before adding a second bind.',
        'Relay deals a route’s messages across its binds in turn, not weighted by TPS: a 500 and a 1,000 TPS bind get equal shares, and the faster one idles. Give every bind of one account the same <code>max_tps</code>.'],
      refs: ['db/migrations/00039_operator_connections.sql::max_tps', 'db/migrations/00092_sessions_per_account.sql', 'internal/connector/smpp.go::SMPPRouter.Submit', 'documentation/airtel/throughput.md'] },

    { title: 'The window is in flight, not a batch', short: 'Window', tag: 'Numbers',
      show: ['pipeline', 'trx', 'smsc', 'window', 'ticks'],
      focus: ['trx', 'smsc', 'window'], hot: ['trx'],
      stats: { unit: '1 submit_sm', rate: { v: '≈333/s at 30 ms', tone: 'bad' }, time: '–' },
      flows: [
        { path: ['pipeline', 'trx', 'smsc'], kind: 'msg', n: 4 },
        { path: ['smsc', 'trx'], kind: 'ok', n: 2, delay: 0.5, label: 'resp' },
      ],
      pills: [
        { at: 'smsc', text: '10 ÷ 30 ms ≈ 333/s', icon: 'clock' },
        { at: 'trx', text: '500 TPS: window ≥ 15', icon: 'layers' },
      ],
      changed: [
        { sign: '+', text: 'Window: answers awaited at once' },
        { sign: '~', text: 'A bind carries window ÷ round trip' },
        { sign: '-', text: 'Window 10 misses 500 TPS past 20 ms' },
      ],
      body: ['The window is how many <code>submit_sm</code> may wait at one moment for Airtel’s answer, the <code>submit_sm_resp</code>. It is not a batch: each slot frees the moment its answer arrives. So a bind carries at most window ÷ round-trip time.',
        'Relay’s default window is 10, the SMPP specification’s recommendation. Answers in 30 ms allow about 333 a second; in 100 ms, 100. Reaching 500 TPS needs a window of 15 at 30 ms, 50 at 100 ms (our arithmetic).',
        'So a bind left at 10 cannot reach 500 TPS unless Airtel answers in under 20 ms. Ask Airtel what window it allows, and measure the real round trip on the first live bind.'],
      refs: ['db/migrations/00039_operator_connections.sql::window_size', 'internal/connector/smpp.go::SMPPBind.exchange', 'documentation/airtel/throughput.md'],
      sources: [
        { title: 'SMPP v3.4 specification', url: 'https://smpp.org/SMPP_v3_4_Issue1_2.pdf', date: '1999-10-12' },
      ] },

    { title: 'Too fast: 0x58, and what Relay does next', short: 'Throttled', tag: 'Case',
      show: ['pipeline', 'trx', 'smsc', 'phones', 'ticks'],
      focus: ['trx', 'smsc', 'pipeline'], hot: ['smsc'],
      stats: { unit: '1 submit_sm', rate: { v: 'over TPS: 0x58', tone: 'bad' }, time: { v: '+11.75 s, then refund', tone: 'bad' } },
      flows: [
        { path: ['pipeline', 'trx', 'smsc'], kind: 'msg', n: 1 },
        { path: ['smsc', 'trx'], kind: 'fail', n: 1, delay: 0.5, label: '0x58' },
        { path: ['trx', 'smsc'], kind: 'msg', n: 1, delay: 1, label: 'retry' },
        { path: ['trx', 'pipeline'], kind: 'money', n: 1, delay: 1.6, once: true, label: 'refund' },
      ],
      pills: [
        { at: 'smsc', text: '0x58 · Airtel 88', icon: 'alert', warn: true },
        { at: 'trx', text: '250 ms → 4 s, 6 retries', icon: 'refresh' },
        { at: 'pipeline', text: 'then refunded', icon: 'wallet' },
      ],
      changed: [
        { sign: '+', text: '0x58: throttled, retried 6 times' },
        { sign: '-', text: 'The bind’s rate is not lowered' },
        { sign: '~', text: 'Receipt error 88: not sent again' },
      ],
      body: ['Send faster than a bind’s TPS and Airtel answers the <code>submit_sm</code> with <code>0x58</code>, throttled (error 88 on Airtel’s sheet). Relay retries that one message after 250 ms, doubling to 4 s, six times: about 11.75 seconds. Each retry takes a new permission and window slot.',
        'The bind’s rate is not lowered, so the messages behind it can be throttled too. After the last retry the message is refused and refunded. An error 88 in Airtel’s receipt settles the message undelivered (a code like <code>REJECTD:088</code>) and refunds it; it is not sent again, and the rule <code>fr-airtel-r88</code> reads it as <code>route_throttled</code>.'],
      refs: ['internal/connector/smpp.go::SMPPBind.exchangeThrottled', 'internal/connector/smpp.go::throttleRetries=6', 'internal/connector/smpp.go::throttleBackoff=250 * time.Millisecond', 'internal/connector/smpp.go::throttleBackoffMax=4 * time.Second', 'internal/sending/service.go::outcomeOf', 'internal/connector/smpp.go::parseDeliveryReceipt', 'db/migrations/00094_airtel_failure_codes.sql', 'documentation/airtel/throughput.md'],
      sources: [
        { title: 'SMPP v3.4 specification', url: 'https://smpp.org/SMPP_v3_4_Issue1_2.pdf', date: '1999-10-12' },
      ] },

    { title: 'RCS counts requests, and Relay paces each account', short: 'RCS', tag: 'Case',
      show: ['pipeline', 'iq', 'phones'],
      focus: ['pipeline', 'iq', 'phones'], hot: ['iq'],
      stats: { unit: '1 request, 1 message', rate: { v: '40/s default, paced', tone: 'good' }, time: '≈3.5 h at 40/s' },
      flows: [
        { path: ['pipeline', 'iq', 'phones'], kind: 'msg', n: 3 },
        { path: ['iq', 'pipeline'], kind: 'fail', n: 1, delay: 0.8, label: '429' },
      ],
      pills: [
        { at: 'iq', text: '40/s default · 429', icon: 'alert', warn: true },
        { at: 'pipeline', text: 'in flight: TPS×RTT×1.5', icon: 'layers' },
      ],
      changed: [
        { sign: '+', text: 'RCS: one request, one message' },
        { sign: '~', text: 'Limiter per account at max_tps' },
        { sign: '~', text: '429 retried, not refunded' },
      ],
      body: ['RCS through Airtel IQ is an HTTP API: one request carries one message to one number, so one transaction is one message. The API document’s default is 40 TPS per customer id; Airtel’s email says 200–300 a second once Google approves. Over the limit Airtel answers HTTP 429.',
        'Production’s router, built from <code>rcs_connections</code> rows, paces each account at <code>max_tps</code> (Airtel 40, Jio 200 if unset), per process. A 40 cap ran at 39/s and never went over; a 300 cap averaged 299/s, one second at 304; with no burst set it refills at TPS − 1. <code>RCS_VENDOR</code> (unset in production) bypasses it.',
        'A 429 pauses the account; retries wait 250 ms doubling to 30 s, or Retry-After up to 5 min: 5 s inline, then an in-memory queue of 200,000. <code>carrier_throttled</code> refunds come after 6 h or the TTL, a full queue or a removed account; a restart loses the queue; the reconciler refunds after ~48 h.'],
      refs: ['internal/connector/rcs_airtel.go::AirtelRCS.submitOne', 'internal/connector/rcs_limiter.go::DefaultRCSRate', 'internal/connector/rcs_slots.go::inFlightFor', 'internal/connector/rcs_account.go::rcsThrottleBackoffMax=30 * time.Second', 'internal/connector/rcs_account.go::rcsRetryHorizon=6 * time.Hour', 'internal/connector/rcs_account.go::rcsLaterMax=200_000', 'internal/connector/rcs_account.go::RCSRouter.sendLater', 'internal/connector/rcs_throttle.go::maxRetryAfter=5 * time.Minute', 'internal/connector/rcs_limiter.go::newTokenBucket', 'cmd/control-api/main.go', 'db/migrations/00104_rcs_connection_rate.sql', 'documentation/throughput-study/architecture-and-tests.md', 'documentation/airtel/throughput.md'] },

    { title: 'From Airtel’s numbers to minutes', short: 'Summary', tag: 'Insight',
      show: ['pipeline', 'tx', 'trx', 'rx', 'smsc', 'phones', 'iq', 'window', 'ticks'],
      focus: ['trx', 'smsc', 'iq', 'phones'], hot: ['phones'],
      stats: { unit: 'segment or request', rate: '500 TPS a bind?', time: { v: '≈16.7 min single-part', tone: 'good' } },
      flows: [
        { path: ['pipeline', 'trx', 'smsc', 'phones'], kind: 'msg', n: 3 },
        { path: ['pipeline', 'iq', 'phones'], kind: 'msg', n: 2, delay: 0.4 },
        { path: ['smsc', 'trx', 'pipeline'], kind: 'dlr', n: 1, delay: 1.2 },
      ],
      pills: [
        { at: 'phones', text: '5 lakh at 500: ≈17 min', icon: 'clock' },
        { at: 'iq', text: 'at 40/s: ≈3.5 h', icon: 'hourglass' },
        { at: 'pipeline', text: 'start at 50–100 TPS', icon: 'gauge' },
      ],
      changed: [
        { sign: '+', text: '5 lakh: ≈17 min, two-part ≈33' },
        { sign: '+', text: 'First bind: TRX, low max_tps' },
        { sign: '~', text: 'Eight questions back to Airtel' },
      ],
      body: ['<ul><li>5 lakh single-part SMS at 500 TPS: 1,000 s, about 16.7 minutes; two-part, about 33 minutes.</li><li>RCS at 40 a second: 12,500 s, about 3.5 hours; at 250, about 33 minutes.</li><li>All our arithmetic, and only if the window keeps up.</li></ul>',
        'First Airtel bind: transceiver, <code>max_tps</code> 50–100 to start (no sandbox, and throttling refunds), a window of at least <code>max_tps</code> × round trip, the same <code>max_tps</code> on every bind. Then raise both step by step.',
        'Ask Airtel: per bind or per account? Per part? What window? Do receipts count? Then ask for the delivery status codes and the SMPP document, neither sent yet.'],
      idea: 'Messages × parts ÷ TPS gives the time, if the window can carry the TPS.',
      refs: ['internal/connector/smpp.go::SMPPRouter.Submit', 'db/migrations/00039_operator_connections.sql::window_size', 'documentation/airtel/throughput.md'] },
  ],
});
