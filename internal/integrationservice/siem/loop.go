package siem

// Luồng gửi chính (06.22 mục 6.1 và 6.2): mỗi bản tin của topic alert thành một dòng
// syslog tới SIEM, đúng thứ tự trên topic, và vị trí chỉ dời sau khi dòng đã ghi lên
// kết nối.
//
// Bản này chưa làm các việc sau, nên còn những đường làm mất dòng:
//   - Ticket 07: syslog không có xác nhận. Dòng đã ghi vào bộ đệm của máy này mà kết
//     nối đứt hay SIEM treo trước khi đọc thì mất, vì chưa có đóng sạch theo nhịp,
//     chưa gửi lại phần chưa xác nhận và chưa đặt TCP_USER_TIMEOUT. Topic bị tạo lại
//     hay ngắn lại thì luồng dừng đọc; bị cắt theo hạn thì đọc tiếp từ bản cũ nhất.
//   - Ticket 08: khoảng SIEM tắt không được ghi lại và chưa gửi lại được.
//   - Ticket 09: chưa có cảnh báo hệ thống khi SIEM hỏng lâu hay sắp mất bản tin.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
)

// batchSize là số bản ghi tối đa của một lô (mục 6.2).
const batchSize = 100

// groupTimeout là hạn của việc ghi offset vào group, vốn chỉ để xem độ trễ.
const groupTimeout = 2 * time.Second

// Hằng của mục 6.2, 6.3 và 13. LoopOptions bỏ trống thì lấy các giá trị này.
const (
	defaultReload       = 5 * time.Second  // Đọc lại cấu hình khi không ai báo.
	defaultRetryMin     = time.Second      // Lần nối lại đầu tiên.
	defaultRetryMax     = 30 * time.Second // Giãn nối lại tối đa.
	defaultStableAfter  = time.Minute      // Kết nối sống quá mức này thì đếm giãn lại từ đầu.
	defaultWriteTimeout = 30 * time.Second // Hạn ghi một dòng.
	defaultCloseTimeout = 30 * time.Second // Hạn chờ SIEM đóng theo.
	defaultStopTimeout  = 10 * time.Second // Ngân sách dừng khi bên gọi không đặt.
)

// LoopOptions là tuỳ chọn của luồng gửi. Các khoảng thời gian bằng 0 lấy hằng ở trên;
// test đặt giá trị ngắn.
type LoopOptions struct {
	Brokers  []kgo.Opt             // Seed broker, TLS và danh tính SCRAM của integration-service.
	Topic    string                // alertcontract.Topic.
	Group    string                // Group chỉ để xem độ trễ: edr-integration-service-siem-v1.
	Hostname string                // HOSTNAME trong đầu syslog.
	Dialer   *outbound.Dialer      // Đường nối ra ngoài, giữ chính sách địa chỉ.
	Now      func() time.Time      // Đồng hồ: giờ ghi vào tình trạng và số đo.
	Log      *slog.Logger          // Không bao giờ ghi nội dung cảnh báo.
	Metrics  prometheus.Registerer // Nơi đăng ký số đo edr_integration_siem_*.

	Reload       time.Duration // Đọc lại cấu hình.
	RetryMin     time.Duration // Giãn nối lại ngắn nhất.
	RetryMax     time.Duration // Giãn nối lại dài nhất.
	StableAfter  time.Duration // Kết nối sống bao lâu thì đếm giãn lại.
	WriteTimeout time.Duration // Hạn ghi một dòng.
	CloseTimeout time.Duration // Hạn chờ SIEM đóng theo khi tắt hay đổi đích.
	// StopTimeout là ngân sách của cả việc dừng: ghi nốt dòng đang ghi, commit và đóng
	// sạch, mỗi việc một phần ba. Suy ra từ EDR_SHUTDOWN_TIMEOUT.
	StopTimeout time.Duration
}

// Loop là luồng gửi chính. Run chạy ở một goroutine; Notify gọi được từ goroutine khác.
type Loop struct {
	store   Store
	options LoopOptions
	metrics *metrics
	wake    chan struct{} // Đệm một: báo nhiều lần khi luồng đang bận vẫn chỉ cần đọc lại một lần.
}

