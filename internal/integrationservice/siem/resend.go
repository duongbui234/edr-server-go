package siem

// Gửi lại bằng tay (06.22 mục 6.4): đọc lại một đoạn của topic alert và ghi các dòng của nó
// tới SIEM, chạy ở goroutine riêng với kết nối TLS riêng nên bản tin mới của luồng chính
// không phải chờ.
//
// Một lần gửi lại chỉ được báo "done" khi mọi dòng của nó đã ghi lên một kết nối đóng sạch
// (mục 6.3). Gặp bất cứ điều gì không chắc (đứt, không đóng theo, kho ghi hỏng) thì lần đó
// ở lại "running" và gửi lại; topic không còn bản cần đọc thì "failed". Trùng thì SIEM bỏ
// được theo ID; báo xong mà thiếu thì không ai biết.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
)

// defaultResendRate là trần dòng mỗi giây của một lần gửi lại (mục 6.4), để nó không lấn
// phần SIEM dành cho bản tin mới.
const defaultResendRate = 500

// streamResend là nhãn stream của số đo cho lần gửi lại.
const streamResend = "resend"

// ResendStore là những gì việc gửi lại cần từ kho. Mỗi câu ghi kèm điều kiện "lần này còn
// đang chạy", nên lệnh huỷ đã commit thì không câu nào sau đó đổi được lần đó.
type ResendStore interface {
	// Running đọc lần gửi lại đang chạy cùng cấu hình dùng để gửi nó; ok=false khi không có.
	Running(ctx context.Context) (job Resend, ok bool, err error)
	// Discard bỏ dòng còn giữ của mọi lần gửi lại không còn đang chạy.
	Discard(ctx context.Context) error
	// Window đọc tóm tắt các dòng còn giữ của lần id, theo partition.
	Window(ctx context.Context, id uuid.UUID) (map[int32]Sent, error)
	// Save ghi trong một giao dịch các dòng vừa ghi và chỗ đã tới. running=false: lần này
	// không còn chạy hoặc kho đã khác chỗ đang giữ, không có gì được ghi.
	Save(ctx context.Context, batch ResendBatch) (running bool, err error)
	// Confirm ghi một lần đóng sạch của lần id, như Session.Confirm của luồng chính, và xoá
	// mã lỗi đang hiện.
	Confirm(ctx context.Context, id uuid.UUID, at time.Time, next map[int32]int64, keep time.Duration) error
	// Retrying ghi mã của lần nối hỏng hay đứt gần nhất, để trang Tích hợp biết vì sao lần
	// gửi lại chưa xong.
	Retrying(ctx context.Context, id uuid.UUID, code string) error
	// Finish kết thúc lần id: code rỗng là "done" (và đánh dấu khoảng đã gửi lại), khác rỗng
	// là "failed" với mã đó; dòng còn giữ bị xoá. gone=true: topic không còn bản nào của
	// khoảng đang gửi lại, nên khoảng đó thành đã mất. Kho không cho "done" khi còn dòng
	// chưa được xác nhận. finished=false khi không đổi gì.
	Finish(ctx context.Context, id uuid.UUID, at time.Time, code string, gone bool) (finished bool, err error)
}

// Resend là một lần gửi lại đang chạy và phần cấu hình quyết định việc gửi nó.
type Resend struct {
	ID      uuid.UUID // Cũng là stream của siem_sent.
	TopicID [16]byte  // Topic của các offset dưới đây.
	ByTime  bool      // true: chỉ gửi bản có giờ trên topic trong [From, To).
	From    time.Time // Đầu khoảng giờ.
	To      time.Time // Cuối khoảng giờ, không tính.
	// Truncated: lúc tạo, topic đã xoá hết bản cũ hơn From, nên có thể thiếu bản của đầu
	// khoảng. Lần này gửi phần còn lại rồi kết thúc "failed", không báo xong.
	Truncated bool
	Start     map[int32]int64 // partition → offset bắt đầu đọc.
	End       map[int32]int64 // partition → điểm dừng, không tính.
	Next      map[int32]int64 // partition → đã xử lý tới đâu; lúc tạo bằng Start.

	Enabled     bool   // Công tắc Bật.
	MinSeverity int    // Mức tối thiểu hiện tại.
	Destination string // Như State.Destination.
	// Target dựng đích nối, mở khoá đã lưu; như State.Target.
	Target func() (outbound.Target, error)
}

