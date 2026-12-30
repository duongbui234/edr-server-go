package integrationservice_test

// Vòng kéo nguồn IoC (06.22 mục 38.2, 39.1 tới 39.4, 44.3; ca kiểm ở mục 45): PostgreSQL thật của cả hai service,
// Detection engine thật qua mTLS, server TAXII giả lập qua TLS. Test tự gọi từng lượt (PullOne, Redeliver) và chỉnh
// giờ hẹn trong kho, nên không chờ đồng hồ.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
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
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/iocread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/taxiisim"
)

// detectionTemplate là database Detection engine đã migrate, mỗi test chép ra một bản. provision.sh đã tạo database
// và role; chỉ gói test này mới cần migration, nên chạy lần đầu có bài dùng tới.
const detectionTemplate = "edr_detection_engine"

var detectionMigrated = sync.OnceValue(func() error {
	ctx := context.Background()
	owner, err := postgres.Open(ctx, dsnFor(detectionTemplate, "detection_engine_migration"))
	if err != nil {
		return err
	}
	if err := detectionengine.Migrate(ctx, owner); err != nil {
		_ = owner.Close() // Đã có lỗi migration để trả.
		return err
	}
	return owner.Close() // CREATE DATABASE … TEMPLATE từ chối khi còn ai nối vào bản mẫu.
})

// engine là một Detection engine thật trên database riêng, cùng cách Integration Service gọi nó.
type engine struct {
	t      *testing.T
	admin  *sql.DB                           // Superuser: xem danh sách và giả cảnh khôi phục.
	ledger *ledger.Ledger                    // Sổ khớp phía sau.
	client dev1.DetectionEngineServiceClient // Gọi bằng cặp chứng chỉ của Integration Service.
	certs  string                            // Thư mục CA nội bộ đã cấp chứng chỉ cho server này.
	addr   string                            // Địa chỉ cổng gRPC đang nghe.

	mu      sync.Mutex
	fail    error                   // Khác nil: lời gọi hỏng trước khi tới server.
	lose    bool                    // true: server nhận xong nhưng phản hồi bị mất.
	stalled chan struct{}           // Khác nil: lời gọi báo vào đây rồi treo tới khi bị huỷ.
	headers []*dev1.SourceIocHeader // Phần đầu của mọi lần giao.

	entered  chan struct{}                      // Khác nil: lần giao báo vào đây rồi đợi released.
	released chan struct{}                      // Đóng lại để lần giao đang giữ đi tiếp.
	removals []*dev1.DeleteSourceIocListRequest // Mọi lời gỡ danh sách đã gửi.
}

// newEngine dựng Detection engine: database mới, luật IoC đã seed, cổng gRPC mTLS.
func newEngine(t *testing.T) *engine {
	t.Helper()
	require.NoError(t, detectionMigrated())
	database := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err := serverDB.ExecContext(t.Context(), "CREATE DATABASE "+database+" TEMPLATE "+detectionTemplate+" OWNER detection_engine_migration")
	require.NoError(t, err)
	open := func(role string) *sql.DB {
		db, err := postgres.Open(t.Context(), dsnFor(database, role))
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	e := &engine{t: t, admin: open("postgres")}
	e.ledger = ledger.New(open("detection_engine_runtime"),
		ledger.Options{MaxSlice: 5 * time.Minute, AlertMatches: 1000, DailyMatches: 50000, GroupStart: time.Minute})
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	recorder := audit.New(detectionengine.Name, log, prometheus.NewRegistry())
	_, err = e.ledger.EnsureIocRule(t.Context(), time.Now(), recorder)
	require.NoError(t, err)

	dir, _ := internalIdentities(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	horizon := func(context.Context) (eventread.Horizon, error) {
		now := time.Now()
		return eventread.Horizon{Safe: now, StoreNow: now, ShortestRetention: 30 * 24 * time.Hour, LongestRetention: 90 * 24 * time.Hour}, nil
	}
	// Detection engine vừa nhận vừa gọi: cặp server nằm ở thư mục con riêng.
	serverPair := filepath.Join(dir, mtls.DetectionEngine, mtls.ServerPairDir)
	identity, err := mtls.Load(filepath.Join(serverPair, "ca.crt"), filepath.Join(serverPair, "tls.crt"), filepath.Join(serverPair, "tls.key"), mtls.DetectionEngine)
	require.NoError(t, err)
	server := detectionengine.NewGRPCServer(e.ledger, horizon, time.Now, identity, recorder, log,
		detectionengine.Timings{
			SourceApply:  prometheus.NewHistogram(prometheus.HistogramOpts{Name: "edr_ioc_source_apply_seconds"}),
			PackageApply: prometheus.NewHistogram(prometheus.HistogramOpts{Name: "edr_detection_rule_package_apply_seconds"}),
		})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	e.certs, e.addr = dir, listener.Addr().String()
	// Cặp gọi đi của Integration Service nằm ở thư mục con riêng.
	pair := filepath.Join(dir, mtls.IntegrationService, mtls.ClientPairDir)
	caller, err := mtls.Load(filepath.Join(pair, "ca.crt"), filepath.Join(pair, "tls.crt"), filepath.Join(pair, "tls.key"), mtls.IntegrationService)
	require.NoError(t, err)
	conn, err := caller.Dial(listener.Addr().String(), mtls.DetectionEngine)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	e.client = dev1.NewDetectionEngineServiceClient(conn)
	return e
}

// hold làm lần giao sau đứng lại trước khi tới server, như một lần giao đang chạy. Trả kênh báo đã có lần giao đứng
// đó, và hàm cho nó đi tiếp.
func (e *engine) hold() (<-chan struct{}, func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.entered, e.released = make(chan struct{}, 1), make(chan struct{})
	released := e.released
	return e.entered, sync.OnceFunc(func() { close(released) })
}

// DeleteSourceIocList gọi server thật, ghi lại yêu cầu và giả lỗi như lời giao.
func (e *engine) DeleteSourceIocList(ctx context.Context, in *dev1.DeleteSourceIocListRequest, opts ...grpc.CallOption) (*dev1.DeleteSourceIocListResponse, error) {
	e.mu.Lock()
	e.removals = append(e.removals, in)
	fail, lose := e.fail, e.lose
	e.mu.Unlock()
	if fail != nil {
		return nil, fail
	}
	resp, err := e.client.DeleteSourceIocList(ctx, in, opts...)
	if lose && err == nil {
		return nil, status.Error(codes.Unavailable, "mất phản hồi")
	}
	return resp, err
}

// removed trả các lời gỡ danh sách đã gửi.
func (e *engine) removed() []*dev1.DeleteSourceIocListRequest {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]*dev1.DeleteSourceIocListRequest(nil), e.removals...)
}

