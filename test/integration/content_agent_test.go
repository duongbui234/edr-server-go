package integration

// Agent giả lập nhận và nạp bộ nhận diện qua Agent Management, Agent Gateway và Redpanda thật (06.20 mục 36; phiếu Phase 6 số 16).
// Luật của từng phía đã có bài riêng; các bài ở đây chứng minh hai phía hiểu nhau trên đường thật.

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract/packagetest"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// contentWait là thời gian chờ trang Máy theo kịp một việc của Agent, đủ cho ba lần khởi động lại cách nhau 5 giây.
const contentWait = 90 * time.Second

// contentMachine là một Máy chạy Agent giả lập trong nhóm "Kế toán", nối tới một Agent Gateway thật.
type contentMachine struct {
	*contentLab
	stored    string // Kho gói mà Gateway đọc.
	publisher *packagetest.Publisher
	cfg       agentsim.Config   // Đường từ Agent tới Gateway.
	path      string            // Tệp trạng thái của Máy.
	id        agentsim.Identity // Danh tính lúc đăng ký.
	machineID string
	events    chan agentsim.ContentEvent // Việc Agent làm với bộ nhận diện. Đủ chỗ cho cả bài.
}

// startContentMachine dựng phòng thử, Gateway và một Máy đã đăng ký. content sai thì Máy chạy Agent bản cũ, chưa biết nạp bộ nhận
// diện. Agent chưa chạy: bài thử gọi run.
func startContentMachine(t *testing.T, content bool) *contentMachine {
	t.Helper()
	l := startContentLabWith(t, true, 0)
	m := &contentMachine{
		contentLab: l, stored: t.TempDir(), publisher: packagetest.NewPublisher(t), path: filepath.Join(t.TempDir(), "agent.db"),
		events: make(chan agentsim.ContentEvent, 256),
	}
	certificate, key, err := l.ca.IssueServerCert([]string{gatewayServerName}, nil, time.Hour)
	require.NoError(t, err)
	server, err := tls.X509KeyPair(certificate, key)
	require.NoError(t, err)
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(l.ca.CertPEM())
	conn, err := agentgateway.DialAgentManagement(l.address, loadInternalIdentity(t, l.identities, mtls.AgentGateway))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	log := slog.New(slog.DiscardHandler)
	revocations := agentgateway.NewRevocationList(conn, agentgateway.RevocationOptions{
		PollInterval: revocationPollForTests, ReloadInterval: time.Hour, MaxStaleness: time.Hour, CallTimeout: 5 * time.Second, Log: log,
	})
	runUntilStopped(t, revocations.Run)
	require.Eventually(t, func() bool { return revocations.Ready(t.Context()) == nil }, sessionTimeout, 10*time.Millisecond)
	root, err := os.OpenRoot(m.stored)
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	// Status đi broker riêng mà consumer của phòng thử đọc; các topic khác đi broker dùng chung, nơi chúng đã được tạo sẵn.
	writer, err := agentgateway.NewKafkaBusWriter(eventBrokers)
	require.NoError(t, err)
	t.Cleanup(writer.Close)
	status, err := agentgateway.NewKafkaBusWriter([]string{l.broker})
	require.NoError(t, err)
	t.Cleanup(status.Close)
	addr, _, _ := serveLabGatewayWithCrash(t, agentgateway.Options{
		ServerCertificate: server, ClientCAs: pool, AgentManagement: conn, Revocations: revocations, Packages: root,
		RawWriter: writer, StatusWriter: status, CommandResultWriter: writer,
		EnrollTimeout: 5 * time.Second, AgentManagementTimeout: 5 * time.Second, BusWriteTimeout: 5 * time.Second,
		HeartbeatInterval: time.Minute, MaxConcurrentBatches: 64, MaxDownloads: 32, InstanceID: "bo-nhan-dien", Log: log, // 32 lượt tải: mặc định của cấu hình.
	})
	m.cfg = agentsim.Config{GatewayAddr: addr, ServerName: gatewayServerName, RootCAs: pool, Hostname: "KT-09", ReplyTimeout: 10 * time.Second, Log: log}
	if content {
		m.cfg.Content = &agentsim.ContentSupport{Keys: m.publisher.Keys(t), LoadTime: 10 * time.Millisecond,
			OnContent: func(e agentsim.ContentEvent) { m.events <- e }}
	}
	group := l.group("Kế toán", "")
	token, err := agentmanagement.CreateToken(t.Context(), l.runtime, agentmanagement.TokenSpec{Group: "Kế toán", MaxUses: 1, TTL: time.Hour, CreatedBy: "test"})
	require.NoError(t, err)
	enroll := m.cfg
	enroll.Token = token
	st, err := agentsim.OpenState(t.Context(), m.path)
	require.NoError(t, err)
	m.id, _, err = agentsim.EnsureEnrolled(t.Context(), enroll, st)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	require.NoError(t, l.super.QueryRowContext(t.Context(),
		`SELECT machine_id FROM agent WHERE agent_id = $1 AND group_id = $2`, m.id.AgentID, group).Scan(&m.machineID))
	return m
}

