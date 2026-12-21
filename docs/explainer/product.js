/* SMSBE architecture: everything product-specific the engine shows outside the lessons.
 * The home page (headline, intro, key facts, the lesson whose scene is the hero, footer) and the
 * screen explorer (its tabs, and the little request-path world each call is drawn in).
 * Another product gets its own copy of this file; app.js stays the same. */
window.RELAY_PRODUCT = {
  brand: 'SMSBE <b>architecture</b>',
  storeKey: 'smsbe-arch',
  home: {
    title: 'How Relay sends a message, and proves it arrived',
    intro: 'Relay is the multi-tenant messaging backend in this repository: SMS over operator SMPP binds, RCS through five vendors, and WhatsApp and email behind the same API (simulated only, today). Each lesson follows real messages through the real code, one hop at a time, and names the code behind every step.',
    heroLesson: 'at-a-glance',
    facts: [
      { value: '22,280', label: 'messages a second, ten campaigns on a 2-CPU copy of production against a simulated operator (merged code); 1 crore RCS sustained at 2,257/s on a Hostinger-sized twin' },
      { value: '1', label: 'Go process: the API, the send pipeline, the binds and every worker' },
      { value: '4', label: 'places data lives: Postgres, ClickHouse, Redis and disk' },
      { value: 'Delivered', label: 'is the only outcome that keeps the money; the lessons show where that can slip' },
    ],
    footer: 'Every code reference and pinned constant on these pages is checked against the repository by <code>docs/explainer/explainer_test.go</code>, which runs in <code>go test ./...</code> before every deploy.',
  },
  screens: {
    // menus.js sides: key, long name, short name on the switch
    sides: [['tenant', 'Customer app', 'Customer'], ['operator', 'Operator console', 'Operator'], ['api', 'API & callbacks', 'API']],
    // the first word of an op's "stores" entry → the node it lights
    storeNodes: { Postgres: 'pg', ClickHouse: 'ch', Redis: 'redis', Disk: 'disk', Carrier: 'carrier' },
    // the world a call is drawn in; must have nodes 'who', 'edge' (the front door) and 'api'
    scene(side) {
      const who = side === 'api'
        ? { id: 'who', kind: 'server', at: [0.2, 6.7], tone: 'slate', icon: 'key', label: 'Customer\nserver', sub: 'API key' }
        : { id: 'who', kind: 'crowd', at: [0.2, 6.7], size: [2.6, 2], count: 8, tone: side === 'operator' ? 'slate' : 'mint', label: side === 'operator' ? 'Operators' : 'Customers', sub: side === 'operator' ? 'operator console' : 'dashboard' };
      return { label: 'Request path', top: 30, nodes: [
        who,
        { id: 'edge', kind: 'block', at: [0.9, 4.4], tone: 'sand', icon: 'shield', label: 'nginx', sub: 'TLS :443', size: 1.7, height: .9 },
        { id: 'api', kind: 'block', at: [3.2, 2], tone: 'blue', icon: 'cpu', label: 'control-api', sub: 'handler', size: 2 },
        { id: 'pg', kind: 'db', at: [3.7, 9.3], tone: 'violet', icon: 'database', label: 'Postgres' },
        { id: 'ch', kind: 'db', at: [5.6, 7.4], tone: 'orange', icon: 'layers', label: 'ClickHouse' },
        { id: 'redis', kind: 'db', at: [7.5, 5.5], tone: 'rose', icon: 'gauge', label: 'Redis' },
        { id: 'disk', kind: 'disk', at: [9.4, 3.6], tone: 'sand', icon: 'disk', label: 'Disk' },
        { id: 'carrier', kind: 'tower', at: [11, 1.7], tone: 'orange', icon: 'antenna', label: 'Carrier' },
      ], wires: [
        { from: 'who', to: 'edge' }, { from: 'edge', to: 'api' },
        ...['pg', 'ch', 'redis', 'disk', 'carrier'].map(t => ({ from: 'api', to: t, dash: true })),
      ] };
    },
  },
};
