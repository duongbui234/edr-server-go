# 13: Quản lý nhóm Máy và token đăng ký

**What to build:** Administrator tạo nhóm Kế toán và cấp token một lượt trong màn hình Token đăng ký. Người quản trị xem được hạn, mức sử dụng và thu hồi được token mà không cần xem lại bí mật. Xem [spec Phase 1](../spec.md), nhu cầu 8–10, Q4, Q13, Q46 và ca 2, 9.

**Blocked by:** [08 · Đăng nhập và đăng xuất Web Console](08-dang-nhap-va-dang-xuat-console.md)

**Status:** resolved

- [x] Tạo và liệt kê nhóm phẳng. Cấp token chỉ cho nhóm có sẵn, hạn ở tương lai và số lượt dương. Kiểm cả đường CLI và dữ liệu mẫu của lab khi bỏ cách tự tạo nhóm lúc cấp token.
- [x] Chỉ lần tạo trả giá trị bí mật. Agent Management lưu hash, lấy người tạo từ danh tính đã kiểm. Tải lại chỉ thấy ID, nhóm, hạn, số lượt đã dùng, giới hạn và trạng thái.
- [x] Đăng ký thử bằng token vừa tạo, đối chiếu số lượt trên console. Thu hồi theo ID chặn bản cài mới. Agent đã đăng ký vẫn mở phiên với chứng chỉ còn hiệu lực.
- [x] API Gateway gọi Agent Management qua mTLS. Chặn RPC quản trị từ Agent Gateway. Kiểm phạm vi nhóm thực trên dữ liệu, kể cả bằng ca thử giới hạn nhóm dù M1 cấp toàn bộ.
- [x] Với tài khoản thử, SOC Analyst và Read-only có CSRF hợp lệ giả header Administrator vẫn nhận 403. Administrator thiếu CSRF cũng bị chặn. Kiểm danh sách token không đổi.
- [x] Kiểm tạo, thu hồi và lỗi qua API và console. Lỗi ghi kiểm toán không cấp token hay đổi trạng thái. Không lộ bí mật trong danh sách, log hoặc kiểm toán.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestEnrollmentTokenCLI` (CLI từ chối nhóm chưa có, hạn quá khứ, 0 lượt; smoke tạo nhóm trước khi cấp token), `TestEnrollmentTokenAdministration` (Agent Gateway bị chặn RPC quản trị, phạm vi nhóm hẹp không thấy và không sửa được, đăng ký tăng `used_count`, thu hồi chặn bản cài mới, Agent đã đăng ký vẫn mở phiên) và `TestEnrollmentTokenHTTPS` (bí mật chỉ có trong phản hồi tạo, `created_by` lấy từ danh tính đã kiểm, SOC Analyst/Read-only có CSRF và header giả nhận 403, Administrator thiếu CSRF bị chặn, lỗi audit trả 503 và không đổi danh sách, không lộ token trong danh sách, audit hay log) đạt. Console: `enrollment-tokens.spec.ts` (API giả lập) và bước 02, 09 của `phase1.spec.ts` trên lab đóng gói. Giới hạn: việc lưu hash được chứng minh gián tiếp qua truy vấn theo SHA-256 trong test.
