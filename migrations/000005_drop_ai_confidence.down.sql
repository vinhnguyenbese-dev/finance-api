-- Thêm lại cột như 000003 (dữ liệu cũ của cột không lấy lại được).
ALTER TABLE transactions
    ADD COLUMN ai_confidence TINYINT UNSIGNED NULL AFTER category_id,
    ADD CONSTRAINT chk_transactions_ai_confidence CHECK (ai_confidence <= 100);
