package updateservice_test

// Giao gói luật cho Detection engine (06.20 mục 8.3 và 8.4, ca 22 và 22b của mục 15). Các bài về "bên kia dừng, mất
// database" chạy với Detection engine thật, có database và cổng mTLS riêng. Các bài cần bên kia trả lời theo ý mình
// thì dùng engineDouble, một bên nhận giả theo đúng hợp đồng.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	engine "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// engineTemplateDB là database mẫu của Detection engine, như templateDB.
const engineTemplateDB = "edr_detection_engine"

// Viết ngắn cho các tình trạng dùng nhiều trong tệp này.
const (
	needed   = dev1.RulePackageState_RULE_PACKAGE_STATE_NEEDED
	pending  = dev1.RulePackageState_RULE_PACKAGE_STATE_PENDING_REVIEW
	rejected = dev1.RulePackageState_RULE_PACKAGE_STATE_REJECTED
	applied  = dev1.RulePackageState_RULE_PACKAGE_STATE_APPLIED
)

// engineHost là một Detection engine thật mà test dừng và chạy lại được. Kho sự kiện là giả: một mốc an toàn cố định.
type engineHost struct {
	database string       // Tên database riêng.
	runtime  *sql.DB      // Role runtime, đúng như dịch vụ.
	admin    *sql.DB      // Superuser trên database này.
	dir      string       // Thư mục gốc của các volume danh tính, do CA riêng của bài cấp.
	address  string       // host:port của cổng gRPC, giữ nguyên qua các lần chạy.
	server   *grpc.Server // Lần chạy hiện tại; nil khi đang dừng.
}

// newEngineHost dựng Detection engine trên một database riêng và chạy nó.
func newEngineHost(t *testing.T) *engineHost {
	t.Helper()
	h := &engineHost{database: "de_" + strings.ReplaceAll(uuid.NewString(), "-", ""), dir: identities(t)}
	_, err := serverDB.ExecContext(t.Context(), "CREATE DATABASE "+h.database+" TEMPLATE "+engineTemplateDB+" OWNER detection_engine_migration")
	require.NoError(t, err)
	h.runtime = openDB(t, h.database, "detection_engine_runtime")
	h.admin = openDB(t, h.database, "postgres")
	// Mỗi Detection engine một địa chỉ loopback riêng, để lúc nó dừng không test nào khác chiếm mất cổng.
	var host [3]byte
	_, _ = rand.Read(host[:]) // Không bao giờ lỗi.
	h.address = fmt.Sprintf("127.%d.%d.%d:8080", host[0], host[1], host[2]|1)
	h.start(t)
	t.Cleanup(h.stop)
	return h
}

// start chạy Detection engine ở đúng địa chỉ cũ.
func (h *engineHost) start(t *testing.T) {
	t.Helper()
	listener, err := net.Listen("tcp", h.address)
	require.NoError(t, err)
	log, metrics := logger(t), prometheus.NewRegistry()
	book := ledger.New(h.runtime, ledger.Options{MaxSlice: 5 * time.Minute, AlertMatches: 1000, DailyMatches: 50000, GroupStart: alertcontract.DefaultGroupStart})
	horizon := func(context.Context) (eventread.Horizon, error) {
		now := time.Now()
		return eventread.Horizon{Safe: now.Add(-time.Minute), StoreNow: now, ShortestRetention: 7 * 24 * time.Hour, LongestRetention: 90 * 24 * time.Hour}, nil
	}
	h.server = detectionengine.NewGRPCServer(book, horizon, time.Now, loadIdentity(t, filepath.Join(h.dir, mtls.DetectionEngine, mtls.ServerPairDir), mtls.DetectionEngine),
		audit.New(detectionengine.Name, log, metrics), log, detectionengine.Timings{
			SourceApply:  prometheus.NewHistogram(prometheus.HistogramOpts{Name: "edr_ioc_source_apply_seconds"}),
			PackageApply: prometheus.NewHistogram(prometheus.HistogramOpts{Name: "edr_detection_rule_package_apply_seconds"}),
		})
	go func(server *grpc.Server) { _ = server.Serve(listener) }(h.server)
}

// stop dừng ngay Detection engine, cắt mọi kết nối. Đang dừng thì không làm gì.
func (h *engineHost) stop() {
	if h.server != nil {
		h.server.Stop()
		h.server = nil
	}
}

// snapshot và restore như của lab, trên database của Detection engine.
func (h *engineHost) snapshot(t *testing.T) string {
	t.Helper()
	return snapshotDatabase(t, h.database, "detection_engine_migration", h.runtime, h.admin)
}

func (h *engineHost) restore(t *testing.T, name string) {
	t.Helper()
	restoreDatabase(t, name, h.database, "detection_engine_migration", h.runtime, h.admin)
}

