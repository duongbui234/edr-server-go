# 10: Nghiệm thu Đợt 1

**What to build:** Đợt 1 chạy được trên lab từ đầu tới cuối và nâng cấp được từ cuối Phase 4. Xem [spec Phase 5](../spec.md), mục Testing Decisions và ngưỡng Q40.

**Blocked by:** [05 · Từ chối kết nối sai chứng chỉ hoặc trỏ vào EDR Server](05-tu-choi-ket-noi-sai-chung-chi-hoac-vao-edr.md), [08 · Tắt, bật lại và gửi lại một khoảng giờ](08-tat-bat-lai-va-gui-lai-khoang-gio.md), [09 · Biết SIEM đang hỏng](09-biet-siem-dang-hong.md)

**Status:** resolved

- [x] `make lab-smoke` có ca KT-05 gây cảnh báo và dòng CEF tới bộ nhận.
- [x] `make lab-console` có ca khai SIEM, gửi thử, tắt và bật lại, gửi lại một khoảng, Read-only và bàn phím.
- [x] `make lab-upgrade` nâng từ cuối Phase 4 có dữ liệu: SIEM ở trạng thái chưa khai, luật và cảnh báo cũ vẫn chạy. Đã thử đường lùi.
- [x] Các ngưỡng Q40 về SIEM có số đo. Không đạt thì báo số thật cho người dùng quyết, không tự nới.
- [x] Mọi dòng của Đợt 1 ở bảng Ca bắt buộc trong spec có bằng chứng.
- [x] Khôi phục PostgreSQL của Integration Service về bản cũ: cấu hình và việc gửi về đúng trạng thái LLD đã nêu.
- [x] 04.3 mục 9.10 và 11.7 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. [Danh mục LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) và phần mô tả lab ở `AGENTS.md` sửa theo mã.
- [x] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [x] `make check` đạt.

**Kết quả (28/12/2026):** Đã viết phần còn thiếu của nghiệm thu. Cả chín ô có bằng chứng từ CI của PR #30 tại `19b6514` (17/17 job đạt).

| Ô | Bằng chứng | Tình trạng |
| --- | --- | --- |
| 1 | `lab-smoke`: "SIEM nhận đúng một dòng của cảnh báo đó, đọc đúng các trường" (từ ticket 06) | CI đạt, PR #30 tại `aa289db` |
| 2 | `web/console/tests/phase5.spec.ts`, chạy trong `lab-console` | CI đạt tại `19b6514`; cả bộ 24/24 ở máy viết mã. Hai lần CI trước hỏng vì bài đi Tab tới từ tiêu đề trang, phải qua hết trang Cảnh báo mới vòng lại thanh điều hướng |
| 3 | `scripts/lab-upgrade-phase5-dot1.sh`, chạy trong `lab-upgrade`, gồm lùi và lên lại; lab cũ dựng từ `be4e992` | CI đạt tại `19b6514`, đủ mười bài. Lần chạy CI đầu hỏng vì bài đăng nhập lần thứ tư khi tài khoản đã đủ 3 phiên; nay đăng xuất trước mỗi lần đăng nhập lại |
| 4 | p95 ≤ 5 giây: `lab-siem` ca 0, in p50, p95 và lớn nhất. Giết bộ nhận và service, tồn 10.000: `lab-siem` ca 1, 2. Sai CA, tên, hạn: test ở dòng 5 dưới đây | CI tại `19b6514`: từ lúc lên topic tới lúc SIEM đọc, 600 dòng, p50 1 ms, p95 2 ms, lớn nhất 918 ms (hạn p95 5 giây). Tồn 10.000 hết sau 14 giây (hạn 300). Sau ca giết cả hai, SIEM có đúng 20.600 ID đã gửi trong cả bài (thiếu 0, lạ 0) trên 31.800 dòng; phần thừa là gửi lại trong cửa sổ 5 phút (Q15) |
| 6 | `TestRestoringAnOlderCopyBringsBackItsConfigAndSendsAgainFromThere`, `TestAResendStillRunningInTheRestoredCopyRunsAgain`, `TestARestoreUnderARunningResendLosesNothing`, `TestPositionMovedBackWhileReadingSendsAgainInsteadOfSkipping` | Đạt ở máy viết mã với `-race`; bước `lab-restore.sh` trong `lab-smoke` đạt ở CI tại `19b6514` |
| 7 | 04.3 v1.26, danh mục LLD, `AGENTS.md`, 06.22 | Đã sửa |
| 9 | CI chạy đủ các bước của `make check`; `make check` không chạy trọn ở máy viết mã | CI đạt tại `19b6514` |

Ô 5, từng dòng Đợt 1 của bảng "Ca bắt buộc" (test tích hợp ở `test/integration/integrationservice`):

