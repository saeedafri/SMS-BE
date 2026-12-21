/* Chapter 03, lesson 3.5: what goes to the operator, what comes back, what the customer sees.
   Facts from documentation/throughput-study/hundred-crore.md §7, each checked against the code it
   cites (20 Dec 2026). Steps 9-11 updated 21 Dec 2026 for b597a22 from
   documentation/throughput-study/architecture-and-tests.md (RCS pacing and retries, webhooks on
   the receipt log, ZSTD storage, refunds once). Screen x grows with gx - gy, screen y with gx + gy.

   Seen from above (gx across, gy down), the scene is a square with arms:
     column gx = -1   customer [-1,11] → Relay API [-1,7] → SMS bind [-1,3] → operator SMSC [-1,-1]
     row gy = -1      SMSC → handset [3,-1]
     row gy = 7       Relay API → RCS connector [3,7] → RCS vendor [7,7]
     the square       SMS bind [-1,3] → Settler [3,3] ← RCS connector [3,7]
     row gy = 3       Settler → ClickHouse [7,3] → customer view [11,3]
     detours          Settler → Postgres [7,-1] along gy = 1;  ClickHouse → operator console [11,7]
                      along gy = 5
   On screen that reads left to right: the customer, the two ways out, the settler, the stores, and
   what the customer and the staff each get to see. No two wires cross. */

