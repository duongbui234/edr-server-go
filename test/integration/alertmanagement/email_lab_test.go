package alertmanagement_test

import (
	"context"
	"encoding/hex"
	"net"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// Môi trường của các test quy tắc email: kho có đồng hồ tiêm được, cổng gRPC quy tắc và một Integration Service giả
// nghe qua mTLS thật (06.19 mục 26).

// testClock là đồng hồ của service trong test: giờ thật cộng một độ lệch test tự tua. Giờ thật vẫn chạy nên việc giãn
// và thử lại vẫn tiến.
type testClock struct{ offset atomic.Int64 }

func (c *testClock) Now() time.Time          { return time.Now().Add(time.Duration(c.offset.Load())) }
func (c *testClock) Advance(d time.Duration) { c.offset.Add(int64(d)) }

// mailLab là lab cộng phần email.
type mailLab struct {
	*lab
	clock  *testClock                      // Đồng hồ của store.
	rules  alertsv1.EmailRuleServiceClient // Cổng quản trị quy tắc, qua mTLS như API Gateway.
	sender *fakeSender                     // Integration Service giả.
}

// newMailLab dựng kho, cổng gRPC và bên nhận giả cho test hiện tại. Vòng giao chỉ chạy khi test gọi startDelivery.
// options thêm vào cấu hình của kho, ví dụ Agent Management giả.
func newMailLab(t *testing.T, options ...alertmanagement.StoreOption) *mailLab {
	t.Helper()
	l := newLab(t)
	m := &mailLab{lab: l, clock: &testClock{}, sender: newFakeSender()}
	l.metrics = prometheus.NewRegistry() // newLab đã đăng ký vào registry cũ; kho mới cần registry riêng.
	l.store = alertmanagement.NewStore(l.runtime, audit.New(alertmanagement.Name, logger(t), l.metrics), append(options,
		alertmanagement.WithClock(m.clock.Now), alertmanagement.WithLogger(logger(t)), alertmanagement.WithMetrics(l.metrics))...)
	m.rules = alertsv1.NewEmailRuleServiceClient(l.conn(t))
	return m
}

// startDelivery chạy vòng giao tới bên nhận giả, với nhịp ngắn. Trả hàm dừng; test xong thì tự dừng.
func (l *mailLab) startDelivery(t *testing.T) (stop func()) {
	t.Helper()
	return l.runDelivery(t, alertmanagement.DeliveryOptions{Client: l.sender.serve(t)})
}

// runDelivery chạy vòng giao với cấu hình o, điền nhịp ngắn và logger của test.
func (l *mailLab) runDelivery(t *testing.T, o alertmanagement.DeliveryOptions) (stop func()) {
	t.Helper()
	o.Log, o.Settle, o.Tick = logger(t), 10*time.Millisecond, 10*time.Millisecond
	delivery := alertmanagement.NewDelivery(l.store, o)
	ctx, cancel := context.WithCancel(context.Background()) // Không dùng t.Context(): nó bị huỷ trước Cleanup.
	done := make(chan struct{})
	go func() { defer close(done); delivery.Run(ctx) }()
	stop = sync.OnceFunc(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(waitLimit):
			t.Error("vòng giao không dừng")
		}
	})
	t.Cleanup(stop)
	return stop
}

// adminActor là Administrator có toàn bộ nhóm, người duy nhất quản trị được quy tắc.
func adminActor() *am.AdminActor {
	return &am.AdminActor{UserId: uuid.NewString(), Role: auth.RoleAdministrator, Ip: "192.0.2.7", AllGroups: true}
}

// spec trả nội dung quy tắc hợp lệ: từ mức Trung bình, mọi nguồn, một người nhận. edit sửa phần cần thử.
func spec(edit func(*alertsv1.EmailRuleSpec)) *alertsv1.EmailRuleSpec {
	s := &alertsv1.EmailRuleSpec{
		Name: "Quy tắc " + uuid.NewString()[:8], MinSeverity: alertcontract.SeverityMedium,
		Sources: []string{"rule", "ioc", "endpoint", "system"}, Recipients: []string{"soc@example.com"},
		DigestMinutes: 1, Enabled: true,
	}
	if edit != nil {
		edit(s)
	}
	return s
}

// rule tạo một quy tắc qua cổng gRPC và trả nó.
func (l *mailLab) rule(t *testing.T, edit func(*alertsv1.EmailRuleSpec)) *alertsv1.EmailRule {
	t.Helper()
	res, err := l.rules.CreateEmailRule(t.Context(), &alertsv1.CreateEmailRuleRequest{Actor: adminActor(), RequestId: uuid.NewString(), Spec: spec(edit)})
	require.NoError(t, err)
	return res.GetRule()
}

