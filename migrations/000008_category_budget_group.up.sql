-- Nhóm của quy tắc 50/30/20 cho từng danh mục chi, để tính mỗi nhóm chiếm bao
-- nhiêu phần trăm tổng thu: need (thiết yếu), want (mong muốn), invest (đầu tư),
-- debt (trả nợ). NULL: danh mục thu (salary) và chuyển nội bộ (internal).
ALTER TABLE categories
    ADD COLUMN budget_group ENUM('need', 'want', 'invest', 'debt') NULL AFTER name;

UPDATE categories SET budget_group = 'need'   WHERE code IN ('food', 'move', 'bill', 'health');
UPDATE categories SET budget_group = 'want'   WHERE code IN ('shop', 'entertainment', 'transfer', 'other');
UPDATE categories SET budget_group = 'invest' WHERE code = 'invest';
UPDATE categories SET budget_group = 'debt'   WHERE code = 'debt';
