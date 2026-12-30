package agentsim

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// serveFiles cho cổng giả phục vụ cả phiên lẫn /pkg/ trên một địa chỉ, như Agent Gateway thật. Gọi trước setSimEnv.
func (g *fakeGateway) serveFiles(t *testing.T, files http.HandlerFunc) {
	t.Helper()
	sessions := grpc.NewServer()
	enroll.RegisterAgentEnrollmentServer(sessions, g)
	uplinkv1.RegisterAgentSessionServer(sessions, g)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc") {
			sessions.ServeHTTP(w, r)
			return
		}
		files(w, r)
	}))
	server.EnableHTTP2, server.TLS = true, g.tls
	server.StartTLS()
	t.Cleanup(func() {
		sessions.Stop() // Trước Close, vốn chờ mọi phiên đang mở.
		server.Close()
	})
	g.addr = server.Listener.Addr().String()
}

// upgradeServer đóng vai server có đặt đích 1.1.0 cho Máy: gửi đích khi chuỗi băm trong Hello lệch, cho phép mọi lời xin, và
// nhận mọi lô.
type upgradeServer struct {
	content []byte // AgentVersionV1 của đích.
	// status trả lời lô Status của bản 1.1.0 thay cho Ack; nil thì nhận như mọi lô.
	status *uplinkv1.GatewayFrame

	mu     sync.Mutex
	hellos []*uplinkv1.Hello
	acked  int64    // Mốc của luồng telemetry; 0 là chưa nhận gì.
	epochs [][]byte // queue_epoch của từng phiên.
	stale  []int64  // Số thứ tự của các bản ghi gửi lại dù đã Ack.
	seen   []string // Phiên bản đã gửi từng lô Status.
}

// serve là kịch bản của một phiên.
func (s *upgradeServer) serve(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	hello := first.GetHello()
	s.mu.Lock()
	s.hellos, s.epochs = append(s.hellos, hello), append(s.epochs, hello.GetQueueEpoch())
	result := &uplinkv1.HelloResult{AcceptsUpgradeReport: true}
	if s.acked > 0 {
		result.Received = []*uplinkv1.Cursor{{Stream: uplinkv1.Stream_STREAM_TELEMETRY, AckedSeq: s.acked}}
	}
	s.mu.Unlock()
	if err := stream.Send(&uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_HelloResult{HelloResult: result}}); err != nil {
		return err
	}
	for _, section := range hello.GetPolicySections() {
		if section.GetSection() != uplinkv1.PolicySection_POLICY_SECTION_AGENT_VERSION || bytes.Equal(section.GetAppliedDigest(), digestOf(s.content)) {
			continue
		}
		if err := stream.Send(&uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_PolicyUpdate{PolicyUpdate: &uplinkv1.PolicyUpdate{
			UpdateSeq: 1, Sections: []*uplinkv1.PolicySectionContent{sectionOf(section.GetSection(), s.content)},
		}}}); err != nil {
			return err
		}
	}
	for {
		frame, err := stream.Recv()
		if errors.Is(err, io.EOF) || stream.Context().Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		var reply *uplinkv1.GatewayFrame
		if batch := frame.GetBatch(); batch != nil {
			reply = s.receive(hello.GetAgentVersion(), batch)
		}
		if report := frame.GetUpgradeReport(); report != nil {
			state := report.GetStatus().GetState()
			reply = &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_UpgradeAck{UpgradeAck: &uplinkv1.UpgradeAck{
				Seq: report.GetSeq(), Proceed: state == stateDownloading || state == stateRestarting,
			}}}
		}
		if reply != nil {
			if err := stream.Send(reply); err != nil || reply.GetSessionClosed() != nil {
				return err
			}
		}
	}
}

// receive ghi mốc của một lô mà bản version gửi, và trả Ack hoặc status.
func (s *upgradeServer) receive(version string, batch *uplinkv1.UplinkBatch) *uplinkv1.GatewayFrame {
	s.mu.Lock()
	defer s.mu.Unlock()
	if batch.GetStream() == uplinkv1.Stream_STREAM_STATUS {
		s.seen = append(s.seen, version)
		if s.status != nil && version == "1.1.0" {
			return s.status
		}
	}
	if batch.GetStream() == uplinkv1.Stream_STREAM_TELEMETRY {
		for seq := batch.GetFirstSeq(); seq < batch.GetFirstSeq()+int64(batch.GetCount()); seq++ {
			if seq <= s.acked {
				s.stale = append(s.stale, seq)
			}
			s.acked = max(s.acked, seq)
		}
	}
	return ackOf(batch)
}

