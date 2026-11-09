# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

> Bản gốc mô tả đầy đủ (người dùng, JD, lộ trình) nằm ở `OneDrive\Máy tính\CLAUDE-golangProd.md`. File này là phiên bản dùng trong repo.
> Module path: `github.com/vinhnguyenbese-dev/finance-api` (Go 1.27, Gin v1.12).
> Trạng thái: repo mới tạo ngày 9/11/2026 (Tuần 1). Chưa có code. Các lệnh bên dưới là lệnh **dự kiến** theo stack đã chốt, cần cập nhật khi tooling thực sự được thêm vào.

## Bối cảnh
- `finance-api`: API quản lý chi tiêu cá nhân, tự phân loại khoản chi, thống kê theo tháng/danh mục, đưa ra đề xuất.
- Đây là portfolio để ứng tuyển **Backend Go**. **Hạn chót: 7/12/2026.** Mọi đề xuất phải trả lời được câu hỏi: việc này có giúp kịp hạn không?
- Người dùng có hơn 1 năm C#, **đang học Go**, hay trì hoãn.

## Cách làm việc với người dùng (bắt buộc)
- Trả lời bằng tiếng Việt, ngắn gọn, thẳng. Thuật ngữ kỹ thuật giữ nguyên tiếng Anh.
- **Người dùng tự viết code chính.** Chỉ gợi ý hướng làm và giải thích theo kiểu "C# làm X, Go làm Y". Chỉ viết hộ khi được yêu cầu rõ ràng.
- Review theo chuẩn Go: gofmt, xử lý error, đặt tên, tổ chức package.
- Mỗi buổi: hỏi đang ở tuần mấy, buổi trước làm đến đâu, hôm nay có bao nhiêu thời gian → giao **1 việc khởi động 10 phút** → việc chính kèm checklist "xong khi".
- Phản biện (Why/What/How/Where/When/Who) khi người dùng muốn mở rộng phạm vi.
- Gợi ý commit nhỏ, message rõ ràng.

## Stack (đã chốt, không đổi)
Go + **Gin**, **MySQL**, `database/sql` + **sqlc** (**không dùng GORM**), **golang-migrate**, **Docker Compose** (API + MySQL), AI qua **Ollama local**.

## Lệnh (dự kiến)
```bash
go run ./cmd/api                         # chạy API
go test ./...                            # chạy toàn bộ test
go test ./internal/service -run TestName # chạy 1 test
gofmt -l . ; go vet ./...                # format / lint
sqlc generate                            # sinh code repository từ SQL
migrate -path migrations -database "$DB_URL" up
docker compose up -d
```

## Kiến trúc
```
cmd/api/            main.go: wiring (config → DB → repository → service → handler → router)
internal/handler/   Gin handlers: chỉ parse request + trả response
internal/service/   nghiệp vụ, KHÔNG import Gin
internal/repository code do sqlc sinh
internal/categorizer interface Categorizer + các implementation
internal/importer/  đọc file sao kê CSV/Excel, báo lỗi theo từng dòng
internal/job/       job tổng hợp định kỳ (goroutine + ticker + context) → monthly_summaries
migrations/  db/seed/ (chỉ dữ liệu mẫu)
```
- **`internal/service` không được phụ thuộc Gin** (hay bất kỳ HTTP type nào). Sau 7/12 sẽ có app desktop Wails gọi trực tiếp các service này.
- Phụ thuộc đi theo một chiều: handler → service → repository. Service nhận interface, không nhận struct cụ thể, để test bằng fake.

## Quy tắc dữ liệu
- Tiền: `amount BIGINT` (VND). **Không bao giờ dùng float.**
- `transactions` có `source` (manual/csv/xlsx), `ai_confidence`, `user_corrected`.
- `category_rules`: luật học từ những lần người dùng sửa danh mục (counterparty X → category Y).
- Không đưa dữ liệu tài chính thật vào repo; secrets để trong `.env` (commit `.env.example`).

## Categorizer: chạy theo thứ tự rẻ đến đắt
1. Từ khoá (GRAB → Di chuyển, CIRCLE K → Ăn uống, ...)
2. `category_rules` (đã học từ những lần sửa)
3. LLM qua Ollama: chỉ gọi khi 1 và 2 không có kết quả; trả về danh mục kèm confidence; confidence thấp thì để người dùng chọn.

Bắt buộc có timeout bằng `context` và fallback khi AI lỗi/chậm. Chỉ gửi cho AI phần mô tả cần thiết. Khi chạy trong Docker, API gọi Ollama trên máy host qua `host.docker.internal`.

## Phạm vi
Giai đoạn 1 (đến 6/12): theo lộ trình 4 tuần trong file gốc.
**Không làm các tính năng giai đoạn 2:** MongoDB, OCR ảnh hoá đơn/MoMo, đề xuất bằng AI, Wails desktop/mobile.
