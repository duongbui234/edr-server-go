package agentsim

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uninstallcodecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Tệp này gỡ Agent sau khi mã đã đúng (LLD 9.7 mục 5.1): báo server trong thời gian có hạn, rồi xoá mọi thứ. Dấu "đang
// gỡ" nằm trên đĩa từ trước, nên dừng ở bất kỳ mốc nào thì lần chạy sau làm tiếp mà không hỏi mã.

const (
	// uninstallReportTimeout: chờ báo về server tối đa bao lâu, kể cả nối lại. Người ngồi trước Máy không chờ lâu hơn, và
	// Máy không có mạng là chuyện thường.
	uninstallReportTimeout = 30 * time.Second
	// holderTimeout: chờ lệnh session trên cùng tệp trạng thái dừng tối đa bao lâu. Lệnh đó nhìn dấu "đang gỡ" mỗi
	// holdWatchEvery; quá hạn này là nó đã bị giết từ trước và chỉ còn dòng trong tệp. Tính vào uninstallReportTimeout.
	holderTimeout = 5 * time.Second
	// holderPoll: nhịp xem lệnh session đã dừng chưa.
	holderPoll = 100 * time.Millisecond
)

// ErrUninstalling: Máy đã nhận đúng mã gỡ và Agent đang bị gỡ dở. Agent không làm việc nào khác nữa; chạy lệnh session
// hoặc uninstall thì nó gỡ tiếp. Kiểm bằng errors.Is.
var ErrUninstalling = errors.New("agent đang được gỡ khỏi Máy này; chạy lệnh session hoặc uninstall để gỡ tiếp")

// UninstallStep là một mốc của việc gỡ.
type UninstallStep string

const (
	UninstallMarked            UninstallStep = "marked"             // Đã ghi "đang gỡ", chưa xếp tin gỡ.
	UninstallQueued            UninstallStep = "queued"             // Tin gỡ đã nằm trong hàng đợi, chưa gửi.
	UninstallReported          UninstallStep = "reported"           // Đã thôi chờ server; chưa xoá gì.
	UninstallQuarantineRemoved UninstallStep = "quarantine-removed" // Khu cách ly đã trống.
	UninstallKeysRemoved       UninstallStep = "keys-removed"       // Không còn khoá, chứng chỉ và bí mật mã gỡ.
	UninstallQueueRemoved      UninstallStep = "queue-removed"      // Không còn hàng đợi và sổ lệnh; chỉ còn dấu "đang gỡ".
)

// uninstallSteps là mọi mốc, theo thứ tự xảy ra.
var uninstallSteps = []UninstallStep{UninstallMarked, UninstallQueued, UninstallReported, UninstallQuarantineRemoved, UninstallKeysRemoved, UninstallQueueRemoved}

// UninstallOutcome là việc báo server đã kết thúc thế nào. Dù thế nào thì Agent cũng gỡ: mã đúng thì phải gỡ được.
type UninstallOutcome string

const (
	UninstallAcked         UninstallOutcome = "acked"          // Server đã nhận tin gỡ.
	UninstallSessionEnded  UninstallOutcome = "session-ended"  // Phiên bị đóng vì bản cài đã kết thúc: thường là server áp xong tin gỡ trước khi kịp trả Ack.
	UninstallTimedOut      UninstallOutcome = "timed-out"      // Quá 30 giây, thường vì Máy không có mạng.
	UninstallNoCertificate UninstallOutcome = "no-certificate" // Bản cài đã kết thúc từ trước nên không còn đường báo (Đ3).
	UninstallOldInstall    UninstallOutcome = "old-install"    // Mã thuộc bản cài trước trên Máy, báo thì server hiểu sai (mục 3.4).
	UninstallOldGateway    UninstallOutcome = "old-gateway"    // Gateway bản cũ không nhận tin gỡ (mục 8.1).
	UninstallQueueFull     UninstallOutcome = "queue-full"     // Hàng đợi đầy mà không còn telemetry để bỏ.
	UninstallCodeExpired   UninstallOutcome = "code-expired"   // Máy tắt giữa chừng, bật lại thì mã đã hết hạn: báo thì thành một cảnh báo mức Cao sai.
	UninstallNotSaved      UninstallOutcome = "not-saved"      // Đĩa không ghi được nên không xếp được tin gỡ.
	UninstallByOther       UninstallOutcome = "by-other"       // Một tiến trình khác vừa gỡ xong Agent này; xem kết quả nó in.
	UninstallRefused       UninstallOutcome = "refused"        // Gateway từ chối luồng SCAN hoặc phiên bằng lý do không thử lại được.
)

