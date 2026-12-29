package updateservice_test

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

	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/health"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/updateservice"
)

// freeAddress trả một địa chỉ đang trống trên máy. Dịch vụ tự mở cổng theo cấu hình nên test
// phải biết cổng trước.
func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()
	return listener.Addr().String()
}

// config trả cấu hình đủ để chạy cả dịch vụ trên môi trường của test. dir là thư mục gốc của
// các volume danh tính. Redpanda trỏ vào cổng không ai nghe.
func (l *lab) config(t *testing.T, dir string) updateservice.Config {
	t.Helper()
	identity := filepath.Join(dir, mtls.UpdateService)
	return updateservice.Config{
		Base:             config.Base{ShutdownTimeout: 15 * time.Second}, // Hạn dừng như mặc định khi chạy thật.
		DatabaseURL:      dsnFor(l.database, "update_service_runtime"),   // Role runtime, đúng quyền của lab.
		KafkaBrokers:     []string{freeAddress(t)},                       // Không ai nghe ở đây.
		GRPCAddr:         freeAddress(t),                                 // Cổng gRPC nội bộ.
		InternalCAFile:   filepath.Join(identity, "ca.crt"),              // CA nội bộ.
		InternalCertFile: filepath.Join(identity, "tls.crt"),             // Chứng chỉ server của dịch vụ.
		InternalKeyFile:  filepath.Join(identity, "tls.key"),             // Khoá riêng của chứng chỉ đó.
		StoreDir:         t.TempDir(),                                    // Volume kho gói, đang trống.
		TrustedKeysDir:   l.keysDir,                                      // Thư mục khoá của test.
		MinFreeBytes:     minFree,                                        // Mức phải còn trống.
	}
}

// newRuntime là phần khung chạy cấp cho dịch vụ.
func newRuntime(t *testing.T) *app.Runtime {
	t.Helper()
	return &app.Runtime{Log: logger(t), Health: health.New(), Metrics: prometheus.NewRegistry()}
}

// TestServiceRunsWithBadKeysAndUnreachableRedpanda chạy cả dịch vụ như trong lab, trừ
// Redpanda trỏ vào cổng không ai nghe và chỉ có một tệp khoá hỏng: dịch vụ vẫn sẵn sàng, vẫn
// trả trang qua mTLS, có số đo chỗ trống, và dừng êm.
func TestServiceRunsWithBadKeysAndUnreachableRedpanda(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.writeKeyFile(t, "agent/K2.pem", []byte("hỏng"))
	dir := identities(t)
	cfg, rt := l.config(t, dir), newRuntime(t)
	ctx, cancel := context.WithCancel(context.Background()) // Không dùng t.Context(): nó bị huỷ trước Cleanup.
	done := make(chan error, 1)
	go func() { done <- updateservice.Run(ctx, rt, cfg) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			require.NoError(t, err, "dịch vụ phải dừng êm")
		case <-time.After(waitLimit):
			t.Error("dịch vụ không dừng")
		}
	})

	gateway := loadIdentity(t, filepath.Join(dir, mtls.APIGateway), mtls.APIGateway)
	conn, err := grpc.NewClient("passthrough:///"+cfg.GRPCAddr,
		grpc.WithTransportCredentials(credentials.NewTLS(gateway.ClientTLS(mtls.UpdateService))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	call, stop := context.WithTimeout(t.Context(), waitLimit)
	defer stop()
	got, err := updatev1.NewPackageAdminServiceClient(conn).ListPackages(call,
		&updatev1.ListPackagesRequest{Actor: actor(auth.RoleReadOnly)},
		grpc.WaitForReady(true)) // Chờ cổng gRPC mở.
	require.NoError(t, err)
	require.Equal(t, []string{"agent/K2.pem"}, got.GetTrustedKeys()[0].GetRejectedFiles())

	// Cổng gRPC trả lời được nghĩa là MarkReady đã chạy.
	ready := httptest.NewRecorder()
	rt.Health.Handler().ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	require.Equal(t, http.StatusOK, ready.Code, ready.Body.String())
	families, err := rt.Metrics.Gather()
	require.NoError(t, err)
	free := 0.0 // Giá trị của số đo chỗ trống; giữ 0 khi không có số đo này.
	for _, family := range families {
		if family.GetName() == "edr_update_store_free_bytes" {
			free = family.GetMetric()[0].GetGauge().GetValue()
		}
	}
	require.Positive(t, free, "Prometheus phải có số đo chỗ trống của kho")
}

// TestServiceRefusesToStart: thiếu thư mục khoá hoặc thư mục kho là lỗi gắn volume. Dịch vụ
// dừng ngay và nêu đúng biến cùng đường dẫn, thay vì chạy với kho không tin được gì.
func TestServiceRefusesToStart(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	dir := identities(t)
	missing := filepath.Join(t.TempDir(), "khong-co")
	tests := []struct {
		name string                          // Tên ca.
		edit func(cfg *updateservice.Config) // Làm hỏng một phần của cấu hình đúng.
		env  string                          // Biến phải được nêu trong lỗi.
	}{
		{"thiếu thư mục khoá", func(cfg *updateservice.Config) { cfg.TrustedKeysDir = missing }, "EDR_UPDATE_SERVICE_TRUSTED_KEYS_DIR"},
		{"thiếu thư mục kho", func(cfg *updateservice.Config) { cfg.StoreDir = missing }, "EDR_UPDATE_SERVICE_STORE_DIR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := l.config(t, dir)
			tt.edit(&cfg)
			ctx, cancel := context.WithTimeout(t.Context(), waitLimit) // Nếu dịch vụ lỡ chạy thì test hỏng chứ không treo.
			defer cancel()
			err := updateservice.Run(ctx, newRuntime(t), cfg)
			require.ErrorContains(t, err, tt.env)
			require.ErrorContains(t, err, missing)
		})
	}
}
