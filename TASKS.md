# Task — finance-api (9/11 → 7/12/2026)

Học Go bằng cách làm chính app này. Không có bài tập riêng: mỗi task là một mẩu thật của `finance-api`, kèm đúng phần Go cần học để làm nó.

## Cách dùng

- Làm **theo thứ tự**. Task sau dùng kết quả của task trước.
- Mỗi buổi:
  1. **Khởi động 10 phút:** đọc mục **Học** của task đang làm.
  2. Làm theo mục **Làm**: bạn tự viết code.
  3. Tick hết **Xong khi** → commit theo message gợi ý.
- Bí quá 20 phút thì hỏi Claude để lấy gợi ý hướng làm, đừng đọc thêm tài liệu.
- Ước lượng đã gồm thời gian học, tính cho người mới học Go. Tổng khoảng **57 giờ ≈ 2 giờ/ngày**.
- Trễ quá 2 ngày so với kế hoạch tuần: cắt task có nhãn *(có thể cắt)* trước. **Không** kéo dài quá 6/12.

| Tuần | Ngày | Task | Giờ | Cuối tuần có được |
|---|---|---|---|---|
| 1 | 9–15/11 | T01–T05 | 13 | API chạy, có MySQL, schema, repository do sqlc sinh |
| 2 | 16–22/11 | T06–T09 | 14 | API giao dịch, tự phân loại bằng keyword + rule đã học |
| 3 | 23–29/11 | T10–T13 | 15 | Import sao kê CSV/XLSX, thống kê, job tổng hợp |
| 4 | 30/11–6/12 | T14–T18 | 15 | Phân loại bằng Ollama, Docker đủ stack, CI, README |
| — | 7/12 | — | — | **Hạn chót.** Chỉ sửa lỗi, không thêm tính năng |

## Tài liệu dùng chung

- Tour of Go: https://go.dev/tour
- Go by Example: https://gobyexample.com
- Tutorial Gin: https://go.dev/doc/tutorial/web-service-gin
- Tutorial database (dùng MySQL): https://go.dev/doc/tutorial/database-access
- sqlc + MySQL: https://docs.sqlc.dev/en/latest/tutorials/getting-started-mysql.html

---

## Tuần 1 (9–15/11): API chạy được, có DB và schema

### T01 · `cmd/api/main.go` + `GET /health` (~2h)

**Học:** Tour "Packages, variables, and functions". Tutorial Gin, phần tạo route đầu tiên.

**C# ↔ Go:** `Program.cs` + `app.MapGet` ↔ `func main()` + `gin.Default()` + `r.GET`. `app.Run()` ném exception ↔ `r.Run()` trả `error`, bạn phải tự kiểm tra.

**Làm:**
- `package main`, tạo router Gin, route `/health` trả JSON `{"status":"ok"}`.
- Xử lý error trả về từ `r.Run` (log rồi thoát), không bỏ qua.
- Chạy `go mod tidy` **sau khi** đã import Gin.

**Xong khi:**
- [ ] `go run ./cmd/api` chạy được, `curl.exe http://localhost:8080/health` trả 200 + JSON
- [ ] Trong `go.mod`, Gin không còn `// indirect`
- [ ] `gofmt -l .` không in gì, `go vet ./...` sạch
- [ ] VS Code: hover vào hàm thấy tooltip, lưu file thì tự format

**Commit:** `feat: add health endpoint`

### T02 · Config từ env + `.env.example` (~2h)

**Học:** Tour "Flow control statements" (`if` có câu lệnh ngắn), "Structs". Go by Example: *Environment Variables*, *Errors*.

**C# ↔ Go:** `IConfiguration` / `appsettings.json` ↔ struct `Config` tự đọc bằng `os.Getenv` / `os.LookupEnv`. Tên viết hoa chữ đầu = exported (≈ `public`).

**Làm:**
- Package `internal/config`: struct `Config` (port, DSN của DB, URL Ollama, …) và hàm `Load` trả `(Config, error)`. Thiếu biến bắt buộc thì trả error.
- `main.go` gọi `Load` đầu tiên.
- `.env.example` liệt kê đủ biến, chỉ dùng giá trị giả.
- Go không tự đọc file `.env`. Chọn 1 cách: set env trong terminal/Compose, hoặc dùng `github.com/joho/godotenv`. Ghi lý do vào commit message.

