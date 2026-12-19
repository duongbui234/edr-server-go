# 04: Giới hạn lô, nhịp thử lại và chống quá tải

**What to build:** Agent giả lập và Agent Gateway giữ đúng giới hạn lô, nhịp thử lại và chống quá tải, để một Agent lỗi hay một nhóm Máy nối lại đồng loạt không làm hỏng phần còn lại. Xem [spec Phase 2](../spec.md), nhu cầu 3, 6–9, 13; Q11, Q12, Q22, Q34, Q46, Q47.

**Blocked by:** [02 · Ghi lô lên Redpanda trước khi `Ack`](02-ghi-lo-len-redpanda-truoc-khi-ack.md)

**Status:** ready-for-agent

- [ ] Simulator chia lô tối đa 256 bản ghi và 256 KiB payload protobuf. Gateway kiểm hai giới hạn trước khi giải mã, rồi phiên bản, số phần tử thực tế và khoảng số không tràn; sai cấu trúc trả `INVALID_BATCH` cho cả lô trước khi giữ chỗ. Thử đúng trần và vượt từng trần một bản ghi hoặc một byte.
- [ ] Bản ghi đơn quá 256 KiB bị simulator từ chối trước khi cấp số. Lô một phần tử đúng 256 KiB vẫn được nhận. Số kế tiếp liên tục, hàng đợi giữ nguyên, bộ đếm lỗi theo loại dữ liệu tăng đúng một.
- [ ] Thay nội dung bản ghi 44 đang giữ chỗ khi đổi cách ghép lô: `SEQ_CONFLICT`, cả lô bị từ chối trước khi ghi bus, mốc và nội dung trên bus không đổi. Simulator dừng luồng đó và giữ dữ liệu để đối soát.
- [ ] Lịch thử lại Q34 với đồng hồ điều khiển được: chờ từ 1 giây, gấp đôi, jitter ±20%, trần 60 giây, luôn chờ ít nhất `retry_after_ms`, sau 10 lần thất bại báo suy giảm và nghỉ 5 phút. Tín hiệu mạng phục hồi đánh thức sớm nhưng vẫn có jitter và vẫn tôn trọng `retry_after_ms` (Q46).
- [ ] Mỗi luồng chỉ chờ một lô hoặc một `GapNotice` tại một thời điểm. Mỗi Agent gửi bù tối đa 100 bản ghi/giây. Mỗi Gateway xử lý tối đa 64 lô đồng thời; quá tải trả `RETRY_LATER` tối thiểu 1 giây, heartbeat và quản lý phiên vẫn được phục vụ.
