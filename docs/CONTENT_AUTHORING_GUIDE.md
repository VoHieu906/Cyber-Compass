# Content authoring guide

How to write CyberCompass lessons: choosing blocks, writing them well, and getting them live. It is for admins writing in the console at `/admin/lessons`, and for developers maintaining the content files in `backend/content`.

The two pilot courses, **Networking Fundamentals** and **Security Fundamentals**, use every block type described here. When in doubt, open one of their lessons in the editor and copy what works.

## 1. Content rules

### Audience and language

- **Take the audience and the level from the course overview**: the course's summary, difficulty (1 beginner, 2 intermediate, 3 advanced) and objectives. CyberCompass teaches cybersecurity and general engineering, at more than one level. Above beginner level, rely on what the course's prerequisites teach instead of teaching it again.
- **Use plain words at every level.** Short sentences, concrete examples (an unpatched VPN appliance, not "a vulnerable asset"), and every new term defined where it first appears, in bold. Many learners read English as a second language.
- **Security angle.** In a cybersecurity course, every lesson answers "why does this matter for security?": how an attacker abuses it, or how a defender uses it. In other courses, include it only where it is natural.
- **Be accurate.** Check numbers, protocol details and identifiers (ports, RFCs, ATT&CK ids) against a primary source.
- **Never use a real host in an example**: use `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24` and `example.com`. Private addresses (such as `192.168.1.0/24`) are fine inside a local network.
- Write content in English.

### Visuals and completeness

Visualise every concept, and show it again from another perspective. Choose the simplest visual that shows its structure, order, space or behaviour; never decorate. In theory- or calculation-heavy chapters, complete and connected explanations come before brevity. The text must still make sense without the visuals.

A concept is an idea the lesson sets out to teach, usually one from its objectives, not every term it mentions. The other perspective can be a worked example, a comparison, an analogy or a different kind of diagram. When an objective names a group, such as five attacks, treat the group as one concept: two views for the group, and more only for a member that is hard on its own.

"Another perspective" means a different block type or a different question about the same concept, not the same picture twice. Keep one idea per block: split a long explanation into connected blocks, and never shorten it by dropping a step.

A lesson holds at most 60 sections. Split a lesson that would pass that into two, each with its own objectives.

### Recaps and other callouts

After a dense block, add a `callout` with `"tone": "recap"` that says the same thing another way. A block is dense when it is prose of more than about 250 words, has more than 6 steps, or introduces three or more new terms. When several dense blocks in a row explain one concept, write one recap after the last of them. A recap is 2 to 4 sentences from one angle: an analogy, why it matters, the attacker's view, the defender's view, or a one-line mental model. Never repeat the block's own sentences, and never add a recap after a short block: an analogy that helps there belongs in the text itself. There is no limit on recaps per lesson.

Use at most two `fun-fact` callouts in a lesson, and never one in the middle of a procedure. Use `info`, `tip` and `warning` only where the reader needs them at that point; if most sections have one, they stop being noticed.

A fun fact holds one memorable association: an analogy, a surprising comparison or a short story about how something came to be. An analogy needs no source. An anecdote ("the inventor got the idea from…") is a claim and needs a real one. Call a popular legend a legend.

The page prints "In other words" above a recap and "Fun fact" above a fun fact, so start the text with the sentence itself, not with that label. A recap needs no heading.

### Sources

Cite the source of a fact in the `sources` of the section that states it. Use the lesson's `resources` only for further reading. Never invent a citation, URL, author, title or section number. If you know a source exists but could not check its address or the passage, keep its real `kind` and add `"note": "needs verification"`. If you are not sure the source exists, leave it out and tell the administrator which fact has no source.

Learners can see `note`; it can also hold a short remark for them ("free online", a page number). The administrator checks a source marked "needs verification" and removes that note before publishing.

- **Prefer primary sources**: the RFC or standard, the project's or vendor's own documentation, a paper, a textbook. A blog post that summarises an RFC is worse than the RFC. If you cannot read the standard itself, cite a textbook or vendor document you did read.
- A community thread (Stack Overflow, Server Fault, a mailing list) is acceptable for practical detail, with `"kind": "community"`.
- Each block's entry says whether it **states facts**. A section that states facts needs at least one source; a section holds at most 8.
- Every figure is a claim. Take it exactly from what you read, and say when it is approximate or only an example. Arithmetic you work out yourself needs no source of its own: show the steps, and cite the rule it applies.

## 2. Choosing a block

| To show | Use | For example |
|---|---|---|
| An explanation, a list, links | `prose` | What a process is |
| A recap, tip, warning or fun fact | `callout` | The same idea as an analogy |
| A procedure or a worked calculation | `steps` | Splitting a /26 |
| A command, script, log or config file | `code` | `dig example.com` |
| A screenshot or figure | `media` | A tool's window |
| Layers, each with details | `layer-stack` | The OSI layers |
| Layers built on lower layers, or one pattern repeated at smaller scales | `layer-stack` with `uses` | Nested caches |
| Who sends what to whom, in order | `sequence` | The TCP handshake |
| A process or decision | `flow` | Triage of an alert |
| A cycle in which each step moves the next | `flow` with `"layout": "loop"` | Congestion control |
| A hierarchy | `tree` | The DNS tree |
| Devices, links and zones | `topology` | A DMZ |
| 2 to 4 things attribute by attribute | `comparison` | TCP and UDP |
| Events in time order | `timeline` | An attack, hour by hour |
| Bits and the fields they form | `bitfield` | An address and its mask |
| A calculation the learner tries: subnets, file permissions or password strength only | `calculator` | Subnetting |
| Values that change step by step | `step-through` | Registers during an instruction |
| Things along one scale | `spectrum` | Memory latency |
| A trade-off with settings in between | `tension` | A short or long time slice |
| Things grouped by what they share | `cluster` | Techniques by tactic |
| Practice questions | `knowledge-check` | The end of a lesson |
| Space or movement | `scene-3d` | A packet crossing devices |
| 3D that a scene cannot express | `script-3d` | A custom simulation |
| The CIA triad | `diagram` | The CIA triad |

Choose by what the point is: a comparison beats a 3D scene for a list of differences, and a sequence beats a flow when the point is who sends what to whom.

## 3. Writing each block

Limits are enforced when you save. The editor shows them in each block's **Field reference** and flags problems as you type, and a diagram block shows a **live preview** of exactly what learners will see.

### In the editor

