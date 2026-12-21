# 06: Đưa bản ghi lỗi vào DLQ mà không vượt offset

**What to build:** Bản ghi hoặc envelope không chuẩn hoá được đi DLQ với đủ thông tin để phát lại; bản ghi hợp lệ cùng lô vẫn đi tiếp; offset nguồn không vượt phần chưa tới đích bền. Xem [spec Phase 2](../spec.md), nhu cầu 28–29, 31; Q15, Q23–Q24; 06.4 mục 3; LLD 9.1 mục 3.1 và 4.

**Blocked by:** [05 · Chuẩn hoá KT-05 sang OCSF bằng Event normalize](05-chuan-hoa-kt05-sang-ocsf.md)

**Status:** resolved

**Quyết định 20/12/2026 (người dùng):** VRL không cắt được byte gốc của một phần tử. Bản ghi DLQ giữ nguyên byte envelope `RawUplinkBatch` đọc từ Kafka, kèm index gốc, mã lỗi và toạ độ nguồn; không mã hoá lại phần tử. Công cụ DLQ (ticket 07) cắt byte phần tử từ envelope khi xem và phát lại. Sửa 06.4 mục 3 “Lỗi dữ liệu và phát lại” và LLD 9.1 mục 3.1 theo quyết định này, ghi dòng thay đổi theo AGENTS.md.

- [x] DLQ theo nguồn, bắt đầu với `events.raw.dlq`, giữ 7 ngày. Tên và Kafka key theo đề xuất của 06.4; đánh dấu 06.4 việc mở 9 khi chốt.
- [x] Bản ghi 43 thiếu kết quả đăng nhập: 42 và 44 giữ nguyên ID. DLQ có topic, partition, offset, index 1, số 43, phiên bản, mã lỗi, giờ phát hiện, byte envelope gốc (để cắt ra byte phần tử) và thông tin dựng lại ID, nhóm, tên Máy, giờ nhận. Không tính 43 là lần đăng nhập thất bại.
- [x] Envelope hỏng ở partition 2, offset 101: giữ nguyên byte, key `agent.events.raw:2:101`, không gán Agent hay ID giả. Thiếu toạ độ thì dừng partition trước khi xác nhận offset.
- [x] DLQ không ghi được: offset nguồn đã commit (đọc từ broker) không vượt bản ghi lỗi. **Đổi (người dùng, 20/12/2026):** ca DLQ từ chối hẳn chuyển sang [ticket 21](21-kiem-soat-vector-24543.md) (Vector #24543, chấp nhận có kiểm soát). Lỗi dữ liệu lặp lại không tạo vòng thử lại vô hạn ở Event normalize.
- [x] Bộ đếm theo mã lỗi (tập cố định, nhãn có giới hạn) cho Tình trạng thu thập. Không ghi nội dung bản ghi vào log.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/06-dlq-cho-ban-ghi-loi`, merge `f5cb20e` vào `phase2/integration`. Lượt sửa cuối merge `e2f9d3e`.

Bằng chứng theo tiêu chí:

1. `events.raw.dlq` giữ 7 ngày, tối đa 2 MiB; tên và key theo đề xuất của 06.4. 06.4 việc mở 9 chưa chốt nên chưa đánh dấu; tiêu chí chỉ yêu cầu đánh dấu khi chốt.
2. `TestEventNormalizeSendsRecord43ToDLQWithOriginalEnvelope`: 42 và 44 giữ ID; value là byte envelope gốc, header có toạ độ nguồn, index 1, số 43, phiên bản, mã lỗi, giờ phát hiện và thông tin dựng lại; 43 không thành sự kiện; log không chứa nội dung bản ghi.
3. `TestEventNormalizeKeepsBrokenEnvelopeBytesInDLQ` (Redpanda thật, toạ độ thật ở partition 0). Ca partition 2, offset 101 với key `agent.events.raw:2:101` chạy ở unit Vector `deploy/vector/tests/event-normalize-dlq.test.yaml`. Thiếu toạ độ: `TestEventNormalizeHaltsPartitionWhenSourceCoordinatesMissing`.
4. DLQ không ghi được: `TestEventNormalizeHoldsOffsetWhileDLQUnwritable` (lượt sửa cuối, `d8300f1`) đọc offset đã commit từ broker, không vượt bản ghi lỗi; khi DLQ ghi lại được có đúng một bản ghi DLQ, không vòng lặp. Ca DLQ từ chối hẳn chuyển sang ticket 21 theo quyết định người dùng 20/12/2026 (`TestEventNormalizeRecoversRecordRejectedByDLQ`).
5. `TestEventNormalizeCountsDLQRecordsByErrorCode`: `edr_event_normalize_dlq_records_total{error_code,source_topic}`, mọi mã có mẫu 0.

Lượt sửa cuối: `d8300f1` thêm test lỗi tạm thời của DLQ mà ticket 06 còn thiếu.

Lệch khỏi ticket: không có.

Việc còn mở: tên DLQ, key và cấu hình topic (06.4 việc mở 9, bản nháp); cách dừng partition bằng sink cố ý không giao được là đề xuất chưa chốt (LLD 9.1 mục 3.1); ca Compose cho nhánh Event normalize (LLD 9.1 việc mở 7, đề xuất chưa chốt).
