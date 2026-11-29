-- name: ListCategories :many
-- Toàn bộ danh mục, theo thứ tự tạo (id tăng dần).
SELECT id, code, name, created_at
FROM categories
ORDER BY id;
