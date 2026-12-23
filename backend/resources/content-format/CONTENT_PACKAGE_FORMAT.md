# Content package format, version 1

The format for moving lessons, blog posts and blocks into and out of the CyberCompass admin console (F6, ARCHITECTURE D67 to D71). It is written for the people who maintain the platform; chatbots read the [AI authoring guide](AI_AUTHORING_GUIDE.md), which covers the same format with writing rules and the generated block reference.

## Files

| File | Use |
|---|---|
| `*.ccpkg.json` | One UTF-8 JSON document: the envelope below. What a chatbot normally produces. At most 10 MB. |
| `*.ccpkg.zip` | `manifest.json` (the envelope) at the root, plus text, JSON and image files it names. For images, long texts and whole courses. At most 250 MB compressed. |

In a zip, `{"$file": "path"}` anywhere in the manifest is replaced by that file: a parsed JSON value for `.json` (which may name further files, three levels deep), otherwise its UTF-8 text with line endings normalised. Images are `{"file": "media/x.png", "alt": "..."}` wherever a block expects a media id, and a post's `cover`; they go through the upload pipeline (WebP on the uploads disk) when the package is applied. Outside a zip both forms are refused.

Every limit (sizes, entry count, compression ratio, JSON depth, extensions) is a constant of `backend/internal/content/packages` (`reader.go`, `bundle.go`, `kinds.go`), checked before anything is unpacked or decoded.

## Envelope

| Field | Required | Meaning |
|---|---|---|
| `format` | yes | `"cybercompass.content"` |
| `format_version` | yes | `1`. A newer version is refused with a message naming the version this app reads. |
| `kind` | yes | `lesson`, `lesson-sections`, `post`, `post-sections`, `course` (zip only) or `lab` (a whole lab, see LAB_AUTHORING_GUIDE.md) |
| `generator` | no | Free text, kept in the audit log |
| `target` | per kind | `lesson` / `post` (slug) for the `-sections` kinds; `course` and `chapter` (exact title or 1-based number) for a new lesson and for `course` |
| `base` | no | `lesson_fingerprint`, `post_fingerprint` or `lab_fingerprint` from the overview or an export; a mismatch is a warning, and changes how a missing key is explained |
| `document` | `lesson`, `post`, `lab` | The whole document (a lab: its `slug` and the fields of its definition) |
| `documents` | `course` | `[{"chapter", "document"}]`, at most 60; may be empty (or absent) when `course` or `chapters` is present |
| `course` | no (`course` kind) | The course's details: `title`, `summary`, `description`, `domain`, `difficulty`, `objectives`, `skills`, `prerequisites` (and optionally `slug`, which must equal `target.course`). Creates the course unpublished, or updates an unpublished one; a published course keeps its details (warning `course_published`). Validated by `course.schema.json` and the same rules as the admin form (unknown domain, skill or course, self prerequisite, prerequisite cycle) |
| `chapters` | no (`course` kind) | `[{"title"}]` in order; an existing title is kept, a new one is added at the end. Lessons name their chapter by title or number |
| `graph` | no (`course` kind) | The course map, validated against the lessons of the package and the course. A map saved in the admin is skipped unless the import sets `replace_map` (admin checkbox, `--replace-map` on the command line) |
| `operations` | `-sections` kinds | At most 200, applied in order |

## Sections and identity

A section is `{key, type, heading, payload, sources}` in the stored shape; `payload` is validated by the block's JSON Schema and rules through `blocks.Registry`, `sources` by `backend/contracts/documents/schemas/sources.json`. Nothing in the package code knows a block type.

- **Keys are not stored.** A section's key is its heading as a slug (`documents.SectionKeys`: explicit key in content files, else the heading slug, else `type-n`, with `-2` for repeats), so it changes when the heading does. The planner warns when a package key will read back differently.
- **UUIDs are stable.** An operation or a whole-document section names an existing section by `uuid`, `key` or both; both naming different sections is refused. A matched section keeps its UUID. A new section gets a UUIDv5 of the document's slug and the key, or a random UUID if that one is already used in the document. A UUID in a package is accepted only if it already belongs to the same document.
- **References are protected.** Removing a section that an active exercise question (D30) or the lesson's architecture (D57) names is refused.

Operations: `append {section}`, `insert_after {uuid|key, section}`, `insert_before {uuid|key, section}`, `replace {uuid|key, section}`, `remove {uuid|key}`.

## What an import does

1. The package is read (`reader.go`) and planned (`plan.go`): every error by its place in the package (at most 100 reported, the rest counted), warnings (stale fingerprint, factual blocks without sources, plain http sources, keys that will read back differently, a content-file lesson becoming database-owned, a new lesson on no topic and off the course map, a draft the package applies on top of), and the section changes per document.
2. Applying (`Service.ImportSource`) plans again in one transaction, refuses when a draft changed since the preview, stores the images, creates new lessons and posts as drafts, writes every draft through the working copy (the same validation as an editor save) and records one audit entry per document. Nothing is published.

A `course` package also creates the course, its chapters and its map in that transaction, in this order: course, chapters, lessons, map (ARCHITECTURE §6.9). The course is never published by an import, and a new lesson joins no roadmap topic (D62). Planning validates every lesson, chapter link and map edge against the package's own course, so a course that does not exist yet is checked against what the package would create. The report's `course` block says what happens: `{slug, action: create|update|unchanged|skipped|none, fields, chapters: [{title, action: create|exists}], map: {action: none|create|replace|unchanged|skip}}`. A map applied over a map saved in the admin is recorded in the audit log (`course_graph.saved`, `source: package`) and stays restorable from the map's history. `content:package validate|import --replace-map` and the transfer's `validate` body `{replace_map: true}` allow the replacement; `content:package export --course <slug> --out <file>.ccpkg.zip` writes a course (details, chapters, lessons, images and map) that imports back unchanged.

In the admin console uploads go in parts (presigned multipart uploads to the private Cloud Storage bucket in production, through the API locally), and validating, applying and zip exports run on the queue worker (`content_transfers`, D70). From the command line: `content:package validate|import|export`.

## Exports

- A lesson or post as `.ccpkg.json`: the working copy, with keys (and, for chosen sections, `replace` operations naming key and uuid) and `base` fingerprint. Images stay media UUIDs, which import back on the same installation.
- A lesson, post or course as `.ccpkg.zip`: the same, with every image it names under `media/` as `{file, alt}`, so it imports on another installation.
- The **course overview** (Markdown or JSON) for chatbots, exported from **Admin → Courses → Export course overview**.

## Changing the format

Add a block type through the registry (schema, checks, zod mirror, fixtures, renderer) and write its rules in both guides (`<!-- block: type -->` in `AI_AUTHORING_GUIDE.source.md` and the same text in `docs/CONTENT_AUTHORING_GUIDE.md`): packages, the round-trip test and the generated guide pick it up, and a test fails while the rules are missing. Change the envelope only with a new `format_version`, keeping version 1 readable.
