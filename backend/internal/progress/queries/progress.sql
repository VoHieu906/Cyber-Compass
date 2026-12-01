-- Learning activity (D33): append-only, written only from the domain events (ARCHITECTURE §6.4).

-- name: InsertActivity :exec
INSERT INTO learning_activities (user_id, type, subject_type, subject_id, duration_seconds, occurred_at)
VALUES (?, ?, ?, ?, ?, ?);
