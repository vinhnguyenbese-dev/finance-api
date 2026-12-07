# Vận hành

Cách cấu hình, chạy và phát triển finance-api.

## Biến môi trường

API đọc cấu hình từ biến môi trường; khi chạy ngoài Docker, file `.env` ở thư mục gốc cũng được đọc. `.env` không bao giờ được commit; mẫu nằm ở `.env.example`.

### API

| Biến | Bắt buộc | Mặc định | Ý nghĩa |
|---|---|---|---|
| `DB_DSN` | có | | DSN của MySQL, phải có `?parseTime=true`. Compose tự dựng từ các biến `MYSQL_*` |
| `JWT_SECRET` | có | | Khoá ký access token, ít nhất 32 byte. Tạo bằng `openssl rand -hex 32` |
| `PORT` | không | `8080` | Cổng API lắng nghe |
| `ACCESS_TOKEN_TTL` | không | `15m` | Thời hạn access token |
| `REFRESH_TOKEN_TTL` | không | `720h` | Thời hạn refresh token, phải dài hơn `ACCESS_TOKEN_TTL` |
| `SUMMARY_INTERVAL` | không | `1h` | Chu kỳ job tổng hợp tháng |

Thời hạn viết theo cú pháp của Go: `90s`, `15m`, `720h`. Thiếu biến bắt buộc hoặc giá trị sai thì API dừng ngay khi khởi động, kèm thông báo nói rõ biến nào.

### Docker Compose

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `MYSQL_DATABASE`, `MYSQL_USER`, `MYSQL_PASSWORD`, `MYSQL_ROOT_PASSWORD` | | Tài khoản MySQL tạo lần đầu |
| `MYSQL_PORT` | `3306` | Cổng MySQL mở ra máy host |
| `API_PORT` | `8080` | Cổng API mở ra máy host |

Cả hai cổng chỉ mở trên `127.0.0.1`, không mở ra mạng LAN.

### Gmail

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `GMAIL_TOKEN_FILE` | | Bật đồng bộ Gmail. Để trống thì tắt |
| `GMAIL_CREDENTIALS_FILE` | | OAuth client của Google Cloud |
| `GMAIL_SENDER` | | Địa chỉ gửi email biên lai của ngân hàng |
| `GMAIL_FIRST_QUERY` | `from:<sender> newer_than:3d` | Câu tìm kiếm cho lần đồng bộ đầu tiên |
| `GMAIL_SYNC_INTERVAL` | `10m` | Chu kỳ hỏi Gmail |
| `GMAIL_PUBSUB_TOPIC` | | Bật push; dạng `projects/<id>/topics/<tên>` |
| `GMAIL_PUSH_AUDIENCE` | | Audience của token Pub/Sub gửi kèm |
| `GMAIL_PUSH_SERVICE_ACCOUNT` | | Service account Pub/Sub dùng để ký |

Cấu hình thiếu một nửa (ví dụ có `GMAIL_PUBSUB_TOPIC` mà thiếu `GMAIL_PUSH_AUDIENCE`) là lỗi khởi động, không âm thầm tắt tính năng.

## Chạy bằng Docker Compose

```bash
docker compose up -d --build     # MySQL → migrate → API
docker compose logs -f api       # log JSON của API
docker compose down              # dừng; dữ liệu nằm trong volume mysql-data
```

Container `migrate` chạy `migrate up` một lần rồi thoát; API chỉ khởi động khi migration thành công. Image API là binary tĩnh trên distroless, chạy bằng user `nonroot`.

## Chạy trên máy host

```bash
docker compose up -d mysql
migrate -path migrations -database "mysql://<DB_DSN>&multiStatements=true" up
go run ./cmd/api
```

## Migration và seed

