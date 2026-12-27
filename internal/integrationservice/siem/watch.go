package siem

// Vòng theo dõi (06.22 mục 8): mỗi 10 giây tính phần còn chờ SIEM, ghi "hỏng từ lúc nào" và
// xếp cảnh báo hệ thống vào alert_outbox.
//
// Nó chạy ở goroutine riêng và không cần khoá gửi, nên luồng gửi kẹt lúc nối, lúc ghi, lúc
// đọc topic hay lúc chờ khoá thì các số vẫn mới. Nó không tin lời tự khai của luồng gửi:
// còn bản chờ mà vị trí đứng yên, hay luồng không ghi nhịp, thì cũng là hỏng.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

// Các mốc của mục 8 và 13. Đồng hồ được tiêm qua LoopOptions.Now, nên test đẩy giờ chứ
// không đặt lại các mốc này.
const (
	defaultMonitorEvery = 10 * time.Second   // Nhịp của vòng theo dõi.
	unreachableAfter    = 15 * time.Minute   // Hỏng liền từng này thì báo mức Trung bình.
	healthyAfter        = 5 * time.Minute    // Nối liền từng này mới được coi là đã khoẻ.
	backlogAfter        = 5 * 24 * time.Hour // Bản chờ già từng này thì báo mức Cao; topic xoá ở 7 ngày.
	backlogClearedBelow = 24 * time.Hour     // Không còn bản chờ già hơn mức này thì đợt tồn đã hết.
	stallAfter          = 2 * time.Minute    // Luồng gửi không ghi nhịp, hay không tiến, quá mức này là kẹt.
	faultAfter          = 30 * time.Second   // Trục trặc liền từng này mới kết luận, để một lần chậm không thành báo động.
	gapKept             = 7 * 24 * time.Hour // Khoảng đã đóng lâu hơn thì topic không còn bản nào của nó.
	resendKept          = 30 * 24 * time.Hour
	oneReadTimeout      = 5 * time.Second  // Hạn đọc một bản ghi để lấy giờ của nó.
	watchCallTimeout    = 10 * time.Second // Hạn mỗi lần gọi kho của một lượt.
)

// Backlog là phần kho mà vòng theo dõi đọc trước khi hỏi topic.
type Backlog struct {
	Enabled     bool            // Công tắc đang bật. Tắt thì không xét (mục 8).
	EnabledAt   time.Time       // Giờ bật gần nhất: luồng chưa kịp ghi nhịp thì tính từ đây.
	Applied     bool            // Luồng gửi đã áp đúng lần bật này, nên Positions là của nó.
	Connected   bool            // Luồng khai đang có kết nối.
	Beat        time.Time       // Nhịp gần nhất của luồng gửi (updated_at); zero khi chưa lần nào.
	LastSentAt  time.Time       // Lần gần nhất ghi được một dòng.
	TopicID     [16]byte        // Topic của Positions.
	Positions   map[int32]int64 // partition → next_offset.
	Unconfirmed time.Time       // first_at cũ nhất của dòng luồng chính chưa được SIEM xác nhận; zero khi không có.
}

// Observation là điều vòng theo dõi thấy ở một lượt.
type Observation struct {
	At      time.Time // Giờ của lượt này theo đồng hồ tiêm vào.
	Counted bool      // Đã đếm được phần chờ; false thì giữ số cũ.
	Pending int64     // Số bản tin trên topic chưa xử lý.
	Oldest  time.Time // Giờ của phần chờ cũ nhất đọc được; zero khi không có gì chờ.
	Unread  bool      // Có bản chờ mà không đọc được, nên Oldest có thể còn thiếu.
	Suspect bool      // Có trục trặc nhưng chưa đủ lượt để kết luận: chưa đổi gì theo hướng nào.
	Fault   string    // Mã kẹt đã kết luận; rỗng khi không có.
	Since   time.Time // Lúc bắt đầu kẹt, thành down_since.
}

// Health là dòng tình trạng đang khoá, cộng công tắc của cấu hình.
type Health struct {
	Enabled            bool      // Công tắc đọc trong cùng giao dịch, sau khi đã khoá dòng tình trạng.
	Connected          bool      // Đang có kết nối.
	UpSince            time.Time // Nối liền từ lúc nào.
	DownSince          time.Time // Hỏng từ lúc nào; zero khi đang khoẻ.
	LastErrorAt        time.Time // Giờ lỗi gần nhất.
	LastCleanCloseAt   time.Time // Giờ SIEM xác nhận gần nhất bằng một lần đóng sạch.
	AlertedUnreachable bool      // Đã báo "không gửi được" cho đợt hỏng này.
	AlertedBacklog     bool      // Đã báo "sắp mất" cho đợt tồn này.
	Pending            int64     // Số chờ của lượt trước.
	Oldest             time.Time // Bản chờ cũ nhất của lượt trước.
	Fault              string    // Mã kẹt đang ghi.
}

