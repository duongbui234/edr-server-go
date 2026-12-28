package integration

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/health"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Seam của ticket 03 Phase 3: đầu vào là sự kiện trong kho (do Event sink ghi, hoặc
// test ghi bằng tài khoản của Event sink), đầu ra là bản tin trên topic alert, đọc
// bằng đúng hợp đồng mà Alert Management dùng. Kho, PostgreSQL và Redpanda là bản
// thật; Agent Management là một máy chủ gRPC mTLS giả, vì test cần tự đổi phạm vi chặn.

// certutilRuleID là ID cố định của luật certutil mà lệnh seed tạo.
var certutilRuleID = uuid.MustParse("6f1c2b7e-0d5a-4e39-9b64-2c8d71a5e301")

// certutilQuery là truy vấn của luật mẫu đó (LLD 06.16 mục 2).
const certutilQuery = `class_uid=1007 activity_id=1 process.cmd_line="*certutil*" process.cmd_line="*urlcache*"`

// Ca 1 tới 3 của LLD 06.16 mục 13, trên đúng đường của lab: lô thô của Agent giả lập →
// Event normalize → Event sink → kho → engine → topic alert, với luật do lệnh seed tạo.
//
// Luật thứ hai cùng truy vấn nhưng không có cooldown đóng vai cái cân: luật mẫu im
// lặng 5 phút giữa hai bản tin nên một mình nó không cho thấy số lần bị đếm thừa.
func TestCertutilOnKT05BecomesOneAlert(t *testing.T) {
	requireEventNormalize(t)
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	t.Setenv("EDR_DETECTION_ENGINE_DATABASE_URL", lab.cfg.DatabaseURL)
	t.Setenv("EDR_DETECTION_ENGINE_CLICKHOUSE_URL", lab.cfg.ClickHouseURL)
	t.Setenv("EDR_DETECTION_ENGINE_CLICKHOUSE_PASSWORD", lab.cfg.ClickHousePassword)
	t.Setenv("EDR_DETECTION_ENGINE_CLICKHOUSE_CA_FILE", lab.cfg.ClickHouseCAFile)
	require.NoError(t, detectionengine.Seed(t.Context()))
	require.NoError(t, detectionengine.Seed(t.Context()), "Compose chạy lại lệnh này ở mỗi lần khởi động")
	scale := lab.rule(t, certutilQuery)
	lab.pauseForwardRules(t) // Cuối bài đếm matches_total của đúng hai luật certutil.
	stop := lab.start(t)

	kt05, second, marker := uuid.NewString(), uuid.NewString(), uuid.NewString()
	first := certutilBatch(t, kt05, 1)
	produceRawEnvelopes(t, first)
	messages := lab.waitCount(t, certutilRuleID, 3)
	require.Len(t, messages, 1, "ba sự kiện trong một lô là một bản tin")
	m := messages[0]
	require.Equal(t, "Tải tệp bằng certutil -urlcache", m.Title)
	require.Equal(t, alertcontract.SourceRule, m.Source)
	require.Equal(t, alertcontract.SeverityHigh, m.Severity)
	require.Equal(t, []string{"T1105"}, m.Attacks)
	require.False(t, m.Update)
	require.Equal(t, kt05, m.EntityValue)
	require.Len(t, m.Agents, 1)
	require.Equal(t, "KT-05", m.Agents[0].Hostname)
	require.Equal(t, first.GetGroupId(), m.Agents[0].GroupID.String())
	require.Equal(t, 10*time.Second, m.LastSeen.Sub(m.FirstSeen), "giờ phát sinh trên Máy, không phải giờ nhận")
	var evidence []string
	for _, e := range m.Evidence {
		evidence = append(evidence, e.EventID.String())
	}
	require.ElementsMatch(t, []string{eventIDFor(kt05, goldenEpoch, 1, 1), eventIDFor(kt05, goldenEpoch, 1, 2), eventIDFor(kt05, goldenEpoch, 1, 3)}, evidence)
	lab.waitCount(t, scale, 3)

	// Phát lại đúng lô đó: kho có bản sao vật lý, cảnh báo thì không đổi.
	produceRawEnvelopes(t, first)
	store.waitPhysicalRows(t, kt05, 6, 45*time.Second)
	lab.caughtUp(t, scale, processRow(marker, 1, time.Now(), "certutil -urlcache"))
	require.Len(t, aboutAgent(lab.alerts(t, scale), kt05), 1, "phát lại không sinh bản tin mới")
	require.Len(t, aboutAgent(lab.alerts(t, certutilRuleID), kt05), 1)

	// Sự kiện tới trong lúc engine dừng: chạy lại thì có đủ.
	stop()
	produceRawEnvelopes(t, certutilBatch(t, kt05, 4), certutilBatch(t, second, 1))
	store.waitPhysicalRows(t, kt05, 9, 45*time.Second)
	store.waitPhysicalRows(t, second, 3, 45*time.Second)
	lab.start(t)
	lab.waitCount(t, scale, 3+1+3+3)
	lab.waitCount(t, certutilRuleID, 3+1+3) // Ba sự kiện mới của KT-05 đang chờ hết cooldown 5 phút.
	later := aboutAgent(lab.alerts(t, scale), kt05)
	require.Len(t, later, 2)
	require.Equal(t, later[0].AlertID, later[1].AlertID, "cùng một cảnh báo, thêm ba lần")
	require.True(t, later[1].Update)

	// Mọi số đo của mục 12 có mặt. compact_reads_total có ngay từ đầu với giá trị 0 ở
	// từng làn, để cảnh báo trên số đo này không phải chờ lần đọc gọn đầu tiên.
	for _, name := range []string{
		"horizon_lag_seconds", "scan_lag_seconds", "scan_duration_seconds", "matches_total", "outbox_waiting", "outbox_oldest_seconds",
		"compact_reads_total",
	} {
		_, ok := lab.metric(t, "edr_detection_"+name, nil)
		require.True(t, ok, name)
	}
	matches, _ := lab.metric(t, "edr_detection_matches_total", map[string]string{"mode": "alert"})
	require.InDelta(t, 12, matches, 0, "sáu sự kiện của lần chạy này, qua hai luật") // Bản đầu tính lại từ 0 khi khởi động.
}

