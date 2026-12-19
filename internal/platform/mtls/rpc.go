package mtls

import (
	"context"
	"crypto/x509"
	"slices"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// RPCPolicy gắn tên đầy đủ của RPC với các SAN được phép. RPC thiếu trong
// bảng bị từ chối, kể cả khi bên gọi đã bắt tay mTLS thành công.
type RPCPolicy map[string][]string

// Unary trả interceptor cho RPC một yêu cầu và một phản hồi. Handler chỉ
// chạy sau khi danh tính mTLS được phép, nếu sai thì trả lỗi gRPC.
func (p RPCPolicy) Unary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if err := p.authorize(ctx, info.FullMethod); err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

// Stream trả interceptor cho RPC dạng stream. Từ chối trước khi vào handler
// nếu danh tính không được phép mở stream của RPC này.
func (p RPCPolicy) Stream() grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if err := p.authorize(stream.Context(), info.FullMethod); err != nil {
			return err
		}
		return handler(srv, stream)
	}
}

// authorize đọc danh tính do gRPC đưa vào ctx từ TLS đã xác minh, rồi kiểm
// SAN có quyền gọi method. Thiếu danh tính trả Unauthenticated, sai quyền
// trả PermissionDenied. Metadata và nội dung yêu cầu không tham gia kiểm.
func (p RPCPolicy) authorize(ctx context.Context, method string) error {
	from, ok := peer.FromContext(ctx)
	if !ok {
		return status.Error(codes.Unauthenticated, "thiếu kết nối mTLS nội bộ")
	}
	tlsInfo, ok := from.AuthInfo.(credentials.TLSInfo)
	if !ok {
		return status.Error(codes.Unauthenticated, "thiếu kết nối mTLS nội bộ")
	}
	name := peerName(tlsInfo.State, x509.ExtKeyUsageClientAuth)
	if name == "" {
		return status.Error(codes.Unauthenticated, "thiếu danh tính mTLS đã xác minh")
	}
	if !slices.Contains(p[method], name) {
		return status.Error(codes.PermissionDenied, "dịch vụ không có quyền gọi RPC này")
	}
	return nil
}
