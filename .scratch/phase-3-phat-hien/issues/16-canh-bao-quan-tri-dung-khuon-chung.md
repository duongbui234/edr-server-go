# 16: Cảnh báo quản trị dùng khuôn bản tin chung

**What to build:** Cảnh báo do Agent Management và Identity & Access gửi có tên Máy và nhóm như cảnh báo của luật. Xem [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 3.1, 3.2, 14 (bước 5). Làm theo thứ tự: bên đọc đã nhận cả hai khuôn, giờ đổi từng bên gửi.

**Blocked by:** [04 · Trang Cảnh báo: danh sách và chi tiết](04-trang-canh-bao-danh-sach-va-chi-tiet.md)

**Status:** resolved

- [x] Cảnh báo Agent bị nhân bản, bị thay và mới đăng ký hiện tên Máy và nhóm; người của nhóm đó thấy được.
- [x] Bản tin khuôn cũ còn trong topic hoặc outbox lúc nâng cấp vẫn được nhận và không đếm lặp.
- [x] `make lab-upgrade` đạt từ dữ liệu của phase trước.
- [x] Bên nhận vẫn đọc được khuôn cũ.

## Comments

**24/12/2026** Đã làm xong.

| Tiêu chí | Bằng chứng |
| --- | --- |
| Ba cảnh báo về Agent hiện tên Máy và nhóm, người của nhóm đó thấy được | `TestAgentAlertsCarryMachineNameAndGroup` đọc topic `alert` thật: khuôn chung, `group_id` của token, tên Máy. Lọc phạm vi theo `group_id` của Alert Management có sẵn test (`test/integration/alertmanagement/server_test.go`) |
| Bản tin khuôn cũ còn trong topic hoặc outbox lúc nâng cấp vẫn được nhận, không đếm lặp | `scripts/lab-upgrade-phase1.sh` phần "Cảnh báo khuôn cũ"; `store_test.go` cho cùng ID qua hai khuôn |
| `make lab-upgrade` đạt từ dữ liệu phase trước | Đạt trên máy ngày 24/12/2026 (cả `lab-upgrade.sh` và `lab-upgrade-phase1.sh`) |
| Bên nhận vẫn đọc khuôn cũ | Không đổi `Decode`; `consumer_test.go`, `store_test.go` |

Chốt lúc làm: nhóm và tên Máy được chép vào dòng outbox ngay trong giao dịch ra quyết định (06.19 mục 3.2). Dòng nào thiếu hai giá trị đó là của bản cũ và đi theo khuôn cũ. Cảnh báo khoá tạm khuôn chung không mang `locked_until`, vì hồ sơ cảnh báo không dùng tới.
