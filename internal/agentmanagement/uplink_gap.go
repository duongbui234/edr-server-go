package agentmanagement

import (
	"context"
	"math"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// DeclareGap ghi khoảng Agent đã bỏ (06.1 "Khai báo khoảng đã bỏ", bước 2):
// hàng đợi tại máy đầy nên Agent bỏ telemetry cũ nhất đã cấp số mà chưa
// nhận Ack, rồi gửi GapNotice để luồng không kẹt ở SEQ_GAP. Trong một giao
// dịch giữ khoá theo thứ tự của 06.1 (Agent, phiên và chứng chỉ, epoch, mốc),
// kiểm phiên, epoch, luồng, lý do và số lượng; ghi khoảng loại 1 gắn phiên;
// chỉ xoá chỗ giữ thuộc khoảng; đặt mốc bằng số cuối của khoảng. Không ghi
// bus và không đổi lần nhận sự kiện cuối (last_event_received_at): khoảng
// không phải sự kiện. Chỗ giữ bị xoá có thể đã lên bus ở lần gửi trước; bản
// đó vẫn được lưu và tra cứu bình thường.
//
// Tham số:
//   - ctx: hạn chờ do Gateway đặt.
//   - req: phiên và Gateway từ stream; epoch từ Hello; GapNotice Agent gửi,
//     Gateway đã kiểm luồng thuộc uplinkcontract.ReceiveStreams.
//
// Trả đúng một kết quả: received với mốc mới (bằng last_seq) khi đã ghi
// khoảng; expected_seq khi khai báo sai (không đổi gì): mốc + 1, hoặc 0 khi
// luồng đã hết số. Lỗi: INVALID_ARGUMENT khi yêu cầu sai khuôn dạng;
// PERMISSION_DENIED với UplinkErrorReason của phiên; FAILED_PRECONDITION
// RESERVATION_MISMATCH khi epoch không còn là hàng đợi của mốc;
// FAILED_PRECONDITION RECEIVE_HELD khi khoảng giao phạm vi chặn sau khôi phục
// (Q50, không ghi gì); UNAVAILABLE khi database lỗi (Gateway không biết giao
// dịch đã commit hay chưa).
func (s *service) DeclareGap(ctx context.Context, req *am.DeclareGapRequest) (*am.DeclareGapResponse, error) {
	gap := req.GetGap()
	call, err := parseUplinkSession(req.GetGatewayInstanceId(), req.GetSession(), req.GetQueueEpoch(), gap.GetStream())
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, uplinkUnavailable(ctx, s)
	}
	defer func() { _ = tx.Rollback() }()
	// lockUplink chỉ dùng Gateway, Agent, phiên, epoch và luồng của call.
	lock, err := s.lockUplink(ctx, tx, call)
	if err != nil {
		return nil, err
	}
	if expected, ok := checkGap(gap, lock.acked); !ok {
		// Khai báo sai không đổi gì; rollback qua defer (chưa ghi gì).
		return &am.DeclareGapResponse{Result: &am.DeclareGapResponse_ExpectedSeq{ExpectedSeq: expected}}, nil
	}
	first, last := gap.GetFirstSeq(), gap.GetLastSeq()
	// Phạm vi chặn sau khôi phục (Q50 bước 2): khoảng khai báo là toàn bộ
	// phần chưa xác nhận sẽ bị bỏ, kiểm trước khi xoá chỗ giữ hay dời mốc.
	if err := s.checkReceiveHold(ctx, tx, call.agentID, call.stream, call.epoch, first, last); err != nil {
		return nil, err
	}
	// Chỉ xoá chỗ giữ trong khoảng; chỗ giữ sau last_seq (lô dài hơn đang
	// chờ gửi lại) còn nguyên để lần gửi sau giữ nhóm, tên Máy và giờ nhận đầu.
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM agent_receive_pending
		WHERE agent_id = $1 AND stream = $2 AND queue_epoch = $3 AND record_seq BETWEEN $4 AND $5`,
		call.agentID, int32(call.stream), call.epoch, first, last); err != nil {
		return nil, uplinkUnavailable(ctx, s)
	}
	// Khoảng loại 1 mang số bản ghi và lý do Agent khai (CHECK của bảng đòi
	// agent_reason khác NULL đúng với kind = 1), gắn phiên đã khai để đối
	// chiếu log phiên. recorded_at lấy cùng giờ database đọc sau khi khoá
	// Agent, như khoảng loại 2 và 3 của OpenSession.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO agent_receive_gap
		  (agent_id, stream, queue_epoch, kind, first_seq, last_seq, dropped_records, agent_reason, session_id, recorded_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		call.agentID, int32(call.stream), call.epoch, int16(gapAgentDropped), first, last,
		last-first+1, int32(gap.GetReason()), call.sessionID, lock.now); err != nil {
		return nil, uplinkUnavailable(ctx, s)
	}
	// Chỉ dời mốc; last_event_received_at giữ nguyên vì không có sự kiện nào
	// được nhận (Console hiện "Lần nhận sự kiện cuối" từ cột này).
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_receive_cursor SET acked_seq = $3 WHERE agent_id = $1 AND stream = $2`,
		call.agentID, int32(call.stream), last); err != nil {
		return nil, uplinkUnavailable(ctx, s)
	}
	if err := tx.Commit(); err != nil {
		return nil, uplinkUnavailable(ctx, s)
	}
	return &am.DeclareGapResponse{Result: &am.DeclareGapResponse_Received{
		Received: &uplink.Cursor{Stream: call.stream, AckedSeq: last},
	}}, nil
}

// checkGap kiểm GapNotice với mốc hiện tại của luồng (06.1 "Khai báo khoảng
// đã bỏ" bước 1 và "Khi hết số"). Hàng đợi đầy thì Agent bỏ telemetry cũ
// nhất trước, nên khoảng đúng luôn bắt đầu ngay sau mốc và mọi số trong
// khoảng đều đã bị bỏ.
//
// Tham số:
//   - gap:   GapNotice Agent gửi.
//   - acked: mốc của luồng, đọc dưới khoá.
//
// Trả (0, true) khi hợp lệ: first_seq = mốc + 1, last_seq ≥ first_seq,
// dropped_records = last_seq − first_seq + 1 và lý do là QUEUE_FULL. Trả
// (số server chờ, false) khi sai: mốc + 1, hoặc 0 khi mốc là MaxInt64 vì
// không còn số kế tiếp.
func checkGap(gap *uplink.GapNotice, acked int64) (int64, bool) {
	// So trước khi cộng để mốc MaxInt64 không bị cộng tràn.
	if acked == math.MaxInt64 {
		return 0, false
	}
	next := acked + 1
	first, last := gap.GetFirstSeq(), gap.GetLastSeq()
	// first = next ≥ 1 nên last − first + 1 ≤ MaxInt64, không tràn; kiểm
	// first trước khi tính số lượng.
	if first != next || last < first || gap.GetReason() != uplink.GapReason_GAP_REASON_QUEUE_FULL {
		return next, false
	}
	// dropped_records là uint64; last − first + 1 ≥ 1 nên đổi kiểu an toàn.
	if gap.GetDroppedRecords() != uint64(last-first+1) { // #nosec G115 -- last ≥ first, hiệu dương
		return next, false
	}
	return 0, true
}
