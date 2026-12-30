package integration

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"slices"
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
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// Cộng dồn 15 phút, vòng quét Máy im lặng và cảnh báo riêng (LLD 9.4 mục 20 tới 22, ticket 20 Phase 6). Mỗi bài có
// database riêng, nên vòng quét chỉ thấy Máy của bài. Status đi qua agent.status và consumer thật, với giờ nhận chọn trước;
// vòng quét nhận giờ do bài đặt, nên 15 phút không phải đợi.

// protectionAlertLab là lab đủ để gửi Status, chạy vòng quét và đọc cảnh báo chờ gửi.
type protectionAlertLab struct {
	*upgradeLab
	broker   string
	kafka    *kgo.Client
	registry *prometheus.Registry
	measured *agentmanagement.ProtectionMetrics
	groupID  string
	// start: mốc giờ nhận của các Status, sau lúc mọi phiên của bài mở. Giờ nhận sớm hơn lúc mở phiên thì server coi Status
	// thuộc một phiên trước đó.
	start time.Time
	// sweepAt: giờ PostgreSQL mà vòng quét thấy.
	sweepAt time.Time
	sweeper *agentmanagement.ProtectionSweeper
	// marker: Máy đánh dấu, để biết consumer đã xử lý xong các tin trước, và để đường Status về luôn thông khi quét.
	marker  *protectionMachine
	markers int
}

// protectionMachine là một bản cài đang có phiên, cùng số Status tiếp theo của nó.
type protectionMachine struct {
	*upgradeAgent
	machineID string
	seq       int64
}

// startProtectionAlertLab dựng database riêng, broker và consumer của agent.status.
func startProtectionAlertLab(t *testing.T) *protectionAlertLab {
	t.Helper()
	l := &protectionAlertLab{
		upgradeLab: startUpgradeLab(t, nil),
		broker:     enrollmentAlertBroker(t),
		registry:   prometheus.NewRegistry(),
		start:      time.Now().Add(10 * time.Minute).Truncate(time.Millisecond),
	}
	l.groupID = l.group("Kế toán", "")
	l.kafka = presenceTestKafka(t, l.broker)
	var err error
	l.measured, err = agentmanagement.NewProtectionMetrics(l.registry)
	require.NoError(t, err)
	consumer, err := agentmanagement.NewStatusConsumer([]string{l.broker}, agentpresencecontract.Topic)
	require.NoError(t, err)
	workerCtx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		agentmanagement.RunStatusConsumer(workerCtx, l.runtime, consumer, time.Now, nil, nil, nil, nil, l.measured, slog.New(slog.DiscardHandler))
	}()
	t.Cleanup(func() { cancel(); <-done; consumer.Close() })
	l.restartSweeper()
	l.marker = l.machine()
	return l
}

// restartSweeper dựng vòng quét mới, như Agent Management vừa khởi động lại.
func (l *protectionAlertLab) restartSweeper() {
	l.sweeper = agentmanagement.NewProtectionSweeper(l.runtime,
		func(context.Context) (time.Time, error) { return l.sweepAt, nil }, slog.New(slog.DiscardHandler), l.measured)
}

// machine tạo một bản cài và mở phiên của nó.
func (l *protectionAlertLab) machine() *protectionMachine {
	l.t.Helper()
	m := &protectionMachine{upgradeAgent: l.agents(l.groupID, "1.0.0", 1)[0]}
	m.open("1.0.0", nil) // Phiên có queue_epoch, điều kiện để Status được áp.
	require.NoError(l.t, l.super.QueryRowContext(l.t.Context(), `SELECT machine_id FROM agent WHERE agent_id = $1`, m.id).Scan(&m.machineID))
	return m
}

// reconnect mở phiên mới cho m, như Agent nối lại.
func (m *protectionMachine) reconnect() { m.open("1.0.0", nil) }

// send ghi một Status của m trên phiên đang mở, với giờ nhận l.start + at; protection nil là Status không có trường đó.
func (l *protectionAlertLab) send(m *protectionMachine, at time.Duration, protection *uplink.ProtectionStatus) {
	l.t.Helper()
	l.publishStatus(m, at, &uplink.StatusV1{Protection: protection})
}

func (l *protectionAlertLab) publishStatus(m *protectionMachine, at time.Duration, body *uplink.StatusV1) {
	l.t.Helper()
	m.seq++
	publishAgentStatus(l.t, l.kafka, m.id, agentpresencecontract.StatusHeaders(), &am.AgentStatus{
		GatewayInstanceId: "g", Session: m.session, InstallId: m.install, QueueEpoch: m.epoch,
		RecordSeq: m.seq, ReceivedAtUnixMs: l.start.Add(at).UnixMilli(), Status: body,
	})
}

// each gửi cùng một trạng thái từ from tới hết to, cách nhau step.
func (l *protectionAlertLab) each(m *protectionMachine, from, to, step time.Duration, protection *uplink.ProtectionStatus) {
	l.t.Helper()
	for at := from; at <= to; at += step {
		l.send(m, at, protection)
	}
}

// wait chờ consumer xử lý xong mọi tin đã gửi: tin của Máy đánh dấu đi sau chúng trên cùng partition. at là giờ nhận của
// tin đánh dấu.
func (l *protectionAlertLab) wait(at time.Duration) {
	l.t.Helper()
	l.markers++
	name := fmt.Sprintf("MOC-%d", l.markers)
	l.publishStatus(l.marker, at, &uplink.StatusV1{Hostname: proto.String(name)})
	require.Eventually(l.t, func() bool {
		var got string
		err := l.super.QueryRowContext(l.t.Context(), `SELECT hostname FROM agent WHERE agent_id = $1`, l.marker.id).Scan(&got)
		return err == nil && got == name
	}, 30*time.Second, 10*time.Millisecond)
}

// sweep chạy một lượt vòng quét lúc l.start + at, không gửi thêm Status nào.
func (l *protectionAlertLab) sweep(at time.Duration) {
	l.t.Helper()
	l.sweepAt = l.start.Add(at)
	require.NoError(l.t, l.sweeper.Sweep(l.t.Context()))
}

