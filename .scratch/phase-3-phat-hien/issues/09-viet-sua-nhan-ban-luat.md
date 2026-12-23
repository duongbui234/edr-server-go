# 09: Viết, sửa và nhân bản luật

**What to build:** SOC Analyst viết luật lọc hoặc luật đếm, được chỉ đúng chỗ sai, và lưu ở chế độ Nháp. Xem [spec Phase 3](../spec.md), nhu cầu 28, 31, 36–40, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 3.2, 3.3, 10.

**Blocked by:** [07 · Luật đếm: dò mật khẩu trên KT-05 thành một cảnh báo](07-luat-dem.md), [08 · Trang Luật: xem hệ thống đang canh những gì](08-trang-luat-chi-xem.md)

**Status:** ready-for-agent

- [ ] Câu sai được gạch chân đúng vị trí, có lời giải thích bằng tiếng Việt, kể cả với chữ có dấu.
- [ ] Mỗi lần sửa tạo phiên bản mới; phiên bản cũ còn xem được. Cảnh báo ghi phiên bản đã khớp.
- [ ] Hai người cùng sửa: người sau nhận thông báo xung đột, không ghi đè.
- [ ] Đặt được cửa sổ gộp từ 1 giờ tới 7 ngày và thời gian chờ từ 0 tới 24 giờ; ngoài khoảng thì bị từ chối.
- [ ] Luật đi kèm server không sửa được, nhưng nhân bản được để sửa.
- [ ] Read-only bị từ chối. Mọi thay đổi và lần bị từ chối có trong kiểm toán.
