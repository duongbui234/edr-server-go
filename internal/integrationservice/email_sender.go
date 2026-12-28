package integrationservice

// Luồng gửi email (LLD 06.22 mục 22.2 tới 22.5). Mỗi lúc chỉ một bản Integration Service
// gửi, nhờ khoá tư vấn trên kết nối riêng; trong bản đó bốn worker, mỗi worker tự giành một
// cặp (quy tắc, người nhận), nói chuyện với máy chủ thư rồi ghi kết quả. Không giao dịch nào
// mở trong lúc nói chuyện với máy chủ thư. Luồng này tách hẳn luồng SIEM.

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/integrationservice/email"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
)

// Hằng của mục 22 và 28. EmailSenderOptions bỏ trống thì lấy các giá trị này.
const (
	emailWorkers       = 4                // Ba worker ưu tiên cặp chưa hỏng, một ưu tiên cặp đang thử lại.
	emailPoll          = time.Second      // Worker rảnh hỏi việc.
	emailPing          = 5 * time.Second  // Hỏi kết nối giữ khoá, và cũng là hạn của câu hỏi.
	emailRecover       = 10 * time.Second // Nhả lượt bỏ dở.
	emailSweep         = 10 * time.Second // Quét hạn.
	emailPurge         = time.Hour        // Dọn lịch sử quá hạn lưu.
	emailStoreRest     = 5 * time.Minute  // Cặp kho từ chối ghi nghỉ từng này.
	emailStopTimeout   = 10 * time.Second // Ngân sách dừng khi bên gọi không đặt.
	emailWriteTimeout  = 5 * time.Second  // Hạn của một lần ghi kết quả khi phiên gửi còn sống (writeContext).
	emailWriteRetryMin = time.Second      // Giãn đầu của việc ghi lại kết quả, gấp đôi sau mỗi lần.
	emailWriteRetryCap = 30               // Trần của giãn đó, tính bằng số lần giãn đầu (30 giây).
	emailWriteAttempts = 15               // Số lần ghi một kết quả trước khi bỏ, cộng chừng 5 phút chờ.
)

// emailRetention là hạn lưu của lịch sử gửi, tính từ lúc dòng kết thúc (Q14, mục 22.5).
const emailRetention = 30 * 24 * time.Hour

// emailZone là múi giờ của giờ ghi trong thư khi bên gọi không đặt (Đ29).
const emailZone = "Asia/Ho_Chi_Minh"

// errEmailAttemptGone báo rằng phiên khác đã dọn lượt này trước dấu chấm.
var errEmailAttemptGone = errors.New("lượt gửi đã bị dọn")

// EmailSenderOptions là tuỳ chọn của luồng gửi. Khoảng thời gian bằng 0 lấy hằng ở trên hay
// hạn của mục 21.1; test đặt giá trị ngắn.
type EmailSenderOptions struct {
	Log      *slog.Logger     // Không bao giờ ghi địa chỉ người nhận hay nội dung thư.
	Now      func() time.Time // Đồng hồ: mọi phép xét hạn, giãn thử lại và giờ trong thư.
	Policy   outbound.Policy  // Địa chỉ nào được nối ra ngoài, chung với SIEM và gửi thử.
	Resolver *net.Resolver    // Phân giải tên máy chủ thư; nil là của hệ thống.
	// SecretKeyDir là thư mục tệp khoá, để mở mật khẩu SMTP ngay trước khi nối.
	SecretKeyDir string
	// ConsoleOrigin là EDR_API_GATEWAY_ORIGIN: tên EHLO, Message-ID và gốc liên kết.
	ConsoleOrigin string
	Location      *time.Location        // Múi giờ của giờ ghi trong thư; nil là Asia/Ho_Chi_Minh.
	Metrics       prometheus.Registerer // Nơi đăng ký số đo edr_integration_email_*.

	Poll    time.Duration // Nhịp hỏi việc của worker rảnh.
	Ping    time.Duration // Nhịp hỏi kết nối giữ khoá.
	Recover time.Duration // Nhịp nhả lượt bỏ dở, và nhịp thử giành khoá khi bản khác đang giữ.
	Sweep   time.Duration // Nhịp quét hạn và cập nhật số chờ.
	Purge   time.Duration // Nhịp dọn lịch sử quá 30 ngày; lượt đầu chạy ngay lúc khởi động.
	// WriteRetry là giãn đầu của việc ghi lại kết quả; trần là 30 lần số này.
	WriteRetry time.Duration
	// StopTimeout là ngân sách của việc dừng: lượt đang gửi được ba phần tư, phần còn lại
	// để ghi kết quả. Suy ra từ EDR_SHUTDOWN_TIMEOUT.
	StopTimeout    time.Duration
	SessionTimeout time.Duration // Từ lúc nối tới lúc ghi xong dấu chấm; 0 là 2 phút.
	ReplyTimeout   time.Duration // Chờ trả lời sau dấu chấm; 0 là 10 phút.
}

