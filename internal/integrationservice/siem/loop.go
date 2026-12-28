package siem

// Luồng gửi chính (06.22 mục 6): mỗi bản tin của topic alert thành một dòng syslog tới
// SIEM, đúng thứ tự trên topic, và vị trí chỉ dời sau khi dòng đã ghi lên kết nối.
//
// Syslog không có xác nhận, nên dòng đã ghi chỉ được coi là xong sau một lần đóng sạch
// (mục 6.3). Kết nối gặp bất cứ trục trặc nào thì luồng quên chỗ đang đọc, tính lại từ
// các dòng còn giữ trong kho và gửi lại chúng. Trùng thì SIEM bỏ được theo ID; sót thì
// không ai biết.
//
// Gửi lại bằng tay ở resend.go. Việc theo dõi SIEM hỏng lâu hay sắp mất bản tin ở watch.go,
// và việc đưa cảnh báo hệ thống lên topic ở publish.go (mục 8).

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math/rand/v2"
	"slices"
	"sync"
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
	// StopTimeout là ngân sách của cả việc dừng: ghi nốt dòng đang ghi, commit, đóng sạch
	// và ghi nhận lần đóng, mỗi việc một phần tư. Suy ra từ EDR_SHUTDOWN_TIMEOUT.
	StopTimeout time.Duration
	// ResendRate là trần dòng mỗi giây của một lần gửi lại; 0 lấy 500 (mục 6.4).
	ResendRate int
	// MonitorEvery là nhịp của vòng theo dõi và vòng đưa cảnh báo hệ thống lên topic
	// (mục 8); 0 lấy 10 giây.
	MonitorEvery time.Duration
}

// Loop là luồng gửi chính. Run chạy ở một goroutine; Notify gọi được từ goroutine khác.
type Loop struct {
	store   Store         // Cấu hình, vị trí và dòng đã gửi trong PostgreSQL.
	options LoopOptions   // Broker, hạn chờ, đồng hồ, logger (xem LoopOptions).
	metrics *metrics      // Số đo của mục 13.
	wake    chan struct{} // Đệm một: báo nhiều lần khi luồng đang bận vẫn chỉ cần đọc lại một lần.
	// resendWake như wake, cho goroutine gửi lại: mỗi goroutine một kênh, để bên này không
	// nhận mất lời báo của bên kia.
	resendWake chan struct{}
	alertWake  chan struct{} // Vòng theo dõi báo vừa xếp cảnh báo, để không chờ hết nhịp.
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
		{&options.MonitorEvery, defaultMonitorEvery},
	} {
		if *d.value <= 0 {
			*d.value = d.fallback
		}
	}
	if options.ResendRate <= 0 {
		options.ResendRate = defaultResendRate
	}
	// Client đọc chỉ được dựng khi có việc; dựng thử ở đây để cấu hình sai lộ lúc khởi động.
	check, err := kgo.NewClient(options.Brokers...)
	if err != nil {
		return nil, fmt.Errorf("cấu hình Redpanda của luồng gửi SIEM: %w", err)
	}
	check.Close()
	return &Loop{store: store, options: options, metrics: newMetrics(options.Metrics),
		wake: make(chan struct{}, 1), resendWake: make(chan struct{}, 1), alertWake: make(chan struct{}, 1)}, nil
}

// Notify báo luồng rằng cấu hình hay lần gửi lại vừa đổi. Không chờ.
func (l *Loop) Notify() {
	for _, wake := range []chan struct{}{l.wake, l.resendWake} {
		select {
		case wake <- struct{}{}:
		default: // Đã có một lời báo chưa xử lý.
		}
	}
}

