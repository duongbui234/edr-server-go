package agentmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// unenrollAuditDetails là audit_events.details của agent.unenroll (LLD 9.7 mục 9). Lần bị từ chối không có phần này.
type unenrollAuditDetails struct {
	MachineID         string `json:"machine_id"`         // Máy của bản cài, vì đối tượng của bản ghi là bản cài.
	Reason            string `json:"reason"`             // Lời Administrator nhập, đã kiểm; là văn bản thường.
	CancelledCommands int    `json:"cancelled_commands"` // Số lệnh Chờ gửi bị huỷ theo; mỗi lệnh có dòng kiểm toán riêng.
	ClosedRequests    int64  `json:"closed_requests"`    // Số yêu cầu cài lại bị đóng theo (Đ4).
}

// UnenrollAgent ngừng quản lý một bản cài ngay ở server, dù Máy đang bật hay tắt (LLD 9.7 mục 3.2, ADR 0015). Từ lúc commit
// bản cài không mở phiên và không gửi dữ liệu được nữa, còn Máy cài lại thì không phải chờ duyệt. Bản cài đã huỷ từ trước
// thì trả lại đúng lần huỷ đó với existing = true, không ghi gì thêm.
//
// Lỗi:
//   - PERMISSION_DENIED FORBIDDEN: không phải Administrator, hoặc nhóm hiện tại của bản cài ngoài phạm vi;
//   - INVALID_ARGUMENT INVALID_REQUEST: ID sai dạng, lý do trống, quá 500 ký tự hoặc không phải một dòng;
//   - NOT_FOUND: không có bản cài này trên Máy này;
//   - FAILED_PRECONDITION AGENT_ENDED kèm ended_reason: bản cài đã gỡ, đã bị thay thế, hoặc đã huỷ mà hồ sơ của lần huỷ đã mất;
//   - UNAVAILABLE: kho hoặc kiểm toán không ghi được.
//
// Mọi trường hợp lỗi đều không đổi gì. Lần bị từ chối có dòng kiểm toán thất bại, trừ khi actor sai khuôn: lúc đó không
// biết ai đã gọi.
func (s *lifecycleService) UnenrollAgent(ctx context.Context, req *am.UnenrollAgentRequest) (*am.UnenrollAgentResponse, error) {
	scope, event, err := authorizeAgentActor(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	target, targetErr := parseLifecycleTarget(req.GetMachineId(), req.GetAgentId())
	event = operationEvent(event, contract.AuditUnenroll, "agent", "")
	if targetErr == nil {
		event.ObjectID = target.agentID.String()
	} else if id, err := parseMachineID(req.GetAgentId()); err == nil {
		event.ObjectID = id.String() // Chỉ Machine ID sai: bản ghi vẫn nói được người gọi nhắm vào bản cài nào.
	}
	reason, reasonOK := contract.CleanLifecycleReason(req.GetReason())
	switch {
	case !slices.Contains(lifecycleWriters, req.GetActor().GetRole()):
		return nil, s.refuse(ctx, event, adminForbidden())
	case targetErr != nil:
		return nil, s.refuse(ctx, event, targetErr)
	case !reasonOK:
		return nil, s.refuse(ctx, event, adminInvalid())
	}
	out, refusal, err := s.unenroll(ctx, scope, event, req.GetActor().GetUsername(), target, reason)
	if err != nil {
		return nil, s.unavailable(ctx, "huỷ đăng ký", err)
	}
	if refusal != nil {
		return nil, s.refuse(ctx, event, refusal)
	}
	return out, nil
}

// unenroll chạy giao dịch huỷ đăng ký, khoá theo thứ tự Máy, bản cài, yêu cầu cài lại, chứng chỉ, lệnh (LLD 9.3 mục 4.3).
// Sau commit mới phát thông báo; phát hỏng thì Gateway vẫn thấy ở lần hỏi danh sách thu hồi 10 giây một lần.
//
// Tham số:
//   - scope:    phạm vi nhóm của người gọi, so với nhóm hiện tại của chính bản cài.
//   - event:    bản ghi kiểm toán thành công, còn thiếu giờ và details.
//   - username: tên đăng nhập, lưu cùng lần huỷ để trang không phải hỏi Identity & Access.
//   - target:   Máy và bản cài đã kiểm khuôn dạng.
//   - reason:   lý do đã kiểm bằng CleanLifecycleReason.
//
// Trả lần huỷ có hiệu lực; refusal khác nil khi không huỷ được; err khi kho hoặc kiểm toán lỗi. Hai trường hợp sau không có
// gì được ghi.
func (s *lifecycleService) unenroll(ctx context.Context, scope adminScope, event audit.Event, username string, target lifecycleTarget, reason string) (out *am.UnenrollAgentResponse, refusal, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	groupID, lifecycle, now, err := lockInstallation(ctx, tx, target)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, adminNotFound(), nil
	case err != nil:
		return nil, nil, fmt.Errorf("khoá bản cài: %w", err)
	case !scope.contains(groupID):
		return nil, adminForbidden(), nil
	}
	switch lifecycle {
	case "active", "lost":
	case "unenrolled":
		// Hai người cùng bấm, hoặc bấm lại vì mất phản hồi.
		out, err := readUnenrollment(ctx, tx, target.agentID)
		if err != nil || out.GetUnenrollment() != nil {
			return out, nil, err
		}
		// Lùi migration 00027 rồi nâng lại làm mất hồ sơ mà vòng đời còn nguyên: không còn gì để trả, nhưng cũng không phải lỗi.
		fallthrough
	default: // replaced hoặc uninstalled: đã kết thúc theo cách khác.
		return nil, rpcerr.NewMetadata(codes.FailedPrecondition, contract.Domain, contract.AgentEnded, "Bản cài đã kết thúc.",
			map[string]string{contract.EndedReasonKey: lifecycle}), nil
	}

	if _, err := tx.ExecContext(ctx, `UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = $1`, target.agentID); err != nil {
		return nil, nil, fmt.Errorf("ghi vòng đời: %w", err)
	}
	closed, err := closePendingEnrollments(ctx, tx, target.machineID, target.agentID, now)
	if err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO agent_unenrollment (agent_id, unenrolled_at, reason, unenrolled_by, unenrolled_by_name, closed_requests)
		VALUES ($1, $2, $3, $4, $5, $6)`, target.agentID, now, reason, event.ActorID, username, closed); err != nil {
		return nil, nil, fmt.Errorf("ghi lần huỷ đăng ký: %w", err)
	}
	// Chứng chỉ đã thu hồi khẩn cấp từ trước thì không đổi, và lần thu hồi cũ giữ nguyên lý do.
	if _, err := revokeAgentCertificates(ctx, tx, target.agentID, "", now); err != nil {
		return nil, nil, err
	}
	ended, err := endAgentCommands(ctx, tx, target.agentID, contract.CommandReasonAgentUnenrolled, now)
	if err != nil {
		return nil, nil, err
	}
	event.OccurredAt = now
	if event.Details, err = json.Marshal(unenrollAuditDetails{
		MachineID: target.machineID.String(), Reason: reason, CancelledCommands: len(ended.cancelled), ClosedRequests: closed,
	}); err != nil {
		return nil, nil, fmt.Errorf("đóng gói bằng chứng kiểm toán: %w", err)
	}
	if err := s.audit.Write(ctx, tx, event); err != nil {
		return nil, nil, err
	}
	if err := ended.audit(ctx, tx, s.audit, event); err != nil {
		return nil, nil, err
	}
	if err := enqueueAgentAlert(ctx, tx, alertcontract.KindAgentUnenrolled, target.machineID, target.agentID, now); err != nil {
		return nil, nil, fmt.Errorf("lưu cảnh báo huỷ đăng ký: %w", err)
	}
	// Đọc lại dòng vừa ghi, để lần đầu và mọi lần gọi lại trả cùng một giờ theo độ chính xác của PostgreSQL.
	if out, err = readUnenrollment(ctx, tx, target.agentID); err != nil {
		return nil, nil, err
	}
	out.Existing = false
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit huỷ đăng ký: %w", err)
	}
	ended.count(s.metrics)
	publishAgentDownlink(ctx, s.downlink, s.log, target.agentID, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_CERTIFICATE_REVOKED)
	return out, nil, nil
}

// readUnenrollment đọc lần huỷ đăng ký đã lưu của agentID trong tx và trả nó dưới dạng existing; unenrollment vắng khi không có
// hồ sơ. Trả lỗi khi PostgreSQL lỗi.
func readUnenrollment(ctx context.Context, tx *sql.Tx, agentID uuid.UUID) (*am.UnenrollAgentResponse, error) {
	out := &am.UnenrollAgentResponse{Existing: true}
	var record am.AgentUnenrollment
	var at time.Time
	err := tx.QueryRowContext(ctx, `
		SELECT unenrolled_at, unenrolled_by_name, reason, closed_requests FROM agent_unenrollment WHERE agent_id = $1`, agentID).
		Scan(&at, &record.UnenrolledByName, &record.Reason, &out.ClosedRequests)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, fmt.Errorf("đọc lần huỷ đăng ký: %w", err)
	}
	record.UnenrolledAt = timestamppb.New(at)
	out.Unenrollment = &record
	return out, nil
}

// closePendingEnrollments đóng mọi yêu cầu cài lại đang chờ duyệt để thay bản cài agentID của Máy machineID: bản cài đó vừa
// kết thúc nên không còn gì để thay, và lần cài sau vào thẳng. Bản cài đang chờ nghe APPROVAL_STALE ở lần hỏi kế tiếp.
//
// Bên gọi đã khoá Máy trong tx, nên không có yêu cầu nào được tạo xen vào. now là giờ kết thúc, để yêu cầu đã quá hạn thành
// hết hạn chứ không thành lỗi thời.
//
// Trả số yêu cầu vừa đóng, gồm cả yêu cầu đã quá hạn; lỗi khi PostgreSQL lỗi.
func closePendingEnrollments(ctx context.Context, tx *sql.Tx, machineID, agentID uuid.UUID, now time.Time) (int64, error) {
	// Có machine_id để dùng chỉ mục enrollment_request_machine_page.
	res, err := tx.ExecContext(ctx, `
		UPDATE enrollment_request SET status = CASE WHEN expires_at <= $3 THEN 'expired' ELSE 'stale' END, decided_at = $3
		WHERE machine_id = $1 AND target_agent_id = $2 AND status = 'pending'`, machineID, agentID, now)
	if err != nil {
		return 0, fmt.Errorf("đóng yêu cầu cài lại: %w", err)
	}
	closed, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("đếm yêu cầu cài lại vừa đóng: %w", err)
	}
	return closed, nil
}
