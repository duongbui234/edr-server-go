package integrationservice_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/health"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

const waitLimit = 30 * time.Second // Trần chờ một điều kiện. Chỉ chạm tới khi test sắp hỏng.

// freeAddress trả một địa chỉ đang trống trên máy. Dịch vụ tự mở cổng theo cấu hình
// nên test phải biết cổng trước.
func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()
	return listener.Addr().String()
}

// TestServiceServesOverviewEvenWhenRedpandaIsUnreachable chạy cả dịch vụ như trong
// lab, trừ Redpanda trỏ vào cổng không ai nghe và chưa có tệp khoá bí mật: dịch vụ vẫn
// sẵn sàng, vẫn trả tình trạng qua mTLS và dừng êm. Trang Tích hợp không được hỏng
// theo bus hay theo volume khoá.
func TestServiceServesOverviewEvenWhenRedpandaIsUnreachable(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	dir, load := internalIdentities(t)
	identity := filepath.Join(dir, mtls.IntegrationService)
	address := freeAddress(t)
	rt := &app.Runtime{Log: logger(t), Health: health.New(), Metrics: prometheus.NewRegistry()}
	ctx, cancel := context.WithCancel(context.Background()) // Không dùng t.Context(): nó bị huỷ trước Cleanup.
	done := make(chan error, 1)
	go func() {
		done <- integrationservice.Run(ctx, rt, integrationservice.Config{
			Base:             config.Base{ShutdownTimeout: 15 * time.Second},    // Hạn dừng như mặc định khi chạy thật.
			DatabaseURL:      dsnFor(l.database, "integration_service_runtime"), // Role runtime, đúng quyền của lab.
			KafkaBrokers:     []string{freeAddress(t)},                          // Không ai nghe ở đây.
			GRPCAddr:         address,                                           // Cổng gRPC nội bộ.
			InternalCAFile:   filepath.Join(identity, "ca.crt"),                 // CA nội bộ.
			InternalCertFile: filepath.Join(identity, "tls.crt"),                // Chứng chỉ server của dịch vụ.
			InternalKeyFile:  filepath.Join(identity, "tls.key"),                // Khoá riêng của chứng chỉ đó.
			SecretKeyDir:     t.TempDir(),                                       // Rỗng: chưa có tệp khoá, dịch vụ vẫn phải chạy.
			SecretKeyVersion: "v1",                                              // Phiên bản mặc định.
			SyslogHostname:   "edr-server",                                      // Mặc định.
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			require.NoError(t, err, "dịch vụ phải dừng êm")
		case <-time.After(waitLimit):
			t.Error("dịch vụ không dừng")
		}
	})

	conn, err := grpc.NewClient("passthrough:///"+address,
		grpc.WithTransportCredentials(credentials.NewTLS(load(mtls.APIGateway).ClientTLS(mtls.IntegrationService))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	call, stop := context.WithTimeout(t.Context(), waitLimit)
	defer stop()
	got, err := integrationv1.NewIntegrationServiceClient(conn).GetOverview(call,
		&integrationv1.GetOverviewRequest{Actor: actor(auth.RoleReadOnly)},
		grpc.WaitForReady(true)) // Chờ cổng gRPC mở.
	require.NoError(t, err)
	require.Equal(t, integrationv1.ConnectionState_CONNECTION_STATE_NOT_CONFIGURED, got.GetSiem().GetState())

	// Cổng gRPC trả lời được nghĩa là MarkReady đã chạy.
	ready := httptest.NewRecorder()
	rt.Health.Handler().ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	require.Equal(t, http.StatusOK, ready.Code, ready.Body.String())
}
