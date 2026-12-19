# SMSBE architecture

An interactive, illustrated course on how this backend works. 29 lessons in 7 chapters
follow real messages, money and delivery receipts through the real components, drawn as
isometric scenes, one step at a time, and name the code behind every step. **Every screen**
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
| `lib.js` | The course name and the chapters, in order. |
| `lessons/<chapter>.js` | The lessons of one chapter, one `RELAY.lesson({...})` each. |
| `menus.js` | Every screen and route, traced to its handler. Strict JSON after `RELAY.menus =`. |
| `CONTRACT.md` | The scene format: grid, node kinds, palette, the `ISO` API. |
| `WRITING_LESSONS.md` | How to write or convert a lesson, and the checks it must pass. |
| `explainer_test.go` | Checks the content against the code. Runs in `go test ./...`. |
| `lint.mjs` | Checks scene layout and step wiring. |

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

`lint.mjs` checks what Go cannot see: nodes on the floor and not on top of each other, and
every node, lane, flow, pill and stat a step names exists in its scene. Run both with:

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
