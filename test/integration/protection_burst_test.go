package integration

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// Cảnh báo chung khi quá 20 Máy cùng mất lớp bảo vệ trong một giờ (LLD 9.4 mục 22.1 và 22.4, ticket 20 Phase 6 bước 3).
// Dùng lại lab của protection_alert_test.go: Status đi qua consumer thật với giờ nhận chọn trước.

// protectionEvent là một Status của một Máy, chưa gửi.
type protectionEvent struct {
	at         time.Duration // Giờ nhận, tính từ mốc của bài.
	machine    *protectionMachine
	protection *uplink.ProtectionStatus
}

// many tạo n bản cài đang có phiên.
func (l *protectionAlertLab) many(n int) []*protectionMachine {
	l.t.Helper()
	out := make([]*protectionMachine, n)
	for i := range out {
		out[i] = l.machine()
	}
	return out
}

// episode là các Status để m đủ đúng 15 phút ở Status cuối: nói p từ from, cách nhau 3 phút.
func episode(m *protectionMachine, from time.Duration, p *uplink.ProtectionStatus) []protectionEvent {
	out := []protectionEvent{}
	for at := time.Duration(0); at <= minutes(15); at += minutes(3) {
		out = append(out, protectionEvent{from + at, m, p})
	}
	return out
}

// spread: Máy thứ i tắt từ from + i*gap. gap 0 là cả nhóm tắt cùng lúc.
func spread(machines []*protectionMachine, from, gap time.Duration) []protectionEvent {
	out := []protectionEvent{}
	for i, m := range machines {
		out = append(out, episode(m, from+time.Duration(i)*gap, protectionOff())...)
	}
	return out
}

// inOrder gửi theo thứ tự giờ nhận, như Status của nhiều Máy tới xen nhau, rồi chờ consumer xử lý xong. Cùng giờ thì giữ thứ
// tự trong danh sách.
func (l *protectionAlertLab) inOrder(events []protectionEvent) {
	l.t.Helper()
	slices.SortStableFunc(events, func(a, b protectionEvent) int { return int(a.at - b.at) })
	last := time.Duration(0)
	for _, e := range events {
		l.send(e.machine, e.at, e.protection)
		last = e.at
	}
	l.wait(last)
}

// ids trả agent_id của các Máy, cho ANY($1::uuid[]).
func ids(machines []*protectionMachine) []string {
	out := make([]string, len(machines))
	for i, m := range machines {
		out[i] = m.id
	}
	return out
}

// grouped tóm tắt các Máy đã được cảnh báo thế nào: "riêng N; đợt [s1 s2]". N là số dòng cảnh báo riêng của các Máy ấy
// (Máy được chép sang đợt chung vẫn còn dòng riêng), còn mỗi s là số Máy khác nhau của một đợt có Máy ấy, theo giờ mở đợt.
func (l *protectionAlertLab) grouped(machines []*protectionMachine) string {
	l.t.Helper()
	alone := l.count(`SELECT count(*) FROM agent_protection_alert WHERE burst_id IS NULL AND agent_id = ANY($1::uuid[])`, ids(machines))
	rows, err := l.super.QueryContext(l.t.Context(), `
		SELECT count(DISTINCT r.machine_id) FROM agent_protection_alert r JOIN agent_protection_burst b USING (burst_id)
		WHERE b.burst_id IN (SELECT burst_id FROM agent_protection_alert WHERE agent_id = ANY($1::uuid[]))
		GROUP BY b.burst_id, b.started_at ORDER BY b.started_at`, ids(machines))
	require.NoError(l.t, err)
	defer func() { _ = rows.Close() }()
	var sizes []string
	for rows.Next() {
		var n int
		require.NoError(l.t, rows.Scan(&n))
		sizes = append(sizes, fmt.Sprint(n))
	}
	require.NoError(l.t, rows.Err())
	return fmt.Sprintf("riêng %d; đợt [%s]", alone, strings.Join(sizes, " "))
}

// alertedMachines đếm số Máy khác nhau đã có cảnh báo, riêng hay chung.
func (l *protectionAlertLab) alertedMachines(machines []*protectionMachine) int {
	l.t.Helper()
	return l.count(`SELECT count(DISTINCT machine_id) FROM agent_protection_alert WHERE agent_id = ANY($1::uuid[])`, ids(machines))
}

// doubled đếm số Máy nằm ở hơn một đợt.
func (l *protectionAlertLab) doubled() int {
	l.t.Helper()
	return l.count(`SELECT count(*) FROM (SELECT machine_id FROM agent_protection_alert WHERE burst_id IS NOT NULL
		GROUP BY machine_id HAVING count(DISTINCT burst_id) > 1) d`)
}

