package apigateway

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"google.golang.org/grpc"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// Name là tên service trong log, Compose và SAN của chứng chỉ mTLS nội bộ.
const Name = mtls.APIGateway

// Config là cấu hình của API Gateway: phần chung cộng biến riêng.
type Config struct {
	config.Base
	// ListenAddr là địa chỉ HTTPS phục vụ Web Console và /api/v1. Compose
	// công bố cổng này ra máy chủ ở 443.
	ListenAddr string `env:"EDR_API_GATEWAY_LISTEN_ADDR" envDefault:":8443"`
	// TLSCertFile/TLSKeyFile là chứng chỉ HTTPS mà trình duyệt thấy. Lab dùng
	// chứng chỉ tự ký do lệnh "tls init" tạo.
	TLSCertFile string `env:"EDR_API_GATEWAY_TLS_CERT_FILE,required"`
	TLSKeyFile  string `env:"EDR_API_GATEWAY_TLS_KEY_FILE,required"`
	// Origin là địa chỉ HTTPS người dùng gõ vào trình duyệt, so với header
	// Origin của mọi thao tác ghi. Sai thì đăng nhập luôn bị từ chối.
	Origin string `env:"EDR_API_GATEWAY_ORIGIN,required"`
	// ConsoleDir chứa bản build tĩnh của Web Console (index.html, assets/).
	ConsoleDir string `env:"EDR_API_GATEWAY_CONSOLE_DIR" envDefault:"/srv/edr/console"`
	// IdentityAccessAddr là host:port gRPC mTLS của Identity & Access.
	IdentityAccessAddr string `env:"EDR_API_GATEWAY_IDENTITY_ACCESS_ADDR,required"`
	// IdentityAccessTimeout là hạn chờ mỗi RPC tới Identity & Access; quá hạn trả 503.
	IdentityAccessTimeout time.Duration `env:"EDR_API_GATEWAY_IDENTITY_ACCESS_TIMEOUT" envDefault:"5s"`
	// AgentManagementAddr là host:port gRPC nội bộ phục vụ nhóm Máy và token.
	AgentManagementAddr string `env:"EDR_API_GATEWAY_AGENT_MANAGEMENT_ADDR,required"`
	// AgentManagementTimeout là hạn từng RPC quản trị; hết hạn trả 503.
	AgentManagementTimeout time.Duration `env:"EDR_API_GATEWAY_AGENT_MANAGEMENT_TIMEOUT" envDefault:"5s"`
	// EventSearchAddr là địa chỉ mTLS của Event Search, rỗng khi chỉ chạy Phase 1.
	EventSearchAddr string `env:"EDR_API_GATEWAY_EVENT_SEARCH_ADDR"`
	// AlertManagementAddr là địa chỉ mTLS của Alert Management. Rỗng thì các tuyến
	// cảnh báo trả 503, để nâng cấp API Gateway trước cũng không hỏng phần khác.
	AlertManagementAddr string `env:"EDR_API_GATEWAY_ALERT_MANAGEMENT_ADDR"`
	// DetectionEngineAddr là địa chỉ mTLS của Detection engine. Rỗng thì các tuyến
	// luật trả 503, để nâng cấp API Gateway trước cũng không hỏng phần khác.
	DetectionEngineAddr string `env:"EDR_API_GATEWAY_DETECTION_ENGINE_ADDR"`
	// IntegrationServiceAddr là địa chỉ mTLS của Integration Service. Rỗng thì các
	// tuyến tích hợp trả 503, để nâng cấp API Gateway trước cũng không hỏng phần khác.
	IntegrationServiceAddr string `env:"EDR_API_GATEWAY_INTEGRATION_SERVICE_ADDR"`
	// UpdateServiceAddr là địa chỉ mTLS của Update Service. Rỗng thì tuyến Gói cập nhật
	// trả 503, để nâng cấp API Gateway trước cũng không hỏng phần khác.
	UpdateServiceAddr string `env:"EDR_API_GATEWAY_UPDATE_SERVICE_ADDR"`
	// InternalTLS* là danh tính client mTLS do Internal CA cấp cho API Gateway.
	InternalTLSCAFile   string `env:"EDR_API_GATEWAY_INTERNAL_TLS_CA_FILE,required"`
	InternalTLSCertFile string `env:"EDR_API_GATEWAY_INTERNAL_TLS_CERT_FILE,required"`
	InternalTLSKeyFile  string `env:"EDR_API_GATEWAY_INTERNAL_TLS_KEY_FILE,required"`
}

