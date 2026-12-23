# 04: Trang Cảnh báo: danh sách và chi tiết

**What to build:** Người dùng mở trang Cảnh báo, thấy cảnh báo mới nhất trước và mở được chi tiết. Dữ liệu ban đầu là cảnh báo quản trị đã có từ Phase 1. Xem [spec Phase 3](../spec.md), nhu cầu 11, 23–26, và [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 6.1–6.4, 9, 10.

**Blocked by:** Không có, làm được ngay.

**Status:** ready-for-agent

- [ ] Danh sách mở sẵn bộ lọc "chưa đóng", sắp theo giờ nhận, có trang sau và tự làm mới 30 giây khi đang ở trang đầu.
- [ ] Đăng nhập sai năm lần trong lab: trang có cảnh báo "Tài khoản quản trị bị khoá tạm".
- [ ] Chi tiết hiện tóm tắt, thực thể, Máy, đối tượng và nhịp xuất hiện. Cảnh báo chưa đủ hiện "từ N lần trở lên".
- [ ] Cả ba vai trò xem được. Người chỉ có một nhóm chỉ thấy cảnh báo chạm Máy của nhóm mình, kể cả khi biết ID.
- [ ] Cảnh báo tạo sau bản sao lưu xuất hiện lại trên trang sau khi khôi phục database.
- [ ] Phân biệt đang tải, trống và lỗi tải. Dùng được bằng bàn phím.
