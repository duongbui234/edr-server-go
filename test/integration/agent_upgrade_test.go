package integration

// Tiến độ nâng cấp Agent phía server (06.21 mục 7, 5.2 và 18; phiếu Phase 6 số 10): báo cáo trong phiên, phần của lần mở
// phiên, trang Máy và bản xem trước khi dời nhóm. Bảng quyết định ở mục 7.2 có bài riêng ở internal/agentmanagement; các
// bài ở đây chạy trên PostgreSQL thật.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// Các trạng thái Agent báo, viết ngắn cho dễ đọc.
const (
	saysWaiting     = uplink.UpgradeState_UPGRADE_STATE_WAITING
	saysDownloading = uplink.UpgradeState_UPGRADE_STATE_DOWNLOADING
	saysRestarting  = uplink.UpgradeState_UPGRADE_STATE_RESTARTING
	saysFailed      = uplink.UpgradeState_UPGRADE_STATE_FAILED
	saysHeld        = uplink.UpgradeState_UPGRADE_STATE_HELD
)

// lockedBuffer gom log của một server gRPC, nơi nhiều lời gọi ghi cùng lúc.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write ghi thêm một dòng log. Không bao giờ lỗi.
func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// String trả mọi thứ đã ghi.
func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// stillClock là đồng hồ chỉ chạy khi bài thử bảo. Giờ thật lẫn vào thì trên máy chậm, 30 phút trừ một nhịp quét có thể đã đủ
// 30 phút.
type stillClock struct{ nanos atomic.Int64 }

// now trả giờ hiện tại của đồng hồ.
func (c *stillClock) now() time.Time { return time.Unix(0, c.nanos.Load()) }

// forward cho đồng hồ chạy tới thêm d.
func (c *stillClock) forward(d time.Duration) { c.nanos.Add(int64(d)) }

// upgradeLab là một tiến trình Agent Management có số đo và log riêng, gọi bằng danh tính Agent Gateway.
type upgradeLab struct {
	*groupTreeLab
	sessions am.AgentManagementServiceClient // Mở phiên và hỏi danh sách thu hồi.
	upgrades am.AgentUpgradeServiceClient    // Báo tiến độ.
	console  am.AgentUpgradeServiceClient    // Danh tính API Gateway: Thử lại.
	metrics  *prometheus.Registry
	address  string                                 // Cổng của Agent Management này, để dựng một Gateway thật nối vào.
	errors   *lockedBuffer                          // Chỉ các dòng ERROR: phần nâng cấp bị bỏ vì database từ chối cũng nằm ở đây.
	clock    *stillClock                            // Đồng hồ của vòng quét và của lần Gateway hỏi gần nhất; phần còn lại dùng giờ thật.
	sweeper  *agentmanagement.UpgradeSweeper        // Vòng quét của tiến trình này; bài thử tự gọi từng vòng.
	alerts   *kgo.Client                            // Nơi vòng quét dựng sau đó gửi cảnh báo ngừng; nil là không gửi.
	notices  *agentmanagement.PolicyNotices         // Bộ phát "policy đổi" của vòng quét dựng sau đó; nil là không phát.
	replica  func() *agentmanagement.UpgradeSweeper // Dựng vòng quét của một bản Agent Management nữa, cũng được Gateway hỏi.
}

