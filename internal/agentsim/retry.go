package agentsim

import (
	"context"
	"time"
)

// Tham số lịch thử lại Q34 (kế hoạch Phase 2; 06.1 "Hàng đợi simulator"):
// lỗi tạm thời chờ từ 1 giây, gấp đôi mỗi lần, jitter ±20%, trần 60 giây
// cho thời gian Agent tự tính; sau 10 lần thất bại liên tiếp trong một đợt
// thì báo suy giảm, nghỉ 5 phút rồi bắt đầu đợt mới. Luôn chờ ít nhất
// retry_after_ms của server.
const (
	// retryBase: thời gian chờ gốc sau lần thất bại đầu tiên của đợt; cũng là
	// thời gian chờ gốc sau tín hiệu mạng phục hồi (Q46).
	retryBase = time.Second
	// retryCap: trần thời gian chờ Agent tự tính, áp cả trước và sau jitter.
	// retry_after_ms của server có thể dài hơn; khi đó chờ theo server.
	retryCap = 60 * time.Second
	// retryJitter: biên jitter mỗi phía, tính theo tỉ lệ thời gian gốc, để
	// các Máy cùng gặp lỗi không thử lại cùng một lúc.
	retryJitter = 0.2
	// retryRoundAttempts: số lần thất bại liên tiếp của một đợt; tới số này
	// thì báo suy giảm và nghỉ retryRest.
	retryRoundAttempts = 10
	// retryRest: kỳ nghỉ sau một đợt thất bại, trước khi tự bắt đầu đợt mới.
	retryRest = 5 * time.Minute
)

// Clock là đồng hồ simulator dùng mỗi khi phải chờ: lịch thử lại Q34 và nhịp
// gửi bù (CODING_STANDARDS: đồng hồ tiêm vào). Lab dùng đồng hồ thật; test
// tiêm đồng hồ điều khiển được để không chờ thật và đọc được thời gian chờ.
type Clock interface {
	// Now trả giờ hiện tại.
	Now() time.Time
	// After trả kênh nhận một giá trị khi đã qua d, như time.After.
	After(d time.Duration) <-chan time.Time
}

// realClock là Clock bằng đồng hồ hệ thống.
type realClock struct{}

// Now trả time.Now().
func (realClock) Now() time.Time { return time.Now() }

// After trả time.After(d). Từ Go 1.23, hẹn giờ không còn ai giữ được thu hồi
// kể cả khi chưa bắn, nên không rò khi phía chờ bỏ đi vì ctx bị huỷ.
func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// retryStep là việc phải làm sau một lần thất bại tạm thời.
type retryStep struct {
	// Wait: thời gian chờ trước lần thử kế tiếp, đã gồm jitter, trần và
	// retry_after_ms của server.
	Wait time.Duration
	// Degraded: lần thất bại này là lần thứ 10 của đợt; Wait là kỳ nghỉ 5
	// phút và phía gọi báo suy giảm.
	Degraded bool
}

// retrySchedule giữ lịch thử lại Q34 của một Agent: đếm số lần thất bại liên
// tiếp trong đợt hiện tại. Không an toàn cho nhiều goroutine; mỗi vòng gửi
// (Deliver) giữ một lịch riêng.
type retrySchedule struct {
	// failures: số lần thất bại liên tiếp của đợt hiện tại, 0..9.
	failures int
	// random: nguồn số ngẫu nhiên trong [0, 1) cho jitter; test tiêm giá
	// trị cố định để kiểm biên.
	random func() float64
}

// newRetrySchedule tạo lịch ở đầu đợt.
//
// Tham số:
//   - random: nguồn số ngẫu nhiên trong [0, 1) (Config.Random); không nil.
func newRetrySchedule(random func() float64) *retrySchedule {
	return &retrySchedule{random: random}
}