// Run giành khoá gửi rồi gửi tới khi ctx bị huỷ. Bản khác đang giữ khoá, hay kho không
// dùng được, thì chờ và thử lại: cảnh báo vẫn nằm trên topic.
func (l *Loop) Run(ctx context.Context) {
	// Vòng theo dõi và vòng đưa cảnh báo lên topic (mục 8) đứng ngoài khoá gửi: chờ khoá hay
	// kẹt lúc giành khoá cũng phải thấy được, và cảnh báo về chỗ kẹt đó không được chờ chính
	// cái khoá đang kẹt.
	var watch sync.WaitGroup
	watch.Go(func() { l.runMonitor(ctx) })
	watch.Go(func() { l.runAlerts(ctx) })
	defer watch.Wait()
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
func (l *Loop) hold(ctx context.Context, session Session) (err error) {
	// Mọi câu của phiên đi qua graceSession: thiếu nó thì việc dừng dịch vụ đóng luôn kết nối giữ
	// khoá, và lần đóng sạch cuối không ghi được.
	s := &sending{Loop: l, session: graceSession{inner: session, grace: l.options.StopTimeout / 4}, interval: rhythmBase}
	// Đăng ký trước s.stop nên chạy sau nó. Phiên bị bỏ thì không còn kết nối nào, mà lần đóng sạch
	// của s.stop không đổi ô "đang nối": không ghi lại thì suốt lúc chờ phiên sau trang vẫn nói đang
	// gửi, và vòng theo dõi tưởng đợt hỏng đã lui.
	defer func() {
		if err == nil || ctx.Err() != nil { // Đang dừng dịch vụ: không kéo dài ngân sách dừng.
			return
		}
		record, cancel := detach(ctx, l.options.StopTimeout/4)
		defer cancel()
		if unlinkErr := s.session.Unlinked(record, l.options.Now()); unlinkErr != nil {
			// Kho hỏng cũng là lý do hay gặp để bỏ phiên; phiên sau ghi lại ô này lúc giành khoá.
			l.options.Log.WarnContext(ctx, "chưa ghi được phiên gửi SIEM đã mất kết nối", "err", unlinkErr)
		}
	}()
	if err := s.session.Unlinked(ctx, l.options.Now()); err != nil { // Bản vừa giành khoá chưa nối gì.
		return err
	}
	// Gửi lại bằng tay chạy cạnh luồng chính trong lúc giữ khoá (mục 6.4). Phiên bị bỏ thì nó
	// cũng dừng, và được chờ xong trước khi nhả khoá cho bản khác.
	resendCtx, stopResends := context.WithCancel(ctx)
	var resends sync.WaitGroup
	resends.Go(func() { l.runResends(resendCtx) })
	// Kết nối chính đóng cùng lúc với lần gửi lại đang dừng, không đợi nó xong: mỗi bên được tối đa
	// bốn phần của ngân sách dừng, chạy nối đuôi thì tổng vượt ngân sách. Vẫn chờ lần gửi lại xong
	// trước khi trả về, tức trước khi nhả khoá cho bản khác.
	defer func() {
		stopResends()
		s.stop(ctx)
		resends.Wait()
	}()
	for ctx.Err() == nil {
		if err := s.step(ctx); err != nil {
			return err
		}
	}
	return nil
}

// sending là trạng thái trong bộ nhớ của một bản đang giữ khoá. Mất nó chỉ làm gửi lại
// một đoạn: mọi thứ quyết định không mất dòng nằm trong kho.
type sending struct {
	*Loop
	session Session

	link   *link   // nil khi chưa nối.
	reader *reader // nil khi phải dựng lại client đọc ở cursor.next.
	cursor *cursor // nil khi phải tính lại chỗ đọc từ kho (mục 6.2, "chỗ bắt đầu").

	destination string    // Đích của lần nối gần nhất; đổi thì nối ngay, không chờ giãn.
	failures    int       // Số lần nối hỏng hoặc đứt liên tiếp, quyết định độ giãn.
	retryAt     time.Time // Chưa tới giờ này thì chưa nối lại.

	interval time.Duration // Nhịp đóng sạch đang dùng (mục 6.3).
	// stubborn: SIEM vừa không đóng theo, nên chưa đóng theo nhịp cho tới khi ghi qua
	// cursor.target, để phiên nào cũng tới được bản tin mới.
	stubborn bool

	admin     *kgo.Client // Client chỉ để hỏi ID, đầu và cuối topic; nil khi chưa cần.
	checked   bool        // Đã kiểm được topic kể từ lần quên chỗ đọc gần nhất.
	checkedAt time.Time   // Lần kiểm gần nhất; zero thì kiểm ngay.
	seen      Head        // Kết quả lần kiểm khớp gần nhất: topic bị tạo lại thì cho biết topic cũ dài tới đâu.
}

// cursor là chỗ đọc của một chuỗi kết nối, tách khỏi client Kafka: client dựng lại được ở
// next mà không gửi lại gì. Chuỗi còn khi các kết nối nối tiếp nhau bằng lần đóng sạch.
type cursor struct {
	topicID [16]byte
	held    map[int32]int64 // next_offset mà kho đang giữ; lệch đi là kho vừa bị đổi từ ngoài.
	target  map[int32]int64 // next_offset lúc mở chuỗi: mọi thứ trước đó là phần gửi lại.
	next    map[int32]int64 // Offset sẽ đọc kế tiếp; nhỏ hơn held khi đang gửi lại.
}

// newCursor tính chỗ bắt đầu (mục 6.2): offset nhỏ nhất còn phải gửi lại, không có thì
// next_offset. partitions là các partition topic đang có.
func newCursor(state State, window Window, partitions map[int32]int64) *cursor {
	c := &cursor{topicID: state.TopicID, held: maps.Clone(state.Positions), target: maps.Clone(state.Positions), next: map[int32]int64{}}
	for partition, next := range state.Positions {
		if _, exists := partitions[partition]; !exists {
			continue // Dòng vị trí thừa của một topic cũ nhiều partition hơn.
		}
		if sent, ok := window.Partitions[partition]; ok {
			next = min(next, sent.Oldest)
		}
		c.next[partition] = next
	}
	return c
}

// passed cho biết đã ghi qua mọi chỗ mà lúc mở chuỗi còn chưa tới.
func (c *cursor) passed() bool {
	for partition, next := range c.next {
		if next < c.target[partition] {
			return false
		}
	}
	return true
}

// closeReader bỏ client đọc; lần đọc kế tiếp dựng lại ở cursor.next.
func (s *sending) closeReader() {
	if s.reader != nil {
		s.reader.client.Close()
		s.reader = nil
	}
}

// forget bỏ cả chỗ đọc: lần sau tính lại từ kho, tức gửi lại phần chưa được xác nhận.
func (s *sending) forget() {
	s.closeReader()
	s.cursor = nil
	s.checked, s.checkedAt = false, time.Time{}
}

// recheck bỏ client đọc và cho kiểm topic ngay: broker trả thứ không khớp chỗ đang đọc.
func (s *sending) recheck() {
	s.closeReader()
	s.checkedAt = time.Time{}
}

// stop đóng sạch kết nối và bỏ các client khi phiên kết thúc.
func (s *sending) stop(ctx context.Context) {
	if err := s.closeLink(ctx); err != nil {
		// Dòng vẫn chưa được đánh dấu xác nhận, nên lần chạy sau gửi lại chúng.
		s.options.Log.WarnContext(ctx, "chưa ghi được lần đóng kết nối tới SIEM", "err", err)
	}
	s.closeReader()
	if s.admin != nil {
		s.admin.Close()
		s.admin = nil
	}
}

// step làm một việc: áp lần bật hay tắt, đóng sạch theo nhịp, kiểm topic, nối, hoặc đọc
// và gửi một lô. Trả lỗi khi kho không dùng được: phiên phải bỏ.
func (s *sending) step(ctx context.Context) error {
	state, err := s.session.Load(ctx)
	if err != nil {
		return err
	}
	switch {
	case state.Pending:
		// Tắt, hoặc một lần bật mới: đóng sạch kết nối của lần trước rồi mới đổi kho.
		var stop Stop
		if state.Active { // Lần áp này có việc tắt: hỏi giờ của phần chưa đọc, để hiện đúng khoảng.
			stop.Since = s.firstUnread(ctx, state)
		}
		if stop.Clean, err = s.restart(ctx); err != nil {
			return err
		}
		// Hỏi không được thì để nil: việc áp không chờ broker, khoảng thay thế (nếu cần) bắt
		// đầu từ 0 và "Gửi lại" theo giờ vẫn dùng được.
		if head, err := s.head(ctx); err == nil {
			stop.Starts = head.Starts
		} else if ctx.Err() == nil {
			s.options.Log.WarnContext(ctx, "chưa hỏi được đầu topic lúc áp bật, tắt", "err", err)
		}
		return s.session.Apply(ctx, s.options.Now(), stop)
	case !state.Enabled:
		if _, err := s.restart(ctx); err != nil {
			return err
		}
		return s.idle(ctx, s.options.Reload)
	}
	if state.Destination != s.destination {
		// Đích hay chứng chỉ đổi: đóng kết nối cũ rồi nối đích mới ngay. Vị trí giữ nguyên
		// nên phần đang chờ sang đích mới.
		if s.link != nil {
			if err := s.closeLink(ctx); err != nil {
				return err
			}
			// Trang không được nói "đang gửi" trong lúc chưa nối được đích mới.
			if err := s.session.Unlinked(ctx, s.options.Now()); err != nil {
				return err
			}
		}
		s.destination, s.failures, s.retryAt = state.Destination, 0, time.Time{}
		s.interval, s.stubborn = rhythmBase, false
	}
	if s.cursor != nil && (s.cursor.topicID != state.TopicID || !maps.Equal(s.cursor.held, state.Positions)) {
		s.forget() // Kho đổi từ ngoài (khôi phục bản cũ): tính lại chỗ đọc.
	}
	if s.link != nil && s.link.dead() {
		return s.lost(ctx, fmt.Errorf("SIEM đóng kết nối: %w", s.link.cause()))
	}
	if s.rotationDue() {
		return s.closeLink(ctx) // Vòng sau nối lại ngay.
	}
	if s.checkedAt.IsZero() || s.options.Now().Sub(s.checkedAt) >= s.options.Reload {
		changed, err := s.check(ctx, state)
		if err != nil || changed {
			return err // changed: đọc lại cấu hình và vị trí ở vòng sau.
		}
	}
	if s.link == nil {
		if wait := s.retryAt.Sub(s.options.Now()); wait > 0 {
			return s.idle(ctx, min(wait, s.options.Reload))
		}
		return s.connect(ctx, state)
	}
	if s.cursor == nil {
		if !s.checked { // Chưa biết topic còn khớp kho thì chưa đọc.
			return s.idle(ctx, s.options.RetryMin)
		}
		window, err := s.session.Window(ctx)
		if err != nil {
			return err
		}
		s.cursor = newCursor(state, window, s.seen.Ends)
	}
	records, err := s.read(ctx)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return s.session.Heartbeat(ctx, s.options.Now())
	}
	return s.send(ctx, records)
}