// EmailSender là luồng gửi email. Run chạy ở một goroutine; Wake và Queued gọi được từ
// goroutine khác.
type EmailSender struct {
	options EmailSenderOptions // Đã điền giá trị mặc định.
	queue   *emailQueue        // Hàng chờ trong PostgreSQL.
	store   *Store             // Số liệu hàng chờ, dùng chung với trang Tích hợp.
	dialer  *outbound.Dialer   // Đường nối ra ngoài, giữ chính sách địa chỉ.
	metrics *emailMetrics      // Số đo của mục 28.
	// wake đánh thức từng worker; mỗi worker một kênh đệm một, để một lời báo tới cả bốn.
	wake [emailWorkers]chan struct{}

	mu sync.Mutex // Bảo vệ held và resting.
	// held là send_id của các lượt worker đang giữ: bước nhả lượt không đụng chúng.
	held map[uuid.UUID]bool
	// resting là các cặp kho vừa từ chối ghi, kèm giờ được thử lại.
	resting map[string]time.Time
}

// NewEmailSender dựng luồng gửi trên db (pool của role runtime) và đăng ký số đo.
func NewEmailSender(db *sql.DB, options EmailSenderOptions) *EmailSender {
	for _, d := range []struct {
		value    *time.Duration
		fallback time.Duration
	}{
		{&options.Poll, emailPoll},
		{&options.Ping, emailPing},
		{&options.Recover, emailRecover},
		{&options.Sweep, emailSweep},
		{&options.Purge, emailPurge},
		{&options.WriteRetry, emailWriteRetryMin},
		{&options.StopTimeout, emailStopTimeout},
	} {
		if *d.value <= 0 {
			*d.value = d.fallback
		}
	}
	if options.Location == nil {
		// Tên hằng, và chương trình nhúng time/tzdata, nên lỗi chỉ là lỗi lập trình.
		zone, err := time.LoadLocation(emailZone)
		if err != nil {
			zone = time.FixedZone(emailZone, 7*60*60)
		}
		options.Location = zone
	}
	dialer := outbound.NewDialer(options.Policy) // Cùng luật chặn địa chỉ với mọi kết nối ra ngoài.
	dialer.Resolver = options.Resolver
	s := &EmailSender{
		options: options,                          // Đã đủ mặc định.
		queue:   &emailQueue{db: db},              // Kho của hàng chờ.
		store:   &Store{db: db},                   // Chỉ đọc số đếm; không ghi kiểm toán.
		dialer:  dialer,                           // Đã gắn chính sách.
		metrics: newEmailMetrics(options.Metrics), // Đăng ký số đo.
		held:    map[uuid.UUID]bool{},             // Chưa lượt nào.
		resting: map[string]time.Time{},           // Chưa cặp nào nghỉ.
	}
	for i := range s.wake {
		s.wake[i] = make(chan struct{}, 1)
	}
	return s
}

// Wake báo các worker rảnh rằng vừa có việc mới. Không chờ.
func (s *EmailSender) Wake() {
	for _, wake := range s.wake {
		select {
		case wake <- struct{}{}:
		default: // Đã có một lời báo chưa xử lý.
		}
	}
}

