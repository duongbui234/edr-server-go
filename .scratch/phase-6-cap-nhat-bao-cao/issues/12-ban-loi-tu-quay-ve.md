# 12: Bản lỗi tự quay về bản cũ

**What to build:** Bản 1.1 không khởi động được thì Agent tự trở về 1.0, báo lý do và không tự thử lại. Administrator bấm Thử lại khi đã sửa xong. Xem [spec Phase 6](../spec.md), nhu cầu 24, 25, mục Nâng cấp Agent, và [06.21](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md) mục 8.4, 9.1, 9.4.

**Blocked by:** [10 · KT-05 tự lên phiên bản mới](10-kt-05-len-phien-ban-moi.md)

**Status:** ready-for-agent

- [ ] Agent quay về bản cũ, gửi tiếp sự kiện, trang Máy hiện Lỗi kèm lý do.
- [ ] Bản mới bị treo, làm sập hệ điều hành, khai sai phiên bản, hỏng trong 10 phút đầu sau khi nối được, mất phiên rồi không nối lại được, không nói chuyện được với server, hay không còn nhận được phiên bản đích cũng quay về. Tắt máy bình thường, hay server là bản cũ, thì không tính.
- [ ] `agent-sim` có `active`, sổ chạy thử và mã lần chạy thử như 06.21 mục 8.1. Mất điện sau bất kỳ lần ghi nào thì kết cục vẫn vậy, mỗi lần chạy thử tính đúng một lần, và kết luận cũ còn trên đĩa không làm hỏng lần sau.
- [ ] Mất mạng hay server dừng đúng lúc chạy thử thì Máy thử lại thêm một lần rồi mới báo Lỗi (06.21 Đ10). **Chờ người dùng trả lời (đã hỏi 30/12/2026).**
- [ ] Máy bị ghi Lỗi vì im lặng mà nối lại thì được hỏi và cài tiếp, không phải bấm, trừ khi phiên bản đã được Cho chạy tiếp từ lúc đó (06.21 mục 7.2). **Chờ người dùng trả lời (đã hỏi 30/12/2026).**
- [ ] Lúc chạy thử, bản mới không đổi khuôn các tệp dùng chung, nên bản cũ nào quay về cũng đọc được danh tính và hàng đợi.
- [ ] Agent nhớ phiên bản đã lỗi qua lần khởi động lại, không tự thử lại bản đó.
- [ ] Máy bắt đầu cài rồi im lặng 30 phút thì tính là Lỗi. Không chắc Máy khác có nối mới vào được không thì đợi tới 2 giờ (06.21 Đ4). **Chờ người dùng trả lời (đã hỏi 30/12/2026)** riêng phần 2 giờ.
- [ ] Máy nối lại thì sửa theo kết quả thật. Server hay database dừng, hoặc chứng chỉ Gateway hết hạn 40 phút, thì không Máy nào bị tính oan. Bản làm im mọi Máy lúc nửa đêm vẫn bị tính.
- [ ] Thử lại cho một Máy không làm các Máy khác tải lại. Quyền mới `agents.retry_upgrade`: Administrator có Máy trong phạm vi. Có kiểm toán.
- [ ] Lệnh `command restored` đưa các lần nâng cấp đang dở hay đã xong về Đang chờ.
