package agentmanagement

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// OpenSession kiểm danh tính khi agent mở phiên (06.11, "Protobuf: Agent
// Gateway ↔ Agent Management"; 06.1 "Hợp đồng gửi và mở lại phiên"): chứng
// chỉ của kết nối là chứng chỉ Agent Management đã cấp cho đúng agent đó,
// chưa bị thu hồi, và agent chưa ở trạng thái kết thúc.
//
// Phase 0 chưa lưu phiên: session_id sinh mới mỗi lần, chưa thay phiên cũ hay
// phát hiện máy nhân bản (REPLACED, DUPLICATE_SESSION; việc 2.1).
//
// Tham số:
//   - ctx: hạn chờ do Gateway đặt.
//   - req: agent_id và số sê-ri lấy từ chứng chỉ đã xác thực; ID bản Gateway.
//
// Trả session_id và nhóm hiện tại của agent. Lỗi (ErrorInfo domain
// "agentmanagement.edr"):
//   - PERMISSION_DENIED CERT_REVOKED: chứng chỉ đã bị thu hồi;
//   - PERMISSION_DENIED UNENROLLED: không có agent hay chứng chỉ khớp (ví dụ
//     database được khôi phục về trước lúc đăng ký), hoặc agent đã kết thúc;
//   - INVALID_ARGUMENT: agent_id không phải UUID;
//   - INTERNAL: lỗi database; Gateway trả SERVER_UNAVAILABLE cho agent.
func (s *service) OpenSession(ctx context.Context, req *amv1.OpenSessionRequest) (*amv1.OpenSessionResponse, error) {
	agentID, err := uuid.Parse(req.GetAgentId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "agent_id không phải UUID")
	}
	var (
		live    bool
		groupID uuid.UUID
		revoked bool
	)
	// Chứng chỉ phải thuộc đúng agent: Gateway lấy cả hai từ cùng chứng chỉ,
	// nhưng kiểm lại ở đây để danh tính không phụ thuộc Gateway làm đúng.
	// live: agent còn hoạt động; cùng tập trạng thái với chỉ mục
	// agent_install_id_live của migration 00002 ('active', 'lost').
	err = s.db.QueryRowContext(ctx, `
		SELECT a.lifecycle IN ('active', 'lost'), a.group_id, c.revoked_at IS NOT NULL
		FROM agent a
		JOIN agent_certificate c ON c.agent_id = a.agent_id AND c.serial_hex = $2
		WHERE a.agent_id = $1`, agentID, req.GetCertificateSerialHex()).Scan(&live, &groupID, &revoked)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, agentmanagementcontract.OpenSessionError(codes.PermissionDenied,
			amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_UNENROLLED, "không có agent và chứng chỉ khớp")
	case err != nil:
		s.opts.Log.ErrorContext(ctx, "OpenSession lỗi", "err", err)
		return nil, status.Error(codes.Internal, "Agent Management không mở được phiên")
	case revoked:
		// Kiểm cả ở đây vì danh sách thu hồi của Gateway có thể chưa nạp kịp (06.11).
		return nil, agentmanagementcontract.OpenSessionError(codes.PermissionDenied,
			amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_CERT_REVOKED, "chứng chỉ đã bị thu hồi")
	case !live:
		return nil, agentmanagementcontract.OpenSessionError(codes.PermissionDenied,
			amv1.OpenSessionErrorReason_OPEN_SESSION_ERROR_REASON_UNENROLLED, "agent đã kết thúc")
	}
	sessionID, err := uuid.NewRandom()
	if err != nil {
		return nil, status.Error(codes.Internal, "không sinh được session_id")
	}
	return &amv1.OpenSessionResponse{SessionId: sessionID.String(), GroupId: groupID.String()}, nil
}