{
const SMPP_SPEC = { title: 'SMPP v3.4 specification, Appendix B (delivery receipt)', url: 'https://smpp.org/SMPP_v3_4_Issue1_2.pdf', date: '1999-10-12' };

RELAY.lesson({
  id: 'operator-data', chapter: 'carrier', order: 3.5, title: 'What we send, what comes back, what the customer sees', minutes: 12, level: 'Intermediate',
  summary: 'Every field Relay puts on the wire to an SMS operator or an RCS vendor, every field that comes back and which of them Relay reads, what it stores, and what a customer sees next to what only platform staff see.',
  learn: [
    { text: 'Every field a submit_sm carries, and what is left out', at: 2 },
    { text: 'What a delivery receipt says, and the five fields Relay reads', at: 5 },
    { text: 'What RCS vendors get and what their webhooks change', at: 8 },
    { text: 'What the customer sees, and what only staff see', at: 11 },
  ],
  stats: [
    { id: 'dir', label: 'Direction', icon: 'send' },
    { id: 'fields', label: 'Carries', icon: 'list' },
    { id: 'state', label: 'Message state', icon: 'receipt' },
    { id: 'shown', label: 'Customer sees', icon: 'eye' },
  ],

  scene: {
    label: 'A message out to an SMS operator or RCS vendor, its receipts back through the settler, and what each reader sees',
    nodes: [
      { id: 'cust', kind: 'server', at: [-1, 11], tone: 'slate', icon: 'server', label: 'Customer', sub: 'their app' },
      { id: 'api', kind: 'block', at: [-1, 7], tone: 'blue', icon: 'send', label: 'Relay API', sub: 'send pipeline' },
      { id: 'bind', kind: 'block', at: [-1, 3], tone: 'mint', icon: 'plug', label: 'SMS bind', sub: 'SMPP session' },
      { id: 'smsc', kind: 'tower', at: [-1, -1], tone: 'orange', icon: 'antenna', label: 'Operator SMSC', sub: 'Airtel, Jio…' },
      { id: 'phone', kind: 'phone', at: [3, -1], tone: 'mint', icon: 'phone', label: 'Handset' },
      { id: 'rcs', kind: 'block', at: [3, 7], tone: 'mint', icon: 'cloud', label: 'RCS connector', sub: 'HTTPS + webhooks' },
      { id: 'vendor', kind: 'block', at: [7, 7], tone: 'orange', icon: 'antenna', label: 'RCS vendor', sub: 'Airtel IQ, Jio, Vi' },
      { id: 'settler', kind: 'block', at: [3, 3], tone: 'blue', icon: 'cpu', label: 'Settler', sub: 'receipt → state' },
      { id: 'ch', kind: 'db', at: [7, 3], tone: 'orange', icon: 'database', label: 'ClickHouse', sub: 'messages, refs' },
      { id: 'pg', kind: 'db', at: [7, -1], tone: 'violet', icon: 'wallet', label: 'Postgres', sub: 'ledger, rules' },
      { id: 'view', kind: 'block', at: [11, 3], tone: 'mint', icon: 'eye', label: 'Customer view', sub: 'API, hooks, SSE' },
      { id: 'console', kind: 'block', at: [11, 7], tone: 'slate', icon: 'user', label: 'Operator\nconsole', sub: 'staff only' },
    ],
    wires: [
      { id: 'w-cust-api', from: 'cust', to: 'api', via: [] },
      { id: 'w-api-bind', from: 'api', to: 'bind', via: [] },
      { id: 'w-bind-smsc', from: 'bind', to: 'smsc', via: [] },
      { id: 'w-smsc-phone', from: 'smsc', to: 'phone', via: [] },
      { id: 'w-api-rcs', from: 'api', to: 'rcs', via: [] },
      { id: 'w-rcs-vendor', from: 'rcs', to: 'vendor', via: [] },
      { id: 'w-bind-settler', from: 'bind', to: 'settler', via: [] },
      { id: 'w-rcs-settler', from: 'rcs', to: 'settler', via: [] },
      { id: 'w-settler-ch', from: 'settler', to: 'ch', via: [] },
      { id: 'w-settler-pg', from: 'settler', to: 'pg', via: [[3, 1], [7, 1]] },
      { id: 'w-ch-view', from: 'ch', to: 'view', via: [] },
      { id: 'w-ch-console', from: 'ch', to: 'console', via: [[7, 5], [11, 5]] },
    ],
    lanes: [],
  },

  steps: [
    { title: 'One message, three conversations', short: 'Overview', tag: 'Problem',
      focus: ['api', 'bind', 'smsc', 'rcs', 'vendor', 'settler', 'view'], hot: ['settler'],
      stats: { dir: 'out, back, out', fields: '–', state: 'queued', shown: '–' },
      flows: [
        { path: ['cust', 'api', 'bind', 'smsc', 'phone'], kind: 'msg', n: 1, once: true },
        { path: ['smsc', 'bind', 'settler'], kind: 'dlr', n: 1, once: true, delay: 2.6 },
        { path: ['settler', 'ch', 'view'], kind: 'ok', n: 1, once: true, delay: 4.2 },
      ],
      pills: [
        { at: 'smsc', text: 'answers twice', icon: 'receipt' },
        { at: 'view', text: 'plain words', icon: 'eye' },
        { at: 'console', text: 'the raw truth', icon: 'user', small: true },
      ],
      changed: [
        { sign: '+', text: 'Out: an SMPP packet or an HTTPS request' },
        { sign: '+', text: 'Back: an answer now, a receipt later' },
        { sign: '~', text: 'Then the customer is told, in fewer words' },
      ],
      body: ['Every message is three conversations. Relay talks to the operator, over an <span class="term">SMS bind</span> (a long-lived SMPP connection to the operator’s SMS centre, the <span class="term">SMSC</span>) or an RCS vendor’s HTTPS API. The operator answers twice: once when it takes the message, again when the handset has it, or not.',
        'Then Relay tells the customer. This lesson lists the fields in each direction, which ones Relay reads and which it ignores, what it stores, and who gets to see what.'],
      refs: ['documentation/throughput-study/hundred-crore.md'] },

    { title: 'The bind logs in', short: 'Bind login', tag: 'How it works',
      show: ['api', 'bind', 'smsc'],
      focus: ['bind', 'smsc'], hot: ['bind'],
      stats: { dir: 'out', fields: 'system id, password, type', state: '–', shown: 'nothing' },
      flows: [
        { path: ['bind', 'smsc'], kind: 'msg', n: 1, once: true, label: 'bind_transceiver' },
        { path: ['smsc', 'bind'], kind: 'ok', n: 1, once: true, delay: 1.6, label: 'bind_resp' },
      ],
      pills: [
        { at: 'bind', text: 'transceiver by default', icon: 'plug' },
        { at: 'smsc', text: 'system_id + password', icon: 'key' },
      ],
      changed: [
        { sign: '+', text: 'One login per bind, before any message' },
        { sign: '~', text: 'Transmitter, receiver or transceiver' },
        { sign: '-', text: 'A receiver bind is never given a message' },
      ],
      body: ['Before any message, <code>dialSMPP</code> opens a session to the operator’s address and logs in with what the operator console stored for that connection: <code>system_id</code>, password and <code>system_type</code>. The password is stored encrypted.',
        'The bind type is transmitter, receiver or, by default, transceiver: one connection that both sends and takes receipts. A receiver bind only takes receipts and is never handed a message. The session stays up with <code>enquire_link</code> keep-alives and binds again if the operator closes it.'],
      refs: ['internal/connector/smpp.go::dialSMPP', 'internal/connector/smpp.go::SMPPConfig'],
      sources: [SMPP_SPEC] },

    { title: 'Every field of a submit_sm', short: 'submit_sm', tag: 'How it works',
      show: ['cust', 'api', 'bind', 'smsc', 'phone'],
      focus: ['api', 'bind', 'smsc'], hot: ['bind'],
      stats: { dir: 'out, per part', fields: 'number, text, tags' },
      flows: [{ path: ['api', 'bind', 'smsc', 'phone'], kind: 'msg', n: 2, label: 'submit_sm' }],
      pills: [
        { at: 'bind', text: 'TON 5: a text header', icon: 'tag' },
        { at: 'smsc', text: 'no validity period', icon: 'clock', warn: true },
        { at: 'api', text: 'coding 0 or 8', icon: 'code', small: true },
      ],
      changed: [
        { sign: '+', text: 'Header TON 5 / NPI 0, number TON 1 / NPI 1' },
        { sign: '+', text: 'data_coding 0 (GSM-7) or 8 (UCS-2)' },
        { sign: '-', text: 'No validity_period: the operator’s default' },
      ],
      body: ['Each SMS leaves as a <code>submit_sm</code>, one SMPP <span class="term">PDU</span> (packet). Its source is the sender header as alphanumeric text (TON 5, NPI 0); its destination is the number without its plus, as an international number (TON 1, NPI 1). TON and NPI tell the SMSC how to read an address.',
        '<code>data_coding</code> is 0 (GSM-7) when every character is in the GSM alphabet, otherwise 8 (UCS-2, for Hindi and most emoji). <code>registered_delivery</code> 1 asks for a receipt for every message. No validity period is sent, so the operator’s own default decides how long it keeps trying.',
        'These are the defaults. A connection can override the address types and tags from its operator’s interface document.'],
      refs: ['internal/connector/smpp.go::smppParts', 'internal/connector/smpp.go::DefaultSMPPProtocol', 'internal/connector/smpp.go::SMPPProtocol'],
      sources: [SMPP_SPEC] },

    { title: 'Long messages and the DLT tags', short: 'UDH + TLVs', tag: 'How it works',
      show: ['cust', 'api', 'bind', 'smsc', 'phone'],
      focus: ['bind', 'smsc'], hot: ['bind'],
      stats: { dir: 'out, per part', fields: 'UDH + 3 TLVs' },
      flows: [{ path: ['bind', 'smsc'], kind: 'msg', n: 3, label: 'part 1, 2, 3' }],
      pills: [
        { at: 'bind', text: '0x1400 entity id', icon: 'tag' },
        { at: 'smsc', text: '0x1401 template id', icon: 'tag' },
        { at: 'api', text: '0x1402 if chain is set', icon: 'lock', small: true },
      ],
      changed: [
        { sign: '+', text: 'Split by billing’s count: UDH, esm_class 0x40' },
        { sign: '+', text: 'DLT TLVs on every segment; 0x1402 if set' },
        { sign: '~', text: 'Tags overridable per connection' },
      ],
      body: ['A message too long for one SMS is split by billing’s own count, so the operator receives exactly the segments the customer paid for. Each segment carries a <span class="term">UDH</span>, a small header saying “part 2 of 3, reference 41”, and <code>esm_class</code> 0x40 to say the header is there.',
        'Every segment also carries India’s <span class="term">DLT</span> identity as <span class="term">TLVs</span> (tagged optional fields): 0x1400 the entity id and 0x1401 the template id; sources disagree on their order, and a swapped pair is rejected on every message. 0x1402, a SHA-256 hash of the chain from the sender’s entity to Relay, is sent only when <code>DLT_TM_CHAIN</code> is configured.'],
      refs: ['internal/connector/smpp.go::smppParts', 'internal/connector/smpp.go::TagDLTEntityID=0x1400', 'internal/connector/smpp.go::TagDLTTemplateID=0x1401', 'internal/connector/smpp.go::TagDLTChainHash=0x1402', 'internal/connector/smpp.go::DLTChainHash', 'internal/platform/config/config.go'] },

    { title: 'An id or an error', short: 'submit_sm_resp', tag: 'How it works',
      show: ['api', 'bind', 'smsc', 'phone', 'settler', 'ch'],
      focus: ['bind', 'smsc', 'ch'], hot: ['smsc'],
      stats: { dir: 'back, at once', fields: 'id or error', state: 'accepted (sent)', shown: 'sent' },
      flows: [{ path: ['smsc', 'bind'], kind: 'ok', n: 2, label: 'submit_sm_resp' }],
      pills: [
        { at: 'ch', text: 'message_refs: 50 h', icon: 'clock' },
        { at: 'smsc', text: '0x58: resent 6 times', icon: 'refresh', warn: true },
        { at: 'bind', text: 'segment 1’s id kept', icon: 'tag', small: true },
      ],
      changed: [
        { sign: '+', text: 'Status 0: the first segment’s id is the carrier ref' },
                { sign: '~', text: 'Throttled or queue full: resent up to 6 times' },
        { sign: '-', text: 'Other status: carrier_rejected, refunded' },
      ],
      body: ['The SMSC answers each segment with a <code>submit_sm_resp</code>. Status 0 carries the operator’s message id. Relay keeps the first segment’s id as the <span class="term">carrier ref</span> and maps it in ClickHouse <code>message_refs</code>, keyed like <code>AIRTEL:4471902</code>, for 50 hours: just past the 48-hour receipt window.',
        'Throttled (0x58) or queue full (0x14) is sent again up to six times, the wait growing from 250 ms to 4 s. Any other non-zero status, or a throttle that lasts, ends the message: the status kept in hex (such as <code>0x0000000B</code>), state <code>carrier_rejected</code>, hold refunded.',
        'No answer at all leaves it <code>submitted</code>, holding its money, until a late answer settles it or the reconciler expires it.'],
      refs: ['internal/connector/smpp.go::SMPPBind.submitOne', 'internal/connector/smpp.go::SMPPBind.exchangeThrottled', 'internal/connector/smpp.go::throttleRetries=6', 'internal/sending/service.go::outcomeOf', 'internal/store/message_writer.go::RefKey', 'db/clickhouse/011_campaign_counts_and_refs.sql'] },

    { title: 'The receipt comes back', short: 'deliver_sm', tag: 'How it works',
      show: ['api', 'bind', 'smsc', 'phone', 'settler', 'ch'],
      focus: ['smsc', 'bind', 'settler'], hot: ['settler'],
      stats: { dir: 'back, later', fields: 'id, stat, err', state: 'delivered or not' },
      flows: [{ path: ['smsc', 'bind', 'settler'], kind: 'dlr', n: 2, label: 'deliver_sm' }],
      pills: [
        { at: 'bind', text: 'esm_class bit 2', icon: 'filter' },
        { at: 'settler', text: 'only DELIVRD delivers', icon: 'check' },
        { at: 'ch', text: 'else STAT:err', icon: 'x', small: true },
      ],
      changed: [
        { sign: '+', text: 'Five fields read, from before text:' },
        { sign: '~', text: 'DELIVRD: delivered, the charge kept' },
        { sign: '-', text: 'Any other stat: undelivered, refunded' },
      ],
      body: ['Later the SMSC sends a <code>deliver_sm</code>. Bit 2 of its <code>esm_class</code> marks a delivery receipt; without it, a person is replying. The receipt is one line of text in the SMPP v3.4 format: <code>id:… sub:… dlvrd:… submit date:… done date:… stat:DELIVRD err:000 text:…</code>',
        '<code>parseDeliveryReceipt</code> reads five fields from before <code>text:</code>: <code>id</code>, <code>stat</code>, <code>err</code>, <code>submit date</code> and <code>done date</code>, in IST. Only <code>stat</code> DELIVRD is delivered. Anything else is undelivered, refunded, and coded <code>STAT:err</code>, such as <code>UNDELIV:001</code>. <code>Settler.receipt</code> picks the target state.'],
      refs: ['internal/connector/smpp.go::parseDeliveryReceipt', 'internal/connector/smpp.go::receiptFields', 'internal/sending/settler.go::Settler.receipt'],
      sources: [SMPP_SPEC] },

    { title: 'Plain words for a code', short: 'failure_reasons', tag: 'How it works',
      show: ['api', 'bind', 'smsc', 'settler', 'ch', 'pg', 'view'],
      focus: ['ch', 'pg', 'view'], hot: ['view'],
      stats: { dir: 'to customer', fields: 'title, fix', state: 'undelivered', shown: 'a plain failure' },
      flows: [{ path: ['ch', 'view'], kind: 'ok', n: 2 }],
      pills: [
        { at: 'pg', text: 'failure_reasons', icon: 'list' },
        { at: 'view', text: 'title, fix', icon: 'eye' },
        { at: 'ch', text: 'UNDELIV:001', icon: 'code', small: true },
      ],
      changed: [
        { sign: '+', text: 'A raw code becomes a title and a fix' },
        { sign: '~', text: 'First hit wins: route, vendor, channel, prefix' },
        { sign: '~', text: 'Applied on read: an edit explains the past' },
      ],
      body: ['<code>UNDELIV:001</code> means nothing to a customer. The <code>failure_reasons</code> table in Postgres, one dictionary for the whole platform, turns a raw code into a title, a fix, which layer owned the cause, and whether retrying helps.',
        '<code>Resolve</code> tries, first hit wins: route and code; vendor and the receipt’s <code>err</code> alone, so rule 5307 answers <code>UNDELIV:5307</code> and <code>REJECTD:5307</code>; channel, source and code; then a prefix. No hit gives “We could not work out why this message failed”, with the raw code.',
        'Rules are applied when the message is read, so one edit by staff explains every past message it matches.'],
      refs: ['internal/domain/failures/failures.go::Resolve', 'db/migrations/00081_failure_reasons.sql', 'internal/api/failures.go::messageFailure'] },

    { title: 'What Relay does not read', short: 'Not used', tag: 'Problem',
      show: ['api', 'bind', 'smsc', 'phone', 'settler', 'ch'],
      focus: ['smsc', 'bind', 'settler'], hot: ['settler'],
      stats: { dir: 'back', fields: 'sub, dlvrd, text', state: 'still accepted' },
      flows: [
        { path: ['smsc', 'bind'], kind: 'dlr', n: 1, once: true, label: 'stat:ENROUTE' },
        { path: ['bind', 'smsc'], kind: 'ok', n: 1, once: true, delay: 1.4, label: 'acked' },
      ],
      pills: [
        { at: 'settler', text: 'ENROUTE: not settled', icon: 'hourglass' },
        { at: 'smsc', text: 'REJECTD err 88: throttle', icon: 'x', warn: true },
        { at: 'ch', text: 'segment 2+: unmatched', icon: 'search', small: true },
      ],
      changed: [
        { sign: '-', text: 'Unread: sub, dlvrd, text, receipt TLVs' },
        { sign: '-', text: 'Receipts for segments 2+: logged unmatched' },
        { sign: '~', text: 'ACCEPTD, ENROUTE: acked, settle nothing' },
      ],
      body: ['Relay does not read the receipt’s <code>sub</code> and <code>dlvrd</code> counts, its <code>text</code> echo (kept only in the raw receipt, blanked for one-time codes), or the TLVs <code>receipted_message_id</code>, <code>message_state</code> and <code>network_error_code</code>. Receipts for segments 2 and later name ids Relay never kept, and are logged as unmatched.',
        'An intermediate receipt, <code>ACCEPTD</code> or <code>ENROUTE</code>, or an <code>esm_class</code> 0x20 notice, says where a message is, not how it ended (SMPP 3.4 Table 5-6). It is acknowledged and settles nothing; the final receipt settles the message. Airtel also reports throttling as a receipt: <code>REJECTD</code> with err 88 or 20.'],
      refs: ['internal/connector/smpp.go::receiptFields', 'internal/connector/smpp.go::parseDeliveryReceipt', 'internal/connector/smpp.go::intermediateStats', 'internal/connector/smpp.go::intermediateNotification', 'internal/sending/settler.go::Settler.receipt', 'documentation/throughput-study/hundred-crore.md'],
      sources: [SMPP_SPEC] },

    { title: 'RCS out: one request a message', short: 'RCS send', tag: 'How it works',
      show: ['cust', 'api', 'rcs', 'vendor', 'settler', 'bind'],
      focus: ['api', 'rcs', 'vendor'], hot: ['rcs'],
      stats: { dir: 'out', fields: 'number, template', state: 'accepted (sent)', shown: 'sent' },
      flows: [
        { path: ['api', 'rcs', 'vendor'], kind: 'msg', n: 2, label: 'HTTPS POST' },
        { path: ['vendor', 'rcs'], kind: 'ok', n: 1, delay: 1.8, label: 'request id' },
      ],
      pills: [
        { at: 'rcs', text: 'lost reply: our id kept', icon: 'hourglass' },
        { at: 'vendor', text: 'INITIATED ≠ delivered', icon: 'hourglass' },
        { at: 'api', text: '429: paused, retried', icon: 'refresh', small: true },
      ],
      changed: [
        { sign: '+', text: 'One HTTPS request per message, per vendor shape' },
        { sign: '~', text: 'Paced per account; a 429 is retried up to 6 h' },
        { sign: '~', text: 'Lost reply: settled by its webhook if our id' },
      ],
      body: ['Each RCS message is one HTTPS request, with no binds or segments. Airtel gets <code>customerId</code>, <code>subAccountId</code>, <code>agentId</code>, <code>msisdn</code>, <code>templateId</code>, <code>templateVariableData</code> and <code>ttl</code>. Jio gets plain text with Relay’s id as <code>messageId</code>; Vi a template code and parameters; TrustSignal <code>to</code>, <code>template_id</code>, <code>rcs_variables</code> and <code>ttl</code>. The answer’s request id, or Relay’s id, is the carrier ref.',
        'Airtel’s INITIATED means taken, not delivered. A send whose reply is lost stays submitted with its hold, never sent again. Jio, Vi and Google file it under Relay’s id, kept as its ref, so their webhook settles it straight from submitted. Airtel and TrustSignal put their own id in the lost reply and take none of ours: those expire and are refunded after ~48 h.',
        'Production uses the router built from <code>rcs_connections</code> rows: several accounts per carrier, each paced to its TPS (unset: Airtel 40, Jio 200) by a per-process limiter. A 429 pauses the account and is retried; refunded only if still throttled after 6 h. With <code>RCS_VENDOR</code> set, one gateway sends unpaced and refunds a 429 at once.'],
      refs: ['internal/connector/rcs_airtel.go::AirtelRCS.submitOne', 'internal/connector/rcs_jio.go::JioRCS.submitOne', 'internal/connector/rcs_vi.go::ViRCS.submitOne', 'internal/connector/rcs_trustsignal.go::TrustsignalRCS.submitOne', 'internal/connector/rcs_account.go::RCSRouter.sendWithRetry', 'internal/connector/rcs_limiter.go::DefaultRCSRate', 'internal/connector/rcs_send_outcome.go::SubmitTimeout', 'internal/connector/rcs_send_outcome.go::unanswered', 'internal/sending/batch.go::refsFor', 'internal/domain/messaging/state.go::legalTransitions', 'internal/platform/config/config.go::Config.RCSCarrierName', 'internal/connector/connector.go::submitEach', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'RCS back: webhooks', short: 'RCS events', tag: 'How it works',
      show: ['cust', 'api', 'rcs', 'vendor', 'settler', 'bind', 'ch'],
      focus: ['vendor', 'rcs', 'settler'], hot: ['rcs'],
      stats: { dir: 'back, later', fields: 'event, message id', state: 'delivered or not' },
      flows: [{ path: ['vendor', 'rcs', 'settler'], kind: 'dlr', n: 2, label: 'DELIVERED' }],
      pills: [
        { at: 'vendor', text: 'billing update: delivery', icon: 'check' },
        { at: 'settler', text: 'on disk, then 200', icon: 'disk' },
        { at: 'ch', text: 'Airtel: no fail event', icon: 'alert', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'Receipt log first, then settled in batches' },
        { sign: '+', text: 'DELIVERED or READ: delivered; FAILED: refunded' },
        { sign: '+', text: 'Outbound BILLING_CATEGORY_UPDATE: delivered' },
      ],
      body: ['Vendors POST events to <code>/v1/carrier-webhooks/rcs/{vendor}/{token}</code>. <code>receiveRCSWebhook</code> checks the token and hands the body to that vendor’s parser. A delivery event is appended to the receipt log on disk and answered 200 once written (503 after 5 s, so the carrier sends it again), then settled in batches like an SMPP receipt.',
        'DELIVERED or READ makes the message delivered; READ also sets <code>read_at</code>. FAILED, and Airtel’s TTL revoke, make it undelivered and refunded. For a conversation’s first two messages Airtel sends BILLING_CATEGORY_UPDATE <em>instead of</em> DELIVERED and READ (p.61): the outbound one, which the user replied to, settles delivered; the user’s own reply is ignored.',
        'Also ignored: Airtel’s SENT and billing fields, Jio’s SEND_MESSAGE_SUCCESS, TrustSignal’s clicks and error text, capability feature lists. Airtel’s document lists no delivery-failure event at all.'],
      refs: ['internal/api/carrier_webhooks.go::Server.receiveRCSWebhook', 'internal/api/carrier_webhooks.go::Server.queueRCSDelivery', 'internal/connector/rcs_webhook.go::ParseAirtelWebhook', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'What Relay keeps', short: 'Stored', tag: 'How it works',
      show: ['api', 'bind', 'rcs', 'settler', 'ch', 'pg'],
      focus: ['settler', 'ch', 'pg'], hot: ['ch'],
      stats: { dir: 'inside Relay', fields: 'status, cost, dlr_*', state: 'delivered' },
      flows: [
        { path: ['settler', 'ch'], kind: 'ok', n: 2, label: 'new row version' },
        { path: ['settler', 'pg'], kind: 'money', n: 1, delay: 1.2, label: 'charge or refund' },
      ],
      pills: [
        { at: 'ch', text: '~165 B SMS, ~120 B RCS', icon: 'disk' },
        { at: 'pg', text: 'refund once a message', icon: 'wallet' },
        { at: 'settler', text: 'OTP text never kept', icon: 'lock', small: true },
      ],
      changed: [
        { sign: '+', text: 'messages: a new row version per change' },
        { sign: '~', text: 'message_events 90 days; rollups kept' },
        { sign: '~', text: 'Refunds batched; once per message ever' },
      ],
      body: ['ClickHouse <code>messages</code> gets a new row version on every change: status, segments, cost, carrier, route, carrier ref, error code and class, created, sent, delivered and read times, and the receipt that settled it as <code>dlr_*</code> columns. A one-time code’s text is never stored.',
        '<code>message_events</code> keeps each state change for 90 days; hourly rollups for good; each tenant keeps messages for 30 to 365 days. Postgres <code>wallet_ledger</code> gets a <code>charge</code> row holding the money per message or batch. Refunds are batched, one ledger entry per tenant, currency, campaign and journey, and <code>message_releases</code> keeps each message to one refund.',
        'With ZSTD on every column it comes to about 165 bytes a message for SMS on realistic traffic, and 115 to 127 for RCS (measured): 120 to 165 GB a day at 100 crore.'],
      refs: ['db/clickhouse/001_messages.sql', 'db/clickhouse/006_message_text_and_dlr.sql', 'db/clickhouse/012_server_log.sql', 'db/clickhouse/015_zstd_codecs.sql', 'db/migrations/00098_refund_once.sql', 'internal/sending/settler.go::Settler', 'documentation/throughput-study/architecture-and-tests.md'] },

    { title: 'What the customer sees', short: 'Customer', tag: 'How it works',
      show: ['cust', 'api', 'bind', 'rcs', 'settler', 'ch', 'view'],
      focus: ['cust', 'api', 'ch', 'view'], hot: ['view'],
      stats: { dir: 'to customer', fields: 'status, failure', state: 'failed', shown: 'status + timeline' },
      flows: [
        { path: ['cust', 'api'], kind: 'msg', n: 1, once: true, label: 'POST' },
        { path: ['api', 'cust'], kind: 'ok', n: 1, once: true, delay: 1.2, label: '202' },
        { path: ['settler', 'ch', 'view'], kind: 'ok', n: 1, once: true, delay: 2.4, label: 'message.failed' },
      ],
      pills: [
        { at: 'view', text: 'SMS, RCS: 3 events', icon: 'send' },
        { at: 'cust', text: '202: usually queued', icon: 'check' },
        { at: 'ch', text: 'status: undelivered', icon: 'alert', warn: true, small: true },
      ],
      changed: [
        { sign: '+', text: 'POST answers 202 with id, status, cost' },
        { sign: '~', text: 'GET: five status words and a plain failure' },
        { sign: '~', text: 'Webhooks carry the internal state name' },
      ],
      body: ['<code>POST /v1/messages</code> answers 202 with the id, a status, segments and cost. With the send journal on (the default) the status is queued, or rejected if refused; with it off, sent or failed can appear too.',
        '<code>GET /v1/messages/{id}</code> gives queued, sent, delivered, rejected or failed, the error code and class, the plain failure (title, fix, retryable, and the raw code except for one-time codes) and a timeline.',
        'For SMS and RCS, signed webhooks go out only for <code>message.delivered</code>, <code>message.failed</code> and <code>message.inbound</code> (email adds bounced, complained, unsubscribed). Their <code>status</code> is Relay’s internal state name, such as <code>undelivered</code>, not the word failed. The dashboard shows logs, campaign progress nudged live over <span class="term">SSE</span> (server-sent events), and analytics by carrier, error and latency.'],
      refs: ['internal/api/messages.go::Server.SendMessage', 'internal/api/messages.go::Server.GetMessage', 'internal/api/webhook_emit.go::Server.MessageSettled', 'internal/domain/messaging/state.go::ContractStatus', 'internal/platform/config/config.go::Config'] },

    { title: 'Staff-only data, and two gaps', short: 'Staff only', tag: 'Insight',
      show: ['api', 'bind', 'rcs', 'settler', 'ch', 'pg', 'view', 'console'],
      focus: ['ch', 'view', 'console'], hot: ['console'],
      stats: { dir: 'to staff', fields: 'carrier, raw receipt', shown: { v: 'all rules shown', tone: 'bad' } },
      flows: [
        { path: ['ch', 'console'], kind: 'ok', n: 2, label: 'dlr_*, raw' },
        { path: ['ch', 'view'], kind: 'ok', n: 1, delay: 1.2 },
      ],
      pills: [
        { at: 'console', text: 'carrier, route, ref', icon: 'eye' },
        { at: 'view', text: 'flag never applied', icon: 'alert', warn: true },
        { at: 'pg', text: 'id: WhatsApp only', icon: 'tag', small: true },
      ],
      changed: [
        { sign: '+', text: 'Console: carrier, route, ref, receipt, text' },
        { sign: '-', text: 'customer_visible is never applied' },
        { sign: '-', text: 'providerMessageId only for WhatsApp' },
      ],
      body: ['The operator console (<code>/v1/operator/messages</code>) shows what customers never get per message: the carrier, route and carrier ref, the settling receipt’s <code>stat</code>, <code>err</code> and dates, the raw receipt, and the exact text sent, except for one-time codes.',
        'Two gaps. Each failure rule has a <code>customer_visible</code> flag meant to keep its explanation for staff, and nothing applies it, so customers see every rule. And <code>providerMessageId</code>, the carrier’s own id a customer could quote to support, is filled for WhatsApp only, never for SMS or RCS.'],
      idea: 'A strict packet goes out, a terse receipt comes back; the customer gets plain words and staff keep the raw receipt.',
      refs: ['internal/api/operator_sends.go', 'internal/api/failures.go::messageFailure', 'internal/api/messages.go::messageLogEntry', 'db/migrations/00081_failure_reasons.sql'] },
  ],
});
}
