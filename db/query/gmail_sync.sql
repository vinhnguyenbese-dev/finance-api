-- name: GetGmailSync :one
-- Mốc đã lưu. Chưa đồng bộ lần nào thì trả về sql.ErrNoRows.
SELECT email_address, history_id
FROM gmail_sync
WHERE id = 1;

-- name: UpsertGmailSync :exec
-- Lưu mốc sau một lần đồng bộ thành công. Cùng hộp thư thì mốc không bao giờ lùi (GREATEST),
-- vì poll và push có thể ghi lệch thứ tự; đổi hộp thư thì ghi đè.
-- history_id gán trước email_address: vế phải còn đọc email_address cũ.
INSERT INTO gmail_sync (id, email_address, history_id)
VALUES (1, sqlc.arg(email_address), sqlc.arg(history_id))
ON DUPLICATE KEY UPDATE
    history_id    = IF(email_address = VALUES(email_address), GREATEST(history_id, VALUES(history_id)), VALUES(history_id)),
    email_address = VALUES(email_address);
