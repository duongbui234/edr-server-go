# 13: LLD nhóm và policy

**What to build:** Bản thiết kế chi tiết của cây nhóm và policy, thêm vào LLD luồng 9.3 đã mở ở ticket 01, để người dùng duyệt trước khi viết mã Đợt 2. Xem [spec Phase 4](../spec.md), nhu cầu 29–56, mục Nhóm và policy.

**Blocked by:** [01 · LLD đường gửi xuống và lệnh](01-lld-duong-gui-xuong-va-lenh.md)

**Status:** ready-for-agent

- [ ] Có lược đồ cây nhóm và phiên bản policy, cách tính policy đích, hợp đồng gửi policy và báo trạng thái áp dụng, tuyến API, trang Console.
- [ ] Có cách khoá dữ liệu khi hai Administrator cùng sửa cây hoặc policy, và khi Máy chuyển nhóm lúc policy đang đổi.
- [ ] Chốt điểm (b) ở mục Further Notes của spec: phiên bản của policy đích khi nó phụ thuộc nhiều nhóm, gồm ca khôi phục database làm số phiên bản lùi.
- [ ] Chốt tên các quyền về nhóm và policy đang là đề xuất ở [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 1.2.
- [ ] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [ ] Người dùng đã duyệt. Ticket 14–25 sửa lại nếu LLD đổi yêu cầu.
