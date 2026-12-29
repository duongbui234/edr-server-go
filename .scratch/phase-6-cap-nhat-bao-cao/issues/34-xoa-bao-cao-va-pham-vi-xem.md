# 34: Xoá báo cáo và giới hạn người xem

**What to build:** SOC Analyst xoá báo cáo của mình, Administrator xoá được của mọi người. Người ngoài phạm vi nhóm không mở được báo cáo dù biết ID. Xem [spec Phase 6](../spec.md), nhu cầu 75, 76, Q12, Q27.

**Blocked by:** [31 · Tạo báo cáo tình trạng bảo vệ và xem trên màn hình](31-bao-cao-tinh-trang-bao-ve.md)

**Status:** ready-for-agent

- [ ] Phạm vi nhóm được kiểm ở danh sách, lúc mở và lúc tải, theo quyền hiện tại của người xem.
- [ ] Báo cáo quá 90 ngày tự xoá.
- [ ] Tạo, tải, xoá đều có kiểm toán, kể cả lần bị từ chối.
- [ ] Xoá lúc báo cáo đang tạo thì việc tạo dừng, không sinh lại báo cáo đã xoá.
