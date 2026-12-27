# 19: LLD nguồn IoC và tệp STIX

**What to build:** Bản thiết kế chi tiết của nguồn TAXII và tệp STIX. Phần kéo thêm vào LLD của ticket 01, phần danh sách và đọc STIX thêm vào [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md). Người dùng duyệt trước khi viết mã Đợt 3. Xem [spec Phase 5](../spec.md), nhu cầu 38–51, mục Nguồn IoC và STIX.

**Blocked by:** [01 · LLD Integration Service và gửi SIEM](01-lld-integration-service-va-siem.md)

**Status:** ready-for-agent

- [ ] Có bảng trạng thái của nguồn (vừa khai, đã kéo thử, đang bật, đang tắt) và của một lần kéo. Mỗi chỗ tiến trình có thể chết thì nêu danh sách đang dùng và mốc kéo ở đâu.
- [ ] Có hợp đồng nạp một bản kéo 20.000 IoC sang Detection engine và thay danh sách trong một giao dịch.
- [ ] Có quy tắc đọc mẫu STIX: nhận gì, bỏ gì, đếm theo lý do nào. Quy tắc nằm ở một chỗ, dùng cho cả nguồn lẫn tệp.
- [ ] Nêu mức độ và hạn của IoC trong tệp STIX nhập tay lấy từ đâu.
- [ ] Có giới hạn cho máy chủ TAXII xấu hoặc hỏng: phản hồi quá lớn, phân trang không hết, chuyển hướng sang máy chủ khác khi đang mang mật khẩu.
- [ ] Chốt điểm (e), (f) ở mục Further Notes của spec, và phần mốc kéo của điểm (g).
- [ ] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [ ] Người dùng đã duyệt. Ticket 20–27 sửa lại nếu LLD đổi yêu cầu.