// tick là một phút bình thường của tổ chức: Máy đánh dấu báo về lúc at, rồi vòng quét chạy lúc đó.
func (l *protectionAlertLab) tick(at time.Duration) {
	l.t.Helper()
	l.wait(at)
	l.sweep(at)
}

// protectionStep là một việc xảy ra lúc at trong kịch bản.
type protectionStep struct {
	at time.Duration
	do func()
}

// play chạy kịch bản từ phút 0 tới until: trước mỗi lượt quét, làm mọi việc có giờ không sau lượt đó, theo thứ tự giờ.
func (l *protectionAlertLab) play(until time.Duration, steps []protectionStep) {
	l.t.Helper()
	slices.SortStableFunc(steps, func(a, b protectionStep) int { return int(a.at - b.at) })
	next := 0
	for at := time.Duration(0); at <= until; at += time.Minute {
		for ; next < len(steps) && steps[next].at <= at; next++ {
			steps[next].do()
		}
		l.tick(at)
	}
	require.Equal(l.t, len(steps), next, "mọi việc của kịch bản đã chạy")
}

// alerts đọc các cảnh báo chờ gửi của m, mỗi cái thành "giờ/trạng thái/lý do/đã bao lâu"; "-" là Máy im lặng.
func (l *protectionAlertLab) alerts(m *protectionMachine) []string {
	l.t.Helper()
	rows, err := l.super.QueryContext(l.t.Context(), `
		SELECT occurred_at, state, reason, bad_ms FROM agent_protection_alert WHERE agent_id = $1 ORDER BY occurred_at`, m.id)
	require.NoError(l.t, err)
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var at time.Time
		var state, reason string
		var badMs sql.NullInt64
		require.NoError(l.t, rows.Scan(&at, &state, &reason, &badMs))
		lasted := "-"
		if badMs.Valid {
			lasted = (time.Duration(badMs.Int64) * time.Millisecond).String()
		}
		out = append(out, fmt.Sprintf("%s/%s/%s/%s", at.Sub(l.start), state, reason, lasted))
	}
	require.NoError(l.t, rows.Err())
	return out
}

// Trạng thái Agent gửi, ngoài protectionOn và protectionOff.
func protectionFailed() *uplink.ProtectionStatus {
	return &uplink.ProtectionStatus{State: uplink.ProtectionState_PROTECTION_STATE_ERROR, Reason: uplink.ProtectionReason_PROTECTION_REASON_DRIVER}
}

func protectionNoContent() *uplink.ProtectionStatus {
	return &uplink.ProtectionStatus{State: uplink.ProtectionState_PROTECTION_STATE_ERROR, Reason: uplink.ProtectionReason_PROTECTION_REASON_NO_CONTENT}
}

// min là số phút kể từ mốc của bài.
func minutes(n int) time.Duration { return time.Duration(n) * time.Minute }

