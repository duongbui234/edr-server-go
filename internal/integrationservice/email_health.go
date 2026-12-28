package integrationservice

// Thăm dò máy chủ email và vòng theo dõi việc gửi (LLD 06.22 mục 24). Cả hai chạy ở mọi
// bản của dịch vụ, không cần khoá gửi: thăm dò giành lượt trong database, còn cảnh báo hệ
// thống được đánh dấu trong cùng giao dịch nên chỉ xếp một lần.

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/duongbui234/edr-server-go/internal/integrationservice/email"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
)

const (
	// healthEvery là nhịp xem lại tình trạng và hỏi lượt thăm dò.
	healthEvery = 10 * time.Second
	// stuckAfter là quãng một mục đến lượt mà chưa ai thử thì bị coi là kẹt.
	stuckAfter = time.Minute
	// alertAfter là thời gian hỏng liên tục trước khi xếp cảnh báo hệ thống (Q19).
	alertAfter = 15 * time.Minute
	// healthyAgain là thời gian khoẻ liền để đợt hỏng sau được báo lại.
	healthyAgain = 5 * time.Minute
)

// EmailHealthOptions là những thứ vòng thăm dò và theo dõi cần ngoài kho.
type EmailHealthOptions struct {
	Log *slog.Logger     // Ghi lỗi thăm dò và lỗi kho.
	Now func() time.Time // Đồng hồ: nhịp thăm dò 5 phút và các mốc hỏng tính theo nó.
	// Every là nhịp của hai vòng; 0 là 10 giây. Test đặt giá trị ngắn.
	Every    time.Duration
	Policy   outbound.Policy // Địa chỉ nào được nối ra ngoài, chung với SIEM và gửi thử.
	Resolver *net.Resolver   // Phân giải tên máy chủ thư; nil là của hệ thống.
	// SecretKeyDir là thư mục tệp khoá, để mở mật khẩu đã lưu lúc thăm dò.
	SecretKeyDir string
	// ConsoleOrigin là EDR_API_GATEWAY_ORIGIN, cho tên EHLO.
	ConsoleOrigin string
}

// EmailHealth chạy vòng thăm dò và vòng theo dõi của việc gửi email.
type EmailHealth struct {
	store         *Store           // Cấu hình và tình trạng.
	log           *slog.Logger     // Log của tiến trình.
	now           func() time.Time // Đồng hồ tiêm vào.
	every         time.Duration    // Nhịp của hai vòng.
	dialer        *outbound.Dialer // Đường nối ra ngoài.
	keyDir        string           // Thư mục tệp khoá.
	consoleOrigin string           // Tên EHLO lấy từ đây.
	// wake đánh thức vòng thăm dò sau một lời lưu; đệm một phần tử là đủ vì một lượt thăm
	// dò đọc cấu hình mới nhất.
	wake chan struct{}
}

// NewEmailHealth dựng EmailHealth trên store với options.
func NewEmailHealth(store *Store, options EmailHealthOptions) *EmailHealth {
	every := options.Every
	if every <= 0 {
		every = healthEvery
	}
	dialer := outbound.NewDialer(options.Policy) // Cùng luật chặn địa chỉ với mọi kết nối ra ngoài.
	dialer.Resolver = options.Resolver
	return &EmailHealth{
		store:         store,                  // Kho của dịch vụ.
		log:           options.Log,            // Logger đã gắn tên dịch vụ.
		now:           options.Now,            // Đồng hồ.
		every:         every,                  // Nhịp.
		dialer:        dialer,                 // Đã gắn chính sách.
		keyDir:        options.SecretKeyDir,   // Để mở mật khẩu.
		consoleOrigin: options.ConsoleOrigin,  // Tên EHLO.
		wake:          make(chan struct{}, 1), // Một lời nhắc đang chờ là đủ.
	}
}

// Notify báo rằng cấu hình vừa được lưu, để thăm dò ngay. Không bao giờ chặn.
func (h *EmailHealth) Notify() {
	select {
	case h.wake <- struct{}{}:
	default: // Đã có lời nhắc đang chờ.
	}
}

// Run chạy hai vòng tới khi ctx bị huỷ rồi chờ cả hai dừng. Hai vòng tách goroutine để một
// máy chủ thư treo không làm cảnh báo trễ.
func (h *EmailHealth) Run(ctx context.Context) {
	var loops sync.WaitGroup
	loops.Go(func() { h.repeat(ctx, h.wake, h.probe) })
	loops.Go(func() { h.repeat(ctx, nil, h.watch) }) // Kênh nil không bao giờ sẵn sàng.
	loops.Wait()
}

