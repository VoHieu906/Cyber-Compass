-- The admin authoring of lessons (ARCHITECTURE §6.7): the lesson row, its draft and revisions, the
-- course structure screens and the lesson list. Every read of learning's tables is a count or an
-- existence check that decides whether a lesson may be deleted.

-- name: LockLesson :one
SELECT id, slug, course_chapter_id, title, summary, estimated_minutes, objectives, key_takeaways, resources, status, published_at, position, created_by, updated_by
FROM lessons WHERE id = ? FOR UPDATE;

-- name: LessonByID :one
SELECT id, slug, course_chapter_id, title, summary, estimated_minutes, objectives, key_takeaways, resources, status, published_at, position, created_by, updated_by
FROM lessons WHERE id = ?;

-- name: LessonDraft :one
SELECT d.snapshot, d.lock_version, d.updated_at, COALESCE(u.name, '') AS editor
FROM lesson_drafts d LEFT JOIN users u ON u.id = d.updated_by WHERE d.lesson_id = ?;

-- name: LessonDraftForUpdate :one
SELECT snapshot, lock_version FROM lesson_drafts WHERE lesson_id = ? FOR UPDATE;

-- name: InsertLessonDraft :exec
INSERT INTO lesson_drafts (lesson_id, snapshot, lock_version, updated_by, created_at, updated_at) VALUES (?, ?, 1, ?, NOW(), NOW());

-- name: UpdateLessonDraft :exec
UPDATE lesson_drafts SET snapshot = ?, lock_version = lock_version + 1, updated_by = ?, updated_at = NOW() WHERE lesson_id = ?;

-- name: DeleteLessonDraft :exec
DELETE FROM lesson_drafts WHERE lesson_id = ?;

-- name: LastLessonRevision :one
SELECT CAST(COALESCE(MAX(version), 0) AS SIGNED) AS version FROM lesson_revisions WHERE lesson_id = ?;

-- name: InsertLessonRevision :exec
INSERT INTO lesson_revisions (lesson_id, version, snapshot, note, created_by, created_at) VALUES (?, ?, ?, ?, ?, NOW());

-- name: LessonRevisionSnapshot :one
SELECT snapshot FROM lesson_revisions WHERE lesson_id = ? AND version = ?;

-- name: LessonRevisions :many
SELECT r.version, r.snapshot, r.note, r.created_at, COALESCE(u.name, '') AS author
FROM lesson_revisions r LEFT JOIN users u ON u.id = r.created_by
WHERE r.lesson_id = ? ORDER BY r.version;

-- name: ForeignLessonSectionUUIDs :many
SELECT uuid FROM lesson_sections WHERE uuid IN (sqlc.slice('uuids')) AND lesson_id <> ?;

-- name: LessonArchitecture :one
SELECT architecture FROM lesson_architectures WHERE lesson_id = ?;

-- name: SlugsInOtherCourses :many
SELECT l.slug FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
WHERE l.slug IN (sqlc.slice('slugs')) AND ch.course_id <> ?;

-- name: LessonSlugTaken :one
SELECT EXISTS (SELECT 1 FROM lessons WHERE slug = ? AND id <> ?) AS taken;

-- name: LessonTopics :many
SELECT t.slug, t.title FROM topic_lessons tl JOIN topics t ON t.id = tl.topic_id WHERE tl.lesson_id = ? ORDER BY t.id;

-- name: LessonHasProgress :one
SELECT EXISTS (SELECT 1 FROM lesson_progress WHERE lesson_id = ?) AS has_progress;

-- name: LessonHasTopics :one
SELECT EXISTS (SELECT 1 FROM topic_lessons WHERE lesson_id = ?) AS has_topics;

-- name: LessonHasExercise :one
SELECT EXISTS (SELECT 1 FROM exercises WHERE lesson_id = ?) AS attached;

-- name: LessonHasLab :one
SELECT EXISTS (SELECT 1 FROM labs WHERE lesson_id = ?) AS attached;

