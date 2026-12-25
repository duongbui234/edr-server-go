# 01: LLD đường gửi xuống và lệnh

**What to build:** Bản thiết kế chi tiết của luồng 9.3 cho phần lệnh, để người dùng duyệt trước khi viết mã Đợt 1. Bản này mở tài liệu LLD luồng 9.3; phần nhóm và policy thêm vào ở ticket 13. Xem [spec Phase 4](../spec.md), nhu cầu 1–28, mục Lệnh và Tương thích với Agent.

**Blocked by:** Không có, làm được ngay.

**Status:** ready-for-agent

- [x] Có hợp đồng của frame gửi xuống, bản ghi kết quả lệnh, topic `agent.cmdresult`, lược đồ PostgreSQL, tuyến API và lỗi trả về, trang Console.
- [x] Có bảng chuyển trạng thái của lệnh: ai chuyển, trong giao dịch nào, và mỗi chỗ tiến trình có thể chết thì lệnh ở trạng thái nào.
- [x] Chốt điểm (a) ở mục Further Notes của spec: còn dùng `last_command_seq` hay không.
- [x] Chốt tên các quyền về lệnh đang là đề xuất ở [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 1.2.
- [ ] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [ ] Người dùng đã duyệt. Ticket 02–12 sửa lại nếu LLD đổi yêu cầu.
