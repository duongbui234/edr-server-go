# 10: Bật, chạy thử trên sự kiện mới và tạm dừng luật

**What to build:** SOC Analyst điều khiển vòng đời của luật: Nháp, Chạy thử, Bật cảnh báo, Tạm dừng. Xem [spec Phase 3](../spec.md), nhu cầu 33–35 và 41, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 3.2, 10, 13.

**Blocked by:** [09 · Viết, sửa và nhân bản luật](09-viet-sua-nhan-ban-luat.md)

**Status:** resolved

- [x] Chạy thử đếm số lần khớp trên sự kiện mới mà không tạo cảnh báo.
- [x] Bật luật chưa từng chạy thử: thiếu xác nhận thì bị từ chối và chế độ giữ nguyên; có xác nhận thì bật, kiểm toán ghi rõ.
- [x] Luật vừa bật chỉ xét sự kiện từ lúc đó.
- [x] Đổi chế độ đúng lúc luật đang quét: không mất và không đếm lặp kết quả.
- [x] Vượt trần số luật đang chạy thì bị từ chối kèm lý do.
- [x] Tạm dừng rồi chạy lại để lại một khoảng trống chờ người quyết.
- [x] Đồng hồ kho lùi trong lúc một luật đang tạm dừng, hoặc còn bị tiến trình đã chết giữ, thì luật đó không bỏ sót: khi nhận việc so mốc an toàn với mốc cao nhất của mọi luật ([06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md), việc mở 15; người dùng, 23/12/2026).

## Comments

**23/12/2026.** Administrator và SOC Analyst đổi chế độ luật ở trang chi tiết luật: Chạy thử, Bật cảnh báo, Tạm dừng, chạy lại. Đủ các tầng: phần ghi của `ledger` (`SetMode`, trần số luật đang chạy, so mốc cao nhất), RPC `SetRuleMode` của Detection engine, tuyến `POST /api/v1/rules/{rule_id}/mode` với hành động `rules.write`, và nút trên Console. Không đổi lược đồ database.

Bằng chứng (`-race`, PostgreSQL, ClickHouse, Redpanda thật; trang chạy bằng Playwright với API giả):

| Tiêu chí | Bài kiểm |
| --- | --- |
| 1 · chạy thử đếm, không tạo cảnh báo | `TestTrialCountsNewEventsWithoutAlerting` |
| 2 · bật luật chưa chạy thử phải xác nhận | `TestEnablingAnUntrialledRuleNeedsConfirmation`, `TestEnablingATrialledRuleAsksNothing`, `TestRuleModeRefusals`, `rules.spec.ts` ca "bật luật chưa chạy thử phải xác nhận…" |
| 3 · chỉ xét sự kiện từ lúc bật | `TestTrialCountsNewEventsWithoutAlerting` (lát đầu bắt đầu đúng lúc bật), `TestEnablingAnUntrialledRuleNeedsConfirmation` (bật thẳng), `TestEnablingNeedsTheStore` (không đọc được mốc thì không bật) |
| 4 · đổi chế độ giữa lúc quét | `TestSwitchingModeDuringAScanReadsTheSliceAgain`, `TestPauseDuringAScanPutsTheSliceInTheGap`, `TestModeChangeWaitsForAScanBeingWritten`. Cả ba dàn thứ tự bằng tay và bằng khoá, không dựa vào thời gian |
| 5 · vượt trần thì từ chối kèm lý do | `TestRunningRuleCaps`, `TestPausedRulesLeaveRoom`, `TestEditingARunningRuleChecksTheCaps`, `TestEditingADraftIgnoresTheCaps`, `TestCapsHoldWhenTwoRulesAreEnabledTogether`, `TestRuleModeRefusals`, `rules.spec.ts` ca "server từ chối đổi chế độ…" và "lưu phiên bản mới làm vượt trần…" |
| 6 · tạm dừng rồi chạy lại để lại khoảng trống chờ | `TestPauseThenResumeLeavesAGapForAHuman`, `TestPausingAgainGrowsTheSameGap`, `rules.spec.ts` ca "tạm dừng rồi chạy lại về đúng chế độ trước…" |
| 7 · đồng hồ kho lùi khi luật tạm dừng hoặc bị giữ | `TestRewindSeesTheHighestMark`, `TestRewindReleasesTheWholeLot`, `TestRewindIfBehind`, `TestClockWatch`, `TestResumeAfterTheStoreClockStepsBack`, `TestLiveSlice` |
| Quyền và kiểm toán (spec nhu cầu 41) | `TestSetModeAuditsBothModes`, `TestSetModeRefusals`, `TestOnlyAdministratorsAndAnalystsMayWriteRules` |

Luật đếm vừa bật chỉ khớp khi có sự kiện mới, nhưng ngưỡng vẫn đếm cả sự kiện nằm trong cửa sổ trước lúc bật. Đây là hành vi có từ ticket 07 (06.16 mục 4.5: luật bật giữa cuộc tấn công).

**Chờ CI chạy lab**, chưa chạy lab nào trên máy này: ca mới trong `phase3.spec.ts` (`make lab-console`) chạy thử, tạm dừng, chạy lại, bật một luật; bật thẳng một luật khác qua hộp xác nhận; đếm dòng kiểm toán, trên dịch vụ thật.

**Đề xuất của người viết, chưa chốt:** xem 06.16 dòng thay đổi của ticket 10 và phần "Phần đổi chế độ đã làm" ở mục 10. Đáng xem nhất:

- Ngoài lúc nhận việc (đã chốt), Detection engine còn so mốc mỗi giây và trước khi bật hay chạy lại. Không có vòng canh thì khi mọi luật đang tạm dừng hoặc bị giữ, không lượt nào nhận việc để mà so.
- Trần số luật được kiểm khi bật, chạy lại và sửa; lệnh `seed` không kiểm.
- `Rule` thêm `resume_mode`; nút "Chạy lại" trên Console đưa về đúng chế độ đó.

**Chưa làm và còn hỏi:**

- Hỏi ngay "có quét bù không" khi chạy lại (06.16 mục 3.2, Q14) và việc quyết khoảng trống thuộc ticket 12. Hiện Console chỉ nói trước là sẽ có khoảng trống.
- Ca lab 6 của `make lab-events` vẫn chèn luật bằng SQL dù giờ đã bật được qua API.

