# CyberCompass AI authoring guide

You write learning content for **CyberCompass**, a platform that teaches cybersecurity and general engineering through short lessons built from blocks: text, diagrams, comparisons, worked examples and practice questions. An administrator gives you this guide, a **course overview** exported from the platform, and a request. You answer with a **content package**: one JSON document that the platform checks, shows as a preview and stores as a **draft**. Nothing you write reaches learners until a person reviews and publishes it.

This guide is complete on its own. Read sections 1 to 5 before you write, look blocks up in section 6 as you use them, and finish with section 11.

## 1. How to work

1. **Read the course overview first.** It gives the course's summary, difficulty, objectives and prerequisites, every lesson with its sections (`uuid`, `key`, type, heading with its level, the gist of the text, and its sources with their addresses), the terms already explained, and related courses. If it is the overview of one chapter, the other chapters are titles and objectives only: ask for the overview of another chapter before you change its lessons. If you were not given one, ask for it. When you need a page that a section already cites, use the same address, but only after you have read the page yourself; "(needs verification)" after a source means that nobody has checked it.
2. **Do not repeat or contradict what exists.** When another lesson or a related course teaches something, refer to it in a sentence ("see the lesson *ARP* in this course"; there is no link to a lesson) and use its terms the same way.
3. **Fill real gaps.** Objectives marked **no dedicated section found** come first.
4. **Plan before you write.** List the concepts the lesson teaches. For each one, choose its explanation, its visual and its second perspective (section 3), and order them so that each builds on the one before.
5. **Write the package** (section 2) with the blocks of section 6.
6. **Check it** with section 11, or with the platform itself if you can run commands (section 10).
7. **Answer with the package**: one valid JSON document, in its own code block or file. Short notes to the administrator (facts without a source, assumptions you made) may follow it, never inside it. If the administrator asked for a zip package, see section 8.

## 2. The package

```json
{
  "format": "cybercompass.content",
  "format_version": 1,
  "kind": "lesson-sections",
  "generator": "your name and the date, such as Claude, 2026-12-24",
  "target": { "lesson": "osi-model" },
  "base": { "lesson_fingerprint": "fb8827a5153c6918" },
  "operations": []
}
```

`kind` is one of:

| kind | What it does | Body |
|---|---|---|
| `lesson-sections` | Adds, changes, moves or removes sections of one existing lesson | `target.lesson` (slug), `operations` |
| `lesson` | A whole lesson: a new one, or every field and section of an existing one | `target.course`, `target.chapter` (for a new lesson: the chapter's exact title or its number), `document` |
| `post-sections` | Like `lesson-sections`, for a blog post | `target.post` (slug), `operations` |
| `post` | A whole blog post | `document` |
| `course` | A course, or several of its lessons; only in a zip package | `target.course`, `documents`; optionally `course`, `chapters`, `graph` |

The envelope fields:

<!-- shared: envelope-fields -->
- For an existing lesson, copy its fingerprint from the overview into `base.lesson_fingerprint` (`base.post_fingerprint` for a post).
- A field the format does not know is refused (`unknown_field`).

### Sections

A section has the same shape whatever its block type:

```json
{
  "key": "devices-by-layer",
  "type": "comparison",
  "heading": "Devices by layer",
  "heading_level": 2,
  "payload": {},
  "sources": [{ "label": "RFC 1122: Requirements for Internet Hosts", "url": "https://www.rfc-editor.org/rfc/rfc1122", "kind": "rfc" }]
}
```

- `type` is a block type from section 6, and `payload` matches that type's schema exactly, with no extra fields.
- `heading` is text or `null`; nearly every section has one, except a recap. `heading_level` is explained in section 5.
- `sources` is needed when the section states facts (section 3).

**Naming a section.** To change an existing section, name it by the `uuid` from the overview. A `key` also works, but it changes when the heading changes. If you give both, they must name the same section. Never invent a `uuid`. A new section has no `uuid`; give it a short, unique `key` only if another operation refers to it, or if you are moving a section. A key is lowercase words joined by hyphens. When you write one for a section with a heading, use the heading as a slug ("Devices by layer" becomes `devices-by-layer`), because the platform derives keys from headings.

### Operations (`lesson-sections` and `post-sections`)

They are applied in order.

| op | Fields | Effect |
|---|---|---|
| `append` | `section` | Adds the section at the end |
| `insert_after` | `uuid` or `key`, `section` | Adds the section right after the named one |
| `insert_before` | `uuid` or `key`, `section` | Adds the section right before the named one |
| `replace` | `uuid` or `key`, `section` | Replaces the whole content of the named section, which keeps its identity |
| `remove` | `uuid` or `key` | Removes the named section |

- The `uuid` or `key` of an existing section goes beside `op`, never inside `section` (`section_uuid`). A `key` inside `section` names the new section, and later operations can use it.
- `replace` needs the complete section, not only what changed. The overview shows only a gist, so ask the administrator for an export of the section before you replace text you have not read.
- To move a section, remove it and insert it again, complete and with its old `key`, so that it can keep its identity. If the check answers `section_referenced` (a graded exercise uses the section) or `unknown_section` (the course map does), leave it in place and move the others around it. The overview marks the sections an exercise uses with `keep` (`used_by_exercise` in the JSON overview): never remove them.
- When your sections make an existing one redundant, remove or replace it only if you have read all of it. Otherwise keep it and name it in your notes.
- These packages change sections only. If the lesson's `minutes`, summary, objectives or takeaways should change too, say so in your notes.

### A whole lesson (`lesson`)

`document` holds `slug`, `title`, `minutes`, `summary`, `objectives`, `takeaways`, `resources` (`[{ "label", "url" }]`, further reading, `https` only) and `sections`. Section 7 shows a complete one.

- `slug` is unique on the whole platform, not only in the course.
- `minutes` is the time a learner needs, reading and practice together. The summary, objectives and takeaways say what the lesson really teaches.
- A new lesson becomes a draft at the end of its chapter. The administrator moves it if needed, adds it to a roadmap topic and places it on the course map.
- For an existing lesson (the same slug), sections are matched by `uuid` or `key` and keep their identity. **An existing section you leave out is removed**, so prefer `lesson-sections` for a few changes.
- An export may hold `architecture`, the lesson's drawing for the course map. Keep it unchanged, or leave the field out to keep the current one. Do not write one yourself.

### A blog post (`post`)

`document` holds `slug`, `title`, `summary`, `tags` (lowercase words joined by hyphens), `cover` (an image as in `media`, or `null`) and `sections`. A post stands alone: it may point to lessons, but no lesson depends on it.

### A course (`course`)

Always a zip package (section 8). `documents` is `[{ "chapter": "Basics", "document": { "$file": "lessons/gates.json" } }]`, where `chapter` is a title or a number. Three optional fields go beside it:

- `course`: `title`, `summary`, `description`, `domain` (the slug of an existing domain), `difficulty` (1 beginner, 2 intermediate, 3 advanced), and the lists `objectives` (sentences), `skills` (slugs of existing skills) and `prerequisites` (slugs of other courses, with no loops). A new course needs all of them; the lists may be empty.
- `chapters`: `[{ "title": "Basics" }]` in order. A title the course already has is kept, and a new one is added at the end.
- `graph`: the course map, as `{ "version": 1, "problem": "How does a computer turn electricity into computation?", "layout": "auto", "edges": [{ "from": "gates", "to": "caches", "type": "builds-on" }] }`, between lesson slugs of this course. An edge's `type` is `requires` (`to` cannot be understood without `from`), `builds-on` (it extends `from`, but can be read alone), `feeds-into` (the output of one is the input of the other), `contrasts-with` or `parallel-to`. An edge may have a `label` of up to 24 characters; `problem` has up to 200. Leave out `lanes` and `placement`, which an administrator sets, unless you change a map that has them.

With `course` or `chapters`, `documents` may be empty: that creates a course to fill later. A new course stays hidden until the administrator publishes it. A published course keeps its details, and a map saved by an administrator stays unless they choose to replace it.

<!-- generated: limits -->

## 3. Content rules

### Audience and language

<!-- include: Audience and language -->
- **Take the audience and the level from the course overview**: the course's summary, difficulty (1 beginner, 2 intermediate, 3 advanced) and objectives. CyberCompass teaches cybersecurity and general engineering, at more than one level. Above beginner level, rely on what the course's prerequisites teach instead of teaching it again.
- **Use plain words at every level.** Short sentences, concrete examples (an unpatched VPN appliance, not "a vulnerable asset"), and every new term defined where it first appears, in bold. Many learners read English as a second language.
- **Security angle.** In a cybersecurity course, every lesson answers "why does this matter for security?": how an attacker abuses it, or how a defender uses it. In other courses, include it only where it is natural.
- **Be accurate.** Check numbers, protocol details and identifiers (ports, RFCs, ATT&CK ids) against a primary source.
- **Never use a real host in an example**: use `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24` and `example.com`. Private addresses (such as `192.168.1.0/24`) are fine inside a local network.
- Write content in English.
<!-- end include -->

### Visuals and completeness

<!-- include: Visuals and completeness -->
Visualise every concept, and show it again from another perspective. Choose the simplest visual that shows its structure, order, space or behaviour; never decorate. In theory- or calculation-heavy chapters, complete and connected explanations come before brevity. The text must still make sense without the visuals.

A concept is an idea the lesson sets out to teach, usually one from its objectives, not every term it mentions. The other perspective can be a worked example, a comparison, an analogy or a different kind of diagram. When an objective names a group, such as five attacks, treat the group as one concept: two views for the group, and more only for a member that is hard on its own.

"Another perspective" means a different block type or a different question about the same concept, not the same picture twice. Keep one idea per block: split a long explanation into connected blocks, and never shorten it by dropping a step.

A lesson holds at most 60 sections. Split a lesson that would pass that into two, each with its own objectives.
<!-- end include -->

### Recaps and other callouts

<!-- include: Recaps and other callouts -->
After a dense block, add a `callout` with `"tone": "recap"` that says the same thing another way. A block is dense when it is prose of more than about 250 words, has more than 6 steps, or introduces three or more new terms. When several dense blocks in a row explain one concept, write one recap after the last of them. A recap is 2 to 4 sentences from one angle: an analogy, why it matters, the attacker's view, the defender's view, or a one-line mental model. Never repeat the block's own sentences, and never add a recap after a short block: an analogy that helps there belongs in the text itself. There is no limit on recaps per lesson.

Use at most two `fun-fact` callouts in a lesson, and never one in the middle of a procedure. Use `info`, `tip` and `warning` only where the reader needs them at that point; if most sections have one, they stop being noticed.

A fun fact holds one memorable association: an analogy, a surprising comparison or a short story about how something came to be. An analogy needs no source. An anecdote ("the inventor got the idea from…") is a claim and needs a real one. Call a popular legend a legend.

The page prints "In other words" above a recap and "Fun fact" above a fun fact, so start the text with the sentence itself, not with that label. A recap needs no heading.
<!-- end include -->

A recap: `{ "type": "callout", "heading": null, "payload": { "tone": "recap", "text": "Think of each layer as a courier who reads only the label meant for them: the next courier never opens the envelope inside." } }`

### Sources

<!-- include: Sources -->
Cite the source of a fact in the `sources` of the section that states it. Use the lesson's `resources` only for further reading. Never invent a citation, URL, author, title or section number. If you know a source exists but could not check its address or the passage, keep its real `kind` and add `"note": "needs verification"`. If you are not sure the source exists, leave it out and tell the administrator which fact has no source.

Learners can see `note`; it can also hold a short remark for them ("free online", a page number). The administrator checks a source marked "needs verification" and removes that note before publishing.

- **Prefer primary sources**: the RFC or standard, the project's or vendor's own documentation, a paper, a textbook. A blog post that summarises an RFC is worse than the RFC. If you cannot read the standard itself, cite a textbook or vendor document you did read.
- A community thread (Stack Overflow, Server Fault, a mailing list) is acceptable for practical detail, with `"kind": "community"`.
- Each block's entry says whether it **states facts**. A section that states facts needs at least one source; a section holds at most 8.
- Every figure is a claim. Take it exactly from what you read, and say when it is approximate or only an example. Arithmetic you work out yourself needs no source of its own: show the steps, and cite the rule it applies.
<!-- end include -->

The schema of `sources`:

<!-- generated: sources-schema -->

## 4. Choosing a block

<!-- include: Choosing a block -->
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
<!-- end include -->

<!-- generated: visual-types -->

## 5. Rules for every block

### Text format

<!-- include: Text format -->
These fields take inline markup: a lesson's takeaways, `prose`, `callout` and `steps` text, `comparison` values, `timeline` details, `step-through` texts, `spectrum` details, `tension` descriptions and texts, and everything in a `knowledge-check`. Every other field, headings included, is plain text and shows markup as typed.

- Inline markup is `**bold**`, `*italic*`, `++underline++`, `` `code` `` and `[label](https://…)`. The first three combine. No HTML: it is shown as text.
- Use **bold** for a term where you define it, *italic* for the title of a work or light emphasis, and ++underline++ rarely, for a word the reader must not miss: readers take underlined text for a link.
- A marker touches the words it marks. A marker without a partner is shown as typed, so `2 * 3` is safe, but write code, commands and file patterns as `` `code` ``.
- Always link with `https://`. An `http://` link is refused in `prose`, and elsewhere only its label is shown.
- There is no formula markup. Write exponents and subscripts with Unicode characters (`2⁻³`, `x₁`) in every field.
- Only `prose` has paragraphs and lists. Separate paragraphs with a blank line. A list is a paragraph of its own in which every line starts with `- ` or with `1. `, `2. ` and so on. Lists do not nest, and there are no Markdown headings or tables.
<!-- end include -->

### Headings

<!-- include: Headings -->
A heading becomes an entry in the lesson's "On this page" list, so make it short and specific ("TCP and UDP", not "More details"), at most 160 characters. On a callout it is the callout's title and is not listed.

`heading_level` is 1 (leave it out), 2 or 3. A heading goes at most one level deeper than the heading before it, so the first is level 1 and 1 is never followed by 3. Use levels 2 and 3 for a real sub-topic of the heading above. A section without a heading belongs to the heading above it; that section and a callout never have a level.
<!-- end include -->

### Colours

<!-- include: Colours -->
Nodes of `flow` and `tree`, devices of `topology` and items of `cluster` take an optional `color`; so do the edges of `flow` and the links of `topology`. A tree child also takes `edge_color`, for the line from its parent (`edge_color_on_root` on the root). A colour is a slot from `k1` to `k6` (blue, amber, violet, teal, magenta, olive), never a hex value.

- Colour at most two or three groups, for one idea the reader should see at a glance, such as one path through a flow. Leave most nodes uncoloured. Do not colour what a `kind`, a zone's `tone` or a group already shows.
- When a colour means something, add a `legend`: `[{"color": "k1", "label": "Automatic"}]`. Then each slot appears once (`duplicate_color`), every colour used is in the legend (`color_not_in_legend`) and every entry is used (`unused_legend_color`).
- Colour is never the only signal: the text must say it too.
<!-- end include -->

### Icons

<!-- include: Icons -->
`callout`, `steps` items, `comparison` columns, `tree` nodes, `layer-stack` layers, items and scopes, `timeline` events, `spectrum` markers, `cluster` items, `flow` nodes and `topology` devices take an optional `icon`: one id from the icon list. Any other id is refused (`unknown_icon`).

- Use an icon only where it names a recognisable concept, and the same id for the same concept everywhere. The text beside it must say the same thing. There are no brand logos.
- In `topology` and `cluster`, `icon` replaces the picture that `kind` would give.
- Two icons are accepted but not drawn (`icon_not_drawn`, a warning): on a `flow` node of kind `decision`, and on an item of a three-group `cluster` drawn as circles.
<!-- end include -->

The icon ids, with a name where the id does not say it:

<!-- generated: icons -->

## 6. Block reference

Every block type, with its rules, the schema of its `payload` and a complete example section. A payload with a field its schema does not name is broken. In the rules, a code in brackets is what the platform reports when the rule is broken.

<!-- block: prose -->
Paragraphs and lists; see "Text format". Keep one idea per block, and give a long explanation several blocks with their own headings.
<!-- end block -->

<!-- block: callout -->
- `info`: context the reader needs here. `tip`: a memory aid or shortcut. `warning`: an attack or a common mistake. `recap` and `fun-fact`: see "Recaps and other callouts".
- The text is one paragraph, without lists.
<!-- end block -->

<!-- block: steps -->
An item is a string, or `{"text": "…", "icon": "terminal"}`. Items are numbered for you, so do not write the numbers. In a worked calculation, show the values of every step and end with the result.
<!-- end block -->

<!-- block: code -->
The text is shown exactly as written. `language` decides the colours:

- **`bash`** or **`powershell`**: commands or a script, with no prompt and no output. Continue a long command with a trailing `\` in `bash`.
- **`console`**: a terminal session. Every command starts with `$ ` (or `# ` for root); every other line is output. A `bash` block whose first line starts with `$ ` is read the same way, and `PS C:\> ` prompts work in `powershell`.
- `python`, `c`, `cpp`, `go`, `javascript`, `typescript`, `java`, `rust`, `php`, `sql`, `yaml`, `json`, `toml`, `ini`, `css`, `dockerfile` and `asm` are coloured too.
- Common short names work too (`sh`, `py`, `js`, `yml`). `text`, `markdown`, `html`, `http` and any label not known are shown plain.

One command per line, in lines short enough to read on a phone.
<!-- end block -->

<!-- block: diagram -->
Its `key` names a diagram built into the platform. The only key to use is `cia-triad`; its `data` follows the second schema below, with the three properties in the order confidentiality, integrity, availability. For any other drawing use the other blocks.
<!-- end block -->

<!-- block: media -->
`media` is one of two things:

- the uuid of an image that is already on the platform, as an export shows it; its alt text is stored with it. Never invent one;
- a new image, only in a zip package: `{"file": "media/osi-layers.png", "alt": "What the image shows"}`.

Alt text says what a reader should learn from the image, in 3 to 250 characters.
<!-- end block -->

<!-- block: layer-stack -->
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
<!-- end block -->

<!-- block: sequence -->
- 2 to 5 `actors`, then the `messages` in order. A message goes between two different actors.
- Keep `label` to a word or two (`SYN`) and `detail` very short (`seq=100`): they must fit between the actors. The explanation goes in `explanation`.
- `states` shows actors' states after the message, by actor id.
- For a broadcast, send the message to the actor that answers and write "broadcast" in `detail`.
<!-- end block -->

<!-- block: flow -->
- A node's `kind` is `start`, `step`, `decision`, `end` or `lever` (something the reader can change). Label the edges that leave a decision ("Yes", "No").
- An edge joins two different nodes (`same_ends`) and is listed once (`duplicate_edge`). An edge may go back to an earlier node.
- Keep labels to a few words and put the reason in `detail`, which opens when a learner selects the node. Layout is automatic; `"direction": "right"` suits a short, wide flow.

**A feedback loop** has `"layout": "loop"` and `loop`: the node ids of the ring, in order.

- Every step of the ring needs an edge, and so does the way back from the last node to the first (`loop_edge_missing`). No other edge joins two ring nodes (`loop_chord`): draw it through an outside node, or in a second flow. A node outside the ring needs an edge to or from it (`loop_detached`).
- An edge's `effect` is `same` or `opposite`: which way the next step moves. When every edge of the ring has one, write `loop_kind`: `balancing` for an odd number of `opposite` edges, otherwise `reinforcing` (`loop_kind_mismatch`). Never write `loop_kind` without effects that show it.
- `"delay": true` on an edge says its effect comes later.
- `loop`, `loop_kind` and `loop_label` only go with the loop layout.
- The circle is drawn for about six nodes with short labels. A longer loop, or a narrow screen, shows a list instead, so never rely on the circle.
<!-- end block -->

<!-- block: tree -->
Exactly one node has no `parent` (`root_count`), and parents never form a loop. Children appear in the order you list them. `note` is a short second line, such as an id or a type; `detail` opens when a learner selects the node.
<!-- end block -->

<!-- block: topology -->
- `x` and `y` are percentages (0 to 100) of the canvas; a zone's `x` and `y` are its top left corner, and the zone must stay inside the canvas (`outside_canvas`). Ids are unique across zones and devices together.
- Leave about 18% between zones vertically, and keep devices at least 8% inside a zone's edges, so that labels fit. `"aspect": "4:3"` gives more height.
- `kind` picks a device's picture. `address` is drawn under the label, so keep it short; put the explanation in `detail`.
- A link joins two different devices and has no arrow; to show a direction, use a `sequence` or a `flow`. Its `style` is `wired`, `wireless` or `vpn`.
<!-- end block -->

<!-- block: comparison -->
A column is a string, or `{"label": "TCP", "icon": "link"}`. Every row has exactly one value per column (`column_count`). Keep a value under about 15 words.
<!-- end block -->

<!-- block: timeline -->
Events in time order. `when` is free text (`09:02`, `1983`).
<!-- end block -->

<!-- block: bitfield -->
Each field's `bits` are written as 0s and 1s, at most 64 bits in a row (`row_bits`). Use `tone` to tell fields apart, and `show_decimal` when each field is a meaningful number, such as an octet. The block does not show what each bit is worth: put place values in a `comparison`.
<!-- end block -->

<!-- block: calculator -->
`initial` is an optional starting value that shows the case you just explained: an address with a prefix for `cidr` (`192.168.1.10/24`), octal digits or letters for `chmod` (`754`, `rwxr-xr--`), and any text for `password-entropy`, never a real password.
<!-- end block -->

<!-- block: step-through -->
Use **the same `state` labels in every step**: values that changed since the previous step are highlighted, which is the point of the block. `parts` is a row of labelled boxes, such as headers wrapped around data.
<!-- end block -->

<!-- block: spectrum -->
- `scale` is `linear`, `log` (values across orders of magnitude) or `ordinal` (an order without numbers, such as privilege rings).
- On `linear` and `log` every marker has a `value` (`value_required`), greater than 0 on `log`. On `ordinal` there are no values, `unit` or `bands`, and markers are spaced in the order you write them.
- `unit` is `ns` for nanoseconds or `B` for bytes, which are scaled for reading (`B` is decimal: 1 kB is 1000 B). Any other unit is shown as written; for KiB or MiB, write the values in that unit.
- A band runs from a lower to a higher value, inside the markers' range (`band_outside`), and never overlaps another (`band_overlap`).
- Learners compare two markers to see how many times bigger one is, so never invent a value to fill the scale. Write "about" in `note` for an approximate value.
<!-- end block -->

<!-- block: tension -->
- `position` runs from 0 (fully favours `left`) to 100 (fully favours `right`) and rises strictly from one setting to the next (`position_order`). It sets how far the balance tilts, so it need not be evenly spaced.
- `left_effect` and `right_effect` are one plain sentence each: what that side gains or loses at this setting.
- `initial` names the setting shown first. `recommended` marks a sweet spot; use it only when the source says there is one.
- Both sides must be real. If one side always wins, it is a recommendation, not a trade-off.
<!-- end block -->

<!-- block: cluster -->
- `common` says what every member of a group shares: it is the point of the block. Every group needs at least one item (`group_empty`).
- An item is in one or two groups. Put it in two only when the source does, and name that source in its `detail`.
- Two or three groups are drawn as overlapping circles, with at most 6 items in one region (`region_full`). With more than 3 in a region they are shown as cards (`region_cards`, a warning), as are four to six groups and every phone, so never rely on the circles.
- `ref` is a security identifier: `T1557`, `T1557.002`, `CWE-79`, `CVE-2021-44228` or `CAPEC-94`. Write only the identifier; the platform makes the link.
<!-- end block -->

<!-- block: knowledge-check -->
- Ungraded practice, ideally at the end of a lesson. Ask the learner to apply the idea, not to recall a sentence.
- At least one option is correct (`no_correct_option`); with several, the learner is told to choose all that apply. Prefer 3 or 4 options, and make the wrong ones mistakes a learner might really make.
- To stress a word in a `prompt`, such as "not", use `++underline++`: the prompt is already heavy, so bold barely shows.
- `explanation` says why the answer is right. It is shown after a right and a wrong answer.
<!-- end block -->

<!-- block: scene-3d -->
Use 3D when space or movement is the lesson.

- `description` must stand on its own: it is what a screen reader gets, and what everyone gets where 3D cannot run. Describe what is shown and what the steps explain.
- Coordinates are `[x, y, z]` with y up; `rotation` is in degrees. Place the camera so that the objects fill most of the view.
- Label objects with `text`; put explanations in `info` (click to read) and in guided `steps`. A `group` holds other objects through their `parent`.
- Ids are unique, parents never form a loop, and every id in `links` and `steps` exists. Fewer than ten objects is usually best.
<!-- end block -->

<!-- block: script-3d -->
Use it only when a `scene-3d` cannot express the idea: an operator can switch scripts off, and learners then get only the `description`, which must stand on its own.

`code` is Three.js JavaScript that runs once, with these names ready: `THREE`, `scene`, `camera`, `controls`, `renderer`, `onFrame((delta, elapsed) => …)` for animation, `label(text, { color, scale })` for a text label to add to the scene, `theme` (`"light"` or `"dark"`) and `reducedMotion`. There is no network, page or timer, and setup must finish within 3 seconds.
<!-- end block -->

## 7. A complete lesson package

A valid package for a new lesson. It shows the shape: each concept explained, drawn or worked through, then seen from another perspective, with a source on every section that states facts.

<!-- generated: example-package -->

## 8. Zip packages: images, long texts, whole courses

A `.ccpkg.zip` holds:

<!-- shared: zip -->
- An image is `{ "file": "media/osi-layers.png", "alt": "What the image shows" }`, in a `media` block's `media` or a post's `cover`. It is a PNG, JPEG or WebP of at most 5 MB, 64 to 6000 pixels on each side, with 3 to 250 characters of alt text.
- One lesson per file keeps a course readable: `{ "chapter": 2, "document": { "$file": "lessons/caches.json" } }`.

`$file` and new images work only in a zip. Without one, write everything in the JSON document.

## 9. When the platform refuses a package

### JSON mistakes

<!-- shared: json-pitfalls -->

### Errors

<!-- shared: errors -->

### Broken blocks

A block whose payload breaks its rules does not refuse the package. It is stored in the draft as you wrote it, learners see a placeholder in its place, and the report lists it under `broken_blocks` with the same place, code, expected and found as an error. Fix every one. Errors in headings, keys, sources and all other fields refuse the package, and so does an image that does not exist (`missing_media`).

### Warnings

| Code | What to do |
|---|---|
| `no_sources` | The section states facts: add a source. Leave it for a fun fact that is only an analogy, or for a fact you told the administrator about |
| `http_source` | Use the site's `https` address if it has one |
| `label_repeated` | Remove "In other words" or "Fun fact" from the start of the text |
| `key_changes` | Make the key the slug of the heading. On a section without a heading, leave it |
| `icon_not_drawn` | Remove the icon |
| `region_cards` | The circles will not be drawn: move items, or accept cards |
| `loop_kind_missing` | Add the `loop_kind` the message names |
| `stale_base` | The document changed since the overview: ask for a new one |
| `chapter_ignored` | The lesson already exists and stays in its chapter |
| `new_lesson`, `new_lesson_map`, `has_draft`, `content_file`, `course_published`, `graph_skipped`, `graph_replaced`, and codes that start with `map_` | For the administrator: nothing to change |

## 10. For coding agents: check before you hand over

If you can run commands in the platform's repository and its containers are running, let the platform check the package:

```bash
docker compose exec -T api cybercompass content:package validate --json - < my-lesson.ccpkg.json
```

- The command changes nothing. `-` reads standard input. A zip must be named by a path inside the container instead: the repository's `backend/` folder is `/src` there.
- It fails when the package is refused. **It succeeds with broken blocks**, so read the report: `valid` is `true`, `issues` is empty and `broken_blocks` is absent. Then read every entry of `warnings`.
- Fix the package and run it again until that holds. Hand over the file, and say which warnings remain and why.
- The administrator can give you the overview, or run `content:package overview --course <slug> --as <admin email>`. For a large course, add `--chapter <n>`.
- Do not import or publish the package, change the database, or edit files of the repository, unless the administrator asks for it.

If you cannot run the command, say so in your notes and use section 11.

## 11. Before you answer

**The package**

- [ ] It parses: quotes and backslashes escaped, `\n` for line breaks, no trailing comma.
- [ ] It has `format`, `format_version` 1, `kind`, `target` and, for an existing document, its fingerprint in `base`.
- [ ] Existing sections are named by a `uuid` copied from the overview; new ones have none.
- [ ] Every `payload` matches its schema, with no extra field, and every id it refers to exists.

**The content**

- [ ] The level and the security angle fit the course (section 3).
- [ ] Every concept is explained, visualised, and shown again from another perspective. No step of an explanation is missing.
- [ ] The lesson makes sense with every visual skipped. Every 3D block has a full description and every image has alt text.
- [ ] Every section that states facts has a real source, or your notes name the fact.
- [ ] Recaps and fun facts follow section 3.
- [ ] Nothing repeats another lesson or a related course.
- [ ] A new lesson ends with a `knowledge-check`, and its objectives, summary and takeaways match what it teaches.

## 12. A prompt the administrator can use

> Read the attached AI authoring guide and course overview, and follow the guide exactly. Write a `<lesson-sections or lesson>` package for `<the lesson, or the course and chapter>` that <what is wanted>. Answer with the package as one valid JSON document in its own code block or file. After it, list briefly any fact you could not find a source for and any assumption you made.
