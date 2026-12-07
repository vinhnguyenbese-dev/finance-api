# Tài liệu finance-api

finance-api là một JSON API quản lý chi tiêu cá nhân, kèm một giao diện web dùng chung các service đó. Mọi số tiền là số nguyên VND; số âm là khoản chi.

## Bắt đầu

- [Bắt đầu nhanh](bat-dau-nhanh.md): chạy API bằng Docker, tạo tài khoản, lấy token và gọi request đầu tiên.
- [Xác thực](xac-thuc.md): cách access token và refresh token hoạt động, cách làm mới và thu hồi.
- [Quy ước request](quy-uoc-request.md): định dạng dữ liệu, cấu trúc lỗi, bảng mã trạng thái.

## Hiểu dữ liệu

- [Khái niệm](khai-niem.md): giao dịch, danh mục và nhóm ngân sách, chuỗi phân loại tự động, phần tách, chuyển nội bộ, nhập sao kê, Gmail sync, sổ nợ, quy tắc 50/30/20.

## Tham chiếu

- [Tham chiếu API](tham-chieu-api.md): mọi endpoint, gom theo nhóm (Health, Auth, Categories, Transactions, Imports, Stats).
- [Giao diện web](giao-dien-web.md): các trang dưới `/ui` và chức năng của từng form.
- Spec OpenAPI 2.0 do `swag` sinh: [`docs/swagger.yaml`](../swagger.yaml), xem và gọi thử tại `/swagger/index.html` khi API đang chạy.

## Vận hành và thiết kế

- [Vận hành](van-hanh.md): biến môi trường, migration, seed, Gmail sync và push, lệnh khi phát triển.
- [Kiến trúc và quyết định thiết kế](kien-truc.md): cấu trúc package và lý do đằng sau từng lựa chọn.
- [Nhật ký thay đổi](nhat-ky-thay-doi.md): thay đổi của API, nhất là những thay đổi làm vỡ client.

## Tóm tắt nhanh

| Mục | Giá trị |
|---|---|
| Base URL khi chạy local | `http://localhost:8080` |
| Định dạng | JSON, UTF-8 (riêng `POST /imports` là `multipart/form-data`) |
| Xác thực | `Authorization: Bearer <access_token>`, token lấy từ `POST /auth/login` |
| Tiền | số nguyên VND, âm là chi, dương là thu |
| Ngày | `YYYY-MM-DD`; tháng là `YYYY-MM` |
| Lỗi | `{"error": "..."}` kèm mã HTTP 400, 401, 404, 409 hoặc 500 |
