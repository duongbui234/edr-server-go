package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// EmergencyRevokeCertificate kiểm yêu cầu từ API Gateway đã xác thực mTLS.
// req chứa người gọi, Máy, Agent, chứng chỉ và lý do; thành công trả rỗng
// sau khi commit, kể cả khi chứng chỉ đã bị thu hồi. Lỗi từ chối được ghi riêng.
func (s *administrationService) EmergencyRevokeCertificate(ctx context.Context, req *am.EmergencyRevokeCertificateRequest) (*am.EmergencyRevokeCertificateResponse, error) {
	scope, event, err := authorizeAgentActor(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	serial, reason := req.GetSerialHex(), req.GetReason()
	event = operationEvent(event, contract.EmergencyRevokeAction, "certificate", "")
	if contract.ValidSerialHex(serial) {
		event.ObjectID = serial
	}
	if contract.ValidEmergencyRevokeReason(reason) {
		event.OperationReason = reason
	}
	machineID, machineErr := parseMachineID(req.GetMachineId())
	agentID, agentErr := parseMachineID(req.GetAgentId())
	switch {
	case req.GetActor().GetRole() != iam.RoleAdministrator:
		err = adminForbidden()
	case machineErr != nil || agentErr != nil || event.ObjectID == "" || event.OperationReason == "":
		err = adminInvalid()
	default:
		err = s.revokeWithEvidence(ctx, scope, event, machineID, agentID)
	}
	if err != nil {
		event.Outcome = "failure"
		event.ReasonCode = rpcerr.Reason(err)
		_ = s.audit.Record(ctx, s.db, event)
		return nil, err
	}
	return &am.EmergencyRevokeCertificateResponse{}, nil
}

// revokeWithEvidence kiểm nhóm của bản cài (agentID) trên Máy (machineID),
// dưới khoá nhất quán với mở phiên và duyệt thay thế. event chứa sê-ri và
// lý do đã xác thực. Trả lỗi quyền, không tìm thấy hoặc lỗi ghi đã khử chi tiết.
func (s *administrationService) revokeWithEvidence(ctx context.Context, scope adminScope, event audit.Event, machineID, agentID uuid.UUID) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return adminUnavailable()
	}
	defer func() { _ = tx.Rollback() }()
	var groupID uuid.UUID
	err = tx.QueryRowContext(ctx, `
		SELECT group_id FROM agent WHERE agent_id = $1 AND machine_id = $2
		FOR NO KEY UPDATE`, agentID, machineID).Scan(&groupID)
	if errors.Is(err, sql.ErrNoRows) {
		return adminNotFound()
	}
	if err != nil {
		return adminUnavailable()
	}
	if !scope.contains(groupID) {
		return adminForbidden()
	}

	var alreadyRevoked bool
	var now time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT revoked_at IS NOT NULL, clock_timestamp() FROM agent_certificate
		WHERE agent_id = $1 AND serial_hex = $2 FOR UPDATE`, agentID, event.ObjectID).
		Scan(&alreadyRevoked, &now)
	if errors.Is(err, sql.ErrNoRows) {
		return adminNotFound()
	}
	if err != nil {
		return adminUnavailable()
	}
	if alreadyRevoked {
		// Giữ bằng chứng và lý do của quyết định đã commit trước đó. Vẫn gọi hàm thu hồi để xoá bí mật mã gỡ đang chờ mà
		// Agent Management bản cũ để lại.
		if _, err := revokeAgentCertificates(ctx, tx, agentID, event.ObjectID, now); err != nil || tx.Commit() != nil {
			return adminUnavailable()
		}
		return nil
	}
	event.ID = uuid.New()
	event.OccurredAt = now.UTC().Truncate(time.Second) // Cùng độ chính xác ở audit và bằng chứng.
	if revoked, err := revokeAgentCertificates(ctx, tx, agentID, event.ObjectID, now); err != nil || len(revoked) != 1 {
		return adminUnavailable()
	}
	ended, err := endAgentCommands(ctx, tx, agentID, contract.CommandReasonCertificateRevoked, now)
	if err != nil {
		return adminUnavailable()
	}

	// Nếu audit lỗi, chỉ hoàn tác lần ghi audit. Khoá, thay đổi chứng chỉ và lệnh
	// đặt trước savepoint, chỉ được commit khi có bằng chứng dự phòng.
	if _, err := tx.ExecContext(ctx, "SAVEPOINT emergency_revocation_audit"); err != nil {
		return adminUnavailable()
	}
	if s.audit.Write(ctx, tx, event) == nil && ended.audit(ctx, tx, s.audit, event) == nil {
		if tx.Commit() != nil {
			return adminUnavailable()
		}
		ended.count(s.enrollment.opts.CommandMetrics)
		publishAgentDownlink(ctx, s.enrollment.opts.Downlink, s.enrollment.opts.Log, agentID, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_CERTIFICATE_REVOKED)
		return nil
	}
	if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT emergency_revocation_audit"); err != nil {
		s.reportRevocationEvidence(ctx, event.RequestID, false)
		return adminUnavailable()
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO emergency_revocation_evidence
		  (id, occurred_at, actor_id, actor_ip, machine_id, agent_id, serial_hex, reason, outcome, request_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		event.ID, event.OccurredAt, event.ActorID, event.ActorIP.Unmap().String(),
		machineID, agentID, event.ObjectID, event.OperationReason, event.Outcome, event.RequestID)
	if err != nil || tx.Commit() != nil {
		s.reportRevocationEvidence(ctx, event.RequestID, false)
		return adminUnavailable()
	}
	ended.count(s.enrollment.opts.CommandMetrics)
	s.reportRevocationEvidence(ctx, event.RequestID, true)
	publishAgentDownlink(ctx, s.enrollment.opts.Downlink, s.enrollment.opts.Log, agentID, am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_CERTIFICATE_REVOKED)
	return nil
}

// newRevocationEvidenceCounter tạo bộ đếm chỉ dùng hai giá trị result định
// trước. Run đăng ký counter này trên cổng metrics của Agent Management.
func newRevocationEvidenceCounter() *prometheus.CounterVec {
	return prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "edr_emergency_revocation_evidence_total",          // Đếm kết quả ghi sau khi đường audit lỗi.
		Help: "Emergency revocation fallback evidence outcomes.", // Báo cả lưu dự phòng thành công và rollback.
	}, []string{"result"})
}

// reportRevocationEvidence báo khả năng giữ bằng chứng của yêu cầu requestID.
// stored chỉ được đặt sau commit; log dùng ID server, không chứa lỗi SQL thô.
func (s *administrationService) reportRevocationEvidence(ctx context.Context, requestID uuid.UUID, stored bool) {
	result := "failed"
	if stored {
		result = "stored"
	}
	if s.revocationEvidence != nil {
		s.revocationEvidence.WithLabelValues(result).Inc()
	}
	s.audit.Logger().ErrorContext(ctx, "đường kiểm toán thu hồi khẩn cấp gặp lỗi",
		"request_id", requestID, "fallback_evidence", result,
		"metric", "edr_emergency_revocation_evidence_total", "increment", 1)
}

// runRevocationAuditRecovery chuyển các bằng chứng đang chờ trong db
// thành kiểm toán. Một câu SQL khoá từng lô và ghi cả hai bước nguyên tử.
// recorder cung cấp log đã định danh cho sự cố vận hành.
// Khi ctx dừng, PostgreSQL huỷ câu đang chạy và giữ các dòng chưa phục hồi.
func runRevocationAuditRecovery(ctx context.Context, db *sql.DB, recorder *audit.Recorder) {
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		result, err := db.ExecContext(attempt, `
			WITH pending AS MATERIALIZED (
				SELECT id, occurred_at, actor_id, actor_ip, agent_id, serial_hex, reason, outcome, request_id
				FROM emergency_revocation_evidence WHERE recovered_at IS NULL
				ORDER BY occurred_at, id LIMIT 32 FOR UPDATE SKIP LOCKED
			), inserted AS (
				INSERT INTO audit_events
					(id, occurred_at, service, event_type, actor_type, actor_id, actor_ip,
					 action, object_type, object_id, outcome, operation_reason, request_id)
				SELECT id, occurred_at, 'agent-management', $1, 'user', actor_id::text, actor_ip,
				       $1, 'certificate', serial_hex, outcome, reason, request_id FROM pending
				ON CONFLICT DO NOTHING
			), cancelled AS (
				-- Lệnh bị huỷ theo lần thu hồi này cũng thiếu dòng kiểm toán. Mỗi bản
				-- cài chỉ có một chứng chỉ còn hiệu lực, nên lý do certificate_revoked
				-- của nó chỉ có thể đến từ đúng lần thu hồi này.
				INSERT INTO audit_events
					(id, occurred_at, service, event_type, actor_type, actor_id, actor_ip,
					 action, object_type, object_id, outcome, request_id, details)
				SELECT gen_random_uuid(), p.occurred_at, 'agent-management', $2, 'user', p.actor_id::text, p.actor_ip,
				       $2, $3, c.command_id::text, 'success', p.request_id,
				       jsonb_build_object('agent_id', p.agent_id, 'reason', c.cancel_reason)
				FROM pending p JOIN agent_command c ON c.agent_id = p.agent_id AND c.cancel_reason = 'certificate_revoked'
			)
			UPDATE emergency_revocation_evidence AS evidence SET recovered_at = clock_timestamp()
			FROM pending WHERE evidence.id = pending.id`,
			contract.EmergencyRevokeAction, contract.AuditCommandCancel, contract.AuditCommandObject)
		cancel()
		if err == nil {
			if count, err := result.RowsAffected(); err == nil && count == 32 {
				continue
			}
		} else if ctx.Err() == nil {
			recorder.Logger().ErrorContext(ctx, "chưa khôi phục được kiểm toán thu hồi khẩn cấp")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
