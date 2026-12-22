# 01: Agent Management sở hữu mốc nhận

**What to build:** Chuyển quyền quyết định mốc nhận từ Agent Gateway sang Agent Management theo [ADR 0010](../../../docs/adr/0010-agent-management-so-huu-moc-nhan.md). KT-05 mở phiên, gửi lô và nhận `Ack` như Phase 1, nhưng mốc trong `HelloResult` và `Ack` do Agent Management quyết định trong cùng giao dịch kiểm phiên. Mỗi bản ghi chưa xác nhận được giữ chỗ kèm fingerprint, nhóm, tên Máy và giờ nhận lần đầu. Ticket này chưa ghi bus (ticket 02). Xem [spec Phase 2](../spec.md), nhu cầu 2, 4, 12, 56; Q2, Q3, Q11, Q14, Q41; [06.1](../../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) mục “Tiến độ nhận PostgreSQL” và “Trình tự ghi lô”.

**Blocked by:** None (can start immediately)

**Status:** resolved

**Trước khi bắt đầu:** ghi xác nhận duyệt bộ LLD Phase 2 vào mục Further Notes của spec (04.3 mục 18).

- [x] Thêm vào hợp đồng nội bộ: `OpenSession` nhận epoch và mốc Agent báo từng luồng, trả mốc từng luồng; RPC mới `ReserveUplink` và `CommitUplink`, theo bảng “Thay đổi hợp đồng Phase 2 chờ duyệt” của 06.1. Chỉ thêm trường và giá trị mới. Sinh lại mã và cập nhật khối proto trong LLD cùng lúc để `make proto-sync` khớp.
- [x] Migration của Agent Management tạo bảng epoch, mốc và giữ chỗ theo DDL 06.1, giữ đủ chú thích, cấp quyền cho role runtime. Gateway thôi dùng bảng mốc của mình; giữ bảng cũ trong đợt nâng cấp đầu (Q14).
- [x] Gateway tính fingerprint SHA-256 trên phiên bản payload (uint32 big-endian) nối byte gốc từng phần tử. Unit test cố định giá trị cho fixture KT-05.
- [x] `ReserveUplink` khoá theo thứ tự của 06.1, kiểm phiên hiện hành, bỏ tiền tố đã xác nhận, trả mốc khi lô đã nhận trọn và `SEQ_GAP` kèm số cần nhận khi thiếu. Hàng mới chụp nhóm, tên Máy (chuỗi rỗng khi trống hoặc toàn khoảng trắng) và một giờ nhận chung. Trả các khoảng liên tiếp cùng nhóm, tên Máy và giờ nhận.
- [x] `CommitUplink` kiểm lại phiên, epoch, luồng, khoảng nối tiếp và từng fingerprint, dời mốc và xoá đúng phần đã xác nhận trong cùng giao dịch. Chỉ lô sự kiện mới cập nhật lần nhận sự kiện cuối. Gateway trả `Ack` sau commit.
- [x] Hai Gateway: B thay A giữa giữ chỗ và xác nhận thì A nhận `REPLACED`, mốc không tiến từ phiên A. Giữ 42–44, xác nhận 43, đổi nhóm và tên Máy, gửi lại 43–50: kết quả `ReserveUplink` cho 44 mang thông tin cũ, 45–50 mang thông tin mới.
- [x] Các ca đổi epoch, mốc lùi và hàng đợi đã nghỉ thuộc ticket 03. Tới lúc đó giữ hành vi Phase 1 với các ca này và ghi rõ trong test.
- [x] Nâng cấp Phase 1 lên 2 (Q14): dừng mọi Gateway cũ, sao lưu, chép mốc sang Agent Management, đối chiếu từng Agent, luồng, epoch và mốc trước khi mở Gateway mới. Chạy lại không ghi đè mốc đã tiến; khác dữ liệu thì dừng và giữ bản gốc. Không cấp quyền đọc chéo database (ADR 0002, ADR 0009). `make lab-upgrade` thêm ca Phase 1 lên 2 có dữ liệu, kể cả ngắt giữa chừng rồi chạy lại.
- [x] Test KT-05, restart và smoke test đối chiếu `HelloResult` thay cho đọc mốc trực tiếp. `make check` xanh.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/01-agent-management-so-huu-moc-nhan`, merge `718fefb` vào `phase2/integration`. Lượt sửa cuối sau code review (`phase2/final-review-fixes`) merge `2669743`.

Bằng chứng theo tiêu chí:

1. `OpenSession` nhận `queue_epoch` và mốc Agent báo, trả mốc từng luồng; RPC `ReserveUplink`, `CommitUplink` và enum `UplinkErrorReason` trong `agent_management.proto`. Khối proto ở 06.11 khớp qua `make proto-sync` (chạy trong `make proto`). Tên trường và số enum theo bản nháp.
2. Migration Agent Management `00014` tạo bảng epoch, mốc, giữ chỗ theo DDL 06.1, có chú thích và quyền cho role runtime (thêm `GRANT UPDATE (state, retired_at)` để khoá hàng; 06.1 không có câu GRANT nên không lệch). Gateway không còn mở database: migration Gateway `00003` thu quyền runtime, bảng mốc cũ giữ lại (Q14).
3. `TestKT05ElementFingerprints`, `TestFingerprintDependsOnPayloadVersion` (`uplinkcontract`), `TestKT05RecordsMatchFingerprintFixture` (`agentsim`).
4. `TestReservationKeepsFirstReceivedInfo`, `TestReservationBlankHostname` (rỗng và toàn khoảng trắng), `TestReserveUplinkGapConflictAndMismatch` (`SEQ_GAP` kèm số cần nhận).
5. `TestAckedCursorIsOwnedByAgentManagement`, `TestCommitRecordsLastEventTimeForEventStreams` (chỉ lô sự kiện cập nhật lần nhận sự kiện cuối). Gateway trả `Ack` sau commit: `TestKT05BatchesAreOnRawTopicBeforeAck`.
6. `TestReplacedSessionCannotCommit` và, qua Gateway thật sau ticket 02, `TestReplacedSessionCannotAckAfterBrokerAck`. Ca 42–50: `TestReservationKeepsFirstReceivedInfo`, đọc lại từ Redpanda ở `TestBrokerTimeoutKeepsReservationAndResendSplitsByFirstReceivedInfo`.
7. Ticket 01 giữ hành vi Phase 1 cho đổi epoch (rollback, `PROTOCOL_ERROR`). Ticket 03 (merge `2824e18`) đã thay bằng đối chiếu đầy đủ, nên tiêu chí tạm này đã xong.
8. Lệnh export ở Gateway, import ở Agent Management, `scripts/receive-cursor-transfer.sh`; import dừng khi mốc ở Agent Management thấp hơn mốc chép; không có quyền đọc chéo database. `TestPhase1ReceiveCursorUpgrade`; `scripts/lab-upgrade-phase1.sh` có ca ngắt giữa chừng rồi chạy lại. `make lab-upgrade` 43 kiểm đạt ở `make check` lượt 3 của ticket 20 (`d98a90a`).
9. Test KT-05, restart (`TestAgentSimResendsOnlyUnackedRecordsAfterRestart`) và `scripts/lab-smoke.sh` đối chiếu `HelloResult`, không đọc bảng mốc. `make check` xanh toàn bộ ở `d98a90a`.

Lượt sửa cuối: `ec2cffd` phân loại lỗi vĩnh viễn của Agent Management trên đường nhận. `make check` đầy đủ của đầu `2669743` chạy trên CI GitHub (PR #1).

Lệch khỏi ticket: không có.

Việc còn mở: tên trường, số enum (06.1 việc mở 15) và cách tính fingerprint (06.1 việc mở 13) vẫn là bản nháp, chưa chốt.
