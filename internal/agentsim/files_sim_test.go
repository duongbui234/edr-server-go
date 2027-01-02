package agentsim

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Đĩa giả chưa dùng tới thì lần quét giữ đúng số liệu và cảnh báo cố định mà lab đang so. Đã có tệp thì số liệu là của
// đĩa: khôi phục rồi quét lại phải thấy không còn phát hiện nào.
func TestSimulatedScanUsesDisk(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	scan := SimulatedScan(CommandsOn, 0, realClock{}, l.st).Scan
	request := ScanRequest{Progress: func() {}, Disk: func(ctx context.Context) (DiskScan, error) { return l.guard.scan(ctx, func() {}) }}
	for _, disk := range []func(context.Context) (DiskScan, error){nil, request.Disk} {
		request.Disk = disk
		got, err := scan(t.Context(), request)
		require.NoError(t, err)
		require.EqualValues(t, 48213, got.NumFiles)
		require.EqualValues(t, 1, got.NumDetections)
	}
	fixed := alerts(t, l.st)
	require.Len(t, fixed, 2)
	require.Equal(t, "LabScanDetection", fixed[1].GetDetectionType())
	require.Empty(t, fixed[1].GetQuarantineItemId())

	putFile(t, l.st, invoicePath, invoiceBody)
	putFile(t, l.st, `C:\sach.dll`, "x")
	got, err := scan(t.Context(), request)
	require.NoError(t, err)
	require.EqualValues(t, 48215, got.NumFiles)
	require.EqualValues(t, 1, got.NumDetections)
	require.Len(t, alerts(t, l.st), 3)
	require.Equal(t, "LabTrojan", alerts(t, l.st)[2].GetDetectionType())

	got, err = scan(t.Context(), request)
	require.NoError(t, err)
	require.EqualValues(t, 48214, got.NumFiles)
	require.Zero(t, got.NumDetections, "đĩa đã dùng thì không còn phát hiện cố định")
	require.Len(t, alerts(t, l.st), 3)
}

// Loại trừ có tác dụng như nhau khi quét theo lệnh và quét theo lịch (Đ3), và áp độc lập với lịch.
func TestExclusionsApplyToCommandAndSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := &scheduleLab{commandLab: &commandLab{t: t, path: tempState(t), woke: make(chan struct{}, 1), files: &FileSupport{}}}
		l.policy = &PolicySupport{Zone: func() *time.Location { return time.UTC }}
		l.scan = func(ctx context.Context, req ScanRequest) (ScanOutcome, error) {
			disk, err := req.Disk(ctx)
			return ScanOutcome{ScanID: "S", NumFiles: disk.Files, NumDetections: disk.Detections}, err
		}
		l.start()
		defer func() { l.stop() }()
		l.online(0)
		putFile(t, l.st, `D:\SaoLuu\a.dll`, invoiceBody)
		setSection(t, l.st, exclusionSection, encoded(t, &uplinkv1.ScanExclusionsV1{Folders: []string{`D:\SaoLuu`}}))
		l.push(scheduleContent(t, "00:30", everyDay))
		for _, tt := range []struct {
			source scanv1.ScanSource
			run    func()
		}{
			{scanv1.ScanSource_SCAN_SOURCE_COMMAND, func() { l.send(time.Hour) }},
			{scanv1.ScanSource_SCAN_SOURCE_SCHEDULE, func() { l.after(time.Hour) }},
		} {
			putFile(t, l.st, invoicePath, invoiceBody)
			tt.run()
			reports := l.scanReports()
			last := reports[len(reports)-1]
			require.Equal(t, tt.source, last.GetSource())
			require.EqualValues(t, 1, last.GetNumFiles(), "không đọc tệp loại trừ")
			require.EqualValues(t, 1, last.GetNumDetections())
			require.Contains(t, diskPaths(t, l.st), `D:\SaoLuu\a.dll`)
			require.NotContains(t, diskPaths(t, l.st), invoicePath)
		}
	})
}

// Mỗi vai của EDR_AGENT_SIM_FILES làm đúng việc nó hứa; gõ sai thì báo ngay.
func TestSimulatedFilesRoles(t *testing.T) {
	require.Nil(t, SimulatedFiles(FilesOff, "", nil), "Agent Đợt 2")
	require.Nil(t, SimulatedFiles(FilesOn, "", nil).DiskFull)
	require.True(t, SimulatedFiles(FilesFailRestore, "", nil).DiskFull())
	killed := 0
	support := SimulatedFiles(FilesOn, IsolateCopied, func() { killed++ })
	for _, step := range fileSteps {
		support.Step(step)
	}
	require.Equal(t, 1, killed)

	var mode FileMode
	require.ErrorContains(t, mode.UnmarshalText([]byte("tat")), "fail-restore")
	var step FileStep
	require.NoError(t, step.UnmarshalText([]byte("restore-renamed")))
	require.Equal(t, RestoreRenamed, step)
	require.ErrorContains(t, step.UnmarshalText([]byte("restore")), "isolate-recorded")
}

