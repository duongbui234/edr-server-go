package integration

import (
	"context"
	"crypto/x509"
	"database/sql"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// checkEmergencyRevokeHTTPS dùng call trên lab l với phiên admin và phiên
// limited đã có CSRF. stopIAM ngắt Check sau ca thành công cuối cùng.
func checkEmergencyRevokeHTTPS(t *testing.T, l *lab, admin tokenConsoleSession, limited []tokenConsoleSession,
	call func(tokenConsoleSession, string, string, string, int, string) ([]byte, []*http.Cookie), stopIAM func(),
) {
	t.Helper()
	token := l.createToken(t, 2)
	id, _ := enrolledAgent(t, l, token)
	other, otherState := enrolledAgent(t, l, token)
	client, actor := pendingAdmin(t, l)
	path := func(id agentsim.Identity) string {
		t.Helper()
		target := emergencyTarget(t, client, actor, id)
		return fmt.Sprintf("/machines/%s/agents/%s/certificates/%s/revoke", target.MachineId, target.AgentId, target.SerialHex)
	}
	target := path(id)
	const body = `{"reason":"suspected_key_exposure"}`
	call(tokenConsoleSession{}, http.MethodPost, target, body, http.StatusUnauthorized, "SESSION_INVALID")
	call(tokenConsoleSession{cookie: admin.cookie}, http.MethodPost, target, body, http.StatusForbidden, "CSRF_INVALID")
	for _, user := range limited {
		call(user, http.MethodPost, target, body, http.StatusForbidden, "FORBIDDEN")
	}
	call(admin, http.MethodPost, target, `{}`, http.StatusBadRequest, "INVALID_REQUEST")
	require.False(t, l.storedAgent(t, id.AgentID).revoked)
	call(admin, http.MethodPost, target, body, http.StatusNoContent, "")
	require.True(t, l.storedAgent(t, id.AgentID).revoked)
	untouched := path(other)
	stopIAM()
	call(admin, http.MethodPost, untouched, body, http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
	require.False(t, l.storedAgent(t, other.AgentID).revoked)
	openSession(t, l, other, otherState).Close()
}

// emergencyClient mở đường quản trị bằng chứng chỉ API Gateway của lab l.
func emergencyClient(t *testing.T, l *lab) am.AgentAdministrationServiceClient {
	t.Helper()
	identity := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return am.NewAgentAdministrationServiceClient(conn)
}

// emergencyTarget lấy đúng Máy từ tuyến danh sách và sê-ri của chứng chỉ
// được cấp cho id; ở đây bản cài của lab có cùng hostname nên so Agent ID.
func emergencyTarget(t *testing.T, client am.AgentAdministrationServiceClient, actor *am.AdminActor, id agentsim.Identity) *am.EmergencyRevokeCertificateRequest {
	t.Helper()
	page, err := client.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: actor, Limit: 100})
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(id.CertificateDER)
	require.NoError(t, err)
	for _, machine := range page.GetItems() {
		if machine.GetAgentId() == id.AgentID {
			return &am.EmergencyRevokeCertificateRequest{
				Actor: actor, MachineId: machine.GetMachineId(), AgentId: id.AgentID,
				SerialHex: contract.SerialHex(cert.SerialNumber), Reason: "suspected_key_exposure",
			}
		}
	}
	t.Fatal("không tìm thấy Máy vừa đăng ký")
	return nil
}

