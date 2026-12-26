# 09: Quét tới 100 Máy một lần

**What to build:** SOC Analyst chọn nhiều Máy trên trang Máy và ra lệnh quét một lần. Mỗi Máy có lệnh riêng và kết quả riêng. Sau khi tạo, Console đưa tới trang Lệnh lọc sẵn theo đợt vừa tạo. Xem [spec Phase 4](../spec.md), nhu cầu 4–8.

**Blocked by:** [08 · Trang Lệnh](08-trang-lenh.md)

**Status:** ready-for-agent

- [ ] Kết quả ghi theo từng Máy: đã tạo, đã có lệnh, chưa hỗ trợ, hoặc ngoài phạm vi. Máy bị từ chối không chặn các Máy khác.
- [ ] Quá 100 Máy thì từ chối cả yêu cầu và không tạo lệnh nào.
- [ ] Gửi lại cùng yêu cầu do mạng chập chờn không tạo thêm lệnh.
- [ ] 100 Máy trong đó có Máy bản cũ và Máy đang quét: mọi Máy hợp lệ đều có lệnh.
- [ ] Mỗi lệnh được tạo có bản ghi kiểm toán.