**Xong khi:**
- [ ] Đổi `PORT` → server chạy ở port mới
- [ ] Thiếu biến bắt buộc → app thoát, thông báo nói rõ thiếu biến nào
- [ ] `.env.example` đã commit, `git status` không hiện `.env`

**Commit:** `feat: load config from env`

### T03 · MySQL bằng Docker Compose + kết nối từ API (~3h)

**Học:** Tutorial database, phần mở kết nối. Go by Example: *Defer*, *Context* (chỉ cần `WithTimeout`).

**C# ↔ Go:** `AddDbContext(...)` ↔ `sql.Open("mysql", dsn)` trong `main`. `using` / `Dispose` ↔ `defer db.Close()`. `CancellationToken` ↔ `context.Context`.

**Làm:**
- `docker-compose.yml` lúc này chỉ có MySQL 8: volume, port, healthcheck. Mật khẩu lấy từ `.env`.
- Driver `github.com/go-sql-driver/mysql`, import kiểu blank `_`. DSN cần `parseTime=true`.
- `sql.Open` chưa kết nối thật → gọi `PingContext` có timeout.
- `/health` trả thêm trạng thái DB: ping lỗi thì trả 503.

**Xong khi:**
- [ ] `docker compose up -d` → MySQL ở trạng thái healthy
- [ ] `/health` trả 200 khi DB chạy, 503 sau `docker compose stop`
- [ ] Không có mật khẩu nào viết cứng trong code hay compose

**Commit:** `feat: connect to MySQL via docker compose`

### T04 · Migration đầu tiên + seed (~3h)

**Học:** README của golang-migrate (phần CLI, MySQL). Phần này chủ yếu là SQL, bạn đã biết.

**C# ↔ Go:** EF migrations sinh từ model C# ↔ tự viết `up.sql` / `down.sql`. Schema SQL là nguồn gốc, sqlc đọc nó ở T05.

**Làm:**
- Cài CLI: `go install -tags 'mysql' github.com/golang-migrate/migrate/v4/cmd/migrate@latest`
- `migrations/000001_init.up.sql` + `.down.sql` gồm `categories`, `transactions`, `category_rules`. Theo CLAUDE.md:
  - `transactions.amount BIGINT NOT NULL` (VND), `source` (manual/csv/xlsx), `ai_confidence` (gợi ý `TINYINT` 0–100), `user_corrected`, `category_id` cho phép NULL (chưa phân loại).
  - `category_rules`: counterparty → category, unique theo counterparty.
- Tự quyết: khoản chi lưu số âm, hay thêm cột thu/chi? Ghi lý do vào commit message.
- `db/seed/`: danh mục mẫu (Ăn uống, Di chuyển, …) và vài giao dịch **giả**.

**Xong khi:**
- [ ] `migrate up` → `down` → `up` đều chạy sạch
- [ ] Mọi cột tiền là `BIGINT`
- [ ] Seed chạy được, toàn dữ liệu giả

**Commit:** `feat: add initial schema migration`

### T05 · sqlc: query cho categories & transactions (~3h)

**Học:** Tutorial sqlc + MySQL. Tour "Pointers". Đọc code sqlc sinh ra: struct, method, tham số đầu tiên luôn là `context.Context`.

**C# ↔ Go:** `DbContext` + LINQ ↔ bạn viết SQL có comment `-- name: X :one` / `:many` / `:exec`, sqlc sinh method type-safe. `int?` ↔ `sql.NullInt64`.

**Làm:**
- `sqlc.yaml`: engine mysql, schema = `migrations/`, queries ở thư mục riêng (vd `db/query/`), output = `internal/repository`.
- Cài sqlc: trên Windows `go install` có thể lỗi vì cần CGO → tải file `.exe` ở trang release GitHub, hoặc chạy qua Docker image `sqlc/sqlc`.
- Query: tạo giao dịch, lấy theo id, liệt kê theo khoảng ngày, đổi danh mục, liệt kê danh mục.
- Không sửa tay code do sqlc sinh ra.

**Xong khi:**
- [ ] `sqlc generate` không lỗi, `go build ./...` qua
- [ ] Tự giải thích được: vì sao method nào cũng nhận `ctx` đầu tiên, và khi nào sqlc dùng `sql.NullInt64`
- [ ] Commit cả SQL lẫn code sinh ra, để người clone về build được ngay

