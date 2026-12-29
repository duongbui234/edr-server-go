# 12: Bản lỗi tự quay về bản cũ

**What to build:** Bản 1.1 không khởi động được thì Agent tự trở về 1.0, báo lý do và không tự thử lại. Administrator bấm Thử lại khi đã sửa xong. Xem [spec Phase 6](../spec.md), nhu cầu 24, 25, mục Nâng cấp Agent, và [06.21](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md) mục 8.4, 9.1, 9.4.

**Blocked by:** [10 · KT-05 tự lên phiên bản mới](10-kt-05-len-phien-ban-moi.md)

**Status:** ready-for-agent

- [ ] Agent quay về bản cũ, gửi tiếp sự kiện, trang Máy hiện Lỗi kèm lý do.
- [ ] Bản mới bị treo, làm sập hệ điều hành, khai sai phiên bản, hỏng trong 10 phút đầu sau khi nối được, hay không nói chuyện được với server cũng quay về. Tắt máy bình thường thì không tính. Mất mạng hay server dừng đúng lúc đó thì Máy thử lại thêm một lần rồi mới báo Lỗi.
- [ ] Lúc chạy thử, bản mới không đổi khuôn các tệp dùng chung, nên bản cũ nào quay về cũng đọc được danh tính và hàng đợi.
- [ ] Agent nhớ phiên bản đã lỗi qua lần khởi động lại, không tự thử lại bản đó.
- [ ] Máy bắt đầu cài rồi im lặng 30 phút thì tính là Lỗi. Máy nối lại thì sửa theo kết quả thật. Server, database hay đường mạng của cả hệ thống dừng 30 phút thì không Máy nào bị tính oan.
- [ ] Thử lại cho một Máy không làm các Máy khác tải lại. Quyền mới `agents.retry_upgrade`: Administrator có Máy trong phạm vi. Có kiểm toán.
- [ ] Lệnh `command restored` đưa các lần nâng cấp đang dở về Đang chờ.
