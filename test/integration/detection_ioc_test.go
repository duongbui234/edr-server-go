package integration

// Ticket 40: sự kiện mới khớp IoC thành cảnh báo, trên đúng đường của dịch vụ: tệp CSV qua
// cổng gRPC, sự kiện trong kho, làn IoC của engine, outbox rồi topic alert.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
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

// waitIoc chờ tới khi cảnh báo IoC về các bản cài agents cộng đủ want sự kiện, rồi trả các bản
// tin đó. Không dùng waitCount: mọi lab dùng chung topic alert, và luật IoC ở lab nào cũng cùng
// một ID, nên phải lọc theo bản cài của test.
func (l *engineLab) waitIoc(t *testing.T, want int64, agents ...string) []alertcontract.Message {
	t.Helper()
	for deadline := time.Now().Add(45 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		var mine []alertcontract.Message
		var total int64
		all := l.alerts(t, ledger.IocRuleID)
		for _, agent := range agents {
			for _, m := range aboutAgent(all, agent) {
				mine, total = append(mine, m), total+m.Count
			}
		}
		if total >= want {
			require.Equal(t, want, total, "số sự kiện trong các bản tin")
			return mine
		}
		require.True(t, time.Now().Before(deadline), "mới có %d sự kiện trong cảnh báo, cần %d", total, want)
	}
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

	marker := uuid.NewString()
	messages := lab.waitIoc(t, 3, agent, marker)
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
	store.insertAsSink(t, connectionRow(marker, 1, address))
	messages = lab.waitIoc(t, 4, agent, marker)
	require.Len(t, aboutAgent(messages, agent), 3, "phát lại không sinh bản tin mới")

	// Dịch vụ dừng trước khi IoC hết hạn và chạy lại sau đó.
	expires := time.Now().Add(8 * time.Second)
	lab.importIocs(t, "Hạn ngắn", "value,expires_at", short+","+expires.UTC().Format(time.RFC3339))
	stop()
	store.insertAsSink(t, fileRow(agent, 4, short))
	require.True(t, time.Now().Before(expires.Add(-time.Second)), "sự kiện phải vào kho trước khi IoC hết hạn")
	require.Eventually(t, func() bool { return time.Now().After(expires.Add(time.Second)) }, 15*time.Second, 200*time.Millisecond)
	lab.start(t)
	messages = lab.waitIoc(t, 5, agent, marker)
	require.Len(t, byIndicator(t, messages, agent)[short], 1)

	// Sự kiện vào kho sau hạn thì không còn được đối chiếu; sự kiện mốc cho biết lượt quét đã qua.
	store.insertAsSink(t, fileRow(marker, 2, short), fileRow(marker, 3, file))
	messages = lab.waitIoc(t, 6, agent, marker)
	require.Len(t, byIndicator(t, messages, marker), 2)
	require.NotContains(t, byIndicator(t, messages, marker), short)
}

