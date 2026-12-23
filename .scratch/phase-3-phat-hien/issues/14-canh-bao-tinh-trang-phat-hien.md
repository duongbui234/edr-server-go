# 14: Detection engine tự báo khi việc phát hiện gặp sự cố

**What to build:** SOC Analyst được báo khi hệ thống đang không canh đủ, thay vì hiểu nhầm im lặng là an toàn. Xem [spec Phase 3](../spec.md), nhu cầu 47 và 51, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 8.3.

**Blocked by:** [13 · Chịu được tấn công dồn dập](13-chiu-tan-cong-don-dap.md)

**Status:** resolved

- [x] Có cảnh báo khi: luật lỗi tới mức bỏ lát, luật đọc chưa đủ hoặc chạm trần ngày, luật quét chậm, đồng hồ kho lùi, không lấy được phạm vi chặn quá 5 phút, dữ liệu hết hạn trước khi quét.
- [x] Mỗi tình huống gộp theo đối tượng gặp lỗi và chờ 1 giờ giữa hai lần báo.
- [x] Từ cảnh báo mở được luật đang gặp sự cố.
- [x] Luật "Tình trạng phát hiện" không tạm dừng và không xoá được.
- [x] Sự cố hết thì không có bản tin mới.

## Comments

**23/12/2026.** Detection engine giờ có luật đi kèm "Tình trạng phát hiện" (tự tạo lúc khởi động) và gửi cảnh báo cho cả sáu tình huống của 06.16 mục 8.3, qua `alert_group` và outbox. Không đổi lược đồ, hợp đồng bản tin, RPC hay Alert Management. Nguồn của mỗi tình huống là chỗ đã có sẵn (bỏ lát, đọc gọn, trần ngày, khoảng trống đã mất, lùi mốc), cộng hai phép xét mới: mốc chậm so với giờ kho và chuỗi lỗi khi hỏi phạm vi chặn.

Bằng chứng (`-race`; bài sổ khớp và bài engine chạy trên PostgreSQL thật, bài engine thêm ClickHouse và Redpanda thật):

| Tiêu chí | Bài kiểm |
| --- | --- |
| 1 · bỏ lát | `TestSkippedSliceRaisesOneHealthAlert` |
| 1 · đọc chưa đủ, chạm trần ngày | `TestUncoveredRuleRaisesHealthAlert` (đọc gọn, trần cuối, trần đầu, luật Chạy thử) |
| 1 · quét chậm | `TestRuleBehindStoreClockRaisesHealthAlert`, `TestEngineReportsWhenItFallsBehind` (vòng chạy thật, bản tin lên topic `alert`) |
| 1 · đồng hồ kho lùi | `TestStoreClockSteppedBackRaisesHealthAlert` (lượt quét, vòng canh, đổi chế độ) |
| 1 · không lấy được phạm vi chặn quá 5 phút | `TestHoldsWatchReportsAfterFiveMinutes`, `TestHoldsWatchIgnoresCancelledCalls`, `TestHoldsDownRaisesOneHealthAlert` |
| 1 · dữ liệu hết hạn trước khi quét | `TestExpiredDataRaisesHealthAlert` (lát đã quá hạn, khoảng chờ quyết quá hạn) |
| 2 · gộp theo đối tượng, chờ 1 giờ | các bài ở tiêu chí 1: một bản tin cho mỗi đối tượng, thấy lại trong giờ không thêm, hết giờ mới có bản tin cập nhật |
| 3 · mở được luật | `web/console/tests/alerts.spec.ts` ("cảnh báo tình trạng phát hiện mở được luật đang gặp sự cố"), `contracts.test.ts` |
| 4 · không tạm dừng, không xoá | `TestHealthRuleIsAlwaysOnAndReadOnly` (đổi chế độ, sửa, chạy thử, quét lại đều bị từ chối; không làn nào nhận việc) |
| 5 · hết sự cố thì im | `TestSkippedSliceRaisesOneHealthAlert`, `TestHoldsWatchReportsAfterFiveMinutes` |

Alert Management không đổi: cảnh báo "Hệ thống" không có Máy đã được nhận và phân quyền từ trước (`test/integration/alertmanagement/server_test.go`, cảnh báo không gắn bản cài chỉ tài khoản xem mọi nhóm thấy).

Bài mới trên kho thật mất khoảng 2 giây cộng thời gian dựng container dùng chung; không bài nào chờ theo giờ thật.

Giới hạn còn lại:

- Đoạn nối 5 phút trong `Run` (bọc hàm hỏi phạm vi, chạy vòng canh) không có bài kiểm đầu cuối, vì đồng hồ của `Run` không tiêm được và chờ thật mất 5 phút.
- Chưa có lệnh xoá luật (`DeleteRule`). Khi làm, luật đi kèm phải bị từ chối như khi sửa.
- Không có ca lab cho cảnh báo tình trạng: sáu tình huống được kiểm ở `test/integration/detectionengine/health_test.go` và `TestEngineReportsWhenItFallsBehind`. Chưa chạy lab nào trên máy này.

**Đề xuất của người viết, chưa chốt** (06.16 mục 3.4, 8.1, 8.3, 10):

- Engine tự tạo luật lúc khởi động với ID cố định; điểm rủi ro 40; kiểm toán `rule.seed`.
- Mỗi cặp tình huống và luật là một cảnh báo riêng.
- Lần thấy sự cố trong giờ cooldown bị bỏ, không hẹn gửi sau.
- Trần 50.000 tính là "chưa phủ hết" khi luật đang Bật còn có kết quả mới sau khi chạm; đoạn `manual` và `released` không tính là mất dữ liệu; luật tạm dừng không tính là chậm.
- Liên kết "Mở luật đang gặp sự cố" dựa trên thực thể `edr.rule_id` (việc mở 16, phần (b), đã đưa vào bản nháp, chưa chốt).
