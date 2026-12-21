# 04: Giới hạn lô, nhịp thử lại và chống quá tải

**What to build:** Agent giả lập và Agent Gateway giữ đúng giới hạn lô, nhịp thử lại và chống quá tải, để một Agent lỗi hay một nhóm Máy nối lại đồng loạt không làm hỏng phần còn lại. Xem [spec Phase 2](../spec.md), nhu cầu 3, 6–9, 13; Q11, Q12, Q22, Q34, Q46, Q47.

**Blocked by:** [02 · Ghi lô lên Redpanda trước khi `Ack`](02-ghi-lo-len-redpanda-truoc-khi-ack.md)

**Status:** resolved

- [x] Simulator chia lô tối đa 256 bản ghi và 256 KiB payload protobuf. Gateway kiểm hai giới hạn trước khi giải mã, rồi phiên bản, số phần tử thực tế và khoảng số không tràn; sai cấu trúc trả `INVALID_BATCH` cho cả lô trước khi giữ chỗ. Thử đúng trần và vượt từng trần một bản ghi hoặc một byte.
- [x] Bản ghi đơn quá 256 KiB bị simulator từ chối trước khi cấp số. Lô một phần tử đúng 256 KiB vẫn được nhận. Số kế tiếp liên tục, hàng đợi giữ nguyên, bộ đếm lỗi theo loại dữ liệu tăng đúng một.
- [x] Thay nội dung bản ghi 44 đang giữ chỗ khi đổi cách ghép lô: `SEQ_CONFLICT`, cả lô bị từ chối trước khi ghi bus, mốc và nội dung trên bus không đổi. Simulator dừng luồng đó và giữ dữ liệu để đối soát.
- [x] Lịch thử lại Q34 với đồng hồ điều khiển được: chờ từ 1 giây, gấp đôi, jitter ±20%, trần 60 giây, luôn chờ ít nhất `retry_after_ms`, sau 10 lần thất bại báo suy giảm và nghỉ 5 phút. Tín hiệu mạng phục hồi đánh thức sớm nhưng vẫn có jitter và vẫn tôn trọng `retry_after_ms` (Q46).
- [x] Mỗi luồng chỉ chờ một lô hoặc một `GapNotice` tại một thời điểm. Mỗi Agent gửi bù tối đa 100 bản ghi/giây. Mỗi Gateway xử lý tối đa 64 lô đồng thời; quá tải trả `RETRY_LATER` tối thiểu 1 giây, heartbeat và quản lý phiên vẫn được phục vụ.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/04-gioi-han-lo-thu-lai-va-qua-tai`, merge `4e5b082` vào `phase2/integration`. Lượt sửa cuối merge `e2f9d3e`.

Bằng chứng theo tiêu chí:

1. `TestGatewayChecksBatchLimitsBeforeDecoding` (đúng trần và vượt từng trần một bản ghi hoặc một byte; sai cấu trúc trả `INVALID_BATCH` trước khi giữ chỗ), `TestSimulatorSplitsBatchesAtLimits`.
2. `TestSimulatorRejectsOversizedRecordBeforeNumbering` (lô một phần tử đúng 256 KiB vẫn được nhận, số liên tục, hàng đợi giữ nguyên, bộ đếm tăng một), `TestEnqueueRejectsOnlyOversizedRecords`.
3. `TestChangedReservedRecordStopsStreamWithSeqConflict`.
4. Unit `TestRetryScheduleDoublesToCapThenRests`, `TestRetryScheduleJitterStaysWithinTwentyPercentAndCap`, `TestRetryScheduleHonoursRetryAfterAndResetsOnSuccess`, `TestWaitRetryNetworkSignalWakesEarlyWithJitter`, `TestWaitRetryNetworkSignalKeepsRetryAfterAndDeadline` (đồng hồ tiêm); tích hợp `TestSimulatorRetriesOnQ34ScheduleWhenBrokerTimesOut`, `TestKT05StopsWhenDeliverTimeoutExpires`.
5. `TestSimulatorPacesReplayAtHundredRecordsPerSecond`, `TestReplayPacerAllowsHundredRecordsPerSecond`, `TestGatewayOverloadAnswersRetryLaterAndKeepsServingSessions` (64 lô, `RETRY_LATER` 1 giây, heartbeat và mở phiên vẫn chạy). `GapNotice` dùng chung chỗ chờ của luồng: `TestGapNoticeWaitsForGatewaySlot` (ticket 15).

Lượt sửa cuối:

- `a26087f`: simulator chỉ từ chối bản ghi quá lớn (`TestEnqueueRejectsOnlyOversizedRecords`).
- `9fd4b75`: frame trên 512 KiB nhận `PROTOCOL_ERROR` theo bảng 06.1 (`TestGatewayClosesSessionForOversizedFrame`). Trần đọc gRPC 1 MiB trả `RESOURCE_EXHAUSTED` vì grpc-go tự ghi status; ghi ở dòng thay đổi của 06.1.
- `5c69dfd`: Agent giả lập không tra service config qua DNS (`TestAgentSimulatorDoesNotWaitForDNSServiceConfig`).

Lệch khỏi ticket: không có.

Việc còn mở: chưa có thao tác có kiểm soát để bỏ lô và mở lại luồng đã dừng (ghi ở dòng thay đổi 20/12/2026 của 06.1). Trần 64 lô đồng thời làm `Ack` chậm khi 100 Agent khởi động cùng mốc (R9): kế hoạch việc mở 23, 04.3 việc mở 1, ticket 19.
