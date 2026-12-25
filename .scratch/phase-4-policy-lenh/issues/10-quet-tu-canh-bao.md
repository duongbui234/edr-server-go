# 10: Quét từ cảnh báo

**What to build:** Từ chi tiết một cảnh báo, SOC Analyst ra lệnh quét ngay cho Máy liên quan rồi đi thẳng tới lệnh vừa tạo. Xem [spec Phase 4](../spec.md), nhu cầu 2.

**Blocked by:** [09 · Quét tới 100 Máy một lần](09-quet-nhieu-may.md)

**Status:** ready-for-agent

- [ ] Cảnh báo có nhiều Máy thì chọn được Máy nào cần quét, dùng cùng hộp thoại với trang Máy.
- [ ] Máy đã huỷ đăng ký, đã thay bản cài hoặc ngoài phạm vi thì nêu rõ vì sao không quét được.
- [ ] Lệnh ghi lại cảnh báo đã dẫn tới nó, và mở ngược về cảnh báo được.
- [ ] Read-only không thấy nút quét.
