package integration

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
)

// heldScan cho bài thử điều khiển lúc lần quét xong. Mỗi giá trị gửi vào release
// kết thúc một lần quét.
func (p *scanPath) heldScan() (release chan struct{}) {
	release = make(chan struct{})
	p.scan = func(ctx context.Context) error {
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return release
}

// restartGateway mở lại Gateway ở cùng địa chỉ, như container được dựng lại.
// change sửa cấu hình của bản mới; nil thì giữ nguyên.
func (p *scanPath) restartGateway(t *testing.T, change func(*agentgateway.Options)) {
	t.Helper()
	opts := p.gateway.gatewayOptions
	if change != nil {
		change(&opts)
	}
	_, _, p.gateway.crashGateway = serveLabGatewayAt(t, opts, p.gateway.gatewayAddr)
}

// TestCommandSurvivesLostFetchReply: Agent Management đã chuyển lệnh sang Đã gửi
// nhưng Gateway không nhận được câu trả lời. Lần đối chiếu sau gửi lại cùng mã và
// Agent quét đúng một lần.
func TestCommandSurvivesLostFetchReply(t *testing.T) {
	t.Parallel()
	p := startScanPath(t)
	var fetches atomic.Int32
	opts := p.gateway.gatewayOptions
	opts.AgentManagement = checkRPC{invoke: func(_ context.Context, method string, _, _ any, err error) error {
		if method == am.AgentCommandService_FetchCommands_FullMethodName && err == nil && fetches.Add(1) <= 3 {
			return errors.New("mất câu trả lời")
		}
		return err
	}}
	p.gateway = replacementGateway(t, p.lab, opts, p.bus.broker, 200*time.Millisecond)
	id, st := enrolledAgent(t, p.lab, p.createToken(t, 1))
	p.hold(t, id, st)
	commandID := p.createScan(t, id.AgentID)
	p.awaitState(t, commandID, "succeeded")
	require.Greater(t, fetches.Load(), int32(3))
	require.EqualValues(t, 1, p.scans.Load())
}

// TestCommandSurvivesServerRestarts: Gateway rồi Agent Management bị giết khi Agent
// đang quét, và Agent quét xong lúc Gateway chưa có lại. Kết quả vẫn tới và Agent
// không quét lần hai dù server gửi lại lệnh.
func TestCommandSurvivesServerRestarts(t *testing.T) {
	t.Parallel()
	p := startScanPath(t)
	release := p.heldScan()
	id, st := enrolledAgent(t, p.lab, p.createToken(t, 1))
	p.hold(t, id, st)

	first := p.createScan(t, id.AgentID)
	p.awaitState(t, first, "running")
	p.gateway.crashGateway()
	release <- struct{}{} // Quét xong lúc không có Gateway.
	p.restartGateway(t, nil)
	p.awaitState(t, first, "succeeded")

	second := p.createScan(t, id.AgentID)
	p.awaitState(t, second, "running")
	p.stopAgentManagement()
	release <- struct{}{} // Quét xong lúc Agent Management không trả lời.
	p.restartAgentManagement(t)
	require.Eventually(t, func() bool { // Kết nối tới Agent Management vừa mở lại cần nối lại.
		out, err := p.api.GetCommand(t.Context(), &am.GetCommandRequest{Actor: commandActor("administrator"), CommandId: second})
		return err == nil && out.GetCommand().GetState() == "succeeded"
	}, 60*time.Second, 100*time.Millisecond)
	require.EqualValues(t, 2, p.scans.Load())
}

// TestCommandInterruptedByAgentStop: Agent dừng giữa lúc quét, mở lại thì báo Bị
// gián đoạn, không tự quét lại; người dùng bấm quét lại được.
func TestCommandInterruptedByAgentStop(t *testing.T) {
	t.Parallel()
	p := startScanPath(t)
	release := p.heldScan()
	id, st := enrolledAgent(t, p.lab, p.createToken(t, 1))
	stop := p.hold(t, id, st)
	commandID := p.createScan(t, id.AgentID)
	p.awaitState(t, commandID, "running")
	stop()
	require.Equal(t, "running", p.command(t, commandID).GetState(), "Agent tắt thì server chưa biết gì thêm")

	p.hold(t, id, st)
	p.awaitState(t, commandID, "interrupted")
	require.Equal(t, "agent_stopped", p.command(t, commandID).GetReason())
	require.EqualValues(t, 1, p.scans.Load(), "không tự quét lại")
	again := p.createScan(t, id.AgentID)
	p.awaitState(t, again, "running")
	release <- struct{}{}
	p.awaitState(t, again, "succeeded")
}

// TestCommandResultWaitsForNewGateway: Gateway bị lùi về bản chưa nhận kết quả
// lệnh khi Agent đang quét. Agent giữ kết quả, phiên và luồng khác vẫn chạy, và
// kết quả tới khi có lại Gateway mới.
func TestCommandResultWaitsForNewGateway(t *testing.T) {
	t.Parallel()
	p := startScanPath(t)
	release := p.heldScan()
	id, st := enrolledAgent(t, p.lab, p.createToken(t, 1))
	p.hold(t, id, st)
	commandID := p.createScan(t, id.AgentID)
	p.awaitState(t, commandID, "running")

	p.gateway.crashGateway()
	p.restartGateway(t, func(old *agentgateway.Options) { old.CommandResultWriter = nil })
	release <- struct{}{}
	enqueueKT05(t, st)
	require.Eventually(t, func() bool { // Telemetry vẫn đi: phiên không đóng vì luồng kết quả bị từ chối.
		progress, err := st.Progress(t.Context(), uplink.Stream_STREAM_TELEMETRY)
		return err == nil && progress.AckedSeq == 3
	}, 30*time.Second, 50*time.Millisecond)
	require.Equal(t, "running", p.command(t, commandID).GetState())

	p.gateway.crashGateway()
	p.restartGateway(t, nil)
	p.awaitState(t, commandID, "succeeded")
	require.EqualValues(t, 1, p.scans.Load())
}

// brokenResults là bộ ghi agent.cmdresult hỏng cho tới khi down được tắt.
type brokenResults struct {
	agentgateway.CommandResultWriter
	down atomic.Bool
}

// WriteCommandResults báo broker lỗi khi down, còn lại ghi thật.
func (b *brokenResults) WriteCommandResults(ctx context.Context, results []*am.AgentCommandResult) error {
	if b.down.Load() {
		return errors.New("broker không xác nhận")
	}
	return b.CommandResultWriter.WriteCommandResults(ctx, results)
}

// TestCommandIsScannedOnceWhileAckIsLost: Agent đã nhận và đang quét, nhưng xác
// nhận không tới được server, nên server gửi lại lệnh ở mỗi lần đối chiếu và ở
// phiên mới. Agent chỉ quét một lần, và kết quả tới khi broker sống lại.
func TestCommandIsScannedOnceWhileAckIsLost(t *testing.T) {
	t.Parallel()
	p := startScanPath(t)
	release := p.heldScan()
	broken := &brokenResults{CommandResultWriter: p.gateway.gatewayOptions.CommandResultWriter}
	broken.down.Store(true)
	var pushed atomic.Int32 // Số lần lệnh được giao lại cho Gateway.
	opts := p.gateway.gatewayOptions
	opts.CommandResultWriter = broken
	opts.AgentManagement = checkRPC{invoke: func(_ context.Context, method string, _, out any, err error) error {
		if method == am.AgentCommandService_FetchCommands_FullMethodName && err == nil {
			pushed.Add(int32(len(out.(*am.FetchCommandsResponse).GetCommands()))) // #nosec G115 -- nhiều nhất một lệnh
		}
		return err
	}}
	p.gateway = replacementGateway(t, p.lab, opts, p.bus.broker, 200*time.Millisecond)
	id, st := enrolledAgent(t, p.lab, p.createToken(t, 1))
	stop := p.hold(t, id, st)
	commandID := p.createScan(t, id.AgentID)
	awaitPushes := func(n int32) {
		t.Helper()
		want := pushed.Load() + n
		require.Eventually(t, func() bool { return pushed.Load() >= want }, 20*time.Second, 20*time.Millisecond)
	}
	awaitPushes(3)
	release <- struct{}{} // Quét xong, kết quả cũng chưa gửi được.
	awaitPushes(3)
	stop()
	p.startAgent(t, id, st) // Khởi động lại: server vẫn gửi lại lệnh đã quét.
	awaitPushes(3)
	require.Equal(t, "sent", p.command(t, commandID).GetState())
	require.EqualValues(t, 1, p.scans.Load())

	broken.down.Store(false)
	p.awaitState(t, commandID, "succeeded")
	require.EqualValues(t, 1, p.scans.Load())
}