// Verdict là phần của dòng tình trạng mà vòng theo dõi ghi lại, và các cảnh báo phải xếp
// hàng trong cùng giao dịch.
type Verdict struct {
	DownSince          time.Time
	AlertedUnreachable bool
	AlertedBacklog     bool
	Pending            int64
	Oldest             time.Time
	Fault              string   // Khác rỗng thì cũng ghi vào lỗi gần nhất.
	Alerts             []string // Loại cảnh báo hệ thống cần xếp vào alert_outbox.
}

// HealthStore là phần kho của vòng theo dõi. Nó dùng pool, không cần khoá gửi: nhiều bản
// cùng chạy thì mỗi lần đổi cờ vẫn chỉ xếp một cảnh báo.
type HealthStore interface {
	// Backlog đọc công tắc, vị trí và nhịp của luồng gửi, ở cùng một thời điểm. Chưa khai SIEM
	// thì trả giá trị rỗng.
	Backlog(ctx context.Context) (Backlog, error)
	// Judge mở một giao dịch, khoá dòng tình trạng, đưa nó cho judge, rồi ghi kết quả và xếp
	// các cảnh báo với giờ at. Trả kết quả đã ghi; chưa khai SIEM thì không gọi judge.
	Judge(ctx context.Context, at time.Time, judge func(Health) Verdict) (Verdict, error)
	// Prune xoá khoảng đã đóng trước gapsBefore và lần gửi lại đã kết thúc trước resendsBefore.
	Prune(ctx context.Context, gapsBefore, resendsBefore time.Time) error
}

// judge là các quy tắc của mục 8, không đụng kho hay mạng. h là dòng tình trạng đang khoá, o
// là điều vừa thấy.
func judge(h Health, o Observation) Verdict {
	v := Verdict{DownSince: h.DownSince, AlertedUnreachable: h.AlertedUnreachable, AlertedBacklog: h.AlertedBacklog,
		Pending: h.Pending, Oldest: h.Oldest, Fault: h.Fault}
	if !h.Enabled { // SIEM đang tắt không bị coi là hỏng; không có gì đang chờ nó.
		v.Pending, v.Oldest, v.Fault = 0, time.Time{}, ""
		return v
	}
	switch {
	case o.Counted && !o.Unread:
		v.Pending, v.Oldest = o.Pending, o.Oldest
	case o.Counted:
		// Biết có bản chờ mà không đọc được giờ: không bao giờ coi là không chờ gì. Lấy mốc cũ
		// nhất đang biết, ít nhất là từ lúc này.
		v.Pending, v.Oldest = o.Pending, earliest(h.Oldest, o.Oldest, o.At)
	default: // Không hỏi được topic: số cũ giữ nguyên và vẫn già đi.
		v.Oldest = earliest(h.Oldest, o.Oldest)
	}
	if !o.Suspect {
		v.Fault = o.Fault
	}

	if o.Fault != "" && v.DownSince.IsZero() {
		v.DownSince = o.Since
	}
	// SIEM đã xác nhận, bằng một lần đóng sạch, sau lần lỗi gần nhất: đợt hỏng đang lui. Máy
	// chủ không đóng theo không bao giờ đạt điều này.
	acknowledged := v.Fault == "" && h.Connected && h.LastCleanCloseAt.After(latest(v.DownSince, h.LastErrorAt))
	// Khoẻ lại khi còn thêm điều kiện nối liền đủ lâu; đứt nhanh hơn mốc đó thì vẫn là đợt cũ.
	if acknowledged && !o.Suspect && !h.UpSince.IsZero() && o.At.Sub(h.UpSince) >= healthyAfter {
		v.DownSince, v.AlertedUnreachable = time.Time{}, false
	}
	// Đang chờ đủ 5 phút để được coi là khoẻ thì chưa báo: hỏng dưới 15 phút không có cảnh báo.
	// Đứt lại trước đó thì báo ngay, vì down_since vẫn là của đợt cũ.
	if !v.DownSince.IsZero() && !v.AlertedUnreachable && !acknowledged && o.At.Sub(v.DownSince) >= unreachableAfter {
		v.AlertedUnreachable = true
		v.Alerts = append(v.Alerts, alertcontract.KindSIEMUnreachable)
	}
	if !v.Oldest.IsZero() && o.At.Sub(v.Oldest) >= backlogAfter && !v.AlertedBacklog {
		v.AlertedBacklog = true
		v.Alerts = append(v.Alerts, alertcontract.KindSIEMBacklog)
	}
	if v.Oldest.IsZero() || o.At.Sub(v.Oldest) < backlogClearedBelow {
		v.AlertedBacklog = false
	}
	return v
}

