/* SMSBE architecture: shared setup. Chapters in course order, and the lesson register
 * every lessons/<chapter>.js file calls. */
window.RELAY = {
  name: 'SMSBE architecture',
  repo: 'https://github.com/saeedafri/SMS-BE/blob/main/',
  chapters: [
    { id: 'start', title: 'Start here', tone: 'sand', blurb: 'What Relay is, what runs where, and how one request moves.' },
    { id: 'send', title: 'Sending a message', tone: 'green', blurb: 'From POST /v1/messages to “accepted”, and the money held on the way.' },
    { id: 'carrier', title: 'Carriers and receipts', tone: 'violet', blurb: 'SMPP binds, RCS, delivery receipts, settlement and expiry.' },
    { id: 'scale', title: 'Bulk and scale', tone: 'orange', blurb: 'Campaigns, journeys, crash safety and the measured numbers.' },
    { id: 'data', title: 'Where data lives', tone: 'blue', blurb: 'Postgres, ClickHouse, Redis and disk, and why each one.' },
    { id: 'trust', title: 'Trust and compliance', tone: 'rose', blurb: 'Accounts, keys, secrets, DLT, DND, webhooks and live updates.' },
    { id: 'ops', title: 'Running Relay', tone: 'mint', blurb: 'Operators, deploys, logs and health.' },
  ],
  lessons: [],
  lesson(l) { this.lessons.push(l); },
};
