# 03: Đối chiếu mốc khi mở phiên và từ chối hàng đợi đã nghỉ

**What to build:** Khi mở phiên, Agent Management đối chiếu mốc từng luồng với epoch và mốc Agent báo, ghi khoảng mất loại 2 và 3, và từ chối hàng đợi đã nghỉ. Xem [spec Phase 2](../spec.md), nhu cầu 18–21, 26; Q6, Q13, Q49; 06.1 “Mở phiên và đối chiếu mốc”; bảng tình huống ở việc 2.4 của kế hoạch.

**Blocked by:** [01 · Agent Management sở hữu mốc nhận](01-agent-management-so-huu-moc-nhan.md)

**Status:** ready-for-agent

- [ ] Bảng khoảng mất theo DDL 06.1: ba loại, khoảng nào cũng gắn phiên. Bảng epoch lưu mọi epoch đã thấy; đổi epoch nghỉ epoch cũ trong cùng giao dịch, mỗi Agent tối đa một epoch hiện hành.
- [ ] Đủ các hàng của bảng mở phiên: chưa có hàng tiến độ với N = 0 và N > 0; epoch khác, kể cả mốc cũ bằng MaxInt64 (không tạo khoảng rỗng); cùng epoch với N cao hơn; cùng epoch với N không cao hơn. Mỗi ca kiểm `HelloResult` và khoảng đã ghi qua interface của Agent Management.
- [ ] `Hello` mang epoch đã nghỉ: rollback, không đổi phiên, mốc, chỗ giữ hay khoảng. Gateway gửi `SessionClosed` với lý do mới `QUEUE_EPOCH_RETIRED`; Agent cũ chưa biết giá trị này xử lý như lý do không xác định.
- [ ] Simulator nhận `QUEUE_EPOCH_RETIRED` thì không gửi lại hàng đợi đó: tạo hàng đợi mới, đánh số từ 1, ghi log số bản ghi bỏ lại và nối lại theo lịch Q34.
- [ ] Ca ảnh đĩa: hàng đợi A với mốc 43 rồi 30, gửi lại sau khi Agent đã dùng B và Máy đã đổi nhóm. Không có chỗ giữ mới cho A, 31–43 không được ghi lại lên bus, simulator gửi tiếp bằng hàng đợi mới.
- [ ] Agent tạo lại hàng đợi: envelope của bản ghi số 1 mới mang epoch mới, nên định danh khác bản ghi cũ cùng số.
