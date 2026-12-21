package integration

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// TestUninstallSecretOverMTLS kiểm trạng thái xuyên qua hai biên. Cổng
// Agent đưa cùng bí mật sang phiên kế tiếp khi chưa xác nhận, API quản
// trị chỉ cho thấy tiến độ. Lô sau báo cáo xác nhận độc lập bằng Ack.
func TestUninstallSecretOverMTLS(t *testing.T) {
	l := startLab(t)
	token := l.createToken(t, 1)
	id, st := enrolledAgent(t, l, token)
	admin, actor := pendingAdmin(t, l)
	page, err := admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: actor, Limit: 100})
	require.NoError(t, err)
	var machineID string
	for _, machine := range page.GetItems() {
		if machine.GetAgentId() == id.AgentID {
			machineID = machine.GetMachineId()
		}
	}
	require.NotEmpty(t, machineID)
	wantStatus := func(want string) {
		t.Helper()
		detail, err := admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: actor, MachineId: machineID})
		require.NoError(t, err)
		require.Equal(t, want, detail.GetUninstallSecretStatus())
	}

	_, first, closeLegacy := secretStream(t, l, id, st, false)
	require.Nil(t, first.GetUninstallSecretSession())
	wantStatus("unsupported")
	closeLegacy()

	openPending := func() (uplink.AgentSession_ConnectClient, *uplink.UninstallSecretOffer, func()) {
		t.Helper()
		stream, hello, cancel := secretStream(t, l, id, st, true)
		session := hello.GetUninstallSecretSession()
		require.Equal(t, uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING, session.GetState())
		frame, err := stream.Recv()
		require.NoError(t, err)
		offer := frame.GetUninstallSecretOffer()
		require.NotZero(t, session.GetSecretVersion())
		require.Equal(t, session.GetSecretVersion(), offer.GetSecretVersion())
		require.True(t, len(offer.GetSecret()) == 32, "bí mật phải dài 32 byte")
		return stream, offer, cancel
	}
	_, offer, cancel := openPending()
	wantStatus("pending_confirmation")
	cancel()
	session, repeated, closeSession := openPending()
	require.True(t, offer.GetSecretVersion() == repeated.GetSecretVersion(), "lưu lại đúng phiên bản")
	require.True(t, string(offer.GetSecret()) == string(repeated.GetSecret()), "gửi lại đúng bí mật")
	report := &uplink.UninstallSecretReport{Kind: uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_STORED, SecretVersion: offer.GetSecretVersion()}
	require.NoError(t, session.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_UninstallSecretReport{UninstallSecretReport: report}}))
	items, err := agentsim.KT05Records(5)
	require.NoError(t, err)
	require.NoError(t, session.Send(batchFrame(1, uint32(len(items)), mustPayload(t, items))))
	frame, err := session.Recv()
	require.NoError(t, err)
	require.EqualValues(t, 3, frame.GetAck().GetReceived().GetAckedSeq())
	wantStatus("stored")
	closeSession()

	session, hello, cancel := secretStream(t, l, id, st, true)
	require.Equal(t, uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_ACKNOWLEDGED, hello.GetUninstallSecretSession().GetState())
	report.Kind = uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_LOST
	require.NoError(t, session.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_UninstallSecretReport{UninstallSecretReport: report}}))
	require.NoError(t, session.Send(batchFrame(4, uint32(len(items)), mustPayload(t, items))))
	frame, err = session.Recv()
	require.NoError(t, err)
	require.EqualValues(t, 6, frame.GetAck().GetReceived().GetAckedSeq())
	wantStatus("needs_attention")
	cancel()
	_, hello, cancel = secretStream(t, l, id, st, true)
	defer cancel()
	require.Equal(t, uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_LOST, hello.GetUninstallSecretSession().GetState())
	require.Equal(t, 1, l.tokenUses(t, token))
}

