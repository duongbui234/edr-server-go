# 03: Cập nhật LLD 06.11 — Đăng ký Agent

**What to build:** Cập nhật [06.11](../../../docs/06-thiet-ke-chi-tiet/11-dang-ky-agent.md) để người cài và Administrator biết chính xác kết quả khi đăng ký mới, mất phản hồi, tranh lượt cuối hoặc cài lại KT-05. Xem [spec Phase 1](../spec.md), việc 1.2–1.3, Q5, Q13–Q15, Q18–Q24, Q28–Q30, Q39–Q41.

**Blocked by:** [01 · Đề xuất cập nhật kiến trúc 04.3](01-de-xuat-cap-nhat-kien-truc-04-3.md)

**Status:** resolved

- [x] Mô tả Máy, Agent hiện hành, lịch sử bản cài, nhóm phẳng, token, liên kết tới token ban đầu, yêu cầu chờ duyệt và cách nâng cấp hồ sơ thiếu hoặc trùng GUID.
- [x] Có bảng quyết định cho CSR cùng khoá, token hết hiệu lực sau commit, chứng chỉ hết hạn, xung đột định danh và hai người cùng duyệt. Nêu thứ tự kiểm, khoá và ranh giới giao dịch gồm kiểm toán, thu hồi và outbox.
- [x] Đặc tả thao tác quản trị nhóm, token, Máy và duyệt thay thế qua OpenAPI, hợp đồng nội bộ và các kết quả Enroll. Phân biệt lượt hỏi hợp lệ với đăng ký mới, nhịp RetryInfo, hạn chờ và ngưỡng lab cần đo lại ở R9.
- [x] Nêu cách sinh, mã hoá và giữ khoá bảo vệ bí mật mã gỡ. Kết quả lưu và trả lại không chứa bí mật. Đối chiếu ADR 0006, số trường 4, phần giao cho 06.1 và hợp đồng cần thống nhất với đội Agent.
- [x] Kiểm các mẫu SQL và protobuf, bảng và liên kết. Phân biệt hợp đồng đang chạy với đề xuất mới để kiểm tra đồng bộ Phase 0 tiếp tục chạy được. Giữ số việc mở và ghi nguồn chốt khi có.
- [x] Ghi rõ phần chờ Techlead duyệt theo 04.3 mục 18. Chỉ bắt đầu viết mã Phase 1 sau khi 06.11 và 06.23 được duyệt.

## Comments

**19/12/2026.** Đã chuẩn bị [bản nháp bổ sung 06.11](../ban-nhap-06-11-dang-ky-agent.md) và kiểm mẫu SQL trên PostgreSQL 16, Protobuf qua Buf và OpenAPI. Chờ Techlead duyệt thay đổi HLD và đội Agent đối chiếu hợp đồng để cập nhật 06.11.

Người dùng đã duyệt [bổ sung 06.11](../ban-nhap-06-11-dang-ky-agent.md) cho phạm vi Phase 1 ngày 19/12/2026. [06.11](../../../docs/06-thiet-ke-chi-tiet/11-dang-ky-agent.md) dẫn đến phần đã duyệt. Hợp đồng lab đã kiểm tương thích, đội Agent còn đối chiếu schema sản phẩm.