// ApplySourceIocList gọi server thật, ghi lại phần đầu và giả lỗi theo cài đặt của test.
func (e *engine) ApplySourceIocList(ctx context.Context, opts ...grpc.CallOption) (grpc.ClientStreamingClient[dev1.ApplySourceIocListRequest, dev1.ApplySourceIocListResponse], error) {
	e.mu.Lock()
	fail, lose, stalled, entered, released := e.fail, e.lose, e.stalled, e.entered, e.released
	e.mu.Unlock()
	if fail != nil {
		return nil, fail
	}
	if entered != nil {
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-released:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if stalled != nil {
		select {
		case stalled <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	call, err := e.client.ApplySourceIocList(ctx, opts...)
	if err != nil {
		return nil, err
	}
	return &recordedCall{ClientStreamingClient: call, engine: e, lose: lose}, nil
}

// recordedCall nhớ phần đầu của một lần giao và có thể làm mất phản hồi.
type recordedCall struct {
	grpc.ClientStreamingClient[dev1.ApplySourceIocListRequest, dev1.ApplySourceIocListResponse]
	engine *engine
	lose   bool
}

// Send ghi lại phần đầu rồi gửi tiếp.
func (c *recordedCall) Send(req *dev1.ApplySourceIocListRequest) error {
	if header := req.GetHeader(); header != nil {
		c.engine.mu.Lock()
		c.engine.headers = append(c.engine.headers, header)
		c.engine.mu.Unlock()
	}
	return c.ClientStreamingClient.Send(req)
}

// CloseAndRecv làm mất phản hồi khi test yêu cầu: server đã áp xong.
func (c *recordedCall) CloseAndRecv() (*dev1.ApplySourceIocListResponse, error) {
	resp, err := c.ClientStreamingClient.CloseAndRecv()
	if c.lose && err == nil {
		return nil, status.Error(codes.Unavailable, "mất phản hồi")
	}
	return resp, err
}

// breakWith làm mọi lời gọi sau hỏng với err; nil: hết hỏng.
func (e *engine) breakWith(err error) { e.mu.Lock(); defer e.mu.Unlock(); e.fail = err }

// stall làm mọi lời gọi sau treo tới khi ngữ cảnh của nó bị huỷ, và trả kênh báo đã có lời gọi đang treo.
func (e *engine) stall() <-chan struct{} {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stalled = make(chan struct{}, 1)
	return e.stalled
}

// loseReplies bật hay tắt việc làm mất phản hồi.
func (e *engine) loseReplies(lose bool) { e.mu.Lock(); defer e.mu.Unlock(); e.lose = lose }

// deliveries trả phần đầu của các lần giao đã gửi.
func (e *engine) deliveries() []*dev1.SourceIocHeader {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]*dev1.SourceIocHeader(nil), e.headers...)
}

// values trả các giá trị đang hiệu lực của danh sách mang tên name, đã sắp xếp.
func (e *engine) values(name string) []string {
	e.t.Helper()
	return e.column(`SELECT v.value FROM ioc_entry v JOIN ioc_list l USING (list_id)
		WHERE l.name = $1 AND v.revoked_at IS NULL AND v.expires_at > now() ORDER BY v.value`, name)
}

// exec chạy một câu trên database Detection engine bằng superuser.
func (e *engine) exec(query string, args ...any) {
	e.t.Helper()
	_, err := e.admin.ExecContext(e.t.Context(), query, args...)
	require.NoError(e.t, err)
}

// column đọc một cột chữ.
func (e *engine) column(query string, args ...any) []string {
	e.t.Helper()
	rows, err := e.admin.QueryContext(e.t.Context(), query, args...)
	require.NoError(e.t, err)
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var s string
		require.NoError(e.t, rows.Scan(&s))
		out = append(out, s)
	}
	require.NoError(e.t, rows.Err())
	return out
}

// pullLab là Integration Service có vòng kéo, nối tới một Detection engine thật.
type pullLab struct {
	*iocLab
	engine   *engine
	loop     *integrationservice.IocLoop
	registry *prometheus.Registry // Số đo của vòng kéo.
	source   string               // ID của nguồn đã bật.
}

// sha trả một SHA-256 giả ứng với n.
func sha(n int) string { return fmt.Sprintf("%064x", n) }

// hashIndicator dựng chỉ dấu số n mang SHA-256 sha(n).
func hashIndicator(n int, modified time.Time) json.RawMessage {
	return taxiisim.Indicator(n, "[file:hashes.'SHA-256' = '"+sha(n)+"']", modified)
}

// hashes dựng kịch bản với các chỉ dấu mang số numbers.
func hashes(modified time.Time, numbers ...int) taxiisim.Scenario {
	scenario := taxiisim.Scenario{PageSize: 2}
	for _, n := range numbers {
		scenario.Objects = append(scenario.Objects, hashIndicator(n, modified))
	}
	return scenario
}

// shas trả sha(n) của các số, theo thứ tự.
func shas(numbers ...int) []string {
	out := []string{}
	for _, n := range numbers {
		out = append(out, sha(n))
	}
	return out
}

const sourceName = "CERT nội bộ" // Tên nguồn của iocLab.request.

// newPullLab khai, kéo thử, bật một nguồn trên server giả chạy scenario, và dựng vòng kéo. Chưa kéo lượt nào.
func newPullLab(t *testing.T, scenario taxiisim.Scenario, edits ...func(*integrationservice.IocLoopOptions)) *pullLab {
	t.Helper()
	return newPullLabOn(t, newLab(t), scenario, edits...)
}

// newPullLabOn như newPullLab, trên database Integration Service của l.
func newPullLabOn(t *testing.T, l *lab, scenario taxiisim.Scenario, edits ...func(*integrationservice.IocLoopOptions)) *pullLab {
	t.Helper()
	// Detection engine dựng trước: cổng gRPC của Integration Service cũng gọi nó khi Administrator xác nhận bản chờ.
	engine := newEngine(t)
	lab := newIOCLabOn(t, l, scenario, func(o *integrationservice.ServerOptions) { o.Detection = engine })
	p := &pullLab{iocLab: lab, engine: engine, registry: prometheus.NewRegistry()}
	options := integrationservice.IocLoopOptions{
		Log:          slog.New(slog.NewTextHandler(io.MultiWriter(t.Output(), &p.logs), nil)),
		SecretKeyDir: p.keyDir,
		Policy:       allowLoopback{},
		Detection:    p.engine,
		Location:     time.UTC,
		Now:          time.Now,
		Metrics:      integrationservice.NewIocMetrics(p.registry),
	}
	for _, edit := range edits {
		edit(&options)
	}
	p.loop = integrationservice.NewIocLoop(integrationservice.NewStore(p.runtime,
		audit.New(integrationservice.Name, options.Log, prometheus.NewRegistry())), options)
	p.source = p.enabled(p.request())
	return p
}

