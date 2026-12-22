-- What readers of the content platform get (catalog's course map, blog's post sections).

-- name: PublishedLessonsOfCourse :many
SELECT l.slug, l.title FROM lessons l JOIN course_chapters ch ON ch.id = l.course_chapter_id
WHERE ch.course_id = ? AND l.status = 'published'
ORDER BY ch.position, ch.id, l.position, l.id;

-- name: PostSectionsForReader :many
SELECT uuid, type, heading, heading_level, payload, COALESCE(sources, CAST('null' AS JSON)) AS sources, COALESCE(issues, CAST('null' AS JSON)) AS issues FROM post_sections WHERE post_id = ? ORDER BY position, id;

-- name: LessonSectionsForReader :many
SELECT uuid, type, heading, heading_level, payload, COALESCE(sources, CAST('null' AS JSON)) AS sources, COALESCE(issues, CAST('null' AS JSON)) AS issues FROM lesson_sections WHERE lesson_id = ? ORDER BY position, id;

-- name: MediaForReader :many
SELECT uuid, path, alt, width, height FROM lesson_media WHERE uuid IN (sqlc.slice('uuids'));