// hours là số giờ kể từ mốc của bài; các kịch bản trong một lab cách nhau vài giờ để không đếm lẫn nhau.
func hours(n int) time.Duration { return time.Duration(n) * time.Hour }

// Ca 7, 27, 31 và 50 của LLD 9.4: đúng 20 Máy thì vẫn riêng, 21 Máy thì chung; Máy đã cảnh báo từ trước và bản cài lại của
// cùng một Máy không làm con số tăng.
func TestProtectionBurstNeedsMoreThanTwentyMachines(t *testing.T) {
	l := startProtectionAlertLab(t)

	twenty := l.many(20)
	l.inOrder(spread(twenty, 0, 0))
	require.Equal(t, "riêng 20; đợt []", l.grouped(twenty), "Q28 nói quá 20")

	together := l.many(21)
	l.inOrder(spread(together, hours(3), 0))
	require.Equal(t, "riêng 0; đợt [21]", l.grouped(together), "Máy đầu tiên đã thấy 20 Máy kia sắp tới lượt")

	// 21 Máy rải 50 phút: các Máy đầu có cảnh báo riêng vì chưa ai biết sẽ có thêm, rồi một cảnh báo chung có đủ 21 Máy.
	scattered := l.many(21)
	l.inOrder(spread(scattered, hours(6), 150*time.Second))
	require.Equal(t, "riêng 16; đợt [21]", l.grouped(scattered))

	// Ca 50: Máy thứ 22 đủ giờ 40 phút sau Máy cuối. Trong một giờ đó chỉ có 10 Máy, vì dòng chép giữ giờ của chính Máy đó.
	late := l.many(1)
	l.inOrder(spread(late, hours(6)+minutes(50)+minutes(40), 0))
	require.Equal(t, "riêng 1; đợt []", l.grouped(late))
	require.Equal(t, "riêng 16; đợt [21]", l.grouped(scattered))

	// Ca 27: 20 Máy đã cảnh báo từ ba ngày trước, vẫn tắt. Hôm nay thêm một Máy: một cảnh báo riêng.
	old := l.many(20)
	l.inOrder(spread(old, hours(12), 0))
	require.Equal(t, "riêng 20; đợt []", l.grouped(old))
	today := l.many(1)
	l.inOrder(spread(today, hours(84), 0))
	require.Equal(t, "riêng 1; đợt []", l.grouped(today))

	// Ca 31: 19 Máy vừa cảnh báo, một Máy thứ 20 cảnh báo rồi cài lại Agent và bản mới lại đủ 15 phút: vẫn là 20 Máy.
	others := l.many(20)
	l.inOrder(spread(others, hours(96), 0))
	require.Equal(t, "riêng 20; đợt []", l.grouped(others))
	first, again := others[0], l.machine()
	l.exec(`UPDATE agent SET lifecycle = 'replaced', replaced_by = $2 WHERE agent_id = $1`, first.id, again.id)
	l.exec(`UPDATE agent SET machine_id = $2 WHERE agent_id = $1`, again.id, first.machineID)
	l.inOrder(spread([]*protectionMachine{again}, hours(96)+minutes(16), 0))
	require.Equal(t, "riêng 1; đợt []", l.grouped([]*protectionMachine{again}))
}