// NewLoop dựng luồng gửi trên store và đăng ký số đo. Trả lỗi khi cấu hình Redpanda sai.
func NewLoop(store Store, options LoopOptions) (*Loop, error) {
	for _, d := range []struct {
		value    *time.Duration
		fallback time.Duration
	}{
		{&options.Reload, defaultReload},
		{&options.RetryMin, defaultRetryMin},
		{&options.RetryMax, defaultRetryMax},
		{&options.StableAfter, defaultStableAfter},
		{&options.WriteTimeout, defaultWriteTimeout},
		{&options.CloseTimeout, defaultCloseTimeout},
		{&options.StopTimeout, defaultStopTimeout},
	} {
		if *d.value <= 0 {
			*d.value = d.fallback
		}
	}
	// Client đọc chỉ được dựng khi có việc; dựng thử ở đây để cấu hình sai lộ lúc khởi động.
	check, err := kgo.NewClient(options.Brokers...)
	if err != nil {
		return nil, fmt.Errorf("cấu hình Redpanda của luồng gửi SIEM: %w", err)
	}
	check.Close()
	return &Loop{store: store, options: options, metrics: newMetrics(options.Metrics), wake: make(chan struct{}, 1)}, nil
}

// Notify báo luồng rằng cấu hình vừa đổi. Không chờ.
func (l *Loop) Notify() {
	select {
	case l.wake <- struct{}{}:
	default: // Đã có một lời báo chưa xử lý.
	}
}

