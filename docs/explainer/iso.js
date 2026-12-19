/* iso.js: an isometric SVG drawing kit for "Relay, explained".
   Pure functions that return SVG markup strings. No DOM, no state, no libraries.
   Colours come only from CSS custom properties so the page can theme them (see CONTRACT.md):
   var(--edge) outlines shapes and draws text/icons on a node's faces, var(--ink) draws
   things on the floor (wires, lane labels, labels under nodes, pill text). */
{
  /* ---------- projection ---------- */
  const TW = 44, TH = 25.4, ZH = 50.8, OX = 500, OY = 110;
  const proj = (gx, gy, gz = 0) => ({ x: OX + (gx - gy) * TW, y: OY + (gx + gy) * TH - (gz || 0) * ZH });
  const P = proj;

  /* ---------- palette handles ---------- */
  const EDGE = 'var(--edge)';
  const INK = 'var(--ink)';
  const SHADE = 'var(--iso-shadow, var(--pop))';
  const MONO = 'var(--mono)';
  const TONES = ['green', 'blue', 'violet', 'orange', 'sand', 'mint', 'rose', 'slate'];
  const tone = (t, dflt) => (TONES.includes(t) ? t : (dflt || 'slate'));
  const tv = (t, face) => `var(--t-${t}-${face})`;

  /* ---------- small helpers ---------- */
  const f = v => Math.round(v * 10) / 10;
  const esc = s => String(s == null ? '' : s)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
  const lines = s => String(s == null ? '' : s).split(/\n|\\n/).map(x => x.trim()).filter(Boolean).slice(0, 2);
  const pd = (pts, close = true) => 'M' + pts.map(p => f(p.x) + ' ' + f(p.y)).join('L') + (close ? 'Z' : '');
  /* A filled polygon. With stroke = fill and a round join, the stroke grows the shape by w/2
     with rounded corners: that is how every block gets its soft, bevelled edges. */
  const shape = (pts, fill, stroke, w, extra = '') =>
    `<path d="${pd(pts)}" fill="${fill}"${stroke ? ` stroke="${stroke}" stroke-width="${f(w)}" stroke-linejoin="round"` : ''}${extra}/>`;
  const add = (p, x, y) => ({ x: p.x + x, y: p.y + y });
  const lerp = (a, b, t) => ({ x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t });
  const CHAR = 0.6; // advance of a monospace glyph, in em

  function hull(pts) {
    const p = pts.slice().sort((a, b) => a.x - b.x || a.y - b.y);
    const cr = (o, a, b) => (a.x - o.x) * (b.y - o.y) - (a.y - o.y) * (b.x - o.x);
    const lo = [], up = [];
    for (const q of p) { while (lo.length >= 2 && cr(lo[lo.length - 2], lo[lo.length - 1], q) <= 0) lo.pop(); lo.push(q); }
    for (let i = p.length - 1; i >= 0; i--) { const q = p[i]; while (up.length >= 2 && cr(up[up.length - 2], up[up.length - 1], q) <= 0) up.pop(); up.push(q); }
    return lo.slice(0, -1).concat(up.slice(0, -1));
  }

  /* flat drop shadow: the footprint swept a little to the lower right */
  function shadow(foot, hot, grow) {
    const v = hot ? { x: 15, y: 11 } : { x: 8, y: 6 };
    const pts = hull(foot.concat(foot.map(p => add(p, v.x, v.y))));
    return `<path class="iso-shadow" d="${pd(pts)}" fill="${SHADE}" stroke="${SHADE}" stroke-width="${f(grow)}" stroke-linejoin="round" opacity="${hot ? 0.13 : 0.16}"/>`;
  }
  const rhombus = (cx, cy, hx, hy, z = 0) => [P(cx - hx, cy - hy, z), P(cx + hx, cy - hy, z), P(cx + hx, cy + hy, z), P(cx - hx, cy + hy, z)];
  const ellipsePts = (c, rx, ry, n = 20) => Array.from({ length: n }, (_, i) => ({ x: c.x + rx * Math.cos(i / n * 2 * Math.PI), y: c.y + ry * Math.sin(i / n * 2 * Math.PI) }));

  /* ---------- icons: 24×24 line drawings, centred on 12,12 ---------- */
  const dot = (x, y, r = 1.25) => `<circle cx="${x}" cy="${y}" r="${r}" fill="currentColor" stroke="none"/>`;
  const ICONS = {
    server: `<rect x="3.5" y="4" width="17" height="7" rx="2"/><rect x="3.5" y="13" width="17" height="7" rx="2"/>${dot(7.5, 7.5)}${dot(7.5, 16.5)}<path d="M11.5 7.5h5.5M11.5 16.5h5.5"/>`,
    globe: `<circle cx="12" cy="12" r="9"/><ellipse cx="12" cy="12" rx="3.8" ry="9"/><path d="M3.3 9h17.4M3.3 15h17.4"/>`,
    lock: `<rect x="4.5" y="10.5" width="15" height="10.5" rx="2.5"/><path d="M8 10.5V7.5a4 4 0 0 1 8 0v3M12 14.5v2.5"/>`,
    key: `<circle cx="7.5" cy="15.5" r="4.5"/><path d="M10.7 12.3 20 3M15.5 7.5l3 3M13 10l2 2"/>`,
    shield: `<path d="M12 2.8 19.5 6v5.3c0 4.6-3.2 8.3-7.5 9.9-4.3-1.6-7.5-5.3-7.5-9.9V6Z"/><path d="m8.7 12.2 2.3 2.3 4.4-4.6"/>`,
    gauge: `<path d="M3.6 17a8.6 8.6 0 1 1 16.8 0"/><path d="m12 15.5 4.2-5.2"/>${dot(12, 15.5, 1.8)}<path d="M6.2 11.3l1.1.7M12 6.7v1.3M17.8 11.3l-1.1.7"/>`,
    clock: `<circle cx="12" cy="12" r="9"/><path d="M12 7v5.2l3.4 2.1"/>`,
    wallet: `<path d="M18.5 7V5.5a1.5 1.5 0 0 0-1.9-1.4L5 7.2"/><rect x="3" y="7" width="18" height="13.5" rx="2.5"/><path d="M21 11.2h-4.3a2 2 0 0 0 0 4H21"/>${dot(16.9, 13.2)}`,
    coin: `<ellipse cx="12" cy="7" rx="7.5" ry="3.2"/><path d="M4.5 7v5c0 1.8 3.4 3.2 7.5 3.2s7.5-1.4 7.5-3.2V7M4.5 12v5c0 1.8 3.4 3.2 7.5 3.2s7.5-1.4 7.5-3.2v-5"/>`,
    database: `<ellipse cx="12" cy="5.5" rx="7.5" ry="3"/><path d="M4.5 5.5v13c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3v-13M4.5 12c0 1.7 3.4 3 7.5 3s7.5-1.3 7.5-3"/>`,
    disk: `<path d="M3.5 14.5 6.3 5.6A2 2 0 0 1 8.2 4.2h7.6a2 2 0 0 1 1.9 1.4l2.8 8.9"/><rect x="3.5" y="14" width="17" height="6.5" rx="2"/>${dot(16.8, 17.25)}<path d="M7 17.25h4.5"/>`,
    antenna: `<path d="M12 11v10M8.5 21h7"/>${dot(12, 9, 1.7)}<path d="M9.2 6.2a4 4 0 0 0 0 5.6M14.8 6.2a4 4 0 0 1 0 5.6M6.4 3.4a8 8 0 0 0 0 11.2M17.6 3.4a8 8 0 0 1 0 11.2"/>`,
    phone: `<rect x="6.5" y="2.5" width="11" height="19" rx="2.6"/><path d="M10.5 18.3h3M10.5 5.3h3"/>`,
    users: `<circle cx="9" cy="8" r="3.4"/><path d="M2.8 20.2a6.2 6.2 0 0 1 12.4 0"/><circle cx="16.8" cy="9.2" r="2.7"/><path d="M16.2 14.1a5 5 0 0 1 5.4 5.4"/>`,
    user: `<circle cx="12" cy="8" r="4"/><path d="M4.5 20.5a7.5 7.5 0 0 1 15 0"/>`,
    check: `<path d="m4.8 12.6 4.6 4.6L19.4 7"/>`,
    x: `<path d="M6.2 6.2 17.8 17.8M17.8 6.2 6.2 17.8"/>`,
    send: `<path d="M21 3 10.2 13.8M21 3l-6.6 18-4.2-7.2L3 9.6Z"/>`,
    inbox: `<path d="M3 13.5h5l1.6 2.8h4.8l1.6-2.8h5"/><path d="M5.6 5.2A2 2 0 0 1 7.5 4h9a2 2 0 0 1 1.9 1.2L21 13.5v5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-5Z"/>`,
    bolt: `<path d="M13.2 2.5 4.8 13.6h6.4l-1 7.9 8.4-11.1h-6.4Z"/>`,
    layers: `<path d="M12 3 21 7.5 12 12 3 7.5Z"/><path d="m3 12 9 4.5 9-4.5M3 16.5 12 21l9-4.5"/>`,
    filter: `<path d="M3.5 4.5h17l-6.6 8v6.2l-3.8 1.9v-8.1Z"/>`,
    receipt: `<path d="M6 2.8h12v18.4l-2-1.4-2 1.4-2-1.4-2 1.4-2-1.4-2 1.4Z"/><path d="M9 8h6M9 11.8h6M9 15.6h3.5"/>`,
    refresh: `<path d="M19.8 10.6A8 8 0 0 0 5.4 7.3M4.2 13.4a8 8 0 0 0 14.4 3.3"/><path d="M5 3v4.5h4.5M19 21v-4.5h-4.5"/>`,
    cpu: `<rect x="6" y="6" width="12" height="12" rx="2.2"/><rect x="9.5" y="9.5" width="5" height="5" rx=".8"/><path d="M9.5 2.5V6M14.5 2.5V6M9.5 18v3.5M14.5 18v3.5M2.5 9.5H6M2.5 14.5H6M18 9.5h3.5M18 14.5h3.5"/>`,
    message: `<path d="M5 4h14a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-7.5L7 20.6V17H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2Z"/><path d="M7.5 9h9M7.5 12.5h5.5"/>`,
    mail: `<rect x="3" y="5" width="18" height="14" rx="2.2"/><path d="m3.8 6.5 8.2 6.3 8.2-6.3"/>`,
    alert: `<path d="M10.3 4.2a2 2 0 0 1 3.4 0l7.6 13.2a2 2 0 0 1-1.7 3H4.4a2 2 0 0 1-1.7-3Z"/><path d="M12 9.5v4.2"/>${dot(12, 16.9, 1.2)}`,
    route: `<circle cx="6" cy="18.5" r="2.4"/><circle cx="18" cy="5.5" r="2.4"/><path d="M8.4 18.5h7.1a3.5 3.5 0 0 0 0-7h-7a3.5 3.5 0 0 1 0-7h7.1"/>`,
    chart: `<path d="M3.5 20.5h17"/><path d="M7 20.5v-6M12 20.5V8M17 20.5v-9" stroke-width="2.6"/>`,
    list: `<path d="M9 6h11M9 12h11M9 18h11"/>${dot(4.5, 6, 1.3)}${dot(4.5, 12, 1.3)}${dot(4.5, 18, 1.3)}`,
    link: `<path d="m10.4 13.6 3.2-3.2"/><path d="m8.6 11.2-2.1 2.1a3.6 3.6 0 0 0 5.1 5.1l2.1-2.1M15.4 12.8l2.1-2.1a3.6 3.6 0 0 0-5.1-5.1l-2.1 2.1"/>`,
    cloud: `<path d="M7 19h10.6a4.4 4.4 0 0 0 .6-8.8A6.2 6.2 0 0 0 6.4 11.6 3.7 3.7 0 0 0 7 19Z"/>`,
    box: `<path d="M12 2.8 20.5 7.3v9.4L12 21.2l-8.5-4.5V7.3Z"/><path d="m3.5 7.3 8.5 4.5 8.5-4.5M12 11.8v9.4"/>`,
    search: `<circle cx="10.5" cy="10.5" r="6.5"/><path d="m15.4 15.4 5.1 5.1"/>`,
    hourglass: `<path d="M6.5 3h11M6.5 21h11M7.5 3c0 5 9 5.5 9 9s-9 4-9 9M16.5 3c0 5-9 5.5-9 9s9 4 9 9"/>`,
    plug: `<path d="M9 2.8v4.6M15 2.8v4.6M6 7.4h12v3.2a6 6 0 0 1-12 0Z"/><path d="M12 16.6v4.6"/>`,
    eye: `<path d="M2.5 12C5 7.2 8.3 5 12 5s7 2.2 9.5 7c-2.5 4.8-5.8 7-9.5 7s-7-2.2-9.5-7Z"/><circle cx="12" cy="12" r="3"/>`,
    ban: `<circle cx="12" cy="12" r="9"/><path d="m5.7 5.7 12.6 12.6"/>`,
    code: `<path d="M8 7 3 12l5 5M16 7l5 5-5 5M13.6 4.6l-3.2 14.8"/>`,
    sparkle: `<path d="M12 3c.8 5.2 3.6 8.2 9 9-5.4.8-8.2 3.8-9 9-.8-5.2-3.6-8.2-9-9 5.4-.8 8.2-3.8 9-9Z"/>`,
    tag: `<path d="M3 12.2V4.5A1.5 1.5 0 0 1 4.5 3h7.7l8.8 8.8-9.2 9.2Z"/>${dot(7.8, 7.8, 1.5)}`,
    building: `<path d="M4.5 21V4.5a1 1 0 0 1 1-1h8.5a1 1 0 0 1 1 1V21M15 9.5h3.5a1 1 0 0 1 1 1V21M2.5 21h19M8 7.5h3.5M8 11.5h3.5M8 15.5h3.5"/>`,
    settings: `<circle cx="12" cy="12" r="3.2"/><path d="M12 2.8v2.6M12 18.6v2.6M2.8 12h2.6M18.6 12h2.6M5.5 5.5l1.8 1.8M16.7 16.7l1.8 1.8M5.5 18.5l1.8-1.8M16.7 7.3l1.8-1.8"/>`,
  };
  /* icon(name, x, y, size, colour = currentColor): stroke stays ~1.9px on screen at any size */
  function icon(name, x, y, size = 24, color = 'currentColor') {
    const body = ICONS[name];
    if (!body) return '';
    const sc = size / 24;
    const target = size >= 22 ? 1.9 : size >= 15 ? 1.7 : 1.45;
    return `<g class="iso-icon" transform="translate(${f(x - size / 2)} ${f(y - size / 2)}) scale(${+sc.toFixed(3)})" style="color:${color}" fill="none" stroke="currentColor" stroke-width="${+(target / sc).toFixed(2)}" stroke-linecap="round" stroke-linejoin="round">${body}</g>`;
  }

  /* ---------- text ---------- */
  const tStyle = (size, weight, fill, extra = '') => `style="font:${weight} ${size}px ${MONO};fill:${fill}${extra}"`;
  /* label set on the paper, under a node: ink with a paper halo so wires and grid don't cut it */
  function under(x, y, label, sub) {
    const ls = lines(label);
    let s = '', yy = y;
    const halo = `;stroke:var(--paper);stroke-width:4px;stroke-linejoin:round;paint-order:stroke`;
    for (const l of ls) { s += `<text x="${f(x)}" y="${f(yy)}" text-anchor="middle" ${tStyle(12.5, 700, INK, halo)}>${esc(l)}</text>`; yy += 15; }
    if (sub) s += `<text x="${f(x)}" y="${f(yy - 1)}" text-anchor="middle" ${tStyle(10.5, 500, 'var(--muted)', halo)}>${esc(sub)}</text>`;
    return `<g class="iso-label">${s}</g>`;
  }
  const textW = (str, fs) => str.length * fs * CHAR;

  /* ---------- the slab: a box with rounded, bevelled edges ---------- */
  /* Painter's order: outline silhouette, right face, left face, top face, then highlights. */
  function slab(cx, cy, hw, hd, z0, h, t, sw, r, o = {}) {
    const z1 = z0 + h;
    const At = P(cx - hw, cy - hd, z1), Bt = P(cx + hw, cy - hd, z1), Ct = P(cx + hw, cy + hd, z1), Dt = P(cx - hw, cy + hd, z1);
    const Bb = P(cx + hw, cy - hd, z0), Cb = P(cx + hw, cy + hd, z0), Db = P(cx - hw, cy + hd, z0);
    const k = TH / TW;
    /* the left face is pulled back along its edges by r so its rounded grow ends on the front edge */
    const back = p => ({ x: p.x - r, y: p.y - r * k });
    let s = '';
    s += shape([At, Bt, Bb, Cb, Db, Dt], EDGE, EDGE, 2 * (r + sw));
    s += shape([Ct, Bt, Bb, Cb], tv(t, 'right'), tv(t, 'right'), 2 * r);
    s += shape([Dt, back(Ct), back(Cb), Db], tv(t, 'left'), tv(t, 'left'), 2 * r);
    s += shape([At, Bt, Ct, Dt], EDGE, EDGE, 2 * (r + sw));
    s += shape([At, Bt, Ct, Dt], tv(t, 'top'), tv(t, 'top'), 2 * r);
    const top = P(cx, cy, z1);
    if (o.gloss !== false) {
      /* light catching the front edge, and a soft sheen along the back of the top face */
      const y1 = Ct.y + r + sw + 2, y2 = Cb.y - 2;
      if (y2 - y1 > 4) s += `<path d="M${f(Ct.x)} ${f(y1)}V${f(y2)}" stroke="${tv(t, 'top')}" stroke-width="2.4" stroke-linecap="round" opacity=".9"/>`;
      if (hw > 0.3 && hd > 0.3) {
        const g = p => lerp(top, p, 0.74);
        s += `<path d="${pd([g(Dt), g(At), g(Bt)], false)}" fill="none" stroke="var(--card)" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" opacity=".55"/>`;
      }
    }
    return { svg: s, At, Bt, Ct, Dt, Bb, Cb, Db, top, foot: rhombus(cx, cy, hw, hd, 0) };
  }
  /* a point on the left (front-left) face: u runs along gx, v up the height */
  const leftFace = (cx, cy, hw, hd, z0, h) => (u, v) => P(cx - hw + u * 2 * hw, cy + hd, z0 + v * h);
  const rightFace = (cx, cy, hw, hd, z0, h) => (u, v) => P(cx + hw, cy + hd - u * 2 * hd, z0 + v * h);

  /* ---------- node kinds ---------- */
  const DEFAULT_TONE = { block: 'green', db: 'blue', disk: 'sand', crowd: 'sand', phone: 'slate', tower: 'slate', server: 'slate' };
  const TOPZ = { db: 1.3, disk: 0.78, crowd: 0.32, phone: 1.45, tower: 0.3, server: 1.6 };
  const topZ = n => (n.kind === 'block' || !TOPZ[n.kind] ? (n.height || 1.1) : (n.kind === 'server' ? (n.height || 1.6) : TOPZ[n.kind]));
  const dims = s => (Array.isArray(s) ? [s[0], s[1]] : [s, s]);

  function kBlock(n, t, sw) {
    const [cx, cy] = n.at;
    const [w, d] = dims(n.size || 2);
    const h = n.height || 1.1;
    const hw = w / 2 - 0.17, hd = d / 2 - 0.17;
    const sl = slab(cx, cy, hw, hd, 0, h, t, sw, 7);
    let body = sl.svg;
    const iconSize = Math.max(18, Math.min(30, 12 + 8 * Math.min(w, d)));
    if (n.icon) body += icon(n.icon, sl.top.x, sl.top.y, iconSize, EDGE);
    /* label across the front edge, centred in the height of the side faces */
    const ls = lines(n.label);
    const side = sl.Cb.y - sl.Ct.y;
    const fs = w < 1.7 ? 12.5 : 14, lh = fs + 2.5;
    const subOn = !!n.sub && side >= ls.length * lh + 26;
    const tot = ls.length * lh + (subOn ? 12 : 0);
    const ym = sl.Ct.y + 7 + (side - 7) / 2 + 2;
    let y = ym - tot / 2 + fs * 0.78;
    for (const l of ls) { body += `<text x="${f(sl.Ct.x)}" y="${f(y)}" text-anchor="middle" ${tStyle(fs, 700, EDGE, ';letter-spacing:-.2px')}>${esc(l)}</text>`; y += lh; }
    if (subOn) body += `<text x="${f(sl.Ct.x)}" y="${f(y - 1)}" text-anchor="middle" ${tStyle(9.5, 500, tv(t, 'ink'), ';opacity:.9')}>${esc(n.sub)}</text>`;
    const below = n.sub && !subOn ? under(sl.Cb.x, P(cx + hw, cy + hd).y + 22, '', n.sub) : '';
    return { foot: sl.foot, grow: 14 + 2 * sw, body, below, hx: hw, hy: hd };
  }

  function kDb(n, t, sw) {
    const [cx, cy] = n.at;
    const R = (n.size || 1.6) / 2 - 0.1;
    const rx = R * 62.23, ry = R * 35.92, H = 1.3 * ZH;
    const b = P(cx, cy, 0), x0 = b.x, yb = b.y, yt = yb - H;
    const L = x0 - rx, Rr = x0 + rx;
    const bodyD = `M${f(L)} ${f(yt)}V${f(yb)}A${f(rx)} ${f(ry)} 0 0 0 ${f(Rr)} ${f(yb)}V${f(yt)}Z`;
    const u = 0.32, uy = ry * Math.sqrt(1 - u * u);
    const shadeD = `M${f(x0 + u * rx)} ${f(yt + uy)}V${f(yb + uy)}A${f(rx)} ${f(ry)} 0 0 0 ${f(Rr)} ${f(yb)}V${f(yt)}A${f(rx)} ${f(ry)} 0 0 1 ${f(x0 + u * rx)} ${f(yt + uy)}Z`;
    let s = '';
    s += `<path d="${bodyD}" fill="${tv(t, 'left')}" stroke="${EDGE}" stroke-width="${sw}" stroke-linejoin="round"/>`;
    s += `<path d="${shadeD}" fill="${tv(t, 'right')}"/>`;
    /* rings: lower halves of ellipses at two heights */
    for (const lv of [0.22, 0.8]) {
      const yk = yt + H * lv;
      s += `<path d="M${f(L)} ${f(yk)}A${f(rx)} ${f(ry)} 0 0 0 ${f(Rr)} ${f(yk)}" fill="none" stroke="${EDGE}" stroke-width="${f(sw * 0.8)}" opacity=".75"/>`;
    }
    /* highlight stripe on the lit side */
    const hx = x0 - rx * 0.66, hyB = yb + ry * Math.sqrt(1 - 0.66 * 0.66);
    s += `<path d="M${f(hx)} ${f(yt + H * 0.22 + ry * 0.75 + 5)}V${f(hyB - 6)}" stroke="var(--card)" stroke-width="3.2" stroke-linecap="round" opacity=".5"/>`;
    s += `<path d="${bodyD}" fill="none" stroke="${EDGE}" stroke-width="${sw}" stroke-linejoin="round"/>`;
    /* lid */
    s += `<ellipse cx="${f(x0)}" cy="${f(yt)}" rx="${f(rx)}" ry="${f(ry)}" fill="${tv(t, 'top')}" stroke="${EDGE}" stroke-width="${sw}"/>`;
    s += `<path d="M${f(x0 - rx * 0.78)} ${f(yt)}A${f(rx * 0.78)} ${f(ry * 0.78)} 0 0 1 ${f(x0 + rx * 0.78)} ${f(yt)}" fill="none" stroke="var(--card)" stroke-width="2" stroke-linecap="round" opacity=".55"/>`;
    if (n.icon) s += icon(n.icon, x0, yt, Math.min(24, ry * 0.95), EDGE);
    /* label on the can if it fits between the rings, else under it */
    const ls = lines(n.label);
    const wMax = Math.max(0, ...ls.map(l => textW(l, 12)));
    let below = '';
    const foot = ellipsePts(b, rx, ry);
    if (wMax <= 2 * rx - 12 && ls.length) {
      const top = yt + ry + H * 0.22, bot = yt + ry + H * 0.8;
      let y = (top + bot) / 2 - (ls.length * 14) / 2 + 10;
      for (const l of ls) { s += `<text x="${f(x0)}" y="${f(y)}" text-anchor="middle" ${tStyle(12, 700, EDGE)}>${esc(l)}</text>`; y += 14; }
      if (n.sub) below = under(x0, yb + ry + 16, '', n.sub);
    } else below = under(x0, yb + ry + 18, n.label, n.sub);
    return { foot, grow: 6 + 2 * sw, body: s, below, hx: R, hy: R };
  }

  function kDisk(n, t, sw) {
    const [cx, cy] = n.at;
    const s0 = (n.size || 1.6);
    const hw = s0 / 2 - 0.2;
    const th = 0.2, gap = 0.09;
    const offs = [[0, 0], [0.07, -0.05], [-0.04, 0.05]];
    let s = '', last;
    offs.forEach(([ox, oy], i) => {
      const z0 = i * (th + gap);
      const sl = slab(cx + ox, cy + oy, hw, hw, z0, th, t, sw, 4, { gloss: i === 2 });
      s += sl.svg;
      /* little record ticks along the front-left face */
      const F = leftFace(cx + ox, cy + oy, hw, hw, z0, th);
      let ticks = '';
      for (let j = 1; j <= 5; j++) { const a = F(j / 6.2 + 0.03, 0.18), c = F(j / 6.2 + 0.03, 0.82); ticks += `M${f(a.x)} ${f(a.y)}L${f(c.x)} ${f(c.y)}`; }
      s += `<path d="${ticks}" stroke="${EDGE}" stroke-width="1.2" stroke-linecap="round" opacity=".4"/>`;
      last = sl;
    });
    if (n.icon) s += icon(n.icon, last.top.x, last.top.y, Math.min(24, 10 + 8 * s0), EDGE);
    const fr = P(cx + hw, cy + hw);
    return { foot: rhombus(cx, cy, hw + 0.04, hw + 0.04), grow: 10 + 2 * sw, body: s, below: under(fr.x, fr.y + 22, n.label, n.sub), hx: hw, hy: hw };
  }

  const BODY_TONES = ['orange', 'blue', 'violet', 'green', 'rose', 'mint', 'sand', 'blue', 'orange', 'violet', 'green', 'rose'];
  function person(x, y, t, sw, i) {
    const w = 7.8, hb = 23;
    const fill = tv(t, i % 3 === 1 ? 'right' : 'left');
    return `<g class="iso-person">`
      + `<ellipse cx="${f(x + 1.5)}" cy="${f(y + 1)}" rx="9.5" ry="3.8" fill="${SHADE}" opacity=".16"/>`
      + `<path d="M${f(x - w)} ${f(y - 2.6)}V${f(y - hb + w)}A${w} ${w} 0 0 1 ${f(x + w)} ${f(y - hb + w)}V${f(y - 2.6)}Q${f(x + w)} ${f(y + 1)} ${f(x + 3)} ${f(y + 1)}H${f(x - 3)}Q${f(x - w)} ${f(y + 1)} ${f(x - w)} ${f(y - 2.6)}Z" fill="${fill}" stroke="${EDGE}" stroke-width="${sw}" stroke-linejoin="round"/>`
      + `<path d="M${f(x - 2.6)} ${f(y - hb + 5)}V${f(y - 5)}" stroke="var(--card)" stroke-width="1.8" stroke-linecap="round" opacity=".45"/>`
      + `<circle cx="${f(x)}" cy="${f(y - hb - 7.8)}" r="7.4" fill="var(--t-sand-top)" stroke="${EDGE}" stroke-width="${sw}"/>`
      + `</g>`;
  }
  function kCrowd(n, t, sw) {
    const [cx, cy] = n.at;
    const [w, d] = dims(n.size || [3, 2]);
    const hw = w / 2 - 0.1, hd = d / 2 - 0.1, H = 0.32;
    const sl = slab(cx, cy, hw, hd, 0, H, t, sw, 8);
    let s = sl.svg;
    const count = Math.max(1, Math.min(60, n.count || 12));
    const cols = Math.max(1, Math.round(Math.sqrt(count * w / d)));
    const rows = Math.ceil(count / cols);
    const ix = Math.max(0, hw - 0.36), iy = Math.max(0, hd - 0.36);
    const sx = cols > 1 ? 2 * ix / (cols - 1) : 0, sy = rows > 1 ? 2 * iy / (rows - 1) : 0;
    const ppl = [];
    for (let i = 0; i < count; i++) {
      const r = Math.floor(i / cols), c = i % cols;
      const inRow = r === rows - 1 ? count - r * cols : cols;
      const pad = (cols - inRow) * sx / 2;
      const jitter = (r % 2 ? 0.22 : -0.22) * sx;
      const gx = cx - ix + pad + c * sx + (cols > 1 ? jitter : 0);
      const gy = cy - iy + r * sy;
      ppl.push({ gx: Math.max(cx - hw + 0.25, Math.min(cx + hw - 0.25, gx)), gy, i });
    }
    ppl.sort((a, b) => (a.gx + a.gy) - (b.gx + b.gy) || a.gx - b.gx);
    for (const p of ppl) { const q = P(p.gx, p.gy, H); s += person(q.x, q.y, BODY_TONES[(p.i * 5) % BODY_TONES.length], sw * 0.86, p.i); }
    const fr = P(cx + hw, cy + hd);
    return { foot: sl.foot, grow: 16 + 2 * sw, body: s, below: under(fr.x, fr.y + 24, n.label, n.sub), hx: hw, hy: hd };
  }

  function kPhone(n, t, sw) {
    const [cx, cy] = n.at;
    const hw = 0.42, hd = 0.09, h = 1.45;
    const sl = slab(cx, cy, hw, hd, 0, h, t, sw, 5, { gloss: false });
    let s = sl.svg;
    const F = leftFace(cx, cy, hw, hd, 0, h);
    const quad = (u1, u2, v1, v2) => [F(u1, v2), F(u2, v2), F(u2, v1), F(u1, v1)];
    /* lit screen with a soft glow */
    s += shape(quad(0.1, 0.9, 0.11, 0.88), tv(t, 'top'), tv(t, 'top'), 8, ' opacity=".6"');
    s += shape(quad(0.1, 0.9, 0.11, 0.88), 'var(--card)', EDGE, 1.4);
    /* two message bubbles */
    s += shape(quad(0.18, 0.66, 0.62, 0.76), 'var(--t-green-top)', EDGE, 1.1);
    s += shape(quad(0.36, 0.82, 0.4, 0.54), 'var(--t-blue-top)', EDGE, 1.1);
    s += shape(quad(0.18, 0.5, 0.2, 0.3), 'var(--t-sand-top)', EDGE, 1.1);
    const a = F(0.4, 0.94), c = F(0.6, 0.94);
    s += `<path d="M${f(a.x)} ${f(a.y)}L${f(c.x)} ${f(c.y)}" stroke="${EDGE}" stroke-width="1.6" stroke-linecap="round"/>`;
    const fr = P(cx + hw, cy + hd);
    return { foot: sl.foot, grow: 10 + 2 * sw, body: s, below: under(P(cx, cy).x, fr.y + 24, n.label, n.sub), hx: hw, hy: 0.3 };
  }

  function kTower(n, t, sw) {
    const [cx, cy] = n.at;
    const sl = slab(cx, cy, 0.46, 0.46, 0, 0.3, t, sw, 5);
    let s = sl.svg;
    const x0 = sl.top.x, y0 = sl.top.y + 2, Hm = 118, top = y0 - Hm;
    const Lp = k => ({ x: x0 - 16 + 12.5 * k, y: y0 - Hm * k });
    const Rp = k => ({ x: x0 + 16 - 12.5 * k, y: y0 - Hm * k });
    /* back leg, braces, front legs */
    s += `<path d="M${f(x0)} ${f(y0 - 8)}V${f(top)}" stroke="${INK}" stroke-width="${f(sw * 0.8)}" opacity=".45" stroke-linecap="round"/>`;
    let br = '';
    const N = 6;
    for (let i = 0; i < N; i++) {
      const a = i / N, b = (i + 1) / N;
      const p1 = i % 2 ? Rp(a) : Lp(a), p2 = i % 2 ? Lp(b) : Rp(b);
      br += `M${f(p1.x)} ${f(p1.y)}L${f(p2.x)} ${f(p2.y)}`;
      const l = Lp(b), r = Rp(b);
      br += `M${f(l.x)} ${f(l.y)}L${f(r.x)} ${f(r.y)}`;
    }
    s += `<path d="${br}" stroke="${INK}" stroke-width="1.35" stroke-linecap="round"/>`;
    s += `<path d="M${f(Lp(0).x)} ${f(Lp(0).y)}L${f(Lp(1).x)} ${f(Lp(1).y)}M${f(Rp(0).x)} ${f(Rp(0).y)}L${f(Rp(1).x)} ${f(Rp(1).y)}" stroke="${INK}" stroke-width="${f(sw + 0.7)}" stroke-linecap="round"/>`;
    /* sector panels near the top */
    const panel = (x, y, fill) => `<rect x="${f(x - 3.4)}" y="${f(y)}" width="6.8" height="19" rx="2.4" fill="${fill}" stroke="${EDGE}" stroke-width="1.4"/>`;
    s += panel(x0, top + 12, tv(t, 'right'));
    s += panel(x0 - 9.5, top + 15, tv(t, 'top'));
    s += panel(x0 + 9.5, top + 15, tv(t, 'left'));
    /* mast, beacon, signal */
    const by = top - 15;
    s += `<path d="M${f(x0)} ${f(top + 2)}V${f(by + 3)}" stroke="${INK}" stroke-width="${f(sw + 0.3)}" stroke-linecap="round"/>`;
    s += `<circle cx="${f(x0)}" cy="${f(by)}" r="4" fill="var(--pk-msg)" stroke="${EDGE}" stroke-width="1.4"/>`;
    let arcs = '';
    for (const rr of [9, 15]) {
      const dx = rr * Math.cos(0.7), dy = rr * Math.sin(0.7);
      arcs += `M${f(x0 - dx)} ${f(by - dy)}A${rr} ${rr} 0 0 0 ${f(x0 - dx)} ${f(by + dy)}M${f(x0 + dx)} ${f(by - dy)}A${rr} ${rr} 0 0 1 ${f(x0 + dx)} ${f(by + dy)}`;
    }
    s += `<path d="${arcs}" fill="none" stroke="${INK}" stroke-width="1.7" stroke-linecap="round"/>`;
    const fr = P(cx + 0.46, cy + 0.46);
    return { foot: sl.foot, grow: 10 + 2 * sw, body: s, below: under(fr.x, fr.y + 22, n.label, n.sub), hx: 0.46, hy: 0.46 };
  }

  function kServer(n, t, sw) {
    const [cx, cy] = n.at;
    const [w, d] = dims(n.size || 0.92);
    const hw = w / 2, hd = d / 2, h = n.height || 1.6;
    const sl = slab(cx, cy, hw, hd, 0, h, t, sw, 5);
    let s = sl.svg;
    const F = leftFace(cx, cy, hw, hd, 0, h), G = rightFace(cx, cy, hw, hd, 0, h);
    const seg = (a, b) => `M${f(a.x)} ${f(a.y)}L${f(b.x)} ${f(b.y)}`;
    let sep = '', slots = '', leds = '', vents = '';
    const U = 4;
    for (let k = 1; k < U; k++) sep += seg(F(0.05, k / U), F(0.93, k / U));
    for (let k = 0; k < U; k++) {
      const vm = (k + 0.5) / U;
      const l = F(0.17, vm);
      leds += `<circle cx="${f(l.x)}" cy="${f(l.y)}" r="2.3" fill="${k === 1 ? 'var(--pk-msg)' : 'var(--pk-ok)'}" stroke="${EDGE}" stroke-width="1"/>`;
      slots += seg(F(0.34, vm), F(0.84, vm));
    }
    for (const v of [0.86, 0.79, 0.72]) vents += seg(G(0.3, v), G(0.72, v));
    s += `<path d="${sep}" stroke="${EDGE}" stroke-width="1.2" opacity=".5"/>`;
    s += `<path d="${slots}" stroke="${EDGE}" stroke-width="1.9" stroke-linecap="round" opacity=".75"/>`;
    s += `<path d="${vents}" stroke="${EDGE}" stroke-width="1.3" stroke-linecap="round" opacity=".45"/>`;
    s += leds;
    if (n.icon) s += icon(n.icon, sl.top.x, sl.top.y, 17, EDGE);
    const fr = P(cx + hw, cy + hd);
    return { foot: sl.foot, grow: 10 + 2 * sw, body: s, below: under(fr.x, fr.y + 22, n.label, n.sub), hx: hw, hy: hd };
  }

  const KINDS = { block: kBlock, db: kDb, disk: kDisk, crowd: kCrowd, phone: kPhone, tower: kTower, server: kServer };

  /* ---------- public: node ---------- */
  function node(n, state) {
    state = state || {};
    const kind = KINDS[n.kind] ? n.kind : 'block';
    const hot = !!state.hot, dim = !!state.dim && !hot;
    const t = tone(n.tone, DEFAULT_TONE[kind]);
    const sw = hot ? 3 : 2;
    const k = KINDS[kind](n, t, sw);
    const cls = `iso-node iso-${kind}${dim ? ' is-dim' : ''}${hot ? ' is-hot' : ''}${state.focus ? ' is-focus' : ''}`;
    const style = `transition:opacity .4s ease,filter .4s ease${dim ? ';opacity:.3;filter:saturate(.3)' : ''}`;
    let s = `<g class="${cls}" data-id="${esc(n.id)}" style="${style}">`;
    if (hot) {
      const [cx, cy] = n.at;
      const halo = rhombus(cx, cy, k.hx + 0.32, k.hy + 0.32);
      s += shape(halo, tv(t, 'top'), tv(t, 'top'), 16, ' style="opacity:var(--iso-halo, .75)"');
      s += `<path d="${pd(halo)}" fill="none" stroke="${tv(t, 'ink')}" stroke-width="1.5" stroke-dasharray="5 5" stroke-linejoin="round" opacity=".7"/>`;
    }
    s += shadow(k.foot, hot, k.grow);
    s += `<g class="iso-lift" style="transform:translateY(${hot ? -5 : 0}px);transition:transform .45s cubic-bezier(.3,1.5,.5,1)">${k.body}</g>`;
    s += k.below || '';
    return s + '</g>';
  }

  /* ---------- public: anchor ---------- */
  function anchor(n, side = 'top') {
    const [cx, cy] = n.at;
    if (side === 'base') return P(cx, cy, 0);
    const z = topZ(n);
    return P(cx, cy, side === 'mid' ? z / 2 : z);
  }

  /* ---------- public: floor ---------- */
  function floor() {
    let d = '';
    for (let k = -9; k <= 18; k++) {
      const a = P(k, -9), b = P(k, 18), c = P(-9, k), e = P(18, k);
      d += `M${f(a.x)} ${f(a.y)}L${f(b.x)} ${f(b.y)}M${f(c.x)} ${f(c.y)}L${f(e.x)} ${f(e.y)}`;
    }
    return `<g class="iso-floor"><path d="${d}" fill="none" stroke="var(--grid)" stroke-width="1"/></g>`;
  }

  /* ---------- public: wires ---------- */
  const toScreen = p => (Array.isArray(p) ? P(p[0], p[1], p[2] || 0) : { x: p.x, y: p.y });
  function roundedD(s, rad = 10) {
    if (!s.length) return '';
    let d = `M${f(s[0].x)} ${f(s[0].y)}`;
    for (let i = 1; i < s.length - 1; i++) {
      const a = s[i - 1], c = s[i], b = s[i + 1];
      const l1 = Math.hypot(c.x - a.x, c.y - a.y), l2 = Math.hypot(b.x - c.x, b.y - c.y);
      const r = Math.min(rad, l1 / 2, l2 / 2);
      if (!l1 || !l2) continue;
      const p1 = { x: c.x - (c.x - a.x) / l1 * r, y: c.y - (c.y - a.y) / l1 * r };
      const p2 = { x: c.x + (b.x - c.x) / l2 * r, y: c.y + (b.y - c.y) / l2 * r };
      d += `L${f(p1.x)} ${f(p1.y)}Q${f(c.x)} ${f(c.y)} ${f(p2.x)} ${f(p2.y)}`;
    }
    if (s.length > 1) d += `L${f(s[s.length - 1].x)} ${f(s[s.length - 1].y)}`;
    return d;
  }
  const wireD = points => roundedD(points.map(toScreen));
  function wire(points, opts = {}) {
    let s = points.map(toScreen);
    if (s.length < 2) return '';
    /* opts.trim = px (or [start, end]): stop short of the anchors, e.g. at a node's edge */
    const [t0, t1] = Array.isArray(opts.trim) ? opts.trim : [opts.trim || 0, opts.trim || 0];
    const cut = (pts, px) => {
      if (!px) return pts;
      const e = pts[pts.length - 1], p = pts[pts.length - 2];
      const L = Math.hypot(e.x - p.x, e.y - p.y);
      if (L <= px + 2) return pts;
      return pts.slice(0, -1).concat({ x: e.x - (e.x - p.x) / L * px, y: e.y - (e.y - p.y) / L * px });
    };
    s = cut(cut(s.slice().reverse(), t0).reverse(), t1);
    const w = opts.hot ? 2.75 : 2;
    const color = opts.tone ? tv(tone(opts.tone), 'ink') : INK;
    let line = s.slice(), head = '';
    if (opts.arrow) {
      const e = s[s.length - 1], p = s[s.length - 2];
      const L = Math.hypot(e.x - p.x, e.y - p.y) || 1, ux = (e.x - p.x) / L, uy = (e.y - p.y) / L;
      const AL = 11, AW = 5.5;
      line[line.length - 1] = { x: e.x - ux * (AL - 2), y: e.y - uy * (AL - 2) };
      const b = { x: e.x - ux * AL, y: e.y - uy * AL };
      head = `<path d="${pd([e, { x: b.x - uy * AW, y: b.y + ux * AW }, { x: b.x + uy * AW, y: b.y - ux * AW }])}" fill="${color}" stroke="${color}" stroke-width="1.4" stroke-linejoin="round"/>`;
    }
    const d = roundedD(line);
    const dash = opts.dash ? ` stroke-dasharray="${typeof opts.dash === 'string' ? opts.dash : '6 6'}"` : '';
    return `<g class="iso-wire"${opts.dim ? ' opacity=".3"' : ''}>`
      + `<path d="${d}" fill="none" stroke="var(--paper)" stroke-width="${w + 4}" stroke-linecap="round" stroke-linejoin="round" opacity=".85"/>`
      + `<path${opts.id ? ` id="${esc(opts.id)}"` : ''} d="${d}" fill="none" stroke="${color}" stroke-width="${w}" stroke-linecap="round" stroke-linejoin="round"${dash}/>`
      + head + `</g>`;
  }

  /* ---------- public: lanes ---------- */
  function lane(from, to, label, opts = {}) {
    const [ax, ay] = from, [bx, by] = to;
    const dx = bx - ax, dy = by - ay, L = Math.hypot(dx, dy) || 1;
    let ux = dx / L, uy = dy / L;
    const hw = (opts.width || 0.9) / 2;
    const px = -uy, py = ux;
    const c = [P(ax + px * hw, ay + py * hw), P(bx + px * hw, by + py * hw), P(bx - px * hw, by - py * hw), P(ax - px * hw, ay - py * hw)];
    const t = opts.tone ? tone(opts.tone) : null;
    let s = `<g class="iso-lane"${opts.id ? ` data-id="${esc(opts.id)}"` : ''}${opts.dim ? ' opacity=".3"' : ''}>`;
    s += shape(c, t ? tv(t, 'top') : INK, t ? tv(t, 'top') : INK, 8, ` ${t ? 'style="opacity:var(--iso-lane-fill, .7)"' : 'opacity=".05"'}`);
    s += `<path d="${pd(c)}" fill="none" stroke="${INK}" stroke-width="${opts.hot ? 2 : 1.5}" stroke-dasharray="6 5" stroke-linejoin="round" stroke-linecap="round" opacity="${opts.hot ? 0.85 : 0.6}"/>`;
    if (label) {
      /* lay the text flat on the floor, reading along the strip and never upside down */
      const scr = (gx, gy) => ({ x: (gx - gy) * TW / ZH, y: (gx + gy) * TH / ZH });
      let D = scr(ux, uy);
      if (D.x < -1e-6 || (Math.abs(D.x) < 1e-6 && D.y > 0)) { ux = -ux; uy = -uy; D = scr(ux, uy); }
      let Pv = scr(-uy, ux);
      if (D.x * Pv.y - D.y * Pv.x < 0) Pv = scr(uy, -ux);
      const m = P((ax + bx) / 2, (ay + by) / 2);
      const txt = String(label).toUpperCase();
      const fs = 11.5, maxW = L * ZH - 14;
      const fit = textW(txt, fs) + txt.length * 2 > maxW ? ` textLength="${f(maxW)}" lengthAdjust="spacingAndGlyphs"` : '';
      s += `<text transform="matrix(${+D.x.toFixed(4)} ${+D.y.toFixed(4)} ${+Pv.x.toFixed(4)} ${+Pv.y.toFixed(4)} ${f(m.x)} ${f(m.y)})" x="0" y="0" dy=".36em" text-anchor="middle"${fit} ${tStyle(fs, 700, INK, ';letter-spacing:2px;opacity:.78')}>${esc(txt)}</text>`;
    }
    return s + '</g>';
  }

  /* ---------- public: pills ---------- */
  function pill(x, y, text, opts = {}) {
    const small = !!opts.small;
    const fs = small ? 10.5 : 12.5, H = small ? 20 : 26, padX = small ? 8 : 11;
    const ic = opts.icon || (opts.warn ? 'alert' : null);
    const is = small ? 12 : 15, gap = small ? 4 : 6;
    const str = String(text == null ? '' : text);
    const tw = textW(str, fs);
    const W = padX * 2 + tw + (ic && ICONS[ic] ? is + gap : 0);
    const x0 = opts.anchor === 'start' ? x : x - W / 2, y0 = y - H / 2;
    const toned = !!(opts.warn || opts.tone);
    const fill = opts.warn ? tv('rose', 'top') : opts.tone ? tv(tone(opts.tone), 'top') : 'var(--card)';
    const fg = toned ? EDGE : INK;
    let s = `<g class="iso-pill${opts.warn ? ' is-warn' : ''}">`;
    s += `<rect x="${f(x0 + 1.5)}" y="${f(y0 + 2.5)}" width="${f(W)}" height="${H}" rx="${H / 2}" fill="var(--pop)"/>`;
    s += `<rect x="${f(x0)}" y="${f(y0)}" width="${f(W)}" height="${H}" rx="${H / 2}" fill="${fill}" stroke="${toned ? EDGE : INK}" stroke-width="1.5"/>`;
    let tx = x0 + padX;
    if (ic && ICONS[ic]) { s += icon(ic, tx + is / 2, y, is, fg); tx += is + gap; }
    s += `<text x="${f(tx)}" y="${f(y)}" dy=".35em" textLength="${f(tw)}" lengthAdjust="spacing" ${tStyle(fs, 700, fg)}>${esc(str)}</text>`;
    return s + '</g>';
  }

  window.ISO = {
    proj, floor, node, anchor, wire, wireD, lane, pill, icon,
    icons: Object.keys(ICONS),
    tones: TONES.slice(),
    kinds: Object.keys(KINDS),
    depth: n => n.at[0] + n.at[1],
    esc,
  };
}
