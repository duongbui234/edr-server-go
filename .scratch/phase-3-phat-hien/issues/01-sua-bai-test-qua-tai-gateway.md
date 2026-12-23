# 01: Bài test quá tải Agent Gateway không còn đỏ ngẫu nhiên

**What to build:** CI không đỏ vì bài test quá tải của Agent Gateway khi máy chạy chậm. Bài này giữ các lần ghi bus trong lúc đăng ký Agent thứ ba và chờ ba chu kỳ heartbeat. Tổng thời gian giữ sát hạn ghi 5 giây của Gateway, nên máy chậm thì Gateway trả `RETRY_LATER` thay vì `Ack`. Đã đỏ một lần trên `main` ngày 23/12/2026, chạy lại thì xanh.

**Blocked by:** Không có, làm được ngay.

**Status:** ready-for-agent

- [ ] Bài test đặt hạn ghi bus đủ dài so với thời gian nó giữ lần ghi. Hạn mặc định của Gateway không đổi.
- [ ] Ý nghĩa của bài giữ nguyên: Agent thứ ba bị hẹn lại vì quá tải, phiên vẫn sống nhờ heartbeat, sau đó cả ba lô đều có `Ack`.
- [ ] Làm chậm có chủ đích 3 giây ở bước đăng ký Agent thứ ba: bản cũ đỏ, bản mới xanh.
