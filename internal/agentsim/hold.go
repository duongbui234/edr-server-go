package agentsim

import (
	"context"
	"errors"
	"sync"
	"time"
)

// holdStatusEvery: chu kỳ gửi Status khi giữ phiên. Agent Management coi số đo
// quá 90 giây là "Chưa có số liệu", nên phải ngắn hơn. Mỗi Status cũng chờ
// Ack, nên đây là lúc Agent không có dữ liệu nhận ra mạng đã đứt im lặng: khi
// đó TCP không báo lỗi và heartbeat không có trả lời. Khi luồng STATUS đã dừng
// (Gateway không nhận Status) thì không còn Status nào chờ Ack, nên Agent chỉ
// nhận ra ở lô dữ liệu kế tiếp hay khi TCP tự bỏ kết nối.
const holdStatusEvery = time.Minute

// Hold giữ một phiên lâu dài như EDR Agent thật: mở phiên, gửi hết hàng đợi
// (telemetry, cảnh báo tại máy, lịch sử bảo vệ, kết quả lệnh) và một Status,
// rồi ở lại nghe Gateway. Có cfg.Commands thì nhận và làm lệnh của server; có
// thêm cfg.Policy thì nhận policy và quét theo lịch; có thêm cfg.Files thì có đĩa
// giả, khu cách ly và chặn ứng dụng (LLD 9.4). Bản ghi mới xếp qua
// State.Enqueue được gửi ngay, Status gửi lại mỗi holdStatusEvery. Mất kết nối
// hay lỗi tạm thời thì nối lại theo lịch Q34 như Deliver, kể cả khi phiên bị
// đóng lúc Agent không gửi gì.
//
// Tham số:
//   - ctx:   huỷ thì đóng phiên và trả về; bản ghi chưa Ack ở lại hàng đợi.
//   - cfg:   như Deliver. Đặt ReplyTimeout dương: 0 thì mạng đứt im lặng làm
//     Agent chờ Ack mãi mà không nối lại.
//   - id:    định danh đã đăng ký.
//   - st:    trạng thái máy giả lập; phải là chính State mà phía gọi xếp bản
//     ghi, vì tín hiệu có bản ghi mới nằm trong bộ nhớ.
//   - ready: gọi đúng một lần, sau lần gửi hết hàng đợi đầu tiên, với số đã
//     gửi; nil thì bỏ qua. Lỗi của nó dừng Hold.
//
// Trả nil khi ctx bị huỷ; lỗi vĩnh viễn như Deliver, gồm lý do đóng phiên mà
// Agent không được nối lại (CERT_REVOKED được ghi vào st để lần chạy sau cũng
// dừng); lỗi của ready; lỗi ngay khi có cfg.Policy mà thiếu cfg.Commands, hoặc có
// cfg.Files mà thiếu cfg.Policy.
func Hold(ctx context.Context, cfg Config, id Identity, st *State, ready func(DeliverReport) error) error {
	if cfg.Policy != nil && cfg.Commands == nil {
		return errors.New("nhận policy cần bộ quét: đặt Config.Commands cùng Config.Policy")
	}
	if cfg.Files != nil && cfg.Policy == nil {
		return errors.New("khu cách ly cần danh sách ngoại lệ từ policy: đặt Config.Policy cùng Config.Files")
	}
	if cfg.Commands != nil {
		cfg.runner = newCommandRunner(cfg, st)
		cfg.policy = cfg.runner.policy
		// Bộ quét chạy tiếp khi mất mạng nên sống theo Hold, không theo phiên.
		runCtx, stop := context.WithCancel(ctx)
		var running sync.WaitGroup
		running.Go(func() { cfg.runner.run(runCtx) })
		if cfg.runner.files != nil {
			running.Go(func() { cfg.runner.files.serveRequests(runCtx) })
		}
		defer running.Wait()
		defer stop()
	}
	sender := newUplinkSender(cfg, id, st)
	sender.extra = holdStreams
	defer sender.close()
	var (
		withStatus = true           // Phiên vừa mở hay tới chu kỳ: gửi kèm Status.
		statusDue  <-chan time.Time // Hẹn giờ của Status kế tiếp.
	)
	for {
		if err := sender.send(ctx, withStatus); err != nil {
			if ctx.Err() != nil {
				return nil // Dừng theo yêu cầu, không phải lỗi.
			}
			return rememberRevocation(ctx, st, err)
		}
		// Server vừa trả lời đủ nên đợt thất bại đã hết. Không đặt lại thì mười
		// lần mất kết nối rải trong nhiều ngày cũng thành "suy giảm".
		sender.schedule.succeeded()
		if ready != nil {
			report, err := sender.total(ctx)
			if err == nil {
				err = ready(report)
			}
			if err != nil {
				return err
			}
			ready = nil
		}
		if withStatus {
			statusDue = cfg.clock().After(holdStatusEvery)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-st.queued:
			withStatus = false
		case <-statusDue:
			withStatus = true
		case <-sender.session.frames.ended:
			// Vòng send đọc lý do đóng rồi dừng hoặc nối lại.
			withStatus = true
		}
	}
}