// Ca 26 và 42 của LLD 9.4 (Đ18): đợt đã nguội không hút Máy lẻ; một đợt chỉ nhận Máy trong một giờ từ lúc mở.
func TestProtectionBurstTakesMachinesForOneHour(t *testing.T) {
	l := startProtectionAlertLab(t)

	// Ca 26: 21 Máy cùng tắt, rồi cứ 50 phút thêm một Máy. Máy ở phút 50 vào đợt; 35 Máy sau đều có cảnh báo riêng.
	first, singles := l.many(21), l.many(36)
	events := spread(first, 0, 0)
	events = append(events, spread(singles, minutes(50), minutes(50))...)
	l.inOrder(events)
	require.Equal(t, "riêng 0; đợt [22]", l.grouped(first))
	require.Equal(t, "riêng 35; đợt [22]", l.grouped(singles))

	// Ca 26, giới hạn ở mục 25.1: đợt chung chỉ có một Máy thật (20 Máy kia tự khỏi trước phút 15) rồi thêm một Máy lẻ.
	real, healed, single := l.many(1), l.many(20), l.many(1)
	base := hours(48)
	events = episode(real[0], base, protectionOff())
	for _, m := range healed { // Lỗi từ phút 9, bật lại ở phút 17 nên chưa bao giờ đủ 15 phút.
		for _, at := range []time.Duration{minutes(9), minutes(12)} {
			events = append(events, protectionEvent{base + at, m, protectionFailed()})
		}
		events = append(events, protectionEvent{base + minutes(17), m, protectionOn()})
	}
	events = append(events, spread(single, base+minutes(20), 0)...)
	l.inOrder(events)
	require.Equal(t, "riêng 0; đợt [1]", l.grouped(real))
	require.Equal(t, "riêng 1; đợt []", l.grouped(single))
	require.Equal(t, 0, l.alertedMachines(healed))

	// Ca 42: 150 Máy tắt cách nhau 2 phút: sự cố lan suốt buổi là mỗi giờ một cảnh báo chung. Đợt đầu mở khi Máy thứ 16 đủ
	// giờ, vì lúc đó đã thấy thêm 5 Máy còn không quá 10 phút nữa là tới lượt.
	steady := l.many(150)
	l.inOrder(spread(steady, hours(96), minutes(2)))
	require.Equal(t, "riêng 15; đợt [45 30 30 30 15]", l.grouped(steady))
	require.Equal(t, 150, l.alertedMachines(steady), "không Máy nào sót")
	require.Zero(t, l.doubled(), "không Máy nào ở hai đợt")

	// Ca 42: sáu đợt 25 Máy cách nhau 55 phút.
	waves := [][]*protectionMachine{}
	events = nil
	for i := range 6 {
		wave := l.many(25)
		waves = append(waves, wave)
		events = append(events, spread(wave, hours(120)+time.Duration(i)*minutes(55), 0)...)
	}
	l.inOrder(events)
	require.Equal(t, "riêng 0; đợt [50 50 50]", l.grouped(slices.Concat(waves...)))
	require.Zero(t, l.doubled())
}

// Ca 6, 8 và 51 của LLD 9.4: chỉ giờ nhận của Status được dùng, nên đọc bù hay đồng hồ lệch không đổi cách gộp; và Máy chưa
// chắc là đang tắt thì không được đếm.
func TestProtectionBurstCountsByReceivedTime(t *testing.T) {
	l := startProtectionAlertLab(t)

	// Ca 8: mọi Status được đọc bù sau một giờ. Lùi giờ mở phiên để giờ nhận cũ vẫn thuộc phiên đó.
	backlog := l.many(21)
	l.exec(`UPDATE agent_session SET opened_at = opened_at - interval '3 hours' WHERE agent_id = ANY($1::uuid[])`, ids(backlog))
	l.inOrder(spread(backlog, -minutes(75), 0))
	require.Equal(t, "riêng 0; đợt [21]", l.grouped(backlog))

	// Ca 8, ba partition lệch nhau 9 phút: nhóm thứ nhất được đọc tới phút 15 khi hai nhóm kia mới được đọc tới phút 6.
	skewed := l.many(21)
	lag := []protectionEvent{}
	ahead := []protectionEvent{}
	rest := []protectionEvent{}
	for i, m := range skewed {
		for _, e := range episode(m, hours(3), protectionOff()) {
			switch {
			case i < 7:
				ahead = append(ahead, e)
			case e.at <= hours(3)+minutes(6):
				lag = append(lag, e)
			default:
				rest = append(rest, e)
			}
		}
	}
	l.inOrder(lag)
	l.inOrder(ahead)
	l.inOrder(rest)
	require.Equal(t, "riêng 0; đợt [21]", l.grouped(skewed))

	// Ca 6: đồng hồ PostgreSQL nhanh một ngày lúc đang có đợt chung mở, rồi được chỉnh lại. 21 Máy tắt sau đó mở đợt mới.
	future := l.many(21)
	l.inOrder(spread(future, hours(30), 0))
	require.Equal(t, "riêng 0; đợt [21]", l.grouped(future))
	now := l.many(21)
	l.inOrder(spread(now, hours(6), 0))
	require.Equal(t, "riêng 0; đợt [21]", l.grouped(now))

	// Ca 51: sáng, 30 Máy của một Agent làm sai báo lỗi 40 giây lúc mở, đúng lúc một Máy bị tắt thật đủ 15 phút. 30 Máy đó
	// chưa chắc nên không được đếm: một cảnh báo riêng, không cảnh báo chung.
	real, faulty := l.many(1), l.many(30)
	base := hours(9)
	events := episode(real[0], base, protectionOff())
	for _, m := range faulty {
		events = append(events,
			protectionEvent{base + minutes(14), m, protectionFailed()},
			protectionEvent{base + minutes(14) + 40*time.Second, m, protectionFailed()})
	}
	l.inOrder(events)
	require.Equal(t, "riêng 1; đợt []", l.grouped(real))
	require.Equal(t, 0, l.alertedMachines(faulty))
}

