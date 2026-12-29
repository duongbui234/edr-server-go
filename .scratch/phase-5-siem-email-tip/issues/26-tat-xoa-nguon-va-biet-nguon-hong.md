# 26: Tắt, xoá nguồn và biết nguồn hỏng

**What to build:** Administrator ngừng dùng một nguồn theo một trong hai cách: tắt để IoC giữ tới hết hạn, hoặc xoá cùng danh sách của nó. Nguồn hỏng quá một ngày thì SOC Analyst được báo. Xem [spec Phase 5](../spec.md), nhu cầu 47, 48, mục Nguồn IoC và STIX, Cảnh báo hệ thống.

**Blocked by:** [22 · Bật nguồn, IoC tự về mỗi giờ](22-bat-nguon-ioc-tu-ve-moi-gio.md)

**Status:** resolved

- [x] Tắt nguồn: không kéo nữa, IoC vẫn được đối chiếu tới hết hạn.
- [x] Bật lại: kéo tiếp, không cần kéo thử lại nếu cấu hình không đổi.
- [x] Xoá nguồn: danh sách và IoC của nó hết hiệu lực. Trang xác nhận nói rõ bao nhiêu IoC sẽ mất. Cảnh báo cũ vẫn xem được.
- [x] Tắt hoặc xoá đúng lúc đang kéo: lần kéo đó không ghi thêm gì.
- [x] Không kéo được quá 24 giờ thì có một cảnh báo hệ thống mức Trung bình cho nguồn đó. Hai nguồn hỏng là hai cảnh báo.
- [x] Nguồn đang tắt thì không bị coi là hỏng.
- [x] Chỉ Administrator tắt và xoá được, có kiểm toán.

## Comments

29/12/2026. Làm theo 06.22 mục 39.6, 40 và 42 (dòng Xoá). Chỗ mã làm khác hoặc chốt thêm ở dòng **Thay đổi 29/12/2026** của 06.22, 06.19, 06.23 và 04.3 v1.38.

**Đã có từ ticket 21 và 22:** tắt, bật và nút của chúng; lượt kéo bỏ dở khi nguồn bị tắt; khoá để lệnh đợi lần giao đang chạy; bảng `ioc_source_deleted`, cột `alerted_failing`, và `DeleteSourceIocList` cùng dấu đã xoá ở Detection engine. **Ticket này thêm:** xoá nguồn (RPC, `DELETE /api/v1/integrations/ioc-sources/{id}?version=`, nút Xoá và hộp hỏi lại), hai nhịp xoá lại, cảnh báo `integration.ioc_source_failing`. **Lỗi đã sửa:** Detection engine từ chối lời gỡ không mang tên người, nên vòng xoá lại sẽ không bao giờ xong; `mark_ioc_restored` giữ mốc cũ làm mọi nguồn bị báo hỏng ngay sau khôi phục. Không thêm migration; `.proto` chỉ đổi chú thích.

**Đã chạy.**

- `make check-fast`: đạt.
- `go test -race -count=1 -p 1 -parallel 4` cho `test/integration/integrationservice`, `identityaccess`, `alertmanagement`, `detectionengine`: đạt.
- Console: `make console-check` lượt đầu trượt hai test axe của `ioc-sources.spec.ts` (test mở hộp xoá rồi bấm tiếp phía sau). Sửa test thì lộ nút đồng ý không đủ tương phản ở giao diện tối; sửa nút, rồi build, 401 test đơn vị và 367 test trình duyệt đạt.

**Cách kiểm từng ô** (test tích hợp dùng PostgreSQL thật và Detection engine thật; server TAXII là bản giả lập trong test):

