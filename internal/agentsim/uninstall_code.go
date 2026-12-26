package agentsim

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/uninstallcodecontract"
)

// Tệp này kiểm mã gỡ người ở Máy gõ vào (LLD 9.7 mục 4.3). Mã đúng thì ghi dấu "đang gỡ"; phần gỡ ở uninstall.go.

const (
	// maxCodeFailures: gõ sai liên tiếp tới số này thì khoá (Đ1).
	maxCodeFailures = 5
	// codeLockFor: khoá bao lâu, đo bằng thời gian Agent chạy chứ không bằng đồng hồ của Máy.
	codeLockFor = 15 * time.Minute
)

// CodeRefusal là vì sao Agent không nhận mã gỡ vừa gõ.
type CodeRefusal string

const (
	CodeLocked    CodeRefusal = "locked"    // Đang bị khoá do gõ sai nhiều lần; chưa kiểm gì.
	CodeMalformed CodeRefusal = "malformed" // Không đủ 16 ký tự hợp lệ; không tính là một lần sai.
	CodeVersion   CodeRefusal = "version"   // Ký tự đầu là phiên bản Agent không biết; không tính là một lần sai.
	CodeUnsaved   CodeRefusal = "unsaved"   // Không ghi được lần thử xuống đĩa nên không so mã.
	CodeWrong     CodeRefusal = "wrong"     // Không khớp bí mật nào; tính là một lần sai.
	CodeExpired   CodeRefusal = "expired"   // Đúng mã của Máy này nhưng đã hết hạn theo giờ của Máy; không tính là một lần sai.
)

// CodeRefusedError: Agent không nhận mã vừa gõ và Máy không có gì thay đổi ngoài số lần sai. Không bao giờ chứa mã.
type CodeRefusedError struct {
	Reason  CodeRefusal
	Message string // Câu cho người ở Máy, đúng như mục 4.3.
	Err     error  // Lỗi đĩa khi Reason là CodeUnsaved; nil ở các lý do khác.
}

// Error trả câu cho người ở Máy.
func (e *CodeRefusedError) Error() string { return e.Message }

// Unwrap trả lỗi đĩa, nếu có.
func (e *CodeRefusedError) Unwrap() error { return e.Err }

// Uninstaller là bộ gỡ của Agent giả lập: Authorize kiểm mã, Remove gỡ. Giữ một Uninstaller trong suốt thời gian Agent
// chạy, vì thời gian khoá nằm trong bộ nhớ của nó: tạo cái mới là Agent vừa khởi động lại, và đang khoá thì khoá lại đủ
// 15 phút. Không an toàn cho nhiều goroutine.
type Uninstaller struct {
	// Zone: múi giờ của Máy, để viết giờ trong câu báo mã hết hạn. nil thì theo hệ thống.
	Zone *time.Location
	// Step được gọi ở từng mốc của việc gỡ, để bài thử làm Agent chết đúng lúc đó. Mọi ghi đĩa trước mốc đã xong hẳn.
	Step func(UninstallStep)

	cfg Config
	st  *State
	// lockedAt: lúc bắt đầu khoá, theo Config.Clock; giờ 0 là không khoá. Với đồng hồ thật, time.Time mang số đọc đơn
	// điệu nên chỉnh giờ của Máy không rút ngắn được khoá.
	lockedAt time.Time
	// lockSeen: số thứ tự của lần khoá mà lockedAt nói tới. Số trên đĩa khác nó là một tiến trình khác vừa làm Agent khoá lại.
	lockSeen int64
	// authorized: chính tiến trình này vừa nhận mã, không phải làm tiếp lần gỡ dở.
	authorized bool
}

