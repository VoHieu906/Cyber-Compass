-- Lessons, posts and their sections (block documents, D55), architectures, course maps and media.
-- Lessons and sections have two unique keys each (slug or uuid, and a position), so they are read
-- then updated or inserted, never upserted: an upsert could update the row holding the position.

-- name: LessonsBySlugs :many
SELECT l.id, l.slug, l.course_chapter_id, l.position, l.status, l.published_at, l.created_by, l.updated_by,
  EXISTS (SELECT 1 FROM lesson_drafts d WHERE d.lesson_id = l.id) AS has_draft
FROM lessons l WHERE l.slug IN (sqlc.slice('slugs'));

-- name: ParkLessons :exec
UPDATE lessons SET position = position + 10000 WHERE id IN (sqlc.slice('ids'));

-- name: LessonPositionTaken :one
SELECT EXISTS (SELECT 1 FROM lessons WHERE course_chapter_id = ? AND position = ? AND id <> ?) AS taken;

-- name: MaxLessonPosition :one
SELECT CAST(COALESCE(MAX(position), 0) AS SIGNED) AS max_position FROM lessons WHERE course_chapter_id = ? AND position < 10000;

-- name: InsertLesson :execlastid
INSERT INTO lessons (course_chapter_id, slug, title, summary, objectives, key_takeaways, resources, estimated_minutes, position, status, published_at, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'published', ?, NOW(), NOW());

-- name: UpdateLesson :exec
UPDATE lessons SET course_chapter_id = ?, title = ?, summary = ?, objectives = ?, key_takeaways = ?, resources = ?,
  estimated_minutes = ?, position = ?, status = 'published', published_at = ?, updated_at = NOW()
WHERE id = ?;

-- name: RemovedLessons :many
SELECT id, slug FROM lessons
WHERE course_chapter_id IN (sqlc.slice('chapters')) AND slug NOT IN (sqlc.slice('slugs'))
  AND status = 'published' AND updated_by IS NULL AND created_by IS NULL
ORDER BY id;

-- name: ArchiveLesson :exec
UPDATE lessons SET status = 'archived', updated_at = NOW() WHERE id = ?;

-- name: ParkLessonSections :exec
UPDATE lesson_sections SET position = position + 10000 WHERE lesson_id = ?;

-- name: LessonSectionIDByUUID :one
SELECT id FROM lesson_sections WHERE uuid = ?;

-- name: InsertLessonSection :exec
INSERT INTO lesson_sections (uuid, lesson_id, position, type, heading, heading_level, payload, sources, issues, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW());

-- name: UpdateLessonSection :exec
UPDATE lesson_sections SET lesson_id = ?, position = ?, type = ?, heading = ?, heading_level = ?, payload = ?, sources = ?, issues = ?, updated_at = NOW()
WHERE id = ?;

-- name: LessonSectionUUIDs :many
SELECT uuid FROM lesson_sections WHERE lesson_id = ?;

-- name: DeleteLessonSection :exec
DELETE FROM lesson_sections WHERE lesson_id = ? AND uuid = ?;

-- name: LessonSectionOwners :many
SELECT s.uuid, l.slug FROM lesson_sections s JOIN lessons l ON l.id = s.lesson_id WHERE s.uuid IN (sqlc.slice('uuids'));

-- name: ReferencedLessonSections :many
-- Sections an active exercise question points at (D30): read from the learning module's tables.
SELECT s.uuid, s.heading, q.`key` FROM exercise_questions q
JOIN exercises e ON e.id = q.exercise_id
JOIN lesson_sections s ON s.id = q.lesson_section_id
WHERE e.lesson_id = ? AND q.is_archived = 0
ORDER BY q.position;

-- name: UpsertArchitecture :exec
INSERT INTO lesson_architectures (lesson_id, architecture, created_at, updated_at) VALUES (?, ?, NOW(), NOW())
ON DUPLICATE KEY UPDATE architecture = VALUES(architecture), updated_at = NOW();

-- name: DeleteArchitecture :exec
DELETE FROM lesson_architectures WHERE lesson_id = ?;

-- name: CourseGraph :one
SELECT graph, lock_version, updated_by FROM course_graphs WHERE course_id = ?;

-- name: UpsertCourseGraph :exec
INSERT INTO course_graphs (course_id, graph, lock_version, updated_by, created_at, updated_at) VALUES (?, ?, ?, NULL, NOW(), NOW())
ON DUPLICATE KEY UPDATE graph = VALUES(graph), lock_version = VALUES(lock_version), updated_by = NULL, updated_at = NOW();

-- name: DeleteCourseGraph :exec
DELETE FROM course_graphs WHERE course_id = ?;

