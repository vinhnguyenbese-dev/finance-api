# Giao diện web

Ngoài JSON API, finance-api có một giao diện web dưới `/ui`, render phía server bằng `html/template`, không dùng JavaScript. Giao diện gọi thẳng các service mà JSON API dùng, nên mọi quy tắc nghiệp vụ (phân loại, phần tách, chuyển nội bộ, sổ nợ) giống hệt nhau ở cả hai nơi.

Mở <http://localhost:8080>, trang gốc chuyển tới `/ui`. Chưa đăng nhập thì được đưa tới `/ui/login`. Cách lưu phiên đăng nhập xem ở [Xác thực](xac-thuc.md#trang-web-dùng-cookie).

Mọi trang có thanh chọn tháng (Tháng trước, Tháng sau). Tháng đang xem nằm trong query `?month=2026-11`.

## Tổng quan (`/ui`)

- **Thu và chi 6 tháng gần nhất**: biểu đồ cột nhóm, mỗi tháng một cặp cột thu và chi.
- **Chi theo danh mục** và **Thu theo danh mục**: biểu đồ donut kèm chú thích. Bấm một danh mục để xem giao dịch của nó.
- **Tỷ lệ trên tổng thu**: bảng 50/30/20, gồm Thiết yếu, Mong muốn, Tiết kiệm và đầu tư, Trả nợ, Chưa phân loại, Chênh lệch. Nhóm lệch mục tiêu được đánh dấu. Hàng Tiết kiệm, đầu tư ghi "tối thiểu 20% cùng trả nợ". Xem [Quy tắc 50/30/20](khai-niem.md#quy-tắc-503020).
- **Tag trong nội dung chuyển khoản**: bảng tag để tra nhanh khi chuyển khoản.

## Giao dịch (`/ui/transactions`)

- Danh sách giao dịch của tháng, kèm tổng thu và tổng chi (không cộng Chuyển nội bộ).
- Mỗi dòng sửa được danh mục và ghi chú. **Lưu** lưu một dòng, **Lưu tất cả** lưu mọi dòng đã sửa. Sửa danh mục ở đây cũng tạo luật học như `PATCH /transactions/{id}/category`.
- **Tách**: mở popup để chia giao dịch sang tối đa 5 danh mục, mỗi phần có ghi chú riêng. **Bỏ tách** xoá mọi phần.
- **Xoá**: xoá giao dịch nhập nhầm, có bước xác nhận. Luật đã học từ giao dịch đó vẫn giữ. Chức năng này chỉ có trên web.
- **Thêm giao dịch**: form nhập tay; để trống danh mục thì API tự phân loại.

## Nhập dữ liệu (`/ui/import`)

- **Nhập sao kê**: tải file `.csv` hoặc `.xlsx` lên. Kết quả hiện số dòng đã nhập, số dòng bỏ qua, và từng dòng lỗi kèm lý do bằng tiếng Việt.
- Trang có sơ đồ luồng dữ liệu: biên lai Gmail và sao kê, qua ba bước phân loại, ra báo cáo tháng.

## Nợ (`/ui/debts`)

Trang duy nhất làm việc với [sổ nợ](khai-niem.md#sổ-nợ).

- **Ô số liệu**: tổng còn nợ, số khoản vay chưa trả xong, số người cho vay.
- **Theo người cho vay**: mỗi người một thẻ, liệt kê từng khoản vay, số đã trả, số còn lại và các lần trả (gắn giao dịch hay ghi tay).
- **Ghi trả nợ**: chọn khoản vay, số tiền, rồi chọn giao dịch trả trong dropdown. Dropdown chỉ liệt kê giao dịch còn phần Nợ chưa gắn, mới nhất trước, tối đa 50. Chọn **Trả tay** khi trả bằng tiền mặt hoặc từ tài khoản khác, khi đó cần nhập ngày trả.
- **Ghi khoản vay**: người cho vay, số tiền, ghi chú, và giao dịch nhận tiền vay trong dropdown (giao dịch có phần Nợ, tiền vào, chưa gắn với khoản vay nào). Chọn **Không gắn giao dịch** thì cần nhập ngày vay.

## Đầu tư (`/ui/investments`)

Trang duy nhất làm việc với [nguồn đầu tư](khai-niem.md#nguồn-đầu-tư).

- **Ô số liệu**: tổng đã bỏ vào mọi nguồn, số nguồn.
- **Theo nguồn**: bảng tên nguồn, ghi chú, số đã bỏ vào, và dòng Tổng.
- **Ghi khoản nạp**: chọn nguồn, rồi chọn giao dịch trong dropdown. Dropdown chỉ liệt kê giao dịch còn phần Đầu tư chưa ghi vào nguồn nào, mới nhất trước, tối đa 50. Chọn **Ghi tay** cho tiền đã bỏ vào trước khi dùng sổ hoặc tiền mặt, khi đó cần nhập ngày nạp. Chưa có nguồn nào thì form này ẩn.
- **Tạo nguồn**: tên (tối đa 100 ký tự, không trùng, không phân biệt hoa thường) và ghi chú.

## Bảo mật của các trang

- Form `POST` đến từ một trang web khác bị từ chối (403), dựa trên header `Sec-Fetch-Site` và `Origin`.
- Mọi response gửi kèm `Content-Security-Policy: frame-ancestors 'none'` và `X-Frame-Options: DENY`, để không trang nào nhúng được giao diện vào frame.
- Thông báo lỗi trên trang là tiếng Việt, không bao giờ để lộ lỗi nội bộ.