// enabled khai, kéo thử và bật một nguồn, trả ID.
func (p *pullLab) enabled(req *integrationv1.SaveIocSourceRequest) string {
	p.t.Helper()
	saved := p.save(req).GetSource()
	require.Empty(p.t, p.pull(saved.GetSourceId()).GetErrorCode())
	_, err := p.toggle(saved.GetSourceId(), saved.GetVersion(), true)
	require.NoError(p.t, err)
	return saved.GetSourceId()
}

// config đọc cấu hình đang lưu của nguồn duy nhất.
func (p *pullLab) config() *integrationv1.IocSourceConfig {
	p.t.Helper()
	out, err := p.sources.ListIocSources(p.t.Context(), &integrationv1.ListIocSourcesRequest{Actor: actor(auth.RoleAdministrator)})
	require.NoError(p.t, err)
	require.Len(p.t, out.GetSources(), 1)
	return out.GetSources()[0]
}

// pulls đọc bộ đếm edr_ioc_source_pulls_total của một loại và kết quả.
func (p *pullLab) pulls(kind, result string) float64 {
	p.t.Helper()
	families, err := p.registry.Gather()
	require.NoError(p.t, err)
	for _, family := range families {
		if family.GetName() != "edr_ioc_source_pulls_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			labels := map[string]string{}
			for _, label := range metric.GetLabel() {
				labels[label.GetName()] = label.GetValue()
			}
			if labels["kind"] == kind && labels["result"] == result {
				return metric.GetCounter().GetValue()
			}
		}
	}
	return 0
}

// exec chạy một câu trên database Integration Service bằng superuser.
func (p *pullLab) exec(query string, args ...any) {
	p.t.Helper()
	_, err := p.admin.ExecContext(p.t.Context(), query, args...)
	require.NoError(p.t, err)
}

// scan đọc một dòng của database Integration Service.
func (p *pullLab) scan(query string, dest ...any) {
	p.t.Helper()
	require.NoError(p.t, p.admin.QueryRowContext(p.t.Context(), query, p.source).Scan(dest...))
}

// due hẹn lượt kéo phần mới của mọi nguồn về ngay, như đồng hồ đã tới giờ.
func (p *pullLab) due() {
	p.t.Helper()
	p.exec(`UPDATE ioc_source_state SET next_pull_at = clock_timestamp() - interval '1 second'`)
}

// dueFull hẹn lượt kéo toàn bộ về ngay.
func (p *pullLab) dueFull() {
	p.t.Helper()
	p.exec(`UPDATE ioc_source_state SET next_full_at = clock_timestamp() - interval '1 second'`)
}

// run chạy đúng một lượt kéo và đòi có việc để làm.
func (p *pullLab) run() {
	p.t.Helper()
	claimed, err := p.loop.PullOne(p.t.Context())
	require.NoError(p.t, err)
	require.True(p.t, claimed, "không có nguồn đến hạn")
}

// idle đòi không nguồn nào đến hạn.
func (p *pullLab) idle() {
	p.t.Helper()
	claimed, err := p.loop.PullOne(p.t.Context())
	require.NoError(p.t, err)
	require.False(p.t, claimed, "không được nhận việc")
}

// state là các cột của ioc_source_state mà test so.
type state struct {
	mark, code           string
	failures             int
	lastOK, failingSince sql.NullTime
	pullIn, fullIn       float64 // Số giây nữa tới giờ hẹn.
	claimed              bool
	accepted, inList     int
	dropped, badObjects  int
	indicators           int
	held                 sql.NullInt64 // held_removing.
}

// state đọc tình trạng của nguồn.
func (p *pullLab) state() state {
	p.t.Helper()
	var s state
	p.scan(`SELECT added_mark, last_error_code, failures, last_ok_at, failing_since,
		extract(epoch FROM next_pull_at - clock_timestamp()), extract(epoch FROM next_full_at - clock_timestamp()),
		claim_id IS NOT NULL, accepted, in_list, dropped, bad_objects, indicators, held_removing
		FROM ioc_source_state WHERE source_id = $1`,
		&s.mark, &s.code, &s.failures, &s.lastOK, &s.failingSince, &s.pullIn, &s.fullIn,
		&s.claimed, &s.accepted, &s.inList, &s.dropped, &s.badObjects, &s.indicators, &s.held)
	return s
}

// addedAfter trả các giá trị added_after của những yêu cầu đọc đối tượng từ lần sim.Set gần nhất.
func (p *pullLab) addedAfter() []time.Time {
	p.t.Helper()
	out := []time.Time{}
	for _, request := range p.sim.Requests() {
		if text := request.Query.Get("added_after"); text != "" {
			at, err := time.Parse(time.RFC3339Nano, text)
			require.NoError(p.t, err)
			out = append(out, at)
		}
	}
	return out
}

func TestIocLoopDeliversTheSourceListAfterEnabling(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, taxiisim.Sample(time.Now()))
	require.Empty(t, p.engine.values(sourceName))

	p.run()

	require.Len(t, p.engine.values(sourceName), 5, "năm giá trị nhận được của kịch bản mẫu")
	s := p.state()
	require.Empty(t, s.code)
	require.True(t, s.lastOK.Valid)
	require.NotEmpty(t, s.mark)
	require.False(t, s.claimed, "nhả việc khi xong")
	require.Equal(t, 5, s.accepted)
	require.Equal(t, 5, s.inList)
	require.Equal(t, 7, s.indicators)
	require.InDelta(t, 3600, s.pullIn, 30, "lượt kế sau một chu kỳ")
	require.Positive(t, s.fullIn, "kéo toàn bộ hẹn đêm sau")
	require.Less(t, s.fullIn, (26 * time.Hour).Seconds())
	// Lần đầu kéo toàn bộ: cửa sổ bằng số ngày hiệu lực cộng một giờ.
	require.WithinDuration(t, time.Now().Add(-90*24*time.Hour-time.Hour), p.addedAfter()[0], time.Minute)

	status := p.status()
	require.EqualValues(t, 5, status.GetInList())
	require.Equal(t, map[string]uint32{"IP_INTERNAL": 1, "VALUE_TYPE_UNSUPPORTED": 1}, skippedByCode(status.GetSkipped()))
	require.NotNil(t, status.GetLastOkAt())

	header := p.engine.deliveries()[0]
	require.Equal(t, p.source, header.GetSourceId())
	require.Equal(t, sourceName, header.GetSourceName())
	require.EqualValues(t, 10000, header.GetMaxIocs())
	require.False(t, header.GetRestoreOnly())
	require.Empty(t, header.GetActor().GetUserId(), "vòng kéo ghi là hệ thống")
	p.idle()
	require.NotContains(t, p.logs.String(), sha(1))
	require.Equal(t, 1.0, p.pulls("full", "ok"))
}

