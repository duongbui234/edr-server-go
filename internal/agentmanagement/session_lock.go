package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// lockedSession là một phiên đã xác nhận còn hiện hành, trong lúc giao dịch của
// bên gọi giữ khoá Agent.
type lockedSession struct {
	agentID, sessionID uuid.UUID
	now                time.Time // Giờ PostgreSQL sau khi giữ khoá.
}

// lockCurrentSession khoá Agent rồi kiểm cặp ref là phiên hiện hành do Gateway
// gatewayID giữ, với chứng chỉ còn hiệu lực. Dùng chung cho đường bí mật mã gỡ
// và đường lấy lệnh, để hai đường không lệch nhau về việc ai được nhận dữ liệu.
//
// Tham số:
//   - tx:        giao dịch của bên gọi; giữ khoá Agent tới commit hoặc rollback,
//     nên phiên không bị thay hay thu hồi trong lúc đó.
//   - ref:       cặp Agent và phiên Gateway lấy từ ngữ cảnh stream.
//   - gatewayID: ID tiến trình Gateway.
//
// Trả lỗi gRPC có reason khi phiên không dùng được:
//   - INVALID_ARGUMENT INVALID_REQUEST: ID sai dạng;
//   - PERMISSION_DENIED UNENROLLED: bản cài đã kết thúc. Xét trước thu hồi và phiên
//     bị thay, sau bước kiểm phiên có thật và thuộc Gateway này;
//   - PERMISSION_DENIED SESSION_CLOSED: không có phiên, phiên đã đóng, không có hồ sơ
//     Agent, hoặc chứng chỉ ngoài thời hạn. Hai ca sau không phải bằng chứng bản cài
//     đã kết thúc: Agent nối lại và nghe NOT_RECOGNIZED (LLD 9.7 mục 3.3, 8.2);
//   - PERMISSION_DENIED FORBIDDEN: phiên thuộc Gateway khác;
//   - PERMISSION_DENIED CERT_REVOKED, REPLACED: chứng chỉ đã thu hồi, phiên đã bị thay.
//
// Lỗi database trả nguyên, không có mã gRPC; bên gọi ghi log và trả UNAVAILABLE.
func lockCurrentSession(ctx context.Context, tx *sql.Tx, ref *am.SessionRef, gatewayID string) (lockedSession, error) {
	agentID, agentErr := uuid.Parse(ref.GetAgentId())
	sessionID, sessionErr := uuid.Parse(ref.GetSessionId())
	if agentErr != nil || sessionErr != nil || agentID == uuid.Nil || sessionID == uuid.Nil ||
		!agentpresencecontract.ValidGatewayInstanceID(gatewayID) {
		return lockedSession{}, sessionError(codes.InvalidArgument, agentmanagementcontract.InvalidRequest)
	}
	session := lockedSession{agentID: agentID, sessionID: sessionID}
	var live bool
	err := tx.QueryRowContext(ctx, `
		SELECT lifecycle IN ('active', 'lost') FROM agent WHERE agent_id = $1 FOR NO KEY UPDATE`, agentID).Scan(&live)
	if errors.Is(err, sql.ErrNoRows) {
		return session, sessionError(codes.PermissionDenied, "SESSION_CLOSED")
	}
	if err != nil {
		return session, fmt.Errorf("khoá Agent: %w", err)
	}
	var current, revoked bool
	var ended sql.NullString
	var owner, instance string
	var notBefore, notAfter time.Time
	// Cùng khoá Agent được dùng khi mở phiên, thu hồi hay áp dụng báo ngắt.
	err = tx.QueryRowContext(ctx, `
		SELECT s.gateway_service, s.gateway_instance_id, s.is_current, s.ended_reason,
		       c.revoked_at IS NOT NULL, c.not_before, c.not_after, clock_timestamp()
		FROM agent_session s JOIN agent_certificate c ON c.serial_hex = s.certificate_serial_hex AND c.agent_id = s.agent_id
		WHERE s.agent_id = $1 AND s.session_id = $2`, agentID, sessionID).
		Scan(&owner, &instance, &current, &ended, &revoked, &notBefore, &notAfter, &session.now)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return session, sessionError(codes.PermissionDenied, "SESSION_CLOSED")
	case err != nil:
		return session, fmt.Errorf("đọc phiên: %w", err)
	case owner != mtls.AgentGateway || instance != gatewayID:
		return session, sessionError(codes.PermissionDenied, "FORBIDDEN")
	case !live:
		return session, sessionError(codes.PermissionDenied, "UNENROLLED")
	case revoked:
		return session, sessionError(codes.PermissionDenied, "CERT_REVOKED")
	case ended.String == "replaced":
		return session, sessionError(codes.PermissionDenied, "REPLACED")
	case !current || ended.Valid || session.now.Before(notBefore) || !session.now.Before(notAfter):
		return session, sessionError(codes.PermissionDenied, "SESSION_CLOSED")
	}
	return session, nil
}

// sessionError trả lỗi gRPC có reason cấu trúc, để Gateway biết phiên đã bị
// thay, đóng hay thu hồi mà không đọc thông điệp chữ.
func sessionError(code codes.Code, reason string) error {
	return rpcerr.New(code, agentmanagementcontract.Domain, reason, "phiên Agent không dùng được")
}
