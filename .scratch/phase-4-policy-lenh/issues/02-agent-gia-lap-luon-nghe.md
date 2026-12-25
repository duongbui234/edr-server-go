# 02: Agent giả lập luôn nghe trong khi vẫn gửi

**What to build:** Agent giả lập nhận được frame của server bất cứ lúc nào trong phiên, kể cả khi đang chờ `Ack` hay không gửi gì. Hiện nó chỉ đọc đúng một trả lời sau mỗi lần gửi, nên một frame gửi xuống sẽ bị hiểu nhầm là `Ack`. Ticket này chưa thêm frame mới. Xem [spec Phase 4](../spec.md), mục Agent giả lập.

**Blocked by:** [01 · LLD đường gửi xuống và lệnh](01-lld-duong-gui-xuong-va-lenh.md)

**Status:** ready-for-agent

- [ ] Một chỗ duy nhất đọc frame từ server rồi chuyển tới đúng nơi đang chờ. `Ack`, từ chối lô và đóng phiên hoạt động như cũ.
- [ ] Server đóng phiên khi Agent giả lập không gửi gì thì nó biết ngay và làm đúng theo lý do đóng.
- [ ] Hạn chờ trả lời vẫn chạy theo đồng hồ tiêm vào. Dừng tiến trình thì không còn goroutine nào chạy.
- [ ] Có chế độ giữ phiên lâu dài, nối lại khi mất kết nối và vẫn gửi được hàng đợi.
- [ ] Mọi bài test và bài lab cũ dùng Agent giả lập đạt mà không phải nới điều kiện.
