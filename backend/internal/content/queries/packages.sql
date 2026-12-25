-- Content packages (ARCHITECTURE §6.9): lookups by slug for the planner, and what the course
-- overview reads. Everything here is a table the content module owns.

-- name: LessonBySlug :one
SELECT id, slug, course_chapter_id, status, published_at, created_by, updated_by FROM lessons WHERE slug = ?;

-- name: PostBySlug :one
SELECT id, slug, status, published_at, created_by, updated_by FROM posts WHERE slug = ?;

-- name: ChapterTitlesOfCourse :many
SELECT id, title, position FROM course_chapters WHERE course_id = ? ORDER BY position, id;

-- name: PostSectionUUIDsOf :many
SELECT uuid FROM post_sections WHERE post_id = ?;

-- name: OverviewCourse :one
SELECT c.id, c.slug, c.title, c.summary, c.objectives, c.difficulty, c.domain_id, d.name AS domain
FROM courses c JOIN domains d ON d.id = c.domain_id WHERE c.id = ?;

-- name: OverviewSkills :many
SELECT s.name FROM skills s JOIN course_skills cs ON cs.skill_id = s.id WHERE cs.course_id = ? ORDER BY s.name;

-- name: OverviewPrerequisites :many
SELECT c.slug, c.title FROM courses c JOIN course_prerequisites p ON p.prerequisite_course_id = c.id WHERE p.course_id = ? ORDER BY c.title;

-- name: OverviewRelated :many
SELECT c2.id, c2.slug, c2.title, c2.summary FROM courses c1
JOIN courses c2 ON c2.domain_id = c1.domain_id AND c2.id <> c1.id AND c2.is_published = 1
WHERE c1.id = ? ORDER BY c2.title LIMIT 5;

-- name: OverviewRelatedLessons :many
SELECT l.title FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
WHERE ch.course_id = ? AND l.status = 'published' ORDER BY ch.position, l.position;

-- name: OverviewChapters :many
SELECT id, title, position FROM course_chapters WHERE course_id = ? ORDER BY position, id;

-- name: OverviewLessons :many
SELECT l.id, l.slug, l.status, l.course_chapter_id FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
WHERE ch.course_id = ? AND l.status <> 'archived' ORDER BY ch.position, l.position;

-- name: InsertPackageMedia :exec
INSERT INTO lesson_media (uuid, path, source, alt, width, height, size_bytes, content_sha256, uploaded_by, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW());

-- name: MediaByHashes :many
SELECT uuid, content_sha256, alt FROM lesson_media WHERE content_sha256 IN (sqlc.slice('hashes')) ORDER BY id;

-- name: CourseSlugByID :one
SELECT slug FROM courses WHERE id = ?;

-- name: PackageMedia :many
SELECT uuid, path, alt FROM lesson_media WHERE uuid IN (sqlc.slice('uuids'));
