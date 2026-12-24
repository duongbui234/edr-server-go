# 20: Thử tải phát hiện và nghiệm thu Đợt 3

**What to build:** Phát hiện chạy đủ tải mà không làm chậm phần đã có của Phase 2. Xem [spec Phase 3](../spec.md), nhu cầu 63, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 4.7, 13, việc mở 3 và 9.

**Blocked by:** [13 · Chịu được tấn công dồn dập](13-chiu-tan-cong-don-dap.md), [15 · Phát hiện của Agent thành cảnh báo](15-phat-hien-cua-agent-thanh-canh-bao.md)

**Status:** resolved

- [x] 100 Agent, 200 sự kiện mỗi giây, 50 luật lọc và 10 luật đếm trong 15 phút: luật chậm nhất trễ dưới 10 giây.
- [ ] `Ack` và tra cứu vẫn đạt ngưỡng của Phase 2.
- [x] Số đo và trần số luật trong LLD cập nhật theo kết quả thật.
- [x] Bài thử nằm trong `lab-load`, chạy riêng, không thuộc `make check`.

## Comments

**24/12/2026** Đã làm xong phần việc. Còn một câu hỏi cho người dùng nên chưa đóng.

**Cần quyết:** tiêu chí `Ack` chưa đạt trọn. `Ack` p95 đo được 1.063 ms so với ngưỡng 500 ms của Phase 2. Mọi ngưỡng khác đạt. Bài `steady` chạy cùng máy, cùng commit, không thêm luật nào, đo 1.075 ms: đây là lệch đã duyệt của Phase 2 (người dùng, 21/12/2026; kế hoạch việc mở 29), bộ phát hiện không làm nó xấu thêm. Đề xuất: ghi nhận cùng lệch đó cho Đợt 3 và đóng ticket.

| Tiêu chí | Bằng chứng |
| --- | --- |
| Luật chậm nhất trễ dưới 10 giây | 3,59 giây với 55 luật lọc và 10 luật đếm (50 lọc và 10 đếm của bài, 5 luật đi kèm server), 428 mẫu trong 15 phút; không khoảng trống, không luật lỗi |
| `Ack` và tra cứu | `Ack` p99 1.191 ms (ngưỡng 2 giây), tra được p95 3,1 giây, trang 50 dòng p95 64 ms, không mất hay trùng ID. `Ack` p95 xem ở trên |
| Số đo và trần trong LLD | [06.16 mục 4.7](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md): thêm lượt đo ở đúng trần 200 và 50, lớn nhất 9,97 giây; trần giữ nguyên |
| Bài thử trong `lab-load` | bài `detection` của `scripts/lab-load.sh`; `TestLoadReportDetectionPasses`, `TestLoadReportDetectionFails` |

Số đo chạy tại commit `adbefe1`; báo cáo và tệp thô ở `.lab-load/ticket20/` và `.lab-load/ticket20-cap/` trên máy phát triển, không vào git. Chạy lại lượt ở trần: `EDR_LOAD_TESTS=detection EDR_LOAD_FILTER_RULES=195 EDR_LOAD_COUNT_RULES=50 make lab-load`.

Còn lại:

- 06.16 việc mở 3: Vector gửi lại HTTP 408; có đặt giới hạn thời gian cho INSERT của Event sink hay không còn chờ quyết.
- 06.16 việc mở 9: chưa đo trên máy lab của R7 với kho đầy 7 ngày.
- Bài `network` và `clickhouse` của `lab-load` không chạy lại trong ticket này.

**24/12/2026** Đóng ticket với một lệch đã duyệt. **Đã chốt** (người dùng, 24/12/2026): theo đề xuất ở trên, ghi `Ack` p95 chưa đạt, như Phase 2. Tiêu chí 2 vẫn `[ ]`: `Ack` p95 1.063 ms so với ngưỡng 500 ms; tra cứu và mọi ngưỡng khác đạt. Ngưỡng Q31 không đổi; việc giảm độ trễ theo dõi ở [ticket 22 của Phase 2](../../phase-2-su-kien/issues/22-giam-do-tre-ack-p95.md) (kế hoạch việc mở 29). Các mục "Còn lại" ở trên vẫn mở.
