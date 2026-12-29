# 02: Công cụ đóng gói và ký

**What to build:** Bên phát hành chạy một lệnh để sinh khoá, đóng gói, ký và xem lại một gói bất kỳ trong ba loại. Server và Agent giả lập dùng đúng phần mã này để kiểm gói. Theo [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md) mục 4. Xem [spec Phase 6](../spec.md), nhu cầu 2, 12, mục Gói và chữ ký số.

**Blocked by:** [01 · LLD Update Service và dạng gói](01-lld-update-service.md)

**Status:** ready-for-agent

- [ ] Sinh khoá không ghi đè tệp đã có, và khoá bí mật chỉ chủ tệp đọc được.
- [ ] Đóng gói từ chối ngay những gì server sẽ từ chối: tên tệp lạ, phiên bản sai khuôn, quá cỡ.
- [ ] Ký thêm bằng khoá thứ hai mà không phải đóng gói lại. Chỉ tin một trong hai khoá thì gói vẫn đạt.
- [ ] Sửa một bit bất kỳ ở phần đầu, hoặc cắt cụt ở bất kỳ độ dài nào, thì gói bị từ chối. Bộ đọc có bài fuzz và không panic.
- [ ] Gói ký bằng khoá của loại khác bị từ chối với lý do riêng.
- [ ] Khoá do OpenSSL sinh và khoá do `edr-package keygen` sinh được đọc như nhau, vì lab sinh khoá bằng OpenSSL (06.20 mục 14).
