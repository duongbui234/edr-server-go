# 25: Nguồn lớn không chiếm hết chỗ

**What to build:** Một nguồn có 37.000 IoC không đẩy danh sách nhập tay ra ngoài trần. SOC Analyst vẫn thêm được IoC khẩn cấp. Xem [spec Phase 5](../spec.md), nhu cầu 46, mục Nguồn IoC và STIX, ngưỡng Q40.

**Blocked by:** [22 · Bật nguồn, IoC tự về mỗi giờ](22-bat-nguon-ioc-tu-ve-moi-gio.md)

**Status:** resolved

- [x] Nguồn 37.000 IoC và danh sách tay 9.000: giữ 20.000 IoC có `modified` mới nhất, Console ghi đã bỏ 17.000. Nhập tay vẫn được.
- [x] Nhiều nguồn cộng lại không quá 40.000 IoC. Phần bị bỏ hiện ở đúng nguồn.
- [x] Sửa được trần của từng nguồn. Hạ trần thì lần kéo sau áp dụng.
- [x] Trần làm danh sách ngắn đi không bị hiểu nhầm là nguồn đã gỡ IoC.
- [x] Nguồn 20.000 IoC có hiệu lực trong 5 phút, tính từ lúc bắt đầu kéo, có số đo. Không đạt thì báo số thật cho người dùng quyết, không tự nới.
- [x] Trong lúc nạp 20.000 IoC, việc phát hiện trên sự kiện mới không chậm quá ngưỡng đang có.

## Comments

29/12/2026. Trần đã có từ ticket 22; ticket này thêm test và số đo cho từng ô, và sửa một lỗi ở ô 4. Thiết kế đổi ghi ở dòng **Thay đổi 29/12/2026** của 06.17 và 06.22; việc chờ người dùng quyết là việc mở 6 của 06.17.

**Lỗi đã sửa (ô 4).** Một lần giao mang tối đa 100.000 giá trị, bản chép và bộ nhớ lượt đọc tối đa 100.000 đối tượng. Phần bị cắt bị Detection engine tính là nguồn đã gỡ. Tái hiện trước khi sửa: nguồn 101.000 giá trị, trần 40.000, chỉ **thêm** 90.000 giá trị thì trang giữ lại với `held_removing = 30000`, và IoC mới không vào. Cách sửa đầu tiên (header `truncated` để Detection engine bỏ qua phần vắng) đã bỏ sau review độc lập: nó để nguồn lớn gỡ hay thay IoC đang ở danh sách mà không bị giữ. Cách thứ hai (`listed_values`, nhớ giá trị danh sách đang giữ) cũng đã bỏ. Cách đang dùng ở cuối trang, mục "Review lại lần bốn".

**Cách kiểm từng ô.**

- Ô 1: `TestSourceListsShareTheCaps` (Detection engine: 9.000 nhập tay, nguồn 37.000, giữ 20.000 mới nhất, bỏ 17.000, nhập tay vẫn được); `TestIocLoopCapsEverySourceAndFollowsANewCap` (vòng kéo từ server TAXII giả: 20.000 và 17.000 ở đúng RPC trang dùng); Playwright "số bỏ vì trần hiện ở đúng nguồn, sửa được trần" (Console với API giả). Chưa chạy liền một đường từ TAXII tới màn hình cùng danh sách tay; ticket 27 làm trên lab.
- Ô 2: cùng test vòng kéo, ba nguồn 37.000, 25.000, 1.000: trong danh sách 20.000, 20.000, 0; bỏ 17.000, 5.000, 1.000; tổng 40.000.
- Ô 3: cùng test (hạ xuống 5.000 thì lượt kéo kế áp ngay và không bị giữ, chỗ trống sang nguồn khác, nâng lại thì lấy từ bản chép) và Playwright (ô "Số IoC tối đa" gửi 5000).
- Ô 4: `TestIocLoopKeepsTheNewestValuesUpToTheSourceCap` (100.000 giá trị, trần 40.000, không bị giữ), `TestIocLoopTellsACapTrimFromARemoval`, và hai bài `TestIocLoopKeepsTheListWhenTheSourceOutgrowsThe…Cap` (vượt trần thì hỏng lượt, danh sách giữ nguyên).
- Ô 5: `TestIocLoopTakesTwentyThousandIndicatorsInTime`, số đo `edr_ioc_source_effective_seconds`: 20.000 chỉ dấu, 20 trang, TAXII giả qua TLS, PostgreSQL và Detection engine thật, từ lúc bắt đầu kéo tới lúc Detection engine đã nhận: 2,34 / 2,36 / 2,42 giây (không `-race`, tải 13 tới 15), 7,16 giây (`-race`), 10,48 giây (tải 35). Ngưỡng 300 giây. Bộ đối chiếu đọc danh sách ở vòng kế, thêm khoảng 1 giây.

