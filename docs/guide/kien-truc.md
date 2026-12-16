# Kiến trúc và quyết định thiết kế

## Sơ đồ

```mermaid
flowchart LR
    client[HTTP client] --> handler
    browser[Trình duyệt] --> handler
    subgraph api[cmd/api: wiring + graceful shutdown]
      handler[internal/handler<br/>Gin: parse request, map lỗi] --> service
      service[internal/service<br/>nghiệp vụ, không có HTTP] --> repo[internal/repository<br/>sinh bởi sqlc]
      service --> importer[internal/importer<br/>dòng CSV / XLSX]
      service --> cat[internal/categorizer<br/>tag → luật → từ khoá]
      job[internal/job<br/>ticker + context] --> service
      service --> gmail[internal/gmail<br/>Gmail API, chỉ đọc]
    end
    repo --> mysql[(MySQL)]
```

- Phụ thuộc đi một chiều: handler → service → repository.
- Mỗi bên dùng tự khai báo interface nhỏ mà nó cần (`service.TransactionRepo`, `service.DebtRepo`, `handler.TransactionService`, ...). `*repository.Queries` do sqlc sinh thoả mãn chúng trực tiếp; test truyền fake trong bộ nhớ.
- `internal/service` không import Gin hay bất kỳ kiểu HTTP nào, để sau này một app desktop gọi thẳng cùng các service.
- JSON API và giao diện web dùng chung service và chung một hàm ánh xạ lỗi sang mã HTTP (`errorStatus`).

## Cơ sở dữ liệu

| Bảng | Nội dung |
|---|---|
| `categories` | Danh mục, mã và nhóm ngân sách |
| `transactions` | Giao dịch; `UNIQUE (source, external_ref)` và `bank_ref` duy nhất để chống nhập trùng |
| `transaction_splits` | Phần tách của giao dịch sang danh mục khác |
| `transaction_lines` (view) | Mỗi giao dịch thành các dòng theo danh mục: phần còn lại, cộng mỗi phần tách một dòng |
| `category_rules` | Luật đã học: bên gửi hoặc nhận → danh mục |
| `monthly_summaries` | Tổng thu, chi theo tháng, do job dựng lại |
| `debts`, `debt_payments` | Sổ nợ: khoản vay và các lần trả |
| `investment_funds`, `investment_deposits` | Nguồn đầu tư và các khoản nạp |
| `users`, `refresh_tokens` | Tài khoản và refresh token (lưu hash) |
| `gmail_sync` | `historyId` của lần đồng bộ Gmail gần nhất |

## Quyết định thiết kế

**Tiền là `BIGINT` VND, không bao giờ là float.** Số tiền được đọc từ chuỗi như `1.250.000`, `-1,250,000` hay `(45,000)` thẳng vào `int64`. Phần trăm trong báo cáo được làm tròn trên số nguyên, chỉ thành float khi hiển thị.

**sqlc thay vì ORM.** Câu truy vấn là SQL thuần trong `db/query/`. sqlc biến chúng thành method Go có kiểu lúc build, nên sai tên cột thì lỗi ở `sqlc generate` chứ không phải lúc chạy, và không có reflection. Các báo cáo là `GROUP BY` / `SUM`, vốn dễ đọc hơn khi viết bằng SQL.

**Schema thuộc về migration.** `migrations/` chạy bằng golang-migrate, mỗi `up` có `down`. Seed tách riêng ở `db/seed/` và chỉ là dữ liệu giả.

**Đăng nhập: JWT ngắn hạn, refresh token thu hồi được.** Access token là JWT HS256, kiểm tra không cần database, nên chỉ sống 15 phút. Refresh token là 256 bit ngẫu nhiên, lưu dưới dạng hash SHA-256; mỗi lần làm mới, token cũ bị thu hồi và cặp mới được cấp. Token đã thu hồi mà quay lại (bị chép hay bị lộ) thì mọi phiên bị đăng xuất. Mật khẩu băm bằng bcrypt cost 12; tên không tồn tại mất cùng thời gian với sai mật khẩu.

**Phân loại là một chuỗi.** Một `Chain` các `Categorizer` dừng ở câu trả lời đầu tiên: tag trong nội dung chuyển khoản, luật đã học, rồi danh sách từ khoá có thứ tự. Luật đứng trước từ khoá: khi người dùng đã chuyển "GRAB FOOD" sang Ăn ngoài, từ khoá chung `GRAB → Di chuyển` không được thắng nữa. Tag đứng trước luật vì tag được chọn cho từng giao dịch.

