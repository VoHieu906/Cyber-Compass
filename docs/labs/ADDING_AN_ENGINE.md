# Adding a lab engine

A checklist for a new kind of lab (a new "engine"), written so you can follow it without reading the existing engines first. Everything named here exists today; the paths are from the repository root. The rules behind it are in [ARCHITECTURE.md §7 and §7.1](../ARCHITECTURE.md) and decisions D28, D73 to D81; the five engines that exist (`linux-shell`, `firewall-rules`, `http-inspector`, `evidence-review`, `incident-response`) are the examples if you want to see one.

## 0. What an engine is

An engine is a **pure, deterministic, in-memory function** of `(scenario, state, action)`. The scenario is the lab's data (it may hold answers). The state is what one learner's attempt has changed. An action is one thing the learner did (a command, a rule, a request). The engine answers with the new state and what the learner sees.

It never runs a process, reads a file, opens a network connection, reads the clock or a random number, or logs. A test (section 7) fails the build if its imports suggest otherwise. Everything else (checkpoints that are typed answers, conclusions, the debrief wrapper, the state cap, the replay of solutions) is shared and comes for free.

Decide first what the engine **is not**: it must not model human or social-engineering behaviour as something graded (D80), and it must not need anything outside the scenario.

## 0. Do you need an engine?

A new **command line tool** is not an engine. `linux-shell` reads its tools from the scenario (`vars`, `commands`, `outcomes`; [ARCHITECTURE §7.4](../ARCHITECTURE.md)), so a lab about `kubectl`, `gcloud` or a tool nobody has thought of yet is a YAML file and no Go. Add an engine only for a kind of work a command line cannot show, such as marking evidence or choosing between responses.

## 1. The package

Create `backend/internal/labs/engines/<name>/<name>.go`, `package <name>`, importing only the standard library (except the forbidden list in section 7) and `cybercompass/internal/labs/engine`. Define `type Engine struct{}` with these methods (the interface is `engine.Engine` in `backend/internal/labs/engine/engine.go`):

| Method | What it must do |
|---|---|
| `Key() string` | The engine's key: lowercase words with hyphens (`my-engine`). It is stored on every lab, in the file name of the schema and in the content file's `engine` field. Never change it later. |
| `Description() string` | A few sentences of plain Markdown for the AI authoring guide: what the engine simulates, what it is good for, the checkpoint kinds it adds, the limits an author must know (caps, refusals the validator makes) and **the exact JSON of every action a solution or decoy sends**, plus the shared `answer` and `conclude` actions. See an existing `Description()` for the shape. |
| `CheckpointKinds() []string` | The kinds of checkpoint this engine evaluates besides `answer` and `conclusion` (for example `traffic`, `read`). |
| `ValidateScenario(sc Obj) Errors` | What a JSON Schema cannot say about a scenario that already fits it: references between its parts (a checkpoint names an id that exists), address syntax, duplicate ids, size budgets, reachability. Problems are keyed by path **inside the scenario** (`checkpoints.0.route`). Each has a stable code (`duplicate_id`, `unknown_reference`, `invalid_address`, `too_large`, ...) and a message written for an author who pastes it back to a chatbot: say what was **expected** and what was **found** (`errs.Mismatch(path, code, subject, expected, found)` does both and fills `params.expected` and `params.found`), name places, and never repeat an answer. Return an empty `Errors` when valid. Anything that makes a lab impossible or ambiguous to finish belongs here: the validator is the only thing standing between a chatbot-written lab and learners. |
| `InitialState(sc Obj) Obj` | The state of an attempt that has not begun. Plain JSON types only (maps, lists, strings, `float64`, bool, nil): the state is stored as it is and read back as JSON. |
| `Apply(sc, state, action Obj) (Result, error)` | One action. The state passed in is a copy you may change and return. A **malformed or out-of-bounds action** returns `engine.Reject("message")` (the learner sees it as a 422 under `action`). Something a real tool would answer with an error (an unknown command, unsupported syntax) is **output, not an error**: return it in `Result.Output`. Never put a part of the scenario into the output or the state by reference (the provider copies the output, but keep the habit). |
| `CheckpointPassed(sc, state, checkpoint Obj) bool` | For each of your checkpoint kinds: has this state met it? Called after every action; it must be cheap and must not change anything. |
| `CitableIDs(sc Obj) []string` | Every id a `conclusion` checkpoint of this lab could cite as evidence. **Return an empty list to opt out**: the validator then refuses a `conclusion` on this engine. |
| `Citable(sc, state Obj) []Citable` | What the learner may cite right now (a subset of `CitableIDs`), each with a label to show. |
| `Debrief(sc, state Obj) Obj` | The reasoning behind the answers, shown once the lab is complete; `nil` when there is none. The caller (Phase 8) only asks after completion, but never put in `View` or `PublicScenario` what only the debrief may show. |
| `PublicScenario(sc Obj) Obj` | What the learner may see of the scenario. **Never** an answer, an indicator, an explanation, a hidden test case, a route table, a trade-off or where the story goes next. When in doubt, leave it out and add it to the debrief. |
| `View(sc, state Obj) Obj` | The learner's view of the state. Same rule. |