**Commit:** `feat: generate repository with sqlc`

---

## Tuần 2 (16–22/11): Giao dịch + tự phân loại

### T06 · Service giao dịch + unit test bằng fake (~4h)

**Học:** Tour "Methods and interfaces" (tới hết phần Errors). Go by Example: *Interfaces*, *Errors*, *Custom Errors*, *Testing and Benchmarking*.

**C# ↔ Go:**
- Constructor injection `TransactionService(ITransactionRepo repo)` ↔ struct có field kiểu interface + hàm `NewTransactionService(...)`.
- Interface khai báo **trong package service**, chỉ gồm các method service thật sự cần.
- Moq ↔ fake struct tự viết. xUnit `[Theory]` ↔ table-driven test.

**Làm:**
- `internal/service`: tạo giao dịch (validate: amount ≠ 0, ngày hợp lệ), liệt kê theo tháng.
- Error nghiệp vụ dạng sentinel (`ErrNotFound`, `ErrInvalidAmount`, …). Lỗi DB thì bọc bằng `fmt.Errorf("...: %w", err)`.
- **Không import Gin** hay bất kỳ type HTTP nào.
- Test: fake repository trong file `_test.go`, viết dạng table-driven.

**Xong khi:**
- [ ] `go test ./internal/service` pass, có cả case lỗi
- [ ] Test kiểm tra error bằng `errors.Is`
- [ ] `go list -deps ./internal/service` không có `gin-gonic`

**Commit:** `feat: add transaction service`

### T07 · Handler + route giao dịch (~4h)

**Học:** Tutorial Gin, phần POST và binding. Go by Example: *JSON*, *Time Formatting / Parsing*.

**C# ↔ Go:**
- `[FromBody] Dto` + DataAnnotations ↔ struct tag `json:"..." binding:"required"` + `c.ShouldBindJSON`.
- Exception filter ↔ một hàm duy nhất đổi error → HTTP status, dùng `errors.Is`.
- `DateTime.ParseExact(s, "yyyy-MM")` ↔ `time.Parse("2006-01", s)`: layout là một ngày mẫu cố định, không phải ký hiệu.

**Làm:**
- `internal/handler`: `POST /transactions`, `GET /transactions?month=2026-11`, `PATCH /transactions/:id/category`.
- Handler chỉ parse request, gọi service, trả response. Không để lộ lỗi DB ra client.
- Wiring trong `main.go`: repository → service → handler → router.
- Test 1–2 handler bằng `net/http/httptest` + fake service.

**Xong khi:**
- [ ] Tạo / xem / đổi danh mục giao dịch được bằng `curl.exe` hoặc Postman
- [ ] JSON sai → 400 kèm message dễ hiểu. Id không tồn tại → 404
- [ ] `go test ./...` pass

**Commit:** `feat: add transaction endpoints`

### T08 · Categorizer bước 1: từ khoá (~2h)

**Học:** Tour "Maps", "Range". Go by Example: *String Functions*, *Maps*, *Slices*.

**C# ↔ Go:** `Dictionary<string,string>` ↔ `map[string]string`. **Bẫy:** duyệt map trong Go không có thứ tự cố định, nên nếu nhiều từ khoá cùng khớp, kết quả có thể khác nhau giữa các lần chạy → dùng slice để giữ thứ tự ưu tiên.

**Làm:**
- `internal/categorizer`: interface `Categorizer` (đầu vào: mô tả + counterparty; đầu ra: danh mục, confidence, có kết quả hay không).
- `KeywordCategorizer`: GRAB → Di chuyển, CIRCLE K → Ăn uống, …
- Service gọi categorizer khi giao dịch mới chưa có danh mục.

**Xong khi:**
- [ ] Table test ≥ 8 case: khớp, không khớp, hoa/thường, tiếng Việt có dấu
- [ ] POST giao dịch "GRAB*TRIP" không kèm danh mục → được lưu vào Di chuyển

**Commit:** `feat: add keyword categorizer`

### T09 · Categorizer bước 2: học từ lần sửa (`category_rules`) + chain (~4h)

**Học:** https://go.dev/doc/database/execute-transactions. Tour "Interfaces are implemented implicitly".

