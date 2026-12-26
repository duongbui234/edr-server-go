package integration

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// scanKind là loại lệnh Agent khai khi hỗ trợ quét.
const scanKind = uplink.CommandKind_COMMAND_KIND_SCAN

// fetch gọi FetchCommands cho phiên g đang giữ, như Gateway g.instance.
func (l *commandLab) fetch(t *testing.T, g *gatewayCaller) ([]*uplink.Command, error) {
	t.Helper()
	out, err := l.gateway.FetchCommands(t.Context(), &am.FetchCommandsRequest{GatewayInstanceId: g.instance, Session: g.session})
	return out.GetCommands(), err
}

// waiting đọc commands_waiting của phiên g qua CheckSessions, cùng tình trạng phiên.
func waiting(t *testing.T, g *gatewayCaller) (bool, am.SessionStanding) {
	t.Helper()
	out, err := g.client.CheckSessions(t.Context(), &am.CheckSessionsRequest{GatewayInstanceId: g.instance, Sessions: []*am.SessionRef{g.session}})
	require.NoError(t, err)
	require.Len(t, out.GetChecks(), 1)
	return out.GetChecks()[0].GetCommandsWaiting(), out.GetChecks()[0].GetStanding()
}

// TestFetchCommandsDeliversToCurrentSession đi hết đường lấy lệnh của một bản cài
// thật: khai khả năng lúc mở phiên, tạo lệnh, đối chiếu thấy lệnh, lấy và lấy
// lại (LLD 9.3 mục 3, 5.4).
func TestFetchCommandsDeliversToCurrentSession(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	id, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
	g := l.asGateway(t, "gateway-lenh", id, newQueueEpoch())
	machineOf := func() *am.GetMachineResponse {
		t.Helper()
		var machineID string
		require.NoError(t, sharedDB.QueryRowContext(t.Context(), `SELECT machine_id FROM agent WHERE agent_id = $1`, id.AgentID).Scan(&machineID))
		out, err := l.admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: commandActor("read_only"), MachineId: machineID})
		require.NoError(t, err)
		return out
	}

	// Agent chưa từng mở phiên thì chưa nhận lệnh được.
	out, err := l.api.CreateScanCommands(t.Context(), scanRequest(commandActor("administrator"), id.AgentID))
	require.NoError(t, err)
	require.Equal(t, "unsupported", out.GetTargets()[0].GetResult())
	require.False(t, machineOf().GetSupportsScan())

	require.False(t, openScanSession(t, g, scanKind).GetCommandsWaiting(), "chưa có lệnh nào")
	require.True(t, machineOf().GetSupportsScan())
	commandID := l.createScan(t, id.AgentID)
	got, standing := waiting(t, g)
	require.Equal(t, am.SessionStanding_SESSION_STANDING_CURRENT, standing)
	require.True(t, got, "đối chiếu bù cho thông báo bị mất")

	commands, err := l.fetch(t, g)
	require.NoError(t, err)
	require.Len(t, commands, 1)
	stored := l.command(t, commandID)
	require.Equal(t, commandID, commands[0].GetCommandId())
	require.Equal(t, uplink.ScanMode_SCAN_MODE_QUICK, commands[0].GetScan().GetMode())
	require.Equal(t, stored.GetExpiresAt().AsTime().UnixMilli(), commands[0].GetExpiresAtUnixMs())
	require.Equal(t, "sent", stored.GetState())
	require.NotNil(t, stored.GetSentAt())

	// Chưa có xác nhận thì vẫn là lệnh gửi được: lấy lại ra cùng mã, giờ gửi đầu
	// tiên giữ nguyên, chỉ giờ hoạt động cuối đổi.
	l.clock.forward(time.Minute)
	got, _ = waiting(t, g)
	require.True(t, got)
	again, err := l.fetch(t, g)
	require.NoError(t, err)
	require.Len(t, again, 1)
	require.Equal(t, commandID, again[0].GetCommandId())
	resent := l.command(t, commandID)
	require.Equal(t, stored.GetSentAt().AsTime(), resent.GetSentAt().AsTime())
	require.Greater(t, resent.GetLastActivityAt().AsTime().Sub(stored.GetLastActivityAt().AsTime()), 59*time.Second)

	// Phiên mới của cùng Agent thấy lệnh ngay lúc mở. Agent khai 33 loại vẫn mở được.
	kinds := []uplink.CommandKind{scanKind}
	for number := range uplink.CommandKind(32) {
		kinds = append(kinds, 100+number)
	}
	require.True(t, openScanSession(t, g, kinds...).GetCommandsWaiting())
	require.Equal(t, 32, countRows(t, managementOwnerDB, `SELECT cardinality(supported_commands) FROM agent WHERE agent_id = $1`, id.AgentID))

	// Agent lùi về bản không hỗ trợ: cả ba chỗ cùng không coi là gửi được, lệnh
	// giữ nguyên chờ tới hạn.
	require.False(t, openScanSession(t, g).GetCommandsWaiting())
	got, _ = waiting(t, g)
	require.False(t, got)
	none, err := l.fetch(t, g)
	require.NoError(t, err)
	require.Empty(t, none)
	require.False(t, machineOf().GetSupportsScan())
	require.Equal(t, "sent", l.command(t, commandID).GetState())

	// Quá hạn: không gửi nữa, dù chưa có lượt quét hạn nào chạy.
	require.True(t, openScanSession(t, g, scanKind).GetCommandsWaiting())
	l.clock.forward(25 * time.Hour)
	got, _ = waiting(t, g)
	require.False(t, got)
	require.False(t, openScanSession(t, g, scanKind).GetCommandsWaiting())
	none, err = l.fetch(t, g)
	require.NoError(t, err)
	require.Empty(t, none)
}