// Hai cách sự kiện tới muộn đều không bị bỏ sót (LLD 06.16 mục 4.1). Máy mất mạng ba
// ngày rồi gửi bù: luật đi theo giờ ghi kho nên vẫn thấy. INSERT chạy hơn 4 giây: dòng
// của nó mang giờ ghi kho cũ hơn lúc nó hiện ra, trong khi các INSERT nhanh vẫn chạy.
func TestEngineMissesNoEventThatArrivesLate(t *testing.T) {
	t.Parallel()
	store := startEventStore(t, eventStoreOptions{}) // Kho riêng: test làm chậm đường ghi của nó.
	lab := newEngineLab(t, store)
	rule := lab.rule(t, certutilQuery)
	lab.start(t)

	offline, slow, fast := uuid.NewString(), uuid.NewString(), uuid.NewString()
	happened := time.Now().UTC().Add(-3 * 24 * time.Hour).Truncate(time.Millisecond)
	store.insertAsSink(t, processRow(offline, 1, happened, "certutil -urlcache"))
	require.Equal(t, happened, lab.waitCount(t, rule, 1)[0].FirstSeen)

	// Mỗi lần gọi thêm 0,1 giây cho mỗi dòng. Kho không cho một hàm ngủ quá 3 giây
	// trong một khối, nên phải hai hàm mới đủ 4 giây.
	slowDownStoreWrites(t, store)
	slowDownStoreWrites(t, store)
	const slowRows = 21
	rows := make([]eventStoreRow, slowRows)
	for i := range rows {
		rows[i] = processRow(slow, int64(i+1), time.Now(), "certutil -urlcache")
	}
	start, written := time.Now(), make(chan error, 1)
	go func() { written <- store.insertRows(t.Context(), rows...) }()
	require.Eventually(t, func() bool { return store.horizon(t).Running > 0 }, 10*time.Second, 10*time.Millisecond, "INSERT chậm phải đang chạy")
	const fastRows = 5
	for i := range fastRows {
		store.insertAsSink(t, processRow(fast, int64(i+1), time.Now(), "certutil -urlcache"))
	}
	require.NoError(t, <-written)
	require.Greater(t, time.Since(start), 4*time.Second)
	lab.waitCount(t, rule, 1+slowRows+fastRows)
}

// Cửa sổ gộp bắt đầu lúc 03:00 giờ Việt Nam: hai sự kiện của cùng một Máy, trước và
// sau mốc đó, là hai cảnh báo (LLD 06.16 mục 8.1).
func TestEngineStartsNewAlertAtThreeInTheMorning(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	agent := uuid.NewString()
	rule := lab.rule(t, certutilQuery+" edr.agent_id="+agent)
	lab.start(t)

	yesterday := time.Now().UTC().AddDate(0, 0, -1)
	three := time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), 20, 0, 0, 0, time.UTC) // 03:00 giờ Việt Nam là 20:00 UTC hôm trước.
	store.insertAsSink(t, processRow(agent, 1, three.Add(-time.Minute), "certutil -urlcache"))
	before := lab.waitCount(t, rule, 1)
	store.insertAsSink(t, processRow(agent, 2, three, "certutil -urlcache"))
	both := lab.waitCount(t, rule, 2)
	require.Len(t, both, 2)
	require.Equal(t, before[0].AlertID, both[0].AlertID)
	require.NotEqual(t, both[0].AlertID, both[1].AlertID)
	require.False(t, both[1].Update, "cảnh báo mới, không phải cập nhật của cảnh báo cũ")
}

