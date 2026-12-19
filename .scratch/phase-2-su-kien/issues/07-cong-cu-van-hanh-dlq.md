# 07: Công cụ vận hành DLQ

**What to build:** Người vận hành có công cụ dòng lệnh để thống kê, xem, chạy thử và phát lại DLQ có kiểm toán, kể cả khi topic nguồn đã hết hạn. Xem [spec Phase 2](../spec.md), nhu cầu 29–30; Q23–Q24; LLD 9.1 mục 3.1.

**Blocked by:** [06 · Đưa bản ghi lỗi vào DLQ mà không vượt offset](06-dlq-cho-ban-ghi-loi.md)

**Status:** ready-for-agent

**Quyết định 20/12/2026 (người dùng):** bản ghi DLQ của sự kiện giữ nguyên envelope và index gốc (xem ticket 06). Công cụ cắt đúng byte phần tử từ payload gốc khi xem và phát lại, không mã hoá lại.

- [ ] Thống kê theo nguồn và mã lỗi; xem một bản ghi theo toạ độ. Công cụ dùng quyền riêng; không có đường nào qua Web Console.
- [ ] Chạy thử không tạo sự kiện. Phát lại một phạm vi đã chọn sau khi sửa quy tắc ánh xạ, với thời hạn lưu rút ngắn để topic nguồn đã hết hạn: sự kiện giữ đúng ID, nhóm, tên Máy và giờ nhận.
- [ ] Ghi kiểm toán thao tác phát lại: người thực hiện, phạm vi, kết quả. Không tự phát lại, không tạo vòng lặp; bản ghi DLQ giữ tới hạn lưu kể cả khi đã xử lý thành công.
