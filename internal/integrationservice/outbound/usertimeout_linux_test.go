package outbound_test

import (
	"context"
	"crypto/tls"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
)

// deafPeer là máy chủ TLS bắt tay xong rồi không bao giờ đọc, với bộ đệm nhận nhỏ để cửa
// sổ TCP đầy ngay: SIEM treo mà vẫn giữ kết nối.
func deafPeer(t *testing.T) outbound.Target {
	t.Helper()
	ca := tlstest.NewCA(t, "CA thử")
	config := serverTLS(ca.Issue(t, "siem", []string{"localhost"}))
	listen := net.ListenConfig{Control: func(_, _ string, raw syscall.RawConn) error {
		var failed error
		if err := raw.Control(func(fd uintptr) {
			failed = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_RCVBUF, 4096)
		}); err != nil {
			return err
		}
		return failed
	}}
	listener, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	accepted := make(chan net.Conn, 1)
	go func() { // Thoát khi listener đóng.
		conn, err := listener.Accept()
		if err != nil {
			close(accepted)
			return
		}
		_ = tls.Server(conn, config).HandshakeContext(context.Background())
		accepted <- conn
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		if conn, ok := <-accepted; ok {
			_ = conn.Close()
		}
	})
	return outbound.Target{Host: "localhost", Port: portOf(t, listener), RootCAs: ca.Pool()}
}

// TestDialSetsTheUserTimeout: mọi kết nối ra ngoài có TCP_USER_TIMEOUT 30 giây (Đ3).
func TestDialSetsTheUserTimeout(t *testing.T) {
	t.Parallel()
	conn, err := outbound.NewDialer(allowAll{}).Dial(t.Context(), deafPeer(t))
	require.NoError(t, err)
	defer func() { _ = conn.NetConn().Close() }()
	raw, err := conn.NetConn().(*net.TCPConn).SyscallConn()
	require.NoError(t, err)
	var milliseconds int
	var failed error
	require.NoError(t, raw.Control(func(fd uintptr) {
		milliseconds, failed = unix.GetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_USER_TIMEOUT)
	}))
	require.NoError(t, failed)
	require.Equal(t, 30_000, milliseconds)
}

// TestAPeerThatStopsReadingFailsTheConnection: cửa sổ nhận bằng 0 quá hạn thì hệ điều hành
// cắt kết nối, trước xa hạn ghi của ứng dụng.
func TestAPeerThatStopsReadingFailsTheConnection(t *testing.T) {
	t.Parallel()
	dialer := outbound.NewDialer(allowAll{})
	dialer.UserTimeout = time.Second
	conn, err := dialer.Dial(t.Context(), deafPeer(t))
	require.NoError(t, err)
	defer func() { _ = conn.NetConn().Close() }()
	require.NoError(t, conn.SetWriteDeadline(time.Now().Add(20*time.Second)))
	started := time.Now()
	chunk := make([]byte, 64<<10)
	for err == nil {
		_, err = conn.Write(chunk)
	}
	require.ErrorIs(t, err, syscall.ETIMEDOUT)
	require.Less(t, time.Since(started), 10*time.Second)
}
