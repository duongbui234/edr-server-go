package integration

import (
	"context"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/resolver/dns"

	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestInternalClientsDoNotWaitForDNSServiceConfig kiểm lời gọi gRPC nội bộ
// đầu tiên (API Gateway và Agent Gateway gọi Agent Management) không phụ
// thuộc DNS bên ngoài. Resolver DNS của gRPC mặc định tra thêm bản ghi TXT
// "_grpc_config.<tên>" trước khi dùng địa chỉ. DNS nhúng của Docker không có
// bản ghi đó nên chuyển ra resolver của máy chủ; một gói bị mất ở đó làm
// resolver Go chờ 5 giây, bằng hạn RPC của API Gateway, nên trang Máy báo
// "Chưa thể kết nối" (make check ngày 20/12/2026, lab-upgrade bước 12).
//
// DNS giả trong test trả lời ngay bản ghi A của agent-management nhưng không
// bao giờ trả lời TXT. RPC đầu tiên phải xong trong 2 giây. Client nhận đúng
// "tên:cổng" như cấu hình Compose và tra tên qua resolver của tiến trình
// (useTestDNS), như trong container. Test chạy tuần tự vì đổi DNS của cả
// tiến trình test.
func TestInternalClientsDoNotWaitForDNSServiceConfig(t *testing.T) {
	// Danh tính mTLS nội bộ cấp như job internal-ca-init của Compose.
	identities := t.TempDir()
	if err := agentmanagement.ProvisionInternalCA(t.TempDir(), identities, time.Now()); err != nil {
		t.Fatal(err)
	}
	// Agent Management giả: chỉ có dịch vụ health chuẩn, nhận đúng hai bên gọi.
	server := loadInternalIdentity(t, identities, mtls.AgentManagement)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	rpc := grpc.NewServer(grpc.Creds(credentials.NewTLS(server.ServerTLS(mtls.AgentGateway, mtls.APIGateway))))
	healthv1.RegisterHealthServer(rpc, health.NewServer())
	go func() { _ = rpc.Serve(listener) }()
	t.Cleanup(rpc.Stop)

	// Tên dịch vụ như Compose; mọi lượt tra tên của tiến trình hỏi DNS giả.
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	useTestDNS(t, startDNSWithoutTXT(t, mtls.AgentManagement))
	target := net.JoinHostPort(mtls.AgentManagement, port)

	for _, tc := range []struct {
		name string
		dial func() (*grpc.ClientConn, error)
	}{
		{"API Gateway", func() (*grpc.ClientConn, error) {
			// Hạn 5 giây như mặc định EDR_API_GATEWAY_AGENT_MANAGEMENT_TIMEOUT;
			// test tự đặt hạn ngắn hơn cho lời gọi.
			return apigateway.DialAgentManagement(target, loadInternalIdentity(t, identities, mtls.APIGateway), 5*time.Second)
		}},
		{"Agent Gateway", func() (*grpc.ClientConn, error) {
			return agentgateway.DialAgentManagement(target, loadInternalIdentity(t, identities, mtls.AgentGateway))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, err := tc.dial()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if _, err := healthv1.NewHealthClient(conn).Check(ctx, &healthv1.HealthCheckRequest{}); err != nil {
				t.Fatalf("RPC đầu tiên phải xong trong 2 giây dù DNS không trả lời TXT: %v", err)
			}
		})
	}
}

// TestAgentSimulatorDoesNotWaitForDNSServiceConfig kiểm Agent giả lập cũng
// không chờ bản ghi TXT "_grpc_config.<tên>" khi nối Agent Gateway bằng tên
// dịch vụ, như container agent-sim của lab nối "agent-gateway" qua DNS nhúng
// của Docker (lượt sửa cuối Phase 2 mục 13; cùng nguyên nhân với test trên).
// Lab không được phụ thuộc DNS bên ngoài: một gói mất làm lần đăng ký hay mở
// phiên đầu tiên chờ ít nhất 5 giây.
//
// DNS giả trả lời ngay bản ghi A của "agent-gateway" (127.0.0.1, nơi lab
// test nghe) và bỏ im truy vấn TXT. Đăng ký (Enroll qua gRPC, gồm cả lời gọi
// Agent Management của Gateway) phải xong trong 4 giây: đủ rộng cho máy tải
// nặng, vẫn ngắn hơn một lần chờ hết hạn tra DNS 5 giây.
func TestAgentSimulatorDoesNotWaitForDNSServiceConfig(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	_, port, err := net.SplitHostPort(l.gatewayAddr)
	if err != nil {
		t.Fatal(err)
	}
	cfg := l.simConfig(l.createToken(t, 1))
	// Tên dịch vụ như Compose; TLS vẫn kiểm tên trong chứng chỉ qua ServerName.
	cfg.GatewayAddr = "dns://" + startDNSWithoutTXT(t, "agent-gateway") + "/" + net.JoinHostPort("agent-gateway", port)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	if _, _, err := agentsim.EnsureEnrolled(ctx, cfg, openState(t)); err != nil {
		t.Fatalf("đăng ký phải xong trong 4 giây dù DNS không trả lời TXT: %v", err)
	}
}

// startDNSWithoutTXT là startFakeDNS với tên name luôn có địa chỉ.
func startDNSWithoutTXT(t *testing.T, name string) string {
	t.Helper()
	return startFakeDNS(t, name, nil)
}

// startFakeDNS chạy DNS UDP trên 127.0.0.1 cho các test trong tệp này.
//
// Tham số:
//   - name:    tên dịch vụ duy nhất có địa chỉ: A trả 127.0.0.1, AAAA trả
//     rỗng như DNS nhúng của Docker với container không có IPv6.
//   - present: nil thì name luôn có địa chỉ; khác nil thì name chỉ có địa
//     chỉ khi present đúng, còn lại nhận NXDOMAIN như DNS nhúng của Docker
//     khi container của dịch vụ đang dừng.
//
// Tên khác (các biến thể theo danh sách search của máy chạy test) nhận
// NXDOMAIN ngay. Truy vấn TXT bị bỏ im, như khi resolver bên ngoài mất gói.
// Trả địa chỉ "host:port"; dừng khi test kết thúc.
func startFakeDNS(t *testing.T, name string, present *atomic.Bool) string {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		// 512 byte là cỡ gói DNS UDP cơ bản; resolver Go gửi truy vấn nhỏ hơn.
		packet := make([]byte, 512)
		for {
			n, from, err := conn.ReadFrom(packet)
			if err != nil {
				return // Socket đã đóng khi test xong.
			}
			var parser dnsmessage.Parser
			header, err := parser.Start(packet[:n])
			if err != nil {
				continue
			}
			question, err := parser.Question()
			if err != nil || question.Type == dnsmessage.TypeTXT {
				continue // Không trả lời: resolver phải tự chờ hết hạn.
			}
			// known: tên được hỏi là name và dịch vụ đang "chạy".
			known := strings.EqualFold(question.Name.String(), name+".") && (present == nil || present.Load())
			reply := dnsmessage.Header{ID: header.ID, Response: true, Authoritative: true, RCode: dnsmessage.RCodeSuccess}
			if !known {
				reply.RCode = dnsmessage.RCodeNameError
			}
			builder := dnsmessage.NewBuilder(nil, reply)
			if err := builder.StartQuestions(); err != nil {
				continue
			}
			if err := builder.Question(question); err != nil {
				continue
			}
			if err := builder.StartAnswers(); err != nil {
				continue
			}
			if known && question.Type == dnsmessage.TypeA {
				resource := dnsmessage.ResourceHeader{Name: question.Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 60}
				if err := builder.AResource(resource, dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}}); err != nil {
					continue
				}
			}
			answer, err := builder.Finish()
			if err != nil {
				continue
			}
			_, _ = conn.WriteTo(answer, from)
		}
	}()
	return conn.LocalAddr().String()
}

