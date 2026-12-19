package integration

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// TestHelloResultSendFailureEndsSession kiểm ticket 20 mục 1: OpenSession
// đã commit phiên S nhưng Gateway không gửi được HelloResult vì Agent cắt
// stream đúng lúc đó. Gateway phải phát tin ngắt cho chính S lên agent.status
// thật, và Agent Management kết thúc đúng S.
//
// Cách gây lỗi: lời gọi GetUninstallSecret là bước cuối trước khi gửi
// HelloResult (Hello khai có hỗ trợ). Bộ bọc kết nối mTLS để lời gọi thật
// chạy xong, rồi huỷ stream phía Agent, chờ context của stream phía Gateway
// kết thúc và trả lỗi tạm thời. Khi Gateway gửi HelloResult thì transport
// đã đóng, nên lần gửi lỗi và Connect trả về trước dòng log "mở phiên".
func TestHelloResultSendFailureEndsSession(t *testing.T) {
	ctx := t.Context()
	broker := enrollmentAlertBroker(t)
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	l.stopAgentManagement()
	cfg := l.managementConfig
	cfg.KafkaBrokers = []string{broker} // Consumer agent.status thật của Agent Management.
	startEnrollmentAlertService(t, cfg)
	require.Eventually(t, func() bool {
		callCtx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		_, err := am.NewAgentManagementServiceClient(l.agentManagement).ListRevokedCertificates(callCtx, &am.ListRevokedCertificatesRequest{})
		return err == nil
	}, 10*time.Second, 50*time.Millisecond)
	bus, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		agentpresencecontract.Topic: {0: kgo.NewOffset().AtStart()}, // Đọc tin nối/ngắt độc lập với service.
	}))
	require.NoError(t, err)
	t.Cleanup(bus.Close)

	// streamCtx là context của stream phía Agent; cancelAgent mô phỏng Agent cắt.
	streamCtx, cancelAgent := context.WithCancel(ctx)
	defer cancelAgent()
	var (
		mu        sync.Mutex
		openedID  string                // session_id OpenSession trả cho Gateway.
		serverErr error                 // Lý do context phía Gateway kết thúc.
		injected  = make(chan struct{}) // Đóng khi bộ bọc đã gây lỗi xong.
		once      sync.Once
	)
	logFile, err := os.Create(filepath.Join(t.TempDir(), "gateway.log"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = logFile.Close() })
	opts := l.gatewayOptions
	opts.InstanceID = "hello-result-failure"                                                        // Khoá tin agent.status của Gateway thử.
	opts.Log = slog.New(slog.NewTextHandler(logFile, &slog.HandlerOptions{Level: slog.LevelDebug})) // Đọc lại để biết phiên không tới "mở phiên".
	opts.AgentManagement = checkRPC{invoke: func(callCtx context.Context, method string, _, out any, err error) error {
		switch {
		case method == am.AgentManagementService_OpenSession_FullMethodName && err == nil:
			mu.Lock()
			openedID = out.(*am.OpenSessionResponse).GetSessionId()
			mu.Unlock()
		case method == am.AgentManagementService_GetUninstallSecret_FullMethodName:
			once.Do(func() {
				cancelAgent()
				// callCtx là con của context stream phía Gateway: nó kết thúc
				// khi Gateway thấy Agent cắt, không phải do hạn 5 giây.
				<-callCtx.Done()
				// Transport ServeHTTP của gRPC đóng ngay sau khi huỷ context; chờ thêm để
				// lần gửi HelloResult chắc chắn gặp transport đã đóng.
				time.Sleep(200 * time.Millisecond)
				mu.Lock()
				serverErr = callCtx.Err()
				mu.Unlock()
				close(injected)
			})
			// Trả lỗi tạm thời thay cho offer: Gateway ghi DEFERRED và không
			// giữ offer, nên nếu HelloResult gửi được thì log chắc chắn có
			// "mở phiên". Thiếu dòng đó chỉ còn khả năng lần gửi đã lỗi.
			return status.Error(codes.Unavailable, "lỗi gây ra trong ca thử")
		}
		return err
	}}
	gateway := replacementGateway(t, l, opts, broker, time.Minute)

	epoch, err := st.QueueEpoch(ctx)
	require.NoError(t, err)
	stream, err := uplink.NewAgentSessionClient(ticket19Dial(t, gateway, id)).Connect(streamCtx)
	require.NoError(t, err)
	require.NoError(t, stream.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_Hello{Hello: &uplink.Hello{
		InstallId: id.InstallID, MachineGuid: l.storedAgent(t, id.AgentID).machineGUID, QueueEpoch: epoch,
		SupportsUninstallSecret: true, // Để Gateway gọi GetUninstallSecret ngay trước HelloResult.
	}}}))
	select {
	case <-injected:
	case <-time.After(10 * time.Second):
		t.Fatal("Gateway không tới bước ngay trước HelloResult")
	}
	_, err = stream.Recv()
	require.Error(t, err, "Agent đã cắt nên không được nhận HelloResult")
	mu.Lock()
	sessionID, cause := openedID, serverErr
	mu.Unlock()
	require.NotEmpty(t, sessionID)
	require.ErrorIs(t, cause, context.Canceled, "context Gateway phải kết thúc vì Agent cắt, không vì hết hạn")

	// Tin nối rồi tin ngắt trên agent.status đều mang đúng S.
	connected := readReplacementPresence(t, bus, id.AgentID, opts.InstanceID, am.AgentPresenceKind_AGENT_PRESENCE_KIND_CONNECTED)
	require.Equal(t, sessionID, connected.GetSession().GetSessionId())
	disconnected := readReplacementPresence(t, bus, id.AgentID, opts.InstanceID, am.AgentPresenceKind_AGENT_PRESENCE_KIND_DISCONNECTED)
	require.Equal(t, sessionID, disconnected.GetSession().GetSessionId())

	// Agent Management kết thúc đúng S qua consumer thật.
	require.Eventually(t, func() bool {
		var reason string
		return managementOwnerDB.QueryRowContext(ctx, `
			SELECT COALESCE(ended_reason, '') FROM agent_session
			WHERE session_id = $1 AND agent_id = $2 AND ended_at IS NOT NULL`, sessionID, id.AgentID).Scan(&reason) == nil &&
			reason == "disconnected"
	}, 12*time.Second, 50*time.Millisecond)
	logs, err := os.ReadFile(logFile.Name())
	require.NoError(t, err)
	require.False(t, strings.Contains(string(logs), `msg="mở phiên"`), "Gateway không được coi phiên đã mở khi HelloResult chưa gửi được")
}
