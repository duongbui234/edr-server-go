package integration

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// treeLab là một kho sự kiện thật cùng Event Search, đủ để dựng cây tiến trình qua RPC
// công khai. Mỗi bài con dùng một bản cài riêng (agent) nên không thấy sự kiện của bài khác.
type treeLab struct {
	*scanLab
	srv *eventsearch.Server
}

// newTreeLab dựng một kho và một Event Search có kiểm toán.
func newTreeLab(t *testing.T) *treeLab {
	t.Helper()
	lab := newScanLab(t)
	recorder := audit.New("event-search", slog.New(slog.NewTextHandler(io.Discard, nil)), prometheus.NewRegistry())
	srv, err := eventsearch.NewServer(lab.httpURL, lab.searchPassword, time.Now, 5*time.Second, eventSearchRuntimeDB, recorder)
	require.NoError(t, err)
	return &treeLab{scanLab: lab, srv: srv}
}

// installation trả một lab cùng kho và server nhưng là một bản cài khác.
func (l *treeLab) installation() *treeLab {
	copied := *l.scanLab
	copied.agent = uuid.NewString()
	return &treeLab{scanLab: &copied, srv: l.srv}
}

// at trả giờ sau đầu kho after.
func (l *treeLab) at(after time.Duration) time.Time { return l.start.Add(after) }

// put1 ghi một sự kiện loại class, activity phát sinh lúc moment. Kết quả là 0 (nguồn không báo), như Event
// normalize ghi cho mọi loại trừ đăng nhập và lần chạy bị chặn.
func (l *treeLab) put1(t *testing.T, class, activity int, moment time.Time, fields map[string]any, edit ...func(*scanRow)) scanRow {
	t.Helper()
	fields["class_uid"], fields["activity_id"] = class, activity // Event normalize luôn ghi hai trường này.
	row := l.event(t, class, activity, fields, func(r *scanRow) {
		r.Time, r.ReceivedAt, r.IngestTime = formatStoreTime(moment), formatStoreTime(moment), formatStoreTime(moment)
		r.StatusID = 0
		for _, change := range edit {
			change(r)
		}
	})
	l.put(t, row)
	return row
}

// launch ghi sự kiện khởi chạy tiến trình pid có cha parent và tên name lúc after.
func (l *treeLab) launch(t *testing.T, after time.Duration, pid, parent int, name string, edit ...func(*scanRow)) scanRow {
	t.Helper()
	return l.put1(t, 1007, 1, l.at(after), l.launchFields(after, pid, parent, name), edit...)
}

// launchUnder như launch, thêm giờ tạo của tiến trình cha: cha ra đời lúc parentBorn sau đầu kho.
func (l *treeLab) launchUnder(t *testing.T, after time.Duration, pid, parent int, parentBorn time.Duration, name string) scanRow {
	t.Helper()
	fields := l.launchFields(after, pid, parent, name)
	fields["process"].(map[string]any)["parent_process"].(map[string]any)["created_time"] = l.at(parentBorn).UnixMilli()
	return l.put1(t, 1007, 1, l.at(after), fields)
}