**C# ↔ Go:**
- `using var tx = BeginTransaction(); … tx.Commit();` ↔ `db.BeginTx(ctx, nil)` + `defer tx.Rollback()` + `tx.Commit()`. sqlc có `WithTx(tx)`.
- `IEnumerable<ICategorizer>` ↔ `[]Categorizer`.

**Làm:**
- Khi `PATCH` danh mục: cập nhật giao dịch (`user_corrected = true`) **và** upsert `category_rules`, trong **cùng 1 DB transaction**.
- `RuleCategorizer` đọc `category_rules`.
- `Chain` cũng thoả `Categorizer`: chạy lần lượt từng bộ, dừng ở bộ đầu tiên có kết quả. Ollama sẽ gắn vào cuối ở T14.
- ⚠️ **Quyết định thiết kế:** CLAUDE.md đặt keyword trước rule. Nhưng nếu người dùng sửa "GRAB FOOD" từ Di chuyển sang Ăn uống, keyword `GRAB` vẫn khớp trước nên rule không bao giờ được dùng. Chọn thứ tự, ghi lý do, cập nhật CLAUDE.md nếu đổi.

**Xong khi:**
- [ ] Đổi danh mục một giao dịch có counterparty X → giao dịch mới của X tự vào danh mục đó
- [ ] Lỗi giữa chừng → không có thay đổi nào được lưu (cố tình gây lỗi để thử)
- [ ] Test chain bằng fake categorizer: gọi đúng thứ tự, dừng sớm

**Commit:** `feat: learn category rules from user corrections`

---

## Tuần 3 (23–29/11): Import sao kê + thống kê + job

### T10 · Import CSV, báo lỗi theo từng dòng (~5h)

**Học:** Tour "Readers". Go by Example: *Reading Files*. Tài liệu package `encoding/csv`.

**C# ↔ Go:** `Stream` / `TextReader` ↔ `io.Reader`. Hàm nhận `io.Reader` thì test bằng `strings.NewReader`, không cần file thật. `List<RowError>` ↔ `[]RowError` (struct gồm số dòng + error).

**Làm:**
- `internal/importer`: đọc CSV sao kê (ngày, mô tả, số tiền, …). Parse số tiền dạng `1.250.000` / `-1,250,000` thành `int64` **không qua float**.
- Dòng lỗi không làm hỏng cả file: gom lỗi theo dòng, dòng tốt vẫn được import. Mỗi dòng đi qua categorizer, `source = csv`.
- `POST /imports` nhận file upload (`c.FormFile`), trả số dòng thành công + danh sách lỗi.
- Coi chừng BOM UTF-8 ở đầu file xuất từ Excel: nó dính vào tên cột đầu tiên.
- File CSV mẫu (giả) đặt trong `db/seed/`.

**Xong khi:**
- [ ] Upload file mẫu có 2 dòng hỏng → các dòng còn lại vào DB, response nói rõ dòng nào lỗi gì
- [ ] Table test cho phần parse số tiền và ngày, chạy bằng `strings.NewReader`
- [ ] Trong `internal/importer` không có `float64`

**Commit:** `feat: import transactions from CSV`

### T11 · Import Excel `.xlsx` (~3h) *(có thể cắt)*

**Học:** Tài liệu `github.com/xuri/excelize/v2`.

**C# ↔ Go:** EPPlus ↔ excelize.

**Làm:** Đọc sheet thành từng dòng `[]string`, rồi dùng lại **đúng** logic parse dòng của T10 (không copy-paste). `source = xlsx`.

**Xong khi:**
- [ ] Cùng dữ liệu ở CSV và XLSX → import ra kết quả giống nhau
- [ ] Logic parse dòng chỉ có 1 bản

**Commit:** `feat: import transactions from xlsx`

### T12 · Thống kê theo tháng / danh mục (~3h)

**Học:** Chủ yếu SQL `GROUP BY` + sqlc. Go by Example: *JSON* (đọc lại phần slice).

**C# ↔ Go:** LINQ `GroupBy().Sum()` ↔ để MySQL làm `GROUP BY` / `SUM`, sqlc sinh struct kết quả.

**Làm:**
- `GET /stats/monthly?from=2026-01&to=2026-11`: tổng thu/chi từng tháng.
- `GET /stats/categories?month=2026-11`: tổng theo danh mục + tỉ lệ %. Tỉ lệ chỉ để hiển thị, tiền vẫn là `int64`.
- `SUM()` trên cột `BIGINT` trong MySQL trả về `DECIMAL`, nên sqlc có thể sinh kiểu lạ → dùng `CAST(SUM(amount) AS SIGNED)`.

