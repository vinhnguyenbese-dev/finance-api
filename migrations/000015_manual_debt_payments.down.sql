-- Quay lại: lần trả nào cũng phải gắn giao dịch. Các lần trả tay bị xoá, nên
-- dư nợ của các đợt đó tăng lại đúng bằng số đã trả tay.
DELETE FROM debt_payments WHERE transaction_id IS NULL;

ALTER TABLE debt_payments
    DROP COLUMN note,
    DROP COLUMN paid_on,
    MODIFY COLUMN transaction_id BIGINT NOT NULL;
