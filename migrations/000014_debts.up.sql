-- Sổ nợ. Mỗi dòng debts là một đợt vay (ví dụ đợt 1 vay ba 300k, đợt 2 vay ba
-- thêm 500k); mỗi dòng debt_payments là một lần trả cho một đợt, gắn với giao
-- dịch chuyển khoản đã có trong sổ, để tiền trả không phải ghi hai lần.
-- Dư nợ không lưu: luôn tính lại bằng principal - SUM(debt_payments.amount),
-- nên không có cột nào có thể lệch với các lần trả.
CREATE TABLE debts (
    id             BIGINT       NOT NULL AUTO_INCREMENT,
    lender         VARCHAR(100) NOT NULL,                           -- người cho vay: "Mẹ", "Ba"; collation _ci nên "mẹ" và "Mẹ" là một người
    principal      BIGINT       NOT NULL,                           -- số tiền vay, VND, > 0
    borrowed_on    DATE         NOT NULL,                           -- ngày vay
    note           VARCHAR(255) NULL,                               -- vay để làm gì
    transaction_id BIGINT       NULL,                               -- khoản tiền vay nhận về, nếu có trong sổ
    created_at     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    KEY idx_debts_lender (lender),
    -- Xoá giao dịch nhận tiền thì đợt vay vẫn còn, chỉ mất liên kết.
    CONSTRAINT fk_debts_transaction
        FOREIGN KEY (transaction_id) REFERENCES transactions (id)
        ON DELETE SET NULL,
    CONSTRAINT chk_debts_principal_positive CHECK (principal > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE debt_payments (
    id             BIGINT   NOT NULL AUTO_INCREMENT,
    debt_id        BIGINT   NOT NULL,                           -- trả cho đợt nào
    transaction_id BIGINT   NOT NULL,                           -- khoản chi đã trả (danh mục Nợ, hoặc có phần tách thuộc Nợ)
    amount         BIGINT   NOT NULL,                           -- VND, > 0, phần của giao dịch dành cho đợt này
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    -- Một giao dịch trả cho một đợt chỉ một dòng; một giao dịch vẫn trả được nhiều đợt.
    UNIQUE KEY uq_debt_payments_debt_transaction (debt_id, transaction_id),
    KEY idx_debt_payments_transaction (transaction_id),
    -- Không xoá được đợt vay đã có lần trả: giữ lịch sử.
    CONSTRAINT fk_debt_payments_debt
        FOREIGN KEY (debt_id) REFERENCES debts (id)
        ON DELETE RESTRICT,
    -- Xoá giao dịch (nhập nhầm) thì lần trả gắn với nó cũng mất, dư nợ tăng lại.
    CONSTRAINT fk_debt_payments_transaction
        FOREIGN KEY (transaction_id) REFERENCES transactions (id)
        ON DELETE CASCADE,
    CONSTRAINT chk_debt_payments_amount_positive CHECK (amount > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