// Queued báo rằng một lô vừa được nhận: đếm các mục đóng ngay lúc nhận rồi đánh thức worker.
func (s *EmailSender) Queued(closed map[string]int) {
	s.metrics.finished(closed)
	s.Wake()
}

// Run quét hạn, dọn lịch sử và gửi thư tới khi ctx bị huỷ, rồi chờ lượt đang gửi trong ngân
// sách dừng. Quét hạn và dọn chạy ở mọi bản, kể cả khi SMTP đang tắt; gửi chỉ chạy ở bản giữ
// khoá. Lỗi kho hay máy chủ thư chỉ làm chậm, không làm Run trả về.
func (s *EmailSender) Run(ctx context.Context) {
	var loops sync.WaitGroup
	loops.Go(func() { s.sweepLoop(ctx) })
	// Goroutine riêng: lần dọn chậm hay đang chờ khoá không giữ việc gửi và việc quét hạn.
	loops.Go(func() { s.purgeLoop(ctx) })
	defer loops.Wait()
	for ctx.Err() == nil {
		conn, held, err := s.queue.acquire(ctx)
		switch {
		case err != nil:
			if ctx.Err() == nil {
				s.options.Log.WarnContext(ctx, "chưa giành được khoá gửi email", storeErrorAttrs(err)...)
			}
		case held:
			lost := s.hold(ctx, conn)
			discard(conn) // Đóng hẳn kết nối: khoá tư vấn nhả theo.
			if lost && ctx.Err() == nil {
				s.metrics.restarts.Inc()
			}
		}
		// Bản khác đang giữ, hay vừa mất khoá: chờ một nhịp rồi thử lại.
		sleep(ctx, s.options.Recover)
	}
}

// sleep chờ d, hay ít hơn khi ctx bị huỷ.
func sleep(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// hold chạy bốn worker trong khi còn giữ khoá, và trông kết nối giữ khoá. Trả true khi mất
// khoá hay chưa bắt đầu được, false khi dịch vụ đang dừng.
func (s *EmailSender) hold(ctx context.Context, conn *sql.Conn) (lost bool) {
	// Ngữ cảnh của phiên gửi: đóng mọi kết nối SMTP khi mất khoá. Không theo ctx ngay, để
	// lượt đang gửi được làm xong khi dịch vụ dừng.
	session, endSession := context.WithCancel(context.WithoutCancel(ctx))
	defer endSession()
	stopDeadline := context.AfterFunc(ctx, func() {
		sleep(session, s.options.StopTimeout*3/4) // Phần còn lại của ngân sách để ghi kết quả.
		endSession()
	})
	defer stopDeadline()

	// Vừa giành khoá: mọi lượt còn trong kho đều của phiên trước.
	if err := s.release(ctx, conn, true); err != nil {
		if ctx.Err() == nil {
			s.options.Log.WarnContext(ctx, "chưa nhả được lượt gửi email của phiên trước", storeErrorAttrs(err)...)
		}
		return true
	}
	claiming, stopClaiming := context.WithCancel(ctx)
	defer stopClaiming()
	var workers sync.WaitGroup
	for i := range emailWorkers {
		workers.Go(func() { s.work(claiming, session, i) })
	}
	ping := time.NewTicker(s.options.Ping)
	defer ping.Stop()
	recovery := time.NewTicker(s.options.Recover)
	defer recovery.Stop()
	for !lost && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-ping.C:
			call, cancel := context.WithTimeout(ctx, emailPing)
			_, err := conn.ExecContext(call, "SELECT 1")
			cancel()
			if err != nil && ctx.Err() == nil {
				s.options.Log.WarnContext(ctx, "mất kết nối giữ khoá gửi email, bỏ phiên gửi", storeErrorAttrs(err)...)
				lost = true
			}
		case <-recovery.C:
			// Lỗi ở đây không kết luận mất khoá: việc đó của câu hỏi ở trên.
			if err := s.release(ctx, conn, false); err != nil && ctx.Err() == nil {
				s.options.Log.WarnContext(ctx, "chưa nhả được lượt gửi email bỏ dở", storeErrorAttrs(err)...)
			}
		}
	}
	stopClaiming()
	if lost {
		endSession() // Bản khác sắp gửi: đóng mọi kết nối SMTP ngay.
	}
	workers.Wait()
	return lost
}

