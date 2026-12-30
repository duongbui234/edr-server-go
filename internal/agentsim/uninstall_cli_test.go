package agentsim

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// simCLI chạy các lệnh edr-agent-sim trên một tệp trạng thái, với cổng giả nhận tin gỡ, như script lab.
type simCLI struct {
	t       *testing.T
	g       *fakeGateway
	path    string
	agentID string
	output  bytes.Buffer // Mọi thứ các lệnh đã in và ghi log, để tìm mã và bí mật bị lộ.
}

// newSimCLI đăng ký Agent qua lệnh enroll và cho nó giữ bí mật mã gỡ 1. Bài dùng nó không chạy song song: nó đặt biến môi
// trường và logger chung.
func newSimCLI(t *testing.T) *simCLI {
	t.Helper()
	c := &simCLI{t: t, path: filepath.Join(t.TempDir(), "agent.db")}
	c.g = helloGateway(t, func(int, *uplinkv1.Hello) *uplinkv1.HelloResult {
		return &uplinkv1.HelloResult{AcceptsUninstallEvent: true}
	},
		func(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
			return ackUntil(stream, nil, func(*uplinkv1.UplinkBatch) {})
		})
	setSimEnv(t, c.g, c.path)
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&lineWriter{w: &c.output}, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	c.agentID = strings.TrimSpace(strings.TrimPrefix(c.run(cmdEnroll), "enrolled agent_id="))
	c.withState(func(st *State) { require.NoError(t, st.saveSecret(t.Context(), c.agentID, 1, 0, secretOf(0xA7))) })
	return c
}

// withState mở tệp trạng thái, chạy do rồi đóng.
func (c *simCLI) withState(do func(*State)) {
	c.t.Helper()
	st, err := OpenState(c.t.Context(), c.path)
	require.NoError(c.t, err)
	do(st)
	require.NoError(c.t, st.Close())
}

// try chạy một lệnh con, trả thứ nó in và lỗi của nó.
func (c *simCLI) try(cmd string) (string, error) {
	var out bytes.Buffer
	err := Main(c.t.Context(), []string{cmd}, &out)
	c.output.Write(out.Bytes())
	if err != nil {
		c.output.WriteString(err.Error())
	}
	return out.String(), err
}

// run như try nhưng lệnh phải chạy được.
func (c *simCLI) run(cmd string) string {
	c.t.Helper()
	out, err := c.try(cmd)
	require.NoError(c.t, err)
	return out
}

// state đọc kết quả lệnh install-state.
func (c *simCLI) state() InstallState {
	c.t.Helper()
	var s InstallState
	require.NoError(c.t, json.Unmarshal([]byte(c.run(cmdInstallState)), &s))
	return s
}

// code trả mã gỡ đúng, còn hạn một giờ.
func (c *simCLI) code() string {
	return codeFor(c.t, secretOf(0xA7), c.agentID, time.Now().Add(time.Hour).Truncate(time.Minute))
}

// requireNoLeak kiểm không dòng nào đã in hay ghi log chứa một trong các mã, hay bí mật ở dạng hex hoặc base64.
func (c *simCLI) requireNoLeak(codes ...string) {
	c.t.Helper()
	got := strings.ToUpper(c.output.String())
	for _, code := range codes {
		require.NotContains(c.t, got, code)
		require.NotContains(c.t, got, strings.ReplaceAll(code, "-", ""))
	}
	secret := secretOf(0xA7)
	require.NotContains(c.t, got, strings.ToUpper(hex.EncodeToString(secret)))
	require.NotContains(c.t, got, strings.ToUpper(base64.StdEncoding.EncodeToString(secret)))
}