// TestUninstallSecretSimulatorPersists chạy lại với cùng tệp Agent giả
// lập sau khi bật khả năng. Kiểm HelloResult xác nhận và Ack trên đúng
// danh tính, cùng một lượt token.
func TestUninstallSecretSimulatorPersists(t *testing.T) {
	l := startLab(t)
	token := l.createToken(t, 1)
	cfg := l.simConfig(token)
	path := filepath.Join(t.TempDir(), "agent.db")
	first := runKT05WithStateFile(t, cfg, path)
	require.EqualValues(t, 3, first.Flush.AckedSeq)

	cfg.Token = ""
	cfg.SupportsUninstallSecret = true
	st, err := agentsim.OpenState(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })
	id, enrolled, err := agentsim.EnsureEnrolled(t.Context(), cfg, st)
	require.NoError(t, err)
	require.False(t, enrolled)
	require.Equal(t, first.AgentID, id.AgentID)
	restoreAudit := blockUninstallAudit(t, id.AgentID, "agent.uninstall_secret.stored")

	run := func(state *agentsim.State) uplink.UninstallSecretState {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), sessionTimeout)
		defer cancel()
		session, err := agentsim.OpenSession(ctx, cfg, id, state)
		require.NoError(t, err)
		defer session.Close()
		enqueueKT05(t, state)
		got, err := session.Flush(ctx)
		require.NoError(t, err)
		require.EqualValues(t, 3, got.Acked)
		return session.Hello.GetUninstallSecretSession().GetState()
	}
	require.Equal(t, uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING, run(st))
	restoreAudit() // Agent đã lưu, nhưng server chưa commit xác nhận của phiên đầu.
	require.NoError(t, st.Close())
	reopened, err := agentsim.OpenState(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = reopened.Close() })
	require.Equal(t, uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING, run(reopened))
	require.Equal(t, uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_ACKNOWLEDGED, run(reopened))
	require.Equal(t, 1, l.tokenUses(t, token))
	stateFile, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), stateFile.Mode().Perm())
}

// TestUninstallSecretAuditFailureDefersDelivery mô phỏng hồ sơ Phase 0
// chưa có bí mật, chặn đúng hành động kiểm toán của nó trong PostgreSQL.
// Gateway giữ telemetry, phiên kế tiếp nhận offer khi kiểm toán phục hồi.
func TestUninstallSecretAuditFailureDefersDelivery(t *testing.T) {
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	ctx := t.Context()
	agentID, err := uuid.Parse(id.AgentID)
	require.NoError(t, err)
	_, err = managementOwnerDB.ExecContext(ctx, `
		UPDATE agent SET uninstall_secret_enc = NULL, uninstall_secret_key_version = NULL WHERE agent_id = $1`, agentID)
	require.NoError(t, err)

	restoreAudit := blockUninstallAudit(t, id.AgentID, "agent.uninstall_secret.offer")

	stream, hello, cancel := secretStream(t, l, id, st, true)
	meta := hello.GetUninstallSecretSession()
	require.Equal(t, uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_DEFERRED, meta.GetState())
	require.Zero(t, meta.GetSecretVersion())
	items, err := agentsim.KT05Records(5)
	require.NoError(t, err)
	require.NoError(t, stream.Send(batchFrame(1, 3, mustPayload(t, items))))
	frame, err := stream.Recv()
	require.NoError(t, err)
	require.EqualValues(t, 3, frame.GetAck().GetReceived().GetAckedSeq())
	cancel()
	var stillEmpty bool
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx, `
		SELECT uninstall_secret_enc IS NULL FROM agent WHERE agent_id = $1`, agentID).Scan(&stillEmpty))
	require.True(t, stillEmpty, "lỗi kiểm toán phải rollback lần cấp bổ sung")

	restoreAudit()
	stream, hello, cancel = secretStream(t, l, id, st, true)
	defer cancel()
	require.Equal(t, uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING, hello.GetUninstallSecretSession().GetState())
	frame, err = stream.Recv()
	require.NoError(t, err)
	require.True(t, len(frame.GetUninstallSecretOffer().GetSecret()) == 32, "nhận offer sau khi kiểm toán phục hồi")
}

