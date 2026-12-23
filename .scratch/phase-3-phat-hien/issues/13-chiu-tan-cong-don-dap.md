# 13: Chịu được tấn công dồn dập

**What to build:** Khi bị dò hàng nghìn lần mỗi giây, SOC Analyst vẫn được báo ngay và một luật ồn không làm hệ thống mù hay đầy database. Xem [spec Phase 3](../spec.md), nhu cầu 49–52, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 4.2, 13.

**Blocked by:** [07 · Luật đếm: dò mật khẩu trên KT-05 thành một cảnh báo](07-luat-dem.md), [12 · Khoảng trống phát hiện: thấy, quét bù hoặc bỏ qua](12-khoang-trong-phat-hien.md)

**Status:** resolved

- [x] Một IP dò 1.000 lần mỗi giây trong 10 phút: có cảnh báo "từ N lần trở lên", có một khoảng trống, các luật khác chu kỳ nào cũng đọc tới mốc an toàn (đồng hồ mô phỏng; chưa đo độ trễ theo giờ thật).
- [x] Cảnh báo dừng ở 1.000 kết quả nhưng vẫn cập nhật giờ cuối và Máy mới.
- [x] Luật chạm 50.000 kết quả trong ngày: Máy mới vẫn có cảnh báo.
- [x] Luật chạm 100.000 kết quả: ngừng lưu tới hết ngày, phần còn lại thành khoảng trống.
- [x] Hai trần theo ngày về 0 lúc 03:00 giờ Việt Nam. Quét bù không ăn vào trần của luật đang chạy.

## Comments

**23/12/2026.** Lát quá nặng ở mức 1 giây giờ được đọc gọn, cho luật đang chạy, quét bù và chạy thử: cảnh báo hiện "từ N lần trở lên", đoạn đó thành một khoảng trống `overflow` chờ người quyết, lượt chạy thử đánh dấu chưa đủ thay vì bị cắt. Thêm số đo `edr_detection_compact_reads_total` theo làn. Không đổi lược đồ.

Phần trần đã có từ trước (sổ khớp, trần mỗi cảnh báo, hai trần theo ngày, ngày phát hiện bắt đầu 03:00, khoảng trống `overflow`), và câu đọc gọn đã có từ ticket 07 nhưng vòng chạy chưa gọi. Trước ticket này, lát 1 giây vẫn quá nặng chỉ được tính là lỗi của luật, nên trong một đợt dò đủ lớn, luật đếm đứng yên rồi bỏ qua đoạn đó sau 10 lần lỗi.

Hai lỗi lộ ra khi làm và đã sửa:

- Luật vừa đọc gọn vẫn nhập chung lô với luật khác, làm lát của cả lô quá nặng. Giờ luật ở lát 1 giây chạy riêng.
- Khi Agent gửi theo lô, giữa hai lần đọc gọn có những giây đọc thường được, nên một đợt dò để lại gần như mỗi chu kỳ một khoảng trống. Giờ lát đọc gọn nối vào khoảng trống kết thúc trước nó không quá 1 phút; đoạn đọc đủ dài hơn thế vẫn tách hai khoảng trống, như `TestCompactSlicesLeaveOneGap` (có từ trước) đòi.

Bằng chứng (`-race`, PostgreSQL, ClickHouse, Redpanda thật):

