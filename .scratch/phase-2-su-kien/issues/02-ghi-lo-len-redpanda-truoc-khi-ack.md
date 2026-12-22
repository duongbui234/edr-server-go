# 02: Ghi lô lên Redpanda trước khi `Ack`

**What to build:** Gateway ghi lô đã giữ chỗ lên `agent.events.raw` và chỉ trả `Ack` khi broker đã xác nhận mọi phần. Sau ticket này, ba lần đăng nhập thất bại của KT-05 nằm bền trên bus trước khi Agent được xoá. Xem [spec Phase 2](../spec.md), nhu cầu 1–3, 5, 12; Q5, Q10; 06.1 “Trình tự ghi lô” bước 3–5; [06.4](../../../docs/06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) mục 1–2.

**Blocked by:** [01 · Agent Management sở hữu mốc nhận](01-agent-management-so-huu-moc-nhan.md)

**Status:** resolved

- [x] Topic `agent.events.raw` được tạo khi dựng lab, giữ 72 giờ; lab vẫn tắt tự tạo topic.
- [x] Hợp đồng `RawUplinkBatch` thêm `queue_epoch` và `hostname` theo 06.4. Gateway tạo một envelope cho mỗi khoảng liên tiếp cùng nhóm, tên Máy và giờ nhận, key `agent_id`, giữ nguyên byte và thứ tự phần tử. Ví dụ 44 và 45–50 ở việc 2.1 của kế hoạch đúng khi đọc lại từ Redpanda thật.
- [x] Ghi ngoài giao dịch PostgreSQL với `acks=all`. Chỉ gọi `CommitUplink` khi mọi phần đã được xác nhận. Một phần lỗi thì mốc giữ nguyên; lần gửi lại có thể tạo bản sao cùng ID, nhóm, tên Máy và giờ nhận.
- [x] Adapter ghi bus thay được trong test (seam mới duy nhất của spec) để dừng đúng trước và sau khi broker nhận. Test tích hợp vẫn đọc lại key và envelope từ Redpanda thật.
- [x] Broker hết hạn chờ: trả `RETRY_LATER` kèm thời gian chờ, chỗ giữ còn nguyên. Mất phản hồi `CommitUplink`: đóng phiên `SERVER_UNAVAILABLE`, Agent nối lại và gửi đúng phần chưa xác nhận (hai ca mất phản hồi ở mục 4 của kế hoạch).
- [x] Không dùng đường phát trạng thái kết nối (cho phép mất tin) để xác nhận lô.
- [x] KT-05 chạy hai lần với cùng tệp trạng thái: bus có đúng các bản ghi đã gửi, lần hai gửi tiếp từ số sau mốc, không gửi lại phần đã `Ack`.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/02-ghi-lo-len-redpanda-truoc-khi-ack`, merge `9b485e5` vào `phase2/integration`. Lượt sửa cuối merge `2669743`.

Bằng chứng theo tiêu chí:

1. Compose tạo `agent.events.raw` (72 giờ, 1 partition) mỗi lần dựng; tự tạo topic vẫn tắt. `scripts/lab-smoke.sh` kiểm topic và số envelope.
2. `RawUplinkBatch` có `queue_epoch`, `hostname` (khối 06.4 khớp qua `make proto-sync`). `TestBrokerTimeoutKeepsReservationAndResendSplitsByFirstReceivedInfo` đọc lại từ Redpanda thật hai envelope 44 và 45–50, key `agent_id`, byte và thứ tự phần tử giữ nguyên.
3. Ghi `acks=all` ngoài giao dịch PostgreSQL, chỉ `CommitUplink` khi mọi phần đã được xác nhận: `TestPartialBusWriteKeepsCursorAndResendDuplicatesWrittenPart` (mốc giữ nguyên, bản sao cùng ID, nhóm, tên Máy, giờ nhận).
4. Adapter ghi bus thay được trong Gateway: `TestGatewayCrashAfterBrokerAckResendKeepsFirstReceivedInfo`, `TestReplacedSessionCannotAckAfterBrokerAck` dừng trước và sau khi broker nhận, rồi đọc key và envelope từ Redpanda thật.
5. Broker hết hạn: `RETRY_LATER` kèm thời gian chờ, chỗ giữ còn nguyên (`TestBrokerTimeoutKeepsReservationAndResendSplitsByFirstReceivedInfo`). Mất phản hồi `CommitUplink`: `TestLostCommitReplyClosesSessionAndAgentSendsOnlyUnconfirmed`, `TestPlanLostAckResendsOnlyUnconfirmed`.
6. Gateway ghi lô bằng `KafkaBusWriter` (producer đồng bộ `acks=all`), tách khỏi `StatusPublisher` của tin trạng thái kết nối (cho phép mất tin).
7. `TestKT05BatchesAreOnRawTopicBeforeAck` chạy KT-05 hai lần cùng tệp trạng thái: bus có đúng các bản ghi đã gửi, lần hai gửi tiếp sau mốc 3, không gửi lại phần đã `Ack`.

Lượt sửa cuối: `ec2cffd` gọn đường nhận; không đổi hành vi kiểm ở đây.

Lệch khỏi ticket: không có.

Việc còn mở: hạn ghi bus mặc định 5 giây (`EDR_AGENT_GATEWAY_BUS_WRITE_TIMEOUT`) là đề xuất, mới ghi ở chú thích code, chưa có trong tài liệu. Số partition và cấu hình topic theo bản nháp (06.4 việc mở 9).
