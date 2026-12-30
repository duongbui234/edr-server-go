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

	mu     sync.Mutex
	hellos []*uplinkv1.Hello
	acked  int64    // Mốc của luồng telemetry; 0 là chưa nhận gì.
	epochs [][]byte // queue_epoch của từng phiên.
	stale  []int64  // Số thứ tự của các bản ghi gửi lại dù đã Ack.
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
			reply = s.receive(batch)
		}
		if report := frame.GetUpgradeReport(); report != nil {
			state := report.GetStatus().GetState()
			reply = &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_UpgradeAck{UpgradeAck: &uplinkv1.UpgradeAck{
				Seq: report.GetSeq(), Proceed: state == stateDownloading || state == stateRestarting,
			}}}
		}
		if reply != nil {
			if err := stream.Send(reply); err != nil {
				return err
			}
		}
	}
}

// receive ghi mốc của một lô và trả Ack.
func (s *upgradeServer) receive(batch *uplinkv1.UplinkBatch) *uplinkv1.GatewayFrame {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	require.Eventually(t, func() bool { return !c.upgradeState().OnTrial }, 10*time.Second, 20*time.Millisecond, "chưa chốt ngăn mới")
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

// Gói lab đóng vai bản hỏng: crash làm lệnh thoát mã 3; no_upgrade chạy tốt nhưng không khai mục phiên bản Agent nên không
// được chốt.
func TestSessionCommandPlaysBrokenPackages(t *testing.T) {
	t.Run("crash", func(t *testing.T) {
		c, _ := newUpgradeSim(t, behaviorCrash)
		_, err := c.try(cmdSession)
		require.ErrorIs(t, err, ErrProgramDied)
		require.Equal(t, crashExitCode, ExitCode(err))
		state := c.upgradeState()
		require.True(t, state.OnTrial)
		require.Equal(t, "restarting", state.Task.State)
	})
	t.Run("no_upgrade", func(t *testing.T) {
		c, server := newUpgradeSim(t, behaviorNoUpgrade)
		session := c.startSession()
		session.await("program version=1.1.0 ")
		session.await("session ")
		session.finish()
		require.True(t, c.upgradeState().OnTrial)
		server.mu.Lock()
		defer server.mu.Unlock()
		require.Equal(t, "1.1.0", server.hellos[1].GetAgentVersion())
		require.Nil(t, server.hellos[1].GetUpgrade())
		for _, section := range server.hellos[1].GetPolicySections() {
			require.NotEqual(t, uplinkv1.PolicySection_POLICY_SECTION_AGENT_VERSION, section.GetSection())
		}
	})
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
