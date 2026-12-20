/* Chapter "Onboarding a customer".

   Lessons here: what-we-ask (order 1), rcs-whatsapp-onboarding (order 3), keeping-senders-honest
   (order 4). Order 2 is the existing 'first-message' lesson, moved into this chapter.

   Facts about Relay are cited as refs (checked by explainer_test.go). Facts about the world are
   cited as sources: TRAI, Google, Meta, carriers and vendors, from the onboarding research of
   2026-12-20. Where that research marks a fact low-confidence, the text says so. */

/* ---------------------------------------------------------------------------------------------
   what-we-ask. Floor layout (screen x grows with gx - gy, screen y with gx + gy):

     back     DLT portal tower [0,0.5]            operators crowd [8,0.5] (the approval queue)
     row 1    DLT entity [0,4.5] → TM chain [4,4.5] → Header [8,4.5] → Template [12,4.5]
     row 2    Sign up [0,8.5]      lane "pending until approved"      Links [12,8.5]
     front    Customer [0,12.5] ← Keys, team [4,12.5] ← RCS brand [8,12.5] ← Consent [12,12.5]

   The customer walks the snake of forms; every violet form waits for the operators at the back,
   and the DLT entity is the one the carrier-run DLT portal issues first. */
RELAY.lesson({
  id: 'what-we-ask', chapter: 'onboarding', order: 1, title: 'What we ask every customer, and why', minutes: 10, level: 'Beginner',
  summary: 'Every detail Relay asks a new customer for, in the order it asks: why the law or a carrier needs it, who uses it, and where our code stores and checks it.',
  learn: [
    { text: 'What DLT is, and why India wants a register of senders', at: 0 },
    { text: 'What the principal entity and the telemarketer chain are', at: 2 },
    { text: 'Why headers, templates and links are registered before any send', at: 4 },
    { text: 'Where consent, keys and roles fit', at: 6 },
    { text: 'What the law and competitors collect that Relay does not yet', at: 8 },
  ],
  stats: [
    { id: 'stage', label: 'Record', icon: 'list' },
    { id: 'who', label: 'Checked by', icon: 'user' },
    { id: 'where', label: 'Stored in', icon: 'database' },
  ],

  scene: {
    label: 'What a customer files, and who approves it',
    nodes: [
      { id: 'dlt', kind: 'tower', at: [0, 0.5], tone: 'orange', label: 'DLT portal', sub: 'carrier-run' },
      { id: 'ops', kind: 'crowd', at: [8, 0.5], tone: 'slate', count: 6, size: [8, 1.6], label: 'Operators', sub: 'approval queue' },
      { id: 'pe', kind: 'block', at: [0, 4.5], tone: 'violet', icon: 'building', label: 'DLT entity', sub: 'PE, PAN', size: 1.8, height: 0.9 },
      { id: 'tm', kind: 'block', at: [4, 4.5], tone: 'violet', icon: 'link', label: 'TM chain', sub: 'self-attested', size: 1.8, height: 0.9 },
      { id: 'header', kind: 'block', at: [8, 4.5], tone: 'violet', icon: 'tag', label: 'Header', sub: 'six characters', size: 1.8, height: 0.9 },
      { id: 'tmpl', kind: 'block', at: [12, 4.5], tone: 'violet', icon: 'list', label: 'Template', sub: 'DLT category', size: 1.8, height: 0.9 },
      { id: 'acct', kind: 'block', at: [0, 8.5], tone: 'sand', icon: 'user', label: 'Sign up', sub: 'tenant + owner', size: 1.8, height: 0.9 },
      { id: 'links', kind: 'block', at: [12, 8.5], tone: 'violet', icon: 'globe', label: 'Links', sub: 'CTA whitelist', size: 1.8, height: 0.9 },
      { id: 'customer', kind: 'crowd', at: [0, 12.5], tone: 'mint', count: 4, size: [2, 2], label: 'Customer', sub: 'a business' },
      { id: 'keys', kind: 'block', at: [4, 12.5], tone: 'green', icon: 'key', label: 'Keys, team', sub: 'scopes, roles', size: 1.8, height: 0.9 },
      { id: 'rcs', kind: 'block', at: [8, 12.5], tone: 'blue', icon: 'message', label: 'RCS brand', sub: 'agent', size: 1.8, height: 0.9 },
      { id: 'consent', kind: 'block', at: [12, 12.5], tone: 'mint', icon: 'check', label: 'Consent', sub: 'per contact', size: 1.8, height: 0.9 },
    ],
    wires: [
      { id: 'w-cust-acct', from: 'customer', to: 'acct', via: [] },
      { id: 'w-acct-pe', from: 'acct', to: 'pe', via: [] },
      { id: 'w-pe-tm', from: 'pe', to: 'tm', via: [] },
      { id: 'w-tm-header', from: 'tm', to: 'header', via: [] },
      { id: 'w-header-tmpl', from: 'header', to: 'tmpl', via: [] },
      { id: 'w-tmpl-links', from: 'tmpl', to: 'links', via: [] },
      { id: 'w-links-consent', from: 'links', to: 'consent', via: [] },
      { id: 'w-consent-rcs', from: 'consent', to: 'rcs', via: [] },
      { id: 'w-rcs-keys', from: 'rcs', to: 'keys', via: [] },
      { id: 'w-keys-cust', from: 'keys', to: 'customer', via: [] },
      { id: 'w-dlt-pe', from: 'dlt', to: 'pe', via: [] },
      { id: 'w-ops-tm', from: 'ops', to: 'tm', via: [[4, 0.5]], dash: true },
      { id: 'w-ops-header', from: 'ops', to: 'header', via: [], dash: true },
      { id: 'w-ops-tmpl', from: 'ops', to: 'tmpl', via: [[12, 0.5]], dash: true },
      { id: 'w-ops-pe', from: 'ops', to: 'pe', via: [[2, 0.5], [2, 4.5]], dash: true },
    ],
    lanes: [
      { id: 'queue', from: [2.4, 8.5], to: [9.6, 8.5], label: 'pending until approved' },
    ],
  },

  steps: [
    { title: 'Why a business is asked so much', short: 'The problem', tag: 'Problem',
      show: ['dlt', 'ops', 'pe', 'tm', 'header', 'tmpl', 'acct', 'links', 'customer', 'keys', 'rcs', 'consent', 'queue'],
      focus: ['customer', 'dlt', 'ops'],
      stats: { stage: 'Nothing yet', who: '–', where: '–' },
      flows: [
        { path: ['customer', 'acct', 'pe', 'tm', 'header', 'tmpl', 'links'], kind: 'msg', n: 1 },
        { path: ['links', 'consent', 'rcs', 'keys'], kind: 'msg', n: 1, delay: 2.2 },
      ],
      pills: [
        { at: 'dlt', text: 'TRAI’s register', icon: 'shield' },
        { at: 'ops', text: 'Relay staff approve', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'A business wants to text people in India' },
        { sign: '+', text: 'Nine records, filed in a fixed order' },
        { sign: '~', text: 'DLT records, senders, templates: approved' },
      ],
      body: ['A business wants to text its customers in India. The law first wants to know who is sending, under which name, what it will say and whether the person agreed. Relay asks for each answer once, in a fixed order, and Relay staff (<span class="term">operators</span>) approve each DLT record, sender, template and RCS agent.',
        'The questions come from India’s telecom regulator, TRAI. Its <span class="term">DLT</span> (Distributed Ledger Technology) register, run by each carrier, records every business sender, header and template. TRAI lists what every sender must complete: entity registration, header, template, then passing those ids with every message.',
        'Relay mirrors what DLT holds, so it can refuse a bad send early and say why, rather than let a carrier drop it silently.'],
      idea: 'The customer registers on the carrier’s DLT portal; Relay keeps a copy of the ids and checks every send against it.',
      refs: ['internal/domain/compliance/india.go::india.RegistrationObjects'],
      sources: [{ title: 'TRAI, Advice to senders and telemarketers', url: 'https://trai.gov.in/advice-to-senders', date: '17 Dec 2026' }] },

    { title: 'Sign up: who is the account', short: 'Sign up', tag: 'How it works',
      show: ['customer', 'acct'],
      focus: ['customer', 'acct'], hot: ['acct'],
      stats: { stage: 'Account', who: 'Relay itself', where: 'Postgres tenant' },
      flows: [{ path: ['customer', 'acct'], kind: 'msg', n: 1, once: true }],
      pills: [
        { at: 'acct', text: 'password: argon2id', icon: 'lock' },
        { at: 'customer', text: 'India or US only', icon: 'globe' },
      ],
      changed: [
        { sign: '+', text: 'Name, work email, password, company, country' },
        { sign: '+', text: 'One tenant and its owner, in one call' },
        { sign: '~', text: 'Email confirmation gates nothing today' },
      ],
      body: ['<code>Signup</code> asks for a full name, a work email, a password of at least 8 characters, a company name and a country. A country Relay does not operate in is refused, because that tenant could never get a sender approved. When an invite code is configured, a stranger without it is refused too.',
        'Why: the <span class="term">tenant</span> is the fence around everything that follows. Who uses it: Relay itself. Where: one call creates the tenant and its owner in Postgres; the password is kept only as an argon2id hash. Confirming the email is a checklist item and unlocks nothing.'],
      refs: ['internal/api/auth.go::Server.Signup', 'internal/api/auth.go::minPasswordLen=8', 'internal/store/auth.go::CreateTenantWithOwner', 'internal/domain/auth/credentials.go::HashPassword'] },

    { title: 'The principal entity: who the law holds responsible', short: 'DLT entity', tag: 'How it works',
      show: ['customer', 'acct', 'pe', 'dlt', 'ops', 'queue'],
      focus: ['pe', 'dlt', 'ops'], hot: ['pe'],
      stats: { stage: 'Principal entity', who: 'Carrier DLT, Relay staff', where: 'Postgres registrations' },
      flows: [
        { path: ['dlt', 'pe'], kind: 'ok', n: 1, once: true, label: 'PE id' },
        { path: ['customer', 'acct', 'pe'], kind: 'msg', n: 1, once: true, delay: 0.8 },
        { path: ['ops', 'pe'], kind: 'ok', n: 1, once: true, delay: 2 },
      ],
      pills: [
        { at: 'dlt', text: 'fees vary by carrier', icon: 'coin' },
        { at: 'pe', text: 'name must match PAN', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Legal name, PAN, entity type, contact email' },
        { sign: '+', text: 'PE id issued by the carrier’s DLT portal' },
        { sign: '~', text: 'Filed pending; Relay staff approve it' },
      ],
      body: ['The <span class="term">principal entity</span> (PE) is the business the law holds responsible for a message. The customer registers it on a carrier’s DLT portal first, with its PAN (tax number). Fees vary by carrier; an old Airtel checklist lists ₹5,900. The portal issues a PE id that must travel with every SMS.',
        'Relay then asks for the registered legal name, the PAN, the entity type (private or public limited, LLP, proprietorship) and a compliance contact email. The remediation text tells the customer the name must match the PAN exactly. The PE id is optional when filing (only the dashboard checks it is 19 digits).',
        'Where: a registration row in Postgres, pending until Relay staff approve it. The PE id goes to the carrier in SMPP field <code>0x1400</code>, but no Indian SMS reaches a carrier until both the PE id and the template id are filled in; until then it is refused <code>DLT_IDS_MISSING</code>.'],
      refs: ['internal/domain/compliance/india.go::india.RegistrationObjects', 'internal/api/registrations.go::Server.CreateRegistration', 'internal/api/registrations.go::liftRegistrationID', 'internal/api/operator.go::Server.ApproveRegistrationItem', 'internal/connector/smpp.go::TagDLTEntityID=0x1400', 'internal/sending/service.go::Service.dltIDs', 'internal/connector/smpp.go::SMPPRouter.Submit'],
      sources: [
        { title: 'Airtel, Document check list for commercial communication', url: 'https://www.airtel.in/business/commercial-communication/assets/documents/Document%20Checklist.pdf', date: 'undated' },
        { title: 'TRAI, Advice to senders and telemarketers', url: 'https://trai.gov.in/advice-to-senders', date: '17 Dec 2026' },
      ] },

    { title: 'The telemarketer chain: who carries it', short: 'TM chain', tag: 'How it works',
      show: ['customer', 'acct', 'pe', 'tm', 'dlt', 'ops', 'queue'],
      focus: ['pe', 'tm', 'ops'], hot: ['tm'],
      stats: { stage: 'TM chain', who: 'Customer attests', where: 'Postgres registrations' },
      flows: [
        { path: ['pe', 'tm'], kind: 'msg', n: 1, once: true },
        { path: ['ops', 'tm'], kind: 'ok', n: 1, once: true, delay: 1.2 },
      ],
      pills: [
        { at: 'tm', text: 'no fields: attested', icon: 'check' },
        { at: 'pe', text: 'chain hash: 0x1402', icon: 'link' },
      ],
      changed: [
        { sign: '+', text: 'Customer attaches Relay’s TM id on DLT' },
        { sign: '~', text: 'Relay cannot see the portal: self-attested' },
        { sign: '+', text: 'Chain hash sent once DLT_TM_CHAIN is set' },
      ],
      body: ['A business cannot hand SMS to a carrier itself. A registered <span class="term">telemarketer</span> (TM) does that, and Relay is the TM. The customer adds Relay’s TM id to their PE on the DLT portal. TRAI ordered carriers to reject, from 11 Dec 2024, any message whose PE-to-TM chain was not declared (some vendors say 1 Dec).',
        'Relay cannot see the portal, so the TM mapping has no fields: submitting it is the confirmation, and Relay staff approve it. Relay sends the chain as a hash in SMPP field <code>0x1402</code>, built from <code>DLT_TM_CHAIN</code>, which is empty by default. Until both entity records are approved, a send is refused as <code>entity_not_registered</code>.'],
      refs: ['internal/domain/compliance/india.go::india.RegistrationObjects', 'internal/platform/config/config.go::DLTTelemarketerChain', 'internal/connector/smpp.go::TagDLTChainHash=0x1402', 'internal/domain/messaging/gate.go::ErrEntityNotRegistered'],
      sources: [
        { title: 'TRAI Direction on PE-TM chain binding', url: 'https://trai.gov.in/sites/default/files/2024-12/Direction_30112024.pdf', date: '30 Nov 2024' },
        { title: 'MSG91, PE-TM chain binding on DLT', url: 'https://msg91.com/en/help/dlt-registration-in-india/pe-tm-chain-binding-on-dlt', date: 'undated' },
      ] },

    { title: 'The header: the name on the phone', short: 'Header', tag: 'How it works',
      show: ['customer', 'acct', 'pe', 'tm', 'header', 'dlt', 'ops', 'queue'],
      focus: ['header', 'ops'], hot: ['header'],
      stats: { stage: 'Header', who: 'Relay staff, carrier', where: 'Postgres sender_ids' },
      flows: [
        { path: ['tm', 'header'], kind: 'msg', n: 1, once: true },
        { path: ['ops', 'header'], kind: 'ok', n: 1, once: true, delay: 1.2 },
      ],
      pills: [
        { at: 'header', text: 'e.g. SHOPIN', icon: 'tag' },
        { at: 'ops', text: 'approves the sender', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'Six letters or digits, registered on DLT' },
        { sign: '~', text: 'Category lives on the template, not here' },
        { sign: '~', text: 'Carriers add -P, -S, -T or -G on the phone' },
      ],
      body: ['The <span class="term">header</span> (sender ID) is the name a phone shows as the sender. TRAI allows up to 11 characters as displayed; vendor guides say the part a business registers is six. Relay checks exactly six letters or digits when the customer files a sender, which waits for Relay staff to approve it.',
        'On DLT each header has a category, and TRAI’s February 2025 amendment has carriers add <code>-P</code>, <code>-S</code>, <code>-T</code> or <code>-G</code> to the header shown. In Relay a sender carries no category: it lives on each template, as its DLT category. A sender not approved is refused as <code>sender_not_approved</code>.'],
      refs: ['internal/domain/compliance/india.go::india.ValidateHeader', 'internal/api/senders.go::Server.CreateSenderId', 'internal/api/operator.go::Server.ApproveSenderItem', 'internal/domain/messaging/gate.go::ErrSenderNotApproved'],
      sources: [
        { title: 'TRAI, Advice to senders and telemarketers', url: 'https://trai.gov.in/advice-to-senders', date: '17 Dec 2026' },
        { title: 'TRAI Press Release 11/2025, amendments to TCCCPR 2018', url: 'https://cms.trai.gov.in/sites/default/files/2025-02/PR_No.11of2025.pdf', date: '12 Feb 2025' },
        { title: 'Infobip, DLT registration', url: 'https://www.infobip.com/docs/essentials/asia-registration/dlt-registration', date: 'undated' },
      ] },

    { title: 'Templates and links: what it will say', short: 'Template, links', tag: 'How it works',
      show: ['customer', 'acct', 'pe', 'tm', 'header', 'tmpl', 'links', 'dlt', 'ops', 'queue'],
      focus: ['header', 'tmpl', 'links', 'ops'], hot: ['tmpl'],
      stats: { stage: 'Template and links', who: 'Relay staff, gate, carrier', where: 'Postgres templates' },
      flows: [
        { path: ['header', 'tmpl', 'links'], kind: 'msg', n: 1, once: true },
        { path: ['ops', 'tmpl'], kind: 'ok', n: 1, once: true, delay: 1.4 },
      ],
      pills: [
        { at: 'tmpl', text: 'template id: 0x1401', icon: 'list' },
        { at: 'links', text: 'no shorteners', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Template text, DLT category, DLT template id' },
        { sign: '+', text: 'Approved links: URL, app, OTT, call-back' },
        { sign: '~', text: 'Body must match the approved text' },
      ],
      body: ['A <span class="term">template</span> is fixed text with variable slots, registered per header on DLT, which issues its id. Relay asks for name, sender, body, one of four DLT categories and the DLT template id. The id can come later, but no Indian SMS reaches a carrier without it (SMPP field <code>0x1401</code>). Relay staff approve each template.',
        'The category matters: TRAI has carriers blacklist a template filed in the wrong category, and suspend a sender for a month once five are blacklisted. At send time Relay’s gate refuses a body that is not a legal filling of the approved text.',
        'Links in an SMS must be whitelisted on DLT since 1 Oct 2024. Relay keeps a copy of that list, refuses a link whose host is missing, and refuses eight shortener hosts.'],
      refs: ['internal/api/templates.go::Server.CreateTemplate', 'internal/api/enums.go::validDltCategories', 'internal/connector/smpp.go::TagDLTTemplateID=0x1401', 'internal/domain/messaging/gate.go::ErrTemplateBodyMismatch', 'internal/domain/messaging/gate.go::ErrURLNotWhitelisted', 'internal/domain/compliance/india.go::shortenerHosts'],
      sources: [
        { title: 'TRAI Direction on headers, templates and URL whitelisting', url: 'https://www.trai.gov.in/sites/default/files/2024-09/Direction_20082024.pdf', date: '20 Aug 2024' },
        { title: 'TRAI Direction on content templates', url: 'https://trai.gov.in/sites/default/files/2024-09/Direction_12052023.pdf', date: '12 May 2023' },
      ] },

    { title: 'Consent: did each person agree', short: 'Consent', tag: 'How it works',
      show: ['customer', 'acct', 'pe', 'tm', 'header', 'tmpl', 'links', 'consent', 'dlt', 'ops', 'queue'],
      focus: ['links', 'consent'], hot: ['consent'],
      stats: { stage: 'Consent', who: 'Campaign audience', where: 'Postgres contacts' },
      flows: [{ path: ['links', 'consent'], kind: 'msg', n: 1, once: true }],
      pills: [
        { at: 'consent', text: 'opted in / out / unknown', icon: 'check' },
        { at: 'links', text: 'STOP beats opt-in', icon: 'ban' },
      ],
      changed: [
        { sign: '+', text: 'One consent state per contact per channel' },
        { sign: '+', text: 'Each change carries a written declaration' },
        { sign: '~', text: 'Suppression overrides consent' },
      ],
      body: ['Under TRAI’s rules a promotional message may go to anyone who has not blocked that category on the do-not-disturb register, or who gave explicit consent, which overrides a block. Service-explicit messages need consent. TRAI also bars asking again for 90 days after an opt-out.',
        'Relay keeps one consent state per contact and channel: opted in, opted out or unknown, set at import or through the consent API with a declaration.',
        'Campaigns are stricter than the law: they send only to contacts marked opted in, and a suppression (a STOP) overrides an older opt-in. Relay does not run DLT consent templates or public consent forms.'],
      refs: ['internal/api/audience.go::Server.RecordContactConsent', 'internal/store/audience.go::RecordConsent', 'internal/store/audience.go::ReachableOnChannel', 'internal/store/audience.go::SuppressedOnChannel'],
      sources: [
        { title: 'TRAI, TCCCPR (Second Amendment) Regulations 2025', url: 'https://trai.gov.in/sites/default/files/2025-02/Regulation_12022025.pdf', date: '12 Feb 2025' },
        { title: 'TRAI Press Release 11/2025, amendments to TCCCPR 2018', url: 'https://cms.trai.gov.in/sites/default/files/2025-02/PR_No.11of2025.pdf', date: '12 Feb 2025' },
      ] },

    { title: 'Brand, keys and team', short: 'Brand, keys', tag: 'How it works',
      show: ['customer', 'acct', 'pe', 'tm', 'header', 'tmpl', 'links', 'consent', 'rcs', 'keys', 'dlt', 'ops', 'queue'],
      focus: ['rcs', 'keys', 'customer'], hot: ['keys'],
      stats: { stage: 'Brand, keys, team', who: 'Owner or admin', where: 'Postgres api_keys' },
      flows: [
        { path: ['consent', 'rcs', 'keys'], kind: 'msg', n: 1, once: true },
        { path: ['keys', 'customer'], kind: 'ok', n: 1, once: true, delay: 1.4, label: 'secret' },
      ],
      pills: [
        { at: 'keys', text: 'secret shown once', icon: 'eye' },
        { at: 'rcs', text: 'next lesson', icon: 'message', small: true },
      ],
      changed: [
        { sign: '+', text: 'RCS agent: name, use case, brand assets' },
        { sign: '+', text: 'API key: environment and scopes' },
        { sign: '+', text: 'Team: invite by email with a role' },
      ],
      body: ['For RCS, the customer drafts an <span class="term">agent</span>: the branded identity a phone shows. It needs an approved registration in that country first; the next lesson walks through it.',
        'An owner or admin mints an <span class="term">API key</span>: a name, live or test, and scopes from a fixed list. The secret is shown once; Relay keeps only a hash. Why: the key is how a customer’s server proves which tenant it is.',
        'Last, the team: an invite names an email and a role (owner, admin, member, viewer). Roles keep a viewer from sending.'],
      refs: ['internal/api/rcs_agents.go::Server.CreateRcsAgent', 'internal/api/developer.go::Server.CreateApiKey', 'internal/store/developer.go::CreateAPIKey', 'internal/api/key_scopes.go::apiScopeCatalogue', 'internal/api/team.go::Server.InviteTeamMember'] },

    { title: 'What the law and competitors collect that Relay does not yet', short: 'Gaps', tag: 'Case',
      show: ['customer', 'acct', 'pe', 'tm', 'header', 'tmpl', 'links', 'consent', 'rcs', 'keys', 'dlt', 'ops', 'queue'],
      focus: ['dlt', 'pe', 'acct', 'tmpl'], hot: ['dlt'],
      stats: { stage: 'Gaps', who: 'Carrier portals', where: { v: 'Not stored', tone: 'bad' } },
      flows: [{ path: ['dlt', 'pe'], kind: 'fail', n: 2 }],
      pills: [
        { at: 'dlt', text: 'signatory, LoA, address', icon: 'building' },
        { at: 'acct', text: 'no GSTIN on file', icon: 'receipt', warn: true },
        { at: 'tmpl', text: 'no #url# tags', icon: 'tag', warn: true },
      ],
      changed: [
        { sign: '-', text: 'GSTIN, address proof, entity documents' },
        { sign: '-', text: 'Authorised signatory and authorisation letter' },
        { sign: '-', text: 'Per-variable DLT tags on templates' },
      ],
      body: ['Airtel’s checklist also asks for proof of address, proof the entity exists, an authorised signatory with a letter of authorisation, and a GSTIN. Since Feb 2025 carriers also verify senders physically or biometrically. Relay stores none of these; its profile keeps a name only. Most live on the carrier portal, so customers need them ready.',
        'Two gaps touch sending. Since TRAI’s Nov 2025 direction, every template variable must carry a type tag (<code>#url#</code>, <code>#number#</code>…), and untagged traffic is rejected after a trial period; Relay’s templates have no tags. Its entity types also omit government, partnership and others.',
        'Without a GSTIN, Relay cannot yet issue a proper GST tax invoice.'],
      refs: ['internal/api/me.go::Server.UpdateTenant', 'internal/domain/compliance/india.go::india.RegistrationObjects'],
      sources: [
        { title: 'Airtel, Document check list for commercial communication', url: 'https://www.airtel.in/business/commercial-communication/assets/documents/Document%20Checklist.pdf', date: 'undated' },
        { title: 'TRAI Direction on misuse of headers and content templates (variable tags)', url: 'https://trai.gov.in/sites/default/files/2025-11/Directions_18112025_0.PDF', date: '18 Nov 2025' },
        { title: 'TRAI Press Release 11/2025, amendments to TCCCPR 2018', url: 'https://cms.trai.gov.in/sites/default/files/2025-02/PR_No.11of2025.pdf', date: '12 Feb 2025' },
        { title: 'Infobip, DLT registration', url: 'https://www.infobip.com/docs/essentials/asia-registration/dlt-registration', date: 'undated' },
      ] },

    { title: 'Nine records, one order, one gate', short: 'Summary', tag: 'Insight',
      show: ['dlt', 'ops', 'pe', 'tm', 'header', 'tmpl', 'acct', 'links', 'customer', 'keys', 'rcs', 'consent', 'queue'],
      focus: ['customer', 'pe', 'tm', 'header', 'tmpl', 'links', 'consent', 'rcs', 'keys', 'acct'], hot: ['customer'],
      stats: { stage: 'All filed', who: 'Relay staff, then gate', where: 'Postgres' },
      flows: [
        { path: ['customer', 'acct', 'pe', 'tm', 'header', 'tmpl', 'links'], kind: 'msg', n: 1 },
        { path: ['links', 'consent', 'rcs', 'keys', 'customer'], kind: 'ok', n: 1, delay: 2.2 },
      ],
      pills: [
        { at: 'customer', text: 'DLT first, then Relay', icon: 'list' },
        { at: 'ops', text: 'DLT, senders, templates', icon: 'check' },
      ],
      changed: [
        { sign: '~', text: 'Account, entity, chain, header, template' },
        { sign: '~', text: 'Links, consent, brand, keys and team' },
        { sign: '+', text: 'A missing record names itself at send time' },
      ],
      body: ['Account, principal entity, telemarketer chain, header, template and links, consent, then brand, keys and team. Each DLT record, sender, template and RCS agent waits for Relay staff, and at send time the gate refuses with a code naming the first missing one.',
        'Competitors work the same way: the customer registers on the carrier’s DLT portal, the provider publishes its TM id (AWS and MSG91 do), and the customer pastes the ids in. None found registers DLT on the customer’s behalf as a standard offer.'],
      idea: 'Relay never issues a DLT id. It keeps a faithful copy of the customer’s, so it can refuse first and explain.',
      refs: ['internal/domain/messaging/gate.go::Check', 'internal/domain/messaging/gate.go::GateFailureCode'],
      sources: [
        { title: 'AWS End User Messaging, register your company and create telemarketer chains (India)', url: 'https://docs.aws.amazon.com/sms-voice/latest/userguide/registrations-sms-senderid-india-register.html', date: 'undated' },
        { title: 'MSG91, PE-TM chain binding on DLT', url: 'https://msg91.com/en/help/dlt-registration-in-india/pe-tm-chain-binding-on-dlt', date: 'undated' },
      ] },
  ],
});

/* ---------------------------------------------------------------------------------------------
   rcs-whatsapp-onboarding. Floor layout:

     back     Operator [4,0.5]                         Google [12,0.5]
     row 1    Brand assets [0,4.5] → Verification [4,4.5] → Launch [8,4.5] → Carriers tower [12,4.5]
     row 2    Agent draft [0,8.5]      lane "WhatsApp tiers"              Reach check [12,8.5]
     front    Brand [0,12.5] → Meta [4,12.5] → WhatsApp [8,12.5] ⇢ Phone [12,12.5]

   RCS climbs the left and runs across the back to the carriers and down to the phone; WhatsApp
   runs along the front and stops short of the phone, because it is simulated today. */
RELAY.lesson({
  id: 'rcs-whatsapp-onboarding', chapter: 'onboarding', order: 3, title: 'Getting RCS and WhatsApp ready', minutes: 9, level: 'Intermediate',
  summary: 'From an RCS agent draft to a live launch on each carrier, and what Meta asks before WhatsApp: brand assets, verification, review times and messaging tiers.',
  learn: [
    { text: 'What an RCS agent is, and what its brand must look like', at: 1 },
    { text: 'Why Relay staff’s approval does not make an agent live', at: 3 },
    { text: 'How a launch is done per carrier, and how long Google takes', at: 4 },
    { text: 'What Meta asks before WhatsApp, and its messaging tiers', at: 7 },
    { text: 'Why Relay’s WhatsApp is simulated today', at: 8 },
  ],
  stats: [
    { id: 'channel', label: 'Channel', icon: 'message' },
    { id: 'status', label: 'Agent', icon: 'list' },
    { id: 'gate', label: 'Gatekeeper', icon: 'shield' },
  ],

  scene: {
    label: 'An RCS agent from draft to launch, and WhatsApp beside it',
    nodes: [
      { id: 'ops', kind: 'block', at: [4, 0.5], tone: 'slate', icon: 'check', label: 'Operator', sub: 'approves', size: 1.6, height: 0.8 },
      { id: 'google', kind: 'block', at: [12, 0.5], tone: 'orange', icon: 'globe', label: 'Google RBM', sub: 'launch review', size: 1.6, height: 0.8 },
      { id: 'assets', kind: 'block', at: [0, 4.5], tone: 'blue', icon: 'eye', label: 'Brand assets', sub: 'logo, hero', size: 1.8, height: 0.9 },
      { id: 'verify', kind: 'block', at: [4, 4.5], tone: 'violet', icon: 'shield', label: 'Verification', sub: 'document', size: 1.8, height: 0.9 },
      { id: 'launch', kind: 'block', at: [8, 4.5], tone: 'blue', icon: 'send', label: 'Launch', sub: 'per carrier', size: 1.8, height: 0.9 },
      { id: 'carriers', kind: 'tower', at: [12, 4.5], tone: 'orange', label: 'Carriers', sub: 'Airtel, Vi, Jio' },
      { id: 'draft', kind: 'block', at: [0, 8.5], tone: 'blue', icon: 'message', label: 'Agent draft', sub: 'name, use case', size: 1.8, height: 0.9 },
      { id: 'reach', kind: 'block', at: [12, 8.5], tone: 'blue', icon: 'search', label: 'Reach check', sub: 'capabilities', size: 1.8, height: 0.9 },
      { id: 'brand', kind: 'crowd', at: [0, 12.5], tone: 'mint', count: 4, size: [2, 2], label: 'Brand', sub: 'customer' },
      { id: 'meta', kind: 'block', at: [4, 12.5], tone: 'green', icon: 'building', label: 'Meta', sub: 'verification', size: 1.8, height: 0.9 },
      { id: 'wa', kind: 'block', at: [8, 12.5], tone: 'slate', icon: 'message', label: 'WhatsApp', sub: 'simulated', size: 1.8, height: 0.9 },
      { id: 'phone', kind: 'phone', at: [12, 12.5], tone: 'mint', label: 'Phone', sub: 'RCS handset' },
    ],
    wires: [
      { id: 'w-brand-draft', from: 'brand', to: 'draft', via: [] },
      { id: 'w-draft-assets', from: 'draft', to: 'assets', via: [] },
      { id: 'w-assets-verify', from: 'assets', to: 'verify', via: [] },
      { id: 'w-verify-ops', from: 'verify', to: 'ops', via: [], dash: true },
      { id: 'w-verify-launch', from: 'verify', to: 'launch', via: [] },
      { id: 'w-launch-carriers', from: 'launch', to: 'carriers', via: [], dash: true },
      { id: 'w-launch-google', from: 'launch', to: 'google', via: [[8, 0.5]], dash: true },
      { id: 'w-carriers-reach', from: 'carriers', to: 'reach', via: [] },
      { id: 'w-reach-phone', from: 'reach', to: 'phone', via: [] },
      { id: 'w-brand-meta', from: 'brand', to: 'meta', via: [] },
      { id: 'w-meta-wa', from: 'meta', to: 'wa', via: [] },
      { id: 'w-wa-phone', from: 'wa', to: 'phone', via: [], dash: true },
    ],
    lanes: [
      { id: 'tiers', from: [2.4, 8.5], to: [9.6, 8.5], label: '250 · 2K · 10K · 100K · unlimited' },
    ],
  },

  steps: [
    { title: 'Rich messages have more gatekeepers', short: 'The problem', tag: 'Problem',
      show: ['ops', 'google', 'assets', 'verify', 'launch', 'carriers', 'draft', 'reach', 'brand', 'meta', 'wa', 'phone'],
      focus: ['brand', 'carriers', 'google', 'meta'],
      stats: { channel: 'RCS, WhatsApp', status: 'None', gate: 'Carriers, Google, Meta' },
      flows: [
        { path: ['brand', 'draft', 'assets', 'verify', 'launch', 'carriers', 'reach', 'phone'], kind: 'msg', n: 1 },
        { path: ['brand', 'meta', 'wa'], kind: 'msg', n: 1, delay: 1.6 },
      ],
      pills: [
        { at: 'carriers', text: 'each carrier decides', icon: 'antenna' },
        { at: 'meta', text: 'Meta verifies', icon: 'shield' },
      ],
      changed: [
        { sign: '+', text: 'RCS: a branded, verified chat sender' },
        { sign: '+', text: 'WhatsApp: a business account Meta checks' },
        { sign: '~', text: 'Relay collects; the gatekeepers decide' },
      ],
      body: ['<span class="term">RCS</span> (Rich Communication Services) is the upgrade to SMS inside a phone’s own messaging app: a logo, a verified name, images and buttons. WhatsApp is Meta’s chat app, with its own business platform.',
        'For SMS, DLT is the gate. For RCS, Google and each carrier review the brand behind an <span class="term">agent</span>, the sender a phone shows. For WhatsApp, Meta verifies the business. Relay collects what they ask in one place; they decide.'],
      refs: ['internal/api/rcs_agents.go::Server.CreateRcsAgent'],
      sources: [{ title: 'Google, RCS for Business: verify and launch your agent', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/launch', date: 'undated' }] },

    { title: 'Draft the agent', short: 'Draft', tag: 'How it works',
      show: ['brand', 'draft'],
      focus: ['brand', 'draft'], hot: ['draft'],
      stats: { channel: 'RCS', status: 'Draft', gate: 'Relay' },
      flows: [{ path: ['brand', 'draft'], kind: 'msg', n: 1, once: true }],
      pills: [
        { at: 'draft', text: 'name ≤ 40 characters', icon: 'tag' },
        { at: 'brand', text: 'use case: OTP, promo…', icon: 'list' },
      ],
      changed: [
        { sign: '+', text: 'Display name, use case, country, description' },
        { sign: '~', text: 'Needs an approved registration there first' },
        { sign: '~', text: 'Refused where no carrier carries RCS' },
      ],
      body: ['The draft holds a display name, a use case (OTP, transactional or promotional), a country and a description. Relay caps the name at 40 characters, from Airtel’s RCS API document; Google’s own page states no limit. A country where the tenant has no approved registration, or no carrier carries RCS, is refused.',
        'Why the use case: Google reviews an agent against it, and the description must match it. Google says multi-use agents are not available in India, so each agent has one use.'],
      refs: ['internal/api/rcs_agents.go::Server.CreateRcsAgent', 'internal/domain/rcs/brand.go::MaxDisplayNameLength=40', 'internal/domain/rcs/brand.go::CheckDisplayName', 'internal/api/rcs_agents.go::Server.rcsUnavailableIn', 'internal/api/rcs_agents.go::unknownUseCase'],
      sources: [
        { title: 'Google, RCS for Business: launch approval', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/launch/launch-approval', date: 'undated' },
        { title: 'Google, RCS for Business: agent use cases and business rules', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/agent-use-cases', date: 'undated' },
      ] },

    { title: 'Brand assets, to the pixel', short: 'Assets', tag: 'How it works',
      show: ['brand', 'draft', 'assets'],
      focus: ['draft', 'assets'], hot: ['assets'],
      stats: { status: 'Draft, branded' },
      flows: [{ path: ['brand', 'draft', 'assets'], kind: 'msg', n: 1, once: true }],
      pills: [
        { at: 'assets', text: 'logo 224 × 224', icon: 'eye' },
        { at: 'draft', text: 'contrast ≥ 4.5:1', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'Logo 224 × 224, hero 1440 × 448' },
        { sign: '+', text: 'A brand colour readable on white' },
        { sign: '+', text: 'Contacts, privacy and terms URLs' },
      ],
      body: ['The brand needs a logo of exactly 224 × 224 pixels (PNG or JPEG, up to 50 KB) and a hero banner of exactly 1440 × 448 (up to 200 KB). Relay checks exact pixels because a “close enough” image is refused at agent submission days later.',
        'The brand colour must reach 4.5:1 contrast against white, as Google asks. The customer also gives a phone, email and website, and privacy-policy and terms URLs, which Google checks before launch.'],
      refs: ['internal/domain/media/purposes.go::PurposeAgentLogo', 'internal/domain/media/purposes.go::PurposeAgentHero', 'internal/domain/media/purposes.go::rules', 'internal/domain/rcs/brand.go::MinContrastAgainstWhite=4.5', 'internal/domain/rcs/brand.go::CheckPrimaryColor'],
      sources: [{ title: 'Google, RCS for Business: logo and agent information guidelines', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/logo-guidelines', date: 'undated' }] },

    { title: 'Verified and approved is not live', short: 'Verification', tag: 'Key idea',
      show: ['brand', 'draft', 'assets', 'verify', 'ops'],
      focus: ['verify', 'ops'], hot: ['verify'],
      stats: { status: 'Verification approved', gate: 'Relay staff' },
      flows: [
        { path: ['assets', 'verify'], kind: 'msg', n: 1, once: true },
        { path: ['ops', 'verify'], kind: 'ok', n: 1, once: true, delay: 1.2 },
      ],
      pills: [
        { at: 'verify', text: 'PDF or image, ≤ 10 MB', icon: 'receipt' },
        { at: 'ops', text: 'approves the claim only', icon: 'check' },
      ],
      changed: [
        { sign: '+', text: 'Contact name, email, phone and a document' },
        { sign: '~', text: 'Relay staff approve the claim' },
        { sign: '-', text: 'Reaches nobody until a carrier admits it' },
      ],
      body: ['To prove the brand is theirs, the customer names a contact and uploads a document: PDF, PNG or JPEG up to 10 MB. No carrier reads it; Relay staff do. Their approval accepts the brand claim and nothing else: the agent still reaches nobody until a carrier admits it.',
        'Google does its own check: an individual employee of the brand confirms by email, and since 2026 may attach optional PDF documents. Verification tokens from an outside authority are optional today; Google says some carriers will require them later.'],
      refs: ['internal/api/rcs_agents.go::Server.SubmitRcsAgentVerification', 'internal/api/rcs_agents.go::Server.ApproveRcsAgent', 'internal/domain/media/purposes.go::PurposeVerificationDocument'],
      sources: [
        { title: 'Google, RCS for Business: brand verification', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/launch/brand-verification', date: 'undated' },
        { title: 'Google, RCS for Business: latest releases', url: 'https://developers.google.com/business-communications/rcs-business-messaging/whats-new/latest-releases', date: '2026' },
      ] },

    { title: 'Launch, one carrier at a time', short: 'Launch', tag: 'How it works',
      show: ['brand', 'draft', 'assets', 'verify', 'ops', 'launch', 'carriers', 'google'],
      focus: ['launch', 'carriers', 'google', 'ops'], hot: ['launch'],
      stats: { status: 'Launch pending → live', gate: 'Carrier, then Relay staff' },
      flows: [
        { path: ['verify', 'launch'], kind: 'msg', n: 1, once: true },
        { path: ['ops', 'verify', 'launch'], kind: 'ok', n: 1, once: true, delay: 1.4, label: 'live' },
      ],
      pills: [
        { at: 'launch', text: 'no integration: 409', icon: 'x', warn: true },
        { at: 'ops', text: 'CLI: rcs-launch', icon: 'settings', small: true },
      ],
      changed: [
        { sign: '+', text: 'One launch request per carrier, pending' },
        { sign: '~', text: 'Refused outside the agent’s country' },
        { sign: '~', text: 'Carrier approves by email or portal' },
      ],
      body: ['A verified agent is launched one carrier at a time: Airtel, Vi, Jio, Google or Trustsignal. Relay refuses a carrier that does not carry RCS in the agent’s country, or one it holds no integration for, and says so: the agent is unaffected elsewhere.',
        'Relay only records the request as pending. Filing with the carrier, and its approval, happen outside Relay, by email or in the carrier’s portal. When it arrives, Relay staff run <code>operator-admin rcs-launch</code> with the agent id the carrier issued, which marks it live: a server command, not an API route.'],
      refs: ['internal/api/rcs_agents.go::Server.LaunchRcsAgentOnCarrier', 'internal/store/rcs_agents.go::LaunchRcsAgentOnCarrier', 'cmd/operator-admin/main.go::launchRCSAgent', 'internal/api/rcs_agents.go::Server.GetOperatorRcsLaunches'] },

    { title: 'What Google checks, and how long it takes', short: 'Google review', tag: 'How it works',
      show: ['brand', 'draft', 'assets', 'verify', 'ops', 'launch', 'carriers', 'google'],
      focus: ['google', 'launch'], hot: ['google'],
      stats: { gate: 'Google' },
      flows: [],
      pills: [
        { at: [6.5, 1.5, 0], text: '1–3 business days', icon: 'clock' },
        { at: 'launch', text: 'STOP must work', icon: 'ban' },
      ],
      changed: [
        { sign: '+', text: 'Launch questionnaire: triggers, transcripts' },
        { sign: '+', text: 'Opt-out keywords, STOP included' },
        { sign: '~', text: 'New promotional agents start with low caps' },
      ],
      body: ['Google’s launch review reads a questionnaire: what triggers messages, sample conversations, and opt-out keywords including STOP with the exact reply. It checks the privacy and terms URLs are public and accurate.',
        'A Google-managed launch takes 1–3 business days if the brand answers within 24 hours, and needs an earlier carrier-managed launch in the same country. Carrier-managed timelines vary. In India, from 7 Jan 2026, promotional agents get a 28-day cap on unique users set by reputation; new agents start low.'],
      sources: [
        { title: 'Google, RCS for Business: launch approval', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/launch/launch-approval', date: 'undated' },
        { title: 'Google, RCS for Business: verify and launch your agent', url: 'https://developers.google.com/business-communications/rcs-business-messaging/guides/launch', date: 'undated' },
        { title: 'Google, RCS for Business: latest releases', url: 'https://developers.google.com/business-communications/rcs-business-messaging/whats-new/latest-releases', date: '2026' },
      ] },

    { title: 'Can this phone get RCS at all', short: 'Reach check', tag: 'How it works',
      show: ['brand', 'draft', 'assets', 'verify', 'ops', 'launch', 'carriers', 'google', 'reach', 'phone'],
      focus: ['carriers', 'reach', 'phone'], hot: ['reach'],
      stats: { status: 'Live', gate: 'Carrier' },
      flows: [
        { path: ['reach', 'carriers'], kind: 'msg', n: 1, once: true },
        { path: ['carriers', 'reach', 'phone'], kind: 'ok', n: 1, once: true, delay: 1 },
      ],
      pills: [
        { at: 'reach', text: 'per agent, per number', icon: 'search' },
        { at: 'phone', text: 'no RCS: not reachable', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Ask the carrier which numbers can get RCS' },
        { sign: '~', text: 'A bad number is unreachable, not an error' },
      ],
      body: ['Not every phone can receive RCS. The reach check asks the carrier which numbers can, for one named agent, because the same handset can be reachable for one agent and not another.',
        'Relay cleans each number first: Airtel refuses a whole list on its first malformed number, so one bad row in ten thousand would sink the check. A number that cannot be cleaned is reported unreachable and never sent.'],
      refs: ['internal/api/rcs_capabilities.go::Server.CheckRcsCapabilities', 'internal/api/rcs_agents.go::Server.rcsCheckers'] },

    { title: 'WhatsApp: what Meta asks', short: 'Meta', tag: 'How it works',
      show: ['brand', 'draft', 'meta', 'wa'],
      focus: ['brand', 'meta', 'wa'], hot: ['meta'],
      stats: { channel: 'WhatsApp', status: '–', gate: 'Meta' },
      flows: [{ path: ['brand', 'meta', 'wa'], kind: 'msg', n: 1, once: true }],
      pills: [
        { at: 'meta', text: 'template review ≤ 24 h', icon: 'clock' },
        { at: 'wa', text: 'display name reviewed', icon: 'tag' },
      ],
      changed: [
        { sign: '+', text: 'Business verification by Meta' },
        { sign: '+', text: 'A display name Meta reviews' },
        { sign: '+', text: 'Templates: marketing, utility, authentication' },
      ],
      body: ['Meta verifies the business before it can grow. Meta’s own list of Indian documents could not be read in our research; vendor guides cite incorporation, GST and PAN papers, with matching name and address. The <span class="term">display name</span> is reviewed and appears in chats only once approved.',
        'Messages a business starts use templates in three categories: marketing, utility and authentication. Review takes up to 24 hours. Authentication templates allow no links, media or emoji. Relay’s embedded signup stores the sender and shows the display name’s review status.'],
      refs: ['internal/api/whatsapp.go::Server.CompleteWaEmbeddedSignup', 'internal/api/whatsapp.go::withWhatsApp'],
      sources: [
        { title: 'Meta, WhatsApp display names', url: 'https://developers.facebook.com/docs/whatsapp/display-names', date: 'undated' },
        { title: 'Meta, WhatsApp message templates', url: 'https://developers.facebook.com/docs/whatsapp/business-management-api/message-templates', date: 'undated' },
        { title: 'Exotel (vendor guide), WhatsApp business verification', url: 'https://developer.exotel.com/docs/whatsapp-support/business-verification', date: 'undated' },
      ] },

    { title: 'Tiers, and a channel that is simulated today', short: 'Tiers', tag: 'Case',
      show: ['brand', 'draft', 'meta', 'wa', 'phone', 'tiers'],
      focus: ['wa', 'tiers', 'phone'], hot: ['wa'],
      stats: { channel: 'WhatsApp', status: { v: 'Simulated', tone: 'bad' }, gate: 'Meta' },
      flows: [{ path: ['meta', 'wa'], kind: 'fail', n: 2 }],
      pills: [
        { at: 'wa', text: 'FakeWhatsApp', icon: 'alert', warn: true },
        { at: 'phone', text: 'never reached', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Unique users per 24 h: 250 up to unlimited' },
        { sign: '~', text: 'Relay reads the tier and contacts used' },
        { sign: '-', text: 'No Meta client, no send:whatsapp scope' },
      ],
      body: ['Meta limits how many different people a business may start conversations with in 24 hours: 250, then 2,000, 10,000, 100,000, then unlimited. Verification is one way to reach 2,000; another is 2,000 delivered, high-quality template messages in 30 days.',
        'Relay reads the tier and shows how many contacts a number used. But today every Meta call goes to <code>FakeWhatsApp</code>: there is no Graph API client, and no API key scope can send WhatsApp. Relay’s WhatsApp runs in sandbox only.'],
      refs: ['internal/api/whatsapp.go::waLimitContacts', 'internal/api/whatsapp.go::Server.whatsAppProvider', 'internal/connector/whatsapp.go::FakeWhatsApp', 'internal/api/key_scopes.go::apiScopeCatalogue'],
      sources: [{ title: 'Meta, WhatsApp messaging limits', url: 'https://developers.facebook.com/docs/whatsapp/messaging-limits', date: 'undated' }] },

    { title: 'Relay collects; others decide', short: 'Summary', tag: 'Insight',
      show: ['ops', 'google', 'assets', 'verify', 'launch', 'carriers', 'draft', 'reach', 'brand', 'meta', 'wa', 'phone', 'tiers'],
      focus: ['draft', 'assets', 'verify', 'launch', 'carriers', 'reach', 'phone'], hot: ['carriers'],
      stats: { channel: 'RCS live once configured, WhatsApp sandbox', status: 'Live per carrier', gate: 'Carriers, Google, Meta' },
      flows: [{ path: ['brand', 'draft', 'assets', 'verify', 'launch', 'carriers', 'reach', 'phone'], kind: 'msg', n: 1 }],
      pills: [
        { at: 'launch', text: 'one launch per carrier', icon: 'antenna' },
        { at: 'wa', text: 'sandbox only', icon: 'alert', warn: true },
      ],
      changed: [
        { sign: '~', text: 'Draft, assets, verification, launch, reach' },
        { sign: '~', text: 'Staff approval is not a launch' },
        { sign: '-', text: 'WhatsApp waits for a real Meta client' },
      ],
      body: ['An RCS agent goes draft, brand assets, verification, approval by Relay staff, then a launch per carrier marked live from the server, then a reach check per number. Relay checks what it can (pixels, contrast, country, integration) so a carrier does not refuse it days later.',
        'WhatsApp’s path is built in the dashboard, but nothing reaches Meta yet.'],
      idea: 'Relay’s approval says the brand claim is sound. Only the carrier’s launch makes a phone see the agent.' },
  ],
});

/* ---------------------------------------------------------------------------------------------
   keeping-senders-honest. Floor layout:

     back     Operators [4,4.5] → Approvals [8,4.5]        TRAI [12,4.5] · lane "6 hours"
     row 2    Bots [0,8.5]   Redis [4,8.5]   Postgres [8,8.5]   Recipients [12,8.5]
     front    Senders [0,12.5] → abuseGuard [4,12.5] → Send gate [8,12.5] → Carriers [12,12.5]

   The main row is the path of a message; the guards sit behind it; complaints go back from the
   recipients to the regulator. */
RELAY.lesson({
  id: 'keeping-senders-honest', chapter: 'onboarding', order: 4, title: 'Keeping senders honest', minutes: 9, level: 'Intermediate',
  summary: 'Why a platform answers for its senders, the abuse it must stop (spam, header misuse, SMS pumping, dirty lists), what Relay does about it today, and what it does not yet.',
  learn: [
    { text: 'Why the platform is in the chain the law traces back', at: 0 },
    { text: 'The four threats a messaging platform faces', at: 1 },
    { text: 'Which guards Relay runs on every request and every message', at: 3 },
    { text: 'What Relay does not detect or enforce yet', at: 7 },
    { text: 'How an SMS pumping attack would play out today', at: 8 },
  ],
  stats: [
    { id: 'threat', label: 'Threat', icon: 'alert' },
    { id: 'guard', label: 'Guard', icon: 'shield' },
    { id: 'built', label: 'Built?', icon: 'check' },
  ],

  scene: {
    label: 'Senders, the guards behind them, and the regulator',
    nodes: [
      { id: 'ops', kind: 'crowd', at: [4, 4.5], tone: 'slate', count: 4, size: [2, 2], label: 'Operators', sub: 'Relay staff' },
      { id: 'approvals', kind: 'block', at: [8, 4.5], tone: 'slate', icon: 'check', label: 'Approvals', sub: 'every record', size: 1.8, height: 0.9 },
      { id: 'trai', kind: 'block', at: [12, 4.5], tone: 'sand', icon: 'building', label: 'TRAI', sub: 'regulator', size: 1.8, height: 0.9 },
      { id: 'bots', kind: 'crowd', at: [0, 8.5], tone: 'rose', count: 5, size: [2, 2], label: 'Bots', sub: 'fake sign-ups' },
      { id: 'redis', kind: 'db', at: [4, 8.5], tone: 'rose', icon: 'gauge', label: 'Redis', sub: 'caps, bans' },
      { id: 'pg', kind: 'db', at: [8, 8.5], tone: 'violet', icon: 'database', label: 'Postgres', sub: 'suppressions' },
      { id: 'recipients', kind: 'crowd', at: [12, 8.5], tone: 'mint', count: 5, size: [2, 2], label: 'Recipients', sub: 'phones' },
      { id: 'senders', kind: 'crowd', at: [0, 12.5], tone: 'mint', count: 4, size: [2, 2], label: 'Senders', sub: 'tenants' },
      { id: 'guard', kind: 'block', at: [4, 12.5], tone: 'blue', icon: 'shield', label: 'abuseGuard', sub: 'per minute', size: 1.8, height: 0.9 },
      { id: 'gate', kind: 'block', at: [8, 12.5], tone: 'blue', icon: 'filter', label: 'Send gate', sub: 'every message', size: 1.8, height: 0.9 },
      { id: 'carriers', kind: 'tower', at: [12, 12.5], tone: 'orange', label: 'Carriers', sub: 'DLT scrub' },
    ],
    wires: [
      { id: 'w-bots-senders', from: 'bots', to: 'senders', via: [] },
      { id: 'w-senders-guard', from: 'senders', to: 'guard', via: [] },
      { id: 'w-guard-gate', from: 'guard', to: 'gate', via: [] },
      { id: 'w-gate-carriers', from: 'gate', to: 'carriers', via: [] },
      { id: 'w-carriers-recipients', from: 'carriers', to: 'recipients', via: [] },
      { id: 'w-recipients-trai', from: 'recipients', to: 'trai', via: [], dash: true },
      { id: 'w-guard-redis', from: 'guard', to: 'redis', via: [] },
      { id: 'w-gate-pg', from: 'gate', to: 'pg', via: [] },
      { id: 'w-gate-redis', from: 'gate', to: 'redis', via: [[8, 10.5], [4, 10.5]], dash: true },
      { id: 'w-pg-approvals', from: 'pg', to: 'approvals', via: [] },
      { id: 'w-ops-approvals', from: 'ops', to: 'approvals', via: [] },
    ],
    lanes: [
      { id: 'six', from: [10.4, 1.6], to: [13.4, 1.6], label: 'suspend in 6 hours' },
    ],
  },

  steps: [
    { title: 'The platform answers for its senders', short: 'The problem', tag: 'Problem',
      show: ['senders', 'guard', 'gate', 'carriers', 'recipients', 'trai', 'six'],
      focus: ['senders', 'carriers', 'trai', 'six'],
      stats: { threat: '–', guard: '–', built: '–' },
      flows: [
        { path: ['senders', 'guard', 'gate', 'carriers', 'recipients'], kind: 'msg', n: 2 },
        { path: ['recipients', 'trai'], kind: 'fail', n: 1, delay: 1.8, label: 'complaint' },
      ],
      pills: [
        { at: 'carriers', text: 'TM at fault: 1 year off', icon: 'ban', warn: true },
        { at: 'senders', text: 'every SMS traceable', icon: 'link' },
      ],
      changed: [
        { sign: '+', text: 'Relay is the telemarketer in every chain' },
        { sign: '+', text: 'Misused headers suspended within 6 hours' },
        { sign: '~', text: 'A TM at fault is cut off for a year' },
      ],
      body: ['Every commercial SMS in India must trace back through a chain: the business (PE), then the telemarketer (TM) that carried it, then the carrier. Relay is that telemarketer, so what its customers send is partly its problem.',
        'Under TRAI’s September 2026 amendment, a carrier suspends a misused header or template within 6 hours and the sender must file a police complaint. If the TM is found responsible, all its telecom resources are disconnected for a year and it is blacklisted.'],
      idea: 'One bad customer can take down every customer’s traffic, because they all leave through the same telemarketer.',
      refs: ['internal/connector/smpp.go::TagDLTChainHash=0x1402'],
      sources: [
        { title: 'TRAI Press Release 119/2026, framework for curbing UCC', url: 'https://trai.gov.in/sites/default/files/2026-09/PR_No119of2026.pdf', date: '18 Sep 2026' },
        { title: 'TRAI Direction on PE-TM chain binding', url: 'https://trai.gov.in/sites/default/files/2024-12/Direction_30112024.pdf', date: '30 Nov 2024' },
      ] },

    { title: 'Four ways a sender goes wrong', short: 'Threats', tag: 'Key idea',
      show: ['senders', 'guard', 'gate', 'carriers', 'recipients', 'trai', 'six', 'bots'],
      focus: ['senders', 'bots', 'recipients'], hot: ['bots'],
      stats: { threat: 'Spam, misuse, pumping, lists' },
      flows: [
        { path: ['bots', 'senders', 'guard', 'gate', 'carriers'], kind: 'fail', n: 3 },
      ],
      pills: [
        { at: 'bots', text: 'fake OTP requests', icon: 'alert', warn: true },
        { at: 'recipients', text: '31 lakh complaints', icon: 'users' },
      ],
      changed: [
        { sign: '+', text: 'Spam and header misuse' },
        { sign: '+', text: 'SMS pumping: bots trigger paid OTPs' },
        { sign: '+', text: 'Dirty lists: no consent, old numbers' },
      ],
      body: ['<b>Spam</b>: promotions to people who never agreed. India logged 31.09 lakh unwanted-communication complaints in 2025, PTI reported from a written reply in Parliament. <b>Header misuse</b>: someone sends phishing under a bank-like header or a stolen template.',
        '<b>SMS pumping</b>: bots fill in a customer’s sign-up form with numbers on costly routes, so every fake request sends a paid OTP. Twilio sells pumping protection as a separate product. <b>Dirty lists</b>: bought or stale numbers, with no consent and many opt-outs.'],
      sources: [
        { title: 'Outlook Business (PTI), complaints about pesky calls and SMS', url: 'https://www.outlookbusiness.com/news/consumers-complain-about-1722-lakh-pesky-calls-sms-till-may-this-year-mos-telecom', date: '24 Jul 2026' },
        { title: 'Twilio, SMS pricing for India', url: 'https://www.twilio.com/en-us/sms/pricing/in', date: 'Nov 2026' },
      ] },

    { title: 'Nothing sends until a person approves it', short: 'Approvals', tag: 'How it works',
      show: ['senders', 'guard', 'gate', 'carriers', 'recipients', 'trai', 'six', 'ops', 'approvals', 'pg'],
      focus: ['ops', 'approvals', 'pg', 'gate'], hot: ['approvals'],
      stats: { threat: 'Header misuse', guard: 'Staff approvals', built: { v: 'Yes', tone: 'good' } },
      flows: [
        { path: ['ops', 'approvals', 'pg'], kind: 'ok', n: 1, once: true },
        { path: ['gate', 'pg'], kind: 'ok', n: 1, once: true, delay: 1.2 },
      ],
      pills: [
        { at: 'approvals', text: 'entity, sender, template', icon: 'check' },
        { at: 'gate', text: 'not approved: refused', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Every entity, sender, template, RCS agent' },
        { sign: '~', text: 'Filed pending, approved by Relay staff' },
        { sign: '~', text: 'The gate refuses anything not approved' },
      ],
      body: ['The first guard is people. Every principal entity, telemarketer mapping, sender, template and RCS agent a customer files waits in an approval queue. A member of Relay staff approves or rejects each one, and the decision is audited.',
        'At send time the gate checks the approvals again, per message: a sender or template that is not approved is refused, so a header cannot be used the moment it is filed.'],
      refs: ['internal/api/operator.go::Server.ApproveRegistrationItem', 'internal/api/operator.go::Server.ApproveSenderItem', 'internal/api/operator.go::Server.ApproveTemplateItem', 'internal/api/rcs_agents.go::Server.ApproveRcsAgent', 'internal/domain/messaging/gate.go::ErrTemplateNotApproved'] },

    { title: 'STOP means stop', short: 'Suppression', tag: 'How it works',
      show: ['senders', 'guard', 'gate', 'carriers', 'recipients', 'trai', 'six', 'ops', 'approvals', 'pg'],
      focus: ['gate', 'pg', 'recipients'], hot: ['pg'],
      stats: { threat: 'Dirty lists', guard: 'Suppressions', built: { v: 'Yes', tone: 'good' } },
      flows: [
        { path: ['gate', 'pg'], kind: 'ok', n: 1, once: true },
        { path: ['gate', 'carriers'], kind: 'fail', n: 1, once: true, delay: 1 },
      ],
      pills: [
        { at: 'pg', text: 'STOP, QUIT, OPTOUT…', icon: 'ban' },
        { at: 'gate', text: 'suppressed: refused', icon: 'x', warn: true },
      ],
      changed: [
        { sign: '+', text: 'A STOP reply suppresses the contact' },
        { sign: '+', text: 'Suppressions checked on every message' },
        { sign: '~', text: 'Only the whole reply counts as STOP' },
      ],
      body: ['A reply of STOP, UNSUBSCRIBE, CANCEL, END, QUIT or OPTOUT suppresses the contact, not just the conversation. Only the whole reply counts: “please don’t stop the offers” is not an opt-out. Customers can also add suppressions themselves.',
        'The gate checks suppressions on every message and refuses a suppressed recipient, by API or campaign. Suppression wins over an older opt-in, because a STOP is usually newer than the opt-in it overrides.'],
      refs: ['internal/store/support.go::IsStopKeyword', 'internal/store/support.go::ReceiveInboundMessage', 'internal/api/audience.go::Server.AddSuppressions', 'internal/domain/messaging/gate.go::ErrSuppressed', 'internal/store/audience.go::ReachableOnChannel'] },

    { title: 'Limits per person and per tenant', short: 'Caps', tag: 'How it works',
      show: ['senders', 'guard', 'gate', 'carriers', 'recipients', 'trai', 'six', 'ops', 'approvals', 'pg', 'redis'],
      focus: ['gate', 'redis', 'pg'], hot: ['redis'],
      stats: { threat: 'Spam volume', guard: 'Frequency and send caps', built: { v: 'Yes', tone: 'good' } },
      flows: [
        { path: ['gate', 'redis'], kind: 'ok', n: 2 },
      ],
      pills: [
        { at: 'redis', text: 'daily ≤ weekly ≤ monthly', icon: 'gauge' },
        { at: 'gate', text: 'daily ceiling per tenant', icon: 'database' },
      ],
      changed: [
        { sign: '+', text: 'Frequency cap per recipient, set by customer' },
        { sign: '+', text: 'Daily ceiling per tenant, set by staff' },
        { sign: '~', text: 'Both refuse; neither moves money' },
      ],
      body: ['A <span class="term">frequency cap</span> limits how often one person hears from a customer: a daily, weekly and monthly limit per channel, each from 1 to 100,000, counted in Redis. The customer sets it, to protect their own reputation.',
        'A <span class="term">send cap</span> is the platform’s: Relay staff set a daily ceiling on a tenant’s volume from the server (<code>operator-admin send-cap</code>). Over it, sends are refused with the same 429 as the rate limit, without naming the number.'],
      refs: ['internal/sending/frequency_cap.go::Service.overFrequencyCap', 'internal/api/frequency_caps.go::validateFrequencyCap', 'cmd/operator-admin/main.go::sendCap', 'internal/api/send_cap.go::Server.admitUnderSendCap'] },

    { title: 'Floods at the front door', short: 'abuseGuard', tag: 'How it works',
      show: ['senders', 'guard', 'gate', 'carriers', 'recipients', 'trai', 'six', 'ops', 'approvals', 'pg', 'redis', 'bots'],
      focus: ['bots', 'senders', 'guard', 'redis'], hot: ['guard'],
      stats: { threat: 'Request floods', guard: 'abuseGuard', built: { v: 'Yes', tone: 'good' } },
      flows: [
        { path: ['senders', 'guard', 'redis'], kind: 'ok', n: 2 },
      ],
      pills: [
        { at: 'guard', text: '15 min → 24 h bans', icon: 'clock' },
        { at: 'redis', text: 'Redis down: let through', icon: 'alert', small: true },
      ],
      changed: [
        { sign: '+', text: 'Limits per address, session and key' },
        { sign: '+', text: 'Addresses banned for longer each time' },
        { sign: '~', text: 'A valid key is refused, never banned' },
      ],
      body: ['<code>abuseGuard</code> counts requests per minute in Redis, per caller address, session and API key. An address over its limit is banned for 15 minutes, then an hour, 4 hours and 24 hours as it returns. Made-up keys count against the address, so guessing keys gets banned.',
        'A valid key is refused when over its limit but never banned: a key is one customer, and a ban would be an outage Relay chose for them. If Redis is down the guard lets requests through.'],
      refs: ['internal/api/abuse_guard.go::Server.abuseGuard', 'internal/api/abuse_guard.go::banLadder', 'internal/api/abuse_guard.go::AbuseLimits'] },

    { title: 'Flag, then suspend', short: 'Suspend', tag: 'How it works',
      show: ['senders', 'guard', 'gate', 'carriers', 'recipients', 'trai', 'six', 'ops', 'approvals', 'pg', 'redis', 'bots'],
      focus: ['ops', 'approvals', 'gate', 'senders'], hot: ['ops'],
      stats: { threat: 'A bad tenant', guard: 'Flag, suspend', built: { v: 'Manual', tone: 'good' } },
      flows: [
        { path: ['ops', 'approvals', 'pg', 'gate'], kind: 'ok', n: 1, once: true },
        { path: ['senders', 'guard', 'gate'], kind: 'fail', n: 2, delay: 1.4 },
      ],
      pills: [
        { at: 'gate', text: 'tenant_suspended', icon: 'ban', warn: true },
        { at: 'ops', text: 'flag → review queue', icon: 'alert' },
      ],
      changed: [
        { sign: '+', text: 'Relay staff flag a tenant for review' },
        { sign: '+', text: 'Suspension stops every send at the gate' },
        { sign: '~', text: 'Suspending clears the flag: it is the decision' },
      ],
      body: ['When something looks wrong, Relay staff flag the tenant; flagged tenants wait in an abuse review queue. Suspending is the decision: it clears the flag and sets the tenant suspended.',
        'The gate’s very first check is the tenant’s status, so a suspended tenant’s next message is refused as <code>tenant_suspended</code>, by API or campaign, before anything else is checked. Reinstating sets it active again. All of this is a person’s decision; nothing flags a tenant automatically.'],
      refs: ['internal/api/operator.go::Server.FlagTenantForAbuse', 'internal/api/operator.go::Server.GetAbuseQueue', 'internal/api/operator.go::Server.SuspendTenant', 'internal/api/operator.go::Server.ReinstateTenant', 'internal/domain/messaging/gate.go::ErrTenantSuspended'] },

    { title: 'What Relay does not do yet', short: 'Gaps', tag: 'Case',
      show: ['senders', 'guard', 'gate', 'carriers', 'recipients', 'trai', 'six', 'ops', 'approvals', 'pg', 'redis', 'bots'],
      focus: ['ops', 'gate', 'guard', 'bots'], hot: ['gate'],
      stats: { threat: 'All four', guard: 'People only', built: { v: 'Partly', tone: 'bad' } },
      flows: [{ path: ['bots', 'senders', 'guard', 'gate', 'carriers'], kind: 'msg', n: 2 }],
      pills: [
        { at: 'ops', text: 'throttle: recorded only', icon: 'gauge', warn: true },
        { at: 'gate', text: 'no content screening', icon: 'search', warn: true },
      ],
      changed: [
        { sign: '-', text: 'No automatic abuse detection' },
        { sign: '-', text: 'Tenant throttle stored, not enforced' },
        { sign: '-', text: 'No SMS sender KYC papers, no screening' },
      ],
      body: ['Today Relay does not detect abuse by itself: a flag is always a person’s call. Relay staff can throttle a tenant to a number of messages a second, but that number is stored and shown, not enforced on the send path.',
        'Relay keeps no KYC documents for SMS senders beyond the DLT fields (RCS brands upload one verification document), and does not screen message content for phishing or scam patterns; it relies on the DLT template match and the link whitelist.',
        'Through <code>POST /v1/messages</code> there is no limit specific to one-time codes; only the general send rate and daily ceiling apply. The Verify API limits codes per phone number, but API keys cannot call it.'],
      refs: ['internal/api/operator.go::Server.ThrottleTenant', 'internal/api/operator.go::Server.FlagTenantForAbuse', 'internal/api/verify.go::Server.CreateVerification', 'internal/api/key_scopes.go::keyRoutes', 'internal/domain/media/purposes.go::PurposeVerificationDocument'] },

    { title: 'A pumping attack, today', short: 'Pumping', tag: 'Case',
      show: ['senders', 'guard', 'gate', 'carriers', 'recipients', 'trai', 'six', 'ops', 'approvals', 'pg', 'redis', 'bots'],
      focus: ['bots', 'senders', 'guard', 'gate', 'carriers'], hot: ['bots'],
      stats: { threat: 'SMS pumping', guard: 'Wallet, send cap', built: { v: 'Partly', tone: 'bad' } },
      flows: [
        { path: ['bots', 'senders', 'guard', 'gate', 'carriers'], kind: 'money', n: 3 },
      ],
      pills: [
        { at: 'bots', text: 'every request valid', icon: 'check' },
        { at: 'gate', text: 'wallet empty: stops', icon: 'wallet', warn: true },
      ],
      changed: [
        { sign: '+', text: 'Bots hit a customer’s sign-up form' },
        { sign: '~', text: 'Each request is a valid, paid OTP send' },
        { sign: '~', text: 'Stops at a send cap, if one is set, or the wallet' },
      ],
      body: ['Bots post thousands of sign-ups to a customer’s website, which calls <code>POST /v1/messages</code> with its real key for each one. Every request is valid: approved sender, approved template, a real number.',
        'What stops it today: the per-key request limit in <code>abuseGuard</code>, the tenant’s send rate (25,000 a second by default, far above any attack), a daily ceiling if Relay staff set one, and finally an empty wallet. Each delivered code is charged, so the customer pays for the attack.'],
      refs: ['internal/api/abuse_guard.go::Server.abuseGuard', 'internal/api/send_ratelimit.go::Server.allowSend', 'internal/platform/config/config.go::SendRatePerSecond', 'internal/api/send_cap.go::Server.admitUnderSendCap', 'internal/domain/messaging/gate.go::ErrInsufficientFunds'] },

    { title: 'People and rules, not yet detection', short: 'Summary', tag: 'Insight',
      show: ['senders', 'guard', 'gate', 'carriers', 'recipients', 'trai', 'six', 'ops', 'approvals', 'pg', 'redis', 'bots'],
      focus: ['guard', 'gate', 'approvals', 'pg', 'redis', 'ops'], hot: ['gate'],
      stats: { threat: 'All four', guard: 'Approvals, gate, caps', built: 'Rules yes, detection no' },
      flows: [
        { path: ['senders', 'guard', 'gate', 'carriers', 'recipients'], kind: 'msg', n: 2 },
        { path: ['ops', 'approvals', 'pg', 'gate'], kind: 'ok', n: 1, delay: 1.2 },
      ],
      pills: [
        { at: 'gate', text: 'checked per message', icon: 'filter' },
        { at: 'ops', text: 'a person decides', icon: 'user' },
      ],
      changed: [
        { sign: '~', text: 'Approvals, suppressions, caps, abuseGuard' },
        { sign: '~', text: 'Flags and suspensions are manual' },
        { sign: '+', text: 'Next: detection and enforced throttles' },
      ],
      body: ['Relay keeps senders honest with rules checked on every message (approvals, suppressions, caps, the link whitelist) and people who flag and suspend. That fits what TRAI holds a telemarketer to: registered senders, consent, traceability.',
        'What it lacks is the automatic part: spotting a pumping pattern or a complaint spike before a carrier does, and enforcing the throttle Relay staff already set. A suspension within 6 hours is the carrier’s clock; Relay’s own reaction time is a person’s.'],
      idea: 'Every guard Relay has today is a rule or a person. The next ones must notice abuse by themselves.',
      refs: ['internal/domain/messaging/gate.go::Check'],
      sources: [{ title: 'TRAI Press Release 119/2026, framework for curbing UCC', url: 'https://trai.gov.in/sites/default/files/2026-09/PR_No119of2026.pdf', date: '18 Sep 2026' }] },
  ],
});
