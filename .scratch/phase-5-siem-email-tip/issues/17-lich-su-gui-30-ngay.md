# 17: Lịch sử gửi 30 ngày

**What to build:** Có người hỏi vì sao không nhận được thư. Administrator mở lịch sử gửi, tìm địa chỉ của họ và đọc được lý do. Xem [spec Phase 5](../spec.md), nhu cầu 35, mục Email.

**Blocked by:** [16 · Máy chủ email hỏng thì không sót, không dồn dập](16-may-chu-email-hong-khong-sot.md)

**Status:** ready-for-agent

- [ ] Mỗi email có giờ, quy tắc, người nhận, các cảnh báo và kết quả: đang chờ, đã gửi, có thể trùng, không gửi được, bỏ vì quá cũ, bỏ vì cảnh báo đã đóng, hoặc đã gỡ người nhận. Không gửi được thì có lý do; chờ quá 24 giờ là không gửi được với lý do `EXPIRED` (Đ27).
- [ ] Tìm được theo địa chỉ người nhận, lọc được theo quy tắc và kết quả.
- [ ] Đổi tên hoặc xoá quy tắc thì lịch sử cũ vẫn đọc được.
- [ ] Bản ghi quá 30 ngày bị dọn. Việc dọn không chặn việc gửi.
- [ ] SOC Analyst và Read-only không xem được. Gọi thẳng API thì bị từ chối và có bản ghi kiểm toán.
- [ ] Trang có phân trang ổn định khi email mới vẫn tới, và dùng được bằng bàn phím.

**Theo LLD đã duyệt (28/12/2026):**

- [ ] Một dòng là một thư tới một người; thư báo nhóm bị xoá cũng là một dòng.
- [ ] Trang Quy tắc hiện tình trạng gửi 24 giờ qua của từng quy tắc (`rule-health`).
- [ ] Administrator bị giới hạn nhóm không xem được lịch sử (Đ30).
