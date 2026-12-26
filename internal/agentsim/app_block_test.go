package agentsim

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// launches đọc các sự kiện tiến trình đang chờ gửi, kèm giờ phát sinh.
func launches(t *testing.T, st *State) (events []*uplinkv1.ProcessActivityV1, at []time.Time) {
	t.Helper()
	batch, err := st.pending(t.Context(), uplinkv1.Stream_STREAM_TELEMETRY, 1000, 1<<20)
	require.NoError(t, err)
	for _, raw := range batch.items {
		var item uplinkv1.TelemetryItemV1
		require.NoError(t, proto.Unmarshal(raw, &item))
		events, at = append(events, item.GetProcess()), append(at, time.UnixMilli(item.GetEventTimeUnixMs()))
	}
	return events, at
}

// Chặn theo mã băm vẫn có tác dụng khi đổi tên tệp; chặn theo đường dẫn chỉ áp với đúng tên thật đó, kể cả khi mở qua
// liên kết (ticket 28). Đổi phần mở rộng không lách được. Tệp Windows cần để khởi động, tệp của EDR Agent và tệp bị khoá thì luôn
// được chạy (Đ4), còn mục khác trong cùng danh sách vẫn có tác dụng.
func TestAppBlock(t *testing.T) {
	const tool = "psexec"
	list := &uplinkv1.AppBlocksV1{
		Files:  []string{`C:\Tools\nmap.exe`, `C:\Windows\System32\lsass.exe`},
		Sha256: hashesOf(tool),
	}
	for _, tt := range []struct {
		name        string
		put         DiskFile
		run         string // Đường dẫn người dùng chạy; rỗng là put.Path.
		kind, value string // Mục đã chặn; rỗng là được chạy.
	}{
		{name: "đúng mã băm", put: DiskFile{Path: `C:\Tools\psexec.exe`, Content: []byte(tool)}, kind: "sha256", value: hashOf([]byte(tool))},
		{name: "đổi tên vẫn bị chặn", put: DiskFile{Path: `D:\x\congcu.EXE`, Content: []byte(tool)}, kind: "sha256", value: hashOf([]byte(tool))},
		{name: "đúng đường dẫn, nội dung khác", put: DiskFile{Path: `C:\tools\NMAP.exe`, Content: []byte("bản mới")}, kind: "file", value: `C:\Tools\nmap.exe`},
		{name: "đúng đường dẫn, tệp bị khoá", put: DiskFile{Path: `C:\Tools\nmap.exe`, Locked: true}, kind: "file", value: `C:\Tools\nmap.exe`},
		{name: "qua liên kết", put: DiskFile{Path: `C:\Tools\nmap.exe`}, run: `C:\Tat\nmap.exe`, kind: "file", value: `C:\Tools\nmap.exe`},
		{name: "cùng tên ở thư mục khác", put: DiskFile{Path: `C:\Khac\nmap.exe`, Content: []byte("x")}},
		{name: "bị khoá nên không tính được mã", put: DiskFile{Path: `C:\Tools\psexec.exe`, Content: []byte(tool), Locked: true}},
		{name: "đổi tên và phần mở rộng", put: DiskFile{Path: `C:\Tools\cong-cu.com`, Content: []byte(tool)}, kind: "sha256", value: hashOf([]byte(tool))},
		{name: "lsass bằng đường dẫn", put: DiskFile{Path: `C:\Windows\System32\lsass.exe`, Content: []byte("x")}},
		{name: "lsass bằng mã băm", put: DiskFile{Path: `C:\WINDOWS\system32\LSASS.exe`, Content: []byte(tool)}},
		{name: "lsass giả ở ổ khác", put: DiskFile{Path: `D:\Windows\System32\lsass.exe`, Content: []byte(tool)}, kind: "sha256", value: hashOf([]byte(tool))},
		{name: "tệp của EDR Agent", put: DiskFile{Path: `C:\Program Files\EDR Agent\edr-agent.exe`, Content: []byte(tool)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newFileLab(t, tempState(t), FileSupport{})
			_, err := l.st.PutFile(t.Context(), tt.put)
			require.NoError(t, err)
			require.NoError(t, l.st.LinkFolder(t.Context(), `C:\Tat`, `C:\Tools`))
			setSection(t, l.st, blockSection, encoded(t, list))
			path := tt.put.Path
			if tt.run != "" {
				path = tt.run
			}
			got, err := l.guard.access(t.Context(), path, true)
			require.NoError(t, err)
			require.Equal(t, tt.kind, got.BlockKind)
			require.Equal(t, tt.value, got.BlockValue)
			events, _ := launches(t, l.st)
			require.Len(t, events, 1)
			require.EqualValues(t, got.PID, events[0].GetPid())
			require.Equal(t, got.RealPath, events[0].GetImage().GetPath())
			if tt.kind == "" {
				require.Equal(t, AccessAllowed, got.Result)
				require.Equal(t, uplinkv1.ProcessActivityV1_OPERATION_LAUNCH, events[0].GetOperation(), "chạy được thì telemetry vẫn gửi")
				require.Nil(t, events[0].GetAppBlock())
				return
			}
			require.Equal(t, AccessBlocked, got.Result)
			require.Equal(t, uplinkv1.ProcessActivityV1_OPERATION_LAUNCH_BLOCKED, events[0].GetOperation())
			require.True(t, proto.Equal(&uplinkv1.AppBlockMatchV1{Kind: tt.kind, Value: tt.value, Attempts: 1}, events[0].GetAppBlock()))
			require.Empty(t, alerts(t, l.st), "bị chặn tự nó không phải cảnh báo (Đ5)")
		})
	}
}

