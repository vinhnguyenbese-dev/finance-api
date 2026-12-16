-- Đầu tư theo nguồn (T37). Mỗi dòng investment_funds là một nơi bỏ tiền vào:
-- "Hụi", "Quỹ khẩn cấp", "Quỹ mở VN30". Mỗi dòng investment_deposits là một
-- lần nạp vào một nguồn, gắn với giao dịch Đầu tư đã có trong sổ (để tiền
-- không ghi hai lần), hoặc ghi tay khi tiền không qua sổ.
-- Tổng đã bỏ vào không lưu: luôn cộng lại từ investment_deposits.
CREATE TABLE investment_funds (
    id         BIGINT       NOT NULL AUTO_INCREMENT,
    name       VARCHAR(100) NOT NULL,                           -- collation _ci nên "hụi" và "Hụi" là một nguồn
    note       VARCHAR(255) NULL,
    created_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uq_investment_funds_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE investment_deposits (
    id             BIGINT       NOT NULL AUTO_INCREMENT,
    fund_id        BIGINT       NOT NULL,                       -- nạp vào nguồn nào
    transaction_id BIGINT       NULL,                           -- giao dịch Đầu tư đã nạp; NULL: ghi tay
    amount         BIGINT       NOT NULL,                       -- VND, > 0
    deposited_on   DATE         NOT NULL,                       -- gắn giao dịch thì là ngày của giao dịch
    note           VARCHAR(255) NULL,
    created_at     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    -- Một giao dịch vào một nguồn chỉ một dòng; một giao dịch vẫn chia được
    -- cho nhiều nguồn. MySQL coi các NULL là khác nhau, nên ghi tay bao nhiêu lần cũng được.
    UNIQUE KEY uq_investment_deposits_fund_transaction (fund_id, transaction_id),
    KEY idx_investment_deposits_transaction (transaction_id),
    -- Không xoá được nguồn đã có lần nạp: giữ lịch sử.
    CONSTRAINT fk_investment_deposits_fund
        FOREIGN KEY (fund_id) REFERENCES investment_funds (id)
        ON DELETE RESTRICT,
    -- Xoá giao dịch (nhập nhầm) thì lần nạp gắn với nó cũng mất.
    CONSTRAINT fk_investment_deposits_transaction
        FOREIGN KEY (transaction_id) REFERENCES transactions (id)
        ON DELETE CASCADE,
    CONSTRAINT chk_investment_deposits_amount_positive CHECK (amount > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
