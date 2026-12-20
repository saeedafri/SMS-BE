/* SMSBE architecture: the page engine.
 *
 * Content lives elsewhere: lessons/<chapter>.js (one RELAY.lesson per lesson), menus.js (every
 * screen traced to its handler) and lib.js (chapters). iso.js draws the shapes. This file routes
 * between the home page, a lesson and the screen explorer; draws a scene; and per step lights
 * the nodes it is about, floats its callouts and moves its packets in the order the step tells.
 *
 * Routes are plain hash names: '' home, '#<lesson>' or '#<lesson>-<step>', '#screens',
 * '#screens-<key>'.
 */
{
const R = window.RELAY;
const $ = s => document.querySelector(s);
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const strip = h => String(h ?? '').replace(/<[^>]+>/g, '');
const store = {
  get(k, d) { try { return JSON.parse(localStorage.getItem('smsbe-arch:' + k)) ?? d; } catch { return d; } },
  set(k, v) { try { localStorage.setItem('smsbe-arch:' + k, JSON.stringify(v)); } catch {} },
};
const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;
const ico = (name, cls = 'i') => `<svg class="${cls}" viewBox="0 0 24 24" aria-hidden="true">${ISO.icon(name, 12, 12, 24)}</svg>`;
const ARROW_R = '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12h14M13 6l6 6-6 6" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>';
const ARROW_L = '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M19 12H5M11 6l-6 6 6 6" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>';
const PAGE = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 3h8l4 4v14H6z M14 3v4h4" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"/></svg>';

/* ---------- content ---------- */
const chapters = R.chapters;
const lessons = chapters.flatMap(c => R.lessons.filter(l => l.chapter === c.id).sort((a, b) => (a.order ?? 0) - (b.order ?? 0)));
const byLesson = Object.fromEntries(lessons.map(l => [l.id, l]));
const chOf = l => chapters.find(c => c.id === l.chapter);
const seen = id => store.get('seen:' + id, -1);
const done = l => seen(l.id) >= l.steps.length - 1;

/* ---------- theme ---------- */
const root = document.documentElement;
function setTheme(t) {
  root.dataset.theme = t;
  $('#theme').innerHTML = t === 'dark'
    ? '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="4.5" fill="none" stroke="currentColor" stroke-width="2"/><path d="M12 2v2.5M12 19.5V22M2 12h2.5M19.5 12H22M4.9 4.9l1.8 1.8M17.3 17.3l1.8 1.8M4.9 19.1l1.8-1.8M17.3 6.7l1.8-1.8" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>'
    : '<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"/></svg>';
  $('#theme').setAttribute('aria-label', t === 'dark' ? 'Switch to light theme' : 'Switch to dark theme');
}
setTheme(store.get('theme', matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
$('#theme').onclick = () => { const t = root.dataset.theme === 'dark' ? 'light' : 'dark'; store.set('theme', t); setTheme(t); };

/* ---------- the stage: one scene, packets moving ---------- */
const P = (gx, gy, gz = 0) => ISO.proj(gx, gy, gz);
function measure(pts) { const seg = []; let len = 0; for (let i = 1; i < pts.length; i++) { const l = Math.hypot(pts[i].x - pts[i - 1].x, pts[i].y - pts[i - 1].y); seg.push(l); len += l; } return { pts, seg, len }; }
function at(m, d) { let i = 0; while (i < m.seg.length && d > m.seg[i]) { d -= m.seg[i]; i++; } if (i >= m.seg.length) return m.pts[m.pts.length - 1]; const a = m.pts[i], b = m.pts[i + 1], t = m.seg[i] ? d / m.seg[i] : 0; return { x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t }; }
const LEGEND = { msg: 'message', ok: 'write or reply', fail: 'refused', money: 'money held or refunded', dlr: 'delivery receipt' };

let active = null; // the stage being animated
function Stage(host, scene, legendEl) {
  const byId = Object.fromEntries(scene.nodes.map(n => [n.id, n]));
  const wires = (scene.wires || []).map(w => ({ ...w, id: w.id || w.from + '>' + w.to,
    pts: [ISO.anchor(byId[w.from], 'base'), ...(w.via || []).map(p => P(p[0], p[1])), ISO.anchor(byId[w.to], 'base')] }));
  const findWire = (x, y) => wires.find(w => w.from === x && w.to === y) || wires.find(w => w.from === y && w.to === x);
  const order = [...scene.nodes].sort((a, b) => (a.at[0] + a.at[1]) - (b.at[0] + b.at[1]));
  // The camera frames the whole scene once (layout.js measures it), so it never jumps between steps.
  const vb = LAYOUT.fit(scene);
  const fit = () => [vb.x, vb.y, vb.w, vb.h].map(v => Math.round(v)).join(' ');
  host.innerHTML = `<svg viewBox="${fit()}" role="img" aria-label="${esc(scene.label || 'Diagram')}"><g data-l="floor">${ISO.floor()}</g><g data-l="lanes"></g><g data-l="wires"></g><g data-l="packets"></g><g data-l="nodes"></g><g data-l="pills"></g></svg>`;
  const layer = n => host.querySelector(`[data-l="${n}"]`);
  let flows = [], t0 = performance.now(), paused = false, pausedAt = 0;

  function set(s) {
    const show = s.show ? new Set(s.show) : null, focus = new Set(s.focus || []), hot = new Set(s.hot || []);
    const shown = id => !show || show.has(id);
    const lit = id => shown(id) && (!focus.size && !hot.size || focus.has(id) || hot.has(id));
    layer('lanes').innerHTML = (scene.lanes || []).filter(l => shown(l.id)).map(l => `<g style="opacity:${lit(l.id) ? 1 : .35};transition:opacity .35s">${ISO.lane(l.from, l.to, l.label)}</g>`).join('');
    layer('nodes').innerHTML = order.filter(n => shown(n.id)).map(n => `<g class="nodewrap">${ISO.node(n, { dim: !lit(n.id), hot: hot.has(n.id), focus: focus.has(n.id) })}</g>`).join('');
    const used = new Set();
    flows = (s.flows || []).map(f => {
      const pts = [];
      for (let i = 1; i < f.path.length; i++) {
        const x = f.path[i - 1], y = f.path[i], w = findWire(x, y);
        if (!byId[x] || !byId[y]) continue;
        const seg = w ? (w.from === x ? w.pts : [...w.pts].reverse()) : [ISO.anchor(byId[x], 'base'), ISO.anchor(byId[y], 'base')];
        if (w) used.add(w.id);
        pts.push(...(pts.length ? seg.slice(1) : seg));
      }
      return { ...f, m: measure(pts), n: f.n ?? 3, speed: f.speed ?? 170, delay: f.delay ?? 0 };
    }).filter(f => f.m.len > 0);
    layer('wires').innerHTML = wires.filter(w => shown(w.from) && shown(w.to)).map(w => {
      const on = used.has(w.id) || (lit(w.from) && lit(w.to) && (focus.size || hot.size));
      return `<g style="opacity:${on ? 1 : .28};transition:opacity .35s">${ISO.wire(w.pts, { dash: w.dash, arrow: true, trim: [22, 34] })}</g>`;
    }).join('');
    // Callouts go where nothing else is: layout.js tries spots around the node and keeps the first clear one.
    layer('pills').innerHTML = LAYOUT.place(scene, s, vb).map(p => ISO.pill(p.x, p.y, p.text, { icon: p.icon, tone: p.tone, warn: p.warn, small: p.small })).join('');
    const pk = layer('packets'); pk.innerHTML = '';
    flows.forEach(f => {
      f.els = Array.from({ length: f.n }, () => {
        const el = document.createElementNS('http://www.w3.org/2000/svg', f.kind === 'money' ? 'rect' : 'circle');
        el.setAttribute('class', 'pk pk-' + (f.kind || 'msg'));
        if (f.kind === 'money') { el.setAttribute('width', 11); el.setAttribute('height', 11); el.setAttribute('rx', 2); } else el.setAttribute('r', f.kind === 'dlr' ? 5 : 6.5);
        pk.appendChild(el); return el;
      });
    });
    if (legendEl) {
      const names = { ...LEGEND, ...(scene.legend || {}) };
      legendEl.innerHTML = [...new Set(flows.map(f => f.kind || 'msg'))].map(k => `<span><i class="${k === 'money' ? 'sq' : ''}" style="background:var(--pk-${k})"></i>${esc(names[k])}</span>`).join('');
    }
    t0 = performance.now(); if (paused) pausedAt = t0;
  }
  function frame(now) {
    const t = (paused ? pausedAt : now) - t0;
    for (const f of flows) {
      const gap = f.once ? 0 : 220, cycle = f.m.len + gap, spacing = f.once ? 60 : cycle / f.n;
      f.els.forEach((el, i) => {
        let d;
        if (reduced) d = f.m.len * ((i + 1) / (f.n + 1));
        else { const run = (t / 1000 - f.delay) * f.speed - (f.once ? i * spacing : 0); d = run < 0 ? -1 : f.once ? Math.min(run, f.m.len) : ((run + i * spacing) % cycle + cycle) % cycle; }
        const vis = d >= 0 && d <= f.m.len; el.style.display = vis ? '' : 'none'; if (!vis) return;
        const p = at(f.m, d);
        if (el.tagName === 'rect') { el.setAttribute('x', p.x - 5.5); el.setAttribute('y', p.y - 5.5); } else { el.setAttribute('cx', p.x); el.setAttribute('cy', p.y); }
      });
    }
  }
  return {
    set, frame,
    replay() { t0 = performance.now(); if (paused) pausedAt = t0; },
    toggle() { paused = !paused; if (paused) pausedAt = performance.now(); else t0 += performance.now() - pausedAt; return paused; },
    get paused() { return paused; },
  };
}
(function loop(now) { active?.frame(now); requestAnimationFrame(loop); })(performance.now());

/* ---------- course tree ---------- */
function drawTree(currentId) {
  const open = new Set(store.get('open', []));
  const cur = byLesson[currentId]; if (cur) open.add(cur.chapter);
  const total = lessons.length, finished = lessons.filter(done).length;
  $('#tree').innerHTML = `<header><svg width="18" height="15" viewBox="0 0 18 15" aria-hidden="true"><path d="M1 3a1 1 0 0 1 1-1h5l2 2h7a1 1 0 0 1 1 1v8a1 1 0 0 1-1 1H2a1 1 0 0 1-1-1z" fill="var(--ink)"/></svg>Course<small>${total} lessons</small></header>
  <ul class="ch">${chapters.map((c, i) => {
    const ls = lessons.filter(l => l.chapter === c.id), isOpen = open.has(c.id);
    return `<li class="${isOpen ? 'open' : ''}"><button type="button" data-ch="${esc(c.id)}" aria-expanded="${isOpen}"><svg class="chev" viewBox="0 0 10 10" aria-hidden="true"><path d="M3 1.5 6.5 5 3 8.5" fill="none" stroke="currentColor" stroke-width="1.6"/></svg><span class="folder" style="background:var(--t-${c.tone}-right)"></span><span class="t">${String(i + 1).padStart(2, '0')}. ${esc(c.title)}</span><span class="cnt">${ls.filter(done).length}/${ls.length}</span></button>
      ${isOpen ? `<ul class="ls">${ls.map(l => `<li><a href="#${l.id}" ${l.id === currentId ? 'aria-current="page"' : ''}>${done(l) ? ico('check') : PAGE}${esc(l.title)}</a></li>`).join('')}</ul>` : ''}</li>`;
  }).join('')}</ul>`;
  $('#tree').querySelectorAll('[data-ch]').forEach(b => b.onclick = () => {
    const id = b.dataset.ch, o = new Set(store.get('open', []));
    o.has(id) ? o.delete(id) : o.add(id); store.set('open', [...o]); drawTree(currentId);
  });
  $('#progress').innerHTML = `${finished} / ${total}`;
}

/* ---------- views ---------- */
const view = $('#view');
function tabs(which) { document.querySelectorAll('.tab').forEach(t => { if (t.dataset.tab === which) t.setAttribute('aria-current', 'page'); else t.removeAttribute('aria-current'); }); }
let keys = null;

function renderHome() {
  document.title = R.name;
  tabs('learn');
  const first = lessons[0], next = lessons.find(l => !done(l)) || first;
  const hero = byLesson['at-a-glance'] || first;
  const heroStep = hero.steps[hero.steps.length - 1];
  const minutes = lessons.reduce((a, l) => a + (l.minutes || 0), 0);
  view.innerHTML = `<main class="panel lesson home">
    <section class="hero">
      <div class="hero-text">
        <div class="crumb">Course · ${lessons.length} lessons · about ${minutes} minutes</div>
        <h1>How Relay sends a message, and proves it arrived</h1>
        <p>Relay is the multi-tenant messaging backend in this repository: SMS over operator SMPP binds, RCS through five vendors, and WhatsApp and email behind the same API (simulated only, today). Each lesson follows real messages through the real code, one hop at a time, and names the code behind every step.</p>
        <div class="hero-cta"><a class="btn next big" href="#${next.id}">${done(first) ? 'Continue' : 'Start'}: ${esc(next.title)}${ARROW_R}</a><a class="btn big" href="#screens">${ico('layers')}Every screen, traced</a></div>
      </div>
      <div class="stagecard hero-stage"><div id="stage"></div><div class="legend" id="legend"></div></div>
    </section>
    <section class="facts">
      <div><b>12,044–13,733</b><span>messages a second, two runs on a 2-CPU copy of production (commit 41f56a0)</span></div>
      <div><b>1</b><span>Go process: the API, the send pipeline, the binds and every worker</span></div>
      <div><b>4</b><span>places data lives: Postgres, ClickHouse, Redis and disk</span></div>
      <div><b>Delivered</b><span>is the only outcome that keeps the money; the lessons show where that can slip</span></div>
    </section>
    <section class="chapters">${chapters.map((c, i) => {
      const ls = lessons.filter(l => l.chapter === c.id);
      return `<article class="chapter"><header><span class="folder" style="background:var(--t-${c.tone}-right)"></span><h2>${String(i + 1).padStart(2, '0')}. ${esc(c.title)}</h2><span class="cnt">${ls.filter(done).length}/${ls.length}</span></header><p>${esc(c.blurb)}</p>
        <ol>${ls.map(l => `<li><a href="#${l.id}"><span class="n ${done(l) ? 'done' : ''}">${done(l) ? '✓' : lessons.indexOf(l) + 1}</span><b>${esc(l.title)}</b><em>${l.minutes} min</em></a></li>`).join('')}</ol></article>`;
    }).join('')}</section>
    <footer class="foot">Every code reference and pinned constant on these pages is checked against the repository by <code>docs/explainer/explainer_test.go</code>, which runs in <code>go test ./...</code> before every deploy.</footer>
  </main>`;
  active = Stage($('#stage'), { ...hero.scene, top: 20 }, $('#legend'));
  active.set({ ...heroStep, pills: [] });
  drawTree(null);
  keys = null;
}

const TAG = { 'Problem': 'problem', 'Insight': 'insight', 'Key idea': 'insight', 'How it works': 'how', 'Case': 'case', 'Numbers': 'how' };
function renderLesson(L, si) {
  si = Math.max(0, Math.min(L.steps.length - 1, si));
  const s = L.steps[si], c = chOf(L), ci = chapters.indexOf(c), inCh = lessons.filter(x => x.chapter === L.chapter), idx = lessons.indexOf(L);
  store.set('seen:' + L.id, Math.max(seen(L.id), si));
  document.title = `${L.title} · ${R.name}`;
  tabs('learn');
  const stats = {}; L.steps.slice(0, si + 1).forEach(x => Object.assign(stats, x.stats || {}));
  const next = L.steps[si + 1], nextLesson = lessons[idx + 1], prevLesson = lessons[idx - 1];
  const warn = s.tag === 'Problem' || s.tag === 'Case';
  const fresh = view.dataset.lesson !== L.id;
  if (fresh) {
    view.dataset.lesson = L.id;
    view.innerHTML = `<main class="panel lesson">
      <div class="crumb">${String(ci + 1).padStart(2, '0')}. ${esc(c.title)}  /  Lesson ${inCh.indexOf(L) + 1} of ${inCh.length}</div>
      <div class="head"><h1>${esc(L.title)}</h1><div class="chips"><span class="chip sand">${ico('clock')}${L.minutes} min</span><span class="chip green">${ico('gauge')}${esc(L.level)}</span><span class="chip violet">${ico('layers')}${L.steps.length} steps</span></div></div>
      <p class="summary">${esc(L.summary)}</p>
      <section class="stagecard" aria-label="Animated diagram">
        <div class="statrow" id="stats" aria-live="polite"></div>
        <div class="ctl"><button class="btn" id="replay" type="button" title="Replay this step (R)">${ico('refresh')}Replay</button><button class="btn" id="pause" type="button" title="Pause (Space)"></button></div>
        <div id="stage"></div><div class="legend" id="legend"></div>
      </section>
      <section class="timeline" aria-label="Steps in this lesson"><header><b>IN THIS LESSON</b><span id="stepof"></span></header><div class="steps" id="steps"></div></section>
    </main>
    <aside class="side"><section class="panel stepcard" id="stepcard" aria-live="polite"></section><section class="panel learn"><h3>YOU’LL LEARN</h3><ul id="learn"></ul></section></aside>`;
    active = Stage($('#stage'), L.scene, $('#legend'));
    $('#replay').onclick = () => active.replay();
    $('#pause').onclick = () => pauseBtn(active.toggle());
    pauseBtn(false);
  }
  $('#stats').innerHTML = (L.stats || []).map(st => {
    const v = stats[st.id], val = v && typeof v === 'object' ? v.v : v, tone = v && typeof v === 'object' ? v.tone : '';
    return `<div class="stat ${tone || ''}"><span>${st.icon ? ico(st.icon) : ''}${esc(st.label)}</span><b>${esc(val ?? '–')}</b></div>`;
  }).join('');
  active.set(s);
  $('#stepof').textContent = `Step ${si + 1} of ${L.steps.length}`;
  $('#steps').innerHTML = L.steps.map((x, i) => `<button type="button" data-i="${i}" class="${i < si ? 'done' : ''}" ${i === si ? 'aria-current="step"' : ''} title="${esc(x.title)}"><span class="n">${i + 1}</span>${esc(x.short || x.title)}</button>`).join('');
  $('#steps').querySelectorAll('button').forEach(b => b.onclick = () => go(L, +b.dataset.i));
  $('#steps [aria-current]')?.scrollIntoView({ block: 'nearest', inline: 'center' });
  $('#stepcard').innerHTML = `
    <div class="stephead"><span>STEP ${si + 1} / ${L.steps.length}</span>${s.tag ? `<span class="tag ${TAG[s.tag] || ''}">${esc(s.tag)}</span>` : ''}</div>
    <h2>${esc(s.title)}</h2>
    <div class="body">${(s.body || []).map(p => /^<(p|ul|ol|div)\b/.test(p) ? p : `<p>${p}</p>`).join('')}</div>
    ${s.idea ? `<div class="callout ${warn ? 'warn' : ''}"><span class="ic">${ico(warn ? 'alert' : 'sparkle')}</span><div><small>${warn ? 'Watch out' : 'Key idea'}</small>${s.idea}</div></div>` : ''}
    ${(s.changed || []).length ? `<div class="sub">What changed</div><ul class="changed">${s.changed.map(x => `<li><i class="${x.sign === '+' ? 'p' : x.sign === '-' ? 'm' : 't'}">${esc(x.sign)}</i>${esc(x.text)}</li>`).join('')}</ul>` : ''}
    ${(s.refs || []).length ? `<div class="sub">In the code</div><ul class="refs">${s.refs.map(r => { const [p, ref] = r.split('::'), [sym, pin] = (ref || '').split('='); return `<li><a href="${R.repo}${esc(p)}" target="_blank" rel="noopener">${esc(p)}</a>${sym ? `<em>${esc(sym)}${pin ? ' = ' + esc(pin) : ''}</em>` : ''}</li>`; }).join('')}</ul>` : ''}
    ${(s.sources || []).length ? `<div class="sub">Sources</div><ul class="refs">${s.sources.map(x => `<li><a href="${esc(x.url)}" target="_blank" rel="noopener">${esc(x.title)}</a>${x.date ? `<em>${esc(x.date)}</em>` : ''}</li>`).join('')}</ul>` : ''}
    <div class="spacer"></div>
    <div class="nav"><button class="btn back" type="button" ${si === 0 && !prevLesson ? 'disabled' : ''}>${ARROW_L}Back</button>
      <button class="btn next" type="button">${next ? 'Next: ' + esc(next.short || next.title) : nextLesson ? 'Next lesson: ' + esc(nextLesson.title) : 'Back to the course'}${ARROW_R}</button></div>
    <div class="hint"><kbd>←</kbd><kbd>→</kbd> step · <kbd>R</kbd> replay · <kbd>Space</kbd> pause</div>`;
  const back = () => si > 0 ? go(L, si - 1) : prevLesson && go(prevLesson, prevLesson.steps.length - 1);
  const fwd = () => next ? go(L, si + 1) : nextLesson ? go(nextLesson, 0) : nav('');
  $('#stepcard .back').onclick = back; $('#stepcard .next').onclick = fwd;
  $('#learn').innerHTML = (L.learn || []).map(x => { const ok = si >= (x.at ?? 0); return `<li class="${ok ? 'done' : ''}"><i>${ok ? '✓' : ''}</i>${esc(x.text)}</li>`; }).join('');
  drawTree(L.id);
  keys = { next: fwd, prev: back, replay: () => active.replay(), pause: () => pauseBtn(active.toggle()) };
  if (fresh) window.scrollTo({ top: 0 });
}
function pauseBtn(p) {
  const b = $('#pause'); if (!b) return;
  b.innerHTML = p ? `<svg class="i" viewBox="0 0 24 24"><path d="M7 4.5v15l12-7.5z" fill="currentColor"/></svg>Play` : `<svg class="i" viewBox="0 0 24 24"><path d="M8 5v14M16 5v14" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"/></svg>Pause`;
}

/* ---------- every screen ---------- */
const SIDES = [['tenant', 'Customer app', 'Customer'], ['operator', 'Operator console', 'Operator'], ['api', 'API & callbacks', 'API']];
const NOT_BUILT = { new: 'Not in the backend yet (404)', stub: 'In the contract, answers 501' };
const STORE_NODE = { Postgres: 'pg', ClickHouse: 'ch', Redis: 'redis', Disk: 'disk', Carrier: 'carrier' };
const mapState = { side: store.get('side', 'tenant'), op: 0 };
function screenScene(side) {
  // A fixed little world: who calls, nginx, the handler, and the five places it can reach.
  const who = side === 'api'
    ? { id: 'who', kind: 'server', at: [0.2, 6.7], tone: 'slate', icon: 'key', label: 'Customer\nserver', sub: 'API key' }
    : { id: 'who', kind: 'crowd', at: [0.2, 6.7], size: [2.6, 2], count: 8, tone: side === 'operator' ? 'slate' : 'mint', label: side === 'operator' ? 'Operators' : 'Customers', sub: side === 'operator' ? 'operator console' : 'dashboard' };
  return { label: 'Request path', top: 30, nodes: [
    who,
    { id: 'nginx', kind: 'block', at: [0.9, 4.4], tone: 'sand', icon: 'shield', label: 'nginx', sub: 'TLS :443', size: 1.7, height: .9 },
    { id: 'api', kind: 'block', at: [3.2, 2], tone: 'blue', icon: 'cpu', label: 'control-api', sub: 'handler', size: 2 },
    { id: 'pg', kind: 'db', at: [3.7, 9.3], tone: 'violet', icon: 'database', label: 'Postgres' },
    { id: 'ch', kind: 'db', at: [5.6, 7.4], tone: 'orange', icon: 'layers', label: 'ClickHouse' },
    { id: 'redis', kind: 'db', at: [7.5, 5.5], tone: 'rose', icon: 'gauge', label: 'Redis' },
    { id: 'disk', kind: 'disk', at: [9.4, 3.6], tone: 'sand', icon: 'disk', label: 'Disk' },
    { id: 'carrier', kind: 'tower', at: [11, 1.7], tone: 'orange', icon: 'antenna', label: 'Carrier' },
  ], wires: [
    { from: 'who', to: 'nginx' }, { from: 'nginx', to: 'api' },
    ...['pg', 'ch', 'redis', 'disk', 'carrier'].map(t => ({ from: 'api', to: t, dash: true })),
  ] };
}
function renderScreens(key) {
  const M = R.menus; document.title = `Every screen · ${R.name}`; tabs('screens');
  if (key) for (const [side] of SIDES) if ((M[side] || []).some(g => g.items.some(it => it.key === key))) mapState.side = side;
  store.set('side', mapState.side);
  const groups = M[mapState.side] || [];
  const all = groups.flatMap(g => g.items.map(it => ({ ...it, group: g.group })));
  const item = all.find(x => x.key === key) || all[0];
  const op = item?.ops?.[mapState.op] || item?.ops?.[0];
  view.dataset.lesson = '';
  const counts = all.reduce((a, it) => { for (const o of it.ops || []) a[NOT_BUILT[o.impl] ? 'no' : 'yes']++; return a; }, { yes: 0, no: 0 });
  view.innerHTML = `<main class="panel lesson screens">
    <div class="crumb">Every screen  /  ${esc(SIDES.find(s => s[0] === mapState.side)[1])}  /  ${esc(item?.group || '')}</div>
    <div class="head"><h1>${esc(item?.label || 'Every screen')}</h1><div class="chips"><span class="chip green">${ico('check')}${counts.yes} calls served in this app</span><span class="chip sand">${ico('alert')}${counts.no} not built yet</span></div></div>
    <p class="summary">${esc(item?.does || '')}</p>
    <div class="meta">${item?.route ? `<span>${ico('link')}<code>${esc(item.route)}</code></span>` : ''}${item?.page ? `<span>${ico('code')}<code>${esc(item.page)}</code></span>` : ''}</div>
    ${(item?.actions || []).length ? `<div class="actions">${item.actions.map(a => `<span>${esc(a)}</span>`).join('')}</div>` : ''}
    <section class="stagecard" aria-label="Request path"><div id="stage"></div><div class="legend" id="legend"></div></section>
    ${item?.starts ? `<div class="callout"><span class="ic">${ico('bolt')}</span><div><small>Where it starts</small>${esc(item.starts)}</div></div>` : ''}
    ${(item?.ops || []).length ? `<div class="scroll"><table class="ops"><thead><tr><th>Call</th><th>Handler</th><th>Touches</th></tr></thead><tbody>${item.ops.map((o, i) => `<tr data-op="${i}" class="${o === op ? 'on' : ''}" tabindex="0"><td><span class="meth">${esc(o.m)}</span><code>${esc(o.p)}</code></td><td>${NOT_BUILT[o.impl] ? `<span class="no">${NOT_BUILT[o.impl]}</span>` : `<code>${esc(o.op)}</code>${o.impl === 'mounted' ? ' <em>mounted route</em>' : ''}${o.file ? `<br><a href="${R.repo}${esc(o.file)}" target="_blank" rel="noopener">${esc(o.file)}</a>` : ''}`}</td><td>${esc((o.stores || []).join(', '))}</td></tr>`).join('')}</tbody></table></div>` : '<p class="summary">This screen makes no backend calls of its own.</p>'}
  </main>
  <aside class="side"><nav class="panel screenlist" aria-label="Screens">
    <div class="switch">${SIDES.filter(([k]) => M[k]).map(([k, t, short]) => `<button type="button" data-side="${k}" aria-pressed="${k === mapState.side}" title="${t}">${short}</button>`).join('')}</div>
    ${groups.map(g => `<h4>${esc(g.group)}</h4>${g.items.map(it => `<a href="#screens-${esc(it.key)}" ${it.key === item?.key ? 'aria-current="page"' : ''}>${esc(it.label)}<span>${(it.ops || []).length || ''}</span></a>`).join('')}`).join('')}
  </nav></aside>`;
  const scene = screenScene(mapState.side), built = op && !NOT_BUILT[op.impl];
  const touched = (op?.stores || []).map(x => STORE_NODE[x.split(' ')[0]]).filter(Boolean);
  active = Stage($('#stage'), { ...scene, legend: { fail: 'answered 404 / 501' } }, $('#legend'));
  active.set({ focus: ['who', 'nginx', 'api', ...touched], hot: built ? ['api'] : [],
    pills: op ? [{ at: 'api', text: `${op.m} ${op.p}`.slice(0, 34), icon: 'send', small: true }, ...(built ? [] : [{ at: 'nginx', text: op.impl === 'new' ? '404 not built' : '501 stub', warn: true }])] : [],
    flows: !op ? [] : built
      ? [{ path: ['who', 'nginx', 'api'], kind: 'msg', n: 2 }, ...touched.map((t, i) => ({ path: ['api', t], kind: 'ok', n: 1, delay: .9 + i * .2 })), { path: ['api', 'nginx', 'who'], kind: 'ok', n: 1, delay: 1.9 }]
      : [{ path: ['who', 'nginx', 'api'], kind: 'msg', n: 2 }, { path: ['api', 'nginx', 'who'], kind: 'fail', n: 1, delay: 1 }] });
  view.querySelectorAll('[data-side]').forEach(b => b.onclick = () => { mapState.side = b.dataset.side; mapState.op = 0; store.set('side', mapState.side); nav('#screens'); });
  view.querySelectorAll('[data-op]').forEach(r => { const pick = () => { mapState.op = +r.dataset.op; renderScreens(item.key); }; r.onclick = pick; r.onkeydown = e => { if (e.key === 'Enter') pick(); }; });
  drawTree(null);
  keys = null;
}

/* ---------- router ---------- */
let rendered = null;
function nav(hash) { if (location.hash !== hash) history.pushState(null, '', hash || location.pathname); render(); }
function go(L, i) { nav(`#${L.id}-${i + 1}`); }
function render() {
  rendered = location.hash;
  const h = decodeURIComponent(location.hash.slice(1));
  const m = h.match(/^(.*?)-(\d+)$/);
  closeDrawer();
  if (h === 'screens' || h.startsWith('screens-')) { const k = h.slice(8) || null; if (k) mapState.op = 0; renderScreens(k); return; }
  let L = byLesson[h], si = 0;
  if (!L && m && byLesson[m[1]]) { L = byLesson[m[1]]; si = +m[2] - 1; }
  if (L) renderLesson(L, si); else { view.dataset.lesson = ''; renderHome(); window.scrollTo({ top: 0 }); }
}
addEventListener('hashchange', () => { if (location.hash !== rendered) render(); });
addEventListener('popstate', () => { if (location.hash !== rendered) render(); });

/* ---------- search ---------- */
const index = [];
lessons.forEach(l => {
  index.push({ t: l.title, s: `${chOf(l).title} · lesson`, h: '#' + l.id, x: (l.title + ' ' + l.summary + ' ' + (l.learn || []).map(x => x.text).join(' ')).toLowerCase() });
  l.steps.forEach((s, i) => index.push({ t: s.title, s: `${l.title} · step ${i + 1}`, h: `#${l.id}-${i + 1}`, step: true, x: (s.title + ' ' + strip((s.body || []).join(' ')) + ' ' + strip(s.idea) + ' ' + (s.refs || []).join(' ')).toLowerCase() }));
});
for (const [side, name] of SIDES) (R.menus?.[side] || []).forEach(g => g.items.forEach(it => index.push({
  t: it.label, s: `${name} · ${g.group}`, h: '#screens-' + it.key,
  x: (it.label + ' ' + g.group + ' ' + (it.does || '') + ' ' + (it.route || '') + ' ' + (it.ops || []).map(o => o.op + ' ' + o.p).join(' ')).toLowerCase(),
})));
let sel = 0, hits = [];
function openSearch() { $('#searchdlg').classList.add('on'); const q = $('#q'); q.value = ''; doSearch(''); q.focus(); }
function closeSearch() { $('#searchdlg').classList.remove('on'); }
function doSearch(q) {
  const words = q.toLowerCase().split(/\s+/).filter(Boolean), ql = words.join(' ');
  const score = e => {
    if (!words.every(w => e.x.includes(w))) return 0;
    const t = e.t.toLowerCase(); let sc = words.reduce((a, w) => a + (t.includes(w) ? 3 : 1), 0);
    if (t === ql) sc += 20; else if (t.startsWith(ql)) sc += 8;
    return sc + (e.step ? 0 : 2);
  };
  hits = words.length ? index.map(e => ({ e, sc: score(e) })).filter(x => x.sc).sort((a, b) => b.sc - a.sc).slice(0, 30).map(x => x.e) : index.filter(e => e.s.endsWith('lesson')).slice(0, 10);
  sel = 0;
  $('#results').innerHTML = hits.length ? hits.map((e, i) => `<li><a href="${e.h}" aria-selected="${i === sel}"><b>${esc(e.t)}</b><span>${esc(e.s)}</span></a></li>`).join('')
    : `<li class="empty">Nothing matches “${esc(q)}”. Try a component (Coalescer, Settler), a screen (Campaigns) or a table (wallet_ledger).</li>`;
}
function pick(i) { const e = hits[i]; if (!e) return; closeSearch(); nav(e.h); }
$('#search').onclick = openSearch;
$('#q').addEventListener('input', e => doSearch(e.target.value));
$('#searchdlg').addEventListener('click', e => { if (e.target.id === 'searchdlg') closeSearch(); const a = e.target.closest('a'); if (a) { e.preventDefault(); pick([...$('#results').querySelectorAll('a')].indexOf(a)); } });

/* ---------- drawer (narrow screens) ---------- */
function closeDrawer() { document.body.classList.remove('drawer-on'); $('#menu').setAttribute('aria-expanded', 'false'); }
$('#menu').onclick = () => { const on = document.body.classList.toggle('drawer-on'); $('#menu').setAttribute('aria-expanded', String(on)); };
$('#scrim').onclick = closeDrawer;

/* ---------- keys ---------- */
addEventListener('keydown', e => {
  if ($('#searchdlg').classList.contains('on')) {
    if (e.key === 'Escape') closeSearch();
    else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); sel = Math.max(0, Math.min(hits.length - 1, sel + (e.key === 'ArrowDown' ? 1 : -1))); $('#results').querySelectorAll('a').forEach((a, i) => a.setAttribute('aria-selected', i === sel)); $('#results a[aria-selected=true]')?.scrollIntoView({ block: 'nearest' }); }
    else if (e.key === 'Enter') { e.preventDefault(); pick(sel); }
    return;
  }
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); openSearch(); return; }
  if (e.metaKey || e.ctrlKey || e.altKey || e.target.closest('input,textarea')) return;
  if (e.key === '/') { e.preventDefault(); openSearch(); return; }
  if (e.key === 'Escape') { closeDrawer(); return; }
  if (!keys) return;
  if (e.key === 'ArrowRight') { e.preventDefault(); keys.next(); }
  else if (e.key === 'ArrowLeft') { e.preventDefault(); keys.prev(); }
  else if (e.key.toLowerCase() === 'r') keys.replay();
  else if (e.key === ' ' && !e.target.closest('button,a')) { e.preventDefault(); keys.pause(); }
});

render();
}
