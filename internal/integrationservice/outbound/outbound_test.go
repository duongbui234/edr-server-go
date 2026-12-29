package outbound_test

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
)

// allowAll là chính sách của test: cho nối tới loopback, nơi bộ nhận thử đứng.
type allowAll struct{}

func (allowAll) Check(netip.Addr) error { return nil }

// serverTLS dựng cấu hình máy chủ của bộ nhận từ một chứng chỉ.
func serverTLS(leaf tlstest.Leaf) *tls.Config {
	return &tls.Config{Certificates: []tls.Certificate{leaf.TLS}, MinVersion: tls.VersionTLS12}
}

// dial nối tới bộ nhận bằng chính sách cho phép loopback và đóng kết nối ngay, trả
// mã lỗi của mục 4.3; rỗng khi nối được.
func dial(t *testing.T, target outbound.Target) string {
	t.Helper()
	conn, err := outbound.NewDialer(allowAll{}).Dial(t.Context(), target)
	if err != nil {
		return outbound.Code(err)
	}
	require.NoError(t, conn.Close())
	return ""
}

// TestDialChecksTheServerCertificate: mỗi kiểu chứng chỉ sai cho một mã riêng, và
// không có cách nào bỏ qua phép kiểm.
func TestDialChecksTheServerCertificate(t *testing.T) {
	t.Parallel()
	ca := tlstest.NewCA(t, "CA thử")
	other := tlstest.NewCA(t, "CA khác")
	tests := []struct {
		name string       // Tên ca.
		leaf tlstest.Leaf // Chứng chỉ máy chủ trình ra.
		host string       // Địa chỉ đã khai.
		want string       // Mã mong đợi; rỗng là nối được.
	}{
		{name: "đúng CA, đúng tên", leaf: ca.Issue(t, "siem", []string{"localhost"}), host: "localhost"},
		{name: "IP có trong SAN", leaf: ca.Issue(t, "siem", []string{"127.0.0.1"}), host: "127.0.0.1"},
		{name: "CA lạ", leaf: other.Issue(t, "siem", []string{"localhost"}), host: "localhost", want: contract.CodeTLSUnknownCA},
		{name: "sai tên máy", leaf: ca.Issue(t, "siem", []string{"siem.lab"}), host: "localhost", want: contract.CodeTLSHostnameMismatch},
		{name: "khai bằng IP mà chứng chỉ chỉ có tên", leaf: ca.Issue(t, "siem", []string{"localhost"}), host: "127.0.0.1", want: contract.CodeTLSHostnameMismatch},
		{name: "hết hạn", leaf: ca.Issue(t, "siem", []string{"localhost"}, tlstest.Expired()), host: "localhost", want: contract.CodeTLSCertExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			receiver := tlstest.NewReceiver(t, serverTLS(tt.leaf), tlstest.CloseCleanly)
			require.Equal(t, tt.want, dial(t, outbound.Target{Host: tt.host, Port: receiver.Port, RootCAs: ca.Pool()}))
		})
	}
}

// TestDialUsesSystemRootsWhenNoCAGiven: không nạp CA thì tin CA hệ thống, nên chứng
// chỉ của CA thử bị từ chối.
func TestDialUsesSystemRootsWhenNoCAGiven(t *testing.T) {
	t.Parallel()
	leaf := tlstest.NewCA(t, "CA thử").Issue(t, "siem", []string{"localhost"})
	receiver := tlstest.NewReceiver(t, serverTLS(leaf), tlstest.CloseCleanly)
	require.Equal(t, contract.CodeTLSUnknownCA, dial(t, outbound.Target{Host: "localhost", Port: receiver.Port}))
}

// TestDialClientCertificate: SIEM đòi chứng chỉ phía EDR thì thiếu và sai cho hai mã
// khác nhau, ở cả TLS 1.2 (từ chối trong lúc bắt tay) lẫn TLS 1.3 (từ chối sau đó).
func TestDialClientCertificate(t *testing.T) {
	t.Parallel()
	ca := tlstest.NewCA(t, "CA thử")
	stranger := tlstest.NewCA(t, "CA lạ")
	server := ca.Issue(t, "siem", []string{"localhost"})
	trusted := ca.Issue(t, "edr", nil)
	untrusted := stranger.Issue(t, "edr", nil)
	for _, version := range []uint16{tls.VersionTLS12, tls.VersionTLS13} {
		config := serverTLS(server)
		config.ClientAuth, config.ClientCAs = tls.RequireAndVerifyClientCert, ca.Pool()
		config.MinVersion, config.MaxVersion = version, version
		tests := []struct {
			name string           // Tên ca.
			cert *tls.Certificate // Chứng chỉ phía EDR đã nạp; nil là chưa nạp.
			want string           // Mã mong đợi.
		}{
			{name: "có chứng chỉ đúng", cert: &trusted.TLS},
			{name: "chưa nạp", want: contract.CodeTLSClientCertRequired},
			{name: "chứng chỉ máy chủ không nhận", cert: &untrusted.TLS, want: contract.CodeTLSClientCertRejected},
		}
		for _, tt := range tests {
			t.Run(tls.VersionName(version)+"/"+tt.name, func(t *testing.T) {
				t.Parallel()
				receiver := tlstest.NewReceiver(t, config, tlstest.CloseCleanly)
				got := dial(t, outbound.Target{Host: "localhost", Port: receiver.Port, RootCAs: ca.Pool(), ClientCert: tt.cert})
				require.Equal(t, tt.want, got)
			})
		}
	}
}