// newUpgradeSim dựng một Máy chạy 1.0.0 đã đăng ký, cổng giả có gói 1.1.0 cư xử theo behavior, và server đặt đích đó.
//
// Bài dùng nó không chạy song song: nó đặt biến môi trường và logger chung.
func newUpgradeSim(t *testing.T, behavior programBehavior) (*simCLI, *upgradeServer) {
	t.Helper()
	packages := newPackageGateway(t)
	header, _ := packages.publisher.Publish(t, packages.store, agentPackage(),
		append(packageFiles(64<<10), behaviorContent(fmt.Sprintf(`{"behavior":%q}`, behavior)))...)
	id := header.ContentID()
	content, err := proto.Marshal(&uplinkv1.AgentVersionV1{Version: "1.1.0", ManifestSha256: id[:], DecidedAtUnixMs: 1})
	require.NoError(t, err)
	server := &upgradeServer{content: content}
	c := &simCLI{t: t, path: filepath.Join(t.TempDir(), "agent.db"), g: newSessionGateway(t, nil)}
	c.g.connect = server.serve
	c.g.serveFiles(t, packages.serve)
	setSimEnv(t, c.g, c.path)
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	t.Cleanup(func() { slog.SetDefault(previous) })
	t.Setenv("EDR_AGENT_SIM_SUPPORTS_UNINSTALL_SECRET", "false") // Cổng giả này không gửi bí mật.
	t.Setenv("EDR_AGENT_SIM_PACKAGE_KEYS_DIR", packages.publisher.KeysDir())
	t.Setenv("EDR_AGENT_SIM_TRIAL_PERIOD", "50ms") // Giờ thật: 10 phút thì không chờ được.
	c.agentID = strings.TrimSpace(strings.TrimPrefix(c.run(cmdEnroll), "enrolled agent_id="))
	return c, server
}

// sessionRun là một lệnh session đang chạy trong bài thử.
type sessionRun struct {
	t     *testing.T
	stop  context.CancelFunc // Bảo lệnh dừng, như tín hiệu dừng.
	done  chan error         // Kết quả của Main.
	lines chan string        // Từng dòng lệnh in ra. Đủ chỗ cho cả bài, để lệnh không bao giờ phải chờ bài thử đọc.
	seen  []string           // Các dòng await đã đọc.
}

// startSession chạy lệnh session. Bài thử gọi finish.
func (c *simCLI) startSession() *sessionRun {
	c.t.Helper()
	ctx, stop := context.WithCancel(c.t.Context())
	r := &sessionRun{t: c.t, stop: stop, done: make(chan error, 1), lines: make(chan string, 256)}
	output, printed := io.Pipe()
	go func() {
		for scanner := bufio.NewScanner(output); scanner.Scan(); {
			r.lines <- scanner.Text()
		}
	}()
	go func() {
		err := Main(ctx, []string{cmdSession}, printed)
		_ = printed.Close() // Chỉ để goroutine đọc thoát.
		r.done <- err
	}()
	return r
}

// await đọc tới dòng bắt đầu bằng prefix.
func (r *sessionRun) await(prefix string) {
	r.t.Helper()
	for {
		line := receive(r.t, r.lines)
		r.seen = append(r.seen, line)
		if strings.HasPrefix(line, prefix) {
			return
		}
	}
}

// finish bảo lệnh dừng và kiểm nó dừng êm.
func (r *sessionRun) finish() {
	r.t.Helper()
	r.stop()
	require.NoError(r.t, receive(r.t, r.done))
}

// starting trả các dòng đã đọc bắt đầu bằng một trong các prefix.
func (r *sessionRun) starting(prefixes ...string) []string {
	return slices.DeleteFunc(slices.Clone(r.seen), func(line string) bool {
		return !slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(line, prefix) })
	})
}

