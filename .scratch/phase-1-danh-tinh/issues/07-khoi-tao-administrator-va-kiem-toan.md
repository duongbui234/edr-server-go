# 07: Khởi tạo Administrator và ghi kiểm toán

**What to build:** Người triển khai dùng Identity & Access để tạo Administrator đầu tiên một lần. Thao tác này chứng minh đường ghi kiểm toán dùng chung hoạt động trên PostgreSQL với quyền tối thiểu. Xem [spec Phase 1](../spec.md), nhu cầu 1, 25, Q8, Q11, Q34–Q35.

**Blocked by:** [05 · Tách quyền PostgreSQL và nâng cấp dữ liệu cũ](05-tach-quyen-postgresql-va-nang-cap-du-lieu.md)

**Status:** resolved

- [x] Lệnh admin init nhận tên và mật khẩu nhập ẩn hoặc đọc mật khẩu từ tệp bí mật trong lab tự động. Không có mật khẩu mặc định. Lưu mật khẩu bằng Argon2id, kiểm độ dài tối thiểu 12 và chấp nhận mật khẩu dài 64 ký tự.
- [x] Thử khởi tạo hai lần, đồng thời và sau restart. Chỉ tạo một Administrator đầu tiên và giữ nguyên mật khẩu đã đặt.
- [x] Thư viện ghi kiểm toán dùng giao dịch của bên gọi, chỉ lưu các trường được phép ở 06.23 mục 4. Kiểm bản ghi khởi tạo, bật và tắt kiểm toán khi khởi động và tắt có kiểm soát. Không lộ mật khẩu, mã phiên, token, khoá hoặc bí mật mã gỡ.
- [x] Gây lỗi ghi kiểm toán thì không tạo tài khoản, có log và metric vận hành. Khi nghiệp vụ thất bại, ghi lý do bằng giao dịch riêng sau khi huỷ giao dịch chính.
- [x] Thử bằng role runtime trên bảng kiểm toán thật. Thêm bản ghi được, đọc, sửa, xoá, làm trống và đổi cấu trúc đều bị chặn. Kiểm cả trên volume nâng cấp.
- [x] Identity & Access chạy được trong lab theo ranh giới container, cấu hình, kiểm tra sẵn sàng và quy tắc import chung của backend.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestBootstrap`, `TestAdminInitInput` và smoke đạt: `admin init` lần hai bị từ chối, runtime chỉ INSERT được vào `audit_events` (SELECT, UPDATE, DELETE, TRUNCATE, ALTER bị chặn, kiểm cả trên volume sau `lab-upgrade`). Trong lab thấy đủ `audit.enable`/`audit.disable` qua các lần khởi động và dừng.
