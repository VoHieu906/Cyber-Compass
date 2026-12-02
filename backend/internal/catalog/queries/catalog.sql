-- The course catalog (courses, domains and lessons belong to the content module; enrollments and
-- course_favorites belong to catalog). A lesson learners may see is a published lesson of a
-- published course (Lesson::scopeVisibleToLearners); a course is only ever shown while published.

-- name: ListDomains :many
SELECT d.slug, d.name, d.description,
  (SELECT COUNT(*) FROM courses c WHERE c.domain_id = d.id AND c.is_published = 1) AS course_count
FROM domains d ORDER BY d.position;

-- name: DomainExists :one
SELECT COUNT(*) FROM domains WHERE slug = ?;

-- name: CountCourses :one
SELECT COUNT(*)
FROM courses c JOIN domains d ON d.id = c.domain_id
WHERE c.is_published = 1
  AND (sqlc.narg('pattern') IS NULL OR c.title LIKE sqlc.narg('pattern') OR c.summary LIKE sqlc.narg('pattern'))
  AND (sqlc.narg('domain') IS NULL OR d.slug = sqlc.narg('domain'))
  AND (sqlc.narg('difficulty') IS NULL OR c.difficulty = sqlc.narg('difficulty'))
  AND (sqlc.arg('only_favorited') = 0 OR EXISTS (
        SELECT 1 FROM course_favorites f WHERE f.course_id = c.id AND f.user_id = sqlc.arg('viewer_id')));

-- name: ListCourses :many
SELECT c.id, c.slug, c.title, c.summary, d.slug AS domain_slug, d.name AS domain_name, c.difficulty,
  CAST(COALESCE(st.lessons, 0) AS SIGNED) AS lesson_count,
  CAST(COALESCE(st.minutes, 0) AS SIGNED) AS estimated_minutes,
  c.thumbnail_path, c.published_at,
  EXISTS (SELECT 1 FROM course_favorites f WHERE f.course_id = c.id AND f.user_id = sqlc.arg('viewer_id')) AS is_favorited
FROM courses c
JOIN domains d ON d.id = c.domain_id
LEFT JOIN (SELECT ch.course_id, COUNT(*) AS lessons, SUM(l.estimated_minutes) AS minutes
           FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
           WHERE l.status = 'published' GROUP BY ch.course_id) st ON st.course_id = c.id
WHERE c.is_published = 1
  AND (sqlc.narg('pattern') IS NULL OR c.title LIKE sqlc.narg('pattern') OR c.summary LIKE sqlc.narg('pattern'))
  AND (sqlc.narg('domain') IS NULL OR d.slug = sqlc.narg('domain'))
  AND (sqlc.narg('difficulty') IS NULL OR c.difficulty = sqlc.narg('difficulty'))
  AND (sqlc.arg('only_favorited') = 0 OR EXISTS (
        SELECT 1 FROM course_favorites f2 WHERE f2.course_id = c.id AND f2.user_id = sqlc.arg('viewer_id')))
ORDER BY
  CASE WHEN sqlc.arg('sort') = 'newest' THEN c.published_at END DESC,
  CASE WHEN sqlc.arg('sort') = 'newest' THEN c.id END ASC,
  CASE WHEN sqlc.arg('sort') = 'title' THEN c.title END ASC,
  CASE WHEN sqlc.arg('sort') = '-title' THEN c.title END DESC,
  CASE WHEN sqlc.arg('sort') = 'difficulty' THEN c.difficulty END ASC,
  CASE WHEN sqlc.arg('sort') = '-difficulty' THEN c.difficulty END DESC,
  CASE WHEN sqlc.arg('sort') = 'duration' THEN COALESCE(st.minutes, 0) END ASC,
  CASE WHEN sqlc.arg('sort') = '-duration' THEN COALESCE(st.minutes, 0) END DESC,
  c.title, c.id
LIMIT ? OFFSET ?;

-- name: PublishedCourseBySlug :one
SELECT c.id, c.slug, c.title, c.summary, c.description, c.objectives, c.domain_id,
  d.slug AS domain_slug, d.name AS domain_name, c.difficulty,
  CAST(COALESCE(st.lessons, 0) AS SIGNED) AS lesson_count,
  CAST(COALESCE(st.minutes, 0) AS SIGNED) AS estimated_minutes,
  c.thumbnail_path, c.published_at
FROM courses c
JOIN domains d ON d.id = c.domain_id
LEFT JOIN (SELECT ch.course_id, COUNT(*) AS lessons, SUM(l.estimated_minutes) AS minutes
           FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
           WHERE l.status = 'published' GROUP BY ch.course_id) st ON st.course_id = c.id
WHERE c.slug = ? AND c.is_published = 1;

-- name: CourseSkills :many
SELECT s.slug, s.name FROM course_skills cs JOIN skills s ON s.id = cs.skill_id
WHERE cs.course_id = ? ORDER BY cs.skill_id;

-- name: CoursePrerequisites :many
SELECT c.slug, c.title FROM course_prerequisites p JOIN courses c ON c.id = p.prerequisite_course_id
WHERE p.course_id = ? ORDER BY c.id;

-- name: CourseLessons :many
-- Published lessons in reading order (chapter position, then lesson position).
SELECT ch.id AS chapter_id, ch.title AS chapter_title, ch.position AS chapter_position,
  l.id AS lesson_id, l.slug, l.title, l.summary, l.estimated_minutes
FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
WHERE ch.course_id = ? AND l.status = 'published'
ORDER BY ch.position, ch.id, l.position, l.id;

-- name: RelatedCandidates :many
-- Every other published course with how it relates to the one being read; the service picks.
SELECT c.id, c.slug, c.title, c.summary, d.slug AS domain_slug, d.name AS domain_name, c.difficulty,
  CAST(COALESCE(st.lessons, 0) AS SIGNED) AS lesson_count,
  CAST(COALESCE(st.minutes, 0) AS SIGNED) AS estimated_minutes,
  c.thumbnail_path, c.published_at,
  EXISTS (SELECT 1 FROM course_prerequisites p WHERE p.course_id = sqlc.arg('course_id') AND p.prerequisite_course_id = c.id) AS is_prerequisite,
  EXISTS (SELECT 1 FROM course_prerequisites p2 WHERE p2.course_id = c.id AND p2.prerequisite_course_id = sqlc.arg('course_id')) AS is_dependent,
  (c.domain_id = sqlc.arg('domain_id')) AS same_domain,
  (c.difficulty = sqlc.arg('difficulty')) AS same_difficulty
FROM courses c
JOIN domains d ON d.id = c.domain_id
LEFT JOIN (SELECT ch.course_id, COUNT(*) AS lessons, SUM(l.estimated_minutes) AS minutes
           FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
           WHERE l.status = 'published' GROUP BY ch.course_id) st ON st.course_id = c.id
WHERE c.is_published = 1 AND c.id <> sqlc.arg('course_id')
ORDER BY c.id;

-- name: SuggestedCourses :many
-- Published courses in the given domains, for a career's page (careers calls through catalog).
SELECT c.id, c.slug, c.title, c.summary, c.domain_id, d.slug AS domain_slug, d.name AS domain_name, c.difficulty,
  CAST(COALESCE(st.lessons, 0) AS SIGNED) AS lesson_count,
  CAST(COALESCE(st.minutes, 0) AS SIGNED) AS estimated_minutes,
  c.thumbnail_path, c.published_at
FROM courses c
JOIN domains d ON d.id = c.domain_id
LEFT JOIN (SELECT ch.course_id, COUNT(*) AS lessons, SUM(l.estimated_minutes) AS minutes
           FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
           WHERE l.status = 'published' GROUP BY ch.course_id) st ON st.course_id = c.id
WHERE c.is_published = 1 AND c.domain_id IN (sqlc.slice('domain_ids'))
ORDER BY c.id;

-- name: LessonStatuses :many
SELECT lp.lesson_id, lp.status FROM lesson_progress lp
JOIN lessons l ON l.id = lp.lesson_id JOIN course_chapters ch ON ch.id = l.course_chapter_id
WHERE lp.user_id = ? AND ch.course_id = ?;

-- name: EnrollmentOf :one
SELECT enrolled_at, completed_at FROM enrollments WHERE user_id = ? AND course_id = ?;

-- name: InsertEnrollment :execrows
INSERT IGNORE INTO enrollments (user_id, course_id, enrolled_at, created_at, updated_at)
VALUES (?, ?, NOW(), NOW(), NOW());

-- name: IsFavorite :one
SELECT COUNT(*) FROM course_favorites WHERE user_id = ? AND course_id = ?;

-- name: InsertFavorite :exec
INSERT IGNORE INTO course_favorites (user_id, course_id, created_at) VALUES (?, ?, NOW());

-- name: DeleteFavorite :exec
DELETE FROM course_favorites WHERE user_id = ? AND course_id = ?;

-- name: CompleteEnrollmentIfFinished :exec
-- Stamped once, the first time every published lesson of the course is completed (§6.4).
UPDATE enrollments e SET e.completed_at = NOW(), e.updated_at = NOW()
WHERE e.user_id = sqlc.arg('user_id') AND e.course_id = sqlc.arg('course_id') AND e.completed_at IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
    LEFT JOIN lesson_progress lp ON lp.lesson_id = l.id AND lp.user_id = sqlc.arg('user_id') AND lp.status = 'completed'
    WHERE ch.course_id = sqlc.arg('course_id') AND l.status = 'published' AND lp.id IS NULL);

-- name: EnrollmentsOfLearner :many
-- Newest enrolment first; a course that is no longer published is not listed.
SELECT c.id, c.slug, c.title, d.slug AS domain_slug, d.name AS domain_name, e.enrolled_at, e.completed_at
FROM enrollments e JOIN courses c ON c.id = e.course_id JOIN domains d ON d.id = c.domain_id
WHERE e.user_id = ? AND c.is_published = 1 ORDER BY e.enrolled_at DESC, e.id DESC;

-- name: CountCompletedLessons :one
-- Lessons the learner completed that a learner can still see (published, in a published course),
-- whether or not they are enrolled in the course.
SELECT COUNT(*) FROM lesson_progress lp
JOIN lessons l ON l.id = lp.lesson_id JOIN course_chapters ch ON ch.id = l.course_chapter_id JOIN courses c ON c.id = ch.course_id
WHERE lp.user_id = ? AND lp.status = 'completed' AND l.status = 'published' AND c.is_published = 1;
