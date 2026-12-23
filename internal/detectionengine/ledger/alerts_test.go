package ledger

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// TestSeverityOf kiểm mức độ của luật thắng mức độ của sự kiện, và mọi mức của
// OCSF đều về bốn mức mà bản tin nhận.
func TestSeverityOf(t *testing.T) {
	require.Equal(t, 2, severityOf(2, 5))
	for event, want := range map[int]int{0: 2, 1: 2, 2: 2, 3: 3, 4: 4, 5: 5, 6: 5, 7: 3, 99: 3, -1: 3} {
		require.Equal(t, want, severityOf(0, event), "mức %d của sự kiện", event)
	}
}

// TestSourceOf kiểm nơi phát hiện theo nguồn của luật.
func TestSourceOf(t *testing.T) {
	require.Equal(t, alertcontract.SourceRule, sourceOf(uuid.New(), "soc"))
	require.Equal(t, alertcontract.SourceRule, sourceOf(uuid.New(), "vendor"))
	require.Equal(t, alertcontract.SourceEndpoint, sourceOf(DeviceAlertRuleID, "system"))
	require.Equal(t, alertcontract.SourceSystem, sourceOf(TamperRuleID, "system"), "can thiệp Agent là server báo")
	require.Equal(t, alertcontract.SourceSystem, sourceOf(HealthRuleID, "system"))
}

// TestPendingPartFormat giữ nguyên khuôn JSON của phần chưa gửi trong alert_group.
// Tên trường lấy theo struct của alertcontract: đổi tên một trường ở đó thì phần
// đang chờ trong kho của bản cũ đọc ra rỗng, và cảnh báo mất Máy hoặc bằng chứng.
// Test này hỏng thì phải viết migration chuyển ba cột pending_ trước khi đổi tên.
func TestPendingPartFormat(t *testing.T) {
	id := uuid.MustParse("0195f2a0-0000-7000-8000-000000000005")
	tests := []struct {
		name string
		item any
		want string
	}{
		{"bản cài", alertcontract.Agent{ID: id, GroupID: id, Hostname: "KT-05", LastSeen: at(0)},
			`{"ID":"0195f2a0-0000-7000-8000-000000000005","GroupID":"0195f2a0-0000-7000-8000-000000000005","Hostname":"KT-05","LastSeen":"2026-12-20T09:00:00Z"}`},
		{"bằng chứng", alertcontract.Evidence{EventID: alertcontract.EventID{0xAB}, AgentID: id, GroupID: id, Time: at(0), ExpiresAt: at(0), Disposition: 2},
			`{"EventID":"ab00000000000000000000000000000000000000000000000000000000000000","AgentID":"0195f2a0-0000-7000-8000-000000000005","GroupID":"0195f2a0-0000-7000-8000-000000000005",` +
				`"Time":"2026-12-20T09:00:00Z","ExpiresAt":"2026-12-20T09:00:00Z","Disposition":2}`},
		{"đối tượng", alertcontract.Observable{Name: "user.name", Type: alertcontract.ObservableUser, Value: "admin"}, `{"Name":"user.name","Type":4,"Value":"admin"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.item)
			require.NoError(t, err)
			require.JSONEq(t, tt.want, string(got))
		})
	}
	empty, err := jsonArray[alertcontract.Agent](nil)
	require.NoError(t, err)
	require.Equal(t, "[]", empty)
}