// ResendBatch là một đoạn liên tiếp của một partition mà lần gửi lại vừa xử lý.
type ResendBatch struct {
	ID        uuid.UUID       // Lần gửi lại mà đoạn này thuộc về.
	Partition int32           // Partition của đoạn.
	Held      map[int32]int64 // Next của kho lúc đọc lô; chỉ ghi khi kho còn đúng vậy.
	Moved     map[int32]int64 // Next sau lô.
	From      int64           // Offset bản đầu của lô.
	Next      int64           // Offset ngay sau bản cuối đã xử lý.
	FirstAt   time.Time       // Giờ trên topic của bản ở From.
	Written   int             // Số dòng đã ghi lên kết nối, gồm cả dòng gửi lại sau khi đứt.
	Fresh     int             // Trong đó số dòng ghi lần đầu: phần cộng vào tiến độ.
	Until     time.Time       // Giờ trên topic của dòng ghi lần đầu cuối cùng; zero khi Fresh là 0.
	At        time.Time       // Giờ ghi.
}

// resending là trạng thái trong bộ nhớ của goroutine gửi lại. Mất nó chỉ làm gửi lại một
// đoạn: mọi thứ quyết định không thiếu dòng nằm trong kho.
type resending struct {
	*Loop             // Tuỳ chọn, số đo và kênh báo của luồng gửi.
	store ResendStore // Phần của kho dành cho gửi lại.

	job     uuid.UUID // Lần đang làm; uuid.Nil khi không có.
	discard bool      // Còn dòng của lần đã kết thúc cần bỏ.

	link   *link           // Kết nối riêng của lần gửi lại; nil khi chưa nối.
	reader *reader         // nil khi phải dựng lại client đọc ở cursor.
	cursor map[int32]int64 // Offset sẽ đọc kế tiếp; nil khi phải tính lại từ kho.
	target map[int32]int64 // Next của kho lúc tính cursor: trước đó là phần gửi lại.
	// held là Next mà kho đang giữ theo hiểu biết của goroutine này. Kho khác đi nghĩa là nó
	// vừa bị đổi từ ngoài (khôi phục PostgreSQL), nên cursor đang đi trước và phải tính lại.
	held map[int32]int64

	destination string        // Đích của lần nối gần nhất; đổi thì nối ngay.
	failures    int           // Số lần nối hỏng hoặc đứt liên tiếp, quyết định độ giãn.
	retryAt     time.Time     // Chưa tới giờ này thì chưa nối lại.
	interval    time.Duration // Nhịp đóng sạch (mục 6.3).
	stubborn    bool          // SIEM vừa không đóng theo.

	admin     *kgo.Client // Client chỉ để hỏi ID, đầu và cuối topic; nil khi chưa cần.
	head      Head        // Kết quả lần hỏi gần nhất: topic đã xoá tới đâu, dài tới đâu.
	checked   bool        // Đã hỏi được topic cho lần đang làm.
	checkedAt time.Time   // Zero thì hỏi ngay.
	paceAt    time.Time   // Chưa tới giờ này thì chưa ghi tiếp (trần dòng mỗi giây).
}

// runResends làm lần lượt các lần gửi lại cho tới khi ctx bị huỷ. Chỉ chạy trong khi tiến
// trình giữ khoá gửi, nên cả bản cài có một goroutine làm việc này.
func (l *Loop) runResends(ctx context.Context) {
	r := &resending{Loop: l, store: l.store.Resends(), interval: rhythmBase,
		discard: true} // Lần bị huỷ lúc dịch vụ không chạy còn để lại dòng.
	defer r.stop(ctx)
	for ctx.Err() == nil {
		if err := r.step(ctx); err != nil && ctx.Err() == nil {
			l.options.Log.WarnContext(ctx, "gửi lại cảnh báo tới SIEM gặp lỗi, sẽ làm lại", "err", err)
			r.forget() // Không biết kho đang giữ gì: tính lại chỗ đọc.
			r.pause(ctx, l.options.Reload)
		}
	}
}

// pause chờ d, hoặc tới khi có lời báo đổi cấu hình hay đổi lần gửi lại.
func (r *resending) pause(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-r.resendWake:
	case <-timer.C:
	}
}

