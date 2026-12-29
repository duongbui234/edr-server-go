# 12: Bản lỗi tự quay về bản cũ

**What to build:** Bản 1.1 không khởi động được thì Agent tự trở về 1.0, báo lý do và không tự thử lại. Administrator bấm Thử lại khi đã sửa xong. Xem [spec Phase 6](../spec.md), nhu cầu 24, 25, mục Nâng cấp Agent.

**Blocked by:** [10 · KT-05 tự lên phiên bản mới](10-kt-05-len-phien-ban-moi.md)

**Status:** ready-for-agent

- [ ] Agent quay về bản cũ, gửi tiếp sự kiện, trang Máy hiện Lỗi kèm lý do.
- [ ] Agent nhớ phiên bản đã lỗi qua lần khởi động lại, không tự thử lại bản đó.
- [ ] Máy bắt đầu cài rồi im lặng 30 phút thì tính là Lỗi. Máy nối lại thì sửa theo kết quả thật.
- [ ] Thử lại cho một Máy không làm các Máy khác tải lại. Có kiểm toán.
