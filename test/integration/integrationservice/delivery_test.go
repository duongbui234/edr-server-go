package integrationservice_test

// Kiểm lời hứa "SIEM hỏng rồi chạy lại thì không sót" (LLD 06.22 mục 6.2 và 6.3): tập ID
// bản tin bộ nhận có phải bằng tập ID đã lên topic. Trùng thì được, miễn mang đúng ID cũ.

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
)

// publishFindings ghi count cảnh báo mới lên topic và trả ID bản tin của từng cái.
func (s *sendLab) publishFindings(t *testing.T, count int) []uuid.UUID {
	t.Helper()
	ids := make([]uuid.UUID, 0, count)
	records := make([]*kgo.Record, 0, count)
	for range count {
		m := finding(t, nil)
		ids = append(ids, m.OccurrenceID)
		records = append(records, record(t, m))
	}
	s.publish(t, records...)
	return ids
}

// externalIDs đọc externalId của từng dòng đã nhận. Một ID nhận hai lần thì hai dòng phải
// giống hệt nhau: bản gửi lại không được khác bản đầu. Dòng của hai cảnh báo về chính kết nối
// SIEM được bỏ qua: Integration Service tự sinh chúng trong lúc test chạy, nên chúng không
// thuộc tập bản tin test đưa lên (alert_test.go kiểm chúng trên topic).
func externalIDs(t *testing.T, lines []string) map[uuid.UUID]string {
	t.Helper()
	got := map[uuid.UUID]string{}
	for _, line := range lines {
		// ID luật đứng giữa hai dấu "|" trong phần đầu CEF.
		if strings.Contains(line, "|"+unreachableRule+"|") || strings.Contains(line, "|"+backlogRule+"|") {
			continue
		}
		_, after, found := strings.Cut(line, " externalId=")
		require.True(t, found, "dòng không có externalId: %s", line)
		value, _, _ := strings.Cut(after, " ")
		id, err := uuid.Parse(value)
		require.NoError(t, err, "externalId hỏng: %s", line)
		if first, seen := got[id]; seen {
			require.Equal(t, first, line, "bản gửi lại khác bản đầu")
		}
		got[id] = line
	}
	return got
}

// delivered chờ tới khi các bộ nhận, gộp lại, có đúng tập ID sent.
func delivered(t *testing.T, sent []uuid.UUID, receivers ...*tlstest.Receiver) {
	t.Helper()
	deliveredWithin(t, waitLimit, sent, receivers...)
}

// deliveredWithin như delivered nhưng chờ tối đa limit.
func deliveredWithin(t *testing.T, limit time.Duration, sent []uuid.UUID, receivers ...*tlstest.Receiver) {
	t.Helper()
	collect := func() []string {
		var lines []string
		for _, r := range receivers {
			lines = append(lines, r.Frames()...)
		}
		return lines
	}
	for deadline := time.Now().Add(limit); ; time.Sleep(pollEvery) {
		got := externalIDs(t, collect())
		missing := 0
		for _, id := range sent {
			if _, ok := got[id]; !ok {
				missing++
			}
		}
		if missing == 0 {
			require.Len(t, got, len(sent), "bộ nhận không được có ID lạ")
			return
		}
		if time.Now().After(deadline) {
			require.FailNowf(t, "bộ nhận thiếu bản tin", "còn thiếu %d/%d sau %s", missing, len(sent), limit)
		}
	}
}

// startSender chạy luồng gửi ở một tiến trình riêng (chính tệp test này), để test giết nó
// như `kill -9` giết Integration Service: không defer nào chạy, không đóng sạch.
func (s *sendLab) startSender(t *testing.T) (kill func()) {
	t.Helper()
	return s.startSenderAhead(t, 0)
}

// startSenderAhead như startSender, với đồng hồ của tiến trình đi trước giờ thật ahead.
func (s *sendLab) startSenderAhead(t *testing.T, ahead time.Duration) (kill func()) {
	t.Helper()
	config, err := json.Marshal(senderProcess{
		DSN: dsnFor(s.database, "integration_service_runtime"), KeyDir: s.keyDir,
		Broker: brokers[0], Topic: s.topic, Group: s.group, ClockOffset: ahead,
	})
	require.NoError(t, err)
	command := exec.Command(os.Args[0])                              // #nosec G204 -- chính tệp test đang chạy.
	command.Env = append(os.Environ(), senderEnv+"="+string(config)) // Biến này làm TestMain chạy luồng gửi.
	command.Stdout, command.Stderr = t.Output(), t.Output()          // Chỉ in khi test hỏng.
	require.NoError(t, command.Start())
	kill = sync.OnceFunc(func() {
		_ = command.Process.Kill() // SIGKILL.
		_ = command.Wait()
	})
	t.Cleanup(kill)
	return kill
}

