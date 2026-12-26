# 35: Huỷ đăng ký trong một bước

**What to build:** Administrator huỷ đăng ký một Agent kèm lý do, dù Máy đang bật hay tắt. Server ngừng nhận dữ liệu của Agent đó ngay. Xem [ADR 0015](../../../docs/adr/0015-huy-dang-ky-co-hieu-luc-ngay-o-server.md). Xem [spec Phase 4](../spec.md), nhu cầu 72–76, 78, 79, 88.

**Blocked by:** [12 · Nghiệm thu Đợt 1](12-nghiem-thu-dot-1.md), [34 · LLD huỷ đăng ký và mã gỡ](34-lld-huy-dang-ky-va-ma-go.md)

**Status:** ready-for-agent

- [ ] Đổi trạng thái, thu hồi chứng chỉ, huỷ lệnh đang chờ, kiểm toán và dòng cảnh báo nằm trong một giao dịch. Kiểm toán hỏng thì không huỷ.
- [ ] Máy đang online bị đóng phiên với lý do đã huỷ đăng ký. Máy đang tắt nối lại thì bị từ chối.
- [ ] Agent dọn chứng chỉ, ngừng nối lại, và giữ bí mật mã gỡ.
- [ ] Console ghi "Đã huỷ đăng ký ở server" và nhắc rằng phần mềm còn trên Máy cho tới khi gỡ.
- [ ] Sự kiện, cảnh báo và lịch sử lệnh cũ vẫn tra được.
- [ ] Sinh đúng một cảnh báo mức Thấp.
- [ ] Agent đã bị thu hồi khẩn cấp vẫn huỷ đăng ký được sau đó. Thu hồi khẩn cấp vẫn chạy khi kiểm toán hỏng.
- [ ] Huỷ hai lần hoặc hai người cùng huỷ thì chỉ có một kết quả. SOC Analyst và Read-only nhận 403.