// runSim chạy một lệnh của edr-agent-sim và trả stdout.
func runSim(t *testing.T, command string, env map[string]string) string {
	t.Helper()
	for name, value := range env {
		t.Setenv(name, value)
	}
	var out bytes.Buffer
	require.NoError(t, Main(t.Context(), []string{command}, &out))
	return out.String()
}

// decodeLine đọc một dòng JSON do lệnh in ra.
func decodeLine[T any](t *testing.T, line string) T {
	t.Helper()
	var out T
	require.NoError(t, json.Unmarshal([]byte(line), &out), line)
	return out
}

// Lab điều khiển Máy bằng dòng lệnh, kể cả khi lệnh session đang chạy trên cùng tệp trạng thái: đặt tệp, chạy chương
// trình, xem đĩa và khu cách ly. Lần chạy do chính lệnh session làm nên năm lần trong một phút là một sự kiện gửi ngay, và
// bốn lần còn lại chờ hết phút.
func TestFileCommandsAgainstRunningSession(t *testing.T) {
	batches := make(chan holdBatch, 64)
	hellos := make(chan *uplinkv1.Hello, 1)
	g := newSessionGateway(t, nil)
	block := encoded(t, &uplinkv1.AppBlocksV1{Files: []string{`C:\Tools\psexec.exe`}})
	g.mu.Lock()
	g.connect = func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
		first, err := stream.Recv()
		if err != nil {
			return err
		}
		hellos <- first.GetHello()
		for _, frame := range []*uplinkv1.GatewayFrame{
			{Body: &uplinkv1.GatewayFrame_HelloResult{HelloResult: &uplinkv1.HelloResult{ServerTimeUnixMs: time.Now().UnixMilli(), AcceptsQuarantineInventory: true}}},
			{Body: &uplinkv1.GatewayFrame_PolicyUpdate{PolicyUpdate: &uplinkv1.PolicyUpdate{UpdateSeq: 1, Sections: []*uplinkv1.PolicySectionContent{sectionOf(blockSection, block)}}}},
		} {
			if err := stream.Send(frame); err != nil {
				return err
			}
		}
		return ackUntil(stream, nil, recordTo(batches, n))
	}
	g.mu.Unlock()
	setSimEnv(t, g, tempState(t))
	t.Setenv("EDR_AGENT_SIM_SUPPORTS_UNINSTALL_SECRET", "false")

	put := decodeLine[DiskEntry](t, runSim(t, "disk-put", map[string]string{
		"EDR_AGENT_SIM_FILE_PATH": invoicePath, "EDR_AGENT_SIM_FILE_CONTENT": "hoá đơn", "EDR_AGENT_SIM_FILE_DETECTION": "LabTrojan",
		"EDR_AGENT_SIM_FILE_OWNER": `KT05\ketoan01`, "EDR_AGENT_SIM_FILE_ACL": "D:P(A;;FA;;;SY)",
	}))
	require.Equal(t, DiskEntry{Path: invoicePath, Kind: diskFile, Size: int64(len(invoiceBody)), SHA256: hashOf([]byte(invoiceBody)),
		Detection: "LabTrojan", Owner: `KT05\ketoan01`, ACL: "D:P(A;;FA;;;SY)"}, put)
	runSim(t, "disk-put", map[string]string{"EDR_AGENT_SIM_FILE_PATH": `C:\Tools\psexec.exe`, "EDR_AGENT_SIM_FILE_DETECTION": ""})

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	output, stdout := io.Pipe()
	lines, done := make(chan string, 16), make(chan error, 1)
	go func() {
		for scanner := bufio.NewScanner(output); scanner.Scan(); {
			lines <- scanner.Text()
		}
	}()
	go func() { done <- Main(ctx, []string{"session"}, stdout) }()
	hello := receive(t, hellos)
	require.Len(t, hello.GetPolicySections(), 6)
	require.Contains(t, hello.GetSupportedCommands(), uplinkv1.CommandKind_COMMAND_KIND_RESTORE)
	require.Equal(t, "program version=1.0.0 slot=a trial=false", receive(t, lines))
	seen := receive(t, lines) + "\n" + receive(t, lines)
	require.Contains(t, seen, "policy-list section=app_blocks ", "script của lab đếm các dòng policy của lịch quét")

	ran := runSim(t, "run-program", map[string]string{"EDR_AGENT_SIM_FILE_PATH": `C:\tools\PSEXEC.exe`, "EDR_AGENT_SIM_RUN_TIMES": "5"})
	results := bytes.Split(bytes.TrimSpace([]byte(ran)), []byte("\n"))
	require.Len(t, results, 5)
	for _, line := range results {
		got := decodeLine[FileAccess](t, string(line))
		require.Equal(t, AccessBlocked, got.Result)
		require.Equal(t, `C:\Tools\psexec.exe`, got.BlockValue)
	}
	opened := decodeLine[FileAccess](t, runSim(t, "open-file", map[string]string{"EDR_AGENT_SIM_FILE_PATH": invoicePath}))
	require.Equal(t, AccessQuarantined, opened.Result)
	held := decodeLine[[]QuarantinedFile](t, runSim(t, "quarantine-list", nil))
	require.Len(t, held, 1)
	require.Equal(t, opened.ItemID, held[0].ItemID)
	lists := decodeLine[map[string]PolicyList](t, runSim(t, "policy-lists", nil))
	require.Equal(t, map[string]PolicyList{
		"scan_exclusions": {}, "file_exceptions": {}, "app_blocks": {Digest: hashOf(block), Files: []string{`C:\Tools\psexec.exe`}},
	}, lists)

	want := map[uplinkv1.Stream]int64{uplinkv1.Stream_STREAM_TELEMETRY: 1, uplinkv1.Stream_STREAM_SCAN: 2, uplinkv1.Stream_STREAM_ALERT: 1}
	got := map[uplinkv1.Stream]int64{}
	for got[uplinkv1.Stream_STREAM_TELEMETRY] < 1 || got[uplinkv1.Stream_STREAM_SCAN] < 2 || got[uplinkv1.Stream_STREAM_ALERT] < 1 {
		b := receive(t, batches)
		if b.stream != uplinkv1.Stream_STREAM_STATUS {
			got[b.stream] += int64(b.count)
		}
	}
	require.Equal(t, want, got, "một lần chạy bị chặn, bản kê trống và một sự kiện cách ly, một cảnh báo")
	stop()
	require.NoError(t, receive(t, done))
	require.NoError(t, stdout.Close())

	runSim(t, "disk-link", map[string]string{"EDR_AGENT_SIM_FILE_PATH": `C:\KeToan`, "EDR_AGENT_SIM_LINK_TARGET": `C:\Windows`})
	runSim(t, "disk-remove", map[string]string{"EDR_AGENT_SIM_FILE_PATH": `C:\Tools`})
	require.Equal(t, []DiskEntry{{Path: `C:\KeToan`, Kind: diskLink, Target: `C:\Windows`}}, decodeLine[[]DiskEntry](t, runSim(t, "disk-list", nil)))
}