// UninstallReport là kết quả một lần gỡ xong.
type UninstallReport struct {
	AgentID string           // Bản cài đã gỡ; rỗng khi Máy chưa đăng ký lần nào.
	Outcome UninstallOutcome // Server có biết không, và vì sao không.
}

// uninstallMark là dòng "đang gỡ" trên đĩa.
type uninstallMark struct {
	agentID   string           // Bản cài đang bị gỡ.
	expiresAt time.Time        // Giờ hết hạn ghi trong mã đã dùng.
	eventSeq  int64            // Số của tin gỡ trên luồng SCAN; 0 khi chưa xếp.
	outcome   UninstallOutcome // Rỗng khi còn phải báo server.
}

// step gọi Uninstaller.Step nếu có.
func (u *Uninstaller) step(at UninstallStep) {
	if u.Step != nil {
		u.Step(at)
	}
}

// Remove gỡ Agent sau khi Authorize đã nhận mã, hoặc làm tiếp lần gỡ mà tiến trình trước bỏ dở. Báo server trước, tối đa
// uninstallReportTimeout; rồi xoá khu cách ly, khoá, chứng chỉ, bí mật, hàng đợi, và tệp trạng thái sau cùng. Đĩa giả nằm
// trong tệp trạng thái nên cũng mất theo.
//
// Mỗi lúc chỉ một tiến trình gỡ: bên tới sau chờ bên trước, rồi trả UninstallByOther.
//
// Đĩa không ghi được thì vẫn gỡ: bỏ phần không ghi được và xoá thẳng tệp. Mã đã đúng mà chạy lại lần nào cũng dừng ở cùng một
// chỗ thì không ai gỡ nổi Máy đó.
//
// Trả kết quả khi đã xoá hết; State đã đóng. Lỗi khi chưa có dấu "đang gỡ", khi đọc hay xoá tệp lỗi, hoặc ctx bị huỷ: dấu
// còn trên đĩa, gọi lại là làm tiếp.
func (u *Uninstaller) Remove(ctx context.Context) (UninstallReport, error) {
	mark, found, err := u.st.uninstallMark(ctx)
	if err != nil {
		return UninstallReport{}, err
	}
	if !found {
		return UninstallReport{}, errors.New("chưa có mã gỡ nào được nhận nên không gỡ Agent")
	}
	release, gone, err := u.claimRemoval(ctx)
	if err != nil {
		return UninstallReport{}, err
	}
	defer release()
	if gone {
		return UninstallReport{AgentID: mark.agentID, Outcome: UninstallByOther}, u.st.Close()
	}
	if mark, _, err = u.st.uninstallMark(ctx); err != nil { // Bên trước có thể đã báo xong rồi chết.
		return UninstallReport{}, err
	}
	// Một hạn cho cả lúc chờ lệnh session dừng lẫn lúc báo server.
	reportCtx, stop := cancelAfter(ctx, u.cfg.clock(), uninstallReportTimeout)
	defer stop()
	if err := u.waitForHolder(reportCtx); err != nil {
		return UninstallReport{}, err
	}
	if mark.outcome == "" {
		mark.outcome, err = u.report(reportCtx, mark)
		if ctx.Err() != nil { // Tiến trình bị bảo dừng, không phải hết hạn: lần chạy sau báo tiếp.
			return UninstallReport{}, ctx.Err()
		}
		if err != nil {
			return UninstallReport{}, err
		}
		if err := u.st.setUninstallOutcome(ctx, mark.outcome); err != nil && !u.pressOn(ctx, err) {
			return UninstallReport{}, err
		}
	}
	u.step(UninstallReported)
	if err := u.erase(ctx); err != nil && !u.pressOn(ctx, err) {
		return UninstallReport{}, err
	}
	if err := errors.Join(u.st.Close(), RemoveState(u.st.path)); err != nil {
		return UninstallReport{}, err
	}
	return UninstallReport{AgentID: mark.agentID, Outcome: mark.outcome}, nil
}

