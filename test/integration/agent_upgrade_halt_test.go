package integration

// Tự ngừng một phiên bản Agent, cảnh báo của lần ngừng, cho chạy tiếp và danh sách Máy lỗi (06.21 mục 9.2, 9.3, 12.3 và 18;
// phiếu Phase 6 số 13). Chạy trên PostgreSQL thật; bài về cảnh báo có thêm Redpanda thật.

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// upgradeHaltAdvisoryLock là câu lấy đúng khoá mà việc đếm để ngừng và việc cho chạy tiếp cùng lấy (06.21 mục 9.2).
const upgradeHaltAdvisoryLock = `SELECT pg_advisory_xact_lock(hashtextextended('edr:agent-management:upgrade-halt', 0))`

// results thêm n Máy vào group, mỗi Máy đã có một kết quả ở version cách đây ago, ghi thẳng PostgreSQL.
//
// Tham số:
//   - group:     nhóm chứa các Máy.
//   - version:   phiên bản của kết quả.
//   - state:     "upgraded" hoặc "failed" (lý do storage).
//   - counted:   kết quả của lần thử server đã cho phép.
//   - ago:       kết quả có cách đây bao lâu.
//   - n:         số Máy.
//   - lifecycle: vòng đời của bản cài; rỗng là active.
//
// Trả ID các bản cài.
func (l *upgradeLab) results(group, version, state string, counted bool, ago time.Duration, n int, lifecycle string) []string {
	l.t.Helper()
	ids := l.machines(group, n, machineIn{lifecycle: lifecycle})
	l.exec(`INSERT INTO agent_upgrade (agent_id, version, state, reason, finished_at, counted)
	        SELECT id, $2, $3, CASE WHEN $3 = 'failed' THEN 'storage' END, now() - make_interval(secs => $4), $5
	        FROM unnest($1::uuid[]) AS id`, ids, version, state, ago.Seconds(), counted)
	return ids
}

// halts đọc các lần ngừng đang mở thành "phiên bản:lỗi/đã thử", xếp theo phiên bản; rỗng là không phiên bản nào đang ngừng.
func (l *upgradeLab) halts() string {
	l.t.Helper()
	var out string
	require.NoError(l.t, l.super.QueryRowContext(l.t.Context(), `
		SELECT COALESCE(string_agg(version || ':' || failed || '/' || tried, ' ' ORDER BY version), '')
		FROM agent_version_halt WHERE resumed_at IS NULL`).Scan(&out))
	return out
}

// openHalt đọc lần ngừng đang mở của version.
func (l *upgradeLab) openHalt(version string) string {
	l.t.Helper()
	var id string
	require.NoError(l.t, l.super.QueryRowContext(l.t.Context(),
		`SELECT halt_id FROM agent_version_halt WHERE version = $1 AND resumed_at IS NULL`, version).Scan(&id))
	return id
}

// versions đọc trang Gói cập nhật bằng quyền của actor, theo phiên bản.
func (l *upgradeLab) versions(actor *am.AdminActor) map[string]*am.AgentVersionSummary {
	l.t.Helper()
	out, err := l.console.ListAgentVersions(l.t.Context(), &am.ListAgentVersionsRequest{Actor: actor})
	require.NoError(l.t, err)
	byVersion := map[string]*am.AgentVersionSummary{}
	for _, v := range out.GetVersions() {
		byVersion[v.GetVersion()] = v
	}
	return byVersion
}

// resume bấm Cho chạy tiếp lần ngừng haltID của version bằng quyền của actor.
func (l *upgradeLab) resume(actor *am.AdminActor, version, haltID string) error {
	l.t.Helper()
	_, err := l.console.ResumeAgentVersion(l.t.Context(), &am.ResumeAgentVersionRequest{Actor: actor, Version: version, HaltId: haltID})
	return err
}

// auditsOf đọc các dòng kiểm toán của action, theo thứ tự ghi: "người/đối tượng/kết quả/lý do".
func (l *upgradeLab) auditsOf(action string) []string {
	l.t.Helper()
	rows, err := l.super.QueryContext(l.t.Context(), `
		SELECT concat_ws('/', actor_type, COALESCE(object_id, ''), outcome, COALESCE(reason_code, ''))
		FROM audit_events WHERE action = $1 ORDER BY occurred_at, object_id`, action)
	require.NoError(l.t, err)
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var line string
		require.NoError(l.t, rows.Scan(&line))
		out = append(out, line)
	}
	require.NoError(l.t, rows.Err())
	return out
}

