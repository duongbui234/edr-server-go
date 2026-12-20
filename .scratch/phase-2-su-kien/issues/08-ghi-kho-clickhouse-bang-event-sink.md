# 08: Ghi kho ClickHouse bằng Event sink

**What to build:** Event sink ghi `events.norm` vào ClickHouse. Kho giữ lịch sử với giờ ghi kho và hạn lưu tính từ giờ nhận lần đầu. ClickHouse dừng thì dữ liệu chờ trên bus, không mất. Xem [spec Phase 2](../spec.md), nhu cầu 31, 33–36; Q15, Q16, Q27, Q35, Q36; 06.4 mục 4; LLD 9.1 mục 3.2 và 4.

**Blocked by:** [05 · Chuẩn hoá KT-05 sang OCSF bằng Event normalize](05-chuan-hoa-kt05-sang-ocsf.md), [06 · Đưa bản ghi lỗi vào DLQ mà không vượt offset](06-dlq-cho-ban-ghi-loi.md)

**Status:** resolved

**Quyết định 20/12/2026 (người dùng):** Vector #24543 được chấp nhận có kiểm soát (spec Further Notes “Vector #24543”, [ticket 21](21-kiem-soat-vector-24543.md)). Ticket này vẫn đo và ghi kết quả ca offset 101 bị ClickHouse 4xx, nhưng không cần đạt “không vượt 101”; cảnh báo, lùi offset và test đầy đủ thuộc [ticket 21](21-kiem-soat-vector-24543.md).

- [x] Migration ClickHouse chạy bằng tài khoản migration: bảng đầu vào Null, bảng `events`, materialized view và TTL theo 06.4 mục 4. Hạn lưu tính từ `received_at`: telemetry 7 ngày, SCAN và ALERT 90 ngày; TTL vật lý làm tròn lên giây. Thời hạn cấu hình được và rút ngắn được khi thử.
- [x] Remap `checked_events` kiểm từng bản ghi theo 06.4: bản sai vào DLQ với mã lỗi, bản đúng vào kho, partition không bị chặn.
- [x] Sink ClickHouse INSERT đồng bộ, bật acknowledgements, consumer group ổn định. Không đặt khoá `request.retry_*`; cấu hình có chú thích ngoại lệ với CODING_STANDARDS theo LLD 9.1 mục 3.2.
- [ ] Q15 bắt buộc: offset 100 và 102 ghi thành công, 101 bị ClickHouse trả 4xx, thì offset commit kế tiếp không vượt 101. Ngắt sau INSERT trước khi commit buộc phát lại, số ID logic không đổi. Không đạt thì ghi kết quả và trình phương án theo LLD 9.1 mục 4 (Vector #24543, việc mở 5).
- [x] ClickHouse dừng 15 phút rồi trở lại: Event sink ghi đủ mà không cần khởi động lại. ClickHouse từ chối do sai schema hoặc thiếu quyền: dừng partition, báo lỗi, không đưa bản ghi hợp lệ vào DLQ; sửa xong đọc tiếp từ offset chưa hoàn thành.
- [x] Đo số dòng vật lý và số ID logic khi lần ghi sau gom thành các lô khác.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/08-ghi-kho-clickhouse-bang-event-sink`, merge `d974751` vào `phase2/integration`. Lượt sửa cuối merge `e2f9d3e`.

Bằng chứng theo tiêu chí:

1. Job `event-store-migrate` chạy bằng tài khoản migration, tạo `edr.events_raw` (Null), `edr.events`, materialized view và bảng `event_retention`. `TestEventStoreMigrationSetsRetentionFromFirstReceipt`, `TestEventStoreRetentionIsConfigurableAndTTLRoundsUp` (telemetry 7 ngày, SCAN và ALERT 90 ngày, tính từ `received_at`, TTL làm tròn lên giây, rút ngắn được).
2. `TestEventSinkSendsInvalidRecordsToDLQAndStoresTheRest`: bản sai vào `events.norm.dlq` kèm mã lỗi, bản đúng vào kho, partition không bị chặn.
3. `deploy/vector/event-sink.yaml`: INSERT đồng bộ, acknowledgements, group `edr-event-sink`, không đặt khoá `request.retry_*`, chú thích ngoại lệ với CODING_STANDARDS theo LLD 9.1 mục 3.2.
4. **Để trống.** Phần ngắt sau INSERT trước commit đạt: `TestEventSinkReplaysAfterInterruptBeforeCommitKeepingLogicalIDs`, số ID logic không đổi. Phần "offset commit kế tiếp không vượt 101" không đạt: ClickHouse trả 404 cho offset 1 trong khi 0 và 2 vào kho, group vẫn commit tới 3 (Vector #24543). Đã ghi kết quả và trình phương án ở LLD 9.1 mục 4 (việc mở 5 và 7). Người dùng chốt ngày 20/12/2026 chấp nhận có kiểm soát; phần bù làm ở ticket 21 (`TestEventSinkRecoversRecordRejectedByClickHouse`, `make lab-events` ca 4).
5. `TestEventSinkWritesEverythingAfterClickHouseOutage` (CI dừng 75 giây). Sai schema hoặc thiếu quyền: `TestEventSinkHaltsOnMissingTableAndResumesAfterFix`, `TestEventSinkRefusesStartupWithoutInsertGrant`, `TestEventSinkStallsWhenInsertGrantRevokedAndResumesAfterGrant` (36 giây, lượt sửa cuối `e4868da`): dừng, báo lỗi, không đưa bản hợp lệ vào DLQ, sửa xong đọc tiếp.
6. `TestEventSinkReplayInDifferentBatchesKeepsLogicalIDs`: 20 dòng vật lý, 10 ID logic.

Lượt sửa cuối:

- ClickHouse dừng 15 phút, chạy tay một lần dưới lock với `EDR_IT_CLICKHOUSE_OUTAGE=15m`: **đạt**, 942 giây. Offset đứng yên, DLQ 0, ghi đủ 21 bản ghi 19 giây sau khi kho trở lại, Event sink không khởi động lại. Ghi ở LLD 9.1 mục 4 (`cf08959`). CI giữ 75 giây.
- `e4868da`: thu quyền INSERT khi Event sink đang chạy rồi cấp lại.

Lệch khỏi ticket: tiêu chí 4 theo quyết định người dùng 20/12/2026 (spec Further Notes "Vector #24543").

Việc còn mở: giới hạn thử lại của Event sink (LLD 9.1 việc mở 5); gộp sink `events.norm.dlq` vào ngoại lệ `message.timeout.ms=0` (LLD 9.1 việc mở 8, đề xuất chưa chốt); thời hạn lưu theo gói (06.4 việc mở 1).