// DialIdentityAccess tạo kết nối gRPC tới addr, xác minh SAN identity-access
// bằng Internal CA và trình chứng chỉ client của API Gateway. Không kết nối
// ngay; lỗi chỉ khi cấu hình client sai.
func DialIdentityAccess(addr string, id *mtls.Identity, timeout time.Duration) (*grpc.ClientConn, error) {
	return dialInternal(addr, id, mtls.IdentityAccess, timeout)
}

// DialAgentManagement tạo kết nối đến addr với danh tính API Gateway, xác
// minh chứng chỉ Agent Management và áp timeout lên mỗi lời gọi quản trị.
func DialAgentManagement(addr string, id *mtls.Identity, timeout time.Duration) (*grpc.ClientConn, error) {
	return dialInternal(addr, id, mtls.AgentManagement, timeout)
}

// DialDetectionEngine tạo kết nối tới Detection engine ở addr với danh tính API Gateway, hạn
// ruleRPCTimeout cho mỗi lời gọi và hạn dài hơn cho nhập IoC, xem trước và áp dụng gói luật (longRPCs). Run và test
// tích hợp cùng dùng, để test đi qua đúng các hạn của bản chạy thật.
func DialDetectionEngine(addr string, id *mtls.Identity) (*grpc.ClientConn, error) {
	return dialInternal(addr, id, mtls.DetectionEngine, ruleRPCTimeout)
}

// dialInternal tạo client gRPC nội bộ của API Gateway qua mtls.Identity.Dial
// (passthrough, nối lại sau tối đa khoảng 2 s) và đặt hạn cho mỗi RPC.
//
// Tham số:
//   - addr:    "host:port" của dịch vụ đích từ cấu hình.
//   - id:      danh tính mTLS của API Gateway.
//   - peer:    tên SAN của dịch vụ đích.
//   - timeout: hạn của mỗi RPC qua kết nối này, trừ các RPC nêu trong longRPCs.
//
// Chỉ trả lỗi cấu hình (addr sai dạng) khi tạo client; bắt tay ở lời gọi
// đầu tiên.
func dialInternal(addr string, id *mtls.Identity, peer string, timeout time.Duration) (*grpc.ClientConn, error) {
	return id.Dial(addr, peer,
		// Mọi RPC có hạn chờ: dịch vụ nội bộ treo thì Gateway trả 503 thay vì giữ kết nối trình duyệt.
		grpc.WithUnaryInterceptor(func(ctx context.Context, method string, req, reply any,
			cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			ctx, cancel := context.WithTimeout(ctx, rpcTimeout(method, timeout))
			defer cancel()
			return invoker(ctx, method, req, reply, cc, opts...)
		}),
	)
}

