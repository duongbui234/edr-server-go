// Lượt dọn phiên hết hạn (06.23 mục 8.8; người dùng, 24/12/2026). Check chỉ
// thấy phiên hết hạn khi có người dùng lại nó, nên phiên bị bỏ quên không bao
// giờ được đóng và không có bản ghi session.expire. Vòng nền này đóng chúng.
package identityaccess

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

const (
	// SessionSweepEvery là nhịp của lượt dọn trong service. Đây là độ trễ tối đa
	// giữa lúc phiên quá hạn và lúc có bản ghi session.expire; việc chặn phiên
	// không phụ thuộc nhịp này vì mọi Check đều so mốc hạn.
	SessionSweepEvery = time.Minute
	// sessionSweepBatch là số phiên tối đa một giao dịch đóng, để giao dịch ngắn
	// cả khi có nhiều phiên tồn lại, ví dụ lượt đầu sau nâng cấp.
	sessionSweepBatch = 100
	// sessionSweepTimeout giới hạn một lô. Database treo thì lô bị bỏ và lượt
	// sau làm lại, thay vì vòng dọn đứng mãi.
	sessionSweepTimeout = 10 * time.Second
)

// RunSessionSweep chạy lượt dọn ngay khi được gọi, rồi mỗi khi tick có giá
// trị, cho tới khi ctx bị huỷ. Lô đang chạy lúc huỷ được rollback.
//
// Tham số:
//   - ctx:  context của service; bị huỷ khi tiến trình dừng.
//   - tick: nhịp chạy. Service truyền kênh của time.Ticker theo
//     SessionSweepEvery; test truyền kênh riêng để không chờ giờ thật.
//   - log:  logger của service, ghi lượt dọn lỗi.
//
// Lượt lỗi không trả ra ngoài: nhịp sau là lần thử lại.
func (s *AuthServer) RunSessionSweep(ctx context.Context, tick <-chan time.Time, log *slog.Logger) {
	for {
		// Lỗi do chính lệnh dừng (ctx bị huỷ) không phải sự cố, không ghi log.
		if err := s.SweepSessions(ctx); err != nil && ctx.Err() == nil {
			log.WarnContext(ctx, "chưa đóng được phiên hết hạn, thử lại ở lượt sau", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}

// SweepSessions là một lượt dọn: đóng mọi phiên còn mở đã quá hạn, từng lô tối
// đa sessionSweepBatch phiên, mỗi lô một giao dịch. Phiên đang bị giao dịch
// khác giữ (một Check đang chạy) được bỏ qua, không chờ.
//
// Trả nil khi lô cuối chưa đầy, hoặc lỗi của lô hỏng; các lô đã commit trước
// đó giữ nguyên.
func (s *AuthServer) SweepSessions(ctx context.Context) error {
	for {
		closed, err := s.sweepSessionBatch(ctx)
		// Lô chưa đầy nghĩa là không còn phiên quá hạn nào lấy được lúc này.
		if err != nil || closed < sessionSweepBatch {
			return err
		}
	}
}

// sweepSessionBatch đóng một lô phiên quá hạn và ghi session.expire cho từng
// phiên trong cùng giao dịch. Trả số phiên đã đóng. Lỗi SQL hay lỗi ghi kiểm
// toán làm cả lô rollback, để không có phiên nào bị đóng mà thiếu bằng chứng.
func (s *AuthServer) sweepSessionBatch(ctx context.Context) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, sessionSweepTimeout)
	defer cancel()
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mở giao dịch dọn phiên: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Cùng đồng hồ với Check, nên "quá hạn" ở hai nơi là một.
	now := s.clock()
	// MATERIALIZED buộc câu chọn chạy đúng một lần: nếu planner chạy lại nó cho
	// từng hàng, SKIP LOCKED mỗi lần trả hàng khác và lô vượt quá $2.
	// SKIP LOCKED: phiên đang bị Check giữ thì chính Check đó kết thúc và ghi,
	// hoặc lượt sau lấy. Sau khi khoá, PostgreSQL xét lại WHERE trên bản mới
	// nhất của hàng, nên phiên vừa được dời hạn không bị đóng.
	// Lý do chọn như Check: hạn tuyệt đối xét trước.
	rows, err := tx.QueryContext(ctx, `
		WITH due AS MATERIALIZED (
			SELECT token_digest FROM iam_sessions
			WHERE ended_at IS NULL AND least(idle_deadline, absolute_deadline) <= $1
			ORDER BY least(idle_deadline, absolute_deadline)
			LIMIT $2 FOR UPDATE SKIP LOCKED
		)
		UPDATE iam_sessions AS s
		SET ended_at = $1,
		    end_reason = CASE WHEN s.absolute_deadline <= $1 THEN 'absolute_timeout' ELSE 'idle_timeout' END
		FROM due WHERE s.token_digest = due.token_digest
		RETURNING s.user_id, s.end_reason
	`, now, sessionSweepBatch)
	if err != nil {
		return 0, fmt.Errorf("đóng phiên quá hạn: %w", err)
	}
	defer func() { _ = rows.Close() }()
	// Đọc hết hàng trước khi ghi: giao dịch chỉ có một kết nối, đang bận trả rows.
	var events []audit.Event
	for rows.Next() {
		var userID uuid.UUID
		var reason string
		if err := rows.Scan(&userID, &reason); err != nil {
			return 0, fmt.Errorf("đọc phiên vừa đóng: %w", err)
		}
		// Không có yêu cầu nào dẫn tới lần đóng này, nên mỗi bản ghi có ID riêng.
		events = append(events, sessionExpired(now, userID, reason, uuid.New()))
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("đọc phiên vừa đóng: %w", err)
	}
	for _, event := range events {
		if err := s.store.audit.Write(ctx, tx, event); err != nil {
			return 0, fmt.Errorf("ghi session.expire: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit lô dọn phiên: %w", err)
	}
	return len(events), nil
}

// sessionExpired dựng bản ghi session.expire, dùng chung cho Check và lượt dọn
// để hai đường ghi cùng một khuôn.
//
// Tham số:
//   - now:       giờ server lúc kết thúc phiên.
//   - userID:    tài khoản của phiên.
//   - reason:    idle_timeout hoặc absolute_timeout.
//   - requestID: ID yêu cầu gặp phiên hết hạn, hoặc ID mới với lượt dọn.
func sessionExpired(now time.Time, userID uuid.UUID, reason string, requestID uuid.UUID) audit.Event {
	return audit.Event{
		OccurredAt:      now,              // Giờ đóng phiên, không phải giờ phiên quá hạn.
		EventType:       "session",        // Nhóm bản ghi về vòng đời phiên.
		ActorType:       "system",         // Server tự đóng, không có người thao tác.
		ActorID:         Name,             // Tiến trình Identity & Access.
		Action:          "session.expire", // Hành động đọc trên trang Kiểm toán.
		ObjectType:      "user",           // Lịch sử tra theo tài khoản, không theo mã phiên bí mật.
		ObjectID:        userID.String(),  // ID tài khoản.
		Outcome:         "success",        // Phiên đã được kết thúc.
		OperationReason: reason,           // Hạn nào đã qua.
		RequestID:       requestID,        // Khoá nối với log.
	}
}