// startUpgradeLab dựng database riêng và tiến trình đó. downlink nối tới broker nhận gợi ý cho Agent; nil là không phát.
func startUpgradeLab(t *testing.T, downlink *kgo.Client) *upgradeLab {
	t.Helper()
	l := &upgradeLab{groupTreeLab: startGroupTreeLab(t), metrics: prometheus.NewRegistry(), errors: &lockedBuffer{}, clock: &stillClock{}}
	metrics, err := agentmanagement.NewUpgradeMetrics(l.metrics)
	require.NoError(t, err)
	// Khoá niêm mã gỡ cài đặt: đăng ký Agent cần nó. Nội dung không quan trọng, chỉ cần đủ 32 byte.
	keyDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(keyDir, "test"), make([]byte, 32), 0o600))
	secrets, err := agentmanagement.LoadUninstallSecrets(keyDir, "test")
	require.NoError(t, err)
	log := slog.New(slog.NewJSONHandler(l.errors, &slog.HandlerOptions{Level: slog.LevelError}))
	contact := agentmanagement.NewGatewayContact(l.clock.now)
	l.replica = func() *agentmanagement.UpgradeSweeper {
		return agentmanagement.NewUpgradeSweeper(l.runtime, l.clock.now, log, metrics, contact,
			audit.New(mtls.AgentManagement, log, prometheus.NewRegistry()), l.alerts, l.notices)
	}
	l.sweeper = l.replica()
	srv := agentmanagement.NewGRPCServer(l.runtime, l.ca, loadInternalIdentity(t, l.identities, mtls.AgentManagement), agentmanagement.ServerOptions{
		AgentCertTTL: time.Hour, UpgradeMetrics: metrics, UninstallSecrets: secrets, Log: log, GatewayContact: contact, Downlink: downlink,
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = srv.Serve(listener) }()
	t.Cleanup(srv.Stop)
	l.address = listener.Addr().String()
	dial := func(service string) *grpc.ClientConn {
		conn, err := grpc.NewClient(l.address, grpc.WithTransportCredentials(credentials.NewTLS(
			loadInternalIdentity(t, l.identities, service).ClientTLS(mtls.AgentManagement))))
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	gateway := dial(mtls.AgentGateway)
	l.sessions, l.upgrades = am.NewAgentManagementServiceClient(gateway), am.NewAgentUpgradeServiceClient(gateway)
	l.console = am.NewAgentUpgradeServiceClient(dial(mtls.APIGateway))
	return l
}

// counted đọc số đo kết quả nâng cấp theo nhãn result.
func (l *upgradeLab) counted(result string) float64 {
	l.t.Helper()
	families, err := l.metrics.Gather()
	require.NoError(l.t, err)
	for _, family := range families {
		if family.GetName() != "edr_agent_management_upgrade_results_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			if metric.GetLabel()[0].GetValue() == result {
				return metric.GetCounter().GetValue()
			}
		}
	}
	l.t.Fatalf("không có số đo kết quả %s", result)
	return 0
}

// upgradeAgent là một bản cài mở phiên và báo tiến độ như EDR Agent, qua Gateway "g".
type upgradeAgent struct {
	l                   *upgradeLab
	id, install, serial string
	epoch               []byte // queue_epoch của hàng đợi, giữ qua các phiên.
	session             *am.SessionRef
}

// agents tạo n bản cài đang chạy running trong group, đã khai mục phiên bản đích. Mỗi bản cài đã có một phiên dựng sẵn,
// nên lần open đầu tiên là một lần nối lại.
func (l *upgradeLab) agents(group, running string, n int) []*upgradeAgent {
	l.t.Helper()
	ids := l.machines(group, n, machineIn{opened: time.Hour})
	l.declareVersion(running, true, ids...)
	out := make([]*upgradeAgent, n)
	for i, id := range ids {
		epoch := uuid.New()
		a := &upgradeAgent{l: l, id: id, epoch: epoch[:]}
		require.NoError(l.t, l.super.QueryRowContext(l.t.Context(), `
			SELECT a.install_id, s.certificate_serial_hex FROM agent a JOIN agent_session s USING (agent_id)
			WHERE a.agent_id = $1`, id).Scan(&a.install, &a.serial))
		out[i] = a
	}
	return out
}

// tryOpen mở một phiên khai đang chạy running và nhớ việc remembered (nil là không nhớ việc nào). reads là
// reads_upgrade: false đóng vai Agent Gateway bản cũ.
func (a *upgradeAgent) tryOpen(running string, remembered *uplink.UpgradeStatus, reads bool) error {
	out, err := a.l.sessions.OpenSession(a.l.t.Context(), &am.OpenSessionRequest{
		AgentId: a.id, CertificateSerialHex: a.serial, GatewayInstanceId: "g", InstallId: a.install, MachineGuid: a.id,
		QueueEpoch: a.epoch, AgentVersion: running, HelloObservedAtUnixMs: time.Now().UnixMilli(),
		PolicySections: []*uplink.PolicySectionStatus{{Section: uplink.PolicySection_POLICY_SECTION_AGENT_VERSION}},
		Upgrade:        remembered, ReadsUpgrade: reads,
	})
	if err != nil {
		return err
	}
	a.session = &am.SessionRef{AgentId: a.id, SessionId: out.GetSessionId()}
	if !out.GetAcceptsUpgradeReport() {
		return fmt.Errorf("server không nhận báo cáo nâng cấp")
	}
	return nil
}

// open là tryOpen phải thành công, qua Gateway bản mới.
func (a *upgradeAgent) open(running string, remembered *uplink.UpgradeStatus) {
	a.l.t.Helper()
	require.NoError(a.l.t, a.tryOpen(running, remembered, true))
}

