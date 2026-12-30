# 24: Trang Luật theo gói, nhân bản và gỡ gói

**What to build:** Trang Luật cho biết luật thuộc gói nào, phiên bản nào và lọc theo gói. SOC Analyst nhân bản một luật trong gói để sửa. Administrator gỡ cả gói bằng một thao tác. Xem [spec Phase 6](../spec.md), nhu cầu 54–56.

**Blocked by:** [07 · Xoá gói không dùng nữa](07-xoa-goi.md), [22 · Xem trước rồi áp dụng gói luật](22-xem-truoc-va-ap-dung-goi-luat.md)

**Status:** claimed

Thiết kế: [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 23, 24.2, 24.3, 25. Ca kiểm thử của ticket này: các dòng ghi 24 ở mục 28.

- [x] Không sửa thẳng được luật trong gói; nhân bản ra luật của SOC, và lần nhập sau không đụng tới bản đó.
- [x] SOC Analyst đổi được chế độ của luật trong gói; Read-only thì không.
- [ ] Gỡ gói thì mọi luật của nó Tạm dừng, và tệp gói tự rời kho của Update Service.
- [x] Gỡ được cả gói đang chờ xem trước và gói bị từ chối.
- [x] Gỡ một gói rồi nhập lại ngay thì gói vẫn còn và được xem trước lại.
- [x] Trang Luật phân trang, tìm theo tên. Mở được với 10.000 luật, mỗi trang dưới 2 giây.
- [x] Luật Nháp không còn trong gói mặc định không liệt kê; trang ghi số lượng và có nút hiện ra.

**Kết quả (30/12/2026):** Administrator gỡ được gói luật bằng một thao tác ở thẻ Gói luật; trang Luật đọc từng trang 100 luật, lọc theo gói, tìm theo tên, ghi luật thuộc gói nào, phiên bản nào và vì sao gói tạm dừng nó. Phần của Detection engine ở `internal/detectionengine/ledger/packageremove.go`, `ledger/rulepage.go` và `server_rulelist.go`; API Gateway ở `rule_list.go` và `rule_packages.go`; trang ở `web/console/src/pages/rules.tsx`, `rules/` và `rules/packages/remove.tsx`. Tuyến mới `POST /rule-packages/{package_id}/remove`; `GET /rules` nhận `package`, `name`, `dropped_drafts`, `page_token`. Không có migration mới.

**Còn một tiêu chí chưa xong:** "tệp gói tự rời kho của Update Service". Detection engine đã trả `REMOVED` cho gói đã gỡ (`TestRemovingAnAppliedPackagePausesItsRules`), nhưng việc Update Service xoá tệp khi nhận câu đó (`internal/updateservice/rule_sync.go`) là của ticket 23. Sau khi gộp ticket 23 phải chạy một lượt gỡ tới khi tệp rời kho.

Bài thử nằm ở `test/integration/detectionengine/` và `test/integration/updateservice/` (PostgreSQL thật, gRPC và HTTPS qua mTLS thật) và `web/console/tests/` (trình duyệt, API giả).

- Không sửa thẳng, nhân bản không bị đụng tới: `TestPackageRulesKeepSOCControlOfMode`; trang: "luật của gói ghi gói, phiên bản và vì sao bị tạm dừng; SOC đổi chế độ và nhân bản, không sửa thẳng".
- Đổi chế độ theo vai trò: `TestPackageRulesKeepSOCControlOfMode`; trang: "Read-only xem được luật của gói nhưng không đổi chế độ".
- Gỡ thì mọi luật Tạm dừng: `TestRemovingAnAppliedPackagePausesItsRules`, `TestAdministratorAppliesARulePackageInTheBrowser` (qua HTTPS và Identity & Access).
- Gỡ gói chờ, bị từ chối; tình trạng đã đổi: `TestRemovingNeedsTheStateTheUserSaw`.
- Gỡ rồi nhập lại ngay: `TestReimportingARemovedPackagePreviewsItAgain`; sau mười ngày: `TestRestedIntervalIsNotReportedAsExpired`; Update Service lùi database: `TestRemovedPackageSurvivesUpdateServiceRollback`.
- Quyền, kiểm toán, kho dừng: `TestOnlyFullScopeAdministratorsRemove`, `TestRemoveWithoutStoreDatabaseOrAudit`.
- Phân trang, tìm, lọc: `TestRulesPageOrdersFiltersAndCounts`, `TestRulesFilters`; 10.000 luật và 3.500 khoảng trống: `TestRulesPageStaysFastWithTenThousandRules`, trang chậm nhất khoảng 0,12 giây.
- Luật Nháp bị ẩn: `TestRulesPageOrdersFiltersAndCounts`; trang: "luật Nháp không còn trong gói được đếm, bấm Hiện mới liệt kê và ẩn lại được".

**Chưa chạy trên lab**, vì lab trên máy này đang được dùng cho việc khác: `lab-smoke`, `lab-console`, `lab-upgrade` sau khi có ticket này. Việc để lại cho ticket 35: ca G18 và G19; thử nâng và lùi theo thứ tự Detection engine rồi mới tới API Gateway và Web Console (lùi thì ngược lại, 06.16 mục 27), vì trang Luật mới đọc số luật lỗi từ các trường mà Detection engine bản cũ không gửi.
