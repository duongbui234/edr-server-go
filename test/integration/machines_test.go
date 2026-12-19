package integration

import (
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
)

// checkMachinesHTTPS kiểm danh sách và chi tiết qua fetch HTTPS bằng từng
// phiên đã đăng nhập. lab l cấp hai Agent cùng hostname vào nhóm groupID.
// Dùng mTLS trực tiếp để kiểm phạm vi hẹp vì M1 cấp toàn bộ nhóm cho Web Console.
func checkMachinesHTTPS(t *testing.T, l *lab, groupID string, sessions []tokenConsoleSession, fetch func(tokenConsoleSession, string) []byte) {
	t.Helper()
	client, actor := pendingAdmin(t, l)
	token, err := client.CreateEnrollmentToken(t.Context(), &am.CreateEnrollmentTokenRequest{
		Actor: actor, GroupId: groupID, ExpiresAt: timestamppb.New(time.Now().Add(time.Hour)), MaxUses: 2,
	})
	require.NoError(t, err)
	agents := make(map[string]string, 2)
	for range 2 {
		in := pendingEnrollInput(t, token.GetEnrollmentToken(), uuid.NewString())
		out, err := l.enrollRaw(t, in)
		require.NoError(t, err)
		agents[out.GetAgentId()] = in.GetInstallId()
	}
	require.Len(t, agents, 2)

	type machine struct {
		ID            string     `json:"machine_id"`
		AgentID       string     `json:"agent_id"`
		GroupID       string     `json:"group_id"`
		Hostname      string     `json:"hostname"`
		Connection    string     `json:"connection"`
		Identity      string     `json:"identity_status"`
		LastSeen      *time.Time `json:"last_seen_at"`
		OS            string     `json:"os_version"`
		Installations []struct {
			ID          string `json:"install_id"`
			Certificate struct {
				SerialHex string `json:"serial_hex"`
			} `json:"certificate"`
		} `json:"installations"`
	}
	const filter = "/machines?q=KT-05&connection=awaiting_first_session&limit=1&group_id="
	var id string
	for _, session := range sessions {
		ids := make(map[string]string, 2)
		cursor := ""
		for range 2 {
			var page struct {
				Items []machine `json:"items"`
				Next  string    `json:"next_cursor"`
			}
			body := fetch(session, filter+groupID+cursor)
			require.NoError(t, json.Unmarshal(body, &page))
			require.Len(t, page.Items, 1)
			item := page.Items[0]
			require.Equal(t, "KT-05", item.Hostname)
			require.Equal(t, groupID, item.GroupID)
			require.Equal(t, "verified", item.Identity)
			require.Equal(t, "awaiting_first_session", item.Connection)
			require.Nil(t, item.LastSeen)
			require.Contains(t, agents, item.AgentID)
			ids[item.ID] = item.AgentID
			id = item.ID
			if cursor == "" {
				require.NotEmpty(t, page.Next)
			} else {
				require.Empty(t, page.Next)
			}
			cursor = "&cursor=" + url.QueryEscape(page.Next)

			var detail machine
			body = fetch(session, "/machines/"+item.ID)
			require.NoError(t, json.Unmarshal(body, &detail))
			require.Equal(t, item.ID, detail.ID)
			require.Equal(t, item.AgentID, detail.AgentID)
			require.Equal(t, item.Connection, detail.Connection)
			require.Nil(t, detail.LastSeen)
			require.Equal(t, "Windows", detail.OS)
			require.Len(t, detail.Installations, 1)
			require.Equal(t, agents[item.AgentID], detail.Installations[0].ID)
			require.NotEmpty(t, detail.Installations[0].Certificate.SerialHex)
			require.NotContains(t, string(body), `"uninstall_secret"`)
		}
		require.Len(t, ids, 2)
	}
	actor.AllGroups, actor.GroupIds, actor.Role = false, []string{uuid.NewString()}, "read_only"
	page, err := client.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: actor})
	require.NoError(t, err)
	require.Empty(t, page.GetItems())
	_, err = client.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: actor, GroupId: groupID})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	_, err = client.GetMachine(t.Context(), &am.GetMachineRequest{Actor: actor, MachineId: id})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
}