// upgradeState đọc kết quả lệnh upgrade-state.
func (c *simCLI) upgradeState() UpgradeState {
	c.t.Helper()
	var s UpgradeState
	require.NoError(c.t, json.Unmarshal([]byte(c.run(cmdUpgradeState)), &s))
	return s
}

// Lệnh session lên 1.1.0 qua cổng thật: hỏi, tải, cài rồi tự chạy lại, với cùng danh tính, hàng đợi và mốc đã Ack. Từ đó mọi
// lệnh khác khai 1.1.0, và chạy lại session thì không nâng nữa.
func TestSessionCommandUpgradesTheAgent(t *testing.T) {
	c, server := newUpgradeSim(t, behaviorOK)
	require.Equal(t, UpgradeState{Version: "1.0.0", Failed: []UpgradeRecord{}, Downloads: map[string]int64{}}, c.upgradeState())
	c.withState(func(st *State) { enqueueRecords(t, st, 3) })

	session := c.startSession()
	session.await("program version=1.1.0 ")
	session.await("session agent_id=" + c.agentID)
	// Ngăn được chốt trước, việc và gói đã tải được dọn ngay sau đó. Chỉ chờ chốt thì phiên có thể bị dừng giữa hai bước.
	require.Eventually(t, func() bool {
		state := c.upgradeState()
		return !state.OnTrial && state.Task == nil && len(state.Downloads) == 0
	}, 10*time.Second, 20*time.Millisecond, "chưa chốt ngăn mới và dọn xong")
	session.finish()

	require.Equal(t, UpgradeState{Version: "1.1.0", Slot: "b", Target: "1.1.0", Failed: []UpgradeRecord{}, Downloads: map[string]int64{}}, c.upgradeState())
	require.Equal(t, []string{
		"program version=1.0.0 slot=a trial=false",
		`upgrade version=1.1.0 state=downloading failure=none answer=proceed detail=""`,
		`upgrade version=1.1.0 state=restarting failure=none answer=proceed detail=""`,
		"program version=1.1.0 slot=b trial=true",
	}, session.starting("program ", "upgrade "))
	downloads := session.starting("upgrade-download ")
	require.Len(t, downloads, 1)
	require.Contains(t, downloads[0], `resumed=0 err=""`)

	c.run(cmdKT05)
	require.Equal(t, "hello agent_id="+c.agentID+" telemetry=6\n", c.run(cmdHello))
	server.mu.Lock()
	defer server.mu.Unlock()
	require.Len(t, c.g.received(), 1, "không đăng ký lại")
	require.Empty(t, server.stale, "không gửi lại bản ghi đã Ack")
	var versions []string
	for i, hello := range server.hellos {
		versions = append(versions, hello.GetAgentVersion())
		require.Equal(t, server.epochs[0], server.epochs[i], "hàng đợi giữ nguyên")
	}
	require.Equal(t, []string{"1.0.0", "1.1.0", "1.1.0", "1.1.0"}, versions)
	require.Equal(t, stateRestarting, server.hellos[1].GetUpgrade().GetState(), "bản mới kể nó vừa được cài")
}

// requireStartFailed kiểm lệnh upgrade-state nói 1.1.0 đã bị bỏ vì sign và Máy đang chạy 1.0.0.
func (c *simCLI) requireStartFailed(sign trialSign) {
	c.t.Helper()
	record := UpgradeRecord{Version: "1.1.0", State: "failed", Failure: "start", Detail: sign.detail()}
	require.Equal(c.t, UpgradeState{
		Version: "1.0.0", Slot: "a", Target: "1.1.0", Task: &record, Failed: []UpgradeRecord{record}, Downloads: map[string]int64{},
	}, c.upgradeState())
}

