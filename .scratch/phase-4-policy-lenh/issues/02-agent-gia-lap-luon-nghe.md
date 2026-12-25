# 02: Agent giả lập luôn nghe trong khi vẫn gửi

**What to build:** Agent giả lập nhận được frame của server bất cứ lúc nào trong phiên, kể cả khi đang chờ `Ack` hay không gửi gì. Hiện nó chỉ đọc đúng một trả lời sau mỗi lần gửi, nên một frame gửi xuống sẽ bị hiểu nhầm là `Ack`. Ticket này chưa thêm frame mới. Xem [spec Phase 4](../spec.md), mục Agent giả lập.

**Blocked by:** [01 · LLD đường gửi xuống và lệnh](01-lld-duong-gui-xuong-va-lenh.md)

**Status:** ready-for-agent

- [x] Một chỗ duy nhất đọc frame từ server rồi chuyển tới đúng nơi đang chờ. `Ack`, từ chối lô và đóng phiên hoạt động như cũ.
- [x] Server đóng phiên khi Agent giả lập không gửi gì thì nó biết ngay và làm đúng theo lý do đóng.
- [x] Hạn chờ trả lời vẫn chạy theo đồng hồ tiêm vào. Dừng tiến trình thì không còn goroutine nào chạy.
- [x] Có chế độ giữ phiên lâu dài, nối lại khi mất kết nối và vẫn gửi được hàng đợi.
- [ ] Mọi bài test và bài lab cũ dùng Agent giả lập đạt mà không phải nới điều kiện.

## Comments

**25/12/2026.** Mọi frame của một phiên đi qua `frameReader` (`internal/agentsim/frame_reader.go`). `Ack`, `Reject`, `HelloResult` tới lời gọi `Session.Send` đang chờ; bí mật mã gỡ vào hộp riêng; `SessionClosed` kết thúc phiên ngay. Frame lạ bị bỏ kèm log. Ticket 03 thêm frame `Command` bằng một nhánh ở `frameReader.route`.

Chế độ giữ phiên là hàm `Hold` (`internal/agentsim/hold.go`). Lệnh `edr-agent-sim session` dùng nó, thay cho cách cũ là thoát khi mất kết nối. Dòng in ra giữ nguyên.

| Tiêu chí | Bài kiểm |
| --- | --- |
| 1 · một chỗ đọc | `TestPushedFramesAreNotTakenForTheAck` |
| 2 · phiên đóng lúc không gửi gì | `TestHoldStopsWhenIdleSessionIsClosedForGood`, `TestHoldKeepsDeliveringAcrossGatewayRestart` (Gateway thật) |
| 3 · hạn chờ và dừng sạch | `TestHoldReconnectsWhenStatusGetsNoReply`, `TestOpenSessionGivesUpOnMissingSecretOffer`, `TestHoldStopsCleanlyWhileWaiting` |
| 4 · giữ phiên, nối lại, gửi hàng đợi | `TestHoldKeepsSendingAcrossReconnect`, `TestHoldKeepsDeliveringAcrossGatewayRestart`, `TestSessionCommandReportsThenHolds` |

Tiêu chí 5: 154 bài tích hợp cũ dùng Agent giả lập đạt, không sửa kết quả mong đợi của bài nào. Sáu bài trong đó hỏng ở lượt chạy song song đầu, lúc máy đang quá tải; chạy lại riêng thì đạt. **Chờ CI chạy lab**, chưa chạy lab nào trên máy này. Đáng xem nhất là `phase1.spec.ts` (`make lab-console`), nơi duy nhất dùng lệnh `session`. Lab đạt thì đánh dấu ô cuối và đổi Status.
