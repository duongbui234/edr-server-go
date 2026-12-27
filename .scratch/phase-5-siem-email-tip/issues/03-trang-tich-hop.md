# 03: Trang Tích hợp

**What to build:** Người dùng ở cả ba vai trò mở trang Tích hợp từ menu và thấy SIEM "chưa khai". Dữ liệu này đi từ database của Integration Service qua API Gateway, nên ticket mở cả đường của container mới. Xem [spec Phase 5](../spec.md), nhu cầu 21, mục Ranh giới và Quyền.

**Blocked by:** [01 · LLD Integration Service và gửi SIEM](01-lld-integration-service-va-siem.md)

**Status:** ready-for-agent

- [ ] Integration Service chạy trong lab với database, role, danh tính mTLS và tài khoản bus riêng. Role của nó không đọc được database của service khác.
- [ ] Chỉ API Gateway gọi được nó. Service khác gọi thì bị từ chối.
- [ ] Dựng trên lab cuối Phase 4 đang có dữ liệu thì database, role và tài khoản bus được tạo, không phải xoá volume.
- [ ] Chưa đăng nhập thì API trả 401. Cả ba vai trò xem được tình trạng.
- [ ] Integration Service dừng: trang Tích hợp báo không lấy được tình trạng, các trang khác vẫn chạy.
- [ ] Có kiểm sức khoẻ, số đo ở Prometheus và luật ranh giới của linter cho container mới.
- [ ] Thanh điều hướng có thêm một mục mà vẫn một dòng từ màn 1280px. Trang dùng được bằng bàn phím.