// conn nối tới Detection engine bằng cặp khoá trong thư mục con pair của volume dịch vụ caller.
func (h *engineHost) conn(t *testing.T, caller string, pair ...string) *grpc.ClientConn {
	t.Helper()
	dir := filepath.Join(append([]string{h.dir, caller}, pair...)...)
	conn, err := loadIdentity(t, dir, caller).Dial(h.address, mtls.DetectionEngine)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// store là cổng mà Update Service gọi, bằng đúng danh tính của nó.
func (h *engineHost) store(t *testing.T) dev1.RulePackageServiceClient {
	t.Helper()
	return dev1.NewRulePackageServiceClient(h.conn(t, mtls.UpdateService, mtls.ClientPairDir))
}

// console là cổng mà API Gateway gọi khi người dùng xem trước và áp dụng.
func (h *engineHost) console(t *testing.T) dev1.RulePackageAdminServiceClient {
	t.Helper()
	return dev1.NewRulePackageAdminServiceClient(h.conn(t, mtls.APIGateway))
}

// states trả tình trạng của mọi gói mà Detection engine đang giữ, theo phiên bản.
func (h *engineHost) states(t *testing.T) map[string]dev1.RulePackageState {
	t.Helper()
	got, err := h.console(t).ListRulePackages(t.Context(), &dev1.ListRulePackagesRequest{Actor: actor(auth.RoleReadOnly)})
	require.NoError(t, err)
	out := map[string]dev1.RulePackageState{}
	for _, p := range got.GetPackages() {
		out[p.GetVersion()] = p.GetState()
	}
	return out
}

// gateway là cổng gói luật mà API Gateway gọi, nối đúng như bản chạy thật nên mang đủ các hạn của nó.
func (h *engineHost) gateway(t *testing.T) dev1.RulePackageAdminServiceClient {
	t.Helper()
	conn, err := apigateway.DialDetectionEngine(h.address, loadIdentity(t, filepath.Join(h.dir, mtls.APIGateway), mtls.APIGateway))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return dev1.NewRulePackageAdminServiceClient(conn)
}

// apply xem trước rồi áp dụng gói id, như Administrator làm ở trang Gói luật.
func (h *engineHost) apply(t *testing.T, id string) {
	t.Helper()
	who, console := actor(auth.RoleAdministrator), h.console(t)
	preview, err := console.PreviewRulePackage(t.Context(), &dev1.PreviewRulePackageRequest{Actor: who, PackageId: id})
	require.NoError(t, err)
	_, err = console.ApplyRulePackage(t.Context(), &dev1.ApplyRulePackageRequest{Actor: who, PackageId: id, PreviewToken: preview.GetPreviewToken()})
	require.NoError(t, err)
}

// engineDouble là Detection engine giả theo hợp đồng của RulePackageService: test đặt câu trả lời cho từng phiên bản và
// xem những gì đã được gửi. Phiên bản không được đặt thì không có trong câu trả lời.
type engineDouble struct {
	mu       sync.Mutex
	listed   map[string]*dev1.RulePackageStatus // Câu trả lời của SyncRulePackages theo phiên bản, chưa có package_id.
	put      map[string]putAnswer               // Câu trả lời của PutRulePackage theo phiên bản; không có thì nhận, chờ xem trước.
	reports  []*dev1.SyncRulePackagesRequest    // Mọi danh sách đã nhận.
	received []*dev1.PutRulePackageRequest      // Mọi gói đã nhận trọn nội dung.
	// during chạy giữa lúc đang trả lời SyncRulePackages, để test đổi kho sau khi danh sách đã đọc. nil là không làm gì.
	during func()
}

// putAnswer là kết quả của một lần giao: tình trạng, hoặc lỗi.
type putAnswer struct {
	status *dev1.RulePackageStatus
	err    error
}

// SyncRulePackages ghi lại danh sách rồi trả tình trạng đã đặt.
func (e *engineDouble) SyncRulePackages(_ context.Context, req *dev1.SyncRulePackagesRequest, _ ...grpc.CallOption) (*dev1.SyncRulePackagesResponse, error) {
	if e.during != nil {
		e.during()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reports = append(e.reports, req)
	out := &dev1.SyncRulePackagesResponse{}
	for _, ref := range req.GetPackages() {
		if s, ok := e.listed[ref.GetVersion()]; ok {
			out.Statuses = append(out.Statuses, &dev1.RulePackageStatus{PackageId: ref.GetPackageId(), State: s.GetState(), ProblemCount: s.GetProblemCount(), Problems: s.GetProblems()})
		}
	}
	return out, nil
}

// PutRulePackage ghi lại gói rồi trả kết quả đã đặt.
func (e *engineDouble) PutRulePackage(_ context.Context, req *dev1.PutRulePackageRequest, _ ...grpc.CallOption) (*dev1.PutRulePackageResponse, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.received = append(e.received, req)
	answer, ok := e.put[req.GetPackage().GetVersion()]
	if !ok {
		answer = putAnswer{status: &dev1.RulePackageStatus{PackageId: req.GetPackage().GetPackageId(), State: pending}}
	}
	if answer.err != nil {
		return nil, answer.err
	}
	return &dev1.PutRulePackageResponse{Status: answer.status}, nil
}

// answers đặt câu trả lời cho phiên bản version ở các lượt báo sau.
func (e *engineDouble) answers(version string, state dev1.RulePackageState, problems ...*dev1.RuleProblem) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.listed == nil {
		e.listed = map[string]*dev1.RulePackageStatus{}
	}
	e.listed[version] = &dev1.RulePackageStatus{State: state, Problems: problems, ProblemCount: uint32(len(problems))} // #nosec G115 -- vài phần tử
}

// lastReport trả danh sách nhận gần nhất.
func (e *engineDouble) lastReport(t *testing.T) *dev1.SyncRulePackagesRequest {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	require.NotEmpty(t, e.reports)
	return e.reports[len(e.reports)-1]
}

// versions trả phiên bản của các gói đã nhận nội dung, theo thứ tự nhận.
func (e *engineDouble) versions() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := []string{}
	for _, p := range e.received {
		out = append(out, p.GetPackage().GetVersion())
	}
	return out
}

// report chạy một lượt báo và chờ xong; dùng với serving.byHand.
func (r *running) report(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()
	require.NoError(t, r.rules.Report(ctx, r.importer))
}

// rulesJSON dựng tệp rules.json có n luật lọc mà Detection engine nhận. note đi vào mô tả nên đổi nội dung; severity
// ngoài 1–6 làm mọi luật bị từ chối.
func rulesJSON(t *testing.T, n int, note string, severity int) []byte {
	t.Helper()
	list := make([]map[string]any, n)
	for i := range list {
		list[i] = map[string]any{
			"key": fmt.Sprintf("luat-%04d", i), "name": fmt.Sprintf("Luật %04d", i), "query": "class_uid=1007", "description": note,
			"every_seconds": 60, "window_seconds": 0, "alert_per_event": true, "entity_fields": []string{}, "group_seconds": 86400,
			"cooldown_seconds": 300, "severity_id": severity, "risk_score": 70, "attack": []string{"T1105"},
		}
	}
	data, err := json.Marshal(map[string]any{"format": 1, "rules": list})
	require.NoError(t, err)
	return data
}

