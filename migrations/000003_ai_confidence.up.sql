-- Độ tự tin (0-100) khi danh mục do AI (Ollama) đề xuất.
-- NULL khi phân loại bằng luật/từ khoá, nhập tay, hoặc AI không trả lời được.
-- Có giá trị nhưng category_id NULL = AI đã đoán nhưng dưới ngưỡng, chờ người dùng chọn.
ALTER TABLE transactions
    ADD COLUMN ai_confidence TINYINT UNSIGNED NULL AFTER category_id,
    ADD CONSTRAINT chk_transactions_ai_confidence CHECK (ai_confidence <= 100);