| Tiêu chí | Bài kiểm |
| --- | --- |
| 1 · dò 1.000 lần mỗi giây trong 10 phút: "từ N lần trở lên", một khoảng trống, luật khác không trễ | `TestFloodOfFailedLogonsAlertsAtOnceAndLeavesOneGap` (600.000 sự kiện, 122 chu kỳ; chu kỳ nào ba luật cũng đọc tới mốc an toàn), `TestCompactReadsOfOneFloodStayOneGap` (gửi theo lô vẫn một khoảng trống), `TestEngineReadsCompactWhenOneSecondMatchesTooMuch` (vòng chạy thật, cả luật lọc và luật đếm) |
| 1 · các bậc của đọc gọn | `TestOneSecondSliceStillTooHeavyIsReadCompact`, `TestOnlyOneRuleAtOneSecondIsReadCompact`, `TestCompactReadThatReachesTheSafeMarkWaitsForTheNextCycle`, `TestRuleThatNeededCompactReadRunsAloneUntilItReadsNormally`, `TestBackfillTooHeavyAtOneSecondReadsCompactAndGoesOn`, `TestPreviewTooHeavyAtOneSecondReadsCompactAndGoesOn`, `TestCompactReadStillOverTheLimitIsARuleFailure` |
| 2 · dừng ở 1.000 kết quả, vẫn cập nhật giờ cuối và Máy mới | `TestLimitPerAlert` (có từ trước), bài dò dồn dập (đúng 1.000 dòng sổ khớp, giờ cuối là lần dò cuối), `TestScanCompactKeepsTheNewestEventsOfEachEntity` (đọc gọn vẫn cho giờ cuối mới nhất) |
| 3 · chạm 50.000 kết quả trong ngày, Máy mới vẫn có cảnh báo | `TestNewMachineStillAlertsAfterFiftyThousandMatches` (trần thật 50.000), `TestDailyLimits` (có từ trước) |
| 4 · chạm 100.000 thì ngừng lưu, phần còn lại thành khoảng trống | `TestDailyLimits` (có từ trước; trần đặt thấp, trần cuối luôn gấp đôi trần đầu) |
| 5 · hai trần về 0 lúc 03:00, quét bù không ăn vào trần | `TestDailyLimitsResetAtGroupStart` và `TestConfigDefaultsMatchLLD` (có từ trước, giờ mặc định 20:00 UTC), `TestNoisyRuleGivesFullAlertsAgainOnTheNextDay` (trần đầu cũng về 0), `TestGapIsScannedToItsEnd` (có từ trước, quét bù đếm riêng) |

Số đo của bài dò dồn dập trên máy phát triển, chỉ ghi để tham khảo, bài kiểm không dựa vào: cả 122 chu kỳ mất 3,5 đến 4 phút; kho bắt đầu vượt trần 512 MiB khi dò được khoảng 8 phút (chừng 480.000 sự kiện trong cửa sổ 10 phút), sau đó 24 đến 25 lần đọc gọn; câu đọc thường lâu nhất 3 đến 7 giây tuỳ tải của máy, câu đọc gọn lâu nhất 0,4 giây và dùng nhiều nhất 147 MiB.

Giới hạn còn lại:

- Đọc gọn chỉ giữ 5 sự kiện mỗi thực thể, nên Máy mới xuất hiện giữa đợt dò có thể chưa vào cảnh báo cho tới khi đoạn đó được quét lại.
- Đoạn đọc gọn có nhiều thực thể hơn số dòng giữ được (M = 5.000, hoặc phần phản hồi của luật) thì một số thực thể không có cảnh báo trong đoạn đó; khoảng trống `overflow` phủ cả đoạn. (Review đợt 2: trước đó hơn 1.000 thực thể làm luật đọc lỗi và không ai được báo.) Kiểm bằng `TestScanCompactStaysWithinTheResponseLimit`, `TestScanReportsRulesThatMatchTooMuch`, `TestScanCountsUnderTheResultLimit`.
- Cảnh báo hệ thống "chưa phủ hết" làm ở ticket 14.
- Bài dò dồn dập mất khoảng 3,5 phút trên máy phát triển. Đo khi sửa review đợt 2: ClickHouse chiếm khoảng 4/5 thời gian, vì câu đếm thật đọc cả cửa sổ 10 phút ở mỗi chu kỳ; nạp dữ liệu dần theo phút không nhanh hơn đáng kể. Muốn ngắn hơn nhiều thì phải bỏ bớt chu kỳ, hoặc giảm tốc độ dò, độ dài cuộc dò hay trần bộ nhớ, tức làm yếu tiêu chí 1, nên bài giữ nguyên.

Không có ca lab cho đợt dò dồn dập (tốn nhiều phút CI): nó được kiểm ở `test/integration/detection_engine_flood_test.go` và `TestEngineReadsCompactWhenOneSecondMatchesTooMuch`. Chưa chạy lab nào trên máy này.

**Đề xuất của người viết, chưa chốt** (06.16 mục 3.2, 4.2, 4.4, 6.1, 6.2, 7, 12):

- Đọc gọn áp cho cả ba loại việc; chỉ lô một luật; lát đang chạy đọc tới mốc an toàn, tối đa 5 phút.
- Sau đọc gọn, `slice_seconds` còn 1 và luật ở lát 1 giây chạy riêng.
- Câu lọc đọc gọn lấy 5 sự kiện mới nhất của mỗi thực thể, khác bản đã duyệt (lấy theo `event_id`).
- Lát đọc gọn nối vào khoảng trống `overflow` cách nó không quá 1 phút, khác bản đã duyệt (chỉ nối lát liền nhau).
- Nhãn `type` của số đo đọc gọn là làn.
