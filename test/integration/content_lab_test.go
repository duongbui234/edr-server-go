package integration

// Phòng thử của việc phát hành bộ nhận diện mã độc phía server (06.20 mục 20–40; phiếu Phase 6 số 16).

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// contentJitter là khoảng chờ ngẫu nhiên của phòng thử; khác 0 để thấy nó có vào nội dung hay không.
const contentJitter = 5 * time.Minute

// releaseReason là một lý do hợp lệ của Phát hành ngay.
const releaseReason = "Sửa lỗi bắt nhầm tệp kế toán"

// contentLab là một tiến trình Agent Management trên database riêng, gọi bằng cả ba danh tính có liên quan.
type contentLab struct {
	*groupTreeLab
	sessions am.AgentManagementServiceClient // Agent Gateway mở phiên.
	policies am.AgentPolicyServiceClient     // Agent Gateway lấy và báo policy.
	loads    am.AgentContentServiceClient    // Agent Gateway xin nạp.
	content  am.AgentContentServiceClient    // API Gateway: các nút và các trang.
	upgrades am.AgentUpgradeServiceClient    // API Gateway: danh sách phiên bản Agent.
	store    am.PackageCatalogServiceClient  // Update Service báo danh mục và xin xoá gói.
	metrics  *agentmanagement.ContentMetrics
	registry *prometheus.Registry
	errors   *lockedBuffer // Chỉ các dòng ERROR.
	broker   string        // Rỗng khi bài không cần Status.
	kafka    *kgo.Client
	address  string // Cổng gRPC của Agent Management, để Agent Gateway thật nối tới.
}

// startContentLab dựng phòng thử. withStatus chạy thêm một Redpanda và consumer agent.status thật; chỉ bài gửi Status mới cần.
func startContentLab(t *testing.T, withStatus bool) *contentLab {
	t.Helper()
	return startContentLabWith(t, withStatus, contentJitter)
}