// TestEmergencyRevocation dùng chứng chỉ thật, kiểm phạm vi, mục tiêu,
// kiểm toán đồng giao dịch và hệ quả của thu hồi ở Agent Gateway.
func TestEmergencyRevocation(t *testing.T) {
	l := startLab(t)
	client := emergencyClient(t, l)
	token := l.createToken(t, 2)
	id, st := enrolledAgent(t, l, token)
	other, otherState := enrolledAgent(t, l, token)
	actor := &am.AdminActor{UserId: uuid.NewString(), Role: "administrator", AllGroups: true, Ip: "127.0.0.1"}
	req := emergencyTarget(t, client, actor, id)
	otherReq := emergencyTarget(t, client, actor, other)

	untrusted := am.NewAgentAdministrationServiceClient(l.agentManagement)
	_, err := untrusted.EmergencyRevokeCertificate(t.Context(), req)
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	for _, tc := range []struct {
		name string
		edit func(*am.EmergencyRevokeCertificateRequest)
		code codes.Code
	}{
		{"thiếu lý do", func(in *am.EmergencyRevokeCertificateRequest) { in.Reason = "" }, codes.InvalidArgument},
		{"sai vai trò", func(in *am.EmergencyRevokeCertificateRequest) { in.Actor.Role = "soc_analyst" }, codes.PermissionDenied},
		{"sai nhóm", func(in *am.EmergencyRevokeCertificateRequest) {
			in.Actor.AllGroups = false
			in.Actor.GroupIds = []string{uuid.NewString()}
		}, codes.PermissionDenied},
		{"sai Máy", func(in *am.EmergencyRevokeCertificateRequest) { in.MachineId = otherReq.MachineId }, codes.NotFound},
		{"sai sê-ri", func(in *am.EmergencyRevokeCertificateRequest) { in.SerialHex = otherReq.SerialHex }, codes.NotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := proto.CloneOf(req)
			tc.edit(in)
			_, err := client.EmergencyRevokeCertificate(t.Context(), in)
			require.Equal(t, tc.code, status.Code(err), "%v", err)
		})
	}

	session := openSession(t, l, id, st)
	_, err = client.EmergencyRevokeCertificate(t.Context(), req)
	require.NoError(t, err)
	// Gửi lại quyết định không đổi lý do đã ghi ở lần đầu.
	repeated := proto.CloneOf(req)
	repeated.Reason = "other_security_incident"
	_, err = client.EmergencyRevokeCertificate(t.Context(), repeated)
	require.NoError(t, err)
	var count int
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT count(*) FROM audit_events WHERE action = 'certificates.emergency_revoke'
		AND actor_id = $1 AND object_id = $2 AND operation_reason = 'suspected_key_exposure' AND outcome = 'success'`,
		actor.UserId, req.SerialHex).Scan(&count))
	require.Equal(t, 1, count)

	_, err = session.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_Heartbeat{Heartbeat: &uplink.Heartbeat{}}})
	require.ErrorIs(t, err, agentsim.ErrCertRevoked)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err = agentsim.OpenSession(ctx, l.simConfig(""), id, st)
	require.ErrorIs(t, err, agentsim.ErrCertRevoked)
	cert := id.TLSCertificate()
	pkgClient := agentsim.PackageClient(l.simConfig(""), &cert)
	pkgURL := agentsim.PackageURL(l.simConfig(""), labPackage)
	waitForRevocation(t, l, func() bool { return getPackage(t, pkgClient, pkgURL, "").status == http.StatusForbidden })
	openSession(t, l, other, otherState).Close()
	detail, err := client.GetMachine(t.Context(), &am.GetMachineRequest{Actor: actor, MachineId: req.MachineId})
	require.NoError(t, err)
	require.NotEmpty(t, detail.GetInstallations())
	require.NotNil(t, detail.GetInstallations()[0].GetCertificate().GetRevokedAt())
}

// TestEmergencyRevocationAuditEvidence chạy thu hồi qua mTLS khi PostgreSQL
// từ chối kiểm toán. Gây lỗi từng đường ghi, rồi chạy worker thật hai lần.
func TestEmergencyRevocationAuditEvidence(t *testing.T) {
	ctx := t.Context()
	l := startLab(t)
	token := l.createToken(t, 2)
	id, state := enrolledAgent(t, l, token)
	other, _ := enrolledAgent(t, l, token)
	client, actor := pendingAdmin(t, l)
	req, otherReq := emergencyTarget(t, client, actor, id), emergencyTarget(t, client, actor, other)
	actorID, err := uuid.Parse(actor.GetUserId())
	require.NoError(t, err)

	// Chỉ từ chối hàng của actor UUID trong ca hiện tại.
	sqlAdmin := func(statement string) {
		t.Helper()
		_, err := managementOwnerDB.ExecContext(ctx, statement)
		require.NoError(t, err)
	}
	sqlAdmin(fmt.Sprintf(`
		ALTER TABLE audit_events ADD CONSTRAINT test_emergency_audit
		  CHECK (actor_id <> '%s') NOT VALID;
		ALTER TABLE emergency_revocation_evidence ADD CONSTRAINT test_emergency_evidence
		  CHECK (actor_id <> '%s') NOT VALID`, actorID, actorID))
	t.Cleanup(func() {
		_, err := managementOwnerDB.Exec(`
			ALTER TABLE audit_events DROP CONSTRAINT IF EXISTS test_emergency_audit;
			ALTER TABLE emergency_revocation_evidence DROP CONSTRAINT IF EXISTS test_emergency_evidence;
			DROP FUNCTION IF EXISTS integration_hold_emergency_marker() CASCADE`)
		require.NoError(t, err)
	})
	_, err = client.EmergencyRevokeCertificate(ctx, req)
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.False(t, l.storedAgent(t, id.AgentID).revoked)
	openSession(t, l, id, state).Close()
	sqlAdmin("ALTER TABLE emergency_revocation_evidence DROP CONSTRAINT test_emergency_evidence")

	// Hai lần thu hồi độc lập phải commit cùng bằng chứng, rồi tránh tạo thêm
	// bản ghi khi client gửi lại yêu cầu cho cùng số sê-ri.
	for _, target := range []*am.EmergencyRevokeCertificateRequest{req, otherReq, req} {
		_, err := client.EmergencyRevokeCertificate(ctx, target)
		require.NoError(t, err)
	}
	require.True(t, l.storedAgent(t, id.AgentID).revoked)
	require.True(t, l.storedAgent(t, other.AgentID).revoked)
	var evidenceID, copiedID uuid.UUID
	var occurredAt time.Time
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx, `
		SELECT id, occurred_at FROM emergency_revocation_evidence
		WHERE actor_id = $1 AND actor_ip = '127.0.0.1'::inet AND machine_id = $2 AND agent_id = $3
		  AND serial_hex = $4 AND outcome = 'success' AND reason = $5 AND recovered_at IS NULL`,
		actorID, req.MachineId, req.AgentId, req.SerialHex, req.Reason).Scan(&evidenceID, &occurredAt))
	require.False(t, occurredAt.IsZero())
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx, `
		SELECT id FROM emergency_revocation_evidence WHERE actor_id = $1 AND serial_hex = $2`,
		actorID, otherReq.SerialHex).Scan(&copiedID))
	var count int
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx, `
		SELECT count(*) FROM emergency_revocation_evidence WHERE actor_id = $1`, actorID).Scan(&count))
	require.Equal(t, 2, count)
	sqlAdmin("ALTER TABLE audit_events DROP CONSTRAINT test_emergency_audit")

	// Một bản audit đã có từ lần phục hồi trước với cùng ID. Worker phải
	// đánh dấu nó mà runtime vẫn chỉ có quyền INSERT trên audit_events.
	_, err = managementOwnerDB.ExecContext(ctx, `
		INSERT INTO audit_events
			(id, occurred_at, service, event_type, actor_type, actor_id, actor_ip,
			 action, object_type, object_id, outcome, operation_reason, request_id)
		SELECT id, occurred_at, 'agent-management', 'certificates.emergency_revoke', 'user',
		       actor_id::text, actor_ip, 'certificates.emergency_revoke', 'certificate', serial_hex,
		       outcome, reason, request_id
		FROM emergency_revocation_evidence WHERE id = $1`, copiedID)
	require.NoError(t, err)
	l.stopAgentManagement()
	cfg := l.managementConfig
	cfg.KafkaBrokers = []string{enrollmentAlertBroker(t)}
	// Giữ bước đánh dấu phục hồi trong PostgreSQL để dừng worker giữa chừng.
	block, err := managementOwnerDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = block.Rollback() }()
	_, err = block.ExecContext(ctx, "SELECT pg_advisory_xact_lock(240011)")
	require.NoError(t, err)
	sqlAdmin(fmt.Sprintf(`
		CREATE FUNCTION integration_hold_emergency_marker() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN PERFORM pg_advisory_xact_lock(240011); RETURN NEW; END $$;
		CREATE TRIGGER integration_hold_emergency_marker BEFORE UPDATE OF recovered_at ON emergency_revocation_evidence
		FOR EACH ROW WHEN (OLD.id = '%s'::uuid) EXECUTE FUNCTION integration_hold_emergency_marker()`, evidenceID))
	stop := startEnrollmentAlertService(t, cfg)
	require.Eventually(t, func() bool {
		var waiting bool
		return managementOwnerDB.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT FROM pg_locks WHERE locktype = 'advisory' AND objid = 240011 AND NOT granted)`).
			Scan(&waiting) == nil && waiting
	}, 5*time.Second, 25*time.Millisecond)
	stop()
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx, `SELECT count(*) FROM audit_events WHERE id = $1`,
		evidenceID).Scan(&count))
	require.Zero(t, count)
	require.NoError(t, block.Rollback())
	sqlAdmin("DROP FUNCTION integration_hold_emergency_marker() CASCADE")

	stop = startEnrollmentAlertService(t, cfg)
	require.Eventually(t, func() bool {
		var recovered sql.NullTime
		return managementOwnerDB.QueryRowContext(ctx, `
			SELECT CASE WHEN count(*) = 2 THEN min(recovered_at) END
			FROM emergency_revocation_evidence WHERE actor_id = $1 AND recovered_at IS NOT NULL`,
			actorID).Scan(&recovered) == nil && recovered.Valid
	}, 10*time.Second, 25*time.Millisecond)
	stop()

	// Chủ database mở lại cờ một dòng để buộc worker thứ hai thử chèn lại ID.
	_, err = managementOwnerDB.ExecContext(ctx, `UPDATE emergency_revocation_evidence SET recovered_at = NULL WHERE id = $1`, evidenceID)
	require.NoError(t, err)
	startEnrollmentAlertService(t, cfg)
	require.Eventually(t, func() bool {
		var recovered bool
		return managementOwnerDB.QueryRowContext(ctx, `
			SELECT recovered_at IS NOT NULL FROM emergency_revocation_evidence WHERE id = $1`,
			evidenceID).Scan(&recovered) == nil && recovered
	}, 10*time.Second, 25*time.Millisecond)
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx, `
		SELECT count(*) FROM audit_events WHERE actor_id = $1 AND action = 'certificates.emergency_revoke'
		  AND outcome = 'success' AND operation_reason = 'suspected_key_exposure'`, actorID).Scan(&count))
	require.Equal(t, 2, count)
}
