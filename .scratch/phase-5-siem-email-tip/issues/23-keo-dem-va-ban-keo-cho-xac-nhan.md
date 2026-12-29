# 23: Kéo đêm và bản kéo chờ xác nhận

**What to build:** IoC bị nguồn gỡ thì hết hiệu lực trong ngày. Nhưng nếu nguồn bỗng trả về gần như rỗng, danh sách cũ được giữ và Administrator được hỏi trước khi áp dụng. Xem [spec Phase 5](../spec.md), nhu cầu 42, 45, mục Nguồn IoC và STIX.

**Blocked by:** [22 · Bật nguồn, IoC tự về mỗi giờ](22-bat-nguon-ioc-tu-ve-moi-gio.md)

**Status:** resolved

- [x] Mỗi đêm kéo lại toàn bộ trong khoảng số ngày hiệu lực của nguồn. IoC không còn thấy thì hết hiệu lực.
- [x] Nguồn trả về rỗng, hoặc làm mất quá nửa danh sách: thành bản kéo chờ xác nhận, danh sách cũ vẫn được đối chiếu.
- [x] Nguồn trả về đúng một nửa: áp dụng bình thường.
- [x] Có bản kéo chờ xác nhận thì có một cảnh báo hệ thống mức Trung bình.
- [x] Trang nguồn cho thấy bản kéo này sẽ bỏ bao nhiêu IoC. Administrator xác nhận hoặc bỏ nó, có kiểm toán. SOC Analyst và Read-only thấy là đang chờ, không bấm được.
- [x] Trong lúc chờ, các lần kéo mỗi giờ và lần kéo đêm sau xử lý theo LLD. Không áp dụng nhầm một bản đã cũ.
- [x] Kéo đêm bị ngắt giữa chừng không làm mất IoC nào.
- [x] Theo LLD (06.17 mục 21.3): chốt áp cho mọi lần giao, không riêng kéo đêm; danh sách đã bị giữ chỉ tự thả khi bản mới không gỡ gì.

## Comments

29/12/2026. Làm theo 06.22 mục 39.3, 39.5, 40 (phần bản chờ), 41, 42 và 06.17 mục 21.3. Chỗ mã làm khác hoặc chốt thêm ở dòng **Thay đổi 29/12/2026** của 06.22, 06.19, 06.23 và 04.3 v1.37.

**Đã có từ ticket 22:** kéo toàn bộ 01:00, chốt quá nửa ở Detection engine, các cột `held_*`. **Ticket này thêm:** cảnh báo `integration.ioc_pull_held`; bản chờ trên trang cho ba vai trò; Áp bản kéo và Bỏ (RPC `DecideIocPull`, `POST /api/v1/integrations/ioc-sources/{id}/pull`) kèm kiểm toán. Không đổi `.proto`, không có migration.

**Đã chạy.**

- `make check-fast` đạt. Lượt đầu trượt `TestCancelClosesTheSession` (gói `email`, ticket không đụng) khi máy đang tải nặng; chạy riêng 20 lần đạt, chạy lại cả lượt đạt.
- `go test -race -count=1 -p 1 -parallel 4` cho `test/integration/integrationservice`, `identityaccess`, `alertmanagement`: đạt. Hai lượt trước đó, lúc tải máy trên 50, mỗi lượt trượt một test thời gian của luồng SIEM (`TestASendSessionThatKeepsFailingIsReported`, `TestNewAlertsAreNotSlowerWhileAResendRuns`); ticket không đụng phần đó và lượt cuối đạt.
- `make console-check`: đạt (401 test đơn vị, 363 test trình duyệt).

**Cách kiểm từng ô** (test tích hợp dùng PostgreSQL thật và Detection engine thật; server TAXII là bản giả lập trong test):

- Ô 1: `TestIocLoopAppliesExactlyHalf` (`added_after` = số ngày hiệu lực cộng một giờ), `TestIocLoopFullPullDropsWhatTheSourceRemovedButKeepsTheGoodVersionOfBrokenObjects`, `TestNextFullAtIsTheNextNightPlusAFixedOffsetPerSource`. Không chờ tới 01:00 thật: lượt đêm được giả bằng cách đặt `next_full_at` về quá khứ.
- Ô 2: `TestIocLoopKeepsTheListWhenTheSourceSuddenlyShrinks` (rỗng), `TestIocLoopHoldsAPullThatLosesMoreThanHalf`.
- Ô 3: `TestIocLoopAppliesExactlyHalf`.
- Ô 4: `TestIocHeldPullRaisesOneMediumAlert` (một dòng `alert_outbox` dù vòng theo dõi chạy hai lần); mức Trung bình ở `alertcontract/system_test.go`. Đường outbox → Redpanda → trang Cảnh báo dùng chung với cảnh báo SIEM, chưa chạy riêng cho loại này.
- Ô 5: các test `TestIocHeldPull…`, `TestIOCHeldPullRoutes`, và `web/console/tests/ioc-sources.spec.ts` (Console với API giả, gồm axe).
- Ô 6: `TestIocHeldPullDoesNotApplyAPullNobodySaw`, `…DoesNotApplyAnOldNumber`, `…StaysWhenApplyingWouldRemoveMoreThanShown`, `…IsDiscarded`, `TestIocLoopReleasesAHeldListOnlyWhenNothingWouldBeRemoved`.
- Ô 7: `TestIocLoopLosesNothingWhenTheNightlyPullIsInterrupted` (huỷ giữa trang 2 của lượt đêm). Chưa giết tiến trình thật.
- Ô 8: `TestIocLoopReleasesAHeldListOnlyWhenNothingWouldBeRemoved` (ba lần kéo giờ), `TestIocHeldPullDoesNotApplyAnOldNumber`.

**Phạm vi ảnh hưởng.** Thân `GET /api/v1/integrations` thêm `held` ở mỗi nguồn; Console đòi khoá này nên lên cùng API Gateway, như thứ tự ở 06.22 mục 44.2. Alert Management lên trước thì `integration.ioc_pull_held` được mọi tài khoản xem; bản cũ vẫn nhận cảnh báo nhưng chỉ người có toàn bộ nhóm thấy. Integration Service bản cũ sau API Gateway mới: nút trả 503. Nguồn đang bị giữ từ ticket 22 nhận một cảnh báo ở vòng theo dõi đầu tiên sau nâng cấp.

**Ticket sau cần biết.**

- Ticket 26: thêm cảnh báo "đang hỏng" vào `IocLoop.Watch` (`ioc_source_held.go`); cờ `alerted_held` đã xong.
- Phần giao danh sách giờ là hàm `sendSourceList` (`ioc_source_loop.go`), dùng chung cho vòng kéo, giao lại và xác nhận.
- Việc mở 1 của 06.22 mục 47 (chỉ dấu còn hạn xa bị gỡ ở lần kéo đêm) đề nghị chốt "trước ticket 23" nhưng chưa được chốt; mã vẫn làm đúng Q23.

**Chưa chạy:** `make check`, lab Compose, `make lab-upgrade`; chưa nghiệm thu bằng tay trên trang thật. Code review độc lập chưa làm.
