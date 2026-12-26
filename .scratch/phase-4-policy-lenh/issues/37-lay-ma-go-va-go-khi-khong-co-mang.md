# 37: Lấy mã gỡ, gỡ khi không có mạng

**What to build:** Administrator lấy mã gỡ cho một bản cài kèm lý do và hạn. Người ở tại Máy gõ mã và gỡ được Agent dù Máy không có mạng. Xem [ADR 0016](../../../docs/adr/0016-ma-go-tu-mang-gio-het-han.md). Xem [spec Phase 4](../spec.md), nhu cầu 80–83.

**Blocked by:** [35 · Huỷ đăng ký trong một bước](35-huy-dang-ky-trong-mot-buoc.md)

**Status:** ready-for-agent

- [ ] Hạn chọn từ 1 giờ tới 7 ngày, mặc định 24 giờ. Mã chỉ hiện một lần, tải lại trang không thấy nữa.
- [ ] Agent giả lập không có mạng: mã đúng thì gỡ được; mã hết hạn, mã của Agent khác và mã bị sửa giờ đều bị từ chối.
- [ ] Agent từng xác nhận đã lưu bí mật và khai biết kiểm mã thì lấy được mã, kể cả khi đã huỷ đăng ký, bị thu hồi hoặc bị thay thế.
- [ ] Agent chưa từng xác nhận đã lưu bí mật thì không lấy được mã, Console nói vì sao và nên làm gì.
- [ ] Server lưu giờ cấp, hạn, người cấp và lý do, không lưu mã. Kiểm toán hỏng thì không cấp.
- [ ] Tìm bí mật và mã gỡ trong log, bus và kiểm toán: không có.
- [ ] Gõ sai 5 lần thì Agent khoá 15 phút, khởi động lại hay chỉnh giờ không xoá được khoá. Gỡ thì xoá cả khu cách ly, và hộp lấy mã nói trước điều đó (LLD 9.7 Đ1, Đ9).
- [ ] Phần tạo và kiểm mã có fuzz. SOC Analyst và Read-only nhận 403.