// pressOn quyết định có gỡ tiếp sau lỗi ghi đĩa err không: có, trừ khi ctx đã bị huỷ, vì khi đó tiến trình đang bị bảo dừng và lần
// chạy sau làm tiếp được.
func (u *Uninstaller) pressOn(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	u.cfg.logger().WarnContext(ctx, "không ghi được tệp trạng thái lúc gỡ, bỏ qua và xoá thẳng tệp", "err", err)
	return true
}

// erase xoá nội dung tệp trạng thái theo từng phần (mục 5.1 bước 3), trừ dấu "đang gỡ". Mỗi phần là một giao dịch và làm
// lại được. Trả lỗi khi ghi tệp lỗi.
func (u *Uninstaller) erase(ctx context.Context) error {
	if err := u.st.eraseDeleted(ctx); err != nil {
		return err
	}
	for _, part := range []struct {
		done UninstallStep // Mốc sau khi phần này đã xoá.
		what string        // Tên việc, để bọc lỗi.
		do   func(context.Context, *sql.Tx) error
	}{
		{UninstallQuarantineRemoved, "xoá khu cách ly", dropQuarantine},
		{UninstallKeysRemoved, "xoá khoá và bí mật", dropKeys},
		{UninstallQueueRemoved, "xoá hàng đợi", dropUplinkData},
	} {
		if err := u.st.inTx(ctx, part.what, func(tx *sql.Tx) error { return part.do(ctx, tx) }); err != nil {
			return err
		}
		u.step(part.done)
	}
	u.st.truncateLog(ctx)
	return nil
}

// dropQuarantine xoá mọi tệp trong khu cách ly cùng sổ của nó, và bản tạm của lần khôi phục đang dở: bản đó cũng là tệp
// từng bị cách ly, và tìm nó thì cần sổ còn nguyên. Không tệp nào về chỗ cũ (Đ9). Trả lỗi khi ghi tệp lỗi.
func dropQuarantine(ctx context.Context, tx *sql.Tx) error {
	if err := dropRestoreTemps(ctx, tx); err != nil {
		return err
	}
	return deleteAll(ctx, tx, `DELETE FROM quarantine_file`, `DELETE FROM quarantine_item`)
}

// dropKeys xoá khoá riêng, chứng chỉ và mọi bí mật mã gỡ, của cả bản cài đang xin đăng ký. Trả lỗi khi ghi tệp lỗi.
func dropKeys(ctx context.Context, tx *sql.Tx) error {
	return deleteAll(ctx, tx, `DELETE FROM identity`, `DELETE FROM uninstall_secret`)
}

// deleteAll chạy lần lượt các câu DELETE viết sẵn trong mã. Trả lỗi của câu đầu tiên hỏng.
func deleteAll(ctx context.Context, tx *sql.Tx, queries ...string) error {
	for _, query := range queries {
		if _, err := tx.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("xoá dữ liệu của Agent: %w", err)
		}
	}
	return nil
}

