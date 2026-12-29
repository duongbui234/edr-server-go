# 21: LLD gói luật

**What to build:** Phần thiết kế nối vào [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md): khuôn tệp luật trong gói, xem trước, áp dụng, gỡ. LLD được duyệt trước khi viết mã của ticket 22–24. Xem [spec Phase 6](../spec.md), nhu cầu 48–56, mục Gói luật.

**Blocked by:** [01 · LLD Update Service và dạng gói](01-lld-update-service.md)

**Status:** ready-for-agent

- [ ] Có khuôn `rules.json`, luật kiểm từng trường, và danh tính của luật qua các phiên bản.
- [ ] Có cách tính bản xem trước, cách nhận ra bản xem trước đã cũ, và giao dịch áp dụng 200 luật không làm hở đoạn nào.
- [ ] Có bảng: luật mới, đổi, bỏ, SOC đã Tạm dừng, SOC đã nhân bản, vượt trần thì mỗi loại ra sao.
- [ ] Nêu cách gỡ gói đang chờ, gói bị từ chối và gói đang dùng, vì trang Gói cập nhật chỉ xoá được gói luật mà Detection engine chưa giữ.
- [ ] Theo đúng thứ tự xét tình trạng và quy tắc "mới hơn" ở 06.20 mục 8.3.
- [ ] Bỏ giá trị `sql` khỏi lược đồ luật (Q7).
- [ ] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [ ] LLD đã duyệt. Ticket 22–24 sửa lại nếu LLD đổi yêu cầu.