// TestNothingIsLostWhenTheReceiverAndThenTheServiceAreKilled: giữa 10.000 bản tin, giết bộ
// nhận lúc nó còn dữ liệu chưa đọc rồi giết luôn Integration Service (ca bắt buộc của spec).
// Tập ID bộ nhận có phải bằng tập ID trên topic.
func TestNothingIsLostWhenTheReceiverAndThenTheServiceAreKilled(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	s.stop() // Luồng trong tiến trình test nhường khoá gửi cho tiến trình con.
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	s.enable(0, siemNetwork.Port, 2)
	killService := s.startSender(t)

	sent := s.publishFindings(t, 3000)
	eventually(t, func() bool { return len(receiver.Frames()) >= 1000 }, "đang gửi dở")
	siemNetwork.stall()
	sent = append(sent, s.publishFindings(t, 4000)...)
	eventually(t, func() bool { return s.position(t) >= 4000 }, "đã ghi quá chỗ bộ nhận đọc tới")
	siemNetwork.cut() // Giết bộ nhận: dữ liệu trong bộ đệm mất.
	killService()     // Rồi giết Integration Service.
	position, received := s.position(t), len(externalIDs(t, receiver.Frames()))
	require.Greater(t, position, int64(received), "ca này phải có dòng đã commit mà chưa tới nơi")

	sent = append(sent, s.publishFindings(t, 3000)...)
	siemNetwork.setDown(false)
	s.startSender(t)
	started := time.Now()
	deliveredWithin(t, 2*time.Minute, sent, receiver)
	t.Logf("lúc giết: vị trí đã lưu %d, bộ nhận mới có %d ID; đủ 10000 ID sau %s, nhận %d dòng",
		position, received, time.Since(started).Round(time.Millisecond), len(receiver.Frames()))
}

// TestABacklogOfTenThousandClearsWithinFiveMinutes: SIEM ngừng tới khi tồn 10.000 bản tin
// rồi chạy lại: hết tồn trong 5 phút (Q40).
func TestABacklogOfTenThousandClearsWithinFiveMinutes(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, func(o *siem.LoopOptions) { o.RetryMax = 30 * time.Second }) // Giãn nối lại như chạy thật.
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	siemNetwork.setDown(true)
	s.enable(0, siemNetwork.Port, 2)
	eventually(t, func() bool { return s.position(t) == 0 }, "lần bật đã áp")
	sent := s.publishFindings(t, 10_000)
	require.Empty(t, receiver.Frames())

	siemNetwork.setDown(false)
	started := time.Now()
	deliveredWithin(t, 5*time.Minute, sent, receiver)
	t.Logf("10000 bản tin tồn hết sau %s kể từ lúc SIEM chạy lại", time.Since(started).Round(time.Millisecond))
}

// TestLinesBufferedForASIEMThatStoppedReadingAreSentAgain: SIEM giữ kết nối mà ngừng đọc rồi
// đứt. Dòng đã ghi vào bộ đệm, đã commit, nhưng chưa tới nơi phải được gửi lại.
func TestLinesBufferedForASIEMThatStoppedReadingAreSentAgain(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	s.enable(0, siemNetwork.Port, 2)
	sent := s.publishFindings(t, 1)
	delivered(t, sent, receiver)

	siemNetwork.stall()
	sent = append(sent, s.publishFindings(t, 200)...)
	eventually(t, func() bool { return s.position(t) == 201 }, "mọi dòng đã ghi lên kết nối và đã commit")
	require.Less(t, len(externalIDs(t, receiver.Frames())), 201, "SIEM treo thì phải còn dòng chưa tới")
	siemNetwork.cut()
	siemNetwork.setDown(false)

	delivered(t, sent, receiver)
}

// TestAHungSIEMWithFewAlertsIsNoticedAtTheNextCloseAndNothingIsLost: SIEM treo lúc ít cảnh
// báo vẫn ACK và đệm được cả phần đó, nên không lần ghi nào hỏng. Nhịp đóng sạch phải thấy
// nó, và phần đã ghi được gửi lại.
func TestAHungSIEMWithFewAlertsIsNoticedAtTheNextCloseAndNothingIsLost(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, func(o *siem.LoopOptions) { clock.use(o); o.CloseTimeout = 500 * time.Millisecond })
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	s.enable(0, siemNetwork.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)

	siemNetwork.stall()
	sent := s.publishFindings(t, 3)
	eventually(t, func() bool { return s.position(t) == 3 }, "ba dòng đã ghi, không lỗi nào")
	require.Zero(t, count(t, s.metrics, "edr_integration_siem_connect_failures_total"))
	require.Empty(t, receiver.Frames())

	clock.advance(46 * time.Second)
	eventually(t, func() bool {
		return s.overview().GetState() == integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING &&
			s.overview().GetLastErrorCode() != ""
	}, "lần đóng theo nhịp thấy SIEM treo")
	siemNetwork.cut() // Người vận hành khởi động lại SIEM: phần nó đang đệm mất.
	siemNetwork.setDown(false)
	clock.advance(2 * time.Minute) // Qua mọi giãn cách nối lại.
	delivered(t, sent, receiver)
}