// Ca 2, 3, 6, 21, 22, 23, 29 và 54 của LLD 9.4: đủ 15 phút thì đúng một cảnh báo cho mỗi đợt, đợt kết thúc khi bật đủ 5
// phút, và chỉ giờ nhận của server được tính.
func TestProtectionRaisesOneAlertPerEpisode(t *testing.T) {
	l := startProtectionAlertLab(t)

	// Ca 2: tắt 14 phút chưa có gì; phút 15 một cảnh báo; tắt tiếp hai giờ vẫn một.
	long := l.machine()
	l.each(long, 0, minutes(14), time.Minute, protectionOff())
	l.wait(minutes(14))
	require.Empty(t, l.alerts(long))
	l.each(long, minutes(15), minutes(135), time.Minute, protectionOff())
	// Status làm đủ 15 phút lại báo đã bật: vẫn cảnh báo, ghi trạng thái và lý do của lúc tắt.
	backOn := l.machine()
	l.each(backOn, 0, minutes(14), time.Minute, protectionFailed())
	l.send(backOn, minutes(15), protectionOn())

	// Ca 3: bật tắt mỗi vài phút suốt 200 phút thì một cảnh báo.
	flapping := l.machine()
	for at := 0; at < 200; at += 5 {
		l.each(flapping, minutes(at), minutes(at+2), time.Minute, protectionOff())
		l.each(flapping, minutes(at+3), minutes(at+4), time.Minute, protectionOn())
	}
	// Tắt 8 phút, bật 4 phút (chưa đủ 5 để kết thúc đợt), tắt tiếp: báo ở phút 19.
	paused := l.machine()
	l.each(paused, 0, minutes(7), time.Minute, protectionOff())
	l.each(paused, minutes(8), minutes(11), time.Minute, protectionOn())
	l.each(paused, minutes(12), minutes(25), time.Minute, protectionOff())
	// Đã báo, bật đủ 5 phút rồi lỗi thêm 15 phút: thêm một cảnh báo mới.
	again := l.machine()
	l.each(again, 0, minutes(15), time.Minute, protectionOff())
	l.each(again, minutes(16), minutes(20), time.Minute, protectionOn())
	l.each(again, minutes(21), minutes(40), time.Minute, protectionFailed())
	// Tắt 14 phút rồi bật 6 phút, lặp cả ngày: không cảnh báo nào (giới hạn ở mục 18.3).
	short := l.machine()
	for at := 0; at < 200; at += 20 {
		l.each(short, minutes(at), minutes(at+13), time.Minute, protectionOff())
		l.each(short, minutes(at+14), minutes(at+19), time.Minute, protectionOn())
	}

	// Ca 23: cùng phiên, Status cách nhau 181 giây suốt 5 giờ: một cảnh báo ở giây 905.
	sparse := l.machine()
	l.each(sparse, 0, 5*time.Hour, 181*time.Second, protectionOff())

	// Ca 29: chưa từng có bộ nhận diện thì không tính; đã từng bật rồi mất thì báo ở phút 15.
	never, lost := l.machine(), l.machine()
	l.each(never, 0, 5*time.Hour, 3*time.Minute, protectionNoContent())
	l.send(lost, 0, protectionOn())
	l.each(lost, time.Minute, minutes(30), time.Minute, protectionNoContent())

	// Ca 6: giờ nhận nhảy tới một ngày rồi về, phiên vẫn sống: báo sớm nhiều nhất 2 phút.
	jumped := l.machine()
	l.each(jumped, 0, minutes(3), time.Minute, protectionOff())
	l.send(jumped, 24*time.Hour+minutes(4), protectionOff())
	l.each(jumped, minutes(5), minutes(13), time.Minute, protectionOff())
	l.wait(minutes(13))
	require.Empty(t, l.alerts(jumped))
	l.send(jumped, minutes(14), protectionOff())

	// Ca 54: đồng hồ lùi một ngày, quá cả lúc phiên đang nối được mở. Máy đang tắt vẫn được báo, ở phút 16; Máy đang bật
	// không bị gì.
	behind, fine := l.machine(), l.machine()
	day := -24 * time.Hour
	l.each(behind, day-minutes(2), day-minutes(1), time.Minute, protectionOn())
	l.each(behind, day, day+minutes(20), time.Minute, protectionOff())
	l.each(fine, day, day+minutes(20), time.Minute, protectionOn())
	l.wait(minutes(14))

	require.Equal(t, []string{"15m0s/off/turned_off/15m0s"}, l.alerts(long), "một cảnh báo cho cả đợt")
	require.Equal(t, []string{"15m0s/error/driver/15m0s"}, l.alerts(backOn))
	require.Len(t, l.alerts(flapping), 1)
	require.Equal(t, []string{"19m0s/off/turned_off/15m0s"}, l.alerts(paused))
	require.Equal(t, []string{"15m0s/off/turned_off/15m0s", "36m0s/error/driver/15m0s"}, l.alerts(again))
	require.Empty(t, l.alerts(short))
	require.Equal(t, []string{"15m5s/off/turned_off/15m0s"}, l.alerts(sparse))
	require.Empty(t, l.alerts(never))
	require.Equal(t, []string{"16m0s/error/no_content/15m0s"}, l.alerts(lost))
	require.Equal(t, []string{"14m0s/off/turned_off/15m0s"}, l.alerts(jumped))
	require.Equal(t, []string{"-23h44m0s/off/turned_off/15m0s"}, l.alerts(behind))
	require.Empty(t, l.alerts(fine))

	// Ca 22: tắt 5 ngày, mỗi ngày khởi động lại một lần: một cảnh báo cho cả 5 ngày.
	week := l.machine()
	for d := range 5 {
		if d > 0 {
			week.reconnect()
		}
		base := time.Duration(d) * 24 * time.Hour
		l.each(week, base, base+minutes(20), time.Minute, protectionOff())
		l.wait(base + minutes(20))
	}
	require.Equal(t, []string{"15m0s/off/turned_off/15m0s"}, l.alerts(week))

	// Ca 21: lỗi suốt 300 phút, Agent khởi động lại mỗi 14 phút, Status đầu chưa có trường: một cảnh báo ở phút 17.
	restarting := l.machine()
	for m := range 301 {
		switch m % 14 {
		case 0: // Phút đầu của một phiên: Agent vừa khởi động nên chưa biết lớp bảo vệ ra sao.
			if m > 0 {
				restarting.reconnect()
			}
			l.send(restarting, minutes(m), nil)
		case 13: // Phút cuối của một phiên.
			l.send(restarting, minutes(m), protectionFailed())
			l.wait(minutes(m)) // Áp xong phiên này rồi mới mở phiên sau, như Agent thật khởi động lại.
		default:
			l.send(restarting, minutes(m), protectionFailed())
		}
	}
	l.wait(minutes(300))
	require.Equal(t, []string{"17m0s/error/driver/15m0s"}, l.alerts(restarting))
}