// TestFetchCommandsRefusesOtherSessions: chỉ đúng Gateway đang giữ phiên hiện
// hành lấy được lệnh. Bị từ chối thì lệnh vẫn ở Chờ gửi (LLD 9.3 mục 5.4, 10.1).
func TestFetchCommandsRefusesOtherSessions(t *testing.T) {
	t.Parallel()
	l := startCommandLab(t)
	token := l.createToken(t, 2)
	id, _ := enrolledAgent(t, l.lab, token)
	neighbor, _ := enrolledAgent(t, l.lab, token)
	epoch := newQueueEpoch()
	old := l.asGateway(t, "gateway-cu", id, epoch)
	openScanSession(t, old, scanKind)
	commandID := l.createScan(t, id.AgentID)
	state := "pending" // Trạng thái lệnh phải giữ nguyên sau mỗi lần bị từ chối.
	refuse := func(g *gatewayCaller, code codes.Code, reason string) {
		t.Helper()
		commands, err := l.fetch(t, g)
		requireCommandError(t, err, code, reason)
		require.Empty(t, commands)
		require.Equal(t, state, l.command(t, commandID).GetState())
	}
	// as trả bản sao của g với một thay đổi, để không đụng phiên đang giữ.
	as := func(g *gatewayCaller, edit func(*gatewayCaller)) *gatewayCaller {
		out := *g
		out.session = &am.SessionRef{AgentId: g.session.GetAgentId(), SessionId: g.session.GetSessionId()}
		edit(&out)
		return &out
	}

	refuse(as(old, func(g *gatewayCaller) { g.instance = "gateway-khac" }), codes.PermissionDenied, "FORBIDDEN")
	refuse(as(old, func(g *gatewayCaller) { g.session.SessionId = uuid.NewString() }), codes.PermissionDenied, "SESSION_CLOSED")
	refuse(as(old, func(g *gatewayCaller) { g.session.AgentId = neighbor.AgentID }), codes.PermissionDenied, "SESSION_CLOSED")
	refuse(as(old, func(g *gatewayCaller) { g.session.AgentId = uuid.NewString() }), codes.PermissionDenied, "SESSION_CLOSED")
	refuse(as(old, func(g *gatewayCaller) { g.session.AgentId = "KT-05" }), codes.InvalidArgument, "INVALID_REQUEST")

	// Phiên khác của Agent khác lấy được phần của nó, không thấy lệnh này.
	other := l.asGateway(t, "gateway-cu", neighbor, newQueueEpoch())
	openScanSession(t, other, scanKind)
	commands, err := l.fetch(t, other)
	require.NoError(t, err)
	require.Empty(t, commands)

	// Phiên bị thay: phiên cũ bị từ chối, phiên mới nhận lệnh.
	current := l.asGateway(t, "gateway-moi", id, epoch)
	require.True(t, openScanSession(t, current, scanKind).GetCommandsWaiting())
	refuse(old, codes.PermissionDenied, "REPLACED")
	got, standing := waiting(t, old)
	require.Equal(t, am.SessionStanding_SESSION_STANDING_REPLACED, standing)
	require.False(t, got, "phiên đã bị thay không được báo có lệnh")

	l.revoke(t, id.AgentID)
	state = "cancelled" // Thu hồi tự huỷ lệnh chờ (mục 5.4).
	refuse(current, codes.PermissionDenied, "CERT_REVOKED")
	got, standing = waiting(t, current)
	require.Equal(t, am.SessionStanding_SESSION_STANDING_CERT_REVOKED, standing)
	require.False(t, got)
}
