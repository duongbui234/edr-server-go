package detectionengine_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// rulesAPI là cổng gRPC của trang Luật trên database của test, dựng bằng đúng
// hàm mà dịch vụ dùng.
type rulesAPI struct {
	client   dev1.DetectionEngineServiceClient // API Gateway, bên gọi duy nhất được phép.
	identity string                            // Thư mục chứng chỉ, để test dựng bên gọi khác.
	address  string                            // Địa chỉ cổng gRPC.
	storeErr error                             // Khác nil: kho sự kiện không trả lời.
	now      func() time.Time                  // Đồng hồ của tiến trình; server chỉ dùng khi kho không trả lời.
	lab      *lab                              // Sổ khớp phía sau, để helper đọc đoạn đang lưu.
}

// serveRules mở cổng gRPC trên l. Đồng hồ kho là l.horizon, nên test chỉnh giờ
// bằng l.safeAt thay vì chờ.
func serveRules(t *testing.T, l *lab) *rulesAPI {
	t.Helper()
	api := &rulesAPI{identity: t.TempDir(), lab: l, now: time.Now}
	require.NoError(t, agentmanagement.ProvisionInternalCA(t.TempDir(), api.identity, time.Now()))
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	api.address = listener.Addr().String()
	horizon := func(context.Context) (eventread.Horizon, error) { return l.horizon, api.storeErr }
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	recorder := audit.New(detectionengine.Name, log, prometheus.NewRegistry())
	now := func() time.Time { return api.now() } // Đọc qua api để test đổi đồng hồ sau khi cổng đã mở.
	server := detectionengine.NewGRPCServer(l.Ledger, horizon, now, api.load(t, mtls.DetectionEngine, mtls.ServerPairDir), recorder, log,
		detectionengine.Timings{
			SourceApply:  prometheus.NewHistogram(prometheus.HistogramOpts{Name: "edr_ioc_source_apply_seconds"}),
			PackageApply: prometheus.NewHistogram(prometheus.HistogramOpts{Name: "edr_detection_rule_package_apply_seconds"}),
		})
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		require.NoError(t, <-served)
	})
	api.client = api.dial(t, mtls.APIGateway)
	return api
}

