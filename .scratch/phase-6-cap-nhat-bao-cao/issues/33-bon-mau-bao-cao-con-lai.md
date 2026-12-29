# 33: Bốn mẫu báo cáo còn lại

**What to build:** Thêm mẫu Máy không đạt, phát hiện, phiên bản Agent và bộ nhận diện. Mẫu phát hiện có thời gian tới khi có người nhận và tới khi đóng cảnh báo. Xem [spec Phase 6](../spec.md), nhu cầu 73, Q26, Q32.

**Blocked by:** [28 · Dashboard: đối tượng nguy hại và tình hình xử lý](28-dashboard-doi-tuong-va-xu-ly.md), [32 · Tải báo cáo ra PDF và CSV](32-tai-pdf-va-csv.md)

**Status:** ready-for-agent

- [ ] Mẫu phát hiện chọn được khoảng tối đa 365 ngày; ba mẫu còn lại là số liệu lúc tạo.
- [ ] Thời gian xử lý dùng trung vị và mức 95%, tính từ lịch sử trạng thái. Cảnh báo chưa đóng đếm riêng.
- [ ] Cả năm mẫu xem được trên màn hình, PDF và CSV, số bằng nhau.
- [ ] Một service dừng lúc tạo thì báo cáo ghi Lỗi kèm lý do, không ra báo cáo thiếu số mà trông như đủ.