// Run phục vụ Web Console và API quản trị trên HTTPS. Trình tự: nạp danh tính
// mTLS và chứng chỉ HTTPS → tạo client Identity & Access → dựng handler từ bản
// build console → mở cổng → báo sẵn sàng → chờ dừng → đóng cổng có thời hạn.
// Trả lỗi khi cấu hình, chứng chỉ, bản build hoặc cổng lỗi.
func Run(ctx context.Context, rt *app.Runtime, cfg Config) error {
	identity, err := mtls.Load(cfg.InternalTLSCAFile, cfg.InternalTLSCertFile, cfg.InternalTLSKeyFile, Name)
	if err != nil {
		return err
	}
	cert, err := tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
	if err != nil {
		return fmt.Errorf("đọc chứng chỉ HTTPS Web Console: %w", err)
	}
	if cfg.IdentityAccessTimeout <= 0 {
		return errors.New("EDR_API_GATEWAY_IDENTITY_ACCESS_TIMEOUT phải dương")
	}
	conn, err := DialIdentityAccess(cfg.IdentityAccessAddr, identity, cfg.IdentityAccessTimeout)
	if err != nil {
		return fmt.Errorf("tạo kết nối tới Identity & Access: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if cfg.AgentManagementTimeout <= 0 {
		return errors.New("EDR_API_GATEWAY_AGENT_MANAGEMENT_TIMEOUT phải dương")
	}
	adminConn, err := DialAgentManagement(cfg.AgentManagementAddr, identity, cfg.AgentManagementTimeout)
	if err != nil {
		return fmt.Errorf("tạo kết nối tới Agent Management: %w", err)
	}
	defer func() { _ = adminConn.Close() }()
	var events es.EventSearchServiceClient
	if cfg.EventSearchAddr != "" {
		// Event Search áp ngân sách QueryTimeout; xem eventSearchRPCTimeout.
		searchConn, err := dialInternal(cfg.EventSearchAddr, identity, mtls.EventSearch, eventSearchRPCTimeout)
		if err != nil {
			return fmt.Errorf("tạo kết nối tới Event Search: %w", err)
		}
		defer func() { _ = searchConn.Close() }()
		events = es.NewEventSearchServiceClient(searchConn)
	}
	var alerts alertsv1.AlertManagementServiceClient
	var emailRules alertsv1.EmailRuleServiceClient // Cùng cổng và danh tính với cảnh báo.
	if cfg.AlertManagementAddr != "" {
		// Alert Management áp hạn QueryTimeout cho mỗi câu đọc; xem alertRPCTimeout.
		alertConn, err := dialInternal(cfg.AlertManagementAddr, identity, mtls.AlertManagement, alertRPCTimeout)
		if err != nil {
			return fmt.Errorf("tạo kết nối tới Alert Management: %w", err)
		}
		defer func() { _ = alertConn.Close() }()
		alerts = alertsv1.NewAlertManagementServiceClient(alertConn)
		emailRules = alertsv1.NewEmailRuleServiceClient(alertConn)
	}
	var detection dev1.DetectionEngineServiceClient
	var rulePackageClient dev1.RulePackageAdminServiceClient // Cùng cổng và danh tính với luật.
	if cfg.DetectionEngineAddr != "" {
		detectionConn, err := DialDetectionEngine(cfg.DetectionEngineAddr, identity)
		if err != nil {
			return fmt.Errorf("tạo kết nối tới Detection engine: %w", err)
		}
		defer func() { _ = detectionConn.Close() }()
		detection = dev1.NewDetectionEngineServiceClient(detectionConn)
		rulePackageClient = dev1.NewRulePackageAdminServiceClient(detectionConn)
	}
	// Dựng kết nối không nối ngay, nên Integration Service chưa chạy không làm Gateway hỏng
	// lúc khởi động; lời gọi đầu tiên mới nối và lỗi thì tuyến trả 503.
	var integrationClient integrationv1.IntegrationServiceClient
	var emailAdminClient integrationv1.EmailAdminServiceClient
	var iocSourceClient integrationv1.IocSourceServiceClient
	if cfg.IntegrationServiceAddr != "" {
		// Hạn của kết nối là hạn dài nhất (gửi bản thử); các tuyến khác tự đặt hạn ngắn hơn.
		integrationConn, err := dialInternal(cfg.IntegrationServiceAddr, identity, mtls.IntegrationService, siemTestRPCTimeout)
		if err != nil {
			return fmt.Errorf("tạo kết nối tới Integration Service: %w", err)
		}
		defer func() { _ = integrationConn.Close() }()
		integrationClient = integrationv1.NewIntegrationServiceClient(integrationConn)
		emailAdminClient = integrationv1.NewEmailAdminServiceClient(integrationConn) // Cùng kết nối, cùng danh tính.
		iocSourceClient = integrationv1.NewIocSourceServiceClient(integrationConn)   // Nguồn IoC.
	}
	// Như Integration Service: chưa nối ngay, nên Update Service dừng thì chỉ trang Gói cập
	// nhật báo tạm thời không dùng được.
	var packageClient updatev1.PackageAdminServiceClient
	if cfg.UpdateServiceAddr != "" {
		updateConn, err := dialInternal(cfg.UpdateServiceAddr, identity, mtls.UpdateService, packageRPCTimeout)
		if err != nil {
			return fmt.Errorf("tạo kết nối tới Update Service: %w", err)
		}
		defer func() { _ = updateConn.Close() }()
		packageClient = updatev1.NewPackageAdminServiceClient(updateConn)
	}
	handler, err := NewHandler(iam.NewIdentityAccessServiceClient(conn), am.NewAgentAdministrationServiceClient(adminConn), cfg.Origin, cfg.ConsoleDir,
		WithAgentCommands(am.NewAgentCommandServiceClient(adminConn)), // Cùng cổng, cùng danh tính với phần quản trị.
		WithAgentPolicies(am.NewAgentPolicyServiceClient(adminConn)),  // Như trên.
		WithAgentQuarantine(am.NewAgentQuarantineServiceClient(adminConn)),
		WithAgentLifecycle(am.NewAgentLifecycleServiceClient(adminConn)),
		WithAgentUpgrades(am.NewAgentUpgradeServiceClient(adminConn)),
		WithContentRollout(am.NewAgentContentServiceClient(adminConn)), // Như trên.
		WithEventSearch(events), WithAlertManagement(alerts), WithDetectionEngine(detection), WithRulePackages(rulePackageClient),
		WithIntegrationService(integrationClient), WithEmailRules(emailRules), WithEmailAdmin(emailAdminClient),
		WithIocSourceAdmin(iocSourceClient), WithUpdateService(packageClient))
	if err != nil {
		return err
	}
	observeCtx, stopObserve := context.WithCancel(ctx)
	defer stopObserve()
	identity.ObserveExpiry(observeCtx, rt.Log, rt.Metrics)

	// Readiness theo health chuẩn của Identity & Access: thiếu IAM thì không
	// đăng nhập hay kiểm phiên được, nên /readyz báo 503.
	health := healthv1.NewHealthClient(conn)
	rt.Health.Add("identity-access", func(ctx context.Context) error {
		res, err := health.Check(ctx, &healthv1.HealthCheckRequest{})
		if err != nil {
			return err
		}
		if res.GetStatus() != healthv1.HealthCheckResponse_SERVING {
			return errors.New("dịch vụ Identity & Access chưa sẵn sàng")
		}
		return nil
	})

	server := &http.Server{
		Handler: handler,
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{cert}, // Chứng chỉ HTTPS trình duyệt kiểm.
			MinVersion:   tls.VersionTLS12,        // Chặn TLS 1.0/1.1 đã lỗi thời.
		},
		ReadHeaderTimeout: 10 * time.Second, // Chặn client giữ kết nối bằng header gửi chậm.
		ReadTimeout:       30 * time.Second, // Thân lớn nhất là tệp STIX 16 MiB, cần đường từ 4,3 Mbit/s; tuyến khác nhỏ hơn nhiều.
		WriteTimeout:      60 * time.Second, // Đủ cho tài nguyên tĩnh lớn nhất của console.
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10, // Cookie và header của console nhỏ hơn nhiều.
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("mở cổng HTTPS: %w", err)
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.ServeTLS(ln, "", "") }()
	rt.Health.MarkReady()
	rt.Log.Info("API Gateway sẵn sàng", "addr", ln.Addr().String(), "origin", cfg.Origin)

	select {
	case err := <-serveErr:
		return fmt.Errorf("cổng HTTPS dừng bất thường: %w", err)
	case <-ctx.Done():
	}
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.DrainTimeout())
	defer cancel()
	if err := server.Shutdown(stopCtx); err != nil {
		_ = server.Close()
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