// load nạp cặp khoá của service; sub là thư mục con của cặp nhận lời gọi.
func (a *rulesAPI) load(t *testing.T, service string, sub ...string) *mtls.Identity {
	t.Helper()
	dir := filepath.Join(append([]string{a.identity, service}, sub...)...)
	identity, err := mtls.Load(filepath.Join(dir, "ca.crt"), filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"), service)
	require.NoError(t, err)
	return identity
}

// dial trả client mang danh tính của service.
func (a *rulesAPI) dial(t *testing.T, service string) dev1.DetectionEngineServiceClient {
	t.Helper()
	conn, err := a.load(t, service).Dial(a.address, mtls.DetectionEngine)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	return dev1.NewDetectionEngineServiceClient(conn)
}

// actor là người dùng đã qua Check mà API Gateway gửi kèm.
func actor() *am.AdminActor {
	return &am.AdminActor{UserId: uuid.NewString(), Role: "read_only", Ip: "192.0.2.7", AllGroups: true} // Xem mọi nhóm, như tài khoản ở bản 01/04.
}

// list gọi ListRules và trả các luật theo tên hiện ở danh sách.
func (a *rulesAPI) list(t *testing.T) []*dev1.Rule {
	t.Helper()
	resp, err := a.client.ListRules(t.Context(), &dev1.ListRulesRequest{Actor: actor()})
	require.NoError(t, err)
	return resp.GetRules()
}

// TestListRulesShowsEveryRuleWithItsContent: trang Luật hiện cả luật mẫu lẫn
// luật hệ thống, sắp theo tên, đủ truy vấn, phiên bản, cách gộp và mức độ.
func TestListRulesShowsEveryRuleWithItsContent(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	soc := l.rule(t, spec{fields: []string{"src_endpoint.ip"}, severity: 4, cooldown: 600, groupLen: 7200})
	// Luật hệ thống không quét kho: không truy vấn, không việc quét.
	system := uuid.New()
	l.exec(t, `INSERT INTO rule (rule_id, source, name, mode, version) VALUES ($1, 'system', 'Tình trạng phát hiện', 'alert', 1)`, system)
	l.exec(t, `INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, group_seconds,
		cooldown_seconds, severity_id, risk_score, description, created_by) VALUES ($1, 1, 'none', '', 1, 0, 'event', 86400, 300, 3, 40, '', 'system')`, system)
	// Luật đã xoá không còn trong danh sách.
	deleted := l.rule(t, spec{})
	l.exec(t, `UPDATE rule SET deleted_at = now() WHERE rule_id = $1`, deleted)

	rules := serveRules(t, l).list(t)
	require.Len(t, rules, 2)
	got := rules[0]
	require.Equal(t, soc.String(), got.GetRuleId(), "sắp theo tên: \"Dò mật khẩu\" đứng trước")
	require.Equal(t, "soc", got.GetSource())
	require.Equal(t, dev1.RuleMode_RULE_MODE_ALERT, got.GetMode())
	require.Equal(t, uint32(1), got.GetVersion())
	require.Equal(t, int64(1), got.GetChangeSeq())
	content := got.GetContent()
	require.Equal(t, "Dò mật khẩu", content.GetName())
	require.Equal(t, "class_uid=3002", content.GetQuery())
	require.Equal(t, "Xem IP nguồn.", content.GetDescription())
	require.Equal(t, uint32(1), content.GetEverySeconds())
	require.Zero(t, content.GetWindowSeconds())
	require.False(t, content.GetAlertPerEvent())
	require.Equal(t, []string{"src_endpoint.ip"}, content.GetEntityFields())
	require.Equal(t, uint32(7200), content.GetGroupSeconds())
	require.Equal(t, uint32(600), content.GetCooldownSeconds())
	require.Equal(t, uint32(4), content.GetSeverityId())
	require.Equal(t, uint32(60), content.GetRiskScore())
	require.Equal(t, []string{"T1110"}, content.GetAttack())
	require.Equal(t, system.String(), rules[1].GetRuleId())
	require.Equal(t, "system", rules[1].GetSource())
	require.Empty(t, rules[1].GetContent().GetQuery())
	require.Nil(t, rules[1].GetHealth(), "luật không quét kho không có tình trạng chạy")
}

// quietDay trả các trần với ngày phát hiện bắt đầu cách giờ hiện tại 12 giờ, để
// số đếm trong ngày của test không bị chia đôi khi test chạy đúng lúc đổi ngày.
func quietDay() ledger.Options {
	opts := limits
	opts.GroupStart = time.Duration(time.Now().UTC().Add(12*time.Hour).Hour()) * time.Hour
	return opts
}

// only trả luật duy nhất của danh sách.
func (a *rulesAPI) only(t *testing.T) *dev1.Rule {
	t.Helper()
	rules := a.list(t)
	require.Len(t, rules, 1)
	return rules[0]
}

// TestListRulesShowsHowARuleIsRunning: trang Luật phải tách luật chạy tốt, chậm
// lịch và đang lỗi, và không báo chậm cho luật người dùng đã tạm dừng.
func TestListRulesShowsHowARuleIsRunning(t *testing.T) {
	t.Parallel()

	t.Run("chạy tốt", func(t *testing.T) {
		t.Parallel()
		l := newLab(t, quietDay())
		l.rule(t, spec{every: 60})
		l.step(t, ledger.Filters, hits("192.0.2.10", 0, 3)...)
		// Mốc nằm sau đồng hồ kho đúng một chu kỳ cộng 60 giây: còn trong hạn.
		l.safeAt(l.live(t, uuid.MustParse(serveRules(t, l).only(t).GetRuleId())).From.Add(2 * time.Minute))
		got := serveRules(t, l).only(t)
		require.Equal(t, uint64(3), got.GetMatchesToday())
		health := got.GetHealth()
		require.False(t, health.GetBehind())
		require.Zero(t, health.GetFailures())
		require.Empty(t, health.GetLastError())
		require.Zero(t, health.GetOpenGaps())
		require.NotNil(t, health.GetLastOkAt())
		require.True(t, health.GetScannedTo().AsTime().After(mark))
	})

	t.Run("chậm lịch", func(t *testing.T) {
		t.Parallel()
		l := newLab(t, limits)
		l.rule(t, spec{every: 60})
		api := serveRules(t, l)
		l.safeAt(mark.Add(2 * time.Minute)) // Đúng một chu kỳ cộng 60 giây sau mốc.
		require.False(t, api.only(t).GetHealth().GetBehind())
		require.Nil(t, api.only(t).GetHealth().GetLastOkAt(), "luật chưa chạy lần nào")
		l.safeAt(mark.Add(2*time.Minute + time.Second))
		require.True(t, api.only(t).GetHealth().GetBehind())
	})

	t.Run("kho không trả lời thì so với giờ của dịch vụ", func(t *testing.T) {
		t.Parallel()
		l := newLab(t, limits)
		l.rule(t, spec{})
		l.exec(t, `UPDATE scan_task SET scan_from = clock_timestamp() - interval '1 hour'`)
		api := serveRules(t, l)
		api.storeErr = errors.New("kho đang dừng")
		require.True(t, api.only(t).GetHealth().GetBehind())
	})

	t.Run("giờ của dịch vụ là đồng hồ được tiêm vào", func(t *testing.T) {
		t.Parallel()
		l := newLab(t, limits)
		l.rule(t, spec{every: 60})
		api := serveRules(t, l)
		api.storeErr = errors.New("kho đang dừng")
		api.now = func() time.Time { return mark.Add(2 * time.Minute) } // Đúng một chu kỳ cộng 60 giây sau mốc.
		require.False(t, api.only(t).GetHealth().GetBehind())
		api.now = func() time.Time { return mark.Add(2*time.Minute + time.Second) }
		require.True(t, api.only(t).GetHealth().GetBehind())
	})

	t.Run("đang lỗi và có khoảng trống", func(t *testing.T) {
		t.Parallel()
		l := newLab(t, limits)
		id := l.rule(t, spec{})
		lot := l.claim(t, ledger.Filters)
		require.NoError(t, l.Fail(t.Context(), lot, l.slice(t, lot), broken))
		for _, state := range []string{"waiting", "active", "done", "skipped"} {
			l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to) VALUES ($1, $2, 'gap', 'failed', $3, $4, $4)`,
				uuid.New(), id, state, mark)
		}
		health := serveRules(t, l).only(t).GetHealth()
		require.Equal(t, uint32(1), health.GetFailures())
		require.Equal(t, "CLICKHOUSE_53", health.GetLastError())
		require.Equal(t, uint32(2), health.GetOpenGaps(), "chỉ khoảng đang chờ và đang quét")
	})

	t.Run("tạm dừng không phải chậm lịch", func(t *testing.T) {
		t.Parallel()
		l := newLab(t, quietDay())
		l.rule(t, spec{})
		l.step(t, ledger.Filters, hits("192.0.2.10", 0, 2)...)
		l.exec(t, `UPDATE rule SET mode = 'paused', resume_mode = 'alert'`)
		l.exec(t, `UPDATE scan_task SET state = 'stopped', scan_from = $1`, mark)
		got := serveRules(t, l).only(t)
		require.Equal(t, dev1.RuleMode_RULE_MODE_PAUSED, got.GetMode())
		require.False(t, got.GetHealth().GetBehind())
		require.Equal(t, uint64(2), got.GetMatchesToday(), "số khớp của chế độ trước khi dừng")
	})

	t.Run("số khớp theo chế độ hiện tại", func(t *testing.T) {
		t.Parallel()
		l := newLab(t, quietDay())
		l.rule(t, spec{mode: "trial"})
		l.step(t, ledger.Filters, hits("192.0.2.10", 0, 2)...)
		api := serveRules(t, l)
		require.Equal(t, uint64(2), api.only(t).GetMatchesToday())
		l.exec(t, `UPDATE rule SET mode = 'alert'`)
		require.Zero(t, api.only(t).GetMatchesToday(), "khớp lúc chạy thử không tính cho chế độ cảnh báo")
	})

	t.Run("nháp không có tình trạng chạy", func(t *testing.T) {
		t.Parallel()
		l := newLab(t, limits)
		l.rule(t, spec{})
		l.exec(t, `UPDATE rule SET mode = 'draft'`)
		got := serveRules(t, l).only(t)
		require.Equal(t, dev1.RuleMode_RULE_MODE_DRAFT, got.GetMode())
		require.Nil(t, got.GetHealth())
		require.Zero(t, got.GetMatchesToday())
	})
}

// TestGetRuleReturnsEveryVersion: mở một luật từ cảnh báo phải thấy cả phiên bản
// đã sinh ra cảnh báo đó, mới nhất trước.
func TestGetRuleReturnsEveryVersion(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	id := l.rule(t, spec{})
	l.exec(t, `INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, group_seconds,
		cooldown_seconds, severity_id, risk_score, description, created_by)
		VALUES ($1, 2, 'pipe', 'class_uid=1007', 5, 0, 'event', 3600, 0, NULL, 90, 'Bản mới.', 'system')`, id)
	l.exec(t, `UPDATE rule SET version = 2, change_seq = 2 WHERE rule_id = $1`, id)
	api := serveRules(t, l)
	get := func(rule string) (*dev1.GetRuleResponse, error) {
		return api.client.GetRule(t.Context(), &dev1.GetRuleRequest{Actor: actor(), RuleId: rule})
	}

	resp, err := get(id.String())
	require.NoError(t, err)
	require.Equal(t, uint32(2), resp.GetRule().GetVersion())
	require.Equal(t, "class_uid=1007", resp.GetRule().GetContent().GetQuery())
	require.Len(t, resp.GetVersions(), 2)
	newest, first := resp.GetVersions()[0], resp.GetVersions()[1]
	require.Equal(t, uint32(2), newest.GetVersion())
	require.True(t, newest.GetContent().GetAlertPerEvent())
	require.Zero(t, newest.GetContent().GetSeverityId(), "mức độ lấy từ sự kiện")
	require.Equal(t, "system", newest.GetCreatedBy())
	require.Equal(t, uint32(1), first.GetVersion())
	require.Equal(t, "class_uid=3002", first.GetContent().GetQuery())
	require.Equal(t, "Xem IP nguồn.", first.GetContent().GetDescription())
	require.Equal(t, "test", first.GetCreatedBy())
	require.NotNil(t, first.GetCreatedAt())

	_, err = get("không phải UUID")
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = get(uuid.NewString())
	require.Equal(t, codes.NotFound, status.Code(err))
	require.Equal(t, "RULE_NOT_FOUND", rpcerr.Reason(err))
	l.exec(t, `UPDATE rule SET deleted_at = now()`)
	_, err = get(id.String())
	require.Equal(t, codes.NotFound, status.Code(err), "luật đã xoá")
}

// TestOnlyAPIGatewayReadsRules: mọi service khác, kể cả chính Detection engine
// với cặp khoá để gọi, bị chặn ngay ở bắt tay; người gọi thiếu danh tính đã xác
// thực bị từ chối dù đi qua API Gateway.
func TestOnlyAPIGatewayReadsRules(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	for _, service := range []string{mtls.AgentGateway, mtls.DetectionEngine} {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		_, err := api.dial(t, service).ListRules(ctx, &dev1.ListRulesRequest{Actor: actor()})
		require.Equal(t, codes.Unavailable, status.Code(err), "%s: %v", service, err)
	}
	for name, who := range map[string]*am.AdminActor{
		"không có actor":   nil,
		"vai trò lạ":       {UserId: uuid.NewString(), Role: "auditor"},
		"thiếu người dùng": {Role: "administrator"},
	} {
		_, err := api.client.ListRules(t.Context(), &dev1.ListRulesRequest{Actor: who})
		require.Equal(t, codes.PermissionDenied, status.Code(err), name)
		_, err = api.client.GetRule(t.Context(), &dev1.GetRuleRequest{Actor: who, RuleId: uuid.NewString()})
		require.Equal(t, codes.PermissionDenied, status.Code(err), name)
	}
}
