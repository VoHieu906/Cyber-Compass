# Content authoring guide

How to write CyberCompass lessons: choosing blocks, writing them well, and getting them live. It is for admins writing in the console at `/admin/lessons`, and for developers maintaining the content files in `backend/database/seeders/content`.

The two pilot courses, **Networking Fundamentals** and **Security Fundamentals**, use every block type described here. When in doubt, open one of their lessons in the editor and copy what works.

## 1. Principles

1. **Text first.** Every lesson must make sense with its visuals ignored. Visuals explain; they never carry information that exists nowhere else.
2. **A visual earns its place.** Add one only when it shows something prose can't do as well: structure (layers, trees), order (sequences, steps), space (topologies, 3D), or something to try (calculators, bitfields). Which block types count as a visual is fixed by the registry and listed in the block reference (section 10); a `knowledge-check` is practice, not a visual. Never use one as decoration.
3. **One idea per block.** Two short blocks are better than one dense block.
4. **Plain words.** Write for a beginner who is smart but new. Define a term the first time you use it, in bold. Prefer short sentences and concrete examples: an unpatched VPN appliance, not "a vulnerable asset".
5. **Security angle.** Each lesson should answer "why does this matter for security?": how an attacker abuses it, or how a defender uses it.
6. **Accurate.** Check protocol details, numbers and identifiers (ports, RFCs, ATT&CK IDs) against a primary source, and link that source in Further reading. Use documentation addresses (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`, `example.com`) instead of real hosts.

Learning content is written in English. The interface around it is translated (English and Vietnamese).

## 2. Choosing a block

| You want to show… | Use | Pilot example |
|---|---|---|
| Explanation, lists, links | **Text** (`prose`) | Every lesson |
| A note, tip or warning beside the text | **Callout** | "Attackers use the handshake too" |
| A numbered procedure or worked calculation | **Steps** | "Working out a /26" |
| A command or script to copy | **Code** | "Try it yourself" (`dig`) |
| A screenshot | **Image** (`media`) | — |
| Ordered layers, each with details | **Layer stack** | The seven OSI layers; TCP/IP's four |
| Layers built on lower layers, spanning machines, or the same pattern at a smaller scale | **Layer stack** with `scopes` and `uses` | Recursive network layers (RINA); the memory hierarchy |
| Messages between parties over time | **Sequence** | TCP handshake, DNS resolution, DHCP |
| A process or decision | **Flow** | Choosing a risk response |
| A feedback loop: each step moves the next, and the last feeds the first | **Flow** with `layout: "loop"` | TCP slowing down when the network congests |
| A hierarchy | **Tree** | The DNS tree, how ATT&CK is organised |
| Devices and links in a network, with zones | **Network topology** | Segmentation in practice |
| Two to four things side by side | **Comparison** | TCP and UDP; vulnerability, threat, risk |
| Events in time order | **Timeline** | — |
| Bits and the fields they make | **Bit field** | An IPv4 address in binary; a /26 |
| Something the learner calculates themselves | **Calculator** | CIDR in "Subnetting" |
| A walkthrough where values change step by step | **Step-through** | Encapsulation; a risk score |
| Things placed along one scale, such as memory latency | **Spectrum** | Latency from the L1 cache to a disk seek; privilege rings |
| A trade-off: gaining one thing costs another, with settings in between | **Tension** | A short or long CPU time slice; isolation against overhead |
| Things grouped by what they have in common, some in two groups | **Cluster** | ATT&CK techniques by tactic; assets by trust level |
| Practice questions | **Knowledge check** | Every pilot lesson |
| Spatial structure or movement | **3D scene** | Follow a packet; layers around the data |
| Anything a 3D scene can't express | **3D script** | — |
| A one-off interactive diagram built in code | **Bespoke diagram** | The CIA triad |

Prefer the simplest block that works. A comparison beats a 3D scene for a list of differences; a sequence beats a flow when the point is *who sends what to whom*.

## 3. Writing each block

Limits are enforced when you save; the editor shows them in each block's **Field reference** and flags problems as you type. Every diagram block shows a **live preview** using exactly what learners will see.

### Text, callouts and steps

- Text format: blank line between paragraphs; `- ` for bullets; `1. ` for numbered lists; `**bold**`; `*italic*`; `++underline++`; `` `code` ``; `[link text](https://…)`. Only `https://` links are accepted, and they open in a new tab. No HTML: it is shown as text.
- **Bold, italic and underline (D114).** **Bold** is for a term being defined; *italic* is for the title of a work and for light emphasis on a word; ++underline++ is for the rare word a reader must not miss, because readers take underlined text for a link. They combine (`***both***`, `**bold with *italic* and `` `code` `` inside**`). A marker touches the words it marks, with no space inside it. A marker with no partner, and anything inside `` `code` ``, is shown as typed, so `2 * 3`, `int *p` and `C++` are safe; still write code and commands as `` `code` ``.
- To stress a word in a question prompt (such as "not"), use `++underline++`: the prompt is already heavy, so bold barely shows there.
- Callout tones: **info** for context, **tip** for a memory aid or shortcut, **warning** for an attack or a common mistake, **recap** ("In other words") right after a long or dense block to say the same thing another way (an analogy, why it matters, the attacker's or defender's view; 2 to 4 sentences, never a copy of its opening), and **fun-fact** for a memorable association (an analogy needs no source; an anecdote or "the inventor got the idea from…" story is a factual claim and needs one, and a popular legend is called a legend). At most one or two of each per lesson, never a fun fact in the middle of a procedure.
- **Sources** (D68): any section can list what backs its facts (label, link, kind: paper, rfc, docs, article, book, community, other, and an optional note), shown to readers in a collapsed "Sources" list under the section. Prefer primary sources (RFCs, official docs); label forum threads as community; never invent one, and write "needs verification" in the note when unsure. In the editor it is the Sources list on each block; in content files a named `'sources' => [...]` element on the section. The lesson's `resources` list stays as further reading.
- **Icons (F13, D96).** `callout`, `steps`, `comparison`, `tree`, `layer-stack` (layers, items and scopes), `timeline`, `spectrum`, `cluster`, `flow` and `topology` take an optional `icon`: one id from the registry, written as text (`icon: lock`). In `steps` an item is a string or `{text, icon}`; in `comparison` a column is a string or `{label, icon}`. Pick icons in the editor (the Icons page lists them all, with search) or copy an id from the generated list in `content-format/AI_AUTHORING_GUIDE.md`. Use an icon where it names a recognisable concept and the same id for the same concept everywhere; the text beside it must say the same thing. An unknown id is refused with the closest ids. Two icons are accepted but not drawn, and an import warns (`icon_not_drawn`): a `flow` decision node, and a `cluster` item drawn as three circles.
- Headings become the lesson's "On this page" list, so make them short and specific ("TCP and UDP", not "More details").
- **Heading levels (D113).** A heading is level 1, 2 or 3 (`heading_level`; leave it out for 1). A level 2 heading belongs to the level 1 heading above it, a level 3 to the level 2 above it; readers can fold a heading away with everything under it, and "On this page" shows the levels as a tree. A heading goes **at most one level deeper** than the heading before it (1, 2, 3, then back up to any level; never 1 then 3), so the first heading is level 1. A section without a heading belongs to the heading above it and takes no level; a callout's title is not a heading and takes none either. Use level 2 and 3 only where a part really is a sub-topic of the heading above it, not to make a heading look smaller.

### Code and commands (F15, D98)

A `code` block's `language` decides how it is shown. Label shell code with one of three languages and the platform colours each word by its role (command, subcommand, option, argument, path, string, variable, operator, comment). Colour is never the only signal: the command is medium weight and a comment is italic. Other programming languages are coloured too, by four roles only (comment in italic, string, number and keyword in medium weight), when `language` is one of `python`, `c`, `cpp`, `go`, `javascript`, `typescript`, `java`, `rust`, `php`, `sql`, `yaml`, `json`, `toml`, `ini`, `css`, `dockerfile` or `asm` (x86, ARM and RISC-V; common aliases such as `py`, `js`, `ts`, `yml`, `nasm` and `riscv` work as well). `text`, `markdown`, `html`, `http` and any other label are shown as plain text. The text you write is never changed, and the copy button copies it exactly.

- **`bash`** for a script or one or more commands with no prompt and no output: `{"language": "bash", "code": "sudo iptables -A INPUT -p tcp --dport 22 -j ACCEPT"}`. Use a trailing `\` to continue a command on the next line.
- **`console`** for a terminal session: every command starts with `$ ` (or `# ` for root), and every line without a prompt is program output, shown as output and not as a command. Example code: `"$ ls -la /var/log\ntotal 8\ndrwxr-xr-x 2 root root 4096 Dec 9 nginx\n$ sudo systemctl restart nginx"`. Never leave out the prompt on a command inside a `console` block, or it is read as output.
- **`powershell`** for PowerShell commands and sessions (`PS C:\> ` prompts): `{"language": "powershell", "code": "Get-Process | Where-Object { $_.CPU -gt 100 } | Select-Object -First 5"}`.

A `bash` block whose first line starts with `$ ` is read as a session, like `console`. Do not put a command and its output in a `bash` block without prompts: the output would be coloured as commands. Write one command per line, keep lines short enough to read, and quote values the way a real shell would. Assessment questions take the same languages in an optional `code_language` next to `code`.

### Layer stack

Layers top to bottom in display order (OSI: 7 first). Give each a `tag` (the number), a `name`, an optional `meta` shown on its tab (the data unit), a one or two sentence `description`, optional `tags` (examples, labelled by `tags_label`), optional `facts`, and an optional `note` (warning tone works well for "attack at this layer").

**Recursive layers (F20, D105).** The same block also draws layers that sit on several machines and are built on lower layers, and knowledge that repeats one pattern at smaller scales (it replaced the `zoom` block).

- `scopes` (up to 6): the columns of the stage, such as machines or zones (`id`, `label`, optional `icon`). Without scopes there is one full-width column.
- On a layer: an `id` (needed only when something refers to the layer), `span` (the scopes it covers; all when left out), `uses` (the ids of the lower layers it is built on), `items` (up to 8: `id`, `label`, `at` = the scope it sits in, optional `kind`, `note`, `detail`, `tone`, `icon`), `via` (the item of this layer that is built from the layers it uses, such as the cache a zoom-in opens), `repeats` (what this layer repeats from its neighbour in the chain: write it, it is the point of the block) and `open` (`start`, `end` or `both`: the layer continues beyond the drawn machines; its fill runs to the drawing's edge with no border there and an outward chevron) with an optional `open_label` beside the chevron (up to 32 characters, such as "to neighbour network"; without it, "continues outside"; only with `open`).
- **Depth is never written:** a layer that uses nothing has depth 1, otherwise one more than the deepest layer it uses. Higher depths are drawn on top. Without `uses`, layers are shown in the order you write them, top first, as a plain stack.
- Lines between items are drawn for you: an item at a scope connects to the items at the same scope in the layers its layer uses (without scopes, the `via` item connects to the whole layer below). Two layers **overlap** at a scope when a layer above uses both of them there; the learner can select the overlap. Add an entry to `overlaps` (`layers`, `at`, `label`, `detail`) only to explain one.
- `layer_kinds` (up to 4: `id`, `label`, `color` k1 to k6, `style` base, built or side) and `item_kinds` (up to 6: `id`, `label`, `shape` circle, diamond, square, hexagon or triangle, optional `color`, `description`) make repetition visible: layers of one kind share a tint and border, items share a shape. An item takes its layer kind's colour unless its kind sets one (a relay takes the colour of the layers it joins). No two layer kinds share a colour; no two item kinds share both shape and colour.
- `pattern` (optional) says in one sentence what repeats at every depth.
- **Connections (D107).** `links` (up to 24) draw a line you choose between two items: `from` and `to` are item ids (an item id must then be unique across the whole block, or the link is refused as `ambiguous_id`), `style` (`solid`, `dashed`, `dotted` or `bold`), `arrow` (`end`, `start`, `both` or `none`), an optional `label` (up to 40 characters, such as `flow allocation`) and an optional `kind`. `link_kinds` (up to 6: `id`, `label`, `style`, optional `color` k1 to k6) name the kinds in the legend; give a link the same `style` as its kind. A link replaces the line drawn for you between the same two items. A link to itself and two links with the same `from` and `to` are refused. Use links only for a relation the drawn lines do not show; label each one.
### Sequence

2 to 5 `actors` with short ids and names, then the `messages` in order. Keep `label` to one word (`SYN`, `Query`) and `detail` very short (`seq=100`, `A?`): message text must fit between neighbouring actors, so long details overlap other lines with four or five actors. Put the explanation in `explanation`. `states` (optional) shows each actor's state after the message, such as TCP states.

### Flow and tree

- **Flow:** `nodes` with `kind` start, step, decision or end, and `edges` with optional short labels ("Yes", "No"). Loops are allowed: an edge can go back. Layout is automatic; set `direction` to `right` for short wide flows.
- **Feedback loop (a flow with `layout: "loop"`):** list the ring's node ids in order in `loop` (3 to 10); every step needs an edge, including the one from the last node back to the first. An edge may say `effect: "same"` or `"opposite"` (the next step moves the same way, or the other way) and `delay: true`. If every edge of the ring has an effect, an odd number of `opposite` edges makes the loop balancing and an even number reinforcing; write that as `loop_kind` (`balancing` or `reinforcing`), which the platform checks against the effects and suggests when you leave it out. Never write `loop_kind` without effects that show it. `loop_label` (up to 40 characters) names the loop. A node outside the ring (an outside input, a `lever` you can change) needs an edge to or from a ring node and is drawn beside the ring. An edge between two ring nodes that is not the next step (a shortcut) is refused with `loop_chord`: model it as a node outside the ring, or as a second flow. The ring is only drawn when it fits the reading column: about six or fewer nodes with short labels. A longer loop, or one with long labels, is shown as a list that returns to its first step, which is also what a narrow screen gets; so keep loop labels short, and do not rely on the circle for a long loop.
- **Tree:** each node names its `parent`; exactly one node has none. `note` is a small second line (an ID, a type). Children appear in the order you list them.
- Any node with a `detail` can be selected by the learner. Use details for the "why", and keep labels to a few words.
- Both get an automatic text version for screen readers.

### Colours on flow, tree, topology and cluster (D112)

A node (`flow` and `tree` nodes, `topology` devices, `cluster` items) and a connector (`flow` edges, `topology` links) take an optional `color`: one palette slot, `k1` to `k6` (blue, amber, violet, teal, magenta, olive), never a hex value. Left out, the drawing looks as it always did. A coloured node gets the slot's tint and edge; a coloured connector, its line and arrowhead. A tree child may also take `edge_color`: it colours the line from its parent to that child, with the same slots and legend rules (the root has no such line: `edge_color_on_root`). A role keeps its mark under a colour: a coloured `attacker` device keeps its red ring, drawn outside the colour, and a coloured `lever` keeps its accent edge.

- **Use colour sparingly**, for one idea the reader should see at a glance: one path through a flow, who owns which machines, which items share a trait the groups do not show. Two or three colours are plenty; most nodes stay default.
- **When colour carries meaning, add a `legend`**: `[{"color": "k1", "label": "Automatic"}, {"color": "k2", "label": "Needs an analyst"}]` (up to 6 entries, a label up to 40 characters). It is drawn under the diagram, read in the text version, and named in a node's popover. With a legend, each slot appears once (`duplicate_color`), every colour used must be in it (`color_not_in_legend`) and every entry must be used (`unused_legend_color`).
- Colour is never the only signal: the legend label, the text and the node kinds still have to say it. Do not colour to decorate, and do not use colour for what a `kind`, a zone `tone` or a group already shows.

### Network topology

Devices are placed by `x` and `y` as percentages (0 to 100) of the canvas; `aspect` picks its shape (`4:3` gives more height for three zones). Zones are rectangles in the same units, coloured by `tone`: trusted, untrusted, dmz or neutral.

- A zone's drawn box includes room for its devices' icons and labels, so **leave about 18% between zones vertically** and keep devices at least 8% inside a zone's edges.
- Device `kind` picks the icon: router, switch, firewall, server, database, workstation, laptop, phone, access-point, cloud, internet, attacker.
- Put long explanations in `detail` (selectable), not in `address`, which is drawn under the label.
- Check the preview at phone width too: wide topologies scroll inside their own box.

### Comparison, timeline, bit field

- **Comparison:** 2 to 4 columns, one value per column in every row. Keep each cell under about 15 words; on phones the table becomes one card per column.
- **Timeline:** events in order; `when` is free text (`09:02`, `1983`).
- **Bit field:** rows of fields, each field's bits written as 0s and 1s, at most 64 bits per row. Use `tone` to tell network from host bits, and `show_decimal` when each field is a meaningful number (octets).

### Calculator

Pick the `tool` (`cidr`, `chmod` or `password-entropy`) and an optional starting value that shows the case you just explained. Everything runs in the learner's browser; nothing typed is sent or saved. Never put a real password in a password example.

### Step-through

2 to 20 steps, each with a `title`, `text`, optional `parts` (a row of labelled boxes, such as headers wrapping data) and optional `state` (label and value pairs). Use **the same state labels in every step**: values that change from the previous step are highlighted, which is the point of the block.

### Spectrum

One axis with labelled `ends` (`low` and `high`, such as "Faster" and "Slower") and 2 to 12 `markers`. Pick the `scale`: `linear`, `log` for values that span orders of magnitude (ticks at powers of ten), or `ordinal` for things with an order but no numbers (privilege rings: markers are spaced evenly in the order you write them, with no `value`). On linear and log every marker needs a `value` (greater than 0 on log); markers may be written in any order. `bands` (up to 4) shade a range with a label, such as "Memory"; they lie inside the markers' range and never overlap.

`unit`: write `ns` when the values are nanoseconds (axis labels read ns, µs, ms and s) or `B` when they are bytes (B, kB, MB, GB, TB). `B` is **decimal**: 1 kB is 1000 B, with a lowercase k. For binary sizes (KiB, MiB) use any other unit as free text and write the values in that unit; it is shown as written. An ordinal scale has no unit.

Learners select two markers to see how many times bigger one value is (and, on a log scale, the orders of magnitude between them), so make the values honest. **Every figure is a claim: list `sources` on the section, say in the `note` when a value is approximate ("about 60 ns"), and never invent a figure to fill the scale.** Keep labels short; put the explanation in `detail`.

### Tension

A trade-off between two opposed sides, `left` and `right` (each a `label` and an optional `description`), and 2 to 7 named `settings` between them, such as the length of a CPU time slice. Learners move a slider through the settings and a balance tilts toward the side that setting favours. Each setting has a `label` (short, it is read out as the slider's value), a `position`, a `text` explaining it, and optionally `left_effect` and `right_effect`: one plain sentence each saying what that side gains or loses at this setting.

`position` runs from 0 (fully favours the left side) to 100 (fully favours the right side) and **must rise strictly from one setting to the next**; it sets how far the balance tilts, so it does not need to be evenly spaced. `initial` names the setting shown first (otherwise the first). `recommended` (`setting` and an optional `note`) marks one setting as the sweet spot; use it only when the source says there is one, not as your own opinion.

Both sides should be real: a tension where one side always wins is a recommendation, not a trade-off. **Every figure is a claim: list `sources` on the section, take numbers exactly from what you read, and say when they are an example rather than a measurement.**

### Cluster

A set of items sorted into 2 to 6 `groups`. Each group has a `label`, a `common` line (up to 200 characters: **what every member shares**, the point of the block, shown first when a learner selects the group), and optionally a `tone` (`trusted`, `untrusted`, `dmz`, `neutral`, `accent` or `muted`; the same colours as a network topology's zones). An item has a short `label`, the `groups` it belongs to (one or two ids), and optionally a `kind` (a device kind such as `server`, `firewall` or `attacker`, or `concept`), a `detail`, and a `ref`.

An item in two groups is real information: it sits in the overlap of two circles (with two or three groups) or appears in both cards (with four to six). Do not put an item in a second group to be safe; use it only when the source says it belongs to both. A region of a two or three group drawing holds at most 6 items (more is refused with `region_full`), and the circles are drawn only when every chip fits inside them and the drawing fits the reading column: about 3 short-labelled items per region with two groups, fewer with three. A package import warns (`region_cards`, never a refusal) when a region of a two or three group cluster holds more than 3 items: "circles won't be drawn; this will show as cards". Otherwise the same groups are shown as cards, which is also what four to six groups and a phone get, so never rely on the circles; keep labels short and say what matters in `common` and `detail`. Every group needs at least one item.

`ref` is a security identifier: an ATT&CK technique (`T1557`, `T1557.002`), `CWE-79`, `CVE-2021-44228` or `CAPEC-94`. Write only the identifier; the platform turns it into a link to attack.mitre.org, cwe.mitre.org, cve.org or capec.mitre.org, and refuses anything else. **Every grouping is a claim: list `sources` on the section, copy tactic and class names exactly from the page you read, and say in an item's `detail` which source puts it in two groups.**

### Knowledge check

1 to 3 questions per block, ideally at the end of each lesson. They are **practice**: never graded, never saved, and they don't affect lesson completion. Answers are sent with the lesson, so never reuse these questions in graded assessments.

- Ask about applying the idea ("a server receives thousands of SYNs…"), not recalling a sentence.
- Give 3 or 4 options. Wrong options should be mistakes a learner might really make.
- Tick every correct option. More than one correct option makes it a "choose all that apply" question, which the learner is told.
- Always write an `explanation` saying *why* the answer is right. It is shown whether the learner is right or wrong.

### 3D scene and 3D script

Use 3D when space or movement is the lesson: a packet crossing devices, layers around an asset. Read `docs/SANDBOXED_3D.md` in the repository for how it is isolated.

- Start with a **3D scene** (shapes, labels, links with moving packets, animations, click-to-explain, guided steps). Use a **3D script** only when a scene truly can't express it; scripts can be switched off by the operator (`CONTENT_SCRIPTED_3D=false`).
- The **text description is required** and must stand on its own: it is what screen-reader users get, and what everyone gets on devices that can't run 3D. Describe what is shown and what the steps explain.
- Frame the camera so all objects fill most of the view at the start; the preview shows the result. Check each guided step's camera.
- Budgets: up to 150 objects and links, 8 lights, 20 steps. Fewer is better: the pilot scenes use under ten objects each.
- Label objects with `text`; put explanations in `info` (click to read) and in guided steps.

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

with an optional `key` before `payload` and `sources` after it; `payload` follows the block's schema (`backend/contracts/blocks/schemas/<type>.json`). Multi-line text and code go in literal blocks (`|-`), where nothing needs escaping.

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
docker compose exec api cybercompass content:package validate path/to/file.ccpkg.json        # from F8 Phase 11
docker compose exec api cybercompass content:package import path/to/file.ccpkg.json --as=admin@cybercompass.test
docker compose exec api cybercompass content:package export --lesson=osi-model --sections=the-seven-layers
```

A section is named by its `key` (the heading as a slug) or its `uuid`; renaming a heading changes the key, never the uuid. A block with mistakes in its own payload, an unknown type, or an old `zoom` block that does not convert does not stop the import (D105): it is imported as a broken block, exactly as written, and the check lists it under "blocks will be imported as broken" with a **Download the list (JSON)** button; a `zoom` block that converts comes in as a `layer-stack`. Content files (`content:import`) stay strict. The format, the AI authoring guide for chatbots and a worked example are in [content-format](content-format/README.md); **Export course overview** and **Download AI guide** on Admin → Courses give a chatbot what it needs.

## 4a. Exercises (graded, Phase 5)

Exercises are graded practice at the end of a lesson; passing one completes the lesson (ARCHITECTURE D29 to D31). They live in `backend/content/exercises/<course>.yaml` (schema `exercises.schema.json`): a list of `exercises`, each with its `lesson` slug, optional `pass_percent` and `questions`. `content:import` loads them after the lessons.

- **Format.** Each question has a stable `key`, a `type`, a `prompt`, an `explanation` and the fields of its type (the schema's description and `backend/internal/learning/questiontypes`). Write them in the order learners should meet them.
- **Theory reference, required.** `section: encapsulation` names the block that teaches the question by its key (the heading as a slug). Admin-made blocks are named by `section_uuid`. The import fails if the block does not exist in that lesson.
- **Never reuse knowledge checks.** Ungraded `knowledge-check` blocks ship their answers with the lesson; exercise questions are new questions whose keys stay on the server.
- **Fill-in-the-blank and case.** `text` has one `___` per blank (1 to 4) and `answers` lists, per blank, every accepted text. Case is ignored by default (`Segment` = `segment`), as is extra spacing. Set **`case_sensitive: true`** on the question when upper and lower case change the meaning of the answer: command flags (`-L` is not `-l`), environment variables and constants (`PATH`), encodings and hash names written in a fixed case, file modes. Do not set it for ordinary terms and names, where a learner who typed `tcp` for `TCP` knows the answer. List every spelling you accept as its own accepted text: a case-sensitive question that accepts `SHA-256` does not accept `sha-256` unless you list it too. The learner is told that case matters, so the prompt does not need to say so. The field is part of `exercises.schema.json`, so YAML files and JSON packages use the same rule.
- **Matching and ordering** are shuffled for display automatically and never shown already in the right order; write the items in the correct order or pairing.
- **Removing a question** archives it; past attempts keep it. Changing a question's type after someone answered it is refused: give the changed question a new key.
- **Blocks that questions use cannot be deleted.** Publishing a draft or importing a file that drops such a block is refused with a message naming the questions (D30), and the editor marks those blocks and warns before removing one. Renaming a block's heading in a file counts as removing it (its identity is derived from the heading), so update the exercise file first.

## 4b. Labs (Phase 5)

Labs live in `backend/content/labs/<slug>.yaml`, one file per lab (schema `lab.schema.json`; the `scenario` follows its engine's schema in `backend/contracts/labs/`), and `content:import` loads them after the lessons (from F8 Phase 8; until then the files are converted and schema-checked but not loaded). Each lab has a `slug`, a `position` (its place when first created), a title, summary, markdown `briefing`, domain, optional `lesson` slug (the lesson then links to it), `engine`, difficulty, minutes and a `scenario`.

- **Engines and scenarios.** `linux-shell`: hostname, user, home, cwd, `files` (absolute path => text, at most 128 KB) and optional extra `dirs`. `firewall-rules`: server, starting `default` and `rules`. `http-inspector`: app, the learner's `session` cookie, `captured` exchanges, `routes` (each with an id, method, path, optional required cookie and a response) and `not_found`. Formats: each engine's schema in `backend/contracts/labs/`.
- **Checkpoints.** Every lab lists `checkpoints` with a stable `id`, a `title` (the task as the learner reads it) and an optional `hint`. Kinds: `answer` (accepted `answers`, compared ignoring case and spacing) for every engine; `read` {path} for the shell; `traffic` {packets with `expect`} for the firewall; `request` {route} for the HTTP inspector.
- **Kept on the server.** File contents, answers, traffic packets and routes never reach the browser; the learner discovers them through the engine. Do not put an answer in a title, hint or briefing.
- **Write a story, not a quiz.** Each lab should be a small, believable situation that the lesson's skills solve, with checkpoints in the order an investigator would reach them. Use documentation addresses (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`) and `.example` domains.
- **Reference solutions are required** (D78). Every lab carries `solutions`: `{solutions: [{name, actions: [...]}], decoys: [...]}`, where an action is exactly what a learner's browser sends (`{type: command, command: cat notes.txt}`, `{type: answer, checkpoint: id, value: ...}`, and so on). The loader, the admin's publish and `content:check-labs` replay each solution from the starting state and fail unless every checkpoint passes; add a second solution when the lab has a second reasonable path, and a **decoy** (a tempting wrong path) to prove it does not pass. Solutions are answer keys: they live only in the file and the admin.
- **Files and ownership** (D73). Lab files are hand-written. A lab edited in the admin console belongs to the database; the loader skips it until `--force`. `cybercompass content:export <slug> --lab` writes it to `labs/<slug>.yaml` (from F8 Phase 8). The order of labs is set in the admin once a lab exists; a file's `position` applies only when the lab is created.
- **A new engine** brings `backend/contracts/labs/<engine>.json`, `fixtures/<engine>/starter.json` (a valid scenario with its solutions) and `invalid.json`, and stays deterministic: no clock, no randomness.
- **`evidence-review`** (D80): `artifacts` [{id, title, views [{id, label, lines [text], mono?}], max_extra?}] (a view is plain text lines, shown numbered; use two views for "raw" and "what the recipient saw"), `indicators` [{id, title, explanation, lines [{artifact, view, line}]}] (found when any listed line is marked; the explanation is shown only after the lab is complete), and checkpoints of kind `findings` {indicators: [ids that must be found]}. An indicator no `findings` checkpoint lists is a bonus find. Every artifact has a required `max_marks`: the most lines a learner may leave marked in it (validator: at least the lines your indicators point to in it). Set it well above that, about a third of the artifact's lines or at least 3 more, so it does not tell how many to mark; marking everything fails, so add a decoy that does. Lines are text only; write a link as its address, never as markup. Use invented names and the reserved domains `example.com`, `example.net` and `.test`. **Content rule:** this is a technical site. Keep human and social-engineering elements to one or two sentences of context; every task, indicator, checkpoint and debrief point is on technical evidence (authentication results, headers, hops, link targets, attachment types, log entries) and technical actions, never urgency, tone or what a user feels or should do.
- **`incident-response`** (D80): a state machine of technical decisions. `variables` [{id, label, initial, values [{id, label}] (2 to 5)}] (at most 8) are the visible technical state (host isolated, evidence preserved, attacker access, services up). `start` and `nodes` [{id, event, ending?, choices [{id, label, requires?, effects?, consequence, attacker, tradeoff, next}]}]: `effects` sets variables (`{"network": "isolated"}`), `requires` is a list of alternatives, any one of which must hold, each a set of variable values (so a choice can be once-only or gated), `consequence` is what the choice did to the state, `attacker` is the attacker's next move, `tradeoff` is what you teach about the choice, shown in the debrief with where each other choice would have led. A node that is not an `ending` needs a choice that is always available; a loop needs a way out. Tasks are `outcome` checkpoints `{when: {variable: value}, ending?: true}` on the state, so different orders can pass. The validator walks every reachable state (at most 500, so keep variables and values few) and refuses unreachable nodes, stuck states, cycles with no ending and tasks nothing makes true; a choice that makes a task impossible is a dead end the learner is told about, so include a decoy that ends in one. Decisions are technical actions (isolate a host, preserve memory and logs, revoke sessions, rotate keys, block indicators, restore from backup, patch); people communication is at most one line of context in an event, never a graded choice. A `conclusion` here cites facts, `variable:value`.
- **`conclusion`** (any engine that offers evidence to cite: `evidence-review` its marked lines `artifact:view:line`, `incident-response` its current state facts `variable:value`, `firewall-rules` its starting rules `rule-N`, `http-inspector` its captures `exchange-N`): `question`, `options` (2 to 6 `{id, text}`; the order you write them in is never the order shown), `answer` (an option id), `evidence` (the ids that support it), `min_cited` (default 1), `max_cited` (default 6) and an `explanation` shown in the debrief. The learner must cite items they can cite now, so for evidence review mark first, then conclude in the solution.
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

- [ ] The lesson reads well with every visual skipped.
- [ ] Each visual shows something the text alone doesn't.
- [ ] Every 3D block has a complete text description; every image has alt text.
- [ ] Facts, numbers and IDs are checked against a primary source, linked in Further reading.
- [ ] Examples use documentation addresses and domains.
- [ ] The lesson ends with a knowledge check whose explanations teach.
- [ ] Preview checked at desktop and phone width, in light and dark themes.
- [ ] Objectives, summary and key takeaways match what the lesson actually teaches.
