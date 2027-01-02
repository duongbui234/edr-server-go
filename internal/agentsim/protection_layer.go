package agentsim

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Lớp bảo vệ của Máy giả lập (LLD 9.4 mục 21.1; ticket 20 Phase 6). "Lớp bảo vệ" là công cụ quét khi có tệp mới cùng phần
// chặn tệp độc; Agent báo nó đang bật, bị tắt hay lỗi trong mỗi Status. Khác tệp protection.go: tệp đó gửi các bản ghi lịch
// sử bảo vệ.
//
// Trạng thái nằm trong tệp trạng thái của Máy, nên lệnh protection-set, protection-stop, protection-sleep và protection-wake
// chạy ở tiến trình khác đổi được nó khi lệnh session đang chạy.

// ProtectionMode là trạng thái người chạy đặt cho lớp bảo vệ.
type ProtectionMode string

// Bốn vai của lệnh protection-set.
const (
	// ProtectionModeOn: cả hai phần đang chạy. Mặc định của Máy mới.
	ProtectionModeOn ProtectionMode = "on"
	// ProtectionModeOff: có người tắt.
	ProtectionModeOff ProtectionMode = "off"
	// ProtectionModeError: không ai tắt mà không chạy được.
	ProtectionModeError ProtectionMode = "error"
	// ProtectionModeOmit: Agent bản cũ, Status không có trường protection.
	ProtectionModeOmit ProtectionMode = "omit"
)

// protectionStates đổi vai của protection-set sang enum của Status. omit không có ở đây: nó không gửi enum nào.
var protectionStates = map[ProtectionMode]uplinkv1.ProtectionState{
	ProtectionModeOn:    uplinkv1.ProtectionState_PROTECTION_STATE_ON,
	ProtectionModeOff:   uplinkv1.ProtectionState_PROTECTION_STATE_OFF,
	ProtectionModeError: uplinkv1.ProtectionState_PROTECTION_STATE_ERROR,
}

// protectionReasonNames đổi lý do gõ ở dòng lệnh (cùng chữ server lưu) sang enum của Status. "" là không rõ.
var protectionReasonNames = map[string]uplinkv1.ProtectionReason{
	"":                uplinkv1.ProtectionReason_PROTECTION_REASON_UNSPECIFIED,
	"turned_off":      uplinkv1.ProtectionReason_PROTECTION_REASON_TURNED_OFF,
	"service_stopped": uplinkv1.ProtectionReason_PROTECTION_REASON_SERVICE_STOPPED,
	"engine":          uplinkv1.ProtectionReason_PROTECTION_REASON_ENGINE,
	"no_content":      uplinkv1.ProtectionReason_PROTECTION_REASON_NO_CONTENT,
	"driver":          uplinkv1.ProtectionReason_PROTECTION_REASON_DRIVER,
}

const (
	// protectionStopHold: sau dấu dừng, Agent còn gửi trạng thái trước đó nhiều nhất chừng này (LLD 9.4 Đ22). Quá thì Agent
	// còn chạy, ví dụ có người bấm huỷ tắt máy, và phải báo đúng trạng thái lúc đó.
	protectionStopHold = 5 * time.Minute
	// engineStartDelay: vừa thức dậy thì công cụ quét của Máy giả lập mất chừng này mới chạy. Dưới hạn 1 phút của mục 21.1.
	engineStartDelay = 30 * time.Second
	// protectionChangeGap: hai lần gửi Status vì trạng thái đổi cách nhau ít nhất chừng này (mục 21.1).
	protectionChangeGap = 10 * time.Second
)

// SetProtection đặt trạng thái lớp bảo vệ, như người dùng máy tắt nó hay công cụ quét báo lỗi.
//
// Tham số:
//   - ctx:    huỷ thì bỏ lần ghi.
//   - mode:   một trong bốn hằng ProtectionMode.
//   - reason: turned_off, service_stopped, engine, no_content, driver hoặc "". Gửi nguyên cả khi mode là on, để thử phần
//     server bỏ qua lý do của Máy đang bật.
//   - detail: lời giải thích, gửi nguyên byte; "" thì không gửi.
//
// Trả lỗi khi mode hay reason lạ, hoặc khi ghi tệp lỗi.
func (s *State) SetProtection(ctx context.Context, mode ProtectionMode, reason, detail string) error {
	omit := mode == ProtectionModeOmit
	state, known := protectionStates[mode]
	if !known && !omit {
		return fmt.Errorf("lớp bảo vệ %q: chọn on, off, error hoặc omit", mode)
	}
	code, known := protectionReasonNames[reason]
	if !known {
		return fmt.Errorf("lý do %q: chọn turned_off, service_stopped, engine, no_content, driver hoặc để trống", reason)
	}
	var raw []byte // nil ghi thành NULL: không có lời giải thích.
	if detail != "" {
		raw = []byte(detail)
	}
	// omit giữ nguyên state đã đặt trước đó (COALESCE): tắt omit đi thì Máy báo lại như cũ.
	if _, err := s.db.ExecContext(ctx, `
		UPDATE protection_layer SET state = COALESCE(NULLIF(?, 0), state), reason = ?, detail = ?, omit = ? WHERE id = 1`,
		int32(state), int32(code), raw, omit); err != nil {
		return fmt.Errorf("ghi lớp bảo vệ: %w", err)
	}
	return nil
}