// publish đặt một bộ nhận diện ký thật vào kho gói rồi ghi vào danh mục như Update Service vừa báo. behavior là vai gói đó đóng
// với công cụ quét (06.20 mục 24.5); mẫu chung không đổi giữa các bản, samples thì đổi.
func (m *contentMachine) publish(version packagecontract.Version, behavior, samples string) {
	t := m.t
	t.Helper()
	files := []packagetest.Content{
		{Name: "behavior.json", Data: []byte(`{"behavior":"` + behavior + `"}`)},
		{Name: "base.dat", Data: bytes.Repeat([]byte("mẫu chung "), 100<<10)},
		{Name: "new.dat", Data: []byte(samples)},
	}
	manifest := packagecontract.Manifest{
		Kind: packagecontract.KindContent, Version: version, MinServerVersion: packagecontract.Version{0, 6, 0},
		ReleasedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	header := m.publisher.Sign(t, manifest, packagecontract.KindContent, files...)
	packagetest.Put(t, m.stored, manifest, header, files...)
	id := header.ContentID()
	m.exec(`INSERT INTO package_catalog (kind, version, manifest_sha256, total_bytes, released_at, imported_at)
	        VALUES ('content', $1, $2, 1000, now(), now())`, version.String(), id[:])
}

// run chạy Agent như lệnh session, kể cả việc được bật lại khi bộ nhận diện làm nó chết. Trả hàm dừng Agent và kiểm nó dừng êm.
func (m *contentMachine) run() (stop func()) {
	t := m.t
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- agentsim.RunPrograms(ctx, m.path, packagecontract.Version{1, 0, 0}, func(ctx context.Context, program *agentsim.Program) error {
			st, err := agentsim.OpenState(ctx, m.path) // Mỗi lần khởi động đọc lại mọi thứ từ đĩa.
			if err != nil {
				return err
			}
			defer func() { _ = st.Close() }()
			cfg := m.cfg
			cfg.Commands = &agentsim.CommandSupport{}
			cfg.Policy = agentsim.SimulatedPolicy(agentsim.PolicyOn, time.UTC, nil, nil)
			cfg.Files = agentsim.SimulatedFiles(agentsim.FilesOn, "", nil)
			return program.Hold(ctx, cfg, m.id, st, func(agentsim.DeliverReport) error { return nil })
		})
	}()
	return func() {
		t.Helper()
		cancel()
		require.NoError(t, <-done)
	}
}

// content đọc bộ nhận diện của Máy trên trang.
func (m *contentMachine) content() *am.MachineContent {
	m.t.Helper()
	out, err := m.admin.GetMachine(m.t.Context(), &am.GetMachineRequest{Actor: commandActor("read_only"), MachineId: m.machineID})
	require.NoError(m.t, err)
	return out.GetMachine().GetContent()
}

// requireShown chờ trang Máy hiện trạng thái state với bản version đang chạy.
func (m *contentMachine) requireShown(state, version string) *am.MachineContent {
	m.t.Helper()
	require.Eventually(m.t, func() bool { got := m.content(); return got.GetState() == state && got.GetVersion() == version },
		contentWait, 50*time.Millisecond, "chờ %s %s, đang %v", state, version, m.content())
	return m.content()
}

// downloaded đọc bỏ các việc đã xảy ra và trả số tệp đã tải qua mạng của bản version.
func (m *contentMachine) downloaded(version string) (files int) {
	m.t.Helper()
	for {
		select {
		case e := <-m.events:
			if e.Action == agentsim.ContentDownload && e.Version == version {
				require.NoError(m.t, e.Err)
				files += e.Files
			}
		default:
			return files
		}
	}
}

// Các bài trong tệp này tắt hay giết Agent giả lập giữa chừng, nên một lời gọi đang chạy ở server có thể bị huỷ. Vài đường có từ
// trước (nhận lô, áp policy) ghi việc đó thành ERROR; dòng nào xuất hiện thì tuỳ thời điểm.
const (
	// cutCallCause là phần lỗi mà một lời gọi bị huỷ để lại trong log.
	cutCallCause = "context canceled"
	// cutUploadError là dòng của đường nhận lô (Phase 2): nó không ghi nguyên nhân, và không phân biệt "bị huỷ" với "PostgreSQL hỏng".
	cutUploadError = "tiến độ nhận tạm thời không sẵn sàng"
)

