-- Dữ liệu mẫu cho môi trường dev. TOÀN BỘ là dữ liệu GIẢ, không dùng sao kê thật.
-- Chạy sau `migrate up`, ở thư mục gốc repo:
--   docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u "$MYSQL_USER" --default-character-set=utf8mb4 "$MYSQL_DATABASE"' < db/seed/seed.sql
-- Chạy lại nhiều lần không sinh dữ liệu trùng (dựa vào các khoá UNIQUE).

SET NAMES utf8mb4;

-- Danh mục: code là mã cố định cho code Go, name để hiển thị, budget_group là
-- nhóm 50/30/20 (need thiết yếu, want mong muốn, invest tiết kiệm, debt trả nợ;
-- NULL cho khoản thu và chuyển nội bộ). Seed chạy sau migration, nên nhóm phải
-- ghi ở đây: các UPDATE của migration không gặp dòng nào trên DB mới.
INSERT INTO categories (code, name, budget_group) VALUES
    ('food',          'Ăn uống',       'need'),
    ('eat_out',       'Ăn ngoài',      'want'),
    ('move',          'Di chuyển',     'need'),
    ('bill',          'Hoá đơn',       'need'),
    ('shop',          'Mua sắm',       'want'),
    ('health',        'Sức khoẻ',      'need'),
    ('entertainment', 'Giải trí',      'want'),
    ('salary',        'Lương',         NULL),
    ('transfer',      'Chuyển tiền',   'need'),
    ('other',         'Khác',          'want'),
    ('debt',          'Nợ',            'debt'),
    ('invest',        'Đầu tư',        'invest'),
    ('internal',      'Chuyển nội bộ', NULL) AS new
ON DUPLICATE KEY UPDATE name = new.name, budget_group = new.budget_group;

-- Giao dịch giả. Âm = chi, dương = thu. external_ref giả để chạy lại không bị trùng.
-- Một số dòng để category_id = NULL (chưa phân loại) để test luồng phân loại sau này.
INSERT INTO transactions (occurred_at, amount, description, counterparty, category_id, source, external_ref) VALUES
    ('2026-10-05',  15000000, 'CTY TNHH DEMO chi luong thang 9',      'CTY TNHH DEMO',      (SELECT id FROM categories WHERE code = 'salary'), 'csv', 'SEED-0001'),
    ('2026-10-06',    -45000, 'CIRCLE K thanh toan QR',               'CIRCLE K',           (SELECT id FROM categories WHERE code = 'food'),   'csv', 'SEED-0002'),
    ('2026-10-08',    -62000, 'GRAB chuyen di quan 1',                'GRAB',               (SELECT id FROM categories WHERE code = 'move'),   'csv', 'SEED-0003'),
    ('2026-10-15',   -850000, 'EVN thanh toan tien dien thang 9',     'EVN',                (SELECT id FROM categories WHERE code = 'bill'),   'csv', 'SEED-0004'),
    ('2026-10-20',   -320000, 'SHOPEE thanh toan don hang',           'SHOPEE',             (SELECT id FROM categories WHERE code = 'shop'),   'csv', 'SEED-0005'),
    ('2026-11-05',  15000000, 'CTY TNHH DEMO chi luong thang 10',     'CTY TNHH DEMO',      (SELECT id FROM categories WHERE code = 'salary'), 'xlsx', 'SEED-0006'),
    ('2026-11-06',    -55000, 'HIGHLANDS COFFEE thanh toan the',      'HIGHLANDS COFFEE',   (SELECT id FROM categories WHERE code = 'food'),   'xlsx', 'SEED-0007'),
    ('2026-11-07',    -38000, 'GRAB chuyen di quan 3',                'GRAB',               (SELECT id FROM categories WHERE code = 'move'),   'xlsx', 'SEED-0008'),
    ('2026-11-08',   -180000, 'NHA THUOC DEMO mua thuoc',             'NHA THUOC DEMO',     (SELECT id FROM categories WHERE code = 'health'), 'xlsx', 'SEED-0009'),
    ('2026-11-09',   -500000, 'Chuyen tien toi NGUYEN VAN A',         'NGUYEN VAN A',       NULL,                                              'xlsx', 'SEED-0010'),
    ('2026-11-10',   -129000, 'CGV DEMO mua ve xem phim',             'CGV DEMO',           NULL,                                              'xlsx', 'SEED-0011')
AS new
ON DUPLICATE KEY UPDATE id = transactions.id;

-- Hai giao dịch nhập tay (external_ref = NULL). Chỉ thêm nếu chưa có, vì NULL không bị UNIQUE chặn.
INSERT INTO transactions (occurred_at, amount, description, counterparty, category_id, source)
SELECT '2026-11-11', -35000, 'Com trua (nhap tay)', NULL, (SELECT id FROM categories WHERE code = 'food'), 'manual'
WHERE NOT EXISTS (SELECT 1 FROM transactions WHERE source = 'manual' AND description = 'Com trua (nhap tay)');

INSERT INTO transactions (occurred_at, amount, description, counterparty, category_id, source)
SELECT '2026-11-12', -20000, 'Gui xe (nhap tay)', NULL, (SELECT id FROM categories WHERE code = 'move'), 'manual'
WHERE NOT EXISTS (SELECT 1 FROM transactions WHERE source = 'manual' AND description = 'Gui xe (nhap tay)');

-- Luật mẫu: giả lập người dùng đã từng sửa danh mục cho các counterparty này.
INSERT INTO category_rules (counterparty, category_id) VALUES
    ('GRAB',             (SELECT id FROM categories WHERE code = 'move')),
    ('HIGHLANDS COFFEE', (SELECT id FROM categories WHERE code = 'food')),
    ('CTY TNHH DEMO',    (SELECT id FROM categories WHERE code = 'salary')) AS new
ON DUPLICATE KEY UPDATE category_id = new.category_id;
