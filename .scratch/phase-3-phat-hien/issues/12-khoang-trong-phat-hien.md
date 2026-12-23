# 12: Khoảng trống phát hiện: thấy, quét bù hoặc bỏ qua

**What to build:** SOC Analyst thấy đoạn giờ nào một luật chưa quét, vì sao, và tự quyết quét bù hay bỏ qua. Xem [spec Phase 3](../spec.md), nhu cầu 43–46 và 48, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 4.6, 7, 13.

**Blocked by:** [11 · Thử luật trên 1–7 ngày dữ liệu cũ](11-thu-luat-tren-du-lieu-cu.md)

**Status:** ready-for-agent

- [ ] Tạm dừng 3 giờ rồi chạy lại: console hỏi có quét bù không. Chưa trả lời thì trang Luật vẫn hiện "còn 3 giờ chưa quét".
- [ ] Quét bù cho đủ cảnh báo của đoạn đó và không báo lặp thứ đã báo.
- [ ] Bỏ qua phải có lý do và có dòng kiểm toán.
- [ ] Luật lỗi 10 lần để lại khoảng trống; sửa luật xong thì đoạn đó tự được quét lại.
- [ ] Gỡ chặn sau khôi phục: phần vừa gỡ tự được quét, đủ cả ngữ cảnh của luật đếm.
- [ ] Phần đã quá hạn lưu trước khi được quét hiện là đã mất, không hiện như đã quét đủ.
- [ ] Yêu cầu quét lại một đoạn tự chọn được.
- [ ] Dọn dữ liệu cũ mỗi giờ (`rule_match`, `alert_outbox`, `alert_group`, `scan_task`, `rule_day`) đúng hạn ở [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 5 (việc mở 13; người dùng, 23/12/2026).
