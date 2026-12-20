# Isometric review page: the contract between its three parts

SMSBE architecture is drawn in an isometric, illustrated style. Its parts are written
against this contract:

| File | Owner | What it is |
|---|---|---|
| `iso.js` | shape kit | Pure drawing functions. Returns SVG strings. No DOM, no state. |
| `lessons/<chapter>.js` | lessons | Each lesson as data: `RELAY.lesson({...})`. |
| `index.html`, `style.css`, `app.js` | shell | Layout, step engine, packets, panels. Calls `ISO.*`. |

All drawing is original: no code, artwork or text from any other site.

## Canvas and projection

- SVG `viewBox="0 0 1000 640"`. The floor is an isometric grid; positions are grid
  coordinates `[gx, gy]` (and height `gz` where needed), not pixels.
- `ISO.proj(gx, gy, gz = 0)` → `{ x, y }`:
  `x = 500 + (gx - gy) * 44`, `y = 110 + (gx + gy) * 25.4 - gz * 50.8`.
  One tile is 50.8 px along each axis. Useful floor range: `gx, gy` in `0…11`.

## Palette (CSS custom properties, defined by the shell, used by the kit)

The kit never hard-codes colours: it writes `var(--…)` so light and dark themes work.

- Ground: `--paper`, `--card`, `--grid` (floor lines), `--ink` (wires, lane labels, pill text: things on the floor), `--muted`.
- `--edge`: shape outlines and any text or icon drawn on a node's faces. Dark in both themes, because the pastel faces stay pastel in dark mode.
- Tones, each with three faces and an ink: `--t-<tone>-top`, `--t-<tone>-left`,
  `--t-<tone>-right`, `--t-<tone>-ink`, for tones
  `green`, `blue`, `violet`, `orange`, `sand`, `mint`, `rose`, `slate`.
- Packets: `--pk-msg` (message), `--pk-ok` (reply), `--pk-fail`, `--pk-money`, `--pk-dlr`.
- `--pop`: the hard offset shadow colour (ink in light, translucent black in dark).

## `window.ISO` API

```js
ISO.proj(gx, gy, gz)                 // → {x, y}
ISO.floor()                          // → svg: the faint isometric floor grid for the whole canvas
ISO.node(n, state)                   // → svg <g> for one node (see kinds below)
ISO.anchor(n, side)                  // → {x, y} screen point where wires meet the node;
                                     //   side: 'top' (default, centre of the top face) or 'base'
ISO.wire(points, opts)               // → svg path along floor points [[gx,gy],…] or screen {x,y};
                                     //   opts: { dash, arrow, dim }
ISO.lane(from, to, label, opts)      // → svg: a dashed isometric strip on the floor between two grid
                                     //   points, with `label` set along it in small caps, rotated to the
                                     //   strip's direction (a queue, a journal, a window)
ISO.pill(x, y, text, opts)           // → svg: a rounded label with a hard offset shadow; opts:
                                     //   { icon, tone, warn, small, anchor: 'middle'|'start' }
ISO.icon(name, x, y, size)           // → svg: a line icon centred on x,y
ISO.icons                            // → the list of icon names
```

`state` = `{ dim: bool, hot: bool, focus: bool }`. Dim: faded to ~30%. Hot: brighter fill and a
thicker outline (the node the step is about). Focus: normal, full opacity.

### Node kinds (`n.kind`)

Every node: `{ id, kind, at: [gx, gy], tone, icon, label, sub }`. Labels are short
(≤ 14 characters a line; `\n` allowed once). The kit draws the label on the node's front faces or
just below it, so it never overlaps a neighbour placed two tiles away.

| kind | Looks like | Extra fields |
|---|---|---|
| `block` | A chunky isometric block with softly bevelled edges, icon on the top face, label on the front | `size` (footprint in tiles, default 2), `height` (default 1.1) |
| `db` | An isometric cylinder (a database), rings on the side | `size` (default 1.6) |
| `disk` | A short stack of three plates (a log on disk) | `size` (default 1.6) |
| `crowd` | A raised slab with little people standing on it (customers, callers) | `count` (people, default 12), `size` ([w, d] tiles, default [3, 2]) |
| `phone` | A handset standing upright, screen lit | — |
| `tower` | A carrier mast on a small base (an operator's SMSC) | — |
| `server` | A customer's own server: a slim rack box | — |

People are simple: a round head and a rounded body, outlined in ink, bodies in a mix of the tone
colours.

### Icons (`ISO.icons`)

At least: `server`, `globe`, `lock`, `key`, `shield`, `gauge`, `clock`, `wallet`, `coin`,
`database`, `disk`, `antenna`, `phone`, `users`, `check`, `x`, `send`, `inbox`, `bolt`,
`layers`, `filter`, `receipt`, `refresh`, `cpu`.

## Lesson data (`lesson.js`)

```js
RELAY.lesson({
  id, chapter, title, minutes, level, summary,
  learn: [{ text, at }],
  stats: [{ id, label, icon }],             // icon: an ISO icon name
  scene: {
    nodes: [ /* ISO node objects */ ],
    wires: [{ id, from, to, via: [[gx,gy],…], dash }],   // from/to: node ids
    lanes: [{ id, from: [gx,gy], to: [gx,gy], label }],
  },
  steps: [{
    title, short, tag,                      // tag: 'Problem' | 'How it works' | 'Key idea' | 'Case' | 'Insight'
    body: [ html… ], idea, refs: ['path::Symbol'],
    show: [ids], focus: [ids], hot: [ids],  // node/lane ids
    flows: [{ path: [node ids], kind: 'msg'|'ok'|'fail'|'money'|'dlr', n, delay, once, label }],
    pills: [{ at: nodeId | [gx,gy,gz], text, icon, tone, warn }],   // callouts floating above the scene
    stats: { statId: value | { v, tone: 'bad'|'good' } },
    changed: [{ sign: '+'|'~'|'-', text }],  // "What changed" list in the step panel
    sources: [{ title, url, date }],         // outside evidence (regulators, vendors, filings), shown under "Sources"
  }],
});
```
