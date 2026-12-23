# 20: Thử tải phát hiện và nghiệm thu Đợt 3

**What to build:** Phát hiện chạy đủ tải mà không làm chậm phần đã có của Phase 2. Xem [spec Phase 3](../spec.md), nhu cầu 63, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 4.7, 13, việc mở 3 và 9.

**Blocked by:** [13 · Chịu được tấn công dồn dập](13-chiu-tan-cong-don-dap.md), [15 · Phát hiện của Agent thành cảnh báo](15-phat-hien-cua-agent-thanh-canh-bao.md)

**Status:** ready-for-agent

- [ ] 100 Agent, 200 sự kiện mỗi giây, 50 luật lọc và 10 luật đếm trong 15 phút: luật chậm nhất trễ dưới 10 giây.
- [ ] `Ack` và tra cứu vẫn đạt ngưỡng của Phase 2.
- [ ] Số đo và trần số luật trong LLD cập nhật theo kết quả thật.
- [ ] Bài thử nằm trong `lab-load`, chạy riêng, không thuộc `make check`.
