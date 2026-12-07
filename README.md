# finance-api

[![CI](https://github.com/vinhnguyenbese-dev/finance-api/actions/workflows/ci.yml/badge.svg)](https://github.com/vinhnguyenbese-dev/finance-api/actions/workflows/ci.yml)

API quản lý chi tiêu cá nhân viết bằng Go. API nhập sao kê ngân hàng (CSV, Excel) và biên lai chuyển khoản từ Gmail, tự phân loại từng giao dịch, học từ những lần bạn sửa, theo dõi các khoản nợ, rồi báo cáo thu chi theo tháng, theo danh mục và theo quy tắc 50/30/20.

**Stack:** Go 1.27 · Gin · MySQL 8.4 · `database/sql` + sqlc · golang-migrate · Docker Compose · GitHub Actions

## Chạy thử trong 3 lệnh

Cần Docker.

```bash
cp .env.example .env                          # rồi điền JWT_SECRET (.env.example có hướng dẫn tạo)
docker compose up -d --build                  # MySQL, migration, rồi API
go run ./cmd/create-user -username <tên>      # hỏi mật khẩu hai lần, không hiện ra màn hình
```

Mở <http://localhost:8080> và đăng nhập. Tài liệu API tương tác có ở <http://localhost:8080/swagger/index.html>.

## Tài liệu

Tài liệu cho developer nằm trong [docs/guide](docs/guide/README.md), viết theo cách của các bộ developer docs như Etsy Open API: hướng dẫn bắt đầu, các khái niệm, rồi tham chiếu từng endpoint.

| Trang | Nội dung |
|---|---|
| [Bắt đầu nhanh](docs/guide/bat-dau-nhanh.md) | Chạy API, tạo tài khoản, gọi request đầu tiên trong 5 phút |
| [Xác thực](docs/guide/xac-thuc.md) | Access token, refresh token, đăng xuất, cookie của trang web |
| [Quy ước request](docs/guide/quy-uoc-request.md) | Định dạng tiền, ngày, tháng; cấu trúc lỗi và mã trạng thái |
| [Khái niệm](docs/guide/khai-niem.md) | Giao dịch, danh mục, phân loại tự động, phần tách, chuyển nội bộ, nhập sao kê, sổ nợ, 50/30/20 |
| [Tham chiếu API](docs/guide/tham-chieu-api.md) | Từng endpoint: tham số, body, response mẫu, lỗi |
| [Giao diện web](docs/guide/giao-dien-web.md) | Các trang dưới `/ui`: Tổng quan, Giao dịch, Nhập dữ liệu, Nợ |
| [Vận hành](docs/guide/van-hanh.md) | Biến môi trường, migration, Gmail sync, lệnh khi phát triển |
| [Kiến trúc và quyết định thiết kế](docs/guide/kien-truc.md) | Cấu trúc package, luồng phụ thuộc, lý do của từng lựa chọn |
| [Nhật ký thay đổi](docs/guide/nhat-ky-thay-doi.md) | Thay đổi của API theo thời gian |

## Cấu trúc thư mục

```
cmd/api/              main: config → DB → repository → service → handler → router, shutdown
cmd/create-user/      tạo hoặc đổi mật khẩu tài khoản
cmd/gmail-auth/       đăng nhập Gmail một lần, lưu OAuth token
internal/config       đọc cấu hình từ biến môi trường
internal/handler      Gin handler (JSON API và các trang /ui), ánh xạ lỗi sang status
internal/service      nghiệp vụ: giao dịch, nhập sao kê, thống kê, nợ, đăng nhập
internal/repository   code do sqlc sinh (+ tx.go, errors.go viết tay)
internal/categorizer  interface Categorizer: tag → luật đã học → từ khoá
internal/importer     đọc CSV / XLSX, số tiền và ngày
internal/job          job định kỳ: tổng hợp tháng, Gmail sync, gia hạn watch
internal/gmail        Gmail API client (chỉ đọc), kiểm tra token của push
db/query/             SQL cho sqlc     migrations/   schema     db/seed/   dữ liệu giả
docs/                 OpenAPI spec do swag sinh, và docs/guide (tài liệu này)
```

## Phát triển

```bash
go test ./...                            # unit test, không cần database
gofmt -l . ; go vet ./...                # format và lint (CI chạy thêm -race)
sqlc generate                            # sau khi sửa db/query hoặc migrations
swag init -g cmd/api/main.go -o docs     # sau khi sửa annotation của handler
```

Chi tiết ở trang [Vận hành](docs/guide/van-hanh.md).