// TestDialRefusesTLSOlderThan12: RFC 5425 đòi TLS 1.2 trở lên.
func TestDialRefusesTLSOlderThan12(t *testing.T) {
	t.Parallel()
	ca := tlstest.NewCA(t, "CA thử")
	config := serverTLS(ca.Issue(t, "siem", []string{"localhost"}))
	config.MinVersion, config.MaxVersion = tls.VersionTLS10, tls.VersionTLS11 //nolint:gosec // Máy chủ thử cố ý dùng bản cũ để chứng minh phía gửi từ chối.
	receiver := tlstest.NewReceiver(t, config, tlstest.CloseCleanly)
	require.Equal(t, contract.CodeTLSHandshakeFailed, dial(t, outbound.Target{Host: "localhost", Port: receiver.Port, RootCAs: ca.Pool()}))
}

// TestDialReportsConnectionProblems: lỗi trước và sau bắt tay cho mã đúng loại.
func TestDialReportsConnectionProblems(t *testing.T) {
	t.Parallel()
	ca := tlstest.NewCA(t, "CA thử")
	leaf := ca.Issue(t, "siem", []string{"localhost"})

	t.Run("không phân giải được tên", func(t *testing.T) {
		t.Parallel()
		// Nhãn dài hơn 63 ký tự không phải tên miền hợp lệ, nên bộ phân giải trả lỗi mà
		// không hỏi máy chủ DNS nào: test không phụ thuộc mạng của máy đang chạy (có máy
		// trả địa chỉ cho cả tên không tồn tại).
		name := strings.Repeat("a", 64) + ".invalid"
		require.Equal(t, contract.CodeDNSFailed, dial(t, outbound.Target{Host: name, Port: 6514, RootCAs: ca.Pool()}))
	})
	t.Run("không ai nghe", func(t *testing.T) {
		t.Parallel()
		require.Equal(t, contract.CodeConnectFailed, dial(t, outbound.Target{Host: "127.0.0.1", Port: closedPort(t), RootCAs: ca.Pool()}))
	})
	t.Run("máy chủ không nói TLS", func(t *testing.T) {
		t.Parallel()
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		t.Cleanup(func() { _ = listener.Close() })
		go func() {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_, _ = io.WriteString(conn, "HTTP/1.1 400 Bad Request\r\n\r\n")
			_ = conn.Close()
		}()
		require.Equal(t, contract.CodeTLSHandshakeFailed, dial(t, outbound.Target{Host: "127.0.0.1", Port: portOf(t, listener), RootCAs: ca.Pool()}))
	})
	t.Run("đứt ngay sau bắt tay", func(t *testing.T) {
		t.Parallel()
		receiver := tlstest.NewReceiver(t, serverTLS(leaf), tlstest.DropAfterHandshake)
		require.Equal(t, contract.CodeConnectionLost, dial(t, outbound.Target{Host: "localhost", Port: receiver.Port, RootCAs: ca.Pool()}))
	})
	t.Run("người gọi đã huỷ", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err := outbound.NewDialer(allowAll{}).Dial(ctx, outbound.Target{Host: "127.0.0.1", Port: 6514})
		require.ErrorIs(t, err, context.Canceled)
		require.Equal(t, contract.CodeConnectFailed, outbound.Code(err))
	})
}

// TestFixedPolicyBlocksDangerousAddresses kiểm từng dải cố định của mục 4.2, gồm
// IPv4 lồng trong IPv6 và địa chỉ có vùng. IP nội bộ của tổ chức vẫn được.
func TestFixedPolicyBlocksDangerousAddresses(t *testing.T) {
	t.Parallel()
	blocked := []string{
		"0.0.0.0", "0.1.2.3", "127.0.0.1", "127.255.255.254", "169.254.169.254", "224.0.0.1", "239.255.255.250", "240.0.0.1", "255.255.255.255",
		"::", "::1", "fe80::1", "ff02::1", "fd00:ec2::254",
		"::ffff:127.0.0.1", "::ffff:169.254.169.254", "::127.0.0.1", "64:ff9b::7f00:1", "2002:7f00:1::", "2002:a9fe:a9fe::1",
		"fe80::1%eth0", "::1%lo", "::ffff:127.0.0.1%lo", "10.0.0.1%lo",
	}
	for _, text := range blocked {
		ip, err := netip.ParseAddr(text)
		if err != nil {
			continue // "10.0.0.1%lo" không phải địa chỉ: Control từ chối ở bước phân tích.
		}
		require.Error(t, outbound.FixedPolicy{}.Check(ip), text)
	}
	require.Error(t, outbound.FixedPolicy{}.Check(netip.Addr{}), "địa chỉ rỗng")
	for _, text := range []string{"10.0.0.5", "172.16.3.4", "192.168.1.10", "203.0.113.9", "fd12:3456::1", "2001:db8::5", "::ffff:10.0.0.5", "64:ff9b::a00:5"} {
		require.NoError(t, outbound.FixedPolicy{}.Check(netip.MustParseAddr(text)), text)
	}
}