// release trả về rảnh mọi cặp mang lượt không worker nào giữ. Mỗi cặp một giao dịch, nên
// dòng kho từ chối ghi không chặn việc nhả cặp khác.
func (s *EmailSender) release(ctx context.Context, conn *sql.Conn, all bool) error {
	// Đọc tập đang giữ TRƯỚC câu tìm; lượt giành sau đó được tha nhờ mốc 30 giây.
	s.mu.Lock()
	held := make([]uuid.UUID, 0, len(s.held))
	for id := range s.held {
		held = append(held, id)
	}
	s.mu.Unlock()
	stuck, err := s.queue.stuckPairs(ctx, conn, held, all, s.options.Now())
	if err != nil {
		return err
	}
	var failed error
	for _, p := range stuck {
		if err := s.queue.recoverPair(ctx, conn, p); err != nil {
			if !storeTransient(err) {
				s.metrics.storeRejected.Inc()
				s.options.Log.ErrorContext(ctx, "kho từ chối nhả một cặp gửi email",
					append(storeErrorAttrs(err), "rule_id", p.key.rule.String())...)
				continue
			}
			failed = cmp.Or(failed, err)
		}
	}
	return failed
}

// work là một worker: giành và gửi tới khi claiming bị huỷ. session là ngữ cảnh của việc gửi
// đang dở.
func (s *EmailSender) work(claiming, session context.Context, worker int) {
	retryFirst := worker == emailWorkers-1 // Để cặp hỏng không bị cảnh báo mới bỏ đói.
	poll := time.NewTimer(s.options.Poll)
	defer poll.Stop()
	for claiming.Err() == nil {
		if s.attempt(claiming, session, retryFirst) {
			continue // Còn có thể còn việc.
		}
		poll.Reset(s.options.Poll)
		select {
		case <-claiming.Done():
		case <-s.wake[worker]:
		case <-poll.C:
		}
	}
}

// attempt giành một cặp và gửi một thư. Trả true khi vừa làm được việc và nên hỏi tiếp ngay;
// false khi không có việc, chưa gửi được, hay kho lỗi: worker chờ một nhịp.
func (s *EmailSender) attempt(claiming, session context.Context, retryFirst bool) bool {
	config, found, err := s.queue.smtpConfig(claiming)
	if err != nil {
		s.storeFailed(claiming, "đọc cấu hình để gửi email", err)
		return false
	}
	if !found || !config.Enabled {
		return false // Chưa khai hay đang tắt: mục xếp hàng chờ (Đ21).
	}
	settings, err := smtpSettings(s.options.SecretKeyDir, config, s.options.ConsoleOrigin)
	if err != nil {
		return false // Không mở được mật khẩu: không giành gì; vòng thăm dò ghi mã lỗi.
	}
	defer clear(settings.Password)
	settings.Timeout, settings.ReplyTimeout = s.options.SessionTimeout, s.options.ReplyTimeout

	sendID := uuid.New()
	s.track(sendID, true) // Ghi TRƯỚC khi lượt có trong kho.
	defer s.track(sendID, false)
	claim, picked, err := s.queue.claim(claiming, sendID, s.options.Now(), retryFirst, s.restingPairs())
	if err != nil {
		if picked != nil && claiming.Err() == nil && !storeTransient(err) {
			s.storeBroken(session, picked, sendID, err)
		} else {
			s.storeFailed(claiming, "giành lượt gửi email", err)
		}
		return false
	}
	if claim == nil {
		return false
	}
	s.metrics.finished(map[string]int{"closed": claim.closed})
	if len(claim.items) == 0 {
		return true // Cả loạt vừa bị đóng: thư rỗng không tồn tại.
	}
	s.deliver(session, config, settings, claim, sendID)
	return true
}