// rulePackage dựng một gói luật có đúng tệp content.
func rulePackage(t *testing.T, version string, content []byte) draft {
	t.Helper()
	return newDraft(t, packagecontract.KindRules, version, part{packagecontract.RulesFileName, content})
}

// one trả gói phiên bản version mà trang thấy.
func (i importer) one(t *testing.T, version string) *updatev1.StoredPackage {
	t.Helper()
	for _, p := range i.livePackages(t) {
		if p.GetVersion() == version {
			return p
		}
	}
	require.Fail(t, "không có gói "+version)
	return nil
}

// requireReview chờ tới khi trang hiện gói version ở tình trạng review.
func (l *lab) requireReview(t *testing.T, i importer, version, review string) {
	t.Helper()
	want := contract.Review(review)
	if !l.eventually(t, func() bool { return i.one(t, version).GetRuleReview() == want }) {
		require.Equal(t, want, i.one(t, version).GetRuleReview(), version)
	}
}

// TestRulePackageReachesDetectionEngine (06.20 mục 15, ca 22): Detection engine dừng lúc nhập thì gói đứng ở "đang chờ".
// Nó chạy lại là gói tự được giao, không ai phải làm gì. Bản mới hơn có luật sai bị từ chối kèm từng lỗi. Sau khi khôi
// phục database của Detection engine về lúc trống, bản đang dùng và bản bị từ chối đều được giao lại.
func TestRulePackageReachesDetectionEngine(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newEngineHost(t)
	empty := host.snapshot(t)
	key := l.signingKey(t, "rules/k1.pem")
	good, bad := rulePackage(t, "3.0.0", rulesJSON(t, 3, "tốt", 4)), rulePackage(t, "3.1.0", rulesJSON(t, 3, "sai mức độ", 9))
	service := l.start(t, serving{rules: host.store(t)})
	i := newImporter(service.client)

	host.stop()
	id := i.store(t, good.sign(t, key)).GetPackageId()
	require.Equal(t, updatev1.RulePackageReview_RULE_PACKAGE_REVIEW_WAITING, i.one(t, "3.0.0").GetRuleReview())
	host.start(t)
	require.Eventually(t, func() bool { return len(host.states(t)) == 1 }, 65*time.Second, 100*time.Millisecond, "chờ đúng nhịp thật của vòng báo")
	l.requireReview(t, i, "3.0.0", contract.ReviewPending)
	host.apply(t, id)

	i.store(t, bad.sign(t, key))
	l.requireReview(t, i, "3.1.0", contract.ReviewRejected) // Vòng báo tự chạy ngay vì có gói mới, và lấy luôn tình trạng mới của 3.0.0.
	l.requireReview(t, i, "3.0.0", contract.ReviewApplied)
	refused := i.one(t, "3.1.0")
	require.EqualValues(t, 3, refused.GetRuleProblemCount())
	require.Len(t, refused.GetRuleProblems(), 3)
	require.Equal(t, "luat-0000", refused.GetRuleProblems()[0].GetRuleKey())
	require.NotEmpty(t, refused.GetRuleProblems()[0].GetCode())
	require.Zero(t, i.one(t, "3.0.0").GetRuleProblemCount())

	host.stop()
	host.restore(t, empty)
	host.start(t)
	service.rules.Wake()
	if !l.eventually(t, func() bool { return len(host.states(t)) == 2 }) {
		require.Fail(t, "chưa giao lại đủ hai gói", "đang có %v", host.states(t))
	}
	require.Equal(t, map[string]dev1.RulePackageState{"3.0.0": pending, "3.1.0": rejected}, host.states(t))
	l.requireReview(t, i, "3.0.0", contract.ReviewPending)
}

// TestPageShowsEachRulePackageState (06.20 mục 15, ca 22): Detection engine trả lần lượt từng tình trạng thì trang hiện
// đúng tình trạng đó. Lời từ chối kèm danh sách luật sai; hết bị từ chối thì danh sách cũng hết. Câu trả lời mà bản này
// không hiểu, hoặc thiếu câu trả lời, không xoá mất tình trạng đang có. REMOVED thì gói rời kho, thử ở
// rule_sync_removal_test.go.
func TestPageShowsEachRulePackageState(t *testing.T) {
	t.Parallel()
	l, double := newLab(t), &engineDouble{}
	d := rulePackage(t, "3.0.0", rulesJSON(t, 1, "", 4))
	file := d.sign(t, l.signingKey(t, "rules/k1.pem"))
	service := l.start(t, serving{rules: double, byHand: true})
	i := newImporter(service.client)
	stored := i.store(t, file)
	problem := &dev1.RuleProblem{RuleKey: "luat-0000", Code: "QUERY_INVALID", Detail: "cột 5"}

	steps := []struct {
		name     string                // Câu trả lời của Detection engine.
		state    dev1.RulePackageState // Giá trị trong hợp đồng.
		problems []*dev1.RuleProblem   // Các luật sai kèm theo.
		want     string                // Tình trạng trên trang.
		count    int                   // Số luật sai trên trang.
	}{
		{"đã từ chối", rejected, []*dev1.RuleProblem{problem}, contract.ReviewRejected, 1},
		{"chờ xem trước", pending, nil, contract.ReviewPending, 0},
		{"đang dùng", applied, nil, contract.ReviewApplied, 0},
		{"giá trị của bản sau", dev1.RulePackageState(99), nil, contract.ReviewApplied, 0},
	}
	for _, step := range steps {
		double.answers("3.0.0", step.state, step.problems...)
		service.report(t)
		got := i.one(t, "3.0.0")
		require.Equal(t, contract.Review(step.want), got.GetRuleReview(), step.name)
		require.EqualValues(t, step.count, got.GetRuleProblemCount(), step.name)
		require.Len(t, got.GetRuleProblems(), step.count, step.name)
		if step.count > 0 {
			require.Equal(t, "luat-0000 QUERY_INVALID cột 5", fmt.Sprintf("%s %s %s", got.GetRuleProblems()[0].GetRuleKey(), got.GetRuleProblems()[0].GetCode(), got.GetRuleProblems()[0].GetDetail()))
		}
	}
	require.Empty(t, double.versions(), "bên kia chưa hỏi thì chưa gửi nội dung")

	double.answers("3.0.0", needed) // Database bên kia vừa bị khôi phục: nó quên gói đang dùng.
	service.report(t)
	require.Len(t, double.received, 1)
	sent := double.received[0]
	header := d.header(t).ContentID()
	require.Equal(t, stored.GetPackageId(), sent.GetPackage().GetPackageId())
	require.Equal(t, "windows-co-ban 3.0.0", sent.GetPackage().GetName()+" "+sent.GetPackage().GetVersion())
	require.Equal(t, header[:], sent.GetPackage().GetManifestSha256())
	require.Len(t, sent.GetPackage().GetKeyIds(), 1)
	require.Equal(t, "Luật Windows cơ bản", sent.GetTitle())
	require.True(t, releasedAt.Equal(sent.GetReleasedAt().AsTime()))
	require.Equal(t, i.actor.GetUserId()+" quan-tri", sent.GetImportedBy()+" "+sent.GetImportedByName())
	require.True(t, bytes.Equal(d.content, sent.GetRulesJson()), "đúng từng byte của tệp trong kho")
	require.Equal(t, updatev1.RulePackageReview_RULE_PACKAGE_REVIEW_PENDING, i.one(t, "3.0.0").GetRuleReview(), "ghi luôn kết quả của lần giao")
}

