package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

type uninstallDelivery struct {
	agentID, sessionID uuid.UUID
	version            int64          // Phiên bản nghiệp vụ của Agent, dùng cho báo cáo.
	keyVersion         sql.NullString // Tên khoá mã hoá ở Agent Management.
	encrypted          []byte
	offered            sql.NullInt64 // Phiên này đã được kiểm toán để gửi bản nào.
	storedAt, lostAt   sql.NullTime
	now                time.Time // Giờ Agent Management sau khi giữ khoá.
}

// GetUninstallSecret phục vụ Gateway đã qua kiểm mTLS. req lấy cặp phiên
// và Gateway từ ngữ cảnh stream. Trả metadata, chỉ kèm bí mật nếu đã
// kiểm toán offer và commit. Sai phiên/quyền hoặc lỗi ghi không trả bí mật.
func (s *service) GetUninstallSecret(ctx context.Context, req *am.GetUninstallSecretRequest) (*am.GetUninstallSecretResponse, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, uninstallUnavailable(ctx, s)
	}
	defer func() { _ = tx.Rollback() }()
	delivery, err := s.lockUninstallDelivery(ctx, tx, req.GetSession(), req.GetGatewayInstanceId())
	if err != nil {
		return nil, err
	}
	out := &am.GetUninstallSecretResponse{Session: &uplink.UninstallSecretSession{
		State:         uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING,
		SecretVersion: uint64(delivery.version), // #nosec G115 -- DB kiểm version > 0.
	}}
	switch {
	case delivery.lostAt.Valid:
		out.Session.State = uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_LOST
	case delivery.storedAt.Valid:
		out.Session.State = uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_ACKNOWLEDGED
	default:
		if !delivery.keyVersion.Valid {
			// Cấp bổ sung cho hồ sơ trước nâng cấp trên cùng Agent ID.
			encrypted, keyVersion, err := s.opts.UninstallSecrets.issue(delivery.agentID)
			if err != nil {
				return nil, uninstallUnavailable(ctx, s)
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE agent SET uninstall_secret_enc = $2, uninstall_secret_key_version = $3 WHERE agent_id = $1`,
				delivery.agentID, encrypted, keyVersion); err != nil {
				return nil, uninstallUnavailable(ctx, s)
			}
			delivery.encrypted, delivery.keyVersion = encrypted, sql.NullString{String: keyVersion, Valid: true}
		}
		value, err := s.opts.UninstallSecrets.open(delivery.agentID, delivery.keyVersion.String, delivery.encrypted)
		if err != nil {
			return nil, uninstallUnavailable(ctx, s)
		}
		// Đánh dấu đúng phiên và kiểm toán trước khi chuyển giá trị ra RPC.
		if _, err := tx.ExecContext(ctx, `
			UPDATE agent_session SET uninstall_secret_offered_version = $2 WHERE session_id = $1`,
			delivery.sessionID, delivery.version); err != nil {
			clear(value)
			return nil, uninstallUnavailable(ctx, s)
		}
		if err := s.opts.Audit.Write(ctx, tx, delivery.event("agent.uninstall_secret.offer")); err != nil {
			clear(value)
			return nil, uninstallUnavailable(ctx, s)
		}
		out.Secret = value
	}
	if err := tx.Commit(); err != nil {
		clear(out.Secret)
		return nil, uninstallUnavailable(ctx, s)
	}
	return out, nil
}

// ReportUninstallSecret ghi STORED hoặc LOST từ req của phiên hỗ trợ. Trả
// OK sau commit hoặc khi báo cáo đã ghi. Sai dạng, phiên, phiên bản hay
// báo mất trước xác nhận đều bị từ chối; lỗi ghi giữ nguyên trạng thái.
func (s *service) ReportUninstallSecret(ctx context.Context, req *am.ReportUninstallSecretRequest) (*am.ReportUninstallSecretResponse, error) {
	report := req.GetReport()
	version := report.GetSecretVersion()
	kind := report.GetKind()
	if version == 0 || version > math.MaxInt64 || kind != uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_STORED &&
		kind != uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_LOST {
		return nil, uninstallDeliveryError(codes.InvalidArgument, agentmanagementcontract.InvalidRequest)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, uninstallUnavailable(ctx, s)
	}
	defer func() { _ = tx.Rollback() }()
	delivery, err := s.lockUninstallDelivery(ctx, tx, req.GetSession(), req.GetGatewayInstanceId())
	if err != nil {
		return nil, err
	}
	out := &am.ReportUninstallSecretResponse{}
	if int64(version) != delivery.version { // #nosec G115 -- version đã được giới hạn.
		return nil, uninstallDeliveryError(codes.FailedPrecondition, "SECRET_VERSION_MISMATCH")
	}
	var action, update string
	switch kind {
	case uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_STORED:
		// STORED lặp không ghi đè thời điểm cũ, kể cả sau khi đã báo LOST.
		if delivery.storedAt.Valid {
			return out, nil
		}
		if !delivery.offered.Valid || delivery.offered.Int64 != delivery.version {
			return nil, uninstallDeliveryError(codes.FailedPrecondition, "SECRET_NOT_OFFERED")
		}
		action, update = "agent.uninstall_secret.stored", "UPDATE agent SET uninstall_secret_stored_at = $2 WHERE agent_id = $1"
	case uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_LOST:
		if delivery.lostAt.Valid {
			return out, nil
		}
		if !delivery.storedAt.Valid {
			return nil, uninstallDeliveryError(codes.FailedPrecondition, "SECRET_NOT_STORED")
		}
		action, update = "agent.uninstall_secret.lost", "UPDATE agent SET uninstall_secret_lost_at = $2 WHERE agent_id = $1"
	}
	if _, err := tx.ExecContext(ctx, update, delivery.agentID, delivery.now); err != nil {
		return nil, uninstallUnavailable(ctx, s)
	}
	if err := s.opts.Audit.Write(ctx, tx, delivery.event(action)); err != nil {
		return nil, uninstallUnavailable(ctx, s)
	}
	if err := tx.Commit(); err != nil {
		return nil, uninstallUnavailable(ctx, s)
	}
	return out, nil
}

// lockUninstallDelivery lấy khoá Agent trước khi đọc phiên ref thuộc
// gatewayID. tx giữ các khoá tới commit hoặc rollback. Trả trạng thái cấp
// phát hoặc lý do đã xác nhận khiến phiên không được cấp/báo cáo.
func (s *service) lockUninstallDelivery(ctx context.Context, tx *sql.Tx, ref *am.SessionRef, gatewayID string) (uninstallDelivery, error) {
	agentID, agentErr := uuid.Parse(ref.GetAgentId())
	sessionID, sessionErr := uuid.Parse(ref.GetSessionId())
	if agentErr != nil || sessionErr != nil || agentID == uuid.Nil || sessionID == uuid.Nil ||
		!agentpresencecontract.ValidGatewayInstanceID(gatewayID) {
		return uninstallDelivery{}, uninstallDeliveryError(codes.InvalidArgument, agentmanagementcontract.InvalidRequest)
	}
	d := uninstallDelivery{agentID: agentID, sessionID: sessionID}
	var live bool
	err := tx.QueryRowContext(ctx, `
		SELECT lifecycle IN ('active', 'lost'), uninstall_secret_version, uninstall_secret_enc,
		       uninstall_secret_key_version, uninstall_secret_stored_at, uninstall_secret_lost_at
		FROM agent WHERE agent_id = $1 FOR NO KEY UPDATE`, agentID).
		Scan(&live, &d.version, &d.encrypted, &d.keyVersion, &d.storedAt, &d.lostAt)
	if errors.Is(err, sql.ErrNoRows) {
		return d, uninstallDeliveryError(codes.PermissionDenied, "UNENROLLED")
	}
	if err != nil {
		return d, uninstallUnavailable(ctx, s)
	}
	var current, supports, revoked bool
	var ended sql.NullString
	var owner, instance string
	var notBefore, notAfter time.Time
	// Cùng khoá Agent được dùng khi mở phiên, thu hồi hay áp dụng báo ngắt.
	err = tx.QueryRowContext(ctx, `
		SELECT s.gateway_service, s.gateway_instance_id, s.is_current, s.ended_reason,
		       c.revoked_at IS NOT NULL, c.not_before, c.not_after, clock_timestamp(),
		       s.supports_uninstall_secret, s.uninstall_secret_offered_version
		FROM agent_session s JOIN agent_certificate c ON c.serial_hex = s.certificate_serial_hex AND c.agent_id = s.agent_id
		WHERE s.agent_id = $1 AND s.session_id = $2`, agentID, sessionID).
		Scan(&owner, &instance, &current, &ended, &revoked, &notBefore, &notAfter, &d.now, &supports, &d.offered)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return d, uninstallDeliveryError(codes.PermissionDenied, "SESSION_CLOSED")
	case err != nil:
		return d, uninstallUnavailable(ctx, s)
	case owner != mtls.AgentGateway || instance != gatewayID:
		return d, uninstallDeliveryError(codes.PermissionDenied, "FORBIDDEN")
	case revoked:
		return d, uninstallDeliveryError(codes.PermissionDenied, "CERT_REVOKED")
	case ended.String == "replaced":
		return d, uninstallDeliveryError(codes.PermissionDenied, "REPLACED")
	case !live || d.now.Before(notBefore) || !d.now.Before(notAfter):
		return d, uninstallDeliveryError(codes.PermissionDenied, "UNENROLLED")
	case !current || ended.Valid:
		return d, uninstallDeliveryError(codes.PermissionDenied, "SESSION_CLOSED")
	case !supports:
		return d, uninstallDeliveryError(codes.FailedPrecondition, "UNSUPPORTED")
	}
	return d, nil
}

// event tạo kiểm toán từ Agent đã kiểm, giờ DB và action cố định, không
// mang giá trị bí mật hay dữ liệu tự khai của frame.
func (d uninstallDelivery) event(action string) audit.Event {
	return audit.Event{
		OccurredAt: d.now, EventType: action, Action: action, ActorType: "agent",
		ActorID: d.agentID.String(), AgentID: d.agentID, ObjectType: "agent",
		ObjectID: d.agentID.String(), Outcome: "success", RequestID: uuid.New(),
	}
}

// uninstallDeliveryError trả reason cấu trúc để Gateway nhận biết được phiên
// đã bị thay hoặc thu hồi. Mã và reason đều do Agent Management chọn.
func uninstallDeliveryError(code codes.Code, reason string) error {
	return rpcerr.New(code, agentmanagementcontract.Domain, reason, "không xử lý được trạng thái mã gỡ")
}

// uninstallUnavailable báo lỗi vận hành đã lọc. Không in lỗi SQL vì lỗi
// PostgreSQL có thể mang các cột từ hàng cấp phát.
func uninstallUnavailable(ctx context.Context, s *service) error {
	s.opts.Log.ErrorContext(ctx, "đường cấp bí mật mã gỡ tạm thời không sẵn sàng")
	return uninstallDeliveryError(codes.Unavailable, agentmanagementcontract.ServiceUnavailable)
}