// TestASIEMThatNeverClosesLosesNothingAndKeepsReceivingNewAlerts: SIEM đọc hết nhưng không
// đóng theo FIN. Mỗi lần tới nhịp là một lần đứt PEER_NOT_CLOSING rồi gửi lại, nhịp thưa
// dần; không ID nào mất và bản mới vẫn tới.
func TestASIEMThatNeverClosesLosesNothingAndKeepsReceivingNewAlerts(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, func(o *siem.LoopOptions) { clock.use(o); o.CloseTimeout = 500 * time.Millisecond })
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.NeverClose)
	s.enable(0, receiver.Port, 2)
	sent := s.publishFindings(t, 3)
	delivered(t, sent, receiver)
	notClosing := func() int {
		return count(t, s.metrics, "edr_integration_siem_connect_failures_total", "code=PEER_NOT_CLOSING")
	}

	clock.advance(46 * time.Second) // Nhịp đầu: 45 giây.
	eventually(t, func() bool { return notClosing() == 1 }, "lần đóng đầu không được đáp")
	// Luồng gửi tăng số đo trước rồi mới ghi tình trạng vào database, nên phải chờ cả mã lỗi.
	eventually(t, func() bool { return s.overview().GetLastErrorCode() == "PEER_NOT_CLOSING" }, "tình trạng ghi PEER_NOT_CLOSING")
	eventually(t, func() bool { return len(receiver.Peers()) == 2 }, "nối lại")
	sent = append(sent, s.publishFindings(t, 2)...)
	delivered(t, sent, receiver)

	clock.advance(46 * time.Second) // Nhịp đã gấp đôi: chưa tới lượt đóng.
	sent = append(sent, s.publishFindings(t, 1)...)
	delivered(t, sent, receiver)
	require.Equal(t, 1, notClosing(), "sau PEER_NOT_CLOSING nhịp phải thưa đi")

	clock.advance(46 * time.Second) // Qua 90 giây.
	eventually(t, func() bool { return notClosing() == 2 }, "lần đóng thứ hai")
	sent = append(sent, s.publishFindings(t, 1)...)
	delivered(t, sent, receiver)
	require.Zero(t, s.cleanClose(t).Unix()-time.Time{}.Unix(), "chưa lần nào đóng sạch được")
}

// TestASIEMThatKeepsCuttingTheConnectionLosesNothing: SIEM hay bộ cân tải cắt kết nối giữa
// chừng, lặp đi lặp lại, trong lúc cảnh báo vẫn tới.
func TestASIEMThatKeepsCuttingTheConnectionLosesNothing(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	s.enable(0, siemNetwork.Port, 2)

	var sent []uuid.UUID
	for range 8 {
		sent = append(sent, s.publishFindings(t, 40)...)
		before := siemNetwork.count()
		eventually(t, func() bool { return siemNetwork.count() > before || siemNetwork.live() }, "có kết nối để cắt")
		siemNetwork.cut() // RST: dữ liệu đang trên đường mất.
		sent = append(sent, s.publishFindings(t, 10)...)
		siemNetwork.setDown(false)
	}
	delivered(t, sent, receiver)
}