// TestHaltNeedsFiveFailedAndOverAFifth (06.21 mục 9.2; mục 18, ca 24 và 24a; phiếu 13 tiêu chí 1): ngừng khi từ 5 Máy lỗi và
// quá 20% số Máy đã có kết quả trong 24 giờ, tính theo phiên bản trên mọi nhóm. Không đếm lỗi cũ hơn 24 giờ, Máy đã huỷ đăng
// ký, đã gỡ hay đã bị thay, kết quả của lần thử server chưa cho phép, và phiên bản không còn là đích. Trang Gói cập nhật hiện
// đúng bộ số đó.
func TestHaltNeedsFiveFailedAndOverAFifth(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	versions := []string{"1.1.0", "1.2.0", "1.3.0", "1.4.0", "1.5.0", "1.6.0", "1.7.0", "1.8.0", "1.9.0"}
	l.publish(versions...)
	groups := map[string]string{} // Nhóm đặt đích là phiên bản đó. 1.9.0 không nhóm nào lấy làm đích.
	for _, version := range versions[:8] {
		groups[version] = l.group("Nhóm "+version, "")
		l.saveTarget(groups[version], toVersion(version))
	}

	l.results(groups["1.1.0"], "1.1.0", "failed", true, 0, 4, "") // Lỗi hết nhưng mới có 4 Máy.

	l.results(groups["1.2.0"], "1.2.0", "failed", true, 0, 5, "") // 5 trên 25 là đúng 20%, chưa quá.
	l.results(groups["1.2.0"], "1.2.0", "upgraded", true, 0, 20, "")

	l.results(groups["1.3.0"], "1.3.0", "failed", true, 23*time.Hour, 5, "") // 5 trên 24 là quá 20%.
	l.results(groups["1.3.0"], "1.3.0", "upgraded", true, 0, 19, "")
	l.results(groups["1.3.0"], "1.3.0", "upgraded", false, 0, 7, "") // Đã lên mà không đếm: không làm loãng tỉ lệ.
	l.results(groups["1.3.0"], "1.3.0", "upgraded", true, 25*time.Hour, 7, "")

	l.results(groups["1.4.0"], "1.4.0", "failed", true, 25*time.Hour, 5, "") // Lỗi đã cũ.

	l.results(groups["1.5.0"], "1.5.0", "failed", true, 0, 4, "")
	for _, lifecycle := range []string{"unenrolled", "uninstalled"} {
		l.results(groups["1.5.0"], "1.5.0", "failed", true, 0, 1, lifecycle)
	}
	// Bản cài bị thay phải trỏ tới bản cài thay nó.
	old := l.results(groups["1.5.0"], "1.5.0", "failed", true, 0, 1, "")[0]
	l.exec(`UPDATE agent SET lifecycle = 'replaced', replaced_by = $2 WHERE agent_id = $1`,
		old, l.machines(groups["1.5.0"], 1, machineIn{})[0])

	// Agent nhắc lại một lần lỗi mà server không hề cho phép, ví dụ sau khi database về bản cũ.
	for _, a := range l.agents(groups["1.6.0"], "1.0.0", 5) {
		a.open("1.0.0", &uplink.UpgradeStatus{Version: "1.6.0", State: saysFailed})
		require.Equal(t, "failed/other/f", a.row("1.6.0"))
	}

	other := l.group("Kho", "") // Đích của nhóm này là phiên bản khác; Máy lỗi 1.7.0 ở đây vẫn được đếm cho 1.7.0.
	l.saveTarget(other, toVersion("1.1.0"))
	l.results(groups["1.7.0"], "1.7.0", "failed", true, 0, 3, "")
	l.results(other, "1.7.0", "failed", true, 0, 2, "")

	l.results(groups["1.8.0"], "1.8.0", "failed", true, 0, 5, "lost") // Máy mất liên lạc vẫn là Máy đang dùng.
	l.results(other, "1.9.0", "failed", true, 0, 5, "")               // Không còn là đích thì không có gì để ngừng.

	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Equal(t, "1.3.0:5/24 1.7.0:5/5 1.8.0:5/5", l.halts())
	require.Equal(t, []string{"system/1.3.0/success/", "system/1.7.0/success/", "system/1.8.0/success/"}, l.auditsOf(contract.AuditVersionHalt))
	var details string
	require.NoError(t, l.super.QueryRowContext(t.Context(),
		`SELECT details::text FROM audit_events WHERE action = $1 AND object_id = '1.3.0'`, contract.AuditVersionHalt).Scan(&details))
	require.JSONEq(t, fmt.Sprintf(`{"halt_id": %q, "failed": 5, "tried": 24}`, l.openHalt("1.3.0")), details)

	got := l.versions(commandActor("read_only"))
	counts := func(version string) string {
		return fmt.Sprintf("%d/%d", got[version].GetRecentFailed(), got[version].GetRecentTried())
	}
	require.Equal(t, []string{"4/4", "5/25", "5/24", "0/0", "4/4", "0/0", "5/5", "5/5"},
		[]string{counts("1.1.0"), counts("1.2.0"), counts("1.3.0"), counts("1.4.0"), counts("1.5.0"), counts("1.6.0"), counts("1.7.0"), counts("1.8.0")})
	require.EqualValues(t, 24, got["1.3.0"].GetHalt().GetTried())
	require.Nil(t, got["1.2.0"].GetHalt())

	// Vòng sau không thêm gì, kể cả khi có thêm Máy lỗi.
	l.results(groups["1.3.0"], "1.3.0", "failed", true, 0, 3, "")
	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Equal(t, "1.3.0:5/24 1.7.0:5/5 1.8.0:5/5", l.halts())
	require.Len(t, l.auditsOf(contract.AuditVersionHalt), 3)
	require.Empty(t, l.errors.String())
}

