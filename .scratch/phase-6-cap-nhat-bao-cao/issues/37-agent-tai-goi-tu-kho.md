# 37: Agent tải gói từ kho

**What to build:** Agent giả lập tải gói vừa nhập qua cổng Agent và kiểm được, kể cả khi Update Service đang dừng. Agent Gateway đọc thẳng volume kho gói và có thêm tuyến `/pkg/content/`. Theo [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md) mục 3, 4.3, 9.6 và 14. Xem [spec Phase 6](../spec.md), mục Gói và chữ ký số.

**Blocked by:** [04 · Nhập gói bằng tệp](04-nhap-goi-bang-tep.md)

**Status:** ready-for-agent

- [ ] Gói chỉ tải được từ phía Agent sau khi đã kiểm xong toàn bộ.
- [ ] Update Service dừng thì Agent vẫn tải được gói đã có.
- [ ] Gọi thẳng `.staging`, `.locked`, `.trash` và `rules/` trên cổng Agent đều nhận 404.
- [ ] Agent Gateway bị giết giữa lúc Agent đang tải thì Agent tải tiếp phần còn lại và mã băm đúng.
- [ ] Agent giả lập từ chối gói sai chữ ký số hoặc sai mã băm.
- [ ] `lab-smoke` chuyển sang gói tự ký, bỏ gói giả `0.0.0-lab`, và chạy được hai lần liền trên cùng một lab. Bước xoá gói ở cuối bài thêm ở ticket 07.
