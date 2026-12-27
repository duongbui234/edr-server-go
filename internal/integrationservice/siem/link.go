package siem

// Một kết nối đang mở tới SIEM và việc phát hiện nó đã đứt (06.22 mục 6.3).

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
)

// link là một kết nối đang mở, kèm một goroutine luôn đọc nó. SIEM không gửi gì về, nên
// lệnh đọc chỉ trả về khi SIEM đóng, kết nối đứt hay có cảnh báo TLS. Thiếu goroutine
// này, dòng ghi vào kết nối SIEM đã đóng vẫn "thành công" ở máy này rồi mất.
type link struct {
	conn        *tls.Conn
	destination string        // State.Destination lúc nối; khác đi thì phải nối đích mới.
	openedAt    time.Time     // Để biết kết nối sống được bao lâu (đếm lại giãn cách).
	done        chan struct{} // Đóng khi goroutine đọc đã thoát.
	readErr     error         // Vì sao việc đọc dừng; chỉ đọc sau khi done đã đóng.
}

// openLink nhận kết nối vừa bắt tay xong và bắt đầu đọc nó.
//
// Tham số:
//   - conn:        kết nối từ outbound.Dialer, không còn hạn đọc.
//   - destination: State.Destination của cấu hình đã dùng để nối.
//   - at:          giờ nối xong.
func openLink(conn *tls.Conn, destination string, at time.Time) *link {
	l := &link{conn: conn, destination: destination, openedAt: at, done: make(chan struct{})}
	go func() { // Thoát khi SIEM đóng, khi stopReading đặt hạn, hoặc khi kết nối bị đóng.
		defer close(l.done)
		_, l.readErr = io.Copy(io.Discard, conn) // nil nghĩa là SIEM đã đóng (EOF).
	}()
	return l
}

// dead cho biết SIEM đã đóng hoặc kết nối đã đứt.
func (l *link) dead() bool {
	select {
	case <-l.done:
		return true
	default:
		return false
	}
}

// cause trả vì sao việc đọc dừng, cho log. Chỉ gọi khi dead() đã đúng.
func (l *link) cause() error {
	if l.readErr == nil {
		return io.EOF // io.Copy trả nil khi SIEM đóng phía của nó.
	}
	return l.readErr
}

// write ghi một khung. Trả lỗi khi quá limit hoặc kết nối hỏng; sau lỗi thì chiều ghi
// TLS không dùng lại được, phải bỏ kết nối.
func (l *link) write(frame []byte, limit time.Duration) error {
	if err := l.conn.SetWriteDeadline(time.Now().Add(limit)); err != nil {
		return fmt.Errorf("đặt hạn ghi: %w", err)
	}
	if _, err := l.conn.Write(frame); err != nil {
		return fmt.Errorf("ghi dòng cảnh báo: %w", err)
	}
	return nil
}

// drop bỏ kết nối ngay, không đóng sạch, và chờ goroutine đọc thoát.
func (l *link) drop() {
	_ = l.conn.NetConn().Close() // Không qua tls.Conn: đóng TLS còn cố ghi close_notify vào kết nối hỏng.
	<-l.done
}

// close đóng sạch kết nối (mục 6.3) rồi bỏ nó, chờ SIEM tối đa limit. ctx bị huỷ (dịch
// vụ đang dừng) thì chỉ còn tối đa grace.
//
// Trả *outbound.Error: CONNECTION_LOST khi kết nối đã đứt hoặc bị cắt ngang,
// PEER_NOT_CLOSING khi SIEM không đóng theo trong limit.
func (l *link) close(ctx context.Context, limit, grace time.Duration) error {
	defer l.drop()
	// Dừng việc đọc trước: closeClean tự đọc tới EOF, hai bên cùng đọc thì bên kia có thể
	// nuốt mất RST và coi là đóng sạch.
	if err := l.conn.SetReadDeadline(time.Unix(1, 0)); err != nil {
		return &outbound.Error{Code: contract.CodeConnectionLost, Err: err}
	}
	<-l.done
	var timeout net.Error
	if !errors.As(l.readErr, &timeout) || !timeout.Timeout() { // Đọc đã dừng vì SIEM đóng, không phải vì hạn vừa đặt.
		return &outbound.Error{Code: contract.CodeConnectionLost, Err: fmt.Errorf("SIEM đã đóng trước: %w", l.cause())}
	}
	if ctx.Err() != nil {
		limit = min(limit, grace)
	}
	defer abortAfter(ctx, l.conn.NetConn(), grace)() // ctx bị huỷ giữa lúc đang chờ SIEM.
	return closeClean(l.conn, limit)
}

// abortAfter đóng hẳn raw khi ctx đã bị huỷ quá grace mà việc đang làm chưa xong, để
// một SIEM treo không giữ dịch vụ quá ngân sách tắt máy. Đóng socket chắc chắn hơn đặt
// hạn: lần ghi kế tiếp đặt hạn mới sẽ đè mất hạn cũ.
//
// Trả hàm phải gọi khi việc đã xong.
func abortAfter(ctx context.Context, raw net.Conn, grace time.Duration) (done func()) {
	finished := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		timer := time.NewTimer(grace)
		defer timer.Stop()
		select {
		case <-finished:
		case <-timer.C:
			_ = raw.Close()
		}
	})
	return func() {
		close(finished)
		stop()
	}
}
