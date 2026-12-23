# 02: Đọc kho sự kiện theo điều kiện của luật lọc

**What to build:** Một câu như `class_uid=1007 process.cmd_line="*certutil*"` tìm đúng những sự kiện người viết luật mong đợi trong ClickHouse. Nhiều luật chạy chung một lượt đọc, và luật quá rộng không kéo theo luật khác. Xem [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 3.3, 4.2, 4.4, 6.3 và 14 (bước 5, phần a).

**Blocked by:** Không có, làm được ngay.

**Status:** resolved

- [x] Câu sai được chỉ đúng vị trí từng lỗi. Có fuzz: không chữ nào người dùng gõ đi thẳng vào SQL.
- [x] Mọi trường trong danh mục chạy được trên ClickHouse thật; `%`, `_`, `\`, dấu nháy và xuống dòng khớp đúng nghĩa đen.
- [x] Theo hợp đồng đọc: bản gửi lại không thành sự kiện mới, nội dung lấy theo lần ghi đầu, dữ liệu đang bị chặn hoặc hết hạn không được trả.
- [x] Luật vượt M sự kiện được báo riêng; các luật khác trong lô vẫn có kết quả.
- [x] Phân biệt lát quá nặng, luật hỏng và kho hỏng trên lỗi của ClickHouse.
- [x] Kết quả mang thực thể, mức độ, kết quả xử lý tại máy và đối tượng theo từng lớp sự kiện. Số đo của lô 50 luật ghi vào LLD.

## Comments

**23/12/2026.** `internal/pipe` và `eventread.Scan`. Fuzz `Parse` 4 triệu lượt không lỗi. Năm bài `TestScan…` trên ClickHouse thật và bài phân loại lỗi trên kho giả đều đạt; làm hỏng có chủ đích năm chỗ trong câu SQL thì cả năm bị bắt. Khi đo lại lô 50 luật, tìm thấy và sửa lỗi một luật quá rộng làm cả lô bị coi là quá nặng (`TestScanKeepsOtherRulesWhenOneFloods`). Câu SQL trong LLD mục 4.4 đã chạy trên ClickHouse 26.3. Giới hạn: lỗi "luật hỏng" chỉ kiểm bằng kho giả, vì bộ dịch không sinh ra được câu sai kiểu.