Rules every method follows:

- **JSON types**: numbers are `float64` (use `engine.IsInt` / `engine.Int` to read them), objects `engine.Obj`, arrays `engine.List`. Helpers: `engine.Str`, `Items`, `Map`, `AsMap`, `Strings`, `ToList`, `Clone`, `Errors` (`Add(path, msg)`), `Path(...)`, `Contains`.
- **Deterministic**: the same actions give the same output. Go randomises map iteration, so sort keys before they reach output, state or messages.
- **Bounded**: take the constants from `engine` (`MaxCommandLength` 500, `MaxPipeStages` 5, `MaxOutputBytes` 64 KB with `engine.CapOutput`, `MaxStateBytes` 256 KB (checked by the provider after every action), the 8 KB action cap and the 60 actions a minute (`engine.ActionsPerMinute` documents the `lab-actions` policy in `platform/ratelimit/gate.go`: change both together), `MaxPatternLength` 100, `MaxAnswerLength` 200). Cap every list in your state and every loop over learner input. Learner-supplied regular expressions go through `engine.CompileRegex` and nothing else (RE2, bounded repetition).
- **Text is text**: a line of a log, an email header or a response body is data the browser draws as text. Never interpret, fetch or execute it.
- **Keep `Reject` messages helpful**: they are shown to the learner and tell what is allowed.

## 2. Register it

Add `yourpkg.Engine{}` to `All()` in `backend/internal/labs/engines/engines.go`. That is the only registration: the provider, the validator, `content:check-labs` and the replay read the list.

## 3. The JSON Schema

Create `backend/contracts/labs/<key>.json` (JSON Schema draft 2020-12, `"title": "<key>"`, `"type": "object"`, `"additionalProperties": false` everywhere, every string with a `maxLength`, every array with a `maxItems`). It is the scenario's shape. Rules:

- `checkpoints` is an array (`minItems` 1, a `maxItems`) whose `items.oneOf` lists the shared `answer` checkpoint (copy its `$defs.answer` from an existing schema, for example `contracts/labs/http-inspector.json`) and one entry per kind of yours, each with `id`, `title`, `kind` (a `const`) and what the kind needs.
- Do **not** add the task map fields (`phases`, and `phase`, `type`, `optional`, `after`, `why` on a task): the validator adds them to every engine from `contracts/labs/core/plan.json` (D118), and the core handles completion, the map and the review. Your engine never reads them.
- Do **not** add `conclusion`: the validator adds the core `conclusion` checkpoint (`contracts/labs/core/conclusion.json`) to every engine's list on its own.
- Reuse the `id`, `title` and `hint` definitions of the existing schemas so ids look the same everywhere (`^[a-z0-9]+(-[a-z0-9]+)*$`, at most 60 characters).
- Add the key to the `engine` enum in `backend/contracts/content/lab.schema.json`, so a content file may name it, and to the two `engine` enums of `backend/internal/labs/openapi.yaml` (`LabSummary` and `LabDetail`), then run `go generate ./...` and `npm run api:types`: a response with an engine outside the contract fails validation.

The frontend validates the same scenarios in the admin editor; its mirror is hand-written (section 6).

## 4. Fixtures

Create `backend/contracts/labs/fixtures/<key>/`:

- `starter.json`: `{"scenario": {...}, "solutions": {"solutions": [...], "decoys": [...]}}`: a small **valid** lab with at least two solutions (different ways) and at least one decoy (a tempting wrong path that must not complete the lab). Authors copy it, so keep it believable and short. Solutions and decoys are lists of `{"name": "...", "actions": [{...}, ...]}` (up to 5 each, up to 200 actions per entry).
- `invalid.json`: a list of `{"name", "check", "set", "error"}`: `set` changes the starter at dotted paths (`{"scenario.default": "drop"}`; an index just past the end of a list appends; a path containing `/` keeps its last part whole), `error` is the path prefix the validator must report, and `check` is `"schema"` (the JSON Schema refuses it, so the frontend mirror must too) or `"reference"` (only your `ValidateScenario` catches it). Cover every rule: each bound, each enum, each cross-reference, each duplicate, each way a lab could be impossible to finish.
- Optional `system.json`: a larger valid example, when the starter leaves out much of what the engine can do. The lab guide prints it after the starter.
- Optional variants (`code-review.json` next to the evidence engine's starter) when the engine serves more than one style.

The Go test and the frontend's Vitest read the same files (`frontend/src/features/lab-admin/schemas.test.ts`).

## 5. Tests

Everything below runs with `docker compose exec api go test ./internal/labs/...`; most of it needs no code, only your fixtures.

**Automatic once the engine is registered and has fixtures** (in `backend/internal/labs/labs_test.go`, `hardening_test.go`): the starter validates and replays (every solution completes the lab, no decoy does); every `invalid.json` case is refused at its path; no action changes the scenario; the import scan (section 7); and every lab file under `backend/content/labs/` passes its own solutions and fails its decoys.

**You write** (in a new `engines_test.go` function or file in `backend/internal/labs`, table-driven, with expectations worked out from the rules and not copied from the engine's output):

1. **Every action**, valid, and every refusal (`Reject`) with its message.
2. **Every checkpoint kind**: passes only when it should, including the near-misses (a decoy-like state).
3. **Bounds**: each cap you document is enforced (the 21st rule, the long input, the state that would grow without end).
4. **Nothing leaks**: extend `TestNothingAnEngineShowsBeforeCompletionHoldsAnAnswer` (`hardening_test.go`) with what is secret in your engine (hidden test cases, indicators, routes, explanations) and assert it is absent from `PublicScenario` and the initial `View`.
5. **Determinism and purity**: the same actions give the same output; replaying twice gives equal states.
6. **A mutated solution fails**: remove the last action of a solution and check the lab is no longer complete (it proves the replay is not vacuous; see `TestAMutatedSolutionNoLongerCompletesTheLab`).
7. **Reachability, if your engine has a graph or search space**: a lab that cannot be finished, or only by more actions than a run allows, is refused by `ValidateScenario` (see `TestAnIncidentWhoseShortestWayToFinishPassesTheChoiceCapIsRefused`).

Add at least one real lab for the engine to `backend/content/labs/<slug>.yaml` (shape: `backend/contracts/content/lab.schema.json`) so `TestEveryLabOfTheContentFiles...` and `cybercompass content:check-labs` prove it end to end.

## 6. Everywhere else it appears

- **Authoring guides.** `Description()` is the engine's section of `backend/resources/content-format/LAB_AUTHORING_GUIDE.md` (section 6, "Engines") and the starter scenario is quoted there. The guide is generated: run `cybercompass content:format-guide` after changing `Description()`, the starter scenario, a checkpoint kind or a limit, and never edit it by hand. A guide that does not describe an action makes chatbots write labs that are refused. The general AI guide (`AI_AUTHORING_GUIDE.md`) only needs a mention if lessons may link to labs of the new kind.
- **Frontend** (hand-written until the lab screens are generated): add the key to `Engine` in `frontend/src/features/labs/types.ts`; a zod schema for the scenario in `frontend/src/features/lab-admin/schemas.ts` (`scenarioSchemas`; `schemas.test.ts` replays your fixtures against it); an icon in `labs/components/labs-list.tsx`; a console in `labs/components/lab-view.tsx` (registered by engine key; it draws data as text and **must not log**); optionally a scenario form in `lab-admin/components/engine-forms.ts` (an engine without one edits JSON); the display name under `labs.engines` in `frontend/src/i18n/messages/en.json` and `vi.json`.
- **Docs.** A short entry in [ARCHITECTURE.md §7](../ARCHITECTURE.md) (and a D-number if the engine changes a rule), a row in the CLAUDE.md §3 labs entry if it adds a rule, and this file if the process changed.

## 7. The import scan and the rules it enforces

`TestEnginesImportNothingThatTouchesTheOutsideWorld` (`backend/internal/labs/labs_test.go`) parses every non-test `.go` file under `labs/engine` and `labs/engines` and fails if one imports: `os`, `os/exec`, `os/signal`, `os/user`, `net`, `net/http`, `net/url`, `syscall`, `io/ioutil`, `io/fs`, `plugin`, `unsafe`, `database/sql`, `runtime`, `runtime/debug`, `path/filepath`, `log`, `log/slog`, `reflect`, `crypto/rand`, `math/rand`, `time`, or any package of another module (`cybercompass/internal/...` outside `internal/labs`). If a new engine genuinely needs something else, that is a decision to write down in ARCHITECTURE §7.1, not a line to add to the allow list quietly. The module boundary is enforced twice more by `backend/internal/app/archtest` and `.golangci.yml` (`depguard`).

## 8. The checklist

1. Decide the checkpoint kinds, the actions and what the learner may see. Write the `Description()` text first.
2. Package and `Engine` (section 1); register it (section 2).
3. Schema, and the `engine` enum of `lab.schema.json` (section 3).
4. `starter.json` with two solutions and a decoy; `invalid.json` covering every rule (section 4).
5. `go test ./internal/labs/...` is green with your table tests, the leak test and the mutation test (section 5).
6. One real lab in `backend/content/labs/`; `docker compose exec api cybercompass content:check-labs` prints `ok` for it.
7. Authoring guide section (section 6) and the frontend pieces (section 6).
8. `docker compose exec api go vet ./...`, the golangci-lint command in `backend/CLAUDE.md`, `npx tsc --noEmit`, `npx vitest run`, and the Playwright lab spec once the lab routes exist.
9. ARCHITECTURE §7 and the HANDOFF note.