-- name: InsertAuthoredLesson :execlastid
INSERT INTO lessons (course_chapter_id, slug, title, summary, objectives, key_takeaways, resources, estimated_minutes, position, status, created_by, updated_by, created_at, updated_at)
VALUES (?, ?, ?, '', '[]', '[]', '[]', 10, ?, 'draft', ?, ?, NOW(), NOW());

-- name: PublishLessonRow :exec
UPDATE lessons SET course_chapter_id = ?, position = ?, slug = ?, title = ?, summary = ?, estimated_minutes = ?,
  objectives = ?, key_takeaways = ?, resources = ?, status = 'published', published_at = COALESCE(published_at, NOW()),
  updated_by = ?, updated_at = NOW()
WHERE id = ?;

-- name: ArchiveLessonByAdmin :exec
UPDATE lessons SET status = 'archived', updated_by = ?, updated_at = NOW() WHERE id = ?;

-- name: DeleteLesson :exec
DELETE FROM lessons WHERE id = ?;

-- name: SetLessonsOwner :exec
UPDATE lessons SET updated_by = ? WHERE id IN (sqlc.slice('ids'));

-- name: SetLessonPosition :exec
UPDATE lessons SET position = ? WHERE id = ?;

-- name: LockChapter :one
SELECT id, course_id, title FROM course_chapters WHERE id = ? FOR UPDATE;

-- name: LockCourse :one
SELECT id FROM courses WHERE id = ? FOR UPDATE;

-- name: ChapterCourse :one
SELECT course_id FROM course_chapters WHERE id = ?;

-- name: ChapterWithCourse :one
SELECT ch.id, ch.title, ch.course_id, c.slug AS course_slug, c.title AS course_title, c.is_published
FROM course_chapters ch JOIN courses c ON c.id = ch.course_id WHERE ch.id = ?;

-- name: MaxChapterPosition :one
SELECT CAST(COALESCE(MAX(position), 0) AS SIGNED) AS max_position FROM course_chapters WHERE course_id = ? AND position < 10000;

-- name: InsertChapter :execlastid
INSERT INTO course_chapters (course_id, title, position, created_at, updated_at) VALUES (?, ?, ?, NOW(), NOW());

-- name: RenameChapter :exec
UPDATE course_chapters SET title = ?, updated_at = NOW() WHERE id = ?;

-- name: ChapterIDsOfCourse :many
SELECT id FROM course_chapters WHERE course_id = ? ORDER BY position, id FOR UPDATE;

-- name: LessonIDsOfChapter :many
SELECT id FROM lessons WHERE course_chapter_id = ? ORDER BY position, id FOR UPDATE;

-- name: ParkChapters :exec
UPDATE course_chapters SET position = position + 10000 WHERE id IN (sqlc.slice('ids'));

-- name: SetChapterPosition :exec
UPDATE course_chapters SET position = ? WHERE id = ?;

-- name: AdminCourses :many
SELECT id, slug, title, is_published FROM courses ORDER BY title, id;

-- name: AdminChapters :many
SELECT id, course_id, title, position FROM course_chapters ORDER BY course_id, position, id;

-- name: AdminCourseLessons :many
SELECT l.id, l.slug, l.title, l.status, l.position, l.course_chapter_id,
  d.id IS NOT NULL AS has_draft,
  -- Sections kept although they no longer validate (D105), in the working copy (D102).
  CAST((CASE WHEN d.id IS NOT NULL THEN COALESCE(JSON_LENGTH(JSON_EXTRACT(d.snapshot, '$.sections[*].issues')), 0) ELSE (SELECT COUNT(*) FROM lesson_sections s WHERE s.lesson_id = l.id AND s.issues IS NOT NULL) END) AS SIGNED) AS broken_count
FROM lessons l LEFT JOIN lesson_drafts d ON d.lesson_id = l.id
ORDER BY l.course_chapter_id, l.position, l.id;