// send gửi một báo cáo trong phiên đang mở. Trả lời "được phép" của server.
func (a *upgradeAgent) send(report *uplink.UpgradeStatus) bool {
	a.l.t.Helper()
	out, err := a.l.upgrades.ReportUpgrade(a.l.t.Context(), &am.ReportUpgradeRequest{GatewayInstanceId: "g", Session: a.session, Status: report})
	require.NoError(a.l.t, err)
	return out.GetProceed()
}

// ask xin làm bước state với phiên bản version.
func (a *upgradeAgent) ask(version string, state uplink.UpgradeState) bool {
	a.l.t.Helper()
	return a.send(&uplink.UpgradeStatus{Version: version, State: state})
}

// row đọc dòng tiến độ của version thành "state/reason/counted"; rỗng khi chưa có dòng.
func (a *upgradeAgent) row(version string) string {
	a.l.t.Helper()
	var out string
	require.NoError(a.l.t, a.l.super.QueryRowContext(a.l.t.Context(), `
		SELECT COALESCE((SELECT concat_ws('/', state, COALESCE(reason, '-'), counted) FROM agent_upgrade
		                 WHERE agent_id = $1 AND version = $2), '')`, a.id, version).Scan(&out))
	return out
}

// shown đọc việc nâng cấp trên trang chi tiết Máy, và kiểm danh sách Máy lọc theo đúng trạng thái đó có Máy này.
func (a *upgradeAgent) shown() *am.MachineUpgrade {
	t := a.l.t
	t.Helper()
	detail, err := a.l.admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: commandActor("read_only"), MachineId: a.id})
	require.NoError(t, err)
	got := detail.GetMachine().GetUpgrade()
	require.Contains(t, a.l.listed(got.GetState()), a.id)
	return got
}

// listed trả các Máy trong danh sách lọc theo trạng thái nâng cấp state.
func (l *upgradeLab) listed(state string) []string {
	l.t.Helper()
	out, err := l.admin.ListMachines(l.t.Context(), &am.ListMachinesRequest{Actor: commandActor("read_only"), UpgradeState: state, Limit: 100})
	require.NoError(l.t, err)
	var ids []string
	for _, machine := range out.GetItems() {
		require.Equal(l.t, state, machine.GetUpgrade().GetState())
		ids = append(ids, machine.GetMachineId())
	}
	return ids
}

// halt ghi lần ngừng version như server tự ngừng (06.21 mục 9.2).
func (l *upgradeLab) halt(version string) {
	l.t.Helper()
	l.exec(`INSERT INTO agent_version_halt (version, failed, tried) VALUES ($1, 5, 5)`, version)
}