// Mã băm của tệp bị cách ly, tệp được khôi phục và chương trình bị chặn đều được đối chiếu với danh sách IoC, và
// cùng gộp vào một cảnh báo của Máy đó trong ngày với phát hiện của bộ quét (LLD 9.4 Đ11). Bản kê không mang mã băm
// vào kho, nên một tệp nằm trong khu cách ly nhiều ngày không sinh thêm gì mỗi ngày.
func TestQuarantineAndBlockedLaunchJoinTheIocAlert(t *testing.T) {
	t.Parallel()
	lab := newEngineLab(t, requireEventSink(t).store)
	lab.seedIocRule(t)
	lab.start(t)
	hash := randomSHA256(t)
	lab.importIocs(t, "Chiến dịch Z", "value", hash)

	agent := uuid.NewString()
	publishProtection(t, agent, uuid.NewString(), hash, time.Now().Add(-5*time.Minute))

	messages := lab.waitIoc(t, 4, agent)
	evidence := map[string]bool{}
	for _, m := range messages {
		require.Equal(t, messages[0].AlertID, m.AlertID, "cùng IoC, cùng Máy, cùng ngày là một cảnh báo")
		require.NotNil(t, m.IoC)
		require.Equal(t, hash, m.IoC.Value)
		require.Equal(t, hash, m.Observables[0].Value)
		for _, e := range m.Evidence {
			evidence[e.EventID.String()] = true
		}
	}
	require.Len(t, evidence, 4, "phát hiện, cách ly, khôi phục và lần chạy bị chặn đều mở được từ cảnh báo")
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
	got := byIndicator(t, lab.waitIoc(t, 1, agent), agent)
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

// revokeIoc thu hồi value qua cổng gRPC của engine đang chạy, như nút ở trang IoC và ở cảnh báo.
func (l *engineLab) revokeIoc(t *testing.T, value string) {
	t.Helper()
	conn, err := loadInternalIdentity(t, l.identities, mtls.APIGateway).Dial(l.cfg.GRPCAddr, mtls.DetectionEngine)
	require.NoError(t, err)
	defer func() { require.NoError(t, conn.Close()) }()
	resp, err := dev1.NewDetectionEngineServiceClient(conn).RevokeIoc(t.Context(), &dev1.RevokeIocRequest{
		Actor:     &am.AdminActor{UserId: uuid.NewString(), Username: "analyst", Role: auth.RoleSOCAnalyst, Ip: "192.0.2.7", AllGroups: true},
		RequestId: uuid.NewString(), Value: value, Reason: "báo nhầm",
	})
	require.NoError(t, err)
	require.EqualValues(t, 1, resp.GetLists())
}

// Tắt một IoC báo nhầm thì Máy chạm lại nó không sinh cảnh báo hay kết quả khớp mới (06.17 mục 3.4).
func TestRevokedIndicatorRaisesNoNewAlert(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	lab.seedIocRule(t)
	lab.start(t)
	wrong, other := randomIP(t), randomIP(t)
	lab.importIocs(t, "Nguồn nhầm", "value", wrong, other)

	first := uuid.NewString()
	store.insertAsSink(t, connectionRow(first, 1, wrong))
	require.Len(t, lab.waitIoc(t, 1, first), 1)

	lab.revokeIoc(t, wrong)

	// Cùng Máy cũ và một Máy mới chạm lại giá trị đã thu hồi. Kết nối tới giá trị còn hiệu lực làm mốc cho biết
	// lượt quét đã đi qua các sự kiện đó.
	second := uuid.NewString()
	store.insertAsSink(t, connectionRow(first, 2, wrong), connectionRow(second, 1, wrong), connectionRow(second, 2, other))
	got := byIndicator(t, lab.waitIoc(t, 2, first, second), second)
	require.NotContains(t, got, wrong)
	require.Len(t, got[other], 1)
	var kept int
	require.NoError(t, lab.db.QueryRowContext(t.Context(),
		`SELECT count(*) FROM rule_match WHERE rule_id = $1 AND scope = 'alert:' || $2`, ledger.IocRuleID, wrong).Scan(&kept))
	require.Equal(t, 1, kept, "chỉ còn kết quả trước lúc thu hồi")
}

// oldRow dựng một kết nối tới ip đã vào kho ago trước đây, để ghi thẳng bảng events: đường của
// Event sink luôn đặt giờ ghi kho là lúc này.
func oldRow(agent string, seq int64, ip string, ago time.Duration) scanRow {
	at := formatStoreTime(time.Now().Add(-ago))
	row := scanRow{
		eventStoreRow: connectionRow(agent, seq, ip),
		IngestTime:    at, AttemptID: uuid.NewString(), ExpiresAt: formatStoreTime(time.Now().Add(24 * time.Hour)),
	}
	row.Time, row.ReceivedAt = at, at
	return row
}

// retroDone chờ tới khi mọi việc đối chiếu lùi của lab xong.
func (l *engineLab) retroDone(t *testing.T) {
	t.Helper()
	l.retroDoneWithin(t, 60*time.Second)
}

// retroDoneWithin như retroDone với hạn chờ limit, cho test nạp nhiều: hạn này chỉ để test không treo, không phải ngưỡng.
func (l *engineLab) retroDoneWithin(t *testing.T, limit time.Duration) {
	t.Helper()
	require.Eventually(t, func() bool {
		var left int
		err := l.db.QueryRowContext(t.Context(), `SELECT count(*) FROM scan_task WHERE reason = 'ioc' AND state = 'active'`).Scan(&left)
		return err == nil && left == 0
	}, limit, 100*time.Millisecond, "đối chiếu lùi chưa xong")
}

const day = 24 * time.Hour

// Nhập một IoC thì sự kiện 6 ngày trước thành cảnh báo, sự kiện 8 ngày trước thì không
// (ticket 42).
func TestImportedIndicatorIsSearchedSevenDaysBack(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	lab.seedIocRule(t)
	address := randomIP(t)
	recent, ancient := uuid.NewString(), uuid.NewString()
	(&scanLab{eventStore: store}).put(t, oldRow(recent, 1, address, 6*day), oldRow(ancient, 1, address, 8*day))
	lab.start(t)

	lab.importIocs(t, "Báo cáo muộn", "value", address)

	lab.retroDone(t)
	messages := lab.waitIoc(t, 1, recent, ancient)
	require.Len(t, byIndicator(t, messages, recent)[address], 1)
	require.Empty(t, byIndicator(t, messages, ancient))
}

// Nhập đúng lúc sự kiện đang tới: phần lùi và lượt quét mới phủ kín, mỗi sự kiện được tính
// đúng một lần (ticket 42).
func TestImportWhileEventsArriveMissesNothing(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	lab.seedIocRule(t)
	lab.start(t)
	address, agent := randomIP(t), uuid.NewString()

	stop, sent := make(chan struct{}), make(chan int64, 1)
	go func() { // Ghi đều đặn như Event sink, trước, trong và sau lúc nhập.
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		var n int64
		for {
			select {
			case <-stop:
				sent <- n
				return
			case <-tick.C:
				if err := store.insertRows(t.Context(), connectionRow(agent, n+1, address)); err != nil {
					t.Error(err)
					sent <- n
					return
				}
				n++
			}
		}
	}()
	before := time.After(time.Second)
	<-before
	lab.importIocs(t, "Giữa dòng chảy", "value", address)
	after := time.After(time.Second)
	<-after
	close(stop)

	total := <-sent
	require.Greater(t, total, int64(20), "phải có sự kiện cả trước lẫn sau lúc nhập")
	lab.retroDone(t)
	// Đếm ở sổ khớp: bản tin cập nhật của cùng cảnh báo còn chờ hết cooldown.
	require.Eventually(t, func() bool {
		var stored int64
		err := lab.db.QueryRowContext(t.Context(), `SELECT count(*) FROM rule_match WHERE rule_id = $1 AND scope = 'alert:' || $2`,
			ledger.IocRuleID, address).Scan(&stored)
		return err == nil && stored == total
	}, 45*time.Second, 100*time.Millisecond, "thiếu sự kiện giữa phần lùi và phần quét mới")
}

// Detection engine dừng giữa đối chiếu lùi rồi chạy lại: làm tiếp từ lát dở, không báo lặp
// (ticket 42). Khoá bảng rule_match để lượt ghi đầu tiên đứng lại đúng giữa chừng.
func TestRetroContinuesAfterTheEngineRestarts(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	lab.pauseForwardRules(t) // Trước khi tạo luật IoC: chỉ luật chuyển thẳng bị tạm dừng.
	lab.seedIocRule(t)
	address, agent := randomIP(t), uuid.NewString()
	(&scanLab{eventStore: store}).put(t, oldRow(agent, 1, address, 5*day), oldRow(agent, 2, address, day))
	stop := lab.start(t)

	lock, err := lab.db.BeginTx(context.WithoutCancel(t.Context()), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = lock.Rollback() }) // Đã rollback ở dưới thì lời gọi này không làm gì.
	_, err = lock.ExecContext(t.Context(), `LOCK TABLE rule_match IN EXCLUSIVE MODE`)
	require.NoError(t, err)
	lab.importIocs(t, "Dở dang", "value", address)
	require.Eventually(t, func() bool { // Engine đang đứng ở câu ghi sổ khớp.
		var waiting int
		return lab.db.QueryRowContext(t.Context(), `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%INSERT INTO rule_match%'`).Scan(&waiting) == nil && waiting > 0
	}, 60*time.Second, 100*time.Millisecond)
	stop()
	require.NoError(t, lock.Rollback())
	var progressed bool // Mốc của việc lùi đã qua phần không có kết quả.
	require.NoError(t, lab.db.QueryRowContext(t.Context(),
		`SELECT scan_from > scan_to - interval '7 days' FROM scan_task WHERE reason = 'ioc'`).Scan(&progressed))
	require.True(t, progressed)

	lab.start(t)

	lab.retroDone(t)
	lab.waitIoc(t, 2, agent) // Hai ngày phát sinh khác nhau nên hai cảnh báo, mỗi cảnh báo một lần.
}

