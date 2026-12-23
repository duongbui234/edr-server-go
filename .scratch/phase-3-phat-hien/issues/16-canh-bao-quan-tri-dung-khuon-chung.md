# 16: Cảnh báo quản trị dùng khuôn bản tin chung

**What to build:** Cảnh báo do Agent Management và Identity & Access gửi có tên Máy và nhóm như cảnh báo của luật. Xem [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 3.1, 3.2, 14 (bước 5). Làm theo thứ tự: bên đọc đã nhận cả hai khuôn, giờ đổi từng bên gửi.

**Blocked by:** [04 · Trang Cảnh báo: danh sách và chi tiết](04-trang-canh-bao-danh-sach-va-chi-tiet.md)

**Status:** ready-for-agent

- [ ] Cảnh báo Agent bị nhân bản, bị thay và mới đăng ký hiện tên Máy và nhóm; người của nhóm đó thấy được.
- [ ] Bản tin khuôn cũ còn trong topic hoặc outbox lúc nâng cấp vẫn được nhận và không đếm lặp.
- [ ] `make lab-upgrade` đạt từ dữ liệu của phase trước.
- [ ] Bên nhận vẫn đọc được khuôn cũ.