// TestTamperedRulesFileIsNeverSent (06.20 mục 15, ca 22): rules.json trong kho bị sửa mà vẫn cùng cỡ thì lượt soát không
// thấy, nhưng nội dung đó không được giao: gói thành "Thiếu tệp" và ở yên như vậy qua các lượt sau, dù bên kia vẫn hỏi.
// Nhập lại đúng tệp thì giao được.
func TestTamperedRulesFileIsNeverSent(t *testing.T) {
	t.Parallel()
	l, double := newLab(t), &engineDouble{}
	d := rulePackage(t, "3.0.0", rulesJSON(t, 2, "gốc", 4))
	file := d.sign(t, l.signingKey(t, "rules/k1.pem"))
	service := l.start(t, serving{rules: double, byHand: true})
	i := newImporter(service.client)
	i.store(t, file)
	double.answers("3.0.0", needed)

	path := l.at("rules/windows-co-ban/3.0.0/" + packagecontract.RulesFileName)
	changed := bytes.Replace(d.content, []byte("class_uid=1007"), []byte("class_uid=1001"), 1)
	require.Len(t, changed, len(d.content))
	require.NoError(t, os.Chmod(path, 0o600))
	require.NoError(t, os.WriteFile(path, changed, 0o600))
	service.sweep(t)
	require.Equal(t, available, i.states(t)["3.0.0"], "lượt soát chỉ so cỡ")

	for range 3 { // Lượt đầu phát hiện, hai lượt sau không được tính nó là dùng được trở lại.
		service.report(t)
		require.Equal(t, missing, i.states(t)["3.0.0"])
	}
	require.Empty(t, double.versions())
	require.Len(t, double.lastReport(t).GetPackages(), 1, "gói thiếu tệp vẫn nằm trong danh sách")
	require.NotContains(t, l.tree(t), "rules/windows-co-ban/3.0.0/"+packagecontract.RulesFileName)

	i.store(t, file)
	service.report(t)
	require.Equal(t, []string{"3.0.0"}, double.versions())
	require.True(t, bytes.Equal(d.content, double.received[0].GetRulesJson()))
}

// TestPackageDetectionEngineCannotTake (06.20 mục 8.3): bên kia trả INVALID_ARGUMENT thì trang nói nó không nhận gói này,
// và nội dung không được gửi lại nữa tới khi Update Service khởi động lại. Gói khác trong cùng lượt vẫn được giao.
func TestPackageDetectionEngineCannotTake(t *testing.T) {
	t.Parallel()
	l, double := newLab(t), &engineDouble{put: map[string]putAnswer{"3.0.0": {err: rpcerr.New(codes.InvalidArgument, engine.Domain, "INVALID_PACKAGE", "sai khuôn")}}}
	key := l.signingKey(t, "rules/k1.pem")
	service := l.start(t, serving{rules: double, byHand: true})
	i := newImporter(service.client)
	for _, version := range []string{"3.0.0", "3.1.0"} {
		i.store(t, rulePackage(t, version, rulesJSON(t, 1, version, 4)).sign(t, key))
		double.answers(version, needed)
	}
	requireRefused := func(t *testing.T, i importer) {
		t.Helper()
		got := i.one(t, "3.0.0")
		require.Equal(t, updatev1.RulePackageReview_RULE_PACKAGE_REVIEW_WAITING, got.GetRuleReview())
		require.EqualValues(t, 1, got.GetRuleProblemCount())
		require.Equal(t, engine.RulePackageInvalidReason, got.GetRuleProblems()[0].GetCode())
		require.Empty(t, got.GetRuleProblems()[0].GetRuleKey(), "lỗi của cả gói")
	}
	service.report(t)
	requireRefused(t, i)
	double.answers("3.1.0", pending)
	service.report(t)
	requireRefused(t, i)
	require.Equal(t, []string{"3.0.0", "3.1.0"}, double.versions())

	service.stop()
	service = l.start(t, serving{rules: double, byHand: true}) // Có thể một trong hai bên vừa lên bản khác.
	delete(double.put, "3.0.0")
	service.report(t)
	require.Equal(t, []string{"3.0.0", "3.1.0", "3.0.0"}, double.versions())
	require.Equal(t, updatev1.RulePackageReview_RULE_PACKAGE_REVIEW_PENDING, newImporter(service.client).one(t, "3.0.0").GetRuleReview())
	require.Zero(t, newImporter(service.client).one(t, "3.0.0").GetRuleProblemCount())
}

