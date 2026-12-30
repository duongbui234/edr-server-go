package agentsim

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// contentServer đóng vai server đang phát hành một bộ nhận diện: gửi nội dung khi chuỗi băm trong Hello lệch, cho phép mọi lần xin,
// Ack mọi lô và nhớ phần bộ nhận diện của các Status.
type contentServer struct {
	mu       sync.Mutex
	content  []byte // ContentTargetV1 đang giao.
	sessions int    // Số phiên đang mở.
	upgrade  []byte // AgentVersionV1 đang giao; nil thì server không đặt đích Agent.
	statuses []*uplinkv1.ContentStatus
}

// serve là kịch bản của một phiên.
func (s *contentServer) serve(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.sessions++
	content, upgrade := s.content, s.upgrade
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.sessions--
		s.mu.Unlock()
	}()
	if err := stream.Send(&uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_HelloResult{HelloResult: &uplinkv1.HelloResult{AcceptsContentLoad: true, AcceptsUpgradeReport: upgrade != nil}}}); err != nil {
		return err
	}
	wanted := map[uplinkv1.PolicySection][]byte{uplinkv1.PolicySection_POLICY_SECTION_CONTENT: content}
	if upgrade != nil {
		wanted[uplinkv1.PolicySection_POLICY_SECTION_AGENT_VERSION] = upgrade
	}
	var changed []*uplinkv1.PolicySectionContent
	for _, section := range first.GetHello().GetPolicySections() {
		if want, sent := wanted[section.GetSection()]; sent && !bytes.Equal(section.GetAppliedDigest(), digestOf(want)) {
			changed = append(changed, sectionOf(section.GetSection(), want))
		}
	}
	if len(changed) > 0 {
		update := &uplinkv1.PolicyUpdate{UpdateSeq: 1, Sections: changed}
		if err := stream.Send(&uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_PolicyUpdate{PolicyUpdate: update}}); err != nil {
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
			if batch.GetStream() == uplinkv1.Stream_STREAM_STATUS {
				var sent uplinkv1.StatusBatchV1
				if err := proto.Unmarshal(batch.GetPayload(), &sent); err != nil {
					return err
				}
				s.mu.Lock()
				for _, status := range sent.GetEvents() {
					s.statuses = append(s.statuses, status.GetContent())
				}
				s.mu.Unlock()
			}
			reply = ackOf(batch)
		}
		if request := frame.GetContentLoadRequest(); request != nil {
			reply = &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_ContentLoadAnswer{ContentLoadAnswer: &uplinkv1.ContentLoadAnswer{
				Seq: request.GetSeq(), Proceed: true,
			}}}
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

// last trả phần bộ nhận diện của Status gần nhất, và số phiên đang mở.
func (s *contentServer) last() (*uplinkv1.ContentStatus, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.statuses) == 0 {
		return nil, s.sessions
	}
	return s.statuses[len(s.statuses)-1], s.sessions
}

// newContentSim dựng một Máy đã đăng ký, cổng giả có một gói bộ nhận diện 1.1.0 cư xử theo behavior, và server phát hành gói đó.
//
// Bài dùng nó không chạy song song: nó đặt biến môi trường và logger chung.
func newContentSim(t *testing.T, behavior string) (*simCLI, *contentServer, *packageGateway) {
	t.Helper()
	packages := newPackageGateway(t)
	manifest := agentPackage()
	manifest.Kind = packagecontract.KindContent
	header, _ := packages.publisher.Publish(t, packages.store, manifest, append(packageFiles(64<<10), behaviorContent(fmt.Sprintf(`{"behavior":%q}`, behavior)))...)
	id := header.ContentID()
	content, err := proto.Marshal(&uplinkv1.ContentTargetV1{Version: "1.1.0", ManifestSha256: id[:], Mark: 100})
	require.NoError(t, err)
	server := &contentServer{content: content}
	c := &simCLI{t: t, path: filepath.Join(t.TempDir(), "agent.db"), g: newSessionGateway(t, nil)}
	c.g.connect = server.serve
	c.g.serveFiles(t, packages.serve)
	setSimEnv(t, c.g, c.path)
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	t.Cleanup(func() { slog.SetDefault(previous) })
	t.Setenv("EDR_AGENT_SIM_SUPPORTS_UNINSTALL_SECRET", "false") // Cổng giả này không gửi bí mật.
	t.Setenv("EDR_AGENT_SIM_PACKAGE_KEYS_DIR", packages.publisher.KeysDir())
	t.Setenv("EDR_AGENT_SIM_CONTENT_LOAD_TIME", "0s")
	c.agentID = strings.TrimSpace(strings.TrimPrefix(c.run(cmdEnroll), "enrolled agent_id="))
	return c, server, packages
}

// contentState đọc kết quả lệnh content-state.
func (c *simCLI) contentState() ContentState {
	c.t.Helper()
	var s ContentState
	require.NoError(c.t, json.Unmarshal([]byte(c.run(cmdContentState)), &s))
	return s
}

