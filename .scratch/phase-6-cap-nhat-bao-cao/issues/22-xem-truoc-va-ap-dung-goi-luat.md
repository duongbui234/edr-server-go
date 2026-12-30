# 22: Xem trước rồi áp dụng gói luật

**What to build:** Administrator nhập gói `windows-co-ban`, xem luật nào sẽ thêm và luật nào vào Nháp vì hết chỗ, rồi mới bấm Áp dụng. Luật mới vào Chạy thử. Xem [spec Phase 6](../spec.md), nhu cầu 48, 49, 52, 53, ngưỡng Q35.

**Blocked by:** [04 · Nhập gói bằng tệp](04-nhap-goi-bang-tep.md), [21 · LLD gói luật](21-lld-goi-luat.md)

**Status:** resolved

Thiết kế: [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 18–22, 24–27. Ca kiểm thử của ticket này: các dòng ghi 22 ở mục 28.

- [x] Gói có một luật sai thì cả gói bị từ chối, liệt kê từng luật sai kèm lý do.
- [x] Gói 200 luật khi còn 50 chỗ: 50 luật Chạy thử, 150 luật Nháp, đúng như bản xem trước, xong trong 1 phút.
- [x] Có người đổi luật sau khi xem trước thì phải xem lại mới áp dụng được.
- [x] Áp dụng là tất cả hoặc không gì cả, kể cả khi Detection engine bị giết giữa chừng.
- [x] Detection engine dừng lúc nhập thì gói chờ, chạy lại là hiện để xem trước. Khôi phục database của nó thì gói được giao lại.
- [x] Chỉ Administrator áp dụng được; có kiểm toán.
- [x] Hàm tính bản xem trước viết đủ mười ba dòng của bảng ở mục 21.2, để ticket 23 chỉ kiểm thêm.
- [x] Khoá ký cuối cùng bị gỡ thì gói đang chờ không áp dụng được nữa.
- [x] Trong lúc áp dụng gói lớn, luật khác không ngừng quét quá 2 giây.
- [x] Tệp có giá trị `null`, trường viết hai lần hay hơn 2.000 luật bị từ chối kèm đúng mã lỗi.

**Kết quả (30/12/2026):** Administrator nhập gói luật, xem trước luật nào thêm, đổi, bỏ và luật nào vào Nháp vì hết chỗ, rồi áp dụng trọn gói bằng một giao dịch. Phần của Detection engine ở `internal/detectionengine/rulesfile.go`, `server_rulepackage.go` và `ledger/packageplan.go`, `ledger/packageapply.go`; vòng giao gói ở `internal/updateservice/rule_sync.go`; trang ở `web/console/src/rules/packages/`. Ba tuyến mới sau `/api/v1`: `GET /rule-packages`, `GET /rule-packages/{package_id}/preview`, `POST /rule-packages/{package_id}/apply`. Migration `00008` của Detection engine đúng như 06.16 mục 19.

Bài thử nằm ở `test/integration/detectionengine/` và `test/integration/updateservice/`, với PostgreSQL thật; các bài qua gRPC dùng mTLS thật.

- Một luật sai: `TestRejectedPackageListsEveryBadRule`, `TestReadRulesFileChecksEveryRule`; `TestPageShowsEachRulePackageState` cho trang Gói cập nhật.
- 200 luật, còn 50 chỗ: `TestPackageFillsRemainingSlots` so từng luật với bản xem trước. Áp dụng mất khoảng 0,1 giây.
- Luật đổi sau khi xem: `TestPreviewGoesStaleWhenRulesChange`; danh sách IoC đổi thì không phải xem lại.
- Tất cả hoặc không gì cả: `TestKilledApplyChangesNothing` cắt phiên PostgreSQL sau khi mọi luật đã ghi, trước commit.
- Detection engine dừng, khôi phục database: `TestRulePackageReachesDetectionEngine`, chờ đúng nhịp thật của vòng báo.
- Quyền và kiểm toán: `TestOnlyFullScopeAdministratorsApply`, `TestRulePackageCallers`, `TestApplyRefusalsAreNamedAndAudited`; `TestAdministratorAppliesARulePackageInTheBrowser` đi qua cổng HTTPS và Identity & Access thật.
- Mười ba dòng: `TestPlanPackageFollowsEveryRow`, `TestPlanPackageSharesSlots`.
- Khoá cuối cùng bị gỡ: `TestRemovingLastKeyBlocksPendingPackage`; `TestRemovedRuleKeyBlocksWaitingPackages` xoá tệp khoá thật rồi khởi động lại Update Service.
- Luật khác vẫn quét: `TestApplyDoesNotHoldUpOtherRules` với gói 2.000 luật. Lượt quét chờ lâu nhất 0,1 giây.
- Tệp `null`, trường viết hai lần, quá 2.000 luật: `TestReadRulesFileNamesEachMistake`, `TestReadRulesFileRejectsWholeFile`, `TestReadRulesFileStopsEarlyOnHugeArray`.

Số đo đầy đủ ở [06.16 mục 31](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md#31-gói-luật-kiểm-tra-bản-nháp). Việc để lại cho ticket 23, 24, 35 ở 06.16 mục 29 và 06.20 mục 17.

**Chưa chạy trên lab**, vì lab trên máy này đang được dùng cho việc khác: ca G19 (nhập, xem trước, áp dụng trong lúc sự kiện vẫn về; dừng Detection engine lúc nhập), và `lab-smoke`, `lab-console` sau khi có ticket này. `scripts/lab-smoke.sh` chưa có bước nào về gói luật.
