# 18: Lịch sử bảo vệ qua `agent.scan`

**What to build:** Luồng SCAN đi `agent.scan`, được chuẩn hoá và lưu lịch sử `ScanReport`, `QuarantineEvent`, `TamperEvent` 90 ngày. Xem [spec Phase 2](../spec.md), nhu cầu 35; Q42, Q51; 04.3 mục 9.4; 06.4.

**Blocked by:** [06 · Đưa bản ghi lỗi vào DLQ mà không vượt offset](06-dlq-cho-ban-ghi-loi.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md)

**Status:** resolved

- [x] Hợp đồng lab và fixture cho ba loại bản ghi. Gateway ghi luồng SCAN lên `agent.scan` (72 giờ) theo cùng quy tắc giữ chỗ, xác nhận và `Ack`.
- [x] Event normalize đọc `agent.scan` bằng consumer group riêng; bản ghi lỗi vào `agent.scan.dlq`.
- [x] Hạn lưu 90 ngày tính từ giờ nhận lần đầu cho cả ba loại. Với TTL rút ngắn và cùng giờ nhận: telemetry hết hạn trước, lịch sử giữ nguyên hạn; phát lại trước và sau hạn; đọc ngay trước khi dọn vật lý, kể cả bằng ID.
- [x] Tra cứu lịch sử bảo vệ trên trang Sự kiện. Agent Management chưa đọc `agent.scan` (Phase 4); sự kiện gỡ cài đặt thuộc việc 4.3.
- [x] Thêm ca TTL lịch sử bảo vệ vào `make lab-events`.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `t3/scan-history-ingestion`, merge `005c9ee` vào `phase2/integration`. Lượt sửa cuối merge `2669743`.

Bằng chứng theo tiêu chí:

1. Hợp đồng lab `scan.proto` (khối 06.4) và fixture tổng hợp cho `ScanReport`, `QuarantineEvent`, `TamperEvent`. Gateway ghi luồng SCAN lên `agent.scan` (72 giờ, key `agent_id`) trước `Ack`: `TestScanHistoryUplink`, `TestProtectionCommandSendsAlertAndScanHistory`.
2. Event normalize đọc `agent.scan` bằng group `edr-event-normalize-scan`; bản ghi lỗi vào `agent.scan.dlq` (7 ngày, 2 MiB, byte envelope gốc và index): `TestScanHistoryUplink`, `TestVectorPreflightRejectsAnUndersizedScanDLQ`.
3. `TestScanHistoryRetentionReplay`: cùng giờ nhận, telemetry hết hạn trước, lịch sử giữ 90 ngày từ giờ nhận đầu; phát lại trước và sau hạn; đọc ngay trước khi dọn vật lý, kể cả bằng ID (lượt sửa cuối `9dd96c7`).
4. `make lab-events` ca 9 qua HTTPS và Playwright "Mốc 2B" (lọc "Quét", chi tiết có `scan.uid`, `edr.item_id`, `edr.tamper_type`). Agent Management không đọc `agent.scan`.
5. `make lab-events` chạy `TestScanHistoryRetentionReplay` (TTL rút ngắn) trong phần 2; ca 9 kiểm hạn 90 ngày trên Compose. TTL rút ngắn chỉ chạy bằng test tích hợp, ghi ở mục "Giới hạn của bằng chứng" của hướng dẫn đọc Phase 2.

Lượt sửa cuối: `9dd96c7` đọc lịch sử theo ID ngay trước khi hết hạn.

Lệch khỏi ticket: không có.

Việc còn mở: hợp đồng SCAN với đội Agent chưa chốt, mới thử fixture tổng hợp; trạng thái hiện hành, danh sách tệp đang cách ly và sự kiện gỡ cài đặt thuộc Phase 4 (spec Out of Scope). Tốc độ nhận SCAN chưa có trên Tình trạng thu thập (dòng thay đổi 20/12/2026 của LLD 9.1, "Chưa sửa theo").
