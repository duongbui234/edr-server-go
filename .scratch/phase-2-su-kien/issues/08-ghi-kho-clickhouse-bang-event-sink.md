# 08: Ghi kho ClickHouse bằng Event sink

**What to build:** Event sink ghi `events.norm` vào ClickHouse. Kho giữ lịch sử với giờ ghi kho và hạn lưu tính từ giờ nhận lần đầu. ClickHouse dừng thì dữ liệu chờ trên bus, không mất. Xem [spec Phase 2](../spec.md), nhu cầu 31, 33–36; Q15, Q16, Q27, Q35, Q36; 06.4 mục 4; LLD 9.1 mục 3.2 và 4.

**Blocked by:** [05 · Chuẩn hoá KT-05 sang OCSF bằng Event normalize](05-chuan-hoa-kt05-sang-ocsf.md), [06 · Đưa bản ghi lỗi vào DLQ mà không vượt offset](06-dlq-cho-ban-ghi-loi.md)

**Status:** ready-for-agent

**Quyết định 20/12/2026 (người dùng):** Vector #24543 được chấp nhận có kiểm soát (spec Further Notes “Vector #24543”, [ticket 21](21-kiem-soat-vector-24543.md)). Ticket này vẫn đo và ghi kết quả ca offset 101 bị ClickHouse 4xx, nhưng không cần đạt “không vượt 101”; cảnh báo, lùi offset và test đầy đủ thuộc [ticket 21](21-kiem-soat-vector-24543.md).

- [ ] Migration ClickHouse chạy bằng tài khoản migration: bảng đầu vào Null, bảng `events`, materialized view và TTL theo 06.4 mục 4. Hạn lưu tính từ `received_at`: telemetry 7 ngày, SCAN và ALERT 90 ngày; TTL vật lý làm tròn lên giây. Thời hạn cấu hình được và rút ngắn được khi thử.
- [ ] Remap `checked_events` kiểm từng bản ghi theo 06.4: bản sai vào DLQ với mã lỗi, bản đúng vào kho, partition không bị chặn.
- [ ] Sink ClickHouse INSERT đồng bộ, bật acknowledgements, consumer group ổn định. Không đặt khoá `request.retry_*`; cấu hình có chú thích ngoại lệ với CODING_STANDARDS theo LLD 9.1 mục 3.2.
- [ ] Q15 bắt buộc: offset 100 và 102 ghi thành công, 101 bị ClickHouse trả 4xx, thì offset commit kế tiếp không vượt 101. Ngắt sau INSERT trước khi commit buộc phát lại, số ID logic không đổi. Không đạt thì ghi kết quả và trình phương án theo LLD 9.1 mục 4 (Vector #24543, việc mở 5).
- [ ] ClickHouse dừng 15 phút rồi trở lại: Event sink ghi đủ mà không cần khởi động lại. ClickHouse từ chối do sai schema hoặc thiếu quyền: dừng partition, báo lỗi, không đưa bản ghi hợp lệ vào DLQ; sửa xong đọc tiếp từ offset chưa hoàn thành.
- [ ] Đo số dòng vật lý và số ID logic khi lần ghi sau gom thành các lô khác.
