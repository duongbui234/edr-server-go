# 08: LLD nâng cấp Agent

**What to build:** Bản thiết kế chi tiết 06.21: phiên bản Agent đích là mục policy, tiến độ của từng Máy, tự ngừng, hạ phiên bản, và giới hạn lượt tải của Gateway. LLD được duyệt trước khi viết mã của ticket 09–14. Xem [spec Phase 6](../spec.md), nhu cầu 15–31, mục Gửi xuống Agent, Nâng cấp Agent.

**Blocked by:** [01 · LLD Update Service và dạng gói](01-lld-update-service.md)

**Status:** ready-for-agent

- [x] Có hợp đồng mới với Agent: khai hỗ trợ, tiến độ, lỗi, dấu xác nhận hạ phiên bản. Nêu Agent cũ gặp server mới và ngược lại thì sao.
- [x] Có bảng trạng thái của một Máy khi nâng cấp, và của một phiên bản khi bị ngừng rồi chạy tiếp.
- [x] Nêu cách bám theo phiên bản thật Agent khai, để gửi lại policy không làm mất tiến độ (điểm (c)).
- [x] Khôi phục database về lúc đích còn thấp hơn thì không Máy nào tự hạ.
- [x] Chốt con số giới hạn lượt tải cùng lúc từ phép đo (điểm (i)), và phần nâng cấp của điểm (j).
- [ ] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [ ] LLD đã duyệt. Ticket 09–14 sửa lại nếu LLD đổi yêu cầu.

**Tiến độ (30/12/2026):** [06.21](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md) viết xong cùng [ADR 0022](../../../docs/adr/0022-agent-hoi-truoc-khi-nang-cap.md), **chưa duyệt**. Đã qua bốn vòng review; vòng bốn còn 2 lỗi chặn, đã sửa và người viết tự kiểm, nhưng chưa có người soát lại phần sửa. Còn một vòng soát hẹp ở mục 4.1, 4.2, 6.1, 7.2, 7.3, 8.2–8.4, 9.1, 9.4, 10 thì đủ điều kiện duyệt. Ba điểm chờ người dùng trả lời (đã hỏi 30/12/2026): Đ10, lỗi vì im lặng ở mục 7.2, việc mở 2. Sửa theo LLD: ticket 09–14; ticket 14 nay chờ thêm ticket 12. Con số 32 lượt tải đo bằng chương trình tạm, ticket 11 đo lại bằng `lab-load`.
