package integration

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uninstallcodecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// uninstallLab là lab tệp cách ly cộng AgentLifecycleService bằng danh tính API Gateway, để thử mã gỡ, tin gỡ và cấp lại
// bí mật (LLD 9.7 mục 4–6).
type uninstallLab struct {
	*quarantineLab
	lifecycle am.AgentLifecycleServiceClient
}

func startUninstallLab(t *testing.T) *uninstallLab {
	t.Helper()
	return uninstallLabOn(t, startQuarantineLab(t))
}

// uninstallLabOn mở kết nối tới Agent Management đang chạy ở l.
func uninstallLabOn(t *testing.T, l *quarantineLab) *uninstallLab {
	t.Helper()
	identity := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return &uninstallLab{quarantineLab: l, lifecycle: am.NewAgentLifecycleServiceClient(conn)}
}

// uninstallAgent là một bản cài đăng ký thật, nói chuyện với Agent Management như Gateway chuyển lời cho nó.
type uninstallAgent struct {
	*gatewayCaller
	machineID string
	secrets   map[uint64][]byte // Bí mật Agent đang giữ theo phiên bản, chép từ mỗi lần được giao.
}

// enrollForUninstall đăng ký một bản cài mới, chưa mở phiên nào.
func (l *uninstallLab) enrollForUninstall(t *testing.T) *uninstallAgent {
	t.Helper()
	id, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
	a := &uninstallAgent{gatewayCaller: l.asGateway(t, "gateway-go", id, newQueueEpoch()), secrets: map[uint64][]byte{}}
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT machine_id FROM agent WHERE agent_id = $1`, id.AgentID).Scan(&a.machineID))
	return a
}

// readyAgent đăng ký một bản cài đã khai biết kiểm mã và đã xác nhận lưu bí mật đầu tiên, nên lấy được mã gỡ.
func (l *uninstallLab) readyAgent(t *testing.T) *uninstallAgent {
	t.Helper()
	a := l.enrollForUninstall(t)
	a.connect(t, 1)
	require.NoError(t, a.report(uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_STORED, a.receive(t).GetSession().GetSecretVersion()))
	return a
}

// openWith mở phiên mới có đường bí mật mã gỡ. codeVersion là trường cùng tên của yêu cầu; nil là Gateway bản cũ không chuyển nó.
func (a *uninstallAgent) openWith(t *testing.T, codeVersion *uint32) {
	t.Helper()
	out, err := a.client.OpenSession(t.Context(), &am.OpenSessionRequest{
		AgentId: a.id.AgentID, CertificateSerialHex: a.record.serialHex, GatewayInstanceId: a.instance,
		InstallId: a.id.InstallID, MachineGuid: a.record.machineGUID, QueueEpoch: a.epoch,
		SupportsUninstallSecret: true, HelloObservedAtUnixMs: time.Now().UnixMilli(), UninstallCodeVersion: codeVersion,
	})
	require.NoError(t, err)
	a.session = &am.SessionRef{AgentId: a.id.AgentID, SessionId: out.GetSessionId()}
}

// connect mở phiên mới với phiên bản mã gỡ Agent khai.
func (a *uninstallAgent) connect(t *testing.T, codeVersion uint32) {
	t.Helper()
	a.openWith(t, &codeVersion)
}

// ask hỏi trạng thái bí mật cho phiên hiện hành, như Gateway.
func (a *uninstallAgent) ask() (*am.GetUninstallSecretResponse, error) {
	return a.client.GetUninstallSecret(context.Background(), &am.GetUninstallSecretRequest{GatewayInstanceId: a.instance, Session: a.session})
}

// receive hỏi trạng thái bí mật và lưu bí mật nếu được giao, cạnh các bí mật đang có. Bài thử dừng khi bị từ chối.
func (a *uninstallAgent) receive(t *testing.T) *am.GetUninstallSecretResponse {
	t.Helper()
	out, err := a.ask()
	require.NoError(t, err)
	if len(out.GetSecret()) > 0 {
		require.Len(t, out.GetSecret(), 32)
		a.secrets[out.GetSession().GetSecretVersion()] = out.GetSecret()
	}
	return out
}

// requireSecretState hỏi trạng thái bí mật rồi so cả ba trường: trạng thái, phiên bản và phiên bản server đang dùng.
func (a *uninstallAgent) requireSecretState(t *testing.T, state uplink.UninstallSecretState, version, current uint64) {
	t.Helper()
	session := a.receive(t).GetSession()
	require.Equal(t, state, session.GetState())
	require.Equal(t, []uint64{version, current}, []uint64{session.GetSecretVersion(), session.GetCurrentVersion()}, "phiên bản, phiên bản đang dùng")
}

// report gửi báo cáo kind về bí mật version, như Gateway chuyển từ Agent.
func (a *uninstallAgent) report(kind uplink.UninstallSecretReportKind, version uint64) error {
	_, err := a.client.ReportUninstallSecret(context.Background(), &am.ReportUninstallSecretRequest{
		GatewayInstanceId: a.instance, Session: a.session, Report: &uplink.UninstallSecretReport{Kind: kind, SecretVersion: version},
	})
	return err
}

// secretWaiting trả cờ uninstall_secret_waiting của lần đối chiếu 60 giây cho phiên hiện hành.
func (a *uninstallAgent) secretWaiting(t *testing.T) bool {
	t.Helper()
	out, err := a.client.CheckSessions(t.Context(), &am.CheckSessionsRequest{GatewayInstanceId: a.instance, Sessions: []*am.SessionRef{a.session}})
	require.NoError(t, err)
	require.Equal(t, am.SessionStanding_SESSION_STANDING_CURRENT, out.GetChecks()[0].GetStanding())
	return out.GetChecks()[0].GetUninstallSecretWaiting()
}

// accepts báo Agent có nhận mã code không, xét đúng như mục 4.3: khớp với một trong các bí mật đang giữ.
func (a *uninstallAgent) accepts(t *testing.T, code string) bool {
	t.Helper()
	parsed, err := uninstallcodecontract.Parse(code)
	require.NoError(t, err)
	for _, secret := range a.secrets {
		if parsed.Matches(secret, uuid.MustParse(a.id.AgentID)) {
			return true
		}
	}
	return false
}

// codeRequest dựng yêu cầu lấy mã hợp lệ, hạn 24 giờ.
func (a *uninstallAgent) codeRequest(actor *am.AdminActor) *am.IssueUninstallCodeRequest {
	return &am.IssueUninstallCodeRequest{
		Actor: actor, MachineId: a.machineID, AgentId: a.id.AgentID, Reason: "thanh lý, biên bản 12", ExpiresInSeconds: 86400,
	}
}

// issueCode lấy một mã gỡ hạn ttl bằng quyền Administrator.
func (l *uninstallLab) issueCode(t *testing.T, a *uninstallAgent, ttl time.Duration) *am.IssueUninstallCodeResponse {
	t.Helper()
	req := a.codeRequest(commandActor("administrator"))
	req.ExpiresInSeconds = int64(ttl / time.Second)
	out, err := l.lifecycle.IssueUninstallCode(t.Context(), req)
	require.NoError(t, err)
	return out
}

// rotate cấp lại bí mật của bản cài a bằng quyền của actor.
func (l *uninstallLab) rotate(t *testing.T, a *uninstallAgent, actor *am.AdminActor) (*am.RotateUninstallSecretResponse, error) {
	t.Helper()
	return l.lifecycle.RotateUninstallSecret(t.Context(), &am.RotateUninstallSecretRequest{
		Actor: actor, MachineId: a.machineID, AgentId: a.id.AgentID, Reason: "nghi lộ mã",
	})
}

// mustRotate cấp lại bí mật và trả phiên bản đang chờ Agent nhận.
func (l *uninstallLab) mustRotate(t *testing.T, a *uninstallAgent) uint64 {
	t.Helper()
	_, err := l.rotate(t, a, commandActor("administrator"))
	require.NoError(t, err)
	var version uint64
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT secret_version FROM agent_secret_rotation WHERE agent_id = $1`, a.id.AgentID).Scan(&version))
	return version
}