-- name: AllArchitectures :many
SELECT a.id, a.architecture, l.slug, l.id AS lesson_id FROM lesson_architectures a JOIN lessons l ON l.id = a.lesson_id ORDER BY a.id;

-- name: AllCourseGraphs :many
SELECT g.id, g.graph, c.slug, c.id AS course_id FROM course_graphs g JOIN courses c ON c.id = g.course_id ORDER BY g.id;

-- name: PublishedLessonSlugsOfCourse :many
SELECT l.slug FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
WHERE ch.course_id = ? AND l.status = 'published'
ORDER BY ch.position, l.position;

-- name: ArchitecturesOfCourse :many
SELECT l.slug, a.architecture FROM lesson_architectures a
JOIN lessons l ON l.id = a.lesson_id JOIN course_chapters ch ON ch.id = l.course_chapter_id
WHERE ch.course_id = ? AND l.status = 'published';

-- name: PostsBySlugs :many
SELECT p.id, p.slug, p.published_at, p.created_by, p.updated_by,
  EXISTS (SELECT 1 FROM post_drafts d WHERE d.post_id = p.id) AS has_draft
FROM posts p WHERE p.slug IN (sqlc.slice('slugs'));

-- name: InsertPost :execlastid
INSERT INTO posts (slug, title, summary, cover, tags, estimated_minutes, status, published_at, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, 'published', ?, NOW(), NOW());

-- name: UpdatePost :exec
UPDATE posts SET title = ?, summary = ?, cover = ?, tags = ?, estimated_minutes = ?, status = 'published', published_at = ?, updated_at = NOW()
WHERE id = ?;

-- name: RemovedPosts :many
SELECT id, slug FROM posts
WHERE slug NOT IN (sqlc.slice('slugs')) AND status = 'published' AND updated_by IS NULL AND created_by IS NULL
ORDER BY id;

-- name: ArchivePost :exec
UPDATE posts SET status = 'archived', updated_at = NOW() WHERE id = ?;

-- name: ParkPostSections :exec
UPDATE post_sections SET position = position + 10000 WHERE post_id = ?;

-- name: PostSectionIDByUUID :one
SELECT id FROM post_sections WHERE uuid = ?;

-- name: InsertPostSection :exec
INSERT INTO post_sections (uuid, post_id, position, type, heading, heading_level, payload, sources, issues, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW());

-- name: UpdatePostSection :exec
UPDATE post_sections SET post_id = ?, position = ?, type = ?, heading = ?, heading_level = ?, payload = ?, sources = ?, issues = ?, updated_at = NOW()
WHERE id = ?;

-- name: PostSectionUUIDs :many
SELECT uuid FROM post_sections WHERE post_id = ?;

-- name: DeletePostSection :exec
DELETE FROM post_sections WHERE post_id = ? AND uuid = ?;

-- name: PostSectionOwners :many
SELECT s.uuid, p.slug FROM post_sections s JOIN posts p ON p.id = s.post_id WHERE s.uuid IN (sqlc.slice('uuids'));

-- name: MediaByUUIDs :many
SELECT uuid, path, alt, source, width, height, size_bytes FROM lesson_media WHERE uuid IN (sqlc.slice('uuids'));

-- name: AllMediaPaths :many
SELECT uuid, path FROM lesson_media ORDER BY id;

-- name: InsertMedia :exec
INSERT INTO lesson_media (uuid, path, source, alt, width, height, size_bytes, content_sha256, uploaded_by, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, NOW(), NOW());

-- name: MediaWithoutHash :many
SELECT uuid, path FROM lesson_media WHERE content_sha256 IS NULL ORDER BY id;

-- name: SetMediaHash :exec
UPDATE lesson_media SET content_sha256 = ? WHERE uuid = ?;

-- name: UpdateMediaAlt :exec
UPDATE lesson_media SET alt = ?, updated_at = NOW() WHERE uuid = ?;

-- name: BumpLessonDraft :exec
-- A forced import overwrites the live lesson: the working copy an admin has open is stale, so their next save is a 409.
UPDATE lesson_drafts SET lock_version = lock_version + 1, updated_at = NOW() WHERE lesson_id = ?;

-- name: BumpPostDraft :exec
UPDATE post_drafts SET lock_version = lock_version + 1, updated_at = NOW() WHERE post_id = ?;

-- name: LessonsWaitingToBeAnnounced :many
-- Lessons learners can already see but were not told about: an import leaves them waiting (ARCHITECTURE §6.5).
SELECT l.id FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id JOIN courses c ON c.id = ch.course_id
WHERE c.is_published = 1 AND l.status = 'published' AND l.announced_at IS NULL;