// Phần 25 Máy của ca 48 trong LLD 9.4: nói tắt hai lần, đứt mạng khi còn một tin tắt đã giữ chỗ, được bật lại trong lúc đứt,
// 30 phút sau nối lại thì không cảnh báo nào; vẫn tắt thì một cảnh báo chung trong 2 phút sau khi nối.
func TestProtectionBurstAfterReconnect(t *testing.T) {
	l := startProtectionAlertLab(t)
	healed, stillOff := l.many(25), l.many(25)
	day := -time.Hour // Trước lúc mọi phiên mới mở, để giờ nhận của tin đã giữ chỗ sớm hơn phiên gửi nốt nó.
	before := []protectionEvent{}
	for _, m := range healed {
		before = append(before, protectionEvent{day, m, protectionOff()}, protectionEvent{day + minutes(1), m, protectionOff()})
	}
	for _, m := range stillOff {
		before = append(before, protectionEvent{0, m, protectionOff()}, protectionEvent{minutes(1), m, protectionOff()})
	}
	l.inOrder(before)

	for _, m := range healed {
		m.reconnect()
		l.send(m, day+minutes(2), protectionOff())
	}
	after := []protectionEvent{}
	for i := 32; i <= 52; i++ {
		for _, m := range healed {
			after = append(after, protectionEvent{minutes(i), m, protectionOn()})
		}
	}
	l.inOrder(after)
	require.Equal(t, 0, l.alertedMachines(healed))

	// Các Máy đã bật lại không được đếm vào đây, nên 25 Máy vẫn tắt tự chúng đủ quá 20.
	after = nil
	for _, m := range stillOff {
		m.reconnect()
		for i := 32; i <= 34; i++ {
			after = append(after, protectionEvent{minutes(i), m, protectionOff()})
		}
	}
	l.inOrder(after)
	require.Equal(t, "riêng 0; đợt [25]", l.grouped(stillOff))
}

// Ca 7 (30 kết nối), phần 21 Máy của ca 19 và ca 41 của LLD 9.4: Máy im lặng cũng được gộp, kể cả khi nhiều giao dịch quyết
// định cùng lúc.
func TestProtectionBurstFromSilentMachines(t *testing.T) {
	l := startProtectionAlertLab(t)

	// 30 Máy tắt hai phút rồi mất kết nối; 30 vòng quét trên 30 kết nối cùng quyết định ở phút 15: một đợt.
	thirty := l.many(30)
	events := []protectionEvent{}
	for i := 0; i <= 2; i++ {
		for _, m := range thirty {
			events = append(events, protectionEvent{minutes(i), m, protectionOff()})
		}
	}
	l.inOrder(events)
	wide, err := postgres.Open(t.Context(), engineDSN(t, l.name, "agent_management_runtime"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = wide.Close() })
	wide.SetMaxOpenConns(40)
	sweepers := make([]*agentmanagement.ProtectionSweeper, 30)
	for i := range sweepers {
		sweepers[i] = agentmanagement.NewProtectionSweeper(wide, l.sweepClock, slog.New(slog.DiscardHandler), nil)
	}
	for minute := 10; minute <= 15; minute++ { // Mỗi vòng quét phải thấy đường Status về thông liền 5 phút.
		l.wait(minutes(minute))
		l.sweepAt = l.start.Add(minutes(minute))
		if minute < 15 {
			for _, s := range sweepers {
				require.NoError(t, s.Sweep(t.Context()))
			}
		}
	}
	require.Zero(t, l.alertedMachines(thirty))
	var group sync.WaitGroup
	errs := make([]error, len(sweepers))
	for i, s := range sweepers {
		group.Go(func() { errs[i] = s.Sweep(t.Context()) })
	}
	group.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, "riêng 0; đợt [30]", l.grouped(thirty))

	// Ca 41 và 19: 21 Máy tắt hai phút rồi cả phòng mất điện, không Máy nào của tổ chức báo về tới hết phút 35: vòng quét bị
	// giữ thêm 5 phút kể từ lượt không nghe thấy gì sau cùng, rồi một cảnh báo chung đủ 21 Máy ở phút 40.
	room := l.many(21)
	base := hours(3)
	events = nil
	for i := 0; i <= 2; i++ {
		for _, m := range room {
			events = append(events, protectionEvent{base + minutes(i), m, protectionOff()})
		}
	}
	l.inOrder(events)
	l.restartSweeper()
	for i := 3; i <= 35; i++ {
		l.sweep(base + minutes(i))
	}
	for i := 36; i < 40; i++ {
		l.tick(base + minutes(i))
	}
	require.Zero(t, l.alertedMachines(room))
	l.tick(base + minutes(40))
	require.Equal(t, "riêng 0; đợt [21]", l.grouped(room))

	// Ca 41, phần hai: 20 Máy tắt nguồn bình thường mà Agent có gửi một tin tắt, một Máy bị tắt thật: một cảnh báo riêng.
	normal, off := l.many(20), l.many(1)
	base = hours(6)
	events = nil
	for _, m := range normal {
		events = append(events, protectionEvent{base, m, protectionOn()}, protectionEvent{base + 55*time.Second, m, protectionOff()})
	}
	for i := 0; i <= 2; i++ {
		events = append(events, protectionEvent{base + minutes(i), off[0], protectionOff()})
	}
	l.inOrder(events)
	l.restartSweeper()
	for i := 3; i <= 20; i++ {
		l.tick(base + minutes(i))
	}
	require.Equal(t, "riêng 1; đợt []", l.grouped(off))
	require.Zero(t, l.alertedMachines(normal))
}