// failed ghi một lần thất bại tạm thời và trả thời gian chờ trước lần thử kế
// tiếp. Lần 1–9 của đợt chờ min(1 s × 2^(n−1), 60 s) nhân hệ số jitter trong
// [0,8; 1,2), kẹp lại về 60 s; lần thứ 10 báo suy giảm, nghỉ 5 phút và đợt
// sau bắt đầu lại từ lần 1. Mọi bước đều chờ ít nhất retryAfter.
//
// Tham số:
//   - retryAfter: retry_after_ms server gửi kèm lỗi (Reject RETRY_LATER,
//     SessionClosed); 0 khi server không yêu cầu.
//
// Trả bước phải làm; không lỗi.
func (r *retrySchedule) failed(retryAfter time.Duration) retryStep {
	r.failures++
	if r.failures >= retryRoundAttempts {
		r.failures = 0 // Hết kỳ nghỉ là đợt mới.
		return retryStep{Wait: max(retryRest, retryAfter), Degraded: true}
	}
	// Dịch tối đa 8 bit (lần 9: 256 s) nên không tràn; kẹp trần trước
	// jitter để jitter vẫn rải đều quanh trần thay vì quanh số đã vượt trần.
	base := min(retryBase<<(r.failures-1), retryCap)
	return retryStep{Wait: max(min(jittered(base, r.random()), retryCap), retryAfter)}
}

// succeeded đưa lịch về đầu đợt sau khi server nhận lô (mốc tiến) hoặc sau
// khi đã dậy sớm vì mạng phục hồi.
func (r *retrySchedule) succeeded() {
	r.failures = 0
}

// jittered nhân base với hệ số trong [1 − retryJitter, 1 + retryJitter) chọn
// theo x. x = 0 cho 0,8 × base; x = 0,5 cho đúng base; x tiến tới 1 cho gần
// 1,2 × base. Tách khỏi nguồn ngẫu nhiên để test kiểm được biên.
//
// Tham số:
//   - base: thời gian gốc.
//   - x:    số ngẫu nhiên trong [0, 1).
func jittered(base time.Duration, x float64) time.Duration {
	return time.Duration(float64(base) * (1 - retryJitter + 2*retryJitter*x))
}

// waitRetry chờ theo một bước của lịch Q34 (kế hoạch Q34, Q46). Trong lúc
// chờ, một tín hiệu mạng phục hồi đánh thức Agent sớm: Agent chờ thêm jitter
// của bước đầu (1 giây ±20%) tính từ lúc có tín hiệu, để các Máy cùng mất
// mạng không nối lại đồng loạt, nhưng không sớm hơn retry_after_ms tính từ
// lúc bắt đầu chờ và không muộn hơn hạn chờ ban đầu. Chỉ tín hiệu đầu tiên
// trong một lần chờ có tác dụng. Phiên đang giữ mà đóng thì thôi chờ ngay, vì
// lý do đóng có thể buộc Agent dừng.
//
// Tham số:
//   - ctx:        huỷ thì thôi chờ.
//   - clock:      đồng hồ (Config.Clock).
//   - networkUp:  mỗi giá trị nhận được là một lần mạng hoạt động trở lại
//     (Config.NetworkUp); nil khi không có nguồn tín hiệu. Không đóng kênh:
//     kênh đã đóng luôn sẵn sàng, mọi lần chờ sẽ rút về jitter.
//   - ended:      đóng khi phiên đang giữ kết thúc (frameReader.ended); nil
//     khi không còn phiên nào mở.
//   - random:     nguồn số ngẫu nhiên cho jitter sau tín hiệu.
//   - step:       bước do retrySchedule.failed trả.
//   - retryAfter: retry_after_ms server yêu cầu; 0 khi không có.
//
// Trả wokeEarly = true khi tín hiệu mạng làm Agent dậy trước hạn ban đầu
// (phía gọi bắt đầu đợt mới); (false, nil) khi chờ đủ hoặc phiên vừa đóng;
// ctx.Err() khi bị huỷ.
func waitRetry(ctx context.Context, clock Clock, networkUp, ended <-chan struct{}, random func() float64, step retryStep, retryAfter time.Duration) (bool, error) {
	start := clock.Now()
	timer := clock.After(step.Wait)
	select {
	case <-timer:
		return false, nil
	case <-ended:
		return false, nil
	case <-ctx.Done():
		return false, ctx.Err()
	case <-networkUp:
	}
	now := clock.Now()
	deadline := start.Add(step.Wait)
	// Sau tín hiệu vẫn có jitter; không sớm hơn retry_after của server và
	// không muộn hơn lịch cũ (tín hiệu không được làm Agent chờ lâu hơn).
	wake := now.Add(jittered(retryBase, random()))
	wake = maxTime(wake, start.Add(retryAfter))
	wake = minTime(wake, deadline)
	select {
	case <-clock.After(wake.Sub(now)):
		return wake.Before(deadline), nil
	case <-ended:
		return false, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// maxTime trả mốc muộn hơn trong a và b.
func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// minTime trả mốc sớm hơn trong a và b.
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
