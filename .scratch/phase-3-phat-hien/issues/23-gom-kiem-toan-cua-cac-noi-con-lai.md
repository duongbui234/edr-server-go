# 23: Gom kiểm toán của các nơi còn lại

**What to build:** Thao tác ở Detection engine, Alert Management, Event Search và công cụ DLQ cũng hiện trên trang Kiểm toán, kể cả bản ghi có trước nâng cấp. Xem [spec Phase 3](../spec.md), nhu cầu 64, và [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 8.1, 8.4, 8.9.

**Blocked by:** [22 · Gom kiểm toán của Agent Management qua topic `audit`](22-gom-kiem-toan-cua-agent-management.md)

**Status:** ready-for-agent

- [ ] Mỗi nơi có migration hàng chờ và chép bản cũ; một thao tác thật của mỗi nơi hiện trên trang.
- [ ] Alert Management và Event Search có producer; Event Search có danh tính Redpanda mới, biến môi trường và ACL. Redpanda dừng không làm Event Search ngừng trả kết quả.
- [ ] `edr-dlq replay` và `rewind` gửi hàng chờ cuối lượt trong tối đa 10 giây; `edr-dlq audit-flush` chạy được; gửi lỗi không làm lệnh thất bại.
- [ ] `make lab-up` trên lab cũ đưa bản ghi DLQ có trước nâng cấp vào kho.
- [ ] Đo bản ghi lớn nhất có thể có (phạm vi chặn sau khôi phục, danh sách ID sự kiện đã xem) so với giới hạn 1 MiB và ghi số đo vào 06.23 mục 8.2.

## Comments

**24/12/2026** Chờ người dùng duyệt 06.23 mục 8. Duyệt xong đổi `Status` sang `ready-for-agent`.

**24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt 06.23 mục 8, bắt đầu viết mã.
