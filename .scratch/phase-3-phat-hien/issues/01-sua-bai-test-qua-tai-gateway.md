# 01: Bài test quá tải Agent Gateway không còn đỏ ngẫu nhiên

**What to build:** CI không đỏ vì bài test quá tải của Agent Gateway khi máy chạy chậm. Bài này giữ các lần ghi bus trong lúc đăng ký Agent thứ ba và chờ ba chu kỳ heartbeat. Tổng thời gian giữ sát hạn ghi 5 giây của Gateway, nên máy chậm thì Gateway trả `RETRY_LATER` thay vì `Ack`. Đã đỏ một lần trên `main` ngày 23/12/2026, chạy lại thì xanh.

**Blocked by:** Không có, làm được ngay.

**Status:** resolved

- [x] Bài test đặt hạn ghi bus đủ dài so với thời gian nó giữ lần ghi. Hạn mặc định của Gateway không đổi.
- [x] Ý nghĩa của bài giữ nguyên: Agent thứ ba bị hẹn lại vì quá tải, phiên vẫn sống nhờ heartbeat, sau đó cả ba lô đều có `Ack`.
- [x] Làm chậm có chủ đích 3 giây ở bước đăng ký Agent thứ ba: bản cũ đỏ, bản mới xanh.

## Comments

**23/12/2026**

- Thêm tuỳ chọn `busWriteTimeout` vào `labOptions` (`test/integration/lab_test.go`). Không đặt thì Gateway của lab vẫn dùng 5 giây như cũ. Mặc định của sản phẩm (`EDR_AGENT_GATEWAY_BUS_WRITE_TIMEOUT`) không đổi.
- `TestGatewayOverloadAnswersRetryLaterAndKeepsServingSessions` đặt hạn này bằng `sessionTimeout` (30 giây), tức hạn sống của phiên trong test. Phiên mở trước khi lô được ghi, nên hạn ghi bus không hết trước phiên đang chờ `Ack`. Các bước và phép kiểm của bài giữ nguyên.
- Kiểm chứng: thêm tạm `time.Sleep` 3 giây ngay trước lúc đăng ký Agent thứ ba. Bản cũ đỏ với `REJECT_CODE_RETRY_LATER`, `retry_after_ms:5000` thay vì `Ack`; bản mới xanh. Đã bỏ dòng làm chậm.
- Sau khi bỏ dòng làm chậm: bài test xanh ba lần liên tiếp với `-race`, `make check-fast` xanh.
