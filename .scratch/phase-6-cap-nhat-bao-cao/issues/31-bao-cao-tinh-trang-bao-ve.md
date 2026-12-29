# 31: Tạo báo cáo tình trạng bảo vệ và xem trên màn hình

**What to build:** SOC Analyst chọn mẫu, nhóm và khoảng thời gian, làm việc khác trong lúc chờ, rồi mở báo cáo trên màn hình. Ticket mở cả đường của container Report Service. Xem [spec Phase 6](../spec.md), nhu cầu 68, 69, 71, 72, 74, mục Ranh giới, Báo cáo.

**Blocked by:** [29 · Xu hướng 30 ngày](29-xu-huong-30-ngay.md), [30 · LLD Report Service](30-lld-report-service.md)

**Status:** ready-for-agent

- [ ] Report Service chạy với database, role và danh tính mTLS riêng, không đọc thẳng database nào khác.
- [ ] Báo cáo có trạng thái chờ, đang tạo, xong, lỗi. Tối đa hai báo cáo tạo cùng lúc, phần còn lại xếp hàng.
- [ ] Mở lại sau một tuần vẫn đúng số lúc tạo. Báo cáo ghi nhóm, khoảng thời gian, giờ tạo, người tạo và tiêu chí lúc đó.
- [ ] Số trong báo cáo bằng số trên dashboard cùng lúc.
- [ ] Giết Report Service ở từng bước: không có báo cáo dở, chạy lại hoặc báo lỗi.
- [ ] Read-only xem được trên màn hình; gọi thẳng tuyến tạo thì bị từ chối, có kiểm toán.
- [ ] Mục Báo cáo vào được thanh điều hướng mà vẫn một dòng từ màn 1280px. Ticket 03 để lại: Administrator đã có 13 mục và hết chỗ ở 1280px, nên ticket này phải đổi cách xếp mục.
