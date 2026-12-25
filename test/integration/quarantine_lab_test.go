package integration

import (
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// restoreKind là loại lệnh Agent khai khi hỗ trợ khôi phục tệp.
const restoreKind = uplink.CommandKind_COMMAND_KIND_RESTORE

// quarantineLab là lab đường lệnh cộng AgentQuarantineService bằng danh tính API Gateway (LLD 9.4).
type quarantineLab struct {
	*commandLab
	files   am.AgentQuarantineServiceClient
	sweeper *agentmanagement.QuarantineSweeper // Vòng quét ngoại lệ, bài thử tự gọi từng lượt.
}

func startQuarantineLab(t *testing.T) *quarantineLab {
	t.Helper()
	return quarantineLabOn(t, startCommandLab(t))
}

// quarantineLabOn mở kết nối tới Agent Management đang chạy ở l.
func quarantineLabOn(t *testing.T, l *commandLab) *quarantineLab {
	t.Helper()
	identity := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	metrics, err := agentmanagement.NewQuarantineMetrics(prometheus.NewRegistry())
	require.NoError(t, err)
	return &quarantineLab{
		commandLab: l, files: am.NewAgentQuarantineServiceClient(conn),
		sweeper: agentmanagement.NewQuarantineSweeper(sharedDB, l.clock.now, slog.New(slog.DiscardHandler), metrics, nil),
	}
}

// restoreAgents tạo n bản cài như scanAgents, đã khai nhận lệnh khôi phục và danh sách ngoại lệ.
func (l *quarantineLab) restoreAgents(t *testing.T, n int) (agentIDs []string, groupID string) {
	t.Helper()
	agentIDs, groupID = l.scanAgents(t, n)
	declareRestore(t, agentIDs...)
	return agentIDs, groupID
}

// declareRestore ghi khả năng khôi phục của các bản cài như phiên gần nhất vừa khai: nhận lệnh khôi phục, và đang dùng danh
// sách ngoại lệ trống. Ghi bằng SQL để bài thử không phụ thuộc đường báo cáo policy.
func declareRestore(t *testing.T, agentIDs ...string) {
	t.Helper()
	execOwner(t, `UPDATE agent SET supported_commands = '{1,2}' WHERE agent_id = ANY($1::uuid[])`, agentIDs)
	execOwner(t, `
		INSERT INTO agent_policy (agent_id, section, supported, applied_digest, reported_at)
		SELECT unnest($1::uuid[]), 'file_exceptions', true, sha256(''), statement_timestamp()
		ON CONFLICT (agent_id, section) DO UPDATE SET supported = true, applied_digest = EXCLUDED.applied_digest`, agentIDs)
}

// applyExceptions ghi rằng Agent vừa báo đang dùng đúng danh sách ngoại lệ mới nhất.
func applyExceptions(t *testing.T, agentID string) {
	t.Helper()
	execOwner(t, `
		UPDATE agent_policy p SET applied_digest = e.digest, failed_digest = NULL, failure = NULL, reported_at = statement_timestamp()
		FROM agent_exception_target e WHERE e.agent_id = p.agent_id AND p.agent_id = $1 AND p.section = 'file_exceptions'`, agentID)
}

// contentHash là SHA-256 của một tệp có nội dung content.
func contentHash(content string) []byte {
	sum := sha256.Sum256([]byte(content))
	return sum[:]
}

// hold ghi một tệp đang cách ly của bản cài agentID, như sự kiện cách ly vừa được áp. sum nil là tệp không có mã băm.
func hold(t *testing.T, agentID, itemID string, sum []byte) {
	t.Helper()
	execOwner(t, `
		INSERT INTO agent_quarantine_item (agent_id, item_id, present, received_at, record_seq, file_name, path, sha256, quarantined_at)
		VALUES ($1, $2, true, now(), 1, $2 || '.dll', 'C:\KeToan\bin\' || $2 || '.dll', $3, now())`, agentID, itemID, sum)
}

// restoreRequest dựng yêu cầu khôi phục hợp lệ, hạn 24 giờ, với batch_id mới.
func restoreRequest(actor *am.AdminActor, agentID, itemID string) *am.RestoreQuarantineItemRequest {
	return &am.RestoreQuarantineItemRequest{Actor: actor, BatchId: uuid.NewString(), AgentId: agentID, ItemId: itemID, ExpiresInSeconds: 86400}
}

// restore khôi phục một tệp bằng quyền Administrator và trả mã lệnh vừa tạo. Test dừng khi không tạo được lệnh mới.
func (l *quarantineLab) restore(t *testing.T, agentID, itemID string) string {
	t.Helper()
	out, err := l.files.RestoreQuarantineItem(t.Context(), restoreRequest(commandActor("administrator"), agentID, itemID))
	require.NoError(t, err)
	require.False(t, out.GetExisting())
	return out.GetCommandId()
}

// remove gỡ ngoại lệ của mã sum bằng quyền của actor.
func (l *quarantineLab) remove(t *testing.T, actor *am.AdminActor, agentID string, sum []byte) error {
	t.Helper()
	_, err := l.files.RemoveFileException(t.Context(), &am.RemoveFileExceptionRequest{Actor: actor, AgentId: agentID, Sha256: sum})
	return err
}

// allowed trả các mã băm trong danh sách gửi xuống Agent, dạng hex, đúng thứ tự gửi. Kiểm luôn chuỗi băm của danh sách.
func allowed(t *testing.T, agentID string) []string {
	t.Helper()
	var content, digest []byte
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT COALESCE(e.content, ''), COALESCE(e.digest, sha256(''))
		FROM (VALUES ($1::uuid)) AS a(agent_id) LEFT JOIN agent_exception_target e ON e.agent_id = a.agent_id`, agentID).Scan(&content, &digest))
	require.Equal(t, digestOf(string(content)), digest)
	list := &uplink.FileExceptionsV1{}
	require.NoError(t, proto.Unmarshal(content, list))
	out := []string{}
	for _, sum := range list.GetSha256() {
		out = append(out, hex.EncodeToString(sum))
	}
	return out
}

// exceptions trả các mã băm mà trang Máy hiện là đang được phép, dạng hex, mới nhất trước.
func (l *quarantineLab) exceptions(t *testing.T, agentID string) []string {
	t.Helper()
	out, err := l.files.ListFileExceptions(t.Context(), &am.ListFileExceptionsRequest{Actor: commandActor("read_only"), AgentId: agentID, Limit: 100})
	require.NoError(t, err)
	sums := []string{}
	for _, item := range out.GetItems() {
		sums = append(sums, hex.EncodeToString(item.GetSha256()))
	}
	return sums
}

// settle chạy vòng quét ngoại lệ tới khi danh sách gửi xuống Agent đúng là want. Một bài thử chạy song song cũng quét được
// bản cài này và đang giữ khoá của nó, khi đó lượt của ta bỏ qua, nên phải thử lại.
func (l *quarantineLab) settle(t *testing.T, agentID string, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	var got []string
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		require.NoError(t, l.sweeper.Sweep(t.Context()))
		if got = allowed(t, agentID); len(got) == len(want) {
			break
		}
	}
	require.Equal(t, want, got)
	require.ElementsMatch(t, want, l.exceptions(t, agentID))
}

// finishCommand đặt một lệnh ở trạng thái state như consumer kết quả, lượt quét hạn hay thu hồi vừa ghi.
func finishCommand(t *testing.T, commandID, state string) {
	t.Helper()
	execOwner(t, `
		UPDATE agent_command SET state = $2, cancel_reason = CASE WHEN $2 = 'cancelled' THEN 'user' END,
			ended_at = CASE WHEN $2 NOT IN ('pending', 'sent', 'received', 'running') THEN now() END
		WHERE command_id = $1`, commandID, state)
}

// quarantineAudit là một dòng kiểm toán của phần tệp cách ly, phần test cần so.
type quarantineAudit struct{ Action, Object, ObjectID, Outcome, Reason, Details string }

// quarantineAudits đọc mọi dòng kiểm toán của một người dùng, cũ trước.
func quarantineAudits(t *testing.T, actor *am.AdminActor) []quarantineAudit {
	t.Helper()
	rows, err := managementOwnerDB.QueryContext(t.Context(), `
		SELECT action, object_type, COALESCE(object_id, ''), outcome, COALESCE(reason_code, ''), COALESCE(details::text, '')
		FROM audit_events WHERE actor_id = $1 ORDER BY occurred_at, action DESC, object_id`, actor.GetUserId())
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []quarantineAudit
	for rows.Next() {
		var a quarantineAudit
		require.NoError(t, rows.Scan(&a.Action, &a.Object, &a.ObjectID, &a.Outcome, &a.Reason, &a.Details))
		out = append(out, a)
	}
	require.NoError(t, rows.Err())
	return out
}
