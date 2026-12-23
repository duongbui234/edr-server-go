# 02: LLD 06.23 — Danh tính và quản trị

**What to build:** Viết thiết kế 06.23 để người triển khai có thể lần theo một yêu cầu từ trình duyệt tới nơi quyết định quyền, giao dịch nghiệp vụ và bằng chứng kiểm toán. Bổ sung vào [danh mục LLD](../../../docs/06-thiet-ke-chi-tiet/README.md). Xem [spec Phase 1](../spec.md), việc 1.1, Q1–Q4, Q8–Q12, Q25, Q32–Q36, Q38, Q44–Q46.

**Blocked by:** [01 · Đề xuất cập nhật kiến trúc 04.3](01-de-xuat-cap-nhat-kien-truc-04-3.md)

**Status:** resolved

- [x] Mô tả khởi tạo, khôi phục tại chỗ, mật khẩu tạm, Argon2id, IP, phiên, khoá tạm, giới hạn đồng thời và bảo vệ Administrator cuối cùng. Phân biệt mặc định lab với yêu cầu tiêu chuẩn và các điểm chưa có nguồn xác nhận.
- [x] Có bảng quyền từng thao tác cho ba vai trò, nguồn IP và danh tính, kiểm nhóm thật, mTLS từng cặp dịch vụ và hành vi khi kiểm quyền lỗi. Đối chiếu ADR 0004, 0007–0009.
- [x] Đặc tả OpenAPI cho đăng nhập, phiên, người dùng và cấu hình. Nêu hợp đồng dùng chung cho các màn hình quản trị, cookie, CSRF, lỗi 401/403, cách phân biệt thao tác người dùng với tải nền và các lời gọi nội bộ tương ứng.
- [x] Mô tả giao dịch kiểm toán thành công, thất bại, khoá tạm, outbox cảnh báo và ngoại lệ thu hồi khẩn cấp. Nêu cách chống ghi trùng khi phục hồi và quyền PostgreSQL. Tách quyền đọc, xoá ở việc 3.5 thành việc còn mở.
- [x] Có kịch bản kiểm thử kể cả hai quản trị viên thao tác đồng thời, log không lộ bí mật và mất nơi ghi kiểm toán. Kiểm mẫu SQL, hợp đồng, bảng và liên kết theo quy ước LLD.
- [x] Ghi nguồn duyệt hoặc phần còn chờ theo 04.3 mục 18. Việc viết mã Phase 1 cần Techlead duyệt 06.23 và 06.11.

## Comments

**19/12/2026.** Đã chuẩn bị [06.23](../ban-nhap-06-23-danh-tinh-va-quan-tri.md) kèm [OpenAPI](../06-23-openapi.yaml) và [SQL](../06-23-postgresql.sql). Đã kiểm OpenAPI và chạy mẫu quyền, giao dịch kiểm toán dự phòng trên PostgreSQL 16. Còn chờ Techlead duyệt và đối chiếu tiêu chuẩn để đưa vào danh mục LLD.

Người dùng đã duyệt thiết kế Phase 1 ngày 19/12/2026. Bản [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) đã vào danh mục LLD và khối Protobuf đã đồng bộ với hợp đồng IAM. Việc đối chiếu tiêu chuẩn được theo dõi trong LLD.
