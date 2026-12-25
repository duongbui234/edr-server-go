# 10: Quét từ cảnh báo

**What to build:** Từ chi tiết một cảnh báo, SOC Analyst ra lệnh quét ngay cho Máy liên quan rồi đi thẳng tới lệnh vừa tạo. Xem [spec Phase 4](../spec.md), nhu cầu 2. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 4.2, 9 (phần Từ cảnh báo), và bước 9 ở mục 14.

**Blocked by:** [09 · Quét tới 100 Máy một lần](09-quet-nhieu-may.md)

**Status:** ready-for-agent

- [ ] Cảnh báo có nhiều Máy thì chọn được Máy nào cần quét, dùng cùng hộp thoại với trang Máy, kể cả trần 100. Có tối đa 100 bản cài thì chọn sẵn tất cả; nhiều hơn thì không chọn sẵn Máy nào.
- [ ] Chỉ có một Máy và tạo được lệnh thì mở thẳng lệnh đó. Nhiều Máy thì theo quy tắc của ticket 09.
- [ ] Bản cài không còn nhận lệnh (đã bị thay, đã huỷ đăng ký, đã gỡ, chứng chỉ bị thu hồi hoặc hết hạn) thì nêu đúng lý do. Bản cài đã bị thay có liên kết sang trang Máy để quét bản hiện hành.
- [ ] Cảnh báo còn Máy ngoài phạm vi thì chỉ nói là còn, không nêu tên.
- [ ] Lệnh ghi lại cảnh báo đã dẫn tới nó, và mở ngược về cảnh báo được.
- [ ] Read-only không thấy nút quét.