// Gói crash làm lệnh thoát mã 3 mỗi lần bật. Lần bật thứ tư chạy bản cũ: nó gửi tiếp sự kiện, kể lỗi trong Hello, và chạy lại
// session thì không thử bản đó nữa.
func TestSessionCommandRollsBackACrashingPackage(t *testing.T) {
	c, server := newUpgradeSim(t, behaviorCrash)
	for range maxUncleanStarts {
		_, err := c.try(cmdSession)
		require.ErrorIs(t, err, ErrProgramDied)
		require.Equal(t, crashExitCode, ExitCode(err))
		state := c.upgradeState()
		require.True(t, state.OnTrial)
		require.Equal(t, "restarting", state.Task.State)
	}
	c.withState(func(st *State) { enqueueRecords(t, st, 3) })
	// Lab đọc dòng này để biết bản cũ có kể lại bản lỗi sau mỗi lần khởi động: tin đó đi trong Hello, không gửi riêng.
	reported := "upgrade version=1.1.0 state=failed failure=start answer=none "
	for range 2 {
		session := c.startSession()
		session.await("program version=1.0.0 slot=a trial=false")
		// Hai dòng in từ hai goroutine nên không cố định dòng nào tới trước.
		for len(session.starting("session agent_id="+c.agentID)) == 0 || len(session.starting(reported)) == 0 {
			session.await("")
		}
		session.finish()
		c.requireStartFailed(signUnclean)
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	require.EqualValues(t, 3, server.acked)
	last := server.hellos[len(server.hellos)-1]
	require.Equal(t, "1.0.0", last.GetAgentVersion())
	require.Equal(t, stateFailed, last.GetUpgrade().GetState())
	require.Equal(t, uplinkv1.UpgradeFailure_UPGRADE_FAILURE_START, last.GetUpgrade().GetFailure())
}

// Gói no_upgrade chạy qua cổng thật như một bản đã mất phần nâng cấp: Hello không kể gì và không hỏi đích, nên không được chốt
// dù đã quá thời gian chạy thử. Việc quay về sau một phút do các bài đồng hồ giả kiểm.
func TestSessionCommandNeverSettlesAPackageThatCannotUpgrade(t *testing.T) {
	c, server := newUpgradeSim(t, behaviorNoUpgrade)
	t.Setenv("EDR_AGENT_SIM_TRIAL_PERIOD", "1ns") // Vào phiên là đã đủ giờ.
	session := c.startSession()
	session.await("program version=1.1.0 ")
	session.await("session ")
	session.finish() // Lúc dừng, bên canh còn xét một lần nữa, nên đủ điều kiện là đã chốt.
	state := c.upgradeState()
	require.Equal(t, "1.1.0", state.Version)
	require.True(t, state.OnTrial)
	server.mu.Lock()
	defer server.mu.Unlock()
	require.Equal(t, "1.1.0", server.hellos[1].GetAgentVersion())
	require.Nil(t, server.hellos[1].GetUpgrade())
	for _, section := range server.hellos[1].GetPolicySections() {
		require.NotEqual(t, uplinkv1.PolicySection_POLICY_SECTION_AGENT_VERSION, section.GetSection())
	}
}

// Server chê bản mới sai giao thức thì về bản cũ ngay. Luồng bị chê không được ghi là đã dừng: tệp đó dùng chung, và bản cũ còn
// phải gửi tiếp luồng này. Gateway cũ không nhận Status thì không phải lỗi của bản mới.
func TestSessionCommandJudgesProtocolErrors(t *testing.T) {
	reject := func(code uplinkv1.RejectCode) *uplinkv1.GatewayFrame {
		return &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_Reject{Reject: &uplinkv1.Reject{Stream: uplinkv1.Stream_STREAM_STATUS, Code: code}}}
	}
	for name, tc := range map[string]struct {
		status *uplinkv1.GatewayFrame
		stays  bool // Bản mới được chốt.
	}{
		"PROTOCOL_ERROR": {status: &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_SessionClosed{SessionClosed: &uplinkv1.SessionClosed{
			Reason: uplinkv1.CloseReason_CLOSE_REASON_PROTOCOL_ERROR,
		}}}},
		"INVALID_BATCH":             {status: reject(uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH)},
		"SEQ_CONFLICT":              {status: reject(uplinkv1.RejectCode_REJECT_CODE_SEQ_CONFLICT)},
		"Gateway không nhận Status": {status: reject(uplinkv1.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION), stays: true},
	} {
		t.Run(name, func(t *testing.T) {
			c, server := newUpgradeSim(t, behaviorOK)
			server.status = tc.status
			// Hạn của Agent thật: dù máy chậm, server vẫn chê trước khi ngăn mới được chốt. Chốt rồi thì các luật này hết áp dụng.
			t.Setenv("EDR_AGENT_SIM_TRIAL_PERIOD", "10m")
			session := c.startSession()
			session.await("program version=1.1.0 ")
			if !tc.stays {
				session.await("program version=1.0.0 ")
			}
			session.await("session ") // In sau khi lô Status đã có câu trả lời.
			session.finish()
			c.withState(func(st *State) {
				progress, err := st.Progress(t.Context(), uplinkv1.Stream_STREAM_STATUS)
				require.NoError(t, err)
				require.Zero(t, progress.Stopped)
			})
			if tc.stays {
				require.True(t, c.upgradeState().OnTrial)
				t.Setenv("EDR_AGENT_SIM_TRIAL_PERIOD", "50ms") // Đủ giờ thì vẫn được chốt.
				session = c.startSession()
				session.await("program version=1.1.0 ")
				require.Eventually(t, func() bool { return !c.upgradeState().OnTrial }, 10*time.Second, 20*time.Millisecond, "chưa chốt ngăn mới")
				session.finish()
				require.Equal(t, "1.1.0", c.upgradeState().Version)
				return
			}
			c.requireStartFailed(signProtocol)
			server.mu.Lock()
			defer server.mu.Unlock()
			// Trước khi nâng, bản cũ có thể chưa kịp gửi Status lần nào.
			seen := strings.TrimPrefix(strings.Join(slices.Compact(server.seen), " "), "1.0.0 ")
			require.Equal(t, "1.1.0 1.0.0", seen, "bản cũ gửi tiếp luồng vừa bị chê")
		})
	}
}

