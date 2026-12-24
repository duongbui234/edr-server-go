package integration

// Ticket 40: sự kiện mới khớp IoC thành cảnh báo, trên đúng đường của dịch vụ: tệp CSV qua
// cổng gRPC, sự kiện trong kho, làn IoC của engine, outbox rồi topic alert.

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// randomSHA256 trả một mã băm chưa test nào dùng, vì kho sự kiện dùng chung.
func randomSHA256(t *testing.T) string {
	t.Helper()
	var b [32]byte
	_, err := rand.Read(b[:])
	require.NoError(t, err)
	return hex.EncodeToString(b[:])
}

// randomIP trả một địa chỉ IPv6 dành cho tài liệu (2001:db8::/32) chưa test nào dùng.
func randomIP(t *testing.T) string {
	t.Helper()
	b := [16]byte{0x20, 0x01, 0x0d, 0xb8}
	_, err := rand.Read(b[8:])
	require.NoError(t, err)
	return netip.AddrFrom16(b).String()
}

// seedIocRule tạo luật "Đối chiếu IoC" với mốc là giờ hiện tại của kho, như lệnh seed.
func (l *engineLab) seedIocRule(t *testing.T) {
	t.Helper()
	recorder := audit.New(detectionengine.Name, slog.New(slog.NewTextHandler(t.Output(), nil)), prometheus.NewRegistry())
	created, err := ledger.New(l.db, ledger.Options{}).EnsureIocRule(t.Context(), l.store.horizon(t).Horizon, recorder)
	require.NoError(t, err)
	require.True(t, created)
}

// importIocs nhập danh sách name qua cổng gRPC của engine đang chạy, như API Gateway. lines là
// các dòng CSV, dòng đầu là tên cột.
func (l *engineLab) importIocs(t *testing.T, name string, lines ...string) {
	t.Helper()
	conn, err := loadInternalIdentity(t, l.identities, mtls.APIGateway).Dial(l.cfg.GRPCAddr, mtls.DetectionEngine)
	require.NoError(t, err)
	defer func() { require.NoError(t, conn.Close()) }()
	request := &dev1.ImportIocListRequest{
		Actor:     &am.AdminActor{UserId: uuid.NewString(), Username: "analyst", Role: auth.RoleSOCAnalyst, Ip: "192.0.2.7", AllGroups: true},
		RequestId: uuid.NewString(), ListName: name, FileName: "nguon.csv", Content: []byte(strings.Join(lines, "\n") + "\n"),
	}
	client := dev1.NewDetectionEngineServiceClient(conn)
	// Lời gọi đầu có thể tới trước khi engine mở xong cổng.
	require.Eventually(t, func() bool {
		resp, err := client.ImportIocList(t.Context(), request)
		if err != nil {
			t.Log(err)
			return false
		}
		return resp.GetCommitted()
	}, 30*time.Second, 200*time.Millisecond)
}

// fileRow dựng sự kiện tiến trình của bản cài agent chạy một tệp mang mã băm hash.
func fileRow(agent string, seq int64, hash string) eventStoreRow {
	row := processRow(agent, seq, time.Now(), "")
	row.Raw = fmt.Sprintf(`{"process":{"file":{"hashes":[{"algorithm_id":3,"value":%q}]}}}`, hash)
	return row
}

// connectionRow dựng sự kiện kết nối của bản cài agent tới địa chỉ ip.
func connectionRow(agent string, seq int64, ip string) eventStoreRow {
	row := processRow(agent, seq, time.Now(), "")
	row.ClassUID = 4001
	row.Raw = fmt.Sprintf(`{"dst_endpoint":{"ip":%q}}`, ip)
	return row
}

// byIndicator trả bản tin của các bản cài agent theo giá trị IoC.
func byIndicator(t *testing.T, messages []alertcontract.Message, agent string) map[string][]alertcontract.Message {
	t.Helper()
	out := map[string][]alertcontract.Message{}
	for _, m := range aboutAgent(messages, agent) {
		require.NotNil(t, m.IoC, "luật IoC chỉ sinh cảnh báo có edr.ioc")
		out[m.IoC.Value] = append(out[m.IoC.Value], m)
	}
	return out
}