// closeReader bỏ client đọc; lần đọc kế tiếp dựng lại ở cursor.
func (r *resending) closeReader() {
	if r.reader != nil {
		r.reader.client.Close()
		r.reader = nil
	}
}

// forget bỏ chỗ đọc: lần sau tính lại từ kho, tức gửi lại phần chưa được xác nhận.
func (r *resending) forget() {
	r.closeReader()
	r.cursor, r.target = nil, nil
}

// abandon bỏ kết nối và mọi thứ của lần đang làm, khi nó không còn là việc phải làm (đã
// huỷ, đã xong, đã hỏng, SIEM tắt). Không xác nhận gì: dòng của nó sắp bị bỏ.
func (r *resending) abandon(ctx context.Context) {
	if r.link != nil {
		_ = r.link.close(ctx, r.options.CloseTimeout, r.options.StopTimeout/4) // Đóng tử tế; hỏng cũng không đổi gì.
		r.link = nil
	}
	r.forget()
	r.failures, r.retryAt, r.interval, r.stubborn = 0, time.Time{}, rhythmBase, false
	r.paceAt = time.Time{}
}

// stop đóng sạch kết nối khi goroutine kết thúc và ghi nhận, để lần chạy sau không phải
// gửi lại.
func (r *resending) stop(ctx context.Context) {
	if r.link != nil {
		if err := r.closeLink(ctx); err != nil {
			r.options.Log.WarnContext(ctx, "chưa ghi được lần đóng kết nối gửi lại", "err", err)
		}
	}
	r.closeReader()
	if r.admin != nil {
		r.admin.Close()
		r.admin = nil
	}
}

// step làm một việc của lần gửi lại đang chạy. Trả lỗi khi kho không dùng được.
func (r *resending) step(ctx context.Context) error {
	job, running, err := r.store.Running(ctx)
	if err != nil {
		return err
	}
	if !running || job.ID != r.job {
		if r.job != uuid.Nil {
			r.abandon(ctx)
			r.discard = true // Lần cũ kết thúc từ API (huỷ, tắt, đổi đích).
		}
		r.job = job.ID // uuid.Nil khi không còn lần nào.
		// Kết quả hỏi topic của lần trước có thể cũ hơn điểm dừng của lần này: hỏi lại.
		r.checked, r.checkedAt = false, time.Time{}
	}
	if r.discard {
		if err := r.store.Discard(ctx); err != nil {
			return err
		}
		r.discard = false
	}
	if !running {
		r.pause(ctx, r.options.Reload)
		return nil
	}
	if !job.Enabled { // API huỷ cùng lúc tắt; tới đây chỉ khi kho được khôi phục lệch.
		r.abandon(ctx)
		r.pause(ctx, r.options.Reload)
		return nil
	}
	if job.Destination != r.destination {
		r.abandon(ctx)
		r.destination = job.Destination
	}
	if r.link != nil && r.link.dead() {
		return r.lost(ctx, fmt.Errorf("SIEM đóng kết nối: %w", r.link.cause()))
	}
	window, err := r.store.Window(ctx, job.ID)
	if err != nil {
		return err
	}
	if !r.check(ctx) {
		r.pause(ctx, r.options.RetryMin) // Chưa biết topic còn gì thì chưa đọc, chưa kết luận.
		return nil
	}
	if reason := unreadable(job, window, r.head); reason != "" {
		r.options.Log.ErrorContext(ctx, "lần gửi lại hỏng: topic không còn bản cần gửi", "resend_id", job.ID, "reason", reason)
		return r.finish(ctx, job.ID, contract.CodeRangeExpired, gone(job, r.head))
	}
	for partition, offset := range r.cursor {
		// Topic xoá tới quá chỗ đang đọc lại (những dòng đã được xác nhận): tính lại chỗ đọc,
		// nếu không lần đọc cứ hỏng mãi ở một offset không còn.
		if offset < r.head.Starts[partition] {
			r.forget()
			break
		}
	}
	// Như luồng chính so vị trí trong kho (mục 6.2): không so thì lô kế tiếp ghi next_offsets
	// nhảy qua phần vừa bị khôi phục, lần đứt sau gửi lại quá muộn mà vẫn báo "done".
	if r.cursor != nil && !maps.Equal(r.held, job.Next) {
		r.forget()
	}
	if r.cursor == nil {
		r.cursor, r.target = resendStart(job, window, r.head), maps.Clone(job.Next)
		r.held = maps.Clone(job.Next)
		r.closeReader()
	}
	if reached(r.cursor, job.End) {
		return r.complete(ctx, job)
	}
	if r.rotationDue() {
		return r.closeLink(ctx)
	}
	if r.link == nil {
		if wait := r.retryAt.Sub(r.options.Now()); wait > 0 {
			r.pause(ctx, min(wait, r.options.Reload))
			return nil
		}
		return r.connect(ctx, job)
	}
	if wait := r.paceAt.Sub(r.options.Now()); wait > 0 {
		r.pause(ctx, min(wait, r.options.Reload))
		return nil
	}
	records := r.read(ctx, job)
	if len(records) == 0 {
		return nil
	}
	return r.send(ctx, job, records)
}

