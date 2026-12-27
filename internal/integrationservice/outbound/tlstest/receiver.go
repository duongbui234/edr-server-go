package tlstest

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Behavior chọn cách bộ nhận cư xử sau khi bắt tay, để test các kiểu SIEM hỏng.
type Behavior int

const (
	// CloseCleanly đọc tới khi phía gửi đóng rồi đóng theo. Đây là SIEM ngoan.
	CloseCleanly Behavior = iota
	// NeverClose đọc hết nhưng giữ kết nối mở, như SIEM không đóng theo FIN.
	NeverClose
	// CloseThenReset đọc tới khi phía gửi đóng, gửi close_notify rồi huỷ kết nối bằng
	// RST thay vì FIN, như thiết bị mạng cắt ngang.
	CloseThenReset
	// DropAfterHandshake đóng TCP ngay sau bắt tay, không đọc gì.
	DropAfterHandshake
)

// Receiver là bộ nhận syslog TLS chạy trong tiến trình test, trên 127.0.0.1.
type Receiver struct {
	Port uint16 // Cổng đang nghe.

	listener net.Listener
	behavior Behavior
	mu       sync.Mutex
	frames   []string   // Thân các khung RFC 5425 đã nhận, theo thứ tự.
	peers    []string   // Tên chứng chỉ phía EDR của từng kết nối đã bắt tay; rỗng là không trình.
	accepted int        // Số kết nối TCP đã nhận, kể cả bắt tay hỏng.
	conns    []net.Conn // Kết nối đang giữ, đóng khi test xong.
	wg       sync.WaitGroup
}

// NewReceiver mở bộ nhận với cấu hình TLS config và cách cư xử behavior. Bộ nhận tự
// đóng khi test xong.
func NewReceiver(t testing.TB, config *tls.Config, behavior Behavior) *Receiver {
	t.Helper()
	return NewReceiverAt(t, "127.0.0.1:0", config, behavior)
}

// NewReceiverAt như NewReceiver nhưng nghe ở address ("ip:cổng"; cổng 0 là chọn cổng
// trống). Test chặn địa chỉ cần nhiều đích trên nhiều IP loopback, có khi cùng một
// cổng vì một tên trả nhiều IP.
func NewReceiverAt(t testing.TB, address string, config *tls.Config, behavior Behavior) *Receiver {
	t.Helper()
	var listen net.ListenConfig
	listener, err := listen.Listen(t.Context(), "tcp", address)
	require.NoError(t, err)
	_, port, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	number, err := strconv.ParseUint(port, 10, 16)
	require.NoError(t, err)
	r := &Receiver{Port: uint16(number), listener: listener, behavior: behavior}
	r.wg.Go(func() {
		for {
			raw, err := listener.Accept()
			if err != nil {
				return // Listener đã đóng: test xong.
			}
			r.mu.Lock()
			r.accepted++
			r.conns = append(r.conns, raw)
			r.mu.Unlock()
			r.wg.Go(func() { r.serve(raw, config) })
		}
	})
	t.Cleanup(func() {
		_ = listener.Close()
		r.mu.Lock()
		for _, conn := range r.conns {
			_ = conn.Close()
		}
		r.mu.Unlock()
		r.wg.Wait()
	})
	return r
}

// serve bắt tay trên một kết nối rồi làm theo behavior.
func (r *Receiver) serve(raw net.Conn, config *tls.Config) {
	conn := tls.Server(raw, config)
	_ = raw.SetDeadline(time.Now().Add(30 * time.Second)) // Chặn test treo vô hạn.
	// context.Background: hạn của kết nối ở dòng trên đã chặn bắt tay treo.
	if err := conn.HandshakeContext(context.Background()); err != nil {
		_ = raw.Close()
		return
	}
	peer := ""
	if certs := conn.ConnectionState().PeerCertificates; len(certs) > 0 {
		peer = certs[0].Subject.CommonName
	}
	r.mu.Lock()
	r.peers = append(r.peers, peer)
	r.mu.Unlock()
	if r.behavior == DropAfterHandshake {
		_ = raw.Close()
		return
	}
	reader := bufio.NewReader(conn)
	for {
		frame, err := readFrame(reader)
		if err != nil {
			break
		}
		r.mu.Lock()
		r.frames = append(r.frames, frame)
		r.mu.Unlock()
	}
	switch r.behavior {
	case CloseCleanly:
		_ = conn.Close() // Gửi close_notify rồi FIN.
	case CloseThenReset:
		_ = conn.CloseWrite() // close_notify.
		if tcp, ok := raw.(*net.TCPConn); ok {
			_ = tcp.SetLinger(0) // Linger 0: Close gửi RST thay vì FIN.
		}
		_ = raw.Close()
	case NeverClose:
		// Giữ nguyên; Cleanup sẽ đóng.
	case DropAfterHandshake:
	}
}

// readFrame đọc một khung RFC 5425: "<số byte> <bản tin>". Trả lỗi khi hết kết nối
// hoặc khung sai.
func readFrame(reader *bufio.Reader) (string, error) {
	head, err := reader.ReadString(' ')
	if err != nil {
		return "", err
	}
	size, err := strconv.Atoi(strings.TrimSuffix(head, " "))
	if err != nil || size <= 0 || size > 1<<20 {
		return "", errors.New("độ dài khung sai: " + head)
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(reader, body); err != nil {
		return "", err
	}
	return string(body), nil
}

// Frames trả bản sao các bản tin đã nhận.
func (r *Receiver) Frames() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.frames...)
}

// Peers trả tên chứng chỉ phía EDR của từng kết nối đã bắt tay xong.
func (r *Receiver) Peers() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.peers...)
}

// Accepted trả số kết nối TCP đã tới. Test chặn địa chỉ xem ở đây, phía đích.
func (r *Receiver) Accepted() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.accepted
}
