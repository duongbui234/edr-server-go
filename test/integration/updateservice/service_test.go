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
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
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
	client := filepath.Join(identity, mtls.ClientPairDir)
	return updateservice.Config{
		Base:                   config.Base{ShutdownTimeout: 15 * time.Second}, // Hạn dừng như mặc định khi chạy thật.
		AgentManagementAddr:    freeAddress(t),                                 // Không ai nghe: dịch vụ vẫn phải chạy khi Agent Management dừng.
		DetectionEngineAddr:    freeAddress(t),                                 // Như trên, khi Detection engine dừng.
		InternalClientCertFile: filepath.Join(client, "tls.crt"),               // Chứng chỉ để gọi Agent Management và Detection engine.
		InternalClientKeyFile:  filepath.Join(client, "tls.key"),               // Khoá riêng của chứng chỉ đó.
		DatabaseURL:            dsnFor(l.database, "update_service_runtime"),   // Role runtime, đúng quyền của lab.
		KafkaBrokers:           []string{freeAddress(t)},                       // Không ai nghe ở đây.
		GRPCAddr:               freeAddress(t),                                 // Cổng gRPC nội bộ.
		InternalCAFile:         filepath.Join(identity, "ca.crt"),              // CA nội bộ.
		InternalCertFile:       filepath.Join(identity, "tls.crt"),             // Chứng chỉ server của dịch vụ.
		InternalKeyFile:        filepath.Join(identity, "tls.key"),             // Khoá riêng của chứng chỉ đó.
		StoreDir:               t.TempDir(),                                    // Volume kho gói, đang trống.
		TrustedKeysDir:         l.keysDir,                                      // Thư mục khoá của test.
		MinFreeBytes:           minFree,                                        // Mức phải còn trống.
	}
}

// newRuntime là phần khung chạy cấp cho dịch vụ.
func newRuntime(t *testing.T) *app.Runtime {
	t.Helper()
	return &app.Runtime{Log: logger(t), Health: health.New(), Metrics: prometheus.NewRegistry()}
}

// launch chạy cả dịch vụ như trong lab, trừ Redpanda trỏ vào cổng không ai nghe, và chờ cổng
// gRPC mở. Trả client của API Gateway và khung chạy, để xem /readyz và số đo. Khi test xong thì
// dịch vụ phải dừng êm.
func (l *lab) launch(t *testing.T) (updatev1.PackageAdminServiceClient, *app.Runtime) {
	t.Helper()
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
	client := dial(t, dir, mtls.APIGateway, cfg.GRPCAddr)
	call, stop := context.WithTimeout(t.Context(), waitLimit)
	defer stop()
	_, err := client.ListPackages(call, &updatev1.ListPackagesRequest{Actor: actor(auth.RoleReadOnly)}, grpc.WaitForReady(true))
	require.NoError(t, err)
	return client, rt
}

// readyz trả mã HTTP mà Docker và người vận hành thấy ở /readyz.
func readyz(rt *app.Runtime) int {
	out := httptest.NewRecorder()
	rt.Health.Handler().ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	return out.Code
}

