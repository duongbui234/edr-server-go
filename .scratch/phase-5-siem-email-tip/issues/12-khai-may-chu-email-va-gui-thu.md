# 12: Khai máy chủ email và gửi thử

**What to build:** Administrator khai máy chủ SMTP, gõ một địa chỉ rồi bấm gửi thử. Thư thử nằm trong hộp thư giả lập của lab. Xem [spec Phase 5](../spec.md), nhu cầu 23, mục Kết nối ra ngoài.

**Blocked by:** [10 · Nghiệm thu Đợt 1](10-nghiem-thu-dot-1.md), [11 · LLD email](11-lld-email.md)

**Status:** resolved

- [x] Đăng nhập được bằng tên và mật khẩu, hoặc không đăng nhập.
- [x] Máy chủ không hỗ trợ TLS thì bị từ chối. Mật khẩu và nội dung thư không bao giờ đi trên kết nối chưa mã hoá.
- [x] CA sai, tên máy sai, chứng chỉ hết hạn: Console nêu đúng lý do. Địa chỉ trỏ vào EDR Server bị từ chối như ở ticket 05.
- [x] Sai mật khẩu, người gửi bị từ chối, người nhận bị từ chối: mỗi ca một lý do riêng.
- [x] Đổi địa chỉ máy chủ thì mật khẩu đã lưu được xử lý theo LLD của ticket 01.
- [x] Trang Tích hợp cho cả ba vai trò thấy tình trạng và lỗi gần nhất. Chỉ Administrator có phạm vi toàn bộ nhóm sửa và gửi thử được (Đ30).
- [x] Mỗi lần đổi cấu hình có bản ghi kiểm toán. Mật khẩu không có trong log, kiểm toán, lỗi hay phản hồi API.

**Theo LLD đã duyệt (28/12/2026):**

- [x] TLS ngay hoặc STARTTLS bắt buộc; có công tắc Bật như SIEM (Đ20, Đ21).
- [x] Thăm dò máy chủ 5 phút một lần; tình trạng và lỗi gần nhất theo mục 24 của 06.22.
- [x] Chạy thử Mailpit làm máy chủ thư giả trước khi dựa vào nó (06.22 việc mở 4).

**Kết quả (28/12/2026):** Đã viết migration `00002_email.sql` (trọn DDL mục 20 của [06.22](../../../docs/06-thiet-ke-chi-tiet/22-integration-service.md)); gói `internal/integrationservice/email` (TLS ngay hoặc STARTTLS bắt buộc, lệnh `AUTH` tự viết, mã lỗi, thư thử, máy chủ SMTP giả `smtptest`); ba RPC `GetSmtpConfig`, `SaveSmtpConfig`, `TestSmtp` và `GetOverview.smtp`; vòng thăm dò và theo dõi với cảnh báo `integration.smtp_unreachable`; ba tuyến `/integrations/smtp` ở API Gateway; thẻ và form email trên trang Tích hợp; biến `EDR_INTEGRATION_SERVICE_TIMEZONE`; hai máy chủ thư giả Mailpit trong Compose. Khác LLD ở năm điểm, ghi ở dòng thay đổi ticket 12 của 06.22; việc mở 4 đã chốt. Các ô đã tick kiểm bằng test của gói `email`, test tích hợp `test/integration/integrationservice` (PostgreSQL thật; máy chủ SMTP chạy trong test, còn Mailpit chạy bằng testcontainers với cờ và giới hạn container của Compose) và test vitest, Playwright của Console với API giả.

**Chưa chạy `lab-*`:** khối tạo `mail-tls/` mới thêm vào `scripts/lab-env.sh` chưa chạy lần nào (mới kiểm `bash -n`), nên hai service `mail-receiver`, `mail-receiver-tls` chưa từng được `compose up`; `docker compose config` dựng được. Chưa có: bước khai máy chủ và gửi thử trên `lab-console`, `lab-smoke`; số đo của mục 28; hàng chờ và việc gửi thư cảnh báo (ticket 13).
