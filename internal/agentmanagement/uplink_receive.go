package agentmanagement

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// uplinkCall là phần chung đã kiểm khuôn dạng của ReserveUplink và
// CommitUplink (06.1 "Trình tự ghi lô" bước 2 và 4), và phần định danh của
// DeclareGap (khoảng số và fingerprint để trống, lockUplink không dùng).
type uplinkCall struct {
	gatewayID    string        // Tiến trình Gateway gọi; phải là chủ của phiên.
	agentID      uuid.UUID     // Agent từ chứng chỉ mTLS mà Gateway đã xác thực.
	sessionID    uuid.UUID     // Phiên OpenSession cấp cho stream đang nhận lô.
	epoch        []byte        // queue_epoch của Hello, 16 byte.
	stream       uplink.Stream // Luồng của lô, một trong uplinkcontract.ReceiveStreams.
	first, last  int64         // Khoảng số của lô, first ≥ 1, last không tràn.
	fingerprints [][]byte      // Fingerprint 32 byte của số first + i.
}

// uplinkLock là trạng thái đọc được dưới khoá của một lần giữ chỗ hay xác nhận.
type uplinkLock struct {
	groupID  uuid.UUID // Nhóm hiện tại của Agent, chụp vào hàng giữ chỗ mới.
	hostname string    // Tên Máy đã cắt khoảng trắng; "" là "Chưa biết" (Q41).
	now      time.Time // clock_timestamp() sau khi khoá Agent; giờ nhận của hàng mới.
	acked    int64     // Mốc hiện tại của luồng.
}

// pendingRecord là một hàng agent_receive_pending của khoảng đang xét.
type pendingRecord struct {
	fingerprint []byte    // Fingerprint đã giữ chỗ.
	groupID     uuid.UUID // Nhóm lúc giữ chỗ lần đầu.
	hostname    string    // Tên Máy lúc giữ chỗ lần đầu.
	receivedAt  time.Time // Giờ nhận lần đầu.
}

