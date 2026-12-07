-- Ghi chú cho từng phần tách, như transactions.note cho cả giao dịch: phần này
-- dùng vào việc gì (ví dụ "trả mẹ đợt 1"). Phần còn lại của giao dịch dùng
-- ghi chú của chính giao dịch.
ALTER TABLE transaction_splits
    ADD COLUMN note VARCHAR(255) NULL AFTER amount;