// Số bỏ qua trên trang cộng theo từng giá trị, qua mọi đối tượng: bản chép giữ cho mỗi đối tượng mã lý do → số.
func TestIocLoopCountsSkippedValuesByReason(t *testing.T) {
	t.Parallel()
	modified := time.Now().Add(-time.Hour)
	p := newPullLab(t, feed([]json.RawMessage{
		taxiisim.Indicator(1, "[ipv4-addr:value IN ('10.0.0.1','10.0.0.2','10.0.0.3')]", modified),
		taxiisim.Indicator(2, "[ipv4-addr:value IN ('10.0.0.4','10.0.0.5') OR file:hashes.MD5 IN (1,2,3,4)]", modified),
		hashIndicator(3, modified),
	}))

	p.run()

	require.Equal(t, map[string]uint32{iocread.IPInternal: 5, iocread.ValueInvalid: 4}, skippedByCode(p.status().GetSkipped()))
}

// Mức độ theo loại và hạn: valid_until của nguồn, thiếu thì modified cộng số ngày hiệu lực.
func TestIocLoopSetsSeverityAndExpiryFromTheSourceSettings(t *testing.T) {
	t.Parallel()
	modified := time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Second)
	until := time.Now().Add(72 * time.Hour).UTC().Truncate(time.Second)
	withUntil := strings.Replace(string(hashIndicator(2, modified)), `"pattern_type"`,
		`"confidence":99,"valid_until":"`+until.Format(time.RFC3339)+`","pattern_type"`, 1)
	p := newPullLab(t, taxiisim.Scenario{Objects: rawObjects(
		string(hashIndicator(1, modified)), withUntil,
		string(taxiisim.Indicator(3, "[ipv4-addr:value = '203.0.113.9']", modified)),
	)})
	p.run()

	got := p.engine.column(`SELECT v.kind || ' ' || v.severity_id || ' ' || to_char(v.expires_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS')
		FROM ioc_entry v JOIN ioc_list l USING (list_id) WHERE l.name = $1 ORDER BY v.value`, sourceName)
	byDays := modified.Add(90 * 24 * time.Hour).Format("2006-01-02T15:04:05")
	require.Equal(t, []string{"sha256 4 " + byDays, "sha256 4 " + until.Format("2006-01-02T15:04:05"), "ip 3 " + byDays}, got)

	// Đổi mức và số ngày hiệu lực: có tác dụng ở lượt kế.
	edited := p.edit(p.config())
	edited.Settings.SeveritySha256, edited.Settings.SeverityIp, edited.Settings.ValidityDays = 5, 2, 10
	p.save(edited)
	p.run()
	got = p.engine.column(`SELECT v.kind || ' ' || v.severity_id FROM ioc_entry v JOIN ioc_list l USING (list_id)
		WHERE l.name = $1 ORDER BY v.value`, sourceName)
	require.Equal(t, []string{"sha256 5", "sha256 5", "ip 2"}, got)
}

func TestIocLoopPullsNewIndicatorsAndAppliesRevocations(t *testing.T) {
	t.Parallel()
	first := time.Now().Add(-time.Hour).UTC()
	p := newPullLab(t, hashes(first, 1, 2, 3))
	p.run()
	mark := p.state().mark

	// Nguồn thêm số 4 và thu hồi số 2 bằng một phiên bản mới.
	revoked := strings.Replace(string(hashIndicator(2, time.Now())), `"pattern_type"`, `"revoked":true,"pattern_type"`, 1)
	p.sim.Set(taxiisim.Scenario{Objects: rawObjects(string(hashIndicator(4, time.Now())), revoked)})
	p.due()
	p.run()

	require.Equal(t, shas(1, 3, 4), p.engine.values(sourceName), "kéo phần mới không gỡ thứ lượt này không thấy")
	at, err := time.Parse(time.RFC3339Nano, mark)
	require.NoError(t, err)
	require.True(t, at.Add(-5*time.Minute).Equal(p.addedAfter()[0]), "added_after lùi 5 phút so với mốc: %s", p.addedAfter()[0])
	require.NotEqual(t, mark, p.state().mark)
	require.Equal(t, 1.0, p.pulls("incremental", "ok"))
}

// revoke là SOC Analyst bấm Thu hồi value ở dòng của danh sách mang tên name, qua cổng gRPC như API Gateway gọi.
func (e *engine) revoke(name, value string) {
	e.t.Helper()
	pair := filepath.Join(e.certs, mtls.APIGateway)
	caller, err := mtls.Load(filepath.Join(pair, "ca.crt"), filepath.Join(pair, "tls.crt"), filepath.Join(pair, "tls.key"), mtls.APIGateway)
	require.NoError(e.t, err)
	conn, err := caller.Dial(e.addr, mtls.DetectionEngine)
	require.NoError(e.t, err)
	defer func() { _ = conn.Close() }() // Chỉ dùng cho đúng một lời gọi.
	resp, err := dev1.NewDetectionEngineServiceClient(conn).RevokeIoc(e.t.Context(), &dev1.RevokeIocRequest{
		Actor:     actor(auth.RoleSOCAnalyst),                                              // Vai trò được đổi danh sách IoC.
		RequestId: uuid.NewString(),                                                        // Nối kiểm toán với lượt HTTP.
		Value:     value,                                                                   // Giá trị báo nhầm.
		Reason:    "báo nhầm",                                                              // Bắt buộc.
		ListId:    e.column(`SELECT list_id::text FROM ioc_list WHERE name = $1`, name)[0], // Dòng được bấm.
	})
	require.NoError(e.t, err)
	require.EqualValues(e.t, 1, resp.GetLists())
}

// Hai chỉ dấu của nguồn cùng mang một giá trị, SOC thu hồi giá trị đó (06.17 mục 23, ticket 24 của Phase 5). Kéo mỗi
// giờ, kéo đêm, nguồn phát lại phiên bản cũ hay sửa riêng chỉ dấu cũ hơn đều không đưa nó trở lại; chỉ một phiên bản mới
// hơn cả hai mới làm được.
func TestIocLoopDoesNotBringBackARevokedIndicator(t *testing.T) {
	t.Parallel()
	first := time.Now().Add(-3 * time.Hour).UTC()
	// twice dựng nguồn có chỉ dấu 1 và 9 cùng mang sha(1), mỗi chỉ dấu một phiên bản, và hai chỉ dấu khác.
	twice := func(one, nine time.Time) taxiisim.Scenario {
		scenario := hashes(first, 2, 3)
		scenario.Objects = append(scenario.Objects, hashIndicator(1, one),
			taxiisim.Indicator(9, "[file:hashes.'SHA-256' = '"+sha(1)+"']", nine))
		return scenario
	}
	latest := first.Add(time.Hour) // Phiên bản lớn nhất của sha(1) lúc thu hồi, ở chỉ dấu 9.
	p := newPullLab(t, twice(first, latest))
	p.run()
	require.Equal(t, shas(1, 2, 3), p.engine.values(sourceName))

	p.engine.revoke(sourceName, sha(1))

	require.Equal(t, shas(2, 3), p.engine.values(sourceName))
	for _, step := range []struct {
		name   string
		pull   func(taxiisim.Scenario)
		source taxiisim.Scenario
	}{
		{"kéo mỗi giờ, nguồn không đổi", p.hourly, twice(first, latest)},
		{"kéo đêm, nguồn không đổi", p.night, twice(first, latest)},
		{"kéo mỗi giờ, chỉ dấu cũ hơn được sửa", p.hourly, twice(first.Add(30*time.Minute), latest)},
		{"kéo đêm, nguồn chỉ còn phiên bản cũ", p.night, twice(first.Add(-time.Hour), first)},
		{"kéo đêm, nguồn bỏ cả hai", p.night, hashes(first, 2, 3)},
		{"kéo đêm, nguồn đưa lại đúng phiên bản đã thu hồi", p.night, twice(first, latest)},
	} {
		step.pull(step.source)
		require.Empty(t, p.state().code, step.name)
		require.Equal(t, shas(2, 3), p.engine.values(sourceName), step.name)
	}

	p.hourly(twice(first, latest.Add(time.Hour)))

	require.Equal(t, shas(1, 2, 3), p.engine.values(sourceName), "nguồn phát hành phiên bản mới hơn")
	p.night(twice(first, latest.Add(time.Hour)))
	require.Equal(t, shas(1, 2, 3), p.engine.values(sourceName))
}

