# 12: Khai máy chủ email và gửi thử

**What to build:** Administrator khai máy chủ SMTP, gõ một địa chỉ rồi bấm gửi thử. Thư thử nằm trong hộp thư giả lập của lab. Xem [spec Phase 5](../spec.md), nhu cầu 23, mục Kết nối ra ngoài.

**Blocked by:** [10 · Nghiệm thu Đợt 1](10-nghiem-thu-dot-1.md), [11 · LLD email](11-lld-email.md)

**Status:** ready-for-agent

- [ ] Đăng nhập được bằng tên và mật khẩu, hoặc không đăng nhập.
- [ ] Máy chủ không hỗ trợ TLS thì bị từ chối. Mật khẩu và nội dung thư không bao giờ đi trên kết nối chưa mã hoá.
- [ ] CA sai, tên máy sai, chứng chỉ hết hạn: Console nêu đúng lý do. Địa chỉ trỏ vào EDR Server bị từ chối như ở ticket 05.
- [ ] Sai mật khẩu, người gửi bị từ chối, người nhận bị từ chối: mỗi ca một lý do riêng.
- [ ] Đổi địa chỉ máy chủ thì mật khẩu đã lưu được xử lý theo LLD của ticket 01.
- [ ] Trang Tích hợp cho cả ba vai trò thấy tình trạng và lỗi gần nhất. Chỉ Administrator có phạm vi toàn bộ nhóm sửa và gửi thử được (Đ30).
- [ ] Mỗi lần đổi cấu hình có bản ghi kiểm toán. Mật khẩu không có trong log, kiểm toán, lỗi hay phản hồi API.

**Theo LLD đã duyệt (28/12/2026):**

- [ ] TLS ngay hoặc STARTTLS bắt buộc; có công tắc Bật như SIEM (Đ20, Đ21).
- [ ] Thăm dò máy chủ 5 phút một lần; tình trạng và lỗi gần nhất theo mục 24 của 06.22.
- [ ] Chạy thử Mailpit làm máy chủ thư giả trước khi dựa vào nó (06.22 việc mở 4).
