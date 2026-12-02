-- Danh mục Ăn ngoài (tag fdo): quán xá, cafe, đồ uống. Nhóm Mong muốn, tách khỏi
-- Ăn uống (thiết yếu). Chạy lại seed cũng không sinh trùng (khoá UNIQUE code).
INSERT INTO categories (code, name, budget_group)
VALUES ('eat_out', 'Ăn ngoài', 'want') AS new
ON DUPLICATE KEY UPDATE name = new.name, budget_group = new.budget_group;