// track thêm hay bỏ một lượt khỏi tập "đang giữ".
func (s *EmailSender) track(id uuid.UUID, keep bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if keep {
		s.held[id] = true
	} else {
		delete(s.held, id)
	}
}

// restingPairs trả khoá các cặp đang nghỉ và quên các cặp đã hết hạn nghỉ. Hạn xa hơn hai
// lần quãng nghỉ chỉ do đồng hồ bị lùi nên cũng bỏ.
func (s *EmailSender) restingPairs() []string {
	now := s.options.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for pair, until := range s.resting {
		if !until.After(now) || until.After(now.Add(2*emailStoreRest)) {
			delete(s.resting, pair)
			continue
		}
		out = append(out, pair)
	}
	return out
}

// storeFailed ghi log một lỗi kho của worker; bỏ qua lỗi do chính việc dừng dịch vụ.
func (s *EmailSender) storeFailed(ctx context.Context, what string, err error) {
	if ctx.Err() == nil {
		s.options.Log.WarnContext(ctx, what, storeErrorAttrs(err)...)
	}
}

// storeBroken xử lý lỗi kho vĩnh viễn gắn với một cặp (Đ36): cặp nghỉ 5 phút với mã
// STORE_REJECTED, cặp khác đi tiếp. Tiến trình nhớ cặp đó, nên kể cả khi câu ghi việc nghỉ
// cũng hỏng thì không có vòng lặp liên tục.
func (s *EmailSender) storeBroken(ctx context.Context, claim *emailClaim, sendID uuid.UUID, cause error) {
	now := s.options.Now()
	s.mu.Lock()
	s.resting[claim.key.text()] = now.Add(emailStoreRest)
	s.mu.Unlock()
	s.metrics.storeRejected.Inc()
	s.options.Log.ErrorContext(ctx, "kho từ chối ghi một cặp gửi email, cho cặp nghỉ 5 phút",
		append(storeErrorAttrs(cause), "rule_id", claim.key.rule.String())...)
	call, cancel := s.writeContext(ctx)
	defer cancel()
	if err := s.queue.rest(call, claim.key, sendID, claim.attempts+1, now.Add(emailStoreRest), now); err != nil {
		s.options.Log.ErrorContext(ctx, "chưa ghi được việc cho cặp gửi email nghỉ", storeErrorAttrs(err)...)
	}
}

// writeContext là ngữ cảnh của một lần ghi kho về kết quả lượt. Việc huỷ phiên gửi không cắt
// ngay lần ghi: máy chủ vừa nhận thư mà dịch vụ đang dừng thì vẫn nên ghi "đã gửi". Hạn là
// emailWriteTimeout khi phiên còn sống; phiên bị huỷ (đang dừng, hay mất khoá) thì chỉ còn một
// phần tư ngân sách dừng, phần hold để lại cho việc ghi.
//
// Tham số: session là ngữ cảnh của phiên gửi. Bên gọi phải gọi hàm huỷ trả về.
func (s *EmailSender) writeContext(session context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(session), emailWriteTimeout)
	// Chạy ở goroutine riêng khi phiên bị huỷ, kể cả đã huỷ từ trước.
	stop := context.AfterFunc(session, func() {
		sleep(ctx, s.options.StopTimeout/4) // Trả về sớm khi lần ghi đã xong.
		cancel()
	})
	return ctx, func() {
		stop()
		cancel()
	}
}

