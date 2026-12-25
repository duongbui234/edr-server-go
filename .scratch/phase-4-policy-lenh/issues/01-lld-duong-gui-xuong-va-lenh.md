# 01: LLD đường gửi xuống và lệnh

**What to build:** Bản thiết kế chi tiết của luồng 9.3 cho phần lệnh, để người dùng duyệt trước khi viết mã Đợt 1. Bản này mở tài liệu LLD luồng 9.3; phần nhóm và policy thêm vào ở ticket 13. Xem [spec Phase 4](../spec.md), nhu cầu 1–28, mục Lệnh và Tương thích với Agent.

**Blocked by:** Không có, làm được ngay.

**Status:** ready-for-agent

- [ ] Có hợp đồng của frame gửi xuống, bản ghi kết quả lệnh, topic `agent.cmdresult`, lược đồ PostgreSQL, tuyến API và lỗi trả về, trang Console.
- [ ] Có bảng chuyển trạng thái của lệnh: ai chuyển, trong giao dịch nào, và mỗi chỗ tiến trình có thể chết thì lệnh ở trạng thái nào.
- [ ] Chốt điểm (a) ở mục Further Notes của spec: còn dùng `last_command_seq` hay không.
- [ ] Chốt tên các quyền về lệnh đang là đề xuất ở [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 1.2.
- [ ] LLD cần container, topic hay luồng khác [04.3](../../../docs/03-kien-truc-backend.md) thì 04.3 sửa trước, kèm ADR nếu quyết định khó đảo ngược.
- [ ] SQL và Protobuf trong bản nháp đã chạy thử; phần đã chạy và chưa chạy ghi trong LLD.
- [ ] Có mục kiểm thử, thứ tự triển khai, đường lùi, việc xảy ra khi khôi phục PostgreSQL, và bảng Việc còn mở. [README của LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) có dòng cho LLD này.
- [ ] Một agent độc lập đã review bản nháp; điểm nêu ra được sửa hoặc ghi lý do.
- [ ] Người dùng đã duyệt. Ticket 02–12 sửa lại nếu LLD đổi yêu cầu.
