package integration

import (
	"context"
	"encoding/hex"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Đường khôi phục trọn vẹn (LLD 9.4 mục 6.1): Agent Management, Agent Gateway, Redpanda và Agent giả lập có đĩa giả đều là
// thật, bài thử chỉ đóng vai API Gateway.

// lostExceptionReports làm mất các báo cáo policy đầu tiên nói Agent đã dùng một danh sách ngoại lệ có mục, trước khi
// chúng tới Agent Management.
type lostExceptionReports struct {
	grpc.ClientConnInterface
	left atomic.Int32 // Số báo cáo còn phải làm mất.
}

func (c *lostExceptionReports) Invoke(ctx context.Context, method string, req, out any, opts ...grpc.CallOption) error {
	if report, ok := req.(*am.ReportPolicyRequest); ok {
		for _, section := range report.GetSections() {
			if section.GetSection() == uplink.PolicySection_POLICY_SECTION_FILE_EXCEPTIONS && hex.EncodeToString(section.GetAppliedDigest()) != hex.EncodeToString(digestOf("")) &&
				c.left.Add(-1) >= 0 {
				return errors.New("mất báo cáo")
			}
		}
	}
	return c.ClientConnInterface.Invoke(ctx, method, req, out, opts...)
}

// TestRestoreReachesAgentAfterLostReports: tệp bị cách ly hiện ở danh sách của server; khôi phục thì Agent nhận ngoại lệ
// trước rồi mới nhận lệnh, dù hai báo cáo "đã áp ngoại lệ" bị mất. Tệp về chỗ cũ và mở được. Gỡ ngoại lệ thì lần mở sau bị
// cách ly lại.
func TestRestoreReachesAgentAfterLostReports(t *testing.T) {
	t.Parallel()
	const path = `C:\KeToan\bin\hoadon.dll`
	p := startScanPath(t)
	files := quarantineLabOn(t, p.commandLab)
	opts := p.gateway.gatewayOptions
	lossy := &lostExceptionReports{} // replacementGateway gắn kết nối thật vào.
	lossy.left.Store(2)
	opts.AgentManagement = lossy
	p.gateway = replacementGateway(t, p.lab, opts, p.bus.broker, 200*time.Millisecond)

	id, st := enrolledAgent(t, p.lab, p.createToken(t, 1))
	_, err := st.PutFile(t.Context(), agentsim.DiskFile{Path: path, Content: []byte("hoa don"), Detection: "LabTrojan"})
	require.NoError(t, err)
	cfg := p.gateway.simConfig("")
	cfg.ReplyTimeout = sessionTimeout
	cfg.Commands = &agentsim.CommandSupport{Scan: func(context.Context, agentsim.ScanRequest) (agentsim.ScanOutcome, error) {
		return agentsim.ScanOutcome{}, errors.New("bài này không quét")
	}}
	cfg.Policy, cfg.Files = &agentsim.PolicySupport{}, &agentsim.FileSupport{}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- agentsim.Hold(ctx, cfg, id, st, nil) }()
	t.Cleanup(func() {
		cancel()
		<-done //nolint:errcheck // Hold trả lỗi của ctx vừa huỷ; bài chỉ chờ nó thoát.
	})

	open := func() agentsim.FileAccess {
		t.Helper()
		got, err := st.OpenFile(t.Context(), path)
		require.NoError(t, err)
		return got
	}
	held := func(want ...string) {
		t.Helper()
		require.Eventually(t, func() bool {
			out, err := files.files.ListQuarantineItems(t.Context(), &am.ListQuarantineItemsRequest{Actor: commandActor("read_only"), AgentId: id.AgentID})
			if err != nil || len(out.GetItems()) != len(want) {
				return false
			}
			for i, item := range out.GetItems() {
				if item.GetItemId() != want[i] || item.GetPath() != path {
					return false
				}
			}
			return true
		}, 20*time.Second, 50*time.Millisecond, "chờ danh sách cách ly thành %v", want)
	}
	first := open()
	require.Equal(t, agentsim.AccessQuarantined, first.Result)
	held(first.ItemID)

	commandID := files.restore(t, id.AgentID, first.ItemID)
	p.awaitState(t, commandID, "succeeded") // EXCEPTION_MISSING nếu lệnh tới trước danh sách ngoại lệ.
	require.Negative(t, lossy.left.Load(), "đủ hai báo cáo đã bị mất, và có báo cáo sau đó")
	held()
	require.Equal(t, []string{first.SHA256}, files.exceptions(t, id.AgentID))
	require.Equal(t, agentsim.AccessAllowed, open().Result, "tệp ở chỗ cũ và được phép")

	sum, err := hex.DecodeString(first.SHA256)
	require.NoError(t, err)
	require.NoError(t, files.remove(t, commandActor("soc_analyst"), id.AgentID, sum))
	var again agentsim.FileAccess
	require.Eventually(t, func() bool { again = open(); return again.Result == agentsim.AccessQuarantined }, 20*time.Second, 50*time.Millisecond)
	held(again.ItemID)
}

// TestOpenSessionSeesRestoreFreedByHello: Agent áp danh sách ngoại lệ rồi mất kết nối trước khi báo. Hello của phiên sau nói
// nó đang dùng đúng danh sách, nên chính OpenSession phải thấy lệnh khôi phục gửi được; tìm lệnh trước khi lưu tình trạng
// policy thì Agent phải đợi thêm một lần đối chiếu (LLD 9.4 mục 6.1).
func TestOpenSessionSeesRestoreFreedByHello(t *testing.T) {
	t.Parallel()
	l := startQuarantineLab(t)
	id, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
	g := l.asGateway(t, "gateway-mo-lai", id, newQueueEpoch())
	openScanSession(t, g, scanKind, restoreKind)
	declareRestore(t, id.AgentID)
	hold(t, id.AgentID, "q-1", contentHash("hoadon.dll"))
	l.restore(t, id.AgentID, "q-1")
	var digest []byte
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(),
		`SELECT digest FROM agent_exception_target WHERE agent_id = $1`, id.AgentID).Scan(&digest))

	reopen := func(applied []byte) *am.OpenSessionResponse {
		t.Helper()
		out, err := g.client.OpenSession(t.Context(), &am.OpenSessionRequest{
			AgentId: g.id.AgentID, CertificateSerialHex: g.record.serialHex, GatewayInstanceId: g.instance,
			InstallId: g.id.InstallID, MachineGuid: g.record.machineGUID, QueueEpoch: g.epoch,
			SupportedCommands: []uplink.CommandKind{scanKind, restoreKind}, HelloObservedAtUnixMs: time.Now().UnixMilli(),
			PolicySections: []*uplink.PolicySectionStatus{{Section: uplink.PolicySection_POLICY_SECTION_FILE_EXCEPTIONS, AppliedDigest: applied}},
		})
		require.NoError(t, err)
		return out
	}
	require.False(t, reopen(digestOf("")).GetCommandsWaiting(), "Agent còn dùng danh sách trống")
	require.True(t, reopen(digest).GetCommandsWaiting())
}
