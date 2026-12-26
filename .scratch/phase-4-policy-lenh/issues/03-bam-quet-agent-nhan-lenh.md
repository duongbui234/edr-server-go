# 03: Bấm quét trên trang Máy, Agent nhận lệnh

**What to build:** SOC Analyst mở KT-05, bấm **Quét ngay**, chọn quét nhanh hoặc quét toàn bộ. Lệnh tới Agent đang online và trang Máy đổi từ Chờ gửi sang Đã nhận. Đây là lần đầu server gửi nội dung xuống Agent, nên ticket này mở cả đường: tạo lệnh, thông báo, Gateway lấy nội dung, đẩy frame, Agent xác nhận. Xem [spec Phase 4](../spec.md), nhu cầu 1, 3, 6, 8, 10–12, 23, 27.

**Blocked by:** [02 · Agent giả lập luôn nghe trong khi vẫn gửi](02-agent-gia-lap-luon-nghe.md)

**Status:** ready-for-agent

- [ ] Tạo lệnh ghi lệnh và bản ghi kiểm toán trong một giao dịch. Kiểm toán lỗi thì không có lệnh.
- [ ] Thông báo trên bus không mang nội dung lệnh. Gateway chỉ lấy được lệnh cho đúng cặp Agent và phiên đang giữ.
- [ ] Agent ghi ID lệnh xuống đĩa trước khi xác nhận.
- [ ] Máy có lệnh quét chưa kết thúc thì bấm lần nữa mở lệnh đang có. Hai người bấm cùng lúc chỉ tạo một lệnh.
- [ ] Agent chưa khai hỗ trợ lệnh thì bị từ chối ngay, nêu tên Máy và lý do, kể cả khi Máy đang tắt.
- [ ] Agent bản cũ nối vào server mới thì gửi sự kiện như trước và không nhận frame lạ. Gateway bản cũ bỏ qua loại thông báo mới.
- [ ] Read-only xem được lệnh, không có nút quét, gọi thẳng API nhận 403. SOC Analyst giới hạn nhóm không tạo hay xem được lệnh của Máy ngoài nhóm.
