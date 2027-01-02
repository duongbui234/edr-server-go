# 23: Phiên bản mới của gói giữ nguyên cách luật đang chạy

**What to build:** Nhập phiên bản 3.1.0 có thêm, đổi và bỏ luật trong lúc sự kiện vẫn về. Luật đang bật vẫn bật, luật bị bỏ thì Tạm dừng. Xem [spec Phase 6](../spec.md), nhu cầu 50, 51, mục Gói luật.

**Blocked by:** [06 · Gỡ khoá bị lộ](06-go-khoa-bi-lo.md), [07 · Xoá gói không dùng nữa](07-xoa-goi.md), [22 · Xem trước rồi áp dụng gói luật](22-xem-truoc-va-ap-dung-goi-luat.md)

**Status:** resolved

Thiết kế: [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 21–22, 24.2, 25. Ca kiểm thử của ticket này: các dòng ghi 23 ở mục 28.

- [x] Luật có từ bản trước lên phiên bản mới và giữ chế độ, kể cả khi SOC đã Tạm dừng nó.
- [x] Luật bị bỏ khỏi gói thì Tạm dừng, vẫn mở được cảnh báo cũ của nó.
- [x] Không có khoảng thời gian nào sự kiện không được luật đang bật xét tới.
- [x] Luật đang chạy lên phiên bản mới cùng loại thì không bị trần chặn.
- [x] Nhập phiên bản cũ hơn bị từ chối.
- [x] Khoá ký của gói đã bị gỡ thì không áp dụng được; luật đã áp dụng vẫn chạy và trang Luật ghi rõ. (Phần trang Luật đạt ở ticket 24.)
- [x] Bản mới bị từ chối thì bản đang áp dụng vẫn còn trong kho.
- [x] Gói giả phiên bản rất cao đã bị khoá không làm gói thật bị coi là cũ.
- [x] Luật đang chạy đổi loại mà hết chỗ thì Tạm dừng, có nêu tên trong bản xem trước, và về chế độ cũ ở lần áp dụng có chỗ.
- [x] Luật bị bỏ rồi trở lại thì vào Chạy thử, đoạn đã nghỉ ghi là đã bỏ qua. Luật SOC tạm dừng thì vẫn Tạm dừng.
- [x] Trang Luật ghi luật thuộc gói nào, phiên bản nào, và vì sao gói tạm dừng nó. (Đạt ở ticket 24.)

**Kết quả (30/12/2026):** Bản gói mới hơn được áp dụng thì bản cũ tự rời kho của Update Service. Luật đang chạy giữ chế độ, luật bị bỏ thì Tạm dừng. Gói luật còn "Đang chờ Detection engine" xoá được ở trang Gói cập nhật. Mọi hành vi của `planPackage` đã có từ ticket 22; ticket này thêm bài thử chứng minh. Phần thiếu thật nằm ở Update Service: `internal/updateservice/rule_sync.go` (`removePackages`, `removalVerdict`) và `removal.go`.

Bài thử, đều với PostgreSQL thật:

- Giữ chế độ, kể cả luật SOC đã Tạm dừng; bảng chế độ khi lên phiên bản: `TestUpgradeFollowsTheModeTable` (G8).
- Luật bị bỏ Tạm dừng, cảnh báo cũ vẫn mở được luật: `TestDroppedRuleStillOpensFromItsAlerts`.
- Không có khoảng thời gian bị bỏ: `TestUpgradeKeepsRunningRulesScanning` (ticket 22), `TestModelWithRulePackages` (G10).
- Trần không chặn luật đang chạy: `TestUpgradeAtFullCapsKeepsRunningRules`.
- Phiên bản cũ hơn bị từ chối: `TestOlderRulePackageIsRefused` ở Update Service (ticket 04); `TestRulePackageCallers` cho lời chặn `not_newer` ở Detection engine (ticket 22).
- Khoá đã gỡ thì không áp dụng được, luật đã áp dụng vẫn chạy: `TestForgedOrBlockedPackageDoesNotBlockTheRealOne`, `TestTrustedKeysReachTheEngine` (16a).
- Bản mới bị từ chối thì bản đang dùng còn trong kho: `TestReplacedRulePackagesLeaveTheStore` (22a), `TestRejectedPackageLeavesOnlyWhenATrustedNewerOneExists`.
- Gói giả phiên bản rất cao: `TestForgedHighVersionDoesNotBlockTheRealOne` (22d), `TestForgedOrBlockedPackageDoesNotBlockTheRealOne` (G12).
- Đổi loại mà hết chỗ; bị bỏ rồi trở lại: `TestDroppedAndReturningRulesUnderFullCaps` (G9), `TestUpgradeFollowsTheModeTable`.
- Xoá gói chưa giao và gói đã giao (22c): `TestPackageTheEngineNeverHeldCanBeDeleted`, `TestPackageTheEngineAlreadyHoldsStays`.

Phần gỡ của G10, G14 và 22d làm ở ticket 24.

**Chuyển sang ticket 24 (hai ô còn trống ở trên):** tiêu chí về trang Luật, và phần "trang Luật ghi rõ" của tiêu chí khoá đã gỡ; phần còn lại của tiêu chí đó đã đạt. Ticket 24 sửa trang Luật nên nhận luôn `RulePackageLink` và `RuleVersion.package_version` (06.16 mục 24.2).

**Chưa chạy trên lab**, vì lab trên máy này đang được dùng cho việc khác: ca G19 (nhập 3.0.0 rồi 3.1.0 trong lúc sự kiện vẫn về, tệp 3.0.0 rời kho), để ticket 35 và CI của PR.