// check hỏi ID, đầu và cuối topic khi đã tới nhịp. Trả false khi chưa có kết quả nào dùng
// được cho lần đang làm.
func (r *resending) check(ctx context.Context) bool {
	if !r.checkedAt.IsZero() && r.options.Now().Sub(r.checkedAt) < r.options.Reload {
		return true
	}
	head, err := r.askHead(ctx, &r.admin)
	if err != nil {
		if ctx.Err() == nil {
			r.options.Log.WarnContext(ctx, "chưa kiểm được topic cảnh báo cho lần gửi lại", "err", err)
		}
		if r.checked {
			r.checkedAt = r.options.Now() // Đã từng hỏi được: dùng tiếp, thử lại ở nhịp sau.
		}
		return r.checked
	}
	r.head, r.checked, r.checkedAt = head, true, r.options.Now()
	return true
}

// gone cho biết topic không còn bản nào trước điểm dừng của job.
func gone(job Resend, head Head) bool {
	if head.TopicID != job.TopicID {
		return true
	}
	for partition, end := range job.End {
		if head.Starts[partition] < end && job.Start[partition] < end {
			return false
		}
	}
	return true
}

// unreadable trả vì sao lần gửi lại không thể trọn vẹn nữa, rỗng khi topic còn đủ: còn bản
// phải đọc (chưa xử lý, hoặc đã ghi mà chưa được xác nhận) mà topic đã tạo lại, đã xoá theo
// hạn hay ngắn lại.
func unreadable(job Resend, window map[int32]Sent, head Head) string {
	if head.TopicID != job.TopicID {
		return "topic bị tạo lại"
	}
	for partition, end := range job.End {
		need := job.Next[partition]
		if sent, ok := window[partition]; ok && sent.Unconfirmed >= 0 {
			need = min(need, sent.Unconfirmed)
		}
		switch {
		case need >= end: // Partition này không còn gì phải đọc.
		case need < head.Starts[partition]:
			return "bản ghi đã bị xoá theo hạn"
		case end > head.Ends[partition]:
			return "topic ngắn lại"
		}
	}
	return ""
}

// resendStart là chỗ bắt đầu đọc: offset nhỏ nhất còn phải gửi lại (mọi dòng còn giữ), không
// có thì Next. Dòng đã xác nhận mà topic đã xoá thì bỏ qua: chúng không mất.
func resendStart(job Resend, window map[int32]Sent, head Head) map[int32]int64 {
	start := map[int32]int64{}
	for partition := range job.End {
		next := job.Next[partition]
		if sent, ok := window[partition]; ok {
			next = min(next, sent.Oldest)
		}
		start[partition] = max(next, head.Starts[partition])
	}
	return start
}

// reached cho biết cursor đã tới mọi điểm của to.
func reached(cursor, to map[int32]int64) bool {
	for partition, end := range to {
		if cursor[partition] < end {
			return false
		}
	}
	return true
}

