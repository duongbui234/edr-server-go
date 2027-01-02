# 07: Xoá gói không dùng nữa

**What to build:** Administrator xoá một gói Agent để lấy lại chỗ. Agent Management giữ danh mục phiên bản có trong kho và là bên quyết có được xoá không. Ca bị chặn vì đang là đích của một nhóm kiểm đủ ở ticket 09. Xem [spec Phase 6](../spec.md), nhu cầu 7, điểm (a).

**Blocked by:** [05 · Đứt giữa chừng không để lại gói dở](05-dut-giua-chung-khong-de-lai-goi-do.md), [37 · Agent tải gói từ kho](37-agent-tai-goi-tu-kho.md)

**Status:** resolved

- [x] Gói mới nhập có trong danh mục của Agent Management trong vòng một phút, kể cả khi trước đó Agent Management đang dừng.
- [x] Xoá xong thì Agent tải nhận 404 và chỗ trên đĩa được trả lại.
- [x] Agent Management dừng lúc bấm Xoá, hoặc câu trả lời bị mất: gói ở trạng thái "Đang xoá" rồi tự xong, hai bên không lệch nhau.
- [x] Xoá đua với giao dịch chọn phiên bản đó: đúng một bên thắng, không kẹt.
- [x] Khôi phục database của từng bên: danh mục và kho khớp lại sau một phút, và không gói nào bị xoá mà không ai yêu cầu.
- [x] Một gói không xoá được không làm gói mới nhập phải chờ.
- [x] `lab-smoke` xoá gói nó vừa nhập ở cuối bài, để chạy nhiều lần trên cùng một lab không đầy kho.

**Kết quả (30/12/2026):** đã xong, đã chạy trên lab. Update Service báo toàn bộ danh sách gói Agent và bộ nhận diện cho Agent Management mỗi phút và ngay sau mỗi thay đổi; Agent Management quyết gói nào được xoá. Mã ở `internal/updateservice/catalog_sync.go`, `removal.go` và `internal/agentmanagement/package_catalog.go`; thiết kế ở [06.20 mục 7.2 và 8](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md). Tuyến mới `DELETE /api/v1/packages/{package_id}`; trang Gói cập nhật có nút Xoá và cột "Đang dùng".

Trừ các bài ghi rõ, bài thử nằm ở `test/integration/updateservice/`, qua cổng gRPC thật và PostgreSQL thật, với danh mục thật của Agent Management. "404" là câu trả lời của một Agent Gateway thật đọc cùng thư mục kho.

- Có trong danh mục trong một phút: `TestCatalogFollowsTheStore`; `TestCatalogCatchesUpWhenAgentManagementReturns` nhập và bấm Xoá khi Agent Management đang dừng, rồi chờ đúng nhịp thật của vòng báo.
- 404 và trả lại chỗ: `TestRemovedPackageFreesTheDisk` kiểm kho không còn tệp nào của gói, kể cả ở `.trash`. `TestLockedPackageCanBeRemoved` cho gói bị khoá.
- Tự xong, không lệch: `TestLostAnswerDoesNotLeaveTheTwoSidesApart` cho câu trả lời mất sau khi Agent Management đã commit; bốn tình huống xoá thêm vào `TestKilledServiceFinishesTheJobAfterRestart` và `TestLostCommitAnswerDoesNotRepeatTheJob` giết Update Service, hoặc cắt kết nối, ở từng bước; `TestPackageRemovalOverHTTP` cho 202 qua API Gateway.
- Xoá đua với chọn phiên bản: `TestRetireRacesWithSettingTheTarget` chạy 200 lượt, `TestRetireSeesATargetCommittedWhileItWaits` dựng đúng thứ tự khó cho cả hai chiều. Cả hai ở `test/integration/package_catalog_test.go`, với một bảng đích của riêng bài thử vì bảng thật thuộc ticket 09.
- Khôi phục: `TestRestoredDatabaseMatchesTheStore`, `TestRestoredCatalogIsCorrectedByTheNextReport`, `TestRestoredVolumeMatchesTheDatabase`.
- Gói kẹt không chặn gói mới: `TestStuckPackageDoesNotDelayOthers`. Mọi lời xin xoá của một lượt chạy cùng lúc và chung một hạn 5 giây.

**Chạy trên lab (30/12/2026), project `edr-p6`:**

- `lab-smoke` hai lần liền trên cùng một lab: 574 rồi 286 kiểm đạt, không kiểm nào hỏng (lần hai bỏ luồng Administrator). Cuối mỗi lần, smoke dừng container Agent Management, bấm Xoá, thấy 202 và "Đang xoá", chạy lại Agent Management, chờ gói tự biến mất, rồi kiểm đĩa, danh mục và 404 cho Agent. Sau hai lần, kho chỉ còn các thư mục gốc rỗng.
- `make lab-console`: 28 trên 28 ca đạt, gồm ca nhập rồi xoá gói qua trình duyệt và xem lại bằng Read-only (06.20 mục 15, ca 29).
- `lab-restore.sh` với database của Update Service: gói nhập sau lúc sao lưu được nhận lại với người nhập "Hệ thống", vẫn còn trong danh mục và Agent tải được. Kiểm bằng một script tạm, không nằm trong `lab-smoke`.

Gói luật chưa xoá được từ trang: server trả `PACKAGE_REMOVE_UNSUPPORTED`, làm ở ticket 23. Ticket 23 (30/12/2026) đã làm: gói luật còn chờ Detection engine xoá được ở trang này; gói bên đó đang giữ vẫn bị từ chối, gỡ ở trang Luật (ticket 24).
