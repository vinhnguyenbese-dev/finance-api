-- name: GetUserByUsername :one
-- Tài khoản theo tên đăng nhập; không có thì trả về sql.ErrNoRows.
SELECT id, username, password_hash, created_at
FROM users
WHERE username = ?;

-- name: UpsertUser :exec
-- cmd/create-user: tạo tài khoản, hoặc đổi mật khẩu nếu tên đã có.
INSERT INTO users (username, password_hash)
VALUES (sqlc.arg(username), sqlc.arg(password_hash))
ON DUPLICATE KEY UPDATE password_hash = VALUES(password_hash);

-- name: CreateRefreshToken :exec
INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
VALUES (sqlc.arg(user_id), sqlc.arg(token_hash), sqlc.arg(expires_at));

-- name: GetRefreshToken :one
-- Token theo SHA-256 của nó; không có thì trả về sql.ErrNoRows.
SELECT id, user_id, token_hash, expires_at, revoked_at, created_at
FROM refresh_tokens
WHERE token_hash = ?;

-- name: RevokeRefreshToken :execrows
-- Thu hồi một token. Điều kiện revoked_at IS NULL làm câu này nguyên tử: hai
-- request refresh cùng lúc với một token thì chỉ một request được 1 dòng.
UPDATE refresh_tokens
SET revoked_at = sqlc.arg(revoked_at)
WHERE id = sqlc.arg(id) AND revoked_at IS NULL;

-- name: RevokeUserRefreshTokens :exec
-- Thu hồi mọi token còn dùng được của một tài khoản: khi token đã thu hồi bị
-- dùng lại (có thể đã bị lộ) và khi đổi mật khẩu.
UPDATE refresh_tokens
SET revoked_at = sqlc.arg(revoked_at)
WHERE user_id = sqlc.arg(user_id) AND revoked_at IS NULL;
