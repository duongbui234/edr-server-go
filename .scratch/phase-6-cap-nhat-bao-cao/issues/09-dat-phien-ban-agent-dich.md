# 09: Đặt phiên bản Agent đích cho nhóm

**What to build:** Administrator chọn một phiên bản có trong kho làm đích của nhóm Kế toán, thấy số Máy sẽ nâng cấp rồi mới lưu. Nhóm con kế thừa như lịch quét. Ticket này chưa làm Agent nâng cấp thật. Xem [spec Phase 6](../spec.md), nhu cầu 7, 15–19, 31, mục Gửi xuống Agent, và [06.21](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md) mục 4–6, 14; phần của ticket này ở [06.21 mục 20](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md#20-thứ-tự-làm).

**Blocked by:** [07 · Xoá gói không dùng nữa](07-xoa-goi.md), [08 · LLD nâng cấp Agent](08-lld-nang-cap-agent.md)

**Status:** ready-for-agent

- [ ] Kế thừa, ghi đè, khoá, phiên bản và lịch sử như các mục policy khác.
- [ ] Nhóm chưa đặt thì Agent giữ nguyên. Nhóm con chọn được "Giữ nguyên bản đang chạy" dù nhóm cha đã đặt đích. Nâng cấp server không tự đặt đích cho nhóm nào.
- [ ] Chỉ chọn được phiên bản đang dùng được trong kho.
- [ ] Không xoá được gói đang là đích, và trang Gói cập nhật nói rõ vì sao.
- [ ] Agent chưa khai hỗ trợ thì hiện "Agent chưa hỗ trợ" và không nhận mục này.
- [ ] Mục này không làm trạng thái policy chung của Máy thành chậm áp dụng: danh sách mục dùng để gửi tách khỏi danh sách dùng để tính trạng thái.
- [ ] Một migration tạo đủ các bảng của phần nâng cấp, gồm `agent_upgrade_lock` và cột `agent_restore_mark.upgrades_locked` của khoá sau khi khôi phục database, để ticket 10–14 không sửa lược đồ.
- [ ] Câu tính đích của Agent (06.21 mục 4.2) chưa đọc hai chỗ đó. Ticket 13 thêm phần `restore_locked`, cùng lúc với lệnh khoá và nút mở: đọc sớm hơn thì sau một lần khôi phục lab không ai mở được.
- [ ] Console bản cũ lưu hay quay về một phiên bản policy thì thiết đặt đích không đổi.
- [ ] Chỉ Administrator đặt được; mỗi lần đặt có kiểm toán.
