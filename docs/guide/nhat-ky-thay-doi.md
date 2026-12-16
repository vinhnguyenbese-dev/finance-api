# Nhật ký thay đổi

Thay đổi của API, mới nhất trước. Mục có nhãn **Làm vỡ client** cần client sửa theo. Số trong ngoặc là pull request.

## 2026-12-16

- Trang `/ui/investments`: tạo nguồn đầu tư, ghi khoản nạp gắn giao dịch Đầu tư hoặc ghi tay, xem tổng đã bỏ vào từng nguồn. Chưa có endpoint JSON. Không đổi API hiện có.

## 2026-12-07

- **Làm vỡ client.** `GET /stats/income-split`: bỏ nhóm `save`. Thay bằng hai nhóm `invest` (Tiết kiệm, đầu tư) và `debt` (Trả nợ). Nhóm `invest` có trường mới `min_with_debt: true`: mục tiêu 20% được so với tổng `invest` + `debt`. Client đang đọc `group == "save"` cần cộng hai nhóm mới. (#37)
- Sổ nợ trên trang `/ui/debts`: ghi khoản vay, ghi trả nợ gắn giao dịch hoặc ghi tay, gắn khoản vay với giao dịch nhận tiền vay. Chưa có endpoint JSON. (#35, #37)
- Phần tách có ghi chú riêng: trường `note` trong `splits` của `PUT /transactions/{id}/splits` và trong response. (#36)

## 2026-12-06

- Thêm `PUT /transactions/{id}/splits`: tách một giao dịch sang tối đa 5 danh mục. Response của giao dịch có thêm trường `splits`. Báo cáo tính phần tách vào đúng danh mục. (#32)
- Danh mục Chuyển tiền (`transfer`) chuyển sang nhóm `need`. (#31)

## 2026-12-04

- Mọi response gửi kèm `Content-Security-Policy: frame-ancestors 'none'` và `X-Frame-Options: DENY`. (#34)

## 2026-12-02

- **Làm vỡ client.** Mọi endpoint, trừ `/health`, `/swagger/*` và `/auth/*`, cần `Authorization: Bearer <access_token>`. Thêm `POST /auth/login`, `/auth/refresh`, `/auth/logout` và lệnh `cmd/create-user`. (#30)
- Thêm `GET /stats/income-split` theo quy tắc 50/30/20. (#29)
- Trang Giao dịch xoá được giao dịch nhập nhầm. (#28)

## 2026-12-01

- Đọc biên lai chuyển khoản từ Gmail, `source` mới là `email`, endpoint `POST /gmail/push` cho Pub/Sub. (#27)

## 2026-11-30

- Gỡ bước phân loại bằng Ollama. (#26)
- Danh mục Chuyển nội bộ (`internal`, tag `nb`), bị loại khỏi mọi báo cáo. (#25)
- Trang Tổng quan có thu theo danh mục. (#24)

## 2026-11-29

- Danh mục Nợ (`debt`) và Đầu tư (`invest`). (#23)
- Tag trong nội dung chuyển khoản, chạy trước luật đã học. (#22)
- Giao diện web `/ui`. (#21)
- Tài liệu OpenAPI tại `/swagger/index.html`. (#20)
- Docker Compose, CI, tắt êm, job tổng hợp tháng, các báo cáo `/stats/monthly` và `/stats/categories`, nhập sao kê CSV và XLSX, luật học, phân loại theo từ khoá, các endpoint giao dịch. (#6 đến #18)

## 2026-11-09 đến 2026-11-17

- Khởi tạo project: `/health`, cấu hình từ biến môi trường, kết nối MySQL, migration đầu tiên. (#2 đến #5)