// Lệnh uninstall nhận mã qua biến môi trường: mã sai thì in đúng câu và thoát với lỗi, mã đúng thì gỡ và in một dòng cho
// script. Chạy lại sau khi gỡ xong thì báo Máy không có Agent, không tạo lại tệp nào. Mã không lộ ở đâu.
func TestUninstallCommand(t *testing.T) {
	c := newSimCLI(t)
	wrong := codeFor(t, secretOf(1), c.agentID, time.Now().Add(time.Hour).Truncate(time.Minute))
	t.Setenv("EDR_AGENT_SIM_UNINSTALL_CODE", wrong)
	out, err := c.try(cmdUninstall)
	require.ErrorIs(t, err, errNoCodeAccepted)
	require.Equal(t, "Mã không đúng cho Máy này\n", out)
	state := c.state()
	require.Equal(t, InstallState{State: "active", AgentID: c.agentID, InstallID: state.InstallID, HasKey: true, HasCertificate: true,
		SecretVersions: []int64{1}, CodeFailures: 1}, state)

	code := c.code()
	t.Setenv("EDR_AGENT_SIM_UNINSTALL_CODE", code)
	require.Equal(t, "uninstalled agent_id="+c.agentID+" report=acked\n", c.run(cmdUninstall))
	requireGone(t, c.path)
	require.Equal(t, "not-installed\n", c.run(cmdUninstall))
	requireGone(t, c.path)
	c.requireNoLeak(wrong, code)
}

// Lệnh uninstall đọc mã từ stdin, mỗi dòng một mã, tới khi có mã đúng. Không có mã nào thì nói phải đưa mã ở đâu.
func TestUninstallCommandReadsCodesFromStdin(t *testing.T) {
	c := newSimCLI(t)
	attempt := func(stdin string) (string, error) {
		st, err := OpenState(t.Context(), c.path)
		require.NoError(t, err)
		defer func() { _ = st.Close() }()
		cfg, _, _ := agentOf(t, c.g)
		cfg.SupportsUninstallSecret, cfg.SupportsUninstallCode = true, true
		var out bytes.Buffer
		err = runUninstallCommand(t.Context(), cliEnv{sim: cfg, st: st, stdout: &out, stdin: strings.NewReader(stdin)})
		return out.String(), err
	}
	_, err := attempt("")
	require.ErrorIs(t, err, errNoCode)
	out, err := attempt("gõ nhầm\n" + c.code() + "\nkhông đọc tới dòng này\n")
	require.NoError(t, err)
	require.Equal(t, "Mã phải có 16 ký tự, xem lại mã vừa gõ\nuninstalled agent_id="+c.agentID+" report=acked\n", out)
	requireGone(t, c.path)
}

// Máy khởi động lại khi đang gỡ dở: lệnh session không mở phiên bình thường mà gỡ nốt, không hỏi mã. Các lệnh khác từ
// chối làm việc.
func TestSessionCommandFinishesUninstall(t *testing.T) {
	c := newSimCLI(t)
	c.withState(func(st *State) {
		require.NoError(t, st.markUninstalling(t.Context(), c.agentID, time.Now().Add(time.Hour).Truncate(time.Minute)))
	})
	require.Equal(t, "uninstalling", c.state().State)
	for _, cmd := range []string{cmdEnroll, cmdKT05, cmdReenroll} {
		_, err := c.try(cmd)
		require.ErrorIs(t, err, ErrUninstalling, cmd)
	}
	require.Equal(t, "uninstalled agent_id="+c.agentID+" report=acked\n", c.run(cmdSession))
	requireGone(t, c.path)
}

// Lệnh session đang chạy thì nhường cho lệnh uninstall và thoát không lỗi, để script lab không coi đó là hỏng.
func TestSessionCommandYieldsToUninstall(t *testing.T) {
	c := newSimCLI(t)
	stdout, printed := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := Main(t.Context(), []string{cmdSession}, printed)
		_ = printed.Close()
		done <- err
	}()
	lines := make(chan string, 1)
	output := bufio.NewReader(stdout)
	for _, want := range []string{"program version=1.0.0 slot=a", "session agent_id=" + c.agentID} {
		line, err := output.ReadString('\n')
		require.NoError(t, err)
		require.Contains(t, line, want)
	}
	go func() {
		rest, _ := io.ReadAll(output)
		lines <- string(rest)
	}()

	t.Setenv("EDR_AGENT_SIM_UNINSTALL_CODE", c.code())
	require.Equal(t, "uninstalled agent_id="+c.agentID+" report=acked\n", c.run(cmdUninstall))
	require.NoError(t, receive(t, done))
	require.Equal(t, "session stopped reason=uninstalling\n", receive(t, lines))
	requireGone(t, c.path)
}

