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
- Mỗi buổi: hỏi đang ở tuần mấy, buổi trước làm đến đâu, hôm nay có bao nhiêu thời gian → giao **1 việc khởi động 10 phút** → việc chính kèm checklist "xong khi". Đây là ngoại lệ của quy tắc chung "chỉ hỏi lại khi mơ hồ".
- Phản biện (Why/What/How/Where/When/Who) khi người dùng muốn mở rộng phạm vi.
- Gợi ý commit nhỏ, message rõ ràng.

## Quy tắc trả lời riêng cho repo này
Quy tắc chung (cách trả lời, lập luận, soạn thư) nằm ở `~/.claude/CLAUDE.md`. Các điểm dưới đây bổ sung cho repo này:
- Khái niệm Go mới: giải thích bằng đối chiếu C# trước, rồi mới đi sâu.
- Chủ đề hay bị hỏi khi phỏng vấn Backend Go (goroutine, channel, interface, error handling, `context`, ...): thêm 1 ghi chú ngắn về cơ chế bên dưới.
- Go 1.27 và Gin 1.12 có thể mới hơn kiến thức của Claude. Khi nói về API của các bản này, ghi rõ mức độ chắc chắn và kiểm chứng bằng `go doc` hoặc source trong module cache trước khi khẳng định.
- Không steelman lại các lựa chọn trong mục Stack (GORM, ORM khác, framework khác) trừ khi có bằng chứng lựa chọn hiện tại sai.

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
- Không thêm hàm hoặc helper mới nếu đã có hàm/helper làm việc đó trong code. Tìm trước (grep, gopls "Find References"), có rồi thì dùng lại hoặc mở rộng. Ngoại lệ: nếu dùng lại buộc phải đảo chiều phụ thuộc (ví dụ `internal/service` import từ `internal/handler` hoặc Gin) thì copy vài dòng là đúng ("A little copying is better than a little dependency"). Khi review code của người dùng, chỉ ra chỗ viết lại helper đã có.

## Quy tắc dữ liệu
- Tiền: `amount BIGINT` (VND). **Không bao giờ dùng float.**
- `transactions` có `source` (manual/csv/xlsx), `ai_confidence`, `user_corrected`.
- `category_rules`: luật học từ những lần người dùng sửa danh mục (counterparty X → category Y).
- Danh mục `internal` (Chuyển nội bộ, tiền chuyển giữa các tài khoản của chính mình) không phải thu cũng không phải chi: 3 câu trong `db/query/stats.sql` bỏ qua nó, trang Giao dịch không cộng nó vào tổng. Chỉ tag `nb`, luật đã học hoặc người dùng gán danh mục này; không dùng từ khoá hay AI, vì đoán sai sẽ giấu một khoản chi thật (quyết định ở T26).
- Không đưa dữ liệu tài chính thật vào repo; secrets để trong `.env` (commit `.env.example`).

## Categorizer: chạy theo thứ tự rẻ đến đắt
1. Tag người dùng tự ghi trong nội dung chuyển khoản (`fd` → food, `mv` → move, ..., danh sách `DefaultTags`). Đứng **trước** `category_rules` (quyết định ngày 29/11/2026): tag được chọn cho từng giao dịch, còn luật học theo cả counterparty, nên khi cùng một người lúc ghi `fd`, lúc ghi `mv` thì tag phải thắng.
2. `category_rules` (đã học từ những lần sửa). Đứng **trước** từ khoá (quyết định ở T09): nếu người dùng đã sửa "GRAB FOOD" sang Ăn uống thì luật đã học phải thắng từ khoá mặc định `GRAB`; để từ khoá trước thì luật không bao giờ được dùng.
3. Từ khoá (GRAB → Di chuyển, CIRCLE K → Ăn uống, ...)
4. LLM qua Ollama: chỉ gọi khi 1, 2 và 3 không có kết quả; trả về danh mục kèm confidence; confidence thấp thì để người dùng chọn. Hiện đang tắt (`OLLAMA_URL` để trống trong `.env`).

Bắt buộc có timeout bằng `context` và fallback khi AI lỗi/chậm. Chỉ gửi cho AI phần mô tả cần thiết. Khi chạy trong Docker, API gọi Ollama trên máy host qua `host.docker.internal`.

## Phạm vi
Giai đoạn 1 (đến 6/12): theo lộ trình 4 tuần trong file gốc.
**Không làm các tính năng giai đoạn 2:** MongoDB, OCR ảnh hoá đơn/MoMo, đề xuất bằng AI, Wails desktop/mobile.