// restart đóng kết nối và quên mọi thứ của lần bật trước, để lần sau bắt đầu lại từ đầu.
//
// clean=true khi có một kết nối đang sống, nó đóng sạch và chuỗi đã gửi lại hết phần phải
// gửi lại: lúc đó dòng chưa được xác nhận trong kho là toàn bộ phần SIEM có thể thiếu.
func (s *sending) restart(ctx context.Context) (clean bool, err error) {
	replayed := s.link != nil && !s.link.dead() && s.cursor != nil && s.cursor.passed()
	if err := s.closeLink(ctx); err != nil {
		return false, err
	}
	clean = replayed && s.cursor != nil // Đóng không sạch thì closeLink đã quên cursor.
	s.forget()
	s.failures, s.retryAt, s.interval, s.stubborn = 0, time.Time{}, rhythmBase, false
	return clean, nil
}

// peekTimeout là hạn của việc xem giờ bản chưa đọc lúc tắt. Ngắn: nó chỉ để hiện, không
// được làm việc tắt chờ một Redpanda đang hỏng.
const peekTimeout = 2 * time.Second

// firstUnread trả giờ trên topic của bản cũ nhất mà luồng chưa đọc tới (từ vị trí đã lưu),
// để khoảng chưa gửi hiện đúng điểm đầu khi SIEM bị tắt giữa lúc đang tồn. Trả zero khi
// không có bản nào hoặc không đọc được trong peekTimeout: khoảng khi đó lấy giờ tắt, và
// vẫn đúng theo offset.
func (s *sending) firstUnread(ctx context.Context, state State) time.Time {
	call, cancel := context.WithTimeout(ctx, peekTimeout)
	defer cancel()
	client, err := kgo.NewClient(s.options.Brokers...)
	if err != nil {
		return time.Time{}
	}
	defer client.Close()
	head, err := ReadHead(call, client, s.options.Topic)
	if err != nil || head.TopicID != state.TopicID {
		return time.Time{}
	}
	next := map[int32]int64{} // Chỉ partition còn bản chưa đọc; partition khác đọc sẽ chỉ chờ hết hạn.
	for partition, offset := range state.Positions {
		if offset >= head.Starts[partition] && offset < head.Ends[partition] {
			next[partition] = offset
		}
	}
	if len(next) == 0 {
		return time.Time{}
	}
	opened, err := openReader(s.options.Brokers, s.options.Topic, state.TopicID, next)
	if err != nil {
		return time.Time{}
	}
	defer opened.client.Close()
	var first time.Time
	seen := map[int32]bool{} // Partition đã thấy bản đầu của nó.
	for len(seen) < len(next) && call.Err() == nil {
		for _, r := range opened.client.PollRecords(call, len(next)*batchSize).Records() {
			if seen[r.Partition] {
				continue
			}
			seen[r.Partition] = true
			if first.IsZero() || r.Timestamp.Before(first) {
				first = r.Timestamp
			}
		}
	}
	return first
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

// head hỏi topic bằng client riêng của luồng chính.
func (s *sending) head(ctx context.Context) (Head, error) { return s.askHead(ctx, &s.admin) }

// askHead hỏi topic bằng client của bên gọi, dựng nó khi *admin là nil. Lỗi thì bỏ client,
// để lần sau không dùng lại metadata cũ.
func (l *Loop) askHead(ctx context.Context, admin **kgo.Client) (Head, error) {
	if *admin == nil {
		client, err := kgo.NewClient(l.options.Brokers...)
		if err != nil {
			return Head{}, fmt.Errorf("dựng client hỏi topic: %w", err)
		}
		*admin = client
	}
	call, cancel := context.WithTimeout(ctx, l.options.Reload+l.options.RetryMax) // Broker treo không giữ goroutine gọi.
	defer cancel()
	head, err := ReadHead(call, *admin, l.options.Topic)
	if err != nil {
		(*admin).Close()
		*admin = nil
		return Head{}, err
	}
	return head, nil
}

// check hỏi topic và đặt lại vị trí khi kho không còn khớp (mục 6.2). Chạy cả khi chưa
// nối được SIEM, để khoảng mất được ghi ngay lúc topic xoá.
//
// Trả changed=true khi vừa đổi kho hoặc kết nối: vòng này dừng ở đây. Không hỏi được
// broker không phải lỗi của phiên.
func (s *sending) check(ctx context.Context, state State) (changed bool, err error) {
	head, err := s.head(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.options.Log.WarnContext(ctx, "chưa kiểm được topic cảnh báo", "err", err)
		}
		if s.checked {
			s.checkedAt = s.options.Now() // Đã từng kiểm được: thử lại ở nhịp sau.
		}
		return false, nil
	}
	window, err := s.session.Window(ctx)
	if err != nil {
		return false, err
	}
	var reading map[int32]int64
	if s.cursor != nil {
		reading = s.cursor.next
	}
	reset, needed := planReset(state, head, window, reading, s.seen, s.options.Now())
	if !needed {
		s.seen, s.checked, s.checkedAt = head, true, s.options.Now()
		return false, nil
	}
	if s.link != nil {
		// Đóng sạch trước: dòng đã ghi trên kết nối này mà SIEM xác nhận được thì không bị
		// coi là mất. Vòng sau kiểm lại với kho đã cập nhật.
		s.checkedAt = time.Time{}
		return true, s.closeLink(ctx)
	}
	s.forget()
	if err := s.session.Reset(ctx, s.options.Now(), reset); err != nil {
		return false, err
	}
	s.seen = head
	if reset.Expired > 0 {
		s.metrics.skipped.WithLabelValues(skippedExpired).Add(float64(reset.Expired))
	}
	level := slog.LevelInfo
	attrs := []any{"reason", reset.Reason, "positions", reset.Positions}
	if reset.Gap != nil {
		level = slog.LevelError // Có bản tin không tới SIEM và không gửi lại được.
		attrs = append(attrs, "lost_from", reset.Gap.From, "lost_to", reset.Gap.To)
	}
	s.options.Log.Log(ctx, level, "đặt lại vị trí gửi SIEM theo topic", attrs...)
	return true, nil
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
			s.options.Log.DebugContext(ctx, "đã nối tới SIEM")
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
	// SIEM có thể vừa chết ngay sau lần đóng sạch, mang theo phần còn trong bộ nhớ của nó:
	// nối lại được thì gửi lại cả cửa sổ của Q15.
	s.forget()
	s.backoff()
	return s.session.Disconnected(ctx, s.options.Now(), code)
}

