package integration

import (
	"context"
	"database/sql"
	"log/slog"
	"strings"
	"sync/atomic"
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
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// Đường đi của lớp bảo vệ (LLD 9.4 phần hai, ticket 20 Phase 6): Status trên agent.status (Redpanda thật) → consumer của
// Agent Management → agent_protection → API quản trị. Status được ghi thẳng lên bus với giờ nhận chọn trước, nên bài không
// phải chờ; đồng hồ của trang Máy do bài đặt.

// protectionPage là lab đủ để gửi Status và đọc trang Máy.
type protectionPage struct {
	t       *testing.T
	l       *lab
	kafka   *kgo.Client
	client  am.AgentAdministrationServiceClient
	actor   *am.AdminActor
	token   string
	metrics *prometheus.Registry
	// pageNow: giờ của trang Máy, Unix nano.
	pageNow atomic.Int64
	// start: mốc giờ nhận của các Status, sau lúc mọi phiên của bài mở. Giờ nhận sớm hơn lúc mở phiên thì server coi Status
	// thuộc một phiên trước đó.
	start time.Time
	// marker: Agent đánh dấu, để biết consumer đã xử lý xong các tin trước.
	marker    *protectionAgent
	markerSeq int
}

// protectionAgent là một Agent đã đăng ký, đang có phiên, cùng số Status tiếp theo của nó.
type protectionAgent struct {
	g         *gatewayCaller
	machineID string
	seq       int64
}

// startProtectionPage dựng lab, consumer của agent.status và Agent đánh dấu. tokenUses là số Agent bài sẽ đăng ký, không
// tính Agent đánh dấu.
func startProtectionPage(t *testing.T, tokenUses int) *protectionPage {
	t.Helper()
	broker := enrollmentAlertBroker(t)
	p := &protectionPage{t: t, metrics: prometheus.NewRegistry(), start: time.Now().Add(time.Minute).Truncate(time.Millisecond)}
	p.pageNow.Store(time.Now().UnixNano())
	p.l = startLabWith(t, labOptions{statusBrokers: []string{broker}, presenceNow: func() time.Time { return time.Unix(0, p.pageNow.Load()) }})
	p.kafka = presenceTestKafka(t, broker)
	p.client, p.actor = pendingAdmin(t, p.l)
	p.token = p.l.createToken(t, tokenUses+1)

	protection, err := agentmanagement.NewProtectionMetrics(p.metrics)
	require.NoError(t, err)
	consumer, err := agentmanagement.NewStatusConsumer([]string{broker}, agentpresencecontract.Topic)
	require.NoError(t, err)
	workerCtx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		agentmanagement.RunStatusConsumer(workerCtx, sharedDB, consumer, time.Now, nil, nil, nil, nil, protection, slog.New(slog.DiscardHandler))
	}()
	t.Cleanup(func() { cancel(); <-done; consumer.Close() })
	p.marker = p.agent()
	return p
}

// agent đăng ký một Agent mới và mở phiên của nó.
func (p *protectionPage) agent() *protectionAgent {
	p.t.Helper()
	id, _ := enrolledAgent(p.t, p.l, p.token)
	g := p.l.asGateway(p.t, "gateway-protection-"+uuid.NewString()[:8], id, newQueueEpoch())
	_, err := g.open()
	require.NoError(p.t, err)
	out := &protectionAgent{g: g}
	require.NoError(p.t, sharedDB.QueryRowContext(p.t.Context(), `SELECT machine_id FROM agent WHERE agent_id = $1`, id.AgentID).Scan(&out.machineID))
	return out
}

// send ghi một Status của a lên bus với giờ nhận p.start + at; status nil thì gửi Status không có trường lớp bảo vệ.
func (p *protectionPage) send(a *protectionAgent, at time.Duration, protection *uplink.ProtectionStatus, hostname *string) {
	p.t.Helper()
	a.seq++
	publishAgentStatus(p.t, p.kafka, a.g.id.AgentID, agentpresencecontract.StatusHeaders(), &am.AgentStatus{
		GatewayInstanceId: a.g.instance, Session: a.g.session, InstallId: a.g.id.InstallID, QueueEpoch: a.g.epoch,
		RecordSeq: a.seq, ReceivedAtUnixMs: p.start.Add(at).UnixMilli(),
		Status: &uplink.StatusV1{Hostname: hostname, Protection: protection},
	})
}