// complete là bước cuối: đã đọc hết thì đóng sạch, và chỉ khi mọi dòng đã được xác nhận mới
// kết thúc.
func (r *resending) complete(ctx context.Context, job Resend) error {
	if r.link != nil {
		// SIEM hay không đóng theo thì để cho tới nhịp, cho các lần gửi lại toàn bộ thưa dần.
		if due := r.link.openedAt.Add(r.interval).Sub(r.options.Now()); r.stubborn && due > 0 {
			r.pause(ctx, min(due, r.options.Reload))
			return nil
		}
		return r.closeLink(ctx) // Vòng sau xét lại: đóng không sạch thì cursor đã bị quên.
	}
	window, err := r.store.Window(ctx, job.ID)
	if err != nil {
		return err
	}
	for _, sent := range window {
		if sent.Unconfirmed >= 0 {
			r.forget() // Còn dòng chưa được xác nhận: nối lại và gửi lại chúng.
			return nil
		}
	}
	code := ""
	if job.Truncated { // Đã gửi phần còn lại, nhưng đầu khoảng có thể thiếu: không được báo xong.
		code = contract.CodeRangeExpired
	}
	return r.finish(ctx, job.ID, code, false)
}

// finish kết thúc lần id trong kho rồi bỏ mọi thứ của nó.
func (r *resending) finish(ctx context.Context, id uuid.UUID, code string, lost bool) error {
	finished, err := r.store.Finish(ctx, id, r.options.Now(), code, lost)
	if err != nil {
		return err
	}
	if !finished { // Vừa bị huỷ, hoặc còn dòng chưa xác nhận: vòng sau đọc lại kho.
		r.forget()
		return nil
	}
	r.options.Log.InfoContext(ctx, "lần gửi lại đã kết thúc", "resend_id", id, "error_code", code)
	r.abandon(ctx)
	r.job = uuid.Nil // Finish đã xoá dòng của nó.
	return nil
}

// rotationDue cho biết đã tới lúc đóng sạch theo nhịp. Sau một lần SIEM không đóng theo thì
// chưa đóng cho tới khi ghi qua chỗ đã tới trước đó.
func (r *resending) rotationDue() bool {
	if r.link == nil || r.options.Now().Sub(r.link.openedAt) < r.interval {
		return false
	}
	return !r.stubborn || reached(r.cursor, r.target)
}

// connect nối tới đích của job. Nối hỏng không phải lỗi của kho: ghi mã, giãn rồi thử lại.
func (r *resending) connect(ctx context.Context, job Resend) error {
	target, err := job.Target()
	if err == nil {
		dialed, dialErr := r.options.Dialer.Dial(ctx, target)
		if dialErr == nil {
			r.link = openLink(dialed, job.Destination, r.options.Now())
			return nil
		}
		err = dialErr
	}
	if ctx.Err() != nil {
		return nil // Lỗi do chính việc dừng.
	}
	code := outbound.Code(err)
	r.metrics.failures.WithLabelValues(code).Inc()
	r.options.Log.WarnContext(ctx, "chưa nối được SIEM để gửi lại", "error_code", code, "err", err)
	r.forget() // Nối lại được thì gửi lại cả cửa sổ của Q15, như luồng chính.
	r.backoff()
	return r.store.Retrying(ctx, r.job, code)
}

// broken là phần chung của mọi kiểu đứt: quên chỗ đọc để gửi lại, giãn, đếm và ghi mã.
func (r *resending) broken(ctx context.Context, age time.Duration, code, message string, cause error) error {
	r.forget()
	if age >= r.options.StableAfter {
		r.failures = 0
	}
	r.backoff()
	r.metrics.failures.WithLabelValues(code).Inc()
	r.options.Log.WarnContext(ctx, message, "error_code", code, "err", cause)
	return r.store.Retrying(ctx, r.job, code)
}

// backoff đặt giờ được nối lại, giãn như luồng chính (mục 6.3).
func (r *resending) backoff() {
	delay := backoffDelay(r.failures, r.options.RetryMin, r.options.RetryMax)
	r.failures++
	delay = delay/2 + rand.N(delay/2+1) // #nosec G404 -- xê dịch thời gian chờ, không phải bí mật.
	r.retryAt = r.options.Now().Add(delay)
}

// lost bỏ một kết nối đã đứt. cause chỉ để ghi log.
func (r *resending) lost(ctx context.Context, cause error) error {
	age := r.options.Now().Sub(r.link.openedAt)
	r.link.drop()
	r.link = nil
	r.interval, r.stubborn = afterBreak(age), false
	record, cancel := detach(ctx, r.options.StopTimeout/4)
	defer cancel()
	return r.broken(record, age, contract.CodeConnectionLost, "mất kết nối gửi lại tới SIEM", cause)
}