**Chuyển tiền giữa tài khoản của chính mình không phải thu hay chi.** Nếu không, chuyển từ ngân hàng sang ví điện tử rồi chuyển về sẽ bị tính một lần chi, một lần thu. Các dòng đó vào danh mục `internal` và các câu báo cáo bỏ qua nó. Không từ khoá nào gán danh mục này, vì đoán sai sẽ giấu một khoản chi thật. SQL giữ dòng chưa phân loại bằng `c.id IS NULL OR c.code <> 'internal'`: với mã NULL, phép so sánh cho kết quả unknown chứ không phải true, và `WHERE` sẽ loại dòng đó.

**Học luật là nguyên tử.** Sửa danh mục cập nhật giao dịch và upsert luật trong cùng một database transaction.

**Một lần chuyển, nhiều mục đích.** 3.000.000 gửi cho người thân có thể là 2.000.000 phụ giúp hằng tháng (thiết yếu) và 1.000.000 trả nợ. Các phần nằm trong `transaction_splits`; giao dịch giữ nguyên số tiền, mã tham chiếu và danh mục (danh mục đó giữ phần còn lại). Báo cáo đọc view `transaction_lines`, nên mỗi phần được tính vào đúng danh mục, và nhập lại sao kê vẫn tìm thấy dòng gốc. Tách không tạo luật học.

**Sổ nợ gắn với giao dịch, nhưng không bắt buộc.** Lần trả gắn giao dịch khoá dòng giao dịch trước, rồi dòng khoản vay, để hai request song song không cùng dùng một phần tiền. Lần trả ghi tay có `transaction_id` NULL; MySQL coi các NULL là khác nhau trong khoá UNIQUE, nên một khoản vay nhận được nhiều lần trả tay. Nguồn đầu tư dùng cùng cách: khoản nạp khoá giao dịch rồi tới nguồn, theo cùng thứ tự, và dropdown giao dịch dùng chung với trang Nợ.

**Nhập sao kê không bao giờ hỏng vì một dòng.** Importer tự tìm dòng tiêu đề, nhận cột số tiền có dấu hoặc cặp ghi nợ / ghi có, bỏ BOM UTF-8 của Excel, và báo lỗi theo từng dòng. CSV và XLSX dùng chung bộ đọc dòng. Khi file không có cột bên gửi hoặc nhận (file xuất của Vietcombank), bên kia của giao dịch được đọc từ câu của ngân hàng `CT tu <tài khoản> <người gửi> toi <tài khoản> <người nhận> tai <ngân hàng>`, để luật đã học (theo bên gửi hoặc nhận) vẫn dùng được.

**Đồng bộ Gmail tiếp tục, không quét lại.** `historyId` đã lưu chỉ tiến lên khi mọi email mới đều đã xử lý: lỗi mạng hay database giữ nguyên nó, lần sau đọc lại đúng các email đó và bản trùng bị bỏ nhờ số lệnh. Thông báo push chỉ đánh thức một goroutine qua channel dung lượng 1, nên một loạt thông báo thành một lần đồng bộ; một mutex giữ cho đồng bộ định kỳ và push không chạy cùng lúc.

**Job nền không rò rỉ.** `monthly_summaries` được dựng lại bởi một goroutine chạy theo `time.Ticker` và dừng bằng cùng `context` tín hiệu với server. Tính lại một tháng là xoá rồi chèn trong một transaction, nên chạy hai lần không nhân đôi số.

**Tắt êm.** Nhận SIGTERM, server chờ các request đang chạy, job dừng, rồi database mới đóng.

**Image nhỏ.** Dockerfile nhiều stage, binary tĩnh (`CGO_ENABLED=0`) trên distroless, khoảng 54 MB (Swagger UI chiếm khoảng 14 MB).

**Giao diện web không cần frontend stack.** `/ui` được render bằng `html/template` từ cùng các service, template nhúng vào binary bằng `go:embed`. `html/template` tự escape nội dung lấy từ sao kê, form dùng post/redirect/get, form gửi từ trang khác bị chặn bằng `http.CrossOriginProtection`. Dropdown chọn giao dịch trên trang Nợ chỉ dùng CSS (`<details>`, radio và `:has()`).

**Tài liệu API sinh từ annotation.** Handler của Gin đều là `func(*gin.Context)`, không có kiểu request/response để reflect. `swag` đọc comment `@Param` / `@Success` trên handler và sinh spec OpenAPI vào `docs/`, được commit như code của sqlc.

## Ngoài phạm vi

Các việc sau được để lại có chủ đích:

- Đề xuất chi tiêu dựa trên luật.
- Đọc ảnh hoá đơn, ảnh chụp MoMo (OCR).
- App desktop và mobile bằng Wails, dùng lại `internal/service`.
- Integration test với testcontainers.
- Phân loại bằng AI: bước phân loại bằng Ollama đã được thêm ở T14 rồi gỡ ở T27 (30/11/2026), không thêm lại.
