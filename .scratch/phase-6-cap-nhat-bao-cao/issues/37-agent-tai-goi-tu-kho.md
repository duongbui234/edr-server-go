# 37: Agent tải gói từ kho

**What to build:** Agent giả lập tải gói vừa nhập qua cổng Agent và kiểm được, kể cả khi Update Service đang dừng. Agent Gateway đọc thẳng volume kho gói và có thêm tuyến `/pkg/content/`. Theo [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md) mục 3, 4.3, 9.6 và 14. Xem [spec Phase 6](../spec.md), mục Gói và chữ ký số.

**Blocked by:** [04 · Nhập gói bằng tệp](04-nhap-goi-bang-tep.md)

**Status:** ready-for-agent

- [ ] Gói chỉ tải được từ phía Agent sau khi đã kiểm xong toàn bộ.
- [ ] Update Service dừng thì Agent vẫn tải được gói đã có.
- [x] Gọi thẳng `.staging`, `.locked`, `.trash` và `rules/` trên cổng Agent đều nhận 404.
- [x] Agent Gateway bị giết giữa lúc Agent đang tải thì Agent tải tiếp phần còn lại và mã băm đúng.
- [x] Agent giả lập từ chối gói sai chữ ký số hoặc sai mã băm.
- [ ] `lab-smoke` chuyển sang gói tự ký, bỏ gói giả `0.0.0-lab`, và chạy được hai lần liền trên cùng một lab. Bước xoá gói ở cuối bài thêm ở ticket 07.

**Kết quả (30/12/2026):** xong phần không cần nhập gói qua sản phẩm. Agent Gateway đọc volume `package-store` và có tuyến `/pkg/content/`. `agent-sim fetch-package` kiểm chữ ký số, loại, phiên bản và mã băm từng tệp, tải tiếp khi đứt; phần tải là hàm `agentsim.FetchPackage` để ticket 10 dùng lại. Ba tiêu chí đã đánh dấu được kiểm bằng `internal/agentgateway/packages_test.go`, `internal/agentsim/package_test.go` và `test/integration/package_test.go`, với kho do test tự đặt; Gateway bị giết ở đó là một Gateway trong tiến trình test, chưa phải container.

Còn lại, làm khi ticket 04 đã gộp:

- Hai tiêu chí đầu, vì cần một lần nhập gói thật.
- `scripts/lab-smoke.sh` còn tải gói giả `0.0.0-lab` nên hai phép kiểm của `fetch-package` đang đỏ: phép so mã băm, và phép chờ câu "đã bị thu hồi" ở cuối bài, vì lệnh giờ bắt buộc có `EDR_AGENT_SIM_PACKAGE_VERSION`. Sửa xong thì xoá `deploy/compose/packages/`.
- Ca 26 và 28 của 06.20 mục 15 trên lab thật, và kiểm quyền của volume `package-store` khi Gateway gắn nó trước Update Service.
