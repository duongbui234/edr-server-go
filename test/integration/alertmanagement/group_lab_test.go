package alertmanagement_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"net"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	agents "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// Agent Management giả cho các test quy tắc theo nhóm: chỉ có GetGroupDirectory, qua mTLS thật (06.19 mục 20).

// rootGroupID là nhóm gốc "Toàn tổ chức".
var rootGroupID = uuid.MustParse(agents.RootGroupID)

// fakeDirectory giữ một cây nhóm sửa được và trả nó như Agent Management: "không đổi" khi dấu khớp.
type fakeDirectory struct {
	am.UnimplementedGroupDirectoryServiceServer

	mu       sync.Mutex
	groups   map[uuid.UUID]*am.DirectoryGroup // Cây hiện tại, kể cả nhóm đã xoá.
	down     bool                             // true: mọi lời gọi lỗi UNAVAILABLE.
	rootless bool                             // true: trả lời đầy đủ mà thiếu nhóm gốc, như một kho trống hay sai.
}

// newFakeDirectory dựng cây có nhóm gốc, "Kế toán" (groupA) và "Kho" (groupB).
func newFakeDirectory() *fakeDirectory {
	f := &fakeDirectory{groups: map[uuid.UUID]*am.DirectoryGroup{}}
	f.groups[rootGroupID] = &am.DirectoryGroup{GroupId: rootGroupID.String(), Name: "Toàn tổ chức"}
	f.put(groupA, "Kế toán", rootGroupID)
	f.put(groupB, "Kho", rootGroupID)
	return f
}

// put thêm nhóm, hoặc đổi tên và dời nhóm đang có.
func (f *fakeDirectory) put(id uuid.UUID, name string, parent uuid.UUID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.groups[id] = &am.DirectoryGroup{GroupId: id.String(), Name: name, ParentId: parent.String()}
}

// delete đánh dấu một nhóm đã xoá, giữ nhóm cha như Agent Management.
func (f *fakeDirectory) delete(id uuid.UUID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	next := proto.Clone(f.groups[id]).(*am.DirectoryGroup) // Bản cũ có thể còn đang được gửi đi.
	next.Deleted = true
	f.groups[id] = next
}

// forget bỏ hẳn một nhóm khỏi danh sách, như khi Agent Management khôi phục về bản cũ hơn lúc tạo nhóm.
func (f *fakeDirectory) forget(id uuid.UUID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.groups, id)
}

// setDown làm Agent Management dừng hoặc chạy lại.
func (f *fakeDirectory) setDown(down bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.down = down
}

// setRootless bật hoặc tắt việc trả danh sách thiếu nhóm gốc.
func (f *fakeDirectory) setRootless(rootless bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rootless = rootless
}

// GetGroupDirectory trả cả cây theo thứ tự group_id, hoặc unchanged khi dấu khớp.
func (f *fakeDirectory) GetGroupDirectory(_ context.Context, req *am.GetGroupDirectoryRequest) (*am.GetGroupDirectoryResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return nil, status.Error(codes.Unavailable, "Agent Management giả đang dừng")
	}
	out := &am.GetGroupDirectoryResponse{}
	for _, id := range slices.SortedFunc(maps.Keys(f.groups), func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) }) {
		if f.rootless && id == rootGroupID {
			continue
		}
		out.Groups = append(out.Groups, f.groups[id])
	}
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(out)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	out.Fingerprint = hex.EncodeToString(sum[:])
	if out.Fingerprint == req.GetKnownFingerprint() {
		return &am.GetGroupDirectoryResponse{Unchanged: true, Fingerprint: out.Fingerprint}, nil
	}
	return out, nil
}

// listen mở bên giả trên một cổng thật: server trình chứng chỉ agent-management và chỉ nhận alert-management. Trả địa
// chỉ.
func (f *fakeDirectory) listen(t *testing.T, load func(name string) *mtls.Identity) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer(grpc.Creds(credentials.NewTLS(load(mtls.AgentManagement).ServerTLS(mtls.AlertManagement))))
	am.RegisterGroupDirectoryServiceServer(server, f)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	return listener.Addr().String()
}

// client mở bên giả và trả client dùng đúng cặp khoá gọi đi của Alert Management.
func (f *fakeDirectory) client(t *testing.T) am.GroupDirectoryServiceClient {
	t.Helper()
	dir, load := internalIdentities(t)
	pair := filepath.Join(dir, mtls.AlertManagement, mtls.ClientPairDir)
	caller, err := mtls.Load(filepath.Join(pair, "ca.crt"), filepath.Join(pair, "tls.crt"), filepath.Join(pair, "tls.key"), mtls.AlertManagement)
	require.NoError(t, err)
	conn, err := caller.Dial(f.listen(t, load), mtls.AgentManagement)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return am.NewGroupDirectoryServiceClient(conn)
}

// newGroupLab là mailLab có Agent Management giả. Bản chép cây còn trống tới lần maintain đầu.
func newGroupLab(t *testing.T) (*mailLab, *fakeDirectory) {
	t.Helper()
	tree := newFakeDirectory()
	return newMailLab(t, alertmanagement.WithGroupDirectory(tree.client(t))), tree
}

// maintain chạy một lượt việc định kỳ (đồng bộ cây, xét lại, kiểm đường gọi) và đòi không lỗi.
func (l *mailLab) maintain(t *testing.T) {
	t.Helper()
	require.NoError(t, l.store.MaintainEmail(t.Context()))
}

// inGroup đặt quy tắc cho một nhóm.
func inGroup(group uuid.UUID) func(*alertsv1.EmailRuleSpec) {
	return func(s *alertsv1.EmailRuleSpec) { s.GroupId = group.String() }
}

// from đổi Máy của bản tin sang Máy số machine, đang ở nhóm group.
func from(machine int, group uuid.UUID) func(*alertcontract.Message) {
	return func(m *alertcontract.Message) {
		m.Agents = []alertcontract.Agent{{ID: agentID(machine), GroupID: group, Hostname: "KT-02", LastSeen: baseDay}}
	}
}

// matched trả số dòng khớp của quy tắc rule với cảnh báo thứ n (0 hoặc 1).
func (l *mailLab) matched(t *testing.T, rule *alertsv1.EmailRule, n int) int64 {
	t.Helper()
	id := alertID(n)
	return l.number(t, "SELECT count(*) FROM email_match WHERE rule_id = $1 AND alert_id = $2", rule.GetRuleId(), id[:])
}

// listed trả quy tắc rule đúng như trang Quy tắc email đang thấy.
func (l *mailLab) listed(t *testing.T, rule *alertsv1.EmailRule) *alertsv1.EmailRule {
	t.Helper()
	for _, r := range l.list(t).GetRules() {
		if r.GetRuleId() == rule.GetRuleId() {
			return r
		}
	}
	require.FailNow(t, "không thấy quy tắc", rule.GetRuleId())
	return nil
}

// createError tạo một quy tắc và trả lỗi của lời gọi.
func (l *mailLab) createError(t *testing.T, edit func(*alertsv1.EmailRuleSpec)) error {
	t.Helper()
	_, err := l.rules.CreateEmailRule(t.Context(), &alertsv1.CreateEmailRuleRequest{Actor: adminActor(), RequestId: uuid.NewString(), Spec: spec(edit)})
	return err
}
