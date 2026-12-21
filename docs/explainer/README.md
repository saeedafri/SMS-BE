# SMSBE architecture

An interactive, illustrated course on this product, from the basics up: 54 lessons in 11
chapters. It starts with how business messaging and India's rules work, then the market,
our customers, competitors and go-to-market plan, then follows real messages, money and
delivery receipts through the real components, drawn as isometric scenes, one step at a
time. Every claim about Relay names the code behind it (`refs`); every claim about the
world names its source (`sources`). **Every screen**
traces each menu of the customer app and the operator console, and every API and callback
route, to the handler that answers it and the stores it touches.

Open `index.html` in a browser. It is plain HTML, CSS and JavaScript with no build step and
no server; the only thing it loads from the internet is the JetBrains Mono font.

## Files

| File | What it holds |
|---|---|
| `index.html` | The page shell. Loads every script in order. |
| `style.css` | All styles, light and dark. |
| `app.js` | The engine: routing, the stage and its packets, the lesson and explorer views, search. No content. |
| `iso.js` | The isometric drawing kit: blocks, databases, disks, crowds, phones, masts, lanes, wires, pills, icons. |
| `layout.js` | Measures what `iso.js` draws on screen: frames each scene, places callouts where nothing is, and lists every overlap. Shared by the page and the lint. |
| `lib.js` | The course name and the chapters, in order. |
| `product.js` | The home page (headline, intro, key facts, hero lesson, footer) and the screen explorer's settings. Everything product-specific outside the lessons. |
| `lessons/<chapter>.js` | The lessons of one chapter, one `RELAY.lesson({...})` each. |
| `menus.js` | Every screen and route, traced to its handler. Strict JSON after `RELAY.menus =`. |
| `CONTRACT.md` | The scene format: grid, node kinds, palette, the `ISO` API. |
| `WRITING_LESSONS.md` | How to write or convert a lesson, and the checks it must pass. |
| `explainer_test.go` | Checks the content against the code. Runs in `go test ./...`. |
| `lint.mjs` | Checks scene layout and step wiring. |
| `research/` | The evidence behind the outside claims (market, rules, competitors, onboarding, SMPP and throughput), each claim with its source and a confidence tag, plus the product inventory and the LLM council's verdict. Dated 2026-12-20: refresh before relying on prices or rules. |

## It is checked on every deploy

`explainer_test.go` runs inside `go test ./...`, which the deploy workflow runs before it
ships (once this folder is committed). It catches the mechanical drift; it cannot tell
whether a sentence is still true, so read the lessons a change touches. It fails when:

- **A code reference broke.** Lessons cite code as `'path::Symbol'`. The file must exist and,
  for Go, still declare the func, method (`Type.Method`), type, const or var. For other files
  the text must still appear in them.
- **A pinned value changed.** A reference can pin a Go constant's value,
  `'internal/sending/coalesce.go::coalesceMaxBatch=1000'`. The test fails when the number in
  the code changes, and the page shows the value beside the symbol.
- **An operation is missing or mislabelled.** Every generated handler, every 501 stub and
  every hand-mounted `/v1/...` chi route (except `/v1/dev/`) must sit on some screen in
  `menus.js`, with the right `Impl` and `File`.
- **A lesson file is not loaded.** Every `lessons/*.js` must be listed in `index.html`.

`lint.mjs` checks what Go cannot see: that nothing overlaps on screen in any step (two
shapes, a label and a shape, two labels, a lane under a node, a wire through a node, a
callout with no clear spot), that every node, lane, flow, pill and stat a step names exists,
and that every `sources` entry has a title and a link. Check one lesson with
`node docs/explainer/lint.mjs <lesson-id>`. Run both with:

```bash
make explainer
```

## When you change the backend

Update the course in the same change, so the deploy goes through:

1. **Renamed or moved a function, or changed a constant the course cites?** The test names
   the lesson and the reference. Point it at the new symbol or value, and reread that step.
2. **Added an operation or a route?** Add it to the screen that calls it in `menus.js` (or to
   a group on the `api` side if no screen does). Set `"Impl"`:
   - `true`: a generated strict handler, `func (s *Server) <Op>`. `"File"` is the file that declares it.
   - `"mounted"`: a chi route registered by a `mount<Area>Routes` function. `"File"` is the file with the `r.Get(...)` line.
   - `"stub"`: in the contract, answered 501.
   - `"new"`: only in the frontend's contract so far.
3. **Changed how something works** (a new step in the send path, a new worker, a new limit)?
   The test cannot see that. Edit the lesson that describes it, following `WRITING_LESSONS.md`.

## Where it is published

https://smsbe-architecture.vercel.app (public, marked `noindex` so search engines skip it).
The Vercel project `smsbe-architecture` is connected to this repo with Root Directory
`docs/explainer`, so **every push to `main` that changes this folder redeploys it** within a
minute or two; pushes that leave this folder alone are skipped. `vercel.json` copies only the
course files (`index.html`, `style.css`, `*.js`, `lessons/`) into `dist/` and serves that, so
`research/`, the tests and these notes are never published. A push to `main` also deploys the
backend to the Hostinger server, as usual.

## Building one for another product

The whole setup is the `product-explainer` skill (`~/.agents/skills/product-explainer`): the engine
template, a scaffold script, the agent briefs (mapping, research, LLM council, writing, layout,
fact-checking) and the browser test. This course is its reference instance.