// deliver dựng thư của lượt, gửi nó và ghi kết quả. ctx bị huỷ thì kết nối SMTP bị đóng.
func (s *EmailSender) deliver(ctx context.Context, config smtpConfig, settings email.Settings, claim *emailClaim, sendID uuid.UUID) {
	data := s.compose(config.FromAddress, claim).Bytes()
	var markErr error // Vì sao không được ghi dấu chấm.
	session, err := email.Open(ctx, s.dialer, settings)
	clear(settings.Password) // Phiên đã đăng nhập xong hoặc đã hỏng.
	if err == nil {
		defer session.Quit() // Sau khi ghi kết quả: thu hẹp quãng "đã nhận mà chưa ghi".
		err = session.Send(config.FromAddress, claim.key.address, data, func() error {
			marked, failed := s.queue.markCommitting(ctx, claim.key, sendID)
			switch {
			case failed != nil:
				markErr = failed
			case !marked:
				markErr = errEmailAttemptGone
			}
			return markErr // Khác nil thì dấu chấm không đi, máy chủ bỏ thư.
		})
	}
	if markErr != nil {
		// Lượt nằm lại để bước nhả lượt trả về rảnh, trừ khi kho từ chối hẳn việc ghi cặp này.
		if !errors.Is(markErr, errEmailAttemptGone) && ctx.Err() == nil {
			if !storeTransient(markErr) {
				s.storeBroken(ctx, claim, sendID, markErr)
				return
			}
			s.storeFailed(ctx, "đếm lượt trước dấu chấm", markErr)
		}
		return
	}
	if err != nil && ctx.Err() != nil {
		return // Ta tự đóng kết nối (dừng dịch vụ hay mất khoá): bản giữ khoá kế tiếp nhả lượt.
	}
	accepted := s.options.Now()
	result := classify(err)
	if err != nil {
		s.options.Log.WarnContext(ctx, "gửi email hỏng", "rule_id", claim.key.rule.String(), "error_code", result.code,
			"smtp_code", result.reply, "result", string(result.outcome), "failed_attempts", claim.attempts+1, "err", err)
	}
	s.record(ctx, claim, sendID, result, accepted)
}

// classify đổi lỗi của một phiên SMTP sang kết quả của bảng ở mục 22.3.
func classify(err error) attemptResult {
	if err == nil {
		return attemptResult{outcome: outcomeSent}
	}
	result := attemptResult{outcome: outcomeTemporary, code: email.CodeOf(err)}
	if failed, ok := errors.AsType[*email.Error](err); ok {
		result.reply, result.link = failed.Reply, failed.Link
		switch {
		case failed.Unknown:
			result.outcome = outcomeUnknown
		case failed.Permanent:
			result.outcome = outcomeRejected
		}
	}
	return result
}

// retryDelay là quãng chờ sau lượt hỏng thứ attempts: 10, 20, 40 rồi 60 giây (Q21).
func retryDelay(attempts int) time.Duration {
	return min(10*time.Second<<min(max(attempts-1, 0), 3), time.Minute)
}

// record ghi kết quả một lượt. Lỗi kho tạm thì giữ kết quả trong bộ nhớ và ghi lại, giãn 1
// tới 30 giây: bỏ ngay rồi gửi lại thì một lần kho chớp sinh bản trùng (Đ36). Vòng dừng khi
// ghi được, khi phiên gửi bị huỷ, hay sau emailWriteAttempts lần. Bỏ kết quả thì cặp còn
// mang send_id mà không worker nào giữ, nên bước nhả lượt trả nó về rảnh; lượt đã qua dấu
// chấm được tính là không rõ, gửi lại nhiều nhất hai lần nữa (Đ34).
func (s *EmailSender) record(ctx context.Context, claim *emailClaim, sendID uuid.UUID, result attemptResult, accepted time.Time) {
	wait := s.options.WriteRetry
	for attempt := 1; ; attempt++ {
		call, cancel := s.writeContext(ctx)
		now := s.options.Now()
		finished, err := s.queue.finish(call, claim, sendID, result, now, now.Add(retryDelay(claim.attempts+1)))
		cancel()
		switch {
		case err == nil:
			if !finished.fenced {
				s.count(claim, result, finished.settled, accepted)
			}
			return
		case !storeTransient(err):
			s.storeBroken(ctx, claim, sendID, err)
			return
		case ctx.Err() != nil:
			s.options.Log.WarnContext(ctx, "chưa ghi được kết quả gửi email, phiên đã dừng", storeErrorAttrs(err)...)
			return
		case attempt >= emailWriteAttempts: // Thử lại có giới hạn.
			s.metrics.unrecorded.Inc()
			s.options.Log.ErrorContext(ctx, "bỏ kết quả gửi email sau nhiều lần không ghi được",
				append(storeErrorAttrs(err), "rule_id", claim.key.rule.String(), "result", string(result.outcome))...)
			return
		}
		s.options.Log.WarnContext(ctx, "chưa ghi được kết quả gửi email, sẽ ghi lại", storeErrorAttrs(err)...)
		sleep(ctx, wait)
		wait = min(wait*2, emailWriteRetryCap*s.options.WriteRetry)
	}
}

