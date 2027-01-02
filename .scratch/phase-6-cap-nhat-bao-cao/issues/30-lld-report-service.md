# 30: LLD Report Service

**What to build:** Bản thiết kế chi tiết của Report Service: năm mẫu, việc tạo chạy nền, bản số liệu được giữ, PDF và CSV. LLD được duyệt trước khi viết mã của ticket 31–34. Xem [spec Phase 6](../spec.md), nhu cầu 68–76, mục Báo cáo.

**Blocked by:** [25 · LLD dashboard, tiêu chí và số liệu theo ngày](25-lld-dashboard-va-so-lieu-theo-ngay.md)

**Status:** ready-for-agent

- [ ] Có cách đọc trọn 10.000 Máy trong cùng một ảnh chụp database qua nhiều trang gRPC (điểm (g)).
- [ ] Chốt thư viện PDF sau khi thử: giấy phép, phông tiếng Việt nhúng sẵn, bộ nhớ với danh sách dài (điểm (h)).
- [ ] Có bảng trạng thái của một báo cáo, và mỗi chỗ service có thể chết thì báo cáo ra sao.
- [ ] Có cách kiểm phạm vi nhóm ở mọi lần mở và tải, kể cả khi quyền của người xem đổi sau lúc tạo.
- [ ] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [ ] LLD đã duyệt. Ticket 31–34 sửa lại nếu LLD đổi yêu cầu.

**Thêm theo ticket 25, đã duyệt (tự duyệt, 02/01/2027).**

- [ ] Báo cáo đọc xu hướng bằng câu ở [LLD 9.14 mục 5.4](../../../docs/06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md#54-đọc-xu-hướng) và danh sách Máy bằng chuỗi ở [mục 3.2](../../../docs/06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md#32-một-chuỗi-phép-nối-cho-mọi-nơi-dùng), không viết lại tiêu chí nào.
- [ ] Trả lời việc mở 4 của LLD đó: đọc danh sách Máy cùng đánh giá trong một ảnh chụp qua nhiều trang, là điểm (g) ở trên.