// Ca 4, 39, 48, 49 và 52 của LLD 9.4: quãng mất kết nối chỉ được tính khi phiên sau tự nói đủ 45 giây, hoặc phiên sau nữa
// vẫn nói tắt. Không có vòng quét, nên chỉ đường áp Status được kiểm.
func TestProtectionCountsTimeAwayOnlyWhenTheNewSessionConfirms(t *testing.T) {
	l := startProtectionAlertLab(t)

	// Ca 4 và 39: tắt 10 phút, mất kết nối 10 giờ, nối lại vẫn tắt: báo ở Status thứ hai sau khi nối lại, một lần.
	slept := l.machine()
	l.each(slept, 0, minutes(10), time.Minute, protectionOff())
	l.wait(minutes(10))
	var since time.Time
	require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT state_since FROM agent_protection WHERE agent_id = $1`, slept.id).Scan(&since))
	slept.reconnect()
	l.send(slept, 10*time.Hour+minutes(10), protectionOff())
	l.wait(10*time.Hour + minutes(10))
	require.Empty(t, l.alerts(slept), "lời đầu của phiên mới có thể là lời cũ gửi lại")
	l.each(slept, 10*time.Hour+minutes(11), 10*time.Hour+minutes(20), time.Minute, protectionOff())
	l.wait(10*time.Hour + minutes(20))
	require.Equal(t, []string{"10h11m0s/off/turned_off/10h11m0s"}, l.alerts(slept))
	var after time.Time
	require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT state_since FROM agent_protection WHERE agent_id = $1`, slept.id).Scan(&after))
	require.True(t, since.Equal(after), "since vẫn là lúc đầu")

	// Ca 39, phần đồng hồ nhảy đúng lúc đổi phiên: Máy đang bật, và Máy vừa gửi một tin tắt lúc tắt nguồn, không bị gì.
	running, poweringOff := l.machine(), l.machine()
	l.each(running, 0, minutes(5), time.Minute, protectionOn())
	l.each(poweringOff, 0, minutes(5), time.Minute, protectionOn())
	l.send(poweringOff, minutes(5)+55*time.Second, protectionOff())
	l.wait(minutes(6))
	running.reconnect()
	poweringOff.reconnect()
	l.each(running, 24*time.Hour, 24*time.Hour+minutes(20), time.Minute, protectionOn())
	l.each(poweringOff, 24*time.Hour, 24*time.Hour+minutes(20), time.Minute, protectionOn())
	l.wait(24*time.Hour + minutes(20))
	require.Empty(t, l.alerts(running))
	require.Empty(t, l.alerts(poweringOff))

	// Ca 48: nói tắt hai lần, đứt mạng khi còn một tin tắt chưa được Ack, được bật lại trong lúc đứt, 30 phút sau nối lại.
	// Ba tình huống của tin chưa Ack: chưa giữ chỗ (giờ nhận là lúc nối lại), đã giữ chỗ (giờ nhận là lúc trước khi đứt,
	// lên bus ở phiên mới), và đã lên bus trước khi đứt.
	day := -time.Hour // Trước lúc mọi phiên mới mở, để giờ nhận của tin đã giữ chỗ sớm hơn phiên gửi nốt nó.
	for _, tt := range []struct {
		name   string
		resend func(m *protectionMachine)
	}{
		{"chưa giữ chỗ", func(m *protectionMachine) { m.reconnect(); l.send(m, minutes(32), protectionOff()) }},
		{"đã giữ chỗ", func(m *protectionMachine) { m.reconnect(); l.send(m, day+minutes(2), protectionOff()) }},
		{"đã lên bus", func(m *protectionMachine) { l.send(m, day+minutes(2), protectionOff()); m.reconnect() }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := l.machine()
			base := day
			if tt.name == "chưa giữ chỗ" {
				base = 0
			}
			l.each(m, base, base+minutes(1), time.Minute, protectionOff())
			l.wait(minutes(1))
			tt.resend(m)
			now := minutes(32) + time.Second
			l.each(m, now, now+minutes(20), time.Minute, protectionOn())
			l.wait(now + minutes(20))
			require.Empty(t, l.alerts(m))
		})
	}
	// Vẫn tắt thì có một cảnh báo trong 2 phút sau khi nối.
	stillOff := l.machine()
	l.each(stillOff, 0, minutes(1), time.Minute, protectionOff())
	l.wait(minutes(1))
	stillOff.reconnect()
	l.each(stillOff, minutes(32), minutes(34), time.Minute, protectionOff())
	l.wait(minutes(34))
	require.Equal(t, []string{"33m0s/off/turned_off/33m0s"}, l.alerts(stillOff))

	// Ca 49: tin tắt lúc tắt máy tối qua đã giữ chỗ, sáng nay mới lên bus ở phiên mới, rồi một tin lỗi và mất kết nối. Coi
	// là hai phiên, nên chưa chắc và đường áp Status không báo.
	morning := l.machine()
	l.each(morning, -15*time.Hour, -15*time.Hour+minutes(3), time.Minute, protectionOn())
	l.wait(0)
	morning.reconnect()
	l.send(morning, -14*time.Hour, protectionOff())
	l.send(morning, 0, protectionFailed())
	l.wait(0)
	require.Empty(t, l.alerts(morning))
	var sure bool
	require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT sure FROM agent_protection WHERE agent_id = $1`, morning.id).Scan(&sure))
	require.False(t, sure)
	// Phiên mở trong cùng mili giây với giờ nhận thì vẫn là phiên đó: giờ nhận đã cắt về mili giây.
	sameInstant := l.machine()
	l.send(sameInstant, -time.Hour, protectionOn())
	l.wait(0)
	sameInstant.reconnect()
	var opened time.Time
	require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT opened_at FROM agent_session WHERE session_id = $1`,
		sameInstant.session.GetSessionId()).Scan(&opened))
	received := opened.Truncate(time.Millisecond).Sub(l.start)
	l.send(sameInstant, received, protectionOff())
	l.wait(0)
	var session string
	require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT session_id FROM agent_protection WHERE agent_id = $1`, sameInstant.id).Scan(&session))
	require.Equal(t, sameInstant.session.GetSessionId(), session)

	// Ca 52: ngủ cả đêm, tự thức sáu lần, mỗi lần 20 giây. Agent làm đúng (để trống rồi bật) thì không có gì.
	dozing := l.machine()
	l.each(dozing, 0, minutes(2), time.Minute, protectionOn())
	for hour := 1; hour <= 6; hour++ {
		l.wait(minutes(2))
		dozing.reconnect()
		woke := time.Duration(hour) * time.Hour
		l.send(dozing, woke, nil)
		l.send(dozing, woke+20*time.Second, protectionOn())
	}
	l.wait(minutes(2))
	require.Empty(t, l.alerts(dozing))
	// Agent báo lỗi mỗi lần thức (giới hạn ở mục 25.1): một cảnh báo.
	wrong := l.machine()
	l.each(wrong, 0, minutes(2), time.Minute, protectionOn())
	for hour := 1; hour <= 6; hour++ {
		l.wait(minutes(2))
		wrong.reconnect()
		woke := time.Duration(hour) * time.Hour
		l.send(wrong, woke, protectionFailed())
		l.send(wrong, woke+20*time.Second, protectionFailed())
	}
	l.wait(minutes(2))
	require.Len(t, l.alerts(wrong), 1)
}

// Ca 19, 34, 35, 37, 38, 43 và 45 của LLD 9.4: Máy im lặng khi đã chắc là đang tắt thì vòng quét báo lúc đủ 15 phút; Máy
// tắt nguồn, khởi động lại hay chỉ nói tắt chốc lát thì không. Ca 34 thu nhỏ còn 8 Máy tan ca và 4 Máy bị tắt thật.
func TestProtectionSweepRaisesSilentMachines(t *testing.T) {
	l := startProtectionAlertLab(t)
	var steps []protectionStep
	at := func(when time.Duration, do func()) { steps = append(steps, protectionStep{when, do}) }
	say := func(m *protectionMachine, when time.Duration, p *uplink.ProtectionStatus) {
		at(when, func() { l.send(m, when, p) })
	}
	sayEach := func(m *protectionMachine, from, to int, p *uplink.ProtectionStatus) {
		for i := from; i <= to; i++ {
			say(m, minutes(i), p)
		}
	}
	back := func(m *protectionMachine, when time.Duration) { at(when, m.reconnect) }
	seconds := func(n int) time.Duration { return time.Duration(n) * time.Second }

	// Ca 19: tắt 10 phút rồi mất kết nối; tắt 2 phút rồi mất kết nối: đều báo ở phút 15, và nối lại vẫn tắt thì không báo nữa.
	ten, two := l.machine(), l.machine()
	sayEach(ten, 0, 10, protectionOff())
	sayEach(two, 0, 2, protectionOff())
	back(ten, minutes(20))
	sayEach(ten, 20, 24, protectionOff())

	// Ca 37: cứ 14 phút nối 10 giây rồi mất; cứ 2 phút 50 giây nối một lần; hai lần nối ngắn rồi lần thứ ba ở lại.
	every14, every170, third := l.machine(), l.machine(), l.machine()
	say(every14, 0, protectionOff())
	for _, m := range []int{14, 28} {
		back(every14, minutes(m))
		say(every14, minutes(m), protectionOff())
	}
	say(every170, 0, protectionOff())
	for k := 1; k <= 10; k++ {
		back(every170, seconds(170*k))
		say(every170, seconds(170*k), protectionOff())
	}
	say(third, 0, protectionOff())
	back(third, minutes(6))
	say(third, minutes(6), protectionOff())
	back(third, minutes(12))
	sayEach(third, 12, 20, protectionOff())

	// Ca 38: nói tắt 44 giây rồi mất mạng thì không; 45 và 90 giây thì báo ở phút 15; tắt rồi lỗi cách 10 giây thì không.
	brief, enough, longer, stopping := l.machine(), l.machine(), l.machine(), l.machine()
	say(brief, 0, protectionOff())
	say(brief, seconds(44), protectionOff())
	say(enough, 0, protectionOff())
	say(enough, seconds(45), protectionOff())
	say(longer, 0, protectionOff())
	say(longer, seconds(90), protectionOff())
	say(stopping, 0, protectionOff())
	say(stopping, seconds(10), protectionFailed())

	// Ca 43: tắt 10 phút, khởi động lại, một Status không có trường này, rồi mất mạng hẳn: báo ở phút 15.
	blank := l.machine()
	sayEach(blank, 0, 10, protectionOff())
	back(blank, minutes(11))
	say(blank, minutes(11), nil)

	// Ca 45: Máy tắt 4 phút thì tin kẹt lại; vòng quét báo ở phút 15, tin tới sau ghi đang bật.
	stuck := l.machine()
	sayEach(stuck, 0, 4, protectionOff())
	say(stuck, minutes(17), protectionOn())

	// Ca 34: tan ca, Agent gửi một tin tắt vài giây trước khi mất kết nối, sáng nối lại đang bật. Bốn Máy bị tắt thật.
	var leaving, real []*protectionMachine
	for range 8 {
		m := l.machine()
		leaving = append(leaving, m)
		sayEach(m, 0, 4, protectionOn())
		say(m, minutes(4)+seconds(55), protectionOff())
		back(m, minutes(30))
		sayEach(m, 30, 32, protectionOn())
	}
	for range 4 {
		m := l.machine()
		real = append(real, m)
		say(m, 0, protectionOn())
		sayEach(m, 1, 5, protectionOff())
	}

	// Ca 35: khởi động lại 22 phút; hai lần liền mỗi lần 9 phút; tối tắt, sáng lỗi vài giây hay một phút rồi bật, bốn ngày;
	// như vậy nhưng tin sáng để trống. "Ngày" được thu ngắn: đêm là quãng im lặng, ban ngày bật đủ 5 phút.
	update, twice, mornings, quiet := l.machine(), l.machine(), l.machine(), l.machine()
	sayEach(update, 0, 3, protectionOn())
	say(update, minutes(3)+seconds(55), protectionOff())
	back(update, minutes(26))
	sayEach(update, 26, 28, protectionOn())
	sayEach(twice, 0, 2, protectionOn())
	say(twice, minutes(2)+seconds(30), protectionOff())
	back(twice, minutes(12))
	say(twice, minutes(12), protectionOn())
	say(twice, minutes(12)+seconds(30), protectionOff())
	back(twice, minutes(22))
	sayEach(twice, 22, 24, protectionOn())
	for day, morning := range []time.Duration{seconds(5), seconds(60), seconds(5), seconds(60)} {
		start := minutes(day * 10) // Sáng ở phút start, tan ca ở phút start+7, đêm tới phút start+10.
		for _, m := range []*protectionMachine{mornings, quiet} {
			first := protectionFailed()
			if m == quiet {
				first = nil
			}
			if day > 0 {
				back(m, start)
			}
			say(m, start, first)
			say(m, start+morning, protectionOn())
			sayEach(m, day*10+2, day*10+6, protectionOn())
			say(m, start+minutes(6)+seconds(55), protectionOff())
		}
	}

	l.play(minutes(45), steps)

	require.Equal(t, []string{"15m0s/off/turned_off/-"}, l.alerts(ten), "một lần, không nêu số phút")
	require.Equal(t, []string{"15m0s/off/turned_off/-"}, l.alerts(two))
	require.Equal(t, []string{"17m0s/off/turned_off/-"}, l.alerts(every14))
	require.Equal(t, []string{"19m50s/off/turned_off/17m0s"}, l.alerts(every170))
	require.Equal(t, []string{"15m0s/off/turned_off/15m0s"}, l.alerts(third))
	require.Empty(t, l.alerts(brief))
	require.Equal(t, []string{"15m0s/off/turned_off/-"}, l.alerts(enough))
	require.Equal(t, []string{"15m0s/off/turned_off/-"}, l.alerts(longer))
	require.Empty(t, l.alerts(stopping))
	require.Equal(t, []string{"15m0s/off/turned_off/-"}, l.alerts(blank))
	require.Equal(t, []string{"15m0s/off/turned_off/-"}, l.alerts(stuck))
	for i, m := range leaving {
		require.Emptyf(t, l.alerts(m), "Máy tan ca %d", i)
	}
	for i, m := range real {
		require.Equalf(t, []string{"16m0s/off/turned_off/-"}, l.alerts(m), "Máy bị tắt thật %d", i)
	}
	for name, m := range map[string]*protectionMachine{"cập nhật": update, "hai lần liền": twice, "sáng báo lỗi": mornings, "sáng để trống": quiet} {
		require.Emptyf(t, l.alerts(m), "ca 35: %s", name)
	}
}

// Ca 20 của LLD 9.4: vòng quét chỉ xét Máy im lặng khi đường Status về đã thông liền 5 phút. Mốc đó đặt lại khi Agent
// Management vừa chạy, không Máy nào báo về (Redpanda dừng), hai lượt cách quá 2 phút (đồng hồ nhảy tới), hay đồng hồ lùi.
func TestProtectionSweepWaitsForTheReportPath(t *testing.T) {
	l := startProtectionAlertLab(t)
	m := l.machine()
	l.each(m, 0, minutes(2), time.Minute, protectionOff())
	l.wait(minutes(2))
	held := func(want float64) {
		t.Helper()
		require.Equal(t, want, l.gauge("edr_agent_management_protection_sweep_held"))
	}
	none := func() {
		t.Helper()
		require.Empty(t, l.alerts(m))
	}

	// Tiến trình vừa chạy (phút 20), rồi không Máy nào báo về từ sau phút 22: mỗi lượt không nghe thấy gì lại đặt mốc.
	for i := 20; i <= 22; i++ {
		l.tick(minutes(i))
	}
	held(1)
	for i := 23; i <= 30; i++ {
		l.sweep(minutes(i))
	}
	none()
	held(1)
	// Đường thông lại ở phút 31, rồi hai lượt cách nhau 3 phút, rồi đồng hồ lùi: mỗi lần mốc dời theo.
	for i := 31; i <= 32; i++ {
		l.tick(minutes(i))
	}
	for i := 35; i <= 39; i++ {
		l.tick(minutes(i))
	}
	none()
	l.tick(minutes(38)) // Lùi: mốc là phút 38.
	for i := 39; i <= 42; i++ {
		l.tick(minutes(i))
	}
	none()
	held(1)
	l.tick(minutes(43))
	held(0)
	require.Equal(t, []string{"43m0s/off/turned_off/-"}, l.alerts(m))

	// Agent Management khởi động lại: Máy đủ giờ cũng phải đợi 5 phút.
	other := l.machine()
	l.each(other, minutes(44), minutes(46), time.Minute, protectionFailed())
	l.restartSweeper()
	for i := 61; i <= 65; i++ {
		l.tick(minutes(i))
		require.Empty(t, l.alerts(other))
	}
	l.tick(minutes(66))
	require.Equal(t, []string{"1h6m0s/error/driver/-"}, l.alerts(other))
	require.Equal(t, 2, l.count(`SELECT count(*) FROM agent_protection_alert WHERE published_at IS NULL`))
	// Giờ của vòng quét đi trước giờ thật, nên tuổi của cảnh báo chờ gửi phải dương.
	l.tick(minutes(67))
	require.Positive(t, l.gauge("edr_agent_management_protection_alert_unsent_age_seconds"))
}

// gauge đọc một số đo không nhãn.
func (l *protectionAlertLab) gauge(name string) float64 {
	l.t.Helper()
	families, err := l.registry.Gather()
	require.NoError(l.t, err)
	for _, family := range families {
		if family.GetName() == name {
			return family.GetMetric()[0].GetGauge().GetValue()
		}
	}
	l.t.Fatalf("không có số đo %s", name)
	return 0
}

// counterOf đọc một bộ đếm không nhãn.
func (l *protectionAlertLab) counterOf(name string) float64 {
	l.t.Helper()
	families, err := l.registry.Gather()
	require.NoError(l.t, err)
	for _, family := range families {
		if family.GetName() == name {
			return family.GetMetric()[0].GetCounter().GetValue()
		}
	}
	l.t.Fatalf("không có bộ đếm %s", name)
	return 0
}

// publishAlerts chạy vòng gửi tới khi ctx huỷ, trên producer tới broker cho trước.
func (l *protectionAlertLab) publishAlerts(broker string, unsendable prometheus.Counter) (stop func()) {
	l.t.Helper()
	producer, err := kgo.NewClient(kgo.SeedBrokers(broker))
	require.NoError(l.t, err)
	ctx, cancel := context.WithCancel(l.t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		agentmanagement.RunProtectionAlertPublisher(ctx, l.runtime, producer, slog.New(slog.DiscardHandler), unsendable, l.measured)
	}()
	stop = func() { cancel(); <-done; producer.Close() }
	l.t.Cleanup(stop)
	return stop
}

// messages đọc topic alert từ đầu tới khi có đủ n bản tin.
func (l *protectionAlertLab) messages(n int) []alertcontract.Message {
	l.t.Helper()
	consumer, err := kgo.NewClient(kgo.SeedBrokers(l.broker), kgo.ConsumeTopics(alertcontract.Topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	require.NoError(l.t, err)
	defer consumer.Close()
	var out []alertcontract.Message
	ctx, cancel := context.WithTimeout(l.t.Context(), 30*time.Second)
	defer cancel()
	for len(out) < n {
		fetches := consumer.PollFetches(ctx)
		require.NoError(l.t, fetches.Err(), "mới đọc được %d bản tin", len(out))
		fetches.EachRecord(func(r *kgo.Record) {
			m, err := alertcontract.Decode(r)
			require.NoError(l.t, err)
			out = append(out, m)
		})
	}
	return out
}

// Ca 2, 12 và 32 của LLD 9.4: bản tin của cảnh báo riêng; gửi lại giữ đúng mã; broker hỏng thì cảnh báo chờ; dòng không
// dựng được bản tin không chặn dòng sau.
func TestProtectionAlertsArePublishedOnce(t *testing.T) {
	l := startProtectionAlertLab(t)
	off, silent := l.machine(), l.machine()
	l.exec(`UPDATE agent SET hostname = 'KT-11' WHERE agent_id IN ($1, $2)`, off.id, silent.id)
	l.each(off, 0, minutes(15), time.Minute, protectionOff())
	l.each(silent, 0, minutes(2), time.Minute, protectionFailed())
	for i := 3; i <= 16; i++ {
		l.tick(minutes(i))
	}
	require.Len(t, l.alerts(off), 1)
	require.Len(t, l.alerts(silent), 1)

	// Broker chưa tới được: cảnh báo ở lại trong bảng.
	stop := l.publishAlerts("127.0.0.1:1", nil)
	require.Never(t, func() bool {
		return l.count(`SELECT count(*) FROM agent_protection_alert WHERE published_at IS NOT NULL`) > 0
	}, 2*time.Second, 100*time.Millisecond)
	stop()

	// Đổi nhóm và tên sau khi cảnh báo mà chưa gửi; thêm một dòng hỏng đứng đầu hàng.
	other := l.group("Kho", "")
	l.exec(`UPDATE agent SET group_id = $2, hostname = 'KHO-01' WHERE agent_id = $1`, off.id, other)
	l.exec(`INSERT INTO agent_protection_alert (agent_id, machine_id, group_id, hostname, state, reason, occurred_at, batch_id)
	        VALUES ($1, '00000000-0000-0000-0000-000000000000', $2, 'hỏng', 'off', 'other', $3, gen_random_uuid())`,
		off.id, l.groupID, l.start)
	unsendable := prometheus.NewCounter(prometheus.CounterOpts{Name: "test_unsendable_total", Help: "test"})
	l.registry.MustRegister(unsendable)
	l.publishAlerts(l.broker, unsendable)

	byMachine := map[string]alertcontract.Message{}
	for _, m := range l.messages(2) {
		byMachine[m.EntityValue] = m
	}
	first := byMachine[off.machineID]
	require.Equal(t, "Lớp bảo vệ bị tắt hoặc lỗi quá 15 phút", first.Title)
	require.Equal(t, alertcontract.SeverityHigh, first.Severity)
	require.Equal(t, 70, first.RiskScore)
	require.Equal(t, []string{"edr.machine_id"}, first.EntityFields)
	require.Equal(t, "Bị tắt: tắt trong phần cài đặt. Đã 15 phút không được bảo vệ. "+alertcontract.ProtectionOffAction, first.Description)
	require.Equal(t, l.groupID, first.Agents[0].GroupID.String(), "nhóm lúc ra quyết định")
	require.Equal(t, "KT-11", first.Agents[0].Hostname)
	require.Equal(t, "Lỗi: driver không nạp được. Agent báo vậy rồi mất liên lạc. "+alertcontract.ProtectionOffAction+" Hỏi người đang giữ Máy.",
		byMachine[silent.machineID].Description)
	require.Eventually(t, func() bool {
		return l.count(`SELECT count(*) FROM agent_protection_alert WHERE published_at IS NULL`) == 1
	}, 10*time.Second, 50*time.Millisecond, "chỉ còn dòng hỏng")
	require.Equal(t, float64(1), l.counterOf("test_unsendable_total"))

	// Bị giết sau khi broker nhận, trước khi ghi mốc: gửi lại cùng mã, Alert Management bỏ trùng.
	l.exec(`UPDATE agent_protection_alert SET published_at = NULL WHERE agent_id = $1 AND hostname = 'KT-11'`, off.id)
	var again []alertcontract.Message
	for _, m := range l.messages(3) {
		if m.EntityValue == off.machineID {
			again = append(again, m)
		}
	}
	require.Len(t, again, 2)
	require.Equal(t, again[0].OccurrenceID, again[1].OccurrenceID)
	require.Equal(t, again[0].AlertID, again[1].AlertID)
}

// Ca 11, 18 và 53 của LLD 9.4: dọn dòng cũ; và "command restored" quên đợt đang dở của bản sao. Không song song vì đặt
// biến môi trường của tiến trình test.
func TestProtectionPurgeAndRestoredDatabase(t *testing.T) {
	l := startProtectionAlertLab(t)
	dirty, alerted, running, gone := l.machine(), l.machine(), l.machine(), l.machine()
	l.each(dirty, 0, minutes(10), time.Minute, protectionOff())
	l.each(alerted, 0, minutes(16), time.Minute, protectionOff())
	l.each(running, 0, minutes(10), time.Minute, protectionOn())
	l.each(gone, 0, minutes(10), time.Minute, protectionOff())
	l.wait(minutes(16))

	// Ca 18: cảnh báo đã gửi quá 30 ngày, đợt rỗng và trạng thái của bản cài đã kết thúc bị xoá; phần còn lại ở nguyên.
	l.exec(`INSERT INTO agent_protection_burst (burst_id, started_at) VALUES ($1, now()), ($2, now())`, uuid.NewString(), uuid.NewString())
	var open string
	require.NoError(t, l.super.QueryRowContext(t.Context(), `SELECT burst_id FROM agent_protection_burst LIMIT 1`).Scan(&open))
	l.exec(`INSERT INTO agent_protection_alert (agent_id, machine_id, group_id, hostname, state, reason, occurred_at, batch_id, published_at, burst_id)
	        VALUES ($1, $2, $3, 'cũ',    'off', 'other', now(), gen_random_uuid(), now() - interval '31 days', NULL),
	               ($1, $2, $3, 'mới',   'off', 'other', now(), gen_random_uuid(), now() - interval '29 days', NULL),
	               ($1, $2, $3, 'chờ',   'off', 'other', now() - interval '40 days', gen_random_uuid(), NULL, NULL),
	               ($1, $2, $3, 'đợt',   'off', 'other', now(), gen_random_uuid(), now(), $4)`,
		running.id, running.machineID, l.groupID, open)
	l.exec(`UPDATE agent SET lifecycle = 'unenrolled' WHERE agent_id = $1`, gone.id)
	l.sweep(time.Hour)
	require.Equal(t, 0, l.count(`SELECT count(*) FROM agent_protection_alert WHERE hostname = 'cũ'`))
	require.Equal(t, 3, l.count(`SELECT count(*) FROM agent_protection_alert WHERE hostname IN ('mới', 'chờ', 'đợt')`))
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_protection_burst`), "đợt không còn dòng nào bị xoá")
	require.Equal(t, 0, l.count(`SELECT count(*) FROM agent_protection WHERE agent_id = $1`, gone.id))
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_protection WHERE agent_id = $1`, dirty.id))

	// Ca 11 và 53: khôi phục bản sao chụp lúc một Máy đang tắt được 10 phút.
	row := func(m *protectionMachine) string {
		var out string
		require.NoError(t, l.super.QueryRowContext(t.Context(), `
			SELECT concat_ws('/', state, blank, sure, bad_ms, alerted_at IS NOT NULL) FROM agent_protection WHERE agent_id = $1`, m.id).Scan(&out))
		return out
	}
	alertedBefore, runningBefore := row(alerted), row(running)
	require.Equal(t, "off/f/t/600000/f", row(dirty))
	t.Setenv("EDR_AGENT_MANAGEMENT_DATABASE_URL", engineDSN(t, l.name, "agent_management_runtime"))
	l.runtime.SetMaxIdleConns(0) // Lệnh đòi không còn kết nối nào của dịch vụ.
	var out strings.Builder
	require.Eventually(t, func() bool {
		return agentmanagement.Command(t.Context(), []string{"command", "restored", "keep"}, &out) == nil
	}, 10*time.Second, 50*time.Millisecond)
	require.Equal(t, "off/t/f/0/f", row(dirty), "đợt dở bị quên")
	require.Equal(t, alertedBefore, row(alerted), "đợt đã có dấu giữ nguyên")
	require.Equal(t, runningBefore, row(running))

	// Không nối lại thì không bao giờ bị báo vì đợt cũ; nối lại mà vẫn tắt thì đếm từ đầu.
	l.restartSweeper()
	for i := 20; i <= 40; i++ {
		l.tick(minutes(i))
	}
	require.Empty(t, l.alerts(dirty))
	dirty.reconnect()
	l.each(dirty, minutes(41), minutes(55), time.Minute, protectionOff())
	l.wait(minutes(55))
	require.Empty(t, l.alerts(dirty))
	l.send(dirty, minutes(56), protectionOff())
	l.wait(minutes(56))
	require.Equal(t, []string{"56m0s/off/turned_off/15m0s"}, l.alerts(dirty))
}

// releases dựng một client của các nút phát hành bộ nhận diện trên Agent Management của phòng thử, để dùng lại stock,
// releaseAll và pause của contentLab trên cùng database.
func (l *protectionAlertLab) releases() *contentLab {
	l.t.Helper()
	conn, err := grpc.NewClient(l.address, grpc.WithTransportCredentials(credentials.NewTLS(
		loadInternalIdentity(l.t, l.identities, mtls.APIGateway).ClientTLS(mtls.AgentManagement))))
	require.NoError(l.t, err)
	l.t.Cleanup(func() { _ = conn.Close() })
	return &contentLab{groupTreeLab: l.groupTreeLab, content: am.NewAgentContentServiceClient(conn)}
}

// Ca 44 của LLD 9.4, và mốc 4 giờ của ca 29 (Đ19, Q43): Máy chưa từng có bộ nhận diện chỉ được đếm khi server có bản để giao
// cho nó, chỉ đếm lúc còn nối, và đủ 4 giờ thì có cảnh báo, riêng hay chung.
func TestProtectionRaisesMachinesThatNeverGetContent(t *testing.T) {
	l := startProtectionAlertLab(t)
	content := l.releases()
	every := 2 * time.Minute // Cùng một phiên, cách nhau dưới 3 phút: mọi quãng được tính đủ.
	// missing đọc bộ đếm "thiếu bộ nhận diện từ lúc cài" lớn nhất trong các Máy, tính bằng phút.
	missing := func(machines ...*protectionMachine) int {
		return l.count(`SELECT COALESCE(max(missing_ms), 0) / 60000 FROM agent_protection WHERE agent_id = ANY($1::uuid[])`, ids(machines))
	}
	// wave: mọi Máy của machines cùng báo thiếu bộ nhận diện từ from tới hết to, xen nhau theo giờ nhận.
	wave := func(machines []*protectionMachine, from, to time.Duration) {
		var events []protectionEvent
		for _, m := range machines {
			for at := from; at <= to; at += every {
				events = append(events, protectionEvent{at, m, protectionNoContent()})
			}
		}
		l.inOrder(events)
	}

	// Ca 29: chưa phát hành bộ nhận diện nào, 21 Máy thiếu quá 4 giờ: không đếm, không cảnh báo.
	early := l.many(21)
	wave(early, 0, hours(4)+minutes(30))
	require.Zero(t, l.alertedMachines(early))
	require.Zero(t, missing(early...))

	content.stock("1.0.0")
	content.releaseAll("1.0.0")

	// Máy tải hỏng mãi: một cảnh báo ở giờ thứ 4, và không báo lại ở giờ thứ 5.
	base := hours(10)
	stuck := l.machine()
	wave([]*protectionMachine{stuck}, base, base+hours(5))
	// Tải xong sau 3 giờ 50 phút: không cảnh báo.
	slow := l.machine()
	wave([]*protectionMachine{slow}, base, base+hours(3)+minutes(48))
	l.each(slow, base+hours(3)+minutes(50), base+hours(5), every, protectionOn())
	// Thiếu 10 phút, tắt máy ba ngày, vẫn thiếu: lúc tắt không được đếm.
	off := l.machine()
	wave([]*protectionMachine{off}, base, base+minutes(10))
	l.wait(base + minutes(10)) // Status của phiên cũ phải được áp trước khi phiên mới mở.
	off.reconnect()
	back := base + 72*time.Hour
	wave([]*protectionMachine{off}, back, back+minutes(20))

	require.Equal(t, []string{"14h0m0s/error/no_content/4h0m0s"}, l.alerts(stuck))
	require.Empty(t, l.alerts(slow))
	require.Empty(t, l.alerts(off))
	require.Equal(t, 30, missing(off), "10 phút trước khi tắt và 20 phút sau khi bật")

	// 21 Máy cùng tải hỏng: một cảnh báo chung, không cảnh báo riêng nào.
	burst := l.many(21)
	wave(burst, hours(100), hours(104)+minutes(10))
	require.Equal(t, "riêng 0; đợt [21]", l.grouped(burst))

	// Bản duy nhất đang tạm dừng: không có gì để giao, nên không đếm.
	content.pause("released")
	held := l.machine()
	wave([]*protectionMachine{held}, hours(200), hours(205))
	require.Empty(t, l.alerts(held))
	require.Zero(t, missing(held))
}
