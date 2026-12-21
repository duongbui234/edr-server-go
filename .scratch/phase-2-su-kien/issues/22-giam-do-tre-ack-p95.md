# 22: Giảm độ trễ `Ack` p95 khi tải đều

**What to build:** Đưa `Ack` p95 của bài tải đều `make lab-load` về ngưỡng Q31 (≤ 500 ms), không làm hỏng các ngưỡng đã đạt. Ticket theo dõi cho đợt tối ưu hiệu năng sau Phase 2, theo quyết định người dùng ngày 21/12/2026: Phase 2 ghi `Ack` p95 chưa đạt và làm sau ([spec Phase 2](../spec.md), Further Notes; [ticket 19](19-thu-tai-2b.md)). Xem kế hoạch việc mở 29 và 23 (R9), [LLD 9.1 mục 6](../../../docs/06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md) đoạn “Đo lại ở lượt sửa cuối”, Q31–Q34 của kế hoạch.

**Blocked by:** không. Cần Techlead chọn hướng (R9) trước khi viết mã.

**Status:** needs-triage

## Bối cảnh và số đo

Lượt sửa cuối Phase 2 đo `Ack` theo Q33, từ lần gửi đầu của lô tới `Ack` hợp lệ (commit `bc26df1` và `dae48bf`, 100 Agent, 2 sự kiện/giây mỗi Agent, gom tối đa một giây, máy chủ 20 CPU dùng chung):

| Bài | `Ack` từ lần gửi đầu p50 / p95 / p99 / lớn nhất | `Ack` lần gửi cuối p95 / p99 | Lần thử lại (Q34) | Khoảng `Ack` lớn nhất |
| --- | --- | --- | --- | --- |
| Tải đều 15 phút | 43 / 1.061 / 1.186 / 3.439 ms | 72 / 88 ms | 6.952 trên 65.534 lô | 4,9 s |
| Dừng ClickHouse 5 phút | 38 / 1.044 / 1.176 / 3.431 ms | 67 / 82 ms | 4.295 | 4,9 s |

Nguyên nhân đã phân tích: 100 Agent bắt đầu cùng mốc nên lô tới Gateway gần như cùng lúc, vượt trần 64 lô xử lý đồng thời (`EDR_AGENT_GATEWAY_MAX_CONCURRENT_BATCHES`, [`internal/agentgateway/agentgateway.go`](../../../internal/agentgateway/agentgateway.go)). Khoảng 10 % lô nhận `RETRY_LATER` kèm `retry_after_ms` 1 giây; simulator chờ theo lịch Q34 (từ 1 giây, gấp đôi, jitter ±20 %), nên p95 rơi vào nhóm lô bị thử lại. Lần gửi được nhận vẫn nhanh (p95 72 ms), Redpanda và kho không phải nút cổ chai. Khoảng `Ack` lớn nhất 4,9 giây sát ngưỡng 5 giây giữa hai `Ack` (Q31–Q32).

## Hướng xử lý (Techlead chọn, R9)

1. **Trần lô đồng thời của Gateway.** Nâng hoặc tính theo tài nguyên; đo CPU, RAM của Gateway và độ trễ ghi Redpanda khi nâng.
2. **`retry_after_ms` và backoff `RETRY_LATER`.** Gợi ý chờ ngắn hơn 1 giây khi quá tải ngắn, hoặc theo độ dài hàng chờ; xét lịch Q34 cho riêng `RETRY_LATER` (khác lỗi mạng).
3. **Lệch pha khởi động của Agent.** Jitter lúc mở phiên và lúc gom lô đầu, để Agent không cùng mốc. Phần này chạm hợp đồng với EDR Agent thật (04.2 mục 11), cần đối chiếu với đội Agent.

Có thể kết hợp. Hướng nào đổi hợp đồng 06.1 hay hành vi của EDR Agent thì trình đổi LLD trước.

## Tiêu chí nghiệm thu

- [ ] Techlead chọn hướng, ghi vào kế hoạch việc mở 29 và R9 (kế hoạch việc mở 23, LLD 9.1 mục 6).
- [ ] Bài tải đều `make lab-load`, đo `Ack` từ lần gửi đầu theo Q33: p95 ≤ 500 ms, p99 ≤ 2 giây.
- [ ] Hai bài còn lại (ngắt mạng 99 Agent, dừng ClickHouse) vẫn đạt mọi ngưỡng Q31–Q32: tra được p95 ≤ 10 giây, trang 50 dòng p95 ≤ 3 giây, bắt kịp trong 5 phút, Agent gửi đều nhận hai `Ack` liên tiếp cách nhau tối đa 5 giây, không mất hay trùng ID logic.
- [ ] Gateway vẫn chống quá tải: heartbeat và quản lý phiên được phục vụ khi lô bị từ chối (`TestGatewayOverloadAnswersRetryLaterAndKeepsServingSessions` hoặc test thay thế).
- [ ] Ghi số đo mới vào LLD 9.1 mục 6; đánh dấu kế hoạch việc mở 29 là **Đã chốt** kèm nguồn.

## Comments
