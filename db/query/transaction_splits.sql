-- name: CreateSplit :exec
-- Thêm một phần tách của giao dịch. amount cùng dấu với giao dịch gốc (service lo);
-- note là ghi chú của phần này, NULL khi bỏ trống.
INSERT INTO transaction_splits (transaction_id, category_id, amount, note)
VALUES (?, ?, ?, ?);

-- name: DeleteSplits :exec
-- Bỏ mọi phần tách của một giao dịch: trước khi lưu bộ phần mới, hoặc để bỏ tách.
DELETE FROM transaction_splits
WHERE transaction_id = ?;

-- name: ListSplitsByTransaction :many
-- Các phần tách của một giao dịch, theo thứ tự đã thêm.
SELECT id, transaction_id, category_id, amount, created_at, note
FROM transaction_splits
WHERE transaction_id = ?
ORDER BY id;

-- name: ListSplitsByDateRange :many
-- Các phần tách của mọi giao dịch trong nửa khoảng [from_date, to_date), một
-- query cho cả tháng thay vì một query mỗi giao dịch.
SELECT s.id, s.transaction_id, s.category_id, s.amount, s.created_at, s.note
FROM transaction_splits s
JOIN transactions t ON t.id = s.transaction_id
WHERE t.occurred_at >= sqlc.arg(from_date)
  AND t.occurred_at <  sqlc.arg(to_date)
ORDER BY s.transaction_id, s.id;