// startContentLabWith như startContentLab, với khoảng chờ trước khi tải là jitter; Agent giả lập thật cần 0 để tải ngay.
func startContentLabWith(t *testing.T, withStatus bool, jitter time.Duration) *contentLab {
	t.Helper()
	l := &contentLab{groupTreeLab: startGroupTreeLab(t), registry: prometheus.NewRegistry(), errors: &lockedBuffer{}}
	var err error
	l.metrics, err = agentmanagement.NewContentMetrics(l.registry)
	require.NoError(t, err)
	keyDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(keyDir, "test"), make([]byte, 32), 0o600)) // Đăng ký Agent cần khoá này; nội dung không quan trọng.
	secrets, err := agentmanagement.LoadUninstallSecrets(keyDir, "test")
	require.NoError(t, err)
	log := slog.New(slog.NewJSONHandler(l.errors, &slog.HandlerOptions{Level: slog.LevelError}))
	srv := agentmanagement.NewGRPCServer(l.runtime, l.ca, loadInternalIdentity(t, l.identities, mtls.AgentManagement), agentmanagement.ServerOptions{
		AgentCertTTL: time.Hour, UninstallSecrets: secrets, Log: log, ContentJitter: jitter, ContentMetrics: l.metrics,
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = srv.Serve(listener) }()
	t.Cleanup(srv.Stop)
	l.address = listener.Addr().String()
	dial := func(identity *mtls.Identity) *grpc.ClientConn {
		conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	gateway, api := dial(loadInternalIdentity(t, l.identities, mtls.AgentGateway)), dial(loadInternalIdentity(t, l.identities, mtls.APIGateway))
	l.sessions, l.policies, l.loads = am.NewAgentManagementServiceClient(gateway), am.NewAgentPolicyServiceClient(gateway), am.NewAgentContentServiceClient(gateway)
	l.content, l.upgrades = am.NewAgentContentServiceClient(api), am.NewAgentUpgradeServiceClient(api)
	dir := filepath.Join(l.identities, mtls.UpdateService, mtls.ClientPairDir)
	caller, err := mtls.Load(filepath.Join(dir, "ca.crt"), filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"), mtls.UpdateService)
	require.NoError(t, err)
	l.store = am.NewPackageCatalogServiceClient(dial(caller))
	if withStatus {
		l.consumeStatus(log)
	}
	return l
}

// consumeStatus chạy consumer agent.status của Agent Management trên một Redpanda riêng tới hết bài.
func (l *contentLab) consumeStatus(log *slog.Logger) {
	l.t.Helper()
	l.broker = enrollmentAlertBroker(l.t)
	l.kafka = presenceTestKafka(l.t, l.broker)
	consumer, err := agentmanagement.NewStatusConsumer([]string{l.broker}, agentpresencecontract.Topic)
	require.NoError(l.t, err)
	ctx, cancel := context.WithCancel(l.t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		agentmanagement.RunStatusConsumer(ctx, l.runtime, consumer, time.Now, nil, nil, nil, l.metrics, nil, log)
	}()
	l.t.Cleanup(func() { cancel(); <-done; consumer.Close() })
}

// counter đọc số đo name theo nhãn duy nhất của nó; 0 khi chưa có chuỗi đó.
func (l *contentLab) counter(name, label string) float64 {
	l.t.Helper()
	families, err := l.registry.Gather()
	require.NoError(l.t, err)
	for _, family := range families {
		for _, metric := range family.GetMetric() {
			if family.GetName() == name && metric.GetLabel()[0].GetValue() == label {
				return metric.GetCounter().GetValue() + metric.GetGauge().GetValue() // Mỗi chuỗi chỉ có một trong hai.
			}
		}
	}
	return 0
}

// refused và ignored đọc hai bộ đếm của phần này theo lý do.
func (l *contentLab) refused(reason string) float64 {
	l.t.Helper()
	return l.counter("edr_agent_management_content_loads_refused_total", reason)
}
func (l *contentLab) ignored(reason string) float64 {
	l.t.Helper()
	return l.counter("edr_agent_management_content_reports_ignored_total", reason)
}

// stock ghi các bộ nhận diện vào danh mục như Update Service vừa báo; mã nội dung là SHA-256 của số phiên bản.
func (l *contentLab) stock(versions ...string) {
	l.t.Helper()
	for _, version := range versions {
		l.exec(`INSERT INTO package_catalog (kind, version, manifest_sha256, total_bytes, released_at, imported_at)
		        VALUES ('content', $1::text, sha256(convert_to($1::text, 'UTF8')), 1000, now(), now())`, version)
	}
}

// rollout đọc tình hình bằng Administrator có phạm vi toàn bộ.
func (l *contentLab) rollout() *am.ContentRollout {
	l.t.Helper()
	out, err := l.content.GetContentRollout(l.t.Context(), &am.GetContentRolloutRequest{Actor: commandActor("read_only")})
	require.NoError(l.t, err)
	return out.GetRollout()
}

// tryStart bấm Phát hành ở tình hình đang có. Trả lỗi nguyên văn.
func (l *contentLab) tryStart(version string, confirmBad bool) error {
	l.t.Helper()
	_, err := l.content.StartContentRelease(l.t.Context(), &am.StartContentReleaseRequest{
		Actor: commandActor("administrator"), Version: version, Revision: l.rollout().GetRevision(), ConfirmBad: confirmBad})
	return err
}

// tryNow bấm Phát hành ngay ở tình hình đang có. Trả lỗi nguyên văn.
func (l *contentLab) tryNow(version string, confirmBad bool) error {
	l.t.Helper()
	_, err := l.content.ReleaseContentNow(l.t.Context(), &am.ReleaseContentNowRequest{
		Actor: commandActor("administrator"), Version: version, Revision: l.rollout().GetRevision(), Reason: releaseReason, ConfirmBad: confirmBad})
	return err
}

// releaseAll phát hành từng version ra mọi Máy, theo thứ tự. Nhóm thử phải chưa chọn.
func (l *contentLab) releaseAll(versions ...string) {
	l.t.Helper()
	for _, version := range versions {
		require.NoError(l.t, l.tryStart(version, false))
	}
}

// chooseTrial chọn nhóm thử cho lần phát hành kế tiếp bằng đúng nút trên trang, giữ nguyên số giờ; rỗng là bỏ chọn.
func (l *contentLab) chooseTrial(group string) {
	l.t.Helper()
	require.NoError(l.t, l.setTrial(group, l.rollout().GetTrialHours()))
}

// setTrial bấm Chọn nhóm thử ở tình hình đang có. Trả lỗi nguyên văn.
func (l *contentLab) setTrial(group string, hours uint32) error {
	l.t.Helper()
	_, err := l.content.SetContentTrial(l.t.Context(), &am.SetContentTrialRequest{
		Actor: commandActor("administrator"), GroupId: group, Hours: hours, Revision: l.rollout().GetRevision()})
	return err
}

// pause tạm dừng bản ở trạng thái stage, và hold giữ bản đang thử lại. Ghi thẳng database: các nút và việc giữ lại là phiếu 18, 19.
func (l *contentLab) pause(stage string) {
	l.t.Helper()
	l.exec(`UPDATE content_release SET paused_at = now(), paused_reason = 'manual' WHERE stage = $1`, stage)
}
func (l *contentLab) hold() {
	l.t.Helper()
	l.exec(`UPDATE content_release SET held_at = now(), held_reason = 'load_failed' WHERE stage = 'trial'`)
}

// withdraw kết thúc bản đang phát hành và rút mọi bản cao hơn above (rỗng là mọi bản), như nút Quay lại của phiếu 19 sẽ làm: bản
// trước thành bản đang phát hành. Mảnh lệnh rút chưa đổi, vì hôm nay chỉ lần phát hành mới ghi lại nó. Trả dấu của lệnh.
func (l *contentLab) withdraw(above string) int64 {
	l.t.Helper()
	mark := time.Now().UnixMilli()
	l.exec(`UPDATE content_rollout SET last_mark = GREATEST(last_mark + 1, $1)`, mark)
	require.NoError(l.t, l.super.QueryRowContext(l.t.Context(), `SELECT last_mark FROM content_rollout`).Scan(&mark))
	l.exec(`UPDATE content_release SET stage = 'ended', ended_at = now(), ended_reason = 'returned', bad_at = now(),
	               withdraw_mark = $1, withdraw_above = NULLIF($2, ''), paused_at = NULL, paused_reason = NULL WHERE stage = 'released'`, mark, above)
	l.exec(`UPDATE content_release SET stage = 'released' WHERE stage = 'previous'`)
	return mark
}

// stages trả phiên bản đang thử, đang phát hành và bản trước, rỗng khi không có.
func (l *contentLab) stages() []string {
	l.t.Helper()
	got := l.rollout()
	return []string{got.GetTrial().GetVersion(), got.GetReleased().GetVersion(), got.GetPrevious().GetVersion()}
}

// requireSoundContent kiểm mảnh nội dung của mọi bản còn mở: đúng phiên bản và mã nội dung của dòng, và dấu bằng cột mark (06.20
// mục 26.5). Sai thì Agent xin nạp bằng một dấu mà server không nhận.
func (l *contentLab) requireSoundContent() {
	l.t.Helper()
	rows, err := l.super.QueryContext(l.t.Context(), `SELECT version, manifest_sha256, mark, content FROM content_release WHERE stage <> 'ended'`)
	require.NoError(l.t, err)
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var version string
		var manifest, content []byte
		var mark int64
		require.NoError(l.t, rows.Scan(&version, &manifest, &mark, &content))
		got := &uplink.ContentTargetV1{}
		require.NoError(l.t, proto.Unmarshal(content, got))
		require.Equal(l.t, []any{version, manifest, mark}, []any{got.GetVersion(), got.GetManifestSha256(), got.GetMark()})
	}
	require.NoError(l.t, rows.Err())
}

// contentAgent là một bản cài mở phiên, xin nạp và gửi Status như EDR Agent, qua Gateway "g".
type contentAgent struct {
	l                   *contentLab
	id, install, serial string
	epoch               []byte // queue_epoch của hàng đợi, giữ qua các phiên.
	session             *am.SessionRef
	seq                 int64     // record_seq của Status gần nhất.
	at                  time.Time // Giờ server nhận Status kế tiếp; zero là lúc này.
}

// contentAgents tạo n bản cài trong group, mỗi bản đã mở phiên và khai mục bộ nhận diện.
func (l *contentLab) contentAgents(group string, n int) []*contentAgent {
	l.t.Helper()
	out := make([]*contentAgent, n)
	for i, id := range l.machines(group, n, machineIn{opened: time.Hour}) {
		epoch := uuid.New()
		a := &contentAgent{l: l, id: id, epoch: epoch[:]}
		require.NoError(l.t, l.super.QueryRowContext(l.t.Context(), `
			SELECT a.install_id, s.certificate_serial_hex FROM agent a JOIN agent_session s USING (agent_id)
			WHERE a.agent_id = $1`, id).Scan(&a.install, &a.serial))
		a.open(uplink.PolicySection_POLICY_SECTION_CONTENT)
		out[i] = a
	}
	return out
}

// open mở một phiên khai đúng các mục policy cho trước. Agent bản cũ là gọi không có mục nào.
func (a *contentAgent) open(sections ...uplink.PolicySection) *am.OpenSessionResponse {
	a.l.t.Helper()
	req := &am.OpenSessionRequest{
		AgentId: a.id, CertificateSerialHex: a.serial, GatewayInstanceId: "g", InstallId: a.install, MachineGuid: a.id,
		QueueEpoch: a.epoch, AgentVersion: "1.0.0", HelloObservedAtUnixMs: time.Now().UnixMilli(),
	}
	for _, section := range sections {
		req.PolicySections = append(req.PolicySections, &uplink.PolicySectionStatus{Section: section})
	}
	out, err := a.l.sessions.OpenSession(a.l.t.Context(), req)
	require.NoError(a.l.t, err)
	require.True(a.l.t, out.GetAcceptsContentLoad(), "server bản này nhận việc xin nạp")
	a.session = &am.SessionRef{AgentId: a.id, SessionId: out.GetSessionId()}
	return out
}

// target gọi FetchPolicy như Agent Gateway và trả nội dung mục bộ nhận diện đã giải mã; nil khi server không có gì để gửi ở mục đó.
func (a *contentAgent) target() *uplink.ContentTargetV1 {
	a.l.t.Helper()
	out, err := a.l.policies.FetchPolicy(a.l.t.Context(), &am.FetchPolicyRequest{GatewayInstanceId: "g", Session: a.session})
	require.NoError(a.l.t, err)
	for _, section := range out.GetSections() {
		if section.GetSection() == uplink.PolicySection_POLICY_SECTION_CONTENT {
			got := &uplink.ContentTargetV1{}
			require.NoError(a.l.t, proto.Unmarshal(section.GetContent(), got))
			return got
		}
	}
	return nil
}

// run trả một run_id khác nhau cho mỗi n: mỗi giá trị là một quãng chạy của Agent.
func run(n byte) []byte { return bytes.Repeat([]byte{n}, contract.ContentRunIDBytes) }

// ask xin nạp version theo dấu mark trong quãng chạy runID. noUsable là Máy không còn bản nào dùng được.
func (a *contentAgent) ask(version string, mark int64, runID []byte, noUsable bool) bool {
	a.l.t.Helper()
	out, err := a.l.loads.RequestContentLoad(a.l.t.Context(), &am.RequestContentLoadRequest{
		GatewayInstanceId: "g", Session: a.session, Version: version, Mark: mark, RunId: runID, NoUsable: noUsable})
	require.NoError(a.l.t, err)
	return out.GetProceed()
}

// askTarget xin nạp đúng bản và dấu trong nội dung đang được giao.
func (a *contentAgent) askTarget(runID []byte) bool {
	a.l.t.Helper()
	target := a.target()
	require.NotEmpty(a.l.t, target.GetVersion(), "server chưa giao bản nào")
	return a.ask(target.GetVersion(), target.GetMark(), runID, false)
}

// say gửi một Status mang phần bộ nhận diện content (nil là Agent không báo) và chờ server áp xong.
func (a *contentAgent) say(content *uplink.ContentStatus) {
	t := a.l.t
	t.Helper()
	at := a.at
	if at.IsZero() {
		at = time.Now()
	}
	a.seq++
	publishAgentStatus(t, a.l.kafka, a.id, agentpresencecontract.StatusHeaders(), &am.AgentStatus{
		GatewayInstanceId: "g", Session: a.session, InstallId: a.install, QueueEpoch: a.epoch, RecordSeq: a.seq,
		ReceivedAtUnixMs: at.UnixMilli(), Status: &uplink.StatusV1{Content: content},
	})
	require.Eventually(t, func() bool {
		return a.l.count(`SELECT count(*) FROM agent_status_report WHERE agent_id = $1 AND record_seq = $2`, a.id, a.seq) == 1
	}, 20*time.Second, 5*time.Millisecond, "Status số %d chưa được áp: %s", a.seq, a.l.errors)
}

// runs là ContentStatus của một Máy đang chạy version theo dấu mark, không có lỗi nào.
func runs(version string, mark int64) *uplink.ContentStatus {
	return &uplink.ContentStatus{LoadedVersion: version, ActedMark: mark, SeenMark: mark}
}

// failsAt là ContentStatus của một Máy đang chạy running mà vừa hỏng ở version theo dấu mark.
func failsAt(running, version string, mark int64, failure uplink.ContentFailure) *uplink.ContentStatus {
	return &uplink.ContentStatus{LoadedVersion: running, SeenMark: mark, FailedVersion: version, FailedMark: mark, Failure: failure}
}

// load đọc dòng nạp của Máy với lần phát hành gần nhất của version thành "state/failure/attempts"; rỗng khi chưa có dòng.
func (a *contentAgent) load(version string) string {
	a.l.t.Helper()
	var out string
	require.NoError(a.l.t, a.l.super.QueryRowContext(a.l.t.Context(), `
		SELECT COALESCE((SELECT concat_ws('/', l.state, COALESCE(l.failure, '-'), l.attempts) FROM content_load l JOIN content_release r USING (release_id)
		                 WHERE l.agent_id = $1 AND r.version = $2 ORDER BY r.mark DESC LIMIT 1), '')`, a.id, version).Scan(&out))
	return out
}

// shown đọc bộ nhận diện của Máy trên trang chi tiết, và kiểm danh sách Máy lọc theo đúng trạng thái đó có Máy này.
func (a *contentAgent) shown() *am.MachineContent {
	t := a.l.t
	t.Helper()
	detail, err := a.l.admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: commandActor("read_only"), MachineId: a.id})
	require.NoError(t, err)
	got := detail.GetMachine().GetContent()
	require.Contains(t, a.l.inState(got.GetState()), a.id)
	return got
}

