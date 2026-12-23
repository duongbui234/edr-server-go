# 10: Bật, chạy thử trên sự kiện mới và tạm dừng luật

**What to build:** SOC Analyst điều khiển vòng đời của luật: Nháp, Chạy thử, Bật cảnh báo, Tạm dừng. Xem [spec Phase 3](../spec.md), nhu cầu 33–35 và 41, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 3.2, 10, 13.

**Blocked by:** [09 · Viết, sửa và nhân bản luật](09-viet-sua-nhan-ban-luat.md)

**Status:** ready-for-agent

- [ ] Chạy thử đếm số lần khớp trên sự kiện mới mà không tạo cảnh báo.
- [ ] Bật luật chưa từng chạy thử: thiếu xác nhận thì bị từ chối và chế độ giữ nguyên; có xác nhận thì bật, kiểm toán ghi rõ.
- [ ] Luật vừa bật chỉ xét sự kiện từ lúc đó.
- [ ] Đổi chế độ đúng lúc luật đang quét: không mất và không đếm lặp kết quả.
- [ ] Vượt trần số luật đang chạy thì bị từ chối kèm lý do.
- [ ] Tạm dừng rồi chạy lại để lại một khoảng trống chờ người quyết.
- [ ] Đồng hồ kho lùi trong lúc một luật đang tạm dừng, hoặc còn bị tiến trình đã chết giữ, thì luật đó không bỏ sót: khi nhận việc so mốc an toàn với mốc cao nhất của mọi luật ([06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md), việc mở 15; người dùng, 23/12/2026).
