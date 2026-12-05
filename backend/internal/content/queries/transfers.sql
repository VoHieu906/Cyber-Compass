-- Content transfers (ARCHITECTURE §6.10): uploads of packages and exports of bundles.

-- name: InsertTransfer :execlastid
INSERT INTO content_transfers (user_id, direction, status, file_name, size_bytes, path, subject, expires_at, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW());

-- name: SetTransferPath :exec
UPDATE content_transfers SET path = ?, updated_at = NOW() WHERE id = ?;

-- name: SetTransferUpload :exec
UPDATE content_transfers SET upload_id = ?, parts = ?, updated_at = NOW() WHERE id = ?;

-- name: TransferByID :one
SELECT id, user_id, direction, status, file_name, size_bytes, path, upload_id, parts, COALESCE(subject, CAST('null' AS JSON)) AS subject,
       COALESCE(report, CAST('null' AS JSON)) AS report, error, expires_at
FROM content_transfers WHERE id = ?;

-- name: LockTransfer :one
SELECT id, user_id, direction, status, file_name, size_bytes, path, upload_id, parts, COALESCE(subject, CAST('null' AS JSON)) AS subject,
       COALESCE(report, CAST('null' AS JSON)) AS report, error, expires_at
FROM content_transfers WHERE id = ? FOR UPDATE;

-- name: SetTransferStatus :exec
UPDATE content_transfers SET status = ?, error = ?, updated_at = NOW() WHERE id = ?;

-- name: FinishTransfer :exec
-- The result of a step: status, the report shown to the admin, the lock versions the preview saw (subject) and the error.
UPDATE content_transfers SET status = ?, report = ?, subject = ?, error = ?, updated_at = NOW() WHERE id = ?;

-- name: FinishExport :exec
UPDATE content_transfers SET status = ?, size_bytes = ?, report = ?, error = ?, updated_at = NOW() WHERE id = ?;

-- name: BeginUploadComplete :exec
UPDATE content_transfers SET status = ?, upload_id = NULL, error = NULL, updated_at = NOW() WHERE id = ?;

-- name: DeleteTransfer :exec
DELETE FROM content_transfers WHERE id = ?;

-- name: ExpiredTransfers :many
SELECT id, path, upload_id FROM content_transfers WHERE expires_at < NOW() ORDER BY id LIMIT 100;

-- name: FinishApplied :execrows
-- The end of an apply, written in the transaction of the import itself (only while it is applying).
UPDATE content_transfers SET status = 'applied', report = ?, error = NULL, updated_at = NOW() WHERE id = ? AND status = 'applying';

-- name: FailRunningTransfer :execrows
-- A step that will not finish (its job failed for good, or its worker died): only a running transfer is touched.
UPDATE content_transfers SET status = 'failed', error = ?, updated_at = NOW() WHERE id = ? AND status IN ('validating', 'applying', 'exporting');

-- name: SetTransferSubject :exec
UPDATE content_transfers SET subject = ?, updated_at = NOW() WHERE id = ?;
