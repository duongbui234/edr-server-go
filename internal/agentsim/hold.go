package agentsim

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

// holdStatusEvery: chu kỳ gửi Status khi giữ phiên. Agent Management coi số đo
// quá 90 giây là "Chưa có số liệu", nên phải ngắn hơn. Mỗi Status cũng chờ
// Ack, nên đây là lúc Agent không có dữ liệu nhận ra mạng đã đứt im lặng: khi
// đó TCP không báo lỗi và heartbeat không có trả lời. Khi luồng STATUS đã dừng
// (Gateway không nhận Status) thì không còn Status nào chờ Ack, nên Agent chỉ
// nhận ra ở lô dữ liệu kế tiếp hay khi TCP tự bỏ kết nối.
const holdStatusEvery = time.Minute

// holdWatchEvery: nhịp Hold xem tiến trình khác có vừa gỡ Agent hay đăng ký lại Máy trên cùng tệp trạng thái không.
const holdWatchEvery = 500 * time.Millisecond

// errReenrolledElsewhere: lệnh reenroll ở tiến trình khác vừa thay danh tính mà Hold đang dùng.
var errReenrolledElsewhere = errors.New("máy đã đăng ký lại bằng lệnh khác, phiên của bản cài cũ dừng")

// Hold giữ một phiên lâu dài như EDR Agent thật: mở phiên, gửi hết hàng đợi
// (telemetry, cảnh báo tại máy, lịch sử bảo vệ, kết quả lệnh) và một Status,
// rồi ở lại nghe Gateway. Có cfg.Commands thì nhận và làm lệnh của server; có
// thêm cfg.Policy thì nhận policy và quét theo lịch; có thêm cfg.Files thì có đĩa
// giả, khu cách ly và chặn ứng dụng (LLD 9.4). Bản ghi mới xếp qua
// State.Enqueue được gửi ngay, Status gửi lại mỗi cfg.StatusEvery (mặc định
// holdStatusEvery) và ngay khi lớp bảo vệ đổi. Mất kết nối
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
// Lệnh uninstall chạy ở tiến trình khác trên cùng tệp thì Hold thấy dấu "đang
// gỡ" trong holdWatchEvery và tự dừng; lệnh kia chờ nó dừng hẳn rồi mới gỡ.
//
// Trả nil khi ctx bị huỷ; lỗi vĩnh viễn như Deliver, gồm lý do đóng phiên mà
// Agent không được nối lại (CERT_REVOKED và UNENROLLED thì bản cài được dọn trong
// st và lần chạy sau cũng dừng); ErrUninstalling khi Máy đang gỡ Agent; lỗi của
// ready; lỗi ngay khi có cfg.Policy mà thiếu cfg.Commands, hoặc có cfg.Files hay
// cfg.Upgrade hay cfg.Content mà thiếu cfg.Policy; ErrContentCrashed khi gói bộ nhận diện của
// lab làm Agent chết; ErrRestartToUpgrade khi vừa cài xong bản mới, phía
// gọi phải nạp lại mọi thứ từ đĩa (RunPrograms).
func Hold(ctx context.Context, cfg Config, id Identity, st *State, ready func(DeliverReport) error) error {
	if cfg.Policy != nil && cfg.Commands == nil {
		return errors.New("nhận policy cần bộ quét: đặt Config.Commands cùng Config.Policy")
	}
	if cfg.Files != nil && cfg.Policy == nil {
		return errors.New("khu cách ly cần danh sách ngoại lệ từ policy: đặt Config.Policy cùng Config.Files")
	}
	if cfg.Upgrade != nil && cfg.Policy == nil {
		return errors.New("đích nâng cấp đi qua policy: đặt Config.Policy cùng Config.Upgrade")
	}
	if cfg.Content != nil && cfg.Policy == nil {
		return errors.New("bộ nhận diện được giao qua policy: đặt Config.Policy cùng Config.Content")
	}
	release, err := st.holdSession(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil // Bị bảo dừng trước khi kịp bắt đầu.
		}
		return err
	}
	defer release() // Sau cùng: mất dấu này là lệnh uninstall bắt đầu xoá tệp.
	// Chương trình vừa bắt đầu: công cụ quét chạy lại, dấu tắt hay ngủ của lần chạy trước không còn.
	if err := st.bootProtection(ctx); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	holdCtx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	if cfg.Content != nil {
		if cfg.content, err = newContentAgent(ctx, cfg, id, st); err != nil { // Trước upgrader, vốn hỏi nó trước khi khởi động lại.
			return err
		}
		defer cfg.content.close()
	}
	if cfg.Upgrade != nil {
		cfg.upgrader = newUpgrader(ctx, cfg, id, st) // Trước mọi goroutine đọc cfg.
		if cfg.content != nil {
			cfg.content.settled = cfg.upgrader.wake
		}
	}
	var watching sync.WaitGroup
	var protection protectionWatch // Chỉ goroutine dưới đây đọc ghi.
	watching.Go(func() {
		each := func() { protection.check(holdCtx, st, cfg.clock().Now()) }
		if err := st.watchInstall(holdCtx, cfg.clock(), id.AgentID, each); err != nil {
			stop(err)
		}
	})
	if cfg.upgrader != nil {
		// Tải và cài chạy tiếp qua các lần mất phiên nên sống theo Hold, không theo phiên.
		watching.Go(func() {
			if err := cfg.upgrader.run(holdCtx); err != nil {
				stop(err)
			}
		})
	}
	if cfg.content != nil {
		watching.Go(func() {
			if err := cfg.content.run(holdCtx); err != nil {
				stop(err)
			}
		})
	}
	err = hold(holdCtx, cfg, id, st, ready)
	taken := context.Cause(holdCtx) // Vì sao tự dừng; nil khi hold dừng vì lỗi của phiên.
	stop(nil)
	watching.Wait()
	if ctx.Err() == nil {
		if err == nil {
			return taken
		}
		// Bản cài vừa bị đổi thì phiên cũ có thể hỏng trước nhịp xem kế tiếp: hàng đợi của nó đã bị xoá, hay server đã thu
		// hồi chứng chỉ cũ. Trả lỗi đó thì người vận hành đi tìm một hỏng hóc không có thật.
		if changed, readErr := st.installChange(ctx, id.AgentID); readErr == nil && changed != nil {
			return changed
		}
	}
	// Bên chạy lệnh và bên theo dõi đã thoát: từ đây không ai ghi vào phần sắp bị dọn.
	return rememberEnd(ctx, st, id.AgentID, err)
}

