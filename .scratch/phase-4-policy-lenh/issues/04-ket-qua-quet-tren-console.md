# 04: Kết quả quét hiện trên Console

**What to build:** Lệnh quét đi tiếp từ Đã nhận sang Đang chạy rồi Xong hoặc Lỗi. SOC Analyst thấy số tệp đã quét, số phát hiện, giờ bắt đầu và giờ xong trên trang chi tiết lệnh. Trang Máy hiện lần quét gần nhất. Xem [spec Phase 4](../spec.md), nhu cầu 12, 13 và phần "lần quét gần nhất" của 15. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 5.2, 6.1, 6.2, 6.4, 9, và bước 3 ở mục 14.

**Blocked by:** [03 · Bấm quét trên trang Máy, Agent nhận lệnh](03-bam-quet-agent-nhan-lenh.md)

**Status:** resolved

- [x] Số tệp và số phát hiện có ngay khi lệnh chuyển sang Xong, không chờ báo cáo quét. Kết quả lệnh tới trùng hoặc đảo thứ tự vẫn ra cùng một hồ sơ.
- [x] Agent Management đọc `agent.scan` bằng consumer group riêng. "Lần quét gần nhất" trên trang Máy có giờ xong, số tệp, số phát hiện và nguồn; gồm cả lần quét của Agent bản cũ.
- [x] Báo cáo quét tới trùng, tới muộn hoặc thiếu giờ không làm sai lần quét gần nhất. Báo cáo hỏng không làm nghẽn việc đọc các bản tin sau và có số đo.
- [x] Báo cáo quét ghi nguồn là lệnh kèm mã lệnh. Báo cáo của Agent bản cũ, không có trường mới, vẫn được nhận. Sự kiện quét trong kho mang đúng nguồn và mã lệnh.
- [x] Agent báo lỗi thì Console hiện lý do.
- [x] Phát hiện trong lần quét vẫn thành cảnh báo như ở Phase 3. Bộ quét giả xếp phát hiện vào luồng ALERT như Phase 3; kiểm trọn đường tới trang Cảnh báo và kho sự kiện ở `lab-smoke` của ticket 12.
- [x] Đổi cùng mã: khối Protobuf SCAN ở 06.4 và khối quản trị Agent ở 06.11.
