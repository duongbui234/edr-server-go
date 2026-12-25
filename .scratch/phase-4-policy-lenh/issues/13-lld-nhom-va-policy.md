# 13: LLD nhóm và policy

**What to build:** Bản thiết kế chi tiết của cây nhóm và policy, thêm vào LLD luồng 9.3 đã mở ở ticket 01, để người dùng duyệt trước khi viết mã Đợt 2. Xem [spec Phase 4](../spec.md), nhu cầu 29–56, mục Nhóm và policy.

**Blocked by:** [01 · LLD đường gửi xuống và lệnh](01-lld-duong-gui-xuong-va-lenh.md)

**Status:** ready-for-agent

- [x] Có lược đồ cây nhóm và phiên bản policy, cách tính policy đích, hợp đồng gửi policy và báo trạng thái áp dụng, tuyến API, trang Console.
- [x] Có cách khoá dữ liệu khi hai Administrator cùng sửa cây hoặc policy, và khi Máy chuyển nhóm lúc policy đang đổi.
- [x] Chốt điểm (b) ở mục Further Notes của spec: phiên bản của policy đích khi nó phụ thuộc nhiều nhóm, gồm ca khôi phục database làm số phiên bản lùi.
- [x] Chốt tên các quyền về nhóm và policy đang là đề xuất ở [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 1.2.
- [x] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [ ] Người dùng đã duyệt. Ticket 14–25 sửa lại nếu LLD đổi yêu cầu.

**Tình trạng (25/12/2026):** bản nháp ở [LLD 9.3 mục 17–33](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#phần-hai--nhóm-và-policy), chờ người dùng duyệt chín điểm Đ11–Đ19 và bốn điều dưới bảng ở mục 17.2.