// Thời gian chạy thử không dương thì lệnh không chạy.
func TestTrialPeriodMustBePositive(t *testing.T) {
	c, _ := newUpgradeSim(t, behaviorOK)
	for _, period := range []string{"0s", "-1m"} {
		t.Setenv("EDR_AGENT_SIM_TRIAL_PERIOD", period)
		_, err := c.try(cmdSession)
		require.ErrorContains(t, err, "EDR_AGENT_SIM_TRIAL_PERIOD")
	}
}

// Không có khoá công khai nào thì Agent vẫn giữ phiên, từ chối gói và ở lại bản đang chạy. Lệnh upgrade-state nói lý do.
func TestSessionCommandWithoutTrustedKeysKeepsRunning(t *testing.T) {
	c, _ := newUpgradeSim(t, behaviorOK)
	t.Setenv("EDR_AGENT_SIM_PACKAGE_KEYS_DIR", filepath.Join(t.TempDir(), "khong-co"))
	session := c.startSession()
	session.await("upgrade version=1.1.0 state=failed failure=package_invalid answer=refused ")
	require.Empty(t, session.done, "phiên vẫn giữ")
	session.finish()
	state := c.upgradeState()
	require.Equal(t, "1.0.0", state.Version)
	require.Equal(t, "failed", state.Task.State)
	require.Len(t, state.Failed, 1)
	require.Equal(t, "package_invalid", state.Failed[0].Failure)
	require.NotEmpty(t, state.Failed[0].Detail)
	require.Empty(t, state.Downloads)
}

// Gỡ Agent đã nâng cấp thì hai ngăn cũng mất; cài lại bắt đầu từ phiên bản của bộ cài. Phiên bản bộ cài sai khuôn bị từ chối
// trước khi đụng tới đĩa.
func TestInstallerVersionStartsAFreshInstall(t *testing.T) {
	c, _ := newUpgradeSim(t, behaviorOK)
	program, err := StartProgram(c.path, packagecontract.Version{1, 4, 2})
	require.NoError(t, err)
	require.NoError(t, program.Stop())
	require.Equal(t, "1.4.2", c.upgradeState().Version)
	require.NoError(t, RemoveState(c.path))
	t.Setenv("EDR_AGENT_SIM_VERSION", "1.2.0")
	require.Equal(t, "1.2.0", c.upgradeState().Version)

	t.Setenv("EDR_AGENT_SIM_VERSION", "0.0.0-sim")
	_, err = c.try(cmdUpgradeState)
	require.ErrorContains(t, err, "EDR_AGENT_SIM_VERSION")
}