// Lần chặn đầu gửi ngay với số lần 1. Trong một phút sau chỉ đếm; hết phút thì gửi một sự kiện mang giờ, PID của lần cuối
// và số lần vừa đếm. Không có lần nào thì thôi. Hai chương trình đếm riêng (Đ5, mục 7 bước 13).
func TestBlockedLaunchesAreGroupedByMinute(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	clock := newManualClock()
	l.guard.clock = clock
	woken := 0
	l.guard.changed = func() { woken++ }
	files := []string{`C:\a.exe`, `C:\b.exe`}
	for _, path := range files {
		putFile(t, l.st, path, path)
	}
	setSection(t, l.st, blockSection, encoded(t, &uplinkv1.AppBlocksV1{Files: files}))
	run := func(path string) FileAccess {
		t.Helper()
		got, err := l.guard.access(t.Context(), path, true)
		require.NoError(t, err)
		require.Equal(t, AccessBlocked, got.Result)
		return got
	}
	summary := func() (out []string) {
		events, at := launches(t, l.st)
		for i, e := range events {
			out = append(out, fmt.Sprintf("%s ×%d pid %d +%s", e.GetAppBlock().GetValue(), e.GetAppBlock().GetAttempts(), e.GetPid(), at[i].Sub(newManualClock().Now())))
		}
		return out
	}

	first := run(`C:\a.exe`)
	require.Equal(t, 1, woken, "phải hẹn giờ gửi phần gộp")
	want := []string{fmt.Sprintf(`C:\a.exe ×1 pid %d +0s`, first.PID)}
	require.Equal(t, want, summary(), "lần đầu gửi ngay")
	var last FileAccess
	for range 4 {
		clock.advance(10 * time.Second)
		last = run(`C:\A.EXE`) // Khác hoa thường vẫn là cùng một tệp.
	}
	other := run(`C:\b.exe`)
	want = append(want, fmt.Sprintf(`C:\b.exe ×1 pid %d +40s`, other.PID))
	require.Equal(t, want, summary())
	require.Equal(t, 20*time.Second, l.guard.flushBlocked(t.Context()), "còn tới hết phút của a.exe")
	require.Equal(t, want, summary())

	clock.advance(20 * time.Second)
	require.Equal(t, 40*time.Second, l.guard.flushBlocked(t.Context()), "còn tới hết phút của b.exe")
	want = append(want, fmt.Sprintf(`C:\a.exe ×4 pid %d +40s`, last.PID))
	require.Equal(t, want, summary())
	clock.advance(40 * time.Second)
	require.Equal(t, commandTick, l.guard.flushBlocked(t.Context()))
	require.Equal(t, want, summary(), "b.exe không bị thử lại nên không có sự kiện thứ hai")

	// Phút mới: lại là lần đầu. Bên hẹn giờ chưa kịp chạy mà đã có lần thử kế tiếp thì phần gộp cũ vẫn được gửi trước.
	fresh := run(`C:\a.exe`)
	counted := run(`C:\a.exe`)
	clock.advance(time.Minute)
	next := run(`C:\a.exe`)
	want = append(want, fmt.Sprintf(`C:\a.exe ×1 pid %d +1m40s`, fresh.PID), fmt.Sprintf(`C:\a.exe ×1 pid %d +1m40s`, counted.PID),
		fmt.Sprintf(`C:\a.exe ×1 pid %d +2m40s`, next.PID))
	require.Equal(t, want, summary())
}

