# 25: Tự làm mới trang Máy và hết phiên

**What to build:** Người dùng thấy trạng thái Máy cập nhật khi đang xem trang. Để quên tab mở vẫn hết phiên khi không có thao tác của người dùng. Xem [spec Phase 1](../spec.md), nhu cầu 3, 20–21, Q45–Q46 và ca 10.

**Blocked by:** [20 · Hiển thị Máy online và offline](20-hien-thi-may-online-va-offline.md)

**Status:** resolved

- [x] Dùng TanStack Query để làm mới dữ liệu bảng và ngăn chi tiết đang mở. Dùng trình duyệt kiểm tab đang hiển thị tải lại mỗi 30 giây. Khi ẩn thì ngừng tải, khi hiển thị lại thì tiếp tục. Người dùng có nút làm mới thủ công.
- [x] Hiển thị thời điểm tải thành công gần nhất. Mô phỏng lỗi tạm thời và kiểm thời điểm này không bị thay bằng giờ tải thất bại.
- [x] Mỗi lần tải nền vẫn kiểm phiên, quyền và phạm vi nhóm. Tải nền không cập nhật lần hoạt động cuối. Thử đối chiếu với thao tác thật của người dùng theo 06.23.
- [x] Để tự tải đến 30 phút không thao tác theo mặc định, lần gọi tiếp theo nhận 401. Console báo hết phiên và mở đăng nhập. Với 403 giữ phiên và báo thiếu quyền.
- [x] Kiểm thay đổi trạng thái KT-05 xuất hiện ở lần tải thành công tiếp theo, không làm gián đoạn phiên Agent. Dùng đồng hồ kiểm thử để không phải chờ 30 phút thực.
- [x] Tải nền và làm mới thủ công khi ngăn KT-05 mở. Giữ lựa chọn theo định danh Máy, từ khoá, bộ lọc, vị trí cuộn và tiêu điểm. Đổi thứ tự dòng không được đổi Máy đang xem.
- [x] Khi lọc online mà KT-05 chuyển offline, đóng ngăn, bỏ lựa chọn và báo Máy đã rời kết quả. Không tự chọn dòng kế tiếp. Khi mất quyền, xoá chi tiết bị hạn chế. Phản hồi muộn không mở lại ngăn đã đóng.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `machines.spec.ts` (đồng hồ trình duyệt: tải mỗi 30 giây, ngừng khi tab ẩn và tiếp tục khi hiện lại, nút làm mới, giữ giờ tải thành công khi lỗi tạm thời, tải nền không gửi tín hiệu hoạt động còn bấm thật thì có, 30 phút không thao tác nhận 401 và mở đăng nhập, 403 giữ phiên, giữ lựa chọn theo ID Máy, từ khoá, bộ lọc, cuộn và tiêu điểm khi đổi thứ tự dòng, Máy rời bộ lọc Online thì đóng ngăn và không tự chọn dòng khác, phản hồi muộn không mở lại ngăn) và `TestConsoleSessionHTTPS` (GET không gia hạn idle, tín hiệu hoạt động thì có) đạt. `phase1.spec.ts` bước 10 trên lab thật: tải nền tới hết phiên nhận 401 và mở đăng nhập, phiên Agent qua proxy vẫn chạy và Máy vẫn Online khi kiểm bằng phiên Console mới.
