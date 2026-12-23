package mtls

import (
	"fmt"
	"net"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials"
)

// internalConnectParams là cách client gRPC nội bộ nối lại khi mất dịch vụ
// đích. Mặc định của gRPC tăng khoảng chờ tới 120 s: dịch vụ đã lên lại mà
// bên gọi còn chờ tới 2 phút mới thử, trong lúc đó Console trả 503 hay agent
// không mở được phiên. Mỗi bên gọi chỉ nối một dịch vụ đích, nên thử dày hơn
// (tối đa khoảng 2 s một lần) không gây tải đáng kể.
var internalConnectParams = grpc.ConnectParams{
	Backoff: backoff.Config{
		// BaseDelay: chờ trước lần thử lại đầu tiên.
		BaseDelay: 500 * time.Millisecond,
		// Multiplier: mỗi lần thất bại tiếp, khoảng chờ nhân lên.
		Multiplier: 1.6,
		// Jitter: lệch ngẫu nhiên ±20 %, để nhiều bên gọi không thử cùng một
		// lúc khi dịch vụ đích vừa lên.
		Jitter: 0.2,
		// MaxDelay: trần khoảng chờ (trước jitter); quyết định bên gọi phục
		// vụ lại chậm nhất bao lâu sau khi dịch vụ đích lên.
		MaxDelay: 2 * time.Second,
	},
	// MinConnectTimeout: hạn cho một lần nối; dịch vụ đích treo lúc bắt tay
	// thì bỏ lần đó và thử lại theo backoff.
	MinConnectTimeout: 5 * time.Second,
}

// Dial tạo client gRPC nội bộ mTLS từ danh tính id tới dịch vụ peer, dùng
// chung cho mọi bên gọi nội bộ (API Gateway, Agent Gateway, Detection engine). Không nối ngay:
// dịch vụ đích chưa lên thì bên gọi vẫn khởi động, lời gọi đầu tiên mới nối.
//
// Tham số:
//   - addr: "host:port" của dịch vụ đích từ biến môi trường *_ADDR, thường là
//     tên dịch vụ Compose (agent-management:8080).
//   - peer: tên SAN phải có trong chứng chỉ của dịch vụ đích (AgentManagement,
//     IdentityAccess, EventSearch), kiểm cả khi addr là IP.
//   - opts: tuỳ chọn riêng của bên gọi, như interceptor đặt hạn mỗi RPC.
//
// Target là "passthrough:///" + addr: gRPC không dùng resolver DNS của nó mà
// đưa nguyên addr cho net.Dialer, nên mỗi lần nối tra tên lại qua DNS của hệ
// thống. Resolver DNS của gRPC có hai vấn đề trên Compose:
//   - Tra thêm bản ghi TXT "_grpc_config.<tên>" trước khi dùng địa chỉ. DNS
//     nhúng của Docker chuyển truy vấn đó ra DNS bên ngoài; một gói mất làm
//     lời gọi đầu chờ 5 giây (TestInternalClientsDoNotWaitForDNSServiceConfig).
//   - DNS nhúng của Docker trả NXDOMAIN cho container đang dừng. Resolver nhận
//     0 địa chỉ, client chuyển TRANSIENT_FAILURE và chỉ tra lại theo backoff
//     mũ riêng của resolver (tới 120 s), bỏ qua internalConnectParams. Lab
//     ngày 20/12/2026 đo được API Gateway trả 503 thêm 10–25 giây sau khi
//     Agent Management và Event Search đã lên lại
//     (TestInternalClientsRecoverWhenServiceNameReturns).
//
// Với passthrough, lần nối thất bại vì tên chưa có hay cổng chưa mở đều theo
// internalConnectParams. Mỗi dịch vụ đích chỉ có một bản chạy và client dùng
// pick_first, nên không mất cân bằng tải nào so với resolver DNS.
//
// Trả lỗi khi addr không có dạng "host:port" (để trống, thiếu cổng, đã mang
// scheme), để cấu hình sai dừng service lúc khởi động thay vì lỗi ở lời gọi
// đầu tiên.
func (id *Identity) Dial(addr, peer string, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
	host, port, err := net.SplitHostPort(addr)
	// "/" chỉ có khi addr mang scheme hay đường dẫn (dns:///…), không bao giờ
	// có trong host:port.
	if err != nil || host == "" || port == "" || strings.Contains(addr, "/") {
		return nil, fmt.Errorf("địa chỉ gRPC nội bộ %q phải có dạng host:port", addr)
	}
	base := []grpc.DialOption{
		// mTLS: trình danh tính của id, chỉ tin Internal CA, kiểm SAN peer.
		grpc.WithTransportCredentials(credentials.NewTLS(id.ClientTLS(peer))),
		// Nối lại sau tối đa khoảng 2 s khi mất dịch vụ đích.
		grpc.WithConnectParams(internalConnectParams),
	}
	return grpc.NewClient("passthrough:///"+addr, append(base, opts...)...)
}