// TestHaltStopsMachinesThatHaveNotSwitched (06.21 mục 4.2, 5.3; mục 18, ca 25; phiếu 13 tiêu chí 2 và 5): năm Máy báo lỗi thật
// thì phiên bản bị ngừng. Máy đã nhận policy mà chưa tải, và Máy đang tải, không được đi tiếp; Máy đã được phép cài thì làm tới
// cùng. Không nhóm nào chọn mới phiên bản đó được, nhưng Thử lại từng Máy thì được.
func TestHaltStopsMachinesThatHaveNotSwitched(t *testing.T) {
	t.Parallel()
	l := startUpgradeLab(t, nil)
	l.publish("1.1.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	list := l.agents(group, "1.0.0", 8)
	broken, waiting, downloading, restarting := list[:5], list[5], list[6], list[7]
	waiting.open("1.0.0", nil)
	downloading.open("1.0.0", nil)
	require.True(t, downloading.ask("1.1.0", saysDownloading))
	restarting.open("1.0.0", nil)
	require.True(t, restarting.ask("1.1.0", saysRestarting))
	delivery, _ := l.delivery(0)
	require.Equal(t, "1.1.0", delivery.content(waiting.id).GetVersion())

	for _, a := range broken {
		require.NoError(t, l.sweeper.Sweep(t.Context()))
		require.Empty(t, l.halts(), "chưa đủ năm Máy lỗi")
		a.fails("1.1.0")
	}
	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Equal(t, "1.1.0:5/5", l.halts())

	require.Empty(t, delivery.content(waiting.id).GetVersion(), "nội dung gửi xuống không còn phiên bản")
	require.False(t, waiting.ask("1.1.0", saysDownloading))
	require.Equal(t, contract.UpgradeBlockedHalted, waiting.shown().GetBlocked())
	require.False(t, downloading.ask("1.1.0", saysRestarting))
	require.Equal(t, "waiting/-/f", downloading.row("1.1.0"))
	restarting.open("1.1.0", nil)
	require.Equal(t, "upgraded/-/t", restarting.row("1.1.0"))

	other := l.group("Kho", "")
	_, err := l.trySaveTarget(other, toVersion("1.1.0"))
	requireCommandError(t, err, codes.FailedPrecondition, contract.AgentVersionHalted)
	require.NoError(t, broken[0].retry(t.Context(), commandActor("administrator"), "1.1.0"))
	retry := delivery.content(broken[0].id)
	require.Equal(t, "1.1.0", retry.GetVersion(), "chỉ Máy vừa bấm Thử lại nhận lại phiên bản")
	require.True(t, broken[0].send(&uplink.UpgradeStatus{Version: "1.1.0", State: saysDownloading, RetryAtUnixMs: retry.GetRetryAtUnixMs()}))
	require.Empty(t, delivery.content(broken[1].id).GetVersion())
	require.Empty(t, l.errors.String())
}

// alertMessages đọc n bản tin đầu của topic alert trên broker, rồi kiểm topic không còn bản tin nào nữa.
func alertMessages(t *testing.T, broker string, n int) []alertcontract.Message {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(broker), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		alertcontract.Topic: {0: kgo.NewOffset().AtStart()}, // Chỉ quan sát, không vào consumer group.
	}))
	require.NoError(t, err)
	defer client.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	require.EqualValues(t, n, topicEnd(t, ctx, client, alertcontract.Topic), "số cảnh báo đã gửi")
	var out []alertcontract.Message
	for len(out) < n {
		fetches := client.PollFetches(ctx)
		require.NoError(t, ctx.Err(), "chờ cảnh báo quá lâu, mới có %d", len(out))
		for record := range fetches.RecordsAll() {
			message, err := alertcontract.Decode(record)
			require.NoError(t, err)
			out = append(out, message)
		}
	}
	return out
}