- Schema nằm trong `migrations/`, chạy bằng golang-migrate. Mỗi file `up` có một file `down` tương ứng.
- Seed (`db/seed/seed.sql`) gồm danh mục và giao dịch giả, nạp tay theo lệnh ở [Bắt đầu nhanh](bat-dau-nhanh.md#bước-2-nạp-danh-mục-và-dữ-liệu-mẫu). Chạy lại seed không tạo trùng.
- Không đưa dữ liệu tài chính thật vào repo.

## Tài khoản

```bash
go run ./cmd/create-user -username <tên>
```

Lệnh hỏi mật khẩu hai lần, không hiện ra màn hình. Tên đã có thì đổi mật khẩu và thu hồi mọi refresh token của tài khoản đó.

## Gmail

Mỗi lần chuyển khoản, ngân hàng gửi một email biên lai. Khi bật đồng bộ, API đọc các email đó và ghi mỗi lần chuyển thành một khoản chi. Thu nhập vẫn lấy từ file sao kê.

1. Trên Google Cloud: tạo project, bật Gmail API, cấu hình OAuth consent screen (External, Testing, thêm Gmail của bạn làm test user), tạo OAuth client loại **Desktop app**. Lưu file JSON thành `secrets/credentials.json` (thư mục `secrets/` đã có trong `.gitignore`).
2. Trong `.env`: đặt `GMAIL_TOKEN_FILE=secrets/token.json` và `GMAIL_SENDER` là địa chỉ gửi email biên lai.
3. Chạy `go run ./cmd/gmail-auth`, mở URL được in ra, cho phép quyền chỉ đọc. Token được lưu vào `secrets/token.json`. Khi OAuth app còn ở chế độ Testing, Google cho token hết hạn sau 7 ngày, cần chạy lại lệnh này.
4. `docker compose up -d --build`. Đồng bộ chạy khi khởi động và sau mỗi `GMAIL_SYNC_INTERVAL`.

API lưu `historyId` của Gmail trong bảng `gmail_sync` và chỉ hỏi những email mới hơn, nên không tải lại. Một lần chuyển đã có, từ lần đồng bộ trước hay từ sao kê, bị bỏ qua nhờ số lệnh (`bank_ref`, duy nhất trên mọi nguồn).

### Push qua Pub/Sub (tuỳ chọn, cần URL HTTPS công khai)

Với push, Gmail báo cho API qua Pub/Sub trong vài giây, còn đồng bộ định kỳ chỉ còn là lưới an toàn (có thể đặt `GMAIL_SYNC_INTERVAL=1h`).

```bash
gcloud services enable gmail.googleapis.com pubsub.googleapis.com
gcloud pubsub topics create gmail-receipts
# Gmail publish bằng service account này của Google; thiếu quyền thì users.watch trả 403.
gcloud pubsub topics add-iam-policy-binding gmail-receipts \
  --member=serviceAccount:gmail-api-push@system.gserviceaccount.com --role=roles/pubsub.publisher
# Service account mà Pub/Sub dùng để ký request push.
gcloud iam service-accounts create gmail-push
gcloud pubsub subscriptions create gmail-receipts-push --topic=gmail-receipts \
  --push-endpoint=https://<host>/gmail/push \
  --push-auth-service-account=gmail-push@<project>.iam.gserviceaccount.com \
  --push-auth-token-audience=<audience>
```

Sau đó đặt `GMAIL_PUBSUB_TOPIC=projects/<project>/topics/gmail-receipts`, `GMAIL_PUSH_AUDIENCE=<audience>` và `GMAIL_PUSH_SERVICE_ACCOUNT=gmail-push@<project>.iam.gserviceaccount.com`. API gia hạn watch mỗi ngày (một watch sống 7 ngày) và chỉ nhận push có token do Google ký, đúng audience, đúng service account. Project tạo trước tháng 4/2021 có thể cần thêm quyền `roles/iam.serviceAccountTokenCreator` cho Pub/Sub service agent trên account đó.

## Phát triển

```bash
go test ./...                            # unit test, không cần database
go test ./internal/service -run TestName # chạy một test
gofmt -l . ; go vet ./...                # format và lint
sqlc generate                            # sau khi sửa db/query hoặc migrations
swag init -g cmd/api/main.go -o docs     # sau khi sửa annotation của handler
```

- CI (GitHub Actions) chạy `gofmt`, `go vet`, `go test -race` và `go build` cho mỗi push và pull request. CI không kiểm tra code sinh bởi sqlc, nên chạy `sqlc diff` trước khi commit khi có sửa SQL.
- Cài `swag` CLI đúng phiên bản của `github.com/swaggo/swag` trong `go.mod` (`go install github.com/swaggo/swag/cmd/swag@v1.16.6`). CLI mới hơn sinh code mà thư viện cũ không biên dịch được.
- `docs/docs.go`, `docs/swagger.json`, `docs/swagger.yaml` do swag sinh, không sửa tay. Code trong `internal/repository` do sqlc sinh, trừ `tx.go` và `errors.go`.
- Log là JSON (`log/slog`). Lỗi 500 được ghi kèm method và route; client chỉ thấy `internal error`.