// Chạy một tệp có mã băm trong danh sách và kết nối tới một IP trong danh sách: hai cảnh báo
// nguồn IoC, mã băm mức Cao, IP mức Trung bình, tệp nhập ghi mức khác thì theo tệp. Phát lại
// sự kiện không tăng số lần, và dịch vụ dừng qua lúc IoC hết hạn vẫn báo đủ sự kiện trước
// hạn.
func TestEngineAlertsOnNewIocMatches(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	lab.seedIocRule(t)
	stop := lab.start(t)
	file, critical, short, address := randomSHA256(t), randomSHA256(t), randomSHA256(t), randomIP(t)
	lab.importIocs(t, "Chiến dịch X", "value,severity", file+",", critical+",critical", address+",")

	agent := uuid.NewString()
	rows := []eventStoreRow{fileRow(agent, 1, strings.ToUpper(file)), connectionRow(agent, 2, address), fileRow(agent, 3, critical)}
	store.insertAsSink(t, rows...)

	messages := lab.waitCount(t, ledger.IocRuleID, 3)
	got := byIndicator(t, messages, agent)
	require.Len(t, got, 3)
	for value, severity := range map[string]int{
		file: alertcontract.SeverityHigh, address: alertcontract.SeverityMedium, critical: alertcontract.SeverityCritical,
	} {
		require.Len(t, got[value], 1, value)
		m := got[value][0]
		require.Equal(t, alertcontract.SourceIoC, m.Source)
		require.Equal(t, severity, m.Severity, value)
		require.Equal(t, value, m.Observables[0].Value, "tìm giá trị ở trang Cảnh báo phải ra cảnh báo này")
		require.Equal(t, []string{"Chiến dịch X"}, m.IoC.Lists)
	}

	// Số đo cho biết số IoC đang hiệu lực và số lần khớp theo loại, không mang giá trị IoC
	// (06.17 mục 10). Bộ đếm tăng sau khi giao dịch commit, có thể sau lúc bản tin lên topic.
	for kind, want := range map[string]float64{"sha256": 2, "ip": 1} {
		require.Eventually(t, func() bool {
			matched, _ := lab.metric(t, "edr_ioc_matches_total", map[string]string{"kind": kind})
			return matched == want
		}, 10*time.Second, 100*time.Millisecond, "edr_ioc_matches_total của loại %s", kind)
		active, ok := lab.metric(t, "edr_ioc_active", map[string]string{"kind": kind})
		require.True(t, ok, kind)
		require.InDelta(t, want, active, 0, kind)
	}
	unused, ok := lab.metric(t, "edr_ioc_active", map[string]string{"kind": "md5"})
	require.True(t, ok, "loại chưa có IoC nào vẫn có đường số 0")
	require.Zero(t, unused)

	// Ghi lại đúng các sự kiện đó, rồi một sự kiện khác làm mốc: chỉ sự kiện mới được báo.
	store.insertAsSink(t, rows...)
	marker := uuid.NewString()
	store.insertAsSink(t, connectionRow(marker, 1, address))
	messages = lab.waitCount(t, ledger.IocRuleID, 4)
	require.Len(t, aboutAgent(messages, agent), 3, "phát lại không sinh bản tin mới")

	// Dịch vụ dừng trước khi IoC hết hạn và chạy lại sau đó.
	expires := time.Now().Add(8 * time.Second)
	lab.importIocs(t, "Hạn ngắn", "value,expires_at", short+","+expires.UTC().Format(time.RFC3339))
	stop()
	store.insertAsSink(t, fileRow(agent, 4, short))
	require.True(t, time.Now().Before(expires.Add(-time.Second)), "sự kiện phải vào kho trước khi IoC hết hạn")
	require.Eventually(t, func() bool { return time.Now().After(expires.Add(time.Second)) }, 15*time.Second, 200*time.Millisecond)
	lab.start(t)
	messages = lab.waitCount(t, ledger.IocRuleID, 5)
	require.Len(t, byIndicator(t, messages, agent)[short], 1)

	// Sự kiện vào kho sau hạn thì không còn được đối chiếu; sự kiện mốc cho biết lượt quét đã qua.
	store.insertAsSink(t, fileRow(marker, 2, short), fileRow(marker, 3, file))
	messages = lab.waitCount(t, ledger.IocRuleID, 6)
	require.Len(t, byIndicator(t, messages, marker), 2)
	require.NotContains(t, byIndicator(t, messages, marker), short)
}

