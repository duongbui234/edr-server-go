package integration

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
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
// bao giờ trả lời TXT. RPC đầu tiên phải xong trong 2 giây.
func TestInternalClientsDoNotWaitForDNSServiceConfig(t *testing.T) {
	t.Parallel()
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

	// "dns://<máy chủ DNS>/<tên>:<cổng>": resolver DNS của gRPC hỏi đúng DNS
	// giả thay vì DNS của máy chạy test, giữ nguyên tên dịch vụ như Compose.
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	target := "dns://" + startDNSWithoutTXT(t, mtls.AgentManagement) + "/" + net.JoinHostPort(mtls.AgentManagement, port)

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

// startDNSWithoutTXT chạy DNS UDP trên 127.0.0.1 cho test trên. name là tên
// dịch vụ duy nhất có địa chỉ: A trả 127.0.0.1, AAAA trả rỗng như DNS nhúng
// của Docker với container không có IPv6. Tên khác (các biến thể theo danh
// sách search của máy chạy test) nhận NXDOMAIN ngay. Truy vấn TXT bị bỏ im,
// như khi resolver bên ngoài mất gói. Trả địa chỉ "host:port"; dừng khi test
// kết thúc.
func startDNSWithoutTXT(t *testing.T, name string) string {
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
			known := strings.EqualFold(question.Name.String(), name+".")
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
