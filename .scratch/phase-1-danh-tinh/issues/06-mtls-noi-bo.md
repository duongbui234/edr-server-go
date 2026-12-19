# 06: Bảo vệ giao tiếp nội bộ bằng mTLS

**What to build:** Cho KT-05 tiếp tục kết nối trên 8443 trong khi Agent Gateway và Agent Management xác thực lẫn nhau. Chuẩn bị danh tính riêng cho API Gateway và Identity & Access theo ADR 0007–0008 sau khi 06.11 và 06.23 được duyệt. Xem [spec Phase 1](../spec.md), Q25, Q32–Q33, Q38.

**Blocked by:** [02 · LLD 06.23 — Danh tính và quản trị](02-lld-06-23-danh-tinh-va-quan-tri.md), [03 · Cập nhật LLD 06.11 — Đăng ký Agent](03-lld-06-11-dang-ky-agent.md)

**Status:** resolved

- [x] Giữ Agent CA và chứng chỉ đã cấp. Chỉ bước cấp và thay chứng chỉ truy cập khoá ký Internal CA. Mỗi dịch vụ có danh tính riêng. Agent Gateway dùng cặp khoá nội bộ tách khỏi đầu nhận 8443.
- [x] Qua mTLS nội bộ, đăng ký, mở phiên và lấy danh sách thu hồi vẫn chạy được. Thiếu chứng chỉ, sai tên, sai CA hoặc dùng chứng chỉ Agent làm danh tính nội bộ đều bị từ chối.
- [x] Kiểm quyền theo dịch vụ và RPC. Thử bằng các danh tính thực trong lab, kể cả danh tính không được phép mở phiên. Các đường quản trị mới tiếp tục kiểm với dịch vụ thật khi được thêm ở ticket 08 và 13.
- [x] Chứng chỉ nội bộ lab có hạn một năm. Khởi động giữ chứng chỉ hợp lệ còn đúng 30 ngày, cấp lại khi dưới 30 ngày, hết hạn hoặc sai CA. Có cảnh báo trước hạn cho lab chạy liên tục.
- [x] Kiểm cài mới và khởi động lại với Agent CA cũ. Không mở cổng nội bộ ra ngoài hoặc để dịch vụ đọc khoá riêng của dịch vụ khác.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestInternalMTLS`, `TestProvisionInternalCA*` và `make lab-smoke` đạt: chỉ `internal-ca-init` mount khoá Internal CA, không service nào mount khoá của service khác, chỉ công bố 8443 (agent) và cổng Web Console. Cảnh báo trước hạn là log `chứng chỉ mTLS nội bộ còn dưới 30 ngày` và metric thời điểm hết hạn (`internal/platform/mtls/expiry.go`); chưa có luật cảnh báo trong hệ giám sát. Danh tính API Gateway được kiểm với Identity & Access thật trong lab; tuyến quản trị Agent Management (ticket 13) chưa có.