// TestDialNeverReachesABlockedAddress xem ở phía đích: bộ nhận trên loopback không
// thấy kết nối nào, dù khai bằng IP, bằng tên, hay bằng IPv4 lồng trong IPv6.
func TestDialNeverReachesABlockedAddress(t *testing.T) {
	t.Parallel()
	ca := tlstest.NewCA(t, "CA thử")
	receiver := tlstest.NewReceiver(t, serverTLS(ca.Issue(t, "siem", []string{"localhost"})), tlstest.CloseCleanly)
	for _, host := range []string{"127.0.0.1", "localhost", "::ffff:127.0.0.1"} {
		_, err := outbound.NewDialer(outbound.FixedPolicy{}).Dial(t.Context(), outbound.Target{Host: host, Port: receiver.Port, RootCAs: ca.Pool()})
		require.Equal(t, contract.CodeAddressBlocked, outbound.Code(err), host)
	}
	require.Zero(t, receiver.Accepted())
}

// TestDialRefusesZonedAddresses: địa chỉ có vùng ("::1%lo") lách được phép so dải nên
// Dialer tự từ chối lúc nối, dù chính sách có cho mọi địa chỉ (06.22 mục 4.2). Xem ở
// phía đích: bộ nhận không thấy kết nối nào.
func TestDialRefusesZonedAddresses(t *testing.T) {
	t.Parallel()
	ca := tlstest.NewCA(t, "CA thử")
	config := serverTLS(ca.Issue(t, "siem", []string{"localhost"}))
	for _, tt := range []struct {
		name   string // Tên ca.
		listen string // Nơi bộ nhận đứng.
		host   string // Địa chỉ đã khai, kèm vùng.
	}{
		{name: "loopback IPv6", listen: "[::1]:0", host: "::1%lo"},
		{name: "IPv4 lồng trong IPv6", listen: "127.0.0.1:0", host: "::ffff:127.0.0.1%lo"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			receiver := tlstest.NewReceiverAt(t, tt.listen, config, tlstest.CloseCleanly)
			_, err := outbound.NewDialer(allowAll{}).Dial(t.Context(), outbound.Target{Host: tt.host, Port: receiver.Port, RootCAs: ca.Pool()})
			require.Equal(t, contract.CodeAddressBlocked, outbound.Code(err), "%v", err)
			require.Zero(t, receiver.Accepted())
		})
	}
}

// unready là chính sách chưa nhận ra mạng quanh nó, như EDRPolicy lúc kho chưa phân giải được.
type unready struct{}

func (unready) Check(netip.Addr) error {
	return &outbound.Error{Code: contract.CodePolicyUnready, Err: io.ErrNoProgress}
}

// TestBlockedOnlyWhenNothingCouldBeReached: lúc lưu chỉ từ chối khi chắc chắn không nối được,
// còn tên chưa phân giải được hay chính sách chưa sẵn sàng thì để lần nối quyết.
func TestBlockedOnlyWhenNothingCouldBeReached(t *testing.T) {
	t.Parallel()
	dialer := outbound.NewDialer(outbound.FixedPolicy{})
	dialer.Resolver = tlstest.NewResolver(func(name string) []netip.Addr {
		return map[string][]netip.Addr{
			"chan.example":     {netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("::1")},
			"mot-phan.example": {netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("10.0.0.1")},
			"tot.example":      {netip.MustParseAddr("10.0.0.1")},
		}[name]
	})
	for host, want := range map[string]bool{
		"127.0.0.1": true, "169.254.169.254": true, "::1": true, "chan.example": true,
		"10.1.2.3": false, "mot-phan.example": false, "tot.example": false, "khong-co.example": false,
	} {
		require.Equal(t, want, dialer.Blocked(t.Context(), host), host)
	}
	require.False(t, outbound.NewDialer(unready{}).Blocked(t.Context(), "127.0.0.1"))
}

// portOf trả cổng của listener.
func portOf(t *testing.T, listener net.Listener) uint16 {
	t.Helper()
	_, text, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.ParseUint(text, 10, 16)
	require.NoError(t, err)
	return uint16(port)
}

// closedPort trả một cổng loopback không ai nghe.
func closedPort(t *testing.T) uint16 {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := portOf(t, listener)
	require.NoError(t, listener.Close())
	return port
}