- **Sources** are the Sources list on each block. Readers see them in a collapsed "Sources" list under the section.
- **Icons** are picked in the editor; the admin **Icons** page lists them all, with search.
- **Images** are uploaded from the block, or written as a file path in a content file (section 4c).
- **Which blocks count as visuals** in the lesson list is fixed by the block registry; a knowledge check is practice, not a visual.
- **3D scripts** can be switched off by the operator (`CONTENT_SCRIPTED_3D=false`); [SANDBOXED_3D.md](SANDBOXED_3D.md) explains how both 3D blocks are isolated.
- Check the preview at phone width too: a wide topology scrolls inside its own box, and circles and rings become cards and lists.

### Text format

These fields take inline markup: a lesson's takeaways, `prose`, `callout` and `steps` text, `comparison` values, `timeline` details, `step-through` texts, `spectrum` details, `tension` descriptions and texts, and everything in a `knowledge-check`. Every other field, headings included, is plain text and shows markup as typed.

- Inline markup is `**bold**`, `*italic*`, `++underline++`, `` `code` `` and `[label](https://…)`. The first three combine. No HTML: it is shown as text.
- Use **bold** for a term where you define it, *italic* for the title of a work or light emphasis, and ++underline++ rarely, for a word the reader must not miss: readers take underlined text for a link.
- A marker touches the words it marks. A marker without a partner is shown as typed, so `2 * 3` is safe, but write code, commands and file patterns as `` `code` ``.
- Always link with `https://`. An `http://` link is refused in `prose`, and elsewhere only its label is shown.
- There is no formula markup. Write exponents and subscripts with Unicode characters (`2⁻³`, `x₁`) in every field.
- Only `prose` has paragraphs and lists. Separate paragraphs with a blank line. A list is a paragraph of its own in which every line starts with `- ` or with `1. `, `2. ` and so on. Lists do not nest, and there are no Markdown headings or tables.

### Headings

A heading becomes an entry in the lesson's "On this page" list, so make it short and specific ("TCP and UDP", not "More details"), at most 160 characters. On a callout it is the callout's title and is not listed.

`heading_level` is 1 (leave it out), 2 or 3. A heading goes at most one level deeper than the heading before it, so the first is level 1 and 1 is never followed by 3. Use levels 2 and 3 for a real sub-topic of the heading above. A section without a heading belongs to the heading above it; that section and a callout never have a level.

### Colours

Nodes of `flow` and `tree`, devices of `topology` and items of `cluster` take an optional `color`; so do the edges of `flow` and the links of `topology`. A tree child also takes `edge_color`, for the line from its parent (`edge_color_on_root` on the root). A colour is a slot from `k1` to `k6` (blue, amber, violet, teal, magenta, olive), never a hex value.

- Colour at most two or three groups, for one idea the reader should see at a glance, such as one path through a flow. Leave most nodes uncoloured. Do not colour what a `kind`, a zone's `tone` or a group already shows.
- When a colour means something, add a `legend`: `[{"color": "k1", "label": "Automatic"}]`. Then each slot appears once (`duplicate_color`), every colour used is in the legend (`color_not_in_legend`) and every entry is used (`unused_legend_color`).
- Colour is never the only signal: the text must say it too.

### Icons

`callout`, `steps` items, `comparison` columns, `tree` nodes, `layer-stack` layers, items and scopes, `timeline` events, `spectrum` markers, `cluster` items, `flow` nodes and `topology` devices take an optional `icon`: one id from the icon list. Any other id is refused (`unknown_icon`).

- Use an icon only where it names a recognisable concept, and the same id for the same concept everywhere. The text beside it must say the same thing. There are no brand logos.
- In `topology` and `cluster`, `icon` replaces the picture that `kind` would give.
- Two icons are accepted but not drawn (`icon_not_drawn`, a warning): on a `flow` node of kind `decision`, and on an item of a three-group `cluster` drawn as circles.

### `prose`: Text

Paragraphs and lists; see "Text format". Keep one idea per block, and give a long explanation several blocks with their own headings.

### `callout`: Callout

- `info`: context the reader needs here. `tip`: a memory aid or shortcut. `warning`: an attack or a common mistake. `recap` and `fun-fact`: see "Recaps and other callouts".
- The text is one paragraph, without lists.

### `steps`: Steps

An item is a string, or `{"text": "…", "icon": "terminal"}`. Items are numbered for you, so do not write the numbers. In a worked calculation, show the values of every step and end with the result.

### `code`: Code

The text is shown exactly as written. `language` decides the colours:

- **`bash`** or **`powershell`**: commands or a script, with no prompt and no output. Continue a long command with a trailing `\` in `bash`.
- **`console`**: a terminal session. Every command starts with `$ ` (or `# ` for root); every other line is output. A `bash` block whose first line starts with `$ ` is read the same way, and `PS C:\> ` prompts work in `powershell`.
- `python`, `c`, `cpp`, `go`, `javascript`, `typescript`, `java`, `rust`, `php`, `sql`, `yaml`, `json`, `toml`, `ini`, `css`, `dockerfile` and `asm` are coloured too.
- Common short names work too (`sh`, `py`, `js`, `yml`). `text`, `markdown`, `html`, `http` and any label not known are shown plain.

One command per line, in lines short enough to read on a phone.

### `diagram`: Bespoke diagram

Its `key` names a diagram built into the platform. The only key to use is `cia-triad`; its `data` follows the second schema below, with the three properties in the order confidentiality, integrity, availability. For any other drawing use the other blocks.

### `media`: Image

`media` is one of two things:

- the uuid of an image that is already on the platform, as an export shows it; its alt text is stored with it. Never invent one;
- a new image, only in a zip package: `{"file": "media/osi-layers.png", "alt": "What the image shows"}`.

Alt text says what a reader should learn from the image, in 3 to 250 characters.

### `layer-stack`: Layer stack

**A plain stack.** `layers` from top to bottom, as shown (OSI: 7 first). Only `name` is required. Usually give each layer a `tag` (its number), a `description` of one or two sentences and, where useful, a `meta` (the data unit), `tags` (examples, named by `tags_label`), `facts` and a `note` (`warning` suits an attack at that layer).

**Recursive layers** sit on several machines and are built on lower layers:

- `scopes` are the columns, such as machines or zones. Without them there is one full-width column.
- `uses` lists the lower layers a layer is built on, by `id`; no layer may use itself, directly or through others (`uses_cycle`). Depth follows from `uses` and is never written. Without `uses`, the layers keep your order.
- `span` lists the scopes a layer covers (all when left out). An item's `at` must be one of them (`at_outside_span`).
- `via` names the item of this layer that is built from the layers it uses, so it needs `uses` (`via_without_uses`). `repeats` says what the layer repeats from its neighbour: write it, it is the point of the block. `pattern` says it once for the whole drawing.
- `open` marks a layer that continues beyond the drawing; `open_label` names where to, and only goes with `open`.
- Two layers overlap at a scope when a higher layer uses both there. Add an `overlaps` entry only to explain one; both layers must span its `at` (`overlap_not_shared`).
- `layer_kinds` and `item_kinds` show repetition: layers of one kind share a colour, items of one kind share a shape. No two layer kinds have the same colour (`duplicate_color`), and no two item kinds the same shape and colour (`duplicate_marker`).
- Lines between items at the same scope are drawn for you. Add a `links` entry, with a label, only for a relation those lines do not show. `from` and `to` are item ids that only one layer has (`ambiguous_id`), different from each other (`link_to_itself`), once per direction (`duplicate_link`). `link_kinds` name the links in the legend; no two have the same style and colour. Give a link the `style` of its kind.

Every id is unique in its list, and every id you refer to exists.

### `sequence`: Sequence

- 2 to 5 `actors`, then the `messages` in order. A message goes between two different actors.
- Keep `label` to a word or two (`SYN`) and `detail` very short (`seq=100`): they must fit between the actors. The explanation goes in `explanation`.
- `states` shows actors' states after the message, by actor id.
- For a broadcast, send the message to the actor that answers and write "broadcast" in `detail`.

### `flow`: Flow

- A node's `kind` is `start`, `step`, `decision`, `end` or `lever` (something the reader can change). Label the edges that leave a decision ("Yes", "No").
- An edge joins two different nodes (`same_ends`) and is listed once (`duplicate_edge`). An edge may go back to an earlier node.
- Keep labels to a few words and put the reason in `detail`, which opens when a learner selects the node. Layout is automatic; `"direction": "right"` suits a short, wide flow.

**A feedback loop** has `"layout": "loop"` and `loop`: the node ids of the ring, in order.

- Every step of the ring needs an edge, and so does the way back from the last node to the first (`loop_edge_missing`). No other edge joins two ring nodes (`loop_chord`): draw it through an outside node, or in a second flow. A node outside the ring needs an edge to or from it (`loop_detached`).
- An edge's `effect` is `same` or `opposite`: which way the next step moves. When every edge of the ring has one, write `loop_kind`: `balancing` for an odd number of `opposite` edges, otherwise `reinforcing` (`loop_kind_mismatch`). Never write `loop_kind` without effects that show it.
- `"delay": true` on an edge says its effect comes later.
- `loop`, `loop_kind` and `loop_label` only go with the loop layout.
- The circle is drawn for about six nodes with short labels. A longer loop, or a narrow screen, shows a list instead, so never rely on the circle.

### `tree`: Tree

Exactly one node has no `parent` (`root_count`), and parents never form a loop. Children appear in the order you list them. `note` is a short second line, such as an id or a type; `detail` opens when a learner selects the node.

### `topology`: Network topology

- `x` and `y` are percentages (0 to 100) of the canvas; a zone's `x` and `y` are its top left corner, and the zone must stay inside the canvas (`outside_canvas`). Ids are unique across zones and devices together.
- Leave about 18% between zones vertically, and keep devices at least 8% inside a zone's edges, so that labels fit. `"aspect": "4:3"` gives more height.
- `kind` picks a device's picture. `address` is drawn under the label, so keep it short; put the explanation in `detail`.
- A link joins two different devices and has no arrow; to show a direction, use a `sequence` or a `flow`. Its `style` is `wired`, `wireless` or `vpn`.

### `comparison`: Comparison

A column is a string, or `{"label": "TCP", "icon": "link"}`. Every row has exactly one value per column (`column_count`). Keep a value under about 15 words.

### `timeline`: Timeline

Events in time order. `when` is free text (`09:02`, `1983`).

### `bitfield`: Bit field

Each field's `bits` are written as 0s and 1s, at most 64 bits in a row (`row_bits`). Use `tone` to tell fields apart, and `show_decimal` when each field is a meaningful number, such as an octet. The block does not show what each bit is worth: put place values in a `comparison`.

### `calculator`: Calculator

`initial` is an optional starting value that shows the case you just explained: an address with a prefix for `cidr` (`192.168.1.10/24`), octal digits or letters for `chmod` (`754`, `rwxr-xr--`), and any text for `password-entropy`, never a real password.

### `step-through`: Step-through

Use **the same `state` labels in every step**: values that changed since the previous step are highlighted, which is the point of the block. `parts` is a row of labelled boxes, such as headers wrapped around data.

### `spectrum`: Spectrum

- `scale` is `linear`, `log` (values across orders of magnitude) or `ordinal` (an order without numbers, such as privilege rings).
- On `linear` and `log` every marker has a `value` (`value_required`), greater than 0 on `log`. On `ordinal` there are no values, `unit` or `bands`, and markers are spaced in the order you write them.
- `unit` is `ns` for nanoseconds or `B` for bytes, which are scaled for reading (`B` is decimal: 1 kB is 1000 B). Any other unit is shown as written; for KiB or MiB, write the values in that unit.
- A band runs from a lower to a higher value, inside the markers' range (`band_outside`), and never overlaps another (`band_overlap`).
- Learners compare two markers to see how many times bigger one is, so never invent a value to fill the scale. Write "about" in `note` for an approximate value.

### `tension`: Tension

- `position` runs from 0 (fully favours `left`) to 100 (fully favours `right`) and rises strictly from one setting to the next (`position_order`). It sets how far the balance tilts, so it need not be evenly spaced.
- `left_effect` and `right_effect` are one plain sentence each: what that side gains or loses at this setting.
- `initial` names the setting shown first. `recommended` marks a sweet spot; use it only when the source says there is one.
- Both sides must be real. If one side always wins, it is a recommendation, not a trade-off.

### `cluster`: Cluster

- `common` says what every member of a group shares: it is the point of the block. Every group needs at least one item (`group_empty`).
- An item is in one or two groups. Put it in two only when the source does, and name that source in its `detail`.
- Two or three groups are drawn as overlapping circles, with at most 6 items in one region (`region_full`). With more than 3 in a region they are shown as cards (`region_cards`, a warning), as are four to six groups and every phone, so never rely on the circles.
- `ref` is a security identifier: `T1557`, `T1557.002`, `CWE-79`, `CVE-2021-44228` or `CAPEC-94`. Write only the identifier; the platform makes the link.

### `knowledge-check`: Knowledge check

