# 09: Event Search và API tra cứu sự kiện

**What to build:** Container `edr-event-search` và tuyến API Gateway cho danh sách và chi tiết sự kiện, áp hợp đồng đọc của 06.4 mục 5. Xem [spec Phase 2](../spec.md), nhu cầu 10, 14, 36–47; Q4, Q7, Q8, Q17, Q25–Q26, Q28; [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 3; 06.4 mục 5–6.

**Blocked by:** [08 · Ghi kho ClickHouse bằng Event sink](08-ghi-kho-clickhouse-bang-event-sink.md)

**Status:** ready-for-agent

- [ ] Container mới có quy tắc ranh giới riêng trong linter (ADR 0001), tài khoản ClickHouse chỉ đọc có giới hạn tài nguyên riêng, có mặt trong Compose và bộ cài.
- [ ] `GET /api/v1/events` và `GET /api/v1/events/{event_id}` qua API Gateway: kiểm phiên, CSRF, vai trò và phạm vi nhóm như việc 1.1; OpenAPI theo 06.23.
- [ ] Bảng phạm vi bị chặn sau khôi phục theo DDL 06.1 và RPC `GetUplinkHolds` (chỉ danh tính API Gateway được gọi) trả ảnh chụp đầy đủ kèm dấu hoàn tất, kể cả tập rỗng. API Gateway gọi RPC mỗi lượt đọc; lỗi hoặc thiếu dấu hoàn tất trả 503, không lộ số đếm.
- [ ] Hợp đồng đọc bốn bước: loại phạm vi chặn; lọc hạn lưu với `now` từ đồng hồ tiêm vào, truyền làm tham số, cộng `maxClockSkew` cấu hình được (đề xuất 5 giây); tìm ID ứng viên; chọn lần ghi đầu theo `(received_at, ingest_time, ingest_attempt_id)` trên mọi nhóm rồi mới lọc nhóm. Không gọi hàm giờ của ClickHouse trong truy vấn đọc. Các ca của 06.4 mục 6 đạt trên ClickHouse thật, gồm hai bản sao khác nhóm trong cùng khối INSERT.
- [ ] Lọc theo bản cài, loại, giờ phát sinh hoặc giờ nhận; mặc định 24 giờ theo giờ phát sinh; cursor theo giờ đã chọn và `event_id`. Giới hạn 30 ngày, trang 50 (tối đa 200), 30 giây, 2 truy vấn đồng thời mỗi người và 8 toàn lab; vượt thì báo lý do.
- [ ] Trả lần ghi kho cuối của một bản cài theo cùng hợp đồng đọc, rỗng khi không có dòng.
- [ ] Khi bật kiểm toán: ghi người tra cứu, bộ lọc hoặc ID, khoảng thời gian và số dòng trước khi trả dữ liệu; lỗi ghi trả lỗi tạm thời và không trả dữ liệu. Không chép nội dung sự kiện vào kiểm toán.
- [ ] Ba vai trò đọc được trong phạm vi nhóm. Không đường nào trả protobuf gốc hay nội dung DLQ. Yêu cầu ngoài phạm vi, kể cả bằng ID, bị chặn theo 06.23.
