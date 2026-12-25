package integration

import (
	"database/sql"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// commandLab là lab cho đường lệnh của Agent Management (LLD 9.3): gọi thẳng
// AgentCommandService bằng danh tính mTLS của API Gateway và của Agent Gateway,
// trên PostgreSQL thật.
type commandLab struct {
	*lab
	api     am.AgentCommandServiceClient        // Danh tính API Gateway: tạo, xem.
	gateway am.AgentCommandServiceClient        // Danh tính Agent Gateway: lấy lệnh.
	admin   am.AgentAdministrationServiceClient // Trang Máy, để kiểm supports_scan.
	clock   *commandClock                       // Đồng hồ Agent Management của lab này.
}

// commandClock là đồng hồ Agent Management chỉnh được: giờ thật cộng offset, để
// thử hạn lệnh mà không phải chờ.
type commandClock struct{ offset atomic.Int64 }

func (c *commandClock) now() time.Time { return time.Now().Add(time.Duration(c.offset.Load())) }

// forward cho đồng hồ nhảy tới thêm d.
func (c *commandClock) forward(d time.Duration) { c.offset.Add(int64(d)) }

// startCommandLab dựng lab với đồng hồ chỉnh được.
func startCommandLab(t *testing.T) *commandLab {
	t.Helper()
	clock := &commandClock{}
	l := startLabWith(t, labOptions{presenceNow: clock.now})
	return commandLabOn(t, l, clock)
}

// commandLabOn mở hai kết nối của đường lệnh tới Agent Management đang chạy ở l.
func commandLabOn(t *testing.T, l *lab, clock *commandClock) *commandLab {
	t.Helper()
	identity := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return &commandLab{
		lab: l, clock: clock, api: am.NewAgentCommandServiceClient(conn), admin: am.NewAgentAdministrationServiceClient(conn),
		gateway: am.NewAgentCommandServiceClient(l.agentManagement),
	}
}

// commandActor dựng người dùng Console với vai trò role. Không có groups là toàn
// bộ nhóm; có thì chỉ những nhóm đó.
func commandActor(role string, groups ...string) *am.AdminActor {
	return &am.AdminActor{
		UserId: uuid.NewString(), Username: "lan", Role: role, Ip: "127.0.0.1",
		AllGroups: len(groups) == 0, GroupIds: groups,
	}
}

// scanAgents tạo n bản cài còn hiệu lực, đã khai nhận lệnh quét, trong một nhóm
// mới. Ghi thẳng PostgreSQL theo mẫu một Agent đã đăng ký, vì đăng ký thật 100
// Agent mất hàng chục giây mà không thử thêm gì cho đường lệnh.
//
// Trả ID các bản cài và ID nhóm.
func (l *commandLab) scanAgents(t *testing.T, n int) (agentIDs []string, groupID string) {
	t.Helper()
	template, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
	groupID = uuid.NewString()
	_, err := managementOwnerDB.ExecContext(t.Context(), `INSERT INTO agent_group (group_id, name) VALUES ($1, $2)`, groupID, "lenh-"+groupID)
	require.NoError(t, err)
	rows, err := managementOwnerDB.QueryContext(t.Context(), `
		WITH new AS MATERIALIZED (
			SELECT gen_random_uuid() AS agent_id, gen_random_uuid() AS machine_id, n FROM generate_series(1, $2) AS n
		), machines AS (
			INSERT INTO machine (machine_id, guid_key, identity_status) SELECT machine_id, machine_id::text, 'verified' FROM new
		), certificates AS (
			INSERT INTO agent_certificate (serial_hex, agent_id, not_before, not_after)
			SELECT 'a' || replace(gen_random_uuid()::text, '-', ''), agent_id, now() - interval '1 day', now() + interval '3650 days' FROM new
		)
		INSERT INTO agent (agent_id, machine_id, install_id, public_key_sha256, group_id, enrolled_with_token_id, machine_guid,
		                   hostname, os_version, agent_version, enroll_response, supported_commands)
		SELECT new.agent_id, new.machine_id, gen_random_uuid(), t.public_key_sha256, $3, t.enrolled_with_token_id, new.machine_id::text,
		       'MAY-' || new.n, t.os_version, t.agent_version, t.enroll_response, '{1}'
		FROM new CROSS JOIN agent t WHERE t.agent_id = $1
		RETURNING agent_id`, template.AgentID, n, groupID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		require.NoError(t, rows.Scan(&id))
		agentIDs = append(agentIDs, id)
	}
	require.NoError(t, rows.Err())
	require.Len(t, agentIDs, n)
	return agentIDs, groupID
}

// scanRequest dựng yêu cầu quét nhanh hợp lệ, hạn 24 giờ, với batch_id mới.
func scanRequest(actor *am.AdminActor, agentIDs ...string) *am.CreateScanCommandsRequest {
	return &am.CreateScanCommandsRequest{
		Actor: actor, BatchId: uuid.NewString(), AgentIds: agentIDs,
		ScanMode: uplink.ScanMode_SCAN_MODE_QUICK, ExpiresInSeconds: 86400,
	}
}

// createScan tạo lệnh quét cho đúng một bản cài và trả mã lệnh. Test dừng khi
// kết quả không phải created.
func (l *commandLab) createScan(t *testing.T, agentID string) string {
	t.Helper()
	out, err := l.api.CreateScanCommands(t.Context(), scanRequest(commandActor("administrator"), agentID))
	require.NoError(t, err)
	require.Len(t, out.GetTargets(), 1)
	require.Equal(t, "created", out.GetTargets()[0].GetResult())
	return out.GetTargets()[0].GetCommandId()
}

// command đọc hồ sơ một lệnh bằng quyền quản trị toàn bộ nhóm.
func (l *commandLab) command(t *testing.T, commandID string) *am.AgentCommand {
	t.Helper()
	out, err := l.api.GetCommand(t.Context(), &am.GetCommandRequest{Actor: commandActor("administrator"), CommandId: commandID})
	require.NoError(t, err)
	return out.GetCommand()
}

// openScanSession mở phiên cho g và khai các loại lệnh kinds, như Gateway chép từ
// Hello. Nhớ phiên vào g để các lời gọi sau dùng.
func openScanSession(t *testing.T, g *gatewayCaller, kinds ...uplink.CommandKind) *am.OpenSessionResponse {
	t.Helper()
	out, err := g.client.OpenSession(t.Context(), &am.OpenSessionRequest{
		AgentId: g.id.AgentID, CertificateSerialHex: g.record.serialHex, GatewayInstanceId: g.instance,
		InstallId: g.id.InstallID, MachineGuid: g.record.machineGUID, QueueEpoch: g.epoch,
		SupportedCommands: kinds, HelloObservedAtUnixMs: time.Now().UnixMilli(),
	})
	require.NoError(t, err)
	g.session = &am.SessionRef{AgentId: g.id.AgentID, SessionId: out.GetSessionId()}
	return out
}

// requireCommandError kiểm mã gRPC và reason của err.
func requireCommandError(t *testing.T, err error, code codes.Code, reason string) {
	t.Helper()
	require.Equal(t, code, status.Code(err), "lỗi: %v", err)
	require.Equal(t, reason, rpcerr.Reason(err), "lỗi: %v", err)
}

// commandAudit là một dòng kiểm toán của đường lệnh, phần test cần so.
type commandAudit struct {
	Action, ObjectID, Outcome, Reason string
	Details                           string // JSON do PostgreSQL in lại.
}

// commandAudits đọc các dòng agent_command.* của một người dùng, cũ trước.
func commandAudits(t *testing.T, actor *am.AdminActor) []commandAudit {
	t.Helper()
	rows, err := managementOwnerDB.QueryContext(t.Context(), `
		SELECT action, COALESCE(object_id, ''), outcome, COALESCE(reason_code, ''), COALESCE(details::text, '')
		FROM audit_events WHERE actor_id = $1 AND object_type = 'agent_command'
		ORDER BY occurred_at, outcome DESC, object_id`, actor.GetUserId())
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []commandAudit
	for rows.Next() {
		var a commandAudit
		require.NoError(t, rows.Scan(&a.Action, &a.ObjectID, &a.Outcome, &a.Reason, &a.Details))
		out = append(out, a)
	}
	require.NoError(t, rows.Err())
	return out
}

// blockCommandAudit làm PostgreSQL từ chối mọi dòng kiểm toán của một người
// dùng, như kho kiểm toán hỏng. Trả hàm gỡ; test xong cũng tự gỡ.
func blockCommandAudit(t *testing.T, actor *am.AdminActor) func() {
	t.Helper()
	id := uuid.MustParse(actor.GetUserId()) // UUID đã phân tích nên ghép vào DDL được.
	name := fmt.Sprintf("test_command_audit_%x", id[:4])
	_, err := managementOwnerDB.ExecContext(t.Context(), fmt.Sprintf(
		`ALTER TABLE audit_events ADD CONSTRAINT %s CHECK (actor_id IS DISTINCT FROM '%s') NOT VALID`, name, id))
	require.NoError(t, err)
	restore := func() {
		_, err := managementOwnerDB.Exec(fmt.Sprintf(`ALTER TABLE audit_events DROP CONSTRAINT IF EXISTS %s`, name))
		require.NoError(t, err)
	}
	t.Cleanup(restore)
	return restore
}

// countRows đếm dòng của một câu SELECT count(*) bằng role sở hữu bảng.
func countRows(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, db.QueryRowContext(t.Context(), query, args...).Scan(&n))
	return n
}