// requireNoErrorsBesidesCutCalls giống requireNoErrors nhưng bỏ qua hai dạng dòng ở trên. Mọi dòng ERROR khác, gồm câu bị
// PostgreSQL từ chối, vẫn làm bài đỏ.
func (m *contentMachine) requireNoErrorsBesidesCutCalls() {
	m.t.Helper()
	var other []string // Các dòng ERROR không do ngắt Agent; bài yêu cầu danh sách này rỗng.
	for line := range strings.Lines(m.errors.String()) {
		if !strings.Contains(line, cutCallCause) && !strings.Contains(line, cutUploadError) {
			other = append(other, line)
		}
	}
	require.Empty(m.t, other)
}

// TestAgentLoadsReleasedContent: bấm Phát hành thì Agent tải qua Gateway, xin nạp, nạp và báo; trang Máy và số Máy của lần phát
// hành theo kịp. Bản sau chỉ tải tệp đổi (ca 33). Bản công cụ quét không nhận thì Máy giữ bản đang chạy và trang nói vì sao.
func TestAgentLoadsReleasedContent(t *testing.T) {
	t.Parallel()
	m := startContentMachine(t, true)
	m.publish(packagecontract.Version{1, 0, 0}, "ok", "mẫu 1")
	require.Equal(t, contract.ContentNone, m.content().GetState(), "nhập xong chưa Máy nào nhận")
	stop := m.run()
	require.Never(t, func() bool { return m.content().GetVersion() != "" }, 2*time.Second, 100*time.Millisecond)
	stop()

	m.releaseAll("1.0.0")
	stop = m.run() // Mở phiên nhận nội dung ngay, không chờ nhịp đối chiếu của Gateway.
	m.requireShown(contract.ContentCurrent, "1.0.0")
	require.Equal(t, 3, m.downloaded("1.0.0"), "bản đầu tải đủ ba tệp")
	require.Eventually(t, func() bool {
		released := m.rollout().GetReleased()
		return released.GetLoaded() == 1 && released.GetMachines() == 1
	}, sessionTimeout, 50*time.Millisecond, "lần phát hành đếm đúng một Máy đã nạp")
	stop()

	m.publish(packagecontract.Version{1, 1, 0}, "ok", "mẫu 2")
	m.releaseAll("1.1.0")
	stop = m.run()
	m.requireShown(contract.ContentCurrent, "1.1.0")
	require.Equal(t, 1, m.downloaded("1.1.0"), "chỉ tải tệp đổi")
	stop()

	m.publish(packagecontract.Version{1, 2, 0}, "engine", "mẫu 3")
	m.releaseAll("1.2.0")
	stop = m.run()
	got := m.requireShown(contract.ContentFailed, "1.1.0")
	require.Equal(t, []any{"1.2.0", contract.ContentFailureEngine}, []any{got.GetExpected(), got.GetFailure()})
	require.EqualValues(t, 1, m.rollout().GetReleased().GetFailed())
	stop()
	m.requireSoundContent()
	m.requireNoErrorsBesidesCutCalls()
}

// TestContentThatKillsTheAgentShowsOnTheMachinePage (ca 63, 83): bản làm Agent chết mỗi lần nạp. Sau ba lần, Agent ở lại bản cũ,
// báo lý do, và trang Máy ghi Không nạp được bản mới.
func TestContentThatKillsTheAgentShowsOnTheMachinePage(t *testing.T) {
	t.Parallel()
	m := startContentMachine(t, true)
	m.publish(packagecontract.Version{1, 0, 0}, "ok", "mẫu 1")
	m.publish(packagecontract.Version{1, 1, 0}, "crash", "mẫu 2")
	m.releaseAll("1.0.0")
	stop := m.run()
	m.requireShown(contract.ContentCurrent, "1.0.0")
	stop()
	m.releaseAll("1.1.0")
	stop = m.run()
	got := m.requireShown(contract.ContentFailed, "1.0.0")
	require.Equal(t, contract.ContentFailureCrash, got.GetFailure())
	require.EqualValues(t, 1, m.rollout().GetReleased().GetNotRetrying(), "Máy không tự thử lại bản này")
	stop()
	m.requireSoundContent()
	m.requireNoErrorsBesidesCutCalls()
}

// TestOldAgentIsShownAsUnsupportedFromItsFirstSession: Agent bản cũ không khai mục bộ nhận diện thì không nhận gì, và trang ghi
// Agent chưa hỗ trợ ngay phiên đầu, không chờ Status nào.
func TestOldAgentIsShownAsUnsupportedFromItsFirstSession(t *testing.T) {
	t.Parallel()
	m := startContentMachine(t, false)
	m.publish(packagecontract.Version{1, 0, 0}, "ok", "mẫu 1")
	m.releaseAll("1.0.0")
	require.Equal(t, contract.ContentUnknown, m.content().GetState(), "chưa mở phiên nào")
	stop := m.run()
	require.Eventually(t, func() bool { return m.content().GetState() == contract.ContentUnsupported }, sessionTimeout, 50*time.Millisecond)
	stop()
	require.Zero(t, m.count(`SELECT count(*) FROM content_load`))
	m.requireNoErrorsBesidesCutCalls()
}
