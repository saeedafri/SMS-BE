/* SMSBE architecture: shared setup. Chapters in course order, and the lesson register
 * every lessons/<chapter>.js file calls. */
window.RELAY = {
  name: 'SMSBE architecture',
  repo: 'https://github.com/saeedafri/SMS-BE/blob/main/',
  chapters: [
    { id: 'basics', title: 'The basics', tone: 'mint', blurb: 'Business messaging from zero: how a message reaches a phone, and India’s rules in plain words.' },
    { id: 'business', title: 'The business', tone: 'orange', blurb: 'The market, who we sell to, how we go to market, pricing, and how we compare.' },
    { id: 'start', title: 'Start here', tone: 'sand', blurb: 'What Relay is, the technology, and how one request moves.' },
    { id: 'onboarding', title: 'Onboarding a customer', tone: 'violet', blurb: 'What we ask every customer, why the law needs it, and the road to a first message.' },
    { id: 'send', title: 'Sending a message', tone: 'green', blurb: 'From POST /v1/messages to “accepted”, and the money held on the way.' },
    { id: 'carrier', title: 'Carriers and receipts', tone: 'violet', blurb: 'SMPP binds, RCS, delivery receipts, settlement and expiry.' },
    { id: 'scale', title: 'Volume and scale', tone: 'orange', blurb: 'How customers send in bulk, the throughput we provide, campaigns, journeys and crash safety.' },
    { id: 'launch', title: 'The 1 January launch', tone: 'green', blurb: '10 crore Airtel RCS messages: every step on Airtel’s side and ours, and which parts of the stack the launch needs.' },
    { id: 'data', title: 'Where data lives', tone: 'blue', blurb: 'Postgres, ClickHouse, Redis and disk, and why each one.' },
    { id: 'trust', title: 'Trust and compliance', tone: 'rose', blurb: 'Accounts, keys, secrets, DLT, DND, webhooks and live updates.' },
    { id: 'ops', title: 'Running Relay', tone: 'mint', blurb: 'What the team does every day, operators, deploys, logs and health.' },
  ],
  lessons: [],
  lesson(l) { this.lessons.push(l); },
};
