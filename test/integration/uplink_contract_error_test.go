package integration

import (
	"context"
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Agent Management từ chối yêu cầu uplink vì trái hợp đồng (INVALID_ARGUMENT,
// reason INVALID_REQUEST), như khi Gateway và Agent Management lệch phiên
// bản trong lúc nâng cấp cuốn. Đây là lỗi vĩnh viễn (CODING_STANDARDS "Thử
// lại có giới hạn"): Gateway không được trả RETRY_LATER để Agent gửi lại
// cùng lô mãi, mà ghi log, đếm vào
// edr_agent_gateway_uplink_contract_errors_total và đóng phiên
// SERVER_UNAVAILABLE kèm thời gian chờ. Cả lô lẫn GapNotice đều theo cách đó.
func TestGatewayClosesSessionOnAgentManagementContractError(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	token := l.createToken(t, 2)

	// Gateway riêng của ca: kết nối tới Agent Management bị bọc để
	// ReserveUplink và DeclareGap trả lỗi trái hợp đồng, registry riêng để
	// đọc bộ đếm.
	reg := prometheus.NewRegistry()
	opts := l.gatewayOptions
	opts.InstanceID = "contract-" + t.Name()
	opts.Metrics = reg
	opts.AgentManagement = checkRPC{ClientConnInterface: l.agentManagement, invoke: func(_ context.Context, method string, _, _ any, err error) error {
		switch method {
		case am.AgentManagementService_ReserveUplink_FullMethodName, am.AgentManagementService_DeclareGap_FullMethodName:
			return rpcerr.New(codes.InvalidArgument, agentmanagementcontract.Domain, agentmanagementcontract.InvalidRequest, "yêu cầu sai khuôn dạng")
		}
		return err
	}}
	addr, _ := serveLabGateway(t, opts)
	gw := &lab{gatewayAddr: addr, caPool: l.caPool}

	// Lô: phiên đóng SERVER_UNAVAILABLE, không có Reject RETRY_LATER.
	id, st := enrolledAgent(t, l, token)
	session := openSession(t, gw, id, st)
	_, err := session.Send(batchFrame(1, 1, mustPayload(t, telemetryItems(t, 1, 1))))
	requireContractClose(t, err)
	require.InDelta(t, 1, contractErrors(t, reg), 0, "đếm một lỗi hợp đồng")

	// GapNotice: cùng cách xử lý, bộ đếm tăng thêm một.
	id, st = enrolledAgent(t, l, token)
	session = openSession(t, gw, id, st)
	_, err = session.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_GapNotice{
		GapNotice: gapNotice(1, 2, 2, uplink.GapReason_GAP_REASON_QUEUE_FULL),
	}})
	requireContractClose(t, err)
	require.InDelta(t, 2, contractErrors(t, reg), 0, "đếm thêm lỗi hợp đồng của GapNotice")
}

// requireContractClose kiểm err là SessionClosed SERVER_UNAVAILABLE kèm thời
// gian chờ khác 0, để Agent không nối lại và gửi lại ngay.
func requireContractClose(t *testing.T, err error) {
	t.Helper()
	var closed *agentsim.SessionClosedError
	require.True(t, errors.As(err, &closed), "mong đợi SessionClosed, nhận %v", err)
	require.Equal(t, uplink.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE, closed.Reason)
	require.Positive(t, closed.RetryAfter, "đóng phiên kèm thời gian chờ")
}

// contractErrors đọc giá trị bộ đếm lỗi hợp đồng trong registry của Gateway;
// test dừng khi Gateway chưa đăng ký bộ đếm.
func contractErrors(t *testing.T, reg *prometheus.Registry) float64 {
	t.Helper()
	families, err := reg.Gather()
	require.NoError(t, err)
	for _, f := range families {
		if f.GetName() == "edr_agent_gateway_uplink_contract_errors_total" {
			return f.GetMetric()[0].GetCounter().GetValue()
		}
	}
	t.Fatal("Gateway chưa đăng ký edr_agent_gateway_uplink_contract_errors_total")
	return 0
}
