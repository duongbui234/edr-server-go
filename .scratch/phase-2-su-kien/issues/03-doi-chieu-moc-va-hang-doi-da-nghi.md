# 03: Đối chiếu mốc khi mở phiên và từ chối hàng đợi đã nghỉ

**What to build:** Khi mở phiên, Agent Management đối chiếu mốc từng luồng với epoch và mốc Agent báo, ghi khoảng mất loại 2 và 3, và từ chối hàng đợi đã nghỉ. Xem [spec Phase 2](../spec.md), nhu cầu 18–21, 26; Q6, Q13, Q49; 06.1 “Mở phiên và đối chiếu mốc”; bảng tình huống ở việc 2.4 của kế hoạch.

**Blocked by:** [01 · Agent Management sở hữu mốc nhận](01-agent-management-so-huu-moc-nhan.md)

**Status:** resolved

- [x] Bảng khoảng mất theo DDL 06.1: ba loại, khoảng nào cũng gắn phiên. Bảng epoch lưu mọi epoch đã thấy; đổi epoch nghỉ epoch cũ trong cùng giao dịch, mỗi Agent tối đa một epoch hiện hành.
- [x] Đủ các hàng của bảng mở phiên: chưa có hàng tiến độ với N = 0 và N > 0; epoch khác, kể cả mốc cũ bằng MaxInt64 (không tạo khoảng rỗng); cùng epoch với N cao hơn; cùng epoch với N không cao hơn. Mỗi ca kiểm `HelloResult` và khoảng đã ghi qua interface của Agent Management.
- [x] `Hello` mang epoch đã nghỉ: rollback, không đổi phiên, mốc, chỗ giữ hay khoảng. Gateway gửi `SessionClosed` với lý do mới `QUEUE_EPOCH_RETIRED`; Agent cũ chưa biết giá trị này xử lý như lý do không xác định.
- [x] Simulator nhận `QUEUE_EPOCH_RETIRED` thì không gửi lại hàng đợi đó: tạo hàng đợi mới, đánh số từ 1, ghi log số bản ghi bỏ lại và nối lại theo lịch Q34.
- [x] Ca ảnh đĩa: hàng đợi A với mốc 43 rồi 30, gửi lại sau khi Agent đã dùng B và Máy đã đổi nhóm. Không có chỗ giữ mới cho A, 31–43 không được ghi lại lên bus, simulator gửi tiếp bằng hàng đợi mới.
- [x] Agent tạo lại hàng đợi: envelope của bản ghi số 1 mới mang epoch mới, nên định danh khác bản ghi cũ cùng số.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/03-doi-chieu-moc-va-hang-doi-da-nghi`, merge `2824e18` vào `phase2/integration`. Lượt sửa cuối merge `2669743`.

Bằng chứng theo tiêu chí:

1. Migration Agent Management `00015_khoang_mat.sql` tạo bảng khoảng mất theo DDL 06.1: ba loại, mọi khoảng gắn phiên. Bảng epoch lưu mọi epoch đã thấy; đổi epoch nghỉ epoch cũ trong cùng giao dịch (`TestOpenSessionWithNewQueueEpoch`).
2. `TestOpenSessionWithoutCursorTakesAgentCursor` (N = 0 và N > 0), `TestOpenSessionWithNewQueueEpoch` (kể cả mốc cũ MaxInt64, không tạo khoảng rỗng), `TestOpenSessionSameQueueEpoch` (N cao hơn và không cao hơn), `TestHelloResultAfterServerCursorWentBack`. Mỗi ca kiểm `HelloResult` và khoảng qua `GetMachine.receive_gaps`.
3. `TestOpenSessionRejectsRetiredQueueEpoch` (rollback, không đổi phiên, mốc, chỗ giữ, khoảng), `TestGatewayClosesSessionForRetiredOrMalformedHello` (`SessionClosed` lý do `QUEUE_EPOCH_RETIRED`). Giá trị enum mới; Agent cũ đọc thành giá trị chưa biết.
4. `TestDiskImageWithRetiredQueue`: simulator tạo hàng đợi mới, đánh số từ 1, ghi log số bản ghi bỏ lại rồi nối lại. `Connect` chờ bước đầu của Q34 (1 giây ±20%) rồi nối lại; lịch Q34 đầy đủ áp cho gửi lô từ ticket 04.
5. `TestDiskImageWithRetiredQueue`: không có chỗ giữ mới cho A, 31–43 không ghi lại lên bus (kiểm bus thêm ở ticket 04), simulator gửi tiếp bằng hàng đợi mới. Trên Compose: `make lab-events` ca 5.
6. Cùng test: envelope của bản ghi số 1 mới mang epoch mới.

Lượt sửa cuối: không đổi phần này.

Lệch khỏi ticket: không có.

Việc còn mở: cách EDR Agent thật phát hiện ảnh đĩa cũ và xử lý `QUEUE_EPOCH_RETIRED` (06.1 việc mở 16, kế hoạch việc mở 27); tên enum theo bản nháp (06.1 việc mở 15). Trần 50 khoảng mỗi bản cài trong `GetMachine` là đề xuất, ghi ở dòng thay đổi của 06.11.
