package integrationservice_test

// Kiểm luồng gửi SIEM (LLD 06.22 mục 6.2) ở biên của dịch vụ: một đầu là bản tin trên
// topic alert và lời gọi gRPC, đầu kia là bộ nhận syslog TLS do test điều khiển.

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// sendLab là một Integration Service đủ phần: cổng gRPC và luồng gửi, trên database và
// topic riêng.
type sendLab struct {
	*siemLab
	topic   string               // Topic alert riêng của test.
	group   string               // Group riêng, chỉ dùng để xem độ trễ.
	metrics *prometheus.Registry // Số đo của luồng gửi đầu tiên.
	stop    func()               // Dừng luồng gửi đầu tiên như lúc dịch vụ tắt, và chờ dừng xong.
	quiet   atomic.Bool          // true: API lưu xong không báo luồng gửi nữa.
}

// newSendLab dựng topic, chạy một luồng gửi và mở cổng gRPC nối với nó. edit sửa tuỳ
// chọn của luồng gửi trước khi chạy; nil là giữ mặc định của test.
func newSendLab(t *testing.T, edit func(*siem.LoopOptions)) *sendLab {
	t.Helper()
	l := newLab(t)
	ca := tlstest.NewCA(t, "Lab Org CA")
	id := strings.ReplaceAll(uuid.NewString(), "-", "")
	s := &sendLab{
		siemLab: &siemLab{lab: l, t: t, ca: ca, server: ca.Issue(t, "siem", []string{"localhost"}), edr: ca.Issue(t, "edr-client", nil)},
		topic:   "alert-" + id, group: "siem-" + id, metrics: prometheus.NewRegistry(),
	}
	s.createTopic(t)
	loop, stop := s.startLoop(t, s.metrics, edit)
	s.stop = stop
	s.client = l.client(t, mtls.APIGateway, func(o *integrationservice.ServerOptions) {
		// Lúc bật, API hỏi vị trí cuối topic, như Run nối bằng client bus của dịch vụ.
		o.TopicHead = func(ctx context.Context) (siem.Head, error) { return siem.ReadHead(ctx, kafka, s.topic) }
		o.TopicRange = func(ctx context.Context, from time.Time) (siem.Range, error) { // Gửi lại theo giờ.
			return siem.ReadRange(ctx, kafka, s.topic, from)
		}
		o.SiemChanged = func() { // Lưu xong thì báo luồng ngay, không đợi lần đọc lại định kỳ.
			if !s.quiet.Load() {
				loop.Notify()
			}
		}
	})
	return s
}

// startLoop chạy một luồng gửi trên kho và topic của test. Trả hàm dừng; test xong thì
// luồng cũng tự dừng.
func (s *sendLab) startLoop(t *testing.T, metrics *prometheus.Registry, edit func(*siem.LoopOptions)) (*siem.Loop, func()) {
	t.Helper()
	options := siem.LoopOptions{
		Brokers:      []kgo.Opt{kgo.SeedBrokers(brokers...)}, // Redpanda của test, không TLS.
		Topic:        s.topic,
		Group:        s.group,
		Hostname:     "edr-server",                        // Giá trị mặc định khi chạy thật.
		Dialer:       outbound.NewDialer(allowLoopback{}), // Cho nối tới bộ nhận trên loopback.
		Now:          time.Now,                            // Đồng hồ thật.
		Log:          logger(t),                           // Chỉ in khi test hỏng.
		Metrics:      metrics,                             // Registry riêng của luồng này.
		Reload:       100 * time.Millisecond,              // Ngắn để test không chờ lâu.
		RetryMin:     20 * time.Millisecond,               // Giãn nối lại ngắn nhất.
		RetryMax:     100 * time.Millisecond,              // Giãn nối lại dài nhất.
		WriteTimeout: 5 * time.Second,                     // Đủ rộng cho máy CI chậm.
		CloseTimeout: 2 * time.Second,                     // Ca "SIEM không đóng" chạy nhanh.
		StopTimeout:  3 * time.Second,                     // Ngân sách dừng.
		MonitorEvery: 50 * time.Millisecond,               // Vòng theo dõi chạy dày; mốc dài do đồng hồ test đẩy.
	}
	if edit != nil {
		edit(&options)
	}
	loop, err := siem.NewLoop(integrationservice.NewSendStore(s.runtime, s.keyDir), options)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background()) // Không dùng t.Context(): nó bị huỷ trước Cleanup.
	done := make(chan struct{})
	go func() { defer close(done); loop.Run(ctx) }()
	stop := sync.OnceFunc(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(waitLimit):
			t.Error("luồng gửi không dừng")
		}
	})
	t.Cleanup(stop)
	return loop, stop
}

