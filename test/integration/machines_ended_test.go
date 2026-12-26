package integration

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
)

// endedMachines đọc mọi trang của một bộ lọc, mỗi trang limit Máy. Trả Machine ID theo đúng thứ tự trang.
func (l *unenrollLab) endedMachines(t *testing.T, req *am.ListMachinesRequest) (ids []string) {
	t.Helper()
	if req.Actor == nil {
		req.Actor = commandActor("read_only")
	}
	for {
		page, err := l.admin.ListMachines(t.Context(), req)
		require.NoError(t, err)
		for _, machine := range page.GetItems() {
			ids = append(ids, machine.GetMachineId())
		}
		if req.Cursor = page.GetNextCursor(); req.Cursor == "" {
			return ids
		}
	}
}

// TestEndedMachinesAreListedOnRequest: Máy đã huỷ đăng ký hoặc đã gỡ chỉ hiện ở bộ lọc của nó, với cùng tìm kiếm, lọc nhóm,
// phạm vi và phân trang như danh sách đang có (LLD 9.7 mục 7, Đ5).
func TestEndedMachinesAreListedOnRequest(t *testing.T) {
	t.Parallel()
	l := startUnenrollLab(t)
	ids, group := l.scanAgents(t, 6) // Hostname là MAY-1 tới MAY-6, nên thứ tự trang biết trước.
	machines := map[string]string{}  // Machine ID theo hostname.
	agents := map[string]string{}    // Agent ID theo hostname.
	for _, id := range ids {
		var hostname string
		require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT hostname FROM agent WHERE agent_id = $1`, id).Scan(&hostname))
		machines[hostname], agents[hostname] = machineOf(t, id), id
	}
	of := func(hostnames ...string) (out []string) {
		for _, hostname := range hostnames {
			out = append(out, machines[hostname])
		}
		return out
	}
	// MAY-1, MAY-3, MAY-5 huỷ đăng ký; MAY-4 đã gỡ; MAY-2 và MAY-6 còn quản lý, MAY-6 mới bị thu hồi khẩn cấp.
	for _, hostname := range []string{"MAY-1", "MAY-3", "MAY-5"} {
		l.unenroll(t, agents[hostname])
	}
	l.revoke(t, agents["MAY-4"])
	execOwner(t, `UPDATE agent SET lifecycle = 'uninstalled' WHERE agent_id = $1`, agents["MAY-4"])
	l.revoke(t, agents["MAY-6"])

	for _, limit := range []int32{1, 2, 100} {
		for _, tc := range []struct {
			name string
			req  *am.ListMachinesRequest
			want []string
		}{
			{"mặc định", &am.ListMachinesRequest{}, of("MAY-2", "MAY-6")},
			{"đang hoạt động", &am.ListMachinesRequest{Lifecycle: "active"}, of("MAY-2", "MAY-6")},
			{"đã kết thúc", &am.ListMachinesRequest{Lifecycle: "ended"}, of("MAY-1", "MAY-3", "MAY-4", "MAY-5")},
			{"đã huỷ đăng ký", &am.ListMachinesRequest{Lifecycle: "unenrolled"}, of("MAY-1", "MAY-3", "MAY-5")},
			{"đã gỡ", &am.ListMachinesRequest{Lifecycle: "uninstalled"}, of("MAY-4")},
			{"tìm theo tên", &am.ListMachinesRequest{Lifecycle: "ended", Q: "may-3"}, of("MAY-3")},
			{"tìm theo Machine ID", &am.ListMachinesRequest{Lifecycle: "ended", Q: machines["MAY-4"]}, of("MAY-4")},
			{"tìm Máy còn quản lý", &am.ListMachinesRequest{Lifecycle: "ended", Q: "MAY-2"}, nil},
			// Máy đã kết thúc không có hai trạng thái này, nên lọc theo chúng thì không có Máy nào.
			{"đã kết thúc và offline", &am.ListMachinesRequest{Lifecycle: "ended", Connection: "offline"}, nil},
			{"đã kết thúc và chưa mở phiên", &am.ListMachinesRequest{Lifecycle: "ended", Connection: "awaiting_first_session"}, nil},
			{"đã kết thúc và chờ policy", &am.ListMachinesRequest{Lifecycle: "ended", PolicyState: "pending"}, nil},
			{"đã kết thúc và áp chậm", &am.ListMachinesRequest{Lifecycle: "ended", PolicySlow: true}, nil},
		} {
			t.Run(tc.name, func(t *testing.T) {
				tc.req.GroupId, tc.req.Limit = group, limit
				require.Equal(t, tc.want, l.endedMachines(t, tc.req))
			})
		}
	}

	page, err := l.admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: commandActor("read_only", group), Lifecycle: "ended", Limit: 2})
	require.NoError(t, err)
	require.Len(t, page.GetItems(), 2)
	first := page.GetItems()[0]
	require.Equal(t, []string{"MAY-1", group, "unenrolled"}, []string{first.GetHostname(), first.GetGroupId(), first.GetLifecycle()})
	// Không còn Agent hiện hành: Console dựa vào agent_id trống để không cho chọn Máy này khi quét hay chuyển nhóm.
	require.Equal(t, []string{"", "", ""}, []string{first.GetAgentId(), first.GetConnection(), first.GetPolicyState()})
	require.False(t, first.GetPolicySlow())
	require.Empty(t, l.endedMachines(t, &am.ListMachinesRequest{Actor: commandActor("read_only", uuid.NewString()), Lifecycle: "ended"}), "ngoài phạm vi")

	// Cursor gắn với bộ lọc: trang sau của Đã kết thúc không dùng được cho danh sách mặc định.
	_, err = l.admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: commandActor("read_only", group), Cursor: page.GetNextCursor(), Limit: 2})
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
	// Máy cuối trang vừa cài lại thì không còn là mốc của danh sách này, phải tải lại từ đầu.
	execOwner(t, `UPDATE agent SET machine_id = $2, enrolled_at = now() + interval '1 second' WHERE agent_id = $1`, agents["MAY-2"], machines["MAY-3"])
	_, err = l.admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: commandActor("read_only", group), Lifecycle: "ended", Cursor: page.GetNextCursor(), Limit: 2})
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
	require.Equal(t, of("MAY-1", "MAY-4", "MAY-5"), l.endedMachines(t, &am.ListMachinesRequest{GroupId: group, Lifecycle: "ended"}))
}

// TestEndedMachineShowsNewestInstallation: Máy có nhiều bản cài đã kết thúc hiện đúng một dòng, của bản cài mà trang chi tiết
// cũng chọn, kể cả khi hai bản đăng ký cùng giờ.
func TestEndedMachineShowsNewestInstallation(t *testing.T) {
	t.Parallel()
	l := startUnenrollLab(t)
	for _, tc := range []struct {
		name  string
		delay string // Bản cài thứ hai đăng ký sau bản đầu bao lâu.
	}{
		{"bản thứ hai mới hơn", "1 hour"}, {"bản thứ hai cũ hơn", "-1 hour"}, {"cùng giờ", "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ids, group := l.scanAgents(t, 2)
			unenrolled, uninstalled := ids[0], ids[1]
			machineID := machineOf(t, unenrolled)
			req := unenrollRequest(t, commandActor("administrator"), unenrolled)
			_, err := l.lifecycle.UnenrollAgent(t.Context(), req)
			require.NoError(t, err)
			execOwner(t, `
				UPDATE agent b SET lifecycle = 'uninstalled', machine_id = a.machine_id, enrolled_at = a.enrolled_at + $3::interval
				FROM agent a WHERE b.agent_id = $1 AND a.agent_id = $2`, uninstalled, unenrolled, tc.delay)

			detail, err := l.admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: commandActor("read_only"), MachineId: machineID})
			require.NoError(t, err)
			require.Len(t, detail.GetInstallations(), 2)
			newest := detail.GetInstallations()[0]
			page, err := l.admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: commandActor("read_only"), GroupId: group, Lifecycle: "ended"})
			require.NoError(t, err)
			require.Len(t, page.GetItems(), 1)
			require.Equal(t, machineID, page.GetItems()[0].GetMachineId())
			require.Equal(t, newest.GetLifecycle(), page.GetItems()[0].GetLifecycle())

			// Trang chi tiết: vòng đời của bản cài mới nhất, không còn trạng thái của Agent hiện hành.
			require.Equal(t, newest.GetLifecycle(), detail.GetMachine().GetLifecycle())
			require.Equal(t, []string{"", "", ""}, []string{detail.GetMachine().GetAgentId(), detail.GetMachine().GetConnection(), detail.GetMachine().GetPolicyState()})
			require.Equal(t, page.GetItems()[0].GetLastSeenAt(), detail.GetMachine().GetLastSeenAt(), "danh sách và chi tiết nói cùng một giờ")
			require.Nil(t, detail.GetCertificate())
			for _, installation := range detail.GetInstallations() {
				unenrollment := installation.GetUnenrollment()
				if installation.GetAgentId() == uninstalled {
					require.Nil(t, unenrollment, "chưa từng huỷ đăng ký")
					continue
				}
				require.Equal(t, []string{"lan", req.GetReason()}, []string{unenrollment.GetUnenrolledByName(), unenrollment.GetReason()})
				require.Equal(t, installation.GetCertificate().GetRevokedAt().AsTime(), unenrollment.GetUnenrolledAt().AsTime())
			}
		})
	}
}
