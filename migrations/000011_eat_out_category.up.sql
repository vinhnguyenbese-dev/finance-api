-- Danh mục Ăn ngoài (tag fdo): quán xá, cafe, đồ uống. Nhóm Mong muốn, tách khỏi
-- Ăn uống (thiết yếu). Chỉ thêm khi chưa có (khoá UNIQUE code).
-- Không dùng "VALUES ... AS new ON DUPLICATE KEY UPDATE": parser của sqlc báo
-- lỗi cú pháp với alias đó, và sqlc đọc mọi migration khi chạy sqlc generate.
INSERT INTO categories (code, name, budget_group)
SELECT 'eat_out', 'Ăn ngoài', 'want' FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM categories WHERE code = 'eat_out');