// count cập nhật số đo sau khi kết quả một lượt đã được ghi.
func (s *EmailSender) count(claim *emailClaim, result attemptResult, settled int, accepted time.Time) {
	s.metrics.attempts.WithLabelValues(string(result.outcome)).Inc()
	switch result.outcome {
	case outcomeSent:
		s.metrics.finished(map[string]int{"sent": settled})
		for _, item := range claim.items {
			if item.topicAt.Valid { // Mục không qua topic không tính.
				// Âm chỉ do đồng hồ lệch giữa broker và dịch vụ.
				s.metrics.latency.Observe(max(accepted.Sub(item.topicAt.Time), 0).Seconds())
			}
		}
	case outcomeRejected:
		s.metrics.finished(map[string]int{"failed": settled})
	}
}

// compose dựng thư của một lượt từ đúng các mục đã giành và tên quy tắc (mục 23).
func (s *EmailSender) compose(from string, claim *emailClaim) email.Message {
	var subject, body string
	if claim.key.notice {
		var groups []string
		for _, item := range claim.items {
			if !slices.Contains(groups, item.noticeGroup.String) {
				groups = append(groups, item.noticeGroup.String)
			}
		}
		slices.Sort(groups)
		subject, body = email.NoticeText(claim.ruleName, groups, s.options.ConsoleOrigin)
	} else {
		alerts := make([]email.Alert, len(claim.items))
		for i, item := range claim.items {
			alerts[i] = email.Alert{
				ID: item.subjectID, Severity: item.severity, Detection: item.detection, MachineCount: item.machineCount,
				Hostnames: item.hostnames, GroupNames: item.groupNames, EventCount: item.eventCount,
				FirstSeen: item.firstSeen.Time, LastSeen: item.lastSeen.Time, MatchedAt: item.matchedAt.Time,
			}
		}
		subject, body = email.AlertsText(claim.ruleName, alerts, s.options.ConsoleOrigin, s.options.Location)
	}
	return email.Message{
		From:    from,                                     // Địa chỉ gửi của cấu hình.
		To:      claim.key.address,                        // Đúng một người nhận.
		Subject: subject,                                  // Một dòng.
		Body:    body,                                     // Chữ thuần.
		ID:      messageID(claim),                         // Theo người nhận và tập mục.
		Host:    email.LocalName(s.options.ConsoleOrigin), // Phần phải của Message-ID.
		Date:    s.options.Now().In(s.options.Location),   // Lúc dựng thư.
	}
}

// messageID dựng phần trái của Message-ID từ địa chỉ, quy tắc và bộ (subject_id, lúc khớp,
// mức) của các mục, xếp theo subject_id. Gửi lại cùng tập mang cùng ID, kể cả sau khi khôi
// phục; tập đổi thì ID đổi, để máy chủ loại trùng theo ID không bỏ mất cảnh báo mới.
func messageID(claim *emailClaim) string {
	items := slices.Clone(claim.items)
	slices.SortFunc(items, func(a, b claimedItem) int { return slices.Compare(a.subjectID, b.subjectID) })
	parts := []string{claim.key.address, claim.key.rule.String()}
	for _, item := range items {
		matched := ""
		if item.matchedAt.Valid {
			matched = strconv.FormatInt(item.matchedAt.Time.UnixMicro(), 10)
		}
		parts = append(parts, string(item.subjectID), matched, strconv.Itoa(item.severity))
	}
	return email.MessageID(parts...)
}

