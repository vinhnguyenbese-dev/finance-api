-- name: DeleteMonthlySummaries :exec
-- Xoá số liệu cũ của một tháng trước khi tính lại.
DELETE FROM monthly_summaries
WHERE month = sqlc.arg(month);

-- name: InsertMonthlySummaries :exec
-- Tính lại một tháng từ transactions: mỗi danh mục (kể cả chưa phân loại) một dòng.
-- Chạy sau DeleteMonthlySummaries trong cùng DB transaction.
INSERT INTO monthly_summaries (month, category_id, income, expense, tx_count)
SELECT
    sqlc.arg(month),
    category_id,
    CAST(COALESCE(SUM(CASE WHEN amount > 0 THEN amount END), 0) AS SIGNED),
    CAST(COALESCE(SUM(CASE WHEN amount < 0 THEN -amount END), 0) AS SIGNED),
    COUNT(*)
FROM transactions
WHERE occurred_at >= sqlc.arg(month)
  AND occurred_at <  sqlc.arg(next_month)
GROUP BY category_id;
