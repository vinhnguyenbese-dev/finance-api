-- Trả nợ bằng tay: tiền mặt, hoặc chuyển từ tài khoản không có trong sổ. Lần
-- trả như vậy không gắn giao dịch nào, nên transaction_id thành NULL được, và
-- mỗi lần trả có ngày trả (paid_on) cùng ghi chú riêng.
-- Lần trả có gắn giao dịch lấy paid_on từ ngày của giao dịch đó.
-- UNIQUE (debt_id, transaction_id) vẫn giữ: MySQL coi các NULL là khác nhau,
-- nên một đợt có bao nhiêu lần trả tay cũng được.
ALTER TABLE debt_payments
    MODIFY COLUMN transaction_id BIGINT NULL,                  -- NULL: trả tay, không qua giao dịch nào
    ADD COLUMN paid_on DATE NULL AFTER amount,                 -- ngày trả
    ADD COLUMN note VARCHAR(255) NULL AFTER paid_on;           -- trả bằng gì, ví dụ "tiền mặt"

UPDATE debt_payments p
JOIN transactions t ON t.id = p.transaction_id
SET p.paid_on = t.occurred_at;

ALTER TABLE debt_payments
    MODIFY COLUMN paid_on DATE NOT NULL;
