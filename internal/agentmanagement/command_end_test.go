package agentmanagement

import (
	"net/netip"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// TestEndedCommandEventKeepsTheActor: dòng kiểm toán của lệnh bị huỷ theo chép đúng người thực hiện của thao tác gốc, kể cả
// khi đó là chính Agent. Bảng kiểm toán đòi agent_id cho dòng của Agent, và chỉ cho dòng đó.
func TestEndedCommandEventKeepsTheActor(t *testing.T) {
	t.Parallel()
	agentID, commandID, at := uuid.New(), uuid.New(), time.Date(2027, 1, 4, 2, 12, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		by   audit.Event
	}{
		{"Administrator", audit.Event{ActorType: "user", ActorID: uuid.NewString(), ActorIP: netip.MustParseAddr("127.0.0.1"), RequestID: uuid.New(), OccurredAt: at}},
		{"Agent", audit.Event{ActorType: "agent", ActorID: agentID.String(), AgentID: agentID, RequestID: uuid.New(), OccurredAt: at}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			by := tc.by
			// Phần nói về thao tác gốc không được lọt sang dòng của lệnh.
			by.Action, by.ObjectID, by.OperationReason, by.Details = contract.AuditUninstall, agentID.String(), "khác", []byte(`{}`)
			got, err := endedCommands{agentID: agentID, reason: contract.CommandReasonAgentUninstalled}.event(by, commandID)
			require.NoError(t, err)
			require.JSONEq(t, `{"agent_id":"`+agentID.String()+`","reason":"agent_uninstalled"}`, string(got.Details))
			got.Details = nil
			want := tc.by
			want.EventType, want.Action, want.ObjectType, want.ObjectID, want.Outcome = "agent_command.cancel", "agent_command.cancel", "agent_command", commandID.String(), "success"
			require.Equal(t, want, got)
		})
	}
}