// wait chờ consumer xử lý xong mọi tin đã gửi: tin của Agent đánh dấu đi sau chúng trên cùng partition.
func (p *protectionPage) wait() {
	p.t.Helper()
	p.markerSeq++
	name := "MOC-" + uuid.NewString()[:8]
	p.send(p.marker, time.Duration(p.markerSeq)*time.Millisecond, nil, proto.String(name))
	require.Eventually(p.t, func() bool {
		var got string
		err := sharedDB.QueryRowContext(p.t.Context(), `SELECT hostname FROM agent WHERE agent_id = $1`, p.marker.g.id.AgentID).Scan(&got)
		return err == nil && got == name
	}, 30*time.Second, 20*time.Millisecond)
}

// readAt đặt giờ trang là p.start + at, coi mọi phiên còn mở của các Agent trong agents vừa được thấy đúng lúc đó.
func (p *protectionPage) readAt(at time.Duration, agents ...*protectionAgent) {
	p.t.Helper()
	now := p.start.Add(at)
	p.pageNow.Store(now.UnixNano())
	for _, a := range agents {
		_, err := sharedDB.ExecContext(p.t.Context(), `UPDATE agent_session SET last_seen_at = $2 WHERE agent_id = $1 AND is_current`, a.g.id.AgentID, now)
		require.NoError(p.t, err)
	}
}

// machine đọc chi tiết Máy của a.
func (p *protectionPage) machine(a *protectionAgent) *am.Machine {
	p.t.Helper()
	got, err := p.client.GetMachine(p.t.Context(), &am.GetMachineRequest{Actor: p.actor, MachineId: a.machineID})
	require.NoError(p.t, err)
	return got.GetMachine()
}

// protectionRow là các cột của agent_protection mà bài kiểm.
type protectionRow struct {
	State, Reason   string
	Blank           bool
	BadMs, MissedMs int64
	Detail          string
}

// row đọc dòng agent_protection của a; found false khi chưa có.
func (p *protectionPage) row(a *protectionAgent) (protectionRow, bool) {
	p.t.Helper()
	var r protectionRow
	err := sharedDB.QueryRowContext(p.t.Context(), `
		SELECT state, coalesce(reason, ''), blank, bad_ms, missing_ms, coalesce(detail, '') FROM agent_protection WHERE agent_id = $1`,
		a.g.id.AgentID).Scan(&r.State, &r.Reason, &r.Blank, &r.BadMs, &r.MissedMs, &r.Detail)
	if err == sql.ErrNoRows {
		return r, false
	}
	require.NoError(p.t, err)
	return r, true
}

