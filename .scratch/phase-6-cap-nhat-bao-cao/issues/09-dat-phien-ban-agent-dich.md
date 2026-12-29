# 09: Đặt phiên bản Agent đích cho nhóm

**What to build:** Administrator chọn một phiên bản có trong kho làm đích của nhóm Kế toán, thấy số Máy sẽ nâng cấp rồi mới lưu. Nhóm con kế thừa như lịch quét. Ticket này chưa làm Agent nâng cấp thật. Xem [spec Phase 6](../spec.md), nhu cầu 7, 15–19, 31, mục Gửi xuống Agent.

**Blocked by:** [07 · Xoá gói không dùng nữa](07-xoa-goi.md), [08 · LLD nâng cấp Agent](08-lld-nang-cap-agent.md)

**Status:** ready-for-agent

- [ ] Kế thừa, ghi đè, khoá, phiên bản và lịch sử như các mục policy khác.
- [ ] Nhóm chưa đặt thì Agent giữ nguyên. Nâng cấp server không tự đặt đích cho nhóm nào.
- [ ] Chỉ chọn được phiên bản đang dùng được trong kho.
- [ ] Không xoá được gói đang là đích, và trang Gói cập nhật nói rõ vì sao.
- [ ] Agent chưa khai hỗ trợ thì hiện "Agent chưa hỗ trợ" và không nhận mục này.
- [ ] Mục này không làm trạng thái policy chung của Máy thành chậm áp dụng.
- [ ] Chỉ Administrator đặt được; mỗi lần đặt có kiểm toán.
