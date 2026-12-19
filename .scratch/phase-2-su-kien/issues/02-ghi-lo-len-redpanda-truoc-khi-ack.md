# 02: Ghi lô lên Redpanda trước khi `Ack`

**What to build:** Gateway ghi lô đã giữ chỗ lên `agent.events.raw` và chỉ trả `Ack` khi broker đã xác nhận mọi phần. Sau ticket này, ba lần đăng nhập thất bại của KT-05 nằm bền trên bus trước khi Agent được xoá. Xem [spec Phase 2](../spec.md), nhu cầu 1–3, 5, 12; Q5, Q10; 06.1 “Trình tự ghi lô” bước 3–5; [06.4](../../../docs/06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) mục 1–2.

**Blocked by:** [01 · Agent Management sở hữu mốc nhận](01-agent-management-so-huu-moc-nhan.md)

**Status:** ready-for-agent

- [ ] Topic `agent.events.raw` được tạo khi dựng lab, giữ 72 giờ; lab vẫn tắt tự tạo topic.
- [ ] Hợp đồng `RawUplinkBatch` thêm `queue_epoch` và `hostname` theo 06.4. Gateway tạo một envelope cho mỗi khoảng liên tiếp cùng nhóm, tên Máy và giờ nhận, key `agent_id`, giữ nguyên byte và thứ tự phần tử. Ví dụ 44 và 45–50 ở việc 2.1 của kế hoạch đúng khi đọc lại từ Redpanda thật.
- [ ] Ghi ngoài giao dịch PostgreSQL với `acks=all`. Chỉ gọi `CommitUplink` khi mọi phần đã được xác nhận. Một phần lỗi thì mốc giữ nguyên; lần gửi lại có thể tạo bản sao cùng ID, nhóm, tên Máy và giờ nhận.
- [ ] Adapter ghi bus thay được trong test (seam mới duy nhất của spec) để dừng đúng trước và sau khi broker nhận. Test tích hợp vẫn đọc lại key và envelope từ Redpanda thật.
- [ ] Broker hết hạn chờ: trả `RETRY_LATER` kèm thời gian chờ, chỗ giữ còn nguyên. Mất phản hồi `CommitUplink`: đóng phiên `SERVER_UNAVAILABLE`, Agent nối lại và gửi đúng phần chưa xác nhận (hai ca mất phản hồi ở mục 4 của kế hoạch).
- [ ] Không dùng đường phát trạng thái kết nối (cho phép mất tin) để xác nhận lô.
- [ ] KT-05 chạy hai lần với cùng tệp trạng thái: bus có đúng các bản ghi đã gửi, lần hai gửi tiếp từ số sau mốc, không gửi lại phần đã `Ack`.
