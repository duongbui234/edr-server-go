package integrationservice_test

import (
	"context"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/health"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// Các bài của phiếu 05 (06.22 mục 4): từ chối sai chứng chỉ, và không nối vào mạng EDR
// hay máy chủ EDR. Luật địa chỉ từng ca nằm ở test của gói outbound; đây kiểm rằng biên
// gRPC và cả dịch vụ đang chạy thật sự dùng chúng.

// TestSendTestNamesEachCertificateProblem: CA lạ, sai tên máy và hết hạn cho ba lý do
// khác nhau, và không dòng nào tới SIEM.
func TestSendTestNamesEachCertificateProblem(t *testing.T) {
	t.Parallel()
	s := newSIEMLab(t)
	other := tlstest.NewCA(t, "CA khác")
	tests := []struct {
		name string       // Tên ca.
		leaf tlstest.Leaf // Chứng chỉ SIEM trình ra.
		code string       // Mã mong đợi.
	}{
		{"CA lạ", other.Issue(t, "siem", []string{"localhost"}), contract.CodeTLSUnknownCA},
		{"sai tên máy", s.ca.Issue(t, "siem", []string{"khac.lab"}), contract.CodeTLSHostnameMismatch},
		{"hết hạn", s.ca.Issue(t, "siem", []string{"localhost"}, tlstest.Expired()), contract.CodeTLSCertExpired},
	}
	var version uint64 // Các ca dùng chung một kho nên nối tiếp version.
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			receiver := tlstest.NewReceiver(t, serverTLS(tt.leaf), tlstest.CloseCleanly)
			version = s.save(s.config(version, receiver.Port))

			got := s.send()
			require.False(t, got.GetWritten())
			require.Equal(t, tt.code, got.GetErrorCode())
			require.Empty(t, receiver.Frames())
		})
	}
}

// onlyAddress mở riêng một địa chỉ loopback để đóng vai SIEM của tổ chức; địa chỉ khác
// theo đúng luật cố định.
type onlyAddress struct{ open netip.Addr }

// Check cho địa chỉ được mở, còn lại hỏi FixedPolicy.
func (p onlyAddress) Check(ip netip.Addr) error {
	if ip == p.open {
		return nil
	}
	return outbound.FixedPolicy{}.Check(ip)
}

// TestSendTestRechecksTheNameAfterItWasSaved: tên lưu lúc còn trỏ tới SIEM, sau đó đổi
// sang địa chỉ bị chặn. Bản thử kế tiếp không mở kết nối nào tới đó.
func TestSendTestRechecksTheNameAfterItWasSaved(t *testing.T) {
	t.Parallel()
	siem := netip.MustParseAddr("127.0.0.9")    // SIEM hợp lệ của bài.
	blocked := netip.MustParseAddr("127.0.0.1") // Địa chỉ dịch vụ luôn chặn.
	var answer atomic.Pointer[netip.Addr]       // DNS đang trả gì.
	answer.Store(&siem)
	s := newSIEMLab(t, func(options *integrationservice.ServerOptions) {
		options.Policy = onlyAddress{siem}
		options.Resolver = tlstest.NewResolver(func(string) []netip.Addr { return []netip.Addr{*answer.Load()} })
	})
	certificate := serverTLS(s.ca.Issue(t, "siem", []string{"siem.corp.test"}))
	good := tlstest.NewReceiverAt(t, netip.AddrPortFrom(siem, 0).String(), certificate, tlstest.CloseCleanly)
	// Cùng cổng ở địa chỉ bị chặn: kiểm trượt thì kết nối sẽ tới đây.
	trap := tlstest.NewReceiverAt(t, netip.AddrPortFrom(blocked, good.Port).String(), certificate, tlstest.CloseCleanly)
	request := s.config(0, good.Port)
	request.Host = "siem.corp.test"
	s.save(request)

	got := s.send()
	require.True(t, got.GetWritten(), got.GetErrorCode())

	answer.Store(&blocked)
	got = s.send()
	require.False(t, got.GetWritten())
	require.Equal(t, contract.CodeAddressBlocked, got.GetErrorCode())
	require.Zero(t, trap.Accepted(), "không kết nối nào được tới đích bị chặn")
}