// lost bỏ một kết nối đã đứt, giãn nối lại và chỉnh nhịp. cause chỉ để ghi log. Trả lỗi
// khi không ghi được tình trạng.
func (s *sending) lost(ctx context.Context, cause error) error {
	age := s.options.Now().Sub(s.link.openedAt)
	s.link.drop()
	s.link = nil
	s.metrics.connected.Set(0)
	s.interval, s.stubborn = afterBreak(age), false
	s.broken(ctx, age, contract.CodeConnectionLost, "mất kết nối tới SIEM", cause)
	return s.session.Disconnected(ctx, s.options.Now(), contract.CodeConnectionLost)
}

// broken là phần chung của mọi kiểu đứt: quên chỗ đọc để gửi lại, giãn và đếm.
func (s *sending) broken(ctx context.Context, age time.Duration, code, message string, cause error) {
	s.forget()
	if age >= s.options.StableAfter {
		s.failures = 0 // Kết nối sống đủ lâu: đây là một sự cố mới.
	}
	s.backoff()
	s.metrics.failures.WithLabelValues(code).Inc()
	s.options.Log.WarnContext(ctx, message, "error_code", code, "err", cause)
}

// backoff đặt giờ được nối lại: RetryMin gấp đôi theo số lần hỏng, tối đa RetryMax, rồi
// xê dịch ngẫu nhiên trong nửa trên để nhiều bản cài không dội cùng lúc vào một SIEM.
func (s *sending) backoff() {
	delay := backoffDelay(s.failures, s.options.RetryMin, s.options.RetryMax)
	s.failures++
	delay = delay/2 + rand.N(delay/2+1) // #nosec G404 -- xê dịch thời gian chờ, không phải bí mật.
	s.retryAt = s.options.Now().Add(delay)
}

