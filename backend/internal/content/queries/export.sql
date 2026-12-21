-- Reads for content:export and content:check-graphs.

-- name: CourseForExport :one
SELECT c.id, c.slug, d.slug AS domain, c.title, c.summary, c.description, c.difficulty, c.published_at, c.objectives
FROM courses c JOIN domains d ON d.id = c.domain_id WHERE c.slug = ?;

-- name: CourseSkillSlugs :many
SELECT s.slug FROM course_skills cs JOIN skills s ON s.id = cs.skill_id WHERE cs.course_id = ? ORDER BY s.slug;

-- name: CoursePrerequisiteSlugs :many
SELECT c.slug FROM course_prerequisites p JOIN courses c ON c.id = p.prerequisite_course_id WHERE p.course_id = ? ORDER BY c.slug;

-- name: ChaptersForExport :many
SELECT id, title FROM course_chapters WHERE course_id = ? ORDER BY position;

-- name: PublishedLessonsOfChapter :many
SELECT l.id, l.slug, l.title, l.summary, l.objectives, l.key_takeaways, l.resources, l.estimated_minutes,
  EXISTS (SELECT 1 FROM lesson_drafts d WHERE d.lesson_id = l.id) AS has_draft
FROM lessons l WHERE l.course_chapter_id = ? AND l.status = 'published' ORDER BY l.position;

-- name: LessonSectionsForExport :many
SELECT uuid, type, heading, heading_level, payload, COALESCE(sources, CAST('null' AS JSON)) AS sources, issues IS NOT NULL AS broken FROM lesson_sections WHERE lesson_id = ? ORDER BY position;

-- name: ArchitectureOfLesson :one
SELECT architecture FROM lesson_architectures WHERE lesson_id = ?;

-- name: PostForExport :one
SELECT p.id, p.slug, p.title, p.summary, p.tags, p.published_at, p.cover,
  EXISTS (SELECT 1 FROM post_drafts d WHERE d.post_id = p.id) AS has_draft
FROM posts p WHERE p.slug = ?;

-- name: PostSectionsForExport :many
SELECT uuid, type, heading, heading_level, payload, COALESCE(sources, CAST('null' AS JSON)) AS sources, issues IS NOT NULL AS broken FROM post_sections WHERE post_id = ? ORDER BY position;

-- name: LessonSectionUUIDsOf :many
SELECT uuid FROM lesson_sections WHERE lesson_id = ?;
