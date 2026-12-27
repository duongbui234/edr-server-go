# 09: Biết SIEM đang hỏng

**What to build:** SIEM ngừng quá 15 phút thì SOC Analyst thấy một cảnh báo hệ thống. Mở trang Tích hợp, người dùng Read-only cũng biết nó hỏng từ lúc nào, vì sao và còn bao nhiêu bản tin chờ. Xem [spec Phase 5](../spec.md), nhu cầu 20, 21, mục Cảnh báo hệ thống.

**Blocked by:** [07 · SIEM hỏng rồi chạy lại thì không sót](07-siem-hong-roi-chay-lai-khong-sot.md)

**Status:** ready-for-agent

- [ ] Trang Tích hợp có trạng thái, giờ gửi được gần nhất, lỗi gần nhất, số bản tin chờ và bản tin chờ cũ nhất. Cả ba vai trò xem được.
- [ ] Hỏng dưới 15 phút thì không có cảnh báo. Quá 15 phút thì có đúng một cảnh báo mức Trung bình. Bản tin chờ cũ quá 5 ngày thì có cảnh báo mức Cao.
- [ ] SIEM đang tắt thì không bị coi là hỏng.
- [ ] SIEM chập chờn không sinh một loạt cảnh báo.
- [ ] Cảnh báo đi qua outbox, cùng giao dịch với lần đổi trạng thái. Giết Integration Service ở giữa thì không mất và không thành hai cảnh báo.
- [ ] Mọi tài khoản thấy cảnh báo này, kể cả tài khoản giới hạn nhóm.
- [ ] Các mốc thời gian được thử bằng đồng hồ tiêm vào, không chờ thật.
- [ ] SIEM không đóng theo yêu cầu cũng bị coi là hỏng. Bản tin chờ đã bị topic xoá thì có cảnh báo mức Cao (06.22 mục 8).
- [ ] Lần gửi lại đã huỷ hay đã hỏng không làm sinh hay làm mất cảnh báo tồn (06.22 mục 8).
- [ ] Đổi cùng mã: bảng cảnh báo hệ thống ở [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 3.2.
