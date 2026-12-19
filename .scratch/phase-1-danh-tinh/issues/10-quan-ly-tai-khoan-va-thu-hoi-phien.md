# 10: Quản lý tài khoản và thu hồi phiên

**What to build:** Administrator quản lý tài khoản đang hoạt động trên màn hình Người dùng và có thể thu hồi quyền truy cập ngay ở yêu cầu kế tiếp. Xem [spec Phase 1](../spec.md), nhu cầu 3–4, 6, Q3, Q36.

**Blocked by:** [09 · Tạo người dùng và đổi mật khẩu](09-tao-nguoi-dung-va-doi-mat-khau.md)

**Status:** resolved

- [x] Đổi vai trò, khoá, mở khoá, đặt lại mật khẩu, buộc đăng xuất và xoá mềm thực hiện được qua console. API từ chối các vai trò còn lại và yêu cầu thiếu CSRF.
- [x] Kiểm cookie cũ ở một trình duyệt khác sau từng thao tác làm mất hiệu lực phiên. Mở khoá không hồi sinh phiên cũ. Mật khẩu đặt lại buộc đổi trước khi sử dụng API nghiệp vụ.
- [x] Tài khoản đã xoá không đăng nhập được, thông tin nhận dạng vẫn tra được trong lịch sử kiểm toán.
- [x] Không thể khoá thủ công, xoá hoặc hạ quyền Administrator cuối cùng. Thử hai Administrator đồng thời loại quyền của nhau và kiểm vẫn còn người quản trị.
- [x] Mỗi thao tác có bằng chứng kiểm toán đúng người và đối tượng. Thử lỗi ghi và xác nhận thay đổi bị huỷ.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** Màn Người dùng có ngăn chi tiết (bảng + ngăn) với đổi vai trò, khoá, mở khoá, buộc đăng xuất, đặt lại mật khẩu, xoá có bước xác nhận. Bằng chứng: `TestUserAdminHTTPS` (cookie cũ hết hiệu lực sau từng thao tác, mở khoá không hồi sinh phiên, mật khẩu đặt lại chỉ mở phiên hạn chế, tài khoản xoá không đăng nhập được nhưng vẫn trong danh sách và audit, lỗi audit huỷ thao tác, đúng một bản audit mỗi thao tác), `TestLastAdministratorHTTPS` (hai Administrator khoá chéo đồng thời), ca Playwright "quản lý tài khoản từ ngăn chi tiết". Cookie "ở trình duyệt khác" được mô phỏng bằng client HTTP riêng, chưa chạy hai trình duyệt thật.
