package integration

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
)

// scanPath nối cả đường lệnh bằng thành phần thật: Agent Management với
// PostgreSQL, Agent Gateway, Redpanda và Agent giả lập giữ phiên lâu dài. Bài
// thử chỉ đóng vai API Gateway.
type scanPath struct {
	*commandLab
	gateway *lab                        // Cổng Agent đối chiếu phiên theo nhịp ngắn.
	bus     *resultBus                  // Broker mang kết quả lệnh.
	scans   atomic.Int32                // Số lần bộ quét của mọi Agent được gọi.
	scan    func(context.Context) error // Việc bộ quét làm trước khi trả kết quả; nil là xong ngay.
}

// startScanPath dựng đường lệnh. Đối chiếu phiên chạy mỗi 200 ms thay cho 60
// giây, nên không bài nào phải chờ một thông báo bị mất.
func startScanPath(t *testing.T) *scanPath {
	t.Helper()
	p := &scanPath{commandLab: startCommandLab(t), bus: startResultBus(t)}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	createTopic(t, p.bus.broker, rawcontract.Topic)
	createTopic(t, p.bus.broker, rawcontract.ScanTopic)
	p.bus.startResults(t, sharedDB, log)
	p.bus.startLastScans(t)
	results, err := agentgateway.NewKafkaBusWriter([]string{p.bus.broker})
	require.NoError(t, err)
	t.Cleanup(results.Close)
	opts := p.gatewayOptions
	opts.InstanceID = "duong-lenh"
	opts.CommandResultWriter = results
	opts.RawWriter = results // Báo cáo quét và phát hiện lên cùng broker, để đọc lại.
	p.gateway = replacementGateway(t, p.lab, opts, p.bus.broker, 200*time.Millisecond)
	return p
}

// hold chạy Agent giả lập nhận lệnh và chờ nó gửi hết hàng đợi lần đầu. Trả hàm
// dừng như startAgent.
func (p *scanPath) hold(t *testing.T, id agentsim.Identity, st *agentsim.State) (stop func()) {
	t.Helper()
	ready, stop := p.startAgent(t, id, st)
	select {
	case err := <-ready:
		require.NoError(t, err, "Agent dừng trước khi gửi hết hàng đợi")
	case <-time.After(60 * time.Second):
		t.Fatal("Agent không gửi hết được hàng đợi")
	}
	return stop
}

// startAgent chạy Agent giả lập nhận lệnh mà không chờ gì, cho bài thử có phần
// server đang hỏng.
//
// Trả ready nhận nil khi Agent đã gửi hết hàng đợi lần đầu, hoặc lỗi khi Agent
// dừng trước đó; và hàm dừng, chờ tới khi Agent thoát hẳn, gọi nhiều lần được.
func (p *scanPath) startAgent(t *testing.T, id agentsim.Identity, st *agentsim.State) (ready <-chan error, stop func()) {
	t.Helper()
	cfg := p.gateway.simConfig("")
	cfg.ReplyTimeout = sessionTimeout
	cfg.Commands = &agentsim.CommandSupport{Scan: func(ctx context.Context, req agentsim.ScanRequest) (agentsim.ScanOutcome, error) {
		p.scans.Add(1)
		if p.scan != nil {
			if err := p.scan(ctx); err != nil {
				return agentsim.ScanOutcome{}, err
			}
		}
		return agentsim.ScanOutcome{ScanID: "S-" + req.CommandID, NumFiles: 48213, NumDetections: 1}, nil
	}}
	ctx, cancel := context.WithCancel(t.Context())
	reached, done := make(chan error, 2), make(chan struct{})
	var ended error // Chỉ đọc sau khi done đóng.
	go func() {
		defer close(done)
		ended = agentsim.Hold(ctx, cfg, id, st, func(agentsim.DeliverReport) error { reached <- nil; return nil })
		reached <- ended
	}()
	stop = func() {
		cancel()
		<-done
		require.NoError(t, ended)
	}
	t.Cleanup(stop)
	return reached, stop
}

// awaitState chờ lệnh tới trạng thái state.
func (p *scanPath) awaitState(t *testing.T, commandID, state string) {
	t.Helper()
	require.Eventually(t, func() bool { return p.command(t, commandID).GetState() == state },
		15*time.Second, 50*time.Millisecond, "chờ lệnh thành %s, đang %s", state, p.command(t, commandID).GetState())
}

