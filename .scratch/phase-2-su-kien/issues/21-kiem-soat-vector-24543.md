# 21: Kiểm soát rủi ro Vector #24543

**What to build:** Người dùng chốt ngày 20/12/2026: giữ Vector cho Event normalize và Event sink, chấp nhận lỗi #24543 (Vector commit offset vượt bản ghi mà đích từ chối hẳn) có kiểm soát. Không có bản ghi nào mất im lặng: nguyên nhân cấu hình bị chặn trước, bản ghi bị từ chối được cảnh báo kèm toạ độ, người vận hành xử lý lại được trong hạn giữ của topic nguồn. Xem [spec Phase 2](../spec.md), Further Notes “Vector #24543”, hàng kiểm thử “Offset 100 và 102 thành công, 101 lỗi”; Q15, Q35; LLD 9.1 mục 4, việc mở 5 và 7; 06.4 mục 3.

**Blocked by:** [06 · Đưa bản ghi lỗi vào DLQ mà không vượt offset](06-dlq-cho-ban-ghi-loi.md), [07 · Công cụ vận hành DLQ](07-cong-cu-van-hanh-dlq.md), [08 · Ghi kho ClickHouse bằng Event sink](08-ghi-kho-clickhouse-bang-event-sink.md)

**Status:** resolved

- [x] Chặn nguyên nhân cấu hình: kích thước bản ghi tối đa của DLQ, của producer và của đích không nhỏ hơn của topic nguồn; Event normalize và Event sink kiểm topic, quyền ghi và schema đích lúc khởi động và từ chối chạy khi thiếu; `lab-smoke` kiểm các điều kiện này.
- [x] Ghim Vector 0.54, giữ sink sẵn có và chỉ vá bước xác nhận của Kafka source. Khi Kafka source nhận kết quả xác nhận chuyển giao thất bại do DLQ từ chối hoặc ClickHouse trả 4xx, ghi log có cấu trúc với `topic`, `partition`, `offset` nguồn chính xác của bản ghi, không ghi nội dung bản ghi. Bản ghi bị từ chối tăng bộ đếm riêng theo thành phần và mã lỗi (nhãn có giới hạn). Tình trạng thu thập (ticket 11) hoặc cảnh báo vận hành đọc được bộ đếm này. Nếu ticket 11 chưa gộp, ghi lại để ticket 11 nối vào.
- [x] Công cụ vận hành (cùng công cụ DLQ của ticket 07) có lệnh lùi offset của consumer group `edr-event-normalize` hoặc `edr-event-sink` về một toạ độ, có chạy thử, có kiểm toán (người thực hiện, phạm vi, kết quả), từ chối khi consumer group còn đang chạy hoặc toạ độ đã hết hạn giữ.
- [x] Test thật (bật mặc định, thay test đang skip `TestEventNormalizeDoesNotCommitPastRecordRejectedByDLQ`): offset 100, 102 thành công, 101 bị DLQ từ chối và 101 bị ClickHouse trả 4xx. Cảnh báo của mỗi ca có đủ `topic`, `partition`, `offset` của bản ghi 101 do Kafka source ghi ra khi nhận kết quả xác nhận chuyển giao thất bại thực tế. Offset biết sẵn từ dữ liệu test không đủ để nghiệm thu. Sau khi sửa cấu hình và lùi offset về 101, 101 được xử lý lại và tra cứu thấy đúng một lần, 100 và 102 không bị đếm hai lần.
- [x] Sửa LLD 9.1 mục 4 và việc mở 5, 7, 06.4 mục 3, và 04.3 nếu 04.3 hứa “offset không vượt bản ghi lỗi”: ghi quyết định “chấp nhận có kiểm soát (người dùng, 20/12/2026)”, phần bù và quyết định bổ sung về bản vá. Ghi điều kiện nâng phiên bản và bỏ bản vá riêng khi bản upstream được kiểm chứng đáp ứng cùng tiêu chí ở cả hai sink. Theo quy tắc ghi thay đổi của AGENTS.md.

## Comments

- **Chốt bổ sung (người dùng, 20/12/2026): “Giữ tọa độ chính xác, cho phép vá nhỏ Vector ở bước xác nhận Kafka”.** Thay quyết định loại bản vá riêng trước đó trong phạm vi bước xác nhận của Kafka source trên Vector 0.54. Giữ các biện pháp kiểm soát đã chốt và sink sẵn có của Vector.

**21/12/2026.** Đóng ticket. Nhánh `phase2/21-kiem-soat-vector-24543`, merge `fc43d2a` vào `phase2/integration`. Lượt sửa cuối merge `2669743`.

Bằng chứng theo tiêu chí:

1. `deploy/vector/start.sh` gọi `edr-vector-preflight` trước khi Vector vào group: kiểm READ nguồn, WRITE đích và DLQ, `max.message.bytes` (chừa tối thiểu 4 KiB), quyền INSERT và schema ClickHouse. `TestVectorPreflightRejectsAnUndersizedDLQ`, `TestVectorPreflightRejectsAnUndersizedScanDLQ`, `TestVectorPreflightChecksClickHouseUsingSinkCredentials`; `scripts/lab-smoke.sh` gọi lại cùng lệnh.
2. Vector ghim 0.54.0; `deploy/vector/kafka-source-delivery.patch` chỉ vá bước xác nhận của Kafka source, ghi log JSON `EDR Kafka source record was not delivered` với `topic`, `partition`, `offset`, `error_code`, không có payload. Bộ đếm `edr_kafka_source_delivery_failures_total{component_id,error_code}`; Tình trạng thu thập đọc ở `internal/eventsearch/collection.go` (ticket 11).
3. `edr-dlq rewind --group … --source topic:partition:offset [--dry-run]`: kiểm toán start/finish, từ chối group còn chạy hoặc toạ độ đã hết hạn. `TestDLQToolRewindsAnInactiveGroup`, `TestScanHistoryRewindOnlyAllowsSourceGroupPair`.
4. `TestEventNormalizeRecoversRecordRejectedByDLQ`, `TestEventSinkRecoversRecordRejectedByClickHouse`, bật mặc định, thay test skip cũ (đã xoá): lấy offset 101 từ log xác nhận thật, thấy broker đã commit 103, lùi về 101, rồi đúng ba ID logic 100–102. Nhánh Event sink cũng chạy trên Compose ở `make lab-events` ca 4 qua HTTPS.
5. LLD 9.1 mục 4, việc mở 5 và 7, 06.4 mục 3 và 04.3 v0.12 ghi quyết định "chấp nhận có kiểm soát (người dùng, 20/12/2026)", phần bù, chốt bổ sung về bản vá và điều kiện nâng phiên bản, bỏ bản vá.

Lượt sửa cuối:

- `507b554`: hai test phục hồi đếm thêm qua đường đọc loại trùng của Event Search, mỗi ID logic đúng một lần.
- `f8dc251`: đọc toạ độ một lần, đặt tên các giá trị kiểm toán của lệnh lùi offset.
- `07ba77b`: CA bắt buộc cho Vector.

Lệch khỏi ticket: không có.

Việc còn mở: ca Compose cho nhánh Event normalize (LLD 9.1 việc mở 7, đề xuất chưa chốt, trước Phase 7); theo dõi bản sửa upstream để bỏ bản vá (spec Further Notes, LLD 9.1 mục 4).
