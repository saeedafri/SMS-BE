// Lints the course's content the Go test cannot see: isometric layout and the wiring between
// each step and its scene. Run: node docs/explainer/lint.mjs (part of `make explainer`).
//
// Errors (exit 1): duplicate ids, a step naming something its scene lacks, a flow between two
// nodes with no wire, coordinates off the floor, undeclared stats, bad tags, and anything that
// overlaps on screen in any step: two nodes, a label and a node, two labels, a lane under a node,
// a wire through a node it does not connect, a callout with no clear spot.
// Warnings: crowded nodes, long pills and paragraphs.
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';

const here = dirname(fileURLToPath(import.meta.url));
const html = readFileSync(join(here, 'index.html'), 'utf8');
const scripts = [...html.matchAll(/<script src="([^"]+)"><\/script>/g)].map(m => m[1]).filter(s => s !== 'app.js');
const ctx = { console }; ctx.window = ctx; vm.createContext(ctx);
const missing = scripts.filter(s => !existsSync(join(here, s)));
for (const s of scripts) if (!missing.includes(s)) vm.runInContext(readFileSync(join(here, s), 'utf8'), ctx, { filename: s });
const R = ctx.RELAY;

const errors = [], warns = [];
const err = (w, m) => errors.push(`${w}: ${m}`), warn = (w, m) => warns.push(`${w}: ${m}`);
const KINDS = { block: 2, db: 1.6, disk: 1.6, crowd: [3, 2], phone: 1, tower: 1.2, server: 1 };
const TAGS = new Set(['Problem', 'How it works', 'Key idea', 'Insight', 'Case', 'Numbers']);
const FLOWS = new Set(['msg', 'ok', 'fail', 'money', 'dlr']);
const words = s => String(s).replace(/<[^>]+>/g, '').split(/\s+/).filter(Boolean).length;
function footprint(n) {
  let s = n.size ?? KINDS[n.kind];
  const [w, d] = Array.isArray(s) ? s : [s, s];
  return { x0: n.at[0] - w / 2, x1: n.at[0] + w / 2, y0: n.at[1] - d / 2, y1: n.at[1] + d / 2 };
}
const inFloor = p => Array.isArray(p) && p[0] >= -1.5 && p[0] <= 13.5 && p[1] >= -1.5 && p[1] <= 13.5;

