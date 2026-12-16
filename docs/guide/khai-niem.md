# Khái niệm

Trang này giải thích các đối tượng của finance-api và cách chúng liên hệ với nhau. Đọc trang này trước khi đọc [Tham chiếu API](tham-chieu-api.md) sẽ dễ hơn.

## Giao dịch

Giao dịch (transaction) là một lần tiền vào hoặc ra khỏi tài khoản.

| Trường | Kiểu | Ý nghĩa |
|---|---|---|
| `id` | số nguyên | Khoá chính |
| `occurred_at` | ngày | Ngày phát sinh |
| `amount` | số nguyên VND | Âm là chi, dương là thu, không bao giờ bằng 0 |
| `description` | chuỗi | Nội dung chuyển khoản hoặc diễn giải trên sao kê |
| `counterparty` | chuỗi hoặc `null` | Bên gửi hoặc nhận |
| `category_id` | số nguyên hoặc `null` | Danh mục; `null` là chưa phân loại |
| `source` | `manual`, `csv`, `xlsx`, `email` | Giao dịch đến từ đâu |
| `external_ref` | chuỗi hoặc `null` | Số chứng từ trên sao kê, hoặc id của email |
| `user_corrected` | boolean | `true` khi người dùng đã tự chọn danh mục |
| `note` | chuỗi hoặc `null` | Ghi chú của người dùng, tối đa 255 ký tự |
| `splits` | mảng | Các phần tách sang danh mục khác, xem [Phần tách](#phần-tách) |

`external_ref` là duy nhất. Nhờ vậy nhập lại cùng một file sao kê, hay đọc lại cùng một email, không tạo giao dịch trùng.

## Danh mục và nhóm ngân sách

Danh mục được nạp từ seed, mỗi danh mục có một mã cố định. Client gửi **mã** (`"food"`), API trả **id** (`category_id`). Lấy bảng đối chiếu bằng `GET /categories`.

Mỗi danh mục thuộc một nhóm ngân sách, dùng cho báo cáo [50/30/20](#quy-tắc-503020):

| Mã | Tên | Nhóm | Tag |
|---|---|---|---|
| `food` | Ăn uống | need (thiết yếu) | `fd` |
| `move` | Di chuyển | need | `mv` |
| `bill` | Hoá đơn | need | `bl` |
| `health` | Sức khoẻ | need | `hl` |
| `transfer` | Chuyển tiền | need | `tf` |
| `eat_out` | Ăn ngoài | want (mong muốn) | `fdo` |
| `shop` | Mua sắm | want | `spp` |
| `entertainment` | Giải trí | want | `et` |
| `other` | Khác | want | `oth` |
| `invest` | Đầu tư | invest | `invt` |
| `debt` | Nợ | debt | `dpt` |
| `salary` | Lương | không có nhóm | |
| `internal` | Chuyển nội bộ | không có nhóm | `nb` |

## Phân loại tự động

Khi một giao dịch được tạo mà không kèm danh mục (nhập tay, nhập sao kê hay đọc từ Gmail), API thử lần lượt ba bước. Bước đầu tiên khớp sẽ quyết định; không bước nào khớp thì giao dịch để chưa phân loại.

1. **Tag do người dùng tự ghi.** Một từ trong nội dung chuyển khoản trùng với tag ở bảng trên. Ví dụ nội dung `fd com trua` được xếp vào Ăn uống. Tag được viết cho từng giao dịch, nên nó thắng mọi bước sau.
2. **Luật đã học.** Mỗi lần người dùng sửa danh mục (`PATCH /transactions/{id}/category`), API ghi một luật "bên gửi hoặc nhận này thì thuộc danh mục kia". Giao dịch sau của cùng bên đó đi theo luật.
3. **Từ khoá mặc định.** Ví dụ `GRAB FOOD` → Ăn uống, `GRAB` → Di chuyển, `CIRCLE K` → Ăn uống, `EVN` → Hoá đơn, `SHOPEE` → Mua sắm, `CGV` → Giải trí. Từ khoá được so theo một thứ tự cố định, `GRAB FOOD` đứng trước `GRAB`, nên không bị nhầm thành Di chuyển.

Thứ tự này có chủ đích. Nếu từ khoá đứng trước luật đã học, sửa `GRAB FOOD` sang Ăn ngoài sẽ không bao giờ có tác dụng. Nếu luật đứng trước tag, một người lúc chuyển tiền ăn (`fd`) lúc chuyển tiền xe (`mv`) sẽ luôn bị xếp theo lần sửa gần nhất.

Danh mục Chuyển nội bộ không có từ khoá. Đoán sai danh mục này sẽ giấu một khoản chi thật khỏi báo cáo, nên chỉ tag `nb`, luật đã học hoặc người dùng mới gán được nó.

## Phần tách

Một giao dịch có thể trả cho nhiều thứ cùng lúc. Ví dụ chuyển 3.000.000 cho người thân, trong đó 1.000.000 là trả nợ. Phần tách (split) đưa một phần số tiền sang danh mục khác, phần còn lại vẫn ở danh mục của giao dịch:

```
Giao dịch  -3.000.000  Chuyển tiền
  phần tách -1.000.000  Nợ          "tra no thang 11"
  còn lại   -2.000.000  Chuyển tiền
```

- Tối đa 5 phần. Mỗi phần là số dương khi gửi lên; API tự gán dấu của giao dịch.
- Tổng các phần phải **nhỏ hơn** số tiền giao dịch, để phần còn lại không bao giờ bằng 0.
- Gửi lại thì thay toàn bộ các phần cũ. Gửi mảng rỗng thì bỏ tách.
- Tách không tạo luật học, vì cùng một người có thể nhận tiền cho nhiều việc.

Mọi báo cáo cộng tiền theo danh mục đều đọc theo từng phần, nên phần tách được tính vào đúng danh mục của nó.

## Chuyển nội bộ

Tiền chuyển giữa các tài khoản của chính bạn không phải thu, cũng không phải chi. Giao dịch thuộc danh mục `internal` không được cộng vào `income`, `expense` của `/stats/monthly`, không xuất hiện trong `/stats/categories` và `/stats/income-split`, và không được cộng vào tổng trên trang Giao dịch.

## Nhập sao kê

`POST /imports` nhận file `.csv` hoặc `.xlsx`, tối đa 5 MB.

- API tự tìm dòng tiêu đề trong 30 dòng đầu, vì sao kê ngân hàng thường có vài dòng thông tin tài khoản phía trên.
- Tiêu đề được nhận ra theo từ khoá, không phân biệt dấu và hoa thường:

| Cột | Từ khoá nhận ra |
|---|---|
| Ngày (bắt buộc) | `NGAY`, `DATE` |
| Mô tả (bắt buộc) | `MO TA`, `NOI DUNG`, `DIEN GIAI`, `DESCRIPTION`, `DETAIL` |
| Số tiền có dấu | `SO TIEN`, `AMOUNT` |
| Hoặc cặp ghi nợ / ghi có | `GHI NO`, `DEBIT` / `GHI CO`, `CREDIT` |
| Bên gửi hoặc nhận | `DOI TAC`, `COUNTERPARTY` |
| Số chứng từ | `SO CT`, `SO CHUNG TU`, `SO THAM CHIEU`, `MA GD`, `REFERENCE`, `REF`, `DOC NO` |

- Ngày nhận `dd/mm/yyyy` hoặc `yyyy-mm-dd`. Số tiền nhận cả `15,000,000` lẫn `-42.000`; số có phần lẻ của đồng bị từ chối.
- Dòng trống đầu tiên sau bảng kết thúc bảng (bên dưới thường là dòng tổng và chữ ký).
- Dòng lỗi không làm hỏng cả file: dòng hợp lệ vẫn được nhập, dòng lỗi được trả về trong `errors` kèm số dòng.
- Dòng có số chứng từ đã nhập rồi được đếm vào `skipped`.

File mẫu: `db/seed/sample-statement.csv` và `db/seed/sample-statement.xlsx`.

## Đọc biên lai từ Gmail

Khi cấu hình Gmail, API đọc email biên lai chuyển khoản của ngân hàng (chỉ đọc, scope `gmail.readonly`) và tạo giao dịch với `source` là `email`. Mỗi email chỉ tạo một giao dịch, nhờ `external_ref` là id của email; một lần chuyển đã có từ sao kê cũng không bị ghi lại, nhờ số lệnh của ngân hàng (`bank_ref`) là duy nhất trên mọi nguồn. Có hai cách nhận email mới:

- **Hỏi định kỳ**: mỗi `GMAIL_SYNC_INTERVAL` (mặc định 10 phút).
- **Push**: Gmail báo qua Google Cloud Pub/Sub tới `POST /gmail/push`, API đồng bộ gần như ngay lập tức. Cách hỏi định kỳ vẫn chạy để bắt những thông báo bị lỡ.

Cách cấu hình ở trang [Vận hành](van-hanh.md#gmail).

## Sổ nợ

Sổ nợ ghi các khoản bạn vay và các lần trả. Sổ nợ hiện chỉ có trên trang web `/ui/debts`, chưa có endpoint JSON.

- **Khoản vay** có người cho vay, số tiền, ngày vay và ghi chú. Khoản vay có thể gắn với giao dịch nhận tiền vay: đó là giao dịch có phần thuộc danh mục Nợ và số tiền dương (tiền vào), thường được phân loại nhờ tag `dpt`. Khi gắn, ngày vay lấy theo ngày của giao dịch.
- **Lần trả** trừ dần vào khoản vay, không được vượt số còn nợ. Lần trả có thể:
  - gắn với một giao dịch chi có phần thuộc danh mục Nợ, và dùng không quá phần chưa gắn của giao dịch đó;
  - hoặc ghi tay, kèm ngày trả, khi tiền trả không đi qua tài khoản ngân hàng.
- Một giao dịch có thể trả cho nhiều khoản vay, miễn tổng không vượt phần Nợ của nó; nhưng không gắn hai lần vào cùng một khoản vay.

## Nguồn đầu tư

Nguồn đầu tư cho biết tiền thuộc danh mục Đầu tư (tag `invt`) đã được bỏ vào đâu: hụi, quỹ tiết kiệm khẩn cấp, quỹ mở, ... Hiện chỉ có trên trang web `/ui/investments`, chưa có endpoint JSON.

- **Nguồn** có tên và ghi chú. Tên không trùng, không phân biệt hoa thường.
- **Khoản nạp** cộng vào một nguồn. Khoản nạp có thể:
  - gắn với một giao dịch chi có phần thuộc danh mục Đầu tư, dùng không quá phần chưa ghi của giao dịch đó, ngày nạp lấy theo ngày giao dịch;
  - hoặc ghi tay, kèm ngày nạp.
- Một giao dịch có thể chia cho nhiều nguồn, miễn tổng không vượt phần Đầu tư của nó; nhưng không ghi hai lần vào cùng một nguồn.
- Trang chỉ cộng số đã bỏ vào. Rút tiền, số dư hiện tại và lời lỗ không được theo dõi. Xoá giao dịch thì khoản nạp gắn với nó cũng mất.

## Quy tắc 50/30/20

`GET /stats/income-split` chia chi tiêu của một tháng theo phần trăm thu nhập, theo quy tắc 50/30/20:

| Nhóm | Tên | Mục tiêu |
|---|---|---|
| `need` | Thiết yếu | tối đa 50% |
| `want` | Mong muốn | tối đa 30% |
| `invest` | Tiết kiệm, đầu tư | tối thiểu 20%, **tính cùng trả nợ** |
| `debt` | Trả nợ | hiển thị riêng, cộng vào mục tiêu 20% |
| `""` | Chưa phân loại | chỉ có khi tháng còn giao dịch chưa phân loại |
| `left` | Chênh lệch | thu nhập trừ mọi khoản trên; âm khi chi vượt thu |

`off_target` là `true` khi nhóm vượt giới hạn tối đa, hoặc chưa đạt mức tối thiểu. Với nhóm `invest`, `min_with_debt: true` cho biết mức 20% được so với tổng `invest` + `debt`: trả nợ cũng là để dành cho tương lai, chỉ được tách ra một hàng để dễ đọc.

Tháng không có thu nhập thì `groups` là mảng rỗng, vì không thể tính phần trăm.
