-- name: MonthlyTotals :many
-- Tổng thu / tổng chi từng tháng trong nửa khoảng [from_date, to_date).
-- SUM trên BIGINT trả về DECIMAL, nên CAST về SIGNED để sqlc sinh int64.
-- Tổng chi trả về số dương cho dễ đọc.
-- Năm và tháng trả về dạng số (sqlc không suy ra được kiểu của DATE_FORMAT).
-- Cả 3 câu trong file bỏ qua danh mục 'internal' (categorizer.CodeInternal):
-- tiền chuyển giữa các tài khoản của chính mình, không phải thu cũng không phải chi.
-- Điều kiện luôn kèm "c.id IS NULL OR": với giao dịch chưa phân loại, c.code là
-- NULL, "NULL <> 'internal'" ra NULL chứ không ra TRUE, và WHERE sẽ bỏ mất dòng đó.
-- Cả 3 câu đọc view transaction_lines (migration 000012) thay cho transactions:
-- giao dịch đã tách được tính theo từng phần, mỗi phần vào danh mục của nó.
SELECT
    CAST(YEAR(t.occurred_at) AS SIGNED)                                         AS year,
    CAST(MONTH(t.occurred_at) AS SIGNED)                                        AS month,
    CAST(COALESCE(SUM(CASE WHEN t.amount > 0 THEN t.amount END), 0) AS SIGNED)  AS income,
    CAST(COALESCE(SUM(CASE WHEN t.amount < 0 THEN -t.amount END), 0) AS SIGNED) AS expense
FROM transaction_lines t
LEFT JOIN categories c ON c.id = t.category_id
WHERE t.occurred_at >= sqlc.arg(from_date)
  AND t.occurred_at <  sqlc.arg(to_date)
  AND (c.id IS NULL OR c.code <> 'internal')
GROUP BY year, month
ORDER BY year, month;

-- name: CategoryExpenseTotals :many
-- Tổng chi theo danh mục trong nửa khoảng [from_date, to_date), lớn nhất trước.
-- LEFT JOIN để giao dịch chưa phân loại vẫn được tính (category_id NULL).
-- Bỏ qua 'internal' như MonthlyTotals.
-- Kèm nhóm 50/30/20 (budget_group) để tính mỗi nhóm chiếm bao nhiêu % tổng thu.
SELECT
    t.category_id,
    c.code,
    c.name,
    c.budget_group,
    CAST(SUM(-t.amount) AS SIGNED) AS expense
FROM transaction_lines t
LEFT JOIN categories c ON c.id = t.category_id
WHERE t.amount < 0
  AND t.occurred_at >= sqlc.arg(from_date)
  AND t.occurred_at <  sqlc.arg(to_date)
  AND (c.id IS NULL OR c.code <> 'internal')
GROUP BY t.category_id, c.code, c.name, c.budget_group
ORDER BY expense DESC, t.category_id;

-- name: CategoryIncomeTotals :many
-- Tổng thu theo danh mục trong nửa khoảng [from_date, to_date), lớn nhất trước.
-- Giống CategoryExpenseTotals nhưng lấy các khoản dương (tiền vào).
SELECT
    t.category_id,
    c.code,
    c.name,
    CAST(SUM(t.amount) AS SIGNED) AS income
FROM transaction_lines t
LEFT JOIN categories c ON c.id = t.category_id
WHERE t.amount > 0
  AND t.occurred_at >= sqlc.arg(from_date)
  AND t.occurred_at <  sqlc.arg(to_date)
  AND (c.id IS NULL OR c.code <> 'internal')
GROUP BY t.category_id, c.code, c.name
ORDER BY income DESC, t.category_id;
