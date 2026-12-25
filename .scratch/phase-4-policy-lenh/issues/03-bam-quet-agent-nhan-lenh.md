# 03: Bấm quét trên trang Máy, Agent nhận lệnh

**What to build:** SOC Analyst mở KT-05, bấm **Quét ngay**, chọn quét nhanh hoặc quét toàn bộ. Console mở trang chi tiết của lệnh. Lệnh tới Agent đang online và trang đó tự đổi từ Chờ gửi sang Đã nhận. Đây là lần đầu server gửi nội dung xuống Agent, nên ticket này mở cả đường: tạo lệnh, thông báo, Gateway lấy nội dung, đẩy frame, Agent xác nhận qua topic kết quả lệnh. Xem [spec Phase 4](../spec.md), nhu cầu 1, 3, 6, 8, 10–12, 23, 27. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 3, 4, 5.1, 5.2, 5.4, 6 (trừ 6.2), 8, 9, và bước 2 ở mục 14.

**Blocked by:** [02 · Agent giả lập luôn nghe trong khi vẫn gửi](02-agent-gia-lap-luon-nghe.md)

**Status:** ready-for-agent

- [ ] Tạo lệnh ghi lệnh và bản ghi kiểm toán trong một giao dịch. Kiểm toán lỗi thì không có lệnh.
- [ ] Thông báo trên bus không mang nội dung lệnh. Gateway chỉ lấy được lệnh cho đúng cặp Agent và phiên đang giữ.
- [ ] Agent ghi ID lệnh xuống đĩa trước khi xác nhận.
- [ ] Xác nhận đi trên luồng riêng của kết quả lệnh, dùng cùng quy tắc giữ chỗ, mốc và `Ack` với các luồng khác. Topic `agent.cmdresult` được tạo và phân quyền như các topic đang có.
- [ ] Bản tin kết quả lệnh sai hợp đồng, mã lệnh không có hoặc của Agent khác thì không làm nghẽn việc đọc các bản tin sau và có số đo. PostgreSQL dừng thì bên đọc chờ, không bỏ bản tin.
- [ ] Máy có lệnh quét chưa kết thúc thì bấm lần nữa mở lệnh đang có. Hai người bấm cùng lúc chỉ tạo một lệnh.
- [ ] Trang chi tiết lệnh tự làm mới khi lệnh chưa kết thúc. Có địa chỉ mở thẳng ngăn chi tiết của một Máy, để lệnh dẫn về Máy được.
- [ ] Agent chưa khai hỗ trợ lệnh thì bị từ chối ngay, nêu tên Máy và lý do, kể cả khi Máy đang tắt.
- [ ] Agent bản cũ nối vào server mới thì gửi sự kiện như trước và không nhận frame lạ. Gateway bản cũ bỏ qua loại thông báo mới.
- [ ] Read-only xem được lệnh, không có nút quét, gọi thẳng API nhận 403. SOC Analyst giới hạn nhóm không tạo hay xem được lệnh của Máy ngoài nhóm.
- [ ] Đổi cùng mã: khối Protobuf ở 06.1 và 06.11, `lab/mtls/uplink.proto`, `buf.yaml`, `scripts/proto-sync.sh` (thêm `agent_command.proto` của LLD 9.3), bảng RPC ở 06.23 mục 1.1. Phần chữ của các tài liệu này đã sửa ở ticket 01.