// StopProtection ghi dấu dừng: Windows bắt đầu tắt, khởi động lại hay ngủ, hoặc Agent được yêu cầu dừng. Công cụ quét dừng
// ngay; Agent làm đúng Đ22 vẫn gửi trạng thái trước đó trong protectionStopHold.
//
// Tham số:
//   - ctx:   huỷ thì bỏ lần ghi.
//   - wrong: true là Agent làm sai Đ22, báo "bị tắt" ngay khi công cụ quét dừng.
//
// Trả lỗi khi ghi tệp lỗi.
func (s *State) StopProtection(ctx context.Context, wrong bool) error {
	if _, err := s.db.ExecContext(ctx, `
		UPDATE protection_layer SET stopped_at_ms = ?, ready_at_ms = NULL, wrong = ? WHERE id = 1`,
		s.clock.Now().UnixMilli(), wrong); err != nil {
		return fmt.Errorf("ghi dấu dừng của lớp bảo vệ: %w", err)
	}
	return nil
}

// WakeProtection đóng vai Máy vừa thức dậy: công cụ quét chạy lại sau engineStartDelay.
//
// Tham số:
//   - ctx:   huỷ thì bỏ lần ghi.
//   - wrong: true là Agent làm sai Đ22, báo lỗi công cụ trong lúc nó chưa chạy thay vì để trống trường này.
//
// Trả lỗi khi ghi tệp lỗi.
func (s *State) WakeProtection(ctx context.Context, wrong bool) error {
	if _, err := s.db.ExecContext(ctx, `
		UPDATE protection_layer SET stopped_at_ms = NULL, ready_at_ms = ?, wrong = ? WHERE id = 1`,
		s.clock.Now().Add(engineStartDelay).UnixMilli(), wrong); err != nil {
		return fmt.Errorf("ghi giờ thức dậy của lớp bảo vệ: %w", err)
	}
	return nil
}

// bootProtection bỏ dấu dừng và dấu thức dậy khi chương trình Agent bắt đầu chạy: công cụ quét của Máy giả lập chạy ngay,
// ở đúng trạng thái đã đặt. Trả lỗi khi ghi tệp lỗi.
func (s *State) bootProtection(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `
		UPDATE protection_layer SET stopped_at_ms = NULL, ready_at_ms = NULL, wrong = 0 WHERE id = 1`); err != nil {
		return fmt.Errorf("đặt lại lớp bảo vệ lúc khởi động: %w", err)
	}
	return nil
}

// protectionStatus là trường protection của Status lập lúc này (mục 21.1).
//
// Trả nil khi Agent không gửi trường đó (bản cũ, hoặc vừa thức dậy mà công cụ quét chưa chạy); lỗi khi đọc tệp lỗi.
func (s *State) protectionStatus(ctx context.Context) (*uplinkv1.ProtectionStatus, error) {
	var (
		state, reason      int32         // Số enum đã đặt.
		detail             []byte        // NULL thành nil.
		omit, wrong        bool          // Hai cờ của dòng.
		stoppedAt, readyAt sql.NullInt64 // Dấu dừng và giờ công cụ quét chạy lại.
	)
	if err := s.db.QueryRowContext(ctx, `
		SELECT state, reason, detail, omit, stopped_at_ms, ready_at_ms, wrong FROM protection_layer WHERE id = 1`).
		Scan(&state, &reason, &detail, &omit, &stoppedAt, &readyAt, &wrong); err != nil {
		return nil, fmt.Errorf("đọc lớp bảo vệ: %w", err)
	}
	now := s.clock.Now()
	switch {
	case omit:
		return nil, nil
	case stoppedAt.Valid:
		// Công cụ quét đã dừng. Agent làm đúng gửi trạng thái trước đó (rơi xuống cuối hàm) trong protectionStopHold.
		if !wrong && now.Sub(time.UnixMilli(stoppedAt.Int64)) < protectionStopHold {
			break
		}
		stopped := uplinkv1.ProtectionState_PROTECTION_STATE_ERROR // Không ai tắt mà công cụ quét không chạy.
		if wrong {
			stopped = uplinkv1.ProtectionState_PROTECTION_STATE_OFF
		}
		return &uplinkv1.ProtectionStatus{State: stopped, Reason: uplinkv1.ProtectionReason_PROTECTION_REASON_SERVICE_STOPPED}, nil
	case readyAt.Valid && now.UnixMilli() < readyAt.Int64:
		if !wrong {
			return nil, nil // Công cụ quét chưa kịp chạy: để trống, server giữ trạng thái đã biết.
		}
		return &uplinkv1.ProtectionStatus{
			State:  uplinkv1.ProtectionState_PROTECTION_STATE_ERROR,
			Reason: uplinkv1.ProtectionReason_PROTECTION_REASON_ENGINE,
		}, nil
	}
	return &uplinkv1.ProtectionStatus{
		State:  uplinkv1.ProtectionState(state),
		Reason: uplinkv1.ProtectionReason(reason),
		Detail: detail,
	}, nil
}

