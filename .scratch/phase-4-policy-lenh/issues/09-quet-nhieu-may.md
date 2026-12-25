# 09: Quét tới 100 Máy một lần

**What to build:** SOC Analyst chọn nhiều Máy trên trang Máy và ra lệnh quét một lần. Mỗi Máy có lệnh riêng và kết quả riêng. Mọi Máy đều được tạo lệnh thì Console đưa tới trang Lệnh lọc sẵn theo đợt. Có Máy bị từ chối hoặc đã có lệnh thì hộp thoại ở lại để người dùng đọc kết quả từng Máy. Xem [spec Phase 4](../spec.md), nhu cầu 4–8. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 4.2, 4.3, 9, và bước 8 ở mục 14.

**Blocked by:** [08 · Trang Lệnh](08-trang-lenh.md)

**Status:** ready-for-agent

- [ ] Kết quả ghi theo từng Máy: đã tạo, đã có lệnh, chưa hỗ trợ, không còn nhận lệnh, hoặc ngoài phạm vi. Máy bị từ chối không chặn các Máy khác.
- [ ] Hộp thoại nêu tên từng Máy bị từ chối và lý do, liên kết sang lệnh đang có, kèm nút xem các lệnh đã tạo.
- [ ] Quá 100 Máy thì nút **Quét** trong hộp thoại tắt và nêu trần, dù mở từ đâu. Gọi thẳng API thì cả yêu cầu bị từ chối và không tạo lệnh nào.
- [ ] Gửi lại cùng yêu cầu do mạng chập chờn không tạo thêm lệnh. Đổi Máy, kiểu quét hay hạn rồi gửi thì là yêu cầu mới.
- [ ] 100 Máy trong đó có Máy bản cũ và Máy đang quét: mọi Máy hợp lệ đều có lệnh.
- [ ] Mỗi lệnh được tạo có bản ghi kiểm toán.
