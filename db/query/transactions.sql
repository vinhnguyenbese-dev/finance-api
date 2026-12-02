-- name: CreateTransaction :execresult
-- Thêm một giao dịch. MySQL không có RETURNING: lấy id mới qua result.LastInsertId().
-- id, user_corrected, created_at để DB tự điền.
INSERT INTO transactions (
    occurred_at, amount, description, counterparty, category_id, source, external_ref, note, bank_ref
) VALUES (
    ?, ?, ?, ?, ?, ?, ?, ?, ?
);

-- name: GetTransaction :one
-- Một giao dịch theo id. Không có dòng nào thì trả về sql.ErrNoRows.
-- Thứ tự cột khớp struct Transaction mà sqlc sinh ra, không phải thứ tự trong MySQL: sqlc bỏ qua
-- AFTER và đưa cột bị ALTER xuống cuối (note ở 000004; source MODIFY và bank_ref ở 000006).
SELECT id, occurred_at, amount, description, counterparty, category_id,
       external_ref, user_corrected, created_at, note, source, bank_ref
FROM transactions
WHERE id = ?;

-- name: ListTransactionsByDateRange :many
-- Giao dịch trong nửa khoảng [from_date, to_date): lấy trọn một tháng bằng
-- from = ngày 1 tháng này, to = ngày 1 tháng sau. Dùng index idx_transactions_occurred_at.
-- Thứ tự cột khớp struct Transaction mà sqlc sinh ra, không phải thứ tự trong MySQL: sqlc bỏ qua
-- AFTER và đưa cột bị ALTER xuống cuối (note ở 000004; source MODIFY và bank_ref ở 000006).
SELECT id, occurred_at, amount, description, counterparty, category_id,
       external_ref, user_corrected, created_at, note, source, bank_ref
FROM transactions
WHERE occurred_at >= sqlc.arg(from_date)
  AND occurred_at <  sqlc.arg(to_date)
ORDER BY occurred_at, id;

-- name: UpdateTransactionCategory :exec
-- Người dùng tự đổi danh mục (kèm lý do khi chọn Khác): ghi nhận luôn user_corrected = TRUE trong cùng một câu.
UPDATE transactions
SET category_id = ?, note = ?, user_corrected = TRUE
WHERE id = ?;

-- name: DeleteTransaction :execrows
-- Xoá một giao dịch nhập nhầm. Trả về số dòng bị xoá: 0 nghĩa là không có id này.
DELETE FROM transactions
WHERE id = ?;
