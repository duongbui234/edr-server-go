# 21: Kiểm soát rủi ro Vector #24543

**What to build:** Người dùng chốt ngày 20/12/2026: giữ Vector cho Event normalize và Event sink, chấp nhận lỗi #24543 (Vector commit offset vượt bản ghi mà đích từ chối hẳn) có kiểm soát. Không có bản ghi nào mất im lặng: nguyên nhân cấu hình bị chặn trước, bản ghi bị từ chối được cảnh báo kèm toạ độ, người vận hành xử lý lại được trong hạn giữ của topic nguồn. Xem [spec Phase 2](../spec.md), Further Notes “Vector #24543”, hàng kiểm thử “Offset 100 và 102 thành công, 101 lỗi”; Q15, Q35; LLD 9.1 mục 4, việc mở 5 và 7; 06.4 mục 3.

**Blocked by:** [06 · Đưa bản ghi lỗi vào DLQ mà không vượt offset](06-dlq-cho-ban-ghi-loi.md), [07 · Công cụ vận hành DLQ](07-cong-cu-van-hanh-dlq.md), [08 · Ghi kho ClickHouse bằng Event sink](08-ghi-kho-clickhouse-bang-event-sink.md)

**Status:** ready-for-agent

- [ ] Chặn nguyên nhân cấu hình: kích thước bản ghi tối đa của DLQ, của producer và của đích không nhỏ hơn của topic nguồn; Event normalize và Event sink kiểm topic, quyền ghi và schema đích lúc khởi động và từ chối chạy khi thiếu; `lab-smoke` kiểm các điều kiện này.
- [ ] Bản ghi bị đích từ chối hẳn (DLQ từ chối, ClickHouse 4xx) tăng một bộ đếm riêng theo thành phần và mã lỗi (nhãn có giới hạn), và ghi log có cấu trúc kèm topic, partition, offset nguồn, không ghi nội dung bản ghi. Tình trạng thu thập (ticket 11) hoặc cảnh báo vận hành đọc được bộ đếm này; nếu ticket 11 chưa gộp, ghi lại để ticket 11 nối vào.
- [ ] Công cụ vận hành (cùng công cụ DLQ của ticket 07) có lệnh lùi offset của consumer group `edr-event-normalize` hoặc `edr-event-sink` về một toạ độ, có chạy thử, có kiểm toán (người thực hiện, phạm vi, kết quả), từ chối khi consumer group còn đang chạy hoặc toạ độ đã hết hạn giữ.
- [ ] Test thật (bật mặc định, thay test đang skip `TestEventNormalizeDoesNotCommitPastRecordRejectedByDLQ`): offset 100, 102 thành công, 101 bị DLQ từ chối và 101 bị ClickHouse trả 4xx; cảnh báo có toạ độ 101; sửa cấu hình, lùi offset về 101; 101 được xử lý lại và tra cứu thấy đúng một lần, 100 và 102 không bị đếm hai lần.
- [ ] Sửa LLD 9.1 mục 4 và việc mở 5, 7, 06.4 mục 3, và 04.3 nếu 04.3 hứa “offset không vượt bản ghi lỗi”: ghi quyết định “chấp nhận có kiểm soát (người dùng, 20/12/2026)”, phần bù và điều kiện bỏ phần bù khi upstream sửa. Theo quy tắc ghi thay đổi của AGENTS.md.
