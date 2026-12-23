# 07: Luật đếm: dò mật khẩu trên KT-05 thành một cảnh báo

**What to build:** Luật đếm như "một IP đăng nhập sai từ 3 lần trong 10 phút" sinh một cảnh báo theo thứ được đếm. Xem [spec Phase 3](../spec.md), nhu cầu 29–30, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 3.3, 4.5, 4.6, 13, 14 (bước 6).

**Blocked by:** [03 · `certutil -urlcache` trên KT-05 thành một cảnh báo](03-certutil-thanh-canh-bao.md)

**Status:** ready-for-agent

- [ ] Fixture KT-05 với luật đếm từ 3 lần: topic `alert` có đúng một bản tin số lần 3.
- [ ] Đối chiếu ngẫu nhiên: nhiều lát nhỏ, một lát lớn và kết quả tính tay bằng Go bằng nhau, kể cả khi có sự kiện gửi muộn, bản sao, và phần bị chặn rồi gỡ.
- [ ] Đúng ngưỡng và quá một; cửa sổ vắt qua hai ô giờ; cửa sổ 6 giờ với các lần cách nhau 30 phút; gửi bù không cộng dồn.
- [ ] Một IP dò nhiều Máy thành một cảnh báo. `Admin` và `ADMIN` được đếm chung.
- [ ] Ngưỡng trên 500 bị từ chối lúc phân tích câu.
- [ ] Kết quả của luật đếm mang đối tượng và kết quả xử lý tại máy như luật lọc.
