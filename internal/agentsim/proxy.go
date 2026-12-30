package agentsim

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// dialGateway tạo kết nối gRPC cho Enroll và phiên. cfg chứa đích, CA, tên
// Gateway và proxy nếu có. cert là chứng chỉ Agent khi mở phiên, nil khi
// Enroll. Trả kết nối chưa mở; lỗi khi cấu hình proxy hay tuỳ chọn gRPC sai.
// Lỗi mạng, CONNECT và TLS xuất hiện ở RPC đầu.
func dialGateway(cfg Config, cert *tls.Certificate) (*grpc.ClientConn, error) {
	target := cfg.GatewayAddr
	opts := []grpc.DialOption{
		// TLS chạy tới Gateway sau khi đã có TCP hoặc đường hầm. Cùng bộ
		// kiểm tên, CA và chứng chỉ Agent cho cả hai đường.
		grpc.WithTransportCredentials(credentials.NewTLS(gatewayTLSConfig(cfg, cert))),
		// Chỉ đọc thiết lập proxy của Agent giả lập, giống client tải gói.
		grpc.WithNoProxy(),
		// Không tra service config qua DNS: với địa chỉ là tên (container
		// agent-sim nối "agent-gateway"), resolver DNS của gRPC tra thêm TXT
		// "_grpc_config.<tên>" và chờ nó trước khi dùng địa chỉ. DNS nhúng của
		// Docker chuyển truy vấn đó ra DNS của máy chủ; một gói mất làm lần
		// đăng ký hay mở phiên đầu chờ ít nhất 5 giây. Agent Gateway không công
		// bố service config (TestAgentSimulatorDoesNotWaitForDNSServiceConfig).
		grpc.WithDisableServiceConfig(),
	}
	// dial mở TCP tới Gateway; nil thì để gRPC tự mở.
	var dial func(context.Context, string) (net.Conn, error)
	if cfg.trial != nil {
		dial = func(ctx context.Context, addr string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "tcp", addr)
		}
	}
	if cfg.ProxyURL != "" {
		proxyAddr, err := httpProxyAddr(cfg.ProxyURL)
		if err != nil {
			return nil, err
		}
		// Proxy phân giải địa chỉ Gateway. passthrough giữ nguyên host:port
		// của đích cho CONNECT thay vì để resolver gRPC đổi host thành IP.
		target = "passthrough:///" + target
		dial = func(ctx context.Context, addr string) (net.Conn, error) { return dialHTTPConnect(ctx, proxyAddr, addr) }
	}
	if dial != nil {
		opts = append(opts, grpc.WithContextDialer(func(ctx context.Context, addr string) (net.Conn, error) {
			conn, err := dial(ctx, addr)
			if err == nil {
				// Tới được server mà không vào được phiên thì mới có thể là lỗi của bản đang chạy thử.
				cfg.trial.reached()
			}
			return conn, err
		}))
	}
	conn, err := grpc.NewClient(target, opts...)
	if err != nil {
		return nil, fmt.Errorf("tạo kết nối tới %s: %w", cfg.GatewayAddr, err)
	}
	return conn, nil
}

// httpProxyAddr lấy host:port từ raw, giá trị EDR_AGENT_SIM_PROXY_URL.
// Trả địa chỉ TCP (cổng 80 nếu bỏ trống); lỗi khi URL sai, không phải HTTP
// hoặc chứa thành phần ngoài địa chỉ. Lỗi không chép lại URL, kể cả khi URL
// chứa thông tin đăng nhập bị từ chối.
func httpProxyAddr(raw string) (string, error) {
	proxy, err := url.Parse(raw)
	if err != nil || proxy.Scheme != "http" || proxy.Hostname() == "" || proxy.User != nil ||
		(proxy.Path != "" && proxy.Path != "/") || proxy.ForceQuery || proxy.RawQuery != "" || proxy.Fragment != "" {
		return "", errors.New("EDR_AGENT_SIM_PROXY_URL cần URL http://host[:port] không chứa thông tin đăng nhập")
	}
	port := proxy.Port()
	if port == "" {
		port = "80"
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return "", errors.New("cổng trong EDR_AGENT_SIM_PROXY_URL không hợp lệ")
	}
	return net.JoinHostPort(proxy.Hostname(), port), nil
}

// dialHTTPConnect mở TCP tới proxyAddr (đã kiểm từ cấu hình), yêu cầu proxy
// nối tới target (host:port Gateway), và giao đường hầm cho bước TLS. ctx
// huỷ cả bước quay số lẫn lúc chờ proxy. Trả đường hầm khi nhận HTTP 200;
// lỗi TCP, lỗi phản hồi hoặc proxy từ chối đều đóng kết nối.
func dialHTTPConnect(ctx context.Context, proxyAddr, target string) (_ net.Conn, err error) {
	// Hạn riêng cho CONNECT để một proxy im lặng không giữ lần kết nối.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, fmt.Errorf("nối HTTP proxy: %w", err)
	}
	defer func() {
		if err != nil {
			_ = conn.Close()
		}
	}()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	req := &http.Request{
		// CONNECT dùng đích host:port ở request-line và ở header Host.
		Method: http.MethodConnect,
		URL:    &url.URL{Host: target},
	}
	if err := req.Write(conn); err != nil {
		return nil, fmt.Errorf("gửi HTTP CONNECT: %w", err)
	}
	// Giới hạn kích thước header trước khi giao socket cho TLS. Chỉ đọc
	// phản hồi CONNECT, phần sau trên socket thuộc về TLS.
	reader := bufio.NewReader(io.LimitReader(conn, 64<<10))
	//nolint:bodyclose // HTTP 200 bàn giao socket cho TLS. Các nhánh lỗi đóng socket.
	resp, err := http.ReadResponse(reader, req)
	if err != nil {
		return nil, errors.New("không đọc được phản hồi HTTP CONNECT hợp lệ")
	}
	if resp.StatusCode != http.StatusOK {
		// Chỉ dùng mã số; dòng trạng thái, header và nội dung đến từ proxy.
		return nil, fmt.Errorf("HTTP proxy từ chối CONNECT (HTTP %d)", resp.StatusCode)
	}
	// Gateway TLS chờ ClientHello. Có byte trong bộ đệm trước ClientHello
	// là phản hồi bất thường. Không đọc body vì từ đây là đường hầm.
	if reader.Buffered() != 0 {
		return nil, errors.New("HTTP proxy gửi dữ liệu trước khi Agent bắt tay TLS")
	}
	if !stop() {
		return nil, ctx.Err()
	}
	return conn, nil
}
