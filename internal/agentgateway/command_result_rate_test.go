package agentgateway

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Trần 600 bản ghi mỗi phút theo cửa sổ trượt (LLD 9.3 mục 6.4). Thời gian chờ
// là lúc đủ chỗ cho cả lô, không phải lúc bản ghi đầu tiên hết hạn.
func TestCommandResultLimiterSlidesOverOneMinute(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	limiter := newCommandResultLimiter(func() time.Time { return now })
	at := func(seconds int, agent string, records int) time.Duration {
		t.Helper()
		now = time.Unix(1_700_000_000, 0).Add(time.Duration(seconds) * time.Second)
		return limiter.take(agent, records)
	}
	require.Zero(t, at(0, "a", 256))
	require.Zero(t, at(10, "a", 256))
	require.Zero(t, at(20, "a", 88)) // Vừa đúng 600.
	require.Equal(t, 35*time.Second, at(25, "a", 1), "lô ở giây 0 ra khỏi cửa sổ ở giây 60")
	require.Equal(t, 40*time.Second, at(30, "a", 257), "257 bản ghi phải chờ cả lô ở giây 10")
	require.Zero(t, at(30, "b", 256), "Agent khác có trần riêng")
	require.Equal(t, time.Second, at(59, "a", 256))
	require.Zero(t, at(60, "a", 256), "lô bị từ chối không tính vào trần")
}

// Mục của Agent đã ngừng gửi được dọn, nên bản đồ không lớn dần theo số Agent
// từng kết nối.
func TestCommandResultLimiterForgetsIdleAgents(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	limiter := newCommandResultLimiter(func() time.Time { return now })
	for range 100 {
		require.Zero(t, limiter.take(uuid.NewString(), 1))
	}
	now = now.Add(time.Minute)
	require.Zero(t, limiter.take("a", 1))
	require.Len(t, limiter.agents, 1)
}

// Agent vượt trần nhận RETRY_LATER kèm thời gian chờ, phiên vẫn mở. Nối lại
// không xoá trần; Agent khác không bị ảnh hưởng (LLD 9.3 mục 6.4).
func TestCommandResultFloodIsThrottledPerAgentAcrossSessions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		writer := &resultRecorder{}
		h := startHarness(t, &fakeManagement{}, withResults(writer))
		const v1 = uplinkcontract.CommandResultPayloadV1
		agent := h.connect(t, "", scanSupport())
		agent.send(t, resultFrame(t, 1, v1, 256, results(256)...))
		agent.send(t, resultFrame(t, 257, v1, 256, results(256)...))
		agent.send(t, resultFrame(t, 513, v1, 256, results(256)...)) // 768 bản ghi.
		frames := agent.frames()
		require.EqualValues(t, 512, frames[2].GetAck().GetReceived().GetAckedSeq())
		reject := frames[3].GetReject()
		require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, reject.GetCode())
		require.EqualValues(t, 60_000, reject.GetRetryAfterMs())
		require.Len(t, writer.written, 512)
		require.True(t, agent.open())

		time.Sleep(59*time.Second + 500*time.Millisecond)
		again := h.connect(t, agent.id, scanSupport())
		again.send(t, resultFrame(t, 513, v1, 256, results(256)...))
		reject = again.frames()[1].GetReject()
		require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, reject.GetCode())
		require.EqualValues(t, 1000, reject.GetRetryAfterMs(), "06.1 đòi chờ ít nhất 1 giây")

		other := h.connect(t, "", scanSupport())
		other.send(t, resultFrame(t, 1, v1, 1, results(1)...))
		require.EqualValues(t, 1, other.frames()[1].GetAck().GetReceived().GetAckedSeq())

		time.Sleep(time.Second)
		again.send(t, resultFrame(t, 513, v1, 256, results(256)...))
		require.EqualValues(t, 768, again.frames()[2].GetAck().GetReceived().GetAckedSeq())
		require.Equal(t, 2, counterOf(t, h.metrics, "edr_agent_gateway_command_result_throttled_total"))
	})
}

// counterOf đọc giá trị bộ đếm không nhãn name như Prometheus thu từ /metrics.
func counterOf(t *testing.T, registry *prometheus.Registry, name string) int {
	t.Helper()
	families, err := registry.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() == name {
			require.Len(t, family.GetMetric(), 1)
			return int(family.GetMetric()[0].GetCounter().GetValue())
		}
	}
	t.Fatalf("không có số đo %s", name)
	return 0
}
