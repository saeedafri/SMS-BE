/* Chapter "The basics": business messaging from zero. The first chapter of the course, for a
   reader who knows nothing about messaging. Facts about Relay cite the code (refs); facts about
   the world cite the outside evidence they came from (sources), with dates.

   Every scene is laid out on a 4.5-tile lattice, read left to right as a staircase:
     row gy 8     the business [-0.5,8] → Relay [4,8] → the next hop [8.5,8] → [13,8]
     row gy 3.5   what sits behind it (a bind, a register, a channel)
     rows -1/12.5 registers, regulators and stores, off the main path
   Wires run along the floor axes, so none crosses a node. The whole file is one block, so its
   constants never collide with another chapter's. */
{
const SPEC = { title: 'SMPP v3.4 specification (SMPP Developers Forum)', url: 'https://smpp.org/SMPP_v3_4_Issue1_2.pdf', date: '12 Oct 1999' };
const TCCCPR18 = { title: 'TRAI, TCCCPR 2018 (as published)', url: 'https://trai.gov.in/sites/default/files/2025-01/RegulationUcc19072018.pdf', date: '19 Jul 2018' };
const AMDT25 = { title: 'TRAI, TCCCPR (Second Amendment) 2025', url: 'https://trai.gov.in/sites/default/files/2025-02/Regulation_12022025.pdf', date: '12 Feb 2025' };
const PR119 = { title: 'TRAI press release 119/2026: Third Amendment', url: 'https://www.trai.gov.in/sites/default/files/2026-09/PR_No119of2026.pdf', date: '18 Sep 2026' };
const PR125 = { title: 'TRAI press release 125/2026: subscriber data', url: 'https://trai.gov.in/sites/default/files/2026-09/PR_No125of2026.pdf', date: '28 Sep 2026' };
const SHARES = { title: 'TelecomTalk, operator shares from TRAI data', url: 'https://telecomtalk.info/india-adds-6million-wireless-subscribers-july2026-trai/1011300/', date: 'Nov 2026' };
const MSG91 = { title: 'MSG91 SMS pricing (one provider’s list price)', url: 'https://msg91.com/in/pricing/sms', date: 'accessed Dec 2026' };
const SATZ = { title: 'Satzilio counter-comments to TRAI (termination charge)', url: 'https://www.trai.gov.in/sites/default/files/2025-12/STPL_30122025.pdf', date: '22 Dec 2025' };
const EXOTEL = { title: 'Exotel, why failed SMS are charged', url: 'https://docs.exotel.com/messaging-apis/why-do-you-charge-for-failed-smss', date: 'created 3 Oct 2025' };
const MSG91FAIL = { title: 'MSG91, are failed SMS charged?', url: 'https://msg91.com/help/MSG91/what-is-the-charge-per-sms-are-failed-sms-also-charged', date: 'undated' };
const RSREPLY = { title: 'Rajya Sabha reply via PTI / Outlook Business', url: 'https://www.outlookbusiness.com/news/consumers-complain-about-1722-lakh-pesky-calls-sms-till-may-this-year-mos-telecom', date: '24 Jul 2026' };
const SMSWIKI = { title: 'Wikipedia, SMS technical realisation (GSM)', url: 'https://en.wikipedia.org/wiki/Short_Message_Service_technical_realisation_(GSM)', date: 'accessed 20 Dec 2026' };
const DOTMNP = { title: 'DoT, Mobile Number Portability', url: 'https://dot.gov.in/access-services/mobile-number-portabilitymnp', date: 'accessed 20 Dec 2026' };
const SMPPDLR = { title: 'smpp.org, SMPP delivery receipt', url: 'https://smpp.org/smpp-delivery-receipt.html', date: 'accessed 20 Dec 2026' };
const TELQ = { title: 'TelQ, fake DLRs (vendor source)', url: 'https://telqtele.com/sms-testing-guides/fake-dlr', date: 'accessed 20 Dec 2026' };
const SINCHVP = { title: 'Sinch Support, validity period', url: 'https://support.sinch.com/hc/en-us/articles/53322027580051-Validity-Period-VP', date: '9 Jul 2026' };
const SMSPORTAL = { title: 'SMSPortal, SMPP PDU details', url: 'https://docs.smsportal.com/docs/smpp-pdu', date: 'accessed 20 Dec 2026' };
const GSM340 = { title: 'Wikipedia, GSM 03.40', url: 'https://en.wikipedia.org/wiki/GSM_03.40', date: 'accessed 20 Dec 2026' };
const PLIVO = { title: 'Plivo, encoding and concatenation', url: 'https://plivo.com/docs/messaging/concepts/encoding-and-concatenation', date: 'accessed 20 Dec 2026' };
const AWSMPS = { title: 'AWS End User Messaging, MPS limits', url: 'https://docs.aws.amazon.com/sms-voice/latest/userguide/sms-limitations-mps.html', date: 'accessed 20 Dec 2026' };
const DIR0824 = { title: 'TRAI Direction of 20 Aug 2024', url: 'https://www.trai.gov.in/sites/default/files/2024-09/Direction_20082024.pdf', date: '20 Aug 2024' };
const PR80 = { title: 'TRAI press release 80/2024: URL whitelisting', url: 'https://trai.gov.in/sites/default/files/PR_No.80of2024.pdf', date: '2024' };
const DIR1124 = { title: 'TRAI Direction of 30 Nov 2024: chain binding', url: 'https://trai.gov.in/sites/default/files/2024-12/Direction_30112024.pdf', date: '30 Nov 2024' };
const DIR1125 = { title: 'TRAI Directions of 18 Nov 2025: variable tags', url: 'https://trai.gov.in/sites/default/files/2025-11/Directions_18112025_0.PDF', date: '18 Nov 2025' };
const PR133 = { title: 'TRAI press release 133/2025', url: 'https://trai.gov.in/sites/default/files/2025-11/PR_No.133_of_2025.PDF', date: '18 Nov 2025' };
const INFOBIP = { title: 'Infobip messaging trends report 2026, India', url: 'https://www.infobip.com/news/infobip-messaging-trends-report-2026-india', date: '21 May 2026' };
const JIORCS = { title: 'Inc42, Jio’s new RCS business rates', url: 'https://inc42.com/buzz/jio-introduces-new-rcs-business-messaging-rates-for-iphone-users-in-india/', date: '9 Sep 2026' };
const GSEND = { title: 'Google, RCS for Business: send messages', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/build/messages/send', date: 'accessed 20 Dec 2026' };
const GBP = { title: 'Google, RCS for Business: best practices', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/best-practices', date: 'accessed 20 Dec 2026' };
const GUSE = { title: 'Google, agent use cases and business rules', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/agent-use-cases', date: 'accessed 20 Dec 2026' };
const METAPRICE = { title: 'Meta, WhatsApp pricing', url: 'https://developers.facebook.com/docs/whatsapp/pricing', date: 'accessed Dec 2026' };
const WARATES = { title: 'MyOperator, WhatsApp API pricing India 2026', url: 'https://myoperator.com/blog/whatsapp-business-api-pricing-india-2026', date: '2026' };
const METALIM = { title: 'Meta, WhatsApp messaging limits', url: 'https://developers.facebook.com/documentation/business-messaging/whatsapp/messaging-limits', date: 'accessed 20 Dec 2026' };
const METATPUT = { title: 'Meta, WhatsApp throughput', url: 'https://developers.facebook.com/documentation/business-messaging/whatsapp/throughput', date: 'accessed 20 Dec 2026' };
const TWILIOSMPP = { title: 'Twilio SMPP, key concepts', url: 'https://www.twilio.com/docs/smpp/key-concepts', date: 'accessed 20 Dec 2026' };
const ONB_TPL = { title: 'TRAI Direction of 12 May 2023 (header inactivity)', url: 'https://trai.gov.in/sites/default/files/2024-09/Direction_12052023.pdf', date: '12 May 2023' };
const MTALKZ = { title: 'mtalkz, RCS compliance and approval in India (vendor)', url: 'https://mtalkz.com/blog/rcs-compliance-approval-requirements-india', date: '20 Jul 2026' };
const MSG91RCS = { title: 'MSG91, RCS registration guide (vendor)', url: 'https://msg91.com/help/rcs/rcs-form-registration-guide', date: 'undated' };
const SINCHSMPP = { title: 'Sinch, SMPP', url: 'https://developers.sinch.com/docs/sms/smppold', date: 'accessed 20 Dec 2026' };

/* ------------------------------------------------------------------ */
/* 1. What business messaging is                                      */
/*                                                                    */
/*   main    businesses [-0.5,8] → Relay [4,8] → operator A [8.5,8] → operator B [13,8] */
/*   back    aggregator [4,3.5] (optional TM-A) → operator A;  handset [13,3.5]         */
/*   front   DLT ledger [8.5,12.5], read by operator A                                   */
/* ------------------------------------------------------------------ */
RELAY.lesson({
  id: 'what-is-a2p', chapter: 'basics', order: 1, title: 'What business messaging is', minutes: 8, level: 'Beginner',
  summary: 'Person-to-person versus application-to-person, the kinds of business message, everyone between a business and a phone, what each is paid for, and where Relay sits.',
  learn: [
    { text: 'What A2P means, and how it differs from texting a friend', at: 0 },
    { text: 'The kinds of business message, with examples', at: 1 },
    { text: 'Who carries a message from a business to a phone', at: 2 },
    { text: 'Who is paid for what, and where Relay sits', at: 5 },
  ],
  stats: [
    { id: 'who', label: 'Who', icon: 'users' },
    { id: 'kind', label: 'Message kind', icon: 'tag' },
    { id: 'money', label: 'Money', icon: 'coin' },
  ],

  scene: {
    label: 'From a business to a phone: the people in between',
    nodes: [
      { id: 'biz', kind: 'crowd', at: [-0.5, 8], tone: 'mint', count: 9, label: 'Businesses', sub: 'bank, shop, app' },
      { id: 'relay', kind: 'block', at: [4, 8], tone: 'blue', icon: 'send', label: 'Relay', sub: 'platform, TM-D' },
      { id: 'agg', kind: 'block', at: [4, 3.5], tone: 'slate', icon: 'layers', label: 'Aggregator', sub: 'TM-A, optional', size: 1.6, height: 0.9 },
      { id: 'oap', kind: 'tower', at: [8.5, 8], tone: 'orange', icon: 'antenna', label: 'Operator A', sub: 'sender’s side' },
      { id: 'dlt', kind: 'db', at: [8.5, 12.5], tone: 'violet', icon: 'database', label: 'DLT ledger', sub: 'registers' },
      { id: 'tap', kind: 'tower', at: [13, 8], tone: 'orange', icon: 'antenna', label: 'Operator B', sub: 'recipient’s' },
      { id: 'phone', kind: 'phone', at: [13, 3.5], tone: 'mint', label: 'Handset', sub: 'a person' },
    ],
    wires: [
      { id: 'w-biz-relay', from: 'biz', to: 'relay', via: [] },
      { id: 'w-relay-oap', from: 'relay', to: 'oap', via: [] },
      { id: 'w-relay-agg', from: 'relay', to: 'agg', via: [], dash: true },
      { id: 'w-agg-oap', from: 'agg', to: 'oap', via: [[8.5, 3.5]], dash: true },
      { id: 'w-oap-dlt', from: 'oap', to: 'dlt', via: [] },
      { id: 'w-oap-tap', from: 'oap', to: 'tap', via: [] },
      { id: 'w-tap-phone', from: 'tap', to: 'phone', via: [] },
    ],
    lanes: [],
  },

  steps: [
    { title: 'A business wants to reach a phone it does not own', short: 'The problem', tag: 'Problem',
      show: ['biz', 'phone'],
      focus: ['biz', 'phone'],
      stats: { who: 'Business, person', kind: '?', money: '–' },
      pills: [
        { at: 'biz', text: 'software writes it', icon: 'code' },
        { at: 'phone', text: 'a person reads it', icon: 'user' },
      ],
      changed: [
        { sign: '+', text: 'A business with something to say' },
        { sign: '+', text: 'A person with a phone, on someone else’s network' },
      ],
      body: ['When you text a friend, that is <span class="term">person-to-person</span> (P2P) messaging: one person types, one person reads. When your bank texts you a one-time code, software wrote it. That is <span class="term">application-to-person</span> (A2P) messaging, also called business messaging.',
        'A2P rides the same mobile networks as a text from a friend, but one sender can reach millions of phones in minutes. So it is registered, priced and policed separately, and the business needs help to get through.'],
      idea: 'Business messaging is software talking to people at scale. Everything in this course exists to make that fast, legal and provably delivered.' },

    { title: 'The kinds of business message', short: 'Kinds', tag: 'How it works',
      show: ['biz', 'phone'],
      focus: ['biz', 'phone'], hot: ['biz'],
      stats: { kind: 'OTP, service, promo' },
      pills: [
        { at: 'biz', text: 'OTP · service · promo', icon: 'tag' },
        { at: 'phone', text: 'promo carries opt-out', icon: 'ban' },
      ],
      changed: [
        { sign: '+', text: 'Transactional: a reply to what you just did' },
        { sign: '+', text: 'Service: news a customer expects' },
        { sign: '+', text: 'Promotional: an offer, with an opt-out' },
      ],
      body: ['<span class="term">Transactional</span>: a reply to something you just did, within 30 minutes, like a login OTP or a payment alert. <span class="term">Service</span>: news an existing customer expects, like a delivery update or a balance. <span class="term">Promotional</span>: an offer or a sale, which must carry a way to opt out.',
        'Indian rules add <span class="term">government</span> messages, which nobody can block. A single promotional line inside a service message makes the whole message promotional.',
        'The kind decides who may receive a message and when. It is fixed when the wording is registered, as lesson 3 shows, not chosen per send.'],
      sources: [AMDT25] },

    { title: 'Everyone between the business and the phone', short: 'The chain', tag: 'How it works',
      show: ['biz', 'relay', 'agg', 'oap', 'tap', 'phone'],
      focus: ['biz', 'relay', 'agg', 'oap', 'tap', 'phone'], hot: ['agg'],
      stats: { who: 'PE → TM → operator' },
      flows: [
        { path: ['biz', 'relay', 'oap', 'tap', 'phone'], kind: 'msg', n: 2 },
        { path: ['relay', 'agg', 'oap'], kind: 'msg', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'agg', text: 'at most two TMs', icon: 'layers' },
        { at: 'tap', text: 'other network: one hop', icon: 'route' },
      ],
      changed: [
        { sign: '+', text: 'The business is the Principal Entity (PE)' },
        { sign: '+', text: 'Telemarketers (TMs) carry it, at most two' },
        { sign: '+', text: 'Operators deliver it to the handset' },
      ],
      body: ['The business is the <span class="term">Principal Entity</span> (PE). It hands messages to a <span class="term">telemarketer</span> (TM): a company registered with the operators to carry business traffic. The rules allow at most two in a row, one that aggregates (TM-A) and one that delivers (TM-D).',
        'The delivering TM holds the connection into a mobile <span class="term">operator</span>. If the phone is on another network, the sender’s operator passes the message to the recipient’s operator, which hands it to the handset.'],
      sources: [AMDT25] },

    { title: 'Where Relay sits', short: 'Relay', tag: 'Key idea',
      show: ['biz', 'relay', 'agg', 'oap', 'tap', 'phone'],
      focus: ['biz', 'relay', 'oap'], hot: ['relay'],
      stats: { who: 'Relay' },
      flows: [{ path: ['biz', 'relay', 'oap'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'relay', text: 'API, checks, receipts', icon: 'shield' },
        { at: 'oap', text: 'chain ends with Relay', icon: 'link' },
      ],
      changed: [
        { sign: '+', text: 'Relay: the platform a business signs up to' },
        { sign: '+', text: 'Relay is also the delivering telemarketer' },
        { sign: '~', text: 'No aggregator needed between them' },
      ],
      body: ['Relay is the platform in the middle. A business signs up, registers its details, and sends through Relay’s API or dashboard. Relay checks each message against the rules, picks a route, holds the money and reports what happened.',
        'Relay is also the delivering telemarketer. The business attaches the platform’s TM id (Textify’s, in the code) to its PE on the operator’s DLT portal. When the deployment’s <code>DLT_TM_CHAIN</code> is set (empty by default), every Indian SMS carries a hash of that chain, ending with that id.'],
      refs: ['internal/api/messages.go::Server.SendMessage', 'internal/domain/compliance/india.go::india.RegistrationObjects', 'internal/connector/smpp.go::DLTChainHash', 'internal/platform/config/config.go::DLTTelemarketerChain'] },

    { title: 'The operators carry it', short: 'Operators', tag: 'How it works',
      show: ['biz', 'relay', 'agg', 'oap', 'dlt', 'tap', 'phone'],
      focus: ['relay', 'oap', 'dlt', 'tap'], hot: ['oap'],
      stats: { who: 'Operator' },
      flows: [
        { path: ['relay', 'oap', 'dlt'], kind: 'msg', n: 1 },
        { path: ['oap', 'tap', 'phone'], kind: 'msg', n: 1, delay: 1 },
      ],
      pills: [
        { at: 'oap', text: 'scrubs every message', icon: 'filter' },
        { at: 'dlt', text: 'kept by operators', icon: 'database' },
        { at: 'tap', text: '1,312 M subscribers', icon: 'users', small: true },
      ],
      changed: [
        { sign: '+', text: 'Jio, Airtel, Vi and BSNL own the networks' },
        { sign: '+', text: 'The sender’s operator checks DLT first' },
      ],
      body: ['Operators own the networks. At the end of August 2026 India had 1,312.25 million wireless subscribers. In October 2026 Jio held about 39%, Airtel 38%, Vi 15% and BSNL 7%, as summarised from TRAI data by a trade site.',
        'The sender’s operator, the <span class="term">originating access provider</span>, checks every business message against its <span class="term">DLT</span> registers before it delivers anything. Lesson 3 explains those registers.'],
      sources: [PR125, SHARES, AMDT25] },

    { title: 'Who is paid for what', short: 'Money', tag: 'How it works',
      show: ['biz', 'relay', 'agg', 'oap', 'dlt', 'tap', 'phone'],
      focus: ['biz', 'relay', 'oap', 'tap'], hot: ['relay'],
      stats: { money: 'per message' },
      flows: [
        { path: ['biz', 'relay'], kind: 'money', n: 1 },
        { path: ['relay', 'oap'], kind: 'money', n: 1, delay: 0.6 },
        { path: ['oap', 'tap'], kind: 'money', n: 1, delay: 1.2 },
      ],
      pills: [
        { at: 'biz', text: '₹0.16–0.25 + GST', icon: 'coin' },
        { at: 'tap', text: '₹0.02 + up to ₹0.05', icon: 'coin' },
        { at: 'oap', text: 'wholesale: unpublished', icon: 'eye', small: true },
      ],
      changed: [
        { sign: '+', text: 'The business pays the platform per message' },
        { sign: '+', text: 'The platform pays the operator' },
        { sign: '+', text: 'Operators settle with each other' },
      ],
      body: ['The business pays the platform per message. One Indian provider lists ₹0.25 a message at 5,000 messages, falling to ₹0.16 at 9.6 lakh, plus 18% GST. The platform pays the operator a wholesale price that no operator publishes.',
        'Between operators, the recipient’s operator charges the sender’s about ₹0.02 to terminate an SMS (per a filing with TRAI), plus a commercial charge of up to ₹0.05. The person with the phone is nobody’s customer here, but holds the right to refuse.',
        'Relay prices each country, channel and category per segment, holds that amount when a message is sent, and keeps it only on delivery.'],
      refs: ['internal/store/wallet.go::FindPricingRate', 'internal/domain/messaging/state.go::EffectOf'],
      sources: [MSG91, AMDT25, SATZ] },

    { title: 'Operators reportedly bill on submit, Relay bills on delivery', short: 'The gap', tag: 'Case',
      show: ['biz', 'relay', 'agg', 'oap', 'dlt', 'tap', 'phone'],
      focus: ['biz', 'relay', 'oap'], hot: ['relay'],
      stats: { money: { v: 'Relay absorbs it', tone: 'bad' } },
      flows: [
        { path: ['relay', 'oap'], kind: 'money', n: 1 },
        { path: ['relay', 'biz'], kind: 'money', n: 1, delay: 1, label: 'refund' },
      ],
      pills: [
        { at: 'oap', text: 'billed on submit', icon: 'receipt', warn: true },
        { at: 'biz', text: 'refund if undelivered', icon: 'refresh' },
      ],
      changed: [
        { sign: '+', text: 'Operators charge per SMS submitted' },
        { sign: '~', text: 'Relay refunds what is not delivered' },
      ],
      body: ['Exotel, an Indian provider, says operators charge for every SMS submitted, delivered or not, and so it bills failed messages too. MSG91 says the same of its own billing.',
        'Relay refunds anything not confirmed delivered: undelivered, rejected by the carrier, or expired. The cost of a message that never arrived falls on Relay, not the customer, so Relay’s price has to carry that risk.'],
      idea: '“Charged only on delivery” is Relay’s promise to its customers. Operators make no such promise to Relay.',
      refs: ['internal/domain/messaging/state.go::EffectOf'],
      sources: [EXOTEL, MSG91FAIL] },

    { title: 'The person can say no', short: 'Refusal', tag: 'Case',
      show: ['biz', 'relay', 'agg', 'oap', 'dlt', 'tap', 'phone'],
      focus: ['oap', 'dlt', 'phone'], hot: ['phone'],
      stats: { kind: 'promotional' },
      flows: [{ path: ['relay', 'oap', 'dlt'], kind: 'fail', n: 1 }],
      pills: [
        { at: 'phone', text: 'DND by calling 1909', icon: 'ban' },
        { at: 'dlt', text: 'blocked: never arrives', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'People register preferences through 1909' },
        { sign: '~', text: 'A blocked message is dropped, not delayed' },
      ],
      body: ['The person at the end has rights. By calling or texting <b>1909</b>, anyone can block promotional messages, fully or by category. By May 2026, 24.53 crore people had set such a preference, and DLT blocked over 27.7 crore promotional calls and SMS a day.',
        'Those two figures come from a Rajya Sabha reply, as reported by PTI. A message that ignores a preference never arrives, and a sender that draws enough complaints loses its service. Lesson 3 covers how.'],
      sources: [AMDT25, RSREPLY] },

    { title: 'One message, many hands', short: 'Summary', tag: 'Insight',
      show: ['biz', 'relay', 'agg', 'oap', 'dlt', 'tap', 'phone'],
      focus: ['biz', 'relay', 'oap', 'tap', 'phone'], hot: ['relay'],
      stats: { who: 'all of them', kind: 'any', money: 'kept on delivery' },
      flows: [
        { path: ['biz', 'relay', 'oap', 'tap', 'phone'], kind: 'msg', n: 2 },
        { path: ['phone', 'tap', 'oap', 'relay', 'biz'], kind: 'dlr', n: 1, delay: 1.6 },
      ],
      pills: [
        { at: 'relay', text: 'platform + TM-D', icon: 'send' },
        { at: 'phone', text: 'receipt flows back', icon: 'check', tone: 'green' },
      ],
      changed: [
        { sign: '~', text: 'Message out: business → Relay → operators → phone' },
        { sign: '~', text: 'Proof and money flow back the other way' },
      ],
      body: ['A business writes the message. Relay checks and submits it under a declared telemarketer chain. The sender’s operator scrubs it against DLT and delivers it, through the recipient’s operator if needed, and the handset receives it. Proof of delivery and money travel back the other way.',
        'Relay sits where the business’s software meets the networks: it owns the API, the rules check, the route and the proof.'],
      idea: 'Next: what actually happens on the wire between Relay and the operator, and what “delivered” really proves.' },
  ],
});

/* ------------------------------------------------------------------ */
/* 2. How an SMS reaches a phone                                      */
/*                                                                    */
/*   main    app [-0.5,8] → Relay API [4,8]                                            */
/*   back    Settler [-0.5,3.5] ← SMPP bind [4,3.5] → SMSC [8.5,3.5] → handset [13,3.5] */
/*   far     Reconciler [-0.5,-1] → Settler;  HLR [8.5,-1] ← SMSC                       */
/* ------------------------------------------------------------------ */
RELAY.lesson({
  id: 'sms-to-a-phone', chapter: 'basics', order: 2, title: 'How an SMS reaches a phone', minutes: 11, level: 'Beginner',
  summary: 'From an API call to a handset: SMPP binds, submit_sm, store and forward, delivery receipts and what “delivered” really proves, and why long messages cost more.',
  learn: [
    { text: 'What an SMPP bind and a submit_sm are', at: 2 },
    { text: 'Why “accepted” is not “delivered”', at: 3 },
    { text: 'What a delivery receipt says, and what it cannot', at: 5 },
    { text: 'How characters become segments, and segments become cost', at: 8 },
  ],
  stats: [
    { id: 'where', label: 'Where', icon: 'route' },
    { id: 'status', label: 'Status', icon: 'inbox' },
    { id: 'money', label: 'Money', icon: 'wallet' },
    { id: 'parts', label: 'Segments', icon: 'layers' },
  ],

  scene: {
    label: 'An SMS from an API call to a handset and back',
    nodes: [
      { id: 'app', kind: 'server', at: [-0.5, 8], tone: 'slate', icon: 'code', label: 'Business\napp', sub: 'its own code' },
      { id: 'api', kind: 'block', at: [4, 8], tone: 'blue', icon: 'globe', label: 'Relay API', sub: '/v1/messages' },
      { id: 'bind', kind: 'block', at: [4, 3.5], tone: 'mint', icon: 'plug', label: 'SMPP bind', sub: 'TCP session' },
      { id: 'settle', kind: 'block', at: [-0.5, 3.5], tone: 'mint', icon: 'wallet', label: 'Settler', sub: 'keep or refund', size: 1.6, height: 0.9 },
      { id: 'recon', kind: 'block', at: [-0.5, -1], tone: 'slate', icon: 'clock', label: 'Reconciler', sub: 'silent 48 h', size: 1.6, height: 0.9 },
      { id: 'smsc', kind: 'tower', at: [8.5, 3.5], tone: 'orange', icon: 'antenna', label: 'Operator\nSMSC', sub: 'store, forward' },
      { id: 'hlr', kind: 'db', at: [8.5, -1], tone: 'violet', icon: 'database', label: 'HLR', sub: 'where is it?' },
      { id: 'phone', kind: 'phone', at: [13, 3.5], tone: 'mint', label: 'Handset', sub: 'on or off' },
    ],
    wires: [
      { id: 'w-app-api', from: 'app', to: 'api', via: [] },
      { id: 'w-api-bind', from: 'api', to: 'bind', via: [] },
      { id: 'w-bind-smsc', from: 'bind', to: 'smsc', via: [] },
      { id: 'w-smsc-hlr', from: 'smsc', to: 'hlr', via: [], dash: true },
      { id: 'w-smsc-phone', from: 'smsc', to: 'phone', via: [] },
      { id: 'w-bind-settle', from: 'bind', to: 'settle', via: [] },
      { id: 'w-settle-app', from: 'settle', to: 'app', via: [], dash: true },
      { id: 'w-recon-settle', from: 'recon', to: 'settle', via: [], dash: true },
    ],
    lanes: [
      { id: 'validity', from: [10.6, 6.4], to: [13.4, 6.4], label: 'validity period' },
    ],
  },

  steps: [
    { title: 'Did the code arrive?', short: 'The problem', tag: 'Problem',
      show: ['app', 'api', 'bind', 'smsc', 'phone'],
      focus: ['app', 'smsc', 'phone'],
      stats: { where: '–', status: '–', money: '–', parts: '–' },
      flows: [{ path: ['app', 'api', 'bind', 'smsc', 'phone'], kind: 'msg', n: 1 }],
      pills: [
        { at: 'app', text: 'where is my code?', icon: 'alert', warn: true },
        { at: 'smsc', text: 'took it ≠ phone got it', icon: 'x' },
      ],
      changed: [
        { sign: '+', text: 'An app sends a login code by SMS' },
        { sign: '+', text: 'It needs two answers, at two different times' },
      ],
      body: ['A shop’s app sends a login code. Seconds later its user asks “where is my code?” The app needs two answers: did the network take the message, and did the phone get it?',
        'Those are different questions. They are answered at different times, by different messages, and only the second one is worth paying for.'],
      idea: '“Accepted” means the operator took the message. “Delivered” means the network says the handset got it. Never show one as the other.',
      refs: ['internal/domain/messaging/state.go::ContractStatus'] },

    { title: 'The app calls an API', short: 'API call', tag: 'How it works',
      show: ['app', 'api', 'bind', 'smsc', 'phone'],
      focus: ['app', 'api'], hot: ['api'],
      stats: { where: 'Relay', status: 'queued', money: 'held' },
      flows: [
        { path: ['app', 'api'], kind: 'msg', n: 1, once: true },
        { path: ['api', 'app'], kind: 'ok', n: 1, once: true, delay: 0.9, label: '202' },
      ],
      pills: [
        { at: 'api', text: '202, status queued', icon: 'check', tone: 'green' },
        { at: 'app', text: 'keeps the message id', icon: 'tag' },
      ],
      changed: [
        { sign: '+', text: 'One HTTPS request: POST /v1/messages' },
        { sign: '+', text: 'Relay checks, holds the price, answers 202' },
        { sign: '~', text: 'Everything after runs in the background' },
      ],
      body: ['The business’s code makes one HTTPS request: <code>POST /v1/messages</code> with a sender, a number, the text and, in India, a registered template. Relay checks it, holds the price, and answers <code>202</code> at once with a message id and the status <code>queued</code> (with the send journal on, the default).',
        'That answer comes before any operator has seen the message. Everything after it happens in the background, and the app hears about it later through a webhook.'],
      refs: ['internal/api/messages.go::Server.SendMessage', 'internal/sending/send_journal.go::Service.acceptBatch', 'internal/connector/connector.go::Connector'] },

    { title: 'A bind into the operator', short: 'SMPP bind', tag: 'How it works',
      show: ['app', 'api', 'bind', 'smsc', 'phone'],
      focus: ['api', 'bind', 'smsc'], hot: ['bind'],
      stats: { where: 'SMPP bind' },
      flows: [{ path: ['api', 'bind'], kind: 'msg', n: 1 }],
      pills: [
        { at: 'bind', text: 'transceiver by default', icon: 'plug' },
        { at: 'smsc', text: 'speaks SMPP v3.4', icon: 'antenna' },
      ],
      changed: [
        { sign: '+', text: 'SMPP: the protocol operators speak' },
        { sign: '+', text: 'A bind: a long-lived TCP session to the SMSC' },
        { sign: '~', text: 'enquire_link keeps the line proven alive' },
      ],
      body: ['Operators do not take HTTP. They speak <span class="term">SMPP</span>, Short Message Peer-to-Peer. The sender, which SMPP calls an <span class="term">ESME</span>, opens a long-lived TCP session, a <span class="term">bind</span>, to the operator’s <span class="term">SMSC</span>, the short message service centre that stores and routes texts.',
        'A transmitter bind only sends, a receiver only receives, a transceiver does both. Either side sends <code>enquire_link</code> now and then to prove the line is alive. Relay binds as a transceiver unless told otherwise, at the speed each operator grants.'],
      refs: ['internal/connector/smpp.go::SMPPConfig', 'internal/connector/smpp.go::smppConnector'],
      sources: [SPEC] },

    { title: 'submit_sm, and what “accepted” means', short: 'submit_sm', tag: 'Key idea',
      show: ['app', 'api', 'bind', 'smsc', 'phone'],
      focus: ['bind', 'smsc'], hot: ['smsc'],
      stats: { where: 'Operator SMSC', status: 'sent (accepted)' },
      flows: [
        { path: ['bind', 'smsc'], kind: 'msg', n: 1, once: true, label: 'submit_sm' },
        { path: ['smsc', 'bind'], kind: 'ok', n: 1, once: true, delay: 0.9, label: 'resp' },
      ],
      pills: [
        { at: 'smsc', text: 'resp: its message id', icon: 'receipt' },
        { at: 'bind', text: 'asks for every receipt', icon: 'inbox' },
      ],
      changed: [
        { sign: '+', text: 'submit_sm carries one message (or one part)' },
        { sign: '+', text: 'submit_sm_resp: valid, taken for delivery' },
        { sign: '~', text: 'Relay shows the customer “sent”' },
      ],
      body: ['Relay sends each message as a <code>submit_sm</code>: the header, the number, the text, a request for a receipt, and in India the PE id, template id and chain hash as extra fields. The SMSC answers <code>submit_sm_resp</code> with its own message id.',
        'That answer only says the message is valid and taken for onward delivery. Relay records <code>accepted</code> and shows the customer “sent”, never “delivered”. The spec suggests no more than 10 requests awaiting answers on a bind at once.'],
      refs: ['internal/connector/smpp.go::smppParts', 'internal/connector/smpp.go::DefaultSMPPProtocol', 'internal/domain/messaging/state.go::ContractStatus'],
      sources: [SPEC] },

    { title: 'Finding the phone: store and forward', short: 'Store, forward', tag: 'How it works',
      show: ['app', 'api', 'bind', 'smsc', 'hlr', 'phone', 'validity'],
      focus: ['smsc', 'hlr', 'phone', 'validity'], hot: ['hlr'],
      stats: { where: 'operator network' },
      flows: [
        { path: ['smsc', 'hlr'], kind: 'ok', n: 1, once: true },
        { path: ['smsc', 'phone'], kind: 'msg', n: 1, delay: 0.9 },
      ],
      pills: [
        { at: 'hlr', text: 'where is it now?', icon: 'search' },
        { at: 'phone', text: 'off? kept, retried', icon: 'clock' },
      ],
      changed: [
        { sign: '+', text: 'The SMSC asks the HLR where the phone is' },
        { sign: '+', text: 'Phone off: the SMSC keeps it and retries' },
        { sign: '~', text: 'Relay plays no part here: it waits' },
      ],
      body: ['The SMSC asks the recipient’s <span class="term">HLR</span>, the network’s register of where each subscriber is right now, and forwards the message to the part of the network serving that phone.',
        'If the phone is off or out of coverage, the SMSC keeps the message and tries again; the network tells it when the phone is back. That is <span class="term">store and forward</span>. Relay plays no part here: it waits.',
        'Ported numbers route by numbers the DoT assigns to operators. How Indian aggregators look them up is not documented in any source this course found.'],
      sources: [SMSWIKI, DOTMNP, SPEC] },

    { title: 'The delivery receipt', short: 'Receipt', tag: 'How it works',
      show: ['app', 'api', 'bind', 'settle', 'smsc', 'hlr', 'phone', 'validity'],
      focus: ['phone', 'smsc', 'bind', 'settle', 'app'], hot: ['settle'],
      stats: { status: { v: 'delivered', tone: 'good' }, money: 'kept' },
      flows: [{ path: ['phone', 'smsc', 'bind', 'settle', 'app'], kind: 'dlr', n: 1 }],
      pills: [
        { at: 'settle', text: 'DELIVRD: keep the hold', icon: 'check', tone: 'green' },
        { at: 'bind', text: 'deliver_sm, then ack', icon: 'inbox' },
      ],
      changed: [
        { sign: '+', text: 'deliver_sm flagged as a receipt' },
        { sign: '+', text: 'Settler: DELIVRD keeps, anything else refunds' },
        { sign: '+', text: 'The business’s webhook fires' },
      ],
      body: ['When the message reaches a final state, the SMSC sends a <span class="term">delivery receipt</span> (DLR) back over the bind, as a <code>deliver_sm</code> flagged as a receipt. Its text typically reads <code>id:… stat:DELIVRD err:000</code>; other final states include <code>UNDELIV</code>, <code>EXPIRED</code> and <code>REJECTD</code>.',
        'Relay reads the flag to tell a receipt from a person replying, matches the id to the message, and passes it to the <span class="term">Settler</span>: <code>DELIVRD</code> keeps the held money, anything else refunds it. Then the business’s webhook fires.'],
      refs: ['internal/connector/smpp.go::SMPPBind.handle', 'internal/connector/smpp.go::parseDeliveryReceipt', 'internal/sending/settler.go::Settler.Receipt', 'internal/domain/messaging/state.go::EffectOf'],
      sources: [SPEC, SMPPDLR] },

    { title: 'What “delivered” does not prove', short: 'Limits', tag: 'Case',
      show: ['app', 'api', 'bind', 'settle', 'smsc', 'hlr', 'phone', 'validity'],
      focus: ['smsc', 'bind', 'settle'], hot: ['smsc'],
      stats: { status: 'delivered?' },
      flows: [{ path: ['smsc', 'bind', 'settle'], kind: 'dlr', n: 1 }],
      pills: [
        { at: 'settle', text: 'not a read receipt', icon: 'eye' },
        { at: 'smsc', text: 'format: vendor-specific', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '~', text: 'Delivered: the network says the phone took it' },
        { sign: '-', text: 'Not read, and only as honest as the route' },
      ],
      body: ['“Delivered” means the terminating network says the handset accepted the message. It does not mean anyone read it: SMPP has a separate read acknowledgement that bulk SMS rarely uses.',
        'The receipt’s text format is vendor-specific and its error codes are network-specific, so Relay reads named fields rather than trusting their order. Some suppliers, often on grey routes, report “delivered” for messages that never arrived; that warning comes from vendors who sell testing, so its size is unverified.'],
      idea: 'A receipt is only as honest as the route that sends it.',
      refs: ['internal/connector/smpp.go::receiptFields'],
      sources: [SPEC, SMPPDLR, TELQ] },

    { title: 'The phone stays off', short: 'Expiry', tag: 'Case',
      show: ['app', 'api', 'bind', 'settle', 'recon', 'smsc', 'hlr', 'phone', 'validity'],
      focus: ['phone', 'validity', 'recon', 'settle'], hot: ['recon'],
      stats: { status: { v: 'expired', tone: 'bad' }, money: { v: 'refunded', tone: 'good' } },
      flows: [
        { path: ['recon', 'settle'], kind: 'money', n: 1 },
        { path: ['settle', 'app'], kind: 'ok', n: 1, delay: 0.9 },
      ],
      pills: [
        { at: 'recon', text: 'silent 48 h: expired', icon: 'clock', warn: true },
        { at: 'phone', text: 'never came back', icon: 'x' },
      ],
      changed: [
        { sign: '+', text: 'The SMSC gives up at its validity period' },
        { sign: '+', text: 'Relay gives up after 48 hours of silence' },
        { sign: '~', text: 'Expired: the hold is refunded' },
      ],
      body: ['Each message has a <span class="term">validity period</span>: after it, the SMSC discards the message and generally sends an <code>EXPIRED</code> receipt. There is no single default; one provider uses 24 hours, another 2 days.',
        'Receipts can also be lost. So Relay keeps its own clock: a message accepted but silent for 48 hours is marked <code>expired</code> by the reconciler, which runs every 15 minutes, and its money is refunded. Each run looks back only 6 hours past that cutoff, in batches of 50,000.'],
      refs: ['internal/sending/reconciler.go::DefaultValidityWindow=48 * time.Hour', 'internal/sending/reconciler.go::ReconcileLookback=6 * time.Hour', 'internal/sending/reconciler.go::Service.Reconcile', 'cmd/control-api/main.go::run'],
      sources: [SPEC, SINCHVP, SMSPORTAL] },

    { title: 'Long messages are several SMS', short: 'Segments', tag: 'Key idea',
      show: ['app', 'api', 'bind', 'smsc', 'phone'],
      focus: ['api', 'bind', 'smsc'], hot: ['bind'],
      stats: { parts: '2 for 161 chars' },
      flows: [{ path: ['api', 'bind', 'smsc'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'bind', text: '161 chars = 2 parts', icon: 'layers' },
        { at: 'api', text: 'one emoji: 70 a part', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'GSM-7: 160 alone, 153 per part' },
        { sign: '+', text: 'UCS-2: 70 alone, 67 per part' },
        { sign: '~', text: 'One split, for the wire and the bill' },
      ],
      body: ['One SMS carries 140 bytes: 160 characters in <span class="term">GSM-7</span>, the basic alphabet every phone supports, or 70 in <span class="term">UCS-2</span>, needed for Hindi, emoji or curly quotes. One such character switches the whole message to UCS-2.',
        'Longer texts are split into <span class="term">segments</span> joined by a small header, leaving 153 or 67 characters each. Operators and prices count segments: a 161-character message is two.',
        'Relay splits a body once: the SMPP client sends those exact parts and billing counts them, so the charge and the wire cannot disagree.'],
      refs: ['internal/domain/billing/segments.go::Segments', 'internal/domain/billing/segments.go::gsm7SingleLimit=160', 'internal/domain/billing/segments.go::gsm7MultiLimit=153', 'internal/domain/billing/segments.go::ucs2SingleLimit=70', 'internal/domain/billing/segments.go::ucs2MultiLimit=67'],
      sources: [GSM340, PLIVO, SPEC, AWSMPS] },

    { title: 'From one API call to one handset', short: 'Summary', tag: 'Insight',
      show: ['app', 'api', 'bind', 'settle', 'recon', 'smsc', 'hlr', 'phone', 'validity'],
      focus: ['app', 'api', 'bind', 'settle', 'smsc', 'phone'], hot: ['bind'],
      stats: { where: 'handset', status: 'delivered', money: 'kept', parts: 'counted once' },
      flows: [
        { path: ['app', 'api', 'bind', 'smsc', 'phone'], kind: 'msg', n: 1 },
        { path: ['phone', 'smsc', 'bind', 'settle', 'app'], kind: 'dlr', n: 1, delay: 1.8 },
      ],
      pills: [
        { at: 'smsc', text: 'accepted: will try', icon: 'antenna' },
        { at: 'settle', text: 'delivered: pay', icon: 'check', tone: 'green' },
      ],
      changed: [
        { sign: '~', text: 'Out: API, 202, submit_sm, store and forward' },
        { sign: '~', text: 'Back: receipt over the bind, money settled' },
        { sign: '~', text: 'Silence: expired at 48 h, refunded' },
      ],
      body: ['An API call and a 202; a <code>submit_sm</code> over a bind and its response (“sent”); an HLR lookup and store and forward; a delivery receipt back over the same bind; the money kept or refunded. Silence ends in expiry after 48 hours.',
        'Two clocks run on every message: the operator’s validity period and Relay’s own.'],
      idea: 'Accepted is the operator’s promise to try. Delivered is the network’s report that it worked. Relay charges only for the second.' },
  ],
});

/* ------------------------------------------------------------------ */
/* 3. India's rules in plain words                                    */
/*                                                                    */
/*   main    business [-0.5,8] → Relay [4,8] → operator [8.5,8] → handset [13,8]       */
/*   back    header + template [-0.5,3.5] → DLT ledger [4,3.5] ⇠ operator scrubs        */
/*   far     TRAI [-0.5,-1] ⇢ DLT;  front: DND register [8.5,12.5] ← operator, handset */
/* ------------------------------------------------------------------ */
RELAY.lesson({
  id: 'india-rules', chapter: 'basics', order: 3, title: 'India’s rules in plain words', minutes: 12, level: 'Beginner',
  summary: 'TRAI’s commercial-messaging rules from zero: DLT and what a business registers, headers, templates and categories, the promotional window, DND, links, the telemarketer chain, variable tags, the 2026 amendment and penalties, and where Relay enforces each one.',
  learn: [
    { text: 'What DLT is and what a business must register', at: 1 },
    { text: 'How headers, templates and categories fit together', at: 4 },
    { text: 'Which rules Relay checks before sending, and which it cannot yet', at: 7 },
    { text: 'Who is penalised when the rules are broken', at: 8 },
  ],
  stats: [
    { id: 'rule', label: 'Rule', icon: 'shield' },
    { id: 'relay', label: 'Relay', icon: 'check' },
    { id: 'since', label: 'Since', icon: 'clock' },
  ],

  scene: {
    label: 'India’s DLT rules around one commercial SMS',
    nodes: [
      { id: 'pe', kind: 'crowd', at: [-0.5, 8], tone: 'mint', count: 6, size: [2.6, 1.8], label: 'Business', sub: 'Principal Entity' },
      { id: 'relay', kind: 'block', at: [4, 8], tone: 'blue', icon: 'filter', label: 'Relay', sub: 'checks, TM-D' },
      { id: 'oap', kind: 'tower', at: [8.5, 8], tone: 'orange', icon: 'antenna', label: 'Operator', sub: 'scrubs DLT' },
      { id: 'phone', kind: 'phone', at: [13, 8], tone: 'mint', label: 'Handset', sub: 'can say no' },
      { id: 'tpl', kind: 'block', at: [-0.5, 3.5], tone: 'sand', icon: 'tag', label: 'Header,\ntemplate', sub: 'registered', size: 1.6, height: 0.9 },
      { id: 'dlt', kind: 'db', at: [4, 3.5], tone: 'violet', icon: 'database', label: 'DLT ledger', sub: 'registers' },
      { id: 'trai', kind: 'block', at: [-0.5, -1], tone: 'slate', icon: 'building', label: 'TRAI', sub: 'regulator', size: 1.6, height: 0.9 },
      { id: 'dnd', kind: 'db', at: [8.5, 12.5], tone: 'rose', icon: 'ban', label: 'DND register', sub: 'set via 1909' },
    ],
    wires: [
      { id: 'w-pe-relay', from: 'pe', to: 'relay', via: [] },
      { id: 'w-relay-oap', from: 'relay', to: 'oap', via: [] },
      { id: 'w-oap-phone', from: 'oap', to: 'phone', via: [] },
      { id: 'w-pe-tpl', from: 'pe', to: 'tpl', via: [] },
      { id: 'w-tpl-dlt', from: 'tpl', to: 'dlt', via: [] },
      { id: 'w-dlt-oap', from: 'dlt', to: 'oap', via: [[8.5, 3.5]], dash: true },
      { id: 'w-trai-dlt', from: 'trai', to: 'dlt', via: [[4, -1]], dash: true },
      { id: 'w-oap-dnd', from: 'oap', to: 'dnd', via: [] },
      { id: 'w-phone-dnd', from: 'phone', to: 'dnd', via: [[13, 12.5]], dash: true },
    ],
    lanes: [],
  },

  steps: [
    { title: 'Spam made the rules', short: 'The problem', tag: 'Problem',
      show: ['pe', 'relay', 'oap', 'phone'],
      focus: ['oap', 'phone'],
      stats: { rule: '–', relay: '–', since: '–' },
      flows: [{ path: ['pe', 'relay', 'oap'], kind: 'fail', n: 2 }],
      pills: [
        { at: 'oap', text: '27.7 crore blocked/day', icon: 'ban', warn: true },
        { at: 'phone', text: '24.53 crore on DND', icon: 'users' },
      ],
      changed: [
        { sign: '+', text: 'Every commercial SMS is checked before delivery' },
        { sign: '+', text: 'A message that breaks a rule is dropped' },
      ],
      body: ['Cheap messages invite spam. India’s answer is a rulebook that every commercial message is checked against before an operator delivers it. In May 2026 that check blocked over 27.7 crore promotional calls and SMS a day, and 24.53 crore people had registered do-not-disturb preferences.',
        'Those figures come from a Rajya Sabha reply, reported by PTI. A message that breaks a rule is not delayed: it is dropped. A sender that keeps breaking them loses its service.'],
      sources: [RSREPLY] },

    { title: 'TCCCPR and DLT', short: 'DLT', tag: 'How it works',
      show: ['pe', 'relay', 'oap', 'phone', 'dlt', 'trai'],
      focus: ['trai', 'dlt', 'oap'], hot: ['dlt'],
      stats: { rule: 'TCCCPR 2018', since: '19 Jul 2018' },
      flows: [
        { path: ['trai', 'dlt'], kind: 'ok', n: 1 },
        { path: ['dlt', 'oap'], kind: 'ok', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'trai', text: 'amended 2025, 2026', icon: 'list' },
        { at: 'dlt', text: 'entity, header, template', icon: 'database' },
      ],
      changed: [
        { sign: '+', text: 'TRAI’s regulation: TCCCPR 2018' },
        { sign: '+', text: 'DLT: shared registers the operators keep' },
      ],
      body: ['The rulebook is TRAI’s <span class="term">TCCCPR 2018</span>, the Telecom Commercial Communications Customer Preference Regulations. It was amended in February 2025 and again in September 2026, and TRAI sets deadlines in between by direction.',
        'It runs on <span class="term">DLT</span>, distributed ledger technology: registers the operators keep for entities, headers, content templates, consents, consent templates, customer preferences and complaints. An operator checks each message against them.'],
      sources: [TCCCPR18, AMDT25, PR119] },

    { title: 'The business and its telemarketer', short: 'PE and TM', tag: 'How it works',
      show: ['pe', 'relay', 'oap', 'phone', 'dlt', 'trai', 'tpl'],
      focus: ['pe', 'relay', 'tpl'], hot: ['pe'],
      stats: { rule: 'PE + TM chain', relay: 'asks; staff approve' },
      flows: [
        { path: ['pe', 'tpl', 'dlt'], kind: 'msg', n: 1 },
        { path: ['pe', 'relay'], kind: 'msg', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'pe', text: 'PAN, KYC, biometrics', icon: 'user' },
        { at: 'relay', text: 'TM link: self-attested', icon: 'link' },
      ],
      changed: [
        { sign: '+', text: 'The business registers as a Principal Entity' },
        { sign: '+', text: 'It names its telemarketers, at most two' },
        { sign: '~', text: 'Relay records both; an operator approves' },
      ],
      body: ['A business registers on an operator’s DLT portal as a <span class="term">Principal Entity</span>, with physical verification and biometric checks of its signatory. It then names the <span class="term">telemarketers</span> allowed to carry its traffic: at most two, one aggregating and one delivering.',
        'Relay asks for the same: legal name, PAN, entity type and a compliance email, then a self-attested <span class="term">telemarketer mapping</span>. Relay cannot see the DLT portal, so platform staff approve each registration by hand.'],
      refs: ['internal/domain/compliance/india.go::india.RegistrationObjects'],
      sources: [AMDT25] },

    { title: 'The header', short: 'Header', tag: 'How it works',
      show: ['pe', 'relay', 'oap', 'phone', 'dlt', 'trai', 'tpl'],
      focus: ['tpl', 'relay', 'phone'], hot: ['tpl'],
      stats: { rule: 'Header', relay: '6 characters', since: 'suffix: 2025' },
      flows: [{ path: ['tpl', 'dlt'], kind: 'msg', n: 1 }],
      pills: [
        { at: 'tpl', text: '-P -S -T -G', icon: 'tag' },
        { at: 'relay', text: 'exactly 6 characters', icon: 'filter' },
      ],
      changed: [
        { sign: '+', text: 'A header is the sender name a phone shows' },
        { sign: '+', text: 'A suffix names its kind (since 2025)' },
        { sign: '~', text: 'Relay: six characters; category on template' },
      ],
      body: ['A <span class="term">header</span> is the sender name a phone shows, such as a bank’s short brand code. The regulation allows up to 11 letters or digits, and since 2025 a suffix names the kind: <b>-P</b> promotional, <b>-S</b> service, <b>-T</b> transactional, <b>-G</b> government. When operators began showing it is unverified.',
        'Relay accepts a header of exactly six letters or digits, the shape its code says DLT issues; a longer registered header would be refused today. Relay keeps the category on each template, not on the header. Unused headers are switched off: after 90 days under the 2025 amendment, after 30 under a 2023 direction.'],
      refs: ['internal/domain/compliance/india.go::india.ValidateHeader'],
      sources: [AMDT25, ONB_TPL] },

    { title: 'Templates and categories', short: 'Templates', tag: 'Key idea',
      show: ['pe', 'relay', 'oap', 'phone', 'dlt', 'trai', 'tpl'],
      focus: ['tpl', 'dlt', 'relay', 'oap'], hot: ['relay'],
      stats: { rule: 'Content template', relay: 'matched per send' },
      flows: [
        { path: ['pe', 'relay', 'oap'], kind: 'msg', n: 1 },
        { path: ['dlt', 'oap'], kind: 'ok', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'relay', text: 'text must match', icon: 'filter' },
        { at: 'dlt', text: '≤3 vars, 30 chars each', icon: 'list' },
      ],
      changed: [
        { sign: '+', text: 'Every message matches a registered template' },
        { sign: '+', text: 'The category is fixed at registration' },
        { sign: '~', text: 'Relay matches the text end to end' },
      ],
      body: ['Every message must match a <span class="term">content template</span>: registered text with variable slots. By default a template holds at most 3 variables of 30 characters, at least 30% fixed text, and belongs to one header. Its category is fixed at registration: a wrong one blacklists the template, and five blacklisted suspend the sender a month.',
        'Relay requires a registered template on every Indian send, checks it belongs to the sender, and matches the text end to end, each variable at most 30 characters. It does not count variables or the fixed share.'],
      refs: ['internal/domain/compliance/india.go::india.RequiresRegisteredTemplate', 'internal/domain/messaging/template_binding.go::MatchesTemplate', 'internal/domain/messaging/template_binding.go::dltVariableMax=30', 'internal/domain/messaging/gate.go::ErrSenderTemplateMismatch'],
      sources: [AMDT25, DIR0824] },

    { title: 'Promotional: hours and DND', short: 'Promo rules', tag: 'How it works',
      show: ['pe', 'relay', 'oap', 'phone', 'dlt', 'trai', 'tpl', 'dnd'],
      focus: ['relay', 'oap', 'dnd', 'phone'], hot: ['dnd'],
      stats: { rule: 'Promo window, DND', relay: 'refuses first', since: 'window: 2018' },
      flows: [
        { path: ['phone', 'dnd'], kind: 'ok', n: 1 },
        { path: ['relay', 'oap', 'dnd'], kind: 'fail', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'relay', text: '10:00–21:00 IST only', icon: 'clock' },
        { at: 'dnd', text: 'no register client', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Promotions only 10:00–21:00 by default' },
        { sign: '+', text: 'People block them through 1909' },
        { sign: '~', text: 'Relay refuses what it cannot check' },
      ],
      body: ['Promotional SMS is delivered only between 10:00 and 21:00 by default; guides that say 9:00 quote the 2010 rule. It must carry an opt-out. People block promotions through <b>1909</b>, fully or by category such as banking or real estate.',
        'Relay refuses a promotional template outside 10:00–21:00 IST and checks again at the bind. It has no DND register client, so by default every Indian promotional SMS is refused <code>dnd_check_unavailable</code>; set to trust the operator, it sends and lets the operator’s scrub drop it. It does not check the opt-out text.'],
      refs: ['internal/domain/compliance/india.go::PromotionalAllowedAt', 'internal/sending/dnd.go::Service.dndStatus', 'internal/sending/dnd.go::NoDNDRegister', 'internal/sending/dnd.go::OperatorScrubs'],
      sources: [TCCCPR18, AMDT25] },

    { title: 'Approved links and the telemarketer chain', short: 'Links, chain', tag: 'How it works',
      show: ['pe', 'relay', 'oap', 'phone', 'dlt', 'trai', 'tpl', 'dnd'],
      focus: ['relay', 'oap', 'dlt'], hot: ['oap'],
      stats: { rule: 'Links, chain', relay: 'checks, hashes', since: 'Oct, Dec 2024' },
      flows: [
        { path: ['relay', 'oap'], kind: 'msg', n: 1 },
        { path: ['dlt', 'oap'], kind: 'ok', n: 1, delay: 0.8 },
      ],
      pills: [
        { at: 'relay', text: 'shorteners refused', icon: 'link' },
        { at: 'oap', text: 'chain hash if set', icon: 'lock' },
      ],
      changed: [
        { sign: '+', text: 'Links must be on the sender’s whitelist' },
        { sign: '+', text: 'The PE-to-TM chain must match, or rejected' },
        { sign: '~', text: 'No PE or template id: DLT_IDS_MISSING' },
      ],
      body: ['Since 1 October 2024 a link, app download or messaging-app link must be on the sender’s DLT whitelist. Since 11 December 2024 operators reject a message whose PE-to-telemarketer chain is missing or differs from the one declared; some vendors say 1 December.',
        'Relay refuses an SMS linking outside the tenant’s approved list, and goes further than TRAI: it refuses eight public shorteners even if listed. When <code>DLT_TM_CHAIN</code> is set (empty by default), every Indian SMS carries the PE id, template id and a chain hash; one missing either id is refused <code>DLT_IDS_MISSING</code>.'],
      refs: ['internal/domain/compliance/approved_links.go::UnapprovedLink', 'internal/domain/compliance/india.go::india.ValidateCtaURL', 'internal/connector/smpp.go::DLTChainHash', 'internal/platform/config/config.go::DLTTelemarketerChain', 'internal/connector/smpp.go::SMPPRouter.Submit'],
      sources: [PR80, DIR1124, DIR1125] },

    { title: 'Variable tags: not checked yet', short: 'Variable tags', tag: 'Case',
      show: ['pe', 'relay', 'oap', 'phone', 'dlt', 'trai', 'tpl', 'dnd'],
      focus: ['tpl', 'relay', 'oap'], hot: ['tpl'],
      stats: { rule: 'Variable tags', relay: { v: 'not yet', tone: 'bad' }, since: '18 Nov 2025' },
      flows: [{ path: ['relay', 'oap'], kind: 'fail', n: 1 }],
      pills: [
        { at: 'tpl', text: '#numeric# #url# #cbn#', icon: 'tag' },
        { at: 'relay', text: '{{name}}: no type', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Every variable must be tagged with its type' },
        { sign: '-', text: 'Relay’s template slots carry no type' },
      ],
      body: ['A TRAI direction of 18 November 2025 makes every template variable carry a tag for what it holds: <code>#numeric#</code>, <code>#url#</code>, <code>#urlott#</code>, <code>#cbn#</code> for a call-back number, <code>#email#</code>, or <code>#alphanumeric#</code> up to 40 characters. After 60 days of logging only, mismatches are rejected.',
        'Today, Relay’s template slots are untyped <code>{{name}}</code>, and a link slot is recognised only by its name. Relay cannot check a tag before sending, so a value that breaks one is found out only when the operator rejects it, and then refunded.'],
      refs: ['internal/domain/compliance/variables.go::ParseVariables', 'internal/domain/messaging/template_binding.go::templatePattern'],
      sources: [DIR1125, PR133] },

    { title: 'The 2026 amendment, and who is penalised', short: 'Penalties', tag: 'Case',
      show: ['pe', 'relay', 'oap', 'phone', 'dlt', 'trai', 'tpl', 'dnd'],
      focus: ['trai', 'pe', 'oap'], hot: ['trai'],
      stats: { rule: 'Third Amendment', relay: 'refuses, no more', since: '18 Sep 2026' },
      flows: [{ path: ['trai', 'dlt', 'oap'], kind: 'fail', n: 1 }],
      pills: [
        { at: 'pe', text: 'misuse: off in 6 h', icon: 'ban', warn: true },
        { at: 'oap', text: 'fines: ≤₹50 lakh/month', icon: 'coin' },
      ],
      changed: [
        { sign: '+', text: 'Inquiries allow 7 days of messages' },
        { sign: '+', text: 'Misused headers suspended within 6 hours' },
        { sign: '~', text: 'Money penalties fall on operators' },
      ],
      body: ['The Third Amendment of 18 September 2026 lets a business message someone who enquired in writing, for 7 days. A misused header or template is suspended within 6 hours, and a telemarketer found responsible is cut off for a year and blacklisted. Only TRAI’s press note on it was read.',
        'Unregistered senders drawing complaints from 5 people in 10 days (3, if AI also flags them) are barred for 15 days, then cut off for a year. Money penalties fall on operators: ₹1,000 to ₹10 lakh a lapse, at most ₹50 lakh per service area a month. Operators may set their own deposits.'],
      sources: [PR119, AMDT25] },

    { title: 'What Relay checks, and what it leaves to the operator', short: 'Summary', tag: 'Insight',
      show: ['pe', 'relay', 'oap', 'phone', 'dlt', 'trai', 'tpl', 'dnd'],
      focus: ['pe', 'relay', 'oap', 'dlt', 'dnd'], hot: ['relay'],
      stats: { rule: 'all of them', relay: 'most, before money', since: '2018 → 2026' },
      flows: [{ path: ['pe', 'relay', 'oap', 'phone'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'relay', text: 'refused: free, at once', icon: 'check', tone: 'green' },
        { at: 'oap', text: 'dropped: known later', icon: 'clock' },
      ],
      changed: [
        { sign: '~', text: 'Checked first: registration, header, template' },
        { sign: '~', text: 'Checked first: window, DND, links, chain' },
        { sign: '-', text: 'Not yet: tags, suffix, limits, opt-out text' },
      ],
      body: ['Before any money moves, Relay checks an approved registration and sender, a six-character header, a registered template that matches the text, the promotional window, DND (by refusing), and approved links. It refuses an Indian SMS without a PE id and template id, and adds the chain hash when <code>DLT_TM_CHAIN</code> is set.',
        'It does not check yet: variable tags, the header suffix, the 3-variable and 30% limits, the opt-out text, or a real DND register.'],
      idea: 'A rule Relay checks first is a refusal the customer hears at once and does not pay for. A rule left to the operator is found out later, from a receipt.',
      refs: ['internal/domain/messaging/gate.go::Check'] },
  ],
});

/* ------------------------------------------------------------------ */
/* 4. SMS, RCS, WhatsApp and email                                    */
/*                                                                    */
/*   business [-0.5,8] → Relay [4,8] fans out on a trunk at gx 4:                       */
/*     SMS [8.5,12.5] → handset [13,8];  RCS [8.5,8] → handset                          */
/*     WhatsApp [8.5,3.5] ⇢ handset;     email [8.5,-1] ⇢ mailbox [13,-1]               */
/*   voice [-0.5,3.5] stands alone: switched off                                        */
/* ------------------------------------------------------------------ */
RELAY.lesson({
  id: 'channels-compared', chapter: 'basics', order: 4, title: 'SMS, RCS, WhatsApp and email', minutes: 10, level: 'Beginner',
  summary: 'The four channels side by side: reach, richness, price in India, rules, receipts and speed limits, and which of them Relay really sends today.',
  learn: [
    { text: 'What each channel is and who it reaches', at: 1 },
    { text: 'What each costs per message in India, and when that was true', at: 2 },
    { text: 'Each channel’s speed limits and receipts', at: 6 },
    { text: 'Which channels Relay sends for real, and which it only simulates', at: 8 },
  ],
  stats: [
    { id: 'reach', label: 'Reach', icon: 'users' },
    { id: 'cost', label: 'Cost / message', icon: 'coin' },
    { id: 'relay', label: 'In Relay', icon: 'check' },
  ],

  scene: {
    label: 'Four channels from one business to one person',
    nodes: [
      { id: 'biz', kind: 'crowd', at: [-0.5, 8], tone: 'mint', count: 6, size: [2.6, 1.8], label: 'Business', sub: 'one message' },
      { id: 'relay', kind: 'block', at: [4, 8], tone: 'blue', icon: 'send', label: 'Relay', sub: 'one send API' },
      { id: 'voice', kind: 'block', at: [-0.5, 3.5], tone: 'slate', icon: 'phone', label: 'Voice', sub: 'switched off', size: 1.4, height: 0.7 },
      { id: 'sms', kind: 'tower', at: [8.5, 12.5], tone: 'orange', icon: 'antenna', label: 'SMS', sub: 'operator SMSC' },
      { id: 'rcs', kind: 'tower', at: [8.5, 8], tone: 'orange', icon: 'antenna', label: 'RCS', sub: 'carrier, Google' },
      { id: 'wa', kind: 'block', at: [8.5, 3.5], tone: 'slate', icon: 'message', label: 'WhatsApp', sub: 'simulated', size: 1.8, height: 0.9 },
      { id: 'email', kind: 'block', at: [8.5, -1], tone: 'slate', icon: 'mail', label: 'Email', sub: 'simulated', size: 1.8, height: 0.9 },
      { id: 'phone', kind: 'phone', at: [13, 8], tone: 'mint', label: 'Handset', sub: 'one person' },
      { id: 'mailbox', kind: 'block', at: [13, -1], tone: 'mint', icon: 'inbox', label: 'Mailbox', sub: 'an inbox', size: 1.4, height: 0.7 },
    ],
    wires: [
      { id: 'w-biz-relay', from: 'biz', to: 'relay', via: [] },
      { id: 'w-relay-sms', from: 'relay', to: 'sms', via: [[4, 12.5]] },
      { id: 'w-relay-rcs', from: 'relay', to: 'rcs', via: [] },
      { id: 'w-relay-wa', from: 'relay', to: 'wa', via: [[4, 3.5]], dash: true },
      { id: 'w-relay-email', from: 'relay', to: 'email', via: [[4, -1]], dash: true },
      { id: 'w-sms-phone', from: 'sms', to: 'phone', via: [[13, 12.5]] },
      { id: 'w-rcs-phone', from: 'rcs', to: 'phone', via: [] },
      { id: 'w-wa-phone', from: 'wa', to: 'phone', via: [[13, 3.5]], dash: true },
      { id: 'w-email-mailbox', from: 'email', to: 'mailbox', via: [], dash: true },
    ],
    lanes: [],
  },

  steps: [
    { title: 'Four ways to reach a person', short: 'The choice', tag: 'Problem',
      show: ['biz', 'relay', 'voice', 'sms', 'rcs', 'wa', 'email', 'phone', 'mailbox'],
      focus: ['biz', 'relay', 'sms', 'rcs', 'wa', 'email'],
      stats: { reach: '?', cost: '?', relay: '?' },
      flows: [
        { path: ['biz', 'relay', 'sms', 'phone'], kind: 'msg', n: 1 },
        { path: ['relay', 'rcs', 'phone'], kind: 'msg', n: 1, delay: 0.4 },
        { path: ['relay', 'wa', 'phone'], kind: 'msg', n: 1, delay: 0.8 },
        { path: ['relay', 'email', 'mailbox'], kind: 'msg', n: 1, delay: 1.2 },
      ],
      pills: [
        { at: 'relay', text: 'live, sandbox or off', icon: 'settings' },
        { at: 'voice', text: 'off', icon: 'x', small: true },
      ],
      changed: [
        { sign: '+', text: 'Four channels: SMS, RCS, WhatsApp, email' },
        { sign: '+', text: 'Each differs in reach, richness, cost, rules' },
        { sign: '~', text: 'Relay sets each live, sandbox or off' },
      ],
      body: ['A business can reach a person by SMS, RCS, WhatsApp or email. They differ in who they reach, what a message can hold, what it costs, which rules apply, and what proof of delivery comes back.',
        'Relay knows five channels, those four and voice, and decides per deployment whether each is live, simulated or switched off. This lesson compares them with dated evidence, then says plainly which ones Relay really sends.'],
      refs: ['internal/api/channels.go::channelOrder', 'internal/api/channels.go::Server.channelMode'] },

    { title: 'SMS: every phone, plain text', short: 'SMS', tag: 'How it works',
      show: ['biz', 'relay', 'sms', 'phone'],
      focus: ['relay', 'sms', 'phone'], hot: ['sms'],
      stats: { reach: 'every phone', cost: '₹0.16–0.25', relay: { v: 'real', tone: 'good' } },
      flows: [{ path: ['biz', 'relay', 'sms', 'phone'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'sms', text: 'DLT on every message', icon: 'shield' },
        { at: 'phone', text: 'no app needed', icon: 'phone' },
      ],
      changed: [
        { sign: '+', text: 'Reaches every mobile phone, plain text only' },
        { sign: '+', text: 'Priced per segment; DLT applies' },
        { sign: '~', text: 'Relay: live once an operator bind exists' },
      ],
      body: ['SMS reaches every mobile phone with no app: India had 1,312.25 million wireless subscribers in August 2026. It carries plain text, 160 GSM-7 characters a segment, and the header is its only branding.',
        'One Indian provider lists ₹0.25 down to ₹0.16 a message plus 18% GST (December 2026). Every commercial SMS passes DLT, and receipts come from the operator’s SMSC.',
        'In Relay, SMS is real: live once an operator bind is configured, sandbox until then. Production had no SMPP bind configured on 21 Dec 2026, so no SMS goes to an operator yet.'],
      refs: ['internal/api/channels.go::Server.channelMode', 'internal/connector/smpp.go::SMPPRouter.Configured'],
      sources: [PR125, MSG91] },

    { title: 'RCS: rich, where it reaches', short: 'RCS', tag: 'How it works',
      show: ['biz', 'relay', 'sms', 'rcs', 'phone'],
      focus: ['relay', 'rcs', 'phone'], hot: ['rcs'],
      stats: { reach: '550 M (vendor)', cost: '₹0.11–0.30 (Jio)' },
      flows: [{ path: ['biz', 'relay', 'rcs', 'phone'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'rcs', text: 'brand, cards, buttons', icon: 'sparkle' },
        { at: 'phone', text: 'no RCS? a 404', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Rich messages in the phone’s own app' },
        { sign: '+', text: 'Needs an RCS phone and a launched agent' },
        { sign: '~', text: 'Jio’s rates rose on 1 Sep 2026' },
      ],
      body: ['<span class="term">RCS</span>, Rich Communication Services, is SMS’s successor inside the phone’s own messaging app: a verified brand name and logo, images, cards and buttons. It needs an RCS-capable phone and an <span class="term">agent</span> launched on that carrier; otherwise Google’s API answers 404. One vendor report counts 550 million RCS users in India (May 2026).',
        'Jio’s rates from 1 September 2026, as reported: marketing ₹0.27–0.30, transactional ₹0.25, OTP ₹0.11–0.16. Other carriers’ rates were not found from a reliable source.'],
      refs: ['internal/connector/rcs_router.go::RCSRouter', 'internal/connector/rcs_google.go::GoogleRBM.Capability'],
      sources: [INFOBIP, JIORCS, GSEND] },

    { title: 'RCS: limits, receipts, and Relay', short: 'RCS limits', tag: 'How it works',
      show: ['biz', 'relay', 'sms', 'rcs', 'phone'],
      focus: ['rcs', 'phone', 'relay'], hot: ['rcs'],
      stats: { relay: { v: 'real', tone: 'good' } },
      flows: [
        { path: ['relay', 'rcs', 'phone'], kind: 'msg', n: 1 },
        { path: ['phone', 'rcs', 'relay'], kind: 'dlr', n: 1, delay: 1.2 },
      ],
      pills: [
        { at: 'rcs', text: '7 AM–10 PM, India', icon: 'clock' },
        { at: 'relay', text: '5 vendor adapters', icon: 'plug' },
      ],
      changed: [
        { sign: '+', text: 'Google caps promotional agents per user' },
        { sign: '+', text: 'Receipts arrive as webhook events' },
        { sign: '~', text: 'Relay: Airtel, Vi, Jio, Google, Trustsignal' },
      ],
      body: ['In India, Google lets a new promotional agent send 2 opening messages per user per 28 days and reach 1 million users; a high-reputation agent gets 8 and 300 million. Business-initiated messages go only 7 AM to 10 PM. Google publishes no per-second rate.',
        'Receipts arrive as webhook events (delivered, read, failed) once the carrier has registered our webhook address; an offline phone is retried for up to 30 days. Whether DLT covers RCS is unresolved: no TRAI text found says so, but Indian vendors such as mtalkz and MSG91 say it does.',
        'In Relay, RCS is real: adapters for Airtel, Vi, Jio, Google and Trustsignal, receipts at <code>/v1/carrier-webhooks/rcs/{vendor}/{token}</code>. On 21 Dec 2026 production had one live account, Airtel IQ, and none for the other four.'],
      refs: ['internal/connector/rcs_airtel.go::AirtelRCS', 'internal/connector/rcs_vi.go::ViRCS', 'internal/connector/rcs_jio.go::JioRCS', 'internal/connector/rcs_trustsignal.go::TrustsignalRCS', 'internal/api/carrier_webhooks.go::Server.receiveRCSWebhook'],
      sources: [GUSE, GSEND, GBP, MTALKZ, MSG91RCS] },

    { title: 'WhatsApp: templates, tiers, and a fake today', short: 'WhatsApp', tag: 'How it works',
      show: ['biz', 'relay', 'sms', 'rcs', 'wa', 'phone'],
      focus: ['relay', 'wa', 'phone'], hot: ['wa'],
      stats: { reach: 'WhatsApp users', cost: '₹0.115–0.86', relay: { v: 'simulated', tone: 'bad' } },
      flows: [{ path: ['relay', 'wa', 'phone'], kind: 'msg', n: 1 }],
      pills: [
        { at: 'wa', text: 'Meta calls go to a fake', icon: 'alert', warn: true },
        { at: 'phone', text: 'sent, delivered, read', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'Outside 24 h: approved templates only' },
        { sign: '+', text: 'Billed per delivered template, by category' },
        { sign: '-', text: 'Relay sends no real WhatsApp' },
      ],
      body: ['WhatsApp’s Business Platform sends through Meta’s Cloud API. More than 24 hours after the user’s last message, only approved templates may go. Since 1 July 2025 Meta bills each delivered template by category; India rates are reported near ₹0.86 for marketing and ₹0.115 for utility or authentication, before GST, and one source gives higher figures.',
        'A new business may start conversations with 250 people in 24 hours, rising through 2,000, 10,000 and 100,000 to unlimited. Statuses come back as sent, delivered, read or failed.',
        'Today, Relay does not send WhatsApp: every Meta call goes to a fake, and no API key can send it.'],
      refs: ['internal/connector/whatsapp.go::FakeWhatsApp', 'internal/api/key_scopes.go::apiScopeCatalogue'],
      sources: [METAPRICE, WARATES, METALIM] },

    { title: 'Email, and voice', short: 'Email, voice', tag: 'How it works',
      show: ['biz', 'relay', 'voice', 'sms', 'rcs', 'wa', 'email', 'phone', 'mailbox'],
      focus: ['relay', 'email', 'mailbox', 'voice'], hot: ['email'],
      stats: { reach: 'any inbox', cost: 'not priced here', relay: { v: 'simulated', tone: 'bad' } },
      flows: [{ path: ['relay', 'email', 'mailbox'], kind: 'msg', n: 1 }],
      pills: [
        { at: 'email', text: 'fake SES, real Resend', icon: 'mail' },
        { at: 'voice', text: 'disabled', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Email proves its domain: DKIM, SPF, DMARC' },
        { sign: '-', text: 'Relay sends no real customer email' },
        { sign: '-', text: 'Voice is switched off' },
      ],
      body: ['Email reaches an inbox and can hold anything. Senders prove the domain is theirs with DKIM, SPF and DMARC records and must handle bounces and complaints. The research behind this course found no cited India price for it, so none is given here.',
        'Today, Relay does not send customer email: its provider is a fake that replays Amazon SES, bounces and complaints included. Relay’s own account mail, such as verification and password reset, is real and goes through Resend. Voice is switched off.'],
      refs: ['internal/connector/email.go::FakeEmail', 'internal/mailer/mailer.go::Mailer.Send', 'internal/api/channels.go::Server.channelMode'] },

    { title: 'How fast each one goes', short: 'Speed', tag: 'Numbers',
      show: ['biz', 'relay', 'voice', 'sms', 'rcs', 'wa', 'email', 'phone', 'mailbox'],
      focus: ['relay', 'sms', 'rcs', 'wa'], hot: ['sms'],
      stats: { reach: '–', cost: '–', relay: '25,000/s per tenant' },
      flows: [
        { path: ['relay', 'sms', 'phone'], kind: 'msg', n: 3 },
        { path: ['relay', 'wa', 'phone'], kind: 'msg', n: 2, delay: 0.5 },
      ],
      pills: [
        { at: 'sms', text: 'per bind, by contract', icon: 'gauge' },
        { at: 'wa', text: '80 → 1,000 msg/s', icon: 'gauge' },
        { at: 'rcs', text: 'no published rate', icon: 'eye', small: true },
      ],
      changed: [
        { sign: '+', text: 'SMS: set per bind in each operator contract' },
        { sign: '+', text: 'WhatsApp: 80 a second per number, up to 1,000' },
        { sign: '~', text: 'Relay’s API allows 25,000 a second per tenant' },
      ],
      body: ['SMS speed is set per bind in each operator contract, and Indian operators publish none. Abroad, Twilio’s SMPP default is 20 segments a second per bind and Sinch’s 10. A bind also waits on answers: with 10 outstanding and 50 ms each, that is at most 200 a second (our arithmetic).',
        'Google publishes no RCS rate. A WhatsApp number sends 80 messages a second by default, up to 1,000. Relay’s own API allows a tenant 25,000 sends a second by default; the operator’s grant is the real ceiling.'],
      refs: ['internal/platform/config/config.go::SendRatePerSecond', 'internal/connector/smpp.go::SMPPConfig'],
      sources: [TWILIOSMPP, SINCHSMPP, SPEC, METATPUT, GBP] },

    { title: 'When RCS cannot reach: fall back to SMS', short: 'Fallback', tag: 'Case',
      show: ['biz', 'relay', 'sms', 'rcs', 'phone'],
      focus: ['relay', 'rcs', 'sms', 'phone'], hot: ['rcs'],
      stats: { relay: 'RCS, then SMS' },
      flows: [
        { path: ['relay', 'rcs'], kind: 'fail', n: 1, once: true },
        { path: ['relay', 'sms', 'phone'], kind: 'msg', n: 1, once: true, delay: 1, label: 'fallback' },
      ],
      pills: [
        { at: 'rcs', text: 'no RCS: fallback leg', icon: 'route' },
        { at: 'sms', text: 'same checks, same hold', icon: 'shield' },
      ],
      changed: [
        { sign: '+', text: 'Asked first: can this phone take RCS?' },
        { sign: '+', text: 'Reported undelivered: send the fallback' },
        { sign: '-', text: 'Never on silence: no double sends' },
      ],
      body: ['An RCS campaign meets phones that cannot take RCS. Relay asks the carrier first: a phone it says has no RCS, or cannot show the content, goes on the campaign’s fallback leg, usually SMS, through the same checks and the same wallet hold.',
        'If an RCS message is later reported undelivered, Relay sends the fallback then. It never falls back on silence or expiry: acting on silence is how a delivered message is sent twice. Google advises revoking an RCS message before falling back, and does not bill one that was not delivered.'],
      refs: ['internal/sending/legs.go::chooseLeg', 'internal/sending/fallback_after_failure.go::Service.fallbackAfterFailure'],
      sources: [GSEND] },

    { title: 'Which channel, and what Relay really sends', short: 'Summary', tag: 'Insight',
      show: ['biz', 'relay', 'voice', 'sms', 'rcs', 'wa', 'email', 'phone', 'mailbox'],
      focus: ['relay', 'sms', 'rcs', 'wa', 'email'], hot: ['relay'],
      stats: { reach: 'SMS widest', cost: 'SMS, RCS lowest', relay: 'SMS, RCS real' },
      flows: [
        { path: ['biz', 'relay', 'sms', 'phone'], kind: 'msg', n: 1 },
        { path: ['relay', 'rcs', 'phone'], kind: 'msg', n: 1, delay: 0.5 },
      ],
      pills: [
        { at: 'rcs', text: 'real code paths', icon: 'check', tone: 'green' },
        { at: 'wa', text: 'simulated', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '~', text: 'SMS and RCS: real, live once configured' },
        { sign: '~', text: 'WhatsApp and email: simulated end to end' },
        { sign: '-', text: 'Voice: off' },
      ],
      body: ['SMS for reach and one-time codes; RCS for rich messages where phones support it, with SMS behind it; WhatsApp for conversations with people who use it; email for long content and records.',
        'Relay today: SMS and RCS are real code paths that go live with operator binds or vendor credentials; WhatsApp and email are simulated end to end; voice is off.'],
      idea: 'A channel is only live when its provider is. Relay marks the rest “sandbox”, and anyone selling it should say the same.',
      refs: ['internal/api/channels.go::Server.channelMode'] },
  ],
});
}