// blocked ghi một lần chạy bị chặn (LLD 9.4 mục 8.2): vẫn là khởi chạy, nhưng thất bại và kèm mục policy đã chặn.
func (l *treeLab) blocked(t *testing.T, after time.Duration, pid, parent int, name string) scanRow {
	t.Helper()
	fields := l.launchFields(after, pid, parent, name)
	fields["status_id"], fields["action_id"], fields["disposition_id"] = 2, 2, 2
	fields["edr"] = map[string]any{"app_block": map[string]any{"kind": "file", "value": `C:\Windows\` + name, "attempts": 1}}
	return l.put1(t, 1007, 1, l.at(after), fields, func(r *scanRow) { r.StatusID = 2 })
}

// launchFields là phần OCSF của một lần khởi chạy, như Event normalize ghi.
func (l *treeLab) launchFields(after time.Duration, pid, parent int, name string) map[string]any {
	return map[string]any{
		"process": map[string]any{
			"pid": pid, "name": name, "cmd_line": name + " /x", "created_time": l.at(after).UnixMilli(),
			"file": map[string]any{"path": `C:\Windows\` + name}, "user": map[string]any{"name": `KT05\ketoan01`},
			"parent_process": map[string]any{"pid": parent},
		},
		"actor": map[string]any{"process": map[string]any{"pid": parent}},
	}
}

// terminate ghi sự kiện kết thúc của tiến trình pid lúc after.
func (l *treeLab) terminate(t *testing.T, after time.Duration, pid int) scanRow {
	t.Helper()
	moment := l.at(after)
	return l.put1(t, 1007, 2, moment, map[string]any{
		"process": map[string]any{"pid": pid, "terminated_time": moment.UnixMilli()},
	})
}

// connection ghi một kết nối mạng do tiến trình pid mở lúc after.
func (l *treeLab) connection(t *testing.T, after time.Duration, pid int) scanRow {
	t.Helper()
	return l.put1(t, 4001, 1, l.at(after), map[string]any{"actor": map[string]any{"process": map[string]any{"pid": pid}}})
}

// tree gọi GetProcessTree quanh sự kiện row.
func (l *treeLab) tree(t *testing.T, actor *am.AdminActor, row scanRow, holds ...*am.GetUplinkHoldsResponse) (*es.GetProcessTreeResponse, error) {
	t.Helper()
	held := noHolds()
	if len(holds) > 0 {
		held = holds[0]
	}
	return l.srv.GetProcessTree(t.Context(), &es.GetProcessTreeRequest{
		Actor: actor, Holds: held, EventId: row.EventID, EventTime: timestamppb.New(parseStoreTime(t, row.Time)),
	})
}

// shape rút cây về một dòng mỗi nút, theo thứ tự trả về: "PID tên cha=PID liên-kết", thêm
// "bị-chặn" ở lần chạy bị chặn và "xem" ở nút của sự kiện đang xem. Nút chỉ biết PID có tên "?".
func shape(tree *es.GetProcessTreeResponse) []string {
	pids := map[string]int64{}
	var lines []string
	for _, node := range tree.GetNodes() {
		pids[node.GetNodeId()] = node.GetPid()
		name := node.GetName()
		if node.GetEventId() == "" {
			name = "?"
		}
		parent := "-"
		if id := node.GetParentNodeId(); id != "" {
			pid, seen := pids[id] // Cha phải đứng trước con trong phản hồi.
			parent = fmt.Sprint(pid)
			if !seen {
				parent = "chưa-thấy-cha"
			}
		}
		link := strings.ToLower(strings.TrimPrefix(node.GetParentLink().String(), "PARENT_LINK_"))
		line := fmt.Sprintf("%d %s cha=%s %s", node.GetPid(), name, parent, link)
		if node.GetBlocked() {
			line += " bị-chặn"
		}
		if node.GetNodeId() == tree.GetFocusNodeId() {
			line += " xem"
		}
		lines = append(lines, line)
	}
	return lines
}

// Cây tiến trình quanh một sự kiện (LLD 9.9 mục 9): lên cha, xuống con, liên kết suy theo
// PID và giờ, chỗ thiếu nói rõ, không lộ gì ngoài phạm vi của người xem.
func TestProcessTree(t *testing.T) {
	t.Parallel()
	lab := newTreeLab(t)
	actor := savedActor("an", "soc_analyst")

	t.Run("chuỗi cha con quanh certutil, thiếu cha trên cùng, ghi kiểm toán", func(t *testing.T) {
		lab := lab.installation()
		lab.launch(t, 0, 10, 1, "explorer.exe")
		lab.launch(t, time.Minute, 20, 10, "winword.exe")
		lab.launch(t, 2*time.Minute, 30, 20, "cmd.exe")
		certutil := lab.launch(t, 3*time.Minute, 40, 30, "certutil.exe")
		lab.launch(t, 4*time.Minute, 50, 40, "whoami.exe")
		lab.terminate(t, 5*time.Minute, 40)
		lab.launch(t, 6*time.Minute, 60, 99, "notepad.exe") // Không dính gì tới chuỗi.
		lab.terminate(t, 7*time.Minute, 20)                 // winword đóng: nút cha cũng phải có giờ kết thúc.

		tree, err := lab.tree(t, actor, certutil)
		require.NoError(t, err)
		require.Equal(t, []string{
			"1 ? cha=- unspecified",
			"10 explorer.exe cha=1 missing",
			"20 winword.exe cha=10 inferred",
			"30 cmd.exe cha=20 inferred",
			"40 certutil.exe cha=30 inferred xem",
			"50 whoami.exe cha=40 inferred",
		}, shape(tree))
		require.True(t, tree.GetComplete())
		require.False(t, tree.GetTruncated())

		focus := tree.GetNodes()[4]
		require.Equal(t, "certutil.exe /x", focus.GetCmdLine())
		require.Equal(t, `C:\Windows\certutil.exe`, focus.GetPath())
		require.Equal(t, `KT05\ketoan01`, focus.GetUserName())
		require.Equal(t, certutil.EventID, focus.GetEventId())
		require.True(t, focus.GetStartedAt().AsTime().Equal(lab.at(3*time.Minute)))
		require.True(t, focus.GetEventTime().AsTime().Equal(lab.at(3*time.Minute)))
		require.True(t, focus.GetEndedAt().AsTime().Equal(lab.at(5*time.Minute)))
		winword, cmd := tree.GetNodes()[2], tree.GetNodes()[3]
		require.True(t, winword.GetEndedAt().AsTime().Equal(lab.at(7*time.Minute)), "%v", winword.GetEndedAt())
		require.Nil(t, cmd.GetEndedAt(), "cmd.exe chưa thấy kết thúc")

		var audited int
		require.NoError(t, eventSearchOwnerDB.QueryRowContext(t.Context(), `
			SELECT count(*) FROM audit_events
			WHERE actor_id = $1 AND action = 'events.process_tree' AND object_type = 'event' AND object_id = $2
			  AND outcome = 'success'`, actor.GetUserId(), certutil.EventID).Scan(&audited))
		require.Equal(t, 1, audited)
	})

	t.Run("PID dùng lại và cha kết thúc trước khi con ra đời thì không nối nhầm", func(t *testing.T) {
		lab := lab.installation()
		old := lab.launch(t, 0, 500, 1, "old.exe")
		lab.launch(t, 30*time.Second, 550, 500, "old-child.exe")
		lab.terminate(t, time.Minute, 500)
		reused := lab.launch(t, 2*time.Minute, 500, 1, "new.exe")
		child := lab.launch(t, 3*time.Minute, 600, 500, "child.exe")
		lab.launch(t, 0, 700, 1, "gone.exe")
		lab.terminate(t, time.Minute, 700)
		orphan := lab.launch(t, 3*time.Minute, 800, 700, "orphan.exe")

		tree, err := lab.tree(t, actor, child)
		require.NoError(t, err)
		require.Equal(t, []string{
			"1 ? cha=- unspecified", "500 new.exe cha=1 missing", "600 child.exe cha=500 inferred xem",
		}, shape(tree))

		tree, err = lab.tree(t, actor, orphan)
		require.NoError(t, err)
		require.Equal(t, []string{"700 ? cha=- unspecified", "800 orphan.exe cha=700 missing xem"}, shape(tree))

		tree, err = lab.tree(t, actor, old)
		require.NoError(t, err)
		require.Equal(t, []string{
			"1 ? cha=- unspecified", "500 old.exe cha=1 missing xem", "550 old-child.exe cha=500 inferred",
		}, shape(tree))

		tree, err = lab.tree(t, actor, reused)
		require.NoError(t, err)
		require.Equal(t, []string{
			"1 ? cha=- unspecified", "500 new.exe cha=1 missing xem", "600 child.exe cha=500 inferred",
		}, shape(tree))
	})

	t.Run("có giờ tạo của cha thì liên kết chắc chắn và PID dùng lại không nối nhầm", func(t *testing.T) {
		lab := lab.installation()
		old := lab.launch(t, 0, 500, 1, "old.exe")
		oldChild := lab.launchUnder(t, 30*time.Second, 600, 500, 0, "old-child.exe")
		lab.launch(t, 2*time.Minute, 500, 1, "new.exe") // Agent mất bản ghi kết thúc của old.exe.
		newChild := lab.launchUnder(t, 3*time.Minute, 700, 500, 2*time.Minute, "new-child.exe")

		tree, err := lab.tree(t, actor, oldChild)
		require.NoError(t, err)
		require.Equal(t, []string{
			"1 ? cha=- unspecified", "500 old.exe cha=1 missing", "600 old-child.exe cha=500 exact xem",
		}, shape(tree))
		tree, err = lab.tree(t, actor, newChild)
		require.NoError(t, err)
		require.Equal(t, []string{
			"1 ? cha=- unspecified", "500 new.exe cha=1 missing", "700 new-child.exe cha=500 exact xem",
		}, shape(tree))
		tree, err = lab.tree(t, actor, old)
		require.NoError(t, err)
		require.Equal(t, []string{
			"1 ? cha=- unspecified", "500 old.exe cha=1 missing xem", "600 old-child.exe cha=500 exact",
		}, shape(tree))

		// PID 800 được dùng lại nhưng mất sự kiện khởi chạy của tiến trình sau: chỉ giờ tạo của
		// cha mới cho biết lần khởi chạy cũ không phải cha.
		stale := lab.launch(t, 0, 800, 1, "stale.exe")
		stray := lab.launchUnder(t, 3*time.Minute, 900, 800, 2*time.Minute, "stray.exe")
		tree, err = lab.tree(t, actor, stray)
		require.NoError(t, err)
		require.Equal(t, []string{"800 ? cha=- unspecified", "900 stray.exe cha=800 missing xem"}, shape(tree))
		tree, err = lab.tree(t, actor, stale)
		require.NoError(t, err)
		require.Equal(t, []string{"1 ? cha=- unspecified", "800 stale.exe cha=1 missing xem"}, shape(tree))
	})

	t.Run("giờ tạo của cha không so được thì vẫn suy đoán theo giờ", func(t *testing.T) {
		lab := lab.installation()
		// Lần khởi chạy của cha không ghi giờ tạo của chính nó.
		fields := lab.launchFields(0, 40, 1, "quiet.exe")
		delete(fields["process"].(map[string]any), "created_time")
		lab.put1(t, 1007, 1, lab.at(0), fields)
		child := lab.launchUnder(t, time.Minute, 41, 40, -time.Second, "child.exe")
		tree, err := lab.tree(t, actor, child)
		require.NoError(t, err)
		require.Equal(t, []string{
			"1 ? cha=- unspecified", "40 quiet.exe cha=1 missing", "41 child.exe cha=40 inferred xem",
		}, shape(tree))

		// Chỉ biết PID của tiến trình đang xem: con ghi cha ra đời sau sự kiện này là con của một
		// tiến trình khác dùng lại PID.
		seen := lab.connection(t, time.Minute, 4312)
		lab.launchUnder(t, 2*time.Minute, 90, 4312, -10*time.Minute, "earlier.exe")
		lab.launchUnder(t, 10*time.Minute, 91, 4312, 5*time.Minute, "later.exe")
		tree, err = lab.tree(t, actor, seen)
		require.NoError(t, err)
		require.Equal(t, []string{"4312 ? cha=- unspecified xem", "90 earlier.exe cha=4312 inferred"}, shape(tree))
	})

	// Chặn ứng dụng không cho chạy thì Windows vẫn đã cấp một PID, rồi trả lại ngay (LLD 9.4 mục 8.2). Tiến trình
	// sau dùng lại PID đó; nối nó, hay con của nó, vào lần chạy bị chặn là nói sai việc đã xảy ra.
	t.Run("lần chạy bị chặn hiện trong cây mà không có con và không thành cha", func(t *testing.T) {
		lab := lab.installation()
		lab.launch(t, 0, 10, 0, "explorer.exe")
		psexec := lab.blocked(t, time.Minute, 500, 10, "psexec.exe")
		lab.launch(t, 2*time.Minute, 500, 10, "notepad.exe") // Dùng lại PID 500.
		child := lab.launch(t, 3*time.Minute, 600, 500, "splwow64.exe")

		tree, err := lab.tree(t, actor, child)
		require.NoError(t, err)
		require.Equal(t, []string{
			"10 explorer.exe cha=- unspecified", "500 notepad.exe cha=10 inferred", "600 splwow64.exe cha=500 inferred xem",
		}, shape(tree))

		tree, err = lab.tree(t, actor, psexec)
		require.NoError(t, err)
		require.Equal(t, []string{
			"10 explorer.exe cha=- unspecified", "500 psexec.exe cha=10 inferred bị-chặn xem",
		}, shape(tree), "splwow64.exe là con của tiến trình dùng lại PID, không phải của psexec.exe")
		require.True(t, tree.GetComplete())
		require.Equal(t, psexec.EventID, tree.GetNodes()[1].GetEventId())
		require.Nil(t, tree.GetNodes()[1].GetEndedAt(), "chưa bao giờ chạy nên không có lúc kết thúc")

		// Từ tiến trình cha nhìn xuống: thấy cả lần bị chặn, và chỉ notepad.exe có con.
		var explorer scanRow
		explorer.EventID, explorer.Time = tree.GetNodes()[0].GetEventId(), formatStoreTime(lab.at(0))
		tree, err = lab.tree(t, actor, explorer)
		require.NoError(t, err)
		require.Equal(t, []string{
			"10 explorer.exe cha=- unspecified xem", "500 psexec.exe cha=10 inferred bị-chặn", "500 notepad.exe cha=10 inferred",
			"600 splwow64.exe cha=500 inferred",
		}, shape(tree))
		require.False(t, tree.GetTruncated())
	})

	t.Run("mất sự kiện khởi chạy của tiến trình dùng lại PID thì ghi thiếu, không đoán qua lần bị chặn", func(t *testing.T) {
		lab := lab.installation()
		explorer := lab.launch(t, 0, 10, 0, "explorer.exe")
		old := lab.launch(t, 0, 500, 0, "old.exe") // Agent mất bản ghi kết thúc của nó.
		psexec := lab.blocked(t, time.Minute, 500, 10, "psexec.exe")
		guessed := lab.launch(t, 3*time.Minute, 600, 500, "child.exe")
		want := []string{"500 ? cha=- unspecified", "600 child.exe cha=500 missing xem"}
		tree, err := lab.tree(t, actor, guessed)
		require.NoError(t, err)
		require.Equal(t, want, shape(tree), "old.exe đã trả PID 500 trước khi psexec.exe nhận nó")
		tree, err = lab.tree(t, actor, old)
		require.NoError(t, err)
		require.Equal(t, []string{"500 old.exe cha=- unspecified xem"}, shape(tree))
		// Nhìn từ trên xuống cũng vậy: child.exe không thành con của psexec.exe, dù là nút đang xem hay nút con.
		tree, err = lab.tree(t, actor, psexec)
		require.NoError(t, err)
		require.Equal(t, []string{"10 explorer.exe cha=- unspecified", "500 psexec.exe cha=10 inferred bị-chặn xem"}, shape(tree))
		tree, err = lab.tree(t, actor, explorer)
		require.NoError(t, err)
		require.Equal(t, []string{"10 explorer.exe cha=- unspecified xem", "500 psexec.exe cha=10 inferred bị-chặn"}, shape(tree))

		// Con ghi giờ tạo của cha: trùng cả PID lẫn giờ với lần bị chặn vẫn không phải cha.
		lab.blocked(t, 5*time.Minute, 700, 10, "psexec.exe")
		exact := lab.launchUnder(t, 6*time.Minute, 800, 700, 5*time.Minute, "child.exe")
		tree, err = lab.tree(t, actor, exact)
		require.NoError(t, err)
		require.Equal(t, []string{"700 ? cha=- unspecified", "800 child.exe cha=700 missing xem"}, shape(tree))

		// Lần khởi chạy không ghi giờ tạo mà đứng trước lần bị chặn thì cũng không còn là cha được.
		fields := lab.launchFields(7*time.Minute, 900, 0, "quiet.exe")
		delete(fields["process"].(map[string]any), "created_time")
		lab.put1(t, 1007, 1, lab.at(7*time.Minute), fields)
		lab.blocked(t, 8*time.Minute, 900, 10, "psexec.exe")
		later := lab.launchUnder(t, 9*time.Minute, 950, 900, 8*time.Minute+30*time.Second, "child.exe")
		tree, err = lab.tree(t, actor, later)
		require.NoError(t, err)
		require.Equal(t, []string{"900 ? cha=- unspecified", "950 child.exe cha=900 missing xem"}, shape(tree))
	})

	t.Run("sự kiện khác loại tiến trình lấy tiến trình đã gây ra nó", func(t *testing.T) {
		lab := lab.installation()
		lab.launch(t, 0, 30, 1, "cmd.exe")
		byCmd := lab.connection(t, time.Minute, 30)
		unknown := lab.connection(t, time.Minute, 4312)
		lab.launch(t, 2*time.Minute, 90, 4312, "after.exe")

		tree, err := lab.tree(t, actor, byCmd)
		require.NoError(t, err)
		require.Equal(t, []string{"1 ? cha=- unspecified", "30 cmd.exe cha=1 missing xem"}, shape(tree))

		// Không có sự kiện khởi chạy của chính nó: chỉ biết PID, con vẫn hiện.
		tree, err = lab.tree(t, actor, unknown)
		require.NoError(t, err)
		require.Equal(t, []string{"4312 ? cha=- unspecified xem", "90 after.exe cha=4312 inferred"}, shape(tree))
		require.Nil(t, tree.GetNodes()[0].GetStartedAt())
	})

	t.Run("sự kiện không gắn tiến trình, ID không có và yêu cầu sai", func(t *testing.T) {
		lab := lab.installation()
		logon := lab.put1(t, 3002, 1, lab.at(0), map[string]any{"user": map[string]any{"name": "an"}})
		_, err := lab.tree(t, actor, logon)
		require.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
		require.Equal(t, "EVENT_NO_PROCESS", rpcerr.Reason(err))

		missing := logon
		missing.EventID = strings.Repeat("0", 64)
		_, err = lab.tree(t, actor, missing)
		require.Equal(t, codes.NotFound, status.Code(err), "%v", err)

		for name, req := range map[string]*es.GetProcessTreeRequest{
			"ID sai":      {Actor: actor, Holds: noHolds(), EventId: "xyz", EventTime: timestamppb.New(lab.at(0))},
			"thiếu giờ":   {Actor: actor, Holds: noHolds(), EventId: logon.EventID},
			"thiếu chặn":  {Actor: actor, EventId: logon.EventID, EventTime: timestamppb.New(lab.at(0))},
			"thiếu actor": {Holds: noHolds(), EventId: logon.EventID, EventTime: timestamppb.New(lab.at(0))},
		} {
			_, err := lab.srv.GetProcessTree(t.Context(), req)
			want := map[string]codes.Code{"thiếu chặn": codes.Unavailable, "thiếu actor": codes.PermissionDenied}[name]
			if want == codes.OK {
				want = codes.InvalidArgument
			}
			require.Equal(t, want, status.Code(err), "%s: %v", name, err)
		}
	})

	t.Run("quá 10 tầng cha, 3 tầng con hay 200 nút thì dừng và nói rõ", func(t *testing.T) {
		lab := lab.installation()
		rows := map[int]scanRow{}
		for i := range 13 { // PID 101 sinh 102, 102 sinh 103, ... tới 113.
			rows[101+i] = lab.launch(t, time.Duration(i)*time.Second, 101+i, 100+i, "x.exe")
		}
		tree, err := lab.tree(t, actor, rows[113])
		require.NoError(t, err)
		lines := shape(tree)
		require.Len(t, lines, 12)
		require.Equal(t, "102 ? cha=- unspecified", lines[0])
		require.Equal(t, "103 x.exe cha=102 not_searched", lines[1])
		require.Equal(t, "113 x.exe cha=112 inferred xem", lines[11])
		require.True(t, tree.GetComplete())

		tree, err = lab.tree(t, actor, rows[101])
		require.NoError(t, err)
		require.Equal(t, []string{
			"100 ? cha=- unspecified", "101 x.exe cha=100 missing xem",
			"102 x.exe cha=101 inferred", "103 x.exe cha=102 inferred", "104 x.exe cha=103 inferred",
		}, shape(tree))
		require.True(t, tree.GetTruncated(), "còn tầng con thứ tư")

		tree, err = lab.tree(t, actor, rows[110])
		require.NoError(t, err)
		require.False(t, tree.GetTruncated(), "đúng ba tầng con thì không cắt")

		root := lab.launch(t, time.Minute, 2000, 0, "root.exe")
		var many []scanRow
		for i := range 210 {
			moment := formatStoreTime(lab.at(2*time.Minute + time.Duration(i)*time.Millisecond))
			many = append(many, lab.event(t, 1007, 1, map[string]any{"process": map[string]any{
				"pid": 3000 + i, "parent_process": map[string]any{"pid": 2000},
			}}, func(r *scanRow) { r.Time, r.ReceivedAt, r.IngestTime, r.StatusID = moment, moment, moment, 0 }))
		}
		lab.put(t, many...)
		tree, err = lab.tree(t, actor, root)
		require.NoError(t, err)
		require.Len(t, tree.GetNodes(), 200)
		require.True(t, tree.GetTruncated())
		require.Equal(t, "2000 root.exe cha=- unspecified xem", shape(tree)[0], "PID cha 0 thì không có nút thiếu")
	})

	t.Run("bản gửi lại không chiếm chỗ trong 1.000 ứng viên của một tầng", func(t *testing.T) {
		lab := lab.installation()
		root := lab.launch(t, 0, 10, 0, "root.exe")
		// ended dựng n sự kiện kết thúc của các con (PID từ first), phát sinh từ sau from. Chúng là
		// ứng viên của tầng con nhưng không thành nút.
		ended := func(first, n int, from time.Duration) []scanRow {
			var rows []scanRow
			for i := range n {
				moment := formatStoreTime(lab.at(from + time.Duration(i)*time.Millisecond))
				rows = append(rows, lab.event(t, 1007, 2, map[string]any{"process": map[string]any{
					"pid": first + i, "parent_process": map[string]any{"pid": 10},
				}}, func(r *scanRow) { r.Time, r.ReceivedAt, r.IngestTime = moment, moment, moment }))
			}
			return rows
		}
		once := ended(5000, 500, time.Second)
		lab.put(t, append(once, once...)...) // 1.000 dòng nhưng chỉ 500 sự kiện.
		lab.launch(t, time.Minute, 20, 10, "last.exe")

		tree, err := lab.tree(t, actor, root)
		require.NoError(t, err)
		require.Equal(t, []string{"10 root.exe cha=- unspecified xem", "20 last.exe cha=10 inferred"}, shape(tree))
		require.False(t, tree.GetTruncated(), "chưa sự kiện nào bị cắt")

		lab.put(t, ended(6000, 600, 2*time.Second)...) // Hơn 1.000 sự kiện khác nhau thì bị cắt thật.
		tree, err = lab.tree(t, actor, root)
		require.NoError(t, err)
		require.True(t, tree.GetTruncated())
	})

	t.Run("ngoài nhóm và đang bị chặn thì không lộ", func(t *testing.T) {
		lab := lab.installation()
		other := uuid.NewString()
		otherGroup := func(r *scanRow) { r.GroupID = other }
		top := lab.launch(t, 0, 10, 0, "top.exe")
		hidden := lab.launch(t, time.Minute, 20, 10, "hidden.exe", otherGroup)
		bottom := lab.launch(t, 2*time.Minute, 30, 20, "bottom.exe")
		limited := &am.AdminActor{UserId: uuid.NewString(), Username: "chi", Role: "read_only", Ip: "127.0.0.1", GroupIds: []string{lab.group}}

		tree, err := lab.tree(t, limited, bottom)
		require.NoError(t, err)
		require.Equal(t, []string{"20 ? cha=- unspecified", "30 bottom.exe cha=20 missing xem"}, shape(tree))
		tree, err = lab.tree(t, limited, top)
		require.NoError(t, err)
		require.Equal(t, []string{"10 top.exe cha=- unspecified xem"}, shape(tree))
		_, err = lab.tree(t, limited, hidden)
		require.Equal(t, codes.NotFound, status.Code(err), "%v", err)

		held := &am.GetUplinkHoldsResponse{Complete: true, Holds: []*am.UplinkHold{{
			AgentId: lab.agent, Stream: uplinkv1.Stream_STREAM_TELEMETRY, FirstSeq: hidden.RecordSeq, LastSeq: hidden.RecordSeq}}}
		tree, err = lab.tree(t, actor, bottom, held)
		require.NoError(t, err)
		require.Equal(t, []string{"20 ? cha=- unspecified", "30 bottom.exe cha=20 missing xem"}, shape(tree))
		tree, err = lab.tree(t, actor, bottom)
		require.NoError(t, err)
		require.Equal(t, []string{
			"10 top.exe cha=- unspecified", "20 hidden.exe cha=10 inferred", "30 bottom.exe cha=20 inferred xem",
		}, shape(tree), "quản trị mọi nhóm, không chặn thì thấy đủ")
	})

	t.Run("hết giờ thì trả phần đã dựng và nói còn chưa tìm", func(t *testing.T) {
		lab := lab.installation()
		lab.launch(t, 0, 10, 1, "a.exe")
		lab.launch(t, time.Minute, 20, 10, "b.exe")
		focus := lab.launch(t, 2*time.Minute, 30, 20, "c.exe")
		lab.launch(t, 3*time.Minute, 40, 30, "d.exe")

		now := time.Now()
		holds, err := eventread.NewHolds(noHolds(), now)
		require.NoError(t, err)
		// Tài khoản của Event Search: chỉ nó được gửi hạn riêng cho từng câu.
		endpoint, err := url.Parse(lab.httpURL)
		require.NoError(t, err)
		reader := eventread.NewStore(*endpoint, eventstorecontract.EventSearchUser, lab.searchPassword, http.DefaultClient, 5*time.Second)
		view, err := eventread.Open(reader, holds, eventread.Scope{All: true}, now)
		require.NoError(t, err)
		calls := 0
		tree, err := view.ProcessTree(t.Context(), eventread.TreeParams{
			Focus:  eventread.Ref{EventID: focus.EventID, Time: parseStoreTime(t, focus.Time)},
			Cancel: now.Add(15 * time.Second),
			// Câu đầu (tìm cha) còn giờ, từ câu sau đã quá hạn.
			Clock: func() time.Time {
				if calls++; calls == 1 {
					return now
				}
				return now.Add(time.Minute)
			},
		})
		require.NoError(t, err)
		require.False(t, tree.Complete)
		require.Len(t, tree.Nodes, 3)
		require.Equal(t, []eventread.ParentLink{eventread.NoParent, eventread.LinkNotSearched, eventread.LinkInferred},
			[]eventread.ParentLink{tree.Nodes[0].Link, tree.Nodes[1].Link, tree.Nodes[2].Link})
		require.Equal(t, int64(10), tree.Nodes[0].PID)
	})
}
