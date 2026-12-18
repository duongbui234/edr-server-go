package agentsim

import (
	"context"
	"errors"
	"fmt"
	"time"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// ErrCertRevoked: chứng chỉ của máy giả lập đã bị thu hồi. Agent giả lập trả
// lỗi này khi Gateway đóng phiên bằng SessionClosed CERT_REVOKED, khi tải gói
// nhận packagecontract.StatusCertRevoked, và ở mọi lần chạy sau đó
// (EnsureEnrolled). Agent giả lập không gọi Enroll bằng kết nối mang chứng
// chỉ, nên Enroll CERT_REVOKED không đi qua đây. Agent dừng gửi và không nối
// lại: agent thật xử lý như lệnh huỷ đăng ký (04.3 mục 9.7 bước 4). Kiểm
// bằng errors.Is.
var ErrCertRevoked = errors.New("chứng chỉ agent đã bị thu hồi; agent dừng, không nối lại (cần cài lại để đăng ký mới)")

// Is cho errors.Is(err, ErrCertRevoked) nhận ra SessionClosed CERT_REVOKED.
//
// Tham số:
//   - target: lỗi đang so.
//
// Trả true khi target là ErrCertRevoked và lý do đóng là CERT_REVOKED.
func (e *SessionClosedError) Is(target error) bool {
	return target == ErrCertRevoked && e.Reason == uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED
}

// rememberRevocation ghi vào tệp trạng thái khi err cho biết chứng chỉ đã bị
// thu hồi, để lần chạy sau EnsureEnrolled dừng ngay mà không nối Gateway
// (không thử lại vô hạn).
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng.
//   - st:  trạng thái của máy giả lập.
//   - err: lỗi của phiên hay lần tải gói; nil thì không làm gì.
//
// Trả err nguyên văn; nếu ghi trạng thái lỗi thì gộp thêm lỗi đó.
func rememberRevocation(ctx context.Context, st *State, err error) error {
	if !errors.Is(err, ErrCertRevoked) {
		return err
	}
	if _, saveErr := st.db.ExecContext(ctx,
		`UPDATE identity SET revoked_at = ? WHERE id = 1 AND revoked_at IS NULL`,
		time.Now().UTC().Format(time.RFC3339)); saveErr != nil {
		return errors.Join(err, fmt.Errorf("ghi trạng thái thu hồi: %w", saveErr))
	}
	return err
}