// update sửa quy tắc bằng nội dung mới và trả bản đã lưu.
func (l *mailLab) update(t *testing.T, rule *alertsv1.EmailRule, edit func(*alertsv1.EmailRuleSpec)) *alertsv1.EmailRule {
	t.Helper()
	next := proto.Clone(rule.GetSpec()).(*alertsv1.EmailRuleSpec)
	edit(next)
	res, err := l.rules.UpdateEmailRule(t.Context(), &alertsv1.UpdateEmailRuleRequest{
		Actor: adminActor(), RequestId: uuid.NewString(), RuleId: rule.GetRuleId(), Revision: rule.GetRevision(), Spec: next,
	})
	require.NoError(t, err)
	return res.GetRule()
}

// list trả trang Quy tắc email.
func (l *mailLab) list(t *testing.T) *alertsv1.ListEmailRulesResponse {
	t.Helper()
	res, err := l.rules.ListEmailRules(t.Context(), &alertsv1.ListEmailRulesRequest{Actor: adminActor()})
	require.NoError(t, err)
	return res
}

// message là newMessage với giờ tạo theo đồng hồ của test, để bản tin không bị coi là quá cũ.
func (l *mailLab) message(t *testing.T, n int, edit func(*alertcontract.Message)) alertcontract.Message {
	t.Helper()
	return newMessage(t, n, func(m *alertcontract.Message) {
		m.CreatedAt = l.clock.Now()
		if edit != nil {
			edit(m)
		}
	})
}

// matches trả số dòng khớp thoả điều kiện SQL where ("true" là mọi dòng).
func (l *mailLab) matches(t *testing.T, where string) int64 {
	t.Helper()
	return l.number(t, "SELECT count(*) FROM email_match WHERE "+where)
}

// metric trả giá trị của một số đo của store, cộng mọi chuỗi có đủ nhãn cho trước ("tên=giá trị").
func (l *mailLab) metric(t *testing.T, name string, labels ...string) int {
	t.Helper()
	return (&consumer{metrics: l.metrics}).count(t, name, labels...)
}

// systemAlerts trả số bản tin đã gộp vào cảnh báo hệ thống có tiêu đề title.
func (l *mailLab) systemAlerts(t *testing.T, title string) int64 {
	t.Helper()
	return l.number(t, "SELECT coalesce(sum(message_count), 0) FROM alert WHERE source = 'system' AND title = $1", title)
}

// Tiêu đề ba cảnh báo hệ thống của phần email.
const (
	unreachableTitle = "Không liên lạc được Integration Service"
	rejectedTitle    = "Có cảnh báo không chuyển đi gửi email được"
	groupSyncTitle   = "Không đồng bộ được cây nhóm cho quy tắc email"
)

// fakeSender là Integration Service giả: nhận và nhớ mọi thứ như bên thật (ghi đè theo khoá), trả lỗi theo respond.
type fakeSender struct {
	integrationv1.UnimplementedEmailDeliveryServiceServer

	mu         sync.Mutex
	respond    func(*integrationv1.DeliverEmailMatchesRequest) error // nil: nhận mọi lời.
	calls      []*integrationv1.DeliverEmailMatchesRequest           // Mọi lời gọi tới, kể cả lời bị từ chối.
	matches    map[string]*integrationv1.EmailMatch                  // Lần khớp đã nhận gần nhất theo khoá.
	deliveries map[string]int                                        // Số lần nhận mỗi khoá.
	updates    []*integrationv1.EmailMatchUpdate                     // Mọi cập nhật đã nhận.
	rules      map[string]*integrationv1.EmailRuleSnapshot           // Ảnh quy tắc mới nhất theo ID.
	notices    []*integrationv1.EmailRuleNotice                      // Mọi thư báo đã nhận, kể cả nhận lại.
}

func newFakeSender() *fakeSender {
	return &fakeSender{
		matches: map[string]*integrationv1.EmailMatch{}, deliveries: map[string]int{},
		rules: map[string]*integrationv1.EmailRuleSnapshot{},
	}
}

func matchID(rule string, alert []byte) string { return rule + "/" + hex.EncodeToString(alert) }