// createTopic tạo topic của test với một partition, như provision.sh.
func (s *sendLab) createTopic(t *testing.T) {
	t.Helper()
	request := kmsg.NewPtrCreateTopicsRequest()
	topic := kmsg.NewCreateTopicsRequestTopic()
	topic.Topic, topic.NumPartitions, topic.ReplicationFactor = s.topic, 1, 1
	request.Topics = append(request.Topics, topic)
	response, err := request.RequestWith(t.Context(), kafka)
	require.NoError(t, err)
	require.Zero(t, response.Topics[0].ErrorCode, "tạo topic")
}

// publish ghi các bản tin lên topic của test, theo thứ tự, và chờ broker xác nhận.
func (s *sendLab) publish(t *testing.T, records ...*kgo.Record) {
	t.Helper()
	for _, r := range records {
		r.Topic = s.topic
	}
	require.NoError(t, kafka.ProduceSync(t.Context(), records...).FirstErr())
}

// enable lưu cấu hình trỏ tới port với công tắc Bật, mức tối thiểu severity. Trả version mới.
func (s *sendLab) enable(version uint64, port uint16, severity uint32) uint64 {
	s.t.Helper()
	req := s.config(version, port)
	req.Enabled, req.MinSeverity = true, severity
	return s.save(req)
}

// overview đọc tình trạng SIEM như trang Tích hợp.
func (s *sendLab) overview() *integrationv1.SiemStatus {
	s.t.Helper()
	out, err := s.client.GetOverview(s.t.Context(), &integrationv1.GetOverviewRequest{Actor: actor("read_only")})
	require.NoError(s.t, err)
	return out.GetSiem()
}

// finding dựng một bản tin cảnh báo hợp lệ của một Máy. edit sửa các trường cần thử.
func finding(t *testing.T, edit func(*alertcontract.Message)) alertcontract.Message {
	t.Helper()
	at := time.Date(2026, 12, 28, 3, 4, 5, 123456000, time.UTC) // Giờ cố định để soát đầu syslog.
	m := alertcontract.Message{
		OccurrenceID: uuid.New(), AlertID: alertcontract.NewAlertID(uuid.New(), at, `["198.51.100.7"]`), Source: alertcontract.SourceRule,
		RuleID: uuid.MustParse("6f1c2b7e-0d5a-4e39-9b64-2c8d71a5e301"), RuleVersion: 1,
		Title: "Tải tệp bằng certutil", Description: "Mô tả", Attacks: []string{"T1105"},
		Severity: alertcontract.SeverityHigh, RiskScore: 70,
		EntityFields: []string{"src_endpoint.ip"}, EntityValue: "198.51.100.7",
		Count: 1, FirstSeen: at, LastSeen: at, CreatedAt: at,
		Agents: []alertcontract.Agent{{ID: uuid.New(), GroupID: uuid.New(), Hostname: "KT-05", LastSeen: at}},
	}
	if edit != nil {
		edit(&m)
	}
	return m
}

// record mã hoá bản tin đúng như bên gửi thật.
func record(t *testing.T, m alertcontract.Message) *kgo.Record {
	t.Helper()
	value, err := alertcontract.Encode(m)
	require.NoError(t, err)
	return alertcontract.NewRecord(m.AlertID, value)
}

// line trả dòng CEF mà bản tin phải thành, dựng từ bản tin đã đi qua Decode như luồng
// đọc nhận được. Khuôn của dòng do bộ test của alertcontract giữ.
func line(t *testing.T, m alertcontract.Message) string {
	t.Helper()
	decoded, err := alertcontract.Decode(record(t, m))
	require.NoError(t, err)
	return string(alertcontract.BuildCEF(alertcontract.CEFFromMessage(decoded)))
}

// frames chờ tới khi bộ nhận có đủ count dòng rồi trả chúng.
func frames(t *testing.T, receiver *tlstest.Receiver, count int) []string {
	t.Helper()
	eventually(t, func() bool { return len(receiver.Frames()) >= count }, "bộ nhận có đủ dòng")
	return receiver.Frames()
}

// TestEnabledSIEMReceivesOnlyAlertsPublishedAfterEnabling: bật thì chỉ gửi từ lúc bật;
// mỗi bản tin thành một dòng syslog đóng khung RFC 5425, đúng thứ tự trên topic.
func TestEnabledSIEMReceivesOnlyAlertsPublishedAfterEnabling(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.publish(t, record(t, finding(t, nil))) // Trước khi bật: không được tới SIEM.
	s.enable(0, receiver.Port, 2)

	first := finding(t, nil)
	second := finding(t, func(m *alertcontract.Message) { m.Title = "Tài khoản quản trị mới" })
	s.publish(t, record(t, first), record(t, second))

	got := frames(t, receiver, 2)
	require.Len(t, got, 2)
	// PRI 131 = local0 (16) × 8 + 3 (mức Cao); giờ là CreatedAt của bản tin, tới micro giây.
	const header = "<131>1 2026-12-28T03:04:05.123000Z edr-server edr-server - alert - "
	require.Equal(t, header+line(t, first), got[0])
	require.Equal(t, header+line(t, second), got[1])
}