**Ô 6 chưa đánh dấu: đạt khi máy vừa phải, có lượt trượt khi máy quá tải.** `TestLargeSourceDeliveryDoesNotDelayNewEvents` ghi sự kiện mới mỗi 200 ms từ trước lần giao 20.000 giá trị tới sau khi đối chiếu lùi xong; trễ tính tới lúc test thấy sự kiện trong sổ khớp. Máy 20 nhân dùng chung, các agent khác đang chạy test; tải là load average 1 phút. Trễ lớn nhất, giây:

| Lượt | `-race` | Tải đầu → cuối | Giao | Luật SOC | IoC nhập tay | IoC vừa giao | Ngưỡng 10 giây |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | không | 9 → 29 | 1,3 | 3,7 | 3,7 | 3,7 | đạt |
| 2 | không | 29 → 42 | 2,1 | 4,9 | 5,0 | 5,0 | đạt |
| 3 | không | 42 → 41 | 9,7 | 5,4 | 10,6 | không in | **trượt** |
| 4 | không | 41 → 38 | 7,4 | 6,4 | 8,4 | 1,5 | đạt |
| 5 | có | 22 → 21 | 2,4 | 1,3 | 2,7 | 1,3 | đạt |
| 6 | có | 21 → 17 | 2,2 | 1,3 | 3,1 | 1,5 | đạt |
| đầu, chưa có số theo đoạn | không | 29 → 82 | 2,4 | 12,1 | không in | không in | **trượt** |
| đầu, có số theo đoạn | không | 73 → 73 | 4,9 | 10,9 | 12,3 | 12,1 | **trượt** |

Sự kiện tới trước khi giá trị của nguồn có hiệu lực do đối chiếu lùi tìm (xong sau 9 tới 40 giây kể từ lúc bắt đầu giao), không sót sự kiện nào ở mọi lượt. Ngưỡng không đổi. Đo lại trên lab là việc của ticket 27.

**Giới hạn còn lại.**

- Nguồn trên 100.000 chỉ dấu, hay trên 100.000 giá trị, trong số ngày hiệu lực thì không nạp được gì (`TAXII_TOO_LARGE`, 06.22 mục 37.4). Lượt kéo phần mới đẩy bản chép quá trần thì chỉ dấu mới đến muộn tới lượt kéo toàn bộ đêm.
- Nguồn đẩy nhiều giá trị mới hơn vẫn thay được cả danh sách mà không qua chốt, khi giá trị cũ vẫn còn được phát hành (06.17 mục 21.3, có từ trước).

**Đã chạy.** `make check-fast` đạt. `go test -race -count=1 -p 1 -parallel 4` cho `test/integration/integrationservice` và `test/integration/detectionengine`: đạt; cho `test/integration`: trượt đúng một bài, `TestQuarantineStorm` (`Unavailable`), chạy riêng 10 lượt trượt 2. Bài đó thuộc Agent Management, không phụ thuộc gói nào ticket sửa; chưa chạy trên commit gốc. `make console-check`: 400 test đơn vị đạt, 360 test trình duyệt đạt, `machines.spec.ts:417` trượt một lượt lúc máy tải nặng rồi đạt khi chạy riêng. Không thêm tệp migration; review đã thêm cột `listed_values` vào `00003`, chưa phát hành. **Chưa chạy:** `make check`, lab Compose.