// ignored đọc bộ đếm phần Status bị bỏ theo lý do.
func (p *protectionPage) ignored(reason string) float64 {
	p.t.Helper()
	families, err := p.metrics.Gather()
	require.NoError(p.t, err)
	for _, family := range families {
		if family.GetName() != "edr_agent_management_protection_ignored_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "reason" && label.GetValue() == reason {
					return metric.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}

// Các giá trị Agent gửi, gọn cho bài.
func protectionOn() *uplink.ProtectionStatus {
	return &uplink.ProtectionStatus{State: uplink.ProtectionState_PROTECTION_STATE_ON}
}

func protectionOff() *uplink.ProtectionStatus {
	return &uplink.ProtectionStatus{State: uplink.ProtectionState_PROTECTION_STATE_OFF, Reason: uplink.ProtectionReason_PROTECTION_REASON_TURNED_OFF}
}

// Ca 1, 14 và 30 của LLD 9.4: Status không có trường, giá trị lạ, lời giải thích bẩn, và lý do đi kèm sai chỗ.
func TestProtectionStatusIsCleanedAndKeptAcrossBlankReports(t *testing.T) {
	p := startProtectionPage(t, 2)
	a, b := p.agent(), p.agent()
	minute := func(n int) time.Duration { return time.Duration(n) * time.Minute }

	// Agent bản cũ: "Chưa biết" và không có dòng.
	p.send(a, 0, nil, nil)
	p.wait()
	p.readAt(time.Second, a)
	require.Equal(t, "unknown", p.machine(a).GetProtection().GetState())
	_, found := p.row(a)
	require.False(t, found)

	// Đang bật kèm lý do: lưu đang bật, không lý do. Tắt không lý do: other. Tên trong cùng Status vẫn được đổi.
	p.send(a, time.Second, &uplink.ProtectionStatus{State: uplink.ProtectionState_PROTECTION_STATE_ON, Reason: uplink.ProtectionReason_PROTECTION_REASON_ENGINE}, nil)
	p.wait()
	row, found := p.row(a)
	require.True(t, found)
	require.Equal(t, protectionRow{State: "on"}, row)
	p.send(a, minute(1), &uplink.ProtectionStatus{State: uplink.ProtectionState_PROTECTION_STATE_OFF}, proto.String("MAY-TAT"))
	p.wait()
	p.readAt(minute(1)+time.Second, a)
	off := p.machine(a)
	require.Equal(t, "MAY-TAT", off.GetHostname())
	require.Equal(t, "off", off.GetProtection().GetState())
	require.Equal(t, "other", off.GetProtection().GetReason())
	since := off.GetProtection().GetSince().AsTime()

	// Bộ đếm cộng theo giờ nhận; Status trống giữ trạng thái và bộ đếm, rồi đếm tiếp (ca 1).
	for _, step := range []struct {
		at      time.Duration
		status  *uplink.ProtectionStatus
		badMs   int64
		blank   bool
		display string
	}{
		{minute(2), protectionOff(), 60_000, false, "off"},
		{minute(3), nil, 120_000, true, "unknown"},
		{minute(4), protectionOff(), 120_000, false, "off"}, // Quãng bắt đầu bằng "chưa biết" không cộng cho bên nào.
		{minute(5), protectionOff(), 180_000, false, "off"},
	} {
		p.send(a, step.at, step.status, nil)
		p.wait()
		row, _ := p.row(a)
		require.Equal(t, step.badMs, row.BadMs, "lúc %s", step.at)
		require.Equal(t, step.blank, row.Blank, "lúc %s", step.at)
		require.Equal(t, "off", row.State, "lúc %s", step.at)
		p.readAt(step.at+time.Second, a)
		got := p.machine(a).GetProtection()
		require.Equal(t, step.display, got.GetState(), "lúc %s", step.at)
		require.Equal(t, "off", got.GetLastState(), "lúc %s", step.at)
		require.Equal(t, since, got.GetSince().AsTime(), "cùng trạng thái thì mốc bắt đầu giữ nguyên")
	}

	// Trạng thái lạ: coi như không gửi, bộ đếm đứng yên. Lý do lạ: other. Lời giải thích bị cắt và làm sạch; phần còn lại
	// của Status vẫn được áp (ca 14).
	p.send(b, 0, protectionOff(), nil)
	p.send(b, minute(1), &uplink.ProtectionStatus{State: uplink.ProtectionState(99)}, proto.String("MAY-LA"))
	p.wait()
	row, _ = p.row(b)
	require.True(t, row.Blank)
	require.Equal(t, "off", row.State)
	require.Equal(t, "MAY-LA", p.machine(b).GetHostname())
	require.InDelta(t, 1, p.ignored("state"), 0)
	dirty := append([]byte("a\x00b\xff\n"), []byte(strings.Repeat("ạ", 5000))...)
	p.send(b, minute(2), &uplink.ProtectionStatus{State: uplink.ProtectionState_PROTECTION_STATE_ERROR, Reason: uplink.ProtectionReason(99), Detail: dirty}, nil)
	p.wait()
	row, _ = p.row(b)
	require.Equal(t, "error", row.State)
	require.Equal(t, "other", row.Reason)
	require.InDelta(t, 1, p.ignored("reason"), 0)
	require.Equal(t, 1000, len([]rune(row.Detail)))
	require.NotContains(t, row.Detail, "\x00")
	require.True(t, strings.HasPrefix(row.Detail, "ab"), "bỏ NUL và byte không phải UTF-8: %q", row.Detail[:8])
}

// Ca 24, 36 và 47 của LLD 9.4: trang tin Status tới đâu. Máy đang nối mà quá 3 phút không báo là "Chưa biết"; tắt chưa đủ
// 45 giây rồi mất kết nối thì giữ "đang bật"; tắt đủ lâu rồi mất kết nối thì giữ "bị tắt".
func TestProtectionStateOnMachinePageFollowsConnectionAndAge(t *testing.T) {
	p := startProtectionPage(t, 4)
	silent, future, brief, held := p.agent(), p.agent(), p.agent(), p.agent()

	p.send(silent, 0, protectionOn(), nil)
	p.send(future, 24*time.Hour, protectionOn(), nil) // Đồng hồ database nhảy, hay tin mang giờ sai.
	p.send(brief, 0, protectionOn(), nil)
	p.send(brief, 10*time.Second, protectionOff(), nil) // Cái OFF đứng một mình của một Agent làm sai lúc tắt máy.
	for _, at := range []time.Duration{0, 30 * time.Second, time.Minute} {
		p.send(held, at, protectionOff(), nil)
	}
	p.wait()

	p.readAt(179*time.Second, silent, future)
	require.Equal(t, "on", p.machine(silent).GetProtection().GetState())
	require.Equal(t, "unknown", p.machine(future).GetProtection().GetState(), "giờ nhận ở tương lai một ngày")
	p.readAt(181*time.Second, silent)
	stale := p.machine(silent)
	require.Equal(t, "online", stale.GetConnection())
	require.Equal(t, "unknown", stale.GetProtection().GetState())
	require.Equal(t, "on", stale.GetProtection().GetLastState())
	for filter, want := range map[string]int{"unknown": 1, "on": 0} { // Bộ lọc đọc cùng giá trị với cột.
		got, err := p.client.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: p.actor, Q: silent.machineID, ProtectionState: filter})
		require.NoError(t, err)
		require.Len(t, got.GetItems(), want, "bộ lọc %s", filter)
	}

	// Đang nối thì lời OFF được hiện ngay.
	p.readAt(11*time.Second, brief, held)
	require.Equal(t, "off", p.machine(brief).GetProtection().GetState())

	// Mất kết nối.
	for _, a := range []*protectionAgent{brief, held} {
		_, err := sharedDB.ExecContext(t.Context(), `UPDATE agent_session SET ended_at = $2, ended_reason = 'disconnected' WHERE agent_id = $1 AND is_current`,
			a.g.id.AgentID, p.start.Add(time.Minute))
		require.NoError(t, err)
	}
	p.readAt(2 * time.Minute)
	gone := p.machine(brief)
	require.Equal(t, "offline", gone.GetConnection())
	require.Equal(t, "on", gone.GetProtection().GetState())
	require.Equal(t, "off", gone.GetProtection().GetLastState())
	require.Equal(t, "off", p.machine(held).GetProtection().GetState())
}