// NewUninstaller dựng bộ gỡ cho Agent trên tệp trạng thái st, như Agent vừa khởi động.
//
// Tham số:
//   - cfg: cách nối Gateway để báo về, Clock cho thời gian khoá và thời gian chờ, ClockOffset cho giờ của Máy.
//   - st:  tệp trạng thái; Remove đóng và xoá nó.
//
// Trả lỗi khi đọc tệp lỗi.
func NewUninstaller(ctx context.Context, cfg Config, st *State) (*Uninstaller, error) {
	u := &Uninstaller{cfg: cfg, st: st}
	_, err := u.lockLeft(ctx) // Đang khoá thì tính 15 phút từ bây giờ.
	return u, err
}

// Authorize kiểm một mã theo sáu bước của mục 4.3, dừng ở bước đầu tiên không đạt. Mã đúng và còn hạn thì ghi dấu "đang
// gỡ" xuống đĩa: từ lúc hàm này trả nil, mọi lần khởi động chỉ còn gỡ tiếp, và bên gọi phải gọi Remove.
//
// Tham số:
//   - typed: chuỗi người ở Máy gõ. Đọc từ biến môi trường hoặc stdin, không từ tham số dòng lệnh. Go không xoá được
//     chuỗi khỏi bộ nhớ, nên nó còn đó tới khi tiến trình thoát.
//
// Trả *CodeRefusedError khi không nhận mã; lỗi khác là lỗi tệp trạng thái, khi đó Agent cũng chưa bị gỡ.
func (u *Uninstaller) Authorize(ctx context.Context, typed string) error {
	// Bước 1: đang khoá thì không nhìn tới mã, kể cả mã đúng.
	left, err := u.lockLeft(ctx)
	if err != nil {
		return err
	}
	if left > 0 {
		return &CodeRefusedError{Reason: CodeLocked, Message: fmt.Sprintf("Đã gõ sai mã %d lần liên tiếp nên Agent tạm khoá. Thử lại sau %s", maxCodeFailures, spokenDuration(left))}
	}
	// Bước 2: đọc khuôn. Chưa so với bí mật nào nên không tính là một lần sai.
	code, err := uninstallcodecontract.Parse(typed)
	switch {
	case errors.Is(err, uninstallcodecontract.ErrVersion):
		return &CodeRefusedError{Reason: CodeVersion, Message: "Xem lại ký tự đầu của mã; nếu đúng thì Agent này cũ quá, cần nâng cấp"}
	case err != nil:
		return &CodeRefusedError{Reason: CodeMalformed, Message: "Mã phải có 16 ký tự, xem lại mã vừa gõ"}
	}
	// Bước 3: lần thử phải nằm trên đĩa trước khi so. Không ghi được mà vẫn so thì chỉ cần làm đầy đĩa là dò mã được mãi.
	attempts, err := u.st.countCodeAttempt(ctx)
	if err != nil {
		return &CodeRefusedError{Reason: CodeUnsaved, Message: "Agent không ghi được xuống đĩa nên chưa kiểm mã. Giải phóng dung lượng ổ đĩa rồi gõ lại", Err: err}
	}
	if attempts.failures >= maxCodeFailures {
		u.lockedAt, u.lockSeen = u.cfg.clock().Now(), attempts.lock // Bỏ ở dưới nếu mã đúng.
	}
	owner, found, err := u.matchCode(ctx, code)
	if err != nil {
		return err
	}
	// Bước 4: không khớp thì giữ lần sai vừa ghi.
	if !found {
		return &CodeRefusedError{Reason: CodeWrong, Message: "Mã không đúng cho Máy này"}
	}
	// Bước 5: mã thật nhưng đã hết hạn. Nói cả giờ của Máy, để người ở đó nhận ra đồng hồ sai.
	if now := u.machineNow(); !now.Before(code.ExpiresAt()) {
		if err := u.st.forgiveCodeAttempt(ctx); err != nil {
			return err
		}
		u.lockedAt = time.Time{}
		return &CodeRefusedError{Reason: CodeExpired, Message: fmt.Sprintf("Mã đã hết hạn lúc %s; giờ của Máy này đang là %s", u.spokenTime(code.ExpiresAt()), u.spokenTime(now))}
	}
	// Bước 6.
	if err := u.st.markUninstalling(ctx, owner, code.ExpiresAt()); err != nil {
		return err
	}
	u.authorized = true
	u.step(UninstallMarked)
	return nil
}