// sweepClock là đồng hồ tiêm vào vòng quét: giờ do bài đặt.
func (l *protectionAlertLab) sweepClock(context.Context) (time.Time, error) { return l.sweepAt, nil }

// backdate cho các dòng còn đợi 90 giây thành đã đủ tuổi.
func (l *protectionAlertLab) backdate() {
	l.t.Helper()
	l.exec(`UPDATE agent_protection_alert SET created_at = created_at - interval '2 minutes' WHERE batch_id IS NULL`)
}

// unsentRows đếm dòng chưa được gửi.
func (l *protectionAlertLab) unsentRows() int {
	l.t.Helper()
	return l.count(`SELECT count(*) FROM agent_protection_alert WHERE published_at IS NULL`)
}

// Ca 33 (phần chung) và 41 tới 46 của LLD 9.4 ở mức bản tin: Máy có cảnh báo riêng từ trước được chép vào đợt, bản tin mang
// đủ Máy và đếm theo trạng thái và lý do.
func TestProtectionBurstMessage(t *testing.T) {
	l := startProtectionAlertLab(t)
	burst := l.many(21)
	events := spread(burst[:19], 0, 0)
	// Hai Máy cuối tắt muộn hơn 12 phút, nên lúc 19 Máy kia đủ giờ chúng chưa được đếm.
	for _, m := range burst[19:] {
		events = append(events, episode(m, minutes(12), protectionFailed())...)
	}
	l.inOrder(events)
	require.Equal(t, "riêng 19; đợt [21]", l.grouped(burst), "19 Máy trước chưa quá 20 nên có cảnh báo riêng, rồi được chép vào đợt")
	l.backdate()
	l.publishAlerts(l.broker, nil)
	var many []alertcontract.Message
	for _, m := range l.messages(20) { // 19 cảnh báo riêng và một cảnh báo chung.
		if m.EntityFields[0] == "edr.protection_burst" {
			many = append(many, m)
		}
	}
	require.Len(t, many, 1)
	require.Len(t, many[0].Agents, 21)
	require.Equal(t, "Bản tin đầu có 21 Máy: 19 bị tắt trong phần cài đặt, 2 lỗi vì driver không nạp được. "+
		"Nhiều Máy cùng lúc thường là do một bản cập nhật hoặc một thiết đặt chung. Xem lý do ở vài Máy trong danh sách.",
		many[0].Description)
	require.Equal(t, alertcontract.SeverityHigh, many[0].Severity)
	require.Equal(t, 70, many[0].RiskScore)
	require.Equal(t, l.groupID, many[0].Agents[0].GroupID.String())
}

