package agentsim

import (
	"sync"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// firstSendLog nhớ giờ gửi đầu của lô đang chờ Ack ở mỗi luồng, để thời gian
// Ack đo từ lần gửi đầu (ngưỡng Ack kế hoạch Q33, quyết định của điều phối ở
// lượt sửa cuối Phase 2) chứ không chỉ từ lần gửi cuối.
//
// Lô gửi lại sau RETRY_LATER hay sau khi hết hạn chờ bắt đầu ở cùng số đầu,
// vì Agent chỉ bỏ bản ghi khỏi hàng đợi khi nhận Ack (06.1); số bản ghi của
// lần gửi lại có thể nhiều hơn vì hàng đợi đã có thêm. Vì vậy khoá là số đầu
// lô: cùng số đầu thì giữ giờ cũ, số đầu khác (Ack đã tiến) thì là lô mới.
// Chỉ nhớ một lô mỗi luồng vì mỗi luồng chỉ có một lô chờ Ack (kế hoạch Q22).
//
// Chỉ nằm trong bộ nhớ của tiến trình: tiến trình khởi động lại thì lần gửi
// đầu tính lại từ lần gửi sau khởi động. Có khoá vì ReportStatus và vòng gửi
// sự kiện có thể gọi từ goroutine khác nhau trên cùng một bộ.
type firstSendLog struct {
	// mu: bảo vệ sends.
	mu sync.Mutex
	// sends: lô đang chờ Ack của từng luồng (số đầu và giờ gửi đầu).
	sends map[uplinkv1.Stream]firstSend
}

// firstSend là lô đang chờ Ack của một luồng.
type firstSend struct {
	// seq: số đầu lô (UplinkBatch.first_seq).
	seq int64
	// at: giờ lần gửi đầu của lô bắt đầu ở seq, theo Config.Clock.
	at time.Time
}

// newFirstSendLog tạo bộ chưa có lô nào.
func newFirstSendLog() *firstSendLog {
	return &firstSendLog{sends: map[uplinkv1.Stream]firstSend{}}
}

// sent ghi một lần gửi lô và trả giờ gửi đầu của lô đó.
//
// Tham số:
//   - stream: luồng của lô.
//   - first:  số đầu lô vừa gửi.
//   - at:     giờ ngay trước lần gửi này (Config.Clock).
//
// Trả at khi đây là lần gửi đầu của lô bắt đầu ở first; trả giờ đã nhớ khi
// lô cùng số đầu đã được gửi trước đó mà chưa nhận Ack.
func (l *firstSendLog) sent(stream uplinkv1.Stream, first int64, at time.Time) time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	if prev, ok := l.sends[stream]; ok && prev.seq == first {
		return prev.at // Gửi lại cùng lô: giữ giờ của lần gửi đầu.
	}
	l.sends[stream] = firstSend{seq: first, at: at}
	return at
}