// Cấu hình sai của các lệnh về tệp báo ngay, nêu đúng biến.
func TestFileCommandsRejectWrongConfig(t *testing.T) {
	for _, tt := range []struct {
		command string
		env     map[string]string
		want    string
	}{
		{"disk-put", nil, "EDR_AGENT_SIM_FILE_PATH"},
		{"disk-put", map[string]string{"EDR_AGENT_SIM_FILE_PATH": "a.dll"}, "a.dll"},
		{"disk-link", map[string]string{"EDR_AGENT_SIM_FILE_PATH": `C:\a`}, "EDR_AGENT_SIM_LINK_TARGET"},
		{"disk-remove", map[string]string{"EDR_AGENT_SIM_FILE_PATH": `C:\a`}, "không có tệp"},
		{"run-program", map[string]string{"EDR_AGENT_SIM_FILE_PATH": `C:\a.exe`, "EDR_AGENT_SIM_RUN_TIMES": "0"}, "EDR_AGENT_SIM_RUN_TIMES"},
		{"session", map[string]string{"EDR_AGENT_SIM_FILES": "bat"}, "bat"},
		{"session", map[string]string{"EDR_AGENT_SIM_FILES": "fail-restore", "EDR_AGENT_SIM_POLICY": "off"}, "EDR_AGENT_SIM_FILES"},
		{"session", map[string]string{"EDR_AGENT_SIM_FILES": "off", "EDR_AGENT_SIM_FILES_CRASH_AT": "isolate-moved"}, "EDR_AGENT_SIM_FILES_CRASH_AT"},
		{"session", map[string]string{"EDR_AGENT_SIM_COMMANDS": "off", "EDR_AGENT_SIM_POLICY_FAIL": "app_blocks:engine"}, "EDR_AGENT_SIM_POLICY_FAIL"},
	} {
		t.Run(tt.command+" "+tt.want, func(t *testing.T) {
			g := newSessionGateway(t, nil)
			setSimEnv(t, g, tempState(t))
			for name, value := range tt.env {
				t.Setenv(name, value)
			}
			require.ErrorContains(t, Main(t.Context(), []string{tt.command}, io.Discard), tt.want)
		})
	}
}
