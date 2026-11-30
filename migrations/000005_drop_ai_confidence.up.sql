-- Bỏ cột ai_confidence (thêm ở 000003): bước phân loại ghi vào cột này đã bị gỡ.
-- Thêm migration mới thay vì sửa 000003, vì 000003 đã chạy trên các DB hiện có.
ALTER TABLE transactions
    DROP CHECK chk_transactions_ai_confidence,
    DROP COLUMN ai_confidence;
