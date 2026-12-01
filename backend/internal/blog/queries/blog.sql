-- The public blog (posts, post_sections and lesson_media belong to the content module; blog reads
-- them, and users for the author's name). A reader sees a post only when it is published and has a
-- publication date (Post::scopeVisibleToReaders).

-- name: CountPosts :one
SELECT COUNT(*) FROM posts p
WHERE p.status = 'published' AND p.published_at IS NOT NULL
  AND (sqlc.narg('tag') IS NULL OR JSON_CONTAINS(p.tags, JSON_QUOTE(sqlc.narg('tag'))));

-- name: ListPosts :many
SELECT p.id, p.slug, p.title, p.summary, p.tags, p.estimated_minutes, p.published_at, p.updated_at, p.cover,
  u.name AS author,
  m.uuid AS cover_uuid, m.path AS cover_path, m.alt AS cover_alt, m.width AS cover_width, m.height AS cover_height
FROM posts p
LEFT JOIN users u ON u.id = p.created_by
LEFT JOIN lesson_media m ON m.uuid = p.cover
WHERE p.status = 'published' AND p.published_at IS NOT NULL
  AND (sqlc.narg('tag') IS NULL OR JSON_CONTAINS(p.tags, JSON_QUOTE(sqlc.narg('tag'))))
ORDER BY p.published_at DESC, p.id DESC
LIMIT ? OFFSET ?;

-- name: PostBySlug :one
SELECT p.id, p.slug, p.title, p.summary, p.tags, p.estimated_minutes, p.published_at, p.updated_at, p.cover,
  u.name AS author,
  m.uuid AS cover_uuid, m.path AS cover_path, m.alt AS cover_alt, m.width AS cover_width, m.height AS cover_height
FROM posts p
LEFT JOIN users u ON u.id = p.created_by
LEFT JOIN lesson_media m ON m.uuid = p.cover
WHERE p.slug = ? AND p.status = 'published' AND p.published_at IS NOT NULL;

-- name: AllVisibleTags :many
-- shortcut: tags are read from every visible post (one small column); add a tags table past a few
-- hundred posts.
SELECT tags FROM posts WHERE status = 'published' AND published_at IS NOT NULL;
