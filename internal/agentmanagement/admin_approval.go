package agentmanagement

import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// ApproveEnrollmentRequest cấp bản cài trong hồ sơ req thay đúng Agent
// Administrator vừa xem. Trả quyết định đã commit hoặc lỗi quyền, trạng
// thái/hạn hồ sơ, token hay hạ tầng. Lỗi hạ tầng huỷ mọi ghi trong tx.
//
// Máy được chuyển nhóm sau khi tạo hồ sơ thì lần duyệt đầu chỉ cập nhật hồ sơ và
// trả APPROVAL_GROUP_CHANGED, để người duyệt xem lại; lần sau chạy như thường
// (LLD 9.3 mục 22.4).
func (s *administrationService) ApproveEnrollmentRequest(ctx context.Context, req *am.ApproveEnrollmentRequestRequest) (*am.ApproveEnrollmentRequestResponse, error) {
	scope, event, err := authorizeAdmin(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	id, idErr := uuid.Parse(req.GetRequestId())
	expected, agentErr := uuid.Parse(req.GetExpectedAgentId())
	if idErr != nil || agentErr != nil || id == uuid.Nil || expected == uuid.Nil {
		return nil, adminInvalid()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, adminUnavailable()
	}
	defer func() { _ = tx.Rollback() }()
	record, err := lockAdminEnrollment(ctx, tx, id, scope)
	if err != nil {
		return nil, err
	}
	result := record.request
	if result.GetPrevious().GetAgentId() != expected.String() {
		return nil, adminEnrollmentConflict(contract.ApprovalStale)
	}
	switch result.GetStatus() {
	case "approved":
		return &am.ApproveEnrollmentRequestResponse{Request: result}, nil
	case "rejected":
		return nil, adminEnrollmentConflict(contract.ApprovalRejected)
	case "stale":
		return nil, adminEnrollmentConflict(contract.ApprovalStale)
	case "token_unusable":
		return nil, approvalTokenError(result.GetTokenFailureReason())
	case "expired":
		if result.GetDecidedAt() != nil {
			return nil, adminEnrollmentConflict(contract.ApprovalExpired)
		}
	case "pending":
	default:
		return nil, adminEnrollmentConflict(contract.ApprovalAlreadyDecided)
	}

	var now time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, adminUnavailable()
	}
	if !now.Before(result.GetExpiresAt().AsTime()) {
		return nil, s.expireApproval(ctx, tx, id, now)
	}

	// Agent hiện hành bị khoá trước khi lấy khoá token/chứng chỉ. Phiên mTLS
	// dùng cùng khoá Agent, nên không mở phiên sau khi đã đánh dấu thay thế.
	machineID := uuid.MustParse(result.GetMachineId())
	incoming := result.GetIncoming()
	in := checkedEnroll{
		installID: uuid.MustParse(incoming.GetInstallId()), // ID đã được kiểm lúc tạo hồ sơ.
		host: &enroll.HostInfo{
			Hostname:     incoming.GetHostname(),     // Tên bản cài đã lưu từ Enroll.
			OsVersion:    incoming.GetOsVersion(),    // Hệ điều hành bản cài tự khai.
			AgentVersion: incoming.GetAgentVersion(), // Phiên bản lúc đề nghị thay thế.
		},
	}
	var actualGroup uuid.UUID
	err = tx.QueryRowContext(ctx, `
		SELECT a.group_id, m.guid_key, r.public_key_sha256, r.public_key_der, t.token_hash
		FROM enrollment_request r
		JOIN agent a ON a.agent_id = r.target_agent_id AND a.machine_id = r.machine_id
		JOIN machine m ON m.machine_id = r.machine_id
		JOIN enrollment_token t ON t.token_id = r.token_id
		WHERE r.request_id = $1 AND a.lifecycle IN ('active','lost')
		FOR NO KEY UPDATE OF a`, id).
		Scan(&actualGroup, &in.host.MachineGuid, &in.pubHash, &in.pubDER, &in.tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, adminEnrollmentConflict(contract.ApprovalStale)
	}
	if err != nil {
		return nil, adminUnavailable()
	}
	token, tokenErr := lockEnrollmentToken(ctx, tx, in.tokenHash)
	if token.now.IsZero() {
		return nil, adminUnavailable()
	}
	if !scope.contains(actualGroup) || !scope.contains(token.group) {
		return nil, adminForbidden()
	}
	if !token.now.Before(result.GetExpiresAt().AsTime()) {
		return nil, s.expireApproval(ctx, tx, id, token.now)
	}
	if token.group.String() != incoming.GetGroup().GetGroupId() || token.id.String() != incoming.GetTokenId() {
		return nil, adminEnrollmentConflict(contract.ApprovalStale)
	}
	event.OccurredAt = token.now
	event = operationEvent(event, "enrollment_request.approve", "enrollment_request", id.String())
	if tokenErr != nil {
		reason := rpcerr.Reason(tokenErr)
		if !enrollcontract.IsTokenFailure(reason) || s.recordUnusableApproval(ctx, tx, id, event, reason) != nil {
			return nil, adminUnavailable()
		}
		return nil, approvalTokenError(reason)
	}
	// Xét sau token: token đã hỏng thì có xem lại nhóm cũng không duyệt được. So với nhóm đọc dưới khoá Agent, vì Máy có
	// thể vừa được chuyển trong lúc chờ khoá.
	if actualGroup != record.savedGroup {
		if _, err := tx.ExecContext(ctx, `UPDATE enrollment_request SET target_group_id = $2 WHERE request_id = $1`, id, actualGroup); err != nil || tx.Commit() != nil {
			return nil, adminUnavailable()
		}
		return nil, adminEnrollmentConflict(contract.ApprovalGroupChanged)
	}

	publicKey, err := x509.ParsePKIXPublicKey(in.pubDER)
	if err != nil {
		return nil, adminUnavailable()
	}
	var ok bool
	in.pub, ok = publicKey.(*ecdsa.PublicKey)
	if !ok {
		return nil, adminUnavailable()
	}
	agentID := uuid.New()
	ended, err := s.replaceEnrollmentAgent(ctx, tx, in, token, machineID, expected, agentID, id, event)
	if err != nil {
		return nil, adminUnavailable()
	}
	// Dùng cùng phép chiếu với lần đọc lại, kể cả nếu phiên trước vừa cập
	// nhật phiên bản Agent cũ trong lúc giao dịch chờ khoá.
	stored, err := readAdminEnrollment(tx.QueryRowContext(ctx, adminEnrollmentSelect+` WHERE r.request_id = $1`, id), scope)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, adminUnavailable()
	}
	ended.count(s.enrollment.opts.CommandMetrics)
	// Gợi ý Gateway kiểm chứng chỉ của bản cài cũ sau khi đã commit thu hồi.
	publishAgentDownlink(ctx, s.enrollment.opts.Downlink, s.enrollment.opts.Log, expected, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_CERTIFICATE_REVOKED)
	return &am.ApproveEnrollmentRequestResponse{Request: stored.request}, nil
}

