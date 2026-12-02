-- Tài khoản đăng nhập. App có một chủ và mọi dữ liệu dùng chung; bảng này giữ
-- mật khẩu đã băm và để sau này thêm người dùng được.
CREATE TABLE users (
    id            BIGINT       NOT NULL AUTO_INCREMENT,
    username      VARCHAR(64)  NOT NULL,                           -- tên đăng nhập, không trùng (không phân biệt hoa thường)
    password_hash VARCHAR(100) NOT NULL,                           -- bcrypt; mật khẩu gốc không bao giờ được lưu
    created_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uq_users_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Refresh token: client giữ một chuỗi ngẫu nhiên, ở đây chỉ lưu SHA-256 của nó,
-- nên lộ bảng này cũng không dùng được token. Mỗi lần refresh, token cũ bị thu
-- hồi và một token mới được cấp; dùng lại token đã thu hồi thì thu hồi hết.
CREATE TABLE refresh_tokens (
    id         BIGINT   NOT NULL AUTO_INCREMENT,
    user_id    BIGINT   NOT NULL,
    token_hash CHAR(64) NOT NULL,                           -- SHA-256 dạng hex
    expires_at DATETIME NOT NULL,                           -- UTC
    revoked_at DATETIME NULL,                               -- NULL = còn dùng được
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uq_refresh_tokens_hash (token_hash),
    KEY idx_refresh_tokens_user (user_id),
    CONSTRAINT fk_refresh_tokens_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