// count cộng mọi chuỗi của một bộ đếm có đủ các nhãn cho trước ("tên=giá trị").
func count(t *testing.T, metrics *prometheus.Registry, name string, labels ...string) int {
	t.Helper()
	families, err := metrics.Gather()
	require.NoError(t, err)
	total := 0.0
	for _, family := range families {
		if family.GetName() != name {
			continue
		}
		for _, m := range family.GetMetric() {
			var have []string
			for _, l := range m.GetLabel() {
				have = append(have, l.GetName()+"="+l.GetValue())
			}
			if !slices.ContainsFunc(labels, func(l string) bool { return !slices.Contains(have, l) }) {
				total += m.GetCounter().GetValue()
			}
		}
	}
	return int(total)
}

// waitForSkipped chờ số đo bản tin không gửi theo lý do reason đạt want. Số đo tăng sau
// khi giao dịch commit, nên thấy vị trí mới trong kho chưa chắc đã thấy số mới.
func (s *sendLab) waitForSkipped(t *testing.T, reason string, want int) {
	t.Helper()
	eventually(t, func() bool {
		return count(t, s.metrics, "edr_integration_siem_skipped_total", "reason="+reason) == want
	}, "số bản không gửi vì "+reason)
}

// position trả vị trí đã lưu của partition 0, -1 khi luồng chưa áp lần bật nào.
func (s *sendLab) position(t *testing.T) int64 {
	t.Helper()
	var next int64
	require.NoError(t, s.admin.QueryRowContext(t.Context(), "SELECT coalesce(max(next_offset), -1) FROM siem_position").Scan(&next))
	return next
}

// waitForPosition chờ tới khi kho đã ghi là luồng gửi qua mọi bản trước offset next. Gọi trước khi đẩy đồng hồ giả:
// giờ ghi của một lô được lấy sau khi ghi xong, mà bộ nhận có thể đọc thấy dòng trước lúc đó, nên đẩy đồng hồ sớm thì
// dòng cũ bị tính là mới và được gửi lại.
func (s *sendLab) waitForPosition(t *testing.T, next int64) {
	t.Helper()
	eventually(t, func() bool { return s.position(t) >= next }, "kho ghi vị trí đã gửi")
}

// waitFor chờ tới khi trang Tích hợp thấy đúng trạng thái state.
func (s *sendLab) waitFor(t *testing.T, state integrationv1.ConnectionState) {
	t.Helper()
	eventually(t, func() bool { return s.overview().GetState() == state }, "tình trạng "+state.String())
}

// proxy là một đoạn mạng test điều khiển được, đứng trước bộ nhận: cắt kết nối, hoặc
// làm như SIEM đang ngừng.
type proxy struct {
	Port uint16

	mu       sync.Mutex
	down     bool          // true: kết nối mới bị đóng ngay, như SIEM ngừng.
	stalled  chan struct{} // Khác nil: SIEM ngừng đọc; đóng kênh khi kết nối bị cắt.
	conns    []net.Conn    // Cả hai đầu của mọi kết nối đang nối.
	accepted int           // Số kết nối đã được chuyển tiếp.
	wg       sync.WaitGroup
}

// newProxy mở proxy chuyển tiếp tới backend. Proxy tự đóng khi test xong.
func newProxy(t *testing.T, backend uint16) *proxy {
	t.Helper()
	return newProxyAt(t, "127.0.0.1:0", backend)
}

// newProxyAt như newProxy nhưng nghe ở address ("ip:cổng"; cổng 0 là chọn cổng trống), cho
// test cần "SIEM" đứng ở một địa chỉ loopback khác bộ nhận phía sau.
func newProxyAt(t *testing.T, address string, backend uint16) *proxy {
	t.Helper()
	var listen net.ListenConfig
	listener, err := listen.Listen(t.Context(), "tcp", address)
	require.NoError(t, err)
	p := &proxy{Port: uint16(listener.Addr().(*net.TCPAddr).Port)} // #nosec G115 -- cổng TCP.
	p.wg.Go(func() {
		for {
			front, err := listener.Accept()
			if err != nil {
				return // Listener đã đóng: test xong.
			}
			back, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(backend))))
			p.mu.Lock()
			if p.down || err != nil {
				p.mu.Unlock()
				_ = front.Close()
				if err == nil {
					_ = back.Close()
				}
				continue
			}
			p.accepted++
			p.conns = append(p.conns, front, back)
			p.mu.Unlock()
			// Chuyển cả hai chiều; một đầu gửi FIN thì đầu kia cũng nhận FIN.
			p.wg.Go(func() { p.forward(back, front) })
			p.wg.Go(func() { pipe(front, back) })
		}
	})
	t.Cleanup(func() {
		_ = listener.Close()
		p.setDown(true)
		p.wg.Wait()
	})
	return p
}

