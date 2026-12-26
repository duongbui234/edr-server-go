package agentsim

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/uninstallcodecontract"
)

// codeFor tính mã gỡ như server, từ bí mật, bản cài và giờ hết hạn.
func codeFor(t *testing.T, secret []byte, agentID string, expiresAt time.Time) string {
	t.Helper()
	code, err := uninstallcodecontract.New(secret, uuid.MustParse(agentID), expiresAt)
	require.NoError(t, err)
	return code
}

// codeLab là một Agent đang giữ bí mật 1, cùng bộ gỡ trên đồng hồ điều khiển bằng tay.
type codeLab struct {
	t       *testing.T
	st      *State
	agentID string
	clock   *manualClock
	cfg     Config
	u       *Uninstaller
}

// newCodeLab dựng codeLab trên tệp trạng thái trống.
func newCodeLab(t *testing.T) *codeLab {
	t.Helper()
	l := &codeLab{t: t, st: openTempState(t), agentID: uuid.NewString(), clock: newManualClock()}
	installAs(t, l.st, l.agentID)
	require.NoError(t, l.st.saveSecret(t.Context(), l.agentID, 1, 0, secretOf(1)))
	l.cfg = Config{Clock: l.clock}
	l.restart()
	return l
}

// restart tạo lại bộ gỡ, như Agent vừa khởi động lại trên cùng tệp trạng thái.
func (l *codeLab) restart() {
	l.t.Helper()
	u, err := NewUninstaller(l.t.Context(), l.cfg, l.st)
	require.NoError(l.t, err)
	u.Zone = time.UTC
	l.u = u
}

// code trả mã đúng, hết hạn sau ttl kể từ giờ hiện tại của đồng hồ (ttl âm là đã hết hạn).
func (l *codeLab) code(ttl time.Duration) string {
	return codeFor(l.t, secretOf(1), l.agentID, l.clock.Now().Add(ttl).Truncate(time.Minute))
}

// refused gõ typed và kiểm Agent từ chối vì want. Trả câu cho người ở Máy. Câu đó và mọi lỗi không bao giờ lặp lại mã.
func (l *codeLab) refused(typed string, want CodeRefusal) string {
	l.t.Helper()
	err := l.u.Authorize(l.t.Context(), typed)
	var refused *CodeRefusedError
	require.ErrorAs(l.t, err, &refused)
	require.Equal(l.t, want, refused.Reason)
	if len(typed) >= 16 {
		require.NotContains(l.t, err.Error(), typed)
	}
	marked, err := isUninstalling(l.t.Context(), l.st.db)
	require.NoError(l.t, err)
	require.False(l.t, marked)
	return refused.Message
}

// wrongCode là mã đủ khuôn, tính từ một bí mật khác.
func (l *codeLab) wrongCode() string {
	return codeFor(l.t, secretOf(200), l.agentID, l.clock.Now().Add(time.Hour).Truncate(time.Minute))
}

// Gõ sai 5 lần thì khoá đủ 15 phút tính theo thời gian Agent chạy: mã đúng cũng bị từ chối, khởi động lại thì khoá lại từ
// đầu, chỉnh giờ của Máy tới không rút ngắn được. Hết khoá thì đếm lại từ đầu (Đ1).
func TestFiveWrongCodesLockForFifteenMinutes(t *testing.T) {
	l := newCodeLab(t)
	for range maxCodeFailures {
		require.Equal(t, "Mã không đúng cho Máy này", l.refused(l.wrongCode(), CodeWrong))
	}
	require.Contains(t, l.refused(l.code(time.Hour), CodeLocked), "15 phút")
	l.clock.advance(14*time.Minute + 30*time.Second)
	require.Contains(t, l.refused(l.code(time.Hour), CodeLocked), "30 giây")

	l.restart()
	require.Contains(t, l.refused(l.code(time.Hour), CodeLocked), "15 phút", "khởi động lại thì khoá lại đủ")
	l.cfg.ClockOffset = 24 * time.Hour
	l.u.cfg.ClockOffset = 24 * time.Hour // Người ở Máy chỉnh đồng hồ Windows tới một ngày.
	require.Contains(t, l.refused(l.code(time.Hour), CodeLocked), "15 phút", "chỉnh giờ không mở được khoá")
	l.u.cfg.ClockOffset = 0

	l.clock.advance(15*time.Minute - time.Second)
	l.refused(l.code(time.Hour), CodeLocked)
	l.clock.advance(time.Second)
	for range maxCodeFailures - 1 {
		l.refused(l.wrongCode(), CodeWrong)
	}
	require.NoError(t, l.u.Authorize(t.Context(), l.code(time.Hour)), "hết khoá thì được đủ năm lượt mới")
}