-- name: ListAdminLessons :many
SELECT l.id, l.slug, l.title, l.status, l.position, l.published_at, l.updated_at,
  ch.id AS chapter_id, ch.title AS chapter_title, ch.position AS chapter_position, c.id AS course_id, c.title AS course_title,
  d.updated_at AS draft_updated_at, COALESCE(CAST(JSON_UNQUOTE(JSON_EXTRACT(d.snapshot, '$.title')) AS CHAR), '') AS draft_title,
  COALESCE(d.lock_version, 0) AS lock_version,
  COALESCE(du.name, '') AS draft_editor, COALESCE(lu.name, '') AS live_editor,
  COALESCE(CAST(JSON_EXTRACT(d.snapshot, '$.sections[*].type') AS CHAR), '') AS draft_types,
  COALESCE((SELECT CAST(JSON_ARRAYAGG(s.type) AS CHAR) FROM lesson_sections s WHERE s.lesson_id = l.id), '') AS live_types,
  CAST((CASE WHEN d.id IS NOT NULL THEN COALESCE(JSON_LENGTH(JSON_EXTRACT(d.snapshot, '$.sections[*].issues')), 0) ELSE (SELECT COUNT(*) FROM lesson_sections s WHERE s.lesson_id = l.id AND s.issues IS NOT NULL) END) AS SIGNED) AS broken_count
FROM lessons l
JOIN course_chapters ch ON ch.id = l.course_chapter_id
JOIN courses c ON c.id = ch.course_id
LEFT JOIN lesson_drafts d ON d.lesson_id = l.id
LEFT JOIN users du ON du.id = d.updated_by
LEFT JOIN users lu ON lu.id = l.updated_by
WHERE (sqlc.arg('q') = '' OR l.title LIKE sqlc.arg('pattern') OR l.slug LIKE sqlc.arg('pattern'))
  AND (sqlc.arg('course') = 0 OR ch.course_id = sqlc.arg('course'))
  AND (sqlc.arg('chapter') = 0 OR l.course_chapter_id = sqlc.arg('chapter'))
  AND (sqlc.arg('status') = '' OR l.status = sqlc.arg('status'))
  AND (sqlc.arg('has_draft') = -1 OR (d.id IS NOT NULL) = (sqlc.arg('has_draft') = 1))
  AND (sqlc.arg('broken') = 0 OR (CASE WHEN d.id IS NOT NULL THEN COALESCE(JSON_LENGTH(JSON_EXTRACT(d.snapshot, '$.sections[*].issues')), 0) ELSE (SELECT COUNT(*) FROM lesson_sections s WHERE s.lesson_id = l.id AND s.issues IS NOT NULL) END) > 0)
ORDER BY
  CASE WHEN sqlc.arg('sort') = 'title' THEN l.title END,
  CASE WHEN sqlc.arg('sort') = 'course' THEN c.title END,
  CASE WHEN sqlc.arg('sort') = 'course' THEN ch.position END,
  CASE WHEN sqlc.arg('sort') = 'course' THEN l.position END,
  CASE WHEN sqlc.arg('sort') = '-updated_at' THEN COALESCE(d.updated_at, l.updated_at) END DESC,
  l.id
LIMIT ? OFFSET ?;

-- name: CountAdminLessons :one
SELECT COUNT(*) FROM lessons l
JOIN course_chapters ch ON ch.id = l.course_chapter_id
LEFT JOIN lesson_drafts d ON d.lesson_id = l.id
WHERE (sqlc.arg('q') = '' OR l.title LIKE sqlc.arg('pattern') OR l.slug LIKE sqlc.arg('pattern'))
  AND (sqlc.arg('course') = 0 OR ch.course_id = sqlc.arg('course'))
  AND (sqlc.arg('chapter') = 0 OR l.course_chapter_id = sqlc.arg('chapter'))
  AND (sqlc.arg('status') = '' OR l.status = sqlc.arg('status'))
  AND (sqlc.arg('has_draft') = -1 OR (d.id IS NOT NULL) = (sqlc.arg('has_draft') = 1))
  AND (sqlc.arg('broken') = 0 OR (CASE WHEN d.id IS NOT NULL THEN COALESCE(JSON_LENGTH(JSON_EXTRACT(d.snapshot, '$.sections[*].issues')), 0) ELSE (SELECT COUNT(*) FROM lesson_sections s WHERE s.lesson_id = l.id AND s.issues IS NOT NULL) END) > 0);

