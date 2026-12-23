# 04: Trang Cảnh báo: danh sách và chi tiết

**What to build:** Người dùng mở trang Cảnh báo, thấy cảnh báo mới nhất trước và mở được chi tiết. Dữ liệu ban đầu là cảnh báo quản trị đã có từ Phase 1. Xem [spec Phase 3](../spec.md), nhu cầu 11, 23–26, và [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 6.1–6.4, 9, 10.

**Blocked by:** Không có, làm được ngay.

**Status:** resolved

- [x] Danh sách mở sẵn bộ lọc "chưa đóng", sắp theo giờ nhận, có trang sau và tự làm mới 30 giây khi đang ở trang đầu.
- [x] Đăng nhập sai năm lần trong lab: trang có cảnh báo "Tài khoản quản trị bị khoá tạm".
- [x] Chi tiết hiện tóm tắt, thực thể, Máy, đối tượng và nhịp xuất hiện. Cảnh báo chưa đủ hiện "từ N lần trở lên".
- [x] Cả ba vai trò xem được. Người chỉ có một nhóm chỉ thấy cảnh báo chạm Máy của nhóm mình, kể cả khi biết ID.
- [x] Cảnh báo tạo sau bản sao lưu xuất hiện lại trên trang sau khi khôi phục database.
- [x] Phân biệt đang tải, trống và lỗi tải. Dùng được bằng bàn phím.

## Comments

**23/12/2026.** Đủ các tầng: `ListAlerts` và `GetAlert` trên gRPC mTLS, `GET /api/v1/alerts` và `GET /api/v1/alerts/{alert_id}`, trang `/alerts`. Không cần migration mới.

Hai tiêu chí phải chờ CI chạy lab. **Đã xác nhận 23/12/2026:** CI của PR #7 xanh ở commit `1430a44`, gồm các bài dưới đây:

- Đăng nhập sai năm lần: `make lab-smoke` (danh sách và chi tiết qua API), `make lab-events` ca 10, và `make lab-console` với `phase3.spec.ts` (trên trang). Từng đoạn đã có bài kiểm ngoài lab: `TestServiceServesOnlyAPIGateway` đưa bản tin khoá tạm từ topic tới gRPC, `alerts.spec.ts` kiểm trang với API giả.
- Cảnh báo tạo sau bản sao lưu: `make lab-events` ca 10. `TestConsoleShowsAlertsRebuiltAfterRestore` đã kiểm ở ranh giới REST với `pg_dump` và `pg_restore` thật.

Bằng chứng của các tiêu chí đã đánh dấu:

- Danh sách: `TestListAlertsNewestReceivedFirst`, `TestListAlertsPages`, `TestListAlertsFiltersStatus`, `TestConsoleListsOpenAlertsPageByPage`, hai bài đầu của `alerts.spec.ts` (bộ lọc mở sẵn, trang sau, tự làm mới 30 giây chỉ ở trang đầu và không gia hạn phiên).
- Chi tiết: `TestGetAlertReturnsWholeRecord`, `TestGetAlertLimitsLongLists`, `TestGetAlertJSON`, `contracts.test.ts`, bài mở chi tiết của `alerts.spec.ts`.
- Vai trò và phạm vi nhóm: `TestReadStaysInsideGroupScope` ở gRPC, `TestConsoleAlertsAcrossRolesAndGroups` ở REST. Cảnh báo ngoài phạm vi trả cùng một phản hồi với ID không có thật.
- Đang tải, trống, lỗi tải và bàn phím: bốn bài còn lại của `alerts.spec.ts`.

Để lại cho ticket sau: bộ lọc và tìm (05), đổi trạng thái, lịch sử, tên đăng nhập và migration `00002` (06). Các lựa chọn nhỏ mà thiết kế chưa nêu ghi ở 06.19, dòng thay đổi 23/12/2026.