// Lượt kéo đã đọc xong nguồn và đang giao thì SOC thu hồi: bản giao tới sau vẫn mang giá trị đó nhưng không gỡ được dấu.
func TestIocLoopKeepsARevocationMadeWhileItWasDelivering(t *testing.T) {
	t.Parallel()
	first := time.Now().Add(-time.Hour).UTC()
	p := newPullLab(t, hashes(first, 1, 2, 3))
	p.run()
	p.sim.Set(hashes(first, 1, 2, 3, 4)) // Có thứ mới, nên lần giao thật sự ghi.
	p.dueFull()
	entered, release := p.engine.hold()
	defer release() // Hỏng giữa chừng thì lượt kéo vẫn thoát.
	pulled := make(chan error, 1)
	go func() {
		_, err := p.loop.PullOne(t.Context())
		pulled <- err
	}()
	select {
	case <-entered:
	case err := <-pulled:
		t.Fatalf("lượt kéo dừng trước khi giao: %v", err)
	case <-time.After(waitLimit):
		t.Fatal("lượt kéo chưa giao")
	}

	p.engine.revoke(sourceName, sha(1))
	release()

	require.NoError(t, <-pulled)
	require.Empty(t, p.state().code)
	require.Equal(t, shas(2, 3, 4), p.engine.values(sourceName))
}

func TestIocLoopFullPullDropsWhatTheSourceRemovedButKeepsTheGoodVersionOfBrokenObjects(t *testing.T) {
	t.Parallel()
	first := time.Now().Add(-time.Hour).UTC()
	p := newPullLab(t, hashes(first, 1, 2, 3, 4, 5, 6))
	p.run()

	broken := `{"type":"indicator","spec_version":"2.1","id":"indicator--00000000-0000-4000-8000-000000000002","modified":"hỏng"}`
	deep := `{"type":"indicator","id":"indicator--00000000-0000-4000-8000-000000000003","x":` +
		strings.Repeat("[", 40) + strings.Repeat("]", 40) + `}`
	nul := `{"type":"indicator","id":"indicator--\u0000","modified":"2026-12-01T00:00:00Z","x":` + strings.Repeat("[", 40) + strings.Repeat("]", 40) + `}`
	ancient := `{"type":"indicator","spec_version":"2.1","id":"indicator--old","modified":"0000-01-01T00:00:00Z"}`
	p.sim.Set(taxiisim.Scenario{Objects: rawObjects(
		string(hashIndicator(1, first)), broken, deep, nul, ancient, string(hashIndicator(4, first)), string(hashIndicator(5, first)))})
	p.dueFull()
	p.run()

	require.Equal(t, shas(1, 2, 3, 4, 5), p.engine.values(sourceName), "chỉ số 6 bị nguồn gỡ")
	s := p.state()
	require.Empty(t, s.code)
	require.Equal(t, 4, s.badObjects)
	require.Equal(t, 5, s.indicators)
	require.EqualValues(t, 4, skippedByCode(p.status().GetSkipped())["BAD_OBJECT"])
}

// Đứt ở từng trang: không ghi gì vào bản chép, danh sách và mốc nguyên, lần sau kéo xong.
func TestIocLoopKeepsListAndMarkWhenAPageFails(t *testing.T) {
	t.Parallel()
	first := time.Now().Add(-time.Hour).UTC()
	p := newPullLab(t, hashes(first, 1, 2, 3, 4, 5, 6)) // Ba trang.
	p.run()
	mark := p.state().mark
	for failing := 1; failing <= 3; failing++ {
		p.sim.Set(hashes(time.Now(), 7, 8, 9, 10, 11, 12))
		var pages atomic.Int32
		cut := func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/objects/") && int(pages.Add(1)) == failing {
				// Đứt giữa thân trang. Đứt trước khi trả byte nào thì http.Transport tự gọi lại và không thấy lỗi.
				w.Header().Set("Content-Type", "application/taxii+json;version=2.1")
				_, _ = w.Write([]byte(`{"more":`))
				_ = http.NewResponseController(w).Flush()
				panic(http.ErrAbortHandler)
			}
			return false
		}
		p.fault.Store(&cut)
		p.dueFull()
		p.run()

		s := p.state()
		require.Equal(t, "CONNECTION_LOST", s.code, "trang %d", failing)
		require.Equal(t, mark, s.mark)
		require.Equal(t, failing, s.failures)
		require.True(t, s.failingSince.Valid)
		require.False(t, s.claimed)
		require.InDelta(t, (5 * time.Minute * time.Duration(1<<(failing-1))).Seconds(), s.pullIn, 30, "giãn dần")
		require.InDelta(t, 3600, s.fullIn, 30, "kéo toàn bộ hỏng thì thử lại sau một giờ")
		require.Equal(t, shas(1, 2, 3, 4, 5, 6), p.engine.values(sourceName))
		require.Equal(t, 6, s.indicators, "bản chép không đổi")
		p.idle()
	}
	p.fault.Store(nil)
	p.sim.Set(hashes(time.Now(), 1, 2, 3, 4, 5, 6, 7))
	p.dueFull()
	p.run()
	s := p.state()
	require.Empty(t, s.code)
	require.Zero(t, s.failures)
	require.False(t, s.failingSince.Valid)
	require.Equal(t, shas(1, 2, 3, 4, 5, 6, 7), p.engine.values(sourceName))
}