// Bên chạy lệnh tự gửi phần gộp khi hết phút, không cần lần thử nào nữa: năm lần chạy ra hai sự kiện, số lần 1 và 4 (Đ5).
func TestRunnerSendsGroupedLaunches(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &commandLab{t: t, path: tempState(t), woke: make(chan struct{}, 1), policy: &PolicySupport{}, files: &FileSupport{}}
		l.start()
		defer func() { l.stop() }()
		putFile(t, l.st, `C:\a.exe`, "x")
		setSection(t, l.st, blockSection, encoded(t, &uplinkv1.AppBlocksV1{Files: []string{`C:\a.exe`}}))
		l.after(20 * time.Second) // Lệch với nhịp mỗi phút của runner.
		for range 5 {
			_, err := l.runner.files.access(t.Context(), `C:\a.exe`, true)
			require.NoError(t, err)
		}
		attempts := func() (out []uint32) {
			events, _ := launches(t, l.st)
			for _, e := range events {
				out = append(out, e.GetAppBlock().GetAttempts())
			}
			return out
		}
		l.after(blockWindow - time.Second)
		require.Equal(t, []uint32{1}, attempts())
		l.after(time.Second)
		require.Equal(t, []uint32{1, 4}, attempts())
		l.after(time.Hour)
		require.Len(t, attempts(), 2)
	})
}

// Yêu cầu từ tiến trình khác (lệnh run-program, open-file) do Agent đang giữ phiên làm và trả lời.
func TestFileRequestsAreServed(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	putFile(t, l.st, `C:\a.exe`, "x")
	setSection(t, l.st, blockSection, encoded(t, &uplinkv1.AppBlocksV1{Files: []string{`C:\a.exe`}}))
	client, err := OpenState(t.Context(), l.path) // Kết nối riêng, như một tiến trình khác.
	require.NoError(t, err)
	defer func() { _ = client.Close() }()

	done := make(chan struct{})
	ctx, stop := context.WithCancel(t.Context())
	go func() { defer close(done); l.guard.serveRequests(ctx) }()
	got, err := client.RunProgram(t.Context(), `C:\a.exe`)
	require.NoError(t, err)
	require.Equal(t, AccessBlocked, got.Result)
	require.Equal(t, `C:\a.exe`, got.BlockValue)
	got, err = client.OpenFile(t.Context(), `C:\a.exe`)
	require.NoError(t, err)
	require.Equal(t, AccessAllowed, got.Result)
	got, err = client.OpenFile(t.Context(), `C:\khong-co`)
	require.NoError(t, err)
	require.Equal(t, AccessNotFound, got.Result)
	stop()
	<-done

	short, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = client.RunProgram(short, `C:\a.exe`)
	require.ErrorIs(t, err, short.Err(), "không ai trả lời thì không chờ mãi")
	var left int
	require.NoError(t, client.db.QueryRowContext(t.Context(), `SELECT count(*) FROM file_request`).Scan(&left))
	require.Zero(t, left, "không để lại yêu cầu cho lần chạy sau")
}