// pipe chép src sang dst rồi đóng chiều ghi của dst, để FIN đi qua proxy.
func pipe(dst, src net.Conn) {
	_, _ = io.Copy(dst, src)
	if tcp, ok := dst.(*net.TCPConn); ok {
		_ = tcp.CloseWrite()
	}
}

// forward chép chiều EDR → bộ nhận. Khi proxy đang treo thì thôi đọc src: cửa sổ TCP
// đầy dần và dòng nằm lại trong bộ đệm, như SIEM giữ kết nối mà ngừng đọc. Đoạn vừa
// đọc ra lúc đó bị bỏ, như đoạn SIEM đọc vào bộ nhớ rồi chết.
func (p *proxy) forward(dst, src net.Conn) {
	buffer := make([]byte, 32<<10)
	for {
		n, err := src.Read(buffer)
		p.mu.Lock()
		stalled := p.stalled
		p.mu.Unlock()
		if stalled != nil {
			<-stalled // Chờ cut: kết nối này không bao giờ được chuyển tiếp nữa.
			return
		}
		if n > 0 {
			if _, werr := dst.Write(buffer[:n]); werr != nil {
				break
			}
		}
		if err != nil {
			break
		}
	}
	if tcp, ok := dst.(*net.TCPConn); ok {
		_ = tcp.CloseWrite()
	}
}

// stall làm như SIEM ngừng đọc trên các kết nối đang có. Chỉ dùng trước cut.
func (p *proxy) stall() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stalled = make(chan struct{})
}

// cut giết "SIEM": mọi kết nối đang có bị huỷ bằng RST, nên dữ liệu còn trong bộ đệm mất,
// và kết nối mới bị đóng ngay cho tới setDown(false).
func (p *proxy) cut() {
	p.mu.Lock()
	for _, c := range p.conns {
		if tcp, ok := c.(*net.TCPConn); ok {
			_ = tcp.SetLinger(0) // Linger 0: Close gửi RST thay vì FIN.
		}
	}
	p.mu.Unlock()
	p.setDown(true)
}

// setDown bật tắt "SIEM ngừng". Ngừng thì mọi kết nối đang có bị cắt.
func (p *proxy) setDown(down bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down = down
	if down {
		for _, c := range p.conns {
			_ = c.Close()
		}
		p.conns = nil
		if p.stalled != nil {
			close(p.stalled) // Cho goroutine chuyển tiếp đang treo thoát.
			p.stalled = nil
		}
	}
}

// live cho biết proxy đang giữ ít nhất một kết nối.
func (p *proxy) live() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.conns) > 0
}

// count trả số kết nối đã được chuyển tiếp.
func (p *proxy) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.accepted
}

// TestLinesOfOneAlertShareItsIDAndCountOnlyTheirOwnEvents: các dòng của một cảnh báo
// cùng AlertID, mỗi dòng một ID bản tin, cnt là phần tăng thêm của bản tin đó.
func TestLinesOfOneAlertShareItsIDAndCountOnlyTheirOwnEvents(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)

	first := finding(t, nil)
	update := finding(t, func(m *alertcontract.Message) {
		m.AlertID, m.Update, m.Count = first.AlertID, true, 3
	})
	s.publish(t, record(t, first), record(t, update))

	got := frames(t, receiver, 2)
	for i, want := range []struct {
		occurrence uuid.UUID
		cnt        string
	}{{first.OccurrenceID, " cnt=1 "}, {update.OccurrenceID, " cnt=3 "}} {
		require.Contains(t, got[i], "cs1Label=AlertID cs1="+first.AlertID.String()+" ")
		require.Contains(t, got[i], " externalId="+want.occurrence.String()+" ")
		require.Contains(t, got[i], want.cnt)
	}
}

