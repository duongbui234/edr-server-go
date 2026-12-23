# 13: Chịu được tấn công dồn dập

**What to build:** Khi bị dò hàng nghìn lần mỗi giây, SOC Analyst vẫn được báo ngay và một luật ồn không làm hệ thống mù hay đầy database. Xem [spec Phase 3](../spec.md), nhu cầu 49–52, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 4.2, 13.

**Blocked by:** [07 · Luật đếm: dò mật khẩu trên KT-05 thành một cảnh báo](07-luat-dem.md), [12 · Khoảng trống phát hiện: thấy, quét bù hoặc bỏ qua](12-khoang-trong-phat-hien.md)

**Status:** ready-for-agent

- [ ] Một IP dò 1.000 lần mỗi giây trong 10 phút: có cảnh báo "từ N lần trở lên", có một khoảng trống, các luật khác không trễ.
- [ ] Cảnh báo dừng ở 1.000 kết quả nhưng vẫn cập nhật giờ cuối và Máy mới.
- [ ] Luật chạm 50.000 kết quả trong ngày: Máy mới vẫn có cảnh báo.
- [ ] Luật chạm 100.000 kết quả: ngừng lưu tới hết ngày, phần còn lại thành khoảng trống.
- [ ] Hai trần theo ngày về 0 lúc 03:00 giờ Việt Nam. Quét bù không ăn vào trần của luật đang chạy.
