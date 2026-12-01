-- Global search over courses, lessons, careers and posts (all belong to the content module; search
-- only reads them). Titles that start with the term come first. "Visible" is the same rule the
-- readers use: published courses and careers, published lessons of published courses, published
-- posts with a date.

-- name: SearchCourses :many
SELECT c.slug, c.title, c.summary, d.name AS domain
FROM courses c JOIN domains d ON d.id = c.domain_id
WHERE c.is_published = 1 AND (c.title LIKE sqlc.arg('pattern') OR c.summary LIKE sqlc.arg('pattern'))
ORDER BY CASE WHEN c.title LIKE sqlc.arg('prefix') THEN 0 ELSE 1 END, c.title
LIMIT 5;

-- name: SearchLessons :many
SELECT l.slug, l.title, l.summary, co.title AS course
FROM lessons l
JOIN course_chapters ch ON ch.id = l.course_chapter_id
JOIN courses co ON co.id = ch.course_id
WHERE l.status = 'published' AND co.is_published = 1
  AND (l.title LIKE sqlc.arg('pattern') OR l.summary LIKE sqlc.arg('pattern'))
ORDER BY CASE WHEN l.title LIKE sqlc.arg('prefix') THEN 0 ELSE 1 END, l.title
LIMIT 5;

-- name: SearchCareers :many
SELECT c.slug, c.title, c.summary FROM careers c
WHERE c.is_published = 1 AND (c.title LIKE sqlc.arg('pattern') OR c.summary LIKE sqlc.arg('pattern'))
ORDER BY CASE WHEN c.title LIKE sqlc.arg('prefix') THEN 0 ELSE 1 END, c.title
LIMIT 5;

-- name: SearchPosts :many
SELECT p.slug, p.title, p.summary FROM posts p
WHERE p.status = 'published' AND p.published_at IS NOT NULL
  AND (p.title LIKE sqlc.arg('pattern') OR p.summary LIKE sqlc.arg('pattern'))
ORDER BY CASE WHEN p.title LIKE sqlc.arg('prefix') THEN 0 ELSE 1 END, p.title
LIMIT 5;
