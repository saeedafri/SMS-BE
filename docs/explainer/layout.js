/* SMSBE architecture: screen-space layout, shared by the page (app.js) and the lint (lint.mjs).
 *
 * Everything here is measured on the screen, from what iso.js actually draws: a node's outline is
 * the convex hull of its shapes, its labels are the boxes of its text. That is what lets the lint
 * promise "nothing overlaps" for exactly what a reader sees, and lets the page put each callout
 * where nothing else is.
 *
 * Pure functions over window.ISO; no DOM.
 */
{
const ISO = window.ISO;
const CHAR = 0.6;          // advance of a monospace glyph, in em (matches iso.js)
const GAP = 6;             // minimum clear space between two things, in px

/* ---------- small geometry ---------- */
function hull(pts) {
  const p = pts.slice().sort((a, b) => a.x - b.x || a.y - b.y);
  if (p.length < 3) return p;
  const cr = (o, a, b) => (a.x - o.x) * (b.y - o.y) - (a.y - o.y) * (b.x - o.x);
  const lo = [], up = [];
  for (const q of p) { while (lo.length >= 2 && cr(lo[lo.length - 2], lo[lo.length - 1], q) <= 0) lo.pop(); lo.push(q); }
  for (let i = p.length - 1; i >= 0; i--) { const q = p[i]; while (up.length >= 2 && cr(up[up.length - 2], up[up.length - 1], q) <= 0) up.pop(); up.push(q); }
  return lo.slice(0, -1).concat(up.slice(0, -1));
}
const rectPoly = r => [{ x: r.x0, y: r.y0 }, { x: r.x1, y: r.y0 }, { x: r.x1, y: r.y1 }, { x: r.x0, y: r.y1 }];
function axes(poly) {
  const out = [];
  for (let i = 0; i < poly.length; i++) {
    const a = poly[i], b = poly[(i + 1) % poly.length], dx = b.x - a.x, dy = b.y - a.y, l = Math.hypot(dx, dy);
    if (l > 1e-6) out.push({ x: -dy / l, y: dx / l });
  }
  return out;
}
/* Separation between two convex polygons (negative when they overlap). */
function separation(A, B) {
  let best = -Infinity;
  for (const ax of [...axes(A), ...axes(B)]) {
    let a0 = Infinity, a1 = -Infinity, b0 = Infinity, b1 = -Infinity;
    for (const p of A) { const d = p.x * ax.x + p.y * ax.y; a0 = Math.min(a0, d); a1 = Math.max(a1, d); }
    for (const p of B) { const d = p.x * ax.x + p.y * ax.y; b0 = Math.min(b0, d); b1 = Math.max(b1, d); }
    best = Math.max(best, b0 - a1, a0 - b1);
  }
  return best;
}
const clash = (A, B, gap = GAP) => separation(A, B) < gap;
const boxOf = pts => pts.reduce((r, p) => ({ x0: Math.min(r.x0, p.x), y0: Math.min(r.y0, p.y), x1: Math.max(r.x1, p.x), y1: Math.max(r.y1, p.y) }), { x0: Infinity, y0: Infinity, x1: -Infinity, y1: -Infinity });

/* ---------- reading iso.js output ---------- */
function pathPoints(d) {
  const pts = [], tok = d.match(/[A-Za-z]|-?\d*\.?\d+(?:e-?\d+)?/g) || [];
  let i = 0, cmd = '', x = 0, y = 0;
  const num = () => +tok[i++];
  while (i < tok.length) {
    if (/[A-Za-z]/.test(tok[i])) cmd = tok[i++];
    switch (cmd) {
      case 'M': case 'L': x = num(); y = num(); pts.push({ x, y }); break;
      case 'H': x = num(); pts.push({ x, y }); break;
      case 'V': y = num(); pts.push({ x, y }); break;
      case 'Q': { const cx = num(), cy = num(); x = num(); y = num(); pts.push({ x: cx, y: cy }, { x, y }); break; }
      case 'C': { const c1 = { x: num(), y: num() }, c2 = { x: num(), y: num() }; x = num(); y = num(); pts.push(c1, c2, { x, y }); break; }
      case 'A': { const rx = num(), ry = num(); num(); num(); num(); x = num(); y = num(); pts.push({ x, y }, { x: x - rx, y: y - ry }, { x: x + rx, y: y + ry }); break; }
      case 'Z': case 'z': break;
      default: i++; // relative commands only appear inside icons, which are stripped before this
    }
  }
  return pts;
}
const attr = (s, a) => { const m = s.match(new RegExp(`\\s${a}="([^"]*)"`)); return m ? m[1] : null; };
function textBoxes(svg) {
  const out = [];
  for (const m of svg.matchAll(/<text\b([^>]*)>([^<]*)<\/text>/g)) {
    const a = ' ' + m[1], txt = m[2].replace(/&[a-z#0-9]+;/g, 'x');
    if (/transform=/.test(a)) continue; // lane labels: covered by the lane's own strip
    const fs = +(a.match(/font:\s*\d+\s+([\d.]+)px/) || [])[1] || 12;
    const x = +attr(a, 'x'), y = +attr(a, 'y'), w = +attr(a, 'textLength') || txt.length * fs * CHAR;
    const anchor = attr(a, 'text-anchor') || 'start', dy = /dy="\.3\d?em"/.test(a) ? fs * 0.35 : 0;
    const x0 = anchor === 'middle' ? x - w / 2 : anchor === 'end' ? x - w : x;
    out.push({ x0: x0 - 1, x1: x0 + w + 1, y0: y + dy - fs * 0.82, y1: y + dy + fs * 0.24, text: m[2] });
  }
  return out;
}
const cache = new Map();
/* A node as the screen sees it: its outline (sil) and its label boxes (texts). */
function geom(n) {
  const key = JSON.stringify([n.kind, n.at, n.size, n.height, n.label, n.sub, n.count, n.icon]);
  if (cache.has(key)) return cache.get(key);
  let svg = ISO.node(n, {});
  const texts = textBoxes(svg);
  svg = svg.replace(/<g class="iso-icon"[\s\S]*?<\/g>/g, '').replace(/<g class="iso-label">[\s\S]*?<\/g>/g, '').replace(/<text\b[\s\S]*?<\/text>/g, '')
    .replace(/<path class="iso-shadow"[^>]*>/g, '').replace(/<ellipse[^>]*opacity="\.16"[^>]*>/g, '');
  const pts = [];
  for (const m of svg.matchAll(/\sd="([^"]+)"/g)) pts.push(...pathPoints(m[1]));
  for (const m of svg.matchAll(/<circle\b([^>]*)>/g)) { const cx = +attr(m[1], 'cx'), cy = +attr(m[1], 'cy'), r = +attr(m[1], 'r'); pts.push({ x: cx - r, y: cy - r }, { x: cx + r, y: cy + r }, { x: cx - r, y: cy + r }, { x: cx + r, y: cy - r }); }
  for (const m of svg.matchAll(/<ellipse\b([^>]*)>/g)) { const cx = +attr(m[1], 'cx'), cy = +attr(m[1], 'cy'), rx = +attr(m[1], 'rx'), ry = +attr(m[1], 'ry'); for (let k = 0; k < 12; k++) pts.push({ x: cx + rx * Math.cos(k * Math.PI / 6), y: cy + ry * Math.sin(k * Math.PI / 6) }); }
  for (const m of svg.matchAll(/<rect\b([^>]*)>/g)) { const x = +attr(m[1], 'x'), y = +attr(m[1], 'y'), w = +attr(m[1], 'width'), h = +attr(m[1], 'height'); pts.push({ x, y }, { x: x + w, y: y + h }); }
  const g = { id: n.id, sil: hull(pts.filter(p => isFinite(p.x) && isFinite(p.y))), texts, top: ISO.anchor(n, 'top'), base: ISO.anchor(n, 'base') };
  g.box = boxOf(g.sil);
  cache.set(key, g);
  return g;
}
function laneGeom(l) {
  const svg = ISO.lane(l.from, l.to, l.label);
  const pts = []; for (const m of svg.matchAll(/\sd="([^"]+)"/g)) pts.push(...pathPoints(m[1]));
  return { id: l.id, sil: hull(pts), label: l.label };
}
function pillGeom(x, y, p) {
  const svg = ISO.pill(x, y, p.text, { icon: p.icon, tone: p.tone, warn: p.warn, small: p.small });
  const m = svg.match(/<rect x="([-\d.]+)" y="([-\d.]+)" width="([\d.]+)" height="([\d.]+)"[^>]*stroke-width/);
  const r = m ? { x0: +m[1], y0: +m[2], x1: +m[1] + +m[3] + 1.5, y1: +m[2] + +m[4] + 2.5 } : { x0: x - 40, y0: y - 12, x1: x + 40, y1: y + 12 };
  return { ...r, w: r.x1 - r.x0, h: r.y1 - r.y0 };
}

/* ---------- the camera ---------- */
function fit(scene) {
  let b = { x0: Infinity, y0: Infinity, x1: -Infinity, y1: -Infinity };
  const grow = r => { b = { x0: Math.min(b.x0, r.x0), y0: Math.min(b.y0, r.y0), x1: Math.max(b.x1, r.x1), y1: Math.max(b.y1, r.y1) }; };
  for (const n of scene.nodes) { const g = geom(n); grow(g.box); g.texts.forEach(grow); grow({ x0: g.box.x0, y0: g.box.y0 - 40, x1: g.box.x1, y1: g.box.y0 }); }
  for (const l of scene.lanes || []) grow(boxOf(laneGeom(l).sil));
  // wire bends too, or a wire routed round the edge of the floor runs off the stage
  for (const w of scene.wires || []) for (const v of w.via || []) { const q = ISO.proj(v[0], v[1]); grow({ x0: q.x, y0: q.y, x1: q.x, y1: q.y }); }
  const pad = 18;
  let x = b.x0 - pad, y = b.y0 - pad - (scene.top ?? 64), w = b.x1 - b.x0 + pad * 2, h = b.y1 - y + pad;
  const want = scene.aspect || 1000 / 640;
  if (w / h < want) { const nw = h * want; x -= (nw - w) / 2; w = nw; } else { const nh = w / want; y -= (nh - h) / 2; h = nh; }
  return { x, y, w, h };
}

/* ---------- one step, on screen ---------- */
function shownIn(scene, step) {
  const show = step.show ? new Set(step.show) : null;
  return {
    nodes: scene.nodes.filter(n => !show || show.has(n.id)),
    lanes: (scene.lanes || []).filter(l => !show || show.has(l.id)),
  };
}
/* Where each pill goes: above its node if that spot is clear, else the nearest clear spot around
 * it, never over a node, a label, a lane or another pill, and always inside the camera. */
/* The wires drawn in a step, as screen segments. */
function wireSegs(scene, nodes) {
  const byId = Object.fromEntries(scene.nodes.map(n => [n.id, n])), shown = new Set(nodes.map(n => n.id)), out = [];
  for (const w of scene.wires || []) {
    if (!shown.has(w.from) || !shown.has(w.to)) continue;
    const pts = [ISO.anchor(byId[w.from], 'base'), ...(w.via || []).map(p => ISO.proj(p[0], p[1])), ISO.anchor(byId[w.to], 'base')];
    for (let k = 1; k < pts.length; k++) out.push({ w, seg: [pts[k - 1], pts[k]] });
  }
  return out;
}
/* The share of the stage's height the stat cards cover (about 62 px of a 540 px stage, with room
 * for narrower windows). */
const HUD_SHARE = 0.14;
function place(scene, step, vb) {
  const { nodes, lanes } = shownIn(scene, step);
  const gs = nodes.map(geom);
  const blocks = [...gs.map(g => g.sil), ...gs.flatMap(g => g.texts.map(rectPoly)), ...lanes.map(l => laneGeom(l).sil), ...wireSegs(scene, nodes).map(x => x.seg)];
  const byId = Object.fromEntries(scene.nodes.map(n => [n.id, n]));
  const out = [];
  // The stat cards and the replay controls cover the top strip of the stage: no pill there.
  const hud = vb.y + Math.max(scene.top ?? 64, vb.h * HUD_SHARE);
  const free = r => r.x0 >= vb.x + 4 && r.x1 <= vb.x + vb.w - 4 && r.y0 >= hud && r.y1 <= vb.y + vb.h - 4
    && blocks.every(p => !clash(rectPoly(r), p, 4)) && out.every(o => !clash(rectPoly(r), rectPoly(o.rect), 4));
  for (const p of step.pills || []) {
    let tries;
    if (Array.isArray(p.at)) { const q = ISO.proj(p.at[0], p.at[1], p.at[2] || 0); tries = [q]; }
    else {
      const n = byId[p.at]; if (!n) continue;
      const g = geom(n), cx = (g.box.x0 + g.box.x1) / 2, w = pillGeom(0, 0, p).w;
      tries = [
        { x: cx, y: g.box.y0 - 18 }, { x: cx, y: g.box.y0 - 46 },
        { x: g.box.x1 + w / 2 + 8, y: g.top.y - 6 }, { x: g.box.x0 - w / 2 - 8, y: g.top.y - 6 },
        { x: g.box.x1 + w / 2 + 8, y: g.box.y0 + 4 }, { x: g.box.x0 - w / 2 - 8, y: g.box.y0 + 4 },
        { x: cx, y: Math.max(g.box.y1, ...g.texts.map(t => t.y1)) + 18 },
        { x: g.box.x1 + w / 2 + 8, y: g.box.y1 - 8 }, { x: g.box.x0 - w / 2 - 8, y: g.box.y1 - 8 },
        { x: cx, y: g.box.y0 - 74 }, { x: cx, y: Math.max(g.box.y1, ...g.texts.map(t => t.y1)) + 46 },
      ];
    }
    let pick = null;
    for (const q of tries) { const r = pillGeom(q.x, q.y, p); if (free(r)) { pick = { q, r }; break; } }
    const fallback = !pick;
    if (!pick) { const q = tries[0], r = pillGeom(q.x, q.y, p); pick = { q, r }; }
    out.push({ ...p, x: pick.q.x, y: pick.q.y, rect: pick.r, blocked: fallback });
  }
  return out;
}

/* Every overlap a reader would see in this step, as plain sentences. */
function problems(scene, step, vb) {
  const out = [], { nodes, lanes } = shownIn(scene, step);
  const gs = nodes.map(n => ({ n, g: geom(n) })), ls = lanes.map(laneGeom);
  for (let i = 0; i < gs.length; i++) for (let j = i + 1; j < gs.length; j++) {
    const a = gs[i], b = gs[j];
    if (clash(a.g.sil, b.g.sil)) out.push(`"${a.n.id}" and "${b.n.id}" overlap`);
    for (const t of a.g.texts) if (clash(rectPoly(t), b.g.sil, 3)) out.push(`label "${t.text}" of "${a.n.id}" runs into "${b.n.id}"`);
    for (const t of b.g.texts) if (clash(rectPoly(t), a.g.sil, 3)) out.push(`label "${t.text}" of "${b.n.id}" runs into "${a.n.id}"`);
    for (const t of a.g.texts) for (const u of b.g.texts) if (clash(rectPoly(t), rectPoly(u), 3)) out.push(`labels "${t.text}" and "${u.text}" overlap`);
  }
  for (const l of ls) for (const { n, g } of gs) {
    if (clash(l.sil, g.sil, 2)) out.push(`lane "${l.id}" runs under "${n.id}"`);
    for (const t of g.texts) if (clash(rectPoly(t), l.sil, 2)) out.push(`lane "${l.id}" runs under the label of "${n.id}"`);
  }
  for (let i = 0; i < ls.length; i++) for (let j = i + 1; j < ls.length; j++) if (clash(ls[i].sil, ls[j].sil, 2)) out.push(`lanes "${ls[i].id}" and "${ls[j].id}" overlap`);
  // wires: a wire may not pass through a node it does not connect
  const byId = Object.fromEntries(scene.nodes.map(n => [n.id, n])), shown = new Set(nodes.map(n => n.id));
  for (const w of scene.wires || []) {
    if (!shown.has(w.from) || !shown.has(w.to)) continue;
    const pts = [ISO.anchor(byId[w.from], 'base'), ...(w.via || []).map(p => ISO.proj(p[0], p[1])), ISO.anchor(byId[w.to], 'base')];
    for (const { n, g } of gs) {
      if (n.id === w.from || n.id === w.to) continue;
      for (let k = 1; k < pts.length; k++) if (clash([pts[k - 1], pts[k]], g.sil, 1)) { out.push(`wire ${w.from} → ${w.to} passes through "${n.id}"`); break; }
    }
  }
  if (vb) for (const p of place(scene, step, vb)) if (p.blocked) out.push(`pill "${p.text}" has no clear spot`);
  // a pill pinned to a floor point is not moved, so it must itself be clear of wires
  if (vb) { const segs = wireSegs(scene, nodes); for (const p of place(scene, step, vb)) if (Array.isArray(p.at)) for (const x of segs) if (clash(rectPoly(p.rect), x.seg, 3)) { out.push(`pill "${p.text}" sits on wire ${x.w.from} → ${x.w.to}`); break; } }
  return [...new Set(out)];
}

window.LAYOUT = { geom, laneGeom, pillGeom, fit, place, problems, separation, hull };
}
