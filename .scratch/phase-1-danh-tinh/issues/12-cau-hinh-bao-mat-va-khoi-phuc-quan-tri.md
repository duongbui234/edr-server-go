# 12: Cấu hình bảo mật và khôi phục quản trị

**What to build:** Administrator điều chỉnh chính sách từ màn hình Người dùng. Khi không còn ai đăng nhập được, người vận hành đủ quyền trên máy chủ có thể khôi phục quản trị có kiểm toán. Xem [spec Phase 1](../spec.md), nhu cầu 5–7, Q12, Q36.

**Blocked by:** [09 · Tạo người dùng và đổi mật khẩu](09-tao-nguoi-dung-va-doi-mat-khau.md), [11 · Khoá đăng nhập sai và gửi cảnh báo](11-khoa-tam-va-gui-canh-bao.md)

**Status:** resolved

- [x] Hiển thị và thay đổi được độ dài, loại ký tự, thời hạn và lịch sử mật khẩu. Thử đổi mật khẩu theo chính sách mới và kiểm giá trị vẫn còn sau restart.
- [x] Điều chỉnh ngưỡng sai liên tiếp, thời gian khoá, số phiên, hạn không hoạt động và hạn tối đa. Thử đăng nhập và dùng phiên với ngưỡng mới bằng đồng hồ điều khiển được.
- [x] Kiểm danh sách IP khi đăng nhập và dùng phiên. Từ chối cấu hình chặn chính IP đã xác thực của người đang sửa, kể cả khi gửi kèm header IP giả.
- [x] Chỉ Administrator được thay đổi cấu hình qua API. Kiểm toán ghi đúng người, đối tượng và kết quả. Lỗi ghi kiểm toán giữ cấu hình cũ.
- [x] Thử lệnh khôi phục tại chỗ khi không thể đăng nhập. Người không đủ quyền bị chặn. Người đã xác thực đúng quyền khôi phục được và có dấu vết kiểm toán. Không dùng lại admin init hoặc tạo tài khoản mặc định.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** Màn Cấu hình bảo mật mở từ màn Người dùng (`/users/security`), hiển thị thời gian theo phút, gửi đủ cấu hình kèm `version`. `TestSecurityPolicyHTTPS` đạt: chỉ Administrator đọc/sửa, 422 khi ngoài giới hạn hoặc CIDR sai, 409 `CALLER_IP_EXCLUDED` kể cả với `X-Forwarded-For`/`X-Real-IP` giả, 409 `POLICY_VERSION_CONFLICT`, lỗi audit giữ cấu hình cũ, mật khẩu theo độ dài và chữ số mới, hạn idle 10 phút áp cho phiên đang mở, ngưỡng sai 2 lần/khoá 60 giây/1 phiên với đồng hồ điều khiển được, thu hẹp CIDR kết thúc phiên từ IP bị loại và chặn đăng nhập từ IP đó. Trên lab: cấu hình còn nguyên sau restart Identity & Access. Khôi phục: `scripts/admin-recover.sh` (sudo) → `admin recover` chỉ chạy khi UID 0 trong container và có `EDR_RECOVERY_OPERATOR`; trên lab đã thử chặn khi thiếu một trong hai, khôi phục thành công ghi audit `sudo:<tên>` và buộc đổi mật khẩu; `TestRecoverAdmin`, `TestAdminRecoverRequiresOperator` đạt. Chưa chạy chính script bằng sudo (cần mật khẩu sudo của máy). Giới hạn trên của cấu hình là đề xuất chưa chốt (06.23 việc mở 7).