// Detection engine dừng hay mất phản hồi: mốc nguyên, lượt sau giao lại.
func TestIocLoopDeliversAgainWhenTheEngineDoesNotAnswer(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2))
	p.engine.breakWith(status.Error(codes.Unavailable, "dừng"))
	p.run()
	s := p.state()
	require.Equal(t, "DETECTION_UNAVAILABLE", s.code)
	require.Empty(t, s.mark, "mốc chỉ dời khi Detection engine đã nhận")
	require.False(t, s.lastOK.Valid)
	require.Equal(t, 2, s.indicators, "bản chép đi trước")
	require.Empty(t, p.engine.values(sourceName))

	p.engine.breakWith(nil)
	p.engine.loseReplies(true)
	p.due()
	p.run()
	require.Equal(t, "DETECTION_UNAVAILABLE", p.state().code)
	require.Equal(t, shas(1, 2), p.engine.values(sourceName), "server đã áp dù phản hồi mất")

	p.engine.loseReplies(false)
	p.due()
	p.run()
	require.Empty(t, p.state().code)
	require.NotEmpty(t, p.state().mark)
	require.Equal(t, shas(1, 2), p.engine.values(sourceName))
}

func TestIocLoopSaysWhyTheEngineRefused(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		arrange func(*pullLab)
		code    string
	}{
		"trùng tên danh sách đã nhập tay": {func(p *pullLab) {
			_, err := p.engine.admin.ExecContext(p.t.Context(), `INSERT INTO ioc_list (list_id, name, revision, file_name, file_sha256, imported_by, imported_by_name)
				VALUES (gen_random_uuid(), $1, 1, 'a.csv', sha256(''), gen_random_uuid(), 'soc')`, sourceName)
			require.NoError(p.t, err)
		}, "IOC_LIST_NAME_TAKEN"},
		"nguồn đã bị xoá": {func(p *pullLab) {
			_, err := p.engine.admin.ExecContext(p.t.Context(), `INSERT INTO ioc_source_tombstone (source_id) VALUES ($1)`, p.source)
			require.NoError(p.t, err)
		}, "IOC_SOURCE_DELETED"},
		"bản giao sai khuôn": {func(p *pullLab) {
			p.engine.breakWith(status.Error(codes.InvalidArgument, "sai"))
		}, "DETECTION_REJECTED"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
			tc.arrange(p)
			p.run()
			s := p.state()
			require.Equal(t, tc.code, s.code)
			require.Empty(t, s.mark)
			require.Equal(t, tc.code, p.status().GetLastErrorCode())
		})
	}
}

// Một nguồn chỉ có một bản kéo: việc đang giữ thì bỏ qua, hết hạn hay đồng hồ lùi thì nhận lại.
func TestIocLoopClaimsASourceOnce(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2))
	p.exec(`UPDATE ioc_source_state SET claim_id = gen_random_uuid(), claimed_until = clock_timestamp() + interval '10 minutes'`)
	p.idle()
	p.exec(`UPDATE ioc_source_state SET claimed_until = clock_timestamp() - interval '1 second'`)
	p.run() // Tiến trình cũ chết: quá hạn thì nhận lại.

	p.due()
	p.exec(`UPDATE ioc_source_state SET claim_id = gen_random_uuid(), claimed_until = clock_timestamp() + interval '10 days'`)
	p.run() // Hạn giữ xa bất thường là đồng hồ PostgreSQL vừa lùi.

	p.exec(`UPDATE ioc_source_state SET next_pull_at = clock_timestamp() + interval '10 days'`)
	p.run() // Giờ hẹn xa bất thường cũng vậy.

	// Hai bản cùng chạy: một nguồn đến hạn chỉ một bản nhận.
	p.sim.Set(taxiisim.Scenario{Objects: hashes(time.Now(), 3).Objects, DelayMillis: 300})
	p.due()
	var claimed atomic.Int32
	var wg sync.WaitGroup
	errs := make([]error, 4) // require không gọi được từ goroutine khác.
	for i := range errs {
		wg.Go(func() {
			var ok bool
			if ok, errs[i] = p.loop.PullOne(t.Context()); ok {
				claimed.Add(1)
			}
		})
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	require.EqualValues(t, 1, claimed.Load())
}

func TestIocLoopWaitsAsLongAsTheServerAsks(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		header string
		wait   time.Duration
	}{
		"3600 giây":        {"3600", time.Hour},
		"0 giây":           {"0", 5 * time.Minute},
		"ngày đã qua":      {"Wed, 21 Oct 2015 07:28:00 GMT", 5 * time.Minute},
		"quá một giờ cũng": {"86400", time.Hour},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
			edited := p.edit(p.config())
			edited.Settings.IntervalSeconds = 900
			p.save(edited)
			var requests atomic.Int32
			limited := func(w http.ResponseWriter, _ *http.Request) bool {
				requests.Add(1)
				w.Header().Set("Retry-After", tc.header)
				w.WriteHeader(http.StatusTooManyRequests)
				return true
			}
			p.fault.Store(&limited)
			p.run()

			s := p.state()
			require.Equal(t, "TAXII_RATE_LIMITED", s.code)
			require.InDelta(t, tc.wait.Seconds(), s.pullIn, 30)
			require.GreaterOrEqual(t, s.fullIn, s.pullIn-1, "kéo toàn bộ không được gọi sớm hơn")
			p.idle()
			require.EqualValues(t, 1, requests.Load())
		})
	}
}

// Header mốc ghi năm 2100 không làm mốc nhảy tới tương lai.
func TestIocLoopDoesNotTakeAMarkFromTheFuture(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
	future := func(w http.ResponseWriter, r *http.Request) bool {
		w.Header().Set("X-TAXII-Date-Added-Last", "2100-01-01T00:00:00Z")
		p.sim.ServeHTTP(&keepMark{ResponseWriter: w}, r)
		return true
	}
	p.fault.Store(&future)
	p.run()
	at, err := time.Parse(time.RFC3339Nano, p.state().mark)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().Add(-time.Hour), at, time.Minute)
}

// keepMark giữ header mốc do test đặt, không cho server giả ghi đè.
type keepMark struct{ http.ResponseWriter }

// Header trả bản sao nên Set của server giả không đổi header thật, trừ Content-Type ghi ở WriteHeader.
func (k *keepMark) Header() http.Header { return http.Header{} }

// Write đặt Content-Type rồi ghi.
func (k *keepMark) Write(body []byte) (int, error) {
	k.ResponseWriter.Header().Set("Content-Type", "application/taxii+json;version=2.1")
	return k.ResponseWriter.Write(body)
}

// Nguồn bị tắt giữa bước ghi bản chép và bước giao: không lời gọi nào tới Detection engine.
func TestIocLoopDoesNotDeliverASourceThatWasTurnedOffMeanwhile(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]string{
		"tắt":     `enabled = false`,
		"đổi URL": `enabled = false, content_version = content_version + 1`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1))
			// Trigger chạy trong chính giao dịch ghi bản chép, đúng chỗ giữa bước 3 và bước 4.
			p.exec(`CREATE FUNCTION test_change_source() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER AS
				$$ BEGIN UPDATE ioc_source SET ` + change + `; RETURN NULL; END $$`)
			p.exec(`CREATE TRIGGER test_change_source AFTER INSERT ON ioc_source_object
				FOR EACH STATEMENT EXECUTE FUNCTION test_change_source()`)
			p.run()
			require.Empty(t, p.engine.deliveries())
			s := p.state()
			require.False(t, s.claimed)
			require.Empty(t, s.mark)
			require.Empty(t, s.code, "bỏ lượt không phải là hỏng")
		})
	}
}