// Gõ sai khuôn không tính là lần sai: chưa so với bí mật nào. Mã thật đã hết hạn cũng không tính, và câu báo nói cả giờ
// của Máy. Các lần sai trước đó vẫn được giữ.
func TestMalformedAndExpiredCodesDoNotCount(t *testing.T) {
	l := newCodeLab(t)
	for range maxCodeFailures - 1 {
		l.refused(l.wrongCode(), CodeWrong)
	}
	for range 10 {
		require.Equal(t, "Mã phải có 16 ký tự, xem lại mã vừa gõ", l.refused("10G7-0RD7", CodeMalformed))
		require.Equal(t, "Xem lại ký tự đầu của mã; nếu đúng thì Agent này cũ quá, cần nâng cấp",
			l.refused("2"+l.code(time.Hour)[1:], CodeVersion))
		require.Equal(t, "Mã đã hết hạn lúc 07:00 20/12/2026; giờ của Máy này đang là 08:00 20/12/2026", l.refused(l.code(-time.Hour), CodeExpired))
	}
	l.refused(l.wrongCode(), CodeWrong)
	l.refused(l.code(time.Hour), CodeLocked)
}

// Lần thử được ghi xuống đĩa trước khi so mã: không ghi được thì từ chối cả mã đúng, nếu không chỉ cần làm đầy đĩa là dò
// mã được mãi. Agent chết ngay sau lần ghi cũng không được thêm lượt.
func TestCodeIsNotCheckedWhenAttemptCannotBeSaved(t *testing.T) {
	l := newCodeLab(t)
	_, err := l.st.db.ExecContext(t.Context(), `CREATE TRIGGER full BEFORE UPDATE ON uninstall_attempt BEGIN SELECT RAISE(ABORT, 'đĩa đầy'); END`)
	require.NoError(t, err)
	message := l.refused(l.code(time.Hour), CodeUnsaved)
	require.Contains(t, message, "không ghi được xuống đĩa")
	_, err = l.st.db.ExecContext(t.Context(), `DROP TRIGGER full`)
	require.NoError(t, err)
	require.NoError(t, l.u.Authorize(t.Context(), l.code(time.Hour)))

	l = newCodeLab(t)
	for range maxCodeFailures { // Mỗi vòng: ghi lần thử rồi chết trước khi so.
		_, err := l.st.countCodeAttempt(t.Context())
		require.NoError(t, err)
	}
	l.restart()
	l.refused(l.code(time.Hour), CodeLocked)
}