// protectionWatch nhận ra lớp bảo vệ vừa đổi để Hold gửi Status ngay, không đợi nhịp một phút (mục 21.1). Chỉ một goroutine
// (watchInstall) dùng, nên không cần khoá.
type protectionWatch struct {
	// seen: giá trị lần báo đổi gần nhất; nil là Agent không gửi trường này.
	seen *uplinkv1.ProtectionStatus
	// primed: đã đọc lần đầu. Lần đầu chỉ để nhớ: Status của phiên mới đã mang giá trị này.
	primed bool
	// signalled: giờ báo đổi gần nhất, để không dày hơn protectionChangeGap.
	signalled time.Time
}

// check đọc lớp bảo vệ và báo s.statusChanged khi nó khác lần báo trước. Đổi dày hơn protectionChangeGap thì nhịp sau xem
// lại, nên giá trị cuối cùng vẫn được gửi. Lỗi đọc tệp thì bỏ qua: nhịp sau đọc lại và Status mỗi phút vẫn đi.
//
// Tham số:
//   - ctx: huỷ thì bỏ lần đọc.
//   - s:   trạng thái của Máy.
//   - now: giờ lúc xét, theo đồng hồ của phiên.
func (w *protectionWatch) check(ctx context.Context, s *State, now time.Time) {
	current, err := s.protectionStatus(ctx)
	if err != nil {
		return
	}
	if !w.primed {
		w.seen, w.primed = current, true
		return
	}
	if proto.Equal(w.seen, current) || (!w.signalled.IsZero() && now.Sub(w.signalled) < protectionChangeGap) {
		return
	}
	w.seen, w.signalled = current, now
	select {
	case s.statusChanged <- struct{}{}:
	default: // Đã có tín hiệu chưa đọc: Status kế tiếp mang giá trị mới nhất.
	}
}

// Các lệnh con của edr-agent-sim cho lớp bảo vệ. Chạy được cả khi lệnh session đang chạy trên cùng tệp trạng thái; mỗi lệnh
// in một dòng cho script đọc. Lỗi khi giá trị lạ, ghi tệp lỗi hay in không được.

// runProtectionSetCommand là lệnh protection-set: đặt trạng thái theo EDR_AGENT_SIM_PROTECTION, _REASON, _DETAIL.
func runProtectionSetCommand(ctx context.Context, env cliEnv) error {
	cfg := env.cfg
	if err := env.st.SetProtection(ctx, cfg.Protection, cfg.ProtectionReason, cfg.ProtectionDetail); err != nil {
		return fmt.Errorf("EDR_AGENT_SIM_PROTECTION: %w", err)
	}
	_, err := fmt.Fprintf(env.stdout, "protection-set state=%s reason=%s\n", cfg.Protection, cfg.ProtectionReason)
	return err
}

// runProtectionStopCommand là lệnh protection-stop và protection-sleep: Windows bắt đầu tắt hay ngủ. EDR_AGENT_SIM_PROTECTION_WRONG
// làm sai Đ22.
func runProtectionStopCommand(ctx context.Context, env cliEnv) error {
	if err := env.st.StopProtection(ctx, env.cfg.ProtectionWrong); err != nil {
		return err
	}
	_, err := fmt.Fprintf(env.stdout, "protection-stop wrong=%t\n", env.cfg.ProtectionWrong)
	return err
}

// runProtectionWakeCommand là lệnh protection-wake: Máy vừa thức dậy, công cụ quét chạy lại sau engineStartDelay.
func runProtectionWakeCommand(ctx context.Context, env cliEnv) error {
	if err := env.st.WakeProtection(ctx, env.cfg.ProtectionWrong); err != nil {
		return err
	}
	_, err := fmt.Fprintf(env.stdout, "protection-wake wrong=%t engine_ready_in=%s\n", env.cfg.ProtectionWrong, engineStartDelay)
	return err
}
