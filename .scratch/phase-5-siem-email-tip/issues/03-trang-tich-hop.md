# 03: Trang Tích hợp

**What to build:** Người dùng ở cả ba vai trò mở trang Tích hợp từ menu và thấy SIEM "chưa khai". Dữ liệu này đi từ database của Integration Service qua API Gateway, nên ticket mở cả đường của container mới. Xem [spec Phase 5](../spec.md), nhu cầu 21, mục Ranh giới và Quyền.

**Blocked by:** [01 · LLD Integration Service và gửi SIEM](01-lld-integration-service-va-siem.md)

**Status:** resolved

- [x] Integration Service chạy trong lab với database, role, danh tính mTLS và tài khoản bus riêng. Role của nó không đọc được database của service khác.
- [x] Chỉ API Gateway gọi được nó. Service khác gọi thì bị từ chối.
- [x] Dựng trên lab cuối Phase 4 đang có dữ liệu thì database, role và tài khoản bus được tạo, không phải xoá volume.
- [x] Chưa đăng nhập thì API trả 401. Cả ba vai trò xem được tình trạng.
- [x] Integration Service dừng: trang Tích hợp báo không lấy được tình trạng, các trang khác vẫn chạy.
- [x] Có kiểm sức khoẻ, số đo ở Prometheus và luật ranh giới của linter cho container mới.
- [x] Thanh điều hướng có thêm một mục mà vẫn một dòng từ màn 1280px. Trang dùng được bằng bàn phím.

**Kết quả (28/12/2026):** Đã viết khung `edr-integration-service`, tuyến `GET /api/v1/integrations` và trang Tích hợp. Kiểm bằng `make check-fast`, test tích hợp `test/integration/...` và `make console-check`. Ba ô để trống vì chỉ kiểm được hết trên lab, chưa chạy ở máy viết mã (CI chạy `lab-smoke`, `lab-upgrade`): (1) Compose, `provision.sh` của PostgreSQL và Redpanda, Internal CA đã nối và `lab-smoke` đã thêm bước kiểm, nhưng chưa dựng lab; role không đọc được database khác đã kiểm trên PostgreSQL thật trong test tích hợp. (2) Dựng trên lab cuối Phase 4 có dữ liệu: các job cấp quyền chạy lại được và `lab-env.sh` tự thêm mật khẩu mới, nhưng chưa chạy thử từ đúng mốc đó; bài `lab-upgrade` từ cuối Phase 4 thuộc ticket sau (06.22 mục 14). (3) `/readyz` đã có test và luật linter đã thử là chặn import sai; job `integration-service` của Prometheus chưa chạy trên lab, và chưa có số đo riêng `edr_integration_*` (có từ ticket của luồng gửi).

**Kết quả CI (28/12/2026, PR #30 tại `380c737`):** 16 job đạt. `lab-smoke` kiểm trên lab thật nên ô (1) đã đánh dấu. Ô (2) vẫn để trống: `lab-upgrade` đi từ cuối Đợt 3 của Phase 4 lên code này đạt trên volume đang có dữ liệu, nhưng chưa đi từ đúng mốc cuối Phase 4. Ô (3) còn thiếu bước chứng minh Prometheus thu được số đo; `lab-smoke` đã thêm bước đó, đánh dấu khi CI chạy qua. Tại `2c1b493`, `lab-smoke` đạt cả bước đó nên ô (3) đã đánh dấu. Tại `19b6514`, `lab-upgrade-phase5-dot1.sh` nâng lab dựng từ `be4e992` (cuối Phase 4) có dữ liệu và đạt, nên ô (2) đã đánh dấu.