| Ca | Bằng chứng |
| --- | --- |
| 1. Tên luật tiếng Việt, gạch đứng, xuống dòng; 5 giây (p95) | `lab-smoke` (đúng trường), `lab-siem` ca 0 (ký tự đặc biệt và p95). Tên luật không chứa được xuống dòng, nên chỉ thử xuống dòng ở tên tệp |
| 2. Giết bộ nhận rồi service giữa 10.000 bản | `TestNothingIsLostWhenTheReceiverAndThenTheServiceAreKilled`, `lab-siem` ca 2 |
| 3. Bộ nhận ngừng đọc rồi đứt | `TestLinesBufferedForASIEMThatStoppedReadingAreSentAgain`. Lab không lặp lại ca này |
| 4. Tồn 10.000; cảnh báo sau 15 phút | `TestABacklogOfTenThousandClearsWithinFiveMinutes`, `lab-siem` ca 1, `TestSIEMDownPastFifteenMinutesRaisesOneMediumAlert`, `lab-smoke` (lùi `down_since`) |
| 5. CA sai, tên sai, hết hạn | `TestSendTestNamesEachCertificateProblem`; câu trên Console ở `web/console/src/integrations/contracts.test.ts` |
| 6. Địa chỉ bị chặn, kể cả tên đổi sau khi lưu | `TestRunningServiceRefusesItsOwnServer`, `TestSendTestRechecksTheNameAfterItWasSaved`, `TestTheSenderRefusesANameThatMovedToABlockedAddressAfterItWasSaved`, `lab-smoke` với `postgres`, `redpanda`, `api-gateway`, loopback, địa chỉ siêu dữ liệu |
| 7. Gửi lại khoảng giờ khi cảnh báo mới vẫn tới | `TestNewAlertsAreNotSlowerWhileAResendRuns`, `TestResendingAGapSendsExactlyTheMissingMessages` (một bản ghi kiểm toán) |
| 8. Tắt một giờ rồi bật | `TestMessagesPublishedWhileDisabledAreNotSentAndTheGapIsShown`, `web/console/tests/integrations.spec.ts`, `lab-smoke` |
| 1–3. Gọi API ngoài quyền; tìm bí mật | `TestOnlyAdministratorReachesSIEMRoutes`, `TestOnlyAdministratorReachesResendRoutes`, `TestPrivateKeyNeverLeaves`; `lab-smoke` tìm khoá trong log, bản dump và topic |
| Nâng cấp từ cuối Phase 4 (spec xếp Đợt 3, ô 3 của ticket này) | `lab-upgrade-phase5-dot1.sh`. Đợt 2 và 3 thêm kết nối của mình vào bài |

## Soát code cả đợt (28/12/2026)

Hai agent soát độc lập `be4e992..be21602`: một theo `CODING_STANDARDS.md`, một đối chiếu spec, ticket 01–10 và 06.22.

**Đã sửa**, mỗi lỗi hành vi có test hỏng trước khi sửa:

- Đóng sạch giữa lúc đang gửi lại bỏ cả dòng mà lượt gửi lại chưa tới, nên tắt đúng lúc đó làm đoạn này mất khỏi cả lượt gửi lại lẫn khoảng chưa gửi.
- Bật lần đầu, tắt rồi bật lại trước khi luồng gửi áp lần nào thì đoạn giữa không được gửi và không có khoảng.
- Đồng hồ lùi sau một lần lỗi làm SIEM đã chạy lại bị coi là chưa xác nhận, sinh cảnh báo sai.
- Huỷ giữa lúc nhận ra mạng EDR vẫn giữ kết quả làm dở, nên địa chỉ Web Console không bị chặn nữa.
- `phase5.spec.ts` tìm cảnh báo khoá tài khoản theo `entity_value` (là user_id) nên ca Console của ô 2 chắc chắn hỏng.
- Khoá riêng đã giải mã chưa được xoá ở một nhánh lỗi; hai kết nối SIEM dừng nối đuôi nhau có thể vượt ngân sách dừng (chỉ suy từ mã, chưa có test); xoá một dòng `alert_outbox` lúc dừng dùng hạn 5 giây cố định.
- Ô chọn mức tối thiểu chưa nối lỗi (`aria`), ba chú thích nói sai, chú thích còn thiếu ở proto và các struct.
- Thấy sau đó, trong log CI của `lab-upgrade`: mỗi lần dừng service lúc đang nối, lần đóng sạch cuối không ghi được, vì context đã huỷ làm đóng luôn kết nối giữ khoá (`siem/session.go`, hai test dừng ở `send_test.go`).

**Không sửa, và lý do:**

| Điểm | Lý do |
| --- | --- |
| Vòng gửi thử lại không giới hạn, không tách SQLSTATE lớp 22/23 | Không nội dung nào của bản tin được ghi vào database nên không có bản hỏng giữ hàng; hạn 7 ngày của topic chặn thời gian chờ (06.22 mục 6.2) |
| So giờ PostgreSQL (`enabled_at`) và giờ của bản khác với giờ máy này ở phát hiện kẹt | Lệch chỉ làm chậm hoặc báo nhầm đúng bằng độ lệch; 06.22 §17 dòng 11 để tới bản nhiều máy |
| `resend.go` lặp máy trạng thái kết nối của `loop.go` | Đáng gộp, nhưng đổi cấu trúc luồng gửi ngay lúc nghiệm thu rủi ro hơn để nguyên |
| Offset là `map[int32]int64` trần; đầu CEF dựng ở hai chỗ; ba câu từ chối lặp ở Gateway và Console | Gọn mã, không đổi hành vi |
| Quyền `email_rules.write` cấp mà chưa có tuyến | Đợt 2 dùng |
| Bốn chỗ test tích hợp ngủ thật | Mỗi chỗ đã ghi vì sao không có gì quan sát được để chờ |