// TestScanCommandReachesAgentAndReturnsOutcome: lệnh cho Agent đang online đi
// tới Agent, được quét đúng một lần, và số liệu có ngay khi lệnh thành Xong.
// Lệnh thứ hai trong lúc quét trả lệnh đang có; quét xong thì tạo được lệnh mới.
func TestScanCommandReachesAgentAndReturnsOutcome(t *testing.T) {
	p := startScanPath(t)
	release := make(chan struct{})
	p.scan = func(ctx context.Context) error {
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	id, st := enrolledAgent(t, p.lab, p.createToken(t, 1))
	p.hold(t, id, st)
	commandID := p.createScan(t, id.AgentID)
	p.awaitState(t, commandID, "running")
	again, err := p.api.CreateScanCommands(t.Context(), scanRequest(commandActor("soc_analyst"), id.AgentID))
	require.NoError(t, err)
	require.Equal(t, "existing", again.GetTargets()[0].GetResult())
	require.Equal(t, commandID, again.GetTargets()[0].GetCommandId())

	close(release)
	p.awaitState(t, commandID, "succeeded")
	done := p.command(t, commandID)
	require.EqualValues(t, 48213, done.GetNumFiles())
	require.EqualValues(t, 1, done.GetNumDetections())
	require.Equal(t, "S-"+commandID, done.GetScanId())
	require.NotNil(t, done.GetSentAt())
	require.NotNil(t, done.GetReceivedAt())
	require.False(t, done.GetFinishedAt().AsTime().Before(done.GetStartedAt().AsTime()))
	require.EqualValues(t, 1, p.scans.Load())
	last := p.awaitLastScan(t, id.AgentID, 48213)
	require.Equal(t, "command", last.GetSource())
	require.Equal(t, commandID, last.GetCommandId())

	require.NotEqual(t, commandID, p.createScan(t, id.AgentID))
}

// TestScanCommandReportsEngineFailure: bộ quét lỗi thì lệnh thành Lỗi kèm lý do
// và lời giải thích của Agent; lệnh sau vẫn tạo được.
func TestScanCommandReportsEngineFailure(t *testing.T) {
	p := startScanPath(t)
	p.scan = func(context.Context) error { return errors.New("không mở được cơ sở dữ liệu mẫu") }
	id, st := enrolledAgent(t, p.lab, p.createToken(t, 1))
	p.hold(t, id, st)
	commandID := p.createScan(t, id.AgentID)
	p.awaitState(t, commandID, "failed")
	failed := p.command(t, commandID)
	require.Equal(t, "scan_engine", failed.GetReason())
	require.Equal(t, "không mở được cơ sở dữ liệu mẫu", failed.GetDetail())
	require.Nil(t, failed.NumFiles)
	require.Nil(t, p.lastScan(t, id.AgentID), "quét hỏng thì không có báo cáo quét")
	require.NotEqual(t, commandID, p.createScan(t, id.AgentID))
}

// TestScanCommandWaitsForOfflineAgent: Máy tắt thì lệnh chờ, và được quét ngay
// khi Agent mở phiên trong hạn. Agent bản cũ, không khai nhận lệnh, bị từ chối
// lúc tạo và không bao giờ nhận frame lạ.
func TestScanCommandWaitsForOfflineAgent(t *testing.T) {
	p := startScanPath(t)
	token := p.createToken(t, 2)
	id, st := enrolledAgent(t, p.lab, token)
	p.hold(t, id, st)() // Mở phiên một lần để server biết Agent nhận được lệnh.
	commandID := p.createScan(t, id.AgentID)
	require.Equal(t, "pending", p.command(t, commandID).GetState())
	p.hold(t, id, st)
	p.awaitState(t, commandID, "succeeded")
	require.EqualValues(t, 1, p.scans.Load())

	old, oldState := enrolledAgent(t, p.lab, token)
	session := openSession(t, p.gateway, old, oldState)
	out, err := p.api.CreateScanCommands(t.Context(), scanRequest(commandActor("administrator"), old.AgentID))
	require.NoError(t, err)
	require.Equal(t, "unsupported", out.GetTargets()[0].GetResult())
	requireAck(t, sendBatch(t, session, 1, telemetryItems(t, 1, 3)), 3)
	progress, err := oldState.Progress(t.Context(), uplink.Stream_STREAM_COMMAND_RESULT)
	require.NoError(t, err)
	require.Zero(t, progress.LastSeq)
}

// TestScanCommandRespectsServerDeadline: hạn 1 giờ, Máy tắt. Bật lại sau 30 phút
// thì quét. Bật lại sau 2 giờ thì không nhận lệnh, dù đồng hồ của Máy không hề đổi:
// hạn chỉ tính theo giờ server. Lệnh cũ Đã gửi mà quá hạn không chặn lệnh mới (Đ5).
func TestScanCommandRespectsServerDeadline(t *testing.T) {
	p := startScanPath(t)
	token := p.createToken(t, 2)
	hourly := func(agentID string) string {
		request := scanRequest(commandActor("administrator"), agentID)
		request.ExpiresInSeconds = 3600
		out, err := p.api.CreateScanCommands(t.Context(), request)
		require.NoError(t, err)
		require.Equal(t, "created", out.GetTargets()[0].GetResult())
		return out.GetTargets()[0].GetCommandId()
	}
	inTime, inTimeState := enrolledAgent(t, p.lab, token)
	late, lateState := enrolledAgent(t, p.lab, token)
	p.hold(t, inTime, inTimeState)() // Khai khả năng nhận lệnh rồi tắt máy.
	p.hold(t, late, lateState)()
	inTimeID, lateID := hourly(inTime.AgentID), hourly(late.AgentID)

	p.clock.forward(30 * time.Minute)
	p.hold(t, inTime, inTimeState)
	p.awaitState(t, inTimeID, "succeeded")

	p.clock.forward(90 * time.Minute)
	p.hold(t, late, lateState)
	next := hourly(late.AgentID) // Agent đang online: lệnh mới tới được chứng tỏ lệnh cũ đã bị bỏ qua.
	p.awaitState(t, next, "succeeded")
	require.Equal(t, "expired", p.command(t, lateID).GetState())
	require.EqualValues(t, 2, p.scans.Load())

	// Agent nhận rồi im: lệnh ở Đã gửi, quá hạn thì tạo được lệnh mới ngay.
	silent, _ := p.scanAgents(t, 1)
	stuck := hourly(silent[0])
	_, err := managementOwnerDB.ExecContext(t.Context(), `UPDATE agent_command SET state = 'sent', sent_at = created_at WHERE command_id = $1`, stuck)
	require.NoError(t, err)
	p.clock.forward(2 * time.Hour)
	require.NotEqual(t, stuck, hourly(silent[0]))
	require.Equal(t, "unknown", p.command(t, stuck).GetState())
}
