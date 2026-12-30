# 08: LLD nâng cấp Agent

**What to build:** Bản thiết kế chi tiết 06.21: phiên bản Agent đích là mục policy, tiến độ của từng Máy, tự ngừng, hạ phiên bản, và giới hạn lượt tải của Gateway. LLD được duyệt trước khi viết mã của ticket 09–14. Xem [spec Phase 6](../spec.md), nhu cầu 15–31, mục Gửi xuống Agent, Nâng cấp Agent.

**Blocked by:** [01 · LLD Update Service và dạng gói](01-lld-update-service.md)

**Status:** resolved

- [x] Có hợp đồng mới với Agent: khai hỗ trợ, tiến độ, lỗi, dấu xác nhận hạ phiên bản. Nêu Agent cũ gặp server mới và ngược lại thì sao.
- [x] Có bảng trạng thái của một Máy khi nâng cấp, và của một phiên bản khi bị ngừng rồi chạy tiếp.
- [x] Nêu cách bám theo phiên bản thật Agent khai, để gửi lại policy không làm mất tiến độ (điểm (c)).
- [x] Khôi phục database về lúc đích còn thấp hơn thì không Máy nào tự hạ.
- [x] Chốt con số giới hạn lượt tải cùng lúc từ phép đo (điểm (i)), và phần nâng cấp của điểm (j).
- [x] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [x] LLD đã duyệt. Ticket 09–14 sửa lại nếu LLD đổi yêu cầu.

**Kết quả (30/12/2026):** [06.21](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md), tự duyệt mười một điểm Đ1–Đ11 sau năm vòng review độc lập, cùng [ADR 0022](../../../docs/adr/0022-agent-hoi-truoc-khi-nang-cap.md). Sửa theo LLD: ticket 09–14, 35; ticket 14 nay chờ thêm ticket 12.

- Bốn chỗ hỏi lại đã có trả lời (người dùng, 30/12/2026): Q38 cho phần 2 giờ của Đ4, Q36 cho Đ10 và lỗi vì im lặng ở mục 7.2, Q37 cho việc mở 2. Theo Q37, LLD thêm mục 10.1 và Đ12, khoá nâng cấp sau khi khôi phục database (tự duyệt, 30/12/2026, sau review độc lập); ticket 09, 12, 13, 14, 35 sửa theo.
- Đã chạy thử: migration, SQL và các ca tranh chấp trên PostgreSQL 16.16; Protobuf; mô hình Agent với server, mô hình cả tổ chức và mô hình mất điện giữa mọi lần ghi đĩa. Chưa chạy bằng mã thật: hành vi của Agent, trang, khôi phục database.
- Con số 32 lượt tải đo bằng chương trình tạm, ticket 11 đo lại bằng `lab-load`.