// testDNSServer là địa chỉ DNS giả mà resolver của tiến trình test đang hỏi;
// nil thì hỏi DNS của máy như bình thường. Đặt qua useTestDNS.
var testDNSServer atomic.Pointer[string]

// installTestDNS chạy một lần trong TestMain, trước khi có goroutine nào của
// test, để các test dưới đổi DNS của cả tiến trình mà không ghi biến toàn cục
// giữa lúc goroutine khác đọc (bộ phát hiện race sẽ báo):
//   - net.DefaultResolver: resolver thuần Go, hỏi testDNSServer khi test đặt
//     nó, còn lại hỏi máy chủ DNS của máy chạy test. Client gRPC nội bộ tra
//     tên dịch vụ qua resolver này, như trong container.
//   - Khoảng tối thiểu giữa hai lượt tra lại của resolver DNS gRPC (mặc định
//     30 giây) về 0. Trong lab Compose, lượt tra tên đầu tiên đã cách xa lúc
//     dịch vụ dừng, nên lượt tra lại khi mất kết nối chạy ngay; test chỉ vài
//     giây nên cần bỏ trần này để giống lab.
func installTestDNS() {
	net.DefaultResolver = &net.Resolver{
		// PreferGo: chỉ resolver thuần Go mới gọi Dial bên dưới; resolver cgo
		// của hệ điều hành bỏ qua nó.
		PreferGo: true,
		// Dial: kết nối tới máy chủ DNS cho mỗi truy vấn; address là máy chủ
		// đọc từ /etc/resolv.conf.
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			if server := testDNSServer.Load(); server != nil {
				network, address = "udp", *server // DNS giả chỉ nghe UDP.
			}
			var d net.Dialer
			return d.DialContext(ctx, network, address)
		},
	}
	dns.SetMinResolutionInterval(0)
}

