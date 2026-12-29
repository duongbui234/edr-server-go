# 03: Trang Gói cập nhật

**What to build:** Người dùng ở cả ba vai trò mở trang Gói cập nhật từ menu và thấy kho trống, phiên bản EDR Server, chỗ trống và loại gói nào chưa có khoá. Dữ liệu đi từ database của Update Service qua API Gateway, nên ticket mở cả đường của container mới. Xem [spec Phase 6](../spec.md), nhu cầu 9, 11, 13, mục Ranh giới, Quyền.

**Blocked by:** [01 · LLD Update Service và dạng gói](01-lld-update-service.md)

**Status:** ready-for-agent

- [ ] Update Service chạy trong lab với database, role, danh tính mTLS và tài khoản bus riêng. Role của nó không đọc được database của service khác, tài khoản bus chỉ ghi được topic `audit`.
- [ ] Chỉ API Gateway gọi được nó.
- [ ] Lab tự sinh khoá riêng, không commit. Khoá bí mật không gắn vào container nào của server.
- [ ] Khoá công khai đọc từ tệp trên máy chủ. Khoá hỏng, hoặc một khoá nằm ở hai loại, thì service vẫn chạy nhưng không tin khoá đó; log và trang nêu tên tệp. Không có thư mục khoá thì service không khởi động. Không tuyến nào thêm được khoá.
- [ ] Dựng trên lab cuối Phase 5 đang có dữ liệu thì không phải xoá volume nào.
- [ ] Update Service dừng: trang này báo tạm thời không dùng được, các trang khác vẫn chạy.
- [ ] Có kiểm sức khoẻ, số đo ở Prometheus và luật ranh giới của linter cho container mới.
- [ ] Thanh điều hướng thêm một mục mà vẫn một dòng từ màn 1280px. Trang dùng được bằng bàn phím.
