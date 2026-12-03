-- Tách một giao dịch thành nhiều phần, mỗi phần một danh mục. Ví dụ chuyển 3tr
-- cho mẹ: 2tr gửi hằng tháng (Chuyển tiền) và 1tr trả nợ (Nợ).
-- Giao dịch gốc giữ nguyên số tiền, số lệnh và danh mục: danh mục của giao dịch
-- là danh mục của phần còn lại (số tiền gốc trừ các phần đã tách ra).
CREATE TABLE transaction_splits (
    id             BIGINT   NOT NULL AUTO_INCREMENT,            -- khoá chính, MySQL tự tăng
    transaction_id BIGINT   NOT NULL,                           -- giao dịch được tách
    category_id    BIGINT   NULL,                               -- danh mục của phần này; NULL khi danh mục đã bị xoá
    amount         BIGINT   NOT NULL,                           -- VND, cùng dấu với giao dịch gốc
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP, -- thời điểm dòng được thêm vào DB
    PRIMARY KEY (id),
    KEY idx_transaction_splits_transaction_id (transaction_id),
    -- Xoá giao dịch thì xoá luôn các phần của nó.
    CONSTRAINT fk_transaction_splits_transaction
        FOREIGN KEY (transaction_id) REFERENCES transactions (id)
        ON DELETE CASCADE,
    -- Xoá danh mục thì phần đó về "chưa phân loại", như transactions.
    CONSTRAINT fk_transaction_splits_category
        FOREIGN KEY (category_id) REFERENCES categories (id)
        ON DELETE SET NULL,
    CONSTRAINT chk_transaction_splits_amount_nonzero CHECK (amount <> 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Mỗi dòng tiền dùng để thống kê: một dòng phần còn lại cho mỗi giao dịch
-- (giao dịch chưa tách thì chính là nó), cộng một dòng cho mỗi phần đã tách.
-- Các câu cộng tiền đọc view này thay cho transactions, nên phần tách được tính
-- vào đúng danh mục. Service bảo đảm phần còn lại luôn khác 0.
-- Không đặt tên "lines": đó là từ khoá của MySQL.
CREATE VIEW transaction_lines AS
SELECT
    t.id                                            AS transaction_id,
    t.occurred_at                                   AS occurred_at,
    CAST(t.amount - COALESCE(p.parts, 0) AS SIGNED) AS amount,
    t.category_id                                   AS category_id
FROM transactions t
LEFT JOIN (
    SELECT transaction_id, SUM(amount) AS parts
    FROM transaction_splits
    GROUP BY transaction_id
) p ON p.transaction_id = t.id
UNION ALL
SELECT
    s.transaction_id,
    t.occurred_at,
    s.amount,
    s.category_id
FROM transaction_splits s
JOIN transactions t ON t.id = s.transaction_id;
