-- Giao dịch nguồn 'email' giữ lại, chuyển thành 'manual' để ENUM thu hẹp được.
UPDATE transactions SET source = 'manual' WHERE source = 'email';

ALTER TABLE transactions
    DROP INDEX uq_transactions_bank_ref,
    DROP COLUMN bank_ref,
    MODIFY source ENUM('manual', 'csv', 'xlsx') NOT NULL;
