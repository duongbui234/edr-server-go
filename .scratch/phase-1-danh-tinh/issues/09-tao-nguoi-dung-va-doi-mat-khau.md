# 09: Tạo người dùng và đổi mật khẩu

**What to build:** Administrator tạo tài khoản từ màn hình Người dùng. Người dùng đăng nhập với mật khẩu tạm, đổi mật khẩu và đăng nhập lại để bắt đầu làm việc. Xem [spec Phase 1](../spec.md), nhu cầu 2, 4, 8, Q3–Q4, Q12, Q46.

**Blocked by:** [08 · Đăng nhập và đăng xuất Web Console](08-dang-nhap-va-dang-xuat-console.md)

**Status:** resolved

- [x] Tạo và liệt kê tài khoản theo ba vai trò cố định Administrator, SOC Analyst, Read-only. Hai vai trò sau bị chặn ở API quản trị kể cả khi gọi thẳng với CSRF hợp lệ.
- [x] Phiên dùng mật khẩu tạm chỉ được đổi mật khẩu. Thử gọi API Máy trước khi đổi, kiểm bị chặn, sau đó đổi thành công và đăng nhập lại bằng mật khẩu mới.
- [x] Người dùng cả ba vai trò tự đổi mật khẩu phải nhập đúng mật khẩu cũ. Kiểm mật khẩu ngắn hơn ngưỡng, mật khẩu 64 ký tự và trường hợp nhập sai mật khẩu cũ.
- [x] Đổi thành công huỷ các phiên liên quan. Dùng lại cookie cũ thất bại. Không tự nâng vai trò khi sửa dữ liệu gửi lên.
- [x] Kiểm qua trình duyệt và API. Gây lỗi ghi kiểm toán khi tạo tài khoản và đổi mật khẩu, dữ liệu cũ được giữ nguyên. Không xuất hiện mật khẩu trong phản hồi danh sách, log hay kiểm toán.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestUserAdminHTTPS`, `TestLastAdministratorHTTPS` và Playwright đạt: hai vai trò thường nhận 403 ở API quản trị dù đủ CSRF; lỗi audit khi tạo tài khoản hay tự đổi mật khẩu trả 503 và giữ nguyên dữ liệu; thân yêu cầu kèm `role` bị từ chối 400. Mã lỗi console đã đổi sang `NAME_ALREADY_EXISTS`, `VALIDATION_FAILED` theo 06.23. Chưa có API Máy nên ca "gọi API Máy trước khi đổi mật khẩu" dùng `GET /auth/session` (403 `PASSWORD_CHANGE_REQUIRED`) thay thế.