// Run giành khoá gửi rồi gửi tới khi ctx bị huỷ. Bản khác đang giữ khoá, hay kho không
// dùng được, thì chờ và thử lại: cảnh báo vẫn nằm trên topic.
func (l *Loop) Run(ctx context.Context) {
	failed := 0 // Số phiên bị bỏ liên tiếp: giãn dần, để kho ghi hỏng không làm cùng một lô gửi đi mãi.
	for ctx.Err() == nil {
		session, held, err := l.store.Acquire(ctx)
		switch {
		case err != nil:
			if ctx.Err() == nil {
				l.options.Log.WarnContext(ctx, "chưa giành được khoá gửi SIEM", "err", err)
			}
		case held:
			started := l.options.Now()
			err := l.hold(ctx, session)
			session.Close()
			if err == nil || ctx.Err() != nil {
				failed = 0
				break
			}
			l.options.Log.WarnContext(ctx, "bỏ phiên gửi SIEM, sẽ đọc lại từ vị trí đã lưu", "err", err)
			if l.options.Now().Sub(started) >= l.options.StableAfter {
				failed = 0 // Phiên đã chạy đủ lâu: đây là một sự cố mới.
			}
			failed++
		}
		wait := l.options.Reload
		if failed > 1 { // Gấp đôi mỗi lần, trần RetryMax.
			wait = max(l.options.Reload, min(l.options.Reload<<min(failed-1, 10), l.options.RetryMax))
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
	}
}

// hold gửi trong khi còn giữ khoá. Trả nil khi ctx bị huỷ, lỗi khi phiên phải bỏ.
func (l *Loop) hold(ctx context.Context, session Session) error {
	s := &sending{Loop: l, session: session}
	defer s.stop(ctx)
	if err := session.Unlinked(ctx, l.options.Now()); err != nil { // Bản vừa giành khoá chưa nối gì.
		return err
	}
	for ctx.Err() == nil {
		if err := s.step(ctx); err != nil {
			return err
		}
	}
	return nil
}

// sending là trạng thái trong bộ nhớ của một phiên đang giữ khoá. Mất nó chỉ làm gửi lại
// một đoạn: mọi thứ quyết định không mất dòng nằm trong kho.
type sending struct {
	*Loop
	session Session

	link        *link     // nil khi chưa nối.
	reader      *reader   // nil khi phải đọc lại từ vị trí đã lưu.
	destination string    // Đích của lần nối gần nhất; đổi thì nối ngay, không chờ giãn.
	failures    int       // Số lần nối hỏng hoặc đứt liên tiếp, quyết định độ giãn.
	retryAt     time.Time // Chưa tới giờ này thì chưa nối lại.
	blocked     bool      // Đã ghi log "topic đã đổi" cho đợt này.
}

// stop đóng sạch kết nối và bỏ client đọc khi phiên kết thúc.
func (s *sending) stop(ctx context.Context) {
	s.closeLink(ctx)
	s.closeReader()
}

// step làm một việc: áp lần bật hay tắt, nối, hoặc đọc và gửi một lô.
func (s *sending) step(ctx context.Context) error {
	state, err := s.session.Load(ctx)
	if err != nil {
		return err
	}
	switch {
	case state.Pending:
		// Tắt, hoặc một lần bật mới: đóng sạch kết nối của lần trước rồi mới đổi kho.
		s.closeLink(ctx)
		s.closeReader()
		// Lần bật mới bắt đầu lại từ đầu: nối ngay, và nếu topic lại lệch thì ghi log lần nữa.
		s.failures, s.retryAt, s.blocked = 0, time.Time{}, false
		return s.session.Apply(ctx, s.options.Now())
	case !state.Enabled:
		s.closeLink(ctx)
		s.closeReader()
		return s.idle(ctx, s.options.Reload)
	}
	if state.Destination != s.destination {
		// Đích hay chứng chỉ đổi: đóng kết nối cũ rồi nối đích mới ngay. Vị trí giữ nguyên
		// nên phần đang chờ sang đích mới.
		if s.link != nil {
			s.closeLink(ctx)
			// Trang không được nói "đang gửi" trong lúc chưa nối được đích mới.
			if err := s.session.Unlinked(ctx, s.options.Now()); err != nil {
				return err
			}
		}
		s.destination, s.failures, s.retryAt = state.Destination, 0, time.Time{}
	}
	if s.link != nil && s.link.dead() {
		return s.lost(ctx, fmt.Errorf("SIEM đóng kết nối: %w", s.link.readErr))
	}
	if s.link == nil {
		if wait := s.retryAt.Sub(s.options.Now()); wait > 0 {
			return s.idle(ctx, min(wait, s.options.Reload))
		}
		return s.connect(ctx, state)
	}
	records, err := s.read(ctx, state)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return s.session.Heartbeat(ctx, s.options.Now())
	}
	return s.send(ctx, records)
}

// idle ghi nhịp còn sống rồi chờ d, hoặc tới khi có lời báo đổi cấu hình.
func (s *sending) idle(ctx context.Context, d time.Duration) error {
	if err := s.session.Heartbeat(ctx, s.options.Now()); err != nil {
		return err
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-s.wake:
	case <-timer.C:
	}
	return nil
}

// connect nối tới đích của state. Nối hỏng không phải lỗi của phiên: ghi mã, giãn rồi
// thử lại ở vòng sau.
func (s *sending) connect(ctx context.Context, state State) error {
	target, err := state.Target()
	if err == nil {
		dialed, dialErr := s.options.Dialer.Dial(ctx, target)
		if dialErr == nil {
			s.link = openLink(dialed, state.Destination, s.options.Now())
			s.metrics.connected.Set(1)
			s.options.Log.InfoContext(ctx, "đã nối tới SIEM")
			return s.session.Connected(ctx, s.options.Now())
		}
		err = dialErr
	}
	if ctx.Err() != nil {
		return nil // Lỗi do chính việc dừng, không phải do SIEM.
	}
	// Mọi mã của Dial đều là "chưa nối được": thử lại, vì người dùng có thể sửa cấu hình
	// và SIEM có thể chạy lại.
	code := outbound.Code(err)
	s.metrics.failures.WithLabelValues(code).Inc()
	s.options.Log.WarnContext(ctx, "chưa nối được SIEM", "error_code", code, "err", err)
	s.backoff()
	return s.session.Disconnected(ctx, s.options.Now(), code)
}