// TestFailedDeliveryDoesNotBlockOtherPackages: một gói giao lỗi tạm thời thì các gói sau vẫn được giao trong cùng lượt,
// và lượt kế tiếp giao lại riêng gói đó.
func TestFailedDeliveryDoesNotBlockOtherPackages(t *testing.T) {
	t.Parallel()
	l, double := newLab(t), &engineDouble{put: map[string]putAnswer{"3.0.0": {err: status.Error(codes.Unavailable, "đang khởi động")}}}
	key := l.signingKey(t, "rules/k1.pem")
	service := l.start(t, serving{rules: double, byHand: true})
	i := newImporter(service.client)
	for _, version := range []string{"3.0.0", "3.1.0"} {
		i.store(t, rulePackage(t, version, rulesJSON(t, 1, version, 4)).sign(t, key))
		double.answers(version, needed)
	}
	service.report(t)
	l.requireReview(t, i, "3.0.0", contract.ReviewWaiting)
	l.requireReview(t, i, "3.1.0", contract.ReviewPending)
	double.answers("3.1.0", pending)
	delete(double.put, "3.0.0")
	service.report(t)
	l.requireReview(t, i, "3.0.0", contract.ReviewPending)
	require.Equal(t, []string{"3.0.0", "3.1.0", "3.0.0"}, double.versions())
}

// TestReportNamesEveryRulePackageAndKey (06.20 mục 8.3): danh sách có mọi gói luật trong kho, kể cả gói thiếu tệp, bị khoá
// hay đang xoá, vì bên kia phải biết mã khoá mới nhất của chúng; nhưng chỉ gói dùng được mới được giao nội dung. Gói
// loại khác không có trong danh sách. Không còn khoá luật nào được tin thì danh sách khoá rỗng vẫn được gửi.
func TestReportNamesEveryRulePackageAndKey(t *testing.T) {
	t.Parallel()
	l, double := newLab(t), &engineDouble{}
	kept, leaked := l.signingKey(t, "rules/k1.pem"), l.signingKey(t, "rules/k2.pem")
	keptID, err := packagecontract.KeyIDOf(&kept.PublicKey)
	require.NoError(t, err)
	leakedID, err := packagecontract.KeyIDOf(&leaked.PublicKey)
	require.NoError(t, err)
	_, agent := agentPackage(t, "1.0.0", 1, l.signingKey(t, "agent/k2.pem"))
	service := l.start(t, serving{rules: double, byHand: true})
	i := newImporter(service.client)
	i.store(t, agent)
	ids := map[string]string{} // Mã lần nhập theo phiên bản.
	signedBy := []struct {
		version string            // Phiên bản, tăng dần vì kho không nhận bản cũ hơn.
		key     *ecdsa.PrivateKey // Khoá duy nhất đã ký gói.
		id      string            // Mã khoá đó.
	}{{"3.0.0", kept, keptID.String()}, {"3.1.0", leaked, leakedID.String()}, {"3.2.0", leaked, leakedID.String()}, {"3.3.0", kept, keptID.String()}}
	for _, p := range signedBy {
		ids[p.version] = i.store(t, rulePackage(t, p.version, rulesJSON(t, 1, p.version, 4)).sign(t, p.key)).GetPackageId()
		double.answers(p.version, needed)
	}
	require.NoError(t, os.RemoveAll(l.at("rules/windows-co-ban/3.0.0")))

	service.stop()
	l.revoke(t, "rules/k2.pem")
	service = l.start(t, serving{rules: double, byHand: true})
	l.startRemoving(t, ids["3.2.0"]) // Đóng vai việc xoá đang chờ trả lời, của gói đã bị khoá.
	delete(double.listed, "3.2.0")   // Chưa có câu trả lời nên gói đứng nguyên ở "Đang xoá" và vẫn nằm trong danh sách.
	service.report(t)
	require.Equal(t, []string{"missing", "locked", "removing/locked", "available"},
		[]string{l.rowState(t, ids["3.0.0"]), l.rowState(t, ids["3.1.0"]), l.rowState(t, ids["3.2.0"]), l.rowState(t, ids["3.3.0"])})
	sent := double.lastReport(t)
	require.Equal(t, []string{keptID.String()}, sent.GetTrustedKeyIds())
	require.Len(t, sent.GetPackages(), len(signedBy))
	for n, p := range sent.GetPackages() {
		require.Equal(t, signedBy[n].version, p.GetVersion())
		require.Equal(t, ids[p.GetVersion()], p.GetPackageId())
		require.Equal(t, []string{signedBy[n].id}, p.GetKeyIds())
	}
	require.Equal(t, []string{"3.3.0"}, double.versions())

	service.stop()
	l.revoke(t, "rules/k1.pem")
	service = l.start(t, serving{rules: double, byHand: true})
	before := len(double.reports)
	service.report(t)
	require.Len(t, double.reports, before+1)
	require.Empty(t, double.lastReport(t).GetTrustedKeyIds())
	require.Len(t, double.lastReport(t).GetPackages(), len(signedBy))
	require.Equal(t, []string{"3.3.0"}, double.versions(), "không gửi thêm nội dung gói nào")
}

