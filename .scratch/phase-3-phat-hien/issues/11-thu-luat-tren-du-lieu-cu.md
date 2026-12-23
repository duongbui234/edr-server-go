# 11: Thử luật trên 1–7 ngày dữ liệu cũ

**What to build:** SOC Analyst biết luật sẽ báo bao nhiêu lần trước khi bật. Xem [spec Phase 3](../spec.md), nhu cầu 32, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 7, 10, 13.

**Blocked by:** [10 · Bật, chạy thử trên sự kiện mới và tạm dừng luật](10-bat-chay-thu-va-tam-dung-luat.md)

**Status:** resolved

- [x] Chọn khoảng 1–7 ngày, thấy tiến độ, số cảnh báo dự kiến và vài kết quả mẫu. Không có cảnh báo thật nào được tạo.
- [x] Lượt thử chạy ở làn riêng nên luật đang chạy không phải chờ nó; huỷ được giữa chừng.
- [x] Đã chạy thử, kể cả không khớp gì, thì lần bật sau không hỏi xác nhận nữa.
- [x] Lượt thử bị cắt vì quá nhiều kết quả thì ghi rõ là chưa đủ.
- [x] Dừng Detection engine giữa lượt thử rồi chạy lại: lượt thử làm tiếp.

## Comments

**23/12/2026.** Trang chi tiết luật có mục "Thử trên dữ liệu cũ": chọn 1–7 ngày và phiên bản, thấy tiến độ, số cảnh báo dự kiến, số lần khớp, vài kết quả mẫu, và huỷ được. Đủ các tầng: phần ghi của `ledger` (`StartPreview`, `CancelPreview`, `Scans`, `PreviewMatches`), làn chạy thử riêng trong Detection engine, bốn RPC, bốn tuyến ở API Gateway, và migration `00002_chay_thu.sql` (`scan_task` thêm `range_from`, `alerts`).

Bằng chứng (`-race`, PostgreSQL, ClickHouse, Redpanda thật; trang chạy bằng Playwright với API giả):

| Tiêu chí | Bài kiểm |
| --- | --- |
| 1 · khoảng 1–7 ngày, tiến độ, số dự kiến, kết quả mẫu, không tạo cảnh báo | `TestPreviewCountsMatchesAndPredictedAlerts`, `TestPreviewOfACountRuleOnTheRealStore`, `TestPreviewSamplesStayInTheViewersGroups`, `TestRefusedPreviewRequests` (ngoài 1–7), `TestPreviewContinuesAfterTheEngineRestarts` (outbox và topic `alert` không có gì), `TestPreviewRoutes`, `rules.spec.ts` ca "thử luật trên dữ liệu cũ…" |
| 2 · chạy riêng, huỷ được | `TestPreviewRunsBesideTheLiveRules` (đang đọc dở lát thử thì luật đang chạy vẫn đọc, ghi, báo), `TestCancelledPreviewStopsAndDoesNotCount`, `TestOneRunningPreviewPerRule`, `rules.spec.ts` ca "huỷ lượt thử giữa chừng…" |
| 3 · đã thử thì bật không hỏi nữa | `TestPreviewWithoutAnyMatchCountsAsTrialled`, `TestPreviewOfACountRuleOnTheRealStore` (khớp và không khớp đều bật được, không cần xác nhận), `TestCancelledPreviewStopsAndDoesNotCount` (lượt bị huỷ thì vẫn hỏi) |
| 4 · bị cắt thì ghi chưa đủ | `TestPreviewCutAtTheResultLimitSaysSo`, `TestPreviewThatMatchesTooMuchEvenInOneSecondSaysSo`, `rules.spec.ts` (chữ "Chưa đủ") |
| 5 · dừng engine rồi chạy lại thì làm tiếp | `TestPreviewContinuesAfterTheEngineRestarts` (dừng hẳn service giữa lượt, chạy lại chỉ đọc lát còn lại), `TestPreviewResumesAfterTheEngineStops` |
| Quyền và kiểm toán (spec nhu cầu 41) | `TestPreviewRouteRefusals`, `TestPreviewRoutesFollowTheRuleActions`, `TestRPCPolicyAllowsAPIGatewayOnEveryMethod`, `TestRefusedPreviewRequests` |

Tiêu chí 2 được chứng minh bằng cách tách làn (một goroutine riêng, tối đa một câu truy vấn kho cho chạy thử), không bằng đo thời gian; chữ của tiêu chí đã sửa cho đúng như vậy (review đợt 2). Tải của lượt thử lên ClickHouse khi nhiều người thử cùng lúc thuộc bài thử tải của Đợt 3.

**Chờ CI chạy lab**, chưa chạy lab nào trên máy này: ca mới cuối `phase3.spec.ts` (`make lab-console`) thử một luật nháp trên một ngày sự kiện thật, bật luật đó không phải xác nhận, và đếm dòng kiểm toán.

**Đề xuất của người viết, chưa chốt:** xem 06.16 dòng thay đổi của ticket 11 và phần "Phần chạy thử đã làm" ở mục 10. Đáng xem nhất:

- Số cảnh báo dự kiến đếm theo cửa sổ gộp của giờ phát sinh từng sự kiện; luật đang chạy gộp theo giờ mới nhất của cả lô ghi, nên hai số có thể lệch ở ranh cửa sổ. Lượt thử cũng không áp trần cảnh báo.
- Thêm RPC và tuyến huỷ (`CancelPreview`). Mỗi luật một lượt thử cùng lúc.
- Số lần khớp và số cảnh báo dự kiến đếm trên mọi nhóm Máy, kể cả với người chỉ được cấp vài nhóm; chỉ kết quả mẫu lọc theo nhóm. Bản 01/04 mọi tài khoản thấy toàn bộ nên chưa lộ gì.
- Lượt bị cắt (quá 10.000 kết quả, hay một giây đã quá nhiều) tính là đã thử; lượt bị huỷ hay bỏ vì lỗi thì không.
- Một lượt thử chạy tại một thời điểm trên mỗi bản engine; quét bù của ticket 12 dùng chung goroutine này, nên lượt thử dài sẽ chia phiên với quét bù.

**Chưa làm và còn hỏi:**

- Ticket 12 phải dọn: dòng `rule_match` có `scope` dạng `preview:%` quá 7 ngày, và dòng `scan_task` `kind = 'preview'` đã `done` hay `skipped` quá 90 ngày.
- Đọc gọn cho lát quá nặng (bước 8 ở mục 14); hiện lát vẫn quá ở mức 1 giây thì cắt lượt và ghi chưa đủ.
- `ListMatches` mới nhận `scan_id`, chưa phân trang; trang lấy tối đa 20 kết quả mẫu.
- 06.23 mục 3 và OpenAPI nháp chưa ghi bốn tuyến mới.
