-- name: MonthlyTotals :many
-- Tổng thu / tổng chi từng tháng trong nửa khoảng [from_date, to_date).
-- SUM trên BIGINT trả về DECIMAL, nên CAST về SIGNED để sqlc sinh int64.
-- Tổng chi trả về số dương cho dễ đọc.
-- Năm và tháng trả về dạng số (sqlc không suy ra được kiểu của DATE_FORMAT).
SELECT
    CAST(YEAR(occurred_at) AS SIGNED)                                       AS year,
    CAST(MONTH(occurred_at) AS SIGNED)                                      AS month,
    CAST(COALESCE(SUM(CASE WHEN amount > 0 THEN amount END), 0) AS SIGNED)  AS income,
    CAST(COALESCE(SUM(CASE WHEN amount < 0 THEN -amount END), 0) AS SIGNED) AS expense
FROM transactions
WHERE occurred_at >= sqlc.arg(from_date)
  AND occurred_at <  sqlc.arg(to_date)
GROUP BY year, month
ORDER BY year, month;

-- name: CategoryExpenseTotals :many
-- Tổng chi theo danh mục trong nửa khoảng [from_date, to_date), lớn nhất trước.
-- LEFT JOIN để giao dịch chưa phân loại vẫn được tính (category_id NULL).
SELECT
    t.category_id,
    c.code,
    c.name,
    CAST(SUM(-t.amount) AS SIGNED) AS expense
FROM transactions t
LEFT JOIN categories c ON c.id = t.category_id
WHERE t.amount < 0
  AND t.occurred_at >= sqlc.arg(from_date)
  AND t.occurred_at <  sqlc.arg(to_date)
GROUP BY t.category_id, c.code, c.name
ORDER BY expense DESC, t.category_id;

-- name: CategoryIncomeTotals :many
-- Tổng thu theo danh mục trong nửa khoảng [from_date, to_date), lớn nhất trước.
-- Giống CategoryExpenseTotals nhưng lấy các khoản dương (tiền vào).
SELECT
    t.category_id,
    c.code,
    c.name,
    CAST(SUM(t.amount) AS SIGNED) AS income
FROM transactions t
LEFT JOIN categories c ON c.id = t.category_id
WHERE t.amount > 0
  AND t.occurred_at >= sqlc.arg(from_date)
  AND t.occurred_at <  sqlc.arg(to_date)
GROUP BY t.category_id, c.code, c.name
ORDER BY income DESC, t.category_id;
