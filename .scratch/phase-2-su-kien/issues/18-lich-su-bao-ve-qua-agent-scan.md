# 18: Lịch sử bảo vệ qua `agent.scan`

**What to build:** Luồng SCAN đi `agent.scan`, được chuẩn hoá và lưu lịch sử `ScanReport`, `QuarantineEvent`, `TamperEvent` 90 ngày. Xem [spec Phase 2](../spec.md), nhu cầu 35; Q42, Q51; 04.3 mục 9.4; 06.4.

**Blocked by:** [06 · Đưa bản ghi lỗi vào DLQ mà không vượt offset](06-dlq-cho-ban-ghi-loi.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md)

**Status:** ready-for-agent

- [ ] Hợp đồng lab và fixture cho ba loại bản ghi. Gateway ghi luồng SCAN lên `agent.scan` (72 giờ) theo cùng quy tắc giữ chỗ, xác nhận và `Ack`.
- [ ] Event normalize đọc `agent.scan` bằng consumer group riêng; bản ghi lỗi vào `agent.scan.dlq`.
- [ ] Hạn lưu 90 ngày tính từ giờ nhận lần đầu cho cả ba loại. Với TTL rút ngắn và cùng giờ nhận: telemetry hết hạn trước, lịch sử giữ nguyên hạn; phát lại trước và sau hạn; đọc ngay trước khi dọn vật lý, kể cả bằng ID.
- [ ] Tra cứu lịch sử bảo vệ trên trang Sự kiện. Agent Management chưa đọc `agent.scan` (Phase 4); sự kiện gỡ cài đặt thuộc việc 4.3.
- [ ] Thêm ca TTL lịch sử bảo vệ vào `make lab-events`.