// Kho, PostgreSQL hay Redpanda dừng rồi chạy lại: engine tự làm tiếp, sự kiện tới
// trong lúc đó không mất và không được báo hai lần.
func TestEngineRecoversWhenAStoreComesBack(t *testing.T) {
	t.Parallel()
	requireEventSink(t)
	for _, tt := range []struct {
		name string
		link func(*engineLab) *breaker
	}{
		{"kho sự kiện", func(l *engineLab) *breaker { return l.storeLink }},
		{"PostgreSQL", func(l *engineLab) *breaker { return l.databaseLink }},
		{"Redpanda", func(l *engineLab) *breaker { return l.brokerLink }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			lab := newEngineLab(t, requireEventSink(t).store)
			agent := uuid.NewString()
			rule := lab.rule(t, certutilQuery+" edr.agent_id="+agent)
			lab.start(t)
			event := func(seq int64) { lab.store.insertAsSink(t, processRow(agent, seq, time.Now(), "certutil -urlcache")) }
			event(1)
			lab.waitCount(t, rule, 1)
			// Bản tin đã ở trên topic chưa có nghĩa engine đã ghi "đã gửi". Ngắt đúng khe đó thì engine gửi lại đúng bản cũ,
			// cùng ID, như thiết kế (06.16 mục 6 bước 6; Alert Management bỏ bản trùng), và waitCount dưới đây tính là trùng.
			lab.waitPublished(t)

			link := tt.link(lab)
			link.cut()
			event(2)
			link.waitRefused(t, 2) // Lần thứ hai nghĩa là engine đã lỗi, chờ rồi thử lại.
			event(3)
			require.Len(t, lab.alerts(t, rule), 1, "đang ngắt thì chưa có gì tới được topic")
			link.restore()
			lab.waitCount(t, rule, 3)
			event(4)
			lab.waitCount(t, rule, 4)
		})
	}
}

// Một luật hỏng chỉ làm hỏng chính nó: luật khác vẫn báo, Event sink vẫn ghi được, và
// luật hỏng giữ nguyên mốc nên sửa xong thì thấy cả sự kiện đã tới trong lúc hỏng.
func TestBrokenRuleOnlyStopsItself(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	agent := uuid.NewString()
	good := lab.rule(t, certutilQuery+" edr.agent_id="+agent)
	broken := lab.rule(t, `process.cmd_line="*certutil`) // Thiếu dấu nháy đóng: không dịch được.
	lab.start(t)

	for seq := range int64(3) {
		store.insertAsSink(t, processRow(agent, seq+1, time.Now(), "certutil -urlcache"))
		lab.waitCount(t, good, seq+1)
	}
	require.Eventually(t, func() bool {
		failures, _ := lab.metric(t, "edr_detection_rule_failures_total", map[string]string{"code": "QUERY_INVALID"})
		return failures >= 2
	}, 30*time.Second, 100*time.Millisecond, "lỗi phải tính cho luật, không coi là hạ tầng lỗi")
	require.Empty(t, lab.alerts(t, broken))

	_, err := lab.db.ExecContext(t.Context(), `UPDATE rule_version SET query = $2 WHERE rule_id = $1`, broken, certutilQuery+" edr.agent_id="+agent)
	require.NoError(t, err)
	_, err = lab.db.ExecContext(t.Context(), `UPDATE scan_task SET next_run_at = clock_timestamp() WHERE rule_id = $1`, broken) // Khỏi chờ hết khoảng nghỉ của luật lỗi.
	require.NoError(t, err)
	lab.waitCount(t, broken, 3)
}

// Dịch vụ chạy thật trả danh sách luật cho API Gateway qua cổng gRPC, với tình
// trạng chạy lấy từ lượt quét thật và đồng hồ kho: luật chạy tốt không bị báo
// chậm, luật hỏng hiện mã lỗi.
func TestEngineServesRulesToAPIGateway(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	good := lab.rule(t, certutilQuery+" edr.agent_id="+uuid.NewString())
	broken := lab.rule(t, `process.cmd_line="*certutil`) // Thiếu dấu nháy đóng: không dịch được.
	lab.start(t)

	conn, err := loadInternalIdentity(t, lab.identities, mtls.APIGateway).Dial(lab.cfg.GRPCAddr, mtls.DetectionEngine)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	client := dev1.NewDetectionEngineServiceClient(conn)
	actor := &am.AdminActor{UserId: uuid.NewString(), Role: "read_only", Ip: "192.0.2.7", AllGroups: true}

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		resp, err := client.ListRules(t.Context(), &dev1.ListRulesRequest{Actor: actor})
		// Hai luật của test và ba luật đi kèm server do dịch vụ tự tạo: "Cảnh báo tại
		// máy", "Can thiệp Agent" và "Tình trạng phát hiện".
		if !assert.NoError(c, err) || !assert.Len(c, resp.GetRules(), 5) {
			return
		}
		rules := map[string]*dev1.Rule{}
		for _, r := range resp.GetRules() {
			rules[r.GetRuleId()] = r
		}
		ok, failing := rules[good.String()].GetHealth(), rules[broken.String()].GetHealth()
		assert.NotNil(c, ok.GetLastOkAt(), "luật tốt đã chạy")
		assert.Zero(c, ok.GetFailures())
		assert.False(c, ok.GetBehind())
		assert.Positive(c, failing.GetFailures())
		assert.Equal(c, "QUERY_INVALID", failing.GetLastError())
	}, 30*time.Second, 100*time.Millisecond)
}

