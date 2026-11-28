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
- Markdown in text is limited: `**bold**`, `` `code` ``, `[label](https://…)`, `- ` bullets, `1. ` lists. No HTML.
- Use plain characters: straight quotes in code, real Unicode in prose (é, ü) rather than HTML entities.
<!-- end fragment -->

<!-- fragment: errors -->
The platform checks every package before anything is saved, and shows the administrator a preview. A package with errors is refused whole; nothing is written. Each error names the **place** in your package where it was found, then says what is wrong, for example:

```
- document.title: This field is required.
- document.summary: Use at most 500 characters.
```

The administrator can copy these lines and send them back to you. When they do, **fix only those errors**, keep everything else exactly as it was, and return the **complete** package again as a single JSON document. Paths count lists from 0 (`items.1` is the second item). Warnings are not errors: the package can still be imported, and a person reads them in the preview.

Nothing you write goes live. An imported package lands in a **draft**; a person reviews it and publishes it.
<!-- end fragment -->
