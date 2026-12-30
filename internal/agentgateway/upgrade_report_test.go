package agentgateway

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// askUpgrade gửi UpgradeReport số seq, xin bước state của 1.1.0.
func (a *agentConn) askUpgrade(t *testing.T, seq uint32, state uplink.UpgradeState) {
	t.Helper()
	a.send(t, &uplink.AgentFrame{Body: &uplink.AgentFrame_UpgradeReport{UpgradeReport: &uplink.UpgradeReport{
		Seq: seq, Status: &uplink.UpgradeStatus{Version: "1.1.0", State: state},
	}}})
}

// upgradeAcks trả các UpgradeAck Agent đã nhận, theo thứ tự tới.
func (a *agentConn) upgradeAcks() []*uplink.UpgradeAck {
	var acks []*uplink.UpgradeAck
	for _, frame := range a.frames() {
		if ack := frame.GetUpgradeAck(); ack != nil {
			acks = append(acks, ack)
		}
	}
	return acks
}

// Việc nâng cấp trong Hello tới Agent Management nguyên vẹn, kể cả khi sai mọi kiểu, và Gateway luôn nói nó có chép (06.21
// mục 7.3; mục 18, ca 15). Hello không có việc nào thì vắng, để Agent Management nhận ra Máy đã quên.
func TestHelloUpgradeReachesOpenSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{}, nil)
		wrong := &uplink.UpgradeStatus{Version: "không phải số", State: 99, Failure: 99, Detail: []byte{0, 0xff, 0xfe}, RetryAtUnixMs: -1}
		for i, remembered := range []*uplink.UpgradeStatus{wrong, {}, nil} {
			agent := h.connect(t, "", &uplink.Hello{Upgrade: remembered})
			require.True(t, agent.frames()[0].GetHelloResult().GetAcceptsUpgradeReport())
			require.True(t, agent.open())
			got := h.management.opens[i]
			require.True(t, got.GetReadsUpgrade())
			require.Equal(t, remembered == nil, got.GetUpgrade() == nil)
			require.True(t, proto.Equal(remembered, got.GetUpgrade()), "%v", got.GetUpgrade())
		}
	})
}

// Báo cáo được hỏi bằng danh tính của stream, và câu trả lời mang đúng số của lần hỏi (06.21 mục 7.1, 12.2).
func TestUpgradeReportIsAnsweredOnTheSameStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		management := &fakeManagement{}
		h := startHarness(t, management, nil)
		agent := h.connect(t, "", &uplink.Hello{})
		agent.askUpgrade(t, 1, uplink.UpgradeState_UPGRADE_STATE_DOWNLOADING)
		management.set(func(f *fakeManagement) {
			f.answerUpgrade = func(context.Context) (*am.ReportUpgradeResponse, error) { return &am.ReportUpgradeResponse{}, nil }
		})
		agent.askUpgrade(t, 2, uplink.UpgradeState_UPGRADE_STATE_RESTARTING)

		acks := agent.upgradeAcks()
		require.Len(t, acks, 2)
		require.True(t, proto.Equal(&uplink.UpgradeAck{Seq: 1, Proceed: true}, acks[0]))
		require.True(t, proto.Equal(&uplink.UpgradeAck{Seq: 2}, acks[1]))
		calls := management.upgradeCalls()
		require.Len(t, calls, 2)
		require.Equal(t, "gateway-test", calls[0].GetGatewayInstanceId())
		require.Equal(t, agent.id, calls[0].GetSession().GetAgentId())
		require.NotEmpty(t, calls[0].GetSession().GetSessionId())
		require.Equal(t, "1.1.0", calls[0].GetStatus().GetVersion())
		require.Equal(t, uplink.UpgradeState_UPGRADE_STATE_RESTARTING, calls[1].GetStatus().GetState())
	})
}