// Dịch vụ chạy thật tự báo khi việc phát hiện gặp sự cố (mục 8.3): lúc khởi động nó
// tạo luật "Tình trạng phát hiện", thấy mốc của một luật chậm hơn giờ kho và đưa cảnh
// báo tới topic alert. Luật đó hiện trên trang Luật và không tạm dừng được.
func TestEngineReportsWhenItFallsBehind(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	lab.rule(t, certutilQuery+" edr.agent_id="+uuid.NewString())
	// Như thể dịch vụ vừa dừng 10 phút.
	_, err := lab.db.ExecContext(t.Context(), `UPDATE scan_task SET scan_from = scan_from - interval '10 minutes',
		live_since = live_since - interval '10 minutes', version_since = version_since - interval '10 minutes'`)
	require.NoError(t, err)
	lab.start(t)

	// Mọi engine của gói test dùng chung topic, và cùng tình huống thì cùng alert_id, nên
	// tìm bản tin của lab này qua ID trong outbox của chính nó.
	var occurrence uuid.UUID
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.NoError(c, lab.db.QueryRowContext(t.Context(), `SELECT o.occurrence_id FROM alert_outbox o JOIN alert_group g USING (alert_id)
			WHERE g.rule_id = $1 AND g.entity = 'horizon' AND o.published_at IS NOT NULL`, ledger.HealthRuleID).Scan(&occurrence))
	}, 30*time.Second, 100*time.Millisecond)
	messages := lab.alerts(t, ledger.HealthRuleID)
	i := slices.IndexFunc(messages, func(m alertcontract.Message) bool { return m.OccurrenceID == occurrence })
	require.GreaterOrEqual(t, i, 0, "bản tin phải tới topic alert")
	require.Equal(t, alertcontract.SourceSystem, messages[i].Source)
	require.Equal(t, []string{"edr.check"}, messages[i].EntityFields)

	conn, err := loadInternalIdentity(t, lab.identities, mtls.APIGateway).Dial(lab.cfg.GRPCAddr, mtls.DetectionEngine)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	client := dev1.NewDetectionEngineServiceClient(conn)
	actor := &am.AdminActor{UserId: uuid.NewString(), Role: "soc_analyst", Ip: "192.0.2.7", AllGroups: true}
	resp, err := client.GetRule(t.Context(), &dev1.GetRuleRequest{Actor: actor, RuleId: ledger.HealthRuleID.String()})
	require.NoError(t, err)
	health := resp.GetRule()
	require.Equal(t, "system", health.GetSource())
	require.Equal(t, dev1.RuleMode_RULE_MODE_ALERT, health.GetMode(), "luôn bật")
	_, err = client.SetRuleMode(t.Context(), &dev1.SetRuleModeRequest{
		Actor: actor, RuleId: health.GetRuleId(), ExpectedChangeSeq: health.GetChangeSeq(), Mode: dev1.RuleMode_RULE_MODE_PAUSED,
	})
	require.Equal(t, "RULE_MODE_NOT_ALLOWED", rpcerr.Reason(err))
}

// Dữ liệu bị chặn sau khôi phục (ADR 0008) không sinh cảnh báo nào cho tới khi người
// quản trị gỡ chặn. Lúc gỡ, sổ khớp ghi lại khoảng chưa xét và engine tự quét bù nó
// (mục 4.6, 7).
func TestEngineIgnoresHeldRecordsUntilReleased(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	held, free := uuid.NewString(), uuid.NewString()
	rule := lab.rule(t, certutilQuery+" edr.agent_id IN ("+held+", "+free+")")
	epoch, err := hex.DecodeString(processRow(held, 1, time.Now(), "").QueueEpoch)
	require.NoError(t, err)
	lab.agents.set(&am.UplinkHold{AgentId: held, Stream: uplinkv1.Stream_STREAM_TELEMETRY, QueueEpoch: epoch, FirstSeq: 1, LastSeq: 10})
	lab.start(t)

	store.insertAsSink(t, processRow(held, 1, time.Now(), "certutil -urlcache"), processRow(held, 10, time.Now(), "certutil -urlcache"),
		processRow(held, 11, time.Now(), "certutil -urlcache")) // Số 11 nằm ngoài khoảng bị chặn.
	lab.waitCount(t, rule, 1)
	lab.caughtUp(t, rule, processRow(free, 1, time.Now(), "certutil -urlcache"))
	messages := lab.waitCount(t, rule, 2)
	require.Len(t, messages[0].Evidence, 1)
	require.Equal(t, eventIDFor(held, "00112233445566778899aabbccddeeff", 1, 11), messages[0].Evidence[0].EventID.String())

	lab.agents.set()
	lab.waitCount(t, rule, 4) // Số 1 và số 10 vừa gỡ được quét bù.
	// Số đo edr_detection_gaps bỏ khoảng đã quét xong, nên đọc thẳng việc quét.
	require.Eventually(t, func() bool {
		var done int
		err := lab.db.QueryRowContext(t.Context(), `SELECT count(*) FROM scan_task WHERE rule_id = $1 AND reason = 'released' AND state = 'done'`,
			rule).Scan(&done)
		return err == nil && done == 1
	}, 30*time.Second, 100*time.Millisecond, "phần vừa gỡ phải thành đúng một khoảng trống, quét xong")
	store.insertAsSink(t, processRow(held, 5, time.Now(), "certutil -urlcache")) // Cùng dải số, tới sau khi gỡ.
	lab.waitCount(t, rule, 5)
}

// engineLab là môi trường của một Detection engine: database riêng, và một cầu ngắt
// trước mỗi kho để test ngắt được kho của riêng engine này.
type engineLab struct {
	store  *eventStore
	db     *sql.DB // Superuser trên database của engine: tạo luật.
	cfg    detectionengine.Config
	agents *fakeAgentManagement
	from   int64 // Offset của topic alert lúc dựng lab; bản tin cũ hơn là của test khác.

	storeLink, databaseLink, brokerLink *breaker

	identities string // Thư mục chứng chỉ nội bộ, để test dựng bên gọi cổng gRPC của engine.

	metrics *prometheus.Registry // Số đo của lần chạy gần nhất.
}