// lost bỏ một kết nối đã đứt và ghi tình trạng. cause chỉ để ghi log.
func (s *sending) lost(ctx context.Context, cause error) error {
	if s.options.Now().Sub(s.link.openedAt) >= s.options.StableAfter {
		s.failures = 0 // Kết nối sống đủ lâu: đây là một sự cố mới.
	}
	s.link.drop()
	s.link = nil
	s.closeReader() // Đọc lại từ vị trí đã lưu.
	s.metrics.connected.Set(0)
	s.metrics.failures.WithLabelValues(contract.CodeConnectionLost).Inc()
	s.options.Log.WarnContext(ctx, "mất kết nối tới SIEM", "err", cause)
	s.backoff()
	return s.session.Disconnected(ctx, s.options.Now(), contract.CodeConnectionLost)
}

// backoff đặt giờ được nối lại: RetryMin gấp đôi theo số lần hỏng, tối đa RetryMax, rồi
// xê dịch ngẫu nhiên trong nửa trên để nhiều bản cài không dội cùng lúc vào một SIEM.
func (s *sending) backoff() {
	delay := s.options.RetryMax
	if s.failures < 30 { // Chặn tràn số khi dịch trái.
		delay = min(s.options.RetryMin<<s.failures, s.options.RetryMax)
	}
	s.failures++
	delay = delay/2 + rand.N(delay/2+1) // #nosec G404 -- xê dịch thời gian chờ, không phải bí mật.
	s.retryAt = s.options.Now().Add(delay)
}

// closeLink đóng sạch kết nối đang có, chờ tối đa CloseTimeout; dịch vụ đang dừng thì
// chỉ một phần ba ngân sách. Đóng không sạch thì ghi mã; dòng đã ghi mà SIEM chưa đọc có
// thể mất (ticket 07 gửi lại chúng).
func (s *sending) closeLink(ctx context.Context) {
	if s.link == nil {
		return
	}
	err := s.link.close(ctx, s.options.CloseTimeout, s.options.StopTimeout/3)
	s.link = nil
	s.metrics.connected.Set(0)
	if err == nil {
		return
	}
	code := outbound.Code(err)
	s.metrics.failures.WithLabelValues(code).Inc()
	s.options.Log.WarnContext(ctx, "đóng kết nối tới SIEM không sạch", "error_code", code, "err", err)
	record, cancel := detach(ctx, s.options.StopTimeout/3)
	defer cancel()
	if err := s.session.Disconnected(record, s.options.Now(), code); err != nil {
		s.options.Log.WarnContext(ctx, "chưa ghi được tình trạng SIEM", "err", err)
	}
}

// closeReader bỏ client đọc; lần đọc kế tiếp bắt đầu lại từ vị trí đã lưu.
func (s *sending) closeReader() {
	if s.reader != nil {
		s.reader.client.Close()
		s.reader = nil
	}
}