// TestTheSenderRefusesANameThatMovedToABlockedAddressAfterItWasSaved: cùng tình huống như
// bài trên nhưng trên luồng gửi thật (spec Phase 5, "Ca bắt buộc"). Tên trỏ đúng SIEM lúc
// lưu; kết nối đứt, rồi lần nối lại phân giải ra loopback hay địa chỉ siêu dữ liệu của máy
// đám mây thì luồng gửi không mở kết nối nào tới đó, trang Tích hợp nói địa chỉ bị chặn, và
// bản tin chờ trên topic tới khi tên trỏ lại đúng.
func TestTheSenderRefusesANameThatMovedToABlockedAddressAfterItWasSaved(t *testing.T) {
	t.Parallel()
	good := netip.MustParseAddr("127.0.0.9") // SIEM hợp lệ của bài; mọi địa chỉ khác theo luật cố định.
	var answer atomic.Pointer[netip.Addr]    // DNS đang trả gì.
	answer.Store(&good)
	s := newSendLab(t, func(o *siem.LoopOptions) {
		o.Dialer = outbound.NewDialer(onlyAddress{good}) // Chính sách địa chỉ thật của luồng gửi.
		o.Dialer.Resolver = tlstest.NewResolver(func(string) []netip.Addr { return []netip.Addr{*answer.Load()} })
	})
	certificate := serverTLS(s.ca.Issue(t, "siem", []string{"siem.corp.test"}))
	receiver := tlstest.NewReceiver(t, certificate, tlstest.CloseCleanly)
	network := newProxyAt(t, netip.AddrPortFrom(good, 0).String(), receiver.Port) // "SIEM" ở địa chỉ hợp lệ.
	// Bẫy ở loopback, cùng cổng: kiểm trượt thì lần nối lại sẽ tới đây.
	trap := tlstest.NewReceiverAt(t, netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), network.Port).String(), certificate, tlstest.CloseCleanly)
	request := s.config(0, network.Port)
	request.Host, request.Enabled, request.MinSeverity = "siem.corp.test", true, 2
	s.save(request)
	first := s.publishFindings(t, 1)
	delivered(t, first, receiver)

	// refusals đếm số lần luồng gửi tự từ chối vì địa chỉ bị chặn.
	refusals := func() int {
		return count(t, s.metrics, "edr_integration_siem_connect_failures_total", "code="+contract.CodeAddressBlocked)
	}
	for _, blocked := range []string{"127.0.0.1", "169.254.169.254"} {
		address := netip.MustParseAddr(blocked)
		answer.Store(&address)
		before := refusals()
		network.setDown(true) // Đứt kết nối đang có: luồng phải nối lại, và lúc đó phân giải lại tên.
		// Hai lần từ chối: lần đầu có thể đã phân giải tên từ trước khi DNS đổi.
		eventually(t, func() bool { return refusals() >= before+2 }, "bị chặn: "+blocked)
		require.Equal(t, contract.CodeAddressBlocked, s.overview().GetLastErrorCode(), blocked)
	}
	missed := s.publishFindings(t, 3)
	require.Zero(t, trap.Accepted(), "không kết nối nào được tới đích bị chặn")
	require.Len(t, externalIDs(t, receiver.Frames()), 1, "trong lúc đó SIEM không nhận thêm gì")

	answer.Store(&good)
	network.setDown(false)
	delivered(t, append(first, missed...), receiver)
}