- Ungraded practice, ideally at the end of a lesson. Ask the learner to apply the idea, not to recall a sentence.
- At least one option is correct (`no_correct_option`); with several, the learner is told to choose all that apply. Prefer 3 or 4 options, and make the wrong ones mistakes a learner might really make.
- To stress a word in a `prompt`, such as "not", use `++underline++`: the prompt is already heavy, so bold barely shows.
- `explanation` says why the answer is right. It is shown after a right and a wrong answer.

### `scene-3d`: 3D scene

Use 3D when space or movement is the lesson.

- `description` must stand on its own: it is what a screen reader gets, and what everyone gets where 3D cannot run. Describe what is shown and what the steps explain.
- Coordinates are `[x, y, z]` with y up; `rotation` is in degrees. Place the camera so that the objects fill most of the view.
- Label objects with `text`; put explanations in `info` (click to read) and in guided `steps`. A `group` holds other objects through their `parent`.
- Ids are unique, parents never form a loop, and every id in `links` and `steps` exists. Fewer than ten objects is usually best.

### `script-3d`: 3D script

Use it only when a `scene-3d` cannot express the idea: an operator can switch scripts off, and learners then get only the `description`, which must stand on its own.

`code` is Three.js JavaScript that runs once, with these names ready: `THREE`, `scene`, `camera`, `controls`, `renderer`, `onFrame((delta, elapsed) => …)` for animation, `label(text, { color, scale })` for a text label to add to the scene, `theme` (`"light"` or `"dark"`) and `reducedMotion`. There is no network, page or timer, and setup must finish within 3 seconds.

## 4. Getting content live

### In the admin console (most changes)

1. **Lessons → New lesson**, or open an existing one. You always edit a **draft**; learners keep seeing the published version.
2. Add blocks from the grouped menu. Each new block starts from a working example: edit it rather than starting from empty.
3. **Save draft** (Ctrl+S) often. Problems are shown next to the field they concern.
4. **Preview** shows the draft exactly as learners will see it.
5. **Publish** with a short note. Every publish is a revision; **History** can restore any earlier one into the draft.

If someone else saved the lesson after you opened it, your save is refused rather than overwriting their work. Load the latest version and reapply your change.

**Broken blocks (F20, D105).** A block that no longer passes its checks (an old block type, or one a package brought in with mistakes) is kept exactly as it was, never lost. Its card has an amber dashed border and says why; learners see "This part of the page can't be shown" in its place. The lessons and posts lists mark such documents ("2 broken blocks") and can show only them; Course structure marks the lesson, its chapter and the course. Fix the block (the form, or **Edit as JSON**) and save: once it passes, the mark goes. You can still publish with broken blocks: the publish dialog lists them with a link to each.

### In content files (seed content, reviewed in git)

Content files are **YAML** in `backend/content/` (F8, D87), each checked against its JSON Schema in `backend/contracts/content/` (the first line of every file names it, so editors with a YAML language server validate as you type). Courses live in `backend/content/courses/<course>.yaml`. A section is written as

```yaml
- type: prose
  heading: What a network is
  payload:
    text: |-
      A computer network is a group of devices that exchange data...
```

with an optional `key` before `payload` and `sources` after it; `payload` follows the block's schema (`backend/contracts/blocks/schemas/<type>.json`). Never write a `uuid` for a new section.