// noticingConsole dựng một server Agent Management nữa có bộ phát "policy đổi" như bản chạy thật, và mở AgentUpgradeService
// của nó bằng danh tính API Gateway. Server của lab không gắn bộ phát, để các bài khác không nhận gợi ý ngoài ý muốn.
func (l *upgradeLab) noticingConsole(notices *agentmanagement.PolicyNotices) am.AgentUpgradeServiceClient {
	l.t.Helper()
	srv := agentmanagement.NewGRPCServer(l.runtime, l.ca, loadInternalIdentity(l.t, l.identities, mtls.AgentManagement), agentmanagement.ServerOptions{
		AgentCertTTL: time.Hour, Log: slog.New(slog.DiscardHandler), PolicyNotices: notices,
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(l.t, err)
	go func() { _ = srv.Serve(listener) }()
	l.t.Cleanup(srv.Stop)
	identity := loadInternalIdentity(l.t, l.identities, mtls.APIGateway)
	conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	require.NoError(l.t, err)
	l.t.Cleanup(func() { _ = conn.Close() })
	return am.NewAgentUpgradeServiceClient(conn)
}

// TestHaltSendsOneAlertPerHalt (06.21 mục 9.2; mục 18, ca 26; phiếu 13 tiêu chí 3 và 6): mỗi lần ngừng đúng một cảnh báo mức
// Cao, không gắn Máy nào nên tài khoản chỉ có một nhóm cũng xem được. Redpanda hỏng hay service chết giữa chừng thì gửi lại cùng
// một cảnh báo; thêm Máy lỗi không thêm cảnh báo; ngừng lần nữa là cảnh báo mới. Agent đang online được báo lấy lại policy.
func TestHaltSendsOneAlertPerHalt(t *testing.T) {
	broker := enrollmentAlertBroker(t) // Broker riêng, nên bài này chạy tuần tự như các bài khác dựng broker.
	producer, err := kgo.NewClient(kgo.SeedBrokers(broker))
	require.NoError(t, err)
	t.Cleanup(producer.Close)
	dead, err := kgo.NewClient(kgo.SeedBrokers("127.0.0.1:1")) // Không ai nghe cổng này: Redpanda không tới được.
	require.NoError(t, err)
	t.Cleanup(dead.Close)

	l := startUpgradeLab(t, nil)
	l.publish("1.1.0")
	group := l.group("Kế toán", "")
	l.saveTarget(group, toVersion("1.1.0"))
	online := l.machines(group, 1, machineIn{opened: time.Hour})[0] // Tạo sau khi đặt đích, nên chưa được báo gì.
	l.results(group, "1.1.0", "failed", true, 0, 5, "")
	notices := agentmanagement.NewPolicyNotices(l.runtime, producer, time.Now, slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() { defer close(stopped); notices.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-stopped })
	l.notices = notices
	l.console = l.noticingConsole(notices) // Cho chạy tiếp chạy trong server, nên server cũng phải có bộ phát đó.

	// Kiểm toán hỏng: không ngừng gì, không cảnh báo nào.
	l.alerts = producer
	unblock := l.blockAudit()
	require.Error(t, l.replica().Sweep(t.Context()))
	require.Empty(t, l.halts())
	unblock()

	// Redpanda hỏng: vẫn ngừng, cảnh báo ở lại trong database.
	l.alerts = dead
	require.Error(t, l.replica().Sweep(t.Context()))
	require.Equal(t, "1.1.0:5/5", l.halts())
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_version_halt WHERE alert_published_at IS NULL`))
	require.Equal(t, []am.AgentDownlinkKind{am.AgentDownlinkKind_AGENT_DOWNLINK_KIND_POLICY_CHANGED}, downlinkKinds(t, broker, online, 1))
	// Lùi giờ ngừng hai tiếng: hai lần ngừng trong một bài thử cách nhau chưa tới một phút thì trùng tên thực thể.
	l.exec(`UPDATE agent_version_halt SET halted_at = halted_at - interval '2 hours'`)

	// Service khởi động lại, Redpanda đã chạy.
	l.alerts = producer
	sweeper := l.replica()
	require.NoError(t, sweeper.Sweep(t.Context()))
	first := alertMessages(t, broker, 1)[0]
	require.Equal(t, l.openHalt("1.1.0"), first.OccurrenceID.String())
	require.Equal(t, "Phiên bản Agent bị ngừng vì nhiều Máy lỗi", first.Title)
	require.Equal(t, alertcontract.SeverityHigh, first.Severity)
	require.Equal(t, []string{"edr.agent_version"}, first.EntityFields)
	require.True(t, strings.HasPrefix(first.EntityValue, "1.1.0 (ngừng "), first.EntityValue)
	require.Empty(t, first.Agents, "không gắn Máy nào")
	require.Contains(t, alertcontract.GlobalRuleIDs(), first.RuleID.String(), "mọi tài khoản xem được")

	l.results(group, "1.1.0", "failed", true, 0, 3, "")
	require.NoError(t, sweeper.Sweep(t.Context()))
	alertMessages(t, broker, 1)

	// Broker đã nhận mà service chết trước khi ghi mốc: gửi lại đúng bản đó, Alert Management bỏ trùng theo occurrence_id.
	l.exec(`UPDATE agent_version_halt SET alert_published_at = NULL`)
	require.NoError(t, sweeper.Sweep(t.Context()))
	again := alertMessages(t, broker, 2)[1]
	require.Equal(t, first.OccurrenceID, again.OccurrenceID)
	require.Equal(t, first.AlertID, again.AlertID)

	// Cho chạy tiếp rồi lại đủ lỗi: một cảnh báo khác hẳn.
	require.NoError(t, l.resume(commandActor("administrator"), "1.1.0", first.OccurrenceID.String()))
	require.Len(t, downlinkKinds(t, broker, online, 2), 2, "cho chạy tiếp cũng báo Agent")
	l.results(group, "1.1.0", "failed", true, 0, 5, "")
	require.NoError(t, sweeper.Sweep(t.Context()))
	require.Len(t, downlinkKinds(t, broker, online, 3), 3, "ngừng lần nữa cũng báo")
	third := alertMessages(t, broker, 3)[2]
	require.NotEqual(t, first.OccurrenceID, third.OccurrenceID)
	require.NotEqual(t, first.AlertID, third.AlertID)

	// Hai bản Agent Management cùng quét: mỗi phiên bản ngừng một lần, gửi một cảnh báo.
	const rounds = 10
	replicas := []*agentmanagement.UpgradeSweeper{l.replica(), l.replica()}
	for i := range rounds {
		version := fmt.Sprintf("2.%d.0", i)
		l.publish(version)
		target := l.group("Nhóm "+version, "")
		l.saveTarget(target, toVersion(version))
		l.results(target, version, "failed", true, 0, 5, "")
		var wg sync.WaitGroup
		failures := make([]error, len(replicas))
		for r, replica := range replicas {
			wg.Go(func() { failures[r] = replica.Sweep(t.Context()) })
		}
		wg.Wait()
		for _, err := range failures {
			require.NoError(t, err)
		}
	}
	require.Equal(t, rounds, l.count(`SELECT count(*) FROM agent_version_halt WHERE version LIKE '2.%'`))
	require.Equal(t, rounds, l.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND object_id LIKE '2.%'`, contract.AuditVersionHalt))
	sent := map[uuid.UUID]int{}
	for _, message := range alertMessages(t, broker, 3+rounds) {
		sent[message.OccurrenceID]++
	}
	require.Len(t, sent, 2+rounds, "mỗi lần ngừng một cảnh báo; chỉ bản gửi lại ở trên là trùng")
}