// runService chạy cả dịch vụ (integrationservice.Run) trên kho của l, với Redpanda trỏ
// vào loopback không ai nghe, cho edit sửa cấu hình, và trả lab gọi gRPC vào nó.
func runService(t *testing.T, l *lab, edit func(*integrationservice.Config)) *siemLab {
	t.Helper()
	dir, load := internalIdentities(t)
	identity := filepath.Join(dir, mtls.IntegrationService)
	cfg := integrationservice.Config{
		Base:             config.Base{ShutdownTimeout: 15 * time.Second},    // Hạn dừng như mặc định khi chạy thật.
		DatabaseURL:      dsnFor(l.database, "integration_service_runtime"), // Role runtime, đúng quyền của lab.
		KafkaBrokers:     []string{freeAddress(t)},                          // Không ai nghe ở đây.
		GRPCAddr:         freeAddress(t),                                    // Cổng gRPC nội bộ.
		InternalCAFile:   filepath.Join(identity, "ca.crt"),                 // CA nội bộ.
		InternalCertFile: filepath.Join(identity, "tls.crt"),                // Chứng chỉ server của dịch vụ.
		InternalKeyFile:  filepath.Join(identity, "tls.key"),                // Khoá riêng của chứng chỉ đó.
		SecretKeyDir:     l.keyDir,                                          // Đã có khoá "v1".
		SecretKeyVersion: "v1",                                              // Phiên bản mặc định.
		SyslogHostname:   "edr-server",                                      // Mặc định.
	}
	edit(&cfg)
	rt := &app.Runtime{Log: logger(t), Health: health.New(), Metrics: prometheus.NewRegistry()}
	ctx, cancel := context.WithCancel(context.Background()) // Không dùng t.Context(): nó bị huỷ trước Cleanup.
	done := make(chan error, 1)
	go func() { done <- integrationservice.Run(ctx, rt, cfg) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			require.NoError(t, err, "dịch vụ phải dừng êm")
		case <-time.After(waitLimit):
			t.Error("dịch vụ không dừng")
		}
	})
	conn, err := grpc.NewClient("passthrough:///"+cfg.GRPCAddr,
		grpc.WithTransportCredentials(credentials.NewTLS(load(mtls.APIGateway).ClientTLS(mtls.IntegrationService))),
		grpc.WithDefaultCallOptions(grpc.WaitForReady(true))) // Lời đầu chờ cổng gRPC mở.
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	ca := tlstest.NewCA(t, "Lab Org CA")
	return &siemLab{
		lab: l, t: t, client: integrationv1.NewIntegrationServiceClient(conn), ca: ca,
		server: ca.Issue(t, "siem", []string{"localhost"}),
		edr:    ca.Issue(t, "edr-client", nil),
	}
}

// saveAndSend trỏ cấu hình tới host:port rồi gửi bản thử, trả mã lỗi.
func (s *siemLab) saveAndSend(version *uint64, host string, port uint16) string {
	s.t.Helper()
	request := s.config(*version, port)
	request.Host = host
	*version = s.save(request)
	got := s.send()
	require.False(s.t, got.GetWritten())
	return got.GetErrorCode()
}

// TestRunningServiceRefusesItsOwnServer: dịch vụ thật chặn loopback, dải khai thêm và
// địa chỉ của Web Console, đọc đúng từ hai biến cấu hình.
func TestRunningServiceRefusesItsOwnServer(t *testing.T) {
	t.Parallel()
	s := runService(t, newLab(t), func(cfg *integrationservice.Config) {
		cfg.BlockedCIDRs = []string{"203.0.113.0/24"}  // Dải tài liệu, không có máy thật.
		cfg.ConsoleOrigin = "https://198.51.100.7:443" // Địa chỉ Console cũng là máy chủ EDR.
	})
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	var version uint64
	for _, host := range []string{"127.0.0.1", "203.0.113.5", "198.51.100.7"} {
		require.Equal(t, contract.CodeAddressBlocked, s.saveAndSend(&version, host, receiver.Port), host)
	}
	require.Zero(t, receiver.Accepted())
}

// TestRunningServiceConnectsNowhereUntilItKnowsItsNetwork: một host của PostgreSQL
// không nằm trong mạng nào của máy thì mọi kết nối ra ngoài bị từ chối, còn trang Tích
// hợp vẫn đọc và lưu được.
func TestRunningServiceConnectsNowhereUntilItKnowsItsNetwork(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	s := runService(t, l, func(cfg *integrationservice.Config) {
		// Host thứ hai của chuỗi kết nối: pgx nối được host đầu nên không chạm tới nó,
		// nhưng dịch vụ phải chặn cả mạng của nó mà không tìm ra mạng đó.
		address := pgAddress
		address.Host = net.JoinHostPort(address.Hostname(), address.Port()) + "," +
			net.JoinHostPort("203.0.113.7", strconv.Itoa(5432))
		address.Path = "/" + l.database
		address.User = url.UserPassword("integration_service_runtime", password)
		cfg.DatabaseURL = address.String()
	})
	receiver := tlstest.NewReceiver(t, serverTLS(s.server), tlstest.CloseCleanly)
	var version uint64
	for _, host := range []string{"127.0.0.1", "203.0.113.5"} {
		require.Equal(t, contract.CodePolicyUnready, s.saveAndSend(&version, host, receiver.Port), host)
	}
	require.Zero(t, receiver.Accepted())
	require.EqualValues(t, version, s.stored().GetVersion())
}