// watchInstall chờ tới khi tiến trình khác đổi bản cài mà Hold đang dùng. Trả lý do như installChange; nil khi ctx bị huỷ.
// Lỗi đọc tệp thì nhịp sau đọc lại: vòng gửi gặp cùng lỗi và báo nó. each chạy một lần mỗi nhịp, cho những việc khác cũng
// phải nhìn tệp mà tiến trình khác đổi (protectionWatch).
func (s *State) watchInstall(ctx context.Context, clock Clock, agentID string, each func()) error {
	for ctx.Err() == nil {
		if changed, err := s.installChange(ctx, agentID); err == nil && changed != nil {
			return changed
		}
		each()
		select {
		case <-ctx.Done():
		case <-clock.After(holdWatchEvery):
		}
	}
	return nil
}

// installChange xem agentID, bản cài mà Hold đang dùng, còn là bản cài của Máy không.
//
// Trả changed là ErrUninstalling khi Máy đang gỡ Agent, errReenrolledElsewhere khi Máy đã đăng ký lại, nil khi chưa có gì
// đổi; err là lỗi đọc tệp trạng thái, khi đó changed không nói lên điều gì.
func (s *State) installChange(ctx context.Context, agentID string) (changed, err error) {
	var uninstalling, same bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM uninstall), EXISTS (SELECT 1 FROM identity WHERE id = ? AND agent_id = ?)`,
		currentInstall, agentID).Scan(&uninstalling, &same); err != nil {
		return nil, fmt.Errorf("đọc bản cài đang dùng: %w", err)
	}
	switch {
	case uninstalling:
		return ErrUninstalling, nil
	case !same:
		return errReenrolledElsewhere, nil
	}
	return nil, nil
}

// holdSession ghi rằng có một Hold đang dùng tệp trạng thái, cho lệnh uninstall biết mà chờ.
//
// Trả hàm bỏ dấu đó, gọi khi Hold đã dừng hẳn. Lỗi khi ghi tệp lỗi.
func (s *State) holdSession(ctx context.Context) (release func(), err error) {
	token := uuid.NewString()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO session_holder (id, token) VALUES (1, ?) ON CONFLICT (id) DO UPDATE SET token = excluded.token`, token); err != nil {
		return nil, fmt.Errorf("ghi dấu phiên đang chạy: %w", err)
	}
	return func() {
		// Bỏ không được thì lệnh uninstall chỉ chờ thêm holderTimeout.
		_, _ = s.db.ExecContext(context.WithoutCancel(ctx), `DELETE FROM session_holder WHERE token = ?`, token)
	}, nil
}

