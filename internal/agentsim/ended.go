package agentsim

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tệp này xử lý lúc server nói bản cài đã kết thúc (LLD 9.7 mục 3.3): bản cài bị huỷ đăng ký, đã gỡ, bị thay thế, hoặc
// chứng chỉ bị thu hồi khẩn cấp. Agent dọn khoá và hàng đợi, giữ bí mật mã gỡ, và không bao giờ nối lại bằng bản cài đó.

// ErrCertRevoked: chứng chỉ của máy giả lập đã bị thu hồi. Agent giả lập trả
// lỗi này khi Gateway đóng phiên bằng SessionClosed CERT_REVOKED, khi tải gói
// nhận packagecontract.StatusCertRevoked, và ở mọi lần chạy sau đó
// (EnsureEnrolled). Agent giả lập không gọi Enroll bằng kết nối mang chứng
// chỉ, nên Enroll CERT_REVOKED không đi qua đây. Kiểm bằng errors.Is.
var ErrCertRevoked = errors.New("chứng chỉ agent đã bị thu hồi; agent dừng, không nối lại (chạy lệnh enroll với token để đăng ký lại, sẽ phải chờ duyệt)")

// ErrUnenrolled: bản cài đã bị huỷ đăng ký ở server, đã gỡ hoặc đã bị thay thế.
// Agent làm như với ErrCertRevoked, chỉ khác câu nói cho người dùng Máy. Kiểm
// bằng errors.Is.
var ErrUnenrolled = errors.New("agent đã bị huỷ đăng ký ở server; agent dừng, không nối lại (chạy lệnh enroll với token để đăng ký lại)")

// endedErrors: lý do đóng phiên nào làm bản cài kết thúc, và lỗi tương ứng. Mọi lý do khác, kể cả SERVER_UNAVAILABLE khi
// server không có hồ sơ của Agent, không được làm Agent xoá gì (Đ10).
var endedErrors = map[uplinkv1.CloseReason]error{
	uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED: ErrCertRevoked,
	uplinkv1.CloseReason_CLOSE_REASON_UNENROLLED:   ErrUnenrolled,
}

// Is cho errors.Is nhận ra ErrCertRevoked và ErrUnenrolled từ lý do đóng phiên.
//
// Tham số:
//   - target: lỗi đang so.
//
// Trả true khi target là lỗi ứng với lý do đóng.
func (e *SessionClosedError) Is(target error) bool {
	ended, ok := endedErrors[e.Reason]
	return ok && target == ended
}

// rememberEnd dọn bản cài khi err cho biết nó đã kết thúc, để lần chạy sau
// EnsureEnrolled dừng ngay mà không nối Gateway. Gọi sau khi mọi goroutine còn
// ghi vào st đã dừng, nếu không sổ lệnh hay hàng đợi vừa xoá lại có dòng mới.
//
// Tham số:
//   - ctx:     huỷ khi nhận tín hiệu dừng; lần chạy sau nghe lại lý do và dọn.
//   - st:      trạng thái của máy giả lập.
//   - agentID: bản cài của phiên vừa bị đóng.
//   - err:     lỗi của phiên hay lần tải gói; nil thì không làm gì.
//
// Trả err nguyên văn; nếu dọn lỗi thì gộp thêm lỗi đó.
func rememberEnd(ctx context.Context, st *State, agentID string, err error) error {
	for reason, ended := range endedErrors {
		if errors.Is(err, ended) {
			return errors.Join(err, st.endInstallation(ctx, agentID, reason))
		}
	}
	return err
}