-- The admin authoring of blog posts: the twins of the lesson queries above (ARCHITECTURE §6.7).

-- name: LockPost :one
SELECT id, slug, title, summary, cover, tags, estimated_minutes, status, published_at, created_by, updated_by
FROM posts WHERE id = ? FOR UPDATE;

-- name: PostByID :one
SELECT id, slug, title, summary, cover, tags, estimated_minutes, status, published_at, created_by, updated_by
FROM posts WHERE id = ?;

-- name: PostDraft :one
SELECT d.snapshot, d.lock_version, d.updated_at, COALESCE(u.name, '') AS editor
FROM post_drafts d LEFT JOIN users u ON u.id = d.updated_by WHERE d.post_id = ?;

-- name: PostDraftForUpdate :one
SELECT snapshot, lock_version FROM post_drafts WHERE post_id = ? FOR UPDATE;

-- name: InsertPostDraft :exec
INSERT INTO post_drafts (post_id, snapshot, lock_version, updated_by, created_at, updated_at) VALUES (?, ?, 1, ?, NOW(), NOW());

-- name: UpdatePostDraft :exec
UPDATE post_drafts SET snapshot = ?, lock_version = lock_version + 1, updated_by = ?, updated_at = NOW() WHERE post_id = ?;

-- name: DeletePostDraft :exec
DELETE FROM post_drafts WHERE post_id = ?;

-- name: LastPostRevision :one
SELECT CAST(COALESCE(MAX(version), 0) AS SIGNED) AS version FROM post_revisions WHERE post_id = ?;

-- name: InsertPostRevision :exec
INSERT INTO post_revisions (post_id, version, snapshot, note, created_by, created_at) VALUES (?, ?, ?, ?, ?, NOW());

-- name: PostRevisionSnapshot :one
SELECT snapshot FROM post_revisions WHERE post_id = ? AND version = ?;

-- name: PostRevisions :many
SELECT r.version, r.snapshot, r.note, r.created_at, COALESCE(u.name, '') AS author
FROM post_revisions r LEFT JOIN users u ON u.id = r.created_by
WHERE r.post_id = ? ORDER BY r.version;

-- name: ForeignPostSectionUUIDs :many
SELECT uuid FROM post_sections WHERE uuid IN (sqlc.slice('uuids')) AND post_id <> ?;

-- name: PostSlugTaken :one
SELECT EXISTS (SELECT 1 FROM posts WHERE slug = ? AND id <> ?) AS taken;

-- name: InsertAuthoredPost :execlastid
INSERT INTO posts (slug, title, summary, tags, estimated_minutes, status, created_by, updated_by, created_at, updated_at)
VALUES (?, ?, '', '[]', 1, 'draft', ?, ?, NOW(), NOW());

-- name: PublishPostRow :exec
UPDATE posts SET slug = ?, title = ?, summary = ?, cover = ?, tags = ?, estimated_minutes = ?, status = 'published',
  published_at = COALESCE(published_at, NOW()), updated_by = ?, updated_at = NOW()
WHERE id = ?;

-- name: SetPostStatus :exec
UPDATE posts SET status = ?, updated_by = ?, updated_at = NOW() WHERE id = ?;

-- name: DeletePost :exec
DELETE FROM posts WHERE id = ?;

-- name: ListAdminPosts :many
SELECT p.id, p.slug, p.title, p.status, p.tags, p.published_at, p.updated_at,
  d.updated_at AS draft_updated_at, COALESCE(CAST(JSON_UNQUOTE(JSON_EXTRACT(d.snapshot, '$.title')) AS CHAR), '') AS draft_title,
  COALESCE(CAST(JSON_EXTRACT(d.snapshot, '$.tags') AS CHAR), '') AS draft_tags,
  COALESCE(du.name, '') AS draft_editor, COALESCE(lu.name, '') AS live_editor,
  COALESCE(CAST(JSON_EXTRACT(d.snapshot, '$.sections[*].type') AS CHAR), '') AS draft_types,
  COALESCE((SELECT CAST(JSON_ARRAYAGG(s.type) AS CHAR) FROM post_sections s WHERE s.post_id = p.id), '') AS live_types,
  CAST((CASE WHEN d.id IS NOT NULL THEN COALESCE(JSON_LENGTH(JSON_EXTRACT(d.snapshot, '$.sections[*].issues')), 0) ELSE (SELECT COUNT(*) FROM post_sections s WHERE s.post_id = p.id AND s.issues IS NOT NULL) END) AS SIGNED) AS broken_count