**Review lại lần hai (29/12/2026), đã sửa.** (1) Trần 100.000 đối tượng của lượt đọc gỡ IoC đang ở danh sách mà không hỏi; giá trị phát lại bằng `id` mới cũng bị trần giá trị cắt. (2) Phiên bản cũ ở lại bản chép khi phiên bản mới nằm ngoài trần. (3) Lần giao bị giữ và lượt giao lại không ghi giá trị chúng thêm. (4) Quá hạn giữa thân phản hồi TAXII đôi khi báo "không hỗ trợ TAXII". Test mới: `ioc_loop_caps_test.go`, `TestObjectsKeepTheAskedValuesBeyondTheCap`, `TestListedValuesKeepsLiveValuesUpToTheCap`.

**Truy vấn bản chép khi thống kê cũ (đã sửa).** Reviewer thấy câu cắt chạy trên 10 phút khi autovacuum tắt. Đo lại: xảy ra cả khi autovacuum bật, trong khoảng nó chưa phân tích nguồn vừa ghi; câu cắt và câu đọc nội dung giao đều quá 150 giây ở 100.000 đối tượng. Sửa bằng `SET LOCAL enable_nestloop = off` trong hai giao dịch đó (1,2 và 0,7 giây). Test `TestIocLoopStaysFastBeforeStatisticsCatchUp`: 39 giây trước khi sửa, 5,6 giây sau. Câu cập nhật phiên bản của Detection engine đo cùng cách: 0,2 giây, không sửa.

**Review lại lần ba (29/12/2026), đã sửa.** (1) Lần giao bị giữ và lượt giao lại quên giá trị Detection engine còn giữ. (2) Bản thu hồi nằm ngoài trần đọc bị bỏ, bản cũ ở lại. (3) Trần đọc cắt giá trị phát lại bằng `id` mới. (4) Thu hồi một trong hai đối tượng cùng mang giá trị làm mất giá trị. (5) Gộp hai bản cùng `id` rơi giá trị. Sáu test tái hiện, đỏ trước khi sửa.

**Review lại lần bốn (29/12/2026): đổi thiết kế.** Sáu điều, nặng nhất: (1) lượt kéo toàn bộ xoá IoC còn phát hành khi phần dự phòng của lượt đọc đầy; (2) thu hồi và gia hạn bị giữ ở bản cũ; (3) `listed_values` đầy thì bỏ giá trị mới thêm. Bốn điều do bản sửa của lần ba sinh ra, và cả sáu đều từ việc cắt bớt rồi chạy tiếp. Đã bỏ việc cắt ở lượt đọc và bản chép: vượt trần là hỏng cả lượt, như trần byte (06.22 mục 37.4, dòng **Thay đổi 29/12/2026**). Bỏ theo đó `listed_values`, phần đọc dự phòng, câu cắt bằng SQL và `SET LOCAL enable_nestloop = off` (đo lại ở 100.000 đối tượng: bật hay tắt như nhau). Đoạn "Truy vấn bản chép khi thống kê cũ" và hai lần review trên mô tả mã đã bỏ. `00003` chưa phát hành nên sửa tại chỗ: lab đã chạy migration cũ phải tạo lại database của Integration Service.

**Review bản bỏ cắt (29/12/2026), đã sửa cả năm.** (1) Server TAXII xấu làm hết bộ nhớ bằng mẫu `IN` toàn số, có từ ticket 22: 9 MiB đầu vào chiếm thêm 681 MiB. Lý do bỏ nay là mã → số. (2) Lượt phần mới vượt trần hỏng mỗi ngày mà không cảnh báo, việc thu hồi trễ tới đêm: lượt thử lại nay kéo toàn bộ. (3) Chỉ lượt toàn bộ vượt trần thì trang trông vẫn ổn tới khi có cảnh báo 48 giờ: giữ như trần byte, sửa lại câu trong thiết kế. (4) Giảm số ngày hiệu lực không có tác dụng tới đêm: đổi số ngày nay kéo toàn bộ ngay. (5) Gộp hai bản cùng `id` cắt ở 1.000 giá trị không báo: nay hỏng lượt.

**Thứ tự nâng cấp:** như của đợt 3; hợp đồng giữa hai service không đổi.

29/12/2026. Ticket 27 đo lại trên bản cuối, ô 6 đạt trên lab và trên máy rảnh; số đo ở [ticket 27](27-nghiem-thu-dot-3-va-dong-phase-5.md). Máy quá tải thì vẫn vượt ngưỡng như bảng trên; ngưỡng không đổi.
