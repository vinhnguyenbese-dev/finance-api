-- Mốc đồng bộ Gmail: historyId đã đọc tới, kèm địa chỉ hộp thư (đổi tài khoản thì đọc lại từ đầu).
-- Đúng một dòng (id = 1): app chỉ đọc một hộp thư.
CREATE TABLE gmail_sync (
    id            TINYINT UNSIGNED NOT NULL DEFAULT 1,
    email_address VARCHAR(255)     NOT NULL,
    history_id    BIGINT UNSIGNED  NOT NULL,
    updated_at    DATETIME         NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    CONSTRAINT chk_gmail_sync_single_row CHECK (id = 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