// deliverSource giao trọn danh sách của nguồn source cho engine đang chạy, bằng đúng RPC và cặp chứng chỉ client mà
// Integration Service dùng (06.17 mục 21.1). Mỗi giá trị là một địa chỉ IP mức Trung bình, còn hạn 30 ngày.
func (l *engineLab) deliverSource(t *testing.T, source uuid.UUID, name string, addresses ...string) *dev1.ApplySourceIocListResponse {
	t.Helper()
	dir := filepath.Join(l.identities, mtls.IntegrationService, mtls.ClientPairDir)
	identity, err := mtls.Load(filepath.Join(dir, "ca.crt"), filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"), mtls.IntegrationService)
	require.NoError(t, err)
	conn, err := identity.Dial(l.cfg.GRPCAddr, mtls.DetectionEngine)
	require.NoError(t, err)
	defer func() { require.NoError(t, conn.Close()) }()
	client := dev1.NewDetectionEngineServiceClient(conn)
	version := timestamppb.New(time.Now().Add(-time.Hour))
	expires := timestamppb.New(time.Now().Add(30 * day))
	var values []*dev1.SourceIoc
	for _, address := range addresses {
		values = append(values, &dev1.SourceIoc{Value: address, Kind: "ip", SeverityId: 3, ExpiresAt: expires, SourceVersion: version, LiveVersion: version})
	}
	parts := []*dev1.ApplySourceIocListRequest{nil} // Chỗ của phần đầu.
	for chunk := range slices.Chunk(values, detectionenginecontract.SourceIocChunkSize) {
		parts = append(parts, &dev1.ApplySourceIocListRequest{Part: &dev1.ApplySourceIocListRequest_Chunk{Chunk: &dev1.SourceIocChunk{Values: chunk}}})
	}
	header := &dev1.SourceIocHeader{SourceId: source.String(), SourceName: name, MaxIocs: 20_000, ValueCount: uint32(len(addresses))}
	parts[0] = &dev1.ApplySourceIocListRequest{Part: &dev1.ApplySourceIocListRequest_Header{Header: header}}
	var out *dev1.ApplySourceIocListResponse
	// Lời gọi đầu có thể tới trước khi engine mở xong cổng. Giao lại cùng nội dung là vô hại (Đ38).
	require.Eventually(t, func() bool {
		stream, err := client.ApplySourceIocList(t.Context())
		for _, part := range parts {
			if err == nil {
				err = stream.Send(part)
			}
		}
		if err == nil {
			out, err = stream.CloseAndRecv()
		}
		if err != nil {
			t.Log(err)
		}
		return err == nil
	}, 30*time.Second, 200*time.Millisecond)
	return out
}

// Danh sách của một nguồn tin được đối chiếu lùi như tệp nhập tay: sự kiện 6 ngày trước khớp thì ra cảnh báo mang tên
// nguồn, sự kiện 8 ngày trước thì không. Lần giao sau thêm giá trị thì giá trị đó cũng được tìm lùi, còn giao lại cùng
// nội dung không tạo thêm việc (ticket 22 của Phase 5; 06.17 mục 22).
func TestSourceDeliveryIsSearchedSevenDaysBack(t *testing.T) {
	t.Parallel()
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	lab.pauseForwardRules(t) // Trước khi tạo luật IoC: chỉ luật chuyển thẳng bị tạm dừng.
	lab.seedIocRule(t)
	first, second, agent := randomIP(t), randomIP(t), uuid.NewString()
	(&scanLab{eventStore: store}).put(t, oldRow(agent, 1, first, 6*day), oldRow(agent, 2, second, 6*day), oldRow(agent, 3, first, 8*day))
	lab.start(t)
	source := uuid.New()

	applied := lab.deliverSource(t, source, "Nguồn thử", first)
	require.EqualValues(t, 1, applied.GetAdded())
	require.NotEmpty(t, applied.GetScanId())
	messages := lab.waitIoc(t, 1, agent)
	require.Equal(t, first, messages[0].IoC.Value)
	require.Equal(t, []string{"Nguồn thử"}, messages[0].IoC.Lists)
	require.Equal(t, alertcontract.SeverityMedium, messages[0].Severity)
	lab.retroDone(t)

	applied = lab.deliverSource(t, source, "Nguồn thử", first, second)
	require.EqualValues(t, 1, applied.GetAdded())
	lab.waitIoc(t, 2, agent)
	lab.retroDone(t)

	applied = lab.deliverSource(t, source, "Nguồn thử", first, second)
	require.Zero(t, applied.GetAdded())
	require.Empty(t, applied.GetScanId(), "giao lại cùng nội dung không tạo việc đối chiếu lùi")
}

// Một nguồn giao 20.000 giá trị trong lúc sự kiện mới đang tới liên tục: từ trước lần giao tới sau khi đối chiếu lùi
// xong, luật của SOC và IoC đang có không trễ quá 10 giây, giá trị vừa giao khớp sự kiện mới trong cùng ngưỡng, và không
// sự kiện nào bị sót (06.17 mục 29). Trễ tính từ lúc test ghi sự kiện vào kho tới lúc test thấy nó trong sổ khớp, hỏi
// mỗi 50 mili giây; không dùng matched_at vì đó là giờ bắt đầu giao dịch đối chiếu, chưa gồm lúc chờ khoá của lần giao.
// Không t.Parallel: số đo trễ không lẫn việc của bài khác trong gói.
func TestLargeSourceDeliveryDoesNotDelayNewEvents(t *testing.T) {
	const (
		limit   = 10 * time.Second // Ngưỡng trễ đang có (06.17 mục 29).
		socKind = "luật SOC"
		tayKind = "IoC nhập tay"
		oldKind = "IoC của nguồn, sự kiện tới trước khi giao xong"
		newKind = "IoC của nguồn, sự kiện tới sau khi giao xong"
	)
	store := requireEventSink(t).store
	lab := newEngineLab(t, store)
	lab.seedIocRule(t)
	agent, manual := uuid.NewString(), randomIP(t)
	soc := lab.rule(t, certutilQuery+" edr.agent_id="+agent)
	lab.start(t)
	lab.importIocs(t, "Nhập tay", "value", manual)
	addresses := make([]string, 20000)
	for i := range addresses {
		addresses[i] = randomIP(t)
	}

	// Bốn đoạn của bài, để số đo chỉ ra trễ tới từ đoạn nào.
	phases := []string{"trước khi nạp", "đang giao", "đang đối chiếu lùi", "sau khi đối chiếu lùi"}
	// sentEvent là một sự kiện test đã ghi vào kho.
	type sentEvent struct {
		kind    string        // Loại, một trong bốn hằng ở trên.
		phase   int           // Đoạn của bài lúc ghi, chỉ số trong phases.
		at      time.Time     // Lúc ghi vào kho.
		latency time.Duration // Từ at tới lúc thấy trong sổ khớp; 0 là chưa thấy.
	}
	var (
		mu      sync.Mutex                // Giữ sent giữa hai goroutine và thân test.
		sent    = map[string]*sentEvent{} // Theo event_id dạng hex.
		phase   atomic.Int32              // Chỉ số trong phases; từ đoạn 2 giá trị của nguồn đang được đối chiếu.
		writers sync.WaitGroup            // Goroutine ghi sự kiện.
		readers sync.WaitGroup            // Goroutine hỏi sổ khớp; dừng sau, để thấy cả sự kiện ghi cuối.
	)
	writing, stopWriting := context.WithCancel(t.Context()) // Huỷ thì thôi ghi sự kiện mới.
	reading, stopReading := context.WithCancel(t.Context()) // Huỷ thì thôi hỏi sổ khớp.
	defer func() { stopWriting(); stopReading(); writers.Wait(); readers.Wait() }()
	writers.Go(func() { // Ghi đều như Event sink: mỗi nhịp một sự kiện cho luật SOC, một cho IoC tay, một cho IoC của nguồn.
		tick := time.NewTicker(200 * time.Millisecond)
		defer tick.Stop()
		for n := 0; ; n++ {
			select {
			case <-writing.Done():
				return
			case <-tick.C:
			}
			seq := int64(3*n + 1)
			now := int(phase.Load())
			sourceKind := oldKind
			if now >= 2 {
				sourceKind = newKind
			}
			rows := []eventStoreRow{processRow(agent, seq, time.Now(), "certutil -urlcache"),
				connectionRow(agent, seq+1, manual), connectionRow(agent, seq+2, addresses[n%len(addresses)])}
			at := time.Now()
			mu.Lock()
			for i, kind := range []string{socKind, tayKind, sourceKind} {
				sent[rows[i].EventID] = &sentEvent{kind: kind, phase: now, at: at}
			}
			mu.Unlock()
			if err := store.insertRows(t.Context(), rows...); err != nil { // t.Context: dừng ghi không cắt lần ghi dở.
				t.Error(err)
				return
			}
		}
	})
	readers.Go(func() { // Hỏi sổ khớp và ghi lúc thấy từng sự kiện.
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-reading.Done():
				return
			case <-tick.C:
			}
			rows, err := lab.db.QueryContext(reading, `SELECT encode(event_id, 'hex') FROM rule_match WHERE rule_id IN ($1, $2)`,
				soc, ledger.IocRuleID)
			if err != nil {
				if reading.Err() == nil {
					t.Error(err)
				}
				return
			}
			mu.Lock()
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					if reading.Err() == nil { // Test đang kết thúc cũng cắt lượt đọc dở.
						t.Error(err)
					}
					break
				}
				if e := sent[id]; e != nil && e.latency == 0 {
					e.latency = time.Since(e.at)
				}
			}
			mu.Unlock()
			if err := errors.Join(rows.Err(), rows.Close()); err != nil && reading.Err() == nil {
				t.Error(err)
				return
			}
		}
	})

	<-time.After(3 * time.Second) // Đoạn nền trước khi nạp.
	phase.Store(1)
	start := time.Now()
	out := lab.deliverSource(t, uuid.New(), "Nguồn lớn", addresses...)
	applyTook := time.Since(start)
	phase.Store(2)
	require.EqualValues(t, len(addresses), out.GetInList())
	lab.retroDoneWithin(t, 3*time.Minute)
	retroTook := time.Since(start)
	phase.Store(3)
	<-time.After(3 * time.Second) // Sự kiện mới vẫn tới sau khi đối chiếu lùi xong.
	stopWriting()
	writers.Wait()
	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		for _, e := range sent {
			if e.latency == 0 {
				return false
			}
		}
		return true
	}, 45*time.Second, 100*time.Millisecond, "có sự kiện không được đối chiếu")

	mu.Lock()
	defer mu.Unlock()
	byKind, byPhase := map[string][]time.Duration{}, map[string][]time.Duration{}
	for _, e := range sent {
		byKind[e.kind] = append(byKind[e.kind], e.latency)
		byPhase[e.kind+", "+phases[e.phase]] = append(byPhase[e.kind+", "+phases[e.phase]], e.latency)
	}
	for _, name := range slices.Sorted(maps.Keys(byPhase)) {
		latencies := byPhase[name]
		slices.Sort(latencies)
		t.Logf("  %s: %d sự kiện, p50 %v, lớn nhất %v", name, len(latencies), latencies[len(latencies)/2], latencies[len(latencies)-1])
	}
	t.Logf("giao 20.000 giá trị: %v; đối chiếu lùi xong sau %v kể từ lúc bắt đầu giao", applyTook, retroTook)
	for _, kind := range []string{socKind, tayKind, oldKind, newKind} {
		latencies := byKind[kind]
		require.NotEmpty(t, latencies, kind)
		slices.Sort(latencies)
		t.Logf("%s: %d sự kiện, trễ p50 %v, p95 %v, lớn nhất %v", kind, len(latencies),
			latencies[len(latencies)/2], latencies[len(latencies)*95/100], latencies[len(latencies)-1])
		// Sự kiện tới trước khi giá trị có trong danh sách được đối chiếu lùi tìm, nên chỉ đòi không sót.
		if kind != oldKind {
			require.Less(t, latencies[len(latencies)-1], limit, "%s bị trễ", kind)
		}
	}
}
