# 06: Gỡ khoá bị lộ

**What to build:** Người vận hành xoá tệp khoá công khai và khởi động lại Update Service. Từ lúc đó gói chỉ ký bằng khoá ấy không nhập được, và gói đã ở trong kho cũng không tải được nữa. Xem [spec Phase 6](../spec.md), nhu cầu 9, 10, ca bắt buộc "khoá đã gỡ".

**Blocked by:** [05 · Đứt giữa chừng không để lại gói dở](05-dut-giua-chung-khong-de-lai-goi-do.md), [37 · Agent tải gói từ kho](37-agent-tai-goi-tu-kho.md)

**Status:** resolved

- [x] Gói trong kho chỉ có chữ ký số của khoá đã gỡ thì hiện "Khoá đã gỡ", Agent tải nhận 404, có kiểm toán.
- [x] Gói có thêm chữ ký số của khoá khác còn tin thì không bị ảnh hưởng.
- [x] Đặt lại khoá, hoặc ký thêm bằng khoá mới rồi nhập lại, thì gói trở lại với đúng phiên bản cũ.
- [x] Gỡ khoá trong lúc một gói ký bằng khoá đó đang được nhập dở, đang thiếu tệp hoặc đang chờ xoá: gói đó cũng không tới được Agent.
- [x] Gắn nhầm nên mất cả ba loại khoá thì mọi gói tạm bị khoá và trang nói rõ; gắn lại đúng thư mục là mọi gói trở về.
- [x] Đổi khoá êm: ký thêm gói đang dùng bằng khoá mới, nhập lại, rồi mới gỡ khoá cũ. Không lúc nào Agent mất gói, và nhóm đang nhắm bản đó không phải đặt lại đích.
- [x] Gói luật đang chờ xem trước mà khoá bị gỡ thì được báo cho Detection engine là không còn tin; việc chặn áp dụng làm ở ticket 22.

**Kết quả (30/12/2026):** Gỡ tệp khoá rồi khởi động lại Update Service thì trước khi cổng gRPC mở, mọi gói chỉ ký bằng khoá đó đã rời chỗ Agent tải. Mã ở `internal/updateservice/sweep.go`, `adopt.go`, `finish.go`, `import.go`; thiết kế ở [06.20 mục 7.1, 7.3, 7.4](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md). Không tuyến, bảng hay thông điệp nào đổi. Các bài thử ở `test/integration/updateservice/revoked_key_test.go`, qua cổng gRPC thật, PostgreSQL thật, và một Agent Gateway thật đọc cùng thư mục kho: "404" là câu trả lời của một yêu cầu thật.

- Gói bị khoá, gói còn khoá khác: `TestRevokedKeyLocksEveryPackage` có tám gói ở các tình trạng khác nhau; `TestStoredFilesDecideTheLock` khi tệp trong kho bị sửa, hỏng hay mất; `TestLeakedKeyDoesNotBlockLaterRules` cho gói luật.
- Trở lại: `TestRevokedKeyLocksEveryPackage` đặt lại khoá, `TestLockedPackageReturnsWhenSignedAgain` nhập lại bản ký thêm, `TestOperatorCopiesTheResignedPackage` chép tay.
- Đang nhập dở, thiếu tệp, chờ xoá: `TestKeyRevokedDuringAnImport` giết dịch vụ ở từng bước của lượt nhập rồi gỡ khoá; `TestOldKeyRevokedWhileTheNewSignatureArrives`; hai tình huống "gỡ khoá", "đặt lại khoá" thêm vào `TestKilledServiceFinishesTheJobAfterRestart` và `TestLostCommitAnswerDoesNotRepeatTheJob`. Chưa có thao tác xoá gói (ticket 07), nên dòng "đang chờ xoá" do bài thử đặt sẵn.
- Mất cả ba loại khoá: `TestWrongKeyDirectoryLocksEverythingUntilFixed`, `TestDatabaseRestoredWhileKeysAreMissing`. Câu cảnh báo trên trang có từ ticket 03, bài thử ở `web/console/tests/packages.spec.ts`.
- Đổi khoá êm: `TestKeyChangeNeverInterruptsDownloads`, bốn Agent hỏi liên tục trong lúc nhập lại 10 lần và khởi động lại. Bài này lộ ra một chỗ hở có từ ticket 04: nhập lại gói không quá 4 MiB thì Agent nhận 404 trong vài mili giây. Đã sửa ở 06.20 mục 6.3. Chưa đặt được đích cho nhóm (ticket 07, 09), nên phần "không phải đặt lại đích" mới thử tới chỗ gói giữ nguyên `package_id`, phiên bản và mã nội dung.
- Trang: chi tiết của gói bị khoá nói rõ khi tệp trong kho thiếu chữ ký số của một khoá đang tin.

Tiêu chí cuối xong cùng ticket 22: vòng báo gói luật gửi `Importer.TrustedRuleKeys` ở mọi lượt. `TestRemovedRuleKeyBlocksWaitingPackages` ở `test/integration/updateservice/rule_sync_test.go` xoá tệp khoá, khởi động lại Update Service, rồi thấy Detection engine từ chối áp dụng.

**Chạy trên lab (30/12/2026), nhánh `phase6/t07-xoa-goi`, project `edr-p6`:** gỡ tệp khoá khỏi `package-keys/public/agent/` rồi khởi động lại container Update Service. Lần đầu trang trả lời, gói đã ghi "Khoá đã gỡ" và Agent nhận 404; gói rời danh mục của Agent Management; nhập gói ký bằng khoá đó bị từ chối với `PACKAGE_SIGNATURE`. Đặt lại khoá thì gói dùng được, trở lại danh mục và Agent tải được. Kiểm toán có đúng một `package.lock` và một `package.unlock`. Kiểm bằng một script tạm, không nằm trong `lab-smoke`.

Thử lại tay thì phải cho `agent-sim` một bản khoá công khai riêng qua `EDR_AGENT_SIM_PACKAGE_KEYS_DIR`. Trong Compose nó gắn chung thư mục khoá với server, nên gỡ khoá là nó tự từ chối trước khi hỏi Gateway, và không thấy được 404.
