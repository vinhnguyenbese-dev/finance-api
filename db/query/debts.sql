-- Sổ nợ: đợt vay (debts) và các lần trả (debt_payments).
-- SUM trên BIGINT trả về DECIMAL, nên CAST về SIGNED để sqlc sinh int64.

-- name: CreateDebt :execresult
-- Ghi một đợt vay. Lấy id mới qua result.LastInsertId().
INSERT INTO debts (lender, principal, borrowed_on, note, transaction_id)
VALUES (?, ?, ?, ?, ?);

-- name: GetDebtForUpdate :one
-- Một đợt vay theo id, khoá dòng tới hết DB transaction: hai lần trả cùng lúc
-- cho một đợt phải chờ nhau, nên không cùng đọc được một số dư cũ.
SELECT id, lender, principal, borrowed_on, note, transaction_id, created_at
FROM debts
WHERE id = ?
FOR UPDATE;

-- name: SumPaidForDebt :one
-- Tổng đã trả cho một đợt vay; chưa trả lần nào thì 0.
SELECT CAST(COALESCE(SUM(amount), 0) AS SIGNED) AS paid
FROM debt_payments
WHERE debt_id = ?;

-- name: GetTransactionAmountForUpdate :one
-- Số tiền của một giao dịch, khoá dòng tới hết DB transaction: hai lần trả cùng
-- lúc dùng chung một giao dịch phải chờ nhau. Khoá giao dịch trước, đợt vay
-- sau, cùng một thứ tự ở mọi nơi để không bị deadlock.
SELECT amount
FROM transactions
WHERE id = ?
FOR UPDATE;

-- name: DebtPortionOfTransaction :one
-- Phần của một khoản chi thuộc danh mục Nợ, số dương: cả giao dịch nếu nó ở
-- danh mục Nợ, hoặc các phần tách (T35) thuộc Nợ. Đọc view transaction_lines
-- nên phần tách được tính đúng. Khoản thu thuộc Nợ (tiền vay về) ra số âm.
SELECT CAST(COALESCE(-SUM(l.amount), 0) AS SIGNED) AS portion
FROM transaction_lines l
JOIN categories c ON c.id = l.category_id
WHERE l.transaction_id = ?
  AND c.code = 'debt';

-- name: SumPaymentsForTransaction :one
-- Phần của một giao dịch đã gắn cho các đợt vay.
SELECT CAST(COALESCE(SUM(amount), 0) AS SIGNED) AS used
FROM debt_payments
WHERE transaction_id = ?;

-- name: CreateDebtPayment :exec
-- Ghi một lần trả. Service đã kiểm tra số tiền trước khi gọi.
INSERT INTO debt_payments (debt_id, transaction_id, amount)
VALUES (?, ?, ?);

-- name: ListDebtBalances :many
-- Mọi đợt vay kèm tổng đã trả, theo người cho vay rồi theo ngày vay. Dư nợ =
-- principal - paid, service tính. GROUP BY khoá chính nên các cột khác của
-- debts dùng được trong SELECT.
SELECT
    d.id,
    d.lender,
    d.principal,
    d.borrowed_on,
    d.note,
    d.transaction_id,
    CAST(COALESCE(SUM(p.amount), 0) AS SIGNED) AS paid
FROM debts d
LEFT JOIN debt_payments p ON p.debt_id = d.id
GROUP BY d.id
ORDER BY d.lender, d.borrowed_on, d.id;