// sessionHeld cho biết có dấu của một Hold trên tệp trạng thái không. Dấu có thể của tiến trình đã bị giết. Trả lỗi khi
// đọc tệp lỗi.
func (s *State) sessionHeld(ctx context.Context) (bool, error) {
	var held bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM session_holder)`).Scan(&held); err != nil {
		return false, fmt.Errorf("đọc dấu phiên đang chạy: %w", err)
	}
	return held, nil
}

// hold là thân của Hold: giữ phiên tới khi ctx bị huỷ hoặc gặp lỗi vĩnh viễn. Khi nó trả về, phiên và bên chạy lệnh đã
// dừng hẳn. Tham số như Hold, cfg đã kiểm. Trả nil khi ctx bị huỷ; lỗi vĩnh viễn và lỗi của ready trả nguyên.
func hold(ctx context.Context, cfg Config, id Identity, st *State, ready func(DeliverReport) error) error {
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
		if cfg.content.silent() { // Gói lab làm Máy im lặng: Agent còn chạy nhưng không nối server nữa.
			sender.close()
			<-ctx.Done()
			return nil
		}
		if err := sender.send(ctx, withStatus); err != nil {
			if ctx.Err() != nil {
				return nil // Dừng theo yêu cầu, không phải lỗi.
			}
			return err
		}
		// Server vừa trả lời đủ nên đợt thất bại đã hết. Không đặt lại thì mười
		// lần mất kết nối rải trong nhiều ngày cũng thành "suy giảm".
		sender.schedule.succeeded()
		if ready != nil {
			if err := announceReady(ctx, sender, ready); err != nil {
				return err
			}
			ready = nil
		}
		if withStatus {
			statusDue = cfg.clock().After(cfg.statusEvery())
		}
		select {
		case <-ctx.Done():
			return nil
		case <-st.queued:
			withStatus = false
		case <-statusDue:
			withStatus = true
		case <-st.statusChanged: // Lớp bảo vệ vừa đổi: server cần biết ngay (LLD 9.4 mục 21.1).
			withStatus = true
		case <-cfg.content.changes(): // Vừa nạp xong, nạp hỏng hay chết: server cần biết ngay, không chờ hết phút.
			withStatus = true
		case <-sender.session.frames.ended:
			// Vòng send đọc lý do đóng rồi dừng hoặc nối lại.
			withStatus = true
		}
	}
}

// announceReady báo cho phía gọi Hold rằng Agent vừa gửi hết hàng đợi lần đầu, kèm số bản ghi đã gửi.
//
// Tham số:
//   - ctx:    của vòng hold; huỷ khi Agent bị bảo dừng, hoặc khi lệnh khác gỡ Agent hay đăng ký lại Máy.
//   - sender: bên gửi vừa gửi xong, giữ các con số cần báo.
//   - ready:  hàm phía gọi đưa cho Hold, khác nil.
//
// Trả nil cả khi ctx bị huỷ đúng lúc đang đọc số để báo: đó là dừng êm. Trả lỗi đọc ở đây thì Hold báo "context canceled"
// thay cho nil, hay thay cho lý do thật như ErrUninstalling. Ngoài ra trả lỗi đọc tệp trạng thái, hoặc lỗi của ready.
func announceReady(ctx context.Context, sender *uplinkSender, ready func(DeliverReport) error) error {
	report, err := sender.total(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil // Vòng hold gặp ctx đã huỷ ngay sau đây và tự dừng.
		}
		return err
	}
	return ready(report)
}