// TestRemovedRuleKeyBlocksWaitingPackages (06.20 mục 8.3, 06.16 mục 21.4 và 22): khoá ký gói luật bị lộ. Người vận hành xoá
// tệp khoá rồi khởi động lại Update Service. Gói đang chờ xem trước, ký bằng khoá đó, không áp dụng được nữa, kể cả bằng
// mã xem trước lấy từ trước lúc gỡ; gói mà Detection engine chưa kịp nhận thì không bao giờ được gửi. Gỡ nốt khoá cuối
// cùng thì danh sách khoá rỗng vẫn tới nơi và chặn các gói còn lại. Đặt lại khoá là áp dụng được như cũ.
func TestRemovedRuleKeyBlocksWaitingPackages(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newEngineHost(t)
	leaked, last := l.signingKey(t, "rules/lo.pem"), l.signingKey(t, "rules/cuoi.pem")
	how := serving{rules: host.store(t), byHand: true}
	service := l.start(t, how)
	i, who := newImporter(service.client), actor(auth.RoleAdministrator)
	// Ba tên gói khác nhau, để không gói nào bị chặn chỉ vì có bản mới hơn.
	add := func(name string, key *ecdsa.PrivateKey) string {
		d := rulePackage(t, "3.0.0", rulesJSON(t, 2, name, 4))
		d.manifest.Name = name
		return i.store(t, d.sign(t, key)).GetPackageId()
	}
	waiting, other := add("ky-khoa-lo", leaked), add("ky-khoa-cuoi", last)
	service.report(t)
	late := add("chua-kip-giao", leaked) // Vào kho sau lượt báo, nên Detection engine chưa biết.

	console := host.console(t)
	look := func(id string) *dev1.PreviewRulePackageResponse {
		got, err := console.PreviewRulePackage(t.Context(), &dev1.PreviewRulePackageRequest{Actor: who, PackageId: id})
		require.NoError(t, err)
		return got
	}
	refused := func(id, token string) {
		t.Helper()
		_, err := console.ApplyRulePackage(t.Context(), &dev1.ApplyRulePackageRequest{Actor: who, PackageId: id, PreviewToken: token})
		require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
		require.Equal(t, engine.RulePackageKeyRemovedReason, rpcerr.Reason(err))
	}
	// restart chạy lại Update Service sau khi thư mục khoá đổi, rồi báo một lượt.
	restart := func() {
		service.stop()
		service = l.start(t, how)
		i.client = service.client
		service.report(t)
	}
	tokens := map[string]string{waiting: look(waiting).GetPreviewToken(), other: look(other).GetPreviewToken()}
	require.Equal(t, dev1.RulePackageBlock_RULE_PACKAGE_BLOCK_UNSPECIFIED, look(waiting).GetPackage().GetBlocked())

	l.revoke(t, "rules/lo.pem")
	restart()
	require.Equal(t, "locked", l.rowState(t, waiting))
	require.Equal(t, dev1.RulePackageBlock_RULE_PACKAGE_BLOCK_KEY_REMOVED, look(waiting).GetPackage().GetBlocked())
	refused(waiting, tokens[waiting])
	refused(waiting, look(waiting).GetPreviewToken())
	require.Equal(t, dev1.RulePackageBlock_RULE_PACKAGE_BLOCK_UNSPECIFIED, look(other).GetPackage().GetBlocked(), "gói ký bằng khoá còn tin không bị ảnh hưởng")
	_, err := console.PreviewRulePackage(t.Context(), &dev1.PreviewRulePackageRequest{Actor: who, PackageId: late})
	require.Equal(t, codes.NotFound, status.Code(err), "nội dung gói bị khoá không được gửi đi")

	l.revoke(t, "rules/cuoi.pem")
	restart()
	require.Empty(t, service.importer.TrustedRuleKeys())
	refused(other, tokens[other])
	var rules int
	require.NoError(t, host.admin.QueryRowContext(t.Context(), `SELECT count(*) FROM rule`).Scan(&rules))
	require.Zero(t, rules, "chưa lần từ chối nào ghi luật")

	l.trust(t, "rules/lo.pem", "rules/cuoi.pem")
	restart()
	for _, id := range []string{waiting, other, late} {
		require.Equal(t, "available", l.rowState(t, id))
		host.apply(t, id)
	}
}

// TestNothingIsReportedWithoutASweep (06.20 mục 8.4): soát kho hỏng thì không gửi gì, vì danh sách có thể gồm gói đã mất tệp.
func TestNothingIsReportedWithoutASweep(t *testing.T) {
	t.Parallel()
	l, double := newLab(t), &engineDouble{}
	key := l.signingKey(t, "rules/k1.pem")
	service := l.start(t, serving{rules: double, byHand: true})
	i := newImporter(service.client)
	i.store(t, rulePackage(t, "3.0.0", rulesJSON(t, 1, "", 4)).sign(t, key))
	// Lượt soát đọc cả hai bảng, còn lượt báo chỉ đọc bảng package: mất bảng kia thì chỉ lượt soát hỏng.
	rename := func(from, to string) {
		_, err := l.admin.ExecContext(t.Context(), "ALTER TABLE "+from+" RENAME TO "+to)
		require.NoError(t, err)
	}
	rename("package_upload", "cat_di")
	require.ErrorContains(t, service.rules.Report(t.Context(), service.importer), "soát kho trước khi báo")
	require.Empty(t, double.reports)
	rename("cat_di", "package_upload")
	service.report(t)
	require.Len(t, double.lastReport(t).GetPackages(), 1)
}

// TestPageWarnsWhenRuleReportIsOverdue (06.20 mục 8.4): quá 5 phút chưa báo được cho Detection engine thì trang cảnh báo kèm
// giờ của lần báo được gần nhất, và số đo tuổi tăng theo. Báo được thì hết. Tiến trình vừa khởi động mà chưa báo được lần
// nào cũng được tính 5 phút.
func TestPageWarnsWhenRuleReportIsOverdue(t *testing.T) {
	t.Parallel()
	l, host, hands := newLab(t), newEngineHost(t), newClock()
	page := func(t *testing.T, r *running) *updatev1.ListPackagesResponse {
		t.Helper()
		got, err := r.client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: actor(auth.RoleReadOnly)})
		require.NoError(t, err)
		return got
	}
	service := l.start(t, serving{now: hands.now, rules: host.store(t), byHand: true})
	require.False(t, page(t, service).GetRulesOverdue())
	require.Nil(t, page(t, service).GetRulesSyncedAt(), "chưa lần nào")
	hands.add(5*time.Minute + time.Second)
	require.True(t, page(t, service).GetRulesOverdue())

	service.report(t)
	synced := hands.now()
	require.False(t, page(t, service).GetRulesOverdue())
	require.WithinDuration(t, synced, page(t, service).GetRulesSyncedAt().AsTime(), time.Millisecond)
	require.Zero(t, service.syncAge(t, "detection_engine"))

	host.stop()
	for range 2 { // Lượt nào cũng hỏng sau đúng hạn 5 giây: mốc không được nhích.
		hands.add(3 * time.Minute)
		require.Error(t, service.rules.Report(t.Context(), service.importer))
	}
	require.True(t, page(t, service).GetRulesOverdue())
	require.WithinDuration(t, synced, page(t, service).GetRulesSyncedAt().AsTime(), time.Millisecond)
	require.InDelta(t, 360, service.syncAge(t, "detection_engine"), 1)
	host.start(t)
	service.report(t)
	require.False(t, page(t, service).GetRulesOverdue())
}