// Agent Management lỗi, treo hay là bản cũ: Agent không được trả lời, phiên vẫn mở và lần hỏi sau vẫn đi tiếp được (06.21
// mục 12.2, 12.5; mục 18, ca 13, 16).
func TestUpgradeReportFailureLeavesTheSessionOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		management := &fakeManagement{noUpgrades: true}
		h := startHarness(t, management, nil)
		agent := h.connect(t, "", &uplink.Hello{Upgrade: &uplink.UpgradeStatus{Version: "1.1.0"}})
		require.False(t, agent.frames()[0].GetHelloResult().GetAcceptsUpgradeReport(), "Agent Management bản cũ")
		agent.askUpgrade(t, 1, uplink.UpgradeState_UPGRADE_STATE_DOWNLOADING) // Agent sai hợp đồng vẫn hỏi.

		management.set(func(f *fakeManagement) {
			f.noUpgrades = false
			f.answerUpgrade = func(context.Context) (*am.ReportUpgradeResponse, error) {
				return nil, status.Error(codes.Unavailable, "kho lỗi")
			}
		})
		agent.askUpgrade(t, 2, uplink.UpgradeState_UPGRADE_STATE_DOWNLOADING)
		management.set(func(f *fakeManagement) {
			f.answerUpgrade = func(ctx context.Context) (*am.ReportUpgradeResponse, error) {
				<-ctx.Done() // Treo tới hết hạn lời gọi.
				return nil, ctx.Err()
			}
		})
		agent.askUpgrade(t, 3, uplink.UpgradeState_UPGRADE_STATE_DOWNLOADING)
		time.Sleep(harnessCallTimeout)
		require.Empty(t, agent.upgradeAcks())
		require.True(t, agent.open())

		management.set(func(f *fakeManagement) { f.answerUpgrade = nil })
		agent.askUpgrade(t, 4, uplink.UpgradeState_UPGRADE_STATE_DOWNLOADING)
		acks := agent.upgradeAcks()
		require.Len(t, acks, 1)
		require.EqualValues(t, 4, acks[0].GetSeq())
	})
}

// Agent bản cũ không khai gì về nâng cấp: phiên, policy và heartbeat như trước (06.21 mục 12.5; mục 18, ca 16).
func TestOldAgentIsNotTouchedByUpgrades(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		management := &fakeManagement{openPolicy: true, fetchPolicy: alwaysPolicy(schedule("bản 1"))}
		h := startHarness(t, management, nil)
		agent := h.connect(t, "", policySupport())
		agent.heartbeat(t)
		require.Len(t, agent.policyUpdates(), 1)
		require.Empty(t, agent.upgradeAcks())
		require.Empty(t, management.upgradeCalls())
		require.True(t, agent.open())
	})
}

// Quá 60 báo cáo trong một phút thì phần thừa bị bỏ và đếm, nối lại không xoá trần, và trần báo cáo policy không bị ăn
// chung. Hết phút thì hỏi lại được (06.21 mục 12.2).
func TestUpgradeReportLimitSurvivesAReconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		management := &fakeManagement{openPolicy: true, fetchPolicy: alwaysPolicy(schedule("bản 1"))}
		h := startHarness(t, management, nil)
		first := h.connect(t, "", policySupport())
		for seq := range uint32(upgradeReportLimit) {
			first.askUpgrade(t, seq+1, uplink.UpgradeState_UPGRADE_STATE_WAITING)
		}
		require.Len(t, first.upgradeAcks(), upgradeReportLimit)
		second := h.connectWith(t, first.id, first.cert, policySupport())
		second.askUpgrade(t, 1, uplink.UpgradeState_UPGRADE_STATE_DOWNLOADING)
		require.Empty(t, second.upgradeAcks())
		require.Len(t, management.upgradeCalls(), upgradeReportLimit)
		require.EqualValues(t, 1, h.counter(t, "edr_agent_gateway_upgrade_report_throttled_total"))
		second.report(t, 1, "áp dụng")
		_, reports := management.policyCalls()
		require.Len(t, reports, 1)

		time.Sleep(commandResultWindow)
		second.askUpgrade(t, 2, uplink.UpgradeState_UPGRADE_STATE_DOWNLOADING)
		require.Len(t, second.upgradeAcks(), 1)
	})
}
