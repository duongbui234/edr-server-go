# 12: Khoảng trống phát hiện: thấy, quét bù hoặc bỏ qua

**What to build:** SOC Analyst thấy đoạn giờ nào một luật chưa quét, vì sao, và tự quyết quét bù hay bỏ qua. Xem [spec Phase 3](../spec.md), nhu cầu 43–46 và 48, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 4.6, 7, 13.

**Blocked by:** [11 · Thử luật trên 1–7 ngày dữ liệu cũ](11-thu-luat-tren-du-lieu-cu.md)

**Status:** resolved

- [x] Tạm dừng 3 giờ rồi chạy lại: console hỏi có quét bù không. Chưa trả lời thì trang Luật vẫn hiện "còn 3 giờ chưa quét".
- [x] Quét bù cho đủ cảnh báo của đoạn đó và không báo lặp thứ đã báo.
- [x] Bỏ qua phải có lý do và có dòng kiểm toán.
- [x] Luật lỗi 10 lần để lại khoảng trống; sửa luật xong thì đoạn đó tự được quét lại.
- [x] Gỡ chặn sau khôi phục: phần vừa gỡ tự được quét, đủ cả ngữ cảnh của luật đếm.
- [x] Phần đã quá hạn lưu trước khi được quét hiện là đã mất, không hiện như đã quét đủ.
- [x] Yêu cầu quét lại một đoạn tự chọn được.
- [x] Dọn dữ liệu cũ mỗi giờ (`rule_match`, `alert_outbox`, `alert_group`, `scan_task`, `rule_day`) đúng hạn ở [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 5 (việc mở 13; người dùng, 23/12/2026).

## Comments

**23/12/2026.** Trang chi tiết luật có mục "Khoảng trống phát hiện": đoạn giờ, lý do, tình trạng; Administrator và SOC Analyst quét bù hay bỏ qua đoạn đang chờ và yêu cầu quét lại một đoạn tự chọn. Chạy lại luật tạm dừng thì console hỏi ngay có quét bù không. Trang Luật hiện "Còn 3 giờ chưa quét". Phía server: làn quét bù chạy chung goroutine với chạy thử, RPC `ResolveGap` và `StartRescan`, hai tuyến ở API Gateway, ghi `expired`/`lost` cho dữ liệu quá hạn, việc dọn mỗi giờ. Không đổi lược đồ.

Trước ticket này, khoảng trống đã được ghi (lát lỗi, quá nhiều kết quả, chạy lại sau tạm dừng, gỡ chặn) và sổ khớp đã nhận được việc quét bù, nhưng không goroutine nào chạy làn đó, nên không khoảng nào được quét.

Bằng chứng (`-race`, PostgreSQL, ClickHouse, Redpanda thật; trang chạy bằng Playwright với API giả):

| Tiêu chí | Bài kiểm |
| --- | --- |
| 1 · hỏi khi chạy lại, "còn 3 giờ chưa quét" | `TestBackfillOfAPausedGapReportsOnlyWhatWasMissed` (`unscanned_seconds` bằng 3 giờ), `rules.spec.ts` ca "chạy lại sau tạm dừng thì được hỏi…" và ca "trả lời Quét bù ngay…" |
| 2 · quét bù đủ cảnh báo, không báo lặp | `TestBackfillOfAPausedGapReportsOnlyWhatWasMissed`, `TestRescanReadsAChosenRangeAgain`, `TestEngineBackfillsAGap` |
| 3 · bỏ qua phải có lý do và kiểm toán | `TestSkippingAGapNeedsAReason`, `TestDecidingAGapThatGrewIsRefused`, `TestGapRouteRefusals`, `TestGapRoutesNeedRulesWrite`, `rules.spec.ts` ca "bỏ qua một đoạn phải ghi lý do" |
| 4 · luật lỗi 10 lần để lại khoảng trống, sửa xong tự quét | `TestRuleIsSkippedAfterTenFailures` (có từ trước), `TestEditingAFailedRuleRetriesItsGapAtOnce`, `TestEngineBackfillsAFixedRule` |
| 5 · gỡ chặn thì tự quét, đủ ngữ cảnh luật đếm | `TestEngineBackfillsReleasedRecordsWithTheirContext` |
| 6 · quá hạn lưu hiện là đã mất | `TestDataExpiredBeforeItsScanIsLost`, `TestCleanupRecordsDataThatExpiredWhileNothingReadIt`, `TestCleanupKeepsEachTableForItsOwnTime` (đoạn chờ quyết quá hạn thành `lost`), `rules.spec.ts` ca "Read-only thấy đoạn đã mất…" |
| 7 · quét lại một đoạn tự chọn | `TestRescanReadsAChosenRangeAgain`, `TestRefusedRescans`, `TestGapRoutes`, `rules.spec.ts` ca "quét lại một đoạn tự chọn…" |
| 8 · dọn mỗi giờ đúng hạn mục 5 | `TestCleanupKeepsEachTableForItsOwnTime`, `TestCleanupWorksThroughMoreThanOneBatch`, `TestCleanupStillDeletesWhenTheStoreIsDown`, `TestCleanupRunsHourly` |

**Sau review đợt 2 (23/12/2026):**

- Quyết một đoạn đã đổi từ lúc xem (đợt dò chưa dứt nên đoạn dài thêm) thì bị từ chối `GAP_CHANGED`; hộp hỏi hiện đoạn mới.
- Phần quá hạn lưu của đoạn chưa ai quét (chờ quyết, đang đợi thử lại, luật tạm dừng) được lượt dọn ghi là đã mất và báo cảnh báo tình trạng. Một bước dọn lỗi không chặn các bước sau (`TestCleanupGoesOnAfterAStepFails`).
- Luật Chạy thử thì hộp hỏi và mục Khoảng trống nói rõ quét bù không tạo cảnh báo; có đổi quy tắc này không là 06.16 việc mở 17.

Ca lab: `make lab-events` ca 12 (tạm dừng, đăng nhập sai, chạy lại, quét bù, có cảnh báo) và `phase3.spec.ts` (hộp hỏi quét bù, giờ kiểm không điều kiện). Chưa chạy lab nào trên máy này.

**Đề xuất của người viết, chưa chốt:** xem 06.16 dòng thay đổi của ticket 12 và hai phần "Phần khoảng trống đã làm" ở mục 7 và 10. Đáng xem nhất:

- "Chưa quét" không tính đoạn người dùng tự yêu cầu quét lại, vì đoạn đó đã được xét một lần.
- Quét lại không giới hạn số việc cùng lúc; chúng xếp hàng ở một goroutine.
- Mốc "quá hạn" tính theo giờ ghi kho, còn kho tính hạn theo giờ nhận: dòng nhận sớm hơn giờ ghi nhiều có thể hết hạn trước khi được ghi là đã mất.
- Chưa có đọc gọn, nên đoạn quét bù mà lát 1 giây vẫn quá nặng thì không đi tiếp được: nó thử lại thưa dần (tối đa 1 giờ một lần) và hiện "Đang thử lại" cho tới khi luật được thu hẹp. Đọc gọn và dòng `overflow` mới cho đoạn đó (mục 7) làm ở ticket 13.