// lockLeft trả thời gian khoá còn lại; 0 khi không khoá. Vừa hết khoá thì đếm lại từ đầu. Trả lỗi khi đọc, ghi tệp lỗi.
//
// Số lần sai và số thứ tự của lần khoá luôn đọc từ đĩa, vì nhiều tiến trình có thể cùng nhận mã. Mỗi tiến trình tự đo 15 phút
// của lần khoá nó thấy, và chỉ mở được đúng lần khoá đó: thiếu điều kiện này thì mở sẵn N lệnh là có thêm N lần năm lượt gõ.
func (u *Uninstaller) lockLeft(ctx context.Context) (time.Duration, error) {
	attempts, err := u.st.codeAttempts(ctx)
	if err != nil {
		return 0, err
	}
	if attempts.failures < maxCodeFailures {
		u.lockedAt = time.Time{}
		return 0, nil
	}
	now := u.cfg.clock().Now()
	if u.lockedAt.IsZero() || u.lockSeen != attempts.lock {
		u.lockedAt, u.lockSeen = now, attempts.lock
	}
	if left := codeLockFor - now.Sub(u.lockedAt); left > 0 {
		return left, nil
	}
	if err := u.st.resetCodeFailures(ctx, attempts.lock); err != nil {
		return 0, err
	}
	u.lockedAt = time.Time{}
	return 0, nil
}

// matchCode so mã với mọi bí mật đang giữ, không dừng ở cái đầu khớp, để thời gian trả lời không nói Agent đang giữ mấy
// cái và khớp cái nào.
//
// Trả bản cài mà mã dùng được. found = false khi không khớp cái nào; lỗi khi đọc tệp lỗi.
func (u *Uninstaller) matchCode(ctx context.Context, code uninstallcodecontract.Code) (agentID string, found bool, err error) {
	secrets, err := u.st.uninstallSecrets(ctx)
	defer clearSecrets(secrets)
	if err != nil {
		return "", false, err
	}
	for _, secret := range secrets {
		id, err := uuid.Parse(secret.agentID)
		if err != nil {
			continue // Server chỉ cấp UUID; dòng hỏng thì không mã nào tính được từ nó.
		}
		if code.Matches(secret.value, id) {
			agentID, found = secret.agentID, true
		}
	}
	return agentID, found, nil
}

// machineNow trả giờ của Máy, gồm phần lệch Config.ClockOffset.
func (u *Uninstaller) machineNow() time.Time { return u.cfg.clock().Now().Add(u.cfg.ClockOffset) }

// spokenTime viết một mốc giờ cho người ở Máy, theo múi giờ của Máy.
func (u *Uninstaller) spokenTime(at time.Time) string {
	zone := u.Zone
	if zone == nil {
		zone = time.Local
	}
	return at.In(zone).Format("15:04 02/01/2006")
}

// spokenDuration viết một khoảng thời gian cho người ở Máy, làm tròn lên giây: "14 phút 30 giây".
func spokenDuration(d time.Duration) string {
	seconds := int64((d + time.Second - 1) / time.Second)
	switch minutes, rest := seconds/60, seconds%60; {
	case minutes == 0:
		return fmt.Sprintf("%d giây", rest)
	case rest == 0:
		return fmt.Sprintf("%d phút", minutes)
	default:
		return fmt.Sprintf("%d phút %d giây", minutes, rest)
	}
}

// codeAttempts là tình trạng gõ mã trên đĩa, chung cho mọi tiến trình.
type codeAttempts struct {
	failures int   // Số lần gõ sai liên tiếp; maxCodeFailures là đang khoá.
	lock     int64 // Số thứ tự của lần khoá gần nhất, chỉ tăng.
}

