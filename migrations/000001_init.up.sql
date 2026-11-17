-- Tiền lưu bằng BIGINT (VND), không bao giờ dùng FLOAT/DECIMAL.
-- Quy ước dấu: amount < 0 là khoản chi, amount > 0 là khoản thu.

-- Danh mục để gom giao dịch khi làm báo cáo (Ăn uống, Di chuyển, ...).
CREATE TABLE categories (
    id         BIGINT       NOT NULL AUTO_INCREMENT,            -- khoá chính, MySQL tự tăng
    code       VARCHAR(32)  NOT NULL,                           -- mã cố định để code Go dùng làm const: food, move, salary, ...
    name       VARCHAR(100) NOT NULL,                           -- tên hiển thị, không trùng: "Ăn uống", "Di chuyển"
    created_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP, -- thời điểm tạo
    PRIMARY KEY (id),
    UNIQUE KEY uq_categories_code (code),
    UNIQUE KEY uq_categories_name (name),
    -- Mã chỉ gồm chữ thường, số và dấu gạch dưới, để khớp với const trong Go.
    CONSTRAINT chk_categories_code CHECK (REGEXP_LIKE(code, '^[a-z][a-z0-9_]*$', 'c'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Mỗi dòng là một lần tiền ra/vào: một dòng sao kê hoặc một lần nhập tay.
CREATE TABLE transactions (
    id             BIGINT                        NOT NULL AUTO_INCREMENT,            -- khoá chính, MySQL tự tăng
    occurred_at    DATE                          NOT NULL,                           -- ngày giao dịch trên sao kê, không phải ngày import
    amount         BIGINT                        NOT NULL,                           -- VND; âm = chi (ghi nợ), dương = thu (ghi có)
    description    VARCHAR(255)                  NOT NULL,                           -- nội dung gốc trên sao kê, giữ nguyên
    counterparty   VARCHAR(255)                  NULL,                               -- bên kia giao dịch, tách từ description; dùng để so với category_rules
    category_id    BIGINT                        NULL,                               -- danh mục; NULL = chưa phân loại
    source         ENUM('manual', 'csv', 'xlsx') NOT NULL,                           -- nguồn: nhập tay, file CSV, file Excel
    external_ref   VARCHAR(64)                   NULL,                               -- số chứng từ trên sao kê, chống import trùng; NULL khi nhập tay
    user_corrected BOOLEAN                       NOT NULL DEFAULT FALSE,             -- TRUE khi người dùng tự sửa danh mục
    created_at     DATETIME                      NOT NULL DEFAULT CURRENT_TIMESTAMP, -- thời điểm dòng được thêm vào DB
    PRIMARY KEY (id),
    -- Chặn import trùng. MySQL không coi các NULL là trùng nhau, nên dòng nhập tay không bị chặn.
    UNIQUE KEY uq_transactions_source_ref (source, external_ref),
    KEY idx_transactions_occurred_at (occurred_at), -- thống kê theo tháng
    KEY idx_transactions_category_id (category_id), -- thống kê theo danh mục
    -- Xoá danh mục thì giao dịch vẫn còn, chỉ quay về "chưa phân loại".
    CONSTRAINT fk_transactions_category
        FOREIGN KEY (category_id) REFERENCES categories (id)
        ON DELETE SET NULL,
    CONSTRAINT chk_transactions_amount_nonzero CHECK (amount <> 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Luật học từ những lần người dùng sửa danh mục: counterparty X -> danh mục Y.
CREATE TABLE category_rules (
    id           BIGINT       NOT NULL AUTO_INCREMENT,            -- khoá chính, MySQL tự tăng
    counterparty VARCHAR(255) NOT NULL,                           -- bên nhận/gửi mà luật áp dụng; mỗi bên một luật
    category_id  BIGINT       NOT NULL,                           -- danh mục sẽ gán khi counterparty khớp
    created_at   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP, -- thời điểm luật được học
    PRIMARY KEY (id),
    UNIQUE KEY uq_category_rules_counterparty (counterparty),
    -- Xoá danh mục thì luật trỏ vào nó bị xoá theo.
    CONSTRAINT fk_category_rules_category
        FOREIGN KEY (category_id) REFERENCES categories (id)
        ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