// read lấy một lô từ vị trí đã lưu, chờ tối đa Reload. Lời báo đổi cấu hình hay kết nối
// đứt làm nó trả về sớm. Redpanda không tới được thì trả lô rỗng: kết nối SIEM giữ
// nguyên (mục 12).
func (s *sending) read(ctx context.Context, state State) ([]*kgo.Record, error) {
	if s.reader != nil && (s.reader.topicID != state.TopicID || !maps.Equal(s.reader.next, state.Positions)) {
		s.closeReader() // Vị trí trong kho không phải chỗ client đang đứng.
	}
	if s.reader == nil {
		call, cancel := context.WithTimeout(ctx, s.options.Reload+s.options.RetryMax)
		defer cancel()
		opened, err := openReader(call, s.options.Brokers, s.options.Topic, state)
		if errors.Is(err, errTopicChanged) {
			if !s.blocked {
				s.options.Log.ErrorContext(ctx, "ngừng gửi SIEM: tắt rồi bật lại để gửi tiếp từ cuối topic", "err", err)
				s.blocked = true
			}
			// Trang Tích hợp không được nói "đang gửi" khi không gửi gì. Kết nối giữ nguyên
			// để không nối lại liên tục vào SIEM.
			if err := s.session.Disconnected(ctx, s.options.Now(), ""); err != nil {
				return nil, err
			}
			return nil, s.idle(ctx, s.options.Reload)
		}
		if err != nil {
			if ctx.Err() == nil {
				s.options.Log.WarnContext(ctx, "chưa đọc được topic cảnh báo", "err", err)
			}
			return nil, s.idle(ctx, s.options.RetryMin)
		}
		s.reader = opened
		if s.blocked {
			s.blocked = false
			if err := s.session.Connected(ctx, s.options.Now()); err != nil {
				return nil, err
			}
		}
	}

	poll, cancel := context.WithTimeout(ctx, s.options.Reload)
	defer cancel()
	lost := s.link.done
	polled := make(chan struct{})
	watched := make(chan struct{})
	go func() { // Thoát khi lần đọc xong.
		defer close(watched)
		select {
		case <-s.wake:
		case <-lost:
		case <-polled:
		}
		cancel()
	}()
	fetches := s.reader.client.PollRecords(poll, batchSize)
	close(polled)
	<-watched
	broken := false
	for _, failed := range fetches.Errors() {
		if errors.Is(failed.Err, context.Canceled) || errors.Is(failed.Err, context.DeadlineExceeded) {
			continue // Hết hạn chờ hoặc được đánh thức.
		}
		s.options.Log.WarnContext(ctx, "đọc topic cảnh báo", "partition", failed.Partition, "err", failed.Err)
		broken = true
	}
	if broken {
		// Bỏ cả lô rồi dựng lại client từ vị trí đã lưu: topic có thể đã bị tạo lại. Chờ
		// một nhịp để lỗi lặp không thành vòng quay không nghỉ.
		s.closeReader()
		return nil, s.idle(ctx, s.options.RetryMin)
	}
	return fetches.Records(), nil
}

// send ghi các bản ghi của một lô lên kết nối rồi dời vị trí, từng partition một.
func (s *sending) send(ctx context.Context, records []*kgo.Record) error {
	// Đọc lại cấu hình sau khi đã có lô (mục 6.1): lệnh tắt đã trả lời người dùng thì
	// không bản nào lên topic sau đó được gửi.
	state, err := s.session.Load(ctx)
	if err != nil {
		return err
	}
	// Vị trí trong kho khác chỗ lô bắt đầu (kho vừa được khôi phục) thì cũng bỏ lô: coi nó
	// là phần tiếp theo sẽ nhảy qua đoạn ở giữa.
	if state.Pending || !state.Enabled || state.Destination != s.link.destination || !maps.Equal(state.Positions, s.reader.next) {
		s.closeReader() // Lô này chưa được gửi: lần sau đọc lại.
		return nil
	}
	partitions := map[int32][]*kgo.Record{}
	for _, r := range records {
		partitions[r.Partition] = append(partitions[r.Partition], r)
	}
	for _, partition := range slices.Sorted(maps.Keys(partitions)) {
		held, known := state.Positions[partition]
		if !known || partitions[partition][0].Offset < held {
			// Broker trả bản đứng trước vị trí đang giữ: topic đã đổi. openReader quyết định.
			s.closeReader()
			return nil
		}
		if err := s.sendPartition(ctx, state, partition, held, partitions[partition]); err != nil {
			return err
		}
		if s.link == nil || s.reader == nil {
			return nil // Kết nối đứt hoặc đang dừng: phần còn lại đọc lại sau.
		}
	}
	return nil
}