// earliest trả mốc sớm nhất trong các mốc khác zero; zero khi mọi mốc đều zero.
func earliest(times ...time.Time) time.Time {
	var out time.Time
	for _, t := range times {
		if !t.IsZero() && (out.IsZero() || t.Before(out)) {
			out = t
		}
	}
	return out
}

// latest trả mốc muộn nhất; zero khi mọi mốc đều zero.
func latest(times ...time.Time) time.Time {
	var out time.Time
	for _, t := range times {
		if t.After(out) {
			out = t
		}
	}
	return out
}

// watcher là trạng thái trong bộ nhớ của vòng theo dõi. Mất nó chỉ làm việc nhận ra một chỗ
// kẹt chậm lại vài lượt: mọi thứ quyết định cảnh báo nằm trong kho.
type watcher struct {
	*Loop
	admin *kgo.Client // Client hỏi đầu và cuối topic; nil khi chưa cần.

	suspectAt time.Time // Lượt đầu của chuỗi lượt liền nhau thấy trục trặc; zero khi lượt trước không có.
	since     time.Time // Lúc trục trặc đó bắt đầu, có thể sớm hơn lượt đầu thấy nó.
	// suspectBeat là nhịp đứng yên của chuỗi trục trặc hiện tại, zero với trục trặc khác. Nhịp
	// đổi nghĩa là luồng vẫn sống, nên chuỗi tính lại: hai lần chậm một nhịp cách xa nhau không
	// được cộng thành một lần kẹt, ví dụ khi đồng hồ máy vừa nhảy.
	suspectBeat time.Time

	// Từ idleSince luồng khai đang nối, còn bản chờ, mà vị trí và giờ ghi dòng cuối không đổi.
	idleSince time.Time
	idleAt    map[int32]int64
	idleSent  time.Time

	peeked map[int32]peek // Giờ của bản ghi đã đọc, mỗi partition một: vị trí đứng yên thì không đọc lại.
}

// peek là giờ trên topic của một bản ghi đã đọc.
type peek struct {
	topicID [16]byte
	offset  int64
	at      time.Time
}