| File | Schema in `backend/contracts/content/` |
|---|---|
| `domains.yaml`, `topics.yaml`, `careers.yaml`, `assessment.yaml` | the same name, `.schema.json` |
| `courses/<slug>.yaml` | `course.schema.json` |
| `exercises/<course>.yaml` | `exercises.schema.json` |
| `posts/<slug>.yaml` | `post.schema.json` |
| `labs/<slug>.yaml` | `lab.schema.json` (the `scenario` follows its engine's schema in `backend/contracts/labs/`) |

- Start the file with its schema line, for example `# yaml-language-server: $schema=../../contracts/content/course.schema.json`.
- Put multi-line text and code in literal blocks: `text: |-`, then the lines indented two more spaces. Nothing needs escaping there.
- Quote any value YAML would read as something else: dates (`published_at: "2026-11-01"`), `yes`, `no`, `on`, `off`, `null`, numbers meant as text, and anything starting with `*`, `&`, `!`, `%`, `@`, `` ` ``, `{`, `[` or `#`.
- Indent with two spaces, never tabs. A key appears once per object.

```bash
docker compose exec api cybercompass content:import             # validate and load every content file
docker compose exec api cybercompass content:export networking-fundamentals   # write the live course back to backend/content
```

- **Import** validates everything with the same rules as the admin console, and the files against their schemas, and writes nothing if anything is wrong. Each problem names its place: `courses/networking-fundamentals.yaml:412:15 chapters.1.lessons.3.sections.2.payload.text: This can not be empty.` A release imports the content built into the binary; `--dir <path>` reads a directory instead.
- **Once a lesson is edited in the admin console, the database owns it**: imports skip it (unless `--force --yes`), so curated work is never overwritten.
- **Export** writes a course's *published* lessons back to its file in `backend/content/` so the admin's work can be reviewed and committed. Drafts are not exported. Review the diff before committing; payload keys may be reordered, but the content is identical, and importing the export changes nothing (a test proves it for every course and post).
- **Section identity.** Each block has a stable UUID that future exercises will link to. In files, it is derived from the lesson slug and the block's key (its heading as a slug, unless a `key` is written), so **renaming a heading in a file gives the block a new identity**. Blocks created in the admin console keep theirs through an explicit `uuid` that export adds. Don't edit or copy those values.

### As a content package (F6)

Lessons, posts or a few blocks written elsewhere (for example by a chatbot) come in as a package: a `.ccpkg.json` file, or a `.ccpkg.zip` bundle with images and long texts. A package is validated like an editor save and lands in the **draft**; nothing is published until you publish it. From the command line:

```bash
docker compose exec api cybercompass content:package validate path/to/file.ccpkg.json
docker compose exec api cybercompass content:package import path/to/file.ccpkg.json --as=admin@cybercompass.test
docker compose exec api cybercompass content:package export --lesson=osi-model --sections=the-seven-layers
```

A section is named by its `key` (the heading as a slug) or its `uuid`; renaming a heading changes the key, never the uuid. A block with mistakes in its own payload, an unknown type, or an old `zoom` block that does not convert does not stop the import (D105): it is imported as a broken block, exactly as written, and the check lists it under "blocks will be imported as broken" with a **Download the list (JSON)** button; a `zoom` block that converts comes in as a `layer-stack`. Content files (`content:import`) stay strict. The format, the AI authoring guide for chatbots and a worked example are in [content-format](content-format/README.md); **Export course overview** and **Download AI guide** on Admin → Courses give a chatbot what it needs. For a large course, choose **Overview** beside a chapter: that chapter in full, the other lessons as titles and objectives.

## 4a. Exercises (graded, Phase 5)

Exercises are graded practice at the end of a lesson; passing one completes the lesson (ARCHITECTURE D29 to D31). They live in `backend/content/exercises/<course>.yaml` (schema `exercises.schema.json`): a list of `exercises`, each with its `lesson` slug, optional `pass_percent` and `questions`. `content:import` loads them after the lessons.

- **Format.** Each question has a stable `key`, a `type`, a `prompt`, an `explanation` and the fields of its type (the schema's description and `backend/internal/learning/questiontypes`). Write them in the order learners should meet them.
- **Theory reference, required.** `section: encapsulation` names the block that teaches the question by its key (the heading as a slug). Admin-made blocks are named by `section_uuid`. The import fails if the block does not exist in that lesson.
- **Never reuse knowledge checks.** Ungraded `knowledge-check` blocks ship their answers with the lesson; exercise questions are new questions whose keys stay on the server.
- **Fill-in-the-blank and case.** `text` has one `___` per blank (1 to 4) and `answers` lists, per blank, every accepted text. Case is ignored by default (`Segment` = `segment`), as is extra spacing. Set **`case_sensitive: true`** on the question when upper and lower case change the meaning of the answer: command flags (`-L` is not `-l`), environment variables and constants (`PATH`), encodings and hash names written in a fixed case, file modes. Do not set it for ordinary terms and names, where a learner who typed `tcp` for `TCP` knows the answer. List every spelling you accept as its own accepted text: a case-sensitive question that accepts `SHA-256` does not accept `sha-256` unless you list it too. The learner is told that case matters, so the prompt does not need to say so. The field is part of `exercises.schema.json`, so YAML files and JSON packages use the same rule.
- **Matching and ordering** are shuffled for display automatically and never shown already in the right order; write the items in the correct order or pairing.
- **Removing a question** archives it; past attempts keep it. Changing a question's type after someone answered it is refused: give the changed question a new key.
- **Blocks that questions use cannot be deleted.** Publishing a draft or importing a file that drops such a block is refused with a message naming the questions (D30), and the editor marks those blocks and warns before removing one. Renaming a block's heading in a file counts as removing it (its identity is derived from the heading), so update the exercise file first.

**Assessment questions** (`backend/content/assessment.yaml`) show code with an optional `code_language` beside `code`; it takes the languages of the `code` block. To stress a word in a question prompt (such as "not"), use `++underline++`: the prompt is already heavy, so bold barely shows there.

## 4b. Labs (Phase 5)

Labs live in `backend/content/labs/<slug>.yaml`, one file per lab (schema `lab.schema.json`; the `scenario` follows its engine's schema in `backend/contracts/labs/`), and `content:import` loads them after the lessons (from F8 Phase 8; until then the files are converted and schema-checked but not loaded). Each lab has a `slug`, a `position` (its place when first created), a title, summary, markdown `briefing`, domain, optional `lesson` slug (the lesson then links to it), `engine`, difficulty, minutes and a `scenario`.

- **Engines and scenarios.** `linux-shell`: hostname, user, home, cwd, `files` (absolute path => text, at most 128 KB) and optional extra `dirs`; with `vars`, `commands` and `picture` it also simulates a system the learner repairs (below). `firewall-rules`: server, starting `default` and `rules`. `http-inspector`: app, the learner's `session` cookie, `captured` exchanges, `routes` (each with an id, method, path, optional required cookie and a response) and `not_found`. Formats: each engine's schema in `backend/contracts/labs/`.
- **Checkpoints.** Every lab lists `checkpoints` with a stable `id`, a `title` (the task as the learner reads it) and an optional `hint`. Kinds: `answer` (accepted `answers`, compared ignoring case and spacing) for every engine; `read` {path}, `discover` {found} and `state` {when} for the shell; `traffic` {packets with `expect`} for the firewall; `request` {route} for the HTTP inspector.
- **The task map.** The learner sees the tasks as a map on the left and works on one at a time. These optional fields draw it. A lab without them still works: its tasks stand in one line.
  - **`scenario.phases`**: the stages of the lab, in order, each `{ "id", "title" }` (1 to 8). With phases, every task names its `phase`.
  - **`type`**: what the learner does in the task: `investigate`, `fix`, `verify`, `protect` or `decide`.
  - **`optional: true`**: the lab completes without this task. At least one task must be required.
  - **`after`**: ids of the tasks best done before this one, from the same phase or an earlier one. It only guides: a learner who solves a later task first gets credit. Tasks of a phase that do not wait for each other are drawn side by side, "in any order".
  - **`why`**: one or two sentences on why the task mattered. The learner reads it in the review, only once the lab is complete and only for tasks they solved. Write it for every task: this is where the lab teaches.

  Every learner sees phase titles, task titles, types and `after` from the start, so none of them may name the cause or the fix: write "Find out why the page fails", not "Find the full disk".
- **Kept on the server.** File contents, answers, traffic packets and routes never reach the browser; the learner discovers them through the engine. Do not put an answer in a title, hint or briefing.
- **Write a story, not a quiz.** Each lab should be a small, believable situation that the lesson's skills solve, with checkpoints in the order an investigator would reach them. Use documentation addresses (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`) and `.example` domains.
- **Reference solutions are required** (D78). Every lab carries `solutions`: `{solutions: [{name, actions: [...]}], decoys: [...]}`, where an action is exactly what a learner's browser sends (`{type: command, command: cat notes.txt}`, `{type: answer, checkpoint: id, value: ...}`, and so on). The loader, the admin's publish and `content:check-labs` replay each solution from the starting state and fail unless every required checkpoint passes; add a second solution when the lab has a second reasonable path, and a **decoy** (a tempting wrong path) to prove it does not pass. Solutions are answer keys: they live only in the file and the admin.
- **Files and ownership** (D73). Lab files are hand-written. A lab edited in the admin console belongs to the database; the loader skips it until `--force`. `cybercompass content:export <slug> --lab` writes it to `labs/<slug>.yaml` (from F8 Phase 8). The order of labs is set in the admin once a lab exists; a file's `position` applies only when the lab is created.
- **A new engine** brings `backend/contracts/labs/<engine>.json`, `fixtures/<engine>/starter.json` (a valid scenario with its solutions) and `invalid.json`, and stays deterministic: no clock, no randomness.
- **`linux-shell`, a system the learner repairs**: describe the system as data and the engine plays it. Start from `backend/contracts/labs/fixtures/linux-shell/system.json` or a lab in `backend/content/labs/`.
  - **State.** `vars` are what can change, each with a few named values. A variable with `lines: true` instead keeps the `NAME=value` lines a learner types, such as the settings of a program; an outcome puts one there with `add`, and does nothing else when the line was already there. `facts` are true or false, worked out from the variables (`any`) or from a file's text (`file` with `contains` or `lacks`). Use a fact where several fixes are right, and a `state` task on it, so any correct fix passes and not one exact command.
  - **Commands.** `run` lists the forms a learner may type, **without options**: words, `a|b` for either word, `<name>` for an argument. Options go under `flags` (the command's own) or `tools` (shared by a tool); one with `arg` takes a value. `args` gives an argument its accepted `values`, its `default` and what the tool prints `otherwise`. Put a form with a fixed word (`deployment/<name>`) before one with a bare `<name>`.
  - **Outcomes.** The first whose `when` holds is what happens; the last has no `when`. A `when` may test a variable, a fact, `<argument>` or `<sudo>` (`"true"` or `"false"`). The name of an argument or a variable in double curly braces prints its value (see `count` in the example). With `#` before the name, its line is printed once for each number up to that argument (`ping -c 3` answers three times), or once for each line of a variable that has `lines`. An outcome can `set` variables, `write` files, tell what it `reveals` and state a `consequence`; add `harm: true` when it made something worse.
  - **Discoveries.** `discoveries` holds what can be found out, each a sentence. An outcome or a `reads` entry lists it under `reveals`, only where the output really shows it. `discover` tasks ask for them, and a `conclusion` cites them.
  - **The picture.** `picture` draws the parts and their connections. Every learner sees the labels from the start, so keep them neutral. `status_after` keeps a part's condition unknown until one of these discoveries is found, and `hidden_until` hides the part itself.
  - **Tables and charts.** `show` also draws an output as a table or a chart: name the columns, and keep two or more spaces between the cells of each line.
  - **Never a dead end.** Every harmful outcome can be undone with the lab's own commands. **A learner who repairs first and investigates afterwards must still find every required discovery**: leave it in a log, a history or the output of the fix.
  - **Never a leak.** The "What do you want to do?" helper lists every `run`, `goal`, `about`, `parts`, `flags` and `means` from the start, the same list all the time. None may name the cause or say that it solves a task: write `<setting>`, not the setting that is wrong. The accepted `values` are never shown.
  - **True to the tool.** Use only commands, options and output formats you can point to in the tool's official documentation, and list the pages in a comment at the top of the file.
  - Set `writable: true` for the editor, `cp`, `mv`, `rm`, `truncate`, `tee` and `sed`, and `sudo: true` when a fix needs root (`needs_root` is what the tool prints without it). A file that alone tells something cannot be removed or changed until the learner has read it.
- **`evidence-review`** (D80): `artifacts` [{id, title, views [{id, label, lines [text], mono?}], max_extra?}] (a view is plain text lines, shown numbered; use two views for "raw" and "what the recipient saw"), `indicators` [{id, title, explanation, lines [{artifact, view, line}]}] (found when any listed line is marked; the explanation is shown only after the lab is complete), and checkpoints of kind `findings` {indicators: [ids that must be found]}. An indicator no `findings` checkpoint lists is a bonus find. Every artifact has a required `max_marks`: the most lines a learner may leave marked in it (validator: at least the lines your indicators point to in it). Set it well above that, about a third of the artifact's lines or at least 3 more, so it does not tell how many to mark; marking everything fails, so add a decoy that does. Lines are text only; write a link as its address, never as markup. Use invented names and the reserved domains `example.com`, `example.net` and `.test`. **Content rule:** this is a technical site. Keep human and social-engineering elements to one or two sentences of context; every task, indicator, checkpoint and debrief point is on technical evidence (authentication results, headers, hops, link targets, attachment types, log entries) and technical actions, never urgency, tone or what a user feels or should do.
- **`incident-response`** (D80): a state machine of technical decisions. `variables` [{id, label, initial, values [{id, label}] (2 to 5)}] (at most 8) are the visible technical state (host isolated, evidence preserved, attacker access, services up). `start` and `nodes` [{id, event, ending?, choices [{id, label, requires?, effects?, consequence, attacker, tradeoff, next}]}]: `effects` sets variables (`{"network": "isolated"}`), `requires` is a list of alternatives, any one of which must hold, each a set of variable values (so a choice can be once-only or gated), `consequence` is what the choice did to the state, `attacker` is the attacker's next move, `tradeoff` is what you teach about the choice, shown in the debrief with where each other choice would have led. A node that is not an `ending` needs a choice that is always available; a loop needs a way out. Tasks are `outcome` checkpoints `{when: {variable: value}, ending?: true}` on the state, so different orders can pass. The validator walks every reachable state (at most 500, so keep variables and values few) and refuses unreachable nodes, stuck states, cycles with no ending and tasks nothing makes true; a choice that makes a task impossible is a dead end the learner is told about, so include a decoy that ends in one. Decisions are technical actions (isolate a host, preserve memory and logs, revoke sessions, rotate keys, block indicators, restore from backup, patch); people communication is at most one line of context in an event, never a graded choice. A `conclusion` here cites facts, `variable:value`.
- **`conclusion`** (any engine that offers evidence to cite: `evidence-review` its marked lines `artifact:view:line`, `incident-response` its current state facts `variable:value`, `firewall-rules` its starting rules `rule-N`, `http-inspector` its captures `exchange-N`, `linux-shell` the ids of the `discoveries` found so far): `question`, `options` (2 to 6 `{id, text}`; the order you write them in is never the order shown), `answer` (an option id), `evidence` (the ids that support it), `min_cited` (default 1), `max_cited` (default 6) and an `explanation` shown in the debrief. The learner must cite items they can cite now, so for evidence review mark first, then conclude in the solution.
- **AI-written labs** (F7 Part F, D81). A chatbot writes a lab as a `lab` package from its own guide, `LAB_AUTHORING_GUIDE.md` (generated from the engine registry; admin Labs, "Download AI lab guide"), never from the lesson guide. The package is checked like an admin's own save, with every solution and decoy replayed, and lands in a draft; export a lab from its editor ("Export package") to have a chatbot change it. Give the chatbot the labs overview too ("Export labs overview", Markdown or JSON: the labs that exist and the exact domain and lesson slugs, no answers) so it does not repeat a lab. Edit the guide's source in `backend/resources/content-format/` (`LAB_AUTHORING_GUIDE.source.md`, and `AUTHORING_SHARED.source.md` for what the lesson guide shares), then regenerate the guides (`content:format-guide`, ported in F8 Phase 11; until then edit the generated guide in the same change).
- **Removing a lab** archives it; attempts keep it.

## 4c. Blog posts (F2)

A **post** is a long read outside the courses: an explainer, a deep dive, a story about how a system really works. It uses the same blocks, rules and editor as a lesson (ARCHITECTURE D55), but it never counts toward progress, streaks or roadmaps, and guests can read it.

- **Reference post.** "Docker & Containers 101" (`backend/content/posts/docker-containers-101.yaml`) uses every block type in a long read, with images from files; copy what works from it.
- **Post or lesson?** Write a **lesson** when the material is part of a path someone follows to a goal: it sits in a chapter, has objectives and takeaways, and may get an exercise or a lab. Write a **post** when it stands alone, crosses several topics or goes deeper than a learner needs to progress (for example "Docker & Containers 101"). A post can link to the lessons and labs it builds on; a lesson never depends on a post.
- **Length.** Up to 150 blocks. Long posts read well when every major part has a heading (the reader's "On this page" list, the compass and the heading links are built from headings), with a knowledge check after each key part rather than a quiz at the end. Callout headings are not listed.
- **Details.** A summary (the card, search results and the page description; required to publish), up to 8 tags (lowercase, hyphenated), an optional cover image. The reading time is computed from the text (200 words a minute, half a minute per interactive block); there is nothing to type.
- **In the admin console.** Admin → Blog posts → New post, then the same Save draft, Preview, Publish with a note and History as lessons. A published post can be archived (it leaves the blog and search) and brought back as it was; only a post that was never published can be deleted.
- **In content files.** `backend/content/posts/<slug>.yaml` holds one post (schema `post.schema.json`): `slug`, `title`, `summary`, `tags`, `published_at` (quoted: `"2026-11-22"`), optional `cover`, and `sections` in the same format as lessons. `content:import` loads it with the lesson rules: everything validated first, a post edited in the admin console is skipped unless `--force`, section identities come from the post slug and the heading (renaming a heading gives a block a new identity), and a post removed from the files is archived. `content:export <slug> --post` writes the live post back. The release imports posts like everything else.
- **Images from files** (D56). Where a `media` block or a cover expects an uploaded image, a file can write `{file: posts/media/<slug>/<name>.png, alt: What the image shows}`, a path under `backend/content`. The import re-encodes it to WebP through the upload pipeline (PNG, JPEG, WebP or GIF; SVG is refused like uploads, so render SVG artwork to PNG first), names it after its path and bytes (an unchanged file is reused, a changed one becomes a new image) and export writes the reference back. Only original artwork: no logos or copied images.
- **Hand-curated content files.** Some files are written by hand, with comments and a readable layout (the Docker post is one). Edit those by hand too. `content:export` writes the database's version in its **canonical form**, which rewrites such a file completely (comments and hand layout go): run it on a hand-curated file only on purpose, and review that diff before committing. To bring a change made in the admin console or through a content package back into a hand-curated file, add it by hand and check that the file imports to exactly the published version (the F6 dogfood run in HANDOFF shows how).

## 4d. Course maps (F3)

The **course map** sits at the top of a course page. Its rule: **each lesson solves one problem; together the lessons solve the course's big problem.** It shows how the lessons connect and how their knowledge is built differently (ARCHITECTURE D57 to D60).

### Writing a course map

- **The big problem** (`problem`, up to 200 characters) is one sentence a learner would recognise as worth solving: "Move data between two machines that have never met", not "Networking fundamentals".
- **One problem per lesson** (the lesson's architecture `problem`, up to 140 characters). Name the problem, not the topic: "Store passwords so a stolen database does not reveal them", not "Hashing".
- **Relations** between lessons have a type, and the line style says which:

  | Type | Use when |
  |---|---|
  | `requires` | B cannot be understood without A |
  | `builds-on` | B extends A, though it can be read alone |
  | `feeds-into` | A's output is B's input (a result, a tool, a dataset) |
  | `contrasts-with` | the two are best understood against each other |
  | `parallel-to` | independent tracks at the same level |

  Add a short `label` (up to 24 characters) when the type alone does not say why. Every lesson also contributes to the big problem; that line is drawn for you.
- **Wide maps (D61).** A map that would not fit its box draws narrower nodes and a goal band under the lessons. Plan for four columns: lanes stacked, two rows in a lane when it has more than four lessons, and relations between lanes joining neighbouring columns where you can. Keep relation labels to 10 characters (the gutter is 72px) and part labels short for their shape; put the detail in the part's note.
- **Layout.** `auto` places lessons in columns by how deep they sit in the relations, which suits a chain or converging branches. Use `manual` (`placement` with `col` 0 to 7 and `row` 0 to 9, and optional `lanes` for parallel tracks) only when the arrangement itself teaches something, such as a hub or two lanes.

### Choosing a shape

A lesson's **shape** shows how its knowledge is built. As with blocks, **never force it**: a lesson with no clear structure keeps `shape => null` and still shows its problem. Across a course, different shapes should mean the knowledge really differs.

| Shape | The knowledge is… | Example |
|---|---|---|
| `layers` | ordered levels, each resting on the one below (first is top) | the TCP/IP model |
| `onion` | rings around a core, where an attacker must pass each (first is the core) | defence in depth |
| `stack` | last in, first out (first is the bottom) | the call stack, nested function frames |
| `queue` | first in, first out (first is the front) | a log pipeline buffer, a print queue |
| `pipeline` | stages, each turning its input into the next stage's input | password → salt → slow hash → stored digest |
| `cycle` | a loop that returns to its start (at least 3 stages) | incident response, the DHCP lease |
| `hub` | a centre with independent spokes (first is the centre) | a SIEM and its log sources |
| `tree` | a hierarchy with one root (`parent` on each other node) | DNS, a file system |
| `mesh` | a network with no single centre (`x`, `y` from 0 to 100) | peers in a segmented network |
| `matrix` | a small grid (`rows` 1 to 4, `cols` 2 or 3, `cell` [row, col]); two columns compare two sides | symmetric vs asymmetric; likelihood × impact |

Sub-nodes (2 to 12, fewer for some shapes) have an `id`, a short `label` (up to 40 characters), an optional `note` (up to 240) shown in focus mode, an optional `section` (the block that teaches it) and an optional `lesson` (another lesson of the same course it leads to). `edges` between sub-nodes are optional; ordered shapes draw their order themselves. In the editor, "Fill from block" starts the sub-nodes from a layer stack, flow, tree, topology or comparison in the same lesson.

### In the admin console

- **Course map:** Admin → Courses, choose the course, then the Course map panel at the bottom: the big problem, the layout (with lanes and a placement table when manual) and the relations, with a live preview of what learners see. Saving applies at once; History restores any earlier version, before or after a change.
- **Architecture:** in the lesson editor, the Architecture panel under the details: the problem, the shape, the parts (each with the block that teaches it and, optionally, a lesson it leads to) and their connections, with a live preview. It is part of the lesson, so it is saved as a draft, previewed and published with the rest.

### In content files

```yaml
# on the course (top level of the course file)
graph:
  version: 1
  problem: Protect data in storage and in transit.
  layout: auto
  edges:
    - from: hashing-and-passwords
      to: tls-overview
      type: feeds-into
# on a lesson (inside the lesson's entry)
architecture:
  version: 1
  problem: Store passwords so a stolen database does not reveal them.
  shape: pipeline
  nodes:
    - id: input
      label: Password
      section: what-a-hash-does
    - id: slow
      label: Slow hash
      section: passwords-need-slow-hashes
  edges: []
```

`section` names a block by its key (the heading as a slug) or, for admin-made blocks, by UUID; export writes the key back whenever it can. The import refuses the whole run if a map names a lesson outside its course file, a section that does not exist, or breaks a shape's rules, and reports unplaced, unconnected and problem-less lessons as warnings.

### Maintaining a course graph

- **Suggestions (D63).** The Course map panel lists a suggestion under each issue it resolves: a relation and a place for a new lesson, a problem and a shape for a lesson's architecture, or, for a course without a map, "Start from the course structure". Accept puts it in the form (Accept all does every relation or every place at once) and the preview shows it; nothing is saved until you save the map. Problem and shape suggestions open the lesson's Architecture panel, where Use fills the draft: edit the drafted problem before you save. Dismiss hides a suggestion in your browser; "Show dismissed" brings it back. `content:check-graphs` lists the same suggestions as information.

- **Adding a lesson.** It appears on the map at once, placed automatically and unconnected. The admin panel and the import list it as `unplaced` (manual layout) and `unconnected`; give it a place and its relations.
- **Archiving, unpublishing or deleting a lesson.** Learners stop seeing its node, relations and the links to it immediately (the server drops them). The panel lists the leftovers as `dangling` and `link_outside`; clean them up when convenient. Nothing blocks saving.
- **Moving a lesson to another course.** Its relations in the old map disappear for learners and show as `dangling` there; its architecture moves with it, minus links to lessons of the old course, which are removed when the move is saved.
- **Removing a block a sub-node points at.** Saving the lesson is refused at that sub-node until you clear or change the reference. Renaming a heading in the editor keeps the link (it follows the UUID); in a content file a renamed heading is a new block, so update the `section` key too.
- **Who owns a map.** A map edited in the admin is saved at once and owned by the database: `content:import` skips it (unless `--force`) and `content:export` writes it back. Every save is in the panel's history and can be restored, before or after.
- **Health check.** `cybercompass content:check-graphs` validates every stored map and architecture and lists the warnings; it fails on errors. It runs in CI on the seed content and, as warnings only, at the end of every `cybercompass:release`.
- **Adding a shape.** One schema `backend/contracts/coursemap/schemas/shapes/<shape>.json`, with `<shape>.valid.json` and `<shape>.invalid.json` in `backend/contracts/coursemap/fixtures` (the valid one at the shape's maximum size), the shape's layout (`layouts.ts`), glyph (`glyphs.ts`) and height rule (`sizes.ts`) in `frontend/src/lib/graph/shapes`, its entry in `SHAPES` and `SHAPE_LIMITS` (`schemas.ts`), its name and meaning in the `courseMap.shapes` and `courseMap.shapeHelp` messages (en and vi), and a row in the table above. Go and Vitest both fail until every shape has its schema and fixtures.
- **Changing a shape's schema.** Bump `coursemap.CurrentVersion` and add a step that turns the old version into the new one. Content files, drafts, revisions and admin saves are upgraded as they are read; give `content:check-graphs` back its `--upgrade` (dropped in F8 while version 1 is the only format) to rewrite the stored rows once after deploying, then update the content files (an export does it).

## 4e. Expanding a course

How Networking Fundamentals grew from 6 to 20 lessons (F4). A request can say "expand course X following the guide".

1. **Propose first, write after approval.** Send a table, chapter → lesson → the one problem it solves → shape and why → main blocks → minutes, plus the course's big problem, a sketch of the Course map (typed relations, lanes, where lessons converge), the overlap check and the impact findings (CLAUDE.md §5).
2. **Existing lessons are stable.** Never change a slug or a section heading: section identities come from them, and exercises point at sections (D30). Appending sections and editing text are fine. Check first that no existing lesson or the course map is admin-owned (D19, D58); if one is, ask before `--force`.
3. **Overlap check.** Search the other course files, the lab files and the blog posts. Teach only the angle this course needs and name the owning lesson, lab or post (by title and path; prose links must be `https://`).
4. **Topics (D62).** New lessons join new topics with the right prerequisites, never existing ones. Add the new topics to the careers that rate the domain, after their prerequisites. Say in the course description that course completion now counts the new lessons.
5. **Exercises.** Say which new lessons would benefit and the effort; the owner decides whether they ship with the expansion or later.
6. **Course map and architectures.** An architecture for every lesson whose knowledge has a real shape (`null` otherwise, §4d); keep the map's relations and placement current.
7. **Tests to update.** Anything that counts the course's lessons or minutes, navigation (first, last, chapter boundaries), career templates and the roadmap generator's specs. Derive counts from the data where the test is about behaviour.
8. **Report.** The chapter → lesson → problem → shape → blocks → minutes table, the course's total time, map screenshots (overview and focus states), every overlap decision, and the effect on existing learners.

## 5. Before you publish

- [ ] The level and the security angle fit the course.
- [ ] Every concept is explained, visualised, and shown again from another perspective.
- [ ] The lesson reads well with every visual skipped.
- [ ] Every 3D block has a complete text description; every image has alt text.
- [ ] Every section that states facts has a source you have checked, and no "needs verification" note is left.
- [ ] Examples use documentation addresses and domains.
- [ ] The lesson ends with a knowledge check whose explanations teach.
- [ ] Preview checked at desktop and phone width, in light and dark themes.
- [ ] Objectives, summary and key takeaways match what the lesson actually teaches.
