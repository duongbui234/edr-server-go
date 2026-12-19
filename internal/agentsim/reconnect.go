package agentsim

import (
	"context"
	"errors"
	"log/slog"
	randv2 "math/rand/v2"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Bước đầu của lịch thử lại Q34 (06.1, "Lỗi và hành vi reconnect"): chờ 1
// giây, cộng trừ 20% để các Máy cùng bị đóng phiên không nối lại cùng lúc.
// Các bước sau (nhân đôi tới 60 giây) thuộc ticket 04 của Phase 2.
const (
	// retiredQueueBaseDelay: thời gian chờ gốc trước lần nối lại đầu tiên.
	retiredQueueBaseDelay = time.Second
	// retiredQueueJitter: biên jitter mỗi phía, 20% của thời gian chờ gốc.
	retiredQueueJitter = retiredQueueBaseDelay / 5
)

// Connect mở phiên như OpenSession và tự xử lý lý do đóng phiên mà Agent sửa
// được tại chỗ: QUEUE_EPOCH_RETIRED (06.1, "Hàng đợi đã nghỉ"). Server báo
// hàng đợi của Hello đã nghỉ, thường vì Máy khôi phục ảnh đĩa cũ sau khi
// Agent đã chuyển sang hàng đợi khác. Agent không gửi lại hàng đợi đó: bỏ các
// bản ghi chưa Ack, tạo hàng đợi mới đánh số từ 1, ghi log số bản ghi bỏ
// lại, chờ bước đầu của lịch thử lại rồi nối lại một lần.
//
// Tham số giống OpenSession:
//   - ctx: sống suốt phiên; huỷ trong lúc chờ thì Connect trả ctx.Err().
//   - cfg: địa chỉ Gateway, CA, proxy; cfg.Log nhận dòng log bỏ hàng đợi,
//     cfg.Sleep thay đồng hồ thật khi test.
//   - id:  định danh đã đăng ký.
//   - st:  trạng thái máy giả lập; NewQueue thay hàng đợi trong đó.
//
// Trả phiên đã nhận HelloResult. Lỗi: mọi lỗi khác của OpenSession trả
// nguyên (kể cả *SessionClosedError với lý do khác, để phía gọi quyết định);
// lỗi SQLite khi tạo hàng đợi mới; ctx.Err() khi bị huỷ lúc chờ; lỗi của
// lần nối lại (nếu server lại báo QUEUE_EPOCH_RETIRED với hàng đợi vừa tạo
// thì có lỗi phía server, Connect không thử tiếp).
func Connect(ctx context.Context, cfg Config, id Identity, st *State) (*Session, error) {
	session, err := OpenSession(ctx, cfg, id, st)
	var closed *SessionClosedError
	if !errors.As(err, &closed) || closed.Reason != uplinkv1.CloseReason_CLOSE_REASON_QUEUE_EPOCH_RETIRED {
		return session, err
	}
	dropped, err := st.NewQueue(ctx)
	if err != nil {
		return nil, err
	}
	logger := cfg.Log
	if logger == nil {
		logger = slog.Default()
	}
	// Số bản ghi bỏ lại là dữ liệu mất hẳn: server đã ghi khoảng loại 2
	// (QUEUE_RECREATED) cho hàng đợi này khi nó nghỉ, còn log này cho người
	// vận hành Máy biết phía agent mất bao nhiêu.
	logger.WarnContext(ctx, "server báo hàng đợi đã nghỉ; bỏ hàng đợi cũ, tạo hàng đợi mới",
		"agent_id", id.AgentID, "dropped_records", dropped)
	// Gateway không kèm retry_after cho lý do này, nhưng nếu có thì không
	// nối lại sớm hơn server yêu cầu.
	wait := max(retiredQueueDelay(randv2.Float64()), closed.RetryAfter) // #nosec G404 -- jitter thời điểm nối lại, không phải bí mật.
	sleep := cfg.Sleep
	if sleep == nil {
		sleep = sleepContext
	}
	if err := sleep(ctx, wait); err != nil {
		return nil, err
	}
	return OpenSession(ctx, cfg, id, st)
}

// retiredQueueDelay tính thời gian chờ trước lần nối lại đầu tiên từ số
// ngẫu nhiên r trong [0, 1): r=0 cho 0,8 giây, r=0,5 cho 1 giây, r tiến tới
// 1 cho gần 1,2 giây. Tách khỏi nguồn ngẫu nhiên để test kiểm được biên.
func retiredQueueDelay(r float64) time.Duration {
	return retiredQueueBaseDelay - retiredQueueJitter + time.Duration(r*float64(2*retiredQueueJitter))
}

// sleepContext chờ d bằng đồng hồ thật. Trả nil khi hết d, ctx.Err() khi ctx
// bị huỷ trước (lệnh bị dừng bằng Ctrl-C hoặc test kết thúc).
func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