// repeat gọi work ngay, rồi mỗi nhịp và mỗi lần wake có tin, tới khi ctx bị huỷ.
func (h *EmailHealth) repeat(ctx context.Context, wake <-chan struct{}, work func(context.Context)) {
	ticker := time.NewTicker(h.every)
	defer ticker.Stop()
	for ctx.Err() == nil {
		work(ctx)
		select {
		case <-ctx.Done():
		case <-ticker.C:
		case <-wake:
		}
	}
}

// probe thăm dò máy chủ email khi đã bật và tới lượt: nối, TLS, đăng nhập, MAIL FROM, RSET,
// QUIT. Kết quả ghi vào smtp_status; lỗi kho chỉ ghi log, nhịp sau thử lại.
func (h *EmailHealth) probe(ctx context.Context) {
	// Giành lượt trước rồi mới đọc cấu hình: lời lưu chen vào giữa thì hoặc lượt này đã đọc
	// bản mới, hoặc lời lưu xoá last_probe_at và lượt kế giành lại được.
	claimed, err := h.store.ClaimSmtpProbe(ctx, h.now())
	if err != nil {
		h.failed(ctx, "giành lượt thăm dò máy chủ email", err)
		return
	}
	if !claimed {
		return
	}
	config, found, err := h.store.SmtpConfig(ctx)
	if err != nil {
		h.failed(ctx, "đọc cấu hình để thăm dò", err)
		return
	}
	if !found || !config.Enabled {
		return // Đang tắt thì không nối đi đâu cả.
	}
	code := ""
	if err := h.check(ctx, config); err != nil {
		if ctx.Err() != nil {
			return // Dịch vụ đang dừng: lỗi là do mình huỷ, không phải do máy chủ thư.
		}
		code = email.CodeOf(err)
		h.log.WarnContext(ctx, "thăm dò máy chủ email hỏng", "error_code", code, "err", err)
	}
	if err := h.store.MarkSmtpProbe(ctx, config.Version, code, h.now()); err != nil {
		h.failed(ctx, "ghi kết quả thăm dò", err)
	}
}

// check chạy một lượt thăm dò bằng cấu hình đã lưu. Trả lỗi mang mã ở mục 21.2.
func (h *EmailHealth) check(ctx context.Context, config smtpConfig) error {
	settings, err := smtpSettings(h.keyDir, config, h.consoleOrigin)
	if err != nil {
		return err
	}
	session, err := email.Open(ctx, h.dialer, settings)
	clear(settings.Password) // Phiên đã đăng nhập xong hoặc đã hỏng.
	if err != nil {
		return err
	}
	defer session.Close()
	if err := session.Check(config.FromAddress); err != nil {
		return err
	}
	session.Quit()
	return nil
}

// watch tính "gửi đang hỏng từ lúc nào", ghi nhịp, và xếp cảnh báo hệ thống khi đã hỏng từ
// 15 phút mà đợt này chưa được báo.
func (h *EmailHealth) watch(ctx context.Context) {
	now := h.now()
	since, err := h.store.SmtpFailingSince(ctx, now.Add(-stuckAfter), now.Add(-alertAfter))
	if err != nil {
		h.failed(ctx, "tính tình trạng gửi email", err)
		return
	}
	alerted, err := h.store.MarkSmtpHealth(ctx, since, now, now.Add(-healthyAgain))
	if err != nil {
		h.failed(ctx, "ghi tình trạng gửi email", err)
		return
	}
	if alerted || !since.Valid || now.Sub(since.Time) < alertAfter {
		return
	}
	raised, err := h.store.RaiseSmtpAlert(ctx, now)
	if err != nil {
		h.failed(ctx, "xếp cảnh báo không gửi được email", err)
		return
	}
	if raised {
		h.log.WarnContext(ctx, "gửi email hỏng quá 15 phút, đã xếp cảnh báo hệ thống", "failing_since", since.Time)
	}
}

// failed ghi một lỗi kho của hai vòng; bỏ qua lỗi do chính việc dừng dịch vụ.
func (h *EmailHealth) failed(ctx context.Context, what string, err error) {
	if ctx.Err() == nil {
		h.log.ErrorContext(ctx, what, "err", err)
	}
}