// 50.000 IoC đang hiệu lực không làm luật của SOC trễ quá 10 giây, và chính chúng vẫn được
// đối chiếu: hai loại đi hai làn.
func TestFullIocListDoesNotDelayOtherRules(t *testing.T) {
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	lab.seedIocRule(t)
	agent := uuid.NewString()
	soc := lab.rule(t, certutilQuery+" edr.agent_id="+agent)
	lab.start(t)
	last := ""
	for list := range 5 {
		lines := []string{"value"}
		for range 10000 {
			last = randomSHA256(t)
			lines = append(lines, last)
		}
		lab.importIocs(t, fmt.Sprintf("Nguồn %d", list), lines...)
	}

	start := time.Now()
	store.insertAsSink(t, processRow(agent, 1, time.Now(), "certutil -urlcache"), fileRow(agent, 2, last))

	lab.waitCount(t, soc, 1)
	require.Less(t, time.Since(start), 10*time.Second, "luật SOC bị trễ")
	got := byIndicator(t, lab.waitCount(t, ledger.IocRuleID, 1), agent)
	require.Len(t, got[last], 1)
	require.Less(t, time.Since(start), 10*time.Second, "IoC khớp tới muộn")
}

// Một IoC khớp 200.000 sự kiện và một IoC khớp đúng một sự kiện trong cùng một lát: IoC thứ
// hai vẫn có cảnh báo, IoC ồn chỉ giữ một phần, và luật chạy tiếp chứ không kẹt ở lát quá
// nặng (06.17 mục 5.4).
func TestNoisyIocDoesNotSilenceOtherIndicators(t *testing.T) {
	t.Parallel()
	store := startEventStore(t, eventStoreOptions{}) // Kho riêng: 200.000 sự kiện không làm chậm test khác.
	lab := newEngineLab(t, store)
	lab.seedIocRule(t)
	stop := lab.start(t)
	noisy, quiet := randomIP(t), randomIP(t)
	lab.importIocs(t, "Dịch vụ công cộng", "value", noisy, quiet)
	// Dừng engine trong lúc ghi: mốc đọc an toàn chỉ chờ INSERT của Event sink, nên câu ghi
	// bằng tài khoản quản trị bên dưới có thể bị mốc vượt qua trước khi dòng đọc được.
	stop()

	// Một câu INSERT nên cả 200.000 sự kiện có cùng giờ ghi kho: không lát nào chia nhỏ được
	// chúng ra, engine phải đọc gọn. Sự kiện số 0 là sự kiện duy nhất của IoC ít gặp, từ Máy
	// khác.
	machine, rare := uuid.NewString(), uuid.NewString()
	store.queryAsAdmin(t, fmt.Sprintf(`INSERT INTO edr.events_raw (event_id, agent_id, group_id, queue_epoch, record_seq, stream, time, received_at, class_uid, severity_id, raw)
		SELECT lower(hex(SHA256(concat('%[1]s', toString(number))))), if(number = 0, '%[2]s', '%[1]s'), generateUUIDv4(), '%[3]s', number, 'TELEMETRY',
		  now64(3) - INTERVAL 1 MINUTE, now64(3), 4001, 1,
		  if(number = 0, '{"dst_endpoint":{"ip":"%[4]s"}}', '{"dst_endpoint":{"ip":"%[5]s"}}')
		FROM numbers(200001)`, machine, rare, strings.Repeat("0", 32), quiet, noisy))
	lab.start(t)

	require.Eventually(t, func() bool {
		return len(byIndicator(t, lab.alerts(t, ledger.IocRuleID), rare)[quiet]) == 1
	}, 90*time.Second, 500*time.Millisecond, "IoC khớp một lần bị IoC ồn làm im")
	loud := byIndicator(t, lab.alerts(t, ledger.IocRuleID), machine)[noisy]
	require.NotEmpty(t, loud, "IoC ồn vẫn có cảnh báo")

	// Phần bị đọc gọn hiện thành khoảng trống chờ người quyết, không thành lỗi của luật.
	var overflow, failed int
	require.NoError(t, lab.db.QueryRowContext(t.Context(), `SELECT count(*) FILTER (WHERE reason = 'overflow'),
		count(*) FILTER (WHERE reason = 'failed') FROM scan_task WHERE rule_id = $1 AND kind = 'gap'`, ledger.IocRuleID).Scan(&overflow, &failed))
	require.Positive(t, overflow)
	require.Zero(t, failed)

	// Máy mới đụng tới IoC ồn sau đó vẫn có cảnh báo.
	late := uuid.NewString()
	lab.caughtUp(t, ledger.IocRuleID, connectionRow(late, 1, noisy))
}
