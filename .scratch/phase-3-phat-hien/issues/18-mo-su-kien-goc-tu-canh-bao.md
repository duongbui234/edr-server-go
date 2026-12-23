# 18: Mở sự kiện gốc từ cảnh báo

**What to build:** SOC Analyst tự kiểm chứng cảnh báo bằng sự kiện đã sinh ra nó. Xem [spec Phase 3](../spec.md), nhu cầu 57–59, và [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 6.4, việc mở 8.

**Blocked by:** [04 · Trang Cảnh báo: danh sách và chi tiết](04-trang-canh-bao-danh-sach-va-chi-tiet.md), [08 · Trang Luật: xem hệ thống đang canh những gì](08-trang-luat-chi-xem.md)

**Status:** ready-for-agent

- [ ] Chi tiết cảnh báo hiện sự kiện mẫu; mở được từng sự kiện.
- [ ] Mỗi sự kiện hiện một trong ba tình trạng: đọc được, đã quá hạn lưu, chưa đọc được. Lab đặt hạn lưu ngắn để kiểm "đã quá hạn lưu".
- [ ] "Xem tất cả" đi qua hết các sự kiện của cảnh báo, chỉ trong phạm vi nhóm của người xem.
- [ ] Phần đang bị chặn sau khôi phục không lộ nội dung.
- [ ] Đọc 50 sự kiện dùng ID kèm giờ phát sinh, không quét cả kho.
- [ ] "Mở trong Sự kiện" điền sẵn bản cài và khoảng giờ. Chi tiết sự kiện hiện các luật đã khớp.