// TestServiceRunsWithBadKeysAndUnreachableRedpanda chạy cả dịch vụ như trong lab, trừ
// Redpanda trỏ vào cổng không ai nghe và chỉ có một tệp khoá hỏng: dịch vụ vẫn sẵn sàng, vẫn
// trả trang qua mTLS, có số đo chỗ trống, và dừng êm.
func TestServiceRunsWithBadKeysAndUnreachableRedpanda(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	l.writeKeyFile(t, "agent/K2.pem", []byte("hỏng"))
	client, rt := l.launch(t)
	got, err := client.ListPackages(t.Context(), &updatev1.ListPackagesRequest{Actor: actor(auth.RoleReadOnly)})
	require.NoError(t, err)
	require.Equal(t, []string{"agent/K2.pem"}, got.GetTrustedKeys()[0].GetRejectedFiles())

	require.Equal(t, http.StatusOK, readyz(rt)) // Cổng gRPC trả lời được nghĩa là MarkReady đã chạy.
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

// TestUnfinishedUploadSurvivesStoppedStores (06.20 mục 15, ca 24c): PostgreSQL dừng giữa lúc
// đang gửi thì /readyz báo 503 và phần đang gửi báo lỗi thử lại được; chạy lại thì gửi tiếp từ
// chỗ cũ mà không phải khởi động lại dịch vụ. Redpanda dừng suốt thì gói vẫn vào kho, bản sao
// kiểm toán nằm chờ.
func TestUnfinishedUploadSurvivesStoppedStores(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	file := newDraft(t, packagecontract.KindAgent, "1.0.0", twoParts()...).sign(t, l.signingKey(t, "agent/k1.pem"))
	client, rt := l.launch(t)
	i := newImporter(client)
	id := i.begin(t, len(file)).GetUploadId()
	_, err := i.append(t, id, file, 0)
	require.NoError(t, err)

	l.outage(t, true)
	require.True(t, l.eventually(t, func() bool { return readyz(rt) == http.StatusServiceUnavailable }), "phải báo chưa sẵn sàng")
	_, err = i.append(t, id, file, partBytes)
	require.Equal(t, codes.Unavailable, status.Code(err))
	l.outage(t, false)
	require.True(t, l.eventually(t, func() bool { return readyz(rt) == http.StatusOK }), "PostgreSQL có lại thì phải tự sẵn sàng lại")

	u := i.settled(t, id)
	require.EqualValues(t, partBytes, u.GetReceivedBytes(), "lượt dở phải còn nguyên")
	_, err = i.append(t, id, file, partBytes)
	require.NoError(t, err)
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_DONE, i.settled(t, id).GetState())
	var waiting int
	require.NoError(t, l.admin.QueryRowContext(t.Context(), `SELECT count(*) FROM audit_outbox`).Scan(&waiting))
	require.Equal(t, 1, waiting, "bản sao kiểm toán chờ tới khi Redpanda chạy lại")
}

// TestServiceRefusesToStart: thiếu thư mục khoá hoặc thư mục kho là lỗi gắn volume. Dịch vụ
// dừng ngay và nêu đúng biến cùng đường dẫn, thay vì chạy với kho không tin được gì. Thiếu địa chỉ hoặc
// cặp khoá để gọi các bên nhận cũng vậy: chạy tiếp thì không gói nào chọn làm đích hay xoá được, và không gói luật nào
// xem trước được.
func TestServiceRefusesToStart(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	dir := identities(t)
	missing := filepath.Join(t.TempDir(), "khong-co")
	tests := []struct {
		name string                          // Tên ca.
		edit func(cfg *updateservice.Config) // Làm hỏng một phần của cấu hình đúng.
		want []string                        // Lỗi phải nêu: biến nào, đường dẫn nào.
	}{
		{"thiếu thư mục khoá", func(cfg *updateservice.Config) { cfg.TrustedKeysDir = missing }, []string{"EDR_UPDATE_SERVICE_TRUSTED_KEYS_DIR", missing}},
		{"thiếu thư mục kho", func(cfg *updateservice.Config) { cfg.StoreDir = missing }, []string{"EDR_UPDATE_SERVICE_STORE_DIR", missing}},
		{"địa chỉ Agent Management rỗng", func(cfg *updateservice.Config) { cfg.AgentManagementAddr = "" }, []string{"EDR_UPDATE_SERVICE_AGENT_MANAGEMENT_ADDR"}},
		{"địa chỉ Detection engine rỗng", func(cfg *updateservice.Config) { cfg.DetectionEngineAddr = "" }, []string{"EDR_UPDATE_SERVICE_DETECTION_ENGINE_ADDR"}},
		// Volume cấp trước ticket 07 chưa có cặp khoá này: phải chạy lại ca provision-internal.
		{"thiếu cặp khoá gọi các bên nhận", func(cfg *updateservice.Config) { cfg.InternalClientCertFile = missing }, []string{"provision-internal", missing}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := l.config(t, dir)
			tt.edit(&cfg)
			ctx, cancel := context.WithTimeout(t.Context(), waitLimit) // Nếu dịch vụ lỡ chạy thì test hỏng chứ không treo.
			defer cancel()
			err := updateservice.Run(ctx, newRuntime(t), cfg)
			for _, want := range tt.want {
				require.ErrorContains(t, err, want)
			}
		})
	}
}
