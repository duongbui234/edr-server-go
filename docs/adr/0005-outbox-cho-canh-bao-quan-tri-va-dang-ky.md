# Lưu cảnh báo quản trị và đăng ký trong cùng giao dịch với quyết định nghiệp vụ

Status: accepted (19/12/2026, vòng 1 Phase 1, Q9)

Nếu KT-05 đăng ký thành công rồi Agent Management dừng trước khi gửi cảnh báo lên `alert`, lần đăng ký lại chỉ trả kết quả cũ. Không có thao tác nào bảo đảm gửi bù cảnh báo. Gửi trước khi commit lại có thể tạo cảnh báo cho lần đăng ký bị huỷ.

Áp dụng Transactional Outbox từ [Phase 1](../04-ke-hoach-trien-khai-backend-va-console.md). Identity & Access ghi cảnh báo khoá tài khoản vào bảng chờ gửi trong database của mình. Agent Management làm tương tự khi đăng ký mới, thay thế Agent hoặc phát hiện nhân bản. Mỗi nơi ghi dòng chờ gửi cùng giao dịch lưu quyết định, theo [ADR 0002](0002-database-va-role-rieng-cho-tung-service.md). Khi từ chối phiên nghi nhân bản, vẫn phải lưu cảnh báo và giữ nguyên phiên đang hoạt động.

Sau commit, tiến trình nền gửi lên `alert` và chỉ đánh dấu đã gửi khi Redpanda xác nhận. Nếu dừng giữa hai bước, tiến trình có thể gửi lại cùng một lần phát sinh. Bên nhận cần phân biệt bản gửi lại với một lần phát sinh mới thuộc cùng cảnh báo. Hợp đồng nhận diện và loại trùng còn mở ở việc 3.2.