const ids = new Set(), chapters = new Set(R.chapters.map(c => c.id));
const only = process.argv[2]; // node lint.mjs <lesson-id>: check one lesson
for (const l of R.lessons) {
  if (only && l.id !== only) continue;
  const W = `lesson ${l.id}`;
  if (ids.has(l.id)) err(W, 'duplicate lesson id'); ids.add(l.id);
  if (!/^[a-z0-9-]+$/.test(l.id) || /-\d+$/.test(l.id) || l.id.startsWith('screens')) err(W, 'id: lowercase letters, digits, hyphens; not ending in -<number>; not starting with "screens"');
  if (!chapters.has(l.chapter)) err(W, `chapter "${l.chapter}" does not exist`);
  if (!l.steps?.length) { err(W, 'no steps'); continue; }
  const S = l.scene || {}, nodes = S.nodes || [], lanes = S.lanes || [], wires = S.wires || [];
  const seen = new Set();
  for (const x of [...nodes, ...lanes, ...wires]) { if (!x.id) { if (!x.from) err(W, 'a scene item has no id'); continue; } if (seen.has(x.id)) err(W, `scene id "${x.id}" appears twice`); seen.add(x.id); }
  const nodeIds = new Set(nodes.map(n => n.id)), sceneIds = new Set([...nodeIds, ...lanes.map(x => x.id)]);
  for (const n of nodes) {
    if (!KINDS[n.kind]) err(W, `node "${n.id}" has unknown kind "${n.kind}"`);
    if (!inFloor(n.at)) err(W, `node "${n.id}" is off the floor (${n.at})`);
    for (const line of String(n.label || '').split(/\\n|\n/)) if (line.length > 16) warn(W, `node "${n.id}" label line "${line}" is long`);
  }
  for (let i = 0; i < nodes.length; i++) for (let j = i + 1; j < nodes.length; j++) {
    const a = footprint(nodes[i]), b = footprint(nodes[j]);
    if (a.x0 < b.x1 - .05 && b.x0 < a.x1 - .05 && a.y0 < b.y1 - .05 && b.y0 < a.y1 - .05) err(W, `nodes "${nodes[i].id}" and "${nodes[j].id}" overlap`);
    else if (Math.hypot(nodes[i].at[0] - nodes[j].at[0], nodes[i].at[1] - nodes[j].at[1]) < 2.4) warn(W, `nodes "${nodes[i].id}" and "${nodes[j].id}" are crowded`);
  }
  for (const x of lanes) if (!inFloor(x.from) || !inFloor(x.to)) err(W, `lane "${x.id}" runs off the floor`);
  for (const w of wires) {
    if (!nodeIds.has(w.from) || !nodeIds.has(w.to)) err(W, `wire ${w.from} → ${w.to} names a missing node`);
    for (const p of w.via || []) if (!inFloor(p)) err(W, `wire ${w.from} → ${w.to} bends off the floor`);
  }
  const joined = (a, b) => wires.some(w => (w.from === a && w.to === b) || (w.from === b && w.to === a));
  const stats = new Set((l.stats || []).map(s => s.id));
  l.steps.forEach((s, i) => {
    const w = `${W} step ${i + 1}`, show = s.show ? new Set(s.show) : null;
    if (!s.title) err(w, 'no title');
    if (s.tag && !TAGS.has(s.tag)) err(w, `tag "${s.tag}" is not one of ${[...TAGS].join(', ')}`);
    for (const k of ['show', 'focus', 'hot']) for (const id of s[k] || []) if (!sceneIds.has(id)) err(w, `${k} names missing "${id}"`);
    if (show) for (const k of ['focus', 'hot']) for (const id of s[k] || []) if (!show.has(id)) err(w, `${k} "${id}" is not shown in this step`);
    for (const f of s.flows || []) {
      if (f.kind && !FLOWS.has(f.kind)) err(w, `flow kind "${f.kind}"`);
      (f.path || []).forEach((id, j) => {
        if (!nodeIds.has(id)) err(w, `flow names missing node "${id}"`);
        else if (show && !show.has(id)) err(w, `flow passes "${id}", which is not shown`);
        if (j && !joined(f.path[j - 1], id)) err(w, `flow ${f.path[j - 1]} → ${id} has no wire`);
      });
    }
    for (const p of s.pills || []) {
      if (typeof p.at === 'string' && !sceneIds.has(p.at)) err(w, `pill on missing "${p.at}"`);
      if (String(p.text).length > 28) warn(w, `pill "${p.text}" is long`);
    }
    for (const k of Object.keys(s.stats || {})) if (!stats.has(k)) err(w, `stat "${k}" is not declared`);
    for (const c of s.changed || []) if (!['+', '~', '-'].includes(c.sign)) err(w, `changed sign "${c.sign}"`);
    for (const p of s.body || []) if (words(p) > 75) warn(w, `a paragraph has ${words(p)} words`);
    for (const x of s.sources || []) if (!x.title || !/^https?:\/\//.test(x.url || '')) err(w, `source needs a title and an http(s) url`);
    for (const r of s.refs || []) if (!/^[\w.\/-]+(::[\w.]+(=[^'"]+)?)?$/.test(r) && !/^(docs|documentation)\/[\w.\/ &()-]+\.(pdf|docx|xlsx|md)$/.test(r)) err(w, `ref "${r}" is not "path::Symbol" or "path::Symbol=value"`);
  });
  for (const x of l.learn || []) if ((x.at ?? 0) >= l.steps.length) err(W, `learn item "${x.text}" points past the last step`);
  // On screen: nothing may overlap (layout.js measures what iso.js draws).
  try {
    const vb = R && ctx.LAYOUT.fit(S);
    l.steps.forEach((st, i) => { for (const p of ctx.LAYOUT.problems(S, st, vb)) err(`${W} step ${i + 1}`, p); });
  } catch (e) { err(W, 'layout could not be measured: ' + e.message); }
}
// Code references, for any language: the file still exists, the symbol still appears in it,
// and a pinned value ('path::Name=value') still matches. (Go repos also run explainer_test.go,
// which checks declarations exactly.) The repository root is two folders up, or EXPLAINER_ROOT.
const ROOT = process.env.EXPLAINER_ROOT || join(here, '..', '..');
const squash = s => String(s).replace(/[\s_]/g, '');
const fileCache = new Map();
const readRepo = p => { if (!fileCache.has(p)) { const f = join(ROOT, p); fileCache.set(p, existsSync(f) ? (statSync(f).isDirectory() ? '' : readFileSync(f, 'utf8')) : null); } return fileCache.get(p); };
for (const l of R.lessons) {
  if (only && l.id !== only) continue;
  (l.steps || []).forEach((s, i) => {
    for (const r of s.refs || []) {
      const [path, rest] = r.split('::'), [sym, pin] = (rest || '').split('=');
      const src = readRepo(path), w = `lesson ${l.id} step ${i + 1}`;
      if (src === null) { err(w, `ref ${path} does not exist in the repository`); continue; }
      if (!sym || src === '') continue;
      const names = sym.split('.');
      const missing = names.filter(n => !new RegExp(`(^|[^A-Za-z0-9_])${n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}([^A-Za-z0-9_]|$)`).test(src));
      if (missing.length) { err(w, `ref ${path} no longer mentions ${missing.join(', ')}`); continue; }
      if (pin) {
        // Name = v, Name := v, Name: v, Name Type = v (Go), Name: Type = v (TS), NAME=v (env/YAML)
        const last = names[names.length - 1];
        const re = new RegExp(`(?:^|[^A-Za-z0-9_])${last}(?:\\s+[A-Za-z_][\\w.\\[\\]*]*)?(?:\\s*:\\s*[^=\\n,]+)?\\s*(?::=|=|:)\\s*([^\\n]+)`, 'g');
        const vals = [...src.matchAll(re)].map(m => m[1].replace(/\/\/.*$|#.*$/, '').replace(/[,;]\s*$/, '').trim());
        if (!vals.some(v => squash(v).startsWith(squash(pin)))) err(w, `ref ${path}::${last} is now ${vals.length ? JSON.stringify(vals[0]) : 'not assigned'}; the lesson says ${JSON.stringify(pin)}`);
      }
    }
  });
}

// The stat cards sit in one row over the stage's top-left (style.css .statrow: the stage width
// less 200 px, about 590 px in a 1440 px window). A row that wraps covers the scene, so the
// cards' estimated widths must fit: 14 px bold mono values, 9.5 px spaced capitals for labels.
const STAT_ROW = 590, statWidth = (label, v) => Math.max(96, 22 + 8.45 * String(v).length, 34 + 6.3 * String(label).length);
for (const l of R.lessons) {
  if (only && l.id !== only) continue;
  const cur = {};
  (l.steps || []).forEach((s, i) => {
    Object.assign(cur, s.stats || {});
    const cards = (l.stats || []).map(st => { const v = cur[st.id]; return statWidth(st.label, v && typeof v === 'object' ? v.v : (v ?? '–')); });
    const total = cards.reduce((a, b) => a + b, 0) + 6 * Math.max(cards.length - 1, 0);
    if (total > STAT_ROW) err(`lesson ${l.id} step ${i + 1}`, `stat cards are about ${Math.round(total)} px wide and wrap onto the scene (max ${STAT_ROW}); shorten a value or a label`);
  });
}

for (const c of R.chapters) if (!R.lessons.some(l => l.chapter === c.id)) warn(`chapter ${c.id}`, 'has no lessons');
for (const f of readdirSync(join(here, 'lessons')).filter(f => f.endsWith('.js'))) if (!scripts.includes('lessons/' + f)) err(`lessons/${f}`, 'not loaded by index.html');

for (const m of missing) err(m, 'listed in index.html but missing');
for (const w of warns) console.log('warn  ' + w);
for (const e of errors) console.log('ERROR ' + e);
console.log(`${R.lessons.length} lessons, ${R.lessons.reduce((a, l) => a + (l.steps?.length || 0), 0)} steps: ${errors.length} errors, ${warns.length} warnings`);
process.exit(errors.length ? 1 : 0);