// closeLink đóng sạch kết nối gửi lại. Đóng sạch được thì xác nhận các dòng đã ghi; không
// thì quên chỗ đọc để gửi lại. Trả lỗi chỉ khi kho không ghi được.
func (r *resending) closeLink(ctx context.Context) error {
	if r.link == nil {
		return nil
	}
	quarter := r.options.StopTimeout / 4
	age := r.options.Now().Sub(r.link.openedAt)
	err := r.link.close(ctx, r.options.CloseTimeout, quarter)
	r.link = nil
	record, cancel := detach(ctx, quarter)
	defer cancel()
	if err == nil {
		r.interval, r.stubborn, r.failures, r.retryAt = afterCleanClose(r.interval), false, 0, time.Time{}
		if r.cursor == nil {
			return nil // Không biết đã ghi tới đâu: để dòng lại, lần sau gửi trùng.
		}
		return r.store.Confirm(record, r.job, r.options.Now(), r.cursor, replayWindow)
	}
	code := outbound.Code(err)
	if code == contract.CodePeerNotClosing {
		r.interval, r.stubborn = afterNotClosing(r.interval), true
	} else {
		r.interval, r.stubborn = afterBreak(age), false
	}
	return r.broken(record, age, code, "đóng kết nối gửi lại không sạch", err)
}

// read lấy một lô của các partition còn phải đọc, chờ tối đa Reload. Lời báo hay kết nối đứt
// làm nó trả về sớm; lỗi đọc thì kiểm lại topic ở vòng sau.
func (r *resending) read(ctx context.Context, job Resend) []*kgo.Record {
	if r.reader == nil {
		next := map[int32]int64{}
		for partition, offset := range r.cursor {
			if offset < job.End[partition] { // Partition đã xong không đọc nữa, kẻo nhận mãi bản mới.
				next[partition] = offset
			}
		}
		opened, err := openReader(r.options.Brokers, r.options.Topic, job.TopicID, next)
		if err != nil {
			r.options.Log.WarnContext(ctx, "chưa đọc được topic cảnh báo để gửi lại", "err", err)
			r.pause(ctx, r.options.RetryMin)
			return nil
		}
		r.reader = opened
	}
	poll, cancel := context.WithTimeout(ctx, r.options.Reload)
	defer cancel()
	lost := r.link.done
	polled := make(chan struct{})
	watched := make(chan struct{})
	go func() { // Thoát khi lần đọc xong.
		defer close(watched)
		select {
		case <-r.resendWake:
		case <-lost:
		case <-polled:
		}
		cancel()
	}()
	// Lô nhỏ hơn một phần mười giây ở trần tốc độ, để trần không thành từng cục.
	fetches := r.reader.client.PollRecords(poll, max(1, min(batchSize, r.options.ResendRate/10)))
	close(polled)
	<-watched
	for _, failed := range fetches.Errors() {
		if errors.Is(failed.Err, context.Canceled) || errors.Is(failed.Err, context.DeadlineExceeded) {
			continue
		}
		r.options.Log.WarnContext(ctx, "đọc topic cảnh báo để gửi lại", "partition", failed.Partition, "err", failed.Err)
		r.closeReader()
		r.checkedAt = time.Time{}
		r.pause(ctx, r.options.RetryMin)
		return nil
	}
	return fetches.Records()
}

// send ghi các bản của một lô, từng partition một.
func (r *resending) send(ctx context.Context, job Resend, records []*kgo.Record) error {
	// Đọc lại sau khi đã có lô (mục 6.4): lệnh huỷ, tắt hay đổi đích đã trả lời người dùng thì
	// không bản nào được ghi thêm.
	current, running, err := r.store.Running(ctx)
	if err != nil {
		return err
	}
	if !running || current.ID != job.ID || !current.Enabled || current.Destination != r.link.destination ||
		!maps.Equal(current.Next, job.Next) {
		r.closeReader() // Lô này chưa gửi: lần sau đọc lại.
		return nil
	}
	partitions := map[int32][]*kgo.Record{}
	for _, record := range records {
		partitions[record.Partition] = append(partitions[record.Partition], record)
	}
	for _, partition := range slices.Sorted(maps.Keys(partitions)) {
		next, known := r.cursor[partition]
		first := partitions[partition][0].Offset
		if !known || first < next {
			r.closeReader()
			r.checkedAt = time.Time{}
			return nil
		}
		if first > next { // Đoạn ở giữa bị xoá, hay chỉ là chỗ trống của log: hỏi topic trước khi nhận.
			head, err := r.askHead(ctx, &r.admin)
			if err != nil || head.TopicID != job.TopicID || head.Starts[partition] > next {
				r.closeReader()
				r.checkedAt = time.Time{} // Vòng sau thấy đã mất gì.
				return nil
			}
		}
		if err := r.sendPartition(ctx, current, partition, partitions[partition]); err != nil {
			return err
		}
		if r.link == nil || r.reader == nil {
			return nil
		}
		current.Next[partition] = max(current.Next[partition], r.cursor[partition]) // Held của partition kế tiếp.
	}
	return nil
}

