# Writing an isometric lesson

Each chapter is one file, `lessons/<chapter>.js`, holding one `RELAY.lesson({...})` call per
lesson. The data format, node kinds, grid and palette are in `CONTRACT.md`. The reference
lesson is `send-one` in `lessons/send.js`: copy its shape and tone.

## Converting a lesson from the flat course

The text of every lesson in the flat course this was converted from has been fact-checked against the code.
Keep it:

- Keep every step's `title`, `short`, `tag`, `body`, `idea` and `refs` (value pins such as
  `'path::Name=value'` included), and the lesson's `id`, `chapter`, `order`, `title`, `minutes`,
  `level`, `summary` and `learn`. Do not change facts. Tighten wording only where a paragraph
  runs past ~55 words.
- Use `'Insight'` where a `'Key idea'` step's point is an insight.
- Add per step: `changed` (1 to 3 lines, `+` new, `~` changed, `-` removed) and `pills`
  (0 to 3 callouts, 24 characters or fewer), using only facts already in that step.
- Stats get an `icon` (an `ISO.icons` name). Stat tones are `'bad'` or `'good'` only.
- The old `notes` become pills; drop `speed` and `allEdges`.

## Designing the scene

- Lay the story out so it reads left to right on screen. `gx` grows toward the lower right,
  `gy` toward the lower left; the floor runs from −1 to 13 on both axes.
- Blocks are about 2 × 2 tiles: keep node centres at least 3 tiles apart. A crowd slab is
  3 × 2. Nine to eleven nodes is plenty.
- Wires run along floor axes, using `via` points. No wire crosses a node or a lane.
- `show` builds the scene up step by step: list what exists in that step, and keep the step's
  `focus` and `hot` inside it. `hot` is the one node the step is about.
- Flows animate the real order of events the step describes: `msg` the message, `ok` a write
  or a reply, `fail` refused, `money` a wallet row, `dlr` a delivery receipt. Each pair of
  consecutive nodes in a flow's path must be joined by a wire.
- Use lanes for anything that waits in line or lives on a timeline: a queue, a journal, a
  window, a retry schedule.
- Choose tones by meaning and keep them the same across lessons: nginx `sand`; the API and
  its handlers `blue`; the send pipeline `blue` or `mint`; Postgres `violet`; ClickHouse `orange`;
  Redis `rose`; disk logs `sand`; carriers `orange`; customers and phones `mint` or `slate`;
  operators `slate`.

## Nothing may overlap

What a reader sees must be tidy: no two shapes touching, no label running into another shape or
label, no lane under a node, no wire through a node it does not connect, every callout in a clear
spot. `lint.mjs` measures this on screen, step by step, from what `iso.js` actually draws
(`layout.js`), and fails on any of it. Check one lesson with `node docs/explainer/lint.mjs <id>`.

Ways to get to zero, in order of preference:

- Show less at once. `show` limits a step to what it is about; only shown things are checked.
- Space nodes out: blocks need 4 or more tiles between centres when they sit on the same screen
  row (`gx − gy` close) or one is in front of the other (`gx + gy` close). The floor runs from
  −1 to 13 on both axes; the camera frames whatever you use.
- Make nodes smaller: `size: 1.6` and `height: 0.9` for a block that is not the step's focus.
- Shorten node labels and subs (they are names, not facts; the facts live in the step text).
- Route wires around nodes with `via` points; move lanes clear of nodes.
- Pin a pill to a floor point `at: [gx, gy, gz]` in open space, or drop a pill whose fact is
  already in the step text.

## Checks before you are done

- `node --check` on the file.
- `node docs/explainer/lint.mjs <id>`: zero errors, including zero overlaps.
- The layout check: unique ids, every referenced id exists, coordinates in `0…11`, centres at
  least 3 tiles apart, footprints and lanes clear of each other, every flow pair joined by a
  wire, every focused or hot id inside `show`, pills of 24 characters or fewer, stat ids
  declared.
- The text comparison against the flat course this was converted from: identical titles, shorts, bodies,
  ideas, refs and learn items.
- From the repository root: `PATH="$HOME/sdk/go1.26.12/bin:$PATH" go test ./docs/explainer/`
  stays green.