// TestAlertsBelowTheMinimumAreNotSentAndTheLevelChangesLive: dưới mức tối thiểu thì
// không gửi; đổi mức có hiệu lực mà không khởi động lại, không nối lại.
func TestAlertsBelowTheMinimumAreNotSentAndTheLevelChangesLive(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 4)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)

	medium := finding(t, func(m *alertcontract.Message) {
		m.Severity, m.Title = alertcontract.SeverityMedium, "mức trung bình"
	})
	high := finding(t, func(m *alertcontract.Message) { m.Title = "mức cao" })
	s.publish(t, record(t, medium), record(t, high))
	require.Contains(t, frames(t, receiver, 1)[0], "|mức cao|")
	eventually(t, func() bool { return s.position(t) == 2 }, "vị trí qua cả bản không gửi")
	require.Len(t, receiver.Frames(), 1)
	s.waitForSkipped(t, "severity", 1)

	s.enable(version, receiver.Port, 2)
	low := finding(t, func(m *alertcontract.Message) { m.Severity, m.Title = alertcontract.SeverityLow, "mức thấp" })
	s.publish(t, record(t, low))
	got := frames(t, receiver, 2)
	require.Contains(t, got[1], "|mức thấp|")
	require.True(t, strings.HasPrefix(got[1], "<133>1 "), "mức Thấp là syslog 5: %s", got[1])
	require.Len(t, receiver.Peers(), 1, "đổi mức không được nối lại")
}

// TestSystemAlertWithoutMachinesIsReadable: cảnh báo hệ thống không gắn Máy vẫn thành
// một dòng, không có trường Máy rỗng.
func TestSystemAlertWithoutMachinesIsReadable(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)

	m, err := alertcontract.SystemAlert{
		Kind: alertcontract.KindAccountLocked, OccurrenceID: uuid.New(), OccurredAt: time.Now().UTC(),
		UserID: uuid.New(), Username: "an.nguyen",
	}.Message()
	require.NoError(t, err)
	s.publish(t, record(t, m))

	got := frames(t, receiver, 1)[0]
	require.Contains(t, got, "|Tài khoản quản trị bị khoá tạm|5|cs1Label=AlertID cs1="+m.AlertID.String())
	require.Contains(t, got, " suser=an.nguyen")
	for _, absent := range []string{"cn1", "cs4", "dhost"} {
		require.NotContains(t, got, absent)
	}
}

// TestBrokenRecordIsCountedAndDoesNotBlockTheNextOnes: bản tin sai hợp đồng bị bỏ qua
// có số đo; bản sau vẫn tới và group vẫn tiến.
func TestBrokenRecordIsCountedAndDoesNotBlockTheNextOnes(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)

	broken := record(t, finding(t, nil))
	broken.Value = []byte("không phải JSON")
	s.publish(t, record(t, finding(t, nil)), broken, record(t, finding(t, nil)))

	frames(t, receiver, 2)
	eventually(t, func() bool { return s.position(t) == 3 }, "vị trí qua cả bản hỏng")
	require.Len(t, receiver.Frames(), 2)
	s.waitForSkipped(t, "invalid", 1)
	require.Equal(t, 2, count(t, s.metrics, "edr_integration_siem_lines_total", "stream=main"))
	eventually(t, func() bool { return s.groupOffset(t) == 3 }, "group thấy vị trí đã gửi")
}

// groupOffset trả offset Redpanda nhớ cho group của partition 0, -1 khi chưa có.
func (s *sendLab) groupOffset(t *testing.T) int64 {
	t.Helper()
	request := kmsg.NewPtrOffsetFetchRequest()
	request.Group = s.group
	topic := kmsg.NewOffsetFetchRequestTopic()
	topic.Topic, topic.Partitions = s.topic, []int32{0}
	request.Topics = append(request.Topics, topic)
	group := kmsg.NewOffsetFetchRequestGroup() // Broker mới đọc danh sách group thay cho hai trường trên.
	group.Group = s.group
	groupTopic := kmsg.NewOffsetFetchRequestGroupTopic()
	groupTopic.Topic, groupTopic.Partitions = s.topic, []int32{0}
	group.Topics = append(group.Topics, groupTopic)
	request.Groups = append(request.Groups, group)
	response, err := request.RequestWith(t.Context(), kafka)
	require.NoError(t, err)
	if len(response.Groups) > 0 {
		if len(response.Groups[0].Topics) == 0 {
			return -1
		}
		return response.Groups[0].Topics[0].Partitions[0].Offset
	}
	return response.Topics[0].Partitions[0].Offset
}

// TestPositionStaysWhileTheLineCannotBeWritten: vị trí chỉ dời sau khi dòng đã ghi lên
// kết nối. Hạn ghi một nano giây làm mọi lần ghi hỏng.
func TestPositionStaysWhileTheLineCannotBeWritten(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, func(o *siem.LoopOptions) { o.WriteTimeout = time.Nanosecond })
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)
	eventually(t, func() bool { return s.position(t) == 0 }, "lần bật đã áp")
	s.publish(t, record(t, finding(t, nil)))

	// Mỗi lần ghi hỏng là một lần mất kết nối; vài lần thử lại vẫn không dời vị trí.
	eventually(t, func() bool {
		return count(t, s.metrics, "edr_integration_siem_connect_failures_total", "code=CONNECTION_LOST") >= 3
	}, "vài lần ghi hỏng")
	require.EqualValues(t, 0, s.position(t))
	require.Empty(t, receiver.Frames())
	require.Zero(t, count(t, s.metrics, "edr_integration_siem_lines_total"))
}

