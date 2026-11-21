-- name: UpsertCategoryRule :exec
-- Ghi nhớ "counterparty X -> danh mục Y". Đã có luật cho X thì ghi đè danh mục mới.
-- Dùng VALUES(col) vì parser của sqlc chưa hiểu cú pháp `AS new` của MySQL 8.0.19+.
INSERT INTO category_rules (counterparty, category_id)
VALUES (?, ?)
ON DUPLICATE KEY UPDATE category_id = VALUES(category_id);

-- name: GetRuleCategoryCode :one
-- Mã danh mục đã học cho một counterparty. Chưa học thì trả về sql.ErrNoRows.
SELECT c.code
FROM category_rules r
JOIN categories c ON c.id = r.category_id
WHERE r.counterparty = ?;
