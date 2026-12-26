# 36: Cài lại trên Máy đã huỷ đăng ký

**What to build:** Máy đã huỷ đăng ký được cài lại bằng token còn hiệu lực và vào nhóm của token đó, không phải chờ duyệt. Xem [spec Phase 4](../spec.md), nhu cầu 77.

**Blocked by:** [35 · Huỷ đăng ký trong một bước](35-huy-dang-ky-trong-mot-buoc.md)

**Status:** ready-for-agent

- [ ] Đăng ký lại cùng Máy sau khi huỷ thì vào ngay, có Agent mới và giữ lịch sử của Máy.
- [ ] Máy bị thu hồi khẩn cấp mà chưa huỷ đăng ký thì vẫn phải chờ duyệt như cũ.
- [ ] Yêu cầu đang chờ duyệt lúc Administrator huỷ đăng ký Agent cũ bị đóng ngay; bản cài đó tự đăng ký lại một lần và vào thẳng nếu token còn dùng được (LLD 9.7 Đ4).
- [ ] Bản cài mới không nhận lệnh, ngoại lệ tệp hay bí mật mã gỡ của bản cài cũ.
- [ ] Cài lại đúng lúc đang huỷ đăng ký: kết quả là một trong hai thứ tự, không có trạng thái lẫn.