// uninstallState đọc phần "Huỷ đăng ký và gỡ" của bản cài a mà trang Máy nhận.
func (l *uninstallLab) uninstallState(t *testing.T, a *uninstallAgent) *am.InstallationUninstall {
	t.Helper()
	out := l.machineInstallation(t, a.id.AgentID)
	require.NotNil(t, out)
	return out.GetUninstall()
}

// lifecycleAudit là một dòng kiểm toán về một bản cài, phần bài thử cần so.
type lifecycleAudit struct {
	Action, Outcome, Reason string
	Details                 string // JSON do PostgreSQL in lại.
}

// lifecycleAudits đọc các dòng kiểm toán do actor gây ra trên bản cài agentID, cũ trước.
func lifecycleAudits(t *testing.T, db *sql.DB, actorID, agentID string) []lifecycleAudit {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), `
		SELECT action, outcome, COALESCE(reason_code, ''), COALESCE(details::text, '') FROM audit_events
		WHERE actor_id = $1 AND object_type = 'agent' AND object_id = $2 ORDER BY occurred_at, action, outcome DESC`, actorID, agentID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	out := []lifecycleAudit{}
	for rows.Next() {
		var a lifecycleAudit
		require.NoError(t, rows.Scan(&a.Action, &a.Outcome, &a.Reason, &a.Details))
		out = append(out, a)
	}
	require.NoError(t, rows.Err())
	return out
}

