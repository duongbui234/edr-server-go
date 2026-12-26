# 26: LLD loại trừ quét, chặn ứng dụng và tệp cách ly

**What to build:** Bản thiết kế chi tiết của luồng 9.4 và hai mục policy còn lại, để người dùng duyệt trước khi viết mã Đợt 3. Xem [spec Phase 4](../spec.md), nhu cầu 57–71, mục Tệp cách ly.

**Blocked by:** [13 · LLD nhóm và policy](13-lld-nhom-va-policy.md)

**Status:** resolved

- [x] Có quy tắc so đường dẫn Windows: hoa thường, dấu gạch chéo, tên ngắn 8.3, đường dẫn mạng, và thư mục có bao gồm thư mục con hay không.
- [x] Có hợp đồng của sự kiện cách ly thêm trường, bản kê, lệnh khôi phục và ngoại lệ tệp; Agent bản cũ vẫn gửi được.
- [x] Chốt điểm (c) ở mục Further Notes của spec: bản kê lớn hơn trần của một bản ghi thì chia thế nào, và mất một phần thì xử lý ra sao.
- [x] Chốt việc mở 5 của [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md): cỡ một lần gửi policy khi có thêm hai danh sách, 500 mục đường dẫn dài có thể tới vài trăm KiB trong một frame.
- [x] Nêu rõ thứ tự ưu tiên giữa loại trừ quét, ngoại lệ tệp và chặn ứng dụng.
- [x] Chốt tên các quyền về tệp cách ly đang là đề xuất ở [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 1.2.
- [x] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [x] Người dùng đã duyệt. Ticket 27–33 sửa lại nếu LLD đổi yêu cầu.

**Kết quả (26/12/2026):** [LLD 9.4](../../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md), người dùng duyệt cả mười một điểm Đ1–Đ11. Sửa theo LLD: ticket 27, 29, 30, 31.