// TestResumeStartsCountingAgain (06.21 mục 9.3; mục 18, ca 27; phiếu 13 tiêu chí 4): cho chạy tiếp thì bộ đếm về 0; Máy đã lỗi
// không tự thử lại, kể cả Máy lỗi vì im lặng trước hay sau lúc ngừng; Máy chưa lỗi thì đi tiếp. Chỉ Administrator có phạm vi
// toàn bộ bấm được, và chỉ đóng đúng lần ngừng đang xem. Có kiểm toán.
func TestResumeStartsCountingAgain(t *testing.T) {
	t.Parallel()
	l, group := startSilenceLab(t)
	list := l.agents(group, "1.0.0", 8)
	reported, silentBefore, silentAfter, downloading, untouched := list[:3], list[3:5], list[5], list[6], list[7]
	for _, a := range reported {
		a.fails("1.1.0")
	}
	l.installing(3*time.Hour, silentBefore...)
	l.installing(time.Minute, silentAfter)
	downloading.open("1.0.0", nil)
	require.True(t, downloading.ask("1.1.0", saysDownloading))
	l.steady()
	require.Equal(t, "1.1.0:5/5", l.halts(), "ba lỗi Agent báo và hai lỗi vì im lặng")
	l.allowed(3*time.Hour, silentAfter)
	l.sweeps(sweepEvery)
	require.Equal(t, "failed/silent/t", silentAfter.row("1.1.0"))
	halted := l.openHalt("1.1.0")
	require.EqualValues(t, 6, l.versions(commandActor("read_only"))["1.1.0"].GetRecentFailed())

	refusals := []struct {
		actor   *am.AdminActor
		version string
		haltID  string
		code    codes.Code
		reason  string
	}{
		{commandActor("administrator", group), "1.1.0", halted, codes.PermissionDenied, "FORBIDDEN"},
		{commandActor("soc_analyst"), "1.1.0", halted, codes.PermissionDenied, "FORBIDDEN"},
		{commandActor("read_only"), "1.1.0", halted, codes.PermissionDenied, "FORBIDDEN"},
		{commandActor("administrator"), "1.1", halted, codes.InvalidArgument, "INVALID_REQUEST"},
		{commandActor("administrator"), "1.1.0", "x", codes.InvalidArgument, "INVALID_REQUEST"},
		{commandActor("administrator"), "1.1.0", uuid.NewString(), codes.FailedPrecondition, contract.VersionNotHalted},
		{commandActor("administrator"), "1.2.0", halted, codes.FailedPrecondition, contract.VersionNotHalted},
	}
	for _, r := range refusals {
		requireCommandError(t, l.resume(r.actor, r.version, r.haltID), r.code, r.reason)
	}
	require.Equal(t, "1.1.0:5/5", l.halts())
	require.Equal(t, len(refusals), l.count(`SELECT count(*) FROM audit_events WHERE action = $1 AND outcome = 'failure'`, contract.AuditVersionResume))

	require.NoError(t, l.resume(commandActor("administrator"), "1.1.0", halted))
	require.Empty(t, l.halts())
	var by, details string
	require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT resumed_by_name FROM agent_version_halt WHERE halt_id = $1`, halted).Scan(&by))
	require.Equal(t, "lan", by)
	require.NoError(t, l.super.QueryRowContext(t.Context(),
		`SELECT details::text FROM audit_events WHERE action = $1 AND outcome = 'success'`, contract.AuditVersionResume).Scan(&details))
	require.JSONEq(t, fmt.Sprintf(`{"halt_id": %q, "uncounted": 6}`, halted), details)
	got := l.versions(commandActor("read_only"))["1.1.0"]
	require.Nil(t, got.GetHalt())
	require.Equal(t, []uint32{0, 0}, []uint32{got.GetRecentFailed(), got.GetRecentTried()})
	require.NotNil(t, got.GetResumedAt())
	require.Equal(t, "lan", got.GetResumedByName())
	// Người thứ hai bấm cùng lần ngừng: nó đã đóng.
	requireCommandError(t, l.resume(commandActor("administrator"), "1.1.0", halted), codes.FailedPrecondition, contract.VersionNotHalted)

	failed := append(append([]*upgradeAgent{silentAfter}, silentBefore...), reported...)
	for _, a := range failed {
		before := a.row("1.1.0")
		require.True(t, strings.HasSuffix(before, "/f"), before)
		a.open("1.0.0", nil)
		require.False(t, a.ask("1.1.0", saysDownloading), before)
		require.False(t, a.ask("1.1.0", saysRestarting), before)
		require.Equal(t, before, a.row("1.1.0"))
		require.True(t, a.shown().GetRetryable())
	}
	require.True(t, downloading.ask("1.1.0", saysDownloading))
	untouched.open("1.0.0", nil)
	require.True(t, untouched.ask("1.1.0", saysDownloading))
	l.sweeps(sweepEvery)
	require.Empty(t, l.halts(), "lỗi cũ không được đếm lại")
	require.Empty(t, l.errors.String())
}

// waitingAdvisoryLocks đợi tới khi đúng n giao dịch đang chờ một khoá advisory trong database của lab.
func (l *upgradeLab) waitingAdvisoryLocks(n int) {
	l.t.Helper()
	require.Eventually(l.t, func() bool {
		return l.count(`SELECT count(*) FROM pg_locks l JOIN pg_database d ON d.oid = l.database
		                WHERE d.datname = current_database() AND l.locktype = 'advisory' AND NOT l.granted`) == n
	}, 10*time.Second, 10*time.Millisecond)
}

// holdHaltLock giữ khoá tự ngừng bằng một giao dịch của bài thử. Commit hay Rollback giao dịch đó thì nhả.
func (l *upgradeLab) holdHaltLock() *sql.Tx {
	l.t.Helper()
	tx, err := l.super.BeginTx(l.t.Context(), nil)
	require.NoError(l.t, err)
	l.t.Cleanup(func() { _ = tx.Rollback() }) // Đã commit thì không làm gì.
	_, err = tx.ExecContext(l.t.Context(), upgradeHaltAdvisoryLock)
	require.NoError(l.t, err)
	return tx
}

// TestResumeWhileTheServerIsCounting (06.21 mục 9.2, 9.3; phiếu 13 tiêu chí 4): vòng quét lấy khoá rồi mới đếm, nên một lần cho
// chạy tiếp commit ngay trước đó không bị ngừng lại bằng con số cũ; và cho chạy tiếp xếp hàng sau vòng quét đang giữ khoá.
func TestResumeWhileTheServerIsCounting(t *testing.T) {
	t.Parallel()
	l, group := startSilenceLab(t)
	l.results(group, "1.1.0", "failed", true, 0, 5, "")
	require.NoError(t, l.sweeper.Sweep(t.Context()))
	require.Equal(t, "1.1.0:5/5", l.halts())

	// Bài thử đóng vai lần cho chạy tiếp đang giữ khoá, còn vòng quét tới sau.
	tx := l.holdHaltLock()
	done := make(chan error, 1)
	go func() { done <- l.sweeper.Sweep(t.Context()) }()
	l.waitingAdvisoryLocks(1)
	for _, query := range []string{
		`UPDATE agent_version_halt SET resumed_at = now(), resumed_by = gen_random_uuid(), resumed_by_name = 'lan'`,
		`UPDATE agent_upgrade SET counted = false`,
	} {
		_, err := tx.ExecContext(t.Context(), query)
		require.NoError(t, err)
	}
	require.NoError(t, tx.Commit())
	require.NoError(t, <-done)
	require.Empty(t, l.halts(), "vòng quét đếm sau khi lấy được khoá nên thấy bộ đếm đã về 0")

	// Chiều ngược lại: đang có người đếm thì lần bấm chờ, không chen ngang.
	l.results(group, "1.1.0", "failed", true, 0, 5, "")
	require.NoError(t, l.sweeper.Sweep(t.Context()))
	halted := l.openHalt("1.1.0")
	tx = l.holdHaltLock()
	go func() { done <- l.resume(commandActor("administrator"), "1.1.0", halted) }()
	l.waitingAdvisoryLocks(1)
	require.Equal(t, "1.1.0:5/5", l.halts())
	require.NoError(t, tx.Rollback())
	require.NoError(t, <-done)
	require.Empty(t, l.halts())
	require.Empty(t, l.errors.String())
}

// TestVersionFailuresAreScoped (06.21 mục 12.3, 13, 15; phiếu 13 tiêu chí 4): cả ba vai trò xem được các Máy lỗi, nhưng chỉ
// thấy Máy trong phạm vi; Máy ngoài phạm vi chỉ đếm số. Mới nhất trước, chia trang được.
func TestVersionFailuresAreScoped(t *testing.T) {
	t.Parallel()
	l, mine := startSilenceLab(t)
	other := l.group("Kho", "")
	l.saveTarget(other, toVersion("1.1.0"))
	old := l.results(mine, "1.1.0", "failed", true, 2*time.Hour, 2, "")
	recent := l.results(mine, "1.1.0", "failed", false, time.Hour, 1, "lost") // Không được đếm vẫn là Máy đang lỗi.
	l.results(mine, "1.1.0", "failed", true, 0, 1, "unenrolled")              // Không còn Máy để xem.
	l.results(mine, "1.1.0", "upgraded", true, 0, 1, "")
	l.results(other, "1.1.0", "failed", true, 0, 4, "")
	l.exec(`UPDATE agent_upgrade SET from_version = '1.0.0', detail = 'còn 3 MB' WHERE agent_id = $1`, recent[0])

	list := func(actor *am.AdminActor, version, cursor string, limit int32) (*am.ListVersionFailuresResponse, error) {
		return l.console.ListVersionFailures(t.Context(), &am.ListVersionFailuresRequest{Actor: actor, Version: version, Cursor: cursor, Limit: limit})
	}
	for _, role := range []string{"administrator", "soc_analyst", "read_only"} {
		out, err := list(commandActor(role, mine), "1.1.0", "", 0)
		require.NoError(t, err)
		require.Len(t, out.GetItems(), 3, role)
		require.EqualValues(t, 4, out.GetOutsideScope(), role)
		require.Empty(t, out.GetNextCursor())
	}
	first, err := list(commandActor("read_only", mine), "1.1.0", "", 2)
	require.NoError(t, err)
	require.Equal(t, recent[0], first.GetItems()[0].GetAgentId(), "lỗi mới nhất trước")
	newest := first.GetItems()[0]
	require.Equal(t, []string{recent[0], mine, "Kế toán", "1.0.0", contract.UpgradeReasonStorage, "còn 3 MB"}, []string{newest.GetMachineId(),
		newest.GetGroup().GetGroupId(), newest.GetGroup().GetName(), newest.GetFromVersion(), newest.GetReason(), newest.GetDetail()})
	require.NotNil(t, newest.GetFailedAt())
	require.True(t, newest.GetRetryable())
	second, err := list(commandActor("read_only", mine), "1.1.0", first.GetNextCursor(), 2)
	require.NoError(t, err)
	require.Len(t, second.GetItems(), 1)
	require.Empty(t, second.GetNextCursor())
	require.ElementsMatch(t, old, []string{first.GetItems()[1].GetAgentId(), second.GetItems()[0].GetAgentId()})

	whole, err := list(commandActor("administrator"), "1.1.0", "", 100)
	require.NoError(t, err)
	require.Len(t, whole.GetItems(), 7)
	require.Zero(t, whole.GetOutsideScope())

	// Đích của nhóm đã đổi thì không Thử lại được nữa, nhưng Máy vẫn trong danh sách lỗi.
	l.publish("1.2.0")
	l.saveTarget(mine, toVersion("1.2.0"))
	changed, err := list(commandActor("administrator", mine), "1.1.0", "", 0)
	require.NoError(t, err)
	for _, item := range changed.GetItems() {
		require.False(t, item.GetRetryable())
	}

	_, err = list(commandActor("administrator"), "1.2.0", first.GetNextCursor(), 0)
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST") // Trang của phiên bản khác.
	_, err = list(commandActor("administrator"), "mới nhất", "", 0)
	requireCommandError(t, err, codes.InvalidArgument, "INVALID_REQUEST")
	_, err = list(commandActor("auditor"), "1.1.0", "", 0)
	requireCommandError(t, err, codes.PermissionDenied, "FORBIDDEN")
	require.Empty(t, l.errors.String())
}
