-- name: CreateTransaction :execresult
-- Thêm một giao dịch. MySQL không có RETURNING: lấy id mới qua result.LastInsertId().
-- id, user_corrected, created_at để DB tự điền.
INSERT INTO transactions (
    occurred_at, amount, description, counterparty, category_id, ai_confidence, source, external_ref, note
) VALUES (
    ?, ?, ?, ?, ?, ?, ?, ?, ?
);

-- name: GetTransaction :one
-- Một giao dịch theo id. Không có dòng nào thì trả về sql.ErrNoRows.
-- Thứ tự cột khớp struct Transaction mà sqlc sinh ra (ai_confidence thêm ở 000003, note ở 000004, nên đứng cuối).
SELECT id, occurred_at, amount, description, counterparty, category_id,
       source, external_ref, user_corrected, created_at, ai_confidence, note
FROM transactions
WHERE id = ?;

-- name: ListTransactionsByDateRange :many
-- Giao dịch trong nửa khoảng [from_date, to_date): lấy trọn một tháng bằng
-- from = ngày 1 tháng này, to = ngày 1 tháng sau. Dùng index idx_transactions_occurred_at.
-- Thứ tự cột khớp struct Transaction mà sqlc sinh ra (ai_confidence thêm ở 000003, note ở 000004, nên đứng cuối).
SELECT id, occurred_at, amount, description, counterparty, category_id,
       source, external_ref, user_corrected, created_at, ai_confidence, note
FROM transactions
WHERE occurred_at >= sqlc.arg(from_date)
  AND occurred_at <  sqlc.arg(to_date)
ORDER BY occurred_at, id;

-- name: UpdateTransactionCategory :exec
-- Người dùng tự đổi danh mục (kèm lý do khi chọn Khác): ghi nhận luôn user_corrected = TRUE trong cùng một câu.
UPDATE transactions
SET category_id = ?, note = ?, user_corrected = TRUE
WHERE id = ?;
