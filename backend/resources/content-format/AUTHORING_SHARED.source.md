<!-- The parts of both AI guides (AI_AUTHORING_GUIDE.md for lessons and posts, LAB_AUTHORING_GUIDE.md for labs) that say the same thing. Edit them here only: content:format-guide includes each fragment in both guides, and a test fails if either committed guide drifts. -->

<!-- fragment: envelope-fields -->
- `format` is always `"cybercompass.content"` and `format_version` is `1`.
- `kind` says what the package is; each guide lists the kinds it writes.
- `generator` is free text (your name and the date). It is shown in the preview and the audit log.
- `target` names what the package applies to (a slug); `base` carries the fingerprint of the version you worked from, so the administrator is warned when the content changed since.
<!-- end fragment -->

<!-- fragment: zip -->
- `manifest.json` at the root holds the envelope.
- Anywhere in it, `{ "$file": "texts/notes.md" }` is replaced by the text of that file (UTF-8). A `.json` file is read as a JSON value instead.
- Paths are relative, use forward slashes and stay inside the bundle.
<!-- end fragment -->

<!-- fragment: json-pitfalls -->
- Escape every double quote inside a string as `\"` and every backslash as `\\` (Windows paths, regular expressions).
- A line break inside a string is `\n`; a real line break is invalid JSON. Code blocks and multi-paragraph prose need `\n` between lines, and `\n\n` between paragraphs.
- No trailing commas, no comments, no single quotes.
- Markdown in text is limited: `**bold**`, `*italic*`, `++underline++`, `` `code` ``, `[label](https://…)`, `- ` bullets, `1. ` lists. No HTML.
- Use plain characters: straight quotes in code, real Unicode in prose (é, ü) rather than HTML entities.
<!-- end fragment -->

<!-- fragment: errors -->
The platform checks every package before anything is saved, and shows the administrator a preview. A package with errors is refused whole; nothing is written. Each error is one line: the **place** in your package, a stable **code**, and a sentence that says what was **expected**, what was **found** there and, where it helps, a short valid **example**:

```
- document.title [required]: This field is required. Expected a title of 1 to 200 characters; found: no title.
- document.sections.2.payload.tone [enum]: Expected one of: info, tip, warning, recap, fun-fact; found: "loud". Example: "tip".
- operations.1.key [unknown_key]: Expected the key of a section of this lesson: devices-by-layer, arp-in-practice; found: "devices".
```

The administrator can copy these lines and send them back to you. When they do, **fix only those errors**, keep everything else exactly as it was, and return the **complete** package again as a single JSON document. Paths count lists from 0 (`items.1` is the second item). Warnings are not errors: the package can still be imported, and a person reads them in the preview.

Nothing you write goes live. An imported package lands in a **draft**; a person reviews it and publishes it.
<!-- end fragment -->

<!-- fragment: content-files -->
Packages are how new or changed content reaches the platform through the admin console, and they stay JSON. The content that ships with the platform itself lives in **YAML files** in the repository (`backend/content/`), one file per course, post, lab, exercise set, and one each for domains, topics, careers and the assessment. Every file type has a **JSON Schema** in `backend/contracts/content/`:

| File | Schema |
|---|---|
| `domains.yaml` | `domains.schema.json` |
| `topics.yaml` | `topics.schema.json` |
| `careers.yaml` | `careers.schema.json` |
| `assessment.yaml` | `assessment.schema.json` |
| `courses/<slug>.yaml` | `course.schema.json` (each section's `payload` follows its block schema in `backend/contracts/blocks/schemas/`) |
| `exercises/<course>.yaml` | `exercises.schema.json` |
| `posts/<slug>.yaml` | `post.schema.json` |
| `labs/<slug>.yaml` | `lab.schema.json` (the `scenario` follows its engine's schema in `backend/contracts/labs/`) |

When you are asked for a content file instead of a package:

- Start the file with its schema line, for example `# yaml-language-server: $schema=../../contracts/content/course.schema.json`, and validate against that schema before answering.
- Write a section as `type`, `heading`, optional `key`, then `payload` (and `sources`); never write a `uuid` for a new section.
- Use literal blocks for multi-line text and code: `text: |-` followed by the lines indented two more spaces. Inside a literal block nothing needs escaping.
- Quote any value YAML would read as something else: dates (`published_at: "2026-11-01"`), `yes`, `no`, `on`, `off`, `null`, numbers meant as text, and anything starting with `*`, `&`, `!`, `%`, `@`, `` ` ``, `{`, `[` or `#`.
- Indent with two spaces, never tabs; keys appear once per object.
- The import checks every file against its schema and the cross-file rules before anything is written, and reports each problem as `file:line:column path: message`. Fix exactly those lines.
<!-- end fragment -->