// TestAlertsWaitOnTheTopicWhileSIEMIsDownAndArriveInOrder: SIEM ngừng thì bản tin nằm
// chờ trên topic, tình trạng là đang nối lại kèm mã; SIEM chạy lại thì tới đủ.
func TestAlertsWaitOnTheTopicWhileSIEMIsDownAndArriveInOrder(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	siemNetwork.setDown(true)
	s.enable(0, siemNetwork.Port, 2)

	sent := []alertcontract.Message{finding(t, nil), finding(t, nil), finding(t, nil)}
	for _, m := range sent {
		s.publish(t, record(t, m))
	}
	eventually(t, func() bool {
		return s.overview().GetState() == integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING &&
			s.overview().GetLastErrorCode() != ""
	}, "đang nối lại kèm mã lỗi")
	require.NotNil(t, s.overview().GetLastErrorAt())
	require.Nil(t, s.overview().GetLastSentAt())
	require.EqualValues(t, 0, s.position(t))

	siemNetwork.setDown(false)
	got := frames(t, receiver, 3)
	for i, m := range sent {
		require.Contains(t, got[i], " externalId="+m.OccurrenceID.String()+" ")
	}
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
	eventually(t, func() bool { return s.overview().GetLastSentAt() != nil }, "giờ gửi gần nhất")
	require.WithinDuration(t, time.Now(), s.overview().GetUpdatedAt().AsTime(), time.Minute)
}

// TestIdleConnectionClosedBySIEMIsNoticedBeforeTheNextAlert: SIEM đóng một kết nối đang
// rảnh thì EDR nối lại, và cảnh báo sau đó không bị ghi vào kết nối đã chết.
func TestIdleConnectionClosedBySIEMIsNoticedBeforeTheNextAlert(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	siemNetwork := newProxy(t, receiver.Port)
	s.enable(0, siemNetwork.Port, 2)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)

	var sent []uuid.UUID
	for range 3 {
		before := siemNetwork.count()
		siemNetwork.setDown(true) // Cắt kết nối đang có.
		siemNetwork.setDown(false)
		eventually(t, func() bool { return siemNetwork.count() > before && len(receiver.Peers()) == siemNetwork.count() }, "nối lại")
		s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED)
		sent = append(sent, s.publishFindings(t, 1)...)
		delivered(t, sent, receiver) // Dòng trước đó được gửi lại, trùng ID.
	}
}

// TestDisablingStopsSending: tắt thì không gửi nữa; bật lại chỉ gửi từ lúc bật lại.
func TestDisablingStopsSending(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 2)
	s.publish(t, record(t, finding(t, nil)))
	frames(t, receiver, 1)

	off := s.config(version, receiver.Port) // Enabled=false.
	version = s.save(off)
	require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_DISABLED, s.state())
	s.publish(t, record(t, finding(t, func(m *alertcontract.Message) { m.Title = "lúc đang tắt" })))
	eventually(t, func() bool {
		var active bool
		require.NoError(t, s.admin.QueryRowContext(t.Context(), "SELECT active OR connected FROM siem_status").Scan(&active))
		return !active
	}, "luồng đã làm việc tắt")
	// Bộ nhận đóng theo đúng cách, nên lần đóng lúc tắt không được tính là một lỗi kết nối.
	require.Zero(t, count(t, s.metrics, "edr_integration_siem_connect_failures_total"))

	s.enable(version, receiver.Port, 2)
	s.publish(t, record(t, finding(t, func(m *alertcontract.Message) { m.Title = "sau khi bật lại" })))
	got := frames(t, receiver, 2)
	require.Len(t, got, 2)
	require.Contains(t, got[1], "|sau khi bật lại|", "bản lúc tắt không được tự gửi")

	rows := s.audits(t)
	require.Len(t, rows, 3)
	require.Contains(t, rows[1].Details["changed"], "enabled")
	require.Equal(t, false, rows[1].Details["enabled"])
}

// TestChangingTheDestinationMovesToTheNewSIEM: đổi đích có hiệu lực ngay, phần sau đi
// sang đích mới.
func TestChangingTheDestinationMovesToTheNewSIEM(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	old := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	moved := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, old.Port, 2)
	s.publish(t, record(t, finding(t, nil)))
	frames(t, old, 1)

	s.enable(version, moved.Port, 2)
	eventually(t, func() bool { return len(moved.Peers()) == 1 }, "nối đích mới")
	s.publish(t, record(t, finding(t, func(m *alertcontract.Message) { m.Title = "tới đích mới" })))
	require.Contains(t, frames(t, moved, 1)[0], "|tới đích mới|")
	require.Len(t, old.Frames(), 1)
}