// TestUpgradeIsDoneOnlyWhenTheAgentOpensWithTheTarget (06.21 mục 7; phiếu 10 tiêu chí 1, 2): trang Máy đi qua đủ bốn trạng
// thái; dòng "restarting" đã nằm trong database lúc Agent nhận được phép; "Đã lên" chỉ khi Agent mở phiên với đúng phiên
// bản đó, và mỗi lần nối lại sau đó không tính thêm một lần thành công.
func TestUpgradeIsDoneOnlyWhenTheAgentOpensWithTheTarget(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.1.0")
	group := l.group("Kế toán", "")
	a := l.agents(group, "1.0.0", 1)[0]
	a.open("1.0.0", nil)
	require.False(t, a.ask("1.1.0", saysDownloading), "nhóm chưa có đích")
	require.Empty(t, a.row("1.1.0"))
	require.Nil(t, a.l.machine(a.id).GetUpgrade())

	l.saveTarget(group, toVersion("1.1.0"))
	got := a.shown()
	require.Equal(t, []string{contract.UpgradeWaiting, "1.1.0", ""}, []string{got.GetState(), got.GetTarget(), got.GetBlocked()})
	require.Nil(t, got.GetChangedAt(), "Agent chưa bắt đầu")
	require.False(t, a.ask("1.1.0", saysWaiting), "Agent chỉ báo, không xin")
	require.NotNil(t, a.shown().GetChangedAt())

	require.True(t, a.ask("1.1.0", saysDownloading))
	require.Equal(t, contract.UpgradeDownloading, a.shown().GetState())
	require.True(t, a.ask("1.1.0", saysRestarting))
	require.Equal(t, "restarting/-/f", a.row("1.1.0"))
	require.Equal(t, contract.UpgradeRestarting, a.shown().GetState())
	require.Zero(t, l.counted("upgraded"))

	a.open("1.1.0", nil)
	require.Equal(t, "upgraded/-/t", a.row("1.1.0"))
	require.Equal(t, contract.UpgradeOnTarget, a.shown().GetState())
	require.NotNil(t, a.shown().GetChangedAt())
	a.open("1.1.0", nil)
	require.EqualValues(t, 1, l.counted("upgraded"))
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_upgrade WHERE agent_id = $1 AND from_version = '1.0.0'`, a.id))
	require.False(t, a.ask("1.1.0", saysDownloading), "đang chạy đúng bản đó")

	// Phiên đã bị thay không báo được nữa, và chỉ Agent Gateway được báo.
	old := a.session
	a.open("1.1.0", nil)
	_, err := l.upgrades.ReportUpgrade(t.Context(), &am.ReportUpgradeRequest{GatewayInstanceId: "g", Session: old,
		Status: &uplink.UpgradeStatus{Version: "1.1.0", State: saysFailed}})
	require.Error(t, err)
	require.Equal(t, "upgraded/-/t", a.row("1.1.0"))
	_, err = l.upgradeClient().ReportUpgrade(t.Context(), &am.ReportUpgradeRequest{GatewayInstanceId: "g", Session: a.session})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Empty(t, l.errors.String())
}

// machine đọc Máy trên trang chi tiết.
func (l *upgradeLab) machine(id string) *am.Machine {
	l.t.Helper()
	out, err := l.admin.GetMachine(l.t.Context(), &am.GetMachineRequest{Actor: commandActor("read_only"), MachineId: id})
	require.NoError(l.t, err)
	return out.GetMachine()
}

// TestMachinePageExplainsEachUpgradeState (06.21 mục 5.2, 12.4, 15): lý do lỗi kèm lời Agent, lý do server chưa cho tải,
// Máy cao hơn đích kèm lần xác nhận chưa áp dụng, Agent chưa hỗ trợ; lý do cũ không dính vào trạng thái mới.
func TestMachinePageExplainsEachUpgradeState(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.1.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	list := l.agents(group, "1.0.0", 2)
	a, higher := list[0], list[1]
	a.open("1.0.0", nil)

	require.True(t, a.ask("1.1.0", saysDownloading))
	require.False(t, a.send(&uplink.UpgradeStatus{Version: "1.1.0", State: saysFailed, Failure: uplink.UpgradeFailure_UPGRADE_FAILURE_STORAGE, Detail: []byte("còn 3 MB\x00")}))
	got := a.shown()
	require.Equal(t, []string{contract.UpgradeFailed, contract.UpgradeReasonStorage, "còn 3 MB"}, []string{got.GetState(), got.GetReason(), got.GetDetail()})
	require.NotNil(t, got.GetChangedAt())
	require.EqualValues(t, 1, l.counted("failed"))
	require.False(t, a.ask("1.1.0", saysDownloading), "lớp thứ hai của luật không tự thử lại")
	require.Equal(t, "failed/storage/t", a.row("1.1.0"))

	// Đích đổi sang phiên bản khác thì lỗi của phiên bản trước không còn trên trang.
	l.publish("1.2.0")
	l.saveTarget(group, toVersion("1.2.0"))
	got = a.shown()
	require.Equal(t, []string{contract.UpgradeWaiting, "1.2.0", "", ""}, []string{got.GetState(), got.GetTarget(), got.GetReason(), got.GetDetail()})
	require.True(t, a.ask("1.2.0", saysDownloading))
	l.halt("1.2.0")
	require.Equal(t, contract.UpgradeBlockedHalted, a.shown().GetBlocked())
	require.False(t, a.ask("1.2.0", saysRestarting), "phiên bản vừa bị ngừng thì không ai cài nữa")
	require.Equal(t, "waiting/-/f", a.row("1.2.0"))
	l.exec(`DELETE FROM agent_version_halt`)
	l.exec(`DELETE FROM package_catalog WHERE version = '1.2.0'`)
	require.Equal(t, contract.UpgradeBlockedPackage, a.shown().GetBlocked())

	// Bản đang chạy cao hơn đích; dấu xác nhận có trước lúc Máy vào nhóm nên không áp dụng.
	higher.open("2.0.0", nil)
	got = higher.shown()
	require.Equal(t, contract.UpgradeHigher, got.GetState())
	require.Nil(t, got.GetDowngradeConfirmedAt())
	l.exec(`UPDATE agent_group_version_target SET downgrade_confirmed_at = now(), downgrade_content = '\x2801' WHERE group_id = $1`, group)
	l.exec(`UPDATE agent SET group_changed_at = now() + interval '1 hour' WHERE agent_id = $1`, higher.id)
	require.NotNil(t, higher.shown().GetDowngradeConfirmedAt())

	old := l.machines(group, 1, machineIn{opened: time.Hour})[0]
	require.Contains(t, l.listed(contract.UpgradeUnsupported), old)
	// Bản cài đã kết thúc không còn đích, kể cả khi lọc.
	l.exec(`UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = $1`, old)
	require.Nil(t, l.machine(old).GetUpgrade())
	require.NotContains(t, l.listed(contract.UpgradeUnsupported), old)
	_, err := l.admin.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: commandActor("read_only"), UpgradeState: "held"})
	require.Equal(t, codes.InvalidArgument, status.Code(err), "held là trạng thái trong database, không phải bộ lọc")
	require.Empty(t, l.errors.String())
}

// TestReconnectingNeverTurnsProgressBack (06.21 mục 7.3; mục 18, ca 14a): 1.000 Máy đã lên cùng nối lại thì giờ có kết quả
// không đổi; đang tải thì về đang chờ; đang cài mà Agent quên thì thành lỗi đúng một lần; Gateway bản cũ không chép việc
// Agent nhớ thì dòng đứng yên.
func TestReconnectingNeverTurnsProgressBack(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.1.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))

	upgraded := l.agents(group, "1.1.0", 1000)
	l.exec(`INSERT INTO agent_upgrade (agent_id, version, state, finished_at, counted)
	        SELECT agent_id, '1.1.0', 'upgraded', now() - interval '3 hours', true FROM agent WHERE group_id = $1`, group)
	rows := func() string {
		var out string
		require.NoError(t, l.super.QueryRowContext(t.Context(),
			`SELECT md5(string_agg(u::text, ',' ORDER BY agent_id)) FROM agent_upgrade u`).Scan(&out))
		return out
	}
	before := rows()
	failures := make([]error, len(upgraded))
	var wg sync.WaitGroup
	for worker := range 8 {
		wg.Go(func() {
			for i := worker; i < len(upgraded); i += 8 {
				failures[i] = upgraded[i].tryOpen("1.1.0", nil, true)
			}
		})
	}
	wg.Wait()
	for _, err := range failures {
		require.NoError(t, err)
	}
	require.Equal(t, before, rows())
	require.Zero(t, l.counted("upgraded"))

	list := l.agents(group, "1.0.0", 4)
	for _, a := range list {
		a.open("1.0.0", nil)
		require.True(t, a.ask("1.1.0", saysDownloading))
	}
	downloading, forgot, oldGateway, retargeted := list[0], list[1], list[2], list[3]
	downloading.open("1.0.0", nil)
	require.Equal(t, "waiting/-/f", downloading.row("1.1.0"), "phiên cũ đã đứt nên không còn đang tải")
	require.True(t, downloading.ask("1.1.0", saysDownloading))
	downloading.open("1.0.0", &uplink.UpgradeStatus{Version: "1.1.0", State: saysWaiting})
	require.Equal(t, "waiting/-/f", downloading.row("1.1.0"))

	for _, a := range []*upgradeAgent{forgot, oldGateway, retargeted} {
		require.True(t, a.ask("1.1.0", saysRestarting))
	}
	require.NoError(t, oldGateway.tryOpen("1.0.0", nil, false))
	require.Equal(t, "restarting/-/f", oldGateway.row("1.1.0"), "vắng việc Agent nhớ không nói lên điều gì")
	// Việc Agent nhớ có mặt mà server không đọc được cũng không phải là đã quên.
	oldGateway.open("1.0.0", &uplink.UpgradeStatus{Version: "1.1.0", State: 99})
	require.Equal(t, "restarting/-/f", oldGateway.row("1.1.0"))

	forgot.open("1.0.0", nil)
	require.Equal(t, "failed/other/t", forgot.row("1.1.0"))
	require.EqualValues(t, 1, l.counted("failed"))
	before = rows()
	for range 3 {
		forgot.open("1.0.0", nil)
		require.False(t, forgot.ask("1.1.0", saysDownloading))
	}
	require.Equal(t, before, rows(), "không lặp")
	require.EqualValues(t, 1, l.counted("failed"))

	// Đích đã đổi thì kết quả của lần cài dở không còn ý nghĩa.
	l.publish("1.2.0")
	l.saveTarget(group, toVersion("1.2.0"))
	retargeted.open("1.0.0", nil)
	require.Equal(t, "waiting/-/f", retargeted.row("1.1.0"))
	require.Empty(t, l.errors.String())
}

// TestResetDiskIsNotUpgradedForever (06.21 mục 7.3; mục 18, ca 14f): Máy bị trả đĩa về bản 1.0.0 sau mỗi lần bật thì lần
// bật sau thành lỗi không đếm và không tải lại; bấm Thử lại thì tải thêm đúng một lần. Máy thường bị hạ rồi được đặt lại đích, hay sang nhóm khác bị hạ rồi quay
// về, thì vẫn nâng.
func TestResetDiskIsNotUpgradedForever(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.0.0", "1.1.0")
	group, other := l.group("Kế toán", ""), l.group("Kho", "")
	l.saveTarget(group, toVersion("1.1.0"))
	l.saveTarget(other, toVersion("1.0.0"))
	up := func(a *upgradeAgent) {
		t.Helper()
		a.open("1.0.0", nil)
		require.True(t, a.ask("1.1.0", saysDownloading))
		require.True(t, a.ask("1.1.0", saysRestarting))
		a.open("1.1.0", nil)
		require.Equal(t, "upgraded/-/t", a.row("1.1.0"))
	}
	list := l.agents(group, "1.0.0", 3)
	for _, a := range list {
		up(a)
	}
	reset, lowered, moved := list[0], list[1], list[2]
	for range 6 {
		reset.open("1.0.0", nil)
		require.Equal(t, "failed/other/f", reset.row("1.1.0"))
		require.False(t, reset.ask("1.1.0", saysDownloading))
	}
	require.Zero(t, l.counted("failed"), "bản đó đã chạy được trên Máy")
	// Bấm Thử lại thì tải đúng một lần nữa. Đĩa lại bị trả về, nên Agent quên cả dấu Thử lại đã dùng và xin tiếp bằng dấu đó.
	require.NoError(t, reset.retry(t.Context(), commandActor("administrator"), "1.1.0"))
	delivery, _ := l.delivery(0)
	again := &uplink.UpgradeStatus{Version: "1.1.0", State: saysDownloading, RetryAtUnixMs: delivery.content(reset.id).GetRetryAtUnixMs()}
	reset.open("1.0.0", nil)
	require.True(t, reset.send(again))
	reset.open("1.1.0", nil)
	require.Equal(t, "upgraded/-/t", reset.row("1.1.0"))
	for range 6 {
		reset.open("1.0.0", nil)
		require.Equal(t, "failed/other/f", reset.row("1.1.0"))
		require.False(t, reset.send(again))
	}
	require.Zero(t, l.counted("failed"))

	// Sang nhóm khác, bị hạ ở đó, rồi về lại nhóm cũ lúc đang tắt.
	move := func(a *upgradeAgent, from, to string) {
		t.Helper()
		out, err := l.policy.MoveMachines(t.Context(), machineMoveRequest(commandActor("administrator"), to, from, a.id))
		require.NoError(t, err)
		require.Equal(t, []string{"moved"}, machineMoveResults(out))
	}
	move(moved, group, other)
	moved.open("1.0.0", nil)
	require.Equal(t, "upgraded/-/t", moved.row("1.1.0"), "phiên bản đó không còn là đích của Máy")
	move(moved, other, group)
	moved.open("1.0.0", nil)
	require.Equal(t, "upgraded/-/t", moved.row("1.1.0"))
	require.Equal(t, contract.UpgradeWaiting, moved.shown().GetState())
	require.Nil(t, moved.shown().GetChangedAt(), "giờ lên lần trước không phải của lần này")
	require.True(t, moved.ask("1.1.0", saysDownloading))

	// Đích hạ về 1.0.0 rồi lại 1.1.0.
	l.saveTarget(group, toVersion("1.0.0"))
	lowered.open("1.0.0", nil)
	l.saveTarget(group, toVersion("1.1.0"))
	lowered.open("1.0.0", nil)
	require.True(t, lowered.ask("1.1.0", saysDownloading))
	require.Empty(t, l.errors.String())
}

// TestInstallInProgressSurvivesAReconnect (06.21 mục 18, ca 14d): Agent đã được phép cài, phiên bản bị ngừng hay đích đổi,
// phiên đứt rồi nối lại khi đang cài thì dòng vẫn "restarting".
func TestInstallInProgressSurvivesAReconnect(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.1.0", "1.2.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	a := l.agents(group, "1.0.0", 1)[0]
	a.open("1.0.0", nil)
	require.True(t, a.ask("1.1.0", saysRestarting), "gói đã tải xong từ phiên trước")
	installing := &uplink.UpgradeStatus{Version: "1.1.0", State: saysRestarting}
	l.halt("1.1.0")
	a.open("1.0.0", installing)
	require.Equal(t, "restarting/-/f", a.row("1.1.0"))
	l.saveTarget(group, toVersion("1.2.0"))
	a.open("1.0.0", installing)
	require.Equal(t, "restarting/-/f", a.row("1.1.0"))
	// Cài hỏng thì vẫn là kết quả của lần đã cho phép, dù phiên bản không còn là đích.
	a.open("1.0.0", &uplink.UpgradeStatus{Version: "1.1.0", State: saysFailed, Failure: uplink.UpgradeFailure_UPGRADE_FAILURE_INSTALL})
	require.Equal(t, "failed/install_failed/t", a.row("1.1.0"))
	require.Empty(t, l.errors.String())
}

// TestEveryUpgradeReportCanBeStored (06.21 mục 18, ca 14b): mọi cặp (dòng đang có, báo cáo), qua cả hai đường, ghi được vào
// PostgreSQL mà không vi phạm ràng buộc nào.
func TestEveryUpgradeReportCanBeStored(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.1.0", "1.2.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	a := l.agents(group, "1.0.0", 1)[0]
	a.open("1.0.0", nil)

	stored := []string{""} // Phần VALUES của dòng đang có, từ cột state; rỗng là chưa có dòng.
	for _, state := range []string{"waiting", "downloading", "restarting", "held"} {
		stored = append(stored, fmt.Sprintf(`'%s', NULL, NULL, false`, state))
	}
	for _, counted := range []string{"true", "false"} {
		stored = append(stored, `'upgraded', NULL, now() - interval '1 hour', `+counted)
		for _, reason := range []string{"silent", "storage"} {
			stored = append(stored, fmt.Sprintf(`'failed', '%s', now() - interval '1 hour', %s`, reason, counted))
		}
	}
	var reports []*uplink.UpgradeStatus
	for _, state := range []uplink.UpgradeState{saysWaiting, saysDownloading, saysRestarting, saysHeld, 0, 99} {
		reports = append(reports, &uplink.UpgradeStatus{Version: "1.1.0", State: state, Detail: []byte("\xff\x00")})
	}
	for failure := range uplink.UpgradeFailure_name {
		reports = append(reports, &uplink.UpgradeStatus{Version: "1.1.0", State: saysFailed, Failure: uplink.UpgradeFailure(failure),
			Detail: []byte("\xff\x00" + strings.Repeat("ế", 2000)), RetryAtUnixMs: 1 << 62})
	}
	for _, target := range []string{"1.1.0", "1.2.0"} { // Báo cáo nói về đích, và về một phiên bản không còn là đích.
		l.saveTarget(group, toVersion(target))
		for _, row := range stored {
			for _, report := range reports {
				for _, hello := range []bool{false, true} {
					l.exec(`DELETE FROM agent_upgrade`)
					if row != "" {
						l.exec(`INSERT INTO agent_upgrade (agent_id, version, state, reason, finished_at, counted) VALUES ($1, '1.1.0', `+row+`)`, a.id)
					}
					if hello {
						a.open("1.0.0", report)
					} else {
						a.send(report)
					}
					require.Empty(t, l.errors.String(), "đích %s, dòng %q, báo cáo %v, Hello %v", target, row, report, hello)
				}
			}
		}
	}
}

// TestSessionOpensWhenTheUpgradePartIsRefused (06.21 mục 7.3; mục 18, ca 14b, 15; phiếu 10 tiêu chí 5): PostgreSQL từ chối
// phần nâng cấp của lần mở phiên thì phiên vẫn mở, và phần còn lại của lần mở phiên vẫn được lưu.
func TestSessionOpensWhenTheUpgradePartIsRefused(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.1.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	a := l.agents(group, "1.0.0", 1)[0]
	a.open("1.0.0", nil)
	require.True(t, a.ask("1.1.0", saysRestarting))
	l.exec(`ALTER TABLE agent_upgrade ADD CONSTRAINT test_refused CHECK (state <> 'upgraded') NOT VALID`)
	a.open("1.1.0", nil)
	require.Equal(t, "restarting/-/f", a.row("1.1.0"))
	require.Equal(t, "1.1.0", l.machine(a.id).GetAgentVersion())
	require.Contains(t, l.errors.String(), "23514", "người vận hành phải thấy mã lỗi")
	require.Zero(t, l.counted("upgraded"))
	l.exec(`ALTER TABLE agent_upgrade DROP CONSTRAINT test_refused`)
	a.open("1.1.0", nil)
	require.Equal(t, "upgraded/-/t", a.row("1.1.0"))

	for _, wrong := range []*uplink.UpgradeStatus{{}, {Version: "x"}, {Version: "1.1.0", State: -1}, {Version: strings.Repeat("9", 5000), State: saysFailed}} {
		a.open("1.1.0", wrong)
		require.False(t, a.send(wrong))
	}
	require.Equal(t, "upgraded/-/t", a.row("1.1.0"))
}

// TestMovingABranchTellsHowManyMachinesWillUpgrade (06.21 mục 6.2, việc mở 5; phiếu 10 tiêu chí cuối): dời một nhánh xuống
// dưới nhóm có đích khác thì bản xem trước và kiểm toán nói số Máy sẽ nâng cấp, đếm cả nhóm bên dưới và theo đúng đích mới
// của từng nhóm; dời mà không nhóm nào đổi đích thì không nói gì.
func TestMovingABranchTellsHowManyMachinesWillUpgrade(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.1.0", "1.2.0")
	source, plain := l.group("Có đích", ""), l.group("Không có đích", "")
	l.saveTarget(source, toVersion("1.1.0"))
	branch := l.group("Nhánh", "")
	child, own := l.group("Nhánh con", branch), l.group("Nhánh tự đặt", branch)
	l.saveTarget(own, toVersion("1.2.0"))
	l.declareVersion("1.0.0", true, l.machines(branch, 2, machineIn{opened: time.Hour})...)
	l.declareVersion("1.0.0", true, l.machines(child, 1, machineIn{opened: time.Hour})...)
	l.declareVersion("2.0.0", true, l.machines(child, 1, machineIn{opened: time.Hour})...)
	l.declareVersion("1.0.0", true, l.machines(own, 5, machineIn{opened: time.Hour})...) // Đích riêng không đổi nên không đếm.

	move := func(actor *am.AdminActor, parent string, revision int32, dryRun bool) *am.PolicyImpact {
		t.Helper()
		out, err := l.policy.MoveAgentGroup(t.Context(), &am.MoveAgentGroupRequest{Actor: actor, GroupId: branch, NewParentId: parent, ExpectedRevision: revision, DryRun: dryRun})
		require.NoError(t, err)
		return out.GetImpact()
	}
	numbers := func(up *am.UpgradeImpact) []uint32 {
		return []uint32{up.GetMachines(), up.GetUpgrade(), up.GetDowngrade()}
	}
	details := func(actor *am.AdminActor) map[string]any {
		t.Helper()
		audits := l.treeAudits(actor)
		require.Len(t, audits, 1)
		out := map[string]any{}
		require.NoError(t, json.Unmarshal([]byte(audits[0].Details), &out))
		return out
	}
	revision := func() int32 {
		nodes, _ := l.tree(commandActor("administrator"))
		return nodes[branch].GetGroup().GetRevision()
	}

	first := commandActor("administrator")
	preview := move(first, source, revision(), true)
	require.Equal(t, []uint32{4, 3, 1}, numbers(preview.GetUpgrade()))
	require.EqualValues(t, 3000, preview.GetUpgrade().GetDownloadBytes())
	require.Equal(t, []uint32{4, 3, 1}, numbers(move(first, source, revision(), false).GetUpgrade()))
	require.EqualValues(t, 3, details(first)["upgrade_machines"])
	require.EqualValues(t, 1, details(first)["downgrade_machines"])
	l.requireEffective(child, "1.1.0", source, "")

	// Rời khỏi đích: có đổi, nhưng không Máy nào nâng hay hạ.
	second := commandActor("administrator")
	require.Equal(t, []uint32{4, 0, 0}, numbers(move(second, plain, revision(), false).GetUpgrade()))
	require.EqualValues(t, 0, details(second)["upgrade_machines"])

	third := commandActor("administrator")
	require.Nil(t, move(third, rootGroup, revision(), false).GetUpgrade())
	require.NotContains(t, details(third), "upgrade_machines")
}
