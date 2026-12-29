# 24: IoC đã thu hồi không tự sống lại

**What to build:** SOC Analyst thu hồi một IoC báo nhầm của nguồn. Các lần kéo sau không đưa nó trở lại, trừ khi nguồn phát hành phiên bản mới hơn. Xem [spec Phase 5](../spec.md), nhu cầu 43, mục Nguồn IoC và STIX.

**Blocked by:** [23 · Kéo đêm và bản kéo chờ xác nhận](23-keo-dem-va-ban-keo-cho-xac-nhan.md)

**Status:** resolved

- [x] Thu hồi, rồi kéo mỗi giờ và kéo đêm: IoC vẫn bị thu hồi.
- [x] Nguồn phát hành phiên bản có `modified` muộn hơn: IoC có hiệu lực lại.
- [x] Nguồn phát lại phiên bản cũ hoặc đúng phiên bản đã thu hồi: vẫn bị thu hồi.
- [x] Hai đối tượng STIX của cùng một nguồn mang cùng giá trị: thu hồi có tác dụng với cả hai, theo LLD.
- [x] Thu hồi ở danh sách của nguồn không đụng tới cùng giá trị ở danh sách nhập tay.
- [x] Danh sách nhập từ tệp giữ quy tắc thu hồi cũ.
- [x] Thu hồi đúng lúc một lần kéo đang ghi: kết quả cuối là đã thu hồi.

## Comments

29/12/2026. Người dùng chốt Đ53 (29/12/2026): thu hồi ở dòng của danh sách nguồn chỉ có tác dụng ở danh sách đó. Làm theo 06.17 mục 23, 25.1, 25.2 và 26; chỗ chốt thêm khi viết mã ở dòng **Thay đổi 29/12/2026** của 06.17.

**Đã có từ ticket 22:** trí nhớ thu hồi (`ioc_source_revocation`) và việc lần giao so phiên bản với nó. **Ticket này thêm:** `RevokeIocRequest.list_id`, phạm vi một danh sách, `IocEntry.source_id`, tên danh sách trong kiểm toán, hộp thoại nói đúng phạm vi và nơi giá trị còn hiệu lực, cùng các test của cả bảy ô. Không thêm migration.

**Cách kiểm từng ô** (PostgreSQL thật và Detection engine thật; server TAXII là bản giả lập trong test):

- Ô 1, 2, 3, 4: `TestIocLoopDoesNotBringBackARevokedIndicator` chạy cả vòng kéo với hai đối tượng STIX cùng giá trị: kéo mỗi giờ, kéo đêm, phiên bản cũ, bỏ rồi đưa lại, phiên bản mới. `TestRevocationSurvivesLaterDeliveries` kiểm riêng phần giao, gồm đúng phiên bản đã thu hồi.
- Ô 5: `TestRevokingOnASourceListLeavesOtherListsAlone` (danh sách nhập tay và một nguồn khác cùng giá trị). Danh sách không còn thì không đổi gì: `TestRevokingOnAMissingListChangesNothing`.
- Ô 6: `TestRevokingOnAFileListStillStopsEveryList` (thu hồi ở mọi danh sách như Đ5; danh sách nguồn cũng nhớ). Nhập lại tệp thì sống lại là hành vi cũ, đã có test từ Phase 3.
- Ô 7: `TestRevocationRacingADeliveryWins` ở Detection engine và `TestIocLoopKeepsARevocationMadeWhileItWasDelivering` qua cả vòng kéo. Kết quả này đúng khi lần giao mang phiên bản không mới hơn lúc thu hồi; mang phiên bản mới hơn mà chạy sau thì giá trị sống lại theo Q10 (06.17 mục 23). Hai test này đạt ngay từ đầu vì hành vi có từ ticket 22; đã thử bỏ phần ghi trí nhớ và thử nhớ phiên bản cũ hơn, cả hai lần các test đều đỏ.
- Hộp thoại: `web/console/tests/ioc.spec.ts` (Console với API giả).

**Đã chạy.**

- `make check-fast`, `make proto-breaking` và quét bí mật: đạt.
- `go test -race -count=1` cho toàn bộ `test/integration/detectionengine` và `test/integration/integrationservice`, cùng các bài IoC của `test/integration`: đạt.
- Console: build, 401 test đơn vị và 370 test trình duyệt đạt.

**Phạm vi ảnh hưởng.** Detection engine lên trước API Gateway cùng Console: bản cũ bỏ qua `list_id` và thu hồi ở mọi danh sách. Lúc đó trang vẫn nói đúng: bản cũ không trả `source_id` nên hộp thoại hiện câu "mọi danh sách", và câu báo sau khi thu hồi lấy theo số danh sách server trả.

**Ticket sau cần biết.**

- Bấm Thu hồi từ một cảnh báo vẫn có tác dụng ở mọi danh sách, vì không có dòng nào được chọn (06.17 mục 8).
- Ticket 27: thu hồi ở danh sách nguồn chưa chạy trên lab.

**Chưa chạy:** `make check`, lab Compose; chưa nghiệm thu bằng tay trên trang thật.

**Review độc lập (29/12/2026)**, hai lượt: theo tiêu chuẩn code và theo spec. Không có lỗi mức cao. Đã sửa:

1. Mất mạng lúc mở hộp thoại thì trang nói "không danh sách nào khác đang đối chiếu" dù chưa đọc được. Nay nói là chưa xem được.
2. Dòng của nguồn đã thu hồi vẫn mời thu hồi lần nữa, và lần nào cũng báo lỗi. Nay chỉ mời Loại trừ.
3. Câu báo sau khi thu hồi nói "ở danh sách CERT-A" cả khi server bản cũ đã thu hồi ở nhiều danh sách. Nay nói theo số server trả.
4. Một test có thể treo khi lượt kéo dừng trước lúc giao.
5. Chú thích ở hợp đồng lỗi, hướng dẫn đọc Phase 3 và 06.16 mục 10 còn nói quy tắc cũ.

Không sửa, đã ghi ở 06.17 mục 23: dòng của nguồn đã thu hồi từ trước mà bị thu hồi lần nữa ở mọi danh sách thì giữ phiên bản của lần đầu. Chỉ gặp trong khoảng ngắn sau một lần giao khôi phục.