// inState trả các Máy trong danh sách lọc theo trạng thái bộ nhận diện state.
func (l *contentLab) inState(state string) []string {
	l.t.Helper()
	out, err := l.admin.ListMachines(l.t.Context(), &am.ListMachinesRequest{Actor: commandActor("read_only"), ContentState: state, Limit: 100})
	require.NoError(l.t, err)
	var ids []string
	for _, machine := range out.GetItems() {
		require.Equal(l.t, state, machine.GetContent().GetState())
		ids = append(ids, machine.GetMachineId())
	}
	return ids
}

// contentAudits đọc các dòng kiểm toán về lần phát hành của một người, cũ trước.
func (l *contentLab) contentAudits(actor *am.AdminActor) []commandAudit {
	l.t.Helper()
	rows, err := l.super.QueryContext(l.t.Context(), `
		SELECT action, COALESCE(object_id, ''), outcome, COALESCE(reason_code, ''), COALESCE(details::text, '')
		FROM audit_events WHERE actor_id = $1 AND object_type = 'content_release' ORDER BY occurred_at`, actor.GetUserId())
	require.NoError(l.t, err)
	defer func() { _ = rows.Close() }()
	var out []commandAudit
	for rows.Next() {
		var a commandAudit
		require.NoError(l.t, rows.Scan(&a.Action, &a.ObjectID, &a.Outcome, &a.Reason, &a.Details))
		out = append(out, a)
	}
	require.NoError(l.t, rows.Err())
	return out
}

// requireNoErrors kiểm server không ghi dòng ERROR nào: phần bộ nhận diện bị PostgreSQL từ chối cũng nằm ở đó.
func (l *contentLab) requireNoErrors() {
	l.t.Helper()
	require.Empty(l.t, strings.TrimSpace(l.errors.String()))
}
