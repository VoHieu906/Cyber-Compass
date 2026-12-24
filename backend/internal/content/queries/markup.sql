-- content:check-markup (F28, D114): reads every live section and draft, locks and changes nothing.

-- name: MarkupLessons :many
SELECT slug, key_takeaways FROM lessons ORDER BY id;

-- name: MarkupLessonSections :many
SELECT l.slug, s.position, s.type, s.payload
FROM lesson_sections s JOIN lessons l ON l.id = s.lesson_id ORDER BY l.id, s.position;

-- name: MarkupPostSections :many
SELECT p.slug, s.position, s.type, s.payload
FROM post_sections s JOIN posts p ON p.id = s.post_id ORDER BY p.id, s.position;

-- name: MarkupLessonDrafts :many
SELECT l.slug, d.snapshot FROM lesson_drafts d JOIN lessons l ON l.id = d.lesson_id ORDER BY l.id;

-- name: MarkupPostDrafts :many
SELECT p.slug, d.snapshot FROM post_drafts d JOIN posts p ON p.id = d.post_id ORDER BY p.id;