// DeliverEmailMatches kiểm trần của hợp đồng rồi ghi lại cả lời gọi.
func (f *fakeSender) DeliverEmailMatches(_ context.Context, req *integrationv1.DeliverEmailMatchesRequest) (*integrationv1.DeliverEmailMatchesResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, req)
	known := map[string]bool{}
	for _, r := range req.GetRules() {
		known[r.GetRuleId()] = true
	}
	// Trần và quan hệ mà bên thật kiểm: vi phạm là lỗi của vòng giao.
	if len(req.GetRules()) > 200 || len(req.GetMatches()) > 200 || len(req.GetUpdates()) > 200 || len(req.GetNotices()) > 100 || proto.Size(req) > 3<<20 {
		return nil, status.Error(codes.InvalidArgument, "lời gọi vượt trần")
	}
	for _, m := range req.GetMatches() {
		if !known[m.GetRuleId()] {
			return nil, status.Error(codes.InvalidArgument, "cảnh báo thiếu quy tắc")
		}
	}
	if f.respond != nil {
		if err := f.respond(req); err != nil {
			return nil, err
		}
	}
	for _, r := range req.GetRules() {
		f.rules[r.GetRuleId()] = r
	}
	for _, m := range req.GetMatches() {
		key := matchID(m.GetRuleId(), m.GetAlertId())
		f.matches[key] = m
		f.deliveries[key]++
	}
	f.updates = append(f.updates, req.GetUpdates()...)
	f.notices = append(f.notices, req.GetNotices()...)
	return &integrationv1.DeliverEmailMatchesResponse{}, nil
}

// ReconcileEmailMatches trả các khoá chưa nhận, hoặc nhận rồi nhưng của lần khớp khác.
func (f *fakeSender) ReconcileEmailMatches(_ context.Context, req *integrationv1.ReconcileEmailMatchesRequest) (*integrationv1.ReconcileEmailMatchesResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	res := &integrationv1.ReconcileEmailMatchesResponse{}
	for _, key := range req.GetKeys() {
		have, ok := f.matches[matchID(key.GetRuleId(), key.GetAlertId())]
		if !ok || !have.GetMatchedAt().AsTime().Equal(key.GetMatchedAt().AsTime()) {
			res.Missing = append(res.Missing, key)
		}
	}
	return res, nil
}

// answer đặt cách bên giả trả lời từ lời gọi kế tiếp.
func (f *fakeSender) answer(respond func(*integrationv1.DeliverEmailMatchesRequest) error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.respond = respond
}

// down trả cùng một mã cho mọi lời gọi.
func (f *fakeSender) down(code codes.Code) {
	f.answer(func(*integrationv1.DeliverEmailMatchesRequest) error {
		return status.Error(code, "bên nhận giả đang hỏng")
	})
}

// forget xoá một lần khớp đã nhận, như khi bên nhận mất dữ liệu.
func (f *fakeSender) forget(rule string, alert alertcontract.AlertID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.matches, matchID(rule, alert[:]))
}

// match trả lần khớp đã nhận của cảnh báo thứ n với quy tắc rule, nil khi chưa nhận.
func (f *fakeSender) match(rule *alertsv1.EmailRule, n int) *integrationv1.EmailMatch {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := alertID(n)
	return f.matches[matchID(rule.GetRuleId(), id[:])]
}

// notified trả bản sao các thư báo đã nhận.
func (f *fakeSender) notified() []*integrationv1.EmailRuleNotice {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.notices)
}

// received trả số lần khớp khác khoá đã nhận.
func (f *fakeSender) received() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.matches)
}

// requests trả bản sao danh sách lời gọi đã tới.
func (f *fakeSender) requests() []*integrationv1.DeliverEmailMatchesRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// ruleSnapshot trả ảnh mới nhất của quy tắc bên nhận đang giữ.
func (f *fakeSender) ruleSnapshot(rule *alertsv1.EmailRule) *integrationv1.EmailRuleSnapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.rules[rule.GetRuleId()]
}

// lastUpdate trả cập nhật mới nhất của cảnh báo thứ n, nil khi chưa có.
func (f *fakeSender) lastUpdate(n int) *integrationv1.EmailMatchUpdate {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := alertID(n)
	for _, u := range slices.Backward(f.updates) {
		if string(u.GetAlertId()) == string(id[:]) {
			return u
		}
	}
	return nil
}

// serve mở bên giả qua mTLS như thật: server trình chứng chỉ integration-service và chỉ nhận alert-management; client
// dùng đúng cặp khoá gọi đi mà `ca provision-internal` cấp cho Alert Management.
func (f *fakeSender) serve(t *testing.T) integrationv1.EmailDeliveryServiceClient {
	t.Helper()
	dir, load := internalIdentities(t)
	client := filepath.Join(dir, mtls.AlertManagement, mtls.ClientPairDir)
	caller, err := mtls.Load(filepath.Join(client, "ca.crt"), filepath.Join(client, "tls.crt"), filepath.Join(client, "tls.key"), mtls.AlertManagement)
	require.NoError(t, err)
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer(grpc.Creds(credentials.NewTLS(load(mtls.IntegrationService).ServerTLS(mtls.AlertManagement))))
	integrationv1.RegisterEmailDeliveryServiceServer(server, f)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///integration-service",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(credentials.NewTLS(caller.ClientTLS(mtls.IntegrationService))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return integrationv1.NewEmailDeliveryServiceClient(conn)
}