// endInstallation ghi bản cài đã kết thúc và dọn nó, trong một giao dịch (mục 3.3 bước 1): xoá khoá riêng, chứng chỉ,
// hàng đợi gửi và sổ lệnh. Giữ agent_id, bí mật mã gỡ, số lần gõ sai, khu cách ly, policy và ngoại lệ tệp.
//
// Không làm gì trong ba trường hợp: agentID không phải bản cài hiện tại (lý do đóng tới muộn từ phiên của bản cài cũ),
// bản cài đã kết thúc từ trước, hoặc Máy đang gỡ Agent (việc gỡ cần khoá để báo về, và tự xoá mọi thứ).
//
// Tham số:
//   - agentID: bản cài của phiên vừa bị đóng.
//   - reason:  CERT_REVOKED hoặc UNENROLLED.
//
// Trả lỗi khi ghi tệp lỗi; khi đó chưa có gì bị xoá.
func (s *State) endInstallation(ctx context.Context, agentID string, reason uplinkv1.CloseReason) error {
	if err := s.eraseDeleted(ctx); err != nil {
		return err
	}
	if err := s.inTx(ctx, "dọn bản cài đã kết thúc", func(tx *sql.Tx) error {
		if uninstalling, err := isUninstalling(ctx, tx); err != nil || uninstalling {
			return err
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE identity SET private_key = NULL, certificate = NULL, ended_at = ?, ended_reason = ?
			WHERE id = ? AND agent_id = ? AND ended_at IS NULL`,
			s.clock.Now().UTC().Format(time.RFC3339), int32(reason), currentInstall, agentID)
		if err != nil {
			return fmt.Errorf("ghi bản cài đã kết thúc: %w", err)
		}
		if ended, err := result.RowsAffected(); err != nil || ended == 0 {
			return err
		}
		return dropUplinkData(ctx, tx)
	}); err != nil {
		return err
	}
	s.truncateLog(ctx)
	return nil
}

// dropUplinkData xoá mọi thứ chỉ có nghĩa với một bản cài đã đăng ký: hàng đợi gửi cùng epoch, bản ghi còn nợ, bộ đếm bản
// ghi bị từ chối và sổ lệnh. Bản cài sau bắt đầu lại từ số 1. Trả lỗi khi ghi tệp lỗi.
func dropUplinkData(ctx context.Context, tx *sql.Tx) error {
	// Trước khi mất sổ lệnh: chỉ sổ lệnh biết bản tạm của lần khôi phục dở nằm ở đâu.
	if err := dropRestoreTemps(ctx, tx); err != nil {
		return err
	}
	for _, query := range []string{
		`DELETE FROM queue_record`, // Trước stream_progress mà nó tham chiếu.
		`DELETE FROM queue_gap`,
		`DELETE FROM stream_progress`,
		`DELETE FROM queue`,
		`DELETE FROM owed_record`,
		`DELETE FROM record_rejection`,
		`DELETE FROM command`,
	} {
		if _, err := tx.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("xoá hàng đợi và sổ lệnh: %w", err)
		}
	}
	return nil
}

// dropRestoreTemps xoá bản tạm của các lệnh khôi phục đang làm dở. Bình thường lần chạy sau của Agent dọn chúng
// (fileGuard.cleanUp); mất sổ lệnh thì không còn ai dọn, và một tệp từng bị cách ly nằm lại trên đĩa.
//
// Trả lỗi khi đọc, ghi tệp lỗi.
func dropRestoreTemps(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT q.path, c.command_id FROM command c JOIN quarantine_item q ON q.item_id = c.item_id WHERE c.kind = ? AND c.state = ?`,
		int32(uplinkv1.CommandKind_COMMAND_KIND_RESTORE), int32(uplinkv1.CommandState_COMMAND_STATE_RUNNING))
	if err != nil {
		return fmt.Errorf("tìm lần khôi phục dở: %w", err)
	}
	var temps []string
	for err == nil && rows.Next() {
		var path, command string
		if err = rows.Scan(&path, &command); err == nil {
			temps = append(temps, path+restoreTempMark+command)
		}
	}
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return fmt.Errorf("tìm lần khôi phục dở: %w", err)
	}
	for _, temp := range temps {
		if _, err := tx.ExecContext(ctx, `DELETE FROM disk_node WHERE path_key = ? AND kind = ?`, diskKey(temp), diskFile); err != nil {
			return fmt.Errorf("xoá bản tạm của lần khôi phục dở: %w", err)
		}
	}
	return nil
}

// eraseDeleted bảo SQLite ghi đè số 0 lên các dòng bị xoá từ lúc này. Mặc định SQLite chỉ đánh dấu chỗ trống, nên khoá
// và bí mật đã xoá vẫn đọc được từ tệp. Trả lỗi khi không đặt được: khi đó chưa xoá gì.
func (s *State) eraseDeleted(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `PRAGMA secure_delete = ON`); err != nil {
		return fmt.Errorf("bật ghi đè phần đã xoá: %w", err)
	}
	return nil
}

// truncateLog gộp nhật ký -wal vào tệp chính rồi cắt nó về rỗng, để bản cũ của khoá vừa xoá không còn nằm trong nhật ký.
// Tiến trình khác đang đọc tệp thì chưa cắt được; lần đóng tệp cuối cùng làm nốt, nên bỏ qua lỗi.
func (s *State) truncateLog(ctx context.Context) {
	_, _ = s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
}
