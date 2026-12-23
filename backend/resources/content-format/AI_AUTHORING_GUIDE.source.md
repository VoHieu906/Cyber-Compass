# CyberCompass AI authoring guide

You are writing learning content for **CyberCompass**, a platform that teaches cybersecurity from the ground up: networking, operating systems, Linux, web security, cryptography, hardening and security fundamentals. Learners are beginners who are smart but new; many study in English as a second language. An administrator gives you this guide, a **course overview** exported from the platform, and a request. You answer with a **content package**: one JSON document the administrator uploads. It is checked by the platform, shown as a preview, and lands in a **draft**. Nothing you write reaches learners until a person reviews and publishes it.

This guide is complete on its own: you do not need to browse anything else.

## 1. How to work

1. **Read the course overview first.** It lists every lesson, every section (with its `key`, `uuid`, type, heading and a gist of its text), each lesson's objectives with a hint of which sections serve them, the block types each lesson uses, the course map, the terms already explained, and related courses.
2. **Do not repeat or contradict what exists.** If a related course or another lesson already teaches something, refer to it in a sentence ("see the lesson *ARP* in this course") instead of teaching it again. Use the terms already explained the same way the lessons do.
3. **Fill real gaps.** Objectives marked **no dedicated section found** are the first candidates.
4. **Name sections correctly.**
   - To change, move after or remove an **existing** section, name it by its **`uuid`**, copied exactly from the overview. You may also give its `key`; the platform refuses the operation if the two name different sections.
   - Give a **`key` only to a new section.** A key is lowercase letters, digits and single hyphens, and must not be used by any other section of the lesson. Make it the slug of the heading (`"heading": "Devices by layer"` → `"key": "devices-by-layer"`), because the platform derives keys from headings: a key that does not match its heading is shown differently in the next overview. A new section without a heading (such as a recap) needs no key.
   - Never invent a `uuid`. A new section has none: the platform gives it one.
5. **Send back the fingerprint.** Copy the lesson's fingerprint from the overview into `base.lesson_fingerprint`. If the lesson changed since the overview was exported, the administrator is warned.
6. **Answer with the package only**: one JSON document, no commentary before or after it, unless the administrator asked for a zip bundle (section 5).

## 2. The package

Every package is a JSON object with this envelope:

```json
{
  "format": "cybercompass.content",
  "format_version": 1,
  "kind": "lesson-sections",
  "generator": "the chatbot's name and the date, e.g. Claude, 2026-11-24",
  "target": { "lesson": "osi-model" },
  "base": { "lesson_fingerprint": "fb8827a5153c6918" },
  "operations": []
}
```

`kind` is one of:

| kind | What it does | Body |
|---|---|---|
| `lesson-sections` | Adds, changes, moves or removes sections of one existing lesson | `target.lesson` (slug), `operations` |
| `lesson` | A whole lesson: a new one, or every section and field of an existing one | `target.course`, `target.chapter` (for a new lesson: the chapter's exact title or its number), `document` |
| `post-sections` | Like `lesson-sections`, for a blog post | `target.post` (slug), `operations` |
| `post` | A whole blog post | `document` |
| `course` | A whole course, or several lessons of one, only in a zip bundle | `target.course`, `documents: [{ "chapter", "document" }]`; optionally `course`, `chapters` and `graph` (see "A whole course") |

The envelope fields:

<!-- shared: envelope-fields -->

### Sections

Every section has the same shape, whatever its block type:

```json
{
  "key": "devices-by-layer",
  "type": "comparison",
  "heading": "Devices by layer",
  "heading_level": 2,
  "payload": { },
  "sources": [ { "label": "RFC 1122: Requirements for Internet Hosts", "url": "https://www.rfc-editor.org/rfc/rfc1122", "kind": "rfc" } ]
}
```

- `type` is a block type from the **block reference** at the end of this guide; `payload` must match that type's schema exactly (no extra fields).
- `heading` is optional but nearly always wanted: it becomes the lesson's "On this page" entry. Callouts use it as their title.
- `heading_level` is optional: 1 (the default), 2 or 3, at most one deeper than the heading before it (see "Heading levels" in section 3). Leave it out for level 1.
- `sources` is optional; section 3 says when it is required.

### Operations (`lesson-sections`, `post-sections`)

Applied in order. Each names an existing section by `uuid` (and optionally `key`), except `append`.

| op | Fields | Effect |
|---|---|---|
| `append` | `section` | Adds the section at the end |
| `insert_after` | `uuid` (or `key`), `section` | Adds the section right after the named one |
| `insert_before` | `uuid` (or `key`), `section` | Adds the section right before the named one |
| `replace` | `uuid` (or `key`), `section` | Replaces the named section's content; it keeps its identity, so links and exercises keep working |
| `remove` | `uuid` (or `key`) | Removes the named section |

A section added earlier in the same package can be named by its new `key` in a later operation. The platform refuses to remove a section that a graded exercise question or the course map points at.

### A whole lesson (`lesson`)

```json
{
  "format": "cybercompass.content",
  "format_version": 1,
  "kind": "lesson",
  "generator": "…",
  "target": { "course": "networking-fundamentals", "chapter": "How networks are built" },
  "document": {
    "slug": "osi-model-in-practice",
    "title": "The OSI model in practice",
    "minutes": 15,
    "summary": "One or two sentences, at most 300 characters.",
    "objectives": ["Up to 10 objectives, each a sentence"],
    "takeaways": ["Up to 10 key takeaways"],
    "resources": [{ "label": "Further reading", "url": "https://…" }],
    "sections": []
  }
}
```

A new lesson is created as a draft in that chapter. It joins no roadmap topic and is not placed on the course map: the administrator does that. For an existing lesson (same slug), sections are matched by `uuid` or `key` and keep their identity; existing sections you leave out are removed.

### A whole course

A `course` package (a `.ccpkg.zip`) can create a new course, or add lessons to an existing one. Besides `target.course` (the course slug) and `documents` it may carry three optional top-level fields:

- `course`: the course's own details: `title` (up to 160 characters), `summary` (up to 300), `description`, `domain` (the slug of an existing domain), `difficulty` (1, 2 or 3), `objectives` (a list of sentences), `skills` (slugs of existing skills) and `prerequisites` (slugs of other courses; a course cannot require itself, and prerequisites must not loop). A new course needs all of these except the three lists, which may be empty. `course.slug`, if given, must equal `target.course`.
- `chapters`: `[{ "title": "…" }]`, in learner order. A title the course already has is kept; a new title is added at the end. Each lesson's `chapter` names one of these titles (or its number).
- `graph`: the course map (the same object as the course's map in the overview): `version`, `problem`, `layout`, optional `lanes` and `placement`, and `edges` between the slugs of the package's lessons or the course's lessons.

With `course` or `chapters`, `documents` may be empty, which creates a course skeleton to fill with lessons later.

What the platform does with it:

- A new course is created **unpublished**, and stays hidden from learners until an administrator has published at least one lesson and then the course.
- The details of a course that is already **published** are left as they are (a warning says so); its chapters, lessons and map are still applied. The details of an unpublished course are updated.
- A map the administrator saved in the admin is not replaced unless the administrator asks for it when importing.
- A lesson's `architecture` links may name only the lessons of this course (the package's and the existing ones), never another course's.

```json
{
  "format": "cybercompass.content",
  "format_version": 1,
  "kind": "course",
  "generator": "…",
  "target": { "course": "computer-architecture-101" },
  "course": {
    "title": "Computer Architecture 101",
    "summary": "How a computer is built, from gates to caches.",
    "description": "A first tour of the parts of a computer and how they work together.",
    "domain": "operating-systems",
    "difficulty": 1,
    "objectives": ["Name the parts of a CPU"],
    "skills": [],
    "prerequisites": []
  },
  "chapters": [{ "title": "Basics" }, { "title": "Memory" }],
  "documents": [
    { "chapter": "Basics", "document": { "$file": "lessons/gates.json" } },
    { "chapter": 2, "document": { "$file": "lessons/caches.json" } }
  ],
  "graph": {
    "version": 1,
    "problem": "How does a computer turn electricity into computation?",
    "layout": "auto",
    "edges": [{ "from": "gates", "to": "caches", "type": "builds-on" }]
  }
}
```

A whole post (`post`) has `slug`, `title`, `summary`, `tags` (up to 8, lowercase with hyphens), `cover` (an image, or null) and `sections`.

## 3. Content quality rules

### Sources for facts

Every section that states facts must list at least one source in `sources`. The block reference says for each type whether it **states facts**: always (text, comparisons, timelines, step-throughs and others), never (knowledge checks, code, images, calculators, 3D), or depending on a field. A callout states facts when its tone is `info`, `warning` or `fun-fact`; a `tip` or a `recap` does not. For a fun fact that is only an analogy, the platform's "no sources" warning can be ignored; an anecdote needs a real source.

Each source is `{ "label", "url", "kind", "note"? }`, where `kind` is one of `paper`, `rfc`, `docs`, `article`, `book`, `community`, `other`.

- **Prefer primary sources:** the RFC or standard, the vendor's or project's official documentation, a security team's own write-up. A blog post that summarises an RFC is worse than the RFC.
- **Community threads** (Stack Overflow, Server Fault, Reddit, mailing lists) are acceptable for practical detail, labelled `"kind": "community"`.
- **Never invent a citation, a URL, an author, a title or a section number.** Cite only sources you are confident exist at that address. If you are not sure, write the source you believe in with `"kind": "other"` and `"note": "needs verification"`, so the administrator checks it. A missing source is better than an invented one.
- Use `https` links.

Good:

```json
"sources": [
  { "label": "RFC 826: An Ethernet Address Resolution Protocol", "url": "https://www.rfc-editor.org/rfc/rfc826", "kind": "rfc" },
  { "label": "Server Fault: why does ARP use broadcast?", "url": "https://serverfault.com/questions/…", "kind": "community", "note": "needs verification" }
]
```

Bad: a made-up paper title, a URL you have not seen, a section number you guessed, or a blog cited for a fact the RFC states.

### "In other words": a recap after dense blocks

After a block that is long or dense, add a short recap that says the same thing **another way**: a `callout` with `"tone": "recap"`. Add one when the block before it:

- is prose of more than about 250 words,
- is a step-through or steps block with more than 6 steps, or
- introduces three or more new terms.

The recap is 2 to 4 sentences and uses **one** angle: an analogy, why it matters, the attacker's view, the defender's view, or a one-line mental model. It must not repeat the block's first sentences. It needs no heading (the platform labels it "In other words"); if you give one, keep it short.

Good: `{ "type": "callout", "heading": null, "payload": { "tone": "recap", "text": "Think of each layer as a courier who only reads the label meant for them: the next courier never opens the envelope inside." } }`

Start the text with the sentence itself, not with its label: the page already prints "In other words" (recap) or "Fun fact" above it, and the editor hints `label_repeated` when the text starts with the label. The reader hides a repeat, but the text is better without it.

Bad: a recap that restates the first sentence, or one after a short block.

### Fun facts: hooks that help learners remember

A `callout` with `"tone": "fun-fact"` holds one memorable association: an analogy (a CPU pipeline is like an assembly line), a surprising comparison, or a short story about how something came to be.

- At most one or two per lesson, where they help memory. Never in the middle of a procedure.
- **An analogy needs no source. An anecdote does:** "the inventor got the idea from…" is a factual claim and must carry a real source in `sources`.
- If a story is a popular legend rather than established fact, say so in the text ("the often-told story is…").

## 4. Writing rules

These are the platform's own authoring rules, the same ones its human authors follow.

<!-- include: CONTENT_AUTHORING_GUIDE §1 -->
### 1. Principles

1. **Text first.** Every lesson must make sense with its visuals ignored. Visuals explain; they never carry information that exists nowhere else.
2. **A visual earns its place.** Add one only when it shows something prose can't do as well: structure (layers, trees), order (sequences, steps), space (topologies, 3D), or something to try (calculators, bitfields). Which block types count as a visual is fixed by the registry and listed in the block reference (section 10); a `knowledge-check` is practice, not a visual. Never use one as decoration.
3. **One idea per block.** Two short blocks are better than one dense block.
4. **Plain words.** Write for a beginner who is smart but new. Define a term the first time you use it, in bold. Prefer short sentences and concrete examples: an unpatched VPN appliance, not "a vulnerable asset".
5. **Security angle.** Each lesson should answer "why does this matter for security?": how an attacker abuses it, or how a defender uses it.
6. **Accurate.** Check protocol details, numbers and identifiers (ports, RFCs, ATT&CK IDs) against a primary source, and link that source in Further reading. Use documentation addresses (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`, `example.com`) instead of real hosts.

Learning content is written in English. The interface around it is translated (English and Vietnamese).
<!-- end include -->
<!-- include: CONTENT_AUTHORING_GUIDE §2 -->
### 2. Choosing a block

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
<!-- end include -->
<!-- include: CONTENT_AUTHORING_GUIDE §3 -->
### 3. Writing each block

Limits are enforced when you save; the editor shows them in each block's **Field reference** and flags problems as you type. Every diagram block shows a **live preview** using exactly what learners will see.

#### Text, callouts and steps

- Text format: blank line between paragraphs; `- ` for bullets; `1. ` for numbered lists; `**bold**`; `*italic*`; `++underline++`; `` `code` ``; `[link text](https://…)`. Only `https://` links are accepted, and they open in a new tab. No HTML: it is shown as text.
- **Bold, italic and underline (D114).** **Bold** is for a term being defined; *italic* is for the title of a work and for light emphasis on a word; ++underline++ is for the rare word a reader must not miss, because readers take underlined text for a link. They combine (`***both***`, `**bold with *italic* and `` `code` `` inside**`). A marker touches the words it marks, with no space inside it. A marker with no partner, and anything inside `` `code` ``, is shown as typed, so `2 * 3`, `int *p` and `C++` are safe; still write code and commands as `` `code` ``.
- To stress a word in a question prompt (such as "not"), use `++underline++`: the prompt is already heavy, so bold barely shows there.
- Callout tones: **info** for context, **tip** for a memory aid or shortcut, **warning** for an attack or a common mistake, **recap** ("In other words") right after a long or dense block to say the same thing another way (an analogy, why it matters, the attacker's or defender's view; 2 to 4 sentences, never a copy of its opening), and **fun-fact** for a memorable association (an analogy needs no source; an anecdote or "the inventor got the idea from…" story is a factual claim and needs one, and a popular legend is called a legend). At most one or two of each per lesson, never a fun fact in the middle of a procedure.
- **Sources** (D68): any section can list what backs its facts (label, link, kind: paper, rfc, docs, article, book, community, other, and an optional note), shown to readers in a collapsed "Sources" list under the section. Prefer primary sources (RFCs, official docs); label forum threads as community; never invent one, and write "needs verification" in the note when unsure. In the editor it is the Sources list on each block; in content files a named `'sources' => [...]` element on the section. The lesson's `resources` list stays as further reading.
- **Icons (F13, D96).** `callout`, `steps`, `comparison`, `tree`, `layer-stack` (layers, items and scopes), `timeline`, `spectrum`, `cluster`, `flow` and `topology` take an optional `icon`: one id from the registry, written as text (`icon: lock`). In `steps` an item is a string or `{text, icon}`; in `comparison` a column is a string or `{label, icon}`. Pick icons in the editor (the Icons page lists them all, with search) or copy an id from the generated list in `content-format/AI_AUTHORING_GUIDE.md`. Use an icon where it names a recognisable concept and the same id for the same concept everywhere; the text beside it must say the same thing. An unknown id is refused with the closest ids. Two icons are accepted but not drawn, and an import warns (`icon_not_drawn`): a `flow` decision node, and a `cluster` item drawn as three circles.
- Headings become the lesson's "On this page" list, so make them short and specific ("TCP and UDP", not "More details").
- **Heading levels (D113).** A heading is level 1, 2 or 3 (`heading_level`; leave it out for 1). A level 2 heading belongs to the level 1 heading above it, a level 3 to the level 2 above it; readers can fold a heading away with everything under it, and "On this page" shows the levels as a tree. A heading goes **at most one level deeper** than the heading before it (1, 2, 3, then back up to any level; never 1 then 3), so the first heading is level 1. A section without a heading belongs to the heading above it and takes no level; a callout's title is not a heading and takes none either. Use level 2 and 3 only where a part really is a sub-topic of the heading above it, not to make a heading look smaller.

#### Code and commands (F15, D98)

A `code` block's `language` decides how it is shown. Label shell code with one of three languages and the platform colours each word by its role (command, subcommand, option, argument, path, string, variable, operator, comment). Colour is never the only signal: the command is medium weight and a comment is italic. Other programming languages are coloured too, by four roles only (comment in italic, string, number and keyword in medium weight), when `language` is one of `python`, `c`, `cpp`, `go`, `javascript`, `typescript`, `java`, `rust`, `php`, `sql`, `yaml`, `json`, `toml`, `ini`, `css`, `dockerfile` or `asm` (x86, ARM and RISC-V; common aliases such as `py`, `js`, `ts`, `yml`, `nasm` and `riscv` work as well). `text`, `markdown`, `html`, `http` and any other label are shown as plain text. The text you write is never changed, and the copy button copies it exactly.

- **`bash`** for a script or one or more commands with no prompt and no output: `{"language": "bash", "code": "sudo iptables -A INPUT -p tcp --dport 22 -j ACCEPT"}`. Use a trailing `\` to continue a command on the next line.
- **`console`** for a terminal session: every command starts with `$ ` (or `# ` for root), and every line without a prompt is program output, shown as output and not as a command. Example code: `"$ ls -la /var/log\ntotal 8\ndrwxr-xr-x 2 root root 4096 Dec 9 nginx\n$ sudo systemctl restart nginx"`. Never leave out the prompt on a command inside a `console` block, or it is read as output.
- **`powershell`** for PowerShell commands and sessions (`PS C:\> ` prompts): `{"language": "powershell", "code": "Get-Process | Where-Object { $_.CPU -gt 100 } | Select-Object -First 5"}`.

A `bash` block whose first line starts with `$ ` is read as a session, like `console`. Do not put a command and its output in a `bash` block without prompts: the output would be coloured as commands. Write one command per line, keep lines short enough to read, and quote values the way a real shell would. Assessment questions take the same languages in an optional `code_language` next to `code`.

#### Layer stack

Layers top to bottom in display order (OSI: 7 first). Give each a `tag` (the number), a `name`, an optional `meta` shown on its tab (the data unit), a one or two sentence `description`, optional `tags` (examples, labelled by `tags_label`), optional `facts`, and an optional `note` (warning tone works well for "attack at this layer").

**Recursive layers (F20, D105).** The same block also draws layers that sit on several machines and are built on lower layers, and knowledge that repeats one pattern at smaller scales (it replaced the `zoom` block).

- `scopes` (up to 6): the columns of the stage, such as machines or zones (`id`, `label`, optional `icon`). Without scopes there is one full-width column.
- On a layer: an `id` (needed only when something refers to the layer), `span` (the scopes it covers; all when left out), `uses` (the ids of the lower layers it is built on), `items` (up to 8: `id`, `label`, `at` = the scope it sits in, optional `kind`, `note`, `detail`, `tone`, `icon`), `via` (the item of this layer that is built from the layers it uses, such as the cache a zoom-in opens), `repeats` (what this layer repeats from its neighbour in the chain: write it, it is the point of the block) and `open` (`start`, `end` or `both`: the layer continues beyond the drawn machines; its fill runs to the drawing's edge with no border there and an outward chevron) with an optional `open_label` beside the chevron (up to 32 characters, such as "to neighbour network"; without it, "continues outside"; only with `open`).
- **Depth is never written:** a layer that uses nothing has depth 1, otherwise one more than the deepest layer it uses. Higher depths are drawn on top. Without `uses`, layers are shown in the order you write them, top first, as a plain stack.
- Lines between items are drawn for you: an item at a scope connects to the items at the same scope in the layers its layer uses (without scopes, the `via` item connects to the whole layer below). Two layers **overlap** at a scope when a layer above uses both of them there; the learner can select the overlap. Add an entry to `overlaps` (`layers`, `at`, `label`, `detail`) only to explain one.
- `layer_kinds` (up to 4: `id`, `label`, `color` k1 to k6, `style` base, built or side) and `item_kinds` (up to 6: `id`, `label`, `shape` circle, diamond, square, hexagon or triangle, optional `color`, `description`) make repetition visible: layers of one kind share a tint and border, items share a shape. An item takes its layer kind's colour unless its kind sets one (a relay takes the colour of the layers it joins). No two layer kinds share a colour; no two item kinds share both shape and colour.
- `pattern` (optional) says in one sentence what repeats at every depth.
- **Connections (D107).** `links` (up to 24) draw a line you choose between two items: `from` and `to` are item ids (an item id must then be unique across the whole block, or the link is refused as `ambiguous_id`), `style` (`solid`, `dashed`, `dotted` or `bold`), `arrow` (`end`, `start`, `both` or `none`), an optional `label` (up to 40 characters, such as `flow allocation`) and an optional `kind`. `link_kinds` (up to 6: `id`, `label`, `style`, optional `color` k1 to k6) name the kinds in the legend; give a link the same `style` as its kind. A link replaces the line drawn for you between the same two items. A link to itself and two links with the same `from` and `to` are refused. Use links only for a relation the drawn lines do not show; label each one.
#### Sequence

2 to 5 `actors` with short ids and names, then the `messages` in order. Keep `label` to one word (`SYN`, `Query`) and `detail` very short (`seq=100`, `A?`): message text must fit between neighbouring actors, so long details overlap other lines with four or five actors. Put the explanation in `explanation`. `states` (optional) shows each actor's state after the message, such as TCP states.

#### Flow and tree

- **Flow:** `nodes` with `kind` start, step, decision or end, and `edges` with optional short labels ("Yes", "No"). Loops are allowed: an edge can go back. Layout is automatic; set `direction` to `right` for short wide flows.
- **Feedback loop (a flow with `layout: "loop"`):** list the ring's node ids in order in `loop` (3 to 10); every step needs an edge, including the one from the last node back to the first. An edge may say `effect: "same"` or `"opposite"` (the next step moves the same way, or the other way) and `delay: true`. If every edge of the ring has an effect, an odd number of `opposite` edges makes the loop balancing and an even number reinforcing; write that as `loop_kind` (`balancing` or `reinforcing`), which the platform checks against the effects and suggests when you leave it out. Never write `loop_kind` without effects that show it. `loop_label` (up to 40 characters) names the loop. A node outside the ring (an outside input, a `lever` you can change) needs an edge to or from a ring node and is drawn beside the ring. An edge between two ring nodes that is not the next step (a shortcut) is refused with `loop_chord`: model it as a node outside the ring, or as a second flow. The ring is only drawn when it fits the reading column: about six or fewer nodes with short labels. A longer loop, or one with long labels, is shown as a list that returns to its first step, which is also what a narrow screen gets; so keep loop labels short, and do not rely on the circle for a long loop.
- **Tree:** each node names its `parent`; exactly one node has none. `note` is a small second line (an ID, a type). Children appear in the order you list them.
- Any node with a `detail` can be selected by the learner. Use details for the "why", and keep labels to a few words.
- Both get an automatic text version for screen readers.

#### Colours on flow, tree, topology and cluster (D112)

A node (`flow` and `tree` nodes, `topology` devices, `cluster` items) and a connector (`flow` edges, `topology` links) take an optional `color`: one palette slot, `k1` to `k6` (blue, amber, violet, teal, magenta, olive), never a hex value. Left out, the drawing looks as it always did. A coloured node gets the slot's tint and edge; a coloured connector, its line and arrowhead. A tree child may also take `edge_color`: it colours the line from its parent to that child, with the same slots and legend rules (the root has no such line: `edge_color_on_root`). A role keeps its mark under a colour: a coloured `attacker` device keeps its red ring, drawn outside the colour, and a coloured `lever` keeps its accent edge.

- **Use colour sparingly**, for one idea the reader should see at a glance: one path through a flow, who owns which machines, which items share a trait the groups do not show. Two or three colours are plenty; most nodes stay default.
- **When colour carries meaning, add a `legend`**: `[{"color": "k1", "label": "Automatic"}, {"color": "k2", "label": "Needs an analyst"}]` (up to 6 entries, a label up to 40 characters). It is drawn under the diagram, read in the text version, and named in a node's popover. With a legend, each slot appears once (`duplicate_color`), every colour used must be in it (`color_not_in_legend`) and every entry must be used (`unused_legend_color`).
- Colour is never the only signal: the legend label, the text and the node kinds still have to say it. Do not colour to decorate, and do not use colour for what a `kind`, a zone `tone` or a group already shows.

#### Network topology

Devices are placed by `x` and `y` as percentages (0 to 100) of the canvas; `aspect` picks its shape (`4:3` gives more height for three zones). Zones are rectangles in the same units, coloured by `tone`: trusted, untrusted, dmz or neutral.

- A zone's drawn box includes room for its devices' icons and labels, so **leave about 18% between zones vertically** and keep devices at least 8% inside a zone's edges.
- Device `kind` picks the icon: router, switch, firewall, server, database, workstation, laptop, phone, access-point, cloud, internet, attacker.
- Put long explanations in `detail` (selectable), not in `address`, which is drawn under the label.
- Check the preview at phone width too: wide topologies scroll inside their own box.

#### Comparison, timeline, bit field

- **Comparison:** 2 to 4 columns, one value per column in every row. Keep each cell under about 15 words; on phones the table becomes one card per column.
- **Timeline:** events in order; `when` is free text (`09:02`, `1983`).
- **Bit field:** rows of fields, each field's bits written as 0s and 1s, at most 64 bits per row. Use `tone` to tell network from host bits, and `show_decimal` when each field is a meaningful number (octets).

#### Calculator

Pick the `tool` (`cidr`, `chmod` or `password-entropy`) and an optional starting value that shows the case you just explained. Everything runs in the learner's browser; nothing typed is sent or saved. Never put a real password in a password example.

#### Step-through

2 to 20 steps, each with a `title`, `text`, optional `parts` (a row of labelled boxes, such as headers wrapping data) and optional `state` (label and value pairs). Use **the same state labels in every step**: values that change from the previous step are highlighted, which is the point of the block.

#### Spectrum

One axis with labelled `ends` (`low` and `high`, such as "Faster" and "Slower") and 2 to 12 `markers`. Pick the `scale`: `linear`, `log` for values that span orders of magnitude (ticks at powers of ten), or `ordinal` for things with an order but no numbers (privilege rings: markers are spaced evenly in the order you write them, with no `value`). On linear and log every marker needs a `value` (greater than 0 on log); markers may be written in any order. `bands` (up to 4) shade a range with a label, such as "Memory"; they lie inside the markers' range and never overlap.

`unit`: write `ns` when the values are nanoseconds (axis labels read ns, µs, ms and s) or `B` when they are bytes (B, kB, MB, GB, TB). `B` is **decimal**: 1 kB is 1000 B, with a lowercase k. For binary sizes (KiB, MiB) use any other unit as free text and write the values in that unit; it is shown as written. An ordinal scale has no unit.

Learners select two markers to see how many times bigger one value is (and, on a log scale, the orders of magnitude between them), so make the values honest. **Every figure is a claim: list `sources` on the section, say in the `note` when a value is approximate ("about 60 ns"), and never invent a figure to fill the scale.** Keep labels short; put the explanation in `detail`.

#### Tension

A trade-off between two opposed sides, `left` and `right` (each a `label` and an optional `description`), and 2 to 7 named `settings` between them, such as the length of a CPU time slice. Learners move a slider through the settings and a balance tilts toward the side that setting favours. Each setting has a `label` (short, it is read out as the slider's value), a `position`, a `text` explaining it, and optionally `left_effect` and `right_effect`: one plain sentence each saying what that side gains or loses at this setting.

`position` runs from 0 (fully favours the left side) to 100 (fully favours the right side) and **must rise strictly from one setting to the next**; it sets how far the balance tilts, so it does not need to be evenly spaced. `initial` names the setting shown first (otherwise the first). `recommended` (`setting` and an optional `note`) marks one setting as the sweet spot; use it only when the source says there is one, not as your own opinion.

Both sides should be real: a tension where one side always wins is a recommendation, not a trade-off. **Every figure is a claim: list `sources` on the section, take numbers exactly from what you read, and say when they are an example rather than a measurement.**

#### Cluster

A set of items sorted into 2 to 6 `groups`. Each group has a `label`, a `common` line (up to 200 characters: **what every member shares**, the point of the block, shown first when a learner selects the group), and optionally a `tone` (`trusted`, `untrusted`, `dmz`, `neutral`, `accent` or `muted`; the same colours as a network topology's zones). An item has a short `label`, the `groups` it belongs to (one or two ids), and optionally a `kind` (a device kind such as `server`, `firewall` or `attacker`, or `concept`), a `detail`, and a `ref`.

An item in two groups is real information: it sits in the overlap of two circles (with two or three groups) or appears in both cards (with four to six). Do not put an item in a second group to be safe; use it only when the source says it belongs to both. A region of a two or three group drawing holds at most 6 items (more is refused with `region_full`), and the circles are drawn only when every chip fits inside them and the drawing fits the reading column: about 3 short-labelled items per region with two groups, fewer with three. A package import warns (`region_cards`, never a refusal) when a region of a two or three group cluster holds more than 3 items: "circles won't be drawn; this will show as cards". Otherwise the same groups are shown as cards, which is also what four to six groups and a phone get, so never rely on the circles; keep labels short and say what matters in `common` and `detail`. Every group needs at least one item.

`ref` is a security identifier: an ATT&CK technique (`T1557`, `T1557.002`), `CWE-79`, `CVE-2021-44228` or `CAPEC-94`. Write only the identifier; the platform turns it into a link to attack.mitre.org, cwe.mitre.org, cve.org or capec.mitre.org, and refuses anything else. **Every grouping is a claim: list `sources` on the section, copy tactic and class names exactly from the page you read, and say in an item's `detail` which source puts it in two groups.**

#### Knowledge check

1 to 3 questions per block, ideally at the end of each lesson. They are **practice**: never graded, never saved, and they don't affect lesson completion. Answers are sent with the lesson, so never reuse these questions in graded assessments.

- Ask about applying the idea ("a server receives thousands of SYNs…"), not recalling a sentence.
- Give 3 or 4 options. Wrong options should be mistakes a learner might really make.
- Tick every correct option. More than one correct option makes it a "choose all that apply" question, which the learner is told.
- Always write an `explanation` saying *why* the answer is right. It is shown whether the learner is right or wrong.

#### 3D scene and 3D script

Use 3D when space or movement is the lesson: a packet crossing devices, layers around an asset. Read `docs/SANDBOXED_3D.md` in the repository for how it is isolated.

- Start with a **3D scene** (shapes, labels, links with moving packets, animations, click-to-explain, guided steps). Use a **3D script** only when a scene truly can't express it; scripts can be switched off by the operator (`CONTENT_SCRIPTED_3D=false`).
- The **text description is required** and must stand on its own: it is what screen-reader users get, and what everyone gets on devices that can't run 3D. Describe what is shown and what the steps explain.
- Frame the camera so all objects fill most of the view at the start; the preview shows the result. Check each guided step's camera.
- Budgets: up to 150 objects and links, 8 lights, 20 steps. Fewer is better: the pilot scenes use under ten objects each.
- Label objects with `text`; put explanations in `info` (click to read) and in guided steps.
<!-- end include -->
<!-- include: CONTENT_AUTHORING_GUIDE §5 -->
### 5. Before you publish

- [ ] The lesson reads well with every visual skipped.
- [ ] Each visual shows something the text alone doesn't.
- [ ] Every 3D block has a complete text description; every image has alt text.
- [ ] Facts, numbers and IDs are checked against a primary source, linked in Further reading.
- [ ] Examples use documentation addresses and domains.
- [ ] The lesson ends with a knowledge check whose explanations teach.
- [ ] Preview checked at desktop and phone width, in light and dark themes.
- [ ] Objectives, summary and key takeaways match what the lesson actually teaches.
<!-- end include -->

## 5. Long text, code and images: zip bundles

When the package has images, or long prose and code that are hard to escape inside JSON, the administrator may ask for a **zip bundle** (`.ccpkg.zip`) instead:

<!-- shared: zip -->
- A `.json` file can also hold a whole lesson, which lets a course bundle keep one file per lesson: `{ "chapter": 2, "document": { "$file": "lessons/arp.json" } }`.
- An image is `{ "file": "media/osi-layers.png", "alt": "What the image shows" }` wherever a block expects an image (a `media` block's `media`, a post's `cover`). PNG, JPEG or WebP (GIF is refused), at most 5 MB and 64 to 6000 pixels on each side; alt text of 3 to 250 characters is required.

Without a zip, write everything inline in the JSON.

## 6. JSON pitfalls

<!-- shared: json-pitfalls -->

### When the platform refuses a package

<!-- shared: errors -->

**A block that fails is imported as broken, not refused (D105).** An unknown block type, a payload that breaks its schema or rules, or an old `zoom` block that does not convert does not make the package invalid: the block is stored in the draft exactly as you wrote it, the report lists it under `broken_blocks` with the same path, code, expected and found as any issue, and learners see a placeholder until it is fixed. Treat every `broken_blocks` entry as an error to fix: send a corrected package, or fix the block in the editor. An old `zoom` block that converts is imported as a `layer-stack`. Headings, sources, keys and every other field are still refused as before.

<!-- generated: limits -->

## 8. Before you answer

- [ ] One JSON document with `format`, `format_version` 1, `kind`, `generator`, `target` and, for an existing lesson, `base.lesson_fingerprint`.
- [ ] Existing sections named by `uuid` copied from the overview; new sections have a `key` (the heading as a slug) and no `uuid`.
- [ ] Every `type` is in the block reference, and every `payload` matches its schema with no extra fields.
- [ ] Every fact-stating section has a real source; uncertain sources say "needs verification"; nothing is invented.
- [ ] A recap after each long or dense block; at most one or two fun facts; anecdotes sourced, legends called legends.
- [ ] Nothing repeats another lesson or a related course; terms already explained are used, not re-explained.
- [ ] Documentation addresses (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`, `example.com`) instead of real hosts.
- [ ] The JSON parses: quotes and backslashes escaped, `\n` for line breaks, no trailing commas.

## 9. A prompt the administrator can use

> You are writing content for CyberCompass. Read the attached AI authoring guide and course overview. Then write a `lesson-sections` package for the lesson `<slug>` that <what is wanted>. Fill the objectives marked "no dedicated section found" first. Name existing sections by their uuid from the overview, and give a key only to new sections. Cite real sources for every fact and mark anything uncertain "needs verification". Add a recap after any dense block and at most one fun fact. Answer with the JSON package only.

<!-- generated: block-reference -->

## 11. Content files in the repository (YAML)

<!-- shared: content-files -->