// runMonitor chạy vòng theo dõi tới khi ctx bị huỷ. Một lượt hỏng chỉ ghi log: lượt sau làm
// lại từ đầu.
func (l *Loop) runMonitor(ctx context.Context) {
	w := &watcher{Loop: l, peeked: map[int32]peek{}}
	defer func() {
		if w.admin != nil {
			w.admin.Close()
		}
	}()
	ticker := time.NewTicker(l.options.MonitorEvery)
	defer ticker.Stop()
	for {
		if err := w.tick(ctx); err != nil && ctx.Err() == nil {
			l.options.Log.WarnContext(ctx, "vòng theo dõi SIEM", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// tick là một lượt: đọc kho, hỏi topic, rồi đổi tình trạng và xếp cảnh báo trong một giao
// dịch. Trả lỗi khi kho không đọc hay ghi được.
func (w *watcher) tick(ctx context.Context) error {
	call, cancel := context.WithTimeout(ctx, watchCallTimeout)
	backlog, err := w.store.Health().Backlog(call)
	cancel()
	if err != nil {
		return err
	}
	seen := w.observe(ctx, backlog)
	call, cancel = context.WithTimeout(ctx, watchCallTimeout)
	defer cancel()
	verdict, err := w.store.Health().Judge(call, seen.At, func(h Health) Verdict { return judge(h, seen) })
	if err != nil {
		return err
	}
	w.metrics.pending.Set(float64(verdict.Pending))
	w.metrics.watched.Inc()
	if len(verdict.Alerts) > 0 {
		w.options.Log.WarnContext(ctx, "xếp cảnh báo hệ thống về SIEM", "kinds", verdict.Alerts)
		select {
		case w.alertWake <- struct{}{}:
		default: // Vòng gửi đã được báo.
		}
	}
	return w.store.Health().Prune(call, seen.At.Add(-gapKept), seen.At.Add(-resendKept))
}

// observe tính phần chờ và tìm chỗ kẹt. Không ghi gì.
func (w *watcher) observe(ctx context.Context, b Backlog) Observation {
	o := Observation{At: w.options.Now()}
	if !b.Enabled {
		w.suspectAt, w.idleSince = time.Time{}, time.Time{}
		return o
	}
	var fault string
	var since, stale time.Time // stale: nhịp cũ đang thấy.
	if b.Applied {
		if err := w.count(ctx, b, &o); err != nil {
			w.options.Log.WarnContext(ctx, "không đếm được phần chờ SIEM", "err", err)
			fault, since = contract.CodeTopicUnreadable, o.At
		}
	}
	// Luồng gửi không ghi nhịp: treo ở kho hay broker, hoặc không bản nào giành được khoá gửi.
	// Topic không đọc được là lý do cụ thể hơn nên được ưu tiên.
	if beat := latest(b.Beat, b.EnabledAt); fault == "" && o.At.Sub(beat) > stallAfter {
		fault, since, stale = contract.CodeSenderStalled, beat, beat
	}
	o.Oldest = earliest(o.Oldest, b.Unconfirmed)

	// Đang nối, còn bản chờ, mà không ghi được dòng nào và vị trí không dời: cảnh báo không tới
	// SIEM dù luồng vẫn khai đang gửi.
	switch {
	case !b.Connected || o.Pending == 0 || !maps.Equal(b.Positions, w.idleAt) || !b.LastSentAt.Equal(w.idleSent):
		w.idleSince, w.idleAt, w.idleSent = o.At, maps.Clone(b.Positions), b.LastSentAt
	case o.At.Sub(w.idleSince) > stallAfter && fault == "":
		fault, since = contract.CodeSenderStalled, w.idleSince
	}

	if fault == "" {
		w.suspectAt = time.Time{}
		return o
	}
	if w.suspectAt.IsZero() || !stale.Equal(w.suspectBeat) {
		w.suspectAt, w.since, w.suspectBeat = o.At, since, stale
	}
	if o.At.Sub(w.suspectAt) < faultAfter {
		o.Suspect = true
		return o
	}
	o.Fault, o.Since = fault, w.since
	return o
}

// count điền Counted, Pending, Oldest và Unread của o từ topic. Trả lỗi khi không hỏi được
// topic, hoặc có bản chờ không đọc được.
func (w *watcher) count(ctx context.Context, b Backlog, o *Observation) error {
	head, err := w.askHead(ctx, &w.admin)
	if err != nil {
		return err
	}
	var unread error
	for partition, end := range head.Ends {
		next, known := b.Positions[partition]
		if !known || head.TopicID != b.TopicID {
			next = 0 // Topic tạo lại hay partition mới: luồng gửi sẽ gửi từ đầu.
		}
		next = max(next, head.Starts[partition]) // Phần topic đã xoá do luồng gửi ghi thành khoảng mất.
		if end <= next {
			continue
		}
		o.Pending += end - next
		at, err := w.timeAt(ctx, head.TopicID, partition, next)
		if err != nil {
			o.Unread, unread = true, err
			continue
		}
		o.Oldest = earliest(o.Oldest, at)
	}
	o.Counted = true
	return unread
}

// timeAt trả giờ trên topic của bản ghi ở offset. Trả lỗi khi không đọc được nó trong
// oneReadTimeout, kể cả khi bản ghi hỏng nên lần nào đọc cũng hỏng.
func (w *watcher) timeAt(ctx context.Context, topicID [16]byte, partition int32, offset int64) (time.Time, error) {
	if seen, ok := w.peeked[partition]; ok && seen.topicID == topicID && seen.offset == offset {
		return seen.at, nil
	}
	one, err := openReader(w.options.Brokers, w.options.Topic, topicID, map[int32]int64{partition: offset})
	if err != nil {
		return time.Time{}, err
	}
	defer one.client.Close()
	call, cancel := context.WithTimeout(ctx, oneReadTimeout)
	defer cancel()
	fetches := one.client.PollRecords(call, 1)
	if records := fetches.Records(); len(records) > 0 {
		at := records[0].Timestamp
		w.peeked[partition] = peek{topicID: topicID, offset: offset, at: at}
		return at, nil
	}
	cause := fetches.Err()
	if cause == nil {
		cause = errors.New("broker không trả bản ghi")
	}
	return time.Time{}, fmt.Errorf("đọc bản ghi ở offset %d của partition %d: %w", offset, partition, cause)
}