// Ca 28 của LLD 9.4: mọi Máy của một sự cố cùng lúc nằm trong bản tin đầu; 2.500 Máy là ba bản tin vào cùng một cảnh báo;
// nhiều tiến trình cùng gom thì không Máy nào vào hai lô. Dòng chờ gửi được ghi thẳng, vì việc quyết định đã kiểm ở trên.
func TestProtectionBurstBatchesOfAThousand(t *testing.T) {
	l := startProtectionAlertLab(t)
	agents := l.machines(l.groupID, 2500, machineIn{opened: time.Hour})
	seed := func(n int) (burstID string) {
		t.Helper()
		burstID = uuid.NewString()
		l.exec(`INSERT INTO agent_protection_burst (burst_id, started_at) VALUES ($1, $2)`, burstID, l.start)
		l.exec(`INSERT INTO agent_protection_alert (agent_id, machine_id, group_id, hostname, state, reason, bad_ms, burst_id, occurred_at, created_at)
			SELECT agent_id, machine_id, group_id, hostname, 'error', 'driver', 900000, $1, $2, clock_timestamp() - interval '2 minutes'
			FROM agent WHERE agent_id = ANY($3::uuid[])`, burstID, l.start, agents[:n])
		return burstID
	}
	published := 0 // Số bản tin đã đọc được của các đợt trước.
	// batches đợi gửi hết, đọc các bản tin của đợt, và kiểm: ít nhất n bản tin, mỗi bản tin là một lần, không bản cài nào ở
	// hai bản tin.
	batches := func(burstID string, n int) []alertcontract.Message {
		t.Helper()
		var out []alertcontract.Message
		require.Eventually(t, func() bool {
			return l.count(`SELECT count(*) FROM agent_protection_alert WHERE burst_id = $1 AND published_at IS NULL`, burstID) == 0
		}, 30*time.Second, 50*time.Millisecond)
		total := l.count(`SELECT count(DISTINCT batch_id) FROM agent_protection_alert WHERE burst_id = $1`, burstID)
		require.GreaterOrEqual(t, total, n)
		for _, m := range l.messages(published + total) {
			if m.EntityValue == burstID {
				out = append(out, m)
			}
		}
		published += total
		require.Len(t, out, total)
		seen := map[uuid.UUID]bool{}
		for _, m := range out {
			require.Equal(t, int64(1), m.Count)
			require.Equal(t, out[0].AlertID, m.AlertID)
			require.LessOrEqual(t, len(m.Agents), alertcontract.MaxAgents)
			for _, a := range m.Agents {
				require.False(t, seen[a.ID], "một bản cài ở hai lô")
				seen[a.ID] = true
			}
		}
		return out
	}

	two := seed(200)
	stop := l.publishAlerts(l.broker, nil)
	first := batches(two, 1)
	require.Len(t, first, 1)
	require.Len(t, first[0].Agents, 200)
	require.Equal(t, "Bản tin đầu có 200 Máy: 200 lỗi vì driver không nạp được. "+
		"Nhiều Máy cùng lúc thường là do một bản cập nhật hoặc một thiết đặt chung. Xem lý do ở vài Máy trong danh sách.",
		first[0].Description)
	require.Equal(t, "Nhiều Máy cùng mất lớp bảo vệ", first[0].Title)
	require.Equal(t, []string{"edr.protection_burst"}, first[0].EntityFields)
	stop()

	l.exec(`DELETE FROM agent_protection_alert`)
	big := seed(2500)
	stops := []func(){}
	for range 4 { // Bốn tiến trình cùng gom và gửi.
		stops = append(stops, l.publishAlerts(l.broker, nil))
	}
	sizes := 0
	for _, m := range batches(big, 3) {
		sizes += len(m.Agents)
	}
	require.Equal(t, 2500, sizes)
	for _, stop := range stops {
		stop()
	}
}

// Ca 9, 12, 40 và 46 của LLD 9.4: cảnh báo riêng không đợi đợt chung đang gom; gửi lại một lô giữ đúng mã và đúng các Máy
// đó, kể cả khi đợt đã có thêm Máy; bản tin sau của đợt vào cùng một cảnh báo, kể cả sang ngày gộp khác.
func TestProtectionBurstResendKeepsTheBatch(t *testing.T) {
	l := startProtectionAlertLab(t)
	burst := l.many(21)
	l.inOrder(spread(burst, 0, 0))
	alone := l.many(1) // Ba giờ sau: không đông, nên có cảnh báo riêng, ghi sau đợt chung.
	l.inOrder(spread(alone, hours(3), 0))
	require.Equal(t, "riêng 0; đợt [21]", l.grouped(burst))
	require.Equal(t, "riêng 1; đợt []", l.grouped(alone))

	// Ca 40: đợt chung còn đợi 90 giây; cảnh báo riêng đứng sau được gửi ngay.
	l.publishAlerts(l.broker, nil)
	only := l.messages(1)
	require.Len(t, only, 1)
	require.Equal(t, alone[0].machineID, only[0].EntityValue)
	require.Equal(t, 21, l.unsentRows())

	l.backdate()
	require.Eventually(t, func() bool { return l.unsentRows() == 0 }, 15*time.Second, 50*time.Millisecond)
	var first alertcontract.Message
	for _, m := range l.messages(2) {
		if m.EntityValue != alone[0].machineID {
			first = m
		}
	}
	require.Len(t, first.Agents, 21)

	// Đợt nhận thêm một Máy, mang giờ của một ngày sau; và tiến trình bị giết sau khi broker nhận lô đầu, trước khi ghi mốc.
	more := l.many(1)
	l.exec(`INSERT INTO agent_protection_alert (agent_id, machine_id, group_id, hostname, state, reason, bad_ms, burst_id, occurred_at, created_at)
		SELECT agent_id, machine_id, group_id, hostname, 'off', 'turned_off', 900000, $2::uuid, $3::timestamptz, clock_timestamp() - interval '2 minutes'
		FROM agent WHERE agent_id = $1`, more[0].id, first.EntityValue, l.start.Add(24*time.Hour))
	l.exec(`UPDATE agent_protection_alert SET published_at = NULL WHERE batch_id = $1`, first.OccurrenceID)
	require.Eventually(t, func() bool { return l.unsentRows() == 0 }, 15*time.Second, 50*time.Millisecond)

	byOccurrence := map[uuid.UUID][]alertcontract.Message{}
	for _, m := range l.messages(4) {
		if m.EntityValue == first.EntityValue {
			byOccurrence[m.OccurrenceID] = append(byOccurrence[m.OccurrenceID], m)
		}
	}
	require.Len(t, byOccurrence, 2, "lô đầu gửi lại đúng mã cũ, cộng một lô mới")
	for id, copies := range byOccurrence {
		if id == first.OccurrenceID {
			require.Len(t, copies, 2)
			require.Len(t, copies[1].Agents, 21, "đúng các Máy đó, không thêm Máy mới")
			continue
		}
		require.Len(t, copies, 1)
		require.Len(t, copies[0].Agents, 1)
		require.Equal(t, first.AlertID, copies[0].AlertID, "cửa sổ gộp theo giờ mở đợt, kể cả sang ngày khác")
	}
	require.Eventually(t, func() bool { return l.alertsSent("one") == 1 && l.alertsSent("many") == 3 },
		5*time.Second, 50*time.Millisecond)
}