// TestUninstallSecretSessionAuthority kiểm hàng rào RPC mTLS. Chỉ cặp đã
// mở từ đúng Gateway được xem offer; khi cặp bị thay không được ghi báo cáo.
func TestUninstallSecretSessionAuthority(t *testing.T) {
	l := startLab(t)
	ctx, cancel := context.WithTimeout(t.Context(), sessionTimeout)
	defer cancel()
	id, _ := enrolledAgent(t, l, l.createToken(t, 1))
	cert, err := x509.ParseCertificate(id.CertificateDER)
	require.NoError(t, err)
	client := am.NewAgentManagementServiceClient(l.agentManagement)
	open := &am.OpenSessionRequest{
		AgentId: id.AgentID, CertificateSerialHex: agentmanagementcontract.SerialHex(cert.SerialNumber),
		InstallId: id.InstallID, MachineGuid: l.storedAgent(t, id.AgentID).machineGUID,
		GatewayInstanceId: "gateway-a", SupportsUninstallSecret: true,
		QueueEpoch: newQueueEpoch(), // Các lần mở dùng chung một hàng đợi.
	}
	one, err := client.OpenSession(ctx, open)
	require.NoError(t, err)
	ref := &am.SessionRef{AgentId: id.AgentID, SessionId: one.GetSessionId()}

	api := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(api.ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	request := &am.GetUninstallSecretRequest{GatewayInstanceId: "gateway-a", Session: ref}
	denied, err := am.NewAgentManagementServiceClient(conn).GetUninstallSecret(ctx, request)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Empty(t, denied.GetSecret())

	request.GatewayInstanceId = "gateway-b"
	denied, err = client.GetUninstallSecret(ctx, request)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Equal(t, "FORBIDDEN", rpcerr.Reason(err))
	require.Empty(t, denied.GetSecret())

	request.GatewayInstanceId = "gateway-a"
	offer, err := client.GetUninstallSecret(ctx, request)
	require.NoError(t, err)
	require.True(t, len(offer.GetSecret()) == 32, "Gateway giữ đúng phiên được đọc offer")
	open.GatewayInstanceId = "gateway-b"
	two, err := client.OpenSession(ctx, open)
	require.NoError(t, err)
	require.NotEqual(t, one.GetSessionId(), two.GetSessionId())
	_, err = client.ReportUninstallSecret(ctx, &am.ReportUninstallSecretRequest{
		GatewayInstanceId: "gateway-a", Session: ref, Report: &uplink.UninstallSecretReport{
			SecretVersion: offer.GetSession().GetSecretVersion(), Kind: uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_STORED,
		},
	})
	require.Equal(t, "REPLACED", rpcerr.Reason(err))
	denied, err = client.GetUninstallSecret(ctx, request)
	require.Equal(t, "REPLACED", rpcerr.Reason(err))
	require.Empty(t, denied.GetSecret())
}

// blockUninstallAudit chỉ từ chối action cố định của agentID trong fixture
// PostgreSQL. Trả hàm tháo ràng buộc; teardown t cũng dọn khi test dừng sớm.
func blockUninstallAudit(t *testing.T, agentID, action string) func() {
	t.Helper()
	id, err := uuid.Parse(agentID)
	require.NoError(t, err)
	require.Contains(t, []string{"agent.uninstall_secret.stored", "agent.uninstall_secret.offer"}, action)
	// UUID đã được phân tích, action lấy từ hai hằng của bài thử.
	_, err = managementOwnerDB.ExecContext(t.Context(), fmt.Sprintf(`ALTER TABLE audit_events ADD CONSTRAINT test_secret_audit_unavailable
		CHECK (agent_id <> '%s' OR action <> '%s') NOT VALID`, id, action))
	require.NoError(t, err)
	restore := func() {
		t.Helper()
		_, err := managementOwnerDB.Exec(`ALTER TABLE audit_events DROP CONSTRAINT IF EXISTS test_secret_audit_unavailable`)
		require.NoError(t, err)
	}
	t.Cleanup(restore)
	return restore
}

// secretStream mở đúng cổng TLS của l bằng định danh id và hàng đợi st.
// supports mô phỏng cờ của Agent. Trả stream, HelloResult và hàm huỷ;
// dựng phiên thất bại làm dừng bài thử t.
func secretStream(t *testing.T, l *lab, id agentsim.Identity, st *agentsim.State, supports bool) (uplink.AgentSession_ConnectClient, *uplink.HelloResult, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), sessionTimeout)
	t.Cleanup(cancel)
	epoch, err := st.QueueEpoch(ctx)
	require.NoError(t, err)
	conn, err := grpc.NewClient(l.gatewayAddr, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		RootCAs: l.caPool, ServerName: gatewayServerName, MinVersion: tls.VersionTLS13,
		Certificates: []tls.Certificate{id.TLSCertificate()},
	})))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	stream, err := uplink.NewAgentSessionClient(conn).Connect(ctx)
	require.NoError(t, err)
	require.NoError(t, stream.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_Hello{Hello: &uplink.Hello{
		InstallId: id.InstallID, MachineGuid: l.storedAgent(t, id.AgentID).machineGUID, QueueEpoch: epoch,
		SupportsUninstallSecret: supports,
	}}}))
	frame, err := stream.Recv()
	require.NoError(t, err)
	require.NotNil(t, frame.GetHelloResult())
	return stream, frame.GetHelloResult(), cancel
}