- Ô 1: `TestIocDisabledSourceStopsPullingAndKeepsItsIocsUntilEnabledAgain` (đã tới giờ hẹn vẫn không gọi server TAXII; IoC còn, hạn không đổi kể cả sau lượt giao lại). Việc hết hạn thì thôi đối chiếu là của Detection engine, không kiểm lại ở đây.
- Ô 2: cùng test (bật lại không kéo thử) và `TestIocLoopPullsEverythingWhenTheSourceIsEnabledAgain`.
- Ô 3: `TestIocDeleteRemovesTheSourceAndItsList`, `TestIocDeleteKeepsTryingWhenTheEngineDoesNotAnswer`, `TestIocDeletePendingRemovalIsDoneWhenTheServiceStarts`; số IoC ở hộp hỏi lại ở `web/console/tests/ioc-sources.spec.ts` (Console với API giả); cảnh báo cũ còn ở `TestAlertsSurviveTheDeletionOfTheirSourceList` (bản tin cảnh báo và nhóm gộp của Detection engine còn nguyên; việc gỡ không gọi Alert Management).
- Ô 4: `TestIocTurningOffOrDeletingWhileTheSourceIsBeingReadWritesNothing`; lúc đang giao thì lệnh đợi lần giao đó xong rồi mới trả lời: `TestIocTurningOffOrDeletingWaitsForTheDeliveryInProgress`.
- Ô 5: các test `TestIocFailing…`: 23 và 25 giờ, chưa kéo được lần nào, không lượt nào chạy, kéo toàn bộ đứng 48 giờ, không còn IoC, đợt hỏng mới, hai nguồn. Đường outbox → Redpanda → trang Cảnh báo dùng chung với cảnh báo SIEM, chưa chạy riêng cho loại này.
- Ô 6: `TestIocDisabledSourceIsNeverReportedFailing`.
- Ô 7: `TestIocDeleteRefusals`, `TestIocDeleteRemovesTheSourceAndItsList` (kiểm toán ở cả hai service), `TestIOCSourceRoutes` (403 cho hai vai trò kia), `TestIOCSourceOnlyAdministratorAndAudited` (tắt).

**Phạm vi ảnh hưởng.** Identity & Access lên trước API Gateway (thêm một tuyến), Detection engine lên trước Integration Service (bản cũ từ chối lượt xoá lại), Alert Management lên trước Integration Service (bản cũ chỉ cho người có toàn bộ nhóm thấy cảnh báo mới). Nguồn đang hỏng sẵn quá hạn nhận một cảnh báo ở vòng theo dõi đầu tiên sau nâng cấp.

**Ticket sau cần biết.**

- Ticket 27: xoá nguồn và cảnh báo "đang hỏng" chưa chạy trên lab. `lab-restore.sh` đổi câu `mark_ioc_restored`.
- Việc mở 12 của 06.22 mục 17 còn nguyên: cảnh báo gộp theo (luật, thực thể, ngày), nên đợt hỏng thứ hai trong cùng ngày chỉ tăng số lần của cảnh báo cũ.
- Chữ trắng trên nền `--destructive` ở giao diện tối không đủ tương phản còn ở bốn chỗ khác: nút áp bản kéo, xoá tài khoản, thu hồi khẩn cấp, xoá quy tắc email. Ticket này không sửa.

**Chưa chạy:** `make check`, lab Compose, `make lab-upgrade`; chưa nghiệm thu bằng tay trên trang thật. Code review độc lập: xem mục dưới.

**Review độc lập (29/12/2026).** Không có lỗi mức cao hay trung bình. Đã sửa: (1) không test nào đỏ khi bỏ lượt gỡ lại lúc khởi động, vòng 60 giây hay `FOR SHARE` của vòng theo dõi; thêm ba test, mỗi test đã thử là đỏ khi bỏ phần nó giữ. (2) Vòng xoá lại có thể chen vào lời gọi của người bấm; nay chừa nguồn xoá chưa quá 15 giây. (3) Danh sách chờ gỡ chỉ thấy trong log; thêm số đo `edr_ioc_source_pending_removals`.

Không sửa: số IoC ở hộp hỏi lại là của lần giao gần nhất, có thể lệch khi nguồn tắt đã lâu hay lần giao cuối mất phản hồi. Theo đúng thiết kế, sau khi chính Integration Service dừng quá 24 giờ, mọi nguồn đang bật có thể bị báo hỏng trước lượt kéo mới đầu tiên.
