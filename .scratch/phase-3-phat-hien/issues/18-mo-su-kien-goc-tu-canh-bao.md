# 18: Mở sự kiện gốc từ cảnh báo

**What to build:** SOC Analyst tự kiểm chứng cảnh báo bằng sự kiện đã sinh ra nó. Xem [spec Phase 3](../spec.md), nhu cầu 57–59, và [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 6.4, việc mở 8.

**Blocked by:** [04 · Trang Cảnh báo: danh sách và chi tiết](04-trang-canh-bao-danh-sach-va-chi-tiet.md), [08 · Trang Luật: xem hệ thống đang canh những gì](08-trang-luat-chi-xem.md)

**Status:** resolved

- [x] Chi tiết cảnh báo hiện sự kiện mẫu; mở được từng sự kiện.
- [x] Mỗi sự kiện hiện một trong ba tình trạng: đọc được, đã quá hạn lưu, chưa đọc được. Lab đặt hạn lưu ngắn để kiểm "đã quá hạn lưu".
- [x] "Xem tất cả" đi qua hết các sự kiện của cảnh báo, chỉ trong phạm vi nhóm của người xem.
- [x] Phần đang bị chặn sau khôi phục không lộ nội dung.
- [x] Đọc 50 sự kiện dùng ID kèm giờ phát sinh, không quét cả kho.
- [x] "Mở trong Sự kiện" điền sẵn bản cài và khoảng giờ. Chi tiết sự kiện hiện các luật đã khớp.

## Comments

**24/12/2026** Đã làm xong. Người dùng duyệt trước thay đổi LLD nên nhánh được merge vào `phase3/dot-3`, không chờ duyệt riêng.

| Tiêu chí | Bằng chứng |
| --- | --- |
| Hiện sự kiện mẫu, mở được từng sự kiện | `web/console/tests/alerts.spec.ts` "sự kiện mẫu nói tình trạng đọc…"; `TestAlertEventsSayWhetherEachCanBeRead` |
| Ba tình trạng, lab đặt hạn lưu ngắn | `scripts/lab-events.sh` ca 13: hạn 150 giây, "đọc được" rồi "đã quá hạn lưu". Đạt ngày 24/12/2026 |
| "Xem tất cả", chỉ trong phạm vi nhóm | `TestAlertMatchesPageThroughTheViewersGroups`, `TestAlertMatchesPageOverEveryEvent`, lab ca 13 |
| Phần đang chặn không lộ nội dung | `TestEventSearchReadsByRefs`: refs áp cùng phạm vi chặn, nhóm, hạn và lần ghi đầu |
| Đọc theo ID kèm giờ, không quét cả kho | `TestEventSearchReadsByRefs`: kho 200 nghìn dòng nền, `read_rows` dưới 60.000; đọc chỉ bằng ID thì đọc hơn 400.000 |
| "Mở trong Sự kiện" và luật đã khớp | `alerts.spec.ts`, `events.spec.ts`, `eventsAround` trong `contracts.test.ts`; `TestEventMatchesListTheRulesThatMatched`, `TestGetEventTakesItsTimeAndListsMatchedRules` |

Chốt lúc làm, **đề xuất của người viết, chưa chốt:** hai tuyến `GET /alerts/{alert_id}/events` và `/matches` đòi `events.read`; Gateway gọi "đã quá hạn lưu" khi hạn còn dưới 1 phút; chi tiết sự kiện chờ luật đã khớp tối đa 2 giây, lấy tối đa 200 lần khớp.

Còn lại: phát hiện của Agent không mang tên bộ máy quét nên Console chưa ghi được ([06.19 việc mở 12](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md)).

**24/12/2026** Sửa sau review cuối đợt: người bị giới hạn nhóm không còn sự kiện mẫu nào vẫn mở được "Xem tất cả" (`alerts.spec.ts` "người bị giới hạn nhóm…"). Trước đó cả mục sự kiện bị ẩn.
