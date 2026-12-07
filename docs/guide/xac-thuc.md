# Xác thực

Mọi endpoint của JSON API đều cần access token, trừ `/health`, `/swagger/*`, các route `/auth/*` và `/gmail/push`. Gửi token trong header:

```
Authorization: Bearer <access_token>
```

Thiếu token, token sai hoặc token hết hạn đều nhận cùng một câu trả lời:

```
HTTP/1.1 401 Unauthorized
{"error":"missing or invalid access token"}
```

## Hai loại token

| | Access token | Refresh token |
|---|---|---|
| Dạng | JWT ký HS256 | 256 bit ngẫu nhiên |
| Thời hạn mặc định | 15 phút (`ACCESS_TOKEN_TTL`) | 30 ngày (`REFRESH_TOKEN_TTL`) |
| Gửi ở đâu | header `Authorization` của mọi request | chỉ body của `/auth/refresh` và `/auth/logout` |
| Kiểm tra | bằng chữ ký, không đọc database | so với hash SHA-256 lưu trong database |
| Thu hồi được không | không, chỉ chờ hết hạn | có |

Access token ngắn hạn vì API không tra database khi kiểm tra nó. Refresh token thu hồi được, nên nó mới là thứ quyết định một phiên còn sống hay không.

## Đăng nhập

```bash
curl -X POST localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"demo","password":"<mật khẩu>"}'
```

```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIs...",
  "token_type": "Bearer",
  "expires_in": 900,
  "refresh_token": "u0bq...",
  "refresh_expires_in": 2592000
}
```

`expires_in` và `refresh_expires_in` tính bằng giây. Sai tên đăng nhập hay sai mật khẩu đều trả `401 {"error":"wrong username or password"}`, và mất cùng một khoảng thời gian, để không ai dò được tên nào có tồn tại.

## Làm mới token

Khi access token hết hạn, đổi refresh token lấy một cặp mới:

```bash
curl -X POST localhost:8080/auth/refresh \
  -H "Content-Type: application/json" \
  -d '{"refresh_token":"u0bq..."}'
```

Response giống hệt response đăng nhập. **Refresh token cũ hết hiệu lực ngay**, hãy lưu token mới.

Nếu một refresh token đã dùng rồi lại được gửi lên lần nữa, API coi là token bị lộ: trả `401 {"error":"invalid or expired token"}` và **đăng xuất mọi phiên** của tài khoản. Người dùng thật chỉ cần đăng nhập lại.

## Đăng xuất

```bash
curl -X POST localhost:8080/auth/logout \
  -H "Content-Type: application/json" \
  -d '{"refresh_token":"u0bq..."}'
```

Luôn trả `204 No Content`, kể cả khi token không tồn tại. Access token đang có vẫn dùng được cho đến khi hết hạn (tối đa 15 phút).

## Trang web dùng cookie

Các trang dưới `/ui` không dùng header. Sau khi đăng nhập ở `/ui/login`, hai token được lưu trong cookie `HttpOnly`, `SameSite=Lax`, chỉ gửi cho đường dẫn `/ui`, và có cờ `Secure` khi request đi qua HTTPS. Access token hết hạn thì trang tự dùng refresh cookie để làm mới, người dùng không thấy gì.

JSON API không bao giờ đọc cookie. Vì vậy một cookie bị lộ không gọi được API, và một trang web khác không thể lợi dụng cookie để gọi API thay người dùng.

## Mật khẩu

Mật khẩu được băm bằng bcrypt (cost 12). Tạo tài khoản hoặc đổi mật khẩu bằng `go run ./cmd/create-user -username <tên>`. Hiện API chỉ có một tài khoản dùng chung toàn bộ dữ liệu; bảng `users` có sẵn để thêm tài khoản sau này.