// TestChangingTheDestinationTakesTheBacklogAlong: đích cũ không nối được thì phần chờ nằm trên
// topic; đổi đích là phần đó sang đích mới, không thiếu bản nào (phiếu 08, 06.22 mục 6.1).
func TestChangingTheDestinationTakesTheBacklogAlong(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	old := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	network := newProxy(t, old.Port)
	network.setDown(true) // Đích cũ "ngừng" ngay từ đầu.
	moved := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, network.Port, 2)
	waiting := s.publishFindings(t, 5)
	s.waitFor(t, integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING)

	s.enable(version, moved.Port, 2)
	delivered(t, waiting, moved)
	require.Empty(t, old.Frames())
}

// TestOnlyOneSenderRunsAndAnotherTakesOver: hai bản cùng chạy thì mỗi bản tin chỉ được
// gửi một lần; bản đang gửi dừng thì bản kia gửi tiếp từ đúng chỗ.
func TestOnlyOneSenderRunsAndAnotherTakesOver(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	second := prometheus.NewRegistry()
	s.startLoop(t, second, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)
	var sent []uuid.UUID
	for range 20 {
		sent = append(sent, s.publishFindings(t, 1)...)
	}
	require.Len(t, frames(t, receiver, 20), 20, "hai bản cùng chạy vẫn chỉ gửi mỗi bản tin một lần")
	require.Len(t, receiver.Peers(), 1, "chỉ một bản được nối")

	s.stop()
	sent = append(sent, s.publishFindings(t, 1)...)
	delivered(t, sent, receiver)
}

// TestEnablingNeedsTheBroker: không hỏi được vị trí cuối topic thì không bật, vì không
// biết "từ lúc bật" bắt đầu ở đâu.
func TestEnablingNeedsTheBroker(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	s.client = s.lab.client(t, mtls.APIGateway, func(o *integrationservice.ServerOptions) {
		o.TopicHead = func(context.Context) (siem.Head, error) { return siem.Head{}, errors.New("broker ngừng") }
	})
	version := s.save(s.config(0, 6514))
	req := s.config(version, 6514)
	req.Enabled = true
	_, err := s.client.SaveSiemConfig(t.Context(), req)
	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	require.False(t, s.stored().GetEnabled())
	require.EqualValues(t, 1, s.stored().GetVersion())
}

// TestStoppingIsBoundedWhileSIEMDoesNotClose: dịch vụ dừng lúc SIEM không đóng kết nối
// theo thì luồng gửi vẫn thoát trong ngân sách.
func TestStoppingIsBoundedWhileSIEMDoesNotClose(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, func(o *siem.LoopOptions) { o.CloseTimeout, o.StopTimeout = time.Minute, 1500*time.Millisecond })
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.NeverClose)
	s.enable(0, receiver.Port, 2)
	s.publish(t, record(t, finding(t, nil)))
	frames(t, receiver, 1)

	started := time.Now()
	s.stop()
	require.Less(t, time.Since(started), 3*time.Second)
}

// TestStoppingRecordsTheCleanClose: dịch vụ dừng êm lúc đang nối thì lần đóng sạch phải
// được ghi lại. Không ghi được thì mỗi lần triển khai để lại dòng "chưa xác nhận" dù SIEM
// đã nhận đủ, và giờ của chúng cứ già đi cho tới lần đóng sạch sau.
func TestStoppingRecordsTheCleanClose(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, nil)
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)
	s.publish(t, record(t, finding(t, nil)))
	frames(t, receiver, 1)
	// Dòng đã ghi vào kho mà chưa được xác nhận: nhịp đóng sạch đầu tiên còn xa (45 giây).
	eventually(t, func() bool { return s.sentRows(t, "NOT confirmed") == 1 }, "dòng đã ghi vào kho")

	s.stop()

	require.Zero(t, s.sentRows(t, "NOT confirmed"), "dừng êm phải xác nhận dòng đã gửi")
	require.Equal(t, 1, s.sentRows(t, "confirmed"))
}

// sentRows đếm dòng siem_sent theo điều kiện where (hằng viết trong test); -1 khi chưa hỏi được.
func (s *sendLab) sentRows(t *testing.T, where string) int {
	t.Helper()
	n := -1
	_ = s.admin.QueryRowContext(t.Context(), "SELECT count(*) FROM siem_sent WHERE "+where).Scan(&n)
	return n
}