// alertsSent đọc bộ đếm bản tin cảnh báo lớp bảo vệ đã gửi theo kind.
func (l *protectionAlertLab) alertsSent(kind string) float64 {
	l.t.Helper()
	families, err := l.registry.Gather()
	require.NoError(l.t, err)
	for _, family := range families {
		if family.GetName() != "edr_agent_management_protection_alerts_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			if metric.GetLabel()[0].GetValue() == kind {
				return metric.GetCounter().GetValue()
			}
		}
	}
	l.t.Fatalf("không có số đo cảnh báo %s", kind)
	return 0
}

// Phần cảnh báo chung của ca 11 trong LLD 9.4: khôi phục database về trước lúc cảnh báo, 21 Máy vẫn tắt: nối lại rồi đủ 15
// phút thì đúng một cảnh báo chung. Không song song vì đặt biến môi trường của tiến trình test.
func TestProtectionBurstAfterRestore(t *testing.T) {
	l := startProtectionAlertLab(t)
	room := l.many(21)
	events := []protectionEvent{} // Bản sao chụp lúc các Máy mới tắt được 9 phút.
	for _, at := range []time.Duration{0, minutes(3), minutes(6), minutes(9)} {
		for _, m := range room {
			events = append(events, protectionEvent{at, m, protectionOff()})
		}
	}
	l.inOrder(events)
	require.Zero(t, l.alertedMachines(room))
	t.Setenv("EDR_AGENT_MANAGEMENT_DATABASE_URL", engineDSN(t, l.name, "agent_management_runtime"))
	l.runtime.SetMaxIdleConns(0) // Lệnh đòi không còn kết nối nào của dịch vụ.
	var out strings.Builder
	require.Eventually(t, func() bool {
		return agentmanagement.Command(t.Context(), []string{"command", "restored", "keep"}, &out) == nil
	}, 10*time.Second, 50*time.Millisecond)

	events = nil
	for _, m := range room {
		m.reconnect()
		events = append(events, episode(m, minutes(40), protectionOff())...)
	}
	l.inOrder(events)
	require.Equal(t, "riêng 0; đợt [21]", l.grouped(room))
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_protection_burst`))
}

// Ca 17 của LLD 9.4: 10.000 Máy trên một kết nối (agent.status có một partition). Ngày thường phải áp kịp 167 Status mỗi
// giây; phút tệ nhất, cả 10.000 Máy cùng đủ 15 phút, phải đọc xong trong 2 phút và ra đúng một cảnh báo chung. Bài nặng và
// phụ thuộc máy chạy, nên chỉ chạy khi gọi tên: EDR_LOAD_TESTS=protection.
func TestProtectionBurstLoad(t *testing.T) {
	if os.Getenv("EDR_LOAD_TESTS") != "protection" {
		t.Skip("bài tải: đặt EDR_LOAD_TESTS=protection để chạy")
	}
	const n = 10_000
	l := startProtectionAlertLab(t)
	machines := l.machines(l.groupID, n, machineIn{opened: time.Hour})
	l.exec(`INSERT INTO agent_queue_epoch (agent_id, queue_epoch, state, first_seen_at)
		SELECT agent_id, decode(replace(gen_random_uuid()::text, '-', ''), 'hex'), 1, now() FROM agent WHERE agent_id = ANY($1::uuid[])`, machines)
	rows, err := l.super.QueryContext(t.Context(), `
		SELECT a.agent_id, a.install_id, s.session_id, q.queue_epoch
		FROM agent a JOIN agent_session s USING (agent_id) JOIN agent_queue_epoch q USING (agent_id)
		WHERE a.agent_id = ANY($1::uuid[])`, machines)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var statuses []*am.AgentStatus // Mỗi Máy một khuôn; giờ, số và trạng thái điền lúc gửi.
	for rows.Next() {
		var agent, install, session string
		var epoch []byte
		require.NoError(t, rows.Scan(&agent, &install, &session, &epoch))
		statuses = append(statuses, &am.AgentStatus{GatewayInstanceId: "g", InstallId: install, QueueEpoch: epoch,
			Session: &am.SessionRef{AgentId: agent, SessionId: session}})
	}
	require.NoError(t, rows.Err())
	require.Len(t, statuses, n)
	l.exec(`ANALYZE`)

	// minute gửi một Status mỗi Máy với giờ nhận at, rồi trả thời gian tới khi consumer áp xong cả n.
	seq := int64(0)
	minute := func(at time.Duration, protection *uplink.ProtectionStatus) time.Duration {
		t.Helper()
		seq++
		records := make([]*kgo.Record, len(statuses))
		for i, status := range statuses {
			status.RecordSeq, status.ReceivedAtUnixMs = seq, l.start.Add(at).UnixMilli()
			status.Status = &uplink.StatusV1{Protection: protection}
			value, err := proto.Marshal(status)
			require.NoError(t, err)
			records[i] = &kgo.Record{Topic: agentpresencecontract.Topic, Key: []byte(status.Session.AgentId), Value: value,
				Headers: agentpresencecontract.StatusHeaders()}
		}
		began := time.Now()
		require.NoError(t, l.kafka.ProduceSync(t.Context(), records...).FirstErr())
		last := statuses[len(statuses)-1].Session.AgentId
		require.Eventually(t, func() bool {
			return l.count(`SELECT count(*) FROM agent_status_report WHERE agent_id = $1 AND record_seq = $2`, last, seq) == 1
		}, 10*time.Minute, 100*time.Millisecond)
		return time.Since(began)
	}

	first := minute(0, protectionOn()) // Tạo dòng.
	ordinary := minute(minutes(1), protectionOn())
	t.Logf("tạo dòng: %d Status trong %s (%.0f mỗi giây)", n, first, n/first.Seconds())
	t.Logf("ngày thường: %d Status trong %s (%.0f mỗi giây)", n, ordinary, n/ordinary.Seconds())
	require.Less(t, ordinary, time.Duration(n)*time.Second/167, "phải áp kịp 167 Status mỗi giây")

	// Cả n Máy đang tắt được 14 phút: Status kế tiếp của mỗi Máy là Status làm đủ 15 phút.
	l.exec(`UPDATE agent_protection SET state = 'off', reason = 'turned_off', bad_ms = 840000, good_ms = 0, sure = true,
		bad_from = reported_at - interval '14 minutes' WHERE agent_id = ANY($1::uuid[])`, machines)
	l.exec(`ANALYZE agent_protection`)
	worst := minute(minutes(2), protectionOff())
	t.Logf("phút tệ nhất: %d Máy cùng đủ 15 phút, áp xong trong %s (%.0f mỗi giây)", n, worst, n/worst.Seconds())
	require.Less(t, worst, 2*time.Minute)
	require.Equal(t, n, l.count(`SELECT count(*) FROM agent_protection_alert WHERE burst_id IS NOT NULL`))
	require.Zero(t, l.count(`SELECT count(*) FROM agent_protection_alert WHERE burst_id IS NULL`))
	require.Equal(t, 1, l.count(`SELECT count(*) FROM agent_protection_burst`))

	l.backdate()
	began := time.Now()
	l.publishAlerts(l.broker, nil)
	require.Eventually(t, func() bool { return l.unsentRows() == 0 }, 5*time.Minute, 200*time.Millisecond)
	t.Logf("gửi %d Máy trong %s", n, time.Since(began))
	require.Equal(t, 10, l.count(`SELECT count(DISTINCT batch_id) FROM agent_protection_alert`), "mỗi lô nhiều nhất 1.000 Máy")
}