// TestTwentyFullyRejectedPackages (06.20 mục 15, ca 22b): 20 gói đều bị từ chối với 2.000 luật sai mỗi gói. Trang vẫn mở
// được và ghi đủ tổng số luật sai, còn danh sách chỉ giữ các lỗi đầu tiên.
func TestTwentyFullyRejectedPackages(t *testing.T) {
	t.Parallel()
	const packages, broken = 20, 2000
	l, host := newLab(t), newEngineHost(t)
	key := l.signingKey(t, "rules/k1.pem")
	service := l.start(t, serving{rules: host.store(t), byHand: true})
	i := newImporter(service.client)
	content := rulesJSON(t, broken, strings.Repeat("ệ", 100), 9)
	for n := range packages {
		d := rulePackage(t, fmt.Sprintf("3.%d.0", n), content)
		d.manifest.Name = fmt.Sprintf("goi-%d", n) // Kho giữ tối đa 5 phiên bản của một tên, và 20 tên.
		i.store(t, d.sign(t, key))
	}
	// Lượt này kiểm 40.000 luật: khoảng 11 giây khi chạy một mình với -race, lâu hơn nhiều khi máy bận, nên không dùng
	// waitLimit của report. Mỗi lời gọi vẫn có hạn riêng như chạy thật.
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	require.NoError(t, service.rules.Report(ctx, service.importer))
	got := i.livePackages(t)
	require.Len(t, got, packages)
	for _, p := range got {
		require.Equal(t, updatev1.RulePackageReview_RULE_PACKAGE_REVIEW_REJECTED, p.GetRuleReview(), p.GetVersion())
		require.EqualValues(t, broken, p.GetRuleProblemCount(), p.GetVersion())
		require.NotEmpty(t, p.GetRuleProblems())
		require.LessOrEqual(t, len(p.GetRuleProblems()), 100)
	}
	service.report(t) // Lượt sau mang đủ 20 danh sách lỗi trong một câu trả lời.
	require.Len(t, i.livePackages(t), packages)
}

// TestAdministratorAppliesARulePackageInTheBrowser đi trọn đường của gói luật qua HTTPS, với Identity & Access, Update
// Service và Detection engine thật (06.16 mục 28, ca G15 và G16): nhập ở trang Gói cập nhật, mọi vai trò xem trước được,
// chỉ Administrator có phạm vi toàn bộ nhóm áp dụng và gỡ được, và mỗi lần từ chối đều có kiểm toán.
func TestAdministratorAppliesARulePackageInTheBrowser(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newEngineHost(t)
	key := l.signingKey(t, "rules/k1.pem")
	service := l.start(t, serving{rules: host.store(t)})
	i := newImporter(service.client)
	c := startConsole(t, service.client, apigateway.WithRulePackages(host.gateway(t)))
	admin := c.login(t, "primary", "permanent-password")
	limited := c.createUser(t, admin, "mot-nhom", auth.RoleAdministrator)
	_, err := c.iam.ExecContext(t.Context(), `INSERT INTO iam_user_group_scope (user_id, group_id)
		SELECT id, gen_random_uuid() FROM iam_users WHERE username = 'mot-nhom'`)
	require.NoError(t, err)
	readers := map[string]account{"phan-tich": c.createUser(t, admin, "phan-tich", auth.RoleSOCAnalyst), "chi-xem": c.createUser(t, admin, "chi-xem", auth.RoleReadOnly)}

	id := i.store(t, rulePackage(t, "3.0.0", rulesJSON(t, 3, "", 4)).sign(t, key)).GetPackageId()
	l.requireReview(t, i, "3.0.0", contract.ReviewPending)
	preview := func(t *testing.T, who account) string {
		t.Helper()
		out := c.call(t, who, http.MethodGet, "/rule-packages/"+id+"/preview", "")
		require.Equal(t, http.StatusOK, out.status, out.body)
		var body struct {
			Token   string            `json:"preview_token"` // Mã phải gửi lại khi áp dụng.
			Changes []json.RawMessage `json:"changes"`       // Ba luật mới.
		}
		require.NoError(t, json.Unmarshal([]byte(out.body), &body))
		require.Len(t, body.Changes, 3)
		return `{"preview_token":"` + body.Token + `"}`
	}
	apply := "/rule-packages/" + id + "/apply"
	for name, who := range readers {
		require.Contains(t, c.call(t, who, http.MethodGet, "/rule-packages", "").body, `"state":"pending"`)
		c.call(t, who, http.MethodPost, apply, preview(t, who)).requireCode(t, http.StatusForbidden, auth.Forbidden)
		require.Equal(t, 1, c.denials(t, name), "Identity & Access ghi lần thiếu quyền")
	}
	c.call(t, limited, http.MethodPost, apply, preview(t, limited)).requireCode(t, http.StatusForbidden, auth.Forbidden)
	require.Zero(t, c.denials(t, "mot-nhom"), "đủ quyền, chỉ thiếu phạm vi: Detection engine ghi")
	var refused int
	require.NoError(t, host.admin.QueryRowContext(t.Context(), `SELECT count(*) FROM audit_events WHERE action = 'rule_package.apply' AND outcome = 'failure'
		AND reason_code = 'forbidden' AND object_id = $1`, id).Scan(&refused))
	require.Equal(t, 1, refused)

	seen := preview(t, admin)
	forged := admin
	forged.csrf = "sai"
	c.call(t, forged, http.MethodPost, apply, seen).requireCode(t, http.StatusForbidden, auth.CSRFInvalid)
	c.call(t, admin, http.MethodPost, apply, `{"preview_token":"`+strings.Repeat("0", 64)+`"}`).requireCode(t, http.StatusConflict, engine.RulePackagePreviewStaleReason)
	require.Equal(t, map[string]dev1.RulePackageState{"3.0.0": pending}, host.states(t), "chưa lần từ chối nào đổi gì")

	done := c.call(t, admin, http.MethodPost, apply, seen)
	require.Equal(t, http.StatusOK, done.status, done.body)
	require.Contains(t, done.body, `"state":"applied"`)
	require.Contains(t, done.body, `"applied_by_name":"primary"`)
	c.call(t, admin, http.MethodPost, apply, seen).requireCode(t, http.StatusConflict, engine.RulePackageChangedReason)
	c.call(t, admin, http.MethodGet, "/rule-packages/"+uuid.NewString()+"/preview", "").requireCode(t, http.StatusNotFound, engine.RulePackageNotFoundReason)

	service.rules.Wake() // Trang Gói cập nhật thấy "Đang dùng" ở lượt báo kế tiếp.
	l.requireReview(t, i, "3.0.0", contract.ReviewApplied)
	require.Contains(t, c.call(t, readers["chi-xem"], http.MethodGet, "/packages", "").body, `"rule_review":"applied"`)

	// Gỡ cũng là tuyến ghi của packages.write: cùng cửa với áp dụng, và ba luật đang chạy bị tạm dừng.
	remove, state := "/rule-packages/"+id+"/remove", `{"expected_state":"applied"}`
	for name, who := range readers {
		c.call(t, who, http.MethodPost, remove, state).requireCode(t, http.StatusForbidden, auth.Forbidden)
		require.Equal(t, 2, c.denials(t, name), "Identity & Access ghi lần thiếu quyền")
	}
	c.call(t, limited, http.MethodPost, remove, state).requireCode(t, http.StatusForbidden, auth.Forbidden)
	c.call(t, forged, http.MethodPost, remove, state).requireCode(t, http.StatusForbidden, auth.CSRFInvalid)
	c.call(t, admin, http.MethodPost, remove, `{"expected_state":"pending"}`).requireCode(t, http.StatusConflict, engine.RulePackageChangedReason)
	gone := c.call(t, admin, http.MethodPost, remove, state)
	require.Equal(t, http.StatusOK, gone.status, gone.body)
	require.JSONEq(t, `{"paused":3}`, gone.body)
	require.JSONEq(t, `{"packages":[]}`, c.call(t, admin, http.MethodGet, "/rule-packages", "").body)

	host.stop()
	out := c.call(t, admin, http.MethodGet, "/rule-packages", "")
	require.Equal(t, http.StatusServiceUnavailable, out.status, out.body)
	require.Equal(t, http.StatusOK, c.call(t, admin, http.MethodGet, "/packages", "").status, "trang Gói cập nhật không cần Detection engine")
}