// ReserveUplink giữ chỗ phần chưa xác nhận của một lô trước khi Gateway ghi
// bus (06.1 "Trình tự ghi lô" bước 2). Mọi kiểm và ghi nằm trong một giao
// dịch giữ khoá theo thứ tự của 06.1: Agent, phiên và chứng chỉ, epoch, mốc.
//
// Tham số:
//   - ctx: hạn chờ do Gateway đặt.
//   - req: phiên và Gateway từ stream; epoch từ Hello; luồng, số đầu và
//     fingerprint từng phần tử do Gateway tính từ lô.
//
// Trả đúng một kết quả: received khi số cuối không vượt mốc (không ghi gì);
// expected_seq khi lô bắt đầu sau mốc + 1; conflict_seq khi một số đang giữ
// chỗ đổi nội dung (rollback); reservation với các khoảng cùng nhóm, tên Máy
// và giờ nhận khi đã giữ chỗ. Lỗi: INVALID_ARGUMENT khi yêu cầu sai khuôn
// dạng; PERMISSION_DENIED với UplinkErrorReason của phiên; FAILED_PRECONDITION
// RESERVATION_MISMATCH khi epoch không còn là hàng đợi của mốc;
// FAILED_PRECONDITION RECEIVE_HELD khi phần chưa xác nhận giao phạm vi chặn
// sau khôi phục (Q50, không ghi gì); UNAVAILABLE khi database lỗi.
func (s *service) ReserveUplink(ctx context.Context, req *am.ReserveUplinkRequest) (*am.ReserveUplinkResponse, error) {
	call, err := parseUplinkCall(req.GetGatewayInstanceId(), req.GetSession(), req.GetQueueEpoch(),
		req.GetStream(), req.GetFirstSeq(), req.GetFingerprints())
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, uplinkUnavailable(ctx, s)
	}
	defer func() { _ = tx.Rollback() }()
	lock, err := s.lockUplink(ctx, tx, call)
	if err != nil {
		return nil, err
	}
	// Lô đã nhận trọn: trả mốc để Gateway Ack mà không ghi bus. So trước khi
	// tính lock.acked + 1, để mốc MaxInt64 không bị cộng tràn.
	if call.last <= lock.acked {
		return &am.ReserveUplinkResponse{Result: &am.ReserveUplinkResponse_Received{
			Received: &uplink.Cursor{Stream: call.stream, AckedSeq: lock.acked},
		}}, nil
	}
	// Phạm vi chặn sau khôi phục (Q50 bước 2): kiểm toàn bộ phần chưa xác
	// nhận, trước SEQ_GAP và trước khi thêm chỗ giữ nào.
	if err := s.checkReceiveHold(ctx, tx, call.agentID, call.stream, call.epoch, max(call.first, lock.acked+1), call.last); err != nil {
		return nil, err
	}
	if call.first > lock.acked+1 {
		// Thiếu các số giữa mốc và lô: Agent gửi lại từ mốc + 1.
		return &am.ReserveUplinkResponse{Result: &am.ReserveUplinkResponse_ExpectedSeq{ExpectedSeq: lock.acked + 1}}, nil
	}
	// Bỏ tiền tố đã xác nhận: chỉ giữ chỗ từ mốc + 1 tới số cuối.
	from := max(call.first, lock.acked+1)
	held, err := readPending(ctx, tx, call, from)
	if err != nil {
		return nil, uplinkUnavailable(ctx, s)
	}
	// Kiểm toàn bộ số đang giữ trước khi thêm hàng nào, để SEQ_CONFLICT không
	// để lại chỗ giữ một phần. Duyệt tăng dần nên trả số nhỏ nhất bị đổi.
	for seq := from; seq <= call.last; seq++ {
		if record, ok := held[seq]; ok && !bytes.Equal(record.fingerprint, call.fingerprint(seq)) {
			return &am.ReserveUplinkResponse{Result: &am.ReserveUplinkResponse_ConflictSeq{ConflictSeq: seq}}, nil
		}
	}
	// Hàng mới chụp cùng một giờ nhận, cắt về mili giây để giá trị trả qua
	// received_at_unix_ms khớp đúng giá trị lưu khi gom khoảng.
	receivedAt := lock.now.Truncate(time.Millisecond)
	var seqs []int64
	var prints [][]byte
	for seq := from; seq <= call.last; seq++ {
		if _, ok := held[seq]; ok {
			continue
		}
		seqs = append(seqs, seq)
		prints = append(prints, call.fingerprint(seq))
		held[seq] = pendingRecord{fingerprint: call.fingerprint(seq), groupID: lock.groupID, hostname: lock.hostname, receivedAt: receivedAt}
	}
	if len(seqs) > 0 {
		// Một câu lệnh cho cả lô: unnest ghép số và fingerprint theo vị trí.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO agent_receive_pending
			  (agent_id, stream, queue_epoch, record_seq, fingerprint, group_id, hostname, received_at)
			SELECT $1, $2, $3, r.seq, r.fingerprint, $6, $7, $8
			FROM unnest($4::bigint[], $5::bytea[]) AS r(seq, fingerprint)`,
			call.agentID, int32(call.stream), call.epoch, seqs, prints, lock.groupID, lock.hostname, receivedAt); err != nil {
			return nil, uplinkUnavailable(ctx, s)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, uplinkUnavailable(ctx, s)
	}
	return &am.ReserveUplinkResponse{Result: &am.ReserveUplinkResponse_Reservation{
		Reservation: &am.UplinkReservation{Runs: uplinkRuns(held, from, call.last)},
	}}, nil
}

// CommitUplink xác nhận phần Gateway đã ghi bus đủ (06.1 "Trình tự ghi lô"
// bước 4): kiểm lại phiên, epoch, luồng, khoảng nối tiếp và từng fingerprint
// dưới cùng thứ tự khoá với ReserveUplink, rồi dời mốc và xoá đúng các hàng
// giữ chỗ đã xác nhận trong cùng giao dịch.
//
// Tham số:
//   - ctx: hạn chờ do Gateway đặt.
//   - req: như ReserveUplink; first_seq là số đầu của phần đã ghi bus, không
//     vượt mốc + 1.
//
// Trả mốc sau commit. Số cuối không vượt mốc thì trả mốc hiện tại, không đổi
// gì. Lỗi: INVALID_ARGUMENT khi sai khuôn dạng; PERMISSION_DENIED với lý do
// phiên (phiên cũ nhận REPLACED); FAILED_PRECONDITION RESERVATION_MISMATCH khi
// epoch, khoảng nối tiếp hay fingerprint không khớp phần đã giữ (mốc giữ
// nguyên); FAILED_PRECONDITION RECEIVE_HELD khi phần chưa xác nhận giao phạm
// vi chặn sau khôi phục (mốc giữ nguyên); UNAVAILABLE khi database lỗi.
func (s *service) CommitUplink(ctx context.Context, req *am.CommitUplinkRequest) (*am.CommitUplinkResponse, error) {
	call, err := parseUplinkCall(req.GetGatewayInstanceId(), req.GetSession(), req.GetQueueEpoch(),
		req.GetStream(), req.GetFirstSeq(), req.GetFingerprints())
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, uplinkUnavailable(ctx, s)
	}
	defer func() { _ = tx.Rollback() }()
	lock, err := s.lockUplink(ctx, tx, call)
	if err != nil {
		return nil, err
	}
	out := &am.CommitUplinkResponse{Received: &uplink.Cursor{Stream: call.stream, AckedSeq: lock.acked}}
	if call.last <= lock.acked {
		// Phần này đã được xác nhận (ví dụ bởi lần commit trước): không có gì
		// để dời, cũng không còn hàng giữ chỗ để so.
		return out, nil
	}
	if call.first > lock.acked+1 {
		return nil, mismatch("phần xác nhận không nối tiếp mốc")
	}
	from := lock.acked + 1
	// Kiểm lại phạm vi chặn trước khi dời mốc (Q50 bước 2): chỗ giữ có thể có
	// từ trước khi lập phạm vi, như bản sao mang chỗ giữ cũ.
	if err := s.checkReceiveHold(ctx, tx, call.agentID, call.stream, call.epoch, from, call.last); err != nil {
		return nil, err
	}
	held, err := readPending(ctx, tx, call, from)
	if err != nil {
		return nil, uplinkUnavailable(ctx, s)
	}
	var lastReceived time.Time
	for seq := from; seq <= call.last; seq++ {
		record, ok := held[seq]
		if !ok || !bytes.Equal(record.fingerprint, call.fingerprint(seq)) {
			return nil, mismatch("phần xác nhận không khớp chỗ đã giữ")
		}
		lastReceived = maxTime(lastReceived, record.receivedAt)
	}
	// Chỉ lô sự kiện cập nhật giờ nhận sự kiện cuối, lấy từ giờ đã giữ chỗ
	// chứ không phải giờ thử lại. GREATEST bỏ qua NULL của mốc chưa có sự kiện.
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_receive_cursor
		SET acked_seq = $3,
		    last_event_received_at = CASE WHEN $4 THEN GREATEST(last_event_received_at, $5::timestamptz)
		                                  ELSE last_event_received_at END
		WHERE agent_id = $1 AND stream = $2`,
		call.agentID, int32(call.stream), call.last, rawcontract.IsEventStream(call.stream), lastReceived); err != nil {
		return nil, uplinkUnavailable(ctx, s)
	}
	// Xoá đúng các số vừa xác nhận; chỗ giữ sau call.last (của lô lớn hơn
	// đang chờ) còn nguyên.
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM agent_receive_pending
		WHERE agent_id = $1 AND stream = $2 AND queue_epoch = $3 AND record_seq BETWEEN $4 AND $5`,
		call.agentID, int32(call.stream), call.epoch, from, call.last); err != nil {
		return nil, uplinkUnavailable(ctx, s)
	}
	if err := tx.Commit(); err != nil {
		return nil, uplinkUnavailable(ctx, s)
	}
	out.Received.AckedSeq = call.last
	return out, nil
}

// parseUplinkCall kiểm khuôn dạng chung của ReserveUplink và CommitUplink
// trước khi mở giao dịch.
//
// Tham số: các trường cùng tên của request (xem 06.11, ReserveUplinkRequest).
//
// Trả lời gọi đã kiểm; INVALID_ARGUMENT INVALID_REQUEST khi ID sai, epoch
// không đủ 16 byte, luồng không có mốc, khoảng số sai hay tràn, hoặc một
// fingerprint không đủ 32 byte.
func parseUplinkCall(gatewayID string, ref *am.SessionRef, epoch []byte, stream uplink.Stream, first int64, fingerprints [][]byte) (uplinkCall, error) {
	call, err := parseUplinkSession(gatewayID, ref, epoch, stream)
	if err != nil {
		return uplinkCall{}, err
	}
	// count − 1 ≤ MaxInt64 − first_seq (06.1 "Khi hết số"), kiểm trước khi cộng.
	if first < 1 || len(fingerprints) == 0 || int64(len(fingerprints)-1) > math.MaxInt64-first {
		return uplinkCall{}, invalidUplinkRequest()
	}
	for _, fp := range fingerprints {
		if len(fp) != uplinkcontract.FingerprintBytes {
			return uplinkCall{}, invalidUplinkRequest()
		}
	}
	call.first, call.last, call.fingerprints = first, first+int64(len(fingerprints)-1), fingerprints
	return call, nil
}

// parseUplinkSession kiểm phần định danh chung của ReserveUplink,
// CommitUplink và DeclareGap trước khi mở giao dịch: Gateway gọi, cặp Agent
// và phiên, epoch, luồng.
//
// Tham số: các trường cùng tên của request (xem 06.11, ReserveUplinkRequest).
//
// Trả lời gọi chưa có khoảng số (first, last, fingerprints để trống, phía
// gọi điền); INVALID_ARGUMENT INVALID_REQUEST khi ID sai, epoch không đủ 16
// byte hoặc luồng không có mốc.
func parseUplinkSession(gatewayID string, ref *am.SessionRef, epoch []byte, stream uplink.Stream) (uplinkCall, error) {
	agentID, agentErr := uuid.Parse(ref.GetAgentId())
	sessionID, sessionErr := uuid.Parse(ref.GetSessionId())
	if agentErr != nil || sessionErr != nil || agentID == uuid.Nil || sessionID == uuid.Nil ||
		!agentpresencecontract.ValidGatewayInstanceID(gatewayID) || len(epoch) != uplinkcontract.QueueEpochBytes {
		return uplinkCall{}, invalidUplinkRequest()
	}
	known := false
	for _, s := range uplinkcontract.ReceiveStreams {
		known = known || s == stream
	}
	if !known {
		return uplinkCall{}, invalidUplinkRequest()
	}
	return uplinkCall{gatewayID: gatewayID, agentID: agentID, sessionID: sessionID, epoch: epoch, stream: stream}, nil
}

// invalidUplinkRequest trả INVALID_ARGUMENT INVALID_REQUEST: Gateway gửi yêu
// cầu trái hợp đồng (Gateway đã kiểm khuôn dạng lô hay GapNotice trước khi
// gọi), không phải lỗi của Agent. Gateway xếp lỗi này vào loại vĩnh viễn
// (agentmanagementcontract.UplinkContractViolation): đóng phiên, không trả
// RETRY_LATER.
//
// Trả lỗi gRPC INVALID_ARGUMENT kèm ErrorInfo{InvalidRequest, Domain}.
func invalidUplinkRequest() error {
	return rpcerr.New(codes.InvalidArgument, agentmanagementcontract.Domain, agentmanagementcontract.InvalidRequest, "yêu cầu giữ chỗ sai khuôn dạng")
}

// fingerprint trả fingerprint của số seq trong khoảng của lời gọi.
func (c uplinkCall) fingerprint(seq int64) []byte {
	return c.fingerprints[seq-c.first]
}

// lockUplink giữ khoá theo thứ tự của 06.1 ("Thứ tự khoá"): hàng agent, phiên
// cùng chứng chỉ, các hàng epoch của Agent, rồi mốc của luồng. OpenSession,
// thu hồi, gửi mã gỡ và báo ngắt cũng khoá hàng agent trước, nên phiên mới
// thay phiên này không chen được giữa lúc kiểm phiên và lúc ghi.
//
// Hàng agent_receive_pending không bị khoá hàng: mọi lần ghi chúng đều giữ khoá
// mốc của cùng luồng trước, nên khoá mốc đã tuần tự hoá chúng (runtime chỉ có
// quyền SELECT, INSERT, DELETE trên bảng này).
//
// Tham số:
//   - ctx:  hạn chờ của RPC.
//   - tx:   giao dịch của RPC; giữ khoá tới commit hoặc rollback.
//   - call: lời gọi đã kiểm khuôn dạng.
//
// Trả nhóm, tên Máy, giờ database và mốc của luồng; lỗi UplinkErrorReason khi
// phiên không còn quyền ghi hoặc epoch không còn là hàng đợi của mốc;
// UNAVAILABLE khi database lỗi. Lý do của phiên theo đúng thứ tự và ý nghĩa của
// lockCurrentSession: UNENROLLED chỉ khi bản cài đã kết thúc.
func (s *service) lockUplink(ctx context.Context, tx *sql.Tx, call uplinkCall) (uplinkLock, error) {
	var lock uplinkLock
	var live bool
	err := tx.QueryRowContext(ctx, `
		SELECT lifecycle IN ('active', 'lost'), group_id, hostname
		FROM agent WHERE agent_id = $1 FOR NO KEY UPDATE`, call.agentID).
		Scan(&live, &lock.groupID, &lock.hostname)
	if errors.Is(err, sql.ErrNoRows) {
		return lock, sessionDenied(am.UplinkErrorReason_UPLINK_ERROR_REASON_SESSION_CLOSED)
	}
	if err != nil {
		return lock, uplinkUnavailable(ctx, s)
	}
	// Tên rỗng hoặc chỉ có khoảng trắng thành "" (Q41); cùng tập ký tự của
	// CHECK trên agent_receive_pending.hostname.
	lock.hostname = strings.TrimSpace(lock.hostname)

	var current, revoked bool
	var ended sql.NullString
	var owner, instance string
	var notBefore, notAfter time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT s.gateway_service, s.gateway_instance_id, s.is_current, s.ended_reason,
		       c.revoked_at IS NOT NULL, c.not_before, c.not_after, clock_timestamp()
		FROM agent_session s JOIN agent_certificate c ON c.serial_hex = s.certificate_serial_hex AND c.agent_id = s.agent_id
		WHERE s.agent_id = $1 AND s.session_id = $2`, call.agentID, call.sessionID).
		Scan(&owner, &instance, &current, &ended, &revoked, &notBefore, &notAfter, &lock.now)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return lock, sessionDenied(am.UplinkErrorReason_UPLINK_ERROR_REASON_SESSION_CLOSED)
	case err != nil:
		return lock, uplinkUnavailable(ctx, s)
	case owner != mtls.AgentGateway || instance != call.gatewayID:
		return lock, sessionDenied(am.UplinkErrorReason_UPLINK_ERROR_REASON_FORBIDDEN)
	case !live:
		return lock, sessionDenied(am.UplinkErrorReason_UPLINK_ERROR_REASON_UNENROLLED)
	case revoked:
		return lock, sessionDenied(am.UplinkErrorReason_UPLINK_ERROR_REASON_CERT_REVOKED)
	case ended.String == "replaced":
		// Phiên mới đã thay phiên này giữa lúc giữ chỗ và lúc xác nhận: mốc
		// không được dời từ phiên cũ.
		return lock, sessionDenied(am.UplinkErrorReason_UPLINK_ERROR_REASON_REPLACED)
	case !current || ended.Valid || lock.now.Before(notBefore) || !lock.now.Before(notAfter):
		return lock, sessionDenied(am.UplinkErrorReason_UPLINK_ERROR_REASON_SESSION_CLOSED)
	}

	// Khoá mọi hàng epoch của Agent theo thứ tự chung, rồi kiểm epoch của lời
	// gọi vẫn là hàng đợi hiện hành.
	states, err := lockEpochStates(ctx, tx, call.agentID)
	if err != nil {
		return lock, uplinkUnavailable(ctx, s)
	}
	// parseUplinkCall đã kiểm epoch đủ 16 byte.
	epochCurrentNow := states[queueEpoch(call.epoch)] == epochCurrent
	var cursorEpoch []byte
	err = tx.QueryRowContext(ctx, `
		SELECT queue_epoch, acked_seq FROM agent_receive_cursor
		WHERE agent_id = $1 AND stream = $2 FOR UPDATE`, call.agentID, int32(call.stream)).
		Scan(&cursorEpoch, &lock.acked)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// OpenSession tạo mốc cho cả năm luồng trước khi cấp phiên.
		return lock, mismatch("luồng chưa có mốc")
	case err != nil:
		return lock, uplinkUnavailable(ctx, s)
	case !epochCurrentNow || !bytes.Equal(cursorEpoch, call.epoch):
		return lock, mismatch("epoch không còn là hàng đợi của mốc")
	}
	return lock, nil
}

