-- Ghi chú của người dùng: tiền chi vào việc gì ("ăn trưa với khách").
-- NULL khi không có. Dùng được với mọi danh mục.
ALTER TABLE transactions
    ADD COLUMN note VARCHAR(255) NULL;
