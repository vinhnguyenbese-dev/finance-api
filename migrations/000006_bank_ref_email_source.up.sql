-- Số lệnh giao dịch của ngân hàng (Vietcombank: "Số lệnh giao dịch" trong email biên lai,
-- và phần MBVCB.<số lệnh>. ở đầu nội dung dòng sao kê). UNIQUE trên mọi nguồn: cùng một
-- khoản vào từ email rồi từ Excel (hoặc ngược lại) thì lần sau bị chặn là trùng.
-- NULL khi không có số lệnh (nhập tay, thanh toán thẻ); MySQL cho nhiều NULL trong cột UNIQUE.
-- Nguồn mới 'email' cho giao dịch đọc từ hộp thư.
ALTER TABLE transactions
    MODIFY source ENUM('manual', 'csv', 'xlsx', 'email') NOT NULL,
    ADD COLUMN bank_ref VARCHAR(32) NULL AFTER external_ref,
    ADD UNIQUE KEY uq_transactions_bank_ref (bank_ref);

-- Điền số lệnh cho các dòng sao kê đã nhập trước migration này.
UPDATE transactions
    SET bank_ref = SUBSTRING_INDEX(SUBSTRING(description, 7), '.', 1)
    WHERE description REGEXP '^MBVCB[.][0-9]+[.]';
