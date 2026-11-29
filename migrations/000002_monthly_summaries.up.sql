-- Bảng tổng hợp theo tháng và danh mục, do job internal/job ghi định kỳ.
-- Mỗi lần chạy, job tính lại cả tháng từ bảng transactions, nên chạy lại bao nhiêu lần cũng ra cùng số.
CREATE TABLE monthly_summaries (
    id            BIGINT   NOT NULL AUTO_INCREMENT,            -- khoá chính
    month         DATE     NOT NULL,                           -- ngày 1 của tháng, vd 2026-11-01
    category_id   BIGINT   NULL,                               -- danh mục; NULL = giao dịch chưa phân loại
    -- UNIQUE không coi các NULL là trùng nhau, nên dùng cột sinh tự động: NULL -> 0.
    category_key  BIGINT   AS (IFNULL(category_id, 0)) STORED,
    income        BIGINT   NOT NULL DEFAULT 0,                 -- tổng thu (VND, dương)
    expense       BIGINT   NOT NULL DEFAULT 0,                 -- tổng chi (VND, dương)
    tx_count      INT      NOT NULL DEFAULT 0,                 -- số giao dịch
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP, -- lần tính gần nhất
    PRIMARY KEY (id),
    UNIQUE KEY uq_monthly_summaries_month_category (month, category_key),
    -- Cố ý KHÔNG có FK tới categories: MySQL cấm ON DELETE CASCADE/SET NULL trên cột gốc
    -- của cột sinh STORED (lỗi 1215), còn RESTRICT thì chặn luôn việc xoá danh mục.
    -- Bảng này chỉ là số liệu dẫn xuất, job tính lại mỗi lần chạy, nên không cần FK để giữ đúng.
    CONSTRAINT chk_monthly_summaries_first_day CHECK (DAY(month) = 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