// waitForHolder chờ lệnh session đang chạy trên cùng tệp trạng thái dừng hẳn, tối đa holderTimeout: hai tiến trình cùng
// giữ phiên của một Agent thì Gateway đóng một phiên, và lệnh session ghi tiếp vào tệp sắp bị xoá.
//
// Trả nil khi không còn ai giữ hoặc đã quá hạn; lỗi khi đọc tệp lỗi. ctx hết hạn cũng trả nil, bước sau tự dừng.
func (u *Uninstaller) waitForHolder(ctx context.Context) error {
	clock := u.cfg.clock()
	for deadline := clock.Now().Add(holderTimeout); clock.Now().Before(deadline); {
		held, err := u.st.sessionHeld(context.WithoutCancel(ctx))
		if err != nil || !held {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-clock.After(holderPoll):
		}
	}
	return nil
}

// report báo server là Agent đang gỡ (mục 5.1 bước 1 phần xếp tin, và bước 2).
//
// Tham số:
//   - ctx:  bị huỷ khi hết uninstallReportTimeout hoặc khi tiến trình bị bảo dừng.
//   - mark: dấu "đang gỡ", outcome còn rỗng.
//
// Trả việc báo đã kết thúc thế nào. Lỗi khi đọc tệp trạng thái lỗi; mọi lỗi mạng, và lỗi ghi tin, thành một UninstallOutcome.
func (u *Uninstaller) report(ctx context.Context, mark uninstallMark) (UninstallOutcome, error) {
	// Đọc và ghi tệp thì không theo hạn 30 giây: hết hạn không phải là lỗi đĩa.
	diskCtx := context.WithoutCancel(ctx)
	if acked, err := u.st.uninstallAcked(diskCtx); err != nil {
		return "", err
	} else if acked {
		return UninstallAcked, nil // Lần chạy trước chết ngay sau khi nhận Ack.
	}
	// Chỉ lần làm tiếp mới xét: mã vừa được nhận mà hết hạn trong vài giây chờ thì server vẫn coi là đúng hạn.
	if !u.authorized && !u.machineNow().Before(mark.expiresAt) {
		return UninstallCodeExpired, nil
	}
	stored, _, err := u.st.loadIdentity(diskCtx, currentInstall)
	if err != nil {
		return "", err
	}
	if stored.certificate == nil {
		return UninstallNoCertificate, nil
	}
	key, err := stored.key()
	if err != nil {
		return "", err
	}
	if queued, err := u.queueEvent(diskCtx, mark); err != nil {
		if !u.pressOn(ctx, err) {
			return "", err
		}
		return UninstallNotSaved, nil
	} else if !queued {
		return UninstallQueueFull, nil
	}
	u.step(UninstallQueued)
	return u.sendEvent(ctx, stored.identity(key), mark)
}