// Lượt giao lại: chỉ thêm lại thứ bản chép có, kể cả nguồn đang tắt; không đổi mốc hay tình trạng.
func TestIocLoopRedeliversOnlyToRestore(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2, 3))
	p.run()
	before := p.state()
	_, err := p.toggle(p.source, p.config().GetVersion(), false)
	require.NoError(t, err)
	// Detection engine khôi phục về bản cũ: danh sách thiếu.
	_, err = p.engine.admin.ExecContext(t.Context(), `DELETE FROM ioc_entry WHERE value = $1`, sha(2))
	require.NoError(t, err)
	p.sim.Set(taxiisim.Scenario{Status: http.StatusInternalServerError}) // Server TAXII chết cũng không sao.

	require.NoError(t, p.loop.Redeliver(t.Context()))

	require.Equal(t, shas(1, 2, 3), p.engine.values(sourceName))
	require.Empty(t, p.sim.Requests(), "không gọi server TAXII")
	after := p.state()
	require.Equal(t, before.mark, after.mark)
	require.Equal(t, before.lastOK, after.lastOK)
	require.False(t, after.claimed)
	last := p.engine.deliveries()[len(p.engine.deliveries())-1]
	require.True(t, last.GetRestoreOnly())

	// Hỏng cũng nhả việc; lỗi tạm thời được báo ra để vòng giao lại thử lại sớm.
	p.engine.breakWith(status.Error(codes.Unavailable, "dừng"))
	require.Error(t, p.loop.Redeliver(t.Context()))
	require.False(t, p.state().claimed)
	require.Empty(t, p.state().code)
	p.engine.breakWith(nil)

	// Sau khi khôi phục database Integration Service (mục 44.3), bản chép cũ không được giao tới khi kéo toàn bộ.
	p.exec(markIocRestored(t))
	count := len(p.engine.deliveries())
	require.NoError(t, p.loop.Redeliver(t.Context()))
	require.Len(t, p.engine.deliveries(), count)
	require.Empty(t, p.state().mark)
}

// markIocRestored đọc đúng câu SQL mà scripts/lab-restore.sh chạy.
func markIocRestored(t *testing.T) string {
	t.Helper()
	script, err := os.ReadFile("../../../scripts/lab-restore.sh")
	require.NoError(t, err)
	_, rest, found := strings.Cut(string(script), "-- name: mark_ioc_restored\n")
	require.True(t, found, "lab-restore.sh phải chạy mark_ioc_restored")
	statement, _, found := strings.Cut(rest, ";")
	require.True(t, found)
	return statement
}

// Sau khôi phục, lượt kéo toàn bộ đưa danh sách về đúng nguồn.
func TestIocLoopPullsEverythingAfterARestore(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2, 3, 4))
	p.run()
	p.sim.Set(hashes(time.Now().Add(-time.Hour), 1, 2, 3))
	p.exec(markIocRestored(t))
	p.run()
	require.WithinDuration(t, time.Now().Add(-90*24*time.Hour-time.Hour), p.addedAfter()[0], time.Minute)
	require.Equal(t, shas(1, 2, 3), p.engine.values(sourceName))
}

// Nguồn trả rỗng ở lượt đêm: bản bị giữ, danh sách cũ còn; kéo giờ vẫn thêm được; hết mất thì hết chờ.
func TestIocLoopKeepsTheListWhenTheSourceSuddenlyShrinks(t *testing.T) {
	t.Parallel()
	first := time.Now().Add(-time.Hour)
	p := newPullLab(t, hashes(first, 1, 2, 3, 4))
	p.run()
	p.sim.Set(taxiisim.Scenario{})
	p.dueFull()
	p.run()

	require.Equal(t, shas(1, 2, 3, 4), p.engine.values(sourceName))
	s := p.state()
	require.Equal(t, sql.NullInt64{Int64: 4, Valid: true}, s.held)
	require.Empty(t, s.code, "lượt bị giữ vẫn là lượt thành công")
	require.True(t, s.lastOK.Valid)
	require.Equal(t, 1.0, p.pulls("full", "held"))

	p.sim.Set(hashes(time.Now(), 5))
	p.due()
	p.run()
	require.Equal(t, shas(1, 2, 3, 4, 5), p.engine.values(sourceName))
	require.True(t, p.state().held.Valid)

	p.sim.Set(hashes(time.Now(), 1, 2, 3, 4, 5))
	p.dueFull()
	p.run()
	require.False(t, p.state().held.Valid, "không còn mất gì thì hết chờ")
}

// Bật lại một nguồn thì kéo toàn bộ ngay, không chờ lượt đêm. Đây là cách đưa IoC cũ trở lại sau khi một lần khôi
// phục làm số ngày hiệu lực lùi từ 90 về 30 (06.22 mục 44.3).
func TestIocLoopPullsEverythingWhenTheSourceIsEnabledAgain(t *testing.T) {
	t.Parallel()
	recent, old := time.Now().Add(-time.Hour), time.Now().Add(-60*24*time.Hour)
	scenario := taxiisim.Scenario{Objects: []json.RawMessage{hashIndicator(1, recent), hashIndicator(2, old)}}
	p := newPullLab(t, scenario)
	days := func(n uint32) {
		edited := p.edit(p.config())
		edited.Settings.ValidityDays = n // Số ngày một IoC không có valid_until còn hiệu lực, tính từ modified.
		p.save(edited)
	}
	days(30)
	p.run()
	require.Equal(t, shas(1), p.engine.values(sourceName), "IoC 60 ngày tuổi đã hết hạn với số ngày 30")

	days(90)
	_, err := p.toggle(p.source, p.config().GetVersion(), false)
	require.NoError(t, err)
	p.idle()
	_, err = p.toggle(p.source, p.config().GetVersion(), true)
	require.NoError(t, err)
	p.sim.Set(scenario) // Xoá danh sách yêu cầu đã nhận, để chỉ soát lượt sau khi bật.
	p.run()

	require.WithinDuration(t, time.Now().Add(-90*24*time.Hour-time.Hour), p.addedAfter()[0], time.Minute)
	require.Equal(t, shas(1, 2), p.engine.values(sourceName))
}

