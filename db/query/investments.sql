-- Đầu tư theo nguồn: nguồn (investment_funds) và các lần nạp (investment_deposits).
-- SUM trên BIGINT trả về DECIMAL, nên CAST về SIGNED để sqlc sinh int64.
-- Ngày của giao dịch khi nạp dùng GetTransactionDateForUpdate trong debts.sql.

-- name: CreateFund :execresult
-- Tạo một nguồn. Lấy id mới qua result.LastInsertId().
INSERT INTO investment_funds (name, note)
VALUES (?, ?);

-- name: GetFundForUpdate :one
-- Một nguồn theo id, khoá dòng tới hết DB transaction. Khoá giao dịch trước,
-- nguồn sau, cùng thứ tự với trả nợ để không bị deadlock.
SELECT id, name, note, created_at
FROM investment_funds
WHERE id = ?
FOR UPDATE;

-- name: InvestPortionOfTransaction :one
-- Phần của một khoản chi thuộc danh mục Đầu tư, số dương: cả giao dịch nếu nó
-- ở danh mục Đầu tư, hoặc các phần tách (T35) thuộc Đầu tư. Đọc view
-- transaction_lines nên phần tách được tính đúng. Khoản thu (tiền rút về) ra số âm.
SELECT CAST(COALESCE(-SUM(l.amount), 0) AS SIGNED) AS portion
FROM transaction_lines l
JOIN categories c ON c.id = l.category_id
WHERE l.transaction_id = ?
  AND c.code = 'invest';

-- name: SumDepositsForTransaction :one
-- Phần của một giao dịch đã gắn cho các nguồn.
SELECT CAST(COALESCE(SUM(amount), 0) AS SIGNED) AS used
FROM investment_deposits
WHERE transaction_id = ?;

-- name: CreateDeposit :exec
-- Ghi một lần nạp. Service đã kiểm tra số tiền trước khi gọi. transaction_id
-- NULL là ghi tay.
INSERT INTO investment_deposits (fund_id, transaction_id, amount, deposited_on, note)
VALUES (?, ?, ?, ?, ?);

-- name: ListFundTotals :many
-- Mọi nguồn kèm tổng đã bỏ vào, theo tên. GROUP BY khoá chính nên các cột
-- khác của investment_funds dùng được trong SELECT.
SELECT
    f.id,
    f.name,
    f.note,
    CAST(COALESCE(SUM(d.amount), 0) AS SIGNED) AS deposited
FROM investment_funds f
LEFT JOIN investment_deposits d ON d.fund_id = f.id
GROUP BY f.id
ORDER BY f.name, f.id;

-- name: ListDepositableTransactions :many
-- Các giao dịch còn phần Đầu tư chưa gắn cho nguồn nào, mới nhất trước. Phần
-- Đầu tư đọc từ view transaction_lines như InvestPortionOfTransaction; khoản
-- thu ra số âm nên không bao giờ lọt vào danh sách.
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
    WHERE c.code = 'invest'
    GROUP BY l.transaction_id
) x
JOIN transactions t ON t.id = x.transaction_id
LEFT JOIN (
    SELECT transaction_id, SUM(amount) AS used
    FROM investment_deposits
    GROUP BY transaction_id
) u ON u.transaction_id = t.id
WHERE x.portion - COALESCE(u.used, 0) > 0
ORDER BY t.occurred_at DESC, t.id DESC
LIMIT ?;
