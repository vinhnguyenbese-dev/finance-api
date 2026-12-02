-- Giao dịch và luật đã học của Ăn ngoài quay về Ăn uống trước khi xoá danh mục.
UPDATE transactions
SET category_id = (SELECT id FROM categories WHERE code = 'food')
WHERE category_id = (SELECT id FROM categories WHERE code = 'eat_out');

UPDATE category_rules
SET category_id = (SELECT id FROM categories WHERE code = 'food')
WHERE category_id = (SELECT id FROM categories WHERE code = 'eat_out');

DELETE FROM categories WHERE code = 'eat_out';
