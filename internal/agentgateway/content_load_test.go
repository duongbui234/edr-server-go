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

// askLoad gửi ContentLoadRequest số seq, xin nạp 2.0.0.
func (a *agentConn) askLoad(t *testing.T, seq uint32) {
	t.Helper()
	a.send(t, &uplink.AgentFrame{Body: &uplink.AgentFrame_ContentLoadRequest{ContentLoadRequest: &uplink.ContentLoadRequest{
		Seq: seq, Version: "2.0.0", Mark: 7, RunId: []byte("0123456789abcdef"), NoUsable: true,
	}}})
}

// loadAnswers trả các ContentLoadAnswer Agent đã nhận, theo thứ tự tới.
func (a *agentConn) loadAnswers() []*uplink.ContentLoadAnswer {
	var answers []*uplink.ContentLoadAnswer
	for _, frame := range a.frames() {
		if answer := frame.GetContentLoadAnswer(); answer != nil {
			answers = append(answers, answer)
		}
	}
	return answers
}

// Lời xin nạp được hỏi bằng danh tính của stream, mọi trường được chép nguyên, và câu trả lời mang đúng số của lần hỏi
// (06.20 mục 24.4, 25.1).
func TestContentLoadIsAnsweredOnTheSameStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		management := &fakeManagement{}
		h := startHarness(t, management, nil)
		agent := h.connect(t, "", &uplink.Hello{})
		require.True(t, agent.frames()[0].GetHelloResult().GetAcceptsContentLoad())
		agent.askLoad(t, 1)
		management.set(func(f *fakeManagement) {
			f.answerLoad = func(context.Context) (*am.RequestContentLoadResponse, error) {
				return &am.RequestContentLoadResponse{}, nil
			}
		})
		agent.askLoad(t, 2)

		answers := agent.loadAnswers()
		require.Len(t, answers, 2)
		require.True(t, proto.Equal(&uplink.ContentLoadAnswer{Seq: 1, Proceed: true}, answers[0]))
		require.True(t, proto.Equal(&uplink.ContentLoadAnswer{Seq: 2}, answers[1]))
		calls := management.loadCalls()
		require.Len(t, calls, 2)
		require.Equal(t, agent.id, calls[0].GetSession().GetAgentId())
		require.NotEmpty(t, calls[0].GetSession().GetSessionId())
		want := &am.RequestContentLoadRequest{
			GatewayInstanceId: "gateway-test", Session: calls[0].GetSession(),
			Version: "2.0.0", Mark: 7, RunId: []byte("0123456789abcdef"), NoUsable: true,
		}
		require.True(t, proto.Equal(want, calls[0]), "%v", calls[0])
	})
}

// Agent Management lỗi, treo hay là bản cũ: Agent không được trả lời, phiên vẫn mở và lần hỏi sau vẫn đi tiếp được (06.20
// mục 25.4; mục 36, ca 67).
func TestContentLoadFailureLeavesTheSessionOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		management := &fakeManagement{noContent: true}
		h := startHarness(t, management, nil)
		agent := h.connect(t, "", &uplink.Hello{})
		require.False(t, agent.frames()[0].GetHelloResult().GetAcceptsContentLoad(), "Agent Management bản cũ")
		agent.askLoad(t, 1) // Agent sai hợp đồng vẫn hỏi.

		management.set(func(f *fakeManagement) {
			f.noContent = false
			f.answerLoad = func(context.Context) (*am.RequestContentLoadResponse, error) {
				return nil, status.Error(codes.Unavailable, "kho lỗi")
			}
		})
		agent.askLoad(t, 2)
		management.set(func(f *fakeManagement) {
			f.answerLoad = func(ctx context.Context) (*am.RequestContentLoadResponse, error) {
				<-ctx.Done() // Treo tới hết hạn lời gọi.
				return nil, ctx.Err()
			}
		})
		agent.askLoad(t, 3)
		time.Sleep(harnessCallTimeout)
		require.Empty(t, agent.loadAnswers())
		require.True(t, agent.open())

		management.set(func(f *fakeManagement) { f.answerLoad = nil })
		agent.askLoad(t, 4)
		answers := agent.loadAnswers()
		require.Len(t, answers, 1)
		require.EqualValues(t, 4, answers[0].GetSeq())
	})
}

// Quá 6 lời xin trong một phút thì phần thừa bị bỏ và đếm, nối lại không xoá trần, và trần báo cáo nâng cấp không bị ăn
// chung. Hết phút thì hỏi lại được (06.20 mục 25.1).
func TestContentLoadLimitSurvivesAReconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		management := &fakeManagement{}
		h := startHarness(t, management, nil)
		first := h.connect(t, "", &uplink.Hello{})
		for seq := range uint32(contentLoadLimit) {
			first.askLoad(t, seq+1)
		}
		require.Len(t, first.loadAnswers(), contentLoadLimit)
		second := h.connectWith(t, first.id, first.cert, &uplink.Hello{})
		second.askLoad(t, 1)
		require.Empty(t, second.loadAnswers())
		require.Len(t, management.loadCalls(), contentLoadLimit)
		require.EqualValues(t, 1, h.counter(t, "edr_agent_gateway_content_load_throttled_total"))
		second.askUpgrade(t, 1, uplink.UpgradeState_UPGRADE_STATE_DOWNLOADING)
		require.Len(t, second.upgradeAcks(), 1)

		time.Sleep(commandResultWindow)
		second.askLoad(t, 2)
		require.Len(t, second.loadAnswers(), 1)
	})
}