// Lệnh session nhận nội dung qua policy, tải qua cổng thật, xin phép trên phiên, nạp, rồi báo trong Status ngay. Chạy lại thì dùng
// tiếp bản đó mà không tải hay hỏi gì.
func TestSessionCommandLoadsContent(t *testing.T) {
	c, server, _ := newContentSim(t, "quarantine:3")
	require.Equal(t, ContentState{Failure: "none", Stop: "clean", Held: map[string]int64{}}, c.contentState())

	session := c.startSession()
	session.await("content-running version=1.1.0")
	require.Eventually(t, func() bool {
		status, _ := server.last()
		return status.GetLoadedVersion() == "1.1.0" && status.GetActedMark() == 100 && status.GetQuarantined() == 3
	}, 10*time.Second, 10*time.Millisecond, "server chưa thấy Máy đã nạp xong")
	session.finish()

	state := c.contentState()
	require.Greater(t, state.Held["1.1.0"], int64(64<<10))
	state.Held = nil
	require.Equal(t, ContentState{Loaded: "1.1.0", Assigned: "1.1.0", ActedMark: 100, SeenMark: 100, Quarantined: 3, Failure: "none", Stop: "clean"}, state)
	lines := session.starting("content-")
	require.Len(t, lines, 3)
	require.Contains(t, lines[0], "content-download version=1.1.0 files=3 downloaded=")
	require.Equal(t, []string{"content-ask version=1.1.0 answer=proceed no_usable=true", "content-running version=1.1.0"}, lines[1:])

	again := c.startSession()
	again.await("session ")
	require.Eventually(t, func() bool { _, sessions := server.last(); return sessions == 1 }, 10*time.Second, 10*time.Millisecond)
	again.finish()
	require.Empty(t, again.starting("content-"))

	require.NoError(t, RemoveState(c.path))
	require.NoDirExists(t, c.path+contentDirSuffix, "gỡ Agent thì bộ nhận diện cũng mất")
}

// Gói silent báo đã nạp rồi bỏ phiên và không nối lại, dù Agent còn chạy; được bảo dừng thì vẫn dừng êm.
func TestSessionCommandGoesSilent(t *testing.T) {
	c, server, _ := newContentSim(t, "silent")
	session := c.startSession()
	session.await("content-running version=1.1.0")
	require.Eventually(t, func() bool {
		status, sessions := server.last()
		return status.GetLoadedVersion() == "1.1.0" && sessions == 0
	}, 10*time.Second, 10*time.Millisecond)
	session.finish()
	require.Equal(t, "clean", c.contentState().Stop)
}

// Agent bản cũ không khai mục bộ nhận diện nên không nhận gì, và không để lại thư mục nào.
func TestSessionCommandWithoutContentSupport(t *testing.T) {
	c, server, _ := newContentSim(t, "ok")
	require.NoError(t, RemoveState(c.path))
	t.Setenv("EDR_AGENT_SIM_SUPPORTS_CONTENT", "false")
	c.run(cmdEnroll)
	session := c.startSession()
	session.await("session ")
	session.finish()
	status, _ := server.last()
	require.Nil(t, status)
	require.NoDirExists(t, c.path+contentDirSuffix)
}

// Đường thật qua Hold: Máy đang chạy bộ nhận diện được nâng lên Agent 1.1.0. Bản mới chạy thử được chốt thì bộ nhận diện thôi
// coi là đang chạy thử, và cả lần nâng không tính lần chết nào.
func TestSessionCommandUpgradesWhileRunningContent(t *testing.T) {
	c, server, packages := newContentSim(t, "ok")
	t.Setenv("EDR_AGENT_SIM_TRIAL_PERIOD", "1ms") // Cũng là thời gian bộ nhận diện phải chạy yên trước khi khởi động lại.
	loaded := func() bool {
		status, _ := server.last()
		return status.GetLoadedVersion() == "1.1.0"
	}
	session := c.startSession()
	session.await("content-running version=1.1.0")
	require.Eventually(t, loaded, 10*time.Second, 10*time.Millisecond)
	session.finish()

	header, _ := packages.publisher.Publish(t, packages.store, agentPackage(), append(packageFiles(64<<10), behaviorContent(`{"behavior":"ok"}`))...)
	id := header.ContentID()
	upgrade, err := proto.Marshal(&uplinkv1.AgentVersionV1{Version: "1.1.0", ManifestSha256: id[:], DecidedAtUnixMs: 1})
	require.NoError(t, err)
	server.mu.Lock()
	server.upgrade = upgrade
	server.mu.Unlock()

	session = c.startSession()
	session.await("program version=1.1.0 slot=b trial=true")
	require.Eventually(t, func() bool {
		return !c.upgradeState().OnTrial && c.contentState().Stop == string(stopRunning)
	}, 10*time.Second, 20*time.Millisecond, "bộ nhận diện còn coi Agent đang chạy thử sau khi ngăn đã chốt")
	session.finish()

	state := c.contentState()
	require.Equal(t, "1.1.0", state.Loaded)
	require.Zero(t, state.Crashes)
	require.Equal(t, "clean", state.Stop)
	require.Equal(t, "1.1.0", c.upgradeState().Version)
}
