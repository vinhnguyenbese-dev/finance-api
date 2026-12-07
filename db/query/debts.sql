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

-- name: GetTransactionDateForUpdate :one
-- Ngày của một giao dịch (thành ngày trả), khoá dòng tới hết DB transaction: hai lần trả cùng
-- lúc dùng chung một giao dịch phải chờ nhau. Khoá giao dịch trước, đợt vay
-- sau, cùng một thứ tự ở mọi nơi để không bị deadlock.
SELECT occurred_at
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
-- Ghi một lần trả. Service đã kiểm tra số tiền trước khi gọi. transaction_id
-- NULL là trả tay.
INSERT INTO debt_payments (debt_id, transaction_id, amount, paid_on, note)
VALUES (?, ?, ?, ?, ?);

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

-- name: ListPayableTransactions :many
-- Các giao dịch còn phần Nợ chưa gắn cho đợt vay nào, mới nhất trước: đây là
-- những lần chuyển khoản có thể ghi là trả nợ. Phần Nợ đọc từ view
-- transaction_lines như DebtPortionOfTransaction; khoản thu ra số âm nên không
-- bao giờ lọt vào danh sách.
SELECT
    t.id,
    t.occurred_at,
    t.description,
    t.counterparty,
    CAST(x.portion - COALESCE(u.used, 0) AS SIGNED) AS unused
FROM (
    SELECT l.transaction_id, -SUM(l.amount) AS portion
    FROM transaction_lines l
    JOIN categories c ON c.id = l.category_id
    WHERE c.code = 'debt'
    GROUP BY l.transaction_id
) x
JOIN transactions t ON t.id = x.transaction_id
LEFT JOIN (
    SELECT transaction_id, SUM(amount) AS used
    FROM debt_payments
    GROUP BY transaction_id
) u ON u.transaction_id = t.id
WHERE x.portion - COALESCE(u.used, 0) > 0
ORDER BY t.occurred_at DESC, t.id DESC
LIMIT ?;

-- name: ListBorrowTransactions :many
-- Các khoản tiền vay nhận về chưa gắn với đợt vay nào, mới nhất trước: giao
-- dịch có phần thuộc danh mục Nợ là tiền vào (số dương). Form ghi khoản vay
-- dùng để gắn đợt vay với giao dịch đó.
SELECT
    t.id,
    t.occurred_at,
    t.description,
    t.counterparty,
    CAST(x.received AS SIGNED) AS received
FROM (
    SELECT l.transaction_id, SUM(l.amount) AS received
    FROM transaction_lines l
    JOIN categories c ON c.id = l.category_id
    WHERE c.code = 'debt'
    GROUP BY l.transaction_id
    HAVING SUM(l.amount) > 0
) x
JOIN transactions t ON t.id = x.transaction_id
WHERE NOT EXISTS (SELECT 1 FROM debts d WHERE d.transaction_id = t.id)
ORDER BY t.occurred_at DESC, t.id DESC
LIMIT ?;