// expireApproval ghi và commit hồ sơ đã hết hạn theo giờ DB. Lỗi ghi hoặc
// kiểm toán trả 503 để caller có thể thử lại cùng hồ sơ.
func (s *administrationService) expireApproval(ctx context.Context, tx *sql.Tx, id uuid.UUID, now time.Time) error {
	if expireEnrollmentRequest(ctx, tx, s.audit, id, now) != nil || tx.Commit() != nil {
		return adminUnavailable()
	}
	return adminEnrollmentConflict(contract.ApprovalExpired)
}

// recordUnusableApproval đóng hồ sơ theo reason token không dùng được,
// với cùng giờ và actor đã kiểm. Trả lỗi để rollback cả hồ sơ và kiểm toán.
func (s *administrationService) recordUnusableApproval(ctx context.Context, tx *sql.Tx, id uuid.UUID, event audit.Event, reason string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE enrollment_request SET status = 'token_unusable', decided_at = $2,
		    decided_by = $3, token_failure_reason = $4 WHERE request_id = $1`,
		id, event.OccurredAt, event.ActorID, reason)
	if err != nil {
		return err
	}
	event.Outcome, event.ReasonCode = "failure", reason
	if err := s.audit.Write(ctx, tx, event); err != nil {
		return err
	}
	return tx.Commit()
}

// approvalTokenError trả mã 409 cùng lý do đã lưu để người duyệt yêu cầu cài
// lại bằng token còn dùng được.
func approvalTokenError(reason string) error {
	return rpcerr.New(codes.FailedPrecondition, contract.Domain, reason, "Hãy đăng ký lại bằng token mới.")
}

// replaceEnrollmentAgent ghi quyết định trong tx đã khoá Máy, hồ sơ, Agent
// cũ và token. agentID do server cấp. event mang Administrator đã xác thực.
// Lệnh chưa xong của Agent cũ kết thúc cùng giao dịch và được trả về để đếm.
// Lỗi DB, ký, bí mật, kiểm toán hay outbox buộc caller rollback toàn bộ.
func (s *administrationService) replaceEnrollmentAgent(ctx context.Context, tx *sql.Tx, in checkedEnroll, token enrollToken, machineID, previousID, agentID, requestID uuid.UUID, event audit.Event) (endedCommands, error) {
	if _, err := tx.ExecContext(ctx, `SET CONSTRAINTS agent_replaced_by_fkey DEFERRED`); err != nil {
		return endedCommands{}, err
	}
	// Bản cũ rời chỉ mục Agent hiện hành trước lúc cấp bản mới. Khoá ngoại
	// ở trên kiểm rằng Agent mới thực sự tồn tại khi commit.
	if _, err := tx.ExecContext(ctx, `UPDATE agent SET lifecycle = 'replaced', replaced_by = $2 WHERE agent_id = $1`,
		previousID, agentID); err != nil {
		return endedCommands{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE enrollment_token SET used_count = used_count + 1 WHERE token_id = $1`, token.id); err != nil {
		return endedCommands{}, err
	}
	if _, err := s.enrollment.issueAgent(ctx, tx, in, token, machineID, agentID); err != nil {
		return endedCommands{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_session SET is_current = false,
		    ended_at = COALESCE(ended_at, $2), ended_reason = COALESCE(ended_reason, 'replaced')
		WHERE agent_id = $1 AND is_current`, previousID, token.now); err != nil {
		return endedCommands{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE enrollment_request SET status = 'approved', decided_at = $2, decided_by = $3, issued_agent_id = $4
		WHERE request_id = $1`, requestID, token.now, event.ActorID, agentID); err != nil {
		return endedCommands{}, err
	}
	// Khoá Máy bao phủ các ứng viên còn lại. Không lấy khoá install ID của
	// họ vì một lượt hỏi có thể giữ khoá đó trong lúc đang chờ khoá Máy.
	if _, err := tx.ExecContext(ctx, `
		UPDATE enrollment_request SET status = CASE WHEN expires_at <= $3 THEN 'expired' ELSE 'stale' END, decided_at = $3
		WHERE machine_id = $1 AND target_agent_id = $2 AND status = 'pending'`, machineID, previousID, token.now); err != nil {
		return endedCommands{}, err
	}
	if _, err := revokeAgentCertificates(ctx, tx, previousID, "", token.now); err != nil {
		return endedCommands{}, fmt.Errorf("thu hồi chứng chỉ Agent bị thay: %w", err)
	}
	ended, err := endAgentCommands(ctx, tx, previousID, contract.CommandReasonAgentReplaced, token.now)
	if err != nil {
		return endedCommands{}, err
	}
	if err := s.audit.Write(ctx, tx, event); err != nil {
		return endedCommands{}, err
	}
	if err := ended.audit(ctx, tx, s.audit, event); err != nil {
		return endedCommands{}, err
	}
	return ended, enqueueAgentAlert(ctx, tx, alertcontract.KindAgentReplaced, machineID, agentID, token.now)
}
