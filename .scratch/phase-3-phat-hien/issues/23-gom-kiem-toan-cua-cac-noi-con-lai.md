# 23: Gom kiểm toán của các nơi còn lại

**What to build:** Thao tác ở Detection engine, Alert Management, Event Search và công cụ DLQ cũng hiện trên trang Kiểm toán, kể cả bản ghi có trước nâng cấp. Xem [spec Phase 3](../spec.md), nhu cầu 64, và [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 8.1, 8.4, 8.9.

**Blocked by:** [22 · Gom kiểm toán của Agent Management qua topic `audit`](22-gom-kiem-toan-cua-agent-management.md)

**Status:** resolved

- [x] Mỗi nơi có migration hàng chờ và chép bản cũ; một thao tác thật của mỗi nơi hiện trên trang.
- [x] Alert Management và Event Search có producer; Event Search có danh tính Redpanda mới, biến môi trường và ACL. Redpanda dừng không làm Event Search ngừng trả kết quả.
- [x] `edr-dlq replay` và `rewind` gửi hàng chờ cuối lượt trong tối đa 10 giây; `edr-dlq audit-flush` chạy được; gửi lỗi không làm lệnh thất bại.
- [x] `make lab-up` trên lab cũ đưa bản ghi DLQ có trước nâng cấp vào kho.
- [x] Đo bản ghi lớn nhất có thể có (phạm vi chặn sau khôi phục, danh sách ID sự kiện đã xem) so với giới hạn 1 MiB và ghi số đo vào 06.23 mục 8.2.

## Comments

**24/12/2026** Chờ người dùng duyệt 06.23 mục 8. Duyệt xong đổi `Status` sang `ready-for-agent`.

**24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt 06.23 mục 8, bắt đầu viết mã.

**24/12/2026** Xong trên nhánh `phase3/dot-4-ticket-23`.

| Tiêu chí | Bằng chứng |
| --- | --- |
| Migration hàng chờ, chép bản cũ; thao tác thật của mỗi nơi | `TestAuditSourcesQueueOldAndNewRecords`; lab nâng cấp bên dưới |
| Producer của Alert Management và Event Search; danh tính, biến, ACL; Redpanda dừng | `TestServiceServesOnlyAPIGateway` (gói alertmanagement), `TestDetectionEngineSendsAuditCopies`, `TestEventSearchRunSendsAuditCopies`; lab bên dưới |
| `edr-dlq replay`, `rewind`, `audit-flush`; gửi lỗi không làm lệnh thất bại | `TestDLQToolSendsItsAuditCopies` |
| Bản ghi DLQ có trước nâng cấp | Lab nâng cấp bên dưới |
| Đo bản ghi lớn nhất | 06.23 mục 8.2, đo trên PostgreSQL 16.16; đối soát vượt trần là việc mở 13 |

`make check-fast`, `make proto-sync` và `go test -race -count=1 ./test/integration/...` đạt. `make check` chạy ở cuối đợt.

Lab nâng cấp (project Compose tạm, đã xoá): dựng lab bằng mã `main`, làm một thao tác ở mỗi nơi, rồi `make lab-up` bằng mã của nhánh này (in `audit-flush pending=0`).

- 31 bản ghi của sáu database trước nâng cấp đều có trong `audit_archive`, gồm ba bản ghi của một lượt `dlq replay`; hàng chờ của năm nơi rỗng, `audit_archive_reject` rỗng.
- Sau nâng cấp làm lại các thao tác: `GET /api/v1/audit` có bản ghi của cả sáu service, `rejected_count` bằng 0.
- Dừng Redpanda: `GET /api/v1/events` vẫn trả 200, một dòng nằm ở hàng chờ; bật lại thì hàng chờ rỗng trong vài giây.
- Danh tính `event-search` bị từ chối khi ghi `alerts`, `events.raw` và khi đọc `audit`.

`scripts/lab-env.sh` thêm `EDR_KAFKA_EVENT_SEARCH_PASSWORD` vào `deploy/compose/.env` đã có. Kiểm ACL của topic `audit` trong `lab-smoke` để ở ticket 28.