// newEngineLab dựng môi trường trên kho store, chưa chạy engine. Bản tin đi lên
// broker dùng chung của gói test.
func newEngineLab(t *testing.T, store *eventStore) *engineLab {
	t.Helper()
	requireAlertTopic(t)
	database := engineDatabase(t)
	l := &engineLab{store: store, agents: &fakeAgentManagement{}, from: alertTopicEnd(t)}
	admin, err := postgres.Open(t.Context(), engineDSN(t, database, "postgres"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	l.db = admin

	target, err := url.Parse(store.httpURL)
	require.NoError(t, err)
	front := httptest.NewTLSServer(httputil.NewSingleHostReverseProxy(target)) // Engine chỉ nối kho bằng TLS, còn container thử mở HTTP.
	t.Cleanup(front.Close)
	ca := filepath.Join(t.TempDir(), "store-ca.crt")
	require.NoError(t, os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: front.Certificate().Raw}), 0o600))
	l.storeLink = newBreaker(t, front.Listener.Addr().String())

	runtime, err := url.Parse(engineDSN(t, database, "detection_engine_runtime"))
	require.NoError(t, err)
	l.databaseLink = newBreaker(t, runtime.Host)
	runtime.Host = l.databaseLink.addr
	l.brokerLink = newBreaker(t, eventBrokers[0])

	identities := t.TempDir()
	require.NoError(t, agentmanagement.ProvisionInternalCA(t.TempDir(), identities, time.Now()))
	l.identities = identities
	mine := filepath.Join(identities, mtls.DetectionEngine)
	inbound := filepath.Join(mine, mtls.ServerPairDir) // Cặp nhận lời gọi của API Gateway.
	l.cfg = detectionengine.Config{
		StoreConfig: detectionengine.StoreConfig{
			DatabaseURL: runtime.String(), ClickHouseURL: "https://" + l.storeLink.addr,
			ClickHousePassword: store.detectionPassword, ClickHouseCAFile: ca,
		},
		AgentManagementAddr: l.agents.serve(t, loadInternalIdentity(t, identities, mtls.AgentManagement)),
		KafkaBrokers:        eventBrokers,
		InternalCAFile:      filepath.Join(mine, "ca.crt"),
		InternalCertFile:    filepath.Join(mine, "tls.crt"),
		InternalKeyFile:     filepath.Join(mine, "tls.key"),
		MaxSlice:            5 * time.Minute, MaxMatches: 5000, AlertMatches: 1000, DailyMatches: 50000, GroupStart: "20:00", // Mặc định của mục 12.
		InternalServerCertFile: filepath.Join(inbound, "tls.crt"),
		InternalServerKeyFile:  filepath.Join(inbound, "tls.key"),
	} // GRPCAddr do start đặt, mỗi lần khởi động một cổng.
	l.cfg.ShutdownTimeout = 15 * time.Second
	return l
}

// start chạy engine như một lần khởi động dịch vụ. Trả hàm dừng: huỷ ctx rồi chờ
// Run trả về, và đòi nó dừng êm. Test không gọi thì lab tự dừng lúc dọn. Mỗi lần
// khởi động đổi l.cfg.GRPCAddr, nên client gRPC phải được dựng sau lần start đó.
func (l *engineLab) start(t *testing.T) (stop func()) {
	t.Helper()
	// Cổng gRPC của engine phải biết trước để test gọi tới: xin một cổng trống rồi trả
	// lại cho Run mở. Xin ở đây, không ở lúc dựng lab: trong lúc engine dừng, một kết
	// nối khác trên máy có thể lấy mất cổng cũ và lần khởi động sau không mở được.
	free, err := net.Listen("tcp", "127.0.0.1:0") // Cổng 0: hệ điều hành tự chọn cổng trống.
	require.NoError(t, err)
	require.NoError(t, free.Close())
	l.cfg.GRPCAddr = free.Addr().String()
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	l.metrics = prometheus.NewRegistry()
	rt := &app.Runtime{Log: slog.New(slog.NewTextHandler(t.Output(), nil)), Health: health.New(), Metrics: l.metrics}
	done := make(chan error, 1)
	go func() {
		// Broker quảng bá địa chỉ của chính nó, nên client chỉ đi qua cầu ngắt khi mọi
		// lần nối đều bị đổi hướng tới đó.
		done <- detectionengine.Run(ctx, rt, l.cfg, kgo.Dialer(func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, l.brokerLink.addr)
		}))
	}()
	stop = sync.OnceFunc(func() {
		cancel()
		select {
		case err := <-done:
			require.NoError(t, err, "engine phải dừng êm")
		case <-time.After(l.cfg.ShutdownTimeout):
			t.Error("engine không dừng trong EDR_SHUTDOWN_TIMEOUT")
		}
	})
	t.Cleanup(stop)
	return stop
}

