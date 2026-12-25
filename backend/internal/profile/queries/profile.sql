-- The signed-in user's profile and learning goal, owned by the profile module
-- (user_profiles, learning_goals, learning_goal_domains).

-- name: InsertProfile :exec
INSERT INTO user_profiles (user_id, locale, created_at, updated_at) VALUES (?, ?, NOW(), NOW());

-- name: EnsureProfile :exec
INSERT IGNORE INTO user_profiles (user_id, created_at, updated_at) VALUES (?, NOW(), NOW());

-- name: ProfileByUser :one
SELECT avatar_path, phone, date_of_birth, education_level, locale, theme, timezone, compass_enabled, sync_outline_folding, COALESCE(shortcuts, JSON_OBJECT()) AS shortcuts
FROM user_profiles WHERE user_id = ?;

-- name: UpdateProfile :exec
UPDATE user_profiles SET phone = ?, date_of_birth = ?, education_level = ?, updated_at = NOW() WHERE user_id = ?;

-- name: UpdatePreferences :exec
UPDATE user_profiles SET
  locale = COALESCE(sqlc.narg('locale'), locale),
  theme = COALESCE(sqlc.narg('theme'), theme),
  timezone = COALESCE(sqlc.narg('timezone'), timezone),
  compass_enabled = COALESCE(sqlc.narg('compass_enabled'), compass_enabled),
  sync_outline_folding = COALESCE(sqlc.narg('sync_outline_folding'), sync_outline_folding),
  shortcuts = IF(sqlc.arg('set_shortcuts'), sqlc.narg('shortcuts'), shortcuts),
  updated_at = NOW()
WHERE user_id = sqlc.arg('user_id');

-- name: EnsureGoal :exec
INSERT IGNORE INTO learning_goals (user_id, created_at, updated_at) VALUES (?, NOW(), NOW());

-- name: GoalByUser :one
-- The goal names its career by slug and title (careers belong to the content module).
SELECT g.id, c.slug AS career_slug, c.title AS career_title, g.self_level, g.weekly_minutes
FROM learning_goals g LEFT JOIN careers c ON c.id = g.career_id
WHERE g.user_id = ?;

-- name: GoalDomains :many
-- Areas of interest in curriculum order (domains belong to the content module).
SELECT d.slug FROM learning_goal_domains gd JOIN domains d ON d.id = gd.domain_id
WHERE gd.learning_goal_id = ? ORDER BY d.position;

-- name: PublishedCareerID :one
SELECT id FROM careers WHERE slug = ? AND is_published = 1;

-- name: DomainIDsBySlugs :many
SELECT id, slug FROM domains WHERE slug IN (sqlc.slice('slugs'));

-- name: UpdateGoal :exec
UPDATE learning_goals SET
  career_id = IF(sqlc.arg('set_career'), sqlc.narg('career_id'), career_id),
  self_level = IF(sqlc.arg('set_level'), sqlc.narg('self_level'), self_level),
  weekly_minutes = IF(sqlc.arg('set_minutes'), sqlc.narg('weekly_minutes'), weekly_minutes),
  updated_at = NOW()
WHERE user_id = sqlc.arg('user_id');

-- name: GoalID :one
SELECT id FROM learning_goals WHERE user_id = ?;

-- name: ClearGoalDomains :exec
DELETE FROM learning_goal_domains WHERE learning_goal_id = ?;

-- name: AddGoalDomain :exec
INSERT INTO learning_goal_domains (learning_goal_id, domain_id) VALUES (?, ?);

-- name: LocaleByUser :one
SELECT locale FROM user_profiles WHERE user_id = ?;

-- name: AvatarPath :one
SELECT avatar_path FROM user_profiles WHERE user_id = ?;

-- name: SetAvatarPath :exec
UPDATE user_profiles SET avatar_path = ?, updated_at = NOW() WHERE user_id = ?;
