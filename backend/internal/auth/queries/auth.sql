-- Accounts and sessions, owned by the auth module (users, sessions, password_reset_tokens).

-- name: CreateUser :execresult
INSERT INTO users (name, email, password, role, created_at, updated_at) VALUES (?, ?, ?, 'learner', NOW(), NOW());

-- name: UserByEmail :one
SELECT id, name, email, password, role, suspended_at FROM users WHERE email = ?;

-- name: UserByID :one
SELECT id, name, email, role, email_verified_at, created_at, suspended_at FROM users WHERE id = ?;

-- name: UserByIDForUpdate :one
-- The account an admin changes, locked so two admins acting at once are served one after the other.
SELECT id, name, email, role, email_verified_at, created_at, suspended_at FROM users WHERE id = ? FOR UPDATE;

-- name: UserPasswordHash :one
SELECT password FROM users WHERE id = ?;

-- name: SetPassword :exec
UPDATE users SET password = ?, updated_at = NOW() WHERE id = ?;

-- name: Rename :exec
UPDATE users SET name = ?, updated_at = NOW() WHERE id = ?;

-- name: TouchLogin :exec
UPDATE users SET last_login_at = NOW() WHERE id = ?;

-- name: SuspendUser :execrows
UPDATE users SET suspended_at = NOW(), suspension_reason = ?, updated_at = NOW() WHERE id = ? AND suspended_at IS NULL;

-- name: ReactivateUser :execrows
UPDATE users SET suspended_at = NULL, suspension_reason = NULL, updated_at = NOW() WHERE id = ? AND suspended_at IS NOT NULL;

-- name: PromoteUser :exec
UPDATE users SET role = 'admin', suspended_at = NULL, suspension_reason = NULL, updated_at = NOW() WHERE id = ?;

-- name: InsertSession :exec
INSERT INTO sessions (id, user_id, remember, ip_address, user_agent, created_at, last_seen_at, expires_at)
VALUES (?, ?, ?, ?, ?, NOW(), NOW(), DATE_ADD(NOW(), INTERVAL ? SECOND));

-- name: SessionByID :one
SELECT s.id, s.user_id, s.remember, u.role, u.suspended_at
FROM sessions s JOIN users u ON u.id = s.user_id
WHERE s.id = ? AND s.expires_at > NOW();

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = NOW(), expires_at = DATE_ADD(NOW(), INTERVAL ? SECOND)
WHERE id = ? AND last_seen_at < DATE_SUB(NOW(), INTERVAL 1 MINUTE);

-- name: DeleteSession :exec
DELETE FROM sessions WHERE id = ?;

-- name: DeleteUserSessions :execrows
DELETE FROM sessions WHERE user_id = ?;

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions WHERE expires_at <= NOW();

-- name: ListE2EUsers :many
SELECT id FROM users WHERE email LIKE ?;

-- name: DeleteUser :exec
DELETE FROM users WHERE id = ?;

-- name: UpsertSeedUser :exec
-- Demonstration accounts (db:seed): created, or brought back to their role with a known password.
INSERT INTO users (name, email, password, role, email_verified_at, created_at, updated_at)
VALUES (?, ?, ?, ?, NOW(), NOW(), NOW())
ON DUPLICATE KEY UPDATE name = VALUES(name), password = VALUES(password), role = VALUES(role),
  suspended_at = NULL, suspension_reason = NULL,
  email_verified_at = COALESCE(email_verified_at, VALUES(email_verified_at)), updated_at = NOW();

-- name: UpsertResetToken :exec
-- One live reset link per account; a new one replaces the old. The token column holds the SHA-256.
INSERT INTO password_reset_tokens (email, token, created_at, expires_at)
VALUES (?, ?, NOW(), DATE_ADD(NOW(), INTERVAL ? SECOND))
ON DUPLICATE KEY UPDATE token = VALUES(token), created_at = VALUES(created_at), expires_at = VALUES(expires_at);

-- name: ResetTokenByEmail :one
SELECT token, expires_at > NOW() AS live FROM password_reset_tokens WHERE email = ?;

-- name: ResetIssuedRecently :one
SELECT COUNT(*) FROM password_reset_tokens WHERE email = ? AND created_at > DATE_SUB(NOW(), INTERVAL 60 SECOND);

-- name: DeleteResetToken :exec
DELETE FROM password_reset_tokens WHERE email = ?;

-- name: ConsumeResetToken :execrows
DELETE FROM password_reset_tokens WHERE email = ? AND token = ?;

-- name: DeleteExpiredResets :execrows
DELETE FROM password_reset_tokens WHERE expires_at <= NOW();

-- name: ActiveAdminsForUpdate :many
-- Locks the admins who can still sign in, so two admins demoting each other at once cannot both succeed.
SELECT id FROM users WHERE role = 'admin' AND suspended_at IS NULL FOR UPDATE;

-- name: SetRole :exec
UPDATE users SET role = ?, updated_at = NOW() WHERE id = ?;

-- name: SuspensionReason :one
SELECT suspension_reason FROM users WHERE id = ?;
