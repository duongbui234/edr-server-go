# 08: LLD nâng cấp Agent

**What to build:** Bản thiết kế chi tiết 06.21: phiên bản Agent đích là mục policy, tiến độ của từng Máy, tự ngừng, hạ phiên bản, và giới hạn lượt tải của Gateway. LLD được duyệt trước khi viết mã của ticket 09–14. Xem [spec Phase 6](../spec.md), nhu cầu 15–31, mục Gửi xuống Agent, Nâng cấp Agent.

**Blocked by:** [01 · LLD Update Service và dạng gói](01-lld-update-service.md)

**Status:** ready-for-agent

- [ ] Có hợp đồng mới với Agent: khai hỗ trợ, tiến độ, lỗi, dấu xác nhận hạ phiên bản. Nêu Agent cũ gặp server mới và ngược lại thì sao.
- [ ] Có bảng trạng thái của một Máy khi nâng cấp, và của một phiên bản khi bị ngừng rồi chạy tiếp.
- [ ] Nêu cách bám theo phiên bản thật Agent khai, để gửi lại policy không làm mất tiến độ (điểm (c)).
- [ ] Khôi phục database về lúc đích còn thấp hơn thì không Máy nào tự hạ.
- [ ] Chốt con số giới hạn lượt tải cùng lúc từ phép đo (điểm (i)), và phần nâng cấp của điểm (j).
- [ ] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [ ] LLD đã duyệt. Ticket 09–14 sửa lại nếu LLD đổi yêu cầu.
