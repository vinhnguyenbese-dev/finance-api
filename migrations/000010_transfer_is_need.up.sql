-- Chuyển tiền (tag tf) là tiền gửi cho gia đình: một khoản thiết yếu, không
-- phải mong muốn. Chỉ đổi nhóm 50/30/20, giao dịch giữ nguyên danh mục.
UPDATE categories SET budget_group = 'need' WHERE code = 'transfer';