FROM posts p
LEFT JOIN post_drafts d ON d.post_id = p.id
LEFT JOIN users du ON du.id = d.updated_by
LEFT JOIN users lu ON lu.id = p.updated_by
WHERE (sqlc.arg('q') = '' OR p.title LIKE sqlc.arg('pattern') OR p.slug LIKE sqlc.arg('pattern'))
  AND (sqlc.arg('status') = '' OR p.status = sqlc.arg('status'))
  AND (sqlc.arg('has_draft') = -1 OR (d.id IS NOT NULL) = (sqlc.arg('has_draft') = 1))
  AND (sqlc.arg('broken') = 0 OR (CASE WHEN d.id IS NOT NULL THEN COALESCE(JSON_LENGTH(JSON_EXTRACT(d.snapshot, '$.sections[*].issues')), 0) ELSE (SELECT COUNT(*) FROM post_sections s WHERE s.post_id = p.id AND s.issues IS NOT NULL) END) > 0)
ORDER BY COALESCE(d.updated_at, p.updated_at) DESC, p.id
LIMIT ? OFFSET ?;

-- name: CountAdminPosts :one
SELECT COUNT(*) FROM posts p
LEFT JOIN post_drafts d ON d.post_id = p.id
WHERE (sqlc.arg('q') = '' OR p.title LIKE sqlc.arg('pattern') OR p.slug LIKE sqlc.arg('pattern'))
  AND (sqlc.arg('status') = '' OR p.status = sqlc.arg('status'))
  AND (sqlc.arg('has_draft') = -1 OR (d.id IS NOT NULL) = (sqlc.arg('has_draft') = 1))
  AND (sqlc.arg('broken') = 0 OR (CASE WHEN d.id IS NOT NULL THEN COALESCE(JSON_LENGTH(JSON_EXTRACT(d.snapshot, '$.sections[*].issues')), 0) ELSE (SELECT COUNT(*) FROM post_sections s WHERE s.post_id = p.id AND s.issues IS NOT NULL) END) > 0);

-- Uploaded images (the media library): newest first.

-- name: InsertUploadedMedia :execlastid
INSERT INTO lesson_media (uuid, path, source, alt, width, height, size_bytes, content_sha256, uploaded_by, created_at, updated_at)
VALUES (?, ?, NULL, ?, ?, ?, ?, ?, ?, NOW(), NOW());

-- name: MediaByID :one
SELECT id, uuid, path, alt, width, height, size_bytes, created_at FROM lesson_media WHERE id = ?;

-- name: ListMedia :many
SELECT id, uuid, path, alt, width, height, size_bytes, created_at FROM lesson_media ORDER BY id DESC LIMIT ? OFFSET ?;

-- name: CountMedia :one
SELECT COUNT(*) FROM lesson_media;

-- The course map panel (ARCHITECTURE §6.8).

-- name: CourseHead :one
SELECT id, slug, title, summary FROM courses WHERE id = ?;

-- name: CourseGraphForUpdate :one
SELECT graph, lock_version FROM course_graphs WHERE course_id = ? FOR UPDATE;

-- name: InsertCourseGraphByAdmin :exec
INSERT INTO course_graphs (course_id, graph, lock_version, updated_by, created_at, updated_at) VALUES (?, ?, 1, ?, NOW(), NOW());

-- name: UpdateCourseGraphByAdmin :exec
UPDATE course_graphs SET graph = ?, lock_version = lock_version + 1, updated_by = ?, updated_at = NOW() WHERE course_id = ?;