// blockAgentAudit làm PostgreSQL từ chối mọi dòng kiểm toán action của bản cài agentID, như kho kiểm toán hỏng. Trả hàm gỡ.
func blockAgentAudit(t *testing.T, db *sql.DB, agentID, action string) func() {
	t.Helper()
	id := uuid.MustParse(agentID) // UUID đã phân tích nên ghép vào DDL được; action luôn là hằng của bài thử.
	name := fmt.Sprintf("test_agent_audit_%x", uuid.New())
	_, err := db.ExecContext(t.Context(), fmt.Sprintf(
		`ALTER TABLE audit_events ADD CONSTRAINT %s CHECK (action <> '%s' OR (object_id IS DISTINCT FROM '%s' AND agent_id IS DISTINCT FROM '%s')) NOT VALID`,
		name, action, id, id))
	require.NoError(t, err)
	restore := func() {
		_, err := db.Exec(fmt.Sprintf(`ALTER TABLE audit_events DROP CONSTRAINT IF EXISTS %s`, name))
		require.NoError(t, err)
	}
	t.Cleanup(restore)
	return restore
}

// endInstallation đưa bản cài agentID sang vòng đời lifecycle và thu hồi chứng chỉ của nó, như giao dịch huỷ đăng ký hay duyệt
// cài lại để lại. Ghi bằng SQL để bài thử không phụ thuộc hai đường đó. Với replaced thì Máy có thêm một bản cài mới đang chạy.
func endInstallation(t *testing.T, agentID, lifecycle string) {
	t.Helper()
	tx, err := managementOwnerDB.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := tx.ExecContext(t.Context(), query, args...)
		require.NoError(t, err)
	}
	if lifecycle == "replaced" {
		replacement := uuid.NewString()
		exec(`SET CONSTRAINTS agent_replaced_by_fkey DEFERRED`) // Bản cũ phải rời chỉ mục Agent hiện hành trước khi thêm bản mới.
		exec(`UPDATE agent SET lifecycle = 'replaced', replaced_by = $2 WHERE agent_id = $1`, agentID, replacement)
		exec(`INSERT INTO agent (agent_id, machine_id, install_id, public_key_sha256, group_id, enrolled_with_token_id, machine_guid, hostname, os_version, agent_version, enroll_response)
			SELECT $2, machine_id, gen_random_uuid(), public_key_sha256, group_id, enrolled_with_token_id, machine_guid, hostname, os_version, agent_version, enroll_response
			FROM agent WHERE agent_id = $1`, agentID, replacement)
	} else {
		exec(`UPDATE agent SET lifecycle = $2 WHERE agent_id = $1`, agentID, lifecycle)
	}
	exec(`WITH clock AS (UPDATE certificate_revocation_clock SET last_seq = last_seq + 1 RETURNING last_seq)
		UPDATE agent_certificate SET revoked_at = clock_timestamp(), revocation_seq = clock.last_seq
		FROM clock WHERE agent_id = $1 AND revoked_at IS NULL`, agentID)
	require.NoError(t, tx.Commit())
}

// lockMachineRow là câu giữ khoá của một Máy, cùng khoá với đăng ký, huỷ đăng ký, lấy mã và áp tin gỡ. $1 là machine_id.
const lockMachineRow = `SELECT pg_advisory_xact_lock(hashtextextended('machine-id:' || $1::text, 0))`

// Các trạng thái và báo cáo về bí mật, viết ngắn cho các bài thử của mã gỡ.
const (
	secretPending      = uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING
	secretAcknowledged = uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_ACKNOWLEDGED
	secretLost         = uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_LOST

	reportStored = uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_STORED
	reportLost   = uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_LOST
)