// TestStoppingDuringAQueryStillRecordsTheCleanClose: lệnh dừng tới lúc một câu trên kết nối
// giữ khoá còn đang chạy (kho chậm một nhịp) thì câu đó được chạy nốt, kết nối còn nguyên và
// lần đóng sạch vẫn được ghi.
func TestStoppingDuringAQueryStillRecordsTheCleanClose(t *testing.T) {
	t.Parallel()
	// Ngân sách dừng rộng, để khoảng ân hạn (một phần tư) dư sức cho máy CI chậm.
	s := newSendLab(t, func(o *siem.LoopOptions) { o.StopTimeout = 20 * time.Second })
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)
	s.publish(t, record(t, finding(t, nil)))
	frames(t, receiver, 1)
	eventually(t, func() bool { return s.sentRows(t, "NOT confirmed") == 1 }, "dòng đã ghi vào kho")

	// Khoá bảng tình trạng để câu kế tiếp của luồng gửi đứng chờ.
	lock, err := s.admin.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = lock.Rollback() }) // Chạy trước việc dừng luồng, kể cả khi test hỏng.
	_, err = lock.ExecContext(t.Context(), "LOCK TABLE siem_status IN ACCESS EXCLUSIVE MODE")
	require.NoError(t, err)
	eventually(t, func() bool {
		var waiting int
		_ = s.admin.QueryRowContext(t.Context(), `SELECT count(*) FROM pg_stat_activity a
			JOIN pg_locks l ON l.pid = a.pid AND l.locktype = 'advisory'
			WHERE a.datname = current_database() AND a.wait_event_type = 'Lock'`).Scan(&waiting)
		return waiting == 1
	}, "bản giữ khoá đang chờ kho")

	stopped := make(chan struct{})
	go func() { defer close(stopped); s.stop() }()
	select {
	case <-stopped:
		t.Fatal("luồng gửi dừng mà bỏ câu đang chạy dở")
	case <-time.After(300 * time.Millisecond): // Đủ để một câu bị huỷ ngay kịp trả về.
	}
	require.NoError(t, lock.Rollback())
	<-stopped

	require.Zero(t, s.sentRows(t, "NOT confirmed"), "dừng êm phải xác nhận dòng đã gửi")
}

// TestNothingPublishedAfterDisableIsSent: luồng đọc lại cấu hình sau khi lấy được lô, nên
// bản tin lên topic sau khi lệnh tắt đã trả lời không được gửi, kể cả khi luồng đang
// chờ đọc và chưa được báo.
func TestNothingPublishedAfterDisableIsSent(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, func(o *siem.LoopOptions) { o.Reload = waitLimit }) // Lần đọc topic chờ tới khi có bản ghi.
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	version := s.enable(0, receiver.Port, 2)
	s.publish(t, record(t, finding(t, nil)))
	frames(t, receiver, 1)

	s.quiet.Store(true)
	s.save(s.config(version, receiver.Port)) // Tắt.
	s.publish(t, record(t, finding(t, nil)))
	eventually(t, func() bool {
		var active bool
		require.NoError(t, s.admin.QueryRowContext(t.Context(), "SELECT active FROM siem_status").Scan(&active))
		return !active
	}, "luồng đã làm việc tắt")
	require.Len(t, receiver.Frames(), 1)
}

// rpk chạy lệnh quản trị Redpanda trong container.
func rpk(t *testing.T, args ...string) {
	t.Helper()
	code, output, err := brokerContainer.Exec(t.Context(), append([]string{"rpk", "-X", "brokers=127.0.0.1:29092"}, args...), tcexec.Multiplexed())
	require.NoError(t, err)
	out, _ := io.ReadAll(output)
	require.Zero(t, code, "rpk %v: %s", args, out)
}

// TestPositionMovedBackWhileReadingSendsAgainInsteadOfSkipping: kho được khôi phục về
// bản cũ lúc luồng đang chờ đọc thì đoạn từ vị trí cũ được gửi lại, không bị bỏ qua.
func TestPositionMovedBackWhileReadingSendsAgainInsteadOfSkipping(t *testing.T) {
	t.Parallel()
	s := newSendLab(t, func(o *siem.LoopOptions) { o.Reload = waitLimit }) // Lần đọc topic chờ tới khi có bản ghi.
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	s.enable(0, receiver.Port, 2)
	first := finding(t, nil)
	s.publish(t, record(t, first))
	frames(t, receiver, 1)
	eventually(t, func() bool { return s.position(t) == 1 }, "đã commit bản đầu")

	_, err := s.admin.ExecContext(t.Context(), "UPDATE siem_position SET next_offset = 0")
	require.NoError(t, err)
	second := finding(t, nil)
	s.publish(t, record(t, second))

	got := frames(t, receiver, 3)
	require.Contains(t, got[1], " externalId="+first.OccurrenceID.String()+" ", "gửi lại từ vị trí cũ")
	require.Contains(t, got[2], " externalId="+second.OccurrenceID.String()+" ")
	require.Zero(t, count(t, s.metrics, "edr_integration_siem_skipped_total"))
}