// rotationDue cho biết đã tới lúc đóng sạch theo nhịp.
func (s *sending) rotationDue() bool {
	if s.link == nil || s.options.Now().Sub(s.link.openedAt) < s.interval {
		return false
	}
	return !s.stubborn || s.cursor != nil && s.cursor.passed()
}

// closeLink đóng sạch kết nối đang có, chờ tối đa CloseTimeout; dịch vụ đang dừng thì
// chỉ một phần tư ngân sách. Đóng sạch được thì xác nhận các dòng đã ghi và chỉnh nhịp.
// Không sạch thì quên chỗ đọc để gửi lại, ghi mã và giãn.
//
// Trả lỗi chỉ khi kho không ghi được.
func (s *sending) closeLink(ctx context.Context) error {
	if s.link == nil {
		return nil
	}
	quarter := s.options.StopTimeout / 4
	age := s.options.Now().Sub(s.link.openedAt)
	err := s.link.close(ctx, s.options.CloseTimeout, quarter)
	s.link = nil
	s.metrics.connected.Set(0)
	record, cancel := detach(ctx, quarter) // Đã đóng rồi: dừng dịch vụ không được bỏ việc ghi nhận.
	defer cancel()
	if err == nil {
		s.interval, s.stubborn, s.failures, s.retryAt = afterCleanClose(s.interval), false, 0, time.Time{}
		if s.cursor == nil {
			return nil // Không biết đã ghi tới đâu: để dòng lại, lần sau gửi trùng.
		}
		return s.session.Confirm(record, s.options.Now(), s.cursor.next, replayWindow)
	}
	code := outbound.Code(err)
	if code == contract.CodePeerNotClosing {
		s.interval, s.stubborn = afterNotClosing(s.interval), true
	} else {
		s.interval, s.stubborn = afterBreak(age), false
	}
	s.broken(ctx, age, code, "đóng kết nối tới SIEM không sạch", err)
	return s.session.Disconnected(record, s.options.Now(), code)
}