// Bản cài đã bị huỷ đăng ký: lệnh thường báo đã huỷ, còn lệnh enroll kèm token thì cài lại ngay trên phần mềm đang có. Lệnh
// reenroll đăng ký lại cả bản cài đang hoạt động, cho ca server không còn hồ sơ của nó.
func TestEnrollCommandReinstallsEndedAgent(t *testing.T) {
	c := newSimCLI(t)
	c.withState(func(st *State) { require.NoError(t, st.endInstallation(t.Context(), c.agentID, unenrolled)) })
	state := c.state()
	require.Equal(t, InstallState{State: "unenrolled", AgentID: c.agentID, InstallID: state.InstallID, SecretVersions: []int64{1}}, state)
	t.Setenv("EDR_AGENT_SIM_ENROLL_TOKEN", "")
	for _, cmd := range []string{cmdEnroll, cmdSession, cmdHello} {
		_, err := c.try(cmd)
		require.ErrorIs(t, err, ErrUnenrolled, cmd)
	}

	t.Setenv("EDR_AGENT_SIM_ENROLL_TOKEN", "edrenr_token-test-agentsim")
	_, err := c.try(cmdKT05)
	require.ErrorIs(t, err, ErrUnenrolled, "chỉ lệnh đăng ký mới được dùng token")
	second := strings.TrimSpace(strings.TrimPrefix(c.run(cmdEnroll), "enrolled agent_id="))
	require.NotEqual(t, c.agentID, second)
	state = c.state()
	require.Equal(t, InstallState{State: "active", AgentID: second, InstallID: state.InstallID, HasKey: true, HasCertificate: true,
		SecretVersions: []int64{}, OldSecrets: 1}, state)
	require.Equal(t, "reused agent_id="+second+"\n", c.run(cmdEnroll))
	require.NotContains(t, c.run(cmdReenroll), second)
}

// Đóng vai Agent chưa biết kiểm mã thì không gỡ được bằng mã, kể cả mã đúng.
func TestUninstallCommandNeedsCodeSupport(t *testing.T) {
	c := newSimCLI(t)
	t.Setenv("EDR_AGENT_SIM_SUPPORTS_UNINSTALL_CODE", "false")
	t.Setenv("EDR_AGENT_SIM_UNINSTALL_CODE", c.code())
	_, err := c.try(cmdUninstall)
	require.ErrorContains(t, err, "EDR_AGENT_SIM_SUPPORTS_UNINSTALL_CODE")
	require.Equal(t, "active", c.state().State)
}

// Đồng hồ Máy bị lùi bằng EDR_AGENT_SIM_CLOCK_OFFSET thì mã đã hết hạn dùng lại được.
func TestUninstallCommandWithClockSetBack(t *testing.T) {
	c := newSimCLI(t)
	t.Setenv("EDR_AGENT_SIM_UNINSTALL_CODE", codeFor(t, secretOf(0xA7), c.agentID, time.Now().Add(-4*24*time.Hour).Truncate(time.Minute)))
	out, err := c.try(cmdUninstall)
	require.ErrorIs(t, err, errNoCodeAccepted)
	require.Contains(t, out, "Mã đã hết hạn lúc")
	t.Setenv("EDR_AGENT_SIM_CLOCK_OFFSET", "-120h")
	require.Equal(t, "uninstalled agent_id="+c.agentID+" report=acked\n", c.run(cmdUninstall))
}