// queueEvent xếp tin gỡ vào luồng SCAN nếu hàng đợi chưa có nó, bỏ bớt telemetry cũ khi đầy. Số của tin được ghi cùng
// giao dịch, nên dừng ở đâu cũng không xếp hai lần.
//
// Trả false khi hàng đợi đầy mà không còn telemetry để bỏ; lỗi khi mã hoá hoặc ghi tệp lỗi.
func (u *Uninstaller) queueEvent(ctx context.Context, mark uninstallMark) (bool, error) {
	item, err := proto.Marshal(&scanv1.ScanItemV1{
		EventTimeUnixMs: u.machineNow().UnixMilli(), // Giờ của Máy, sai thì server cũng thấy đúng giờ sai đó.
		Body: &scanv1.ScanItemV1_UninstallEvent{UninstallEvent: &scanv1.UninstallEvent{
			CodeExpiresAtUnixMs: mark.expiresAt.UnixMilli(), // Để server tìm đúng mã đã cấp; không mang mã.
			CodeVersion:         uninstallcodecontract.Version,
		}},
	})
	if err != nil {
		return false, fmt.Errorf("mã hoá tin gỡ: %w", err)
	}
	queued := false
	err = u.st.inTx(ctx, "tin gỡ", func(tx *sql.Tx) error {
		var seq int64
		if err := tx.QueryRowContext(ctx, `SELECT event_seq FROM uninstall WHERE id = 1`).Scan(&seq); err != nil {
			return fmt.Errorf("đọc dấu đang gỡ: %w", err)
		}
		if queued = seq > 0; queued {
			return nil
		}
		queued, err = whenRoom(ctx, tx, func() (err error) {
			_, seq, err = u.st.enqueueTx(ctx, tx, uplinkv1.Stream_STREAM_SCAN, streamVersion, [][]byte{item}, int64(elementPayloadSize(item)))
			return err
		})
		if err != nil || !queued {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE uninstall SET event_seq = ? WHERE id = 1`, seq); err != nil {
			return fmt.Errorf("ghi số của tin gỡ: %w", err)
		}
		return nil
	})
	return queued && err == nil, err
}

// sendEvent gửi luồng SCAN tới khi tin gỡ được Ack, nối lại khi mất kết nối theo lịch thử lại chung.
//
// Tham số:
//   - ctx:  bị huỷ khi hết hạn báo.
//   - id:   danh tính của bản cài đang gỡ.
//   - mark: dấu "đang gỡ", để xếp lại tin khi server báo hàng đợi đã nghỉ.
//
// Trả việc báo đã kết thúc thế nào; lỗi khi đọc, ghi tệp trạng thái lỗi.
func (u *Uninstaller) sendEvent(ctx context.Context, id Identity, mark uninstallMark) (UninstallOutcome, error) {
	cfg, clock := u.cfg, u.cfg.clock()
	cfg.Commands, cfg.Policy, cfg.Files = nil, nil, nil // Đang gỡ thì không nhận lệnh hay policy nào nữa.
	schedule := newRetrySchedule(cfg.random())
	var session *Session
	defer func() {
		if session != nil {
			session.Close() // Trước khi hạn báo bị bỏ: Gateway treo thì hạn đó cắt lần đóng.
		}
	}()
	for {
		var err error
		if session == nil {
			session, err = OpenSession(ctx, cfg, id, u.st)
		}
		if err == nil {
			if !session.Hello.GetAcceptsUninstallEvent() {
				return UninstallOldGateway, nil // Cứ gửi thì Gateway cũ trả INVALID_BATCH.
			}
			var acked bool
			if acked, err = u.flushEvent(ctx, session); acked {
				return UninstallAcked, nil
			}
		}
		for _, ended := range endedErrors {
			if errors.Is(err, ended) {
				// Không dọn theo mục 3.3: đã nhận mã thì không lý do đóng phiên nào dừng được việc gỡ.
				return UninstallSessionEnded, nil
			}
		}
		if _, retired := retiredQueue(err); retired {
			// Server cho hàng đợi này nghỉ: tạo hàng đợi mới, xếp lại tin gỡ rồi nối lại. NewQueue đã quên số cũ của tin.
			if err := replaceRetiredQueue(context.WithoutCancel(ctx), cfg, id, u.st); err != nil {
				return "", err
			}
			if queued, err := u.queueEvent(context.WithoutCancel(ctx), mark); err != nil || !queued {
				return UninstallQueueFull, err
			}
		}
		if err == nil {
			err = errStreamEndedWithoutClose // Gửi hết mà tin chưa được Ack: coi như phiên hỏng.
		}
		retryAfter, action := classifyDeliverError(ctx, err)
		if ctx.Err() != nil {
			return UninstallTimedOut, nil
		}
		if action == deliverStop {
			cfg.logger().WarnContext(ctx, "không báo được việc gỡ về server, vẫn gỡ tiếp", "agent_id", id.AgentID, "err", err)
			return UninstallRefused, nil
		}
		if action == deliverReconnect && session != nil {
			session.Close()
			session = nil
		}
		var closed <-chan struct{} // Phiên còn mở trong lúc chờ gửi lại; nil khi phải nối lại.
		if session != nil {
			closed = session.frames.ended
		}
		if _, err := waitRetry(ctx, clock, cfg.NetworkUp, closed, cfg.random(), schedule.failed(retryAfter), retryAfter); err != nil {
			return UninstallTimedOut, nil
		}
	}
}

// flushEvent gửi hết luồng SCAN trên phiên đang mở. Trả true khi mốc server nhận đã tới tin gỡ, kể cả khi lần gửi sau đó
// lỗi; lỗi như Session.Flush.
func (u *Uninstaller) flushEvent(ctx context.Context, session *Session) (bool, error) {
	_, sendErr := session.flushStream(ctx, uplinkv1.Stream_STREAM_SCAN, uplinkcontract.ScanPayloadV1)
	acked, err := u.st.uninstallAcked(context.WithoutCancel(ctx))
	return acked, errors.Join(sendErr, err)
}

// uninstallAcked cho biết tin gỡ đã được xếp và mốc server nhận đã tới nó chưa. Trả lỗi khi đọc tệp lỗi.
func (s *State) uninstallAcked(ctx context.Context) (bool, error) {
	mark, _, err := s.uninstallMark(ctx)
	if err != nil || mark.eventSeq == 0 {
		return false, err
	}
	progress, err := s.Progress(ctx, uplinkv1.Stream_STREAM_SCAN)
	return err == nil && progress.AckedSeq >= mark.eventSeq, err
}

// cancelAfter trả một context con bị huỷ khi clock đã qua d. Khác context.WithTimeout ở chỗ dùng đồng hồ tiêm vào.
//
// Trả hàm dừng, phải gọi khi xong: nó huỷ context và chờ goroutine canh hạn thoát.
func cancelAfter(ctx context.Context, clock Clock, d time.Duration) (context.Context, func()) {
	child, cancel := context.WithCancel(ctx)
	stopped := make(chan struct{})
	timer := clock.After(d)
	go func() {
		defer close(stopped)
		select {
		case <-timer:
			cancel()
		case <-child.Done():
		}
	}()
	return child, func() { cancel(); <-stopped }
}

// uninstallMark đọc dấu "đang gỡ". found = false khi không có; lỗi khi đọc tệp lỗi.
func (s *State) uninstallMark(ctx context.Context) (mark uninstallMark, found bool, err error) {
	var expiresAtMs int64
	err = s.db.QueryRowContext(ctx, `SELECT agent_id, code_expires_at_ms, event_seq, outcome FROM uninstall WHERE id = 1`).
		Scan(&mark.agentID, &expiresAtMs, &mark.eventSeq, &mark.outcome)
	if errors.Is(err, sql.ErrNoRows) {
		return uninstallMark{}, false, nil
	}
	if err != nil {
		return uninstallMark{}, false, fmt.Errorf("đọc dấu đang gỡ: %w", err)
	}
	mark.expiresAt = time.UnixMilli(expiresAtMs)
	return mark, true, nil
}

// isUninstalling cho biết Máy có dấu "đang gỡ" không, đọc qua q (tệp hoặc giao dịch của phía gọi). Trả lỗi khi đọc tệp
// lỗi.
func isUninstalling(ctx context.Context, q sqlReader) (bool, error) {
	var marked bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM uninstall)`).Scan(&marked); err != nil {
		return false, fmt.Errorf("đọc dấu đang gỡ: %w", err)
	}
	return marked, nil
}

// setUninstallOutcome ghi việc báo server đã xong, để lần chạy sau đi thẳng vào phần xoá thay vì chờ thêm 30 giây. Trả
// lỗi khi ghi tệp lỗi.
func (s *State) setUninstallOutcome(ctx context.Context, outcome UninstallOutcome) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE uninstall SET outcome = ? WHERE id = 1`, string(outcome)); err != nil {
		return fmt.Errorf("ghi kết quả báo gỡ: %w", err)
	}
	return nil
}