**Xong khi:**
- [ ] Số liệu khớp với khi cộng tay trên dữ liệu seed
- [ ] Tháng không có dữ liệu → trả `[]`, không phải `null` (slice nil trong Go encode ra `null`)

**Commit:** `feat: add monthly and category stats`

### T13 · Job tổng hợp `monthly_summaries` (~4h)

**Học:** Tour "Concurrency" (Goroutines, Channels, Select). Go by Example: *Goroutines*, *Select*, *Tickers*, *Context*.

**C# ↔ Go:** `BackgroundService.ExecuteAsync(stoppingToken)` + `PeriodicTimer` ↔ một goroutine lặp, dùng `select` chờ tick của `time.Ticker` hoặc `ctx.Done()`.

**Làm:**
- Migration mới: bảng `monthly_summaries` (tháng, danh mục, tổng `BIGINT`), unique theo (tháng, danh mục).
- `internal/job`: chạy định kỳ (interval lấy từ config), tính lại tháng hiện tại + tháng trước, ghi bằng `INSERT … ON DUPLICATE KEY UPDATE` để chạy lại nhiều lần vẫn đúng.
- Khởi động trong `main.go`, dừng khi context bị huỷ. Không có goroutine "chạy rồi bỏ đó".

**Xong khi:**
- [ ] Đặt interval 10s → log thấy job chạy, bảng có số liệu đúng
- [ ] Chạy job 2 lần liền → số liệu không bị cộng gấp đôi
- [ ] Hàm tổng hợp có test riêng, không phải chờ ticker

**Commit:** `feat: add monthly summary job`

---

## Tuần 4 (30/11–6/12): AI, đóng gói, portfolio

### T14 · Categorizer bước 3: Ollama, có timeout + fallback (~5h)

**Học:** Go by Example: *HTTP Client*, *JSON*, *Context*, *Timeouts*. Tài liệu API của Ollama (`/api/chat` hoặc `/api/generate`, tham số `format`).

**C# ↔ Go:** `HttpClient` + `CancellationTokenSource(TimeSpan)` ↔ `http.NewRequestWithContext` + `context.WithTimeout`. `System.Text.Json` ↔ `encoding/json`.

**Làm:**
- `OllamaCategorizer` thoả `Categorizer`, đứng cuối chain.
- Chỉ gửi mô tả giao dịch + danh sách danh mục. Không gửi số tài khoản, số dư.
- Yêu cầu model trả JSON (danh mục + confidence). Danh mục không có trong danh sách → coi như chưa phân loại.
- Timeout bằng context (vd 5s). Ollama tắt / chậm / trả dữ liệu hỏng → request không lỗi, giao dịch để "chưa phân loại".
- Confidence dưới ngưỡng (đặt trong config) → không gán, để người dùng chọn. Lưu `ai_confidence`.
- URL lấy từ config: chạy local là `http://localhost:11434`, trong Docker là `http://host.docker.internal:11434`.
- Test bằng `httptest.NewServer` giả làm Ollama: trả đúng, trả chậm, trả JSON hỏng.

**Xong khi:**
- [ ] Tắt Ollama → import vẫn chạy, giao dịch để chưa phân loại
- [ ] 3 test giả lập pass mà không cần Ollama thật
- [ ] Log ghi rõ lý do fallback: timeout, lỗi, hay confidence thấp

**Commit:** `feat: add Ollama categorizer with timeout and fallback`

### T15 · Dockerfile multi-stage + Compose đủ stack (~3h)

**Học:** Tài liệu Docker "Multi-stage builds". Ý nghĩa của `CGO_ENABLED=0`.

**C# ↔ Go:** Image `dotnet/aspnet` cần runtime ↔ Go build ra 1 file binary, image chạy chỉ cần rất ít thứ.

**Làm:**
- `Dockerfile`: stage build dùng `golang:1.27`, stage chạy dùng image nhỏ.
- Compose gồm `api` + `mysql` + bước chạy migration khi khởi động.
- API trong container gọi Ollama trên máy host qua `host.docker.internal`.

