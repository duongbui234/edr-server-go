# 37: Agent tải gói từ kho

**What to build:** Agent giả lập tải gói vừa nhập qua cổng Agent và kiểm được, kể cả khi Update Service đang dừng. Agent Gateway đọc thẳng volume kho gói và có thêm tuyến `/pkg/content/`. Theo [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md) mục 3, 4.3, 9.6 và 14. Xem [spec Phase 6](../spec.md), mục Gói và chữ ký số.

**Blocked by:** [04 · Nhập gói bằng tệp](04-nhap-goi-bang-tep.md)

**Status:** ready-for-agent

- [x] Gói chỉ tải được từ phía Agent sau khi đã kiểm xong toàn bộ.
- [ ] Update Service dừng thì Agent vẫn tải được gói đã có.
- [x] Gọi thẳng `.staging`, `.locked`, `.trash` và `rules/` trên cổng Agent đều nhận 404.
- [x] Agent Gateway bị giết giữa lúc Agent đang tải thì Agent tải tiếp phần còn lại và mã băm đúng.
- [x] Agent giả lập từ chối gói sai chữ ký số hoặc sai mã băm.
- [ ] `lab-smoke` chuyển sang gói tự ký, bỏ gói giả `0.0.0-lab`, và chạy được hai lần liền trên cùng một lab. Bước xoá gói ở cuối bài thêm ở ticket 07.

**Kết quả (30/12/2026):** code và tài liệu đã xong, còn chờ chạy `lab-smoke`. Agent Gateway đọc volume `package-store` và có tuyến `/pkg/content/`. `agent-sim fetch-package` kiểm chữ ký số, loại, phiên bản và mã băm từng tệp, tải tiếp khi đứt; phần tải là hàm `agentsim.FetchPackage` để ticket 10 dùng lại. Update Service và Gateway lấy đường dẫn của gói từ cùng một hàm, `packagecontract.StoreDir`.

Tiêu chí đầu kiểm bằng `test/integration/updateservice/agent_download_test.go`: Update Service thật ghi kho, Gateway thật đọc cùng thư mục. Ba tiêu chí đã đánh dấu còn lại kiểm bằng `internal/agentgateway/packages_test.go`, `internal/agentsim/package_test.go` và `test/integration/package_test.go`, với kho do test tự đặt; Gateway bị giết ở đó là một Gateway trong tiến trình test, chưa phải container.

`scripts/lab-smoke.sh` đã viết lại phần gói: đóng và ký một gói 100 MB, nhập qua API, tải, dừng Update Service rồi tải lại, giết container Gateway giữa lúc tải, dựng lại lab rồi tải lần nữa. Gói giả và `deploy/compose/packages/` đã xoá. Script mới qua `bash -n` và shellcheck, **chưa chạy trên lab**, vì máy chỉ chạy được một lab và lab của ticket 04 đang giữ chỗ.

Còn lại, đều cần lab:

- Chạy `lab-smoke` hai lần liền trên cùng một lab. Lần này kiểm luôn tiêu chí thứ hai và ca 26, 28 của 06.20 mục 15.
- Kiểm quyền của volume `package-store` khi Gateway gắn nó trước Update Service. Trong image của Gateway, `/srv/edr/packages` đã thuộc user 65532.