// codeAttempts đọc số lần gõ sai và số thứ tự lần khoá. Trả lỗi khi đọc tệp lỗi.
func (s *State) codeAttempts(ctx context.Context) (out codeAttempts, err error) {
	if err := s.db.QueryRowContext(ctx, `SELECT failures, lock_seq FROM uninstall_attempt WHERE id = 1`).Scan(&out.failures, &out.lock); err != nil {
		return codeAttempts{}, fmt.Errorf("đọc số lần gõ sai mã gỡ: %w", err)
	}
	return out, nil
}

// countCodeAttempt ghi một lần thử xuống đĩa và trả tình trạng kể cả lần này; lần thử chạm trần mở một lần khoá mới. Trả lỗi khi
// không ghi được, kể cả khi tiến trình khác vừa dùng hết lượt.
func (s *State) countCodeAttempt(ctx context.Context) (out codeAttempts, err error) {
	err = s.db.QueryRowContext(ctx, `
		UPDATE uninstall_attempt SET failures = failures + 1, lock_seq = lock_seq + (failures + 1 = ?1)
		WHERE id = 1 AND failures < ?1 RETURNING failures, lock_seq`, maxCodeFailures).Scan(&out.failures, &out.lock)
	if err != nil {
		return codeAttempts{}, fmt.Errorf("ghi lần thử mã gỡ: %w", err)
	}
	return out, nil
}

// forgiveCodeAttempt bỏ lần thử vừa ghi vì mã hoá ra là mã thật. Các lần sai trước đó vẫn được tính. Trả lỗi khi ghi tệp
// lỗi.
func (s *State) forgiveCodeAttempt(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE uninstall_attempt SET failures = failures - 1 WHERE id = 1 AND failures > 0`); err != nil {
		return fmt.Errorf("bỏ lần thử mã gỡ: %w", err)
	}
	return nil
}

// resetCodeFailures đưa số lần gõ sai về 0 khi hết lần khoá lock. Agent đã khoá lại lần khác thì không đổi gì. Trả lỗi khi ghi
// tệp lỗi.
func (s *State) resetCodeFailures(ctx context.Context, lock int64) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE uninstall_attempt SET failures = 0 WHERE id = 1 AND lock_seq = ?`, lock); err != nil {
		return fmt.Errorf("mở khoá mã gỡ: %w", err)
	}
	return nil
}

// markUninstalling ghi dấu "đang gỡ" (mục 5.1 bước 1), và quyết định luôn có phải báo server không.
//
// Tham số:
//   - owner:     bản cài mà mã vừa gõ dùng được. Khác bản cài hiện tại thì gỡ mà không báo: tin sẽ mang agent_id mới,
//     server không có mã nào của nó và báo mức Cao sai (mục 3.4).
//   - expiresAt: giờ hết hạn ghi trong mã.
//
// Đã có dấu thì giữ dấu cũ. Trả lỗi khi ghi tệp lỗi; khi đó Agent chưa bị gỡ.
func (s *State) markUninstalling(ctx context.Context, owner string, expiresAt time.Time) error {
	return s.inTx(ctx, "đang gỡ", func(tx *sql.Tx) error {
		var (
			agentID   sql.NullString
			certified bool // Còn chứng chỉ để mở phiên và báo về.
		)
		err := tx.QueryRowContext(ctx, `SELECT agent_id, certificate IS NOT NULL FROM identity WHERE id = ?`, currentInstall).Scan(&agentID, &certified)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("đọc bản cài đang gỡ: %w", err)
		}
		outcome := UninstallOutcome("") // Còn phải báo.
		switch {
		case agentID.String != owner:
			outcome = UninstallOldInstall
		case !certified:
			outcome = UninstallNoCertificate
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO uninstall (id, agent_id, code_expires_at_ms, outcome) VALUES (1, ?, ?, ?) ON CONFLICT DO NOTHING`,
			agentID.String, expiresAt.UnixMilli(), string(outcome)); err != nil {
			return fmt.Errorf("ghi dấu đang gỡ: %w", err)
		}
		return nil
	})
}