// sweepLoop đóng mục quá hạn và cập nhật số chờ, mỗi nhịp một lần, tới khi ctx bị huỷ.
func (s *EmailSender) sweepLoop(ctx context.Context) {
	ticker := time.NewTicker(s.options.Sweep)
	defer ticker.Stop()
	for ctx.Err() == nil {
		s.sweep(ctx)
		s.measure(ctx)
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

// sweep đóng mọi mục quá hạn, mục đủ ba lượt không rõ và mục của người đã gỡ, từng đợt 1.000.
// Một dòng kho từ chối ghi làm cả câu hỏng, nên gặp lỗi vĩnh viễn thì quét lại từng cặp.
func (s *EmailSender) sweep(ctx context.Context) {
	now := s.options.Now()
	for ctx.Err() == nil {
		closed, total, err := s.queue.sweep(ctx, now, uuid.New(), nil)
		if err != nil {
			s.storeFailed(ctx, "đóng mục email quá hạn", err)
			if !storeTransient(err) {
				s.sweepByPair(ctx, now)
			}
			return
		}
		s.metrics.finished(closed)
		if total < sweepBatch {
			return
		}
	}
}

// sweepByPair quét từng cặp, để cặp kho từ chối ghi không giữ mục quá hạn của cặp khác.
func (s *EmailSender) sweepByPair(ctx context.Context, now time.Time) {
	pairs, err := s.queue.sweepPairs(ctx, now)
	if err != nil {
		s.storeFailed(ctx, "tìm cặp email cần đóng mục", err)
		return
	}
	for _, pair := range pairs {
		closed, _, err := s.queue.sweep(ctx, now, uuid.New(), &pair)
		if err != nil {
			if !storeTransient(err) && ctx.Err() == nil {
				s.metrics.storeRejected.Inc()
				s.options.Log.ErrorContext(ctx, "kho từ chối đóng mục email của một cặp",
					append(storeErrorAttrs(err), "rule_id", pair.rule.String())...)
				continue
			}
			s.storeFailed(ctx, "đóng mục email quá hạn của một cặp", err)
			return
		}
		s.metrics.finished(closed)
	}
}

// purgeLoop dọn lịch sử quá hạn lưu lúc khởi động rồi mỗi nhịp Purge, tới khi ctx bị huỷ
// (mục 22.5). Huỷ ctx cũng ngắt câu đang chạy, nên vòng này không giữ việc dừng.
func (s *EmailSender) purgeLoop(ctx context.Context) {
	ticker := time.NewTicker(s.options.Purge)
	defer ticker.Stop()
	for ctx.Err() == nil {
		s.purge(ctx)
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

// purge xoá mọi dòng kết thúc quá 30 ngày, từng lô, mỗi lô một giao dịch, để không giữ khoá
// hàng lâu. Lỗi kho thì ghi log và để nhịp sau làm tiếp: dọn muộn một giờ không mất gì.
func (s *EmailSender) purge(ctx context.Context) {
	cutoff := s.options.Now().Add(-emailRetention) // Một mốc cho cả lượt.
	for ctx.Err() == nil {
		deleted, err := s.queue.purge(ctx, cutoff)
		if err != nil {
			s.storeFailed(ctx, "dọn lịch sử email", err)
			return
		}
		if deleted < purgeBatch { // Lô chưa đầy: hết việc.
			return
		}
	}
}

// measure cập nhật hai gauge về hàng chờ.
func (s *EmailSender) measure(ctx context.Context) {
	now := s.options.Now()
	counts, err := s.store.EmailCounts(ctx, now)
	if err != nil {
		s.storeFailed(ctx, "đếm email đang chờ", err)
		return
	}
	s.metrics.waiting.Set(float64(counts.Waiting))
	age := time.Duration(0)
	if counts.Oldest.Valid {
		age = max(now.Sub(counts.Oldest.Time), 0)
	}
	s.metrics.oldest.Set(age.Seconds())
}
