package siem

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

// defaultTimeout là hạn của lần ghi và của lần đóng sạch một bản thử (mục 7.4).
const defaultTimeout = 10 * time.Second

// Sender gửi tới một SIEM. Mỗi bản thử dùng một kết nối riêng.
type Sender struct {
	Dialer   *outbound.Dialer // Đường nối ra ngoài, giữ chính sách địa chỉ.
	Hostname string           // HOSTNAME trong đầu syslog.
	// WriteTimeout, CloseTimeout: hạn ghi và hạn chờ SIEM đóng theo; 0 là 10 giây.
	// Test đặt giá trị ngắn.
	WriteTimeout time.Duration
	CloseTimeout time.Duration
}

// Result là kết quả của một bản thử.
type Result struct {
	// Written: dòng đã ghi lên kết nối và kết nối không bị đứt. Không nghĩa là SIEM đã
	// đọc hay phân tích dòng đó.
	Written   bool
	ErrorCode string // Mã ở mục 4.3; rỗng khi đóng sạch được.
	Err       error  // Chi tiết cho log; không đi ra khỏi dịch vụ.
}

// SendTest nối tới target, ghi một bản tin thử mang mã code rồi đóng sạch.
//
// Tham số:
//   - ctx:    huỷ thì dừng ở bất cứ bước nào.
//   - target: đích và CA, chứng chỉ phía EDR đã lưu.
//   - code:   mã từ NewTestCode, đã ghi vào kiểm toán trước khi gọi.
//   - at:     giờ gửi.
//
// Mọi kiểu hỏng trả trong Result, không có lỗi riêng.
func (s Sender) SendTest(ctx context.Context, target outbound.Target, code string, at time.Time) Result {
	conn, err := s.Dialer.Dial(ctx, target)
	if err != nil {
		return Result{ErrorCode: outbound.Code(err), Err: err}
	}
	defer func() { _ = conn.NetConn().Close() }() // Đóng TCP ở mọi nhánh; nhánh đóng sạch đã đóng hai chiều trước đó.
	// Người gọi huỷ thì đặt hạn về quá khứ để lệnh đọc, ghi đang chờ trả về ngay.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	if err := conn.SetWriteDeadline(time.Now().Add(orDefault(s.WriteTimeout))); err != nil {
		return Result{ErrorCode: contract.CodeConnectionLost, Err: err}
	}
	if _, err := conn.Write(Frame(TestMessage(code, s.Hostname, at))); err != nil {
		return Result{ErrorCode: contract.CodeConnectionLost, Err: fmt.Errorf("ghi bản thử: %w", err)}
	}
	if err := closeClean(conn, orDefault(s.CloseTimeout)); err != nil {
		errorCode := outbound.Code(err)
		// SIEM giữ kết nối mở: dòng đã ghi, chỉ là chưa được xác nhận. Đứt giữa chừng thì
		// không biết dòng có tới không nên không nói là đã ghi.
		return Result{Written: errorCode == contract.CodePeerNotClosing && ctx.Err() == nil, ErrorCode: errorCode, Err: err}
	}
	return Result{Written: true}
}

// orDefault trả hạn đã đặt, hoặc defaultTimeout khi bỏ trống.
func orDefault(d time.Duration) time.Duration {
	if d <= 0 {
		return defaultTimeout
	}
	return d
}

// closeClean đóng sạch một kết nối (mục 6.3): báo không gửi nữa rồi chờ máy chủ đóng
// phía của nó. Đóng sạch được là bằng chứng mạnh nhất syslog cho phép rằng máy chủ đã
// đọc hết những gì đã ghi.
//
// Trình tự: close_notify của TLS → FIN của TCP → đọc TLS tới khi máy chủ đóng → đọc
// TCP tới FIN của máy chủ. Trả *outbound.Error: PEER_NOT_CLOSING khi quá limit,
// CONNECTION_LOST khi bị cắt ngang (kể cả RST sau close_notify).
func closeClean(conn *tls.Conn, limit time.Duration) error {
	if err := conn.SetDeadline(time.Now().Add(limit)); err != nil {
		return &outbound.Error{Code: contract.CodeConnectionLost, Err: err}
	}
	if err := conn.CloseWrite(); err != nil { // close_notify: "không còn dữ liệu TLS".
		return closeError(err)
	}
	raw := conn.NetConn()
	if tcp, ok := raw.(*net.TCPConn); ok {
		if err := tcp.CloseWrite(); err != nil { // FIN: đóng chiều ghi, vẫn đọc được.
			return closeError(err)
		}
	}
	if _, err := io.Copy(io.Discard, conn); err != nil { // Tới close_notify hoặc EOF của máy chủ.
		return closeError(err)
	}
	if _, err := io.Copy(io.Discard, raw); err != nil { // Tới FIN; RST hiện ra ở đây.
		return closeError(err)
	}
	return nil
}

// closeError phân loại lỗi trong lúc đóng sạch.
func closeError(err error) error {
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return &outbound.Error{Code: contract.CodePeerNotClosing, Err: err}
	}
	return &outbound.Error{Code: contract.CodeConnectionLost, Err: err}
}
