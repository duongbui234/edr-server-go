# 11: Khoá đăng nhập sai và gửi cảnh báo

**What to build:** Khi đăng nhập sai liên tiếp, Identity & Access khoá tạm tài khoản và gửi cảnh báo lên Redpanda. Người vận hành có thể kiểm chứng hệ thống gửi bù sau gián đoạn. Xem [spec Phase 1](../spec.md), nhu cầu 5, 25–26, Q9, Q12, Q34, Q36.

**Blocked by:** [08 · Đăng nhập và đăng xuất Web Console](08-dang-nhap-va-dang-xuat-console.md)

**Status:** resolved

- [x] Với cấu hình lab, kiểm trước lần sai thứ 5, tại lần thứ 5, trong và sau 15 phút khoá. Lần đăng nhập đúng trước ngưỡng ngắt chuỗi sai. Thông báo lỗi đăng nhập vẫn dùng nội dung chung.
- [x] Khoá tạm vẫn áp dụng cho Administrator cuối cùng. Khi nơi ghi kiểm toán lỗi, yêu cầu sai vẫn bị từ chối, bộ đếm và khoá vẫn có hiệu lực, có log và metric báo sự cố.
- [x] Lưu quyết định khoá và dòng chờ gửi trong cùng giao dịch theo ADR 0005. Kiểm toán thất bại theo 06.23. Không phát sinh cảnh báo cho quyết định đã bị huỷ.
- [x] Dùng Redpanda thật, dừng tiến trình sau commit trước khi gửi rồi khởi động lại. Thấy cảnh báo trên alert. Chỉ đánh dấu đã gửi sau khi broker xác nhận.
- [x] Dừng sau khi broker nhận nhưng trước khi đánh dấu. Bản gửi lại giữ nguyên ID lần phát sinh. Hai lần khoá khác nhau có ID lần phát sinh khác nhau dù thuộc cùng cảnh báo.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestLoginLockoutHTTPS` (đồng hồ điều khiển được: lần đúng ngắt chuỗi, khoá ở lần 5 kể cả khi audit lỗi, khoá Administrator duy nhất, mở lại đúng sau 15 phút, một dòng outbox) và `TestAccountLockOutbox` với Redpanda thật (gửi bù sau gián đoạn, lỗi sau ACK giữ ID lần phát sinh) đạt. Smoke thấy cảnh báo trên topic `alert` sau lần sai thứ 5. Log và metric khi audit lỗi có trong mã (`audit.Recorder`), test chưa khẳng định giá trị metric.
