# Bắt đầu nhanh

Hướng dẫn này đưa bạn từ một máy chỉ có Docker đến lúc đọc được báo cáo chi tiêu của một tháng. Mất khoảng 5 phút.

## Bạn cần có

- Docker (kèm Docker Compose).
- Go 1.27, để chạy lệnh tạo tài khoản. Lệnh này đọc `DB_DSN` trong `.env` và nối vào MySQL qua cổng mở ra máy host (`127.0.0.1:3306`).
- `curl`. Các ví dụ dùng thêm `jq` để lấy token ra khỏi JSON, nhưng không bắt buộc.

## Bước 1: chạy API

```bash
git clone https://github.com/vinhnguyenbese-dev/finance-api.git
cd finance-api
cp .env.example .env
```

Mở `.env` và điền `JWT_SECRET`: một chuỗi ngẫu nhiên dài ít nhất 32 byte. Ví dụ tạo bằng `openssl rand -hex 32`. Các biến khác đã có giá trị dùng được cho máy local.

```bash
docker compose up -d --build
```

Compose chạy ba container theo thứ tự: MySQL, một container `migrate` chạy hết các migration rồi thoát, sau đó là API. Kiểm tra API đã sẵn sàng:

```bash
curl localhost:8080/health
```

```json
{"db":"up","status":"ok"}
```

## Bước 2: nạp danh mục và dữ liệu mẫu

Danh mục (Ăn uống, Di chuyển, Nợ, ...) nằm trong file seed, không nằm trong migration. Nạp seed một lần:

```bash
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u "$MYSQL_USER" --default-character-set=utf8mb4 "$MYSQL_DATABASE"' < db/seed/seed.sql
```

Seed thêm vài chục giao dịch giả của tháng 10 và 11/2026 để các báo cáo có số liệu.

## Bước 3: tạo tài khoản

```bash
go run ./cmd/create-user -username demo
```

Lệnh hỏi mật khẩu hai lần và không hiện ký tự ra màn hình. Chạy lại với cùng tên thì đổi mật khẩu và đăng xuất mọi phiên cũ.

## Bước 4: lấy access token

```bash
TOKEN=$(curl -s -X POST localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"demo","password":"<mật khẩu>"}' | jq -r .access_token)
AUTH="Authorization: Bearer $TOKEN"
```

Response đầy đủ:

```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIs...",
  "token_type": "Bearer",
  "expires_in": 900,
  "refresh_token": "u0bq...",
  "refresh_expires_in": 2592000
}
```

Access token sống 15 phút. Khi hết hạn, đổi refresh token lấy cặp mới, xem [Xác thực](xac-thuc.md).

## Bước 5: ghi một khoản chi

```bash
curl -H "$AUTH" -X POST localhost:8080/transactions \
  -H "Content-Type: application/json" \
  -d '{"occurred_at":"2026-11-20","amount":-38000,"description":"GRAB*TRIP","counterparty":"GRAB"}'
```

```json
{
  "id": 20,
  "occurred_at": "2026-11-20",
  "amount": -38000,
  "description": "GRAB*TRIP",
  "counterparty": "GRAB",
  "category_id": 3,
  "source": "manual",
  "external_ref": null,
  "user_corrected": false,
  "note": null,
  "splits": []
}
```

Bạn không gửi danh mục, nên API tự chọn: từ khoá `GRAB` đưa giao dịch vào Di chuyển (`category_id` 3). Cách API chọn danh mục được giải thích ở [Khái niệm](khai-niem.md#phân-loại-tự-động).

## Bước 6: nhập một file sao kê

```bash
curl -H "$AUTH" -F "file=@db/seed/sample-statement.csv" localhost:8080/imports
```

```json
{
  "imported": 8,
  "skipped": 0,
  "errors": [
    {"line": 10, "error": "amount \"-1,5\" has a fraction of a đồng"},
    {"line": 12, "error": "date \"31/11/2026\" is not dd/mm/yyyy or yyyy-mm-dd"}
  ]
}
```

File mẫu cố ý có hai dòng lỗi. Dòng hợp lệ vẫn được nhập, dòng lỗi được báo kèm số dòng. Nhập lại cùng file thì 8 dòng đó được tính vào `skipped`, không bị ghi trùng.

## Bước 7: đọc báo cáo

```bash
curl -H "$AUTH" "localhost:8080/stats/monthly?from=2026-10&to=2026-11"
```

```json
[
  {"month": "2026-10", "income": 15000000, "expense": 1277000, "net": 13723000},
  {"month": "2026-11", "income": 30000000, "expense": 3995000, "net": 26005000}
]
```

## Tiếp theo

- Mở <http://localhost:8080>, đăng nhập bằng tài khoản vừa tạo để dùng [giao diện web](giao-dien-web.md).
- Đọc [Tham chiếu API](tham-chieu-api.md) để xem mọi endpoint.
- Thử từng endpoint ngay trên trình duyệt tại <http://localhost:8080/swagger/index.html>: bấm **Authorize**, dán access token, rồi **Try it out**.
