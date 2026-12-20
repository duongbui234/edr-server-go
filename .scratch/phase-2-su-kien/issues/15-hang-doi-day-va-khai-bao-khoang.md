# 15: Hàng đợi đầy và khai báo khoảng đã bỏ

**What to build:** Agent giả lập giới hạn hàng đợi, bỏ telemetry cũ nhất khi đầy và khai báo bằng `GapNotice`; Agent Management ghi khoảng loại 1 và dời mốc qua khoảng đó. Xem [spec Phase 2](../spec.md), nhu cầu 15–17; Q20–Q21; 06.1 mục “Khai báo khoảng đã bỏ”.

**Blocked by:** [03 · Đối chiếu mốc khi mở phiên và từ chối hàng đợi đã nghỉ](03-doi-chieu-moc-va-hang-doi-da-nghi.md), [10 · Web Console: ba mốc trên chi tiết Máy và trang Sự kiện](10-web-console-may-va-su-kien.md)

**Status:** resolved

- [x] Simulator giới hạn 64 MiB payload chờ gửi mỗi Agent, cảnh báo từ 80%, nghiêm trọng từ 95%; đo riêng dung lượng SQLite thực tế. Ca thử đầy dùng 64 KiB.
- [x] Khi đầy: bỏ telemetry cũ nhất trước, giữ cảnh báo tại máy và lịch sử bảo vệ. Nếu chỉ còn dữ liệu ưu tiên mà vẫn thiếu chỗ: từ chối bản ghi mới, báo lỗi, tăng bộ đếm, giữ nguyên dữ liệu đã xếp hàng.
- [x] Khoảng bỏ được ghi bền trong cùng giao dịch xoá. Khi nối lại, trừ phần server đã xác nhận, gửi `GapNotice` trước, chờ xác nhận rồi mới gửi phần còn lại. Thử khởi động lại ngay sau khi bỏ dữ liệu và ngay sau khi server ghi khoảng.
- [x] RPC `DeclareGap` kiểm phiên, epoch, luồng, lý do và số lượng; ghi khoảng loại 1, xoá chỗ giữ trong khoảng, dời mốc trong cùng giao dịch; không phát sự kiện giả lên bus. Khai từ 50 khi mốc còn 41 trả `INVALID_GAP` kèm số cần nhận 42. `GapNotice` tính vào giới hạn một lô chờ `Ack` của luồng.
- [x] Ca mốc 41, Agent bỏ 42–1000: chi tiết Máy hiện “Dữ liệu đã bị bỏ” với luồng, giờ và 959 bản ghi; server nhận tiếp 1001; lần nhận sự kiện cuối không đổi vì khai báo khoảng.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/15-hang-doi-day-va-khai-bao-khoang`, merge `71b69fa` vào `phase2/integration`. Lượt sửa cuối merge `e2f9d3e`.

Bằng chứng theo tiêu chí:

1. `TestQueueLimitDefaultsTo64MiB`, `TestQueueUsageLevels` (80%, 95%, đo riêng dung lượng tệp SQLite); `TestSimulatorQueueFullScenario` dùng trần 64 KiB.
2. `TestFullQueueDropsOldestTelemetryFirst`, `TestFullQueueRejectsWhenOnlyPriorityRecordsRemain` (từ chối bản mới, tăng `queue_full`, giữ dữ liệu đã xếp hàng).
3. `TestSimulatorRestartRightAfterDrop`, `TestSimulatorRestartRightAfterServerRecordedGap`, `TestSimulatorDeclaresOnlyUnackedPartOfDroppedRange`, `TestSimulatorCorrectsDroppedRangeFromInvalidGap`.
4. `TestDeclareGapChecksSessionEpochAndExhaustedStream`, `TestGapNoticeDropsOnlyHoldsInsideRange`, `TestGapNoticeMovesCursorPastDroppedRecords` (khai từ 50 khi mốc 41 nhận `INVALID_GAP` kèm 42; bus không có sự kiện giả), `TestGapNoticeWaitsForGatewaySlot`.
5. `TestGapNoticeMovesCursorPastDroppedRecords` (959 bản ghi, nhận tiếp 1001, lần nhận sự kiện cuối không đổi; bus chỉ có 1–41 và 1001); Playwright `phase1.spec.ts` "Hàng đợi đầy: chi tiết Máy hiện dữ liệu đã bị bỏ 42–1000" trên `make lab-console`.

Lượt sửa cuối: không đổi phần này.

Lệch khỏi ticket: không có.

Việc còn mở: kiểm số lượng bằng `last − first + 1` là đề xuất của người viết (06.1 việc mở 15). Chính sách bỏ dữ liệu của EDR Agent thật chờ đội Agent (spec Further Notes, phụ thuộc đội Agent).
