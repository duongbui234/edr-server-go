package integration

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// recorder dựng bộ ghi kiểm toán của Agent Management cho bước chạy ngoài gRPC.
func (l *groupTreeLab) recorder() *audit.Recorder {
	return audit.New(mtls.AgentManagement, slog.New(slog.DiscardHandler), prometheus.NewRegistry())
}

// repairAudits đếm dòng agent_group.restore do hệ thống ghi.
func (l *groupTreeLab) repairAudits() int {
	l.t.Helper()
	return l.count(`SELECT count(*) FROM audit_events WHERE action = 'agent_group.restore' AND actor_type = 'system' AND outcome = 'success'`)
}

// TestRepairRestoresGroupsInUse: Agent Management bản cũ không biết nhóm đã xoá, nên có thể cấp token hay
// nhận Máy vào đó. Lúc khởi động, các nhóm này được khôi phục thẳng dưới nhóm gốc, trùng tên thì thêm
// đuôi, không mang lịch cũ; dòng policy đích thiếu hay sai được tính lại. Cây đang đúng thì không ghi gì
// (LLD 9.3 mục 20.2).
func TestRepairRestoresGroupsInUse(t *testing.T) {
	t.Parallel()
	l := startGroupTreeLab(t)
	admin := commandActor("administrator")
	parent := l.group("Kế toán", "")
	child, idle := l.group("Kế toán kho", parent), l.group("Kho cũ", "")
	ended := l.group("Chỉ còn bản cài cũ", "")
	l.save(child, 0, weekdayScan(), true)
	for _, id := range []string{child, parent, idle, ended} { // Nhóm cha của child cũng đã xoá.
		require.NoError(t, l.remove(admin, id, 1))
	}
	reused := l.group("Kế toán kho", "")
	missing, stale := l.group("Thiếu policy đích", reused), l.group("Sai policy đích", "")
	l.save(rootGroup, 0, sundayScan(), false)
	l.exec(`DELETE FROM agent_group_policy_target WHERE group_id = $1`, missing)
	l.exec(`UPDATE agent_group_policy_target SET content = '\x01', source_group_id = NULL WHERE group_id = $1`, stale)
	machine := l.machines(child, 1, machineIn{opened: time.Hour})[0]
	l.token(parent, 0, 1, time.Hour, false)
	l.token(idle, 1, 1, time.Hour, false) // Token đã hết lượt không giữ nhóm lại.
	l.machines(ended, 1, machineIn{lifecycle: "unenrolled"})

	// Không ghi được kiểm toán thì không sửa gì.
	before, restore := l.snapshot(), l.blockAudit()
	require.Error(t, agentmanagement.RepairGroupTree(t.Context(), l.runtime, l.recorder(), 0))
	require.Equal(t, before, l.snapshot())
	restore()

	require.NoError(t, agentmanagement.RepairGroupTree(t.Context(), l.runtime, l.recorder(), 0))
	l.requireSoundTree()
	nodes, deleted := l.tree(admin)
	require.Len(t, deleted, 2, "nhóm không còn gì thì vẫn là đã xoá")
	require.Equal(t, []any{"Kế toán", rootGroup, int32(2)}, []any{nodes[parent].GetGroup().GetName(), nodes[parent].GetGroup().GetParentId(), nodes[parent].GetGroup().GetRevision()})
	require.Equal(t, []string{"Kế toán kho (" + child[:8] + ")", rootGroup}, []string{nodes[child].GetGroup().GetName(), nodes[child].GetGroup().GetParentId()})
	require.EqualValues(t, 1, nodes[child].GetMachines())
	require.False(t, nodes[child].GetHasOwnPolicy(), "không mang theo lịch và khoá cũ")
	requireSchedule(t, sundayScan(), l.get(child).GetEffective().GetValue())
	requireSchedule(t, sundayScan(), l.get(missing).GetEffective().GetValue())
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent a JOIN agent_group_policy_target t USING (group_id) WHERE a.agent_id = $1`, machine))
	require.Equal(t, 2, l.repairAudits())
	var details string
	require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT details::text FROM audit_events WHERE action = 'agent_group.restore' AND object_id = $1`, child).Scan(&details))
	require.JSONEq(t, `{"name_before":"Kế toán kho","name_after":"Kế toán kho (`+child[:8]+`)","parent_before":"`+parent+`","parent_after":"`+rootGroup+`"}`, details)

	before = l.snapshot()
	require.NoError(t, agentmanagement.RepairGroupTree(t.Context(), l.runtime, l.recorder(), 0))
	require.Equal(t, before, l.snapshot(), "cây đang đúng thì không ghi gì")
	require.Equal(t, 2, l.repairAudits())
	// Nhóm khôi phục dùng được như thường, và số phiên bản không quay lại dù lịch sử đã xoá theo hạn.
	l.exec(`DELETE FROM agent_group_policy WHERE group_id = $1`, child)
	require.EqualValues(t, 3, l.save(child, 2, weekdayScan(), false).GetVersion())
	l.requireSoundTree()
}

// TestAgentManagementRepairsAtStartup: tiến trình đầy đủ tự sửa cây và xoá lịch sử quá hạn khi khởi động;
// bước tự sửa lỗi thì dịch vụ vẫn chạy và lần khởi động sau làm lại (LLD 9.3 mục 20.1, 20.2).
func TestAgentManagementRepairsAtStartup(t *testing.T) {
	t.Parallel()
	l, services := startGroupTreeLab(t), startLab(t)
	services.stopAgentManagement()
	group := l.group("Kế toán", "")
	l.save(group, 0, weekdayScan(), false)
	l.save(group, 1, nil, false)
	l.exec(`UPDATE agent_group_policy SET created_at = now() - interval '366 days' WHERE version = 1`)
	require.NoError(t, l.remove(commandActor("administrator"), group, 1))
	l.machines(group, 1, machineIn{})
	cfg := services.managementConfig
	cfg.DatabaseURL, cfg.KafkaBrokers = engineDSN(t, l.name, "agent_management_runtime"), []string{"127.0.0.1:1"} // Bus không trả lời: phần nhóm không cần tới nó.
	cfg.ShutdownTimeout = 9 * time.Second                                                                         // Ngắn hơn hạn chờ dừng 10 giây của hàm dựng.
	l.identities = services.internalIdentities
	client := l.dial(cfg.GRPCAddr)
	serving := func() {
		t.Helper()
		_, err := client.policy.GetGroupTree(t.Context(), &am.GetGroupTreeRequest{Actor: commandActor("read_only")}, grpc.WaitForReady(true))
		require.NoError(t, err)
	}
	run := func() func() {
		return startObservedManagement(t, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), prometheus.NewRegistry())
	}

	restore := l.blockAudit()
	stop := run()
	serving()
	require.Zero(t, l.repairAudits())
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_group WHERE group_id = $1 AND deleted_at IS NOT NULL`, group))
	stop()
	restore()

	run()
	serving()
	require.Equal(t, 1, l.repairAudits(), "sửa xong trước khi nhận lời gọi")
	l.requireSoundTree()
	require.Eventually(t, func() bool {
		return l.count(`SELECT count(*) FROM agent_group_policy WHERE group_id = $1 AND version = 1`, group) == 0
	}, 20*time.Second, 20*time.Millisecond, "xoá lịch sử quá 365 ngày ngay lượt đầu")
	require.Positive(t, l.count(`SELECT count(*) FROM agent_group_policy WHERE group_id = $1`, group))
}