// sendPartition ghi các bản liên tiếp của một partition tới điểm dừng rồi ghi nhận.
//
// Tham số:
//   - job:       lần gửi lại đọc sau khi lấy lô.
//   - partition: partition của các bản.
//   - records:   các bản theo thứ tự offset, không rỗng.
func (r *resending) sendPartition(ctx context.Context, job Resend, partition int32, records []*kgo.Record) error {
	quarter := r.options.StopTimeout / 4
	defer abortAfter(ctx, r.link.conn.NetConn(), quarter)()

	held, end := job.Next[partition], job.End[partition]
	batch := ResendBatch{ID: job.ID, Partition: partition, Held: maps.Clone(job.Next), From: records[0].Offset, FirstAt: records[0].Timestamp}
	batch.Next = batch.From
	for _, record := range records {
		if ctx.Err() != nil {
			break
		}
		if record.Offset >= end { // Tới điểm dừng: bản từ đây không thuộc lần gửi lại.
			batch.Next = end
			break
		}
		if r.link.dead() {
			return r.lost(ctx, fmt.Errorf("SIEM đóng kết nối: %w", r.link.cause()))
		}
		m, err := alertcontract.Decode(record)
		inRange := !job.ByTime || !record.Timestamp.Before(job.From) && record.Timestamp.Before(job.To)
		switch {
		case err != nil: // Luồng chính đã đếm bản sai hợp đồng; ở đây chỉ ghi log.
			r.options.Log.WarnContext(ctx, "bỏ qua bản tin cảnh báo sai hợp đồng khi gửi lại",
				"partition", record.Partition, "offset", record.Offset, "err", err)
		case !inRange || m.Severity < job.MinSeverity:
		default:
			// Cùng hàm dựng dòng với luồng chính, nên bản gửi lại mang đúng ID cũ.
			if err := r.link.write(Frame(AlertMessage(m, r.options.Hostname)), r.options.WriteTimeout); err != nil {
				return r.lost(ctx, err)
			}
			batch.Written++
			r.metrics.lines.WithLabelValues(streamResend).Inc()
			if record.Offset >= held {
				batch.Fresh++
				batch.Until = record.Timestamp
			}
		}
		batch.Next = record.Offset + 1
	}
	if batch.Next == batch.From && batch.From < end {
		return nil // Dừng trước khi xử lý được bản nào.
	}
	if r.link.dead() {
		return r.lost(ctx, fmt.Errorf("SIEM đóng kết nối trong lúc ghi: %w", r.link.cause()))
	}
	batch.At = r.options.Now()
	batch.Moved = maps.Clone(job.Next)
	batch.Moved[partition] = max(held, batch.Next)
	commit, cancel := detach(ctx, quarter)
	defer cancel()
	running, err := r.store.Save(commit, batch)
	if err != nil || !running {
		r.forget() // Không biết kho giữ gì: không xác nhận dòng nào theo chỗ đọc này.
		return err
	}
	r.cursor[partition] = batch.Next
	r.held = batch.Moved // Kho giờ giữ đúng giá trị này.
	if batch.Written > 0 {
		pace := r.paceAt
		if now := r.options.Now(); pace.Before(now) {
			pace = now
		}
		r.paceAt = pace.Add(time.Duration(batch.Written) * time.Second / time.Duration(r.options.ResendRate))
	}
	if batch.Next >= end || batch.Next != records[len(records)-1].Offset+1 {
		r.closeReader() // Partition đã xong, hoặc dừng giữa lô: dựng lại client ở đúng chỗ.
	}
	return nil
}