// sendPartition ghi các bản ghi liên tiếp của một partition rồi commit.
//
// Tham số:
//   - state:     cấu hình đọc sau khi lấy lô.
//   - held:      vị trí đang lưu của partition.
//   - records:   các bản ghi theo thứ tự offset, không rỗng.
func (s *sending) sendPartition(ctx context.Context, state State, partition int32, held int64, records []*kgo.Record) error {
	// Dịch vụ dừng giữa lúc ghi: dòng đang ghi còn một phần ba ngân sách, rồi bị cắt.
	defer abortAfter(ctx, s.link.conn.NetConn(), s.options.StopTimeout/3)()

	batch := Batch{Partition: partition, Held: held, From: records[0].Offset, FirstAt: records[0].Timestamp}
	skipped := map[string]int{}
	if gap := batch.From - held; gap > 0 {
		skipped[skippedExpired] = int(gap)
		s.options.Log.ErrorContext(ctx, "topic đã xoá bản tin trước khi gửi được tới SIEM",
			"partition", partition, "from_offset", held, "to_offset", batch.From)
	}
	batch.Next = batch.From
	for _, r := range records {
		if ctx.Err() != nil {
			break // Đang dừng: commit phần đã xử lý.
		}
		if s.link.dead() { // SIEM đã đóng: ghi vào đó vẫn "được" ở máy này rồi mất.
			return s.lost(ctx, fmt.Errorf("SIEM đóng kết nối: %w", s.link.readErr))
		}
		m, err := alertcontract.Decode(r)
		switch {
		case err != nil:
			// Lỗi vĩnh viễn: ghi log, đếm, đi tiếp. Không log nội dung bản tin.
			s.options.Log.WarnContext(ctx, "bỏ qua bản tin cảnh báo sai hợp đồng", "partition", r.Partition, "offset", r.Offset, "err", err)
			skipped[skippedInvalid]++
		case m.Severity < state.MinSeverity:
			skipped[skippedSeverity]++
		default:
			if err := s.link.write(Frame(AlertMessage(m, s.options.Hostname)), s.options.WriteTimeout); err != nil {
				// Không commit gì của lô: cả phần đã ghi cũng có thể chưa tới. Gửi lại mang
				// đúng ID cũ nên SIEM bỏ trùng được.
				return s.lost(ctx, err)
			}
			batch.Written++
			s.metrics.lines.WithLabelValues(streamMain).Inc()
			s.metrics.delay.Observe(s.options.Now().Sub(r.Timestamp).Seconds())
		}
		batch.Next = r.Offset + 1
	}
	if batch.Next == batch.From {
		return nil // Dừng trước khi xử lý được bản nào.
	}
	if s.link.dead() {
		return s.lost(ctx, fmt.Errorf("SIEM đóng kết nối trong lúc ghi: %w", s.link.readErr))
	}
	batch.At = s.options.Now()
	commit, cancel := detach(ctx, s.options.StopTimeout/3) // Dòng đã ghi: dừng dịch vụ không được bỏ việc ghi nhận.
	defer cancel()
	moved, err := s.session.Commit(commit, batch)
	if err != nil {
		return err
	}
	if !moved {
		return errors.New("vị trí trong kho không còn là vị trí đang giữ")
	}
	for reason, count := range skipped { // Đếm sau commit để lô gửi lại không đếm hai lần.
		s.metrics.skipped.WithLabelValues(reason).Add(float64(count))
	}
	if s.reader != nil {
		s.reader.next[partition] = batch.Next
		if batch.Next != records[len(records)-1].Offset+1 {
			s.closeReader() // Dừng giữa lô: phần còn lại phải đọc lại.
			return nil
		}
		call, done := context.WithTimeout(commit, groupTimeout) // Broker treo không được giữ luồng gửi.
		defer done()
		if err := s.reader.commitGroup(call, s.options.Group, partition, batch.Next); err != nil {
			s.options.Log.DebugContext(ctx, "chưa ghi được offset để xem độ trễ", "err", err)
		}
	}
	return nil
}

// detach trả context không bị huỷ cùng ctx mà còn sống thêm tối đa grace sau khi ctx bị
// huỷ, cho việc ghi kho phải xong kể cả khi dịch vụ đang dừng.
func detach(ctx context.Context, grace time.Duration) (context.Context, context.CancelFunc) {
	out, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() {
		timer := time.NewTimer(grace)
		defer timer.Stop()
		select {
		case <-out.Done():
		case <-timer.C:
			cancel()
		}
	})
	return out, func() {
		stop()
		cancel()
	}
}
