package integration

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Agent Management quyết định mốc trong HelloResult (ADR 0010): Agent mới
// nhận mốc 0 cho cả năm luồng theo epoch của Hello, qua hợp đồng nội bộ lẫn
// qua Gateway. Mốc Agent báo cao hơn vẫn bị bỏ qua như Phase 1; đối chiếu
// mốc lùi thuộc ticket 03 (06.1 "Mở phiên và đối chiếu mốc").
func TestOpenSessionReturnsReceiveCursors(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	gw := l.asGateway(t, "gateway-a", id, queueEpochOf(t, st))

	out, err := gw.open(&uplink.Cursor{Stream: uplink.Stream_STREAM_TELEMETRY, AckedSeq: 7})
	require.NoError(t, err)
	requireCursors(t, out.GetReceived(), 0, 0, 0, 0, 0)

	session := openSession(t, l, id, st)
	requireCursors(t, session.Hello.GetReceived(), 0, 0, 0, 0, 0)
}

// Mốc trong Ack là mốc Agent Management đã commit: KT-05 nhận Ack 3 qua
// Gateway, rồi một Gateway khác mở phiên cùng hàng đợi và thấy mốc 3 (ADR
// 0010: Gateway không giữ bản sao có quyền quyết định mốc).
func TestAckedCursorIsOwnedByAgentManagement(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	enqueueKT05(t, st)
	session := openSession(t, l, id, st)
	flushed, err := session.Flush(context.Background())
	require.NoError(t, err)
	require.Equal(t, agentsim.FlushResult{Batches: 1, Acked: 3, AckedSeq: 3}, flushed)
	session.Close()

	out, err := l.asGateway(t, "gateway-b", id, queueEpochOf(t, st)).open()
	require.NoError(t, err)
	requireCursors(t, out.GetReceived(), 3, 0, 0, 0, 0)
}

// Gateway chưa nâng cấp không gửi queue_epoch nên không mở được phiên, để
// chỉ Agent Management quyết định mốc sau nâng cấp (ADR 0010, Q14).
func TestOpenSessionRequiresQueueEpoch(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, _ := enrolledAgent(t, l, l.createToken(t, 1))
	_, err := l.asGateway(t, "gateway-cu", id, nil).open()
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}

// gatewayCaller gọi thẳng hợp đồng nội bộ của Agent Management bằng danh
// tính Agent Gateway, như một tiến trình Gateway riêng. Test dùng nó khi cần
// dừng giữa giữ chỗ và xác nhận, điều Gateway thật chưa cho chen vào trước
// khi có adapter ghi bus (ticket 02).
type gatewayCaller struct {
	t        *testing.T
	client   am.AgentManagementServiceClient
	instance string            // gateway_instance_id, phân biệt hai "Gateway".
	id       agentsim.Identity // Bản cài đã đăng ký.
	record   storedAgent       // Số sê-ri và GUID đã lưu, như Gateway đọc từ chứng chỉ và Hello.
	epoch    []byte            // queue_epoch của Hello.
	session  *am.SessionRef    // Phiên do open cấp; nil trước khi mở.
}

// asGateway dựng gatewayCaller cho bản cài id với ID tiến trình instance và
// queue_epoch epoch (nil để thử Gateway cũ không gửi epoch).
func (l *lab) asGateway(t *testing.T, instance string, id agentsim.Identity, epoch []byte) *gatewayCaller {
	t.Helper()
	return &gatewayCaller{
		t: t, client: am.NewAgentManagementServiceClient(l.agentManagement), instance: instance,
		id: id, record: l.storedAgent(t, id.AgentID), epoch: epoch,
	}
}

// open gọi OpenSession với mốc Agent báo lastSeen, nhớ phiên được cấp.
// Trả kết quả và lỗi gRPC nguyên văn.
func (g *gatewayCaller) open(lastSeen ...*uplink.Cursor) (*am.OpenSessionResponse, error) {
	g.t.Helper()
	out, err := g.client.OpenSession(context.Background(), &am.OpenSessionRequest{
		AgentId: g.id.AgentID, CertificateSerialHex: g.record.serialHex, // Như từ chứng chỉ mTLS.
		GatewayInstanceId: g.instance, InstallId: g.id.InstallID, MachineGuid: g.record.machineGUID,
		QueueEpoch: g.epoch, LastSeenAck: lastSeen,
	})
	if err == nil {
		g.session = &am.SessionRef{AgentId: g.id.AgentID, SessionId: out.GetSessionId()}
	}
	return out, err
}

// queueEpochOf đọc queue_epoch của máy giả lập st (tạo mới nếu chưa có).
func queueEpochOf(t *testing.T, st *agentsim.State) []byte {
	t.Helper()
	epoch, err := st.QueueEpoch(context.Background())
	require.NoError(t, err)
	require.Len(t, epoch, uplinkcontract.QueueEpochBytes)
	return epoch
}

// newQueueEpoch sinh queue_epoch 16 byte cho lời gọi OpenSession trực tiếp
// của test không gắn với hàng đợi của một máy giả lập.
func newQueueEpoch() []byte {
	epoch := uuid.New()
	return epoch[:]
}

// requireCursors kiểm got là mốc của đủ năm luồng theo thứ tự enum Stream
// (TELEMETRY, ALERT, SCAN, STATUS, COMMAND_RESULT) với giá trị want.
func requireCursors(t *testing.T, got []*uplink.Cursor, want ...int64) {
	t.Helper()
	require.Len(t, got, len(want))
	for i, c := range got {
		require.Equal(t, uplink.Stream(i+1), c.GetStream(), "luồng ở vị trí %d", i)
		require.Equal(t, want[i], c.GetAckedSeq(), fmt.Sprintf("mốc luồng %s", c.GetStream()))
	}
}