// TestAfterABreakTheLastFiveMinutesAndEverythingSinceTheLastCleanCloseAreSentAgain: cửa sổ
// gửi lại của Q15. Dòng đã xác nhận và cũ hơn 5 phút không gửi lại; dòng đã xác nhận nhưng
// còn trong 5 phút, và mọi dòng chưa xác nhận, được gửi lại.
func TestAfterABreakTheLastFiveMinutesAndEverythingSinceTheLastCleanCloseAreSentAgain(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	s.enable(0, siemNetwork.Port, 2)

	old := s.publishFindings(t, 1)
	delivered(t, old, receiver)
	s.waitForPosition(t, 1)        // Giờ ghi của dòng này phải được lấy trước khi đẩy đồng hồ.
	clock.advance(6 * time.Minute) // Đóng theo nhịp: xác nhận và bỏ, vì ghi đã hơn 5 phút.
	closed := s.waitForCleanClose(t, time.Time{})
	recent := s.publishFindings(t, 1)
	delivered(t, append(old, recent...), receiver)
	clock.advance(46 * time.Second) // Xác nhận "recent"; còn trong 5 phút nên được giữ.
	s.waitForCleanClose(t, closed)
	eventually(t, func() bool { return len(receiver.Peers()) == 3 }, "nối lại sau lần đóng sạch")
	unconfirmed := s.publishFindings(t, 1)
	delivered(t, append(append(old, recent...), unconfirmed...), receiver)
	require.Len(t, receiver.Frames(), 3, "đóng sạch theo nhịp không gửi lại gì")

	siemNetwork.setDown(true) // Đứt.
	siemNetwork.setDown(false)
	got := externalIDs(t, frames(t, receiver, 5)[3:])
	require.Contains(t, got, recent[0], "dòng trong 5 phút trước lúc đứt")
	require.Contains(t, got, unconfirmed[0], "dòng từ lần đóng sạch gần nhất")
	require.NotContains(t, got, old[0])

	next := s.publishFindings(t, 1)
	delivered(t, append(append(append(old, recent...), unconfirmed...), next...), receiver)
	require.Len(t, receiver.Frames(), 6, "gửi lại đúng một lần rồi đi tiếp")
}

// TestRepeatedBreaksDoNotKeepResendingTheSameConfirmedLines: kết nối đứt dày hơn 5 phút một
// lần. Dòng SIEM đã xác nhận mà bị gửi lại không được bắt đầu lại cửa sổ 5 phút. Nếu bắt đầu
// lại thì điểm gửi lại đứng yên, đoạn gửi lại dài dần tới khi cảnh báo mới không còn tới.
func TestRepeatedBreaksDoNotKeepResendingTheSameConfirmedLines(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	s.enable(0, siemNetwork.Port, 2)
	sent := s.publishFindings(t, 5)
	delivered(t, sent, receiver)
	s.waitForPosition(t, 5) // Cửa sổ 5 phút bên dưới tính từ giờ ghi này, nên chờ nó được lấy trước khi đẩy đồng hồ.

	var closed time.Time // Giờ của lần đóng sạch gần nhất đã thấy.
	// closeCleanly đẩy đồng hồ qua nhịp đóng rồi chờ đóng sạch và nối lại.
	closeCleanly := func(after time.Duration) {
		peers := len(receiver.Peers())
		clock.advance(after)
		closed = s.waitForCleanClose(t, closed)
		eventually(t, func() bool { return len(receiver.Peers()) > peers }, "nối lại sau lần đóng sạch")
	}
	// breakLink làm đứt kết nối rồi cho nối lại ngay.
	breakLink := func() {
		siemNetwork.setDown(true)
		siemNetwork.setDown(false)
	}

	closeCleanly(46 * time.Second) // 5 dòng được xác nhận, còn trong cửa sổ.
	breakLink()
	frames(t, receiver, 10) // Gửi lại lần một (Q15).
	closeCleanly(4 * time.Minute)
	breakLink()
	frames(t, receiver, 15)        // Phút 4:46: vẫn trong cửa sổ.
	closeCleanly(46 * time.Second) // Đã quá 5 phút từ lần ghi được xác nhận đầu tiên.
	breakLink()

	sent = append(sent, s.publishFindings(t, 1)...)
	delivered(t, sent, receiver)
	require.Len(t, receiver.Frames(), 16, "dòng đã hết cửa sổ không được gửi lại nữa")
}

// TestLinesNeverConfirmedGetAFullWindowWhenSentAgain: SIEM chết lâu hơn 5 phút khi còn dòng
// chưa xác nhận. Lúc gửi lại, cửa sổ 5 phút tính từ lần gửi này: SIEM vừa chạy lại đọc vào bộ
// nhớ, đóng sạch rồi đứt thì vẫn phải nhận lại.
func TestLinesNeverConfirmedGetAFullWindowWhenSentAgain(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	s.enable(0, siemNetwork.Port, 2)
	sent := s.publishFindings(t, 1)
	delivered(t, sent, receiver)

	siemNetwork.stall()
	sent = append(sent, s.publishFindings(t, 3)...)
	eventually(t, func() bool { return s.position(t) == 4 }, "ba dòng đã ghi mà chưa tới nơi")
	siemNetwork.cut()
	clock.advance(10 * time.Minute)
	siemNetwork.setDown(false)
	delivered(t, sent, receiver)

	peers := len(receiver.Peers())
	clock.advance(46 * time.Second)
	s.waitForCleanClose(t, time.Time{})
	// Chờ nối lại xong mới làm đứt: đứt lúc chưa có kết nối thì luồng gửi không gửi lại gì.
	eventually(t, func() bool { return len(receiver.Peers()) > peers }, "nối lại sau lần đóng sạch")
	before := len(receiver.Frames())
	siemNetwork.setDown(true)
	siemNetwork.setDown(false)
	got := externalIDs(t, frames(t, receiver, before+4)[before:])
	for _, id := range sent {
		require.Contains(t, got, id)
	}
}