// rule tạo một luật lọc đang bật cảnh báo, chạy mỗi giây, có mốc là giờ hiện tại của
// kho. cooldown 0 giây làm mỗi lần thêm sự kiện mới thành một bản tin ngay, nên một
// lần đếm thừa sẽ lộ ra trên topic.
func (l *engineLab) rule(t *testing.T, query string) uuid.UUID {
	t.Helper()
	id, from := uuid.New(), l.store.horizon(t).Horizon
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO rule (rule_id, source, name, mode, version) VALUES ($1, 'soc', 'Luật thử', 'alert', 1)`, []any{id}},
		{`INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, group_seconds, cooldown_seconds, severity_id, risk_score, created_by)
			VALUES ($1, 1, 'pipe', $2, 1, 0, 'entity', 86400, 0, 3, 50, 'test')`, []any{id, query}},
		{`INSERT INTO scan_task (task_id, rule_id, kind, state, scan_from, live_since, version_since) VALUES ($1, $2, 'live', 'active', $3, $3, $3)`, []any{uuid.New(), id, from}},
	} {
		_, err := l.db.ExecContext(t.Context(), stmt.sql, stmt.args...)
		require.NoError(t, err)
	}
	return id
}

// pauseForwardRules tạo trước hai luật chuyển điều Agent báo lên rồi tạm dừng chúng,
// trước khi engine chạy. Kho dùng chung nhận cả phát hiện mà test chạy song song đẩy
// vào, nên bài nào đếm số đo của engine không được để hai luật này khớp.
func (l *engineLab) pauseForwardRules(t *testing.T) {
	t.Helper()
	recorder := audit.New(detectionengine.Name, slog.New(slog.NewTextHandler(t.Output(), nil)), prometheus.NewRegistry())
	created, err := ledger.New(l.db, ledger.Options{}).EnsureForwardRules(t.Context(), l.store.horizon(t).Horizon, recorder)
	require.NoError(t, err)
	require.Equal(t, 2, created)
	for _, stmt := range []string{
		`UPDATE rule SET mode = 'paused', resume_mode = 'alert' WHERE source = 'system'`,
		`UPDATE scan_task SET state = 'stopped' WHERE rule_id IN (SELECT rule_id FROM rule WHERE source = 'system')`,
	} {
		_, err := l.db.ExecContext(t.Context(), stmt)
		require.NoError(t, err)
	}
}

// alerts đọc mọi bản tin của luật rule trên topic từ lúc dựng lab, theo thứ tự ghi.
// Bản tin mà hợp đồng không nhận làm test đỏ: Alert Management cũng sẽ từ chối nó.
func (l *engineLab) alerts(t *testing.T, rule uuid.UUID) []alertcontract.Message {
	t.Helper()
	var out []alertcontract.Message
	for _, r := range readWholeTopic(t, alertcontract.Topic, l.from) {
		m, err := alertcontract.Decode(r)
		require.NoError(t, err)
		if m.RuleID == rule {
			out = append(out, m)
		}
	}
	return out
}

// waitPublished chờ tới khi engine đã ghi "đã gửi" cho mọi bản tin trong outbox. Chỉ từ lúc đó việc ngắt một đường nối
// mới không làm bản nào bị gửi lại.
func (l *engineLab) waitPublished(t *testing.T) {
	t.Helper()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		var pending int
		assert.NoError(c, l.db.QueryRowContext(t.Context(), `SELECT count(*) FROM alert_outbox WHERE published_at IS NULL`).Scan(&pending))
		assert.Zero(c, pending, "còn bản tin chưa ghi là đã gửi")
	}, 30*time.Second, 100*time.Millisecond)
}

// waitCount chờ tới khi các bản tin của luật rule cộng đủ want sự kiện, rồi trả các
// bản tin đó. Nhiều hơn want, hoặc một bản tin gửi hai lần, thì test đỏ.
func (l *engineLab) waitCount(t *testing.T, rule uuid.UUID, want int64) []alertcontract.Message {
	t.Helper()
	for deadline := time.Now().Add(45 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		messages := l.alerts(t, rule)
		seen := make(map[uuid.UUID]bool)
		var total int64
		for _, m := range messages {
			require.False(t, seen[m.OccurrenceID], "bản tin %s có hai lần trên topic", m.OccurrenceID)
			seen[m.OccurrenceID] = true
			total += m.Count
		}
		if total >= want {
			require.Equal(t, want, total, "số sự kiện trong các bản tin")
			return messages
		}
		require.True(t, time.Now().Before(deadline), "mới có %d sự kiện trong cảnh báo, cần %d", total, want)
	}
}

// caughtUp chờ tới khi luật rule đã xét mọi sự kiện ghi kho trước lời gọi này và gửi
// xong bản tin của chúng: ghi thêm một sự kiện khớp luật từ một Máy khác rồi chờ cảnh
// báo của Máy đó. Nhờ vậy test nói được "không có bản tin mới" mà không phải ngủ.
//
// Tham số row là sự kiện đánh dấu; Máy của nó phải khác mọi Máy khác trong test.
func (l *engineLab) caughtUp(t *testing.T, rule uuid.UUID, row eventStoreRow) {
	t.Helper()
	l.store.insertAsSink(t, row)
	for deadline := time.Now().Add(45 * time.Second); len(aboutAgent(l.alerts(t, rule), row.AgentID)) == 0; time.Sleep(100 * time.Millisecond) {
		require.True(t, time.Now().Before(deadline), "sự kiện đánh dấu chưa thành cảnh báo")
	}
}

// metric trả giá trị của một số đo ở lần chạy hiện tại, cộng mọi dòng có nhãn khớp
// labels. Trả false khi chưa có số đo đó.
func (l *engineLab) metric(t *testing.T, name string, labels map[string]string) (float64, bool) {
	t.Helper()
	families, err := l.metrics.Gather()
	require.NoError(t, err)
	total, found := 0.0, false
	for _, f := range families {
		if f.GetName() != name {
			continue
		}
		for _, m := range f.GetMetric() {
			if !slices.ContainsFunc(m.GetLabel(), func(p *dto.LabelPair) bool {
				want, asked := labels[p.GetName()]
				return asked && want != p.GetValue()
			}) {
				total, found = total+m.GetCounter().GetValue()+m.GetGauge().GetValue()+float64(m.GetHistogram().GetSampleCount()), true
			}
		}
	}
	return total, found
}

// aboutAgent giữ các bản tin có bản cài agent.
func aboutAgent(messages []alertcontract.Message, agent string) []alertcontract.Message {
	return slices.DeleteFunc(slices.Clone(messages), func(m alertcontract.Message) bool {
		return !slices.ContainsFunc(m.Agents, func(a alertcontract.Agent) bool { return a.ID.String() == agent })
	})
}

// processRow dựng một dòng events_raw: tiến trình của bản cài agent chạy với dòng
// lệnh cmdLine lúc at. seq quyết định event_id.
func processRow(agent string, seq int64, at time.Time, cmdLine string) eventStoreRow {
	row := testStoreRow(agent, uuid.NewSHA1(uuid.NameSpaceOID, []byte(agent)).String(), 1, seq, time.Now().UTC())
	row.Time, row.ClassUID, row.ActivityID, row.UserName, row.SrcIP = formatStoreTime(at), 1007, 1, nil, nil
	row.Raw = fmt.Sprintf(`{"process":{"cmd_line":%q}}`, cmdLine)
	return row
}

// fakeAgentManagement trả phạm vi chặn do test đặt, qua đúng RPC và danh tính mTLS
// của Agent Management. Các RPC khác trả Unimplemented.
type fakeAgentManagement struct {
	am.UnimplementedAgentAdministrationServiceServer
	mu    sync.Mutex
	holds []*am.UplinkHold
}

// GetUplinkHolds trả ảnh chụp đủ của các khoảng đang chặn.
func (f *fakeAgentManagement) GetUplinkHolds(context.Context, *am.GetUplinkHoldsRequest) (*am.GetUplinkHoldsResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return &am.GetUplinkHoldsResponse{Complete: true, Holds: slices.Clone(f.holds)}, nil
}

// set thay toàn bộ phạm vi chặn.
func (f *fakeAgentManagement) set(holds ...*am.UplinkHold) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.holds = holds
}

// serve mở cổng gRPC bằng danh tính id, chỉ nhận Detection engine. Trả địa chỉ.
func (f *fakeAgentManagement) serve(t *testing.T, id *mtls.Identity) string {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer(grpc.Creds(credentials.NewTLS(id.ServerTLS(mtls.DetectionEngine))))
	am.RegisterAgentAdministrationServiceServer(server, f)
	go func() { _ = server.Serve(listener) }() // Lỗi duy nhất là listener đóng lúc dọn.
	t.Cleanup(server.Stop)
	return listener.Addr().String()
}

// breaker là cầu ngắt TCP đặt giữa engine và một kho. Lúc ngắt, mọi kết nối đang mở
// bị đóng và kết nối mới bị đóng ngay, giống tiến trình của kho đã chết. Kho thật vẫn
// chạy, nên các test khác dùng chung kho không bị ảnh hưởng.
type breaker struct {
	addr   string // Địa chỉ engine nối vào.
	target string // Địa chỉ thật của kho.

	mu      sync.Mutex
	down    bool
	refused int                // Số lần nối bị từ chối kể từ lần ngắt gần nhất.
	conns   map[io.Closer]bool // Hai đầu của mọi kết nối đang mở.
}

// newBreaker mở cầu tới target, đang thông.
func newBreaker(t *testing.T, target string) *breaker {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	b := &breaker{addr: listener.Addr().String(), target: target, conns: make(map[io.Closer]bool)}
	t.Cleanup(func() { _ = listener.Close(); b.cut() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return // listener đã đóng.
			}
			go b.bridge(conn)
		}
	}()
	return b
}

// bridge nối conn với kho tới khi một đầu đóng, hoặc đóng conn ngay khi đang ngắt.
func (b *breaker) bridge(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	upstream, err := net.DialTimeout("tcp", b.target, 5*time.Second)
	if err != nil {
		return
	}
	defer func() { _ = upstream.Close() }()
	b.mu.Lock()
	if b.down {
		b.refused++
		b.mu.Unlock()
		return
	}
	b.conns[conn], b.conns[upstream] = true, true
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.conns, conn)
		delete(b.conns, upstream)
	}()
	closed := make(chan struct{}, 2)
	pipe := func(dst io.Writer, src io.Reader) { _, _ = io.Copy(dst, src); closed <- struct{}{} } // Lỗi copy chỉ có nghĩa là một đầu đã đóng.
	go pipe(upstream, conn)
	go pipe(conn, upstream)
	<-closed
}

// cut ngắt cầu.
func (b *breaker) cut() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.down, b.refused = true, 0
	for c := range b.conns {
		_ = c.Close()
	}
}

// restore nối lại cầu.
func (b *breaker) restore() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.down = false
}

// waitRefused chờ tới khi engine đã thử nối lại ít nhất n lần trong lúc ngắt, tức nó
// đã thấy kho dừng và đang ở vòng thử lại.
func (b *breaker) waitRefused(t *testing.T, n int) {
	t.Helper()
	require.Eventually(t, func() bool {
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.refused >= n
	}, 45*time.Second, 50*time.Millisecond, "engine phải thử nối lại kho đang dừng")
}

// engineSchema dựng bảng của Detection engine trong database mẫu một lần cho cả gói.
var engineSchema struct {
	once sync.Once
	err  error
}

// engineDSN trả chuỗi kết nối tới database bằng role, trên PostgreSQL dùng chung.
func engineDSN(t *testing.T, database, role string) string {
	t.Helper()
	address, err := url.Parse(managementRuntimeURL)
	require.NoError(t, err)
	address.Path, address.User = "/"+database, url.UserPassword(role, "test-only-password")
	return address.String()
}

// engineDatabase tạo một database của Detection engine cho test hiện tại, chép từ bản
// mẫu đã chạy migration bằng role migration. Trả tên database.
func engineDatabase(t *testing.T) string {
	t.Helper()
	const template = "edr_detection_engine" // provision.sh tạo sẵn cùng hai role của dịch vụ.
	migration := engineDSN(t, template, "detection_engine_migration")
	engineSchema.once.Do(func() {
		var owner *sql.DB
		if owner, engineSchema.err = postgres.Open(context.Background(), migration); engineSchema.err != nil {
			return
		}
		engineSchema.err = detectionengine.Migrate(context.Background(), owner)
		_ = owner.Close() // PostgreSQL không chép được bản mẫu khi còn ai nối vào nó.
	})
	require.NoError(t, engineSchema.err)
	server, err := postgres.Open(t.Context(), engineDSN(t, "postgres", "postgres"))
	require.NoError(t, err)
	defer func() { _ = server.Close() }()
	name := "engine_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = server.ExecContext(t.Context(), "CREATE DATABASE "+name+" TEMPLATE "+template+" OWNER detection_engine_migration")
	require.NoError(t, err)
	return name
}

// requireAlertTopic tạo topic alert trên broker dùng chung nếu chưa có.
func requireAlertTopic(t *testing.T) {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(eventBrokers...))
	require.NoError(t, err)
	defer client.Close()
	request := kmsg.NewPtrCreateTopicsRequest()
	topic := kmsg.NewCreateTopicsRequestTopic()
	topic.Topic, topic.NumPartitions, topic.ReplicationFactor = alertcontract.Topic, 1, 1
	request.Topics = append(request.Topics, topic)
	result, err := request.RequestWith(t.Context(), client)
	require.NoError(t, err)
	if err := kerr.ErrorForCode(result.Topics[0].ErrorCode); err != nil {
		require.ErrorIs(t, err, kerr.TopicAlreadyExists) // Test khác đã tạo.
	}
}

// alertTopicEnd trả offset kế tiếp của topic alert.
func alertTopicEnd(t *testing.T) int64 {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(eventBrokers...))
	require.NoError(t, err)
	defer client.Close()
	return topicEnd(t, t.Context(), client, alertcontract.Topic)
}

// readWholeTopic đọc partition 0 của topic trên broker dùng chung, từ offset from tới
// cuối topic lúc gọi. Không vào consumer group, nên đọc lại bao nhiêu lần cũng được.
func readWholeTopic(t *testing.T, topic string, from int64) []*kgo.Record {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	client, err := kgo.NewClient(kgo.SeedBrokers(eventBrokers...),
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{topic: {0: kgo.NewOffset().At(from)}}))
	require.NoError(t, err)
	defer client.Close()
	end := topicEnd(t, ctx, client, topic)
	var out []*kgo.Record
	for next := from; next < end; {
		fetches := client.PollFetches(ctx)
		require.NoError(t, fetches.Err(), "đọc %s tới offset %d, đang ở %d", topic, end, next)
		fetches.EachRecord(func(r *kgo.Record) { next, out = r.Offset+1, append(out, r) })
	}
	return out
}

// certutilBatch dựng lô thô mà Agent Gateway ghi lên bus cho ba sự kiện certutil của
// bản cài agent, bắt đầu từ số firstSeq. Cùng tham số là cùng event_id.
func certutilBatch(t *testing.T, agent string, firstSeq int64) *rawv1.RawUplinkBatch {
	t.Helper()
	items, err := agentsim.CertutilRecords()
	require.NoError(t, err)
	epoch, err := hex.DecodeString(goldenEpoch)
	require.NoError(t, err)
	// Giờ nhận là lúc này: TTL của kho xoá ngay dòng nhận từ quá 7 ngày trước.
	return rawEnvelope(agent, uuid.NewSHA1(uuid.NameSpaceOID, []byte(agent)).String(), "KT-05", epoch, time.Now().UnixMilli(), firstSeq, items)
}
