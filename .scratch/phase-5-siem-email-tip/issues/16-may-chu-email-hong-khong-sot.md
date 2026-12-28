# 16: Máy chủ email hỏng thì không sót, không dồn dập

**What to build:** Máy chủ email ngừng cả đêm rồi chạy lại. Đội trực nhận một email gộp cho mỗi quy tắc, không phải vài trăm thư. Xem [spec Phase 5](../spec.md), nhu cầu 36, 37, mục Email và Cảnh báo hệ thống.

**Blocked by:** [15 · Gom email](15-gom-email.md)

**Status:** resolved

- [x] Lỗi tạm thì thử lại, giãn dần. Lỗi hẳn thì ghi là không gửi được. Đứt sau khi máy chủ đã nhận thư thì ghi là có thể trùng.
- [x] Hỏng 23 giờ rồi chạy lại: mỗi quy tắc một email gộp. Hỏng 25 giờ: phần quá 24 giờ bị bỏ và có ghi lại.
- [x] Một người nhận bị từ chối thì những người còn lại vẫn nhận được thư.
- [x] Giết Alert Management, rồi Integration Service, ở từng bước: không sót email. Chỉ trùng khi dừng giữa lúc máy chủ nhận và lúc ghi đã gửi.
- [x] Bản tin tạo quá 24 giờ trước thì không sinh email và có ghi lại. Khôi phục PostgreSQL của Alert Management về ba ngày trước thì không có email nào cho phần đó.
- [x] Hỏng quá 15 phút thì có một cảnh báo hệ thống mức Trung bình, theo cùng cách với SIEM ở ticket 09.
- [x] Máy chủ email treo không làm chậm việc gửi SIEM.

**Theo LLD đã duyệt (28/12/2026):**

- [x] Thử lại theo cặp (quy tắc, người nhận), giãn 10 tới 60 giây; lượt sau mang mọi mục đang chờ (Đ24).
- [x] Lỗi đường và mã `5.7.x` là tạm thời (Đ31). Ba lượt không rõ máy chủ đã nhận chưa thì thôi, ghi `DELIVERY_UNKNOWN` (Đ34).
- [x] Lỗi kho tạm và vĩnh viễn khi ghi kết quả xử theo Đ36, có test bằng trigger.
- [x] "Không gửi được" gồm cả khi mọi người nhận bị từ chối (Đ26). Alert Management có cảnh báo riêng khi không giao được và khi bị từ chối hẳn (Đ18).
- [x] `scripts/lab-restore.sh` chạy `mark_restored` cho database của Integration Service (Đ28).

## Comments

Bằng chứng, rà ở ticket 18 (28/12/2026): `test/integration/integrationservice/email_failure_test.go`, `email_delivery_test.go`, `email_process_test.go`, `smtp_health_test.go`, `test/integration/alertmanagement/email_process_test.go` và `email_end_to_end_test.go` (khôi phục về ba ngày trước). `scripts/lab-restore.sh` có `mark_restored`; `lab-smoke` chạy nó khi hàng chờ email còn trống.