// useTestDNS cho mọi lượt tra tên của tiến trình hỏi DNS giả server (địa chỉ
// "host:port" từ startFakeDNS) tới khi test t kết thúc. Test gọi hàm này phải
// chạy tuần tự: test song song khác sẽ tra tên qua cùng DNS giả.
func useTestDNS(t *testing.T, server string) {
	t.Helper()
	testDNSServer.Store(&server)
	t.Cleanup(func() { testDNSServer.Store(nil) })
}

// internalServiceOutage là thời gian Agent Management vắng mặt trong test
// dưới. Khi tên dịch vụ biến mất, resolver DNS gRPC tra lại theo backoff mũ
// (1 s nhân 1,6 mỗi lần, lệch ±20 %): lần thứ sáu quanh giây 26, lần thứ bảy
// quanh giây 43. 33 giây đặt lúc dịch vụ trở lại giữa hai lần đó, đủ xa cả
// khi lệch, nên client còn theo resolver đó chưa nối lại được trong hạn
// internalServiceRecovery.
const internalServiceOutage = 33 * time.Second

// internalServiceRecovery là hạn từ lúc Agent Management trở lại tới khi
// client nội bộ gọi được: backoff nối lại tối đa 2 s cộng jitter 20 %, cộng
// thời gian bắt tay TLS trên máy tải nặng.
const internalServiceRecovery = 5 * time.Second