// read lấy một lô từ cursor.next, chờ tối đa Reload hay tới nhịp đóng sạch. Lời báo đổi
// cấu hình hay kết nối đứt làm nó trả về sớm. Redpanda không tới được thì trả lô rỗng:
// kết nối SIEM giữ nguyên (mục 12).
func (s *sending) read(ctx context.Context) ([]*kgo.Record, error) {
	if s.reader == nil {
		opened, err := openReader(s.options.Brokers, s.options.Topic, s.cursor.topicID, s.cursor.next)
		if err != nil {
			s.options.Log.WarnContext(ctx, "chưa đọc được topic cảnh báo", "err", err)
			return nil, s.idle(ctx, s.options.RetryMin)
		}
		s.reader = opened
	}

	wait := s.options.Reload
	if !s.stubborn || s.cursor.passed() { // Không ngủ quá lúc phải đóng sạch.
		due := s.link.openedAt.Add(s.interval).Sub(s.options.Now())
		wait = min(wait, max(due, 10*time.Millisecond))
	}
	poll, cancel := context.WithTimeout(ctx, wait)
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
		// Offset ngoài log, mất dữ liệu hay ID topic lạ: bỏ cả lô, kiểm topic rồi dựng lại
		// client. Chờ một nhịp để lỗi lặp không thành vòng quay không nghỉ.
		s.recheck()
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
	// Vị trí trong kho khác chỗ chuỗi đang giữ (kho vừa được khôi phục) thì cũng bỏ lô:
	// coi nó là phần tiếp theo sẽ nhảy qua đoạn ở giữa.
	if state.Pending || !state.Enabled || state.Destination != s.link.destination ||
		state.TopicID != s.cursor.topicID || !maps.Equal(state.Positions, s.cursor.held) {
		s.closeReader() // Lô này chưa được gửi: lần sau đọc lại.
		return nil
	}
	partitions := map[int32][]*kgo.Record{}
	for _, r := range records {
		partitions[r.Partition] = append(partitions[r.Partition], r)
	}
	for _, partition := range slices.Sorted(maps.Keys(partitions)) {
		next, known := s.cursor.next[partition]
		first := partitions[partition][0].Offset
		switch {
		case !known || first < next:
			// Broker trả bản đứng trước chỗ đang đọc: topic đã ngắn lại hoặc bị tạo lại.
			s.recheck()
			return nil
		case first > next:
			// Bản đầu tiên đứng sau chỗ cần đọc: đoạn ở giữa đã bị topic xoá, hoặc chỉ là chỗ trống
			// bình thường của log. Hỏi topic trước khi nhận, vì nhận nhầm là nhảy qua bản tin.
			head, err := s.head(ctx)
			if err != nil || head.TopicID != s.cursor.topicID || head.Starts[partition] > next {
				s.recheck()
				return nil
			}
			// Chỗ trống giữa log (bản ghi điều khiển của giao dịch): không mất bản tin nào.
		}
		if err := s.sendPartition(ctx, state, partition, partitions[partition]); err != nil {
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
//   - partition: partition của các bản ghi.
//   - records:   các bản ghi theo thứ tự offset, không rỗng.
func (s *sending) sendPartition(ctx context.Context, state State, partition int32, records []*kgo.Record) error {
	quarter := s.options.StopTimeout / 4
	// Dịch vụ dừng giữa lúc ghi: dòng đang ghi còn một phần tư ngân sách, rồi bị cắt.
	defer abortAfter(ctx, s.link.conn.NetConn(), quarter)()

	held := s.cursor.held[partition] // Bản từ offset này trở đi mới được ghi lần đầu.
	batch := Batch{Partition: partition, Held: held, From: records[0].Offset, FirstAt: records[0].Timestamp}
	skipped := map[string]int{}
	batch.Next = batch.From
	for _, r := range records {
		if ctx.Err() != nil {
			break // Đang dừng: commit phần đã xử lý.
		}
		if s.link.dead() { // SIEM đã đóng: ghi vào đó vẫn "được" ở máy này rồi mất.
			return s.lost(ctx, fmt.Errorf("SIEM đóng kết nối: %w", s.link.cause()))
		}
		m, err := alertcontract.Decode(r)
		switch {
		case err != nil:
			if r.Offset >= held { // Bản gửi lại đã được đếm ở lần đầu.
				// Lỗi vĩnh viễn: ghi log, đếm, đi tiếp. Không log nội dung bản tin.
				s.options.Log.WarnContext(ctx, "bỏ qua bản tin cảnh báo sai hợp đồng", "partition", r.Partition, "offset", r.Offset, "err", err)
				skipped[skippedInvalid]++
			}
		case m.Severity < state.MinSeverity:
			if r.Offset >= held {
				skipped[skippedSeverity]++
			}
		default:
			if err := s.link.write(Frame(AlertMessage(m, s.options.Hostname)), s.options.WriteTimeout); err != nil {
				// Không commit gì của lô: cả phần đã ghi cũng có thể chưa tới. Gửi lại mang
				// đúng ID cũ nên SIEM bỏ trùng được.
				return s.lost(ctx, err)
			}
			batch.Written++
			s.metrics.lines.WithLabelValues(streamMain).Inc()
			if r.Offset >= held {
				s.metrics.delay.Observe(s.options.Now().Sub(r.Timestamp).Seconds())
			}
		}
		batch.Next = r.Offset + 1
	}
	if batch.Next == batch.From {
		return nil // Dừng trước khi xử lý được bản nào.
	}
	if s.link.dead() {
		return s.lost(ctx, fmt.Errorf("SIEM đóng kết nối trong lúc ghi: %w", s.link.cause()))
	}
	batch.At = s.options.Now()
	commit, cancel := detach(ctx, quarter) // Dòng đã ghi: dừng dịch vụ không được bỏ việc ghi nhận.
	defer cancel()
	moved, err := s.session.Commit(commit, batch)
	if err != nil || !moved {
		// Không biết kho đang giữ gì: quên chỗ đọc, để lần đóng kết nối sắp tới không xác
		// nhận dòng nào theo một vị trí đã cũ.
		s.forget()
		if err != nil {
			return err
		}
		return errors.New("vị trí trong kho không còn là vị trí đang giữ")
	}
	for reason, count := range skipped { // Đếm sau commit để lô gửi lại không đếm hai lần.
		s.metrics.skipped.WithLabelValues(reason).Add(float64(count))
	}
	s.cursor.held[partition] = max(held, batch.Next) // Đúng như câu GREATEST của kho.
	s.cursor.next[partition] = batch.Next
	if batch.Next != records[len(records)-1].Offset+1 {
		s.closeReader() // Dừng giữa lô: phần còn lại phải đọc lại.
		return nil
	}
	call, done := context.WithTimeout(commit, groupTimeout) // Broker treo không được giữ luồng gửi.
	defer done()
	if err := s.reader.commitGroup(call, s.options.Group, partition, s.cursor.held[partition]); err != nil {
		s.options.Log.DebugContext(ctx, "chưa ghi được offset để xem độ trễ", "err", err)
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