// TestCleanClosesOnScheduleKeepTheConnectionHealthyAndResendNothing: đóng sạch theo nhịp
// rồi nối lại ngay, không tính là đứt: up_since giữ nguyên, không dòng nào gửi hai lần.
func TestCleanClosesOnScheduleKeepTheConnectionHealthyAndResendNothing(t *testing.T) {
	t.Parallel()
	clock := newTestClock()
	s := newSendLab(t, clock.use)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
	upSince := func() time.Time {
		var at time.Time
		require.NoError(t, s.admin.QueryRowContext(t.Context(), "SELECT up_since FROM siem_status WHERE up_since IS NOT NULL").Scan(&at))
		return at
	}
	first := upSince()

	var sent []uuid.UUID
	var closed time.Time
	for round := range 3 {
		sent = append(sent, s.publishFindings(t, 2)...)
		delivered(t, sent, receiver)
		clock.advance(46 * time.Second) // Cả lúc không có gì để gửi.
		closed = s.waitForCleanClose(t, closed)
		eventually(t, func() bool { return len(receiver.Peers()) == round+2 }, "nối lại ngay")
	}
	require.Len(t, receiver.Frames(), 6)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
	require.Equal(t, first, upSince())
	require.Zero(t, count(t, s.metrics, "edr_integration_siem_connect_failures_total"))
}

// TestReconnectsSlowDownInsteadOfHammeringTheSIEM: SIEM vừa khởi động hay đang hỏng không
// bị nối dồn dập.
func TestReconnectsSlowDownInsteadOfHammeringTheSIEM(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, func(o *siem.LoopOptions) { o.RetryMin, o.RetryMax = 100*time.Millisecond, time.Second })
	var listen net.ListenConfig
	listener, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	var attempts atomic.Int32
	go func() { // Nhận rồi đóng ngay; thoát khi listener đóng.
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			attempts.Add(1)
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() { _ = listener.Close() })
	s.enable(0, uint16(listener.Addr().(*net.TCPAddr).Port), 2) // #nosec G115 -- cổng TCP.

	eventually(t, func() bool { return attempts.Load() >= 1 }, "lần nối đầu")
	time.Sleep(3 * time.Second) // Đếm số lần nối trong một khoảng thật: đây là điều cần đo.
	// Giãn 0,1 · 0,2 · 0,4 · 0,8 · 1 giây, mỗi lần ít nhất một nửa: nhiều nhất cỡ 9 lần.
	got := attempts.Load()
	require.GreaterOrEqual(t, got, int32(3), "vẫn phải thử lại")
	require.LessOrEqual(t, got, int32(10), "không được nối dồn dập")
}

// TestStoppingIsBoundedWhileSIEMStopsReading: dịch vụ dừng lúc đang kẹt ghi vào một SIEM
// ngừng đọc thì vẫn thoát trong ngân sách, và lần chạy sau gửi lại đủ.
func TestStoppingIsBoundedWhileSIEMStopsReading(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, func(o *siem.LoopOptions) {
		o.WriteTimeout, o.CloseTimeout, o.StopTimeout = time.Minute, time.Minute, 2*time.Second
	})
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	s.enable(0, siemNetwork.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
	siemNetwork.stall()
	sent := s.publishFindings(t, 12_000) // Nhiều hơn mọi bộ đệm: lệnh ghi phải kẹt.
	var last int64
	eventually(t, func() bool { // Vị trí đứng yên: luồng đang kẹt ở lệnh ghi.
		time.Sleep(200 * time.Millisecond)
		now := s.position(t)
		stuck := now == last && now > 0 && now < 12_000
		last = now
		return stuck
	}, "kẹt ghi")

	started := time.Now()
	s.stop()
	took := time.Since(started)
	t.Logf("dừng trong %s khi đang kẹt ở offset %d", took, last)
	require.Less(t, took, 4*time.Second)

	siemNetwork.cut()
	siemNetwork.setDown(false)
	s.startLoop(t, prometheus.NewRegistry(), nil)
	delivered(t, sent, receiver)
}