// Mất tệp khoá thì không mở được mật khẩu đã lưu: lượt kéo ghi SECRET_REQUIRED, không gọi server TAXII, danh sách
// và mốc giữ nguyên (06.22 mục 43).
func TestIocLoopStopsWhenTheKeyFileIsGone(t *testing.T) {
	t.Parallel()
	scenario := hashes(time.Now().Add(-time.Hour), 1, 2)
	p := newPullLab(t, scenario)
	p.save(basic(p.edit(p.config()), "edr", "mat-khau-thu"))
	p.run()
	before := p.state()
	require.Empty(t, before.code)

	require.NoError(t, os.Remove(filepath.Join(p.keyDir, "v1"))) // v1 là tệp khoá duy nhất của lab.
	p.sim.Set(scenario)
	p.due()
	p.run()

	s := p.state()
	require.Equal(t, "SECRET_REQUIRED", s.code)
	require.Equal(t, before.mark, s.mark)
	require.False(t, s.claimed)
	require.Empty(t, p.sim.Requests(), "không gửi yêu cầu thiếu mật khẩu")
	require.Equal(t, shas(1, 2), p.engine.values(sourceName))
	require.NotContains(t, p.logs.String(), "mat-khau-thu")
}

// rawObjects đổi các chuỗi JSON thành đối tượng của kịch bản.
func rawObjects(objects ...string) []json.RawMessage {
	out := make([]json.RawMessage, len(objects))
	for i, object := range objects {
		out[i] = json.RawMessage(object)
	}
	return out
}

// TestRunningServiceDeliversToTheDetectionEngine: dịch vụ thật đọc đúng địa chỉ Detection engine và cặp chứng chỉ gọi
// đi, rồi giao lại bản chép ngay khi khởi động. Detection engine vừa khôi phục về bản chưa có danh sách của nguồn
// nhận lại nó mà không cần kéo server TAXII (06.22 mục 39.4).
func TestRunningServiceDeliversToTheDetectionEngine(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1, 2))
	p.run()
	require.Equal(t, shas(1, 2), p.engine.values(sourceName))
	_, err := p.engine.admin.ExecContext(t.Context(), `DELETE FROM ioc_list`)
	require.NoError(t, err)

	identity := filepath.Join(p.engine.certs, mtls.IntegrationService)
	runService(t, p.lab, func(cfg *integrationservice.Config) {
		cfg.InternalCAFile = filepath.Join(identity, "ca.crt")    // Cùng CA với Detection engine của bài này.
		cfg.InternalCertFile = filepath.Join(identity, "tls.crt") // Cặp server của dịch vụ.
		cfg.InternalKeyFile = filepath.Join(identity, "tls.key")
		cfg.DetectionEngineAddr = p.engine.addr                                             // Vắng thì vòng kéo không giao được.
		cfg.InternalClientCertFile = filepath.Join(identity, mtls.ClientPairDir, "tls.crt") // Cặp gọi đi.
		cfg.InternalClientKeyFile = filepath.Join(identity, mtls.ClientPairDir, "tls.key")
	})

	require.Eventually(t, func() bool { return len(p.engine.values(sourceName)) == 2 }, waitLimit, 100*time.Millisecond)
}

// Nguồn treo chỉ giữ chỗ của vòng kéo: nhiều nhất hai lượt kéo cùng lúc. Bài đếm yêu cầu TAXII đồng thời, không đo số
// kết nối kho (vòng giao lại chạy riêng, giữ thêm một). Dừng dịch vụ thì lượt đang treo bị cắt và nhả việc, không tính
// là nguồn hỏng.
func TestIocLoopRunsAtMostTwoPullsAndReleasesThemOnShutdown(t *testing.T) {
	t.Parallel()
	p := newPullLab(t, hashes(time.Now().Add(-time.Hour), 1), func(o *integrationservice.IocLoopOptions) {
		o.Tick = 20 * time.Millisecond // Nhịp ngắn để bài không chờ 5 giây của dịch vụ thật.
	})
	for _, name := range []string{"Nguồn hai", "Nguồn ba"} {
		req := p.request()
		req.Settings.Name = name
		p.enabled(req)
	}
	var inFlight, peak atomic.Int32
	hang := func(_ http.ResponseWriter, r *http.Request) bool {
		now := inFlight.Add(1)
		defer inFlight.Add(-1)
		for old := peak.Load(); now > old && !peak.CompareAndSwap(old, now); old = peak.Load() {
		}
		<-r.Context().Done() // Không trả lời tới khi Integration Service bỏ cuộc.
		return true
	}
	p.fault.Store(&hang)

	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.loop.Run(ctx)
	}()
	require.Eventually(t, func() bool { return inFlight.Load() == 2 }, waitLimit, 10*time.Millisecond)
	require.Never(t, func() bool { return peak.Load() > 2 }, 500*time.Millisecond, 20*time.Millisecond, "nguồn thứ ba phải chờ")
	stop()
	select {
	case <-done:
	case <-time.After(waitLimit):
		t.Fatal("vòng kéo không dừng")
	}

	var claimed, failed int
	require.NoError(t, p.admin.QueryRowContext(t.Context(), `SELECT count(*) FILTER (WHERE claim_id IS NOT NULL),
		count(*) FILTER (WHERE failures > 0 OR last_error_code <> '') FROM ioc_source_state`).Scan(&claimed, &failed))
	require.Zero(t, claimed, "lượt bị cắt phải nhả việc")
	require.Zero(t, failed, "dừng dịch vụ không phải lỗi của nguồn")
}

// Hai nguồn đang treo giữa lượt kéo (trần lượt chạy cùng lúc) thì cảnh báo vẫn tới SIEM và thư vẫn đi: ba việc chạy độc
// lập trên cùng một database (spec Phase 5, "Ranh giới"; 06.22 mục 45).
func TestHungIocSourceSlowsNeitherSiemNorMail(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	e := newEmailLabOn(t, s.lab, emailSetup{})
	p := newPullLabOn(t, s.lab, hashes(time.Now().Add(-time.Hour), 1))
	second := p.request()
	second.Settings.Name = "nguồn thứ hai"
	p.enabled(second)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)

	// Từ đây server TAXII không trả lời trong hạn của bài: cả hai lượt kéo đều treo ở yêu cầu đầu.
	p.sim.Set(taxiisim.Scenario{DelayMillis: int(waitLimit.Milliseconds())})
	before := len(p.sim.Requests())
	p.due()
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		p.loop.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-stopped
	})
	eventually(t, func() bool { return len(p.sim.Requests()) >= before+2 }, "hai lượt kéo đang treo")

	started := time.Now()
	sent := s.publishFindings(t, 200)
	delivered(t, sent, receiver)
	require.Less(t, time.Since(started), 5*time.Second, "SIEM không chờ nguồn IoC")
	rule := testRule("Kho", "truc@example.test")
	e.send(t, rule, e.testMatch(rule, 5, "gấp"))
	e.waitMails(t, 1)
	// Đối chứng: hai lượt vẫn đang giữ việc, nên các phép trên đã chạy trong lúc nguồn còn treo.
	var held int
	require.NoError(t, p.admin.QueryRowContext(t.Context(), `SELECT count(*) FROM ioc_source_state WHERE claim_id IS NOT NULL`).Scan(&held))
	require.Equal(t, 2, held)
}
