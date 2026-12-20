package agentsim

import (
	"context"
	"net"
	"sync"
	"time"
)

// networkPollInterval: chu kỳ bộ theo dõi hỏi giao diện mạng. Một giây đủ
// nhanh so với bước đầu 1 giây ±20% của lịch Q34 mà tín hiệu dẫn tới.
const networkPollInterval = time.Second

// networkWatcher phát tín hiệu "mạng hoạt động trở lại" (kế hoạch Q46) cho
// mọi Agent của chế độ tải chạy trong cùng tiến trình. EDR Agent thật nhận
// thông báo đổi giao diện mạng của Windows; Agent giả lập trong container
// hỏi danh sách giao diện mỗi giây: bài thử ngắt mạng tháo container khỏi
// mạng Compose (giao diện biến mất) rồi gắn lại (giao diện có địa chỉ mới).
// Không có tín hiệu này, Agent đã thất bại 10 lần trong lúc mất mạng sẽ nghỉ
// thêm 5 phút sau khi mạng đã trở lại.
type networkWatcher struct {
	// up: hỏi máy có mạng không; mặc định hasRoutableInterface, test thay.
	up func() bool
	// mu giữ subs và last khi Agent đăng ký trong lúc bộ theo dõi đang chạy.
	mu sync.Mutex
	// subs: kênh tín hiệu của từng Agent, mỗi kênh chứa tối đa một tín hiệu.
	subs []chan struct{}
	// last: kết quả lượt hỏi trước; known false khi chưa hỏi lượt nào.
	last, known bool
}

// newNetworkWatcher tạo bộ theo dõi chưa chạy.
//
// Tham số:
//   - up: hàm trả true khi máy có mạng (hasRoutableInterface ở chạy thật).
func newNetworkWatcher(up func() bool) *networkWatcher {
	return &networkWatcher{up: up}
}

// subscribe đăng ký một Agent nhận tín hiệu.
//
// Trả kênh đặt vào Config.NetworkUp của Agent; không bao giờ đóng.
func (w *networkWatcher) subscribe() <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	// Sức chứa 1: Agent đang không chờ (đang gửi) vẫn thấy tín hiệu ở lần chờ
	// sau, mà bộ theo dõi không phải đợi Agent đọc.
	ch := make(chan struct{}, 1)
	w.subs = append(w.subs, ch)
	return ch
}

// poll hỏi trạng thái mạng một lần; mất mạng rồi có lại thì phát tín hiệu
// cho mọi Agent. Lượt đầu chỉ ghi nhận trạng thái.
func (w *networkWatcher) poll() {
	up := w.up()
	w.mu.Lock()
	defer w.mu.Unlock()
	returned := w.known && !w.last && up
	w.last, w.known = up, true
	if !returned {
		return
	}
	for _, ch := range w.subs {
		select {
		case ch <- struct{}{}:
		default: // Đã có tín hiệu chưa đọc: một tín hiệu là đủ.
		}
	}
}

// run hỏi mạng mỗi networkPollInterval tới khi ctx huỷ.
//
// Tham số:
//   - ctx:   huỷ thì dừng.
//   - clock: đồng hồ để chờ giữa hai lượt hỏi (Config.Clock).
func (w *networkWatcher) run(ctx context.Context, clock Clock) {
	for {
		w.poll()
		select {
		case <-ctx.Done():
			return
		case <-clock.After(networkPollInterval):
		}
	}
}

// hasRoutableInterface cho biết máy có ít nhất một giao diện mạng đang bật,
// không phải loopback, có địa chỉ: điều kiện tối thiểu để nối được Gateway.
// Lỗi đọc danh sách giao diện coi như có mạng, để lỗi đọc không tự tạo tín
// hiệu giả mỗi khi đọc lại được.
func hasRoutableInterface() bool {
	ifaces, err := net.Interfaces()
	if err != nil {
		return true
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if addrs, err := iface.Addrs(); err == nil && len(addrs) > 0 {
			return true
		}
	}
	return false
}