// Mã được nhận khi khớp bất kỳ bí mật nào Agent đang giữ, và gõ thế nào cũng được miễn đúng mã. Mã của Agent khác, mã sửa
// giờ hết hạn thì không.
func TestCodeMatchesEveryHeldSecret(t *testing.T) {
	setup := func(t *testing.T) *codeLab {
		l := newCodeLab(t)
		require.NoError(t, l.st.saveSecret(t.Context(), l.agentID, 2, 1, secretOf(2)))
		return l
	}
	for _, tt := range []struct {
		name string
		code func(l *codeLab, at time.Time) string
		want CodeRefusal // Rỗng khi mã phải được nhận.
	}{
		{name: "bí mật cũ", code: func(l *codeLab, at time.Time) string { return codeFor(l.t, secretOf(1), l.agentID, at) }},
		{name: "bí mật mới", code: func(l *codeLab, at time.Time) string { return codeFor(l.t, secretOf(2), l.agentID, at) }},
		{name: "chữ thường, dấu cách", code: func(l *codeLab, at time.Time) string {
			return " " + strings.ToLower(strings.ReplaceAll(codeFor(l.t, secretOf(2), l.agentID, at), "-", " "))
		}},
		{name: "Agent khác", code: func(l *codeLab, at time.Time) string { return codeFor(l.t, secretOf(1), uuid.NewString(), at) }, want: CodeWrong},
		{name: "sửa giờ", want: CodeWrong, code: func(l *codeLab, at time.Time) string {
			short, long := codeFor(l.t, secretOf(1), l.agentID, at), codeFor(l.t, secretOf(1), l.agentID, at.Add(24*time.Hour))
			// Ký tự 1–6 của mã là phiên bản và giờ hết hạn, chiếm "XXXX-XX".
			return long[:7] + short[7:]
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := setup(t)
			typed := tt.code(l, l.clock.Now().Add(time.Hour).Truncate(time.Minute))
			if tt.want != "" {
				l.refused(typed, tt.want)
				return
			}
			require.NoError(t, l.u.Authorize(t.Context(), typed))
		})
	}
}

// Agent chỉ xét đồng hồ của Máy (ADR 0016): lùi giờ thì mã cũ dùng lại được.
func TestClockSetBackRevivesOldCode(t *testing.T) {
	l := newCodeLab(t)
	old := l.code(-4 * 24 * time.Hour)
	l.refused(old, CodeExpired)
	l.cfg.ClockOffset = -5 * 24 * time.Hour
	l.restart()
	require.NoError(t, l.u.Authorize(t.Context(), old))
}

// Tiến trình khác gõ sai tới mức khoá thì tiến trình này cũng khoá, đủ 15 phút tính từ lúc nó thấy.
func TestLockIsSharedBetweenProcesses(t *testing.T) {
	l := newCodeLab(t)
	other, err := NewUninstaller(t.Context(), l.cfg, l.st)
	require.NoError(t, err)
	l.clock.advance(time.Hour)
	for range maxCodeFailures {
		var refused *CodeRefusedError
		require.True(t, errors.As(other.Authorize(t.Context(), l.wrongCode()), &refused))
	}
	require.Contains(t, l.refused(l.code(time.Hour), CodeLocked), "15 phút")
}

// Mở sẵn nhiều lệnh uninstall lúc đang khoá không mua thêm lượt gõ: hết 15 phút thì mọi tiến trình chung nhau đúng năm lượt,
// rồi khoá lại đủ 15 phút.
func TestManyProcessesShareTheSameAttempts(t *testing.T) {
	l := newCodeLab(t)
	for range maxCodeFailures {
		l.refused(l.wrongCode(), CodeWrong)
	}
	others := make([]*Uninstaller, 20)
	for i := range others {
		u, err := NewUninstaller(t.Context(), l.cfg, l.st)
		require.NoError(t, err)
		others[i] = u
	}
	compared := func() (n int) {
		for _, u := range others {
			for range maxCodeFailures {
				var refused *CodeRefusedError
				require.True(t, errors.As(u.Authorize(t.Context(), l.wrongCode()), &refused))
				if refused.Reason == CodeWrong {
					n++
				}
			}
		}
		return n
	}
	l.clock.advance(codeLockFor)
	require.Equal(t, maxCodeFailures, compared())
	l.clock.advance(codeLockFor - time.Second)
	require.Zero(t, compared(), "khoá lại đủ 15 phút với mọi tiến trình")
	l.clock.advance(time.Second)
	require.Equal(t, maxCodeFailures, compared())
}
