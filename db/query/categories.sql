-- name: ListCategories :many
-- Toàn bộ danh mục, theo thứ tự tạo (id tăng dần).
SELECT id, code, name, created_at, budget_group
FROM categories
ORDER BY id;

-- name: GetCategoryByCode :one
-- Tìm danh mục theo mã cố định (food, move, ...). Không có thì trả về sql.ErrNoRows.
SELECT id, code, name, created_at, budget_group
FROM categories
WHERE code = ?;
