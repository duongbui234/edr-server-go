package integration

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// TestEnrollmentConflictWhenOfflineOrLost kiểm ticket 16 mục 1 cho hai trạng
// thái chưa có ca riêng: Agent hiện hành đã từng mở phiên rồi offline, và
// Agent mất liên lạc lâu. Bản cài mới cùng GUID vẫn phải chờ duyệt, không
// nhận danh tính và không mất lượt.
//
// Offline và mất liên lạc lâu được tính từ đồng hồ trạng thái điều khiển
// được (labOptions.presenceNow), đúng phép chiếu API Máy dùng. Vòng đời
// "lost" lưu trong PostgreSQL chưa có luồng tự chuyển nên được đặt bằng SQL,
// như các ca ticket 19.
func TestEnrollmentConflictWhenOfflineOrLost(t *testing.T) {
	t.Parallel()
	// offset dời đồng hồ trạng thái của API Máy; 0 là giờ thật.
	var offset atomic.Int64
	l := startLabWith(t, labOptions{
		// presenceNow: cùng đồng hồ cho bảng và chi tiết Máy, dời theo offset.
		presenceNow: func() time.Time { return time.Now().Add(time.Duration(offset.Load())) },
		// lostAfter: một giờ offline là mất liên lạc lâu, thay vì 30 ngày.
		lostAfter: time.Hour,
	})
	admin, actor := pendingAdmin(t, l)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	// Mở rồi đóng một phiên thật qua cổng Agent để Máy đã "có phiên".
	openSession(t, l, id, st).Close()
	stored := l.storedAgent(t, id.AgentID)
	var machineID string
	require.NoError(t, sharedDB.QueryRowContext(t.Context(), `SELECT machine_id FROM agent WHERE agent_id = $1`, id.AgentID).Scan(&machineID))
	// detail đọc chi tiết Máy qua RPC quản trị, cùng nguồn với Console.
	detail := func() *am.GetMachineResponse {
		t.Helper()
		out, err := admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: actor, MachineId: machineID})
		require.NoError(t, err)
		return out
	}
	// Token mới cùng nhóm, đủ lượt cho cả ba lần cài: nếu một lần lỡ được
	// cấp danh tính thì số lượt sẽ khác 0 ở cuối ca.
	token := l.createToken(t, 3)
	// wantPending gửi một bản cài mới cùng GUID qua cổng Agent thật.
	wantPending := func() {
		t.Helper()
		response, err := l.enrollRaw(t, pendingEnrollInput(t, token, stored.machineGUID))
		wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
		require.Empty(t, response.GetAgentId())
	}

	// Offline: quá thời gian im lặng kể từ lần thấy cuối của phiên đã mở.
	offset.Store(int64(agentpresencecontract.SilenceTimeout + time.Minute))
	offline := detail()
	require.Equal(t, "offline", offline.GetMachine().GetConnection())
	require.Equal(t, "active", offline.GetMachine().GetLifecycle())
	require.NotNil(t, offline.GetSessionOpenedAt(), "Máy phải đã từng có phiên")
	wantPending()

	// Mất liên lạc lâu theo phép chiếu: offline lâu hơn lostAfter.
	offset.Store(int64(agentpresencecontract.SilenceTimeout + 2*time.Hour))
	require.Equal(t, "lost", detail().GetMachine().GetLifecycle())
	wantPending()

	// Vòng đời "lost" đã lưu trong hồ sơ Agent.
	_, err := managementOwnerDB.ExecContext(t.Context(), `UPDATE agent SET lifecycle = 'lost' WHERE agent_id = $1`, id.AgentID)
	require.NoError(t, err)
	require.Equal(t, "lost", l.storedAgent(t, id.AgentID).lifecycle)
	wantPending()

	// Ba yêu cầu chờ duyệt cùng nhắm Agent cũ; Agent cũ vẫn hiện hành.
	require.Zero(t, l.tokenUses(t, token))
	requests := listApprovalRequests(t, admin, actor, id.AgentID)
	require.Len(t, requests, 3)
	for _, request := range requests {
		require.Equal(t, "pending", request.GetStatus())
		require.Equal(t, "MACHINE_GUID_CONFLICT", request.GetConflictReason())
		require.Equal(t, machineID, request.GetMachineId())
	}
	after := detail()
	require.Equal(t, id.AgentID, after.GetMachine().GetAgentId())
	require.Nil(t, after.GetCertificate().GetRevokedAt())
	require.Len(t, after.GetInstallations(), 1)
}