// TestWaitingPackageAppliesWithoutOtherServices là phần "một bên dừng" của ca G16 (06.16 mục 26 và 28). Gói đã tới Detection
// engine thì không cần Update Service nữa. Identity & Access dừng thì không ai qua được cửa kiểm quyền, và gói không
// đổi. Bài này không có Redpanda nào, nên bản sao kiểm toán phải nằm chờ trong database mà không làm hỏng việc áp dụng.
func TestWaitingPackageAppliesWithoutOtherServices(t *testing.T) {
	t.Parallel()
	l, host := newLab(t), newEngineHost(t)
	key := l.signingKey(t, "rules/k1.pem")
	service := l.start(t, serving{rules: host.store(t)})
	i := newImporter(service.client)
	c := startConsole(t, service.client, apigateway.WithRulePackages(host.gateway(t)))
	admin := c.login(t, "primary", "permanent-password")
	id := i.store(t, rulePackage(t, "3.0.0", rulesJSON(t, 3, "", 4)).sign(t, key)).GetPackageId()
	l.requireReview(t, i, "3.0.0", contract.ReviewPending)
	service.stop()

	preview, apply := "/rule-packages/"+id+"/preview", "/rule-packages/"+id+"/apply"
	seen := c.call(t, admin, http.MethodGet, preview, "")
	require.Equal(t, http.StatusOK, seen.status, "xem trước không cần Update Service: %s", seen.body)
	var body struct {
		Token string `json:"preview_token"` // Mã phải gửi lại khi áp dụng.
	}
	require.NoError(t, json.Unmarshal([]byte(seen.body), &body))
	request := `{"preview_token":"` + body.Token + `"}`

	c.stopIAM()
	c.call(t, admin, http.MethodGet, preview, "").requireCode(t, http.StatusServiceUnavailable, auth.Unavailable)
	c.call(t, admin, http.MethodPost, apply, request).requireCode(t, http.StatusServiceUnavailable, auth.Unavailable)
	require.Equal(t, map[string]dev1.RulePackageState{"3.0.0": pending}, host.states(t), "chưa kiểm được quyền thì không được đổi gì")
	c.runIAM()
	// gRPC chờ một nhịp rồi mới nối lại, nên những lần gọi đầu có thể vẫn bị từ chối.
	require.True(t, l.eventually(t, func() bool { return c.call(t, admin, http.MethodGet, preview, "").status == http.StatusOK }))

	done := c.call(t, admin, http.MethodPost, apply, request)
	require.Equal(t, http.StatusOK, done.status, done.body)
	require.Equal(t, map[string]dev1.RulePackageState{"3.0.0": applied}, host.states(t))
	var recorded, waiting int
	require.NoError(t, host.admin.QueryRowContext(t.Context(), `SELECT count(*), count(o.audit_id) FROM audit_events e LEFT JOIN audit_outbox o ON o.audit_id = e.id
		WHERE e.action = 'rule_package.apply' AND e.outcome = 'success' AND e.object_id = $1`, id).Scan(&recorded, &waiting))
	require.Equal(t, 1, recorded)
	require.Equal(t, 1, waiting, "bản sao kiểm toán chờ Redpanda trong database")
}
