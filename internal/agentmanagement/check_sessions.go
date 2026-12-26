package agentmanagement

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uninstallcodecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// CheckSessions đối chiếu các stream do chính tiến trình Gateway gọi RPC giữ.
// Chính sách mTLS chỉ nhận dịch vụ Agent Gateway. req mang ID tiến trình đã
// dùng lúc mở và tối đa 256 cặp riêng biệt. Một câu SQL đọc cùng ảnh chụp đã
// commit. Phiên còn hiện hành mà Agent có lệnh gửi được thì commands_waiting là
// true, có policy cần gửi thì policy_waiting là true, để bù cho thông báo
// agent.downlink bị mất (LLD 9.3 mục 3, 19). Mục policy Agent vừa báo lỗi với đúng
// bản này chỉ tính sau PolicyRetryFailed, để không bị gửi lại mỗi 60 giây.
//
// Kết quả của mỗi cặp xét vòng đời trước, thu hồi sau, như lockCurrentSession
// (LLD 9.7 mục 3.3). Không có hồ sơ hoặc chứng chỉ ngoài thời hạn là CLOSED: Agent
// nối lại và nghe NOT_RECOGNIZED ở OpenSession.
//
// uninstall_secret_waiting là true khi có bí mật mã gỡ chờ giao mà phiên này nhận
// được và chưa được giao đúng phiên bản đó trong SecretOfferRetry (LLD 9.7 mục 6.2
// bước 2). Máy đầy đĩa không lưu được mà cứ giao lại mỗi phút là 1.440 dòng kiểm
// toán một ngày.
//
// Trả INVALID_ARGUMENT cho lô sai, PERMISSION_DENIED nếu có cặp của Gateway
// khác, INTERNAL nếu không đọc được. Không trả kết quả một phần.
func (s *service) CheckSessions(ctx context.Context, req *am.CheckSessionsRequest) (*am.CheckSessionsResponse, error) {
	refs := req.GetSessions()
	instanceID := req.GetGatewayInstanceId()
	if !agentpresencecontract.ValidGatewayInstanceID(instanceID) || len(refs) == 0 || len(refs) > agentpresencecontract.BatchSize {
		return nil, status.Error(codes.InvalidArgument, "gateway_instance_id hoặc số cặp ngoài giới hạn")
	}
	agents, sessions := make([]string, 0, len(refs)), make([]string, 0, len(refs))
	seen := make(map[[2]uuid.UUID]struct{}, len(refs))
	for _, ref := range refs {
		agent, agentErr := uuid.Parse(ref.GetAgentId())
		session, sessionErr := uuid.Parse(ref.GetSessionId())
		if agentErr != nil || sessionErr != nil || agent == uuid.Nil || session == uuid.Nil {
			return nil, status.Error(codes.InvalidArgument, "cặp phiên sai dạng")
		}
		pair := [2]uuid.UUID{agent, session}
		if _, found := seen[pair]; found {
			return nil, status.Error(codes.InvalidArgument, "cặp phiên bị lặp")
		}
		seen[pair] = struct{}{}
		agents = append(agents, agent.String())
		sessions = append(sessions, session.String())
	}

	// Ghép cả hai ID để cặp không tồn tại không làm lộ chủ của session_id.
	// Offline do quá hạn quan sát không tham gia phép kiểm hiệu lực này.
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.session_id IS NULL OR (s.gateway_service = $4 AND s.gateway_instance_id = $5),
		       COALESCE(a.lifecycle NOT IN ('active', 'lost'), false),
		       c.revoked_at IS NOT NULL, COALESCE(s.ended_reason = 'replaced', false),
		       COALESCE(s.is_current AND s.ended_at IS NULL AND c.agent_id = s.agent_id
		         AND statement_timestamp() >= c.not_before AND statement_timestamp() < c.not_after, false),
		       EXISTS (SELECT 1 FROM agent_command cmd WHERE cmd.agent_id = a.agent_id AND `+sendableCommand+`),
		       EXISTS (SELECT 1 FROM agent a`+policyTargets+` WHERE a.agent_id = s.agent_id AND `+policyOutdated+`
		               AND (ap.failed_digest IS DISTINCT FROM pt.digest OR ap.reported_at <= statement_timestamp() - make_interval(secs => $6))),
		       EXISTS (SELECT 1 FROM agent_secret_rotation sr WHERE sr.agent_id = s.agent_id AND s.supports_uninstall_secret AND s.uninstall_code_version >= $7
		               AND (s.uninstall_secret_offered_version IS DISTINCT FROM sr.secret_version OR s.uninstall_secret_offered_at IS NULL
		                    OR s.uninstall_secret_offered_at <= statement_timestamp() - make_interval(secs => $8)))
		FROM unnest($2::uuid[], $3::uuid[]) WITH ORDINALITY AS r(agent_id, session_id, position)
		LEFT JOIN agent_session s ON s.agent_id = r.agent_id AND s.session_id = r.session_id
		LEFT JOIN agent a ON a.agent_id = s.agent_id
		LEFT JOIN agent_certificate c ON c.serial_hex = s.certificate_serial_hex
		ORDER BY r.position`, s.opts.PresenceNow(), agents, sessions, mtls.AgentGateway, instanceID,
		agentmanagementcontract.PolicyRetryFailed.Seconds(), uninstallcodecontract.Version, agentmanagementcontract.SecretOfferRetry.Seconds())
	if err != nil {
		return nil, s.checkSessionsError(ctx, err)
	}
	defer func() { _ = rows.Close() }()
	checks := make([]*am.SessionCheck, 0, len(refs))
	for rows.Next() {
		var owned, ended, revoked, replaced, current, waiting, policyDue, secretDue bool
		if err := rows.Scan(&owned, &ended, &revoked, &replaced, &current, &waiting, &policyDue, &secretDue); err != nil {
			return nil, s.checkSessionsError(ctx, err)
		}
		if !owned {
			return nil, status.Error(codes.PermissionDenied, "cặp phiên thuộc Gateway khác")
		}
		standing := am.SessionStanding_SESSION_STANDING_CLOSED
		switch {
		case ended:
			standing = am.SessionStanding_SESSION_STANDING_UNENROLLED
		case revoked:
			standing = am.SessionStanding_SESSION_STANDING_CERT_REVOKED
		case replaced:
			standing = am.SessionStanding_SESSION_STANDING_REPLACED
		case current:
			standing = am.SessionStanding_SESSION_STANDING_CURRENT
		}
		checks = append(checks, &am.SessionCheck{
			Session:  refs[len(checks)], // Cặp nguyên văn từ yêu cầu.
			Standing: standing,          // Gateway đóng stream khi khác CURRENT.
			// Phiên đã hết hiệu lực không được lấy lệnh hay policy, nên không báo có.
			CommandsWaiting: waiting && standing == am.SessionStanding_SESSION_STANDING_CURRENT,
			PolicyWaiting:   policyDue && standing == am.SessionStanding_SESSION_STANDING_CURRENT,
			// Gateway gọi GetUninstallSecret rồi giao bí mật giữa phiên.
			UninstallSecretWaiting: secretDue && standing == am.SessionStanding_SESSION_STANDING_CURRENT,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, s.checkSessionsError(ctx, err)
	}
	return &am.CheckSessionsResponse{Checks: checks}, nil
}

// checkSessionsError ghi lỗi đọc nội bộ, còn Gateway chỉ nhận mã lỗi của RPC.
func (s *service) checkSessionsError(ctx context.Context, err error) error {
	s.opts.Log.ErrorContext(ctx, "đọc hiệu lực phiên Agent", "err", err)
	return status.Error(codes.Internal, "Agent Management không đối chiếu được phiên")
}
