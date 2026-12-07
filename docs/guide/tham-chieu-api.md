# Tham chiếu API

Mọi endpoint của JSON API, gom theo nhóm. Ví dụ dùng biến `$AUTH` từ [Bắt đầu nhanh](bat-dau-nhanh.md#bước-4-lấy-access-token). Response mẫu là response thật, chụp từ API chạy trên dữ liệu seed.

| Method | Đường dẫn | Mô tả | Cần token |
|---|---|---|---|
| GET | [`/health`](#get-health) | Kiểm tra API và database | không |
| POST | [`/auth/login`](#post-authlogin) | Đăng nhập | không |
| POST | [`/auth/refresh`](#post-authrefresh) | Đổi refresh token lấy cặp mới | không |
| POST | [`/auth/logout`](#post-authlogout) | Thu hồi refresh token | không |
| GET | [`/categories`](#get-categories) | Danh sách danh mục | có |
| POST | [`/transactions`](#post-transactions) | Tạo giao dịch | có |
| GET | [`/transactions`](#get-transactions) | Giao dịch của một tháng | có |
| PATCH | [`/transactions/{id}/category`](#patch-transactionsidcategory) | Sửa danh mục, học luật | có |
| PUT | [`/transactions/{id}/splits`](#put-transactionsidsplits) | Tách giao dịch | có |
| POST | [`/imports`](#post-imports) | Nhập file sao kê | có |
| GET | [`/stats/monthly`](#get-statsmonthly) | Thu, chi, chênh lệch theo tháng | có |
| GET | [`/stats/categories`](#get-statscategories) | Chi theo danh mục | có |
| GET | [`/stats/income-split`](#get-statsincome-split) | Tỷ lệ 50/30/20 trên tổng thu | có |
| POST | [`/gmail/push`](#post-gmailpush) | Nhận thông báo từ Pub/Sub | token của Google |

Mọi endpoint "cần token" trả `401 {"error":"missing or invalid access token"}` khi thiếu hoặc sai token; lỗi đó không lặp lại ở từng mục bên dưới.

---

## Health

### GET /health

Kiểm tra API còn sống và database trả lời được. Dùng cho healthcheck của Docker hoặc load balancer.

```bash
curl localhost:8080/health
```

| Mã | Body |
|---|---|
| 200 | `{"db":"up","status":"ok"}` |
| 503 | `{"db":"down","status":"unavailable"}` |

---

## Auth

Chi tiết cơ chế ở trang [Xác thực](xac-thuc.md).

### POST /auth/login

| Trường body | Kiểu | Bắt buộc |
|---|---|---|
| `username` | chuỗi | có |
| `password` | chuỗi | có |

**200**

```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIs...",
  "token_type": "Bearer",
  "expires_in": 900,
  "refresh_token": "u0bq...",
  "refresh_expires_in": 2592000
}
```

| Mã | Khi nào |
|---|---|
| 400 | Body không phải JSON hoặc thiếu trường |
| 401 | `{"error":"wrong username or password"}` |

### POST /auth/refresh

| Trường body | Kiểu | Bắt buộc |
|---|---|---|
| `refresh_token` | chuỗi | có |

**200**: giống `POST /auth/login`. Refresh token cũ hết hiệu lực.

| Mã | Khi nào |
|---|---|
| 401 | `{"error":"invalid or expired token"}`: token sai, hết hạn, hoặc đã dùng (khi đó mọi phiên bị đăng xuất) |

### POST /auth/logout

| Trường body | Kiểu | Bắt buộc |
|---|---|---|
| `refresh_token` | chuỗi | có |

**204**, không có body, kể cả khi token không tồn tại.

---

## Categories

### GET /categories

Trả mọi danh mục, xếp theo `id`. Id phụ thuộc vào thứ tự nạp dữ liệu, nên client nên dựa vào `code`, không cố định `id`. Dùng để đổi `category_id` trong response sang tên, và biết mã nào gửi được trong trường `category`.

```bash
curl -H "$AUTH" localhost:8080/categories
```

**200**

```json
[
  {"id": 1, "code": "eat_out", "name": "Ăn ngoài"},
  {"id": 2, "code": "food", "name": "Ăn uống"},
  {"id": 3, "code": "move", "name": "Di chuyển"},
  {"id": 4, "code": "bill", "name": "Hoá đơn"},
  {"id": 5, "code": "shop", "name": "Mua sắm"}
]
```

(rút gọn; đủ 13 danh mục ở [Khái niệm](khai-niem.md#danh-mục-và-nhóm-ngân-sách))

---

## Transactions

### Đối tượng Transaction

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

Ý nghĩa từng trường ở [Khái niệm](khai-niem.md#giao-dịch). Mỗi phần tử của `splits`:

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `category_id` | số nguyên | Danh mục của phần tách |
| `amount` | số nguyên VND | Cùng dấu với giao dịch |
| `note` | chuỗi hoặc `null` | Ghi chú của phần tách |

### POST /transactions

Tạo một giao dịch nhập tay. Bỏ trống `category` thì API [tự phân loại](khai-niem.md#phân-loại-tự-động).

| Trường body | Kiểu | Bắt buộc | Ghi chú |
|---|---|---|---|
| `occurred_at` | chuỗi `YYYY-MM-DD` | có | |
| `amount` | số nguyên | có | Khác 0; âm là chi |
| `description` | chuỗi | có | Tối đa 255 ký tự |
| `counterparty` | chuỗi | không | Dùng cho luật học |
| `category` | mã danh mục | không | Ví dụ `"food"` |
| `note` | chuỗi | không | Tối đa 255 ký tự |

```bash
curl -H "$AUTH" -X POST localhost:8080/transactions \
  -H "Content-Type: application/json" \
  -d '{"occurred_at":"2026-11-20","amount":-38000,"description":"GRAB*TRIP","counterparty":"GRAB"}'
```

**201**: đối tượng Transaction, như ví dụ ở trên.

| Mã | `error` |
|---|---|
| 400 | `invalid JSON body: occurred_at, amount (non-zero) and description are required` |
| 400 | `occurred_at must look like 2026-11-20` |
| 400 | `unknown category: "nope"` |

### GET /transactions

Mọi giao dịch của một tháng, cũ nhất trước (theo ngày, rồi theo `id`). Chưa phân trang.

| Query | Kiểu | Bắt buộc |
|---|---|---|
| `month` | `YYYY-MM` | có |

```bash
curl -H "$AUTH" "localhost:8080/transactions?month=2026-11"
```

**200**: mảng Transaction; tháng không có giao dịch trả `[]`.

| Mã | `error` |
|---|---|
| 400 | `query month is required and must look like 2026-11` |

### PATCH /transactions/{id}/category

Đổi danh mục của giao dịch và đặt `user_corrected` thành `true`. Nếu giao dịch có `counterparty`, API học luật "bên này thì thuộc danh mục kia" cho các giao dịch sau.

| Tham số | Vị trí | Kiểu | Bắt buộc | Ghi chú |
|---|---|---|---|---|
| `id` | path | số nguyên dương | có | |
| `category` | body | mã danh mục | có | |
| `note` | body | chuỗi | không | Chuỗi rỗng hoặc bỏ trống thì xoá ghi chú cũ |

```bash
curl -H "$AUTH" -X PATCH localhost:8080/transactions/20/category \
  -H "Content-Type: application/json" \
  -d '{"category":"eat_out","note":"an trua voi khach"}'
```

**200**: đối tượng Transaction đã cập nhật.

| Mã | `error` |
|---|---|
| 400 | `id must be a positive integer` |
| 400 | `invalid JSON body: {"category": "food"} is required` |
| 400 | `unknown category: "..."` |
| 404 | `not found` |

### PUT /transactions/{id}/splits

Thay toàn bộ phần tách của giao dịch. Quy tắc ở [Phần tách](khai-niem.md#phần-tách).

| Tham số | Vị trí | Kiểu | Bắt buộc | Ghi chú |
|---|---|---|---|---|
| `id` | path | số nguyên dương | có | |
| `splits` | body | mảng | có | Tối đa 5 phần; `[]` bỏ tách |
| `splits[].category` | body | mã danh mục | có | |
| `splits[].amount` | body | số nguyên dương | có | API gán dấu của giao dịch |
| `splits[].note` | body | chuỗi | không | Tối đa 255 ký tự |

```bash
curl -H "$AUTH" -X PUT localhost:8080/transactions/$ID/splits \
  -H "Content-Type: application/json" \
  -d '{"splits":[{"category":"debt","amount":1000000,"note":"tra no thang 11"}]}'
```

**200**: đối tượng Transaction, với

```json
"splits": [{"category_id": 11, "amount": -1000000, "note": "tra no thang 11"}]
```

| Mã | `error` |
|---|---|
| 400 | `invalid JSON body: {"splits": [{"category": "debt", "amount": 1000000}]} is required` |
| 400 | `split parts must be positive, at most 5, and add up to less than the amount` |
| 400 | `unknown category: "..."` |
| 404 | `not found` |

---

## Imports

### POST /imports

Nhập một file sao kê `.csv` hoặc `.xlsx`, tối đa 5 MB. Định dạng file được chấp nhận mô tả ở [Nhập sao kê](khai-niem.md#nhập-sao-kê). Body là `multipart/form-data`, file nằm trong field `file`.

```bash
curl -H "$AUTH" -F "file=@db/seed/sample-statement.csv" localhost:8080/imports
```

**200**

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

| Trường | Ý nghĩa |
|---|---|
| `imported` | Số giao dịch mới được tạo |
| `skipped` | Số dòng có số chứng từ đã nhập trước đó |
| `errors` | Dòng không nhập được, kèm số dòng trong file; `[]` khi không có |

Dòng lỗi không làm hỏng cả file, nên response vẫn là 200. Chỉ lỗi của cả file mới trả 400:

| Mã | `error` |
|---|---|
| 400 | `upload the statement as multipart form field "file"` |
| 400 | `file is larger than 5 MB` |
| 400 | `invalid input: unsupported file format "mod", use .csv or .xlsx` |
| 400 | `invalid input: no header row with date, description and amount (or debit/credit) columns` |

---

## Stats

Các báo cáo đều bỏ qua [Chuyển nội bộ](khai-niem.md#chuyển-nội-bộ) và tính [phần tách](khai-niem.md#phần-tách) vào đúng danh mục của nó.

### GET /stats/monthly

Thu, chi và chênh lệch của từng tháng trong khoảng, cũ nhất trước. Tháng không có giao dịch bị bỏ qua, không có dòng số 0; khoảng không có dữ liệu trả `[]`.

| Query | Kiểu | Bắt buộc |
|---|---|---|
| `from` | `YYYY-MM` | có |
| `to` | `YYYY-MM`, tính cả tháng này | có |

```bash
curl -H "$AUTH" "localhost:8080/stats/monthly?from=2026-10&to=2026-11"
```

**200**

```json
[
  {"month": "2026-10", "income": 15000000, "expense": 1277000, "net": 13723000},
  {"month": "2026-11", "income": 30000000, "expense": 3995000, "net": 26005000}
]
```

`expense` là số dương; `net` = `income` − `expense`.

| Mã | `error` |
|---|---|
| 400 | `query from and to are required and must look like 2026-11` |

### GET /stats/categories

Chi tiêu của một tháng theo danh mục, nhiều nhất trước. Giao dịch chưa phân loại gộp vào một dòng có `category_id` là `null`.

| Query | Kiểu | Bắt buộc |
|---|---|---|
| `month` | `YYYY-MM` | có |

```bash
curl -H "$AUTH" "localhost:8080/stats/categories?month=2026-11"
```

**200**

```json
[
  {"category_id": 9, "code": "transfer", "name": "Chuyển tiền", "expense": 3000000, "percent": 75.1},
  {"category_id": null, "code": "", "name": "Chưa phân loại", "expense": 629000, "percent": 15.7},
  {"category_id": 6, "code": "health", "name": "Sức khoẻ", "expense": 180000, "percent": 4.5},
  {"category_id": 3, "code": "move", "name": "Di chuyển", "expense": 96000, "percent": 2.4},
  {"category_id": 2, "code": "food", "name": "Ăn uống", "expense": 90000, "percent": 2.3}
]
```

`percent` là phần trăm trên tổng chi của tháng.

| Mã | `error` |
|---|---|
| 400 | `query month is required and must look like 2026-11` |

### GET /stats/income-split

Chi tiêu của một tháng tính theo phần trăm thu nhập, theo [quy tắc 50/30/20](khai-niem.md#quy-tắc-503020).

| Query | Kiểu | Bắt buộc |
|---|---|---|
| `month` | `YYYY-MM` | có |

```bash
curl -H "$AUTH" "localhost:8080/stats/income-split?month=2026-11"
```

**200** (dữ liệu seed, sau khi tách 1.000.000 của một khoản chuyển tiền sang Nợ như ví dụ ở `PUT /transactions/{id}/splits`)

```json
{
  "month": "2026-11",
  "income": 30000000,
  "groups": [
    {"group": "need", "name": "Thiết yếu", "amount": 2366000, "percent": 7.9, "max": 50, "off_target": false},
    {"group": "want", "name": "Mong muốn", "amount": 0, "percent": 0, "max": 30, "off_target": false},
    {"group": "invest", "name": "Tiết kiệm, đầu tư", "amount": 0, "percent": 0, "min": 20, "min_with_debt": true, "off_target": true},
    {"group": "debt", "name": "Trả nợ", "amount": 1000000, "percent": 3.3, "off_target": false},
    {"group": "", "name": "Chưa phân loại", "amount": 629000, "percent": 2.1, "off_target": false},
    {"group": "left", "name": "Chênh lệch", "amount": 26005000, "percent": 86.7, "off_target": false}
  ]
}
```

| Trường của nhóm | Ý nghĩa |
|---|---|
| `group` | `need`, `want`, `invest`, `debt`, `""` (chưa phân loại), `left` |
| `amount` | Số tiền, VND; `left` âm khi chi vượt thu |
| `percent` | Phần trăm trên `income` |
| `max` / `min` | Giới hạn tối đa / mục tiêu tối thiểu; vắng mặt khi nhóm không có |
| `min_with_debt` | `true`: `min` được so với tổng `invest` + `debt` |
| `off_target` | Nhóm vượt `max` hoặc chưa đạt `min` |

Tháng không có thu nhập trả `"groups": []`.

| Mã | `error` |
|---|---|
| 400 | `query month is required and must look like 2026-11` |

---

## Gmail push

### POST /gmail/push

Chỉ có khi đặt `GMAIL_PUSH_AUDIENCE`. Endpoint dành cho Google Cloud Pub/Sub, không dành cho client. Pub/Sub gửi kèm một OIDC token do Google ký; API kiểm tra chữ ký, audience và service account.

| Mã | Khi nào |
|---|---|
| 204 | Token hợp lệ. API chỉ đánh thức job đồng bộ, không làm việc trong request; body không đọc được cũng trả 204 vì gửi lại cũng không đọc được |
| 403 | Token thiếu hoặc sai, để Pub/Sub thử lại |

Cấu hình ở trang [Vận hành](van-hanh.md#gmail).