// TestInternalClientsRecoverWhenServiceNameReturns kiểm client gRPC nội bộ
// của API Gateway và Agent Gateway gọi lại được Agent Management trong vài
// giây sau khi nó trở lại, kể cả khi tên dịch vụ đã biến khỏi DNS lúc nó
// dừng. DNS nhúng của Docker trả NXDOMAIN cho container đang dừng; resolver
// DNS của gRPC khi đó nhận 0 địa chỉ, client chuyển TRANSIENT_FAILURE và chỉ
// tra lại theo backoff mũ của resolver (tới 120 s), không theo ConnectParams.
// make check ngày 20/12/2026: sau bước khôi phục của lab-events (Agent
// Management dừng 19 s), API Gateway trả 503 thêm 10–25 giây sau khi mọi
// service báo sẵn sàng.
//
// Test chạy tuần tự vì đổi DNS của cả tiến trình (useTestDNS).
func TestInternalClientsRecoverWhenServiceNameReturns(t *testing.T) {
	// Danh tính mTLS nội bộ cấp như job internal-ca-init của Compose.
	identities := t.TempDir()
	if err := agentmanagement.ProvisionInternalCA(t.TempDir(), identities, time.Now()); err != nil {
		t.Fatal(err)
	}
	// Agent Management giả: chỉ có dịch vụ health chuẩn, nhận đúng hai bên gọi.
	server := loadInternalIdentity(t, identities, mtls.AgentManagement)
	creds := grpc.Creds(credentials.NewTLS(server.ServerTLS(mtls.AgentGateway, mtls.APIGateway)))
	// serve chạy Agent Management giả trên listener l, như container khởi động.
	serve := func(l net.Listener) *grpc.Server {
		rpc := grpc.NewServer(creds)
		healthv1.RegisterHealthServer(rpc, health.NewServer())
		go func() { _ = rpc.Serve(l) }()
		return rpc
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String() // Container trở lại trên cùng cổng.
	rpc := serve(listener)
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	// present: tên agent-management có trong DNS giả khi dịch vụ đang chạy.
	var present atomic.Bool
	present.Store(true)
	useTestDNS(t, startFakeDNS(t, mtls.AgentManagement, &present))
	target := net.JoinHostPort(mtls.AgentManagement, port) // Như EDR_*_AGENT_MANAGEMENT_ADDR.

	apiConn, err := apigateway.DialAgentManagement(target, loadInternalIdentity(t, identities, mtls.APIGateway), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = apiConn.Close() }()
	gatewayConn, err := agentgateway.DialAgentManagement(target, loadInternalIdentity(t, identities, mtls.AgentGateway))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gatewayConn.Close() }()
	clients := map[string]*grpc.ClientConn{"API Gateway": apiConn, "Agent Gateway": gatewayConn}
	// check gọi health của Agent Management qua conn với hạn d.
	check := func(conn *grpc.ClientConn, d time.Duration) error {
		ctx, cancel := context.WithTimeout(context.Background(), d)
		defer cancel()
		_, err := healthv1.NewHealthClient(conn).Check(ctx, &healthv1.HealthCheckRequest{})
		return err
	}
	for name, conn := range clients {
		if err := check(conn, 2*time.Second); err != nil {
			t.Fatalf("%s: lời gọi đầu tiên lỗi: %v", name, err)
		}
	}

	// Container dừng: tên biến khỏi DNS rồi tiến trình đóng kết nối.
	present.Store(false)
	rpc.Stop()
	// Trong lúc vắng mặt, Console và Agent vẫn gọi đều (mỗi khoảng 1 giây).
	for end := time.Now().Add(internalServiceOutage); time.Now().Before(end); {
		for _, conn := range clients {
			_ = check(conn, 500*time.Millisecond)
		}
		time.Sleep(500 * time.Millisecond)
	}

	// Container trở lại trên cùng địa chỉ, tên có lại trong DNS.
	listener, err = net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("mở lại cổng Agent Management: %v", err)
	}
	rpc = serve(listener)
	defer rpc.Stop()
	present.Store(true)
	back := time.Now()
	for name, conn := range clients {
		for {
			err := check(conn, time.Second)
			if err == nil {
				t.Logf("%s gọi lại được sau %s", name, time.Since(back).Round(100*time.Millisecond))
				break
			}
			if time.Since(back) > internalServiceRecovery {
				t.Fatalf("%s: Agent Management đã trở lại %s mà vẫn chưa gọi được: %v",
					name, time.Since(back).Round(100*time.Millisecond), err)
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
}