// readPending đọc các hàng giữ chỗ của luồng và epoch từ from tới call.last.
// Phía gọi đã giữ khoá mốc của luồng (lockUplink).
//
// Tham số:
//   - ctx:  hạn chờ của RPC.
//   - tx:   giao dịch đang giữ khoá.
//   - call: lời gọi đã kiểm.
//   - from: số nhỏ nhất cần đọc, mốc + 1 hoặc số đầu của lô.
//
// Trả map số → hàng; lỗi database.
func readPending(ctx context.Context, tx *sql.Tx, call uplinkCall, from int64) (map[int64]pendingRecord, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT record_seq, fingerprint, group_id, hostname, received_at
		FROM agent_receive_pending
		WHERE agent_id = $1 AND stream = $2 AND queue_epoch = $3 AND record_seq BETWEEN $4 AND $5
		ORDER BY record_seq`, call.agentID, int32(call.stream), call.epoch, from, call.last)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	held := map[int64]pendingRecord{}
	for rows.Next() {
		var seq int64
		var record pendingRecord
		if err := rows.Scan(&seq, &record.fingerprint, &record.groupID, &record.hostname, &record.receivedAt); err != nil {
			return nil, err
		}
		held[seq] = record
	}
	return held, rows.Err()
}

// uplinkRuns gom các số từ from tới last thành khoảng liên tiếp có cùng nhóm,
// tên Máy và giờ nhận (06.1 bước 2; 06.4 mục 2: mỗi khoảng một envelope).
//
// Tham số:
//   - held: hàng giữ chỗ của mọi số trong khoảng, gồm cả hàng vừa thêm.
//   - from, last: khoảng cần trả.
//
// Trả các khoảng theo số tăng dần, nối tiếp nhau.
func uplinkRuns(held map[int64]pendingRecord, from, last int64) []*am.UplinkRun {
	var runs []*am.UplinkRun
	for seq := from; seq <= last; seq++ {
		record := held[seq]
		receivedAt := record.receivedAt.UnixMilli()
		if n := len(runs); n > 0 {
			prev := runs[n-1]
			if prev.GetGroupId() == record.groupID.String() && prev.GetHostname() == record.hostname &&
				prev.GetReceivedAtUnixMs() == receivedAt {
				prev.LastSeq = seq
				continue
			}
		}
		runs = append(runs, &am.UplinkRun{
			FirstSeq: seq,                     // Khoảng mới bắt đầu ở số này.
			LastSeq:  seq,                     // Vòng sau nới tới số cuối cùng thông tin.
			GroupId:  record.groupID.String(), // Nhóm lúc giữ chỗ lần đầu: ai được đọc sự kiện.
			Hostname: record.hostname,         // Tên Máy lúc giữ chỗ lần đầu.
			// Giờ giữ chỗ lần đầu: bản gửi lại mang cùng giờ nên event_id không đổi.
			ReceivedAtUnixMs: receivedAt,
		})
	}
	return runs
}

// maxTime trả giờ muộn hơn trong hai giờ; giờ zero là chưa có.
func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// sessionDenied trả PERMISSION_DENIED kèm lý do phiên của UplinkErrorReason.
func sessionDenied(reason am.UplinkErrorReason) error {
	return agentmanagementcontract.UplinkError(codes.PermissionDenied, reason, "phiên không còn quyền ghi tiến độ")
}

// mismatch trả FAILED_PRECONDITION RESERVATION_MISMATCH; mốc giữ nguyên.
//
// Tham số:
//   - msg: mô tả cho log, không chứa fingerprint.
func mismatch(msg string) error {
	return agentmanagementcontract.UplinkError(codes.FailedPrecondition,
		am.UplinkErrorReason_UPLINK_ERROR_REASON_RESERVATION_MISMATCH, msg)
}

// uplinkUnavailable báo lỗi vận hành đã lọc của đường nhận lô (database
// không trả lời, giao dịch lỗi); không in lỗi SQL vì có thể mang fingerprint
// hay tên Máy.
//
// Tham số:
//   - ctx: context của lời gọi RPC, để log mang trace.
//   - s:   service, lấy logger.
//
// Trả lỗi gRPC UNAVAILABLE kèm ErrorInfo{ServiceUnavailable, Domain}: lỗi
// tạm thời, Gateway trả RETRY_LATER (ReserveUplink) hoặc đóng phiên
// SERVER_UNAVAILABLE (CommitUplink, DeclareGap).
func uplinkUnavailable(ctx context.Context, s *service) error {
	s.opts.Log.ErrorContext(ctx, "tiến độ nhận tạm thời không sẵn sàng")
	return rpcerr.New(codes.Unavailable, agentmanagementcontract.Domain, agentmanagementcontract.ServiceUnavailable, "tiến độ nhận tạm thời không sẵn sàng")
}