**Xong khi:**
- [ ] Clone sạch + tạo `.env` từ `.env.example` + `docker compose up -d` → `/health` trả 200
- [ ] Image API dưới 60MB (ban đầu là 50MB; nâng ở T19 vì Swagger UI thêm khoảng 14MB, image đo được 53.7MB)

**Commit:** `build: add Dockerfile and full compose stack`

### T16 · Graceful shutdown + structured log (~2h) *(có thể cắt)*

**Học:** Go by Example: *Signals*, *Logging*.

**C# ↔ Go:** `IHostApplicationLifetime` ↔ `signal.NotifyContext` + `http.Server.Shutdown(ctx)`. `ILogger` ↔ `log/slog`.

**Làm:** Chạy Gin qua `http.Server`. Khi Ctrl+C: ngừng nhận request, chờ các request đang chạy, dừng job (dùng chung context), đóng DB. Log bằng `slog` dạng JSON.

**Xong khi:**
- [ ] Ctrl+C hoặc `docker compose stop` → log "shutdown complete", exit code 0
- [ ] Không còn `log.Println` / `fmt.Println` trong code

**Commit:** `feat: graceful shutdown and slog`

### T17 · CI bằng GitHub Actions (~2h)

**Học:** Tài liệu `actions/setup-go`.

**Làm:** Workflow chạy khi push/PR: kiểm tra `gofmt`, `go vet`, `go test -race ./...`, `go build`.

**Xong khi:**
- [ ] CI xanh, có badge trên README
- [ ] Cố tình push code sai format → CI đỏ

**Commit:** `ci: add lint and test workflow`

### T18 · README cho nhà tuyển dụng (~3h)

**Làm:**
- Sơ đồ kiến trúc, cách chạy trong 3 lệnh, ví dụ gọi API.
- Quyết định thiết kế và lý do: `BIGINT` cho tiền, sqlc thay ORM, categorizer rẻ → đắt, service không phụ thuộc Gin.
- Mục "Hướng phát triển" = giai đoạn 2, để người đọc thấy bạn biết giới hạn phạm vi.
- Trước khi public repo: kiểm tra cả lịch sử git không có `.env`, sao kê thật. Quyết định giữ hay bỏ file `TASKS.md` này.

**Xong khi:**
- [ ] Người chưa biết dự án đọc README rồi chạy được app trong 10 phút
- [ ] Không có file nhạy cảm trong lịch sử git

**Commit:** `docs: write README`

---

## Chỉ làm nếu T01–T18 đã xong

- Đề xuất theo luật đơn giản (không dùng AI): danh mục tháng này vượt trung bình 3 tháng trước quá X% → trả kèm trong `/stats`.
- Swagger bằng `swaggo`. *(Đã làm ở T19: `/swagger/index.html`, luôn bật cả trong Docker.)*
- Integration test bằng `testcontainers-go`.
- Giao diện web bằng `html/template` ở `/ui`. *(Đã làm ở T20: tổng thu chi, chi theo danh mục, sửa danh mục, upload sao kê, thêm giao dịch tay.)*
- Tag danh mục ghi trong nội dung chuyển khoản (`fd`, `mv`, ...), chạy trước luật đã học. *(Đã làm ở T21: `DefaultTags`, `categorizer.NewDefaultChain`.)*
- Sidebar và tách `/ui` thành 3 trang: Tổng quan, Giao dịch (lọc theo danh mục), Nhập dữ liệu. *(Đã làm ở T22.)*
- Ghi chú cho mỗi giao dịch: tiền chi vào việc gì (cột `note`, migration 000004), nhập trên trang web hoặc qua API. *(Đã làm ở T23.)*
- Danh mục Nợ (`debt`, tag `dpt`) và Đầu tư (`invest`, tag `invt`). *(Đã làm ở T24.)*
- Bảng Thu theo danh mục trên trang Tổng quan, cạnh bảng Chi theo danh mục. *(Đã làm ở T25.)*
- Danh mục Chuyển nội bộ (`internal`, tag `nb`): tiền chuyển giữa các tài khoản của mình không tính vào thu/chi. Sao kê không có cột đối tác (Vietcombank) thì lấy đối tác từ câu "CT tu ... toi ... tai" trong nội dung, để luật đã học chạy được. *(Đã làm ở T26.)*

## Không làm trước 7/12 (giai đoạn 2)

MongoDB, OCR ảnh hoá đơn/MoMo, đề xuất bằng AI, Wails desktop/mobile.
