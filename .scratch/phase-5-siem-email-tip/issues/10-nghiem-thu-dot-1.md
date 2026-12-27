# 10: Nghiệm thu Đợt 1

**What to build:** Đợt 1 chạy được trên lab từ đầu tới cuối và nâng cấp được từ cuối Phase 4. Xem [spec Phase 5](../spec.md), mục Testing Decisions và ngưỡng Q40.

**Blocked by:** [05 · Từ chối kết nối sai chứng chỉ hoặc trỏ vào EDR Server](05-tu-choi-ket-noi-sai-chung-chi-hoac-vao-edr.md), [08 · Tắt, bật lại và gửi lại một khoảng giờ](08-tat-bat-lai-va-gui-lai-khoang-gio.md), [09 · Biết SIEM đang hỏng](09-biet-siem-dang-hong.md)

**Status:** ready-for-agent

- [x] `make lab-smoke` có ca KT-05 gây cảnh báo và dòng CEF tới bộ nhận.
- [ ] `make lab-console` có ca khai SIEM, gửi thử, tắt và bật lại, gửi lại một khoảng, Read-only và bàn phím.
- [ ] `make lab-upgrade` nâng từ cuối Phase 4 có dữ liệu: SIEM ở trạng thái chưa khai, luật và cảnh báo cũ vẫn chạy. Đã thử đường lùi.
- [ ] Các ngưỡng Q40 về SIEM có số đo. Không đạt thì báo số thật cho người dùng quyết, không tự nới.
- [ ] Mọi dòng của Đợt 1 ở bảng Ca bắt buộc trong spec có bằng chứng.
- [x] Khôi phục PostgreSQL của Integration Service về bản cũ: cấu hình và việc gửi về đúng trạng thái LLD đã nêu.
- [x] 04.3 mục 9.10 và 11.7 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. [Danh mục LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) và phần mô tả lab ở `AGENTS.md` sửa theo mã.
- [ ] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [ ] `make check` đạt.

**Kết quả (28/12/2026):** Đã viết phần còn thiếu của nghiệm thu. Ô 1, 6, 7 đánh dấu theo bằng chứng đã chạy. Ô 2, 3, 4, 5 để trống, **chờ CI**: mã đã viết nhưng chưa chạy trên lab Compose nào.

| Ô | Bằng chứng | Tình trạng |
| --- | --- | --- |
| 1 | `lab-smoke`: "SIEM nhận đúng một dòng của cảnh báo đó, đọc đúng các trường" (từ ticket 06) | CI đạt, PR #30 tại `aa289db` |
| 2 | `web/console/tests/phase5.spec.ts`, chạy trong `lab-console` | Chưa chạy trên lab. Đi hết đường bằng API giả ở máy viết mã |
| 3 | `scripts/lab-upgrade-phase5-dot1.sh`, chạy trong `lab-upgrade`, gồm lùi và lên lại | Chưa chạy. Chỉ kiểm cú pháp và `docker compose config` |
| 4 | p95 ≤ 5 giây: `lab-siem` ca 0, in p50, p95 và lớn nhất. Giết bộ nhận và service, tồn 10.000: `lab-siem` ca 1, 2. Sai CA, tên, hạn: test ở dòng 5 dưới đây | **p95 chưa có số đo.** Tồn 10.000 hết sau 14 giây (hạn 300), giết cả hai đủ mọi ID: CI đạt tại `aa289db` |
| 6 | `TestRestoringAnOlderCopyBringsBackItsConfigAndSendsAgainFromThere`, `TestAResendStillRunningInTheRestoredCopyRunsAgain`, `TestARestoreUnderARunningResendLosesNothing`, `TestPositionMovedBackWhileReadingSendsAgainInsteadOfSkipping` | Đạt ở máy viết mã với `-race`. Bước `lab-restore.sh` trong `lab-smoke` chưa chạy |
| 7 | 04.3 v1.26, danh mục LLD, `AGENTS.md`, 06.22 | Đã sửa |

Ô 5, từng dòng Đợt 1 của bảng "Ca bắt buộc" (test tích hợp ở `test/integration/integrationservice`):

| Ca | Bằng chứng |
| --- | --- |
| 1. Tên luật tiếng Việt, gạch đứng, xuống dòng; 5 giây (p95) | `lab-smoke` (đúng trường), `lab-siem` ca 0 (ký tự đặc biệt và p95, **chờ CI**). Tên luật không chứa được xuống dòng, nên chỉ thử xuống dòng ở tên tệp |
| 2. Giết bộ nhận rồi service giữa 10.000 bản | `TestNothingIsLostWhenTheReceiverAndThenTheServiceAreKilled`, `lab-siem` ca 2 |
| 3. Bộ nhận ngừng đọc rồi đứt | `TestLinesBufferedForASIEMThatStoppedReadingAreSentAgain`. Lab không lặp lại ca này |
| 4. Tồn 10.000; cảnh báo sau 15 phút | `TestABacklogOfTenThousandClearsWithinFiveMinutes`, `lab-siem` ca 1, `TestSIEMDownPastFifteenMinutesRaisesOneMediumAlert`, `lab-smoke` (lùi `down_since`) |
| 5. CA sai, tên sai, hết hạn | `TestSendTestNamesEachCertificateProblem`; câu trên Console ở `web/console/src/integrations/contracts.test.ts` |
| 6. Địa chỉ bị chặn, kể cả tên đổi sau khi lưu | `TestRunningServiceRefusesItsOwnServer`, `TestSendTestRechecksTheNameAfterItWasSaved`, `TestTheSenderRefusesANameThatMovedToABlockedAddressAfterItWasSaved`, `lab-smoke` với `postgres`, `redpanda`, `api-gateway`, loopback, địa chỉ siêu dữ liệu |
| 7. Gửi lại khoảng giờ khi cảnh báo mới vẫn tới | `TestNewAlertsAreNotSlowerWhileAResendRuns`, `TestResendingAGapSendsExactlyTheMissingMessages` (một bản ghi kiểm toán) |
| 8. Tắt một giờ rồi bật | `TestMessagesPublishedWhileDisabledAreNotSentAndTheGapIsShown`, `web/console/tests/integrations.spec.ts`, `lab-smoke` |
| 1–3. Gọi API ngoài quyền; tìm bí mật | `TestOnlyAdministratorReachesSIEMRoutes`, `TestOnlyAdministratorReachesResendRoutes`, `TestPrivateKeyNeverLeaves`; `lab-smoke` tìm khoá trong log, bản dump và topic (bước mới, **chờ CI**) |
| Nâng cấp từ cuối Phase 4 (spec xếp Đợt 3, ô 3 của ticket này) | `lab-upgrade-phase5-dot1.sh`, **chờ CI**. Đợt 2 và 3 thêm kết nối của mình vào bài |
