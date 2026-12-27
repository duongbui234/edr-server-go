package siem

import (
	"context"
	"crypto/tls"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
)

// TestCloseIsNotCleanWhileSentBytesAreUnacknowledged: SIEM đóng chiều gửi của nó (FIN) trong
// khi chưa nhận hết dữ liệu. FIN của nó một mình không phải bằng chứng là dòng đã tới.
func TestCloseIsNotCleanWhileSentBytesAreUnacknowledged(t *testing.T) {
	t.Parallel()
	ca := tlstest.NewCA(t, "CA thử")
	leaf := ca.Issue(t, "siem", []string{"localhost"})
	listen := net.ListenConfig{Control: func(_, _ string, raw syscall.RawConn) error {
		var failed error
		if err := raw.Control(func(fd uintptr) { // Bộ đệm nhận nhỏ: cửa sổ đầy ngay.
			failed = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 4096)
		}); err != nil {
			return err
		}
		return failed
	}}
	listener, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	halfClose := make(chan struct{})
	finished := make(chan struct{})
	served := make(chan struct{})
	go func() { // Bắt tay, không đọc gì, rồi đóng chiều gửi khi được bảo.
		defer close(served)
		raw, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = raw.Close() }()
		conn := tls.Server(raw, &tls.Config{Certificates: []tls.Certificate{leaf.TLS}, MinVersion: tls.VersionTLS12})
		if conn.HandshakeContext(context.Background()) != nil {
			return
		}
		<-halfClose
		_ = conn.CloseWrite()
		_ = raw.(*net.TCPConn).CloseWrite()
		<-finished
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		close(finished)
		<-served
	})

	dialer := &tls.Dialer{Config: &tls.Config{RootCAs: ca.Pool(), ServerName: "localhost", MinVersion: tls.VersionTLS12}}
	dialed, err := dialer.DialContext(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)
	conn := dialed.(*tls.Conn)
	t.Cleanup(func() { _ = conn.NetConn().Close() })
	require.NoError(t, conn.NetConn().(*net.TCPConn).SetWriteBuffer(256<<10))
	require.NoError(t, conn.SetWriteDeadline(time.Now().Add(5*time.Second)))
	_, err = conn.Write(make([]byte, 128<<10)) // Vừa bộ đệm gửi, không vừa cửa sổ nhận.
	require.NoError(t, err)

	time.AfterFunc(100*time.Millisecond, func() { close(halfClose) })
	err = closeClean(conn, time.Second)
	require.Error(t, err, "dữ liệu chưa được ACK thì không được coi là đóng sạch")
	require.Equal(t, contract.CodeConnectionLost, outbound.Code(err))
}