-- name: CourseLessonsForMap :many
SELECT l.id, l.slug, l.title, l.status, l.summary, ch.id AS chapter_id,
  COALESCE(a.architecture, CAST('null' AS JSON)) AS architecture
FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
LEFT JOIN lesson_architectures a ON a.lesson_id = l.id
WHERE ch.course_id = ? ORDER BY ch.position, l.position, l.id;

-- name: CourseLiveSections :many
SELECT l.slug, s.uuid, s.type, s.heading, s.payload
FROM lesson_sections s JOIN lessons l ON l.id = s.lesson_id JOIN course_chapters ch ON ch.id = l.course_chapter_id
WHERE ch.course_id = ? AND l.status = 'published' ORDER BY ch.position, l.position, l.id, s.position;

-- name: CourseGraphHistory :many
SELECT e.id, e.action, e.created_at, COALESCE(u.name, '') AS actor, e.changes
FROM admin_audit_logs e LEFT JOIN users u ON u.id = e.actor_id
WHERE e.subject_type = 'course' AND e.subject_id = ? AND e.action IN ('course_graph.saved', 'course_graph.restored')
ORDER BY e.id DESC LIMIT 20;

-- name: CourseGraphEntry :one
SELECT action, subject_type, subject_id, changes FROM admin_audit_logs WHERE id = ?;

-- name: AdminCourse :one
SELECT c.id, c.slug, c.title, c.summary, c.description, c.difficulty, c.objectives, c.is_published, c.published_at,
  c.updated_by, d.slug AS domain_slug
FROM courses c JOIN domains d ON d.id = c.domain_id WHERE c.id = ?;

-- name: LockCourseRow :one
SELECT id, domain_id, is_published, published_at, updated_by FROM courses WHERE id = ? FOR UPDATE;

-- name: InsertAdminCourse :execlastid
INSERT INTO courses (domain_id, slug, title, summary, description, difficulty, objectives, is_published, published_at, updated_by, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, 0, NULL, ?, NOW(), NOW());

-- name: UpdateAdminCourse :exec
UPDATE courses SET domain_id = ?, title = ?, summary = ?, description = ?, difficulty = ?, objectives = ?, updated_by = ?, updated_at = NOW()
WHERE id = ?;

-- name: SetCoursePublished :exec
UPDATE courses SET is_published = ?, published_at = ?, updated_by = ?, updated_at = NOW() WHERE id = ?;

-- name: CoursePublishedLessons :one
SELECT COUNT(*) FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
WHERE ch.course_id = ? AND l.status = 'published';

-- name: SkillOptions :many
SELECT s.slug, s.name, d.slug AS domain_slug FROM skills s JOIN domains d ON d.id = s.domain_id ORDER BY d.position, d.slug, s.name;

-- name: DomainOptions :many
SELECT slug, name FROM domains ORDER BY position, name;

-- name: AllCoursePrerequisites :many
SELECT course_id, prerequisite_course_id FROM course_prerequisites;

-- name: CourseLessonsToPublish :many
-- Every lesson of a course in reading order, with whether it has a working copy (F30).
SELECT l.id, l.slug, l.title, l.status, ch.title AS chapter_title, d.id IS NOT NULL AS has_draft, l.announced_at IS NOT NULL AS announced
FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
LEFT JOIN lesson_drafts d ON d.lesson_id = l.id
WHERE ch.course_id = ? ORDER BY ch.position, l.position, l.id;

-- name: CoursesOfLessons :many
SELECT DISTINCT ch.course_id FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
WHERE l.id IN (sqlc.slice('ids')) ORDER BY ch.course_id;

-- name: UnannouncedLessons :many
-- The lessons of a course that learners can see and were not told about (ARCHITECTURE §6.5).
SELECT l.id FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id JOIN courses c ON c.id = ch.course_id
WHERE c.id = ? AND c.is_published = 1 AND l.status = 'published' AND l.announced_at IS NULL ORDER BY l.id;

-- name: MarkLessonsAnnounced :exec
UPDATE lessons SET announced_at = NOW() WHERE id IN (sqlc.slice('ids'));
