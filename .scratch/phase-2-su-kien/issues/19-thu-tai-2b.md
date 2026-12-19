# 19: Thử tải mốc 2B

**What to build:** Agent giả lập có chế độ sinh tải và lab chạy ba bài thử tải với 100 Agent để có số đo R6, R7, R9. Xem [spec Phase 2](../spec.md), nhu cầu 8, 58; Q30–Q33; mục “Thử tải Phase 2B” của kế hoạch.

**Blocked by:** [04 · Giới hạn lô, nhịp thử lại và chống quá tải](04-gioi-han-lo-thu-lai-va-qua-tai.md), [14 · Nghiệm thu mốc 2A](14-nghiem-thu-2a.md)

**Status:** ready-for-agent

- [ ] Chế độ tải dùng lại đăng ký, mở phiên, hàng đợi và gửi lô; mỗi Agent có danh tính, chứng chỉ và tệp SQLite riêng; nội dung theo seed, giờ phát sinh lấy lúc chạy; gom tối đa một giây. Fixture KT-05 giữ thời gian cố định cho bài đúng đắn.
- [ ] `make lab-load` (mới) chạy riêng ba bài độc lập trên Compose project tạm: tải đều 15 phút; ngắt mạng 99 Agent trong 5 phút, giữ một Agent gửi đều; dừng ClickHouse 5 phút.
- [ ] Đo `Ack` bằng đồng hồ đơn điệu của simulator. Với ID lấy mẫu, hỏi Event Search mỗi giây tới khi thấy. Đối chiếu ID thực gửi với ID logic trong kho; tách dữ liệu phát sinh khi ngắt khỏi dữ liệu mới.
- [ ] Ngưỡng Q31–Q32: `Ack` p95 ≤ 500 ms, p99 ≤ 2 giây; phát sinh tới tra được p95 ≤ 10 giây; trang 50 dòng trong 24 giờ p95 ≤ 3 giây; bắt kịp trong 5 phút; Máy gửi đều nhận hai `Ack` liên tiếp cách nhau tối đa 5 giây; không mất sự kiện hợp lệ khi còn dung lượng.
- [ ] Báo cáo p50, p95, p99, độ trễ tới kho và tới khi tra được, tốc độ bắt kịp, CPU, RAM, đĩa, số bản sao vật lý và số ID logic. Ghi số đo về 06.4 việc mở 1, 9 và LLD 9.1.
