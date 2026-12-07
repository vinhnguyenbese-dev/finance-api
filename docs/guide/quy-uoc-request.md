# Quy ước request

Các quy ước dưới đây áp dụng cho mọi endpoint của JSON API.

## Base URL và định dạng

- Base URL khi chạy local: `http://localhost:8080`. Đổi cổng bằng biến `PORT`.
- Request và response dùng JSON, mã hoá UTF-8. Gửi header `Content-Type: application/json` với mọi request có body.
- Ngoại lệ duy nhất là `POST /imports`: body là `multipart/form-data` với field `file`.
- API không có tiền tố phiên bản (`/v1`). Thay đổi làm vỡ client được ghi ở [Nhật ký thay đổi](nhat-ky-thay-doi.md).

## Kiểu dữ liệu

| Kiểu | Định dạng | Ví dụ | Ghi chú |
|---|---|---|---|
| Tiền | số nguyên VND | `-38000` | Không bao giờ là số thực. Âm là chi, dương là thu. |
| Ngày | `YYYY-MM-DD` | `"2026-11-20"` | Ngày theo lịch, không có giờ hay múi giờ. |
| Tháng | `YYYY-MM` | `"2026-11"` | Dùng trong query `month`, `from`, `to`. |
| Phần trăm | số thực, 1 chữ số thập phân | `75.1` | Chỉ để hiển thị; được làm tròn từ phép chia số nguyên. |
| Mã danh mục | chuỗi cố định | `"food"` | Xem bảng danh mục ở [Khái niệm](khai-niem.md#danh-mục-và-nhóm-ngân-sách). |
| Trường không có giá trị | `null` | `"note": null` | Trường vẫn có mặt trong response. |
| Danh sách rỗng | `[]` | `"splits": []` | Không bao giờ là `null`. |

Số tiền là số nguyên vì VND không có đơn vị nhỏ hơn đồng, và số thực cộng dồn sẽ sai lệch. File sao kê có số lẻ như `-1,5` bị từ chối ở đúng dòng đó.

## Lỗi

Mọi lỗi đều có cùng một dạng:

```json
{"error": "occurred_at must look like 2026-11-20"}
```

Thông báo lỗi viết bằng tiếng Anh, dành cho developer. Giao diện web dùng cùng các lỗi này nhưng hiện thông báo tiếng Việt cho người dùng.

| Mã | Khi nào | Ví dụ `error` |
|---|---|---|
| 200 OK | Thành công | |
| 201 Created | `POST /transactions` tạo được giao dịch | |
| 204 No Content | `POST /auth/logout` | |
| 400 Bad Request | Thiếu trường, sai định dạng, giá trị không hợp lệ, mã danh mục không có | `unknown category: "xyz"` |
| 401 Unauthorized | Thiếu hoặc sai token, sai mật khẩu, refresh token đã dùng | `missing or invalid access token` |
| 403 Forbidden | Trình duyệt gửi request thay đổi dữ liệu từ một trang web khác | `cross-origin request rejected` |
| 404 Not Found | Id không tồn tại, hoặc đường dẫn không có | `not found` |
| 409 Conflict | Bản ghi trùng | `transaction already imported` |
| 500 Internal Server Error | Lỗi phía server, ví dụ mất kết nối database | `internal error` |
| 503 Service Unavailable | Chỉ `GET /health`: database không trả lời | |

Lỗi 500 không bao giờ để lộ chi tiết ra ngoài. Chi tiết được ghi vào log của server dưới dạng JSON (`log/slog`), kèm method và route.

Một đường dẫn không tồn tại trả về `404 page not found` dạng văn bản thường (mặc định của Gin), không phải JSON.

## Request từ trình duyệt

Request `POST`, `PUT`, `PATCH`, `DELETE` mà trình duyệt gửi từ một trang web khác bị từ chối với mã 403. API dựa vào header `Sec-Fetch-Site` và `Origin` mà trình duyệt tự gắn. `curl` và các client không phải trình duyệt không gửi các header đó, nên không bị ảnh hưởng.

## Giới hạn

| Giới hạn | Giá trị |
|---|---|
| Kích thước file sao kê | 5 MB |
| Số phần tách của một giao dịch | 5 |
| Ghi chú (giao dịch, phần tách, khoản vay, lần trả) | 255 ký tự |
| Mô tả, bên gửi hoặc nhận | 255 ký tự |

API chưa có rate limit và chưa phân trang: `GET /transactions` trả mọi giao dịch của một tháng.
