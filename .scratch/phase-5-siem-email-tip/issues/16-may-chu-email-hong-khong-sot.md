# 16: Máy chủ email hỏng thì không sót, không dồn dập

**What to build:** Máy chủ email ngừng cả đêm rồi chạy lại. Đội trực nhận một email gộp cho mỗi quy tắc, không phải vài trăm thư. Xem [spec Phase 5](../spec.md), nhu cầu 36, 37, mục Email và Cảnh báo hệ thống.

**Blocked by:** [15 · Gom email](15-gom-email.md)

**Status:** ready-for-agent

- [ ] Lỗi tạm thì thử lại, giãn dần. Lỗi hẳn thì ghi là không gửi được. Đứt sau khi máy chủ đã nhận thư thì ghi là có thể trùng.
- [ ] Hỏng 23 giờ rồi chạy lại: mỗi quy tắc một email gộp. Hỏng 25 giờ: phần quá 24 giờ bị bỏ và có ghi lại.
- [ ] Một người nhận bị từ chối thì những người còn lại vẫn nhận được thư.
- [ ] Giết Alert Management, rồi Integration Service, ở từng bước: không sót email. Chỉ trùng khi dừng giữa lúc máy chủ nhận và lúc ghi đã gửi.
- [ ] Bản tin tạo quá 24 giờ trước thì không sinh email và có ghi lại. Khôi phục PostgreSQL của Alert Management về ba ngày trước thì không có email nào cho phần đó.
- [ ] Hỏng quá 15 phút thì có một cảnh báo hệ thống mức Trung bình, theo cùng cách với SIEM ở ticket 09.
- [ ] Máy chủ email treo không làm chậm việc gửi SIEM.

**Theo LLD đã duyệt (28/12/2026):**

- [ ] Thử lại theo cặp (quy tắc, người nhận), giãn 10 tới 60 giây; lượt sau mang mọi mục đang chờ (Đ24).
- [ ] Lỗi đường và mã `5.7.x` là tạm thời (Đ31). Ba lượt không rõ máy chủ đã nhận chưa thì thôi, ghi `DELIVERY_UNKNOWN` (Đ34).
- [ ] Lỗi kho tạm và vĩnh viễn khi ghi kết quả xử theo Đ36, có test bằng trigger.
- [ ] "Không gửi được" gồm cả khi mọi người nhận bị từ chối (Đ26). Alert Management có cảnh báo riêng khi không giao được và khi bị từ chối hẳn (Đ18).
- [ ] `scripts/lab-restore.sh` chạy `mark_restored` cho database của Integration Service (Đ28).