// Ca 15 của LLD 9.4: bộ lọc năm giá trị khớp cột, chỉ trong phạm vi người xem, và Máy chỉ còn lịch sử không có khối này.
func TestProtectionFilterMatchesColumnWithinScope(t *testing.T) {
	p := startProtectionPage(t, 5)
	prefix := "BV-" + uuid.NewString()[:8] // Chỉ Máy của bài này, database dùng chung.
	agents := map[string]*protectionAgent{}
	for _, name := range []string{"on", "off", "error", "unknown", "ended"} {
		agents[name] = p.agent()
	}
	p.send(agents["on"], 0, protectionOn(), proto.String(prefix+"-on"))
	p.send(agents["off"], 0, protectionOff(), proto.String(prefix+"-off"))
	p.send(agents["error"], 0, &uplink.ProtectionStatus{State: uplink.ProtectionState_PROTECTION_STATE_ERROR}, proto.String(prefix+"-error"))
	p.send(agents["unknown"], 0, nil, proto.String(prefix+"-unknown"))
	p.send(agents["ended"], 0, protectionOff(), proto.String(prefix+"-ended"))
	p.wait()
	// Huỷ đăng ký: Máy chỉ còn lịch sử.
	ended := agents["ended"]
	identity := loadInternalIdentity(t, p.l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(p.l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = am.NewAgentLifecycleServiceClient(conn).UnenrollAgent(t.Context(), &am.UnenrollAgentRequest{
		Actor: p.actor, MachineId: ended.machineID, AgentId: ended.g.id.AgentID, Reason: "bài thử lớp bảo vệ",
	})
	require.NoError(t, err)
	p.readAt(time.Second, agents["on"], agents["off"], agents["error"], agents["unknown"])

	list := func(actor *am.AdminActor, filter string) []string {
		t.Helper()
		got, err := p.client.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: actor, Q: prefix, ProtectionState: filter, Limit: 100})
		require.NoError(t, err)
		var out []string
		for _, m := range got.GetItems() {
			name := strings.TrimPrefix(m.GetHostname(), prefix+"-")
			out = append(out, name)
			if filter != "" && filter != "not_on" {
				require.Equal(t, filter, m.GetProtection().GetState(), "cột khớp bộ lọc")
			}
		}
		return out
	}
	require.ElementsMatch(t, []string{"on", "off", "error", "unknown"}, list(p.actor, ""))
	require.ElementsMatch(t, []string{"on"}, list(p.actor, "on"))
	require.ElementsMatch(t, []string{"off"}, list(p.actor, "off"))
	require.ElementsMatch(t, []string{"error"}, list(p.actor, "error"))
	require.ElementsMatch(t, []string{"unknown"}, list(p.actor, "unknown"))
	require.ElementsMatch(t, []string{"off", "error"}, list(p.actor, "not_on"))

	outsider := &am.AdminActor{UserId: uuid.NewString(), Role: "soc_analyst", GroupIds: []string{uuid.NewString()}, Ip: "127.0.0.1"}
	require.Empty(t, list(outsider, "not_on"), "Máy ngoài phạm vi không lộ qua bộ lọc")
	require.Nil(t, p.machine(agents["ended"]).GetProtection(), "Máy chỉ còn lịch sử không có khối lớp bảo vệ")

	_, err = p.client.ListMachines(t.Context(), &am.ListMachinesRequest{Actor: p.actor, ProtectionState: "tat"})
	require.Error(t, err)
}
